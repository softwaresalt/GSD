package ops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	gitReadDiffMaxBytes     = 1 << 20
	gitReadBlobMaxBytes     = 256 << 10
	gitDiffREDMarker        = "246.005-T:TestGitReadMCP_GitDiff"
	gitShowBlobREDMarker    = "246.005-T:TestGitReadMCP_GitShowBlob"
	gitReadMaxRevisionBytes = 512
	gitReadMaxPathBytes     = 4096
	gitReadMaxPathListBytes = 64 << 10
)

// GitDiffSpec declares the read-only git diff operation.
func GitDiffSpec() OperationSpec {
	return OperationSpec{
		Namespace:   "git",
		Name:        "diff",
		Description: "Read a bounded, containment-validated diff between two committed revisions.",
		Params: []ParamSpec{
			{Name: "base_rev", Type: ParamString, Required: true, Description: "Base commit-ish to resolve strictly as a commit."},
			{Name: "head_rev", Type: ParamString, Required: true, Description: "Head commit-ish to resolve strictly as a commit."},
			{Name: "paths", Type: ParamString, Description: "Optional comma-separated repository-relative POSIX paths."},
			{Name: "max_bytes", Type: ParamInt, Description: "Requested byte limit, clamped to the server ceiling."},
		},
		MCP:     true,
		Handler: handleGitDiffRead,
	}
}

// GitShowBlobSpec declares the read-only git blob operation.
func GitShowBlobSpec() OperationSpec {
	return OperationSpec{
		Namespace:   "git",
		Name:        "show_blob",
		Description: "Read a bounded, containment-validated committed blob.",
		Params: []ParamSpec{
			{Name: "rev", Type: ParamString, Required: true, Description: "Commit-ish to resolve strictly as a commit."},
			{Name: "path", Type: ParamString, Required: true, Description: "Repository-relative POSIX blob path."},
			{Name: "max_bytes", Type: ParamInt, Description: "Requested byte limit, clamped to the server ceiling."},
		},
		MCP:     true,
		Handler: handleGitShowBlobRead,
	}
}

// RegisterGitReadOperations idempotently registers the read-only Git MCP projections on reg.
func RegisterGitReadOperations(reg *Registry) error {
	for _, spec := range []OperationSpec{GitDiffSpec(), GitShowBlobSpec()} {
		if _, ok := reg.Get(spec.Namespace, spec.Name); ok {
			continue
		}
		if err := reg.Register(spec); err != nil {
			return err
		}
	}
	return nil
}

