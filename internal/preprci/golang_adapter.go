package preprci

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

var goVersionPattern = regexp.MustCompile(`\bgo(1\.[0-9]+(?:\.[0-9]+)?)\b`)

type GolangAdapter struct{}

func (GolangAdapter) ID() string { return "golang" }

func (GolangAdapter) Detect(_ WorkspaceProfileSummary, _ PrePRConfig, workspace string) []AdapterTarget {
	if _, err := os.Stat(filepath.Join(workspace, "go.mod")); err == nil {
		return []AdapterTarget{{AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod"}}
	}
	return []AdapterTarget{}
}

func (GolangAdapter) RunHostChecks(ctx context.Context, target AdapterTarget, req CheckRequest) (AdapterReport, error) {
	root, err := ops.ResolveContainedPath(req.WorkspaceRoot, target.ModuleRootRel)
	if err != nil {
		return AdapterReport{}, err
	}
	env := append(ChildEnvironment(req.WorkspaceRoot), "GOOS=linux", "GOARCH=amd64")
	report := AdapterReport{AdapterID: "golang", Target: target, HostPass: true}
	for _, argv := range [][]string{{"go", "build", "./..."}, {"go", "vet", "./..."}} {
		result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"go"}, Argv: argv, Dir: root, Env: env, WorkspaceRoot: req.WorkspaceRoot,
		})
		if err != nil {
			return report, err
		}
		if result.ExitCode != 0 {
			report.HostPass = false
			return report, fmt.Errorf("%s: %s", strings.Join(argv, " "), RedactOutput(result.Stderr))
		}
	}
	if err := CheckCommittedGoFiles(ctx, req.WorkspaceRoot, req.MergeBase); err != nil {
		report.HostPass = false
		return report, fmt.Errorf("committed Go format: %w", err)
	}
	lintEnv, err := ResolveGolangCILintToolchainEnv(ctx, req.WorkspaceRoot, "golangci-lint")
	if err != nil {
		report.HostPass = false
		return report, err
	}
	lintArgs := []string{"golangci-lint", "run"}
	if req.MergeBase != "" && !strings.EqualFold(req.MergeBase, "HEAD") {
		lintArgs = append(lintArgs, "--new-from-rev", req.MergeBase)
	}
	lint, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"golangci-lint"}, Argv: lintArgs,
		Dir: root, Env: lintEnv, WorkspaceRoot: req.WorkspaceRoot,
	})
	if err != nil {
		report.HostPass = false
		return report, fmt.Errorf("golangci-lint run: %w", err)
	}
	if lint.ExitCode != 0 {
		report.HostPass = false
		return report, fmt.Errorf("golangci-lint run: %s", RedactOutput(lint.Stderr))
	}
	candidate, err := buildCandidateGSDBinary(ctx, req.WorkspaceRoot, root)
	if err != nil {
		report.HostPass = false
		return report, err
	}
	if candidate != "" {
		report.CandidateGSDBinary = candidate
		if err := RunCandidateTopologyChecks(ctx, req.WorkspaceRoot, candidate); err != nil {
			report.HostPass = false
			return report, err
		}
	}
	return report, nil
}

func (GolangAdapter) RunIsolatedLinuxChecks(ctx context.Context, guest GuestRunner, target AdapterTarget, req CheckRequest) (AdapterReport, error) {
	argv := []string{"go", "test", "-race", "-count=1"}
	if req.Full {
		argv = append(argv, "./...")
	} else {
		argv = append(argv, req.SelectedTests...)
		if len(req.SelectedTests) == 0 {
			argv = append(argv, "./...")
		}
	}
	result, err := guest.Exec(ctx, GuestExecSpec{
		Allowlist: []string{"go"}, Argv: argv, Dir: filepath.FromSlash(target.ModuleRootRel),
		Env: ChildEnvironment(req.WorkspaceRoot), WorkspaceRoot: req.WorkspaceRoot,
	})
	report := AdapterReport{AdapterID: "golang", Target: target, IsolatedLinuxStatus: ClassifyLinuxResult(true, result, err)}
	if err != nil || report.IsolatedLinuxStatus != IsolatedLinuxExecutedPass {
		return report, err
	}
	lintEnv, err := ResolveGolangCILintToolchainEnv(ctx, req.WorkspaceRoot, "golangci-lint")
	if err != nil {
		report.IsolatedLinuxStatus = IsolatedLinuxUnavailable
		return report, err
	}
	lintArgs := []string{"golangci-lint", "run"}
	if req.MergeBase != "" && !strings.EqualFold(req.MergeBase, "HEAD") {
		lintArgs = append(lintArgs, "--new-from-rev", req.MergeBase)
	}
	lint, err := guest.Exec(ctx, GuestExecSpec{
		Allowlist: []string{"golangci-lint"},
		Argv:      lintArgs,
		Dir:       filepath.FromSlash(target.ModuleRootRel),
		Env:       lintEnv, WorkspaceRoot: req.WorkspaceRoot,
	})
	report.IsolatedLinuxStatus = ClassifyLinuxResult(true, lint, err)
	return report, err
}

