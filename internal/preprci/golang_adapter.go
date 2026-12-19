package preprci

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
)

var goVersionPattern = regexp.MustCompile(`\bgo(1\.[0-9]+(?:\.[0-9]+)?)\b`)

const (
	defaultGoTestTimeout           = "-timeout=20m"
	defaultSerializedDaemonPattern = "^(TestLiveDaemon|TestKBDBDirectMCPStdioConformance)"
	goTestDiagnosticTailBytes      = 8 << 10
	goTestPackageDiagnosticBytes   = 4 << 10
	goTestFailedTestsBytes         = 4 << 10
	goTestStderrTailBytes          = 4 << 10
)

type GolangAdapter struct{}

func (GolangAdapter) ID() string { return "golang" }

func (GolangAdapter) Detect(_ WorkspaceProfileSummary, _ PrePRConfig, workspace string) []AdapterTarget {
	if _, err := os.Stat(filepath.Join(workspace, "go.mod")); err == nil {
		return []AdapterTarget{{AdapterID: "golang", ModuleRootRel: ".", Manifest: "go.mod"}}
	}
	return []AdapterTarget{}
}

func (GolangAdapter) RunHostChecks(ctx context.Context, target AdapterTarget, req CheckRequest) (AdapterReport, error) {
	root, err := safefs.ResolveContainedPath(req.WorkspaceRoot, target.ModuleRootRel)
	if err != nil {
		return AdapterReport{}, err
	}
	deltaWorkspace := req.DeltaWorkspace
	if deltaWorkspace == "" {
		deltaWorkspace = req.WorkspaceRoot
	}
	deltaRoot, err := safefs.ResolveContainedPath(deltaWorkspace, target.ModuleRootRel)
	if err != nil {
		return AdapterReport{}, err
	}
	env := append(ChildEnvironment(req.WorkspaceRoot), "GOOS=linux", "GOARCH=amd64")
	report := AdapterReport{AdapterID: "golang", Target: target, HostPass: true}
	for _, argv := range [][]string{{"go", "build", "./..."}, {"go", "vet", "./..."}} {
		result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
	if err := CheckCommittedGoFiles(ctx, deltaWorkspace, req.MergeBase); err != nil {
		report.HostPass = false
		return report, fmt.Errorf("committed Go format: %w", err)
	}
	lintEnv, err := ResolveGolangCILintToolchainEnv(ctx, deltaWorkspace, "golangci-lint")
	if err != nil {
		report.HostPass = false
		return report, err
	}
	lintArgs := []string{"golangci-lint", "run"}
	if req.MergeBase != "" && !strings.EqualFold(req.MergeBase, "HEAD") {
		lintArgs = append(lintArgs, "--new-from-rev", req.MergeBase)
	}
	lint, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"golangci-lint"}, Argv: lintArgs,
		Dir: deltaRoot, Env: lintEnv, WorkspaceRoot: deltaWorkspace,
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
	environment, known, err := ResolveLinuxGuestGoEnvironment(ctx, req.WorkspaceRoot, guest)
	if err != nil {
		return AdapterReport{}, err
	}
	if known {
		req.GOOS = environment.GOOS
		req.GOARCH = environment.GOARCH
		req.GOVERSION = environment.GOVERSION
		req.GOFLAGS = environment.GOFLAGS
		req.CGOEnabled = environment.CGOEnabled
		req.GoReleaseTags = environment.ReleaseTags
		req.GoToolTags = environment.ToolTags
		req.GoEnvironmentResolved = true
	} else {
		req.UnfilteredGoSuite = true
	}
	_, err = RunTwoPhaseGoTests(ctx, guest, target, req, []string{"-race"})
	report := AdapterReport{AdapterID: "golang", Target: target, IsolatedLinuxStatus: IsolatedLinuxExecutedPass}
	if err != nil {
		report.IsolatedLinuxStatus = IsolatedLinuxExecutedFail
		var executionErr *goTestExecutionError
		if errors.As(err, &executionErr) {
			report.IsolatedLinuxStatus = IsolatedLinuxUnavailable
		}
		return report, err
	}
	return report, nil
}

// GoTestFailureSummary is the structured failure classification for go test -json output.
type GoTestFailureSummary struct {
	FailedPackages         []string
	FailedTests            []string
	FailedPackageOutput    map[string]string
	HasDataRace            bool
	HasBuildOrTimeoutError bool
}

