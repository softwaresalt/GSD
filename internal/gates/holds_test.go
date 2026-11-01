package gates

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mustCoverage(t *testing.T, ws string) map[string][]string {
	t.Helper()
	cov, err := LoadShipmentCoverageChecked(ws)
	if err != nil {
		t.Fatal(err)
	}
	return cov
}

func writeHoldItem(t *testing.T, ws, id, typ, status, parent, labels, cf, body string) {
	t.Helper()
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	s := "---\nartifact_type: " + typ + "\nid: " + id + "\nstatus: " + status + "\ntitle: T " + id + "\n"
	if parent != "" {
		s += "parent_id: " + parent + "\n"
	}
	if labels != "" {
		s += "labels:\n" + labels
	}
	if cf != "" {
		s += "custom_fields:\n" + cf
	}
	s += "---\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(q, id+".md"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeStash(t *testing.T, ws string, lines ...string) {
	t.Helper()
	p := filepath.Join(ws, ".backlogit", "stash.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// holdFixture: 9-S manifests 5-F (children 5.001-T, 5.002-T) and 6.001-T (parent 6-F, not a member).
func holdFixture(t *testing.T) string {
	ws := t.TempDir()
	writeHoldItem(t, ws, "9-S", "shipment", "active", "", "", "    items:\n        - 5-F\n        - 5.001-T\n        - 5.002-T\n", "")
	writeHoldItem(t, ws, "5-F", "feature", "queued", "", "", "", "")
	writeHoldItem(t, ws, "5.001-T", "task", "queued", "5-F", "", "", "")
	writeHoldItem(t, ws, "5.002-T", "task", "queued", "5-F", "", "", "")
	writeHoldItem(t, ws, "7-S", "shipment", "queued", "", "", "    items:\n        - 7.001-T\n", "")
	writeHoldItem(t, ws, "7.001-T", "task", "queued", "", "", "", "")
	return ws
}

func hasHold(h map[string][]HoldRecord, id, srcPrefix string) bool {
	for _, r := range h[id] {
		if strings.HasPrefix(r.Source, srcPrefix) {
			return true
		}
	}
	return false
}

func TestDottedTaskOnlyStashHoldPropagatesUpward(t *testing.T) {
	ws := holdFixture(t)
	writeStash(t, ws, `{"id":"A1","text":"HOLD: task 5.001-T do not claim until deliberation. Follow-up note about 5.002-T"}`)
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "5.001-T", "stash:A1") || !hasHold(h, "5-F", "child:5.001-T") || !hasHold(h, "9-S", "member:5.001-T") {
		t.Fatalf("dotted ID must survive clause extraction and propagate up: %v", h)
	}
	if len(h["5.002-T"]) != 0 || len(h["7-S"]) != 0 {
		t.Fatalf("sibling past the sentence end and unrelated shipment must stay clear: %v", h)
	}
}

func TestContainerOnlyHoldsPropagateDownward(t *testing.T) {
	for name, setup := range map[string]func(ws string){
		"shipment label": func(ws string) {
			writeHoldItem(t, ws, "9-S", "shipment", "active", "", "    - hold\n", "    items:\n        - 5-F\n        - 5.001-T\n        - 5.002-T\n", "")
		},
		"feature custom field": func(ws string) {
			writeHoldItem(t, ws, "5-F", "feature", "queued", "", "", "    hold: awaiting deliberation\n", "")
		},
		"stash shipment late offset": func(ws string) {
			writeStash(t, ws, `{"id":"B2","text":"`+strings.Repeat("x ", 2000)+` HOLD: shipment 9-S must not be claimed"}`)
		},
	} {
		ws := holdFixture(t)
		setup(ws)
		h, err := EvaluateWorkspaceHolds(ws)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		nodes, _ := LoadDAGFromDirectory(filepath.Join(ws, ".backlogit", "queue"))
		res, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, mustCoverage(t, ws))
		for _, id := range []string{"5.001-T", "5.002-T"} {
			if len(held[id]) == 0 {
				t.Errorf("%s: %s must be held: %v", name, id, h)
			}
			for _, e := range res.EligibleTasks {
				if e == id {
					t.Errorf("%s: %s must leave the ready set", name, id)
				}
			}
		}
		if len(held["7.001-T"]) != 0 {
			t.Errorf("%s: unrelated task must stay eligible", name)
		}
	}
}

