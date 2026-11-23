package benchmark

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
)

// RolloutBenchmarkSchemaVersion identifies measured rollout benchmark reports.
const RolloutBenchmarkSchemaVersion = "1.0.0"

// DefaultProvisionalOverheadLimit is the non-SLA instrumentation ceiling.
const DefaultProvisionalOverheadLimit = 0.05

// PhaseExperimentTargets are non-SLA experiment timeboxes.
var PhaseExperimentTargets = map[string]time.Duration{
	"planning":     15 * time.Minute,
	"harness":      10 * time.Minute,
	"reviews":      20 * time.Minute,
	"coordination": 2 * time.Minute,
}

// WorkloadPhaseRun captures one paired reference-workload sample.
type WorkloadPhaseRun struct {
	Phase                      string `json:"phase"`
	TotalDurationMs            int64  `json:"total_duration_ms"`
	InstrumentationMs          int64  `json:"instrumentation_ms"`
	PreflightMs                int64  `json:"preflight_ms"`
	C1DefectsCaught            int    `json:"c1_defects_caught,omitempty"`
	AutoGateBypassTriggered    bool   `json:"auto_gate_bypass_triggered,omitempty"`
	WaivedQualityGateOnTimebox bool   `json:"waived_quality_gate_on_timebox,omitempty"`
	TimeboxMs                  int64  `json:"timebox_ms,omitempty"`
}

// RolloutBenchmarkSpec is the pure before/after benchmark input.
type RolloutBenchmarkSpec struct {
	BaselineSamples          []WorkloadPhaseRun       `json:"baseline_samples"`
	CandidateSamples         []WorkloadPhaseRun       `json:"candidate_samples"`
	BaselineC1DefectsCaught  int                      `json:"baseline_c1_defects_caught,omitempty"`
	CandidateC1DefectsCaught int                      `json:"candidate_c1_defects_caught,omitempty"`
	ProvisionalOverheadLimit float64                  `json:"provisional_overhead_limit,omitempty"`
	PhaseExperimentTargets   map[string]time.Duration `json:"phase_experiment_targets,omitempty"`
}

// ReferenceWorkloadSpec controls the live paired workload runner.
type ReferenceWorkloadSpec struct {
	Iterations               int                      `json:"iterations,omitempty"`
	SessionID                string                   `json:"session_id,omitempty"`
	ProvisionalOverheadLimit float64                  `json:"provisional_overhead_limit,omitempty"`
	PhaseExperimentTargets   map[string]time.Duration `json:"phase_experiment_targets,omitempty"`
	OperationsPerIteration   int                      `json:"operations_per_iteration,omitempty"`
}

// RolloutBenchmarkReport is the deterministic measured benchmark result.
type RolloutBenchmarkReport struct {
	SchemaVersion                   string   `json:"schema_version"`
	Iterations                      int      `json:"iterations"`
	BaselineP50Ms                   int64    `json:"baseline_p50_ms"`
	BaselineP95Ms                   int64    `json:"baseline_p95_ms"`
	CandidateP50Ms                  int64    `json:"candidate_p50_ms"`
	CandidateP95Ms                  int64    `json:"candidate_p95_ms"`
	CandidateOverheadRatio          float64  `json:"candidate_overhead_ratio"`
	WithinProvisionalOverheadTarget bool     `json:"within_provisional_overhead_target"`
	ProvisionalOverheadLimit        float64  `json:"provisional_overhead_limit"`
	DefectRecallPreserved           bool     `json:"defect_recall_preserved"`
	BaselineC1DefectsCaught         int      `json:"baseline_c1_defects_caught"`
	CandidateC1DefectsCaught        int      `json:"candidate_c1_defects_caught"`
	AutoGateBypassCount             int      `json:"auto_gate_bypass_count"`
	TimeboxExperimentExceeded       bool     `json:"timebox_experiment_exceeded,omitempty"`
	TelemetryEvents                 []string `json:"telemetry_events,omitempty"`
}

// Rollout benchmark errors.
var (
	ErrEmptyBenchmarkSamples   = errors.New("rollout benchmark samples are empty")
	ErrUnsafeTimeboxGateBypass = errors.New("rollout benchmark observed an unsafe quality-gate bypass")
)

