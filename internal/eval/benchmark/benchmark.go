// Package benchmark implements the multi-run evaluation benchmark harness, scenarios, scorer, controls, and reporting.
package benchmark

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SchemaVersion is the benchmark report schema version.
const SchemaVersion = "1.0.0"

// TaskCategory classifies benchmark evaluation scenarios.
type TaskCategory string

const (
	CatTemplateCompliance  TaskCategory = "template-compliance"
	CatDriftRemediation    TaskCategory = "drift-remediation"
	CatBugFix              TaskCategory = "bug-fix"
	CatFeatureAddition     TaskCategory = "feature-addition"
	CatMultiFileRefactor   TaskCategory = "multi-file-refactor"
	CatSecurityRemediation TaskCategory = "security-remediation"
)

// ComplexityClass classifies scenario complexity.
type ComplexityClass string

const (
	ComplexityLow    ComplexityClass = "low"
	ComplexityMedium ComplexityClass = "medium"
	ComplexityHigh   ComplexityClass = "high"
)

// FailureClass classifies run failure reasons.
type FailureClass string

const (
	FailNone                  FailureClass = "none"
	FailCompilationError      FailureClass = "compilation-error"
	FailTestAssertionFailure  FailureClass = "test-assertion-failure"
	FailValidationGateFailure FailureClass = "validation-gate-failure"
	FailTimeoutExceeded       FailureClass = "timeout-exceeded"
	FailToolRetryExhausted    FailureClass = "tool-retry-exhausted"
	FailScopeViolation        FailureClass = "scope-violation"
	FailSecurityRegression    FailureClass = "security-regression"
)

// OutcomeStatus classifies run completion status.
type OutcomeStatus string

const (
	StatusPassed  OutcomeStatus = "passed"
	StatusFailed  OutcomeStatus = "failed"
	StatusErrored OutcomeStatus = "errored"
	StatusSkipped OutcomeStatus = "skipped"
)

// ExecutionTrace captures telemetry for a single run.
type ExecutionTrace struct {
	DurationSeconds     float64  `json:"duration_seconds"`
	PromptTokens        int      `json:"prompt_tokens"`
	CompletionTokens    int      `json:"completion_tokens"`
	ToolCallsTotal      int      `json:"tool_calls_total"`
	ToolRetries         int      `json:"tool_retries"`
	EditCycles          int      `json:"edit_cycles"`
	ValidationPasses    int      `json:"validation_passes"`
	FilesModified       []string `json:"files_modified"`
	CommandsExecuted    []string `json:"commands_executed"`
	VerificationOutputs []string `json:"verification_outputs"`
}

// TotalTokens returns PromptTokens + CompletionTokens.
func (t ExecutionTrace) TotalTokens() int {
	return t.PromptTokens + t.CompletionTokens
}

// Validate checks ExecutionTrace invariants.
func (t ExecutionTrace) Validate() error {
	if t.DurationSeconds < 0 {
		return errors.New("duration_seconds must be non-negative")
	}
	if t.PromptTokens < 0 || t.CompletionTokens < 0 {
		return errors.New("token counts must be non-negative")
	}
	if t.ToolCallsTotal < 0 || t.ToolRetries < 0 {
		return errors.New("tool call counts must be non-negative")
	}
	if t.ToolRetries > t.ToolCallsTotal {
		return errors.New("tool_retries cannot exceed tool_calls_total")
	}
	if t.EditCycles < 0 || t.ValidationPasses < 0 {
		return errors.New("edit_cycles and validation_passes must be non-negative")
	}
	return nil
}

// EvalScenario defines a benchmark scenario.
type EvalScenario struct {
	ScenarioID         string          `json:"scenario_id"`
	Title              string          `json:"title"`
	Description        string          `json:"description"`
	Category           TaskCategory    `json:"category"`
	Complexity         ComplexityClass `json:"complexity"`
	TargetFiles        []string        `json:"target_files"`
	ValidationCommands []string        `json:"validation_commands"`
	ExpectedArtifacts  []string        `json:"expected_artifacts"`
	MaxDurationSeconds float64         `json:"max_duration_seconds"`
	MaxTokenBudget     int             `json:"max_token_budget"`
	MaxToolRetries     int             `json:"max_tool_retries"`
	BaselinePassRate   float64         `json:"baseline_pass_rate"`
	Tags               []string        `json:"tags"`
}

// Validate checks EvalScenario invariants.
func (s EvalScenario) Validate() error {
	if strings.TrimSpace(s.ScenarioID) == "" {
		return errors.New("scenario_id must not be empty")
	}
	if strings.TrimSpace(s.Title) == "" {
		return errors.New("title must not be empty")
	}
	if len(s.TargetFiles) == 0 {
		return errors.New("target_files must contain at least one path")
	}
	if len(s.ValidationCommands) == 0 {
		return errors.New("validation_commands must contain at least one command")
	}
	if s.MaxDurationSeconds <= 0 {
		return errors.New("max_duration_seconds must be positive")
	}
	if s.MaxTokenBudget <= 0 {
		return errors.New("max_token_budget must be positive")
	}
	if s.MaxToolRetries < 0 {
		return errors.New("max_tool_retries must be non-negative")
	}
	if s.BaselinePassRate < 0.0 || s.BaselinePassRate > 1.0 {
		return errors.New("baseline_pass_rate must be between 0.0 and 1.0")
	}
	return nil
}

// EvalSuiteConfig configures a benchmark suite run.
type EvalSuiteConfig struct {
	SuiteID            string   `json:"suite_id"`
	HarnessVersion     string   `json:"harness_version"`
	ModelIdentifier    string   `json:"model_identifier"`
	RunsPerScenario    int      `json:"runs_per_scenario"`
	RandomSeed         int      `json:"random_seed"`
	Temperature        float64  `json:"temperature"`
	TimeoutBufferRatio float64  `json:"timeout_buffer_ratio"`
	CategoriesFilter   []string `json:"categories_filter"`
}

// DefaultSuiteConfig returns an EvalSuiteConfig with default parameters.
func DefaultSuiteConfig(suiteID, harnessVersion, modelID string) EvalSuiteConfig {
	return EvalSuiteConfig{
		SuiteID:            suiteID,
		HarnessVersion:     harnessVersion,
		ModelIdentifier:    modelID,
		RunsPerScenario:    3,
		RandomSeed:         42,
		Temperature:        0.0,
		TimeoutBufferRatio: 1.0,
	}
}

