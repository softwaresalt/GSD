package gitops

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

// Outcome tokens and codes for git sync-main.
const (
	OutcomeMainSynced               = "MAIN_SYNCED"
	OutcomeSyncRefused              = "MAIN_SYNC_REFUSED"
	CodeCarryForwardRestoreConflict = "CARRY_FORWARD_RESTORE_CONFLICT"
	CodeCarryForwardDigestMismatch  = "CARRY_FORWARD_DIGEST_MISMATCH"
	CodeCarryForwardStashFailed     = "CARRY_FORWARD_STASH_FAILED"
	CodeDefaultBranchPullFailed     = "DEFAULT_BRANCH_PULL_FAILED"
	CodeDefaultBranchSwitchFailed   = "DEFAULT_BRANCH_SWITCH_FAILED"
)

// FileDigestPair records HEAD, index and working-tree preimages and canonical
// Git-LF digests. Existence is separate so deletion never equals an empty file.
type FileDigestPair struct {
	Path           string `json:"path"`
	HeadExists     bool   `json:"head_exists"`
	HeadSHA256     string `json:"head_sha256"`
	HeadBytes      []byte `json:"-"`
	WorktreeExists bool   `json:"worktree_exists"`
	WorktreeBytes  []byte `json:"-"`
	IndexExists    bool   `json:"index_exists"`
	IndexBytes     []byte `json:"-"`
	IndexStaged    bool   `json:"index_staged"`
	IndexSHA256    string `json:"index_sha256"`
	WorktreeSHA256 string `json:"worktree_sha256"`
}

// ThreeWayMergeCarryForward performs a 3-way merge digest over currentBytes, baseBytes, and otherBytes.
func ThreeWayMergeCarryForward(ctx context.Context, workspace, rel string, currentBytes, baseBytes, otherBytes []byte) (bool, string, bool) {
	return threeWayMergeCarryForwardDigest(ctx, workspace, rel, true, currentBytes, true, baseBytes, true, otherBytes)
}

func threeWayMergeCarryForwardDigest(ctx context.Context, workspace, rel string, currentExists bool, currentBytes []byte, baseExists bool, baseBytes []byte, otherExists bool, otherBytes []byte) (bool, string, bool) {
	normalize := func(raw []byte) []byte {
		ext := strings.ToLower(filepath.Ext(rel))
		if ext == ".bat" || ext == ".cmd" {
			return raw
		}
		return ops.NormalizeManagedTextBytes(rel, raw)
	}
	currentBytes, baseBytes, otherBytes = normalize(currentBytes), normalize(baseBytes), normalize(otherBytes)
	if !baseExists {
		baseBytes = nil
	}
	switch {
	case !currentExists && !otherExists:
		return false, "", true
	case !otherExists:
		if !baseExists {
			return true, canonicalBytesDigest(rel, currentBytes), true
		}
		return false, "", bytes.Equal(currentBytes, baseBytes)
	case !currentExists:
		if !baseExists {
			return true, canonicalBytesDigest(rel, otherBytes), true
		}
		return false, "", bytes.Equal(otherBytes, baseBytes)
	}

	// Keep merge inputs inside the workspace, never in the system temp directory.
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return false, "", false
	}
	dir, err := os.MkdirTemp(workspaceAbs, ".gsd-sync-main-")
	if err != nil {
		return false, "", false
	}
	defer func() { _ = os.RemoveAll(dir) }()
	files := []string{filepath.Join(dir, "current"), filepath.Join(dir, "base"), filepath.Join(dir, "other")}
	for i, raw := range [][]byte{currentBytes, baseBytes, otherBytes} {
		if err := os.WriteFile(files[i], raw, 0o600); err != nil {
			return false, "", false
		}
	}
	res, err := runGit(ctx, workspace, "merge-file", "-p", files[0], files[1], files[2])
	if err != nil || res.ExitCode != 0 {
		return false, "", false
	}
	return true, canonicalBytesDigest(rel, res.Stdout), true
}

