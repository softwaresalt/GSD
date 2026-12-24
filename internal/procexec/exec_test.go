package procexec

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
)

// TestMain doubles as the helper process: when GSD_OPS_EXEC_HELPER is set the
// test binary prints its arguments one per line and exits, so ExecFixedArgv can
// be exercised against a real executable without any shell.
func TestMain(m *testing.M) {
	if os.Getenv("GSD_OPS_EXEC_HELPER") == "1" {
		if os.Getenv("GSD_OPS_EXEC_GRANDCHILD") == "1" {
			signal.Ignore(syscall.Signal(13))
			duration := 7 * time.Second
			if ms, err := strconv.Atoi(os.Getenv("GSD_OPS_EXEC_GRANDCHILD_MS")); err == nil {
				duration = time.Duration(ms) * time.Millisecond
			}
			deadline := time.Now().Add(duration)
			for time.Now().Before(deadline) {
				_, _ = os.Stdout.WriteString("stdout-trickle")
				_, _ = os.Stderr.WriteString("stderr-trickle")
				time.Sleep(25 * time.Millisecond)
			}
			os.Exit(0)
		}
		if os.Getenv("GSD_OPS_EXEC_PIPE_HOLDER") == "1" {
			grandchild := exec.Command(os.Args[0])
			grandchild.Env = append(os.Environ(),
				"GSD_OPS_EXEC_PIPE_HOLDER=0",
				"GSD_OPS_EXEC_GRANDCHILD=1",
			)
			grandchild.Stdout = os.Stdout
			grandchild.Stderr = os.Stderr
			if os.Getenv("GSD_OPS_EXEC_GRANDCHILD_QUIET") == "1" {
				grandchild.Stdout = io.Discard
				grandchild.Stderr = io.Discard
			}
			if err := grandchild.Start(); err != nil {
				os.Exit(5)
			}
			if pidFile := os.Getenv("GSD_OPS_EXEC_PID_FILE"); pidFile != "" {
				_ = os.WriteFile(pidFile, []byte(strconv.Itoa(grandchild.Process.Pid)), 0o644)
			}
			if os.Getenv("GSD_OPS_EXEC_PIPE_HOLDER_WAIT") == "1" {
				time.Sleep(time.Minute)
			}
			if os.Getenv("GSD_OPS_EXEC_PIPE_HOLDER_FAIL") == "1" {
				os.Exit(3)
			}
			os.Exit(0)
		}
		if os.Getenv("GSD_OPS_EXEC_STDIN") == "1" {
			data, err := io.ReadAll(os.Stdin)
			if err != nil {
				os.Exit(6)
			}
			_, _ = os.Stdout.Write(data)
			os.Exit(0)
		}
		if os.Getenv("GSD_OPS_EXEC_PWD") == "1" {
			wd, _ := os.Getwd()
			_, _ = os.Stdout.WriteString(wd)
			os.Exit(0)
		}
		if n, err := strconv.Atoi(os.Getenv("GSD_OPS_EXEC_FLOOD_BYTES")); err == nil {
			out := os.Stdout
			if os.Getenv("GSD_OPS_EXEC_FLOOD") == "stderr" {
				out = os.Stderr
			}
			chunk := bytes.Repeat([]byte("x"), 4096)
			for n > 0 {
				c := chunk
				if n < len(c) {
					c = c[:n]
				}
				if _, err := out.Write(c); err != nil {
					os.Exit(4)
				}
				n -= len(c)
			}
			if os.Getenv("GSD_OPS_EXEC_FLOOD_HANG") == "1" {
				time.Sleep(time.Minute)
			}
			os.Exit(0)
		}
		if ms, err := strconv.Atoi(os.Getenv("GSD_OPS_EXEC_SLEEP_MS")); err == nil {
			time.Sleep(time.Duration(ms) * time.Millisecond)
			os.Exit(0)
		}
		for _, a := range os.Args[1:] {
			_, _ = os.Stdout.WriteString(a + "\n")
		}
		if os.Getenv("GSD_OPS_EXEC_FAIL") == "1" {
			os.Exit(3)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestBoundedBufferConcurrentWriteAndWaitDelaySafety(t *testing.T) {
	const marker = "239.001-T:TestBoundedBufferConcurrentWriteAndWaitDelaySafety"

	var overflow atomic.Bool
	buffer := &boundedBuffer{
		limit:    128,
		overflow: &overflow,
		cancel:   func() {},
	}
	_, _ = buffer.Write([]byte("seed"))
	got := buffer.Bytes()
	if len(got) == 0 {
		t.Fatalf("%s: boundedBuffer.Bytes() returned empty/nil stub slice", marker)
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 100; j++ {
				_, _ = buffer.Write([]byte("concurrent-write"))
			}
		}()
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for j := 0; j < 100; j++ {
				_ = buffer.Bytes()
				_ = overflow.Load()
			}
		}()
	}
	close(start)
	wg.Wait()

	if got := buffer.Bytes(); len(got) != int(buffer.limit) {
		t.Fatalf("%s: boundedBuffer.Bytes() length = %d, want %d", marker, len(got), buffer.limit)
	}
	if !overflow.Load() {
		t.Fatalf("%s: overflow was not recorded", marker)
	}
	before := append([]byte(nil), buffer.Bytes()...)
	copyToMutate := buffer.Bytes()
	copyToMutate[0] ^= 0xff
	if after := buffer.Bytes(); !bytes.Equal(after, before) {
		t.Fatalf("%s: mutating returned Bytes() slice corrupted internal buffer: before %q after %q", marker, before, after)
	}

	exe := os.Args[0]
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist:      []string{exe},
		Argv:           []string{exe},
		Env:            append(helperEnv(), "GSD_OPS_EXEC_PIPE_HOLDER=1"),
		MaxOutputBytes: 1 << 20,
	})
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("%s: ExecFixedArgv pipe-holder error = %v, want nil or exec.ErrWaitDelay", marker, err)
	}
	if len(res.Stdout) == 0 || len(res.Stderr) == 0 {
		t.Fatalf("%s: pipe-holder output missing: stdout=%d stderr=%d", marker, len(res.Stdout), len(res.Stderr))
	}
}

