package gates

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/ops"
)

// Gate tokens specific to the GSD-owned shipment branch binding.
const (
	// TokenBindingNotIgnored is emitted when a git workspace does not ignore the binding directory.
	TokenBindingNotIgnored = "BINDING_PATH_NOT_IGNORED"
	// TokenBranchRefCollision is emitted when the branch cannot coexist with an existing git ref.
	TokenBranchRefCollision = "BRANCH_REF_COLLISION"
)

const (
	// maxBindingBranchBytes bounds a branch name (and therefore the record) well inside git's limits.
	maxBindingBranchBytes = 1024
	// maxBindingComponentBytes leaves room for git's ".lock" suffix within a 255-byte filename.
	maxBindingComponentBytes = 255 - len(".lock")
)

// windowsInvalidFilenameChars are rejected because git stores a branch as a file path; ':' and
// device names are covered by ops.RejectUnsafePathNames.
const windowsInvalidFilenameChars = `<>"|?*`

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

// ShipmentBranchBindingPath is the GSD-owned binding record for a shipment: a plain-text file holding
// the branch name. It lives under the git-ignored .gsd/gates root, so binding never dirties the
// worktree or touches Backlogit state. Deleting the file removes the binding.
func ShipmentBranchBindingPath(workspace, shipmentID string) string {
	return filepath.Join(workspace, ".gsd", "gates", "shipment-branch", shipmentID+".branch")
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

// validateBindingBranch is the single rule set for a bound branch, used when binding and when
// reading a record, so a record can never select a name bind-branch would have refused.
func validateBindingBranch(workspace, branch string) error {
	if !utf8.ValidString(branch) || strings.ContainsRune(branch, utf8.RuneError) {
		return fmt.Errorf("%s: the branch name is not valid UTF-8", TokenImplementationBranchMalformed)
	}
	if len(branch) > maxBindingBranchBytes {
		return fmt.Errorf("%s: the branch name exceeds %d bytes", TokenImplementationBranchMalformed, maxBindingBranchBytes)
	}
	if err := ValidateBranchShortName(branch); err != nil {
		return fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
	}
	if err := ValidateSemanticBranchSlug(branch); err != nil {
		return fmt.Errorf("%s: %w", TokenBranchContainsBacklogID, err)
	}
	for _, component := range strings.Split(branch, "/") {
		if len(component) > maxBindingComponentBytes {
			return fmt.Errorf("%s: a branch component exceeds %d bytes", TokenImplementationBranchMalformed, maxBindingComponentBytes)
		}
	}
	if err := ops.RejectUnsafePathNames(branch); err != nil {
		return fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
	}
	if strings.ContainsAny(branch, windowsInvalidFilenameChars) {
		return fmt.Errorf("%s: the branch name contains a character Windows filenames forbid", TokenImplementationBranchMalformed)
	}
	if isDefaultBranchName(workspace, branch) {
		return fmt.Errorf("%s: %q is the workspace default branch and cannot be an implementation branch", TokenImplementationBranchMalformed, branch)
	}
	return nil
}

// loadShipmentBranchBinding returns the branch recorded for shipmentID, nil when no record exists.
// A record that is a link, escapes the workspace, or is not exactly one valid branch name is an error.
func loadShipmentBranchBinding(workspace, shipmentID string) (*string, error) {
	path := ShipmentBranchBindingPath(workspace, shipmentID)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Size() > maxBindingBranchBytes+1 {
		return nil, errors.New("binding record is too large")
	}
	raw, err := containedRegularFile(workspace, path)
	if err != nil {
		return nil, err
	}
	branch := strings.TrimSuffix(string(raw), "\n")
	if branch == "" || strings.ContainsAny(branch, "\r\n") {
		return nil, errors.New("binding record must hold exactly one branch name")
	}
	if err := validateBindingBranch(workspace, branch); err != nil {
		return nil, err
	}
	return &branch, nil
}

// BindShipmentBranch records the implementation branch for an existing shipment in GSD-owned
// state, so workflows that cannot set Backlogit's custom_fields.implementation_branch still get
// an explicit contract. It never edits Backlogit-managed files and never rebinds to a different
// branch (delete the record to unbind). Concurrent binders are not coordinated: a workspace
// holds one branch at a time, so one operator binds a shipment once.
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
	if err := validateBindingBranch(workspace, branch); err != nil {
		return "", err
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
	path := ShipmentBranchBindingPath(workspace, shipmentID)
	if err := requireBindingIgnored(workspace, path); err != nil {
		return "", err
	}
	if err := requireNoRefCollision(workspace, branch); err != nil {
		return "", err
	}
	if err := prepareBindingDir(workspace, filepath.Dir(path)); err != nil {
		return "", err
	}
	if err := ops.AtomicWriteFile(path, []byte(branch+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("write binding record: %w", err)
	}
	return BindCreated, nil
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
	return fmt.Errorf("%s: git could not verify that the binding path is ignored: %v: %s", TokenBindingNotIgnored, err, truncate(stderr.String(), 512))
}

// requireNoRefCollision refuses a branch whose name cannot coexist with an existing local branch:
// git cannot hold both "feat/a" and "feat/a/b", and case-insensitive filesystems treat
// "feat/Payments" and "feat/payments" as the same path, so the comparison is case-folded.
// Remote-tracking refs are a separate namespace and are not considered.
func requireNoRefCollision(workspace, branch string) error {
	inRepo, err := insideGitCandidate(workspace)
	if err != nil {
		return err
	}
	if !inRepo {
		return nil
	}
	var stdout, stderr bytes.Buffer
	cmd := exec.Command("git", "for-each-ref", "--format=%(refname:short)", "refs/heads")
	cmd.Dir = workspace
	cmd.Env = SanitizedGitEnv()
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("BINDING_REF_CHECK_FAILED: git could not list refs: %v: %s", err, truncate(stderr.String(), 512))
	}
	want := strings.ToLower(branch)
	for _, name := range strings.Fields(stdout.String()) {
		have := strings.ToLower(name)
		if name == branch {
			continue
		}
		if have == want || strings.HasPrefix(have, want+"/") || strings.HasPrefix(want, have+"/") {
			return fmt.Errorf("%s: %q cannot coexist with the existing branch %q", TokenBranchRefCollision, branch, name)
		}
	}
	return nil
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) > max {
		return s[:max]
	}
	return s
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
// ancestor resolves inside the workspace, so nothing is ever created through a link that points
// elsewhere.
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