// RunTwoPhaseGoTests runs the selective cached phase and serialized daemon phase.
func RunTwoPhaseGoTests(ctx context.Context, runner GuestRunner, target AdapterTarget, req CheckRequest, flags []string) (GoTestFailureSummary, error) {
	impacted := req.ImpactedTests
	zeroEdge := req.ZeroEdgeTests
	phaseFlags, binaryArgs := splitGoTestArgs(flags)
	coverageRun := goTestHasCoverageProfile(phaseFlags)
	if req.Full || req.FullSuiteFallback || req.UnfilteredGoSuite || coverageRun {
		impacted = []string{"./..."}
		zeroEdge = nil
	} else if len(impacted) == 0 && len(zeroEdge) == 0 {
		impacted = req.SelectedTests
		if len(impacted) == 0 {
			impacted = []string{"./..."}
		}
	}
	var err error
	impacted, err = filterBuildableGoPackages(req, target, impacted, phaseFlags)
	if err != nil {
		return GoTestFailureSummary{}, err
	}
	zeroEdge, err = filterBuildableGoPackages(req, target, zeroEdge, phaseFlags)
	if err != nil {
		return GoTestFailureSummary{}, err
	}

	pattern := req.SerializedDaemonPattern
	if pattern == "" {
		pattern = defaultSerializedDaemonPattern
	}

	var combined GoTestFailureSummary
	phase1Flags := goTestWithDefaultTimeout(goTestPhaseOneFlags(phaseFlags))
	if len(impacted) > 0 {
		argv := append([]string{"go", "test"}, phase1Flags...)
		argv = append(argv, "-json", "-count=1", "-skip", pattern)
		argv = append(argv, impacted...)
		argv = appendGoTestBinaryArgs(argv, binaryArgs)
		summary, err := runGoTestJSONForRequest(ctx, runner, target, req, argv)
		combined = mergeGoTestFailureSummary(combined, summary)
		if err != nil {
			return combined, err
		}
	}
	if len(zeroEdge) > 0 {
		argv := append([]string{"go", "test"}, phase1Flags...)
		argv = append(argv, "-json", "-skip", pattern)
		argv = append(argv, zeroEdge...)
		argv = appendGoTestBinaryArgs(argv, binaryArgs)
		summary, err := runGoTestJSONForRequest(ctx, runner, target, req, argv)
		combined = mergeGoTestFailureSummary(combined, summary)
		if err != nil {
			return combined, err
		}
	}

	phase2Flags := goTestPhaseTwoFlags(phaseFlags)
	if coverageRun {
		phase2Flags = removeGoTestCoverageProfile(phase2Flags)
	}
	argv := append([]string{"go", "test"}, goTestWithDefaultTimeout(phase2Flags)...)
	argv = append(argv, "-json", "-p", "1", "-count=1", "-run", pattern, "./...")
	argv = appendGoTestBinaryArgs(argv, binaryArgs)
	summary, err := runGoTestJSONForRequest(ctx, runner, target, req, argv)
	combined = mergeGoTestFailureSummary(combined, summary)
	return combined, err
}

