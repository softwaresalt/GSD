package telemetry

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// SchemaVersion is the telemetry epoch schema version.
const SchemaVersion = "1.1.0"

// Enumerated domain sets for telemetry epochs.
var (
	ValidTaskTypes = map[string]bool{
		"shipment":     true,
		"feature":      true,
		"task":         true,
		"subtask":      true,
		"chore":        true,
		"spike":        true,
		"deliberation": true,
		"ad_hoc":       true,
	}
	ValidSubagents = map[string]bool{
		"_Orchestrator": true,
		"_Stage":        true,
		"_Ship":         true,
		"direct":        true,
		"custom":        true,
	}
	ValidStages = map[string]bool{
		"intake":               true,
		"deliberate":           true,
		"spike":                true,
		"impl-plan":            true,
		"plan-harden":          true,
		"plan-review":          true,
		"harvest":              true,
		"build":                true,
		"harness-architect":    true,
		"review":               true,
		"fix-ci":               true,
		"runtime-verification": true,
		"pr-lifecycle":         true,
		"shipment-reconcile":   true,
		"compact-context":      true,
		"operational-closure":  true,
	}
	ValidTerminalDispositions = map[string]bool{
		"shipped":           true,
		"completed":         true,
		"Harvested":         true,
		"completed-no-code": true,
		"deferred":          true,
		"superseded":        true,
		"blocked":           true,
		"aborted":           true,
		"failed":            true,
	}
	ValidPersonaTiers = map[string]bool{
		"fast":     true,
		"standard": true,
		"premium":  true,
		"mixed":    true,
		"unknown":  true,
	}
	ValidArtifactStatuses = map[string]bool{
		"pending":     true,
		"in_progress": true,
		"done":        true,
		"blocked":     true,
		"shipped":     true,
		"active":      true,
		"Completed":   true,
		"Harvested":   true,
		"Deferred":    true,
		"Superseded":  true,
		"unknown":     true,
	}
	ValidToolCategories = map[string]bool{
		"search":          true,
		"file_read":       true,
		"file_edit":       true,
		"shell":           true,
		"git":             true,
		"backlog_mcp":     true,
		"github_mcp":      true,
		"subagent_spawn":  true,
		"gate_validation": true,
		"test_runner":     true,
		"linter":          true,
		"other":           true,
	}
	ValidToolOutcomes = map[string]bool{
		"success":         true,
		"failure":         true,
		"timeout":         true,
		"retried":         true,
		"circuit_breaker": true,
		"skipped":         true,
	}
	ValidEvidenceClasses = map[string]bool{
		"exact":       true,
		"approximate": true,
		"unavailable": true,
	}
	ValidTShirtSizes = map[string]bool{
		"XS": true,
		"S":  true,
		"M":  true,
		"L":  true,
		"XL": true,
	}
	PositiveDispositions = map[string]bool{
		"shipped":           true,
		"completed":         true,
		"Harvested":         true,
		"completed-no-code": true,
	}
)

// NewEpochID generates a lowercase UUIDv4 string.
func NewEpochID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// UTCNowISO returns the current UTC timestamp in ISO-8601 format.
func UTCNowISO() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func validateISOTimestamp(val, field string) error {
	if strings.TrimSpace(val) == "" {
		return fmt.Errorf("%s must be a non-empty ISO-8601 timestamp string", field)
	}
	norm := strings.Replace(val, "Z", "+00:00", 1)
	if _, err := time.Parse(time.RFC3339Nano, norm); err != nil {
		if _, err2 := time.Parse("2006-01-02T15:04:05", val); err2 != nil {
			return fmt.Errorf("%s is not a valid ISO-8601 timestamp: %q", field, val)
		}
	}
	return nil
}

// TokenUsage holds token usage counters with explicit availability class.
type TokenUsage struct {
	InputTokens      *int   `json:"input_tokens"`
	OutputTokens     *int   `json:"output_tokens"`
	CachedTokens     *int   `json:"cached_tokens"`
	TotalTokens      *int   `json:"total_tokens"`
	EvidenceClass    string `json:"evidence_class"`
	EstimationMethod string `json:"estimation_method,omitempty"`
}

// DefaultTokenUsage returns an unavailable TokenUsage.
func DefaultTokenUsage() TokenUsage {
	return TokenUsage{EvidenceClass: "unavailable"}
}

// Validate checks TokenUsage invariants.
func (t *TokenUsage) Validate() error {
	if t.EvidenceClass == "" {
		t.EvidenceClass = "unavailable"
	}
	if !ValidEvidenceClasses[t.EvidenceClass] {
		return fmt.Errorf("invalid evidence_class: %q", t.EvidenceClass)
	}
	for _, item := range []struct {
		name string
		val  *int
	}{
		{"input_tokens", t.InputTokens},
		{"output_tokens", t.OutputTokens},
		{"cached_tokens", t.CachedTokens},
		{"total_tokens", t.TotalTokens},
	} {
		if item.val != nil && *item.val < 0 {
			return fmt.Errorf("%s must be >= 0, got %d", item.name, *item.val)
		}
	}
	if t.TotalTokens == nil && t.InputTokens != nil && t.OutputTokens != nil {
		tot := *t.InputTokens + *t.OutputTokens
		t.TotalTokens = &tot
	}
	return nil
}

// ToMap serializes TokenUsage to a map.
func (t TokenUsage) ToMap() map[string]any {
	ec := t.EvidenceClass
	if ec == "" {
		ec = "unavailable"
	}
	m := map[string]any{
		"input_tokens":   intPtrOrNil(t.InputTokens),
		"output_tokens":  intPtrOrNil(t.OutputTokens),
		"cached_tokens":  intPtrOrNil(t.CachedTokens),
		"total_tokens":   intPtrOrNil(t.TotalTokens),
		"evidence_class": ec,
	}
	if t.EstimationMethod != "" {
		m["estimation_method"] = t.EstimationMethod
	}
	return m
}

