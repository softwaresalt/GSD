package preprci

import (
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
)

// These tests drive a real WSL distribution and are skipped unless
// GSD_TEST_WSL_DISTRO names one.
func realWSL(t *testing.T) string {
	t.Helper()
	distro := os.Getenv("GSD_TEST_WSL_DISTRO")
	if distro == "" || runtime.GOOS != "windows" {
		t.Skip("set GSD_TEST_WSL_DISTRO on Windows to run against real WSL")
	}
	return distro
}

// guestProcesses counts guest processes carrying one run marker.
func guestProcesses(t *testing.T, runner wslLinuxGuestRunner, nonce string) string {
	t.Helper()
	const count = `n=0
for p in /proc/[0-9]*; do
  tr '\0' '\n' 2>/dev/null <"$p/environ" | grep -qx "GSD_GUEST_RUN=$1" && n=$((n+1))
done
echo $n`
	result, err := runner.script(context.Background(), count, nonce)
	if err != nil || result.ExitCode != 0 {
		t.Fatal(wslStepError("count guest processes", result, err))
	}
	return strings.TrimSpace(string(result.Stdout))
}

// Read-only: wsl.exe must deliver every script and argument unchanged.
func TestWSLIntegrationDeliversScriptsAndArgumentsIntact(t *testing.T) {
	runner := wslLinuxGuestRunner{executable: "wsl.exe", distro: realWSL(t), hostRoot: t.TempDir()}
	args := []string{"", "with space", `quote"d`, "$HOME", "back\\slash", ""}
	result, err := runner.script(context.Background(), `printf '%s|' "$#" "$@"`, args...)
	if err != nil || result.ExitCode != 0 {
		t.Fatal(wslStepError("echo arguments", result, err))
	}
	if got, want := string(result.Stdout), "6||with space|quote\"d|$HOME|back\\slash||"; got != want {
		t.Fatalf("arguments changed in transit: %q want %q", got, want)
	}
	for name, script := range map[string]string{
		"qualify": wslQualifyScript, "materialize": wslMaterializeScript, "reap": wslReapScript,
	} {
		// The guest shell parses, but does not run, the delivered text.
		result, err := runner.script(context.Background(), `sh -n -c "$1" && printf '%s' "$1"`, script)
		if err != nil || result.ExitCode != 0 {
			t.Fatal(wslStepError("parse "+name, result, err))
		}
		if string(result.Stdout) != script {
			t.Fatalf("%s script changed in transit", name)
		}
	}
}

// The scratch parent here is inside the workspace, so nothing is written to the
// guest's own filesystem.
func TestWSLIntegrationCancellationLeavesNoGuestProcess(t *testing.T) {
	distro := realWSL(t)
	host := t.TempDir()
	runner := wslLinuxGuestRunner{executable: "wsl.exe", distro: distro, hostRoot: host}
	parent, err := windowsPathToWSL(host)
	if err != nil {
		t.Fatal(err)
	}
	nonce := strings.Repeat("c", 31) + "1"
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	// The child ignores SIGHUP and SIGTERM so only the reaper can end it.
	argv := runner.command("--cd", "/", "--exec", "env", wslRunMarker+"="+nonce,
		"sh", "-c", "trap '' HUP TERM; sleep 120 & sleep 120")
	_, err = procexec.ExecFixedArgv(ctx, runner.spec(argv))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v, want cancellation", err)
	}
	t.Logf("guest processes after ending wsl.exe: %s", guestProcesses(t, runner, nonce))
	result, err := runner.script(context.Background(), wslReapScript,
		path.Join(parent, "gsd-ci-it"), nonce, parent)
	if err != nil || result.ExitCode != 0 {
		t.Fatal(wslStepError("reap", result, err))
	}
	if left := guestProcesses(t, runner, nonce); left != "0" {
		t.Fatalf("%s guest processes survived cleanup", left)
	}
}

// Runs the whole path, including -race, on a small module. It writes one owned
// directory under the guest's /tmp and needs the race toolchain installed.
func TestWSLIntegrationRunsRaceTestsFromSnapshot(t *testing.T) {
	distro := realWSL(t)
	host := filepath.Join(t.TempDir(), "work space")
	mustGitInitAt := func(dir string) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		mustGitInitPrePR(t, dir)
	}
	mustGitInitAt(host)
	writePrePRFixture(t, host, "go.mod", "module example.test/wsl\n\ngo 1.22\n")
	writePrePRFixture(t, host, "wsl_test.go", `package wsl

import (
	"os"
	"runtime"
	"testing"
)

func TestLinux(t *testing.T) {
	if runtime.GOOS != "linux" || os.Getppid() <= 1 {
		t.Fatalf("goos=%s ppid=%d", runtime.GOOS, os.Getppid())
	}
}

func TestDeliberateFailure(t *testing.T) {
	if os.Getenv("GSD_GUEST_RUN") != "" {
		t.Fatal("deliberate failure")
	}
}
`)
	commitAllPrePR(t, host, "fixture")
	guest, err := ResolveLinuxGuest(context.Background(), host, PrePRConfig{WSLDistro: distro})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := CreateContainedSnapshot(context.Background(), host, "HEAD", PrePRConfig{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = RemoveContainedSnapshot(host, snapshot) })
	for _, tc := range []struct {
		run  string
		exit int
	}{{run: "^TestLinux$", exit: 0}, {run: "^TestDeliberateFailure$", exit: 1}} {
		result, err := guest.Exec(context.Background(), GuestExecSpec{
			WorkspaceRoot: snapshot, Dir: ".", Env: ChildEnvironment(snapshot),
			Argv: []string{"go", "test", "-race", "-count=1", "-v", "-run", tc.run, "./..."},
		})
		if err != nil || result.ExitCode != tc.exit {
			t.Fatalf("%s: exit=%d err=%v\n%s\n%s", tc.run, result.ExitCode, err, result.Stdout, result.Stderr)
		}
		t.Logf("%s", result.Stdout)
	}
	// The guest path must not change between runs, or nothing is ever cached.
	var dirs []string
	for range 2 {
		result, err := guest.Exec(context.Background(), GuestExecSpec{
			WorkspaceRoot: snapshot, Dir: ".", Env: ChildEnvironment(snapshot),
			Argv: []string{"go", "list", "-f", "{{.Dir}}", "."},
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("list guest directory: exit=%d err=%v %s", result.ExitCode, err, result.Stderr)
		}
		dirs = append(dirs, strings.TrimSpace(string(result.Stdout)))
	}
	if dirs[0] != dirs[1] {
		t.Fatalf("guest path changed between runs: %q", dirs)
	}
}