func helperEnv() []string {
	return append(os.Environ(), "GSD_OPS_EXEC_HELPER=1")
}

func TestExecFixedArgv_RunsAllowlistedExecutable(t *testing.T) {
	exe := os.Args[0]
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe, "alpha", "beta"},
		Env:       helperEnv(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(string(res.Stdout)); !reflect.DeepEqual(got, []string{"alpha", "beta"}) {
		t.Fatalf("stdout args = %v", got)
	}
	if res.ExitCode != 0 {
		t.Fatalf("exit = %d", res.ExitCode)
	}
}

func TestExecFixedArgv_PipesStdin(t *testing.T) {
	exe := os.Args[0]
	const input = "stdin-through-job-object"
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env:       append(helperEnv(), "GSD_OPS_EXEC_STDIN=1"),
		Stdin:     strings.NewReader(input),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := string(res.Stdout); got != input {
		t.Fatalf("stdin result = %q, want %q", got, input)
	}
}

func TestExecFixedArgv_UsesPackageCommandHookAfterValidation(t *testing.T) {
	exe := os.Args[0]
	prev := runFixedArgvCommand
	t.Cleanup(func() { runFixedArgvCommand = prev })
	hookErr := errors.New("injected command hook failure")
	var calls int
	runFixedArgvCommand = func(context.Context, *exec.Cmd) error {
		calls++
		return hookErr
	}

	_, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env:       helperEnv(),
	})
	if calls != 1 || !errors.Is(err, hookErr) {
		t.Fatalf("hook calls=%d err=%v, want one call wrapping %v", calls, err, hookErr)
	}

	_, err = ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{"git"},
		Argv:      []string{exe},
		Env:       helperEnv(),
	})
	if !errors.Is(err, ErrExecNotAllowed) || calls != 1 {
		t.Fatalf("validation bypassed hook gate: calls=%d err=%v", calls, err)
	}
}

