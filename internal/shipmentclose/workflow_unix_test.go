//go:build !windows

package shipmentclose

import "testing"

// TestNewShipCommandRunsInOwnProcessGroup is POSIX-only: it cannot be observed on Windows, where the tree kill
// is covered by the subprocess timeout test.
func TestNewShipCommandRunsInOwnProcessGroup(t *testing.T) {
	cmd := newShipCommand(t.Context(), []string{"backlogit", "shipment", "ship", "050-S"}, ".")
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		t.Error("the ship command must run in its own process group so a timeout kills the whole group")
	}
}