func TestHeldChildDoesNotHoldSiblingsInEligibility(t *testing.T) {
	ws := holdFixture(t)
	writeHoldItem(t, ws, "5.001-T", "task", "queued", "5-F", "    - on-hold\n", "", "")
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	nodes, _ := LoadDAGFromDirectory(filepath.Join(ws, ".backlogit", "queue"))
	res, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, mustCoverage(t, ws))
	if len(held["5.001-T"]) == 0 || len(held["5.002-T"]) != 0 {
		t.Fatalf("only the held child is excluded: %v", held)
	}
	if !hasHold(h, "9-S", "member:") {
		t.Fatalf("covering shipment must be held upward: %v", h)
	}
	found := false
	for _, e := range res.EligibleTasks {
		found = found || e == "5.002-T"
	}
	if !found {
		t.Fatalf("sibling must remain eligible: %v", res.EligibleTasks)
	}
}

func TestHoldGateShipmentAndArchivedStashAndNonLiveTargets(t *testing.T) {
	ws := holdFixture(t)
	writeHoldItem(t, ws, "8-S", "shipment", "queued", "", "", "", "HOLD")
	if err := os.WriteFile(filepath.Join(ws, ".backlogit", "queue", "8-S.md"), []byte("---\nartifact_type: shipment\nid: 8-S\nstatus: queued\ntitle: HOLD GATE - 7-S awaiting review\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeStash(t, ws,
		`{"id":"C3","status":"archived","text":"HOLD: shipment 9-S"}`,
		`{"id":"C4","text":"HOLD: shipment 999-S gone"}`)
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "7-S", "hold_gate:8-S") || !hasHold(h, "7.001-T", "shipment:7-S") {
		t.Fatalf("HOLD GATE must hold the named shipment and its members: %v", h)
	}
	if len(h["9-S"]) != 0 || len(h["999-S"]) != 0 {
		t.Fatalf("archived stash entries and non-live targets must not hold: %v", h)
	}
}

// moveToArchive relocates a queue record to .backlogit/archive with a new status,
// mirroring how backlogit relocates a task or feature when it moves to done.
func moveToArchive(t *testing.T, ws, id, status string) {
	t.Helper()
	src := filepath.Join(ws, ".backlogit", "queue", id+".md")
	raw, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(raw), "status: queued", "status: "+status, 1)
	updated = strings.Replace(updated, "status: active", "status: "+status, 1)
	dst := filepath.Join(ws, ".backlogit", "archive")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, id+".md"), []byte(updated), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
}

func TestStashHoldOnArchiveResidentDoneMemberPropagatesToActiveShipment(t *testing.T) {
	ws := holdFixture(t)
	// The covering feature and one member task are already done and archived.
	moveToArchive(t, ws, "5-F", "done")
	moveToArchive(t, ws, "5.001-T", "done")
	// A done archived shipment that manifests the same feature is not live.
	writeHoldItem(t, ws, "4-S", "shipment", "done", "", "", "    items:\n        - 5-F\n", "")
	moveToArchive(t, ws, "4-S", "done")

	writeStash(t, ws, `{"id":"H1","text":"HOLD: task 5.001-T do not claim until deliberation"}`)
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "5.001-T", "stash:H1") || !hasHold(h, "9-S", "member:5.001-T") {
		t.Fatalf("a stash HOLD naming an archive-resident done task must still reach the active shipment: %v", h)
	}
	if len(h["4-S"]) != 0 || len(h["7-S"]) != 0 {
		t.Fatalf("archived shipments and unrelated shipments must not be treated as live holds: %v", h)
	}

	writeStash(t, ws, `{"id":"H2","text":"HOLD: feature 5-F must not be claimed"}`)
	h, err = EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "5-F", "stash:H2") || !hasHold(h, "9-S", "member:5-F") {
		t.Fatalf("a stash HOLD naming an archive-resident done feature must reach the active shipment: %v", h)
	}
	if len(h["4-S"]) != 0 {
		t.Fatalf("archived shipment must stay clear: %v", h)
	}

	// Without a stash hold nothing is held, and archived records never hold directly.
	writeStash(t, ws, `{"id":"H3","text":"unrelated note"}`)
	if h, err = EvaluateWorkspaceHolds(ws); err != nil || len(h) != 0 {
		t.Fatalf("no hold expected: %v %v", h, err)
	}
}

