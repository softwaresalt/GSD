// Package outputshape provides deterministic, cache-safe compaction for tool output.
package outputshape

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	// DefaultMaxTokens is the default whole-output token cap.
	DefaultMaxTokens = 2400
	// HardMaxTokens is the largest token cap accepted by ShapePure and Shape.
	HardMaxTokens = 2400
	// MaxSpillBytes bounds raw output eligible for spill persistence.
	MaxSpillBytes = 16 << 20
	// MaxSpillFiles bounds the number of retained spill files.
	MaxSpillFiles = 64
	// MaxTotalSpillBytes bounds retained spill data.
	MaxTotalSpillBytes    = 128 << 20
	foldSearchHeader      = "#S1\n"
	foldPathsHeader       = "#P1\n"
	foldSearchOwner       = "@"
	foldSearchEntryMarker = "  "
)

// ToolKind identifies the source grammar used during shaping.
type ToolKind string

const (
	// ToolKindUnknown leaves source-specific folding disabled.
	ToolKindUnknown ToolKind = ""
	// ToolKindSearch enables search-result folding.
	ToolKindSearch ToolKind = "search"
	// ToolKindPaths enables path-list folding.
	ToolKindPaths ToolKind = "paths"
	// ToolKindGoTest enables Go test output folding.
	ToolKindGoTest ToolKind = "go-test"
)

// Options controls pure shaping and spill persistence.
type Options struct {
	Kind          ToolKind
	MaxTokens     int
	ExactRead     bool
	DisableSpill  bool
	WorkspaceRoot string
}

// Result reports the shaped output and any spill side effect.
type Result struct {
	Shaped       string
	Kind         ToolKind
	Bypassed     bool
	Folded       bool
	Truncated    bool
	SpillPath    string
	SpillErr     error
	TokensBefore int
	TokensAfter  int
}

func setHarnessREDMarker(string) {}

// EstimateTokens returns the deterministic Go byte-ceiling token estimate.
func EstimateTokens(text string) int {
	return (len(text) + 3) / 4
}

// FoldSearch losslessly compacts owned search-match lines.
func FoldSearch(text string) (string, bool) {
	if strings.HasPrefix(text, foldSearchHeader) {
		return "", false
	}
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, foldSearchOwner) {
			return "", false
		}
	}
	paths := make(map[string]struct{})
	for _, line := range lines {
		path, _, _, _, ok := parseSearchLine(line)
		if ok && !isSuspectSearchPath(path) {
			paths[path] = struct{}{}
		}
	}
	if len(paths) == 0 {
		return "", false
	}

	ordered := make([]string, 0, len(paths))
	for path := range paths {
		ordered = append(ordered, path)
	}
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) == len(ordered[j]) {
			return ordered[i] < ordered[j]
		}
		return len(ordered[i]) > len(ordered[j])
	})

	out := make([]string, 0, len(lines))
	current := ""
	folded := 0
	for _, line := range lines {
		if strings.Contains(line, "  ") {
			return "", false
		}
		owner, sep, number, rest, ok := searchOwner(current, ordered, line)
		if !ok {
			if parseFoldedSearchEntry(line) {
				return "", false
			}
			out = append(out, line)
			continue
		}
		if owner != current {
			out = append(out, foldSearchOwner+owner)
			current = owner
		}
		out = append(out, foldSearchEntryMarker+number+string(sep)+" "+rest)
		folded++
	}
	if folded < 2 {
		return "", false
	}
	result := strings.Join(out, "\n")
	if len(result) >= len(text) {
		return "", false
	}
	result = foldSearchHeader + result
	if len(result) >= len(text) {
		return "", false
	}
	if UnfoldSearch(result) != text {
		return "", false
	}
	return result, true
}

