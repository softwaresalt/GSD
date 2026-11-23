package ops

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// ReviewGovernanceSchemaVersion identifies the review-governance contract.
const ReviewGovernanceSchemaVersion = "1.0.0"

const (
	// MaxSemanticProsePasses bounds Tier B semantic review churn.
	MaxSemanticProsePasses = 1
	// MinAdversarialDistinctModels preserves adversarial model-route diversity.
	MinAdversarialDistinctModels = 3
	// MaxAckValidationDuration bounds reviewer-payload source verification.
	MaxAckValidationDuration      = 5 * time.Second
	maxReviewPayloadFiles         = 128
	maxReviewPayloadBytes         = 8 << 20
	reviewDeletedTombstoneContent = `{"deleted":true}`
)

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
	Adversarial                bool               `json:"adversarial,omitempty"`
	DeclaredDegradation        bool               `json:"declared_degradation,omitempty"`
	ChangedFiles               []string           `json:"changed_files,omitempty"`
	ChangedSincePriorCycle     []string           `json:"changed_since_prior_cycle,omitempty"`
	NeighborFiles              []string           `json:"neighbor_files,omitempty"`
	ModelRoutes                []string           `json:"model_routes,omitempty"`
	Models                     []string           `json:"models,omitempty"`
	Personas                   []string           `json:"personas,omitempty"`
	DistinctModelRoutes        int                `json:"distinct_model_routes,omitempty"`
	CallerAuthorityModelRoutes []ReviewModelRoute `json:"-"`
	CallerAuthorityDegradation bool               `json:"-"`
	Cycle                      int                `json:"cycle"`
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
	if req.Adversarial && !req.CallerAuthorityDegradation && len(routes) < MinAdversarialDistinctModels {
		return ReviewCoveragePlan{}, fmt.Errorf("%w: got %d distinct routes, require %d", ErrInsufficientAdversarialModels, len(routes), MinAdversarialDistinctModels)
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
	plan.Assignments = make([]ReviewCoverageAssignment, len(routes))
	for i, route := range routes {
		persona := personas[i%len(personas)]
		plan.Assignments[i] = ReviewCoverageAssignment{ModelRoute: route, Persona: persona}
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
// identity, scope subsets, safe read depth, and source fingerprint. Live paths
// use contained on-disk bytes; authority-owned deleted paths use tombstones.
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
	actual := make(map[string][]byte, len(reads))
	totalBytes := 0
	for _, name := range reads {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("review payload: context expired while reading %q: %w", name, err)
		}
		var raw []byte
		if deletedSet[name] {
			resolved, resolveErr := ResolveContainedPath(workspaceRoot, filepath.FromSlash(name))
			if resolveErr != nil {
				return fmt.Errorf("review payload: resolve deleted path %q: %w", name, resolveErr)
			}
			_, statErr := os.Lstat(resolved)
			switch {
			case statErr == nil:
				return fmt.Errorf("review payload: deleted path %q still exists on disk", name)
			case !errors.Is(statErr, os.ErrNotExist):
				return fmt.Errorf("review payload: inspect deleted path %q: %w", name, statErr)
			}
			raw = []byte(reviewDeletedTombstoneContent)
		} else {
			var readErr error
			raw, _, readErr = ReadContainedReviewFile(workspaceRoot, name, maxReviewPayloadBytes+1)
			if readErr != nil {
				return fmt.Errorf("review payload: read %q: %w", name, readErr)
			}
		}
		totalBytes += len(raw)
		if totalBytes > maxReviewPayloadBytes {
			return fmt.Errorf("review payload: cumulative bytes %d exceed %d", totalBytes, maxReviewPayloadBytes)
		}
		actual[name] = raw
		if file, ok := filesByPath[name]; ok {
			claimed := file.RawBytes
			if len(claimed) == 0 {
				claimed = file.Bytes
			}
			if len(claimed) > 0 && !reviewGovBytesEqual(claimed, raw) {
				return fmt.Errorf("review payload: file bytes disagree with disk for %q", name)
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
		return errors.New("review payload: trailing ACK fingerprint does not match disk bytes")
	}
	if declaredFingerprint != "" && !strings.EqualFold(declaredFingerprint, fingerprint) {
		return errors.New("review payload: declared source fingerprint does not match disk bytes")
	}
	return nil
}

// ReviewSourceFingerprint computes the canonical length-prefixed SHA-256
// fingerprint of reviewer read paths and their live bytes or tombstone evidence.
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
	return strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown")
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
