package safefs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func enableConcreteWindowsErrnoForTest(t *testing.T) {
	t.Helper()
	original := concreteWindowsErrnoEnabled
	concreteWindowsErrnoEnabled = true
	t.Cleanup(func() { concreteWindowsErrnoEnabled = original })
}

func TestRetryWindowsFileContention(t *testing.T) {
	enableConcreteWindowsErrnoForTest(t)
	for _, code := range []syscall.Errno{5, 32} {
		attempts := 0
		err := RetryWindowsFileContention(context.Background(), func() error {
			attempts++
			if attempts == 1 {
				return &os.PathError{Op: "rename", Path: "brief", Err: code}
			}
			return nil
		})
		if err != nil || attempts != 2 {
			t.Fatalf("errno %d: attempts=%d err=%v", code, attempts, err)
		}
	}
	attempts := 0
	err := RetryWindowsFileContention(context.Background(), func() error {
		attempts++
		return fs.ErrNotExist
	})
	if !errors.Is(err, fs.ErrNotExist) || attempts != 1 {
		t.Fatalf("non-transient error retried: attempts=%d err=%v", attempts, err)
	}
	originalBackoffs := windowsRenameBackoffs
	windowsRenameBackoffs = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { windowsRenameBackoffs = originalBackoffs })
	attempts = 0
	err = RetryWindowsFileContention(context.Background(), func() error {
		attempts++
		return &os.PathError{Op: "rename", Path: "brief", Err: syscall.Errno(32)}
	})
	if !errors.Is(err, syscall.Errno(32)) || attempts != 3 {
		t.Fatalf("transient error did not exhaust bounded retries: attempts=%d err=%v", attempts, err)
	}
}

func holdWindowsFileShareDelete(t *testing.T, path string) func() []byte {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("Windows is required for a FILE_SHARE_DELETE live-handle test")
	}

	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		t.Fatalf("open live-handle directory: %v", err)
	}
	f, err := root.Open(filepath.Base(path))
	if err != nil {
		_ = root.Close()
		t.Fatalf("open live handle with FILE_SHARE_DELETE: %v", err)
	}
	t.Cleanup(func() {
		if err := f.Close(); err != nil {
			t.Errorf("close shared-delete handle: %v", err)
		}
		if err := root.Close(); err != nil {
			t.Errorf("close shared-delete root: %v", err)
		}
	})
	return func() []byte {
		t.Helper()
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			t.Fatalf("seek shared-delete handle: %v", err)
		}
		data, err := io.ReadAll(f)
		if err != nil {
			t.Fatalf("read shared-delete handle: %v", err)
		}
		return data
	}
}

type testFileInfo struct {
	name string
	mode fs.FileMode
}

func (i testFileInfo) Name() string       { return i.name }
func (i testFileInfo) Size() int64        { return 0 }
func (i testFileInfo) Mode() fs.FileMode  { return i.mode }
func (i testFileInfo) ModTime() time.Time { return time.Time{} }
func (i testFileInfo) IsDir() bool        { return false }
func (i testFileInfo) Sys() any           { return nil }

func TestAtomicWriteFile_CreatesAndReplaces(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := AtomicWriteFile(p, []byte("one"), 0o600); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := AtomicWriteFile(p, []byte("two"), 0o600); err != nil {
		t.Fatalf("replace: %v", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "two" {
		t.Fatalf("content = %q, want two", got)
	}
}

func TestAtomicWriteFunc_InterruptedWriteLeavesPreviousContentIntact(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := os.WriteFile(p, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("simulated interruption")
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		if _, werr := w.Write([]byte("partial-")); werr != nil {
			return werr
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want wrapped interruption", err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "previous" {
		t.Fatalf("previous content damaged: %q", got)
	}
	assertNoTempFiles(t, dir, 1)
}

func TestAtomicWriteFunc_InterruptedFirstWriteLeavesNoDestination(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "new.json")
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		_, _ = w.Write([]byte(`{"partial":`))
		return errors.New("interrupted")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if _, serr := os.Stat(p); !os.IsNotExist(serr) {
		t.Fatalf("destination must not exist after failed first write, stat err = %v", serr)
	}
	assertNoTempFiles(t, dir, 0)
}

func TestAtomicWriteFunc_ReaderNeverObservesPartialFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := os.WriteFile(p, []byte("old-content"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		_, _ = w.Write([]byte("new-"))
		// Mid-write the destination must still be the complete old file.
		got, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		if string(got) != "old-content" {
			t.Errorf("reader observed %q mid-write", got)
		}
		_, _ = w.Write([]byte("content"))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != "new-content" {
		t.Fatalf("final = %q", got)
	}
}

func TestAtomicWriteFile_TempFileCreatedInDestinationDirectory(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	var tempDir string
	err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
		f, ok := w.(interface{ Name() string })
		if !ok {
			t.Fatal("writer must expose the temp file Name() for containment assertions")
		}
		tempDir = filepath.Dir(f.Name())
		_, werr := w.Write([]byte("x"))
		return werr
	})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(tempDir) != filepath.Clean(dir) {
		t.Fatalf("temp dir %q != destination dir %q", tempDir, dir)
	}
}

func TestAtomicWriteFile_MissingDirectoryFails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nope", "a.json")
	if err := AtomicWriteFile(p, []byte("x"), 0o600); err == nil {
		t.Fatal("expected error for missing destination directory")
	}
}

// Regression pinned to the two OBSERVED torn checkpoint records. A non-atomic
// writer truncated them at exactly their file length. Simulate the same
// interruption through the atomic writer: the destination never holds a prefix.
func TestAtomicWriteFunc_TornCheckpointRegressions(t *testing.T) {
	cases := []struct {
		name   string
		length int
		cutAt  string
	}{
		{"checkpoint-20260821-203531.json", 4975, `"context"`},
		{"checkpoint-20260901-002917.json", 5445, `"progress"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			p := filepath.Join(dir, tc.name)
			full := `{"schema_version":1,"agent":"ship",` + tc.cutAt + `:{"pad":"` + strings.Repeat("x", tc.length) + `"}}`
			if err := AtomicWriteFile(p, []byte(`{"schema_version":1,"agent":"ship"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			err := AtomicWriteFunc(p, 0o600, func(w io.Writer) error {
				// Interrupted at exactly the observed truncation length.
				if _, werr := w.Write([]byte(full)[:tc.length]); werr != nil {
					return werr
				}
				return errors.New("process killed mid-write")
			})
			if err == nil {
				t.Fatal("expected interruption error")
			}
			got, _ := os.ReadFile(p)
			if !bytes.Equal(got, []byte(`{"schema_version":1,"agent":"ship"}`)) {
				t.Fatalf("destination holds a torn/partial record (%d bytes)", len(got))
			}
			assertNoTempFiles(t, dir, 1)
		})
	}
}

