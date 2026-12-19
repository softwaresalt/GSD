package shipmentclose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	// MaxEvidenceJSONBytes bounds the maximum serialized size of an evidence record JSON file (4 MiB).
	MaxEvidenceJSONBytes = 4 * 1024 * 1024
	// MaxPreCloseEvidenceJSONBytes bounds pre_close and invoking evidence records (2 MiB) so post-close finalization and recovery retain 2 MiB headroom.
	MaxPreCloseEvidenceJSONBytes = 2 * 1024 * 1024
)

var errEvidenceRecordReplacedDuringRead = errors.New("existing evidence record replaced concurrently")

func readVerifiedEvidenceRecord(evPath string) (map[string]any, []byte, bool, error) {
	cleanEvPath := filepath.Clean(evPath)
	parentDir := filepath.Dir(cleanEvPath)
	if pinfo, perr := os.Lstat(parentDir); perr == nil {
		if backlogroot.IsSymlinkOrReparsePoint(parentDir) || !pinfo.IsDir() || pinfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return nil, nil, true, errors.New("existing evidence record parent directory is a symlink, reparse point, or non-directory")
		}
	} else if !errors.Is(perr, os.ErrNotExist) {
		return nil, nil, true, fmt.Errorf("existing evidence record parent directory cannot be inspected: %w", perr)
	}
	linfo, lerr := os.Lstat(cleanEvPath)
	isLink := backlogroot.IsSymlinkOrReparsePoint(cleanEvPath)
	if errors.Is(lerr, os.ErrNotExist) && !isLink {
		return nil, nil, false, nil
	}
	if isLink || lerr != nil || !linfo.Mode().IsRegular() || linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, nil, true, errors.New("existing evidence record is a symlink, reparse point, or non-regular file")
	}
	raw, fdStat, err := safefs.ReadContainedReviewFile(parentDir, filepath.Base(cleanEvPath), MaxEvidenceJSONBytes)
	if errors.Is(err, safefs.ErrLeafReplaced) {
		return nil, nil, true, fmt.Errorf("%w: %w", errEvidenceRecordReplacedDuringRead, err)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, false, errEvidenceRecordReplacedDuringRead
	}
	if errors.Is(err, safefs.ErrReadContainedOversized) {
		return nil, nil, true, fmt.Errorf("existing evidence record exceeds maximum allowed size (%d bytes): %w", MaxEvidenceJSONBytes, err)
	}
	if err != nil {
		return nil, nil, true, fmt.Errorf("existing evidence record cannot be read safely: %w", err)
	}
	if !os.SameFile(linfo, fdStat) {
		return nil, nil, true, fmt.Errorf("%w: changed while opening", errEvidenceRecordReplacedDuringRead)
	}
	postSt, perr := os.Lstat(cleanEvPath)
	if perr != nil {
		if errors.Is(perr, os.ErrNotExist) {
			return nil, nil, true, fmt.Errorf("%w: disappeared while reading", errEvidenceRecordReplacedDuringRead)
		}
		return nil, nil, true, errors.New("existing evidence record changed while reading")
	}
	if backlogroot.IsSymlinkOrReparsePoint(cleanEvPath) || !postSt.Mode().IsRegular() || postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, nil, true, errors.New("existing evidence record is a symlink, reparse point, or non-regular file")
	}
	if !os.SameFile(fdStat, postSt) {
		return nil, nil, true, fmt.Errorf("%w: changed while reading", errEvidenceRecordReplacedDuringRead)
	}
	var rec map[string]any
	if json.Unmarshal(raw, &rec) != nil {
		return nil, nil, true, errors.New("existing evidence record is malformed JSON")
	}
	return rec, raw, true, nil
}

// ReadAndVerifyPairEvidenceRecord reads an evidence record safely and verifies its shipment_id and feature_id match.
func ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID string) (map[string]any, []byte, bool, error) {
	rec, raw, exists, err := readVerifiedEvidenceRecord(evPath)
	if !exists || err != nil {
		return nil, nil, exists, err
	}
	recShipment, ok := rec["shipment_id"].(string)
	if !ok || recShipment != shipmentID {
		return nil, nil, true, errors.New("existing evidence record shipment_id does not match requested shipment")
	}
	if featureID != "" {
		recFeature, ok := rec["feature_id"].(string)
		if !ok || recFeature != featureID {
			return nil, nil, true, errors.New("existing evidence record feature_id does not match requested feature")
		}
	} else if rawFeature, hasFeature := rec["feature_id"]; hasFeature && rawFeature != nil {
		if s, ok := rawFeature.(string); !ok || s != "" {
			return nil, nil, true, errors.New("existing evidence record feature_id does not match empty requested feature")
		}
	}
	return rec, raw, true, nil
}

// rawEvidenceLeafPath inspects the uncanonicalized evidence path and its docs/closure/evidence
// directory components before BuildEvidencePath resolves symlinks.
func rawEvidenceLeafPath(workspaceRoot, shipmentID, featureID string) (string, error) {
	vShip, err := gates.ValidateClosureID(shipmentID, "shipment_id")
	if err != nil {
		return "", err
	}
	vFeat, err := gates.ValidateClosureID(featureID, "feature_id")
	if err != nil {
		return "", err
	}
	absWS, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", err
	}
	cur := absWS
	for _, seg := range []string{"docs", "closure", "evidence"} {
		cur = filepath.Join(cur, seg)
		isLink := backlogroot.IsSymlinkOrReparsePoint(cur)
		info, lerr := os.Lstat(cur)
		if errors.Is(lerr, os.ErrNotExist) && !isLink {
			return filepath.Join(absWS, "docs", "closure", "evidence", fmt.Sprintf("%s-%s-close-evidence.json", vShip, vFeat)), nil
		}
		if isLink || lerr != nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return filepath.Join(absWS, "docs", "closure", "evidence", fmt.Sprintf("%s-%s-close-evidence.json", vShip, vFeat)),
				errors.New("existing evidence record parent directory is a symlink, reparse point, or non-directory")
		}
	}
	rawEvPath := filepath.Join(cur, fmt.Sprintf("%s-%s-close-evidence.json", vShip, vFeat))
	isLink := backlogroot.IsSymlinkOrReparsePoint(rawEvPath)
	info, lerr := os.Lstat(rawEvPath)
	if errors.Is(lerr, os.ErrNotExist) && !isLink {
		return rawEvPath, nil
	}
	if isLink || lerr != nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return rawEvPath, errors.New("existing evidence record is a symlink, reparse point, or non-regular file")
	}
	return rawEvPath, nil
}

func checkPreClosePayloadBudget(evPath string, record map[string]any) error {
	b, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	redacted := Redact(string(b)) + "\n"
	normalized := NormalizeCloseJSONBytes(evPath, []byte(redacted))
	if len(normalized) > MaxPreCloseEvidenceJSONBytes {
		return fmt.Errorf("pre-close evidence record exceeds %d-byte limit (%d bytes)", MaxPreCloseEvidenceJSONBytes, len(normalized))
	}
	return nil
}

// checkCascadeFinalSizeBudget conservatively bounds the projected post_close evidence size
// before CreateJournal or `backlogit shipment ship` mutates the backlog.
var cascadeFinalOverheadEstimate int

func checkCascadeFinalSizeBudget(evPath string, invokingRecord map[string]any, preClose map[string]any, bundleOverheadEstimate int) error {
	if err := checkPreClosePayloadBudget(evPath, invokingRecord); err != nil {
		return err
	}
	preBytes, err := json.MarshalIndent(preClose, "", "  ")
	if err != nil {
		return err
	}
	invBytes, err := json.MarshalIndent(invokingRecord, "", "  ")
	if err != nil {
		return err
	}
	// post_close retains invoking's pre_close AND embeds bundle.ToMap(), which repeats
	// pre_*_snapshots and adds post_*_snapshots of comparable size plus invocation/bundle fields.
	const finalDiagnosticHeadroom = 256 * 1024
	projected := len(invBytes) + 2*len(preBytes) + bundleOverheadEstimate + finalDiagnosticHeadroom
	if projected > MaxEvidenceJSONBytes {
		return backlogSizeUnsupported(
			"projected post_close evidence record is %d bytes; allowed maximum is %d bytes; refusing to invoke shipment ship",
			projected, MaxEvidenceJSONBytes,
		)
	}
	return nil
}

func boundDiagnosticStrings(items []string, maxItems, maxItemBytes int) []string {
	if len(items) == 0 {
		return items
	}
	limit := len(items)
	if limit > maxItems {
		limit = maxItems
	}
	out := make([]string, 0, limit)
	for i := 0; i < limit; i++ {
		s := items[i]
		if len(s) > maxItemBytes {
			s = s[:maxItemBytes] + "...[truncated]"
		}
		out = append(out, s)
	}
	return out
}

var (
	sha40Re                  = regexp.MustCompile(`^[0-9a-f]{40}$`)
	featureHierarchyMemberRe = regexp.MustCompile(`^([A-Za-z0-9]+)(?:\.[0-9]+)+(?:-T|-ST)$`)
	hierarchyTaskRe          = regexp.MustCompile(`^([A-Za-z0-9]+)(?:\.[0-9]+)+-T$`)
)

// ValidateTimeout validates that timeout is within [30, 3600] seconds.
func ValidateTimeout(timeout int) (int, error) {
	if timeout < 30 || timeout > 3600 {
		return 0, &PersistError{
			ExitCode: ExitInput,
			Message:  fmt.Sprintf("--timeout must be between 30 and 3600 seconds (got %d)", timeout),
		}
	}
	return timeout, nil
}

// ResolveBacklogitBinaryFunc is an injectable seam for locating the backlogit binary.
var ResolveBacklogitBinaryFunc = resolveBacklogitBinaryDefault