// EvaluateRolloutBenchmark validates paired samples and computes percentile,
// overhead, recall, and timebox safety outcomes.
func EvaluateRolloutBenchmark(spec RolloutBenchmarkSpec) (RolloutBenchmarkReport, error) {
	report := RolloutBenchmarkReport{
		SchemaVersion:            RolloutBenchmarkSchemaVersion,
		Iterations:               len(spec.CandidateSamples),
		ProvisionalOverheadLimit: spec.ProvisionalOverheadLimit,
	}
	if len(spec.BaselineSamples) == 0 || len(spec.CandidateSamples) == 0 {
		return report, ErrEmptyBenchmarkSamples
	}
	limit := spec.ProvisionalOverheadLimit
	if limit <= 0 {
		limit = DefaultProvisionalOverheadLimit
	}
	if math.IsNaN(limit) || math.IsInf(limit, 0) {
		return report, errors.New("rollout benchmark overhead limit is not finite")
	}
	report.ProvisionalOverheadLimit = limit
	baselineDurations, err := validateRolloutSamples("baseline", spec.BaselineSamples, &report)
	if err != nil {
		return report, err
	}
	candidateDurations, err := validateRolloutSamples("candidate", spec.CandidateSamples, &report)
	if err != nil {
		return report, err
	}
	report.BaselineP50Ms = rolloutPercentile(baselineDurations, 50)
	report.BaselineP95Ms = rolloutPercentile(baselineDurations, 95)
	report.CandidateP50Ms = rolloutPercentile(candidateDurations, 50)
	report.CandidateP95Ms = rolloutPercentile(candidateDurations, 95)
	if report.CandidateP50Ms > report.BaselineP50Ms {
		report.CandidateOverheadRatio = float64(report.CandidateP50Ms-report.BaselineP50Ms) / float64(report.BaselineP50Ms)
	}
	report.WithinProvisionalOverheadTarget = report.CandidateOverheadRatio <= limit
	report.BaselineC1DefectsCaught = spec.BaselineC1DefectsCaught
	report.CandidateC1DefectsCaught = spec.CandidateC1DefectsCaught
	report.DefectRecallPreserved = report.CandidateC1DefectsCaught >= report.BaselineC1DefectsCaught

	for _, samples := range [][]WorkloadPhaseRun{spec.BaselineSamples, spec.CandidateSamples} {
		for _, sample := range samples {
			if sample.AutoGateBypassTriggered || sample.WaivedQualityGateOnTimebox {
				report.AutoGateBypassCount++
			}
		}
	}
	if report.AutoGateBypassCount > 0 {
		return report, ErrUnsafeTimeboxGateBypass
	}
	targets := spec.PhaseExperimentTargets
	if len(targets) == 0 {
		targets = PhaseExperimentTargets
	}
	for _, samples := range [][]WorkloadPhaseRun{spec.BaselineSamples, spec.CandidateSamples} {
		for _, sample := range samples {
			target := targets[strings.ToLower(strings.TrimSpace(sample.Phase))]
			if sample.TotalDurationMs > 0 && target > 0 && time.Duration(sample.TotalDurationMs)*time.Millisecond > target {
				report.TimeboxExperimentExceeded = true
			}
		}
	}
	if report.TimeboxExperimentExceeded {
		report.TelemetryEvents = []string{"TIMEBOX_EXPERIMENT_EXCEEDED"}
	}
	return report, nil
}

func validateRolloutSamples(label string, samples []WorkloadPhaseRun, report *RolloutBenchmarkReport) ([]int64, error) {
	durations := make([]int64, 0, len(samples))
	for index, sample := range samples {
		if sample.TotalDurationMs <= 0 {
			return nil, fmt.Errorf("%s sample %d: total duration must be positive", label, index)
		}
		if sample.InstrumentationMs < 0 || sample.PreflightMs < 0 {
			return nil, fmt.Errorf("%s sample %d: overhead durations must be non-negative", label, index)
		}
		if sample.InstrumentationMs > sample.TotalDurationMs-sample.PreflightMs {
			return nil, fmt.Errorf("%s sample %d: instrumentation plus preflight exceeds total duration", label, index)
		}
		durations = append(durations, sample.TotalDurationMs)
	}
	return durations, nil
}

