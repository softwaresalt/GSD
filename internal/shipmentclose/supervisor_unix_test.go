//go:build !windows

package shipmentclose

import (
	"strings"
	"testing"
)

// TestBuildSupervisorCommandRunsInOwnProcessGroupUnix is POSIX-only: the detached supervisor must lead its own
// process group so the foreground caller's group signals cannot reach it. It cannot be observed on Windows.
func TestBuildSupervisorCommandRunsInOwnProcessGroupUnix(t *testing.T) {
	cmd := buildSupervisorCommand("gsd", t.TempDir(), "050-S", "050-F", strings.Repeat("a", 32))
	if cmd == nil {
		t.Fatalf("buildSupervisorCommand returned nil")
	}
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Errorf("the supervisor must run in its own process group (Setpgid)")
	}
}
