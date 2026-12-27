package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/session"
)

func TestVerifyWorkflowSessionChecksExistingShipLeaseWithoutEnforcement(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Acquire(t.Context(), root, session.AcquireOptions{ShipmentID: "9-S", SessionID: "recorded", Role: session.RoleShip, PID: os.Getpid()}); err != nil {
		t.Fatal(err)
	}
	if err := verifyWorkflowSession(t.Context(), root, "9-S", "recorded"); err == nil || !strings.Contains(err.Error(), "intake admission snapshot") {
		t.Fatalf("existing Ship lease bypassed admission: %v", err)
	}
}