func TestArchiveNonDoneRecordsDoNotCarryStashHolds(t *testing.T) {
	ws := holdFixture(t)
	moveToArchive(t, ws, "5.002-T", "archived")
	writeStash(t, ws, `{"id":"H4","text":"HOLD: task 5.002-T do not claim"}`)
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(h["5.002-T"]) != 0 {
		t.Fatalf("only status done archive records are addressable stash hold targets: %v", h)
	}
}

func TestArchivedStatusDoneWithProvenanceCarriesStashHolds(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		want        bool
	}{
		{"explicit archival with valid provenance", "archived_status: done\narchived_from: .backlogit/queue/5.002-T.md\n", true},
		{"missing archived_from", "archived_status: done\n", false},
		{"traversal in archived_from", "archived_status: done\narchived_from: ../queue/5.002-T.md\n", false},
		{"absolute archived_from", "archived_status: done\narchived_from: /etc/5.002-T.md\n", false},
		{"backslash archived_from", "archived_status: done\narchived_from: .backlogit\\queue\\5.002-T.md\n", false},
		{"archived_status not done", "archived_status: abandoned\narchived_from: .backlogit/queue/5.002-T.md\n", false},
		{"no archived_status", "archived_from: .backlogit/queue/5.002-T.md\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := holdFixture(t)
			if err := os.Remove(filepath.Join(ws, ".backlogit", "queue", "5.002-T.md")); err != nil {
				t.Fatal(err)
			}
			arch := filepath.Join(ws, ".backlogit", "archive")
			if err := os.MkdirAll(arch, 0o755); err != nil {
				t.Fatal(err)
			}
			rec := "---\nartifact_type: task\nid: 5.002-T\nstatus: archived\ntitle: T 5.002-T\nparent_id: 5-F\n" + tc.extra + "---\nbody\n"
			if err := os.WriteFile(filepath.Join(arch, "5.002-T.md"), []byte(rec), 0o644); err != nil {
				t.Fatal(err)
			}
			writeStash(t, ws, `{"id":"H5","text":"HOLD: task 5.002-T do not claim"}`)
			h, err := EvaluateWorkspaceHolds(ws)
			if err != nil {
				t.Fatal(err)
			}
			if got := hasHold(h, "9-S", "member:5.002-T"); got != tc.want {
				t.Fatalf("hold reaches active shipment = %v, want %v: %v", got, tc.want, h)
			}
		})
	}
}