func resolveBacklogitBinaryDefault(workspaceRoot string) (ResolvedBinary, error) {
	exeName := os.Getenv("GSD_BACKLOGIT_BIN")
	if exeName == "" {
		exeName = "backlogit"
	}
	found, err := exec.LookPath(exeName)
	if err != nil {
		return ResolvedBinary{}, &PersistError{
			ExitCode: ExitInput,
			Message:  fmt.Sprintf("backlogit executable %q not found on PATH", exeName),
		}
	}
	abs, err := filepath.Abs(found)
	if err != nil {
		abs = found
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return ResolvedBinary{}, &PersistError{
			ExitCode: ExitInput,
			Message:  fmt.Sprintf("cannot read backlogit binary %q: %v", abs, err),
		}
	}
	sum := sha256.Sum256(raw)
	return ResolvedBinary{
		Path:   abs,
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

// CascadeCloseOutcome holds the structured outcome of any cascade-close mode.
type CascadeCloseOutcome struct {
	ExitCode             int      `json:"exit_code"`
	Message              string   `json:"message"`
	EvidencePath         *string  `json:"evidence_path"`
	JournalPath          *string  `json:"journal_path"`
	PhaseWritten         *string  `json:"phase_written"`
	ClassifierVerdict    *string  `json:"classifier_verdict"`
	EngineVerdict        *string  `json:"engine_verdict"`
	SelectedClosePath    *string  `json:"selected_close_path"`
	PostconditionVerdict *string  `json:"postcondition_verdict"`
	OutcomeSource        *string  `json:"outcome_source"`
	RecoveryAvailable    *bool    `json:"recovery_available"`
	DryRun               bool     `json:"dry_run"`
	Recovered            bool     `json:"recovered"`
	RecoveryMode         *string  `json:"recovery_mode"`
	Action               *string  `json:"action"`
	Notes                []string `json:"notes"`
	Failures             []string `json:"failures"`
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func validateCascadeIdentifiers(shipmentID, featureID, sha string, requireSHA bool) error {
	if _, err := gates.ValidateClosureID(shipmentID, "shipment_id"); err != nil {
		return err
	}
	if _, err := gates.ValidateClosureID(featureID, "feature_id"); err != nil {
		return err
	}
	if requireSHA && !sha40Re.MatchString(sha) {
		return fmt.Errorf("--sha must be 40 lowercase hex characters (got %q)", sha)
	}
	return nil
}

// engineProbeTimeout bounds each contemporaneous backlogit version probe.
const engineProbeTimeout = 30 * time.Second

func classifierVerdictOf(c gates.CascadeEligibilityResult) string {
	if c.EligibleForCascadeShip {
		return "CASCADE"
	}
	return "SAFE_CLOSE"
}

// probeEngineSemantics probes the resolved binary and fails closed: a probe error yields an UNVERIFIED decision.
// It also returns the measured probe latency, which calibrates the authorization window and timeout budget.
func probeEngineSemantics(workspaceRoot, binaryPath string) (gates.EngineSemanticsDecision, time.Duration, error) {
	version, commit, latency, err := gates.ProbeBacklogitVersionFunc(binaryPath, engineProbeTimeout)
	if err != nil {
		version, commit = "", ""
	}
	return gates.AssessCascadeEngineSemanticsForWorkspace(workspaceRoot, "cli", "cli", version, commit), latency, err
}

// captureProtectedObservationSnapshots records artifacts outside the authorized closure scope.
func captureProtectedObservationSnapshots(storageRoot string, preClass gates.CascadeEligibilityResult, engineDec gates.EngineSemanticsDecision, delibPlan gates.DispositionPlanResult) ([]gates.MemberEvidenceSnapshot, error) {
	excluded := map[string]bool{preClass.ShipmentID: true}
	for _, id := range preClass.ManifestItemIDs {
		excluded[id] = true
	}
	if engineDec.EngineVerdict == gates.EngineVerdictVerified {
		for _, id := range delibPlan.DeliberationIDs() {
			excluded[id] = true
		}
	}
	protected := make(map[string]bool)
	add := func(id string) {
		if id != "" && !excluded[id] {
			protected[id] = true
		}
	}
	parents := make(map[string]bool)
	featurePrefixes := make(map[string]bool)
	for _, id := range preClass.ManifestItemIDs {
		prefix := ""
		if match := featureHierarchyMemberRe.FindStringSubmatch(id); match != nil {
			prefix = match[1]
		} else if gates.ClosureFeatureIDPattern.MatchString(id) {
			prefix = strings.TrimSuffix(id, "-F")
		}
		if prefix != "" {
			featurePrefixes[prefix] = true
			featureID := prefix + "-F"
			parents[featureID] = true
			add(featureID)
		}
	}
	for _, member := range preClass.Members {
		if member.ParentID != nil && !excluded[*member.ParentID] {
			parents[*member.ParentID] = true
			add(*member.ParentID)
		}
	}
	childrenByParent := make(map[string][]string)
	for _, dir := range []string{"queue", "archive"} {
		path := filepath.Join(storageRoot, dir)
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("observation scan: cannot read %s: %w", dir, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("observation scan: %s is not a directory", dir)
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil, fmt.Errorf("observation scan: cannot read %s: %w", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
				continue
			}
			id := strings.TrimSuffix(entry.Name(), ".md")
			if match := hierarchyTaskRe.FindStringSubmatch(id); match != nil && featurePrefixes[match[1]] {
				add(id)
			}
			loc, _, fm := gates.LocateItemFile(storageRoot, id)
			if loc == "missing" || loc == "corrupt" {
				continue
			}
			if parent, ok := fm["parent_id"].(string); ok {
				parent = strings.TrimSpace(parent)
				childrenByParent[parent] = append(childrenByParent[parent], id)
			}
		}
	}
	pending := make([]string, 0, len(parents))
	for parent := range parents {
		pending = append(pending, parent)
	}
	visited := make(map[string]bool)
	for len(pending) > 0 {
		parent := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if visited[parent] {
			continue
		}
		visited[parent] = true
		_, _, fm := gates.LocateItemFile(storageRoot, parent)
		children := childrenByParent[parent]
		switch listed := fm["children"].(type) {
		case []any:
			for _, child := range listed {
				if id, ok := child.(string); ok {
					children = append(children, strings.TrimSpace(id))
				}
			}
		case []string:
			for _, id := range listed {
				children = append(children, strings.TrimSpace(id))
			}
		}
		for _, id := range children {
			if id != "" {
				add(id)
				pending = append(pending, id)
			}
		}
	}
	for _, id := range preClass.OutOfManifestDescendantIDs {
		add(id)
	}
	if engineDec.EngineVerdict == gates.EngineVerdictUnverified {
		for _, entry := range delibPlan.Entries {
			if entry.Outcome != gates.LinkedOutcomeAlreadyArchived && entry.Location != "missing" && entry.Location != "corrupt" {
				add(entry.DeliberationID)
			}
		}
	}
	ids := make([]string, 0, len(protected))
	for id := range protected {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return gates.CaptureMemberSnapshots(storageRoot, ids), nil
}

func sameEngineIdentity(a, b gates.EngineSemanticsDecision) bool {
	return a.ProbeSurface == b.ProbeSurface && a.Version == b.Version && a.Commit == b.Commit && a.EngineVerdict == b.EngineVerdict
}

func snapshotMaps(snaps []gates.MemberEvidenceSnapshot) []map[string]any {
	out := make([]map[string]any, len(snaps))
	for i, s := range snaps {
		out[i] = s.ToMap()
	}
	return out
}

func buildPreClose(preClass gates.CascadeEligibilityResult, sim gates.EngineSemanticsSimulation, engineDec gates.EngineSemanticsDecision, probeErr error, probeLatency time.Duration, closeSel gates.ClosePathSelection, delibPlan gates.DispositionPlanResult, memberSnaps, outOfManifestSnaps, protectedObsSnaps []gates.MemberEvidenceSnapshot) map[string]any {
	semantics := engineDec.ToMap()
	if probeErr != nil {
		semantics["probe_error"] = probeErr.Error()
	}
	qualifying := append([]string{}, preClass.QualifyingFeatureIDs...)
	return map[string]any{
		"captured_at":                     UTCNow(),
		"classifier_verdict":              closeSel.ClassifierVerdict,
		"qualifying_feature_ids":          qualifying,
		"engine_semantics":                semantics,
		"close_path_selection":            closeSel.ToMap(),
		"linked_deliberation_disposition": delibPlan.ToMap(),
		"out_of_manifest_descendants":     snapshotMaps(outOfManifestSnaps),
		"pre_classification":              preClass.ToMap(),
		"engine_simulation":               sim.ToMap(),
		"deliberation_plan":               delibPlan.ToMap(),
		"manifest_members":                snapshotMaps(memberSnaps),
		"observation_set":                 snapshotMaps(protectedObsSnaps),
		"authorize_validity_seconds":      ResolveAuthorizeValiditySeconds(probeLatency),
		"authorize_window_seconds":        DefaultAuthorizeWindowSeconds,
		"recommended_timeout_budget":      recommendedTimeoutBudget(preClass, probeLatency),
	}
}

// recommendedTimeoutBudget is the calibrated close timeout for the shipment and its manifest members.
func recommendedTimeoutBudget(preClass gates.CascadeEligibilityResult, probeLatency time.Duration) int {
	return ComputeCascadeTimeoutBudget(len(preClass.ManifestItemIDs)+1, probeLatency >= 2*time.Second)
}

// priorCascadeSelection returns the engine semantics of an existing pre_close record that selected the cascade path.
func priorCascadeSelection(existing map[string]any) (map[string]any, bool) {
	if existing["phase"] != "pre_close" || existing["selected_close_path"] != gates.ClosePathCascade {
		return nil, false
	}
	pre, _ := existing["pre_close"].(map[string]any)
	sem, _ := pre["engine_semantics"].(map[string]any)
	return sem, true
}

func engineSemanticsMatchPrior(prior map[string]any, dec gates.EngineSemanticsDecision) bool {
	str := func(k string) string { s, _ := prior[k].(string); return s }
	return str("probe_surface") == dec.ProbeSurface && str("version") == dec.Version &&
		str("commit") == dec.Commit && str("engine_verdict") == dec.EngineVerdict
}

var runIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func extractValidSupersedesRunID(rec map[string]any) (string, error) {
	raw, present := rec["supersedes_run_id"]
	if !present || raw == nil {
		return "", nil
	}
	value, ok := raw.(string)
	if !ok || !runIDRe.MatchString(value) {
		return "", &PersistError{
			ExitCode: ExitLocked,
			Message:  "supersedes_run_id must be a 32-character lowercase hexadecimal run id when present",
		}
	}
	return value, nil
}

// supersedePostClose decides whether a finalized post_close record may be replaced by a new pre_close record.
// Only a record that proves no backlog mutation occurred (mutation_state "none") while the shipment still sits
// in queue/ qualifies; it is preserved verbatim beside the evidence record before being replaced.
func supersedePostClose(workspaceRoot, shipmentID, evPath string, raw []byte, existing map[string]any) (string, CascadeCloseOutcome, bool) {
	refuse := func(code int, msg string) (string, CascadeCloseOutcome, bool) {
		return "", CascadeCloseOutcome{ExitCode: code, Message: msg, EvidencePath: strPtr(evPath), Failures: []string{msg}}, true
	}
	if existing["mutation_state"] != "none" {
		return refuse(ExitLocked, "cannot replace finalized post_close evidence record with mutation_state != none")
	}
	oldRunID, _ := existing["run_id"].(string)
	if !runIDRe.MatchString(oldRunID) {
		return refuse(ExitLocked, "cannot replace post_close evidence record without a valid run_id")
	}
	storageRoot := gates.ResolveBacklogStorageRoot(workspaceRoot, nil)
	if obs := ObserveShipmentState(storageRoot, shipmentID, nil); obs.ShipmentLocation != "queue" {
		return refuse(ExitLocked, fmt.Sprintf("cannot replace post_close evidence record: shipment is no longer in queue/ (observed %s)", obs.ShipmentLocation))
	}
	backupPath := strings.TrimSuffix(evPath, ".json") + ".superseded-" + oldRunID + ".json"
	if err := AtomicWriteBytes(backupPath, raw); err != nil {
		return refuse(ExitInput, fmt.Sprintf("cannot preserve superseded evidence record: %v", err))
	}
	return oldRunID, CascadeCloseOutcome{}, false
}

// closeReasonLinkedDeliberationCorrupt is the close-path reason code recorded when the INV-12 gate forces safe_close.
const closeReasonLinkedDeliberationCorrupt = "LINKED_DELIBERATION_CORRUPT_OR_AMBIGUOUS"

// enforceLinkedDeliberationGate forces safe_close when a linked deliberation is corrupt or dual-homed (INV-12), so
// the cascade never mutates the backlog only to fail post-mutation. It returns the offending deliberation IDs.
func enforceLinkedDeliberationGate(sel gates.ClosePathSelection, plan gates.DispositionPlanResult) (gates.ClosePathSelection, []string) {
	hasCorrupt, ids := plan.HasCorruptOrAmbiguous()
	if !hasCorrupt || sel.SelectedClosePath != gates.ClosePathCascade {
		return sel, nil
	}
	sel.SelectedClosePath = gates.ClosePathSafeClose
	sel.ReasonCode = closeReasonLinkedDeliberationCorrupt
	return sel, ids
}

// linkedDeliberationGateMessage appends the gate's offending deliberation IDs to the classification summary.
func linkedDeliberationGateMessage(summary string, corruptIDs []string) string {
	if len(corruptIDs) == 0 {
		return summary
	}
	return fmt.Sprintf("%s SAFE_CLOSE forced: linked deliberation(s) %s are corrupt or dual-homed.", summary, strings.Join(corruptIDs, ", "))
}

// RunClassifyOnly runs --classify-only (with optional --replace-pre-close) and writes the pre_close evidence record.
func RunClassifyOnly(workspaceRoot, shipmentID, featureID, mergeSHA string, resolved ResolvedBinary, replacePreClose bool) CascadeCloseOutcome {
	if err := validateCascadeIdentifiers(shipmentID, featureID, mergeSHA, true); err != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitInput,
			Message:  err.Error(),
			Failures: []string{err.Error()},
		}
	}
	if lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID); locked {
		msg := "pair lock exists but is unreadable, torn, or a symlink"
		if lock != nil {
			msg = fmt.Sprintf("pair lock is already held by PID %d", lock.OwnerPID)
		}
		return CascadeCloseOutcome{ExitCode: ExitLocked, Message: msg, Failures: []string{msg}}
	}
	var supersedesRunID string
	rawEvPath, leafErr := rawEvidenceLeafPath(workspaceRoot, shipmentID, featureID)
	if leafErr != nil && rawEvPath != "" {
		return CascadeCloseOutcome{
			ExitCode:     ExitLocked,
			Message:      leafErr.Error(),
			EvidencePath: strPtr(rawEvPath),
			Failures:     []string{leafErr.Error()},
		}
	}
	evPath, err := BuildEvidencePath(workspaceRoot, shipmentID, featureID)
	if err != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitInput,
			Message:  err.Error(),
			Failures: []string{err.Error()},
		}
	}
	lockMode := "classify_only"
	if replacePreClose {
		lockMode = "replace_pre_close"
	}
	pairLock, lockErr := AcquirePairLock(workspaceRoot, shipmentID, featureID, NewRunID(), lockMode)
	if lockErr != nil {
		code, msg := pairLockFailure(lockErr)
		return CascadeCloseOutcome{ExitCode: code, Message: msg, Failures: []string{msg}}
	}
	defer pairLock.Release()

	if existing, raw, exists, readErr := ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID); exists && readErr != nil {
		return CascadeCloseOutcome{
			ExitCode:     ExitLocked,
			Message:      readErr.Error(),
			EvidencePath: strPtr(evPath),
			Failures:     []string{readErr.Error()},
		}
	} else if exists {
		priorSupersedesRunID, lineageErr := extractValidSupersedesRunID(existing)
		if lineageErr != nil {
			return CascadeCloseOutcome{
				ExitCode:     ExitLocked,
				Message:      lineageErr.Error(),
				EvidencePath: strPtr(evPath),
				Failures:     []string{lineageErr.Error()},
			}
		}
		supersedesRunID = priorSupersedesRunID
		if existing["phase"] == "invoking" {
			recAvail, _ := EvaluateRecoveryAvailability("invoking", false, nil, LivenessReport{}, nil)
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           "an invoking evidence record already exists for this pair",
				EvidencePath:      strPtr(evPath),
				RecoveryAvailable: boolPtr(recAvail),
				Failures:          []string{"an invoking evidence record already exists for this pair"},
			}
		}
		if !replacePreClose {
			return CascadeCloseOutcome{
				ExitCode:     ExitInput,
				Message:      "evidence record already exists; pass --replace-pre-close to replace a pre_close record",
				EvidencePath: strPtr(evPath),
				Failures:     []string{"evidence record already exists; pass --replace-pre-close to replace a pre_close record"},
			}
		}
		if existing["phase"] == "post_close" {
			supersededRunID, outcome, refused := supersedePostClose(workspaceRoot, shipmentID, evPath, raw, existing)
			if refused {
				return outcome
			}
			supersedesRunID = supersededRunID
		} else if existing["phase"] != "pre_close" {
			return CascadeCloseOutcome{
				ExitCode:     ExitLocked,
				Message:      fmt.Sprintf("cannot replace existing evidence record in phase %v", existing["phase"]),
				EvidencePath: strPtr(evPath),
				Failures:     []string{fmt.Sprintf("cannot replace existing evidence record in phase %v", existing["phase"])},
			}
		}
	}

	preClass := gates.EvaluateShipmentCascadeEligibility(workspaceRoot, shipmentID, "")
	sim := gates.SimulateCascadeShipSemantics(workspaceRoot, shipmentID, "")
	storageRoot := gates.ResolveBacklogStorageRoot(workspaceRoot, nil)
	preSnaps := gates.CaptureMemberSnapshots(storageRoot, preClass.ManifestItemIDs)

	classifierVerdict := classifierVerdictOf(preClass)
	engineDec, probeLatency, probeErr := probeEngineSemantics(workspaceRoot, resolved.Path)
	closeSel := gates.SelectClosePath(classifierVerdict, preClass.ReasonCode, engineDec)
	delibPlan := gates.ComputeLinkedDeliberationDisposition(workspaceRoot, shipmentID, engineDec.EngineVerdict, storageRoot)
	closeSel, corruptIDs := enforceLinkedDeliberationGate(closeSel, delibPlan)
	protectedSnaps, err := captureProtectedObservationSnapshots(storageRoot, preClass, engineDec, delibPlan)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	selectedClosePath := closeSel.SelectedClosePath
	engineVerdict := engineDec.EngineVerdict
	exitCode := ExitSafeCloseSelected
	if selectedClosePath == gates.ClosePathCascade {
		exitCode = ExitOK
	}

	record := map[string]any{
		"schema_version":      1,
		"run_id":              NewRunID(),
		"shipment_id":         shipmentID,
		"feature_id":          featureID,
		"merge_commit_sha":    mergeSHA,
		"phase":               "pre_close",
		"captured_at":         UTCNow(),
		"classifier_verdict":  classifierVerdict,
		"engine_verdict":      engineVerdict,
		"selected_close_path": selectedClosePath,
		"tool": map[string]any{
			"binary_path":   resolved.Path,
			"binary_sha256": resolved.SHA256,
		},
		"pre_close": buildPreClose(preClass, sim, engineDec, probeErr, probeLatency, closeSel, delibPlan, preSnaps,
			gates.CaptureMemberSnapshots(storageRoot, preClass.OutOfManifestDescendantIDs),
			protectedSnaps),
	}
	if supersedesRunID != "" {
		record["supersedes_run_id"] = supersedesRunID
	}
	if err := checkPreClosePayloadBudget(evPath, record); err != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitInput,
			Message:  err.Error(),
			Failures: []string{err.Error()},
		}
	}

	writtenPath, err := WriteEvidenceRecord(workspaceRoot, shipmentID, featureID, record)
	if err != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitInput,
			Message:  err.Error(),
			Failures: []string{err.Error()},
		}
	}
	return CascadeCloseOutcome{
		ExitCode:          exitCode,
		Message:           linkedDeliberationGateMessage(preClass.Summary, corruptIDs),
		EvidencePath:      strPtr(writtenPath),
		PhaseWritten:      strPtr("pre_close"),
		ClassifierVerdict: strPtr(classifierVerdict),
		EngineVerdict:     strPtr(engineVerdict),
		SelectedClosePath: strPtr(selectedClosePath),
	}
}

