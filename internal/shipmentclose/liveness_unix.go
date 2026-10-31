//go:build !windows

package shipmentclose

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// isProcessAlivePlatform probes pid with signal 0; EPERM means the process exists but belongs to another user.
func isProcessAlivePlatform(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// configureSubprocessGroup runs cmd in its own process group and kills the whole group on cancellation.
//
//nolint:unused // wired into executeShipSubprocessDefault by 223.002-T; remove this directive then.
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
