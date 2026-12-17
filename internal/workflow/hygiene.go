package workflow

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogexec"
	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"github.com/softwaresalt/GSD/internal/version"
)

func workflowBytesHaveGateReadFrontmatter(raw []byte) bool {
	text := strings.TrimPrefix(string(raw), "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return false
	}
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return false
	}
	frontmatter := rest[:end]
	var values map[string]any
	if err := yaml.Unmarshal([]byte(frontmatter), &values); err == nil {
		for _, key := range []string{
			"closure_status", "compaction_status", "compaction", "conditions",
			"closure_mode", "last_code_affecting_head", "merge_commit_sha",
			"close_path", "close_evidence",
		} {
			if _, ok := values[key]; ok {
				return true
			}
		}
		return false
	}
	for _, line := range strings.Split(frontmatter, "\n") {
		key, _, ok := strings.Cut(strings.TrimSpace(line), ":")
		key = strings.Trim(strings.TrimSpace(key), `"'`)
		if ok && slices.Contains([]string{
			"closure_status", "compaction_status", "compaction", "conditions",
			"closure_mode", "last_code_affecting_head", "merge_commit_sha",
			"close_path", "close_evidence",
		}, key) {
			return true
		}
	}
	return false
}

func runWorkflowPrePRFastHygiene(ctx context.Context, workspace, head, mergeBase string) error {
	if err := runWorkflowPrePRVerifyWorkspace(ctx, workspace); err != nil {
		return err
	}
	generic, err := preprci.RunGenericCIGates(ctx, workspace, mergeBase)
	if err != nil {
		return err
	}
	if !generic.Pass {
		return fmt.Errorf("fast pre-PR hygiene failed: %s", strings.Join(generic.Errors, "; "))
	}
	paths, err := workflowPrePRFastHygienePaths(ctx, workspace, mergeBase, head)
	if err != nil {
		return fmt.Errorf("list fast pre-PR hygiene paths: %w", err)
	}
	report, err := gates.EvaluateLineEndingPreflightContext(ctx, workspace, paths)
	if err != nil {
		return fmt.Errorf("fast pre-PR line-ending check: %w", err)
	}
	if report.HasViolations() {
		return fmt.Errorf(
			"fast pre-PR line-ending check failed: crlf=%d lone_cr=%d mixed=%d bom=%d missing_eof_newline=%d",
			report.CRLFCount,
			report.LoneCRCount,
			report.MixedNewlineCount,
			report.BOMCount,
			report.MissingEOFNewlineCount,
		)
	}
	return nil
}

func workflowPrePRFastHygienePaths(ctx context.Context, workspace, mergeBase, head string) ([]string, error) {
	rawPaths, err := workflowGitOutputBytes(
		ctx,
		workspace,
		"diff",
		"--name-only",
		"--diff-filter=ACMRT",
		"-z",
		mergeBase+"..."+head,
		"--",
	)
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0)
	for _, raw := range bytes.Split(rawPaths, []byte{0}) {
		if len(raw) == 0 {
			continue
		}
		rel, err := NormalizeOwnedPath(string(raw))
		if err != nil {
			return nil, err
		}
		paths = append(paths, rel)
	}
	return UniqueStrings(paths), nil
}

const workflowVerifyWorkspaceOutputLimit = 16 << 10

type workflowBoundedOutput struct {
	buffer    bytes.Buffer
	limit     int
	truncated bool
}

func (w *workflowBoundedOutput) Write(p []byte) (int, error) {
	original := len(p)
	remaining := w.limit - w.buffer.Len()
	if remaining > 0 {
		_, _ = w.buffer.Write(p[:min(remaining, len(p))])
	}
	if len(p) > remaining {
		w.truncated = true
	}
	return original, nil
}

func (w *workflowBoundedOutput) String() string {
	output := w.buffer.String()
	if w.truncated {
		output += "\n[output truncated]"
	}
	return output
}

func runWorkflowPrePRVerifyWorkspace(ctx context.Context, workspace string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fast pre-PR verify-workspace: %w", err)
	}
	stdout := workflowBoundedOutput{limit: workflowVerifyWorkspaceOutputLimit}
	stderr := workflowBoundedOutput{limit: workflowVerifyWorkspaceOutputLimit}
	exitCode := runWorkflowVerifyWorkspaceFunc(
		ctx,
		[]string{"--workspace", workspace, "--json"},
		&stdout,
		&stderr,
	)
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("fast pre-PR verify-workspace: %w", err)
	}
	if exitCode == 0 {
		return nil
	}
	raw := strings.TrimSpace(strings.Join([]string{stdout.String(), stderr.String()}, "\n"))
	excerpt := truncateWorkflowUTF8(
		strings.TrimSpace(preprci.RedactOutput([]byte(raw))),
		workflowVerifyWorkspaceOutputLimit,
	)
	if excerpt == "" {
		excerpt = "no output"
	}
	return fmt.Errorf(
		"fast pre-PR verify-workspace failed (exit %d): %s",
		exitCode,
		excerpt,
	)
}