func verifyPostRestoreDigests(ctx context.Context, workspace, rel string, pre, post FileDigestPair) bool {
	if pre.HeadExists == post.HeadExists && pre.HeadSHA256 == post.HeadSHA256 {
		return pre.WorktreeExists == post.WorktreeExists && pre.WorktreeSHA256 == post.WorktreeSHA256 &&
			pre.IndexExists == post.IndexExists && pre.IndexSHA256 == post.IndexSHA256
	}
	wtExists, wtDigest, wtOK := threeWayMergeCarryForwardDigest(ctx, workspace, rel,
		pre.WorktreeExists, pre.WorktreeBytes, pre.HeadExists, pre.HeadBytes, post.HeadExists, post.HeadBytes)
	idxExists, idxDigest, idxOK := post.HeadExists, post.HeadSHA256, true
	if pre.IndexStaged {
		idxExists, idxDigest, idxOK = threeWayMergeCarryForwardDigest(ctx, workspace, rel,
			pre.IndexExists, pre.IndexBytes, pre.HeadExists, pre.HeadBytes, post.HeadExists, post.HeadBytes)
	}
	return wtOK && idxOK && post.WorktreeExists == wtExists && post.WorktreeSHA256 == wtDigest &&
		post.IndexExists == idxExists && post.IndexSHA256 == idxDigest
}

func syncRefuse(code, msg string, data map[string]any) ops.OperationResult {
	return ops.OperationResult{
		Outcome: OutcomeSyncRefused,
		OK:      false,
		Code:    code,
		Message: msg,
		Data:    data,
	}
}

