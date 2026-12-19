//go:build windows

package procexec

import (
	"fmt"

	"golang.org/x/sys/windows"
)

var (
	ntdllDLL            = windows.NewLazySystemDLL("ntdll.dll")
	procNtResumeProcess = ntdllDLL.NewProc("NtResumeProcess")
)

// ResumeSuspendedProcess resumes every thread of a process that was started
// suspended so it can be assigned to a job object before it runs.
func ResumeSuspendedProcess(procHandle windows.Handle) error {
	r0, _, _ := procNtResumeProcess.Call(uintptr(procHandle))
	if r0 != 0 {
		return fmt.Errorf("NtResumeProcess returned NTSTATUS 0x%08x", uint32(r0))
	}
	return nil
}

// JobObjectBasicAccountingInformation mirrors the Win32
// JOBOBJECT_BASIC_ACCOUNTING_INFORMATION layout used to confirm that a job has
// no active processes left.
type JobObjectBasicAccountingInformation struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}
