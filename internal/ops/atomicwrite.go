package ops

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// ErrAtomicWriteParentSync reports that the rename took effect on disk but the
// parent directory could not be synced, so the write is not known to be durable.
var ErrAtomicWriteParentSync = errors.New("atomic write committed rename but parent directory sync failed")

// syncParentDir is the directory-durability seam; tests replace it.
var syncParentDir = syncDirectory

// syncDirectory fsyncs dir so a rename or unlink inside it survives a crash. It
// is a no-op on Windows, and tolerates filesystems that do not support
// directory fsync; real I/O errors are returned.
func syncDirectory(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	serr := d.Sync()
	if cerr := d.Close(); serr == nil {
		serr = cerr
	}
	if errors.Is(serr, syscall.EINVAL) || errors.Is(serr, syscall.ENOTSUP) || errors.Is(serr, syscall.EBADF) {
		return nil
	}
	return serr
}

// syncDirDurable runs syncParentDir and types any failure as
// ErrAtomicWriteParentSync (without double wrapping).
func syncDirDurable(dir string) error {
	err := syncParentDir(dir)
	if err == nil || errors.Is(err, ErrAtomicWriteParentSync) {
		return err
	}
	return fmt.Errorf("sync dir %s: %w: %w", dir, ErrAtomicWriteParentSync, err)
}

// SyncDirectoryDurable fsyncs dir so a directory entry created or appended to
// inside it survives a crash. Failures are typed ErrAtomicWriteParentSync. It is
// the exported form of the package's directory-durability primitive.
func SyncDirectoryDurable(dir string) error {
	return syncDirDurable(dir)
}

// AtomicWriteFile atomically replaces path with data. A reader of path observes
// either the complete previous content or the complete new content, never a
// prefix. See AtomicWriteFunc for the mechanism.
func AtomicWriteFile(path string, data []byte, perm fs.FileMode) error {
	return AtomicWriteFunc(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// AtomicWriteFunc streams content produced by fill into a temporary file that
// is created in the DESTINATION directory (so the final rename stays within one
// filesystem), fsyncs it, closes it, and renames it over path. If fill returns
// an error, or any later step fails, the temporary file is removed and the
// destination is left exactly as it was. The writer handed to fill is the
// temporary *os.File.
//
// A symlink or other non-regular destination is refused. After the rename the
// parent directory is synced; a failure there returns an error wrapping
// ErrAtomicWriteParentSync, and the new content IS already in place.
//
// This is the only sanctioned way for safe operations to mutate a file.
func AtomicWriteFunc(path string, perm fs.FileMode, fill func(w io.Writer) error) (err error) {
	dir := filepath.Dir(path)
	if info, lerr := os.Lstat(path); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("atomic write: refusing %s: destination is a symlink or not a regular file", filepath.Base(path))
		}
	} else if !errors.Is(lerr, fs.ErrNotExist) {
		return fmt.Errorf("atomic write: stat destination: %w", lerr)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("atomic write: create temp in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	closed, done := false, false
	defer func() {
		if !done { // error return or panic inside fill
			if !closed {
				_ = tmp.Close()
			}
			_ = os.Remove(tmpName)
		}
	}()

	if err = fill(tmp); err != nil {
		return fmt.Errorf("atomic write: fill: %w", err)
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("atomic write: chmod: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("atomic write: fsync: %w", err)
	}
	closed = true
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("atomic write: close: %w", err)
	}
	if err = os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("atomic write: rename: %w", err)
	}
	done = true
	if err = syncParentDir(dir); err != nil {
		return fmt.Errorf("atomic write: sync parent dir: %w: %w", ErrAtomicWriteParentSync, err)
	}
	return nil
}