// UnfoldSearch restores text produced by FoldSearch.
func UnfoldSearch(text string) string {
	if !strings.HasPrefix(text, foldSearchHeader) {
		return text
	}
	lines := strings.Split(strings.TrimPrefix(text, foldSearchHeader), "\n")
	out := make([]string, 0, len(lines))
	current := ""
	unfolded := 0
	for _, line := range lines {
		if strings.HasPrefix(line, foldSearchOwner) {
			owner := strings.TrimPrefix(line, foldSearchOwner)
			if owner == "" {
				return text
			}
			current = owner
			continue
		}
		if sep, number, rest, ok := foldedSearchEntry(line); ok {
			if current == "" {
				return text
			}
			out = append(out, current+string(sep)+number+string(sep)+rest)
			unfolded++
			continue
		}
		out = append(out, line)
	}
	if unfolded == 0 {
		return text
	}
	return strings.Join(out, "\n")
}

// FoldPaths losslessly compacts owned path-list entries.
func FoldPaths(text string) (string, bool) {
	lines := strings.Split(text, "\n")
	if len(lines) != 0 && (lines[0] == strings.TrimSuffix(foldPathsHeader, "\n")) {
		return "", false
	}
	trailing := text[len(strings.TrimRight(text, "\n")):]
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	entries := make([]string, 0, len(lines))
	notices := make([]string, 0)
	for _, line := range lines {
		if line == "" {
			return "", false
		}
		if isPathNotice(line) {
			notices = append(notices, line)
			continue
		}
		if len(notices) != 0 || !isPathListEntry(line) {
			return "", false
		}
		entries = append(entries, line)
	}
	if len(entries) < 3 {
		return "", false
	}

	out := make([]string, 0, len(entries)+len(notices)+4)
	current := ""
	haveCurrent := false
	for _, entry := range entries {
		bare := strings.TrimRight(entry, `\/`)
		cut := strings.LastIndexAny(bare, `\/`)
		head, name := bare[:cut+1], bare[cut+1:]
		if head == "." {
			return "", false
		}
		if !haveCurrent || head != current {
			shown := head
			if shown == "" {
				shown = "."
			}
			out = append(out, shown)
			current, haveCurrent = head, true
		}
		out = append(out, "  "+name)
	}
	out = append(out, notices...)
	result := strings.Join(out, "\n") + trailing
	if len(result) >= len(text) {
		return "", false
	}
	result = foldPathsHeader + result
	if len(result) >= len(text) {
		return "", false
	}
	if UnfoldPaths(result) != text {
		return "", false
	}
	return result, true
}

// UnfoldPaths restores text produced by FoldPaths.
func UnfoldPaths(text string) string {
	if !strings.HasPrefix(text, foldPathsHeader) {
		return text
	}
	lines := strings.Split(strings.TrimPrefix(text, foldPathsHeader), "\n")
	out := make([]string, 0, len(lines))
	current := ""
	unfolded := 0
	for i, line := range lines {
		if strings.HasPrefix(line, "  ") {
			if current == "" {
				return text
			}
			out = append(out, current+line[2:])
			unfolded++
			continue
		}
		if line == "" || isPathNotice(line) {
			out = append(out, line)
			continue
		}
		nextIsName := i+1 < len(lines) && strings.HasPrefix(lines[i+1], "  ")
		if nextIsName {
			if line == "." {
				current = ""
			} else {
				current = line
			}
		} else {
			out = append(out, line)
			current = ""
		}
	}
	if unfolded == 0 {
		return text
	}
	return strings.Join(out, "\n")
}

