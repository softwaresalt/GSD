package review

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	// ReviewFixDAGSchemaVersion identifies the fix-DAG contract.
	ReviewFixDAGSchemaVersion = "1.0.0"
	// ReviewCycleReceiptSchemaVersion identifies the durable review-cycle receipt.
	ReviewCycleReceiptSchemaVersion = "1.0.0"
)

// ReviewerVerdictFinding is one strict reviewer finding.
type ReviewerVerdictFinding struct {
	ID          string   `json:"id"`
	Severity    string   `json:"severity"`
	File        string   `json:"file,omitempty"`
	LineRange   string   `json:"line_range,omitempty"`
	C1InScope   *bool    `json:"c1_in_scope"`
	Summary     string   `json:"summary"`
	Remediation string   `json:"remediation,omitempty"`
	OwnedPaths  []string `json:"owned_paths,omitempty"`
}

// ReviewerVerdict is the normalized, caller-bound result emitted by one persona.
type ReviewerVerdict struct {
	SchemaVersion      string                   `json:"schema_version"`
	Persona            string                   `json:"persona"`
	ReviewPass         int                      `json:"review_pass"`
	FixCyclesCompleted int                      `json:"fix_cycles_completed"`
	ACKHeadSHA         string                   `json:"ack_head_sha"`
	ScopeMode          string                   `json:"scope_mode"`
	Verdict            string                   `json:"verdict"`
	Findings           []ReviewerVerdictFinding `json:"findings"`
}

type reviewerLeafFindingWire struct {
	File         string   `json:"file"`
	Line         int      `json:"line,omitempty"`
	Severity     string   `json:"severity"`
	C1InScope    *bool    `json:"c1_in_scope"`
	AutofixClass string   `json:"autofix_class,omitempty"`
	Category     string   `json:"category,omitempty"`
	Finding      string   `json:"finding,omitempty"`
	Issue        string   `json:"issue,omitempty"`
	Rule         string   `json:"rule,omitempty"`
	Fix          string   `json:"fix,omitempty"`
	LineRange    string   `json:"line_range,omitempty"`
	OwnedPaths   []string `json:"owned_paths,omitempty"`
	Confidence   *float64 `json:"confidence,omitempty"`
}

// ReviewFixFinding identifies the canonical writes required to remediate one
// in-scope blocking review finding.
type ReviewFixFinding struct {
	ID         string   `json:"id"`
	Severity   string   `json:"severity"`
	Summary    string   `json:"summary,omitempty"`
	C1InScope  *bool    `json:"c1_in_scope"`
	OwnedPaths []string `json:"owned_paths"`
	DependsOn  []string `json:"depends_on,omitempty"`
	Persona    string   `json:"persona,omitempty"`
	ShipmentID string   `json:"shipment_id,omitempty"`
	SubjectID  string   `json:"subject_id,omitempty"`
	HeadOID    string   `json:"head_oid,omitempty"`
	ReviewPass int      `json:"review_pass,omitempty"`
}

// ReviewFixPlanBinding identifies the durable CONTINUE receipt that authorizes
// one remediation plan.
type ReviewFixPlanBinding struct {
	ShipmentID string `json:"shipment_id"`
	SubjectID  string `json:"subject_id"`
	HeadOID    string `json:"head_oid"`
	ReviewPass int    `json:"review_pass"`
}

// ReviewFixNode is one file-disjoint remediation unit in a Fix-DAG wave.
type ReviewFixNode struct {
	ID         string   `json:"id"`
	OwnedPaths []string `json:"owned_paths"`
	FindingIDs []string `json:"finding_ids,omitempty"`
	DependsOn  []string `json:"depends_on,omitempty"`
}

// ReviewFixWave contains nodes that may execute concurrently.
type ReviewFixWave struct {
	Index int             `json:"index"`
	Nodes []ReviewFixNode `json:"nodes"`
}

// ReviewFixDAG is the deterministic wave plan consumed by Ship.
type ReviewFixDAG struct {
	SchemaVersion string          `json:"schema_version"`
	MaxWorkers    int             `json:"max_workers"`
	Waves         []ReviewFixWave `json:"waves"`
}

// ReviewCycle1Proof is caller-authenticated evidence that permits a lean later
// review pass. Only trusted caller context may populate it.
type ReviewCycle1Proof struct {
	SubjectID           string `json:"subject_id"`
	BaseOID             string `json:"base_oid"`
	Cycle1HeadOID       string `json:"cycle1_head_oid"`
	CandidateHeadOID    string `json:"candidate_head_oid"`
	DistinctModelRoutes int    `json:"distinct_model_routes"`
	Verdict             string `json:"verdict"`
	Cycle1IsAncestor    bool   `json:"cycle1_is_ancestor"`
}

// ReviewCycleAttestation records one persona outcome at a committed head.
type ReviewCycleAttestation struct {
	Persona            string   `json:"persona"`
	ReviewPass         int      `json:"review_pass"`
	FixCyclesCompleted int      `json:"fix_cycles_completed"`
	HeadOID            string   `json:"head_oid"`
	Verdict            string   `json:"verdict"`
	ChangedFiles       []string `json:"changed_files,omitempty"`
	UnaffectedPaths    []string `json:"unaffected_paths,omitempty"`
}

// ReviewCycleReceipt is the durable shipment-scoped review continuity record.
type ReviewCycleReceipt struct {
	SchemaVersion       string                      `json:"schema_version"`
	ShipmentID          string                      `json:"shipment_id"`
	SubjectID           string                      `json:"subject_id"`
	BaseOID             string                      `json:"base_oid"`
	Cycle1HeadOID       string                      `json:"cycle1_head_oid"`
	DistinctModelRoutes int                         `json:"distinct_model_routes"`
	RequiredPersonas    []string                    `json:"required_personas,omitempty"`
	FixCommits          []string                    `json:"fix_commits,omitempty"`
	Attestations        []ReviewCycleAttestation    `json:"attestations,omitempty"`
	BudgetInput         *ReviewFixCycleInput        `json:"budget_input,omitempty"`
	BudgetDecisions     []ReviewCycleBudgetDecision `json:"budget_decisions,omitempty"`
	budgetAuthority     bool
}

// ReviewCycleBudgetDecision is the durable caller-bound budget transition for
// one review pass.
type ReviewCycleBudgetDecision struct {
	ShipmentID             string              `json:"shipment_id"`
	SubjectID              string              `json:"subject_id"`
	HeadOID                string              `json:"head_oid"`
	AncestorHeadOID        string              `json:"ancestor_head_oid"`
	ReviewPass             int                 `json:"review_pass"`
	BudgetStatus           string              `json:"budget_status"`
	Warnings               []string            `json:"warnings,omitempty"`
	Signals                []string            `json:"signals,omitempty"`
	FixCyclesCompleted     int                 `json:"fix_cycles_completed"`
	ExtensionsGrantedTotal int                 `json:"extensions_granted_total,omitempty"`
	AppliedGrantID         string              `json:"applied_grant_id,omitempty"`
	GrantApplied           bool                `json:"grant_applied,omitempty"`
	AutoDeferredFindingIDs []string            `json:"auto_deferred_finding_ids,omitempty"`
	UnenumeratedInScope    []string            `json:"unenumerated_in_scope_p0_p1,omitempty"`
	ExpansionPaths         []string            `json:"expansion_paths,omitempty"`
	FindingDispositions    map[string]string   `json:"finding_dispositions,omitempty"`
	FindingOwnedPaths      map[string][]string `json:"finding_owned_paths,omitempty"`
}

