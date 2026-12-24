package procexec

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
	"sync"
	"sync/atomic"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
)

var (
	// ErrExecNotAllowed is returned when argv[0] is not on the operation's allowlist.
	ErrExecNotAllowed = errors.New("executable not on allowlist")
	// ErrExecShellForbidden is returned when argv[0] is a shell interpreter,
	// even if allowlisted: no shell may appear anywhere on the exec path.
	ErrExecShellForbidden = errors.New("shell interpreters are forbidden")
	// ErrExecOutputTooLarge is returned when a child's stdout or stderr exceeds
	// the configured cap.
	ErrExecOutputTooLarge = errors.New("exec output exceeds limit")
	// ErrExecCleanupFailed is returned when a context-expired process could not be
	// cleaned up reliably.
	ErrExecCleanupFailed = errors.New("exec cleanup failed")
)

// DefaultMaxExecOutputBytes caps each of stdout and stderr when
// ExecSpec.MaxOutputBytes is not positive.
const DefaultMaxExecOutputBytes int64 = 16 << 20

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
	// Stdin, when non-nil, supplies the child's standard input.
	Stdin io.Reader
	// MaxOutputBytes caps each of stdout and stderr; <= 0 selects
	// DefaultMaxExecOutputBytes.
	MaxOutputBytes int64
	// WorkspaceRoot, when non-empty, requires Dir (relative Dir is resolved
	// against it) to resolve inside it.
	WorkspaceRoot string
}

var (
	runFixedArgvCommand          = runFixedArgvDefault
	runFixedArgvBeforeAssignment func(*exec.Cmd) error
)

func runFixedArgvDefault(_ context.Context, cmd *exec.Cmd) error {
	return cmd.Run()
}