// PrewriteCommitGraph primes the reachable commit graph in the attached process before a detached supervisor
// can inherit the repository's Git object traversal work.
func PrewriteCommitGraph(ctx context.Context, workspaceRoot string) error {
	commitGraphCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	result, err := procexec.ExecFixedArgv(commitGraphCtx, procexec.ExecSpec{
		Allowlist:     []string{"git"},
		Argv:          []string{"git", "commit-graph", "write", "--reachable"},
		Dir:           workspaceRoot,
		Env:           gates.SanitizedGitEnv(),
		WorkspaceRoot: workspaceRoot,
	})
	if err != nil {
		return fmt.Errorf("prewrite commit graph: %w", err)
	}
	if result.ExitCode != 0 {
		stderr := strings.TrimSpace(string(result.Stderr))
		if stderr == "" {
			stderr = "command failed without diagnostics"
		}
		return fmt.Errorf("prewrite commit graph: git commit-graph write --reachable exited %d: %s", result.ExitCode, stderr)
	}
	return nil
}

// ExecuteShipSubprocessFunc is an injectable seam for executing backlogit shipment ship.
var ExecuteShipSubprocessFunc = executeShipSubprocessDefault

// Detached-supervisor seams (223.003-T): injectable clock, pid, hooks, binary verification, and spawner.
var (
	// SupervisorNowFunc is the clock used for authorization expiry decisions.
	SupervisorNowFunc = func() time.Time { return time.Now().UTC() }
	// SupervisorPIDFunc reports the supervisor's own PID for AttachPairLock; tests running the supervisor
	// in-process inject the PID of a real helper process.
	SupervisorPIDFunc = os.Getpid
	// SupervisorGetwdFunc reports the supervisor's working directory for the canonical cwd == workspace check.
	SupervisorGetwdFunc = os.Getwd
	// SupervisorBeforeHandOffHook, when set, runs in the parent after the supervisor spawned and before HandOffTo.
	SupervisorBeforeHandOffHook func()
	// VerifyBinarySHA256Func re-hashes the resolved binary before the ship child spawns.
	VerifyBinarySHA256Func = verifyBinarySHA256Default
	// DetachSupervisorSpawner launches the detached supervisor and reports its PID.
	DetachSupervisorSpawner DetachSupervisorSpawnerFunc = spawnDetachedSupervisorDefault
)

// DetachSupervisorSpawnerFunc launches the detached supervisor for a run and returns its PID.
type DetachSupervisorSpawnerFunc func(workspace, shipmentID, featureID, runID string) (supervisorPID int, err error)

// newShipCommand builds the `backlogit shipment ship` command for executeShipSubprocessDefault. The command runs
// in its own process group/tree, killed on cancellation, and WaitDelay bounds Wait when a child keeps the pipes open.
func newShipCommand(ctx context.Context, argv []string, cwd string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = cwd
	configureSubprocessGroup(cmd)
	cmd.WaitDelay = KillWaitDuration
	return cmd
}

// loadEvidenceRecordMap reads and parses the evidence record at evPath, returning nil when it is missing,
// unreadable, not a regular file, oversized, or a symlink.
func loadEvidenceRecordMap(evPath string) map[string]any {
	rec, _, _, err := readVerifiedEvidenceRecord(evPath)
	if err != nil {
		return nil
	}
	return rec
}

// resolvePollPhaseWritten reports the phase a polled run actually wrote, or nil when it is unobserved.
func resolvePollPhaseWritten(j *CloseJournal, rec map[string]any) *string {
	recPhase := recordString(rec, "phase")
	switch {
	case j != nil && j.State == OutcomeNeverStarted && j.PhaseWritten != "invoking":
		return strPtr("pre_close")
	case j != nil && j.Outcome == OutcomePostWriteFailed, recPhase != nil && *recPhase == "invoking":
		return strPtr("invoking")
	case j != nil && j.PhaseWritten != "":
		return strPtr(j.PhaseWritten)
	}
	return recPhase
}

// observedField returns the journal value when recorded, else the evidence record's value, else nil.
func observedField(journalValue string, rec map[string]any, key string) *string {
	if journalValue != "" {
		return strPtr(journalValue)
	}
	return recordString(rec, key)
}

// postCloseVerdict returns the postcondition verdict recorded in a post_close evidence record, or nil.
func postCloseVerdict(rec map[string]any) *string {
	pc, _ := rec["post_close"].(map[string]any)
	return recordString(pc, "postcondition_verdict")
}

// pairLockFailure maps an AcquirePairLock error to its exit code and message.
func pairLockFailure(err error) (int, string) {
	var pErr *PersistError
	if errors.As(err, &pErr) {
		return pErr.ExitCode, pErr.Message
	}
	return ExitInput, err.Error()
}

// inspectLockedPairRecoveryAvailable reports, read-only, whether a pair that refused the lock holds a recoverable invoking record.
func inspectLockedPairRecoveryAvailable(workspaceRoot, shipmentID, featureID, evPath string) bool {
	rec, _, exists, readErr := ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)
	phase := ""
	if exists && readErr == nil && rec != nil {
		phase, _ = rec["phase"].(string)
	}
	lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)
	var liveness LivenessReport
	if lock != nil {
		liveness = CheckRecordedProcessLiveness(ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host})
	}
	available, _ := EvaluateRecoveryAvailability(phase, locked, lock, liveness, nil)
	return available && !ownerLivenessUnverified(lock, liveness)
}

// ownerLivenessUnverified reports a lock whose owner is neither alive nor provably dead (for example, a lock held
// by another host), so its owner may still be mutating and recovery must not be offered on that basis.
func ownerLivenessUnverified(lock *PairLock, liveness LivenessReport) bool {
	return lock != nil && !liveness.Alive && !liveness.ProvablyDead
}

func executeShipSubprocessDefault(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := newShipCommand(ctx, argv, cwd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() == 0 {
		// The ship child succeeded but a descendant kept the pipes open past WaitDelay: the outcome is the child's.
		// This is checked before the deadline: a child killed by the context never exits 0.
		cleanupSubprocessGroupAfterExit(cmd.Process.Pid)
		return 0, stdout.String(), stderr.String(), false
	}
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return 124, stdout.String(), stderr.String(), true
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			// A descendant holding the output pipes can outlive a child that exited non-zero; the timeout path is
			// already covered by the platform Cancel.
			if cmd.Process != nil {
				cleanupSubprocessGroupAfterExit(cmd.Process.Pid)
			}
			return exitErr.ExitCode(), stdout.String(), stderr.String(), false
		}
		return 127, stdout.String(), err.Error(), false
	}
	// A descendant that redirected or closed its stdio can outlive a child that exited 0 and keep mutating.
	if cmd.Process != nil {
		cleanupSubprocessGroupAfterExit(cmd.Process.Pid)
	}
	return 0, stdout.String(), stderr.String(), false
}

// RunCascadeCloseOptions configures a mutating or detached cascade-close run.
type RunCascadeCloseOptions struct {
	Workspace               string
	ShipmentID              string
	FeatureID               string
	MergeSHA                string
	ClosureMode             string
	LastCodeAffectingHead   string
	Message                 string
	Author                  string
	Resolved                ResolvedBinary
	Timeout                 int
	CallerWaitSeconds       *int
	Detach                  bool
	ApplyLinkedDispositions bool
	SessionTransitionFunc   func(context.Context) error
	RunID                   string
}

