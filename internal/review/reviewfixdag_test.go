package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

func TestReviewExtensionAuditSerializesCrossShipmentWriters(t *testing.T) {
	workspace := t.TempDir()
	start := make(chan struct{})
	results := make(chan error, 2)
	decisions := []ReviewCycleBudgetDecision{
		{
			ShipmentID:     "254-S",
			SubjectID:      "247.002-T",
			HeadOID:        strings.Repeat("a", 40),
			ReviewPass:     3,
			BudgetStatus:   "CONTINUE",
			GrantApplied:   true,
			AppliedGrantID: "grant-254",
		},
		{
			ShipmentID:     "255-S",
			SubjectID:      "248.002-T",
			HeadOID:        strings.Repeat("b", 40),
			ReviewPass:     3,
			BudgetStatus:   "CONTINUE",
			GrantApplied:   true,
			AppliedGrantID: "grant-255",
		},
		{
			ShipmentID:     "256-S",
			SubjectID:      "249.002-T",
			HeadOID:        strings.Repeat("c", 40),
			ReviewPass:     3,
			BudgetStatus:   "CONTINUE",
			GrantApplied:   true,
			AppliedGrantID: "grant-256",
		},
	}
	for _, decision := range decisions {
		decision := decision
		go func() {
			<-start
			results <- writeReviewExtensionAudit(workspace, decision)
		}()
	}
	close(start)
	for range decisions {
		if err := <-results; err != nil {
			t.Fatalf("247.002-T:cross-shipment audit writer failed: %v", err)
		}
	}

	raw, err := os.ReadFile(filepath.Join(
		workspace,
		".gsd",
		"gates",
		"remediation-extension-audit.jsonl",
	))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.FieldsFunc(strings.TrimSpace(string(raw)), func(r rune) bool {
		return r == '\n'
	})
	if len(lines) != len(decisions) {
		t.Fatalf("247.002-T:cross-shipment audit lost a committed record: %q", raw)
	}
	for _, grantID := range []string{"grant-254", "grant-255", "grant-256"} {
		if !bytes.Contains(raw, []byte(grantID)) {
			t.Fatalf("247.002-T:cross-shipment audit missing %s: %q", grantID, raw)
		}
	}
}

func TestValidateReviewerVerdict(t *testing.T) {
	workspace, head := setupReviewerVerdictGitFixture(t, "internal/ops/reviewfixdag.go")
	expected := ReviewerExpectation{
		ReviewID:               "review-u2",
		SubjectID:              "246-F",
		CandidateHeadOrTreeOID: head,
		Persona:                "Correctness Reviewer",
		ReviewPass:             2,
		FixCyclesCompleted:     1,
		ScopeMode:              "delta",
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
		_, err = ValidateReviewerVerdict(context.Background(), workspace, validRaw, expected)
		if err == nil {
			t.Fatal("raw verdict array bypassed caller payload authentication")
		}
		envelope := authenticatedReviewerVerdictEnvelope(t, workspace, expected, validRaw)
		got, err = ValidateReviewerVerdict(context.Background(), workspace, envelope, expected)
	})
	if err != nil {
		t.Fatalf("%s: valid verdict rejected: %v", reviewVerdictMarker, err)
	}
	if !reflect.DeepEqual(got, []ReviewerVerdict{valid}) {
		t.Fatalf("%s: normalized verdict=%#v, want %#v", reviewVerdictMarker, got, []ReviewerVerdict{valid})
	}
	authenticated := authenticatedReviewerVerdictEnvelope(t, workspace, expected, validRaw)
	var synthetic ReviewerPayload
	if err := json.Unmarshal(authenticated, &synthetic); err != nil {
		t.Fatal(err)
	}
	synthetic.SourceFingerprint = strings.Repeat("c", 64)
	synthetic.ACK = "ACK:" + expected.ReviewID + ":" + synthetic.SourceFingerprint
	syntheticRaw, err := json.Marshal(synthetic)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateReviewerVerdict(context.Background(), workspace, syntheticRaw, expected); err == nil {
		t.Fatalf("%s: synthetic fingerprint and ACK envelope was admitted", reviewVerdictMarker)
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
			envelope := authenticatedReviewerVerdictEnvelope(t, workspace, expected, tc.raw)
			if _, err := ValidateReviewerVerdict(context.Background(), workspace, envelope, expected); err == nil {
				t.Fatalf("%s: accepted %s", reviewVerdictMarker, tc.name)
			}

		})
	}
}

