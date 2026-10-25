package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGlobMatchAndSafeCommand(t *testing.T) {
	if !GlobMatch("internal/gates/core.go", "internal/**/*.go") {
		t.Fatal("expected GlobMatch to match internal/**/*.go")
	}
	if GlobMatch("docs/README.md", "internal/**/*.go") {
		t.Fatal("expected GlobMatch not to match docs/README.md")
	}

	argv, err := ValidateSafeCommand(`go test "./internal/..."`)
	if err != nil || len(argv) != 3 || argv[2] != "./internal/..." {
		t.Fatalf("unexpected ValidateSafeCommand: %v, %v", argv, err)
	}

	if _, err := ValidateSafeCommand("go test; rm -rf /"); err == nil {
		t.Fatal("expected shell metacharacter command to be rejected")
	}
}

func TestSizingAndCopilotReviewEvaluation(t *testing.T) {
	est, err := EstimateTaskSize(2, 100, 1, 1, "L")
	if err != nil || est.Size != SizeS || est.SplitRequired {
		t.Fatalf("unexpected size estimate: %+v, %v", est, err)
	}
	estXL, err := EstimateTaskSize(20, 1000, 4, 6, "L")
	if err != nil || estXL.Size != SizeXL || !estXL.SplitRequired {
		t.Fatalf("expected XL with split_required, got %+v, %v", estXL, err)
	}

	reviews := []map[string]any{
		{
			"id":    "101",
			"state": "COMMENTED",
			"body":  "- [high] Fix SQL injection in query builder",
			"user":  map[string]any{"login": "copilot-pull-request-reviewer[bot]"},
		},
	}
	res := EvaluateReviewPayload(42, reviews, nil, true)
	if res.Passed || res.UnresolvedBlocking != 1 {
		t.Fatalf("expected blocking review finding to fail gate, got %+v", res)
	}
}

func TestClosureEvidenceAndNamingContract(t *testing.T) {
	sha := strings.Repeat("a", 40)
	cf := map[string]any{
		"closure_evidence": map[string]any{
			"schema_version":  "1.0.0",
			"task_id":         "200.001-T",
			"commit_sha":      sha,
			"verified_at_utc": "2026-04-12T12:00:00Z",
			"all_verified":    true,
			"checks": map[string]any{
				"unit_tests": map[string]any{
					"status":  "pass",
					"summary": "All unit tests passed.",
				},
			},
		},
	}
	v := EvaluateTaskClosureEvidence("200.001-T", cf, sha, false, nil)
	if !v.Passed || v.ReasonCode != "CLOSURE_EVIDENCE_VALID" {
		t.Fatalf("expected CLOSURE_EVIDENCE_VALID, got %+v", v)
	}

	if !AttributeClosureCandidate("175-S-167-F-post-merge-closure.md", "175-S") {
		t.Fatal("expected canonical closure filename to attribute to 175-S")
	}
	if !AttributeClosureCandidate("2026-09-17-175-s-feature-closure.md", "175-S") {
		t.Fatal("expected legacy closure filename to attribute case-insensitively to 175-S")
	}
}

func TestCascadeClassifierActiveShipmentWithArchivedFeature(t *testing.T) {
	tmp := t.TempDir()
	qDir := filepath.Join(tmp, ".backlogit", "queue")
	aDir := filepath.Join(tmp, ".backlogit", "archive")
	_ = os.MkdirAll(qDir, 0o755)
	_ = os.MkdirAll(aDir, 0o755)
	shipMD := "---\nid: 060-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 060-F\n    - 060.001-T\n---\nBody\n"
	featMD := "---\nid: 060-F\nartifact_type: feature\nstatus: active\nchildren:\n  - 060.001-T\n---\nBody\n"
	taskMD := "---\nid: 060.001-T\nartifact_type: task\nparent_id: 060-F\nstatus: archived\narchived_status: done\n---\nBody\n"
	_ = os.WriteFile(filepath.Join(qDir, "060-S.md"), []byte(shipMD), 0o644)
	_ = os.WriteFile(filepath.Join(qDir, "060-F.md"), []byte(featMD), 0o644)
	_ = os.WriteFile(filepath.Join(aDir, "060.001-T.md"), []byte(taskMD), 0o644)

	elig := EvaluateShipmentCascadeEligibility(tmp, "060-S", "")
	if !elig.EligibleForCascadeShip || elig.ReasonCode != "ELIGIBLE_CASCADE_SHIP" {
		t.Fatalf("expected ELIGIBLE_CASCADE_SHIP for active shipment, got %+v", elig)
	}
}

