package checkpoint

import (
	"os"
	"path/filepath"
	"testing"
)

func hasCode(vs []Violation, code string) bool {
	for _, v := range vs {
		if v.Code == code {
			return true
		}
	}
	return false
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const (
	adapterMarker = "// checkpoint-producer: id=adapter-impl via=raw\n"
	stageMarker   = "<!-- checkpoint-producer: id=stage-step6 via=adapter -->\n"
)

func fixtureInventory() Inventory {
	return Inventory{SchemaVersion: 1, Entries: []InventoryEntry{
		{ID: "adapter-impl", Kind: "adapter", RawAllowed: true, Surfaces: []string{"internal/checkpoint/create.go"}},
		{ID: "stage-step6", Kind: "agent", RawAllowed: false, Surfaces: []string{"templates/agents/stage.md"}},
	}}
}

func TestInventoryShapeAndLoad(t *testing.T) {
	good := `{"schema_version":1,"entries":[{"id":"adapter-impl","kind":"adapter","raw_allowed":true,"surfaces":["internal/checkpoint/create.go"]}]}`
	root := writeTree(t, map[string]string{"inv.json": good})
	inv, err := LoadInventory(filepath.Join(root, "inv.json"))
	if err != nil || len(inv.Entries) != 1 || !inv.Entries[0].RawAllowed || inv.Entries[0].Kind != "adapter" {
		t.Fatalf("good inventory must load: %+v %v", inv, err)
	}
	for name, doc := range map[string]string{
		"missing surfaces": `{"schema_version":1,"entries":[{"id":"a","kind":"adapter","raw_allowed":true}]}`,
		"missing kind":     `{"schema_version":1,"entries":[{"id":"a","raw_allowed":true,"surfaces":["x"]}]}`,
		"unknown kind":     `{"schema_version":1,"entries":[{"id":"a","kind":"mystery","raw_allowed":true,"surfaces":["x"]}]}`,
		"missing id":       `{"schema_version":1,"entries":[{"kind":"adapter","raw_allowed":true,"surfaces":["x"]}]}`,
		"unknown field":    `{"schema_version":1,"entries":[{"id":"a","kind":"adapter","raw_allowed":true,"surfaces":["x"],"extra":1}]}`,
		"wrong schema":     `{"schema_version":2,"entries":[]}`,
		"unparseable":      `{`,
	} {
		r := writeTree(t, map[string]string{"inv.json": doc})
		if _, err := LoadInventory(filepath.Join(r, "inv.json")); err == nil {
			t.Errorf("%s: LoadInventory must fail closed", name)
		}
	}
}

func TestExactlyOneRawAllowedEntry(t *testing.T) {
	markers := []Marker{{ID: "adapter-impl", Via: "raw", Surface: "internal/checkpoint/create.go"}, {ID: "second", Via: "raw", Surface: "x.md"}}
	two := Inventory{SchemaVersion: 1, Entries: []InventoryEntry{
		{ID: "adapter-impl", Kind: "adapter", RawAllowed: true, Surfaces: []string{"internal/checkpoint/create.go"}},
		{ID: "second", Kind: "agent", RawAllowed: true, Surfaces: []string{"x.md"}},
	}}
	if !hasCode(VerifyInventory(two, markers, VerifyOptions{}), ViolationRawAllowedCount) {
		t.Error("a second raw-allowed entry is a hard failure")
	}
	none := Inventory{SchemaVersion: 1, Entries: []InventoryEntry{{ID: "adapter-impl", Kind: "adapter", RawAllowed: false, Surfaces: []string{"internal/checkpoint/create.go"}}}}
	if !hasCode(VerifyInventory(none, markers[:1], VerifyOptions{}), ViolationRawAllowedCount) {
		t.Error("zero raw-allowed entries must fail: exactly one is required")
	}
	wrongKind := Inventory{SchemaVersion: 1, Entries: []InventoryEntry{{ID: "second", Kind: "agent", RawAllowed: true, Surfaces: []string{"x.md"}}}}
	if !hasCode(VerifyInventory(wrongKind, markers[1:], VerifyOptions{}), ViolationRawAllowedNotAdapter) {
		t.Error("the single raw-allowed entry must be the adapter implementation")
	}
	if vs := VerifyInventory(fixtureInventory(), []Marker{
		{ID: "adapter-impl", Via: "raw", Surface: "internal/checkpoint/create.go"},
		{ID: "stage-step6", Via: "adapter", Surface: "templates/agents/stage.md"},
	}, VerifyOptions{}); len(vs) != 0 {
		t.Errorf("a reconciled inventory must pass, got %+v", vs)
	}
}

func TestMarkerInventoryBijection(t *testing.T) {
	inv := fixtureInventory()
	adapter := Marker{ID: "adapter-impl", Via: "raw", Surface: "internal/checkpoint/create.go"}
	stage := Marker{ID: "stage-step6", Via: "adapter", Surface: "templates/agents/stage.md"}
	if !hasCode(VerifyInventory(inv, []Marker{adapter}, VerifyOptions{}), ViolationEntryWithoutMarker) {
		t.Error("an entry without a marker must fail")
	}
	if !hasCode(VerifyInventory(inv, []Marker{adapter, stage, {ID: "third", Via: "adapter", Surface: "z.md"}}, VerifyOptions{}), ViolationMarkerWithoutEntry) {
		t.Error("a marker without an entry must fail")
	}
	if !hasCode(VerifyInventory(inv, []Marker{adapter, {ID: "stage-step6", Via: "adapter", Surface: "elsewhere.md"}}, VerifyOptions{}), ViolationSurfaceMismatch) {
		t.Error("a marker on a surface the entry does not declare must fail")
	}
	dup := Inventory{SchemaVersion: 1, Entries: append(append([]InventoryEntry{}, inv.Entries...), inv.Entries[1])}
	if !hasCode(VerifyInventory(dup, []Marker{adapter, stage}, VerifyOptions{}), ViolationDuplicateEntry) {
		t.Error("a duplicate entry id must fail")
	}
}

// TestDiscriminatesProhibitionFromProduction is the required discriminating case:
// a prohibition reference is proven NOT a violation while a synthetic third
// producer carrying a real marker without an entry MUST fail.
func TestDiscriminatesProhibitionFromProduction(t *testing.T) {
	root := writeTree(t, map[string]string{
		"internal/checkpoint/create.go": adapterMarker + "package checkpoint\n",
		"templates/agents/stage.md":     stageMarker + "# Stage\n",
		"templates/agents/policy.md": "Never call `backlogit_create_checkpoint` or `backlogit checkpoint create`; it is forbidden.\n" +
			"Mentioning checkpoint-producer: id=ghost via=raw inside a sentence is prose, not a marker.\n",
	})
	markers, malformed, err := DiscoverMarkers(root, []string{"internal/checkpoint", "templates/agents"})
	if err != nil || len(malformed) != 0 {
		t.Fatalf("prohibition prose must not be a producer or a malformed marker: %v %+v", err, malformed)
	}
	if len(markers) != 2 {
		t.Fatalf("exactly the two real markers expected, got %+v", markers)
	}
	if vs := VerifyInventory(fixtureInventory(), markers, VerifyOptions{EnforceProhibition: true}); len(vs) != 0 {
		t.Fatalf("a prohibition reference proven not a violation, got %+v", vs)
	}

	root2 := writeTree(t, map[string]string{
		"internal/checkpoint/create.go": adapterMarker,
		"templates/agents/stage.md":     stageMarker,
		"templates/agents/third.md":     "<!-- checkpoint-producer: id=synthetic-third via=raw -->\n",
	})
	markers2, _, err := DiscoverMarkers(root2, []string{"internal/checkpoint", "templates/agents"})
	if err != nil {
		t.Fatal(err)
	}
	if vs := VerifyInventory(fixtureInventory(), markers2, VerifyOptions{}); !hasCode(vs, ViolationMarkerWithoutEntry) {
		t.Fatalf("a synthetic third producer with no entry MUST fail, got %+v", vs)
	}
}

func TestMalformedMarkerIsReportedNotIgnored(t *testing.T) {
	root := writeTree(t, map[string]string{
		"templates/agents/typo.md": "<!-- checkpoint-producer: id=Stage_Bad via=sideways -->\n",
	})
	_, malformed, err := DiscoverMarkers(root, []string{"templates/agents"})
	if err != nil || !hasCode(malformed, ViolationMarkerMalformed) {
		t.Fatalf("a marker-shaped line that does not parse must be reported: %v %+v", err, malformed)
	}
}

func TestProhibitionAssertionIsSwitchable(t *testing.T) {
	inv := fixtureInventory()
	markers := []Marker{
		{ID: "adapter-impl", Via: "raw", Surface: "internal/checkpoint/create.go"},
		{ID: "stage-step6", Via: "raw", Surface: "templates/agents/stage.md"},
	}
	if vs := VerifyInventory(inv, markers, VerifyOptions{EnforceProhibition: false}); hasCode(vs, ViolationProhibitedRaw) {
		t.Errorf("prohibition must be inert while switched off, got %+v", vs)
	}
	if !hasCode(VerifyInventory(inv, markers, VerifyOptions{EnforceProhibition: true}), ViolationProhibitedRaw) {
		t.Error("an agent producer reaching the raw operation must fail once prohibition is on")
	}
}

// TestRealWorkspaceReconciles asserts the reconciliation over the real repository
// with the prohibition assertion SWITCHED ON (atomic activation, 172.009-T).
func TestRealWorkspaceReconciles(t *testing.T) {
	vs, err := VerifyWorkspace(filepath.Join("..", ".."), VerifyOptions{EnforceProhibition: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 0 {
		t.Fatalf("workspace inventory must reconcile, got %+v", vs)
	}
}

func TestDuplicateMarkerIsAViolation(t *testing.T) {
	inv := fixtureInventory()
	m := []Marker{
		{ID: "adapter-impl", Via: "raw", Surface: "internal/checkpoint/create.go"},
		{ID: "adapter-impl", Via: "raw", Surface: "internal/checkpoint/create.go"},
		{ID: "stage-step6", Via: "adapter", Surface: "templates/agents/stage.md"},
	}
	if !hasCode(VerifyInventory(inv, m, VerifyOptions{}), ViolationDuplicateMarker) {
		t.Fatal("a copy-pasted duplicate marker must fail the bijection")
	}
}
