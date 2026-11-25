package startupscript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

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
			}
			if name == "context7" || name == "tavily" {
				if command != "./.bin/bun.exe" || len(server.Args) == 0 || server.Args[0] != "--no-install" {
					t.Fatalf("Bun server must disable automatic/global installation: %s %v", server.Command, server.Args)
				}
				if server.Env["BUN_RUNTIME_TRANSPILER_CACHE_PATH"] != "0" {
					t.Fatal("Bun runtime must not use a shared transpiler cache")
				}
				args := strings.ReplaceAll(strings.Join(server.Args, " "), `\`, "/")
				if !strings.Contains(args, "tools/mcp/node_modules/") {
					t.Fatalf("MCP package entrypoint must be installed locally, got %v", server.Args)
				}
			}

		})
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
