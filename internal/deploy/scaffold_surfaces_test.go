package deploy

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

func TestScaffoldWorkspaceSurfacesCreatesRunnableFiles(t *testing.T) {
	const marker = "244.010-T:TestScaffoldWorkspaceSurfacesCreatesRunnableFiles"
	ws := t.TempDir()
	err := ScaffoldWorkspaceSurfaces(context.Background(), ws, version.Home(), InstallOptions{
		Register: "workspace",
	}, []string{"agent-engram", "kbdb"})
	if err != nil {
		t.Fatalf("%s: scaffold err=%v", marker, err)
	}
	for _, rel := range []string{".env.local", "start.ps1", "start.sh", ".mcp.json"} {
		info, err := os.Lstat(filepath.Join(ws, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("%s: missing %s: %v", marker, rel, err)
		}
		if runtime.GOOS != "windows" && rel == ".env.local" && info.Mode().Perm() != 0o600 {
			t.Fatalf("%s: .env.local mode=%o", marker, info.Mode().Perm())
		}
		if runtime.GOOS != "windows" && rel == "start.sh" && info.Mode().Perm() != 0o755 {
			t.Fatalf("%s: start.sh mode=%o", marker, info.Mode().Perm())
		}
	}
	envRaw, err := os.ReadFile(filepath.Join(ws, ".env.local"))
	if err != nil || !strings.Contains(string(envRaw), "KBDB_EMBED_MODEL_DIR="+filepath.Join(ws, ".kbdb", "models", "all-MiniLM-L6-v2")) {
		t.Fatalf("%s: env kbdb block=%q err=%v", marker, envRaw, err)
	}
	ps1, err := os.ReadFile(filepath.Join(ws, "start.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	sh, err := os.ReadFile(filepath.Join(ws, "start.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{"start.ps1": ps1, "start.sh": sh} {
		if bytesContain(raw, '\r') {
			t.Fatalf("%s: %s contains CR", marker, name)
		}
		if strings.Contains(string(raw), "{{") || !strings.Contains(string(raw), "engram") || !strings.Contains(string(raw), "kbdb") {
			t.Fatalf("%s: %s not rendered with selected sidecars", marker, name)
		}
	}
	var mcp struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	mcpRaw, err := os.ReadFile(filepath.Join(ws, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(mcpRaw, &mcp); err != nil {
		t.Fatal(err)
	}
	for _, server := range []string{"gsd", "engram", "kbdb"} {
		if _, ok := mcp.MCPServers[server]; !ok {
			t.Fatalf("%s: missing mcpServers.%s", marker, server)
		}
	}
	if _, ok := mcp.MCPServers["backlogit"]; ok {
		t.Fatalf("%s: backlogit MCP must not be added", marker)
	}
	for _, rel := range UniversalBootstrapFiles {
		if _, err := os.Lstat(filepath.Join(ws, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("%s: missing bootstrap %s: %v", marker, rel, err)
		}
	}
}

func TestCheckpointCatalogPinningAndSchemaContinuity(t *testing.T) {
	expected := []string{
		".gsd/schemas/checkpoints/autoharness-checkpoint-legacy/1.0.0.schema.json",
		".gsd/schemas/checkpoints/checkpoint-amendment/1.0.0.schema.json",
		".gsd/schemas/checkpoints/checkpoint-amendment/1.1.0.schema.json",
		".gsd/schemas/checkpoints/checkpoint-disposition/1.0.0.schema.json",
		".gsd/schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json",
		".gsd/schemas/checkpoints/gsd-checkpoint/0.0.0.schema.json",
		".gsd/schemas/checkpoints/gsd-checkpoint/1.0.0.schema.json",
	}
	assertPinned := func(t *testing.T, workspace string) {
		t.Helper()
		for _, rel := range expected {
			raw, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("missing pinned schema %s: %v", rel, err)
			}
			var doc any
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatalf("invalid pinned schema %s: %v", rel, err)
			}
		}
	}

	t.Run("install", func(t *testing.T) {
		ws := t.TempDir()
		if err := ScaffoldWorkspaceSurfaces(context.Background(), ws, version.Home(), InstallOptions{Register: "none"}, nil); err != nil {
			t.Fatal(err)
		}
		assertPinned(t, ws)
	})

	t.Run("additive-update", func(t *testing.T) {
		ws := t.TempDir()
		legacyRel := ".gsd/schemas/checkpoints/gsd-checkpoint/0.0.0.schema.json"
		legacyPath := filepath.Join(ws, filepath.FromSlash(legacyRel))
		if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
			t.Fatal(err)
		}
		legacy := []byte("{\"historical\":true}\n")
		if err := os.WriteFile(legacyPath, legacy, 0o644); err != nil {
			t.Fatal(err)
		}
		paths, err := PinCheckpointSchemas(ws, version.Home())
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != len(expected) {
			t.Fatalf("pinned paths=%v", paths)
		}
		assertPinned(t, ws)
		after, err := os.ReadFile(legacyPath)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(after, legacy) {
			t.Fatal("pre-existing schema was overwritten")
		}

		source, _, _, _, _, _, _ := buildPrebuiltReleaseFixture(t, version.Version)
		_, code := RunUpdate(UpdateOptions{
			Workspace: ws,
			TargetDir: filepath.Join(ws, ".bin"),
			SourceDir: source,
			Register:  "none",
		}, io.Discard, io.Discard)
		if code != 0 {
			t.Fatalf("RunUpdate code=%d", code)
		}
		assertPinned(t, ws)
		after, err = os.ReadFile(legacyPath)
		if err != nil || !bytes.Equal(after, legacy) {
			t.Fatalf("update did not preserve legacy schema: err=%v raw=%q", err, after)
		}
	})

	t.Run("symlink-escape", func(t *testing.T) {
		ws := t.TempDir()
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(ws, ".gsd", "schemas")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := PinCheckpointSchemas(ws, version.Home()); err == nil {
			t.Fatal("symlinked checkpoint schema target was accepted")
		}
	})
}

func bytesContain(raw []byte, want byte) bool {
	for _, b := range raw {
		if b == want {
			return true
		}
	}
	return false
}

func TestScaffoldWorkspaceSurfacesPreservesCustomState(t *testing.T) {
	ws := t.TempDir()
	opts := InstallOptions{Register: "workspace"}
	selected := []string{"agent-engram", "backlogit", "kbdb"}
	if err := ScaffoldWorkspaceSurfaces(context.Background(), ws, version.Home(), opts, selected); err != nil {
		t.Fatal(err)
	}
	envPath := filepath.Join(ws, ".env.local")
	_ = os.WriteFile(envPath, []byte("CUSTOM=keep\n"), 0o600)

	mcpPath := filepath.Join(ws, ".mcp.json")
	var root map[string]any
	mcpRaw, _ := os.ReadFile(mcpPath)
	_ = json.Unmarshal(mcpRaw, &root)
	servers := root["mcpServers"].(map[string]any)
	servers["engram"] = map[string]any{"command": "custom-engram"}
	servers["user-server"] = map[string]any{"command": "keep"}
	customMCP, _ := json.MarshalIndent(root, "", "  ")
	_ = os.WriteFile(mcpPath, append(customMCP, '\n'), 0o644)

	startPath := filepath.Join(ws, "start.ps1")
	startRaw, _ := os.ReadFile(startPath)
	customTail := "\n# ── Custom ─\n# KEEP-CUSTOM-TAIL\n"
	_ = os.WriteFile(startPath, append(startRaw, []byte(customTail)...), 0o644)

	opts.Force = true
	if err := ScaffoldWorkspaceSurfaces(context.Background(), ws, version.Home(), opts, selected); err != nil {
		t.Fatal(err)
	}
	if envRaw, _ := os.ReadFile(envPath); string(envRaw) != "CUSTOM=keep\n" {
		t.Fatalf(".env.local was overwritten: %q", envRaw)
	}
	startRaw, _ = os.ReadFile(startPath)
	if !strings.Contains(string(startRaw), "# KEEP-CUSTOM-TAIL") {
		t.Fatal("custom start.ps1 tail was not preserved")
	}
	_ = json.Unmarshal(func() []byte {
		raw, _ := os.ReadFile(mcpPath)
		return raw
	}(), &root)
	servers = root["mcpServers"].(map[string]any)
	engram := servers["engram"].(map[string]any)
	if engram["command"] != "./.bin/"+func() string {
		if runtime.GOOS == "windows" {
			return "engram.exe"
		}
		return "engram"
	}() {
		t.Fatalf("force did not refresh managed engram server: %v", engram)
	}
	if _, ok := servers["user-server"]; !ok {
		t.Fatal("unrelated MCP server was removed")
	}
}

func TestScaffoldWorkspaceSurfacesRejectsUnsafeInputs(t *testing.T) {
	if err := rejectScaffoldControl("bad\nname", "PROJECT_NAME"); err == nil {
		t.Fatal("control character was accepted")
	}
	ws := t.TempDir()
	config := filepath.Join(ws, ".gsd", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(config), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(config, []byte("ai_tools:\n  copilot_cli:\n    exe_path: 'bad$exe'\n"), 0o644)
	if err := ScaffoldWorkspaceSurfaces(context.Background(), ws, version.Home(), InstallOptions{}, nil); err == nil || !strings.Contains(err.Error(), "unsafe shell") {
		t.Fatalf("unsafe copilot exe error=%v", err)
	}

	malformed := t.TempDir()
	_ = os.WriteFile(filepath.Join(malformed, ".mcp.json"), []byte("{bad"), 0o644)
	if err := ScaffoldWorkspaceSurfaces(context.Background(), malformed, version.Home(), InstallOptions{}, nil); err == nil || !strings.Contains(err.Error(), "malformed .mcp.json") {
		t.Fatalf("malformed mcp error=%v", err)
	}

	linked := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside.env")
	_ = os.WriteFile(outside, []byte("secret"), 0o600)
	if err := os.Symlink(outside, filepath.Join(linked, ".env.local")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := ScaffoldWorkspaceSurfaces(context.Background(), linked, version.Home(), InstallOptions{}, nil); err == nil {
		t.Fatal("symlinked .env.local was accepted")
	}
}

func TestScaffoldWorkspaceSurfacesQuotesCopilotConfig(t *testing.T) {
	ws := t.TempDir()
	config := filepath.Join(ws, ".gsd", "config.yaml")
	_ = os.MkdirAll(filepath.Dir(config), 0o755)
	_ = os.WriteFile(config, []byte("ai_tools:\n  copilot_cli:\n    exe_path: copilot-local\n    args:\n      - --label=a'b\n"), 0o644)
	if err := ScaffoldWorkspaceSurfaces(context.Background(), ws, version.Home(), InstallOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	ps1, _ := os.ReadFile(filepath.Join(ws, "start.ps1"))
	sh, _ := os.ReadFile(filepath.Join(ws, "start.sh"))
	if !strings.Contains(string(ps1), "'--label=a''b'") || !strings.Contains(string(sh), `'--label=a'\''b'`) {
		t.Fatalf("copilot args not shell-escaped:\nPS=%s\nSH=%s", ps1, sh)
	}
}

func TestScaffoldMCPConfigPreservesPrivateModeAndBackupMode(t *testing.T) {
	ws := t.TempDir()
	opts := InstallOptions{Register: "none"}
	mcpPath := filepath.Join(ws, ".mcp.json")
	original := []byte("{\n  \"mcpServers\": {\n    \"custom\": {\n      \"command\": \"keep\"\n    }\n  }\n}\n")
	if err := os.WriteFile(mcpPath, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(mcpPath, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := scaffoldMCPConfig(ws, opts, []string{"agent-engram"}); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(mcpPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("merged .mcp.json mode=%o, want 0600", info.Mode().Perm())
		}
		if err := os.Chmod(mcpPath, 0o640); err != nil {
			t.Fatal(err)
		}
	}

	opts.Force = true
	if err := scaffoldMCPConfig(ws, opts, []string{"agent-engram", "kbdb"}); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(ws, ".gsd", "backups", "*", ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("force MCP merge did not create a backup")
	}
	backup := matches[len(matches)-1]
	if runtime.GOOS != "windows" {
		info, err := os.Stat(backup)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("MCP backup mode=%o, want 0600", info.Mode().Perm())
		}
		info, err = os.Stat(mcpPath)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Fatalf("forced .mcp.json mode=%o, want 0640", info.Mode().Perm())
		}
		backupDir := filepath.Dir(backup)
		info, err = os.Stat(backupDir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("backup directory mode=%o, want 0700", info.Mode().Perm())
		}
	}
}
