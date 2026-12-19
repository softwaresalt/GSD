//go:build !windows

package safefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	managedWriteVerifyRootHandle = verifyManagedWriteRootHandlePOSIX
	managedWriteVerifyPOSIXTrust = verifyManagedWritePOSIXTrust
	managedWriteCommitPOSIX = commitManagedTextAdapterPOSIX
	managedWriteSetTimes = restoreManagedWriteTimesPOSIX
	managedWriteSyncParent = syncManagedWriteParentPOSIX
}

func restoreManagedWriteTimesPOSIX(pin *managedWritePin, expected os.FileInfo, timestamp time.Time) error {
	if pin == nil || pin.parentHandlePin == nil {
		return fmt.Errorf("%w: missing pinned POSIX parent", ErrPathEscape)
	}
	fd, err := unix.Openat(
		int(pin.parentHandlePin.Fd()),
		pin.leafName,
		unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW,
		0,
	)
	if err != nil {
		return fmt.Errorf("%w: open restored destination without following links: %v", ErrPathEscape, err)
	}
	f := os.NewFile(uintptr(fd), pin.leafName)
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil {
		return fmt.Errorf("%w: stat restored destination handle: %v", ErrPathEscape, err)
	}
	st, ok := opened.Sys().(*syscall.Stat_t)
	if expected == nil || !opened.Mode().IsRegular() || !ok || st.Nlink != 1 ||
		!os.SameFile(expected, opened) {
		return fmt.Errorf("%w: restored destination is not a single-linked regular file", ErrPathEscape)
	}
	if err := setManagedWriteTimesHandlePOSIX(fd, timestamp.UnixNano()); err != nil {
		return err
	}
	live, err := pin.parent.Lstat(pin.leafName)
	if err != nil || !live.Mode().IsRegular() || !os.SameFile(expected, live) ||
		!os.SameFile(opened, live) {
		return fmt.Errorf("%w: restored destination changed while setting timestamps", ErrPathEscape)
	}
	return nil
}

func syncManagedWriteParentPOSIX(pin *managedWritePin) error {
	if pin == nil || pin.parentHandlePin == nil {
		return fmt.Errorf("%w: missing pinned POSIX parent", ErrPathEscape)
	}
	return unix.Fsync(int(pin.parentHandlePin.Fd()))
}

func verifyManagedWriteRootHandlePOSIX(parent *os.File, base string, preRoot, rootDot os.FileInfo) (*os.File, error) {
	if parent == nil {
		return nil, fmt.Errorf("%w: nil workspace parent handle", ErrPathEscape)
	}
	fd, err := unix.Openat(
		int(parent.Fd()),
		base,
		unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC,
		0,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: no-follow workspace root open failed: %v", ErrPathEscape, err)
	}
	f := os.NewFile(uintptr(fd), base)
	info, statErr := f.Stat()
	if statErr != nil || !info.IsDir() ||
		!os.SameFile(preRoot, info) || !os.SameFile(rootDot, info) {
		_ = f.Close()
		return nil, fmt.Errorf("%w: no-follow workspace root identity mismatch", ErrPathEscape)
	}
	return f, nil
}

func verifyManagedWritePOSIXTrust(pin *managedWritePin) error {
	if pin == nil || pin.parentHandle == nil || pin.rootHandle == nil {
		return fmt.Errorf("%w: incomplete pinned workspace", ErrPathEscape)
	}
	parentInfo, err := pin.parentHandle.Stat()
	if err != nil {
		return fmt.Errorf("%w: stat trusted workspace parent: %v", ErrPathEscape, err)
	}
	rootInfo, err := pin.rootHandle.Stat()
	if err != nil {
		return fmt.Errorf("%w: stat trusted workspace root: %v", ErrPathEscape, err)
	}
	parentStat, okParent := parentInfo.Sys().(*syscall.Stat_t)
	rootStat, okRoot := rootInfo.Sys().(*syscall.Stat_t)
	if !okParent || !okRoot {
		return fmt.Errorf("%w: POSIX directory ownership unavailable", ErrPathEscape)
	}
	euid := uint32(os.Geteuid())
	parentOwned := parentStat.Uid == euid || parentStat.Uid == 0
	stickyOwnedRoot := parentInfo.Mode()&os.ModeSticky != 0 && rootStat.Uid == euid
	if !parentOwned || (parentInfo.Mode().Perm()&0o022 != 0 && !stickyOwnedRoot) {
		return fmt.Errorf("%w: untrusted workspace parent directory", ErrPathEscape)
	}
	if err := verifyManagedWriteOwnedDirectory(rootInfo); err != nil {
		return fmt.Errorf("%w: workspace root: %v", ErrPathEscape, err)
	}
	for _, info := range pin.ancestorStats {
		if err := verifyManagedWriteOwnedDirectory(info); err != nil {
			return fmt.Errorf("%w: descendant directory: %v", ErrPathEscape, err)
		}
	}
	return nil
}

func verifyManagedWriteOwnedDirectory(info os.FileInfo) error {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || st.Uid != uint32(os.Geteuid()) || info.Mode().Perm()&0o022 != 0 {
		return errors.New("directory must be current-user owned and not group/world writable")
	}
	return nil
}