func TestAtomicWriteFile_RefusesSymlinkDestination(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := AtomicWriteFile(link, []byte("replacement"), 0o644); err == nil {
		t.Fatal("AtomicWriteFile replaced a symlink destination")
	}
	if fi, err := os.Lstat(link); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink was replaced or removed: %v %v", fi, err)
	}
	if got, _ := os.ReadFile(target); string(got) != "original" {
		t.Fatalf("symlink target modified: %q", got)
	}
	assertNoTempFiles(t, dir, 2)
}

func TestAtomicWriteFile_RefusesNonRegularDestination(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWriteFile(sub, []byte("x"), 0o644); err == nil {
		t.Fatal("AtomicWriteFile accepted a directory destination")
	}
	assertNoTempFiles(t, dir, 1)
}

func TestAtomicWriteFile_ParentSyncFailureIsTypedAndRenameIsCommitted(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.json")
	if err := AtomicWriteFile(p, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	var syncedDir, contentAtSync string
	orig := syncParentDir
	t.Cleanup(func() { syncParentDir = orig })
	syncParentDir = func(d string) error {
		syncedDir = d
		b, _ := os.ReadFile(p)
		contentAtSync = string(b)
		return fmt.Errorf("disk on fire")
	}
	err := AtomicWriteFile(p, []byte("new"), 0o644)
	if !errors.Is(err, ErrAtomicWriteParentSync) {
		t.Fatalf("err = %v, want ErrAtomicWriteParentSync", err)
	}
	if filepath.Clean(syncedDir) != filepath.Clean(dir) {
		t.Fatalf("synced %q, want parent %q", syncedDir, dir)
	}
	if contentAtSync != "new" {
		t.Fatalf("parent sync ran before the rename took effect (content %q)", contentAtSync)
	}
	if got, _ := os.ReadFile(p); string(got) != "new" {
		t.Fatalf("committed content = %q, want new", got)
	}
	assertNoTempFiles(t, dir, 1)
}

func TestSyncDirectory(t *testing.T) {
	if err := syncDirectory(t.TempDir()); err != nil {
		t.Fatalf("sync of an existing directory failed: %v", err)
	}
	if runtime.GOOS == "windows" {
		return // directory fsync is a no-op on Windows
	}
	if err := syncDirectory(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("sync of a missing directory reported success")
	}
}

func assertNoTempFiles(t *testing.T, dir string, wantEntries int) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != wantEntries {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("dir entries = %v, want %d (temp file leaked)", names, wantEntries)
	}
}

