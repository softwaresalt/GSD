package benchmark

import (
	"context"
	"crypto/rand"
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
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/safefs"
)

// RolloutBenchmarkSchemaVersion identifies measured rollout benchmark reports.
const RolloutBenchmarkSchemaVersion = "1.0.0"

// DefaultProvisionalOverheadLimit is the non-SLA instrumentation ceiling.
const DefaultProvisionalOverheadLimit = 0.05

const rolloutMeaningfulBaselineMs = 50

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
	ErrEmptyBenchmarkSamples    = errors.New("rollout benchmark samples are empty")
	ErrUnsafeTimeboxGateBypass  = errors.New("rollout benchmark observed an unsafe quality-gate bypass")
	ErrDefectRecallNotPreserved = errors.New("rollout benchmark did not preserve the required 3/3 C1 defect recall")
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
	if len(spec.BaselineSamples) != len(spec.CandidateSamples) {
		return report, errors.New("rollout benchmark baseline and candidate sample counts differ")
	}
	baselineDurations, baselineC1, err := validateRolloutSamples("baseline", spec.BaselineSamples, &report)
	if err != nil {
		return report, err
	}
	candidateDurations, candidateC1, err := validateRolloutSamples("candidate", spec.CandidateSamples, &report)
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
	report.WithinProvisionalOverheadTarget = report.BaselineP50Ms >= rolloutMeaningfulBaselineMs &&
		report.CandidateOverheadRatio <= limit
	report.BaselineC1DefectsCaught = baselineC1
	report.CandidateC1DefectsCaught = candidateC1
	report.DefectRecallPreserved = report.BaselineC1DefectsCaught == 3 && report.CandidateC1DefectsCaught == 3
	if !report.DefectRecallPreserved {
		return report, ErrDefectRecallNotPreserved
	}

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

func validateRolloutSamples(label string, samples []WorkloadPhaseRun, report *RolloutBenchmarkReport) ([]int64, int, error) {
	durations := make([]int64, 0, len(samples))
	recall := -1
	for index, sample := range samples {
		if sample.TotalDurationMs <= 0 {
			return nil, 0, fmt.Errorf("%s sample %d: total duration must be positive", label, index)
		}
		if sample.InstrumentationMs < 0 || sample.PreflightMs < 0 {
			return nil, 0, fmt.Errorf("%s sample %d: overhead durations must be non-negative", label, index)
		}
		if sample.InstrumentationMs > sample.TotalDurationMs-sample.PreflightMs {
			return nil, 0, fmt.Errorf("%s sample %d: instrumentation plus preflight exceeds total duration", label, index)
		}
		if sample.C1DefectsCaught < 0 {
			return nil, 0, fmt.Errorf("%s sample %d: C1 defects caught must be non-negative", label, index)
		}
		if recall < 0 {
			recall = sample.C1DefectsCaught
		} else if recall != sample.C1DefectsCaught {
			return nil, 0, fmt.Errorf("%s sample %d: C1 recall varies across repeated workload", label, index)
		}
		durations = append(durations, sample.TotalDurationMs)
	}
	return durations, recall, nil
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
	if operations < 5 {
		operations = 20
	}
	sessionID := strings.TrimSpace(spec.SessionID)
	if sessionID == "" {
		sessionID = "rollout-benchmark"
	}
	baselineCacheRootRel, cleanupBaseline, err := createReferenceBenchmarkRoot(root)
	if err != nil {
		return RolloutBenchmarkReport{}, err
	}
	defer cleanupBaseline()
	candidateCacheRootRel, cleanupCandidate, err := createReferenceBenchmarkRoot(root)
	if err != nil {
		return RolloutBenchmarkReport{}, err
	}
	defer cleanupCandidate()
	baselineCacheRoot := filepath.Join(root, filepath.FromSlash(baselineCacheRootRel))
	candidateCacheRoot := filepath.Join(root, filepath.FromSlash(candidateCacheRootRel))
	baseSamples := make([]WorkloadPhaseRun, 0, iterations)
	candidateSamples := make([]WorkloadPhaseRun, 0, iterations)
	warmBaseline := ops.NewPhaseCapabilityCache(baselineCacheRoot)
	warmCandidate := ops.NewPhaseCapabilityCache(candidateCacheRoot)
	if _, _, _, err := runReferenceIteration(ctx, root, warmBaseline, sessionID+"-warmup-baseline", "warmup-baseline", operations, false); err != nil {
		return RolloutBenchmarkReport{}, err
	}
	if _, _, _, err := runReferenceIteration(ctx, root, warmCandidate, sessionID+"-warmup-candidate", "warmup-candidate", operations, true); err != nil {
		return RolloutBenchmarkReport{}, err
	}
	for iteration := 0; iteration < iterations; iteration++ {
		if err := ctx.Err(); err != nil {
			return RolloutBenchmarkReport{}, err
		}
		baselineCache := ops.NewPhaseCapabilityCache(baselineCacheRoot)
		candidateCache := ops.NewPhaseCapabilityCache(candidateCacheRoot)
		runBaseline := func() (time.Duration, time.Duration, int, error) {
			return runReferenceIteration(ctx, root, baselineCache,
				fmt.Sprintf("%s-baseline-%d", sessionID, iteration),
				fmt.Sprintf("baseline-%d", iteration), operations, false)
		}
		runCandidate := func() (time.Duration, time.Duration, int, error) {
			return runReferenceIteration(ctx, root, candidateCache,
				fmt.Sprintf("%s-candidate-%d", sessionID, iteration),
				fmt.Sprintf("candidate-%d", iteration), operations, true)
		}
		var baselineDuration, candidateDuration, baselinePreflight, candidatePreflight time.Duration
		var baselineCaught, candidateCaught int
		if iteration%2 == 0 {
			baselineDuration, baselinePreflight, baselineCaught, err = runBaseline()
			if err == nil {
				candidateDuration, candidatePreflight, candidateCaught, err = runCandidate()
			}
		} else {
			candidateDuration, candidatePreflight, candidateCaught, err = runCandidate()
			if err == nil {
				baselineDuration, baselinePreflight, baselineCaught, err = runBaseline()
			}
		}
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
			C1DefectsCaught: baselineCaught,
		})
		candidateSamples = append(candidateSamples, WorkloadPhaseRun{
			Phase: "reviews", TotalDurationMs: candidateMs, PreflightMs: candidatePreflightMs,
			InstrumentationMs: instrumentationMs, C1DefectsCaught: candidateCaught,
		})
	}
	return EvaluateRolloutBenchmark(RolloutBenchmarkSpec{
		BaselineSamples:          baseSamples,
		CandidateSamples:         candidateSamples,
		ProvisionalOverheadLimit: spec.ProvisionalOverheadLimit,
		PhaseExperimentTargets:   spec.PhaseExperimentTargets,
	})
}

