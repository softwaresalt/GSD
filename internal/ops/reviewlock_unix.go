//go:build !windows

package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
)

const lockOpenAttempts = 8

// acquireOSLockFile takes a non-blocking exclusive flock on lockAbs. The leaf is
// opened with O_NOFOLLOW so a planted symlink is never followed, and the held
// inode is re-verified against the path because a previous holder unlinks the
// file (while still holding the lock) on release.
func acquireOSLockFile(lockAbs string) (func(), error) {
	for attempt := 0; attempt < lockOpenAttempts; attempt++ {
		if err := rejectUnsafeLockLeaf(lockAbs); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(lockAbs, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EMLINK) {
				return nil, fmt.Errorf("%w: review lock file is a symlink", ErrPathEscape)
			}
			return nil, fmt.Errorf("record review: open lock file: %w", err)
		}
		fdStat, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("record review: stat lock file: %w", err)
		}
		if !fdStat.Mode().IsRegular() {
			_ = f.Close()
			return nil, fmt.Errorf("%w: review lock file is not a regular file", ErrPathEscape)
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
				return nil, ErrRecordingActive
			}
			return nil, fmt.Errorf("record review: lock file: %w", err)
		}
		pathStat, err := os.Lstat(lockAbs)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !os.SameFile(fdStat, pathStat)) {
			// A prior holder unlinked this inode before we locked it; retry on the current one.
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			continue
		}
		if err != nil || pathStat.Mode()&os.ModeSymlink != 0 || !pathStat.Mode().IsRegular() {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			if err != nil {
				return nil, fmt.Errorf("record review: stat lock file: %w", err)
			}
			return nil, fmt.Errorf("%w: review lock file is not a regular file", ErrPathEscape)
		}

		release := func() {
			if cur, lerr := os.Lstat(lockAbs); lerr == nil && os.SameFile(fdStat, cur) {
				_ = os.Remove(lockAbs)
			}
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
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
	return nil, fmt.Errorf("record review: lock file kept changing identity: %w", ErrRecordingActive)
}