func commitManagedTextAdapterPOSIX(pin *managedWritePin, tmpLeaf string, tmpStat os.FileInfo, backupLeaf string, beforeRename func() error) (err error) {
	if pin == nil || pin.parentHandlePin == nil {
		return fmt.Errorf("%w: missing pinned POSIX directory handle", ErrPathEscape)
	}
	parentFD := int(pin.parentHandlePin.Fd())
	staged, err := pin.parent.Lstat(tmpLeaf)
	if err != nil || !staged.Mode().IsRegular() || !os.SameFile(tmpStat, staged) {
		return fmt.Errorf("%w: managed temporary changed before POSIX commit", ErrPathEscape)
	}
	currentLeaf, err := pin.inspectLeaf()
	if err != nil {
		return err
	}
	if pin.leafStat == nil && currentLeaf != nil || pin.leafStat != nil && (currentLeaf == nil || !os.SameFile(pin.leafStat, currentLeaf)) {
		return fmt.Errorf("%w: destination changed before POSIX commit", ErrPathEscape)
	}
	if managedWritePreRenameHook != nil {
		managedWritePreRenameHook(pin.destinationPath, tmpLeaf)
	}
	if beforeRename != nil {
		if err := beforeRename(); err != nil {
			return err
		}
	}
	backupLinked := false
	if pin.leafStat != nil {
		if err := unix.Linkat(parentFD, pin.leafName, parentFD, backupLeaf, 0); err != nil {
			return fmt.Errorf("managed write: create rollback link: %w", err)
		}
		backupLinked = true
		backupInfo, statErr := pin.parent.Lstat(backupLeaf)
		if statErr != nil {
			_ = unix.Unlinkat(parentFD, backupLeaf, 0)
			return fmt.Errorf("%w: stat rollback link: %v", ErrPathEscape, statErr)
		}
		backupStat, statOK := backupInfo.Sys().(*syscall.Stat_t)
		if !backupInfo.Mode().IsRegular() || !os.SameFile(pin.leafStat, backupInfo) ||
			!statOK || backupStat.Nlink != 2 {
			_ = unix.Unlinkat(parentFD, backupLeaf, 0)
			return fmt.Errorf("%w: rollback link identity mismatch", ErrPathEscape)
		}
	}
	defer func() {
		runtime.KeepAlive(pin.parentHandlePin)
		if backupLinked {
			unlinkErr := unix.Unlinkat(parentFD, backupLeaf, 0)
			if unlinkErr != nil && !errors.Is(unlinkErr, fs.ErrNotExist) {
				err = errors.Join(err, fmt.Errorf("managed write: remove rollback link: %w", unlinkErr))
			}
		}
	}()
	stagedBeforeRename, err := pin.parent.Lstat(tmpLeaf)
	if err != nil || !stagedBeforeRename.Mode().IsRegular() || !os.SameFile(tmpStat, stagedBeforeRename) {
		return fmt.Errorf("%w: managed temporary changed immediately before POSIX rename", ErrPathEscape)
	}
	currentBeforeRename, err := pin.inspectLeaf()
	if err != nil {
		return err
	}
	if pin.leafStat == nil && currentBeforeRename != nil ||
		pin.leafStat != nil && (currentBeforeRename == nil || !os.SameFile(pin.leafStat, currentBeforeRename)) {
		return fmt.Errorf("%w: destination changed immediately before POSIX rename", ErrPathEscape)
	}
	if err := pin.verifyAncestors(); err != nil {
		return err
	}

	renameErr := unix.Renameat(parentFD, tmpLeaf, parentFD, pin.leafName)
	if renameErr != nil {
		var backupErr error
		if backupLinked {
			backupErr = unix.Unlinkat(parentFD, backupLeaf, 0)
			backupLinked = false
		}
		if backupErr != nil && !errors.Is(backupErr, fs.ErrNotExist) {
			return errors.Join(fmt.Errorf("managed write: POSIX rename: %w", renameErr), fmt.Errorf("managed write: remove rollback link: %w", backupErr))
		}
		return fmt.Errorf("managed write: POSIX rename: %w", renameErr)
	}
	committed, committedErr := pin.parent.Lstat(pin.leafName)
	if committedErr == nil {
		committedErr = func() error {
			if !committed.Mode().IsRegular() || !os.SameFile(tmpStat, committed) {
				return errors.New("committed destination identity mismatch")
			}
			return nil
		}()
	}
	ancestorErr := pin.verifyAncestors()
	if committedErr != nil || ancestorErr != nil {
		rollbackErr := rollbackManagedWritePOSIX(pin, tmpStat, backupLeaf)
		// A failed restore must preserve the only original backup link for
		// operator recovery rather than letting the deferred cleanup remove it.
		backupLinked = false
		return errors.Join(
			fmt.Errorf("%w: POSIX commit identity check failed", ErrPathEscape),
			committedErr,
			ancestorErr,
			rollbackErr,
		)
	}
	if err := unix.Fsync(parentFD); err != nil {
		rollbackErr := rollbackManagedWritePOSIX(pin, tmpStat, backupLeaf)
		// On rollback failure the backup link is the recovery artifact and must
		// not be removed by deferred cleanup.
		backupLinked = false
		return errors.Join(fmt.Errorf("managed write: fsync destination directory: %w", err), rollbackErr)
	}
	return nil
}

func rollbackManagedWritePOSIX(pin *managedWritePin, newInfo os.FileInfo, backupLeaf string) error {
	parentFD := int(pin.parentHandlePin.Fd())
	if pin.leafStat != nil {
		if err := unix.Renameat(parentFD, backupLeaf, parentFD, pin.leafName); err != nil {
			return fmt.Errorf("managed write rollback restore: %w", err)
		}
		return nil
	}
	current, err := pin.parent.Lstat(pin.leafName)
	if err == nil && os.SameFile(newInfo, current) {
		if err := unix.Unlinkat(parentFD, pin.leafName, 0); err != nil {
			return fmt.Errorf("managed write rollback unlink: %w", err)
		}
	}
	return nil
}
