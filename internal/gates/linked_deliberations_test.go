package gates

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/procexec"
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

func TestLiveDeliberationReferrersNamesEveryLiveReferrer(t *testing.T) {
	f := linkedScenario(t, strongLink, "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	f.item("queue", "777-T", "task", "pending", "", "Depends on deliberation 100-DL.\n")
	f.item("queue", "778-T", "task", "pending", "", "Mentions 1100-DL only.\n")
	f.stash(`{"id":"AAAA1111","state":"active","text":"revisit 100-DL"}`, `{"id":"BBBB2222","state":"harvested","text":"100-DL"}`)

	got, complete := LiveDeliberationReferrers(f.root, "090-S", "100-DL")
	if want := []string{"777-T", "stash:AAAA1111"}; !complete || !reflect.DeepEqual(got, want) {
		t.Fatalf("referrers = %v (complete=%v), want %v", got, complete, want)
	}
	if got, _ := LiveDeliberationReferrers(f.root, "090-S", "101-DL"); got == nil || len(got) != 0 {
		t.Fatalf("an unreferenced deliberation must report an empty, non-nil referrer list: %#v", got)
	}
}

func TestLiveDeliberationReferrersReportsIndexFailureAsIncomplete(t *testing.T) {
	original := newLiveDeliberationReferrerIndex
	t.Cleanup(func() { newLiveDeliberationReferrerIndex = original })
	newLiveDeliberationReferrerIndex = func(context.Context, string, string) (*DeliberationReferrerIndex, error) {
		return nil, errors.New("read malformed backlog source")
	}

	got, complete := LiveDeliberationReferrers(t.TempDir(), "090-S", "100-DL")
	if complete || got == nil || len(got) != 0 {
		t.Fatalf("index failure = %v (complete=%v), want a non-nil incomplete result", got, complete)
	}
}

func TestLiveDeliberationReferrersReportsMalformedSourcesIncomplete(t *testing.T) {
	for _, source := range []string{"queue", "archive", "stash"} {
		t.Run(source, func(t *testing.T) {
			f := linkedScenario(t, strongLink, "Body\n")
			switch source {
			case "queue", "archive":
				path := filepath.Join(f.root, source)
				if err := os.RemoveAll(path); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("not a directory"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "stash":
				f.stash(`{"id":`)
			}

			got, complete := LiveDeliberationReferrers(f.root, "090-S", "100-DL")
			if complete || got == nil {
				t.Fatalf("%s source = %v (complete=%v), want a non-nil incomplete result", source, got, complete)
			}
		})
	}
}

func TestSharedReferenceRecheckTreatsArchiveReferrersByDeclaredStatus(t *testing.T) {
	setup := func() *dlFixture {
		f := linkedScenario(t, strongLink, "Body\n")
		f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
		return f
	}

	// A file relocated into archive/ that still declares an open status, including done, is a live referrer.
	for _, status := range []string{"done", "queued", "active"} {
		f := setup()
		f.item("archive", "556-T", "task", status, "", "Archived directory, but declares "+status+" and mentions 100-DL.\n")
		assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeRetainedSharedReference, "retained_shared_reference", "retained")
		if got, _ := LiveDeliberationReferrers(f.root, "090-S", "100-DL"); !reflect.DeepEqual(got, []string{"556-T"}) {
			t.Fatalf("status %s: archive referrer not reported: %v", status, got)
		}
	}

	// A properly archived referrer is closed, whichever directory holds it.
	f := setup()
	f.item("archive", "556-T", "task", "archived", "archived_status: done\n", "Mentions 100-DL.\n")
	f.item("queue", "557-T", "task", "archived", "", "Mentions 100-DL.\n")
	assertDisposition(t, f.entries("")["100-DL"], LinkedOutcomeArchived, "archived", "transition_and_archive")
	if got, _ := LiveDeliberationReferrers(f.root, "090-S", "100-DL"); len(got) != 0 {
		t.Fatalf("archived referrers reported as live: %v", got)
	}
}

func TestDeliberationReferrerIndexReadsOnceAndHonorsCancellation(t *testing.T) {
	f := linkedScenario(t, strongLink, "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	f.item("queue", "101-DL", "deliberation", "queued", "", "DL\n")
	f.item("queue", "777-T", "task", "pending", "", "100-DL 101-DL adjacent, not 1100-DL or 100-DL2.\n")
	f.item("archive", "778-T", "task", "done", "", "Needs 101-DL.\n")

	index, err := NewDeliberationReferrerIndex(t.Context(), f.root, "090-S")
	if err != nil {
		t.Fatal(err)
	}
	// Every source was read at construction; later lookups must not touch the backlog again.
	for _, loc := range []string{"queue", "archive"} {
		if err := os.RemoveAll(filepath.Join(f.root, loc)); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string][]string{"100-DL": {"777-T"}, "101-DL": {"777-T", "778-T"}, "102-DL": {}} {
		if got, complete := index.Referrers(id); !complete || !reflect.DeepEqual(got, want) {
			t.Errorf("%s referrers = %v (complete=%v), want %v", id, got, complete, want)
		}
	}

	f2 := linkedScenario(t, strongLink, "Body\n")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if index, err := NewDeliberationReferrerIndex(ctx, f2.root, "090-S"); !errors.Is(err, context.Canceled) || index != nil {
		t.Fatalf("canceled context was not honored: %v, %v", index, err)
	}
}

func TestObserveNativeStashRecordsManifestLinksAndDigest(t *testing.T) {
	f := linkedScenario(t, strongLink, "Body\n")
	f.stash(`{"id":"AAAA1111","state":"active","text":"for 090.001-T"}`, `{"id":"BBBB2222","state":"archived","text":"090.001-T"}`, `{"id":"CCCC3333","text":"unrelated"}`)
	ids := []string{"090-S", "090.001-T", "100-DL"}

	first, err := ObserveNativeStash(f.root, ids)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"AAAA1111->090.001-T", "BBBB2222->090.001-T@archived"}; !reflect.DeepEqual(first.Links, want) || first.SHA256 == "" {
		t.Fatalf("observation = %+v, want links %v", first, want)
	}
	f.stash(`{"id":"AAAA1111","state":"archived","text":"for 090.001-T"}`, `{"id":"BBBB2222","state":"archived","text":"090.001-T"}`, `{"id":"CCCC3333","text":"unrelated"}`)
	second, err := ObserveNativeStash(f.root, ids)
	if err != nil {
		t.Fatal(err)
	}
	if second.SHA256 == first.SHA256 || !strings.Contains(StashLinkChange(first.Links, second.Links), "AAAA1111->090.001-T@archived") {
		t.Fatalf("a changed link was not visible: %+v then %+v (%s)", first, second, StashLinkChange(first.Links, second.Links))
	}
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

// --- 223.004-T (883C5ABE): INV-12 pre-gate predicate and ApplyLinkedDeliberationDispositions hardening ---

func TestCorruptOrDualHomedDispositionPlanHasCorruptOrAmbiguous(t *testing.T) {

	t.Run("synthetic entries", func(t *testing.T) {
		cases := []struct {
			name    string
			entries []DeliberationDispositionEntry
			want    bool
			wantIDs []string
		}{
			{"no entries", nil, false, nil},
			{"clean archive entry", []DeliberationDispositionEntry{{DeliberationID: "100-DL", Action: "transition_and_archive", Location: "queue", Outcome: LinkedOutcomeArchived}}, false, nil},
			{"missing is not corrupt", []DeliberationDispositionEntry{{DeliberationID: "100-DL", Action: "missing", Location: "missing", Outcome: LinkedOutcomeRetainedReadError}}, false, nil},
			{"action corrupt", []DeliberationDispositionEntry{{DeliberationID: "100-DL", Action: "corrupt", Location: "queue", Outcome: LinkedOutcomeRetainedReadError}}, true, []string{"100-DL"}},
			{"location corrupt", []DeliberationDispositionEntry{{DeliberationID: "101-DL", Action: "retained", Location: "corrupt", Outcome: LinkedOutcomeRetainedReadError}}, true, []string{"101-DL"}},
			{"outcome ambiguous", []DeliberationDispositionEntry{{DeliberationID: "102-DL", Action: "retained", Location: "queue", Outcome: LinkedOutcomeRetainedAmbiguous}}, true, []string{"102-DL"}},
			{"collects offending IDs in entry order only", []DeliberationDispositionEntry{
				{DeliberationID: "103-DL", Action: "corrupt", Location: "corrupt"},
				{DeliberationID: "104-DL", Action: "transition_and_archive", Location: "queue", Outcome: LinkedOutcomeArchived},
				{DeliberationID: "105-DL", Action: "retained", Outcome: LinkedOutcomeRetainedAmbiguous},
			}, true, []string{"103-DL", "105-DL"}},
		}
		for _, c := range cases {
			got, ids := DispositionPlanResult{Entries: c.entries}.HasCorruptOrAmbiguous()
			if got != c.want || !reflect.DeepEqual(ids, c.wantIDs) {
				t.Errorf("%s: HasCorruptOrAmbiguous() = (%v, %v), want (%v, %v)", c.name, got, ids, c.want, c.wantIDs)
			}
		}
	})

	t.Run("planned from a real backlog", func(t *testing.T) {
		build := func(kind string) *dlFixture {
			f := linkedScenario(t, strongLink, "Body\n")
			switch kind {
			case "corrupt":
				f.put("queue", "100-DL", "---\nid: 100-DL\nstatus: queued\nstatus: queued\n---\nDL\n")
			case "dual-homed":
				f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
				f.item("archive", "100-DL", "deliberation", "archived", "", "DL\n")
			case "clean":
				f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
			}
			return f
		}
		for _, kind := range []string{"corrupt", "dual-homed", "clean", "missing"} {
			f := build(kind)
			plan, err := PlanLinkedDeliberationDispositions(f.ws, "090-S", "", "")
			if err != nil {
				t.Fatal(err)
			}
			want := kind == "corrupt" || kind == "dual-homed"
			got, ids := plan.HasCorruptOrAmbiguous()
			if got != want || (want && !reflect.DeepEqual(ids, []string{"100-DL"})) {
				t.Errorf("%s plan: HasCorruptOrAmbiguous() = (%v, %v), want %v with [100-DL] when true", kind, got, ids, want)
			}
		}
	})
}

// applyFixture builds shipment 090-S linking a clean queued deliberation 100-DL, ready for a real apply.
func applyFixture(t *testing.T) *dlFixture {
	t.Helper()
	f := linkedScenario(t, strongLink, "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	if err := os.MkdirAll(filepath.Join(f.ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.ws, ".gsd", "config.yaml"), []byte("backlog:\n  tool: none\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestBacklogitDispositionsNeverFallBackToFileWrites(t *testing.T) {
	f := applyFixture(t)
	if err := os.WriteFile(filepath.Join(f.ws, ".gsd", "config.yaml"), []byte("backlog:\n  tool: backlogit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, ""); err == nil {
		t.Fatal("apply succeeded without a workspace backlogit binary")
	}
	if loc, _, _ := LocateItemFile(f.root, "100-DL"); loc != "queue" {
		t.Fatalf("deliberation was changed by fallback: location=%s", loc)
	}
}

func TestFileOnlyDeliberationDispositionsIgnoreLeftoverBacklogit(t *testing.T) {
	f := applyFixture(t)
	if err := os.Mkdir(filepath.Join(f.ws, ".bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"backlogit", "backlogit.exe"} {
		if err := os.WriteFile(filepath.Join(f.ws, ".bin", name), []byte("stale installer artifact"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil || plan.AppliedCount != 1 {
		t.Fatalf("configured file-only adapter was not used: %+v, %v", plan, err)
	}
}

func TestFileDispositionAcceptsManualAdapterCustomRoot(t *testing.T) {
	f := applyFixture(t)
	custom := filepath.Join(f.ws, "backlog")
	if err := os.Rename(f.root, custom); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.ws, ".gsd", "config.yaml"), []byte("backlog:\n  tool: manual\n  directory: backlog\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, dryRun := range []bool{true, false} {
		plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", dryRun, custom)
		if err != nil || len(plan.Entries) != 1 || (plan.AppliedCount == 0) != dryRun {
			t.Fatalf("custom-root disposition dry-run=%v: %+v, %v", dryRun, plan, err)
		}
	}
}

func TestBacklogitDeliberationPlanCommandsAndFailure(t *testing.T) {
	tests := []struct {
		name, action, location, current, target, observed string
		failAt                                            int
		want                                              [][]string
	}{
		{"queued legacy label", "transition_and_archive", "queue", "queued", "Harvested", "done", 0, [][]string{
			{"move", "100-DL", "--status", "active"}, {"move", "100-DL", "--status", "done"}, {"archive", "100-DL"},
		}},
		{"terminal", "transition_and_archive", "queue", "accepted", "Harvested", "accepted", 0,
			[][]string{{"archive", "100-DL"}}},
		{"explicit target differs from terminal", "transition_and_archive", "queue", "rejected", "accepted", "", 1,
			[][]string{{"move", "100-DL", "--status", "accepted"}}},
		{"repair", "repair_archived_metadata", "archive", "archived", "rejected", "rejected", 0,
			[][]string{{"reconcile", "100-DL", "--target-status", "rejected", "--actor", "ship", "--reason", "fixture reason"}}},
		{"partial transition", "transition_and_archive", "queue", "queued", "done", "", 2,
			[][]string{{"move", "100-DL", "--status", "active"}, {"move", "100-DL", "--status", "done"}}},
		{"incorrect archive result", "transition_and_archive", "queue", "accepted", "accepted", "done", 0,
			[][]string{{"archive", "100-DL"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newDLFixture(t)
			f.item(tt.location, "100-DL", "deliberation", tt.current, "", "")
			entries := []DeliberationDispositionEntry{{
				DeliberationID: "100-DL", Action: tt.action, Location: tt.location,
				CurrentStatus: tt.current, TargetStatus: tt.target, Reason: "fixture reason",
			}}
			if tt.failAt != 0 {
				entries = append(entries, DeliberationDispositionEntry{DeliberationID: "101-DL", Action: tt.action})
			}
			binary := filepath.Join(f.ws, ".bin", "backlogit")
			calls := 0
			result, err := ApplyBacklogitDeliberationPlan(t.Context(), f.ws, f.root, binary, DispositionPlanResult{Entries: entries},
				func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
					if calls >= len(tt.want) {
						t.Fatalf("unexpected command: %v", spec.Argv)
					}
					want := append([]string{binary, "--cwd", f.ws, "--no-update-check"}, tt.want[calls]...)
					if !reflect.DeepEqual(spec.Argv, want) || !reflect.DeepEqual(spec.Allowlist, []string{binary}) {
						t.Fatalf("command = %v (allowlist %v), want %v", spec.Argv, spec.Allowlist, want)
					}
					calls++
					if calls == tt.failAt {
						return procexec.ExecResult{ExitCode: 1, Stderr: []byte("transition refused")}, nil
					}
					if tt.failAt != 0 {
						f.item("queue", "100-DL", "deliberation", "active", "", "")
					} else if calls == len(tt.want) {
						if tt.location == "queue" {
							if err := os.Remove(filepath.Join(f.root, "queue", "100-DL.md")); err != nil {
								t.Fatal(err)
							}
						}
						f.item("archive", "100-DL", "deliberation", "archived", "archived_status: "+tt.observed+"\n", "")
					}
					return procexec.ExecResult{}, nil
				})
			if calls != len(tt.want) {
				t.Fatalf("ran %d commands, want %d", calls, len(tt.want))
			}
			got := result.Entries[0]
			switch tt.name {
			case "explicit target differs from terminal":
				if err == nil || got.Action != DeliberationActionApplyFailed || got.CurrentStatus != "rejected" {
					t.Fatalf("unsupported target transition was not refused: %+v, %v", result, err)
				}
			case "partial transition":
				if err == nil || got.Action != DeliberationActionApplyFailed || got.CurrentStatus != "active" ||
					got.Location != "queue" || !strings.Contains(got.Reason, "transition refused") ||
					result.Entries[1].Action != DeliberationActionNotApplied || result.AppliedCount != 0 {
					t.Fatalf("partial transition reported as %+v: %v", result, err)
				}
			case "incorrect archive result":
				if err == nil || got.CurrentStatus != "archived" || got.ArchivedStatus == nil || *got.ArchivedStatus != "done" || result.AppliedCount != 0 {
					t.Fatalf("unexpected archive status reported as %+v: %v", result, err)
				}
			default:
				if err != nil || result.AppliedCount != 1 || got.CurrentStatus != "archived" ||
					got.ArchivedStatus == nil || *got.ArchivedStatus != tt.observed {
					t.Fatalf("apply result = %+v, err = %v", result, err)
				}
			}
		})
	}
}

func TestBacklogitDispositionRequiresCurrentManifestProvenance(t *testing.T) {
	for _, tt := range []struct {
		name, link, query, expected string
	}{
		{"dependency only", "dependencies: [100-DL]\n", "", "retained_no_manifest_provenance"},
		{"active stash link", strongLink, `[{"active_links":1}]`, "retained_active_stash_links"},
		{"unverifiable stash", strongLink, `{}`, "retained_active_stash_links"},
		{"explicit accepted target", strongLink, `[{"active_links":0}]`, "archived"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := linkedScenario(t, tt.link, "Body\n")
			f.item("queue", "100-DL", "deliberation", "queued", "", "Decision\n")
			plan, err := PlanLinkedDeliberationDispositions(f.ws, "090-S", "accepted", f.root)
			if err != nil || len(plan.Entries) != 1 {
				t.Fatalf("plan = %+v, err = %v", plan, err)
			}
			var commands []string
			got, err := ApplyBacklogitDeliberationPlan(t.Context(), f.ws, f.root, "backlogit", plan,
				func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
					args := spec.Argv[4:]
					switch args[0] {
					case "--log-level":
						if tt.query == "" {
							t.Fatalf("unexpected stash query: %v", args)
						}
						return procexec.ExecResult{Stdout: []byte(tt.query)}, nil
					case "move":
						commands = append(commands, args[3])
						f.item("queue", "100-DL", "deliberation", args[3], "", "Decision\n")
					case "archive":
						commands = append(commands, "archive")
						if err := os.Remove(filepath.Join(f.root, "queue", "100-DL.md")); err != nil {
							t.Fatal(err)
						}
						f.item("archive", "100-DL", "deliberation", "archived", "archived_from: .backlogit/queue/100-DL.md\narchived_status: accepted\n", "Decision\n")
					default:
						t.Fatalf("unexpected command %v", args)
					}
					return procexec.ExecResult{}, nil
				})
			if err != nil || got.Entries[0].ReasonCode != tt.expected {
				t.Fatalf("disposition = %+v, err = %v", got, err)
			}
			var want []string
			if tt.expected == "archived" {
				want = []string{"active", "accepted", "archive"}
			}
			if !reflect.DeepEqual(commands, want) {
				t.Fatalf("mutations = %v, want %v", commands, want)
			}
		})
	}
}

func applyEntry(t *testing.T, plan DispositionPlanResult, id string) (DeliberationDispositionEntry, bool) {
	t.Helper()
	for _, e := range plan.Entries {
		if e.DeliberationID == id {
			return e, true
		}
	}
	return DeliberationDispositionEntry{}, false
}

func TestApplyLinkedDeliberationDispositionsSurfacesStatError(t *testing.T) {
	f := applyFixture(t)
	srcPath := filepath.Join(f.root, "queue", "100-DL.md")
	orig := deliberationStatFunc
	t.Cleanup(func() { deliberationStatFunc = orig })
	deliberationStatFunc = func(name string) (os.FileInfo, error) {
		if name == srcPath {
			return nil, errors.New("simulated stat failure")
		}
		return orig(name)
	}

	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil {
		t.Fatalf("a stat failure must be surfaced on the entry, not returned as an error: %v", err)
	}
	e, ok := applyEntry(t, plan, "100-DL")
	if !ok {
		t.Fatalf("the failed entry must not be silently dropped: %+v", plan)
	}
	if e.Action != DeliberationActionApplyFailed || e.Outcome != LinkedOutcomeRetainedReadError || e.ReasonCode != "apply_failed" ||
		!strings.Contains(e.Reason, "simulated stat failure") {
		t.Errorf("want apply_failed/retained_read_error/apply_failed naming the stat error, got %+v", e)
	}
	if !reflect.DeepEqual(e.LinkSources, []string{"source_deliberation_id"}) || !reflect.DeepEqual(e.LinkedViaItems, []string{"090.001-T"}) {
		t.Errorf("link metadata must survive a failed apply, got sources=%v via=%v", e.LinkSources, e.LinkedViaItems)
	}
	if plan.AppliedCount != 0 {
		t.Errorf("AppliedCount = %d, want 0", plan.AppliedCount)
	}
}

func TestApplyLinkedDeliberationDispositionsRemoveFailureRollsBackArchiveCopy(t *testing.T) {
	f := applyFixture(t)
	srcPath := filepath.Join(f.root, "queue", "100-DL.md")
	destPath := filepath.Join(f.root, "archive", "100-DL.md")
	srcBefore, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatal(err)
	}
	orig := deliberationRemoveFunc
	t.Cleanup(func() { deliberationRemoveFunc = orig })
	deliberationRemoveFunc = func(name string) error {
		if name == srcPath {
			return errors.New("simulated remove failure")
		}
		return orig(name)
	}

	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil {
		t.Fatalf("a remove failure must be surfaced on the entry, not returned as an error: %v", err)
	}
	e, ok := applyEntry(t, plan, "100-DL")
	if !ok || e.Action != DeliberationActionApplyFailed || e.ReasonCode != "apply_failed" || !strings.Contains(e.Reason, "simulated remove failure") {
		t.Errorf("want an apply_failed entry naming the remove error, got %+v (found=%v)", e, ok)
	}
	if plan.AppliedCount != 0 {
		t.Errorf("AppliedCount = %d, want 0", plan.AppliedCount)
	}
	if _, err := os.Stat(destPath); !os.IsNotExist(err) {
		t.Errorf("the archive copy must be rolled back so no dual-homed file remains (stat err=%v)", err)
	}
	if after, err := os.ReadFile(srcPath); err != nil || string(after) != string(srcBefore) {
		t.Errorf("the queue source must be left intact (err=%v)", err)
	}
}

func TestApplyLinkedDeliberationDispositionsPreservesOutcomeReasonCodeAndLinkSources(t *testing.T) {
	f := applyFixture(t)

	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil {
		t.Fatal(err)
	}
	e, ok := applyEntry(t, plan, "100-DL")
	if !ok {
		t.Fatalf("applied entry missing: %+v", plan)
	}
	if e.Action != "applied_transition_and_archive" || plan.AppliedCount != 1 {
		t.Fatalf("harness precondition: want applied_transition_and_archive with AppliedCount 1, got %+v (applied=%d)", e, plan.AppliedCount)
	}
	if e.Outcome != LinkedOutcomeArchived || e.ReasonCode != "archived" {
		t.Errorf("applied entry must keep Outcome=archived and ReasonCode=archived, got outcome=%q reason_code=%q", e.Outcome, e.ReasonCode)
	}
	if !reflect.DeepEqual(e.LinkSources, []string{"source_deliberation_id"}) || !reflect.DeepEqual(e.LinkedViaItems, []string{"090.001-T"}) {
		t.Errorf("applied entry must keep LinkSources/LinkedViaItems, got sources=%v via=%v", e.LinkSources, e.LinkedViaItems)
	}
}

// TestApplyLinkedDeliberationDispositionsAppliesCleanEntryCharacterization pins the on-disk effect of a clean apply
// (archive copy written, queue source removed) that the hardening must keep.
func TestApplyLinkedDeliberationDispositionsAppliesCleanEntryCharacterization(t *testing.T) {
	f := applyFixture(t)
	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil || plan.AppliedCount != 1 {
		t.Fatalf("clean apply: applied=%d err=%v", plan.AppliedCount, err)
	}
	if _, err := os.Stat(filepath.Join(f.root, "queue", "100-DL.md")); !os.IsNotExist(err) {
		t.Errorf("queue source must be removed after a clean apply (stat err=%v)", err)
	}
	raw, err := os.ReadFile(filepath.Join(f.root, "archive", "100-DL.md"))
	if err != nil || !strings.Contains(string(raw), "archived_status: Harvested") {
		t.Errorf("archive copy must carry archived_status Harvested (err=%v): %s", err, raw)
	}
}

func TestApplyLinkedDeliberationDispositionsRejectsEmptyParsedFrontmatter(t *testing.T) {
	f := applyFixture(t)
	srcPath := filepath.Join(f.root, "queue", "100-DL.md")
	destPath := filepath.Join(f.root, "archive", "100-DL.md")
	const malformed = "no frontmatter here\n"
	orig := deliberationStatFunc
	t.Cleanup(func() { deliberationStatFunc = orig })
	// Simulates the source degrading between planning and apply.
	deliberationStatFunc = func(name string) (os.FileInfo, error) {
		if name == srcPath {
			if err := os.WriteFile(srcPath, []byte(malformed), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return orig(name)
	}

	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil {
		t.Fatal(err)
	}
	e, ok := applyEntry(t, plan, "100-DL")
	if !ok || e.Action != DeliberationActionApplyFailed || e.ReasonCode != "apply_failed" || !strings.Contains(e.Reason, srcPath) {
		t.Fatalf("want an apply_failed entry naming the source path, got %+v (found=%v)", e, ok)
	}
	if plan.AppliedCount != 0 {
		t.Errorf("AppliedCount = %d, want 0", plan.AppliedCount)
	}
	if _, err := os.Stat(destPath); !os.IsNotExist(err) {
		t.Errorf("no archive record may be written for an unparsable source (stat err=%v)", err)
	}
	if after, err := os.ReadFile(srcPath); err != nil || string(after) != malformed {
		t.Errorf("the source must be left untouched (err=%v): %q", err, after)
	}
}

func TestApplyLinkedDeliberationDispositionsStopsAfterFirstFailure(t *testing.T) {
	f := applyFixture(t)
	f.shipment("090-S", "090.001-T", "090.002-T")
	f.item("queue", "090.001-T", "task", "done", "custom_fields:\n  source_deliberation_id: 100-DL\n", "Body\n")
	f.item("queue", "090.002-T", "task", "done", "custom_fields:\n  source_deliberation_id: 101-DL\n", "Body\n")
	f.item("queue", "100-DL", "deliberation", "queued", "", "DL\n")
	f.item("queue", "101-DL", "deliberation", "queued", "", "DL\n")
	first := filepath.Join(f.root, "queue", "100-DL.md")
	orig := deliberationStatFunc
	t.Cleanup(func() { deliberationStatFunc = orig })
	deliberationStatFunc = func(name string) (os.FileInfo, error) {
		if name == first {
			return nil, errors.New("simulated stat failure")
		}
		return orig(name)
	}

	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Entries) != 2 || plan.Entries[0].DeliberationID != "100-DL" || plan.Entries[1].DeliberationID != "101-DL" {
		t.Fatalf("every plan entry must be preserved in order, got %+v", plan.Entries)
	}
	if plan.Entries[0].Action != DeliberationActionApplyFailed {
		t.Errorf("first entry must be apply_failed, got %+v", plan.Entries[0])
	}
	later := plan.Entries[1]
	if later.Action != DeliberationActionNotApplied || later.Location != "queue" || later.Outcome == LinkedOutcomeArchived ||
		later.ReasonCode != "not_applied_after_failure" || !strings.Contains(later.Reason, "100-DL") {
		t.Errorf("the later entry must be marked not applied and still in queue/, got %+v", later)
	}
	if later.FilePath == "" || len(later.LinkSources) == 0 || len(later.LinkedViaItems) == 0 {
		t.Errorf("the later entry must keep its path and link provenance, got %+v", later)
	}
	if plan.AppliedCount != 0 {
		t.Errorf("AppliedCount = %d, want 0", plan.AppliedCount)
	}
	if _, err := os.Stat(filepath.Join(f.root, "queue", "101-DL.md")); err != nil {
		t.Errorf("the later deliberation must stay in queue/ (err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(f.root, "archive", "101-DL.md")); !os.IsNotExist(err) {
		t.Errorf("the later deliberation must not be archived (stat err=%v)", err)
	}
}

func TestApplyLinkedDeliberationDispositionsDualHomedWhenRollbackAlsoFails(t *testing.T) {
	f := applyFixture(t)
	srcPath := filepath.Join(f.root, "queue", "100-DL.md")
	destPath := filepath.Join(f.root, "archive", "100-DL.md")
	origRm, origRb := deliberationRemoveFunc, deliberationRollbackRemoveFunc
	t.Cleanup(func() { deliberationRemoveFunc, deliberationRollbackRemoveFunc = origRm, origRb })
	deliberationRemoveFunc = func(name string) error {
		if name == srcPath {
			return errors.New("simulated source remove failure")
		}
		return origRm(name)
	}
	deliberationRollbackRemoveFunc = func(name string) error {
		if name == destPath {
			return errors.New("simulated rollback failure")
		}
		return origRb(name)
	}

	plan, err := ApplyLinkedDeliberationDispositions(f.ws, "090-S", "", false, "")
	if err != nil {
		t.Fatal(err)
	}
	e, ok := applyEntry(t, plan, "100-DL")
	if !ok || e.Action != DeliberationActionApplyFailed || e.Outcome != LinkedOutcomeRetainedAmbiguous || e.ReasonCode != "apply_failed_dual_homed" {
		t.Fatalf("want apply_failed/retained_ambiguous/apply_failed_dual_homed, got %+v (found=%v)", e, ok)
	}
	if !strings.Contains(e.Reason, "simulated source remove failure") || !strings.Contains(e.Reason, "simulated rollback failure") {
		t.Errorf("both errors must be surfaced, got %q", e.Reason)
	}
	for _, p := range []string{srcPath, destPath} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("both copies must remain for manual reconciliation: %v", err)
		}
	}
	if got, ids := plan.HasCorruptOrAmbiguous(); !got || !reflect.DeepEqual(ids, []string{"100-DL"}) {
		t.Errorf("HasCorruptOrAmbiguous() = (%v, %v), want true with [100-DL]", got, ids)
	}
}
