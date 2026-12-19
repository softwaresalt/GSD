//go:build windows

package procexec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var assignProcessToExecJob = windows.AssignProcessToJobObject

func init() {
	runFixedArgvCommand = runFixedArgvWindowsJob
}

func runFixedArgvWindowsJob(runCtx context.Context, cmd *exec.Cmd) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("CreateJobObject: %w", err)
	}
	defer func() {
		_ = windows.TerminateJobObject(job, 1)
		_ = windows.CloseHandle(job)
	}()

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		return fmt.Errorf("SetInformationJobObject: %w", err)
	}

	const createSuspended = 0x00000004
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createSuspended
	cmd.Cancel = func() error {
		return windows.TerminateJobObject(job, 1)
	}

	if err := cmd.Start(); err != nil {
		return err
	}

	procHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME|windows.SYNCHRONIZE,
		false,
		uint32(cmd.Process.Pid),
	)
	if err != nil {
		return errors.Join(fmt.Errorf("OpenProcess: %w", err), killAndReapExecChild(cmd))
	}
	if runFixedArgvBeforeAssignment != nil {
		if err := runFixedArgvBeforeAssignment(cmd); err != nil {
			closeErr := windows.CloseHandle(procHandle)
			return errors.Join(
				fmt.Errorf("AssignProcessToJobObject: %w", err),
				killAndReapExecChild(cmd),
				closeErr,
			)
		}
	}
	if err := assignProcessToExecJob(job, procHandle); err != nil {
		closeErr := windows.CloseHandle(procHandle)
		return errors.Join(
			fmt.Errorf("AssignProcessToJobObject: %w", err),
			killAndReapExecChild(cmd),
			closeErr,
		)
	}

	assigned := true
	closeProcess := func() error {
		if !assigned {
			return nil
		}
		assigned = false
		return windows.CloseHandle(procHandle)
	}
	defer func() {
		_ = closeProcess()
	}()

	if err := runCtx.Err(); err != nil {
		return errors.Join(err, terminateAndReapExecJob(job, cmd), closeProcess())
	}
	if err := ResumeSuspendedProcess(procHandle); err != nil {
		resumeErr := fmt.Errorf("resume child: %w", err)
		return errors.Join(resumeErr, terminateAndReapExecJob(job, cmd), closeProcess())
	}
	if err := closeProcess(); err != nil {
		return errors.Join(fmt.Errorf("CloseHandle process: %w", err), terminateAndReapExecJob(job, cmd))
	}

	waitErr := cmd.Wait()
	terminateErr := windows.TerminateJobObject(job, 1)
	quiesceErr := waitExecJobQuiescent(job, 2*time.Second)
	if controlErr := errors.Join(terminateErr, quiesceErr); controlErr != nil {
		return controlErr
	}
	return waitErr
}

func killAndReapExecChild(cmd *exec.Cmd) error {
	killErr := cmd.Process.Kill()
	waitErr := cmd.Wait()
	if errors.Is(killErr, os.ErrProcessDone) {
		killErr = nil
	}
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		waitErr = nil
	}
	return errors.Join(killErr, waitErr)
}

func terminateAndReapExecJob(job windows.Handle, cmd *exec.Cmd) error {
	terminateErr := windows.TerminateJobObject(job, 1)
	waitErr := cmd.Wait()
	var exitErr *exec.ExitError
	if errors.As(waitErr, &exitErr) {
		waitErr = nil
	}
	return errors.Join(terminateErr, waitErr)
}

func waitExecJobQuiescent(job windows.Handle, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastActive uint32
	var lastErr error
	for time.Now().Before(deadline) {
		var acct JobObjectBasicAccountingInformation
		var returnLength uint32
		lastErr = windows.QueryInformationJobObject(
			job,
			windows.JobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&acct)),
			uint32(unsafe.Sizeof(acct)),
			&returnLength,
		)
		lastActive = acct.ActiveProcesses
		if lastErr == nil && lastActive == 0 {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	if lastErr != nil {
		return fmt.Errorf("job descendants failed to quiesce: active=%d, query error: %w", lastActive, lastErr)
	}
	return fmt.Errorf("job descendants failed to quiesce: active=%d", lastActive)
}