// FoldGoTest compacts passing Go test output while retaining failure loci.
func FoldGoTest(text string) (string, bool) {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	recognized := false
	okPackages, noTestPackages := 0, 0
	var retained []string
	var block []string

	flushBlock := func() {
		for _, line := range block {
			retained = append(retained, clipGoTestFailureAnchor(line))
		}
		block = nil
	}
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "=== RUN   "):
			recognized = true
			flushBlock()
			block = append(block, line)
		case strings.HasPrefix(line, "=== PAUSE "):
			recognized = true
			if len(block) == 0 {
				block = append(block, line)
			} else {
				block = append(block, line)
			}
		case strings.HasPrefix(line, "=== CONT  "):
			recognized = true
			block = append(block, line)
		case strings.HasPrefix(line, "--- PASS:"):
			recognized = true
			block = nil
		case strings.HasPrefix(line, "--- FAIL:"):
			recognized = true
			block = append(block, line)
			flushBlock()
		case isGoTestFlush(line):
			recognized = true
			flushBlock()
			if !containsLine(retained, line) {
				retained = append(retained, clipGoTestFailureAnchor(line))
			}
		case strings.HasPrefix(line, "ok  \t") || strings.HasPrefix(line, "ok\t"):
			recognized = true
			okPackages++
		case strings.HasPrefix(line, "?") && strings.Contains(line, "\t") &&
			strings.Contains(line, "[no test files]"):
			recognized = true
			noTestPackages++
		default:
			if line != "" {
				if len(block) != 0 {
					block = append(block, line)
				} else {
					retained = append(retained, clipGoTestFailureAnchor(line))
					recognized = recognized || isGoBuildError(line)
				}
			}
		}
	}
	flushBlock()
	if !recognized {
		return "", false
	}
	if len(retained) == 0 {
		parts := []string{fmt.Sprintf("ok %d packages", okPackages)}
		if noTestPackages != 0 {
			parts = append(parts, fmt.Sprintf("(%d [no test files])", noTestPackages))
		}
		result := strings.Join(parts, " ")
		if result == strings.TrimSuffix(text, "\n") {
			return "", false
		}
		return result, true
	}
	return strings.Join(retained, "\n"), true
}

// ShapePure deterministically shapes raw output without filesystem I/O.
func ShapePure(raw string, opts Options) Result {
	before := EstimateTokens(raw)
	result := Result{
		Shaped:       raw,
		Kind:         opts.Kind,
		TokensBefore: before,
		TokensAfter:  before,
	}
	if raw == "" || !utf8.ValidString(raw) || strings.HasPrefix(raw, "Error") || opts.ExactRead {
		result.Bypassed = true
		return result
	}

	maxTokens := effectiveMaxTokens(opts.MaxTokens)
	shaped := raw
	folded := false
	switch opts.Kind {
	case ToolKindSearch:
		if candidate, ok := FoldSearch(raw); ok && shapeGuard(raw, candidate) {
			shaped, folded = candidate, true
		}
	case ToolKindPaths:
		if candidate, ok := FoldPaths(raw); ok && shapeGuard(raw, candidate) {
			shaped, folded = candidate, true
		}
	case ToolKindGoTest:
		if candidate, ok := FoldGoTest(raw); ok && shapeGuard(raw, candidate) {
			shaped, folded = candidate, true
		}
	}

	truncated := false
	if EstimateTokens(shaped) > maxTokens {
		footer := omissionNotice(before)
		available := maxTokens*4 - len(footer)
		var candidate, body string
		if available > 0 {
			if opts.Kind == ToolKindGoTest {
				body = capGoTestBytes(shaped, available)
			} else {
				body = truncateUTF8(shaped, available)
			}
			candidate = body + footer
		}
		if candidate == "" || EstimateTokens(candidate) > maxTokens || !shapeGuard(raw, candidate) {
			candidate = truncateUTF8(raw, maxTokens*4)
			folded = false
		}
		shaped = candidate
		truncated = shaped != raw && EstimateTokens(shaped) <= maxTokens
	}

	if len(shaped) > len(raw) || jsonEscapedSize(shaped) > jsonEscapedSize(raw) {
		shaped = truncateUTF8(raw, maxTokens*4)
		truncated = shaped != raw
	}
	result.Shaped = shaped
	result.Folded = folded
	result.Truncated = truncated
	result.TokensAfter = EstimateTokens(shaped)
	return result
}

