package ops

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	reviewVerdictMarker = "246.002-T:TestValidateReviewerVerdict"
	reviewFixDAGMarker  = "246.002-T:TestPlanReviewFixes"
	reviewReceiptMarker = "246.002-T:TestDurableReviewCycleReceipt"
)

var reviewFixDAGMarkers = []string{
	reviewVerdictMarker,
	reviewFixDAGMarker,
	reviewReceiptMarker,
}

func TestReviewFixDAGMarkersAreUnique(t *testing.T) {
	seen := make(map[string]bool, len(reviewFixDAGMarkers))
	for _, marker := range reviewFixDAGMarkers {
		if seen[marker] {
			t.Fatalf("246.002-T:TestReviewFixDAGMarkersAreUnique: duplicate marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestValidateReviewerVerdict(t *testing.T) {
	head := strings.Repeat("a", 40)
	expected := ReviewerExpectation{
		ReviewID:               "review-u2",
		SubjectID:              "246-F",
		CandidateHeadOrTreeOID: head,
		AssignedRequiredPaths:  []string{"internal/ops/reviewfixdag.go"},
		AllowedScopePaths:      []string{"internal/ops/reviewfixdag.go"},
	}
	yes := true
	valid := ReviewerVerdict{
		SchemaVersion:      ReviewFixDAGSchemaVersion,
		Persona:            "Correctness Reviewer",
		ReviewPass:         2,
		FixCyclesCompleted: 1,
		ACKHeadSHA:         head,
		ScopeMode:          "delta",
		Verdict:            "FAIL",
		Findings: []ReviewerVerdictFinding{{
			ID: "U2-1", Severity: "P1", File: "internal/ops/reviewfixdag.go",
			LineRange: "10-20", C1InScope: &yes, Summary: "strict contract gap",
			Remediation: "implement the strict validator",
		}},
	}
	validRaw, err := json.Marshal([]ReviewerVerdict{valid})
	if err != nil {
		t.Fatal(err)
	}

	var got []ReviewerVerdict
	requireReviewFixDAGImplementation(t, reviewVerdictMarker, func() {
		got, err = ValidateReviewerVerdict(validRaw, expected)
	})
	if err != nil {
		t.Fatalf("%s: valid verdict rejected: %v", reviewVerdictMarker, err)
	}
	if !reflect.DeepEqual(got, []ReviewerVerdict{valid}) {
		t.Fatalf("%s: normalized verdict=%#v, want %#v", reviewVerdictMarker, got, []ReviewerVerdict{valid})
	}

	envelopeRaw, err := json.Marshal(ReviewerPayload{
		ReviewID:               expected.ReviewID,
		SubjectID:              expected.SubjectID,
		CandidateHeadOrTreeOID: expected.CandidateHeadOrTreeOID,
		ReadPaths:              expected.AssignedRequiredPaths,
		LeafDepth:              1,
		Body:                   string(validRaw),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err = ValidateReviewerVerdict(envelopeRaw, expected); err != nil || len(got) != 1 {
		t.Fatalf("%s: caller-bound envelope rejected: %#v %v", reviewVerdictMarker, got, err)
	}

	missingScope := valid
	missingScope.Findings = append([]ReviewerVerdictFinding(nil), valid.Findings...)
	missingScope.Findings[0].C1InScope = nil
	invalid := []struct {
		name string
		raw  []byte
	}{
		{"invalid UTF-8", []byte{0xff}},
		{"missing required pointer", mustMarshalReviewVerdict(t, missingScope)},
		{"wrong head", []byte(strings.Replace(string(validRaw), head, strings.Repeat("b", 40), 1))},
		{"unknown field", []byte(strings.TrimSuffix(string(validRaw), "]") + `,{"unexpected":true}]`)},
		{"invalid scope", []byte(strings.Replace(string(validRaw), `"delta"`, `"branch"`, 1))},
		{"invalid finding severity", []byte(strings.Replace(string(validRaw), `"P1"`, `"P4"`, 1))},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ValidateReviewerVerdict(tc.raw, expected); err == nil {
				t.Fatalf("%s: accepted %s", reviewVerdictMarker, tc.name)
			}

			leaf := []byte(`[
				{"file":"internal/ops/reviewfixdag.go","line":17,"severity":"P1","autofix_class":"safe_auto","category":"correctness","finding":"leaf blocker"}
			]`)
			leafVerdicts, err := ValidateReviewerVerdict(leaf, ReviewerExpectation{
				ReviewID:               expected.ReviewID,
				SubjectID:              expected.SubjectID,
				CandidateHeadOrTreeOID: head,
				Persona:                "Correctness Reviewer",
				ReviewPass:             2,
				FixCyclesCompleted:     1,
				ScopeMode:              "delta",
				AllowedScopePaths:      expected.AllowedScopePaths,
			})
			if err != nil || len(leafVerdicts) != 1 || leafVerdicts[0].Verdict != "FAIL" ||
				leafVerdicts[0].Findings[0].Summary != "leaf blocker" ||
				leafVerdicts[0].Findings[0].Severity != "P1" {
				t.Fatalf("%s: adversarial leaf output rejected: %#v %v", reviewVerdictMarker, leafVerdicts, err)
			}
		})
	}
}

func TestPlanReviewFixes(t *testing.T) {
	yes := true
	findings := []ReviewFixFinding{
		{ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"internal/ops/a.go", "internal/ops/a_test.go"}},
		{ID: "F-2", Severity: "P0", C1InScope: &yes, OwnedPaths: []string{"internal/ops/b.go"}},
		{ID: "F-3", Severity: "P2", C1InScope: &yes, OwnedPaths: []string{"docs/followup.md"}},
	}
	edges := []ImpactEdge{{From: "internal/ops/b.go", To: "internal/ops/a.go", Kind: "imports"}}
	var plan ReviewFixDAG
	var err error
	requireReviewFixDAGImplementation(t, reviewFixDAGMarker, func() {
		plan, err = PlanReviewFixes(findings, edges, 3)
	})
	if err != nil {
		t.Fatalf("%s: plan rejected: %v", reviewFixDAGMarker, err)
	}
	if plan.SchemaVersion != ReviewFixDAGSchemaVersion || plan.MaxWorkers != 3 {
		t.Fatalf("%s: invalid plan metadata: %#v", reviewFixDAGMarker, plan)
	}
	if len(plan.Waves) != 2 || len(plan.Waves[0].Nodes) != 1 || len(plan.Waves[1].Nodes) != 1 {
		t.Fatalf("%s: import dependency was not serialized: %#v", reviewFixDAGMarker, plan)
	}
	for _, wave := range plan.Waves {
		seen := map[string]bool{}
		for _, node := range wave.Nodes {
			for _, path := range node.OwnedPaths {
				canonical := filepath.ToSlash(filepath.Clean(filepath.FromSlash(path)))
				if seen[canonical] {
					t.Fatalf("%s: overlapping write %q in wave %d", reviewFixDAGMarker, canonical, wave.Index)
				}
				seen[canonical] = true
			}
		}
	}

	noScope := append([]ReviewFixFinding(nil), findings...)
	noScope[0].C1InScope = nil
	noWrites := append([]ReviewFixFinding(nil), findings...)
	noWrites[0].OwnedPaths = nil
	if _, err := PlanReviewFixes(noScope, nil, 3); err == nil {
		t.Fatalf("%s: missing c1_in_scope accepted", reviewFixDAGMarker)
	}
	if _, err := PlanReviewFixes(noWrites, nil, 3); err == nil {
		t.Fatalf("%s: incomplete owned paths accepted", reviewFixDAGMarker)
	}
	if _, err := PlanReviewFixes(findings, nil, 4); err == nil {
		t.Fatalf("%s: maxWorkers > 3 accepted", reviewFixDAGMarker)
	}
	overlap := []ReviewFixFinding{
		{ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"internal/ops/shared.go"}},
		{ID: "F-2", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"internal/ops/./shared.go"}},
	}
	if _, err := PlanReviewFixes(overlap, nil, 3); err == nil {
		t.Fatalf("%s: path alias overlap was accepted", reviewFixDAGMarker)
	}
	ancestor := []ReviewFixFinding{
		{ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"internal/ops"}},
		{ID: "F-2", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"internal/ops/child.go"}},
	}
	if _, err := PlanReviewFixes(ancestor, nil, 3); err == nil {
		t.Fatalf("%s: ancestor/descendant overlap was accepted", reviewFixDAGMarker)
	}
	caseAlias := []ReviewFixFinding{
		{ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"internal/ops/Case.go"}},
		{ID: "F-2", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"internal/ops/case.go"}},
	}
	if _, err := PlanReviewFixes(caseAlias, nil, 3); err == nil {
		t.Fatalf("%s: case-folded overlap was accepted", reviewFixDAGMarker)
	}
	root := t.TempDir()
	real := filepath.Join(root, "real.go")
	link := filepath.Join(root, "alias.go")
	if err := os.WriteFile(real, []byte("package x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err == nil {
		physicalAlias := []ReviewFixFinding{
			{ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"real.go"}},
			{ID: "F-2", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"alias.go"}},
		}
		if _, err := PlanReviewFixes(physicalAlias, nil, 3, root); err == nil {
			t.Fatalf("%s: symlink alias overlap was accepted", reviewFixDAGMarker)
		}
	}
	realDir := filepath.Join(root, "real-dir")
	aliasDir := filepath.Join(root, "alias-dir")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, aliasDir); err == nil {
		directoryAlias := []ReviewFixFinding{
			{ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"real-dir/new.go"}},
			{ID: "F-2", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"alias-dir/new.go"}},
		}
		if _, err := PlanReviewFixes(directoryAlias, nil, 3, root); err == nil {
			t.Fatalf("%s: symlinked-directory alias overlap was accepted", reviewFixDAGMarker)
		}
	}
}