func runReferenceIteration(ctx context.Context, root string, cache *ops.PhaseCapabilityCache, sessionID, generation string, operations int, reuse bool) (time.Duration, time.Duration, int, error) {
	start := time.Now()
	var preflightDuration time.Duration
	defectsCaught := -1
	candidateOID, err := referenceCandidateOID(ctx, root)
	if err != nil {
		return 0, 0, 0, err
	}
	for operation := 0; operation < operations; operation++ {
		preflightStart := time.Now()
		lineReport, err := gates.EvaluateLineEndingPreflightContext(ctx, root, []string{"go.mod"})
		preflightDuration += time.Since(preflightStart)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("reference line-ending preflight: %w", err)
		}
		_ = lineReport.ScannedCount

		roots, err := review.ResolveReviewProseRoots(root)
		if err != nil {
			return 0, 0, 0, fmt.Errorf("reference review roots: %w", err)
		}
		findings := []review.ReviewFindingInput{
			{Path: "internal/a.go", Severity: "P1", BehavioralOrTestImpact: true},
			{Path: "internal/b.go", Severity: "P0", SecurityOrContainmentImpact: true},
			{Path: "internal/c.go", Severity: "P1", MachineGateContractImpact: true, GateKey: "schema_version"},
		}
		decision, err := review.EvaluateTieredReviewPrecedence(review.TieredReviewEvaluationInput{
			Cycle: 1, SubjectID: "rollout-defect-recall", TierABehavioralGatesVerified: true,
			Findings: findings, ProseRoots: roots,
		})
		if err != nil {
			return 0, 0, 0, fmt.Errorf("reference tier precedence: %w", err)
		}
		if defectsCaught < 0 {
			defectsCaught = decision.OpenTierAP0P1
		} else if defectsCaught != decision.OpenTierAP0P1 {
			return 0, 0, 0, fmt.Errorf("reference defect recall changed from %d to %d", defectsCaught, decision.OpenTierAP0P1)
		}
		coverage, err := review.BuildReviewCoverageMatrix(review.ReviewCoverageRequest{
			Adversarial: true, Cycle: 1,
			CallerAuthorityModelRoutes: []review.ReviewModelRoute{
				{RouteID: "model-a", ModelFamily: "family-a", ModelProvider: "provider-a", ReasoningEffort: "high"},
				{RouteID: "model-b", ModelFamily: "family-b", ModelProvider: "provider-b", ReasoningEffort: "high"},
				{RouteID: "model-c", ModelFamily: "family-c", ModelProvider: "provider-c", ReasoningEffort: "high"},
			},
			ChangedFiles: []string{"go.mod"}, Personas: []string{"correctness", "security", "maintainability"},
		})
		if err != nil || !coverage.Complete {
			return 0, 0, 0, fmt.Errorf("reference review coverage: %w", err)
		}
		raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err != nil {
			return 0, 0, 0, fmt.Errorf("reference source read: %w", err)
		}
		fingerprint := referenceSourceFingerprint("go.mod", raw)
		if err := review.ValidateReviewerPayloadPreflight(ctx, root, review.ReviewerExpectation{
			ReviewID: "benchmark-review", SubjectID: "rollout-defect-recall", CandidateHeadOrTreeOID: candidateOID,
			AssignedRequiredPaths: []string{"go.mod"}, AllowedScopePaths: []string{"go.mod"},
		}, review.ReviewerPayload{
			ReviewID: "benchmark-review", SubjectID: "rollout-defect-recall", CandidateHeadOrTreeOID: candidateOID,
			ReadPaths: []string{"go.mod"}, LeafDepth: 1, SourceFingerprint: fingerprint,
			Text: "benchmark evidence\nACK:benchmark-review:" + fingerprint,
		}); err != nil {
			return 0, 0, 0, fmt.Errorf("reference ACK preflight: %w", err)
		}

		token := generation
		if !reuse {
			token = fmt.Sprintf("%s-op-%d", generation, operation)
		}
		req := ops.CapabilityProbeRequest{
			SessionID: sessionID, PhaseID: "reference-workload", ToolSurface: "review-benchmark",
			IndexFreshnessToken: token,
		}
		_, reused, err := cache.ProbeOrReuseCapabilitySurface(ctx, req, func(context.Context) (ops.SurfaceHealthSnapshot, error) {
			return referenceCapabilityHealth(root)
		})
		if err != nil {
			return 0, 0, 0, fmt.Errorf("reference capability reuse: %w", err)
		}
		if reuse && operation > 0 && !reused {
			return 0, 0, 0, errors.New("reference capability reuse: candidate generation performed a repeated live probe")
		}
		if !reuse && reused {
			return 0, 0, 0, errors.New("reference capability reuse: baseline unexpectedly reused a distinct generation")
		}
	}
	if defectsCaught != 3 {
		return 0, 0, 0, fmt.Errorf("reference C1 defect recall = %d, want 3", defectsCaught)
	}
	return time.Since(start), preflightDuration, defectsCaught, nil
}

