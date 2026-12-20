package cli

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/deploy"
	"github.com/softwaresalt/GSD/internal/detectors/art"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/modelrouting"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/version"
)

func init() {
	// Keep baseline package cli tests hermetic without live GitHub Release probes.
	_ = os.Setenv("GSD_NO_UPDATE_CHECK", "1")
}

func recoverTopology225(t *testing.T) {
	t.Helper()
	if value := recover(); value != nil {
		marker := "not implemented:225.001-T:" + strings.ReplaceAll(t.Name(), "/", "_")
		if value != marker {
			t.Fatalf("unexpected production panic: %v; want %s", value, marker)
		}
		t.Fatalf("production RED stub panic: %s", marker)
	}
}

func TestGatePipelineTopology225Payload(t *testing.T) {
	for _, provenance := range []string{"explicit", "declared_root", "genesis", "unsequenced", "ambient"} {
		t.Run(provenance, func(t *testing.T) {
			ws := topology225Fixture(t, "feat/nine", "")
			phase, shipment := "pre_claim", "9-S"
			switch provenance {
			case "explicit":
				holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\ntitle: Nine\ndependencies: [8-S]\n---\n")
				holdWriteFile(t, ws, ".backlogit/archive/8-S.md", "---\nid: 8-S\nartifact_type: shipment\nstatus: shipped\n---\n")
			case "declared_root":
				holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nid: 9-S\nartifact_type: shipment\nstatus: queued\ntitle: Nine\nlabels: [dag-root]\n---\n")
			case "unsequenced":
				holdWriteFile(t, ws, ".backlogit/archive/8-S.md", "---\nid: 8-S\nartifact_type: shipment\nstatus: shipped\n---\n")
			case "ambient":
				phase, shipment = "ambient", ""
			}
			defer recoverTopology225(t)
			// Exercise the new production assembly boundary before the public CLI contract.
			pipelineTopologyShipmentChecks(ws, shipment, phase)
			var out, errb bytes.Buffer
			args := []string{"gate", "pipeline-topology", "--workspace", ws, "--phase", phase, "--json"}
			if shipment != "" {
				args = append(args, "--mode", "agent", "--shipment", shipment)
			}
			rc := Run(args, &out, &errb)
			var payload map[string]any
			if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
				t.Fatalf("JSON: %v; stderr: %s", err, errb.String())
			}
			wantCode := 0
			if provenance == "unsequenced" {
				wantCode = 1
			}
			if rc != wantCode {
				t.Errorf("exit = %d, want %d", rc, wantCode)
			}
			value, exists := payload["predecessor_provenance"]
			if !exists || (provenance == "ambient" && value != nil) || (provenance != "ambient" && value != provenance) {
				t.Fatalf("predecessor_provenance = %v (present=%v), want %s", value, exists, provenance)
			}
			if phase == "pre_claim" {
				var names []string
				for _, raw := range payload["checks"].([]any) {
					names = append(names, raw.(map[string]any)["name"].(string))
				}
				want := []string{"branch_ownership", "active_shipment_invariant", "detect_before_consistency", "shipment_readiness", "hold_eligibility", "backlog_state", "worktree_topology", "worktree_cleanliness"}
				if len(names) != len(want) {
					t.Fatalf("checks = %v, want exactly eight", names)
				}
				for _, name := range want {
					count := 0
					for _, got := range names {
						if got == name {
							count++
						}
					}
					if count != 1 {
						t.Errorf("check %s occurs %d times", name, count)
					}
				}
			}
		})
	}
}