func TestValidateReviewerVerdictRequiresAuthenticatedLeafEnvelope(t *testing.T) {
	workspace, head := setupReviewerVerdictGitFixture(t, "internal/ops/reviewfixdag.go")
	expected := ReviewerExpectation{
		ReviewID:               "review-u2",
		SubjectID:              "246-F",
		CandidateHeadOrTreeOID: head,
		Persona:                "Correctness Reviewer",
		ReviewPass:             2,
		FixCyclesCompleted:     1,
		ScopeMode:              "delta",
		AssignedRequiredPaths:  []string{"internal/ops/reviewfixdag.go"},
		AllowedScopePaths:      []string{"internal/ops/reviewfixdag.go"},
	}
	leaf := []byte(`[
		{"file":"internal/ops/reviewfixdag.go","line":17,"severity":"P1","c1_in_scope":true,"finding":"leaf blocker"}
	]`)
	if _, err := ValidateReviewerVerdict(context.Background(), workspace, leaf, expected); err == nil {
		t.Fatal("raw caller-bound leaf output was admitted")
	}
	if _, err := ValidateReviewerVerdict(context.Background(), workspace, []byte(`[]`), expected); err == nil {
		t.Fatal("raw empty leaf output was admitted as PASS")
	}

	envelope := authenticatedReviewerVerdictEnvelope(t, workspace, expected, leaf)
	verdicts, err := ValidateReviewerVerdict(context.Background(), workspace, envelope, expected)
	if err != nil {
		t.Fatalf("authenticated leaf rejected: %v", err)
	}
	if len(verdicts) != 1 || verdicts[0].Findings[0].C1InScope == nil || !*verdicts[0].Findings[0].C1InScope {
		t.Fatalf("leaf C1 scope was not preserved: %#v", verdicts)
	}

	envelope = authenticatedReviewerVerdictEnvelope(t, workspace, expected, []byte(`[]`))
	verdicts, err = ValidateReviewerVerdict(context.Background(), workspace, envelope, expected)
	if err != nil || len(verdicts) != 1 || verdicts[0].Verdict != "PASS" {
		t.Fatalf("authenticated empty leaf pass=%#v err=%v", verdicts, err)
	}
}

func TestValidateReviewerVerdictRejectsCallerMetadataMismatch(t *testing.T) {
	workspace, head := setupReviewerVerdictGitFixture(t, "internal/ops/reviewfixdag.go")
	expected := ReviewerExpectation{
		ReviewID:               "review-u2",
		SubjectID:              "246-F",
		CandidateHeadOrTreeOID: head,
		Persona:                "Correctness Reviewer",
		ReviewPass:             2,
		FixCyclesCompleted:     1,
		ScopeMode:              "delta",
		AssignedRequiredPaths:  []string{"internal/ops/reviewfixdag.go"},
		AllowedScopePaths:      []string{"internal/ops/reviewfixdag.go"},
	}
	valid := ReviewerVerdict{
		SchemaVersion:      ReviewFixDAGSchemaVersion,
		Persona:            expected.Persona,
		ReviewPass:         expected.ReviewPass,
		FixCyclesCompleted: expected.FixCyclesCompleted,
		ACKHeadSHA:         expected.CandidateHeadOrTreeOID,
		ScopeMode:          expected.ScopeMode,
		Verdict:            "PASS",
		Findings:           []ReviewerVerdictFinding{},
	}
	tests := []struct {
		name   string
		mutate func(*ReviewerVerdict)
	}{
		{"persona", func(verdict *ReviewerVerdict) { verdict.Persona = "Security Reviewer" }},
		{"review pass", func(verdict *ReviewerVerdict) { verdict.ReviewPass++ }},
		{"fix cycles completed", func(verdict *ReviewerVerdict) { verdict.FixCyclesCompleted++ }},
		{"scope mode", func(verdict *ReviewerVerdict) { verdict.ScopeMode = "full_branch" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			mismatched := valid
			tc.mutate(&mismatched)
			body, err := json.Marshal([]ReviewerVerdict{mismatched})
			if err != nil {
				t.Fatal(err)
			}
			envelope := authenticatedReviewerVerdictEnvelope(t, workspace, expected, body)
			if _, err := ValidateReviewerVerdict(context.Background(), workspace, envelope, expected); err == nil {
				t.Fatalf("accepted caller metadata mismatch for %s", tc.name)
			}
		})
	}

	t.Run("zero fix cycles completed", func(t *testing.T) {
		zeroExpected := expected
		zeroExpected.FixCyclesCompleted = 0
		verdict := valid
		verdict.FixCyclesCompleted = 1
		body, err := json.Marshal([]ReviewerVerdict{verdict})
		if err != nil {
			t.Fatal(err)
		}
		envelope := authenticatedReviewerVerdictEnvelope(t, workspace, zeroExpected, body)
		if _, err := ValidateReviewerVerdict(context.Background(), workspace, envelope, zeroExpected); err == nil {
			t.Fatal("accepted mismatch against populated zero fix_cycles_completed")
		}
	})
}

