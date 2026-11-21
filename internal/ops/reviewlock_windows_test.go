//go:build windows

package ops

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestReviewRecording_WindowsAccessDeniedLockLeaf(t *testing.T) {
	t.Run("persistent denial on an existing regular leaf is RECORDING_ACTIVE", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		lockAbs := lockAbsFor(root, recManifestRel)
		if err := os.WriteFile(lockAbs, []byte("held\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		// A read-only leaf makes the exclusive open fail with ERROR_ACCESS_DENIED.
		if err := os.Chmod(lockAbs, 0o400); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(lockAbs, 0o600) })
		if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrRecordingActive) {
			t.Errorf("record err = %v, want ErrRecordingActive", err)
		}
		if _, err := RecoverReviewRecording(root, recManifestRel); !errors.Is(err, ErrRecordingActive) {
			t.Errorf("recover err = %v, want ErrRecordingActive", err)
		}
	})
	t.Run("directory at the leaf stays PATH_REJECTED", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		if err := os.Mkdir(lockAbsFor(root, recManifestRel), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrPathEscape) {
			t.Errorf("err = %v, want ErrPathEscape", err)
		}
	})
}

// markDeletePending sets classic (non-POSIX) delete disposition, which keeps
// the name present and every later open failing with ERROR_ACCESS_DENIED until
// the last handle closes.
func markDeletePending(h syscall.Handle) error {
	const fileDispositionInfo = 4
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("SetFileInformationByHandle")
	del := uint32(1)
	r, _, err := proc.Call(uintptr(h), fileDispositionInfo, uintptr(unsafe.Pointer(&del)), unsafe.Sizeof(del))
	if r == 0 {
		return err
	}
	return nil
}

// openDeletePending leaves lockAbs in the delete-pending state a concurrent
// holder's close-then-remove produces: removed, but with a handle still open.
func openDeletePending(t *testing.T, lockAbs string) syscall.Handle {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(lockAbs)
	if err != nil {
		t.Fatal(err)
	}
	const deleteAccess = 0x00010000
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE|deleteAccess,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil,
		syscall.CREATE_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := markDeletePending(h); err != nil {
		_ = syscall.CloseHandle(h)
		t.Skipf("cannot create a delete-pending file on this host: %v", err)
	}
	return h
}

func TestReviewRecording_WindowsDeletePendingLeafIsNeverAGenericFailure(t *testing.T) {
	t.Run("pending for the whole window is RECORDING_ACTIVE", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		h := openDeletePending(t, lockAbsFor(root, recManifestRel))
		defer func() { _ = syscall.CloseHandle(h) }()
		if err := RecordReviewResult(root, baseResult(1, "PASS")); !errors.Is(err, ErrRecordingActive) {
			t.Errorf("err = %v, want ErrRecordingActive", err)
		}
	})
	t.Run("released within the window is acquired", func(t *testing.T) {
		root := newRecorderWorkspace(t, "")
		h := openDeletePending(t, lockAbsFor(root, recManifestRel))
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			time.Sleep(3 * time.Millisecond)
			_ = syscall.CloseHandle(h)
		}()
		defer func() { <-closed }()
		// Scheduling can stretch the holder past the window; both outcomes are
		// contention, only a generic open failure is wrong.
		if err := RecordReviewResult(root, baseResult(1, "PASS")); err != nil && !errors.Is(err, ErrRecordingActive) {
			t.Errorf("err = %v, want success or ErrRecordingActive", err)
		}
	})
}

func TestAcquireAndReleaseOSLockFileClosesHandleCleanly(t *testing.T) {
	lockAbs := filepath.Join(t.TempDir(), "test.review.lock")
	release, err := acquireOSLockFile(lockAbs)
	if err != nil {
		t.Fatalf("acquireOSLockFile first acquire: %v", err)
	}
	release()
	if _, err := os.Stat(lockAbs); !os.IsNotExist(err) {
		t.Fatalf("expected lock file %s to be unlinked on release, stat err=%v", lockAbs, err)
	}
	release2, err := acquireOSLockFile(lockAbs)
	if err != nil {
		t.Fatalf("acquireOSLockFile re-acquire after release: %v", err)
	}
	release2()

	if !IsProcessAlive(os.Getpid()) {
		t.Fatalf("IsProcessAlive(os.Getpid()) = false, want true")
	}
	_ = FindDescendantPIDs(os.Getpid())
}

