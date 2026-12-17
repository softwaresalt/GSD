package preprci

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/frontmatter"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

var extraSecretPattern = regexp.MustCompile(`(?i)(eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}|(?:xox[baprs]-|npm_|pypi-)[A-Za-z0-9_-]{10,}|sig=[A-Za-z0-9%+/=._-]{16,})`)

const (
	genericGateGitArgvLimit        = 16 << 10
	genericGateMaxBlobBytes        = 4 << 20
	genericGateMaxAggregateBytes   = 16 << 20
	genericGateMaxBatchOutputBytes = genericGateMaxAggregateBytes + (512 << 10)
)

var (
	genericGateExecFixedArgv = ops.ExecFixedArgv
	genericGateHex40         = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

type GenericGateReport struct {
	Pass   bool     `json:"pass"`
	Errors []string `json:"errors,omitempty"`
	Output string   `json:"output,omitempty"`
}

func RedactOutput(raw []byte) string {
	text := extraSecretPattern.ReplaceAllString(string(raw), "[REDACTED]")
	text = shipmentclose.Redact(strings.ToValidUTF8(text, "\uFFFD"))
	shaped := outputshape.ShapePure(text, outputshape.Options{Kind: outputshape.ToolKindUnknown})
	return shaped.Shaped
}

func RunGenericCIGates(ctx context.Context, workspace, mergeBase string) (GenericGateReport, error) {
	report := GenericGateReport{Pass: true}
	mergeBase, err := validatedGenericMergeBase(mergeBase)
	if err != nil {
		return report, err
	}
	paths, err := changedTrackedFiles(ctx, workspace, mergeBase)
	if err != nil {
		return report, err
	}
	attrs, err := gitLineAttributesBatch(ctx, workspace, paths)
	if err != nil {
		return report, err
	}
	filtered := make([]string, 0, len(paths))
	seen := make(map[string]bool, len(paths))
	for _, rel := range paths {
		if seen[rel] {
			continue
		}
		seen[rel] = true
		pathAttrs := attrs[rel]
		if pathAttrs.text == "unset" {
			continue
		}
		isMarkdown := strings.EqualFold(filepath.Ext(rel), ".md") &&
			!strings.HasPrefix(rel, ".backlogit/") &&
			!strings.HasPrefix(rel, "references/")
		if isMarkdown || managedLineText(pathAttrs) {
			filtered = append(filtered, rel)
		}
	}
	oids, err := gitBlobOIDsBatch(ctx, workspace, filtered)
	if err != nil {
		return report, err
	}
	blobs, err := readGitBlobsByOID(ctx, workspace, oids)
	if err != nil {
		return report, err
	}
	if err := checkMarkdown(paths, blobs); err != nil {
		report.Pass = false
		report.Errors = append(report.Errors, err.Error())
	}
	if err := checkLineHygiene(paths, attrs, blobs); err != nil {
		report.Pass = false
		report.Errors = append(report.Errors, err.Error())
	}
	return report, nil
}

// CheckPendingMarkdown validates the index and worktree versions independently.
func CheckPendingMarkdown(ctx context.Context, workspace string) error {
	git := func(args ...string) ([]byte, error) {
		result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: append([]string{"git", "--no-optional-locks"}, args...),
			Dir: workspace, WorkspaceRoot: workspace, Env: gates.SanitizedGitEnv(),
			MaxOutputBytes: genericGateMaxBlobBytes,
		})
		if err != nil {
			return nil, err
		}
		if result.ExitCode != 0 {
			return nil, fmt.Errorf("git %s: %s", args[0], RedactOutput(result.Stderr))
		}
		return result.Stdout, nil
	}
	for _, layer := range []struct {
		name string
		args []string
	}{
		{"staged", []string{"diff", "--cached", "--name-only", "--no-renames", "--diff-filter=ACMTU", "-z", "--"}},
		{"unstaged", []string{"diff", "--name-only", "--no-renames", "--diff-filter=ACMTU", "-z", "--"}},
		{"untracked", []string{"ls-files", "--others", "--exclude-standard", "-z", "--"}},
	} {
		list, err := git(layer.args...)
		if err != nil {
			return fmt.Errorf("%s documents: %w", layer.name, err)
		}
		for _, path := range bytes.Split(list, []byte{0}) {
			rel := string(path)
			if !markdownGatePath(rel) {
				continue
			}
			var data []byte
			if layer.name == "staged" {
				data, err = git("cat-file", "blob", ":"+rel)
			} else {
				data, _, err = ops.ReadContainedReviewFile(workspace, rel, genericGateMaxBlobBytes)
			}
			if err == nil {
				err = checkMarkdown([]string{rel}, map[string][]byte{rel: data})
			}
			if err != nil {
				return fmt.Errorf("%s document %q: %w", layer.name, rel, err)
			}
		}
	}
	return nil
}

