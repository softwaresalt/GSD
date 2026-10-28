package ops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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
