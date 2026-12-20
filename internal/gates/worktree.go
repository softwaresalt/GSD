package gates

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	pathpkg "path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/safefs"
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
	TokenForeignFileOverlap        = "FOREIGN_FILE_OVERLAP"
)

// Part B foreign-delta baseline (gitignored, tool-managed).
const (
	WorktreeBaselinePath          = ".gsd/worktree-baseline.json"
	WorktreeBaselineSchemaVersion = "1.0.0"
)

// WorktreeBaselineEntry records the digests of one pre-existing dirty path at capture time.
type WorktreeBaselineEntry struct {
	Path           string `json:"path"`
	IndexSHA256    string `json:"index_sha256"`
	WorktreeSHA256 string `json:"worktree_sha256"`
}

// WorktreeBaseline is the persisted snapshot of foreign (pre-existing, non-Part-A) dirty paths.
type WorktreeBaseline struct {
	SchemaVersion string                           `json:"schema_version"`
	ShipmentID    string                           `json:"shipment_id"`
	HeadSHA       string                           `json:"head_sha"`
	CapturedAtUTC string                           `json:"captured_at_utc"`
	ForeignPaths  map[string]WorktreeBaselineEntry `json:"foreign_paths"`
}

// WorktreeDeltaClassification buckets the current dirty paths against a baseline.
type WorktreeDeltaClassification struct {
	Allowed []string
	Owned   []string
	Foreign []string
	Overlap []string
}

// WorktreeBaselineReader supplies the Part B baseline and the agent-owned paths to the cleanliness check.
type WorktreeBaselineReader interface {
	WorktreeBaseline() (*WorktreeBaseline, []string, error)
}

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

type ownedPendingReader interface {
	AllowsOwnedPending() bool
}

// AllowsOwnedPending reports whether dirty agent-owned paths must not block cleanliness.
func (r *FilesystemTopologyReaders) AllowsOwnedPending() bool { return r.AllowOwnedPending }

// FilesystemTopologyReaders reads worktree state from a real git workspace.
type FilesystemTopologyReaders struct {
	Workspace     string
	BacklogPrefix string
	// ShipmentID scopes the Part B baseline and the derived agent-owned paths.
	ShipmentID string
	// OwnedPaths are extra agent-owned paths supplied by the caller (for example --owned-path).
	OwnedPaths []string
	// AllowOwnedPending lets dirty paths in the agent-owned set pass (post_claim/lifecycle phases).
	AllowOwnedPending bool

	once sync.Once
	cfg  CarryForwardConfig
}