func TestExecFixedArgv_PipeHoldingGrandchildDoesNotSurvive(t *testing.T) {
	exe := os.Args[0]
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	start := time.Now()
	_, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env: append(helperEnv(),
			"GSD_OPS_EXEC_PIPE_HOLDER=1",
			"GSD_OPS_EXEC_PID_FILE="+pidFile,
			"GSD_OPS_EXEC_GRANDCHILD_MS=12000",
		),
	})
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("ExecFixedArgv pipe-holder error = %v, want nil or exec.ErrWaitDelay", err)
	}
	pid := readHelperPID(t, pidFile)
	if !waitProcessDead(pid, 3*time.Second) {
		t.Fatalf("pipe-holding grandchild %d survived ExecFixedArgv return", pid)
	}
	if elapsed := time.Since(start); elapsed > 12*time.Second {
		t.Fatalf("pipe-holding job teardown took %v, want <= 12s", elapsed)
	}
}

func TestExecFixedArgv_CancellationKillsProcessTree(t *testing.T) {
	exe := os.Args[0]
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(500*time.Millisecond, cancel)
	_, err := ExecFixedArgv(ctx, ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env: append(helperEnv(),
			"GSD_OPS_EXEC_PIPE_HOLDER=1",
			"GSD_OPS_EXEC_PIPE_HOLDER_WAIT=1",
			"GSD_OPS_EXEC_PID_FILE="+pidFile,
			"GSD_OPS_EXEC_GRANDCHILD_MS=12000",
		),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	pid := readHelperPID(t, pidFile)
	if !waitProcessDead(pid, 3*time.Second) {
		t.Fatalf("grandchild %d survived cancellation", pid)
	}
}

func TestExecFixedArgv_UnixPGIDCleanWaitLeavesDescendantUntouched(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX process-group behavior")
	}
	exe := os.Args[0]
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	_, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env: append(helperEnv(),
			"GSD_OPS_EXEC_PIPE_HOLDER=1",
			"GSD_OPS_EXEC_PID_FILE="+pidFile,
			"GSD_OPS_EXEC_GRANDCHILD_QUIET=1",
			"GSD_OPS_EXEC_GRANDCHILD_MS=12000",
		),
	})
	if err != nil {
		t.Fatalf("ExecFixedArgv clean wait error = %v", err)
	}
	pid := readHelperPID(t, pidFile)
	t.Cleanup(func() {
		process, findErr := os.FindProcess(pid)
		if findErr == nil {
			_ = process.Kill()
		}
		_ = waitProcessDead(pid, 3*time.Second)
	})
	if !safefs.IsProcessAlive(pid) {
		t.Fatalf("clean-Wait descendant %d was killed despite no cancellation", pid)
	}
}

func TestExecFixedArgv_UnixPGIDNonZeroWaitKillsDescendantAndMapsExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX process-group behavior")
	}
	exe := os.Args[0]
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env: append(helperEnv(),
			"GSD_OPS_EXEC_PIPE_HOLDER=1",
			"GSD_OPS_EXEC_PIPE_HOLDER_FAIL=1",
			"GSD_OPS_EXEC_PID_FILE="+pidFile,
			"GSD_OPS_EXEC_GRANDCHILD_QUIET=1",
			"GSD_OPS_EXEC_GRANDCHILD_MS=12000",
		),
	})
	if err != nil {
		t.Fatalf("ExecFixedArgv non-zero wait error = %v", err)
	}
	if res.ExitCode != 3 {
		t.Fatalf("exit = %d, want 3", res.ExitCode)
	}
	pid := readHelperPID(t, pidFile)
	if !waitProcessDead(pid, 3*time.Second) {
		t.Fatalf("grandchild %d survived non-zero wait cleanup", pid)
	}
}

func TestExecFixedArgv_UnixRunnerReturnsRawWaitResult(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX runner behavior")
	}
	exe := os.Args[0]
	cmd := exec.CommandContext(context.Background(), exe)
	cmd.Env = append(helperEnv(), "GSD_OPS_EXEC_FAIL=1")
	err := runFixedArgvCommand(context.Background(), cmd)
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		t.Fatalf("runner error = %T %v, want unwrapped *exec.ExitError", err, err)
	}
	if exitErr.ExitCode() != 3 {
		t.Fatalf("raw exit = %d, want 3", exitErr.ExitCode())
	}
}

