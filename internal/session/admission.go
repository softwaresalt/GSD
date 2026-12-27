package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

var (
	admittedTaskIDPattern  = regexp.MustCompile(`^[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*-T$`)
	admissionDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// TaskAdmission is the rollback-compatible intake snapshot stored separately from leases.
type TaskAdmission struct {
	SchemaVersion         string            `json:"schema_version"`
	ShipmentID            string            `json:"shipment_id"`
	IntakeIdentity        string            `json:"intake_identity,omitempty"`
	BaseSHA               string            `json:"base_sha,omitempty"`
	AdmittedTaskIDs       []string          `json:"admitted_task_ids"`
	HistoricalTaskDigests map[string]string `json:"historical_task_digests"`
	MigrationReason       string            `json:"migration_reason,omitempty"`
	MigrationAtUTC        string            `json:"migration_at_utc,omitempty"`
	TakeoverReason        string            `json:"takeover_reason,omitempty"`
	TakeoverAtUTC         string            `json:"takeover_at_utc,omitempty"`
}

type pendingTaskAdmission struct {
	ShipmentID     string            `json:"shipment_id"`
	SessionID      string            `json:"session_id"`
	PID            int               `json:"pid"`
	Host           string            `json:"host"`
	BaseSHA        string            `json:"base_sha"`
	Admitted       []string          `json:"admitted_task_ids"`
	Historical     map[string]string `json:"historical_task_digests"`
	TakeoverReason string            `json:"takeover_reason,omitempty"`
	TakeoverAtUTC  string            `json:"takeover_at_utc,omitempty"`
}

// BeginTaskAdmission persists recoverable intake evidence before a new lease is acquired.
func BeginTaskAdmission(ctx context.Context, workspace, shipment, sessionID string, pid int, base string, admitted []string, historical map[string]string) error {
	return beginTaskAdmission(ctx, workspace, shipment, sessionID, pid, base, admitted, historical, "", "")
}

// BeginTaskAdmissionTakeover persists takeover approval with the pending intake evidence.
func BeginTaskAdmissionTakeover(ctx context.Context, workspace, shipment, sessionID string, pid int, base string, admitted []string, historical map[string]string, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("takeover operator reason is required")
	}
	return beginTaskAdmission(ctx, workspace, shipment, sessionID, pid, base, admitted, historical, reason, utcNow())
}

func beginTaskAdmission(ctx context.Context, workspace, shipment, sessionID string, pid int, base string, admitted []string, historical map[string]string, takeoverReason, takeoverAt string) error {
	if err := validateTaskAdmission(admitted, historical); err != nil {
		return err
	}
	_, err := withSessionRoot(ctx, workspace, func(root *os.Root, _ string) (bool, error) {
		pending := pendingTaskAdmission{ShipmentID: shipment, SessionID: sessionID, PID: pid, Host: shipmentclose.CurrentHost(), BaseSHA: base,
			Admitted: append([]string{}, admitted...), Historical: map[string]string{}, TakeoverReason: takeoverReason, TakeoverAtUTC: takeoverAt}
		for id, digest := range historical {
			pending.Historical[id] = digest
		}
		raw, err := json.Marshal(pending)
		if err != nil {
			return false, err
		}
		return true, writeRootedFile(root, taskAdmissionPendingLeaf(shipment), append(raw, '\n'), 0o600)
	})
	return err
}

// RecoverTaskAdmission finalizes only a matching pending intake for an existing queued lease.
func RecoverTaskAdmission(ctx context.Context, workspace, shipment, sessionID string, pid int) (bool, error) {
	return withSessionRoot(ctx, workspace, func(root *os.Root, _ string) (bool, error) {
		raw, err := readRootFile(root, taskAdmissionPendingLeaf(shipment), maxLeaseBytes)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		var pending pendingTaskAdmission
		if err := json.Unmarshal(raw, &pending); err != nil {
			return false, err
		}
		lease, err := verifiedLease(root, shipment, sessionID)
		if err != nil {
			return false, err
		}
		if lease.PID != pid || !strings.EqualFold(lease.Host, shipmentclose.CurrentHost()) || !pendingMatchesLease(pending, lease) {
			return false, errors.New("pending intake does not match the existing lease owner or base")
		}
		if err := writeTaskAdmissionWithApproval(root, lease, pending.Admitted, pending.Historical, false, "", pending.TakeoverReason, pending.TakeoverAtUTC); err != nil {
			return false, err
		}
		return true, nil
	})
}

