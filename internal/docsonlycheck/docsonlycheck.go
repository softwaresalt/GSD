// Package docsonlycheck implements the verification-gated docs-only task route checker (216-F / 042-DL).
package docsonlycheck

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/artifactschema"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

// Constants for docs-only check.
const (
	SchemaVersion = "1.0.0"
	gitTimeout    = 60 * time.Second
	deferredToken = "DEFERRED SCOPE EXPANSION"
)

var (
	alwaysDeniedRoots = map[string]bool{
		".github":   true,
		".gsd":      true,
		"templates": true,
		"schemas":   true,
		"scripts":   true,
		"src":       true,
		"tests":     true,
	}
	deniedNameSuffixes = []string{".agent.md", ".instructions.md", ".prompt.md", ".chatmode.md"}
	deniedNames        = map[string]bool{
		"skill.md":                true,
		"agents.md":               true,
		"claude.md":               true,
		"copilot-instructions.md": true,
		"workflow-policies.md":    true,
	}
	frontmatterRe = regexp.MustCompile(`(?s)\A---[ \t]*\r?\n(?:(.*?)\r?\n)?---[ \t]*(?:\r?\n|\z)`)
	mutableKeys   = map[string]bool{
		"status":          true,
		"updated_at":      true,
		"commit":          true,
		"archived_from":   true,
		"archived_status": true,
	}
	mutableCustomFields = map[string]bool{"harness_status": true}
	routeLabels         = map[string]bool{
		"harness-verification-gated": true,
		"harness-ready":              true,
	}
	idRe = regexp.MustCompile(`\A[A-Za-z0-9]+(?:[.\-][A-Za-z0-9]+)*\z`)
)

// DocsOnlyError represents an invalid input, record corruption, or git failure (exit 2).
type DocsOnlyError struct {
	Message string
}

func (e *DocsOnlyError) Error() string { return e.Message }

// Violation is one rule violation naming the offending path.
type Violation struct {
	Rule       string `json:"rule"`
	Path       string `json:"path"`
	Message    string `json:"message"`
	CheckClass string `json:"class"`
}

// ToMap converts Violation to a JSON-compatible map.
func (v Violation) ToMap() map[string]string {
	cls := v.CheckClass
	if cls == "" {
		cls = "implementation"
	}
	return map[string]string{
		"rule":    v.Rule,
		"path":    v.Path,
		"message": v.Message,
		"class":   cls,
	}
}

// CheckResult is the outcome of one check: pass (0), violation (1), or error (2).
type CheckResult struct {
	Phase      string
	Violations []Violation
	Errors     []string
	Record     map[string]any
}

// Status returns "error", "violation", or "pass".
func (r CheckResult) Status() string {
	if len(r.Errors) > 0 {
		return "error"
	}
	if len(r.Violations) > 0 {
		return "violation"
	}
	return "pass"
}

// ExitCode returns 0 for pass, 1 for violation, 2 for error.
func (r CheckResult) ExitCode() int {
	switch r.Status() {
	case "pass":
		return 0
	case "violation":
		return 1
	default:
		return 2
	}
}

// Entry is one changed path with its independent index-layer and working-tree-layer fingerprints.
type Entry struct {
	Path                       string
	Index                      *string
	Worktree                   *string
	BodySHA256                 *string
	ProtectedFrontmatterSHA256 *string
}

// ToMap converts Entry to a JSON-compatible map.
func (e Entry) ToMap() map[string]any {
	var idx, wt any
	if e.Index != nil {
		idx = *e.Index
	}
	if e.Worktree != nil {
		wt = *e.Worktree
	}
	m := map[string]any{
		"path":     e.Path,
		"index":    idx,
		"worktree": wt,
	}
	if e.BodySHA256 != nil {
		m["body_sha256"] = *e.BodySHA256
		if e.ProtectedFrontmatterSHA256 != nil {
			m["protected_frontmatter_sha256"] = *e.ProtectedFrontmatterSHA256
		} else {
			m["protected_frontmatter_sha256"] = nil
		}
	}
	return m
}

// Snapshot holds HEAD plus every changed path keyed by its repository-relative POSIX path.
type Snapshot struct {
	HeadSHA string
	Entries map[string]Entry
}

func sanitizedGitEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		upper := strings.ToUpper(k)
		if strings.HasPrefix(upper, "GIT_CONFIG") {
			continue
		}
		switch upper {
		case "GIT_DIR",
			"GIT_WORK_TREE",
			"GIT_INDEX_FILE",
			"GIT_COMMON_DIR",
			"GIT_NAMESPACE",
			"GIT_OBJECT_DIRECTORY",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES",
			"GIT_CEILING_DIRECTORIES",
			"GIT_DISCOVERY_ACROSS_FILESYSTEM",
			"GIT_PREFIX":
			continue
		}
		out = append(out, kv)
	}
	return out
}

func runGit(repoRoot string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	fullArgs := append([]string{"--no-optional-locks", "-C", repoRoot}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Env = sanitizedGitEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, &DocsOnlyError{Message: fmt.Sprintf("GIT_FAILURE: git %s exited %d", args[0], exitErr.ExitCode())}
		}
		return nil, &DocsOnlyError{Message: "GIT_FAILURE: SubprocessError"}
	}
	return stdout.Bytes(), nil
}

func decodeUTF8(raw []byte) (string, error) {
	if !utf8.Valid(raw) {
		return "", &DocsOnlyError{Message: "GIT_FAILURE: non-UTF-8 path or output"}
	}
	return string(raw), nil
}

func nameStatusPaths(raw []byte) ([]string, error) {
	text, err := decodeUTF8(raw)
	if err != nil {
		return nil, err
	}
	tokens := strings.Split(text, "\x00")
	if len(tokens) > 0 && tokens[len(tokens)-1] == "" {
		tokens = tokens[:len(tokens)-1]
	}
	if len(tokens)%2 != 0 {
		return nil, &DocsOnlyError{Message: "GIT_FAILURE: malformed name-status output"}
	}
	var paths []string
	for i := 0; i+1 < len(tokens); i += 2 {
		status, p := tokens[i], tokens[i+1]
		if strings.HasPrefix(status, "U") {
			return nil, &DocsOnlyError{Message: fmt.Sprintf("GIT_FAILURE: unmerged path %s", p)}
		}
		paths = append(paths, p)
	}
	return paths, nil
}