// AppendReviewCycleBudgetDecision evaluates and records one caller-authenticated
// budget transition without persisting the input payload as a reusable grant.
func AppendReviewCycleBudgetDecision(
	receipt *ReviewCycleReceipt,
	input ReviewFixCycleInput,
) (ReviewCycleBudgetDecision, error) {
	if receipt == nil {
		return ReviewCycleBudgetDecision{}, errors.New("review receipt: receipt is required")
	}
	if input.ShipmentID != receipt.ShipmentID || input.SubjectID != receipt.SubjectID {
		return ReviewCycleBudgetDecision{}, errors.New("review receipt: budget identity does not match receipt")
	}
	if !reviewGovValidFullOID(input.HeadOID) || !reviewGovValidFullOID(input.AncestorHeadOID) {
		return ReviewCycleBudgetDecision{}, errors.New("review receipt: budget head identities must be full commit OIDs")
	}
	if len(receipt.BudgetDecisions) > 0 && !receipt.budgetAuthority {
		return ReviewCycleBudgetDecision{}, errors.New("review receipt: prior budget decisions were not loaded from durable state")
	}
	if err := validateReviewBudgetPriorState(receipt.BudgetDecisions, input); err != nil {
		return ReviewCycleBudgetDecision{}, err
	}
	decision, err := EvaluateReviewFixCycleBudget(input)
	if err != nil {
		return ReviewCycleBudgetDecision{}, fmt.Errorf("review receipt: evaluate budget: %w", err)
	}
	findingOwnedPaths, err := reviewCycleFindingOwnedPaths(input)
	if err != nil {
		return ReviewCycleBudgetDecision{}, err
	}
	record := ReviewCycleBudgetDecision{
		ShipmentID:             input.ShipmentID,
		SubjectID:              input.SubjectID,
		HeadOID:                input.HeadOID,
		AncestorHeadOID:        input.AncestorHeadOID,
		ReviewPass:             input.ReviewPass,
		BudgetStatus:           decision.BudgetStatus,
		Warnings:               append([]string(nil), decision.Warnings...),
		Signals:                append([]string(nil), decision.Signals...),
		FixCyclesCompleted:     decision.FixCyclesCompleted,
		ExtensionsGrantedTotal: decision.ExtensionsGrantedTotal,
		AppliedGrantID:         decision.AppliedGrantID,
		GrantApplied:           decision.GrantApplied,
		AutoDeferredFindingIDs: append([]string(nil), decision.AutoDeferredFindingIDs...),
		UnenumeratedInScope:    append([]string(nil), decision.UnenumeratedInScopeP0P1...),
		ExpansionPaths:         append([]string(nil), decision.ExpansionPaths...),
		FindingDispositions:    reviewCycleFindingDispositions(input, decision),
		FindingOwnedPaths:      findingOwnedPaths,
	}
	for _, previous := range receipt.BudgetDecisions {
		if previous.SubjectID != input.SubjectID ||
			previous.HeadOID != input.HeadOID ||
			previous.ReviewPass != input.ReviewPass {
			continue
		}
		if previous.BudgetStatus == "CONTINUE" &&
			previous.GrantApplied &&
			previous.AppliedGrantID != "" &&
			input.ExtensionGrant != nil &&
			previous.AppliedGrantID == input.ExtensionGrant.GrantID &&
			reflect.DeepEqual(previous, record) {
			receipt.BudgetInput = nil
			receipt.budgetAuthority = true
			return previous, nil
		}
		if previous.BudgetStatus != "REMEDIATION_INTERVIEW_REQUIRED" &&
			previous.BudgetStatus != "DARK_MODE_HALTED" {
			return ReviewCycleBudgetDecision{}, errors.New("review receipt: immutable budget decision already exists for this subject, head, and review pass")
		}
		if record.BudgetStatus != "CONTINUE" || !record.GrantApplied {
			return ReviewCycleBudgetDecision{}, errors.New("review receipt: budget halt for this subject, head, and review pass was not continued by a valid operator grant")
		}
	}
	receipt.BudgetInput = nil
	receipt.BudgetDecisions = append(receipt.BudgetDecisions, record)
	receipt.budgetAuthority = true
	return record, nil
}

func reviewCycleFindingOwnedPaths(input ReviewFixCycleInput) (map[string][]string, error) {
	ownedPaths := make(map[string][]string, len(input.Findings))
	for _, finding := range input.Findings {
		severity := strings.ToUpper(strings.TrimSpace(finding.Severity))
		if finding.C1InScope == nil || !*finding.C1InScope ||
			(severity != "P0" && severity != "P1") {
			continue
		}
		findingID := strings.TrimSpace(finding.ID)
		if findingID == "" {
			return nil, errors.New("review receipt: finding ID is required for owned-path binding")
		}
		if _, exists := ownedPaths[findingID]; exists {
			return nil, fmt.Errorf("review receipt: duplicate finding ID %q for owned-path binding", finding.ID)
		}
		raw := append([]string(nil), finding.OwnedPaths...)
		raw = append(raw, finding.Path, finding.TargetPath)
		paths, err := reviewFixCanonicalPathsWithoutEmpty(raw)
		if err != nil {
			return nil, fmt.Errorf("review receipt: finding %q owned paths: %w", finding.ID, err)
		}
		ownedPaths[findingID] = paths
	}
	return ownedPaths, nil
}

func reviewFixCanonicalPathsWithoutEmpty(values []string) ([]string, error) {
	seen := make(map[string]bool, len(values))
	paths := make([]string, 0, len(values))
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}
		clean, ok := reviewFixCanonicalPath(value)
		if !ok {
			return nil, fmt.Errorf("invalid workspace-relative path %q", value)
		}
		if seen[clean] {
			continue
		}
		seen[clean] = true
		paths = append(paths, clean)
	}
	sort.Strings(paths)
	return paths, nil
}

func reviewCycleFindingDispositions(
	input ReviewFixCycleInput,
	decision ReviewFixCycleDecision,
) map[string]string {
	dispositions := make(map[string]string, len(input.Findings))
	extensionIDs := reviewGovStringSet(nil)
	if decision.GrantApplied && input.ExtensionGrant != nil {
		extensionIDs = reviewGovStringSet(input.ExtensionGrant.FixInScopeIDs)
	}
	for _, finding := range input.Findings {
		disposition := strings.ToUpper(strings.TrimSpace(finding.Disposition))
		if extensionIDs[finding.ID] {
			disposition = "GRANT_EXTENSION"
		} else if disposition == "GRANT_EXTENSION" && !decision.GrantApplied {
			disposition = "FIX_IN_SCOPE"
		} else if disposition == "" && finding.C1InScope != nil {
			if *finding.C1InScope {
				disposition = "FIX_IN_SCOPE"
			} else if reviewGovC2Severity(finding.Severity) {
				disposition = "DEFER_C2"
			} else {
				disposition = "ACCEPT_RESIDUAL"
			}
		}
		if disposition != "" {
			dispositions[finding.ID] = disposition
		}
	}
	return dispositions
}

func validateReviewBudgetPriorState(
	decisions []ReviewCycleBudgetDecision,
	input ReviewFixCycleInput,
) error {
	if len(decisions) == 0 {
		if input.PreviousReviewPass != 0 || input.PreviousFixCyclesCompleted != 0 ||
			input.PreviousBudgetStatus != "" || input.ExtensionsGrantedTotal != 0 ||
			len(input.AppliedGrantIDs) != 0 {
			return errors.New("review receipt: first budget transition contains unowned prior state")
		}
		return nil
	}
	sameBindingIndex := -1
	for index, decision := range decisions {
		if decision.SubjectID == input.SubjectID &&
			decision.HeadOID == input.HeadOID &&
			decision.ReviewPass == input.ReviewPass {
			sameBindingIndex = index
		}
	}
	if sameBindingIndex >= 0 {
		decision := decisions[sameBindingIndex]
		isLatest := sameBindingIndex == len(decisions)-1
		haltTransition := isLatest &&
			(decision.BudgetStatus == "REMEDIATION_INTERVIEW_REQUIRED" ||
				decision.BudgetStatus == "DARK_MODE_HALTED") &&
			input.ExtensionGrant != nil
		idempotentGrantRetry := isLatest &&
			decision.BudgetStatus == "CONTINUE" &&
			decision.GrantApplied &&
			input.ExtensionGrant != nil &&
			decision.AppliedGrantID == input.ExtensionGrant.GrantID
		if !haltTransition && !idempotentGrantRetry {
			return errors.New("review receipt: immutable budget decision already exists for this subject, head, and review pass")
		}
	}
	priorDecisions := decisions
	last := priorDecisions[len(priorDecisions)-1]
	if idempotentGrantRetry := last.BudgetStatus == "CONTINUE" &&
		last.GrantApplied &&
		input.ExtensionGrant != nil &&
		last.AppliedGrantID == input.ExtensionGrant.GrantID; idempotentGrantRetry {
		matchesLast := input.PreviousReviewPass == last.ReviewPass &&
			input.PreviousFixCyclesCompleted == last.FixCyclesCompleted &&
			input.PreviousBudgetStatus == last.BudgetStatus &&
			input.ExtensionsGrantedTotal == last.ExtensionsGrantedTotal
		if !matchesLast {
			switch {
			case len(decisions) > 1:
				previous := decisions[len(decisions)-2]
				if input.PreviousReviewPass == previous.ReviewPass &&
					input.PreviousFixCyclesCompleted == previous.FixCyclesCompleted &&
					input.PreviousBudgetStatus == previous.BudgetStatus &&
					input.ExtensionsGrantedTotal == previous.ExtensionsGrantedTotal {
					priorDecisions = decisions[:len(decisions)-1]
					last = previous
				}
			case input.PreviousReviewPass == 0 &&
				input.PreviousFixCyclesCompleted == 0 &&
				input.PreviousBudgetStatus == "" &&
				input.ExtensionsGrantedTotal == 0:
				priorDecisions = nil
			}
		}
	}
	if len(priorDecisions) == 0 {
		// The durable CONTINUE decision can be the idempotent retry of a first
		// transition, whose caller-visible prior state was still empty.
		if input.PreviousReviewPass != 0 ||
			input.PreviousFixCyclesCompleted != 0 ||
			input.PreviousBudgetStatus != "" ||
			input.ExtensionsGrantedTotal != 0 {
			return errors.New("review receipt: budget transition does not match durable prior state")
		}
	} else if input.PreviousReviewPass != last.ReviewPass ||
		input.PreviousFixCyclesCompleted != last.FixCyclesCompleted ||
		input.PreviousBudgetStatus != last.BudgetStatus ||
		input.ExtensionsGrantedTotal != last.ExtensionsGrantedTotal {
		return errors.New("review receipt: budget transition does not match durable prior state")
	}
	authorizedGrantIDs := make(map[string]bool)
	for _, decision := range priorDecisions {
		if decision.GrantApplied && decision.AppliedGrantID != "" {
			authorizedGrantIDs[decision.AppliedGrantID] = true
		}
	}
	submittedGrantIDs := reviewGovStringSet(input.AppliedGrantIDs)
	if len(submittedGrantIDs) != len(input.AppliedGrantIDs) ||
		len(submittedGrantIDs) != len(authorizedGrantIDs) {
		return errors.New("review receipt: applied grant IDs do not match durable grant history")
	}
	for id := range submittedGrantIDs {
		if !authorizedGrantIDs[id] {
			return errors.New("review receipt: applied grant IDs do not match durable grant history")
		}
	}
	return nil
}

