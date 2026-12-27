package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

var (
	admittedTaskIDPattern  = regexp.MustCompile(`^[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*-T$`)
	admissionDigestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ResolveShipmentPRMode applies a recorded lease mode before workspace defaults.
func ResolveShipmentPRMode(ctx context.Context, workspace, shipment, override string) (string, string, error) {
	lease, err := lookupLease(ctx, workspace, shipment)
	if errors.Is(err, fs.ErrNotExist) {
		return ResolveLeasePRMode(workspace, nil, override)
	}
	if err != nil {
		return "", "", err
	}
	return ResolveLeasePRMode(workspace, lease, override)
}

func lookupLease(ctx context.Context, workspace, shipment string) (*Lease, error) {
	if _, err := os.Stat(filepath.Join(workspace, ".gsd", "runtime", "sessions")); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, leaseInput(SessionPersistenceFailure, "inspect session directory", err)
		}
		return nil, err
	}
	return Status(ctx, workspace, shipment)
}

// ResolveLeasePRMode preserves an existing lease mode without downgrading explicit split.
func ResolveLeasePRMode(workspace string, lease *Lease, override string) (string, string, error) {
	recorded := ""
	if lease != nil && (lease.Role == RoleShip || lease.Role == RoleStage) {
		recorded = lease.PRMode
	}
	mode, err := gates.ResolveWorkflowPRMode(workspace, "")
	if err != nil {
		return "", recorded, err
	}
	configuredSplit := mode == "split" && gates.HasConfiguredWorkflowPRMode(workspace)
	if override != "" {
		override, err = gates.ResolveWorkflowPRMode(workspace, override)
		if err != nil {
			return "", recorded, err
		}
		if recorded != "" && override != recorded {
			return "", recorded, fmt.Errorf("%s: explicit %s PR mode conflicts with recorded %s lease mode", gates.TokenWorkflowPRModeInvalid, override, recorded)
		}
		if override == "combined" && configuredSplit {
			return "", recorded, fmt.Errorf("%s: explicit combined PR mode conflicts with explicit split workflow mode", gates.TokenWorkflowPRModeInvalid)
		}
		return override, recorded, nil
	}
	if recorded == "combined" && configuredSplit {
		return "", recorded, fmt.Errorf("%s: recorded combined PR mode conflicts with explicit split workflow mode", gates.TokenWorkflowPRModeInvalid)
	}
	if recorded != "" {
		mode = recorded
	}
	return mode, recorded, nil
}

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
		if takeoverReason != "" {
			lease, err := readLease(root, shipment)
			if err != nil {
				return false, err
			}
			if err := requireStageTakeoverOwner(lease, sessionID, pid, shipmentclose.CurrentHost()); err != nil {
				return false, err
			}
		} else {
			lease, err := readLease(root, shipment)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
			if err == nil && lease.Role != RoleShip {
				return false, leaseInput(SessionMismatch, "Ship intake requires a Ship-owned lease", nil)
			}
		}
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