func indexEntries(repoRoot string) (map[string]string, error) {
	raw, err := runGit(repoRoot, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	text, err := decodeUTF8(raw)
	if err != nil {
		return nil, err
	}
	entries := make(map[string]string)
	for _, rec := range strings.Split(text, "\x00") {
		if rec == "" {
			continue
		}
		meta, p, ok := strings.Cut(rec, "\t")
		if !ok {
			continue
		}
		parts := strings.Split(meta, " ")
		if len(parts) < 3 {
			continue
		}
		mode, blob, stage := parts[0], parts[1], parts[2]
		if stage != "0" {
			return nil, &DocsOnlyError{Message: fmt.Sprintf("GIT_FAILURE: unmerged path %s", p)}
		}
		entries[p] = fmt.Sprintf("%s %s", mode, blob)
	}
	return entries, nil
}

// LFSha256 computes the SHA-256 hex digest of data after normalizing CRLF to LF.
func LFSha256(data []byte) string {
	norm := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	sum := sha256.Sum256(norm)
	return hex.EncodeToString(sum[:])
}

// FrontmatterFingerprints returns the SHA-256 of the raw body and of the protected frontmatter.
func FrontmatterFingerprints(path string, data []byte) (string, string, error) {
	if !utf8.Valid(data) {
		return "", "", &DocsOnlyError{Message: fmt.Sprintf("FRONTMATTER_UNPARSEABLE: %s: not UTF-8", path)}
	}
	text := string(data)
	loc := frontmatterRe.FindStringSubmatchIndex(text)
	if loc == nil {
		return "", "", &DocsOnlyError{Message: fmt.Sprintf("FRONTMATTER_UNPARSEABLE: %s: no frontmatter block", path)}
	}
	var fmBlock string
	if loc[2] >= 0 && loc[3] >= 0 {
		fmBlock = text[loc[2]:loc[3]]
	}
	var loaded any
	if err := yaml.Unmarshal([]byte(fmBlock), &loaded); err != nil {
		return "", "", &DocsOnlyError{Message: fmt.Sprintf("FRONTMATTER_UNPARSEABLE: %s: invalid YAML", path)}
	}
	if loaded == nil {
		loaded = map[string]any{}
	}
	meta, ok := loaded.(map[string]any)
	if !ok {
		return "", "", &DocsOnlyError{Message: fmt.Sprintf("FRONTMATTER_UNPARSEABLE: %s: frontmatter is not a mapping", path)}
	}

	protected := make(map[string]any)
	for k, v := range meta {
		if !mutableKeys[k] {
			protected[k] = v
		}
	}
	artifactschema.DropDefault(protected)
	if labels, ok := protected["labels"].([]any); ok {
		var kept []any
		for _, item := range labels {
			if s, isStr := item.(string); isStr && routeLabels[s] {
				continue
			}
			kept = append(kept, item)
		}
		if len(kept) > 0 {
			protected["labels"] = kept
		} else {
			delete(protected, "labels")
		}
	}
	if custom, ok := protected["custom_fields"].(map[string]any); ok {
		keptCustom := make(map[string]any)
		for k, v := range custom {
			if !mutableCustomFields[k] {
				keptCustom[k] = v
			}
		}
		if len(keptCustom) > 0 {
			protected["custom_fields"] = keptCustom
		} else {
			delete(protected, "custom_fields")
		}
	}

	canonical, err := json.Marshal(protected)
	if err != nil {
		return "", "", &DocsOnlyError{Message: fmt.Sprintf("FRONTMATTER_UNPARSEABLE: %s: %v", path, err)}
	}
	bodyText := text[loc[1]:]
	return LFSha256([]byte(bodyText)), LFSha256(canonical), nil
}

var (
	testHookBeforeWorktreeLeafLstat func(relPath string)
	testHookAfterWorktreeLstat      func(relPath string)
)

const maxContainedWorktreeFileBytes int64 = 256 << 20

func readRegularWorktreeFile(root, rel string) ([]byte, os.FileInfo, error) {
	normRel, nerr := normalizeRelPath(rel, "worktree path")
	if nerr != nil {
		return nil, nil, &DocsOnlyError{Message: "INVALID_INPUT: " + nerr.Error()}
	}
	if linkInPath(root, normRel) {
		return nil, nil, &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is or sits under a symlink or reparse point", normRel)}
	}
	wsRoot, err := os.OpenRoot(root)
	if err != nil {
		return nil, nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %v", err)}
	}
	defer func() { _ = wsRoot.Close() }()

	if testHookBeforeWorktreeLeafLstat != nil {
		testHookBeforeWorktreeLeafLstat(normRel)
	}
	lstatInfo, err := wsRoot.Lstat(normRel)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, os.ErrNotExist
		}
		return nil, nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %v", err)}
	}
	fullPath := filepath.Join(root, filepath.FromSlash(normRel))
	if !lstatInfo.Mode().IsRegular() || lstatInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(fullPath) {
		return nil, nil, &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is not a regular file", normRel)}
	}
	if testHookAfterWorktreeLstat != nil {
		testHookAfterWorktreeLstat(normRel)
	}
	raw, fStatInfo, err := safefs.ReadContainedReviewFile(root, normRel, maxContainedWorktreeFileBytes)
	if err != nil {
		return nil, nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %v", err)}
	}
	if !fStatInfo.Mode().IsRegular() || fStatInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !os.SameFile(lstatInfo, fStatInfo) {
		return nil, nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %s changed identity during open", normRel)}
	}
	postInfo, err := wsRoot.Lstat(normRel)
	if err != nil || !postInfo.Mode().IsRegular() || postInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !os.SameFile(fStatInfo, postInfo) {
		return nil, nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %s changed identity during read", normRel)}
	}
	return raw, fStatInfo, nil
}

func worktreeEntry(repoRoot, relPath string) (*string, error) {
	normRel, nerr := normalizeRelPath(relPath, "worktree path")
	if nerr != nil {
		return nil, &DocsOnlyError{Message: "INVALID_INPUT: " + nerr.Error()}
	}
	if dir := filepath.ToSlash(filepath.Dir(normRel)); dir != "." && dir != "" && linkInPath(repoRoot, dir) {
		s := "other"
		return &s, nil
	}
	fullPath := filepath.Join(repoRoot, filepath.FromSlash(normRel))
	if backlogroot.IsSymlinkOrReparsePoint(fullPath) {
		target, err := os.Readlink(fullPath)
		if err != nil {
			return nil, &DocsOnlyError{Message: "IO_FAILURE: OSError"}
		}
		sum := sha256.Sum256([]byte(target))
		s := "symlink " + hex.EncodeToString(sum[:])
		return &s, nil
	}
	wsRoot, err := os.OpenRoot(repoRoot)
	if err != nil {
		return nil, &DocsOnlyError{Message: "IO_FAILURE: OSError"}
	}
	defer func() { _ = wsRoot.Close() }()

	if testHookBeforeWorktreeLeafLstat != nil {
		testHookBeforeWorktreeLeafLstat(normRel)
	}
	info, err := wsRoot.Lstat(normRel)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, &DocsOnlyError{Message: "IO_FAILURE: OSError"}
	}
	if info.Mode().IsRegular() && info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !backlogroot.IsSymlinkOrReparsePoint(fullPath) {
		if testHookAfterWorktreeLstat != nil {
			testHookAfterWorktreeLstat(normRel)
		}
		raw, fStatInfo, err := safefs.ReadContainedReviewFile(repoRoot, normRel, maxContainedWorktreeFileBytes)
		if err != nil {
			return nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %v", err)}
		}
		if !fStatInfo.Mode().IsRegular() || fStatInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !os.SameFile(info, fStatInfo) {
			return nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %s changed identity during open", normRel)}
		}
		postInfo, err := wsRoot.Lstat(normRel)
		if err != nil || !postInfo.Mode().IsRegular() || postInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !os.SameFile(fStatInfo, postInfo) {
			return nil, &DocsOnlyError{Message: fmt.Sprintf("IO_FAILURE: %s changed identity during read", normRel)}
		}
		mode := "100644"
		if info.Mode()&0o100 != 0 {
			mode = "100755"
		}
		s := fmt.Sprintf("%s %s", mode, LFSha256(raw))
		return &s, nil
	}
	s := "other"
	return &s, nil
}

func unfingerprintable(entry Entry) bool {
	if entry.Worktree != nil && *entry.Worktree == "other" {
		return true
	}
	if entry.Index != nil && strings.HasPrefix(*entry.Index, "160000 ") {
		return entry.Worktree == nil || !strings.HasPrefix(*entry.Worktree, "160000 ")
	}
	return false
}

