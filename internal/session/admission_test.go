package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPendingTaskAdmissionRecoversAfterLeaseAcquisition(t *testing.T) {
	ws := sessionWorkspace(t)
	if err := BeginTaskAdmission(context.Background(), ws, "242-S", "attempt-one", os.Getpid(), strings.Repeat("a", 40), []string{"242.001-T"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid(), BaseSHA: strings.Repeat("a", 40)}); err != nil {
		t.Fatal(err)
	}
	recovered, err := RecoverTaskAdmission(context.Background(), ws, "242-S", "attempt-one", os.Getpid())
	if err != nil || !recovered {
		t.Fatalf("recovery: %t %v", recovered, err)
	}
	snapshot, err := ReadTaskAdmission(context.Background(), ws, "242-S", "attempt-one")
	if err != nil || snapshot == nil || len(snapshot.AdmittedTaskIDs) != 1 {
		t.Fatalf("snapshot: %+v %v", snapshot, err)
	}
}

func TestTaskAdmissionSurvivesClosureBaseChange(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid(), BaseSHA: strings.Repeat("a", 40)})
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordTaskAdmission(context.Background(), ws, lease.ShipmentID, lease.SessionID, []string{"242.001-T"}, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := MarkInBranchClosed(context.Background(), ws, MarkInBranchClosedOptions{ShipmentID: "242-S", SessionID: "attempt-one", AnchorSHA: strings.Repeat("b", 40), BaseSHA: strings.Repeat("c", 40)}); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadTaskAdmission(context.Background(), ws, "242-S", "attempt-one"); err != nil {
		t.Fatalf("closure base invalidated intake: %v", err)
	}
}

func TestTaskAdmissionSidecarIsRollbackSafeAndMergesQueuedRetries(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid(), BaseSHA: strings.Repeat("a", 40)})
	if err != nil {
		t.Fatal(err)
	}
	old := map[string]string{"242.002-T": strings.Repeat("b", 64)}
	if err := RecordTaskAdmission(context.Background(), ws, lease.ShipmentID, lease.SessionID, []string{"242.001-T"}, old, false); err != nil {
		t.Fatal(err)
	}
	if err := RecordTaskAdmission(context.Background(), ws, lease.ShipmentID, lease.SessionID, []string{"242.002-T", "242.003-T"}, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := RecordTaskAdmission(context.Background(), ws, lease.ShipmentID, lease.SessionID, []string{"242.004-T"}, nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "attempt-one", Role: RoleShip, PID: os.Getpid()}); err != nil {
		t.Fatalf("lease enumeration rejected sidecar: %v", err)
	}
	snapshot, err := ReadTaskAdmission(context.Background(), ws, lease.ShipmentID, lease.SessionID)
	if err != nil || snapshot == nil || len(snapshot.AdmittedTaskIDs) != 3 || len(snapshot.HistoricalTaskDigests) != 0 {
		t.Fatalf("merged snapshot: %+v %v", snapshot, err)
	}
	leaseRaw, err := os.ReadFile(filepath.Join(ws, ".gsd", "runtime", "sessions", "242-S.json"))
	if err != nil {
		t.Fatal(err)
	}
	var oldReader map[string]any
	if err := json.Unmarshal(leaseRaw, &oldReader); err != nil || oldReader["admitted_task_ids"] != nil {
		t.Fatalf("lease is not rollback-compatible: %s %v", leaseRaw, err)
	}
	entries, err := os.ReadDir(filepath.Join(ws, ".gsd", "runtime", "sessions"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "admission") && strings.HasSuffix(entry.Name(), ".json") {
			t.Fatalf("old lease enumeration would read admission sidecar %s", entry.Name())
		}
	}
}