func TestAtomicWriteFile_RetriesTransientAccessDeniedOnExistingWritableDestination(t *testing.T) {
	t.Run("retries_and_succeeds_on_existing_writable_zip", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		p := filepath.Join(dir, "gsd-assets.zip")
		if err := os.WriteFile(p, []byte("old-zip"), 0o644); err != nil {
			t.Fatal(err)
		}

		orig := renameFile
		t.Cleanup(func() { renameFile = orig })
		attempts := 0
		renameFile = func(src, dst string) error {
			attempts++
			if attempts <= 3 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(32)}
			}
			return orig(src, dst)
		}

		if err := AtomicWriteFile(p, []byte("new-zip"), 0o644); err != nil {
			t.Fatalf("AtomicWriteFile failed after transient errors: %v", err)
		}
		if attempts != 4 {
			t.Fatalf("attempts = %d, want 4", attempts)
		}
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "new-zip" {
			t.Fatalf("content = %q, want new-zip", got)
		}
		assertNoTempFiles(t, dir, 1)
	})

	t.Run("rechecks_before_stage_aside_without_callbacks_during_install_retries", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		p := filepath.Join(dir, "cas.txt")
		if err := os.WriteFile(p, []byte("v1"), 0o644); err != nil {
			t.Fatal(err)
		}

		origRename := renameFile
		origBackoffs := windowsRenameBackoffs
		t.Cleanup(func() {
			renameFile = origRename
			windowsRenameBackoffs = origBackoffs
		})
		windowsRenameBackoffs = []time.Duration{time.Millisecond, time.Millisecond}
		renameAttempts := 0
		beforeAttempts := 0
		renameFile = func(src, dst string) error {
			renameAttempts++
			if renameAttempts == 1 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(5)}
			}
			if _, err := os.Lstat(dst); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("install attempt %d observed destination before staged install: %v", renameAttempts-1, err)
			}
			if beforeAttempts != 2 {
				t.Fatalf("beforeRename attempts at staged install = %d, want 2", beforeAttempts)
			}
			if renameAttempts <= 3 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(5)}
			}
			return origRename(src, dst)
		}

		err := atomicWriteNormalizedChecked(p, []byte("v2"), 0o644, func() error {
			beforeAttempts++
			got, err := os.ReadFile(p)
			if err != nil {
				t.Fatalf("beforeRename %d observed staged-aside destination: %v", beforeAttempts, err)
			}
			if string(got) != "v1" {
				t.Fatalf("beforeRename %d content = %q, want v1", beforeAttempts, got)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("atomicWriteNormalizedChecked: %v", err)
		}
		if beforeAttempts != 2 {
			t.Fatalf("beforeAttempts = %d, want 2 (initial rename and pre-stage recheck)", beforeAttempts)
		}
		if renameAttempts != 4 {
			t.Fatalf("renameAttempts = %d, want 4 (initial plus three staged installs)", renameAttempts)
		}
		got, _ := os.ReadFile(p)
		if string(got) != "v2" {
			t.Fatalf("content = %q, want v2", got)
		}
		assertNoTempFiles(t, dir, 1)
	})

	t.Run("aborts_on_cas_loss_during_pre_stage_recheck", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		p := filepath.Join(dir, "cas.txt")
		if err := os.WriteFile(p, []byte("v1"), 0o644); err != nil {
			t.Fatal(err)
		}

		orig := renameFile
		t.Cleanup(func() { renameFile = orig })
		renameAttempts := 0
		renameFile = func(src, dst string) error {
			renameAttempts++
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(5)}
		}

		beforeAttempts := 0
		casLost := errors.New("cas digest mismatch before stage-aside")
		err := atomicWriteNormalizedChecked(p, []byte("v2"), 0o644, func() error {
			beforeAttempts++
			if beforeAttempts == 2 {
				_ = os.WriteFile(p, []byte("concurrent-edit"), 0o644)
				return casLost
			}
			return nil
		})
		if !errors.Is(err, casLost) {
			t.Fatalf("err = %v, want %v", err, casLost)
		}
		if beforeAttempts != 2 {
			t.Fatalf("beforeAttempts = %d, want 2", beforeAttempts)
		}
		if renameAttempts != 1 {
			t.Fatalf("renameAttempts = %d, want 1 (abort before stage-aside)", renameAttempts)
		}
		got, _ := os.ReadFile(p)
		if string(got) != "concurrent-edit" {
			t.Fatalf("content = %q, want concurrent-edit untouched", got)
		}
		assertNoTempFiles(t, dir, 1)
	})

	t.Run("no_retry_on_missing_or_readonly_or_non_permission", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			setup   func(t *testing.T, p string)
			retErr  error
			entries int
		}{
			{
				name:    "missing_destination",
				setup:   func(t *testing.T, p string) {},
				retErr:  fs.ErrPermission,
				entries: 0,
			},
			{
				name: "readonly_destination",
				setup: func(t *testing.T, p string) {
					if err := os.WriteFile(p, []byte("locked"), 0o644); err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(p, 0o444); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Chmod(p, 0o644) })
				},
				retErr:  syscall.Errno(5),
				entries: 1,
			},
			{
				name: "non_permission_error",
				setup: func(t *testing.T, p string) {
					if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
						t.Fatal(err)
					}
				},
				retErr:  fs.ErrNotExist,
				entries: 1,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, "target.txt")
				tc.setup(t, p)

				orig := renameFile
				t.Cleanup(func() { renameFile = orig })
				attempts := 0
				renameFile = func(src, dst string) error {
					attempts++
					return &os.LinkError{Op: "rename", Old: src, New: dst, Err: tc.retErr}
				}

				err := AtomicWriteFile(p, []byte("new"), 0o644)
				if !errors.Is(err, tc.retErr) {
					t.Fatalf("err = %v, want %v", err, tc.retErr)
				}
				if attempts != 1 {
					t.Fatalf("attempts = %d, want 1 (no retry)", attempts)
				}
				assertNoTempFiles(t, dir, tc.entries)
			})
		}
	})

	t.Run("exhausts_retry_budget", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		p := filepath.Join(dir, "always-locked.zip")

		origRename := renameFile
		origBackoffs := windowsRenameBackoffs
		t.Cleanup(func() {
			renameFile = origRename
			windowsRenameBackoffs = origBackoffs
		})
		windowsRenameBackoffs = []time.Duration{time.Millisecond, time.Millisecond}
		attempts := 0
		renameFile = func(src, dst string) error {
			attempts++
			return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(5)}
		}

		err := AtomicWriteFile(p, []byte("new"), 0o644)
		if !errors.Is(err, syscall.Errno(5)) {
			t.Fatalf("err = %v, want syscall.Errno(5)", err)
		}
		if attempts != len(windowsRenameBackoffs)+1 {
			t.Fatalf("attempts = %d, want %d", attempts, len(windowsRenameBackoffs)+1)
		}
		assertNoTempFiles(t, dir, 0)
	})

	t.Run("vacant_destination_retries_concrete_windows_errno", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		p := filepath.Join(dir, "vacant.zip")
		origRename := renameFile
		origBackoffs := windowsRenameBackoffs
		t.Cleanup(func() {
			renameFile = origRename
			windowsRenameBackoffs = origBackoffs
		})
		windowsRenameBackoffs = []time.Duration{time.Millisecond, time.Millisecond}
		attempts := 0
		renameFile = func(src, dst string) error {
			attempts++
			if attempts <= 2 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(32)}
			}
			return origRename(src, dst)
		}
		if err := AtomicWriteFile(p, []byte("new"), 0o644); err != nil {
			t.Fatalf("vacant destination retry: %v", err)
		}
		if attempts != 3 {
			t.Fatalf("attempts = %d, want 3", attempts)
		}
	})
}