const maxSubmoduleDepth = 8

// GitlinkWorktreeFingerprint returns the worktree fingerprint for a clean submodule.
func GitlinkWorktreeFingerprint(repoRoot, relPath string) (string, bool) {
	return gitlinkWorktreeFingerprintDepth(repoRoot, relPath, 0)
}

func gitlinkWorktreeFingerprintDepth(repoRoot, relPath string, depth int) (string, bool) {
	if depth >= maxSubmoduleDepth {
		return "", false
	}
	if _, err := normalizeRelPath(relPath, "gitlink"); err != nil || linkInPath(repoRoot, relPath) {
		return "", false
	}
	submodule := filepath.Join(repoRoot, filepath.FromSlash(relPath))
	info, err := os.Stat(submodule)
	if err != nil || !info.IsDir() {
		return "", false
	}
	top, err := runGit(submodule, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", false
	}
	topInfo, err := os.Stat(strings.TrimSpace(string(top)))
	if err != nil || !os.SameFile(info, topInfo) {
		return "", false
	}
	status, err := runGit(submodule, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--ignore-submodules=none")
	if err != nil || len(status) != 0 {
		return "", false
	}
	hidden, err := newlyIgnoredPaths(submodule)
	if err != nil || len(hidden) > 0 {
		return "", false
	}
	stageRaw, err := runGit(submodule, "ls-files", "--stage", "-z")
	if err != nil {
		return "", false
	}
	stageText, err := decodeUTF8(stageRaw)
	if err != nil {
		return "", false
	}
	for _, rec := range strings.Split(stageText, "\x00") {
		if rec == "" {
			continue
		}
		meta, childPath, hasTab := strings.Cut(rec, "\t")
		if !hasTab {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 || fields[0] != "160000" {
			continue
		}
		childFP, ok := gitlinkWorktreeFingerprintDepth(submodule, childPath, depth+1)
		if !ok || childFP != "160000 "+fields[1] {
			return "", false
		}
	}
	head, err := runGit(submodule, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", false
	}
	sha := strings.TrimSpace(string(head))
	if len(sha) != 40 && len(sha) != 64 {
		return "", false
	}
	if _, err := hex.DecodeString(sha); err != nil {
		return "", false
	}
	return "160000 " + sha, true
}

func fingerprintedEntry(root string, entry Entry) (Entry, error) {
	if entry.Worktree == nil || !strings.HasSuffix(strings.ToLower(entry.Path), ".md") || *entry.Worktree == "other" || strings.HasPrefix(*entry.Worktree, "symlink") {
		return entry, nil
	}
	raw, _, err := readRegularWorktreeFile(root, entry.Path)
	if err != nil {
		return entry, err
	}
	body, prot, err := FrontmatterFingerprints(entry.Path, raw)
	if err != nil {
		return entry, err
	}
	entry.BodySHA256 = &body
	entry.ProtectedFrontmatterSHA256 = &prot
	return entry, nil
}

// TakeSnapshot returns HEAD and every changed path with independent index and working-tree entries.
func TakeSnapshot(repoRoot string, backlogRoot *string) (Snapshot, error) {
	info, err := os.Stat(repoRoot)
	if err != nil || !info.IsDir() {
		return Snapshot{}, &DocsOnlyError{Message: "INVALID_INPUT: repository root is not a directory"}
	}
	headRaw, err := runGit(repoRoot, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return Snapshot{}, err
	}
	headText, err := decodeUTF8(headRaw)
	if err != nil {
		return Snapshot{}, err
	}
	head := strings.TrimSpace(headText)

	changedSet := make(map[string]bool)
	cachedRaw, err := runGit(repoRoot, "diff", "--cached", "--ignore-submodules=none", "--name-status", "--no-renames", "-z", "HEAD")
	if err != nil {
		return Snapshot{}, err
	}
	cachedPaths, err := nameStatusPaths(cachedRaw)
	if err != nil {
		return Snapshot{}, err
	}
	for _, p := range cachedPaths {
		changedSet[p] = true
	}

	wtRaw, err := runGit(repoRoot, "diff", "--ignore-submodules=none", "--name-status", "--no-renames", "-z")
	if err != nil {
		return Snapshot{}, err
	}
	wtPaths, err := nameStatusPaths(wtRaw)
	if err != nil {
		return Snapshot{}, err
	}
	for _, p := range wtPaths {
		changedSet[p] = true
	}

	untrackedRaw, err := runGit(repoRoot, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return Snapshot{}, err
	}
	untrackedText, err := decodeUTF8(untrackedRaw)
	if err != nil {
		return Snapshot{}, err
	}
	for _, p := range strings.Split(untrackedText, "\x00") {
		if p != "" {
			changedSet[p] = true
		}
	}

	var idxMap map[string]string
	if len(changedSet) > 0 {
		idxMap, err = indexEntries(repoRoot)
		if err != nil {
			return Snapshot{}, err
		}
	}

	var sortedPaths []string
	for p := range changedSet {
		sortedPaths = append(sortedPaths, p)
	}
	sort.Strings(sortedPaths)

	entries := make(map[string]Entry, len(sortedPaths))
	for _, p := range sortedPaths {
		var idxPtr *string
		if v, ok := idxMap[p]; ok {
			val := v
			idxPtr = &val
		}
		wtPtr, err := worktreeEntry(repoRoot, p)
		if err != nil {
			return Snapshot{}, err
		}
		if idxPtr != nil && strings.HasPrefix(*idxPtr, "160000 ") && wtPtr != nil && *wtPtr == "other" {
			if fingerprint, ok := GitlinkWorktreeFingerprint(repoRoot, p); ok {
				wtPtr = &fingerprint
			}
		}
		entries[p] = Entry{Path: p, Index: idxPtr, Worktree: wtPtr}
	}

	if backlogRoot != nil {
		prefix := strings.ToLower(*backlogRoot) + "/"
		for p, entry := range entries {
			if strings.HasPrefix(strings.ToLower(p), prefix) {
				fp, err := fingerprintedEntry(repoRoot, entry)
				if err != nil {
					return Snapshot{}, err
				}
				entries[p] = fp
			}
		}
	}

	return Snapshot{HeadSHA: head, Entries: entries}, nil
}

func normalizeRelPath(raw, label string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("%s is empty or not a string", label)
	}
	if strings.ContainsAny(raw, "\x00\\:") {
		return "", fmt.Errorf("%s contains a backslash, colon or NUL", label)
	}
	if strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("%s is absolute", label)
	}
	for _, seg := range strings.Split(raw, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("%s has an empty, dot or dotdot segment", label)
		}
	}
	return raw, nil
}

func linkInPath(root, rel string) bool {
	cur := root
	for _, seg := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, seg)
		if backlogroot.IsSymlinkOrReparsePoint(cur) {
			return true
		}
		if _, err := os.Lstat(cur); err != nil {
			return !os.IsNotExist(err)
		}
	}
	return false
}

func isDeniedPath(relLower, backlogLower string) bool {
	first, _, _ := strings.Cut(relLower, "/")
	if alwaysDeniedRoots[first] {
		return true
	}
	if relLower == backlogLower || strings.HasPrefix(relLower, backlogLower+"/") {
		return true
	}
	name := relLower
	if idx := strings.LastIndex(relLower, "/"); idx >= 0 {
		name = relLower[idx+1:]
	}
	if deniedNames[name] {
		return true
	}
	for _, suf := range deniedNameSuffixes {
		if strings.HasSuffix(name, suf) {
			return true
		}
	}
	return false
}

