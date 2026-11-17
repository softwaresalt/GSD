package ops

import (
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestVerifyRunnerOpsLinkedChildWorkload supports subreaper regression case 6 by executing
// the internal/ops-linked test binary itself under inherited, polluted, and explicit-empty envs.
func TestVerifyRunnerOpsLinkedChildWorkload(t *testing.T) {
	if os.Getenv("GSD_VERIFY_OPSLINKED_CHILD") == "" && len(os.Environ()) > 0 {
		return
	}
	fmt.Printf("SUBREAPER_ENV=%q\n", os.Getenv("GSD_INTERNAL_VERIFY_SUBREAPER"))
	fmt.Printf("SENTINEL_ENV=%q\n", os.Getenv("GSD_PARENT_ONLY_SENTINEL"))
	fmt.Println("ok example.com/opslinked 0.01s")
}

// TestVerifyRunnerSubreaperCallerCrashHelper supports subreaper regression case 4 (parent lifeline EOF).
func TestVerifyRunnerSubreaperCallerCrashHelper(t *testing.T) {
	ws := os.Getenv("GSD_VERIFY_CRASH_WS")
	pidOut := os.Getenv("GSD_VERIFY_CRASH_PID_OUT")
	py := os.Getenv("GSD_VERIFY_CRASH_PY")
	if ws == "" || pidOut == "" || py == "" {
		return
	}
	script := fmt.Sprintf(`
import os, subprocess, sys, time
gc = subprocess.Popen([sys.executable, "-c", "import time; time.sleep(30)"], start_new_session=True, close_fds=True, env={})
with open(%q, "w") as f:
    f.write(f"{os.getpid()},{gc.pid}")
time.sleep(30)
`, pidOut)
	_, _ = RunVerificationCommand(context.Background(), VerificationSpec{
		WorkspaceRoot: ws,
		CommandID:     "caller-crash-victim",
		Allowlist:     []string{py},
		Argv:          []string{py, "-c", script},
	})
}

func TestVerifyRunnerSubreaperSupervisionAndParentDisconnectCleanup(t *testing.T) {
	const marker = "238.012-T:TestVerifyRunnerSubreaperSupervisionAndParentDisconnectCleanup"

	t.Run("verifyrunner_linux.go satisfies AST and subreaper isolation contract and cross-compiles cleanly", func(t *testing.T) {
		raw, err := os.ReadFile("verifyrunner_linux.go")
		if err != nil {
			t.Fatalf("%s: read verifyrunner_linux.go: %v", marker, err)
		}
		src := string(raw)
		for _, req := range []string{
			"//go:build linux",
			`os.Getenv(subreaperEnvKey) == "1"`,
			"runVerifySubreaperHelperMain()",
			"platformSupervisedRunner = runLinuxSubreaperSupervisedFixedArgv",
			"Setsid: true",
			"os.Unsetenv(subreaperEnvKey)",
			"HasExplicitEnv",
			"scrubSubreaperEnv",
			"PR_SET_CHILD_SUBREAPER",
			"/proc/self/stat",
			"collectSessionDescendants",
			"terminateAndReapSubreaperOwnedTree",
			"unix.Wait4",
		} {
			if !strings.Contains(src, req) {
				t.Fatalf("%s: verifyrunner_linux.go missing required contract element %q", marker, req)
			}
		}
		fset := token.NewFileSet()
		parsedFile, perr := parser.ParseFile(fset, "verifyrunner_linux.go", raw, 0)
		if perr != nil {
			t.Fatalf("%s: parse verifyrunner_linux.go: %v", marker, perr)
		}
		ast.Inspect(parsedFile, func(n ast.Node) bool {
			if kv, ok := n.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Pdeathsig" {
					t.Fatalf("%s: verifyrunner_linux.go must not set thread-scoped Pdeathsig field", marker)
				}
			}
			return true
		})

		// Cross-compile Linux test binary and run Linux go vet from any host.
		tmpBin := filepath.Join(t.TempDir(), "ops-linux.test")
		cmdCompile := exec.Command("go", "test", "-c", "-o", tmpBin, ".")
		cmdCompile.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64")
		if out, err := cmdCompile.CombinedOutput(); err != nil {
			t.Fatalf("%s: GOOS=linux go test -c ./internal/ops failed: %v\n%s", marker, err, out)
		}
		cmdVet := exec.Command("go", "vet", ".")
		cmdVet.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64")
		if out, err := cmdVet.CombinedOutput(); err != nil {
			t.Fatalf("%s: GOOS=linux go vet ./internal/ops failed: %v\n%s", marker, err, out)
		}
	})

	if runtime.GOOS != "linux" {
		return
	}

	ctx := context.Background()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("ops-linked child binary executes with nil, polluted, and empty env without re-entering subreaper", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)
		t.Setenv("GSD_PARENT_ONLY_SENTINEL", "secret")

		// (a) Inherited env (spec.Env == nil)
		t.Setenv("GSD_VERIFY_OPSLINKED_CHILD", "1")
		recNil, err := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot:     ws,
			CommandID:         "opslinked-nil-env",
			Allowlist:         []string{exe},
			Argv:              []string{exe, "-test.run=^TestVerifyRunnerOpsLinkedChildWorkload$", "-test.v"},
			RequireNonVacuous: true,
		})
		if err != nil || !recNil.Passed || !strings.Contains(recNil.StdoutLog, `SUBREAPER_ENV=""`) {
			t.Fatalf("%s: nil env run failed or did not execute workload: rec=%+v err=%v", marker, recNil, err)
		}

		// (b) Explicit env containing GSD_INTERNAL_VERIFY_SUBREAPER=1 is scrubbed for P
		recPolluted, err := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot: ws,
			CommandID:     "opslinked-polluted-env",
			Allowlist:     []string{exe},
			Argv:          []string{exe, "-test.run=^TestVerifyRunnerOpsLinkedChildWorkload$"},
			Env: []string{
				"GSD_VERIFY_OPSLINKED_CHILD=1",
				"GSD_INTERNAL_VERIFY_SUBREAPER=1",
			},
			RequireNonVacuous: true,
		})
		if err != nil || !recPolluted.Passed || !strings.Contains(recPolluted.StdoutLog, `SUBREAPER_ENV=""`) {
			t.Fatalf("%s: polluted env was not scrubbed for child P: rec=%+v err=%v", marker, recPolluted, err)
		}

		// (c) Non-nil empty env []string{} does not inherit GSD_PARENT_ONLY_SENTINEL
		recEmpty, err := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot:     ws,
			CommandID:         "opslinked-empty-env",
			Allowlist:         []string{exe},
			Argv:              []string{exe, "-test.run=^TestVerifyRunnerOpsLinkedChildWorkload$", "-test.v"},
			Env:               []string{},
			RequireNonVacuous: true,
		})
		if err != nil || !recEmpty.Passed {
			t.Fatalf("%s: empty env run failed: rec=%+v err=%v", marker, recEmpty, err)
		}
		if strings.Contains(recEmpty.StdoutLog, "secret") || !strings.Contains(recEmpty.StdoutLog, `SENTINEL_ENV=""`) {
			t.Fatalf("%s: empty env leaked GSD_PARENT_ONLY_SENTINEL: %s", marker, recEmpty.StdoutLog)
		}
	})

	t.Run("creating OS thread exit in caller does not cancel subreaper helper S", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)
		done := make(chan error, 1)
		go func() {
			// Lock OS thread and never unlock it; exiting this goroutine terminates the creating OS thread.
			runtime.LockOSThread()
			rec, rerr := RunVerificationCommand(ctx, VerificationSpec{
				WorkspaceRoot:     ws,
				CommandID:         "thread-exit",
				Allowlist:         []string{exe},
				Argv:              []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
				Env:               append(os.Environ(), "GSD_VERIFY_HELPER_MODE=pass"),
				RequireNonVacuous: true,
			})
			if rerr == nil && !rec.Passed {
				rerr = fmt.Errorf("expected Passed=true, got %+v", rec)
			}
			done <- rerr
		}()
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("%s: creating-OS-thread exit run failed: %v", marker, err)
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("%s: timed out waiting for creating-OS-thread exit test", marker)
		}
	})

	t.Run("concurrent unrelated caller subprocess survives normal and cancelled verification cleanup on Linux", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)
		for _, cancelled := range []bool{false, true} {
			unrelated := exec.Command(exe, "-test.run=^TestVerifyRunnerChildHelper$")
			unrelated.Env = append(os.Environ(), "GSD_VERIFY_HELPER_MODE=unrelated-sleeper")
			if err := unrelated.Start(); err != nil {
				t.Fatal(err)
			}
			runCtx := ctx
			var cancelFn context.CancelFunc
			mode := "pass"
			if cancelled {
				runCtx, cancelFn = context.WithTimeout(ctx, 150*time.Millisecond)
				mode = "sleep-30s"
			}
			_, _ = RunVerificationCommand(runCtx, VerificationSpec{
				WorkspaceRoot:     ws,
				CommandID:         "linux-unrelated-survival",
				Allowlist:         []string{exe},
				Argv:              []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
				Env:               append(os.Environ(), "GSD_VERIFY_HELPER_MODE="+mode),
				RequireNonVacuous: !cancelled,
			})
			if cancelFn != nil {
				cancelFn()
			}
			if uErr := unrelated.Wait(); uErr != nil {
				t.Fatalf("%s: unrelated caller subprocess did not survive (cancelled=%v): %v", marker, cancelled, uErr)
			}
		}
	})

	if py, pyErr := exec.LookPath("python3"); pyErr == nil {
		t.Run("Linux session isolation, detached grandchild, workload-joins-supervisorPGID, and lifeline EOF cleanup", func(t *testing.T) {
			ws := initVerifyRepoFixture(t)
			pidOut := filepath.Join(ws, "detached.pid")

			// 1. Detached grandchild + caller PGID EPERM + workload joins supervisorPGID
			script := `
import os, subprocess, sys, time
caller_pid = int(sys.argv[1])
caller_pgid = os.getpgid(caller_pid)
pid_file = sys.argv[2]
try:
    os.setpgid(0, caller_pgid)
    raise AssertionError("setpgid to caller PGID unexpectedly succeeded")
except PermissionError:
    pass
# Spawn detached grandchild in new session with close_fds=True and env={}
gc = subprocess.Popen(
    [sys.executable, "-c", "import time; time.sleep(30)"],
    stdin=subprocess.DEVNULL,
    stdout=subprocess.DEVNULL,
    stderr=subprocess.DEVNULL,
    start_new_session=True,
    close_fds=True,
    env={},
)
# Also join supervisorPGID (PPID's PGID) and spawn a child in supervisorPGID
sup_pid = os.getppid()
with open(f"/proc/{sup_pid}/stat") as f:
    s = f.read()
sup_pgid = int(s[s.rfind(")")+2:].split()[2])
os.setpgid(0, sup_pgid)
gc2 = subprocess.Popen(
    [sys.executable, "-c", "import time; time.sleep(30)"],
    stdin=subprocess.DEVNULL,
    stdout=subprocess.DEVNULL,
    stderr=subprocess.DEVNULL,
)
with open(pid_file, "w") as f:
    f.write(f"{gc.pid},{gc2.pid}")
print("ok example.com/linuxsubreaper 0.01s")
`
			rec, err := RunVerificationCommand(ctx, VerificationSpec{
				WorkspaceRoot:     ws,
				CommandID:         "linux-subreaper-py",
				Allowlist:         []string{py},
				Argv:              []string{py, "-c", script, fmt.Sprintf("%d", os.Getpid()), pidOut},
				RequireNonVacuous: true,
			})
			if err != nil || !rec.Passed {
				t.Fatalf("%s: Linux subreaper python probe failed: rec=%+v err=%v", marker, rec, err)
			}
			if rawPIDs, rerr := os.ReadFile(pidOut); rerr == nil {
				for _, pStr := range strings.Split(strings.TrimSpace(string(rawPIDs)), ",") {
					var pid int
					_, _ = fmt.Sscanf(pStr, "%d", &pid)
					if pid > 0 {
						if _, statErr := os.Stat(fmt.Sprintf("/proc/%d", pid)); statErr == nil {
							t.Fatalf("%s: descendant PID %d survived subreaper cleanup", marker, pid)
						}
					}
				}
			}

			// 2. Caller-exit / parent-lifeline-disconnect EOF cleanup
			crashPIDOut := filepath.Join(ws, "crash.pid")
			callerCmd := exec.Command(exe, "-test.run=^TestVerifyRunnerSubreaperCallerCrashHelper$")
			callerCmd.Env = append(os.Environ(),
				"GSD_VERIFY_CRASH_WS="+ws,
				"GSD_VERIFY_CRASH_PID_OUT="+crashPIDOut,
				"GSD_VERIFY_CRASH_PY="+py,
			)
			if err := callerCmd.Start(); err != nil {
				t.Fatal(err)
			}
			deadline := time.Now().Add(10 * time.Second)
			var crashPIDs string
			for time.Now().Before(deadline) {
				if b, rerr := os.ReadFile(crashPIDOut); rerr == nil && len(b) > 0 {
					crashPIDs = strings.TrimSpace(string(b))
					break
				}
				time.Sleep(25 * time.Millisecond)
			}
			if crashPIDs == "" {
				_ = callerCmd.Process.Kill()
				_ = callerCmd.Wait()
				t.Fatalf("%s: timed out waiting for crash helper PID file", marker)
			}
			// Abruptly kill the intermediate caller process; lifelineW closes on process exit -> S sees EOF!
			_ = callerCmd.Process.Kill()
			_ = callerCmd.Wait()
			cleanDeadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(cleanDeadline) {
				alive := false
				for _, pStr := range strings.Split(crashPIDs, ",") {
					var pid int
					_, _ = fmt.Sscanf(pStr, "%d", &pid)
					if pid > 0 {
						if _, serr := os.Stat(fmt.Sprintf("/proc/%d", pid)); serr == nil {
							alive = true
						}
					}
				}
				if !alive {
					break
				}
				time.Sleep(50 * time.Millisecond)
			}
			for _, pStr := range strings.Split(crashPIDs, ",") {
				var pid int
				_, _ = fmt.Sscanf(pStr, "%d", &pid)
				if pid > 0 {
					if _, serr := os.Stat(fmt.Sprintf("/proc/%d", pid)); serr == nil {
						t.Fatalf("%s: PID %d survived caller disconnect lifeline EOF cleanup", marker, pid)
					}
				}
			}
		})
	}
}
