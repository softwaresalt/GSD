package gates

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestBranchResolutionTokenMatchesTheLeadingTokenOnly(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "41-S", "Token", "    implementation_branch: feat/BRANCH_CONTAINS_BACKLOG_ID\n")
	writeBindingRecord(t, ws, "41-S", `{"version":1,"shipment_id":"41-S","branch":"feat/different"}`)
	res := EvaluateBranchTopology(ws, "41-S", "lifecycle", "feat/different")
	if res.Status != "block" || res.Token != TokenBranchBindingConflict {
		t.Errorf("a conflict naming a token-like branch must keep its own token: %+v", res)
	}
	if _, err := BindShipmentBranch(ws, "41-S", "feat/other"); err == nil || BranchResolutionToken(err) != TokenBranchBindingConflict {
		t.Errorf("bind must report the conflict token: %v", err)
	}
}

func TestBindShipmentBranchValidatesExistingStateBeforeReportingSuccess(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "42-S", "Disagree", "    implementation_branch: feat/field-owned\n")
	writeBindingRecord(t, ws, "42-S", `{"version":1,"shipment_id":"42-S","branch":"feat/different"}`)
	if outcome, err := BindShipmentBranch(ws, "42-S", "feat/field-owned"); err == nil || !strings.Contains(err.Error(), TokenBranchBindingConflict) {
		t.Fatalf("an existing conflicting binding must not be reported as satisfied: outcome=%q err=%v", outcome, err)
	}
}

func TestBindShipmentBranchRejectsAnOversizedRecordBeforeWriting(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "43-S", "Large", "")
	_, err := BindShipmentBranch(ws, "43-S", "feat/"+strings.Repeat("a", 5000))
	if err == nil || !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
		t.Fatalf("an unreadable-size record must be refused as malformed: %v", err)
	}
	if _, statErr := os.Stat(filepath.Dir(ShipmentBranchBindingPath(ws, "43-S"))); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be created for a refused record: %v", statErr)
	}
	if _, bindErr := BindShipmentBranch(ws, "43-S", "feat/valid"); bindErr != nil {
		t.Errorf("a later valid bind must still succeed: %v", bindErr)
	}
}

func TestBindShipmentBranchRefusesALinkedParentBeforeCreatingAnything(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	writeShipment(t, ws, "44-S", "Escape", "")
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, ".gsd", "gates")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := BindShipmentBranch(ws, "44-S", "feat/escaped"); err == nil {
		t.Fatal("a binding directory resolving outside the workspace must be refused")
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Errorf("nothing may be created outside the workspace: %v %v", entries, err)
	}
}

func TestBindShipmentBranchConcurrentBindersNeverOverwriteAWinner(t *testing.T) {
	for round := 0; round < 25; round++ {
		ws := t.TempDir()
		writeShipment(t, ws, "45-S", "Race", "")
		branches := []string{"feat/first-binder", "feat/second-binder"}
		start := make(chan struct{})
		var wg sync.WaitGroup
		results := make([]error, len(branches))
		outcomes := make([]BindOutcome, len(branches))
		for i := range branches {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				outcomes[i], results[i] = BindShipmentBranch(ws, "45-S", branches[i])
			}(i)
		}
		close(start)
		wg.Wait()
		created, refused := 0, 0
		winner := ""
		for i, err := range results {
			switch {
			case err == nil && outcomes[i] == BindCreated:
				created++
				winner = branches[i]
			case err != nil && errors.Is(err, ErrBranchBindingConflict):
				refused++
			default:
				t.Fatalf("round %d binder %d: outcome=%q err=%v", round, i, outcomes[i], err)
			}
		}
		if created != 1 || refused != 1 {
			t.Fatalf("round %d: exactly one binder may win: created=%d refused=%d", round, created, refused)
		}
		st, _, err := LoadShipmentBranchState(ws, "45-S")
		if err != nil || st.BoundBranch == nil || *st.BoundBranch != winner {
			t.Fatalf("round %d: record must keep the winner %q: %+v %v", round, winner, st, err)
		}
	}
}

func TestBindShipmentBranchRequiresAnEffectiveIgnoreInGitWorkspaces(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	writeShipment(t, ws, "46-S", "Ignore", "")
	_, err := BindShipmentBranch(ws, "46-S", "feat/ignored-binding")
	if err == nil || !strings.Contains(err.Error(), TokenBindingNotIgnored) {
		t.Fatalf("an unignored binding path must be refused with %s: %v", TokenBindingNotIgnored, err)
	}
	if _, statErr := os.Stat(ShipmentBranchBindingPath(ws, "46-S")); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be written when the path is not ignored: %v", statErr)
	}
	if err := os.WriteFile(filepath.Join(ws, ".gitignore"), []byte(".gsd/gates/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if outcome, err := BindShipmentBranch(ws, "46-S", "feat/ignored-binding"); err != nil || outcome != BindCreated {
		t.Fatalf("with the ignore rule in place: outcome=%q err=%v", outcome, err)
	}
}