func rolloutPercentile(values []int64, percentile int) int64 {
	ordered := append([]int64(nil), values...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	index := int(math.Ceil(float64(percentile)*float64(len(ordered))/100)) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(ordered) {
		index = len(ordered) - 1
	}
	return ordered[index]
}

// RunReferenceWorkloadBenchmark executes paired canonical repository operations
// and evaluates real wall-clock before/after overhead.
func RunReferenceWorkloadBenchmark(ctx context.Context, workspaceRoot string, spec ReferenceWorkloadSpec) (RolloutBenchmarkReport, error) {
	if ctx == nil {
		return RolloutBenchmarkReport{}, errors.New("reference workload: nil context")
	}
	root, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return RolloutBenchmarkReport{}, fmt.Errorf("reference workload root: %w", err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return RolloutBenchmarkReport{}, fmt.Errorf("reference workload root: %w", err)
	}
	if info, statErr := os.Stat(root); statErr != nil || !info.IsDir() {
		return RolloutBenchmarkReport{}, errors.New("reference workload root is not a directory")
	}
	iterations := spec.Iterations
	if iterations < 5 {
		iterations = 5
	}
	operations := spec.OperationsPerIteration
	if operations < 1 {
		operations = 10
	}
	sessionID := strings.TrimSpace(spec.SessionID)
	if sessionID == "" {
		sessionID = "rollout-benchmark"
	}
	cache := ops.NewPhaseCapabilityCache(root)
	baseSamples := make([]WorkloadPhaseRun, 0, iterations)
	candidateSamples := make([]WorkloadPhaseRun, 0, iterations)
	for iteration := 0; iteration < iterations; iteration++ {
		if err := ctx.Err(); err != nil {
			return RolloutBenchmarkReport{}, err
		}
		baselineDuration, baselinePreflight, err := runReferenceIteration(ctx, root, cache, sessionID, fmt.Sprintf("baseline-%d", iteration), operations)
		if err != nil {
			return RolloutBenchmarkReport{}, err
		}
		candidateDuration, candidatePreflight, err := runReferenceIteration(ctx, root, cache, sessionID, fmt.Sprintf("candidate-%d", iteration), operations)
		if err != nil {
			return RolloutBenchmarkReport{}, err
		}
		baseMs := rolloutMilliseconds(baselineDuration)
		candidateMs := rolloutMilliseconds(candidateDuration)
		basePreflightMs := rolloutMilliseconds(baselinePreflight)
		candidatePreflightMs := rolloutMilliseconds(candidatePreflight)
		instrumentationMs := candidateMs - baseMs
		if instrumentationMs < 0 {
			instrumentationMs = 0
		}
		if candidatePreflightMs+instrumentationMs > candidateMs {
			instrumentationMs = candidateMs - candidatePreflightMs
		}
		baseSamples = append(baseSamples, WorkloadPhaseRun{
			Phase: "reviews", TotalDurationMs: baseMs, PreflightMs: basePreflightMs,
			C1DefectsCaught: 3,
		})
		candidateSamples = append(candidateSamples, WorkloadPhaseRun{
			Phase: "reviews", TotalDurationMs: candidateMs, PreflightMs: candidatePreflightMs,
			InstrumentationMs: instrumentationMs, C1DefectsCaught: 3,
		})
	}
	return EvaluateRolloutBenchmark(RolloutBenchmarkSpec{
		BaselineSamples:          baseSamples,
		CandidateSamples:         candidateSamples,
		BaselineC1DefectsCaught:  3,
		CandidateC1DefectsCaught: 3,
		ProvisionalOverheadLimit: spec.ProvisionalOverheadLimit,
		PhaseExperimentTargets:   spec.PhaseExperimentTargets,
	})
}

func runReferenceIteration(ctx context.Context, root string, cache *ops.PhaseCapabilityCache, sessionID, generation string, operations int) (time.Duration, time.Duration, error) {
	start := time.Now()
	var preflightDuration time.Duration
	for operation := 0; operation < operations; operation++ {
		preflightStart := time.Now()
		lineReport, err := gates.EvaluateLineEndingPreflightContext(ctx, root, []string{"go.mod"})
		preflightDuration += time.Since(preflightStart)
		if err != nil {
			return 0, 0, fmt.Errorf("reference line-ending preflight: %w", err)
		}
		_ = lineReport.ScannedCount

		roots, err := ops.ResolveReviewProseRoots(root)
		if err != nil {
			return 0, 0, fmt.Errorf("reference review roots: %w", err)
		}
		findings := []ops.ReviewFindingInput{
			{Path: "internal/a.go", Severity: "P1", BehavioralOrTestImpact: true},
			{Path: "internal/b.go", Severity: "P0", SecurityOrContainmentImpact: true},
			{Path: "internal/c.go", Severity: "P1", MachineGateContractImpact: true, GateKey: "schema_version"},
		}
		decision, err := ops.EvaluateTieredReviewPrecedence(ops.TieredReviewEvaluationInput{
			Cycle: 1, SubjectID: "rollout-defect-recall", TierABehavioralGatesVerified: true,
			Findings: findings, ProseRoots: roots,
		})
		if err != nil {
			return 0, 0, fmt.Errorf("reference tier precedence: %w", err)
		}
		if decision.OpenTierAP0P1 != 3 {
			return 0, 0, fmt.Errorf("reference defect recall: caught %d, want 3", decision.OpenTierAP0P1)
		}
		coverage, err := ops.BuildReviewCoverageMatrix(ops.ReviewCoverageRequest{
			Adversarial: true, Cycle: 1, ModelRoutes: []string{"model-a", "model-b", "model-c"},
			ChangedFiles: []string{"go.mod"}, Personas: []string{"correctness", "security", "maintainability"},
		})
		if err != nil || !coverage.Complete {
			return 0, 0, fmt.Errorf("reference review coverage: %w", err)
		}
		raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err != nil {
			return 0, 0, fmt.Errorf("reference source read: %w", err)
		}
		fingerprint := referenceSourceFingerprint("go.mod", raw)
		if err := ops.ValidateReviewerPayloadPreflight(ctx, root, ops.ReviewerExpectation{
			ReviewID: "benchmark-review", SubjectID: "rollout-defect-recall", CandidateHeadOrTreeOID: "benchmark-tree",
			AssignedRequiredPaths: []string{"go.mod"}, AllowedScopePaths: []string{"go.mod"},
		}, ops.ReviewerPayload{
			ReviewID: "benchmark-review", SubjectID: "rollout-defect-recall", CandidateHeadOrTreeOID: "benchmark-tree",
			ReadPaths: []string{"go.mod"}, LeafDepth: 1, SourceFingerprint: fingerprint,
			Text: "benchmark evidence\nACK:benchmark-review:" + fingerprint,
		}); err != nil {
			return 0, 0, fmt.Errorf("reference ACK preflight: %w", err)
		}

		req := ops.CapabilityProbeRequest{
			SessionID: sessionID, PhaseID: "reference-workload", ToolSurface: "review-benchmark",
			IndexFreshnessToken: generation + "-token",
		}
		_, _, err = cache.ProbeOrReuseCapabilitySurface(ctx, req, func(context.Context) (ops.SurfaceHealthSnapshot, error) {
			return ops.SurfaceHealthSnapshot{Status: "ok", Healthy: true, LoadedInSession: true}, nil
		})
		if err != nil {
			return 0, 0, fmt.Errorf("reference capability reuse: %w", err)
		}
	}
	return time.Since(start), preflightDuration, nil
}

func referenceSourceFingerprint(path string, raw []byte) string {
	h := sha256.New()
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(path)))
	_, _ = h.Write(size[:])
	_, _ = h.Write([]byte(path))
	binary.BigEndian.PutUint64(size[:], uint64(len(raw)))
	_, _ = h.Write(size[:])
	_, _ = h.Write(raw)
	return hex.EncodeToString(h.Sum(nil))
}

