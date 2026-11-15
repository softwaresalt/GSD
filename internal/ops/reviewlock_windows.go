//go:build windows

package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"
	"unsafe"
)

const (
	fileFlagOpenReparsePoint  = 0x00200000
	fileAttributeReparsePoint = 0x0400
	errorSharingViolation     = syscall.Errno(32)
	errorAccessDenied         = syscall.Errno(5)

	// lockOpenAttempts bounds the retry of a delete-pending leaf, which a
	// concurrent holder's close-then-remove briefly leaves behind.
	lockOpenAttempts  = 32
	lockOpenRetryWait = 2 * time.Millisecond
)

// acquireOSLockFile opens lockAbs with share mode 0, so any second open by any
// process fails with ERROR_SHARING_VIOLATION while the holder lives and the
// kernel releases the lock when the holder dies. The leaf is opened with
// FILE_FLAG_OPEN_REPARSE_POINT (and never DELETE_ON_CLOSE) so a planted link is
// inspected, not followed, and never deleted. A holder's release closes then
// removes the leaf, and a contender opening in between sees ERROR_ACCESS_DENIED
// (delete pending): that is retried briefly and, if it persists on an existing
// regular leaf, reported as an active recording rather than a failure.
func acquireOSLockFile(lockAbs string) (func(), error) {
	name, err := syscall.UTF16PtrFromString(lockAbs)
	if err != nil {
		return nil, fmt.Errorf("record review: lock path: %w", err)
	}
	var h syscall.Handle
	opened := false
	for attempt := 0; attempt < lockOpenAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(lockOpenRetryWait)
		}
		if uerr := rejectUnsafeLockLeaf(lockAbs); uerr != nil {
			if errors.Is(uerr, ErrPathEscape) || !errors.Is(uerr, errorAccessDenied) {
				return nil, uerr
			}
			continue // a delete-pending leaf fails the stat itself
		}
		h, err = syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
			syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|fileFlagOpenReparsePoint, 0)
		if err == nil {
			opened = true
			break
		}
		if errors.Is(err, errorSharingViolation) {
			return nil, ErrRecordingActive
		}
		if !errors.Is(err, errorAccessDenied) {
			return nil, fmt.Errorf("record review: open lock file: %w", err)
		}
		if uerr := rejectUnsafeLockLeaf(lockAbs); uerr != nil && errors.Is(uerr, ErrPathEscape) {
			return nil, uerr
		}
		if _, lerr := os.Lstat(lockAbs); attempt > 0 && errors.Is(lerr, fs.ErrNotExist) {
			// Denied across retries with no leaf to contend on (for example an ACL on the directory).
			return nil, fmt.Errorf("record review: open lock file: %w", err)
		}
	}
	if !opened {
		return nil, ErrRecordingActive
	}
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("record review: inspect lock file: %w", err)
	}
	if info.FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: review lock file is a reparse point or directory", ErrPathEscape)
	}
	if info.NumberOfLinks > 1 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: review lock file is multiply linked (nlink=%d)", ErrPathEscape, info.NumberOfLinks)
	}
	f := os.NewFile(uintptr(h), lockAbs)

	release := func() {
		// Never unlink a leaf that gained another link while it was held.
		var cur syscall.ByHandleFileInformation
		unlink := syscall.GetFileInformationByHandle(h, &cur) == nil && cur.NumberOfLinks == 1
		_ = f.Close()
		if unlink && rejectUnsafeLockLeaf(lockAbs) == nil {
			_ = os.Remove(lockAbs)
		}
	}
	if err := stampLockOwner(f, release); err != nil {
		return nil, err
	}
	return release, nil
}

func inspectRegularSingleLinkFile(f *os.File) error {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &info); err != nil {
		return fmt.Errorf("lifecycle telemetry: inspect log handle: %w", err)
	}
	if info.FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return fmt.Errorf("%w: lifecycle log is a reparse point or directory", ErrPathEscape)
	}
	if info.NumberOfLinks > 1 {
		return fmt.Errorf("%w: lifecycle log is multiply linked (nlink=%d)", ErrPathEscape, info.NumberOfLinks)
	}
	return nil
}

const (
	processQueryLimitedInformation = 0x1000
	stillActiveExitCode            = 259
)

// IsProcessAlive reports whether pid refers to a currently running OS process.
func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return false
	}
	defer func() { _ = syscall.CloseHandle(h) }()
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActiveExitCode
}

// FindDescendantPIDs returns live process IDs whose parent (or ancestor) is parentPID.
func FindDescendantPIDs(parentPID int) []int {
	if parentPID <= 0 {
		return nil
	}
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = syscall.CloseHandle(snap) }()
	childrenOf := map[int][]int{}
	var pe syscall.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := syscall.Process32First(snap, &pe); err != nil {
		return nil
	}
	for {
		pid := int(pe.ProcessID)
		ppid := int(pe.ParentProcessID)
		if pid > 0 && pid != ppid && IsProcessAlive(pid) {
			childrenOf[ppid] = append(childrenOf[ppid], pid)
		}
		if err := syscall.Process32Next(snap, &pe); err != nil {
			break
		}
	}
	var out []int
	seen := map[int]bool{parentPID: true}
	queue := append([]int(nil), childrenOf[parentPID]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		out = append(out, cur)
		queue = append(queue, childrenOf[cur]...)
	}
	return out
}
