// Package gates implements deterministic validation gates, pre-review checks, T-shirt sizing, Copilot review polling, DAG readiness, closure evidence, and P-015 shipment cascade classification.
package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Constants for core gate execution.
const (
	DefaultAttemptCeiling     = 3
	DefaultGateTimeoutSeconds = 300
)

var (
	// ValidCheckTypes is the closed set of check_type values.
	ValidCheckTypes = map[string]bool{
		"build":     true,
		"test":      true,
		"lint":      true,
		"typecheck": true,
		"format":    true,
		"security":  true,
		"custom":    true,
	}
	shellMetacharactersRe = regexp.MustCompile(`[;&|` + "`" + `$><\n\r]`)
)

// CheckCommand is a single configured gate check command.
type CheckCommand struct {
	Name           string   `json:"name"`
	CheckType      string   `json:"check_type"`
	Command        string   `json:"command"`
	Required       bool     `json:"required"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	WorkingDir     string   `json:"working_dir"`
	PathGlobs      []string `json:"path_globs"`
}

// GateResult is the structured result of executing a single gate check.
type GateResult struct {
	Name          string  `json:"name"`
	CheckType     string  `json:"check_type"`
	Command       string  `json:"command"`
	Passed        bool    `json:"passed"`
	Skipped       bool    `json:"skipped"`
	Required      bool    `json:"required"`
	ExitCode      int     `json:"exit_code"`
	Stdout        string  `json:"stdout"`
	Stderr        string  `json:"stderr"`
	DurationMs    float64 `json:"duration_ms"`
	SkipReason    string  `json:"skip_reason"`
	FailureReason string  `json:"failure_reason"`
}

// GateConfig holds the workspace gate configuration.
type GateConfig struct {
	AttemptCeiling int            `json:"attempt_ceiling"`
	Checks         []CheckCommand `json:"checks"`
}

// DefaultGateConfig returns a GateConfig with DefaultAttemptCeiling.
func DefaultGateConfig() GateConfig {
	return GateConfig{AttemptCeiling: DefaultAttemptCeiling}
}

// LoadGateConfig loads gate configuration from a YAML file or workspace .gsd/gates.yaml.
func LoadGateConfig(workspace string, configPath string) (GateConfig, error) {
	resolved := configPath
	if resolved == "" {
		cand := filepath.Join(workspace, ".gsd", "gates.yaml")
		if info, err := os.Stat(cand); err == nil && info.Mode().IsRegular() {
			resolved = cand
		}
	}
	if resolved == "" {
		return DefaultGateConfig(), nil
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return GateConfig{}, fmt.Errorf("gate config file not found: %s", resolved)
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return GateConfig{}, err
	}
	var doc map[string]any
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return GateConfig{}, err
	}
	if doc == nil {
		return DefaultGateConfig(), nil
	}
	ceiling := DefaultAttemptCeiling
	switch v := doc["attempt_ceiling"].(type) {
	case int:
		ceiling = v
	case float64:
		ceiling = int(v)
	case bool:
		return GateConfig{}, fmt.Errorf("attempt_ceiling must be a positive integer >= 1, got %v", v)
	case string:
		return GateConfig{}, fmt.Errorf("attempt_ceiling must be a positive integer >= 1, got %q", v)
	}
	if ceiling < 1 {
		return GateConfig{}, fmt.Errorf("attempt_ceiling must be a positive integer >= 1, got %d", ceiling)
	}

	rawChecks, hasChecks := doc["checks"]
	if !hasChecks || rawChecks == nil {
		return GateConfig{AttemptCeiling: ceiling}, nil
	}
	arr, ok := rawChecks.([]any)
	if !ok {
		return GateConfig{}, errors.New("'checks' in gate config must be a list")
	}

	var checks []CheckCommand
	for idx, entry := range arr {
		m, ok := entry.(map[string]any)
		if !ok {
			return GateConfig{}, fmt.Errorf("checks[%d] must be a mapping", idx)
		}
		name, _ := m["name"].(string)
		cmd, _ := m["command"].(string)
		if strings.TrimSpace(name) == "" {
			return GateConfig{}, fmt.Errorf("checks[%d].name must be a non-empty string", idx)
		}
		if strings.TrimSpace(cmd) == "" {
			return GateConfig{}, fmt.Errorf("checks[%d].command must be a non-empty string", idx)
		}
		checkType := "custom"
		if ct, ok := m["check_type"].(string); ok && ct != "" {
			checkType = ct
		}
		if !ValidCheckTypes[checkType] {
			return GateConfig{}, fmt.Errorf("checks[%d].check_type %q is not valid", idx, checkType)
		}
		required := true
		if reqVal, exists := m["required"]; exists {
			b, ok := reqVal.(bool)
			if !ok {
				return GateConfig{}, fmt.Errorf("checks[%d].required must be a boolean", idx)
			}
			required = b
		}
		timeoutSec := DefaultGateTimeoutSeconds
		if tVal, exists := m["timeout_seconds"]; exists && tVal != nil {
			switch tv := tVal.(type) {
			case int:
				timeoutSec = tv
			case float64:
				timeoutSec = int(tv)
			default:
				timeoutSec = -1
			}
			if timeoutSec < 1 {
				return GateConfig{}, fmt.Errorf("checks[%d].timeout_seconds must be a positive integer", idx)
			}
		}
		workingDir := "."
		if wdVal, exists := m["working_dir"]; exists && wdVal != nil {
			wdStr, ok := wdVal.(string)
			if !ok {
				return GateConfig{}, fmt.Errorf("checks[%d].working_dir must be a string", idx)
			}
			workingDir = wdStr
		}
		var pathGlobs []string
		if pgVal, exists := m["path_globs"]; exists && pgVal != nil {
			pgArr, ok := pgVal.([]any)
			if !ok {
				return GateConfig{}, fmt.Errorf("checks[%d].path_globs must be a list of strings", idx)
			}
			for _, g := range pgArr {
				gs, ok := g.(string)
				if !ok {
					return GateConfig{}, fmt.Errorf("checks[%d].path_globs must be a list of strings", idx)
				}
				pathGlobs = append(pathGlobs, gs)
			}
		}
		checks = append(checks, CheckCommand{
			Name:           strings.TrimSpace(name),
			CheckType:      checkType,
			Command:        strings.TrimSpace(cmd),
			Required:       required,
			TimeoutSeconds: timeoutSec,
			WorkingDir:     workingDir,
			PathGlobs:      pathGlobs,
		})
	}
	return GateConfig{AttemptCeiling: ceiling, Checks: checks}, nil
}

// DiscoverChangedFiles discovers changed files in workspace via git diff / status.
func DiscoverChangedFiles(workspace string, stagedOnly bool, baseRef string) []string {
	var cmdArgs []string
	if baseRef != "" {
		cmdArgs = []string{"git", "diff", "--name-only", baseRef}
	} else if stagedOnly {
		cmdArgs = []string{"git", "diff", "--cached", "--name-only"}
	} else {
		cmdArgs = []string{"git", "status", "--porcelain"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cmdArgs[0], cmdArgs[1:]...)
	cmd.Dir = workspace
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return nil
	}
	rawLines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	var files []string
	for _, line := range rawLines {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if baseRef == "" && !stagedOnly {
			entry := strings.TrimSpace(line)
			if len(line) >= 3 {
				entry = strings.TrimSpace(line[3:])
			}
			if idx := strings.Index(entry, " -> "); idx >= 0 {
				entry = strings.TrimSpace(entry[idx+4:])
			}
			if entry != "" {
				files = append(files, strings.ReplaceAll(entry, "\\", "/"))
			}
		} else {
			files = append(files, strings.ReplaceAll(strings.TrimSpace(line), "\\", "/"))
		}
	}
	return files
}

// GlobMatch matches a forward-slash relative path against a glob pattern supporting '**'.
func GlobMatch(relPath, pattern string) bool {
	normPath := strings.TrimPrefix(strings.ReplaceAll(relPath, "\\", "/"), "./")
	normPat := strings.TrimPrefix(strings.ReplaceAll(pattern, "\\", "/"), "./")
	var pathParts, patParts []string
	for _, p := range strings.Split(normPath, "/") {
		if p != "" {
			pathParts = append(pathParts, p)
		}
	}
	for _, p := range strings.Split(normPat, "/") {
		if p != "" {
			patParts = append(patParts, p)
		}
	}
	return matchSegments(pathParts, patParts)
}

func matchSegments(pParts, gParts []string) bool {
	if len(gParts) == 0 {
		return len(pParts) == 0
	}
	if gParts[0] == "**" {
		if matchSegments(pParts, gParts[1:]) {
			return true
		}
		return len(pParts) > 0 && matchSegments(pParts[1:], gParts)
	}
	if len(pParts) == 0 {
		return false
	}
	matched, err := filepath.Match(gParts[0], pParts[0])
	if err != nil || !matched {
		return false
	}
	return matchSegments(pParts[1:], gParts[1:])
}

// FilterFilesByGlobs returns files matching at least one glob in globs (or all files if globs is empty).
func FilterFilesByGlobs(files, globs []string) []string {
	if len(globs) == 0 {
		return append([]string{}, files...)
	}
	var matched []string
	for _, f := range files {
		for _, g := range globs {
			if GlobMatch(f, g) {
				matched = append(matched, f)
				break
			}
		}
	}
	return matched
}

// SplitCommandArgv splits a POSIX-style command string into argv tokens (like shlex.split(..., posix=True)).
func SplitCommandArgv(command string) ([]string, error) {
	var args []string
	var cur strings.Builder
	inToken := false
	inSingle := false
	inDouble := false
	escaped := false

	for i := 0; i < len(command); i++ {
		ch := command[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			inToken = true
			continue
		}
		if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		if inDouble {
			if ch == '\\' {
				if i+1 < len(command) && (command[i+1] == '"' || command[i+1] == '\\' || command[i+1] == '$' || command[i+1] == '`') {
					escaped = true
					continue
				}
				cur.WriteByte(ch)
				continue
			}
			if ch == '"' {
				inDouble = false
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		if ch == '\\' {
			escaped = true
			inToken = true
			continue
		}
		if ch == '\'' {
			inSingle = true
			inToken = true
			continue
		}
		if ch == '"' {
			inDouble = true
			inToken = true
			continue
		}
		if unicode.IsSpace(rune(ch)) {
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		cur.WriteByte(ch)
		inToken = true
	}
	if escaped || inSingle || inDouble {
		return nil, fmt.Errorf("malformed command string %q: unclosed quote or escape", command)
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}

// ValidateSafeCommand parses a command string into an argv list and rejects shell metacharacters.
func ValidateSafeCommand(command string) ([]string, error) {
	if shellMetacharactersRe.MatchString(command) {
		return nil, fmt.Errorf("unsafe shell metacharacters detected in gate command: %q", command)
	}
	argv, err := SplitCommandArgv(command)
	if err != nil {
		return nil, err
	}
	if len(argv) == 0 {
		return nil, errors.New("gate command must not be empty")
	}
	return argv, nil
}

// RunSubprocessGateFunc is an injectable seam for subprocess execution in RunGateCheck.
var RunSubprocessGateFunc = runSubprocessGateDefault

func runSubprocessGateDefault(argv []string, cwd string, timeout time.Duration) (int, string, string, bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return 124, stdout.String(), stderr.String(), true, nil
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), stdout.String(), stderr.String(), false, nil
		}
		return 127, "", err.Error(), false, err
	}
	return 0, stdout.String(), stderr.String(), false, nil
}

