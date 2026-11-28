package preprci

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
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

func TestGenericCIGatesScopeToCandidateDelta(t *testing.T) {
	ws := t.TempDir()
	for _, argv := range [][]string{
		{"git", "init", "-q"},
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
	for rel, content := range map[string]string{
		"legacy.md":   "## no historical H1\n",
		"legacy.bin":  "historical\r\n",
		"changed.txt": "before\n",
	} {
		if err := os.WriteFile(filepath.Join(ws, rel), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, argv := range [][]string{{"git", "add", "."}, {"git", "commit", "-m", "baseline"}} {
		result, err := ops.ExecFixedArgv(context.Background(), ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	base := gitSkillCPath(t, ws, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(ws, "changed.txt"), []byte("after\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "current.md"), []byte("# current\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, argv := range [][]string{{"git", "add", "."}, {"git", "commit", "-m", "candidate"}} {
		result, err := ops.ExecFixedArgv(context.Background(), ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: ws, Env: os.Environ(), WorkspaceRoot: ws,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: %v %s", argv, err, result.Stderr)
		}
	}
	report, err := RunGenericCIGates(context.Background(), ws, base)
	if err != nil || !report.Pass {
		t.Fatalf("delta-scoped report=%#v err=%v", report, err)
	}
}

func gitSkillCPath(t *testing.T, workspace string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = workspace
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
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

func TestWSLGuestUsesNativeCopyAndModuleRoot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skipf("WSL host path mapping is Windows-specific on %s", runtime.GOOS)
	}
	ws := t.TempDir()
	module := filepath.Join(ws, "nested", "module")
	if err := os.MkdirAll(module, 0o700); err != nil {
		t.Fatal(err)
	}
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	var calls []ops.ExecSpec
	execGuestFixedArgv = func(_ context.Context, spec ops.ExecSpec) (ops.ExecResult, error) {
		calls = append(calls, spec)
		return ops.ExecResult{}, nil
	}
	runner := wslLinuxGuestRunner{executable: "wsl.exe", hostRoot: ws}
	_, err := runner.Exec(context.Background(), GuestExecSpec{
		WorkspaceRoot: ws, Dir: filepath.FromSlash("nested/module"),
		Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
	})
	if err != nil {
		t.Fatal(err)
	}
	var copied, ranModule bool
	for _, call := range calls {
		joined := strings.Join(call.Argv, " ")
		if slices.Contains(call.Argv, "cp") && strings.Contains(joined, "/mnt/") {
			copied = true
		}
		for i := range call.Argv {
			if call.Argv[i] == "--cd" && i+1 < len(call.Argv) &&
				strings.HasSuffix(filepath.ToSlash(call.Argv[i+1]), "/nested/module") {
				ranModule = true
			}
		}
	}
	if !copied || !ranModule {
		argv := make([][]string, len(calls))
		for i := range calls {
			argv[i] = calls[i].Argv
		}
		t.Fatalf("WSL calls did not copy into native tmpfs and select module root: %#v", argv)
	}
}

func TestDockerGuestUsesVolumeCopyNotHostBind(t *testing.T) {
	ws := t.TempDir()
	module := filepath.Join(ws, "nested", "module")
	if err := os.MkdirAll(module, 0o700); err != nil {
		t.Fatal(err)
	}
	original := execGuestFixedArgv
	t.Cleanup(func() { execGuestFixedArgv = original })
	var calls []ops.ExecSpec
	execGuestFixedArgv = func(_ context.Context, spec ops.ExecSpec) (ops.ExecResult, error) {
		calls = append(calls, spec)
		result := ops.ExecResult{}
		if len(spec.Argv) > 1 && spec.Argv[1] == "create" {
			result.Stdout = []byte("container-id\n")
		}
		return result, nil
	}
	runner := dockerLinuxGuestRunner{executable: "docker.exe", image: "golang:test", hostRoot: ws}
	_, err := runner.Exec(context.Background(), GuestExecSpec{
		WorkspaceRoot: ws, Dir: filepath.FromSlash("nested/module"),
		Env: ChildEnvironment(ws), Argv: []string{"go", "test", "./..."},
	})
	if err != nil {
		t.Fatal(err)
	}
	var copied, volumeRun, moduleDir bool
	for _, call := range calls {
		joined := strings.Join(call.Argv, " ")
		if slices.Contains(call.Argv, "cp") {
			copied = true
		}
		if slices.Contains(call.Argv, "run") && strings.Contains(joined, "type=volume") {
			volumeRun = true
		}
		if strings.Contains(joined, "type=bind") {
			t.Fatalf("host bind mount used: %q", joined)
		}
		for i := range call.Argv {
			if call.Argv[i] == "--workdir" && i+1 < len(call.Argv) &&
				call.Argv[i+1] == "/workspace/nested/module" {
				moduleDir = true
			}
		}
	}
	if !copied || !volumeRun || !moduleDir {
		argv := make([][]string, len(calls))
		for i := range calls {
			argv[i] = calls[i].Argv
		}
		t.Fatalf("Docker calls did not volume-copy and select module root: %#v", argv)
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