func pendingMatchesLease(pending pendingTaskAdmission, lease *Lease) bool {
	if pending.ShipmentID != lease.ShipmentID || pending.BaseSHA != lease.BaseSHA {
		return false
	}
	if lease.Attempt == 1 {
		return pending.SessionID == lease.SessionID && pending.PID == lease.PID && strings.EqualFold(pending.Host, lease.Host)
	}
	if pending.SessionID == lease.SessionID && pending.PID == lease.PID && strings.EqualFold(pending.Host, lease.Host) {
		return true
	}
	for _, attempt := range lease.History {
		if pending.SessionID == attempt.SessionID && pending.PID == attempt.PID && strings.EqualFold(pending.Host, attempt.Host) {
			return true
		}
	}
	return false
}

// RecordTaskAdmission stores intake state, merging queued retries without replacing an active snapshot.
func RecordTaskAdmission(ctx context.Context, workspace, shipment, sessionID string, admitted []string, historical map[string]string, merge bool) error {
	if err := validateTaskAdmission(admitted, historical); err != nil {
		return err
	}
	_, err := withSessionRoot(ctx, workspace, func(root *os.Root, _ string) (bool, error) {
		lease, err := verifiedLease(root, shipment, sessionID)
		if err != nil {
			return false, err
		}
		return true, writeTaskAdmission(root, lease, admitted, historical, merge, "")
	})
	return err
}

// RecordTaskAdmissionMigration records the operator-approved strict migration.
func RecordTaskAdmissionMigration(ctx context.Context, workspace, shipment, sessionID string, admitted []string, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("migration operator reason is required")
	}
	_, err := withSessionRoot(ctx, workspace, func(root *os.Root, _ string) (bool, error) {
		lease, err := verifiedLease(root, shipment, sessionID)
		if err != nil {
			return false, err
		}
		return true, writeTaskAdmission(root, lease, admitted, nil, false, reason)
	})
	return err
}

// RecordTaskAdmissionTakeover records the operator-approved Stage-to-Ship transition.
func RecordTaskAdmissionTakeover(ctx context.Context, workspace, shipment, sessionID string, admitted []string, historical map[string]string, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("takeover operator reason is required")
	}
	_, err := withSessionRoot(ctx, workspace, func(root *os.Root, _ string) (bool, error) {
		lease, err := verifiedLease(root, shipment, sessionID)
		if err != nil {
			return false, err
		}
		return true, writeTaskAdmissionWithApproval(root, lease, admitted, historical, false, "", reason, utcNow())
	})
	return err
}

func writeTaskAdmission(root *os.Root, lease *Lease, admitted []string, historical map[string]string, merge bool, reason string) error {
	return writeTaskAdmissionWithApproval(root, lease, admitted, historical, merge, reason, "", "")
}

