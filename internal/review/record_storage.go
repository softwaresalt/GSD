package review

import (
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/softwaresalt/GSD/internal/ops"
)

var syncParentDir = ops.SyncDirectoryDurable

func syncDirDurable(dir string) error {
	err := syncParentDir(dir)
	if err == nil || errors.Is(err, ops.ErrAtomicWriteParentSync) {
		return err
	}
	return fmt.Errorf("sync dir %s: %w: %w", dir, ops.ErrAtomicWriteParentSync, err)
}

func atomicWriteFuncChecked(path string, perm fs.FileMode, fill func(io.Writer) error, beforeRename func() error) error {
	return ops.AtomicWriteWithChecks(path, perm, fill, beforeRename, syncParentDir)
}

func atomicWriteManagedTextChecked(path, relPath string, data []byte, perm fs.FileMode, beforeRename func() error) error {
	return atomicWriteFuncChecked(path, perm, func(w io.Writer) error {
		_, err := w.Write(ops.NormalizeManagedTextBytesForPath(relPath, data))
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