func TestRenameFileReplaceAtomic_RollbackAndValidation(t *testing.T) {
	const marker = "243.018-T:TestRenameFileReplaceAtomic_RollbackAndValidation"

	t.Run("same_file_is_noop", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "asset.zip")
		if err := os.WriteFile(path, []byte("same"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := RenameFileReplaceAtomic(path, path); err != nil {
			t.Fatalf("%s: same-file rename: %v", marker, err)
		}
	})

	t.Run("refuses_symlink_destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "new.zip")
		target := filepath.Join(dir, "target.zip")
		dst := filepath.Join(dir, "link.zip")
		_ = os.WriteFile(src, []byte("new"), 0o644)
		_ = os.WriteFile(target, []byte("old"), 0o644)
		if err := os.Symlink(target, dst); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if err := RenameFileReplaceAtomic(src, dst); err == nil {
			t.Fatalf("%s: accepted symlink destination", marker)
		}
		if got, _ := os.ReadFile(target); string(got) != "old" {
			t.Fatalf("%s: symlink target changed to %q", marker, got)
		}
	})

	t.Run("refuses_mode_irregular_destination", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "new.zip")
		dst := filepath.Join(dir, "asset.zip")
		_ = os.WriteFile(src, []byte("new"), 0o644)
		_ = os.WriteFile(dst, []byte("old"), 0o644)
		origLstat := destinationLstat
		t.Cleanup(func() { destinationLstat = origLstat })
		destinationLstat = func(path string) (fs.FileInfo, error) {
			if path == dst {
				return testFileInfo{name: filepath.Base(path), mode: os.ModeIrregular | 0o600}, nil
			}
			return origLstat(path)
		}
		if err := RenameFileReplaceAtomic(src, dst); err == nil {
			t.Fatalf("%s: accepted ModeIrregular destination", marker)
		}
		if got, _ := os.ReadFile(dst); string(got) != "old" {
			t.Fatalf("%s: ModeIrregular destination changed to %q", marker, got)
		}
	})

	t.Run("rollback_failure_retains_displaced_file", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		src := filepath.Join(dir, "new.zip")
		dst := filepath.Join(dir, "asset.zip")
		_ = os.WriteFile(src, []byte("new"), 0o644)
		_ = os.WriteFile(dst, []byte("old"), 0o644)

		origRename := renameFile
		origRollback := rollbackRenameFile
		origBackoffs := windowsRenameBackoffs
		t.Cleanup(func() {
			renameFile = origRename
			rollbackRenameFile = origRollback
			windowsRenameBackoffs = origBackoffs
		})
		windowsRenameBackoffs = []time.Duration{time.Millisecond}
		renameAttempts := 0
		renameFile = func(old, new string) error {
			renameAttempts++
			if renameAttempts == 1 {
				return &os.LinkError{Op: "rename", Old: old, New: new, Err: syscall.Errno(32)}
			}
			return fs.ErrNotExist
		}
		rollbackRenameFile = func(string, string) error {
			return &os.LinkError{Op: "rename", Err: syscall.Errno(5)}
		}
		err := RenameFileReplaceAtomic(src, dst)
		if err == nil || !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: err = %v, want install failure", marker, err)
		}
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			t.Fatal(readErr)
		}
		displaced := 0
		for _, entry := range entries {
			if strings.Contains(entry.Name(), ".gsd-old-") {
				displaced++
				got, readErr := os.ReadFile(filepath.Join(dir, entry.Name()))
				if readErr != nil || string(got) != "old" {
					t.Fatalf("%s: displaced contents = %q, %v", marker, got, readErr)
				}
			}
		}
		if displaced != 1 {
			t.Fatalf("%s: displaced files = %d, entries = %v", marker, displaced, entries)
		}
	})

	t.Run("post_rename_delete_pending_lstat_retries", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		src := filepath.Join(dir, "new.zip")
		dst := filepath.Join(dir, "asset.zip")
		_ = os.WriteFile(src, []byte("new"), 0o644)
		_ = os.WriteFile(dst, []byte("old"), 0o644)

		origRename := renameFile
		origLstat := destinationLstat
		origBackoffs := windowsRenameBackoffs
		t.Cleanup(func() {
			renameFile = origRename
			destinationLstat = origLstat
			windowsRenameBackoffs = origBackoffs
		})
		windowsRenameBackoffs = []time.Duration{time.Millisecond}
		renameAttempts := 0
		renameFile = func(old, new string) error {
			renameAttempts++
			if renameAttempts == 1 {
				return &os.LinkError{Op: "rename", Old: old, New: new, Err: syscall.Errno(32)}
			}
			return origRename(old, new)
		}
		lstatAttempts := 0
		destinationLstat = func(path string) (fs.FileInfo, error) {
			lstatAttempts++
			if lstatAttempts == 2 {
				return nil, &os.PathError{Op: "lstat", Path: path, Err: syscall.Errno(5)}
			}
			return origLstat(path)
		}
		if err := RenameFileReplaceAtomic(src, dst); err != nil {
			t.Fatalf("%s: post-rename lstat retry: %v", marker, err)
		}
		if lstatAttempts < 3 {
			t.Fatalf("%s: lstat attempts = %d, want retry after DELETE_PENDING", marker, lstatAttempts)
		}
	})

	t.Run("failed_install_restores_displaced_file", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		dir := t.TempDir()
		src := filepath.Join(dir, "new.zip")
		dst := filepath.Join(dir, "asset.zip")
		if err := os.WriteFile(src, []byte("new"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}

		orig := renameFile
		t.Cleanup(func() { renameFile = orig })
		attempts := 0
		renameFile = func(src, dst string) error {
			attempts++
			if attempts == 1 {
				return &os.LinkError{Op: "rename", Old: src, New: dst, Err: syscall.Errno(32)}
			}
			return fs.ErrNotExist
		}
		if err := RenameFileReplaceAtomic(src, dst); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: err = %v, want fs.ErrNotExist", marker, err)
		}
		if got, _ := os.ReadFile(dst); string(got) != "old" {
			t.Fatalf("%s: destination not restored: %q", marker, got)
		}
		if got, _ := os.ReadFile(src); string(got) != "new" {
			t.Fatalf("%s: source changed during rollback: %q", marker, got)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 {
			t.Fatalf("%s: displaced sibling leaked: %v", marker, entries)
		}
	})

	t.Run("synthetic_permission_fails_after_one_attempt", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "new.zip")
		dst := filepath.Join(dir, "asset.zip")
		_ = os.WriteFile(src, []byte("new"), 0o644)
		_ = os.WriteFile(dst, []byte("old"), 0o644)
		orig := renameFile
		t.Cleanup(func() { renameFile = orig })
		attempts := 0
		renameFile = func(src, dst string) error {
			attempts++
			return fs.ErrPermission
		}
		if err := RenameFileReplaceAtomic(src, dst); !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("%s: err = %v, want fs.ErrPermission", marker, err)
		}
		if attempts != 1 {
			t.Fatalf("%s: attempts = %d, want 1", marker, attempts)
		}
	})
}

func TestRemoveFileVacatePath_VacatesAndRecreates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gsd-assets.zip")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RemoveFileVacatePath(path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("path remains after vacate: %v", err)
	}
	if err := AtomicWriteFile(path, []byte("new"), 0o644); err != nil {
		t.Fatalf("recreate vacated path: %v", err)
	}
	if err := RemoveFileVacatePath(path); err != nil {
		t.Fatalf("second vacate: %v", err)
	}
	if err := RemoveFileVacatePath(path); err != nil {
		t.Fatalf("idempotent vacate: %v", err)
	}
}