// Shape shapes raw output and persists eligible truncated raw output.
func Shape(raw string, opts Options) Result {
	result := ShapePure(raw, opts)
	if !result.Truncated || result.Bypassed || opts.DisableSpill || opts.WorkspaceRoot == "" || len(raw) > MaxSpillBytes {
		return result
	}

	path := spillRelativePath(raw)
	footer := "; full output: " + path
	maxBytes := effectiveMaxTokens(opts.MaxTokens) * 4
	withFooter := ""
	if len(footer) <= maxBytes {
		prefix := truncateUTF8(result.Shaped, maxBytes-len(footer))
		withFooter = prefix + footer
	}
	if withFooter != "" && EstimateTokens(withFooter) <= effectiveMaxTokens(opts.MaxTokens) &&
		shapeGuard(raw, withFooter) {
		if _, err := persistSpill(raw, opts.WorkspaceRoot); err != nil {
			result.SpillErr = err
			result.SpillPath = ""
			return result
		}
		result.Shaped, result.TokensAfter, result.SpillPath = withFooter, EstimateTokens(withFooter), path
		return result
	}

	result.SpillPath = ""
	result.SpillErr = errors.New("outputshape: spill pointer does not fit the output guard")
	return result
}

func spillRelativePath(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	leaf := hex.EncodeToString(sum[:]) + ".log"
	return filepath.ToSlash(filepath.Join(".gsd", "runtime", "logs", leaf))
}

func effectiveMaxTokens(maxTokens int) int {
	if maxTokens <= 0 || maxTokens > HardMaxTokens {
		return HardMaxTokens
	}
	return maxTokens
}

func shapeGuard(raw, candidate string) bool {
	return candidate != raw && len(candidate) < len(raw) &&
		EstimateTokens(candidate) < EstimateTokens(raw) &&
		jsonEscapedSize(candidate) <= jsonEscapedSize(raw)
}

func jsonEscapedSize(text string) int {
	size := 2
	for _, r := range text {
		switch {
		case r == '\\', r == '"', r == '\n', r == '\r', r == '\t':
			size += 2
		case r < 0x20:
			size += 6
		default:
			size += len(string(r))
		}
	}
	return size
}

func truncateUTF8(text string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(text) <= maxBytes {
		return text
	}
	end := maxBytes
	for end > 0 && !utf8.ValidString(text[:end]) {
		end--
	}
	return text[:end]
}

func capGoTest(text string, maxTokens int) string {
	return capGoTestBytes(text, maxTokens*4)
}

func capGoTestBytes(text string, budget int) string {
	if budget <= 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	ordered := make([]string, 0, len(lines))
	for priority := 0; priority < 4; priority++ {
		for _, line := range lines {
			class := 3
			switch {
			case strings.HasPrefix(line, "--- FAIL:"):
				class = 0
			case strings.HasPrefix(line, "FAIL\t"):
				class = 1
			case isGoBuildError(line):
				class = 2
			}
			if class == priority {
				ordered = append(ordered, line)
			}
		}
	}

	var kept []string
	used := 0
	seen := make(map[string]struct{})
	for _, line := range ordered {
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		line = truncateUTF8(line, 240)
		need := len(line)
		if len(kept) != 0 {
			need++
		}
		if used+need > budget {
			remaining := budget - used
			if len(kept) != 0 {
				remaining--
			}
			if remaining > 0 {
				line = truncateUTF8(line, remaining)
				kept = append(kept, line)
			}
			break
		}
		kept = append(kept, line)
		used += need
	}
	return strings.Join(kept, "\n")
}

func omissionNotice(totalTokens int) string {
	return fmt.Sprintf("\n[... lines omitted (%d tokens)]", totalTokens)
}

func clipGoTestFailureAnchor(line string) string {
	if strings.HasPrefix(line, "--- FAIL:") || line == "FAIL" ||
		strings.HasPrefix(line, "FAIL\t") || strings.HasPrefix(line, "panic:") ||
		strings.Contains(line, "WARNING: DATA RACE") || isGoBuildError(line) {
		return truncateUTF8(line, 240)
	}
	return line
}

func parseSearchLine(line string) (path string, sep byte, number, rest string, ok bool) {
	for i := 0; i < len(line); i++ {
		if line[i] != ':' && line[i] != '-' {
			continue
		}
		j := i + 1
		for j < len(line) && line[j] >= '0' && line[j] <= '9' {
			j++
		}
		if j == i+1 || j >= len(line) || line[j] != line[i] {
			continue
		}
		return line[:i], line[i], line[i+1 : j], line[j+1:], true
	}
	return "", 0, "", "", false
}

