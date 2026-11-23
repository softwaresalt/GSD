package ops

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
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
		ChangedFiles:           []string{"internal/ops/a.go", "internal/ops/b.go"},
		ChangedSincePriorCycle: []string{"internal/ops/a.go"},
		NeighborFiles:          []string{"internal/ops/b.go"},
		Personas:               []string{"correctness", "security", "maintainability"},
	})
	if err != nil || !coverage.Complete || len(coverage.CoveredPaths) != 2 {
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
