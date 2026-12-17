package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/review"
)

const (
	reviewPreparePacketMarker = "246.004-T:TestReviewPreparePacketCommand"
	reviewValidateMarker      = "246.004-T:TestReviewValidateVerdictCommand"
	reviewRecordCycleMarker   = "246.004-T:TestReviewRecordCycleCommand"
	reviewPlanFixesMarker     = "246.004-T:TestReviewPlanFixesCommand"
	reviewCycle2ProofMarker   = "246.004-T:TestReviewCycle2LoadsAuthenticatedProof"
	reviewDocsOnlyMarker      = "246.004-T:TestReviewDocsOnlyTierBDerivesFromCommittedTree"
)

var reviewCLIRosterMarkers = []string{
	reviewPreparePacketMarker,
	reviewValidateMarker,
	reviewRecordCycleMarker,
	reviewPlanFixesMarker,
	reviewCycle2ProofMarker,
	reviewDocsOnlyMarker,
}

func TestReviewCLIRosterMarkersAreUnique(t *testing.T) {
	seen := make(map[string]bool, len(reviewCLIRosterMarkers))
	for _, marker := range reviewCLIRosterMarkers {
		if seen[marker] {
			t.Fatalf("246.004-T:TestReviewCLIRosterMarkersAreUnique: duplicate marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestReviewCommandFormatContract(t *testing.T) {
	const marker = "246.004-T:TestReviewCommandFormatContract"
	for _, required := range []string{
		"--persona <name>",
		"--review-pass <n>",
		"--fix-cycles-completed <n>",
		"--scope-mode <mode>",
	} {
		if !strings.Contains(ReviewUsage, required) {
			t.Fatalf("%s: ReviewUsage omits mandatory %s", marker, required)
		}
	}
	for _, format := range []string{"toon", "json", "text"} {
		values, _, err := parseReviewOptions([]string{"--format", format})
		if err != nil {
			t.Fatalf("%s: parse format %s: %v", marker, format, err)
		}
		if got := reviewFormat(values); got != format {
			t.Fatalf("%s: format=%q, want %q", marker, got, format)
		}
		if !strings.Contains(ReviewUsage, "--format toon|json|text") {
			t.Fatalf("%s: ReviewUsage omits format contract", marker)
		}
	}
}

func TestReviewPreparePacketCommand(t *testing.T) {
	workspace := t.TempDir()
	mustReviewWorkflowGit(t, workspace, "init", "-q")
	mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "base.go"), []byte("package cli\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base")
	base := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "base.go"), []byte("package cli\n\nconst prepared = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "head")
	head := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	var rc int
	requireReviewCLIImplementation(t, reviewPreparePacketMarker, func() {
		var stdout, stderr strings.Builder
		rc = runReview([]string{
			"prepare-packet",
			"--base", base,
			"--head", head,
			"--review-pass", "1",
			"--workspace", workspace,
			"--format", "json",
		}, &stdout, &stderr)
	})
	if rc != 0 {
		t.Fatalf("%s: rc=%d", reviewPreparePacketMarker, rc)
	}
}

func TestReviewValidateVerdictCommand(t *testing.T) {
	workspace := t.TempDir()
	const sourcePath = "internal/cli/review_cmd.go"
	mustReviewWorkflowGit(t, workspace, "init", "-q")
	mustReviewWorkflowGit(t, workspace, "config", "user.email", "review@example.invalid")
	mustReviewWorkflowGit(t, workspace, "config", "user.name", "Review Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "cli"), 0o755); err != nil {
		t.Fatal(err)
	}
	source := []byte("package cli\n\nconst ReviewCLIConstraint = true\n")
	if err := os.WriteFile(filepath.Join(workspace, filepath.FromSlash(sourcePath)), source, 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", "--", sourcePath)
	mustReviewWorkflowGit(t, workspace, "commit", "-q", "-m", "review fixture")
	head := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD^{commit}")
	input := `[{` +
		`"schema_version":"1.0.0","persona":"Correctness Reviewer","review_pass":2,` +
		`"fix_cycles_completed":0,"ack_head_sha":"` + head + `",` +
		`"scope_mode":"full_branch","verdict":"PASS","findings":[]}]`
	fingerprint, err := review.ReviewSourceFingerprint([]string{sourcePath}, map[string][]byte{sourcePath: source})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(review.ReviewerPayload{
		ReviewID: "review-u4", SubjectID: "246-F", CandidateHeadOrTreeOID: head,
		ReadPaths: []string{sourcePath},
		Files:     []review.ReviewerPayloadFile{{Path: sourcePath, RawBytes: source}},
		LeafDepth: 1, SourceFingerprint: fingerprint,
		ACK: "ACK:review-u4:" + fingerprint, Body: input,
	})
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "verdict.json", string(payload))
	var rc int
	requireReviewCLIImplementation(t, reviewValidateMarker, func() {
		var stdout, stderr strings.Builder
		rc = runReview([]string{
			"validate-verdict",
			"--input-json", "verdict.json",
			"--review-id", "review-u4",
			"--subject", "246-F",
			"--candidate-head", head,
			"--persona", "Correctness Reviewer",
			"--review-pass", "2",
			"--fix-cycles-completed", "0",
			"--scope-mode", "full_branch",
			"--assigned-paths", sourcePath,
			"--allowed-paths", sourcePath + ",internal/cli/review_cmd_test.go",
			"--workspace", workspace,
			"--format", "toon",
		}, &stdout, &stderr)
	})
	if rc != 0 {
		t.Fatalf("%s: rc=%d", reviewValidateMarker, rc)
	}
}

func TestReviewValidateVerdictCommandRequiresAuthorityMetadata(t *testing.T) {
	base := []string{
		"validate-verdict",
		"--input-json", "verdict.json",
		"--review-id", "review-u4",
		"--subject", "246-F",
		"--candidate-head", strings.Repeat("a", 40),
		"--persona", "Correctness Reviewer",
		"--review-pass", "1",
		"--fix-cycles-completed", "0",
		"--scope-mode", "delta",
	}
	for _, omitted := range []string{
		"--persona",
		"--review-pass",
		"--fix-cycles-completed",
		"--scope-mode",
	} {
		t.Run(omitted, func(t *testing.T) {
			args := append([]string(nil), base...)
			for index, arg := range args {
				if arg == omitted {
					args = append(args[:index], args[index+2:]...)
					break
				}
			}
			var stdout, stderr strings.Builder
			if rc := runReview(args, &stdout, &stderr); rc != 2 {
				t.Fatalf("omitted %s rc=%d stderr=%q", omitted, rc, stderr.String())
			}
		})
	}
}

func TestReviewRecordCycleCommand(t *testing.T) {
	workspace := t.TempDir()
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "253-S",
		SubjectID:           "246-F",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "receipt.json", string(raw))
	var rc int
	requireReviewCLIImplementation(t, reviewRecordCycleMarker, func() {
		var stdout, stderr strings.Builder
		rc = runReview([]string{
			"record-cycle",
			"--shipment", "253-S",
			"--input-json", "receipt.json",
			"--workspace", workspace,
			"--format", "text",
		}, &stdout, &stderr)
	})
	if rc != 0 {
		t.Fatalf("%s: rc=%d", reviewRecordCycleMarker, rc)
	}
}

func TestReviewRecordCycleWritesCONTINUEAndPlannerGates(t *testing.T) {
	workspace := t.TempDir()
	yes := true
	head := strings.Repeat("c", 40)
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
		BudgetInput: &review.ReviewFixCycleInput{
			ShipmentID:         "254-S",
			SubjectID:          "247.002-T",
			HeadOID:            head,
			AncestorHeadOID:    strings.Repeat("b", 40),
			ReviewPass:         1,
			FixCyclesCompleted: 0,
			OpenP0P1:           1,
			OwnedPaths: []string{
				"internal/ops/reviewfixdag.go",
			},
			BranchDiffPaths: []string{"internal/ops/reviewfixdag.go"},
			Findings: []review.ReviewFixCycleFinding{{
				ID:                     "P1-budget",
				Severity:               "P1",
				C1InScope:              &yes,
				Path:                   "internal/ops/reviewfixdag.go",
				BehavioralOrTestImpact: true,
			}},
		},
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "receipt.json", string(raw))

	var stdout, stderr strings.Builder
	if rc := runReview([]string{
		"record-cycle",
		"--shipment", "254-S",
		"--input-json", "receipt.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc != 0 {
		t.Fatalf("247.002-T:record-cycle rc=%d stderr=%q", rc, stderr.String())
	}

	fixInput := struct {
		ShipmentID string                    `json:"shipment_id"`
		SubjectID  string                    `json:"subject_id"`
		HeadOID    string                    `json:"head_oid"`
		ReviewPass int                       `json:"review_pass"`
		Findings   []review.ReviewFixFinding `json:"findings"`
	}{
		ShipmentID: "254-S",
		SubjectID:  "247.002-T",
		HeadOID:    head,
		ReviewPass: 1,
		Findings: []review.ReviewFixFinding{{
			ID:         "P1-budget",
			Severity:   "P1",
			C1InScope:  &yes,
			OwnedPaths: []string{"internal/ops/reviewfixdag.go"},
		}},
	}
	raw, err = json.Marshal(fixInput)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "fixes.json", string(raw))
	stdout.Reset()
	stderr.Reset()
	if rc := runReview([]string{
		"plan-fixes",
		"--input-json", "fixes.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc != 0 {
		t.Fatalf("247.002-T:matching planner gate rc=%d stderr=%q", rc, stderr.String())
	}

	for _, tc := range []struct {
		name     string
		findings []review.ReviewFixFinding
	}{
		{name: "empty", findings: nil},
		{
			name: "only nonblocking",
			findings: []review.ReviewFixFinding{{
				ID:         "P2-budget",
				Severity:   "P2",
				C1InScope:  &yes,
				OwnedPaths: []string{"internal/ops/reviewfixdag.go"},
			}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			omitted := fixInput
			omitted.Findings = tc.findings
			raw, err := json.Marshal(omitted)
			if err != nil {
				t.Fatal(err)
			}
			writeReviewCLIInput(t, workspace, "omitted-fixes.json", string(raw))
			stdout.Reset()
			stderr.Reset()
			if rc := runReview([]string{
				"plan-fixes",
				"--input-json", "omitted-fixes.json",
				"--workspace", workspace,
				"--format", "json",
			}, &stdout, &stderr); rc == 0 {
				t.Fatal("planner accepted a plan that omitted CONTINUE blocking findings")
			}
			if !strings.Contains(stderr.String(), "do not exactly match") {
				t.Fatalf("planner did not validate the bound CONTINUE finding set: %q", stderr.String())
			}
		})
	}

	wrongPaths := fixInput
	wrongPaths.Findings = append([]review.ReviewFixFinding(nil), fixInput.Findings...)
	wrongPaths.Findings[0].OwnedPaths = []string{"internal/cli/review_cmd.go"}
	raw, err = json.Marshal(wrongPaths)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "wrong-paths.json", string(raw))
	stdout.Reset()
	stderr.Reset()
	if rc := runReview([]string{
		"plan-fixes",
		"--input-json", "wrong-paths.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc == 0 {
		t.Fatal("247.002-T:planner accepted CONTINUE with mismatched owned paths")
	}

	wrongID := fixInput
	wrongID.Findings = append([]review.ReviewFixFinding(nil), fixInput.Findings...)
	wrongID.Findings[0].ID = "P1-substituted"
	raw, err = json.Marshal(wrongID)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "wrong-id.json", string(raw))
	stdout.Reset()
	stderr.Reset()
	if rc := runReview([]string{
		"plan-fixes",
		"--input-json", "wrong-id.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc == 0 {
		t.Fatal("247.002-T:planner accepted CONTINUE with a substituted finding ID")
	}

	fixInput.HeadOID = strings.Repeat("d", 40)
	raw, err = json.Marshal(fixInput)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "stale-fixes.json", string(raw))
	stdout.Reset()
	stderr.Reset()
	if rc := runReview([]string{
		"plan-fixes",
		"--input-json", "stale-fixes.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc == 0 {
		t.Fatal("247.002-T:stale planner gate unexpectedly passed")
	}
}

func TestReviewRecordCycleExtensionGrantAudit(t *testing.T) {
	workspace := t.TempDir()
	yes := true
	head := strings.Repeat("c", 40)
	grantPath := filepath.Join(".gsd", "runtime", "receipts", "review", "254-S-extension-grant.json")
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
		BudgetInput: &review.ReviewFixCycleInput{
			ShipmentID:         "254-S",
			SubjectID:          "247.002-T",
			HeadOID:            head,
			AncestorHeadOID:    strings.Repeat("b", 40),
			ReviewPass:         3,
			FixCyclesCompleted: 2,
			OpenP0P1:           1,
			OwnedPaths:         []string{"internal/ops/reviewfixdag.go"},
			BranchDiffPaths:    []string{"internal/ops/reviewfixdag.go"},
			Findings: []review.ReviewFixCycleFinding{{
				ID:        "P1-extension",
				Severity:  "P1",
				C1InScope: &yes,
				Path:      "internal/ops/reviewfixdag.go",
			}},
		},
	}
	grant := review.ReviewFixCycleExtensionGrant{
		GrantID:               "grant-247.002-1",
		ShipmentID:            "254-S",
		SubjectID:             "247.002-T",
		HeadOID:               head,
		AncestorHeadOID:       strings.Repeat("b", 40),
		ReviewPass:            3,
		CycleExtensionGranted: 1,
		FixInScopeIDs:         []string{"P1-extension"},
		OwnedPaths:            []string{"internal/ops/reviewfixdag.go"},
		Provenance:            "operator",
	}
	grantRaw, err := json.Marshal(grant)
	if err != nil {
		t.Fatal(err)
	}
	grantAbs := filepath.Join(workspace, grantPath)
	if err := os.MkdirAll(filepath.Dir(grantAbs), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(grantAbs, grantRaw, 0o600); err != nil {
		t.Fatal(err)
	}
	receiptRaw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "receipt.json", string(receiptRaw))

	var stdout, stderr strings.Builder
	if rc := runReview([]string{
		"record-cycle",
		"--shipment", "254-S",
		"--input-json", "receipt.json",
		"--extension-grant-file", grantPath,
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc != 0 {
		t.Fatalf("247.002-T:extension grant rc=%d stderr=%q", rc, stderr.String())
	}
	stored, err := review.ReadReviewCycleReceipt(context.Background(), workspace, "254-S")
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.BudgetDecisions) != 1 ||
		stored.BudgetDecisions[0].BudgetStatus != "CONTINUE" ||
		!stored.BudgetDecisions[0].GrantApplied ||
		stored.BudgetDecisions[0].FindingDispositions["P1-extension"] != "GRANT_EXTENSION" {
		t.Fatalf("247.002-T:unexpected extension decision: %#v", stored.BudgetDecisions)
	}
	auditRaw, err := os.ReadFile(filepath.Join(workspace, ".gsd", "gates", "remediation-extension-audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(auditRaw, []byte(`"grant_applied":true`)) ||
		!bytes.Contains(auditRaw, []byte(`"applied_grant_id":"grant-247.002-1"`)) {
		t.Fatalf("247.002-T:audit record missing grant evidence: %s", auditRaw)
	}
	planInput := struct {
		ShipmentID string                    `json:"shipment_id"`
		SubjectID  string                    `json:"subject_id"`
		HeadOID    string                    `json:"head_oid"`
		ReviewPass int                       `json:"review_pass"`
		Findings   []review.ReviewFixFinding `json:"findings"`
	}{
		ShipmentID: "254-S",
		SubjectID:  "247.002-T",
		HeadOID:    head,
		ReviewPass: 3,
		Findings: []review.ReviewFixFinding{{
			ID:         "P1-extension",
			Severity:   "P1",
			C1InScope:  &yes,
			OwnedPaths: []string{"internal/ops/reviewfixdag.go"},
		}},
	}
	planRaw, err := json.Marshal(planInput)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "fixes.json", string(planRaw))
	stdout.Reset()
	stderr.Reset()
	if rc := runReview([]string{
		"plan-fixes",
		"--input-json", "fixes.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc != 0 {
		t.Fatalf("247.002-T:audited extension planner gate rc=%d stderr=%q", rc, stderr.String())
	}
	if err := os.Remove(filepath.Join(workspace, ".gsd", "gates", "remediation-extension-audit.jsonl")); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if rc := runReview([]string{
		"plan-fixes",
		"--input-json", "fixes.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc == 0 {
		t.Fatal("247.002-T:planner accepted grant-backed CONTINUE without audit evidence")
	}
}

func TestReviewRecordCycleRejectsInlineExtensionGrant(t *testing.T) {
	workspace := t.TempDir()
	yes := true
	head := strings.Repeat("c", 40)
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
		BudgetInput: &review.ReviewFixCycleInput{
			ShipmentID:         "254-S",
			SubjectID:          "247.002-T",
			HeadOID:            head,
			AncestorHeadOID:    strings.Repeat("b", 40),
			ReviewPass:         3,
			FixCyclesCompleted: 2,
			OpenP0P1:           1,
			OwnedPaths:         []string{"internal/ops/reviewfixdag.go"},
			BranchDiffPaths:    []string{"internal/ops/reviewfixdag.go"},
			Findings: []review.ReviewFixCycleFinding{{
				ID:        "P1-inline",
				Severity:  "P1",
				C1InScope: &yes,
				Path:      "internal/ops/reviewfixdag.go",
			}},
			ExtensionGrant: &review.ReviewFixCycleExtensionGrant{
				GrantID: "inline-grant",
			},
		},
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	caseVariant := bytes.Replace(
		raw,
		[]byte(`"extension_grant":`),
		[]byte(`"Extension_Grant":`),
		1,
	)
	if bytes.Equal(caseVariant, raw) {
		t.Fatal("failed to construct case-variant extension grant input")
	}
	receipt.BudgetInput.ExtensionGrant = nil
	withoutGrant, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	nullGrant := bytes.Replace(
		withoutGrant,
		[]byte(`"budget_input":{`),
		[]byte(`"budget_input":{"extension_grant":null,`),
		1,
	)
	if bytes.Equal(nullGrant, withoutGrant) {
		t.Fatal("failed to construct explicit null extension grant input")
	}

	for _, tc := range []struct {
		name  string
		input []byte
	}{
		{name: "standard key", input: raw},
		{name: "case variant", input: caseVariant},
		{name: "explicit null", input: nullGrant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeReviewCLIInput(t, workspace, "receipt.json", string(tc.input))
			var stdout, stderr strings.Builder
			if rc := runReview([]string{
				"record-cycle",
				"--shipment", "254-S",
				"--input-json", "receipt.json",
				"--workspace", workspace,
				"--format", "json",
			}, &stdout, &stderr); rc != 2 {
				t.Fatalf("inline extension grant rc=%d, stderr=%q", rc, stderr.String())
			}
			if !strings.Contains(stderr.String(), "inline budget_input.extension_grant") {
				t.Fatalf("inline extension grant rejection is not explicit: %q", stderr.String())
			}
		})
	}
}

func TestReviewRecordCycleGrantContinuesBudgetHaltIdempotently(t *testing.T) {
	for _, tc := range []struct {
		name       string
		darkMode   bool
		haltStatus string
	}{
		{
			name:       "remediation interview halt",
			haltStatus: "REMEDIATION_INTERVIEW_REQUIRED",
		},
		{
			name:       "dark mode halt",
			darkMode:   true,
			haltStatus: "DARK_MODE_HALTED",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			yes := true
			head := strings.Repeat("c", 40)
			ancestor := strings.Repeat("b", 40)
			input := review.ReviewFixCycleInput{
				ShipmentID:         "254-S",
				SubjectID:          "247.002-T",
				HeadOID:            head,
				AncestorHeadOID:    ancestor,
				ReviewPass:         3,
				FixCyclesCompleted: 2,
				OpenP0P1:           1,
				OwnedPaths:         []string{"internal/ops/reviewfixdag.go"},
				BranchDiffPaths:    []string{"internal/ops/reviewfixdag.go"},
				Findings: []review.ReviewFixCycleFinding{{
					ID:        "P1-granted",
					Severity:  "P1",
					C1InScope: &yes,
					Path:      "internal/ops/reviewfixdag.go",
				}},
			}
			receipt := review.ReviewCycleReceipt{
				SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
				ShipmentID:          input.ShipmentID,
				SubjectID:           input.SubjectID,
				BaseOID:             strings.Repeat("a", 40),
				Cycle1HeadOID:       ancestor,
				DistinctModelRoutes: 3,
				BudgetInput:         &input,
			}
			raw, err := json.Marshal(receipt)
			if err != nil {
				t.Fatal(err)
			}
			writeReviewCLIInput(t, workspace, "halt.json", string(raw))
			args := []string{
				"record-cycle",
				"--shipment", "254-S",
				"--input-json", "halt.json",
				"--workspace", workspace,
				"--format", "json",
			}
			if tc.darkMode {
				args = append(args, "--dark-mode")
			}
			var stdout, stderr strings.Builder
			if rc := runReview(args, &stdout, &stderr); rc != 0 {
				t.Fatalf("initial halt rc=%d stderr=%q", rc, stderr.String())
			}
			stored, err := review.ReadReviewCycleReceipt(context.Background(), workspace, "254-S")
			if err != nil {
				t.Fatal(err)
			}
			if len(stored.BudgetDecisions) != 1 ||
				stored.BudgetDecisions[0].BudgetStatus != tc.haltStatus {
				t.Fatalf("unexpected initial budget state: %#v", stored.BudgetDecisions)
			}

			continuation := input
			continuation.PreviousReviewPass = input.ReviewPass
			continuation.PreviousFixCyclesCompleted = input.FixCyclesCompleted
			continuation.PreviousBudgetStatus = tc.haltStatus
			stored.BudgetInput = &continuation
			raw, err = json.Marshal(stored)
			if err != nil {
				t.Fatal(err)
			}
			writeReviewCLIInput(t, workspace, "continue.json", string(raw))

			grant := review.ReviewFixCycleExtensionGrant{
				GrantID:               "grant-continue",
				ShipmentID:            input.ShipmentID,
				SubjectID:             input.SubjectID,
				HeadOID:               input.HeadOID,
				AncestorHeadOID:       input.AncestorHeadOID,
				ReviewPass:            input.ReviewPass,
				CycleExtensionGranted: 1,
				FixInScopeIDs:         []string{"P1-granted"},
				OwnedPaths:            []string{"internal/ops/reviewfixdag.go"},
				Provenance:            "operator",
			}
			grantRaw, err := json.Marshal(grant)
			if err != nil {
				t.Fatal(err)
			}
			grantPath := filepath.Join(
				workspace,
				".gsd", "runtime", "receipts", "review",
				"254-S-extension-grant.json",
			)
			if err := os.MkdirAll(filepath.Dir(grantPath), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(grantPath, grantRaw, 0o600); err != nil {
				t.Fatal(err)
			}
			grantRel, err := filepath.Rel(workspace, grantPath)
			if err != nil {
				t.Fatal(err)
			}

			continueArgs := []string{
				"record-cycle",
				"--shipment", "254-S",
				"--input-json", "continue.json",
				"--extension-grant-file", grantRel,
				"--workspace", workspace,
				"--format", "json",
			}
			stdout.Reset()
			stderr.Reset()
			if rc := runReview(continueArgs, &stdout, &stderr); rc != 0 {
				t.Fatalf("grant continuation rc=%d stderr=%q", rc, stderr.String())
			}
			stored, err = review.ReadReviewCycleReceipt(context.Background(), workspace, "254-S")
			if err != nil {
				t.Fatal(err)
			}
			if len(stored.BudgetDecisions) != 2 ||
				stored.BudgetDecisions[0].BudgetStatus != tc.haltStatus ||
				stored.BudgetDecisions[1].BudgetStatus != "CONTINUE" ||
				!stored.BudgetDecisions[1].GrantApplied {
				t.Fatalf("grant did not append halt-to-CONTINUE transition: %#v", stored.BudgetDecisions)
			}

			stored.BudgetInput = &continuation
			raw, err = json.Marshal(stored)
			if err != nil {
				t.Fatal(err)
			}
			writeReviewCLIInput(t, workspace, "current-retry.json", string(raw))
			stdout.Reset()
			stderr.Reset()
			currentRetryArgs := append([]string(nil), continueArgs...)
			for index, arg := range currentRetryArgs {
				if arg == "continue.json" {
					currentRetryArgs[index] = "current-retry.json"
					break
				}
			}
			if rc := runReview(currentRetryArgs, &stdout, &stderr); rc != 0 {
				t.Fatalf("current-state idempotent retry rc=%d stderr=%q", rc, stderr.String())
			}
			stored, err = review.ReadReviewCycleReceipt(context.Background(), workspace, "254-S")
			if err != nil {
				t.Fatal(err)
			}
			if len(stored.BudgetDecisions) != 2 {
				t.Fatalf("current-state idempotent retry appended a duplicate: %#v", stored.BudgetDecisions)
			}

			auditPath := filepath.Join(
				workspace,
				".gsd", "gates", "remediation-extension-audit.jsonl",
			)
			if err := os.Remove(auditPath); err != nil {
				t.Fatal(err)
			}
			stdout.Reset()
			stderr.Reset()
			if rc := runReview(continueArgs, &stdout, &stderr); rc != 0 {
				t.Fatalf("idempotent retry rc=%d stderr=%q", rc, stderr.String())
			}
			stored, err = review.ReadReviewCycleReceipt(context.Background(), workspace, "254-S")
			if err != nil {
				t.Fatal(err)
			}
			if len(stored.BudgetDecisions) != 2 {
				t.Fatalf("idempotent retry appended a duplicate: %#v", stored.BudgetDecisions)
			}
			if info, err := os.Stat(auditPath); err != nil {
				t.Fatalf("idempotent retry did not repair extension audit: %v", err)
			} else if info.Size() == 0 {
				t.Fatal("idempotent retry repaired an empty extension audit")
			}
		})
	}
}

func TestReviewRecordCycleRejectsUnauthoritativeBudgetDecision(t *testing.T) {
	workspace := t.TempDir()
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
		BudgetDecisions: []review.ReviewCycleBudgetDecision{{
			ShipmentID:      "254-S",
			SubjectID:       "247.002-T",
			HeadOID:         strings.Repeat("c", 40),
			AncestorHeadOID: strings.Repeat("b", 40),
			ReviewPass:      1,
			BudgetStatus:    "CONTINUE",
		}},
	}
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "receipt.json", string(raw))
	var stdout, stderr strings.Builder
	if rc := runReview([]string{
		"record-cycle",
		"--shipment", "254-S",
		"--input-json", "receipt.json",
		"--workspace", workspace,
		"--format", "json",
	}, &stdout, &stderr); rc == 0 {
		t.Fatal("247.002-T:unauthoritative CONTINUE receipt unexpectedly persisted")
	}
}

func TestAppendReviewCycleBudgetDecisionRequiresDurablePriorState(t *testing.T) {
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
	}
	_, err := review.AppendReviewCycleBudgetDecision(&receipt, review.ReviewFixCycleInput{
		ShipmentID:         "254-S",
		SubjectID:          "247.002-T",
		HeadOID:            strings.Repeat("c", 40),
		AncestorHeadOID:    strings.Repeat("b", 40),
		ReviewPass:         1,
		FixCyclesCompleted: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = review.AppendReviewCycleBudgetDecision(&receipt, review.ReviewFixCycleInput{
		ShipmentID:         "254-S",
		SubjectID:          "247.002-T",
		HeadOID:            strings.Repeat("d", 40),
		AncestorHeadOID:    strings.Repeat("b", 40),
		ReviewPass:         2,
		FixCyclesCompleted: 1,
	})
	if err == nil {
		t.Fatal("247.002-T:budget transition accepted stale prior counters")
	}
}

func TestAppendReviewCycleBudgetDecisionRejectsDuplicatePassBinding(t *testing.T) {
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
	}
	head := strings.Repeat("c", 40)
	input := review.ReviewFixCycleInput{
		ShipmentID:         "254-S",
		SubjectID:          "247.002-T",
		HeadOID:            head,
		AncestorHeadOID:    strings.Repeat("b", 40),
		ReviewPass:         1,
		FixCyclesCompleted: 0,
	}
	if _, err := review.AppendReviewCycleBudgetDecision(&receipt, input); err != nil {
		t.Fatal(err)
	}
	input.PreviousReviewPass = 1
	input.PreviousFixCyclesCompleted = 0
	input.PreviousBudgetStatus = receipt.BudgetDecisions[0].BudgetStatus
	if _, err := review.AppendReviewCycleBudgetDecision(&receipt, input); err == nil ||
		!strings.Contains(err.Error(), "immutable budget decision already exists") {
		t.Fatalf("duplicate subject/head/pass binding was accepted: %v", err)
	}
}

func TestReviewPlanFixesCommand(t *testing.T) {
	workspace := t.TempDir()
	yes := true
	head := strings.Repeat("c", 40)
	receipt := review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "254-S",
		SubjectID:           "247.002-T",
		BaseOID:             strings.Repeat("a", 40),
		Cycle1HeadOID:       strings.Repeat("b", 40),
		DistinctModelRoutes: 3,
	}
	_, err := review.AppendReviewCycleBudgetDecision(&receipt, review.ReviewFixCycleInput{
		ShipmentID:         "254-S",
		SubjectID:          "247.002-T",
		HeadOID:            head,
		AncestorHeadOID:    strings.Repeat("b", 40),
		ReviewPass:         1,
		FixCyclesCompleted: 0,
		OpenP0P1:           1,
		Findings: []review.ReviewFixCycleFinding{{
			ID:         "U4-1",
			Severity:   "P1",
			C1InScope:  &yes,
			OwnedPaths: []string{"internal/cli/review_cmd.go", "internal/cli/review_cmd_test.go"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = review.WriteReviewCycleReceipt(context.Background(), workspace, "254-S", receipt)
	if err != nil {
		t.Fatal(err)
	}
	input := struct {
		ShipmentID string                    `json:"shipment_id"`
		SubjectID  string                    `json:"subject_id"`
		HeadOID    string                    `json:"head_oid"`
		ReviewPass int                       `json:"review_pass"`
		Findings   []review.ReviewFixFinding `json:"findings"`
		Edges      []review.ImpactEdge       `json:"impact_edges"`
	}{
		ShipmentID: "254-S",
		SubjectID:  "247.002-T",
		HeadOID:    head,
		ReviewPass: 1,
		Findings: []review.ReviewFixFinding{{
			ID:         "U4-1",
			Severity:   "P1",
			Summary:    "wire the CLI",
			C1InScope:  &yes,
			OwnedPaths: []string{"internal/cli/review_cmd.go", "internal/cli/review_cmd_test.go"},
		}},
		Edges: []review.ImpactEdge{},
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	writeReviewCLIInput(t, workspace, "fixes.json", string(raw))
	var rc int
	requireReviewCLIImplementation(t, reviewPlanFixesMarker, func() {
		var stdout, stderr strings.Builder
		rc = runReview([]string{
			"plan-fixes",
			"--input-json", "fixes.json",
			"--max-workers", "3",
			"--workspace", workspace,
			"--format", "json",
		}, &stdout, &stderr)
	})
	if rc != 0 {
		t.Fatalf("%s: rc=%d", reviewPlanFixesMarker, rc)
	}
}

func TestReviewCycle2LoadsAuthenticatedProof(t *testing.T) {
	workspace := t.TempDir()
	mustReviewWorkflowGit(t, workspace, "init", "-q")
	mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "cycle.go"), []byte("package cli\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base")
	base := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "cycle.go"), []byte("package cli\n\nconst cycle1 = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "cycle one")
	cycle1 := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "cycle.go"), []byte("package cli\n\nconst cycle1 = true\nconst cycle2 = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "cycle two")
	candidate := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	_, err := review.WriteReviewCycleReceipt(context.Background(), workspace, "253-S", review.ReviewCycleReceipt{
		SchemaVersion:       review.ReviewCycleReceiptSchemaVersion,
		ShipmentID:          "253-S",
		SubjectID:           "246-F",
		BaseOID:             base,
		Cycle1HeadOID:       cycle1,
		DistinctModelRoutes: 3,
		RequiredPersonas: []string{
			"Correctness Reviewer",
			"Security Reviewer",
			"rubber-duck",
		},
		FixCommits: []string{candidate},
		Attestations: []review.ReviewCycleAttestation{
			{Persona: "Correctness Reviewer", ReviewPass: 1, HeadOID: cycle1, Verdict: "PASS"},
			{Persona: "Security Reviewer", ReviewPass: 1, HeadOID: cycle1, Verdict: "PASS"},
			{Persona: "rubber-duck", ReviewPass: 1, HeadOID: cycle1, Verdict: "PASS"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	var rc int
	requireReviewCLIImplementation(t, reviewCycle2ProofMarker, func() {
		var stdout, stderr strings.Builder
		rc = runReview([]string{
			"prepare-packet",
			"--base", base,
			"--head", candidate,
			"--last-reviewed-head", cycle1,
			"--review-pass", "2",
			"--fix-cycles-completed", "1",
			"--shipment", "253-S",
			"--subject", "246-F",
			"--workspace", workspace,
			"--format", "json",
		}, &stdout, &stderr)
	})
	if rc != 0 {
		t.Fatalf("%s: rc=%d", reviewCycle2ProofMarker, rc)
	}
}

func TestReviewCycle1ProofRejectsIncompleteOrNonPassEvidence(t *testing.T) {
	workspace := t.TempDir()
	mustReviewWorkflowGit(t, workspace, "init", "-q")
	mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
	writeReviewCLIInput(t, workspace, "base.txt", "base\n")
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base")
	base := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	writeReviewCLIInput(t, workspace, "base.txt", "base\ncycle1\n")
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "cycle1")
	cycle1 := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	writeReviewCLIInput(t, workspace, "base.txt", "base\ncycle1\ncandidate\n")
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "candidate")
	candidate := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")

	receipt := review.ReviewCycleReceipt{
		SchemaVersion: review.ReviewCycleReceiptSchemaVersion, ShipmentID: "253-S", SubjectID: "246-F",
		BaseOID: base, Cycle1HeadOID: cycle1, DistinctModelRoutes: 3,
		RequiredPersonas: []string{"Correctness Reviewer", "Security Reviewer"},
		Attestations: []review.ReviewCycleAttestation{{
			Persona: "Correctness Reviewer", ReviewPass: 1, HeadOID: cycle1, Verdict: "PASS",
		}},
	}
	if _, err := review.WriteReviewCycleReceipt(context.Background(), workspace, "253-S", receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := reviewCycle1Proof(context.Background(), workspace, "253-S", "246-F", candidate); err == nil {
		t.Fatal("incomplete PASS roster admitted")
	}
	receipt.Attestations = append(receipt.Attestations, review.ReviewCycleAttestation{
		Persona: "Security Reviewer", ReviewPass: 1, HeadOID: cycle1, Verdict: "FAIL",
	})
	if _, err := review.WriteReviewCycleReceipt(context.Background(), workspace, "253-S", receipt); err != nil {
		t.Fatal(err)
	}
	if _, err := reviewCycle1Proof(context.Background(), workspace, "253-S", "246-F", candidate); err == nil {
		t.Fatal("non-PASS cycle-1 evidence admitted")
	}
}

func TestReviewDocsOnlyTierBDerivesFromCommittedTree(t *testing.T) {
	workspace := t.TempDir()
	mustReviewWorkflowGit(t, workspace, "init", "-q")
	mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	guide := filepath.Join(workspace, "docs", "guide.md")
	if err := os.WriteFile(guide, []byte("# Guide\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base")
	base := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.WriteFile(guide, []byte("# Guide\n\nUpdated.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "docs change")
	docsHead := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")

	docsOnly := false
	var err error
	requireReviewCLIImplementation(t, reviewDocsOnlyMarker, func() {
		docsOnly, err = reviewDocsOnlyTierB(workspace, base, docsHead)
	})
	if err != nil || !docsOnly {
		t.Fatalf("%s: docs-only authority=%v err=%v", reviewDocsOnlyMarker, docsOnly, err)
	}
	routes := []review.ReviewModelRoute{
		{RouteID: "one", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
		{RouteID: "two", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
	}
	if _, err := review.BuildReviewCoverageMatrix(review.ReviewCoverageRequest{
		Adversarial:                  true,
		Cycle:                        1,
		ChangedFiles:                 []string{"docs/guide.md"},
		CallerAuthorityModelRoutes:   routes,
		CallerAuthorityDocsOnlyTierB: docsOnly,
		CallerAuthoritySubjectID:     "246-F",
		CallerAuthorityCandidateHead: docsHead,
		Personas:                     []string{"Evidence Consistency Reviewer", "rubber-duck"},
	}); err != nil {
		t.Fatalf("%s: docs-only admission rejected: %v", reviewDocsOnlyMarker, err)
	}

	closure := filepath.Join(workspace, "docs", "closure.md")
	if err := os.WriteFile(
		closure,
		[]byte("---\n\"closure_status\" : READY\ncompaction_status: done\n---\n\n# Closure\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "gate-changing frontmatter")
	gateHead := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	gateDocsOnly, err := reviewDocsOnlyTierB(workspace, base, gateHead)
	if err != nil {
		t.Fatalf("%s: gate-frontmatter authority: %v", reviewDocsOnlyMarker, err)
	}
	if gateDocsOnly {
		t.Fatalf("%s: gate-changing Markdown retained Tier B authority", reviewDocsOnlyMarker)
	}
	if err := os.WriteFile(closure, []byte("# Closure\n\nGate fields removed.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", "docs/closure.md")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "remove gate frontmatter")
	removedGateHead := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	gateRemovalOnly, err := reviewDocsOnlyTierB(workspace, gateHead, removedGateHead)
	if err != nil {
		t.Fatalf("%s: gate-frontmatter removal authority: %v", reviewDocsOnlyMarker, err)
	}
	if gateRemovalOnly {
		t.Fatalf("%s: gate-frontmatter removal retained Tier B authority", reviewDocsOnlyMarker)
	}
	roots, err := review.ResolveReviewProseRoots(workspace)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, base, docsHead, []string{"docs/guide.md"}, roots,
	)
	if err != nil || !verified {
		t.Fatalf("%s: committed candidate docs-only revalidation=%v err=%v", reviewDocsOnlyMarker, verified, err)
	}
	verified, err = reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, base, gateHead, []string{"docs/guide.md", "docs/closure.md"}, roots,
	)
	if err != nil || verified {
		t.Fatalf("%s: candidate gate frontmatter admitted=%v err=%v", reviewDocsOnlyMarker, verified, err)
	}
	if _, err := reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, base, "HEAD", []string{"docs/guide.md"}, roots,
	); err == nil {
		t.Fatalf("%s: mutable candidate ref admitted", reviewDocsOnlyMarker)
	}
	executable := filepath.Join(workspace, "docs", "executable.md")
	if err := os.WriteFile(executable, []byte("# Executable docs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", "docs/executable.md")
	mustReviewWorkflowGit(t, workspace, "update-index", "--chmod=+x", "docs/executable.md")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "executable prose")
	executableHead := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	verified, err = reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, removedGateHead, executableHead, []string{"docs/executable.md"}, roots,
	)
	if err != nil || verified {
		t.Fatalf("%s: executable prose admitted=%v err=%v", reviewDocsOnlyMarker, verified, err)
	}
	oversized := filepath.Join(workspace, "docs", "oversized.md")
	if err := os.WriteFile(oversized, bytes.Repeat([]byte("x"), 4<<20+1), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", "docs/oversized.md")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "oversized prose")
	oversizedHead := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if _, err := reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, executableHead, oversizedHead, []string{"docs/oversized.md"}, roots,
	); err == nil || !strings.Contains(err.Error(), "output exceeds limit") {
		t.Fatalf("%s: oversized blob did not fail bounded read: %v", reviewDocsOnlyMarker, err)
	}
	mustReviewWorkflowGit(t, workspace, "rm", "-q", "docs/guide.md")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "delete prose")
	deletedHead := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	verified, err = reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, oversizedHead, deletedHead, []string{"docs/guide.md"}, roots,
	)
	if err != nil || verified {
		t.Fatalf("%s: deleted prose admitted=%v err=%v", reviewDocsOnlyMarker, verified, err)
	}
	treeGuide := filepath.Join(workspace, "docs", "tree-guide.txt")
	if err := os.WriteFile(treeGuide, []byte("temporary tree candidate\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", "docs/tree-guide.txt")
	treeOID := mustReviewWorkflowGit(t, workspace, "write-tree")
	verified, err = reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, deletedHead, treeOID, []string{"docs/tree-guide.txt"}, roots,
	)
	if err != nil || !verified {
		t.Fatalf("%s: immutable temporary-index tree rejected=%v err=%v", reviewDocsOnlyMarker, verified, err)
	}

	if err := os.MkdirAll(filepath.Join(workspace, "internal", "cli"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "code.go"), []byte("package cli\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "docs to code")
	codeHead := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	docsOnly, err = reviewDocsOnlyTierB(workspace, base, codeHead)
	if err != nil {
		t.Fatalf("%s: code transition authority: %v", reviewDocsOnlyMarker, err)
	}
	if docsOnly {
		t.Fatalf("%s: docs-to-code transition retained Tier B authority", reviewDocsOnlyMarker)
	}
	_, err = review.BuildReviewCoverageMatrix(review.ReviewCoverageRequest{
		Adversarial:                  true,
		Cycle:                        1,
		ChangedFiles:                 []string{"docs/guide.md", "internal/cli/code.go"},
		CallerAuthorityModelRoutes:   routes,
		CallerAuthorityDocsOnlyTierB: docsOnly,
		CallerAuthoritySubjectID:     "246-F",
		CallerAuthorityCandidateHead: codeHead,
		Personas:                     []string{"Correctness Reviewer", "Security Reviewer", "rubber-duck"},
	})
	if !errors.Is(err, review.ErrInsufficientAdversarialModels) {
		t.Fatalf("%s: docs-to-code transition accepted with %v", reviewDocsOnlyMarker, err)
	}
}

func TestReviewMachineGateFrontmatter(t *testing.T) {
	for _, raw := range []string{
		"---\n\"shipment_id\" : 253-S\n---\n",
		"---\n'closure_status': READY\n---\n",
		"---\ninvalid: [\n---\n",
	} {
		if !reviewHasMachineGateFrontmatter([]byte(raw)) {
			t.Fatalf("machine-gate frontmatter not detected: %q", raw)
		}
	}
	if reviewHasMachineGateFrontmatter([]byte("---\ntitle: Guide\n---\n")) {
		t.Fatal("ordinary prose frontmatter classified as machine-gate evidence")
	}
}

func TestReviewDocsOnlyTierBUsesMergeBaseWhenBaseDiverges(t *testing.T) {
	workspace := t.TempDir()
	mustReviewWorkflowGit(t, workspace, "init", "-q")
	mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "docs"), 0o700); err != nil {
		t.Fatal(err)
	}
	guide := filepath.Join(workspace, "docs", "guide.md")
	if err := os.WriteFile(guide, []byte("# Guide\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "common")
	common := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")

	mustReviewWorkflowGit(t, workspace, "checkout", "-q", "-b", "base-diverged")
	writeReviewCLIInput(t, workspace, "base.go", "package base\n")
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base code")
	divergedBase := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")

	mustReviewWorkflowGit(t, workspace, "checkout", "-q", "-b", "candidate", common)
	if err := os.WriteFile(guide, []byte("# Guide\n\nCandidate docs.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "candidate docs")
	head := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")

	docsOnly, err := reviewDocsOnlyTierB(workspace, divergedBase, head)
	if err != nil {
		t.Fatal(err)
	}
	if !docsOnly {
		t.Fatal("diverged base code caused docs-only authority to be denied")
	}
	roots, err := loadReviewProseRootsAtCommit(workspace, common)
	if err != nil {
		t.Fatal(err)
	}
	verified, err := reviewCandidateDocsOnlyTierB(
		context.Background(), workspace, divergedBase, head, []string{"docs/guide.md"}, roots,
	)
	if err != nil || !verified {
		t.Fatalf("diverged base code invalidated committed candidate authority: verified=%v err=%v", verified, err)
	}
}

func writeReviewCLIInput(t *testing.T, workspace, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(workspace, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustReviewWorkflowGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func requireReviewCLIImplementation(t *testing.T, marker string, fn func()) {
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

func TestReviewCLIValidation(t *testing.T) {
	for _, argv := range [][]string{
		{"harvest-pr", "0", "--repo", "owner/repo"},
		{"harvest-pr", "1", "--repo", "-bad/repo"},
		{"escape-prompt", "--max-tokens", "151"},
	} {
		var stdout, stderr strings.Builder
		if rc := runReview(argv, &stdout, &stderr); rc == 0 {
			t.Fatalf("argv accepted: %v", argv)
		}
	}
}

func TestReviewEscapePromptAcceptsFilesAndSinceSelection(t *testing.T) {
	workspace := t.TempDir()
	indexPath := filepath.Join(workspace, ".gsd", "continuous-learning", "pr-escapes.json")
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	index := `{"schema_version":"1.0.0","observations":[{"id":"one","pr_number":1,"source_kind":"inline","source_id":"c1","rc_class":"RC-01","rule_slug":"role-boundary-drift","occurrences":1,"path_globs":["internal/cli/**"]}]}`
	if err := os.WriteFile(indexPath, []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"escape-prompt", "--workspace", workspace, "--files", "internal/cli/review_cmd.go", "--format", "json"},
	} {
		var stdout, stderr strings.Builder
		if rc := runReview(args, &stdout, &stderr); rc != 0 {
			t.Fatalf("rc=%d stderr=%q", rc, stderr.String())
		}
		var payload struct {
			Checks []string `json:"checks"`
		}
		if err := json.Unmarshal([]byte(stdout.String()), &payload); err != nil || len(payload.Checks) != 1 {
			t.Fatalf("payload=%q err=%v", stdout.String(), err)
		}
	}

	mustReviewWorkflowGit(t, workspace, "init", "-q")
	mustReviewWorkflowGit(t, workspace, "config", "user.email", "test@example.com")
	mustReviewWorkflowGit(t, workspace, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(workspace, "internal", "cli"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "review_cmd.go"), []byte("package cli\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "base")
	base := mustReviewWorkflowGit(t, workspace, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(workspace, "internal", "cli", "review_cmd.go"), []byte("package cli\n\nconst changed = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustReviewWorkflowGit(t, workspace, "add", ".")
	mustReviewWorkflowGit(t, workspace, "commit", "-qm", "change")
	// Recreate the ignored learning index after the fixture's second commit.
	if err := os.MkdirAll(filepath.Dir(indexPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(indexPath, []byte(index), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	if rc := runReview([]string{"escape-prompt", "--workspace", workspace, "--since", base, "--format", "json"}, &stdout, &stderr); rc != 0 {
		t.Fatalf("since rc=%d stderr=%q", rc, stderr.String())
	}
}

func TestGateSkillCEvidenceFiltersManifestTasksAndFailsWithJSON(t *testing.T) {
	workspace := t.TempDir()
	shipmentPath := filepath.Join(workspace, ".backlogit", "queue", "250-S.md")
	if err := os.MkdirAll(filepath.Dir(shipmentPath), 0o700); err != nil {
		t.Fatal(err)
	}
	raw := "---\nid: 250-S\nartifact_type: shipment\ncustom_fields:\n  items:\n    - 243-F\n    - 243.001-T\n---\n"
	if err := os.WriteFile(shipmentPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr strings.Builder
	rc := runGateSkillCEvidence([]string{"--shipment", "250-S", "--workspace", workspace, "--format", "json"}, &stdout, &stderr)
	if rc == 0 {
		t.Fatalf("SkillC failure returned success: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	var payload struct {
		Passed bool   `json:"passed"`
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal([]byte(stdout.String()), &payload); err != nil {
		t.Fatalf("failure body is not JSON: %v %q", err, stdout.String())
	}
	if payload.Passed || payload.TaskID != "243.001-T" {
		t.Fatalf("unexpected filtered failure payload: %#v", payload)
	}
}