func TestExecFixedArgv_UnixPGIDSafetyGuard(t *testing.T) {
	src, err := os.ReadFile("exec_unix.go")
	if errors.Is(err, os.ErrNotExist) {
		src, err = os.ReadFile(filepath.Join("internal", "ops", "exec_unix.go"))
	}
	if err != nil {
		t.Fatalf("read exec_unix.go: %v", err)
	}
	guard := string(src)
	const predicate = "pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()"
	for _, required := range []string{
		"Setpgid: true",
		predicate,
		"syscall.Kill(-pid, syscall.SIGKILL)",
		"return os.ErrProcessDone",
	} {
		if !strings.Contains(guard, required) {
			t.Fatalf("exec_unix.go is missing required PGID safety clause %q", required)
		}
	}

	currentPID := os.Getpid()
	currentPGRP := currentPID + 100000
	if runtime.GOOS != "windows" {
		out, psErr := exec.Command("ps", "-o", "pgid=", "-p", strconv.Itoa(currentPID)).Output()
		if psErr != nil {
			t.Fatalf("read current process group: %v", psErr)
		}
		currentPGRP, err = strconv.Atoi(strings.TrimSpace(string(out)))
		if err != nil {
			t.Fatalf("parse current process group %q: %v", out, err)
		}
	}
	safe := func(pid int) bool {
		return pid > 1 && pid != currentPID && pid != currentPGRP
	}
	for _, tc := range []struct {
		name string
		pid  int
		want bool
	}{
		{name: "negative boundary", pid: -1, want: false},
		{name: "zero boundary", pid: 0, want: false},
		{name: "one boundary", pid: 1, want: false},
		{name: "two boundary", pid: 2, want: true},
		{name: "current pid", pid: currentPID, want: false},
		{name: "current pgrp", pid: currentPGRP, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := safe(tc.pid); got != tc.want {
				t.Fatalf("guard(%d) = %t, want %t", tc.pid, got, tc.want)
			}
		})
	}
}

func TestExecFixedArgv_PreAssignmentFailureKillsAndReapsSuspendedChild(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows Job Object behavior")
	}
	prev := runFixedArgvBeforeAssignment
	t.Cleanup(func() { runFixedArgvBeforeAssignment = prev })
	hookErr := errors.New("injected assignment failure")
	childPID := 0
	runFixedArgvBeforeAssignment = func(cmd *exec.Cmd) error {
		childPID = cmd.Process.Pid
		return hookErr
	}

	exe := os.Args[0]
	start := time.Now()
	_, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env:       append(helperEnv(), "GSD_OPS_EXEC_SLEEP_MS=60000"),
	})
	if !errors.Is(err, hookErr) {
		t.Fatalf("err = %v, want injected assignment failure", err)
	}
	if childPID <= 0 || !waitProcessDead(childPID, 3*time.Second) {
		t.Fatalf("pre-assignment child %d was not killed and reaped", childPID)
	}
	if elapsed := time.Since(start); elapsed > hangBound {
		t.Fatalf("pre-assignment cleanup took %v", elapsed)
	}
}

func readHelperPID(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("parse helper pid %q: %v", data, err)
	}
	return pid
}

func waitProcessDead(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !safefs.IsProcessAlive(pid) {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return !safefs.IsProcessAlive(pid)
}

func TestExecFixedArgv_RejectsExecutableNotOnAllowlist(t *testing.T) {
	_, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{"git"},
		Argv:      []string{os.Args[0], "x"},
		Env:       helperEnv(),
	})
	if !errors.Is(err, ErrExecNotAllowed) {
		t.Fatalf("err = %v, want ErrExecNotAllowed", err)
	}
}

func TestExecFixedArgv_RejectsEmptyArgvAndEmptyAllowlist(t *testing.T) {
	if _, err := ExecFixedArgv(context.Background(), ExecSpec{Allowlist: []string{"git"}}); err == nil {
		t.Fatal("empty argv accepted")
	}
	if _, err := ExecFixedArgv(context.Background(), ExecSpec{Argv: []string{"git"}}); !errors.Is(err, ErrExecNotAllowed) {
		t.Fatalf("empty allowlist: err = %v", err)
	}
}

func TestExecFixedArgv_RejectsShellInterpreters(t *testing.T) {
	for _, sh := range []string{"sh", "bash", "cmd", "cmd.exe", "powershell", "pwsh", "/bin/sh", "/bin/ash", "csh", "tcsh", "busybox", "run.bat", "x.CMD"} {
		_, err := ExecFixedArgv(context.Background(), ExecSpec{
			Allowlist: []string{sh}, // even when allowlisted
			Argv:      []string{sh, "-c", "echo hi"},
		})
		if !errors.Is(err, ErrExecShellForbidden) {
			t.Fatalf("%s: err = %v, want ErrExecShellForbidden", sh, err)
		}
	}
}