// RunGateCheck executes a single gate check command safely without shell=True.
func RunGateCheck(check CheckCommand, workspace string, changedFiles []string) GateResult {
	if len(check.PathGlobs) > 0 && changedFiles != nil {
		matched := FilterFilesByGlobs(changedFiles, check.PathGlobs)
		if len(matched) == 0 {
			return GateResult{
				Name:       check.Name,
				CheckType:  check.CheckType,
				Command:    check.Command,
				Passed:     true,
				Skipped:    true,
				Required:   check.Required,
				ExitCode:   0,
				SkipReason: fmt.Sprintf("No changed files matched path_globs %v", check.PathGlobs),
			}
		}
	}

	argv, err := ValidateSafeCommand(check.Command)
	if err != nil {
		return GateResult{
			Name:          check.Name,
			CheckType:     check.CheckType,
			Command:       check.Command,
			Passed:        false,
			Skipped:       false,
			Required:      check.Required,
			ExitCode:      2,
			Stderr:        err.Error(),
			FailureReason: err.Error(),
		}
	}

	wsResolved, err := filepath.Abs(workspace)
	if err != nil {
		wsResolved = filepath.Clean(workspace)
	}
	if evalWs, err := filepath.EvalSymlinks(wsResolved); err == nil {
		wsResolved = evalWs
	}

	wd := check.WorkingDir
	if wd == "" {
		wd = "."
	}
	cwdCandidate := filepath.Join(wsResolved, filepath.FromSlash(wd))
	cwdResolved, err := filepath.Abs(cwdCandidate)
	if err != nil {
		cwdResolved = filepath.Clean(cwdCandidate)
	}
	if evalCwd, err := filepath.EvalSymlinks(cwdResolved); err == nil {
		cwdResolved = evalCwd
	}

	relCheck, relErr := filepath.Rel(wsResolved, cwdResolved)
	if relErr != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) {
		msg := fmt.Sprintf("working_dir %q escapes workspace root %q", check.WorkingDir, wsResolved)
		return GateResult{
			Name:          check.Name,
			CheckType:     check.CheckType,
			Command:       check.Command,
			Passed:        false,
			Skipped:       false,
			Required:      check.Required,
			ExitCode:      2,
			Stderr:        msg,
			FailureReason: msg,
		}
	}
	if info, err := os.Stat(cwdResolved); err != nil || !info.IsDir() {
		msg := fmt.Sprintf("working_dir does not exist: %s", cwdResolved)
		return GateResult{
			Name:          check.Name,
			CheckType:     check.CheckType,
			Command:       check.Command,
			Passed:        false,
			Skipped:       false,
			Required:      check.Required,
			ExitCode:      2,
			Stderr:        msg,
			FailureReason: msg,
		}
	}

	tSec := check.TimeoutSeconds
	if tSec <= 0 {
		tSec = DefaultGateTimeoutSeconds
	}
	t0 := time.Now()
	exitCode, stdout, stderr, timedOut, execErr := RunSubprocessGateFunc(argv, cwdResolved, time.Duration(tSec)*time.Second)
	durationMs := float64(time.Since(t0).Microseconds()) / 1000.0
	durationMs = float64(int(durationMs*100+0.5)) / 100.0

	if timedOut {
		return GateResult{
			Name:          check.Name,
			CheckType:     check.CheckType,
			Command:       check.Command,
			Passed:        false,
			Skipped:       false,
			Required:      check.Required,
			ExitCode:      124,
			Stdout:        stdout,
			Stderr:        stderr,
			DurationMs:    durationMs,
			FailureReason: fmt.Sprintf("Command timed out after %ds", tSec),
		}
	}
	if execErr != nil {
		msg := fmt.Sprintf("Executable not found: %s", argv[0])
		return GateResult{
			Name:          check.Name,
			CheckType:     check.CheckType,
			Command:       check.Command,
			Passed:        false,
			Skipped:       false,
			Required:      check.Required,
			ExitCode:      127,
			Stderr:        msg,
			DurationMs:    durationMs,
			FailureReason: msg,
		}
	}
	passed := exitCode == 0
	failureReason := ""
	if !passed {
		failureReason = fmt.Sprintf("Command exited with non-zero code %d", exitCode)
	} else if check.CheckType == "test" {
		if err := ValidateNonVacuousTestRun([]byte(stdout), []byte(stderr), exitCode); err != nil {
			passed = false
			failureReason = err.Error()
		}
	}
	return GateResult{
		Name:          check.Name,
		CheckType:     check.CheckType,
		Command:       check.Command,
		Passed:        passed,
		Skipped:       false,
		Required:      check.Required,
		ExitCode:      exitCode,
		Stdout:        stdout,
		Stderr:        stderr,
		DurationMs:    durationMs,
		FailureReason: failureReason,
	}
}