func filterBuildableGoPackages(
	req CheckRequest,
	target AdapterTarget,
	packages, flags []string,
) ([]string, error) {
	if len(packages) == 0 {
		return nil, nil
	}
	moduleRoot, err := safefs.ResolveContainedPath(req.WorkspaceRoot, target.ModuleRootRel)
	if err != nil {
		return nil, fmt.Errorf("resolve Go module for buildable package filtering: %w", err)
	}
	modulePath, err := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
	if errors.Is(err, os.ErrNotExist) {
		return append([]string(nil), packages...), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Go module for buildable package filtering: %w", err)
	}
	module := ""
	for _, line := range strings.Split(string(modulePath), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			module = strings.TrimSpace(strings.TrimPrefix(line, "module "))
			break
		}
	}
	context := build.Default
	context.GOOS = req.GOOS
	context.GOARCH = req.GOARCH
	if context.GOOS == "" {
		context.GOOS = runtime.GOOS
	}
	if context.GOARCH == "" {
		context.GOARCH = runtime.GOARCH
	}
	goFlags := ""
	if req.GoEnvironmentResolved || req.GOFLAGS != "" {
		goFlags = req.GOFLAGS
	} else if context.GOOS == runtime.GOOS && context.GOARCH == runtime.GOARCH {
		goFlags = os.Getenv("GOFLAGS")
	}
	context.BuildTags = goTestBuildTags(flags, strings.Fields(goFlags))
	if req.GoEnvironmentResolved {
		context.ReleaseTags = append([]string(nil), req.GoReleaseTags...)
		context.ToolTags = append([]string(nil), req.GoToolTags...)
		context.CgoEnabled = req.CGOEnabled == "1"
	}
	filtered := make([]string, 0, len(packages))
	for _, pkg := range packages {
		if pkg == "./..." || strings.Contains(pkg, "...") {
			filtered = append(filtered, pkg)
			continue
		}
		rel := ""
		switch {
		case pkg == ".":
		case strings.HasPrefix(pkg, "./"):
			rel = strings.TrimPrefix(pkg, "./")
		case module != "" && pkg == module:
		case module != "" && strings.HasPrefix(pkg, module+"/"):
			rel = strings.TrimPrefix(pkg, module+"/")
		default:
			filtered = append(filtered, pkg)
			continue
		}
		dir, err := safefs.ResolveContainedPath(moduleRoot, filepath.FromSlash(rel))
		if err != nil {
			return nil, fmt.Errorf("contain Go package %q: %w", pkg, err)
		}
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			filtered = append(filtered, pkg)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read Go package %q: %w", pkg, err)
		}
		buildable := false
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			match, err := context.MatchFile(dir, entry.Name())
			if err != nil {
				return nil, fmt.Errorf("evaluate Go build constraints for %q: %w", pkg, err)
			}
			if match {
				buildable = true
				break
			}
		}
		if buildable {
			filtered = append(filtered, pkg)
		}
	}
	return filtered, nil
}

func goTestBuildTags(flags, goFlags []string) []string {
	tags, specified := goCommandLineBuildTags(flags)
	if !specified {
		tags, _ = goCommandLineBuildTags(goFlags)
	}
	raceEnabled, raceSpecified := goCommandLineRaceFlag(goFlags)
	if commandLineRaceEnabled, commandLineSpecified := goCommandLineRaceFlag(flags); commandLineSpecified {
		raceEnabled, raceSpecified = commandLineRaceEnabled, true
	}
	if raceSpecified && raceEnabled && !slices.Contains(tags, "race") {
		tags = append(tags, "race")
	}
	return tags
}

func goCommandLineBuildTags(flags []string) ([]string, bool) {
	var tags []string
	specified := false
	for i := 0; i < len(flags); i++ {
		value := ""
		hasTags := false
		switch {
		case flags[i] == "-tags" || flags[i] == "--tags":
			hasTags = true
			if i+1 < len(flags) {
				i++
				value = flags[i]
			}
		case strings.HasPrefix(flags[i], "-tags="):
			hasTags = true
			value = strings.TrimPrefix(flags[i], "-tags=")
		case strings.HasPrefix(flags[i], "--tags="):
			hasTags = true
			value = strings.TrimPrefix(flags[i], "--tags=")
		}
		if !hasTags {
			continue
		}
		specified = true
		tags = nil
		for _, tag := range strings.FieldsFunc(value, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t'
		}) {
			tag = strings.TrimSpace(tag)
			if tag != "" && !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
	}
	return tags, specified
}

func goCommandLineRaceFlag(flags []string) (enabled, specified bool) {
	for _, flag := range flags {
		switch flag {
		case "-race":
			enabled, specified = true, true
		case "-race=true":
			enabled, specified = true, true
		case "-race=false":
			enabled, specified = false, true
		}
	}
	return enabled, specified
}

func goTestPhaseOneFlags(flags []string) []string {
	out := slices.Clone(flags)
	for _, flag := range flags {
		if flag == "-p" || strings.HasPrefix(flag, "-p=") {
			return out
		}
	}
	return append(out, "-p", "2")
}

func goTestPhaseTwoFlags(flags []string) []string {
	out := make([]string, 0, len(flags))
	for i := 0; i < len(flags); i++ {
		switch {
		case flags[i] == "-p":
			if i+1 < len(flags) {
				i++
			}
		case strings.HasPrefix(flags[i], "-p="):
		default:
			out = append(out, flags[i])
		}
	}
	return out
}

