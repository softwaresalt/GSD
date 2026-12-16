package verifyworkspace

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestMCPJsonKBDBDirectReadOnlyPosture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(repoRootRel, ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "graphtor-mcp-shim.cjs") {
		t.Fatal(".mcp.json must not reference scripts/graphtor-mcp-shim.cjs")
	}
	if _, err := os.Stat(filepath.Join(repoRootRel, "scripts", "graphtor-mcp-shim.cjs")); !os.IsNotExist(err) {
		t.Fatalf("scripts/graphtor-mcp-shim.cjs must be removed, stat err = %v", err)
	}
	var doc struct {
		MCPServers map[string]map[string]any `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	kbdb, ok := doc.MCPServers["kbdb"]
	if !ok {
		config, err := os.ReadFile(filepath.Join(repoRootRel, ".gsd", "config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		var active struct {
			CapabilityPacks []string `yaml:"capability_packs"`
		}
		if err := yaml.Unmarshal(config, &active); err != nil {
			t.Fatal(err)
		}
		for _, pack := range active.CapabilityPacks {
			if pack == "kbdb" {
				t.Fatal("enabled KBDB pack has no MCP server")
			}
		}
		return
	}
	if _, legacy := doc.MCPServers["graphtor-docs"]; legacy {
		t.Error("legacy graphtor-docs MCP server must not remain")
	}
	cmdStr, _ := kbdb["command"].(string)
	cmdNorm := strings.ReplaceAll(cmdStr, `\`, "/")
	direct := cmdNorm == "kbdb" || cmdNorm == "./.bin/kbdb.exe"
	directArgs := reflect.DeepEqual(kbdb["args"], []any{"serve", "--read-only"})
	shimArgs := reflect.DeepEqual(kbdb["args"], []any{
		".copilot/kbdb-mcp-shim.cjs",
		"./.bin/kbdb.exe",
		"serve",
		"--read-only",
	})
	shim := cmdNorm == "./.bin/bun.exe" && shimArgs
	if (!direct || !directArgs) && !shim {
		t.Errorf("command and args = %v %v, want local KBDB direct or Bun shim posture", kbdb["command"], kbdb["args"])
	}
	if shim {
		info, err := os.Lstat(filepath.Join(repoRootRel, ".copilot", "kbdb-mcp-shim.cjs"))
		if err != nil {
			t.Fatalf("KBDB shim is not a workspace-local regular file: %v", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			t.Fatal("KBDB shim must not be a symlink")
		}
		if !info.Mode().IsRegular() {
			t.Fatal("KBDB shim must be a regular file")
		}
	}
	if kbdb["x-kbdb-managed"] != true {
		t.Errorf("x-kbdb-managed = %v, want true", kbdb["x-kbdb-managed"])
	}
	if !reflect.DeepEqual(kbdb["tools"], []any{"*"}) {
		t.Errorf("tools = %v, want [*]", kbdb["tools"])
	}
}

func TestMCPJsonKBDBReadOnlyShimPosture(t *testing.T) {
	TestMCPJsonKBDBDirectReadOnlyPosture(t)
}

func convertShell(t *testing.T) string {
	t.Helper()
	candidates := []string{"pwsh", "powershell"}
	if runtime.GOOS == "windows" {
		candidates = []string{"powershell", "pwsh"}
	}
	for _, c := range candidates {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	t.Skip("neither powershell nor pwsh is available")
	return ""
}

func runConvert(t *testing.T, shell, ws string) (string, error) {
	t.Helper()
	script, err := filepath.Abs(filepath.Join(repoRootRel, "scripts", "convert-to-kbdb.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-WorkspacePath", ws)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// linkDir creates a directory junction (Windows) or symlink pointing at target.
func linkDir(t *testing.T, link, target string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Skipf("cannot create junction: %v: %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
}

func TestConvertToKBDBScriptContainmentAndConversions(t *testing.T) {
	shell := convertShell(t)

	t.Run("gitignore_anchored_rewrites", func(t *testing.T) {
		ws := t.TempDir()
		writeTestFile(t, filepath.Join(ws, ".gitignore"), "/.graphtor/\n.graphtor/\n/.graphtor\n.graphtor\n!/.graphtor/keep\n.graphtor-keep\n")
		if out, err := runConvert(t, shell, ws); err != nil {
			t.Fatalf("convert failed: %v\n%s", err, out)
		}
		want := "/.kbdb/\n.kbdb/\n/.kbdb\n.kbdb\n!/.kbdb/keep\n.graphtor-keep\n"
		if got := strings.ReplaceAll(readTestFile(t, filepath.Join(ws, ".gitignore")), "\r\n", "\n"); got != want {
			t.Fatalf(".gitignore = %q, want %q", got, want)
		}
	})

	t.Run("dual_executable_pairs", func(t *testing.T) {
		ws := t.TempDir()
		pairs := []string{
			filepath.Join(".graphtor", "bin"),
			"",
			filepath.Join("target", "release"),
			filepath.Join("target", "debug"),
		}
		for _, dir := range pairs {
			writeTestFile(t, filepath.Join(ws, dir, "graphtor-docs.exe"), "exe")
			writeTestFile(t, filepath.Join(ws, dir, "graphtor-docs"), "bin")
		}
		if out, err := runConvert(t, shell, ws); err != nil {
			t.Fatalf("convert failed: %v\n%s", err, out)
		}
		for i, dir := range pairs {
			if i == 0 {
				dir = filepath.Join(".kbdb", "bin")
			}
			for _, name := range []string{"kbdb.exe", "kbdb"} {
				if !exists(filepath.Join(ws, dir, name)) {
					t.Errorf("%s missing after conversion", filepath.Join(dir, name))
				}
			}
			for _, name := range []string{"graphtor-docs.exe", "graphtor-docs"} {
				if exists(filepath.Join(ws, dir, name)) {
					t.Errorf("%s still present after conversion", filepath.Join(dir, name))
				}
			}
		}
	})

	t.Run("mcp_read_only_and_root_command", func(t *testing.T) {
		ws := t.TempDir()
		writeTestFile(t, filepath.Join(ws, ".mcp.json"), `{
  "mcpServers": {
    "graphtor-docs": {
      "type": "stdio",
      "command": "bun",
      "args": ["scripts\\graphtor-mcp-shim.cjs", "graphtor-docs", "serve"],
      "x-graphtor-managed": true,
      "tools": ["*"]
    }
  }
}
`)
		writeTestFile(t, filepath.Join(ws, ".vscode", "mcp.json"), `{
  "servers": {
    "kbdb": { "command": "bun", "env": { "BUN_RUNTIME_TRANSPILER_CACHE_PATH": "0" }, "args": ["--no-install", "scripts/graphtor-mcp-shim.cjs", "./.graphtor/[bin]/graphtor-docs", "serve"], "x-kbdb-managed": true },
    "other": { "command": "./graphtor-docs", "args": ["serve"] }
  }
}
`)
		if out, err := runConvert(t, shell, ws); err != nil {
			t.Fatalf("convert failed: %v\n%s", err, out)
		}

		var root struct {
			MCPServers map[string]map[string]any `json:"mcpServers"`
		}
		if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(ws, ".mcp.json"))), &root); err != nil {
			t.Fatal(err)
		}
		srv := root.MCPServers["kbdb"]
		if srv == nil {
			t.Fatalf("kbdb server missing: %v", root.MCPServers)
		}
		wantArgs := []any{"serve", "--read-only"}
		if srv["command"] != "kbdb" || !reflect.DeepEqual(srv["args"], wantArgs) || srv["x-kbdb-managed"] != true {
			t.Errorf("converted server = %v", srv)
		}

		var vs struct {
			Servers map[string]map[string]any `json:"servers"`
		}
		if err := json.Unmarshal([]byte(readTestFile(t, filepath.Join(ws, ".vscode", "mcp.json"))), &vs); err != nil {
			t.Fatal(err)
		}
		if got := vs.Servers["kbdb"]["command"]; got != "./.kbdb/[bin]/kbdb" {
			t.Errorf("kbdb command = %v, want ./.kbdb/[bin]/kbdb", got)
		}
		if !reflect.DeepEqual(vs.Servers["kbdb"]["args"], []any{"serve", "--read-only"}) {
			t.Errorf("kbdb args = %v", vs.Servers["kbdb"]["args"])
		}
		if got := vs.Servers["other"]["command"]; got != "./kbdb" {
			t.Errorf("other command = %v, want ./kbdb", got)
		}

		before := readTestFile(t, filepath.Join(ws, ".mcp.json"))
		if out, err := runConvert(t, shell, ws); err != nil {
			t.Fatalf("second convert failed: %v\n%s", err, out)
		}
		if after := readTestFile(t, filepath.Join(ws, ".mcp.json")); after != before {
			t.Errorf("conversion is not idempotent:\n%s\n---\n%s", before, after)
		}
	})

	containment := []struct {
		name  string
		setup func(ws, outside string)
		check func(outside string)
	}{
		{
			name: "vscode_ancestor_link",
			setup: func(ws, outside string) {
				writeTestFile(t, filepath.Join(outside, "mcp.json"), `{"servers":{"graphtor-docs":{"command":"graphtor-docs"}}}`)
				linkDir(t, filepath.Join(ws, ".vscode"), outside)
			},
			check: func(outside string) {
				if got := readTestFile(t, filepath.Join(outside, "mcp.json")); !strings.Contains(got, "graphtor-docs") || strings.Contains(got, "kbdb") {
					t.Errorf("outside mcp.json was modified: %s", got)
				}
			},
		},
		{
			name: "target_release_ancestor_link",
			setup: func(ws, outside string) {
				writeTestFile(t, filepath.Join(outside, "graphtor-docs.exe"), "exe")
				linkDir(t, filepath.Join(ws, "target", "release"), outside)
			},
			check: func(outside string) {
				if !exists(filepath.Join(outside, "graphtor-docs.exe")) || exists(filepath.Join(outside, "kbdb.exe")) {
					t.Error("outside executable was renamed")
				}
			},
		},
		{
			name: "kbdb_config_ancestor_link",
			setup: func(ws, outside string) {
				writeTestFile(t, filepath.Join(outside, "sources.yaml"), "path: .graphtor/data\n")
				if err := os.MkdirAll(filepath.Join(ws, ".graphtor"), 0o755); err != nil {
					t.Fatal(err)
				}
				linkDir(t, filepath.Join(ws, ".graphtor", "config"), outside)
			},
			check: func(outside string) {
				if got := readTestFile(t, filepath.Join(outside, "sources.yaml")); got != "path: .graphtor/data\n" {
					t.Errorf("outside sources.yaml was modified: %q", got)
				}
			},
		},
	}
	for _, c := range containment {
		t.Run(c.name, func(t *testing.T) {
			ws := t.TempDir()
			outside := t.TempDir()
			c.setup(ws, outside)
			out, err := runConvert(t, shell, ws)
			if err == nil {
				t.Fatalf("expected non-zero exit for linked ancestor, got success:\n%s", out)
			}
			c.check(outside)
		})
	}

	t.Run("workspace_root_link", func(t *testing.T) {
		real := t.TempDir()
		writeTestFile(t, filepath.Join(real, ".gitignore"), ".graphtor/\n")
		link := filepath.Join(t.TempDir(), "ws")
		linkDir(t, link, real)
		if out, err := runConvert(t, shell, link); err == nil {
			t.Fatalf("expected non-zero exit for linked workspace root:\n%s", out)
		}
		if got := readTestFile(t, filepath.Join(real, ".gitignore")); got != ".graphtor/\n" {
			t.Errorf(".gitignore modified through linked workspace root: %q", got)
		}
	})
}