// RunCascadeClose executes the mutating (attached or detached) cascade-close workflow.
func RunCascadeClose(opts RunCascadeCloseOptions) CascadeCloseOutcome {
	if opts.Detach && opts.ApplyLinkedDispositions {
		return closeBundleFailure(ExitInput, errors.New("detached close does not support linked deliberation dispositions"))
	}
	commandSHA := opts.MergeSHA
	if opts.ClosureMode == "in_branch" {
		if opts.Detach {
			msg := `--detach is not supported with closure_mode "in_branch"`
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: msg, Failures: []string{msg}}
		}
		commandSHA = opts.LastCodeAffectingHead
	}
	if err := validateCascadeIdentifiers(opts.ShipmentID, opts.FeatureID, commandSHA, true); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	if strings.TrimSpace(opts.Message) == "" || len(opts.Message) > 1024 {
		msg := "--message must be a non-empty string of at most 1024 characters"
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: msg, Failures: []string{msg}}
	}
	if strings.TrimSpace(opts.Author) == "" || len(opts.Author) > 1024 {
		msg := "--author must be a non-empty string of at most 1024 characters"
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: msg, Failures: []string{msg}}
	}
	timeout, err := ValidateTimeout(opts.Timeout)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	if !opts.Detach && opts.CallerWaitSeconds != nil {
		margin := SupervisionMarginSeconds
		if opts.ApplyLinkedDispositions {
			margin += maxNativeDispositionSeconds
		}
		if *opts.CallerWaitSeconds < timeout+margin {
			msg := fmt.Sprintf("--caller-wait (%ds) is shorter than --timeout + %ds (%ds)", *opts.CallerWaitSeconds, margin, timeout+margin)
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: msg, Failures: []string{msg}}
		}
	}

	rawEvPath, leafErr := rawEvidenceLeafPath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	if leafErr != nil && rawEvPath != "" {
		return CascadeCloseOutcome{
			ExitCode:     ExitLocked,
			Message:      leafErr.Error(),
			EvidencePath: strPtr(rawEvPath),
			Failures:     []string{leafErr.Error()},
		}
	}
	evPath, err := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	// The detached supervisor re-executes in the workspace, so the path it receives must be absolute.
	workspaceAbs := opts.Workspace
	if opts.Detach {
		if workspaceAbs, err = filepath.Abs(opts.Workspace); err != nil {
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
		}
	}
	runID := opts.RunID
	if runID == "" {
		runID = NewRunID()
	}
	if !runIDRe.MatchString(runID) {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: "run_id must be 32 lowercase hexadecimal characters", Failures: []string{"run_id must be 32 lowercase hexadecimal characters"}}
	}
	mode := "mutating"
	if opts.Detach {
		mode = "detach"
	}
	lock, err := AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, runID, mode)
	if err != nil {
		code, msg := pairLockFailure(err)
		if code == ExitLocked {
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           msg,
				EvidencePath:      strPtr(evPath),
				RecoveryAvailable: boolPtr(inspectLockedPairRecoveryAvailable(opts.Workspace, opts.ShipmentID, opts.FeatureID, evPath)),
				Failures:          []string{msg},
			}
		}
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	defer lock.Release()

	var priorRecord map[string]any
	var supersedesRunID string
	if existing, raw, exists, readErr := ReadAndVerifyPairEvidenceRecord(evPath, opts.ShipmentID, opts.FeatureID); exists && readErr != nil {
		return CascadeCloseOutcome{ExitCode: ExitLocked, Message: readErr.Error(), EvidencePath: strPtr(evPath), Failures: []string{readErr.Error()}}
	} else if exists {
		var lineageErr error
		supersedesRunID, lineageErr = extractValidSupersedesRunID(existing)
		if lineageErr != nil {
			return CascadeCloseOutcome{ExitCode: ExitLocked, Message: lineageErr.Error(), EvidencePath: strPtr(evPath), Failures: []string{lineageErr.Error()}}
		}
		if hasRecoverableCascadeTransition(existing) {
			return resumePendingCascadeTransition(opts, evPath, existing)
		}
		priorRecord = existing
		if existing["phase"] == "invoking" || existing["phase"] == "post_close" {
			phase, _ := existing["phase"].(string)
			recAvail, _ := EvaluateRecoveryAvailability(phase, false, nil, LivenessReport{}, nil)
			message := fmt.Sprintf("existing evidence record is in phase %v", existing["phase"])
			if phase == "invoking" {
				if existing["linked_disposition_pending"] == true {
					recAvail = false // RecoverCascadeClose always refuses these records
					message = "OPERATOR_RECOVERY_REQUIRED: " + message + "; the close outcome is not provable and completion was not inferred; " + linkedCloseUnprovableGuidance
				} else {
					message = "OPERATOR_RECOVERY_REQUIRED: " + message + "; run gsd shipment cascade-close --recover"
				}
			}
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           message,
				EvidencePath:      strPtr(evPath),
				RecoveryAvailable: boolPtr(recAvail),
				Failures:          []string{message},
			}
		}
		if len(raw) > MaxPreCloseEvidenceJSONBytes {
			return CascadeCloseOutcome{
				ExitCode:     ExitLocked,
				Message:      fmt.Sprintf("existing pre_close evidence record exceeds %d-byte pre-close limit", MaxPreCloseEvidenceJSONBytes),
				EvidencePath: strPtr(evPath),
				Failures:     []string{fmt.Sprintf("existing pre_close evidence record exceeds %d-byte pre-close limit", MaxPreCloseEvidenceJSONBytes)},
			}
		}
	}

	preClass := gates.EvaluateShipmentCascadeEligibility(opts.Workspace, opts.ShipmentID, "")
	sim := gates.SimulateCascadeShipSemantics(opts.Workspace, opts.ShipmentID, "")
	storageRoot := gates.ResolveBacklogStorageRoot(opts.Workspace, nil)
	preSnaps := gates.CaptureMemberSnapshots(storageRoot, preClass.ManifestItemIDs)
	classifierVerdict := classifierVerdictOf(preClass)
	engineDec, probeLatency, probeErr := probeEngineSemantics(opts.Workspace, opts.Resolved.Path)
	if opts.ApplyLinkedDispositions {
		if probeErr != nil {
			return closeBundleFailure(ExitInput, fmt.Errorf("probe workspace Backlogit for close: %w", probeErr))
		}
		if err := backlogexec.VerifyCloseBuild(engineDec.Version, engineDec.Commit, opts.Resolved.SHA256); err != nil {
			return closeBundleFailure(ExitInput, err)
		}
	}
	closeSel := gates.SelectClosePath(classifierVerdict, preClass.ReasonCode, engineDec)
	delibPlan := gates.ComputeLinkedDeliberationDisposition(opts.Workspace, opts.ShipmentID, engineDec.EngineVerdict, storageRoot)
	closeSel, corruptIDs := enforceLinkedDeliberationGate(closeSel, delibPlan)
	outSnaps := gates.CaptureMemberSnapshots(storageRoot, preClass.OutOfManifestDescendantIDs)
	delibSnaps := gates.CaptureMemberSnapshots(storageRoot, delibPlan.DeliberationIDs())
	protectedSnaps, err := captureProtectedObservationSnapshots(storageRoot, preClass, engineDec, delibPlan)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	preClose := buildPreClose(preClass, sim, engineDec, probeErr, probeLatency, closeSel, delibPlan, preSnaps, outSnaps, protectedSnaps)
	engineVerdict := engineDec.EngineVerdict

	driftOutcome := func() CascadeCloseOutcome {
		return CascadeCloseOutcome{
			ExitCode:          ExitRevalidationDrift,
			Message:           "HALT — cascade pre-invocation revalidation drift detected",
			EvidencePath:      strPtr(evPath),
			ClassifierVerdict: strPtr(classifierVerdict),
			EngineVerdict:     strPtr(engineVerdict),
			SelectedClosePath: strPtr(closeSel.SelectedClosePath),
			Failures:          []string{"HALT — cascade pre-invocation revalidation drift detected"},
		}
	}

	// A prior pre_close record that selected cascade must still hold under a fresh classification and probe.
	if priorSem, selectedCascade := priorCascadeSelection(priorRecord); selectedCascade {
		if closeSel.SelectedClosePath != gates.ClosePathCascade || !engineSemanticsMatchPrior(priorSem, engineDec) {
			return driftOutcome()
		}
	}

	if closeSel.SelectedClosePath != gates.ClosePathCascade {
		record := map[string]any{
			"schema_version":      1,
			"run_id":              runID,
			"shipment_id":         opts.ShipmentID,
			"feature_id":          opts.FeatureID,
			"merge_commit_sha":    opts.MergeSHA,
			"phase":               "pre_close",
			"captured_at":         UTCNow(),
			"classifier_verdict":  classifierVerdict,
			"engine_verdict":      engineVerdict,
			"selected_close_path": closeSel.SelectedClosePath,
			"pre_close":           preClose,
		}
		applyClosureIdentity(record, opts.ClosureMode, commandSHA, supersedesRunID)
		if err := checkPreClosePayloadBudget(evPath, record); err != nil {
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
		}
		written, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
		if err != nil {
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
		}
		return CascadeCloseOutcome{
			ExitCode:          ExitSafeCloseSelected,
			Message:           linkedDeliberationGateMessage(preClass.Summary, corruptIDs),
			EvidencePath:      strPtr(written),
			PhaseWritten:      strPtr("pre_close"),
			ClassifierVerdict: strPtr(classifierVerdict),
			EngineVerdict:     strPtr(engineVerdict),
			SelectedClosePath: strPtr(closeSel.SelectedClosePath),
		}
	}

	// Revalidate classification, deliberation plan, and engine identity before invoking
	reDec, _, reProbeErr := probeEngineSemantics(opts.Workspace, opts.Resolved.Path)
	if reProbeErr != nil || !sameEngineIdentity(engineDec, reDec) {
		return driftOutcome()
	}
	reClass := gates.EvaluateShipmentCascadeEligibility(opts.Workspace, opts.ShipmentID, "")
	if !reClass.EligibleForCascadeShip || reClass.ReasonCode != preClass.ReasonCode {
		return driftOutcome()
	}
	rePlan := gates.ComputeLinkedDeliberationDisposition(opts.Workspace, opts.ShipmentID, engineVerdict, storageRoot)
	if !reflect.DeepEqual(delibPlan, rePlan) {
		return driftOutcome()
	}
	overhead := cascadeFinalOverheadEstimate
	if opts.ApplyLinkedDispositions {
		digests := make(map[string]string, len(delibSnaps))
		for _, snapshot := range delibSnaps {
			digests[snapshot.ItemID] = snapshot.SHA256
		}
		for _, entry := range delibPlan.Entries {
			if nativeDispositionCandidate(entry) &&
				(entry.PlannedRecordSHA256() == "" || digests[entry.DeliberationID] != entry.PlannedRecordSHA256()) {
				return driftOutcome()
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), engineProbeTimeout)
		preflight, err := preflightNativeDispositions(ctx, storageRoot, delibPlan, preClass.ManifestItemIDs, opts.Resolved.SHA256)
		cancel()
		if err != nil {
			return closeBundleFailure(ExitInput, fmt.Errorf("preflight backlog evidence before archival: %w", err))
		}
		preClose["outside_shipment_sha256"] = preflight.OutsideSHA
		preClose["stash_observation"] = preflight.Stash.ToMap()
		overhead += preflight.Reserve
	}

	if _, statErr := os.Stat(filepath.Join(opts.Workspace, ".git")); statErr == nil {
		if err := PrewriteCommitGraph(context.Background(), opts.Workspace); err != nil {
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), EvidencePath: strPtr(evPath), Failures: []string{err.Error()}}
		}
	}

	shipArgv := []string{opts.Resolved.Path, "shipment", "ship", opts.ShipmentID, "--sha", commandSHA, "--message", opts.Message, "--author", opts.Author}
	if opts.ApplyLinkedDispositions {
		shipArgv = append(shipArgv, "--no-update-check")
	}
	invokingRecord := map[string]any{
		"schema_version":      1,
		"run_id":              runID,
		"shipment_id":         opts.ShipmentID,
		"feature_id":          opts.FeatureID,
		"merge_commit_sha":    opts.MergeSHA,
		"phase":               "invoking",
		"captured_at":         UTCNow(),
		"classifier_verdict":  "CASCADE",
		"engine_verdict":      engineVerdict,
		"selected_close_path": "cascade",
		"tool":                map[string]any{"binary_path": opts.Resolved.Path, "binary_sha256": opts.Resolved.SHA256},
		"argv_sha256":         ArgvSHA256(shipArgv),
		"argv_match":          true,
		"pre_close":           preClose,
	}
	if opts.ApplyLinkedDispositions {
		invokingRecord["linked_disposition_pending"] = true
	}
	applyClosureIdentity(invokingRecord, opts.ClosureMode, commandSHA, supersedesRunID)
	if err := checkCascadeFinalSizeBudget(evPath, invokingRecord, preClose, overhead); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	if opts.ApplyLinkedDispositions {
		if err := VerifyBinarySHA256Func(opts.Resolved.Path, opts.Resolved.SHA256); err != nil {
			return closeBundleFailure(ExitInput, fmt.Errorf("verify workspace Backlogit before archival: %w", err))
		}
	}
	journal, jDir, err := CreateJournal(opts.Workspace, opts.ShipmentID, opts.FeatureID, commandSHA, mode, timeout, opts.CallerWaitSeconds, shipArgv)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	// The journal, the evidence records, and the pair lock must all name one run: the detached supervisor attaches
	// to the lock by the run id it reads from the journal.
	journal.RunID = runID
	if err := SaveJournal(jDir, journal); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), JournalPath: strPtr(jDir), Failures: []string{err.Error()}}
	}

	if opts.Detach {
		clearHandshakeFiles(jDir)
	}

	if _, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, invokingRecord); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), JournalPath: strPtr(jDir), Failures: []string{err.Error()}}
	}

	state := cascadeRunState{
		opts: opts, shipArgv: shipArgv, timeout: timeout, journal: journal, jDir: jDir, evPath: evPath,
		engineVerdict: engineVerdict, capturedAt: invokingRecord["captured_at"], preCloseRecord: preClose,
		preClass: preClass, sim: sim, delibPlan: delibPlan, preSnaps: preSnaps, outSnaps: outSnaps, delibSnaps: delibSnaps, storageRoot: storageRoot,
		supersedesRunID: supersedesRunID,
	}
	if opts.Detach {
		return launchDetachedSupervisor(state, lock, workspaceAbs, probeLatency)
	}
	return executeSupervisedClose(state)
}

