package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindingRecordRejectsDuplicateAndCaseVariantKeys(t *testing.T) {
	bad := map[string]string{
		"duplicate-key":    `{"version":1,"shipment_id":"47-S","branch":"feat/first","branch":"feat/second"}`,
		"case-variant":     `{"version":1,"shipment_id":"47-S","branch":"feat/first","BRANCH":"feat/second"}`,
		"case-only-branch": `{"version":1,"shipment_id":"47-S","Branch":"feat/first"}`,
		"duplicate-id":     `{"version":1,"shipment_id":"47-S","shipment_id":"47-S","branch":"feat/first"}`,
	}
	for name, body := range bad {
		ws := t.TempDir()
		writeShipment(t, ws, "47-S", "Keys", "")
		writeBindingRecord(t, ws, "47-S", body)
		res := EvaluateBranchTopology(ws, "47-S", "lifecycle", "feat/first")
		if res.Status != "block" || res.Token != TokenImplementationBranchMalformed {
			t.Errorf("%s must fail closed as malformed: %+v", name, res)
		}
	}
}

func TestBindShipmentBranchRejectsInvalidUTF8WithoutWriting(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "48-S", "Utf8", "")
	_, err := BindShipmentBranch(ws, "48-S", "feat/bad\xff\xfename")
	if err == nil || !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
		t.Fatalf("invalid UTF-8 must be refused as malformed: %v", err)
	}
	if _, statErr := os.Stat(filepath.Dir(ShipmentBranchBindingPath(ws, "48-S"))); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be created for a refused branch: %v", statErr)
	}
}

func TestBindShipmentBranchPropagatesGitFailuresInsteadOfAssumingNoRepository(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	writeShipment(t, ws, "49-S", "Broken", "")
	// A .git entry that is not a valid repository: git cannot answer, so the bind must not proceed.
	if err := os.MkdirAll(filepath.Join(ws, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := BindShipmentBranch(ws, "49-S", "feat/unverifiable"); err == nil {
		t.Fatal("a repository git cannot verify must not be treated as ignoring the binding")
	}
	if _, statErr := os.Stat(ShipmentBranchBindingPath(ws, "49-S")); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be published when the ignore rule cannot be verified: %v", statErr)
	}
}

func TestBindShipmentBranchAllowsAWorkspaceWithoutAGitRepository(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "50-S", "NoGit", "")
	if outcome, err := BindShipmentBranch(ws, "50-S", "feat/no-repository"); err != nil || outcome != BindCreated {
		t.Fatalf("a workspace outside any repository has nothing to commit: outcome=%q err=%v", outcome, err)
	}
}