func splitGoTestArgs(flags []string) (phase, binary []string) {
	for i, flag := range flags {
		if flag == "-args" {
			return slices.Clone(flags[:i]), slices.Clone(flags[i+1:])
		}
	}
	return slices.Clone(flags), nil
}

func appendGoTestBinaryArgs(argv, binary []string) []string {
	if len(binary) == 0 {
		return argv
	}
	return append(append(argv, "-args"), binary...)
}

func goTestHasCoverageProfile(flags []string) bool {
	for _, flag := range flags {
		if flag == "-coverprofile" || strings.HasPrefix(flag, "-coverprofile=") {
			return true
		}
	}
	return false
}

func removeGoTestCoverageProfile(flags []string) []string {
	out := make([]string, 0, len(flags))
	for i := 0; i < len(flags); i++ {
		if flags[i] == "-coverprofile" {
			if i+1 < len(flags) {
				i++
			}
			continue
		}
		if strings.HasPrefix(flags[i], "-coverprofile=") {
			continue
		}
		out = append(out, flags[i])
	}
	return out
}

func goTestWithDefaultTimeout(flags []string) []string {
	out := slices.Clone(flags)
	for _, flag := range flags {
		if flag == "-timeout" || strings.HasPrefix(flag, "-timeout=") {
			return out
		}
	}
	return append(out, defaultGoTestTimeout)
}

// ParseGoTestJSON parses LF-delimited go test -json output.
func ParseGoTestJSON(output []byte) (GoTestFailureSummary, error) {
	var summary GoTestFailureSummary
	seenFailed := make(map[string]bool)
	seenFailedTests := make(map[string]bool)
	packageOutput := make(map[string]string)
	testOutput := make(map[string]string)
	failedTestOutput := make(map[string]string)
	for lineNumber, line := range bytes.Split(output, []byte{'\n'}) {
		if len(line) == 0 {
			continue
		}
		if line[len(line)-1] == '\r' {
			return summary, fmt.Errorf("go test json line %d uses CRLF framing", lineNumber+1)
		}
		var event struct {
			Action  string `json:"Action"`
			Package string `json:"Package"`
			Test    string `json:"Test"`
			Output  string `json:"Output"`
		}
		if err := json.Unmarshal(line, &event); err != nil {
			return summary, fmt.Errorf("parse go test json line %d: %w", lineNumber+1, err)
		}
		switch event.Action {
		case "fail":
			if event.Package != "" && !seenFailed[event.Package] {
				seenFailed[event.Package] = true
				summary.FailedPackages = append(summary.FailedPackages, event.Package)
			}
			if event.Test != "" {
				key := event.Package + "\x00" + event.Test
				if !seenFailedTests[key] {
					seenFailedTests[key] = true
					summary.FailedTests = append(summary.FailedTests, event.Test)
					failedTestOutput[event.Package] = appendRedactedGoTestDiagnostic(
						failedTestOutput[event.Package],
						testOutput[key],
						goTestPackageDiagnosticBytes,
					)
					summary.FailedPackageOutput = storeGoTestPackageDiagnostic(
						summary.FailedPackageOutput,
						event.Package,
						failedTestOutput[event.Package],
					)
				}
			} else if event.Package != "" {
				combined := appendRedactedGoTestDiagnostic(
					packageOutput[event.Package],
					failedTestOutput[event.Package],
					goTestPackageDiagnosticBytes,
				)
				summary.FailedPackageOutput = storeGoTestPackageDiagnostic(
					summary.FailedPackageOutput,
					event.Package,
					combined,
				)
			}
		case "output":
			if event.Package != "" {
				if event.Test != "" {
					key := event.Package + "\x00" + event.Test
					testOutput[key] = appendRedactedGoTestDiagnostic(
						testOutput[key],
						event.Output,
						goTestPackageDiagnosticBytes,
					)
				} else {
					packageOutput[event.Package] = appendRedactedGoTestDiagnostic(
						packageOutput[event.Package],
						event.Output,
						goTestPackageDiagnosticBytes,
					)
				}
			}
			if strings.Contains(event.Output, "DATA RACE") {
				summary.HasDataRace = true
			}
			lower := strings.ToLower(event.Output)
			if strings.Contains(lower, "[build failed]") ||
				strings.Contains(lower, "panic: test timed out after") {
				summary.HasBuildOrTimeoutError = true
			}
		}
	}
	return summary, nil
}