func TestHoldScanFailsClosedOnUnusableArchive(t *testing.T) {
	ws := holdFixture(t)
	arch := filepath.Join(ws, ".backlogit", "archive")
	if err := os.MkdirAll(arch, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(arch, "bad.md"), []byte("no frontmatter"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluateWorkspaceHolds(ws); err == nil {
		t.Fatal("an unparsable archive record must fail the hold scan closed")
	}
}

func TestHoldScanFailsClosedOnUnreadableStash(t *testing.T) {
	ws := holdFixture(t)
	writeStash(t, ws, `{"id":"D4","text":"ok"}`, `{not json`)
	if _, err := EvaluateWorkspaceHolds(ws); err == nil {
		t.Fatal("malformed stash.jsonl must fail closed")
	}
	writeStash(t, ws, "{\"id\":\"D5\",\"text\":\"\xff\"}")
	if _, err := EvaluateWorkspaceHolds(ws); err == nil {
		t.Fatal("invalid UTF-8 must fail closed")
	}
}

func TestHoldScanFailsClosedOnMalformedStashRecords(t *testing.T) {
	for _, line := range []string{`null`, `[]`, `{"id":"E1"}`, `{"id":"E2","text":5}`, `{"id":"E3","text":null}`} {
		ws := holdFixture(t)
		writeStash(t, ws, line)
		if _, err := EvaluateWorkspaceHolds(ws); err == nil {
			t.Errorf("malformed record %s must fail closed", line)
		}
	}
	ws := holdFixture(t)
	writeStash(t, ws, `{"id":"E4","status":"archived"}`)
	if _, err := EvaluateWorkspaceHolds(ws); err != nil {
		t.Fatalf("inactive record without text is not a scan failure: %v", err)
	}
}

func TestHeldFeatureHoldsTaskOnlyCoveringShipmentWithoutHoldingOtherMembers(t *testing.T) {
	ws := t.TempDir()
	writeHoldItem(t, ws, "5-F", "feature", "queued", "", "", "    hold: waiting\n", "")
	writeHoldItem(t, ws, "5.001-T", "task", "queued", "5-F", "", "", "")
	writeHoldItem(t, ws, "6.001-T", "task", "queued", "", "", "", "")
	writeHoldItem(t, ws, "9-S", "shipment", "queued", "", "", "    items:\n        - 5.001-T\n        - 6.001-T\n", "")
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "9-S", "member:") {
		t.Fatalf("task-only covering shipment must be held: %v", h)
	}
	nodes, _ := LoadDAGFromDirectory(filepath.Join(ws, ".backlogit", "queue"))
	_, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, mustCoverage(t, ws))
	if len(held["6.001-T"]) != 0 {
		t.Fatalf("upward shipment hold must not hold other members: %v", held)
	}
}

func TestHoldScanResolvesRelativeWorkspace(t *testing.T) {
	parent := t.TempDir()
	ws := filepath.Join(parent, "target")
	writeHoldItem(t, ws, "5.001-T", "task", "queued", "", "", "", "")
	writeStash(t, ws, `{"id":"F1","text":"HOLD: task 5.001-T"}`)
	t.Chdir(parent)
	h, err := EvaluateWorkspaceHolds("target")
	if err != nil {
		t.Fatalf("relative workspace must not double the prefix: %v", err)
	}
	if !hasHold(h, "5.001-T", "stash:F1") {
		t.Fatalf("stash hold missed: %v", h)
	}
}

func TestQueueEntryNonRegularFailsClosed(t *testing.T) {
	ws := holdFixture(t)
	q := filepath.Join(ws, ".backlogit", "queue")
	target := filepath.Join(ws, "outside.md")
	if err := os.WriteFile(target, []byte("---\nid: 1-T\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(q, "link.md")); err != nil {
		t.Skipf("symlinks not permitted: %v", err)
	}
	if _, err := EvaluateWorkspaceHolds(ws); err == nil {
		t.Fatal("symlinked queue entry must fail the scan closed")
	}
}

func writeRawQueueFile(t *testing.T, ws, name, content string) {
	t.Helper()
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(q, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// assertHoldScanFailsClosed requires both hold entry points to reject ws.
func assertHoldScanFailsClosed(t *testing.T, ws, why string) {
	t.Helper()
	if _, err := EvaluateWorkspaceHolds(ws); err == nil {
		t.Errorf("EvaluateWorkspaceHolds must fail closed: %s", why)
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("LoadShipmentCoverageChecked panicked: %v", r)
			}
		}()
		if _, err := LoadShipmentCoverageChecked(ws); err == nil {
			t.Errorf("LoadShipmentCoverageChecked must fail closed: %s", why)
		}
	}()
}

func TestHoldScanFailsClosedOnUnusableQueueItems(t *testing.T) {
	cases := map[string]string{
		"no frontmatter":     "just a body, no frontmatter\n",
		"invalid YAML":       "---\nid: [unterminated\nstatus: : :\n---\nbody\n",
		"empty frontmatter":  "---\n\n---\nbody\n",
		"missing id":         "---\nartifact_type: task\nstatus: queued\n---\nbody\n",
		"blank id":           "---\nid: \"  \"\nartifact_type: task\n---\nbody\n",
		"null id":            "---\nid:\nartifact_type: task\n---\nbody\n",
		"non-mapping YAML":   "---\n- a\n- b\n---\nbody\n",
		"scalar frontmatter": "---\njust-a-string\n---\nbody\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			ws := holdFixture(t)
			writeRawQueueFile(t, ws, "bad.md", content)
			assertHoldScanFailsClosed(t, ws, name)
		})
	}
}