func buildCandidateGSDBinary(ctx context.Context, workspace, moduleRoot string) (string, error) {
	mod, err := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
	if err != nil || !strings.Contains(string(mod), "module github.com/softwaresalt/GSD") {
		return "", nil
	}
	if _, err := os.Stat(filepath.Join(moduleRoot, "cmd", "gsd")); err != nil {
		return "", fmt.Errorf("candidate gsd source: %w", err)
	}
	name := "gsd-preprci"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	output := filepath.Join(workspace, ".gsd", "runtime", "tmp", name)
	if err := os.MkdirAll(filepath.Dir(output), 0o700); err != nil {
		return "", err
	}
	env := replaceEnvironment(ChildEnvironment(workspace), map[string]string{"GOOS": runtime.GOOS, "GOARCH": runtime.GOARCH})
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"go"}, Argv: []string{"go", "build", "-o", output, "./cmd/gsd"},
		Dir: moduleRoot, Env: env, WorkspaceRoot: workspace,
	})
	if err != nil {
		return "", fmt.Errorf("build candidate gsd: %w", err)
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("build candidate gsd: %s", RedactOutput(result.Stderr))
	}
	return output, nil
}

func RunCandidateTopologyChecks(ctx context.Context, workspace, candidate string) error {
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{candidate},
		Argv:      []string{candidate, "gate", "pipeline-topology", "--workspace", workspace, "--mode", "ci", "--json"},
		Dir:       workspace, Env: ChildEnvironment(workspace), WorkspaceRoot: workspace,
	})
	if err != nil {
		return fmt.Errorf("candidate gsd topology: %w", err)
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("candidate gsd topology: %s", RedactOutput(result.Stderr))
	}
	return nil
}

func replaceEnvironment(base []string, values map[string]string) []string {
	out := make([]string, 0, len(base)+len(values))
	for _, item := range base {
		name, _, _ := strings.Cut(item, "=")
		if _, replace := values[name]; !replace {
			out = append(out, item)
		}
	}
	for name, value := range values {
		out = append(out, name+"="+value)
	}
	return out
}

func ResolveGolangCILintToolchainEnv(ctx context.Context, workspace, linterPath string) ([]string, error) {
	if err := gates.ValidateGolangCILintConfig(workspace); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(linterPath) {
		resolved, err := exec.LookPath(linterPath)
		if err != nil {
			return nil, fmt.Errorf("resolve golangci-lint: %w", err)
		}
		linterPath = resolved
	}
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"go"}, Argv: []string{"go", "version", "-m", linterPath},
		Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("inspect golangci-lint: %s", RedactOutput(result.Stderr))
	}
	match := goVersionPattern.FindSubmatch(result.Stdout)
	if len(match) != 2 {
		return nil, errors.New("golangci-lint build version not found")
	}
	version := "go" + string(match[1])
	return append(ChildEnvironment(workspace), "GOTOOLCHAIN="+version, "GOSUMDB=sum.golang.org"), nil
}

func CheckCommittedGoFormat(rel string, raw []byte) error {
	formatted, err := format.Source(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	if string(raw) != string(formatted) {
		return fmt.Errorf("%s: committed blob is not gofmt-clean", rel)
	}
	return nil
}

func CheckCommittedGoFiles(ctx context.Context, workspace, mergeBase string) error {
	pathsArg := []string{"git", "diff", "--name-only", mergeBase + "..HEAD", "--", "*.go"}
	if strings.TrimSpace(mergeBase) == "" {
		pathsArg = []string{"git", "ls-files", "--", "*.go"}
	}
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: pathsArg,
		Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("list committed Go files: %s", RedactOutput(result.Stderr))
	}
	scanner := bufio.NewScanner(strings.NewReader(string(result.Stdout)))
	for scanner.Scan() {
		rel := strings.TrimSpace(scanner.Text())
		if rel == "" || strings.HasPrefix(rel, "references/") {
			continue
		}
		blob, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: []string{"git", "show", "HEAD:" + rel},
			Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
		})
		if err != nil {
			return err
		}
		if blob.ExitCode != 0 {
			return fmt.Errorf("git show HEAD:%s: %s", rel, RedactOutput(blob.Stderr))
		}
		if err := CheckCommittedGoFormat(rel, blob.Stdout); err != nil {
			return err
		}
	}
	return scanner.Err()
}

var _ Adapter = GolangAdapter{}
var _ = runtime.GOOS