func ownedViolations(root string, owned []string, docsRoot, backlogRoot string) []Violation {
	docsLower := strings.ToLower(docsRoot)
	backlogLower := strings.ToLower(backlogRoot)
	var found []Violation
	for _, raw := range owned {
		rel, err := normalizeRelPath(raw, "owned path")
		if err != nil {
			found = append(found, Violation{Rule: "INVALID_PATH", Path: raw, Message: err.Error(), CheckClass: "implementation"})
			continue
		}
		lower := strings.ToLower(rel)
		if isDeniedPath(lower, backlogLower) || isDeniedPath(docsLower, backlogLower) {
			found = append(found, Violation{Rule: "DENY_LIST", Path: rel, Message: "owned path is on the deny list, which overrides the docs root", CheckClass: "implementation"})
			continue
		}
		if !strings.HasPrefix(lower, docsLower+"/") {
			found = append(found, Violation{Rule: "OUTSIDE_DOCS_ROOT", Path: rel, Message: fmt.Sprintf("owned path is not under the docs root %s", docsRoot), CheckClass: "implementation"})
			continue
		}
		if !strings.HasSuffix(lower, ".md") {
			found = append(found, Violation{Rule: "NOT_MARKDOWN", Path: rel, Message: "owned path is not a prose .md file", CheckClass: "implementation"})
			continue
		}
		if linkInPath(root, rel) {
			found = append(found, Violation{Rule: "SYMLINK", Path: rel, Message: "owned path or a parent is a symlink or reparse point", CheckClass: "implementation"})
			continue
		}
		target := filepath.Join(root, filepath.FromSlash(rel))
		if info, err := os.Stat(target); err == nil && !info.Mode().IsRegular() {
			found = append(found, Violation{Rule: "NOT_REGULAR_FILE", Path: rel, Message: "owned path is not a regular file", CheckClass: "implementation"})
		}
	}
	return found
}

// CheckOwnedPaths applies the D-1 path rules to owned paths.
func CheckOwnedPaths(repoRoot string, owned []string, docsRoot, backlogRoot string) CheckResult {
	res := CheckResult{Phase: "paths"}
	if info, err := os.Stat(repoRoot); err != nil || !info.IsDir() {
		res.Errors = append(res.Errors, "INVALID_INPUT: repository root is not a directory")
		return res
	}
	if len(owned) == 0 {
		res.Errors = append(res.Errors, "INVALID_INPUT: owned paths must be a non-empty list")
		return res
	}
	docs, err := normalizeRelPath(docsRoot, "docs root")
	if err != nil {
		res.Errors = append(res.Errors, "INVALID_INPUT: "+err.Error())
		return res
	}
	backlog, err := normalizeRelPath(backlogRoot, "backlog root")
	if err != nil {
		res.Errors = append(res.Errors, "INVALID_INPUT: "+err.Error())
		return res
	}
	if linkInPath(repoRoot, docs) {
		res.Errors = append(res.Errors, "INVALID_INPUT: docs root is or sits under a symlink or reparse point")
		return res
	}
	res.Violations = append(res.Violations, ownedViolations(repoRoot, owned, docs, backlog)...)
	return res
}

// ComputeSelfDigest computes SHA-256 over the canonical form of a baseline record.
func ComputeSelfDigest(record map[string]any) string {
	body := map[string]any{
		"schema_version": record["schema_version"],
		"phase":          record["phase"],
		"head_sha":       record["head_sha"],
		"entries":        record["entries"],
		"owned_paths":    record["owned_paths"],
		"docs_root":      record["docs_root"],
		"backlog_root":   record["backlog_root"],
	}
	canonical, _ := json.Marshal(body)
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:])
}

// VerifySelfDigest returns true if record["self_digest"] equals ComputeSelfDigest(record).
func VerifySelfDigest(record map[string]any) bool {
	digest, ok := record["self_digest"].(string)
	return ok && digest == ComputeSelfDigest(record)
}

func buildBaselineRecord(phase string, res CheckResult, headSHA *string, entries []map[string]any, ownedPaths []string, docsRoot, backlogRoot string) map[string]any {
	var headVal any
	if headSHA != nil {
		headVal = *headSHA
	}
	if entries == nil {
		entries = []map[string]any{}
	}
	viols := make([]map[string]string, len(res.Violations))
	for i, v := range res.Violations {
		viols[i] = v.ToMap()
	}
	errs := res.Errors
	if errs == nil {
		errs = []string{}
	}
	data := map[string]any{
		"schema_version": SchemaVersion,
		"phase":          phase,
		"result":         res.Status(),
		"head_sha":       headVal,
		"entries":        entries,
		"violations":     viols,
		"errors":         errs,
		"self_digest":    nil,
	}
	if phase == "baseline" {
		if ownedPaths == nil {
			ownedPaths = []string{}
		}
		data["owned_paths"] = ownedPaths
		data["docs_root"] = docsRoot
		data["backlog_root"] = backlogRoot
	}
	return data
}