func TestHoldScanFailsClosedOnSymlinkedQueueEntryChecked(t *testing.T) {
	ws := holdFixture(t)
	target := filepath.Join(ws, "outside.md")
	if err := os.WriteFile(target, []byte("---\nid: 1-T\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(ws, ".backlogit", "queue", "link.md")); err != nil {
		t.Skipf("symlinks not permitted: %v", err)
	}
	assertHoldScanFailsClosed(t, ws, "symlinked queue entry")
}

func TestHoldScanFailsClosedOnSymlinkedOrNonDirectoryQueue(t *testing.T) {
	ws := t.TempDir()
	realQ := filepath.Join(ws, "realq")
	if err := os.MkdirAll(realQ, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realQ, "1-T.md"), []byte("---\nid: 1-T\nartifact_type: task\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, ".backlogit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realQ, filepath.Join(ws, ".backlogit", "queue")); err != nil {
		t.Skipf("directory symlinks not permitted: %v", err)
	}
	assertHoldScanFailsClosed(t, ws, "symlinked queue directory")

	ws2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws2, ".backlogit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws2, ".backlogit", "queue"), []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	assertHoldScanFailsClosed(t, ws2, "queue is a regular file, not a directory")
}

func TestHoldScanFailsClosedOnMissingOrConflictingBacklogRoot(t *testing.T) {
	assertHoldScanFailsClosed(t, t.TempDir(), "no backlog root")

	ws := holdFixture(t)
	if err := os.MkdirAll(filepath.Join(ws, ".backlog", "queue"), 0o755); err != nil {
		t.Fatal(err)
	}
	assertHoldScanFailsClosed(t, ws, "dual .backlog + .backlogit roots")
}

func TestHoldScanToleratesMissingQueueDirectory(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".backlogit"), 0o755); err != nil {
		t.Fatal(err)
	}
	if h, err := EvaluateWorkspaceHolds(ws); err != nil || len(h) != 0 {
		t.Fatalf("absent queue directory is an empty queue: %v %v", h, err)
	}
	if cov := mustCoverage(t, ws); len(cov) != 0 {
		t.Fatalf("absent queue directory has no coverage: %v", cov)
	}
}

func TestLoadShipmentCoverageChecked(t *testing.T) {
	ws := holdFixture(t)
	cov, err := LoadShipmentCoverageChecked(ws)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(cov["5.001-T"], ","); got != "9-S" {
		t.Fatalf("5.001-T coverage = %q, want 9-S: %v", got, cov)
	}
	if got := strings.Join(cov["7.001-T"], ","); got != "7-S" {
		t.Fatalf("7.001-T coverage = %q, want 7-S: %v", got, cov)
	}

	writeRawQueueFile(t, ws, "bad.md", "no frontmatter\n")
	if cov, err := LoadShipmentCoverageChecked(ws); err == nil || cov != nil {
		t.Fatalf("unusable queue item must return an error and no coverage: %v %v", cov, err)
	}
}

func TestAbandonedShipmentExcludedFromHolds(t *testing.T) {
	ws := holdFixture(t)
	writeHoldItem(t, ws, "11-S", "shipment", "abandoned", "", "    - hold\n", "    items:\n        - 7.001-T\n", "")
	writeHoldItem(t, ws, "5.001-T", "task", "queued", "5-F", "    - hold\n", "", "")
	writeHoldItem(t, ws, "12-S", "shipment", "abandoned", "", "", "    items:\n        - 5.001-T\n", "")
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if len(h["11-S"]) != 0 || len(h["7.001-T"]) != 0 || len(h["12-S"]) != 0 {
		t.Fatalf("abandoned shipments are terminal: %v", h)
	}
}

