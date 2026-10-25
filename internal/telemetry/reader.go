package telemetry

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// MalformedRecord holds diagnostic details for a JSONL line or SQLite row that failed validation.
type MalformedRecord struct {
	Source     string `json:"source"`
	LineNumber int    `json:"line_number"`
	Error      string `json:"error"`
	RawPreview string `json:"raw_preview"`
}

// TelemetryBatch is a loaded batch of validated telemetry epochs along with ingestion diagnostics.
type TelemetryBatch struct {
	Epochs           []TaskTelemetryEpoch
	MalformedRecords []MalformedRecord
	SourcePaths      []string
}

// TotalLoaded returns len(Epochs).
func (b TelemetryBatch) TotalLoaded() int { return len(b.Epochs) }

// TotalMalformed returns len(MalformedRecords).
func (b TelemetryBatch) TotalMalformed() int { return len(b.MalformedRecords) }

// LoadJSONLFile loads telemetry epochs from a single JSONL file.
func LoadJSONLFile(path string, strict bool) (TelemetryBatch, error) {
	abs, _ := filepath.Abs(path)
	raw, err := os.ReadFile(abs)
	if err != nil {
		return TelemetryBatch{SourcePaths: []string{abs}}, nil
	}
	var epochs []TaskTelemetryEpoch
	var malformed []MalformedRecord
	for lineNo, rawLine := range strings.Split(string(raw), "\n") {
		stripped := strings.TrimSpace(rawLine)
		if stripped == "" {
			continue
		}
		ep, err := EpochFromJSON(stripped)
		if err != nil {
			if strict {
				return TelemetryBatch{}, err
			}
			preview := stripped
			if len(preview) > 200 {
				preview = preview[:200]
			}
			malformed = append(malformed, MalformedRecord{
				Source:     abs,
				LineNumber: lineNo + 1,
				Error:      err.Error(),
				RawPreview: preview,
			})
			continue
		}
		epochs = append(epochs, ep)
	}
	return TelemetryBatch{
		Epochs:           epochs,
		MalformedRecords: malformed,
		SourcePaths:      []string{abs},
	}, nil
}

// LoadJSONLDirectory loads telemetry epochs across all .jsonl files in a directory.
func LoadJSONLDirectory(directory string, strict bool) (TelemetryBatch, error) {
	abs, _ := filepath.Abs(directory)
	entries, err := os.ReadDir(abs)
	if err != nil {
		return TelemetryBatch{}, nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".jsonl") {
			names = append(names, filepath.Join(abs, e.Name()))
		}
	}
	sort.Strings(names)

	var allEpochs []TaskTelemetryEpoch
	var allMalformed []MalformedRecord
	var sources []string
	for _, fp := range names {
		b, err := LoadJSONLFile(fp, strict)
		if err != nil {
			return TelemetryBatch{}, err
		}
		allEpochs = append(allEpochs, b.Epochs...)
		allMalformed = append(allMalformed, b.MalformedRecords...)
		sources = append(sources, b.SourcePaths...)
	}
	return TelemetryBatch{
		Epochs:           allEpochs,
		MalformedRecords: allMalformed,
		SourcePaths:      sources,
	}, nil
}

