package workflow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/session"
)

func workflowWorkspace(input string) (string, error) {
	if input == "" {
		input = "."
	}
	root, err := filepath.Abs(input)
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("workspace is not a directory: %s", root)
	}
	return filepath.Clean(root), nil
}

func verifyWorkflowSession(ctx context.Context, workspace, shipmentID, supplied string) error {
	enforce, err := SessionEnforcement(workspace)
	if err != nil {
		return err
	}
	if !enforce {
		return nil
	}
	sessionID := workflowEffectiveSessionID(supplied)
	if sessionID == "" {
		return errors.New("--session-id or GSD_SESSION_ID is required")
	}
	_, err = session.Verify(ctx, workspace, session.VerifyOptions{ShipmentID: shipmentID, SessionID: sessionID})
	return err
}

func verifyCloseBundleWorkflowSession(ctx context.Context, workspace, shipmentID, supplied, closureMode, mergeSHA string) error {
	err := verifyWorkflowSession(ctx, workspace, shipmentID, supplied)
	if err == nil || closureMode == "in_branch" {
		return err
	}
	var leaseErr *session.LeaseError
	if !errors.As(err, &leaseErr) || leaseErr.Code != session.SessionMismatch {
		return err
	}
	sessionID := workflowEffectiveSessionID(supplied)
	lease, statusErr := session.Status(ctx, workspace, shipmentID)
	if statusErr != nil ||
		lease.Status != session.StatusClosed ||
		lease.SessionID != sessionID ||
		lease.PRMode != "split" ||
		!strings.EqualFold(lease.MergeSHA, mergeSHA) {
		return err
	}
	return nil
}

func workflowEffectiveSessionID(supplied string) string {
	sessionID := strings.TrimSpace(supplied)
	if sessionID == "" {
		sessionID = strings.TrimSpace(os.Getenv("GSD_SESSION_ID"))
	}
	return sessionID
}

func ResolveCommit(ctx context.Context, workspace, value string) (string, error) {
	if value == "" {
		value = "HEAD"
	}
	sha, err := workflowGitOutput(ctx, workspace, "rev-parse", "--verify", "--end-of-options", value+"^{commit}")
	if err != nil {
		return "", err
	}
	if !workflowHex40.MatchString(sha) {
		return "", fmt.Errorf("resolved head is not 40-character lowercase hex: %q", sha)
	}
	return sha, nil
}

func workflowResolveHeadAndTree(ctx context.Context, workspace string) (string, string, error) {
	raw, err := workflowGitOutput(
		ctx,
		workspace,
		"rev-parse",
		"HEAD^{commit}",
		"HEAD^{tree}",
	)
	if err != nil {
		return "", "", err
	}
	lines := strings.Fields(raw)
	if len(lines) != 2 ||
		!workflowHex40.MatchString(lines[0]) ||
		!workflowHex40.MatchString(lines[1]) {
		return "", "", fmt.Errorf("resolved HEAD and tree are not two lowercase commit object IDs: %q", raw)
	}
	return lines[0], lines[1], nil
}

func workflowGitOutput(ctx context.Context, workspace string, args ...string) (string, error) {
	argv := append([]string{"git"}, args...)
	result, err := workflowExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"git"}, Argv: argv, Dir: workspace, Env: gates.SanitizedGitEnv(),
		MaxOutputBytes: 4 << 20, WorkspaceRoot: workspace,
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("git %s failed (exit %d): %s", strings.Join(args, " "), result.ExitCode, strings.TrimSpace(string(result.Stderr)))
	}
	return strings.TrimSpace(string(result.Stdout)), nil
}

func TaskOwnedPaths(workspace, taskID, commit string) ([]string, error) {
	return workflowTaskOwnedPathsContext(context.Background(), workspace, taskID, commit)
}

func workflowTaskOwnedPathsContext(
	ctx context.Context,
	workspace, taskID, commit string,
) ([]string, error) {
	backlog, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	relBacklog, err := filepath.Rel(workspace, backlog)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	relBacklog = filepath.ToSlash(relBacklog)
	paths := []string{
		path.Join(relBacklog, "queue", taskID+".md"),
		path.Join(relBacklog, "archive", taskID+".md"),
	}
	tree, err := workflowReadGitPathsAtRevision(ctx, workspace, commit, paths, true)
	if err != nil {
		return nil, fmt.Errorf("read task %s at %s: %w", taskID, commit, err)
	}
	var raw []byte
	for _, rel := range paths {
		if blob, ok := tree.blob(rel); ok {
			raw = blob
			break
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("task %s file is not present at %s", taskID, commit)
	}
	body, err := workflowMarkdownBody(raw)
	if err != nil {
		return nil, fmt.Errorf("parse task %s: %w", taskID, err)
	}
	return parseWorkflowFileBudget(body)
}

func workflowMarkdownBody(raw []byte) (string, error) {
	frontmatter, err := workflowMarkdownFrontmatter(raw)
	if err != nil {
		return "", err
	}
	if frontmatter == nil {
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if !utf8.Valid(raw) {
			return "", errors.New("task file is not valid UTF-8")
		}
		return text, nil
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	return rest[end+5:], nil
}

func workflowMarkdownFrontmatter(raw []byte) ([]byte, error) {
	if !utf8.Valid(raw) {
		return nil, errors.New("file is not valid UTF-8")
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return nil, nil
	}
	rest := strings.TrimPrefix(text, "---\n")
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return nil, errors.New("unterminated frontmatter")
	}
	return []byte(rest[:end]), nil
}

func workflowGitOutputBytes(ctx context.Context, workspace string, args ...string) ([]byte, error) {
	argv := append([]string{"git"}, args...)
	result, err := workflowExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"git"}, Argv: argv, Dir: workspace, Env: gates.SanitizedGitEnv(),
		MaxOutputBytes: workflowReadLimit, WorkspaceRoot: workspace,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git %s failed (exit %d)", strings.Join(args, " "), result.ExitCode)
	}
	return result.Stdout, nil
}