func TestRemoveFileVacatePath_RefusesUnsafeOrReadOnlyPaths(t *testing.T) {
	t.Run("symlink", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "target.zip")
		link := filepath.Join(dir, "link.zip")
		_ = os.WriteFile(target, []byte("keep"), 0o644)
		if err := os.Symlink(target, link); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if err := RemoveFileVacatePath(link); err == nil {
			t.Fatal("RemoveFileVacatePath accepted symlink")
		}
		if got, _ := os.ReadFile(target); string(got) != "keep" {
			t.Fatalf("symlink target changed: %q", got)
		}
	})

	t.Run("mode_irregular", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "irregular.zip")
		_ = os.WriteFile(path, []byte("keep"), 0o644)
		origLstat := destinationLstat
		t.Cleanup(func() { destinationLstat = origLstat })
		destinationLstat = func(candidate string) (fs.FileInfo, error) {
			if candidate == path {
				return testFileInfo{name: filepath.Base(path), mode: os.ModeIrregular | 0o600}, nil
			}
			return origLstat(candidate)
		}
		if err := RemoveFileVacatePath(path); err == nil {
			t.Fatal("RemoveFileVacatePath accepted ModeIrregular path")
		}
	})

	t.Run("read_only_one_attempt", func(t *testing.T) {
		enableConcreteWindowsErrnoForTest(t)
		path := filepath.Join(t.TempDir(), "read-only.zip")
		_ = os.WriteFile(path, []byte("keep"), 0o444)
		origRename := vacateRenameFile
		origBackoffs := windowsRenameBackoffs
		t.Cleanup(func() {
			vacateRenameFile = origRename
			windowsRenameBackoffs = origBackoffs
		})
		windowsRenameBackoffs = []time.Duration{time.Millisecond}
		attempts := 0
		vacateRenameFile = func(string, string) error {
			attempts++
			return &os.LinkError{Op: "rename", Err: syscall.Errno(5)}
		}
		if err := RemoveFileVacatePath(path); err == nil {
			t.Fatal("RemoveFileVacatePath accepted read-only path")
		}
		if attempts != 1 {
			t.Fatalf("attempts = %d, want 1", attempts)
		}
	})
}

func TestAtomicWriteAndVacateHelpers_WindowsOpenHandleAndDeletePending(t *testing.T) {
	const marker = "243.018-T:WindowsOpenHandleAndDeletePending"
	if runtime.GOOS != "windows" {
		t.Skip("Windows live open-handle regression")
	}

	t.Run("atomic_write_preserves_open_reader", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "gsd-assets.zip")
		old := []byte("old-open-handle-contents")
		if err := os.WriteFile(dst, old, 0o644); err != nil {
			t.Fatal(err)
		}
		readOld := holdWindowsFileShareDelete(t, dst)
		if err := AtomicWriteFile(dst, []byte("new"), 0o644); err != nil {
			t.Fatalf("%s: AtomicWriteFile: %v", marker, err)
		}
		gotOld := readOld()
		if !bytes.Equal(gotOld, old) {
			t.Fatalf("%s: open reader changed: %q", marker, gotOld)
		}
	})

	t.Run("rename_replace_preserves_open_reader", func(t *testing.T) {
		dir := t.TempDir()
		src := filepath.Join(dir, "new.zip")
		dst := filepath.Join(dir, "gsd-assets.zip")
		old := []byte("old-rename-handle-contents")
		_ = os.WriteFile(src, []byte("new"), 0o644)
		_ = os.WriteFile(dst, old, 0o644)
		readOld := holdWindowsFileShareDelete(t, dst)
		if err := RenameFileReplaceAtomic(src, dst); err != nil {
			t.Fatalf("%s: RenameFileReplaceAtomic: %v", marker, err)
		}
		gotOld := readOld()
		if !bytes.Equal(gotOld, old) {
			t.Fatalf("%s: open reader changed: %q", marker, gotOld)
		}
	})

	t.Run("vacate_and_recreate_open_path", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "gsd-assets.zip")
		_ = os.WriteFile(path, []byte("old"), 0o644)
		holdWindowsFileShareDelete(t, path)
		if err := RemoveFileVacatePath(path); err != nil {
			t.Fatalf("%s: vacate: %v", marker, err)
		}
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: pathname not vacant: %v", marker, err)
		}
		if err := AtomicWriteFile(path, []byte("new"), 0o644); err != nil {
			t.Fatalf("%s: immediate recreate: %v", marker, err)
		}
	})
}

func TestWindowsRenameRetrySchedule(t *testing.T) {
	want := []time.Duration{
		5 * time.Millisecond,
		10 * time.Millisecond,
		20 * time.Millisecond,
		40 * time.Millisecond,
		80 * time.Millisecond,
		150 * time.Millisecond,
		250 * time.Millisecond,
		400 * time.Millisecond,
		600 * time.Millisecond,
	}
	if len(windowsRenameBackoffs) != len(want) {
		t.Fatalf("windowsRenameBackoffs = %v, want %v", windowsRenameBackoffs, want)
	}
	for i := range want {
		if windowsRenameBackoffs[i] != want[i] {
			t.Fatalf("windowsRenameBackoffs = %v, want %v", windowsRenameBackoffs, want)
		}
	}
	script := PowerShellWriteManagedTextScript()
	if !strings.Contains(script, "@(5, 10, 20, 40, 80, 150, 250, 400, 600)") {
		t.Fatalf("PowerShell backoffs do not mirror Go schedule")
	}
}

