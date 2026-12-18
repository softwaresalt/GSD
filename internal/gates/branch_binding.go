package gates

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/ops"
)

// branchBindingVersion is the only supported schema version of a binding record.
const branchBindingVersion = 1

// maxBranchBindingBytes bounds the binding record so a hostile file cannot exhaust memory.
const maxBranchBindingBytes = 4096

// TokenBindingNotIgnored is emitted when a git workspace does not ignore the binding directory.
const TokenBindingNotIgnored = "BINDING_PATH_NOT_IGNORED"

// ErrBranchBindingConflict marks a binding that disagrees with the shipment's existing branch contract.
var ErrBranchBindingConflict = errors.New(TokenBranchBindingConflict)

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
// git-ignored .gsd/gates root, so binding never dirties the worktree or touches Backlogit state.
func ShipmentBranchBindingPath(workspace, shipmentID string) string {
	return filepath.Join(workspace, ".gsd", "gates", "shipment-branch", shipmentID+".json")
}

// BranchResolutionToken classifies a ResolveExpectedBranches error as its gate token. Only the
// leading token counts: later text can legitimately name a branch that looks like another token.
func BranchResolutionToken(err error) string {
	msg := err.Error()
	for _, token := range []string{TokenBranchContainsBacklogID, TokenBranchBindingConflict} {
		if strings.HasPrefix(msg, token+":") {
			return token
		}
	}
	return TokenImplementationBranchMalformed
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
	// The existing state must be coherent before any success is reported.
	if _, err := ResolveExpectedBranches(state); err != nil {
		return "", err
	}
	if err := ValidateBranchShortName(branch); err != nil {
		return "", fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
	}
	if err := ValidateSemanticBranchSlug(branch); err != nil {
		return "", fmt.Errorf("%s: %w", TokenBranchContainsBacklogID, err)
	}
	if state.ImplementationBranch != nil {
		if *state.ImplementationBranch != branch {
			return "", fmt.Errorf("%w: the shipment already declares implementation_branch %q", ErrBranchBindingConflict, *state.ImplementationBranch)
		}
		return BindBacklogitContract, nil
	}
	if state.BoundBranch != nil {
		if *state.BoundBranch != branch {
			return "", fmt.Errorf("%w: the shipment is already bound to %q", ErrBranchBindingConflict, *state.BoundBranch)
		}
		return BindUnchanged, nil
	}
	data, err := json.Marshal(shipmentBranchBinding{Version: branchBindingVersion, ShipmentID: shipmentID, Branch: branch})
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if len(data) > maxBranchBindingBytes {
		return "", fmt.Errorf("%s: the binding record would exceed %d bytes", TokenImplementationBranchMalformed, maxBranchBindingBytes)
	}
	path := ShipmentBranchBindingPath(workspace, shipmentID)
	if err := requireBindingIgnored(workspace, path); err != nil {
		return "", err
	}
	if err := prepareBindingDir(workspace, filepath.Dir(path)); err != nil {
		return "", err
	}
	if err := publishBindingRecord(path, data); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("write binding record: %w", err)
		}
		// A concurrent binder published first; the immutable winner decides the outcome.
		winner, loadErr := loadShipmentBranchBinding(workspace, shipmentID)
		if loadErr != nil {
			return "", fmt.Errorf("verify binding record: %w", loadErr)
		}
		if winner != nil && *winner == branch {
			return BindUnchanged, nil
		}
		return "", fmt.Errorf("%w: the shipment was bound to a different branch concurrently", ErrBranchBindingConflict)
	}
	return BindCreated, nil
}

// requireBindingIgnored refuses to create a binding that git would treat as committable work.
// Outside a git repository there is nothing to commit, so the check passes.
func requireBindingIgnored(workspace, path string) error {
	rel, err := filepath.Rel(workspace, path)
	if err != nil {
		return fmt.Errorf("resolve binding path: %w", err)
	}
	cmd := exec.Command("git", "check-ignore", "-q", "--", filepath.ToSlash(rel))
	cmd.Dir = workspace
	cmd.Env = SanitizedGitEnv()
	err = cmd.Run()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 1:
		return fmt.Errorf("%s: .gsd/gates/ is not ignored by git; add it to .gitignore (a gsd install writes this rule) before binding", TokenBindingNotIgnored)
	case errors.As(err, &exitErr) && exitErr.ExitCode() == 128:
		return nil
	default:
		return fmt.Errorf("check binding ignore rule: %w", err)
	}
}

// prepareBindingDir creates the binding directory only after proving that its deepest existing
// ancestor resolves inside the workspace, so no directory or file is ever created through a
// link that points elsewhere.
func prepareBindingDir(workspace, dir string) error {
	realBase, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return fmt.Errorf("resolve workspace: %w", err)
	}
	ancestor := dir
	for {
		if _, statErr := os.Lstat(ancestor); statErr == nil {
			break
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return errors.New("binding directory has no existing ancestor")
		}
		ancestor = parent
	}
	realAncestor, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		return fmt.Errorf("resolve binding directory: %w", err)
	}
	rel, err := filepath.Rel(realBase, realAncestor)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("%s: the binding directory resolves outside the workspace", TokenImplementationBranchMalformed)
	}
	return os.MkdirAll(dir, 0o755)
}

// publishBindingRecord writes data durably to a private temporary name and publishes it with a
// hard link, which fails with fs.ErrExist instead of replacing a record another binder created.
func publishBindingRecord(path string, data []byte) error {
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	tmp := path + "." + hex.EncodeToString(suffix) + ".tmp"
	if err := ops.AtomicWriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	defer os.Remove(tmp)
	return os.Link(tmp, path)
}