func TestStashDoNotClaimDirectives(t *testing.T) {
	ws := holdFixture(t)
	writeStash(t, ws,
		`{"id":"G1","text":"Do not claim shipment 7-S"}`,
		`{"id":"G2","text":"shipment 9-S must not be claimed"}`,
		`{"id":"G3","text":"note. HOLD: task 5.001-T do not claim until deliberation. other 5.002-T"}`)
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "7-S", "stash:G1") || !hasHold(h, "9-S", "stash:G2") || !hasHold(h, "5.001-T", "stash:G3") {
		t.Fatalf("directives missed: %v", h)
	}
	if hasHold(h, "5.002-T", "stash:") {
		t.Fatalf("ID outside the clause must not be held directly: %v", h)
	}
}

func TestStashClauseWithBothDirectiveFormsHoldsAllIDs(t *testing.T) {
	ws := holdFixture(t)
	writeStash(t, ws,
		`{"id":"M1","text":"Do not claim 9-S, HOLD: 7-S. Later 5-F"}`)
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "9-S", "stash:M1") || !hasHold(h, "7-S", "stash:M1") {
		t.Fatalf("both directive forms must hold both IDs: %v", h)
	}
	if hasHold(h, "5-F", "stash:M1") {
		t.Fatalf("ID in the next clause must not be captured: %v", h)
	}
}

func TestLoadDAGFromDirectorySkipsSymlinkedQueueEntry(t *testing.T) {
	ws := t.TempDir()
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(ws, "outside.md")
	if err := os.WriteFile(target, []byte("---\nid: 1-T\nartifact_type: task\nstatus: queued\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(q, "link.md")); err != nil {
		t.Skipf("symlinks not permitted: %v", err)
	}
	nodes, _ := LoadDAGFromDirectory(q)
	if _, ok := nodes["1-T"]; ok {
		t.Fatalf("symlinked queue entry must not be read: %v", nodes)
	}
}

func TestHeldShipmentMembersHoldOtherCoveringShipment(t *testing.T) {
	ws := holdFixture(t)
	writeHoldItem(t, ws, "9-S", "shipment", "active", "", "    - hold\n", "    items:\n        - 5-F\n", "")
	writeHoldItem(t, ws, "10-S", "shipment", "queued", "", "", "    items:\n        - 5.001-T\n        - 7.001-T\n", "")
	h, err := EvaluateWorkspaceHolds(ws)
	if err != nil {
		t.Fatal(err)
	}
	if !hasHold(h, "5.001-T", "shipment:9-S") || !hasHold(h, "10-S", "member:") {
		t.Fatalf("covering shipment must be held upward: %v", h)
	}
	nodes, _ := LoadDAGFromDirectory(filepath.Join(ws, ".backlogit", "queue"))
	_, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, mustCoverage(t, ws))
	if len(held["7.001-T"]) != 0 {
		t.Fatalf("upward hold must not reach sibling members: %v", held)
	}
}

func TestHoldScanFailsClosedOnDuplicateQueueID(t *testing.T) {
	ws := holdFixture(t)
	writeRawQueueFile(t, ws, "5.001-T-copy.md", "---\nartifact_type: task\nid: 5.001-T\nstatus: queued\ntitle: dup\n---\nbody\n")
	assertHoldScanFailsClosed(t, ws, "duplicate frontmatter id across queue files")
	if _, err := EvaluateWorkspaceHolds(ws); err == nil || !strings.Contains(err.Error(), "duplicate id") {
		t.Fatalf("error must name the duplicate id: %v", err)
	}
}

func TestHoldScanFailsClosedOnMalformedLabelsAndCustomFields(t *testing.T) {
	cases := map[string]string{
		"map element in labels":  "labels:\n    - {a: b}\n",
		"int element in labels":  "labels:\n    - 3\n",
		"bool element in labels": "labels:\n    - true\n",
		"null element in labels": "labels:\n    - ~\n",
		"map labels":             "labels:\n    a: b\n",
		"int labels":             "labels: 5\n",
		"bool labels":            "labels: true\n",
		"scalar custom_fields":   "custom_fields: yes-please\n",
		"list custom_fields":     "custom_fields:\n    - a\n    - b\n",
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			ws := holdFixture(t)
			writeRawQueueFile(t, ws, "5.001-T.md", "---\nartifact_type: task\nid: 5.001-T\nstatus: queued\nparent_id: 5-F\ntitle: t\n"+extra+"---\nbody\n")
			assertHoldScanFailsClosed(t, ws, name)
		})
	}
}