// TokenUsageFromMap deserializes TokenUsage from a map.
func TokenUsageFromMap(data map[string]any) (TokenUsage, error) {
	ec, _ := data["evidence_class"].(string)
	if ec == "" {
		ec = "unavailable"
	}
	em, _ := data["estimation_method"].(string)
	t := TokenUsage{
		InputTokens:      optInt(data["input_tokens"]),
		OutputTokens:     optInt(data["output_tokens"]),
		CachedTokens:     optInt(data["cached_tokens"]),
		TotalTokens:      optInt(data["total_tokens"]),
		EvidenceClass:    ec,
		EstimationMethod: em,
	}
	if err := t.Validate(); err != nil {
		return TokenUsage{}, err
	}
	return t, nil
}

// StageTiming holds timing and attempt metrics for a single pipeline stage.
type StageTiming struct {
	Stage      string  `json:"stage"`
	StartedAt  string  `json:"started_at"`
	EndedAt    string  `json:"ended_at"`
	DurationMs float64 `json:"duration_ms"`
	Attempts   int     `json:"attempts"`
	Passed     bool    `json:"passed"`
}

// Validate checks StageTiming invariants.
func (s *StageTiming) Validate() error {
	if !ValidStages[s.Stage] {
		return fmt.Errorf("invalid stage %q", s.Stage)
	}
	if err := validateISOTimestamp(s.StartedAt, "stage_timing.started_at"); err != nil {
		return err
	}
	if err := validateISOTimestamp(s.EndedAt, "stage_timing.ended_at"); err != nil {
		return err
	}
	if s.DurationMs < 0 {
		return fmt.Errorf("duration_ms must be >= 0, got %v", s.DurationMs)
	}
	if s.Attempts == 0 {
		s.Attempts = 1
	}
	if s.Attempts < 1 {
		return fmt.Errorf("attempts must be >= 1, got %d", s.Attempts)
	}
	return nil
}

// ToMap serializes StageTiming to a map.
func (s StageTiming) ToMap() map[string]any {
	att := s.Attempts
	if att == 0 {
		att = 1
	}
	return map[string]any{
		"stage":       s.Stage,
		"started_at":  s.StartedAt,
		"ended_at":    s.EndedAt,
		"duration_ms": s.DurationMs,
		"attempts":    att,
		"passed":      s.Passed,
	}
}

// StageTimingFromMap deserializes StageTiming from a map.
func StageTimingFromMap(data map[string]any) (StageTiming, error) {
	st := StageTiming{
		Stage:      asStr(data["stage"]),
		StartedAt:  asStr(data["started_at"]),
		EndedAt:    asStr(data["ended_at"]),
		DurationMs: asFloat64(data["duration_ms"]),
		Attempts:   asIntDefault(data["attempts"], 1),
		Passed:     asBoolDefault(data["passed"], true),
	}
	if err := st.Validate(); err != nil {
		return StageTiming{}, err
	}
	return st, nil
}

// ModelAttribution holds model and persona tier attribution for a stage or task.
type ModelAttribution struct {
	ModelID           string     `json:"model_id"`
	Provider          string     `json:"provider"`
	PersonaTier       string     `json:"persona_tier"`
	Subagent          string     `json:"subagent"`
	Stage             string     `json:"stage,omitempty"`
	InvocationCount   int        `json:"invocation_count"`
	TokenUsage        TokenUsage `json:"token_usage"`
	EscalatedFromTier string     `json:"escalated_from_tier,omitempty"`
}

// Validate checks ModelAttribution invariants.
func (m *ModelAttribution) Validate() error {
	if strings.TrimSpace(m.ModelID) == "" {
		return errors.New("model_id must be a non-empty string")
	}
	if m.Provider == "" {
		m.Provider = "unknown"
	}
	if m.PersonaTier == "" {
		m.PersonaTier = "unknown"
	}
	if !ValidPersonaTiers[m.PersonaTier] {
		return fmt.Errorf("invalid persona_tier %q", m.PersonaTier)
	}
	if m.Subagent == "" {
		m.Subagent = "direct"
	}
	if !ValidSubagents[m.Subagent] {
		return fmt.Errorf("invalid subagent %q", m.Subagent)
	}
	if m.Stage != "" && !ValidStages[m.Stage] {
		return fmt.Errorf("invalid stage %q", m.Stage)
	}
	if m.InvocationCount == 0 {
		m.InvocationCount = 1
	}
	if m.InvocationCount < 1 {
		return fmt.Errorf("invocation_count must be >= 1, got %d", m.InvocationCount)
	}
	if m.EscalatedFromTier != "" && !ValidPersonaTiers[m.EscalatedFromTier] {
		return fmt.Errorf("invalid escalated_from_tier %q", m.EscalatedFromTier)
	}
	return m.TokenUsage.Validate()
}

// ToMap serializes ModelAttribution to a map.
func (m ModelAttribution) ToMap() map[string]any {
	prov := m.Provider
	if prov == "" {
		prov = "unknown"
	}
	tier := m.PersonaTier
	if tier == "" {
		tier = "unknown"
	}
	sub := m.Subagent
	if sub == "" {
		sub = "direct"
	}
	inv := m.InvocationCount
	if inv == 0 {
		inv = 1
	}
	d := map[string]any{
		"model_id":         m.ModelID,
		"provider":         prov,
		"persona_tier":     tier,
		"subagent":         sub,
		"invocation_count": inv,
		"token_usage":      m.TokenUsage.ToMap(),
	}
	if m.Stage != "" {
		d["stage"] = m.Stage
	}
	if m.EscalatedFromTier != "" {
		d["escalated_from_tier"] = m.EscalatedFromTier
	}
	return d
}

