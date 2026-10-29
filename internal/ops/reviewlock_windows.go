//go:build windows

package ops

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

const (
	fileFlagOpenReparsePoint  = 0x00200000
	fileAttributeReparsePoint = 0x0400
	errorSharingViolation     = syscall.Errno(32)
)

// acquireOSLockFile opens lockAbs with share mode 0, so any second open by any
// process fails with ERROR_SHARING_VIOLATION while the holder lives and the
// kernel releases the lock when the holder dies. The leaf is opened with
// FILE_FLAG_OPEN_REPARSE_POINT (and never DELETE_ON_CLOSE) so a planted link is
// inspected, not followed, and never deleted.
func acquireOSLockFile(lockAbs string) (func(), error) {
	if err := rejectUnsafeLockLeaf(lockAbs); err != nil {
		return nil, err
	}
	name, err := syscall.UTF16PtrFromString(lockAbs)
	if err != nil {
		return nil, fmt.Errorf("record review: lock path: %w", err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
		syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|fileFlagOpenReparsePoint, 0)
	if err != nil {
		if errors.Is(err, errorSharingViolation) {
			return nil, ErrRecordingActive
		}
		return nil, fmt.Errorf("record review: open lock file: %w", err)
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
	f := os.NewFile(uintptr(h), lockAbs)

	release := func() {
		_ = f.Close()
		if rejectUnsafeLockLeaf(lockAbs) == nil {
			_ = os.Remove(lockAbs)
		}
	}
	if err := f.Truncate(0); err != nil {
		release()
		return nil, fmt.Errorf("record review: truncate lock file: %w", err)
	}
	if _, err := f.WriteAt(lockOwnerMetadata(), 0); err != nil {
		release()
		return nil, fmt.Errorf("record review: write lock metadata: %w", err)
	}
	return release, nil
}