func TestCompareMemberSnapshotsAllowsFeatureReArchive(t *testing.T) {
	done := "done"
	pre := []MemberEvidenceSnapshot{
		{ItemID: "060-F", Location: "archive", Status: "archived", ArchivedStatus: &done, SHA256: "aaa", BodySHA256: "b1"},
		{ItemID: "060.001-T", Location: "archive", Status: "archived", ArchivedStatus: &done, SHA256: "bbb", BodySHA256: "b2"},
	}
	post := []MemberEvidenceSnapshot{
		{ItemID: "060-F", Location: "archive", Status: "archived", ArchivedStatus: &done, SHA256: "ccc", BodySHA256: "b1"},
		{ItemID: "060.001-T", Location: "archive", Status: "archived", ArchivedStatus: &done, SHA256: "bbb", BodySHA256: "b2"},
	}
	if m := compareMemberSnapshots(pre, post); len(m) != 0 {
		t.Fatalf("feature re-archive must be tolerated, got %v", m)
	}
	// Declared status done with no archived_status pre-state is a legitimate re-archive.
	pre[0].ArchivedStatus = nil
	pre[0].Status = "done"
	if m := compareMemberSnapshots(pre, post); len(m) != 0 {
		t.Fatalf("done-without-archived_status feature re-archive must be tolerated, got %v", m)
	}
	// Body change, parent change, or post-close non-archived status must be flagged.
	bad := post[0]
	bad.BodySHA256 = "zzz"
	if m := compareMemberSnapshots(pre, []MemberEvidenceSnapshot{bad, post[1]}); len(m) != 1 {
		t.Fatalf("feature body change must be flagged, got %v", m)
	}
	bad = post[0]
	bad.ParentID = "other"
	if m := compareMemberSnapshots(pre, []MemberEvidenceSnapshot{bad, post[1]}); len(m) != 1 {
		t.Fatalf("feature parent change must be flagged, got %v", m)
	}
	bad = post[0]
	bad.Status = "active"
	if m := compareMemberSnapshots(pre, []MemberEvidenceSnapshot{bad, post[1]}); len(m) != 1 {
		t.Fatalf("feature post-close active status must be flagged, got %v", m)
	}
	post[1].SHA256 = "ddd"
	if m := compareMemberSnapshots(pre, post); len(m) != 1 {
		t.Fatalf("task mutation must be flagged, got %v", m)
	}
}

func TestCompareMemberSnapshotsArchiveResidentDoneTask(t *testing.T) {
	done := "done"
	pre := []MemberEvidenceSnapshot{
		{ItemID: "190.001-T", Location: "archive", Status: "done", SHA256: "aaa", BodySHA256: "b1", ParentID: "190-F"},
	}
	post := []MemberEvidenceSnapshot{
		{ItemID: "190.001-T", Location: "archive", Status: "archived", ArchivedStatus: &done, SHA256: "bbb", BodySHA256: "b1", ParentID: "190-F"},
	}
	if m := compareMemberSnapshots(pre, post); len(m) != 0 {
		t.Fatalf("archive-resident done task archived by cascade must pass, got %v", m)
	}
	// Truly pre-archived non-feature task changing bytes must fail closed.
	preArch := []MemberEvidenceSnapshot{
		{ItemID: "190.001-T", Location: "archive", Status: "archived", ArchivedStatus: &done, SHA256: "aaa", BodySHA256: "b1", ParentID: "190-F"},
	}
	if m := compareMemberSnapshots(preArch, post); len(m) != 1 {
		t.Fatalf("pre-archived task mutation must be flagged, got %v", m)
	}
	// Body change on a done->archived transition is still flagged.
	bad := post[0]
	bad.BodySHA256 = "zzz"
	if m := compareMemberSnapshots(pre, []MemberEvidenceSnapshot{bad}); len(m) != 1 {
		t.Fatalf("body change must be flagged, got %v", m)
	}
	// Unfinished (active) task with stale archived_status must not pass as closed.
	shipped := "shipped"
	active := []MemberEvidenceSnapshot{
		{ItemID: "190.001-T", Location: "archive", Status: "active", ArchivedStatus: &done, SHA256: "aaa", BodySHA256: "b1", ParentID: "190-F"},
	}
	if m := compareMemberSnapshots(active, post); len(m) != 1 {
		t.Fatalf("active pre-status task must be flagged, got %v", m)
	}
	// Provenance mismatch: done -> archived/shipped must be flagged.
	wrongProv := post[0]
	wrongProv.ArchivedStatus = &shipped
	if m := compareMemberSnapshots(pre, []MemberEvidenceSnapshot{wrongProv}); len(m) != 1 {
		t.Fatalf("archived_status provenance mismatch must be flagged, got %v", m)
	}
}