func TestClassifyAndNormalizeManagedTextBytes_R11R12Contract(t *testing.T) {
	classCases := []struct {
		name   string
		path   string
		sample []byte
		want   ManagedTextClass
	}{
		{name: "patch_unmanaged_with_nul", path: "diffs/change.patch", sample: []byte{0x00, 0xff, 'a'}, want: ManagedTextUnmanaged},
		{name: "raw_unmanaged_with_invalid_utf8", path: "fixtures/bad.raw", sample: []byte{0xff, 0xfe, 0x00}, want: ManagedTextUnmanaged},
		{name: "golden_unmanaged", path: "testdata/out.golden", sample: []byte("hello\r\n"), want: ManagedTextUnmanaged},
		{name: "archive_checkpoints_unmanaged", path: ".backlogit/archive/checkpoints/cp.json", sample: []byte("{}"), want: ManagedTextUnmanaged},
		{name: "git_dir_unmanaged", path: ".git/HEAD", sample: []byte("ref: refs/heads/main\n"), want: ManagedTextUnmanaged},
		{name: "vendor_dir_unmanaged", path: "vendor/pkg/a.go", sample: []byte("package pkg\n"), want: ManagedTextUnmanaged},
		{name: "binary_ext_exe", path: "tool/gsd.exe", sample: []byte("MZ"), want: ManagedTextBinaryRaw},
		{name: "binary_nul_in_md", path: "docs/weird.md", sample: []byte("abc\x00def"), want: ManagedTextBinaryRaw},
		{name: "binary_invalid_utf8_in_go", path: "internal/bad.go", sample: []byte{0xff, 0xfe, 0xfd}, want: ManagedTextBinaryRaw},
		{name: "bat_crlf_exception", path: "scripts/build.bat", sample: []byte("@echo off\r\n"), want: ManagedTextCRLFException},
		{name: "cmd_crlf_exception", path: "scripts/RUN.CMD", sample: []byte("@echo off\n"), want: ManagedTextCRLFException},
		{name: "managed_lf_go", path: "internal/ops/atomicwrite.go", sample: []byte("package ops\n"), want: ManagedTextLF},
		{name: "managed_lf_md", path: "docs/README.md", sample: []byte("# Title"), want: ManagedTextLF},
		{name: "managed_lf_8k_split_utf8", path: "docs/utf8.md", sample: append(bytes.Repeat([]byte("a"), 8191), 0xc3), want: ManagedTextLF},
		{name: "binary_nul_after_8k_in_md", path: "docs/large-nul.md", sample: append(bytes.Repeat([]byte("a\n"), 5000), 0x00, 'x'), want: ManagedTextBinaryRaw},
		{name: "binary_invalid_utf8_after_8k_in_go", path: "internal/large-bad.go", sample: append(bytes.Repeat([]byte("a\n"), 5000), 0xff, 0xfe), want: ManagedTextBinaryRaw},
	}
	for _, tc := range classCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyManagedTextForPath(tc.path, tc.sample); got != tc.want {
				t.Fatalf("ClassifyManagedTextForPath(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
	for _, binPost8k := range [][]byte{
		append(bytes.Repeat([]byte("a\r\n"), 4000), 0x00, 'z'),
		append(bytes.Repeat([]byte("a\r\n"), 4000), 0xff, 0xfe),
	} {
		got := NormalizeManagedTextBytesForPath("docs/post8k.md", binPost8k)
		if !bytes.Equal(got, binPost8k) {
			t.Fatalf("NormalizeManagedTextBytesForPath mutated >8KiB binary/non-UTF-8 buffer")
		}
	}

	normCases := []struct {
		name string
		path string
		in   []byte
		want []byte
	}{
		{name: "lf_bom_crlf_lonecr_no_eof_nl", path: "docs/a.md", in: []byte("\xef\xbb\xbfone\r\ntwo\rthree"), want: []byte("one\ntwo\nthree\n")},
		{name: "lf_surplus_trailing_lf", path: "docs/a.md", in: []byte("text\n\n"), want: []byte("text\n")},
		{name: "lf_surplus_trailing_crlf", path: "docs/a.md", in: []byte("text\r\n\r\n"), want: []byte("text\n")},
		{name: "lf_only_newlines", path: "docs/a.md", in: []byte("\n\n"), want: []byte("\n")},
		{name: "lf_empty", path: "docs/a.md", in: []byte{}, want: []byte{}},
		{name: "lf_bom_only", path: "docs/a.md", in: []byte("\xef\xbb\xbf"), want: []byte{}},
		{name: "crlf_exception_bom_and_lf", path: "scripts/a.bat", in: []byte("\xef\xbb\xbfa\nb\rc"), want: []byte("a\r\nb\r\nc\r\n")},
		{name: "crlf_exception_surplus_crlf", path: "scripts/a.cmd", in: []byte("text\r\n\r\n"), want: []byte("text\r\n")},
		{name: "crlf_exception_surplus_lf", path: "scripts/a.bat", in: []byte("text\n\n"), want: []byte("text\r\n")},
		{name: "crlf_exception_only_newlines", path: "scripts/a.bat", in: []byte("\r\n\r\n"), want: []byte("\r\n")},
		{name: "unmanaged_raw_untouched", path: "fixtures/a.raw", in: []byte("\xef\xbb\xbfa\r\nb\n\n"), want: []byte("\xef\xbb\xbfa\r\nb\n\n")},
		{name: "binary_untouched", path: "docs/a.png", in: []byte("\xef\xbb\xbfa\r\n\x00"), want: []byte("\xef\xbb\xbfa\r\n\x00")},
	}
	for _, tc := range normCases {
		t.Run(tc.name, func(t *testing.T) {
			got := NormalizeManagedTextBytesForPath(tc.path, tc.in)
			if !bytes.Equal(got, tc.want) {
				t.Fatalf("NormalizeManagedTextBytesForPath(%q, %q) = %q, want %q", tc.path, tc.in, got, tc.want)
			}
		})
	}
}

func TestCheckpointContinuityPathsAreUnmanagedAcrossAdapters(t *testing.T) {
	paths := []string{
		".backlogit/archive/checkpoint-amendments/x.amendment.json",
		".backlogit/archive/checkpoint-repairs/x.repair.json",
		".backlog/archive/checkpoint-amendments/x.amendment.json",
		".backlog/archive/checkpoint-repairs/x.repair.json",
		"work/archive/checkpoint-amendments/x.amendment.json",
		"work/archive/checkpoint-repairs/x.repair.json",
		".gsd/checkpoints/amendments/.backlogit/x.amendment.json",
		".gsd/checkpoints/amendments/generations/.backlog/x/0123.amendment.json",
	}
	for _, path := range paths {
		t.Run(strings.ReplaceAll(path, "/", "_"), func(t *testing.T) {
			const marker = "245.005-T:TestCheckpointContinuityPathsAreUnmanagedAcrossAdapters"
			raw := []byte("\xef\xbb\xbflegacy\r\nbytes\r\n")
			if got := ClassifyManagedTextForPath(path, raw); got != ManagedTextUnmanaged {
				t.Fatalf("%s: ClassifyManagedTextForPath(%q) = %q, want %q", marker, path, got, ManagedTextUnmanaged)
			}
			if got := NormalizeManagedTextBytesForPath(path, raw); !bytes.Equal(got, raw) {
				t.Fatalf("%s: NormalizeManagedTextBytesForPath(%q) mutated unmanaged bytes", marker, path)
			}
		})
	}

	for name, script := range map[string]string{
		"powershell": PowerShellWriteManagedTextScript(),
		"python":     PythonWriteManagedTextScript(),
	} {
		t.Run(name+"_segments", func(t *testing.T) {
			for _, segment := range []string{
				"/archive/checkpoint-amendments/",
				"/archive/checkpoint-repairs/",
				"/.gsd/checkpoints/amendments/",
			} {
				if !strings.Contains(script, segment) {
					t.Fatalf("%s script missing unmanaged segment %q", name, segment)
				}
			}
		})
	}
}

func TestAtomicWriteManagedText_ProducerBoundary(t *testing.T) {
	dir := t.TempDir()

	mdPath := filepath.Join(dir, "doc.md")
	if err := AtomicWriteManagedText(mdPath, []byte("\xef\xbb\xbfline1\r\nline2\rline3\n\n"), 0o644); err != nil {
		t.Fatalf("AtomicWriteManagedText(.md): %v", err)
	}
	gotMD, err := os.ReadFile(mdPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "line1\nline2\nline3\n"; string(gotMD) != want {
		t.Fatalf("md = %q, want %q", gotMD, want)
	}

	batPath := filepath.Join(dir, "run.bat")
	if err := AtomicWriteManagedText(batPath, []byte("\xef\xbb\xbf@echo off\necho hi\n\n"), 0o644); err != nil {
		t.Fatalf("AtomicWriteManagedText(.bat): %v", err)
	}
	gotBat, err := os.ReadFile(batPath)
	if err != nil {
		t.Fatal(err)
	}
	if want := "@echo off\r\necho hi\r\n"; string(gotBat) != want {
		t.Fatalf("bat = %q, want %q", gotBat, want)
	}

	rawPath := filepath.Join(dir, "keep.raw")
	rawBytes := []byte("\xef\xbb\xbfraw\r\n\r\n")
	if err := AtomicWriteManagedText(rawPath, rawBytes, 0o644); err != nil {
		t.Fatalf("AtomicWriteManagedText(.raw): %v", err)
	}
	gotRaw, err := os.ReadFile(rawPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gotRaw, rawBytes) {
		t.Fatalf("raw = %q, want untouched %q", gotRaw, rawBytes)
	}
}

func TestR12CrossShellProducerParity_GoAndPowerShell(t *testing.T) {
	const marker = "237.008-T:TestR12CrossShellProducerParity_GoAndPowerShell"

	t.Run("R11_R15_unmanaged_archive_checkpoint_reconcile_paths", func(t *testing.T) {
		rawSample := []byte("\xef\xbb\xbflegacy\r\ncontent\r\n")
		paths := []string{
			".backlogit/archive/243-S.md",
			".backlogit/checkpoints/checkpoint-20261116-080647.json",
			".backlogit/reconcile/243-S-pre.md",
			".backlog/archive/old.md",
			".backlog/checkpoints/cp.json",
			".backlog/reconcile/rec.md",
			"docs/archive/memory/old.md",
			"checkpoints/cp.json",
			"archive/checkpoints/cp.json",
			"testdata/checkpoints/cp.json",
			"internal/ops/testdata/checkpoints/checkpoint-20260821-203531.json",
			filepath.Join(t.TempDir(), ".backlogit", "archive", "243-S.md"),
			filepath.Join(t.TempDir(), ".backlogit", "checkpoints", "checkpoint-20261116-080647.json"),
			filepath.Join(t.TempDir(), ".backlogit", "reconcile", "243-S-pre.md"),
			filepath.Join(t.TempDir(), "docs", "archive", "memory", "old.md"),
			filepath.Join(t.TempDir(), "internal", "ops", "testdata", "checkpoints", "checkpoint-20260821-203531.json"),
		}
		for _, p := range paths {
			if got := ClassifyManagedTextForPath(p, rawSample); got != ManagedTextUnmanaged {
				t.Fatalf("%s: ClassifyManagedTextForPath(%q) = %q, want %q", marker, p, got, ManagedTextUnmanaged)
			}
			if norm := NormalizeManagedTextBytesForPath(p, rawSample); !bytes.Equal(norm, rawSample) {
				t.Fatalf("%s: NormalizeManagedTextBytesForPath(%q) mutated unmanaged bytes", marker, p)
			}
		}
	})

	var pwshBins []string
	seenBins := make(map[string]bool)
	for _, cand := range []string{"pwsh", "powershell.exe", "powershell"} {
		if p, err := exec.LookPath(cand); err == nil {
			key := strings.ToLower(filepath.Clean(p))
			if !seenBins[key] {
				seenBins[key] = true
				pwshBins = append(pwshBins, p)
			}
		}
	}
	if len(pwshBins) == 0 {
		t.Skipf("%s: neither pwsh nor powershell available on PATH", marker)
	}
	pwshBin := pwshBins[0]

	script := PowerShellWriteManagedTextScript()
	if !strings.Contains(script, "$fs.Flush($true)") || !strings.Contains(script, "Move-Item -LiteralPath") {
		t.Fatalf("%s: PowerShellWriteManagedTextScript missing $fs.Flush($true) or Move-Item -LiteralPath", marker)
	}

	largePayload := append([]byte("\xef\xbb\xbf"), bytes.Repeat([]byte("line-with-crlf\r\n"), 3000)...) // > 40 KiB
	cases := []struct {
		name      string
		rel       string
		in        []byte
		overwrite []byte
	}{
		{name: "json_bom_crlf", rel: "docs/closure/evidence/out.json", in: []byte("\xef\xbb\xbf{\"ok\":true}\r\n\r\n")},
		{name: "yaml_lone_cr", rel: ".gsd/config.yaml", in: []byte("a: 1\rb: 2")},
		{name: "markdown_overwrite", rel: "docs/guide.md", in: []byte("\xef\xbb\xbf# Title\r\nBody"), overwrite: []byte("old\r\n")},
		{name: "spaces_and_brackets", rel: "sub dir [v1]/test file.json", in: []byte("\xef\xbb\xbf{\"v\":1}\r\n")},
		{name: "large_40kib_payload", rel: "docs/large.md", in: largePayload},
		{name: "empty_payload", rel: "docs/empty.md", in: []byte{}},
		{name: "bom_only_payload", rel: "docs/bom.md", in: []byte("\xef\xbb\xbf")},
		{name: "only_newlines", rel: "docs/nl.md", in: []byte("\r\n\n")},
		{name: "bat_crlf_exception", rel: "scripts/build.bat", in: []byte("\xef\xbb\xbf@echo off\necho hi\n\n")},
		{name: "cmd_crlf_exception", rel: "scripts/run.cmd", in: []byte("@echo off\recho ok")},
		{name: "raw_unmanaged", rel: "logs/stdout.raw", in: []byte("\xef\xbb\xbfraw\r\n\r\n")},
		{name: "patch_unmanaged", rel: "diffs/a.patch", in: []byte("diff --git a/x b/x\r\n")},
		{name: "golden_unmanaged", rel: "testdata/x.golden", in: []byte("\xef\xbb\xbfgolden\r\n")},
		{name: "archive_unmanaged", rel: ".backlogit/archive/244-S.md", in: []byte("\xef\xbb\xbf---\r\nid: 244-S\r\n---")},
		{name: "checkpoint_unmanaged", rel: ".backlogit/checkpoints/cp.json", in: []byte("{\"ok\":true}\r\n")},
		{name: "binary_nul_bytes", rel: "docs/has_nul.md", in: []byte("abc\x00def\r\n")},
		{name: "binary_invalid_utf8", rel: "docs/bad.md", in: []byte{0xff, 0xfe, '\r', '\n'}},
	}

	for _, bin := range pwshBins {
		t.Run("shell_"+filepath.Base(bin), func(t *testing.T) {
			t.Setenv("GSD_MANAGED_WRITE_DST_PATH", filepath.Join(t.TempDir(), "should-be-overridden.txt"))
			t.Setenv("GSD_MANAGED_WRITE_REL_PATH", "should-be-overridden.txt")
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					goRoot := t.TempDir()
					psRoot := t.TempDir()
					goDst := filepath.Join(goRoot, filepath.FromSlash(tc.rel))
					psDst := filepath.Join(psRoot, filepath.FromSlash(tc.rel))
					if err := os.MkdirAll(filepath.Dir(goDst), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.MkdirAll(filepath.Dir(psDst), 0o755); err != nil {
						t.Fatal(err)
					}
					if tc.overwrite != nil {
						_ = os.WriteFile(goDst, tc.overwrite, 0o644)
						_ = os.WriteFile(psDst, tc.overwrite, 0o644)
					}

					if err := AtomicWriteManagedTextForRelPath(goDst, tc.rel, tc.in, 0o644); err != nil {
						t.Fatalf("%s: Go write failed: %v", marker, err)
					}
					if err := WriteManagedTextViaPowerShell(context.Background(), bin, psDst, tc.rel, tc.in); err != nil {
						t.Fatalf("%s: PowerShell (%s) write failed: %v", marker, bin, err)
					}

					goBytes, err := os.ReadFile(goDst)
					if err != nil {
						t.Fatal(err)
					}
					psBytes, err := os.ReadFile(psDst)
					if err != nil {
						t.Fatal(err)
					}
					goSum := sha256.Sum256(goBytes)
					psSum := sha256.Sum256(psBytes)
					if goSum != psSum {
						t.Fatalf("%s: SHA-256 mismatch for %s (%s): go=%s ps=%s (len go=%d ps=%d)",
							marker, tc.rel, bin, hex.EncodeToString(goSum[:]), hex.EncodeToString(psSum[:]), len(goBytes), len(psBytes))
					}
					if ClassifyManagedTextForPath(tc.rel, tc.in) == ManagedTextLF {
						if bytes.Contains(psBytes, []byte("\r\n")) || bytes.HasPrefix(psBytes, []byte{0xef, 0xbb, 0xbf}) {
							t.Fatalf("%s: managed-lf output contains CRLF or BOM", marker)
						}
					}
					assertNoTempFiles(t, filepath.Dir(psDst), 1)
				})
			}
		})
	}

	t.Run("failure_paths_refuse_directory_and_reparse_point_with_no_temp_leaks", func(t *testing.T) {
		dir := t.TempDir()
		sub := filepath.Join(dir, "subdir")
		if err := os.Mkdir(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := WriteManagedTextViaPowerShell(context.Background(), pwshBin, sub, "subdir", []byte("hi\n")); err == nil {
			t.Fatalf("%s: expected error for directory destination", marker)
		}
		assertNoTempFiles(t, dir, 1)

		target := filepath.Join(dir, "target.md")
		link := filepath.Join(dir, "link.md")
		_ = os.WriteFile(target, []byte("keep\n"), 0o644)
		if err := os.Symlink(target, link); err == nil {
			if err := WriteManagedTextViaPowerShell(context.Background(), pwshBin, link, "link.md", []byte("new\n")); err == nil {
				t.Fatalf("%s: expected error for symlink/reparse destination", marker)
			}
			got, _ := os.ReadFile(target)
			if string(got) != "keep\n" {
				t.Fatalf("%s: symlink target modified: %q", marker, got)
			}
			assertNoTempFiles(t, dir, 3)
		}
	})

	// Absolute destination under an unmanaged workspace-relative path must keep unmanaged bytes when relPath is supplied.
	ws := t.TempDir()
	for _, rel := range []string{"vendor/file.txt", "build/docs/summary.md"} {
		abs := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		unmanaged := []byte("\xef\xbb\xbfkeep\r\nunmanaged")
		if err := AtomicWriteManagedTextForRelPath(abs, rel, unmanaged, 0o644); err != nil {
			t.Fatalf("AtomicWriteManagedTextForRelPath(%q): %v", rel, err)
		}
		got, err := os.ReadFile(abs)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, unmanaged) {
			t.Fatalf("%s normalized unmanaged bytes: got %q, want %q", rel, got, unmanaged)
		}
	}
}
