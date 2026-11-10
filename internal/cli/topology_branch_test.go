package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
)

func topology225Fixture(t *testing.T, branch, fields string) string {
	t.Helper()
	ws := filepath.Join(t.TempDir(), strings.ReplaceAll(t.Name(), "/", "_"))
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	topoFixture(t, branch, fields, ws)
	path := filepath.Join(ws, ".backlogit", "queue", "9-S.md")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(content), "status: active", "status: queued", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestGatePipelineTopology225PhaseContracts(t *testing.T) {
	for _, tc := range []struct {
		name, phase, target, other, fields, token string
		force                                     bool
		exit                                      int
	}{
		{"unobserved_claim", "post_claim", "queued", "", "", "CLAIM_NOT_OBSERVED", false, 3},
		{"unobserved_claim_forced_branch", "post_claim", "queued", "", "    implementation_branch: feat/other\n", "CLAIM_NOT_OBSERVED", true, 3},
		{"hard_block_wins_over_retry", "post_claim", "queued", "", "    implementation_branch: feat/other\n", "BRANCH_MISMATCH", false, 1},
		{"wrong_active", "post_claim", "queued", "active", "", "ACTIVE_SHIPMENT_INVARIANT_VIOLATED", false, 1},
		{"multiple_active", "lifecycle", "active", "active", "", "MULTIPLE_ACTIVE_SHIPMENTS", false, 1},
		{"pre_claim_hold", "pre_claim", "queued", "", "    items: [9.001-T]\n", "SHIPMENT_ON_HOLD", false, 1},
		{"post_claim_hold", "post_claim", "active", "", "    items: [9.001-T]\n", "SHIPMENT_ON_HOLD", false, 1},
		{"lifecycle_hold", "lifecycle", "active", "", "    items: [9.001-T]\n", "SHIPMENT_ON_HOLD", false, 1},
		{"lifecycle_unusable_hold_forced", "lifecycle", "active", "", "", "STASH_HOLD_SCAN_UNAVAILABLE", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := topology225Fixture(t, "feat/nine", tc.fields)
			path := filepath.Join(ws, ".backlogit", "queue", "9-S.md")
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(strings.Replace(string(content), "status: queued", "status: "+tc.target, 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			if tc.other != "" {
				holdWriteFile(t, ws, ".backlogit/queue/8-S.md", "---\nid: 8-S\nartifact_type: shipment\nstatus: "+tc.other+"\n---\n")
			}
			if tc.token == "SHIPMENT_ON_HOLD" {
				holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", "---\nid: 9.001-T\nartifact_type: task\nstatus: queued\ntitle: Task\n---\n")
				holdWriteFile(t, ws, ".backlogit/stash.jsonl", "{\"id\":\"H1\",\"text\":\"HOLD: task 9.001-T do not claim\"}\n")
			}
			if tc.token == "STASH_HOLD_SCAN_UNAVAILABLE" {
				holdWriteFile(t, ws, ".backlogit/stash.jsonl", "{broken\n")
			}
			defer recoverTopology225(t)
			pipelineTopologyShipmentChecks(ws, "9-S", tc.phase)
			var extra []string
			if tc.force {
				extra = append(extra, "--force")
			}
			payload, rc := runTopoArgs(t, ws, tc.phase, extra...)
			if rc != tc.exit || payload["exit_code"] != float64(tc.exit) || payload["token"] != tc.token {
				t.Fatalf("phase contract: rc=%d payload=%v; want %d/%s", rc, payload, tc.exit, tc.token)
			}
			wantStatus := "block"
			if tc.exit == 3 {
				wantStatus = "retry_required"
			}
			if payload["status"] != wantStatus {
				t.Errorf("status = %v, want %s", payload["status"], wantStatus)
			}
			if tc.name == "unobserved_claim_forced_branch" {
				audit, ok := payload["force_audit_log"].(string)
				if !ok || audit == "" {
					t.Fatal("force audit missing")
				}
				if _, err := os.Stat(audit); err != nil {
					t.Fatalf("force audit not durable: %v", err)
				}
			}
			if tc.token == "SHIPMENT_ON_HOLD" || tc.token == "STASH_HOLD_SCAN_UNAVAILABLE" {
				if check := holdCheck(payload); check == nil || check["status"] != "blocked" || check["token"] != tc.token {
					t.Fatalf("hold check missing or wrong: %v", check)
				}
			}
		})
	}
}

func topoFixture(t *testing.T, branch, customFields string, workspace ...string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	var ws string
	if len(workspace) == 0 {
		ws = t.TempDir()
	} else {
		ws = workspace[0]
	}
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("commit", "--allow-empty", "-m", "i")
	if branch != "main" {
		run("switch", "--create", branch)
	}
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nartifact_type: shipment\nid: 9-S\nstatus: queued\ntitle: Nine\n"
	if customFields != "" {
		body += "custom_fields:\n" + customFields
	}
	body += "---\n"
	if err := os.WriteFile(filepath.Join(q, "9-S.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func runTopo(t *testing.T, ws, phase string) (map[string]any, int) {
	t.Helper()
	topoPhase(t, ws, phase)
	var out, errb bytes.Buffer
	rc := Run([]string{"gate", "pipeline-topology", "--workspace", ws, "--mode", "agent", "--shipment", "9-S", "--phase", phase, "--json"}, &out, &errb)
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("phase %s: not JSON: %v\n%s\n%s", phase, err, out.String(), errb.String())
	}
	return payload, rc
}

func topoPhase(t *testing.T, ws, phase string) {
	t.Helper()
	path := filepath.Join(ws, ".backlogit", "queue", "9-S.md")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	status := "queued"
	if phase == "post_claim" || phase == "lifecycle" {
		status = "active"
	}
	body := strings.Replace(string(content), "status: queued\n", "status: "+status+"\n", 1)
	body = strings.Replace(body, "status: active\n", "status: "+status+"\n", 1)
	if body != string(content) {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGatePipelineTopologyEmitsResolutionFieldsOnPassAndBlock(t *testing.T) {
	for _, phase := range []string{"pre_claim", "post_claim", "lifecycle"} {
		ws := topoFixture(t, "feat/nine-explicit", "    implementation_branch: feat/nine-explicit\n")
		p, rc := runTopo(t, ws, phase)
		if rc != 0 || p["status"] != "pass" || p["resolution_source"] != "explicit_contract" || p["selected_branch"] != "feat/nine-explicit" {
			t.Errorf("%s pass: rc=%d %v", phase, rc, p)
		}
		if eb, ok := p["expected_branches"].([]any); !ok || len(eb) != 1 || eb[0] != "feat/nine-explicit" {
			t.Errorf("%s expected_branches: %v", phase, p["expected_branches"])
		}
	}
	ws := topoFixture(t, "feat/wrong", "    implementation_branch: feat/nine-explicit\n")
	p, rc := runTopo(t, ws, "post_claim")
	if rc != 1 || p["status"] != "block" || p["token"] != "BRANCH_MISMATCH" || p["resolution_source"] != "explicit_contract" {
		t.Errorf("mismatch block: rc=%d %v", rc, p)
	}
	ws = topoFixture(t, "feat/x", "    implementation_branch: -evil\n")
	p, rc = runTopo(t, ws, "lifecycle")
	if rc != 1 || p["token"] != "IMPLEMENTATION_BRANCH_MALFORMED" {
		t.Errorf("malformed block: rc=%d %v", rc, p)
	}
	if _, ok := p["selected_branch"]; !ok {
		t.Errorf("selected_branch must be emitted on the block path")
	}
}

func TestGatePipelineTopologyAmbientOnMainStaysPassing(t *testing.T) {
	ws := topoFixture(t, "main", "")
	var out, errb bytes.Buffer
	rc := Run([]string{"gate", "pipeline-topology", "--workspace", ws, "--mode", "ci", "--json"}, &out, &errb)
	if rc != 0 {
		t.Fatalf("ambient on main must pass (CI backstop): rc=%d %s %s", rc, out.String(), errb.String())
	}
	var p map[string]any
	_ = json.Unmarshal(out.Bytes(), &p)
	if p["resolution_source"] != "title_alias" {
		t.Errorf("ambient fields: %v", p)
	}
	if strings.Contains(out.String(), "--force") {
		t.Errorf("no --force anywhere")
	}
}

func TestGatePipelineTopologyForceOverridesBlockOnlyWithDurableAudit(t *testing.T) {
	ws := topoFixture(t, "feat/wrong", "    implementation_branch: feat/nine-explicit\n")
	topoPhase(t, ws, "post_claim")
	var out, errb bytes.Buffer
	rc := Run([]string{"gate", "pipeline-topology", "--workspace", ws, "--mode", "agent", "--shipment", "9-S", "--phase", "post_claim", "--force", "--json"}, &out, &errb)
	if rc != 0 {
		t.Fatalf("audited force should override: rc=%d %s %s", rc, out.String(), errb.String())
	}
	var p map[string]any
	_ = json.Unmarshal(out.Bytes(), &p)
	path, _ := p["force_audit_log"].(string)
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "BRANCH_MISMATCH") {
		t.Fatalf("force audit not durable: %v %s", err, b)
	}
	// Audit location unwritable -> the BLOCK stands.
	ws2 := topoFixture(t, "feat/wrong", "    implementation_branch: feat/nine-explicit\n")
	topoPhase(t, ws2, "post_claim")
	if err := os.WriteFile(filepath.Join(ws2, ".gsd"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errb.Reset()
	if rc := Run([]string{"gate", "pipeline-topology", "--workspace", ws2, "--mode", "agent", "--shipment", "9-S", "--phase", "post_claim", "--force", "--json"}, &out, &errb); rc != 1 {
		t.Fatalf("force without a durable audit must fail closed: rc=%d %s", rc, out.String())
	}
}

func holdWriteFile(t *testing.T, ws, rel, content string) {
	t.Helper()
	p := filepath.Join(ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runTopoForce(t *testing.T, ws string) (map[string]any, int) {
	t.Helper()
	var out, errb bytes.Buffer
	rc := Run([]string{"gate", "pipeline-topology", "--workspace", ws, "--mode", "agent", "--shipment", "9-S", "--phase", "pre_claim", "--force", "--json"}, &out, &errb)
	var p map[string]any
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatalf("not JSON: %v\n%s\n%s", err, out.String(), errb.String())
	}
	return p, rc
}

func holdCheck(p map[string]any) map[string]any {
	checks, _ := p["checks"].([]any)
	for _, c := range checks {
		if m, ok := c.(map[string]any); ok && m["name"] == "hold_eligibility" {
			return m
		}
	}
	return nil
}

func TestGatePipelineTopologyPreClaimBlocksOnShipmentHold(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "    items:\n        - 9.001-T\n")
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", "---\nartifact_type: task\nid: 9.001-T\nstatus: queued\ntitle: t\n---\n")
	holdWriteFile(t, ws, ".backlogit/stash.jsonl", `{"id":"S1","text":"HOLD: task 9.001-T do not claim until deliberation. Note"}`+"\n")
	p, rc := runTopo(t, ws, "pre_claim")
	if rc != 1 || p["status"] != "block" || p["token"] != "SHIPMENT_ON_HOLD" || holdCheck(p) == nil {
		t.Fatalf("dotted task-only hold must block the covering shipment: rc=%d %v", rc, p)
	}
	for _, phase := range []string{"post_claim", "lifecycle"} {
		if p, rc := runTopo(t, ws, phase); rc != 1 || p["status"] != "block" || p["token"] != "SHIPMENT_ON_HOLD" || holdCheck(p) == nil || holdCheck(p)["token"] != "SHIPMENT_ON_HOLD" {
			t.Errorf("%s must enforce holds: rc=%d %v", phase, rc, p)
		}
	}
	clean := topoFixture(t, "feat/nine", "    items:\n        - 9.001-T\n")
	if p, rc := runTopo(t, clean, "pre_claim"); rc != 0 || p["status"] != "pass" {
		t.Fatalf("no hold must pass: rc=%d %v", rc, p)
	}
}

func TestGatePipelineTopologyForcedBranchBlockStillEvaluatesHolds(t *testing.T) {
	const badBranch = "    implementation_branch: -evil\n    items:\n        - 9.001-T\n"
	task := "---\nartifact_type: task\nid: 9.001-T\nstatus: queued\ntitle: t\n---\n"

	// Unavailable scan: --force never overrides, even beside a forced branch block.
	ws := topoFixture(t, "main", badBranch)
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", task)
	holdWriteFile(t, ws, ".backlogit/stash.jsonl", "{corrupt\n")
	p, rc := runTopoForce(t, ws)
	hc := holdCheck(p)
	if rc != 1 || p["status"] != "block" || p["token"] != "STASH_HOLD_SCAN_UNAVAILABLE" || hc == nil || hc["token"] != "STASH_HOLD_SCAN_UNAVAILABLE" {
		t.Fatalf("forced branch block + unreadable stash must stay blocked: rc=%d %v", rc, p)
	}

	// Held shipment: force overrides, and the audit names every overridden token.
	ws = topoFixture(t, "main", badBranch)
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", task)
	holdWriteFile(t, ws, ".backlogit/stash.jsonl", `{"id":"S2","text":"HOLD: shipment 9-S must not be claimed"}`+"\n")
	p, rc = runTopoForce(t, ws)
	if rc != 0 || p["status"] != "pass" || p["forced"] != true {
		t.Fatalf("audited force must override branch + hold blocks: rc=%d %v", rc, p)
	}
	if hc := holdCheck(p); hc == nil || hc["token"] != "SHIPMENT_ON_HOLD" {
		t.Fatalf("hold check must be reported even when forced: %v", p)
	}
	path, _ := p["force_audit_log"].(string)
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), "IMPLEMENTATION_BRANCH_MALFORMED") || !strings.Contains(string(b), "SHIPMENT_ON_HOLD") {
		t.Fatalf("audit must record every overridden token: %v %s", err, b)
	}

	// Force on a hold alone is audited too.
	ws = topoFixture(t, "main", "    items:\n        - 9.001-T\n")
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", task)
	holdWriteFile(t, ws, ".backlogit/stash.jsonl", `{"id":"S3","text":"HOLD: shipment 9-S"}`+"\n")
	p, rc = runTopoForce(t, ws)
	path, _ = p["force_audit_log"].(string)
	if b, err := os.ReadFile(path); rc != 0 || err != nil || !strings.Contains(string(b), "SHIPMENT_ON_HOLD") {
		t.Fatalf("hold-only force must be audited: rc=%d %v %s", rc, err, b)
	}
}

func TestGatePipelineTopologyForceNeverOverridesUnusableHoldScan(t *testing.T) {
	task := "---\nartifact_type: task\nid: 9.001-T\nstatus: queued\ntitle: t\n---\n"
	cases := map[string]func(t *testing.T, ws string){
		"malformed queue YAML": func(t *testing.T, ws string) {
			holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", task)
			holdWriteFile(t, ws, ".backlogit/queue/bad.md", "---\nid: [unterminated\nstatus: : :\n---\n")
		},
		"queue item without frontmatter": func(t *testing.T, ws string) {
			holdWriteFile(t, ws, ".backlogit/queue/bad.md", "no frontmatter\n")
		},
		"queue item without id": func(t *testing.T, ws string) {
			holdWriteFile(t, ws, ".backlogit/queue/bad.md", "---\nartifact_type: task\nstatus: queued\n---\n")
		},
		"missing backlog root": func(t *testing.T, ws string) {
			if err := os.RemoveAll(filepath.Join(ws, ".backlogit")); err != nil {
				t.Fatal(err)
			}
		},
		"conflicting backlog roots": func(t *testing.T, ws string) {
			if err := os.MkdirAll(filepath.Join(ws, ".backlog", "queue"), 0o755); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			ws := topoFixture(t, "main", "    items:\n        - 9.001-T\n")
			mutate(t, ws)
			p, rc := runTopoForce(t, ws)
			hc := holdCheck(p)
			if rc != 1 || p["status"] != "block" || p["exit_code"] != float64(1) || p["token"] != "STASH_HOLD_SCAN_UNAVAILABLE" || hc == nil || hc["token"] != "STASH_HOLD_SCAN_UNAVAILABLE" {
				t.Fatalf("--force must not override an unusable hold scan: rc=%d %v", rc, p)
			}
			if _, ok := p["force_audit_log"]; ok {
				t.Fatalf("an unoverridable block must not write a force audit: %v", p)
			}
		})
	}
}

func TestGateDAGReadinessDegradesOnUnusableQueueItem(t *testing.T) {
	ws := t.TempDir()
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", "---\nartifact_type: task\nid: 9.001-T\nstatus: queued\ntitle: t\n---\n")
	holdWriteFile(t, ws, ".backlogit/queue/bad.md", "no frontmatter\n")
	var out, errb bytes.Buffer
	if rc := Run([]string{"gate", "dag-readiness", "--workspace", ws, "--json"}, &out, &errb); rc != 0 {
		t.Fatalf("rc=%d %s", rc, errb.String())
	}
	var p map[string]any
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p["status"] != "degraded" || p["authorizes_claim"] != false || p["next_eligible"] != nil {
		t.Fatalf("unusable queue item must degrade dag-readiness: %v", p)
	}
}

func TestGateDAGReadinessExcludesHeldTasks(t *testing.T) {
	ws := t.TempDir()
	holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nartifact_type: shipment\nid: 9-S\nstatus: active\ntitle: n\nlabels:\n    - hold\ncustom_fields:\n    items:\n        - 9.001-T\n---\n")
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", "---\nartifact_type: task\nid: 9.001-T\nstatus: queued\ntitle: t\n---\n")
	var out, errb bytes.Buffer
	if rc := Run([]string{"gate", "dag-readiness", "--workspace", ws, "--json"}, &out, &errb); rc != 0 {
		t.Fatalf("rc=%d %s", rc, errb.String())
	}
	var p map[string]any
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if rs, _ := p["ready_set"].([]any); len(rs) != 0 || p["next_eligible"] != nil || p["next_eligible_reason"] != "held" {
		t.Fatalf("container-held task must leave ready_set/next_eligible: %v", p)
	}
	if hi, _ := p["held_items"].(map[string]any); hi["9.001-T"] == nil {
		t.Fatalf("held_items must report the task: %v", p)
	}
}

func TestGitEnsureBranchRegisteredInDefaultRegistryWithoutMCPProjection(t *testing.T) {
	spec, ok := ops.DefaultRegistry().Get("git", "ensure-branch")
	if !ok {
		t.Fatal("git/ensure-branch must be registered in the default registry")
	}
	if spec.MCP {
		t.Fatal("git/ensure-branch is CLI-only (MCP:false) so .mcp.json tools stays unchanged")
	}
}

func topoCommitAll(t *testing.T, ws string) {
	t.Helper()
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-m", "fixture"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e.invalid")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
}

func runTopoArgs(t *testing.T, ws, phase string, extra ...string) (map[string]any, int) {
	t.Helper()
	var out, errb bytes.Buffer
	args := append([]string{"gate", "pipeline-topology", "--workspace", ws, "--mode", "agent", "--shipment", "9-S", "--phase", phase, "--json"}, extra...)
	rc := Run(args, &out, &errb)
	var p map[string]any
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatalf("phase %s: not JSON: %v\n%s\n%s", phase, err, out.String(), errb.String())
	}
	return p, rc
}

func TestGatePipelineTopologyPreClaimSurfacesWorktreeCleanlinessWhenAnotherCheckBlocks(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nartifact_type: shipment\nid: 9-S\nstatus: queued\ntitle: Nine\ndependencies:\n    - 8-S\n---\n")
	holdWriteFile(t, ws, ".backlogit/archive/8-S.md", "---\nartifact_type: shipment\nid: 8-S\nstatus: archived\narchived_status: shipped\ntitle: Eight\n---\n")
	holdWriteFile(t, ws, ".backlogit/queue/230.001-T.md", "---\nartifact_type: task\nid: 230.001-T\nstatus: queued\ntitle: open\n---\n")
	holdWriteFile(t, ws, "docs/closure/8-S-8-F-post-merge-closure.md", predecessorOpenClosure)
	p, rc := runTopo(t, ws, "pre_claim")
	if rc != 1 || p["token"] != "PREDECESSOR_CLOSURE_INCOMPLETE" {
		t.Fatalf("the predecessor block must stay primary: rc=%d %v", rc, p)
	}
	wc, ok := p["worktree_cleanliness"].(map[string]any)
	if !ok || wc["name"] != "worktree_cleanliness" {
		t.Fatalf("worktree_cleanliness must be exposed even when another check blocks: %v", p)
	}
	details, _ := wc["details"].(map[string]any)
	if _, ok := details["carry_forward_paths"]; !ok {
		t.Fatalf("missing carry_forward_paths: %v", wc)
	}
	if _, ok := details["stash_referenced_paths"]; !ok {
		t.Fatalf("missing stash_referenced_paths: %v", wc)
	}
}

func TestGatePipelineTopologyPreClaimCaptureKeepsStashCompanionDocCarryForward(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	topoCommitAll(t, ws)
	holdWriteFile(t, ws, "docs/intake.md", "# intake\n")
	holdWriteFile(t, ws, ".backlogit/stash.jsonl", `{"id":"A1","status":"active","text":"see docs/intake.md for details"}`+"\n")

	p, rc := runTopoArgs(t, ws, "pre_claim")
	if rc != 0 {
		t.Fatalf("pre_claim must pass: rc=%d %v", rc, p)
	}
	wc, _ := p["worktree_cleanliness"].(map[string]any)
	details, _ := wc["details"].(map[string]any)
	carried, _ := details["carry_forward_paths"].([]any)
	found := false
	for _, c := range carried {
		if c == "docs/intake.md" {
			found = true
		}
	}
	if !found {
		t.Fatalf("stash companion doc must stay carry-forward eligible: %v", wc)
	}
	if foreign, _ := details["foreign_excluded_paths"].([]any); len(foreign) != 0 {
		t.Fatalf("companion doc must not be foreign: %v", foreign)
	}
}

func TestGatePipelineTopologyBaselineCaptureAndForeignOverlap(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	topoCommitAll(t, ws)
	holdWriteFile(t, ws, "src/operator.go", "package src // operator\n")

	p, rc := runTopoArgs(t, ws, "pre_claim")
	if rc != 0 || p["status"] != "pass" {
		t.Fatalf("pre_claim must pass without capture: rc=%d %v", rc, p)
	}
	if _, err := os.Stat(filepath.Join(ws, ".gsd", "worktree-baseline.json")); !os.IsNotExist(err) {
		t.Fatalf("pre_claim must not create a baseline: %v", err)
	}
	if _, rc := runTopoArgs(t, ws, "pre_claim", "--capture-baseline"); rc != 0 {
		t.Fatalf("explicit baseline capture failed: rc=%d", rc)
	}
	if _, err := os.Stat(filepath.Join(ws, ".gsd", "worktree-baseline.json")); err != nil {
		t.Fatalf("explicit baseline capture missing: %v", err)
	}
	topoPhase(t, ws, "lifecycle")
	p, rc = runTopoArgs(t, ws, "lifecycle")
	wc, _ := p["worktree_cleanliness"].(map[string]any)
	details, _ := wc["details"].(map[string]any)
	if rc != 0 || wc["status"] != "pass" || len(details["foreign_excluded_paths"].([]any)) != 1 {
		t.Fatalf("an untouched foreign file must be excluded, not blocking: rc=%d %v", rc, p)
	}

	p, rc = runTopoArgs(t, ws, "lifecycle", "--owned-path", "src/operator.go")
	if rc != 1 || p["token"] != "FOREIGN_FILE_OVERLAP" {
		t.Fatalf("an agent-owned path that is also foreign must fail closed: rc=%d %v", rc, p)
	}

	holdWriteFile(t, ws, "src/operator.go", "package src // mutated\n")
	p, rc = runTopoArgs(t, ws, "lifecycle")
	if rc != 0 || p["status"] != "pass" {
		t.Fatalf("a disjoint mutated foreign file must remain ignored: rc=%d %v", rc, p)
	}
}

func TestGatePipelineTopologyPreservesExistingForeignBaseline(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	holdWriteFile(t, ws, ".backlogit/queue/8-S.md", "---\nartifact_type: shipment\nid: 8-S\nstatus: queued\ntitle: Eight\n---\n")
	topoCommitAll(t, ws)
	path := filepath.Join(ws, ".gsd", "worktree-baseline.json")
	initial := []byte("{\"schema_version\":\"1.0.0\",\"shipment_id\":\"8-S\",\"foreign_paths\":{}}\n")
	holdWriteFile(t, ws, ".gsd/worktree-baseline.json", string(initial))
	runTopoArgs(t, ws, "pre_claim")
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(initial, after) {
		t.Fatalf("read-only probe changed the existing baseline: %v", err)
	}
	p, _ := runTopoArgs(t, ws, "pre_claim", "--capture-baseline")
	wc, _ := p["worktree_cleanliness"].(map[string]any)
	if wc["token"] != "BASELINE_SHIPMENT_MISMATCH" {
		t.Fatalf("cross-shipment capture must be refused: %v", p)
	}
	after, err = os.ReadFile(path)
	if err != nil || !bytes.Equal(initial, after) {
		t.Fatalf("refused capture changed the existing baseline: %v", err)
	}
}

func TestGateLineEndingsDispatch(t *testing.T) {
	ws := topoFixture(t, "main", "")
	holdWriteFile(t, ws, "docs/check.md", "one\r\ntwo\r\n")
	var out, errb bytes.Buffer
	rc := Run([]string{"gate", "line-endings", "--workspace", ws, "--path", "docs/check.md", "--json"}, &out, &errb)
	var report struct {
		CRLFCount int `json:"crlf_count"`
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil || rc != 1 || report.CRLFCount != 1 {
		t.Fatalf("line-endings dispatch: rc=%d report=%s stderr=%s err=%v", rc, out.String(), errb.String(), err)
	}
}

func TestGatePipelineTopologyLifecycleAllowsOwnedPendingOutput(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	topoCommitAll(t, ws)
	if _, rc := runTopoArgs(t, ws, "pre_claim"); rc != 0 {
		t.Fatalf("pre_claim must pass: rc=%d", rc)
	}
	holdWriteFile(t, ws, "docs/memory/session.md", "# session\n")
	topoPhase(t, ws, "lifecycle")
	p, rc := runTopoArgs(t, ws, "lifecycle")
	if rc != 0 || p["status"] != "pass" {
		t.Fatalf("unowned pending output must be excluded: rc=%d %v", rc, p)
	}
	p, rc = runTopoArgs(t, ws, "lifecycle", "--owned-path", "docs/memory/session.md")
	if rc != 0 || p["status"] != "pass" {
		t.Fatalf("owned pending output must not block lifecycle: rc=%d %v", rc, p)
	}
	p, rc = runTopoArgs(t, ws, "post_claim", "--owned-path", "docs/memory/session.md")
	if rc != 0 {
		t.Fatalf("owned pending output must not block post_claim: rc=%d %v", rc, p)
	}
}

func TestGatePipelineTopologyDeletedDisjointForeignFileIgnored(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	topoCommitAll(t, ws)
	holdWriteFile(t, ws, "src/operator.go", "package src // operator\n")
	if _, rc := runTopoArgs(t, ws, "pre_claim"); rc != 0 {
		t.Fatalf("pre_claim must pass: rc=%d", rc)
	}
	if err := os.Remove(filepath.Join(ws, "src", "operator.go")); err != nil {
		t.Fatal(err)
	}
	topoPhase(t, ws, "lifecycle")
	p, rc := runTopoArgs(t, ws, "lifecycle")
	if rc != 0 || p["status"] != "pass" {
		t.Fatalf("a deleted disjoint foreign file must not block: rc=%d %v", rc, p)
	}
}