type reviewerVerdictWire struct {
	SchemaVersion      *string                   `json:"schema_version"`
	Persona            *string                   `json:"persona"`
	ReviewPass         *int                      `json:"review_pass"`
	FixCyclesCompleted *int                      `json:"fix_cycles_completed"`
	ACKHeadSHA         *string                   `json:"ack_head_sha"`
	ScopeMode          *string                   `json:"scope_mode"`
	Verdict            *string                   `json:"verdict"`
	Findings           *[]ReviewerVerdictFinding `json:"findings"`
}

// ValidateReviewerVerdict authenticates and validates caller-bound strict JSON reviewer output.
func ValidateReviewerVerdict(
	ctx context.Context,
	workspace string,
	raw []byte,
	expected ReviewerExpectation,
) ([]ReviewerVerdict, error) {
	if err := validateReviewerVerdictExpectation(expected); err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("review verdict: JSON is not valid UTF-8")
	}
	encoded := bytes.TrimSpace(raw)
	if len(encoded) == 0 {
		return nil, errors.New("review verdict: empty JSON")
	}
	if encoded[0] != '{' {
		return nil, errors.New("review verdict: caller-bound envelope is required")
	}
	var envelope ReviewerPayload
	if err := decodeReviewFixStrictJSON(encoded, &envelope); err != nil {
		return nil, fmt.Errorf("review verdict envelope: %w", err)
	}
	if strings.TrimSpace(envelope.Body) == "" {
		return nil, errors.New("review verdict: caller-bound envelope body is required")
	}
	if err := ValidateReviewerPayloadPreflight(ctx, workspace, expected, envelope); err != nil {
		return nil, fmt.Errorf("review verdict: caller-bound payload: %w", err)
	}
	return validateReviewerVerdictBody([]byte(envelope.Body), expected)
}

func validateReviewerVerdictBody(raw []byte, expected ReviewerExpectation) ([]ReviewerVerdict, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("review verdict: body is not valid UTF-8")
	}
	body := bytes.TrimSpace(raw)
	if len(body) == 0 {
		return nil, errors.New("review verdict: body is empty")
	}
	var wire []reviewerVerdictWire
	if err := decodeReviewFixStrictJSON(body, &wire); err != nil {
		return validateReviewerLeafOutput(body, expected)
	}
	if wire == nil {
		return nil, errors.New("review verdict: top-level array is required")
	}
	if len(wire) == 0 {
		return validateReviewerLeafOutput(body, expected)
	}
	verdicts := make([]ReviewerVerdict, len(wire))
	seenPersonas := make(map[string]bool, len(wire))
	for index, item := range wire {
		verdict, err := normalizeReviewerVerdict(item, expected)
		if err != nil {
			return nil, fmt.Errorf("review verdict: entry %d: %w", index, err)
		}
		personaKey := strings.ToLower(verdict.Persona)
		if seenPersonas[personaKey] {
			return nil, fmt.Errorf("review verdict: duplicate persona %q", verdict.Persona)
		}
		seenPersonas[personaKey] = true
		verdicts[index] = verdict
	}
	return verdicts, nil
}

func validateReviewerLeafOutput(body []byte, expected ReviewerExpectation) ([]ReviewerVerdict, error) {
	var leaf []reviewerLeafFindingWire
	if err := decodeReviewFixStrictJSON(body, &leaf); err != nil {
		return nil, fmt.Errorf("review verdict: %w", err)
	}
	if leaf == nil {
		return nil, errors.New("review verdict: top-level array is required")
	}
	persona := strings.TrimSpace(expected.Persona)
	reviewPass := expected.ReviewPass
	scopeMode := strings.TrimSpace(expected.ScopeMode)
	findings := make([]ReviewerVerdictFinding, 0, len(leaf))
	blocking := false
	seen := map[string]bool{}
	allowed, err := reviewGovCanonicalPathSet(expected.AllowedScopePaths)
	if err != nil {
		return nil, fmt.Errorf("review verdict: allowed scope: %w", err)
	}
	allowedSet := reviewGovStringSet(allowed)
	for index, item := range leaf {
		severity := normalizeReviewerLeafSeverity(item.Severity)
		summary := strings.TrimSpace(item.Finding)
		if summary == "" {
			summary = strings.TrimSpace(item.Issue)
		}
		if severity == "" {
			return nil, fmt.Errorf("review verdict: leaf entry %d has unsupported severity %q", index, item.Severity)
		}
		if summary == "" {
			return nil, fmt.Errorf("review verdict: leaf entry %d requires finding or issue", index)
		}
		if item.C1InScope == nil {
			return nil, fmt.Errorf("review verdict: leaf entry %d requires c1_in_scope", index)
		}
		name, ok := reviewFixCanonicalPath(item.File)
		if !ok {
			return nil, fmt.Errorf("review verdict: leaf entry %d has invalid file %q", index, item.File)
		}
		if len(allowedSet) != 0 && !allowedSet[name] {
			return nil, fmt.Errorf("review verdict: leaf entry %d file %q is outside caller-authoritative scope", index, item.File)
		}
		lineRange := strings.TrimSpace(item.LineRange)
		if lineRange == "" && item.Line > 0 {
			lineRange = strconv.Itoa(item.Line)
		}
		owned := item.OwnedPaths
		if len(owned) == 0 {
			owned = []string{name}
		}
		canonicalOwned, err := reviewFixCanonicalPaths(owned)
		if err != nil {
			return nil, fmt.Errorf("review verdict: leaf entry %d owned paths: %w", index, err)
		}
		for _, ownedPath := range canonicalOwned {
			if len(allowedSet) != 0 && !allowedSet[ownedPath] {
				return nil, fmt.Errorf("review verdict: leaf entry %d owned path %q is outside caller-authoritative scope", index, ownedPath)
			}
		}
		id := fmt.Sprintf("%s:%d", strings.ToLower(strings.ReplaceAll(persona, " ", "-")), index+1)
		if seen[id] {
			return nil, fmt.Errorf("review verdict: duplicate leaf finding id %q", id)
		}
		seen[id] = true
		findings = append(findings, ReviewerVerdictFinding{
			ID:          id,
			Severity:    severity,
			File:        name,
			LineRange:   lineRange,
			C1InScope:   item.C1InScope,
			Summary:     summary,
			Remediation: strings.TrimSpace(item.Fix),
			OwnedPaths:  canonicalOwned,
		})
		if severity == "P0" || severity == "P1" {
			blocking = true
		}
	}
	verdict := "PASS"
	if blocking {
		verdict = "FAIL"
	}
	return []ReviewerVerdict{{
		SchemaVersion:      ReviewFixDAGSchemaVersion,
		Persona:            persona,
		ReviewPass:         reviewPass,
		FixCyclesCompleted: expected.FixCyclesCompleted,
		ACKHeadSHA:         expected.CandidateHeadOrTreeOID,
		ScopeMode:          scopeMode,
		Verdict:            verdict,
		Findings:           findings,
	}}, nil
}

func normalizeReviewerLeafSeverity(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "P0", "CRITICAL":
		return "P0"
	case "P1", "MAJOR":
		return "P1"
	case "P2", "MINOR":
		return "P2"
	case "P3":
		return "P3"
	default:
		return ""
	}
}

func validateReviewerVerdictExpectation(expected ReviewerExpectation) error {
	if strings.TrimSpace(expected.Persona) == "" {
		return errors.New("review verdict: caller-authoritative persona is required")
	}
	if expected.ReviewPass < 1 {
		return errors.New("review verdict: caller-authoritative review_pass must be 1-based")
	}
	if expected.FixCyclesCompleted < 0 {
		return errors.New("review verdict: caller-authoritative fix_cycles_completed must be zero or greater")
	}
	switch strings.TrimSpace(expected.ScopeMode) {
	case "full_branch", "delta":
	default:
		return fmt.Errorf("review verdict: caller-authoritative scope_mode %q is unsupported", expected.ScopeMode)
	}
	return nil
}