// WorktreeBaseline returns the persisted Part B baseline (nil when absent or captured for another
// shipment) and the agent-owned paths: the caller-supplied paths plus the File Budget paths of the
// active shipment's member tasks.
func (r *FilesystemTopologyReaders) WorktreeBaseline() (*WorktreeBaseline, []string, error) {
	b, err := LoadWorktreeBaseline(r.Workspace)
	if err != nil {
		return nil, nil, err
	}
	if b != nil && r.ShipmentID != "" && b.ShipmentID != "" && b.ShipmentID != r.ShipmentID {
		b = nil
	}
	owned := append([]string(nil), r.OwnedPaths...)
	if r.ShipmentID != "" {
		derived, derr := ShipmentOwnedPaths(r.Workspace, r.ShipmentID)
		if derr != nil {
			return nil, nil, derr
		}
		owned = append(owned, derived...)
	}
	return b, uniqueSortedPaths(owned), nil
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
	// Porcelain paths are repository-root-relative, so Workspace must be the top level.
	top, err := carryForwardGit(r.Workspace, 4096, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	topDir := strings.TrimRight(string(top), "\r\n")
	topInfo, terr := os.Stat(topDir)
	wsInfo, werr := os.Stat(r.Workspace)
	if topDir == "" || terr != nil || werr != nil || !os.SameFile(topInfo, wsInfo) {
		return nil, fmt.Errorf("workspace %q is not the repository top level %q", r.Workspace, topDir)
	}
	out, err := carryForwardGit(r.Workspace, 16<<20, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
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
	// A literal-path index-vs-worktree diff compares content and (per core.filemode) the mode,
	// which blob-hash equality alone would miss. Exit 0 = identical; any non-zero exit (differences,
	// unmerged entry, or failure) is treated as divergent (fail closed).
	if _, err := carryForwardGit(r.Workspace, 4096, "--no-optional-locks", "--literal-pathspecs", "diff", "--quiet", "--exit-code", "--", e.Path); err != nil {
		return true, nil
	}
	return false, nil
}

// StashReferencedPaths returns the offered candidate paths whose exact path is a whole token in the
// text of an active entry of the working-copy stash.jsonl. A missing, unsafe, unreadable or
// malformed stash qualifies nothing and yields a warning.
func (r *FilesystemTopologyReaders) StashReferencedPaths(candidates []string) ([]string, string) {
	prefix := r.BacklogPrefix
	if prefix == "" {
		prefix = ".backlogit/"
	}
	rel := strings.TrimSuffix(prefix, "/") + "/stash.jsonl"
	if !pathNoLinks(r.Workspace, rel) {
		return nil, "stash.jsonl is missing, not a regular file, or reached through a symlink"
	}
	full := filepath.Join(r.Workspace, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return nil, "stash.jsonl is missing or not a regular file"
	}
	if info.Size() > 8<<20 {
		return nil, "stash.jsonl is too large"
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, "stash.jsonl could not be read: " + err.Error()
	}
	if !utf8.Valid(raw) {
		return nil, "stash.jsonl is not valid UTF-8"
	}
	want := make(map[string]bool, len(candidates))
	for _, c := range candidates {
		want[c] = true
	}
	found := map[string]bool{}
	for i, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, fmt.Sprintf("stash.jsonl line %d is malformed", i+1)
		}
		text, ok := entry["text"].(string)
		if !ok {
			return nil, fmt.Sprintf("stash.jsonl line %d has no string text", i+1)
		}
		if st, _ := entry["status"].(string); st == "archived" {
			continue
		}
		for tok := range want {
			if !found[tok] && stashMentionsPath(text, tok) {
				found[tok] = true
			}
		}
	}
	var accepted []string
	for _, c := range candidates {
		if found[c] {
			accepted = append(accepted, c)
		}
	}
	return accepted, ""
}

type stashReferenceReader interface {
	StashReferencedPaths(candidates []string) ([]string, string)
}

var stashNegationRe = regexp.MustCompile(`(?i)\b(?:not|never|don't|neither|nor|without|except)\s`)

func stashDelimiter(c rune) bool {
	return unicode.IsSpace(c) || c == '`' || c == '"' || c == '\'' || c == '(' || c == ')'
}

// stashMentionsPath reports whether path is a whole, positively stated, unquoted token of text.
// A token in single or double quotes, or preceded in the same clause by a negation phrase, is not a
// reference.
func stashMentionsPath(text, path string) bool {
	for from := 0; from < len(text); {
		i := strings.Index(text[from:], path)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(path)
		from = end
		if start > 0 {
			if r, _ := utf8.DecodeLastRuneInString(text[:start]); !stashDelimiter(r) {
				continue
			}
		}
		rest := strings.TrimLeft(text[end:], ".,;:")
		if rest != "" {
			if r, _ := utf8.DecodeRuneInString(rest); !stashDelimiter(r) {
				continue
			}
		}
		if start > 0 && end < len(text) {
			if q := text[start-1]; (q == '"' || q == '\'') && text[end] == q {
				continue
			}
		}
		if stashNegationRe.MatchString(stashClause(text[:start])) {
			continue
		}
		return true
	}
	return false
}

