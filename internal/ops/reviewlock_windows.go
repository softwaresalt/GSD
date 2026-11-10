//go:build windows

package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"
)

const (
	fileFlagOpenReparsePoint  = 0x00200000
	fileAttributeReparsePoint = 0x0400
	errorSharingViolation     = syscall.Errno(32)
	errorAccessDenied         = syscall.Errno(5)

	// lockOpenAttempts bounds the retry of a delete-pending leaf, which a
	// concurrent holder's close-then-remove briefly leaves behind.
	lockOpenAttempts  = 8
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
		if _, lerr := os.Lstat(lockAbs); attempt == 0 && errors.Is(lerr, fs.ErrNotExist) {
			// Denied with no leaf to contend on (for example an ACL on the directory).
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

func openNoFollowRegularAppendFile(path string) (*os.File, error) {
	if err := rejectUnsafeLockLeaf(path); err != nil {
		return nil, err
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("lifecycle telemetry: path: %w", err)
	}
	h, err := syscall.CreateFile(
		name,
		syscall.FILE_APPEND_DATA|syscall.SYNCHRONIZE|syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil,
		syscall.OPEN_ALWAYS,
		syscall.FILE_ATTRIBUTE_NORMAL|fileFlagOpenReparsePoint,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("lifecycle telemetry: open log: %w", err)
	}
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("lifecycle telemetry: inspect log handle: %w", err)
	}
	if info.FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: lifecycle log is a reparse point or directory", ErrPathEscape)
	}
	if info.NumberOfLinks > 1 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: lifecycle log is multiply linked (nlink=%d)", ErrPathEscape, info.NumberOfLinks)
	}
	f := os.NewFile(uintptr(h), path)
	fdStat, err := f.Stat()
	if err != nil || !fdStat.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("%w: opened lifecycle log is not a regular file", ErrPathEscape)
	}
	pathStat, err := os.Lstat(path)
	if err != nil || pathStat.Mode()&os.ModeSymlink != 0 || !pathStat.Mode().IsRegular() || !os.SameFile(fdStat, pathStat) {
		_ = f.Close()
		return nil, fmt.Errorf("%w: lifecycle log path changed or is not regular", ErrPathEscape)
	}
	return f, nil
}