func TestProductionRegistryAllowlistMatchesMCPConfig(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		MCPServers map[string]struct {
			Tools []string `json:"tools"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	want := []string{"checkpoint_scan", "git_diff", "git_show_blob", "review_record-result", "review_recover-recording"}
	if got := ops.DefaultRegistry().ProjectionAllowlist(); !reflect.DeepEqual(got, want) {
		t.Errorf("246.006-T:TestProductionRegistryAllowlistMatchesMCPConfig: registry allowlist = %v, want %v", got, want)
	}
	if got := cfg.MCPServers["gsd"].Tools; !reflect.DeepEqual(got, want) {
		t.Errorf("246.006-T:TestProductionRegistryAllowlistMatchesMCPConfig: .mcp.json gsd tools = %v, want %v", got, want)
	}
	for _, can := range want {
		if _, ok := ops.DefaultRegistry().LookupCanonical(can); !ok {
			t.Errorf("246.006-T:TestProductionRegistryAllowlistMatchesMCPConfig: %s not registered", can)
		}
	}
}

func TestCLIBasicCommands(t *testing.T) {
	var out, errBuf bytes.Buffer
	rc := Run([]string{"version"}, &out, &errBuf)
	if rc != 0 || strings.TrimSpace(out.String()) != version.Version {
		t.Fatalf("version failed: rc=%d, out=%q", rc, out.String())
	}

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"home"}, &out, &errBuf)
	if rc != 0 || strings.TrimSpace(out.String()) != version.Home() {
		t.Fatalf("home failed: rc=%d, out=%q", rc, out.String())
	}

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"help"}, &out, &errBuf)
	if rc != 0 || !strings.Contains(out.String(), "gsd — agent harness framework") {
		t.Fatalf("help failed: rc=%d, out=%q", rc, out.String())
	}
}

func TestCLIRoutingResolveAndHarnessResolve(t *testing.T) {
	home := version.Home()
	var out, errBuf bytes.Buffer
	rc := Run([]string{"routing", "resolve", "--workspace", home, "--site", "stage", "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("routing resolve failed: rc=%d, out=%s, err=%s", rc, out.String(), errBuf.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid routing JSON: %v", err)
	}
	if doc["site"] != "stage" || doc["schema_version"] != "1.0.0" {
		t.Fatalf("unexpected routing doc: %+v", doc)
	}
}

func TestStripJSONC(t *testing.T) {
	input := `{
  // Line comment with "quotes"
  "url": "https://example.com//not-a-comment",
  /* Block comment */
  "list": [1, 2, ],
}`
	cleaned, err := StripJSONC(input)
	if err != nil {
		t.Fatalf("StripJSONC failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		t.Fatalf("cleaned JSON failed to parse: %v (%s)", err, cleaned)
	}
	if parsed["url"] != "https://example.com//not-a-comment" {
		t.Fatalf("unexpected url: %v", parsed["url"])
	}
}

func TestTwoFileZipBundleEndToEnd(t *testing.T) {
	repoRoot := version.Home()
	isolatedInstallDir := t.TempDir()
	zipPath := filepath.Join(isolatedInstallDir, "gsd-assets.zip")

	// 1. Build gsd-assets.zip via `gsd bundle build`
	var out, errBuf bytes.Buffer
	rc := Run([]string{"bundle", "build", "--source", repoRoot, "--output", zipPath, "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("bundle build failed: rc=%d err=%s", rc, errBuf.String())
	}

	// Ensure isolatedInstallDir contains ONLY gsd-assets.zip (no templates/ or schemas/ unpacked)
	entries, err := os.ReadDir(isolatedInstallDir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "gsd-assets.zip" {
		t.Fatalf("expected only gsd-assets.zip in isolated dir, got %v", entries)
	}
	versionedZipPath := filepath.Join(isolatedInstallDir, bundle.VersionedBundleFilename(version.Version))
	zipRaw, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(versionedZipPath, zipRaw, 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Test `gsd bundle list` directly against gsd-assets.zip
	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"bundle", "list", "--prefix", "schemas", "--gsd-home", zipPath, "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("bundle list failed: rc=%d err=%s", rc, errBuf.String())
	}
	var listDoc map[string]any
	if err := json.Unmarshal(out.Bytes(), &listDoc); err != nil {
		t.Fatalf("bundle list invalid JSON: %v", err)
	}
	if listDoc["is_zip"] != true {
		t.Fatalf("expected is_zip=true, got %+v", listDoc)
	}

	// 3. Test `gsd bundle read` directly against gsd-assets.zip
	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"bundle", "read", "templates/packs/capability-pack-registry.yaml", "--gsd-home", zipPath}, &out, &errBuf)
	if rc != 0 || !strings.Contains(out.String(), "backlogit") {
		t.Fatalf("bundle read failed: rc=%d err=%s out=%s", rc, errBuf.String(), out.String())
	}

	// 4. Test `gsd verify-workspace` using ONLY the isolated directory (with gsd-assets.zip, zero unpacked files)
	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"verify-workspace", "--workspace", repoRoot, "--gsd-home", isolatedInstallDir, "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("verify-workspace from zip bundle failed: rc=%d err=%s out=%s", rc, errBuf.String(), out.String())
	}
	var verifyDoc map[string]any
	if err := json.Unmarshal(out.Bytes(), &verifyDoc); err != nil {
		t.Fatalf("verify-workspace invalid JSON: %v", err)
	}
	blockers, _ := verifyDoc["blockers"].([]any)
	rendered, _ := verifyDoc["rendered"].([]any)
	if len(blockers) != 0 || len(rendered) < 50 {
		t.Fatalf("expected 0 blockers and >=50 rendered templates from zip bundle, got blockers=%d rendered=%d", len(blockers), len(rendered))
	}

	// 5. Test `gsd setup-copilot-cli` and `gsd routing resolve` with an exact-version GSD_HOME.
	copilotDir := t.TempDir()
	t.Setenv("GSD_HOME", versionedZipPath)
	t.Setenv("COPILOT_HOME", copilotDir)

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"setup-copilot-cli"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("setup-copilot-cli from zip bundle failed: rc=%d err=%s", rc, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(copilotDir, "agents", "auto-mergeinstall.agent.md")); err != nil {
		t.Fatalf("expected auto-mergeinstall.agent.md copied from zip bundle: %v", err)
	}
	if _, err := os.Stat(filepath.Join(copilotDir, "skills", "install-harness", "SKILL.md")); err != nil {
		t.Fatalf("expected install-harness/SKILL.md copied from zip bundle: %v", err)
	}

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"routing", "resolve", "--workspace", repoRoot, "--site", "stage", "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("routing resolve with zip GSD_HOME failed: rc=%d out=%s err=%s", rc, out.String(), errBuf.String())
	}

	// 6. Test native `gsd install` against a fresh workspace using only the versioned bundle.
	runningPath, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	runningRaw, err := os.ReadFile(runningPath)
	if err != nil {
		t.Fatal(err)
	}
	assetName := "gsd-linux-amd64"
	switch runtime.GOOS {
	case "windows":
		assetName = "gsd-windows-amd64.exe"
	case "darwin":
		assetName = "gsd-darwin-arm64"
	}
	if err := os.WriteFile(filepath.Join(isolatedInstallDir, assetName), runningRaw, 0o755); err != nil {
		t.Fatal(err)
	}
	zipSum := sha256.Sum256(zipRaw)
	exeSum := sha256.Sum256(runningRaw)
	sums := fmt.Sprintf("%s  %s\n%s  %s\n",
		hex.EncodeToString(zipSum[:]), filepath.Base(versionedZipPath),
		hex.EncodeToString(exeSum[:]), assetName)
	if err := os.WriteFile(filepath.Join(isolatedInstallDir, "SHA256SUMS"), []byte(sums), 0o644); err != nil {
		t.Fatal(err)
	}
	freshWs := t.TempDir()
	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"install", "--workspace", freshWs, "--preset", "full", "--register", "copilot-cli", "--home", versionedZipPath, "--skip-pack-binaries", "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("gsd install from zip bundle failed: rc=%d out=%s err=%s", rc, out.String(), errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(freshWs, ".gsd", "config.yaml")); err != nil {
		t.Fatalf("expected .gsd/config.yaml created by gsd install: %v", err)
	}

	// 7. Test `gsd bundle extract-file`, `gsd update --dry-run --json`, `gsd setup-claude`, `gsd setup-codex`, and subcommand help
	extractedFile := filepath.Join(t.TempDir(), "AGENTS.md")
	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"bundle", "extract-file", "AGENTS.md", "--output", extractedFile, "--gsd-home", zipPath}, &out, &errBuf); rc != 0 {
		t.Fatalf("bundle extract-file failed: rc=%d err=%s", rc, errBuf.String())
	}
	if _, err := os.Stat(extractedFile); err != nil {
		t.Fatalf("expected extracted AGENTS.md: %v", err)
	}

	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"setup-claude"}, &out, &errBuf); rc != 0 {
		t.Fatalf("setup-claude failed: rc=%d", rc)
	}
	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"setup-codex"}, &out, &errBuf); rc != 0 {
		t.Fatalf("setup-codex failed: rc=%d", rc)
	}

	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"update", "--dry-run", "--json"}, &out, &errBuf); rc != 0 {
		t.Fatalf("update --dry-run --json failed: rc=%d err=%s", rc, errBuf.String())
	}

	for _, helpArgs := range [][]string{
		{"install", "--help"},
		{"update", "--help"},
		{"bundle", "--help"},
		{"gate", "--help"},
		{"shipment", "--help"},
		{"telemetry", "--help"},
		{"harness", "--help"},
		{"routing", "--help"},
		{"eval", "--help"},
	} {
		out.Reset()
		errBuf.Reset()
		if rc := Run(helpArgs, &out, &errBuf); rc != 0 || out.Len() == 0 {
			t.Fatalf("help for %v failed: rc=%d", helpArgs, rc)
		}
	}
}

func TestSetupArgumentParsing(t *testing.T) {
	const marker = "244.008-T:TestSetupArgumentParsing"
	force, help, err := parseSetupArgs([]string{"--force"})
	if err != nil || !force || help {
		t.Fatalf("%s: force=%v help=%v err=%v", marker, force, help, err)
	}
	_, _, err = parseSetupArgs([]string{"--unknown"})
	if err == nil {
		t.Fatalf("%s: unknown setup flag was accepted", marker)
	}
}

func TestInstallCLIWorkspaceFlagsAndStructuredErrors(t *testing.T) {
	home := version.Home()
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{
			name: "workspace default and new acquisition flags",
			args: []string{"install", "--workspace", t.TempDir(), "--preset", "starter", "--home", home,
				"--offline", "--skip-pack-binaries", "--release-url", "http://127.0.0.1:9", "--dry-run", "--json"},
			code: 0,
		},
		{
			name: "explicit Backlogit release approval parses",
			args: []string{"install", "--workspace", t.TempDir(), "--home", home, "--packs", "backlogit",
				"--backlogit-release-tag", "v1.14.0", "--backlogit-sha256", strings.Repeat("a", 64), "--dry-run", "--json"},
			code: 0,
		},
		{
			name: "Backlogit tag without trusted digest is rejected",
			args: []string{"install", "--workspace", t.TempDir(), "--home", home, "--packs", "backlogit",
				"--backlogit-release-tag", "v1.14.0", "--dry-run", "--json"},
			code: deploy.ExitPreflight,
		},
		{
			name: "interactive json rejected structurally",
			args: []string{"install", "--workspace", t.TempDir(), "--home", home, "--interactive", "--json"},
			code: 2,
		},
		{
			name: "unknown flag remains structured",
			args: []string{"install", "--workspace", t.TempDir(), "--unknown", "--json"},
			code: 2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			if code := Run(tc.args, &out, &errBuf); code != tc.code {
				t.Fatalf("244.008-T:%s: exit=%d want=%d out=%s err=%s", tc.name, code, tc.code, out.String(), errBuf.String())
			}
			var report map[string]any
			if err := json.Unmarshal(out.Bytes(), &report); err != nil {
				t.Fatalf("244.008-T:%s: invalid JSON %q: %v", tc.name, out.String(), err)
			}
			if tc.code == 0 && report["register"] != "workspace" {
				t.Fatalf("244.008-T:%s: default register=%v", tc.name, report["register"])
			}
		})
	}
}

func TestSetupUniversalBootstrapContainmentAndBackups(t *testing.T) {
	home := t.TempDir()
	owned := []string{
		".github/agents/auto-mergeinstall.agent.md",
		".github/agents/auto-tune.agent.md",
		".github/skills/workspace-discovery/SKILL.md",
		".github/skills/install-harness/SKILL.md",
		".github/skills/tune-harness/SKILL.md",
		".github/skills/verify-harness/SKILL.md",
		".github/prompts/install-harness.prompt.md",
		".github/prompts/tune-harness.prompt.md",
	}
	for _, rel := range append(owned,
		".github/agents/_ship.agent.md",
		".github/skills/build-feature/SKILL.md",
	) {
		p := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("source:"+rel), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	workspace := t.TempDir()
	existing := filepath.Join(workspace, filepath.FromSlash(owned[0]))
	if err := os.MkdirAll(filepath.Dir(existing), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(existing, []byte("custom"), 0o644)
	var out, errBuf bytes.Buffer
	if rc := seedWorkspaceBootstrap(workspace, home, false, &out, &errBuf); rc != 0 {
		t.Fatalf("initial workspace seed failed: rc=%d err=%s", rc, errBuf.String())
	}
	for _, rel := range owned[1:] {
		if _, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("missing universal bootstrap file %s: %v", rel, err)
		}
	}
	if raw, _ := os.ReadFile(existing); string(raw) != "custom" {
		t.Fatalf("existing file clobbered without --force: %q", raw)
	}
	for _, rel := range []string{".github/agents/_ship.agent.md", ".github/skills/build-feature/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(workspace, filepath.FromSlash(rel))); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("non-universal file copied: %s", rel)
		}
	}

	out.Reset()
	errBuf.Reset()
	if runtime.GOOS != "windows" {
		if err := os.Chmod(existing, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if rc := seedWorkspaceBootstrap(workspace, home, true, &out, &errBuf); rc != 0 {
		t.Fatalf("forced workspace seed failed: rc=%d err=%s", rc, errBuf.String())
	}
	backs, err := filepath.Glob(filepath.Join(workspace, ".gsd", "backups", "*", filepath.FromSlash(owned[0])))
	if err != nil || len(backs) != 1 {
		t.Fatalf("expected one checked workspace backup for %s, got %v (%v)", owned[0], backs, err)
	}
	if raw, err := os.ReadFile(backs[0]); err != nil || string(raw) != "custom" {
		t.Fatalf("backup contents=%q err=%v", raw, err)
	}
	if runtime.GOOS != "windows" {
		liveInfo, err := os.Stat(existing)
		if err != nil {
			t.Fatal(err)
		}
		backupInfo, err := os.Stat(backs[0])
		if err != nil {
			t.Fatal(err)
		}
		backupDirInfo, err := os.Stat(filepath.Dir(backs[0]))
		if err != nil {
			t.Fatal(err)
		}
		if liveInfo.Mode().Perm() != 0o600 || backupInfo.Mode().Perm() != 0o600 || backupDirInfo.Mode().Perm() != 0o700 {
			t.Fatalf("force rewrite modes live=%o backup=%o backup-dir=%o", liveInfo.Mode().Perm(), backupInfo.Mode().Perm(), backupDirInfo.Mode().Perm())
		}
	}

	linkedWorkspace := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(linkedWorkspace, ".github"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(linkedWorkspace, ".github", "agents")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	out.Reset()
	errBuf.Reset()
	if rc := seedWorkspaceBootstrap(linkedWorkspace, home, false, &out, &errBuf); rc == 0 {
		t.Fatal("expected linked .github/agents to be refused")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("linked outside directory was mutated: entries=%v err=%v", entries, err)
	}
}

func TestWorkspaceVSCodeRegistrationStaysContained(t *testing.T) {
	workspace := t.TempDir()
	home := version.Home()
	var out, errBuf bytes.Buffer
	if rc := registerEnvironment("vscode", home, workspace, false, &out, &errBuf); rc != 0 {
		t.Fatalf("workspace vscode registration failed: rc=%d err=%s", rc, errBuf.String())
	}
	raw, err := os.ReadFile(filepath.Join(workspace, ".vscode", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings map[string]any
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"chat.agentFilesLocations", "chat.agentSkillsLocations", "chat.promptFilesLocations"} {
		if _, ok := settings[key].(map[string]any); !ok {
			t.Fatalf("missing workspace settings object %s: %v", key, settings)
		}
	}
	if _, err := os.Stat(filepath.Join(workspace, ".github", "agents", "auto-mergeinstall.agent.md")); err != nil {
		t.Fatalf("workspace vscode registration did not seed bootstrap: %v", err)
	}
}

func TestUpdateCLIDefaultWorkspaceAndOfflineJSON(t *testing.T) {
	var out, errBuf bytes.Buffer
	ws := t.TempDir()
	rc := Run([]string{"update", "--workspace", ws, "--offline", "--dry-run", "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("update dry-run failed: rc=%d err=%s", rc, errBuf.String())
	}
	var report map[string]any
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report["register"] != "workspace" || report["target_dir"] != filepath.Join(ws, ".bin") {
		t.Fatalf("unexpected update report: %v", report)
	}

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"update", "--unknown", "--json"}, &out, &errBuf)
	if rc != 2 || json.Unmarshal(out.Bytes(), &report) != nil || report["status"] != "failed" {
		t.Fatalf("structured update parse failure missing: rc=%d out=%s", rc, out.String())
	}
}

func TestCLITestGraphSubcommands(t *testing.T) {
	ws := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, "go.mod"), []byte("module example.com/tgcli\n\ngo 1.24.0\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(ws, "pkg", "core"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "core", "core.go"), []byte("package core\n\nfunc Hello() string { return \"hi\" }\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "core", "core_test.go"), []byte("package core\n\nimport \"testing\"\n\nfunc TestHello(t *testing.T) {\n\tif Hello() != \"hi\" { t.Fatal(\"fail\") }\n}\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(ws, "pkg", "unused"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "unused", "unused.go"), []byte("package unused\n\nfunc X() int { return 42 }\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "unused", "unused_test.go"), []byte("package unused\n\nimport \"testing\"\n\nfunc TestX(t *testing.T) {\n\tif X() != 42 { t.Fatal(\"fail\") }\n}\n"), 0o644)

	var out, errBuf bytes.Buffer
	// 1. gsd test-graph build
	if rc := Run([]string{"test-graph", "build", "--workspace", ws, "--shipment", "245-S", "--json"}, &out, &errBuf); rc != 0 {
		t.Fatalf("test-graph build failed: rc=%d err=%s", rc, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(ws, ".gsd", "test-graphs", "245-S.json")); err != nil {
		t.Fatalf("expected persisted 245-S.json graph: %v", err)
	}

	// 2. gsd test-graph select
	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"test-graph", "select", "--workspace", ws, "--shipment", "245-S", "--files", "pkg/core/core.go", "--json"}, &out, &errBuf); rc != 0 {
		t.Fatalf("test-graph select failed: rc=%d err=%s", rc, errBuf.String())
	}
	var selDoc map[string]any
	if err := json.Unmarshal(out.Bytes(), &selDoc); err != nil {
		t.Fatalf("invalid select JSON: %v", err)
	}
	if !strings.Contains(selDoc["command"].(string), "./pkg/core") || strings.Contains(selDoc["command"].(string), "./pkg/unused") {
		t.Fatalf("expected only ./pkg/core in command, got %v", selDoc["command"])
	}

	// 3. gsd test-graph run
	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"test-graph", "run", "--workspace", ws, "--shipment", "245-S", "--files", "pkg/core/core.go", "--json"}, &out, &errBuf); rc != 0 {
		t.Fatalf("test-graph run failed: rc=%d err=%s out=%s", rc, errBuf.String(), out.String())
	}
}

func TestTestGraphIncrementalSinceFlag(t *testing.T) {
	ws := t.TempDir()
	_ = os.WriteFile(filepath.Join(ws, "go.mod"), []byte("module example.com/sincetest\n\ngo 1.24.0\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(ws, "pkg", "core"), 0o755)
	_ = os.MkdirAll(filepath.Join(ws, "pkg", "unused"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "core", "core.go"), []byte("package core\n\nfunc Core() int { return 1 }\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "core", "core_test.go"), []byte("package core\n\nimport \"testing\"\n\nfunc TestCore(t *testing.T) { if Core() != 1 { t.Fatal(\"fail\") } }\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "unused", "unused.go"), []byte("package unused\n\nfunc Unused() int { return 2 }\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "unused", "unused_test.go"), []byte("package unused\n\nimport \"testing\"\n\nfunc TestUnused(t *testing.T) { if Unused() != 2 { t.Fatal(\"fail\") } }\n"), 0o644)

	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test User")
	runGit("add", ".")
	runGit("commit", "-m", "initial")

	// Task 1 modifies pkg/core/core.go and records a cumulative touch in the shipment graph.
	_ = os.WriteFile(filepath.Join(ws, "pkg", "core", "core.go"), []byte("package core\n\nfunc Core() int { return 1 }\n// task 1\n"), 0o644)
	var out, errBuf bytes.Buffer
	if rc := Run([]string{"test-graph", "run", "--workspace", ws, "--shipment", "since-S", "--base", "HEAD", "--json"}, &out, &errBuf); rc != 0 {
		t.Fatalf("task 1 test-graph run failed: rc=%d err=%s", rc, errBuf.String())
	}
	runGit("add", ".")
	runGit("commit", "-m", "feat: task 1")
	task1SHA := runGit("rev-parse", "HEAD")

	// Task 2 modifies pkg/unused/unused.go AND adds an untracked new package pkg/fresh after task1SHA.
	_ = os.WriteFile(filepath.Join(ws, "pkg", "unused", "unused.go"), []byte("package unused\n\nfunc Unused() int { return 2 }\n// task 2\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(ws, "pkg", "fresh"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "fresh", "fresh.go"), []byte("package fresh\n\nfunc Fresh() bool { return true }\n"), 0o644)
	_ = os.WriteFile(filepath.Join(ws, "pkg", "fresh", "fresh_test.go"), []byte("package fresh\n\nimport \"testing\"\n\nfunc TestFresh(t *testing.T) { if !Fresh() { t.Fatal(\"fail\") } }\n"), 0o644)

	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"test-graph", "run", "--workspace", ws, "--shipment", "since-S", "--since", task1SHA, "--json"}, &out, &errBuf); rc != 0 {
		t.Fatalf("test-graph run --since failed: rc=%d err=%s", rc, errBuf.String())
	}
	var runDoc struct {
		Selection struct {
			SelectedTests []string `json:"selected_tests"`
			ImpactedDirs  []string `json:"impacted_dirs"`
		} `json:"selection"`
	}
	if err := json.Unmarshal(out.Bytes(), &runDoc); err != nil {
		t.Fatalf("unmarshal run JSON: %v", err)
	}
	if len(runDoc.Selection.SelectedTests) != 2 || runDoc.Selection.SelectedTests[0] != "./pkg/fresh" || runDoc.Selection.SelectedTests[1] != "./pkg/unused" {
		t.Fatalf("expected --since to select [./pkg/fresh ./pkg/unused] (including untracked package), got %v", runDoc.Selection.SelectedTests)
	}
	if len(runDoc.Selection.ImpactedDirs) != 2 || runDoc.Selection.ImpactedDirs[0] != "pkg/fresh" || runDoc.Selection.ImpactedDirs[1] != "pkg/unused" {
		t.Fatalf("expected ImpactedDirs=[pkg/fresh pkg/unused], got %v", runDoc.Selection.ImpactedDirs)
	}

	// Verify persisted shipment BaseRef remained "HEAD" (not overwritten by task1SHA).
	rawGraph, err := os.ReadFile(filepath.Join(ws, ".gsd", "test-graphs", "since-S.json"))
	if err != nil {
		t.Fatalf("read persisted graph: %v", err)
	}
	var loadedGraph struct {
		BaseRef string `json:"base_ref"`
	}
	if err := json.Unmarshal(rawGraph, &loadedGraph); err != nil {
		t.Fatalf("unmarshal persisted graph: %v", err)
	}
	if loadedGraph.BaseRef != "HEAD" {
		t.Fatalf("expected persisted BaseRef=\"HEAD\" preserved across --since run, got %q", loadedGraph.BaseRef)
	}

	// Missing/bad --since must fail closed.
	out.Reset()
	errBuf.Reset()
	if rc := Run([]string{"test-graph", "select", "--workspace", ws, "--since"}, &out, &errBuf); rc != 2 {
		t.Fatalf("expected exit 2 on missing --since value, got %d", rc)
	}
}

type fakeGateClock struct {
	now    time.Time
	sleeps []time.Duration
	calls  int
	ctxs   []context.Context
	// checkCost advances the fake clock while a check runs (indexed by call).
	checkCost map[int]time.Duration
	// sleepOvershoot is added to every sleep to simulate a slow wake-up.
	sleepOvershoot time.Duration
}

// installGateSeams swaps the copilot-review check, sleep and clock seams; results are returned in order (last repeats).
func installGateSeams(t *testing.T, results []gates.ReviewCheckResult) *fakeGateClock {
	t.Helper()
	clk := &fakeGateClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	origCheck, origSleep, origNow := gateReviewCheckFunc, gateSleepFunc, gateNowFunc
	t.Cleanup(func() { gateReviewCheckFunc, gateSleepFunc, gateNowFunc = origCheck, origSleep, origNow })
	gateReviewCheckFunc = func(ctx context.Context, pr int, repo, ws string, req bool) gates.ReviewCheckResult {
		i := clk.calls
		clk.calls++
		clk.ctxs = append(clk.ctxs, ctx)
		clk.now = clk.now.Add(clk.checkCost[i])
		if i >= len(results) {
			i = len(results) - 1
		}
		return results[i]
	}
	gateSleepFunc = func(d time.Duration) {
		clk.sleeps = append(clk.sleeps, d)
		clk.now = clk.now.Add(d + clk.sleepOvershoot)
	}
	gateNowFunc = func() time.Time { return clk.now }
	return clk
}

func runReviewJSON(t *testing.T, args ...string) (int, map[string]any) {
	t.Helper()
	var out, errBuf bytes.Buffer
	rc := Run(append([]string{"gate", "copilot-review", "7", "--repo", "o/r", "--json"}, args...), &out, &errBuf)
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v (%s)", err, out.String())
	}
	return rc, doc
}

func TestCopilotReview224003InputAndReason(t *testing.T) {
	for _, args := range [][]string{
		{"7\n", "--repo", "o/r"},
		{"7", "--repo", "o/r\n"},
		{"7", "--repo", "o/r", "--force"},
		{"7", "--repo", "o/r", "--enforcement", "disabled"},
		{"7", "--repo", "o/r", "--gh", "./gh"},
	} {
		var out, errOut bytes.Buffer
		if got := runGateCopilotReview(args, &out, &errOut); got != 2 {
			t.Errorf("%v: exit %d, want 2", args, got)
		}
	}
}

func TestCopilotReview224003BypassAudit(t *testing.T) {
	for _, options := range [][]string{
		{"--force"},
		{"--enforcement", "disabled"},
	} {
		ws := t.TempDir()
		installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "WAITING_FOR_REVIEW", Passed: false}})
		args := append([]string{"7", "--repo", "o/r", "--workspace", ws, "--operator-reason", "operator approved"}, options...)
		var out, errOut bytes.Buffer
		if got := runGateCopilotReview(args, &out, &errOut); got != 0 {
			t.Fatalf("%v: exit %d, stderr %s", options, got, errOut.String())
		}
		data, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(gates.CopilotReviewForceAuditRelPath)))
		if err != nil || bytes.Count(data, []byte("\n")) != 1 {
			t.Fatalf("%v: missing or malformed audit %q, %v", options, data, err)
		}
	}
}

func TestCopilotReview231ForceOnPassingGateIsAudited(t *testing.T) {
	ws := t.TempDir()
	installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "COMMENTED", Passed: true}})
	var out, errOut bytes.Buffer
	rc := runGateCopilotReview([]string{"7", "--repo", "o/r", "--workspace", ws, "--operator-reason", "operator approved", "--force"}, &out, &errOut)
	if rc != 0 {
		t.Fatalf("exit %d, stderr %s", rc, errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(gates.CopilotReviewForceAuditRelPath)))
	if err != nil || bytes.Count(data, []byte("\n")) != 1 || !bytes.Contains(data, []byte(`"override_kind":"force_not_required"`)) {
		t.Fatalf("--force on a passing gate must still be audited: %q, %v", data, err)
	}

	blocked := t.TempDir()
	if err := os.WriteFile(filepath.Join(blocked, ".gsd"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "COMMENTED", Passed: true}})
	out.Reset()
	errOut.Reset()
	rc = runGateCopilotReview([]string{"7", "--repo", "o/r", "--workspace", blocked, "--operator-reason", "operator approved", "--force", "--json"}, &out, &errOut)
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || rc != 1 || doc["review_state"] != "AUDIT_FAILED" {
		t.Fatalf("an unwritable audit must block even a passing --force run: exit %d, output %s, error %v", rc, out.String(), err)
	}
}

func TestCopilotReview224003AuditFailure(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, ".gsd"), []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	rc := runGateCopilotReview([]string{"7", "--repo", "o/r", "--workspace", ws, "--operator-reason", "operator approved", "--enforcement", "disabled", "--json"}, &out, &errOut)
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil || rc != 1 || doc["review_state"] != "AUDIT_FAILED" {
		t.Fatalf("audit failure must block: exit %d, output %s, error %v", rc, out.String(), err)
	}
}

func TestCopilotReview224003CustomGhAudit(t *testing.T) {
	ws := t.TempDir()
	gh := filepath.Join(t.TempDir(), "gh.exe")
	if err := os.WriteFile(gh, []byte("fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	clk := installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "COMMENTED", Passed: true}})
	var out, errOut bytes.Buffer
	rc := runGateCopilotReview([]string{"7", "--repo", "o/r", "--workspace", ws, "--gh", gh, "--operator-reason", "operator approved"}, &out, &errOut)
	if rc != 0 || len(clk.ctxs) != 1 || gates.CustomGhBinaryFromContext(clk.ctxs[0]) == "" {
		t.Fatalf("custom gh must be bound: exit %d, stderr %s", rc, errOut.String())
	}
	data, err := os.ReadFile(filepath.Join(ws, filepath.FromSlash(gates.CopilotReviewForceAuditRelPath)))
	if err != nil || bytes.Count(data, []byte("\n")) != 1 {
		t.Fatalf("custom gh audit missing or malformed: %q, %v", data, err)
	}
}

func TestCopilotReview224003SameHeadReevaluation(t *testing.T) {
	for _, initial := range []string{"WAITING_FOR_REVIEW", "UNDISPOSITIONED_BODY_FINDINGS"} {
		installGateSeams(t, []gates.ReviewCheckResult{
			{PRNumber: 7, HeadRefOID: "same-head", ReviewState: initial, Passed: false},
			{PRNumber: 7, HeadRefOID: "same-head", ReviewState: "COMMENTED", Passed: true},
		})
		if rc, _ := runReviewJSON(t); rc != 1 {
			t.Fatalf("%s initial result: exit %d", initial, rc)
		}
		if rc, doc := runReviewJSON(t); rc != 0 || doc["review_state"] != "COMMENTED" {
			t.Fatalf("%s same-head transition: exit %d, %v", initial, rc, doc)
		}
	}
}

func TestGateCopilotReviewDeadlineContextPropagated(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "COMMENTED", Passed: true}})
	runReviewJSON(t, "--max-wait", "40")
	if len(clk.ctxs) != 1 {
		t.Fatalf("calls=%d", len(clk.ctxs))
	}
	dl, ok := clk.ctxs[0].Deadline()
	if !ok || time.Until(dl) <= 0 || time.Until(dl) > 40*time.Second {
		t.Fatalf("expected a ~40s deadline on the check context, got %v ok=%v", dl, ok)
	}

	clk = installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "COMMENTED", Passed: true}})
	runReviewJSON(t)
	if _, ok := clk.ctxs[0].Deadline(); ok {
		t.Fatal("--max-wait 0 must not impose a deadline")
	}
}

func TestGateCopilotReviewSlowFirstCheckPastDeadlineRejected(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "COMMENTED", Passed: true}})
	clk.checkCost = map[int]time.Duration{0: time.Hour}
	rc, doc := runReviewJSON(t, "--max-wait", "40")
	if rc != 1 || doc["review_state"] != "REVIEW_TIMEOUT" || doc["status"] != "FAIL" || len(clk.sleeps) != 0 {
		t.Fatalf("late first result must be rejected: rc=%d doc=%v sleeps=%v", rc, doc, clk.sleeps)
	}
}

func TestGateCopilotReviewLateResultRejected(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{
		{PRNumber: 7, ReviewState: "WAITING_FOR_REVIEW"},
		{PRNumber: 7, ReviewState: "COMMENTED", Passed: true},
	})
	clk.checkCost = map[int]time.Duration{1: time.Hour}
	rc, doc := runReviewJSON(t, "--max-wait", "40")
	if rc != 1 || doc["review_state"] != "REVIEW_TIMEOUT" || clk.calls != 2 {
		t.Fatalf("late result must be rejected: rc=%d doc=%v calls=%d", rc, doc, clk.calls)
	}
}

func TestGateCopilotReviewNoCheckStartsAfterDeadline(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "WAITING_FOR_REVIEW"}})
	clk.sleepOvershoot = time.Hour
	rc, doc := runReviewJSON(t, "--max-wait", "40")
	if rc != 1 || doc["review_state"] != "REVIEW_TIMEOUT" || clk.calls != 1 {
		t.Fatalf("no check may start after the deadline: rc=%d doc=%v calls=%d", rc, doc, clk.calls)
	}
}

func TestGateCopilotReviewMaxWaitInvalid(t *testing.T) {
	for _, v := range []string{"abc", "-1", "1.5"} {
		installGateSeams(t, []gates.ReviewCheckResult{{ReviewState: "WAITING_FOR_REVIEW"}})
		var out, errBuf bytes.Buffer
		if rc := Run([]string{"gate", "copilot-review", "7", "--repo", "o/r", "--max-wait", v}, &out, &errBuf); rc != 2 {
			t.Fatalf("--max-wait %q: expected exit 2, got %d", v, rc)
		}
	}
}

func TestGateCopilotReviewMaxWaitZeroDoesNotPoll(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "WAITING_FOR_REVIEW"}})
	var out, errBuf bytes.Buffer
	rc := Run([]string{"gate", "copilot-review", "7", "--repo", "o/r", "--json"}, &out, &errBuf)
	if rc != 1 || clk.calls != 1 || len(clk.sleeps) != 0 {
		t.Fatalf("expected single check and exit 1, rc=%d calls=%d sleeps=%v", rc, clk.calls, clk.sleeps)
	}
}

func TestGateCopilotReviewMaxWaitPollsUntilComplete(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{
		{PRNumber: 7, ReviewState: "WAITING_FOR_REVIEW"},
		{PRNumber: 7, ReviewState: "WAITING_FOR_REVIEW"},
		{PRNumber: 7, ReviewState: "COMMENTED", Passed: true},
	})
	var out, errBuf bytes.Buffer
	rc := Run([]string{"gate", "copilot-review", "7", "--repo", "o/r", "--max-wait", "120", "--json"}, &out, &errBuf)
	if rc != 0 || clk.calls != 3 || len(clk.sleeps) != 2 {
		t.Fatalf("expected pass after 3 checks, rc=%d calls=%d sleeps=%v out=%s", rc, clk.calls, clk.sleeps, out.String())
	}
	for _, s := range clk.sleeps {
		if s > 15*time.Second {
			t.Fatalf("poll interval exceeds 15s: %v", s)
		}
	}
}

func TestGateCopilotReviewMaxWaitTimeout(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "WAITING_FOR_REVIEW", Summary: "waiting"}})
	var out, errBuf bytes.Buffer
	rc := Run([]string{"gate", "copilot-review", "7", "--repo", "o/r", "--max-wait", "40", "--json"}, &out, &errBuf)
	if rc != 1 {
		t.Fatalf("expected exit 1 on timeout, got %d", rc)
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if doc["review_state"] != "REVIEW_TIMEOUT" || doc["status"] != "FAIL" {
		t.Fatalf("expected REVIEW_TIMEOUT/FAIL, got %v", doc)
	}
	var total time.Duration
	for _, s := range clk.sleeps {
		total += s
	}
	if total != 40*time.Second {
		t.Fatalf("expected total sleep capped to deadline (40s), got %v (%v)", total, clk.sleeps)
	}
}

func TestGateCopilotReviewMaxWaitDoesNotPollOtherBlocks(t *testing.T) {
	clk := installGateSeams(t, []gates.ReviewCheckResult{{PRNumber: 7, ReviewState: "UNRESOLVED_THREADS"}})
	var out, errBuf bytes.Buffer
	rc := Run([]string{"gate", "copilot-review", "7", "--repo", "o/r", "--max-wait", "60"}, &out, &errBuf)
	if rc != 1 || clk.calls != 1 {
		t.Fatalf("expected one check and exit 1, rc=%d calls=%d", rc, clk.calls)
	}
}

// --- 220.001-T: pre_claim predecessor closure completeness (PRRT_kwDOVWDC_s6x1mim) ---

func backlogStateCheck(p map[string]any) map[string]any {
	checks, _ := p["checks"].([]any)
	for _, c := range checks {
		if m, ok := c.(map[string]any); ok && m["name"] == "backlog_state" {
			return m
		}
	}
	return nil
}

const predecessorOpenClosure = "---\nshipment_id: \"8-S\"\nfeature_id: \"8-F\"\nclosure_status: \"READY_WITH_CONDITIONS\"\ncompaction_status: \"done\"\nconditions:\n" +
	"  - condition: \"attest\"\n    satisfied: false\n    evidence: \"docs/e.md\"\n    owner: \"operator\"\n    due_utc: \"2026-11-05T00:00:00Z\"\n    attestation_evidence: \"comment\"\n    escalation_path: \"Step 0\"\n    backlog_item_id: \"230.001-T\"\n---\n"

func TestGatePipelineTopologyPreClaimBlocksOnPredecessorClosureIncomplete(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nartifact_type: shipment\nid: 9-S\nstatus: queued\ntitle: Nine\ndependencies:\n    - 8-S\n---\n")
	holdWriteFile(t, ws, ".backlogit/archive/8-S.md", "---\nartifact_type: shipment\nid: 8-S\nstatus: archived\narchived_status: shipped\ntitle: Eight\n---\n")
	holdWriteFile(t, ws, ".backlogit/queue/230.001-T.md", "---\nartifact_type: task\nid: 230.001-T\nstatus: queued\ntitle: open condition\n---\n")
	holdWriteFile(t, ws, "docs/closure/8-S-8-F-post-merge-closure.md", predecessorOpenClosure)
	topoCommitAll(t, ws)

	p, rc := runTopo(t, ws, "pre_claim")
	bc := backlogStateCheck(p)
	if rc != 1 || p["status"] != "block" || p["token"] != "PREDECESSOR_CLOSURE_INCOMPLETE" || bc == nil || bc["status"] != "blocked" || bc["token"] != "PREDECESSOR_CLOSURE_INCOMPLETE" {
		t.Fatalf("successor of a predecessor with an open closure condition must be blocked at pre_claim: rc=%d %v", rc, p)
	}
	for _, phase := range []string{"post_claim", "lifecycle"} {
		p, rc := runTopo(t, ws, phase)
		bc := backlogStateCheck(p)
		if rc != 0 || bc == nil || bc["status"] != "pass" {
			t.Errorf("%s must report a passing, non-evaluating backlog_state: rc=%d %v", phase, rc, p)
		}
	}

	// Satisfied closure but the tracking task is still non-terminal: still blocked.
	holdWriteFile(t, ws, "docs/closure/8-S-8-F-post-merge-closure.md", strings.Replace(predecessorOpenClosure, "satisfied: false", "satisfied: true", 1))
	if p, rc := runTopo(t, ws, "pre_claim"); rc != 1 || p["token"] != "PREDECESSOR_CLOSURE_INCOMPLETE" {
		t.Fatalf("a non-terminal backlog_item_id must keep blocking: rc=%d %v", rc, p)
	}

	// Terminal tracking task and satisfied closure: the claim passes.
	if err := os.Remove(filepath.Join(ws, ".backlogit", "queue", "230.001-T.md")); err != nil {
		t.Fatal(err)
	}
	holdWriteFile(t, ws, ".backlogit/archive/230.001-T.md", "---\nartifact_type: task\nid: 230.001-T\nstatus: archived\narchived_status: done\ntitle: open condition\n---\n")
	p, rc = runTopo(t, ws, "pre_claim")
	if bc := backlogStateCheck(p); rc != 0 || p["status"] != "pass" || bc == nil || bc["status"] != "pass" {
		t.Fatalf("complete predecessor closure must pass pre_claim: rc=%d %v", rc, p)
	}
}

func TestGatePipelineTopologyPreClaimBlocksOnUnreadableShipmentRecord(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nid: [unterminated\n---\n")
	p, rc := runTopo(t, ws, "pre_claim")
	bc := backlogStateCheck(p)
	if rc != 1 || bc == nil || bc["status"] != "blocked" || bc["token"] != "PREDECESSOR_CLOSURE_INCOMPLETE" || !strings.Contains(bc["message"].(string), "could not be evaluated") {
		t.Fatalf("an unreadable shipment record must fail closed at pre_claim: rc=%d %v", rc, p)
	}
}

func TestGatePipelineTopologyPreClaimBranchMalformedOutranksPredecessorClosure(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nartifact_type: shipment\nid: 9-S\nstatus: queued\ntitle: Nine\ncustom_fields:\n    implementation_branch: -evil\ndependencies:\n    - 8-S\n---\n")
	holdWriteFile(t, ws, ".backlogit/archive/8-S.md", "---\nartifact_type: shipment\nid: 8-S\nstatus: archived\narchived_status: shipped\ntitle: Eight\n---\n")
	holdWriteFile(t, ws, "docs/closure/8-S-8-F-post-merge-closure.md", predecessorOpenClosure)
	p, rc := runTopo(t, ws, "pre_claim")
	bc := backlogStateCheck(p)
	if rc != 1 || p["token"] != "IMPLEMENTATION_BRANCH_MALFORMED" {
		t.Fatalf("the branch_ownership token must be primary: rc=%d %v", rc, p)
	}
	if bc == nil || bc["status"] != "blocked" || bc["token"] != "PREDECESSOR_CLOSURE_INCOMPLETE" {
		t.Fatalf("backlog_state must still be reported as blocked: %v", p)
	}
}

func TestGatePipelineTopologyPreClaimPassesWithoutPredecessorClosureArtifacts(t *testing.T) {
	ws := topoFixture(t, "feat/nine", "")
	p, rc := runTopo(t, ws, "pre_claim")
	if rc != 0 || p["status"] != "pass" {
		t.Fatalf("a shipment without dependencies must keep passing: rc=%d %v", rc, p)
	}
}

func TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity(t *testing.T) {
	if os.Getenv("GSD_TEST_MCP_SUBPROCESS_HELPER") == "1" {
		reg := ops.DefaultRegistry()
		_ = reg.Register(ops.OperationSpec{
			Namespace:   "spike",
			Name:        "slow_echo",
			Description: "slow operation for active-handler idle immunity test",
			MCP:         true,
			Handler: func(ctx context.Context, _ map[string]any) (ops.OperationResult, error) {
				select {
				case <-time.After(250 * time.Millisecond):
					return ops.OperationResult{Outcome: "SLOW_OK", OK: true}, nil
				case <-ctx.Done():
					return ops.OperationResult{}, ctx.Err()
				}
			},
		})
		args := strings.Fields(os.Getenv("GSD_TEST_MCP_ARGS"))
		os.Exit(RunWith(append([]string{"mcp"}, args...), os.Stdin, os.Stdout, os.Stderr, reg))
	}

	// 1. Invalid --idle-timeout values fail closed with exit code 2.
	for _, bad := range []string{"-5s", "bogus", "10ms", "48h"} {
		var out, errb bytes.Buffer
		rc := RunWith([]string{"mcp", "--idle-timeout", bad}, strings.NewReader(""), &out, &errb, ops.DefaultRegistry())
		if rc != 2 {
			t.Fatalf("226.002-T:TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity: expected exit 2 for --idle-timeout %s, got %d (stderr=%s)", bad, rc, errb.String())
		}
	}

	// 2. Real subprocess over os.Pipe: initialize -> tools/list -> stdin Close() exits 0 and writes start + exit lifecycle records.
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity$")
	cmd.Dir = ws
	cmd.Env = append(os.Environ(), "GSD_TEST_MCP_SUBPROCESS_HELPER=1", "GSD_TEST_MCP_ARGS=")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	childPID := cmd.Process.Pid
	var reaped atomic.Bool
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = stdout.Close()
		if reaped.Load() {
			return
		}
		for _, dpid := range safefs.FindDescendantPIDs(childPID) {
			if dpid > 1 && dpid != os.Getpid() {
				if descendant, err := os.FindProcess(dpid); err == nil {
					_ = descendant.Kill()
				}
			}
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		waitDone := make(chan struct{})
		go func() {
			_ = cmd.Wait()
			reaped.Store(true)
			close(waitDone)
		}()
		select {
		case <-waitDone:
		case <-time.After(2 * time.Second):
		}
	})
	reader := bufio.NewReader(stdout)
	_, _ = io.WriteString(stdin, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`+"\n")
	line1, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(line1, `"protocolVersion"`) {
		_ = cmd.Process.Kill()
		t.Fatalf("226.002-T:TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity: initialize failed: %v (%q, stderr=%s)", err, line1, stderrBuf.String())
	}
	_, _ = io.WriteString(stdin, `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`+"\n")
	line2, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(line2, `"tools"`) {
		_ = cmd.Process.Kill()
		t.Fatalf("226.002-T:TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity: tools/list failed: %v (%q)", err, line2)
	}
	_ = stdin.Close()
	waitErr := cmd.Wait()
	reaped.Store(true)
	if waitErr != nil {
		t.Fatalf("226.002-T:TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity: subprocess wait failed: %v (stderr=%s)", waitErr, stderrBuf.String())
	}

	logBytes, err := os.ReadFile(filepath.Join(ws, ".gsd", "runtime", "process-lifecycle.jsonl"))
	if err != nil {
		t.Fatalf("226.002-T:TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity: missing process-lifecycle.jsonl: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(logBytes)), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected at least 2 lifecycle events (start + exit), got %d: %s", len(lines), string(logBytes))
	}
	var startEv, exitEv ops.ProcessLifecycleEvent
	if err := json.Unmarshal([]byte(lines[0]), &startEv); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &exitEv); err != nil {
		t.Fatal(err)
	}
	if startEv.Event != "start" || startEv.ShutdownOutcome != "running" || exitEv.Event != "exit" || exitEv.ShutdownOutcome != "eof" {
		t.Fatalf("unexpected start/exit lifecycle events: start=%+v exit=%+v", startEv, exitEv)
	}

	// 3. Active-handler immunity under --idle-timeout 120ms: a 250ms handler completes and writes its response,
	// then 120ms of post-response silence triggers idle_timeout exit.
	ws2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws2, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd2 := exec.Command(exe, "-test.run=^TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity$")
	cmd2.Dir = ws2
	cmd2.Env = append(os.Environ(), "GSD_TEST_MCP_SUBPROCESS_HELPER=1", "GSD_TEST_MCP_ARGS=--idle-timeout 120ms")
	stdin2, err := cmd2.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout2, stdout2W, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd2.Stdout = stdout2W
	if err := cmd2.Start(); err != nil {
		_ = stdout2W.Close()
		_ = stdout2.Close()
		t.Fatal(err)
	}
	_ = stdout2W.Close()
	child2PID := cmd2.Process.Pid
	wait2Done := make(chan struct{})
	var wait2Err error
	go func() {
		wait2Err = cmd2.Wait()
		close(wait2Done)
	}()
	t.Cleanup(func() {
		_ = stdin2.Close()
		_ = stdout2.Close()
		select {
		case <-wait2Done:
			return
		default:
		}
		for _, dpid := range safefs.FindDescendantPIDs(child2PID) {
			if dpid > 1 && dpid != os.Getpid() {
				if descendant, err := os.FindProcess(dpid); err == nil {
					_ = descendant.Kill()
				}
			}
		}
		if cmd2.Process != nil {
			_ = cmd2.Process.Kill()
		}
		select {
		case <-wait2Done:
		case <-time.After(2 * time.Second):
		}
	})
	reader2 := bufio.NewReader(stdout2)
	_, _ = io.WriteString(stdin2, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"spike_slow_echo","arguments":{}}}`+"\n")
	respSlow, err := reader2.ReadString('\n')
	if err != nil || !strings.Contains(respSlow, `"SLOW_OK"`) {
		_ = cmd2.Process.Kill()
		t.Fatalf("active 250ms handler was killed by 120ms idle timer: err=%v resp=%q", err, respSlow)
	}
	// Now leave stdin2 open and silent; the 120ms post-response idle timer should terminate cmd2 cleanly.
	select {
	case <-wait2Done:
		if wait2Err != nil {
			t.Fatalf("subprocess idle-timeout exit failed: %v", wait2Err)
		}
	case <-time.After(2 * time.Second):
		_ = cmd2.Process.Kill()
		t.Fatal("subprocess did not exit on post-response idle timeout")
	}
	logBytes2, err := os.ReadFile(filepath.Join(ws2, ".gsd", "runtime", "process-lifecycle.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logBytes2), `"shutdown_outcome":"idle_timeout"`) {
		t.Fatalf("expected shutdown_outcome idle_timeout in %s", string(logBytes2))
	}
}

func TestStatelessCLIOneAndDoneContract(t *testing.T) {
	for _, argv := range [][]string{{"version"}, {"home"}, {"help"}, {"op", "allowlist"}} {
		var out, errb bytes.Buffer
		if rc := Run(argv, &out, &errb); rc != 0 {
			t.Fatalf("stateless command %v exited %d: %s", argv, rc, errb.String())
		}
	}
}

const (
	artRosterMarker232    = "232.002-T:TestGatePreReviewRegistersART01AndART02"
	routingChainMarker232 = "232.002-T:TestRoutingResolveEscalationChainUnavailableConfigAndCLIFlag"
)

func TestGatePreReviewRegistersART01AndART02(t *testing.T) {
	reg, err := art.Register(nil)
	if err != nil {
		t.Fatalf("%s: art.Register: %v", artRosterMarker232, err)
	}
	ids := map[string]bool{}
	for _, id := range reg.DetectorIDs() {
		ids[id] = true
	}
	if !ids["ART-01"] || !ids["ART-02"] {
		t.Fatalf("%s: art.Register must register ART-01 and ART-02, got %v", artRosterMarker232, reg.DetectorIDs())
	}

	var stdout, stderr bytes.Buffer
	if rc := runGatePreReview([]string{"--base", "HEAD", "--json"}, &stdout, &stderr); rc != 0 {
		t.Fatalf("%s: gate pre-review exited %d: %s", artRosterMarker232, rc, stderr.String())
	}
	var report map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("%s: invalid pre-review JSON: %v\n%s", artRosterMarker232, err, stdout.String())
	}
	seen := map[string]bool{}
	outcomes, _ := report["outcomes"].([]any)
	for _, o := range outcomes {
		if m, ok := o.(map[string]any); ok {
			if id, _ := m["detector_id"].(string); id != "" {
				seen[id] = true
			}
		}
	}
	if !seen["ART-01"] || !seen["ART-02"] {
		t.Fatalf("%s: pre-review outcomes must include ART-01 and ART-02, got %v", artRosterMarker232, seen)
	}
}

func TestGatePreReviewRegistersPAR01AndDOC01AndMergeRuntimeUnavailableClassifiesTokens(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if rc := runGatePreReview([]string{"--base", "HEAD", "--json"}, &stdout, &stderr); rc != 0 {
		t.Fatalf("gate pre-review exited %d: %s", rc, stderr.String())
	}
	var report map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid pre-review JSON: %v\n%s", err, stdout.String())
	}
	seen := map[string]bool{}
	outcomes, _ := report["outcomes"].([]any)
	for _, o := range outcomes {
		if m, ok := o.(map[string]any); ok {
			if id, _ := m["detector_id"].(string); id != "" {
				seen[id] = true
			}
		}
	}
	for _, want := range []string{"ART-01", "ART-02", "PAR-01", "DOC-01"} {
		if !seen[want] {
			t.Fatalf("pre-review outcomes must include %s, got %v", want, seen)
		}
	}

	mr := map[string]any{
		"routes": map[string]any{
			"architect": map[string]any{
				"tier":         "tier3",
				"model_family": "gpt-6.1-sol",
			},
		},
		"tier3": map[string]any{
			"model_family": "claude-sonnet-5.5",
		},
	}
	modelrouting.MergeRuntimeUnavailable(mr, []string{"architect", "claude-sonnet-5.5"})
	routes, _ := mr[modelrouting.KeyUnavailableRoutes].([]string)
	families, _ := mr[modelrouting.KeyUnavailableFamilies].([]string)
	if len(routes) != 1 || routes[0] != "architect" {
		t.Fatalf("unavailable_routes = %v, want [architect]", routes)
	}
	if len(families) != 1 || families[0] != "claude-sonnet-5.5" {
		t.Fatalf("unavailable_families = %v, want [claude-sonnet-5.5]", families)
	}

	// Reject option-like --base ref to prevent git flag injection.
	stdout.Reset()
	stderr.Reset()
	if rc := runGatePreReview([]string{"--base", "--output=/tmp/evil", "--json"}, &stdout, &stderr); rc != 2 {
		t.Fatalf("expected exit 2 for option-like --base, got %d", rc)
	}

	// Tier fallback family sharing a catalog route name must be added to both unavailable_routes and unavailable_families.
	mrFallback := map[string]any{
		"routes": map[string]any{
			"claude-opus-5": map[string]any{
				"tier": "tier3",
			},
		},
		"tier3": map[string]any{},
	}
	modelrouting.MergeRuntimeUnavailable(mrFallback, []string{"claude-opus-5"})
	fbRoutes, _ := mrFallback[modelrouting.KeyUnavailableRoutes].([]string)
	fbFamilies, _ := mrFallback[modelrouting.KeyUnavailableFamilies].([]string)
	if len(fbRoutes) != 1 || fbRoutes[0] != "claude-opus-5" {
		t.Fatalf("fallback ambiguous unavailable_routes = %v, want [claude-opus-5]", fbRoutes)
	}
	if len(fbFamilies) != 1 || fbFamilies[0] != "claude-opus-5" {
		t.Fatalf("fallback ambiguous unavailable_families = %v, want [claude-opus-5]", fbFamilies)
	}
}

const routingTiers232 = `  tier1:
    model: gpt-5.4-mini
    model_family: gpt-5.4-mini
    model_provider: openai
    reasoning_effort: low
  tier2:
    model: claude-sonnet-5
    model_family: claude-sonnet-5
    model_provider: anthropic
    reasoning_effort: medium
  tier3:
    model: claude-opus-5
    model_family: claude-opus-5
    model_provider: anthropic
    reasoning_effort: high
    context_tier: long_context