func TestStructuredAndScalarHoldMarkersAreHeld(t *testing.T) {
	cases := map[string]struct{ extra, src string }{
		"map hold":           {"custom_fields:\n    hold:\n        reason: wait\n", "custom_fields.hold"},
		"int on_hold":        {"custom_fields:\n    on_hold: 1\n", "custom_fields.on_hold"},
		"float on_hold":      {"custom_fields:\n    on_hold: 1.5\n", "custom_fields.on_hold"},
		"list hold":          {"custom_fields:\n    hold:\n        - why\n", "custom_fields.hold"},
		"scalar label":       {"labels: on-hold\n", "label:on-hold"},
		"comma scalar label": {"labels: queued, on-hold\n", "label:on-hold"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ws := holdFixture(t)
			writeRawQueueFile(t, ws, "5.001-T.md", "---\nartifact_type: task\nid: 5.001-T\nstatus: queued\nparent_id: 5-F\ntitle: t\n"+c.extra+"---\nbody\n")
			h, err := EvaluateWorkspaceHolds(ws)
			if err != nil {
				t.Fatal(err)
			}
			if !hasHold(h, "5.001-T", c.src) || !hasHold(h, "9-S", "member:5.001-T") {
				t.Fatalf("%s must hold the task (%s) and its covering shipment: %v", name, c.src, h)
			}
		})
	}
}

func TestParseHoldLabels(t *testing.T) {
	ok := map[string]struct {
		in   any
		want []string
	}{
		"nil":            {nil, nil},
		"string slice":   {[]string{"a", "on-hold"}, []string{"a", "on-hold"}},
		"any slice":      {[]any{"a", "on-hold"}, []string{"a", "on-hold"}},
		"scalar":         {"on-hold", []string{"on-hold"}},
		"padded scalar":  {"  on-hold  ", []string{"on-hold"}},
		"comma scalar":   {"a, on-hold", []string{"a", "on-hold"}},
		"blank scalar":   {"   ", nil},
		"empty any list": {[]any{}, nil},
	}
	for name, c := range ok {
		t.Run(name, func(t *testing.T) {
			got, err := parseHoldLabels(c.in)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got) == 0 && len(c.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
	bad := map[string]any{
		"map":          map[string]any{"a": "b"},
		"int":          5,
		"bool":         true,
		"map element":  []any{"a", map[string]any{"x": 1}},
		"int element":  []any{1},
		"bool element": []any{false},
		"nil element":  []any{nil},
	}
	for name, in := range bad {
		t.Run("error/"+name, func(t *testing.T) {
			if got, err := parseHoldLabels(in); err == nil {
				t.Fatalf("must fail closed, got %v", got)
			}
		})
	}
}

func TestCustomFieldHeldShapes(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want bool
	}{
		{"nil", nil, false},
		{"true", true, true},
		{"false", false, false},
		{"empty string", "  ", false},
		{"false string", "False", false},
		{"none string", "NONE", false},
		{"reason string", "awaiting", true},
		{"map", map[string]any{"reason": "wait"}, true},
		{"list", []any{"x"}, true},
		{"int", 1, true},
		{"int64", int64(2), true},
		{"float", 1.5, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, why := customFieldHeld(c.in)
			if got != c.want || (got && why == "") {
				t.Fatalf("customFieldHeld(%#v) = %v, %q; want held=%v with a reason", c.in, got, why, c.want)
			}
		})
	}
}

func TestLoadShipmentCoverageIsMarkedDeprecated(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "holds.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range f.Decls {
		if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == "LoadShipmentCoverage" {
			if fn.Doc == nil || !strings.Contains(fn.Doc.Text(), "Deprecated: use LoadShipmentCoverageChecked") {
				t.Fatalf("LoadShipmentCoverage needs a Deprecated: doc paragraph: %v", fn.Doc)
			}
			return
		}
	}
	t.Fatal("LoadShipmentCoverage not found")
}
