package gates

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
)

// Constants for P-015 cascade evidence bundles.
const (
	EvidenceSchemaVersion = "1.0.0"
	MaxStderrSnippetChars = 4000
)

var (
	// CascadeVerificationModes lists the valid verification modes for P-015 cascade closure.
	CascadeVerificationModes = map[string]bool{
		"classify_only":        true,
		"dry_run":              true,
		"execute_cascade_ship": true,
	}
	// CascadeFailureDiagnosisCodes lists the closed set of failure diagnosis codes.
	CascadeFailureDiagnosisCodes = map[string]bool{
		"NONE":                                   true,
		"PRECONDITION_BLOCKED":                   true,
		"CLI_TIMEOUT_PARTIAL_MUTATION":           true,
		"CLI_NONZERO_EXIT":                       true,
		"POSTCONDITION_SHIPMENT_IN_QUEUE":        true,
		"POSTCONDITION_SHIPMENT_MISSING":         true,
		"POSTCONDITION_ARCHIVED_STATUS_MISMATCH": true,
		"POSTCONDITION_MEMBER_MUTATED":           true,
		"POSTCONDITION_DELIBERATION_UNARCHIVED":  true,
	}
)

// MemberEvidenceSnapshot holds a single manifest member's snapshot for cascade integrity comparison.
type MemberEvidenceSnapshot struct {
	ItemID         string  `json:"item_id"`
	Location       string  `json:"location"`
	Status         string  `json:"status"`
	ArchivedStatus *string `json:"archived_status"`
	SHA256         string  `json:"sha256"`
	// BodySHA256 and ParentID are in-process only (not serialized into evidence);
	// they let the comparator verify that a tolerated feature re-archive changed
	// only engine-controlled frontmatter metadata.
	BodySHA256 string `json:"-"`
	ParentID   string `json:"-"`
}