`

func routingWorkspace232(t *testing.T, yamlText string) string {
	t.Helper()
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte(yamlText), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func routingResolve232(t *testing.T, ws, site string, extra ...string) (int, map[string]any) {
	t.Helper()
	args := append([]string{"routing", "resolve", "--workspace", ws, "--site", site, "--kind", "escalation"}, extra...)
	args = append(args, "--json")
	var out, errBuf bytes.Buffer
	rc := Run(args, &out, &errBuf)
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("%s: routing resolve %v produced no JSON (rc=%d, stderr=%q): %v", routingChainMarker232, extra, rc, errBuf.String(), err)
	}
	return rc, doc
}

func routingFamily232(doc map[string]any) string {
	resolved, _ := doc["resolved"].(map[string]any)
	fam, _ := resolved["model_family"].(string)
	return fam
}

func routingDegraded232(doc map[string]any) []string {
	var out []string
	if items, ok := doc["degraded"].([]any); ok {
		for _, i := range items {
			if s, ok := i.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func requireRouting232(t *testing.T, ws string, wantRC int, wantFamily, wantDegraded string, extra ...string) {
	t.Helper()
	rc, doc := routingResolve232(t, ws, "stage", extra...)
	deg := routingDegraded232(doc)
	if rc != wantRC || doc["exit_code"] != float64(wantRC) {
		t.Fatalf("%s: args %v: want exit %d, got rc=%d doc=%v", routingChainMarker232, extra, wantRC, rc, doc)
	}
	if errs, _ := doc["errors"].([]any); len(errs) != 0 {
		t.Fatalf("%s: args %v: unexpected errors %v", routingChainMarker232, extra, errs)
	}
	if wantFamily != "" && routingFamily232(doc) != wantFamily {
		t.Fatalf("%s: args %v: want family %q, got %v", routingChainMarker232, extra, wantFamily, doc)
	}
	if wantDegraded == "" && len(deg) != 0 {
		t.Fatalf("%s: args %v: unexpected degraded %v", routingChainMarker232, extra, deg)
	}
	if wantDegraded != "" && (len(deg) != 1 || deg[0] != wantDegraded) {
		t.Fatalf("%s: args %v: want degraded %q, got %v", routingChainMarker232, extra, wantDegraded, deg)
	}
}

func TestRoutingResolveEscalationChainUnavailableConfigAndCLIFlag(t *testing.T) {
	const chain = `    escalation:
      chain:
        - model_family: gpt-6.1-sol
          model_provider: openai
          reasoning_effort: high
        - model_family: gemini-4-argon
          model_provider: google
          reasoning_effort: high
        - model_family: gpt-6.1-terra
          model_provider: openai
          reasoning_effort: medium