func workflowCommittedChangedPaths(ctx context.Context, workspace, baseCommit, targetCommit string) ([]string, error) {
	base, err := ResolveCommit(ctx, workspace, baseCommit)
	if err != nil {
		return nil, fmt.Errorf("resolve base commit: %w", err)
	}
	target, err := ResolveCommit(ctx, workspace, targetCommit)
	if err != nil {
		return nil, fmt.Errorf("resolve target commit: %w", err)
	}
	if _, err := workflowGitOutput(ctx, workspace, "merge-base", "--is-ancestor", base, target); err != nil {
		return nil, errors.New("change boundary is not an ancestor of the target commit")
	}
	raw, err := workflowGitOutputBytes(ctx, workspace, "diff", "--name-only", "--no-renames", "-z", base, target, "--")
	if err != nil {
		return nil, err
	}
	changed := make([]string, 0)
	for _, item := range strings.Split(string(raw), "\x00") {
		if item == "" {
			continue
		}
		normalized, err := NormalizeOwnedPath(item)
		if err != nil {
			return nil, fmt.Errorf("invalid changed path: %w", err)
		}
		changed = append(changed, normalized)
	}
	return UniqueStrings(changed), nil
}

func changedOutsideOwned(changed, owned []string) []string {
	allowed := stringSet(owned)
	outside := make([]string, 0)
	for _, item := range changed {
		if !allowed[item] {
			outside = append(outside, item)
		}
	}
	return outside
}

func parseWorkflowFileBudget(body string) ([]string, error) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	found := false
	var owned []string
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if strings.EqualFold(line, "## File Budget") {
			found = true
			continue
		}
		if found && strings.HasPrefix(line, "#") {
			break
		}
		if !found || !strings.HasPrefix(line, "-") {
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(line, "-"))
		item = strings.Trim(item, "`")
		if item == "" {
			continue
		}
		normalized, err := NormalizeOwnedPath(item)
		if err != nil {
			return nil, err
		}
		owned = append(owned, normalized)
	}
	owned = UniqueStrings(owned)
	if !found || len(owned) == 0 {
		return nil, errors.New("task has no readable ## File Budget")
	}
	return owned, nil
}

func NormalizeOwnedPath(value string) (string, error) {
	value = strings.ReplaceAll(strings.TrimSpace(value), `\`, "/")
	if value == "" || path.IsAbs(value) || filepath.IsAbs(value) || value != path.Clean(value) ||
		value == "." || value == ".." || strings.HasPrefix(value, "../") || strings.Contains(value, ":") {
		return "", fmt.Errorf("invalid owned path %q", value)
	}
	return value, nil
}

func ComputeOwnedPathsDigest(workspace, commitOrHEAD string, manifestOwnedPaths []string) (string, error) {
	return computeOwnedPathsDigestContext(
		context.Background(), workspace, commitOrHEAD, manifestOwnedPaths,
	)
}

func computeOwnedPathsDigestContext(
	ctx context.Context,
	workspace, commitOrHEAD string,
	manifestOwnedPaths []string,
) (string, error) {
	paths := make([]string, 0, len(manifestOwnedPaths))
	for _, raw := range manifestOwnedPaths {
		normalized, err := NormalizeOwnedPath(raw)
		if err != nil {
			return "", err
		}
		paths = append(paths, normalized)
	}
	paths = UniqueStrings(paths)
	return gates.ComputeOwnedPathsDigest(ctx, workspace, commitOrHEAD, paths)
}

func SessionEnforcement(workspace string) (bool, error) {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "config.yaml"), 1<<20)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, fmt.Errorf("read session configuration: %w", err)
	}
	var config struct {
		Workflow struct {
			Enforce *bool `yaml:"enforce_session_per_shipment"`
		} `yaml:"workflow"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return false, fmt.Errorf("parse session configuration: %w", err)
	}
	if config.Workflow.Enforce == nil {
		return false, nil
	}
	return *config.Workflow.Enforce, nil
}