// RunAllGates runs all configured gate checks (optionally filtered by checkTypes) and returns (allRequiredPassed, results).
func RunAllGates(config GateConfig, workspace string, changedFiles []string, checkTypes []string, stopOnFirstFailure bool) (bool, []GateResult) {
	typeSet := make(map[string]bool, len(checkTypes))
	for _, ct := range checkTypes {
		typeSet[ct] = true
	}
	var results []GateResult
	allRequiredPassed := true
	for _, check := range config.Checks {
		if len(typeSet) > 0 && !typeSet[check.CheckType] {
			continue
		}
		res := RunGateCheck(check, workspace, changedFiles)
		results = append(results, res)
		if !res.Passed && res.Required {
			allRequiredPassed = false
			if stopOnFirstFailure {
				break
			}
		}
	}
	return allRequiredPassed, results
}

// CheckCircuitBreaker evaluates whether the feedback loop attempt count has hit the circuit-breaker ceiling.
func CheckCircuitBreaker(attempt, ceiling int) (bool, string) {
	if ceiling < 1 {
		ceiling = DefaultAttemptCeiling
	}
	if attempt >= ceiling {
		return true, fmt.Sprintf("CIRCUIT BREAKER TRIPPED: Attempt %d reached ceiling %d. Halt automated retries and escalate or split the task.", attempt, ceiling)
	}
	remaining := ceiling - attempt
	return false, fmt.Sprintf("Attempt %d/%d (%d retry attempt(s) remaining before circuit breaker).", attempt, ceiling, remaining)
}

