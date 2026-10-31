//go:build windows

package shipmentclose

import "testing"

// TestIsProcessAlivePlatformFailsClosedWhenTasklistCannotRun: an unknown liveness must read as alive, never dead.
func TestIsProcessAlivePlatformFailsClosedWhenTasklistCannotRun(t *testing.T) {
	pid, _ := startHelperProcess(t, "exit")
	if isProcessAlivePlatform(pid) {
		t.Fatalf("harness precondition: reaped PID %d must read dead while tasklist works", pid)
	}
	t.Setenv("SystemRoot", t.TempDir())
	t.Setenv("PATH", "")
	if !isProcessAlivePlatform(pid) {
		t.Errorf("a tasklist failure is unknown liveness and must report alive (fail closed)")
	}
}
