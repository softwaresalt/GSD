//go:build windows

package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	winFlagOpenReparsePoint = 0x00200000
	winAttrReparsePoint     = 0x0400
	winErrSharingViolation  = syscall.Errno(32)
	winErrAccessDenied      = syscall.Errno(5)
	winLockOpenAttempts     = 32
	winLockRetryWait        = 2 * time.Millisecond
)

func rejectUnsafeActivationLockLeaf(lockAbs string) error {
	info, err := os.Lstat(lockAbs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: activation lock leaf %s is not a regular file", safefs.ErrPathEscape, lockAbs)
	}
	return nil
}

func acquireOSActivationLock(lockAbs string) (func(), error) {
	name, err := syscall.UTF16PtrFromString(lockAbs)
	if err != nil {
		return nil, err
	}
	var h syscall.Handle
	opened := false
	for attempt := 0; attempt < winLockOpenAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(winLockRetryWait)
		}
		if uerr := rejectUnsafeActivationLockLeaf(lockAbs); uerr != nil {
			if errors.Is(uerr, safefs.ErrPathEscape) || !errors.Is(uerr, winErrAccessDenied) {
				return nil, uerr
			}
			continue
		}
		h, err = syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil,
			syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|winFlagOpenReparsePoint, 0)
		if err == nil {
			opened = true
			break
		}
		if errors.Is(err, winErrSharingViolation) {
			return nil, ErrActivationLocked
		}
		if !errors.Is(err, winErrAccessDenied) {
			return nil, err
		}
		if uerr := rejectUnsafeActivationLockLeaf(lockAbs); uerr != nil && errors.Is(uerr, safefs.ErrPathEscape) {
			return nil, uerr
		}
		if _, lerr := os.Lstat(lockAbs); attempt > 0 && errors.Is(lerr, fs.ErrNotExist) {
			return nil, err
		}
	}
	if !opened {
		return nil, ErrActivationLocked
	}
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil {
		_ = syscall.CloseHandle(h)
		return nil, err
	}
	if info.FileAttributes&(winAttrReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: activation lock leaf is a reparse point or directory", safefs.ErrPathEscape)
	}
	if info.NumberOfLinks > 1 {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("%w: activation lock leaf is multiply linked", safefs.ErrPathEscape)
	}
	f := os.NewFile(uintptr(h), lockAbs)
	released := false
	release := func() {
		if released {
			return
		}
		released = true
		var cur syscall.ByHandleFileInformation
		unlink := syscall.GetFileInformationByHandle(h, &cur) == nil && cur.NumberOfLinks == 1
		_ = f.Close()
		if unlink && rejectUnsafeActivationLockLeaf(lockAbs) == nil {
			_ = os.Remove(lockAbs)
		}
	}
	return release, nil
}
