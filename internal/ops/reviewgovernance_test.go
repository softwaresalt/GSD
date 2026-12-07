package ops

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
	t.Setenv("GSD_OPS_EXEC_HELPER", "1")
	t.Setenv("GSD_OPS_EXEC_GIT_NOT_REPOSITORY", "1")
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
