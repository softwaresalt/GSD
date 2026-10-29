package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
		res, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, LoadShipmentCoverage(ws))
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
	res, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, LoadShipmentCoverage(ws))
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
	_, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, LoadShipmentCoverage(ws))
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
	if cov := LoadShipmentCoverage(ws); len(cov) != 0 {
		t.Fatalf("absent queue directory has no coverage: %v", cov)
	}
}

func TestLoadShipmentCoverageCheckedAndWrapperAgree(t *testing.T) {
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
	if w := LoadShipmentCoverage(ws); strings.Join(w["5.001-T"], ",") != "9-S" {
		t.Fatalf("wrapper must delegate: %v", w)
	}

	writeRawQueueFile(t, ws, "bad.md", "no frontmatter\n")
	w := LoadShipmentCoverage(ws)
	if w == nil || len(w) != 0 {
		t.Fatalf("wrapper must return an empty non-nil map on error: %v", w)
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
	_, held := SelectNextEligibleTasksWithHolds(nodes, nil, h, LoadShipmentCoverage(ws))
	if len(held["7.001-T"]) != 0 {
		t.Fatalf("upward hold must not reach sibling members: %v", held)
	}
}