func markdownGatePath(rel string) bool {
	return strings.EqualFold(filepath.Ext(rel), ".md") &&
		!strings.HasPrefix(rel, ".backlogit/") && !strings.HasPrefix(rel, "references/")
}

func validatedGenericMergeBase(raw string) (string, error) {
	mergeBase := strings.TrimSpace(raw)
	if mergeBase == "" {
		return "", fmt.Errorf("merge base is empty")
	}
	if strings.HasPrefix(mergeBase, "-") {
		return "", fmt.Errorf("invalid merge base %q: must not start with '-'", mergeBase)
	}
	return mergeBase, nil
}

func checkMarkdown(paths []string, blobs map[string][]byte) error {
	seen := map[string]bool{}
	for _, rel := range paths {
		if seen[rel] || !markdownGatePath(rel) {
			continue
		}
		seen[rel] = true
		data, ok := blobs[rel]
		if !ok {
			continue
		}
		body, err := markdownGateBody(data)
		if err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		inFence, h1 := false, 0
		for _, line := range strings.Split(body, "\n") {
			if strings.HasPrefix(line, "```") {
				inFence = !inFence
			}
			if !inFence && strings.HasPrefix(line, "# ") {
				h1++
			}
		}
		if h1 != 1 {
			return fmt.Errorf("%s: MD025 H1 count %d", rel, h1)
		}
	}
	return nil
}

func markdownGateBody(data []byte) (string, error) {
	text := strings.ReplaceAll(string(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t") != "---" {
		return text, nil
	}
	parsed := frontmatter.ParseFrontmatter([]byte(text), frontmatter.ModeInstalled)
	if parsed.Error != nil {
		return "", fmt.Errorf("frontmatter parse error: %s", parsed.Error.Message)
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t") == "---" {
			return strings.Join(lines[i+1:], "\n"), nil
		}
	}
	return "", fmt.Errorf("frontmatter parse error: unclosed frontmatter")
}

func changedTrackedFiles(ctx context.Context, workspace, mergeBase string, pathspec ...string) ([]string, error) {
	args := []string{"git", "diff", "--name-only", "-z"}
	if strings.EqualFold(mergeBase, "HEAD") {
		args = append([]string{"git", "ls-files", "-z"}, pathspec...)
	} else {
		args = append(args, "--diff-filter=ACMRT", mergeBase+"...HEAD", "--")
		args = append(args, pathspec...)
	}
	result, err := genericGateExecFixedArgv(ctx, ops.ExecSpec{Allowlist: []string{"git"}, Argv: args, Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git changed-files: %s", RedactOutput(result.Stderr))
	}
	raw := bytes.Split(result.Stdout, []byte{0})
	paths := make([]string, 0, len(raw))
	for _, rel := range raw {
		if len(rel) != 0 {
			paths = append(paths, string(rel))
		}
	}
	return paths, nil
}

func checkLineHygiene(paths []string, attrs map[string]gitLineAttrs, blobs map[string][]byte) error {
	for _, path := range paths {
		if path == "" {
			continue
		}
		pathAttrs, ok := attrs[path]
		if !ok || !managedLineText(pathAttrs) {
			continue
		}
		data, ok := blobs[path]
		if !ok {
			continue
		}
		if !utf8.Valid(data) {
			return fmt.Errorf("%s: managed text is not valid UTF-8", path)
		}
		if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
			return fmt.Errorf("%s: BOM in managed text", path)
		}
		if pathAttrs.eol == "lf" && bytes.Contains(data, []byte{'\r'}) {
			return fmt.Errorf("%s: CR byte in committed blob", path)
		}
	}
	return nil
}

type gitLineAttrs struct {
	text string
	eol  string
}

func managedLineText(attrs gitLineAttrs) bool {
	return attrs.text == "set" || attrs.eol != "" && attrs.eol != "unspecified"
}