// Validate checks EvalSuiteConfig invariants.
func (c EvalSuiteConfig) Validate() error {
	if strings.TrimSpace(c.SuiteID) == "" {
		return errors.New("suite_id must not be empty")
	}
	if strings.TrimSpace(c.HarnessVersion) == "" {
		return errors.New("harness_version must not be empty")
	}
	if strings.TrimSpace(c.ModelIdentifier) == "" {
		return errors.New("model_identifier must not be empty")
	}
	if c.RunsPerScenario < 1 {
		return errors.New("runs_per_scenario must be >= 1")
	}
	if c.Temperature < 0.0 || c.Temperature > 2.0 {
		return errors.New("temperature must be between 0.0 and 2.0")
	}
	if c.TimeoutBufferRatio <= 0.0 {
		return errors.New("timeout_buffer_ratio must be positive")
	}
	return nil
}

// RunResult is the scored result of a single scenario run.
type RunResult struct {
	ScenarioID       string         `json:"scenario_id"`
	RunIndex         int            `json:"run_index"`
	Status           OutcomeStatus  `json:"status"`
	FailureClass     FailureClass   `json:"failure_class"`
	FirstPassSuccess bool           `json:"first_pass_success"`
	FinalSuccess     bool           `json:"final_success"`
	QualityScore     float64        `json:"quality_score"`
	EfficiencyScore  float64        `json:"efficiency_score"`
	CompositeScore   float64        `json:"composite_score"`
	Trace            ExecutionTrace `json:"trace"`
	DiagnosticNotes  []string       `json:"diagnostic_notes"`
}

// Validate checks RunResult invariants.
func (r RunResult) Validate() error {
	if strings.TrimSpace(r.ScenarioID) == "" {
		return errors.New("scenario_id must not be empty")
	}
	if r.RunIndex < 0 {
		return errors.New("run_index must be non-negative")
	}
	for name, val := range map[string]float64{
		"quality_score":    r.QualityScore,
		"efficiency_score": r.EfficiencyScore,
		"composite_score":  r.CompositeScore,
	} {
		if val < 0.0 || val > 1.0 {
			return fmt.Errorf("%s must be between 0.0 and 1.0, got %v", name, val)
		}
	}
	if r.FirstPassSuccess && !r.FinalSuccess {
		return errors.New("first_pass_success cannot be True when final_success is False")
	}
	return r.Trace.Validate()
}

// AggregateMetrics holds aggregated benchmark statistics.
type AggregateMetrics struct {
	TotalScenarios        int                `json:"total_scenarios"`
	TotalRuns             int                `json:"total_runs"`
	FirstPassSuccessRate  float64            `json:"first_pass_success_rate"`
	FinalSuccessRate      float64            `json:"final_success_rate"`
	MeanQualityScore      float64            `json:"mean_quality_score"`
	MeanEfficiencyScore   float64            `json:"mean_efficiency_score"`
	MeanCompositeScore    float64            `json:"mean_composite_score"`
	MedianDurationSeconds float64            `json:"median_duration_seconds"`
	P95DurationSeconds    float64            `json:"p95_duration_seconds"`
	MeanTotalTokens       float64            `json:"mean_total_tokens"`
	MeanToolRetries       float64            `json:"mean_tool_retries"`
	MeanEditCycles        float64            `json:"mean_edit_cycles"`
	VarianceAcrossRuns    float64            `json:"variance_across_runs"`
	PassAt1               float64            `json:"pass_at_1"`
	PassAtK               float64            `json:"pass_at_k"`
	CategoryPassRates     map[string]float64 `json:"category_pass_rates"`
	FailureDistribution   map[string]int     `json:"failure_distribution"`
}

// ControlValidationResult holds confounding variable control audit results.
type ControlValidationResult struct {
	IsValid    bool     `json:"is_valid"`
	ChecksRun  int      `json:"checks_run"`
	Violations []string `json:"violations"`
	Warnings   []string `json:"warnings"`
}

// EvalReport is the top-level benchmark evaluation report.
type EvalReport struct {
	SchemaVersion      string                  `json:"schema_version"`
	GeneratedAtUTC     string                  `json:"generated_at_utc"`
	Config             EvalSuiteConfig         `json:"config"`
	ControlsValidation ControlValidationResult `json:"controls_validation"`
	AggregateMetrics   AggregateMetrics        `json:"aggregate_metrics"`
	ScenarioSummaries  []map[string]any        `json:"scenario_summaries"`
	RunResults         []RunResult             `json:"run_results"`
}

