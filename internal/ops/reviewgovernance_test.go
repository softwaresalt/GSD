package ops

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestReviewGovernance(t *testing.T) {
	const marker = "240.003-T:TestReviewGovernance"
	root := t.TempDir()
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
		"work/checkpoints/current.json", "work/archive/checkpoints/current.json", "work/reconcile/row.json",
		".github/skill.md", "templates/a.tmpl", "schemas/a.json", ".gsd/config.yaml", "scripts/a.ps1",
		".githooks/pre-push", "cmd/gsd/main.go", "internal/ops/a.go",
	}
	for _, path := range behavioralPaths {
		if got := ClassifyReviewFindingTier(roots, ReviewFindingInput{Path: path, Severity: "P2"}); got != ReviewTierBehavioral {
			t.Fatalf("%s: %s classified %s, want behavioral", marker, path, got)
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

	coverage, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
		Adversarial: true, Cycle: 2, ModelRoutes: []string{"alpha", "beta", "gamma"},
		ChangedFiles:           []string{"internal/ops/a.go", "internal/ops/b.go"},
		ChangedSincePriorCycle: []string{"internal/ops/a.go"},
		NeighborFiles:          []string{"internal/ops/b.go"},
		Personas:               []string{"correctness", "security", "maintainability"},
	})
	if err != nil || !coverage.Complete || len(coverage.CoveredPaths) != 2 {
		t.Fatalf("%s: coverage matrix: %#v %v", marker, coverage, err)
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
	yield := ComputeFindingsYield([]ClassifiedFindingOutcome{{Outcome: "true_positive"}, {Outcome: "duplicate"}, {Outcome: "invalid_evidence"}})
	if yield.TruePositive != 1 || yield.Duplicate != 1 || yield.InvalidEvidence != 1 {
		t.Fatalf("%s: yield summary: %#v", marker, yield)
	}
}