// nativeDispositionExec runs the Backlogit commands for linked dispositions; tests substitute a fake engine.
var nativeDispositionExec = procexec.ExecFixedArgv

// cascadeRunState carries everything the supervised close needs once the invoking evidence record is durable.
type cascadeRunState struct {
	opts            RunCascadeCloseOptions
	shipArgv        []string
	timeout         int
	journal         *CloseJournal
	jDir            string
	evPath          string
	engineVerdict   string
	capturedAt      any
	preCloseRecord  any
	preClass        gates.CascadeEligibilityResult
	sim             gates.EngineSemanticsSimulation
	delibPlan       gates.DispositionPlanResult
	preSnaps        []gates.MemberEvidenceSnapshot
	outSnaps        []gates.MemberEvidenceSnapshot
	delibSnaps      []gates.MemberEvidenceSnapshot
	storageRoot     string
	supersedesRunID string
}

func applyClosureIdentity(rec map[string]any, closureMode, commandSHA, supersedesRunID string) {
	if supersedesRunID != "" {
		rec["supersedes_run_id"] = supersedesRunID
	}
	if closureMode == "in_branch" {
		rec["closure_mode"] = "in_branch"
		rec["last_code_affecting_head"] = commandSHA
		rec["merge_commit_sha"] = nil
	}
}

func shortObsDigest(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// verifyObservationSetInvariance compares the post-close state of every artifact in pre_close.observation_set
// against its pre-close snapshot, returning mutation descriptions for any modified, moved, or missing artifact.
func verifyObservationSetInvariance(storageRoot string, preCloseRecord any) []string {
	preClose, ok := preCloseRecord.(map[string]any)
	if !ok || preClose == nil {
		return nil
	}
	obsRaw, present := preClose["observation_set"]
	if !present || obsRaw == nil {
		return nil
	}

	var entries []map[string]any
	switch typed := obsRaw.(type) {
	case []map[string]any:
		entries = typed
	case []any:
		entries = make([]map[string]any, 0, len(typed))
		for _, item := range typed {
			m, isMap := item.(map[string]any)
			if !isMap {
				return []string{"Protected observation_set entry is malformed (expected object)."}
			}
			entries = append(entries, m)
		}
	default:
		return []string{"Protected observation_set is malformed (expected array)."}
	}
	if len(entries) == 0 {
		return nil
	}

	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		id, _ := e["item_id"].(string)
		id = strings.TrimSpace(id)
		if id == "" {
			return []string{"Protected observation_set entry is missing item_id."}
		}
		ids = append(ids, id)
	}
	postSnaps := gates.CaptureMemberSnapshots(storageRoot, ids)
	postByID := make(map[string]gates.MemberEvidenceSnapshot, len(postSnaps))
	for _, s := range postSnaps {
		postByID[s.ItemID] = s
	}

	var mutations []string
	for _, e := range entries {
		id := strings.TrimSpace(e["item_id"].(string))
		preLoc, _ := e["location"].(string)
		preSHA, _ := e["sha256"].(string)
		postSnap, found := postByID[id]
		if !found {
			mutations = append(mutations, fmt.Sprintf("Protected observation_set artifact '%s' could not be re-observed post-close.", id))
			continue
		}
		if postSnap.Location != preLoc || postSnap.SHA256 != preSHA {
			mutations = append(mutations, fmt.Sprintf(
				"Protected observation_set artifact '%s' was unexpectedly mutated during cascade close (location %s -> %s, sha256 %s -> %s).",
				id, preLoc, postSnap.Location, shortObsDigest(preSHA), shortObsDigest(postSnap.SHA256),
			))
		}
	}
	return mutations
}

// executeSupervisedClose runs `backlogit shipment ship` and finalizes the post_close evidence and journal. It runs
// in-process for an attached close and inside the detached supervisor for a detached one; the caller holds the pair lock.
func executeSupervisedClose(s cascadeRunState) CascadeCloseOutcome {
	opts, shipArgv, timeout, journal, jDir, evPath := s.opts, s.shipArgv, s.timeout, s.journal, s.jDir, s.evPath
	preClass, sim, delibPlan, storageRoot, engineVerdict := s.preClass, s.sim, s.delibPlan, s.storageRoot, s.engineVerdict
	preSnaps, outSnaps, delibSnaps := s.preSnaps, s.outSnaps, s.delibSnaps

	startedAt := UTCNow()
	journal.State = "spawned"
	journal.StartedAtUTC = startedAt
	// The spawned state must be durable before the irreversible archival can start.
	if err := SaveJournal(jDir, journal); err != nil {
		message := fmt.Sprintf("publish the spawned journal before invoking Backlogit: %v; Backlogit was not launched and nothing was changed", err)
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: message, JournalPath: strPtr(jDir), Failures: []string{message}}
	}

	t0 := time.Now()
	preShipmentSHA256 := ObserveShipmentState(storageRoot, opts.ShipmentID, nil).ShipmentSHA256
	rc, stdout, stderr, timedOut := ExecuteShipSubprocessFunc(shipArgv, opts.Workspace, time.Duration(timeout)*time.Second)
	durMs := float64(time.Since(t0).Microseconds()) / 1000.0
	finishedAt := UTCNow()

	stdoutTruncated, _ := WriteCappedStream(filepath.Join(jDir, "stdout.raw"), stdout)
	stderrTruncated, _ := WriteCappedStream(filepath.Join(jDir, "stderr.raw"), stderr)

	bundle, err := gates.BuildCascadeEvidenceBundle(gates.BuildCascadeEvidenceOptions{
		Workspace:                 opts.Workspace,
		ShipmentID:                opts.ShipmentID,
		VerificationMode:          "execute_cascade_ship",
		PreClassification:         preClass,
		EngineSimulation:          sim,
		DeliberationPlan:          delibPlan,
		PreMemberSnapshots:        preSnaps,
		PreOutOfManifestSnapshots: outSnaps,
		PreDeliberationSnapshots:  delibSnaps,
		CommandExecuted:           RedactArgv(shipArgv),
		CommandExitCode:           &rc,
		CommandTimedOut:           timedOut,
		CommandDurationMs:         durMs,
		CommandStderr:             stderr,
		StorageRoot:               storageRoot,
		PreShipmentSHA256:         preShipmentSHA256,
	})
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitPostWriteFailed, Message: err.Error(), JournalPath: strPtr(jDir), Failures: []string{err.Error()}}
	}
	if obsMutations := verifyObservationSetInvariance(storageRoot, s.preCloseRecord); len(obsMutations) > 0 {
		obsMutations = boundDiagnosticStrings(obsMutations, 64, 512)
		bundle.Passed = false
		bundle.MemberMutationsDetected = boundDiagnosticStrings(append(bundle.MemberMutationsDetected, obsMutations...), 64, 512)
		if bundle.FailureDiagnosisCode == "" || bundle.FailureDiagnosisCode == "NONE" {
			bundle.FailureDiagnosisCode = "POSTCONDITION_MEMBER_MUTATED"
		}
		bundle.Summary = strings.TrimSpace(bundle.Summary + " " + strings.Join(obsMutations, " "))
		if len(bundle.Summary) > 8192 {
			bundle.Summary = bundle.Summary[:8192] + "...[truncated]"
		}
	}

	postVerdict := "fail"
	if !timedOut && rc == 0 && bundle.Passed {
		postVerdict = "pass"
	}
	var transitionErr error
	finalExit, jOutcome := DeriveCloseExitCode("post_close", timedOut, &rc, postVerdict, false, false)
	mutationState := deriveMutationState(finalExit, rc, timedOut, bundle)
	if postVerdict == "pass" {
		mutationState = "completed"
	}

	postCloseRecord := map[string]any{
		"schema_version":      1,
		"run_id":              journal.RunID,
		"shipment_id":         opts.ShipmentID,
		"feature_id":          opts.FeatureID,
		"merge_commit_sha":    opts.MergeSHA,
		"phase":               "post_close",
		"captured_at":         s.capturedAt,
		"classifier_verdict":  "CASCADE",
		"engine_verdict":      engineVerdict,
		"selected_close_path": "cascade",
		"mutation_state":      mutationState,
		"pre_close":           s.preCloseRecord,
		"invocation": map[string]any{
			"started_at":       startedAt,
			"finished_at":      finishedAt,
			"exit_code":        rc,
			"timed_out":        timedOut,
			"duration_ms":      bundle.CommandDurationMs,
			"stdout_truncated": stdoutTruncated,
			"stderr_truncated": stderrTruncated,
		},
		"post_close": map[string]any{
			"postcondition_verdict": postVerdict,
			"parse_error":           nil,
			"bundle":                bundle.ToMap(),
		},
	}
	applyClosureIdentity(postCloseRecord, opts.ClosureMode, shipArgv[5], s.supersedesRunID)
	post := postCloseRecord["post_close"].(map[string]any)
	if postVerdict == "pass" && opts.ApplyLinkedDispositions {
		p := &nativeDispositionProgress{Backlog: filepath.Base(storageRoot), Plan: delibPlan}
		post["postcondition_verdict"] = "fail"
		postCloseRecord["mutation_state"] = "indeterminate"
		postCloseRecord["tool"] = map[string]any{"binary_sha256": opts.Resolved.SHA256}
		ctx, cancel := context.WithTimeout(context.Background(), nativeDispositionBudget(delibPlan))
		defer cancel()
		return finishNativeDispositions(ctx, opts, storageRoot, evPath, postCloseRecord, p, nativeDispositionExec)
	}
	if postVerdict == "pass" && opts.SessionTransitionFunc != nil {
		pendingPath, pendingErr := persistPendingCascadeTransition(opts, postCloseRecord, journal, jDir, nil)
		if pendingErr != nil {
			finalExit = ExitPostWriteFailed
			journal.State = "failed"
			journal.Outcome = OutcomePostWriteFailed
			journal.ExitCode = &finalExit
			journal.PhaseWritten = "invoking"
			journal.PostconditionVerdict = ""
			_ = SaveJournal(jDir, journal)
			return CascadeCloseOutcome{
				ExitCode: finalExit, Message: pendingErr.Error(), EvidencePath: strPtr(evPath),
				JournalPath: strPtr(jDir), PhaseWritten: strPtr("invoking"),
				ClassifierVerdict: strPtr("CASCADE"), EngineVerdict: strPtr(engineVerdict),
				SelectedClosePath: strPtr("cascade"), Failures: []string{pendingErr.Error()},
			}
		}
		evPath = pendingPath
		transitionErr = opts.SessionTransitionFunc(context.Background())
		if transitionErr != nil {
			return finalizeCascadeTransitionFailure(opts, postCloseRecord, evPath, journal, jDir, transitionErr)
		}
		post["session_transition"] = "complete"
		delete(post, "session_transition_error")
		delete(post, "failures")
		postCloseRecord["completed_at"] = UTCNow()
	} else if postVerdict == "pass" {
		post["session_transition"] = "not_applicable"
	}

	switch {
	case timedOut:
		journal.State = "timed_out"
	case finalExit != ExitOK:
		journal.State = "failed"
	default:
		journal.State = "complete"
	}

	writtenPath, writeErr := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, postCloseRecord)
	if writeErr != nil {
		finalExit, jOutcome = DeriveCloseExitCode("post_close", false, nil, "", true, false)
		journal.State = "failed"
		journal.ExitCode = &finalExit
		journal.Outcome = jOutcome
		journal.PhaseWritten = "invoking"
		journal.ClassifierVerdict = "CASCADE"
		journal.EngineVerdict = engineVerdict
		journal.SelectedClosePath = "cascade"
		journal.PostconditionVerdict = ""
		_ = SaveJournal(jDir, journal)
		return CascadeCloseOutcome{
			ExitCode:          finalExit,
			Message:           writeErr.Error(),
			EvidencePath:      strPtr(evPath),
			JournalPath:       strPtr(jDir),
			PhaseWritten:      strPtr("invoking"),
			ClassifierVerdict: strPtr("CASCADE"),
			EngineVerdict:     strPtr(engineVerdict),
			SelectedClosePath: strPtr("cascade"),
			Failures:          []string{writeErr.Error()},
		}
	}

	journal.FinishedAtUTC = finishedAt
	journal.ExitCode = &finalExit
	journal.TimedOut = timedOut
	journal.Outcome = jOutcome
	journal.PhaseWritten = "post_close"
	journal.ClassifierVerdict = "CASCADE"
	journal.EngineVerdict = engineVerdict
	journal.SelectedClosePath = "cascade"
	journal.PostconditionVerdict = postVerdict
	journal.EvidencePath = writtenPath
	_ = SaveJournal(jDir, journal)
	if finalExit == ExitOK {
		_ = os.Remove(filepath.Join(jDir, "stdout.raw"))
		_ = os.Remove(filepath.Join(jDir, "stderr.raw"))
	}

	var failures []string
	if finalExit != ExitOK {
		failures = append(failures, bundle.Summary)
	}
	return CascadeCloseOutcome{
		ExitCode:             finalExit,
		Message:              bundle.Summary,
		EvidencePath:         strPtr(writtenPath),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		ClassifierVerdict:    strPtr("CASCADE"),
		EngineVerdict:        strPtr(engineVerdict),
		SelectedClosePath:    strPtr("cascade"),
		PostconditionVerdict: strPtr(postVerdict),
		Failures:             failures,
	}
}