func normalizeReviewerVerdict(item reviewerVerdictWire, expected ReviewerExpectation) (ReviewerVerdict, error) {
	if item.SchemaVersion == nil || item.Persona == nil || item.ReviewPass == nil ||
		item.FixCyclesCompleted == nil || item.ACKHeadSHA == nil || item.ScopeMode == nil ||
		item.Verdict == nil || item.Findings == nil {
		return ReviewerVerdict{}, errors.New("all schema, pass, cycle, acknowledgement, scope, verdict, and findings fields are required")
	}
	if *item.SchemaVersion != ReviewFixDAGSchemaVersion {
		return ReviewerVerdict{}, fmt.Errorf("schema_version %q is unsupported", *item.SchemaVersion)
	}
	persona := strings.TrimSpace(*item.Persona)
	if persona == "" {
		return ReviewerVerdict{}, errors.New("persona is required")
	}
	expectedPersona := strings.TrimSpace(expected.Persona)
	if persona != expectedPersona {
		return ReviewerVerdict{}, fmt.Errorf("persona %q does not match caller-authoritative persona %q", persona, expectedPersona)
	}
	if *item.ReviewPass < 1 {
		return ReviewerVerdict{}, fmt.Errorf("review_pass %d must be 1-based", *item.ReviewPass)
	}
	if *item.ReviewPass != expected.ReviewPass {
		return ReviewerVerdict{}, fmt.Errorf("review_pass %d does not match caller-authoritative review_pass %d", *item.ReviewPass, expected.ReviewPass)
	}
	if *item.FixCyclesCompleted < 0 {
		return ReviewerVerdict{}, fmt.Errorf("fix_cycles_completed %d must be zero or greater", *item.FixCyclesCompleted)
	}
	if *item.FixCyclesCompleted != expected.FixCyclesCompleted {
		return ReviewerVerdict{}, fmt.Errorf("fix_cycles_completed %d does not match caller-authoritative fix_cycles_completed %d", *item.FixCyclesCompleted, expected.FixCyclesCompleted)
	}
	if len(*item.ACKHeadSHA) != 40 || !reviewGovValidFullOID(*item.ACKHeadSHA) {
		return ReviewerVerdict{}, fmt.Errorf("ack_head_sha %q is not a full 40-character OID", *item.ACKHeadSHA)
	}
	if *item.ACKHeadSHA != expected.CandidateHeadOrTreeOID {
		return ReviewerVerdict{}, errors.New("ack_head_sha does not match caller-authoritative candidate")
	}
	switch *item.ScopeMode {
	case "full_branch", "delta":
	default:
		return ReviewerVerdict{}, fmt.Errorf("scope_mode %q is unsupported", *item.ScopeMode)
	}
	expectedScopeMode := strings.TrimSpace(expected.ScopeMode)
	if *item.ScopeMode != expectedScopeMode {
		return ReviewerVerdict{}, fmt.Errorf("scope_mode %q does not match caller-authoritative scope_mode %q", *item.ScopeMode, expectedScopeMode)
	}
	switch *item.Verdict {
	case "PASS", "FAIL":
	default:
		return ReviewerVerdict{}, fmt.Errorf("verdict %q is unsupported", *item.Verdict)
	}

	allowed, err := reviewGovCanonicalPathSet(expected.AllowedScopePaths)
	if err != nil {
		return ReviewerVerdict{}, fmt.Errorf("allowed scope: %w", err)
	}
	allowedSet := reviewGovStringSet(allowed)
	findings := append([]ReviewerVerdictFinding(nil), (*item.Findings)...)
	blockers := 0
	seenIDs := map[string]bool{}
	for index := range findings {
		finding := &findings[index]
		if finding.ID == "" || finding.Summary == "" {
			return ReviewerVerdict{}, fmt.Errorf("finding %d requires id and summary", index)
		}
		if seenIDs[finding.ID] {
			return ReviewerVerdict{}, fmt.Errorf("finding %q is duplicated", finding.ID)
		}
		seenIDs[finding.ID] = true
		switch finding.Severity {
		case "P0", "P1":
			blockers++
		case "P2", "P3":
		default:
			return ReviewerVerdict{}, fmt.Errorf("finding %q severity %q is unsupported", finding.ID, finding.Severity)
		}
		if finding.C1InScope == nil {
			return ReviewerVerdict{}, fmt.Errorf("finding %q requires c1_in_scope", finding.ID)
		}
		if finding.File != "" {
			name, ok := reviewFixCanonicalPath(finding.File)
			if !ok || !allowedSet[name] {
				return ReviewerVerdict{}, fmt.Errorf("finding %q file %q is outside caller-authoritative scope", finding.ID, finding.File)
			}
			finding.File = name
		}
		if finding.OwnedPaths != nil {
			owned, err := reviewFixCanonicalPaths(finding.OwnedPaths)
			if err != nil {
				return ReviewerVerdict{}, fmt.Errorf("finding %q owned paths: %w", finding.ID, err)
			}
			for _, name := range owned {
				if !allowedSet[name] {
					return ReviewerVerdict{}, fmt.Errorf("finding %q owned path %q is outside caller-authoritative scope", finding.ID, name)
				}
			}
			finding.OwnedPaths = owned
		}
	}
	if *item.Verdict == "PASS" && blockers != 0 {
		return ReviewerVerdict{}, errors.New("PASS verdict contains P0/P1 findings")
	}

	return ReviewerVerdict{
		SchemaVersion:      *item.SchemaVersion,
		Persona:            persona,
		ReviewPass:         *item.ReviewPass,
		FixCyclesCompleted: *item.FixCyclesCompleted,
		ACKHeadSHA:         *item.ACKHeadSHA,
		ScopeMode:          *item.ScopeMode,
		Verdict:            *item.Verdict,
		Findings:           findings,
	}, nil
}

// PlanReviewFixes deterministically groups blocking findings into disjoint,
// dependency-ordered remediation waves.
func PlanReviewFixes(
	findings []ReviewFixFinding,
	impactEdges []ImpactEdge,
	maxWorkers int,
	workspaceRoots ...string,
) (ReviewFixDAG, error) {
	return planReviewFixes(
		findings,
		impactEdges,
		maxWorkers,
		ReviewFixPlanBinding{},
		workspaceRoots...,
	)
}

// PlanReviewFixesWithBinding validates a remediation plan even when it contains
// no blocking findings, using caller-authoritative receipt identity.
func PlanReviewFixesWithBinding(
	findings []ReviewFixFinding,
	impactEdges []ImpactEdge,
	maxWorkers int,
	binding ReviewFixPlanBinding,
	workspaceRoots ...string,
) (ReviewFixDAG, error) {
	return planReviewFixes(findings, impactEdges, maxWorkers, binding, workspaceRoots...)
}

func planReviewFixes(
	findings []ReviewFixFinding,
	impactEdges []ImpactEdge,
	maxWorkers int,
	binding ReviewFixPlanBinding,
	workspaceRoots ...string,
) (ReviewFixDAG, error) {
	if maxWorkers == 0 {
		maxWorkers = 3
	}
	if maxWorkers < 1 || maxWorkers > 3 {
		return ReviewFixDAG{}, fmt.Errorf("review fix DAG: max_workers must be between 1 and 3, got %d", maxWorkers)
	}
	nodes := make(map[string]ReviewFixNode, len(findings))
	order := make([]string, 0, len(findings))
	pathOwners := map[string][]string{}
	severityOrder := map[string]int{"P0": 0, "P1": 1, "P2": 2, "P3": 3}
	allIDs := map[string]bool{}
	workspaceRoot := "."
	if len(workspaceRoots) > 0 && strings.TrimSpace(workspaceRoots[0]) != "" {
		workspaceRoot = workspaceRoots[0]
	}
	for index := range findings {
		finding := findings[index]
		if finding.ID == "" {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: finding %d has no id", index)
		}
		if allIDs[finding.ID] {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: duplicate finding id %q", finding.ID)
		}
		allIDs[finding.ID] = true
		if _, ok := severityOrder[finding.Severity]; !ok {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: finding %q has unsupported severity %q", finding.ID, finding.Severity)
		}
		if finding.C1InScope == nil {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: finding %q is missing c1_in_scope", finding.ID)
		}
		paths, err := reviewFixCanonicalPaths(finding.OwnedPaths)
		if err != nil {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: finding %q owned paths: %w", finding.ID, err)
		}
		finding.OwnedPaths = paths
		for _, ownedPath := range paths {
			if !reviewFixPhysicalPathContained(workspaceRoot, ownedPath) {
				return ReviewFixDAG{}, fmt.Errorf(
					"review fix DAG: finding %q owned path %q resolves outside the workspace root",
					finding.ID,
					ownedPath,
				)
			}
		}
		if !*finding.C1InScope || (finding.Severity != "P0" && finding.Severity != "P1") {
			continue
		}
		if len(paths) == 0 {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: blocking finding %q has no owned_paths", finding.ID)
		}
		dependencies := reviewGovUniqueSorted(finding.DependsOn)
		node := ReviewFixNode{
			ID:         finding.ID,
			OwnedPaths: paths,
			FindingIDs: []string{finding.ID},
			DependsOn:  dependencies,
		}
		nodes[finding.ID] = node
		order = append(order, finding.ID)
		for _, name := range paths {
			pathOwners[name] = append(pathOwners[name], finding.ID)
		}
	}
	if err := enforceReviewFixBudgetGate(context.Background(), workspaceRoot, binding, findings); err != nil {
		return ReviewFixDAG{}, err
	}
	for id := range nodes {
		for _, dependency := range nodes[id].DependsOn {
			if _, ok := nodes[dependency]; !ok {
				return ReviewFixDAG{}, fmt.Errorf("review fix DAG: finding %q depends on unknown blocking finding %q", id, dependency)
			}
		}
	}
	nodeIDs := append([]string(nil), order...)
	for index, leftID := range nodeIDs {
		for _, rightID := range nodeIDs[index+1:] {
			if reviewFixOwnedPathsOverlap(workspaceRoot, nodes[leftID].OwnedPaths, nodes[rightID].OwnedPaths) {
				return ReviewFixDAG{}, fmt.Errorf(
					"review fix DAG: findings %q and %q have overlapping or aliased owned paths",
					leftID,
					rightID,
				)
			}
		}
	}
	for _, edge := range impactEdges {
		from, ok := reviewFixCanonicalPath(edge.From)
		if !ok {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: invalid impact edge source %q", edge.From)
		}
		to, ok := reviewFixCanonicalPath(edge.To)
		if !ok {
			return ReviewFixDAG{}, fmt.Errorf("review fix DAG: invalid impact edge target %q", edge.To)
		}
		for _, importer := range pathOwners[from] {
			for _, dependency := range pathOwners[to] {
				if importer != dependency {
					addReviewFixDependency(nodes, dependency, importer)
				}
			}
		}
	}

	sort.Slice(order, func(i, j int) bool {
		left := findings[reviewFixFindingIndex(findings, order[i])]
		right := findings[reviewFixFindingIndex(findings, order[j])]
		if left.Severity != right.Severity {
			return severityOrder[left.Severity] < severityOrder[right.Severity]
		}
		return left.ID < right.ID
	})
	remainingDependencies := make(map[string]map[string]bool, len(nodes))
	for id, node := range nodes {
		remainingDependencies[id] = reviewGovStringSet(node.DependsOn)
	}
	plan := ReviewFixDAG{
		SchemaVersion: ReviewFixDAGSchemaVersion,
		MaxWorkers:    maxWorkers,
	}
	completed := map[string]bool{}
	for len(completed) < len(nodes) {
		ready := make([]string, 0)
		for _, id := range order {
			if completed[id] {
				continue
			}
			blocked := false
			for dependency := range remainingDependencies[id] {
				if !completed[dependency] {
					blocked = true
					break
				}
			}
			if !blocked {
				ready = append(ready, id)
			}
		}
		if len(ready) == 0 {
			return ReviewFixDAG{}, errors.New("review fix DAG: dependency cycle detected")
		}
		selected := make([]string, 0, min(maxWorkers, len(ready)))
		selectedPaths := map[string]bool{}
		for _, id := range ready {
			node := nodes[id]
			overlap := false
			for _, name := range node.OwnedPaths {
				if selectedPaths[name] {
					overlap = true
					break
				}
			}
			if overlap {
				continue
			}
			selected = append(selected, id)
			for _, name := range node.OwnedPaths {
				selectedPaths[name] = true
			}
			if len(selected) == maxWorkers {
				break
			}
		}
		wave := ReviewFixWave{Index: len(plan.Waves)}
		for _, id := range selected {
			node := nodes[id]
			node.DependsOn = reviewGovUniqueSorted(node.DependsOn)
			wave.Nodes = append(wave.Nodes, node)
		}
		if len(wave.Nodes) == 0 {
			return ReviewFixDAG{}, errors.New("review fix DAG: no disjoint ready node can be scheduled")
		}
		plan.Waves = append(plan.Waves, wave)
		for _, id := range selected {
			completed[id] = true
		}
	}
	return plan, nil
}

