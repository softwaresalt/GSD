//go:build !windows

package deploy

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"github.com/softwaresalt/GSD/internal/safefs"
)

const unixLockOpenAttempts = 8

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

func unixMultiplyLinked(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 1
}

func acquireOSActivationLock(lockAbs string) (func(), error) {
	for attempt := 0; attempt < unixLockOpenAttempts; attempt++ {
		if err := rejectUnsafeActivationLockLeaf(lockAbs); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(lockAbs, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EMLINK) {
				return nil, fmt.Errorf("%w: activation lock file is a symlink", safefs.ErrPathEscape)
			}
			return nil, err
		}
		fdStat, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		if !fdStat.Mode().IsRegular() || unixMultiplyLinked(fdStat) {
			_ = f.Close()
			return nil, fmt.Errorf("%w: activation lock file is not a single-linked regular file", safefs.ErrPathEscape)
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
				return nil, ErrActivationLocked
			}
			return nil, err
		}
		pathStat, err := os.Lstat(lockAbs)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !os.SameFile(fdStat, pathStat)) {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			continue
		}
		if err != nil || pathStat.Mode()&os.ModeSymlink != 0 || !pathStat.Mode().IsRegular() || unixMultiplyLinked(pathStat) {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			if err != nil {
				return nil, err
			}
			return nil, fmt.Errorf("%w: activation lock file is not a regular file", safefs.ErrPathEscape)
		}
		released := false
		release := func() {
			if released {
				return
			}
			released = true
			if cur, lerr := os.Lstat(lockAbs); lerr == nil && os.SameFile(fdStat, cur) && !unixMultiplyLinked(cur) {
				_ = os.Remove(lockAbs)
			}
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
		}
		return release, nil
	}
	return nil, ErrActivationLocked
}
