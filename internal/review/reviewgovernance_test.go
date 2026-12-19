package review

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildReviewCoverageMatrixU3ProofDeltaAndDocsOnly(t *testing.T) {
	routes := []ReviewModelRoute{
		{RouteID: "alpha", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
		{RouteID: "beta", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "medium"},
	}
	proof := ReviewCycle1Proof{
		SubjectID:           "246.003-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		CandidateHeadOID:    strings.Repeat("c", 40),
		DistinctModelRoutes: 3,
		Verdict:             "PASS",
		Cycle1IsAncestor:    true,
	}

	t.Run("valid ancestor proof covers all personas", func(t *testing.T) {
		plan, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
			Adversarial:                  true,
			Cycle:                        2,
			CallerAuthorityModelRoutes:   routes,
			CallerAuthorityCycle1Proof:   &proof,
			CallerAuthoritySubjectID:     proof.SubjectID,
			CallerAuthorityCandidateHead: proof.CandidateHeadOID,
			ChangedFiles:                 []string{"internal/testgraph/engram_impact.go", "internal/testgraph/engram_impact_test.go"},
			ChangedSincePriorCycle:       []string{"internal/testgraph/engram_impact.go"},
			NeighborFiles:                []string{"internal/testgraph/engram_impact_test.go"},
			Personas:                     []string{"Correctness Reviewer", "rubber-duck", "Security Reviewer"},
		})
		if err != nil {
			t.Fatalf("246.003-T:valid ancestor proof rejected: %v", err)
		}
		assigned := map[string]bool{}
		for _, assignment := range plan.Assignments {
			assigned[assignment.Persona] = true
		}
		for _, persona := range []string{"Correctness Reviewer", "rubber-duck", "Security Reviewer"} {
			if !assigned[persona] {
				t.Fatalf("246.003-T:persona %q omitted from %#v", persona, plan.Assignments)
			}
		}
		if !plan.Complete || len(plan.Assignments) != 3 {
			t.Fatalf("246.003-T:persona/routing coverage incomplete: %#v", plan)
		}
	})

	t.Run("foreign and stale proofs are rejected", func(t *testing.T) {
		foreign := proof
		foreign.SubjectID = "foreign"
		foreignReq := ReviewCoverageRequest{
			Adversarial: true, Cycle: 2, CallerAuthorityModelRoutes: routes,
			CallerAuthorityCycle1Proof: &foreign, CallerAuthoritySubjectID: proof.SubjectID,
			CallerAuthorityCandidateHead: proof.CandidateHeadOID,
			ChangedFiles:                 []string{"internal/testgraph/engram_impact.go"},
			ChangedSincePriorCycle:       []string{"internal/testgraph/engram_impact.go"},
		}
		if _, err := BuildReviewCoverageMatrix(foreignReq); !errors.Is(err, ErrInsufficientAdversarialModels) {
			t.Fatalf("246.003-T:foreign proof error=%v", err)
		}

		stale := proof
		stale.Cycle1IsAncestor = false
		staleReq := foreignReq
		staleReq.CallerAuthorityCycle1Proof = &stale
		if _, err := BuildReviewCoverageMatrix(staleReq); !errors.Is(err, ErrInsufficientAdversarialModels) {
			t.Fatalf("246.003-T:stale proof error=%v", err)
		}
	})

	t.Run("degraded cycle two retains validated proof", func(t *testing.T) {
		plan, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
			Adversarial:                  true,
			Cycle:                        2,
			CallerAuthorityDegradation:   true,
			CallerAuthorityModelRoutes:   routes,
			CallerAuthorityCycle1Proof:   &proof,
			CallerAuthoritySubjectID:     proof.SubjectID,
			CallerAuthorityCandidateHead: proof.CandidateHeadOID,
			ChangedFiles:                 []string{"internal/testgraph/engram_impact.go"},
			ChangedSincePriorCycle:       []string{"internal/testgraph/engram_impact.go"},
			Personas:                     []string{"Correctness Reviewer"},
		})
		if err != nil {
			t.Fatalf("246.003-T:degraded cycle-2 proof rejected: %v", err)
		}
		if !plan.Complete || len(plan.Assignments) == 0 {
			t.Fatalf("246.003-T:degraded cycle-2 plan incomplete: %#v", plan)
		}
	})

	t.Run("JSON cannot forge caller proof", func(t *testing.T) {
		raw := []byte(`{"adversarial":true,"cycle":2,"CallerAuthorityCycle1Proof":{},"CallerAuthorityDocsOnlyTierB":true,"CallerAuthoritySubjectID":"forged","CallerAuthorityCandidateHead":"forged"}`)
		var decoded ReviewCoverageRequest
		if err := json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		if decoded.CallerAuthorityCycle1Proof != nil || decoded.CallerAuthorityDocsOnlyTierB ||
			decoded.CallerAuthoritySubjectID != "" || decoded.CallerAuthorityCandidateHead != "" {
			t.Fatal("246.003-T:JSON supplied caller-authoritative downgrade")
		}
	})

	t.Run("docs-only Tier B admits two routes", func(t *testing.T) {
		for _, changed := range []string{"docs/guide.md", "docs/guide.markdown", "docs/guide.txt", "README", "CHANGELOG"} {
			plan, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
				Adversarial:                  true,
				Cycle:                        1,
				CallerAuthorityDocsOnlyTierB: true,
				CallerAuthorityModelRoutes:   routes,
				ChangedFiles:                 []string{changed},
				Personas:                     []string{"Evidence Consistency Reviewer", "rubber-duck"},
			})
			if err != nil || !plan.Complete || len(plan.Assignments) != 2 {
				t.Fatalf("246.003-T:docs-only Tier B path %q plan=%#v err=%v", changed, plan, err)
			}
		}
	})

	t.Run("docs-only prose producer paths classify semantic", func(t *testing.T) {
		roots := defaultReviewProseRoots()
		for _, changed := range []string{"docs/guide.txt", "README", "CHANGELOG", "notes.txt"} {
			got := ClassifyReviewFindingTier(roots, ReviewFindingInput{Path: changed})
			if got != ReviewTierSemantic {
				t.Fatalf("246.003-T: path %q tier=%q, want semantic", changed, got)
			}
		}
	})

	t.Run("docs-only flag rejects docs-to-code transition", func(t *testing.T) {
		_, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
			Adversarial:                  true,
			Cycle:                        1,
			CallerAuthorityDocsOnlyTierB: true,
			CallerAuthorityModelRoutes:   routes,
			ChangedFiles:                 []string{"docs/guide.md", "internal/testgraph/engram_impact.go"},
			Personas:                     []string{"Evidence Consistency Reviewer", "rubber-duck"},
		})
		if !errors.Is(err, ErrInsufficientAdversarialModels) {
			t.Fatalf("246.003-T:docs-to-code downgrade accepted: %v", err)
		}
	})

	t.Run("docs-only Tier B rejects Tier A prose extensions", func(t *testing.T) {
		_, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
			Adversarial:                  true,
			Cycle:                        1,
			CallerAuthorityDocsOnlyTierB: true,
			CallerAuthorityModelRoutes:   routes,
			ChangedFiles:                 []string{"internal/notes.txt"},
			Personas:                     []string{"Evidence Consistency Reviewer", "rubber-duck"},
		})
		if !errors.Is(err, ErrInsufficientAdversarialModels) {
			t.Fatalf("246.003-T: Tier A text file admitted: %v", err)
		}
	})
}

