package safefs

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ErrRecordingActive reports contention on an operation's exclusive file lock.
var ErrRecordingActive = errors.New("a review recording is currently active for this manifest")

// AcquireOSLockFileInRoot acquires an OS-backed lock within dirRoot.
func AcquireOSLockFileInRoot(ctx context.Context, dirRoot *os.Root, lockLeaf string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	release, err := AcquireRootedFileLock(dirRoot, lockLeaf)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

const defaultContainedFileLimit = 1 << 20

// OpenContainedLeafReadOnly opens leaf, a single path component directly under
// root, read-only using the platform's non-following open semantics.
func OpenContainedLeafReadOnly(root *os.Root, leaf string) (*os.File, error) {
	return openContainedLeafReadOnly(root, leaf)
}

// stampLockOwner replaces the lock file content with fresh diagnostic owner
// metadata, calling release when that fails so the lock is not leaked.
func stampLockOwner(f *os.File, release func()) error {
	if err := f.Truncate(0); err != nil {
		release()
		return fmt.Errorf("record review: truncate lock file: %w", err)
	}
	if _, err := f.WriteAt(lockOwnerMetadata(), 0); err != nil {
		release()
		return fmt.Errorf("record review: write lock metadata: %w", err)
	}
	return nil
}

// rejectUnsafeLockLeaf refuses a symlink, reparse point or any non-regular file
// at the lock leaf without opening it. An absent leaf is fine.
func rejectUnsafeLockLeaf(lockAbs string) error {
	info, err := os.Lstat(lockAbs)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("record review: stat lock file: %w", err)
	case info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular():
		return fmt.Errorf("%w: review lock file %s is not a regular file", ErrPathEscape, filepath.Base(lockAbs))
	}
	return nil
}

// lockOwnerMetadata is diagnostic only; ownership is the kernel lock itself, so
// the rand.Read and json.Marshal errors are intentionally ignored.
func lockOwnerMetadata() []byte {
	tok := make([]byte, 16)
	_, _ = rand.Read(tok)
	b, _ := json.Marshal(struct {
		PID       int    `json:"pid"`
		StartedAt string `json:"started_at"`
		Token     string `json:"token"`
	}{os.Getpid(), time.Now().UTC().Format(time.RFC3339Nano), hex.EncodeToString(tok)})
	return b
}