`
	withConfigDeny := routingWorkspace232(t, "schema_version: \"1.4.0\"\nmodel_routing:\n"+routingTiers232+"  stage:\n    model_family: claude-opus-5\n"+chain+"  unavailable_families:\n    - gpt-6.1-sol\n  unavailable_routes:\n    - architect-unused\n")
	runtimeOnly := routingWorkspace232(t, "schema_version: \"1.4.0\"\nmodel_routing:\n"+routingTiers232+"  stage:\n    model_family: claude-opus-5\n"+chain)

	// (a) the config-denied level is skipped without CONFIG_SCHEMA_INVALID.
	requireRouting232(t, withConfigDeny, 0, "gemini-4-argon", "")
	// (b) repeatable and comma-separated runtime flags merge after schema validation.
	requireRouting232(t, withConfigDeny, 0, "gpt-6.1-terra", "", "--unavailable", "gemini-4-argon")
	requireRouting232(t, withConfigDeny, 0, "gpt-6.1-terra", "", "--unavailable", "unrelated, gemini-4-argon")
	requireRouting232(t, runtimeOnly, 0, "gemini-4-argon", "", "--unavailable", "gpt-6.1-sol")
	requireRouting232(t, runtimeOnly, 0, "gpt-6.1-terra", "", "--unavailable", "gpt-6.1-sol", "--unavailable", "gemini-4-argon")
	requireRouting232(t, runtimeOnly, 0, "gpt-6.1-terra", "", "--unavailable", "gpt-6.1-sol,gemini-4-argon")
	// (c) every level unavailable is route-unavailable (exit 1).
	requireRouting232(t, runtimeOnly, 1, "", "ESCALATION_DEGRADED: route-unavailable", "--unavailable", "gpt-6.1-sol,gemini-4-argon", "--unavailable", "gpt-6.1-terra")
	requireRouting232(t, withConfigDeny, 1, "", "ESCALATION_DEGRADED: route-unavailable", "--unavailable", "gemini-4-argon,gpt-6.1-terra")

	// (d) chain-free routes are chain-exhausted immediately when their family is unavailable.
	nested := routingWorkspace232(t, "schema_version: \"1.3.0\"\nmodel_routing:\n"+routingTiers232+"  stage:\n    model_family: claude-opus-5\n    escalation:\n      model_family: gpt-6.1-sol\n      model_provider: openai\n      reasoning_effort: high\n")
	flat := routingWorkspace232(t, "schema_version: \"1.4.0\"\nmodel_routing:\n"+routingTiers232+"  stage:\n    model_family: claude-opus-5\n  escalation:\n    model_family: gpt-6.1-sol\n    model_provider: openai\n    reasoning_effort: high\n")
	tier3 := routingWorkspace232(t, "schema_version: \"1.3.0\"\nmodel_routing:\n"+routingTiers232+"  ship:\n    model_family: claude-sonnet-5\n")
	for name, ws := range map[string]string{"nested": nested, "legacy-flat": flat} {
		requireRouting232(t, ws, 0, "gpt-6.1-sol", "")
		rc, doc := routingResolve232(t, ws, "stage", "--unavailable", "gpt-6.1-sol")
		if deg := routingDegraded232(doc); rc != 1 || doc["exit_code"] != float64(1) || len(deg) != 1 || deg[0] != "ESCALATION_DEGRADED: chain-exhausted" {
			t.Fatalf("%s: chain-free %s route must be chain-exhausted with exit 1, got rc=%d doc=%v", routingChainMarker232, name, rc, doc)
		}
	}
	rc, doc := routingResolve232(t, tier3, "ship", "--unavailable", "claude-opus-5")
	if deg := routingDegraded232(doc); rc != 1 || len(deg) != 1 || deg[0] != "ESCALATION_DEGRADED: chain-exhausted" {
		t.Fatalf("%s: tier3 fallback must be chain-exhausted with exit 1, got rc=%d doc=%v", routingChainMarker232, rc, doc)
	}
}

func TestGatePreReviewUsageSynopsisAndDeclaredModelFamiliesCatalogFallback(t *testing.T) {
	const marker = "234.003-T:TestGatePreReviewUsageSynopsisAndDeclaredModelFamiliesCatalogFallback"

	if !strings.Contains(Usage, "gsd gate pre-review") {
		t.Fatalf("%s: Usage must document gsd gate pre-review", marker)
	}
	if !strings.Contains(GateUsage, "gsd gate pre-review --base <ref> [--json]") {
		t.Fatalf("%s: GateUsage must document gsd gate pre-review --base <ref> [--json]", marker)
	}

	mr := map[string]any{
		"orchestrator": map[string]any{},
		"routes": map[string]any{
			"fast_code": map[string]any{"tier": "tier2"},
		},
		"stage": map[string]any{
			"escalation": map[string]any{
				"chain": []any{
					map[string]any{"route": "fast_code"},
				},
			},
		},
	}
	modelrouting.MergeRuntimeUnavailable(mr, []string{"claude-sonnet-5", "gpt-5.4"})
	if routes, _ := mr[modelrouting.KeyUnavailableRoutes].([]string); len(routes) != 0 {
		t.Fatalf("%s: expected empty unavailable_routes for declared families, got %v", marker, routes)
	}
	fams, _ := mr[modelrouting.KeyUnavailableFamilies].([]string)
	if len(fams) != 2 || fams[0] != "claude-sonnet-5" || fams[1] != "gpt-5.4" {
		t.Fatalf("%s: expected unavailable_families [claude-sonnet-5 gpt-5.4], got %v", marker, fams)
	}

	tmpDir := t.TempDir()
	validPath := filepath.Join(tmpDir, "valid.json")
	if err := os.WriteFile(validPath, []byte(`{"ok":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	gotBytes, err := readBoundedPath(validPath)
	if err != nil || string(gotBytes) != `{"ok":true}` {
		t.Fatalf("%s: readBoundedPath(valid) = %q, %v", marker, string(gotBytes), err)
	}
	if err := os.Remove(validPath); err != nil {
		t.Fatalf("%s: os.Remove(validPath) failed (handle leaked): %v", marker, err)
	}

	oversizedPath := filepath.Join(tmpDir, "oversized.json")
	if err := os.WriteFile(oversizedPath, bytes.Repeat([]byte("a"), 2<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	overBytes, err := readBoundedPath(oversizedPath)
	if err != nil || len(overBytes) <= 1<<20 {
		t.Fatalf("%s: expected bounded oversized read (>1MiB, err=nil), got len=%d err=%v", marker, len(overBytes), err)
	}
	if err := os.Remove(oversizedPath); err != nil {
		t.Fatalf("%s: os.Remove(oversizedPath) failed (handle leaked): %v", marker, err)
	}
}

func TestVersionCommandUpdateCheck(t *testing.T) {
	const marker = "236.002-T:TestVersionCommandUpdateCheck"

	t.Run("newer release via resolver", func(t *testing.T) {
		t.Setenv("GSD_NO_UPDATE_CHECK", "")
		t.Setenv("GSD_RELEASE_URL", "")
		orig := resolveVersionReleaseTagFunc
		defer func() { resolveVersionReleaseTagFunc = orig }()
		resolveVersionReleaseTagFunc = func(ctx context.Context, baseURL string) (string, string, error) {
			return "v99.0.0", "", nil
		}

		var out, errBuf bytes.Buffer
		rc := Run([]string{"version"}, &out, &errBuf)
		if rc != 0 {
			t.Fatalf("%s: expected exit 0, got %d (stderr=%s)", marker, rc, errBuf.String())
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 2 || lines[0] != version.Version || lines[1] != "Update available: v99.0.0 (run 'gsd update' to upgrade)" {
			t.Fatalf("%s: unexpected output lines=%q", marker, lines)
		}
	})

	t.Run("newer release via httptest release-url", func(t *testing.T) {
		t.Setenv("GSD_NO_UPDATE_CHECK", "")
		t.Setenv("GSD_RELEASE_URL", "")
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/releases/latest" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"tag_name":"v99.1.0"}`))
		}))
		defer srv.Close()

		var out, errBuf bytes.Buffer
		rc := Run([]string{"version", "--release-url", srv.URL}, &out, &errBuf)
		if rc != 0 {
			t.Fatalf("%s: expected exit 0, got %d (stderr=%s)", marker, rc, errBuf.String())
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != 2 || lines[0] != version.Version || lines[1] != "Update available: v99.1.0 (run 'gsd update' to upgrade)" {
			t.Fatalf("%s: unexpected httptest output lines=%q", marker, lines)
		}
	})

	t.Run("current and older release", func(t *testing.T) {
		for _, tag := range []string{"v" + version.Version, "v1.5.0"} {
			t.Run(tag, func(t *testing.T) {
				t.Setenv("GSD_NO_UPDATE_CHECK", "")
				t.Setenv("GSD_RELEASE_URL", "")
				orig := resolveVersionReleaseTagFunc
				defer func() { resolveVersionReleaseTagFunc = orig }()
				resolveVersionReleaseTagFunc = func(ctx context.Context, baseURL string) (string, string, error) {
					return tag, "", nil
				}

				var out, errBuf bytes.Buffer
				rc := Run([]string{"version"}, &out, &errBuf)
				if rc != 0 {
					t.Fatalf("%s: expected exit 0, got %d", marker, rc)
				}
				lines := strings.Split(strings.TrimSpace(out.String()), "\n")
				wantLine2 := "You are on the current stable version (v" + version.Version + ")."
				if len(lines) != 2 || lines[0] != version.Version || lines[1] != wantLine2 {
					t.Fatalf("%s: unexpected output for %s: lines=%q", marker, tag, lines)
				}
			})
		}
	})

	t.Run("no-update-check flag and env guards", func(t *testing.T) {
		orig := resolveVersionReleaseTagFunc
		defer func() { resolveVersionReleaseTagFunc = orig }()
		called := false
		resolveVersionReleaseTagFunc = func(ctx context.Context, baseURL string) (string, string, error) {
			called = true
			return "v99.0.0", "", nil
		}

		t.Setenv("GSD_NO_UPDATE_CHECK", "")
		called = false
		var out, errBuf bytes.Buffer
		rc := Run([]string{"version", "--no-update-check"}, &out, &errBuf)
		if rc != 0 || called || strings.TrimSpace(out.String()) != version.Version {
			t.Fatalf("%s: --no-update-check failed: rc=%d called=%v out=%q", marker, rc, called, out.String())
		}

		for _, val := range []string{"1", "true", "TRUE", "yes"} {
			t.Setenv("GSD_NO_UPDATE_CHECK", val)
			called = false
			out.Reset()
			errBuf.Reset()
			rc = Run([]string{"version"}, &out, &errBuf)
			if rc != 0 || called || strings.TrimSpace(out.String()) != version.Version {
				t.Fatalf("%s: GSD_NO_UPDATE_CHECK=%q failed: rc=%d called=%v out=%q", marker, val, rc, called, out.String())
			}
		}
	})

	t.Run("offline error fallback", func(t *testing.T) {
		t.Setenv("GSD_NO_UPDATE_CHECK", "")
		t.Setenv("GSD_RELEASE_URL", "")
		orig := resolveVersionReleaseTagFunc
		defer func() { resolveVersionReleaseTagFunc = orig }()
		resolveVersionReleaseTagFunc = func(ctx context.Context, baseURL string) (string, string, error) {
			return "", "", errors.New("network unreachable")
		}

		var out, errBuf bytes.Buffer
		rc := Run([]string{"version"}, &out, &errBuf)
		if rc != 0 || errBuf.Len() != 0 || strings.TrimSpace(out.String()) != version.Version {
			t.Fatalf("%s: offline fallback failed: rc=%d stderr=%q out=%q", marker, rc, errBuf.String(), out.String())
		}
	})

	t.Run("unsafe GSD_RELEASE_URL skips check cleanly", func(t *testing.T) {
		t.Setenv("GSD_NO_UPDATE_CHECK", "")
		orig := resolveVersionReleaseTagFunc
		defer func() { resolveVersionReleaseTagFunc = orig }()
		called := false
		resolveVersionReleaseTagFunc = func(ctx context.Context, baseURL string) (string, string, error) {
			called = true
			return "v99.0.0", "", nil
		}
		for _, badEnv := range []string{"http://169.254.169.254/latest", "ftp://example.com", "https://user:pass@example.com", "https://example.com?", "http://127.0.0.1:8080#"} {
			t.Setenv("GSD_RELEASE_URL", badEnv)
			called = false
			var out, errBuf bytes.Buffer
			rc := Run([]string{"version"}, &out, &errBuf)
			if rc != 0 || called || errBuf.Len() != 0 || strings.TrimSpace(out.String()) != version.Version {
				t.Fatalf("%s: unsafe GSD_RELEASE_URL=%q failed: rc=%d called=%v stderr=%q out=%q", marker, badEnv, rc, called, errBuf.String(), out.String())
			}
		}
	})

	t.Run("invalid flags exit 2", func(t *testing.T) {
		cases := [][]string{
			{"version", "--bad-flag"},
			{"version", "extra-arg"},
			{"version", "--release-url="},
			{"version", "--release-url"},
			{"version", "--release-url", "--foo"},
			{"version", "--release-url", "not-a-url"},
			{"version", "--release-url", "ftp://example.com"},
			{"version", "--release-url", "http://169.254.169.254/latest"},
			{"version", "--release-url", "https://user:pass@example.com"},
			{"version", "--release-url", "https://example.com?q=1"},
			{"version", "--release-url", "https://example.com?"},
			{"version", "--release-url", "http://127.0.0.1:8080#"},
			{"version", "--release-url", "https://a.example", "--release-url", "https://b.example"},
		}
		for _, args := range cases {
			var out, errBuf bytes.Buffer
			rc := Run(args, &out, &errBuf)
			if rc != 2 || errBuf.Len() == 0 {
				t.Fatalf("%s: expected exit 2 with stderr for %v, got rc=%d stderr=%q", marker, args, rc, errBuf.String())
			}
		}
	})

	t.Run("release workflow disables update check", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "release.yml"))
		if err != nil {
			t.Fatalf("%s: read release.yml: %v", marker, err)
		}
		if !strings.Contains(string(raw), "go run ./cmd/gsd version --no-update-check") {
			t.Fatalf("%s: release.yml must invoke 'go run ./cmd/gsd version --no-update-check'", marker)
		}
	})
}

