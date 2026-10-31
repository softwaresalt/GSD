//go:build !windows

package shipmentclose

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// isProcessAlivePlatform probes pid with signal 0 and treats a zombie as not alive. Only a definite "no such
// process" answer proves the PID absent; any other probe failure is unknown liveness and reports alive.
func isProcessAlivePlatform(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return true
	}
	if !classifyProbeError(proc.Signal(syscall.Signal(0))) {
		return false
	}
	return !isZombieProcess(pid)
}

// classifyProbeError reports whether a signal-0 probe result means the process is alive or unknown. nil and EPERM
// (the process exists under another user) are alive; ESRCH, which os.Process.Signal surfaces as os.ErrProcessDone,
// is the only proof of absence. Any other error (EACCES, ENOSYS from a seccomp filter, ...) fails closed as alive.
func classifyProbeError(err error) bool {
	if err == nil || errors.Is(err, syscall.EPERM) {
		return true
	}
	return !errors.Is(err, os.ErrProcessDone) && !errors.Is(err, syscall.ESRCH)
}

// isZombieProcess reports whether /proc/<pid>/stat shows pid as a zombie or dead process. Signal 0 succeeds for
// a zombie, so liveness needs this extra check; a missing or unreadable stat file is not a zombie.
func isZombieProcess(pid int) bool {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	state, ok := parseProcStatState(string(raw))
	return ok && (state == 'Z' || state == 'X')
}

// parseProcStatState extracts the process state from a /proc/<pid>/stat line. The comm field may contain spaces
// and parentheses, so the state is the first character after the last ") ".
func parseProcStatState(content string) (state byte, ok bool) {
	idx := strings.LastIndex(content, ") ")
	if idx < 0 || idx+2 >= len(content) {
		return 0, false
	}
	return content[idx+2], true
}

// killSubprocessTree best-effort kills the process group led by pid, which can outlive its leader.
func killSubprocessTree(pid int) {
	if pid > 1 {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}
}

// cleanupSubprocessGroupAfterExit kills any descendants left in the process group of a ship child that has already
// been reaped; ESRCH for an already-empty group is tolerated.
func cleanupSubprocessGroupAfterExit(pid int) {
	killSubprocessTree(pid)
}

// configureSubprocessGroup runs cmd in its own process group and kills the whole group on cancellation.
func configureSubprocessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return cmd.Process.Kill()
		}
		return nil
	}
}
