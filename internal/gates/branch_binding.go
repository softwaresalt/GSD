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
	"unicode/utf8"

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

// syncBindingDir makes a directory's entries durable; tests replace it to observe and fail syncs.
var syncBindingDir = ops.SyncDirectoryDurable

// isDefaultBranchName reports whether name is the workspace's default branch (or a conventional
// default name), which must never become an implementation branch contract.
func isDefaultBranchName(workspace, name string) bool {
	if name == "main" || name == "master" {
		return true
	}
	for _, d := range workspaceDefaultBranches(workspace) {
		if d == name {
			return true
		}
	}
	return false
}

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
	if !utf8.Valid(raw) {
		return nil, errors.New("binding record is not valid UTF-8")
	}
	rec, err := decodeBindingRecord(raw)
	if err != nil {
		return nil, err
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
	if err := checkBindingBranchBytes(rec.Branch); err != nil {
		return nil, fmt.Errorf("binding record branch is unusable: %w", err)
	}
	if isDefaultBranchName(workspace, rec.Branch) {
		return nil, fmt.Errorf("binding record names the workspace default branch %q", rec.Branch)
	}
	return &rec.Branch, nil
}

// decodeBindingRecord parses a binding record strictly: exact key names, each exactly once, and
// nothing after the object, so an ambiguous record can never select a branch.
func decodeBindingRecord(raw []byte) (shipmentBranchBinding, error) {
	var rec shipmentBranchBinding
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return rec, errors.New("binding record is not a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		keyTok, err := dec.Token()
		key, isString := keyTok.(string)
		if err != nil || !isString {
			return rec, errors.New("binding record has an invalid key")
		}
		if seen[key] {
			return rec, fmt.Errorf("binding record repeats key %q", key)
		}
		seen[key] = true
		switch key {
		case "version":
			err = dec.Decode(&rec.Version)
		case "shipment_id":
			err = dec.Decode(&rec.ShipmentID)
		case "branch":
			err = dec.Decode(&rec.Branch)
		default:
			return rec, fmt.Errorf("binding record has unknown key %q", key)
		}
		if err != nil {
			return rec, fmt.Errorf("binding record key %q is invalid: %w", key, err)
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return rec, errors.New("binding record object is not terminated")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return rec, errors.New("binding record has trailing content")
	}
	for _, key := range []string{"version", "shipment_id", "branch"} {
		if !seen[key] {
			return rec, fmt.Errorf("binding record is missing key %q", key)
		}
	}
	return rec, nil
}

// checkBindingBranchBytes rejects names that cannot round-trip through the JSON record (invalid
// UTF-8, or U+FFFD, which a decoder substitutes for invalid bytes and unpaired surrogates) and
// names Git cannot store as ref files: every component needs room for a ".lock" suffix within the
// common 255-byte filename limit.
func checkBindingBranchBytes(branch string) error {
	if !utf8.ValidString(branch) {
		return errors.New("the branch name is not valid UTF-8")
	}
	if strings.ContainsRune(branch, utf8.RuneError) {
		return errors.New("the branch name contains U+FFFD")
	}
	const maxComponent = 255 - len(".lock")
	for _, component := range strings.Split(branch, "/") {
		if len(component) > maxComponent {
			return fmt.Errorf("a branch component exceeds %d bytes", maxComponent)
		}
	}
	return nil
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
	if err := checkBindingBranchBytes(branch); err != nil {
		return "", fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
	}
	if err := ValidateBranchShortName(branch); err != nil {
		return "", fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
	}
	if err := ValidateSemanticBranchSlug(branch); err != nil {
		return "", fmt.Errorf("%s: %w", TokenBranchContainsBacklogID, err)
	}
	if isDefaultBranchName(workspace, branch) {
		return "", fmt.Errorf("%s: %q is the workspace default branch and cannot be an implementation branch", TokenImplementationBranchMalformed, branch)
	}
	path := ShipmentBranchBindingPath(workspace, shipmentID)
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
		if err := syncBindingChain(workspace, path); err != nil {
			return "", err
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
	if err := requireBindingIgnored(workspace, path); err != nil {
		return "", err
	}
	if err := prepareBindingDir(workspace, filepath.Dir(path)); err != nil {
		return "", err
	}
	outcome := BindCreated
	if err := publishBindingRecord(path, data); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("write binding record: %w", err)
		}
		// A concurrent binder published first; the immutable winner decides the outcome.
		winner, loadErr := loadShipmentBranchBinding(workspace, shipmentID)
		if loadErr != nil {
			return "", fmt.Errorf("verify binding record: %w", loadErr)
		}
		if winner == nil || *winner != branch {
			return "", fmt.Errorf("%w: the shipment was bound to a different branch concurrently", ErrBranchBindingConflict)
		}
		outcome = BindUnchanged
	}
	// Every successful GSD-binding return has made the whole directory chain durable.
	if err := syncBindingChain(workspace, path); err != nil {
		return "", err
	}
	return outcome, nil
}

