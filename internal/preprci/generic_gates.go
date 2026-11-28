package preprci

import (
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/frontmatter"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

var extraSecretPattern = regexp.MustCompile(`(?i)(eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}|(?:xox[baprs]-|npm_|pypi-)[A-Za-z0-9_-]{10,}|sig=[A-Za-z0-9%+/=._-]{16,})`)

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
	if err := checkMarkdown(ctx, workspace, mergeBase); err != nil {
		report.Pass = false
		report.Errors = append(report.Errors, err.Error())
	}
	if err := checkLineHygiene(ctx, workspace, mergeBase); err != nil {
		report.Pass = false
		report.Errors = append(report.Errors, err.Error())
	}
	return report, nil
}

func checkMarkdown(ctx context.Context, workspace, mergeBase string) error {
	paths, err := trackedMarkdown(ctx, workspace, mergeBase)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, rel := range paths {
		if seen[rel] || strings.HasPrefix(rel, ".backlogit/") || strings.HasPrefix(rel, "references/") {
			continue
		}
		seen[rel] = true
		data, err := readCommittedFile(ctx, workspace, rel)
		if err != nil {
			return err
		}
		parsed := frontmatter.ParseFrontmatter(data, frontmatter.ModeInstalled)
		_ = parsed
		text := strings.ReplaceAll(string(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})), "\r\n", "\n")
		inFence, h1 := false, 0
		for _, line := range strings.Split(text, "\n") {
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

func trackedMarkdown(ctx context.Context, workspace, mergeBase string) ([]string, error) {
	return changedTrackedFiles(ctx, workspace, mergeBase, "**/*.md")
}

func changedTrackedFiles(ctx context.Context, workspace, mergeBase string, pathspec ...string) ([]string, error) {
	args := []string{"git", "diff", "--name-only", "-z"}
	if strings.TrimSpace(mergeBase) == "" || strings.EqualFold(mergeBase, "HEAD") {
		args = append([]string{"git", "ls-files", "-z"}, pathspec...)
	} else {
		args = append(args, mergeBase+"...HEAD", "--")
		args = append(args, pathspec...)
	}
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{Allowlist: []string{"git"}, Argv: args, Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace})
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

func checkLineHygiene(ctx context.Context, workspace, mergeBase string) error {
	paths, err := changedTrackedFiles(ctx, workspace, mergeBase)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if path == "" {
			continue
		}
		data, err := readCommittedFile(ctx, workspace, path)
		if err != nil {
			return err
		}
		if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) || !utf8.Valid(data) {
			return fmt.Errorf("%s: invalid UTF-8/BOM", path)
		}
		if bytes.Contains(data, []byte{'\r'}) {
			return fmt.Errorf("%s: CR byte in committed blob", path)
		}
	}
	return nil
}

func readCommittedFile(ctx context.Context, workspace, rel string) ([]byte, error) {
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "show", "HEAD:" + rel},
		Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git show HEAD:%s: %s", rel, RedactOutput(result.Stderr))
	}
	return result.Stdout, nil
}
