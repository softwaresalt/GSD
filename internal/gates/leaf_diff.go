package gates

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
)

// LeafPathState records a path's index and worktree state at dispatch.
type LeafPathState struct {
	IndexMode         string      `json:"index_mode"`
	IndexRawSHA256    string      `json:"index_raw_sha256"`
	WorktreeRawSHA256 string      `json:"worktree_raw_sha256"`
	FileMode          os.FileMode `json:"file_mode"`
	Size              int64       `json:"size"`
	Exists            bool        `json:"exists"`
	StatusCode        string      `json:"status_code"`
}

type LeafDispatchSnapshot struct {
	HeadSHA     string                   `json:"head_sha"`
	CapturePath string                   `json:"capture_path,omitempty"`
	Scope       string                   `json:"scope"`
	Paths       map[string]LeafPathState `json:"paths"`
}

type LeafDeltaReport struct {
	ChangedPaths []string `json:"changed_paths"`
}

func CaptureLeafDispatchSnapshot(workspace string) (*LeafDispatchSnapshot, error) {
	return captureLeafDispatchSnapshot(workspace, true)
}

// LoadLeafDispatchSnapshot safely reads and validates a captured leaf snapshot.
func LoadLeafDispatchSnapshot(workspace, snapshotPath string) (*LeafDispatchSnapshot, error) {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}
	resolved, err := ops.ResolveContainedPath(root, snapshotPath)
	if err != nil {
		return nil, fmt.Errorf("resolve leaf snapshot: %w", err)
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == "." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, errors.New("invalid leaf snapshot path")
	}
	rel = filepath.ToSlash(rel)
	info, err := os.Lstat(resolved)
	if err != nil || !info.Mode().IsRegular() || isReparsePoint(info) || info.Size() > 64<<20 {
		return nil, errors.New("leaf snapshot is missing, unsafe, or oversized")
	}
	state, err := ops.CaptureFilePreState(root, rel)
	if err != nil {
		return nil, fmt.Errorf("read leaf snapshot: %w", err)
	}
	if !state.Exists || state.Size > 64<<20 {
		return nil, errors.New("leaf snapshot read unavailable or oversized")
	}
	var snapshot LeafDispatchSnapshot
	if err := json.Unmarshal(state.RawBytes, &snapshot); err != nil {
		return nil, fmt.Errorf("decode leaf snapshot: %w", err)
	}
	if !validLeafHeadSHA(snapshot.HeadSHA) || snapshot.Scope != leafObservationScope || snapshot.Paths == nil ||
		snapshot.CapturePath != rel {
		return nil, errors.New("invalid or mismatched leaf snapshot")
	}
	if _, exists := snapshot.Paths[rel]; exists {
		return nil, errors.New("leaf snapshot path existed before capture")
	}
	after, err := ops.CaptureFilePreState(root, rel)
	if err != nil || !after.Exists || state.SHA256Hex != after.SHA256Hex || state.Mode != after.Mode {
		return nil, errors.New("leaf snapshot changed during load")
	}
	return &snapshot, nil
}

// PartitionLeafBaselineState classifies dirty/untracked pre-dispatch paths into
// sorted preservedTracked, preservedUntracked, and callerOperational slices.
func PartitionLeafBaselineState(pre *LeafDispatchSnapshot, callerOperationalPaths []string) (preservedTracked, preservedUntracked, callerOperational []string) {
	if pre == nil || len(pre.Paths) == 0 {
		return nil, nil, nil
	}
	normCaller := make([]string, 0, len(callerOperationalPaths))
	for _, p := range callerOperationalPaths {
		s := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(p)), "./"), "/")
		if s != "" {
			normCaller = append(normCaller, s)
		}
	}
	isCallerOperational := func(name string) bool {
		for _, exact := range []string{
			".backlogit/hooks_queue.jsonl",
			".backlog/hooks_queue.jsonl",
		} {
			if name == exact {
				return true
			}
		}
		for _, prefix := range []string{
			".backlogit/queue/",
			".backlogit/logs/",
			".backlogit/checkpoints/",
			".backlog/queue/",
			".backlog/logs/",
			".backlog/checkpoints/",
		} {
			if strings.HasPrefix(name, prefix) {
				return true
			}
		}
		for _, c := range normCaller {
			if name == c || strings.HasPrefix(name, c+"/") {
				return true
			}
		}
		return false
	}
	for name, state := range pre.Paths {
		if state.StatusCode == "" || state.FileMode.IsDir() {
			continue
		}
		if isCallerOperational(name) {
			callerOperational = append(callerOperational, name)
			continue
		}
		if state.StatusCode == "??" || state.StatusCode == "!!" {
			preservedUntracked = append(preservedUntracked, name)
			continue
		}
		preservedTracked = append(preservedTracked, name)
	}
	sort.Strings(preservedTracked)
	sort.Strings(preservedUntracked)
	sort.Strings(callerOperational)
	return preservedTracked, preservedUntracked, callerOperational
}