// ModelAttributionFromMap deserializes ModelAttribution from a map.
func ModelAttributionFromMap(data map[string]any) (ModelAttribution, error) {
	tu := DefaultTokenUsage()
	if rawTU, ok := data["token_usage"].(map[string]any); ok {
		var err error
		tu, err = TokenUsageFromMap(rawTU)
		if err != nil {
			return ModelAttribution{}, err
		}
	}
	ma := ModelAttribution{
		ModelID:           asStr(data["model_id"]),
		Provider:          asStrDefault(data["provider"], "unknown"),
		PersonaTier:       asStrDefault(data["persona_tier"], "unknown"),
		Subagent:          asStrDefault(data["subagent"], "direct"),
		Stage:             asStr(data["stage"]),
		InvocationCount:   asIntDefault(data["invocation_count"], 1),
		TokenUsage:        tu,
		EscalatedFromTier: asStr(data["escalated_from_tier"]),
	}
	if err := ma.Validate(); err != nil {
		return ModelAttribution{}, err
	}
	return ma, nil
}

// ToolCallCounters holds aggregated tool invocation, failure, and retry counters.
type ToolCallCounters struct {
	TotalCalls      int            `json:"total_calls"`
	FailedCalls     int            `json:"failed_calls"`
	RetriedCalls    int            `json:"retried_calls"`
	CallsByCategory map[string]int `json:"calls_by_category"`
	CallsByOutcome  map[string]int `json:"calls_by_outcome"`
}

// Validate checks ToolCallCounters invariants.
func (c *ToolCallCounters) Validate() error {
	if c.TotalCalls < 0 || c.FailedCalls < 0 || c.RetriedCalls < 0 {
		return errors.New("tool call counts must be >= 0")
	}
	if c.FailedCalls > c.TotalCalls {
		return fmt.Errorf("failed_calls (%d) cannot exceed total_calls (%d)", c.FailedCalls, c.TotalCalls)
	}
	for cat, count := range c.CallsByCategory {
		if !ValidToolCategories[cat] {
			return fmt.Errorf("invalid tool category %q", cat)
		}
		if count < 0 {
			return fmt.Errorf("category count for %q must be >= 0", cat)
		}
	}
	for out, count := range c.CallsByOutcome {
		if !ValidToolOutcomes[out] {
			return fmt.Errorf("invalid tool outcome %q", out)
		}
		if count < 0 {
			return fmt.Errorf("outcome count for %q must be >= 0", out)
		}
	}
	return nil
}

// ToMap serializes ToolCallCounters to a map.
func (c ToolCallCounters) ToMap() map[string]any {
	cats := c.CallsByCategory
	if cats == nil {
		cats = map[string]int{}
	}
	outs := c.CallsByOutcome
	if outs == nil {
		outs = map[string]int{}
	}
	return map[string]any{
		"total_calls":       c.TotalCalls,
		"failed_calls":      c.FailedCalls,
		"retried_calls":     c.RetriedCalls,
		"calls_by_category": cats,
		"calls_by_outcome":  outs,
	}
}

// ToolCallCountersFromMap deserializes ToolCallCounters from a map.
func ToolCallCountersFromMap(data map[string]any) (ToolCallCounters, error) {
	tcc := ToolCallCounters{
		TotalCalls:      asIntDefault(data["total_calls"], 0),
		FailedCalls:     asIntDefault(data["failed_calls"], 0),
		RetriedCalls:    asIntDefault(data["retried_calls"], 0),
		CallsByCategory: asStringIntMap(data["calls_by_category"]),
		CallsByOutcome:  asStringIntMap(data["calls_by_outcome"]),
	}
	if err := tcc.Validate(); err != nil {
		return ToolCallCounters{}, err
	}
	return tcc, nil
}

// GateCheckTrace holds a trace of a deterministic validation gate check run during the epoch.
type GateCheckTrace struct {
	GateName              string   `json:"gate_name"`
	Passed                bool     `json:"passed"`
	Attempts              int      `json:"attempts"`
	DurationMs            float64  `json:"duration_ms"`
	CircuitBreakerTripped bool     `json:"circuit_breaker_tripped"`
	ViolationCodes        []string `json:"violation_codes"`
}

// Validate checks GateCheckTrace invariants.
func (g *GateCheckTrace) Validate() error {
	if strings.TrimSpace(g.GateName) == "" {
		return errors.New("gate_name must be a non-empty string")
	}
	if g.Attempts == 0 {
		g.Attempts = 1
	}
	if g.Attempts < 1 {
		return fmt.Errorf("attempts must be >= 1, got %d", g.Attempts)
	}
	if g.DurationMs < 0 {
		return fmt.Errorf("duration_ms must be >= 0, got %v", g.DurationMs)
	}
	return nil
}

// ToMap serializes GateCheckTrace to a map.
func (g GateCheckTrace) ToMap() map[string]any {
	att := g.Attempts
	if att == 0 {
		att = 1
	}
	vc := g.ViolationCodes
	if vc == nil {
		vc = []string{}
	}
	return map[string]any{
		"gate_name":               g.GateName,
		"passed":                  g.Passed,
		"attempts":                att,
		"duration_ms":             g.DurationMs,
		"circuit_breaker_tripped": g.CircuitBreakerTripped,
		"violation_codes":         vc,
	}
}

// GateCheckTraceFromMap deserializes GateCheckTrace from a map.
func GateCheckTraceFromMap(data map[string]any) (GateCheckTrace, error) {
	gt := GateCheckTrace{
		GateName:              asStr(data["gate_name"]),
		Passed:                asBoolDefault(data["passed"], true),
		Attempts:              asIntDefault(data["attempts"], 1),
		DurationMs:            asFloat64(data["duration_ms"]),
		CircuitBreakerTripped: asBoolDefault(data["circuit_breaker_tripped"], false),
		ViolationCodes:        asStringSlice(data["violation_codes"]),
	}
	if err := gt.Validate(); err != nil {
		return GateCheckTrace{}, err
	}
	return gt, nil
}

