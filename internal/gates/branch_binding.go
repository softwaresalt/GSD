package gates

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/ops"
)

// branchBindingVersion is the only supported schema version of a binding record.
const branchBindingVersion = 1

// maxBranchBindingBytes bounds the binding record so a hostile file cannot exhaust memory.
const maxBranchBindingBytes = 4096

// BindOutcome reports what BindShipmentBranch did.
type BindOutcome string

const (
	// BindCreated means a new binding record was written.
	BindCreated BindOutcome = "created"
	// BindUnchanged means an identical binding record already existed.
	BindUnchanged BindOutcome = "unchanged"
	// BindBacklogitContract means Backlogit's own implementation_branch field already names the branch.
	BindBacklogitContract BindOutcome = "backlogit_contract"
)

type shipmentBranchBinding struct {
	Version    int    `json:"version"`
	ShipmentID string `json:"shipment_id"`
	Branch     string `json:"branch"`
}

// ShipmentBranchBindingPath is the GSD-owned binding record for a shipment. It lives under the
// ignored .gsd/gates root, so binding never dirties the worktree or touches Backlogit state.
func ShipmentBranchBindingPath(workspace, shipmentID string) string {
	return filepath.Join(workspace, ".gsd", "gates", "shipment-branch", shipmentID+".json")
}

// BranchResolutionToken classifies a ResolveExpectedBranches error as its gate token.
func BranchResolutionToken(err error) string {
	switch msg := err.Error(); {
	case strings.Contains(msg, TokenBranchContainsBacklogID):
		return TokenBranchContainsBacklogID
	case strings.Contains(msg, TokenBranchBindingConflict):
		return TokenBranchBindingConflict
	default:
		return TokenImplementationBranchMalformed
	}
}

// loadShipmentBranchBinding returns the branch recorded for shipmentID, nil when no record exists.
// A record that is a link, escapes the workspace, or fails strict parsing is an error.
func loadShipmentBranchBinding(workspace, shipmentID string) (*string, error) {
	path := ShipmentBranchBindingPath(workspace, shipmentID)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Size() > maxBranchBindingBytes {
		return nil, errors.New("binding record is too large")
	}
	raw, err := containedRegularFile(workspace, path)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var rec shipmentBranchBinding
	if err := dec.Decode(&rec); err != nil {
		return nil, fmt.Errorf("binding record is not valid: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("binding record has trailing content")
	}
	if rec.Version != branchBindingVersion {
		return nil, fmt.Errorf("binding record version %d is unsupported", rec.Version)
	}
	if rec.ShipmentID != shipmentID {
		return nil, errors.New("binding record belongs to a different shipment")
	}
	if rec.Branch == "" {
		return nil, errors.New("binding record names no branch")
	}
	return &rec.Branch, nil
}

// BindShipmentBranch records the implementation branch for an existing shipment in GSD-owned
// state, so workflows that cannot set Backlogit's custom_fields.implementation_branch still get
// an explicit contract. It never edits Backlogit-managed files, never rebinds to a different
// branch, and rejects names that fail the semantic branch rules.
func BindShipmentBranch(workspace, shipmentID, branch string) (BindOutcome, error) {
	state, found, err := LoadShipmentBranchState(workspace, shipmentID)
	if err != nil {
		return "", fmt.Errorf("%s: %w", TokenShipmentRecordUnreadable, err)
	}
	if !found {
		return "", fmt.Errorf("%s: no shipment record could be resolved for the supplied shipment", TokenShipmentNotFound)
	}
	if state.RawImplementationSet {
		return "", fmt.Errorf("%s: implementation_branch is present but not a string", TokenImplementationBranchMalformed)
	}
	if state.BindingErr != nil {
		return "", fmt.Errorf("%s: existing GSD branch binding record is invalid: %w", TokenImplementationBranchMalformed, state.BindingErr)
	}
	if err := ValidateBranchShortName(branch); err != nil {
		return "", fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
	}
	if err := ValidateSemanticBranchSlug(branch); err != nil {
		return "", fmt.Errorf("%s: %w", TokenBranchContainsBacklogID, err)
	}
	if state.ImplementationBranch != nil {
		if *state.ImplementationBranch != branch {
			return "", fmt.Errorf("%s: the shipment already declares implementation_branch %q", TokenBranchBindingConflict, *state.ImplementationBranch)
		}
		return BindBacklogitContract, nil
	}
	if state.BoundBranch != nil {
		if *state.BoundBranch != branch {
			return "", fmt.Errorf("%s: the shipment is already bound to %q", TokenBranchBindingConflict, *state.BoundBranch)
		}
		return BindUnchanged, nil
	}
	data, err := json.Marshal(shipmentBranchBinding{Version: branchBindingVersion, ShipmentID: shipmentID, Branch: branch})
	if err != nil {
		return "", err
	}
	path := ShipmentBranchBindingPath(workspace, shipmentID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("create binding directory: %w", err)
	}
	if err := ops.AtomicWriteFile(path, append(data, '\n'), 0o644); err != nil {
		return "", fmt.Errorf("write binding record: %w", err)
	}
	// Re-read so a concurrent binder that won the race is reported instead of silently overwritten.
	bound, err := loadShipmentBranchBinding(workspace, shipmentID)
	if err != nil {
		return "", fmt.Errorf("verify binding record: %w", err)
	}
	if bound == nil || *bound != branch {
		return "", fmt.Errorf("%s: the shipment was bound to a different branch concurrently", TokenBranchBindingConflict)
	}
	return BindCreated, nil
}
