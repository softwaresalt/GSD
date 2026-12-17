package schemacontracts

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/version"
	"github.com/softwaresalt/GSD/schemas"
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

func TestWave4VersionedSchemaResolution(t *testing.T) {
	root := repoRoot(t)
	for _, tc := range []struct {
		kind      string
		version   string
		schemaDir string
	}{
		{kind: "config", version: "1.6.0", schemaDir: "harness-config"},
		{kind: "manifest", version: "1.2.0", schemaDir: "harness-manifest"},
		{kind: "profile", version: "1.2.0", schemaDir: "workspace-profile"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			data := map[string]any{"schema_version": tc.version}
			want := filepath.Join(root, "schemas", tc.schemaDir, tc.version+".schema.json")
			if got := ResolveContractSchemaPath(tc.kind, root, data); got != want {
				t.Fatalf("ResolveContractSchemaPath(%s, %s) = %q, want %q", tc.kind, tc.version, got, want)
			}
		})
	}
}

func TestManifestRenderMetadataContract(t *testing.T) {
	root := repoRoot(t)
	makeDoc := func(version string, artifact map[string]any) map[string]any {
		artifact["path"] = "AGENTS.md"
		artifact["primitive"] = 1
		artifact["template"] = "AGENTS.md"
		artifact["checksum"] = "digest"
		return map[string]any{
			"schema_version": version, "installed_at": "2026-12-16T00:00:00Z",
			"gsd_version": "1.6.0", "profile_hash": "digest",
			"primitives_installed": []any{1},
			"artifacts":            []any{artifact},
		}
	}
	for _, tc := range []struct {
		name     string
		artifact map[string]any
		valid    bool
	}{
		{"custom", map[string]any{"mode": "custom"}, true},
		{"source", map[string]any{"template_source": "templates/foundation/AGENTS.md.tmpl"}, true},
		{"source outside templates", map[string]any{"template_source": "schemas/AGENTS.md.tmpl"}, false},
		{"source wrong type", map[string]any{"template_source": true}, false},
		{"unsupported mode", map[string]any{"mode": "generated"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			doc := makeDoc("1.3.0", tc.artifact)
			schema := ResolveContractSchemaPath("manifest", root, doc)
			if want := filepath.Join(root, "schemas", "harness-manifest", "1.3.0.schema.json"); schema != want {
				t.Fatalf("resolve schema: got %q, want %q", schema, want)
			}
			for _, name := range []string{schema, filepath.Join(root, "schemas", "harness-manifest.schema.json")} {
				issues, err := jsonschema.ValidateFile(name, doc)
				if err != nil || (len(issues) == 0) != tc.valid {
					t.Fatalf("%s: valid=%v, issues=%v, err=%v", name, tc.valid, issues, err)
				}
			}
		})
	}
	for _, version := range []string{"1.1.0", "1.2.0"} {
		doc := makeDoc(version, map[string]any{"mode": "custom"})
		if issues := CheckVersionGatedContractFeatures("manifest", doc); len(issues) == 0 {
			t.Errorf("manifest %s unexpectedly accepted render metadata", version)
		}
	}
	doc := makeDoc("1.3.0", map[string]any{"mode": "custom"})
	doc["capability_packs"] = []any{"testdrive"}
	if issues := CheckVersionGatedContractFeatures("manifest", doc); len(issues) != 0 {
		t.Errorf("manifest 1.3.0 rejected supported metadata: %v", issues)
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

const cfg140Marker = "232.004-T:TestHarnessConfig1_4_0EscalationChainSchemaAndPreserved1_3_0Mirror"

const cfg130MirrorSHA256 = "9de9ffa9b439c0d885b84c2ef2cb10e96c034c74f97745e979dce463f911d0f8"

func cfgDoc(ver string, mr map[string]any) map[string]any {
	doc := map[string]any{"schema_version": ver}
	if mr != nil {
		doc["model_routing"] = mr
	}
	return doc
}

func cfgRoleEscalation(role string, esc map[string]any) map[string]any {
	return map[string]any{role: map[string]any{"escalation": esc}}
}

func cfgLevel(route string) map[string]any { return map[string]any{"route": route} }

func cfgErrCount(t *testing.T, root, ver string, doc map[string]any) int {
	t.Helper()
	errs, err := jsonschema.ValidateFile(filepath.Join(root, "schemas", "harness-config", ver+".schema.json"), doc)
	if err != nil {
		t.Fatalf("%s: validate against %s schema: %v", cfg140Marker, ver, err)
	}
	return len(errs)
}

func TestHarnessConfig1_4_0EscalationChainSchemaAndPreserved1_3_0Mirror(t *testing.T) {
	if !SupportsEscalationChainSchemaVersion("1.4.0") || !SupportsEscalationChainSchemaVersion(" 1.4.0 ") || SupportsEscalationChainSchemaVersion("1.3.0") || SupportsEscalationChainSchemaVersion("") {
		t.Fatalf("%s: SupportsEscalationChainSchemaVersion must be true only for 1.4.0", cfg140Marker)
	}
	root := repoRoot(t)

	// The 1.3.0 mirror is immutable.
	raw130, err := os.ReadFile(filepath.Join(root, "schemas", "harness-config", "1.3.0.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw130)
	if got := hex.EncodeToString(sum[:]); got != cfg130MirrorSHA256 {
		t.Fatalf("%s: schemas/harness-config/1.3.0.schema.json must stay byte-identical, sha256=%s", cfg140Marker, got)
	}

	// Contract registration: 1.4.0 is known and 1.3.0/1.4.0 are both current for config.
	known := false
	for _, v := range SchemaContracts["config"].KnownVersions {
		if v == "1.4.0" {
			known = true
		}
	}
	if !known {
		t.Fatalf("%s: config KnownVersions must include 1.4.0", cfg140Marker)
	}
	for _, v := range []string{"1.3.0", "1.4.0"} {
		if s := SummarizeSchemaContract("config", ".gsd/config.yaml", map[string]any{"schema_version": v}); s["status"] != "current" {
			t.Fatalf("%s: schema_version %s must be current for config, got %+v", cfg140Marker, v, s)
		}
	}
	if s := SummarizeSchemaContract("config", ".gsd/config.yaml", map[string]any{"schema_version": "1.2.0"}); s["status"] != "known-legacy" {
		t.Fatalf("%s: 1.2.0 must remain known-legacy, got %+v", cfg140Marker, s)
	}

	valid140 := map[string]map[string]any{
		"one-level-stage": cfgDoc("1.4.0", cfgRoleEscalation("stage", map[string]any{"chain": []any{map[string]any{"model_family": "gpt-6.1-sol"}}})),
		"three-level-ship": cfgDoc("1.4.0", cfgRoleEscalation("ship", map[string]any{"chain": []any{
			cfgLevel("architect"), map[string]any{"model_family": "gpt-6.1-terra", "model_provider": "openai", "reasoning_effort": "medium", "context_tier": "long_context"}, cfgLevel("tier3"),
		}})),
		"with-unavailable": cfgDoc("1.4.0", map[string]any{
			"stage":                cfgRoleEscalation("stage", map[string]any{"chain": []any{cfgLevel("architect")}})["stage"],
			"unavailable_routes":   []any{"architect"},
			"unavailable_families": []any{"gpt-6.1-sol"},
		}),
		"chain-free-direct":    cfgDoc("1.4.0", cfgRoleEscalation("stage", map[string]any{"model_family": "gpt-6.1-sol"})),
		"chain-free-flat":      cfgDoc("1.4.0", map[string]any{"escalation": map[string]any{"model_family": "gpt-6.1-sol"}}),
		"unavailable-no-chain": cfgDoc("1.4.0", map[string]any{"unavailable_families": []any{"gpt-6.1-sol"}}),
	}
	for name, doc := range valid140 {
		if n := cfgErrCount(t, root, "1.4.0", doc); n != 0 {
			t.Fatalf("%s: valid 1.4.0 config %q must validate, got %d errors", cfg140Marker, name, n)
		}
	}

	stageChain := func(extra map[string]any) map[string]any {
		esc := map[string]any{"chain": []any{cfgLevel("architect")}}
		for k, v := range extra {
			esc[k] = v
		}
		return cfgRoleEscalation("stage", esc)
	}
	flatAmbiguous := stageChain(nil)
	flatAmbiguous["escalation"] = map[string]any{"model_family": "gpt-6.1-sol"}
	invalid140 := map[string]map[string]any{
		"empty-chain":           cfgDoc("1.4.0", cfgRoleEscalation("stage", map[string]any{"chain": []any{}})),
		"four-levels":           cfgDoc("1.4.0", cfgRoleEscalation("ship", map[string]any{"chain": []any{cfgLevel("a"), cfgLevel("b"), cfgLevel("c"), cfgLevel("d")}})),
		"max_cycles-with-chain": cfgDoc("1.4.0", stageChain(map[string]any{"max_cycles": 2})),
		"max_cycles-chain-free": cfgDoc("1.4.0", cfgRoleEscalation("stage", map[string]any{"model_family": "x", "max_cycles": 2})),
		"chain-plus-family":     cfgDoc("1.4.0", stageChain(map[string]any{"model_family": "gpt-6.1-sol"})),
		"chain-plus-context":    cfgDoc("1.4.0", stageChain(map[string]any{"context_tier": "long_context"})),
		"chain-plus-flat":       cfgDoc("1.4.0", flatAmbiguous),
		"empty-level":           cfgDoc("1.4.0", cfgRoleEscalation("stage", map[string]any{"chain": []any{map[string]any{}}})),
		"unknown-level-key":     cfgDoc("1.4.0", cfgRoleEscalation("stage", map[string]any{"chain": []any{map[string]any{"route": "a", "bogus": true}}})),
		"blank-unavailable":     cfgDoc("1.4.0", map[string]any{"unavailable_routes": []any{""}}),
		"space-unavailable":     cfgDoc("1.4.0", map[string]any{"unavailable_families": []any{"  "}}),
		"non-string-item":       cfgDoc("1.4.0", map[string]any{"unavailable_routes": []any{1}}),
		"non-list-unavailable":  cfgDoc("1.4.0", map[string]any{"unavailable_families": "gpt"}),
	}
	for name, doc := range invalid140 {
		if n := cfgErrCount(t, root, "1.4.0", doc); n == 0 {
			t.Fatalf("%s: invalid 1.4.0 config %q must be rejected", cfg140Marker, name)
		}
	}

	// 1.3.0 stays chain-free: chain and unavailable_* require 1.4.0.
	if n := cfgErrCount(t, root, "1.3.0", cfgDoc("1.3.0", cfgRoleEscalation("stage", map[string]any{"model_family": "gpt-6.1-sol"}))); n != 0 {
		t.Fatalf("%s: chain-free 1.3.0 config must validate against the 1.3.0 mirror, got %d errors", cfg140Marker, n)
	}
	for name, doc := range map[string]map[string]any{
		"chain":       cfgDoc("1.3.0", stageChain(nil)),
		"unavailable": cfgDoc("1.3.0", map[string]any{"unavailable_routes": []any{"a"}}),
	} {
		if n := cfgErrCount(t, root, "1.3.0", doc); n == 0 {
			t.Fatalf("%s: 1.3.0 config with %s must be rejected by the immutable 1.3.0 mirror", cfg140Marker, name)
		}
	}
	// schema_version is pinned per schema.
	if cfgErrCount(t, root, "1.4.0", cfgDoc("1.3.0", nil)) == 0 || cfgErrCount(t, root, "1.3.0", cfgDoc("1.4.0", nil)) == 0 {
		t.Fatalf("%s: each harness-config schema must pin its own schema_version", cfg140Marker)
	}
}

func TestHarnessConfig1_5_0WorkflowAndTestGraphSchema(t *testing.T) {
	root := repoRoot(t)
	if !SupportsWorkflowRefactorSchemaVersion("1.5.0") || SupportsWorkflowRefactorSchemaVersion("1.4.0") || SupportsWorkflowRefactorSchemaVersion("1.3.0") {
		t.Fatal("SupportsWorkflowRefactorSchemaVersion must be true only for 1.5.0")
	}
	if !SupportsEscalationChainSchemaVersion("1.5.0") {
		t.Fatal("1.5.0 must also support escalation.chain features")
	}
	if s := SummarizeSchemaContract("config", ".gsd/config.yaml", map[string]any{"schema_version": "1.5.0"}); s["status"] != "current" {
		t.Fatalf("expected 1.5.0 config status=current, got %+v", s)
	}

	// Immutable 1.4.0 mirror must reject 1.5.0-only keys.
	doc140WithWorkflow := map[string]any{
		"schema_version": "1.4.0",
		"workflow":       map[string]any{"pr_mode": "combined"},
	}
	if errs, err := jsonschema.ValidateFile(filepath.Join(root, "schemas", "harness-config.schema.json"), doc140WithWorkflow); err != nil || len(errs) == 0 {
		t.Fatalf("root schema must reject workflow block when schema_version is 1.4.0, errs=%v err=%v", errs, err)
	}
	if vgErrs := CheckVersionGatedContractFeatures("config", doc140WithWorkflow); len(vgErrs) == 0 {
		t.Fatal("CheckVersionGatedContractFeatures must reject workflow block on 1.4.0 config")
	}
	if vgErrs := CheckVersionGatedContractFeatures("config", map[string]any{"schema_version": "1.3.0", "test_graph": map[string]any{}}); len(vgErrs) == 0 {
		t.Fatal("CheckVersionGatedContractFeatures must reject test_graph block on 1.3.0 config")
	}

	valid150 := map[string]any{
		"schema_version": "1.5.0",
		"workflow": map[string]any{
			"pr_mode":                      "combined",
			"enforce_session_per_shipment": true,
			"output_format_llm":            "toon",
		},
		"test_graph": map[string]any{
			"artifact_edges": []any{
				map[string]any{
					"glob":       "migrations/**",
					"targets":    []any{"./pkg/db"},
					"transitive": true,
				},
			},
		},
		"model_routing": map[string]any{
			"ship": map[string]any{
				"model_family":               "mai-code-2",
				"model_provider":             "microsoft",
				"reasoning_effort":           "medium",
				"context_tier":               "default",
				"cost_override_acknowledged": true,
				"escalation": map[string]any{
					"chain": []any{map[string]any{"route": "tier3"}},
				},
			},
		},
	}
	for _, schemaPath := range []string{
		filepath.Join(root, "schemas", "harness-config.schema.json"),
		filepath.Join(root, "schemas", "harness-config", "1.5.0.schema.json"),
	} {
		errs, err := jsonschema.ValidateFile(schemaPath, valid150)
		if err != nil {
			t.Fatalf("validate %s: %v", schemaPath, err)
		}
		if len(errs) != 0 {
			t.Fatalf("expected valid 1.5.0 config on %s, got %+v", schemaPath, errs)
		}
	}

	// Invalid pr_mode, empty artifact_edges targets, or unknown workflow key must fail closed.
	for name, bad := range map[string]map[string]any{
		"bad-pr-mode": {
			"schema_version": "1.5.0",
			"workflow":       map[string]any{"pr_mode": "three-prs"},
		},
		"unknown-workflow-key": {
			"schema_version": "1.5.0",
			"workflow":       map[string]any{"pr_mode": "split", "extra": true},
		},
		"empty-edge-targets": {
			"schema_version": "1.5.0",
			"test_graph": map[string]any{
				"artifact_edges": []any{map[string]any{"glob": "a/**", "targets": []any{}}},
			},
		},
		"wrong-version-on-150-mirror": {
			"schema_version": "1.4.0",
		},
	} {
		errs, err := jsonschema.ValidateFile(filepath.Join(root, "schemas", "harness-config", "1.5.0.schema.json"), bad)
		if err != nil {
			t.Fatalf("%s: validate error: %v", name, err)
		}
		if len(errs) == 0 {
			t.Fatalf("%s: expected 1.5.0 schema to reject invalid config", name)
		}
	}
}

func TestWave4SchemaContractAuthorityAndFrozenMirrors(t *testing.T) {
	root := repoRoot(t)

	for kind, versions := range map[string][]string{
		"config":   {"1.6.0"},
		"manifest": {"1.2.0"},
		"profile":  {"1.2.0"},
	} {
		known := make(map[string]bool)
		for _, version := range SchemaContracts[kind].KnownVersions {
			known[version] = true
		}
		for _, version := range versions {
			if !known[version] {
				t.Fatalf("%s KnownVersions must include %s", kind, version)
			}
			data := map[string]any{"schema_version": version}
			if got := SummarizeSchemaContract(kind, "artifact", data)["status"]; got != "current" {
				t.Fatalf("%s %s must summarize as current, got %v", kind, version, got)
			}
		}
	}

	if !SupportsWave4SchemaVersion("1.6.0") || !SupportsWave4SchemaVersion(" 1.6.0 ") {
		t.Fatal("SupportsWave4SchemaVersion must accept 1.6.0")
	}
	for _, version := range []string{"", "1.5.0", "1.2.0"} {
		if SupportsWave4SchemaVersion(version) {
			t.Fatalf("SupportsWave4SchemaVersion must reject %q", version)
		}
	}
	for _, version := range []string{"1.5.0", "1.6.0"} {
		if !SupportsWorkflowRefactorSchemaVersion(version) {
			t.Fatalf("SupportsWorkflowRefactorSchemaVersion must accept %s", version)
		}
	}
	for _, version := range []string{"1.4.0", "1.5.0", "1.6.0"} {
		if !SupportsEscalationChainSchemaVersion(version) {
			t.Fatalf("SupportsEscalationChainSchemaVersion must accept %s", version)
		}
	}

	featureDocs := []struct {
		kind string
		data map[string]any
	}{
		{"config", map[string]any{"schema_version": "1.5.0", "testdrive": map[string]any{"binary_path": ".bin/testdrive"}}},
		{"config", map[string]any{"schema_version": "1.5.0", "workflow": map[string]any{"pre_pr": map[string]any{"linux_ci": true}}}},
		{"manifest", map[string]any{"schema_version": "1.1.0", "capability_packs": []any{"testdrive"}}},
		{"profile", map[string]any{"schema_version": "1.1.0", "testdrive": map[string]any{"detected": true}}},
	}
	for _, tc := range featureDocs {
		if errs := CheckVersionGatedContractFeatures(tc.kind, tc.data); len(errs) == 0 {
			t.Fatalf("%s %v must reject Wave 4 features at an older version", tc.kind, tc.data)
		}
	}

	frozen := map[string]string{
		"schemas/harness-config/1.3.0.schema.json":    "9de9ffa9b439c0d885b84c2ef2cb10e96c034c74f97745e979dce463f911d0f8",
		"schemas/harness-config/1.4.0.schema.json":    "13c524d5793f091998e9754057502afe1aeb428fec3874447a2b6bed283e2af8",
		"schemas/harness-config/1.5.0.schema.json":    "f5b40afedeafb5b419fac0bfe67640b9040e296f3ab5546666e0ed74964de957",
		"schemas/harness-config/1.6.0.schema.json":    "e82a83741546a4a330cbfc53babb59051c9400fc5242543a4109d1dbd0e4a100",
		"schemas/harness-manifest/1.1.0.schema.json":  "84da2ea9c723861398af34ae6af8d6501106e7ec93078b409dc66ae67a6f7ab2",
		"schemas/workspace-profile/1.1.0.schema.json": "4193b8fe1ce78e7038ee6a12de13b4e1f371fabd2a5eaa5cd0fa81774058fd57",
	}
	for rel, want := range frozen {
		raw, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != want {
			t.Fatalf("%s must remain byte-identical: got %s want %s", rel, got, want)
		}
	}
}

func TestCheckpointSchemaPaths(t *testing.T) {
	const marker = "245.004-T:TestCheckpointSchemaPaths"
	paths, err := schemas.CheckpointSchemaPaths()
	if err != nil {
		t.Fatalf("%s: CheckpointSchemaPaths: %v", marker, err)
	}
	want := []string{
		"checkpoints/autoharness-checkpoint-legacy/1.0.0.schema.json",
		"checkpoints/checkpoint-amendment/1.0.0.schema.json",
		"checkpoints/checkpoint-amendment/1.1.0.schema.json",
		"checkpoints/checkpoint-disposition/1.0.0.schema.json",
		"checkpoints/checkpoint-repair-attestation/1.0.0.schema.json",
		"checkpoints/gsd-checkpoint/0.0.0.schema.json",
		"checkpoints/gsd-checkpoint/1.0.0.schema.json",
	}
	if !slices.Equal(paths, want) {
		t.Fatalf("%s: got %v, want %v", marker, paths, want)
	}
}

func TestSupportsCheckpointConfigSchemaVersion(t *testing.T) {
	const marker = "245.004-T:TestSupportsCheckpointConfigSchemaVersion"
	defer func() {
		if recovered := recover(); recovered != nil {
			t.Fatalf("%s: %v", marker, recovered)
		}
	}()
	for _, version := range []string{"1.7.0", " 1.7.0 "} {
		if !SupportsCheckpointConfigSchemaVersion(version) {
			t.Fatalf("%s: must accept %q", marker, version)
		}
	}
	for _, version := range []string{"", "1.5.0", "1.6.0"} {
		if SupportsCheckpointConfigSchemaVersion(version) {
			t.Fatalf("%s: must reject %q", marker, version)
		}
	}
}

func TestHarnessConfig1_7_0CheckpointCompatibility(t *testing.T) {
	const marker = "245.004-T:TestHarnessConfig1_7_0CheckpointCompatibility"
	root := repoRoot(t)
	for _, strictArchive := range []bool{true, false} {
		doc := map[string]any{
			"schema_version": "1.7.0",
			"checkpoints":    map[string]any{"strict_archive": strictArchive},
		}
		errs, err := jsonschema.ValidateFile(filepath.Join(root, "schemas", "harness-config", "1.7.0.schema.json"), doc)
		if err != nil {
			t.Fatalf("%s: validate 1.7.0: %v", marker, err)
		}
		if len(errs) != 0 {
			t.Fatalf("%s: valid 1.7.0 strict_archive=%v rejected: %v", marker, strictArchive, errs)
		}
		if gateErrs := CheckVersionGatedContractFeatures("config", doc); len(gateErrs) != 0 {
			t.Fatalf("%s: 1.7.0 checkpoint gate rejected: %v", marker, gateErrs)
		}
	}

	known := false
	for _, version := range SchemaContracts["config"].KnownVersions {
		known = known || version == "1.7.0"
	}
	if !known {
		t.Fatalf("%s: KnownVersions must include 1.7.0", marker)
	}
	if got := SummarizeSchemaContract("config", ".gsd/config.yaml", map[string]any{"schema_version": "1.7.0"})["status"]; got != "current" {
		t.Fatalf("%s: 1.7.0 must be current, got %v", marker, got)
	}
	for name, supports := range map[string]func(string) bool{
		"checkpoint":        SupportsCheckpointConfigSchemaVersion,
		"escalation-chain":  SupportsEscalationChainSchemaVersion,
		"workflow-refactor": SupportsWorkflowRefactorSchemaVersion,
		"wave-4":            SupportsWave4SchemaVersion,
	} {
		if !supports("1.7.0") {
			t.Fatalf("%s: %s version gate must accept 1.7.0", marker, name)
		}
	}
	want170Path := filepath.Join(root, "schemas", "harness-config", "1.7.0.schema.json")
	if got := ResolveContractSchemaPath("config", root, map[string]any{"schema_version": "1.7.0"}); got != want170Path {
		t.Fatalf("%s: 1.7.0 schema path = %q, want %q", marker, got, want170Path)
	}

	invalid170 := []map[string]any{
		{"schema_version": "1.7.0", "checkpoints": map[string]any{"strict_archive": true, "unknown": true}},
		{"schema_version": "1.7.0", "checkpoints": map[string]any{"strict_archive": "true"}},
	}
	for _, doc := range invalid170 {
		errs, err := jsonschema.ValidateFile(filepath.Join(root, "schemas", "harness-config", "1.7.0.schema.json"), doc)
		if err != nil {
			t.Fatalf("%s: validate invalid 1.7.0: %v", marker, err)
		}
		if len(errs) == 0 {
			t.Fatalf("%s: invalid 1.7.0 config accepted: %v", marker, doc)
		}
	}

	legacy := map[string]any{
		"schema_version": "1.6.0",
		"checkpoints":    map[string]any{"strict_archive": true},
	}
	gateErrs := CheckVersionGatedContractFeatures("config", legacy)
	if len(gateErrs) != 1 || gateErrs[0] != "checkpoints: 'checkpoints' requires harness-config schema_version '1.7.0'" {
		t.Fatalf("%s: unexpected 1.6.0 gate result: %v", marker, gateErrs)
	}
}