// ReviewRoundStats holds code review and plan review round statistics.
type ReviewRoundStats struct {
	PlanReviewRounds      int      `json:"plan_review_rounds"`
	CodeReviewRounds      int      `json:"code_review_rounds"`
	CopilotReviewRounds   int      `json:"copilot_review_rounds"`
	BlockingFindingsTotal int      `json:"blocking_findings_total"`
	AdvisoryFindingsTotal int      `json:"advisory_findings_total"`
	FindingsResolved      int      `json:"findings_resolved"`
	PersonasInvoked       []string `json:"personas_invoked"`
	TierEscalations       int      `json:"tier_escalations"`
}

// Validate checks ReviewRoundStats invariants.
func (r *ReviewRoundStats) Validate() error {
	for _, item := range []struct {
		name string
		val  int
	}{
		{"plan_review_rounds", r.PlanReviewRounds},
		{"code_review_rounds", r.CodeReviewRounds},
		{"copilot_review_rounds", r.CopilotReviewRounds},
		{"blocking_findings_total", r.BlockingFindingsTotal},
		{"advisory_findings_total", r.AdvisoryFindingsTotal},
		{"findings_resolved", r.FindingsResolved},
		{"tier_escalations", r.TierEscalations},
	} {
		if item.val < 0 {
			return fmt.Errorf("%s must be >= 0, got %d", item.name, item.val)
		}
	}
	return nil
}

// ToMap serializes ReviewRoundStats to a map.
func (r ReviewRoundStats) ToMap() map[string]any {
	pi := r.PersonasInvoked
	if pi == nil {
		pi = []string{}
	}
	return map[string]any{
		"plan_review_rounds":      r.PlanReviewRounds,
		"code_review_rounds":      r.CodeReviewRounds,
		"copilot_review_rounds":   r.CopilotReviewRounds,
		"blocking_findings_total": r.BlockingFindingsTotal,
		"advisory_findings_total": r.AdvisoryFindingsTotal,
		"findings_resolved":       r.FindingsResolved,
		"personas_invoked":        pi,
		"tier_escalations":        r.TierEscalations,
	}
}

// ReviewRoundStatsFromMap deserializes ReviewRoundStats from a map.
func ReviewRoundStatsFromMap(data map[string]any) (ReviewRoundStats, error) {
	rr := ReviewRoundStats{
		PlanReviewRounds:      asIntDefault(data["plan_review_rounds"], 0),
		CodeReviewRounds:      asIntDefault(data["code_review_rounds"], 0),
		CopilotReviewRounds:   asIntDefault(data["copilot_review_rounds"], 0),
		BlockingFindingsTotal: asIntDefault(data["blocking_findings_total"], 0),
		AdvisoryFindingsTotal: asIntDefault(data["advisory_findings_total"], 0),
		FindingsResolved:      asIntDefault(data["findings_resolved"], 0),
		PersonasInvoked:       asStringSlice(data["personas_invoked"]),
		TierEscalations:       asIntDefault(data["tier_escalations"], 0),
	}
	if err := rr.Validate(); err != nil {
		return ReviewRoundStats{}, err
	}
	return rr, nil
}

// BacklogSizingSnapshot holds sizing and complexity metadata extracted from backlogit item frontmatter.
type BacklogSizingSnapshot struct {
	EstimatedSize   string   `json:"estimated_size,omitempty"`
	EstimatedPoints *float64 `json:"estimated_points,omitempty"`
	Priority        *int     `json:"priority,omitempty"`
	ChildItemCount  int      `json:"child_item_count"`
	DependencyCount int      `json:"dependency_count"`
	Labels          []string `json:"labels"`
}

// Validate checks BacklogSizingSnapshot invariants.
func (b *BacklogSizingSnapshot) Validate() error {
	if b.EstimatedSize != "" && !ValidTShirtSizes[b.EstimatedSize] {
		return fmt.Errorf("invalid estimated_size %q; must be one of %v", b.EstimatedSize, []string{"XS", "S", "M", "L", "XL"})
	}
	if b.EstimatedPoints != nil && *b.EstimatedPoints < 0 {
		return fmt.Errorf("estimated_points must be >= 0, got %v", *b.EstimatedPoints)
	}
	if b.Priority != nil && *b.Priority < 0 {
		return fmt.Errorf("priority must be >= 0, got %d", *b.Priority)
	}
	if b.ChildItemCount < 0 || b.DependencyCount < 0 {
		return errors.New("child_item_count and dependency_count must be >= 0")
	}
	return nil
}

// ToMap serializes BacklogSizingSnapshot to a map.
func (b BacklogSizingSnapshot) ToMap() map[string]any {
	labels := b.Labels
	if labels == nil {
		labels = []string{}
	}
	d := map[string]any{
		"child_item_count": b.ChildItemCount,
		"dependency_count": b.DependencyCount,
		"labels":           labels,
	}
	if b.EstimatedSize != "" {
		d["estimated_size"] = b.EstimatedSize
	}
	if b.EstimatedPoints != nil {
		d["estimated_points"] = *b.EstimatedPoints
	}
	if b.Priority != nil {
		d["priority"] = *b.Priority
	}
	return d
}

// BacklogSizingSnapshotFromMap deserializes BacklogSizingSnapshot from a map.
func BacklogSizingSnapshotFromMap(data map[string]any) (BacklogSizingSnapshot, error) {
	bs := BacklogSizingSnapshot{
		EstimatedSize:   asStr(data["estimated_size"]),
		EstimatedPoints: optFloat64(data["estimated_points"]),
		Priority:        optInt(data["priority"]),
		ChildItemCount:  asIntDefault(data["child_item_count"], 0),
		DependencyCount: asIntDefault(data["dependency_count"], 0),
		Labels:          asStringSlice(data["labels"]),
	}
	if err := bs.Validate(); err != nil {
		return BacklogSizingSnapshot{}, err
	}
	return bs, nil
}