func enforceReviewFixBudgetGate(
	ctx context.Context,
	workspaceRoot string,
	binding ReviewFixPlanBinding,
	findings []ReviewFixFinding,
) error {
	needsBudgetBinding := binding.ShipmentID != "" || binding.SubjectID != "" ||
		binding.HeadOID != "" || binding.ReviewPass != 0
	if !needsBudgetBinding {
		for _, finding := range findings {
			severity := strings.ToUpper(strings.TrimSpace(finding.Severity))
			if finding.C1InScope != nil && *finding.C1InScope &&
				(severity == "P0" || severity == "P1") {
				needsBudgetBinding = true
				break
			}
		}
	}
	if !needsBudgetBinding {
		return nil
	}

	var (
		shipmentID string
		subjectID  string
		headOID    string
		reviewPass int
		hasAny     bool
		missingAny bool
	)
	binding.ShipmentID = strings.TrimSpace(binding.ShipmentID)
	binding.SubjectID = strings.TrimSpace(binding.SubjectID)
	binding.HeadOID = strings.TrimSpace(binding.HeadOID)
	bindingAny := binding.ShipmentID != "" || binding.SubjectID != "" ||
		binding.HeadOID != "" || binding.ReviewPass != 0
	bindingComplete := binding.ShipmentID != "" && binding.SubjectID != "" &&
		binding.HeadOID != "" && binding.ReviewPass > 0
	if bindingAny && !bindingComplete {
		return errors.New("review fix DAG: complete caller budget identity is required")
	}
	if bindingComplete {
		shipmentID = binding.ShipmentID
		subjectID = binding.SubjectID
		headOID = binding.HeadOID
		reviewPass = binding.ReviewPass
		hasAny = true
	}
	for _, finding := range findings {
		severity := strings.ToUpper(strings.TrimSpace(finding.Severity))
		if finding.C1InScope == nil || !*finding.C1InScope ||
			(severity != "P0" && severity != "P1") {
			continue
		}
		identityAny := strings.TrimSpace(finding.ShipmentID) != "" ||
			strings.TrimSpace(finding.SubjectID) != "" ||
			strings.TrimSpace(finding.HeadOID) != "" ||
			finding.ReviewPass != 0
		identityComplete := strings.TrimSpace(finding.ShipmentID) != "" &&
			strings.TrimSpace(finding.SubjectID) != "" &&
			strings.TrimSpace(finding.HeadOID) != "" &&
			finding.ReviewPass > 0
		if !identityAny {
			if !bindingComplete {
				missingAny = true
			}
			continue
		}
		hasAny = hasAny || identityComplete
		if !identityComplete {
			missingAny = true
			continue
		}
		if shipmentID == "" {
			shipmentID = strings.TrimSpace(finding.ShipmentID)
			subjectID = strings.TrimSpace(finding.SubjectID)
			headOID = strings.TrimSpace(finding.HeadOID)
			reviewPass = finding.ReviewPass
			continue
		}
		if shipmentID != strings.TrimSpace(finding.ShipmentID) ||
			subjectID != strings.TrimSpace(finding.SubjectID) ||
			headOID != strings.TrimSpace(finding.HeadOID) ||
			reviewPass != finding.ReviewPass {
			return errors.New("review fix DAG: budget identity is inconsistent across blocking findings")
		}
	}
	if !hasAny {
		return errors.New("review fix DAG: CONTINUE budget identity is required for blocking findings")
	}
	if missingAny {
		return errors.New("review fix DAG: budget identity is missing from one or more blocking findings")
	}
	if shipmentID == "" || subjectID == "" || !reviewGovValidFullOID(headOID) || reviewPass < 1 {
		return errors.New("review fix DAG: complete budget identity is required for blocking findings")
	}
	receipt, err := ReadReviewCycleReceipt(ctx, workspaceRoot, shipmentID)
	if err != nil {
		return fmt.Errorf("review fix DAG: load budget decision: %w", err)
	}
	var latest *ReviewCycleBudgetDecision
	for index := range receipt.BudgetDecisions {
		decision := &receipt.BudgetDecisions[index]
		if decision.SubjectID == subjectID {
			latest = decision
		}
	}
	if latest == nil {
		return errors.New("review fix DAG: missing CONTINUE review budget decision")
	}
	if latest.ShipmentID != shipmentID || latest.HeadOID != headOID ||
		latest.ReviewPass != reviewPass {
		return errors.New("review fix DAG: stale review budget decision")
	}
	if latest.BudgetStatus != "CONTINUE" {
		return fmt.Errorf("review fix DAG: review budget status %s blocks remediation planning", latest.BudgetStatus)
	}
	if latest.GrantApplied {
		ok, err := reviewExtensionAuditContains(workspaceRoot, *latest)
		if err != nil {
			return err
		}
		if !ok {
			return errors.New("review fix DAG: grant-backed CONTINUE lacks durable extension audit")
		}
	}
	return reviewFixBudgetFindingsMatch(*latest, findings)
}

func reviewFixBudgetFindingsMatch(
	decision ReviewCycleBudgetDecision,
	findings []ReviewFixFinding,
) error {
	planned := make(map[string][]string)
	for _, finding := range findings {
		severity := strings.ToUpper(strings.TrimSpace(finding.Severity))
		if finding.C1InScope == nil || !*finding.C1InScope || (severity != "P0" && severity != "P1") {
			continue
		}
		paths, err := reviewFixCanonicalPathsWithoutEmpty(finding.OwnedPaths)
		if err != nil {
			return fmt.Errorf("review fix DAG: finding %q owned paths: %w", finding.ID, err)
		}
		planned[finding.ID] = paths
	}

	authorized := make(map[string][]string)
	for findingID, disposition := range decision.FindingDispositions {
		paths, ok := decision.FindingOwnedPaths[findingID]
		if !ok {
			continue
		}
		switch disposition {
		case "FIX_IN_SCOPE", "GRANT_EXTENSION":
			authorized[findingID] = paths
		}
	}
	if len(planned) != len(authorized) {
		return errors.New("review fix DAG: planner findings do not exactly match CONTINUE finding IDs")
	}
	for findingID, plannedPaths := range planned {
		authorizedPaths, ok := authorized[findingID]
		if !ok {
			return fmt.Errorf("review fix DAG: planner finding %q is not authorized by CONTINUE", findingID)
		}
		authorizedPaths, err := reviewFixCanonicalPathsWithoutEmpty(authorizedPaths)
		if err != nil {
			return fmt.Errorf("review fix DAG: CONTINUE finding %q owned paths: %w", findingID, err)
		}
		if !slices.Equal(plannedPaths, authorizedPaths) {
			return fmt.Errorf(
				"review fix DAG: planner finding %q owned paths do not match CONTINUE",
				findingID,
			)
		}
	}
	return nil
}