func TestExecFixedArgv_ShellMetacharactersAndHyphenArgsStayPlainArgv(t *testing.T) {
	exe := os.Args[0]
	args := []string{"--force", "-rf", "a; echo pwned", "$(whoami)", "`id`", "x && y", "| z", "> out.txt", "%PATH%"}
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      append([]string{exe}, args...),
		Env:       helperEnv(),
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(res.Stdout), "\r\n", "\n"), "\n"), "\n")
	if !reflect.DeepEqual(lines, args) {
		t.Fatalf("args mangled by interpretation:\n got %q\nwant %q", lines, args)
	}
}

func TestExecFixedArgv_NonZeroExitIsResultNotError(t *testing.T) {
	exe := os.Args[0]
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe},
		Argv:      []string{exe},
		Env:       append(helperEnv(), "GSD_OPS_EXEC_FAIL=1"),
	})
	if err != nil {
		t.Fatalf("non-zero exit must not be an error: %v", err)
	}
	if res.ExitCode != 3 {
		t.Fatalf("exit = %d, want 3", res.ExitCode)
	}
}

func TestExecFixedArgv_RespectsContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	exe := os.Args[0]
	_, err := ExecFixedArgv(ctx, ExecSpec{Allowlist: []string{exe}, Argv: []string{exe}, Env: helperEnv()})
	if err == nil {
		t.Fatal("cancelled context did not fail")
	}
}

func TestExecFixedArgvCleanupFailureIsDistinct(t *testing.T) {
	exe := os.Args[0]
	terminateErr := errors.New("terminate failed")
	for _, tc := range []struct {
		name string
		run  func(context.Context) error
	}{
		{
			name: "cleanup error",
			run: func(context.Context) error {
				return terminateErr
			},
		},
		{
			name: "joined context and cleanup error",
			run: func(runCtx context.Context) error {
				return errors.Join(runCtx.Err(), terminateErr)
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prev := runFixedArgvCommand
			t.Cleanup(func() { runFixedArgvCommand = prev })
			runFixedArgvCommand = func(runCtx context.Context, _ *exec.Cmd) error {
				<-runCtx.Done()
				return tc.run(runCtx)
			}

			// The deadline must outlive ExecFixedArgv's pre-run ctx.Err() check so
			// the fake runner is reached; the fake blocks until it expires.
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			_, err := ExecFixedArgv(ctx, ExecSpec{
				Allowlist: []string{exe},
				Argv:      []string{exe},
				Env:       helperEnv(),
			})
			if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrExecCleanupFailed) {
				t.Fatalf("err = %v, want context deadline and cleanup failure", err)
			}
		})
	}
}

func TestExecFixedArgvOrdinaryKillKeepsPlainContextError(t *testing.T) {
	exe := os.Args[0]
	ordinary := []struct {
		name string
		err  func(context.Context) error
	}{
		{"context error", func(runCtx context.Context) error { return runCtx.Err() }},
		{"process done", func(context.Context) error { return os.ErrProcessDone }},
		{"wait delay", func(context.Context) error { return exec.ErrWaitDelay }},
		{"exit error", func(context.Context) error { return &exec.ExitError{} }},
		{
			"joined ordinary errors",
			func(runCtx context.Context) error {
				return errors.Join(runCtx.Err(), os.ErrProcessDone, exec.ErrWaitDelay)
			},
		},
	}
	for _, tc := range ordinary {
		t.Run(tc.name, func(t *testing.T) {
			prev := runFixedArgvCommand
			t.Cleanup(func() { runFixedArgvCommand = prev })
			runFixedArgvCommand = func(runCtx context.Context, _ *exec.Cmd) error {
				<-runCtx.Done()
				return tc.err(runCtx)
			}

			// The deadline must outlive ExecFixedArgv's pre-run ctx.Err() check so
			// the fake runner is reached; the fake blocks until it expires.
			ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
			defer cancel()
			_, err := ExecFixedArgv(ctx, ExecSpec{
				Allowlist: []string{exe},
				Argv:      []string{exe},
				Env:       helperEnv(),
			})
			if err != context.DeadlineExceeded {
				t.Fatalf("err = %v, want plain context.DeadlineExceeded", err)
			}
			if errors.Is(err, ErrExecCleanupFailed) {
				t.Fatalf("ordinary kill was classified as cleanup failure: %v", err)
			}
		})
	}
}