func readPendingTaskAdmission(root *os.Root, shipment string) (*pendingTaskAdmission, error) {
	raw, err := readRootFile(root, taskAdmissionPendingLeaf(shipment), maxLeaseBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pending pendingTaskAdmission
	if err := json.Unmarshal(raw, &pending); err != nil {
		return nil, err
	}
	return &pending, nil
}

func requireStageTakeoverOwner(lease *Lease, sessionID string, pid int, host string) error {
	if lease.Role != RoleStage || lease.Status != StatusActive || lease.Phase != PhaseExecuting {
		return leaseInput(SessionMismatch, "Stage lease must be active and executing for Ship takeover", nil)
	}
	if lease.SessionID != sessionID || lease.PID != pid || !strings.EqualFold(lease.Host, host) {
		return leaseInput(SessionMismatch, "takeover approval requires the exact Stage lease owner", nil)
	}
	return nil
}

func requireShipTakeoverLease(lease *Lease) error {
	if lease.Role != RoleShip || lease.Status != StatusActive || lease.Phase != PhaseExecuting {
		return leaseInput(SessionMismatch, "takeover admission requires an active and executing Ship lease", nil)
	}
	return nil
}

func requirePendingTakeover(pending *pendingTaskAdmission, lease *Lease, base string) error {
	if pending == nil || strings.TrimSpace(pending.TakeoverReason) == "" || strings.TrimSpace(pending.TakeoverAtUTC) == "" {
		return errors.New("takeover approval is required")
	}
	if pending.ShipmentID != lease.ShipmentID || pending.SessionID != lease.SessionID || pending.PID != lease.PID ||
		!strings.EqualFold(pending.Host, lease.Host) || pending.BaseSHA != base {
		return errors.New("pending takeover approval does not match the lease owner or base")
	}
	return nil
}

// RecoverTaskAdmission finalizes only a matching pending intake for an existing queued lease.
func RecoverTaskAdmission(ctx context.Context, workspace, shipment, sessionID string, pid int) (bool, error) {
	return withSessionRoot(ctx, workspace, func(root *os.Root, _ string) (bool, error) {
		pending, err := readPendingTaskAdmission(root, shipment)
		if err != nil {
			return false, err
		}
		if pending == nil {
			return false, nil
		}
		lease, err := verifiedLease(root, shipment, sessionID)
		if err != nil {
			return false, err
		}
		if err := requireShipTakeoverLease(lease); err != nil {
			return false, err
		}
		if lease.PID != pid || !strings.EqualFold(lease.Host, shipmentclose.CurrentHost()) || !pendingMatchesLease(*pending, lease) {
			return false, errors.New("pending intake does not match the existing lease owner or base")
		}
		if err := writeTaskAdmissionWithApproval(root, lease, pending.Admitted, pending.Historical, false, "", pending.TakeoverReason, pending.TakeoverAtUTC, true); err != nil {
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
		if lease.Role != RoleShip {
			return false, leaseInput(SessionMismatch, "Ship intake requires a Ship-owned lease", nil)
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
		if lease.Role != RoleShip {
			return false, leaseInput(SessionMismatch, "Ship migration requires a Ship-owned lease", nil)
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
		if err := requireShipTakeoverLease(lease); err != nil {
			return false, err
		}
		prior, err := readTaskAdmission(root, taskAdmissionLeaf(shipment))
		if err != nil {
			return false, err
		}
		if prior != nil && prior.TakeoverReason != "" {
			if prior.TakeoverReason != reason || !matchesTaskAdmissionIdentity(prior, lease) {
				return false, errors.New("takeover approval does not match the recorded intake")
			}
			if err := root.Remove(taskAdmissionPendingLeaf(shipment)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return false, err
			}
			return true, nil
		}
		pending, err := readPendingTaskAdmission(root, shipment)
		if err != nil {
			return false, err
		}
		if err := requirePendingTakeover(pending, lease, lease.BaseSHA); err != nil {
			return false, err
		}
		if pending.TakeoverReason != reason {
			return false, errors.New("takeover approval does not match the pending intake")
		}
		if !slices.Equal(admitted, pending.Admitted) || !maps.Equal(historical, pending.Historical) {
			return false, errors.New("takeover intake does not match the pending approval")
		}
		return true, writeTaskAdmissionWithApproval(root, lease, pending.Admitted, pending.Historical, false, "", reason, pending.TakeoverAtUTC, true)
	})
	return err
}

func writeTaskAdmission(root *os.Root, lease *Lease, admitted []string, historical map[string]string, merge bool, reason string) error {
	return writeTaskAdmissionWithApproval(root, lease, admitted, historical, merge, reason, "", "", true)
}

func writeTaskAdmissionWithApproval(root *os.Root, lease *Lease, admitted []string, historical map[string]string, merge bool, reason, takeoverReason, takeoverAt string, clearPending bool) error {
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
	if clearPending {
		if err := root.Remove(taskAdmissionPendingLeaf(shipment)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func commitStageTakeover(root *os.Root, lease *Lease, base string) error {
	pending, err := readPendingTaskAdmission(root, lease.ShipmentID)
	if err != nil {
		return err
	}
	if err := requirePendingTakeover(pending, lease, base); err != nil {
		return err
	}
	leaf := taskAdmissionLeaf(lease.ShipmentID)
	prior, err := readRootFile(root, leaf, maxLeaseBytes)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := writeTaskAdmissionWithApproval(root, lease, pending.Admitted, pending.Historical, false, "", pending.TakeoverReason, pending.TakeoverAtUTC, false); err != nil {
		return fmt.Errorf("write takeover intake snapshot: %w", err)
	}
	if err := writeLease(root, lease); err != nil {
		var rollbackErr error
		if prior != nil {
			rollbackErr = writeRootedFile(root, leaf, prior, 0o600)
		} else {
			rollbackErr = root.Remove(leaf)
			if errors.Is(rollbackErr, fs.ErrNotExist) {
				rollbackErr = nil
			}
		}
		if rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("restore takeover intake snapshot: %w", rollbackErr))
		}
		return err
	}
	if err := root.Remove(taskAdmissionPendingLeaf(lease.ShipmentID)); err != nil && !errors.Is(err, fs.ErrNotExist) {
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
	lease, err := lookupLease(ctx, workspace, shipment)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if lease.Role != RoleShip {
		return "", false, leaseInput(SessionMismatch, "Ship execution requires a Ship-owned lease", nil)
	}
	if lease.Status != StatusActive {
		return "", false, nil
	}
	_, err = ReadTaskAdmission(ctx, workspace, shipment, lease.SessionID)
	return lease.SessionID, true, err
}

// ClosedSplitShipLease resolves an already-released split Ship lease for legacy retries.
func ClosedSplitShipLease(ctx context.Context, workspace, shipment, sessionID, merge string) (*Lease, bool, error) {
	lease, err := lookupLease(ctx, workspace, shipment)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if lease.Status != StatusClosed || lease.PRMode != "split" {
		return nil, false, nil
	}
	if lease.Role != RoleShip {
		return nil, false, leaseInput(SessionMismatch, "Ship closure requires a Ship-owned lease", nil)
	}
	if sessionID != "" && lease.SessionID != sessionID {
		return nil, false, leaseInput(SessionMismatch, "closed split Ship lease is owned by another session", nil)
	}
	if !sha40Pattern.MatchString(lease.MergeSHA) || merge != "" && !strings.EqualFold(lease.MergeSHA, merge) {
		return nil, false, leaseInput(SessionMismatch, "closed split Ship lease does not match the recorded merge proof", nil)
	}
	return lease, true, nil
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