func TestReviewGovernance(t *testing.T) {
	const marker = "240.003-T:TestReviewGovernance"
	root := reviewGovNonGitFixture(t)
	write := func(rel, content string) {
		t.Helper()
		name := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	write(".gsd/config.yaml", "docs:\n  root: knowledge\n  subdirectories:\n    closure: releases\nbacklog:\n  directory: work\n")
	roots, err := ResolveReviewProseRoots(root)
	if err != nil {
		t.Fatalf("%s: resolve roots: %v", marker, err)
	}
	semanticPaths := []string{"knowledge/guide.md", "work/queue/task.md", "README.md", "CHANGELOG.md", "PR body"}
	for _, path := range semanticPaths {
		if got := ClassifyReviewFindingTier(roots, ReviewFindingInput{Path: path, Severity: "P2", Summary: "narrative wording"}); got != ReviewTierSemantic {
			t.Fatalf("%s: %s classified %s, want semantic", marker, path, got)
		}
	}
	behavioralPaths := []string{
		"knowledge/releases/evidence/state.json", "work/stash.jsonl", "work/archive/stash.jsonl",
		"work/checkpoints/current.json", "work/archive/checkpoints/current.json",
		".gsd/runtime/reconcile/row.json", ".gsd/checkpoints/amendments/current.amendment.json",
		"work/archive/checkpoint-amendments/current.amendment.json",
		"work/archive/checkpoint-amendments/current.md",
		"work/archive/checkpoint-repairs/current.repair.json",
		"work/archive/checkpoint-repairs/current.md", "work/reconcile/row.json",
		".github/skill.md", "templates/a.tmpl", "schemas/a.json", ".gsd/config.yaml", "scripts/a.ps1",
		".githooks/pre-push", "cmd/gsd/main.go", "internal/ops/a.go",
	}
	for _, path := range behavioralPaths {
		if got := ClassifyReviewFindingTier(roots, ReviewFindingInput{Path: path, Severity: "P2"}); got != ReviewTierBehavioral {
			t.Fatalf("%s: %s classified %s, want behavioral", marker, path, got)
		}
	}

	defaultRoots, err := ResolveReviewProseRoots(t.TempDir())
	if err != nil {
		t.Fatalf("%s: default roots: %v", marker, err)
	}
	for _, path := range []string{".backlog/queue/240.001-T.md", ".backlogit/queue/240.001-T.md"} {
		if got := ClassifyReviewFindingTier(defaultRoots, ReviewFindingInput{Path: path, Severity: "P2"}); got != ReviewTierSemantic {
			t.Fatalf("%s: default prose root %s classified %s", marker, path, got)
		}
	}
	for _, backlogRoot := range []string{".backlog", ".backlogit"} {
		for _, path := range []string{
			backlogRoot + "/stash.jsonl",
			backlogRoot + "/archive/stash.jsonl",
			backlogRoot + "/checkpoints/current.json",
			backlogRoot + "/archive/checkpoints/current.json",
			backlogRoot + "/archive/checkpoint-amendments/current.amendment.json",
			backlogRoot + "/archive/checkpoint-amendments/current.md",
			backlogRoot + "/archive/checkpoint-repairs/current.repair.json",
			backlogRoot + "/archive/checkpoint-repairs/current.md",
			backlogRoot + "/reconcile/247-S.md",
		} {
			if got := ClassifyReviewFindingTier(defaultRoots, ReviewFindingInput{Path: path, Severity: "P2"}); got != ReviewTierBehavioral {
				t.Fatalf("%s: default exclusion %s classified %s", marker, path, got)
			}
		}
	}
	for _, finding := range []ReviewFindingInput{
		{Path: "knowledge/a.md", Severity: "P0"},
		{Path: "knowledge/a.md", Severity: "P2", AutofixClass: "gated_auto"},
		{Path: "knowledge/a.md", Severity: "P2", EvidenceIntegrityImpact: true, Summary: "RC-1"},
		{Path: "knowledge/a.md", Severity: "P2", Category: "DOC-01"},
		{Path: "knowledge/a.md", Severity: "P2", GateKey: "closure_status"},
	} {
		if got := ClassifyReviewFindingTier(roots, finding); got != ReviewTierBehavioral {
			t.Fatalf("%s: hard-exclusion finding classified %s: %#v", marker, got, finding)
		}
	}

	subject := "review-subject"
	tierAFinding := ReviewFindingInput{Path: "knowledge/a.md", Severity: "P1", BehavioralOrTestImpact: true}
	blocked, err := EvaluateTieredReviewPrecedence(TieredReviewEvaluationInput{
		Cycle: 1, SubjectID: subject, TierABehavioralGatesVerified: true,
		Findings: []ReviewFindingInput{tierAFinding}, ProseRoots: roots,
	})
	if err != nil || blocked.Outcome != "BLOCKED" || blocked.BlockingTier != ReviewTierBehavioral || !blocked.SuppressTierBLoops {
		t.Fatalf("%s: Tier A did not short-circuit: %#v %v", marker, blocked, err)
	}
	firstPass, err := EvaluateTieredReviewPrecedence(TieredReviewEvaluationInput{
		Cycle: 2, SubjectID: subject, TierABehavioralGatesVerified: true,
		PriorCompletedAttempts: []PriorCompletedReviewAttempt{{SubjectID: subject}},
		Findings:               []ReviewFindingInput{{Path: "knowledge/a.md", Severity: "P1"}},
		ProseRoots:             roots,
	})
	if err != nil || firstPass.Outcome != "BLOCKED" || firstPass.BlockingTier != ReviewTierSemantic {
		t.Fatalf("%s: first semantic pass not blocked: %#v %v", marker, firstPass, err)
	}
	capped, err := EvaluateTieredReviewPrecedence(TieredReviewEvaluationInput{
		Cycle: 3, SubjectID: subject, TierABehavioralGatesVerified: true,
		PriorCompletedAttempts: []PriorCompletedReviewAttempt{{SubjectID: subject, CompletedTierBSemanticPass: true, TierABehavioralGatesVerified: true}},
		Findings:               []ReviewFindingInput{{Path: "knowledge/a.md", Severity: "P1"}},
		ProseRoots:             roots, FollowUpItemIDs: []string{"240.999-T"},
	})
	if err != nil || capped.Outcome != "READY_WITH_FOLLOWUPS" || capped.OpenP1Count != 0 || capped.ReclassifiedTierBP1 != 1 {
		t.Fatalf("%s: semantic cap not applied: %#v %v", marker, capped, err)
	}
	_, err = EvaluateTieredReviewPrecedence(TieredReviewEvaluationInput{
		Cycle: 2, SubjectID: subject, TierABehavioralGatesVerified: true,
		PriorCompletedAttempts: []PriorCompletedReviewAttempt{{
			SubjectID: "different-subject", CompletedTierBSemanticPass: true,
		}},
		ProseRoots: roots,
	})
	if !errors.Is(err, ErrMismatchedSubjectAttempt) {
		t.Fatalf("%s: cross-subject replay accepted: %v", marker, err)
	}

	coverage, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
		Adversarial: true, Cycle: 2,
		CallerAuthorityModelRoutes: []ReviewModelRoute{
			{RouteID: "alpha", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
			{RouteID: "beta", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
			{RouteID: "gamma", ModelFamily: "family-c", ModelProvider: "provider-c", ReasoningEffort: "high"},
		},
		ChangedFiles:           []string{"internal/ops/a.go", "internal/ops/b.go", "internal/ops/deleted.go"},
		ChangedSincePriorCycle: []string{"internal/ops/a.go", "internal/ops/deleted.go"},
		NeighborFiles:          []string{"internal/ops/b.go"},
		Personas:               []string{"correctness", "security", "maintainability"},
	})
	if err != nil || !coverage.Complete || len(coverage.CoveredPaths) != 3 ||
		!reviewGovStringSet(coverage.CoveredPaths)["internal/ops/deleted.go"] {
		t.Fatalf("%s: coverage matrix: %#v %v", marker, coverage, err)
	}
	for name, request := range map[string]ReviewCoverageRequest{
		"numeric route fabrication": {
			Adversarial: true, Cycle: 1, DistinctModelRoutes: 3,
			ChangedFiles: []string{"internal/ops/a.go"},
		},
		"candidate supplied routes": {
			Adversarial: true, Cycle: 1, ModelRoutes: []string{"alpha", "beta", "gamma"},
			ChangedFiles: []string{"internal/ops/a.go"},
		},
		"insufficient distinct authority": {
			Adversarial: true, Cycle: 1,
			CallerAuthorityModelRoutes: []ReviewModelRoute{
				{RouteID: "alpha", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
				{RouteID: "alpha", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
			},
			ChangedFiles: []string{"internal/ops/a.go"},
		},
		"duplicate tuple behind distinct identifiers": {
			Adversarial: true, Cycle: 1,
			CallerAuthorityModelRoutes: []ReviewModelRoute{
				{RouteID: "alpha", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
				{RouteID: "beta", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
			},
			ChangedFiles: []string{"internal/ops/a.go"},
		},
		"incomplete model tuple": {
			Adversarial: true, Cycle: 1,
			CallerAuthorityModelRoutes: []ReviewModelRoute{
				{RouteID: "alpha", ModelFamily: "family-a", ModelProvider: "provider-a"},
			},
			ChangedFiles: []string{"internal/ops/a.go"},
		},
		"candidate degradation declaration": {
			Adversarial: true, Cycle: 1, DeclaredDegradation: true,
			CallerAuthorityModelRoutes: []ReviewModelRoute{
				{RouteID: "alpha", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
			},
			ChangedFiles: []string{"internal/ops/a.go"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := BuildReviewCoverageMatrix(request); !errors.Is(err, ErrInsufficientAdversarialModels) {
				t.Fatalf("%s: fabricated/insufficient route authority accepted: %v", marker, err)
			}
		})
	}

	write("internal/ops/a.go", "package ops\n")
	raw, _ := os.ReadFile(filepath.Join(root, "internal/ops/a.go"))
	h := sha256.New()
	var prefix [8]byte
	binary.BigEndian.PutUint64(prefix[:], uint64(len("internal/ops/a.go")))
	_, _ = h.Write(prefix[:])
	_, _ = h.Write([]byte("internal/ops/a.go"))
	binary.BigEndian.PutUint64(prefix[:], uint64(len(raw)))
	_, _ = h.Write(prefix[:])
	_, _ = h.Write(raw)
	fingerprint := hex.EncodeToString(h.Sum(nil))
	payload := ReviewerPayload{
		ReviewID: "review-1", SubjectID: subject, CandidateHeadOrTreeOID: "tree-1",
		ReadPaths: []string{"internal/ops/a.go"}, LeafDepth: 1, SourceFingerprint: fingerprint,
		Text: "verified\nACK:review-1:" + fingerprint + "\n",
	}
	err = ValidateReviewerPayloadPreflight(context.Background(), root, ReviewerExpectation{
		ReviewID: "review-1", SubjectID: subject, CandidateHeadOrTreeOID: "tree-1",
		AssignedRequiredPaths: []string{"internal/ops/a.go"}, AllowedScopePaths: []string{"internal/ops/a.go"},
	}, payload)
	if err != nil {
		t.Fatalf("%s: payload preflight: %v", marker, err)
	}
	expired, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	err = ValidateReviewerPayloadPreflight(expired, root, ReviewerExpectation{
		ReviewID: "review-1", SubjectID: subject, CandidateHeadOrTreeOID: "tree-1",
		AssignedRequiredPaths: []string{"internal/ops/a.go"}, AllowedScopePaths: []string{"internal/ops/a.go"},
	}, payload)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("%s: expired payload context=%v", marker, err)
	}
	yield := ComputeFindingsYield([]ClassifiedFindingOutcome{{Outcome: "true_positive"}, {Outcome: "duplicate"}, {Outcome: "invalid_evidence"}})
	if yield.TruePositive != 1 || yield.Duplicate != 1 || yield.InvalidEvidence != 1 {
		t.Fatalf("%s: yield summary: %#v", marker, yield)
	}
}

func TestTieredReviewPrecedenceRequiresTierAP2P3Disclosure(t *testing.T) {
	for _, severity := range []string{"P2", "P3"} {
		t.Run(severity, func(t *testing.T) {
			input := TieredReviewEvaluationInput{
				Cycle:                        1,
				SubjectID:                    "review-subject",
				TierABehavioralGatesVerified: true,
				Findings: []ReviewFindingInput{{
					Path:     "internal/ops/reviewgovernance.go",
					Severity: severity,
				}},
			}
			decision, err := EvaluateTieredReviewPrecedence(input)
			if !errors.Is(err, ErrMissingFollowUpDisclosure) {
				t.Fatalf("missing-disclosure error=%v, decision=%#v", err, decision)
			}
			if decision.Outcome != "READY_WITH_FOLLOWUPS" || !decision.FollowUpRequired {
				t.Fatalf("missing-disclosure decision=%#v", decision)
			}

			input.FollowUpItemIDs = []string{"240.999-T"}
			decision, err = EvaluateTieredReviewPrecedence(input)
			if err != nil || decision.Outcome != "READY_WITH_FOLLOWUPS" || !decision.FollowUpRequired {
				t.Fatalf("disclosed decision=%#v err=%v", decision, err)
			}
		})
	}
}

func TestConservativeReviewProseRootsIgnoreCandidateConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(root, ".gsd", "config.yaml"),
		[]byte("docs: [\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	roots, err := ConservativeReviewProseRoots(root)
	if err != nil {
		t.Fatal(err)
	}
	if roots.DocsRoot != "docs" || roots.ClosureEvidenceRoot != "docs/closure/evidence" ||
		!reviewGovStringSet(roots.BacklogRoots)[".backlog"] ||
		!reviewGovStringSet(roots.BacklogRoots)[".backlogit"] {
		t.Fatalf("unexpected conservative roots: %#v", roots)
	}
	for _, name := range []string{"docs/guide.md", ".backlog/queue/task.md", ".backlogit/queue/task.md"} {
		if got := ClassifyReviewFindingTier(roots, ReviewFindingInput{Path: name}); got != ReviewTierSemantic {
			t.Fatalf("conservative prose path %q classified %s", name, got)
		}
	}
	for _, name := range []string{
		"candidate-docs/guide.md",
		"docs/closure/evidence/state.md",
		".backlog/stash.jsonl",
		".backlog/archive/checkpoints/current.json",
		".backlog/reconcile/row.md",
		".backlogit/stash.jsonl",
		".backlogit/archive/checkpoints/current.json",
		".backlogit/reconcile/row.md",
		".gsd/config.yaml",
	} {
		if got := ClassifyReviewFindingTier(roots, ReviewFindingInput{Path: name}); got != ReviewTierBehavioral {
			t.Fatalf("conservative Tier A path %q classified %s", name, got)
		}
	}
}

func TestValidateReviewerPayloadPreflightDeletedPaths(t *testing.T) {
	root := reviewGovNonGitFixture(t)
	const (
		deletedPath       = "internal/ops/deleted.go"
		tombstoneEvidence = `{"deleted":true}`
	)
	fingerprint, err := ReviewSourceFingerprint(
		[]string{deletedPath},
		map[string][]byte{deletedPath: []byte(tombstoneEvidence)},
	)
	if err != nil {
		t.Fatal(err)
	}
	expected := ReviewerExpectation{
		ReviewID:               "review-deleted",
		SubjectID:              "subject-deleted",
		CandidateHeadOrTreeOID: "tree-deleted",
		AssignedRequiredPaths:  []string{deletedPath},
		DeletedPaths:           []string{deletedPath},
		AllowedScopePaths:      []string{deletedPath},
	}
	payload := ReviewerPayload{
		ReviewID:               expected.ReviewID,
		SubjectID:              expected.SubjectID,
		CandidateHeadOrTreeOID: expected.CandidateHeadOrTreeOID,
		ReadPaths:              []string{deletedPath},
		Files: []ReviewerPayloadFile{{
			Path:    deletedPath,
			Deleted: true,
		}},
		LeafDepth:         1,
		SourceFingerprint: fingerprint,
		ACK:               "ACK:" + expected.ReviewID + ":" + fingerprint,
	}

	if err := ValidateReviewerPayloadPreflight(context.Background(), root, expected, payload); err != nil {
		t.Fatalf("deleted tombstone payload: %v", err)
	}

	missingTombstone := payload
	missingTombstone.Files = nil
	if err := ValidateReviewerPayloadPreflight(context.Background(), root, expected, missingTombstone); err == nil ||
		!strings.Contains(err.Error(), "missing deleted tombstone") {
		t.Fatalf("missing tombstone error=%v", err)
	}

	unexpectedExpectation := expected
	unexpectedExpectation.DeletedPaths = nil
	if err := ValidateReviewerPayloadPreflight(context.Background(), root, unexpectedExpectation, payload); err == nil ||
		!strings.Contains(err.Error(), "unexpected deleted tombstone") {
		t.Fatalf("unexpected tombstone error=%v", err)
	}

	unassignedExpectation := expected
	unassignedExpectation.AssignedRequiredPaths = []string{"internal/ops/other.go"}
	unassignedExpectation.AllowedScopePaths = []string{deletedPath, "internal/ops/other.go"}
	unassignedPayload := payload
	unassignedPayload.ReadPaths = append([]string(nil), unassignedExpectation.AllowedScopePaths...)
	if err := ValidateReviewerPayloadPreflight(context.Background(), root, unassignedExpectation, unassignedPayload); err == nil ||
		!strings.Contains(err.Error(), "not assigned as required") {
		t.Fatalf("unassigned deleted path error=%v", err)
	}

	diskPath := filepath.Join(root, filepath.FromSlash(deletedPath))
	if err := os.MkdirAll(filepath.Dir(diskPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(diskPath, []byte("package ops\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ValidateReviewerPayloadPreflight(context.Background(), root, expected, payload); err == nil ||
		!strings.Contains(err.Error(), "still exists") {
		t.Fatalf("on-disk deleted path error=%v", err)
	}
}

func TestValidateReviewerPayloadPreflightUsesGitCandidateDespiteDirtyWorktree(t *testing.T) {
	root := t.TempDir()
	const (
		readPath       = "internal/ops/candidate.go"
		committedBytes = "package ops\n\nconst Candidate = \"committed\"\n"
		dirtyBytes     = "package ops\n\nconst Candidate = \"dirty\"\n"
		reviewID       = "review-git-candidate"
		subjectID      = "subject-git-candidate"
	)

	reviewGovTestRunGit(t, root, "init", "-q")
	reviewGovTestRunGit(t, root, "config", "user.name", "Review Governance Test")
	reviewGovTestRunGit(t, root, "config", "user.email", "review-governance@example.invalid")

	diskPath := filepath.Join(root, filepath.FromSlash(readPath))
	if err := os.MkdirAll(filepath.Dir(diskPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(diskPath, []byte(committedBytes), 0o600); err != nil {
		t.Fatal(err)
	}
	reviewGovTestRunGit(t, root, "add", "--", readPath)
	reviewGovTestRunGit(t, root, "commit", "-q", "-m", "candidate")
	candidateOID := strings.TrimSpace(reviewGovTestRunGit(t, root, "rev-parse", "--verify", "HEAD^{commit}"))
	candidateTreeOID := strings.TrimSpace(reviewGovTestRunGit(t, root, "rev-parse", "--verify", "HEAD^{tree}"))

	if err := os.WriteFile(diskPath, []byte(dirtyBytes), 0o600); err != nil {
		t.Fatal(err)
	}

	expectedFor := func(oid string) ReviewerExpectation {
		return ReviewerExpectation{
			ReviewID:               reviewID,
			SubjectID:              subjectID,
			CandidateHeadOrTreeOID: oid,
			AssignedRequiredPaths:  []string{readPath},
			AllowedScopePaths:      []string{readPath},
		}
	}
	payloadFor := func(oid string, raw []byte) ReviewerPayload {
		fingerprint, err := ReviewSourceFingerprint(
			[]string{readPath},
			map[string][]byte{readPath: raw},
		)
		if err != nil {
			t.Fatal(err)
		}
		return ReviewerPayload{
			ReviewID:               reviewID,
			SubjectID:              subjectID,
			CandidateHeadOrTreeOID: oid,
			ReadPaths:              []string{readPath},
			Files: []ReviewerPayloadFile{{
				Path:     readPath,
				RawBytes: raw,
			}},
			LeafDepth:         1,
			SourceFingerprint: fingerprint,
			ACK:               "ACK:" + reviewID + ":" + fingerprint,
		}
	}

	for _, oid := range []string{candidateOID, candidateTreeOID} {
		if err := ValidateReviewerPayloadPreflight(
			context.Background(),
			root,
			expectedFor(oid),
			payloadFor(oid, []byte(committedBytes)),
		); err != nil {
			t.Fatalf("committed candidate payload %s rejected after dirtying worktree: %v", oid, err)
		}
		if err := ValidateReviewerPayloadPreflight(
			context.Background(),
			root,
			expectedFor(oid),
			payloadFor(oid, []byte(dirtyBytes)),
		); err == nil {
			t.Fatalf("dirty worktree payload accepted for candidate %s: %v", oid, err)
		}
	}

	invalidOID := "not-an-object-id"
	if err := ValidateReviewerPayloadPreflight(
		context.Background(),
		root,
		expectedFor(invalidOID),
		payloadFor(invalidOID, []byte(committedBytes)),
	); err == nil || !strings.Contains(err.Error(), "invalid") {
		t.Fatalf("invalid candidate OID accepted: %v", err)
	}

	const deletedPath = "internal/ops/deleted.go"
	tombstone := []byte(reviewDeletedTombstoneContent)
	tombstoneFingerprint, err := ReviewSourceFingerprint(
		[]string{readPath},
		map[string][]byte{readPath: tombstone},
	)
	if err != nil {
		t.Fatal(err)
	}
	presentDeletedExpected := expectedFor(candidateOID)
	presentDeletedExpected.AssignedRequiredPaths = []string{readPath}
	presentDeletedExpected.DeletedPaths = []string{readPath}
	presentDeletedExpected.AllowedScopePaths = []string{readPath}
	presentDeletedPayload := payloadFor(candidateOID, tombstone)
	presentDeletedPayload.Files = []ReviewerPayloadFile{{Path: readPath, Deleted: true}}
	presentDeletedPayload.SourceFingerprint = tombstoneFingerprint
	presentDeletedPayload.ACK = "ACK:" + reviewID + ":" + tombstoneFingerprint
	if err := ValidateReviewerPayloadPreflight(
		context.Background(),
		root,
		presentDeletedExpected,
		presentDeletedPayload,
	); err == nil || !strings.Contains(err.Error(), "present in the candidate") {
		t.Fatalf("present candidate path accepted as deleted: %v", err)
	}

	missingExpected := expectedFor(candidateOID)
	missingExpected.AssignedRequiredPaths = []string{deletedPath}
	missingExpected.AllowedScopePaths = []string{deletedPath}
	missingPayload := payloadFor(candidateOID, []byte(committedBytes))
	missingPayload.ReadPaths = []string{deletedPath}
	missingPayload.Files = nil
	if err := ValidateReviewerPayloadPreflight(
		context.Background(),
		root,
		missingExpected,
		missingPayload,
	); err == nil || !strings.Contains(err.Error(), "deleted in the candidate") {
		t.Fatalf("candidate-deleted path accepted as live: %v", err)
	}
}

func TestReviewGovResolveCandidateSourceRejectsNestedWorkspace(t *testing.T) {
	root := t.TempDir()
	reviewGovTestRunGit(t, root, "init", "-q")
	workspace := filepath.Join(root, "nested", "workspace")
	if err := os.MkdirAll(workspace, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := reviewGovResolveCandidateSource(context.Background(), workspace, strings.Repeat("a", 40))
	if err == nil || !strings.Contains(err.Error(), "below the Git working tree root") {
		t.Fatalf("nested workspace below Git root accepted: %v", err)
	}
}

func TestReviewGovResolveCandidateSourceFailsClosedOnGitProbeError(t *testing.T) {
	workspace := t.TempDir()
	t.Setenv("PATH", filepath.Join(workspace, "missing-bin"))
	_, err := reviewGovResolveCandidateSource(context.Background(), workspace, "snapshot-tree")
	if err == nil || !strings.Contains(err.Error(), "probe Git workspace") {
		t.Fatalf("Git probe error fell back to snapshot mode: %v", err)
	}
}

func TestReviewGovResolveCandidateSourceFailsClosedOnInvalidGitfile(t *testing.T) {
	workspace := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(workspace, ".git"),
		[]byte("gitdir: missing-git-dir\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	_, err := reviewGovResolveCandidateSource(context.Background(), workspace, "snapshot-tree")
	if err == nil || !strings.Contains(err.Error(), "probe Git workspace failed") {
		t.Fatalf("invalid .git marker fell back to snapshot mode: %v", err)
	}
}

func TestMain(m *testing.M) {
	if os.Getenv("GSD_TEST_GIT_NOT_REPOSITORY") == "1" {
		_, _ = os.Stderr.WriteString("fatal: not a git repository (or any of the parent directories): .git\n")
		os.Exit(128)
	}
	os.Exit(m.Run())
}

func reviewGovNonGitFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	executableBytes, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(root, "git-bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	gitName := "git"
	if filepath.Ext(executable) == ".exe" {
		gitName += ".exe"
	}
	if err := os.WriteFile(filepath.Join(bin, gitName), executableBytes, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	t.Setenv("GSD_TEST_GIT_NOT_REPOSITORY", "1")
	return root
}

func reviewGovTestRunGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	argv := append([]string{"--no-replace-objects", "--no-optional-locks", "-C", root}, args...)
	cmd := exec.CommandContext(ctx, "git", argv...)
	cmd.Env = reviewGovTestSanitizedGitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func reviewGovTestSanitizedGitEnv() []string {
	env := make([]string, 0, len(os.Environ())+3)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(strings.ToUpper(name), "GIT_") {
			continue
		}
		env = append(env, entry)
	}
	return append(env,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_OPTIONAL_LOCKS=0",
	)
}

func TestMaxReviewFixCycles(t *testing.T) {
	if MaxReviewFixCycles != 2 {
		t.Fatalf("247.001-T:MaxReviewFixCycles=%d, want 2", MaxReviewFixCycles)
	}
	if MaxRemediationExtensionCycles != 2 {
		t.Fatalf("247.001-T:MaxRemediationExtensionCycles=%d, want 2", MaxRemediationExtensionCycles)
	}
}

func TestEvaluateReviewFixCycleBudget(t *testing.T) {
	yes, no := true, false
	base := func(caseID string) ReviewFixCycleInput {
		return ReviewFixCycleInput{
			ShipmentID:         "254-S",
			SubjectID:          "247.001-T",
			HeadOID:            "head-1",
			AncestorHeadOID:    "ancestor-1",
			ReviewPass:         1,
			FixCyclesCompleted: 0,
			OwnedPaths:         []string{"internal/ops/reviewgovernance.go", "internal/ops/reviewgovernance_test.go"},
			BranchDiffPaths:    []string{"internal/ops/reviewgovernance.go"},
			RedPhaseCase:       caseID,
		}
	}
	finding := func(id, severity string, inScope *bool) ReviewFixCycleFinding {
		return ReviewFixCycleFinding{
			ID:                     id,
			Severity:               severity,
			C1InScope:              inScope,
			Path:                   "internal/ops/reviewgovernance.go",
			TargetPath:             "internal/ops/reviewgovernance.go",
			OwnedPaths:             []string{"internal/ops/reviewgovernance.go"},
			InBranchDiff:           true,
			BehavioralOrTestImpact: true,
		}
	}
	grant := func(in ReviewFixCycleInput, grantID string, extensionCycles int, fixIDs ...string) *ReviewFixCycleExtensionGrant {
		return &ReviewFixCycleExtensionGrant{
			GrantID:               grantID,
			ShipmentID:            in.ShipmentID,
			SubjectID:             in.SubjectID,
			HeadOID:               in.HeadOID,
			AncestorHeadOID:       in.AncestorHeadOID,
			ReviewPass:            in.ReviewPass,
			CycleExtensionGranted: extensionCycles,
			FixInScopeIDs:         fixIDs,
			OwnedPaths:            append([]string(nil), in.OwnedPaths...),
			Provenance:            "operator",
		}
	}

	for _, tc := range []struct {
		name               string
		input              ReviewFixCycleInput
		wantStatus         string
		wantReviewPass     int
		wantFixCycles      int
		wantWarnings       []string
		wantSignals        []string
		wantExtensions     int
		wantAutoDeferred   []string
		wantGrantApplied   bool
		wantError          bool
		wantUnenumerated   []string
		wantExpansionPaths []string
	}{
		{
			name: "pass-1-fix-0",
			input: func() ReviewFixCycleInput {
				in := base("pass-1-fix-0")
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-1", "P1", &yes)}
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 1, wantFixCycles: 0,
		},
		{
			name: "pass-2-fix-1",
			input: func() ReviewFixCycleInput {
				in := base("pass-2-fix-1")
				in.PreviousReviewPass = 1
				in.ReviewPass = 2
				in.PreviousFixCyclesCompleted = 0
				in.FixCyclesCompleted = 1
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-2", "P1", &yes)}
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 2, wantFixCycles: 1,
		},
		{
			name: "pass-3-fix-2-trips",
			input: func() ReviewFixCycleInput {
				in := base("pass-3-fix-2-trips")
				in.PreviousReviewPass = 2
				in.ReviewPass = 3
				in.PreviousFixCyclesCompleted = 1
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-3", "P1", &yes)}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "same-pass-grant-transition",
			input: func() ReviewFixCycleInput {
				in := base("same-pass-grant-transition")
				in.ReviewPass = 3
				in.PreviousReviewPass = 3
				in.FixCyclesCompleted = 2
				in.PreviousFixCyclesCompleted = 2
				in.PreviousBudgetStatus = "REMEDIATION_INTERVIEW_REQUIRED"
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-3", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-1", 1, "P1-3")
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 3, wantFixCycles: 2,
			wantExtensions: 1, wantGrantApplied: true,
		},
		{
			name: "same-pass-grant-is-idempotent",
			input: func() ReviewFixCycleInput {
				in := base("same-pass-grant-is-idempotent")
				in.ReviewPass = 3
				in.PreviousReviewPass = 3
				in.FixCyclesCompleted = 2
				in.PreviousFixCyclesCompleted = 2
				in.PreviousBudgetStatus = "REMEDIATION_INTERVIEW_REQUIRED"
				in.OpenP0P1 = 1
				in.ExtensionsGrantedTotal = 1
				in.AppliedGrantIDs = []string{"grant-1"}
				in.Findings = []ReviewFixCycleFinding{finding("P1-3", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-1", 1, "P1-3")
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 3, wantFixCycles: 2,
			wantExtensions: 1, wantGrantApplied: true,
		},
		{
			name: "duplicate-finding-ids-fail-closed",
			input: func() ReviewFixCycleInput {
				in := base("duplicate-finding-ids-fail-closed")
				in.ReviewPass = 3
				in.PreviousReviewPass = 3
				in.FixCyclesCompleted = 2
				in.PreviousFixCyclesCompleted = 2
				in.PreviousBudgetStatus = "REMEDIATION_INTERVIEW_REQUIRED"
				in.OpenP0P1 = 2
				in.Findings = []ReviewFixCycleFinding{
					finding("P1-duplicate", "P1", &yes),
					finding("P1-duplicate", "P1", &yes),
				}
				in.ExtensionGrant = grant(in, "grant-duplicate", 1, "P1-duplicate")
				return in
			}(),
			wantError: true,
		},
		{
			name: "post-cap-pass-4-without-grant",
			input: func() ReviewFixCycleInput {
				in := base("post-cap-pass-4-without-grant")
				in.PreviousReviewPass = 3
				in.ReviewPass = 4
				in.PreviousFixCyclesCompleted = 2
				in.FixCyclesCompleted = 3
				in.ExtensionsGrantedTotal = 1
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-4", "P1", &yes)}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 4, wantFixCycles: 3,
			wantExtensions: 1,
		},
		{
			name: "post-cap-pass-4-second-grant",
			input: func() ReviewFixCycleInput {
				in := base("post-cap-pass-4-second-grant")
				in.PreviousReviewPass = 4
				in.ReviewPass = 4
				in.PreviousFixCyclesCompleted = 3
				in.FixCyclesCompleted = 3
				in.ExtensionsGrantedTotal = 1
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-4", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-2", 1, "P1-4")
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 4, wantFixCycles: 3,
			wantExtensions: 2, wantGrantApplied: true,
		},
		{
			name: "post-cap-pass-5-bounded",
			input: func() ReviewFixCycleInput {
				in := base("post-cap-pass-5-bounded")
				in.PreviousReviewPass = 4
				in.ReviewPass = 5
				in.PreviousFixCyclesCompleted = 3
				in.FixCyclesCompleted = 4
				in.ExtensionsGrantedTotal = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-5", "P1", &yes)}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 5, wantFixCycles: 4,
			wantExtensions: 2,
		},
		{
			name: "single-grant-cannot-exceed-cumulative-cap",
			input: func() ReviewFixCycleInput {
				in := base("single-grant-cannot-exceed-cumulative-cap")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-over", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-over", 3, "P1-over")
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "unapproved-pass-skip",
			input: func() ReviewFixCycleInput {
				in := base("unapproved-pass-skip")
				in.PreviousReviewPass = 1
				in.ReviewPass = 3
				in.PreviousFixCyclesCompleted = 0
				in.FixCyclesCompleted = 2
				return in
			}(),
			wantError: true,
		},
		{
			name: "nil-c1-fails-closed",
			input: func() ReviewFixCycleInput {
				in := base("nil-c1-fails-closed")
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-nil", "P1", nil)}
				return in
			}(),
			wantError: true,
		},
		{
			name: "in-diff-p0-cannot-auto-defer",
			input: func() ReviewFixCycleInput {
				in := base("in-diff-p0-cannot-auto-defer")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				f := finding("P0-security", "P0", &no)
				f.SecurityOrContainmentImpact = true
				in.Findings = []ReviewFixCycleFinding{f}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "in-diff-p0-with-unknown-impact-fails-closed",
			input: func() ReviewFixCycleInput {
				in := base("in-diff-p0-with-unknown-impact-fails-closed")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				findingWithoutImpact := finding("P0-unknown-impact", "P0", &no)
				findingWithoutImpact.SecurityOrContainmentImpact = false
				findingWithoutImpact.BehavioralOrTestImpact = false
				in.Findings = []ReviewFixCycleFinding{findingWithoutImpact}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "false-in-branch-diff-flag-does-not-hide-authenticated-path",
			input: func() ReviewFixCycleInput {
				in := base("false-in-branch-diff-flag-does-not-hide-authenticated-path")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				f := finding("P0-security-false-flag", "P0", &no)
				f.Path = "./internal/ops/reviewgovernance.go"
				f.TargetPath = ""
				f.InBranchDiff = false
				f.SecurityOrContainmentImpact = true
				in.Findings = []ReviewFixCycleFinding{f}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "missing-in-branch-diff-flag-does-not-hide-authenticated-target-path",
			input: func() ReviewFixCycleInput {
				in := base("missing-in-branch-diff-flag-does-not-hide-authenticated-target-path")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{{
					ID:                     "P0-behavior-missing-flag",
					Severity:               "P0",
					C1InScope:              &no,
					TargetPath:             "internal/ops/reviewgovernance.go",
					BehavioralOrTestImpact: true,
				}}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "owned-path-fallback-applies-only-without-finding-paths",
			input: func() ReviewFixCycleInput {
				in := base("owned-path-fallback-applies-only-without-finding-paths")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{{
					ID:                     "P0-owned-path",
					Severity:               "P0",
					C1InScope:              &no,
					OwnedPaths:             []string{"./internal/ops/reviewgovernance.go"},
					BehavioralOrTestImpact: true,
				}}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "owned-path-does-not-override-explicit-outside-finding-path",
			input: func() ReviewFixCycleInput {
				in := base("owned-path-does-not-override-explicit-outside-finding-path")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{{
					ID:                     "P0-outside-owned",
					Severity:               "P0",
					C1InScope:              &no,
					Path:                   "docs/security-followup.md",
					OwnedPaths:             []string{"internal/ops/reviewgovernance.go"},
					BehavioralOrTestImpact: true,
				}}
				return in
			}(),
			wantStatus: "AUTO_DEFER_C2", wantReviewPass: 3, wantFixCycles: 2,
			wantAutoDeferred: []string{"P0-outside-owned"},
		},
		{
			name: "reported-in-diff-p0-outside-authenticated-branch-diff-can-auto-defer",
			input: func() ReviewFixCycleInput {
				in := base("reported-in-diff-p0-outside-authenticated-branch-diff-can-auto-defer")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				f := finding("P0-outside", "P0", &no)
				f.SecurityOrContainmentImpact = true
				f.Path = "docs/security-followup.md"
				f.TargetPath = "docs/security-followup.md"
				f.OwnedPaths = []string{"docs/security-followup.md"}
				in.Findings = []ReviewFixCycleFinding{f}
				return in
			}(),
			wantStatus: "AUTO_DEFER_C2", wantReviewPass: 3, wantFixCycles: 2,
			wantAutoDeferred: []string{"P0-outside"},
		},
		{
			name: "mixed-severity-c1-false-only-auto-defers-p1",
			input: func() ReviewFixCycleInput {
				in := base("pure-c1-false-auto-defers")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{
					finding("P1-out", "P1", &no), finding("P2-out", "P2", &no), finding("P3-out", "P3", &no),
				}
				return in
			}(),
			wantStatus: "AUTO_DEFER_C2", wantReviewPass: 3, wantFixCycles: 2,
			wantAutoDeferred: []string{"P1-out"},
		},
		{
			name: "notes-only-out-of-scope-findings-do-not-auto-defer",
			input: func() ReviewFixCycleInput {
				in := base("notes-only-out-of-scope-findings-do-not-auto-defer")
				in.Findings = []ReviewFixCycleFinding{finding("P2-out", "P2", &no), finding("P3-out", "P3", &no)}
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 1,
		},
		{
			name: "advisory-finding-cannot-request-c2-capture",
			input: func() ReviewFixCycleInput {
				in := base("advisory-finding-cannot-request-c2-capture")
				f := finding("P3-out", "P3", &no)
				f.Disposition = "DEFER_C2"
				in.Findings = []ReviewFixCycleFinding{f}
				return in
			}(),
			wantError: true,
		},
		{
			name: "unknown-open-p0-p1-prevents-auto-defer",
			input: func() ReviewFixCycleInput {
				in := base("unknown-open-p0-p1-prevents-auto-defer")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 2
				in.Findings = []ReviewFixCycleFinding{{
					ID: "P1-out", Severity: "P1", C1InScope: &no,
					Path: "docs/followup.md", OwnedPaths: []string{"docs/followup.md"},
				}}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "extension-cap-rejects-third-grant",
			input: func() ReviewFixCycleInput {
				in := base("extension-cap-rejects-third-grant")
				in.ReviewPass = 5
				in.FixCyclesCompleted = 4
				in.ExtensionsGrantedTotal = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-cap", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-3", 1, "P1-cap")
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 5, wantFixCycles: 4,
			wantExtensions: 2,
		},
		{
			name: "grant-rejects-unenumerated-p0-p1",
			input: func() ReviewFixCycleInput {
				in := base("grant-rejects-unenumerated-p0-p1")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 2
				in.Findings = []ReviewFixCycleFinding{
					finding("P1-listed", "P1", &yes),
					finding("P0-missing", "P0", &yes),
				}
				in.ExtensionGrant = grant(in, "grant-partial", 1, "P1-listed")
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
			wantUnenumerated: []string{"P0-missing"},
		},
		{
			name: "grant-rejects-open-count-mismatch",
			input: func() ReviewFixCycleInput {
				in := base("grant-rejects-open-count-mismatch")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 2
				in.Findings = []ReviewFixCycleFinding{finding("P1-listed", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-count-mismatch", 1, "P1-listed")
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "grant-rejects-owned-path-expansion",
			input: func() ReviewFixCycleInput {
				in := base("grant-rejects-owned-path-expansion")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-expand", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-expand", 1, "P1-expand")
				in.ExtensionGrant.OwnedPaths = append(in.ExtensionGrant.OwnedPaths, "internal/gates/new.go")
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
			wantExpansionPaths: []string{"internal/gates/new.go"},
		},
		{
			name: "dark-mode-halts-and-rejects-grant",
			input: func() ReviewFixCycleInput {
				in := base("dark-mode-halts-and-rejects-grant")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.DarkMode = true
				in.Findings = []ReviewFixCycleFinding{finding("P1-dark", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-dark", 1, "P1-dark")
				return in
			}(),
			wantStatus: "DARK_MODE_HALTED", wantReviewPass: 3, wantFixCycles: 2,
			wantSignals: []string{"REMEDIATION_INTERVIEW_REQUIRED", "DARK_MODE_HALTED"},
		},
		{
			name: "dark-factory-provenance-rejected",
			input: func() ReviewFixCycleInput {
				in := base("dark-factory-provenance-rejected")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-factory", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-factory", 1, "P1-factory")
				in.ExtensionGrant.DarkFactory = true
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "assumed-provenance-rejected",
			input: func() ReviewFixCycleInput {
				in := base("assumed-provenance-rejected")
				in.ReviewPass = 3
				in.FixCyclesCompleted = 2
				in.OpenP0P1 = 1
				in.Findings = []ReviewFixCycleFinding{finding("P1-assumed", "P1", &yes)}
				in.ExtensionGrant = grant(in, "grant-assumed", 1, "P1-assumed")
				in.ExtensionGrant.Provenance = "[ASSUMED]"
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 3, wantFixCycles: 2,
		},
		{
			name: "cycle-1-non-convergent-warning",
			input: func() ReviewFixCycleInput {
				in := base("cycle-1-non-convergent-warning")
				in.ReviewPass = 2
				in.FixCyclesCompleted = 1
				in.PreviousReviewPass = 1
				in.PreviousFixCyclesCompleted = 0
				in.PreviousOpenP0P1 = 1
				in.OpenP0P1 = 1
				in.PreviousFixDiffLines = 10
				in.FixDiffLines = 16
				in.Findings = []ReviewFixCycleFinding{finding("P1-grow", "P1", &yes)}
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 2, wantFixCycles: 1,
			wantWarnings: []string{"REVIEW_NON_CONVERGENT"},
		},
		{
			name: "cycle-1-shared-infra-blast-radius-trips",
			input: func() ReviewFixCycleInput {
				in := base("cycle-1-shared-infra-blast-radius-trips")
				in.ReviewPass = 2
				in.FixCyclesCompleted = 1
				in.PreviousReviewPass = 1
				in.PreviousFixCyclesCompleted = 0
				in.OpenP0P1 = 1
				in.FixPaths = []string{
					"internal/ops/shared.go",
					"internal/gates/copilot_review.go",
					"internal/session/recovery.go",
					"internal/deploy/release.go",
				}
				in.Findings = []ReviewFixCycleFinding{finding("P1-blast", "P1", &yes)}
				return in
			}(),
			wantStatus: "REMEDIATION_INTERVIEW_REQUIRED", wantReviewPass: 2, wantFixCycles: 1,
			wantSignals: []string{"BLAST_RADIUS_EXPANDED"}, wantExpansionPaths: []string{
				"internal/ops/shared.go",
				"internal/gates/copilot_review.go",
				"internal/session/recovery.go",
				"internal/deploy/release.go",
			},
		},
		{
			name: "cycle-1-non-shared-path-does-not-early-trip",
			input: func() ReviewFixCycleInput {
				in := base("cycle-1-non-shared-path-does-not-early-trip")
				in.ReviewPass = 2
				in.FixCyclesCompleted = 1
				in.PreviousReviewPass = 1
				in.PreviousFixCyclesCompleted = 0
				in.OpenP0P1 = 1
				in.FixPaths = []string{"docs/followup.md"}
				in.Findings = []ReviewFixCycleFinding{finding("P1-doc", "P1", &yes)}
				return in
			}(),
			wantStatus: "CONTINUE", wantReviewPass: 2, wantFixCycles: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertReviewFixCycleRed(t, tc.input, func(decision ReviewFixCycleDecision, err error) {
				if (err != nil) != tc.wantError {
					t.Fatalf("247.001-T:%s: error=%v, wantError=%v", tc.name, err, tc.wantError)
				}
				if decision.BudgetStatus != tc.wantStatus ||
					decision.ReviewPass != tc.wantReviewPass ||
					decision.FixCyclesCompleted != tc.wantFixCycles {
					t.Fatalf("247.001-T:%s: decision=%#v", tc.name, decision)
				}
				for _, want := range tc.wantWarnings {
					if !reviewGovStringSet(decision.Warnings)[want] {
						t.Fatalf("247.001-T:%s: warnings=%v missing %s", tc.name, decision.Warnings, want)
					}
				}
				for _, want := range tc.wantSignals {
					if !reviewGovStringSet(decision.Signals)[want] {
						t.Fatalf("247.001-T:%s: signals=%v missing %s", tc.name, decision.Signals, want)
					}
				}
				if decision.ExtensionsGrantedTotal != tc.wantExtensions ||
					decision.GrantApplied != tc.wantGrantApplied {
					t.Fatalf("247.001-T:%s: grant state=%#v", tc.name, decision)
				}
				if len(tc.wantAutoDeferred) > 0 &&
					!reviewGovStringsEqualSets(decision.AutoDeferredFindingIDs, tc.wantAutoDeferred) {
					t.Fatalf("247.001-T:%s: auto deferred=%v want %v", tc.name, decision.AutoDeferredFindingIDs, tc.wantAutoDeferred)
				}
				if len(tc.wantUnenumerated) > 0 &&
					!reviewGovStringsEqualSets(decision.UnenumeratedInScopeP0P1, tc.wantUnenumerated) {
					t.Fatalf("247.001-T:%s: unenumerated=%v want %v", tc.name, decision.UnenumeratedInScopeP0P1, tc.wantUnenumerated)
				}
				if len(tc.wantExpansionPaths) > 0 &&
					!reviewGovStringsEqualSets(decision.ExpansionPaths, tc.wantExpansionPaths) {
					t.Fatalf("247.001-T:%s: expansion paths=%v want %v", tc.name, decision.ExpansionPaths, tc.wantExpansionPaths)
				}
			})
		})
	}
}

func assertReviewFixCycleRed(t *testing.T, in ReviewFixCycleInput, verify func(ReviewFixCycleDecision, error)) {
	t.Helper()
	verify(EvaluateReviewFixCycleBudget(in))
}

func reviewGovStringsEqualSets(left, right []string) bool {
	l := reviewGovStringSet(left)
	r := reviewGovStringSet(right)
	if len(l) != len(r) {
		return false
	}
	for value := range l {
		if !r[value] {
			return false
		}
	}
	return true
}