func writeTaskAdmissionWithApproval(root *os.Root, lease *Lease, admitted []string, historical map[string]string, merge bool, reason, takeoverReason, takeoverAt string) error {
	shipment := lease.ShipmentID
	leaf := taskAdmissionLeaf(shipment)
	prior, err := readTaskAdmission(root, leaf)
	if err != nil {
		return err
	}
	if prior != nil && (prior.ShipmentID != shipment || !matchesTaskAdmissionIdentity(prior, lease)) {
		return errors.New("task admission snapshot does not match the shipment lease")
	}
	if prior != nil && !merge && takeoverReason == "" {
		return nil
	}
	current := &TaskAdmission{SchemaVersion: "1.0.0", ShipmentID: shipment, IntakeIdentity: taskAdmissionIdentity(lease), BaseSHA: lease.BaseSHA,
		AdmittedTaskIDs: []string{}, HistoricalTaskDigests: map[string]string{}}
	if prior != nil {
		current.AdmittedTaskIDs = append(current.AdmittedTaskIDs, prior.AdmittedTaskIDs...)
		current.MigrationReason, current.MigrationAtUTC = prior.MigrationReason, prior.MigrationAtUTC
		current.TakeoverReason, current.TakeoverAtUTC = prior.TakeoverReason, prior.TakeoverAtUTC
		for id, digest := range prior.HistoricalTaskDigests {
			current.HistoricalTaskDigests[id] = digest
		}
	}
	current.AdmittedTaskIDs = append(current.AdmittedTaskIDs, admitted...)
	for id, digest := range historical {
		if _, exists := current.HistoricalTaskDigests[id]; !exists {
			current.HistoricalTaskDigests[id] = digest
		}
	}
	slices.Sort(current.AdmittedTaskIDs)
	current.AdmittedTaskIDs = slices.Compact(current.AdmittedTaskIDs)
	for _, id := range current.AdmittedTaskIDs {
		delete(current.HistoricalTaskDigests, id)
	}
	if reason != "" {
		current.MigrationReason, current.MigrationAtUTC = reason, utcNow()
	}
	if takeoverReason != "" {
		current.TakeoverReason, current.TakeoverAtUTC = takeoverReason, takeoverAt
	}
	raw, err := json.Marshal(current)
	if err != nil {
		return err
	}
	if err := writeRootedFile(root, leaf, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	if err := root.Remove(taskAdmissionPendingLeaf(shipment)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ReadTaskAdmission returns nil when the verified lease has no intake snapshot.
func ReadTaskAdmission(ctx context.Context, workspace, shipment, sessionID string) (*TaskAdmission, error) {
	return withSessionRootRead(ctx, workspace, func(root *os.Root) (*TaskAdmission, error) {
		lease, err := verifiedLease(root, shipment, sessionID)
		if err != nil {
			return nil, err
		}
		snapshot, err := readTaskAdmission(root, taskAdmissionLeaf(shipment))
		if err != nil {
			return nil, err
		}
		if snapshot != nil && (snapshot.ShipmentID != shipment || !matchesTaskAdmissionIdentity(snapshot, lease)) {
			return nil, errors.New("task admission snapshot does not match the shipment lease")
		}
		return snapshot, nil
	})
}

// VerifyShip requires a Ship-owned lease with an intake admission snapshot.
func VerifyShip(ctx context.Context, workspace, shipment, sessionID string) (*Lease, error) {
	lease, err := Verify(ctx, workspace, VerifyOptions{ShipmentID: shipment, SessionID: sessionID})
	if err != nil {
		return nil, err
	}
	if lease.Role != RoleShip {
		return nil, leaseInput(SessionMismatch, "Ship execution requires a Ship-owned lease", nil)
	}
	snapshot, err := ReadTaskAdmission(ctx, workspace, shipment, sessionID)
	if err != nil {
		return nil, err
	}
	if snapshot == nil {
		return nil, leaseInput(SessionMismatch, "Ship execution requires an intake admission snapshot", nil)
	}
	return lease, nil
}

func taskAdmissionIdentity(lease *Lease) string {
	if len(lease.History) > 0 && lease.History[0].StartedAtUTC != "" {
		return lease.History[0].StartedAtUTC
	}
	return lease.StartedAtUTC
}

func matchesTaskAdmissionIdentity(snapshot *TaskAdmission, lease *Lease) bool {
	if snapshot.IntakeIdentity != "" {
		return snapshot.IntakeIdentity == taskAdmissionIdentity(lease)
	}
	return snapshot.BaseSHA == lease.BaseSHA
}

func taskAdmissionLeaf(shipment string) string { return shipment + ".admission" }

func taskAdmissionPendingLeaf(shipment string) string { return shipment + ".admission-pending" }

// RecordedShipAdmission reports an active Ship lease, including one missing its snapshot.
func RecordedShipAdmission(ctx context.Context, workspace, shipment string) (string, bool, error) {
	lease, err := Status(ctx, workspace, shipment)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if lease.Role != RoleShip || lease.Status != StatusActive {
		return "", false, nil
	}
	_, err = ReadTaskAdmission(ctx, workspace, shipment, lease.SessionID)
	return lease.SessionID, true, err
}

func readTaskAdmission(root *os.Root, leaf string) (*TaskAdmission, error) {
	raw, err := readRootFile(root, leaf, maxLeaseBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) > maxLeaseBytes {
		return nil, errors.New("task admission snapshot exceeds size bound")
	}
	var snapshot TaskAdmission
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&snapshot); err != nil {
		return nil, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("task admission snapshot has trailing data")
	}
	if snapshot.SchemaVersion != "1.0.0" || snapshot.AdmittedTaskIDs == nil || snapshot.HistoricalTaskDigests == nil {
		return nil, errors.New("invalid task admission snapshot schema")
	}
	if err := validateTaskAdmission(snapshot.AdmittedTaskIDs, snapshot.HistoricalTaskDigests); err != nil {
		return nil, err
	}
	return &snapshot, nil
}

func validateTaskAdmission(admitted []string, historical map[string]string) error {
	seen := map[string]bool{}
	for _, id := range admitted {
		if !admittedTaskIDPattern.MatchString(id) || seen[id] {
			return fmt.Errorf("invalid or duplicate admitted task %q", id)
		}
		seen[id] = true
	}
	for id, digest := range historical {
		if !admittedTaskIDPattern.MatchString(id) || !admissionDigestPattern.MatchString(digest) {
			return fmt.Errorf("invalid historical task admission %q", id)
		}
	}
	return nil
}
