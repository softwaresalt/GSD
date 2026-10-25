package schemacontracts

import (
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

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