func runWorkflowVerifyWorkspaceContext(
	ctx context.Context,
	args []string,
	stdout, stderr io.Writer,
) int {
	workspace := ""
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workspace":
			if i+1 >= len(args) {
				writeln(stderr, "verify-workspace requires --workspace <path>")
				return 2
			}
			i++
			workspace = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "Unknown verify-workspace argument: %s\n", args[i])
			return 2
		}
	}
	home, err := version.HomeE()
	if err != nil {
		writeln(stderr, err)
		return 1
	}
	report, err := verifyworkspace.VerifyWorkspaceMapContext(ctx, workspace, home, "")
	if err != nil {
		writeln(stderr, err)
		return 2
	}
	if emitJSON {
		raw, _ := json.MarshalIndent(report, "", "  ")
		writeln(stdout, string(raw))
	} else {
		writeln(stdout, report["status"])
	}
	if verifyworkspace.ReportHasFailures(report) {
		return 1
	}
	return 0
}

func isWorkflowPureProsePath(roots review.ReviewProseRootConfig, rel, mode string) bool {
	if mode != "100644" {
		return false
	}
	rel = filepath.ToSlash(rel)
	lower := strings.ToLower(rel)
	switch {
	case rel == "AGENTS.md",
		strings.HasPrefix(lower, ".github/"),
		strings.HasPrefix(lower, "templates/"),
		strings.HasPrefix(lower, "schemas/"),
		strings.HasPrefix(lower, ".backlogit/"),
		strings.HasPrefix(lower, ".backlog/"):
		return false
	}
	ext := strings.ToLower(path.Ext(lower))
	if ext != ".md" {
		return false
	}
	return review.ClassifyReviewFindingTier(
		roots, review.ReviewFindingInput{Path: rel},
	) == review.ReviewTierSemantic
}

func isWorkflowCodeTreeExcludedPathWithRuntime(
	roots review.ReviewProseRootConfig, rel, mode string, ignoredUntracked bool,
) bool {
	if ignoredUntracked && isWorkflowIgnoredRuntimePath(rel) {
		return true
	}
	return isWorkflowPureProsePath(roots, rel, mode)
}

func isWorkflowIgnoredRuntimePath(rel string) bool {
	// These roots are execution-owned, disposable state, not product source.
	// Excluding them must not broaden into source directories: build-like roots
	// are still enumerated and sniffed for source markers by the caller.
	rel = filepath.ToSlash(rel)
	lower := strings.ToLower(rel)
	if rel == ".copilot/kbdb-mcp-shim.cjs" {
		return false
	}
	switch {
	case strings.HasPrefix(lower, ".copilot/"),
		strings.HasPrefix(lower, ".github/copilot/"),
		lower == ".vscode/mcp.json",
		lower == ".cursor/mcp.json",
		lower == ".claude/mcp.json",
		strings.HasPrefix(lower, ".worktrees/"),
		strings.HasPrefix(lower, ".proof-scratch/"),
		strings.HasPrefix(lower, "docs/scratch/"),
		isWorkflowBacklogRuntimePath(lower),
		strings.HasPrefix(lower, ".gsd/staging/"),
		strings.HasPrefix(lower, ".gsd/metrics/"),
		strings.HasPrefix(lower, ".gsd/test-graphs/"),
		strings.HasPrefix(lower, ".gsd/runtime/"),
		strings.HasPrefix(lower, ".gsd/gates/"),
		strings.HasPrefix(lower, ".gsd/cache/"),
		strings.HasPrefix(lower, ".gsd/logs/"),
		strings.HasPrefix(lower, ".gsd/sessions/"),
		strings.HasPrefix(lower, ".gsd/state/"),
		lower == ".gsd/gsd",
		lower == ".gsd/gsd.exe",
		lower == ".gsd/sha256sums",
		lower == ".gsd/runtime-manifest.json",
		lower == ".gsd/activation-intent.json",
		lower == ".gsd/worktree-baseline.json":
		return true
	}
	if base := path.Base(lower); base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	for _, dir := range []string{
		".git", ".cache", "cache", "node_modules", ".yarn", ".pnpm-store", "bun-cache", "vendor", "pods",
		".gradle", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
		".tox", ".nox", ".venv", "venv", ".bin", "bin", "obj", "build", "dist",
		"target", "out", "coverage", ".engram", ".kbdb",
	} {
		if workflowPathHasSegment(lower, dir) {
			return true
		}
	}
	switch path.Base(lower) {
	case ".backlogit.db", "backlogit.db", "hooks_queue.jsonl":
		return isWorkflowBacklogRootPath(lower)
	}
	if strings.HasPrefix(path.Base(lower), ".") && strings.HasSuffix(lower, ".lock") {
		return true
	}
	if isWorkflowBacklogRootPath(lower) {
		base := path.Base(lower)
		if strings.HasSuffix(base, ".db") || strings.HasSuffix(base, ".db-shm") ||
			strings.HasSuffix(base, ".db-wal") {
			return true
		}
	}
	if !strings.HasPrefix(lower, ".gsd/") || strings.Contains(strings.TrimPrefix(lower, ".gsd/"), "/") {
		return false
	}
	ext := strings.ToLower(path.Ext(lower))
	return ext == ".exe" || ext == ".old" || ext == ".bak" || ext == ".zip"
}

