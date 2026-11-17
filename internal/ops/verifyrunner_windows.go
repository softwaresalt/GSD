//go:build windows

package ops

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func attemptBreakawayProcess(exe string) error {
	cmd := exec.Command(exe, "-test.run=^TestVerifyRunnerChildHelper$")
	cmd.Env = append(os.Environ(), "GSD_VERIFY_HELPER_MODE=sleep-30s")
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	return nil
}

var (
	ntdllDLL            = windows.NewLazySystemDLL("ntdll.dll")
	procNtResumeProcess = ntdllDLL.NewProc("NtResumeProcess")
)

func init() {
	isWindowsReparsePointFunc = func(info os.FileInfo) bool {
		data, ok := info.Sys().(*syscall.Win32FileAttributeData)
		return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	platformSupervisedRunner = runWindowsJobSupervisedFixedArgv
	attemptBreakawayProcessFunc = attemptBreakawayProcess
}

func resumeSuspendedProcess(procHandle windows.Handle) error {
	r0, _, _ := procNtResumeProcess.Call(uintptr(procHandle))
	if r0 != 0 {
		return fmt.Errorf("NtResumeProcess returned NTSTATUS 0x%08x", uint32(r0))
	}
	return nil
}

type jobObjectBasicAccountingInformation struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

func runWindowsJobSupervisedFixedArgv(runCtx context.Context, spec VerificationSpec, resolvedDir string, argv []string) (supervisedExecResult, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return supervisedExecResult{}, fmt.Errorf("%w: CreateJobObject: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}
	defer func() {
		_ = windows.TerminateJobObject(job, 1)
		_ = windows.CloseHandle(job)
	}()

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	// Strictly non-breakaway: JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE ONLY.
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		return supervisedExecResult{}, fmt.Errorf("%w: SetInformationJobObject: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}

	limit := spec.MaxOutputBytes
	if limit <= 0 {
		limit = DefaultMaxExecOutputBytes
	}
	execCtx, cancel := context.WithCancel(runCtx)
	defer cancel()
	var overflow atomic.Bool
	out := &syncBoundedBuffer{limit: limit, overflow: &overflow, cancel: cancel}
	errb := &syncBoundedBuffer{limit: limit, overflow: &overflow, cancel: cancel}

	const createSuspended = 0x00000004
	cmd := exec.CommandContext(execCtx, argv[0], argv[1:]...)
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = resolvedDir
	if spec.Env != nil {
		cmd.Env = spec.Env
	}
	cmd.Stdout, cmd.Stderr = out, errb
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createSuspended,
	}
	cmd.Cancel = func() error {
		return windows.TerminateJobObject(job, 1)
	}

	if err := cmd.Start(); err != nil {
		return supervisedExecResult{}, fmt.Errorf("verifyrunner start: %w", err)
	}

	procHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME|windows.SYNCHRONIZE,
		false,
		uint32(cmd.Process.Pid),
	)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return supervisedExecResult{}, fmt.Errorf("%w: OpenProcess: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}
	assignErr := windows.AssignProcessToJobObject(job, procHandle)
	if assignErr != nil {
		_ = windows.CloseHandle(procHandle)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return supervisedExecResult{}, fmt.Errorf("%w: AssignProcessToJobObject: %v", ErrVerificationDescendantQuiescenceFailed, assignErr)
	}
	if execCtx.Err() != nil {
		_ = windows.TerminateJobObject(job, 1)
		_ = windows.CloseHandle(procHandle)
		_ = cmd.Wait()
		return supervisedExecResult{Stdout: out.Bytes(), Stderr: errb.Bytes(), ExitCode: 1}, execCtx.Err()
	}
	if resumeErr := resumeSuspendedProcess(procHandle); resumeErr != nil {
		_ = windows.TerminateJobObject(job, 1)
		_ = windows.CloseHandle(procHandle)
		_ = cmd.Wait()
		if runCtx.Err() != nil {
			return supervisedExecResult{Stdout: out.Bytes(), Stderr: errb.Bytes(), ExitCode: 1}, runCtx.Err()
		}
		return supervisedExecResult{}, fmt.Errorf("%w: resume child: %v", ErrVerificationDescendantQuiescenceFailed, resumeErr)
	}
	_ = windows.CloseHandle(procHandle)

	waitErr := cmd.Wait()
	// Terminate any surviving descendants in the job (including pipe-holding grandchildren after ErrWaitDelay)
	// and require explicit kernel proof that job accounting reached 0 active processes.
	_ = windows.TerminateJobObject(job, 1)
	quiesced := false
	var lastActive uint32
	var lastQueryErr error
	drainDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(drainDeadline) {
		var acct jobObjectBasicAccountingInformation
		var retLen uint32
		qErr := windows.QueryInformationJobObject(
			job,
			windows.JobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&acct)),
			uint32(unsafe.Sizeof(acct)),
			&retLen,
		)
		lastQueryErr = qErr
		lastActive = acct.ActiveProcesses
		if qErr == nil && acct.ActiveProcesses == 0 {
			quiesced = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	res := supervisedExecResult{Stdout: out.Bytes(), Stderr: errb.Bytes()}
	if overflow.Load() {
		return res, fmt.Errorf("%w: limit %d bytes", ErrExecOutputTooLarge, limit)
	}
	if runCtx.Err() != nil {
		return res, runCtx.Err()
	}
	if !quiesced {
		if res.ExitCode == 0 {
			res.ExitCode = 1
		}
		return res, fmt.Errorf("%w: job descendants failed to quiesce (active=%d, queryErr=%v)", ErrVerificationDescendantQuiescenceFailed, lastActive, lastQueryErr)
	}
	if waitErr != nil {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			res.ExitCode = ee.ExitCode()
			return res, nil
		}
		if errors.Is(waitErr, exec.ErrWaitDelay) {
			res.ExitCode = 1
			return res, fmt.Errorf("%w: %v", ErrVerificationDescendantQuiescenceFailed, waitErr)
		}
		return res, fmt.Errorf("verifyrunner wait: %w", waitErr)
	}
	return res, nil
}
