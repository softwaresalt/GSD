package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/toon"
)

func shapeWorkflowOutput(stdout, stderr, workspace string) string {
	shaped, _ := shapeWorkflowOutputWithSavings(stdout, stderr, workspace)
	return shaped
}

func shapeWorkflowOutputWithSavings(stdout, stderr, workspace string) (string, int) {
	raw := strings.TrimSpace(stdout)
	if stderr != "" {
		if raw != "" {
			raw += "\n"
		}
		raw += stderr
	}
	safe := strings.ToValidUTF8(shipmentclose.Redact(raw), "\uFFFD")
	shaped := outputshape.Shape(safe, outputshape.Options{
		Kind: outputshape.ToolKindGoTest, MaxTokens: workflowOutputTokens,
		DisableSpill: true, WorkspaceRoot: workspace,
	})
	out := strings.ToValidUTF8(shaped.Shaped, "\uFFFD")
	if len(out) > workflowOutputTokens*4 {
		out = truncateWorkflowUTF8(out, workflowOutputTokens*4)
	}
	for outputshape.EstimateTokens(out) > workflowOutputTokens && len(out) > 0 {
		limit := len(out) - minWorkflow(4, len(out))
		out = truncateWorkflowUTF8(out, limit)
	}
	return out, max(outputshape.EstimateTokens(safe)-outputshape.EstimateTokens(out), 0)
}

func workflowTOONSavings(value any) int {
	raw, err := json.Marshal(value)
	if err != nil {
		return 0
	}
	encoded, _, err := toon.EncodeAdaptive(value)
	if err != nil {
		return 0
	}
	return max(outputshape.EstimateTokens(string(raw))-outputshape.EstimateTokens(string(encoded)), 0)
}

func truncateWorkflowUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	value = value[:limit]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

func parseWorkflowRunner(command string) ([]string, error) {
	argv, err := gates.SplitCommandArgv(command)
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 {
		return nil, errors.New("runner command must not be empty")
	}
	allowed := false
	for _, name := range workflowRunnerNames {
		if argv[0] == name {
			allowed = true
			break
		}
	}
	if !allowed {
		return nil, fmt.Errorf("runner executable %q is not allowlisted", argv[0])
	}
	return argv, nil
}

func workflowPrePRRunner(workspace, requested string, requestedProvided bool) ([]string, error) {
	configured, err := ConfiguredTestCommand(workspace)
	if err != nil {
		return nil, err
	}
	expected, err := parseWorkflowRunner(configured)
	if err != nil {
		return nil, fmt.Errorf("configured test.command: %w", err)
	}
	if err := validateWorkflowFullSuiteRunner(expected); err != nil {
		return nil, fmt.Errorf("configured test.command: %w", err)
	}
	if !requestedProvided {
		return expected, nil
	}
	actual, err := parseWorkflowRunner(requested)
	if err != nil {
		return nil, err
	}
	if err := validateWorkflowFullSuiteRunner(actual); err != nil {
		return nil, err
	}
	if !workflowArgvEqual(actual, expected) {
		return nil, fmt.Errorf("--runner must match configured test.command argv exactly: %q", configured)
	}
	return actual, nil
}

func workflowArgvEqual(actual, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	for i := range actual {
		if actual[i] != expected[i] {
			return false
		}
	}
	return true
}

// ConfiguredTestCommand returns the workspace's test runner command.
func ConfiguredTestCommand(workspace string) (string, error) {
	const rel = ".gsd/workspace-profile.yaml"
	profilePath, err := safefs.ResolveContainedPath(workspace, rel)
	if err != nil {
		return "", err
	}
	info, statErr := os.Lstat(profilePath)
	if errors.Is(statErr, os.ErrNotExist) {
		return "go test ./...", nil
	}
	if statErr != nil {
		return "", statErr
	}
	if !info.Mode().IsRegular() || backlogroot.IsSymlinkOrReparsePoint(profilePath) {
		return "", errors.New("workspace profile is not a safe regular file")
	}
	raw, _, err := safefs.ReadContainedReviewFile(workspace, rel, workflowReadLimit)
	if err != nil {
		return "", err
	}
	var profile struct {
		Test struct {
			Command string `yaml:"command"`
		} `yaml:"test"`
	}
	if err := yaml.Unmarshal(raw, &profile); err != nil {
		return "", fmt.Errorf("parse workspace profile: %w", err)
	}
	command := strings.TrimSpace(profile.Test.Command)
	if command == "" {
		return "", errors.New("workspace profile test.command is missing")
	}
	return command, nil
}

