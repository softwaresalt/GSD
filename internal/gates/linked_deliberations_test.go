package gates

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDiscoverLinkedDeliberationsSourceDeliberationID(t *testing.T) {
	ship := map[string]any{"id": "001-S"}
	members := map[string]map[string]any{
		"001.001-T": {"custom_fields": map[string]any{"source_deliberation_id": "010-DL"}},
		"001.002-T": {"custom_fields": map[string]any{"source_deliberation_id": []any{"011-DL", "010-DL"}}},
		"001.003-T": {"custom_fields": map[string]any{"source_deliberation_id": "not-a-deliberation"}},
	}
	got := discoverLinkedDeliberations(ship, members)
	want := map[string][]string{
		"010-DL": {"001.001-T", "001.002-T"},
		"011-DL": {"001.002-T"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

type dlFixture struct {
	t    *testing.T
	ws   string
	root string
}

func newDLFixture(t *testing.T) *dlFixture {
	t.Helper()
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	for _, d := range []string{"queue", "archive"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &dlFixture{t: t, ws: ws, root: root}
}

func (f *dlFixture) put(loc, id, content string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.root, loc, id+".md"), []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// item writes a backlog file; extra must be complete frontmatter lines ending in a newline.
func (f *dlFixture) item(loc, id, artType, status, extra, body string) {
	f.t.Helper()
	fm := "---\nid: " + id + "\nartifact_type: " + artType + "\n"
	if status != "" {
		fm += "status: " + status + "\n"
	}
	f.put(loc, id, fm+extra+"---\n"+body)
}

func (f *dlFixture) shipment(id string, items ...string) {
	f.t.Helper()
	extra := "custom_fields:\n  items:\n"
	for _, it := range items {
		extra += "    - " + it + "\n"
	}
	f.item("queue", id, "shipment", "active", extra, "Body\n")
}

func (f *dlFixture) entries(engine string) map[string]DeliberationDispositionEntry {
	f.t.Helper()
	plan := ComputeLinkedDeliberationDisposition(f.ws, "090-S", engine, "")
	out := make(map[string]DeliberationDispositionEntry, len(plan.Entries))
	for _, e := range plan.Entries {
		out[e.DeliberationID] = e
	}
	return out
}

func (f *dlFixture) stash(lines ...string) {
	f.t.Helper()
	if err := os.WriteFile(filepath.Join(f.root, "stash.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// linkedScenario builds shipment 090-S whose member 090.001-T links 100-DL.
func linkedScenario(t *testing.T, memberExtra, memberBody string) *dlFixture {
	t.Helper()
	f := newDLFixture(t)
	f.shipment("090-S", "090.001-T")
	f.item("queue", "090.001-T", "task", "done", memberExtra, memberBody)
	return f
}

const strongLink = "custom_fields:\n  source_deliberation_id: 100-DL\n"

func assertDisposition(t *testing.T, e DeliberationDispositionEntry, outcome LinkedDeliberationOutcome, reason, action string) {
	t.Helper()
	if e.Outcome != outcome || e.ReasonCode != reason || e.Action != action {
		t.Fatalf("got outcome=%q reason=%q action=%q, want outcome=%q reason=%q action=%q (entry %+v)",
			e.Outcome, e.ReasonCode, e.Action, outcome, reason, action, e)
	}
}

func TestDiscoverLinkedDeliberationLinkSources(t *testing.T) {
	ship := map[string]any{"id": "001-S"}
	members := map[string]map[string]any{
		"001.001-T": {
			"custom_fields": map[string]any{"source_deliberation_id": "010-DL"},
			"references":    []any{"docs/decisions/x.md", "see 011-DL for context"},
			"description":   "relates to DL12",
		},
		"001.002-T": {"references": []any{"001.001-T", "012-DL"}},
	}
	bodies := map[string]string{"001.002-T": "Mentions 013-DL and 1.2.3-DL in prose.", "001.001-T": "mentions 010-DL again"}
	got := discoverDeliberationLinks(ship, "", members, bodies, nil)
	kinds := func(id string) []string {
		if info := got[id]; info != nil {
			return info.Kinds
		}
		return nil
	}
	if !reflect.DeepEqual(kinds("010-DL"), []string{"description", "source_deliberation_id"}) {
		t.Fatalf("010-DL kinds = %v", kinds("010-DL"))
	}
	if !reflect.DeepEqual(kinds("011-DL"), []string{"references"}) {
		t.Fatalf("011-DL kinds = %v", kinds("011-DL"))
	}
	if !reflect.DeepEqual(kinds("012-DL"), []string{"references"}) {
		t.Fatalf("012-DL kinds = %v", kinds("012-DL"))
	}
	if !reflect.DeepEqual(kinds("013-DL"), []string{"description"}) || !reflect.DeepEqual(kinds("1.2.3-DL"), []string{"description"}) {
		t.Fatalf("body-scanned kinds wrong: %v %v", kinds("013-DL"), kinds("1.2.3-DL"))
	}
	if !reflect.DeepEqual(kinds("DL12"), []string{"description"}) {
		t.Fatalf("DL12 kinds = %v", kinds("DL12"))
	}
}

func TestDiscoverLinkedDeliberationsExcludesClosureScope(t *testing.T) {
	ship := map[string]any{"id": "001-S"}
	members := map[string]map[string]any{
		"001.001-T": {"custom_fields": map[string]any{"source_deliberation_id": []any{"010-DL", "020-DL"}}},
	}
	got := discoverDeliberationLinks(ship, "", members, nil, map[string]bool{"001-S": true, "001.001-T": true, "020-DL": true})
	if _, ok := got["020-DL"]; ok {
		t.Fatalf("closure-scope deliberation must be excluded (H10): %v", got)
	}
	if _, ok := got["010-DL"]; !ok {
		t.Fatalf("out-of-scope deliberation must remain: %v", got)
	}
}

func TestComputeLinkedDeliberationDispositionStatusAllowlist(t *testing.T) {
	for _, st := range []string{"queued", "done", "accepted", "rejected", "Harvested", "Completed", "Deferred", "Superseded"} {
		t.Run("archives_"+st, func(t *testing.T) {
			f := linkedScenario(t, strongLink, "Body\n")
			f.item("queue", "100-DL", "deliberation", st, "", "DL\n")
			e := f.entries("VERIFIED")["100-DL"]
			assertDisposition(t, e, LinkedOutcomeArchived, "archived", "transition_and_archive")
			wantTarget := "Harvested"
			if TerminalDeliberationStatuses[st] {
				wantTarget = st
			}
			if e.TargetStatus != wantTarget {
				t.Fatalf("target status = %q, want %q", e.TargetStatus, wantTarget)
			}
		})
	}
	for _, st := range []string{"active", "blocked", "review"} {
		t.Run("retains_live_"+st, func(t *testing.T) {
			f := linkedScenario(t, strongLink, "Body\n")
			f.item("queue", "100-DL", "deliberation", st, "", "DL\n")
			assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedLiveStatus, "retained_live_status", "retained")
		})
	}
	for name, status := range map[string]string{"capitalized": "Active", "in_progress": "in-progress", "bool": "true", "missing": ""} {
		t.Run("fails_closed_"+name, func(t *testing.T) {
			f := linkedScenario(t, strongLink, "Body\n")
			f.item("queue", "100-DL", "deliberation", status, "", "DL\n")
			assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedLiveStatus, "unknown_or_invalid_status", "retained")
		})
	}
}

func TestComputeLinkedDeliberationDispositionArchiveResident(t *testing.T) {
	f := linkedScenario(t, strongLink, "Body\n")
	f.item("archive", "100-DL", "deliberation", "archived", "archived_status: queued\n", "DL\n")
	e := f.entries("")["100-DL"]
	assertDisposition(t, e, LinkedOutcomeAlreadyArchived, "already_archived", "noop_already_archived")

	f = linkedScenario(t, strongLink, "Body\n")
	f.item("archive", "100-DL", "deliberation", "done", "", "DL\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedLiveStatus, "archive_resident_status_not_archived", "retained")

	f = linkedScenario(t, strongLink, "Body\n")
	f.item("archive", "100-DL", "deliberation", "Harvested", "archived_status: Harvested\n", "DL\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedLiveStatus, "archive_resident_status_not_archived", "retained")
}

func TestComputeLinkedDeliberationDispositionEngineUnverified(t *testing.T) {
	f := linkedScenario(t, strongLink, "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	assertDisposition(t, f.entries("UNVERIFIED")["100-DL"], LinkedOutcomeRetainedEngineUnverified, "retained_engine_unverified", "retained")
	assertDisposition(t, f.entries("VERIFIED")["100-DL"], LinkedOutcomeArchived, "archived", "transition_and_archive")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeArchived, "archived", "transition_and_archive")
}

func TestComputeLinkedDeliberationDispositionSourceStashLink(t *testing.T) {
	f := linkedScenario(t, strongLink, "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "custom_fields:\n  source_stash_id: ABCD1234\n", "DL\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "retained_source_stash_link", "retained")
}

func TestComputeLinkedDeliberationDispositionSharedReference(t *testing.T) {
	setup := func() *dlFixture {
		f := linkedScenario(t, strongLink, "Body\n")
		f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
		return f
	}

	f := setup()
	f.item("queue", "777-T", "task", "pending", "", "Depends on deliberation 100-DL for design.\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "retained_shared_reference", "retained")

	f = setup()
	f.item("queue", "777-T", "task", "pending", "references:\n  - 100-DL\n", "x\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "retained_shared_reference", "retained")

	f = setup()
	f.item("queue", "888-S", "shipment", "queued", "custom_fields:\n  note: 100-DL\n", "x\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "retained_shared_reference", "retained")

	f = setup()
	f.stash(`{"id":"AAAA1111","state":"active","deliberation_id":"100-DL","text":"x"}`)
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "retained_shared_reference", "retained")

	f = setup()
	f.stash(`{"id":"AAAA1111","state":"harvested","deliberation_id":"100-DL","text":"x"}`, `{"id":"BBBB2222","text":"unrelated 1100-DL"}`)
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeArchived, "archived", "transition_and_archive")

	f = setup()
	f.item("queue", "777-T", "task", "pending", "", "Mentions 1100-DL and 100-DL2 only.\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeArchived, "archived", "transition_and_archive")

	f = setup()
	f.item("queue", "888-S", "shipment", "shipped", "", "Shipped earlier; mentions 100-DL.\n")
	f.item("archive", "555-T", "task", "archived", "", "Archived task mentions 100-DL.\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeArchived, "archived", "transition_and_archive")
}

func TestComputeLinkedDeliberationDispositionIncompleteSharedReferenceScanRetains(t *testing.T) {
	setup := func() *dlFixture {
		f := linkedScenario(t, strongLink, "Body\n")
		f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
		return f
	}

	f := setup()
	if err := os.MkdirAll(filepath.Join(f.root, "queue", "777-T.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "shared_reference_scan_incomplete", "retained")

	f = setup()
	f.item("queue", "778-T", "task", "pending", "", "Mentions 100-DL.\n")
	if err := os.Symlink(filepath.Join(f.root, "queue", "778-T.md"), filepath.Join(f.root, "queue", "777-T.md")); err != nil {
		t.Logf("symlink creation unavailable, skipping symlink case: %v", err)
	} else {
		if err := os.Remove(filepath.Join(f.root, "queue", "778-T.md")); err != nil {
			t.Fatal(err)
		}
		assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "shared_reference_scan_incomplete", "retained")
	}

	f = setup()
	if err := os.MkdirAll(filepath.Join(f.root, "stash.jsonl"), 0o755); err != nil {
		t.Fatal(err)
	}
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "shared_reference_scan_incomplete", "retained")
}

func TestComputeLinkedDeliberationDispositionWeakLinkGuard(t *testing.T) {
	f := linkedScenario(t, "", "Background: see 100-DL.\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedDescriptionMention, "retained_description_mention", "retained")

	f = linkedScenario(t, "references:\n  - 100-DL\n", "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	e := f.entries("")["100-DL"]
	assertDisposition(t, e, LinkedOutcomeRetainedDescriptionMention, "retained_description_mention", "retained")
	if !reflect.DeepEqual(e.LinkSources, []string{"references"}) {
		t.Fatalf("link sources = %v", e.LinkSources)
	}

	f = linkedScenario(t, strongLink, "Also mentioned in prose: 100-DL.\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	e = f.entries("")["100-DL"]
	assertDisposition(t, e, LinkedOutcomeArchived, "archived", "transition_and_archive")
	if !reflect.DeepEqual(e.LinkSources, []string{"description", "source_deliberation_id"}) {
		t.Fatalf("link sources = %v", e.LinkSources)
	}
}

func TestComputeLinkedDeliberationDispositionReadErrors(t *testing.T) {
	f := linkedScenario(t, strongLink, "Body\n")
	e := f.entries("")["100-DL"]
	assertDisposition(t, e, LinkedOutcomeRetainedReadError, "linked_deliberation_missing", "missing")

	f = linkedScenario(t, strongLink, "Body\n")
	f.put("queue", "100-DL", "---\nid: 100-DL\nstatus: queued\nstatus: queued\n---\nDL\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedReadError, "retained_read_error", "corrupt")

	f = linkedScenario(t, strongLink, "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	f.item("archive", "100-DL", "deliberation", "archived", "", "DL\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedAmbiguous, "retained_ambiguous", "corrupt")
}

func TestComputeLinkedDeliberationDispositionExcludesClosureScope(t *testing.T) {
	f := newDLFixture(t)
	f.shipment("090-S", "090.001-T", "101-DL")
	f.item("queue", "090.001-T", "task", "done", "custom_fields:\n  source_deliberation_id:\n    - 100-DL\n    - 101-DL\n", "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	f.item("queue", "101-DL", "deliberation", "queued", "", "DL\n")
	got := f.entries("")
	if _, ok := got["101-DL"]; ok {
		t.Fatalf("manifest-member deliberation must be excluded (H10): %v", got)
	}
	if _, ok := got["100-DL"]; !ok {
		t.Fatalf("expected 100-DL entry: %v", got)
	}
}

func TestPlanLinkedDeliberationDispositionsDelegatesToComputePlanner(t *testing.T) {
	f := linkedScenario(t, "", "Background: see 100-DL.\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	plan, err := PlanLinkedDeliberationDispositions(f.ws, "090-S", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Entries) != 1 || plan.Entries[0].Outcome != LinkedOutcomeRetainedDescriptionMention || !plan.DryRun {
		t.Fatalf("unexpected plan: %+v", plan)
	}
	if _, err := PlanLinkedDeliberationDispositions(f.ws, "090-S", "bogus", ""); err == nil {
		t.Fatal("invalid target status must error")
	}

	f = linkedScenario(t, strongLink, "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	plan, err = PlanLinkedDeliberationDispositions(f.ws, "090-S", "Completed", "")
	if err != nil || len(plan.Entries) != 1 || plan.Entries[0].TargetStatus != "Completed" {
		t.Fatalf("unexpected plan: %+v err=%v", plan, err)
	}
	if ids := plan.DeliberationIDs(); !reflect.DeepEqual(ids, []string{"100-DL"}) {
		t.Fatalf("DeliberationIDs = %v", ids)
	}
	m := plan.ToMap()["entries"].([]map[string]any)[0]
	if m["outcome"] != "archived" || m["reason_code"] != "archived" {
		t.Fatalf("outcome/reason_code missing from ToMap: %v", m)
	}
}

func TestLinkedDeliberationOutcomeEnumIsClosed(t *testing.T) {
	want := []LinkedDeliberationOutcome{
		"retained_read_error", "retained_ambiguous", "already-archived", "retained_engine_unverified",
		"retained_live_status", "retained_shared_reference", "retained_description_mention", "archived",
	}
	if !reflect.DeepEqual(LinkedDeliberationOutcomes, want) {
		t.Fatalf("outcomes = %v", LinkedDeliberationOutcomes)
	}
}
