package gates

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeBindingRecord(t *testing.T, ws, id, body string) {
	t.Helper()
	path := ShipmentBranchBindingPath(ws, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestBindShipmentBranchGovernsResolutionAsExplicitContract(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "31-S", "Bound Capability", "")
	outcome, err := BindShipmentBranch(ws, "31-S", "feat/chosen-capability")
	if err != nil || outcome != BindCreated {
		t.Fatalf("bind: outcome=%q err=%v", outcome, err)
	}
	for _, phase := range []string{"post_claim", "lifecycle", "ambient"} {
		pass := EvaluateBranchTopology(ws, "31-S", phase, "feat/chosen-capability")
		if pass.Status != "pass" || pass.ResolutionSource != ResolutionExplicitContract ||
			pass.SelectedBranch != "feat/chosen-capability" ||
			!reflect.DeepEqual(pass.ExpectedBranches, []string{"feat/chosen-capability"}) {
			t.Errorf("%s bound pass: %+v", phase, pass)
		}
		blk := EvaluateBranchTopology(ws, "31-S", phase, "feat/bound-capability")
		if blk.Status != "block" || blk.Token != TokenBranchMismatch || blk.ResolutionSource != ResolutionExplicitContract {
			t.Errorf("%s title alias must not override the binding: %+v", phase, blk)
		}
	}
	if st, found, err := LoadShipmentBranchState(ws, "31-S"); err != nil || !found || st.ImplementationBranch != nil {
		t.Errorf("the Backlogit-owned field must stay absent: %+v found=%v err=%v", st, found, err)
	}
}

func TestBindShipmentBranchIsIdempotentAndRefusesRebinding(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "32-S", "Rebind", "")
	if _, err := BindShipmentBranch(ws, "32-S", "feat/first"); err != nil {
		t.Fatal(err)
	}
	if outcome, err := BindShipmentBranch(ws, "32-S", "feat/first"); err != nil || outcome != BindUnchanged {
		t.Fatalf("identical rebind: outcome=%q err=%v", outcome, err)
	}
	if _, err := BindShipmentBranch(ws, "32-S", "feat/second"); err == nil || !strings.Contains(err.Error(), TokenBranchBindingConflict) {
		t.Fatalf("a different branch must be refused with %s: %v", TokenBranchBindingConflict, err)
	}
	raw, err := os.ReadFile(ShipmentBranchBindingPath(ws, "32-S"))
	if err != nil || !strings.Contains(string(raw), "feat/first") || strings.Contains(string(raw), "feat/second") {
		t.Errorf("a refused rebind must leave the record untouched: %s %v", raw, err)
	}
}

func TestBindShipmentBranchRejectsUnsafeInputsWithoutWriting(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "33-S", "Inputs", "")
	cases := []struct{ name, id, branch, token string }{
		{"leading-hyphen", "33-S", "-evil", TokenImplementationBranchMalformed},
		{"dotdot", "33-S", "a..b", TokenImplementationBranchMalformed},
		{"backlog-id", "33-S", "feat/33-s-work", TokenBranchContainsBacklogID},
		{"unknown-shipment", "99-S", "feat/valid", TokenShipmentNotFound},
		{"path-like-shipment", "..", "feat/valid", TokenShipmentNotFound},
	}
	for _, c := range cases {
		if _, err := BindShipmentBranch(ws, c.id, c.branch); err == nil || !strings.Contains(err.Error(), c.token) {
			t.Errorf("%s: want %s, got %v", c.name, c.token, err)
		}
	}
	if _, err := os.Stat(filepath.Dir(ShipmentBranchBindingPath(ws, "33-S"))); !os.IsNotExist(err) {
		t.Errorf("a rejected bind must not create the binding directory: %v", err)
	}
}

func TestBindShipmentBranchRespectsBacklogitContract(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "34-S", "Field", "    implementation_branch: feat/field-owned\n")
	if outcome, err := BindShipmentBranch(ws, "34-S", "feat/field-owned"); err != nil || outcome != BindBacklogitContract {
		t.Fatalf("same branch as the field: outcome=%q err=%v", outcome, err)
	}
	if _, err := os.Stat(ShipmentBranchBindingPath(ws, "34-S")); !os.IsNotExist(err) {
		t.Errorf("no record is needed when Backlogit already owns the branch: %v", err)
	}
	if _, err := BindShipmentBranch(ws, "34-S", "feat/other"); err == nil || !strings.Contains(err.Error(), TokenBranchBindingConflict) {
		t.Fatalf("a branch differing from the field must be refused: %v", err)
	}
}

func TestResolutionFailsClosedOnConflictingOrMalformedBinding(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "35-S", "Conflict", "    implementation_branch: feat/field-owned\n")
	writeBindingRecord(t, ws, "35-S", `{"version":1,"shipment_id":"35-S","branch":"feat/different"}`)
	conflict := EvaluateBranchTopology(ws, "35-S", "lifecycle", "feat/field-owned")
	if conflict.Status != "block" || conflict.Token != TokenBranchBindingConflict || conflict.ResolutionSource != ResolutionExplicitContract {
		t.Errorf("conflict: %+v", conflict)
	}

	bad := map[string]string{
		"not-json":         `{`,
		"unknown-field":    `{"version":1,"shipment_id":"36-S","branch":"feat/ok","extra":true}`,
		"wrong-version":    `{"version":2,"shipment_id":"36-S","branch":"feat/ok"}`,
		"wrong-shipment":   `{"version":1,"shipment_id":"37-S","branch":"feat/ok"}`,
		"invalid-branch":   `{"version":1,"shipment_id":"36-S","branch":"-evil"}`,
		"backlog-id":       `{"version":1,"shipment_id":"36-S","branch":"feat/36-s-work"}`,
		"trailing-content": `{"version":1,"shipment_id":"36-S","branch":"feat/ok"} {}`,
	}
	for name, body := range bad {
		ws := t.TempDir()
		writeShipment(t, ws, "36-S", "Malformed", "")
		writeBindingRecord(t, ws, "36-S", body)
		res := EvaluateBranchTopology(ws, "36-S", "lifecycle", "feat/ok")
		if res.Status != "block" || (res.Token != TokenImplementationBranchMalformed && res.Token != TokenBranchContainsBacklogID) {
			t.Errorf("%s must fail closed, never fall back to the title alias: %+v", name, res)
		}
	}
}

func TestBindingIsIgnoredWithoutAShipmentRecordAndRejectsLinks(t *testing.T) {
	ws := t.TempDir()
	writeBindingRecord(t, ws, "38-S", `{"version":1,"shipment_id":"38-S","branch":"feat/orphan"}`)
	if r := EvaluateBranchTopology(ws, "38-S", "lifecycle", "feat/orphan"); r.Status != "block" || r.Token != TokenShipmentNotFound {
		t.Errorf("a binding must not make a missing shipment resolvable: %+v", r)
	}

	writeShipment(t, ws, "39-S", "Linked", "")
	target := filepath.Join(ws, "elsewhere.json")
	if err := os.WriteFile(target, []byte(`{"version":1,"shipment_id":"39-S","branch":"feat/escaped"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := ShipmentBranchBindingPath(ws, "39-S")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if r := EvaluateBranchTopology(ws, "39-S", "lifecycle", "feat/escaped"); r.Status != "block" {
		t.Errorf("a linked binding record must be rejected: %+v", r)
	}
}