func gitLineAttributesBatch(ctx context.Context, workspace string, paths []string) (map[string]gitLineAttrs, error) {
	attrs := make(map[string]gitLineAttrs, len(paths))
	prefix := []string{"git", "--no-optional-locks", "--literal-pathspecs", "check-attr", "-z", "text", "eol", "--"}
	chunks, err := genericGateArgvChunks(prefix, paths)
	if err != nil {
		return nil, err
	}
	for _, chunk := range chunks {
		argv := append(append([]string{}, prefix...), chunk...)
		result, err := genericGateExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv,
			Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
		})
		if err != nil {
			return nil, err
		}
		if result.ExitCode != 0 {
			return nil, fmt.Errorf("git check-attr: %s", RedactOutput(result.Stderr))
		}
		fields := bytes.Split(result.Stdout, []byte{0})
		if len(fields) == 0 || len(fields[len(fields)-1]) != 0 {
			return nil, fmt.Errorf("git check-attr: malformed unterminated output")
		}
		fields = fields[:len(fields)-1]
		if len(fields)%3 != 0 {
			return nil, fmt.Errorf("git check-attr: malformed output")
		}
		allowed := make(map[string]bool, len(chunk))
		for _, rel := range chunk {
			allowed[rel] = true
		}
		seen := make(map[string]map[string]bool, len(chunk))
		for i := 0; i < len(fields); i += 3 {
			rel, key, value := string(fields[i]), string(fields[i+1]), string(fields[i+2])
			if !allowed[rel] || (key != "text" && key != "eol") {
				return nil, fmt.Errorf("git check-attr: malformed record for %q", rel)
			}
			if seen[rel] == nil {
				seen[rel] = make(map[string]bool, 2)
			}
			if seen[rel][key] {
				return nil, fmt.Errorf("git check-attr: duplicate %s record for %q", key, rel)
			}
			seen[rel][key] = true
			current := attrs[rel]
			switch key {
			case "text":
				current.text = value
			case "eol":
				current.eol = value
			}
			attrs[rel] = current
		}
		for _, rel := range chunk {
			if len(seen[rel]) != 2 {
				return nil, fmt.Errorf("git check-attr: incomplete attributes for %q", rel)
			}
		}
	}
	return attrs, nil
}

func genericGateArgvChunks(prefix, values []string) ([][]string, error) {
	prefixBytes := 0
	for _, value := range prefix {
		prefixBytes += len(value) + 1
	}
	if prefixBytes >= genericGateGitArgvLimit {
		return nil, fmt.Errorf("git argv prefix is too large")
	}
	var chunks [][]string
	var chunk []string
	used := prefixBytes
	for _, value := range values {
		valueBytes := len(value) + 1
		if prefixBytes+valueBytes >= genericGateGitArgvLimit {
			return nil, fmt.Errorf("git path is too large for bounded argv: %q", value)
		}
		if len(chunk) > 0 && used+valueBytes >= genericGateGitArgvLimit {
			chunks = append(chunks, chunk)
			chunk = nil
			used = prefixBytes
		}
		chunk = append(chunk, value)
		used += valueBytes
	}
	if len(chunk) > 0 {
		chunks = append(chunks, chunk)
	}
	return chunks, nil
}

func gitBlobOIDsBatch(ctx context.Context, workspace string, paths []string) (map[string]string, error) {
	result := make(map[string]string, len(paths))
	prefix := []string{"git", "--no-optional-locks", "--literal-pathspecs", "ls-tree", "-z", "HEAD", "--"}
	chunks, err := genericGateArgvChunks(prefix, paths)
	if err != nil {
		return nil, err
	}
	for _, chunk := range chunks {
		argv := append(append([]string{}, prefix...), chunk...)
		execResult, err := genericGateExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv,
			Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
		})
		if err != nil {
			return nil, err
		}
		if execResult.ExitCode != 0 {
			return nil, fmt.Errorf("git ls-tree: %s", RedactOutput(execResult.Stderr))
		}
		allowed := make(map[string]bool, len(chunk))
		for _, rel := range chunk {
			allowed[rel] = true
		}
		records := bytes.Split(execResult.Stdout, []byte{0})
		if len(records) == 0 || len(records[len(records)-1]) != 0 {
			return nil, fmt.Errorf("git ls-tree: malformed unterminated output")
		}
		seenPath := make(map[string]bool, len(chunk))
		for _, record := range records[:len(records)-1] {
			tab := bytes.IndexByte(record, '\t')
			if tab < 0 {
				return nil, fmt.Errorf("git ls-tree: malformed record")
			}
			metadata := strings.Fields(string(record[:tab]))
			rel := string(record[tab+1:])
			if len(metadata) != 3 || !allowed[rel] {
				return nil, fmt.Errorf("git ls-tree: malformed record for %q", rel)
			}
			mode, objectType, oid := metadata[0], metadata[1], metadata[2]
			seenPath[rel] = true
			if objectType != "blob" || mode != "100644" && mode != "100755" && mode != "120000" {
				continue
			}
			if !genericGateHex40.MatchString(oid) {
				return nil, fmt.Errorf("git ls-tree: invalid blob OID for %q", rel)
			}
			if previous, ok := result[rel]; ok && previous != oid {
				return nil, fmt.Errorf("git ls-tree: conflicting blob OIDs for %q", rel)
			}
			result[rel] = oid
		}
		for _, rel := range chunk {
			if !seenPath[rel] {
				return nil, fmt.Errorf("git ls-tree: no object for selected path %q", rel)
			}
		}
	}
	return result, nil
}