func hasRecoverableCascadeTransition(record map[string]any) bool {
	if record["phase"] != "post_close" || record["selected_close_path"] != "cascade" {
		return false
	}
	post, _ := record["post_close"].(map[string]any)
	transition := post["session_transition"]
	return post["postcondition_verdict"] == "pass" && (transition == "pending" || transition == "complete")
}

func hasPendingCascadeTransition(record map[string]any) bool {
	if record["phase"] != "post_close" || record["selected_close_path"] != "cascade" {
		return false
	}
	post, _ := record["post_close"].(map[string]any)
	return post["postcondition_verdict"] == "pass" && post["session_transition"] == "pending"
}

func persistPendingCascadeTransition(opts RunCascadeCloseOptions, record map[string]any, journal *CloseJournal, jDir string, transitionErr error) (string, error) {
	post, ok := record["post_close"].(map[string]any)
	if !ok {
		return "", errors.New("pending CASCADE evidence is missing post_close")
	}
	post["session_transition"] = "pending"
	delete(record, "completed_at")
	message := ""
	if transitionErr != nil {
		message = shapeCloseBundleOutput(Redact(transitionErr.Error()), opts.Workspace)
		post["session_transition_error"] = message
		post["failures"] = []string{message}
	} else {
		delete(post, "session_transition_error")
		delete(post, "failures")
	}
	written, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
	if err != nil {
		return "", err
	}
	if journal != nil {
		journal.State = "transition_pending"
		journal.Outcome = "session_transition_pending"
		journal.ExitCode = nil
		journal.FinishedAtUTC = ""
		journal.PhaseWritten = "post_close"
		journal.ClassifierVerdict = "CASCADE"
		journal.EngineVerdict, _ = record["engine_verdict"].(string)
		journal.SelectedClosePath = "cascade"
		journal.PostconditionVerdict = "pass"
		journal.EvidencePath = written
		journal.Failures = nil
		if message != "" {
			journal.Failures = []string{message}
		}
		if err := SaveJournal(jDir, journal); err != nil {
			return written, err
		}
	}
	return written, nil
}

func finalizeCascadeTransitionFailure(opts RunCascadeCloseOptions, record map[string]any, evPath string, journal *CloseJournal, jDir string, cause error) CascadeCloseOutcome {
	message := shapeCloseBundleOutput(Redact(cause.Error()), opts.Workspace)
	written, err := persistPendingCascadeTransition(opts, record, journal, jDir, cause)
	if err != nil {
		message += "; cannot preserve pending transition: " + err.Error()
	} else {
		evPath = written
	}
	return CascadeCloseOutcome{
		ExitCode:             ExitPostconditionFailed,
		Message:              "CASCADE session transition pending: " + message,
		EvidencePath:         strPtr(evPath),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		ClassifierVerdict:    strPtr("CASCADE"),
		EngineVerdict:        recordString(record, "engine_verdict"),
		SelectedClosePath:    strPtr("cascade"),
		PostconditionVerdict: strPtr("pass"),
		RecoveryAvailable:    boolPtr(true),
		Failures:             []string{message},
	}
}

func resumePendingCascadeTransition(opts RunCascadeCloseOptions, evPath string, record map[string]any) CascadeCloseOutcome {
	runID, _ := record["run_id"].(string)
	jDir := JournalDir(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	journal, err := LoadJournal(jDir)
	if err != nil || journal.RunID != runID ||
		(journal.State != "transition_pending" && journal.State != "spawned" && journal.State != "complete") {
		message := "pending CASCADE transition journal does not match durable evidence"
		if err != nil {
			message += ": " + err.Error()
		}
		return CascadeCloseOutcome{
			ExitCode: ExitLocked, Message: message, EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir),
			RecoveryAvailable: boolPtr(true), Failures: []string{message},
		}
	}
	identityMatches := false
	if opts.ClosureMode == "in_branch" {
		anchor, _ := record["last_code_affecting_head"].(string)
		identityMatches = anchor == opts.LastCodeAffectingHead
	} else {
		merge, _ := record["merge_commit_sha"].(string)
		identityMatches = merge == opts.MergeSHA
	}
	if !identityMatches {
		message := "pending CASCADE transition identity does not match the retry"
		return CascadeCloseOutcome{
			ExitCode: ExitLocked, Message: message, EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir),
			RecoveryAvailable: boolPtr(true), Failures: []string{message},
		}
	}
	post := record["post_close"].(map[string]any)
	transitionComplete := post["session_transition"] == "complete"
	if opts.ApplyLinkedDispositions && ((!transitionComplete && post[nativeDispositionFinalKey] == nil) ||
		(transitionComplete && post["linked_deliberation_disposition"] == nil)) {
		return closeBundleFailureAt(ExitPostconditionFailed,
			"older close evidence lacks verified linked dispositions; reconcile explicitly without replaying shipment archival", "post_close")
	}
	if !transitionComplete && opts.SessionTransitionFunc == nil {
		message := "pending CASCADE transition requires a session transition callback on rerun"
		return CascadeCloseOutcome{
			ExitCode: ExitLocked, Message: message, EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir),
			RecoveryAvailable: boolPtr(true), Failures: []string{message},
		}
	}
	written := evPath
	if !transitionComplete {
		if final := post[nativeDispositionFinalKey]; final != nil {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(SupervisionMarginSeconds/2)*time.Second)
			err := verifyFinalNativeDispositions(ctx, opts.Workspace, opts.ShipmentID, record, final)
			cancel()
			if err != nil {
				return closeBundleFailureAt(ExitPostconditionFailed, "native closure proof changed before session finalization: "+err.Error(), "post_close")
			}
		}
		if err := opts.SessionTransitionFunc(context.Background()); err != nil {
			return finalizeCascadeTransitionFailure(opts, record, evPath, journal, jDir, err)
		}
		post["session_transition"] = "complete"
		delete(post, nativeDispositionFinalKey)
		delete(post, "session_transition_error")
		delete(post, "failures")
		record["completed_at"] = UTCNow()
		written, err = WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
		if err != nil {
			return closeBundleFailure(ExitPostWriteFailed, err)
		}
	}
	zero := ExitOK
	journal.State = "complete"
	journal.Outcome = OutcomeCompleted
	journal.ExitCode = &zero
	journal.FinishedAtUTC = UTCNow()
	journal.PhaseWritten = "post_close"
	journal.ClassifierVerdict = "CASCADE"
	journal.EngineVerdict, _ = record["engine_verdict"].(string)
	journal.SelectedClosePath = "cascade"
	journal.PostconditionVerdict = "pass"
	journal.EvidencePath = written
	journal.Failures = nil
	if err := SaveJournal(jDir, journal); err != nil {
		return closeBundleFailure(ExitPostWriteFailed, err)
	}
	return CascadeCloseOutcome{
		ExitCode: ExitOK, Message: "CASCADE session transition recovered",
		EvidencePath: strPtr(written), JournalPath: strPtr(jDir), PhaseWritten: strPtr("post_close"),
		ClassifierVerdict: strPtr("CASCADE"), EngineVerdict: recordString(record, "engine_verdict"),
		SelectedClosePath: strPtr("cascade"), PostconditionVerdict: strPtr("pass"),
		RecoveryAvailable: boolPtr(false), Recovered: true,
	}
}

// deriveMutationState classifies whether a finalized cascade run mutated the backlog: "completed" on success,
// "none" only for a non-timeout failure whose shipment record is byte-identical and still in queue/ with
// byte-identical members, else "indeterminate". A missing pre-run shipment digest proves nothing, so it is indeterminate.
func deriveMutationState(finalExit, rc int, timedOut bool, bundle gates.CascadeEvidenceBundle) string {
	if finalExit == ExitOK {
		return "completed"
	}
	if timedOut || rc == 0 || bundle.PostShipmentLocation != "queue" || len(bundle.MemberMutationsDetected) != 0 {
		return "indeterminate"
	}
	if bundle.PreShipmentSHA256 == "" || bundle.PostShipmentSHA256 != bundle.PreShipmentSHA256 {
		return "indeterminate"
	}
	if len(bundle.PreMemberSnapshots) != len(bundle.PostMemberSnapshots) {
		return "indeterminate"
	}
	post := make(map[string]gates.MemberEvidenceSnapshot, len(bundle.PostMemberSnapshots))
	for _, s := range bundle.PostMemberSnapshots {
		post[s.ItemID] = s
	}
	for _, pre := range bundle.PreMemberSnapshots {
		if p, ok := post[pre.ItemID]; !ok || p.SHA256 != pre.SHA256 || p.Location != pre.Location {
			return "indeterminate"
		}
	}
	return "none"
}

// closeExitFromEvidence derives a polled run's exit code from a post_close evidence record when no journal is
// readable. The child's recorded timed_out and exit_code facts are required: a recorded timeout or non-zero exit is
// indeterminate, and so are missing facts, so neither success nor a postcondition failure is ever guessed. A record
// written by --recover carries no child facts when the journal was partial; its postcondition verdict was observed
// directly, so it is derived the way recovery derived it.
func closeExitFromEvidence(rec map[string]any, verdict string) (int, string) {
	inv, _ := rec["invocation"].(map[string]any)
	timedOut, timedOutKnown := inv["timed_out"].(bool)
	exitCode, exitCodeKnown := inv["exit_code"].(float64)
	if timedOutKnown && timedOut {
		return DeriveCloseExitCode("post_close", true, nil, verdict, false, false)
	}
	if exitCodeKnown && exitCode != 0 {
		code := int(exitCode)
		return DeriveCloseExitCode("post_close", false, &code, verdict, false, false)
	}
	if timedOutKnown && exitCodeKnown {
		code := int(exitCode)
		return DeriveCloseExitCode("post_close", false, &code, verdict, false, false)
	}
	if recovery, _ := rec["recovery"].(map[string]any); recovery["recovered"] == true {
		return DeriveCloseExitCode("post_close", false, nil, verdict, false, false)
	}
	return ExitInvocationIndeterminate, OutcomeInvocationFailed
}

var pollIsProcessAliveFunc = IsProcessAlive

// postCloseFailures returns the failure diagnostics recorded in a post_close evidence record: an explicit
// post_close.failures list when present, otherwise the cascade evidence bundle summary that executeSupervisedClose
// writes for a failed run (a passing run records none).
func postCloseFailures(rec map[string]any) []string {
	postClose, _ := rec["post_close"].(map[string]any)
	var failures []string
	recorded, _ := postClose["failures"].([]any)
	for _, failure := range recorded {
		if message, ok := failure.(string); ok {
			failures = append(failures, message)
		}
	}
	if len(failures) > 0 {
		return failures
	}
	if verdict, _ := postClose["postcondition_verdict"].(string); verdict == "pass" {
		return nil
	}
	if bundle, _ := postClose["bundle"].(map[string]any); bundle != nil {
		if summary, _ := bundle["summary"].(string); strings.TrimSpace(summary) != "" {
			return []string{summary}
		}
	}
	return nil
}

