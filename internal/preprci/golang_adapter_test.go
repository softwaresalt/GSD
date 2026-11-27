package preprci

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGolangAdapter(t *testing.T) {
	adapter := GolangAdapter{}
	targets := adapter.Detect(WorkspaceProfileSummary{}, PrePRConfig{}, ".")
	if targets == nil {
		t.Fatal("targets unexpectedly nil")
	}
}

func TestResolveGolangCILintToolchainEnv(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, ".golangci.yml"), []byte("linters:\n  enable:\n    - gofmt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := ResolveGolangCILintToolchainEnv(context.Background(), ws, "golangci-lint")
	if err == nil && strings.Contains(strings.Join(env, "\n"), "+auto") {
		t.Fatal("GOTOOLCHAIN includes +auto")
	}
}

func TestCommittedGofmtBlobCheck(t *testing.T) {
	blob := []byte("package x\n\nconst Value=1\n")
	if err := CheckCommittedGoFormat("fixture.go", blob); err == nil {
		t.Fatal("unformatted blob accepted")
	}
}