// stashClause returns the tail of prefix after the last clause boundary (newline, semicolon, or
// sentence punctuation followed by whitespace).
func stashClause(prefix string) string {
	cut := 0
	for i := 0; i < len(prefix); i++ {
		switch prefix[i] {
		case '\n', ';':
			cut = i + 1
		case '.', '!', '?':
			if i+1 < len(prefix) && (prefix[i+1] == ' ' || prefix[i+1] == '\t' || prefix[i+1] == '\n') {
				cut = i + 1
			}
		}
	}
	return prefix[cut:]
}

// isNewFileEntry reports whether a status record is an untracked or index-added regular candidate.
func isNewFileEntry(e WorktreeEntry) bool {
	return (e.Index == '?' && e.Worktree == '?') || (e.Index == 'A' && (e.Worktree == ' ' || e.Worktree == 'M'))
}

// newRegularFileWithinCap applies the lexical, symlink/reparse-point and size rules shared by every
// new-file carry-forward qualification.
func newRegularFileWithinCap(workspace, rel string) bool {
	if strings.ContainsAny(rel, "\\:") {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if strings.EqualFold(seg, ".git") {
			return false
		}
	}
	if !pathNoLinks(workspace, rel) {
		return false
	}
	info, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(rel)))
	return err == nil && info.Mode().IsRegular() && info.Size() <= DefaultMaxCarryForwardDocBytes
}

// stashDocCandidate reports whether a status record is a new regular Markdown file under the docs
// root, within the size cap, that passes the lexical and symlink/reparse-point rules (the stash
// reference is checked separately).
func stashDocCandidate(workspace string, e WorktreeEntry) bool {
	docsPrefix := ResolveDocsRoot(workspace) + "/"
	if !isNewFileEntry(e) || !strings.HasPrefix(e.Path, docsPrefix) || len(e.Path) == len(docsPrefix) {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(e.Path), ".md") {
		return false
	}
	return newRegularFileWithinCap(workspace, e.Path)
}

// IsCheckpointAmendmentStorePath reports whether rel is a file path inside the checkpoint amendment store.
func IsCheckpointAmendmentStorePath(rel string) bool {
	return strings.HasPrefix(rel, carryForwardAmendmentDir) && len(rel) > len(carryForwardAmendmentDir)
}

// checkpointAmendmentHeadPath maps a retained generation path to the current amendment record it
// depends on. ok is false for every other path.
func checkpointAmendmentHeadPath(rel string) (string, bool) {
	rest, found := strings.CutPrefix(rel, carryForwardAmendmentDir+"generations/")
	if !found {
		return "", false
	}
	root, rest, found := strings.Cut(rest, "/")
	if !found || root == "" {
		return "", false
	}
	slash := strings.LastIndexByte(rest, '/')
	if slash < 1 {
		return "", false
	}
	return carryForwardAmendmentDir + root + "/" + rest[:slash] + ".amendment.json", true
}

// CheckpointAmendmentCarryForwardSet returns the amendment store paths that qualify for carry-forward.
// Only NEW records qualify, and a new retained generation additionally requires that its head is clean
// or itself carried: a dirty head that does not qualify (modified, deleted, renamed, conflicted) withholds
// the generations that depend on it. This rule overrides configured carry-forward paths.
func CheckpointAmendmentCarryForwardSet(workspace string, entries []WorktreeEntry) map[string]bool {
	byPath := make(map[string][]WorktreeEntry, len(entries))
	for _, e := range entries {
		byPath[e.Path] = append(byPath[e.Path], e)
	}
	qualifies := func(path string) bool {
		g := byPath[path]
		return len(g) == 1 && CheckpointAmendmentNewRecord(workspace, g[0])
	}
	carried := map[string]bool{}
	for path := range byPath {
		if !qualifies(path) {
			continue
		}
		if head, ok := checkpointAmendmentHeadPath(path); ok && byPath[head] != nil && !qualifies(head) {
			continue
		}
		carried[path] = true
	}
	return carried
}