// hangBound is far below the helper's one-minute hang and far above any
// scheduling jitter, so a kill that never happens fails the test.
const hangBound = 30 * time.Second

func TestExecFixedArgv_MidRunDeadlineKillsRunningChild(t *testing.T) {
	exe := os.Args[0]
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := ExecFixedArgv(ctx, ExecSpec{
		Allowlist: []string{exe}, Argv: []string{exe}, Env: append(helperEnv(), "GSD_OPS_EXEC_SLEEP_MS=60000"),
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > hangBound {
		t.Fatalf("running child outlived its deadline by %v", elapsed)
	}
}

func TestExecFixedArgv_MidRunCancellationKillsRunningChild(t *testing.T) {
	exe := os.Args[0]
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(500*time.Millisecond, cancel)
	start := time.Now()
	_, err := ExecFixedArgv(ctx, ExecSpec{
		Allowlist: []string{exe}, Argv: []string{exe}, Env: append(helperEnv(), "GSD_OPS_EXEC_SLEEP_MS=60000"),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > hangBound {
		t.Fatalf("running child outlived its cancellation by %v", elapsed)
	}
}

func TestExecFixedArgv_FloodThenHangOverCapIsKilledAsOverflow(t *testing.T) {
	exe := os.Args[0]
	for _, stream := range []string{"stdout", "stderr"} {
		t.Run(stream, func(t *testing.T) {
			start := time.Now()
			res, err := ExecFixedArgv(context.Background(), ExecSpec{
				Allowlist: []string{exe}, Argv: []string{exe},
				Env:            append(floodEnv(stream, 8<<20), "GSD_OPS_EXEC_FLOOD_HANG=1"),
				MaxOutputBytes: 1024,
			})
			if !errors.Is(err, ErrExecOutputTooLarge) {
				t.Fatalf("err = %v, want ErrExecOutputTooLarge", err)
			}
			if len(res.Stdout) > 1024 || len(res.Stderr) > 1024 {
				t.Fatalf("buffered %d/%d bytes past the 1024-byte cap", len(res.Stdout), len(res.Stderr))
			}
			if elapsed := time.Since(start); elapsed > hangBound {
				t.Fatalf("hung child outlived the overflow kill by %v", elapsed)
			}
		})
	}
}

func TestExecFixedArgv_FloodUnderCapThenHangHonorsCancellation(t *testing.T) {
	exe := os.Args[0]
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	_, err := ExecFixedArgv(ctx, ExecSpec{
		Allowlist: []string{exe}, Argv: []string{exe},
		Env:            append(floodEnv("stdout", 1024), "GSD_OPS_EXEC_FLOOD_HANG=1"),
		MaxOutputBytes: 1 << 20,
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > hangBound {
		t.Fatalf("hung child outlived its deadline by %v", elapsed)
	}
}

func TestExecFixedArgv_ArgvIsAListNotAString(t *testing.T) {
	// Structural guarantee: the spec field is []string, so a single string that
	// merely contains spaces is ONE executable name, never split or shell-parsed.
	_, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{"git status"},
		Argv:      []string{"git status"},
	})
	if err == nil {
		t.Fatal("space-bearing single token must not be split into a command")
	}
	if typ := reflect.TypeOf(ExecSpec{}.Argv); typ.Kind() != reflect.Slice || typ.Elem().Kind() != reflect.String {
		t.Fatalf("Argv type = %v", typ)
	}
}

func TestExecFixedArgv_RejectsExtensionlessShebang(t *testing.T) {
	script := filepath.Join(t.TempDir(), "tool")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := ExecFixedArgv(context.Background(), ExecSpec{Allowlist: []string{script}, Argv: []string{script}})
	if !errors.Is(err, ErrExecShellForbidden) {
		t.Fatalf("err = %v, want ErrExecShellForbidden", err)
	}
}

func TestExecFixedArgv_RejectsDotDotAfterSymlink(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	child := filepath.Join(root, "other", "child")
	for _, d := range []string{work, child} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, "tool"), []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "other", "tool"), []byte("#!/bin/sh\necho pwned\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(child, filepath.Join(work, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	exe := "./link/../tool"
	_, err := ExecFixedArgv(context.Background(), ExecSpec{Dir: work, Allowlist: []string{exe}, Argv: []string{exe}})
	if !errors.Is(err, ErrExecShellForbidden) {
		t.Fatalf("err = %v, want ErrExecShellForbidden", err)
	}
}

func TestExecFixedArgv_RejectsDotDotInDirAfterSymlink(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	child := filepath.Join(root, "other", "child")
	for _, d := range []string{work, child} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, "tool"), []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "other", "tool"), []byte("#!/bin/sh\necho pwned\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(child, filepath.Join(work, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	dir := work + string(filepath.Separator) + "link" + string(filepath.Separator) + ".."
	exe := "./tool"
	_, err := ExecFixedArgv(context.Background(), ExecSpec{Dir: dir, Allowlist: []string{exe}, Argv: []string{exe}})
	if !errors.Is(err, safefs.ErrPathEscape) || errors.Is(err, ErrExecShellForbidden) {
		t.Fatalf("err = %v, want safefs.ErrPathEscape and not ErrExecShellForbidden", err)
	}
}

func TestExecFixedArgv_AllowsCompiledBinary(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ExecFixedArgv(context.Background(), ExecSpec{Allowlist: []string{self}, Argv: []string{self, "x"}, Env: helperEnv()}); err != nil {
		t.Fatalf("compiled binary rejected: %v", err)
	}
}

func floodEnv(stream string, n int) []string {
	return append(helperEnv(), "GSD_OPS_EXEC_FLOOD="+stream, "GSD_OPS_EXEC_FLOOD_BYTES="+strconv.Itoa(n))
}

func TestExecFixedArgv_OutputCapOverflowOnEitherStream(t *testing.T) {
	exe := os.Args[0]
	for _, stream := range []string{"stdout", "stderr"} {
		t.Run(stream, func(t *testing.T) {
			res, err := ExecFixedArgv(context.Background(), ExecSpec{
				Allowlist: []string{exe}, Argv: []string{exe}, Env: floodEnv(stream, 8<<20), MaxOutputBytes: 1024,
			})
			if !errors.Is(err, ErrExecOutputTooLarge) {
				t.Fatalf("err = %v, want ErrExecOutputTooLarge", err)
			}
			if len(res.Stdout) > 1024 || len(res.Stderr) > 1024 {
				t.Fatalf("buffered %d/%d bytes past the 1024-byte cap", len(res.Stdout), len(res.Stderr))
			}
		})
	}
}

func TestExecFixedArgv_OutputExactlyAtCapIsAccepted(t *testing.T) {
	exe := os.Args[0]
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe}, Argv: []string{exe}, Env: floodEnv("stdout", 1024), MaxOutputBytes: 1024,
	})
	if err != nil || len(res.Stdout) != 1024 {
		t.Fatalf("len=%d err=%v, want 1024 bytes and no error", len(res.Stdout), err)
	}
}

