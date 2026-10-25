package gates

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// WorktreeEntry is one record from `git status --porcelain=v1 -z --untracked-files=all --no-renames`.
type WorktreeEntry struct {
	Index    byte
	Worktree byte
	Path     string
}

// TopologyCheck is the result of one topology check.
type TopologyCheck struct {
	Name    string
	Status  string // passed | blocked | skipped
	Token   string
	Message string
	Details map[string]any
}

// Worktree cleanliness tokens (docs/pipeline-topology-gate.md).
const (
	TokenWorktreeClean             = "WORKTREE_CLEAN"
	TokenCarryForwardEligible      = "CARRY_FORWARD_ELIGIBLE"
	TokenWorktreeDirty             = "WORKTREE_DIRTY"
	TokenWorktreeStatusUnavailable = "WORKTREE_STATUS_UNAVAILABLE"
)

// Optional reader capabilities are detected by interface assertion; a reader that lacks one keeps the
// prior behaviour (I5): no worktree status => skipped, no prefixes => every path blocks, no exact
// paths => backlog prefixes only.
type worktreeStatusReader interface {
	WorktreeStatus() ([]WorktreeEntry, error)
}

type carryForwardPrefixReader interface {
	CarryForwardPrefixes() []string
}

type carryForwardPathReader interface {
	CarryForwardPaths() []string
}

type carryForwardInfoReader interface {
	CarryForwardConfigInfo() (source, headSHA, warning string)
}

type stagedDivergenceReader interface {
	StagedDiverges(e WorktreeEntry) (bool, error)
}

// FilesystemTopologyReaders reads worktree state from a real git workspace.
type FilesystemTopologyReaders struct {
	Workspace     string
	BacklogPrefix string

	once sync.Once
	cfg  CarryForwardConfig
}

func (r *FilesystemTopologyReaders) config() CarryForwardConfig {
	r.once.Do(func() {
		prefix := r.BacklogPrefix
		if prefix == "" {
			prefix = ".backlogit/"
		}
		r.cfg = LoadCarryForwardConfig(r.Workspace, prefix)
	})
	return r.cfg
}

// CarryForwardPrefixes returns the backlog prefix plus configured directory prefixes.
func (r *FilesystemTopologyReaders) CarryForwardPrefixes() []string {
	return append([]string(nil), r.config().Directories...)
}

// CarryForwardPaths returns the carried exact paths (self path plus configured files).
func (r *FilesystemTopologyReaders) CarryForwardPaths() []string {
	return append([]string(nil), r.config().Files...)
}

// CarryForwardConfigInfo reports where the effective set came from.
func (r *FilesystemTopologyReaders) CarryForwardConfigInfo() (string, string, string) {
	c := r.config()
	return c.Source, c.HeadSHA, c.Warning
}

// WorktreeStatus reads uncommitted and untracked paths with fixed-argv git.
func (r *FilesystemTopologyReaders) WorktreeStatus() ([]WorktreeEntry, error) {
	out, err := carryForwardGit(r.Workspace, 16<<20, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return nil, err
	}
	if len(out) > 16<<20 {
		return nil, errors.New("worktree status output too large")
	}
	var entries []WorktreeEntry
	for _, rec := range strings.Split(string(out), "\x00") {
		if rec == "" {
			continue
		}
		if len(rec) < 4 || rec[2] != ' ' {
			return nil, fmt.Errorf("unexpected status record %q", rec)
		}
		entries = append(entries, WorktreeEntry{Index: rec[0], Worktree: rec[1], Path: rec[3:]})
	}
	return entries, nil
}

// StagedDiverges reports whether a path staged AND changed again in the working tree has working-tree
// content that differs from what is staged. Any read failure counts as divergent (fail closed).
func (r *FilesystemTopologyReaders) StagedDiverges(e WorktreeEntry) (bool, error) {
	staged := e.Index != ' ' && e.Index != '?'
	if !staged || e.Worktree == ' ' {
		return false, nil
	}
	if e.Index == 'D' {
		return true, nil
	}
	if e.Worktree == 'D' || e.Worktree == 'T' {
		return true, nil
	}
	idx, err := carryForwardGit(r.Workspace, 4096, "ls-files", "-s", "-z", "--", e.Path)
	if err != nil {
		return true, err
	}
	records := strings.Split(strings.TrimRight(string(idx), "\x00"), "\x00")
	if len(records) != 1 {
		return true, nil
	}
	meta, _, _ := strings.Cut(records[0], "\t")
	fields := strings.Fields(meta)
	if len(fields) != 3 || fields[2] != "0" {
		return true, nil
	}
	wt, err := carryForwardGit(r.Workspace, 256, "hash-object", "--", e.Path)
	if err != nil {
		return true, err
	}
	return strings.TrimSpace(string(wt)) != fields[1], nil
}