func reviewExtensionAuditContains(
	workspaceRoot string,
	decision ReviewCycleBudgetDecision,
) (bool, error) {
	root, err := safefs.ResolveContainedPath(workspaceRoot, ".")
	if err != nil {
		return false, fmt.Errorf("review fix DAG: resolve audit workspace: %w", err)
	}
	auditPath, err := safefs.ResolveContainedPath(
		root,
		filepath.Join(".gsd", "gates", "remediation-extension-audit.jsonl"),
	)
	if err != nil {
		return false, fmt.Errorf("review fix DAG: resolve extension audit: %w", err)
	}
	info, err := os.Lstat(auditPath)
	if err != nil {
		return false, fmt.Errorf("review fix DAG: stat extension audit: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, errors.New("review fix DAG: extension audit is not a regular file")
	}
	raw, err := os.ReadFile(auditPath)
	if err != nil {
		return false, fmt.Errorf("review fix DAG: read extension audit: %w", err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var item struct {
			Decision ReviewCycleBudgetDecision `json:"decision"`
		}
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return false, fmt.Errorf("review fix DAG: decode extension audit: %w", err)
		}
		if reflect.DeepEqual(item.Decision, decision) {
			return true, nil
		}
	}
	return false, nil
}

func addReviewFixDependency(nodes map[string]ReviewFixNode, predecessor, successor string) {
	node, ok := nodes[successor]
	if !ok || predecessor == successor {
		return
	}
	node.DependsOn = append(node.DependsOn, predecessor)
	nodes[successor] = node
}

func reviewFixFindingIndex(findings []ReviewFixFinding, id string) int {
	for index := range findings {
		if findings[index].ID == id {
			return index
		}
	}
	return 0
}

func reviewFixCanonicalPaths(values []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		name, ok := reviewFixCanonicalPath(value)
		if !ok {
			return nil, fmt.Errorf("invalid workspace-relative path %q", value)
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate or aliased workspace-relative path %q", value)
		}
		seen[name] = true
	}
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out, nil
}

