package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBindingRecordRejectsUnpairedSurrogateEscapes(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "57-S", "Surrogate", "")
	writeBindingRecord(t, ws, "57-S", `{"version":1,"shipment_id":"57-S","branch":"feat/bad\ud800name"}`)
	res := EvaluateBranchTopology(ws, "57-S", "lifecycle", "feat/bad\ufffdname")
	if res.Status != "block" || res.Token != TokenImplementationBranchMalformed {
		t.Errorf("an unpaired surrogate must fail closed, never be repaired into another branch: %+v", res)
	}
}

func TestBindShipmentBranchRejectsReplacementRunes(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "58-S", "Replacement", "")
	_, err := BindShipmentBranch(ws, "58-S", "feat/a\ufffdb")
	if err == nil || !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
		t.Fatalf("a branch containing U+FFFD must be refused: %v", err)
	}
	if _, statErr := os.Stat(filepath.Dir(ShipmentBranchBindingPath(ws, "58-S"))); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be created for a refused branch: %v", statErr)
	}
}

func TestBranchBindingRejectsComponentsThatCannotHoldAGitLockFile(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "59-S", "Limit", "")
	long := "feat/" + strings.Repeat("a", 251)
	_, err := BindShipmentBranch(ws, "59-S", long)
	if err == nil || !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
		t.Fatalf("a 251-byte component must be refused before publishing: %v", err)
	}
	if _, statErr := os.Stat(filepath.Dir(ShipmentBranchBindingPath(ws, "59-S"))); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be created for a refused branch: %v", statErr)
	}
	if outcome, err := BindShipmentBranch(ws, "59-S", "feat/"+strings.Repeat("a", 250)); err != nil || outcome != BindCreated {
		t.Errorf("a 250-byte component leaves room for .lock and must be accepted: outcome=%q err=%v", outcome, err)
	}

	ws2 := t.TempDir()
	writeShipment(t, ws2, "60-S", "OnDisk", "")
	writeBindingRecord(t, ws2, "60-S", `{"version":1,"shipment_id":"60-S","branch":"`+long+`"}`)
	res := EvaluateBranchTopology(ws2, "60-S", "lifecycle", long)
	if res.Status != "block" || res.Token != TokenImplementationBranchMalformed {
		t.Errorf("an on-disk record with an overlong component must fail closed: %+v", res)
	}
}