func uniqueSortedStrings(items []string) []string {
	seen := make(map[string]bool, len(items))
	var out []string
	for _, s := range items {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// BaselinePhase records the pre-implementation snapshot without judging pre-existing state.
func BaselinePhase(repoRoot string, owned []string, docsRoot, backlogRoot string) CheckResult {
	res := CheckOwnedPaths(repoRoot, owned, docsRoot, backlogRoot)
	res.Phase = "baseline"
	sortedOwned := uniqueSortedStrings(owned)
	if len(res.Errors) > 0 {
		res.Record = buildBaselineRecord("baseline", res, nil, nil, sortedOwned, docsRoot, backlogRoot)
		return res
	}
	snap, err := TakeSnapshot(repoRoot, &backlogRoot)
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
		res.Record = buildBaselineRecord("baseline", res, nil, nil, sortedOwned, docsRoot, backlogRoot)
		return res
	}
	ownedLower := make(map[string]bool, len(owned))
	for _, o := range owned {
		ownedLower[strings.ToLower(o)] = true
	}
	var snapPaths []string
	for p := range snap.Entries {
		snapPaths = append(snapPaths, p)
	}
	sort.Strings(snapPaths)
	for _, p := range snapPaths {
		if ownedLower[strings.ToLower(p)] {
			res.Violations = append(res.Violations, Violation{
				Rule:       "OWNED_PATH_DIRTY_AT_BASELINE",
				Path:       p,
				Message:    "owned path is changed, staged, untracked or deleted at baseline",
				CheckClass: "implementation",
			})
		}
	}
	for _, p := range snapPaths {
		if unfingerprintable(snap.Entries[p]) {
			res.Violations = append(res.Violations, Violation{
				Rule:       "SUBMODULE_DIRTY_AT_BASELINE",
				Path:       p,
				Message:    "a dirty submodule, gitlink or nested repository cannot be fingerprinted; clean it before baseline",
				CheckClass: "implementation",
			})
		}
	}
	entries := make([]map[string]any, len(snapPaths))
	for i, p := range snapPaths {
		entries[i] = snap.Entries[p].ToMap()
	}
	res.Record = buildBaselineRecord("baseline", res, &snap.HeadSHA, entries, sortedOwned, docsRoot, backlogRoot)
	res.Record["self_digest"] = ComputeSelfDigest(res.Record)
	return res
}

func validateID(value, label string) (string, error) {
	if !idRe.MatchString(value) {
		return "", &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: %s is not a valid item ID", label)}
	}
	return value, nil
}

func itemCandidates(backlog, itemID string) [2]string {
	return [2]string{
		fmt.Sprintf("%s/queue/%s.md", backlog, itemID),
		fmt.Sprintf("%s/archive/%s.md", backlog, itemID),
	}
}

// ReadManifestIDs reads the member IDs from the live shipment file (custom_fields.items).
func ReadManifestIDs(repoRoot, backlogRoot, shipmentID string) ([]string, error) {
	backlog, err := normalizeRelPath(backlogRoot, "backlog root")
	if err != nil {
		return nil, &DocsOnlyError{Message: "INVALID_INPUT: " + err.Error()}
	}
	if _, err := validateID(shipmentID, "shipment"); err != nil {
		return nil, err
	}
	for _, cand := range itemCandidates(backlog, shipmentID) {
		raw, _, err := readRegularWorktreeFile(repoRoot, cand)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if _, _, err := FrontmatterFingerprints(cand, raw); err != nil {
			return nil, err
		}
		m := frontmatterRe.FindSubmatch(raw)
		var meta map[string]any
		if m != nil {
			_ = yaml.Unmarshal(m[1], &meta)
		}
		custom, _ := meta["custom_fields"].(map[string]any)
		rawItems, ok := custom["items"].([]any)
		if !ok || len(rawItems) == 0 {
			return nil, &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: shipment %s has no readable member list", shipmentID)}
		}
		var out []string
		for _, item := range rawItems {
			s, ok := item.(string)
			if !ok {
				return nil, &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: shipment %s has no readable member list", shipmentID)}
			}
			vid, err := validateID(s, "manifest member")
			if err != nil {
				return nil, err
			}
			out = append(out, vid)
		}
		return out, nil
	}
	return nil, &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: shipment %s file not found under the backlog root", shipmentID)}
}

func inHead(root, rel string) (bool, error) {
	raw, err := runGit(root, "ls-tree", "-z", "--name-only", "HEAD", "--", ":(literal)"+rel)
	if err != nil {
		return false, err
	}
	return len(raw) > 0, nil
}

func validateBaselineRecord(record map[string]any) error {
	if record == nil || record["phase"] != "baseline" {
		return &DocsOnlyError{Message: "INVALID_INPUT: baseline record is not a baseline phase record"}
	}
	_, okHead := record["head_sha"].(string)
	entries, okEntries := record["entries"].([]any)
	ownedPaths, okOwned := record["owned_paths"].([]any)
	_, okDocs := record["docs_root"].(string)
	_, okBacklog := record["backlog_root"].(string)
	if !okHead || !okEntries || !okOwned || !okDocs || !okBacklog {
		return &DocsOnlyError{Message: "INVALID_INPUT: baseline record is malformed"}
	}
	for _, o := range ownedPaths {
		if _, ok := o.(string); !ok {
			return &DocsOnlyError{Message: "INVALID_INPUT: baseline record is malformed"}
		}
	}
	errs, _ := record["errors"].([]any)
	viols, _ := record["violations"].([]any)
	if record["result"] != "pass" || len(errs) > 0 || len(viols) > 0 {
		return &DocsOnlyError{Message: "INVALID_INPUT: baseline record is not a passing baseline"}
	}
	for _, rawEntry := range entries {
		em, ok := rawEntry.(map[string]any)
		if !ok {
			return &DocsOnlyError{Message: "INVALID_INPUT: baseline record entry is malformed"}
		}
		if _, ok := em["path"].(string); !ok {
			return &DocsOnlyError{Message: "INVALID_INPUT: baseline record entry is malformed"}
		}
		for _, k := range []string{"index", "worktree"} {
			v, exists := em[k]
			if !exists {
				return &DocsOnlyError{Message: "INVALID_INPUT: baseline record entry is malformed"}
			}
			if v != nil {
				if _, ok := v.(string); !ok {
					return &DocsOnlyError{Message: "INVALID_INPUT: baseline record entry is malformed"}
				}
			}
		}
	}
	if !VerifySelfDigest(record) {
		return &DocsOnlyError{Message: "DIGEST_MISMATCH: baseline record self-digest does not match its entries"}
	}
	return nil
}

func baselineCopies(root string, byPath map[string]map[string]any, backlog, itemID string) (map[string][2]string, error) {
	copies := make(map[string][2]string)
	for _, cand := range itemCandidates(backlog, itemID) {
		if entry, exists := byPath[cand]; exists {
			bSha, ok1 := entry["body_sha256"].(string)
			pSha, ok2 := entry["protected_frontmatter_sha256"].(string)
			if ok1 && bSha != "" && ok2 {
				copies[cand] = [2]string{bSha, pSha}
			}
			continue
		}
		blob, err := runGit(root, "cat-file", "blob", "HEAD:"+cand)
		if err != nil {
			continue
		}
		bSha, pSha, err := FrontmatterFingerprints(cand, blob)
		if err != nil {
			return nil, err
		}
		copies[cand] = [2]string{bSha, pSha}
	}
	return copies, nil
}

func currentCopies(root, backlog, itemID string) (map[string][2]string, error) {
	copies := make(map[string][2]string)
	for _, cand := range itemCandidates(backlog, itemID) {
		raw, _, err := readRegularWorktreeFile(root, cand)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, err
		}
		bSha, pSha, err := FrontmatterFingerprints(cand, raw)
		if err != nil {
			return nil, err
		}
		copies[cand] = [2]string{bSha, pSha}
	}
	return copies, nil
}

func taskParent(root, backlog, task string) (string, error) {
	type foundFile struct {
		cand string
		raw  []byte
	}
	var found []foundFile
	for _, cand := range itemCandidates(backlog, task) {
		raw, _, err := readRegularWorktreeFile(root, cand)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", err
		}
		found = append(found, foundFile{cand: cand, raw: raw})
	}
	if len(found) != 1 {
		return "", &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: task %s must have exactly one item file under the backlog root", task)}
	}
	if _, _, err := FrontmatterFingerprints(filepath.Base(found[0].cand), found[0].raw); err != nil {
		return "", err
	}
	m := frontmatterRe.FindSubmatch(found[0].raw)
	var meta map[string]any
	if m != nil {
		_ = yaml.Unmarshal(m[1], &meta)
	}
	parent, _ := meta["parent_id"].(string)
	return parent, nil
}

func wellFormedDeferredEntries(added []byte) bool {
	if !bytes.HasSuffix(added, []byte("\n")) {
		return false
	}
	lines := bytes.Split(added[:len(added)-1], []byte("\n"))
	for _, line := range lines {
		if !utf8.Valid(line) {
			return false
		}
		var entry map[string]any
		if err := json.Unmarshal(line, &entry); err != nil || entry == nil {
			return false
		}
		id, ok1 := entry["id"].(string)
		text, ok2 := entry["text"].(string)
		if !ok1 || id == "" || !ok2 || !strings.Contains(text, deferredToken) {
			return false
		}
	}
	return true
}

func isRegularIndexMode(val string) bool {
	return strings.HasPrefix(val, "100644 ") || strings.HasPrefix(val, "100755 ")
}

func isRegularEntry(entry Entry) bool {
	if entry.Worktree == nil || !isRegularIndexMode(*entry.Worktree) {
		return false
	}
	return entry.Index == nil || isRegularIndexMode(*entry.Index)
}

// isPartAEntryRegular is isRegularEntry that also accepts an absent layer, so a deleted Part A file passes.
func isPartAEntryRegular(entry Entry) bool {
	if entry.Worktree != nil && !isRegularIndexMode(*entry.Worktree) {
		return false
	}
	return entry.Index == nil || isRegularIndexMode(*entry.Index)
}