const leafObservationScope = "git-index-status-and-backlog/v3"

func captureLeafDispatchSnapshot(workspace string, requireCleanGitlinks bool) (*LeafDispatchSnapshot, error) {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return nil, err
	}
	reader := &FilesystemTopologyReaders{Workspace: root}
	status, err := reader.WorktreeStatus()
	if err != nil {
		return nil, err
	}
	head, err := carryForwardGit(root, 1024, "--no-optional-locks", "rev-parse", "--verify", "HEAD")
	if err != nil {
		return nil, err
	}
	raw, err := carryForwardGit(root, 32<<20, "--no-optional-locks", "ls-files", "--stage", "-z")
	if err != nil {
		return nil, err
	}
	if len(raw) > 32<<20 {
		return nil, errors.New("leaf index output too large")
	}
	type indexed struct{ path, oid string }
	var indexedPaths []indexed
	var gitlinks []string
	snapshot := &LeafDispatchSnapshot{HeadSHA: strings.TrimSpace(string(head)), Scope: leafObservationScope, Paths: map[string]LeafPathState{}}
	for _, entry := range strings.Split(string(raw), "\x00") {
		if entry == "" {
			continue
		}
		tab := strings.IndexByte(entry, '\t')
		if tab < 0 {
			return nil, errors.New("invalid git index record")
		}
		fields := strings.Fields(entry[:tab])
		name := entry[tab+1:]
		if len(fields) != 3 || fields[2] != "0" || !validLeafPath(name) {
			return nil, fmt.Errorf("invalid or unmerged index path %q", name)
		}
		if _, duplicate := snapshot.Paths[name]; duplicate {
			return nil, fmt.Errorf("duplicate index path %q", name)
		}
		state := LeafPathState{IndexMode: fields[0]}
		if fields[0] == "160000" {
			oid, err := hex.DecodeString(fields[1])
			if err != nil {
				return nil, fmt.Errorf("invalid gitlink object ID for %q", name)
			}
			state.IndexRawSHA256 = sha256Hex(oid)
			gitlinks = append(gitlinks, name)
		} else {
			indexedPaths = append(indexedPaths, indexed{name, fields[1]})
		}
		snapshot.Paths[name] = state
	}
	// Fetch index blob bytes in one Git process, preserving raw bytes.
	if len(indexedPaths) > 0 {
		var input strings.Builder
		for _, item := range indexedPaths {
			input.WriteString(item.oid)
			input.WriteByte('\n')
		}
		cmd := exec.Command("git", "--no-optional-locks", "cat-file", "--batch")
		cmd.Dir = root
		cmd.Stdin = strings.NewReader(input.String())
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		pipe, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		r := bufio.NewReader(pipe)
		var readErr error
		for _, item := range indexedPaths {
			header, err := r.ReadString('\n')
			if err != nil {
				readErr = err
				break
			}
			fields := strings.Fields(header)
			if len(fields) != 3 || fields[0] != item.oid || fields[1] != "blob" {
				readErr = fmt.Errorf("invalid index blob header %q", strings.TrimSpace(header))
				break
			}
			size, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil || size < 0 || size > 256<<20 {
				readErr = fmt.Errorf("invalid index blob size for %q", item.path)
				break
			}
			h := sha256.New()
			if _, err := io.CopyN(h, r, size); err != nil {
				readErr = err
				break
			}
			delimiter, err := r.ReadByte()
			if err != nil || delimiter != '\n' {
				readErr = fmt.Errorf("invalid blob delimiter for %q", item.path)
				break
			}
			state := snapshot.Paths[item.path]
			state.IndexRawSHA256 = hex.EncodeToString(h.Sum(nil))
			snapshot.Paths[item.path] = state
		}
		if readErr != nil {
			_ = pipe.Close()
		}
		waitErr := cmd.Wait()
		if readErr != nil {
			return nil, fmt.Errorf("read index blobs: %w", readErr)
		}
		if waitErr != nil {
			return nil, fmt.Errorf("read index blobs: %w: %s", waitErr, stderr.String())
		}
	}
	for _, entry := range status {
		if !validLeafPath(entry.Path) {
			return nil, fmt.Errorf("invalid status path %q", entry.Path)
		}
		if _, tracked := snapshot.Paths[entry.Path]; !tracked && !isLeafBacklogPath(entry.Path) && excludedLeafRuntimePath(entry.Path) {
			continue
		}
		state := snapshot.Paths[entry.Path]
		if state.StatusCode != "" {
			return nil, fmt.Errorf("ambiguous status path %q", entry.Path)
		}
		state.StatusCode = string([]byte{entry.Index, entry.Worktree})
		snapshot.Paths[entry.Path] = state
	}
	if err := addLeafBacklogPaths(root, snapshot); err != nil {
		return nil, err
	}
	// A status-only gitlink digest cannot distinguish further edits to an
	// already-dirty file. Refuse such a pre-dispatch baseline instead of
	// silently missing a subsequent leaf mutation.
	for _, name := range gitlinks {
		full := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Lstat(full)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() || isReparsePoint(info) {
			return nil, fmt.Errorf("unsafe gitlink %q", name)
		}
		digest, dirty, err := leafGitlinkDigest(root, full)
		if err != nil {
			return nil, err
		}
		if requireCleanGitlinks && dirty {
			return nil, fmt.Errorf("dirty gitlink cannot be baselined safely: %s", name)
		}
		state := snapshot.Paths[name]
		state.Exists, state.FileMode = true, info.Mode()
		state.WorktreeRawSHA256 = digest
		snapshot.Paths[name] = state
	}
	for name, state := range snapshot.Paths {
		parent := path.Dir(name)
		if parent != "." && !pathNoLinks(root, parent+"/__leaf_probe__") {
			return nil, fmt.Errorf("unsafe leaf snapshot path %q", name)
		}
		full := filepath.Join(root, filepath.FromSlash(name))
		info, err := os.Lstat(full)
		if errors.Is(err, os.ErrNotExist) {
			snapshot.Paths[name] = state
			continue
		}
		if err != nil {
			return nil, err
		}
		if state.IndexMode == "160000" && info.IsDir() && !isReparsePoint(info) {
			snapshot.Paths[name] = state
			continue
		}
		if isLeafBacklogPath(name) && info.IsDir() && !isReparsePoint(info) && state.IndexMode == "" {
			state.Exists, state.FileMode = true, info.Mode()
			snapshot.Paths[name] = state
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || isReparsePoint(info) {
			target, err := os.Readlink(full)
			if err != nil {
				return nil, err
			}
			state.Exists, state.Size, state.FileMode = true, info.Size(), info.Mode()
			state.WorktreeRawSHA256 = sha256Hex([]byte(target))
			snapshot.Paths[name] = state
			continue
		}
		if !info.Mode().IsRegular() || isReparsePoint(info) {
			return nil, fmt.Errorf("non-regular leaf snapshot path %q", name)
		}
		f, err := os.Open(full)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		_, readErr := io.Copy(h, f)
		closeErr := f.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		state.Exists, state.Size, state.FileMode = true, info.Size(), info.Mode()
		state.WorktreeRawSHA256 = hex.EncodeToString(h.Sum(nil))
		snapshot.Paths[name] = state
	}
	return snapshot, nil
}

