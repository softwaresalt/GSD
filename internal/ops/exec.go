package ops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var (
	// ErrExecNotAllowed is returned when argv[0] is not on the operation's allowlist.
	ErrExecNotAllowed = errors.New("executable not on allowlist")
	// ErrExecShellForbidden is returned when argv[0] is a shell interpreter,
	// even if allowlisted: no shell may appear anywhere on the exec path.
	ErrExecShellForbidden = errors.New("shell interpreters are forbidden")
)

var shellNames = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "fish": true,
	"ash": true, "csh": true, "tcsh": true, "rbash": true, "busybox": true,
	"cmd": true, "powershell": true, "pwsh": true,
}

// ExecSpec describes one fixed-argv invocation. Argv is a list, never a string.
type ExecSpec struct {
	// Allowlist is the per-operation set of permitted executables (exact match
	// against Argv[0]).
	Allowlist []string
	Argv      []string
	Dir       string
	// Env, when non-nil, replaces the child environment.
	Env []string
}

// ExecResult is the outcome of a completed process.
type ExecResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

func isShell(exe string) bool {
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(exe, `\`, "/")))
	base = strings.TrimSuffix(base, ".exe")
	return shellNames[base]
}

// ExecFixedArgv runs Argv[0] with Argv[1:] through exec.CommandContext. No shell
// is involved: arguments (including those beginning with "-" or containing shell
// metacharacters) reach the child as plain argv elements. A non-zero exit is
// reported in ExecResult.ExitCode, not as an error; errors are validation,
// start, or context failures.
func ExecFixedArgv(ctx context.Context, spec ExecSpec) (ExecResult, error) {
	if len(spec.Argv) == 0 || spec.Argv[0] == "" {
		return ExecResult{}, errors.New("exec: empty argv")
	}
	exe := spec.Argv[0]
	allowed := false
	for _, a := range spec.Allowlist {
		if a == exe {
			allowed = true
			break
		}
	}
	if !allowed {
		return ExecResult{}, fmt.Errorf("%w: %q", ErrExecNotAllowed, exe)
	}
	if isShell(exe) {
		return ExecResult{}, fmt.Errorf("%w: %q", ErrExecShellForbidden, exe)
	}
	if low := strings.ToLower(exe); strings.HasSuffix(low, ".bat") || strings.HasSuffix(low, ".cmd") {
		return ExecResult{}, fmt.Errorf("%w: batch script %q", ErrExecShellForbidden, exe)
	}
	if err := rejectScriptExecutable(exe, spec.Dir); err != nil {
		return ExecResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return ExecResult{}, err
	}
	cmd := exec.CommandContext(ctx, exe, spec.Argv[1:]...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = spec.Dir
	if spec.Env != nil {
		cmd.Env = spec.Env
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	runErr := cmd.Run()
	res := ExecResult{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) && ctx.Err() == nil {
			res.ExitCode = ee.ExitCode()
			return res, nil
		}
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, fmt.Errorf("exec: %w", runErr)
	}
	return res, nil
}

// rejectScriptExecutable resolves exe the way the OS would and rejects shell
// and batch targets, including extensionless "#!" scripts. A resolved regular
// file whose first bytes cannot be read fails closed.
func rejectScriptExecutable(exe, dir string) error {
	var resolved string
	if strings.ContainsAny(exe, `/\`) {
		// Join cleans ".." lexically while the OS resolves it after symlinks,
		// so inspection and execution could target different files.
		for _, el := range strings.FieldsFunc(exe, func(r rune) bool { return r == '/' || r == '\\' }) {
			if el == ".." {
				return fmt.Errorf("%w: ambiguous path %q", ErrExecShellForbidden, exe)
			}
		}
		resolved = exe
		if !filepath.IsAbs(resolved) && dir != "" {
			// The OS resolves Dir (including "..") after following symlinks;
			// canonicalize it the same way so the inspected file is the executed one.
			rd, err := filepath.EvalSymlinks(dir)
			if err != nil {
				return fmt.Errorf("%w: cannot canonicalize working directory %q: %v", ErrExecShellForbidden, dir, err)
			}
			resolved = filepath.Join(rd, resolved)
		}
	} else if p, err := exec.LookPath(exe); err == nil {
		resolved = p
	} else {
		return nil
	}
	if isShell(resolved) {
		return fmt.Errorf("%w: %q", ErrExecShellForbidden, exe)
	}
	if low := strings.ToLower(resolved); strings.HasSuffix(low, ".bat") || strings.HasSuffix(low, ".cmd") {
		return fmt.Errorf("%w: batch script %q", ErrExecShellForbidden, exe)
	}
	st, err := os.Stat(resolved)
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	f, err := os.Open(resolved)
	if err != nil {
		return fmt.Errorf("exec: inspect %q: %w", exe, err)
	}
	defer f.Close()
	var magic [2]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil // shorter than 2 bytes cannot be a shebang
		}
		return fmt.Errorf("exec: inspect %q: %w", exe, err)
	}
	if magic[0] == '#' && magic[1] == '!' {
		return fmt.Errorf("%w: shebang script %q", ErrExecShellForbidden, exe)
	}
	return nil
}
