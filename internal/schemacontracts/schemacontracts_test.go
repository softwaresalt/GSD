package schemacontracts

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/version"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestCarryForwardContractRegistration(t *testing.T) {
	spec, ok := SchemaContracts["carry-forward"]
	if !ok {
		t.Fatal("carry-forward contract is not registered")
	}
	if spec.CurrentVersion != "1.0.0" || spec.CompatibilityModel != "versioned-contract" ||
		spec.SchemaFile != "carry-forward.schema.json" || spec.VersionedSchemaDir != "carry-forward" ||
		len(spec.KnownVersions) != 1 || spec.KnownVersions[0] != "1.0.0" {
		t.Fatalf("unexpected carry-forward spec: %+v", spec)
	}
	root := repoRoot(t)
	data := map[string]any{"schema_version": "1.0.0"}
	if got := ResolveContractSchemaPath("carry-forward", root, data); got != filepath.Join(root, "schemas", "carry-forward", "1.0.0.schema.json") {
		t.Fatalf("unexpected resolved schema path %q", got)
	}
	if _, err := ReadContractSchemaBytes("carry-forward", root, data); err != nil {
		t.Fatalf("ReadContractSchemaBytes: %v", err)
	}
}

func TestCarryForwardRootMirrorMatchesVersionedSchema(t *testing.T) {
	root := repoRoot(t)
	versioned, err := os.ReadFile(filepath.Join(root, "schemas", "carry-forward", "1.0.0.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	mirror, err := os.ReadFile(filepath.Join(root, "schemas", "carry-forward.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(versioned, mirror) {
		t.Fatal("schemas/carry-forward.schema.json must be byte-identical to schemas/carry-forward/1.0.0.schema.json")
	}
}

func TestCarryForwardSchemaSharedFixtures(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "tests", "fixtures", "carry_forward_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string         `json:"name"`
		Valid bool           `json:"valid"`
		Doc   map[string]any `json:"doc"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 30 {
		t.Fatalf("expected the shared fixture set, got %d cases", len(cases))
	}
	schemaPath := filepath.Join(root, "schemas", "carry-forward", "1.0.0.schema.json")
	for _, c := range cases {
		errs, err := jsonschema.ValidateFile(schemaPath, c.Doc)
		if err != nil {
			t.Fatal(err)
		}
		if (len(errs) == 0) != c.Valid {
			t.Errorf("%s: schema valid=%v, want %v (errors: %+v)", c.Name, len(errs) == 0, c.Valid, errs)
		}
	}
}

func TestSchemaContractsSummaryAndMigrations(t *testing.T) {
	home := version.Home()
	data := map[string]any{
		"schema_version":   "1.2.0",
		"capability_packs": []any{"backlogit", "agent-intercom"},
	}
	sp := ResolveContractSchemaPath("config", home, data)
	if sp == "" {
		t.Fatal("ResolveContractSchemaPath returned empty path")
	}
	summary := SummarizeSchemaContract("config", ".gsd/config.yaml", data)
	if summary["status"] != "known-legacy" || summary["current_version"] != "1.3.0" {
		t.Fatalf("unexpected contract summary: %+v", summary)
	}
	warnings := CollectContractStateWarnings("config", ".gsd/config.yaml", data)
	if len(warnings) != 1 || warnings[0]["kind"] != RemovedPackWarningKind {
		t.Fatalf("expected 1 removed pack warning, got %+v", warnings)
	}
	proposals := PlanSchemaContractMigrations("config", ".gsd/config.yaml", data, warnings)
	if len(proposals) < 2 {
		t.Fatalf("expected at least 2 migration proposals, got %+v", proposals)
	}
}

func TestFoldedCoreCapabilityPacksLegacyTolerance(t *testing.T) {
	folded := []string{"browser-verification", "continuous-learning", "strict-safety", "release-observability", "adversarial-review"}
	if len(FoldedCoreCapabilityPacks) != len(folded) {
		t.Fatalf("expected %d folded packs, got %v", len(folded), FoldedCoreCapabilityPacks)
	}
	asAny := func() []any {
		out := []any{"backlogit"}
		for _, p := range folded {
			out = append(out, p)
		}
		return out
	}
	docs := map[string]map[string]any{
		"manifest": {
			"schema_version":           "1.1.0",
			"capability_packs":         asAny(),
			"capability_pack_overlays": []any{map[string]any{"pack": "strict-safety"}},
		},
		"config": {"schema_version": "1.3.0", "capability_packs": asAny()},
		"profile": {
			"schema_version": "1.1.0",
			"harness_recommendations": map[string]any{
				"capability_packs": asAny(),
				"recommendation_reasons": map[string]any{
					"capability_packs": []any{map[string]any{"item": "adversarial-review"}},
				},
			},
		},
	}
	for kind, data := range docs {
		path := "x/" + kind + ".yaml"
		warnings := CollectContractStateWarnings(kind, path, data)
		wantKind := "legacy-" + kind + "-capability-pack"
		seen := map[string]bool{}
		for _, w := range warnings {
			if w["kind"] != wantKind {
				t.Errorf("%s: unexpected warning kind %v", kind, w["kind"])
				continue
			}
			if RemovedPackSiteKey(w) == "" {
				t.Errorf("%s: empty site key for %v", kind, w)
			}
			seen[w["legacy_value"].(string)] = true
		}
		for _, p := range folded {
			if !seen[p] {
				t.Errorf("%s: no warning for folded pack %s", kind, p)
			}
		}
		if seen["backlogit"] {
			t.Errorf("%s: backlogit must not warn", kind)
		}
		proposals := PlanSchemaContractMigrations(kind, path, data, warnings)
		found := false
		for _, p := range proposals {
			if p["proposal_id"] == "normalize-legacy-"+kind+"-capability-packs" {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: missing normalize-legacy migration proposal in %+v", kind, proposals)
		}
	}

	if _, retired := RemovedCapabilityPacks["strict-safety"]; retired {
		t.Error("folded packs must not be in RemovedCapabilityPacks")
	}
	for _, p := range folded {
		if !LegacyUnsupportedPacks[p] {
			t.Errorf("LegacyUnsupportedPacks missing %s", p)
		}
	}
	cls, payload := ClassifySchemaError("config", ".gsd/config.yaml", map[string]any{"schema_version": "1.3.0"},
		"capability_packs.0: 'strict-safety' is not one of ['agent-engram', 'backlogit']")
	if cls != "warning" || payload["kind"] != "legacy-config-capability-pack" {
		t.Fatalf("expected non-blocking legacy warning, got %s %+v", cls, payload)
	}
	if RemovedPackSiteKey(payload) != ".gsd/config.yaml|capability_packs.0|strict-safety" {
		t.Fatalf("unexpected site key %q", RemovedPackSiteKey(payload))
	}
}

func TestLegacyGraphtorDocsPackTolerance(t *testing.T) {
	if RenamedCapabilityPacks["graphtor-docs"] != "kbdb" || !LegacyUnsupportedPacks["graphtor-docs"] {
		t.Fatal("graphtor-docs must be a renamed, legacy-tolerated pack")
	}
	if FoldedCoreCapabilityPacks["graphtor-docs"] {
		t.Error("graphtor-docs is renamed, not folded")
	}
	build := func(pack string) map[string]map[string]any {
		return map[string]map[string]any{
			"manifest": {
				"schema_version":           "1.1.0",
				"capability_packs":         []any{pack},
				"capability_pack_overlays": []any{map[string]any{"pack": pack}},
			},
			"config": {"schema_version": "1.3.0", "capability_packs": []any{pack}},
			"profile": {
				"schema_version": "1.1.0",
				"harness_recommendations": map[string]any{
					"capability_packs": []any{pack},
					"recommendation_reasons": map[string]any{
						"capability_packs": []any{map[string]any{"item": pack}},
					},
				},
			},
		}
	}
	home := repoRoot(t)
	for kind, data := range build("graphtor-docs") {
		path := "x/" + kind + ".yaml"
		warnings := CollectContractStateWarnings(kind, path, data)
		if len(warnings) == 0 {
			t.Fatalf("%s: expected legacy warnings", kind)
		}
		for _, w := range warnings {
			if w["kind"] != "legacy-"+kind+"-capability-pack" || w["legacy_value"] != "graphtor-docs" {
				t.Errorf("%s: unexpected warning %+v", kind, w)
			}
		}
		found := false
		for _, p := range PlanSchemaContractMigrations(kind, path, data, warnings) {
			found = found || p["proposal_id"] == "normalize-legacy-"+kind+"-capability-packs"
		}
		if !found {
			t.Errorf("%s: missing normalize-legacy migration proposal", kind)
		}
		cls, _ := ClassifySchemaError(kind, path, data, "capability_packs.0: 'graphtor-docs' is not one of ['agent-engram', 'backlogit', 'kbdb']")
		if cls != "warning" {
			t.Errorf("%s: schema error classified %s, want warning", kind, cls)
		}
	}
	for kind, data := range build("kbdb") {
		if w := CollectContractStateWarnings(kind, "x/"+kind+".yaml", data); len(w) != 0 {
			t.Errorf("%s: kbdb must not warn: %+v", kind, w)
		}
		schema := ResolveContractSchemaPath(kind, home, data)
		errs, err := jsonschema.ValidateFile(schema, data)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range errs {
			if bytes.Contains([]byte(e.Message), []byte("kbdb")) {
				t.Errorf("%s: schema rejects kbdb: %+v", kind, e)
			}
		}
	}
}

func TestClassifySchemaError(t *testing.T) {
	data := map[string]any{"schema_version": "1.3.0"}
	cls, payload := ClassifySchemaError(
		"config",
		".gsd/config.yaml",
		data,
		"capability_packs.0: 'agent-intercom' is not one of ['agent-engram', 'backlogit']",
	)
	if cls != "warning" || payload["kind"] != RemovedPackWarningKind {
		t.Fatalf("expected warning for removed pack agent-intercom, got %s, %+v", cls, payload)
	}

	cls2, payload2 := ClassifySchemaError(
		"config",
		".gsd/config.yaml",
		data,
		"unknown_field: 'unknown_field' was unexpected",
	)
	if cls2 != "strict_schema_blocker" || payload2["kind"] != "invalid-config-schema" {
		t.Fatalf("expected strict_schema_blocker, got %s, %+v", cls2, payload2)
	}
}