// LoadFromSQLite loads telemetry epochs from a SQLite database file.
func LoadFromSQLite(dbPath string, strict bool, limit int) (TelemetryBatch, error) {
	abs, _ := filepath.Abs(dbPath)
	if _, err := os.Stat(abs); err != nil {
		return TelemetryBatch{SourcePaths: []string{abs}}, nil
	}
	if limit <= 0 {
		limit = 10000
	}
	db, err := sql.Open("sqlite", abs)
	if err != nil {
		return TelemetryBatch{SourcePaths: []string{abs}}, nil
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query("SELECT rowid, payload_json FROM telemetry_epochs ORDER BY started_at ASC LIMIT ?", limit)
	if err != nil {
		return TelemetryBatch{SourcePaths: []string{abs}}, nil
	}
	defer func() { _ = rows.Close() }()

	var epochs []TaskTelemetryEpoch
	var malformed []MalformedRecord
	for rows.Next() {
		var rowID int
		var payload string
		if err := rows.Scan(&rowID, &payload); err != nil {
			continue
		}
		ep, err := EpochFromJSON(payload)
		if err != nil {
			if strict {
				return TelemetryBatch{}, err
			}
			preview := payload
			if len(preview) > 200 {
				preview = preview[:200]
			}
			malformed = append(malformed, MalformedRecord{
				Source:     abs,
				LineNumber: rowID,
				Error:      err.Error(),
				RawPreview: preview,
			})
			continue
		}
		epochs = append(epochs, ep)
	}
	return TelemetryBatch{
		Epochs:           epochs,
		MalformedRecords: malformed,
		SourcePaths:      []string{abs},
	}, nil
}

// EpochFilter specifies filter criteria for FilterEpochs.
type EpochFilter struct {
	TaskType            string
	Subagent            string
	PrimaryStage        string
	TerminalDisposition string
	ModelID             string
	PersonaTier         string
	EstimatedSize       string
	ShipmentID          string
	StartedAfter        string
	StartedBefore       string
}

// FilterEpochs filters an in-memory sequence of TaskTelemetryEpoch records.
func FilterEpochs(epochs []TaskTelemetryEpoch, f EpochFilter) []TaskTelemetryEpoch {
	var result []TaskTelemetryEpoch
	for _, ep := range epochs {
		if f.TaskType != "" && ep.TaskType != f.TaskType {
			continue
		}
		if f.Subagent != "" && ep.Subagent != f.Subagent {
			continue
		}
		if f.PrimaryStage != "" && ep.PrimaryStage != f.PrimaryStage {
			continue
		}
		if f.TerminalDisposition != "" && ep.TerminalDisposition != f.TerminalDisposition {
			continue
		}
		if f.EstimatedSize != "" && ep.BacklogSizing.EstimatedSize != f.EstimatedSize {
			continue
		}
		if f.ShipmentID != "" && ep.ShipmentID != f.ShipmentID {
			continue
		}
		if f.StartedAfter != "" && ep.StartedAt < f.StartedAfter {
			continue
		}
		if f.StartedBefore != "" && ep.StartedAt > f.StartedBefore {
			continue
		}
		if f.ModelID != "" {
			matched := false
			for _, m := range ep.ModelAttributions {
				if m.ModelID == f.ModelID {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if f.PersonaTier != "" {
			matched := false
			for _, m := range ep.ModelAttributions {
				if m.PersonaTier == f.PersonaTier {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		result = append(result, ep)
	}
	return result
}

func percentileSorted(sortedVals []float64, pct float64) float64 {
	if len(sortedVals) == 0 {
		return 0.0
	}
	if len(sortedVals) == 1 {
		return math.Round(sortedVals[0]*100) / 100
	}
	rank := (pct / 100.0) * float64(len(sortedVals)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return math.Round(sortedVals[lo]*100) / 100
	}
	frac := rank - float64(lo)
	return math.Round((sortedVals[lo]+frac*(sortedVals[hi]-sortedVals[lo]))*100) / 100
}

func roundN(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}

// SummaryMetrics holds descriptive statistics for a group of telemetry epochs.
type SummaryMetrics struct {
	EpochCount              int      `json:"epoch_count"`
	PositiveDispositionRate float64  `json:"positive_disposition_rate"`
	FirstPassSuccessRate    float64  `json:"first_pass_success_rate"`
	MeanSuccessSignal       float64  `json:"mean_success_signal"`
	MeanDurationMs          float64  `json:"mean_duration_ms"`
	MedianDurationMs        float64  `json:"median_duration_ms"`
	P90DurationMs           float64  `json:"p90_duration_ms"`
	TotalToolCalls          int      `json:"total_tool_calls"`
	FailedToolCalls         int      `json:"failed_tool_calls"`
	RetriedToolCalls        int      `json:"retried_tool_calls"`
	ToolFailureRate         float64  `json:"tool_failure_rate"`
	TotalGateChecks         int      `json:"total_gate_checks"`
	GateFirstPassRate       float64  `json:"gate_first_pass_rate"`
	CircuitBreakerTrips     int      `json:"circuit_breaker_trips"`
	MeanReviewRounds        float64  `json:"mean_review_rounds"`
	TotalTierEscalations    int      `json:"total_tier_escalations"`
	TokenAvailableCount     int      `json:"token_available_count"`
	MeanTotalTokens         *float64 `json:"mean_total_tokens"`
	TotalDiffLinesAdded     int      `json:"total_diff_lines_added"`
	TotalDiffLinesRemoved   int      `json:"total_diff_lines_removed"`
}

// ToMap serializes SummaryMetrics to a map.
func (s SummaryMetrics) ToMap() map[string]any {
	var mtt any
	if s.MeanTotalTokens != nil {
		mtt = *s.MeanTotalTokens
	}
	return map[string]any{
		"epoch_count":               s.EpochCount,
		"positive_disposition_rate": s.PositiveDispositionRate,
		"first_pass_success_rate":   s.FirstPassSuccessRate,
		"mean_success_signal":       s.MeanSuccessSignal,
		"mean_duration_ms":          s.MeanDurationMs,
		"median_duration_ms":        s.MedianDurationMs,
		"p90_duration_ms":           s.P90DurationMs,
		"total_tool_calls":          s.TotalToolCalls,
		"failed_tool_calls":         s.FailedToolCalls,
		"retried_tool_calls":        s.RetriedToolCalls,
		"tool_failure_rate":         s.ToolFailureRate,
		"total_gate_checks":         s.TotalGateChecks,
		"gate_first_pass_rate":      s.GateFirstPassRate,
		"circuit_breaker_trips":     s.CircuitBreakerTrips,
		"mean_review_rounds":        s.MeanReviewRounds,
		"total_tier_escalations":    s.TotalTierEscalations,
		"token_available_count":     s.TokenAvailableCount,
		"mean_total_tokens":         mtt,
		"total_diff_lines_added":    s.TotalDiffLinesAdded,
		"total_diff_lines_removed":  s.TotalDiffLinesRemoved,
	}
}

// ComputeSummaryMetrics computes SummaryMetrics over a sequence of epochs.
func ComputeSummaryMetrics(epochs []TaskTelemetryEpoch) SummaryMetrics {
	n := len(epochs)
	if n == 0 {
		return SummaryMetrics{}
	}
	posCount := 0
	fpCount := 0
	var sigSum, durSum float64
	durations := make([]float64, n)
	totalTools := 0
	failedTools := 0
	retriedTools := 0
	var allGates []GateCheckTrace
	cbTrips := 0
	reviewRoundsTotal := 0
	tierEscalations := 0
	var tokenTotals []int
	diffAdded := 0
	diffRemoved := 0

	for i, ep := range epochs {
		if PositiveDispositions[ep.TerminalDisposition] {
			posCount++
		}
		if ep.FirstPassSuccess {
			fpCount++
		}
		sigSum += ep.SuccessSignal
		durSum += ep.DurationMs
		durations[i] = ep.DurationMs
		totalTools += ep.ToolCalls.TotalCalls
		failedTools += ep.ToolCalls.FailedCalls
		retriedTools += ep.ToolCalls.RetriedCalls
		for _, g := range ep.GateChecks {
			allGates = append(allGates, g)
			if g.CircuitBreakerTripped {
				cbTrips++
			}
		}
		reviewRoundsTotal += ep.ReviewStats.PlanReviewRounds + ep.ReviewStats.CodeReviewRounds + ep.ReviewStats.CopilotReviewRounds
		tierEscalations += ep.ReviewStats.TierEscalations
		if ep.TokenUsage.EvidenceClass != "unavailable" && ep.TokenUsage.TotalTokens != nil {
			tokenTotals = append(tokenTotals, *ep.TokenUsage.TotalTokens)
		}
		diffAdded += ep.DiffLinesAdded
		diffRemoved += ep.DiffLinesRemoved
	}
	sort.Float64s(durations)

	toolFailRate := 0.0
	if totalTools > 0 {
		toolFailRate = roundN(float64(failedTools)/float64(totalTools), 4)
	}
	gateFPRate := 1.0
	if len(allGates) > 0 {
		gPass := 0
		for _, g := range allGates {
			if g.Passed && g.Attempts == 1 {
				gPass++
			}
		}
		gateFPRate = roundN(float64(gPass)/float64(len(allGates)), 4)
	}
	var meanTokens *float64
	if len(tokenTotals) > 0 {
		tSum := 0
		for _, v := range tokenTotals {
			tSum += v
		}
		mt := roundN(float64(tSum)/float64(len(tokenTotals)), 1)
		meanTokens = &mt
	}

	return SummaryMetrics{
		EpochCount:              n,
		PositiveDispositionRate: roundN(float64(posCount)/float64(n), 4),
		FirstPassSuccessRate:    roundN(float64(fpCount)/float64(n), 4),
		MeanSuccessSignal:       roundN(sigSum/float64(n), 4),
		MeanDurationMs:          roundN(durSum/float64(n), 2),
		MedianDurationMs:        percentileSorted(durations, 50),
		P90DurationMs:           percentileSorted(durations, 90),
		TotalToolCalls:          totalTools,
		FailedToolCalls:         failedTools,
		RetriedToolCalls:        retriedTools,
		ToolFailureRate:         toolFailRate,
		TotalGateChecks:         len(allGates),
		GateFirstPassRate:       gateFPRate,
		CircuitBreakerTrips:     cbTrips,
		MeanReviewRounds:        roundN(float64(reviewRoundsTotal)/float64(n), 2),
		TotalTierEscalations:    tierEscalations,
		TokenAvailableCount:     len(tokenTotals),
		MeanTotalTokens:         meanTokens,
		TotalDiffLinesAdded:     diffAdded,
		TotalDiffLinesRemoved:   diffRemoved,
	}
}

func groupMetrics(groups map[string][]TaskTelemetryEpoch) map[string]map[string]any {
	keys := make([]string, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]map[string]any, len(keys))
	for _, k := range keys {
		out[k] = ComputeSummaryMetrics(groups[k]).ToMap()
	}
	return out
}

// AggregateByModel groups epochs by model_id (or "unattributed").
func AggregateByModel(epochs []TaskTelemetryEpoch) map[string]map[string]any {
	groups := make(map[string][]TaskTelemetryEpoch)
	for _, ep := range epochs {
		if len(ep.ModelAttributions) == 0 {
			groups["unattributed"] = append(groups["unattributed"], ep)
			continue
		}
		seen := make(map[string]bool)
		for _, attr := range ep.ModelAttributions {
			if !seen[attr.ModelID] {
				seen[attr.ModelID] = true
				groups[attr.ModelID] = append(groups[attr.ModelID], ep)
			}
		}
	}
	return groupMetrics(groups)
}

// AggregateByStage groups epochs by primary_stage.
func AggregateByStage(epochs []TaskTelemetryEpoch) map[string]map[string]any {
	groups := make(map[string][]TaskTelemetryEpoch)
	for _, ep := range epochs {
		groups[ep.PrimaryStage] = append(groups[ep.PrimaryStage], ep)
	}
	return groupMetrics(groups)
}

// AggregateByTaskType groups epochs by task_type.
func AggregateByTaskType(epochs []TaskTelemetryEpoch) map[string]map[string]any {
	groups := make(map[string][]TaskTelemetryEpoch)
	for _, ep := range epochs {
		groups[ep.TaskType] = append(groups[ep.TaskType], ep)
	}
	return groupMetrics(groups)
}

// AggregateBySize groups epochs by estimated T-shirt size (or "unestimated").
func AggregateBySize(epochs []TaskTelemetryEpoch) map[string]map[string]any {
	groups := make(map[string][]TaskTelemetryEpoch)
	for _, ep := range epochs {
		sz := ep.BacklogSizing.EstimatedSize
		if sz == "" {
			sz = "unestimated"
		}
		groups[sz] = append(groups[sz], ep)
	}
	return groupMetrics(groups)
}

// AggregateByDisposition counts epochs per terminal_disposition.
func AggregateByDisposition(epochs []TaskTelemetryEpoch) map[string]int {
	counts := make(map[string]int)
	for _, ep := range epochs {
		counts[ep.TerminalDisposition]++
	}
	return counts
}

// AnalyzeGateYield computes per-gate pass rates, mean attempts, circuit-breaker trip counts, and top violation codes.
func AnalyzeGateYield(epochs []TaskTelemetryEpoch) map[string]map[string]any {
	byGate := make(map[string][]GateCheckTrace)
	for _, ep := range epochs {
		for _, g := range ep.GateChecks {
			byGate[g.GateName] = append(byGate[g.GateName], g)
		}
	}
	var names []string
	for k := range byGate {
		names = append(names, k)
	}
	sort.Strings(names)

	result := make(map[string]map[string]any, len(names))
	for _, name := range names {
		traces := byGate[name]
		total := len(traces)
		passed := 0
		firstPass := 0
		attemptsSum := 0
		var durSum float64
		cbCount := 0
		violations := make(map[string]int)
		for _, t := range traces {
			if t.Passed {
				passed++
				if t.Attempts == 1 {
					firstPass++
				}
			}
			attemptsSum += t.Attempts
			durSum += t.DurationMs
			if t.CircuitBreakerTripped {
				cbCount++
			}
			for _, code := range t.ViolationCodes {
				violations[code]++
			}
		}
		result[name] = map[string]any{
			"invocations":           total,
			"pass_rate":             roundN(float64(passed)/float64(total), 4),
			"first_pass_rate":       roundN(float64(firstPass)/float64(total), 4),
			"mean_attempts":         roundN(float64(attemptsSum)/float64(total), 2),
			"mean_duration_ms":      roundN(durSum/float64(total), 2),
			"circuit_breaker_trips": cbCount,
			"violation_counts":      violations,
		}
	}
	return result
}

// AnalyzeReviewEfficiency computes review round distributions, persona invocation frequency, and finding resolution rates.
func AnalyzeReviewEfficiency(epochs []TaskTelemetryEpoch) map[string]any {
	if len(epochs) == 0 {
		return map[string]any{
			"epochs_with_reviews":     0,
			"mean_plan_review_rounds": 0.0,
			"mean_code_review_rounds": 0.0,
			"mean_copilot_rounds":     0.0,
			"total_blocking_findings": 0,
			"total_advisory_findings": 0,
			"total_findings_resolved": 0,
			"resolution_rate":         1.0,
			"total_tier_escalations":  0,
			"persona_frequency":       map[string]int{},
		}
	}
	n := len(epochs)
	withReviews := 0
	planSum := 0
	codeSum := 0
	copilotSum := 0
	blockingTotal := 0
	advisoryTotal := 0
	resolvedTotal := 0
	escalationsTotal := 0
	personaFreq := make(map[string]int)

	for _, ep := range epochs {
		r := ep.ReviewStats
		if r.PlanReviewRounds+r.CodeReviewRounds+r.CopilotReviewRounds > 0 {
			withReviews++
		}
		planSum += r.PlanReviewRounds
		codeSum += r.CodeReviewRounds
		copilotSum += r.CopilotReviewRounds
		blockingTotal += r.BlockingFindingsTotal
		advisoryTotal += r.AdvisoryFindingsTotal
		resolvedTotal += r.FindingsResolved
		escalationsTotal += r.TierEscalations
		for _, p := range r.PersonasInvoked {
			personaFreq[p]++
		}
	}
	totalFindings := blockingTotal + advisoryTotal
	resRate := 1.0
	if totalFindings > 0 {
		resRate = math.Min(1.0, roundN(float64(resolvedTotal)/float64(totalFindings), 4))
	}
	return map[string]any{
		"epochs_with_reviews":     withReviews,
		"mean_plan_review_rounds": roundN(float64(planSum)/float64(n), 2),
		"mean_code_review_rounds": roundN(float64(codeSum)/float64(n), 2),
		"mean_copilot_rounds":     roundN(float64(copilotSum)/float64(n), 2),
		"total_blocking_findings": blockingTotal,
		"total_advisory_findings": advisoryTotal,
		"total_findings_resolved": resolvedTotal,
		"resolution_rate":         resRate,
		"total_tier_escalations":  escalationsTotal,
		"persona_frequency":       personaFreq,
	}
}

// AnalyzeToolUsage aggregates tool call volumes by category and outcome across all epochs.
func AnalyzeToolUsage(epochs []TaskTelemetryEpoch) map[string]any {
	byCategory := make(map[string]int)
	byOutcome := make(map[string]int)
	totalCalls := 0
	failedCalls := 0
	retriedCalls := 0

	for _, ep := range epochs {
		tc := ep.ToolCalls
		totalCalls += tc.TotalCalls
		failedCalls += tc.FailedCalls
		retriedCalls += tc.RetriedCalls
		for cat, count := range tc.CallsByCategory {
			byCategory[cat] += count
		}
		for out, count := range tc.CallsByOutcome {
			byOutcome[out] += count
		}
	}
	failRate := 0.0
	retryRate := 0.0
	if totalCalls > 0 {
		failRate = roundN(float64(failedCalls)/float64(totalCalls), 4)
		retryRate = roundN(float64(retriedCalls)/float64(totalCalls), 4)
	}
	return map[string]any{
		"total_calls":       totalCalls,
		"failed_calls":      failedCalls,
		"retried_calls":     retriedCalls,
		"failure_rate":      failRate,
		"retry_rate":        retryRate,
		"calls_by_category": byCategory,
		"calls_by_outcome":  byOutcome,
	}
}

// AnalyzeLatencyOutliers returns the top-N longest-running epochs for latency bottleneck inspection.
func AnalyzeLatencyOutliers(epochs []TaskTelemetryEpoch, topN int) []map[string]any {
	if topN <= 0 {
		topN = 5
	}
	sorted := make([]TaskTelemetryEpoch, len(epochs))
	copy(sorted, epochs)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].DurationMs > sorted[j].DurationMs
	})
	if len(sorted) > topN {
		sorted = sorted[:topN]
	}
	out := make([]map[string]any, len(sorted))
	for i, ep := range sorted {
		var sz any
		if ep.BacklogSizing.EstimatedSize != "" {
			sz = ep.BacklogSizing.EstimatedSize
		}
		out[i] = map[string]any{
			"epoch_id":             ep.EpochID,
			"task_id":              ep.TaskID,
			"task_type":            ep.TaskType,
			"primary_stage":        ep.PrimaryStage,
			"subagent":             ep.Subagent,
			"duration_ms":          ep.DurationMs,
			"terminal_disposition": ep.TerminalDisposition,
			"estimated_size":       sz,
			"success_signal":       ep.SuccessSignal,
		}
	}
	return out
}

// BuildFullSummary builds a complete, JSON-serializable summary dictionary across all dimensions.
func BuildFullSummary(epochs []TaskTelemetryEpoch) map[string]any {
	return map[string]any{
		"schema_version":    SchemaVersion,
		"overall":           ComputeSummaryMetrics(epochs).ToMap(),
		"by_model":          AggregateByModel(epochs),
		"by_stage":          AggregateByStage(epochs),
		"by_task_type":      AggregateByTaskType(epochs),
		"by_size":           AggregateBySize(epochs),
		"by_disposition":    AggregateByDisposition(epochs),
		"gate_yield":        AnalyzeGateYield(epochs),
		"review_efficiency": AnalyzeReviewEfficiency(epochs),
		"tool_usage":        AnalyzeToolUsage(epochs),
		"latency_outliers":  AnalyzeLatencyOutliers(epochs, 5),
	}
}

// GapFinding is a single telemetry gap or data-quality finding.
type GapFinding struct {
	GapID            string  `json:"gap_id"`
	Dimension        string  `json:"dimension"`
	Severity         string  `json:"severity"` // "high", "medium", "low"
	CoverageRatio    float64 `json:"coverage_ratio"`
	AffectedEpochs   int     `json:"affected_epochs"`
	TotalEpochs      int     `json:"total_epochs"`
	Summary          string  `json:"summary"`
	Remediation      string  `json:"remediation"`
	FollowUpArtifact string  `json:"follow_up_artifact"`
}

// ToMap serializes GapFinding to a map.
func (g GapFinding) ToMap() map[string]any {
	return map[string]any{
		"gap_id":             g.GapID,
		"dimension":          g.Dimension,
		"severity":           g.Severity,
		"coverage_ratio":     g.CoverageRatio,
		"affected_epochs":    g.AffectedEpochs,
		"total_epochs":       g.TotalEpochs,
		"summary":            g.Summary,
		"remediation":        g.Remediation,
		"follow_up_artifact": g.FollowUpArtifact,
	}
}

// GapAnalysisReport is a complete telemetry gap analysis report.
type GapAnalysisReport struct {
	TotalEpochs         int
	OverallCompleteness float64
	DimensionCoverage   map[string]float64
	Findings            []GapFinding
	MalformedCount      int
}

// ToMap serializes GapAnalysisReport to a map.
func (r GapAnalysisReport) ToMap() map[string]any {
	findings := make([]map[string]any, len(r.Findings))
	for i, f := range r.Findings {
		findings[i] = f.ToMap()
	}
	return map[string]any{
		"total_epochs":         r.TotalEpochs,
		"overall_completeness": r.OverallCompleteness,
		"dimension_coverage":   r.DimensionCoverage,
		"malformed_count":      r.MalformedCount,
		"findings":             findings,
	}
}

// AnalyzeTelemetryGaps inspects a batch of epochs and malformed record count to identify coverage gaps.
func AnalyzeTelemetryGaps(epochs []TaskTelemetryEpoch, malformedCount int) GapAnalysisReport {
	n := len(epochs)
	var findings []GapFinding
	if malformedCount > 0 {
		sev := "medium"
		if malformedCount > 5 {
			sev = "high"
		}
		findings = append(findings, GapFinding{
			GapID:            "GAP-00",
			Dimension:        "schema_validity",
			Severity:         sev,
			CoverageRatio:    roundN(float64(n)/float64(max(1, n+malformedCount)), 4),
			AffectedEpochs:   malformedCount,
			TotalEpochs:      n + malformedCount,
			Summary:          fmt.Sprintf("%d malformed telemetry record(s) failed v1.1.0 schema validation.", malformedCount),
			Remediation:      "Validate records via TaskTelemetryEpoch.from_dict() before writing to JSONL/SQLite sinks.",
			FollowUpArtifact: "schemas/task-telemetry-epoch.schema.json",
		})
	}

	if n == 0 {
		findings = append(findings, GapFinding{
			GapID:            "GAP-EMPTY",
			Dimension:        "corpus_size",
			Severity:         "high",
			CoverageRatio:    0.0,
			AffectedEpochs:   0,
			TotalEpochs:      0,
			Summary:          "No valid telemetry epochs available for analysis.",
			Remediation:      "Enable telemetry in .gsd/workspace-profile.yaml or set GSD_TELEMETRY_ENABLED=1 and run `gsd telemetry begin/record`.",
			FollowUpArtifact: "internal/telemetry/sink.py",
		})
		return GapAnalysisReport{
			TotalEpochs:         0,
			OverallCompleteness: 0.0,
			DimensionCoverage:   map[string]float64{},
			Findings:            findings,
			MalformedCount:      malformedCount,
		}
	}

	tokenPopulated := 0
	modelPopulated := 0
	stageTimingPopulated := 0
	sizingPopulated := 0
	preContextPopulated := 0
	toolCallsPopulated := 0
	gateTracesPopulated := 0
	buildLikeTotal := 0

	for _, ep := range epochs {
		if ep.TokenUsage.EvidenceClass != "unavailable" && ep.TokenUsage.TotalTokens != nil {
			tokenPopulated++
		}
		hasModel := false
		for _, m := range ep.ModelAttributions {
			if m.ModelID != "" && m.ModelID != "unknown" {
				hasModel = true
				break
			}
		}
		if hasModel {
			modelPopulated++
		}
		if len(ep.StageTimings) > 0 {
			stageTimingPopulated++
		}
		if ep.BacklogSizing.EstimatedSize != "" || ep.BacklogSizing.EstimatedPoints != nil {
			sizingPopulated++
		}
		if ep.PreExecutionContext != nil {
			preContextPopulated++
		}
		if ep.ToolCalls.TotalCalls > 0 {
			toolCallsPopulated++
		}
		if ep.PrimaryStage == "build" || ep.PrimaryStage == "review" || ep.PrimaryStage == "pr-lifecycle" || ep.PrimaryStage == "shipment-reconcile" {
			buildLikeTotal++
			if len(ep.GateChecks) > 0 {
				gateTracesPopulated++
			}
		}
	}

	gateCov := 1.0
	if buildLikeTotal > 0 {
		gateCov = roundN(float64(gateTracesPopulated)/float64(buildLikeTotal), 4)
	}
	dimCov := map[string]float64{
		"token_usage":           roundN(float64(tokenPopulated)/float64(n), 4),
		"model_attribution":     roundN(float64(modelPopulated)/float64(n), 4),
		"stage_timings":         roundN(float64(stageTimingPopulated)/float64(n), 4),
		"backlog_sizing":        roundN(float64(sizingPopulated)/float64(n), 4),
		"pre_execution_context": roundN(float64(preContextPopulated)/float64(n), 4),
		"tool_calls":            roundN(float64(toolCallsPopulated)/float64(n), 4),
		"gate_traces":           gateCov,
	}

	if dimCov["token_usage"] < 0.80 {
		sev := "low"
		if dimCov["token_usage"] < 0.30 {
			sev = "medium"
		}
		findings = append(findings, GapFinding{
			GapID:            "GAP-01",
			Dimension:        "token_usage",
			Severity:         sev,
			CoverageRatio:    dimCov["token_usage"],
			AffectedEpochs:   n - tokenPopulated,
			TotalEpochs:      n,
			Summary:          fmt.Sprintf("%d/%d epochs have unavailable token usage counters (host runtime does not expose token counts directly to CLI tools).", n-tokenPopulated, n),
			Remediation:      "Provide approximate token estimation from prompt/diff character counts or ingest host session logs when available.",
			FollowUpArtifact: "internal/telemetry/epoch.py",
		})
	}
	if dimCov["model_attribution"] < 0.90 {
		sev := "medium"
		if dimCov["model_attribution"] < 0.50 {
			sev = "high"
		}
		findings = append(findings, GapFinding{
			GapID:            "GAP-02",
			Dimension:        "model_attribution",
			Severity:         sev,
			CoverageRatio:    dimCov["model_attribution"],
			AffectedEpochs:   n - modelPopulated,
			TotalEpochs:      n,
			Summary:          fmt.Sprintf("%d/%d epochs lack explicit model_id attribution.", n-modelPopulated, n),
			Remediation:      "Pass --model-id and --persona-tier when invoking `gsd telemetry record` from _Stage, _Ship, and review subagents.",
			FollowUpArtifact: "internal/cli.py",
		})
	}
	if dimCov["stage_timings"] < 0.80 {
		findings = append(findings, GapFinding{
			GapID:            "GAP-03",
			Dimension:        "stage_timings",
			Severity:         "low",
			CoverageRatio:    dimCov["stage_timings"],
			AffectedEpochs:   n - stageTimingPopulated,
			TotalEpochs:      n,
			Summary:          fmt.Sprintf("%d/%d epochs record only top-level duration without per-stage sub-timings.", n-stageTimingPopulated, n),
			Remediation:      "Emit stage_timings entries at each skill boundary (deliberate, impl-plan, plan-review, harvest, build, review).",
			FollowUpArtifact: "internal/telemetry/context.py",
		})
	}
	if dimCov["backlog_sizing"] < 0.75 {
		findings = append(findings, GapFinding{
			GapID:            "GAP-04",
			Dimension:        "backlog_sizing",
			Severity:         "low",
			CoverageRatio:    dimCov["backlog_sizing"],
			AffectedEpochs:   n - sizingPopulated,
			TotalEpochs:      n,
			Summary:          fmt.Sprintf("%d/%d epochs have no T-shirt size or point estimate in backlog_sizing.", n-sizingPopulated, n),
			Remediation:      "Populate `size` or `custom_fields.size` (XS..XL) during harvest decomposition.",
			FollowUpArtifact: "templates/skills/harvest/SKILL.md.tmpl",
		})
	}
	if dimCov["pre_execution_context"] < 0.80 {
		findings = append(findings, GapFinding{
			GapID:            "GAP-05",
			Dimension:        "pre_execution_context",
			Severity:         "medium",
			CoverageRatio:    dimCov["pre_execution_context"],
			AffectedEpochs:   n - preContextPopulated,
			TotalEpochs:      n,
			Summary:          fmt.Sprintf("%d/%d epochs were recorded without a `telemetry begin` pre-execution snapshot.", n-preContextPopulated, n),
			Remediation:      "Invoke `gsd telemetry begin` before starting task work and pass `--context-file` to `gsd telemetry record`.",
			FollowUpArtifact: "internal/telemetry/context.py",
		})
	}
	if dimCov["tool_calls"] < 0.70 {
		findings = append(findings, GapFinding{
			GapID:            "GAP-06",
			Dimension:        "tool_calls",
			Severity:         "low",
			CoverageRatio:    dimCov["tool_calls"],
			AffectedEpochs:   n - toolCallsPopulated,
			TotalEpochs:      n,
			Summary:          fmt.Sprintf("%d/%d epochs report zero tool calls.", n-toolCallsPopulated, n),
			Remediation:      "Supply `--tool-calls` and `--failed-tool-calls` when recording epochs.",
			FollowUpArtifact: "internal/cli.py",
		})
	}
	if buildLikeTotal > 0 && dimCov["gate_traces"] < 0.75 {
		findings = append(findings, GapFinding{
			GapID:            "GAP-07",
			Dimension:        "gate_traces",
			Severity:         "medium",
			CoverageRatio:    dimCov["gate_traces"],
			AffectedEpochs:   buildLikeTotal - gateTracesPopulated,
			TotalEpochs:      buildLikeTotal,
			Summary:          fmt.Sprintf("%d/%d build/review/ship epochs lack gate_checks traces.", buildLikeTotal-gateTracesPopulated, buildLikeTotal),
			Remediation:      "Wire `gsd gate` invocations to append GateCheckTrace entries to the active telemetry context.",
			FollowUpArtifact: "internal/gates.py",
		})
	}

	var sumCov float64
	for _, v := range dimCov {
		sumCov += v
	}
	overall := roundN(sumCov/float64(len(dimCov)), 4)
	return GapAnalysisReport{
		TotalEpochs:         n,
		OverallCompleteness: overall,
		DimensionCoverage:   dimCov,
		Findings:            findings,
		MalformedCount:      malformedCount,
	}
}

// RenderMarkdownReport renders a Markdown telemetry summary and gap report.
func RenderMarkdownReport(epochs []TaskTelemetryEpoch, malformedCount int, title string, generatedAt string) string {
	if title == "" {
		title = "GSD Task Telemetry Summary Report"
	}
	ts := generatedAt
	if ts == "" {
		ts = time.Now().UTC().Format(time.RFC3339)
	}
	summary := BuildFullSummary(epochs)
	gaps := AnalyzeTelemetryGaps(epochs, malformedCount)
	overall := summary["overall"].(map[string]any)

	var mttStr string
	if overall["mean_total_tokens"] == nil {
		mttStr = "N/A (unavailable)"
	} else {
		mttStr = fmt.Sprintf("%.1f", asFloat64(overall["mean_total_tokens"]))
	}

	lines := []string{
		fmt.Sprintf("# %s", title),
		"",
		fmt.Sprintf("- **Schema Version**: `%s`", SchemaVersion),
		fmt.Sprintf("- **Generated At**: `%s`", ts),
		fmt.Sprintf("- **Total Valid Epochs**: `%d`", len(epochs)),
		fmt.Sprintf("- **Malformed Records Skipped**: `%d`", malformedCount),
		fmt.Sprintf("- **Telemetry Completeness Score**: `%.1f%%`", gaps.OverallCompleteness*100),
		"",
		"## 1. Overall Execution Metrics",
		"",
		"| Metric | Value |",
		"| --- | --- |",
		fmt.Sprintf("| Total Epochs | %v |", overall["epoch_count"]),
		fmt.Sprintf("| Positive Disposition Rate | %.1f%% |", asFloat64(overall["positive_disposition_rate"])*100),
		fmt.Sprintf("| First-Pass Success Rate | %.1f%% |", asFloat64(overall["first_pass_success_rate"])*100),
		fmt.Sprintf("| Mean Success Signal | %.4f |", asFloat64(overall["mean_success_signal"])),
		fmt.Sprintf("| Mean Duration (ms) | %.1f |", asFloat64(overall["mean_duration_ms"])),
		fmt.Sprintf("| Median Duration (ms) | %.1f |", asFloat64(overall["median_duration_ms"])),
		fmt.Sprintf("| P90 Duration (ms) | %.1f |", asFloat64(overall["p90_duration_ms"])),
		fmt.Sprintf("| Total Tool Calls | %v (failed: %v, retried: %v) |", overall["total_tool_calls"], overall["failed_tool_calls"], overall["retried_tool_calls"]),
		fmt.Sprintf("| Tool Failure Rate | %.1f%% |", asFloat64(overall["tool_failure_rate"])*100),
		fmt.Sprintf("| Total Gate Checks | %v (first-pass: %.1f%%, circuit-breaker trips: %v) |", overall["total_gate_checks"], asFloat64(overall["gate_first_pass_rate"])*100, overall["circuit_breaker_trips"]),
		fmt.Sprintf("| Mean Review Rounds | %.2f (escalations: %v) |", asFloat64(overall["mean_review_rounds"]), overall["total_tier_escalations"]),
		fmt.Sprintf("| Token Coverage | %v/%v epochs (mean tokens: %s) |", overall["token_available_count"], overall["epoch_count"], mttStr),
		fmt.Sprintf("| Total Diff Volume | +%v / -%v lines |", overall["total_diff_lines_added"], overall["total_diff_lines_removed"]),
		"",
		"## 2. Breakdown by Model Attribution",
		"",
	}

	byModel := summary["by_model"].(map[string]map[string]any)
	if len(byModel) > 0 {
		lines = append(lines,
			"| Model ID | Epochs | Positive Rate | First-Pass Rate | Mean Signal | Median Duration (ms) | Mean Tokens |",
			"| --- | --- | --- | --- | --- | --- | --- |",
		)
		for _, mID := range sortedKeys(byModel) {
			stats := byModel[mID]
			tokStr := "N/A"
			if stats["mean_total_tokens"] != nil {
				tokStr = fmt.Sprintf("%.0f", asFloat64(stats["mean_total_tokens"]))
			}
			lines = append(lines, fmt.Sprintf(
				"| `%s` | %v | %.1f%% | %.1f%% | %.4f | %.1f | %s |",
				mID, stats["epoch_count"], asFloat64(stats["positive_disposition_rate"])*100, asFloat64(stats["first_pass_success_rate"])*100,
				asFloat64(stats["mean_success_signal"]), asFloat64(stats["median_duration_ms"]), tokStr,
			))
		}
	} else {
		lines = append(lines, "_No model attributions recorded._")
	}

	lines = append(lines, "", "## 3. Breakdown by Primary Pipeline Stage", "")
	byStage := summary["by_stage"].(map[string]map[string]any)
	if len(byStage) > 0 {
		lines = append(lines,
			"| Stage | Epochs | Positive Rate | First-Pass Rate | Mean Signal | Median Duration (ms) | Tool Fail Rate |",
			"| --- | --- | --- | --- | --- | --- | --- |",
		)
		for _, st := range sortedKeys(byStage) {
			stats := byStage[st]
			lines = append(lines, fmt.Sprintf(
				"| `%s` | %v | %.1f%% | %.1f%% | %.4f | %.1f | %.1f%% |",
				st, stats["epoch_count"], asFloat64(stats["positive_disposition_rate"])*100, asFloat64(stats["first_pass_success_rate"])*100,
				asFloat64(stats["mean_success_signal"]), asFloat64(stats["median_duration_ms"]), asFloat64(stats["tool_failure_rate"])*100,
			))
		}
	} else {
		lines = append(lines, "_No stage records available._")
	}

	lines = append(lines, "", "## 4. Breakdown by Estimated T-Shirt Size", "")
	bySize := summary["by_size"].(map[string]map[string]any)
	if len(bySize) > 0 {
		lines = append(lines,
			"| Size | Epochs | Positive Rate | First-Pass Rate | Mean Signal | Median Duration (ms) | Diff (+ / -) |",
			"| --- | --- | --- | --- | --- | --- | --- |",
		)
		for _, sz := range sortedKeys(bySize) {
			stats := bySize[sz]
			lines = append(lines, fmt.Sprintf(
				"| `%s` | %v | %.1f%% | %.1f%% | %.4f | %.1f | +%v / -%v |",
				sz, stats["epoch_count"], asFloat64(stats["positive_disposition_rate"])*100, asFloat64(stats["first_pass_success_rate"])*100,
				asFloat64(stats["mean_success_signal"]), asFloat64(stats["median_duration_ms"]), stats["total_diff_lines_added"], stats["total_diff_lines_removed"],
			))
		}
	} else {
		lines = append(lines, "_No sizing records available._")
	}

	lines = append(lines, "", "## 5. Validation Gate Yield", "")
	gateYield := summary["gate_yield"].(map[string]map[string]any)
	if len(gateYield) > 0 {
		lines = append(lines,
			"| Gate Name | Invocations | Pass Rate | First-Pass Rate | Mean Attempts | Circuit-Breaker Trips |",
			"| --- | --- | --- | --- | --- | --- |",
		)
		for _, gName := range sortedKeys(gateYield) {
			g := gateYield[gName]
			lines = append(lines, fmt.Sprintf(
				"| `%s` | %v | %.1f%% | %.1f%% | %.2f | %v |",
				gName, g["invocations"], asFloat64(g["pass_rate"])*100, asFloat64(g["first_pass_rate"])*100,
				asFloat64(g["mean_attempts"]), g["circuit_breaker_trips"],
			))
		}
	} else {
		lines = append(lines, "_No gate traces recorded._")
	}

	lines = append(lines, "", "## 6. Telemetry Coverage & Gap Analysis", "")
	if len(gaps.DimensionCoverage) > 0 {
		lines = append(lines,
			"### Dimension Coverage",
			"",
			"| Dimension | Coverage |",
			"| --- | --- |",
		)
		var dimNames []string
		for d := range gaps.DimensionCoverage {
			dimNames = append(dimNames, d)
		}
		sort.Strings(dimNames)
		for _, d := range dimNames {
			lines = append(lines, fmt.Sprintf("| `%s` | %.1f%% |", d, gaps.DimensionCoverage[d]*100))
		}
		lines = append(lines, "")
	}

	if len(gaps.Findings) > 0 {
		lines = append(lines,
			"### Identified Gaps & Follow-Up Remediation",
			"",
			"| Gap ID | Dimension | Severity | Coverage | Summary | Follow-Up Artifact |",
			"| --- | --- | --- | --- | --- | --- |",
		)
		for _, f := range gaps.Findings {
			lines = append(lines, fmt.Sprintf(
				"| `%s` | `%s` | `%s` | %.1f%% | %s | `%s` |",
				f.GapID, f.Dimension, f.Severity, f.CoverageRatio*100, f.Summary, f.FollowUpArtifact,
			))
		}
	} else {
		lines = append(lines, "_No telemetry coverage gaps detected — all dimensions meet target thresholds._")
	}
	lines = append(lines, "")
	return strings.Join(lines, "\n")
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// RenderJSONReport renders a combined JSON report containing summary aggregations and gap analysis.
func RenderJSONReport(epochs []TaskTelemetryEpoch, malformedCount int, generatedAt string) string {
	ts := generatedAt
	if ts == "" {
		ts = time.Now().UTC().Format(time.RFC3339)
	}
	payload := map[string]any{
		"schema_version": SchemaVersion,
		"generated_at":   ts,
		"summary":        BuildFullSummary(epochs),
		"gap_analysis":   AnalyzeTelemetryGaps(epochs, malformedCount).ToMap(),
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}

// GenerateTelemetryReports writes both Markdown and JSON reports to disk if output paths are provided.
func GenerateTelemetryReports(batch TelemetryBatch, markdownOut, jsonOut, title string) (string, string, error) {
	ts := time.Now().UTC().Format(time.RFC3339)
	mdText := RenderMarkdownReport(batch.Epochs, batch.TotalMalformed(), title, ts)
	jsonText := RenderJSONReport(batch.Epochs, batch.TotalMalformed(), ts)
	if markdownOut != "" {
		if err := os.MkdirAll(filepath.Dir(markdownOut), 0o755); err != nil {
			return "", "", err
		}
		if err := os.WriteFile(markdownOut, []byte(mdText), 0o644); err != nil {
			return "", "", err
		}
	}
	if jsonOut != "" {
		if err := os.MkdirAll(filepath.Dir(jsonOut), 0o755); err != nil {
			return "", "", err
		}
		if err := os.WriteFile(jsonOut, []byte(jsonText), 0o644); err != nil {
			return "", "", err
		}
	}
	return mdText, jsonText, nil
}
