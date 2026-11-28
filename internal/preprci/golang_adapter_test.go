package preprci

import (
	"context"
	"os"
	"os/exec"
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

func TestCommittedGoFilesIgnoreDeletedTrackedPaths(t *testing.T) {
	ws := t.TempDir()
	for _, argv := range [][]string{
		{"git", "init", "-q"},
		{"git", "config", "user.email", "test@example.invalid"},
		{"git", "config", "user.name", "Test"},
	} {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", argv, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(ws, "gone.go"), []byte("package fixture\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "."}, {"git", "commit", "-qm", "base"}} {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", argv, err, out)
		}
	}
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = ws
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSpace(string(out))
	if err := os.Remove(filepath.Join(ws, "gone.go")); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "-A"}, {"git", "commit", "-qm", "delete"}} {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = ws
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", argv, err, out)
		}
	}
	if err := CheckCommittedGoFiles(context.Background(), ws, base); err != nil {
		t.Fatal(err)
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
			if len(guest.specs) != 1 || !slices.Equal(guest.specs[0].Argv, tc.wantArgs) {
				t.Fatalf("argv=%#v want %#v", guest.specs, tc.wantArgs)
			}
		})
	}
}