func TestDurableReviewCycleReceipt(t *testing.T) {
	root := t.TempDir()
	head := strings.Repeat("c", 40)
	receipt := ReviewCycleReceipt{
		SchemaVersion:       ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "253-S",
		SubjectID:           "246-F",
		BaseOID:             strings.Repeat("b", 40),
		Cycle1HeadOID:       head,
		DistinctModelRoutes: 3,
		Attestations: []ReviewCycleAttestation{{
			Persona: "Correctness Reviewer", ReviewPass: 1, HeadOID: head,
			Verdict: "PASS", ChangedFiles: []string{"internal/ops/reviewfixdag.go"},
		}},
	}
	var receiptPath string
	var err error
	requireReviewFixDAGImplementation(t, reviewReceiptMarker, func() {
		receiptPath, err = WriteReviewCycleReceipt(context.Background(), root, receipt.ShipmentID, receipt)
	})
	if err != nil {
		t.Fatalf("%s: write receipt: %v", reviewReceiptMarker, err)
	}
	wantPath := filepath.Join(root, ".gsd", "runtime", "receipts", "review", "253-S.json")
	if filepath.Clean(receiptPath) != filepath.Clean(wantPath) {
		t.Fatalf("%s: receipt path=%q, want %q", reviewReceiptMarker, receiptPath, wantPath)
	}
	loaded, err := ReadReviewCycleReceipt(context.Background(), root, "253-S")
	if err != nil {
		t.Fatalf("%s: read receipt: %v", reviewReceiptMarker, err)
	}
	if !reflect.DeepEqual(loaded, receipt) {
		t.Fatalf("%s: receipt round trip=%#v, want %#v", reviewReceiptMarker, loaded, receipt)
	}
	receiptWithEmpty := receipt
	receiptWithEmpty.FixCommits = []string{}
	receiptWithEmpty.Attestations = []ReviewCycleAttestation{}
	receiptWithEmpty.RequiredPersonas = []string{}
	receiptNil := receipt
	receiptNil.FixCommits = nil
	receiptNil.Attestations = nil
	receiptNil.RequiredPersonas = nil
	if err := validateReviewCycleReceiptContinuity(receiptNil, receiptWithEmpty); err != nil {
		t.Fatalf("%s: nil/empty prefixes disagree: %v", reviewReceiptMarker, err)
	}
	raw, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(raw) {
		t.Fatalf("%s: durable receipt is not strict JSON", reviewReceiptMarker)
	}

	proof := &ReviewCycle1Proof{
		SubjectID: receipt.SubjectID, BaseOID: receipt.BaseOID, Cycle1HeadOID: head,
		CandidateHeadOID: strings.Repeat("d", 40), DistinctModelRoutes: 3,
		Verdict: "PASS", Cycle1IsAncestor: true,
	}
	routes := []ReviewModelRoute{
		{RouteID: "alpha", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
		{RouteID: "beta", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
	}
	coverage, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
		Adversarial: true, Cycle: 2,
		CallerAuthorityModelRoutes:   routes,
		CallerAuthorityCycle1Proof:   proof,
		CallerAuthoritySubjectID:     receipt.SubjectID,
		CallerAuthorityCandidateHead: proof.CandidateHeadOID,
		ChangedFiles:                 []string{"internal/ops/reviewfixdag.go", "internal/ops/reviewfixdag_test.go"},
		ChangedSincePriorCycle:       []string{"internal/ops/reviewfixdag.go"},
		NeighborFiles:                []string{"internal/ops/reviewfixdag_test.go"},
		Personas:                     []string{"Correctness Reviewer", "rubber-duck", "Security Reviewer"},
	})
	if err != nil {
		t.Fatalf("%s: valid cycle-2 proof rejected: %v", reviewReceiptMarker, err)
	}
	if !coverage.Complete || len(coverage.Assignments) < len(routes) {
		t.Fatalf("%s: incomplete coverage=%#v", reviewReceiptMarker, coverage)
	}
	assigned := make(map[string]bool)
	for _, assignment := range coverage.Assignments {
		assigned[assignment.Persona] = true
	}
	for _, persona := range []string{"Correctness Reviewer", "rubber-duck", "Security Reviewer"} {
		if !assigned[persona] {
			t.Fatalf("%s: persona %q omitted from %#v", reviewReceiptMarker, persona, coverage.Assignments)
		}
	}

	foreign := *proof
	foreign.SubjectID = "different-subject"
	if _, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
		Adversarial: true, Cycle: 2, CallerAuthorityModelRoutes: routes,
		CallerAuthorityCycle1Proof:   &foreign,
		CallerAuthoritySubjectID:     receipt.SubjectID,
		CallerAuthorityCandidateHead: proof.CandidateHeadOID,
		ChangedFiles:                 []string{"internal/ops/reviewfixdag.go"},
		ChangedSincePriorCycle:       []string{"internal/ops/reviewfixdag.go"},
		Personas:                     []string{"Correctness Reviewer", "rubber-duck"},
	}); err == nil {
		t.Fatalf("%s: foreign cycle-1 proof admitted", reviewReceiptMarker)
	}

	docsCoverage, err := BuildReviewCoverageMatrix(ReviewCoverageRequest{
		Adversarial: true, Cycle: 1,
		CallerAuthorityDocsOnlyTierB: true,
		CallerAuthorityModelRoutes:   routes,
		ChangedFiles:                 []string{"docs/guide.md"},
		Personas:                     []string{"Evidence Consistency Reviewer", "rubber-duck"},
	})
	if err != nil || len(docsCoverage.Assignments) != 2 {
		t.Fatalf("%s: docs-only Tier B route rejected: %#v %v", reviewReceiptMarker, docsCoverage, err)
	}

	spoofed := []byte(`{"adversarial":true,"cycle":2,"CallerAuthorityCycle1Proof":{},"CallerAuthorityDocsOnlyTierB":true,"CallerAuthoritySubjectID":"forged","CallerAuthorityCandidateHead":"forged"}`)
	var decoded ReviewCoverageRequest
	if err := json.Unmarshal(spoofed, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.CallerAuthorityCycle1Proof != nil || decoded.CallerAuthorityDocsOnlyTierB ||
		decoded.CallerAuthoritySubjectID != "" || decoded.CallerAuthorityCandidateHead != "" {
		t.Fatalf("%s: JSON supplied caller-authority downgrade was accepted", reviewReceiptMarker)
	}
}

func mustMarshalReviewVerdict(t *testing.T, verdict ReviewerVerdict) []byte {
	t.Helper()
	raw, err := json.Marshal([]ReviewerVerdict{verdict})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func requireReviewFixDAGImplementation(t *testing.T, marker string, fn func()) {
	t.Helper()
	defer func() {
		if recovered := recover(); recovered != nil {
			got, ok := recovered.(string)
			if !ok || got != marker {
				t.Fatalf("%s: unexpected production RED marker %v", marker, recovered)
			}
			t.Fatalf("%s: production RED stub reached", marker)
		}
	}()
	fn()
}
