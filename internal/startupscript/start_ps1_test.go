package startupscript

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("GSD_STARTUP_HELPER") == "1" {
		executable, err := os.Executable()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var resolved []string
		for _, tool := range []string{"backlogit", "engram", "kbdb", "bun", "bunx", "github-mcp-server", "gsd"} {
			path, err := exec.LookPath(tool)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			resolved = append(resolved, path)
		}
		workspace := os.Getenv("GSD_STARTUP_WORKSPACE")
		for _, name := range []string{"BUN_INSTALL", "BUN_INSTALL_CACHE_DIR", "TEMP", "TMP", "TMPDIR"} {
			relative, err := filepath.Rel(workspace, os.Getenv(name))
			if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				fmt.Fprintf(os.Stderr, "%s is not workspace-local\n", name)
				os.Exit(1)
			}
		}
		if os.Getenv("BUN_RUNTIME_TRANSPILER_CACHE_PATH") != "0" {
			fmt.Fprintln(os.Stderr, "Bun shared transpiler cache was not disabled")
			os.Exit(1)
		}
		log, err := os.OpenFile(os.Getenv("GSD_STARTUP_LOG"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		arguments := strings.Join(os.Args[1:], " ")
		_, writeErr := fmt.Fprintf(log, "%s|%s|%s\n", executable, arguments, strings.Join(resolved, "|"))
		closeErr := log.Close()
		if writeErr != nil || closeErr != nil {
			fmt.Fprintln(os.Stderr, writeErr, closeErr)
			os.Exit(1)
		}
		tool := strings.TrimSuffix(filepath.Base(executable), ".exe")
		if os.Getenv("GSD_STARTUP_SYNC_FAIL") == tool && (tool != "engram" || strings.Contains(arguments, "--direct")) {
			os.Exit(7)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestWorkspaceStartupLocalSidecars(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("workspace startup uses Windows executables")
	}
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell is not installed")
	}
	script, err := os.ReadFile(filepath.Join("..", "..", "start.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name        string
		missingTool string
		failingTool string
		missingMCP  string
	}{
		{name: "local runtimes override global PATH"},
		{name: "missing backlogit does not fall back", missingTool: "backlogit"},
		{name: "missing engram does not fall back", missingTool: "engram"},
		{name: "missing kbdb does not fall back", missingTool: "kbdb"},
		{name: "missing bun does not fall back", missingTool: "bun"},
		{name: "missing bunx does not fall back", missingTool: "bunx"},
		{name: "missing GitHub server does not fall back", missingTool: "github-mcp-server"},
		{name: "missing GSD does not fall back", missingTool: "gsd"},
		{name: "missing Context7 runtime does not download", missingMCP: "context7"},
		{name: "missing Tavily runtime does not download", missingMCP: "tavily"},
		{name: "backlogit native sync failure is reported", failingTool: "backlogit"},
		{name: "engram fallback uses local runtime", failingTool: "engram"},
		{name: "kbdb native sync failure is reported", failingTool: "kbdb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			workspace := filepath.Join(root, "workspace with spaces")
			global := filepath.Join(root, "global")
			local := map[string]string{
				"backlogit":         filepath.Join(workspace, ".bin", "backlogit.exe"),
				"engram":            filepath.Join(workspace, ".bin", "engram.exe"),
				"kbdb":              filepath.Join(workspace, ".bin", "kbdb.exe"),
				"bun":               filepath.Join(workspace, ".bin", "bun.exe"),
				"bunx":              filepath.Join(workspace, ".bin", "bunx.exe"),
				"github-mcp-server": filepath.Join(workspace, ".bin", "github-mcp-server.exe"),
				"gsd":               filepath.Join(workspace, ".bin", "gsd.exe"),
			}
			start := filepath.Join(workspace, "start.ps1")
			copilot := filepath.Join(global, "copilot.exe")
			log := filepath.Join(root, "commands.log")
			files := map[string][]byte{start: script, copilot: helper}
			entrypoints := map[string]string{
				"context7": filepath.Join(workspace, "tools", "mcp", "node_modules", "@upstash", "context7-mcp", "dist", "index.js"),
				"tavily":   filepath.Join(workspace, "tools", "mcp", "node_modules", "tavily-mcp", "build", "index.js"),
			}
			for name, path := range entrypoints {
				if tc.missingMCP != name {
					files[path] = []byte("")
				}
			}
			for tool, path := range local {
				files[filepath.Join(global, tool+".exe")] = helper
				if tc.missingTool != tool {
					files[path] = helper
				}
			}
			for path, content := range files {
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if strings.HasSuffix(path, ".exe") {
					if err := os.Link(executable, path); err == nil {
						continue
					}
				}
				if err := os.WriteFile(path, content, 0700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", global)
			t.Setenv("COPILOT_EXE_PATH", copilot)
			t.Setenv("COPILOT_EXE", "")
			t.Setenv("GSD_STARTUP_HELPER", "1")
			t.Setenv("GSD_STARTUP_LOG", log)
			t.Setenv("GSD_STARTUP_SCRIPT", start)
			t.Setenv("GSD_STARTUP_WORKSPACE", workspace)
			t.Setenv("GSD_STARTUP_SYNC_FAIL", tc.failingTool)
			ctx, cancel := context.WithTimeout(context.Background(), startupSidecarTestTimeout())
			defer cancel()
			cmd := exec.CommandContext(ctx, pwsh, "-NoProfile", "-NonInteractive", "-Command", `
function Get-Command {
    [CmdletBinding()]
    param([string]$Name)
    if ($Name -eq "gh") { return }
    Microsoft.PowerShell.Core\Get-Command @PSBoundParameters
}
& $env:GSD_STARTUP_SCRIPT "argument with spaces"
`)
			cmd.Dir = root
			output, runErr := cmd.CombinedOutput()
			if tc.missingTool != "" || tc.missingMCP != "" {
				if runErr == nil {
					t.Fatalf("startup succeeded without local %s runtime:\n%s", tc.missingTool, output)
				}
				missingPath := local[tc.missingTool]
				if tc.missingMCP != "" {
					missingPath = entrypoints[tc.missingMCP]
				}
				if !strings.Contains(string(output), missingPath) {
					t.Fatalf("missing runtime error does not identify %s:\n%s", missingPath, output)
				}
				if _, err := os.Stat(log); !os.IsNotExist(err) {
					t.Fatalf("startup invoked a global tool despite missing local runtime: %v", err)
				}
				return
			}
			if runErr != nil {
				t.Fatalf("startup failed: %v\n%s", runErr, output)
			}
			got, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			resolved := strings.Join([]string{
				local["backlogit"], local["engram"], local["kbdb"], local["bun"],
				local["bunx"], local["github-mcp-server"], local["gsd"],
			}, "|")
			want := fmt.Sprintf("%s|sync|%s\n%s|--format text sync --timeout 300 --direct|%s\n",
				local["backlogit"], resolved, local["engram"], resolved)
			if tc.failingTool == "engram" {
				want += fmt.Sprintf("%s|--format text bind|%s\n%s|--format text sync --timeout 300|%s\n",
					local["engram"], resolved, local["engram"], resolved)
			}
			want += fmt.Sprintf("%s|sync|%s\n%s|argument with spaces|%s\n",
				local["kbdb"], resolved, copilot, resolved)
			if string(got) != want {
				t.Fatalf("commands:\n%s\nwant:\n%s", got, want)
			}
			if tc.failingTool != "" && !strings.Contains(string(output), "exit code 7") {
				t.Fatalf("native sync failure was not reported:\n%s", output)
			}
		})
	}
}

func TestStartupSidecarTestTimeoutAllowsHostLoad(t *testing.T) {
	if got := startupSidecarTestTimeout(); got < 120*time.Second {
		t.Fatalf("231.009-T:TestStartupSidecarTestTimeoutAllowsHostLoad: startupSidecarTestTimeout() = %v, want >= 120s", got)
	}
}
