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
	"github.com/softwaresalt/GSD/internal/procexec"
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
	nativeDispositionExec = func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
		launched++
		return procexec.ExecResult{}, nil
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

func retainedAuditReferrerFixture(t *testing.T, referrerCount, referrerPadding int) (*nativeCloseFixture, gates.DispositionPlanResult, []string) {
	t.Helper()
	f := newNativeCloseFixture(t)
	ids := make([]string, maxNativeAuditEntries)
	for i := range ids {
		ids[i] = fmt.Sprintf("%03d-DL", 100+i)
		f.write("queue/"+ids[i]+".md", "---\nid: "+ids[i]+"\nartifact_type: deliberation\nstatus: Completed\n---\nDL\n")
	}
	var shipment strings.Builder
	shipment.WriteString("---\nid: 050-S\nartifact_type: shipment\nstatus: shipped\ncustom_fields:\n  items:\n    - 050.001-T\n  linked_deliberations:\n")
	for _, id := range ids {
		shipment.WriteString("    - " + id + "\n")
	}
	shipment.WriteString("---\nBody\n")
	f.write("queue/050-S.md", shipment.String())

	refs := make([]string, referrerCount)
	for i := range refs {
		refs[i] = fmt.Sprintf("7%05d-%sT", i, strings.Repeat("R", referrerPadding))
		f.write("queue/"+refs[i]+".md", "---\nid: "+refs[i]+"\nartifact_type: task\nstatus: queued\n---\n"+strings.Join(ids, " ")+"\n")
	}

	plan := gates.ComputeLinkedDeliberationDisposition(f.ws, "050-S", gates.EngineVerdictVerified, f.root)
	if len(plan.Entries) != len(ids) {
		t.Fatalf("plan contains %d entries, want %d: %+v", len(plan.Entries), len(ids), plan)
	}
	for _, entry := range plan.Entries {
		if entry.Action != "retained" {
			t.Fatalf("entry %s action = %q, want retained: %s", entry.DeliberationID, entry.Action, entry.Reason)
		}
	}
	return f, plan, refs
}

func TestPreflightRejectsOversizedNativeAuditBeforeMutation(t *testing.T) {
	f, _, _ := retainedAuditReferrerFixture(t, 2300, 48)
	engineCalls := 0
	origEngine := nativeDispositionExec
	t.Cleanup(func() { nativeDispositionExec = origEngine })
	nativeDispositionExec = func(ctx context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
		engineCalls++
		return origEngine(ctx, spec)
	}

	out := f.closeRun()
	if out.ExitCode != ExitInput || !strings.Contains(out.Message, "BACKLOG_SIZE_UNSUPPORTED") ||
		!strings.Contains(out.Message, "projected") || !strings.Contains(out.Message, "allowed") {
		t.Fatalf("oversized audit outcome = %+v", out)
	}
	if *f.ship != 0 || engineCalls != 0 {
		t.Fatalf("oversized audit invoked shipment ship %d time(s) and linked-disposition engine %d time(s)", *f.ship, engineCalls)
	}
	if _, err := os.Stat(f.evidencePath()); !os.IsNotExist(err) {
		t.Fatalf("oversized audit wrote evidence: %v", err)
	}
	if _, err := os.Stat(f.jDir()); !os.IsNotExist(err) {
		t.Fatalf("oversized audit wrote journal: %v", err)
	}
}

func TestNativeAuditJustUnderCapPersistsEveryReferrer(t *testing.T) {
	f, _, refs := retainedAuditReferrerFixture(t, 1800, 0)
	out := f.closeRun()
	if out.ExitCode != ExitOK {
		t.Fatalf("near-cap audit outcome = %+v", out)
	}
	raw, err := os.ReadFile(f.evidencePath())
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) >= MaxEvidenceJSONBytes {
		t.Fatalf("persisted evidence = %d bytes, want under %d", len(raw), MaxEvidenceJSONBytes)
	}
	post, _ := loadEvidenceRecordMap(f.evidencePath())["post_close"].(map[string]any)
	auditRaw, err := json.Marshal(post[nativeDispositionAuditKey])
	if err != nil {
		t.Fatal(err)
	}
	var audit struct {
		Entries []struct {
			IDs []string `json:"live_referrer_ids"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(auditRaw, &audit); err != nil {
		t.Fatal(err)
	}
	if len(audit.Entries) != maxNativeAuditEntries {
		t.Fatalf("persisted %d audit entries, want %d", len(audit.Entries), maxNativeAuditEntries)
	}
	for entryIndex, entry := range audit.Entries {
		if len(entry.IDs) != len(refs) {
			t.Fatalf("audit entry %d persisted %d referrers, want %d", entryIndex, len(entry.IDs), len(refs))
		}
		for i, got := range entry.IDs {
			if got != refs[i] {
				t.Fatalf("audit entry %d referrer %d = %q, want %q", entryIndex, i, got, refs[i])
			}
		}
	}
}

func TestNativeAuditProjectionIsAnUpperBound(t *testing.T) {
	f, plan, _ := retainedAuditReferrerFixture(t, 900, 0)
	indexBuilds := 0
	orig := newReferrerIndex
	t.Cleanup(func() { newReferrerIndex = orig })
	newReferrerIndex = func(ctx context.Context, root, shipment string) (*gates.DeliberationReferrerIndex, error) {
		indexBuilds++
		return orig(ctx, root, shipment)
	}
	preflight, err := preflightNativeDispositions(t.Context(), f.root, plan, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if indexBuilds != 1 {
		t.Fatalf("preflight built %d referrer indexes, want exactly 1", indexBuilds)
	}
	out := f.closeRun()
	if out.ExitCode != ExitOK {
		t.Fatalf("mid-size audit outcome = %+v", out)
	}
	record := loadEvidenceRecordMap(f.evidencePath())
	post, _ := record["post_close"].(map[string]any)
	envelope := map[string]any{"post_close": map[string]any{nativeDispositionAuditKey: post[nativeDispositionAuditKey]}}
	serialized, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(serialized) > preflight.Reserve {
		t.Fatalf("serialized audit = %d bytes, exceeds preflight projection reserve %d bytes", len(serialized), preflight.Reserve)
	}
}