func reviewFixCanonicalPath(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.Contains(value, `\`) || path.IsAbs(value) || filepath.IsAbs(value) || reviewGovHasDrivePrefix(value) {
		return "", false
	}
	clean := path.Clean(value)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", false
	}
	return clean, true
}

func reviewFixOwnedPathsOverlap(workspaceRoot string, left, right []string) bool {
	for _, leftPath := range left {
		for _, rightPath := range right {
			leftFold := strings.ToLower(leftPath)
			rightFold := strings.ToLower(rightPath)
			if leftFold == rightFold ||
				strings.HasPrefix(leftFold, rightFold+"/") ||
				strings.HasPrefix(rightFold, leftFold+"/") {
				return true
			}
			leftPhysical := reviewFixPhysicalPath(workspaceRoot, leftPath)
			rightPhysical := reviewFixPhysicalPath(workspaceRoot, rightPath)
			if leftPhysical == "" || rightPhysical == "" {
				continue
			}
			if strings.EqualFold(leftPhysical, rightPhysical) ||
				strings.HasPrefix(strings.ToLower(leftPhysical), strings.ToLower(rightPhysical)+string(filepath.Separator)) ||
				strings.HasPrefix(strings.ToLower(rightPhysical), strings.ToLower(leftPhysical)+string(filepath.Separator)) {
				return true
			}
		}
	}
	return false
}

func reviewFixPhysicalPath(workspaceRoot, relative string) string {
	name := filepath.Join(workspaceRoot, filepath.FromSlash(relative))
	absolute, err := filepath.Abs(name)
	if err != nil {
		return ""
	}
	absolute = filepath.Clean(absolute)
	existing := absolute
	suffix := []string{}
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		} else if !errors.Is(err, os.ErrNotExist) {
			return ""
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return ""
		}
		suffix = append([]string{filepath.Base(existing)}, suffix...)
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return ""
	}
	parts := append([]string{resolved}, suffix...)
	return filepath.Clean(filepath.Join(parts...))
}

func reviewFixPhysicalPathContained(workspaceRoot, relative string) bool {
	rootAbs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return false
	}
	rootPhysical, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return false
	}
	ownedPhysical := reviewFixPhysicalPath(workspaceRoot, relative)
	if ownedPhysical == "" {
		return false
	}
	ambiguousLinks, err := reviewFixRegularFileHasAmbiguousLinks(ownedPhysical)
	if err != nil || ambiguousLinks {
		return false
	}
	relativeToRoot, err := filepath.Rel(rootPhysical, ownedPhysical)
	if err != nil {
		return false
	}
	return relativeToRoot == "." ||
		(relativeToRoot != ".." &&
			!strings.HasPrefix(relativeToRoot, ".."+string(filepath.Separator)) &&
			!filepath.IsAbs(relativeToRoot))
}

// WriteReviewCycleReceipt durably records shipment review-cycle continuity.
func WriteReviewCycleReceipt(
	ctx context.Context,
	workspaceRoot, shipmentID string,
	receipt ReviewCycleReceipt,
) (string, error) {
	if ctx == nil {
		return "", errors.New("review receipt: context is required")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	root, receiptDir, receiptPath, relPath, err := reviewReceiptPaths(workspaceRoot, shipmentID)
	if err != nil {
		return "", err
	}
	if err := validateReviewCycleReceipt(shipmentID, receipt); err != nil {
		return "", err
	}
	if err := ensureReviewReceiptDir(root, receiptDir); err != nil {
		return "", err
	}
	lockRoot, err := os.OpenRoot(receiptDir)
	if err != nil {
		return "", fmt.Errorf("review receipt: open lock root: %w", err)
	}
	defer func() {
		_ = lockRoot.Close()
	}()
	lockLeaf := reviewReceiptLockLeaf(root, relPath)
	release, err := safefs.AcquireRootedFileLock(lockRoot, lockLeaf)
	if err != nil {
		return "", fmt.Errorf("review receipt: acquire lock: %w", err)
	}
	defer release()

	previous, readErr := readReviewCycleReceiptLocked(ctx, receiptPath, shipmentID)
	switch {
	case readErr == nil:
		if len(receipt.BudgetDecisions) > 0 && !receipt.budgetAuthority &&
			!reflect.DeepEqual(receipt.BudgetDecisions, previous.BudgetDecisions) {
			return "", errors.New("review receipt: caller supplied a new unauthenticated budget decision")
		}
		if err := validateReviewCycleReceiptContinuity(previous, receipt); err != nil {
			return "", err
		}
	case !errors.Is(readErr, os.ErrNotExist):
		return "", fmt.Errorf("review receipt: read existing receipt: %w", readErr)
	case len(receipt.BudgetDecisions) > 0 && !receipt.budgetAuthority:
		return "", errors.New("review receipt: initial budget decisions must be produced by the evaluator")
	}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return "", fmt.Errorf("review receipt: marshal: %w", err)
	}
	raw = append(raw, '\n')
	if err := safefs.AtomicWriteManagedTextForRelPath(receiptPath, filepath.ToSlash(relPath), raw, 0o644); err != nil {
		return "", fmt.Errorf("review receipt: write: %w", err)
	}
	return receiptPath, nil
}

// RecordReviewCycleBudgetTransition evaluates one budget input against durable
// history and publishes any required audit evidence before exposing the new
// receipt decision.
func RecordReviewCycleBudgetTransition(
	ctx context.Context,
	workspaceRoot, shipmentID string,
	receipt ReviewCycleReceipt,
	input ReviewFixCycleInput,
) (string, ReviewCycleBudgetDecision, error) {
	if ctx == nil {
		return "", ReviewCycleBudgetDecision{}, errors.New("review receipt: context is required")
	}
	if err := ctx.Err(); err != nil {
		return "", ReviewCycleBudgetDecision{}, err
	}
	root, receiptDir, receiptPath, relPath, err := reviewReceiptPaths(workspaceRoot, shipmentID)
	if err != nil {
		return "", ReviewCycleBudgetDecision{}, err
	}
	if err := ensureReviewReceiptDir(root, receiptDir); err != nil {
		return "", ReviewCycleBudgetDecision{}, err
	}
	lockRoot, err := os.OpenRoot(receiptDir)
	if err != nil {
		return "", ReviewCycleBudgetDecision{}, fmt.Errorf("review receipt: open lock root: %w", err)
	}
	defer func() { _ = lockRoot.Close() }()
	lockLeaf := reviewReceiptLockLeaf(root, relPath)
	release, err := safefs.AcquireRootedFileLock(lockRoot, lockLeaf)
	if err != nil {
		return "", ReviewCycleBudgetDecision{}, fmt.Errorf("review receipt: acquire lock: %w", err)
	}
	defer release()

	previous, readErr := readReviewCycleReceiptLocked(ctx, receiptPath, shipmentID)
	switch {
	case readErr == nil:
		if !reflect.DeepEqual(receipt.BudgetDecisions, previous.BudgetDecisions) {
			decision, retry, retryErr := replayReviewCycleBudgetTransitionRetry(receipt, previous, input)
			if retryErr != nil {
				return "", ReviewCycleBudgetDecision{}, retryErr
			}
			if retry {
				if decision.GrantApplied {
					if err := writeReviewExtensionAudit(root, decision); err != nil {
						return "", ReviewCycleBudgetDecision{}, err
					}
				}
				return receiptPath, decision, nil
			}
			return "", ReviewCycleBudgetDecision{}, errors.New("review receipt: submitted budget history does not match durable state")
		}
		receipt.budgetAuthority = len(previous.BudgetDecisions) > 0
	case errors.Is(readErr, os.ErrNotExist):
		if len(receipt.BudgetDecisions) != 0 {
			return "", ReviewCycleBudgetDecision{}, errors.New("review receipt: initial budget decisions must be produced by the evaluator")
		}
	default:
		return "", ReviewCycleBudgetDecision{}, fmt.Errorf("review receipt: read existing receipt: %w", readErr)
	}
	decision, err := AppendReviewCycleBudgetDecision(&receipt, input)
	if err != nil {
		return "", ReviewCycleBudgetDecision{}, err
	}
	if err := validateReviewCycleReceipt(shipmentID, receipt); err != nil {
		return "", ReviewCycleBudgetDecision{}, err
	}
	if readErr == nil {
		if err := validateReviewCycleReceiptContinuity(previous, receipt); err != nil {
			return "", ReviewCycleBudgetDecision{}, err
		}
	}
	if decision.GrantApplied {
		if err := writeReviewExtensionAudit(root, decision); err != nil {
			return "", ReviewCycleBudgetDecision{}, err
		}
	}
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return "", ReviewCycleBudgetDecision{}, fmt.Errorf("review receipt: marshal: %w", err)
	}
	raw = append(raw, '\n')
	if err := safefs.AtomicWriteManagedTextForRelPath(receiptPath, filepath.ToSlash(relPath), raw, 0o644); err != nil {
		return "", ReviewCycleBudgetDecision{}, fmt.Errorf("review receipt: write: %w", err)
	}
	return receiptPath, decision, nil
}

func replayReviewCycleBudgetTransitionRetry(
	submitted, durable ReviewCycleReceipt,
	input ReviewFixCycleInput,
) (ReviewCycleBudgetDecision, bool, error) {
	if len(durable.BudgetDecisions) != len(submitted.BudgetDecisions)+1 ||
		!reflect.DeepEqual(
			submitted.BudgetDecisions,
			durable.BudgetDecisions[:len(submitted.BudgetDecisions)],
		) {
		return ReviewCycleBudgetDecision{}, false, nil
	}
	persisted := durable.BudgetDecisions[len(durable.BudgetDecisions)-1]
	if persisted.BudgetStatus != "CONTINUE" ||
		!persisted.GrantApplied ||
		input.ExtensionGrant == nil ||
		persisted.AppliedGrantID != input.ExtensionGrant.GrantID {
		return ReviewCycleBudgetDecision{}, false, nil
	}
	candidate := submitted
	candidate.budgetAuthority = len(candidate.BudgetDecisions) > 0
	decision, err := AppendReviewCycleBudgetDecision(&candidate, input)
	if err != nil {
		return ReviewCycleBudgetDecision{}, false, err
	}
	candidate.budgetAuthority = false
	if !reflect.DeepEqual(candidate, durable) || !reflect.DeepEqual(decision, persisted) {
		return ReviewCycleBudgetDecision{}, false, errors.New("review receipt: submitted budget retry does not match durable state")
	}
	return persisted, true, nil
}

type reviewExtensionAuditRecord struct {
	RecordedAtUTC string                    `json:"recorded_at_utc"`
	Decision      ReviewCycleBudgetDecision `json:"decision"`
}

func writeReviewExtensionAudit(root string, decision ReviewCycleBudgetDecision) error {
	relDir := filepath.Join(".gsd", "gates")
	auditDir, err := safefs.ResolveContainedPath(root, relDir)
	if err != nil {
		return fmt.Errorf("review receipt: resolve audit directory: %w", err)
	}
	if err := ensureReviewReceiptDir(root, auditDir); err != nil {
		return fmt.Errorf("review receipt: create audit directory: %w", err)
	}
	lockRelDir := filepath.Join(".gsd", "runtime", "locks")
	lockDir, err := safefs.ResolveContainedPath(root, lockRelDir)
	if err != nil {
		return fmt.Errorf("review receipt: resolve extension audit lock directory: %w", err)
	}
	if err := ensureReviewReceiptDir(root, lockDir); err != nil {
		return fmt.Errorf("review receipt: create extension audit lock directory: %w", err)
	}
	auditRoot, err := os.OpenRoot(lockDir)
	if err != nil {
		return fmt.Errorf("review receipt: open extension audit lock root: %w", err)
	}
	defer func() { _ = auditRoot.Close() }()
	var release func()
	for attempt := 0; attempt < 500; attempt++ {
		release, err = safefs.AcquirePersistentRootedFileLock(
			auditRoot,
			"remediation-extension-audit.lock",
		)
		if err == nil {
			break
		}
		if !errors.Is(err, safefs.ErrRecordingActive) {
			return fmt.Errorf("review receipt: acquire extension audit lock: %w", err)
		}
		time.Sleep(2 * time.Millisecond)
	}
	if release == nil {
		return fmt.Errorf("review receipt: acquire extension audit lock: %w", safefs.ErrRecordingActive)
	}
	defer release()
	relPath := filepath.Join(relDir, "remediation-extension-audit.jsonl")
	auditPath, err := safefs.ResolveContainedPath(root, relPath)
	if err != nil {
		return fmt.Errorf("review receipt: resolve extension audit: %w", err)
	}
	existing := []byte{}
	if info, statErr := os.Lstat(auditPath); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return errors.New("review receipt: extension audit is not a regular file")
		}
		existing, err = os.ReadFile(auditPath)
		if err != nil {
			return fmt.Errorf("review receipt: read extension audit: %w", err)
		}
		for _, line := range strings.Split(string(existing), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			var record reviewExtensionAuditRecord
			if err := json.Unmarshal([]byte(line), &record); err != nil {
				return fmt.Errorf("review receipt: decode extension audit: %w", err)
			}
			if reflect.DeepEqual(record.Decision, decision) {
				return nil
			}
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("review receipt: stat extension audit: %w", statErr)
	}
	recordRaw, err := json.Marshal(reviewExtensionAuditRecord{
		RecordedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
		Decision:      decision,
	})
	if err != nil {
		return fmt.Errorf("review receipt: marshal extension audit: %w", err)
	}
	updated := append([]byte(nil), existing...)
	if len(updated) > 0 && updated[len(updated)-1] != '\n' {
		updated = append(updated, '\n')
	}
	updated = append(updated, recordRaw...)
	updated = append(updated, '\n')
	if err := safefs.AtomicWriteManagedTextForRelPath(auditPath, filepath.ToSlash(relPath), updated, 0o644); err != nil {
		return fmt.Errorf("review receipt: write extension audit: %w", err)
	}
	return nil
}

// ReadReviewCycleReceipt reloads the shipment's durable review-cycle record.
func ReadReviewCycleReceipt(
	ctx context.Context,
	workspaceRoot, shipmentID string,
) (ReviewCycleReceipt, error) {
	if ctx == nil {
		return ReviewCycleReceipt{}, errors.New("review receipt: context is required")
	}
	if err := ctx.Err(); err != nil {
		return ReviewCycleReceipt{}, err
	}
	root, receiptDir, receiptPath, relPath, err := reviewReceiptPaths(workspaceRoot, shipmentID)
	if err != nil {
		return ReviewCycleReceipt{}, err
	}
	lockRoot, err := os.OpenRoot(receiptDir)
	if err != nil {
		return ReviewCycleReceipt{}, fmt.Errorf("review receipt: open lock root: %w", err)
	}
	defer func() {
		_ = lockRoot.Close()
	}()
	lockLeaf := reviewReceiptLockLeaf(root, relPath)
	release, err := safefs.AcquireRootedFileLock(lockRoot, lockLeaf)
	if err != nil {
		return ReviewCycleReceipt{}, fmt.Errorf("review receipt: acquire lock: %w", err)
	}
	defer release()
	return readReviewCycleReceiptLocked(ctx, receiptPath, shipmentID)
}

func readReviewCycleReceiptLocked(ctx context.Context, receiptPath, shipmentID string) (ReviewCycleReceipt, error) {
	if err := ctx.Err(); err != nil {
		return ReviewCycleReceipt{}, err
	}
	raw, err := os.ReadFile(receiptPath)
	if err != nil {
		return ReviewCycleReceipt{}, err
	}
	if !utf8.Valid(raw) {
		return ReviewCycleReceipt{}, errors.New("review receipt: JSON is not valid UTF-8")
	}
	var receipt ReviewCycleReceipt
	if err := decodeReviewFixStrictJSON(raw, &receipt); err != nil {
		return ReviewCycleReceipt{}, fmt.Errorf("review receipt: decode: %w", err)
	}
	if err := validateReviewCycleReceipt(shipmentID, receipt); err != nil {
		return ReviewCycleReceipt{}, err
	}
	return receipt, nil
}

func validateReviewCycleReceipt(shipmentID string, receipt ReviewCycleReceipt) error {
	if receipt.SchemaVersion != ReviewCycleReceiptSchemaVersion {
		return fmt.Errorf("review receipt: schema_version %q is unsupported", receipt.SchemaVersion)
	}
	if receipt.ShipmentID != shipmentID || strings.TrimSpace(receipt.ShipmentID) == "" {
		return errors.New("review receipt: shipment_id does not match caller-authoritative shipment")
	}
	if strings.TrimSpace(receipt.SubjectID) == "" {
		return errors.New("review receipt: subject_id is required")
	}
	if receipt.BudgetInput != nil {
		return errors.New("review receipt: budget_input is transient and cannot be persisted")
	}
	if !reviewGovValidFullOID(receipt.BaseOID) || !reviewGovValidFullOID(receipt.Cycle1HeadOID) {
		return errors.New("review receipt: base_oid and cycle1_head_oid must be full commit OIDs")
	}
	if receipt.DistinctModelRoutes < MinAdversarialDistinctModels {
		return fmt.Errorf("review receipt: cycle 1 requires at least %d distinct model routes", MinAdversarialDistinctModels)
	}
	seenCommits := map[string]bool{}
	for _, commit := range receipt.FixCommits {
		if !reviewGovValidFullOID(commit) || seenCommits[commit] {
			return fmt.Errorf("review receipt: invalid or duplicate fix commit %q", commit)
		}
		seenCommits[commit] = true
	}
	seenAttestations := map[string]bool{}
	for index, attestation := range receipt.Attestations {
		if strings.TrimSpace(attestation.Persona) == "" || attestation.ReviewPass < 1 || attestation.FixCyclesCompleted < 0 {
			return fmt.Errorf("review receipt: attestation %d is incomplete", index)
		}
		if !reviewGovValidFullOID(attestation.HeadOID) {
			return fmt.Errorf("review receipt: attestation %q has invalid head OID", attestation.Persona)
		}
		if attestation.Verdict != "PASS" && attestation.Verdict != "FAIL" {
			return fmt.Errorf("review receipt: attestation %q has invalid verdict %q", attestation.Persona, attestation.Verdict)
		}
		key := fmt.Sprintf("%s\x00%d", strings.ToLower(attestation.Persona), attestation.ReviewPass)
		if seenAttestations[key] {
			return fmt.Errorf("review receipt: duplicate attestation for %q pass %d", attestation.Persona, attestation.ReviewPass)
		}
		seenAttestations[key] = true
		changed, err := reviewFixCanonicalPaths(attestation.ChangedFiles)
		if err != nil {
			return fmt.Errorf("review receipt: attestation %q changed files: %w", attestation.Persona, err)
		}
		unaffected, err := reviewFixCanonicalPaths(attestation.UnaffectedPaths)
		if err != nil {
			return fmt.Errorf("review receipt: attestation %q unaffected paths: %w", attestation.Persona, err)
		}
		changedSet := reviewGovStringSet(changed)
		for _, name := range unaffected {
			if changedSet[name] {
				return fmt.Errorf("review receipt: attestation %q classifies %q as both changed and unaffected", attestation.Persona, name)
			}
		}
	}
	requiredPersonas := reviewGovUniqueSorted(receipt.RequiredPersonas)
	if len(requiredPersonas) != len(receipt.RequiredPersonas) {
		return errors.New("review receipt: required personas must be unique")
	}
	for _, persona := range requiredPersonas {
		if strings.TrimSpace(persona) == "" {
			return errors.New("review receipt: required persona is empty")
		}
	}
	for index, decision := range receipt.BudgetDecisions {
		if decision.ShipmentID != receipt.ShipmentID ||
			decision.SubjectID != receipt.SubjectID ||
			!reviewGovValidFullOID(decision.HeadOID) ||
			!reviewGovValidFullOID(decision.AncestorHeadOID) ||
			decision.ReviewPass < 1 {
			return fmt.Errorf("review receipt: budget decision %d identity is invalid", index)
		}
		switch decision.BudgetStatus {
		case "CONTINUE", "AUTO_DEFER_C2", "REMEDIATION_INTERVIEW_REQUIRED", "DARK_MODE_HALTED":
		default:
			return fmt.Errorf("review receipt: budget decision %d status %q is unsupported", index, decision.BudgetStatus)
		}
	}
	return nil
}

func validateReviewCycleReceiptContinuity(previous, next ReviewCycleReceipt) error {
	if previous.SubjectID != next.SubjectID ||
		previous.BaseOID != next.BaseOID ||
		previous.Cycle1HeadOID != next.Cycle1HeadOID ||
		previous.DistinctModelRoutes != next.DistinctModelRoutes {
		return errors.New("review receipt: update would break cycle-1 continuity")
	}
	if len(previous.RequiredPersonas) != len(next.RequiredPersonas) &&
		len(previous.RequiredPersonas) != 0 {
		return errors.New("review receipt: update would rewrite required persona continuity")
	}
	if len(previous.RequiredPersonas) > 0 &&
		!slices.Equal(previous.RequiredPersonas, next.RequiredPersonas) {
		return errors.New("review receipt: update would rewrite required persona continuity")
	}
	if !reflectSlicePrefix(previous.FixCommits, next.FixCommits) {
		return errors.New("review receipt: update would rewrite fix-commit continuity")
	}
	if len(next.Attestations) < len(previous.Attestations) ||
		len(previous.Attestations) > 0 &&
			!reflect.DeepEqual(previous.Attestations, next.Attestations[:len(previous.Attestations)]) {
		return errors.New("review receipt: update would rewrite attestation continuity")
	}
	if len(next.BudgetDecisions) < len(previous.BudgetDecisions) ||
		len(previous.BudgetDecisions) > 0 &&
			!reflect.DeepEqual(previous.BudgetDecisions, next.BudgetDecisions[:len(previous.BudgetDecisions)]) {
		return errors.New("review receipt: update would rewrite budget decision continuity")
	}
	return nil
}

func reflectSlicePrefix(previous, next []string) bool {
	return len(next) >= len(previous) && slices.Equal(previous, next[:len(previous)])
}

func reviewReceiptPaths(workspaceRoot, shipmentID string) (root, receiptDir, receiptPath, relPath string, err error) {
	root, err = safefs.ResolveContainedPath(workspaceRoot, ".")
	if err != nil {
		return "", "", "", "", fmt.Errorf("review receipt: workspace root: %w", err)
	}
	if !reviewReceiptComponent(shipmentID) {
		return "", "", "", "", fmt.Errorf("review receipt: shipment %q is not a safe path component", shipmentID)
	}
	relPath = filepath.Join(".gsd", "runtime", "receipts", "review", shipmentID+".json")
	receiptPath, err = safefs.ResolveContainedPath(root, relPath)
	if err != nil {
		return "", "", "", "", fmt.Errorf("review receipt: receipt path: %w", err)
	}
	receiptDir = filepath.Dir(receiptPath)
	return root, receiptDir, receiptPath, relPath, nil
}

func ensureReviewReceiptDir(root, receiptDir string) error {
	relative, err := filepath.Rel(root, receiptDir)
	if err != nil {
		return fmt.Errorf("review receipt: receipt directory: %w", err)
	}
	parts := strings.FieldsFunc(relative, func(r rune) bool { return r == '/' || r == '\\' })
	current := root
	for _, part := range parts {
		current = filepath.Join(current, part)
		resolved, err := safefs.ResolveContainedPath(root, current)
		if err != nil {
			return fmt.Errorf("review receipt: contained directory %q: %w", part, err)
		}
		if err := os.MkdirAll(resolved, 0o755); err != nil {
			return fmt.Errorf("review receipt: create directory %q: %w", part, err)
		}
		resolved, err = safefs.ResolveContainedPath(root, current)
		if err != nil {
			return fmt.Errorf("review receipt: verify directory %q: %w", part, err)
		}
		info, err := os.Stat(resolved)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("review receipt: directory %q is unavailable", part)
		}
		current = resolved
	}
	return nil
}

func reviewReceiptLockLeaf(root, relPath string) string {
	canonicalRoot, err := filepath.Abs(root)
	if err != nil {
		canonicalRoot = filepath.Clean(root)
	}
	identity := strings.ToLower(canonicalRoot) + "\x00" + strings.ToLower(filepath.Clean(relPath))
	sum := sha256ReviewFix(identity)
	return ".review-receipt-" + sum[:16] + ".lock"
}

func sha256ReviewFix(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func reviewReceiptComponent(value string) bool {
	if value == "" || value == "." || value == ".." || strings.ContainsAny(value, `/\`) {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') &&
			(r < 'A' || r > 'Z') &&
			(r < '0' || r > '9') &&
			r != '-' && r != '_' && r != '.' {
			return false
		}
	}
	return true
}

func decodeReviewFixStrictJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}