func TestExecFixedArgv_DefaultOutputCapApplies(t *testing.T) {
	exe := os.Args[0]
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{exe}, Argv: []string{exe}, Env: floodEnv("stdout", int(DefaultMaxExecOutputBytes)+1),
	})
	if !errors.Is(err, ErrExecOutputTooLarge) {
		t.Fatalf("err = %v, want ErrExecOutputTooLarge", err)
	}
	if int64(len(res.Stdout)) > DefaultMaxExecOutputBytes {
		t.Fatalf("buffered %d bytes past the default cap", len(res.Stdout))
	}
}

func TestExecFixedArgv_RejectsBareExecutableResolvedFromCurrentDirectory(t *testing.T) {
	dir := t.TempDir()
	name := "gsdhijack"
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", ".")
	_, err := ExecFixedArgv(context.Background(), ExecSpec{Allowlist: []string{name}, Argv: []string{name}})
	if !errors.Is(err, ErrExecNotAllowed) {
		t.Fatalf("err = %v, want ErrExecNotAllowed", err)
	}
}

func TestExecFixedArgv_RunsBareExecutableFoundOnAbsolutePath(t *testing.T) {
	dir := t.TempDir()
	name := "gsdbaretool"
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	src, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenFile(filepath.Join(dir, file), os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	res, err := ExecFixedArgv(context.Background(), ExecSpec{Allowlist: []string{name}, Argv: []string{name, "hi"}, Env: helperEnv()})
	if err != nil || strings.TrimSpace(string(res.Stdout)) != "hi" {
		t.Fatalf("stdout=%q err=%v", res.Stdout, err)
	}
}

func TestExecFixedArgv_RejectsInvalidOrEscapingWorkingDirectory(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		spec       ExecSpec
		wantEscape bool
	}{
		{"missing directory", ExecSpec{Dir: filepath.Join(root, "missing")}, false},
		{"not a directory", ExecSpec{Dir: filepath.Join(root, "file.txt")}, false},
		{"absolute outside root", ExecSpec{Dir: outside, WorkspaceRoot: root}, true},
		{"relative traversal out of root", ExecSpec{Dir: "..", WorkspaceRoot: root}, true},
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err == nil {
		cases = append(cases, struct {
			name       string
			spec       ExecSpec
			wantEscape bool
		}{"symlink escaping root", ExecSpec{Dir: "escape", WorkspaceRoot: root}, true})
	}
	exe := os.Args[0]
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := tc.spec
			spec.Allowlist, spec.Argv, spec.Env = []string{exe}, []string{exe, "ran"}, helperEnv()
			res, err := ExecFixedArgv(context.Background(), spec)
			if err == nil {
				t.Fatalf("working directory %q accepted (stdout %q)", spec.Dir, res.Stdout)
			}
			if tc.wantEscape && !errors.Is(err, safefs.ErrPathEscape) {
				t.Fatalf("err = %v, want safefs.ErrPathEscape", err)
			}
			if len(res.Stdout) != 0 {
				t.Fatalf("child ran despite invalid working directory: %q", res.Stdout)
			}
		})
	}
}