func ComputeLeafDelta(workspace string, pre *LeafDispatchSnapshot) (*LeafDeltaReport, error) {
	return computeLeafDeltaAtHead(workspace, pre, "")
}

// ComputeLeafDeltaAtHead verifies a pre-edit snapshot against a specific
// descendant commit while retaining the strict current-state delta checks.
func ComputeLeafDeltaAtHead(workspace string, pre *LeafDispatchSnapshot, committedHead string) (*LeafDeltaReport, error) {
	committedHead = strings.TrimSpace(committedHead)
	if committedHead == "" {
		return nil, errors.New("committed leaf HEAD is required")
	}
	return computeLeafDeltaAtHead(workspace, pre, committedHead)
}

func computeLeafDeltaAtHead(workspace string, pre *LeafDispatchSnapshot, committedHead string) (*LeafDeltaReport, error) {
	if pre == nil || pre.HeadSHA == "" || pre.Scope != leafObservationScope || pre.Paths == nil {
		return nil, errors.New("invalid leaf dispatch snapshot")
	}
	var expectedHead string
	if committedHead != "" {
		resolved, err := carryForwardGit(workspace, 1024, "--no-optional-locks", "rev-parse", "--verify", "--end-of-options", committedHead+"^{commit}")
		if err != nil {
			return nil, fmt.Errorf("resolve committed leaf HEAD: %w", err)
		}
		expectedHead = strings.TrimSpace(string(resolved))
		if _, err := carryForwardGit(workspace, 1024, "--no-optional-locks", "merge-base", "--is-ancestor", pre.HeadSHA, expectedHead); err != nil {
			return nil, errors.New("leaf committed HEAD is not a descendant of snapshot HEAD")
		}
	}
	post, err := captureLeafDispatchSnapshot(workspace, false)
	if err != nil {
		return nil, err
	}
	if expectedHead != "" && post.HeadSHA != expectedHead {
		return nil, errors.New("leaf committed HEAD changed during verification")
	}
	if expectedHead == "" && pre.HeadSHA != post.HeadSHA {
		return nil, errors.New("leaf dispatch HEAD changed")
	}
	changed := map[string]bool{}
	for name, before := range pre.Paths {
		if !validLeafPath(name) {
			return nil, fmt.Errorf("invalid snapshot path %q", name)
		}
		if after, ok := post.Paths[name]; !ok || before != after {
			changed[name] = true
		}
	}
	for name, after := range post.Paths {
		if before, ok := pre.Paths[name]; !ok || before != after {
			changed[name] = true
		}
	}
	result := &LeafDeltaReport{ChangedPaths: make([]string, 0, len(changed))}
	for name := range changed {
		result.ChangedPaths = append(result.ChangedPaths, name)
	}
	sort.Strings(result.ChangedPaths)
	return result, nil
}