// PreExecutionContext holds context captured before task execution begins.
type PreExecutionContext struct {
	CapturedAt          string                `json:"captured_at"`
	WorkspaceRoot       string                `json:"workspace_root"`
	GitBranch           string                `json:"git_branch"`
	GitHeadSHA          string                `json:"git_head_sha"`
	DirtyFilesAtStart   int                   `json:"dirty_files_at_start"`
	ActiveSubagent      string                `json:"active_subagent"`
	EntryStage          string                `json:"entry_stage"`
	BacklogArtifactPath string                `json:"backlog_artifact_path,omitempty"`
	BacklogSizing       BacklogSizingSnapshot `json:"backlog_sizing"`
}

// Validate checks PreExecutionContext invariants.
func (p *PreExecutionContext) Validate() error {
	if err := validateISOTimestamp(p.CapturedAt, "pre_execution_context.captured_at"); err != nil {
		return err
	}
	if strings.TrimSpace(p.WorkspaceRoot) == "" {
		return errors.New("workspace_root must be a non-empty string")
	}
	if p.DirtyFilesAtStart < 0 {
		return fmt.Errorf("dirty_files_at_start must be >= 0, got %d", p.DirtyFilesAtStart)
	}
	if p.ActiveSubagent == "" {
		p.ActiveSubagent = "direct"
	}
	if !ValidSubagents[p.ActiveSubagent] {
		return fmt.Errorf("invalid active_subagent %q", p.ActiveSubagent)
	}
	if p.EntryStage == "" {
		p.EntryStage = "build"
	}
	if !ValidStages[p.EntryStage] {
		return fmt.Errorf("invalid entry_stage %q", p.EntryStage)
	}
	return p.BacklogSizing.Validate()
}

// ToMap serializes PreExecutionContext to a map.
func (p PreExecutionContext) ToMap() map[string]any {
	sub := p.ActiveSubagent
	if sub == "" {
		sub = "direct"
	}
	st := p.EntryStage
	if st == "" {
		st = "build"
	}
	d := map[string]any{
		"captured_at":          p.CapturedAt,
		"workspace_root":       p.WorkspaceRoot,
		"git_branch":           p.GitBranch,
		"git_head_sha":         p.GitHeadSHA,
		"dirty_files_at_start": p.DirtyFilesAtStart,
		"active_subagent":      sub,
		"entry_stage":          st,
		"backlog_sizing":       p.BacklogSizing.ToMap(),
	}
	if p.BacklogArtifactPath != "" {
		d["backlog_artifact_path"] = p.BacklogArtifactPath
	}
	return d
}

// PreExecutionContextFromMap deserializes PreExecutionContext from a map.
func PreExecutionContextFromMap(data map[string]any) (PreExecutionContext, error) {
	var bs BacklogSizingSnapshot
	if rawBS, ok := data["backlog_sizing"].(map[string]any); ok {
		var err error
		bs, err = BacklogSizingSnapshotFromMap(rawBS)
		if err != nil {
			return PreExecutionContext{}, err
		}
	}
	pec := PreExecutionContext{
		CapturedAt:          asStr(data["captured_at"]),
		WorkspaceRoot:       asStr(data["workspace_root"]),
		GitBranch:           asStr(data["git_branch"]),
		GitHeadSHA:          asStr(data["git_head_sha"]),
		DirtyFilesAtStart:   asIntDefault(data["dirty_files_at_start"], 0),
		ActiveSubagent:      asStrDefault(data["active_subagent"], "direct"),
		EntryStage:          asStrDefault(data["entry_stage"], "build"),
		BacklogArtifactPath: asStr(data["backlog_artifact_path"]),
		BacklogSizing:       bs,
	}
	if err := pec.Validate(); err != nil {
		return PreExecutionContext{}, err
	}
	return pec, nil
}

// TaskTelemetryEpoch is the canonical task telemetry epoch record (v1.1.0).
type TaskTelemetryEpoch struct {
	TaskID               string                `json:"task_id"`
	TaskType             string                `json:"task_type"`
	StartedAt            string                `json:"started_at"`
	EndedAt              string                `json:"ended_at"`
	DurationMs           float64               `json:"duration_ms"`
	TerminalDisposition  string                `json:"terminal_disposition"`
	EpochID              string                `json:"epoch_id"`
	SchemaVersion        string                `json:"schema_version"`
	ParentID             string                `json:"parent_id,omitempty"`
	ShipmentID           string                `json:"shipment_id,omitempty"`
	SessionID            string                `json:"session_id,omitempty"`
	SessionAttempt       int                   `json:"session_attempt,omitempty"`
	Title                string                `json:"title"`
	Subagent             string                `json:"subagent"`
	PrimaryStage         string                `json:"primary_stage"`
	ArtifactStatusBefore string                `json:"artifact_status_before"`
	ArtifactStatusAfter  string                `json:"artifact_status_after"`
	FirstPassSuccess     bool                  `json:"first_pass_success"`
	DiffLinesAdded       int                   `json:"diff_lines_added"`
	DiffLinesRemoved     int                   `json:"diff_lines_removed"`
	FilesChangedCount    int                   `json:"files_changed_count"`
	GitEndSHA            string                `json:"git_end_sha,omitempty"`
	PRNumber             *int                  `json:"pr_number,omitempty"`
	StageTimings         []StageTiming         `json:"stage_timings"`
	ModelAttributions    []ModelAttribution    `json:"model_attributions"`
	TokenUsage           TokenUsage            `json:"token_usage"`
	ToolCalls            ToolCallCounters      `json:"tool_calls"`
	GateChecks           []GateCheckTrace      `json:"gate_checks"`
	ReviewStats          ReviewRoundStats      `json:"review_stats"`
	PreExecutionContext  *PreExecutionContext  `json:"pre_execution_context,omitempty"`
	BacklogSizing        BacklogSizingSnapshot `json:"backlog_sizing"`
	SuccessSignal        float64               `json:"success_signal"`
	Tags                 []string              `json:"tags"`
	Notes                string                `json:"notes"`
}

