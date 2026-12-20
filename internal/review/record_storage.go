package review

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/softwaresalt/GSD/internal/safefs"
)

var syncParentDir = safefs.SyncDirectoryDurable

func syncDirDurable(dir string) error {
	err := syncParentDir(dir)
	if err == nil || errors.Is(err, safefs.ErrAtomicWriteParentSync) {
		return err
	}
	return fmt.Errorf("sync dir %s: %w: %w", dir, safefs.ErrAtomicWriteParentSync, err)
}

func atomicWriteFuncChecked(path string, perm fs.FileMode, fill func(io.Writer) error, beforeRename func() error) error {
	return safefs.AtomicWriteWithChecks(path, perm, fill, beforeRename, syncParentDir)
}

func atomicWriteManagedTextChecked(path, relPath string, data []byte, perm fs.FileMode, beforeRename func() error) error {
	return atomicWriteFuncChecked(path, perm, func(w io.Writer) error {
		_, err := w.Write(safefs.NormalizeManagedTextBytesForPath(relPath, data))
		return err
	}, beforeRename)
}

func atomicWriteManagedText(path, relPath string, data []byte, perm fs.FileMode) error {
	return atomicWriteManagedTextChecked(path, relPath, data, perm, nil)
}

func atomicWriteFile(path string, data []byte, perm fs.FileMode) error {
	return atomicWriteFuncChecked(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, nil)
}
