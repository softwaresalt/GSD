package session

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecordedShipAdmissionIgnoresOnlyClosedShipLeases(t *testing.T) {
	ws := sessionWorkspace(t)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "recorded", Role: RoleShip, PID: os.Getpid()})
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordTaskAdmission(context.Background(), ws, "242-S", "recorded", []string{"242.001-T"}, nil, false); err != nil {
		t.Fatal(err)
	}
	if id, found, err := RecordedShipAdmission(context.Background(), ws, "242-S"); err != nil || !found || id != "recorded" {
		t.Fatalf("active Ship lease: %q %t %v", id, found, err)
	}
	lease.Status, lease.ClosedAtUTC = StatusClosed, "2026-12-01T00:00:00Z"
	_, err = withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
		return true, writeLease(root, lease)
	})
	if err != nil {
		t.Fatal(err)
	}
	if id, found, err := RecordedShipAdmission(context.Background(), ws, "242-S"); err != nil || found || id != "" {
		t.Fatalf("closed Ship lease: %q %t %v", id, found, err)
	}
	if _, err := ReadTaskAdmission(context.Background(), ws, "242-S", "recorded"); err == nil || !errors.Is(err, SessionMismatch) {
		t.Fatalf("closed lease bypassed strict admission: %v", err)
	}
	if err := os.Remove(filepath.Join(ws, ".gsd", "runtime", "sessions", "242-S.json")); err != nil {
		t.Fatal(err)
	}
	if _, found, err := RecordedShipAdmission(context.Background(), ws, "242-S"); err != nil || found {
		t.Fatalf("missing Ship lease: %t %v", found, err)
	}
}

func TestStageLeaseCannotPublishShipAdmission(t *testing.T) {
	ws := sessionWorkspace(t)
	base := strings.Repeat("a", 40)
	lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "stage", Role: RoleStage, PRMode: "split", PID: os.Getpid(), BaseSHA: base})
	if err != nil {
		t.Fatal(err)
	}
	for _, operation := range []struct {
		name string
		run  func() error
	}{
		{"record", func() error {
			return RecordTaskAdmission(context.Background(), ws, "242-S", "stage", []string{"242.001-T"}, nil, false)
		}},
		{"migration", func() error {
			return RecordTaskAdmissionMigration(context.Background(), ws, "242-S", "stage", []string{"242.001-T"}, "approved")
		}},
		{"begin", func() error {
			return BeginTaskAdmission(context.Background(), ws, "242-S", "stage", os.Getpid(), base, []string{"242.001-T"}, nil)
		}},
	} {
		if err := operation.run(); err == nil || !errors.Is(err, SessionMismatch) {
			t.Fatalf("%s published Stage admission: %v", operation.name, err)
		}
	}
	if _, found, err := RecordedShipAdmission(context.Background(), ws, "242-S"); err == nil || !errors.Is(err, SessionMismatch) || found {
		t.Fatalf("active Stage lease treated as no lease: %t %v", found, err)
	}
	lease.Status, lease.ClosedAtUTC, lease.MergeSHA = StatusClosed, "2026-12-01T00:00:00Z", base
	_, err = withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
		return true, writeLease(root, lease)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := ClosedSplitShipLease(context.Background(), ws, "242-S", "stage", base); err == nil || !errors.Is(err, SessionMismatch) || found {
		t.Fatalf("closed Stage lease authorized split retry: %t %v", found, err)
	}
}

func TestTakeoverRecoveryRejectsCallerDataThatDiffersFromApproval(t *testing.T) {
	ws := sessionWorkspace(t)
	base := strings.Repeat("a", 40)
	if _, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "recorded", Role: RoleShip, PID: os.Getpid(), BaseSHA: base}); err != nil {
		t.Fatal(err)
	}
	_, err := withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
		pending := pendingTaskAdmission{ShipmentID: "242-S", SessionID: "recorded", PID: os.Getpid(), Host: "ignored", BaseSHA: base,
			Admitted: []string{"242.001-T"}, Historical: map[string]string{}, TakeoverReason: "approved", TakeoverAtUTC: "2026-12-01T00:00:00Z"}
		lease, err := readLease(root, "242-S")
		if err != nil {
			return false, err
		}
		pending.Host = lease.Host
		raw, err := json.Marshal(pending)
		if err != nil {
			return false, err
		}
		return true, writeRootedFile(root, taskAdmissionPendingLeaf("242-S"), raw, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := RecordTaskAdmissionTakeover(context.Background(), ws, "242-S", "recorded", []string{"242.002-T"}, nil, "approved"); err == nil || !strings.Contains(err.Error(), "pending approval") {
		t.Fatalf("caller substituted unapproved tasks: %v", err)
	}
}

