package ops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// ReviewGovernanceSchemaVersion identifies the review-governance contract.
const ReviewGovernanceSchemaVersion = "1.0.0"

const (
	// MaxReviewFixCycles bounds autonomous review-fix rounds before operator disposition.
	MaxReviewFixCycles = 2
	// MaxRemediationExtensionCycles bounds cumulative remediation extensions.
	MaxRemediationExtensionCycles = 2
	// MaxSemanticProsePasses bounds Tier B semantic review churn.
	MaxSemanticProsePasses = 1
	// MinAdversarialDistinctModels preserves adversarial model-route diversity.
	MinAdversarialDistinctModels = 3
	// MinAdversarialDeltaDistinctModels preserves cross-model coverage on delta reviews.
	MinAdversarialDeltaDistinctModels = 2
	// MaxAckValidationDuration bounds reviewer-payload source verification.
	MaxAckValidationDuration      = 5 * time.Second
	maxReviewPayloadFiles         = 128
	maxReviewPayloadBytes         = 8 << 20
	reviewDeletedTombstoneContent = `{"deleted":true}`
)

// ReviewFixCycleFinding is one residual finding evaluated by the review-fix
// cycle budget.
type ReviewFixCycleFinding struct {
	ID                          string   `json:"id"`
	Severity                    string   `json:"severity"`
	C1InScope                   *bool    `json:"c1_in_scope"`
	Path                        string   `json:"path,omitempty"`
	TargetPath                  string   `json:"target_path,omitempty"`
	OwnedPaths                  []string `json:"owned_paths,omitempty"`
	InBranchDiff                bool     `json:"in_branch_diff,omitempty"`
	SecurityOrContainmentImpact bool     `json:"security_or_containment_impact,omitempty"`
	BehavioralOrTestImpact      bool     `json:"behavioral_or_test_impact,omitempty"`
	Disposition                 string   `json:"disposition,omitempty"`
}

// ReviewFixCycleExtensionGrant records one explicit bounded operator grant.
type ReviewFixCycleExtensionGrant struct {
	GrantID                string   `json:"grant_id,omitempty"`
	ShipmentID             string   `json:"shipment_id"`
	SubjectID              string   `json:"subject_id"`
	HeadOID                string   `json:"head_oid"`
	AncestorHeadOID        string   `json:"ancestor_head_oid"`
	ReviewPass             int      `json:"review_pass"`
	CycleExtensionGranted  int      `json:"cycle_extension_granted"`
	FixInScopeIDs          []string `json:"fix_in_scope_ids"`
	OwnedPaths             []string `json:"owned_paths,omitempty"`
	Provenance             string   `json:"provenance,omitempty"`
	DarkFactory            bool     `json:"dark_factory,omitempty"`
	ExtensionsGrantedTotal int      `json:"extensions_granted_total,omitempty"`
}

// ReviewFixCycleInput is the caller-authenticated state for one review-pass
// budget transition.
type ReviewFixCycleInput struct {
	ShipmentID                 string                        `json:"shipment_id"`
	SubjectID                  string                        `json:"subject_id"`
	HeadOID                    string                        `json:"head_oid"`
	AncestorHeadOID            string                        `json:"ancestor_head_oid"`
	ReviewPass                 int                           `json:"review_pass"`
	PreviousReviewPass         int                           `json:"previous_review_pass,omitempty"`
	FixCyclesCompleted         int                           `json:"fix_cycles_completed"`
	PreviousFixCyclesCompleted int                           `json:"previous_fix_cycles_completed,omitempty"`
	PreviousOpenP0P1           int                           `json:"previous_open_p0_p1,omitempty"`
	OpenP0P1                   int                           `json:"open_p0_p1,omitempty"`
	PreviousFixDiffLines       int                           `json:"previous_fix_diff_lines,omitempty"`
	FixDiffLines               int                           `json:"fix_diff_lines,omitempty"`
	OwnedPaths                 []string                      `json:"owned_paths,omitempty"`
	BranchDiffPaths            []string                      `json:"branch_diff_paths,omitempty"`
	FixPaths                   []string                      `json:"fix_paths,omitempty"`
	Findings                   []ReviewFixCycleFinding       `json:"findings,omitempty"`
	ExtensionsGrantedTotal     int                           `json:"extensions_granted_total,omitempty"`
	AppliedGrantIDs            []string                      `json:"applied_grant_ids,omitempty"`
	PreviousBudgetStatus       string                        `json:"previous_budget_status,omitempty"`
	ExtensionGrant             *ReviewFixCycleExtensionGrant `json:"extension_grant,omitempty"`
	DarkMode                   bool                          `json:"dark_mode,omitempty"`
	RedPhaseCase               string                        `json:"-"`
}

// ReviewFixCycleDecision is the deterministic disposition of one review-pass
// budget transition.
type ReviewFixCycleDecision struct {
	BudgetStatus            string   `json:"budget_status"`
	Warnings                []string `json:"warnings,omitempty"`
	Signals                 []string `json:"signals,omitempty"`
	ReviewPass              int      `json:"review_pass"`
	FixCyclesCompleted      int      `json:"fix_cycles_completed"`
	ExtensionsGrantedTotal  int      `json:"extensions_granted_total,omitempty"`
	AppliedGrantID          string   `json:"applied_grant_id,omitempty"`
	GrantApplied            bool     `json:"grant_applied,omitempty"`
	AutoDeferredFindingIDs  []string `json:"auto_deferred_finding_ids,omitempty"`
	UnenumeratedInScopeP0P1 []string `json:"unenumerated_in_scope_p0_p1,omitempty"`
	ExpansionPaths          []string `json:"expansion_paths,omitempty"`
}

// EvaluateReviewFixCycleBudget enforces the bounded review/remediation state
// machine.
func EvaluateReviewFixCycleBudget(in ReviewFixCycleInput) (ReviewFixCycleDecision, error) {
	decision := ReviewFixCycleDecision{
		ReviewPass:             in.ReviewPass,
		FixCyclesCompleted:     in.FixCyclesCompleted,
		ExtensionsGrantedTotal: in.ExtensionsGrantedTotal,
	}
	if strings.TrimSpace(in.ShipmentID) == "" || strings.TrimSpace(in.SubjectID) == "" ||
		strings.TrimSpace(in.HeadOID) == "" || strings.TrimSpace(in.AncestorHeadOID) == "" {
		return ReviewFixCycleDecision{}, errors.New("review fix cycle: shipment, subject, head, and ancestor identity are required")
	}
	if in.ReviewPass < 1 || in.FixCyclesCompleted < 0 ||
		in.PreviousFixCyclesCompleted < 0 || in.OpenP0P1 < 0 ||
		in.PreviousOpenP0P1 < 0 || in.ExtensionsGrantedTotal < 0 ||
		in.ExtensionsGrantedTotal > MaxRemediationExtensionCycles {
		return ReviewFixCycleDecision{}, errors.New("review fix cycle: state counters are invalid")
	}
	if in.FixCyclesCompleted != in.ReviewPass-1 ||
		in.FixCyclesCompleted > MaxReviewFixCycles+in.ExtensionsGrantedTotal {
		return ReviewFixCycleDecision{}, errors.New("review fix cycle: pass and completed-fix counters are inconsistent")
	}
	if in.PreviousReviewPass < 0 || in.PreviousReviewPass > in.ReviewPass {
		return ReviewFixCycleDecision{}, errors.New("review fix cycle: review pass regressed")
	}
	if in.PreviousReviewPass > 0 {
		passDelta := in.ReviewPass - in.PreviousReviewPass
		if passDelta > 1 {
			return ReviewFixCycleDecision{}, errors.New("review fix cycle: unapproved review-pass skip")
		}
		fixDelta := in.FixCyclesCompleted - in.PreviousFixCyclesCompleted
		expectedFixDelta := passDelta
		if passDelta == 0 && fixDelta != 0 || passDelta == 1 && fixDelta != 1 {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: non-monotonic fix state (pass delta %d, fix delta %d, want %d)", passDelta, fixDelta, expectedFixDelta)
		}
	}
	if in.FixCyclesCompleted < in.PreviousFixCyclesCompleted {
		return ReviewFixCycleDecision{}, errors.New("review fix cycle: completed fix cycles regressed")
	}

	ownedPaths, err := reviewGovPathSet(in.OwnedPaths)
	if err != nil {
		return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: owned paths: %w", err)
	}
	branchDiffPaths, err := reviewGovPathSet(in.BranchDiffPaths)
	if err != nil {
		return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: branch diff paths: %w", err)
	}

	var (
		inScopeP0P1       []string
		autoDeferred      []string
		hardNonDeferrable bool
		outOfScope        = true
		p0P1Findings      = 0
		findingIDs        = make(map[string]bool, len(in.Findings))
	)
	for _, finding := range in.Findings {
		if finding.C1InScope == nil {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: finding %q is missing c1_in_scope", finding.ID)
		}
		findingID := strings.TrimSpace(finding.ID)
		if findingID == "" {
			return ReviewFixCycleDecision{}, errors.New("review fix cycle: finding ID is required")
		}
		if findingID != finding.ID {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: finding ID %q is not canonical", finding.ID)
		}
		if findingIDs[findingID] {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: duplicate finding ID %q", findingID)
		}
		findingIDs[findingID] = true
		severity := strings.ToUpper(strings.TrimSpace(finding.Severity))
		isP0P1 := reviewGovC2Severity(severity)
		if isP0P1 {
			p0P1Findings++
		}
		disposition := strings.ToUpper(strings.TrimSpace(finding.Disposition))
		if disposition != "" && !reviewGovValidFindingDisposition(disposition) {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: finding %q disposition %q is unsupported", finding.ID, finding.Disposition)
		}
		if *finding.C1InScope && disposition == "DEFER_C2" {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: in-scope finding %q cannot be deferred C2", finding.ID)
		}
		if disposition == "DEFER_C2" && !isP0P1 {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: finding %q must be P0 or P1 to be deferred C2", finding.ID)
		}
		if !*finding.C1InScope && (disposition == "FIX_IN_SCOPE" || disposition == "GRANT_EXTENSION") {
			return ReviewFixCycleDecision{}, fmt.Errorf("review fix cycle: out-of-scope finding %q cannot authorize an in-scope disposition", finding.ID)
		}
		if *finding.C1InScope {
			outOfScope = false
			if isP0P1 {
				inScopeP0P1 = append(inScopeP0P1, findingID)
			}
			continue
		}
		if isP0P1 {
			autoDeferred = append(autoDeferred, findingID)
		}
		if severity == "P0" && reviewGovFindingInBranchDiff(finding, branchDiffPaths) {
			hardNonDeferrable = true
			outOfScope = false
		}
	}
	sort.Strings(inScopeP0P1)
	sort.Strings(autoDeferred)

	decision.UnenumeratedInScopeP0P1 = []string{}
	decision.ExpansionPaths = reviewGovSharedExpansionPaths(in.FixPaths, ownedPaths)
	sort.Strings(decision.ExpansionPaths)
	blastRadiusExpanded := len(decision.ExpansionPaths) > 0

	if in.FixCyclesCompleted == 1 && in.PreviousFixCyclesCompleted == 0 {
		nonConvergent := in.PreviousOpenP0P1 > 0 && in.OpenP0P1 >= in.PreviousOpenP0P1
		diffGrew := in.PreviousFixDiffLines > 0 && in.FixDiffLines > in.PreviousFixDiffLines
		if nonConvergent || diffGrew {
			decision.Warnings = []string{"REVIEW_NON_CONVERGENT"}
		}
	}

	pureC1FalseResiduals := len(in.Findings) > 0 && outOfScope && !hardNonDeferrable
	unknownOpenFindings := in.OpenP0P1 > p0P1Findings
	hasInScopeBlockers := len(inScopeP0P1) > 0 || hardNonDeferrable || unknownOpenFindings
	if pureC1FalseResiduals && len(autoDeferred) > 0 && !unknownOpenFindings && !blastRadiusExpanded {
		decision.BudgetStatus = "AUTO_DEFER_C2"
		decision.AutoDeferredFindingIDs = append([]string(nil), autoDeferred...)
		return decision, nil
	}

	limitReached := hasInScopeBlockers &&
		in.FixCyclesCompleted >= MaxReviewFixCycles+in.ExtensionsGrantedTotal
	remediationRequired := blastRadiusExpanded || limitReached
	if !remediationRequired {
		decision.BudgetStatus = "CONTINUE"
		if in.ExtensionGrant != nil &&
			reviewGovStringSet(in.AppliedGrantIDs)[in.ExtensionGrant.GrantID] {
			grantValid, _, _ := reviewGovValidateExtensionGrant(
				in, in.ExtensionGrant, ownedPaths, branchDiffPaths, inScopeP0P1, p0P1Findings,
			)
			if grantValid {
				decision.GrantApplied = true
				decision.AppliedGrantID = in.ExtensionGrant.GrantID
			}
		}
		return decision, nil
	}

	decision.Signals = append(decision.Signals, "REMEDIATION_INTERVIEW_REQUIRED")
	if blastRadiusExpanded {
		decision.Signals = append(decision.Signals, "BLAST_RADIUS_EXPANDED")
	}
	decision.BudgetStatus = "REMEDIATION_INTERVIEW_REQUIRED"

	if in.ExtensionGrant != nil && !in.DarkMode && !blastRadiusExpanded {
		grant := in.ExtensionGrant
		grantValid, unenumerated, expansion := reviewGovValidateExtensionGrant(
			in, grant, ownedPaths, branchDiffPaths, inScopeP0P1, p0P1Findings,
		)
		decision.UnenumeratedInScopeP0P1 = unenumerated
		decision.ExpansionPaths = expansion
		if grantValid {
			alreadyApplied := reviewGovStringSet(in.AppliedGrantIDs)[grant.GrantID]
			extensionTotal := in.ExtensionsGrantedTotal
			if alreadyApplied {
				decision.GrantApplied = true
				decision.AppliedGrantID = grant.GrantID
			} else if extensionTotal+grant.CycleExtensionGranted <= MaxRemediationExtensionCycles {
				extensionTotal += grant.CycleExtensionGranted
				decision.GrantApplied = true
				decision.AppliedGrantID = grant.GrantID
			}
			decision.ExtensionsGrantedTotal = extensionTotal
			if decision.GrantApplied && in.FixCyclesCompleted < MaxReviewFixCycles+extensionTotal {
				decision.BudgetStatus = "CONTINUE"
				decision.Signals = nil
			}
		}
	}

	if in.DarkMode {
		decision.BudgetStatus = "DARK_MODE_HALTED"
		decision.Signals = []string{"REMEDIATION_INTERVIEW_REQUIRED", "DARK_MODE_HALTED"}
		decision.GrantApplied = false
		decision.AppliedGrantID = ""
		decision.ExtensionsGrantedTotal = in.ExtensionsGrantedTotal
	}
	return decision, nil
}