func canonicalBytesDigest(rel string, raw []byte) string {
	ext := strings.ToLower(filepath.Ext(rel))
	if ext != ".bat" && ext != ".cmd" {
		raw = ops.NormalizeManagedTextBytes(rel, raw)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func capturePathDigests(ctx context.Context, workspace, rel string) FileDigestPair {
	pair := FileDigestPair{Path: rel}
	full := filepath.Join(workspace, filepath.FromSlash(rel))
	if st, err := os.Lstat(full); err == nil && st.Mode().IsRegular() {
		if raw, rerr := os.ReadFile(full); rerr == nil {
			pair.WorktreeExists = true
			pair.WorktreeBytes = raw
			pair.WorktreeSHA256 = canonicalBytesDigest(rel, raw)
		}
	}
	if res, err := runGit(ctx, workspace, "--literal-pathspecs", "show", "HEAD:"+rel); err == nil && res.ExitCode == 0 {
		pair.HeadExists = true
		pair.HeadBytes = res.Stdout
		pair.HeadSHA256 = canonicalBytesDigest(rel, res.Stdout)
	}
	if res, err := runGit(ctx, workspace, "--literal-pathspecs", "show", ":"+rel); err == nil && res.ExitCode == 0 {
		pair.IndexExists = true
		pair.IndexBytes = res.Stdout
		pair.IndexSHA256 = canonicalBytesDigest(rel, res.Stdout)
	}
	pair.IndexStaged = pair.IndexExists != pair.HeadExists || pair.IndexSHA256 != pair.HeadSHA256
	return pair
}

func resolveBacklogPrefix(workspace string) string {
	if root, err := backlogroot.Resolve(workspace, nil); err == nil {
		base := filepath.Base(root)
		if base != "" && base != "." {
			return base + "/"
		}
	}
	return ".backlogit/"
}

func collectDirtyCarryForwardPaths(workspace string) ([]string, map[string]FileDigestPair, error) {
	backlogPrefix := resolveBacklogPrefix(workspace)
	r := &gates.FilesystemTopologyReaders{
		Workspace:     workspace,
		BacklogPrefix: backlogPrefix,
	}
	entries, err := r.WorktreeStatus()
	if err != nil {
		return nil, nil, err
	}
	prefixes := r.CarryForwardPrefixes()
	exact := make(map[string]bool)
	for _, f := range r.CarryForwardPaths() {
		exact[f] = true
	}

	counts := make(map[string]int, len(entries))
	for _, e := range entries {
		counts[e.Path]++
	}
	// Only NEW checkpoint amendment records are carried; existing ones are never stashed or restored.
	newAmendments := make(map[string]bool)
	for _, e := range entries {
		if counts[e.Path] == 1 && gates.CheckpointAmendmentNewRecord(workspace, e) {
			newAmendments[e.Path] = true
		}
	}

	isCarryForward := func(rel string) bool {
		if gates.IsIgnoredRuntimeStatePath(rel) {
			return false
		}
		if newAmendments[rel] || gates.IsPartAFile(rel, backlogPrefix) || exact[rel] {
			return true
		}
		for _, p := range prefixes {
			if p != "" && strings.HasPrefix(rel, p) {
				return true
			}
		}
		return false
	}

	var docCandidates []string
	for _, e := range entries {
		if !isCarryForward(e.Path) && e.Index == '?' && e.Worktree == '?' && strings.HasPrefix(e.Path, "docs/") && strings.HasSuffix(e.Path, ".md") {
			docCandidates = append(docCandidates, e.Path)
		}
	}
	stashDocs := make(map[string]bool)
	if len(docCandidates) > 0 {
		accepted, _ := r.StashReferencedPaths(docCandidates)
		for _, p := range accepted {
			stashDocs[p] = true
		}
	}

	seen := make(map[string]bool)
	var dirty []string
	for _, e := range entries {
		if isCarryForward(e.Path) || stashDocs[e.Path] {
			if !seen[e.Path] {
				seen[e.Path] = true
				dirty = append(dirty, e.Path)
			}
		}
	}
	sort.Strings(dirty)

	ctx := context.Background()
	digests := make(map[string]FileDigestPair, len(dirty))
	for _, p := range dirty {
		digests[p] = capturePathDigests(ctx, workspace, p)
	}
	return dirty, digests, nil
}

// SyncMainWithCarryForward stashes dirty P-011 carry-forward paths, switches to
// defaultBranch, fast-forwards from origin/<defaultBranch>, and restores the
// carry-forward stash with --index and post-restore digest verification.
func SyncMainWithCarryForward(ctx context.Context, workspace, defaultBranch string) ops.OperationResult {
	defaultBranch = strings.TrimSpace(defaultBranch)
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	if gates.ValidateBranchShortName(defaultBranch) != nil || gates.IsOptionLike(defaultBranch) {
		return syncRefuse("BRANCH_NAME_REJECTED", "default branch name failed validation", nil)
	}
	if !workspaceIsRepoTop(ctx, workspace) {
		return syncRefuse("WORKSPACE_NOT_REPO_TOP", "the workspace is not the top level of its git repository", nil)
	}
	chk, err := runGit(ctx, workspace, "check-ref-format", "--branch", defaultBranch)
	if err != nil || chk.ExitCode != 0 {
		return syncRefuse("CHECK_REF_FORMAT_REJECTED", "git check-ref-format rejected the default branch name", nil)
	}

	dirtyPaths, preDigests, err := collectDirtyCarryForwardPaths(workspace)
	if err != nil {
		return syncRefuse("WORKTREE_STATUS_FAILED", fmt.Sprintf("could not inspect worktree status: %v", err), nil)
	}

	var stashOID string
	if len(dirtyPaths) > 0 {
		var prevStashOID string
		if prevRes, perr := runGit(ctx, workspace, "rev-parse", "--verify", "-q", "refs/stash"); perr == nil && prevRes.ExitCode == 0 {
			prevStashOID = strings.TrimSpace(string(prevRes.Stdout))
		}
		stashArgs := append([]string{"--literal-pathspecs", "stash", "push", "-u", "-m", "gsd-sync-main-carry-forward", "--"}, dirtyPaths...)
		stashRes, serr := runGit(ctx, workspace, stashArgs...)
		if serr != nil || stashRes.ExitCode != 0 {
			return syncRefuse(CodeCarryForwardStashFailed, "git stash push failed on carry-forward paths", map[string]any{
				"paths": dirtyPaths,
			})
		}
		curRes, cerr := runGit(ctx, workspace, "rev-parse", "--verify", "-q", "refs/stash")
		if cerr != nil || curRes.ExitCode != 0 {
			return syncRefuse(CodeCarryForwardStashFailed, "could not resolve refs/stash after git stash push", nil)
		}
		stashOID = strings.TrimSpace(string(curRes.Stdout))
		if stashOID == "" || stashOID == prevStashOID {
			return syncRefuse(CodeCarryForwardStashFailed, "git stash push did not create a new stash entry", nil)
		}
	}

	swRes, err := runGit(ctx, workspace, "checkout", defaultBranch)
	if err != nil || swRes.ExitCode != 0 {
		if stashOID != "" {
			_, _ = runGit(ctx, workspace, "stash", "apply", "--index", stashOID)
		}
		return syncRefuse(CodeDefaultBranchSwitchFailed, fmt.Sprintf("git checkout %s failed (stash %s retained; recover with git stash apply --index %s)", defaultBranch, stashOID, stashOID), map[string]any{
			"stash_oid": stashOID,
		})
	}

	pullRes, err := runGit(ctx, workspace, "pull", "--ff-only", "origin", defaultBranch)
	if err != nil || pullRes.ExitCode != 0 {
		return syncRefuse(CodeDefaultBranchPullFailed, fmt.Sprintf("git pull --ff-only origin %s failed (stash %s retained; recover with git stash apply --index %s)", defaultBranch, stashOID, stashOID), map[string]any{
			"stash_oid": stashOID,
		})
	}

	if stashOID != "" {
		applyRes, aerr := runGit(ctx, workspace, "stash", "apply", "--index", stashOID)
		if aerr != nil || applyRes.ExitCode != 0 {
			return syncRefuse(CodeCarryForwardRestoreConflict, fmt.Sprintf("git stash apply --index %s failed; stash retained in refs/stash", stashOID), map[string]any{
				"stash_oid": stashOID,
				"paths":     dirtyPaths,
			})
		}
		for _, p := range dirtyPaths {
			post := capturePathDigests(ctx, workspace, p)
			pre := preDigests[p]
			if !verifyPostRestoreDigests(ctx, workspace, p, pre, post) {
				return syncRefuse(CodeCarryForwardDigestMismatch, fmt.Sprintf("post-restore digest mismatch on %s; stash %s retained", p, stashOID), map[string]any{
					"stash_oid": stashOID,
					"path":      p,
					"pre":       pre,
					"post":      post,
				})
			}
		}
		if topStash, terr := runGit(ctx, workspace, "rev-parse", "--verify", "-q", "refs/stash@{0}"); terr == nil && topStash.ExitCode == 0 && strings.TrimSpace(string(topStash.Stdout)) == stashOID {
			_, _ = runGit(ctx, workspace, "stash", "drop", "refs/stash@{0}")
		}
	}

	return ops.OperationResult{
		Outcome: OutcomeMainSynced,
		OK:      true,
		Message: fmt.Sprintf("synchronized %s and restored %d carry-forward path(s)", defaultBranch, len(dirtyPaths)),
		Data: map[string]any{
			"default_branch":       defaultBranch,
			"carry_forward_paths":  dirtyPaths,
			"carry_forward_count":  len(dirtyPaths),
			"transient_stash_used": stashOID != "",
		},
	}
}

// SyncMainSpec returns the registered operation spec for `git sync-main` (MCP: false).
func SyncMainSpec() ops.OperationSpec {
	return ops.OperationSpec{
		Namespace:   "git",
		Name:        "sync-main",
		Description: "Stash dirty carry-forward state, switch to the default branch, pull --ff-only from origin, and restore carry-forward state with --index.",
		Params: []ops.ParamSpec{
			{Name: "workspace", Type: ops.ParamString, Required: false, Description: "Optional workspace directory (defaults to current working directory)."},
			{Name: "default_branch", Type: ops.ParamString, Required: false, Description: "Optional default branch name (defaults to main)."},
		},
		MCP: false,
		Handler: func(ctx context.Context, params map[string]any) (ops.OperationResult, error) {
			ws, _ := params["workspace"].(string)
			if strings.TrimSpace(ws) == "" {
				var err error
				ws, err = os.Getwd()
				if err != nil {
					return ops.OperationResult{Outcome: OutcomeSyncRefused, OK: false, Code: "WORKSPACE_UNAVAILABLE", Message: "working directory could not be determined"}, nil
				}
			}
			branch, _ := params["default_branch"].(string)
			return SyncMainWithCarryForward(ctx, ws, branch), nil
		},
	}
}