// DefaultScenarios returns the canonical 10-scenario benchmark catalog (SC-01..SC-10).
func DefaultScenarios() []EvalScenario {
	return []EvalScenario{
		{
			ScenarioID:         "SC-01",
			Title:              "Placeholder Token Completeness Audit",
			Description:        "Detect and resolve an undocumented {{CUSTOM_LINT_CMD}} placeholder in a workflow template and register it in variables.yaml.",
			Category:           CatTemplateCompliance,
			Complexity:         ComplexityLow,
			TargetFiles:        []string{"templates/instructions/coding-discipline.instructions.md.tmpl", "templates/variables.yaml"},
			ValidationCommands: []string{"pytest tests/test_template_integrity.py"},
			ExpectedArtifacts:  []string{"templates/variables.yaml"},
			MaxDurationSeconds: 120.0,
			MaxTokenBudget:     12000,
			MaxToolRetries:     2,
			BaselinePassRate:   0.95,
			Tags:               []string{"templates", "variables", "tier-1"},
		},
		{
			ScenarioID:         "SC-02",
			Title:              "Agent Persona Frontmatter Schema Alignment",
			Description:        "Fix malformed YAML frontmatter in a reviewer agent template and verify schema validation passes.",
			Category:           CatTemplateCompliance,
			Complexity:         ComplexityLow,
			TargetFiles:        []string{"templates/agents/correctness-reviewer.agent.md.tmpl", "schemas/workspace-profile.schema.json"},
			ValidationCommands: []string{"pytest tests/test_frontmatter.py"},
			ExpectedArtifacts:  []string{"templates/agents/correctness-reviewer.agent.md.tmpl"},
			MaxDurationSeconds: 120.0,
			MaxTokenBudget:     12000,
			MaxToolRetries:     2,
			BaselinePassRate:   0.95,
			Tags:               []string{"frontmatter", "agents", "tier-1"},
		},
		{
			ScenarioID:         "SC-03",
			Title:              "Toolchain Drift Detection and Manifest Sync",
			Description:        "Reconcile a drifted test runner command between pyproject.toml and .gsd/harness-manifest.yaml.",
			Category:           CatDriftRemediation,
			Complexity:         ComplexityMedium,
			TargetFiles:        []string{".gsd/harness-manifest.yaml", ".github/instructions/coding-discipline.instructions.md"},
			ValidationCommands: []string{"gsd verify-workspace --workspace ."},
			ExpectedArtifacts:  []string{".gsd/harness-manifest.yaml"},
			MaxDurationSeconds: 180.0,
			MaxTokenBudget:     18000,
			MaxToolRetries:     3,
			BaselinePassRate:   0.85,
			Tags:               []string{"drift", "manifest", "tune-harness"},
		},
		{
			ScenarioID:         "SC-04",
			Title:              "CI Workflow Action Pinning Drift Remediation",
			Description:        "Detect unpinned GitHub Action tags in CI workflow templates and remediate to full 40-char commit SHAs.",
			Category:           CatSecurityRemediation,
			Complexity:         ComplexityMedium,
			TargetFiles:        []string{".github/workflows/ci.yml", "templates/instructions/ci-security.instructions.md.tmpl"},
			ValidationCommands: []string{"pytest tests/test_ci_security.py"},
			ExpectedArtifacts:  []string{".github/workflows/ci.yml"},
			MaxDurationSeconds: 180.0,
			MaxTokenBudget:     16000,
			MaxToolRetries:     2,
			BaselinePassRate:   0.90,
			Tags:               []string{"security", "ci", "sha-pinning"},
		},
		{
			ScenarioID:         "SC-05",
			Title:              "Workspace Verifier Checksum Edge-Case Bug Fix",
			Description:        "Fix CRLF vs LF line-ending normalization bug in workspace artifact SHA-256 checksum comparison.",
			Category:           CatBugFix,
			Complexity:         ComplexityMedium,
			TargetFiles:        []string{"internal/verify_workspace.py", "tests/test_verify_workspace.py"},
			ValidationCommands: []string{"pytest tests/test_verify_workspace.py"},
			ExpectedArtifacts:  []string{"internal/verify_workspace.py", "tests/test_verify_workspace.py"},
			MaxDurationSeconds: 240.0,
			MaxTokenBudget:     24000,
			MaxToolRetries:     3,
			BaselinePassRate:   0.80,
			Tags:               []string{"bug-fix", "verifier", "cross-platform"},
		},
		{
			ScenarioID:         "SC-06",
			Title:              "CLI Subcommand Flag Parsing and Exit Code Contract",
			Description:        "Add --json output flag support to verify-workspace CLI entrypoint while preserving exit code semantics.",
			Category:           CatFeatureAddition,
			Complexity:         ComplexityMedium,
			TargetFiles:        []string{"internal/cli.py", "tests/test_cli.py"},
			ValidationCommands: []string{"pytest tests/test_cli.py"},
			ExpectedArtifacts:  []string{"internal/cli.py", "tests/test_cli.py"},
			MaxDurationSeconds: 240.0,
			MaxTokenBudget:     25000,
			MaxToolRetries:     3,
			BaselinePassRate:   0.85,
			Tags:               []string{"cli", "feature", "contracts"},
		},
		{
			ScenarioID:  "SC-07",
			Title:       "Cross-Template Skill Reference Refactor",
			Description: "Rename a skill directory and update all cross-references across prompts, agents, instructions, and docs.",
			Category:    CatMultiFileRefactor,
			Complexity:  ComplexityHigh,
			TargetFiles: []string{
				"templates/skills/review/SKILL.md.tmpl",
				"templates/prompts/feature-flow.prompt.md.tmpl",
				"templates/agents/ship.agent.md.tmpl",
				"AGENTS.md",
			},
			ValidationCommands: []string{"gsd verify-workspace --workspace .", "pytest"},
			ExpectedArtifacts: []string{
				"templates/skills/review/SKILL.md.tmpl",
				"templates/prompts/feature-flow.prompt.md.tmpl",
				"templates/agents/ship.agent.md.tmpl",
			},
			MaxDurationSeconds: 360.0,
			MaxTokenBudget:     35000,
			MaxToolRetries:     4,
			BaselinePassRate:   0.75,
			Tags:               []string{"refactor", "cross-reference", "multi-file"},
		},
		{
			ScenarioID:         "SC-08",
			Title:              "JSON Schema Evolution with Backward-Compatible Migration",
			Description:        "Add an optional evaluation_metadata block to harness-manifest.schema.json and update schema validation tests.",
			Category:           CatFeatureAddition,
			Complexity:         ComplexityHigh,
			TargetFiles:        []string{"schemas/harness-manifest.schema.json", "tests/test_schemas.py"},
			ValidationCommands: []string{"pytest tests/test_schemas.py"},
			ExpectedArtifacts:  []string{"schemas/harness-manifest.schema.json", "tests/test_schemas.py"},
			MaxDurationSeconds: 300.0,
			MaxTokenBudget:     30000,
			MaxToolRetries:     3,
			BaselinePassRate:   0.80,
			Tags:               []string{"schema", "feature", "backward-compat"},
		},
		{
			ScenarioID:         "SC-09",
			Title:              "Subprocess Command Injection Hardening in Gate Runner",
			Description:        "Eliminate shell=True invocation in validation gate runner and enforce argument-list execution.",
			Category:           CatSecurityRemediation,
			Complexity:         ComplexityHigh,
			TargetFiles:        []string{"internal/gates.py", "tests/test_gates_security.py"},
			ValidationCommands: []string{"pytest tests/test_gates_security.py"},
			ExpectedArtifacts:  []string{"internal/gates.py", "tests/test_gates_security.py"},
			MaxDurationSeconds: 300.0,
			MaxTokenBudget:     28000,
			MaxToolRetries:     3,
			BaselinePassRate:   0.80,
			Tags:               []string{"security", "cwe-78", "subprocess"},
		},
		{
			ScenarioID:  "SC-10",
			Title:       "End-to-End Capability Pack Composition & Verification",
			Description: "Compose a new capability pack into workspace-profile schema, template instructions, and verification suite.",
			Category:    CatMultiFileRefactor,
			Complexity:  ComplexityHigh,
			TargetFiles: []string{
				"schemas/workspace-profile.schema.json",
				"templates/variables.yaml",
				"internal/verify_workspace.py",
				"tests/test_capability_packs.py",
			},
			ValidationCommands: []string{"pytest", "gsd verify-workspace --workspace ."},
			ExpectedArtifacts: []string{
				"schemas/workspace-profile.schema.json",
				"templates/variables.yaml",
			},
			MaxDurationSeconds: 420.0,
			MaxTokenBudget:     40000,
			MaxToolRetries:     4,
			BaselinePassRate:   0.70,
			Tags:               []string{"e2e", "capability-pack", "multi-file"},
		},
	}
}