func isWorkflowBacklogRootPath(lower string) bool {
	return strings.HasPrefix(lower, ".backlog/") ||
		strings.HasPrefix(lower, ".backlogit/")
}

func isWorkflowBacklogRuntimePath(lower string) bool {
	for _, root := range backlogroot.CandidateNames {
		prefix := root + "/"
		if strings.HasPrefix(lower, prefix+".locks/") ||
			lower == prefix+"hooks_queue.jsonl" ||
			strings.HasPrefix(lower, prefix+"runtime/") ||
			strings.HasPrefix(lower, prefix+"logs/") {
			return true
		}
	}
	return false
}

func workflowPathHasSegment(rel, segment string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	for _, part := range strings.Split(rel, "/") {
		if part == segment {
			return true
		}
	}
	return false
}

func isWorkflowIgnoredBacklogitBinary(workspace, rel string) (bool, error) {
	name := path.Base(rel)
	if (name != "backlogit" && name != "backlogit.exe") || !slices.Contains(backlogroot.CandidateNames, path.Dir(rel)) {
		return false, nil
	}
	abs, err := ops.ResolveContainedPath(workspace, rel)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(rel)))
	if err != nil || !info.Mode().IsRegular() {
		return false, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }()
	if name == "backlogit.exe" {
		digest := sha256.New()
		if _, err := io.Copy(digest, f); err != nil {
			return false, err
		}
		return hex.EncodeToString(digest.Sum(nil)) == backlogexec.PublishedWindowsAMD64SHA256, nil
	}
	var magic [4]byte
	if _, err := io.ReadFull(f, magic[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		return false, err
	}
	// Linux Backlogit init installs this extensionless ELF alongside its data.
	return string(magic[:]) == "\x7fELF", nil
}