func TestCascadeClassifierActiveTaskOnlyShipmentNotEligible(t *testing.T) {
	tmp := t.TempDir()
	qDir := filepath.Join(tmp, ".backlogit", "queue")
	aDir := filepath.Join(tmp, ".backlogit", "archive")
	_ = os.MkdirAll(qDir, 0o755)
	_ = os.MkdirAll(aDir, 0o755)
	shipMD := "---\nid: 061-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 061.001-T\n---\nBody\n"
	taskMD := "---\nid: 061.001-T\nartifact_type: task\nparent_id: 061-F\nstatus: archived\narchived_status: done\n---\nBody\n"
	_ = os.WriteFile(filepath.Join(qDir, "061-S.md"), []byte(shipMD), 0o644)
	_ = os.WriteFile(filepath.Join(aDir, "061.001-T.md"), []byte(taskMD), 0o644)
	elig := EvaluateShipmentCascadeEligibility(tmp, "061-S", "")
	if elig.EligibleForCascadeShip {
		t.Fatalf("task-only active shipment must not be cascade-eligible, got %+v", elig)
	}
}

func TestDAGReadinessAndShipmentCascadeClassifier(t *testing.T) {
	items := []map[string]any{
		{"id": "001-F", "artifact_type": "feature", "status": "in_progress"},
		{"id": "001.001-T", "artifact_type": "task", "parent_id": "001-F", "status": "done"},
		{"id": "001.002-T", "artifact_type": "task", "parent_id": "001-F", "status": "pending", "dependencies": []any{"001.001-T"}},
	}
	nodes, err := LoadDAGFromDicts(items)
	if err != nil {
		t.Fatalf("LoadDAGFromDicts failed: %v", err)
	}
	dagRes := ValidateDAGReadiness(nodes, nil, true)
	if !dagRes.Passed || len(dagRes.TopologicalWaves) != 2 {
		t.Fatalf("unexpected DAG validation: %+v", dagRes)
	}
	elRes := SelectNextEligibleTasks(nodes, nil)
	if len(elRes.EligibleTasks) != 1 || elRes.EligibleTasks[0] != "001.002-T" {
		t.Fatalf("expected 001.002-T eligible, got %+v", elRes)
	}

	// Shipment cascade eligibility (P-015)
	tmp := t.TempDir()
	qDir := filepath.Join(tmp, ".backlogit", "queue")
	aDir := filepath.Join(tmp, ".backlogit", "archive")
	_ = os.MkdirAll(qDir, 0o755)
	_ = os.MkdirAll(aDir, 0o755)

	shipMD := "---\nid: 050-S\nartifact_type: shipment\nstatus: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n---\nBody\n"
	memMD := "---\nid: 050.001-T\nartifact_type: task\nstatus: archived\narchived_status: shipped\n---\nBody\n"
	_ = os.WriteFile(filepath.Join(qDir, "050-S.md"), []byte(shipMD), 0o644)
	_ = os.WriteFile(filepath.Join(aDir, "050.001-T.md"), []byte(memMD), 0o644)

	elig := EvaluateShipmentCascadeEligibility(tmp, "050-S", "")
	if !elig.EligibleForCascadeShip || elig.ReasonCode != "ELIGIBLE_CASCADE_SHIP" {
		t.Fatalf("expected ELIGIBLE_CASCADE_SHIP, got %+v", elig)
	}
}