// WorktreeCleanlinessCheck classifies dirty paths against the carry-forward set. workspace is only
// used for match-time symlink/type checks on paths under .gsd/.
func WorktreeCleanlinessCheck(workspace string, readers any) TopologyCheck {
	check := TopologyCheck{Name: "worktree_cleanliness", Details: map[string]any{}}
	sr, ok := readers.(worktreeStatusReader)
	if !ok {
		check.Status = "skipped"
		check.Message = "worktree status reader unavailable; worktree cleanliness not verified"
		return check
	}
	entries, err := sr.WorktreeStatus()
	if err != nil {
		check.Status = "blocked"
		check.Token = TokenWorktreeStatusUnavailable
		check.Message = "worktree status could not be read"
		check.Details["git_invocation_error"] = err.Error()
		return check
	}

	var prefixes, exact []string
	if pr, ok := readers.(carryForwardPrefixReader); ok {
		prefixes = pr.CarryForwardPrefixes()
	}
	if pr, ok := readers.(carryForwardPathReader); ok {
		exact = pr.CarryForwardPaths()
	}
	for i, p := range prefixes {
		if p != "" && !strings.HasSuffix(p, "/") {
			prefixes[i] = p + "/"
		}
	}
	exactSet := make(map[string]bool, len(exact))
	for _, p := range exact {
		exactSet[p] = true
	}

	carried := []string{}
	blocking := []string{}
	divergent := []string{}
	for _, e := range entries {
		if !matchesCarryForward(e.Path, prefixes, exactSet) || !carryForwardPathSafe(workspace, e.Path) {
			blocking = append(blocking, e.Path)
			continue
		}
		diverges := e.Index != ' ' && e.Index != '?' && e.Worktree != ' '
		if dr, ok := readers.(stagedDivergenceReader); ok && diverges {
			d, derr := dr.StagedDiverges(e)
			diverges = d || derr != nil
		}
		if diverges {
			divergent = append(divergent, e.Path)
			continue
		}
		carried = append(carried, e.Path)
	}

	d := check.Details
	d["carry_forward_paths"] = carried
	d["carry_forward_prefixes"] = nonNilStrs(prefixes)
	d["carry_forward_files"] = nonNilStrs(exact)
	if ir, ok := readers.(carryForwardInfoReader); ok {
		source, sha, warning := ir.CarryForwardConfigInfo()
		d["carry_forward_source"] = source
		d["carry_forward_head_sha"] = sha
		if warning != "" {
			d["carry_forward_config_warning"] = warning
		}
	}
	switch {
	case len(blocking) > 0 || len(divergent) > 0:
		check.Status = "blocked"
		check.Token = TokenWorktreeDirty
		var parts []string
		if len(blocking) > 0 {
			d["blocking_paths"] = blocking
			parts = append(parts, "outside the carry-forward set: "+summarizePaths(blocking))
		}
		if len(divergent) > 0 {
			d["divergent_paths"] = divergent
			parts = append(parts, "staged content differs from the working tree: "+summarizePaths(divergent))
		}
		check.Message = "worktree is dirty (" + strings.Join(parts, "; ") + ")"
	case len(carried) > 0:
		check.Status = "passed"
		check.Token = TokenCarryForwardEligible
		check.Message = "only carry-forward paths are uncommitted"
	default:
		check.Status = "passed"
		check.Token = TokenWorktreeClean
		check.Message = "worktree is clean"
	}
	return check
}

func matchesCarryForward(path string, prefixes []string, exact map[string]bool) bool {
	if exact[path] {
		return true
	}
	for _, p := range prefixes {
		if p != "" && strings.HasPrefix(path, p) {
			return true
		}
	}
	return false
}

func summarizePaths(paths []string) string {
	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	if len(sorted) <= 20 {
		return strings.Join(sorted, ", ")
	}
	return fmt.Sprintf("%s (+%d more)", strings.Join(sorted[:20], ", "), len(sorted)-20)
}

// carryForwardPathSafe applies the match-time rules to paths under .gsd/: no component below the
// workspace may be a symlink or reparse point, and the final component must be a regular file or
// absent (a deletion). Paths outside .gsd/ (backlog state) keep their existing behaviour.
func carryForwardPathSafe(workspace, rel string) bool {
	if !strings.HasPrefix(rel, carryForwardRoot) {
		return true
	}
	parts := strings.Split(rel, "/")
	cur := workspace
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			return errors.Is(err, os.ErrNotExist)
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(info) {
			return false
		}
		last := i == len(parts)-1
		if last && !info.Mode().IsRegular() {
			return false
		}
		if !last && !info.IsDir() {
			return false
		}
	}
	return true
}
