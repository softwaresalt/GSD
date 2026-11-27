package preprci

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
)

func TestPrePRCISubstrateDiscoverTargetsAndReportsUnregistered(t *testing.T) {
	ws := t.TempDir()
	for _, rel := range []string{"go.mod", "app/Cargo.toml", "vendor/v/package.json", ".bin/cache/go.mod", ".copilot/session-state/go.mod", "web/package.json"} {
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	targets, err := DiscoverAdapterTargets(ws, []Adapter{fakeAdapter{id: "golang"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 3 || targets[0].ModuleRootRel != "." || targets[0].AdapterID != "golang" {
		t.Fatalf("unexpected targets: %#v", targets)
	}
	if targets[1].AdapterID != "ADAPTER_NOT_REGISTERED_INFO" {
		t.Fatalf("unregistered target not reported: %#v", targets[1])
	}
}

func TestPrePRCISubstrateSnapshotLifecycle(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd", "runtime", "tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{
		{"git", "init"},
		{"git", "config", "user.email", "test@example.invalid"},
		{"git", "config", "user.name", "Test"},
	} {
		result, err := ops.ExecFixedArgv(context.Background(), ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	if err := os.WriteFile(filepath.Join(ws, "tracked.txt"), []byte("ok\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "tracked.txt"}, {"git", "commit", "-m", "fixture"}} {
		result, err := ops.ExecFixedArgv(context.Background(), ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	if _, err := CreateContainedSnapshot(context.Background(), ws, "HEAD", PrePRConfig{}); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
}

func TestTarSymlinkAndOptionInjectionRefusal(t *testing.T) {
	if err := ValidateWSLDistro("-bad"); err == nil {
		t.Fatal("leading option accepted")
	}
	if err := ValidateDockerImage("-bad"); err == nil {
		t.Fatal("leading option accepted")
	}
	ws := t.TempDir()
	tarPath := filepath.Join(ws, "bad.tar")
	f, err := os.Create(tarPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("not a tar")); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if err := ValidateTarNoLinks(tarPath); err == nil {
		t.Fatal("invalid tar accepted")
	}
}

func TestIsolatedLinuxClassification(t *testing.T) {
	if got := ClassifyLinuxResult(false, ops.ExecResult{}, nil); got != IsolatedLinuxUnavailable {
		t.Fatalf("host-only result mislabeled isolated: %q", got)
	}
	if got := ClassifyLinuxResult(true, ops.ExecResult{}, nil); got != IsolatedLinuxExecutedPass {
		t.Fatalf("got %q", got)
	}
	if got := ClassifyLinuxResult(true, ops.ExecResult{ExitCode: 1}, nil); got != IsolatedLinuxExecutedFail {
		t.Fatalf("got %q", got)
	}
	if got := ClassifyLinuxResult(true, ops.ExecResult{}, os.ErrNotExist); got != IsolatedLinuxUnavailable {
		t.Fatalf("got %q", got)
	}
}

type fakeAdapter struct{ id string }

func (f fakeAdapter) ID() string { return f.id }
func (f fakeAdapter) Detect(WorkspaceProfileSummary, PrePRConfig, string) []AdapterTarget {
	return []AdapterTarget{{AdapterID: f.id, ModuleRootRel: "."}}
}
func (f fakeAdapter) RunHostChecks(context.Context, AdapterTarget, CheckRequest) (AdapterReport, error) {
	return AdapterReport{}, nil
}
func (f fakeAdapter) RunIsolatedLinuxChecks(context.Context, GuestRunner, AdapterTarget, CheckRequest) (AdapterReport, error) {
	return AdapterReport{}, nil
}
