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
		leaf := taskAdmissionLeaf(shipment)
		prior, err := readTaskAdmission(root, leaf)
		if err != nil {
			return false, err
		}
		if prior != nil && (prior.ShipmentID != shipment || !matchesTaskAdmissionIdentity(prior, lease)) {
			return false, errors.New("task admission snapshot does not match the shipment lease")
		}
		if prior != nil && !merge {
			return true, nil
		}
		current := &TaskAdmission{SchemaVersion: "1.0.0", ShipmentID: shipment, IntakeIdentity: taskAdmissionIdentity(lease), BaseSHA: lease.BaseSHA,
			AdmittedTaskIDs: []string{}, HistoricalTaskDigests: map[string]string{}}
		if prior != nil {
			current.AdmittedTaskIDs = append(current.AdmittedTaskIDs, prior.AdmittedTaskIDs...)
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
		raw, err := json.Marshal(current)
		if err != nil {
			return false, err
		}
		return true, writeRootedFile(root, leaf, append(raw, '\n'), 0o600)
	})
	return err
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
