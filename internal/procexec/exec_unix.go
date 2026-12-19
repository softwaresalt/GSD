//go:build unix

package procexec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
)

func init() {
	runFixedArgvCommand = runFixedArgvUnixPGID
}

func runFixedArgvUnixPGID(_ context.Context, cmd *exec.Cmd) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var cancelInvoked atomic.Bool
	cmd.Cancel = func() error {
		cancelInvoked.Store(true)
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		err := killExecProcessGroup(cmd.Process.Pid)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}

	if err := cmd.Start(); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	waitErr := cmd.Wait()
	if waitErr == nil && !cancelInvoked.Load() {
		return nil
	}
	cleanupErr := killExecProcessGroup(pid)
	if cleanupErr == nil || errors.Is(cleanupErr, syscall.ESRCH) || errors.Is(cleanupErr, os.ErrProcessDone) {
		return waitErr
	}
	if waitErr == nil {
		return fmt.Errorf("exec: cleanup process group: %w", cleanupErr)
	}
	return fmt.Errorf("exec: wait %v; cleanup process group: %w", waitErr, cleanupErr)
}

func killExecProcessGroup(pid int) error {
	if !safeExecProcessGroupPID(pid) {
		return os.ErrProcessDone
	}
	return syscall.Kill(-pid, syscall.SIGKILL)
}

func safeExecProcessGroupPID(pid int) bool {
	return pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()
}
