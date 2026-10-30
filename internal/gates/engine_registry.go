package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

const (
	// EngineVerdictVerified marks an engine build whose behavior assumptions are all verified.
	EngineVerdictVerified = "VERIFIED"
	// EngineVerdictUnverified marks an engine build that must fail closed to the conservative path.
	EngineVerdictUnverified = "UNVERIFIED"
	// ReasonEngineSemanticsVerified is the reason code for a verified engine decision.
	ReasonEngineSemanticsVerified = "ENGINE_SEMANTICS_VERIFIED"
	// ReasonEngineSemanticsUnverified is the reason code for an unverified engine decision.
	ReasonEngineSemanticsUnverified = "ENGINE_SEMANTICS_UNVERIFIED"

	// ClosePathCascade selects backlogit's flat cascade ship.
	ClosePathCascade = "cascade"
	// ClosePathSafeClose selects the per-member conservative close.
	ClosePathSafeClose = "safe_close"

	engineEntryShipFlatCascade = "shipment_ship_flat_cascade"
	engineEntryArchiveItem     = "archive_item_single_artifact"
)

// VerifiedCascadeEngineMinorLines lists the backlogit minor lines whose cascade
// engine semantics were verified against released builds.
var VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}

// EngineBehaviorEntry records one backlogit engine behavior GSD relies on and
// the released minor lines against which that behavior was verified.
type EngineBehaviorEntry struct {
	ID                   string
	AssumedBehavior      string
	VerifiedMinorLines   []string
	EngineCommit         string
	EngineTest           string
	ContractSurfaces     []string
	FallbackOnUnverified string
}

// BacklogitEngineCompatibilityRegistry is the authoritative list of backlogit
// engine behaviors GSD depends on, with the minor lines verified for each.
var BacklogitEngineCompatibilityRegistry = []EngineBehaviorEntry{
	{
		ID:                   engineEntryShipFlatCascade,
		AssumedBehavior:      "backlogit shipment ship archives only manifest members and leaves unlisted linked deliberations untouched",
		VerifiedMinorLines:   []string{"1.11", "1.12"},
		EngineCommit:         "5a4b70dd / 718e710",
		EngineTest:           "TestUArchiveCandidateFlat_UnlistedLinkedDeliberationIsUntouched",
		ContractSurfaces:     []string{"P-015", "shipment-reconcile Cascade Close Sub-Procedure"},
		FallbackOnUnverified: "SAFE_CLOSE with ENGINE_SEMANTICS_UNVERIFIED",
	},
	{
		ID:                   "shipment_claim_cascade",
		AssumedBehavior:      "backlogit shipment claim cascades member status transitions to active",
		VerifiedMinorLines:   []string{"1.10", "1.11", "1.12"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"P-002.7 Claim-Cascade Gate"},
		FallbackOnUnverified: "VERIFY_MEMBER_STATUS_AFTER_CLAIM",
	},
	{
		ID:                   engineEntryArchiveItem,
		AssumedBehavior:      "backlogit archive_item archives exactly the single named artifact",
		VerifiedMinorLines:   []string{"1.11", "1.12"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"internal/core/archive.go ArchiveItem", "P-015 SAFE_CLOSE", "INV-12 Linked-Deliberation Disposition"},
		FallbackOnUnverified: "VERIFY_AFTER_EACH_SINGLE_ARCHIVE",
	},
	{
		ID:                   "archived_ids_transition_log",
		AssumedBehavior:      "shipment lifecycle logs archived_ids so allowed_ids and required_ids can be compared",
		VerifiedMinorLines:   []string{"1.10", "1.11", "1.12"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"internal/core/shipment_lifecycle.go archiveItems", "P-015 two-set allowed_ids/required_ids gate"},
		FallbackOnUnverified: "VERIFY_ARCHIVED_SET_FROM_DISK",
	},
	{
		ID:                   "stash_archive_non_destructive",
		AssumedBehavior:      "backlogit stash archive retires an entry without deleting its record",
		VerifiedMinorLines:   []string{"1.11", "1.12"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"internal/core/stash.go", "Stage P-021 C5/C6 duplicate archival", "Stage Step 5.6"},
		FallbackOnUnverified: "OPERATOR_CONFIRM_STASH_ARCHIVE",
	},
	{
		ID:                   "checkpoint_schema_v1",
		AssumedBehavior:      "backlogit validates and persists CheckpointV1 records",
		VerifiedMinorLines:   []string{"1.11", "1.12"},
		EngineCommit:         "",
		EngineTest:           "",
		ContractSurfaces:     []string{"CheckpointV1", "Stage/Ship/Orchestrator crash-resumption protocol"},
		FallbackOnUnverified: "OPERATOR_HANDOFF",
	},
}

var releasedSemverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

// releasedMinorLine returns the "major.minor" line of a released X.Y.Z or
// vX.Y.Z build; pre-release, build-metadata, and pseudo versions are rejected.
func releasedMinorLine(version string) (string, bool) {
	m := releasedSemverRe.FindStringSubmatch(version)
	if m == nil {
		return "", false
	}
	return m[1] + "." + m[2], true
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func engineEntryVerifiedOn(id, minorLine string) bool {
	for _, e := range BacklogitEngineCompatibilityRegistry {
		if e.ID == id {
			return containsString(e.VerifiedMinorLines, minorLine)
		}
	}
	return false
}

// EngineSemanticsDecision is the verdict on whether a probed backlogit build
// has verified cascade engine semantics.
type EngineSemanticsDecision struct {
	ProbeSurface       string
	Version            string
	Commit             string
	MinorLine          string
	EngineVerdict      string
	ReasonCode         string
	VerifiedMinorLines []string
}

// ToMap serializes the decision for evidence records.
func (d EngineSemanticsDecision) ToMap() map[string]any {
	return map[string]any{
		"probe_surface":        d.ProbeSurface,
		"version":              d.Version,
		"commit":               d.Commit,
		"minor_line":           d.MinorLine,
		"engine_verdict":       d.EngineVerdict,
		"reason_code":          d.ReasonCode,
		"verified_minor_lines": append([]string{}, d.VerifiedMinorLines...),
	}
}

// AssessCascadeEngineSemantics decides whether the probed backlogit build has
// verified cascade semantics. It fails closed unless the probe surface matches
// the expected surface and the version is a released build on a verified line.
func AssessCascadeEngineSemantics(probeSurface, expectedSurface, version, commit string) EngineSemanticsDecision {
	minorLine, released := releasedMinorLine(version)
	surfaceOK := (probeSurface == "cli" || probeSurface == "mcp") && probeSurface == expectedSurface
	verified := surfaceOK && released &&
		containsString(VerifiedCascadeEngineMinorLines, minorLine) &&
		engineEntryVerifiedOn(engineEntryShipFlatCascade, minorLine) &&
		engineEntryVerifiedOn(engineEntryArchiveItem, minorLine)
	d := EngineSemanticsDecision{
		ProbeSurface:       probeSurface,
		Version:            version,
		Commit:             commit,
		MinorLine:          minorLine,
		EngineVerdict:      EngineVerdictUnverified,
		ReasonCode:         ReasonEngineSemanticsUnverified,
		VerifiedMinorLines: append([]string{}, VerifiedCascadeEngineMinorLines...),
	}
	if verified {
		d.EngineVerdict = EngineVerdictVerified
		d.ReasonCode = ReasonEngineSemanticsVerified
	}
	return d
}

// ClosePathSelection is the outcome of combining the classifier verdict with
// the engine decision.
type ClosePathSelection struct {
	ClassifierVerdict string
	EngineVerdict     string
	SelectedClosePath string
	ReasonCode        string
}

// ToMap serializes the selection for evidence records.
func (s ClosePathSelection) ToMap() map[string]any {
	return map[string]any{
		"classifier_verdict":  s.ClassifierVerdict,
		"engine_verdict":      s.EngineVerdict,
		"selected_close_path": s.SelectedClosePath,
		"reason_code":         s.ReasonCode,
	}
}

// SelectClosePath applies the 2x2 close-path table: the cascade path requires
// both a CASCADE classifier verdict and a VERIFIED engine; anything else is safe_close.
func SelectClosePath(classifierVerdict, classifierReason string, engineDecision EngineSemanticsDecision) ClosePathSelection {
	sel := ClosePathSelection{
		ClassifierVerdict: classifierVerdict,
		EngineVerdict:     engineDecision.EngineVerdict,
		SelectedClosePath: ClosePathSafeClose,
		ReasonCode:        classifierReason,
	}
	if classifierVerdict == "CASCADE" {
		if engineDecision.EngineVerdict == EngineVerdictVerified {
			sel.SelectedClosePath = ClosePathCascade
		} else {
			sel.ReasonCode = ReasonEngineSemanticsUnverified
		}
	}
	return sel
}

// EngineEntryProbe is the per-registry-entry result of a compatibility check.
type EngineEntryProbe struct {
	ID       string
	Verified bool
}

// EngineRegistryProbeReport is the result of checking every registry entry
// against a probed backlogit build.
type EngineRegistryProbeReport struct {
	Surface           string
	Version           string
	Commit            string
	MinorLine         string
	EngineVerdict     string
	Entries           []EngineEntryProbe
	UnverifiedEntries []string
}

// ToMap serializes the report for verify-workspace output.
func (r EngineRegistryProbeReport) ToMap() map[string]any {
	entries := make([]map[string]any, 0, len(r.Entries))
	for _, e := range r.Entries {
		entries = append(entries, map[string]any{"id": e.ID, "verified": e.Verified})
	}
	return map[string]any{
		"surface":            r.Surface,
		"version":            r.Version,
		"commit":             r.Commit,
		"minor_line":         r.MinorLine,
		"engine_verdict":     r.EngineVerdict,
		"entries":            entries,
		"unverified_entries": append([]string{}, r.UnverifiedEntries...),
	}
}

// EvaluateEngineRegistryCompatibility checks every registry entry against the
// probed version. Unreleased or unparsable versions leave every entry unverified.
func EvaluateEngineRegistryCompatibility(version, commit, surface string) EngineRegistryProbeReport {
	minorLine, released := releasedMinorLine(version)
	report := EngineRegistryProbeReport{
		Surface:           surface,
		Version:           version,
		Commit:            commit,
		MinorLine:         minorLine,
		EngineVerdict:     EngineVerdictVerified,
		Entries:           make([]EngineEntryProbe, 0, len(BacklogitEngineCompatibilityRegistry)),
		UnverifiedEntries: []string{},
	}
	for _, e := range BacklogitEngineCompatibilityRegistry {
		ok := released && containsString(e.VerifiedMinorLines, minorLine)
		report.Entries = append(report.Entries, EngineEntryProbe{ID: e.ID, Verified: ok})
		if !ok {
			report.UnverifiedEntries = append(report.UnverifiedEntries, e.ID)
			report.EngineVerdict = EngineVerdictUnverified
		}
	}
	return report
}

// ProbeBacklogitVersionFunc is an injectable seam for the contemporaneous
// backlogit version probe so callers and tests never need a real binary.
var ProbeBacklogitVersionFunc = ProbeBacklogitVersionCLI

// ProbeBacklogitVersionCLI runs `<binaryPath> version --no-update-check --format json`
// and returns the reported version, commit, and probe latency.
func ProbeBacklogitVersionCLI(binaryPath string, timeout time.Duration) (version, commit string, latency time.Duration, err error) {
	if strings.TrimSpace(binaryPath) == "" {
		return "", "", 0, errors.New("backlogit binary path is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath, "version", "--no-update-check", "--format", "json")
	cmd.WaitDelay = 2 * time.Second
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	start := time.Now()
	runErr := cmd.Run()
	latency = time.Since(start)
	if runErr != nil {
		if ctx.Err() != nil {
			return "", "", latency, fmt.Errorf("backlogit version probe timed out after %s: %w", timeout, ctx.Err())
		}
		return "", "", latency, fmt.Errorf("backlogit version probe failed: %w", runErr)
	}
	var payload struct {
		Version string `json:"version"`
		Current string `json:"current"`
		Commit  string `json:"commit"`
	}
	if jerr := json.Unmarshal(stdout.Bytes(), &payload); jerr != nil {
		return "", "", latency, fmt.Errorf("backlogit version probe returned invalid JSON: %w", jerr)
	}
	version = strings.TrimSpace(payload.Version)
	if version == "" {
		version = strings.TrimSpace(payload.Current)
	}
	if version == "" {
		return "", "", latency, errors.New("backlogit version probe reported no version")
	}
	return version, strings.TrimSpace(payload.Commit), latency, nil
}