// syncBindingChain syncs the binding record's directory and every ancestor through the workspace,
// so the published name and the directory entries leading to it survive a crash.
func syncBindingChain(workspace, path string) error {
	root := filepath.Clean(workspace)
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if err := syncBindingDir(dir); err != nil {
			return fmt.Errorf("persist binding directory %s: %w", dir, err)
		}
		if filepath.Clean(dir) == root || filepath.Dir(dir) == dir {
			return nil
		}
	}
}

// requireBindingIgnored refuses to create a binding that git would treat as committable work.
// Only a confirmed non-repository (no .git entry above the workspace) is exempt; any other git
// failure is propagated with git's diagnostic, never treated as "ignored".
func requireBindingIgnored(workspace, path string) error {
	inRepo, err := insideGitCandidate(workspace)
	if err != nil {
		return err
	}
	if !inRepo {
		return nil
	}
	rel, err := filepath.Rel(workspace, path)
	if err != nil {
		return fmt.Errorf("resolve binding path: %w", err)
	}
	var stderr bytes.Buffer
	cmd := exec.Command("git", "check-ignore", "-q", "--", filepath.ToSlash(rel))
	cmd.Dir = workspace
	cmd.Env = SanitizedGitEnv()
	cmd.Stderr = &stderr
	err = cmd.Run()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return fmt.Errorf("%s: .gsd/gates/ is not ignored by git; add it to .gitignore (a gsd install writes this rule) before binding", TokenBindingNotIgnored)
	}
	diagnostic := strings.TrimSpace(stderr.String())
	if len(diagnostic) > 512 {
		diagnostic = diagnostic[:512]
	}
	return fmt.Errorf("%s: git could not verify that the binding path is ignored: %v: %s", TokenBindingNotIgnored, err, diagnostic)
}

// insideGitCandidate reports whether a .git entry exists at or above the workspace.
func insideGitCandidate(workspace string) (bool, error) {
	dir, err := filepath.Abs(workspace)
	if err != nil {
		return false, fmt.Errorf("resolve workspace: %w", err)
	}
	for {
		if _, statErr := os.Lstat(filepath.Join(dir, ".git")); statErr == nil {
			return true, nil
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			return false, fmt.Errorf("inspect %s: %w", dir, statErr)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false, nil
		}
		dir = parent
	}
}

// prepareBindingDir creates the binding directory only after proving that its deepest existing
// ancestor resolves inside the workspace, so no directory or file is ever created through a
// link that points elsewhere. Durability is handled once, by syncBindingChain, before success.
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
// The caller syncs the directory chain afterwards so the published name survives a crash.
func publishBindingRecord(path string, data []byte) error {
	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	tmp := path + "." + hex.EncodeToString(suffix) + ".tmp"
	if err := ops.AtomicWriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Link(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Remove(tmp); err != nil {
		return fmt.Errorf("remove temporary binding record: %w", err)
	}
	return nil
}