// RunIsolatedPackageRetry reruns one failed package in the original host or guest lane.
func RunIsolatedPackageRetry(ctx context.Context, runner GuestRunner, target AdapterTarget, req CheckRequest, failedPackage string, flags []string, serializedDaemon ...bool) (GoTestFailureSummary, error) {
	pattern := req.SerializedDaemonPattern
	if pattern == "" {
		pattern = defaultSerializedDaemonPattern
	}
	phaseFlags, binaryArgs := splitGoTestArgs(flags)
	serialized := len(serializedDaemon) > 0 && serializedDaemon[0]
	if serialized {
		phaseFlags = removeGoTestCoverageProfile(phaseFlags)
	}
	argv := append([]string{"go", "test"}, goTestWithDefaultTimeout(phaseFlags)...)
	selectionFlag := "-skip"
	if serialized {
		selectionFlag = "-run"
	}
	argv = append(argv, "-json", "-p", "1", "-count=1", selectionFlag, pattern, failedPackage)
	argv = appendGoTestBinaryArgs(argv, binaryArgs)
	return runGoTestJSONForRequest(ctx, runner, target, req, argv)
}

func runGoTestJSON(ctx context.Context, runner GuestRunner, target AdapterTarget, workspace string, argv []string) (GoTestFailureSummary, error) {
	return runGoTestJSONWithEnvironment(ctx, runner, target, workspace, nil, argv)
}

func runGoTestJSONForRequest(
	ctx context.Context,
	runner GuestRunner,
	target AdapterTarget,
	req CheckRequest,
	argv []string,
) (GoTestFailureSummary, error) {
	overrides := map[string]string{}
	if req.GOOS != "" {
		overrides["GOOS"] = req.GOOS
	}
	if req.GOARCH != "" {
		overrides["GOARCH"] = req.GOARCH
	}
	if req.CGOEnabled != "" {
		overrides["CGO_ENABLED"] = req.CGOEnabled
	}
	if req.GoEnvironmentResolved || req.GOFLAGS != "" {
		overrides["GOFLAGS"] = req.GOFLAGS
	}
	return runGoTestJSONWithEnvironment(
		ctx, runner, target, req.WorkspaceRoot, overrides, argv,
	)
}

func runGoTestJSONWithEnvironment(
	ctx context.Context,
	runner GuestRunner,
	target AdapterTarget,
	workspace string,
	environment map[string]string,
	argv []string,
) (GoTestFailureSummary, error) {
	result, execErr := runner.Exec(ctx, GuestExecSpec{
		Allowlist: []string{"go"}, Argv: argv, Dir: filepath.FromSlash(target.ModuleRootRel),
		Env: replaceEnvironment(ChildEnvironment(workspace), environment), WorkspaceRoot: workspace,
	})
	summary, parseErr := ParseGoTestJSON(result.Stdout)
	if execErr != nil {
		executionErr := &goTestExecutionError{
			command: strings.Join(argv, " "),
			err:     execErr,
		}
		if parseErr != nil {
			return summary, errors.Join(executionErr, parseErr)
		}
		return summary, executionErr
	}
	if parseErr != nil {
		return summary, parseErr
	}
	if result.ExitCode != 0 {
		failedPackages := "<none>"
		if len(summary.FailedPackages) > 0 {
			failedPackages = redactGoTestDiagnosticTail(
				[]byte(strings.Join(summary.FailedPackages, ", ")),
				goTestFailedTestsBytes,
			)
		}
		stdoutTail := redactGoTestDiagnosticTail(result.Stdout, goTestDiagnosticTailBytes)
		if stdoutTail == "" {
			stdoutTail = "<empty>"
		}
		stderrTail := redactGoTestDiagnosticTail(result.Stderr, goTestStderrTailBytes)
		if stderrTail == "" {
			stderrTail = "<empty>"
		}
		failedTests := redactGoTestDiagnosticTail(
			[]byte(strings.Join(summary.FailedTests, ", ")),
			goTestFailedTestsBytes,
		)
		if failedTests == "" {
			failedTests = "<none>"
		}
		packageOutput := formatFailedGoTestPackageOutput(summary)
		return summary, fmt.Errorf(
			"%s: exit %d; failed packages: %s; failed tests: %s; failed package output:\n%s; stdout tail:\n%s; stderr: %s",
			redactGoTestDiagnosticTail([]byte(strings.Join(argv, " ")), goTestDiagnosticTailBytes),
			result.ExitCode,
			failedPackages,
			failedTests,
			packageOutput,
			stdoutTail,
			stderrTail,
		)
	}
	return summary, nil
}