func handleGitDiffRead(ctx context.Context, params map[string]any) (OperationResult, error) {
	root, refusal, err := gitReadWorkspace(ctx)
	if err != nil {
		return OperationResult{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	baseOID, refusal, err := gitReadResolveCommit(ctx, root, params["base_rev"].(string))
	if err != nil {
		return OperationResult{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	headOID, refusal, err := gitReadResolveCommit(ctx, root, params["head_rev"].(string))
	if err != nil {
		return OperationResult{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}

	paths, refusal := gitReadDiffPaths(params)
	if refusal != nil {
		return *refusal, nil
	}
	limit, refusal := gitReadLimit(params, gitReadDiffMaxBytes)
	if refusal != nil {
		return *refusal, nil
	}
	argv := []string{
		"diff",
		"--no-ext-diff",
		"--no-textconv",
		"--no-color",
		"--text",
		baseOID,
		headOID,
		"--",
	}
	for _, name := range paths {
		argv = append(argv, ":(literal)"+name)
	}
	res, err := gitReadRun(ctx, root, int64(limit)+1, argv...)
	if err != nil {
		saturated := errors.Is(err, procexec.ErrExecOutputTooLarge) && len(res.Stdout) > limit
		if !saturated {
			return OperationResult{}, fmt.Errorf("git diff: %w", err)
		}
	}
	if res.ExitCode != 0 {
		return gitReadRefusal("GIT_COMMAND_FAILED", "git diff could not read the requested committed range"), nil
	}
	diff, truncated, binary := gitReadOutput(res.Stdout, limit)
	if binary {
		return gitReadRefusal("BINARY_OUTPUT", "git diff produced binary output"), nil
	}
	return OperationResult{
		Outcome: "GIT_READ_OK",
		OK:      true,
		Data: map[string]any{
			"base_oid":  baseOID,
			"head_oid":  headOID,
			"diff":      string(diff),
			"truncated": truncated,
		},
	}, nil
}

func handleGitShowBlobRead(ctx context.Context, params map[string]any) (OperationResult, error) {
	root, refusal, err := gitReadWorkspace(ctx)
	if err != nil {
		return OperationResult{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	oid, refusal, err := gitReadResolveCommit(ctx, root, params["rev"].(string))
	if err != nil {
		return OperationResult{}, err
	}
	if refusal != nil {
		return *refusal, nil
	}
	name := params["path"].(string)
	if err := gitReadValidatePath(name); err != nil {
		return gitReadRefusal("PATH_REJECTED", "path must be a safe repository-relative POSIX path"), nil
	}
	limit, refusal := gitReadLimit(params, gitReadBlobMaxBytes)
	if refusal != nil {
		return *refusal, nil
	}
	res, err := gitReadRun(ctx, root, int64(limit)+1, "cat-file", "blob", "--", oid+":"+name)
	if err != nil {
		saturated := errors.Is(err, procexec.ErrExecOutputTooLarge) && len(res.Stdout) > limit
		if !saturated {
			return OperationResult{}, fmt.Errorf("git show blob: %w", err)
		}
	}
	if res.ExitCode != 0 {
		return gitReadRefusal("BLOB_NOT_FOUND", "the requested committed blob could not be read"), nil
	}
	content, truncated, binary := gitReadOutput(res.Stdout, limit)
	if binary {
		return gitReadRefusal("BINARY_OUTPUT", "the requested committed blob contains binary output"), nil
	}
	return OperationResult{
		Outcome: "GIT_READ_OK",
		OK:      true,
		Data: map[string]any{
			"oid":       oid,
			"path":      name,
			"content":   string(content),
			"truncated": truncated,
		},
	}, nil
}

func gitReadWorkspace(ctx context.Context) (string, *OperationResult, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", nil, fmt.Errorf("git read: current workspace: %w", err)
	}
	root, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", nil, fmt.Errorf("git read: canonicalize workspace: %w", err)
	}
	res, err := gitReadRun(ctx, root, 4096, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil, fmt.Errorf("git read: identify repository: %w", err)
	}
	if res.ExitCode != 0 {
		refusal := gitReadRefusal("WORKSPACE_REJECTED", "current workspace is not a Git repository")
		return "", &refusal, nil
	}
	raw := strings.TrimSuffix(string(res.Stdout), "\n")
	if raw == "" || strings.ContainsAny(raw, "\r\n\x00") || !utf8.ValidString(raw) {
		refusal := gitReadRefusal("WORKSPACE_REJECTED", "Git repository root is malformed")
		return "", &refusal, nil
	}
	top, err := filepath.Abs(filepath.FromSlash(raw))
	if err != nil {
		return "", nil, fmt.Errorf("git read: resolve repository root: %w", err)
	}
	top, err = filepath.EvalSymlinks(top)
	if err != nil {
		return "", nil, fmt.Errorf("git read: canonicalize repository root: %w", err)
	}
	rel, err := filepath.Rel(top, root)
	if err != nil || rel != "." {
		refusal := gitReadRefusal("WORKSPACE_REJECTED", "operations must run from the Git repository root")
		return "", &refusal, nil
	}
	return root, nil, nil
}

func gitReadResolveCommit(ctx context.Context, root, revision string) (string, *OperationResult, error) {
	if err := gitReadValidateRevision(revision); err != nil {
		refusal := gitReadRefusal("REF_REJECTED", "revision is not an accepted Git revision")
		return "", &refusal, nil
	}
	res, err := gitReadRun(ctx, root, 256, "rev-parse", "--verify", "--end-of-options", revision+"^{commit}")
	if err != nil {
		return "", nil, fmt.Errorf("git read: resolve revision: %w", err)
	}
	if res.ExitCode != 0 {
		refusal := gitReadRefusal("REF_RESOLUTION_FAILED", "revision did not resolve unambiguously to a commit")
		return "", &refusal, nil
	}
	oid := strings.TrimSuffix(string(res.Stdout), "\n")
	if !gitReadCanonicalOID(oid) {
		refusal := gitReadRefusal("REF_RESOLUTION_FAILED", "revision did not resolve to a canonical commit object ID")
		return "", &refusal, nil
	}
	return oid, nil, nil
}

func gitReadValidateRevision(revision string) error {
	if revision == "" || revision != strings.TrimSpace(revision) ||
		len(revision) > gitReadMaxRevisionBytes ||
		strings.HasPrefix(revision, "-") ||
		strings.Contains(revision, `\`) ||
		strings.Contains(revision, ":") ||
		strings.Contains(revision, "@{") ||
		strings.Contains(revision, "..") {
		return errors.New("unsafe Git revision")
	}
	for _, r := range revision {
		if r < 0x20 || r == 0x7f {
			return errors.New("control byte in Git revision")
		}
	}
	return nil
}

func gitReadValidatePath(name string) error {
	if name == "" || name != strings.TrimSpace(name) ||
		len(name) > gitReadMaxPathBytes ||
		strings.Contains(name, `\`) ||
		strings.ContainsRune(name, 0) ||
		path.IsAbs(name) || filepath.IsAbs(name) {
		return errors.New("unsafe repository path")
	}
	clean := path.Clean(name)
	if clean == "." || clean != name || clean == ".." || strings.HasPrefix(clean, "../") {
		return errors.New("repository path is not clean and relative")
	}
	for _, component := range strings.Split(clean, "/") {
		if component == "" || component == "." || component == ".." || strings.EqualFold(component, ".git") {
			return errors.New("unsafe repository path component")
		}
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("control byte in repository path")
		}
	}
	return safefs.RejectUnsafePathNames(name)
}

func gitReadDiffPaths(params map[string]any) ([]string, *OperationResult) {
	raw, present := params["paths"]
	if !present {
		return nil, nil
	}
	value := raw.(string)
	if value == "" || len(value) > gitReadMaxPathListBytes {
		refusal := gitReadRefusal("PATH_REJECTED", "paths must be a bounded comma-separated path list")
		return nil, &refusal
	}
	names := strings.Split(value, ",")
	for _, name := range names {
		if err := gitReadValidatePath(name); err != nil {
			refusal := gitReadRefusal("PATH_REJECTED", "paths must contain only safe repository-relative POSIX paths")
			return nil, &refusal
		}
	}
	return names, nil
}

func gitReadLimit(params map[string]any, ceiling int) (int, *OperationResult) {
	limit := ceiling
	if raw, ok := params["max_bytes"]; ok {
		requested := raw.(int)
		if requested < 1 {
			refusal := gitReadRefusal("LIMIT_REJECTED", "max_bytes must be positive")
			return 0, &refusal
		}
		limit = min(requested, ceiling)
	}
	return limit, nil
}

func gitReadOutput(raw []byte, limit int) ([]byte, bool, bool) {
	if bytes.IndexByte(raw, 0) >= 0 {
		return nil, len(raw) > limit, true
	}
	truncated := len(raw) > limit
	if truncated {
		raw = raw[:limit]
	}
	if !utf8.Valid(raw) && !truncated {
		return nil, false, true
	}
	if truncated && !utf8.Valid(raw) {
		validPrefix := false
		for drop := 1; drop < utf8.UTFMax && drop < len(raw); drop++ {
			if utf8.Valid(raw[:len(raw)-drop]) {
				raw = raw[:len(raw)-drop]
				validPrefix = true
				break
			}
		}
		if !validPrefix {
			return nil, true, true
		}
	}
	raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
	raw = bytes.ReplaceAll(raw, []byte("\r"), []byte("\n"))
	return raw, truncated, false
}

func gitReadRun(ctx context.Context, root string, maxOutputBytes int64, args ...string) (procexec.ExecResult, error) {
	argv := append([]string{"git", "--no-pager", "--no-optional-locks"}, args...)
	return procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           argv,
		Dir:            root,
		Env:            gitReadEnvironment(),
		MaxOutputBytes: maxOutputBytes,
		WorkspaceRoot:  root,
	})
}

func gitReadEnvironment() []string {
	env := make([]string, 0, len(os.Environ())+6)
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "GIT_") || upper == "LC_ALL" {
			continue
		}
		env = append(env, item)
	}
	return append(env,
		"GIT_ATTR_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_NO_REPLACE_OBJECTS=1",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_TERMINAL_PROMPT=0",
		"LC_ALL=C",
	)
}

func gitReadCanonicalOID(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

func gitReadRefusal(code, message string) OperationResult {
	return OperationResult{
		Outcome: "GIT_READ_REFUSED",
		OK:      false,
		Code:    code,
		Message: message,
	}
}