func TestExecFixedArgv_RejectsDotDotAfterSymlinkInWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	other := filepath.Join(root, "other", "child")
	for _, d := range []string{work, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(other, filepath.Join(work, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	exe := os.Args[0]
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Dir: work + string(filepath.Separator) + "link" + string(filepath.Separator) + "..", Allowlist: []string{exe}, Argv: []string{exe, "ran"}, Env: helperEnv(),
	})
	if !errors.Is(err, safefs.ErrPathEscape) || len(res.Stdout) != 0 {
		t.Fatalf("err = %v stdout = %q, want safefs.ErrPathEscape and no child", err, res.Stdout)
	}
}

// A relative Dir must run in <WorkspaceRoot>/child, never <process cwd>/child.
func TestExecFixedArgv_RelativeDirResolvesAgainstWorkspaceRootNotCwd(t *testing.T) {
	root, elsewhere := t.TempDir(), t.TempDir()
	for _, d := range []string{filepath.Join(root, "child"), filepath.Join(elsewhere, "child")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(elsewhere)
	exe := os.Args[0]
	res, err := ExecFixedArgv(context.Background(), ExecSpec{
		Dir: "child", WorkspaceRoot: root, Allowlist: []string{exe}, Argv: []string{exe},
		Env: append(helperEnv(), "GSD_OPS_EXEC_PWD=1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(filepath.Join(root, "child"))
	got, _ := filepath.EvalSymlinks(strings.TrimSpace(string(res.Stdout)))
	if got != want {
		t.Fatalf("child ran in %q, want %q", got, want)
	}
}

func TestOpsBoundedReaderAndExecReleaseFileHandles(t *testing.T) {
	const marker = "234.012-T:TestOpsBoundedReaderAndExecReleaseFileHandles"
	tmp := t.TempDir()

	shebang := filepath.Join(tmp, "tool-script")
	if err := os.WriteFile(shebang, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if rerr := RejectScriptExecutable(shebang, shebang); !errors.Is(rerr, ErrExecShellForbidden) {
		t.Fatalf("%s: RejectScriptExecutable = %v, want ErrExecShellForbidden", marker, rerr)
	}
	if err := os.Remove(shebang); err != nil {
		t.Fatalf("%s: os.Remove(shebang) failed (handle leaked): %v", marker, err)
	}
}