func redactGoTestDiagnosticTail(raw []byte, maxBytes int) string {
	return strings.TrimSpace(
		appendRedactedGoTestDiagnostic("", string(raw), maxBytes),
	)
}

func redactSensitiveGoTestOutput(raw []byte) string {
	text := extraSecretPattern.ReplaceAllString(string(raw), "[REDACTED]")
	return shipmentclose.Redact(strings.ToValidUTF8(text, "\uFFFD"))
}

func appendRedactedGoTestDiagnostic(existing, addition string, maxBytes int) string {
	redacted := redactSensitiveGoTestOutput([]byte(existing + addition))
	if len(redacted) > maxBytes {
		start := len(redacted) - maxBytes
		for start < len(redacted) && !utf8.RuneStart(redacted[start]) {
			start++
		}
		redacted = redacted[start:]
	}
	return redacted
}

func storeGoTestPackageDiagnostic(
	output map[string]string,
	pkg string,
	excerpt string,
) map[string]string {
	if output == nil {
		output = make(map[string]string)
	}
	output[pkg] = redactGoTestDiagnosticTail(
		[]byte(excerpt),
		goTestPackageDiagnosticBytes,
	)
	return output
}

func formatFailedGoTestPackageOutput(summary GoTestFailureSummary) string {
	if len(summary.FailedPackages) == 0 {
		return "<none>"
	}
	var output strings.Builder
	for _, pkg := range summary.FailedPackages {
		if output.Len() > 0 {
			output.WriteByte('\n')
		}
		excerpt := redactGoTestDiagnosticTail(
			[]byte(summary.FailedPackageOutput[pkg]),
			goTestPackageDiagnosticBytes,
		)
		if excerpt == "" {
			excerpt = "<empty>"
		}
		fmt.Fprintf(
			&output,
			"[%s]\n%s",
			redactGoTestDiagnosticTail([]byte(pkg), goTestPackageDiagnosticBytes),
			excerpt,
		)
	}
	return output.String()
}

type goTestExecutionError struct {
	command string
	err     error
}

func (e *goTestExecutionError) Error() string {
	return fmt.Sprintf("%s: %v", e.command, e.err)
}

func (e *goTestExecutionError) Unwrap() error {
	return e.err
}

func mergeGoTestFailureSummary(dst, src GoTestFailureSummary) GoTestFailureSummary {
	dst.HasDataRace = dst.HasDataRace || src.HasDataRace
	dst.HasBuildOrTimeoutError = dst.HasBuildOrTimeoutError || src.HasBuildOrTimeoutError
	seen := make(map[string]bool, len(dst.FailedPackages)+len(src.FailedPackages))
	for _, pkg := range dst.FailedPackages {
		seen[pkg] = true
	}
	for _, pkg := range src.FailedPackages {
		if !seen[pkg] {
			dst.FailedPackages = append(dst.FailedPackages, pkg)
			seen[pkg] = true
		}
	}
	seenTests := make(map[string]bool, len(dst.FailedTests)+len(src.FailedTests))
	for _, test := range dst.FailedTests {
		seenTests[test] = true
	}
	for _, test := range src.FailedTests {
		if !seenTests[test] {
			dst.FailedTests = append(dst.FailedTests, test)
			seenTests[test] = true
		}
	}
	for _, pkg := range src.FailedPackages {
		dst.FailedPackageOutput = storeGoTestPackageDiagnostic(
			dst.FailedPackageOutput,
			pkg,
			appendRedactedGoTestDiagnostic(
				dst.FailedPackageOutput[pkg],
				src.FailedPackageOutput[pkg],
				goTestPackageDiagnosticBytes,
			),
		)
	}
	return dst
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
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
	pathsArg := []string{"git", "diff", "--name-only", "--diff-filter=ACMRT", mergeBase + "..HEAD", "--", "*.go"}
	if strings.TrimSpace(mergeBase) == "" {
		pathsArg = []string{"git", "ls-files", "--", "*.go"}
	}
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
		blob, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
