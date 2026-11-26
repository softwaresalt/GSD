package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func recover224Stub(t *testing.T) {
	t.Helper()
	if value := recover(); value != nil {
		want := "not implemented:224.002-T:" + t.Name()
		if value != want {
			t.Fatalf("unexpected production panic: %v; want %s", value, want)
		}
		t.Fatalf("production RED stub panic: %s", value)
	}
}

func TestResolveSafeGhBinaryRejectsCwdAndWorkspacePlant224(t *testing.T) {
	defer recover224Stub(t)
	ws, external := t.TempDir(), t.TempDir()
	name := "gh"
	if runtime.GOOS == "windows" {
		name = "gh.exe"
	}
	planted := filepath.Join(ws, name)
	safe := filepath.Join(external, name)
	for _, path := range []string{planted, safe} {
		if err := os.WriteFile(path, []byte("fixture"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", strings.Join([]string{".", ws, external}, string(os.PathListSeparator)))
	for _, path := range []string{"./gh", `.\gh.exe`, planted, "gh\n"} {
		if _, err := ResolveSafeGhBinary(path, ws); err == nil {
			t.Errorf("unsafe custom path %q accepted", path)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveSafeGhBinary(filepath.Join(cwd, "copilot_review.go"), ws); err == nil {
		t.Error("binary in cwd accepted")
	}
	alias := filepath.Join(external, "alias")
	if err := os.Symlink(planted, alias); err == nil {
		if _, err := ResolveSafeGhBinary(alias, ws); err == nil {
			t.Error("symlink to workspace binary accepted")
		}
	}
	realSafe, err := filepath.EvalSymlinks(safe)
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", safe} {
		got, err := ResolveSafeGhBinary(path, ws)
		if err != nil || got != realSafe {
			t.Errorf("ResolveSafeGhBinary(%q) = %q, %v; want %q", path, got, err, realSafe)
		}
	}
	t.Setenv("PATH", strings.Join([]string{".", ws}, string(os.PathListSeparator)))
	if _, err := ResolveSafeGhBinary("", ws); err == nil {
		t.Error("unsafe PATH accepted")
	}
}

func TestCustomGhBinaryContext224(t *testing.T) {
	defer recover224Stub(t)
	ctx := WithCustomGhBinary(context.Background(), "custom-gh")
	if got := CustomGhBinaryFromContext(ctx); got != "custom-gh" {
		t.Fatalf("custom gh = %q", got)
	}
	if got := CustomGhBinaryFromContext(context.Background()); got != "" {
		t.Fatalf("default custom gh = %q", got)
	}
}

func TestValidateRepoSlug224(t *testing.T) {
	defer recover224Stub(t)
	for _, value := range []string{"o/r", "owner-1/repo._"} {
		if err := ValidateRepoSlug(value); err != nil {
			t.Errorf("valid repo %q: %v", value, err)
		}
	}
	for _, value := range []string{"", "o/r\n", "o/r\r", "o/\x00r", "o/r ", "./r", "o/..", "o/r/extra"} {
		if err := ValidateRepoSlug(value); err == nil {
			t.Errorf("invalid repo %q accepted", value)
		}
	}
}

func TestValidatePRNumberArg224(t *testing.T) {
	defer recover224Stub(t)
	if got, err := ValidatePRNumberArg("42"); err != nil || got != 42 {
		t.Errorf("valid PR = %d, %v", got, err)
	}
	for _, value := range []string{"", "0", "7\n", "7\r", "7\x00", " 7", "+7", "-7", "７", "999999999999999999999999999"} {
		if _, err := ValidatePRNumberArg(value); err == nil {
			t.Errorf("invalid PR %q accepted", value)
		}
	}
}

func TestValidateOperatorReason224(t *testing.T) {
	defer recover224Stub(t)
	if err := ValidateOperatorReason("valid reason"); err != nil {
		t.Errorf("valid reason: %v", err)
	}
	for _, value := range []string{"", "    ", "abcd", "reason\ninjected", "reason\r", "reason\x00", "reason\x7f"} {
		if err := ValidateOperatorReason(value); err == nil {
			t.Errorf("invalid reason %q accepted", value)
		}
	}
}

func TestAppendCopilotReviewForceAuditRefusesUnterminatedTail(t *testing.T) {
	ws := t.TempDir()
	path := filepath.Join(ws, filepath.FromSlash(CopilotReviewForceAuditRelPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	fragment := []byte(`{"reason":"interrupted wri`)
	if err := os.WriteFile(path, fragment, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AppendCopilotReviewForceAudit(ws, map[string]any{"reason": "valid reason"}); err == nil {
		t.Fatal("append onto an unterminated tail must fail closed")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(fragment) {
		t.Fatalf("existing audit bytes must be preserved: %q, %v", after, err)
	}
	if err := os.WriteFile(path, append(fragment, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AppendCopilotReviewForceAudit(ws, map[string]any{"reason": "valid reason"}); err != nil {
		t.Fatalf("a newline-terminated log must accept appends: %v", err)
	}
}

func TestAppendCopilotReviewForceAudit224(t *testing.T) {
	defer recover224Stub(t)
	ws := t.TempDir()
	path, err := AppendCopilotReviewForceAudit(ws, map[string]any{"reason": "operator approval"})
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(ws, filepath.FromSlash(CopilotReviewForceAuditRelPath)) {
		t.Fatalf("unexpected audit path %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), "\n") != 1 || !strings.HasSuffix(string(data), "\n") {
		t.Fatalf("audit is not a single JSONL line: %q", data)
	}
	var record map[string]any
	if err := json.Unmarshal(data, &record); err != nil || record["reason"] != "operator approval" {
		t.Fatalf("invalid record %v: %v", record, err)
	}
	if _, err := AppendCopilotReviewForceAudit(ws, map[string]any{"reason": "bad\nrecord"}); err == nil {
		t.Error("multiline reason accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(data) {
		t.Fatalf("invalid record changed audit: %q, %v", after, err)
	}
	linkWS, outside := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(linkWS, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linkWS, ".gsd", "gates")); err == nil {
		if _, err := AppendCopilotReviewForceAudit(linkWS, map[string]any{"reason": "valid reason"}); err == nil {
			t.Error("symlinked audit directory accepted")
		}
	}
	leafWS := t.TempDir()
	leaf := filepath.Join(leafWS, filepath.FromSlash(CopilotReviewForceAuditRelPath))
	if err := os.MkdirAll(filepath.Dir(leaf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "audit.jsonl"), leaf); err == nil {
		if _, err := AppendCopilotReviewForceAudit(leafWS, map[string]any{"reason": "valid reason"}); err == nil {
			t.Error("symlinked audit file accepted")
		}
	}
}

func TestGraphQLCauseRESTFailure224(t *testing.T) {
	f := restFake(testHead, nil, nil, nil)
	f.restPR = ""
	install(t, f)
	res := RunGhReviewCheck(7, "o/r", ".", false)
	if res.ReviewState != "VERIFY_FAILED" || !strings.Contains(res.Summary, "primary GraphQL error: gh api graphql failed: graphql down") {
		t.Fatalf("REST failure must retain primary cause: %s", res.Summary)
	}
}

func TestGraphQLCauseRESTInline224(t *testing.T) {
	inline := map[string]any{"id": 77, "user": map[string]any{"login": copilotBot}}
	f := restFake(testHead, nil, [][]any{{inline}}, nil)
	install(t, f)
	res := RunGhReviewCheck(7, "o/r", ".", false)
	if res.ReviewState != "VERIFY_FAILED" || !strings.Contains(res.Summary, "primary GraphQL error: gh api graphql failed: graphql down") {
		t.Fatalf("inline refusal must retain primary cause: %s", res.Summary)
	}
}

func Test224RosterMarkersDistinct(t *testing.T) {
	names := []string{
		"TestResolveSafeGhBinaryRejectsCwdAndWorkspacePlant224", "TestCustomGhBinaryContext224",
		"TestValidateRepoSlug224", "TestValidatePRNumberArg224", "TestValidateOperatorReason224",
		"TestAppendCopilotReviewForceAudit224", "TestGraphQLCauseRESTFailure224", "TestGraphQLCauseRESTInline224",
	}
	seen := map[string]bool{}
	for _, name := range names {
		marker := "not implemented:224.002-T:" + name
		if seen[marker] {
			t.Fatalf("duplicate marker %q", marker)
		}
		seen[marker] = true
	}
}

func topology225Workspace(t *testing.T) string {
	t.Helper()
	ws := filepath.Join(t.TempDir(), strings.ReplaceAll(t.Name(), "/", "_"))
	if err := os.MkdirAll(filepath.Join(ws, ".backlogit", "queue"), 0o755); err != nil {
		t.Fatal(err)
	}
	return ws
}

func topology225Write(t *testing.T, ws, location, id, fields string) {
	t.Helper()
	path := filepath.Join(ws, ".backlogit", location, id+".md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\nid: "+id+"\n"+fields+"---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func topology225Recover(t *testing.T) {
	t.Helper()
	if value := recover(); value != nil {
		marker := "not implemented:225.001-T:" + strings.ReplaceAll(t.Name(), "/", "_")
		if value != marker {
			t.Fatalf("unexpected production panic: %v; want %s", value, marker)
		}
		t.Fatalf("production RED stub panic: %s", marker)
	}
}

func TestEvaluateShipmentSequencing225(t *testing.T) {
	cases := []struct {
		name, status, fields, predecessor, provenance, token string
	}{
		{"genesis", "queued", "", "", "genesis", ""},
		{"declared_root", "queued", "labels: [dag-root]\n", "", "declared_root", ""},
		{"explicit", "queued", "dependencies: [8-S]\n", "shipped", "explicit", ""},
		{"unsequenced", "queued", "", "shipped", "unsequenced", "UNSEQUENCED_SHIPMENT"},
		{"missing_target", "", "", "", "unsequenced", "SHIPMENT_NOT_CLAIMABLE"},
		{"malformed_target", "queued", "", "", "", "SHIPMENT_READINESS_UNAVAILABLE"},
		{"unreadable_target", "queued", "", "", "", "SHIPMENT_READINESS_UNAVAILABLE"},
		{"duplicate_target", "queued", "", "", "", "SHIPMENT_NOT_CLAIMABLE"},
		{"abandoned_target", "abandoned", "", "", "genesis", "SHIPMENT_NOT_CLAIMABLE"},
		{"shipped_target", "shipped", "", "", "genesis", "SHIPMENT_NOT_CLAIMABLE"},
		{"active_target", "active", "", "", "genesis", "SHIPMENT_NOT_CLAIMABLE"},
		{"blocked_target", "blocked", "", "", "genesis", "SHIPMENT_NOT_CLAIMABLE"},
		{"wrong_type_target", "queued", "", "", "", "SHIPMENT_NOT_CLAIMABLE"},
		{"archive_only_target", "shipped", "", "", "", "SHIPMENT_NOT_CLAIMABLE"},
		{"queued_predecessor", "queued", "dependencies: [8-S]\n", "queued", "explicit", "PREDECESSOR_NOT_SHIPPED"},
		{"queued_shipped_predecessor", "queued", "dependencies: [8-S]\n", "shipped", "explicit", "PREDECESSOR_NOT_SHIPPED"},
		{"missing_predecessor", "queued", "dependencies: [8-S]\n", "", "explicit", "PREDECESSOR_NOT_SHIPPED"},
		{"duplicate_predecessor", "queued", "dependencies: [8-S]\n", "shipped", "explicit", "PREDECESSOR_NOT_SHIPPED"},
		{"malformed_predecessor", "queued", "dependencies: [8-S]\n", "shipped", "explicit", "PREDECESSOR_NOT_SHIPPED"},
		{"archived_shipped_predecessor", "queued", "dependencies: [8-S]\n", "archived", "explicit", ""},
		{"archived_abandoned_predecessor", "queued", "dependencies: [8-S]\n", "abandoned", "explicit", "PREDECESSOR_NOT_SHIPPED"},
		{"done_task_predecessor", "queued", "dependencies: [8.001-T]\n", "", "explicit", ""},
		{"queued_task_predecessor", "queued", "dependencies: [8.001-T]\n", "", "explicit", "PREDECESSOR_NOT_SHIPPED"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := topology225Workspace(t)
			if tc.status != "" {
				kind, location := "shipment", "queue"
				if tc.name == "wrong_type_target" {
					kind = "task"
				}
				if tc.name == "archive_only_target" {
					location = "archive"
				}
				topology225Write(t, ws, location, "9-S", "artifact_type: "+kind+"\nstatus: "+tc.status+"\n"+tc.fields)
			}
			switch tc.name {
			case "malformed_target":
				topology225Write(t, ws, "queue", "9-S", "status: [\n")
			case "unreadable_target":
				// A directory at the record path is portable, unlike permission-bit tests on Windows.
				if err := os.Rename(filepath.Join(ws, ".backlogit", "queue", "9-S.md"), filepath.Join(ws, ".backlogit", "queue", "record.saved")); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(filepath.Join(ws, ".backlogit", "queue", "9-S.md"), 0o755); err != nil {
					t.Fatal(err)
				}
			case "duplicate_target":
				topology225Write(t, ws, "archive", "9-S", "artifact_type: shipment\nstatus: shipped\n")
			}
			if tc.predecessor != "" {
				location := "archive"
				if tc.predecessor == "queued" || tc.name == "queued_shipped_predecessor" {
					location = "queue"
				}
				topology225Write(t, ws, location, "8-S", "artifact_type: shipment\nstatus: "+tc.predecessor+"\narchived_status: shipped\n")
			}
			switch tc.name {
			case "duplicate_predecessor":
				topology225Write(t, ws, "queue", "8-S", "artifact_type: shipment\nstatus: queued\n")
			case "malformed_predecessor":
				topology225Write(t, ws, "archive", "8-S", "status: [\n")
			case "done_task_predecessor":
				topology225Write(t, ws, "queue", "8.001-T", "artifact_type: task\nstatus: done\n")
			case "queued_task_predecessor":
				topology225Write(t, ws, "queue", "8.001-T", "artifact_type: task\nstatus: queued\n")
			}
			defer topology225Recover(t)
			provenance, check := EvaluateShipmentSequencingAndReadiness(ws, "9-S", "pre_claim")
			if tc.provenance != "" && provenance != tc.provenance {
				t.Errorf("provenance = %q, want %q", provenance, tc.provenance)
			}
			wantStatus := "pass"
			if tc.token != "" {
				wantStatus = "blocked"
			}
			if check.Name != "shipment_readiness" || check.Status != wantStatus || check.Token != tc.token {
				t.Fatalf("readiness = %+v; want %s/%s", check, wantStatus, tc.token)
			}
		})
	}
}

func TestEvaluateActiveShipment225(t *testing.T) {
	cases := []struct{ name, phase, target, other, status, token string }{
		{"pre_claim_clean", "pre_claim", "queued", "", "pass", ""},
		{"pre_claim_shipped", "pre_claim", "queued", "shipped", "pass", ""},
		{"pre_claim_abandoned", "pre_claim", "queued", "abandoned", "pass", ""},
		{"pre_claim_blocked_target", "pre_claim", "blocked", "", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"pre_claim_unknown_target", "pre_claim", "unknown", "", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"pre_claim_blocked_other", "pre_claim", "queued", "blocked", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"pre_claim_unknown_other", "pre_claim", "queued", "unknown", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"pre_claim_active", "pre_claim", "queued", "active", "blocked", "PRECLAIM_ACTIVE_SHIPMENT_PRESENT"},
		{"post_claim_unobserved", "post_claim", "queued", "", "retry_required", "CLAIM_NOT_OBSERVED"},
		{"post_claim_target_active", "post_claim", "active", "", "pass", ""},
		{"post_claim_blocked_other", "post_claim", "active", "blocked", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"post_claim_unknown_other", "post_claim", "active", "unknown", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"lifecycle_target_active", "lifecycle", "active", "", "pass", ""},
		{"lifecycle_blocked_other", "lifecycle", "active", "blocked", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"lifecycle_unknown_other", "lifecycle", "active", "unknown", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"post_claim_wrong_active", "post_claim", "queued", "active", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"lifecycle_wrong_active", "lifecycle", "queued", "active", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"post_claim_multiple", "post_claim", "active", "active", "blocked", "MULTIPLE_ACTIVE_SHIPMENTS"},
		{"lifecycle_multiple", "lifecycle", "active", "active", "blocked", "MULTIPLE_ACTIVE_SHIPMENTS"},
		{"lifecycle_zero_active", "lifecycle", "queued", "", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"ambient_zero", "ambient", "queued", "", "pass", ""},
		{"ambient_blocked_other", "ambient", "queued", "blocked", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"ambient_unknown_other", "ambient", "queued", "unknown", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"ambient_wrong_active", "ambient", "queued", "active", "blocked", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"},
		{"ambient_multiple", "ambient", "active", "active", "blocked", "MULTIPLE_ACTIVE_SHIPMENTS"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := topology225Workspace(t)
			topology225Write(t, ws, "queue", "9-S", "artifact_type: shipment\nstatus: "+tc.target+"\n")
			if tc.other != "" {
				topology225Write(t, ws, "queue", "8-S", "artifact_type: shipment\nstatus: "+tc.other+"\n")
			}
			defer topology225Recover(t)
			check := EvaluateActiveShipmentInvariant(ws, "9-S", tc.phase)
			if check.Name != "active_shipment_invariant" || check.Status != tc.status || check.Token != tc.token {
				t.Fatalf("active invariant = %+v; want %s/%s", check, tc.status, tc.token)
			}
		})
	}
}

func TestEvaluateActiveShipmentAmbientWithoutBacklogLayout(t *testing.T) {
	// A workspace with a cleanly resolved but queue/archive-less backlog (e.g. backlog-md) must not block ambient
	// hook runs, while claim-bound phases still fail closed without shipment evidence.
	for _, tc := range []struct{ phase, status string }{
		{"ambient", "pass"},
		{"pre_claim", "blocked"},
		{"post_claim", "blocked"},
		{"lifecycle", "blocked"},
	} {
		t.Run(tc.phase, func(t *testing.T) {
			ws := t.TempDir()
			check := EvaluateActiveShipmentInvariant(ws, "", tc.phase)
			if check.Status != tc.status {
				t.Fatalf("%s without a backlog layout = %+v; want %s", tc.phase, check, tc.status)
			}
		})
	}
}

func Test242002TMatchCanonicalClosureFilenamePrefersPostMergeForm(t *testing.T) {
	legacy, feature, inBranch, ok := MatchCanonicalClosureFilename("242-S-235-F-post-merge-closure.md")
	if !ok || legacy != "242-S" || feature != "235-F" || inBranch {
		t.Fatalf("post-merge match = %q %q %v %v", legacy, feature, inBranch, ok)
	}
	branch, feature, inBranch, ok := MatchCanonicalClosureFilename("242-S-235-F-closure.md")
	if !ok || branch != "242-S" || feature != "235-F" || !inBranch {
		t.Fatalf("in-branch match = %q %q %v %v", branch, feature, inBranch, ok)
	}
	if _, _, _, ok := MatchCanonicalClosureFilename("242-S-235-F-post-merge-closure.md.exe"); ok {
		t.Fatal("suffix spoof must not match")
	}
}

func Test242002TValidateClosureBundleBytesLegacyAndInBranch(t *testing.T) {
	sha := strings.Repeat("a", 40)
	baseClosure := "---\n" +
		"shipment_id: \"242-S\"\nfeature_id: \"235-F\"\n" +
		"closure_status: \"READY\"\ncompaction_status: \"done\"\n"
	legacyEvidence := []byte(`{"shipment_id":"242-S","feature_id":"235-F","phase":"post_close","merge_commit_sha":"` + sha + `","close_path":"cascade","selected_close_path":"cascade","post_close":{"postcondition_verdict":"pass"}}`)
	legacy := ValidateClosureBundleBytes("242-S-235-F-post-merge-closure.md",
		[]byte(baseClosure+`merge_commit_sha: "`+sha+`"`+"\nclose_path: \"cascade\"\nclose_evidence: \"docs/closure/evidence/242-S-235-F-close-evidence.json\"\n---\n"),
		legacyEvidence, nil, "242-S")
	if !legacy.Passed {
		t.Fatalf("legacy closure rejected: %v", legacy.Violations)
	}

	inBranchClosure := []byte(baseClosure +
		"closure_mode: \"in_branch\"\nlast_code_affecting_head: \"" + sha + "\"\nmerge_commit_sha: null\n" +
		"close_path: \"safe_close\"\nclose_evidence: \"docs/closure/evidence/242-S-235-F-close-evidence.json\"\n---\n")
	inBranchEvidence := []byte(`{"shipment_id":"242-S","feature_id":"235-F","phase":"post_close","closure_mode":"in_branch","last_code_affecting_head":"` + sha + `","merge_commit_sha":null,"close_path":"safe_close","selected_close_path":"safe_close","post_close":{"postcondition_verdict":"pass"}}`)
	archived := []byte("---\nid: 242-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n")
	valid := ValidateClosureBundleBytes("242-S-235-F-closure.md", inBranchClosure, inBranchEvidence, archived, "242-S")
	if !valid.Passed || !valid.IsInBranch || valid.LastCodeAffectingHead != sha {
		t.Fatalf("in-branch closure rejected: %+v", valid)
	}
	for name, mutate := range map[string]func([]byte, []byte) ([]byte, []byte){
		"closure mode absent": func(c, e []byte) ([]byte, []byte) {
			return []byte(strings.Replace(string(c), "closure_mode: \"in_branch\"\n", "", 1)), e
		},
		"evidence mode absent": func(c, e []byte) ([]byte, []byte) {
			return c, []byte(strings.Replace(string(e), `"closure_mode":"in_branch",`, "", 1))
		},
		"closure mode incorrect": func(c, e []byte) ([]byte, []byte) {
			return []byte(strings.Replace(string(c), `closure_mode: "in_branch"`, `closure_mode: "split"`, 1)), e
		},
		"evidence mode incorrect": func(c, e []byte) ([]byte, []byte) {
			return c, []byte(strings.Replace(string(e), `"closure_mode":"in_branch"`, `"closure_mode":"split"`, 1))
		},
		"postcondition": func(c, e []byte) ([]byte, []byte) {
			return c, []byte(strings.Replace(string(e), `"postcondition_verdict":"pass"`, `"postcondition_verdict":"fail"`, 1))
		},
		"merge SHA fabricated": func(c, e []byte) ([]byte, []byte) {
			return []byte(strings.Replace(string(c), "merge_commit_sha: null", `merge_commit_sha: "`+sha+`"`, 1)), e
		},
		"anchor mismatch": func(c, e []byte) ([]byte, []byte) {
			return c, []byte(strings.Replace(string(e), `"last_code_affecting_head":"`+sha+`"`, `"last_code_affecting_head":"`+strings.Repeat("b", 40)+`"`, 1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			closure, evidence := mutate(inBranchClosure, inBranchEvidence)
			if got := ValidateClosureBundleBytes("242-S-235-F-closure.md", closure, evidence, archived, "242-S"); got.Passed {
				t.Fatalf("invalid in-branch bundle passed: %+v", got)
			}
		})
	}
}

func Test242002TClassifyAndScanIgnoreNonRegularClosureEntries(t *testing.T) {
	dir := t.TempDir()
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "target.md"), []byte("---\nclosure_status: READY\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "242-S-235-F-closure.md")
	if err := os.Symlink(filepath.Join(target, "target.md"), link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	discovery, err := ClassifyClosureCandidates(dir, "242-S")
	if err != nil || discovery.Outcome != "absent" {
		t.Fatalf("symlink must be ignored: %+v %v", discovery, err)
	}
	if open, err := ScanOpenClosureConditions(dir); err != nil || len(open) != 0 {
		t.Fatalf("symlink must be ignored by scan: %+v %v", open, err)
	}
}

func Test242002TVerifyCombinedInBranchClosureProofUsesCommittedHEAD(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "baseline")
	base, _ := hermeticGit(t, ws, "rev-parse", "HEAD")
	hermeticGit(t, ws, "remote", "add", "origin", "https://example.invalid/repo.git")
	hermeticGit(t, ws, "update-ref", "refs/remotes/origin/main", strings.TrimSpace(base))

	hermeticGit(t, ws, "switch", "-c", "feat/closure-proof")
	queue := filepath.Join(ws, ".backlogit", "queue", "242-S.md")
	if err := os.MkdirAll(filepath.Dir(queue), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(queue, []byte("---\nid: 242-S\nartifact_type: shipment\nstatus: active\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hermeticGit(t, ws, "add", queue)
	hermeticGit(t, ws, "commit", "-m", "stage shipment")

	// Phase 2 data in the working tree is deliberately insufficient for lifecycle admission.
	archive := filepath.Join(ws, ".backlogit", "archive", "242-S.md")
	closurePath := filepath.Join(ws, "docs", "closure", "242-S-235-F-closure.md")
	evidencePath := filepath.Join(ws, "docs", "closure", "evidence", "242-S-235-F-close-evidence.json")
	sha, _ := hermeticGit(t, ws, "rev-parse", "HEAD")
	sha = strings.TrimSpace(sha)
	for path, content := range map[string]string{
		archive: "---\nid: 242-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n",
		closurePath: "---\nshipment_id: \"242-S\"\nfeature_id: \"235-F\"\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n" +
			"closure_mode: \"in_branch\"\nlast_code_affecting_head: \"" + sha + "\"\nmerge_commit_sha: null\nclose_path: \"safe_close\"\nclose_evidence: \"docs/closure/evidence/242-S-235-F-close-evidence.json\"\n---\n",
		evidencePath: `{"shipment_id":"242-S","feature_id":"235-F","phase":"post_close","closure_mode":"in_branch","last_code_affecting_head":"` + sha + `","merge_commit_sha":null,"selected_close_path":"safe_close","close_path":"safe_close","post_close":{"postcondition_verdict":"pass"}}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(queue); err != nil {
		t.Fatal(err)
	}
	pending := VerifyCombinedInBranchClosureProof(ws, ".backlogit", "242-S", "combined")
	if pending.Status == "pass" || pending.Token != TokenCombinedInBranchClosurePending {
		t.Fatalf("uncommitted Phase 2 must not pass: %+v", pending)
	}

	hermeticGit(t, ws, "add", ".backlogit", "docs/closure")
	hermeticGit(t, ws, "commit", "-m", "close in branch")
	passed := VerifyCombinedInBranchClosureProof(ws, ".backlogit", "242-S", "combined")
	if passed.Status != "pass" {
		t.Fatalf("committed Phase 3 rejected: %+v", passed)
	}
	hermeticGit(t, ws, "update-ref", "-d", "refs/remotes/origin/main")
	unfetched := VerifyCombinedInBranchClosureProof(ws, ".backlogit", "242-S", "combined")
	if unfetched.Status != "blocked" || unfetched.Token != TokenStagingManifestNotOnMain {
		t.Fatalf("unfetched origin must fail closed: %+v", unfetched)
	}
}

func Test242002TCombinedLifecycleAdmissionFollowsClosurePhases(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "baseline")
	base, _ := hermeticGit(t, ws, "rev-parse", "HEAD")
	hermeticGit(t, ws, "remote", "add", "origin", "https://example.invalid/repo.git")
	hermeticGit(t, ws, "update-ref", "refs/remotes/origin/main", strings.TrimSpace(base))
	hermeticGit(t, ws, "switch", "-c", "feat/test")

	topology225Write(t, ws, "queue", "242-S", "artifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/test\n")
	hermeticGit(t, ws, "add", ".")
	hermeticGit(t, ws, "commit", "-m", "stage shipment")

	phaseOne, _ := hermeticGit(t, ws, "rev-parse", "HEAD")
	for name, check := range map[string]TopologyCheck{
		"staging": EvaluatePRModeStagingAdmission(ws, "242-S", "lifecycle", "combined"),
		"active":  EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "lifecycle", "combined"),
	} {
		if check.Status != "pass" {
			t.Fatalf("Phase 1 %s check = %+v, want pass", name, check)
		}
	}
	if check := EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "ambient", "combined"); check.Status != "pass" {
		t.Fatalf("Phase 1 ambient active check = %+v, want pass", check)
	}

	queue := filepath.Join(ws, ".backlogit", "queue", "242-S.md")
	archive := filepath.Join(ws, ".backlogit", "archive", "242-S.md")
	if err := os.MkdirAll(filepath.Dir(archive), 0o755); err != nil {
		t.Fatal(err)
	}
	archiveRaw := []byte("---\nid: 242-S\nartifact_type: shipment\nstatus: archived\narchived_status: shipped\n---\n")
	if err := os.WriteFile(archive, archiveRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(queue); err != nil {
		t.Fatal(err)
	}
	for name, check := range map[string]TopologyCheck{
		"pr_mode_staging_admission": EvaluatePRModeStagingAdmission(ws, "242-S", "lifecycle", "combined"),
		"active_shipment_invariant": EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "lifecycle", "combined"),
	} {
		if check.Status != "blocked" || check.Token != TokenCombinedInBranchClosurePending || check.Name != name {
			t.Fatalf("Phase 2 %s check = %+v, want blocked pending preserving name", name, check)
		}
	}
	if check := EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "ambient", "combined"); check.Status != "blocked" ||
		check.Token != TokenCombinedInBranchClosurePending || check.Name != "active_shipment_invariant" {
		t.Fatalf("Phase 2 ambient active check = %+v, want blocked pending preserving name", check)
	}

	closurePath := filepath.Join(ws, "docs", "closure", "242-S-235-F-closure.md")
	evidencePath := filepath.Join(ws, "docs", "closure", "evidence", "242-S-235-F-close-evidence.json")
	sha := strings.TrimSpace(phaseOne)
	closure := "---\nshipment_id: \"242-S\"\nfeature_id: \"235-F\"\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n" +
		"closure_mode: \"in_branch\"\nlast_code_affecting_head: \"" + sha + "\"\nmerge_commit_sha: null\nclose_path: \"safe_close\"\nclose_evidence: \"docs/closure/evidence/242-S-235-F-close-evidence.json\"\n---\n"
	evidence := `{"shipment_id":"242-S","feature_id":"235-F","phase":"post_close","closure_mode":"in_branch","last_code_affecting_head":"` + sha + `","merge_commit_sha":null,"selected_close_path":"safe_close","close_path":"safe_close","post_close":{"postcondition_verdict":"pass"}}`
	for path, raw := range map[string][]byte{
		closurePath:  []byte(closure),
		evidencePath: []byte(evidence),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hermeticGit(t, ws, "add", ".backlogit", "docs/closure")
	hermeticGit(t, ws, "commit", "-m", "close in branch")

	for name, check := range map[string]TopologyCheck{
		"staging":          EvaluatePRModeStagingAdmission(ws, "242-S", "lifecycle", "combined"),
		"active lifecycle": EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "lifecycle", "combined"),
		"active ambient":   EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "ambient", "combined"),
	} {
		if check.Status != "pass" {
			t.Fatalf("Phase 3 %s check = %+v, want pass", name, check)
		}
	}
}

func Test242002TCombinedPhaseOneRequiresFetchedOrigin(t *testing.T) {
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "baseline")
	hermeticGit(t, ws, "switch", "-c", "feat/no-origin")
	topology225Write(t, ws, "queue", "242-S", "artifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/no-origin\n")
	hermeticGit(t, ws, "add", ".")
	hermeticGit(t, ws, "commit", "-m", "queue shipment")

	for name, check := range map[string]TopologyCheck{
		"staging": EvaluatePRModeStagingAdmission(ws, "242-S", "lifecycle", "combined"),
		"active":  EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "lifecycle", "combined"),
	} {
		if check.Status != "blocked" || check.Token != TokenStagingManifestNotOnMain {
			t.Fatalf("unfetched Phase 1 %s check = %+v, want %s", name, check, TokenStagingManifestNotOnMain)
		}
	}
}

func Test242002TCombinedPhaseOneRejectsSemanticAndManifestDrift(t *testing.T) {
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "baseline")
	base, _ := hermeticGit(t, ws, "rev-parse", "HEAD")
	hermeticGit(t, ws, "remote", "add", "origin", "https://example.invalid/repo.git")
	hermeticGit(t, ws, "update-ref", "refs/remotes/origin/main", strings.TrimSpace(base))
	hermeticGit(t, ws, "switch", "-c", "feat/wrong")
	topology225Write(t, ws, "queue", "242-S", "artifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/expected\n")
	hermeticGit(t, ws, "add", ".")
	hermeticGit(t, ws, "commit", "-m", "queue shipment")
	branch := EvaluatePRModeStagingAdmission(ws, "242-S", "lifecycle", "combined")
	if branch.Status != "blocked" || branch.Token != TokenBranchMismatch {
		t.Fatalf("branch drift admitted: %+v", branch)
	}
	hermeticGit(t, ws, "branch", "-m", "feat/expected")
	queue := filepath.Join(ws, ".backlogit", "queue", "242-S.md")
	if err := os.WriteFile(queue, []byte("---\nid: 242-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/expected\n  dirty: true\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirty := EvaluatePRModeStagingAdmission(ws, "242-S", "lifecycle", "combined")
	if dirty.Status != "blocked" || dirty.Token != TokenStagingManifestNotOnMain {
		t.Fatalf("dirty manifest admitted: %+v", dirty)
	}
}

func Test242002TEvaluateActiveShipmentInvariantWithPRModeUsesCombinedProof(t *testing.T) {
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "baseline")
	hermeticGit(t, ws, "switch", "-c", "feat/no-origin")
	topology225Write(t, ws, "queue", "242-S", "artifact_type: shipment\nstatus: active\ncustom_fields:\n  implementation_branch: feat/no-origin\n")
	hermeticGit(t, ws, "add", ".")
	hermeticGit(t, ws, "commit", "-m", "queue shipment")
	check := EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "lifecycle", "combined")
	if check.Status != "blocked" || check.Token != TokenStagingManifestNotOnMain {
		t.Fatalf("combined lifecycle without origin must block: %+v", check)
	}
	if got := EvaluateActiveShipmentInvariantWithPRMode(ws, "242-S", "pre_claim", "split"); got.Status != "blocked" {
		t.Fatalf("split pre_claim unexpectedly admitted staged shipment: %+v", got)
	}
}

func TestEvaluateDetectBefore225(t *testing.T) {
	for _, tc := range []struct{ name, location, status, kind, shipmentStatus, token string }{
		{"clean", "queue", "queued", "task", "queued", ""},
		{"active_task", "queue", "active", "task", "queued", "SHIPMENT_STATE_INCONSISTENT"},
		{"done_task", "queue", "done", "task", "queued", "SHIPMENT_STATE_INCONSISTENT"},
		{"archive_done", "archive", "done", "task", "queued", "SHIPMENT_STATE_INCONSISTENT"},
		{"archive_completed", "archive", "archived", "task", "queued", "SHIPMENT_STATE_INCONSISTENT"},
		{"active_feature_excluded", "queue", "active", "feature", "queued", ""},
		{"claimed_shipment", "queue", "active", "task", "active", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := topology225Workspace(t)
			id := "9.001-T"
			if tc.kind == "feature" {
				id = "9-F"
			}
			topology225Write(t, ws, "queue", "9-S", "artifact_type: shipment\nstatus: "+tc.shipmentStatus+"\ncustom_fields:\n  items: ["+id+"]\n")
			topology225Write(t, ws, tc.location, id, "artifact_type: "+tc.kind+"\nstatus: "+tc.status+"\narchived_status: done\n")
			defer topology225Recover(t)
			check := EvaluateDetectBeforeConsistency(ws, "9-S", "pre_claim")
			wantStatus := "pass"
			if tc.token != "" {
				wantStatus = "blocked"
			}
			if check.Name != "detect_before_consistency" || check.Status != wantStatus || check.Token != tc.token {
				t.Fatalf("consistency = %+v; want %s/%s", check, wantStatus, tc.token)
			}
		})
	}
}

func TestEvaluateWorktreeTopology225(t *testing.T) {
	for _, name := range []string{"outside_git", "single", "command_failure", "empty", "malformed", "unmarked_spike", "valid_stage", "expired_stage", "wrong_owner", "implementation_mutation"} {
		t.Run(name, func(t *testing.T) {
			ws := topology225Workspace(t)
			extra := filepath.Join(ws, "spike-extra")
			if err := os.MkdirAll(filepath.Join(extra, ".gsd"), 0o755); err != nil {
				t.Fatal(err)
			}
			if name == "valid_stage" || name == "expired_stage" || name == "wrong_owner" || name == "implementation_mutation" {
				owner, expires := "stage", time.Now().UTC().Add(time.Hour)
				if name == "expired_stage" {
					expires = time.Now().UTC().Add(-time.Hour)
				}
				if name == "wrong_owner" {
					owner = "ship"
				}
				marker := "owner: " + owner + "\npurpose: spike\nexpires_at: " + expires.Format(time.RFC3339) + "\n"
				if err := os.WriteFile(filepath.Join(extra, ".gsd", "stage-worktree-marker.yaml"), []byte(marker), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			reader := func(string) (string, error) {
				switch name {
				case "command_failure":
					return "", fmt.Errorf("git worktree list failed")
				case "empty":
					return "", nil
				case "malformed":
					return "not porcelain", nil
				}
				output := "worktree " + filepath.ToSlash(ws) + "\nHEAD " + strings.Repeat("a", 40) + "\nbranch refs/heads/feat/nine\n\n"
				if name != "single" {
					output += "worktree " + filepath.ToSlash(extra) + "\nHEAD " + strings.Repeat("a", 40) + "\nbranch refs/heads/spike/example\n\n"
				}
				return output, nil
			}
			statusReader := func(string) (string, error) {
				if name == "implementation_mutation" {
					return "?? internal/new.go\n", nil
				}
				return "", nil
			}
			defer topology225Recover(t)
			if name == "outside_git" {
				// Stop Git discovering the enclosing checkout when scratch lives inside it.
				if err := os.WriteFile(filepath.Join(ws, ".git"), []byte("gitdir: missing-git-directory\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				check := EvaluateWorktreeTopology(ws)
				if check.Name != "worktree_topology" || check.Status != "blocked" || check.Token != "WORKTREE_TOPOLOGY_UNAVAILABLE" {
					t.Fatalf("non-repository worktree topology must fail closed: %+v", check)
				}
				return
			}
			check := evaluateWorktreeTopologyWithReaders(ws, reader, statusReader)
			wantStatus, wantToken := "blocked", "WORKTREE_TOPOLOGY_BLOCKED"
			switch name {
			case "single", "valid_stage":
				wantStatus, wantToken = "pass", ""
			case "command_failure", "empty", "malformed":
				wantToken = "WORKTREE_TOPOLOGY_UNAVAILABLE"
			}
			if check.Name != "worktree_topology" || check.Status != wantStatus || check.Token != wantToken {
				t.Fatalf("worktree topology = %+v; want %s/%s", check, wantStatus, wantToken)
			}
		})
	}
}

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
			"id":         "101",
			"state":      "COMMENTED",
			"body":       "- [high] Fix SQL injection in query builder",
			"user":       map[string]any{"login": "copilot-pull-request-reviewer[bot]"},
			"commit_oid": testHead,
		},
	}
	res := EvaluateReviewPayload(42, reviews, nil, true, ReviewMeta{HeadRefOID: testHead})
	if res.Passed || res.UnresolvedBlocking != 1 {
		t.Fatalf("expected blocking review finding to fail gate, got %+v", res)
	}
}

const (
	testHead   = "headsha0000000000000000000000000000000001"
	testStale  = "oldsha00000000000000000000000000000000002"
	copilotBot = "copilot-pull-request-reviewer[bot]"
)

func cpReview(id string, dbID int, state, commit, body string) map[string]any {
	return map[string]any{
		"id": id, "database_id": strconv.Itoa(dbID), "state": state, "commit_oid": commit, "body": body,
		"user": map[string]any{"login": copilotBot},
	}
}

func cpInline(id, body string, resolved bool) map[string]any {
	return map[string]any{
		"id": id, "thread_id": "T-" + id, "body": body, "is_resolved": resolved, "source": "inline_thread",
		"path": "a.go", "line": 3, "user": map[string]any{"login": copilotBot},
	}
}

func issueComment(dbID int, assoc, body string) map[string]any {
	return map[string]any{
		"database_id": strconv.Itoa(dbID), "author_association": assoc, "body": body,
		"author": map[string]any{"login": "someone"},
	}
}

const detailsBody = `Overview

<details>
<summary><strong>2 previously missed issues</strong></summary>

<details><summary>a.go:10 nil pointer dereference</summary>Check err first.</details>
<details><summary>b.go:20 unchecked error</summary>Return it.</details>
</details>
`

func TestEvaluateMissingHeadFailsClosed(t *testing.T) {
	res := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 1, "COMMENTED", testHead, "")}, nil, true, ReviewMeta{})
	if res.Passed || res.ReviewState != "VERIFY_FAILED" {
		t.Fatalf("expected VERIFY_FAILED, got %+v", res)
	}
}

func TestEvaluateStaleReviewAndPendingRequestWait(t *testing.T) {
	stale := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 1, "COMMENTED", testStale, "")}, nil, false, ReviewMeta{HeadRefOID: testHead})
	if stale.Passed || stale.ReviewState != "WAITING_FOR_REVIEW" || stale.CurrentHeadReviewed {
		t.Fatalf("stale review must wait, got %+v", stale)
	}
	pending := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 1, "COMMENTED", testHead, "")}, nil, false, ReviewMeta{HeadRefOID: testHead, CopilotRequested: true})
	if pending.Passed || pending.ReviewState != "WAITING_FOR_REVIEW" || !pending.CopilotReviewPending {
		t.Fatalf("pending re-review request must wait, got %+v", pending)
	}
	pendingState := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 1, "PENDING", testHead, "")}, nil, false, ReviewMeta{HeadRefOID: testHead})
	if pendingState.Passed || pendingState.ReviewState != "WAITING_FOR_REVIEW" {
		t.Fatalf("PENDING review is not completion, got %+v", pendingState)
	}
}

func TestEvaluateAutoEngagement(t *testing.T) {
	na := EvaluateReviewPayload(1, nil, nil, false, ReviewMeta{HeadRefOID: testHead})
	if !na.Passed || na.ReviewState != "NOT_APPLICABLE" {
		t.Fatalf("auto with no Copilot must be NOT_APPLICABLE, got %+v", na)
	}
	req := EvaluateReviewPayload(1, nil, nil, false, ReviewMeta{HeadRefOID: testHead, CopilotRequested: true})
	if req.Passed || req.ReviewState != "WAITING_FOR_REVIEW" {
		t.Fatalf("auto with Copilot requested must wait, got %+v", req)
	}
	required := EvaluateReviewPayload(1, nil, nil, true, ReviewMeta{HeadRefOID: testHead})
	if required.Passed || required.ReviewState != "WAITING_FOR_REVIEW" {
		t.Fatalf("required with no review must wait, got %+v", required)
	}
	ok := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 1, "APPROVED", strings.ToUpper(testHead), "")}, nil, false, ReviewMeta{HeadRefOID: testHead})
	if !ok.Passed || !ok.CurrentHeadReviewed || ok.ReviewState != "APPROVED" {
		t.Fatalf("current-head clean review must pass, got %+v", ok)
	}
}

func TestEvaluateEveryUnresolvedInlineThreadBlocks(t *testing.T) {
	rv := []map[string]any{cpReview("R1", 1, "COMMENTED", testHead, "")}
	res := EvaluateReviewPayload(1, rv, []map[string]any{cpInline("C1", "minor optional formatting nit", false)}, false, ReviewMeta{HeadRefOID: testHead})
	if res.Passed || res.UnresolvedBlocking != 1 || res.ReviewState != "UNRESOLVED_THREADS" || !res.Findings[0].IsBlocking {
		t.Fatalf("low-severity unresolved inline thread must block, got %+v", res)
	}
	resolved := EvaluateReviewPayload(1, rv, []map[string]any{cpInline("C1", "minor optional formatting nit", true)}, false, ReviewMeta{HeadRefOID: testHead})
	if !resolved.Passed {
		t.Fatalf("resolved thread must not block, got %+v", resolved)
	}
}

func TestParseStructuredBodyFindingsDetailsAndSuppressed(t *testing.T) {
	got := ParseStructuredBodyFindings("R1", copilotBot, detailsBody)
	if len(got) != 2 || !got[0].IsBlocking || got[0].Source != "review_body" || !strings.Contains(got[0].Body, "a.go:10") || !strings.Contains(got[1].Body, "b.go:20") {
		t.Fatalf("expected 2 blocking previously-missed findings, got %+v", got)
	}
	suppressed := "Looks fine.\n\n### Suppressed comments (2)\n\n- `x.go:5` first suppressed\n- `y.go:9` second suppressed\n\n### Other\n- not a finding\n"
	got = ParseStructuredBodyFindings("R2", copilotBot, suppressed)
	if len(got) != 2 || !strings.Contains(got[1].Body, "y.go:9") {
		t.Fatalf("expected 2 suppressed findings, got %+v", got)
	}
	if clean := ParseStructuredBodyFindings("R3", copilotBot, "0 open findings\n<details><summary><strong>0 previously missed issues</strong></summary></details>"); len(clean) != 0 {
		t.Fatalf("empty previously-missed section yields no findings, got %+v", clean)
	}
}

func TestOpenFindingsDetailsFollowedByPreviouslyMissedDetails(t *testing.T) {
	body := `<details>
<summary>1 open finding</summary>
<details><summary>a.go:10 open issue</summary>Fix the open issue.</details>
</details>
<details>
<summary>1 previously missed issue</summary>
<details><summary>b.go:20 missed issue</summary>Fix the missed issue.</details>
</details>`
	got := ParseStructuredBodyFindingsWithAnchors("R1", copilotBot, body, nil)
	if len(got) != 2 || !strings.Contains(got[0].Body, "a.go:10") || !strings.Contains(got[1].Body, "b.go:20") {
		t.Fatalf("expected one open and one previously missed finding, got %+v", got)
	}
}

func TestEvaluateBodyFindingDisposition(t *testing.T) {
	rv := []map[string]any{cpReview("PRR_node1", 4123456789, "COMMENTED", testHead, detailsBody)}
	eval := func(ics ...map[string]any) ReviewCheckResult {
		return EvaluateReviewPayload(1, rv, nil, false, ReviewMeta{HeadRefOID: testHead, IssueComments: ics})
	}
	trustedComment := func(assoc, body string) map[string]any {
		comment := issueComment(1, assoc, body)
		comment["author_type"] = "User"
		comment["author_permission"] = "admin"
		return comment
	}
	if r := eval(); r.Passed || r.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS" || r.UnresolvedBlocking != 2 {
		t.Fatalf("undispositioned body findings must block, got %+v", r)
	}
	for _, assoc := range []string{"NONE", "CONTRIBUTOR", "FIRST_TIME_CONTRIBUTOR", ""} {
		if r := eval(issueComment(1, assoc, "Copilot-Review-Body-Disposition: 4123456789")); r.Passed {
			t.Fatalf("untrusted association %q must not disposition", assoc)
		}
	}
	if r := eval(issueComment(1, "OWNER", "Copilot-Review-Body-Disposition: 999")); r.Passed {
		t.Fatal("marker for another review id must not disposition")
	}
	for _, assoc := range []string{"OWNER", "MEMBER", "COLLABORATOR"} {
		r := eval(trustedComment(assoc, "notes\ncopilot-review-body-disposition: 7, 4123456789\n"))
		if !r.Passed || r.UnresolvedBlocking != 0 || r.ResolvedCount != 2 {
			t.Fatalf("trusted %s marker must disposition, got %+v", assoc, r)
		}
	}
	if r := eval(trustedComment("MEMBER", "Copilot-Review-Body-Disposition: PRR_node1")); !r.Passed {
		t.Fatalf("node id marker must disposition, got %+v", r)
	}
}

func TestEffectivePermissionDispositionMarkerVerification(t *testing.T) {
	const marker = "224.001-T:TestEffectivePermissionDispositionMarkerVerification"
	defer recoverHarnessStub(t, marker)

	reviews := []map[string]any{cpReview("R1", 22, "COMMENTED", testHead, detailsBody)}
	cases := []struct {
		assoc, authorType, login, permission, want string
	}{
		{"MEMBER", "User", "alice", "read", "UNDISPOSITIONED_BODY_FINDINGS"},
		{"COLLABORATOR", "User", "alice", "triage", "UNDISPOSITIONED_BODY_FINDINGS"},
		{"MEMBER", "User", "alice", "write", "COMMENTED"},
		{"COLLABORATOR", "User", "alice", "maintain", "COMMENTED"},
		{"OWNER", "User", "alice", "admin", "COMMENTED"},
		{"MEMBER", "User", "alice", "", "VERIFY_FAILED"},
		{"MEMBER", "", "alice", "write", "UNDISPOSITIONED_BODY_FINDINGS"},
		{"MEMBER", "Bot", "alice", "write", "UNDISPOSITIONED_BODY_FINDINGS"},
		{"MEMBER", "Mannequin", "alice", "write", "UNDISPOSITIONED_BODY_FINDINGS"},
		{"MEMBER", "Organization", "alice", "write", "UNDISPOSITIONED_BODY_FINDINGS"},
		{"MEMBER", "User", copilotBot, "write", "UNDISPOSITIONED_BODY_FINDINGS"},
	}
	for _, tc := range cases {
		comment := issueComment(1, tc.assoc, "Copilot-Review-Body-Disposition: 22")
		comment["author_type"] = tc.authorType
		comment["author"] = map[string]any{"login": tc.login}
		if tc.permission != "" {
			comment["author_permission"] = tc.permission
		}
		meta := ReviewMeta{HeadRefOID: testHead, IssueComments: []map[string]any{comment}}
		trustedDispositionsWithMeta(meta)
		got := EvaluateReviewPayload(1, reviews, nil, false, meta)
		if got.ReviewState != tc.want || got.Passed != (tc.want == "COMMENTED") {
			t.Errorf("%+v: got %+v", tc, got)
		}
	}
	comment := issueComment(1, "MEMBER", "Copilot-Review-Body-Disposition: 22")
	comment["author_type"] = "User"
	meta := ReviewMeta{HeadRefOID: testHead, IssueComments: []map[string]any{comment}, PermissionVerificationFailed: true, PermissionVerificationError: "lookup failed"}
	if got := EvaluateReviewPayload(1, reviews, nil, false, meta); got.ReviewState != "VERIFY_FAILED" {
		t.Errorf("failed lookup must fail closed: %+v", got)
	}
	meta.PermissionVerificationFailed = false
	meta.AuthorPermissions = map[string]string{"someone": "write"}
	if got := EvaluateReviewPayload(1, reviews, nil, false, meta); !got.Passed {
		t.Errorf("verified mapped write permission should pass: %+v", got)
	}
}

func TestOpenFindingsSpanAnchoredItemsAndThreadIDBinding(t *testing.T) {
	const marker = "224.001-T:TestOpenFindingsSpanAnchoredItemsAndThreadIDBinding"
	defer recoverHarnessStub(t, marker)
	cases := []struct {
		body string
		want int
	}{
		{"2 open findings\n- first #discussion_r101 #discussion_r101\n- second without a link", 1},
		{"1 open finding\n- forged #discussion_r999999", 1},
		{"1 open finding\n- valid #discussion_r101", 0},
	}
	for _, tc := range cases {
		findings := ParseStructuredBodyFindingsWithAnchors("R1", copilotBot, tc.body, map[string]bool{"101": true})
		if len(findings) != tc.want {
			t.Errorf("%q: got %d body findings, want %d", tc.body, len(findings), tc.want)
		}
		for _, finding := range findings {
			if finding.Source != "review_body" || !finding.IsBlocking {
				t.Errorf("unanchored body finding must block: %+v", finding)
			}
		}
		inline := cpInline("node", "already resolved", true)
		inline["database_id"] = "101"
		got := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 22, "COMMENTED", testHead, tc.body)}, []map[string]any{inline}, false, ReviewMeta{HeadRefOID: testHead})
		if (tc.want == 0 && !got.Passed) || (tc.want != 0 && got.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS") {
			t.Errorf("%q: got %+v", tc.body, got)
		}
	}
	forged := cpInline("node", "human comment", true)
	forged["database_id"] = "101"
	forged["user"] = map[string]any{"login": "human"}
	got := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 22, "COMMENTED", testHead, cases[2].body)}, []map[string]any{forged}, false, ReviewMeta{HeadRefOID: testHead})
	if got.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS" {
		t.Errorf("human comment ID must not validate an anchor: %+v", got)
	}
	mainQuery := BuildGraphQLReviewThreadsQuery()
	threadQuery := strings.SplitN(strings.SplitN(mainQuery, "reviewThreads(", 2)[1], "comments(first: 100, after: $commentsCursor)", 2)[0]
	for _, query := range []string{threadQuery, BuildGraphQLThreadCommentsQuery()} {
		if !strings.Contains(query, "databaseId") {
			t.Errorf("thread comments query must request databaseId: %s", query)
		}
	}
	if !strings.Contains(mainQuery, "author { __typename login }") {
		t.Error("issue comment author type must be requested")
	}
	payload := map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
		"reviewThreads": map[string]any{"nodes": []any{gqlThread("T1", true, []any{map[string]any{
			"id": "node", "databaseId": 101, "body": "resolved", "author": map[string]any{"login": copilotBot},
		}}, false)}},
	}}}}
	_, comments := ParseGraphQLReviewThreadsResponse(payload)
	if len(comments) != 1 || comments[0]["database_id"] != "101" {
		t.Errorf("thread databaseId was not retained: %+v", comments)
	}
}

func TestReviewGateIssueCommentQueryRequestsAuthorType(t *testing.T) {
	query := BuildGraphQLReviewThreadsQuery()
	parts := strings.SplitN(query, "comments(first: 100, after: $commentsCursor)", 2)
	if len(parts) != 2 || !strings.Contains(parts[1], "author { __typename login }") {
		t.Fatal("PR issue comment selection must request author __typename and login")
	}
}

func TestReviewGateAnchorCannotCoverDistinctFindings(t *testing.T) {
	cases := []struct {
		name, body string
		valid      map[string]bool
		want       int
	}{
		{"same anchor", "2 open findings\n- first #discussion_r101\n- second #discussion_r101", map[string]bool{"101": true}, 1},
		{"same text", "2 open findings\n- same #discussion_r101\n- same #discussion_r101", map[string]bool{"101": true}, 1},
		{"separate sections", "1 open finding\n- first #discussion_r101\n### Other\n1 open finding\n- second #discussion_r101", map[string]bool{"101": true}, 1},
		{"distinct anchors", "2 open findings\n- first #discussion_r101\n- second #discussion_r101 #discussion_r102", map[string]bool{"101": true, "102": true}, 0},
		{"unknown second anchor", "2 open findings\n- first #discussion_r101\n- second #discussion_r101 #discussion_r102", map[string]bool{"101": true}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			findings := ParseStructuredBodyFindingsWithAnchors("R1", copilotBot, tc.body, tc.valid)
			if len(findings) != tc.want {
				t.Fatalf("got %d findings, want %d: %+v", len(findings), tc.want, findings)
			}
		})
	}
	inline := cpInline("node", "resolved", true)
	inline["database_id"] = "101"
	reviews := []map[string]any{
		cpReview("R1", 21, "COMMENTED", testHead, "1 open finding\n- first #discussion_r101"),
		cpReview("R2", 22, "COMMENTED", testHead, "1 open finding\n- second #discussion_r101"),
	}
	got := EvaluateReviewPayload(1, reviews, []map[string]any{inline}, false, ReviewMeta{HeadRefOID: testHead})
	if got.Passed || got.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS" || got.UnresolvedBlocking != 1 {
		t.Fatalf("the same anchor must not cover distinct findings across reviews: %+v", got)
	}
}

func TestReviewGateMatchingInlineTextDoesNotDispositionBody(t *testing.T) {
	for _, body := range []string{
		"1 open finding\n- duplicate text",
		"### Suppressed comments (1)\n- duplicate text",
		"- [high] duplicate text",
	} {
		t.Run(body, func(t *testing.T) {
			inline := cpInline("node", "duplicate text", true)
			inline["database_id"] = "101"
			got := EvaluateReviewPayload(1, []map[string]any{cpReview("R1", 22, "COMMENTED", testHead, body)}, []map[string]any{inline}, false, ReviewMeta{HeadRefOID: testHead})
			if got.Passed || got.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS" || got.UnresolvedBlocking != 1 {
				t.Fatalf("unanchored body finding must block despite matching resolved thread: %+v", got)
			}
		})
	}
}

func TestReviewGateNonCompletedBodyPermissionLookup(t *testing.T) {
	for _, state := range []string{"PENDING", "DISMISSED"} {
		t.Run(state, func(t *testing.T) {
			f := &ghFake{
				head: testHead, permission: "write",
				reviews: [][]any{{
					gqlReview(20, "R-other", state, testHead, detailsBody, copilotBot),
					gqlReview(21, "R-current", "COMMENTED", testHead, "", copilotBot),
				}},
				comments: [][]any{{map[string]any{
					"databaseId": 1, "body": "Copilot-Review-Body-Disposition: 20", "authorAssociation": "MEMBER",
					"author": map[string]any{"login": "op", "__typename": "User"},
				}}},
			}
			install(t, f)
			got, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
			if err != nil || !got.Passed || !strings.Contains(strings.Join(f.calls, "\n"), "repos/o/r/collaborators/op/permission") {
				t.Fatalf("permission for a marker on an evaluated review must be checked: %+v, %v", got, err)
			}
			f.permission = "read"
			got, err = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
			if err != nil || got.Passed || got.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS" {
				t.Fatalf("insufficient permission must not disposition a non-completed review: %+v, %v", got, err)
			}
			f.permission = "unexpected"
			got, err = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
			if err != nil || got.Passed || got.ReviewState != "VERIFY_FAILED" {
				t.Fatalf("unverifiable permission must fail closed: %+v, %v", got, err)
			}
		})
	}
}

func TestCollaboratorPermissionLookup(t *testing.T) {
	const marker = "224.001-T:TestCollaboratorPermissionLookup"
	defer recoverHarnessStub(t, marker)
	comment := issueComment(1, "MEMBER", "Copilot-Review-Body-Disposition: 22")
	comment["author_type"] = "User"
	reviews := []map[string]any{cpReview("R1", 22, "COMMENTED", testHead, detailsBody)}
	orig := RunGhSubprocessFunc
	t.Cleanup(func() { RunGhSubprocessFunc = orig })
	calls := 0
	RunGhSubprocessFunc = func(_ context.Context, args []string, _ string, _ time.Duration) (int, string, string, error) {
		calls++
		if len(args) != 3 || args[2] != "repos/o/r/collaborators/someone/permission" {
			t.Errorf("unexpected lookup: %v", args)
		}
		return 0, `{"permission":"write"}`, "", nil
	}
	perms, err := queryCollaboratorPermissions(context.Background(), "o", "r", ".", []map[string]any{comment, comment}, reviews)
	if err != nil || perms["someone"] != "write" || calls != 1 {
		t.Errorf("lookup must deduplicate candidates: perms=%v calls=%d err=%v", perms, calls, err)
	}
	RunGhSubprocessFunc = func(context.Context, []string, string, time.Duration) (int, string, string, error) {
		return 1, "", "lookup failed", nil
	}
	if _, err := queryCollaboratorPermissions(context.Background(), "o", "r", ".", []map[string]any{comment}, reviews); err == nil {
		t.Error("failed permission lookup must return an error")
	}
	f := &ghFake{t: t, head: testHead,
		reviews:  [][]any{{gqlReview(22, "R1", "COMMENTED", testHead, detailsBody, copilotBot)}},
		comments: [][]any{{map[string]any{"databaseId": 1, "body": "Copilot-Review-Body-Disposition: 22", "authorAssociation": "MEMBER", "author": map[string]any{"login": "someone", "__typename": "User"}}}},
	}
	RunGhSubprocessFunc = func(ctx context.Context, args []string, cwd string, timeout time.Duration) (int, string, string, error) {
		if len(args) >= 3 && strings.Contains(args[2], "/collaborators/") {
			return 1, "", "lookup failed", nil
		}
		return f.run(ctx, args, cwd, timeout)
	}
	result, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if err != nil || result.ReviewState != "VERIFY_FAILED" {
		t.Errorf("GraphQL lookup failure must fail closed: result=%+v err=%v", result, err)
	}
}

func recoverHarnessStub(t *testing.T, marker string) {
	t.Helper()
	if got := recover(); got != nil {
		if got != marker {
			t.Fatalf("unexpected production panic: %v", got)
		}
		t.Fatalf("production stub: %s", got)
	}
}

func Test224001HarnessMarkersAreDistinct(t *testing.T) {
	markers := []string{
		"224.001-T:TestEffectivePermissionDispositionMarkerVerification",
		"224.001-T:TestOpenFindingsSpanAnchoredItemsAndThreadIDBinding",
		"224.001-T:TestCollaboratorPermissionLookup",
	}
	seen := map[string]bool{}
	for _, marker := range markers {
		if seen[marker] {
			t.Fatalf("duplicate marker %q", marker)
		}
		seen[marker] = true
	}
}

// ghFake serves hermetic gh responses for both the GraphQL and REST paths.
type ghFake struct {
	t              *testing.T
	head           string
	requests       [][]any
	reviews        [][]any
	threads        [][]any
	comments       [][]any
	threadComments map[string][][]any
	gqlFailOn      string // "<var>=<cursor>" substring that makes the call fail
	gqlEmptyCursor bool
	gqlDown        bool
	restPR         string
	rest           map[string][][]any // reviews | pcomments | icomments
	restFail       map[string]int     // suffix -> page that fails
	permission     string
	calls          []string
}

func (f *ghFake) page(pages [][]any, cursor string) map[string]any {
	idx := 0
	if cursor != "" {
		idx, _ = strconv.Atoi(strings.TrimPrefix(cursor, "c"))
	}
	if len(pages) == 0 {
		pages = [][]any{{}}
	}
	next := idx+1 < len(pages)
	end := ""
	if next && !f.gqlEmptyCursor {
		end = fmt.Sprintf("c%d", idx+1)
	}
	return map[string]any{"pageInfo": map[string]any{"hasNextPage": next, "endCursor": end}, "nodes": pages[idx]}
}

func (f *ghFake) run(_ context.Context, args []string, _ string, _ time.Duration) (int, string, string, error) {
	f.calls = append(f.calls, strings.Join(args[:min(len(args), 4)], " ")+" "+strings.Join(args[min(len(args), 4):], " "))
	if len(args) >= 3 && args[2] == "graphql" {
		if f.gqlDown {
			return 1, "", "graphql down", nil
		}
		vars := map[string]string{}
		for i := 3; i+1 < len(args); i += 2 {
			k, v, _ := strings.Cut(args[i+1], "=")
			vars[k] = v
		}
		if f.gqlFailOn != "" {
			for k, v := range vars {
				if k+"="+v == f.gqlFailOn {
					return 1, "", "boom", nil
				}
			}
		}
		if tid, ok := vars["threadId"]; ok {
			b, _ := json.Marshal(map[string]any{"data": map[string]any{"node": map[string]any{"comments": f.page(f.threadComments[tid], vars["threadCommentsCursor"])}}})
			return 0, string(b), "", nil
		}
		pr := map[string]any{
			"headRefOid":     f.head,
			"reviewRequests": f.page(f.requests, vars["requestsCursor"]),
			"reviews":        f.page(f.reviews, vars["reviewsCursor"]),
			"reviewThreads":  f.page(f.threads, vars["threadsCursor"]),
			"comments":       f.page(f.comments, vars["commentsCursor"]),
		}
		b, _ := json.Marshal(map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": pr}}})
		return 0, string(b), "", nil
	}
	if len(args) >= 3 && args[1] == "api" {
		ep, q, _ := strings.Cut(args[2], "?")
		if ep == "repos/o/r/collaborators/op/permission" && f.permission != "" {
			return 0, `{"permission":"` + f.permission + `"}`, "", nil
		}
		suffix := ep[strings.LastIndex(ep, "/")+1:]
		if strings.HasSuffix(ep, "/pulls/7") {
			if f.restPR == "" {
				return 1, "", "no pr", nil
			}
			return 0, f.restPR, "", nil
		}
		key := map[string]string{"reviews": "reviews", "comments": "pcomments"}[suffix]
		if strings.Contains(ep, "/issues/") {
			key = "icomments"
		}
		if !strings.Contains(q, "per_page=100") {
			f.t.Errorf("REST list call without per_page=100: %s", args[2])
		}
		page := 1
		if p, perr := url.ParseQuery(q); perr == nil && p.Get("page") != "" {
			page, _ = strconv.Atoi(p.Get("page"))
		}
		if f.restFail[key] == page {
			return 1, "", "page fail", nil
		}
		pages := f.rest[key]
		if page > len(pages) {
			return 0, "[]", "", nil
		}
		b, _ := json.Marshal(pages[page-1])
		return 0, string(b), "", nil
	}
	return 1, "", "unexpected", nil
}

func install(t *testing.T, f *ghFake) {
	t.Helper()
	f.t = t
	orig := RunGhSubprocessFunc
	RunGhSubprocessFunc = f.run
	t.Cleanup(func() { RunGhSubprocessFunc = orig })
}

func gqlReview(dbID int, id, state, commit, body, login string) any {
	return map[string]any{"id": id, "databaseId": dbID, "state": state, "body": body, "submittedAt": "2026-01-01T00:00:00Z", "commit": map[string]any{"oid": commit}, "author": map[string]any{"login": login}}
}

func gqlThread(id string, resolved bool, comments []any, hasNext bool) any {
	end := ""
	if hasNext {
		end = "c1"
	}
	return map[string]any{"id": id, "isResolved": resolved, "path": "a.go", "line": 3, "comments": map[string]any{
		"pageInfo": map[string]any{"hasNextPage": hasNext, "endCursor": end}, "nodes": comments}}
}

func gqlComment(id, body, login string) any {
	return map[string]any{"id": id, "body": body, "author": map[string]any{"login": login}}
}

func gqlIssueComment(dbID int, assoc, body string) any {
	return map[string]any{"databaseId": dbID, "body": body, "authorAssociation": assoc, "author": map[string]any{"login": "op"}}
}

func TestReviewCheckContextPropagatedAndCancelled(t *testing.T) {
	type ctxKey struct{}
	var seen []context.Context
	orig := RunGhSubprocessFunc
	t.Cleanup(func() { RunGhSubprocessFunc = orig })
	RunGhSubprocessFunc = func(ctx context.Context, args []string, _ string, _ time.Duration) (int, string, string, error) {
		seen = append(seen, ctx)
		return 1, "", "boom", nil
	}
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), ctxKey{}, "v"))
	RunGhReviewCheckContext(ctx, 7, "o/r", ".", false)
	if len(seen) == 0 || seen[0].Value(ctxKey{}) != "v" {
		t.Fatalf("ctx must reach the gh subprocess seam, seen=%d", len(seen))
	}

	cancel()
	seen = nil
	res := RunGhReviewCheckContext(ctx, 7, "o/r", ".", false)
	if len(seen) != 0 || res.Passed {
		t.Fatalf("no gh request may start after cancellation: seen=%d res=%+v", len(seen), res)
	}
}

func TestGraphQLPaginationPage2ReviewsAndDisposition(t *testing.T) {
	f := &ghFake{head: testHead, permission: "admin",
		reviews: [][]any{
			{gqlReview(11, "R-old", "COMMENTED", testStale, "", copilotBot)},
			{gqlReview(22, "R-new", "COMMENTED", testHead, detailsBody, copilotBot)},
		},
		comments: [][]any{{gqlIssueComment(1, "NONE", "hi")}, {map[string]any{
			"databaseId": 2, "body": "Copilot-Review-Body-Disposition: 22", "authorAssociation": "OWNER",
			"author": map[string]any{"login": "op", "__typename": "User"},
		}}},
	}
	install(t, f)
	res, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if err != nil || !res.Passed {
		t.Fatalf("page-2 review + page-2 disposition must pass, err=%v res=%+v", err, res)
	}
	if !strings.Contains(strings.Join(f.calls, "\n"), "repos/o/r/collaborators/op/permission") {
		t.Fatal("expected effective permission lookup for marker author")
	}
	f.comments = [][]any{{gqlIssueComment(1, "NONE", "hi")}, {gqlIssueComment(2, "OWNER", "unrelated")}}
	res, err = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if err != nil || res.Passed || res.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS" {
		t.Fatalf("page-2 body findings without marker must block, err=%v res=%+v", err, res)
	}
}

func TestGraphQLPaginationPage2ThreadsRequestsAndThreadComments(t *testing.T) {
	cur := gqlReview(22, "R-new", "COMMENTED", testHead, "", copilotBot)
	f := &ghFake{head: testHead,
		reviews: [][]any{{cur}},
		threads: [][]any{{gqlThread("T1", true, []any{gqlComment("c1", "ok", copilotBot)}, false)}, {gqlThread("T2", false, []any{gqlComment("c2", "minor nit", copilotBot)}, false)}},
	}
	install(t, f)
	res, _ := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if res.Passed || res.ReviewState != "UNRESOLVED_THREADS" || res.UnresolvedBlocking != 1 {
		t.Fatalf("page-2 unresolved Copilot thread must block, got %+v", res)
	}

	f = &ghFake{head: testHead, reviews: [][]any{{cur}},
		requests: [][]any{{map[string]any{"requestedReviewer": map[string]any{"__typename": "User", "login": "bob"}}}, {map[string]any{"requestedReviewer": map[string]any{"__typename": "Bot", "login": "copilot-pull-request-reviewer"}}}}}
	install(t, f)
	res, _ = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if res.Passed || res.ReviewState != "WAITING_FOR_REVIEW" || !res.CopilotReviewPending {
		t.Fatalf("page-2 Copilot reviewRequest must wait, got %+v", res)
	}

	f = &ghFake{head: testHead, reviews: [][]any{{cur}},
		threads:        [][]any{{gqlThread("T3", false, []any{gqlComment("c1", "human", "alice")}, true)}},
		threadComments: map[string][][]any{"T3": {{gqlComment("c1", "human", "alice")}, {gqlComment("c9", "late copilot", copilotBot)}}}}
	install(t, f)
	res, _ = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if res.Passed || res.UnresolvedBlocking != 1 {
		t.Fatalf("page-2 thread comment by Copilot must block, got %+v", res)
	}
}

func TestGraphQLFailsClosed(t *testing.T) {
	cur := gqlReview(22, "R", "COMMENTED", testHead, "", copilotBot)
	cases := map[string]*ghFake{
		"page2 fetch fails":    {head: testHead, reviews: [][]any{{cur}, {cur}}, gqlFailOn: "reviewsCursor=c1"},
		"empty end cursor":     {head: testHead, reviews: [][]any{{cur}, {cur}}, gqlEmptyCursor: true},
		"missing headRefOid":   {head: "", reviews: [][]any{{cur}}},
		"thread comments fail": {head: testHead, reviews: [][]any{{cur}}, threads: [][]any{{gqlThread("T3", false, nil, true)}}, threadComments: map[string][][]any{"T3": {{}, {}}}, gqlFailOn: "threadCommentsCursor=c1"},
		"comments page2 fails": {head: testHead, reviews: [][]any{{cur}}, comments: [][]any{{}, {}}, gqlFailOn: "commentsCursor=c1"},
		"requests page2 fails": {head: testHead, reviews: [][]any{{cur}}, requests: [][]any{{}, {}}, gqlFailOn: "requestsCursor=c1"},
		"threads page2 fails":  {head: testHead, reviews: [][]any{{cur}}, threads: [][]any{{}, {}}, gqlFailOn: "threadsCursor=c1"},
	}
	for name, f := range cases {
		install(t, f)
		res, err := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
		if name == "missing headRefOid" {
			if res.Passed || (res.ReviewState != "VERIFY_FAILED" && res.ReviewState != "ERROR") {
				t.Errorf("%s: must fail closed, err=%v res=%+v", name, err, res)
			}
			continue
		}
		if err == nil || res.Passed || res.ReviewState != "ERROR" {
			t.Errorf("%s: must fail closed with ERROR, err=%v res=%+v", name, err, res)
		}
	}
}

func restFake(head string, reviews, pcomments, icomments [][]any) *ghFake {
	pr := `{"head":{"sha":"` + head + `"},"requested_reviewers":[]}`
	if head == "" {
		pr = `{"requested_reviewers":[]}`
	}
	return &ghFake{gqlDown: true, restPR: pr, rest: map[string][][]any{"reviews": reviews, "pcomments": pcomments, "icomments": icomments}}
}

func restReview(id int64, commit, body, login string) any {
	return map[string]any{"id": id, "state": "COMMENTED", "commit_id": commit, "body": body, "user": map[string]any{"login": login}}
}

func restHumans(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = restReview(int64(100+i), testHead, "", "human")
	}
	return out
}

func TestRESTFallbackPaginatesToExhaustion(t *testing.T) {
	f := restFake(testHead,
		[][]any{restHumans(100), {restReview(4123456789, testHead, detailsBody, copilotBot)}}, nil,
		[][]any{restHumansIssue(100), {map[string]any{"id": 5, "body": "Copilot-Review-Body-Disposition: 4123456789", "author_association": "OWNER", "user": map[string]any{"login": "op", "type": "User"}}}})
	f.permission = "admin"
	install(t, f)
	res := RunGhReviewCheck(7, "o/r", ".", false)
	if !res.Passed {
		t.Fatalf("REST page-2 review + page-2 disposition must pass, got %+v", res)
	}
	joined := strings.Join(f.calls, "\n")
	for _, want := range []string{"pulls/7/reviews?per_page=100&page=2", "issues/7/comments?per_page=100&page=2", "pulls/7/comments?per_page=100&page=1", "repos/o/r/collaborators/op/permission"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected call %q in:\n%s", want, joined)
		}
	}
	f.rest["icomments"] = [][]any{restHumansIssue(100), {}}
	res = RunGhReviewCheck(7, "o/r", ".", false)
	if res.Passed || res.ReviewState != "UNDISPOSITIONED_BODY_FINDINGS" {
		t.Fatalf("REST body findings without marker must block, got %+v", res)
	}
}

func restHumansIssue(n int) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = map[string]any{"id": 10 + i, "body": "x", "author_association": "NONE", "user": map[string]any{"login": "h"}}
	}
	return out
}

func TestRESTFallbackFailsClosed(t *testing.T) {
	ok := [][]any{{restReview(9, testHead, "", copilotBot)}}
	for _, key := range []string{"reviews", "pcomments", "icomments"} {
		f := restFake(testHead, ok, nil, nil)
		f.rest[key] = [][]any{restHumans(100), {}}
		f.restFail = map[string]int{key: 2}
		install(t, f)
		res := RunGhReviewCheck(7, "o/r", ".", false)
		if res.Passed || res.ReviewState != "VERIFY_FAILED" {
			t.Errorf("page-2 failure on %s must be VERIFY_FAILED, got %+v", key, res)
		}
	}
	f := restFake("", ok, nil, nil)
	install(t, f)
	if res := RunGhReviewCheck(7, "o/r", ".", false); res.Passed || res.ReviewState != "VERIFY_FAILED" {
		t.Errorf("missing head.sha must be VERIFY_FAILED, got %+v", res)
	}
	f = restFake(testHead, ok, nil, nil)
	f.restPR = ""
	install(t, f)
	if res := RunGhReviewCheck(7, "o/r", ".", false); res.Passed || res.ReviewState != "VERIFY_FAILED" {
		t.Errorf("unreadable PR resource must be VERIFY_FAILED, got %+v", res)
	}
}

func TestRESTFallbackCopilotInlineCommentRequiresGraphQL(t *testing.T) {
	inline := map[string]any{"id": 77, "body": "resolved already", "path": "a.go", "line": 1, "user": map[string]any{"login": copilotBot}}
	f := restFake(testHead, [][]any{{restReview(9, testHead, "", copilotBot)}}, [][]any{{inline}}, nil)
	install(t, f)
	res := RunGhReviewCheck(7, "o/r", ".", false)
	if res.Passed || res.ReviewState != "VERIFY_FAILED" || !strings.Contains(res.Summary, "GraphQL") {
		t.Fatalf("Copilot inline comment on REST must fail closed, got %+v", res)
	}
	clean := restFake(testHead, [][]any{{restReview(9, testHead, "", copilotBot)}}, nil, nil)
	install(t, clean)
	if res := RunGhReviewCheck(7, "o/r", ".", false); !res.Passed {
		t.Fatalf("REST with clean current-head review and no inline comments must pass, got %+v", res)
	}
}

func TestRESTFallbackStaleAndRequestedWait(t *testing.T) {
	f := restFake(testHead, [][]any{{restReview(9, testStale, "", copilotBot)}}, nil, nil)
	install(t, f)
	if res := RunGhReviewCheck(7, "o/r", ".", false); res.Passed || res.ReviewState != "WAITING_FOR_REVIEW" {
		t.Fatalf("stale REST review must wait, got %+v", res)
	}
	f = restFake(testHead, [][]any{{restReview(9, testHead, "", copilotBot)}}, nil, nil)
	f.restPR = `{"head":{"sha":"` + testHead + `"},"requested_reviewers":[{"login":"Copilot"}]}`
	install(t, f)
	if res := RunGhReviewCheck(7, "o/r", ".", false); res.Passed || res.ReviewState != "WAITING_FOR_REVIEW" {
		t.Fatalf("REST requested Copilot must wait, got %+v", res)
	}
}

// mutateOnNth wraps the installed fake so that mutate runs just before the nth call matching pred.
func mutateOnNth(f *ghFake, pred func(args []string) bool, nth int, mutate func()) {
	orig := RunGhSubprocessFunc
	n := 0
	RunGhSubprocessFunc = func(ctx context.Context, args []string, cwd string, d time.Duration) (int, string, string, error) {
		if pred(args) {
			n++
			if n == nth {
				mutate()
			}
		}
		return orig(ctx, args, cwd, d)
	}
}

func isMainGraphQL(args []string) bool {
	if len(args) < 4 || args[2] != "graphql" {
		return false
	}
	return !strings.Contains(strings.Join(args, " "), "threadId=")
}

func TestGraphQLMetadataChangeDuringPaginationFailsClosed(t *testing.T) {
	cur := gqlReview(22, "R", "COMMENTED", testHead, "", copilotBot)
	newHead := "ffffffffffffffffffffffffffffffffffffffff"
	mk := func() *ghFake {
		return &ghFake{head: testHead, reviews: [][]any{{cur}, {gqlReview(23, "H", "COMMENTED", testHead, "", "human")}}}
	}

	f := mk()
	install(t, f)
	res, _ := RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if !res.Passed {
		t.Fatalf("stable metadata must pass, got %+v", res)
	}

	f = mk()
	install(t, f)
	mutateOnNth(f, isMainGraphQL, 3, func() { f.head = newHead })
	res, _ = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if res.Passed || (res.ReviewState != "WAITING_FOR_REVIEW" && res.ReviewState != "ERROR") || !strings.Contains(res.Summary, "changed") {
		t.Fatalf("head change during pagination must fail closed, got %+v", res)
	}

	f = mk()
	install(t, f)
	mutateOnNth(f, isMainGraphQL, 3, func() {
		f.requests = [][]any{{map[string]any{"requestedReviewer": map[string]any{"__typename": "Bot", "login": "copilot-pull-request-reviewer"}}}}
	})
	res, _ = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if res.Passed || (res.ReviewState != "WAITING_FOR_REVIEW" && res.ReviewState != "ERROR") {
		t.Fatalf("Copilot request during pagination must fail closed, got %+v", res)
	}

	// A Copilot request that lands on page 2 of the re-check's reviewRequests must be seen.
	f = mk()
	install(t, f)
	mutateOnNth(f, isMainGraphQL, 3, func() {
		f.requests = [][]any{
			{map[string]any{"requestedReviewer": map[string]any{"__typename": "User", "login": "someone"}}},
			{map[string]any{"requestedReviewer": map[string]any{"__typename": "Bot", "login": "copilot-pull-request-reviewer"}}},
		}
	})
	res, _ = RunGhGraphQLReviewCheck(7, "o/r", ".", false)
	if res.Passed || (res.ReviewState != "WAITING_FOR_REVIEW" && res.ReviewState != "ERROR") {
		t.Fatalf("Copilot request on re-check page 2 must fail closed, got %+v", res)
	}
}

func TestRESTMetadataChangeDuringPaginationFailsClosed(t *testing.T) {
	ok := [][]any{{restReview(9, testHead, "", copilotBot)}}
	isPR := func(args []string) bool {
		return len(args) >= 3 && args[1] == "api" && strings.HasSuffix(args[2], "/pulls/7")
	}

	f := restFake(testHead, ok, nil, nil)
	install(t, f)
	if res := RunGhReviewCheck(7, "o/r", ".", false); !res.Passed {
		t.Fatalf("stable REST metadata must pass, got %+v", res)
	}

	f = restFake(testHead, ok, nil, nil)
	install(t, f)
	mutateOnNth(f, isPR, 2, func() {
		f.restPR = `{"head":{"sha":"ffffffffffffffffffffffffffffffffffffffff"},"requested_reviewers":[]}`
	})
	if res := RunGhReviewCheck(7, "o/r", ".", false); res.Passed {
		t.Fatalf("REST head change during pagination must fail closed, got %+v", res)
	}

	f = restFake(testHead, ok, nil, nil)
	install(t, f)
	mutateOnNth(f, isPR, 2, func() {
		f.restPR = `{"head":{"sha":"` + testHead + `"},"requested_reviewers":[{"login":"Copilot"}]}`
	})
	if res := RunGhReviewCheck(7, "o/r", ".", false); res.Passed {
		t.Fatalf("REST Copilot request during pagination must fail closed, got %+v", res)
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

func cascadeScenario(t *testing.T) *dlFixture {
	t.Helper()
	f := newDLFixture(t)
	f.shipment("070-S", "070-F", "070.001-T")
	f.item("queue", "070-F", "feature", "active", "children:\n  - 070.001-T\n", "Body\n")
	f.item("archive", "070.001-T", "task", "done", "parent_id: 070-F\n", "Body\n")
	return f
}

func TestCascadeClassifierTransitiveDescendantAllowlist(t *testing.T) {
	f := cascadeScenario(t)
	f.item("archive", "070.002-T", "task", "archived", "parent_id: 070-F\n", "Body\n")
	f.item("archive", "070.002.001-ST", "subtask", "archived", "parent_id: 070.002-T\n", "Body\n")
	elig := EvaluateShipmentCascadeEligibility(f.ws, "070-S", "")
	if !elig.EligibleForCascadeShip || elig.ReasonCode != "ELIGIBLE_CASCADE_SHIP" {
		t.Fatalf("archived out-of-manifest descendants (and archive-resident done members) must stay eligible, got %+v", elig)
	}
	if got, want := elig.QualifyingFeatureIDs, []string{"070-F"}; !equalStrs(got, want) {
		t.Fatalf("QualifyingFeatureIDs = %v, want %v", got, want)
	}
	if got, want := elig.OutOfManifestDescendantIDs, []string{"070.002-T", "070.002.001-ST"}; !equalStrs(got, want) {
		t.Fatalf("OutOfManifestDescendantIDs = %v, want %v", got, want)
	}
	m := elig.ToMap()
	if _, ok := m["qualifying_feature_ids"]; !ok {
		t.Fatalf("ToMap missing qualifying_feature_ids: %v", m)
	}
	if _, ok := m["out_of_manifest_descendant_ids"]; !ok {
		t.Fatalf("ToMap missing out_of_manifest_descendant_ids: %v", m)
	}

	cases := []struct {
		name   string
		setup  func(f *dlFixture)
		unsafe string
	}{
		{"archive_done", func(f *dlFixture) {
			f.item("archive", "070.002-T", "task", "done", "parent_id: 070-F\n", "Body\n")
		}, "070.002-T"},
		{"status_bool", func(f *dlFixture) {
			f.item("archive", "070.002-T", "task", "true", "parent_id: 070-F\n", "Body\n")
		}, "070.002-T"},
		{"status_missing", func(f *dlFixture) {
			f.item("archive", "070.002-T", "task", "", "parent_id: 070-F\n", "Body\n")
		}, "070.002-T"},
		{"torn_duplicate_keys", func(f *dlFixture) {
			f.put("archive", "070.002-T", "---\nid: 070.002-T\nparent_id: 070-F\nstatus: archived\nstatus: archived\n---\nBody\n")
		}, "070.002-T"},
		{"queue_direct_child_non_mutation_status", func(f *dlFixture) {
			f.item("queue", "070.002-T", "task", "queued", "parent_id: 070-F\n", "Body\n")
		}, "070.002-T"},
		{"queue_resident_grandchild", func(f *dlFixture) {
			f.item("archive", "070.002-T", "task", "archived", "parent_id: 070-F\n", "Body\n")
			f.item("queue", "070.002.001-ST", "subtask", "queued", "parent_id: 070.002-T\n", "Body\n")
		}, "070.002.001-ST"},
		{"archived_parent_done_grandchild", func(f *dlFixture) {
			f.item("archive", "070.002-T", "task", "archived", "parent_id: 070-F\n", "Body\n")
			f.item("archive", "070.002.001-ST", "subtask", "done", "parent_id: 070.002-T\n", "Body\n")
		}, "070.002.001-ST"},
		{"dual_homed", func(f *dlFixture) {
			f.item("archive", "070.002-T", "task", "archived", "parent_id: 070-F\n", "Body\n")
			f.item("queue", "070.002-T", "task", "archived", "parent_id: 070-F\n", "Body\n")
		}, "070.002-T"},
		{"children_list_only_archive_done", func(f *dlFixture) {
			f.item("queue", "070-F", "feature", "active", "children:\n  - 070.001-T\n  - 070.009-T\n", "Body\n")
			f.item("archive", "070.009-T", "task", "done", "", "Body\n")
		}, "070.009-T"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := cascadeScenario(t)
			tc.setup(f)
			elig := EvaluateShipmentCascadeEligibility(f.ws, "070-S", "")
			if elig.EligibleForCascadeShip || elig.ReasonCode != "UNSAFE_EXTRA_LIVE_CHILDREN" {
				t.Fatalf("expected UNSAFE_EXTRA_LIVE_CHILDREN, got %+v", elig)
			}
			found := false
			for _, id := range elig.UnsafeExtraLiveChildren {
				found = found || id == tc.unsafe
			}
			if !found {
				t.Fatalf("expected %s in UnsafeExtraLiveChildren, got %v", tc.unsafe, elig.UnsafeExtraLiveChildren)
			}
			if len(elig.QualifyingFeatureIDs) != 0 {
				t.Fatalf("QualifyingFeatureIDs must be empty when not eligible, got %v", elig.QualifyingFeatureIDs)
			}
		})
	}
}

func TestCascadeClassifierFailsClosedOnUnscannableItemFiles(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, f *dlFixture)
	}{
		{"unreadable_item_entry", func(t *testing.T, f *dlFixture) {
			if err := os.MkdirAll(filepath.Join(f.root, "archive", "070.002-T.md"), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"symlinked_item_file", func(t *testing.T, f *dlFixture) {
			f.item("archive", "070.003-T", "task", "archived", "parent_id: 070-F\n", "Body\n")
			if err := os.Symlink(filepath.Join(f.root, "archive", "070.003-T.md"), filepath.Join(f.root, "archive", "070.002-T.md")); err != nil {
				t.Skipf("symlink creation unavailable: %v", err)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := cascadeScenario(t)
			tc.setup(t, f)
			elig := EvaluateShipmentCascadeEligibility(f.ws, "070-S", "")
			if elig.EligibleForCascadeShip || elig.ReasonCode != "UNSAFE_EXTRA_LIVE_CHILDREN" {
				t.Fatalf("expected fail-closed UNSAFE_EXTRA_LIVE_CHILDREN, got %+v", elig)
			}
			found := false
			for _, id := range elig.UnsafeExtraLiveChildren {
				found = found || id == "070.002-T"
			}
			if !found {
				t.Fatalf("expected 070.002-T in UnsafeExtraLiveChildren, got %v", elig.UnsafeExtraLiveChildren)
			}
		})
	}
}

func equalStrs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSimulateCascadeShipSemanticsArchiveResidentDone(t *testing.T) {
	f := cascadeScenario(t)
	f.item("archive", "070.002-T", "task", "archived", "parent_id: 070-F\n", "Body\n")
	f.shipment("070-S", "070-F", "070.001-T", "070.002-T")
	sim := SimulateCascadeShipSemantics(f.ws, "070-S", "")
	if !equalStrs(sim.ArchiveResidentDone, []string{"070.001-T"}) {
		t.Fatalf("ArchiveResidentDone = %v", sim.ArchiveResidentDone)
	}
	if !equalStrs(sim.InertAlreadyArchived, []string{"070.002-T"}) {
		t.Fatalf("InertAlreadyArchived = %v", sim.InertAlreadyArchived)
	}
	found := false
	for _, id := range sim.WouldMutateItems {
		found = found || id == "070.001-T"
	}
	if !found {
		t.Fatalf("archive-resident done member must be reported as would-mutate, got %v", sim.WouldMutateItems)
	}
	if _, ok := sim.ToMap()["archive_resident_done"]; !ok {
		t.Fatal("ToMap missing archive_resident_done")
	}
}

func TestDiagnoseCascadeResultSummaryWording(t *testing.T) {
	zero := 0
	shipped := "shipped"
	pre := CascadeEligibilityResult{
		ShipmentID: "080-S", EligibleForCascadeShip: true, ReasonCode: "ELIGIBLE_CASCADE_SHIP",
		Members: make([]ShipmentMemberEntry, 3),
	}
	snap := func(id, sha string) MemberEvidenceSnapshot {
		return MemberEvidenceSnapshot{ItemID: id, Location: "archive", SHA256: sha}
	}
	run := func(preSnaps, postSnaps []MemberEvidenceSnapshot) string {
		passed, code, _, summary := DiagnoseCascadeResultWithSnapshots("execute_cascade_ship", pre, false, &zero,
			"archive", "archived", &shipped, nil, DispositionPlanResult{}, preSnaps, postSnaps)
		if !passed || code != "NONE" {
			t.Fatalf("expected pass, got %v %s %s", passed, code, summary)
		}
		return summary
	}
	same := []MemberEvidenceSnapshot{snap("a", "1"), snap("b", "2"), snap("c", "3")}
	want := "P-015 cascade closure verified for 080-S: shipment archived with archived_status='shipped' and all 3 member(s) remained unmutated."
	if got := run(same, same); got != want {
		t.Fatalf("unchanged wording:\n got %q\nwant %q", got, want)
	}
	post := []MemberEvidenceSnapshot{snap("a", "1"), snap("b", "X"), snap("c", "Y")}
	want = "P-015 cascade closure verified for 080-S: shipment archived with archived_status='shipped' and all 3 member(s) verified in archive (2 transitioned/normalized, 1 pre-archived byte-identical; 0 unexpected mutations)."
	if got := run(same, post); got != want {
		t.Fatalf("transitioned wording:\n got %q\nwant %q", got, want)
	}

	// The legacy entry point keeps its signature and the unmutated wording.
	passed, _, _, summary := DiagnoseCascadeResult("execute_cascade_ship", pre, false, &zero, "archive", "archived", &shipped, nil, DispositionPlanResult{})
	if !passed || !strings.Contains(summary, "remained unmutated") {
		t.Fatalf("legacy wrapper changed: %v %q", passed, summary)
	}
}

func TestDiagnoseCascadeResultDeliberationPostcondition(t *testing.T) {
	zero := 0
	shipped := "shipped"
	pre := CascadeEligibilityResult{ShipmentID: "080-S", EligibleForCascadeShip: true, ReasonCode: "ELIGIBLE_CASCADE_SHIP"}
	diag := func(action string) (bool, string) {
		plan := DispositionPlanResult{Entries: []DeliberationDispositionEntry{{DeliberationID: "100-DL", Action: action}}}
		passed, code, _, _ := DiagnoseCascadeResult("execute_cascade_ship", pre, false, &zero, "archive", "archived", &shipped, nil, plan)
		return passed, code
	}
	for _, action := range []string{"transition_and_archive", "repair_archived_metadata", "retained", "noop_already_archived", "missing"} {
		if passed, code := diag(action); !passed || code != "NONE" {
			t.Fatalf("flat 1.11/1.12 contract: action %q must not fail the cascade, got %v %s", action, passed, code)
		}
	}
	for _, action := range []string{"corrupt", DeliberationActionApplyFailed} {
		if passed, code := diag(action); passed || code != "POSTCONDITION_DELIBERATION_UNARCHIVED" {
			t.Fatalf("action %q must still fail with POSTCONDITION_DELIBERATION_UNARCHIVED, got %v %s", action, passed, code)
		}
	}
}

func TestBuildCascadeEvidenceBundleOutOfManifestAndDeliberationInvariance(t *testing.T) {
	setup := func(t *testing.T) (*dlFixture, BuildCascadeEvidenceOptions) {
		t.Helper()
		f := newDLFixture(t)
		f.shipment("080-S", "080-F", "080.001-T", "080.002-T")
		f.item("queue", "080-F", "feature", "active", "children:\n  - 080.001-T\n  - 080.002-T\n", "Body\n")
		f.item("archive", "080.001-T", "task", "done", "parent_id: 080-F\ncustom_fields:\n  source_deliberation_id: 100-DL\n", "Body\n")
		f.item("archive", "080.002-T", "task", "archived", "parent_id: 080-F\narchived_status: done\n", "Body\n")
		f.item("archive", "080.003-T", "task", "archived", "parent_id: 080-F\n", "Body\n")
		f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")

		pre := EvaluateShipmentCascadeEligibility(f.ws, "080-S", "")
		if !pre.EligibleForCascadeShip {
			t.Fatalf("scenario must be eligible: %+v", pre)
		}
		sim := SimulateCascadeShipSemantics(f.ws, "080-S", "")
		plan, err := PlanLinkedDeliberationDispositions(f.ws, "080-S", "Harvested", "")
		if err != nil || len(plan.Entries) != 1 || plan.Entries[0].Action != "transition_and_archive" {
			t.Fatalf("unexpected plan %+v err=%v", plan, err)
		}
		opts := BuildCascadeEvidenceOptions{
			Workspace: f.ws, ShipmentID: "080-S", VerificationMode: "execute_cascade_ship",
			PreClassification: pre, EngineSimulation: sim, DeliberationPlan: plan,
			PreMemberSnapshots:        CaptureMemberSnapshots(f.root, pre.ManifestItemIDs),
			PreOutOfManifestSnapshots: CaptureMemberSnapshots(f.root, pre.OutOfManifestDescendantIDs),
			PreDeliberationSnapshots:  CaptureMemberSnapshots(f.root, plan.DeliberationIDs()),
			CommandExecuted:           []string{"backlogit", "shipment", "ship", "080-S"},
			StorageRoot:               f.root,
		}
		zero := 0
		opts.CommandExitCode = &zero

		// Simulate the flat 1.11/1.12 engine: ship the shipment, re-archive explicit members only.
		if err := os.Remove(filepath.Join(f.root, "queue", "080-S.md")); err != nil {
			t.Fatal(err)
		}
		f.item("archive", "080-S", "shipment", "archived", "archived_status: shipped\ncustom_fields:\n  items:\n    - 080-F\n", "Body\n")
		if err := os.Remove(filepath.Join(f.root, "queue", "080-F.md")); err != nil {
			t.Fatal(err)
		}
		f.item("archive", "080-F", "feature", "archived", "archived_status: done\nchildren:\n  - 080.001-T\n  - 080.002-T\n", "Body\n")
		f.item("archive", "080.001-T", "task", "archived", "parent_id: 080-F\narchived_status: done\ncustom_fields:\n  source_deliberation_id: 100-DL\n", "Body\n")
		return f, opts
	}

	f, opts := setup(t)
	if len(opts.PreOutOfManifestSnapshots) != 1 || len(opts.PreDeliberationSnapshots) != 1 {
		t.Fatalf("expected 1 out-of-manifest and 1 deliberation snapshot, got %d/%d", len(opts.PreOutOfManifestSnapshots), len(opts.PreDeliberationSnapshots))
	}
	bundle, err := BuildCascadeEvidenceBundle(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bundle.Passed || bundle.FailureDiagnosisCode != "NONE" {
		t.Fatalf("untouched linked deliberation must not fail the flat cascade: %+v", bundle)
	}
	if len(bundle.PostOutOfManifestSnapshots) != 1 || len(bundle.PostDeliberationSnapshots) != 1 {
		t.Fatalf("post snapshots missing: %d/%d", len(bundle.PostOutOfManifestSnapshots), len(bundle.PostDeliberationSnapshots))
	}
	wantSummary := "all 3 member(s) verified in archive (2 transitioned/normalized, 1 pre-archived byte-identical; 0 unexpected mutations)."
	if !strings.Contains(bundle.Summary, wantSummary) {
		t.Fatalf("summary = %q, want suffix %q", bundle.Summary, wantSummary)
	}
	m := bundle.ToMap()
	for _, k := range []string{"pre_out_of_manifest_snapshots", "post_out_of_manifest_snapshots", "pre_deliberation_snapshots", "post_deliberation_snapshots"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("ToMap missing %s", k)
		}
	}

	// A linked deliberation archived by the engine (pre-1.11 behavior) is now an unexpected mutation.
	f.item("archive", "100-DL", "deliberation", "Harvested", "", "DL\n")
	_ = os.Remove(filepath.Join(f.root, "queue", "100-DL.md"))
	bundle, err = BuildCascadeEvidenceBundle(opts)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Passed || bundle.FailureDiagnosisCode != "POSTCONDITION_MEMBER_MUTATED" || len(bundle.MemberMutationsDetected) == 0 {
		t.Fatalf("mutated linked deliberation must fail POSTCONDITION_MEMBER_MUTATED: %+v", bundle)
	}

	// An out-of-manifest descendant byte change is likewise detected.
	f, opts = setup(t)
	f.item("archive", "080.003-T", "task", "archived", "parent_id: 080-F\nupdated_at: 2026-10-30T00:00:00Z\n", "Body\n")
	bundle, err = BuildCascadeEvidenceBundle(opts)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Passed || bundle.FailureDiagnosisCode != "POSTCONDITION_MEMBER_MUTATED" {
		t.Fatalf("mutated out-of-manifest descendant must fail POSTCONDITION_MEMBER_MUTATED: %+v", bundle)
	}
}

// --- 220-F / 220.001-T closure-condition lifecycle tests ---

func ccWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ccFM(conds ...any) map[string]any {
	return map[string]any{"closure_status": "READY_WITH_CONDITIONS", "compaction_status": "done", "conditions": conds}
}

func ccOpen() map[string]any {
	return map[string]any{
		"condition": "operator attests X", "satisfied": false, "evidence": "docs/x.md",
		"owner": "operator", "due_utc": "2026-11-05T00:00:00Z",
		"attestation_evidence": "operator comment on the follow-up task", "escalation_path": "Orchestrator Step 0 surfacing",
	}
}

func ccHistorical() map[string]any {
	return map[string]any{"condition": "disclosure", "satisfied": true, "evidence": "docs/y.md"}
}

func ccWithout(m map[string]any, key string) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if k != key {
			out[k] = v
		}
	}
	return out
}

func ccWith(m map[string]any, key string, val any) map[string]any {
	out := ccWithout(m, key)
	out[key] = val
	return out
}

func TestValidateClosureConditionsAcceptsHistoricalAndOpenEntries(t *testing.T) {
	if r := ValidateClosureConditions(map[string]any{"closure_status": "READY"}, false); !r.Passed {
		t.Fatalf("READY without conditions must pass: %+v", r)
	}
	if r := ValidateClosureConditions(map[string]any{"closure_status": "READY", "conditions": []any{}}, false); !r.Passed {
		t.Fatalf("READY with empty conditions must pass: %+v", r)
	}
	r := ValidateClosureConditions(ccFM(ccHistorical()), false)
	if !r.Passed || r.SatisfiedCount != 1 || r.OpenCount != 0 || len(r.Conditions) != 1 || len(r.Violations) != 0 {
		t.Fatalf("historical satisfied:true entry must pass without governance fields: %+v", r)
	}
	r = ValidateClosureConditions(ccFM(ccHistorical(), ccOpen()), false)
	if !r.Passed || r.SatisfiedCount != 1 || r.OpenCount != 1 || r.Conditions[1].Owner != "operator" || r.Conditions[1].DueUTC != "2026-11-05T00:00:00Z" {
		t.Fatalf("mixed historical+open entries must pass: %+v", r)
	}
	open := ccWith(ccOpen(), "backlog_item_id", "230.001-T")
	if r := ValidateClosureConditions(ccFM(open), false); !r.Passed || r.Conditions[0].BacklogItemID != "230.001-T" {
		t.Fatalf("optional backlog_item_id must be carried: %+v", r)
	}
	if r := ValidateClosureConditions(ccFM(ccWith(ccOpen(), "due_utc", "2026-11-05T00:00:00.123Z")), false); !r.Passed {
		t.Fatalf("fractional-second UTC Z due_utc must pass: %+v", r)
	}
}

func TestValidateClosureConditionsRejectsMalformedEntries(t *testing.T) {
	cases := []struct {
		name string
		fm   map[string]any
		gov  bool
		want string
	}{
		{"empty conditions under READY_WITH_CONDITIONS", ccFM(), false, "conditions"},
		{"entry is not a mapping", ccFM("just a string"), false, "mapping"},
		{"missing condition", ccFM(ccWithout(ccHistorical(), "condition")), false, "condition"},
		{"satisfied is a string", ccFM(ccWith(ccHistorical(), "satisfied", "true")), false, "satisfied"},
		{"empty evidence", ccFM(ccWith(ccHistorical(), "evidence", "  ")), false, "evidence"},
		{"open missing owner", ccFM(ccWithout(ccOpen(), "owner")), false, "owner"},
		{"open missing due_utc", ccFM(ccWithout(ccOpen(), "due_utc")), false, "due_utc"},
		{"open due_utc with offset", ccFM(ccWith(ccOpen(), "due_utc", "2026-11-05T00:00:00-07:00")), false, "due_utc"},
		{"open missing attestation_evidence", ccFM(ccWithout(ccOpen(), "attestation_evidence")), false, "attestation_evidence"},
		{"open missing escalation_path", ccFM(ccWithout(ccOpen(), "escalation_path")), false, "escalation_path"},
		{"historical with offset due_utc present", ccFM(ccWith(ccHistorical(), "due_utc", "2026-11-05T00:00:00+01:00")), false, "due_utc"},
		{"governance required on satisfied entry", ccFM(ccHistorical()), true, "owner"},
	}
	for _, tc := range cases {
		r := ValidateClosureConditions(tc.fm, tc.gov)
		joined := strings.Join(r.Violations, "\n")
		if r.Passed || !strings.Contains(joined, tc.want) {
			t.Errorf("%s: want a violation naming %q, got passed=%v violations=%q (%+v)", tc.name, tc.want, r.Passed, joined, r)
		}
	}
}

func TestClosureArtifactCompleteRejectsMalformedSatisfiedConditions(t *testing.T) {
	if !ClosureArtifactComplete(ccFM(ccHistorical())) {
		t.Fatal("historical satisfied:true READY_WITH_CONDITIONS must stay complete")
	}
	if ClosureArtifactComplete(ccFM(ccOpen())) {
		t.Fatal("an open condition must never be complete")
	}
	if ClosureArtifactComplete(ccFM(ccWithout(ccHistorical(), "condition"))) {
		t.Fatal("a condition without text must not be complete")
	}
	if ClosureArtifactComplete(ccFM(ccWith(ccHistorical(), "due_utc", "2026-11-05T00:00:00-07:00"))) {
		t.Fatal("a non-UTC due_utc must not be complete")
	}
	if !ClosureArtifactComplete(ccFM(ccWith(ccHistorical(), "due_utc", "2026-11-05T00:00:00Z"))) {
		t.Fatal("a UTC Z due_utc must stay complete")
	}
}

const ccDocHead = "---\nshipment_id: \"%s\"\nfeature_id: \"%s\"\nclosure_status: \"READY_WITH_CONDITIONS\"\ncompaction_status: \"done\"\nconditions:\n"

func ccDoc(ship, feat, conds string) string {
	return fmt.Sprintf(ccDocHead, ship, feat) + conds + "---\n\n# body\n"
}

const ccOpenYAML = "  - condition: \"attest\"\n    satisfied: false\n    evidence: \"docs/e.md\"\n    owner: \"operator\"\n    due_utc: \"2026-11-05T00:00:00Z\"\n    attestation_evidence: \"comment\"\n    escalation_path: \"Step 0\"\n    backlog_item_id: \"230.001-T\"\n"
const ccDoneYAML = "  - condition: \"disclosure\"\n    satisfied: true\n    evidence: \"docs/e.md\"\n"

func TestLintClosureConditionsInDirSyntheticAndLiveCorpus(t *testing.T) {
	dir := t.TempDir()
	ccWrite(t, filepath.Join(dir, "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", ccDoneYAML))
	ccWrite(t, filepath.Join(dir, "2-S-2-F-post-merge-closure.md"), ccDoc("2-S", "2-F", ccOpenYAML))
	ccWrite(t, filepath.Join(dir, "3-S-3-F-post-merge-closure.md"), "---\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n---\n")
	ccWrite(t, filepath.Join(dir, "evidence", "ignored.json"), "{}")
	v, err := LintClosureConditionsInDir(dir)
	if err != nil || len(v) != 0 {
		t.Fatalf("valid synthetic corpus must lint clean: %v %v", v, err)
	}

	bad := t.TempDir()
	ccWrite(t, filepath.Join(bad, "4-S-4-F-post-merge-closure.md"), ccDoc("4-S", "4-F", "  - condition: \"attest\"\n    satisfied: false\n    evidence: \"docs/e.md\"\n"))
	ccWrite(t, filepath.Join(bad, "5-S-5-F-post-merge-closure.md"), "---\nclosure_status: [unterminated\n---\n")
	v, err = LintClosureConditionsInDir(bad)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(v, "\n")
	if !strings.Contains(joined, "4-S-4-F-post-merge-closure.md") || !strings.Contains(joined, "owner") || !strings.Contains(joined, "5-S-5-F-post-merge-closure.md") {
		t.Fatalf("violations must name each offending file and field: %q", joined)
	}
	if !sort.StringsAreSorted(v) {
		t.Fatalf("violations must be deterministic (sorted): %q", v)
	}

	live, err := LintClosureConditionsInDir(filepath.Join("..", "..", "docs", "closure"))
	if err != nil || len(live) != 0 {
		t.Fatalf("live docs/closure corpus must lint with zero violations: %v %v", live, err)
	}
	if _, err := LintClosureConditionsInDir(filepath.Join(dir, "missing")); err != nil {
		t.Fatalf("an absent closure directory is not an error: %v", err)
	}
}

func TestScanOpenClosureConditionsReturnsStructuredSummaries(t *testing.T) {
	dir := t.TempDir()
	ccWrite(t, filepath.Join(dir, "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", ccDoneYAML))
	ccWrite(t, filepath.Join(dir, "2-S-2-F-post-merge-closure.md"), ccDoc("2-S", "2-F", ccDoneYAML+ccOpenYAML))
	got, err := ScanOpenClosureConditions(dir)
	if err != nil || len(got) != 1 {
		t.Fatalf("want exactly one open condition: %+v %v", got, err)
	}
	g := got[0]
	if g.ShipmentID != "2-S" || g.FeatureID != "2-F" || g.Condition != "attest" || g.Owner != "operator" ||
		g.DueUTC != "2026-11-05T00:00:00Z" || g.AttestationEvidence != "comment" || g.EscalationPath != "Step 0" ||
		g.BacklogItemID != "230.001-T" || g.Evidence != "docs/e.md" || filepath.Base(g.File) != "2-S-2-F-post-merge-closure.md" {
		t.Fatalf("summary fields wrong: %+v", g)
	}
	if none, err := ScanOpenClosureConditions(filepath.Join(dir, "missing")); err != nil || len(none) != 0 {
		t.Fatalf("absent closure dir yields no summaries: %+v %v", none, err)
	}
}

func ccShipment(t *testing.T, ws, dir, id, status string, deps ...string) {
	t.Helper()
	body := "---\nartifact_type: shipment\nid: " + id + "\nstatus: " + status + "\ntitle: t\n"
	if len(deps) > 0 {
		body += "dependencies:\n"
		for _, d := range deps {
			body += "    - " + d + "\n"
		}
	}
	body += "---\n"
	ccWrite(t, filepath.Join(ws, ".backlogit", dir, id+".md"), body)
}

func ccTask(t *testing.T, ws, dir, id, status string) {
	t.Helper()
	ccWrite(t, filepath.Join(ws, ".backlogit", dir, id+".md"), "---\nartifact_type: task\nid: "+id+"\nstatus: "+status+"\ntitle: t\n---\n")
}

func TestPredecessorClosureCompleteEvaluation(t *testing.T) {
	ws := t.TempDir()
	closure := filepath.Join(ws, "docs", "closure")
	// Predecessor 1-S shipped with an open condition tracked by 230.001-T (still queued).
	ccShipment(t, ws, "archive", "1-S", "archived")
	ccShipment(t, ws, "queue", "2-S", "queued", "1-S")
	ccWrite(t, filepath.Join(closure, "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", ccOpenYAML))
	ccTask(t, ws, "queue", "230.001-T", "queued")

	passed, token, msg, err := EvaluatePredecessorClosureComplete(ws, "2-S")
	if err != nil || passed || token != TokenPredecessorClosureIncomplete || !strings.Contains(msg, "1-S") {
		t.Fatalf("open predecessor condition must block with %s: passed=%v token=%q msg=%q err=%v", TokenPredecessorClosureIncomplete, passed, token, msg, err)
	}

	// A closure whose conditions are all satisfied is complete.
	ccWrite(t, filepath.Join(closure, "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", ccDoneYAML))
	passed, token, msg, err = EvaluatePredecessorClosureComplete(ws, "2-S")
	if err != nil || !passed || token != "" {
		t.Fatalf("complete predecessor closure must pass: passed=%v token=%q msg=%q err=%v", passed, token, msg, err)
	}

	// Satisfied conditions that still name a non-terminal backlog_item_id keep blocking.
	ccWrite(t, filepath.Join(closure, "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", strings.Replace(ccOpenYAML, "satisfied: false", "satisfied: true", 1)))
	passed, token, msg, err = EvaluatePredecessorClosureComplete(ws, "2-S")
	if err != nil || passed || token != TokenPredecessorClosureIncomplete || !strings.Contains(msg, "230.001-T") {
		t.Fatalf("non-terminal backlog_item_id must block: passed=%v token=%q msg=%q err=%v", passed, token, msg, err)
	}
	ccTask(t, ws, "archive", "230.001-T", "archived")
	_ = os.Remove(filepath.Join(ws, ".backlogit", "queue", "230.001-T.md"))
	if passed, token, msg, err = EvaluatePredecessorClosureComplete(ws, "2-S"); err != nil || !passed {
		t.Fatalf("terminal backlog_item_id must pass: passed=%v token=%q msg=%q err=%v", passed, token, msg, err)
	}

	// A non-complete (BLOCKED / pending compaction) closure blocks.
	ccWrite(t, filepath.Join(closure, "1-S-1-F-post-merge-closure.md"), "---\nclosure_status: \"BLOCKED\"\ncompaction_status: \"pending\"\n---\n")
	if passed, token, _, _ = EvaluatePredecessorClosureComplete(ws, "2-S"); passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("incomplete closure artifact must block: passed=%v token=%q", passed, token)
	}

	// No closure artifact for the predecessor, and no dependencies at all, are not blockers.
	if err := os.Remove(filepath.Join(closure, "1-S-1-F-post-merge-closure.md")); err != nil {
		t.Fatal(err)
	}
	if passed, _, _, err = EvaluatePredecessorClosureComplete(ws, "2-S"); err != nil || !passed {
		t.Fatalf("predecessor without a closure artifact must not block: passed=%v err=%v", passed, err)
	}
	ccShipment(t, ws, "queue", "3-S", "queued")
	if passed, _, _, err = EvaluatePredecessorClosureComplete(ws, "3-S"); err != nil || !passed {
		t.Fatalf("shipment without dependencies must pass: passed=%v err=%v", passed, err)
	}
	if passed, _, _, err = EvaluatePredecessorClosureComplete(ws, "99-S"); err != nil || !passed {
		t.Fatalf("an unknown shipment is left to the other gate checks: passed=%v err=%v", passed, err)
	}
}

func TestPredecessorClosureLegacyFilenameAndMultipleClosures(t *testing.T) {
	ws := t.TempDir()
	closure := filepath.Join(ws, "docs", "closure")
	ccShipment(t, ws, "archive", "100-S", "archived")
	ccShipment(t, ws, "queue", "101-S", "queued", "100-S")

	// A legacy date-prefixed closure filename is recognized and evaluated.
	legacy := filepath.Join(closure, "2026-10-01-100-S-feature-closure.md")
	ccWrite(t, legacy, ccDoc("100-S", "1-F", ccOpenYAML))
	if passed, token, _, err := EvaluatePredecessorClosureComplete(ws, "101-S"); err != nil || passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("an incomplete legacy-named closure must block: passed=%v token=%q err=%v", passed, token, err)
	}
	ccWrite(t, legacy, "---\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n---\n")
	if passed, _, _, err := EvaluatePredecessorClosureComplete(ws, "101-S"); err != nil || !passed {
		t.Fatalf("a complete legacy-named closure must pass: passed=%v err=%v", passed, err)
	}

	// Several canonical closures for one predecessor: every one must be complete.
	_ = os.Remove(legacy)
	ccWrite(t, filepath.Join(closure, "100-S-1-F-post-merge-closure.md"), "---\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n---\n")
	ccWrite(t, filepath.Join(closure, "100-S-2-F-post-merge-closure.md"), ccDoc("100-S", "2-F", ccOpenYAML))
	if passed, token, msg, err := EvaluatePredecessorClosureComplete(ws, "101-S"); err != nil || passed || token != TokenPredecessorClosureIncomplete || !strings.Contains(msg, "100-S-2-F") {
		t.Fatalf("one incomplete canonical closure must block: passed=%v token=%q msg=%q err=%v", passed, token, msg, err)
	}
}

func TestClosureArtifactCompleteRejectsNonListConditionsUnderReady(t *testing.T) {
	for _, bad := range []any{"none", map[string]any{"satisfied": true}, 3} {
		if ClosureArtifactComplete(map[string]any{"closure_status": "READY", "compaction_status": "done", "conditions": bad}) {
			t.Fatalf("READY with non-list conditions %#v must not be complete", bad)
		}
	}
}

func TestPredecessorClosureTreatsAllTerminalBacklogStatusesAsResolved(t *testing.T) {
	for _, status := range []string{"cancelled", "abandoned", "closed", "accepted", "rejected", "done", "archived"} {
		ws := t.TempDir()
		ccShipment(t, ws, "queue", "2-S", "queued", "230.001-T")
		ccTask(t, ws, "queue", "230.001-T", status)
		if passed, token, msg, err := EvaluatePredecessorClosureComplete(ws, "2-S"); err != nil || !passed {
			t.Errorf("status %q is terminal and must not block: passed=%v token=%q msg=%q err=%v", status, passed, token, msg, err)
		}
	}
	ws := t.TempDir()
	ccShipment(t, ws, "queue", "2-S", "queued", "230.001-T")
	ccTask(t, ws, "queue", "230.001-T", "queued")
	if passed, _, _, err := EvaluatePredecessorClosureComplete(ws, "2-S"); err != nil || passed {
		t.Fatalf("a queued dependency task must still block: passed=%v err=%v", passed, err)
	}
}

func TestPredecessorClosureEvaluationFailsClosedOnHostileOrAmbiguousInput(t *testing.T) {
	ws := t.TempDir()
	closure := filepath.Join(ws, "docs", "closure")

	// Unsafe ids are rejected before any path is built.
	if _, _, _, err := EvaluatePredecessorClosureComplete(ws, "../x"); err == nil {
		t.Fatal("a traversal shipment id must be an error")
	}
	ccShipment(t, ws, "queue", "2-S", "queued", "../../outside")
	if passed, token, _, err := EvaluatePredecessorClosureComplete(ws, "2-S"); err != nil || passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("a traversal dependency id must block: passed=%v token=%q err=%v", passed, token, err)
	}

	// A READY closure that still carries an open condition is not complete.
	ccShipment(t, ws, "queue", "2-S", "queued", "1-S")
	ccWrite(t, filepath.Join(closure, "1-S-1-F-post-merge-closure.md"), "---\nclosure_status: \"READY\"\ncompaction_status: \"done\"\nconditions:\n"+ccOpenYAML+"---\n")
	if passed, token, _, err := EvaluatePredecessorClosureComplete(ws, "2-S"); err != nil || passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("READY with an open condition must block: passed=%v token=%q err=%v", passed, token, err)
	}
	if ClosureArtifactComplete(map[string]any{"closure_status": "READY", "compaction_status": "done", "conditions": []any{ccOpen()}}) {
		t.Fatal("READY with an open condition must not be complete")
	}
	if !ClosureArtifactComplete(map[string]any{"closure_status": "READY", "compaction_status": "done", "conditions": []any{ccHistorical()}}) {
		t.Fatal("READY with only satisfied conditions stays complete")
	}

	// A mis-named closure candidate is ambiguous, never silently skipped.
	if err := os.Remove(filepath.Join(closure, "1-S-1-F-post-merge-closure.md")); err != nil {
		t.Fatal(err)
	}
	ccWrite(t, filepath.Join(closure, "1-S-notes.md"), "---\nclosure_status: \"READY\"\ncompaction_status: \"done\"\n---\n")
	if passed, token, _, err := EvaluatePredecessorClosureComplete(ws, "2-S"); err != nil || passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("an unrecognized closure candidate must block: passed=%v token=%q err=%v", passed, token, err)
	}

	// Non-blocking dependency types are ignored; mapping entries are understood.
	ccWrite(t, filepath.Join(ws, ".backlogit", "queue", "3-S.md"), "---\nartifact_type: shipment\nid: 3-S\nstatus: queued\ntitle: t\ndependencies:\n    - id: 1-S\n      type: relates_to\n---\n")
	if passed, _, _, err := EvaluatePredecessorClosureComplete(ws, "3-S"); err != nil || !passed {
		t.Fatalf("a relates_to dependency is not a predecessor: passed=%v err=%v", passed, err)
	}
	ccWrite(t, filepath.Join(ws, ".backlogit", "queue", "4-S.md"), "---\nartifact_type: shipment\nid: 4-S\nstatus: queued\ntitle: t\ndependencies:\n    - id: 1-S\n      type: blocks\n---\n")
	if passed, token, _, err := EvaluatePredecessorClosureComplete(ws, "4-S"); err != nil || passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("a mapping blocks dependency must be evaluated: passed=%v token=%q err=%v", passed, token, err)
	}

	// A torn shipment record is an error so callers fail closed.
	ccWrite(t, filepath.Join(ws, ".backlogit", "queue", "5-S.md"), "---\nid: [unterminated\n---\n")
	if _, _, _, err := EvaluatePredecessorClosureComplete(ws, "5-S"); err == nil {
		t.Fatal("an unparseable shipment record must be an error")
	}
}

func TestValidateClosureConditionsRejectsUnquotedTimestamp(t *testing.T) {
	// yaml.v3 decodes an unquoted timestamp to time.Time; the original text (date-only,
	// +00:00, ...) is lost, so due_utc must be a quoted string.
	unquoted := ccWith(ccOpen(), "due_utc", time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC))
	r := ValidateClosureConditions(ccFM(unquoted), false)
	if r.Passed || !strings.Contains(strings.Join(r.Violations, "\n"), "due_utc") {
		t.Fatalf("a time.Time due_utc must be rejected: %+v", r)
	}
	dir := t.TempDir()
	ccWrite(t, filepath.Join(dir, "7-S-7-F-post-merge-closure.md"), ccDoc("7-S", "7-F", strings.Replace(ccOpenYAML, "due_utc: \"2026-11-05T00:00:00Z\"", "due_utc: 2026-11-05", 1)))
	v, err := LintClosureConditionsInDir(dir)
	if err != nil || !strings.Contains(strings.Join(v, "\n"), "due_utc") {
		t.Fatalf("an unquoted date-only due_utc must fail the lint: %v %v", v, err)
	}
}

func TestClosureConditionTimestampsMustBeRealInstants(t *testing.T) {
	for _, bad := range []string{"2026-02-30T00:00:00Z", "2026-11-05T25:00:00Z", "2026-13-01T00:00:00Z"} {
		r := ValidateClosureConditions(ccFM(ccWith(ccOpen(), "due_utc", bad)), false)
		if r.Passed || !strings.Contains(strings.Join(r.Violations, "\n"), "due_utc") {
			t.Errorf("%s matches the shape but is not a real instant and must be rejected: %+v", bad, r)
		}
		if ClosureArtifactComplete(ccFM(ccWith(ccHistorical(), "due_utc", bad))) {
			t.Errorf("%s must make the closure artifact incomplete", bad)
		}
	}
}

func TestClosureArtifactCompleteRejectsNonListConditions(t *testing.T) {
	for _, status := range []string{"READY", "READY_WITH_CONDITIONS"} {
		fm := map[string]any{"closure_status": status, "compaction_status": "done", "conditions": map[string]any{"condition": "attest", "satisfied": false}}
		if ClosureArtifactComplete(fm) {
			t.Errorf("%s with a mapping-valued conditions must not be complete", status)
		}
		fm["conditions"] = "none"
		if ClosureArtifactComplete(fm) {
			t.Errorf("%s with a scalar conditions must not be complete", status)
		}
	}
}

func TestResolveClosureDirDefaultConfiguredAndInvalid(t *testing.T) {
	ws := t.TempDir()
	want := func(rel string) string {
		abs, err := filepath.EvalSymlinks(ws)
		if err != nil {
			t.Fatal(err)
		}
		return filepath.Join(abs, filepath.FromSlash(rel))
	}
	got, err := ResolveClosureDir(ws)
	if err != nil || got != want("docs/closure") {
		t.Fatalf("absent config must default to docs/closure: %q %v", got, err)
	}
	ccWrite(t, filepath.Join(ws, ".gsd", "config.yaml"), "docs:\n  root: \"knowledge\"\n  subdirectories:\n    closure: \"releases\"\n")
	if got, err = ResolveClosureDir(ws); err != nil || got != want("knowledge/releases") {
		t.Fatalf("configured closure dir must be used: %q %v", got, err)
	}
	ccWrite(t, filepath.Join(ws, ".gsd", "config.yaml"), "docs:\n  subdirectories:\n    plans: \"p\"\n")
	if got, err = ResolveClosureDir(ws); err != nil || got != want("docs/closure") {
		t.Fatalf("missing closure key must default: %q %v", got, err)
	}
	for name, cfg := range map[string]string{
		"traversal":  "docs:\n  root: \"../outside\"\n",
		"absolute":   "docs:\n  root: \"/etc\"\n",
		"backslash":  "docs:\n  subdirectories:\n    closure: \"a\\\\b\"\n",
		"non-string": "docs:\n  root: 7\n",
		"not yaml":   "docs: [unterminated\n",
	} {
		ccWrite(t, filepath.Join(ws, ".gsd", "config.yaml"), cfg)
		if got, err := ResolveClosureDir(ws); err == nil {
			t.Errorf("%s: invalid config must fail closed, got %q", name, got)
		}
	}
}

func TestResolveClosureDirAllowsDotPrefixedAndCurrentDirectoryRoots(t *testing.T) {
	ws := t.TempDir()
	abs, err := filepath.EvalSymlinks(ws)
	if err != nil {
		t.Fatal(err)
	}
	for cfg, want := range map[string]string{
		"docs:\n  root: \".\"\n":     "closure",
		"docs:\n  root: \".docs\"\n": ".docs/closure",
		"docs:\n  root: \".github/docs\"\n  subdirectories:\n    closure: \"rel\"\n": ".github/docs/rel",
	} {
		ccWrite(t, filepath.Join(ws, ".gsd", "config.yaml"), cfg)
		got, err := ResolveClosureDir(ws)
		if err != nil || got != filepath.Join(abs, filepath.FromSlash(want)) {
			t.Errorf("config %q: want %s, got %q %v", cfg, want, got, err)
		}
	}
}

func TestPredecessorClosureEvaluationBlocksOnMalformedBacklogItemID(t *testing.T) {
	ws := t.TempDir()
	ccShipment(t, ws, "archive", "1-S", "archived")
	ccShipment(t, ws, "queue", "2-S", "queued", "1-S")
	ccTask(t, ws, "queue", "230.001-T", "active")
	malformed := strings.Replace(ccOpenYAML, "satisfied: false", "satisfied: true", 1)
	malformed = strings.Replace(malformed, "backlog_item_id: \"230.001-T\"", "backlog_item_id: [230.001-T]", 1)
	ccWrite(t, filepath.Join(ws, "docs", "closure", "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", malformed))
	passed, token, msg, err := EvaluatePredecessorClosureComplete(ws, "2-S")
	if err != nil || passed || token != TokenPredecessorClosureIncomplete || !strings.Contains(msg, "backlog_item_id") {
		t.Fatalf("a malformed backlog_item_id must block, not skip the task lookup: passed=%v token=%q msg=%q err=%v", passed, token, msg, err)
	}
}

func TestPredecessorClosureEvaluationResolvesRelativeWorkspace(t *testing.T) {
	parent := t.TempDir()
	ws := filepath.Join(parent, "project")
	ccShipment(t, ws, "archive", "1-S", "archived")
	ccShipment(t, ws, "queue", "2-S", "queued", "1-S")
	ccWrite(t, filepath.Join(ws, "docs", "closure", "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", ccOpenYAML))
	t.Chdir(parent)
	got, err := ResolveClosureDir("project")
	if err != nil || filepath.Base(filepath.Dir(filepath.Dir(got))) != "project" {
		t.Fatalf("a relative workspace must resolve to <workspace>/docs/closure, not a doubled prefix: %q %v", got, err)
	}
	passed, token, _, err := EvaluatePredecessorClosureComplete("project", "2-S")
	if err != nil || passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("an open predecessor closure must block for a relative workspace: passed=%v token=%q err=%v", passed, token, err)
	}
}

func TestPredecessorClosureEvaluationUsesConfiguredClosureDir(t *testing.T) {
	ws := t.TempDir()
	ccWrite(t, filepath.Join(ws, ".gsd", "config.yaml"), "docs:\n  root: \"knowledge\"\n  subdirectories:\n    closure: \"releases\"\n")
	ccShipment(t, ws, "archive", "1-S", "archived")
	ccShipment(t, ws, "queue", "2-S", "queued", "1-S")
	ccWrite(t, filepath.Join(ws, "knowledge", "releases", "1-S-1-F-post-merge-closure.md"), ccDoc("1-S", "1-F", ccOpenYAML))
	passed, token, _, err := EvaluatePredecessorClosureComplete(ws, "2-S")
	if err != nil || passed || token != TokenPredecessorClosureIncomplete {
		t.Fatalf("an open closure under the configured directory must block: passed=%v token=%q err=%v", passed, token, err)
	}
	ccWrite(t, filepath.Join(ws, ".gsd", "config.yaml"), "docs:\n  root: \"../escape\"\n")
	if _, _, _, err := EvaluatePredecessorClosureComplete(ws, "2-S"); err == nil {
		t.Fatal("an invalid docs configuration must be an error so the gate fails closed")
	}
}

// --- 223.004-T (883C5ABE): stderrSnippet UTF-8 truncation and shipment digest bracketing ---

// bundle223004Fixture builds a queued shipment 090-S and the options for a failed (rc=1) execute_cascade_ship bundle.
func bundle223004Fixture(t *testing.T, stderr string) (*dlFixture, BuildCascadeEvidenceOptions) {
	t.Helper()
	f := linkedScenario(t, "", "Body\n")
	one := 1
	return f, BuildCascadeEvidenceOptions{
		Workspace: f.ws, ShipmentID: "090-S", VerificationMode: "execute_cascade_ship",
		PreClassification: EvaluateShipmentCascadeEligibility(f.ws, "090-S", ""),
		CommandExecuted:   []string{"backlogit", "shipment", "ship", "090-S"},
		CommandExitCode:   &one, CommandStderr: stderr, StorageRoot: f.root,
	}
}

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func TestBuildCascadeEvidenceBundleTruncatesStderrOnUTF8RuneBoundary(t *testing.T) {
	const marker = "...[truncated]"
	// Each rune straddles the byte cap at a different offset: 2-byte, 3-byte, and 4-byte runes.
	for _, rn := range []string{"é", "€", "😀"} {
		for pad := 0; pad < len(rn); pad++ {
			name := fmt.Sprintf("%s-pad%d", rn, pad)
			stderr := strings.Repeat("a", MaxStderrSnippetChars-pad-1) + strings.Repeat(rn, 8)
			if len(stderr) <= MaxStderrSnippetChars {
				t.Fatalf("harness precondition: %s stderr must exceed the cap", name)
			}
			_, opts := bundle223004Fixture(t, stderr)
			bundle, err := BuildCascadeEvidenceBundle(opts)
			if err != nil {
				t.Fatal(err)
			}
			snippet := bundle.CommandStderrSnippet
			body, hasMarker := strings.CutSuffix(snippet, marker)
			if !hasMarker || !strings.HasPrefix(stderr, body) || len(body) > MaxStderrSnippetChars {
				t.Errorf("%s: snippet must be a <=%d-byte prefix of stderr plus %q (marker=%v len=%d)", name, MaxStderrSnippetChars, marker, hasMarker, len(body))
				continue
			}
			if !utf8.ValidString(snippet) {
				t.Errorf("%s: truncated stderr snippet is not valid UTF-8 (cut mid-rune at byte %d)", name, len(body))
			}
			if len(body) <= MaxStderrSnippetChars-utf8.UTFMax {
				t.Errorf("%s: truncation must keep the largest rune boundary <= the cap, kept only %d bytes", name, len(body))
			}
		}
	}
}

func TestTruncateUTF8SafeLandsOnRuneBoundary(t *testing.T) {
	cases := []struct {
		name, in string
		max      int
		want     string
	}{
		{"short input is unchanged", "héllo", 10, "héllo"},
		{"exactly at the cap is unchanged", "abcd", 4, "abcd"},
		{"ascii over the cap", "abcdef", 4, "abcd...[truncated]"},
		{"cap lands on a rune boundary", "ab€cd", 5, "ab€...[truncated]"},
		{"cap splits a 3-byte rune after 1 byte", "ab€cd", 3, "ab...[truncated]"},
		{"cap splits a 3-byte rune after 2 bytes", "ab€cd", 4, "ab...[truncated]"},
		{"cap splits a 4-byte rune", "a😀b", 3, "a...[truncated]"},
		{"cap smaller than the first rune", "😀", 2, "...[truncated]"},
	}
	for _, c := range cases {
		if got := truncateUTF8Safe(c.in, c.max); got != c.want || !utf8.ValidString(got) {
			t.Errorf("%s: truncateUTF8Safe(%q, %d) = %q, want %q", c.name, c.in, c.max, got, c.want)
		}
	}
}

// TestBuildCascadeEvidenceBundleShortAndAsciiStderrCharacterization pins the truncation contract the rune-safe
// rewrite must keep for ASCII and under-cap stderr.
func TestBuildCascadeEvidenceBundleShortAndAsciiStderrCharacterization(t *testing.T) {
	_, opts := bundle223004Fixture(t, "  short stderr  ")
	bundle, err := BuildCascadeEvidenceBundle(opts)
	if err != nil || bundle.CommandStderrSnippet != "short stderr" {
		t.Fatalf("under-cap stderr must be trimmed and kept: %q err=%v", bundle.CommandStderrSnippet, err)
	}
	_, opts = bundle223004Fixture(t, strings.Repeat("e", MaxStderrSnippetChars+25))
	bundle, err = BuildCascadeEvidenceBundle(opts)
	want := strings.Repeat("e", MaxStderrSnippetChars) + "...[truncated]"
	if err != nil || bundle.CommandStderrSnippet != want {
		t.Fatalf("ascii over-cap stderr must keep exactly %d bytes then the marker (len=%d err=%v)", MaxStderrSnippetChars, len(bundle.CommandStderrSnippet), err)
	}
}

func TestBuildCascadeEvidenceBundleRecordsShipmentDigests(t *testing.T) {
	f, opts := bundle223004Fixture(t, "")
	shipPath := filepath.Join(f.root, "queue", "090-S.md")
	preDigest := fileSHA256(t, shipPath)
	opts.PreShipmentSHA256 = preDigest

	bundle, err := BuildCascadeEvidenceBundle(opts)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.PreShipmentSHA256 != preDigest || bundle.PostShipmentSHA256 != preDigest {
		t.Errorf("an untouched shipment must yield equal pre/post digests %s, got pre=%q post=%q", preDigest, bundle.PreShipmentSHA256, bundle.PostShipmentSHA256)
	}

	// An in-place edit of the shipment record changes the post digest only.
	if err := os.WriteFile(shipPath, []byte("---\nid: 090-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 090.001-T\n  note: edited\n---\nBody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bundle, err = BuildCascadeEvidenceBundle(opts)
	if err != nil {
		t.Fatal(err)
	}
	postDigest := fileSHA256(t, shipPath)
	if postDigest == preDigest {
		t.Fatalf("harness precondition: the edit must change the file digest")
	}
	if bundle.PreShipmentSHA256 != preDigest || bundle.PostShipmentSHA256 != postDigest {
		t.Errorf("want pre=%s post=%s after an in-place edit, got pre=%q post=%q", preDigest, postDigest, bundle.PreShipmentSHA256, bundle.PostShipmentSHA256)
	}

	// A shipment record that no longer exists has no digest.
	if err := os.Remove(shipPath); err != nil {
		t.Fatal(err)
	}
	bundle, err = BuildCascadeEvidenceBundle(opts)
	if err != nil {
		t.Fatal(err)
	}
	if bundle.PostShipmentSHA256 != "" {
		t.Errorf("a missing shipment record must have an empty post digest, got %q", bundle.PostShipmentSHA256)
	}
}

func TestCascadeEvidenceBundleToMapExposesShipmentDigests(t *testing.T) {
	b := CascadeEvidenceBundle{PreShipmentSHA256: strings.Repeat("a", 64), PostShipmentSHA256: strings.Repeat("b", 64)}
	got := b.ToMap()
	if got["pre_shipment_sha256"] != strings.Repeat("a", 64) || got["post_shipment_sha256"] != strings.Repeat("b", 64) {
		t.Errorf("ToMap must expose pre_shipment_sha256/post_shipment_sha256, got pre=%v post=%v", got["pre_shipment_sha256"], got["post_shipment_sha256"])
	}
}

func TestGatesLoadWorkspaceEngineCompatibilitySequenceAndMappingOverrides(t *testing.T) {
	const marker = "234.019-T:TestGatesLoadWorkspaceEngineCompatibilitySequenceAndMappingOverrides"

	ws := t.TempDir()
	gsdDir := filepath.Join(ws, ".gsd")
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cfgYAML := `schema_version: "1.3.0"
backlog:
  engine_compatibility:
    behaviors:
      shipment_ship_flat_cascade: ["0.9"]
`
	regYAML := `schema_version: "1.0.0"
tool_name: "backlogit"
engine_compatibility:
  behaviors:
    shipment_ship_flat_cascade:
      verified_minor_lines: ["0.10"]
`
	if err := os.WriteFile(filepath.Join(gsdDir, "config.yaml"), []byte(cfgYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gsdDir, "backlog-registry.yaml"), []byte(regYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	_, behaviors := LoadWorkspaceEngineCompatibility(ws)
	if lines := behaviors["shipment_ship_flat_cascade"]; len(lines) != 1 || lines[0] != "0.10" {
		t.Fatalf("%s: registry mapping override = %v, want [0.10]", marker, lines)
	}
	resolved, ok := ResolveBehaviorEngineLines(ws, "shipment_ship_flat_cascade")
	if !ok || len(resolved) != 1 || resolved[0] != "0.10" {
		t.Fatalf("%s: ResolveBehaviorEngineLines = %v, %t; want [0.10], true", marker, resolved, ok)
	}

	// Remove registry override so config SequenceNode override governs.
	if err := os.Remove(filepath.Join(gsdDir, "backlog-registry.yaml")); err != nil {
		t.Fatal(err)
	}
	seqResolved, seqOK := ResolveBehaviorEngineLines(ws, "shipment_ship_flat_cascade")
	if !seqOK || len(seqResolved) != 1 || seqResolved[0] != "0.9" {
		t.Fatalf("%s: config sequence override = %v, %t; want [0.9], true", marker, seqResolved, seqOK)
	}
}

func TestRunAllGates_AbortsBeforeExpensiveGatesOnLineEndingPreflightFailureAndCLIBaseFlag(t *testing.T) {
	const marker = "237.010-T:TestRunAllGates_AbortsBeforeExpensiveGatesOnLineEndingPreflightFailureAndCLIBaseFlag"

	initGitRepo := func(t *testing.T) string {
		t.Helper()
		ws := t.TempDir()
		run := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		run("init", "-b", "main")
		run("config", "user.name", "Test")
		run("config", "user.email", "test@example.com")
		if err := os.WriteFile(filepath.Join(ws, "clean.go"), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("add", "clean.go")
		run("commit", "-m", "init")
		return ws
	}

	t.Run("RunAllGates aborts before subprocess gates on CRLF/BOM/loneCR/missingEOF", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			content []byte
		}{
			{name: "crlf", content: []byte("package main\r\n")},
			{name: "lone_cr", content: []byte("package main\rfunc f() {}\n")},
			{name: "bom", content: []byte("\xef\xbb\xbfpackage main\n")},
			{name: "missing_eof_nl", content: []byte("package main")},
		} {
			t.Run(tc.name, func(t *testing.T) {
				ws := initGitRepo(t)
				target := filepath.Join(ws, "dirty.go")
				if err := os.WriteFile(target, tc.content, 0o644); err != nil {
					t.Fatal(err)
				}
				changed, err := DiscoverChangedFilesStrict(ws, false, "")
				if err != nil {
					t.Fatalf("%s: DiscoverChangedFilesStrict failed: %v", marker, err)
				}
				if len(changed) != 1 || changed[0] != "dirty.go" {
					t.Fatalf("%s: changed=%v, want [dirty.go]", marker, changed)
				}

				origSub := RunSubprocessGateFunc
				t.Cleanup(func() { RunSubprocessGateFunc = origSub })
				subCalls := 0
				RunSubprocessGateFunc = func([]string, string, time.Duration) (int, string, string, bool, error) {
					subCalls++
					return 0, "ok", "", false, nil
				}
				cfg := GateConfig{
					AttemptCeiling: 3,
					Checks: []CheckCommand{
						{Name: "go-test", CheckType: "test", Command: "go test ./...", Required: true},
					},
				}
				passed, results := RunAllGates(cfg, ws, changed, nil, true)
				if passed || subCalls != 0 || len(results) != 1 || results[0].Name != "line-endings-preflight" || !strings.Contains(results[0].FailureReason, "LINE_ENDING_PREFLIGHT_FAILED") {
					t.Fatalf("%s: %s passed=%v subCalls=%d results=%+v", marker, tc.name, passed, subCalls, results)
				}
			})
		}
	})

	t.Run("RunAllGates runs configured checks when changed files are clean LF", func(t *testing.T) {
		ws := initGitRepo(t)
		if err := os.WriteFile(filepath.Join(ws, "ok.go"), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		origSub := RunSubprocessGateFunc
		t.Cleanup(func() { RunSubprocessGateFunc = origSub })
		subCalls := 0
		RunSubprocessGateFunc = func([]string, string, time.Duration) (int, string, string, bool, error) {
			subCalls++
			return 0, "ok\tpkg\t0.1s\nPASS\n", "", false, nil
		}
		cfg := GateConfig{
			AttemptCeiling: 3,
			Checks: []CheckCommand{
				{Name: "go-test", CheckType: "test", Command: "go test ./...", Required: true},
			},
		}
		passed, results := RunAllGates(cfg, ws, []string{"ok.go"}, nil, true)
		if !passed || subCalls != 1 || len(results) != 1 || results[0].Name != "go-test" {
			t.Fatalf("%s: clean RunAllGates passed=%v subCalls=%d results=%+v", marker, passed, subCalls, results)
		}
	})

	t.Run("DiscoverChangedFilesStrict and SinceBase handle revision forms, spaces/unicode, staged-only, and invalid refs", func(t *testing.T) {
		ws := initGitRepo(t)
		run := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		spaceFile := "dir with space/café file.go"
		if err := os.MkdirAll(filepath.Join(ws, "dir with space"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(spaceFile)), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Staged-only file discovered in no-base mode without quotepath escaping.
		run("add", spaceFile)
		gotNoBase, err := DiscoverChangedFilesStrict(ws, false, "")
		if err != nil || len(gotNoBase) != 1 || gotNoBase[0] != spaceFile {
			t.Fatalf("%s: no-base staged space/unicode = %v, err=%v; want [%q]", marker, gotNoBase, err, spaceFile)
		}

		// Commit second revision so HEAD~1 / HEAD^ / main~1 work.
		run("commit", "-m", "second")
		for _, ref := range []string{"HEAD~1", "HEAD^", "main~1", "HEAD"} {
			got, err := DiscoverChangedFilesSinceBase(ws, ref)
			if err != nil {
				t.Fatalf("%s: DiscoverChangedFilesSinceBase(%q) err=%v", marker, ref, err)
			}
			if ref != "HEAD" && (len(got) != 1 || got[0] != spaceFile) {
				t.Fatalf("%s: DiscoverChangedFilesSinceBase(%q) = %v, want [%q]", marker, ref, got, spaceFile)
			}
		}

		for _, badRef := range []string{"", "   ", "--upload-pack=evil", "main:evil", "nonexistent-ref-deadbeef", "HEAD\n--evil"} {
			if _, err := DiscoverChangedFilesSinceBase(ws, badRef); err == nil {
				t.Fatalf("%s: expected error for invalid baseRef %q", marker, badRef)
			}
		}
		for _, badRef := range []string{"--upload-pack=evil", "main:evil", "nonexistent-ref-deadbeef"} {
			if _, err := DiscoverChangedFilesStrict(ws, false, badRef); err == nil {
				t.Fatalf("%s: expected error for invalid DiscoverChangedFilesStrict baseRef %q", marker, badRef)
			}
		}
	})
}
