package startupscript

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestWorkspaceMCPLocalExecutables(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(content, &config); err != nil {
		t.Fatal(err)
	}
	if _, ok := config.Servers["backlogit"]; ok {
		t.Error("backlogit must use the local CLI, not an automatically started MCP server")
	}
	for _, name := range []string{"engram", "kbdb", "context7", "tavily", "github", "gsd"} {
		t.Run(name, func(t *testing.T) {
			server, ok := config.Servers[name]
			if !ok {
				t.Fatalf("missing MCP server %s", name)
			}
			command := strings.ReplaceAll(server.Command, `\`, "/")
			if !strings.HasPrefix(command, "./.bin/") || strings.Contains(command, "..") {
				t.Fatalf("MCP command must use the workspace .bin directory, got %q", server.Command)
			}
			if name == "kbdb" {
				direct := command == "./.bin/kbdb.exe" && reflect.DeepEqual(server.Args, []string{"serve", "--read-only"})
				shim := command == "./.bin/bun.exe" && reflect.DeepEqual(server.Args, []string{
					".copilot/kbdb-mcp-shim.cjs",
					"./.bin/kbdb.exe",
					"serve",
					"--read-only",
				})
				if !direct && !shim {
					t.Fatalf("KBDB server must invoke a workspace-local native executable or Bun shim with serve --read-only, got %s %v", server.Command, server.Args)
				}
				if shim {
					shimPath := filepath.Join("..", "..", filepath.FromSlash(server.Args[0]))
					info, err := os.Lstat(shimPath)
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
			}
			if name == "context7" || name == "tavily" {
				if command != "./.bin/bun.exe" || len(server.Args) == 0 || server.Args[0] != "--no-install" {
					t.Fatalf("Bun server must disable automatic/global installation: %s %v", server.Command, server.Args)
				}
				if server.Env["BUN_RUNTIME_TRANSPILER_CACHE_PATH"] != "0" {
					t.Fatal("Bun runtime must not use a shared transpiler cache")
				}
				args := strings.ReplaceAll(strings.Join(server.Args, " "), `\`, "/")
				if !strings.Contains(args, ".bin/mcp/node_modules/") {
					t.Fatalf("MCP package entrypoint must be installed locally, got %v", server.Args)
				}
			}

		})
	}
}

func TestWorkspaceMCPRuntimeHasTrackedReproducibleProducer(t *testing.T) {
	root := filepath.Join("..", "..")
	installPath := filepath.Join(root, "scripts", "mcp", "install.ps1")
	manifestPath := filepath.Join(root, "scripts", "mcp", "package.json")
	for _, path := range []string{installPath, manifestPath} {
		info, err := os.Lstat(path)
		if err != nil {
			t.Fatalf("tracked MCP producer missing at %s: %v", path, err)
		}
		if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("tracked MCP producer %s is not a regular non-linked file", path)
		}
	}
	manifestRaw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Dependencies map[string]string `json:"dependencies"`
		Overrides    map[string]string `json:"overrides"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"@upstash/context7-mcp": "4.4.4",
		"tavily-mcp":            "0.2.22",
		"@opentelemetry/api":    "1.9.1",
	} {
		got := manifest.Dependencies[name]
		if name == "@opentelemetry/api" {
			got = manifest.Overrides[name]
		}
		if got != want {
			t.Fatalf("tracked MCP producer %s=%q, want exact %q", name, got, want)
		}
	}
	startRaw, err := os.ReadFile(filepath.Join(root, "start.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	start := strings.ReplaceAll(string(startRaw), `/`, `\`)
	if !strings.Contains(start, `.\scripts\mcp\install.ps1`) {
		t.Fatal("start.ps1 preflight does not point to the tracked MCP producer")
	}
	if strings.Contains(start, `Run .bin\mcp\install.ps1`) {
		t.Fatal("start.ps1 still points at an ignored, untracked runtime installer")
	}
}

func TestWorkspaceKBDBShimClientDisconnectTerminatesChild(t *testing.T) {
	runtimePath, err := exec.LookPath("node")
	if err != nil {
		runtimePath = filepath.Join("..", "..", ".bin", "bun.exe")
		if _, statErr := os.Stat(runtimePath); statErr != nil {
			t.Skip("neither node nor the workspace Bun runtime is available")
		}
	}

	childPath := filepath.Join(t.TempDir(), "hanging-kbdb-child.cjs")
	childScript := `const readline = require('node:readline');
setInterval(() => {}, 1000);
const lines = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
lines.on('line', (line) => {
  const message = JSON.parse(line);
  if (message.method === 'initialize') {
    process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id: message.id, result: {} }) + '\n');
  }
});
`
	if err := os.WriteFile(childPath, []byte(childScript), 0o600); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	shimPath := filepath.Join("..", "..", ".copilot", "kbdb-mcp-shim.cjs")
	cmd := exec.CommandContext(ctx, runtimePath, shimPath, runtimePath, childPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		if waited {
			return
		}
		cancel()
		_ = stdin.Close()
		_ = stdout.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	if err := stdout.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Write([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n")); err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}

	waitErr := cmd.Wait()
	waited = true
	if waitErr == nil {
		t.Fatal("shim unexpectedly succeeded after the client disconnected")
	}
	if ctx.Err() != nil {
		t.Fatalf("shim did not terminate its child within the shutdown deadline: %v", ctx.Err())
	}
}

func TestWorkspaceBacklogitCLIExecutable(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", ".gsd", "backlog-registry.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var registry struct {
		CLI struct {
			Binary string `yaml:"binary"`
		} `yaml:"cli"`
	}
	if err := yaml.Unmarshal(content, &registry); err != nil {
		t.Fatal(err)
	}
	if binary := strings.ReplaceAll(registry.CLI.Binary, `\`, "/"); binary != "./.bin/backlogit.exe" {
		t.Fatalf("backlog operations must select the workspace-local executable, got %q", registry.CLI.Binary)
	}
}

func TestWorkspaceKBDBShimInitializationOrderingAndChildExit(t *testing.T) {
	runtimePath, err := exec.LookPath("node")
	if err != nil {
		runtimePath = filepath.Join("..", "..", ".bin", "bun.exe")
		if _, statErr := os.Stat(runtimePath); statErr != nil {
			t.Skip("neither node nor the workspace Bun runtime is available")
		}
	}

	childPath := filepath.Join(t.TempDir(), "fake-kbdb-child.cjs")
	childScript := `const readline = require('node:readline');
let timer;
let clientResponseSeen = false;
const lines = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
lines.on('line', (line) => {
  const message = JSON.parse(line);
  if (message.method === 'initialize') {
    process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id: 99, method: 'ping' }) + '\n');
    timer = setTimeout(() => {
      if (!clientResponseSeen) {
        process.exit(7);
      }
      process.stdout.write(JSON.stringify({ jsonrpc: '2.0', id: message.id, result: { protocolVersion: '2025-06-18' } }) + '\n');
    }, 50);
    return;
  }
  if (message.id === 99 && !message.method) {
    clientResponseSeen = true;
    return;
  }
  if (message.method === 'notifications/initialized') {
    clearTimeout(timer);
    process.stdout.write(JSON.stringify({ jsonrpc: '2.0', method: 'probe/initialized-after-response' }) + '\n');
    setTimeout(() => process.exit(0), 10);
  }
});
`
	if err := os.WriteFile(childPath, []byte(childScript), 0o600); err != nil {
		t.Fatal(err)
	}

	shimPath := filepath.Join("..", "..", ".copilot", "kbdb-mcp-shim.cjs")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, runtimePath, shimPath, runtimePath, childPath)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		if waited {
			return
		}
		cancel()
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	initialize := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	initialized := `{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}`
	if _, err := stdin.Write([]byte(initialize + "\n" + initialized + "\n")); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(stdout)
	lines := make([]string, 0, 2)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if strings.Contains(scanner.Text(), `"method":"ping"`) {
			// A response sent while initialize is pending must reach the child
			// before the delayed initialize response is emitted.
			t.Logf("received initialization-time ping: %s", scanner.Text())
			if _, err := stdin.Write([]byte(`{"jsonrpc":"2.0","id":99,"result":{}}` + "\n")); err != nil {
				t.Fatal(err)
			}
			if err := stdin.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		waited = true
		t.Fatalf("shim failed: %v\n%s", err, stderr.String())
	}
	waited = true
	if len(lines) != 3 {
		t.Fatalf("shim emitted %d lines, want ping, initialize response, and post-initialize probe: %v", len(lines), lines)
	}
	if !strings.Contains(lines[2], "probe/initialized-after-response") {
		t.Fatalf("shim forwarded initialized before the child response or lost it: %v", lines)
	}

	if ctx.Err() != nil {
		t.Fatalf("shim exceeded its shutdown deadline: %v", ctx.Err())
	}
}
