package par

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/detectors"
	"github.com/softwaresalt/GSD/internal/version"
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
	writeParTestFile(t, tmp, "templates/harness-config.yaml.tmpl", "schema_version: \"1.3.0\"\n")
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
				"tools":   []string{"checkpoint_scan", "git_diff", "git_show_blob", "review_record-result", "review_recover-recording"},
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

func writeParZipBundle(t *testing.T, zipPath string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(zipPath), 0o755); err != nil {
		t.Fatalf("mkdir zip dir %s: %v", zipPath, err)
	}
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip %s: %v", zipPath, err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, werr := zw.Create(name)
		if werr != nil {
			t.Fatalf("zip create %s: %v", name, werr)
		}
		if _, werr := w.Write([]byte(body)); werr != nil {
			t.Fatalf("zip write %s: %v", name, werr)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close zip file: %v", err)
	}
}

func bindParRuntimeAlias(t *testing.T, runtimeDir, zipPath, activeVersion string) {
	t.Helper()
	archiveRaw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatalf("read bundle alias %s: %v", zipPath, err)
	}
	executablePath, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve test executable: %v", err)
	}
	executableRaw, err := os.ReadFile(executablePath)
	if err != nil {
		t.Fatalf("read test executable %s: %v", executablePath, err)
	}
	executableName := "gsd"
	if runtime.GOOS == "windows" {
		executableName += ".exe"
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, executableName), executableRaw, 0o755); err != nil {
		t.Fatalf("write runtime executable: %v", err)
	}
	archiveSum := sha256.Sum256(archiveRaw)
	executableSum := sha256.Sum256(executableRaw)
	rawManifest, err := json.Marshal(bundle.RuntimeManifest{
		SchemaVersion:    bundle.RuntimeManifestSchemaVersion,
		ActiveVersion:    activeVersion,
		ReleaseTag:       "v" + activeVersion,
		ExecutablePath:   executableName,
		ExecutableSHA256: hex.EncodeToString(executableSum[:]),
		BundlePath:       filepath.Base(zipPath),
		BundleSHA256:     hex.EncodeToString(archiveSum[:]),
		UpdatedAtUTC:     "2026-12-01T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("marshal runtime manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(runtimeDir, bundle.RuntimeManifestFilename), rawManifest, 0o600); err != nil {
		t.Fatalf("write runtime manifest: %v", err)
	}
}

func consumerParWorkspace(t *testing.T, regYAML string) string {
	t.Helper()
	ws := t.TempDir()
	writeParTestFile(t, ws, ".github/agents/_ship.agent.md", "# Ship mirror\n")
	writeParTestFile(t, ws, ".gsd/harness-manifest.yaml", `schema_version: "1.1.0"
artifacts:
  - path: ".github/agents/_ship.agent.md"
    template: "agents/ship.agent.md.tmpl"
    checksum: "abc"
`)
	mcpPayload := map[string]any{
		"mcpServers": map[string]any{
			"gsd": map[string]any{
				"tools": []string{"checkpoint_scan", "git_diff", "git_show_blob", "review_record-result", "review_recover-recording"},
			},
		},
	}
	b, _ := json.Marshal(mcpPayload)
	writeParTestFile(t, ws, ".mcp.json", string(b)+"\n")
	writeParTestFile(t, ws, ".gsd/backlog-registry.yaml", regYAML)
	return ws
}

func TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity(t *testing.T) {
	const marker = "234.001-T:TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity"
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

	t.Run("TestPAR01ResolvesTemplatesFromExternalGSDHomeBundle", func(t *testing.T) {
		t.Run("metadata_gsd_home_valid_and_missing_template_and_registry_drift", func(t *testing.T) {
			ws := consumerParWorkspace(t, regYAML)
			extHome := t.TempDir()
			writeParTestFile(t, extHome, "templates/agents/ship.agent.md.tmpl", "# Ship tmpl\n")
			writeParTestFile(t, extHome, "templates/backlog/registries/backlogit.registry.yaml", regYAML)

			ctx := detectors.NewDetectorContext(ws)
			ctx.DetectorMetadata["gsd_home"] = extHome
			if findings := Detect(ctx); len(findings) != 0 {
				t.Fatalf("%s: expected 0 findings with valid metadata gsd_home, got %+v", marker, findings)
			}

			// Missing template in external gsd_home must emit PAR-01 finding.
			if err := os.Remove(filepath.Join(extHome, "templates", "agents", "ship.agent.md.tmpl")); err != nil {
				t.Fatal(err)
			}
			if findings := Detect(ctx); len(findings) == 0 {
				t.Fatalf("%s: expected PAR-01 finding when template is missing from external gsd_home", marker)
			}

			// Restore template and drift backlog registry vs external gsd_home.
			writeParTestFile(t, extHome, "templates/agents/ship.agent.md.tmpl", "# Ship tmpl\n")
			writeParTestFile(t, ws, ".gsd/backlog-registry.yaml", strings.Replace(regYAML, "operations:\n", "operations:\n  extra_op:\n    mcp_tool: \"backlogit_extra\"\n", 1))
			if findings := Detect(ctx); len(findings) == 0 {
				t.Fatalf("%s: expected PAR-01 finding when .gsd/backlog-registry.yaml drifts from external gsd_home", marker)
			}
		})

		t.Run("env_gsd_home_bundle_dir", func(t *testing.T) {
			ws := consumerParWorkspace(t, regYAML)
			extHome := t.TempDir()
			writeParTestFile(t, extHome, "templates/agents/ship.agent.md.tmpl", "# Ship tmpl\n")
			writeParTestFile(t, extHome, "templates/backlog/registries/backlogit.registry.yaml", regYAML)
			t.Setenv("GSD_HOME", extHome)
			ctx := detectors.NewDetectorContext(ws)
			if findings := Detect(ctx); len(findings) != 0 {
				t.Fatalf("%s: expected 0 findings with GSD_HOME, got %+v", marker, findings)
			}

			explicitZip := filepath.Join(t.TempDir(), "gsd-assets.zip")
			writeParZipBundle(t, explicitZip, map[string]string{
				"templates/agents/ship.agent.md.tmpl":                  "# Ship tmpl\n",
				"templates/backlog/registries/backlogit.registry.yaml": regYAML,
			})
			bindParRuntimeAlias(t, filepath.Dir(explicitZip), explicitZip, version.Version)
			ctxExplicit := detectors.NewDetectorContext(ws)
			ctxExplicit.DetectorMetadata["gsd_home"] = explicitZip
			if findings := Detect(ctxExplicit); len(findings) != 0 {
				t.Fatalf("%s: expected 0 findings with manifest-bound explicit .zip gsd_home, got %+v", marker, findings)
			}

			// Missing explicit .zip path must emit a PAR-01 finding rather than silently skipping.
			missingZip := filepath.Join(t.TempDir(), "missing.zip")
			ctxMissing := detectors.NewDetectorContext(ws)
			ctxMissing.DetectorMetadata["gsd_home"] = missingZip
			if findings := Detect(ctxMissing); len(findings) == 0 {
				t.Fatalf("%s: expected PAR-01 finding for missing explicit .zip gsd_home", marker)
			}

			// Typed ctx.GSDHome is also respected when DetectorMetadata["gsd_home"] is empty.
			ctxTyped := detectors.NewDetectorContext(ws)
			ctxTyped.DetectorMetadata["gsd_home"] = "   "
			ctxTyped.GSDHome = extHome
			if findings := Detect(ctxTyped); len(findings) != 0 {
				t.Fatalf("%s: expected 0 findings with typed ctx.GSDHome, got %+v", marker, findings)
			}
		})

		t.Run("workspace_dot_gsd_zip_bundle_valid_and_mismatched_version", func(t *testing.T) {
			ws := consumerParWorkspace(t, regYAML)
			zipPath := filepath.Join(ws, ".gsd", "gsd-assets.zip")
			writeParZipBundle(t, zipPath, map[string]string{
				"templates/agents/ship.agent.md.tmpl":                  "# Ship tmpl\n",
				"templates/backlog/registries/backlogit.registry.yaml": regYAML,
			})
			bindParRuntimeAlias(t, filepath.Join(ws, ".gsd"), zipPath, version.Version)
			t.Setenv("GSD_HOME", "")
			ctx := detectors.NewDetectorContext(ws)
			if findings := Detect(ctx); len(findings) != 0 {
				t.Fatalf("%s: expected 0 findings with .gsd/gsd-assets.zip, got %+v", marker, findings)
			}

			// An unbound alias is not trustworthy evidence for the running version.
			// It must fail closed instead of falling through to the current source checkout.
			wsUnbound := consumerParWorkspace(t, regYAML)
			writeParZipBundle(t, filepath.Join(wsUnbound, ".gsd", "gsd-assets.zip"), map[string]string{
				"templates/agents/ship.agent.md.tmpl":                  "# Ship tmpl\n",
				"templates/backlog/registries/backlogit.registry.yaml": regYAML,
			})
			unboundFindings := Detect(detectors.NewDetectorContext(wsUnbound))
			foundMismatch := false
			for _, f := range unboundFindings {
				if f.DetectorID == DetectorID && f.Severity == "high" &&
					strings.Contains(f.Summary, bundle.ErrBundleVersionMismatch.Error()) {
					foundMismatch = true
				}
			}
			if !foundMismatch {
				t.Fatalf("%s: expected high-severity version mismatch for unbound .gsd/gsd-assets.zip, got %+v", marker, unboundFindings)
			}

			// Mismatched versioned bundle .gsd/gsd-assets-v0.0.1.zip must NOT fall back to ResolveArchiveInDir
			// and must emit a high-severity PAR-01 finding preserving ErrBundleVersionMismatch.
			wsMismatch := consumerParWorkspace(t, regYAML)
			badZip := filepath.Join(wsMismatch, ".gsd", "gsd-assets-v0.0.1.zip")
			writeParZipBundle(t, badZip, map[string]string{
				"templates/agents/ship.agent.md.tmpl":                  "# Ship tmpl\n",
				"templates/backlog/registries/backlogit.registry.yaml": regYAML,
			})
			findings := Detect(detectors.NewDetectorContext(wsMismatch))
			if len(findings) == 0 {
				t.Fatalf("%s: expected high-severity PAR-01 finding for mismatched .gsd/gsd-assets-v0.0.1.zip", marker)
			}
			foundHigh := false
			for _, f := range findings {
				if f.DetectorID == DetectorID && f.Severity == "high" &&
					strings.Contains(f.Summary, bundle.ErrBundleVersionMismatch.Error()) {
					foundHigh = true
				}
			}
			if !foundHigh {
				t.Fatalf("%s: expected high-severity bundle version mismatch finding, got %+v", marker, findings)
			}

			wsCorrupt := consumerParWorkspace(t, regYAML)
			corruptZip := filepath.Join(wsCorrupt, ".gsd", "gsd-assets.zip")
			if err := os.WriteFile(corruptZip, []byte("not-a-zip"), 0o600); err != nil {
				t.Fatal(err)
			}
			bindParRuntimeAlias(t, filepath.Join(wsCorrupt, ".gsd"), corruptZip, version.Version)
			corruptFindings := Detect(detectors.NewDetectorContext(wsCorrupt))
			foundCorrupt := false
			for _, f := range corruptFindings {
				if f.DetectorID == DetectorID && f.Severity == "high" &&
					strings.Contains(strings.ToLower(f.Summary), "failed to open workspace bundle") {
					foundCorrupt = true
				}
			}
			if !foundCorrupt {
				t.Fatalf("%s: expected high-severity finding for corrupt workspace bundle, got %+v", marker, corruptFindings)
			}

			// Invalid .gsd/runtime-manifest.json must fail closed with high-severity PAR-01 finding.
			wsBadRM := consumerParWorkspace(t, regYAML)
			writeParTestFile(t, wsBadRM, ".gsd/runtime-manifest.json", "{not-json")
			rmFindings := Detect(detectors.NewDetectorContext(wsBadRM))
			if len(rmFindings) == 0 {
				t.Fatalf("%s: expected PAR-01 finding for invalid .gsd/runtime-manifest.json", marker)
			}
			rmHigh := false
			for _, f := range rmFindings {
				if f.DetectorID == DetectorID && f.Severity == "high" && strings.Contains(strings.ToLower(f.Summary), "runtime-manifest") {
					rmHigh = true
				}
			}
			if !rmHigh {
				t.Fatalf("%s: expected high-severity runtime-manifest finding, got %+v", marker, rmFindings)
			}
		})
	})

	t.Run("partial_registry_projection_allowlist_merges_canonical_mcp_tools", func(t *testing.T) {
		ws := validParWorkspace(t)
		writeParTestFile(t, ws, ".mcp.json", `{"mcpServers":{"gsd":{"tools":["checkpoint_scan","review_record-result","review_recover-recording"]}}}`)
		orig := projectionAllowlistFunc
		projectionAllowlistFunc = func() []string { return []string{"checkpoint_scan"} }
		t.Cleanup(func() { projectionAllowlistFunc = orig })

		findings := Detect(detectors.NewDetectorContext(ws))
		if len(findings) != 0 {
			t.Fatalf("%s: expected 0 findings when projectionAllowlistFunc returns partial allowlist [checkpoint_scan], got %+v", marker, findings)
		}
	})
}

