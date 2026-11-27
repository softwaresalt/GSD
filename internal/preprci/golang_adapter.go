package preprci

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"go/format"
	"os"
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
	return report, err
}

func ResolveGolangCILintToolchainEnv(ctx context.Context, workspace, linterPath string) ([]string, error) {
	if err := gates.ValidateGolangCILintConfig(workspace); err != nil {
		return nil, err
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
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "diff", "--name-only", mergeBase + "..HEAD", "--", "*.go"},
		Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return err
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