func VerifyLeafSurfaceBounds(delta *LeafDeltaReport, allowedLeafPaths []string, allowProductionDelta bool) TopologyCheck {
	check := TopologyCheck{Name: "leaf_surface_bounds", Status: "passed", Details: map[string]any{}}
	if delta == nil {
		check.Status, check.Token, check.Message = "blocked", "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE", "leaf delta is unavailable"
		return check
	}
	for _, candidate := range allowedLeafPaths {
		if !validLeafPath(strings.TrimSuffix(candidate, "/")) {
			check.Status, check.Token, check.Message = "blocked", "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE", "invalid leaf surface path"
			return check
		}
	}
	var outside []string
	for _, name := range delta.ChangedPaths {
		allowed, exact := false, false
		for _, candidate := range allowedLeafPaths {
			candidate = strings.TrimSuffix(candidate, "/")
			if name == candidate {
				allowed, exact = true, true
			} else if strings.HasPrefix(name, candidate+"/") {
				allowed = true
			}
		}
		// In RED, a directory allowance admits test files only; a production
		// stub must be explicitly named in the leaf surface.
		testFile := strings.HasSuffix(name, "_test.go") || strings.HasPrefix(path.Base(name), "test_") || strings.HasSuffix(name, "_test.py")
		if !validLeafPath(name) || isLeafBacklogPath(name) || !allowed || (!allowProductionDelta && !exact && !testFile) {
			outside = append(outside, name)
		}
	}
	check.Details["outside_paths"] = outside
	if len(outside) > 0 {
		check.Status, check.Token = "blocked", "RED_DELIVERABLE_DELTA_OUT_OF_SURFACE"
		check.Message = "leaf changed paths outside the authorized surface"
	} else {
		check.Message = "leaf changes remain within the authorized surface"
	}
	return check
}

func validLeafPath(name string) bool {
	return name != "" && name != "." && !strings.ContainsAny(name, "\\\x00") &&
		!strings.Contains(name, ":") && !path.IsAbs(name) && path.Clean(name) == name &&
		name != ".." && !strings.HasPrefix(name, "../")
}