// ComputeSuccessSignal calculates the deterministic composite quality signal in [0.0, 1.0].
func (e TaskTelemetryEpoch) ComputeSuccessSignal() float64 {
	if !PositiveDispositions[e.TerminalDisposition] {
		return 0.0
	}
	score := 1.0
	if !e.FirstPassSuccess {
		score -= 0.15
	}
	for _, g := range e.GateChecks {
		if g.CircuitBreakerTripped {
			score -= 0.25
		} else if !g.Passed {
			score -= 0.15
		} else if g.Attempts > 1 {
			pen := 0.05 * float64(g.Attempts-1)
			if pen > 0.15 {
				pen = 0.15
			}
			score -= pen
		}
	}
	totalReviewRounds := e.ReviewStats.PlanReviewRounds + e.ReviewStats.CodeReviewRounds + e.ReviewStats.CopilotReviewRounds
	if totalReviewRounds > 1 {
		pen := 0.05 * float64(totalReviewRounds-1)
		if pen > 0.20 {
			pen = 0.20
		}
		score -= pen
	}
	if e.ReviewStats.TierEscalations > 0 {
		pen := 0.05 * float64(e.ReviewStats.TierEscalations)
		if pen > 0.15 {
			pen = 0.15
		}
		score -= pen
	}
	if e.ToolCalls.TotalCalls > 0 {
		failureRate := float64(e.ToolCalls.FailedCalls) / float64(e.ToolCalls.TotalCalls)
		pen := failureRate * 0.20
		if pen > 0.20 {
			pen = 0.20
		}
		score -= pen
	}
	if score < 0.0 {
		score = 0.0
	}
	if score > 1.0 {
		score = 1.0
	}
	return math.Round(score*10000) / 10000
}

// Validate checks TaskTelemetryEpoch invariants and defaults.
func (e *TaskTelemetryEpoch) Validate() error {
	if e.EpochID == "" {
		e.EpochID = NewEpochID()
	}
	if e.SchemaVersion == "" {
		e.SchemaVersion = SchemaVersion
	}
	if e.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported schema_version %q; expected %q", e.SchemaVersion, SchemaVersion)
	}
	if e.SessionAttempt < 0 {
		return fmt.Errorf("session_attempt must be >= 0, got %d", e.SessionAttempt)
	}
	if strings.TrimSpace(e.TaskID) == "" {
		return errors.New("task_id must be a non-empty string")
	}
	if !ValidTaskTypes[e.TaskType] {
		return fmt.Errorf("invalid task_type %q", e.TaskType)
	}
	if e.Subagent == "" {
		e.Subagent = "direct"
	}
	if !ValidSubagents[e.Subagent] {
		return fmt.Errorf("invalid subagent %q", e.Subagent)
	}
	if e.PrimaryStage == "" {
		e.PrimaryStage = "build"
	}
	if !ValidStages[e.PrimaryStage] {
		return fmt.Errorf("invalid primary_stage %q", e.PrimaryStage)
	}
	if !ValidTerminalDispositions[e.TerminalDisposition] {
		return fmt.Errorf("invalid terminal_disposition %q", e.TerminalDisposition)
	}
	if e.ArtifactStatusBefore == "" {
		e.ArtifactStatusBefore = "unknown"
	}
	if !ValidArtifactStatuses[e.ArtifactStatusBefore] {
		return fmt.Errorf("invalid artifact_status_before %q", e.ArtifactStatusBefore)
	}
	if e.ArtifactStatusAfter == "" {
		e.ArtifactStatusAfter = "unknown"
	}
	if !ValidArtifactStatuses[e.ArtifactStatusAfter] {
		return fmt.Errorf("invalid artifact_status_after %q", e.ArtifactStatusAfter)
	}
	if err := validateISOTimestamp(e.StartedAt, "started_at"); err != nil {
		return err
	}
	if err := validateISOTimestamp(e.EndedAt, "ended_at"); err != nil {
		return err
	}
	if e.DurationMs < 0 {
		return fmt.Errorf("duration_ms must be >= 0, got %v", e.DurationMs)
	}
	if e.DiffLinesAdded < 0 || e.DiffLinesRemoved < 0 || e.FilesChangedCount < 0 {
		return errors.New("diff and file counts must be >= 0")
	}
	if e.PRNumber != nil && *e.PRNumber < 1 {
		return fmt.Errorf("pr_number must be >= 1, got %d", *e.PRNumber)
	}
	for i := range e.StageTimings {
		if err := e.StageTimings[i].Validate(); err != nil {
			return err
		}
	}
	for i := range e.ModelAttributions {
		if err := e.ModelAttributions[i].Validate(); err != nil {
			return err
		}
	}
	if err := e.TokenUsage.Validate(); err != nil {
		return err
	}
	if err := e.ToolCalls.Validate(); err != nil {
		return err
	}
	for i := range e.GateChecks {
		if err := e.GateChecks[i].Validate(); err != nil {
			return err
		}
	}
	if err := e.ReviewStats.Validate(); err != nil {
		return err
	}
	if e.PreExecutionContext != nil {
		if err := e.PreExecutionContext.Validate(); err != nil {
			return err
		}
	}
	if err := e.BacklogSizing.Validate(); err != nil {
		return err
	}
	if e.SuccessSignal == 0.0 && PositiveDispositions[e.TerminalDisposition] {
		e.SuccessSignal = e.ComputeSuccessSignal()
	}
	if e.SuccessSignal < 0.0 || e.SuccessSignal > 1.0 {
		return fmt.Errorf("success_signal must be between 0.0 and 1.0, got %v", e.SuccessSignal)
	}
	return nil
}