func stashAppendProblem(root, rel string, byPath map[string]map[string]any) string {
	refusal := "stash.jsonl changed other than by appending well-formed deferred-scope-expansion entries"
	if _, dirtyAtBase := byPath[rel]; dirtyAtBase {
		return refusal + " (it was already dirty at baseline)"
	}
	tracked, err := inHead(root, rel)
	if err != nil {
		return refusal
	}
	idxEntries, err := indexEntries(root)
	if err != nil {
		return refusal
	}
	if tracked {
		if _, inIdx := idxEntries[rel]; !inIdx {
			return refusal + " (an existing stash was deleted from the index)"
		}
	}
	var base []byte
	if tracked {
		base, err = runGit(root, "cat-file", "blob", "HEAD:"+rel)
		if err != nil {
			return refusal
		}
	}
	wtBytes, _, err := readRegularWorktreeFile(root, rel)
	if err != nil {
		return refusal
	}
	layers := [][]byte{wtBytes}
	if indexed, ok := idxEntries[rel]; ok {
		if !isRegularIndexMode(indexed) {
			return refusal + " (its index entry is not a regular file)"
		}
		staged, err := runGit(root, "cat-file", "blob", ":"+rel)
		if err != nil {
			return refusal
		}
		if !bytes.Equal(staged, base) {
			layers = append(layers, staged)
		}
	}
	if len(base) > 0 && !bytes.HasSuffix(base, []byte("\n")) {
		return refusal
	}
	for pos, cur := range layers {
		if pos == 0 && !bytes.Contains(base, []byte("\r")) && bytes.Contains(cur, []byte("\r\n")) {
			cur = bytes.ReplaceAll(cur, []byte("\r\n"), []byte("\n"))
		}
		if !bytes.HasPrefix(cur, base) || len(cur) == len(base) {
			return refusal
		}
		if !wellFormedDeferredEntries(cur[len(base):]) {
			return refusal
		}
	}
	return ""
}

func completionResult(res CheckResult, head, digest *string, delta []string) CheckResult {
	var implViols, lifeViols, allViols []map[string]string
	for _, v := range res.Violations {
		m := v.ToMap()
		allViols = append(allViols, m)
		if m["class"] == "lifecycle" {
			lifeViols = append(lifeViols, m)
		} else {
			implViols = append(implViols, m)
		}
	}
	if implViols == nil {
		implViols = []map[string]string{}
	}
	if lifeViols == nil {
		lifeViols = []map[string]string{}
	}
	if allViols == nil {
		allViols = []map[string]string{}
	}
	implStatus := "pass"
	if len(implViols) > 0 {
		implStatus = "violation"
	}
	lifeStatus := "pass"
	if len(lifeViols) > 0 {
		lifeStatus = "violation"
	}
	sortedDelta := make([]string, len(delta))
	copy(sortedDelta, delta)
	sort.Strings(sortedDelta)

	var headVal, digestVal any
	if head != nil {
		headVal = *head
	}
	if digest != nil {
		digestVal = *digest
	}
	errs := res.Errors
	if errs == nil {
		errs = []string{}
	}
	res.Record = map[string]any{
		"schema_version":       SchemaVersion,
		"phase":                "completion",
		"result":               res.Status(),
		"head_sha":             headVal,
		"baseline_self_digest": digestVal,
		"delta_paths":          sortedDelta,
		"implementation": map[string]any{
			"result":     implStatus,
			"violations": implViols,
		},
		"lifecycle": map[string]any{
			"result":     lifeStatus,
			"violations": lifeViols,
		},
		"violations": allViols,
		"errors":     errs,
	}
	return res
}

// ErrorResult builds an error result (exit 2) with a schema-valid record.
func ErrorResult(phase, message string) CheckResult {
	res := CheckResult{Phase: phase, Errors: []string{message}}
	if phase == "baseline" {
		res.Record = buildBaselineRecord("baseline", res, nil, nil, nil, "", "")
		return res
	}
	return completionResult(res, nil, nil, nil)
}

