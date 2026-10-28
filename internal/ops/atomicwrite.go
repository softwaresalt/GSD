package ops

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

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
// This is the only sanctioned way for safe operations to mutate a file.
func AtomicWriteFunc(path string, perm fs.FileMode, fill func(w io.Writer) error) (err error) {
	dir := filepath.Dir(path)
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
	return nil
}