// FormatGateReport formats gate execution results as a Markdown report.
func FormatGateReport(results []GateResult, attempt, ceiling int) string {
	requiredFailed := 0
	advisoryFailed := 0
	passedCount := 0
	skippedCount := 0
	for _, r := range results {
		if !r.Passed && r.Required {
			requiredFailed++
		}
		if !r.Passed && !r.Required {
			advisoryFailed++
		}
		if r.Passed && !r.Skipped {
			passedCount++
		}
		if r.Skipped {
			skippedCount++
		}
	}
	overallStatus := "PASS"
	if requiredFailed > 0 {
		overallStatus = "FAIL"
	}
	tripped, breakerMsg := CheckCircuitBreaker(attempt, ceiling)

	lines := []string{
		"# Validation Gate Report",
		"",
		fmt.Sprintf("- **Overall Status**: `%s`", overallStatus),
		fmt.Sprintf("- **Checks Executed**: %d (%d passed, %d skipped, %d required failed, %d advisory failed)", len(results), passedCount, skippedCount, requiredFailed, advisoryFailed),
		fmt.Sprintf("- **Feedback Loop**: %s", breakerMsg),
		"",
		"| Check | Type | Required | Status | Exit Code | Duration (ms) | Notes |",
		"|-------|------|----------|--------|-----------|---------------|-------|",
	}

	for _, r := range results {
		statusLabel := "FAIL"
		if r.Skipped {
			statusLabel = "SKIP"
		} else if r.Passed {
			statusLabel = "PASS"
		}
		note := r.SkipReason
		if !r.Skipped {
			note = r.FailureReason
		}
		reqStr := "no"
		if r.Required {
			reqStr = "yes"
		}
		lines = append(lines, fmt.Sprintf(
			"| `%s` | `%s` | %s | `%s` | %d | %.1f | %s |",
			r.Name, r.CheckType, reqStr, statusLabel, r.ExitCode, r.DurationMs, note,
		))
	}

	var failedResults []GateResult
	for _, r := range results {
		if !r.Passed {
			failedResults = append(failedResults, r)
		}
	}
	if len(failedResults) > 0 {
		lines = append(lines, "", "## Diagnostic Output for Failed Checks")
		for _, r := range failedResults {
			lines = append(lines, "", fmt.Sprintf("### `%s` (`%s`)", r.Name, r.Command))
			if strings.TrimSpace(r.Stdout) != "" {
				s := strings.TrimSpace(r.Stdout)
				if len(s) > 2000 {
					s = s[:2000]
				}
				lines = append(lines, "```text", s, "```")
			}
			if strings.TrimSpace(r.Stderr) != "" {
				s := strings.TrimSpace(r.Stderr)
				if len(s) > 2000 {
					s = s[:2000]
				}
				lines = append(lines, "```text", s, "```")
			}
		}
	}

	if tripped && requiredFailed > 0 {
		lines = append(lines, "", fmt.Sprintf("> **ESCALATION REQUIRED**: %s", breakerMsg))
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatGateReportJSON formats gate execution results as a JSON string.
func FormatGateReportJSON(results []GateResult, attempt, ceiling int) string {
	requiredFailed := 0
	for _, r := range results {
		if !r.Passed && r.Required {
			requiredFailed++
		}
	}
	tripped, breakerMsg := CheckCircuitBreaker(attempt, ceiling)
	status := "PASS"
	if requiredFailed > 0 {
		status = "FAIL"
	}
	checks := make([]map[string]any, len(results))
	for i, r := range results {
		checks[i] = map[string]any{
			"name":           r.Name,
			"check_type":     r.CheckType,
			"command":        r.Command,
			"passed":         r.Passed,
			"skipped":        r.Skipped,
			"required":       r.Required,
			"exit_code":      r.ExitCode,
			"duration_ms":    r.DurationMs,
			"skip_reason":    r.SkipReason,
			"failure_reason": r.FailureReason,
			"stdout":         r.Stdout,
			"stderr":         r.Stderr,
		}
	}
	payload := map[string]any{
		"status":                  status,
		"attempt":                 attempt,
		"ceiling":                 ceiling,
		"circuit_breaker_tripped": tripped && requiredFailed > 0,
		"feedback_message":        breakerMsg,
		"checks":                  checks,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}