func TestPAR01ConsumerWorkspaceWithApplicationTemplatesDirFallsThroughToGSDHome(t *testing.T) {
	const marker = "237.006-T:TestPAR01ConsumerWorkspaceWithApplicationTemplatesDirFallsThroughToGSDHome"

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

	ws := consumerParWorkspace(t, regYAML)
	// Consumer app has its own templates/ directory with non-GSD templates.
	writeParTestFile(t, ws, "templates/index.html", "<html></html>\n")
	writeParTestFile(t, ws, "templates/email.tmpl", "Hello\n")

	extHome := t.TempDir()
	writeParTestFile(t, extHome, "templates/harness-config.yaml.tmpl", "schema_version: 1.3.0\n")
	writeParTestFile(t, extHome, "templates/agents/ship.agent.md.tmpl", "# Ship tmpl\n")
	writeParTestFile(t, extHome, "templates/backlog/registries/backlogit.registry.yaml", regYAML)

	if IsGSDEngineTemplatesRoot(filepath.Join(ws, "templates")) {
		t.Fatalf("%s: consumer app templates/ falsely classified as GSD engine templates root", marker)
	}
	if !IsGSDEngineTemplatesRoot(filepath.Join(extHome, "templates")) {
		t.Fatalf("%s: valid GSD engine templates/ not recognized by IsGSDEngineTemplatesRoot", marker)
	}

	ctx := detectors.NewDetectorContext(ws)
	ctx.GSDHome = extHome
	if findings := Detect(ctx); len(findings) != 0 {
		t.Fatalf("%s: expected 0 false PAR-01 findings for consumer workspace with app templates/, got %+v", marker, findings)
	}

	// Genuine template drift against external GSDHome must still be detected.
	if err := os.Remove(filepath.Join(extHome, "templates", "agents", "ship.agent.md.tmpl")); err != nil {
		t.Fatal(err)
	}
	if findings := Detect(ctx); len(findings) == 0 {
		t.Fatalf("%s: expected PAR-01 finding when template is missing from external GSDHome", marker)
	}

	// Symlinked marker inside application templates/ pointing to an ordinary in-dir file must NOT satisfy IsGSDEngineTemplatesRoot.
	wsSym := consumerParWorkspace(t, regYAML)
	writeParTestFile(t, wsSym, "templates/ordinary.txt", "hello\n")
	if err := os.Symlink(filepath.Join(wsSym, "templates", "ordinary.txt"), filepath.Join(wsSym, "templates", "harness-config.yaml.tmpl")); err == nil {
		if IsGSDEngineTemplatesRoot(filepath.Join(wsSym, "templates")) {
			t.Fatalf("%s: symlinked marker inside templates/ must not pass IsGSDEngineTemplatesRoot", marker)
		}
		writeParTestFile(t, extHome, "templates/agents/ship.agent.md.tmpl", "# Ship tmpl\n")
		ctxSym := detectors.NewDetectorContext(wsSym)
		ctxSym.GSDHome = extHome
		if findings := Detect(ctxSym); len(findings) != 0 {
			t.Fatalf("%s: expected fallback to external GSDHome when marker is a symlink, got %+v", marker, findings)
		}
	}
}
