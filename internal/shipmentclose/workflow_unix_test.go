//go:build !windows

package shipmentclose

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestExecuteShipSubprocessKillsDescendantAfterNonZeroExit is POSIX-only: it needs the ship child's process group to
// outlive the child. On Windows the exited root PID can no longer anchor taskkill /T, so a descendant of a child that
// already exited cannot be found; that Job Object limitation is tracked in stash 9CAC4404.
func TestExecuteShipSubprocessKillsDescendantAfterNonZeroExit(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	t.Setenv(shipHelperEnv, "parent-fails")
	t.Setenv(shipHelperPIDFileEnv, pidFile)

	rc, _, _, timedOut := executeShipSubprocessDefault([]string{os.Args[0], "-test.run=^TestShipSubprocessHelperProcess$"}, ".", time.Minute)
	if rc != 3 || timedOut {
		t.Fatalf("want the child's exit code 3 without timeout, got rc=%d timedOut=%v", rc, timedOut)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("harness defect: the grandchild never recorded its PID: %v", err)
	}
	grandchildPID, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	for deadline := time.Now().Add(3 * time.Second); IsProcessAlive(grandchildPID); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the grandchild (PID %d) survived the child's non-zero exit: the process group must be killed", grandchildPID)
		}
	}
}

// TestExecuteShipSubprocessKillsDescendantAfterSuccessfulExit is POSIX-only for the same reason: a descendant that
// closed its stdio and outlived a child that exited 0 can only be found through the surviving process group; the
// Windows Job Object limitation is tracked in stash 9CAC4404.
func TestExecuteShipSubprocessKillsDescendantAfterSuccessfulExit(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	t.Setenv(shipHelperEnv, "parent-succeeds-quiet")
	t.Setenv(shipHelperPIDFileEnv, pidFile)

	rc, _, _, timedOut := executeShipSubprocessDefault([]string{os.Args[0], "-test.run=^TestShipSubprocessHelperProcess$"}, ".", time.Minute)
	if rc != 0 || timedOut {
		t.Fatalf("want the child's success without timeout, got rc=%d timedOut=%v", rc, timedOut)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("harness defect: the grandchild never recorded its PID: %v", err)
	}
	grandchildPID, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	for deadline := time.Now().Add(3 * time.Second); IsProcessAlive(grandchildPID); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the grandchild (PID %d) survived the child's successful exit: the process group must be killed", grandchildPID)
		}
	}
}

// TestNewShipCommandRunsInOwnProcessGroup is POSIX-only: it cannot be observed on Windows, where the tree kill
// is covered by the subprocess timeout test.
func TestNewShipCommandRunsInOwnProcessGroup(t *testing.T) {
	cmd := newShipCommand(t.Context(), []string{"backlogit", "shipment", "ship", "050-S"}, ".")
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Error("the ship command must run in its own process group so a timeout kills the whole group")
	}
}