// bodySHA256File returns the SHA-256 of the file body with frontmatter stripped
// and line endings normalized; empty when unreadable.
func bodySHA256File(path string) string {
	if path == "" || backlogroot.IsSymlinkOrReparsePoint(path) {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if strings.HasPrefix(s, "---\n") {
		if idx := strings.Index(s[4:], "\n---\n"); idx >= 0 {
			s = s[4+idx+5:]
		} else if strings.HasSuffix(s, "\n---") {
			s = ""
		}
	}
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func isTerminalStatus(s string) bool { return s == "done" || s == "shipped" }

// ToMap serializes MemberEvidenceSnapshot to a map.
func (s MemberEvidenceSnapshot) ToMap() map[string]any {
	var as any
	if s.ArchivedStatus != nil {
		as = *s.ArchivedStatus
	}
	return map[string]any{
		"item_id":         s.ItemID,
		"location":        s.Location,
		"status":          s.Status,
		"archived_status": as,
		"sha256":          s.SHA256,
	}
}

// CascadeEvidenceBundle is the complete machine-verifiable P-015 cascade evidence bundle.
type CascadeEvidenceBundle struct {
	SchemaVersion           string                   `json:"schema_version"`
	ShipmentID              string                   `json:"shipment_id"`
	VerificationMode        string                   `json:"verification_mode"`
	VerifiedAtUTC           string                   `json:"verified_at_utc"`
	Passed                  bool                     `json:"passed"`
	FailureDiagnosisCode    string                   `json:"failure_diagnosis_code"`
	PreClassification       map[string]any           `json:"pre_classification"`
	EngineSimulation        map[string]any           `json:"engine_simulation"`
	DeliberationPlan        map[string]any           `json:"deliberation_plan"`
	PreMemberSnapshots      []MemberEvidenceSnapshot `json:"pre_member_snapshots"`
	PostMemberSnapshots     []MemberEvidenceSnapshot `json:"post_member_snapshots"`
	CommandExecuted         []string                 `json:"command_executed"`
	CommandExitCode         *int                     `json:"command_exit_code"`
	CommandTimedOut         bool                     `json:"command_timed_out"`
	CommandDurationMs       float64                  `json:"command_duration_ms"`
	CommandStderrSnippet    string                   `json:"command_stderr_snippet"`
	PostShipmentLocation    string                   `json:"post_shipment_location"`
	PostShipmentStatus      string                   `json:"post_shipment_status"`
	PostShipmentArchivedSt  *string                  `json:"post_shipment_archived_status"`
	MemberMutationsDetected []string                 `json:"member_mutations_detected"`
	RemediationSteps        []string                 `json:"remediation_steps"`
	Summary                 string                   `json:"summary"`
	// PreShipmentSHA256/PostShipmentSHA256 bracket the shipment record so an in-place edit is detectable.
	PreShipmentSHA256  string `json:"pre_shipment_sha256,omitempty"`
	PostShipmentSHA256 string `json:"post_shipment_sha256,omitempty"`
	// Out-of-manifest descendant and disposition-set linked-deliberation snapshots prove byte-invariance across the cascade.
	PreOutOfManifestSnapshots  []MemberEvidenceSnapshot `json:"pre_out_of_manifest_snapshots"`
	PostOutOfManifestSnapshots []MemberEvidenceSnapshot `json:"post_out_of_manifest_snapshots"`
	PreDeliberationSnapshots   []MemberEvidenceSnapshot `json:"pre_deliberation_snapshots"`
	PostDeliberationSnapshots  []MemberEvidenceSnapshot `json:"post_deliberation_snapshots"`
}

// ToMap serializes CascadeEvidenceBundle to a map.
func (b CascadeEvidenceBundle) ToMap() map[string]any {
	status := "FAIL"
	if b.Passed {
		status = "PASS"
	}
	preSnaps := make([]map[string]any, len(b.PreMemberSnapshots))
	for i, s := range b.PreMemberSnapshots {
		preSnaps[i] = s.ToMap()
	}
	postSnaps := make([]map[string]any, len(b.PostMemberSnapshots))
	for i, s := range b.PostMemberSnapshots {
		postSnaps[i] = s.ToMap()
	}
	var exitCodeVal, postArchVal any
	if b.CommandExitCode != nil {
		exitCodeVal = *b.CommandExitCode
	}
	if b.PostShipmentArchivedSt != nil {
		postArchVal = *b.PostShipmentArchivedSt
	}
	return map[string]any{
		"status":                         status,
		"schema_version":                 b.SchemaVersion,
		"shipment_id":                    b.ShipmentID,
		"verification_mode":              b.VerificationMode,
		"verified_at_utc":                b.VerifiedAtUTC,
		"passed":                         b.Passed,
		"failure_diagnosis_code":         b.FailureDiagnosisCode,
		"pre_classification":             b.PreClassification,
		"engine_simulation":              b.EngineSimulation,
		"deliberation_plan":              b.DeliberationPlan,
		"pre_member_snapshots":           preSnaps,
		"post_member_snapshots":          postSnaps,
		"command_executed":               nonNilStrs(b.CommandExecuted),
		"command_exit_code":              exitCodeVal,
		"command_timed_out":              b.CommandTimedOut,
		"command_duration_ms":            b.CommandDurationMs,
		"command_stderr_snippet":         b.CommandStderrSnippet,
		"post_shipment_location":         b.PostShipmentLocation,
		"post_shipment_status":           b.PostShipmentStatus,
		"post_shipment_archived_status":  postArchVal,
		"member_mutations_detected":      nonNilStrs(b.MemberMutationsDetected),
		"remediation_steps":              nonNilStrs(b.RemediationSteps),
		"summary":                        b.Summary,
		"pre_shipment_sha256":            b.PreShipmentSHA256,
		"post_shipment_sha256":           b.PostShipmentSHA256,
		"pre_out_of_manifest_snapshots":  snapshotMaps(b.PreOutOfManifestSnapshots),
		"post_out_of_manifest_snapshots": snapshotMaps(b.PostOutOfManifestSnapshots),
		"pre_deliberation_snapshots":     snapshotMaps(b.PreDeliberationSnapshots),
		"post_deliberation_snapshots":    snapshotMaps(b.PostDeliberationSnapshots),
	}
}

func snapshotMaps(snaps []MemberEvidenceSnapshot) []map[string]any {
	out := make([]map[string]any, len(snaps))
	for i, s := range snaps {
		out[i] = s.ToMap()
	}
	return out
}

func sha256File(path string) string {
	if path == "" || backlogroot.IsSymlinkOrReparsePoint(path) {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// CaptureMemberSnapshots captures file location, status, and SHA-256 digests for all manifest members.
func CaptureMemberSnapshots(storageRoot string, manifestIDs []string) []MemberEvidenceSnapshot {
	var snapshots []MemberEvidenceSnapshot
	for _, itemID := range manifestIDs {
		loc, fpath, fm := LocateItemFile(storageRoot, itemID)
		status := "missing"
		if loc != "missing" && loc != "corrupt" {
			if fm["status"] != nil {
				status = strings.TrimSpace(fmt.Sprintf("%v", fm["status"]))
			} else {
				status = ""
			}
		} else if loc == "corrupt" {
			status = "corrupt"
		}
		var archStatus *string
		if loc != "missing" && loc != "corrupt" && fm["archived_status"] != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", fm["archived_status"]))
			archStatus = &s
		}
		digest := ""
		bodyDigest := ""
		parent := ""
		if fpath != "" {
			digest = sha256File(fpath)
			bodyDigest = bodySHA256File(fpath)
		}
		if loc != "missing" && loc != "corrupt" && fm["parent_id"] != nil {
			parent = strings.TrimSpace(fmt.Sprintf("%v", fm["parent_id"]))
		}
		snapshots = append(snapshots, MemberEvidenceSnapshot{
			ItemID:         itemID,
			Location:       loc,
			Status:         status,
			ArchivedStatus: archStatus,
			SHA256:         digest,
			BodySHA256:     bodyDigest,
			ParentID:       parent,
		})
	}
	return snapshots
}

func compareMemberSnapshots(pre, post []MemberEvidenceSnapshot) []string {
	preByID := make(map[string]MemberEvidenceSnapshot, len(pre))
	for _, s := range pre {
		preByID[s.ItemID] = s
	}
	var mutations []string
	for _, postSnap := range post {
		preSnap, exists := preByID[postSnap.ItemID]
		if !exists {
			continue
		}
		if preSnap.Location == "archive" {
			preArch := ""
			if preSnap.ArchivedStatus != nil {
				preArch = *preSnap.ArchivedStatus
			}
			postArch := ""
			if postSnap.ArchivedStatus != nil {
				postArch = *postSnap.ArchivedStatus
			}
			if postSnap.Location != "archive" {
				mutations = append(mutations, fmt.Sprintf("Member '%s' moved out of archive/ to %s/.", postSnap.ItemID, postSnap.Location))
			} else if postSnap.SHA256 != preSnap.SHA256 &&
				(strings.HasSuffix(postSnap.ItemID, "-F") ||
					(preSnap.Status != "archived" && isTerminalStatus(preSnap.Status) && postArch == preSnap.Status)) &&
				(isTerminalStatus(preArch) || isTerminalStatus(preSnap.Status)) &&
				isTerminalStatus(postArch) && postSnap.Status == "archived" &&
				postSnap.BodySHA256 != "" && postSnap.BodySHA256 == preSnap.BodySHA256 &&
				postSnap.ParentID == preSnap.ParentID {
				// Engine re-archives explicit feature members (setArtifactStatus done);
				// updated_at/commit changes are expected (155-S / PR #407 contract).
				// Members relocated to archive/ with status: done (not yet truly
				// archived, R-1) are likewise transitioned to status: archived by
				// the cascade; truly pre-archived non-feature members stay byte-identical.
				continue
			} else if postSnap.SHA256 != preSnap.SHA256 {
				mutations = append(mutations, fmt.Sprintf(
					"Already-archived member '%s' was unexpectedly mutated during cascade close (sha256 %s -> %s).",
					postSnap.ItemID, short12(preSnap.SHA256), short12(postSnap.SHA256),
				))
			} else if postArch != preArch {
				mutations = append(mutations, fmt.Sprintf(
					"Member '%s' archived_status changed (%v -> %v).",
					postSnap.ItemID, preSnap.ArchivedStatus, postSnap.ArchivedStatus,
				))
			}
		}
	}
	return mutations
}

func short12(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// DiagnoseCascadeResult diagnoses post-execution or dry-run outcome and produces remediation guidance.
func DiagnoseCascadeResult(
	verificationMode string,
	preClass CascadeEligibilityResult,
	commandTimedOut bool,
	commandExitCode *int,
	postShipmentLocation string,
	postShipmentStatus string,
	postShipmentArchivedStatus *string,
	memberMutations []string,
	deliberationPlan DispositionPlanResult,
) (bool, string, []string, string) {
	return DiagnoseCascadeResultWithSnapshots(verificationMode, preClass, commandTimedOut, commandExitCode,
		postShipmentLocation, postShipmentStatus, postShipmentArchivedStatus, memberMutations, deliberationPlan, nil, nil)
}

// DiagnoseCascadeResultWithSnapshots is DiagnoseCascadeResult plus the manifest-member pre/post snapshots used to
// distinguish members the cascade transitioned from pre-archived members that stayed byte-identical.
func DiagnoseCascadeResultWithSnapshots(
	verificationMode string,
	preClass CascadeEligibilityResult,
	commandTimedOut bool,
	commandExitCode *int,
	postShipmentLocation string,
	postShipmentStatus string,
	postShipmentArchivedStatus *string,
	memberMutations []string,
	deliberationPlan DispositionPlanResult,
	preSnaps, postSnaps []MemberEvidenceSnapshot,
) (bool, string, []string, string) {
	if verificationMode == "classify_only" {
		if preClass.EligibleForCascadeShip || preClass.ReasonCode == "STANDARD_CLOSURE_SUFFICIENT" {
			return true, "NONE", nil, preClass.Summary
		}
		return false, "PRECONDITION_BLOCKED", []string{
			fmt.Sprintf("Resolve blocking precondition '%s' before attempting shipment closure.", preClass.ReasonCode),
		}, preClass.Summary
	}

	if !preClass.EligibleForCascadeShip {
		var rem []string
		if preClass.ReasonCode == "STANDARD_CLOSURE_SUFFICIENT" {
			rem = []string{"Use standard single-artifact closure (`shipment-reconcile`) instead of `cascade-close`."}
		} else {
			rem = []string{fmt.Sprintf("Fix blocking precondition `%s` reported in pre_classification.diagnostics.", preClass.ReasonCode)}
		}
		return false, "PRECONDITION_BLOCKED", rem, fmt.Sprintf("Shipment %s is not eligible for P-015 cascade close (%s).", preClass.ShipmentID, preClass.ReasonCode)
	}

	if verificationMode == "dry_run" {
		return true, "NONE", nil, fmt.Sprintf(
			"Dry-run verified: Shipment %s satisfies all P-015 narrow cascade preconditions (%d inert members).",
			preClass.ShipmentID, len(preClass.Members),
		)
	}

	if commandTimedOut {
		return false, "CLI_TIMEOUT_PARTIAL_MUTATION", []string{
			"Inspect `.backlogit/queue/` and `.backlogit/archive/` for partial shipment movement.",
			"Run `git status` and `gsd shipment cascade-close --shipment-id <ID> --classify-only` before retrying.",
		}, fmt.Sprintf("backlogit shipment ship timed out for %s; partial filesystem mutation may have occurred.", preClass.ShipmentID)
	}

	if commandExitCode != nil && *commandExitCode != 0 {
		return false, "CLI_NONZERO_EXIT", []string{
			fmt.Sprintf("Inspect `command_stderr_snippet` (exit code %d).", *commandExitCode),
			"Verify `backlogit` binary health and SQLite index sync (`backlogit sync`).",
		}, fmt.Sprintf("backlogit shipment ship exited with code %d for %s.", *commandExitCode, preClass.ShipmentID)
	}

	if len(memberMutations) > 0 {
		return false, "POSTCONDITION_MEMBER_MUTATED", []string{
			"Restore unexpected member file modifications via `git checkout -- <member-path>`.",
			"Investigate why `backlogit_ship_shipment` touched an already-inert member.",
		}, fmt.Sprintf("Post-condition failed for %s: %d already-archived member(s) were mutated.", preClass.ShipmentID, len(memberMutations))
	}

	if postShipmentLocation == "queue" {
		return false, "POSTCONDITION_SHIPMENT_IN_QUEUE", []string{
			fmt.Sprintf("Shipment %s remained in `queue/` after `backlogit shipment ship`.", preClass.ShipmentID),
			"Verify `backlogit shipment ship` CLI arguments and file locks.",
		}, fmt.Sprintf("Post-condition failed: Shipment %s is still in queue/.", preClass.ShipmentID)
	}

	if postShipmentLocation != "archive" {
		return false, "POSTCONDITION_SHIPMENT_MISSING", []string{
			fmt.Sprintf("Shipment %s was not found in `archive/` (location=%s). Restore from git if deleted.", preClass.ShipmentID, postShipmentLocation),
		}, fmt.Sprintf("Post-condition failed: Shipment %s is missing from archive/.", preClass.ShipmentID)
	}

	if (postShipmentArchivedStatus == nil || *postShipmentArchivedStatus != "shipped") && postShipmentStatus != "shipped" {
		asVal := "<nil>"
		if postShipmentArchivedStatus != nil {
			asVal = *postShipmentArchivedStatus
		}
		return false, "POSTCONDITION_ARCHIVED_STATUS_MISMATCH", []string{
			fmt.Sprintf("Update `archived_status: shipped` on `.backlogit/archive/%s.md`.", preClass.ShipmentID),
		}, fmt.Sprintf("Post-condition failed: Shipment %s archived_status=%q (expected 'shipped').", preClass.ShipmentID, asVal)
	}

	// Under the flat 1.11/1.12 engine contract the cascade leaves linked deliberations untouched and INV-12 runs
	// after cascade-close, so only a corrupt deliberation or an explicitly reported unapplied failure fails here.
	var unarchivedDelibs []string
	for _, e := range deliberationPlan.Entries {
		if e.Action == "corrupt" || e.Action == DeliberationActionApplyFailed {
			unarchivedDelibs = append(unarchivedDelibs, e.DeliberationID)
		}
	}
	if len(unarchivedDelibs) > 0 {
		return false, "POSTCONDITION_DELIBERATION_UNARCHIVED", []string{
			fmt.Sprintf("Linked deliberation(s) %v remain unarchived or corrupt; re-run with `--apply-deliberations`.", unarchivedDelibs),
		}, fmt.Sprintf("Post-condition failed: Linked deliberation(s) %v were not archived.", unarchivedDelibs)
	}

	postByID := make(map[string]MemberEvidenceSnapshot, len(postSnaps))
	for _, s := range postSnaps {
		postByID[s.ItemID] = s
	}
	unchangedCount := 0
	for _, pre := range preSnaps {
		if post, ok := postByID[pre.ItemID]; ok && post.SHA256 == pre.SHA256 {
			unchangedCount++
		}
	}
	if transitionedCount := len(preSnaps) - unchangedCount; transitionedCount > 0 {
		return true, "NONE", nil, fmt.Sprintf(
			"P-015 cascade closure verified for %s: shipment archived with archived_status='shipped' and all %d member(s) verified in archive (%d transitioned/normalized, %d pre-archived byte-identical; 0 unexpected mutations).",
			preClass.ShipmentID, len(preClass.Members), transitionedCount, unchangedCount,
		)
	}

	return true, "NONE", nil, fmt.Sprintf(
		"P-015 cascade closure verified for %s: shipment archived with archived_status='shipped' and all %d member(s) remained unmutated.",
		preClass.ShipmentID, len(preClass.Members),
	)
}

// BuildCascadeEvidenceOptions holds options for BuildCascadeEvidenceBundle.
type BuildCascadeEvidenceOptions struct {
	Workspace          string
	ShipmentID         string
	VerificationMode   string
	PreClassification  CascadeEligibilityResult
	EngineSimulation   EngineSemanticsSimulation
	DeliberationPlan   DispositionPlanResult
	PreMemberSnapshots []MemberEvidenceSnapshot
	// PreOutOfManifestSnapshots snapshots OutOfManifestDescendantIDs; PreDeliberationSnapshots snapshots the
	// disposition-set deliberation IDs. Both must stay byte-identical across execute_cascade_ship.
	PreOutOfManifestSnapshots []MemberEvidenceSnapshot
	PreDeliberationSnapshots  []MemberEvidenceSnapshot
	CommandExecuted           []string
	CommandExitCode           *int
	CommandTimedOut           bool
	CommandDurationMs         float64
	CommandStderr             string
	StorageRoot               string
	// PreShipmentSHA256 is the shipment record's digest observed before the ship child spawns.
	PreShipmentSHA256 string
}

// truncateUTF8Safe caps s at the largest valid UTF-8 rune boundary <= maxBytes and appends the truncation marker.
// Input already within maxBytes is returned unchanged.
func truncateUTF8Safe(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := max(maxBytes, 0)
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "...[truncated]"
}

// BuildCascadeEvidenceBundle constructs a complete CascadeEvidenceBundle after classification, dry-run, or execution.
func BuildCascadeEvidenceBundle(opts BuildCascadeEvidenceOptions) (CascadeEvidenceBundle, error) {
	if !CascadeVerificationModes[opts.VerificationMode] {
		return CascadeEvidenceBundle{}, fmt.Errorf("invalid verification_mode %q", opts.VerificationMode)
	}
	root := opts.StorageRoot
	if root == "" {
		root = ResolveBacklogStorageRoot(opts.Workspace, nil)
	}
	postSnaps := CaptureMemberSnapshots(root, opts.PreClassification.ManifestItemIDs)
	postLoc, postShipPath, postFM := LocateItemFile(root, opts.ShipmentID)
	postStatus := "missing"
	var postArchStatus *string
	if postLoc != "missing" && postLoc != "corrupt" {
		if postFM["status"] != nil {
			postStatus = strings.TrimSpace(fmt.Sprintf("%v", postFM["status"]))
		} else {
			postStatus = ""
		}
		if postFM["archived_status"] != nil {
			s := strings.TrimSpace(fmt.Sprintf("%v", postFM["archived_status"]))
			postArchStatus = &s
		}
	} else if postLoc == "corrupt" {
		postStatus = "corrupt"
	}

	mutations := compareMemberSnapshots(opts.PreMemberSnapshots, postSnaps)
	postOutSnaps := capturePostSnapshots(root, opts.PreOutOfManifestSnapshots)
	postDelibSnaps := capturePostSnapshots(root, opts.PreDeliberationSnapshots)
	mutations = append(mutations, compareInvariantSnapshots("Out-of-manifest descendant", opts.PreOutOfManifestSnapshots, postOutSnaps)...)
	mutations = append(mutations, compareInvariantSnapshots("Linked deliberation", opts.PreDeliberationSnapshots, postDelibSnaps)...)
	passed, diagCode, remSteps, summary := DiagnoseCascadeResultWithSnapshots(
		opts.VerificationMode,
		opts.PreClassification,
		opts.CommandTimedOut,
		opts.CommandExitCode,
		postLoc,
		postStatus,
		postArchStatus,
		mutations,
		opts.DeliberationPlan,
		opts.PreMemberSnapshots,
		postSnaps,
	)

	stderrSnippet := truncateUTF8Safe(strings.TrimSpace(opts.CommandStderr), MaxStderrSnippetChars)
	nowUTC := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	durRounded := float64(int(opts.CommandDurationMs*100+0.5)) / 100.0

	return CascadeEvidenceBundle{
		SchemaVersion:           EvidenceSchemaVersion,
		ShipmentID:              opts.ShipmentID,
		VerificationMode:        opts.VerificationMode,
		VerifiedAtUTC:           nowUTC,
		Passed:                  passed,
		FailureDiagnosisCode:    diagCode,
		PreClassification:       opts.PreClassification.ToMap(),
		EngineSimulation:        opts.EngineSimulation.ToMap(),
		DeliberationPlan:        opts.DeliberationPlan.ToMap(),
		PreMemberSnapshots:      opts.PreMemberSnapshots,
		PostMemberSnapshots:     postSnaps,
		CommandExecuted:         opts.CommandExecuted,
		CommandExitCode:         opts.CommandExitCode,
		CommandTimedOut:         opts.CommandTimedOut,
		CommandDurationMs:       durRounded,
		CommandStderrSnippet:    stderrSnippet,
		PostShipmentLocation:    postLoc,
		PostShipmentStatus:      postStatus,
		PostShipmentArchivedSt:  postArchStatus,
		MemberMutationsDetected: mutations,
		RemediationSteps:        remSteps,
		Summary:                 summary,
		PreShipmentSHA256:       opts.PreShipmentSHA256,
		PostShipmentSHA256:      sha256File(postShipPath),

		PreOutOfManifestSnapshots:  opts.PreOutOfManifestSnapshots,
		PostOutOfManifestSnapshots: postOutSnaps,
		PreDeliberationSnapshots:   opts.PreDeliberationSnapshots,
		PostDeliberationSnapshots:  postDelibSnaps,
	}, nil
}

func capturePostSnapshots(root string, pre []MemberEvidenceSnapshot) []MemberEvidenceSnapshot {
	if len(pre) == 0 {
		return nil
	}
	ids := make([]string, len(pre))
	for i, s := range pre {
		ids[i] = s.ItemID
	}
	return CaptureMemberSnapshots(root, ids)
}

// compareInvariantSnapshots flags any item whose location or bytes changed between pre and post.
func compareInvariantSnapshots(label string, pre, post []MemberEvidenceSnapshot) []string {
	postByID := make(map[string]MemberEvidenceSnapshot, len(post))
	for _, s := range post {
		postByID[s.ItemID] = s
	}
	var mutations []string
	for _, preSnap := range pre {
		postSnap, ok := postByID[preSnap.ItemID]
		if !ok {
			continue
		}
		if postSnap.Location != preSnap.Location || postSnap.SHA256 != preSnap.SHA256 {
			mutations = append(mutations, fmt.Sprintf(
				"%s '%s' was unexpectedly mutated during cascade close (location %s -> %s, sha256 %s -> %s).",
				label, preSnap.ItemID, preSnap.Location, postSnap.Location, short12(preSnap.SHA256), short12(postSnap.SHA256),
			))
		}
	}
	return mutations
}

// FormatCascadeEvidenceMarkdown formats a CascadeEvidenceBundle as Markdown.
func FormatCascadeEvidenceMarkdown(bundle CascadeEvidenceBundle) string {
	statusLabel := "FAIL"
	if bundle.Passed {
		statusLabel = "PASS"
	}
	preReason := fmt.Sprintf("%v", bundle.PreClassification["reason_code"])
	recPath := fmt.Sprintf("%v", bundle.PreClassification["recommended_closure_path"])
	postArch := "(none)"
	if bundle.PostShipmentArchivedSt != nil && *bundle.PostShipmentArchivedSt != "" {
		postArch = *bundle.PostShipmentArchivedSt
	}
	lines := []string{
		fmt.Sprintf("# P-015 Shipment Cascade Closure Evidence — `%s`", bundle.ShipmentID),
		"",
		fmt.Sprintf("- **Status**: `%s`", statusLabel),
		fmt.Sprintf("- **Verification Mode**: `%s`", bundle.VerificationMode),
		fmt.Sprintf("- **Pre-Classification Reason**: `%s`", preReason),
		fmt.Sprintf("- **Recommended Closure Path**: `%s`", recPath),
		fmt.Sprintf("- **Failure Diagnosis Code**: `%s`", bundle.FailureDiagnosisCode),
		fmt.Sprintf("- **Post-Shipment Location**: `%s` (status=`%s`, archived_status=`%s`)", bundle.PostShipmentLocation, bundle.PostShipmentStatus, postArch),
		fmt.Sprintf("- **Summary**: %s", bundle.Summary),
	}
	if len(bundle.CommandExecuted) > 0 {
		exitVal := "nil"
		if bundle.CommandExitCode != nil {
			exitVal = fmt.Sprintf("%d", *bundle.CommandExitCode)
		}
		lines = append(lines,
			"",
			"## Command Execution",
			fmt.Sprintf("- **Command**: `%s`", strings.Join(bundle.CommandExecuted, " ")),
			fmt.Sprintf("- **Exit Code**: `%s` (timed_out=`%v`, duration=`%.1fms`)", exitVal, bundle.CommandTimedOut, bundle.CommandDurationMs),
		)
	}
	if len(bundle.MemberMutationsDetected) > 0 {
		lines = append(lines, "", "## Member Mutations Detected")
		for _, m := range bundle.MemberMutationsDetected {
			lines = append(lines, fmt.Sprintf("- %s", m))
		}
	}
	if len(bundle.RemediationSteps) > 0 {
		lines = append(lines, "", "## Remediation")
		for _, r := range bundle.RemediationSteps {
			lines = append(lines, fmt.Sprintf("- %s", r))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatCascadeEvidenceJSON formats a CascadeEvidenceBundle as JSON.
func FormatCascadeEvidenceJSON(bundle CascadeEvidenceBundle) string {
	b, _ := json.MarshalIndent(bundle.ToMap(), "", "  ")
	return string(b) + "\n"
}