func TestValidateReviewerVerdictRejectsLegacyUnboundLeafCompatibility(t *testing.T) {
	leaf := []byte(`[
		{"file":"internal/ops/reviewfixdag.go","line":17,"severity":"P2","c1_in_scope":false,"finding":"leaf advisory"}
	]`)
	_, err := ValidateReviewerVerdict(context.Background(), t.TempDir(), leaf, ReviewerExpectation{
		ReviewID: "review-u2", SubjectID: "246-F", CandidateHeadOrTreeOID: strings.Repeat("a", 40),
		Persona: "Correctness Reviewer", ReviewPass: 1, ScopeMode: "delta",
		AllowedScopePaths: []string{"internal/ops/reviewfixdag.go"},
	})
	if err == nil {
		t.Fatal("legacy unbound leaf compatibility was admitted")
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
	workspace := t.TempDir()
	findings = bindReviewFixPlanReceipt(t, workspace, findings)
	var plan ReviewFixDAG
	var err error
	requireReviewFixDAGImplementation(t, reviewFixDAGMarker, func() {
		plan, err = PlanReviewFixes(findings, edges, 3, workspace)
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

func TestPlanReviewFixesRejectsOwnedSymlinkOutsideWorkspace(t *testing.T) {
	yes := true
	tests := []struct {
		name  string
		setup func(*testing.T, string, string) string
	}{
		{
			name: "directory",
			setup: func(t *testing.T, link, target string) string {
				t.Helper()
				if err := os.Symlink(target, link); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
				return "escape/new.go"
			},
		},
		{
			name: "file",
			setup: func(t *testing.T, link, target string) string {
				t.Helper()
				outsideFile := filepath.Join(target, "outside.go")
				if err := os.WriteFile(outsideFile, []byte("package outside\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outsideFile, link); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
				return "escape.go"
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			outside := t.TempDir()
			link := filepath.Join(workspace, map[string]string{"directory": "escape", "file": "escape.go"}[tc.name])
			ownedPath := tc.setup(t, link, outside)
			_, err := PlanReviewFixes([]ReviewFixFinding{{
				ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{ownedPath},
			}}, nil, 3, workspace)
			if err == nil {
				t.Fatal("owned path resolving outside the workspace was accepted")
			}
			if !strings.Contains(err.Error(), "resolves outside the workspace root") {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestPlanReviewFixesRejectsOwnedHardlinkAmbiguity(t *testing.T) {
	yes := true
	workspace := t.TempDir()
	owned := filepath.Join(workspace, "owned.go")
	if err := os.WriteFile(owned, []byte("package owned\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("outside alias", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "outside.go")
		if err := os.Link(owned, outside); err != nil {
			t.Skipf("hardlinks unavailable: %v", err)
		}
		_, err := PlanReviewFixes([]ReviewFixFinding{{
			ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"owned.go"},
		}}, nil, 3, workspace)
		if err == nil {
			t.Fatal("single owned regular file with an outside hardlink alias was accepted")
		}
	})

	t.Run("in-root alias overlap", func(t *testing.T) {
		alias := filepath.Join(workspace, "alias.go")
		if err := os.Link(owned, alias); err != nil {
			t.Skipf("hardlinks unavailable: %v", err)
		}
		_, err := PlanReviewFixes([]ReviewFixFinding{
			{ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"owned.go"}},
			{ID: "F-2", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"alias.go"}},
		}, nil, 3, workspace)
		if err == nil {
			t.Fatal("overlapping in-root hardlink aliases were accepted")
		}
	})

	t.Run("directory link count ignored", func(t *testing.T) {
		dir := filepath.Join(workspace, "owned-dir")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(workspace, "alias.go")); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		findings := bindReviewFixPlanReceipt(t, workspace, []ReviewFixFinding{{
			ID: "F-1", Severity: "P1", C1InScope: &yes, OwnedPaths: []string{"owned-dir"},
		}})
		_, err := PlanReviewFixes(findings, nil, 3, workspace)
		if err != nil {
			t.Fatalf("directory link count caused rejection: %v", err)
		}
	})
}

func TestPlanReviewFixesRejectsUnboundBlockingFinding(t *testing.T) {
	yes := true
	_, err := PlanReviewFixes([]ReviewFixFinding{{
		ID:         "F-1",
		Severity:   "P1",
		C1InScope:  &yes,
		OwnedPaths: []string{"internal/ops/reviewfixdag.go"},
	}}, nil, 3, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "CONTINUE budget identity is required") {
		t.Fatalf("unbound blocking planner input was accepted: %v", err)
	}
}

func TestPlanReviewFixesAcceptsReceiptBoundEmptyPlan(t *testing.T) {
	workspace := t.TempDir()
	receipt := ReviewCycleReceipt{
		SchemaVersion:       ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
	}
	input := ReviewFixCycleInput{
		ShipmentID:         receipt.ShipmentID,
		SubjectID:          receipt.SubjectID,
		HeadOID:            strings.Repeat("c", 40),
		AncestorHeadOID:    receipt.Cycle1HeadOID,
		ReviewPass:         1,
		FixCyclesCompleted: 0,
	}
	if _, err := AppendReviewCycleBudgetDecision(&receipt, input); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteReviewCycleReceipt(
		context.Background(),
		workspace,
		receipt.ShipmentID,
		receipt,
	); err != nil {
		t.Fatal(err)
	}

	plan, err := PlanReviewFixesWithBinding(
		nil,
		nil,
		3,
		ReviewFixPlanBinding{
			ShipmentID: receipt.ShipmentID,
			SubjectID:  receipt.SubjectID,
			HeadOID:    input.HeadOID,
			ReviewPass: input.ReviewPass,
		},
		workspace,
	)
	if err != nil {
		t.Fatalf("receipt-bound empty plan rejected: %v", err)
	}
	if len(plan.Waves) != 0 {
		t.Fatalf("receipt-bound empty plan contains waves: %#v", plan.Waves)
	}
}

func TestPlanReviewFixesAcceptsUnboundNonblockingPlan(t *testing.T) {
	yes := true
	plan, err := PlanReviewFixes([]ReviewFixFinding{{
		ID:         "P2-budget",
		Severity:   "P2",
		C1InScope:  &yes,
		OwnedPaths: []string{"internal/ops/reviewfixdag.go"},
	}}, nil, 3, t.TempDir())
	if err != nil {
		t.Fatalf("unbound nonblocking plan rejected: %v", err)
	}
	if len(plan.Waves) != 0 {
		t.Fatalf("nonblocking plan contains waves: %#v", plan.Waves)
	}
}

func TestPlanReviewFixesRejectsPartiallyBoundBlockingFinding(t *testing.T) {
	yes := true
	_, err := PlanReviewFixes([]ReviewFixFinding{
		{
			ID:         "F-1",
			Severity:   "P1",
			C1InScope:  &yes,
			OwnedPaths: []string{"internal/ops/a.go"},
			SubjectID:  "247.002-T",
			HeadOID:    strings.Repeat("c", 40),
			ReviewPass: 1,
		},
		{
			ID:         "F-2",
			Severity:   "P1",
			C1InScope:  &yes,
			OwnedPaths: []string{"internal/ops/b.go"},
			ShipmentID: "254-S",
			SubjectID:  "247.002-T",
			HeadOID:    strings.Repeat("c", 40),
			ReviewPass: 1,
		},
	}, nil, 3, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "identity is missing") {
		t.Fatalf("partially bound blocking planner input was accepted: %v", err)
	}
}

func bindReviewFixPlanReceipt(
	t *testing.T,
	workspace string,
	findings []ReviewFixFinding,
) []ReviewFixFinding {
	t.Helper()
	head := strings.Repeat("c", 40)
	receipt := ReviewCycleReceipt{
		SchemaVersion:       ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
	}
	input := ReviewFixCycleInput{
		ShipmentID:         receipt.ShipmentID,
		SubjectID:          receipt.SubjectID,
		HeadOID:            head,
		AncestorHeadOID:    receipt.Cycle1HeadOID,
		ReviewPass:         1,
		FixCyclesCompleted: 0,
	}
	bound := append([]ReviewFixFinding(nil), findings...)
	for index := range bound {
		bound[index].ShipmentID = receipt.ShipmentID
		bound[index].SubjectID = receipt.SubjectID
		bound[index].HeadOID = head
		bound[index].ReviewPass = 1
		severity := strings.ToUpper(strings.TrimSpace(bound[index].Severity))
		if severity == "P0" || severity == "P1" {
			input.OpenP0P1++
		}
		input.Findings = append(input.Findings, ReviewFixCycleFinding{
			ID:         bound[index].ID,
			Severity:   bound[index].Severity,
			C1InScope:  bound[index].C1InScope,
			OwnedPaths: bound[index].OwnedPaths,
		})
	}
	input.PreviousOpenP0P1 = 0
	if _, err := AppendReviewCycleBudgetDecision(&receipt, input); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteReviewCycleReceipt(context.Background(), workspace, receipt.ShipmentID, receipt); err != nil {
		t.Fatal(err)
	}
	return bound
}

func TestReviewCycleFindingDispositionsKeepAdvisoryFindingsInNotes(t *testing.T) {
	no := false
	input := ReviewFixCycleInput{Findings: []ReviewFixCycleFinding{
		{ID: "outside-p2", Severity: "P2", C1InScope: &no},
		{ID: "outside-p3", Severity: "p3", C1InScope: &no},
		{ID: "outside-p1", Severity: "p1", C1InScope: &no},
	}}
	want := map[string]string{
		"outside-p2": "ACCEPT_RESIDUAL", "outside-p3": "ACCEPT_RESIDUAL", "outside-p1": "DEFER_C2",
	}
	if got := reviewCycleFindingDispositions(input, ReviewFixCycleDecision{}); !reflect.DeepEqual(got, want) {
		t.Fatalf("finding dispositions = %v, want %v", got, want)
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

func setupReviewerVerdictGitFixture(t *testing.T, sourcePath string) (string, string) {
	t.Helper()
	root := t.TempDir()
	reviewGovTestRunGit(t, root, "init", "-q")
	reviewGovTestRunGit(t, root, "config", "user.email", "review@example.invalid")
	reviewGovTestRunGit(t, root, "config", "user.name", "Review Test")
	absolute := filepath.Join(root, filepath.FromSlash(sourcePath))
	if err := os.MkdirAll(filepath.Dir(absolute), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(absolute, []byte("package ops\n\nconst ReviewFixture = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reviewGovTestRunGit(t, root, "add", "--", sourcePath)
	reviewGovTestRunGit(t, root, "commit", "-q", "-m", "review fixture")
	return root, strings.TrimSpace(reviewGovTestRunGit(t, root, "rev-parse", "HEAD^{commit}"))
}

func authenticatedReviewerVerdictEnvelope(
	t *testing.T,
	workspace string,
	expected ReviewerExpectation,
	body []byte,
) []byte {
	t.Helper()
	paths := append([]string(nil), expected.AssignedRequiredPaths...)
	sources := make(map[string][]byte, len(paths))
	files := make([]ReviewerPayloadFile, 0, len(paths))
	for _, name := range paths {
		raw, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		sources[name] = raw
		files = append(files, ReviewerPayloadFile{Path: name, RawBytes: raw})
	}
	fingerprint, err := ReviewSourceFingerprint(paths, sources)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(ReviewerPayload{
		ReviewID:               expected.ReviewID,
		SubjectID:              expected.SubjectID,
		CandidateHeadOrTreeOID: expected.CandidateHeadOrTreeOID,
		ReadPaths:              paths,
		Files:                  files,
		LeafDepth:              1,
		SourceFingerprint:      fingerprint,
		ACK:                    "ACK:" + expected.ReviewID + ":" + fingerprint,
		Body:                   string(body),
	})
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