// pollTerminalFromWrapperRecords derives a terminal outcome for a run whose journal still reads running after the
// wrapper exited, from the wrapper's own terminal records: exit.json (matching the journal's run, terminal state)
// first, then a post_close evidence record. It never guesses: absent, torn, foreign-run, or non-terminal records
// report ok=false so the caller falls through to the exit 7 recovery offer.
func pollTerminalFromWrapperRecords(jDir, evPath, runID string, rec map[string]any, phaseWritten, classifier, engine, selected *string) (CascadeCloseOutcome, bool) {
	// A linked journal directory is untrusted (LoadJournal refuses it); never read wrapper records through it.
	if backlogroot.IsSymlinkOrReparsePoint(jDir) {
		return CascadeCloseOutcome{}, false
	}
	var exit ExitRecord
	var exitRaw map[string]any
	exitErr := readTrustedJSON(filepath.Join(jDir, ExitFileName), &exit)
	if exitErr == nil {
		exitErr = readTrustedJSON(filepath.Join(jDir, ExitFileName), &exitRaw)
	}
	// A terminal exit record must carry an explicit integer exit_code: an omitted or null value would decode to 0
	// and fabricate success.
	recordedCode, codeIsNumber := exitRaw["exit_code"].(float64)
	codeExplicit := codeIsNumber && recordedCode == float64(int(recordedCode))
	haveExit := exitErr == nil && codeExplicit && runID != "" && exit.RunID == runID && TerminalJournalStates[exit.State]
	// A post_close evidence record from another run (a superseded or stale record) is never this run's result.
	havePostClose := rec["phase"] == "post_close" && !hasPendingCascadeTransition(rec) &&
		runID != "" && rec["run_id"] == runID
	if !haveExit && !havePostClose {
		return CascadeCloseOutcome{}, false
	}
	var verdict *string
	var failures []string
	if havePostClose {
		verdict = postCloseVerdict(rec)
		failures = postCloseFailures(rec)
	}
	out := CascadeCloseOutcome{
		EvidencePath:         strPtr(evPath),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         phaseWritten,
		ClassifierVerdict:    classifier,
		EngineVerdict:        engine,
		SelectedClosePath:    selected,
		PostconditionVerdict: verdict,
		RecoveryAvailable:    boolPtr(false),
		Failures:             failures,
	}
	// Same-run evidence supplies the classifier, engine, and close-path facts (and the phase when the exit record
	// carries none) that a nil/unobserved caller argument would otherwise lose. A foreign-run record never does.
	sameRunEvidence := runID != "" && rec["run_id"] == runID
	if sameRunEvidence {
		if out.ClassifierVerdict == nil {
			out.ClassifierVerdict = recordString(rec, "classifier_verdict")
		}
		if out.EngineVerdict == nil {
			out.EngineVerdict = recordString(rec, "engine_verdict")
		}
		if out.SelectedClosePath == nil {
			out.SelectedClosePath = recordString(rec, "selected_close_path")
		}
		if out.PhaseWritten == nil {
			out.PhaseWritten = recordString(rec, "phase")
		}
	}
	if haveExit {
		out.ExitCode = exit.ExitCode
		out.Message = fmt.Sprintf("derived from terminal exit record (state %s)", exit.State)
		out.OutcomeSource = strPtr("exit_record")
		if exit.PhaseWritten != "" {
			out.PhaseWritten = strPtr(exit.PhaseWritten)
		}
		if len(out.Failures) == 0 {
			out.Failures = exit.Failures
		}
		// A never_started run whose recorded phase is still invoking (evidence rollback and the final journal
		// save both failed) is an unresolved invocation: keep the recovery path visible, as the journal-based
		// never_started branch does.
		out.RecoveryAvailable = boolPtr(exit.State == OutcomeNeverStarted && derefString(out.PhaseWritten) == "invoking")
		return out, true
	}
	ec, _ := closeExitFromEvidence(rec, derefString(verdict))
	out.ExitCode = ec
	out.Message = "derived from post_close evidence record"
	out.OutcomeSource = strPtr("evidence_record")
	out.PhaseWritten = strPtr("post_close")
	return out, true
}

// PollCascadeClose implements read-only polling of a supervised cascade-close run.
func PollCascadeClose(workspaceRoot, shipmentID, featureID string, waitSeconds int) CascadeCloseOutcome {
	if err := validateCascadeIdentifiers(shipmentID, featureID, "", false); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	jDir := JournalDir(workspaceRoot, shipmentID, featureID)
	rawEvPath, leafErr := rawEvidenceLeafPath(workspaceRoot, shipmentID, featureID)
	if leafErr != nil && rawEvPath != "" {
		return CascadeCloseOutcome{
			ExitCode:          ExitLocked,
			Message:           leafErr.Error(),
			EvidencePath:      strPtr(rawEvPath),
			JournalPath:       strPtr(jDir),
			RecoveryAvailable: boolPtr(false),
			Failures:          []string{leafErr.Error()},
		}
	}
	evPath, _ := BuildEvidencePath(workspaceRoot, shipmentID, featureID)

	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	wrapperExited := false
	// knownRunID is the run identity of the last journal that loaded; terminal evidence read after the journal
	// later becomes unreadable must still belong to that run.
	knownRunID := ""
	readEvidenceBounded := func() (map[string]any, bool, error) {
		for attempt := 0; attempt < 5; attempt++ {
			rec, _, exists, readErr := ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)
			if errors.Is(readErr, errEvidenceRecordReplacedDuringRead) {
				time.Sleep(20 * time.Millisecond)
				continue
			}
			return rec, exists, readErr
		}
		rec, _, exists, readErr := ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)
		return rec, exists, readErr
	}

	for {
		j, err := LoadJournal(jDir)
		if err != nil {
			rec, exists, readErr := readEvidenceBounded()
			if exists && readErr != nil {
				return CascadeCloseOutcome{
					ExitCode:          ExitLocked,
					Message:           readErr.Error(),
					EvidencePath:      strPtr(evPath),
					JournalPath:       strPtr(jDir),
					RecoveryAvailable: boolPtr(false),
					Failures:          []string{readErr.Error()},
				}
			}
			phase := rec["phase"]
			if phase == "post_close" && knownRunID != "" && rec["run_id"] != knownRunID {
				phase = "foreign_run_post_close"
			}
			// The journal became unreadable after it was loaded: a same-run terminal exit.json (or same-run
			// post_close evidence) still carries the recorded outcome and diagnostics.
			if knownRunID != "" && phase != "post_close" {
				if out, ok := pollTerminalFromWrapperRecords(jDir, evPath, knownRunID, rec, nil, nil, nil, nil); ok {
					return out
				}
			}
			switch phase {
			case "post_close":
				verdict := postCloseVerdict(rec)
				ec, _ := closeExitFromEvidence(rec, derefString(verdict))
				failures := postCloseFailures(rec)
				return CascadeCloseOutcome{
					ExitCode:             ec,
					Message:              "derived from post_close evidence record",
					EvidencePath:         strPtr(evPath),
					JournalPath:          strPtr(jDir),
					PhaseWritten:         strPtr("post_close"),
					ClassifierVerdict:    recordString(rec, "classifier_verdict"),
					EngineVerdict:        recordString(rec, "engine_verdict"),
					SelectedClosePath:    recordString(rec, "selected_close_path"),
					PostconditionVerdict: verdict,
					OutcomeSource:        strPtr("evidence_record"),
					RecoveryAvailable:    boolPtr(false),
					Failures:             failures,
				}
			case "invoking":
				lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)
				var liveness LivenessReport
				if lock != nil {
					liveness = CheckRecordedProcessLiveness(ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host})
				}
				recoverable, _ := EvaluateRecoveryAvailability("invoking", locked, lock, liveness, nil)
				if !recoverable || ownerLivenessUnverified(lock, liveness) {
					if time.Now().Before(deadline) {
						time.Sleep(100 * time.Millisecond)
						continue
					}
					return CascadeCloseOutcome{
						ExitCode:          ExitStarted,
						Message:           "supervised run is still running",
						EvidencePath:      strPtr(evPath),
						JournalPath:       strPtr(jDir),
						PhaseWritten:      strPtr("invoking"),
						ClassifierVerdict: recordString(rec, "classifier_verdict"),
						EngineVerdict:     recordString(rec, "engine_verdict"),
						SelectedClosePath: recordString(rec, "selected_close_path"),
						RecoveryAvailable: boolPtr(false),
					}
				}
				return CascadeCloseOutcome{
					ExitCode:          ExitLocked,
					Message:           "invoking record found with dead or absent lock owner; recovery available",
					EvidencePath:      strPtr(evPath),
					JournalPath:       strPtr(jDir),
					PhaseWritten:      strPtr("invoking"),
					ClassifierVerdict: recordString(rec, "classifier_verdict"),
					EngineVerdict:     recordString(rec, "engine_verdict"),
					SelectedClosePath: recordString(rec, "selected_close_path"),
					RecoveryAvailable: boolPtr(true),
					Failures:          []string{"invoking record found with dead or absent lock owner; recovery available"},
				}
			}
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           "no readable journal or terminal evidence record found for pair",
				JournalPath:       strPtr(jDir),
				RecoveryAvailable: boolPtr(false),
				Failures:          []string{"no readable journal or terminal evidence record found for pair"},
			}
		}

		rec, exists, readErr := readEvidenceBounded()
		if exists && readErr != nil {
			allowUnreadablePostWrite := false
			if j.Outcome == OutcomePostWriteFailed && !backlogroot.IsSymlinkOrReparsePoint(evPath) {
				if info, lerr := os.Lstat(evPath); lerr == nil && info.IsDir() {
					allowUnreadablePostWrite = true
				}
			}
			if !allowUnreadablePostWrite {
				return CascadeCloseOutcome{
					ExitCode:          ExitLocked,
					Message:           readErr.Error(),
					EvidencePath:      strPtr(evPath),
					JournalPath:       strPtr(jDir),
					RecoveryAvailable: boolPtr(false),
					Failures:          []string{readErr.Error()},
				}
			}
			rec = nil
		}
		if knownRunID != "" && j.RunID != knownRunID {
			// A retry replaced the journal: the dead-wrapper observation belongs to the previous run, so the
			// new run's wrapper must be probed afresh.
			wrapperExited = false
		}
		knownRunID = j.RunID
		phaseWritten := resolvePollPhaseWritten(j, rec)
		classifier := observedField(j.ClassifierVerdict, rec, "classifier_verdict")
		engine := observedField(j.EngineVerdict, rec, "engine_verdict")
		selected := observedField(j.SelectedClosePath, rec, "selected_close_path")

		if j.State == OutcomeNeverStarted || j.Outcome == OutcomeNeverStarted {
			message, failures := neverStartedMessage, []string{neverStartedMessage}
			if len(j.Failures) > 0 {
				message, failures = j.Failures[0], j.Failures
			}
			return CascadeCloseOutcome{
				ExitCode:          ExitInput,
				Message:           message,
				EvidencePath:      strPtr(evPath),
				JournalPath:       strPtr(jDir),
				PhaseWritten:      phaseWritten,
				ClassifierVerdict: classifier,
				EngineVerdict:     engine,
				SelectedClosePath: selected,
				OutcomeSource:     strPtr("journal_outcome"),
				RecoveryAvailable: boolPtr(j.PhaseWritten == "invoking"),
				Failures:          failures,
			}
		}

		if TerminalJournalStates[j.State] && j.ExitCode != nil {
			var evPtr *string
			if j.EvidencePath != "" {
				evPtr = strPtr(j.EvidencePath)
			} else if evPath != "" {
				evPtr = strPtr(evPath)
			}
			postVerdict := postCloseVerdict(rec)
			if j.PostconditionVerdict != "" {
				postVerdict = strPtr(j.PostconditionVerdict)
			}
			return CascadeCloseOutcome{
				ExitCode:             *j.ExitCode,
				Message:              fmt.Sprintf("cascade close finished with outcome %s", j.Outcome),
				EvidencePath:         evPtr,
				JournalPath:          strPtr(jDir),
				PhaseWritten:         phaseWritten,
				ClassifierVerdict:    classifier,
				EngineVerdict:        engine,
				SelectedClosePath:    selected,
				PostconditionVerdict: postVerdict,
				OutcomeSource:        strPtr("journal_outcome"),
				RecoveryAvailable:    boolPtr(false),
			}
		}

		wrapperAlive := false
		if !wrapperExited {
			wrapperAlive = pollIsProcessAliveFunc(j.WrapperPID)
			if !wrapperAlive {
				// The wrapper may have finalized after the initial reads; reload once before offering recovery.
				wrapperExited = true
				continue
			}
		}
		if wrapperAlive {
			if time.Now().Before(deadline) {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			return CascadeCloseOutcome{
				ExitCode:          ExitStarted,
				Message:           "supervised run is still in progress",
				EvidencePath:      strPtr(evPath),
				JournalPath:       strPtr(jDir),
				PhaseWritten:      phaseWritten,
				ClassifierVerdict: classifier,
				EngineVerdict:     engine,
				SelectedClosePath: selected,
				RecoveryAvailable: boolPtr(false),
			}
		}

		// The wrapper wrote its terminal exit.json and/or the post_close evidence record, then exited before its
		// final SaveJournal left meta.json in a terminal state. The re-read above already reloaded meta.json, so
		// consult the other terminal records before offering recovery of a run that actually finished.
		if out, ok := pollTerminalFromWrapperRecords(jDir, evPath, j.RunID, rec, phaseWritten, classifier, engine, selected); ok {
			return out
		}

		recoverable, _ := EvaluateRecoveryAvailability(derefString(phaseWritten), false, nil, LivenessReport{}, &wrapperAlive)
		return CascadeCloseOutcome{
			ExitCode:          ExitLocked,
			Message:           "supervised wrapper process is no longer alive; recovery available",
			EvidencePath:      strPtr(evPath),
			JournalPath:       strPtr(jDir),
			PhaseWritten:      phaseWritten,
			ClassifierVerdict: classifier,
			EngineVerdict:     engine,
			SelectedClosePath: selected,
			RecoveryAvailable: boolPtr(recoverable),
			Failures:          []string{"supervised wrapper process is no longer alive; recovery available"},
		}
	}
}

// RecoverOptions holds options for RecoverCascadeClose.
type RecoverOptions struct {
	DryRun               bool
	ConfirmOwnerDead     bool
	ConfirmEngineStopped bool
}