func referenceCandidateOID(ctx context.Context, root string) (string, error) {
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "--no-replace-objects", "rev-parse", "--verify", "HEAD^{commit}"},
		Dir:            root,
		Env:            []string{"GIT_OPTIONAL_LOCKS=0"},
		MaxOutputBytes: 4096,
		WorkspaceRoot:  root,
	})
	if err != nil {
		return "", fmt.Errorf("reference candidate OID: %w", err)
	}
	oid := strings.TrimSpace(string(result.Stdout))
	if result.ExitCode != 0 || len(oid) != 40 {
		return "", fmt.Errorf("reference candidate OID: git exited %d: %s", result.ExitCode, strings.TrimSpace(string(result.Stderr)))
	}
	return oid, nil
}

func createReferenceBenchmarkRoot(root string) (string, func(), error) {
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", func() {}, fmt.Errorf("reference workload cache nonce: %w", err)
	}
	relative := ".gsd/runtime/tmp/rollout-" + hex.EncodeToString(nonce[:])
	contained, err := safefs.ResolveContainedPath(root, filepath.FromSlash(relative))
	if err != nil {
		return "", func() {}, fmt.Errorf("reference workload cache containment: %w", err)
	}
	if info, statErr := os.Lstat(contained); statErr == nil || !errors.Is(statErr, os.ErrNotExist) {
		if statErr != nil {
			return "", func() {}, fmt.Errorf("reference workload cache path: %w", statErr)
		}
		return "", func() {}, fmt.Errorf("reference workload cache path already exists as %s", info.Mode().Type())
	}
	if err := os.MkdirAll(contained, 0o700); err != nil {
		return "", func() {}, fmt.Errorf("reference workload cache root: %w", err)
	}
	postCreate, err := safefs.ResolveContainedPath(root, filepath.FromSlash(relative))
	if err != nil {
		return "", func() {}, fmt.Errorf("reference workload cache changed after creation: %w", err)
	}
	if filepath.Clean(postCreate) != filepath.Clean(contained) {
		return "", func() {}, errors.New("reference workload cache changed after creation")
	}
	return relative, func() {
		current, err := safefs.ResolveContainedPath(root, relative)
		if err == nil && filepath.Clean(current) == filepath.Clean(contained) {
			_ = os.RemoveAll(current)
		}
	}, nil
}

func referenceCapabilityHealth(root string) (ops.SurfaceHealthSnapshot, error) {
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return ops.SurfaceHealthSnapshot{}, fmt.Errorf("reference capability source: %w", err)
	}
	sum := sha256.Sum256(raw)
	return ops.SurfaceHealthSnapshot{
		Status:          "ok",
		LoadedInSession: true,
		Healthy:         true,
		Metadata:        map[string]any{"go_mod_sha256": hex.EncodeToString(sum[:])},
	}, nil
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