// CheckpointAmendmentNewRecord reports whether a status record is a NEW regular file in the checkpoint
// amendment store (current or retained generations). Carry-forward is for new entries only, so a
// modified, deleted or renamed tracked record never qualifies. Only amendment record filenames
// qualify; dot-prefixed atomic-write temporaries are never carried.
func CheckpointAmendmentNewRecord(workspace string, e WorktreeEntry) bool {
	if !isNewFileEntry(e) || !IsCheckpointAmendmentStorePath(e.Path) {
		return false
	}
	leaf := e.Path[strings.LastIndexByte(e.Path, '/')+1:]
	if strings.HasPrefix(leaf, ".") || !strings.HasSuffix(leaf, ".amendment.json") {
		return false
	}
	return newRegularFileWithinCap(workspace, e.Path)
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
	// Tool-managed runtime state (the Part B baseline, gate evidence) is never worktree dirt.
	visible := entries[:0:0]
	for _, e := range entries {
		if !IsIgnoredRuntimeStatePath(e.Path) {
			visible = append(visible, e)
		}
	}
	entries = visible

	var baseline *WorktreeBaseline
	var ownedPaths []string
	ownershipAvailable := false
	allowOwned := false
	if ar, ok := readers.(ownedPendingReader); ok {
		allowOwned = ar.AllowsOwnedPending()
	}
	if br, ok := readers.(WorktreeBaselineReader); ok {
		ownershipAvailable = true
		b, owned, berr := br.WorktreeBaseline()
		if berr != nil {
			check.Status = "blocked"
			check.Token = TokenWorktreeStatusUnavailable
			check.Message = "worktree baseline could not be read"
			check.Details["baseline_error"] = berr.Error()
			return check
		}
		baseline = b
		ownedPaths = owned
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

	// Correlate records by path: a path with several records (for example a staged deletion plus a
	// recreated untracked file) has index and working-tree states that cannot be staged faithfully.
	byPath := map[string][]WorktreeEntry{}
	var order []string
	for _, e := range entries {
		if _, seen := byPath[e.Path]; !seen {
			order = append(order, e.Path)
		}
		byPath[e.Path] = append(byPath[e.Path], e)
	}

	// Checkpoint amendment store records follow their own new-only rule, which overrides any
	// configured carry-forward directory or file covering the store.
	newAmendments := CheckpointAmendmentCarryForwardSet(workspace, entries)
	matchesConfigured := func(p string) bool {
		return !IsCheckpointAmendmentStorePath(p) && matchesCarryForward(p, prefixes, exactSet)
	}
	isCarried := func(p string) bool { return newAmendments[p] || matchesConfigured(p) }

	// Stash-referenced companion documents: independent qualification of new docs/ files.
	stashPaths := []string{}
	stashWarning := ""
	stashOK := map[string]bool{}
	if sr, ok := readers.(stashReferenceReader); ok {
		var cands []string
		for _, p := range order {
			g := byPath[p]
			if len(g) == 1 && !isCarried(p) && stashDocCandidate(workspace, g[0]) {
				cands = append(cands, p)
			}
		}
		if len(cands) > 0 {
			accepted, warn := sr.StashReferencedPaths(cands)
			stashWarning = warn
			offered := map[string]bool{}
			for _, c := range cands {
				offered[c] = true
			}
			for _, p := range accepted {
				if offered[p] && !stashOK[p] {
					stashOK[p] = true
					stashPaths = append(stashPaths, p)
				}
			}
		}
	}

	carried := []string{}
	blocking := []string{}
	divergent := []string{}
	owned := []string{}
	foreign := []string{}
	overlap := []string{}
	for _, path := range order {
		group := byPath[path]
		e := group[0]
		if baseline != nil && !isCarried(path) {
			if _, isForeign := baseline.ForeignPaths[path]; isForeign {
				if len(EvaluatePathIntersectionOwnership(ownedPaths, []string{path})) != 0 {
					overlap = append(overlap, path)
				} else {
					foreign = append(foreign, path)
				}
				continue
			}
		}
		if matchesConfigured(path) && !carryForwardPathSafe(workspace, path) {
			blocking = append(blocking, path)
			continue
		}
		if !stashOK[path] && !isCarried(e.Path) {
			if !ownershipAvailable {
				blocking = append(blocking, path)
				continue
			}
			if len(EvaluatePathIntersectionOwnership(ownedPaths, []string{path})) != 0 {
				if allowOwned && pathNoLinks(workspace, path) {
					owned = append(owned, path)
				} else {
					overlap = append(overlap, path)
				}
			} else {
				foreign = append(foreign, path)
			}
			continue
		}
		if len(group) > 1 {
			divergent = append(divergent, e.Path)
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
	d["stash_referenced_paths"] = stashPaths
	if allowOwned {
		d["owned_pending_paths"] = owned
	}
	d["foreign_excluded_paths"] = foreign
	d["foreign_ignored_paths"] = foreign
	if stashWarning != "" {
		d["stash_reference_warning"] = stashWarning
	}
	if ir, ok := readers.(carryForwardInfoReader); ok {
		source, sha, warning := ir.CarryForwardConfigInfo()
		d["carry_forward_source"] = source
		d["carry_forward_head_sha"] = sha
		if warning != "" {
			d["carry_forward_config_warning"] = warning
		}
	}
	switch {
	case len(overlap) > 0:
		check.Status = "blocked"
		check.Token = TokenForeignFileOverlap
		d["foreign_overlap_paths"] = overlap
		msg := "operator-modified file(s) are also agent-owned or were modified by the agent since the baseline: " + summarizePaths(overlap)
		if len(blocking) > 0 {
			d["blocking_paths"] = blocking
			msg += "; outside the carry-forward set: " + summarizePaths(blocking)
		}
		check.Message = msg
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
		if stashWarning != "" {
			parts = append(parts, "stash reference warning: "+stashWarning)
		}
		check.Message = "worktree is dirty (" + strings.Join(parts, "; ") + ")"
	case len(carried) > 0:
		check.Status = "passed"
		check.Token = TokenCarryForwardEligible
		check.Message = "only carry-forward paths are uncommitted"
	case len(owned) > 0:
		check.Status = "passed"
		check.Token = TokenWorktreeClean
		check.Message = "only agent-owned paths are uncommitted"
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
	if rel != ".gitignore" && !strings.HasPrefix(rel, carryForwardRoot) {
		return true
	}
	return pathNoLinks(workspace, rel)
}

// IsIgnoredRuntimeStatePath reports whether rel is tool-managed runtime state that is never worktree
// dirt: the Part B baseline snapshot and gate evidence under .gsd/gates/.
func IsIgnoredRuntimeStatePath(rel string) bool {
	return rel == WorktreeBaselinePath || strings.HasPrefix(rel, ".gsd/gates/")
}

// IsPartAFile reports whether rel is a Clean-Tree Contract Part A file, which may be dirty at any
// time: <backlog_dir>/stash.jsonl, .gitignore and .gsd/config.yaml.
func IsPartAFile(rel, backlogPrefix string) bool {
	return rel == ".gitignore" || rel == ".gsd/config.yaml" || rel == normalizeDirPrefix(backlogPrefix)+"stash.jsonl"
}

func uniqueSortedPaths(paths []string) []string {
	seen := make(map[string]bool, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ShouldCaptureWorktreeBaseline reports whether capture was explicitly requested.
func ShouldCaptureWorktreeBaseline(requested bool) bool {
	return requested
}

// EvaluatePathIntersectionOwnership returns foreign paths intersecting owned paths.
func EvaluatePathIntersectionOwnership(ownedPaths, dirtyForeignPaths []string) []string {
	norm := func(p string) string {
		s := strings.TrimSpace(filepath.ToSlash(p))
		for strings.HasPrefix(s, "./") {
			s = strings.TrimPrefix(s, "./")
		}
		return strings.TrimSuffix(s, "/")
	}
	var overlap []string
	for _, foreign := range dirtyForeignPaths {
		nf := norm(foreign)
		if nf == "" {
			continue
		}
		for _, owned := range ownedPaths {
			no := norm(owned)
			if no != "" && (nf == no || strings.HasPrefix(nf, no+"/") || strings.HasPrefix(no, nf+"/")) {
				overlap = append(overlap, foreign)
				break
			}
		}
	}
	return uniqueSortedPaths(overlap)
}

func canonicalGitBlobDigest(workspace, rel string) string {
	full := filepath.Join(workspace, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil {
		return ""
	}
	if !info.Mode().IsRegular() {
		return "irregular"
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return "unreadable"
	}
	return canonicalDigestBytes(rel, raw)
}

func canonicalDigestBytes(rel string, raw []byte) string {
	ext := strings.ToLower(filepath.Ext(rel))
	if ext != ".bat" && ext != ".cmd" {
		raw = safefs.NormalizeManagedTextBytes(rel, raw)
	}
	return sha256Hex(raw)
}

// worktreeFileDigest returns the SHA-256 of the working-tree file, "" when absent, and a stable
// marker for anything that is not a regular file.
func worktreeFileDigest(workspace, rel string) string {
	return canonicalGitBlobDigest(workspace, rel)
}

// indexFileDigest returns the SHA-256 of the staged content of rel, "" when it is not in the index.
func indexFileDigest(workspace, rel string) string {
	out, err := carryForwardGit(workspace, 16<<20, "--literal-pathspecs", "show", ":"+rel)
	if err != nil {
		return ""
	}
	return canonicalDigestBytes(rel, out)
}

func worktreeDeltaAllowed(rel, backlogPrefix string, prefixes []string, exact map[string]bool) bool {
	return IsPartAFile(rel, backlogPrefix) || IsIgnoredRuntimeStatePath(rel) || matchesCarryForward(rel, prefixes, exact)
}

func worktreeStatusAndConfig(workspace, backlogPrefix string) ([]WorktreeEntry, []string, map[string]bool, error) {
	r := &FilesystemTopologyReaders{Workspace: workspace, BacklogPrefix: backlogPrefix}
	entries, err := r.WorktreeStatus()
	if err != nil {
		return nil, nil, nil, err
	}
	cfg := r.config()
	exact := make(map[string]bool, len(cfg.Files))
	for _, f := range cfg.Files {
		exact[f] = true
	}
	return entries, cfg.Directories, exact, nil
}

// CaptureWorktreeBaseline snapshots every dirty path outside Part A, the ignored runtime state and
// the carry-forward set into the Part B baseline and persists it at WorktreeBaselinePath.
func CaptureWorktreeBaseline(workspace, backlogPrefix string) (WorktreeBaseline, error) {
	return CaptureWorktreeBaselineForShipment(workspace, backlogPrefix, "")
}

// CaptureWorktreeBaselineForShipment is CaptureWorktreeBaseline bound to a shipment ID.
func CaptureWorktreeBaselineForShipment(workspace, backlogPrefix, shipmentID string) (WorktreeBaseline, error) {
	old, err := LoadWorktreeBaseline(workspace)
	if err != nil {
		return WorktreeBaseline{}, err
	}
	if old != nil && old.ShipmentID != "" && old.ShipmentID != shipmentID {
		if !safeBacklogID(old.ShipmentID) {
			return WorktreeBaseline{}, errors.New("BASELINE_SHIPMENT_MISMATCH: prior shipment ID is invalid")
		}
		matches := 0
		terminal := false
		for _, dir := range DiscoverBacklogDirs(workspace) {
			p := filepath.Join(dir, old.ShipmentID+".md")
			if _, err := os.Lstat(p); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				return WorktreeBaseline{}, err
			}
			matches++
			fm, framed, err := closureFrontmatterOf(p)
			if err != nil || !framed || fm["artifact_type"] != "shipment" {
				return WorktreeBaseline{}, errors.New("BASELINE_SHIPMENT_MISMATCH: prior shipment is unreadable")
			}
			st, _ := fm["status"].(string)
			terminal = st == "shipped" || st == "abandoned" || st == "archived"
		}
		if matches != 1 || !terminal {
			return WorktreeBaseline{}, errors.New("BASELINE_SHIPMENT_MISMATCH: prior shipment is not terminal")
		}
	}
	entries, prefixes, exact, err := worktreeStatusAndConfig(workspace, backlogPrefix)
	if err != nil {
		return WorktreeBaseline{}, err
	}
	b := WorktreeBaseline{
		SchemaVersion: WorktreeBaselineSchemaVersion,
		ShipmentID:    shipmentID,
		CapturedAtUTC: time.Now().UTC().Format("2006-01-02T15:04:05Z"),
		ForeignPaths:  map[string]WorktreeBaselineEntry{},
	}
	if head, herr := carryForwardGit(workspace, 256, "rev-parse", "--verify", "--quiet", "HEAD^{commit}"); herr == nil {
		b.HeadSHA = strings.TrimSpace(string(head))
	}
	counts := map[string]int{}
	for _, e := range entries {
		counts[e.Path]++
	}
	var cands []string
	for _, e := range entries {
		if counts[e.Path] == 1 && !worktreeDeltaAllowed(e.Path, backlogPrefix, prefixes, exact) && stashDocCandidate(workspace, e) {
			cands = append(cands, e.Path)
		}
	}
	stashQualified := map[string]bool{}
	if len(cands) > 0 {
		sr := &FilesystemTopologyReaders{Workspace: workspace, BacklogPrefix: backlogPrefix}
		accepted, _ := sr.StashReferencedPaths(cands)
		for _, p := range accepted {
			stashQualified[p] = true
		}
	}
	for _, e := range entries {
		if worktreeDeltaAllowed(e.Path, backlogPrefix, prefixes, exact) || stashQualified[e.Path] {
			continue
		}
		b.ForeignPaths[e.Path] = WorktreeBaselineEntry{
			Path:           e.Path,
			IndexSHA256:    indexFileDigest(workspace, e.Path),
			WorktreeSHA256: worktreeFileDigest(workspace, e.Path),
		}
	}
	if err := writeWorktreeBaseline(workspace, b); err != nil {
		return WorktreeBaseline{}, err
	}
	return b, nil
}

func writeWorktreeBaseline(workspace string, b WorktreeBaseline) error {
	rel := WorktreeBaselinePath
	if !pathNoLinks(workspace, rel) || !pathNoLinks(workspace, ".gsd/x") {
		return errors.New("worktree baseline path is reached through a symlink or is not a regular file")
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	full := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return safefs.AtomicWriteManagedTextForRelPath(full, rel, append(raw, '\n'), 0o644)
}

// LoadWorktreeBaseline reads the persisted Part B baseline. An absent file yields (nil, nil); an
// unsafe, oversized, malformed or wrong-version file is an error so callers fail closed.
func LoadWorktreeBaseline(workspace string) (*WorktreeBaseline, error) {
	if !pathNoLinks(workspace, WorktreeBaselinePath) {
		return nil, errors.New("worktree baseline is reached through a symlink or is not a regular file")
	}
	full := filepath.Join(workspace, filepath.FromSlash(WorktreeBaselinePath))
	info, err := os.Lstat(full)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if info.Size() > 4<<20 {
		return nil, errors.New("worktree baseline is too large")
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	var b WorktreeBaseline
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("worktree baseline is malformed: %w", err)
	}
	if b.SchemaVersion != WorktreeBaselineSchemaVersion {
		return nil, fmt.Errorf("worktree baseline schema_version %q is not %q", b.SchemaVersion, WorktreeBaselineSchemaVersion)
	}
	if b.ForeignPaths == nil {
		b.ForeignPaths = map[string]WorktreeBaselineEntry{}
	}
	return &b, nil
}

// ClassifyWorktreeDeltas classifies the current dirty paths against the baseline. A dirty path that
// is neither allowed nor a baseline foreign path appeared after capture and is agent-originated, so
// it is Owned.
func ClassifyWorktreeDeltas(workspace, backlogPrefix string, baseline *WorktreeBaseline, agentOwnedPaths []string) (WorktreeDeltaClassification, error) {
	entries, prefixes, exact, err := worktreeStatusAndConfig(workspace, backlogPrefix)
	if err != nil {
		return WorktreeDeltaClassification{}, err
	}
	var cl WorktreeDeltaClassification
	seen := map[string]bool{}
	for _, e := range entries {
		p := e.Path
		if seen[p] {
			continue
		}
		seen[p] = true
		if worktreeDeltaAllowed(p, backlogPrefix, prefixes, exact) {
			cl.Allowed = append(cl.Allowed, p)
			continue
		}
		if baseline != nil {
			if _, ok := baseline.ForeignPaths[p]; ok {
				if len(EvaluatePathIntersectionOwnership(agentOwnedPaths, []string{p})) != 0 {
					cl.Overlap = append(cl.Overlap, p)
				} else {
					cl.Foreign = append(cl.Foreign, p)
				}
				continue
			}
		}
		if len(EvaluatePathIntersectionOwnership(agentOwnedPaths, []string{p})) != 0 {
			cl.Owned = append(cl.Owned, p)
		} else {
			cl.Foreign = append(cl.Foreign, p)
		}
	}
	return cl, nil
}

var fileBudgetHeadingRe = regexp.MustCompile(`(?i)^#{1,6}\s*file budget\b`)
var backtickSpanRe = regexp.MustCompile("`([^`]+)`")

// ShipmentOwnedPaths returns the File Budget paths declared by the member tasks of shipmentID.
// A missing shipment record yields no paths; an unreadable one is an error so callers fail closed.
func ShipmentOwnedPaths(workspace, shipmentID string) ([]string, error) {
	if !safeBacklogID(shipmentID) {
		return nil, fmt.Errorf("shipment id %q is not a valid backlog id", shipmentID)
	}
	dirs := DiscoverBacklogDirs(workspace)
	find := func(id string) string {
		for _, d := range dirs {
			p := filepath.Join(d, id+".md")
			if info, err := os.Lstat(p); err == nil && info.Mode().IsRegular() {
				return p
			}
		}
		return ""
	}
	shipPath := find(shipmentID)
	if shipPath == "" {
		return nil, nil
	}
	fm, _, err := closureFrontmatterOf(shipPath)
	if err != nil {
		return nil, fmt.Errorf("shipment %s: %w", shipmentID, err)
	}
	var out []string
	for _, id := range extractShipmentManifestIDs(fm) {
		if !safeBacklogID(id) {
			continue
		}
		p := find(id)
		if p == "" {
			continue
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("backlog item %s: %w", id, err)
		}
		inBudget := false
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimRight(line, "\r")
			switch {
			case strings.HasPrefix(line, "#"):
				inBudget = fileBudgetHeadingRe.MatchString(line)
			case inBudget:
				t := strings.TrimSpace(line)
				if !strings.HasPrefix(t, "-") && !strings.HasPrefix(t, "*") {
					continue
				}
				for _, m := range backtickSpanRe.FindAllStringSubmatch(t, -1) {
					if rel := pathpkg.Clean(m[1]); rel == m[1] && !strings.HasPrefix(rel, "/") && !strings.HasPrefix(rel, "../") && rel != ".." && !strings.ContainsAny(rel, "\\:") {
						out = append(out, rel)
					}
				}
			}
		}
	}
	return uniqueSortedPaths(out), nil
}

// pathNoLinks reports whether no component of rel below workspace is a symlink or reparse point and
// the final component is a regular file or absent.
func pathNoLinks(workspace, rel string) bool {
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