// FinalizeTaskEpoch applies creation-time defaults and validates a new epoch.
func FinalizeTaskEpoch(epoch TaskTelemetryEpoch) (TaskTelemetryEpoch, error) {
	if err := epoch.populateSessionAttributionFromEnv(); err != nil {
		return TaskTelemetryEpoch{}, err
	}
	if err := epoch.Validate(); err != nil {
		return TaskTelemetryEpoch{}, err
	}
	return epoch, nil
}

func (e *TaskTelemetryEpoch) populateSessionAttributionFromEnv() error {
	if e.SessionID != "" || e.SessionAttempt != 0 {
		return nil
	}
	sessionID := strings.TrimSpace(os.Getenv("GSD_SESSION_ID"))
	rawAttempt := strings.TrimSpace(os.Getenv("GSD_SESSION_ATTEMPT"))
	if sessionID == "" || rawAttempt == "" {
		return nil
	}
	attempt, err := strconv.Atoi(rawAttempt)
	if err != nil || attempt <= 0 {
		return fmt.Errorf("GSD_SESSION_ATTEMPT must be a positive integer, got %q", rawAttempt)
	}
	e.SessionID = sessionID
	e.SessionAttempt = attempt
	return nil
}

// ToMap serializes TaskTelemetryEpoch to a schema-compliant map.
func (e TaskTelemetryEpoch) ToMap() map[string]any {
	st := make([]map[string]any, len(e.StageTimings))
	for i, s := range e.StageTimings {
		st[i] = s.ToMap()
	}
	ma := make([]map[string]any, len(e.ModelAttributions))
	for i, m := range e.ModelAttributions {
		ma[i] = m.ToMap()
	}
	gc := make([]map[string]any, len(e.GateChecks))
	for i, g := range e.GateChecks {
		gc[i] = g.ToMap()
	}
	tags := e.Tags
	if tags == nil {
		tags = []string{}
	}
	sub := e.Subagent
	if sub == "" {
		sub = "direct"
	}
	ps := e.PrimaryStage
	if ps == "" {
		ps = "build"
	}
	asb := e.ArtifactStatusBefore
	if asb == "" {
		asb = "unknown"
	}
	asa := e.ArtifactStatusAfter
	if asa == "" {
		asa = "unknown"
	}
	sv := e.SchemaVersion
	if sv == "" {
		sv = SchemaVersion
	}
	d := map[string]any{
		"schema_version":         sv,
		"epoch_id":               e.EpochID,
		"task_id":                e.TaskID,
		"task_type":              e.TaskType,
		"title":                  e.Title,
		"subagent":               sub,
		"primary_stage":          ps,
		"started_at":             e.StartedAt,
		"ended_at":               e.EndedAt,
		"duration_ms":            e.DurationMs,
		"terminal_disposition":   e.TerminalDisposition,
		"artifact_status_before": asb,
		"artifact_status_after":  asa,
		"first_pass_success":     e.FirstPassSuccess,
		"diff_lines_added":       e.DiffLinesAdded,
		"diff_lines_removed":     e.DiffLinesRemoved,
		"files_changed_count":    e.FilesChangedCount,
		"stage_timings":          st,
		"model_attributions":     ma,
		"token_usage":            e.TokenUsage.ToMap(),
		"tool_calls":             e.ToolCalls.ToMap(),
		"gate_checks":            gc,
		"review_stats":           e.ReviewStats.ToMap(),
		"backlog_sizing":         e.BacklogSizing.ToMap(),
		"success_signal":         e.SuccessSignal,
		"tags":                   tags,
		"notes":                  e.Notes,
	}
	if e.ParentID != "" {
		d["parent_id"] = e.ParentID
	}
	if e.ShipmentID != "" {
		d["shipment_id"] = e.ShipmentID
	}
	if e.SessionID != "" {
		d["session_id"] = e.SessionID
	}
	if e.SessionAttempt != 0 {
		d["session_attempt"] = e.SessionAttempt
	}
	if e.GitEndSHA != "" {
		d["git_end_sha"] = e.GitEndSHA
	}
	if e.PRNumber != nil {
		d["pr_number"] = *e.PRNumber
	}
	if e.PreExecutionContext != nil {
		d["pre_execution_context"] = e.PreExecutionContext.ToMap()
	}
	return d
}