func TestGateCheckAndLineEndingsCLI_OptionalBaseStrictDiscoveryAndInvalidBase(t *testing.T) {
	const marker = "237.011-T:TestGateCheckAndLineEndingsCLI_OptionalBaseStrictDiscoveryAndInvalidBase"

	initCLIGitRepo := func(t *testing.T, withGateCheck bool) string {
		t.Helper()
		ws := t.TempDir()
		run := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		run("init", "-b", "main")
		run("config", "user.name", "Test")
		run("config", "user.email", "test@example.com")
		if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
			t.Fatal(err)
		}
		cfgBody := "schema_version: \"1.3.0\"\n"
		if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte(cfgBody), 0o644); err != nil {
			t.Fatal(err)
		}
		gatesBody := "attempt_ceiling: 3\nchecks: []\n"
		if withGateCheck {
			gatesBody = "attempt_ceiling: 3\nchecks:\n  - name: go-test\n    check_type: test\n    command: \"go test ./...\"\n    required: true\n"
		}
		if err := os.WriteFile(filepath.Join(ws, ".gsd", "gates.yaml"), []byte(gatesBody), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, "base.go"), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("add", ".")
		run("commit", "-m", "init")
		return ws
	}

	t.Run("gate check optional no-base mode discovers staged, untracked, and space/unicode files and aborts before subprocess", func(t *testing.T) {
		ws := initCLIGitRepo(t, true)
		run := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		spaceFile := "sub dir/café file.go"
		if err := os.MkdirAll(filepath.Join(ws, "sub dir"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, filepath.FromSlash(spaceFile)), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("add", spaceFile)

		origSub := gates.RunSubprocessGateFunc
		t.Cleanup(func() { gates.RunSubprocessGateFunc = origSub })
		subCalls := 0
		gates.RunSubprocessGateFunc = func([]string, string, time.Duration) (int, string, string, bool, error) {
			subCalls++
			return 0, "ok\tpkg\t0.1s\nPASS\n", "", false, nil
		}

		var out, errBuf bytes.Buffer
		rc := Run([]string{"gate", "check", "--workspace", ws, "--json"}, &out, &errBuf)
		if rc != 0 || subCalls != 1 {
			t.Fatalf("%s: clean no-base gate check rc=%d subCalls=%d out=%s err=%s", marker, rc, subCalls, out.String(), errBuf.String())
		}

		// Untracked file with CRLF causes gate check (no --base) to fail with exit 1 and 0 subprocess calls.
		if err := os.WriteFile(filepath.Join(ws, "untracked_bad.go"), []byte("package main\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		subCalls = 0
		out.Reset()
		errBuf.Reset()
		rc = Run([]string{"gate", "check", "--workspace", ws, "--json"}, &out, &errBuf)
		if rc != 1 || subCalls != 0 || !strings.Contains(out.String(), "LINE_ENDING_PREFLIGHT_FAILED") {
			t.Fatalf("%s: dirty no-base gate check rc=%d subCalls=%d out=%s err=%s", marker, rc, subCalls, out.String(), errBuf.String())
		}
	})

	t.Run("gate check and line-endings --base <ref> modes and fail-closed invalid bases", func(t *testing.T) {
		ws := initCLIGitRepo(t, true)
		run := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = ws
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		if err := os.WriteFile(filepath.Join(ws, "second.go"), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("add", "second.go")
		run("commit", "-m", "second")

		origSub := gates.RunSubprocessGateFunc
		t.Cleanup(func() { gates.RunSubprocessGateFunc = origSub })
		gates.RunSubprocessGateFunc = func([]string, string, time.Duration) (int, string, string, bool, error) {
			return 0, "ok\tpkg\t0.1s\nPASS\n", "", false, nil
		}

		for _, ref := range []string{"HEAD~1", "HEAD^", "main~1", "HEAD"} {
			var out, errBuf bytes.Buffer
			if rc := Run([]string{"gate", "check", "--workspace", ws, "--base", ref, "--json"}, &out, &errBuf); rc != 0 {
				t.Fatalf("%s: gate check --base %q rc=%d out=%s err=%s", marker, ref, rc, out.String(), errBuf.String())
			}
			out.Reset()
			errBuf.Reset()
			if rc := Run([]string{"gate", "line-endings", "--workspace", ws, "--base", ref, "--json"}, &out, &errBuf); rc != 0 {
				t.Fatalf("%s: gate line-endings --base %q rc=%d out=%s err=%s", marker, ref, rc, out.String(), errBuf.String())
			}
		}

		// Dirty file against HEAD~1 fails line-endings --base HEAD~1 with exit 1.
		if err := os.WriteFile(filepath.Join(ws, "second.go"), []byte("package main\r\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errBuf bytes.Buffer
		if rc := Run([]string{"gate", "line-endings", "--workspace", ws, "--base=HEAD~1", "--json"}, &out, &errBuf); rc != 1 {
			t.Fatalf("%s: dirty line-endings --base=HEAD~1 rc=%d, want 1 (out=%s err=%s)", marker, rc, out.String(), errBuf.String())
		}

		// Invalid, empty, duplicate, and unknown --base refs exit 2 on both commands (even when len(cfg.Checks) == 0).
		emptyCfgWS := initCLIGitRepo(t, false)
		for _, targetWS := range []string{ws, emptyCfgWS} {
			for _, badArgs := range [][]string{
				{"gate", "check", "--workspace", targetWS, "--base", ""},
				{"gate", "check", "--workspace", targetWS, "--base="},
				{"gate", "check", "--workspace", targetWS, "--base", "HEAD", "--base", "HEAD~1"},
				{"gate", "check", "--workspace", targetWS, "--base", "--upload-pack=evil"},
				{"gate", "check", "--workspace", targetWS, "--base", "main:evil"},
				{"gate", "check", "--workspace", targetWS, "--base", "nonexistent-ref-deadbeef"},
				{"gate", "line-endings", "--workspace", targetWS, "--base", ""},
				{"gate", "line-endings", "--workspace", targetWS, "--base="},
				{"gate", "line-endings", "--workspace", targetWS, "--base", "HEAD", "--base", "HEAD~1"},
				{"gate", "line-endings", "--workspace", targetWS, "--base", "--upload-pack=evil"},
				{"gate", "line-endings", "--workspace", targetWS, "--base", "main:evil"},
				{"gate", "line-endings", "--workspace", targetWS, "--base", "nonexistent-ref-deadbeef"},
				{"gate", "line-endings", "--workspace", targetWS, "--base", "HEAD", "--path", ""},
				{"gate", "line-endings", "--workspace", targetWS, "--base", "HEAD", "--path", "../docs"},
				{"gate", "line-endings", "--workspace", targetWS, "--base", "HEAD", "--path", filepath.Join(targetWS, "base.go")},
			} {
				out.Reset()
				errBuf.Reset()
				if rc := Run(badArgs, &out, &errBuf); rc != 2 {
					t.Fatalf("%s: %v expected exit 2, got %d (out=%s err=%s)", marker, badArgs, rc, out.String(), errBuf.String())
				}
			}
		}
	})
}
