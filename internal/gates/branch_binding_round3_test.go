package gates

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindShipmentBranchRejectsWorkspaceDefaultBranches(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "51-S", "Default", "")
	for _, name := range []string{"main", "master"} {
		_, err := BindShipmentBranch(ws, "51-S", name)
		if err == nil || !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
			t.Errorf("%s: a default branch must be refused: %v", name, err)
		}
	}
	if _, statErr := os.Stat(filepath.Dir(ShipmentBranchBindingPath(ws, "51-S"))); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be created for a refused default branch: %v", statErr)
	}

	if !gitAvailable() {
		return
	}
	repo := t.TempDir()
	hermeticGit(t, repo, "init", "-b", "trunk-default")
	hermeticGit(t, repo, "commit", "--allow-empty", "-m", "init")
	hermeticGit(t, repo, "update-ref", "refs/remotes/origin/trunk-default", "HEAD")
	hermeticGit(t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk-default")
	writeShipment(t, repo, "52-S", "Detected", "")
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".gsd/gates/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := BindShipmentBranch(repo, "52-S", "trunk-default"); err == nil || !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
		t.Errorf("the detected workspace default must be refused: %v", err)
	}
}

func TestResolutionRejectsAnOnDiskBindingToADefaultBranch(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "53-S", "OnDisk", "")
	writeBindingRecord(t, ws, "53-S", `{"version":1,"shipment_id":"53-S","branch":"main"}`)
	res := EvaluateBranchTopology(ws, "53-S", "lifecycle", "main")
	if res.Status != "block" || res.Token != TokenImplementationBranchMalformed {
		t.Errorf("a binding to the default branch must fail closed: %+v", res)
	}
}

func TestBindingRecordRejectsInvalidUTF8Bytes(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "54-S", "Bytes", "")
	writeBindingRecord(t, ws, "54-S", "{\"version\":1,\"shipment_id\":\"54-S\",\"branch\":\"feat/bad\xffname\"}")
	res := EvaluateBranchTopology(ws, "54-S", "lifecycle", "feat/bad\ufffdname")
	if res.Status != "block" || res.Token != TokenImplementationBranchMalformed {
		t.Errorf("invalid UTF-8 must fail closed, never be repaired into another branch: %+v", res)
	}
}

func TestBindShipmentBranchSyncsTheDirectoryChainBeforeEverySuccess(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "55-S", "Sync", "")
	var synced []string
	original := syncBindingDir
	defer func() { syncBindingDir = original }()
	syncBindingDir = func(dir string) error {
		synced = append(synced, dir)
		return nil
	}
	if outcome, err := BindShipmentBranch(ws, "55-S", "feat/durable-binding"); err != nil || outcome != BindCreated {
		t.Fatalf("create: outcome=%q err=%v", outcome, err)
	}
	wantTail := []string{
		filepath.Join(ws, ".gsd", "gates", "shipment-branch"),
		filepath.Join(ws, ".gsd", "gates"),
		filepath.Join(ws, ".gsd"),
		ws,
	}
	if len(synced) < len(wantTail) || strings.Join(synced[len(synced)-len(wantTail):], "|") != strings.Join(wantTail, "|") {
		t.Errorf("the directory chain through the workspace must be synced: %v", synced)
	}

	synced = nil
	if outcome, err := BindShipmentBranch(ws, "55-S", "feat/durable-binding"); err != nil || outcome != BindUnchanged || len(synced) == 0 {
		t.Errorf("an idempotent retry must re-sync before reporting success: outcome=%q err=%v synced=%v", outcome, err, synced)
	}

	failure := errors.New("sync failed")
	syncBindingDir = func(string) error { return failure }
	if _, err := BindShipmentBranch(ws, "55-S", "feat/durable-binding"); !errors.Is(err, failure) {
		t.Errorf("a sync failure must be reported instead of unchanged: %v", err)
	}
	writeShipment(t, ws, "56-S", "SyncCreate", "")
	if _, err := BindShipmentBranch(ws, "56-S", "feat/durable-create"); !errors.Is(err, failure) {
		t.Errorf("a sync failure on create must be reported: %v", err)
	}
}