// ResolveRepoRoot returns the git top-level of cwd.
func ResolveRepoRoot(cwd string) (string, error) {
	info, err := os.Stat(cwd)
	if err != nil || !info.IsDir() {
		return "", &DocsOnlyError{Message: "INVALID_INPUT: working directory is not a directory"}
	}
	raw, err := runGit(cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	text, err := decodeUTF8(raw)
	if err != nil {
		return "", err
	}
	return filepath.FromSlash(strings.TrimSpace(text)), nil
}

func normalizeRecordMap(record map[string]any) map[string]any {
	if record == nil {
		return nil
	}
	b, err := json.Marshal(record)
	if err != nil {
		return record
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		return record
	}
	return out
}

// worktreeBaselinePath is the tool-managed Part B foreign-delta snapshot; it is never worktree dirt.
const worktreeBaselinePath = ".gsd/worktree-baseline.json"

// isPartAAllowedPath matches the Clean-Tree Contract Part A files that may be dirty at any time.
func containsString(items []string, want string) bool {
	for _, it := range items {
		if it == want {
			return true
		}
	}
	return false
}

// baselineIgnoreRules builds root-relative exclude rules from every .gitignore
// tracked at HEAD, rewriting nested files' patterns under their directory.
func baselineIgnoreRules(repoRoot string) ([]byte, error) {
	raw, err := runGit(repoRoot, "ls-tree", "-r", "--name-only", "-z", "HEAD")
	if err != nil {
		return nil, nil
	}
	text, err := decodeUTF8(raw)
	if err != nil {
		return nil, err
	}
	var rules strings.Builder
	for _, p := range strings.Split(text, "\x00") {
		if p != ".gitignore" && !strings.HasSuffix(p, "/.gitignore") {
			continue
		}
		content, err := runGit(repoRoot, "show", "HEAD:"+p)
		if err != nil {
			continue
		}
		dir := strings.TrimSuffix(strings.TrimSuffix(p, ".gitignore"), "/")
		for _, line := range strings.Split(string(content), "\n") {
			line = strings.TrimRight(line, "\r")
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if dir == "" {
				rules.WriteString(line + "\n")
				continue
			}
			neg := ""
			if strings.HasPrefix(line, "!") {
				neg, line = "!", line[1:]
			}
			if strings.Contains(strings.TrimSuffix(line, "/"), "/") {
				rules.WriteString(neg + dir + "/" + strings.TrimPrefix(line, "/") + "\n")
			} else {
				rules.WriteString(neg + dir + "/**/" + line + "\n")
			}
		}
	}
	return []byte(rules.String()), nil
}

// baselineExcludeArgs returns the --exclude-from arguments for the baseline-side
// ignore scan in Git precedence order (lowest first): core.excludesFile, then
// .git/info/exclude, then the baseline .gitignore rules file, so that the
// highest-precedence .gitignore rules are applied last and win.
func baselineExcludeArgs(repoRoot, gitDir, baseFile string) []string {
	var args []string
	if raw, cfgErr := runGit(repoRoot, "config", "--type=path", "--get", "core.excludesFile"); cfgErr == nil {
		if global := strings.TrimSpace(string(raw)); global != "" {
			if _, statErr := os.Stat(global); statErr == nil {
				args = append(args, "--exclude-from="+global)
			}
		}
	}
	if _, statErr := os.Stat(filepath.Join(gitDir, "info", "exclude")); statErr == nil {
		args = append(args, "--exclude-from="+filepath.Join(gitDir, "info", "exclude"))
	}
	return append(args, "--exclude-from="+baseFile)
}

// newlyIgnoredPaths lists untracked files ignored by the current rules but not
// by the ignore rules at HEAD (all tracked .gitignore files, info/exclude and global excludes).
func newlyIgnoredPaths(repoRoot string) ([]string, error) {
	listIgnored := func(args ...string) ([]string, error) {
		raw, err := runGit(repoRoot, append([]string{"ls-files", "--others", "--ignored", "-z"}, args...)...)
		if err != nil {
			return nil, err
		}
		text, err := decodeUTF8(raw)
		if err != nil {
			return nil, err
		}
		var out []string
		for _, p := range strings.Split(text, "\x00") {
			if p != "" {
				out = append(out, p)
			}
		}
		return out, nil
	}
	now, err := listIgnored("--exclude-standard")
	if err != nil {
		return nil, err
	}
	if len(now) == 0 {
		return nil, nil
	}
	gitDirRaw, err := runGit(repoRoot, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, err
	}
	gitDir := strings.TrimSpace(string(gitDirRaw))
	baseFile := filepath.Join(gitDir, "gsd-baseline-ignore.tmp")
	baseRules, err := baselineIgnoreRules(repoRoot)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(baseFile, baseRules, 0o644); err != nil {
		return nil, err
	}
	defer func() { _ = os.Remove(baseFile) }()
	// Git precedence, lowest to highest: core.excludesFile, .git/info/exclude,
	// then .gitignore. With --exclude-from the last matching pattern wins, so the
	// highest-precedence source (the HEAD .gitignore rules) is appended last.
	args := baselineExcludeArgs(repoRoot, gitDir, baseFile)
	before, err := listIgnored(args...)
	if err != nil {
		return nil, err
	}
	was := make(map[string]bool, len(before))
	for _, p := range before {
		was[p] = true
	}
	var hidden []string
	for _, p := range now {
		if !was[p] {
			hidden = append(hidden, p)
		}
	}
	return hidden, nil
}

func isPartAAllowedPath(rel, _ string) bool {
	return rel == ".gitignore" || rel == ".gsd/config.yaml"
}

// CompletionPhase judges the task delta against the recorded baseline.
func CompletionPhase(repoRoot string, owned []string, docsRoot, backlogRoot string, baselineRecord map[string]any, taskID, featureID, shipmentID string, manifestIDs []string) CheckResult {
	baselineRecord = normalizeRecordMap(baselineRecord)
	res := CheckOwnedPaths(repoRoot, owned, docsRoot, backlogRoot)
	res.Phase = "completion"
	var implViols, lifeViols []Violation
	var delta []string
	var digest, head *string

	finish := func() CheckResult {
		res.Violations = append(res.Violations, implViols...)
		res.Violations = append(res.Violations, lifeViols...)
		return completionResult(res, head, digest, delta)
	}

	if len(res.Errors) > 0 {
		return finish()
	}

	run := func() error {
		if err := validateBaselineRecord(baselineRecord); err != nil {
			return err
		}
		if d, ok := baselineRecord["self_digest"].(string); ok {
			digest = &d
		}
		if len(res.Violations) == 0 {
			sortedOwned := uniqueSortedStrings(owned)
			recOwnedRaw, _ := baselineRecord["owned_paths"].([]any)
			matchOwned := len(sortedOwned) == len(recOwnedRaw)
			if matchOwned {
				for i, o := range sortedOwned {
					if recOwnedRaw[i] != o {
						matchOwned = false
						break
					}
				}
			}
			if !matchOwned || docsRoot != baselineRecord["docs_root"] || backlogRoot != baselineRecord["backlog_root"] {
				return &DocsOnlyError{Message: "INPUT_MISMATCH: --owned/--docs-root/--backlog-root differ from the inputs bound into the baseline record"}
			}
		}

		task, err := validateID(taskID, "task")
		if err != nil {
			return err
		}
		feature, err := validateID(featureID, "feature")
		if err != nil {
			return err
		}
		shipment, err := validateID(shipmentID, "shipment")
		if err != nil {
			return err
		}
		members := make([]string, len(manifestIDs))
		taskInManifest := false
		for i, m := range manifestIDs {
			vm, err := validateID(m, "manifest member")
			if err != nil {
				return err
			}
			members[i] = vm
			if vm == task {
				taskInManifest = true
			}
		}
		if !taskInManifest {
			return &DocsOnlyError{Message: "INVALID_INPUT: task is not a member of the shipment manifest"}
		}
		if task == feature || task == shipment || feature == shipment {
			return &DocsOnlyError{Message: "INVALID_INPUT: task, feature and shipment must be three distinct items"}
		}
		tp, err := taskParent(repoRoot, backlogRoot, task)
		if err != nil {
			return err
		}
		if tp != feature {
			return &DocsOnlyError{Message: "IDENTITY_MISMATCH: the task's parent_id is not the supplied feature"}
		}
		featureExists := false
		for _, cand := range itemCandidates(backlogRoot, feature) {
			_, _, err := readRegularWorktreeFile(repoRoot, cand)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return err
			}
			featureExists = true
			break
		}
		if !featureExists {
			return &DocsOnlyError{Message: "INVALID_INPUT: the task's parent feature has no item file under the backlog root"}
		}

		snap, err := TakeSnapshot(repoRoot, nil)
		if err != nil {
			return err
		}
		head = &snap.HeadSHA
		if snap.HeadSHA != baselineRecord["head_sha"] {
			return &DocsOnlyError{Message: "HEAD_MOVED: HEAD differs from the baseline head_sha; run completion before the task commit"}
		}

		byPath := make(map[string]map[string]any)
		for _, rawE := range baselineRecord["entries"].([]any) {
			em := rawE.(map[string]any)
			byPath[em["path"].(string)] = em
		}
		nameSet := make(map[string]bool)
		for name := range snap.Entries {
			nameSet[name] = true
		}
		for name := range byPath {
			nameSet[name] = true
		}

		delta = nil
		for name := range nameSet {
			baseEntry, inBase := byPath[name]
			curEntry, inCur := snap.Entries[name]
			if inBase != inCur {
				delta = append(delta, name)
				continue
			}
			bIdx, _ := baseEntry["index"].(string)
			bWt, _ := baseEntry["worktree"].(string)
			cIdx := ""
			if curEntry.Index != nil {
				cIdx = *curEntry.Index
			}
			cWt := ""
			if curEntry.Worktree != nil {
				cWt = *curEntry.Worktree
			}
			if (baseEntry["index"] == nil) != (curEntry.Index == nil) ||
				(baseEntry["worktree"] == nil) != (curEntry.Worktree == nil) ||
				bIdx != cIdx || bWt != cWt {
				delta = append(delta, name)
			}
		}
		sort.Strings(delta)

		// A changed .gitignore can hide new files from discovery, so files that
		// became ignored since HEAD are folded into the delta.
		if containsString(delta, ".gitignore") {
			hidden, err := newlyIgnoredPaths(repoRoot)
			if err != nil {
				return err
			}
			for _, p := range hidden {
				if p != worktreeBaselinePath && !containsString(delta, p) {
					delta = append(delta, p)
				}
			}
			sort.Strings(delta)
		}

		for _, p := range delta {
			if curEntry, ok := snap.Entries[p]; ok && unfingerprintable(curEntry) {
				implViols = append(implViols, Violation{
					Rule:       "UNFINGERPRINTABLE_ENTRY",
					Path:       p,
					Message:    "a changed submodule, gitlink or directory entry cannot be fingerprinted",
					CheckClass: "implementation",
				})
			}
		}

		ownedLower := make(map[string]bool, len(owned))
		for _, o := range owned {
			ownedLower[strings.ToLower(o)] = true
		}
		idxEntries, err := indexEntries(repoRoot)
		if err != nil {
			return err
		}
		var idxPaths []string
		for k := range idxEntries {
			idxPaths = append(idxPaths, k)
		}
		sort.Strings(idxPaths)
		for _, idxPath := range idxPaths {
			if ownedLower[strings.ToLower(idxPath)] && !isRegularIndexMode(idxEntries[idxPath]) {
				implViols = append(implViols, Violation{
					Rule:       "NOT_REGULAR_FILE",
					Path:       idxPath,
					Message:    "owned path has a non-regular git index entry (symlink or gitlink)",
					CheckClass: "implementation",
				})
			}
		}

		backlogLower := strings.ToLower(backlogRoot)
		lifecycleIDs := map[string]bool{task: true, feature: true, shipment: true}
		lifecyclePaths := make(map[string]string)
		lifecycleLower := make(map[string]bool)
		for id := range lifecycleIDs {
			for _, cand := range itemCandidates(backlogRoot, id) {
				lifecyclePaths[cand] = id
				lifecycleLower[strings.ToLower(cand)] = true
			}
		}
		siblingPaths := make(map[string]string)
		for _, m := range members {
			if lifecycleIDs[m] {
				continue
			}
			for _, cand := range itemCandidates(backlogRoot, m) {
				siblingPaths[strings.ToLower(cand)] = m
			}
		}
		checkpointRe := regexp.MustCompile(`\A` + regexp.QuoteMeta(backlogLower) + `/checkpoints/[^/]+\.json\z`)
		touched := make(map[string]bool)

		for _, p := range delta {
			lower := strings.ToLower(p)
			if p == worktreeBaselinePath {
				continue
			}
			if isPartAAllowedPath(p, backlogRoot) {
				curEntry, inCur := snap.Entries[p]
				if linkInPath(repoRoot, p) {
					implViols = append(implViols, Violation{
						Rule:       "SYMLINK",
						Path:       p,
						Message:    "Part A file or a parent is a symlink or reparse point",
						CheckClass: "implementation",
					})
					continue
				}
				if inCur && !isPartAEntryRegular(curEntry) {
					implViols = append(implViols, Violation{
						Rule:       "NOT_REGULAR_FILE",
						Path:       p,
						Message:    "Part A file is not a regular file",
						CheckClass: "implementation",
					})
					continue
				}
				continue
			}
			if !strings.HasPrefix(lower, backlogLower+"/") {
				if !ownedLower[lower] {
					implViols = append(implViols, Violation{
						Rule:       "NOT_OWNED_PATH",
						Path:       p,
						Message:    "task delta path is not an owned path",
						CheckClass: "implementation",
					})
				}
				implViols = append(implViols, ownedViolations(repoRoot, []string{p}, docsRoot, backlogRoot)...)
				continue
			}
			if id, isLife := lifecyclePaths[p]; isLife {
				touched[id] = true
			} else if _, isSib := siblingPaths[lower]; isSib {
				lifeViols = append(lifeViols, Violation{
					Rule:       "SIBLING_MEMBER_CHANGED",
					Path:       p,
					Message:    "a sibling shipment member changed during the task",
					CheckClass: "lifecycle",
				})
			} else if lifecycleLower[lower] {
				lifeViols = append(lifeViols, Violation{
					Rule:       "BACKLOG_PATH_NOT_LIFECYCLE",
					Path:       p,
					Message:    "backlog path matches a lifecycle file only by letter case",
					CheckClass: "lifecycle",
				})
			} else if checkpointRe.MatchString(lower) {
				_, inBase := byPath[p]
				curEntry, inCur := snap.Entries[p]
				tracked, err := inHead(repoRoot, p)
				if err != nil {
					return err
				}
				if !inBase && inCur && !tracked {
					if linkInPath(repoRoot, p) || !isRegularEntry(curEntry) {
						lifeViols = append(lifeViols, Violation{
							Rule:       "NOT_REGULAR_FILE",
							Path:       p,
							Message:    "a new checkpoint is not a regular file (symlink, reparse point, gitlink or non-regular index entry)",
							CheckClass: "lifecycle",
						})
					}
				} else {
					lifeViols = append(lifeViols, Violation{
						Rule:       "BACKLOG_PATH_NOT_LIFECYCLE",
						Path:       p,
						Message:    "backlog path is not the task, feature, shipment or a new checkpoint",
						CheckClass: "lifecycle",
					})
				}
			} else if p == backlogRoot+"/stash.jsonl" {
				if prob := stashAppendProblem(repoRoot, p, byPath); prob != "" {
					lifeViols = append(lifeViols, Violation{
						Rule:       "BACKLOG_PATH_NOT_LIFECYCLE",
						Path:       p,
						Message:    prob,
						CheckClass: "lifecycle",
					})
				}
			} else {
				lifeViols = append(lifeViols, Violation{
					Rule:       "BACKLOG_PATH_NOT_LIFECYCLE",
					Path:       p,
					Message:    "backlog path is not the task, feature, shipment or a new checkpoint",
					CheckClass: "lifecycle",
				})
			}
		}

		var touchedIDs []string
		for id := range touched {
			touchedIDs = append(touchedIDs, id)
		}
		sort.Strings(touchedIDs)
		for _, itemID := range touchedIDs {
			before, err := baselineCopies(repoRoot, byPath, backlogRoot, itemID)
			if err != nil {
				return err
			}
			after, err := currentCopies(repoRoot, backlogRoot, itemID)
			if err != nil {
				return err
			}
			defaultPath := itemCandidates(backlogRoot, itemID)[0]
			if len(before) > 1 || len(after) > 1 {
				var keys []string
				src := before
				if len(after) > 1 {
					src = after
				}
				for k := range src {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				dup := keys[len(keys)-1]
				lifeViols = append(lifeViols, Violation{
					Rule:       "LIFECYCLE_DUPLICATE_COPY",
					Path:       dup,
					Message:    "a lifecycle item has simultaneous queue and archive copies",
					CheckClass: "lifecycle",
				})
				continue
			}
			if len(before) == 0 || len(after) == 0 {
				lifeViols = append(lifeViols, Violation{
					Rule:       "LIFECYCLE_FILE_MISSING",
					Path:       defaultPath,
					Message:    "lifecycle file has no baseline or current content",
					CheckClass: "lifecycle",
				})
				continue
			}
			var actualPath string
			var actualFP, expectedFP [2]string
			for k, v := range after {
				actualPath, actualFP = k, v
			}
			for _, v := range before {
				expectedFP = v
			}
			if expectedFP[0] != actualFP[0] {
				lifeViols = append(lifeViols, Violation{
					Rule:       "LIFECYCLE_BODY_CHANGED",
					Path:       actualPath,
					Message:    "the body of a lifecycle file changed during the task",
					CheckClass: "lifecycle",
				})
			}
			if expectedFP[1] != actualFP[1] {
				lifeViols = append(lifeViols, Violation{
					Rule:       "LIFECYCLE_PROTECTED_FRONTMATTER_CHANGED",
					Path:       actualPath,
					Message:    "protected frontmatter or a non-route label changed during the task",
					CheckClass: "lifecycle",
				})
			}
		}
		return nil
	}

	if err := run(); err != nil {
		res.Errors = append(res.Errors, err.Error())
	}
	return finish()
}