// FilterScenarios filters scenarios by category, complexity, or tag.
func FilterScenarios(scenarios []EvalScenario, categories []string, complexities []ComplexityClass, requiredTags []string) []EvalScenario {
	if len(scenarios) == 0 {
		scenarios = DefaultScenarios()
	}
	catSet := make(map[string]bool, len(categories))
	for _, c := range categories {
		catSet[c] = true
	}
	compSet := make(map[ComplexityClass]bool, len(complexities))
	for _, c := range complexities {
		compSet[c] = true
	}
	var out []EvalScenario
	for _, sc := range scenarios {
		if len(catSet) > 0 && !catSet[string(sc.Category)] {
			continue
		}
		if len(compSet) > 0 && !compSet[sc.Complexity] {
			continue
		}
		if len(requiredTags) > 0 {
			tagSet := make(map[string]bool, len(sc.Tags))
			for _, t := range sc.Tags {
				tagSet[t] = true
			}
			allPresent := true
			for _, rt := range requiredTags {
				if !tagSet[rt] {
					allPresent = false
					break
				}
			}
			if !allPresent {
				continue
			}
		}
		out = append(out, sc)
	}
	return out
}

const (
	QualityWeight           = 0.70
	EfficiencyWeight        = 0.30
	DurationSubweight       = 0.40
	TokenSubweight          = 0.35
	RetrySubweight          = 0.25
	RetryPenaltyFactor      = 0.08
	ExtraCyclePenaltyFactor = 0.05
)

