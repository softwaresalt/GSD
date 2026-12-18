package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func runBindBranch(t *testing.T, args ...string) (map[string]any, int, string) {
	t.Helper()
	var out, errb bytes.Buffer
	rc := Run(append([]string{"shipment", "bind-branch", "--json"}, args...), &out, &errb)
	var payload map[string]any
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
			t.Fatalf("bind-branch output is not JSON: %v\n%s\n%s", err, out.String(), errb.String())
		}
	}
	return payload, rc, errb.String()
}

func bindFixture(t *testing.T, branch string) string {
	t.Helper()
	ws := topoFixture(t, branch, "")
	if err := os.WriteFile(filepath.Join(ws, ".gitignore"), []byte(".gsd/gates/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestShipmentBindBranchMakesTheBindingTheExplicitContract(t *testing.T) {
	ws := bindFixture(t, "feat/nine-bound")
	payload, rc, stderr := runBindBranch(t, "--workspace", ws, "--shipment", "9-S", "--branch", "feat/nine-bound")
	if rc != 0 || payload["status"] != "pass" || payload["outcome"] != "created" || payload["branch"] != "feat/nine-bound" ||
		payload["record"] != ".gsd/gates/shipment-branch/9-S.branch" {
		t.Fatalf("bind: rc=%d payload=%v stderr=%s", rc, payload, stderr)
	}
	for _, phase := range []string{"post_claim", "lifecycle"} {
		p, rc := runTopo(t, ws, phase)
		if rc != 0 || p["status"] != "pass" || p["resolution_source"] != "explicit_contract" || p["selected_branch"] != "feat/nine-bound" {
			t.Errorf("%s after bind: rc=%d %v", phase, rc, p)
		}
	}
	again, rc, _ := runBindBranch(t, "--workspace", ws, "--shipment", "9-S", "--branch", "feat/nine-bound")
	if rc != 0 || again["outcome"] != "unchanged" {
		t.Errorf("idempotent rebind: rc=%d %v", rc, again)
	}
}

func TestShipmentBindBranchRefusalsAndUsage(t *testing.T) {
	ws := bindFixture(t, "main")
	if _, rc, _ := runBindBranch(t, "--workspace", ws, "--shipment", "9-S", "--branch", "feat/first"); rc != 0 {
		t.Fatalf("initial bind failed: rc=%d", rc)
	}
	for _, tc := range []struct{ name, ship, branch, token string }{
		{"rebind", "9-S", "feat/second", "BRANCH_BINDING_CONFLICT"},
		{"backlog-id", "9-S", "feat/9-s-work", "BRANCH_CONTAINS_BACKLOG_ID"},
		{"malformed", "9-S", "-evil", "IMPLEMENTATION_BRANCH_MALFORMED"},
		{"unknown-shipment", "77-S", "feat/valid", "SHIPMENT_NOT_FOUND"},
	} {
		p, rc, _ := runBindBranch(t, "--workspace", ws, "--shipment", tc.ship, "--branch", tc.branch)
		if rc != 1 || p["status"] != "block" || p["token"] != tc.token {
			t.Errorf("%s: rc=%d %v", tc.name, rc, p)
		}
	}
	for _, args := range [][]string{
		{"--workspace", ws, "--branch", "feat/x"},
		{"--workspace", ws, "--shipment", "9-S"},
		{"--workspace", ws, "--shipment", "9-S", "--branch", "feat/x", "--unknown"},
		{"--workspace", ws, "--shipment", "9-S", "--shipment", "8-S", "--branch", "feat/x"},
	} {
		if _, rc, _ := runBindBranch(t, args...); rc != 2 {
			t.Errorf("usage error must exit 2: %v rc=%d", args, rc)
		}
	}
}