func reviewGovPathSet(values []string) (map[string]bool, error) {
	result := make(map[string]bool, len(values))
	for _, raw := range values {
		clean, ok := reviewGovCanonicalSlashPath(raw)
		if !ok {
			return nil, fmt.Errorf("%q is not a clean workspace-relative path", raw)
		}
		result[clean] = true
	}
	return result, nil
}

func reviewGovSharedExpansionPaths(values []string, owned map[string]bool) []string {
	expansion := make([]string, 0)
	seen := make(map[string]bool)
	for _, raw := range values {
		clean, ok := reviewGovCanonicalSlashPath(raw)
		if !ok || owned[clean] {
			continue
		}
		shared := strings.HasPrefix(clean, "internal/ops/") ||
			strings.HasPrefix(clean, "internal/gates/") ||
			strings.HasPrefix(clean, "internal/session/") ||
			strings.HasPrefix(clean, "internal/deploy/")
		if shared && !seen[clean] {
			seen[clean] = true
			expansion = append(expansion, clean)
		}
	}
	return expansion
}

func reviewGovFindingInBranchDiff(finding ReviewFixCycleFinding, branchDiffPaths map[string]bool) bool {
	hasFindingPath := false
	for _, raw := range []string{finding.Path, finding.TargetPath} {
		clean, ok := reviewGovCanonicalSlashPath(raw)
		if !ok {
			continue
		}
		hasFindingPath = true
		if branchDiffPaths[clean] {
			return true
		}
	}
	if hasFindingPath {
		return false
	}
	for _, raw := range finding.OwnedPaths {
		clean, ok := reviewGovCanonicalSlashPath(raw)
		if ok && branchDiffPaths[clean] {
			return true
		}
	}
	return false
}

func reviewGovValidateExtensionGrant(
	in ReviewFixCycleInput,
	grant *ReviewFixCycleExtensionGrant,
	owned map[string]bool,
	branchDiffPaths map[string]bool,
	inScopeP0P1 []string,
	p0P1Findings int,
) (bool, []string, []string) {
	if grant == nil || strings.TrimSpace(grant.GrantID) == "" ||
		grant.CycleExtensionGranted < 1 ||
		grant.CycleExtensionGranted > MaxRemediationExtensionCycles ||
		grant.ShipmentID != in.ShipmentID ||
		grant.SubjectID != in.SubjectID ||
		grant.HeadOID != in.HeadOID ||
		grant.AncestorHeadOID != in.AncestorHeadOID ||
		grant.ReviewPass != in.ReviewPass ||
		grant.DarkFactory ||
		strings.TrimSpace(grant.Provenance) != "operator" ||
		strings.Contains(strings.ToUpper(grant.Provenance), "[ASSUMED]") {
		return false, nil, nil
	}
	if in.OpenP0P1 != p0P1Findings {
		return false, nil, nil
	}

	fixIDs := reviewGovStringSet(grant.FixInScopeIDs)
	duplicateFixID := len(fixIDs) != len(grant.FixInScopeIDs)
	enumerated := make([]string, 0)
	validFixIDs := make(map[string]bool, len(inScopeP0P1))
	for _, id := range inScopeP0P1 {
		validFixIDs[id] = true
		if !fixIDs[id] {
			enumerated = append(enumerated, id)
		}
	}
	sort.Strings(enumerated)
	if duplicateFixID || len(enumerated) > 0 || len(fixIDs) != len(validFixIDs) {
		return false, enumerated, nil
	}
	for id := range fixIDs {
		if !validFixIDs[id] {
			return false, enumerated, nil
		}
	}
	if len(fixIDs) == 0 {
		return false, enumerated, nil
	}

	expansion := make([]string, 0)
	invalidPath := false
	addExpansion := func(raw string) {
		if raw == "" {
			return
		}
		clean, ok := reviewGovCanonicalSlashPath(raw)
		if !ok {
			invalidPath = true
			return
		}
		if ok && !owned[clean] {
			expansion = append(expansion, clean)
		}
	}
	for _, raw := range grant.OwnedPaths {
		addExpansion(raw)
	}
	for _, finding := range in.Findings {
		if !fixIDs[finding.ID] {
			continue
		}
		addExpansion(finding.Path)
		addExpansion(finding.TargetPath)
		for _, raw := range finding.OwnedPaths {
			addExpansion(raw)
		}
	}
	sort.Strings(expansion)
	expansion = reviewGovDeduplicateStrings(expansion)
	if invalidPath || len(expansion) > 0 {
		return false, enumerated, expansion
	}
	alreadyApplied := reviewGovStringSet(in.AppliedGrantIDs)[grant.GrantID]
	remaining := MaxRemediationExtensionCycles - in.ExtensionsGrantedTotal
	if alreadyApplied && in.ExtensionsGrantedTotal < grant.CycleExtensionGranted {
		return false, enumerated, expansion
	}
	if !alreadyApplied && grant.CycleExtensionGranted > remaining {
		return false, enumerated, expansion
	}
	if grant.ExtensionsGrantedTotal != 0 {
		wantTotal := in.ExtensionsGrantedTotal + grant.CycleExtensionGranted
		if alreadyApplied {
			wantTotal = in.ExtensionsGrantedTotal
		}
		if grant.ExtensionsGrantedTotal != wantTotal {
			return false, enumerated, expansion
		}
	}
	for _, finding := range in.Findings {
		severity := strings.ToUpper(strings.TrimSpace(finding.Severity))
		if severity == "P0" && finding.C1InScope != nil && !*finding.C1InScope &&
			reviewGovFindingInBranchDiff(finding, branchDiffPaths) {
			return false, enumerated, expansion
		}
	}
	return true, enumerated, expansion
}