func searchOwner(current string, paths []string, line string) (owner string, sep byte, number, rest string, ok bool) {
	if current != "" {
		sep, number, rest, ok = ownedSearchTail(current, line)
		if ok {
			return current, sep, number, rest, true
		}
	}
	for _, path := range paths {
		sep, number, rest, ok = ownedSearchTail(path, line)
		if ok {
			return path, sep, number, rest, true
		}
	}
	return "", 0, "", "", false
}

func ownedSearchTail(path, line string) (byte, string, string, bool) {
	if len(line) <= len(path) || !strings.HasPrefix(line, path) {
		return 0, "", "", false
	}
	sep := line[len(path)]
	if sep != ':' && sep != '-' {
		return 0, "", "", false
	}
	tail := line[len(path)+1:]
	i := 0
	for i < len(tail) && tail[i] >= '0' && tail[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(tail) || tail[i] != sep {
		return 0, "", "", false
	}
	return sep, tail[:i], tail[i+1:], true
}

func foldedSearchEntry(line string) (byte, string, string, bool) {
	if len(line) < 4 || !strings.HasPrefix(line, foldSearchEntryMarker) {
		return 0, "", "", false
	}
	i := len(foldSearchEntryMarker)
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == len(foldSearchEntryMarker) || i+1 >= len(line) ||
		(line[i] != ':' && line[i] != '-') || line[i+1] != ' ' {
		return 0, "", "", false
	}
	return line[i], line[len(foldSearchEntryMarker):i], line[i+2:], true
}

func parseFoldedSearchEntry(line string) bool {
	if len(line) < 5 || !strings.HasPrefix(line, "  ") {
		return false
	}
	i := 2
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	return i > 2 && i+1 < len(line) && (line[i] == ':' || line[i] == '-') && line[i+1] == ' '
}

func isSuspectSearchPath(path string) bool {
	if path == "" || strings.HasPrefix(path, " ") || strings.TrimLeft(path, " \t") != path {
		return true
	}
	return strings.ContainsAny(path, "\"'=(){}<>") || strings.Contains(path, "  ")
}

func isPathNotice(line string) bool {
	return len(line) >= 2 && line[0] == '[' && line[len(line)-1] == ']'
}

func isPathListEntry(line string) bool {
	if !strings.ContainsAny(line, `\/`) || strings.ContainsAny(line, `*?"<>|`) ||
		strings.HasSuffix(line, `\`) || strings.HasSuffix(line, "/") ||
		strings.HasPrefix(line, " ") || strings.HasSuffix(line, " ") {
		return false
	}
	previousSpace := false
	for _, r := range line {
		if r < ' ' {
			return false
		}
		if r == ' ' && previousSpace {
			return false
		}
		previousSpace = r == ' '
	}
	colons := line
	if len(colons) >= 2 && colons[1] == ':' && ((colons[0] >= 'A' && colons[0] <= 'Z') ||
		(colons[0] >= 'a' && colons[0] <= 'z')) {
		colons = colons[2:]
	}
	if colon := strings.LastIndexByte(colons, ':'); colon >= 0 {
		if colon == 0 || !allASCIIDigits(colons[colon+1:]) || strings.Contains(colons[:colon], ":") {
			return false
		}
	}
	return !strings.HasPrefix(line, ".")
}

func allASCIIDigits(text string) bool {
	if text == "" {
		return false
	}
	for i := 0; i < len(text); i++ {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

func isGoTestFlush(line string) bool {
	return line == "FAIL" || strings.HasPrefix(line, "FAIL\t") ||
		strings.HasPrefix(line, "panic:") || strings.Contains(line, "WARNING: DATA RACE")
}

func isGoBuildError(line string) bool {
	trimmed := strings.TrimSpace(line)
	colon := strings.IndexByte(trimmed, ':')
	if colon <= 0 || colon+1 >= len(trimmed) {
		return false
	}
	i := colon + 1
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i == colon+1 {
		return false
	}
	if i < len(trimmed) && trimmed[i] == ':' {
		i++
		for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
			i++
		}
	}
	return i < len(trimmed) && trimmed[i] == ':'
}

func containsLine(lines []string, line string) bool {
	for _, existing := range lines {
		if existing == line {
			return true
		}
	}
	return false
}

type spillEntry struct {
	name    string
	size    int64
	modTime int64
}

func persistSpill(raw, workspaceRoot string) (string, error) {
	if len(raw) > MaxSpillBytes {
		return "", fmt.Errorf("outputshape: spill exceeds %d bytes", MaxSpillBytes)
	}
	rootPath, rootInfo, err := validateWorkspaceRoot(workspaceRoot)
	if err != nil {
		return "", err
	}
	wsRoot, err := os.OpenRoot(rootPath)
	if err != nil {
		return "", fmt.Errorf("outputshape: open workspace root: %w", err)
	}
	defer func() { _ = wsRoot.Close() }()
	openedRootInfo, err := wsRoot.Stat(".")
	if err != nil {
		return "", fmt.Errorf("outputshape: stat opened workspace root: %w", err)
	}
	if !os.SameFile(rootInfo, openedRootInfo) {
		return "", errors.New("outputshape: workspace root changed while opening")
	}

	gsdRoot, err := openPinnedDirectory(wsRoot, ".gsd", false)
	if err != nil {
		return "", err
	}
	defer func() { _ = gsdRoot.Close() }()

	runtimeRoot, err := openPinnedDirectory(gsdRoot, "runtime", true)
	if err != nil {
		return "", err
	}
	defer func() { _ = runtimeRoot.Close() }()

	logsRoot, err := openPinnedDirectory(runtimeRoot, "logs", true)
	if err != nil {
		return "", err
	}
	defer func() { _ = logsRoot.Close() }()

	leaf := filepath.Base(filepath.FromSlash(spillRelativePath(raw)))
	relative := spillRelativePath(raw)

	f, err := logsRoot.OpenFile(leaf, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		committed, verifyErr := verifyExistingSpill(logsRoot, leaf, raw)
		if verifyErr != nil {
			return "", fmt.Errorf("outputshape: existing spill conflict: %w", verifyErr)
		}
		if quotaErr := enforceSpillQuota(logsRoot, int64(len(raw)), leaf); quotaErr != nil {
			return "", quotaErr
		}
		committed, verifyErr = verifyExistingSpill(logsRoot, leaf, raw)
		if verifyErr != nil {
			return "", fmt.Errorf("outputshape: existing spill unreachable: %w", verifyErr)
		}
		if err := verifySpillReachable(rootPath, relative, raw, committed); err != nil {
			return "", fmt.Errorf("outputshape: existing spill not reachable from workspace: %w", err)
		}
		return relative, nil
	}
	if err != nil {
		return "", fmt.Errorf("outputshape: create spill: %w", err)
	}
	created := true
	defer func() {
		_ = f.Close()
		if created {
			_ = logsRoot.Remove(leaf)
		}
	}()
	if err := safefs.InspectRegularSingleLinkFile(f); err != nil {
		return "", fmt.Errorf("outputshape: inspect spill: %w", err)
	}
	if err := enforceSpillQuota(logsRoot, int64(len(raw)), leaf); err != nil {
		return "", err
	}
	if _, err := io.WriteString(f, raw); err != nil {
		return "", fmt.Errorf("outputshape: write spill: %w", err)
	}
	if err := f.Sync(); err != nil {
		return "", fmt.Errorf("outputshape: sync spill: %w", err)
	}
	if err := safefs.InspectRegularSingleLinkFile(f); err != nil {
		return "", fmt.Errorf("outputshape: re-inspect spill: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("outputshape: close spill: %w", err)
	}
	committed, err := verifyExistingSpill(logsRoot, leaf, raw)
	if err != nil {
		return "", fmt.Errorf("outputshape: verify spill reachability: %w", err)
	}
	if err := verifySpillReachable(rootPath, relative, raw, committed); err != nil {
		return "", fmt.Errorf("outputshape: spill not reachable from workspace: %w", err)
	}
	created = false
	return relative, nil
}

func validateWorkspaceRoot(root string) (string, os.FileInfo, error) {
	if root == "" {
		return "", nil, errors.New("outputshape: empty workspace root")
	}
	if strings.ContainsRune(root, 0) {
		return "", nil, errors.New("outputshape: workspace root contains NUL")
	}
	if strings.HasPrefix(root, `\\`) || strings.HasPrefix(root, "//") {
		return "", nil, fmt.Errorf("outputshape: rejecting UNC or device workspace root %q", root)
	}
	if runtime.GOOS == "windows" {
		volume := filepath.VolumeName(root)
		if len(volume) >= 2 && volume[1] == ':' && !filepath.IsAbs(root) {
			return "", nil, fmt.Errorf("outputshape: rejecting drive-relative workspace root %q", root)
		}
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", nil, fmt.Errorf("outputshape: canonicalize workspace root: %w", err)
	}
	if _, err := validateRootIdentity(abs); err != nil {
		return "", nil, err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", nil, fmt.Errorf("outputshape: resolve workspace root: %w", err)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", nil, fmt.Errorf("outputshape: canonicalize resolved root: %w", err)
	}
	info, err := validateRootIdentity(resolved)
	if err != nil {
		return "", nil, err
	}
	return resolved, info, nil
}

func validateRootIdentity(root string) (os.FileInfo, error) {
	if strings.ContainsRune(root, 0) || strings.HasPrefix(root, `\\`) || strings.HasPrefix(root, "//") {
		return nil, errors.New("outputshape: unsafe workspace root")
	}
	info, err := os.Lstat(root)
	if err != nil {
		return nil, fmt.Errorf("outputshape: inspect workspace root: %w", err)
	}
	if !info.IsDir() || backlogroot.IsSymlinkOrReparsePoint(root) {
		return nil, fmt.Errorf("outputshape: workspace root is not a real directory: %s", root)
	}
	volume := filepath.VolumeName(root)
	rest := strings.TrimPrefix(root, volume)
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' })
	current := volume + string(filepath.Separator)
	for _, part := range parts {
		current = filepath.Join(current, part)
		if backlogroot.IsSymlinkOrReparsePoint(current) {
			return nil, fmt.Errorf("outputshape: workspace root traverses symlink or reparse point: %s", current)
		}
	}
	return info, nil
}

func openPinnedDirectory(parent *os.Root, name string, create bool) (*os.Root, error) {
	info, err := parent.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) && create {
		if err := parent.Mkdir(name, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("outputshape: create %s: %w", name, err)
		}
		info, err = parent.Lstat(name)
	}
	if err != nil {
		return nil, fmt.Errorf("outputshape: inspect %s: %w", name, err)
	}
	if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, fmt.Errorf("outputshape: unsafe directory %s", name)
	}
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, fmt.Errorf("outputshape: open %s: %w", name, err)
	}
	opened, err := child.Stat(".")
	if err != nil {
		_ = child.Close()
		return nil, fmt.Errorf("outputshape: stat opened %s: %w", name, err)
	}
	after, err := parent.Lstat(name)
	if err != nil || !os.SameFile(info, opened) || !os.SameFile(opened, after) ||
		after.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		_ = child.Close()
		if err != nil {
			return nil, fmt.Errorf("outputshape: re-inspect %s: %w", name, err)
		}
		return nil, fmt.Errorf("outputshape: directory %s changed while opening", name)
	}
	return child, nil
}

func enforceSpillQuota(root *os.Root, incoming int64, incomingName string) error {
	dir, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("outputshape: open logs directory: %w", err)
	}
	dirEntries, readErr := dir.ReadDir(-1)
	closeErr := dir.Close()
	if readErr != nil {
		return fmt.Errorf("outputshape: read logs directory: %w", readErr)
	}
	if closeErr != nil {
		return fmt.Errorf("outputshape: close logs directory: %w", closeErr)
	}

	entries := make([]spillEntry, 0, len(dirEntries))
	var total int64
	for _, entry := range dirEntries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".log" || entry.Name() == incomingName {
			continue
		}
		info, err := root.Lstat(entry.Name())
		if err != nil {
			return fmt.Errorf("outputshape: inspect quota entry %s: %w", entry.Name(), err)
		}
		if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("outputshape: unsafe spill entry %s", entry.Name())
		}
		check, err := root.Open(entry.Name())
		if err != nil {
			return fmt.Errorf("outputshape: open quota entry %s: %w", entry.Name(), err)
		}
		inspectErr := safefs.InspectRegularSingleLinkFile(check)
		opened, statErr := check.Stat()
		after, lstatErr := root.Lstat(entry.Name())
		closeErr := check.Close()
		if inspectErr != nil {
			return fmt.Errorf("outputshape: inspect quota entry %s: %w", entry.Name(), inspectErr)
		}
		if statErr != nil {
			return fmt.Errorf("outputshape: stat quota entry %s: %w", entry.Name(), statErr)
		}
		if lstatErr != nil {
			return fmt.Errorf("outputshape: re-inspect quota entry %s: %w", entry.Name(), lstatErr)
		}
		if closeErr != nil {
			return fmt.Errorf("outputshape: close quota entry %s: %w", entry.Name(), closeErr)
		}
		if !os.SameFile(info, opened) || !os.SameFile(opened, after) {
			return fmt.Errorf("outputshape: quota entry %s changed while opening", entry.Name())
		}
		entries = append(entries, spillEntry{name: entry.Name(), size: opened.Size(), modTime: opened.ModTime().UnixNano()})
		total += opened.Size()
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].modTime == entries[j].modTime {
			return entries[i].name < entries[j].name
		}
		return entries[i].modTime < entries[j].modTime
	})

	for len(entries)+1 > MaxSpillFiles || total+incoming > MaxTotalSpillBytes {
		if len(entries) == 0 {
			return errors.New("outputshape: incoming spill exceeds retained quota")
		}
		oldest := entries[0]
		if err := root.Remove(oldest.name); err != nil {
			return fmt.Errorf("outputshape: evict spill %s: %w", oldest.name, err)
		}
		total -= oldest.size
		entries = entries[1:]
	}
	return nil
}

func verifyExistingSpill(root *os.Root, leaf, raw string) (os.FileInfo, error) {
	info, err := root.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		!spillPermissionsSecure(info.Mode()) || info.Size() != int64(len(raw)) {
		return nil, errors.New("spill is not a matching regular file")
	}
	f, err := root.Open(leaf)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if err := safefs.InspectRegularSingleLinkFile(f); err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil {
		return nil, err
	}
	after, err := root.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, opened) || !os.SameFile(opened, after) ||
		!spillPermissionsSecure(opened.Mode()) || !spillPermissionsSecure(after.Mode()) ||
		opened.Size() != int64(len(raw)) || after.Size() != int64(len(raw)) {
		return nil, errors.New("spill changed while opening")
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if len(data) != len(raw) {
		return nil, errors.New("spill size mismatch")
	}
	sum := sha256.Sum256(data)
	want := sha256.Sum256([]byte(raw))
	if sum != want {
		return nil, errors.New("spill digest mismatch")
	}
	final, err := root.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if !os.SameFile(opened, final) || !spillPermissionsSecure(final.Mode()) || final.Size() != int64(len(raw)) {
		return nil, errors.New("spill changed while verifying")
	}
	return final, nil
}

func verifySpillReachable(workspaceRoot, relative, raw string, expected os.FileInfo) error {
	data, reached, err := safefs.ReadContainedReviewFile(workspaceRoot, relative, MaxSpillBytes)
	if err != nil {
		return err
	}
	if reached == nil || expected == nil || !os.SameFile(expected, reached) {
		return errors.New("spill workspace path reaches a different file")
	}
	if len(data) != len(raw) || sha256.Sum256(data) != sha256.Sum256([]byte(raw)) {
		return errors.New("spill workspace path digest mismatch")
	}
	return nil
}

func spillPermissionsSecure(mode os.FileMode) bool {
	if runtime.GOOS == "windows" {
		return mode.Perm() == 0o600 || mode.Perm() == 0o666
	}
	return mode.Perm() == 0o600
}
