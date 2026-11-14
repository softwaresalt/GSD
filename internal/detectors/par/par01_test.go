package par

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/detectors"
)

func writeParTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", full, err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", full, err)
	}
}

func validParWorkspace(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	writeParTestFile(t, tmp, "templates/agents/ship.agent.md.tmpl", "# Ship template\n")
	writeParTestFile(t, tmp, ".github/agents/_ship.agent.md", "# Ship mirror\n")
	writeParTestFile(t, tmp, ".gsd/harness-manifest.yaml", `schema_version: "1.1.0"
artifacts:
  - path: ".github/agents/_ship.agent.md"
    template: "agents/ship.agent.md.tmpl"
    checksum: "abc"
`)

	mcpPayload := map[string]any{
		"mcpServers": map[string]any{
			"gsd": map[string]any{
				"type":    "stdio",
				"command": ".\\.bin\\gsd.exe",
				"args":    []string{"mcp"},
				"tools":   []string{"checkpoint_scan", "review_record-result", "review_recover-recording"},
			},
		},
	}
	mcpBytes, err := json.MarshalIndent(mcpPayload, "", "  ")
	if err != nil {
		t.Fatalf("marshal mcp.json: %v", err)
	}
	writeParTestFile(t, tmp, ".mcp.json", string(mcpBytes)+"\n")

	regYAML := `schema_version: "1.0.0"
tool_name: "backlogit"
tool_type: "both"
directory: ".backlogit"
cli:
  binary: "backlogit"
operations:
  get_task:
    mcp_tool: "backlogit_get_item"
    cli_command: "backlogit get {{id}}"
    params:
      task_id: "id"
  poll_hook_events:
    mcp_tool: "backlogit_poll_hook_events"
    cli_command: "backlogit hooks poll --consumer-id {{consumer_id}}"
    params:
      consumer_id: "consumer_id"
  ack_hook_events:
    mcp_tool: "backlogit_ack_hook_events"
    cli_command: "backlogit hooks ack --consumer-id {{consumer_id}} --seq {{seq}}"
    params:
      consumer_id: "consumer_id"
      seq: "seq"
  log_telemetry:
    mcp_tool: "backlogit_log_telemetry"
    params:
      event_type: "event_type"
field_mapping:
  task_id: "id"
`
	writeParTestFile(t, tmp, ".gsd/backlog-registry.yaml", regYAML)
	writeParTestFile(t, tmp, "templates/backlog/registries/backlogit.registry.yaml", regYAML)
	return tmp
}