// ToJSON serializes TaskTelemetryEpoch to a single-line JSON string.
func (e TaskTelemetryEpoch) ToJSON() (string, error) {
	b, err := json.Marshal(e.ToMap())
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// EpochFromMap deserializes a TaskTelemetryEpoch from a map.
func EpochFromMap(data map[string]any) (TaskTelemetryEpoch, error) {
	var st []StageTiming
	if rawST, ok := data["stage_timings"].([]any); ok {
		for _, item := range rawST {
			if m, ok := item.(map[string]any); ok {
				s, err := StageTimingFromMap(m)
				if err != nil {
					return TaskTelemetryEpoch{}, err
				}
				st = append(st, s)
			}
		}
	} else if rawSTMap, ok := data["stage_timings"].([]map[string]any); ok {
		for _, m := range rawSTMap {
			s, err := StageTimingFromMap(m)
			if err != nil {
				return TaskTelemetryEpoch{}, err
			}
			st = append(st, s)
		}
	}

	var ma []ModelAttribution
	if rawMA, ok := data["model_attributions"].([]any); ok {
		for _, item := range rawMA {
			if m, ok := item.(map[string]any); ok {
				a, err := ModelAttributionFromMap(m)
				if err != nil {
					return TaskTelemetryEpoch{}, err
				}
				ma = append(ma, a)
			}
		}
	} else if rawMAMap, ok := data["model_attributions"].([]map[string]any); ok {
		for _, m := range rawMAMap {
			a, err := ModelAttributionFromMap(m)
			if err != nil {
				return TaskTelemetryEpoch{}, err
			}
			ma = append(ma, a)
		}
	}

	tu := DefaultTokenUsage()
	if rawTU, ok := data["token_usage"].(map[string]any); ok {
		var err error
		tu, err = TokenUsageFromMap(rawTU)
		if err != nil {
			return TaskTelemetryEpoch{}, err
		}
	}

	var tc ToolCallCounters
	if rawTC, ok := data["tool_calls"].(map[string]any); ok {
		var err error
		tc, err = ToolCallCountersFromMap(rawTC)
		if err != nil {
			return TaskTelemetryEpoch{}, err
		}
	}

	var gc []GateCheckTrace
	if rawGC, ok := data["gate_checks"].([]any); ok {
		for _, item := range rawGC {
			if m, ok := item.(map[string]any); ok {
				g, err := GateCheckTraceFromMap(m)
				if err != nil {
					return TaskTelemetryEpoch{}, err
				}
				gc = append(gc, g)
			}
		}
	} else if rawGCMap, ok := data["gate_checks"].([]map[string]any); ok {
		for _, m := range rawGCMap {
			g, err := GateCheckTraceFromMap(m)
			if err != nil {
				return TaskTelemetryEpoch{}, err
			}
			gc = append(gc, g)
		}
	}

	var rs ReviewRoundStats
	if rawRS, ok := data["review_stats"].(map[string]any); ok {
		var err error
		rs, err = ReviewRoundStatsFromMap(rawRS)
		if err != nil {
			return TaskTelemetryEpoch{}, err
		}
	}

	var pec *PreExecutionContext
	if rawPEC, ok := data["pre_execution_context"].(map[string]any); ok {
		p, err := PreExecutionContextFromMap(rawPEC)
		if err != nil {
			return TaskTelemetryEpoch{}, err
		}
		pec = &p
	}

	var bs BacklogSizingSnapshot
	if rawBS, ok := data["backlog_sizing"].(map[string]any); ok {
		var err error
		bs, err = BacklogSizingSnapshotFromMap(rawBS)
		if err != nil {
			return TaskTelemetryEpoch{}, err
		}
	}

	epoch := TaskTelemetryEpoch{
		SchemaVersion:        asStrDefault(data["schema_version"], SchemaVersion),
		EpochID:              asStrDefault(data["epoch_id"], NewEpochID()),
		TaskID:               asStr(data["task_id"]),
		TaskType:             asStr(data["task_type"]),
		ParentID:             asStr(data["parent_id"]),
		ShipmentID:           asStr(data["shipment_id"]),
		SessionID:            asStr(data["session_id"]),
		SessionAttempt:       asIntDefault(data["session_attempt"], 0),
		Title:                asStr(data["title"]),
		Subagent:             asStrDefault(data["subagent"], "direct"),
		PrimaryStage:         asStrDefault(data["primary_stage"], "build"),
		StartedAt:            asStr(data["started_at"]),
		EndedAt:              asStr(data["ended_at"]),
		DurationMs:           asFloat64(data["duration_ms"]),
		TerminalDisposition:  asStr(data["terminal_disposition"]),
		ArtifactStatusBefore: asStrDefault(data["artifact_status_before"], "unknown"),
		ArtifactStatusAfter:  asStrDefault(data["artifact_status_after"], "unknown"),
		FirstPassSuccess:     asBoolDefault(data["first_pass_success"], true),
		DiffLinesAdded:       asIntDefault(data["diff_lines_added"], 0),
		DiffLinesRemoved:     asIntDefault(data["diff_lines_removed"], 0),
		FilesChangedCount:    asIntDefault(data["files_changed_count"], 0),
		GitEndSHA:            asStr(data["git_end_sha"]),
		PRNumber:             optInt(data["pr_number"]),
		StageTimings:         st,
		ModelAttributions:    ma,
		TokenUsage:           tu,
		ToolCalls:            tc,
		GateChecks:           gc,
		ReviewStats:          rs,
		PreExecutionContext:  pec,
		BacklogSizing:        bs,
		SuccessSignal:        asFloat64(data["success_signal"]),
		Tags:                 asStringSlice(data["tags"]),
		Notes:                asStr(data["notes"]),
	}
	if err := epoch.Validate(); err != nil {
		return TaskTelemetryEpoch{}, err
	}
	return epoch, nil
}

// EpochFromJSON deserializes a TaskTelemetryEpoch from a JSON string.
func EpochFromJSON(raw string) (TaskTelemetryEpoch, error) {
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return TaskTelemetryEpoch{}, err
	}
	if data == nil {
		return TaskTelemetryEpoch{}, errors.New("JSON payload must decode to an object")
	}
	return EpochFromMap(data)
}

func intPtrOrNil(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func optInt(v any) *int {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case int:
		return &val
	case float64:
		i := int(val)
		return &i
	}
	return nil
}

func optFloat64(v any) *float64 {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case float64:
		return &val
	case int:
		f := float64(val)
		return &f
	}
	return nil
}

func asStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asStrDefault(v any, def string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return def
}

func asIntDefault(v any, def int) int {
	switch val := v.(type) {
	case int:
		return val
	case float64:
		return int(val)
	}
	return def
}

func asFloat64(v any) float64 {
	switch val := v.(type) {
	case float64:
		return val
	case int:
		return float64(val)
	}
	return 0.0
}

func asBoolDefault(v any, def bool) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return def
}

func asStringSlice(v any) []string {
	switch arr := v.(type) {
	case []string:
		return arr
	case []any:
		var out []string
		for _, item := range arr {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func asStringIntMap(v any) map[string]int {
	out := make(map[string]int)
	switch m := v.(type) {
	case map[string]int:
		for k, val := range m {
			out[k] = val
		}
	case map[string]any:
		for k, val := range m {
			out[k] = asIntDefault(val, 0)
		}
	}
	return out
}