// RecoverCascadeClose performs evidence-only recovery of an orphaned invoking record.
func RecoverCascadeClose(workspaceRoot, shipmentID, featureID string, opts RecoverOptions) CascadeCloseOutcome {
	if err := validateCascadeIdentifiers(shipmentID, featureID, "", false); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), DryRun: opts.DryRun, Failures: []string{err.Error()}}
	}
	jDir := JournalDir(workspaceRoot, shipmentID, featureID)
	rawEvPath, leafErr := rawEvidenceLeafPath(workspaceRoot, shipmentID, featureID)
	if leafErr != nil && rawEvPath != "" {
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      leafErr.Error(),
			EvidencePath: strPtr(rawEvPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{leafErr.Error()},
		}
	}
	evPath, err := BuildEvidencePath(workspaceRoot, shipmentID, featureID)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), DryRun: opts.DryRun, Failures: []string{err.Error()}}
	}

	rec, _, exists, readErr := ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)
	if !exists {
		msg := "no invoking evidence record found to recover"
		return CascadeCloseOutcome{
			ExitCode:    ExitRecoveryRefused,
			Message:     msg,
			JournalPath: strPtr(jDir),
			DryRun:      opts.DryRun,
			Recovered:   false,
			Failures:    []string{msg},
		}
	}
	if readErr != nil {
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      readErr.Error(),
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{readErr.Error()},
		}
	}
	if _, lineageErr := extractValidSupersedesRunID(rec); lineageErr != nil {
		return CascadeCloseOutcome{
			ExitCode:     ExitLocked,
			Message:      lineageErr.Error(),
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{lineageErr.Error()},
		}
	}
	if hasPendingCascadeTransition(rec) {
		if post, _ := rec["post_close"].(map[string]any); post[nativeDispositionFinalKey] != nil {
			return recoverNativeDispositionLock(workspaceRoot, shipmentID, featureID, evPath, rec, opts)
		}
		return CascadeCloseOutcome{
			ExitCode:             ExitPostconditionFailed,
			Message:              "CASCADE mutation completed; session transition remains pending",
			EvidencePath:         strPtr(evPath),
			JournalPath:          strPtr(jDir),
			PhaseWritten:         strPtr("post_close"),
			ClassifierVerdict:    recordString(rec, "classifier_verdict"),
			EngineVerdict:        recordString(rec, "engine_verdict"),
			SelectedClosePath:    recordString(rec, "selected_close_path"),
			PostconditionVerdict: strPtr("pass"),
			RecoveryAvailable:    boolPtr(true),
			RecoveryMode:         strPtr("session_transition_pending"),
			Action:               strPtr("rerun_close_bundle_with_session_transition"),
			DryRun:               opts.DryRun,
			Failures:             postCloseFailures(rec),
		}
	}
	if hasPendingNativeDispositions(rec) {
		return recoverNativeDispositionLock(workspaceRoot, shipmentID, featureID, evPath, rec, opts)
	}
	if rec["phase"] == "invoking" && rec["linked_disposition_pending"] == true {
		msg := "native close may still require linked deliberation disposition; shipment archival alone cannot prove completion"
		return CascadeCloseOutcome{
			ExitCode: ExitRecoveryRefused, Message: msg, EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir),
			DryRun: opts.DryRun, Failures: []string{msg},
		}
	}
	if rec["phase"] != "invoking" {
		if out, cleaned := cleanupOrphanedRecoveryLock(workspaceRoot, shipmentID, featureID, evPath, jDir, rec, opts); cleaned {
			return out
		}
		msg := "existing evidence record is not in phase 'invoking'"
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      msg,
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{msg},
		}
	}

	lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)
	if locked && lock == nil && !opts.ConfirmOwnerDead {
		msg := "pair lock exists but is unreadable or torn, so its owner cannot be proven dead without --confirm-owner-dead"
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      msg,
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{msg},
		}
	}
	if locked && lock != nil {
		liveness := CheckRecordedProcessLiveness(ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host})
		if available, _ := EvaluateRecoveryAvailability("invoking", locked, lock, liveness, nil); !available {
			msg := fmt.Sprintf("lock owner PID %d is still alive; refusing recovery", lock.OwnerPID)
			return CascadeCloseOutcome{
				ExitCode:     ExitRecoveryRefused,
				Message:      msg,
				EvidencePath: strPtr(evPath),
				JournalPath:  strPtr(jDir),
				DryRun:       opts.DryRun,
				Recovered:    false,
				Failures:     []string{msg},
			}
		}
		if !liveness.ProvablyDead && !opts.ConfirmOwnerDead {
			msg := fmt.Sprintf("lock owner (%s) cannot be proven dead without --confirm-owner-dead", liveness.Reason)
			return CascadeCloseOutcome{
				ExitCode:     ExitRecoveryRefused,
				Message:      msg,
				EvidencePath: strPtr(evPath),
				JournalPath:  strPtr(jDir),
				DryRun:       opts.DryRun,
				Recovered:    false,
				Failures:     []string{msg},
			}
		}
	}

	journal, jErr := LoadJournal(jDir)
	if jErr != nil && !opts.ConfirmEngineStopped {
		msg := "journal is missing or unreadable; pass --confirm-engine-stopped to assert no backlogit shipment ship is running"
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      msg,
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{msg},
		}
	}

	recoveryMode := "postconditions_only"
	if jErr == nil {
		recoveryMode = "journal_partial"
		if TerminalJournalStates[journal.State] && journal.ExitCode != nil && journal.FinishedAtUTC != "" {
			recoveryMode = "journal_complete"
		}
	}
	var stderrTruncated, stderrUntrusted, stdoutTruncated, stdoutUntrusted bool
	if jErr == nil {
		stderrTruncated, stderrUntrusted = streamTruncated(filepath.Join(jDir, "stderr.raw"))
		stdoutTruncated, stdoutUntrusted = streamTruncated(filepath.Join(jDir, "stdout.raw"))
	}
	if (stderrTruncated || stdoutTruncated || stderrUntrusted || stdoutUntrusted) && recoveryMode == "journal_complete" {
		recoveryMode = "journal_partial"
	}

	storageRoot := gates.ResolveBacklogStorageRoot(workspaceRoot, nil)
	obs := ObserveShipmentState(storageRoot, shipmentID, nil)
	shipmentValid := obs.ShipmentLocation == "archive" && ((obs.ShipmentArchivedStatus != nil && *obs.ShipmentArchivedStatus == "shipped") || obs.ShipmentStatus == "shipped")
	postVerdict := "fail"
	if shipmentValid {
		postVerdict = "pass"
	}
	preCloseRec, _ := rec["pre_close"].(map[string]any)
	obsMutations := verifyObservationSetInvariance(storageRoot, preCloseRec)
	var recoverFailures []string
	if !shipmentValid {
		recoverFailures = append(recoverFailures, fmt.Sprintf("shipment %s not in shipped archive state (location=%s status=%s)", shipmentID, obs.ShipmentLocation, obs.ShipmentStatus))
	}
	if len(obsMutations) > 0 {
		obsMutations = boundDiagnosticStrings(obsMutations, 64, 512)
		postVerdict = "fail"
		recoverFailures = append(recoverFailures, obsMutations...)
	}
	recoverFailures = boundDiagnosticStrings(recoverFailures, 64, 512)
	finalExit, _ := DeriveCloseExitCode("post_close", false, nil, postVerdict, false, false)

	classifier, engine, selected := recordString(rec, "classifier_verdict"), recordString(rec, "engine_verdict"), recordString(rec, "selected_close_path")

	if opts.DryRun {
		return CascadeCloseOutcome{
			ExitCode:             finalExit,
			Message:              fmt.Sprintf("dry-run recovery assessed: postcondition_verdict=%s", postVerdict),
			EvidencePath:         strPtr(evPath),
			JournalPath:          strPtr(jDir),
			PhaseWritten:         strPtr("invoking"),
			ClassifierVerdict:    classifier,
			EngineVerdict:        engine,
			SelectedClosePath:    selected,
			PostconditionVerdict: strPtr(postVerdict),
			DryRun:               true,
			Recovered:            false,
			RecoveryMode:         strPtr(recoveryMode),
			Action:               strPtr("reconstruct"),
			Notes:                []string{"dry-run completed without writing"},
			Failures:             recoverFailures,
		}
	}

	// Every read-only check above has passed, so lock takeover can no longer be followed by a refusal.
	if locked {
		_, _ = TombstonePairLock(workspaceRoot, shipmentID, featureID)
	}
	runID, _ := rec["run_id"].(string)
	recLock, lockErr := AcquirePairLock(workspaceRoot, shipmentID, featureID, runID, "recover")
	if lockErr != nil {
		msg := lockErr.Error()
		code := ExitInput
		var pErr *PersistError
		if errors.As(lockErr, &pErr) {
			code = pErr.ExitCode
		}
		return CascadeCloseOutcome{
			ExitCode:     code,
			Message:      msg,
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			Failures:     []string{msg},
		}
	}
	defer recLock.Release()

	facts := map[string]any{}
	var startedAt, finishedAt, exitCode, timedOut any
	if jErr == nil && journal.StartedAtUTC != "" {
		startedAt = journal.StartedAtUTC
	}
	if recoveryMode == "journal_complete" {
		finishedAt, exitCode, timedOut = journal.FinishedAtUTC, *journal.ExitCode, journal.TimedOut
	} else {
		facts["finished_at"], facts["exit_code"], facts["timed_out"] = "unknown", "unknown", "unknown"
	}
	if stderrTruncated {
		facts["stderr_truncated"] = true
	}
	if stdoutTruncated {
		facts["stdout_truncated"] = true
	}
	if stderrUntrusted {
		facts["stderr_untrusted"] = true
	}
	if stdoutUntrusted {
		facts["stdout_untrusted"] = true
	}

	rec["phase"] = "post_close"
	rec["mutation_state"] = "indeterminate"
	rec["invocation"] = map[string]any{
		"started_at":  startedAt,
		"finished_at": finishedAt,
		"exit_code":   exitCode,
		"timed_out":   timedOut,
	}
	postCloseMap := map[string]any{
		"postcondition_verdict": postVerdict,
		"parse_error":           nil,
	}
	if len(obsMutations) > 0 && shipmentValid {
		postCloseMap["failure_diagnosis_code"] = "POSTCONDITION_MEMBER_MUTATED"
	}
	if len(recoverFailures) > 0 {
		postCloseMap["failures"] = recoverFailures
	}
	rec["post_close"] = postCloseMap
	rec["recovery"] = map[string]any{
		"mode":         recoveryMode,
		"recovered":    true,
		"recovered_at": UTCNow(),
		"facts":        facts,
	}

	written, wErr := WriteEvidenceRecord(workspaceRoot, shipmentID, featureID, rec)
	if wErr != nil {
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      wErr.Error(),
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       false,
			Recovered:    false,
			Failures:     []string{wErr.Error()},
		}
	}

	return CascadeCloseOutcome{
		ExitCode:             finalExit,
		Message:              fmt.Sprintf("recovered post_close evidence record (verdict=%s)", postVerdict),
		EvidencePath:         strPtr(written),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		ClassifierVerdict:    classifier,
		EngineVerdict:        engine,
		SelectedClosePath:    selected,
		PostconditionVerdict: strPtr(postVerdict),
		DryRun:               false,
		Recovered:            true,
		RecoveryMode:         strPtr(recoveryMode),
		Action:               strPtr("reconstruct"),
		Notes:                []string{"recovered orphaned invoking record"},
		Failures:             recoverFailures,
	}
}

// recordString returns the string value at key, or nil when absent or not a string.
func recordString(rec map[string]any, key string) *string {
	if s, ok := rec[key].(string); ok && s != "" {
		return strPtr(s)
	}
	return nil
}

// cleanupOrphanedRecoveryLock removes a "recover"-mode pair lock left behind by a --recover that crashed after
// writing post_close, but only when it belongs to that record and its owner is provably dead.
func cleanupOrphanedRecoveryLock(workspaceRoot, shipmentID, featureID, evPath, jDir string, rec map[string]any, opts RecoverOptions) (CascadeCloseOutcome, bool) {
	if rec["phase"] != "post_close" {
		return CascadeCloseOutcome{}, false
	}
	lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)
	if !locked || lock == nil || lock.Mode != "recover" || lock.RunID == "" || lock.RunID != rec["run_id"] {
		return CascadeCloseOutcome{}, false
	}
	if !CheckRecordedProcessLiveness(ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host}).ProvablyDead {
		return CascadeCloseOutcome{}, false
	}
	verdict := "fail"
	exit := ExitPostconditionFailed
	if pc, _ := rec["post_close"].(map[string]any); pc != nil && pc["postcondition_verdict"] == "pass" {
		verdict, exit = "pass", ExitOK
	}
	msg := "removed orphaned recovery lock; post_close evidence record was already written"
	if opts.DryRun {
		msg = "dry-run: orphaned recovery lock would be removed; post_close evidence record already written"
	} else {
		lock.Release()
	}
	return CascadeCloseOutcome{
		ExitCode:             exit,
		Message:              msg,
		EvidencePath:         strPtr(evPath),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		ClassifierVerdict:    recordString(rec, "classifier_verdict"),
		EngineVerdict:        recordString(rec, "engine_verdict"),
		SelectedClosePath:    recordString(rec, "selected_close_path"),
		PostconditionVerdict: strPtr(verdict),
		DryRun:               opts.DryRun,
		Action:               strPtr("cleanup_recovery_lock"),
		Notes:                []string{msg},
	}, true
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