func validateWorkflowFullSuiteRunner(argv []string) error {
	if len(argv) == 0 {
		return errors.New("runner command is empty")
	}
	for i, arg := range argv[1:] {
		lower := strings.ToLower(arg)
		pythonModule := (argv[0] == "python" || argv[0] == "python3") && i == 0 && lower == "-m"
		if strings.ContainsAny(arg, ";&|`") || strings.HasPrefix(lower, "$(") ||
			lower == "-c" || lower == "--eval" || lower == "--list-tests" || lower == "--listtests" ||
			lower == "--collect-only" || lower == "--passwithnotests" ||
			lower == "--only-changed" || lower == "--onlychanged" || lower == "--watch" ||
			lower == "--findrelatedtests" || lower == "--run-tests-by-path" || lower == "--runtestsbypath" ||
			lower == "--filter" || strings.HasPrefix(lower, "--filter=") || lower == "--exact" ||
			lower == "--deselect" || strings.HasPrefix(lower, "--deselect=") ||
			lower == "--ignore" || strings.HasPrefix(lower, "--ignore=") ||
			lower == "--lf" || lower == "--ff" || lower == "--failed-first" || lower == "--last-failed" ||
			lower == "--testnamepattern" || lower == "--testpathpattern" || lower == "--test-name-pattern" ||
			lower == "--test-path-pattern" || lower == "-t" || strings.HasPrefix(lower, "-t=") ||
			lower == "--test" || strings.HasPrefix(lower, "--test=") || lower == "--tests" || strings.HasPrefix(lower, "--tests=") ||
			strings.HasPrefix(lower, "-dtest=") || strings.HasPrefix(lower, "-dit.test=") ||
			lower == "-k" || strings.HasPrefix(lower, "-k=") || (!pythonModule && lower == "-m") || strings.HasPrefix(lower, "-m=") ||
			lower == "--grep" || strings.HasPrefix(lower, "--grep=") {
			return fmt.Errorf("runner contains shell, eval, filtered, or no-op syntax %q", arg)
		}
	}
	switch argv[0] {
	case "go":
		if len(argv) < 3 || argv[1] != "test" {
			return errors.New("Go pre-PR runner must be a full `go test ./...` command")
		}
		foundAll := false
		allowValue := false
		for _, arg := range argv[2:] {
			lower := strings.ToLower(arg)
			if allowValue {
				allowValue = false
				continue
			}
			switch {
			case arg == "./...":
				foundAll = true
			case arg == "-count", arg == "-timeout", arg == "-tags":
				allowValue = true
			case strings.HasPrefix(lower, "-run"), strings.HasPrefix(lower, "-skip"), strings.HasPrefix(lower, "-list"):
				return fmt.Errorf("Go runner contains a test selector %q", arg)
			case strings.HasPrefix(arg, "-"):
				continue
			default:
				return fmt.Errorf("Go runner contains a scoped package or operand %q", arg)
			}
		}
		if !foundAll {
			return errors.New("Go pre-PR runner must include ./...")
		}
	case "python", "python3":
		if len(argv) < 3 || argv[1] != "-m" || argv[2] != "pytest" {
			return errors.New("Python pre-PR runner must execute pytest as a module")
		}
		for _, arg := range argv[3:] {
			if !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("Python runner contains a scoped test operand %q", arg)
			}
		}
	case "pytest":
		for _, arg := range argv[1:] {
			if !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("pytest runner contains a scoped test operand %q", arg)
			}
		}
	case "npm", "pnpm", "yarn", "bun":
		if len(argv) < 2 {
			return errors.New("JavaScript pre-PR runner is missing its test command")
		}
		testIndex := 1
		if argv[0] == "npm" && argv[1] == "run" {
			testIndex = 2
		}
		if testIndex >= len(argv) || argv[testIndex] != "test" {
			return errors.New("JavaScript pre-PR runner must execute the test script")
		}
		for _, arg := range argv[testIndex+1:] {
			if arg != "--" && !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("JavaScript runner contains a scoped test operand %q", arg)
			}
		}
	case "npx":
		if len(argv) < 3 || argv[1] != "vitest" || argv[2] != "run" {
			return errors.New("npx pre-PR runner must execute `vitest run`")
		}
		for _, arg := range argv[3:] {
			if !strings.HasPrefix(arg, "-") {
				return fmt.Errorf("Vitest runner contains a scoped test operand %q", arg)
			}
		}
	case "cargo":
		if len(argv) < 2 || argv[1] != "test" {
			return errors.New("Cargo pre-PR runner must execute `cargo test`")
		}
	case "dotnet":
		if len(argv) < 2 || argv[1] != "test" {
			return errors.New("dotnet pre-PR runner must execute `dotnet test`")
		}
	case "mvn", "mvnw":
		if len(argv) < 2 || (argv[1] != "test" && argv[1] != "verify") {
			return errors.New("Maven pre-PR runner must execute test or verify")
		}
	case "gradle", "gradlew":
		if len(argv) < 2 || argv[1] != "test" {
			return errors.New("Gradle pre-PR runner must execute the test task")
		}
	}
	return nil
}
