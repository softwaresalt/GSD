package backlogexec

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func defaultBinaryName() string {
	if runtime.GOOS == "windows" {
		return "backlogit.exe"
	}
	return "backlogit"
}

func TestResolveWorkspaceBacklogitPinsWorkspaceBinary(t *testing.T) {
	workspace := t.TempDir()
	writeFile(t, filepath.Join(workspace, ".bin", defaultBinaryName()), "engine")
	got, err := ResolveWorkspaceBacklogit(workspace)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("engine"))
	if got.SHA256 != hex.EncodeToString(sum[:]) || filepath.Base(got.Path) != defaultBinaryName() {
		t.Fatalf("resolved = %+v", got)
	}
}

func TestResolveWorkspaceBacklogitHasNoGlobalFallback(t *testing.T) {
	workspace := t.TempDir()
	pathDir := t.TempDir()
	writeFile(t, filepath.Join(pathDir, defaultBinaryName()), "global")
	t.Setenv("PATH", pathDir)
	if got, err := ResolveWorkspaceBacklogit(workspace); err == nil {
		t.Fatalf("resolved a binary without a workspace-local install: %+v", got)
	}
}

func TestResolveConfiguredWorkspaceBacklogitRequiresExplicitAdapter(t *testing.T) {
	workspace := t.TempDir()
	writeFile(t, filepath.Join(workspace, ".bin", defaultBinaryName()), "engine")
	t.Setenv("GSD_BACKLOGIT_BIN", filepath.Join(t.TempDir(), defaultBinaryName()))

	if got, err := ResolveConfiguredWorkspaceBacklogit(workspace); err == nil {
		t.Fatalf("resolved without workspace configuration: %+v", got)
	}
	config := filepath.Join(workspace, ".gsd", "config.yaml")
	writeFile(t, config, "backlog:\n  tool: backlog-md\n")
	if got, err := ResolveConfiguredWorkspaceBacklogit(workspace); err == nil {
		t.Fatalf("resolved non-Backlogit configuration: %+v", got)
	}
	writeFile(t, config, "backlog:\n  tool: backlogit\n")
	got, err := ResolveConfiguredWorkspaceBacklogit(workspace)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(got.Path) != defaultBinaryName() {
		t.Fatalf("configured resolution used a non-workspace binary: %+v", got)
	}
}

func TestResolveWorkspaceBacklogitRejectsNonBacklogitRegistryAndEscapes(t *testing.T) {
	workspace := t.TempDir()
	writeFile(t, filepath.Join(workspace, ".bin", defaultBinaryName()), "engine")
	registry := filepath.Join(workspace, ".gsd", "backlog-registry.yaml")
	writeFile(t, registry, "tool_name: backlog-md\n")
	if _, err := ResolveWorkspaceBacklogit(workspace); err == nil {
		t.Fatal("non-backlogit registry accepted")
	}
	writeFile(t, registry, "tool_name: backlogit\ncli:\n  binary: ../outside\n")
	if _, err := ResolveWorkspaceBacklogit(workspace); err == nil {
		t.Fatal("binary escaping the workspace accepted")
	}
}