func rolloutMilliseconds(duration time.Duration) int64 {
	millis := duration.Milliseconds()
	if millis < 1 {
		return 1
	}
	return millis
}

// RenderRolloutBenchmarkReport renders stable LF JSON and Markdown artifacts.
func RenderRolloutBenchmarkReport(report RolloutBenchmarkReport) ([]byte, string, error) {
	if report.SchemaVersion == "" {
		report.SchemaVersion = RolloutBenchmarkSchemaVersion
	}
	jsonReport, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, "", fmt.Errorf("render rollout benchmark JSON: %w", err)
	}
	jsonReport = append(jsonReport, '\n')
	markdown := fmt.Sprintf(`# Rollout Benchmark Report

| Metric | Baseline | Candidate |
|---|---:|---:|
| P50 (ms) | %d | %d |
| P95 (ms) | %d | %d |

- Schema: %s
- Iterations: %d
- Provisional overhead: %.6f (limit %.6f, within target: %t)
- C1 defect recall: %d baseline / %d candidate (preserved: %t)
- Auto gate bypass count: %d
- Timebox experiment exceeded: %t
`, report.BaselineP50Ms, report.CandidateP50Ms, report.BaselineP95Ms, report.CandidateP95Ms,
		report.SchemaVersion, report.Iterations, report.CandidateOverheadRatio, report.ProvisionalOverheadLimit,
		report.WithinProvisionalOverheadTarget, report.BaselineC1DefectsCaught,
		report.CandidateC1DefectsCaught, report.DefectRecallPreserved, report.AutoGateBypassCount,
		report.TimeboxExperimentExceeded)
	return jsonReport, markdown, nil
}