func reviewGovC2Severity(severity string) bool {
	switch strings.ToUpper(strings.TrimSpace(severity)) {
	case "P0", "P1":
		return true
	default:
		return false
	}
}

func reviewGovValidFindingDisposition(disposition string) bool {
	switch disposition {
	case "FIX_IN_SCOPE", "DEFER_C2", "ACCEPT_RESIDUAL", "GRANT_EXTENSION":
		return true
	default:
		return false
	}
}

func reviewGovDeduplicateStrings(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	result := values[:0]
	for _, value := range values {
		if len(result) == 0 || result[len(result)-1] != value {
			result = append(result, value)
		}
	}
	return result
}

// ReviewGateTier identifies the deterministic review-gate precedence tier.
type ReviewGateTier string

// Review gate tiers.
const (
	ReviewTierBehavioral ReviewGateTier = "tier_a_behavioral"
	ReviewTierSemantic   ReviewGateTier = "tier_b_semantic"
)

// ReviewProseRootConfig contains normalized Tier B prose roots and Tier A
// evidence/control-plane exclusions.
type ReviewProseRootConfig struct {
	WorkspaceRoot       string   `json:"workspace_root,omitempty"`
	DocsRoot            string   `json:"docs_root"`
	DocsClosureSubdir   string   `json:"docs_closure_subdir"`
	ClosureSubdir       string   `json:"closure_subdir,omitempty"`
	DocsClosureRoot     string   `json:"docs_closure_root"`
	ClosureRoot         string   `json:"closure_root,omitempty"`
	ClosureEvidenceRoot string   `json:"closure_evidence_root"`
	BacklogDirectory    string   `json:"backlog_directory,omitempty"`
	BacklogRoots        []string `json:"backlog_roots"`
	LegacyBacklogRoots  []string `json:"legacy_backlog_roots,omitempty"`
}

// ReviewFindingInput describes the evidence-bearing attributes of a review
// finding before tier precedence is applied.
type ReviewFindingInput struct {
	Path                        string   `json:"path,omitempty"`
	TargetPath                  string   `json:"target_path,omitempty"`
	Severity                    string   `json:"severity,omitempty"`
	AutofixClass                string   `json:"autofix_class,omitempty"`
	BehavioralOrTestImpact      bool     `json:"behavioral_or_test_impact,omitempty"`
	SecurityOrContainmentImpact bool     `json:"security_or_containment_impact,omitempty"`
	EvidenceIntegrityImpact     bool     `json:"evidence_integrity_impact,omitempty"`
	MachineGateContractImpact   bool     `json:"machine_gate_contract_impact,omitempty"`
	Category                    string   `json:"category,omitempty"`
	Persona                     string   `json:"persona,omitempty"`
	Dimension                   string   `json:"dimension,omitempty"`
	Summary                     string   `json:"summary,omitempty"`
	Body                        string   `json:"body,omitempty"`
	LineText                    string   `json:"line_text,omitempty"`
	GateKey                     string   `json:"gate_key,omitempty"`
	FollowUpItemIDs             []string `json:"follow_up_item_ids,omitempty"`
	ResidualRiskNotes           []string `json:"residual_risk_notes,omitempty"`
}

// PriorCompletedReviewAttempt records a subject-bound completed review
// attempt used to enforce the semantic-pass cap.
type PriorCompletedReviewAttempt struct {
	SubjectID                    string `json:"subject_id"`
	Outcome                      string `json:"outcome,omitempty"`
	TierABehavioralGatesVerified bool   `json:"tier_a_behavioral_gates_verified,omitempty"`
	OpenTierAP0P1                int    `json:"open_tier_a_p0_p1,omitempty"`
	SuppressTierBLoops           bool   `json:"suppress_tier_b_loops,omitempty"`
	CompletedTierBSemanticPass   bool   `json:"completed_tier_b_semantic_pass,omitempty"`
}

// TieredReviewEvaluationInput is the bounded input to tier-precedence
// evaluation.
type TieredReviewEvaluationInput struct {
	Cycle                        int                           `json:"cycle"`
	SubjectID                    string                        `json:"subject_id"`
	PriorCompletedAttempts       []PriorCompletedReviewAttempt `json:"prior_completed_attempts,omitempty"`
	TierABehavioralGatesVerified bool                          `json:"tier_a_behavioral_gates_verified"`
	Findings                     []ReviewFindingInput          `json:"findings,omitempty"`
	ProseRoots                   ReviewProseRootConfig         `json:"prose_roots,omitempty"`
	FollowUpItemIDs              []string                      `json:"follow_up_item_ids,omitempty"`
	ResidualRiskNotes            []string                      `json:"residual_risk_notes,omitempty"`
}

// TieredReviewDecision reports the deterministic merge-readiness decision.
type TieredReviewDecision struct {
	Outcome                 string         `json:"outcome"`
	BlockingTier            ReviewGateTier `json:"blocking_tier,omitempty"`
	SuppressTierBLoops      bool           `json:"suppress_tier_b_loops,omitempty"`
	OpenP0Count             int            `json:"open_p0_count,omitempty"`
	OpenP1Count             int            `json:"open_p1_count,omitempty"`
	OpenTierAP0P1           int            `json:"open_tier_a_p0_p1,omitempty"`
	ReclassifiedTierBP1     int            `json:"reclassified_tier_b_p1,omitempty"`
	SemanticPassesCompleted int            `json:"semantic_passes_completed,omitempty"`
	FollowUpRequired        bool           `json:"follow_up_required,omitempty"`
}