func TestPAR01CrossSurfaceParityDetectsViolationsAndPassesValidWorkspace(t *testing.T) {
	t.Run("valid_workspace_zero_findings", func(t *testing.T) {
		tmp := validParWorkspace(t)
		ctx := detectors.NewDetectorContext(tmp)
		if findings := Detect(ctx); len(findings) != 0 {
			t.Fatalf("expected 0 findings on valid workspace, got %+v", findings)
		}
	})

	t.Run("missing_installed_artifact_and_missing_template", func(t *testing.T) {
		tmp := validParWorkspace(t)
		writeParTestFile(t, tmp, ".gsd/harness-manifest.yaml", `schema_version: "1.1.0"
artifacts:
  - path: ".github/agents/_missing.agent.md"
    template: "agents/missing.agent.md.tmpl"
    checksum: "abc"
`)
		findings := Detect(detectors.NewDetectorContext(tmp))
		if len(findings) < 2 {
			t.Fatalf("expected findings for missing installed artifact and missing template, got %d: %+v", len(findings), findings)
		}
		for _, f := range findings {
			if f.DetectorID != DetectorID {
				t.Fatalf("unexpected DetectorID %q", f.DetectorID)
			}
		}
	})

	t.Run("mcp_json_wildcard_unprojected_and_omitted_tool", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			tools []string
		}{
			{name: "wildcard", tools: []string{"*"}},
			{name: "unprojected", tools: []string{"checkpoint_scan", "review_record-result", "review_recover-recording", "secret_admin_op"}},
			{name: "omitted", tools: []string{"checkpoint_scan", "review_record-result"}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tmp := validParWorkspace(t)
				mcpPayload := map[string]any{
					"mcpServers": map[string]any{
						"gsd": map[string]any{
							"tools": tc.tools,
						},
					},
				}
				b, _ := json.Marshal(mcpPayload)
				writeParTestFile(t, tmp, ".mcp.json", string(b))
				findings := Detect(detectors.NewDetectorContext(tmp))
				if len(findings) == 0 {
					t.Fatalf("expected PAR-01 finding for %s .mcp.json drift, got 0", tc.name)
				}
			})
		}
	})

	t.Run("backlog_registry_surface_placeholder_and_template_parity", func(t *testing.T) {
		tmp := validParWorkspace(t)
		brokenReg := `schema_version: "1.0.0"
tool_name: "backlogit"
tool_type: "both"
directory: ".backlogit"
cli:
  binary: "backlogit"
operations:
  no_surface_op:
    params:
      id: "id"
  bad_placeholder_op:
    mcp_tool: "backlogit_bad"
    cli_command: "backlogit bad {{undeclared_param}}"
    params:
      other: "other"
  poll_hook_events:
    mcp_tool: "backlogit_poll_hook_events"
    cli_command: "backlogit hooks poll --consumer-id {{consumer_id}}"
    params:
      consumer_id: "consumer_id"
  ack_hook_events:
    mcp_tool: "backlogit_ack_hook_events"
    cli_command: "backlogit hooks ack --consumer-id {{consumer_id}} --seq {{seq}}"
    params:
      consumer_id: "consumer_id"
      seq: "seq"
  log_telemetry:
    mcp_tool: "backlogit_log_telemetry"
    cli_command: "backlogit telemetry log"
    params:
      event_type: "event_type"
field_mapping:
  task_id: "id"
`
		writeParTestFile(t, tmp, ".gsd/backlog-registry.yaml", brokenReg)
		findings := Detect(detectors.NewDetectorContext(tmp))
		if len(findings) < 4 {
			t.Fatalf("expected >=4 findings (no-surface, undeclared placeholder, MCP-only cli_command, template key diff), got %d: %+v", len(findings), findings)
		}
	})

	t.Run("registration_only_incremental_trigger_cli_and_checkpoint", func(t *testing.T) {
		for _, target := range []string{"internal/cli/cli.go", "internal/checkpoint/scan.go"} {
			t.Run(strings.ReplaceAll(target, "/", "_"), func(t *testing.T) {
				tmp := validParWorkspace(t)
				writeParTestFile(t, tmp, ".mcp.json", `{"mcpServers":{"gsd":{"tools":["checkpoint_scan","review_record-result"]}}}`)
				reg, err := Register(nil)
				if err != nil {
					t.Fatalf("Register: %v", err)
				}
				ctx := detectors.NewDetectorContext(tmp)
				ctx.TargetFiles = []string{target}
				report := detectors.AssembleSignals(reg, ctx, detectors.AssembleOptions{})
				outcomes, _ := report["outcomes"].([]any)
				if len(outcomes) != 1 {
					t.Fatalf("expected 1 outcome, got %d", len(outcomes))
				}
				o, _ := outcomes[0].(map[string]any)
				if o["status"] != "ran" {
					t.Fatalf("expected PAR-01 status=ran for %s, got %v (skip=%v)", target, o["status"], o["skip_reason"])
				}
				findings, _ := o["findings"].([]any)
				if len(findings) == 0 {
					t.Fatalf("expected PAR-01 to detect .mcp.json drift on registration-only change %s", target)
				}
			})
		}

		tmp := validParWorkspace(t)
		writeParTestFile(t, tmp, ".mcp.json", `{"mcpServers":{"gsd":{"tools":["*"]}}}`)
		ctx := detectors.NewDetectorContext(tmp)
		ctx.TargetFiles = []string{"README.md"}
		if findings := Detect(ctx); len(findings) != 0 {
			t.Fatalf("expected 0 findings for unrelated TargetFiles README.md, got %+v", findings)
		}
	})

	t.Run("manifest_template_prefix_and_containment_escape", func(t *testing.T) {
		tmp := validParWorkspace(t)
		writeParTestFile(t, tmp, ".gsd/harness-manifest.yaml", `schema_version: "1.1.0"
artifacts:
  - path: ".github/agents/_ship.agent.md"
    template: "templates/agents/ship.agent.md.tmpl"
    checksum: "abc"
`)
		if findings := Detect(detectors.NewDetectorContext(tmp)); len(findings) != 0 {
			t.Fatalf("expected 0 findings for templates/-prefixed template ref, got %+v", findings)
		}

		// Template escaping templates/ via ../ must be flagged.
		writeParTestFile(t, tmp, "outside.tmpl", "# outside\n")
		writeParTestFile(t, tmp, ".gsd/harness-manifest.yaml", `schema_version: "1.1.0"
artifacts:
  - path: ".github/agents/_ship.agent.md"
    template: "../outside.tmpl"
    checksum: "abc"
`)
		if findings := Detect(detectors.NewDetectorContext(tmp)); len(findings) == 0 {
			t.Fatal("expected PAR-01 finding when template escapes templates/ via ../")
		}
	})
}

func TestPAR01ZeroFindingsOnCurrentRepository(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	repoRoot := filepath.Clean(filepath.Join(cwd, "..", "..", ".."))
	ctx := detectors.NewDetectorContext(repoRoot)
	findings := Detect(ctx)
	if len(findings) != 0 {
		t.Fatalf("expected 0 PAR-01 findings on current repository, got %d: %+v", len(findings), findings)
	}
}
