package ops

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// ErrAtomicWriteParentSync reports that the rename took effect on disk but the
// parent directory could not be synced, so the write is not known to be durable.
var ErrAtomicWriteParentSync = errors.New("atomic write committed rename but parent directory sync failed")

func NormalizeManagedTextBytes(relPath string, data []byte) []byte {
	ext := strings.ToLower(filepath.Ext(relPath))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip", ".gz", ".exe", ".dll", ".so", ".a", ".o", ".wasm", ".woff", ".woff2", ".ttf", ".bin", ".dat", ".db", ".sqlite", ".sqlite3", ".patch":
		return data
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return data
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if ext == ".bat" || ext == ".cmd" {
		return data
	}
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

func AtomicWriteNormalizedText(path string, data []byte, perm fs.FileMode) error {
	return atomicWriteNormalizedChecked(path, data, perm, nil)
}

func atomicWriteNormalizedChecked(path string, data []byte, perm fs.FileMode, beforeRename func() error) error {
	data = NormalizeManagedTextBytes(path, data)
	return atomicWriteFuncChecked(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, beforeRename)
}

// syncParentDir is the directory-durability seam; tests replace it.
var syncParentDir = syncDirectory

type atomicRenameFunc = func(src, dst string) error

// renameFile is the rename seam; tests replace it.
var renameFile atomicRenameFunc = os.Rename

var renameWithRetry = renameWithWindowsRetry

var windowsRenameBackoffs = []time.Duration{
	5 * time.Millisecond,
	10 * time.Millisecond,
	20 * time.Millisecond,
	40 * time.Millisecond,
	80 * time.Millisecond,
}

func isTransientRenameError(err error) bool {
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		// Windows ERROR_ACCESS_DENIED (5), ERROR_SHARING_VIOLATION (32), ERROR_LOCK_VIOLATION (33).
		return errno == 5 || errno == 32 || errno == 33
	}
	return false
}

func isExistingWritableRegularFile(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0o200 != 0
}

func renameWithWindowsRetry(src, dst string, beforeRename func() error) error {
	maxAttempts := len(windowsRenameBackoffs) + 1
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if beforeRename != nil {
			if err := beforeRename(); err != nil {
				return fmt.Errorf("atomic write: pre-rename check: %w", err)
			}
		}
		err := renameFile(src, dst)
		if err == nil {
			return nil
		}
		if attempt < len(windowsRenameBackoffs) && isTransientRenameError(err) && isExistingWritableRegularFile(dst) {
			time.Sleep(windowsRenameBackoffs[attempt])
			continue
		}
		return fmt.Errorf("atomic write: rename: %w", err)
	}
	return nil
}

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
	return atomicWriteFuncChecked(path, perm, fill, nil)
}

func atomicWriteFuncChecked(path string, perm fs.FileMode, fill func(w io.Writer) error, beforeRename func() error) (err error) {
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
	if err = renameWithRetry(tmpName, path, beforeRename); err != nil {
		return err
	}
	done = true
	if err = syncParentDir(dir); err != nil {
		return fmt.Errorf("atomic write: sync parent dir: %w: %w", ErrAtomicWriteParentSync, err)
	}
	return nil
}