func TestAcquireOSLockFileWindowsACLDenialAndPostCloseReplacement(t *testing.T) {
	origCreate := createLockFileFunc
	origAfterClose := testHookAfterLockCloseBeforeRemove
	t.Cleanup(func() {
		createLockFileFunc = origCreate
		testHookAfterLockCloseBeforeRemove = origAfterClose
	})

	t.Run("lock leaf presence and parent enumeration", func(t *testing.T) {
		parent := t.TempDir()
		lockAbs := filepath.Join(parent, "test.review.lock")
		if present, accessible := lockLeafPresentInParentDir(lockAbs); present || !accessible {
			t.Fatalf("absent leaf = present %t, accessible %t; want false, true", present, accessible)
		}
		if err := os.WriteFile(lockAbs, []byte("held\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if present, accessible := lockLeafPresentInParentDir(lockAbs); !present || !accessible {
			t.Fatalf("present leaf = present %t, accessible %t; want true, true", present, accessible)
		}
		missingParentLock := filepath.Join(parent, "missing", "test.review.lock")
		if present, accessible := lockLeafPresentInParentDir(missingParentLock); present || accessible {
			t.Fatalf("missing parent = present %t, accessible %t; want false, false", present, accessible)
		}
	})

	for _, tc := range []struct {
		name   string
		parent func(*testing.T) string
	}{
		{
			name: "accessible parent without leaf",
			parent: func(t *testing.T) string {
				return t.TempDir()
			},
		},
		{
			name: "parent cannot be enumerated",
			parent: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "missing")
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			createCalls := 0
			createLockFileFunc = func(*uint16, uint32, uint32, *syscall.SecurityAttributes, uint32, uint32, int32) (syscall.Handle, error) {
				createCalls++
				return 0, errorAccessDenied
			}
			_, err := acquireOSLockFile(filepath.Join(tc.parent(t), "test.review.lock"))
			if !errors.Is(err, errorAccessDenied) {
				t.Fatalf("acquireOSLockFile err = %v, want errorAccessDenied", err)
			}
			if errors.Is(err, ErrRecordingActive) {
				t.Fatalf("acquireOSLockFile err = %v, must not be ErrRecordingActive", err)
			}
			if createCalls != 2 {
				t.Fatalf("CreateFile calls = %d, want prompt failure after 2 denials", createCalls)
			}
			createLockFileFunc = origCreate
		})
	}

	t.Run("post-close replacement remains intact", func(t *testing.T) {
		createLockFileFunc = origCreate
		lockAbs := filepath.Join(t.TempDir(), "test.review.lock")
		release, err := acquireOSLockFile(lockAbs)
		if err != nil {
			t.Fatal(err)
		}
		const replacement = "replacement\n"
		hookCalls := 0
		testHookAfterLockCloseBeforeRemove = func(path string) {
			hookCalls++
			if err := os.Remove(path); err != nil {
				t.Errorf("remove original lock: %v", err)
				return
			}
			if err := os.WriteFile(path, []byte(replacement), 0o600); err != nil {
				t.Errorf("install replacement lock: %v", err)
			}
		}

		release()
		testHookAfterLockCloseBeforeRemove = origAfterClose
		if hookCalls != 1 {
			t.Fatalf("post-close hook calls = %d, want 1", hookCalls)
		}
		data, err := os.ReadFile(lockAbs)
		if err != nil {
			t.Fatalf("replacement lock disappeared: %v", err)
		}
		if string(data) != replacement {
			t.Fatalf("replacement lock changed: %q", data)
		}
	})
}

func TestIsProcessAliveWindowsSeams(t *testing.T) {
	origOpen := openProcessFunc
	origExit := getExitCodeProcessFunc
	origClose := closeHandleFunc
	t.Cleanup(func() {
		openProcessFunc = origOpen
		getExitCodeProcessFunc = origExit
		closeHandleFunc = origClose
	})
	closedHandles := 0
	closeHandleFunc = func(syscall.Handle) error {
		closedHandles++
		return nil
	}

	// ERROR_ACCESS_DENIED (5) must fail closed as alive (true).
	openProcessFunc = func(uint32, bool, uint32) (syscall.Handle, error) {
		return 0, errorAccessDenied
	}
	if !IsProcessAlive(12345) {
		t.Fatal("IsProcessAlive must return true on ERROR_ACCESS_DENIED")
	}

	// ERROR_INVALID_PARAMETER (87) must report dead (false).
	openProcessFunc = func(uint32, bool, uint32) (syscall.Handle, error) {
		return 0, errorInvalidParameter
	}
	if IsProcessAlive(12345) {
		t.Fatal("IsProcessAlive must return false on ERROR_INVALID_PARAMETER")
	}

	// GetExitCodeProcess failure on a valid handle must fail closed as alive (true).
	openProcessFunc = func(uint32, bool, uint32) (syscall.Handle, error) {
		return syscall.Handle(42), nil
	}
	getExitCodeProcessFunc = func(syscall.Handle, *uint32) error {
		return errors.New("exit code query failed")
	}
	if !IsProcessAlive(12345) {
		t.Fatal("IsProcessAlive must return true when GetExitCodeProcess fails")
	}
	if closedHandles != 1 {
		t.Fatalf("closedHandles = %d, want 1", closedHandles)
	}

	// Non-positive or >uint32 PID must return false without calling OpenProcess.
	if IsProcessAlive(0) || IsProcessAlive(-1) || IsProcessAlive(1<<33) {
		t.Fatal("IsProcessAlive must return false for out-of-range PIDs")
	}
}