func TestTakeoverApprovalRequiresExecutingStageOwnerAndAtomicPublication(t *testing.T) {
	for _, tc := range []string{"bare acquire", "closed pending", "in-branch pending", "recover Stage", "record Stage", "snapshot failure", "atomic success"} {
		t.Run(tc, func(t *testing.T) {
			ws := sessionWorkspace(t)
			base := strings.Repeat("a", 40)
			anchor := ""
			if tc == "atomic success" {
				anchor = strings.Repeat("b", 40)
			}
			lease, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "recorded", Role: RoleStage, PID: os.Getpid(), BaseSHA: base, AnchorSHA: anchor})
			if err != nil {
				t.Fatal(err)
			}
			if tc == "bare acquire" {
				_, err := Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "recorded", Role: RoleShip, PID: os.Getpid(), BaseSHA: base, AllowStageTransition: true})
				if err == nil || !strings.Contains(err.Error(), "takeover approval") {
					t.Fatalf("bare takeover: %v", err)
				}
			}
			if tc == "closed pending" || tc == "in-branch pending" {
				lease.Phase = PhaseInBranchClosed
				if tc == "closed pending" {
					lease.Status = StatusClosed
				}
				_, err := withSessionRoot(context.Background(), ws, func(root *os.Root, _ string) (bool, error) {
					return true, writeLease(root, lease)
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			if tc == "snapshot failure" {
				if err := os.Mkdir(filepath.Join(ws, ".gsd", "runtime", "sessions", "242-S.admission"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			err = BeginTaskAdmissionTakeover(context.Background(), ws, "242-S", "recorded", os.Getpid(), base, []string{"242.001-T"}, nil, "approved")
			if tc == "closed pending" || tc == "in-branch pending" {
				if err == nil || !errors.Is(err, SessionMismatch) {
					t.Fatalf("finalized Stage accepted pending approval: %v", err)
				}
				if _, statErr := os.Stat(filepath.Join(ws, ".gsd", "runtime", "sessions", "242-S.admission-pending")); !os.IsNotExist(statErr) {
					t.Fatalf("refused approval persisted: %v", statErr)
				}
				return
			}
			if tc == "bare acquire" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch tc {
			case "recover Stage":
				_, err = RecoverTaskAdmission(context.Background(), ws, "242-S", "recorded", os.Getpid())
			case "record Stage":
				err = RecordTaskAdmissionTakeover(context.Background(), ws, "242-S", "recorded", []string{"242.001-T"}, nil, "approved")
			default:
				_, err = Acquire(context.Background(), ws, AcquireOptions{ShipmentID: "242-S", SessionID: "recorded", Role: RoleShip, PID: os.Getpid(), BaseSHA: base, AllowStageTransition: true})
			}
			if tc == "recover Stage" || tc == "record Stage" || tc == "snapshot failure" {
				if err == nil || tc == "snapshot failure" && !strings.Contains(err.Error(), "snapshot") && !strings.Contains(err.Error(), "regular") {
					t.Fatalf("invalid takeover: %v", err)
				}
				after, statusErr := Status(context.Background(), ws, "242-S")
				if statusErr != nil || after.Role != RoleStage || after.Phase != PhaseExecuting {
					t.Fatalf("invalid takeover changed lease: %+v %v", after, statusErr)
				}
				if tc != "snapshot failure" {
					if _, err := os.Stat(filepath.Join(ws, ".gsd", "runtime", "sessions", "242-S.admission")); !os.IsNotExist(err) {
						t.Fatalf("Stage published takeover evidence: %v", err)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			after, err := Status(context.Background(), ws, "242-S")
			if err != nil || after.Role != RoleShip || after.AnchorSHA != anchor {
				t.Fatalf("takeover lost recorded provenance: %+v %v", after, err)
			}
			snapshot, err := ReadTaskAdmission(context.Background(), ws, "242-S", "recorded")
			if err != nil || snapshot == nil || snapshot.TakeoverReason != "approved" || len(snapshot.AdmittedTaskIDs) != 1 {
				t.Fatalf("atomic takeover snapshot: %+v %v", snapshot, err)
			}
			if err := RecordTaskAdmissionTakeover(context.Background(), ws, "242-S", "recorded", []string{"242.001-T"}, nil, "approved"); err != nil {
				t.Fatalf("idempotent takeover: %v", err)
			}
		})
	}
}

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

func TestPendingTaskAdmissionMatchesOriginalAttemptAfterResume(t *testing.T) {
	pending := pendingTaskAdmission{ShipmentID: "242-S", SessionID: "old", PID: 12, Host: "old-host", BaseSHA: "base"}
	lease := &Lease{ShipmentID: "242-S", SessionID: "new", PID: 34, Host: "new-host", BaseSHA: "base", Attempt: 2,
		History: []AttemptRecord{{Attempt: 1, SessionID: "old", PID: 12, Host: "old-host"}}}
	if !pendingMatchesLease(pending, lease) {
		t.Fatal("authorized resumed owner lost original pending intake")
	}
	pending.SessionID, pending.PID, pending.Host = "new", 34, "new-host"
	if !pendingMatchesLease(pending, lease) {
		t.Fatal("pending intake from current resumed owner was rejected")
	}
	pending.SessionID, pending.PID, pending.Host = "old", 12, "old-host"
	lease.History[0].PID = 13
	if pendingMatchesLease(pending, lease) {
		t.Fatal("unrelated original owner matched pending intake")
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
