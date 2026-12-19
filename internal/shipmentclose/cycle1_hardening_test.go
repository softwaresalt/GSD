package shipmentclose

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

func TestSupervisedCloseAbortsBeforeLaunchWhenSpawnedJournalCannotBePublished(t *testing.T) {
	// The journal directory path is a regular file, so the spawned journal cannot be saved.
	journalDir := filepath.Join(t.TempDir(), "journal-is-a-file")
	if err := os.WriteFile(journalDir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	launched := 0
	origShip := ExecuteShipSubprocessFunc
	origNative := nativeDispositionExec
	t.Cleanup(func() { ExecuteShipSubprocessFunc, nativeDispositionExec = origShip, origNative })
	ExecuteShipSubprocessFunc = func([]string, string, time.Duration) (int, string, string, bool) {
		launched++
		return 0, "{}", "", false
	}
	nativeDispositionExec = func(context.Context, ops.ExecSpec) (ops.ExecResult, error) {
		launched++
		return ops.ExecResult{}, nil
	}
	out := executeSupervisedClose(cascadeRunState{
		opts:     RunCascadeCloseOptions{Workspace: t.TempDir(), ShipmentID: "050-S", FeatureID: "050-F", ApplyLinkedDispositions: true},
		shipArgv: []string{"backlogit", "shipment", "ship", "050-S", "--yes", strings.Repeat("a", 40)},
		timeout:  60, journal: &CloseJournal{RunID: "run-1"}, jDir: journalDir, evPath: filepath.Join(t.TempDir(), "evidence.json"),
	})
	if launched != 0 {
		t.Fatalf("Backlogit was launched %d time(s) although the spawned journal was not durable", launched)
	}
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "spawned journal") || out.PostconditionVerdict != nil {
		t.Fatalf("outcome = %+v, want a non-mutating failure naming the spawned journal", out)
	}
}

func auditProgress(root string, ids ...string) *nativeDispositionProgress {
	p := &nativeDispositionProgress{Backlog: filepath.Base(root), Plan: gates.DispositionPlanResult{ShipmentID: "050-S"}}
	for _, id := range ids {
		p.Plan.Entries = append(p.Plan.Entries, gates.DeliberationDispositionEntry{DeliberationID: id, Action: "retained"})
	}
	return p
}

func TestNativeAuditPersistsEveryLiveReferrerFromOneIndex(t *testing.T) {
	f := newNativeCloseFixture(t)
	want := make([]string, 0, 40)
	for i := 0; i < 40; i++ {
		id := fmt.Sprintf("3%02d-T", i)
		want = append(want, id)
		f.write("queue/"+id+".md", "---\nid: "+id+"\nartifact_type: task\nstatus: queued\n---\nFollow up on 100-DL\n")
	}
	builds := 0
	orig := newReferrerIndex
	t.Cleanup(func() { newReferrerIndex = orig })
	newReferrerIndex = func(ctx context.Context, root, shipment string) (*gates.DeliberationReferrerIndex, error) {
		builds++
		return orig(ctx, root, shipment)
	}

	audit, err := buildNativeDispositionAudit(t.Context(), f.root, auditProgress(f.root, "100-DL", "101-DL", "102-DL"))
	if err != nil {
		t.Fatal(err)
	}
	if builds != 1 {
		t.Fatalf("the audit built %d referrer indexes for 3 entries, want exactly 1", builds)
	}
	raw, _ := json.Marshal(audit)
	var decoded struct {
		Entries []struct {
			ID    string   `json:"deliberation_id"`
			IDs   []string `json:"live_referrer_ids"`
			Count int      `json:"live_referrer_count"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded.Entries) != 3 {
		t.Fatalf("audit = %s (%v)", raw, err)
	}
	first := decoded.Entries[0]
	if first.Count != len(want) || len(first.IDs) != len(want) || strings.Join(first.IDs, ",") != strings.Join(want, ",") {
		t.Fatalf("100-DL persisted %d of %d referrers (count %d): %v", len(first.IDs), len(want), first.Count, first.IDs)
	}
	if decoded.Entries[1].Count != 0 || len(decoded.Entries[1].IDs) != 0 {
		t.Fatalf("an unreferenced entry reported referrers: %+v", decoded.Entries[1])
	}
}

func TestNativeAuditHonorsContextCancellation(t *testing.T) {
	f := newNativeCloseFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if audit, err := buildNativeDispositionAudit(ctx, f.root, auditProgress(f.root, "100-DL")); !errors.Is(err, context.Canceled) || audit != nil {
		t.Fatalf("canceled audit = %v, %v", audit, err)
	}
}

func TestPreflightBoundsEveryAuditEntryIncludingRetainedOnes(t *testing.T) {
	root := t.TempDir()
	plan := gates.DispositionPlanResult{ShipmentID: "050-S"}
	for i := 0; i <= maxNativeAuditEntries; i++ {
		plan.Entries = append(plan.Entries, gates.DeliberationDispositionEntry{DeliberationID: fmt.Sprintf("%03d-DL", i+1), Action: "retained"})
	}
	if _, err := preflightNativeDispositions(t.Context(), root, plan, nil, ""); err == nil || !strings.Contains(err.Error(), "BACKLOG_SIZE_UNSUPPORTED") {
		t.Fatalf("an audit with %d retained entries was admitted: %v", len(plan.Entries), err)
	}
	plan.Entries = plan.Entries[:maxNativeAuditEntries]
	if _, err := preflightNativeDispositions(t.Context(), root, plan, nil, ""); err != nil {
		t.Fatalf("the supported number of audit entries was refused: %v", err)
	}
}
