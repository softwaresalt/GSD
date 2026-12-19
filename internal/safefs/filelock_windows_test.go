//go:build windows

package safefs

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAcquireAndReleaseOSLockFileClosesHandleCleanly(t *testing.T) {
	lockAbs := filepath.Join(t.TempDir(), "test.review.lock")
	release, err := AcquireFileLock(lockAbs)
	if err != nil {
		t.Fatalf("acquireOSLockFile first acquire: %v", err)
	}
	release()
	if _, err := os.Stat(lockAbs); !os.IsNotExist(err) {
		t.Fatalf("expected lock file %s to be unlinked on release, stat err=%v", lockAbs, err)
	}
	release2, err := AcquireFileLock(lockAbs)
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
			_, err := AcquireFileLock(filepath.Join(tc.parent(t), "test.review.lock"))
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
		release, err := AcquireFileLock(lockAbs)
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