// ExecResult is the outcome of a completed process.
type ExecResult struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// IsShell reports whether exe names a shell interpreter, ignoring directory,
// case, and a trailing ".exe".
func IsShell(exe string) bool {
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
	if IsShell(exe) {
		return ExecResult{}, fmt.Errorf("%w: %q", ErrExecShellForbidden, exe)
	}
	if low := strings.ToLower(exe); strings.HasSuffix(low, ".bat") || strings.HasSuffix(low, ".cmd") {
		return ExecResult{}, fmt.Errorf("%w: batch script %q", ErrExecShellForbidden, exe)
	}
	// A bare name is resolved once, here, and the absolute result is both
	// inspected and executed, so neither PATH entries relative to the current
	// directory nor cmd.Dir can redirect it to a different binary.
	execPath := exe
	if !strings.ContainsAny(exe, `/\`) {
		p, lerr := exec.LookPath(exe)
		switch {
		case errors.Is(lerr, exec.ErrDot), lerr == nil && !filepath.IsAbs(p):
			return ExecResult{}, fmt.Errorf("%w: relative PATH resolution for %q", ErrExecNotAllowed, exe)
		case lerr == nil:
			execPath = p
		}
	}
	resolvedDir := ""
	if spec.Dir != "" {
		var derr error
		if resolvedDir, derr = ValidateWorkingDir(spec.Dir, spec.WorkspaceRoot); derr != nil {
			return ExecResult{}, derr
		}
	}
	if err := RejectScriptExecutable(execPath, resolvedDir); err != nil {
		return ExecResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return ExecResult{}, err
	}
	limit := spec.MaxOutputBytes
	if limit <= 0 {
		limit = DefaultMaxExecOutputBytes
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var overflow atomic.Bool
	out := &boundedBuffer{limit: limit, overflow: &overflow, cancel: cancel}
	errb := &boundedBuffer{limit: limit, overflow: &overflow, cancel: cancel}
	cmd := exec.CommandContext(runCtx, execPath, spec.Argv[1:]...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = resolvedDir
	if spec.Env != nil {
		cmd.Env = spec.Env
	}
	cmd.Stdin = spec.Stdin
	cmd.Stdout, cmd.Stderr = out, errb
	if runFixedArgvCommand == nil {
		return ExecResult{}, errors.New("exec: no process runner configured")
	}
	runErr := runFixedArgvCommand(runCtx, cmd)
	res := ExecResult{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	if overflow.Load() {
		return res, fmt.Errorf("%w: limit %d bytes", ErrExecOutputTooLarge, limit)
	}
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) && ctx.Err() == nil {
			res.ExitCode = ee.ExitCode()
			return res, nil
		}
		if ctx.Err() != nil {
			if !ordinaryExpiredRunError(runErr) {
				return res, errors.Join(ctx.Err(), fmt.Errorf("%w: %v", ErrExecCleanupFailed, runErr))
			}
			return res, ctx.Err()
		}
		return res, fmt.Errorf("exec: %w", runErr)
	}
	return res, nil
}

func ordinaryExpiredRunError(err error) bool {
	if err == nil {
		return false
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		leaves := joined.Unwrap()
		if len(leaves) == 0 {
			return false
		}
		for _, leaf := range leaves {
			if !ordinaryExpiredRunError(leaf) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		leaf := wrapped.Unwrap()
		return leaf != nil && ordinaryExpiredRunError(leaf)
	}
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) ||
		errors.Is(err, context.Canceled) ||
		errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, os.ErrProcessDone) ||
		errors.Is(err, exec.ErrWaitDelay)
}

// boundedBuffer keeps at most limit bytes. On the first byte past the limit it
// records the overflow and cancels the run so a runaway child is killed, then
// keeps discarding so the child never blocks on a full pipe.
type boundedBuffer struct {
	mu       sync.Mutex
	buf      bytes.Buffer
	limit    int64
	overflow *atomic.Bool
	cancel   context.CancelFunc
}

func (b *boundedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	room := b.limit - int64(b.buf.Len())
	if int64(len(p)) <= room {
		n, err := b.buf.Write(p)
		b.mu.Unlock()
		return n, err
	}
	if room > 0 {
		b.buf.Write(p[:room])
	}
	shouldCancel := b.overflow != nil && !b.overflow.Swap(true) && b.cancel != nil
	b.mu.Unlock()
	if shouldCancel {
		b.cancel()
	}
	return len(p), nil
}

func (b *boundedBuffer) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() == 0 {
		return nil
	}
	return append([]byte(nil), b.buf.Bytes()...)
}

// ValidateWorkingDir resolves dir to the canonical absolute directory the child
// will run in. With a workspaceRoot, dir (relative dirs are taken relative to
// the root) must resolve inside it; without one it is canonicalized against
// the process's current directory. A ".." that follows a symlink is refused
// because lexical and OS resolution would disagree. The returned path, never
// the raw dir, must be assigned to cmd.Dir.
func ValidateWorkingDir(dir, workspaceRoot string) (string, error) {
	base := ""
	// Failures of Abs/Getwd/EvalSymlinks here only leave base empty: base merely
	// seeds the lexical ".."-after-link walk, and a real failure fails closed
	// later in safefs.ResolveContainedPath / filepath.Abs / EvalSymlinks / os.Stat.
	if workspaceRoot != "" {
		if abs, err := filepath.Abs(workspaceRoot); err == nil {
			base, _ = filepath.EvalSymlinks(abs)
		}
	} else if wd, err := os.Getwd(); err == nil {
		base, _ = filepath.EvalSymlinks(wd)
	}
	if err := rejectDotDotAfterLink(base, dir); err != nil {
		return "", err
	}
	var resolved string
	if workspaceRoot != "" {
		r, err := safefs.ResolveContainedPath(workspaceRoot, dir)
		if err != nil {
			return "", fmt.Errorf("exec: working directory: %w", err)
		}
		resolved = r
	} else {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return "", fmt.Errorf("exec: working directory %q: %w", dir, err)
		}
		if resolved, err = filepath.EvalSymlinks(abs); err != nil {
			return "", fmt.Errorf("exec: working directory %q: %w", dir, err)
		}
	}
	if st, err := os.Stat(resolved); err != nil || !st.IsDir() {
		return "", fmt.Errorf("exec: working directory %q is not an existing directory", dir)
	}
	return resolved, nil
}

// rejectDotDotAfterLink walks dir component by component (starting at base for
// a relative dir) and refuses any ".." that follows a symlink or reparse point.
func rejectDotDotAfterLink(base, dir string) error {
	cur, rest := base, dir
	if filepath.IsAbs(dir) {
		vol := filepath.VolumeName(dir)
		cur, rest = vol+string(filepath.Separator), dir[len(vol):]
	}
	sawLink := false
	for _, comp := range strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' }) {
		switch comp {
		case ".":
			continue
		case "..":
			if sawLink {
				return fmt.Errorf("%w: ambiguous working directory %q (\"..\" after a symlink)", safefs.ErrPathEscape, dir)
			}
			cur = filepath.Dir(cur)
			continue
		}
		cur = filepath.Join(cur, comp)
		if fi, err := os.Lstat(cur); err == nil && fi.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			sawLink = true
		}
	}
	return nil
}

// RejectScriptExecutable resolves exe the way the OS would and rejects shell
// and batch targets, including extensionless "#!" scripts. A resolved regular
// file whose first bytes cannot be read fails closed.
func RejectScriptExecutable(exe, dir string) error {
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
	if IsShell(resolved) {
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
	defer func() { _ = f.Close() }()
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