// ReviewModelRoute is caller-authoritative evidence identifying one model route.
type ReviewModelRoute struct {
	RouteID         string `json:"route_id,omitempty"`
	ModelFamily     string `json:"model_family,omitempty"`
	ModelProvider   string `json:"model_provider,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
}

// ReviewCoverageRequest defines reviewer routes and the candidate read scope.
type ReviewCoverageRequest struct {
	Adversarial                  bool                  `json:"adversarial,omitempty"`
	DeclaredDegradation          bool                  `json:"declared_degradation,omitempty"`
	ChangedFiles                 []string              `json:"changed_files,omitempty"`
	ChangedSincePriorCycle       []string              `json:"changed_since_prior_cycle,omitempty"`
	NeighborFiles                []string              `json:"neighbor_files,omitempty"`
	ModelRoutes                  []string              `json:"model_routes,omitempty"`
	Models                       []string              `json:"models,omitempty"`
	Personas                     []string              `json:"personas,omitempty"`
	DistinctModelRoutes          int                   `json:"distinct_model_routes,omitempty"`
	CallerAuthorityModelRoutes   []ReviewModelRoute    `json:"-"`
	CallerAuthorityDegradation   bool                  `json:"-"`
	CallerAuthorityCycle1Proof   *ReviewCycle1Proof    `json:"-"`
	CallerAuthorityDocsOnlyTierB bool                  `json:"-"`
	CallerAuthoritySubjectID     string                `json:"-"`
	CallerAuthorityCandidateHead string                `json:"-"`
	ProseRoots                   ReviewProseRootConfig `json:"-"`
	Cycle                        int                   `json:"cycle"`
}

// ReviewCoverageAssignment assigns a disjoint read slice to one route/persona.
type ReviewCoverageAssignment struct {
	ModelRoute string   `json:"model_route"`
	Persona    string   `json:"persona,omitempty"`
	ReadPaths  []string `json:"read_paths,omitempty"`
}

// ReviewCoveragePlan is the deduplicated, complete reviewer read plan.
type ReviewCoveragePlan struct {
	Assignments       []ReviewCoverageAssignment `json:"assignments,omitempty"`
	CoveredPaths      []string                   `json:"covered_paths,omitempty"`
	AllowedScopePaths []string                   `json:"allowed_scope_paths,omitempty"`
	Complete          bool                       `json:"complete"`
}

// ReviewerExpectation binds a payload to caller-authoritative review state.
type ReviewerExpectation struct {
	ReviewID               string   `json:"review_id"`
	SubjectID              string   `json:"subject_id"`
	CandidateHeadOrTreeOID string   `json:"candidate_head_or_tree_oid"`
	Persona                string   `json:"persona,omitempty"`
	ReviewPass             int      `json:"review_pass,omitempty"`
	FixCyclesCompleted     int      `json:"fix_cycles_completed,omitempty"`
	ScopeMode              string   `json:"scope_mode,omitempty"`
	AssignedRequiredPaths  []string `json:"assigned_required_paths"`
	DeletedPaths           []string `json:"deleted_paths,omitempty"`
	AllowedScopePaths      []string `json:"allowed_scope_paths"`
}

// ReviewerPayloadFile optionally carries client-observed bytes or digests for
// a live path, or marks an authority-expected path as deleted.
type ReviewerPayloadFile struct {
	Path      string `json:"path"`
	RawBytes  []byte `json:"raw_bytes,omitempty"`
	Bytes     []byte `json:"bytes,omitempty"`
	ByteLen   int    `json:"byte_len,omitempty"`
	SHA256Hex string `json:"sha256_hex,omitempty"`
	Deleted   bool   `json:"deleted,omitempty"`
}

// ReviewerPayload is the reviewer EOF acknowledgement validated at preflight.
type ReviewerPayload struct {
	ReviewID               string                `json:"review_id"`
	SubjectID              string                `json:"subject_id"`
	CandidateHeadOrTreeOID string                `json:"candidate_head_or_tree_oid"`
	ReadPaths              []string              `json:"read_paths,omitempty"`
	Files                  []ReviewerPayloadFile `json:"files,omitempty"`
	LeafDepth              int                   `json:"leaf_depth,omitempty"`
	Body                   string                `json:"body,omitempty"`
	Text                   string                `json:"text,omitempty"`
	ACK                    string                `json:"ack,omitempty"`
	ACKToken               string                `json:"ack_token,omitempty"`
	SourceFingerprint      string                `json:"source_fingerprint,omitempty"`
}

// ClassifiedFindingOutcome is one classified reviewer finding result.
type ClassifiedFindingOutcome struct {
	Classification string `json:"classification,omitempty"`
	Outcome        string `json:"outcome,omitempty"`
}

// FindingsYieldSummary tallies finding quality classes.
type FindingsYieldSummary struct {
	TruePositive    int `json:"true_positive"`
	Duplicate       int `json:"duplicate"`
	InvalidEvidence int `json:"invalid_evidence"`
	Total           int `json:"total"`
}

// Review governance errors.
var (
	ErrInvalidReviewEvaluationInput  = errors.New("invalid review evaluation input")
	ErrMismatchedSubjectAttempt      = errors.New("mismatched subject review attempt")
	ErrMissingFollowUpDisclosure     = errors.New("missing follow-up disclosure")
	ErrInsufficientAdversarialModels = errors.New("insufficient adversarial models")
	ErrCycle2UnscopedFullRead        = errors.New("cycle-2 unscoped full read")
)

var (
	reviewGateKeys = []string{
		"closure_status", "compaction_status", "conditions", "verdict",
		"p0_open", "p1_open", "schema_version", "status", "dependencies", "items",
	}
	reviewMachineCodes = []string{"ART-01", "ART-02", "PAR-01", "DOC-01"}
	reviewTierAPaths   = []string{
		"templates/", "schemas/", ".github/", ".gsd/", "scripts/", ".githooks/",
		"cmd/", "internal/", "src/", "tests/", "test/", "pkg/", "lib/",
	}
)

// ResolveReviewProseRoots reads workspace configuration and derives normalized
// Tier B prose roots plus Tier A control-plane/evidence exclusions.
func ResolveReviewProseRoots(workspaceRoot string) (ReviewProseRootConfig, error) {
	root, err := filepath.Abs(workspaceRoot)
	if err != nil || root == "" {
		return ReviewProseRootConfig{}, fmt.Errorf("review roots: resolve workspace: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ReviewProseRootConfig{}, fmt.Errorf("review roots: workspace is unavailable: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err == nil {
		root = realRoot
	}

	type configShape struct {
		Docs struct {
			Root           string `yaml:"root"`
			Subdirectories struct {
				Closure string `yaml:"closure"`
			} `yaml:"subdirectories"`
		} `yaml:"docs"`
		Backlog struct {
			Directory string `yaml:"directory"`
		} `yaml:"backlog"`
	}
	cfg := configShape{}
	configPath := filepath.Join(root, ".gsd", "config.yaml")
	raw, readErr := os.ReadFile(configPath)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
		return ReviewProseRootConfig{}, fmt.Errorf("review roots: read config: %w", readErr)
	}
	if readErr == nil {
		if err := yaml.Unmarshal(raw, &cfg); err != nil {
			return ReviewProseRootConfig{}, fmt.Errorf("review roots: config YAML: %w", err)
		}
	}
	if cfg.Docs.Root == "" {
		cfg.Docs.Root = "docs"
	}
	if cfg.Docs.Subdirectories.Closure == "" {
		cfg.Docs.Subdirectories.Closure = "closure"
	}
	docsRoot, err := reviewGovValidatePrefix(root, cfg.Docs.Root)
	if err != nil {
		return ReviewProseRootConfig{}, fmt.Errorf("review roots: docs.root: %w", err)
	}
	closureSubdir, err := reviewGovValidatePrefix(root, cfg.Docs.Subdirectories.Closure)
	if err != nil {
		return ReviewProseRootConfig{}, fmt.Errorf("review roots: docs.subdirectories.closure: %w", err)
	}
	closureRoot := path.Join(docsRoot, closureSubdir)
	roots := ReviewProseRootConfig{
		WorkspaceRoot:       root,
		DocsRoot:            docsRoot,
		DocsClosureSubdir:   closureSubdir,
		ClosureSubdir:       closureSubdir,
		DocsClosureRoot:     closureRoot,
		ClosureRoot:         closureRoot,
		ClosureEvidenceRoot: path.Join(closureRoot, "evidence"),
	}
	if cfg.Backlog.Directory != "" {
		backlogRoot, err := reviewGovValidatePrefix(root, cfg.Backlog.Directory)
		if err != nil {
			return ReviewProseRootConfig{}, fmt.Errorf("review roots: backlog.directory: %w", err)
		}
		roots.BacklogDirectory = backlogRoot
		roots.BacklogRoots = []string{backlogRoot}
	} else {
		roots.BacklogRoots = []string{".backlog", ".backlogit"}
		roots.LegacyBacklogRoots = []string{".backlogit"}
		for _, prefix := range roots.BacklogRoots {
			if _, err := reviewGovValidatePrefix(root, prefix); err != nil {
				return ReviewProseRootConfig{}, fmt.Errorf("review roots: backlog root %q: %w", prefix, err)
			}
		}
	}
	return roots, nil
}

// ConservativeReviewProseRoots returns fixed bootstrap-only prose roots
// without reading candidate workspace configuration.
func ConservativeReviewProseRoots(workspaceRoot string) (ReviewProseRootConfig, error) {
	root, err := filepath.Abs(workspaceRoot)
	if err != nil || root == "" {
		return ReviewProseRootConfig{}, fmt.Errorf("review bootstrap roots: resolve workspace: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return ReviewProseRootConfig{}, fmt.Errorf("review bootstrap roots: workspace is unavailable: %w", err)
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err == nil {
		root = realRoot
	}
	roots := defaultReviewProseRoots()
	roots.WorkspaceRoot = root
	prefixes := []string{
		roots.DocsRoot,
		roots.ClosureRoot,
		roots.ClosureEvidenceRoot,
	}
	prefixes = append(prefixes, roots.BacklogRoots...)
	for _, prefix := range prefixes {
		if _, err := reviewGovValidatePrefix(root, prefix); err != nil {
			return ReviewProseRootConfig{}, fmt.Errorf("review bootstrap root %q: %w", prefix, err)
		}
	}
	return roots, nil
}

// ClassifyReviewFindingTier applies fail-closed Tier A exclusions and only
// admits strict pure-prose roots to Tier B.
func ClassifyReviewFindingTier(roots ReviewProseRootConfig, f ReviewFindingInput) ReviewGateTier {
	roots = normalizeReviewProseRoots(roots)
	target := strings.TrimSpace(f.TargetPath)
	if target == "" {
		target = strings.TrimSpace(f.Path)
	}
	if reviewGovHasTierAHardImpact(f) {
		return ReviewTierBehavioral
	}
	if isPRBodyTarget(target) {
		return ReviewTierSemantic
	}
	canonical, ok := reviewGovCanonicalSlashPath(target)
	if !ok {
		return ReviewTierBehavioral
	}
	lower := strings.ToLower(canonical)
	if strings.EqualFold(canonical, "README.md") || strings.EqualFold(canonical, "CHANGELOG.md") {
		return ReviewTierSemantic
	}
	for _, prefix := range reviewTierAPaths {
		if lower == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(lower, prefix) {
			return ReviewTierBehavioral
		}
	}
	if isControlPlaneBacklogPath(roots, canonical) {
		return ReviewTierBehavioral
	}
	if reviewGovPathInRoot(canonical, roots.ClosureEvidenceRoot) {
		return ReviewTierBehavioral
	}
	lowerExt := path.Ext(lower)
	lowerBase := path.Base(lower)
	if lowerExt == ".txt" || lowerBase == "readme" || lowerBase == "changelog" {
		return ReviewTierSemantic
	}
	if !reviewGovIsProseFile(canonical) {
		return ReviewTierBehavioral
	}
	if reviewGovPathInRoot(canonical, roots.DocsRoot) {
		return ReviewTierSemantic
	}
	for _, backlogRoot := range roots.BacklogRoots {
		if reviewGovPathInRoot(canonical, backlogRoot) {
			return ReviewTierSemantic
		}
	}
	return ReviewTierBehavioral
}

// ClassifyFindingGateTier classifies using the environment-agnostic default
// roots when a workspace-specific config has not been supplied.
func ClassifyFindingGateTier(f ReviewFindingInput) ReviewGateTier {
	return ClassifyReviewFindingTier(defaultReviewProseRoots(), f)
}

// EvaluateTieredReviewPrecedence enforces Tier A short-circuiting, the bounded
// semantic loop, and mandatory follow-up disclosure after P1 reclassification.
func EvaluateTieredReviewPrecedence(in TieredReviewEvaluationInput) (TieredReviewDecision, error) {
	if in.Cycle < 1 || strings.TrimSpace(in.SubjectID) == "" {
		return TieredReviewDecision{}, fmt.Errorf("%w: cycle >= 1 and non-empty subject_id are required", ErrInvalidReviewEvaluationInput)
	}
	semanticPasses := 0
	for i, attempt := range in.PriorCompletedAttempts {
		if strings.TrimSpace(attempt.SubjectID) == "" || attempt.SubjectID != in.SubjectID {
			return TieredReviewDecision{}, fmt.Errorf("%w: prior attempt %d is bound to %q, want %q", ErrMismatchedSubjectAttempt, i, attempt.SubjectID, in.SubjectID)
		}
		completed := attempt.CompletedTierBSemanticPass
		if !completed && (strings.EqualFold(attempt.Outcome, "READY") || strings.EqualFold(attempt.Outcome, "READY_WITH_FOLLOWUPS")) {
			completed = attempt.TierABehavioralGatesVerified && attempt.OpenTierAP0P1 == 0
		}
		if completed && !attempt.SuppressTierBLoops && attempt.TierABehavioralGatesVerified && attempt.OpenTierAP0P1 == 0 {
			semanticPasses++
		}
	}
	roots := normalizeReviewProseRoots(in.ProseRoots)
	decision := TieredReviewDecision{SemanticPassesCompleted: semanticPasses}
	if !in.TierABehavioralGatesVerified {
		decision.Outcome = "BLOCKED"
		decision.BlockingTier = ReviewTierBehavioral
		decision.SuppressTierBLoops = true
		return decision, nil
	}
	var tierAP0, tierAP1, tierBP1, followupCount int
	for _, finding := range in.Findings {
		tier := ClassifyReviewFindingTier(roots, finding)
		severity := strings.ToUpper(strings.TrimSpace(finding.Severity))
		if severity == "P0" {
			decision.OpenP0Count++
		}
		switch {
		case tier == ReviewTierBehavioral && severity == "P0":
			tierAP0++
		case tier == ReviewTierBehavioral && severity == "P1":
			tierAP1++
		case tier == ReviewTierSemantic && severity == "P1":
			tierBP1++
		case severity == "P2" || severity == "P3":
			followupCount++
		}
	}
	decision.OpenTierAP0P1 = tierAP0 + tierAP1
	decision.OpenP1Count = tierAP1 + tierBP1
	if tierAP0 > 0 || tierAP1 > 0 {
		decision.Outcome = "BLOCKED"
		decision.BlockingTier = ReviewTierBehavioral
		decision.SuppressTierBLoops = true
		return decision, nil
	}
	hasDisclosure := len(in.FollowUpItemIDs) > 0 || len(in.ResidualRiskNotes) > 0
	if semanticPasses < MaxSemanticProsePasses {
		if tierBP1 > 0 {
			decision.Outcome = "BLOCKED"
			decision.BlockingTier = ReviewTierSemantic
			return decision, nil
		}
		if followupCount > 0 {
			decision.FollowUpRequired = true
			decision.Outcome = "READY_WITH_FOLLOWUPS"
			if !hasDisclosure {
				return decision, fmt.Errorf("%w: P2/P3 findings require an item ID or residual-risk note", ErrMissingFollowUpDisclosure)
			}
			return decision, nil
		}
		decision.Outcome = "READY"
		return decision, nil
	}
	decision.ReclassifiedTierBP1 = tierBP1
	decision.OpenP1Count -= tierBP1
	if tierBP1+followupCount > 0 {
		decision.FollowUpRequired = true
		decision.Outcome = "READY_WITH_FOLLOWUPS"
		decision.OpenP0Count = 0
		decision.OpenP1Count = 0
		if !hasDisclosure {
			return decision, fmt.Errorf("%w: capped Tier B P1 or P2/P3 findings require an item ID or residual-risk note", ErrMissingFollowUpDisclosure)
		}
		return decision, nil
	}
	decision.Outcome = "READY"
	return decision, nil
}

// BuildReviewCoverageMatrix deduplicates reads, preserves changed-file
// coverage, and restricts cycle-2+ reads to the delta-plus-neighbor closure.
func BuildReviewCoverageMatrix(req ReviewCoverageRequest) (ReviewCoveragePlan, error) {
	if req.Cycle < 1 {
		return ReviewCoveragePlan{}, fmt.Errorf("%w: cycle must be at least 1", ErrCycle2UnscopedFullRead)
	}
	authorityRoutes := make([]string, 0, len(req.CallerAuthorityModelRoutes))
	authorityIdentifiers := map[string]bool{}
	authorityTuples := map[string]bool{}
	for index, route := range req.CallerAuthorityModelRoutes {
		identifier, tuple, err := reviewGovCallerRouteIdentity(route)
		if err != nil {
			return ReviewCoveragePlan{}, fmt.Errorf("%w: authoritative route %d: %v", ErrInsufficientAdversarialModels, index, err)
		}
		identifierKey := strings.ToLower(identifier)
		if authorityIdentifiers[identifierKey] {
			return ReviewCoveragePlan{}, fmt.Errorf("%w: duplicate authoritative route identifier %q", ErrInsufficientAdversarialModels, identifier)
		}
		if authorityTuples[tuple] {
			return ReviewCoveragePlan{}, fmt.Errorf("%w: duplicate authoritative model tuple %q", ErrInsufficientAdversarialModels, identifier)
		}
		authorityIdentifiers[identifierKey] = true
		authorityTuples[tuple] = true
		authorityRoutes = append(authorityRoutes, identifier)
	}
	authorityRoutes = reviewGovUniqueSorted(authorityRoutes)
	if req.DistinctModelRoutes != 0 {
		return ReviewCoveragePlan{}, fmt.Errorf("%w: numeric route count is not caller-authenticated", ErrInsufficientAdversarialModels)
	}
	if req.DeclaredDegradation {
		return ReviewCoveragePlan{}, fmt.Errorf("%w: degradation declaration is not caller-authenticated", ErrInsufficientAdversarialModels)
	}
	routes := append([]string(nil), authorityRoutes...)
	if req.Adversarial && (len(req.ModelRoutes) != 0 || len(req.Models) != 0) {
		return ReviewCoveragePlan{}, fmt.Errorf("%w: adversarial routes must come from caller authority", ErrInsufficientAdversarialModels)
	}
	if !req.Adversarial {
		routes = append(routes, req.ModelRoutes...)
		routes = append(routes, req.Models...)
		routes = reviewGovUniqueSorted(routes)
	}
	if req.Adversarial {
		if req.Cycle < 2 && req.CallerAuthorityCycle1Proof != nil {
			return ReviewCoveragePlan{}, fmt.Errorf(
				"%w: cycle-1 proof is valid only for cycle 2+",
				ErrInsufficientAdversarialModels,
			)
		}
		if req.Cycle >= 2 && req.CallerAuthorityCycle1Proof != nil {
			if err := validateReviewCycle1Proof(req); err != nil {
				return ReviewCoveragePlan{}, fmt.Errorf("%w: %v", ErrInsufficientAdversarialModels, err)
			}
		}
	}
	if req.Adversarial && !req.CallerAuthorityDegradation {
		minRoutes := MinAdversarialDistinctModels
		switch {
		case req.Cycle >= 2:
			if req.CallerAuthorityCycle1Proof != nil {
				minRoutes = MinAdversarialDeltaDistinctModels
			} else if len(routes) < MinAdversarialDistinctModels {
				return ReviewCoveragePlan{}, fmt.Errorf(
					"%w: got %d distinct routes, require %d or caller-authenticated cycle-1 proof",
					ErrInsufficientAdversarialModels,
					len(routes),
					MinAdversarialDistinctModels,
				)
			}
		case req.CallerAuthorityDocsOnlyTierB:
			if err := validateReviewDocsOnlyTierB(req); err != nil {
				return ReviewCoveragePlan{}, fmt.Errorf("%w: %v", ErrInsufficientAdversarialModels, err)
			}
			minRoutes = MinAdversarialDeltaDistinctModels
		}
		if len(routes) < minRoutes {
			return ReviewCoveragePlan{}, fmt.Errorf(
				"%w: got %d distinct routes, require %d",
				ErrInsufficientAdversarialModels,
				len(routes),
				minRoutes,
			)
		}
	} else if !req.Adversarial && req.CallerAuthorityCycle1Proof != nil {
		return ReviewCoveragePlan{}, fmt.Errorf("%w: caller-authenticated cycle-1 proof requires an adversarial review", ErrInsufficientAdversarialModels)
	}
	if len(routes) == 0 {
		routes = []string{"standard"}
	}

	changed, err := reviewGovCanonicalPathSet(req.ChangedFiles)
	if err != nil {
		return ReviewCoveragePlan{}, err
	}
	scope := changed
	if req.Cycle >= 2 {
		delta, err := reviewGovCanonicalPathSet(req.ChangedSincePriorCycle)
		if err != nil {
			return ReviewCoveragePlan{}, err
		}
		neighbors, err := reviewGovCanonicalPathSet(req.NeighborFiles)
		if err != nil {
			return ReviewCoveragePlan{}, err
		}
		allowed := reviewGovUniqueSorted(append(append([]string(nil), delta...), neighbors...))
		allowedSet := reviewGovStringSet(allowed)
		for _, name := range changed {
			if !allowedSet[name] {
				return ReviewCoveragePlan{}, fmt.Errorf("%w: %q is outside changed-since-prior-cycle + neighbor scope", ErrCycle2UnscopedFullRead, name)
			}
		}
		scope = allowed
	}
	personas := reviewGovUniqueSorted(req.Personas)
	if len(personas) == 0 {
		personas = []string{"standard"}
	}
	plan := ReviewCoveragePlan{
		AllowedScopePaths: append([]string(nil), scope...),
		CoveredPaths:      append([]string(nil), scope...),
		Complete:          true,
	}
	assignmentCount := len(routes)
	if len(personas) > assignmentCount {
		assignmentCount = len(personas)
	}
	plan.Assignments = make([]ReviewCoverageAssignment, assignmentCount)
	for i := range plan.Assignments {
		plan.Assignments[i] = ReviewCoverageAssignment{
			ModelRoute: routes[i%len(routes)],
			Persona:    personas[i%len(personas)],
		}
	}
	covered := map[string]bool{}
	for i, name := range scope {
		assignment := i % len(plan.Assignments)
		plan.Assignments[assignment].ReadPaths = append(plan.Assignments[assignment].ReadPaths, name)
		covered[name] = true
	}
	for _, name := range scope {
		if !covered[name] {
			plan.Complete = false
		}
	}
	return plan, nil
}

func validateReviewCycle1Proof(req ReviewCoverageRequest) error {
	proof := req.CallerAuthorityCycle1Proof
	if proof == nil {
		return errors.New("cycle-1 proof is required")
	}
	if strings.TrimSpace(req.CallerAuthoritySubjectID) == "" ||
		strings.TrimSpace(req.CallerAuthorityCandidateHead) == "" {
		return errors.New("caller-authoritative subject and candidate head are required")
	}
	if proof.SubjectID != req.CallerAuthoritySubjectID {
		return errors.New("cycle-1 proof subject does not match caller-authoritative subject")
	}
	if proof.CandidateHeadOID != req.CallerAuthorityCandidateHead {
		return errors.New("cycle-1 proof candidate does not match caller-authoritative candidate")
	}
	if !reviewGovValidFullOID(proof.BaseOID) ||
		!reviewGovValidFullOID(proof.Cycle1HeadOID) ||
		!reviewGovValidFullOID(proof.CandidateHeadOID) {
		return errors.New("cycle-1 proof requires full base, cycle-1, and candidate OIDs")
	}
	if proof.Verdict != "PASS" {
		return errors.New("cycle-1 proof must bind a PASS verdict")
	}
	if proof.DistinctModelRoutes < MinAdversarialDistinctModels {
		return fmt.Errorf("cycle-1 proof records %d routes, require %d", proof.DistinctModelRoutes, MinAdversarialDistinctModels)
	}
	if !proof.Cycle1IsAncestor {
		return errors.New("cycle-1 head must be an ancestor of the candidate")
	}
	return nil
}

func validateReviewDocsOnlyTierB(req ReviewCoverageRequest) error {
	if req.Cycle != 1 {
		return errors.New("docs-only Tier B admission is valid only on cycle 1")
	}
	if len(req.ChangedFiles) == 0 {
		return errors.New("docs-only Tier B admission requires changed files")
	}
	for _, name := range req.ChangedFiles {
		canonical, err := reviewGovCanonicalPathSet([]string{name})
		if err != nil {
			return err
		}
		if !IsReviewProsePath(canonical[0]) ||
			ClassifyReviewFindingTier(req.ProseRoots, ReviewFindingInput{Path: canonical[0]}) != ReviewTierSemantic {
			return fmt.Errorf("changed path %q is not documentation", name)
		}
	}
	return nil
}

// IsReviewProsePath reports whether a path is accepted by the docs-only review producer contract.
func IsReviewProsePath(name string) bool {
	lower := strings.ToLower(path.Clean(strings.ReplaceAll(name, `\`, "/")))
	ext := path.Ext(lower)
	base := path.Base(lower)
	return ext == ".md" || ext == ".markdown" || ext == ".txt" || base == "readme" || base == "changelog"
}

func reviewGovCallerRouteIdentity(route ReviewModelRoute) (string, string, error) {
	identifier := strings.TrimSpace(route.RouteID)
	family := strings.TrimSpace(route.ModelFamily)
	provider := strings.TrimSpace(route.ModelProvider)
	effort := strings.TrimSpace(route.ReasoningEffort)
	if family == "" || provider == "" || effort == "" {
		return "", "", errors.New("model-family, model-provider, and reasoning-effort tuple is required")
	}
	tuple := strings.ToLower(provider) + "/" + strings.ToLower(family) + "/" + strings.ToLower(effort)
	if identifier == "" {
		identifier = provider + "/" + family
		identifier += "/" + effort
	}
	if strings.HasPrefix(strings.ToLower(identifier), "declared-route-") {
		return "", "", errors.New("synthetic declared-route identifier is forbidden")
	}
	return identifier, tuple, nil
}

// ValidateReviewerPayloadPreflight verifies a trailing ACK, caller-authoritative
// identity, scope subsets, safe read depth, and source fingerprint. Git
// workspaces bind live paths to the candidate commit/tree; non-Git workspaces
// use a contained on-disk snapshot. Authority-owned deleted paths use tombstones.
func ValidateReviewerPayloadPreflight(ctx context.Context, workspaceRoot string, expected ReviewerExpectation, payload ReviewerPayload) error {
	if ctx == nil {
		return errors.New("review payload: context is required")
	}
	ctx, cancel := context.WithTimeout(ctx, MaxAckValidationDuration)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("review payload: context: %w", err)
	}
	if strings.TrimSpace(expected.ReviewID) == "" || strings.TrimSpace(expected.SubjectID) == "" || strings.TrimSpace(expected.CandidateHeadOrTreeOID) == "" {
		return errors.New("review payload: expected review, subject, and candidate identity are required")
	}
	if payload.ReviewID != expected.ReviewID || payload.SubjectID != expected.SubjectID || payload.CandidateHeadOrTreeOID != expected.CandidateHeadOrTreeOID {
		return errors.New("review payload: payload identity does not match caller-authoritative expectation")
	}
	if payload.LeafDepth < 0 || payload.LeafDepth > 1 {
		return fmt.Errorf("review payload: leaf_depth %d exceeds 1", payload.LeafDepth)
	}
	text := strings.TrimSpace(payload.Text + "\n" + payload.Body)
	if !utf8.ValidString(payload.Text) || !utf8.ValidString(payload.Body) {
		return errors.New("review payload: text payload is not valid UTF-8")
	}
	required, err := reviewGovCanonicalPathSet(expected.AssignedRequiredPaths)
	if err != nil {
		return fmt.Errorf("review payload: required paths: %w", err)
	}
	allowed, err := reviewGovCanonicalPathSet(expected.AllowedScopePaths)
	if err != nil {
		return fmt.Errorf("review payload: allowed paths: %w", err)
	}
	deleted, err := reviewGovCanonicalPathSet(expected.DeletedPaths)
	if err != nil {
		return fmt.Errorf("review payload: deleted paths: %w", err)
	}
	reads, err := reviewGovCanonicalPathSet(payload.ReadPaths)
	if err != nil {
		return fmt.Errorf("review payload: read paths: %w", err)
	}
	if len(required) == 0 || len(allowed) == 0 {
		return errors.New("review payload: assigned-required and allowed-scope paths are required")
	}
	if len(reads) == 0 {
		return errors.New("review payload: read_paths is empty")
	}
	if len(reads) > maxReviewPayloadFiles {
		return fmt.Errorf("review payload: read path count %d exceeds %d", len(reads), maxReviewPayloadFiles)
	}
	allowedSet := reviewGovStringSet(allowed)
	requiredSet := reviewGovStringSet(required)
	readSet := reviewGovStringSet(reads)
	deletedSet := reviewGovStringSet(deleted)
	for _, name := range reads {
		if !allowedSet[name] {
			return fmt.Errorf("review payload: read path %q is outside allowed scope", name)
		}
	}
	for _, name := range required {
		if !readSet[name] {
			return fmt.Errorf("review payload: assigned required path %q was not read", name)
		}
	}
	for _, name := range deleted {
		if !requiredSet[name] {
			return fmt.Errorf("review payload: expected deleted path %q is not assigned as required", name)
		}
	}

	filesByPath := map[string]ReviewerPayloadFile{}
	for _, file := range payload.Files {
		name, ok := reviewGovCanonicalSlashPath(file.Path)
		if !ok {
			return fmt.Errorf("review payload: invalid file path %q", file.Path)
		}
		if _, duplicate := filesByPath[name]; duplicate {
			return fmt.Errorf("review payload: duplicate file payload %q", name)
		}
		if file.Deleted && !deletedSet[name] {
			return fmt.Errorf("review payload: unexpected deleted tombstone %q", name)
		}
		filesByPath[name] = file
	}
	for name := range filesByPath {
		if !readSet[name] {
			return fmt.Errorf("review payload: file payload %q is not in read_paths", name)
		}
	}
	for _, name := range deleted {
		file, ok := filesByPath[name]
		if !ok || !file.Deleted {
			return fmt.Errorf("review payload: missing deleted tombstone for %q", name)
		}
	}
	actual, err := reviewGovReadCandidateFiles(ctx, workspaceRoot, expected.CandidateHeadOrTreeOID, reads, deletedSet)
	if err != nil {
		return err
	}
	for _, name := range reads {
		raw := actual[name]
		if file, ok := filesByPath[name]; ok {
			claimed := file.RawBytes
			if len(claimed) == 0 {
				claimed = file.Bytes
			}
			if len(claimed) > 0 && !reviewGovBytesEqual(claimed, raw) {
				return fmt.Errorf("review payload: file bytes disagree with candidate source for %q", name)
			}
			if file.ByteLen != 0 && file.ByteLen != len(raw) {
				return fmt.Errorf("review payload: byte length disagrees for %q", name)
			}
			sum := sha256.Sum256(raw)
			if file.SHA256Hex != "" && !strings.EqualFold(file.SHA256Hex, hex.EncodeToString(sum[:])) {
				return fmt.Errorf("review payload: SHA-256 disagrees for %q", name)
			}
		}
	}
	fingerprint, err := ReviewSourceFingerprint(reads, actual)
	if err != nil {
		return err
	}
	declaredFingerprint := strings.ToLower(strings.TrimSpace(payload.SourceFingerprint))
	ackText := strings.TrimSpace(text)
	if payload.ACK != "" {
		ackText = strings.TrimSpace(payload.ACK)
	}
	if payload.ACKToken != "" {
		ackText = strings.TrimSpace(payload.ACKToken)
	}
	ackPrefix := "ACK:" + expected.ReviewID + ":"
	ackIndex := strings.LastIndex(ackText, ackPrefix)
	if ackIndex < 0 || strings.TrimSpace(ackText[ackIndex:]) != ackText[ackIndex:] {
		return errors.New("review payload: trailing ACK is missing")
	}
	ackFingerprint := strings.TrimPrefix(ackText[ackIndex:], ackPrefix)
	if strings.ContainsAny(ackFingerprint, " \t\r\n") || len(ackFingerprint) != 64 {
		return errors.New("review payload: trailing ACK fingerprint is invalid")
	}
	if !strings.EqualFold(ackFingerprint, fingerprint) {
		return errors.New("review payload: trailing ACK fingerprint does not match candidate source bytes")
	}
	if declaredFingerprint != "" && !strings.EqualFold(declaredFingerprint, fingerprint) {
		return errors.New("review payload: declared source fingerprint does not match candidate source bytes")
	}
	return nil
}

type reviewGovCandidateSource struct {
	workspaceRoot string
	oid           string
	git           bool
}

type reviewGovGitPathState struct {
	readPath string
}

func reviewGovReadCandidateFiles(
	ctx context.Context,
	workspaceRoot string,
	candidateOID string,
	reads []string,
	deletedSet map[string]bool,
) (map[string][]byte, error) {
	source, err := reviewGovResolveCandidateSource(ctx, workspaceRoot, candidateOID)
	if err != nil {
		return nil, err
	}
	if source.git {
		return reviewGovReadGitCandidateFiles(ctx, source, reads, deletedSet)
	}
	return reviewGovReadSnapshotFiles(ctx, source.workspaceRoot, reads, deletedSet)
}

func reviewGovResolveCandidateSource(ctx context.Context, workspaceRoot, candidateOID string) (reviewGovCandidateSource, error) {
	absRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: resolve workspace root: %w", err)
	}
	root, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: resolve workspace root: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return reviewGovCandidateSource{}, errors.New("review payload: workspace root is not a directory")
	}
	gitMarker := filepath.Join(root, ".git")
	_, markerErr := os.Lstat(gitMarker)
	hasGitMarker := markerErr == nil
	if markerErr != nil && !errors.Is(markerErr, os.ErrNotExist) {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: inspect Git workspace marker: %w", markerErr)
	}

	probe, err := reviewGovRunGit(ctx, root, []string{"rev-parse", "--show-toplevel"}, 64<<10)
	if err != nil {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: probe Git workspace: %w", err)
	}
	if probe.ExitCode != 0 {
		stderr := strings.ToLower(string(probe.Stderr))
		notRepository := strings.Contains(stderr, "not a git repository") ||
			strings.Contains(stderr, "not in a git directory")
		if !hasGitMarker && notRepository {
			return reviewGovCandidateSource{workspaceRoot: root}, nil
		}
		return reviewGovCandidateSource{}, fmt.Errorf(
			"review payload: probe Git workspace failed: %s",
			reviewGovGitDiagnostic(probe.Stderr),
		)
	}

	topRaw, err := reviewGovGitSingleLine(probe.Stdout, "working tree root")
	if err != nil {
		return reviewGovCandidateSource{}, err
	}
	topAbs, err := filepath.Abs(topRaw)
	if err != nil {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: resolve Git working tree root: %w", err)
	}
	top, err := filepath.EvalSymlinks(topAbs)
	if err != nil {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: resolve Git working tree root: %w", err)
	}
	rel, err := filepath.Rel(top, root)
	if err != nil || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return reviewGovCandidateSource{}, errors.New("review payload: Git working tree is not bound to the workspace root")
	}
	if rel != "." {
		return reviewGovCandidateSource{}, errors.New("review payload: workspace resolves below the Git working tree root")
	}
	if !reviewGovValidCandidateOID(candidateOID) {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: candidate Git OID %q is invalid", candidateOID)
	}

	resolved, err := reviewGovRunGit(ctx, root, []string{
		"rev-parse", "--disambiguate=" + candidateOID,
	}, 64<<10)
	if err != nil {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: resolve candidate Git OID %q: %w", candidateOID, err)
	}
	if resolved.ExitCode != 0 {
		return reviewGovCandidateSource{}, fmt.Errorf(
			"review payload: candidate Git OID %q is unresolvable or ambiguous: %s",
			candidateOID,
			reviewGovGitDiagnostic(resolved.Stderr),
		)
	}
	oidRaw := bytes.TrimSpace(resolved.Stdout)
	if len(oidRaw) == 0 || !utf8.Valid(oidRaw) || bytes.ContainsAny(oidRaw, "\r\n") {
		return reviewGovCandidateSource{}, fmt.Errorf(
			"review payload: candidate Git OID %q is unresolvable or ambiguous",
			candidateOID,
		)
	}
	oid := string(oidRaw)
	if !reviewGovValidCandidateOID(oid) || len(oid) < 40 {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: candidate Git OID %q did not resolve to a full object ID", candidateOID)
	}

	objectType, err := reviewGovRunGit(ctx, root, []string{"cat-file", "-t", oid}, 64<<10)
	if err != nil {
		return reviewGovCandidateSource{}, fmt.Errorf("review payload: inspect candidate Git OID %q: %w", candidateOID, err)
	}
	if objectType.ExitCode != 0 {
		return reviewGovCandidateSource{}, fmt.Errorf(
			"review payload: candidate Git OID %q cannot be inspected: %s",
			candidateOID,
			reviewGovGitDiagnostic(objectType.Stderr),
		)
	}
	kind, err := reviewGovGitSingleLine(objectType.Stdout, "candidate object type")
	if err != nil {
		return reviewGovCandidateSource{}, err
	}
	if kind != "commit" && kind != "tree" {
		return reviewGovCandidateSource{}, fmt.Errorf(
			"review payload: candidate Git OID %q resolves to %q, not commit or tree",
			candidateOID,
			kind,
		)
	}
	return reviewGovCandidateSource{
		workspaceRoot: root,
		oid:           oid,
		git:           true,
	}, nil
}

func reviewGovReadSnapshotFiles(
	ctx context.Context,
	workspaceRoot string,
	reads []string,
	deletedSet map[string]bool,
) (map[string][]byte, error) {
	actual := make(map[string][]byte, len(reads))
	totalBytes := 0
	for _, name := range reads {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("review payload: context expired while reading %q: %w", name, err)
		}
		var raw []byte
		if deletedSet[name] {
			resolved, err := ResolveContainedPath(workspaceRoot, filepath.FromSlash(name))
			if err != nil {
				return nil, fmt.Errorf("review payload: resolve deleted path %q: %w", name, err)
			}
			_, statErr := os.Lstat(resolved)
			switch {
			case statErr == nil:
				return nil, fmt.Errorf("review payload: deleted path %q still exists on disk", name)
			case !errors.Is(statErr, os.ErrNotExist):
				return nil, fmt.Errorf("review payload: inspect deleted path %q: %w", name, statErr)
			}
			raw = []byte(reviewDeletedTombstoneContent)
		} else {
			remaining := maxReviewPayloadBytes - totalBytes
			var err error
			raw, _, err = ReadContainedReviewFile(workspaceRoot, name, int64(remaining)+1)
			if err != nil {
				return nil, fmt.Errorf("review payload: read %q: %w", name, err)
			}
		}
		totalBytes += len(raw)
		if totalBytes > maxReviewPayloadBytes {
			return nil, fmt.Errorf("review payload: cumulative bytes %d exceed %d", totalBytes, maxReviewPayloadBytes)
		}
		actual[name] = raw
	}
	return actual, nil
}

func reviewGovReadGitCandidateFiles(
	ctx context.Context,
	source reviewGovCandidateSource,
	reads []string,
	deletedSet map[string]bool,
) (map[string][]byte, error) {
	states := make([]reviewGovGitPathState, len(reads))
	var metadataInput bytes.Buffer
	for index, name := range reads {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("review payload: context expired while binding %q: %w", name, err)
		}
		if _, err := ResolveContainedPath(source.workspaceRoot, filepath.FromSlash(name)); err != nil {
			return nil, fmt.Errorf("review payload: candidate path %q escapes workspace: %w", name, err)
		}
		if strings.ContainsAny(name, "\r\n") {
			return nil, fmt.Errorf("review payload: candidate path %q contains a Git batch delimiter", name)
		}
		repoPath := name
		spec := source.oid + ":" + repoPath
		states[index] = reviewGovGitPathState{readPath: name}
		metadataInput.WriteString(spec)
		metadataInput.WriteByte('\n')
	}
	if metadataInput.Len() > maxReviewPayloadBytes {
		return nil, fmt.Errorf(
			"review payload: candidate path metadata exceeds %d bytes",
			maxReviewPayloadBytes,
		)
	}

	outputLimit := int64(maxReviewPayloadBytes+metadataInput.Len()) + int64(len(states))*128 + 4096
	candidate, err := reviewGovRunGitBatch(ctx, source.workspaceRoot, "--batch", metadataInput.Bytes(), outputLimit)
	if err != nil {
		return nil, fmt.Errorf("review payload: read candidate paths: %w", err)
	}
	return reviewGovDecodeGitCandidateBatch(candidate, states, deletedSet)
}

func reviewGovDecodeGitCandidateBatch(
	raw []byte,
	states []reviewGovGitPathState,
	deletedSet map[string]bool,
) (map[string][]byte, error) {
	actual := make(map[string][]byte, len(states))
	totalBytes := 0
	offset := 0
	for _, state := range states {
		relativeEnd := bytes.IndexByte(raw[offset:], '\n')
		if relativeEnd < 0 {
			return nil, fmt.Errorf("review payload: malformed Git candidate header for %q", state.readPath)
		}
		header := raw[offset : offset+relativeEnd]
		offset += relativeEnd + 1
		if bytes.HasSuffix(header, []byte(" missing")) {
			if !deletedSet[state.readPath] {
				return nil, fmt.Errorf(
					"review payload: path %q is deleted in the candidate but was supplied as live",
					state.readPath,
				)
			}
			tombstone := []byte(reviewDeletedTombstoneContent)
			totalBytes += len(tombstone)
			if totalBytes > maxReviewPayloadBytes {
				return nil, fmt.Errorf("review payload: cumulative bytes %d exceed %d", totalBytes, maxReviewPayloadBytes)
			}
			actual[state.readPath] = tombstone
			continue
		}
		fields := bytes.Fields(header)
		if len(fields) != 3 || !reviewGovValidFullOID(string(fields[0])) {
			return nil, fmt.Errorf("review payload: malformed Git candidate header for %q", state.readPath)
		}
		size, err := strconv.ParseInt(string(fields[2]), 10, 64)
		remaining := len(raw) - offset
		if err != nil || size < 0 || remaining <= 0 || size > int64(remaining-1) {
			return nil, fmt.Errorf("review payload: malformed Git object size for %q", state.readPath)
		}
		end := offset + int(size)
		if raw[end] != '\n' {
			return nil, fmt.Errorf("review payload: truncated Git candidate object for %q", state.readPath)
		}
		data := raw[offset:end]
		offset = end + 1
		if deletedSet[state.readPath] {
			return nil, fmt.Errorf(
				"review payload: path %q is present in the candidate but was claimed deleted",
				state.readPath,
			)
		}
		kind := string(fields[1])
		if kind != "blob" {
			return nil, fmt.Errorf(
				"review payload: path %q is %q in the candidate, not a file",
				state.readPath,
				kind,
			)
		}
		totalBytes += len(data)
		if totalBytes > maxReviewPayloadBytes {
			return nil, fmt.Errorf("review payload: cumulative bytes %d exceed %d", totalBytes, maxReviewPayloadBytes)
		}
		actual[state.readPath] = bytes.Clone(data)
	}
	if offset != len(raw) {
		return nil, errors.New("review payload: unexpected trailing Git candidate data")
	}
	return actual, nil
}

func reviewGovRunGit(ctx context.Context, root string, args []string, maxOutputBytes int64) (ExecResult, error) {
	argv := append([]string{"git", "--no-replace-objects", "--no-optional-locks"}, args...)
	return ExecFixedArgv(ctx, ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           argv,
		Dir:            root,
		Env:            reviewGovSanitizedGitEnv(),
		MaxOutputBytes: maxOutputBytes,
		WorkspaceRoot:  root,
	})
}

func reviewGovRunGitBatch(
	ctx context.Context,
	root string,
	mode string,
	input []byte,
	maxOutputBytes int64,
) ([]byte, error) {
	if mode != "--batch" {
		return nil, fmt.Errorf("review payload: unsupported Git batch mode %q", mode)
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return nil, fmt.Errorf("resolve git executable: %w", err)
	}
	if !filepath.IsAbs(gitPath) {
		return nil, fmt.Errorf("resolve git executable: non-absolute path %q", gitPath)
	}
	if err := rejectScriptExecutable(gitPath, root); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var overflow atomic.Bool
	stdout := &boundedBuffer{limit: maxOutputBytes, overflow: &overflow, cancel: cancel}
	stderr := &boundedBuffer{limit: 64 << 10, overflow: &overflow, cancel: cancel}
	cmd := exec.CommandContext(
		runCtx,
		gitPath,
		"--no-replace-objects",
		"--no-optional-locks",
		"cat-file",
		mode,
	)
	cmd.Dir = root
	cmd.Env = reviewGovSanitizedGitEnv()
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = 500 * time.Millisecond
	err = cmd.Run()
	if overflow.Load() {
		return nil, fmt.Errorf("%w: Git output exceeded %d bytes", ErrExecOutputTooLarge, maxOutputBytes)
	}
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("git cat-file %s: %s", mode, reviewGovGitDiagnostic(stderr.Bytes()))
	}
	return stdout.Bytes(), nil
}

func reviewGovSanitizedGitEnv() []string {
	env := make([]string, 0, len(os.Environ())+4)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "GIT_") || upper == "LC_ALL" || upper == "LANG" || upper == "LANGUAGE" {
			continue
		}
		env = append(env, entry)
	}
	return append(env,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_OPTIONAL_LOCKS=0",
		"LC_ALL=C",
	)
}

func reviewGovGitSingleLine(raw []byte, label string) (string, error) {
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("review payload: Git %s is not valid UTF-8", label)
	}
	value := strings.TrimSpace(string(raw))
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return "", fmt.Errorf("review payload: malformed Git %s", label)
	}
	return value, nil
}

func reviewGovGitDiagnostic(raw []byte) string {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return "git command failed"
	}
	const limit = 1024
	if len(text) > limit {
		text = text[:limit] + "..."
	}
	return text
}

func reviewGovValidCandidateOID(value string) bool {
	if value == "" || len(value) < 4 || len(value) > 64 {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func reviewGovValidFullOID(value string) bool {
	return reviewGovValidCandidateOID(value) && (len(value) == 40 || len(value) == 64)
}

// ReviewSourceFingerprint computes the canonical length-prefixed SHA-256
// fingerprint of reviewer read paths and their candidate bytes or tombstone evidence.
func ReviewSourceFingerprint(readPaths []string, files map[string][]byte) (string, error) {
	paths := append([]string(nil), readPaths...)
	sort.Strings(paths)
	h := sha256.New()
	var size [8]byte
	for _, name := range paths {
		raw, ok := files[name]
		if !ok {
			return "", fmt.Errorf("review payload: fingerprint is missing bytes for %q", name)
		}
		binary.BigEndian.PutUint64(size[:], uint64(len(name)))
		_, _ = h.Write(size[:])
		_, _ = h.Write([]byte(name))
		binary.BigEndian.PutUint64(size[:], uint64(len(raw)))
		_, _ = h.Write(size[:])
		_, _ = h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ComputeFindingsYield tallies normalized true-positive, duplicate, and
// invalid-evidence outcomes.
func ComputeFindingsYield(outcomes []ClassifiedFindingOutcome) FindingsYieldSummary {
	summary := FindingsYieldSummary{Total: len(outcomes)}
	for _, item := range outcomes {
		value := strings.ToLower(strings.TrimSpace(item.Outcome))
		if value == "" {
			value = strings.ToLower(strings.TrimSpace(item.Classification))
		}
		switch value {
		case "true_positive", "true-positive", "valid":
			summary.TruePositive++
		case "duplicate", "deduplicated":
			summary.Duplicate++
		case "invalid_evidence", "invalid-evidence", "invalid":
			summary.InvalidEvidence++
		}
	}
	return summary
}

func reviewGovValidatePrefix(workspaceRoot, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" || strings.Contains(value, `\`) {
		return "", errors.New("must be a non-empty clean slash path")
	}
	clean, ok := reviewGovCanonicalSlashPath(value)
	if !ok || clean == "." {
		return "", fmt.Errorf("%q is not a clean workspace-relative path", raw)
	}
	if _, err := ResolveContainedPath(workspaceRoot, filepath.FromSlash(clean)); err != nil {
		return "", fmt.Errorf("%q is not contained in the workspace: %w", raw, err)
	}
	return clean, nil
}

func reviewGovCanonicalSlashPath(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, `\`) || filepath.IsAbs(value) || path.IsAbs(value) || reviewGovHasDrivePrefix(value) {
		return "", false
	}
	clean := path.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || clean != strings.TrimPrefix(value, "./") {
		return "", false
	}
	return strings.TrimPrefix(clean, "./"), true
}

func reviewGovHasDrivePrefix(value string) bool {
	return len(value) >= 2 && ((value[0] >= 'A' && value[0] <= 'Z') || (value[0] >= 'a' && value[0] <= 'z')) && value[1] == ':'
}

func normalizeReviewProseRoots(roots ReviewProseRootConfig) ReviewProseRootConfig {
	defaults := defaultReviewProseRoots()
	if roots.DocsRoot == "" {
		roots.DocsRoot = defaults.DocsRoot
	}
	if roots.DocsClosureSubdir == "" {
		roots.DocsClosureSubdir = reviewGovFirstNonEmpty(roots.ClosureSubdir, defaults.DocsClosureSubdir)
	}
	if roots.ClosureSubdir == "" {
		roots.ClosureSubdir = roots.DocsClosureSubdir
	}
	if roots.DocsClosureRoot == "" {
		roots.DocsClosureRoot = reviewGovFirstNonEmpty(roots.ClosureRoot, path.Join(roots.DocsRoot, roots.DocsClosureSubdir))
	}
	roots.ClosureRoot = roots.DocsClosureRoot
	if roots.ClosureEvidenceRoot == "" {
		roots.ClosureEvidenceRoot = path.Join(roots.DocsClosureRoot, "evidence")
	}
	if len(roots.BacklogRoots) == 0 {
		roots.BacklogRoots = defaults.BacklogRoots
	}
	return roots
}

func defaultReviewProseRoots() ReviewProseRootConfig {
	return ReviewProseRootConfig{
		DocsRoot:            "docs",
		DocsClosureSubdir:   "closure",
		ClosureSubdir:       "closure",
		DocsClosureRoot:     "docs/closure",
		ClosureRoot:         "docs/closure",
		ClosureEvidenceRoot: "docs/closure/evidence",
		BacklogRoots:        []string{".backlog", ".backlogit"},
		LegacyBacklogRoots:  []string{".backlogit"},
	}
}

func reviewGovHasTierAHardImpact(f ReviewFindingInput) bool {
	if f.BehavioralOrTestImpact || f.SecurityOrContainmentImpact || f.EvidenceIntegrityImpact || f.MachineGateContractImpact {
		return true
	}
	severity := strings.ToUpper(strings.TrimSpace(f.Severity))
	if severity == "P0" || strings.EqualFold(strings.TrimSpace(f.AutofixClass), "gated_auto") {
		return true
	}
	combined := strings.ToLower(strings.Join([]string{
		f.Category, f.Persona, f.Dimension, f.Summary, f.Body, f.LineText, f.GateKey,
	}, "\n"))
	if combined == "" {
		combined = strings.ToLower(strings.TrimSpace(f.Path))
	}
	for _, code := range reviewMachineCodes {
		if strings.Contains(strings.ToUpper(combined), code) {
			return true
		}
	}
	for _, key := range reviewGateKeys {
		if reviewGovContainsToken(combined, key) {
			return true
		}
	}
	for _, token := range []string{
		"rc-1", "rc-4", "rc-11", "security", "containment", "constitution", "policy",
		"template-integrity", "template parity", "schema", "frontmatter", "behavioral",
		"test impact", "tdd", "bdd", "compile", "runtime", "machine gate", "gate contract",
	} {
		if strings.Contains(combined, token) {
			return true
		}
	}
	for i := 1; i <= 21; i++ {
		if strings.Contains(combined, fmt.Sprintf("p-%03d", i)) {
			return true
		}
	}
	return false
}

func reviewGovContainsToken(haystack, token string) bool {
	index := strings.Index(haystack, token)
	for index >= 0 {
		beforeOK := index == 0 || !(reviewGovIdentifierChar(haystack[index-1]))
		after := index + len(token)
		afterOK := after == len(haystack) || !reviewGovIdentifierChar(haystack[after])
		if beforeOK && afterOK {
			return true
		}
		next := strings.Index(haystack[index+len(token):], token)
		if next < 0 {
			break
		}
		index += len(token) + next
	}
	return false
}

func reviewGovIdentifierChar(value byte) bool {
	return value == '_' || value == '-' || (value >= 'a' && value <= 'z') || (value >= '0' && value <= '9')
}

func isControlPlaneBacklogPath(roots ReviewProseRootConfig, target string) bool {
	for _, backlogRoot := range roots.BacklogRoots {
		controls := []string{
			path.Join(backlogRoot, "stash.jsonl"),
			path.Join(backlogRoot, "archive", "stash.jsonl"),
			path.Join(backlogRoot, "checkpoints"),
			path.Join(backlogRoot, "archive", "checkpoints"),
			path.Join(backlogRoot, "archive", "checkpoint-amendments"),
			path.Join(backlogRoot, "archive", "checkpoint-repairs"),
			path.Join(backlogRoot, "reconcile"),
		}
		for _, control := range controls {
			if reviewGovPathInRoot(target, control) || strings.EqualFold(target, control) {
				return true
			}
		}
	}
	return false
}

func reviewGovPathInRoot(target, root string) bool {
	target = strings.TrimSuffix(target, "/")
	root = strings.TrimSuffix(root, "/")
	return strings.EqualFold(target, root) || strings.HasPrefix(strings.ToLower(target), strings.ToLower(root)+"/")
}

func reviewGovIsProseFile(target string) bool {
	lower := strings.ToLower(target)
	return strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown") || strings.HasSuffix(lower, ".txt")
}

func isPRBodyTarget(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	return lower == "pr body" || lower == "pr_body" || lower == "pull request body" || lower == "github pr body"
}

func reviewGovCanonicalPathSet(values []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		canonical, ok := reviewGovCanonicalSlashPath(value)
		if !ok {
			return nil, fmt.Errorf("invalid workspace-relative slash path %q", value)
		}
		if !seen[canonical] {
			seen[canonical] = true
			out = append(out, canonical)
		}
	}
	sort.Strings(out)
	return out, nil
}

func reviewGovStringSet(values []string) map[string]bool {
	out := map[string]bool{}
	for _, value := range values {
		out[value] = true
	}
	return out
}

func reviewGovUniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func reviewGovFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func reviewGovBytesEqual(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
