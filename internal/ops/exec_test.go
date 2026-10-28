package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestMain doubles as the helper process: when GSD_OPS_EXEC_HELPER is set the
// test binary prints its arguments one per line and exits, so ExecFixedArgv can
// be exercised against a real executable without any shell.
func TestMain(m *testing.M) {
	if os.Getenv("GSD_OPS_EXEC_HELPER") == "1" {
		for _, a := range os.Args[1:] {
			os.Stdout.WriteString(a + "\n")
		}
		if os.Getenv("GSD_OPS_EXEC_FAIL") == "1" {
			os.Exit(3)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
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
	_ = time.Second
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
	if !errors.Is(err, ErrExecShellForbidden) {
		t.Fatalf("err = %v, want ErrExecShellForbidden", err)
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