func readGitBlobsByOID(ctx context.Context, workspace string, pathOIDs map[string]string) (map[string][]byte, error) {
	orderedOIDs := make([]string, 0, len(pathOIDs))
	seenOIDs := make(map[string]bool, len(pathOIDs))
	paths := make([]string, 0, len(pathOIDs))
	for rel := range pathOIDs {
		paths = append(paths, rel)
	}
	sortStrings(paths)
	for _, rel := range paths {
		oid := pathOIDs[rel]
		if !genericGateHex40.MatchString(oid) {
			return nil, fmt.Errorf("invalid blob OID for %q", rel)
		}
		if !seenOIDs[oid] {
			seenOIDs[oid] = true
			orderedOIDs = append(orderedOIDs, oid)
		}
	}
	prefix := []string{"git", "--no-optional-locks", "cat-file", "--batch"}
	chunks, err := genericGateArgvChunks(prefix, orderedOIDs)
	if err != nil {
		return nil, err
	}
	byOID := make(map[string][]byte, len(orderedOIDs))
	aggregate := int64(0)
	for _, chunk := range chunks {
		var input strings.Builder
		for _, oid := range chunk {
			input.WriteString(oid)
			input.WriteByte('\n')
		}
		execResult, err := genericGateExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: prefix, Dir: workspace,
			Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
			Stdin: strings.NewReader(input.String()), MaxOutputBytes: genericGateMaxBatchOutputBytes,
		})
		if err != nil {
			return nil, err
		}
		if execResult.ExitCode != 0 {
			return nil, fmt.Errorf("git cat-file --batch: %s", RedactOutput(execResult.Stderr))
		}
		reader := bufio.NewReader(bytes.NewReader(execResult.Stdout))
		for _, oid := range chunk {
			header, err := reader.ReadString('\n')
			if err != nil {
				return nil, fmt.Errorf("read git cat-file header for %s: %w", oid, err)
			}
			fields := strings.Fields(header)
			if len(fields) != 3 || fields[0] != oid || fields[1] != "blob" {
				return nil, fmt.Errorf("malformed git cat-file header for %s", oid)
			}
			size, err := strconv.ParseInt(fields[2], 10, 64)
			if err != nil || size < 0 || size > genericGateMaxBlobBytes {
				return nil, fmt.Errorf("invalid git cat-file size for %s", oid)
			}
			aggregate += size
			if aggregate > genericGateMaxAggregateBytes {
				return nil, fmt.Errorf("git blobs exceed aggregate limit %d", genericGateMaxAggregateBytes)
			}
			blob := make([]byte, size)
			if _, err := io.ReadFull(reader, blob); err != nil {
				return nil, fmt.Errorf("read git cat-file blob for %s: %w", oid, err)
			}
			separator, err := reader.ReadByte()
			if err != nil || separator != '\n' {
				return nil, fmt.Errorf("read git cat-file separator for %s", oid)
			}
			byOID[oid] = blob
		}
		if _, err := reader.ReadByte(); err != io.EOF {
			return nil, fmt.Errorf("git cat-file returned unexpected trailing data")
		}
	}
	blobs := make(map[string][]byte, len(pathOIDs))
	for rel, oid := range pathOIDs {
		blobs[rel] = byOID[oid]
	}
	return blobs, nil
}

func sortStrings(values []string) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}