func validLeafHeadSHA(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

func excludedLeafRuntimePath(name string) bool {
	for _, prefix := range []string{".engram", ".kbdb", ".bin", ".proof-scratch", ".copilot", "tools/mcp/node_modules", ".gsd/runtime"} {
		if name == prefix || strings.HasPrefix(name, prefix+"/") {
			return true
		}
	}
	base := strings.ToLower(path.Base(name))
	return strings.HasSuffix(base, ".lock") || strings.Contains(base, ".db")
}

func isLeafBacklogPath(name string) bool {
	top, _, _ := strings.Cut(name, "/")
	for _, root := range backlogroot.CandidateNames {
		if strings.EqualFold(top, root) {
			return true
		}
	}
	return false
}

// Backlog files outside Git's status still belong to the leaf observation set.
func addLeafBacklogPaths(workspace string, snapshot *LeafDispatchSnapshot) error {
	for _, name := range backlogroot.CandidateNames {
		dir := filepath.Join(workspace, name)
		err := filepath.WalkDir(dir, func(full string, entry os.DirEntry, err error) error {
			if full == dir {
				if errors.Is(err, os.ErrNotExist) {
					return nil
				}
				if err != nil || !entry.IsDir() || backlogroot.IsSymlinkOrReparsePoint(full) {
					return fmt.Errorf("unsafe backlog observation directory %q: %v", dir, err)
				}
			}
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(workspace, full)
			rel = filepath.ToSlash(rel)
			if err != nil || !validLeafPath(rel) {
				return fmt.Errorf("invalid backlog observation path %q", full)
			}
			if _, exists := snapshot.Paths[rel]; !exists {
				snapshot.Paths[rel] = LeafPathState{StatusCode: "!!"}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func leafGitlinkDigest(workspace, dir string) (string, bool, error) {
	dotgit := filepath.Join(dir, ".git")
	info, err := os.Lstat(dotgit)
	if errors.Is(err, os.ErrNotExist) {
		entries, err := os.ReadDir(dir)
		if err != nil || len(entries) != 0 {
			return "", false, fmt.Errorf("uninitialized gitlink is not empty: %s", dir)
		}
		return sha256Hex([]byte("uninitialized")), false, nil
	}
	if err != nil || isReparsePoint(info) || (!info.IsDir() && !info.Mode().IsRegular()) {
		return "", false, fmt.Errorf("unsafe gitlink metadata: %s", dir)
	}
	if info.Mode().IsRegular() {
		if info.Size() > 4096 {
			return "", false, fmt.Errorf("oversized gitlink metadata: %s", dir)
		}
		raw, err := os.ReadFile(dotgit)
		value := strings.TrimSpace(string(raw))
		if err != nil || !strings.HasPrefix(value, "gitdir: ") {
			return "", false, fmt.Errorf("invalid gitlink metadata: %s", dir)
		}
		gitdir := strings.TrimPrefix(value, "gitdir: ")
		if !filepath.IsAbs(gitdir) {
			gitdir = filepath.Join(dir, gitdir)
		}
		if _, err := ops.ResolveContainedPath(workspace, gitdir); err != nil {
			return "", false, fmt.Errorf("gitlink metadata escapes workspace: %w", err)
		}
	}
	top, err := carryForwardGit(dir, 4096, "--no-optional-locks", "rev-parse", "--show-toplevel")
	if err != nil || len(top) > 4096 {
		return "", false, fmt.Errorf("cannot resolve gitlink root: %s", dir)
	}
	a, aerr := os.Stat(strings.TrimSpace(string(top)))
	b, berr := os.Stat(dir)
	if aerr != nil || berr != nil || !os.SameFile(a, b) {
		return "", false, fmt.Errorf("gitlink root mismatch: %s", dir)
	}
	head, err := carryForwardGit(dir, 1024, "--no-optional-locks", "rev-parse", "--verify", "HEAD")
	if err != nil || len(head) > 1024 {
		return "", false, fmt.Errorf("cannot read gitlink HEAD: %s", dir)
	}
	status, err := carryForwardGit(dir, 16<<20, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil || len(status) > 16<<20 {
		return "", false, fmt.Errorf("cannot read gitlink status: %s", dir)
	}
	data := append(append([]byte(nil), head...), 0)
	data = append(data, status...)
	return sha256Hex(data), len(status) != 0, nil
}
