package preprci

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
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

type recordingGuest struct {
	specs []GuestExecSpec
	err   error
}

func (g *recordingGuest) Exec(_ context.Context, spec GuestExecSpec) (ops.ExecResult, error) {
	g.specs = append(g.specs, spec)
	return ops.ExecResult{}, g.err
}

func TestGolangAdapterHonorsIsolatedFullMode(t *testing.T) {
	adapter := GolangAdapter{}
	target := AdapterTarget{AdapterID: "golang", ModuleRootRel: "."}
	for _, tc := range []struct {
		name     string
		request  CheckRequest
		wantArgs []string
	}{
		{name: "selective", request: CheckRequest{WorkspaceRoot: t.TempDir(), SelectedTests: []string{"./internal/preprci"}}, wantArgs: []string{"go", "test", "-race", "-count=1", "./internal/preprci"}},
		{name: "full", request: CheckRequest{WorkspaceRoot: t.TempDir(), Full: true, SelectedTests: []string{"./internal/preprci"}}, wantArgs: []string{"go", "test", "-race", "-count=1", "./..."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			guest := &recordingGuest{}
			if err := os.MkdirAll(tc.request.WorkspaceRoot, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(tc.request.WorkspaceRoot, ".golangci.yml"), []byte("version: \"2\"\nrun:\n  modules-download-mode: readonly\nlinters:\n  exclusions:\n    paths:\n      - \"^references/\"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			report, err := adapter.RunIsolatedLinuxChecks(context.Background(), guest, target, tc.request)
			if err != nil || report.IsolatedLinuxStatus != IsolatedLinuxExecutedPass {
				t.Fatalf("report=%#v err=%v", report, err)
			}
			if len(guest.specs) != 2 || !slices.Equal(guest.specs[0].Argv, tc.wantArgs) ||
				!slices.Equal(guest.specs[1].Argv, []string{"golangci-lint", "run"}) {
				t.Fatalf("argv=%#v want %#v", guest.specs, tc.wantArgs)
			}
		})
	}
}