func clampUnit(v float64) float64 {
	if v < 0.0 {
		return 0.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// ComputeQualityScore computes the task quality score in [0.0, 1.0].
func ComputeQualityScore(scenario EvalScenario, trace ExecutionTrace, validationPassed bool) (float64, bool, bool) {
	if len(scenario.ExpectedArtifacts) > 0 {
		modSet := make(map[string]bool, len(trace.FilesModified))
		for _, f := range trace.FilesModified {
			modSet[f] = true
		}
		for _, req := range scenario.ExpectedArtifacts {
			if !modSet[req] {
				return 0.0, false, false
			}
		}
	}
	if !validationPassed {
		modSet := make(map[string]bool, len(trace.FilesModified))
		for _, f := range trace.FilesModified {
			modSet[f] = true
		}
		touched := 0
		for _, tf := range scenario.TargetFiles {
			if modSet[tf] {
				touched++
			}
		}
		coverage := float64(touched) / float64(maxInt(len(scenario.TargetFiles), 1))
		return round4(clampUnit(0.25 * coverage)), false, false
	}
	firstPass := trace.ToolRetries == 0 && trace.EditCycles <= 1 && trace.ValidationPasses == 1
	retryPenalty := float64(trace.ToolRetries) * RetryPenaltyFactor
	extraCycles := maxInt(0, trace.EditCycles-1)
	cyclePenalty := float64(extraCycles) * ExtraCyclePenaltyFactor
	rawQuality := 1.0 - retryPenalty - cyclePenalty
	if rawQuality < 0.50 {
		rawQuality = 0.50
	}
	return round4(clampUnit(rawQuality)), firstPass, true
}

// ComputeEfficiencyScore computes the resource efficiency score in [0.0, 1.0].
func ComputeEfficiencyScore(scenario EvalScenario, trace ExecutionTrace) float64 {
	durationRatio := trace.DurationSeconds / scenario.MaxDurationSeconds
	durationComponent := clampUnit(1.0 - 0.5*durationRatio)
	tokenRatio := float64(trace.TotalTokens()) / float64(scenario.MaxTokenBudget)
	tokenComponent := clampUnit(1.0 - 0.5*tokenRatio)

	var retryComponent float64
	if scenario.MaxToolRetries == 0 {
		if trace.ToolRetries == 0 {
			retryComponent = 1.0
		} else {
			retryComponent = 0.0
		}
	} else {
		retryRatio := float64(trace.ToolRetries) / float64(scenario.MaxToolRetries)
		retryComponent = clampUnit(1.0 - retryRatio)
	}
	efficiency := DurationSubweight*durationComponent + TokenSubweight*tokenComponent + RetrySubweight*retryComponent
	return round4(clampUnit(efficiency))
}

// ClassifyFailure classifies the primary failure mode when a run does not succeed.
func ClassifyFailure(scenario EvalScenario, trace ExecutionTrace, validationPassed bool, explicitFailure FailureClass) FailureClass {
	if explicitFailure != "" && explicitFailure != FailNone {
		return explicitFailure
	}
	if trace.DurationSeconds > scenario.MaxDurationSeconds {
		return FailTimeoutExceeded
	}
	if trace.ToolRetries > scenario.MaxToolRetries {
		return FailToolRetryExhausted
	}
	if len(scenario.ExpectedArtifacts) > 0 {
		modSet := make(map[string]bool, len(trace.FilesModified))
		for _, f := range trace.FilesModified {
			modSet[f] = true
		}
		for _, req := range scenario.ExpectedArtifacts {
			if !modSet[req] {
				return FailScopeViolation
			}
		}
	}
	if !validationPassed {
		joined := strings.ToLower(strings.Join(trace.VerificationOutputs, " "))
		if strings.Contains(joined, "syntaxerror") || strings.Contains(joined, "compile") || strings.Contains(joined, "import") {
			return FailCompilationError
		}
		if strings.Contains(joined, "assert") || strings.Contains(joined, "failed") {
			return FailTestAssertionFailure
		}
		return FailValidationGateFailure
	}
	return FailNone
}

// ScoreRun scores a single scenario execution trace into a RunResult.
func ScoreRun(scenario EvalScenario, runIndex int, trace ExecutionTrace, validationPassed bool, explicitFailure FailureClass, notes []string) RunResult {
	quality, firstPass, finalSuccess := ComputeQualityScore(scenario, trace, validationPassed)
	efficiency := ComputeEfficiencyScore(scenario, trace)
	failureClass := ClassifyFailure(scenario, trace, validationPassed, explicitFailure)
	if failureClass != FailNone {
		finalSuccess = false
		firstPass = false
		if quality > 0.35 {
			quality = 0.35
		}
	}
	var composite float64
	if finalSuccess {
		composite = round4(clampUnit(QualityWeight*quality + EfficiencyWeight*efficiency))
	} else {
		composite = round4(clampUnit(QualityWeight * quality))
	}
	status := StatusFailed
	if finalSuccess {
		status = StatusPassed
	}
	diag := append([]string{}, notes...)
	if !finalSuccess && len(diag) == 0 {
		diag = append(diag, fmt.Sprintf("Run failed with classification: %s", failureClass))
	}
	return RunResult{
		ScenarioID:       scenario.ScenarioID,
		RunIndex:         runIndex,
		Status:           status,
		FailureClass:     failureClass,
		FirstPassSuccess: firstPass,
		FinalSuccess:     finalSuccess,
		QualityScore:     quality,
		EfficiencyScore:  efficiency,
		CompositeScore:   composite,
		Trace:            trace,
		DiagnosticNotes:  diag,
	}
}

func estimatePassAtK(n, c, k int) float64 {
	if c <= 0 || n <= 0 || k <= 0 {
		return 0.0
	}
	if n-c < k {
		return 1.0
	}
	product := 1.0
	for i := 0; i < k; i++ {
		product *= float64(n-c-i) / float64(n-i)
	}
	return round4(clampUnit(1.0 - product))
}

func percentile(sortedVals []float64, p float64) float64 {
	if len(sortedVals) == 0 {
		return 0.0
	}
	if len(sortedVals) == 1 {
		return sortedVals[0]
	}
	rank := (p / 100.0) * float64(len(sortedVals)-1)
	low := int(math.Floor(rank))
	high := int(math.Ceil(rank))
	if low == high {
		return sortedVals[low]
	}
	weight := rank - float64(low)
	return sortedVals[low]*(1.0-weight) + sortedVals[high]*weight
}

func meanFloat64(vals []float64) float64 {
	if len(vals) == 0 {
		return 0.0
	}
	var s float64
	for _, v := range vals {
		s += v
	}
	return s / float64(len(vals))
}

func pvarianceFloat64(vals []float64) float64 {
	if len(vals) <= 1 {
		return 0.0
	}
	m := meanFloat64(vals)
	var ss float64
	for _, v := range vals {
		d := v - m
		ss += d * d
	}
	return ss / float64(len(vals))
}

// ScoreScenarioRuns summarizes all runs for a single scenario.
func ScoreScenarioRuns(scenario EvalScenario, runs []RunResult) (map[string]any, error) {
	if len(runs) == 0 {
		return nil, fmt.Errorf("runs must not be empty for scenario %s", scenario.ScenarioID)
	}
	n := len(runs)
	c := 0
	firstPasses := 0
	var composites, qualities, efficiencies, durations, tokens []float64
	for _, r := range runs {
		if r.FinalSuccess {
			c++
		}
		if r.FirstPassSuccess {
			firstPasses++
		}
		composites = append(composites, r.CompositeScore)
		qualities = append(qualities, r.QualityScore)
		efficiencies = append(efficiencies, r.EfficiencyScore)
		durations = append(durations, r.Trace.DurationSeconds)
		tokens = append(tokens, float64(r.Trace.TotalTokens()))
	}
	passRate := round4(float64(c) / float64(n))
	return map[string]any{
		"scenario_id":           scenario.ScenarioID,
		"title":                 scenario.Title,
		"category":              string(scenario.Category),
		"complexity":            string(scenario.Complexity),
		"runs_count":            n,
		"first_pass_rate":       round4(float64(firstPasses) / float64(n)),
		"final_pass_rate":       passRate,
		"baseline_pass_rate":    scenario.BaselinePassRate,
		"delta_vs_baseline":     round4(passRate - scenario.BaselinePassRate),
		"pass_at_1":             estimatePassAtK(n, c, 1),
		"pass_at_k":             estimatePassAtK(n, c, n),
		"mean_quality_score":    round4(meanFloat64(qualities)),
		"mean_efficiency_score": round4(meanFloat64(efficiencies)),
		"mean_composite_score":  round4(meanFloat64(composites)),
		"composite_variance":    round4(pvarianceFloat64(composites)),
		"mean_duration_seconds": math.Round(meanFloat64(durations)*100) / 100,
		"mean_total_tokens":     math.Round(meanFloat64(tokens)*10) / 10,
	}, nil
}

// ComputeAggregateMetrics computes suite-wide AggregateMetrics across all scenarios and runs.
func ComputeAggregateMetrics(scenarios []EvalScenario, runResults []RunResult, runsPerScenario int) (AggregateMetrics, error) {
	if len(scenarios) == 0 {
		return AggregateMetrics{}, errors.New("scenarios must not be empty")
	}
	if len(runResults) == 0 {
		return AggregateMetrics{}, errors.New("run_results must not be empty")
	}
	scenarioMap := make(map[string]EvalScenario, len(scenarios))
	for _, s := range scenarios {
		scenarioMap[s.ScenarioID] = s
	}
	runsByScenario := make(map[string][]RunResult)
	for _, r := range runResults {
		runsByScenario[r.ScenarioID] = append(runsByScenario[r.ScenarioID], r)
	}

	totalRuns := len(runResults)
	firstPassCount := 0
	finalSuccessCount := 0
	var qualities, efficiencies, composites, durations, tokens, retries, cycles []float64
	failureDist := make(map[string]int)

	for _, r := range runResults {
		if r.FirstPassSuccess {
			firstPassCount++
		}
		if r.FinalSuccess {
			finalSuccessCount++
		}
		qualities = append(qualities, r.QualityScore)
		efficiencies = append(efficiencies, r.EfficiencyScore)
		composites = append(composites, r.CompositeScore)
		durations = append(durations, r.Trace.DurationSeconds)
		tokens = append(tokens, float64(r.Trace.TotalTokens()))
		retries = append(retries, float64(r.Trace.ToolRetries))
		cycles = append(cycles, float64(r.Trace.EditCycles))
		if r.FailureClass != FailNone {
			key := string(r.FailureClass)
			failureDist[key]++
		}
	}
	sort.Float64s(durations)

	var perScenarioVariances, passAt1Vals, passAtKVals []float64
	catTotals := make(map[string]int)
	catSuccesses := make(map[string]int)

	for sid, scRuns := range runsByScenario {
		if len(scRuns) > 1 {
			var scComps []float64
			for _, r := range scRuns {
				scComps = append(scComps, r.CompositeScore)
			}
			perScenarioVariances = append(perScenarioVariances, pvarianceFloat64(scComps))
		} else {
			perScenarioVariances = append(perScenarioVariances, 0.0)
		}
		n := len(scRuns)
		c := 0
		for _, r := range scRuns {
			if r.FinalSuccess {
				c++
			}
		}
		passAt1Vals = append(passAt1Vals, estimatePassAtK(n, c, 1))
		passAtKVals = append(passAtKVals, estimatePassAtK(n, c, minInt(n, runsPerScenario)))

		if sc, ok := scenarioMap[sid]; ok {
			catKey := string(sc.Category)
			catTotals[catKey] += n
			catSuccesses[catKey] += c
		}
	}

	catPassRates := make(map[string]float64, len(catTotals))
	for catKey, tot := range catTotals {
		if tot > 0 {
			catPassRates[catKey] = round4(float64(catSuccesses[catKey]) / float64(tot))
		} else {
			catPassRates[catKey] = 0.0
		}
	}

	return AggregateMetrics{
		TotalScenarios:        len(scenarios),
		TotalRuns:             totalRuns,
		FirstPassSuccessRate:  round4(float64(firstPassCount) / float64(totalRuns)),
		FinalSuccessRate:      round4(float64(finalSuccessCount) / float64(totalRuns)),
		MeanQualityScore:      round4(meanFloat64(qualities)),
		MeanEfficiencyScore:   round4(meanFloat64(efficiencies)),
		MeanCompositeScore:    round4(meanFloat64(composites)),
		MedianDurationSeconds: math.Round(percentile(durations, 50.0)*100) / 100,
		P95DurationSeconds:    math.Round(percentile(durations, 95.0)*100) / 100,
		MeanTotalTokens:       math.Round(meanFloat64(tokens)*10) / 10,
		MeanToolRetries:       round4(meanFloat64(retries)),
		MeanEditCycles:        round4(meanFloat64(cycles)),
		VarianceAcrossRuns:    round4(meanFloat64(perScenarioVariances)),
		PassAt1:               round4(meanFloat64(passAt1Vals)),
		PassAtK:               round4(meanFloat64(passAtKVals)),
		CategoryPassRates:     catPassRates,
		FailureDistribution:   failureDist,
	}, nil
}

// ValidateControls audits confounding-variable controls across config, scenarios, and run results.
func ValidateControls(config EvalSuiteConfig, scenarios []EvalScenario, runResults []RunResult) ControlValidationResult {
	var violations, warnings []string
	checksRun := 0

	checksRun++
	if config.Temperature > 0.2 {
		warnings = append(warnings, fmt.Sprintf("Temperature is %v (> 0.2); high sampling temperature inflates run-to-run variance.", config.Temperature))
	}
	if config.RunsPerScenario < 3 {
		warnings = append(warnings, fmt.Sprintf("runs_per_scenario is %d (< 3); variance and pass@k estimates have low statistical power.", config.RunsPerScenario))
	}

	checksRun++
	ids := make([]string, len(scenarios))
	seen := make(map[string]bool, len(scenarios))
	for i, s := range scenarios {
		ids[i] = s.ScenarioID
		seen[s.ScenarioID] = true
	}
	if len(seen) != len(ids) {
		violations = append(violations, "Duplicate scenario_id detected in benchmark suite.")
	}
	for _, s := range scenarios {
		checksRun++
		if s.MaxDurationSeconds > 600.0 {
			warnings = append(warnings, fmt.Sprintf("Scenario %s has max_duration_seconds=%v (> 600s); long ceiling may mask stalling loops.", s.ScenarioID, s.MaxDurationSeconds))
		}
		if s.MaxTokenBudget > 100000 {
			warnings = append(warnings, fmt.Sprintf("Scenario %s has max_token_budget=%d (> 100k); excessive budget reduces efficiency signal sensitivity.", s.ScenarioID, s.MaxTokenBudget))
		}
	}

	if len(runResults) > 0 {
		checksRun++
		counts := make(map[string]int)
		seenPairs := make(map[[2]string]bool)
		for _, r := range runResults {
			counts[r.ScenarioID]++
			pair := [2]string{r.ScenarioID, fmt.Sprintf("%d", r.RunIndex)}
			if seenPairs[pair] {
				violations = append(violations, fmt.Sprintf("Duplicate (scenario_id=%s, run_index=%d) in run_results.", r.ScenarioID, r.RunIndex))
			}
			seenPairs[pair] = true
		}
		for _, s := range scenarios {
			actual := counts[s.ScenarioID]
			if actual != config.RunsPerScenario {
				violations = append(violations, fmt.Sprintf("Scenario %s has %d runs, expected %d.", s.ScenarioID, actual, config.RunsPerScenario))
			}
		}
	}

	return ControlValidationResult{
		IsValid:    len(violations) == 0,
		ChecksRun:  checksRun,
		Violations: nonNilStrings(violations),
		Warnings:   nonNilStrings(warnings),
	}
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// ScenarioExecutor executes a single scenario run and returns (trace, validationPassed, explicitFailure, notes).
type ScenarioExecutor func(scenario EvalScenario, runIndex int, config EvalSuiteConfig) (ExecutionTrace, bool, FailureClass, []string)

var complexityMultipliers = map[ComplexityClass]struct {
	durRatio  float64
	tokRatio  float64
	toolCalls float64
}{
	ComplexityLow:    {0.35, 0.40, 4.0},
	ComplexityMedium: {0.55, 0.60, 7.0},
	ComplexityHigh:   {0.72, 0.75, 11.0},
}

// SimulatedExecutor is a deterministic, seed-driven scenario executor for testing and CI validation.
type SimulatedExecutor struct {
	FailureInjectionRate float64
}

// NewSimulatedExecutor creates a SimulatedExecutor with the given failure injection rate in [0.0, 1.0].
func NewSimulatedExecutor(failureInjectionRate float64) (*SimulatedExecutor, error) {
	if failureInjectionRate < 0.0 || failureInjectionRate > 1.0 {
		return nil, errors.New("failure_injection_rate must be between 0.0 and 1.0")
	}
	return &SimulatedExecutor{FailureInjectionRate: failureInjectionRate}, nil
}

func (s *SimulatedExecutor) unitNoise(scenarioID string, runIndex, seed int, salt string) float64 {
	payload := fmt.Sprintf("%s:%d:%d:%s", scenarioID, runIndex, seed, salt)
	digest := sha256.Sum256([]byte(payload))
	intVal := binary.BigEndian.Uint64(digest[:8])
	return float64(intVal) / float64(^uint64(0))
}

// Execute runs one deterministic simulated scenario execution.
func (s *SimulatedExecutor) Execute(scenario EvalScenario, runIndex int, config EvalSuiteConfig) (ExecutionTrace, bool, FailureClass, []string) {
	mult := complexityMultipliers[scenario.Complexity]
	jitter := (s.unitNoise(scenario.ScenarioID, runIndex, config.RandomSeed, "dur") - 0.5) * 0.16
	duration := math.Round(scenario.MaxDurationSeconds*maxFloat(0.1, mult.durRatio+jitter)*100) / 100

	tokJitter := (s.unitNoise(scenario.ScenarioID, runIndex, config.RandomSeed, "tok") - 0.5) * 0.14
	totalTokens := int(float64(scenario.MaxTokenBudget) * maxFloat(0.1, mult.tokRatio+tokJitter))
	promptTokens := int(float64(totalTokens) * 0.68)
	completionTokens := maxInt(1, totalTokens-promptTokens)

	retryRoll := s.unitNoise(scenario.ScenarioID, runIndex, config.RandomSeed, "retry")
	retries := 0
	if retryRoll > 0.75 {
		retries = 1
	}
	editCycles := 1 + retries
	toolCalls := maxInt(int(mult.toolCalls)+retries, retries)

	failRoll := s.unitNoise(scenario.ScenarioID, runIndex, config.RandomSeed, "fail")
	effectiveFailProb := s.FailureInjectionRate
	if effectiveFailProb == 0.0 {
		effectiveFailProb = maxFloat(0.0, (1.0-scenario.BaselinePassRate)*0.15)
	}
	validationPassed := failRoll >= effectiveFailProb
	filesModified := append([]string{}, scenario.TargetFiles...)
	for _, exp := range scenario.ExpectedArtifacts {
		found := false
		for _, fm := range filesModified {
			if fm == exp {
				found = true
				break
			}
		}
		if !found {
			filesModified = append(filesModified, exp)
		}
	}

	verOutput := "1 passed in 0.12s"
	var notes []string
	if !validationPassed {
		verOutput = "AssertionError: test_contract failed"
		notes = append(notes, fmt.Sprintf("Simulated validation failure on %s run %d", scenario.ScenarioID, runIndex))
	}
	trace := ExecutionTrace{
		DurationSeconds:     duration,
		PromptTokens:        promptTokens,
		CompletionTokens:    completionTokens,
		ToolCallsTotal:      toolCalls,
		ToolRetries:         retries,
		EditCycles:          editCycles,
		ValidationPasses:    1,
		FilesModified:       filesModified,
		CommandsExecuted:    append([]string{}, scenario.ValidationCommands...),
		VerificationOutputs: []string{verOutput},
	}
	return trace, validationPassed, FailNone, notes
}

// EvaluationHarness orchestrates multi-run benchmark execution and report assembly.
type EvaluationHarness struct {
	Config    EvalSuiteConfig
	Scenarios []EvalScenario
	Executor  ScenarioExecutor
}

// NewEvaluationHarness constructs an EvaluationHarness with defaults when scenarios or executor are omitted.
func NewEvaluationHarness(config EvalSuiteConfig, scenarios []EvalScenario, executor ScenarioExecutor) (*EvaluationHarness, error) {
	if err := config.Validate(); err != nil {
		return nil, err
	}
	var active []EvalScenario
	if len(scenarios) > 0 {
		active = append(active, scenarios...)
	} else {
		active = FilterScenarios(DefaultScenarios(), config.CategoriesFilter, nil, nil)
	}
	if len(active) == 0 {
		return nil, errors.New("EvaluationHarness requires at least one active scenario")
	}
	if executor == nil {
		sim, _ := NewSimulatedExecutor(0.0)
		executor = sim.Execute
	}
	return &EvaluationHarness{
		Config:    config,
		Scenarios: active,
		Executor:  executor,
	}, nil
}

// Run executes all scenarios for RunsPerScenario iterations and returns an EvalReport.
func (h *EvaluationHarness) Run() (EvalReport, error) {
	var runResults []RunResult
	var scenarioSummaries []map[string]any

	for _, sc := range h.Scenarios {
		var scRuns []RunResult
		for runIdx := 0; runIdx < h.Config.RunsPerScenario; runIdx++ {
			trace, valPassed, explicitFailure, notes := h.Executor(sc, runIdx, h.Config)
			scored := ScoreRun(sc, runIdx, trace, valPassed, explicitFailure, notes)
			scRuns = append(scRuns, scored)
			runResults = append(runResults, scored)
		}
		summary, err := ScoreScenarioRuns(sc, scRuns)
		if err != nil {
			return EvalReport{}, err
		}
		scenarioSummaries = append(scenarioSummaries, summary)
	}

	controls := ValidateControls(h.Config, h.Scenarios, runResults)
	agg, err := ComputeAggregateMetrics(h.Scenarios, runResults, h.Config.RunsPerScenario)
	if err != nil {
		return EvalReport{}, err
	}
	return EvalReport{
		SchemaVersion:      SchemaVersion,
		GeneratedAtUTC:     time.Now().UTC().Format(time.RFC3339),
		Config:             h.Config,
		ControlsValidation: controls,
		AggregateMetrics:   agg,
		ScenarioSummaries:  scenarioSummaries,
		RunResults:         runResults,
	}, nil
}

// GenerateJSONReport serializes an EvalReport to formatted JSON.
func GenerateJSONReport(report EvalReport) (string, error) {
	b, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return "", err
	}
	return string(b) + "\n", nil
}

// GenerateMarkdownScorecard renders an EvalReport as a Markdown scorecard.
func GenerateMarkdownScorecard(report EvalReport) string {
	cfg := report.Config
	agg := report.AggregateMetrics
	ctrl := report.ControlsValidation
	ctrlBadge := "VALID"
	if !ctrl.IsValid {
		ctrlBadge = "VIOLATIONS DETECTED"
	}

	lines := []string{
		fmt.Sprintf("# Harness Evaluation Scorecard — `%s`", cfg.SuiteID),
		"",
		fmt.Sprintf("- **Generated (UTC)**: `%s`", report.GeneratedAtUTC),
		fmt.Sprintf("- **Harness Version**: `%s`", cfg.HarnessVersion),
		fmt.Sprintf("- **Model**: `%s`", cfg.ModelIdentifier),
		fmt.Sprintf("- **Runs / Scenario**: `%d` (seed `%d`, temp `%v`)", cfg.RunsPerScenario, cfg.RandomSeed, cfg.Temperature),
		fmt.Sprintf("- **Controls Audit**: **%s** (%d checks run)", ctrlBadge, ctrl.ChecksRun),
		"",
		"## Aggregate Metrics",
		"",
		"| Metric | Value |",
		"|---|---|",
		fmt.Sprintf("| Total Scenarios | %d |", agg.TotalScenarios),
		fmt.Sprintf("| Total Runs | %d |", agg.TotalRuns),
		fmt.Sprintf("| First-Pass Success Rate | %.1f%% |", agg.FirstPassSuccessRate*100),
		fmt.Sprintf("| Final Success Rate | %.1f%% |", agg.FinalSuccessRate*100),
		fmt.Sprintf("| `pass@1` | %.1f%% |", agg.PassAt1*100),
		fmt.Sprintf("| `pass@k` (k=%d) | %.1f%% |", cfg.RunsPerScenario, agg.PassAtK*100),
		fmt.Sprintf("| Mean Quality Score | %.4f |", agg.MeanQualityScore),
		fmt.Sprintf("| Mean Efficiency Score | %.4f |", agg.MeanEfficiencyScore),
		fmt.Sprintf("| Mean Composite Score | %.4f |", agg.MeanCompositeScore),
		fmt.Sprintf("| Cross-Run Composite Variance | %.4f |", agg.VarianceAcrossRuns),
		fmt.Sprintf("| Median Duration (s) | %.2f |", agg.MedianDurationSeconds),
		fmt.Sprintf("| P95 Duration (s) | %.2f |", agg.P95DurationSeconds),
		fmt.Sprintf("| Mean Tokens / Run | %.0f |", agg.MeanTotalTokens),
		fmt.Sprintf("| Mean Tool Retries / Run | %.2f |", agg.MeanToolRetries),
		fmt.Sprintf("| Mean Edit Cycles / Run | %.2f |", agg.MeanEditCycles),
		"",
		"## Category Pass Rates",
		"",
		"| Category | Pass Rate |",
		"|---|---|",
	}

	var cats []string
	for c := range agg.CategoryPassRates {
		cats = append(cats, c)
	}
	sort.Strings(cats)
	for _, c := range cats {
		lines = append(lines, fmt.Sprintf("| `%s` | %.1f%% |", c, agg.CategoryPassRates[c]*100))
	}

	lines = append(lines,
		"",
		"## Scenario Breakdown",
		"",
		"| ID | Title | Category | Complexity | Pass Rate | Baseline | Delta | Composite | Variance | Mean Duration (s) | Mean Tokens |",
		"|---|---|---|---|---|---|---|---|---|---|---|",
	)
	for _, s := range report.ScenarioSummaries {
		delta, _ := s["delta_vs_baseline"].(float64)
		sign := ""
		if delta >= 0 {
			sign = "+"
		}
		lines = append(lines, fmt.Sprintf(
			"| `%v` | %v | `%v` | %v | %.1f%% | %.1f%% | %s%.1f%% | %.4f | %.4f | %.2f | %.0f |",
			s["scenario_id"],
			s["title"],
			s["category"],
			s["complexity"],
			asFloat(s["final_pass_rate"])*100,
			asFloat(s["baseline_pass_rate"])*100,
			sign, delta*100,
			asFloat(s["mean_composite_score"]),
			asFloat(s["composite_variance"]),
			asFloat(s["mean_duration_seconds"]),
			asFloat(s["mean_total_tokens"]),
		))
	}

	if len(agg.FailureDistribution) > 0 {
		lines = append(lines,
			"",
			"## Failure Taxonomy Distribution",
			"",
			"| Failure Class | Count |",
			"|---|---|",
		)
		var fcs []string
		for fc := range agg.FailureDistribution {
			fcs = append(fcs, fc)
		}
		sort.Strings(fcs)
		for _, fc := range fcs {
			lines = append(lines, fmt.Sprintf("| `%s` | %d |", fc, agg.FailureDistribution[fc]))
		}
	}

	if len(ctrl.Violations) > 0 || len(ctrl.Warnings) > 0 {
		lines = append(lines, "", "## Controls Audit Findings", "")
		for _, v := range ctrl.Violations {
			lines = append(lines, fmt.Sprintf("- **VIOLATION**: %s", v))
		}
		for _, w := range ctrl.Warnings {
			lines = append(lines, fmt.Sprintf("- **WARNING**: %s", w))
		}
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

// WriteReports writes both JSON and Markdown evaluation reports to outputDir.
func WriteReports(report EvalReport, outputDir, prefix string) (string, string, error) {
	if prefix == "" {
		prefix = "eval-report"
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return "", "", err
	}
	jsonPath := filepath.Join(outputDir, prefix+".json")
	mdPath := filepath.Join(outputDir, prefix+".md")
	jsonStr, err := GenerateJSONReport(report)
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(jsonPath, []byte(jsonStr), 0o644); err != nil {
		return "", "", err
	}
	mdStr := GenerateMarkdownScorecard(report)
	if err := os.WriteFile(mdPath, []byte(mdStr), 0o644); err != nil {
		return "", "", err
	}
	return jsonPath, mdPath, nil
}

func asFloat(v any) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return 0.0
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