func isWorkflowRootIgnoredRuntimeArtifact(workspace, rel string) (bool, error) {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	if rel == "" || strings.Contains(rel, "/") {
		return false, nil
	}
	lower := strings.ToLower(rel)
	knownArtifact := false
	for _, suffix := range []string{
		".exe", ".exe~", ".dll", ".so", ".dylib", ".test", ".out", ".zip",
	} {
		if strings.HasSuffix(lower, suffix) {
			knownArtifact = true
			break
		}
	}
	if !knownArtifact {
		return false, nil
	}
	abs, err := ops.ResolveContainedPath(workspace, rel)
	if err != nil {
		return false, fmt.Errorf("resolve %s: %w", rel, err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return false, fmt.Errorf("inspect %s: %w", rel, err)
	}
	return info.Mode().IsRegular(), nil
}

func isWorkflowEditorLocalArtifact(rel string) bool {
	switch strings.ToLower(path.Ext(strings.Trim(filepath.ToSlash(rel), "/"))) {
	case ".code-workspace", ".copilot", ".prj", ".pui":
		return true
	}
	return false
}

func isWorkflowIgnoredSourceSniffPath(rel string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	lower := strings.ToLower(rel)
	if isWorkflowManagedBinRuntimePath(lower) {
		return false
	}
	if workflowPathHasIgnoredDependencyOrVCSMetadata(lower) {
		return false
	}
	if strings.HasPrefix(lower, "docs/scratch/") {
		return true
	}
	for _, dir := range []string{
		".cache", "cache", "vendor", ".bin", "bin", "obj", "build",
		"dist", "target", "out", "coverage",
	} {
		if workflowPathHasSegment(lower, dir) {
			return true
		}
	}
	return false
}

func isWorkflowManagedBinRuntimePath(rel string) bool {
	rel = strings.Trim(filepath.ToSlash(rel), "/")
	lower := strings.ToLower(rel)
	for _, dir := range []string{"bun-cache", "mcp", "mingit", "py", "tmp"} {
		root := ".bin/" + dir
		if lower == root || strings.HasPrefix(lower, root+"/") {
			return true
		}
	}
	return false
}

func workflowPathHasIgnoredDependencyOrVCSMetadata(rel string) bool {
	for _, dir := range []string{
		".git", ".hg", ".svn", "node_modules", ".yarn", ".pnpm-store", "bun-cache", "pods",
		".gradle", "__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
		".tox", ".nox", ".venv", "venv",
	} {
		if workflowPathHasSegment(strings.ToLower(rel), dir) {
			return true
		}
	}
	return false
}

func inspectWorkflowIgnoredSourceMarker(workspace, rel string) error {
	rel, err := NormalizeOwnedPath(rel)
	if err != nil {
		return fmt.Errorf("inspect ignored source marker: %w", err)
	}
	if workflowPathHasIgnoredDependencyOrVCSMetadata(rel) {
		return nil
	}
	base := path.Base(strings.ToLower(rel))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return nil
	}
	if workflowIsKnownSourceExtension(path.Ext(strings.ToLower(rel))) {
		return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
	}
	parent, err := ops.ResolveContainedPath(workspace, filepath.FromSlash(path.Dir(rel)))
	if err != nil {
		return fmt.Errorf("resolve ignored runtime path %s: %w", rel, err)
	}
	abs := filepath.Join(parent, filepath.FromSlash(path.Base(rel)))
	info, err := os.Lstat(abs)
	if err != nil {
		return fmt.Errorf("inspect ignored runtime path %s: %w", rel, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	if isWorkflowIgnoredDocsScratchPath(rel) {
		ext := strings.ToLower(path.Ext(rel))
		if info.Mode()&0o111 != 0 || ext == ".exe" || ext == ".com" {
			return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
		}
	}
	file, err := os.Open(abs)
	if err != nil {
		return fmt.Errorf("inspect ignored runtime path %s: %w", rel, err)
	}
	var prefix [2]byte
	n, readErr := io.ReadFull(file, prefix[:])
	closeErr := file.Close()
	if readErr != nil && readErr != io.ErrUnexpectedEOF && readErr != io.EOF {
		readErr = fmt.Errorf("inspect ignored runtime path %s: %w", rel, readErr)
		if closeErr != nil {
			return errors.Join(readErr, fmt.Errorf("close ignored runtime path %s: %w", rel, closeErr))
		}
		return readErr
	}
	if closeErr != nil {
		return fmt.Errorf("close ignored runtime path %s: %w", rel, closeErr)
	}
	if n == len(prefix) && prefix == [2]byte{'#', '!'} {
		return fmt.Errorf("code-relevant working tree is dirty: %s", rel)
	}
	return nil
}

func isWorkflowIgnoredDocsScratchPath(rel string) bool {
	return strings.HasPrefix(strings.ToLower(filepath.ToSlash(rel)), "docs/scratch/")
}

func workflowIsKnownSourceExtension(ext string) bool {
	switch ext {
	case ".go", ".py", ".pyi", ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx",
		".mts", ".cts", ".rs", ".c", ".h", ".cc", ".cpp", ".cxx", ".hh",
		".hpp", ".hxx", ".java", ".kt", ".kts", ".cs", ".csx", ".fs", ".fsx",
		".vb", ".vbs", ".sh", ".bash", ".zsh", ".fish", ".ksh", ".ps1",
		".psm1", ".psd1", ".bat", ".cmd", ".rb", ".rake", ".php", ".pl",
		".pm", ".lua", ".swift", ".scala", ".sc", ".dart", ".ex", ".exs",
		".erl", ".hrl", ".hs", ".lhs", ".clj", ".cljs", ".cljc", ".edn",
		".groovy", ".gradle", ".s", ".asm", ".sql", ".vue", ".svelte":
		return true
	default:
		return false
	}
}

func workflowWorkingTreePathMode(workspace, rel string) (string, error) {
	return workflowWorkingTreePathModeContext(context.Background(), workspace, rel)
}

func workflowWorkingTreePathModeContext(
	ctx context.Context,
	workspace, rel string,
) (string, error) {
	normalized, err := NormalizeOwnedPath(rel)
	if err != nil {
		return "", err
	}
	state, err := workflowReadWorkingTreeBatchState(ctx, workspace, []string{normalized})
	if err != nil {
		return "", err
	}
	return state.Modes[normalized], nil
}

func workflowGitEntryMode(raw []byte) string {
	for _, record := range bytes.Split(raw, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		meta := record
		if tab := bytes.IndexByte(meta, '\t'); tab >= 0 {
			meta = meta[:tab]
		}
		fields := bytes.Fields(meta)
		if len(fields) > 0 {
			return string(fields[0])
		}
	}
	return ""
}

func boolCount(values ...bool) int {
	count := 0
	for _, value := range values {
		if value {
			count++
		}
	}
	return count
}
