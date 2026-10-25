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
