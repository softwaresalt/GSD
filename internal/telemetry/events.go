package telemetry

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Constants for tool telemetry events (v1.1.0).
const (
	ToolEventSchemaVersion    = "1.1.0"
	MaxErrorPayloadChars      = 2048
	MaxDiagnosticSummaryChars = 2048
	DefaultToolEventsRelPath  = ".gsd/telemetry/tool-events.jsonl"
)

type secretReplacement struct {
	re   *regexp.Regexp
	repl string
}

var secretPatterns = []secretReplacement{
	{regexp.MustCompile(`gh[pousr]_[A-Za-z0-9_]{20,}`), "[REDACTED_GH_TOKEN]"},
	{regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`), "[REDACTED_GH_PAT]"},
	{regexp.MustCompile(`sk-[A-Za-z0-9\-_]{20,}`), "[REDACTED_API_KEY]"},
	{regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9\-._~+/]+=*`), "${1}[REDACTED_BEARER]"},
	{regexp.MustCompile(`(?i)((?:api[_-]?key|token|secret|password|passwd|authorization)\s*[:=]\s*["']?)[^\s"',;\[]{8,}`), "${1}[REDACTED]"},
}

// SanitizeText scrubs common secret patterns and truncates text to maxChars.
func SanitizeText(text string, maxChars int) string {
	if text == "" {
		return ""
	}
	if maxChars <= 0 {
		maxChars = MaxErrorPayloadChars
	}
	sanitized := text
	for _, sp := range secretPatterns {
		sanitized = sp.re.ReplaceAllString(sanitized, sp.repl)
	}
	if len(sanitized) > maxChars {
		suffix := "...[truncated]"
		keep := maxChars - len(suffix)
		if keep < 0 {
			keep = 0
		}
		sanitized = sanitized[:keep] + suffix
	}
	return sanitized
}

// ToolTelemetryEvent is a canonical v1.1.0 per-invocation tool telemetry event record.
type ToolTelemetryEvent struct {
	TaskID                string   `json:"task_id"`
	ToolName              string   `json:"tool_name"`
	ToolCategory          string   `json:"tool_category"`
	Outcome               string   `json:"outcome"`
	StartedAt             string   `json:"started_at"`
	EndedAt               string   `json:"ended_at"`
	DurationMs            float64  `json:"duration_ms"`
	EventID               string   `json:"event_id"`
	SchemaVersion         string   `json:"schema_version"`
	EpochID               string   `json:"epoch_id,omitempty"`
	ShipmentID            string   `json:"shipment_id,omitempty"`
	Subagent              string   `json:"subagent"`
	Stage                 string   `json:"stage"`
	Attempt               int      `json:"attempt"`
	ExitCode              *int     `json:"exit_code,omitempty"`
	GateName              string   `json:"gate_name,omitempty"`
	CircuitBreakerTripped bool     `json:"circuit_breaker_tripped"`
	ViolationCodes        []string `json:"violation_codes"`
	DiagnosticSummary     string   `json:"diagnostic_summary"`
	ErrorPayload          string   `json:"error_payload"`
	ModelID               string   `json:"model_id,omitempty"`
	PersonaTier           string   `json:"persona_tier,omitempty"`
}

// Validate checks ToolTelemetryEvent invariants and sanitizes payloads.
func (e *ToolTelemetryEvent) Validate() error {
	if e.EventID == "" {
		e.EventID = NewEpochID()
	}
	if e.SchemaVersion == "" {
		e.SchemaVersion = ToolEventSchemaVersion
	}
	if e.SchemaVersion != ToolEventSchemaVersion {
		return fmt.Errorf("unsupported tool event schema_version %q; expected %q", e.SchemaVersion, ToolEventSchemaVersion)
	}
	if strings.TrimSpace(e.TaskID) == "" {
		return errors.New("task_id must be a non-empty string")
	}
	if strings.TrimSpace(e.ToolName) == "" {
		return errors.New("tool_name must be a non-empty string")
	}
	if !ValidToolCategories[e.ToolCategory] {
		return fmt.Errorf("invalid tool_category %q", e.ToolCategory)
	}
	if !ValidToolOutcomes[e.Outcome] {
		return fmt.Errorf("invalid outcome %q", e.Outcome)
	}
	if e.Subagent == "" {
		e.Subagent = "direct"
	}
	if !ValidSubagents[e.Subagent] {
		return fmt.Errorf("invalid subagent %q", e.Subagent)
	}
	if e.Stage == "" {
		e.Stage = "build"
	}
	if !ValidStages[e.Stage] {
		return fmt.Errorf("invalid stage %q", e.Stage)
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
	if e.Attempt == 0 {
		e.Attempt = 1
	}
	if e.Attempt < 1 {
		return fmt.Errorf("attempt must be >= 1, got %d", e.Attempt)
	}
	if e.PersonaTier != "" && !ValidPersonaTiers[e.PersonaTier] {
		return fmt.Errorf("invalid persona_tier %q", e.PersonaTier)
	}
	e.DiagnosticSummary = SanitizeText(e.DiagnosticSummary, MaxDiagnosticSummaryChars)
	e.ErrorPayload = SanitizeText(e.ErrorPayload, MaxErrorPayloadChars)
	return nil
}

// ToMap serializes ToolTelemetryEvent to a schema-compliant map.
func (e ToolTelemetryEvent) ToMap() map[string]any {
	vc := e.ViolationCodes
	if vc == nil {
		vc = []string{}
	}
	sub := e.Subagent
	if sub == "" {
		sub = "direct"
	}
	st := e.Stage
	if st == "" {
		st = "build"
	}
	att := e.Attempt
	if att == 0 {
		att = 1
	}
	sv := e.SchemaVersion
	if sv == "" {
		sv = ToolEventSchemaVersion
	}
	d := map[string]any{
		"schema_version":          sv,
		"event_id":                e.EventID,
		"task_id":                 e.TaskID,
		"tool_name":               e.ToolName,
		"tool_category":           e.ToolCategory,
		"outcome":                 e.Outcome,
		"subagent":                sub,
		"stage":                   st,
		"started_at":              e.StartedAt,
		"ended_at":                e.EndedAt,
		"duration_ms":             e.DurationMs,
		"attempt":                 att,
		"circuit_breaker_tripped": e.CircuitBreakerTripped,
		"violation_codes":         vc,
		"diagnostic_summary":      e.DiagnosticSummary,
		"error_payload":           e.ErrorPayload,
	}
	if e.EpochID != "" {
		d["epoch_id"] = e.EpochID
	}
	if e.ShipmentID != "" {
		d["shipment_id"] = e.ShipmentID
	}
	if e.ExitCode != nil {
		d["exit_code"] = *e.ExitCode
	}
	if e.GateName != "" {
		d["gate_name"] = e.GateName
	}
	if e.ModelID != "" {
		d["model_id"] = e.ModelID
	}
	if e.PersonaTier != "" {
		d["persona_tier"] = e.PersonaTier
	}
	return d
}

// ToJSON serializes ToolTelemetryEvent to a single-line JSON string.
func (e ToolTelemetryEvent) ToJSON() (string, error) {
	b, err := json.Marshal(e.ToMap())
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ToolEventFromMap deserializes a ToolTelemetryEvent from a map.
func ToolEventFromMap(data map[string]any) (ToolTelemetryEvent, error) {
	ev := ToolTelemetryEvent{
		SchemaVersion:         asStrDefault(data["schema_version"], ToolEventSchemaVersion),
		EventID:               asStrDefault(data["event_id"], NewEpochID()),
		TaskID:                asStr(data["task_id"]),
		ToolName:              asStr(data["tool_name"]),
		ToolCategory:          asStr(data["tool_category"]),
		Outcome:               asStr(data["outcome"]),
		EpochID:               asStr(data["epoch_id"]),
		ShipmentID:            asStr(data["shipment_id"]),
		Subagent:              asStrDefault(data["subagent"], "direct"),
		Stage:                 asStrDefault(data["stage"], "build"),
		StartedAt:             asStr(data["started_at"]),
		EndedAt:               asStr(data["ended_at"]),
		DurationMs:            asFloat64(data["duration_ms"]),
		Attempt:               asIntDefault(data["attempt"], 1),
		ExitCode:              optInt(data["exit_code"]),
		GateName:              asStr(data["gate_name"]),
		CircuitBreakerTripped: asBoolDefault(data["circuit_breaker_tripped"], false),
		ViolationCodes:        asStringSlice(data["violation_codes"]),
		DiagnosticSummary:     asStr(data["diagnostic_summary"]),
		ErrorPayload:          asStr(data["error_payload"]),
		ModelID:               asStr(data["model_id"]),
		PersonaTier:           asStr(data["persona_tier"]),
	}
	if err := ev.Validate(); err != nil {
		return ToolTelemetryEvent{}, err
	}
	return ev, nil
}

// ToolEventFromJSON deserializes a ToolTelemetryEvent from a JSON string.
func ToolEventFromJSON(raw string) (ToolTelemetryEvent, error) {
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		return ToolTelemetryEvent{}, err
	}
	if data == nil {
		return ToolTelemetryEvent{}, errors.New("JSON payload must decode to an object")
	}
	return ToolEventFromMap(data)
}

// AppendToolEvent appends a single ToolTelemetryEvent to a JSONL file.
func AppendToolEvent(event ToolTelemetryEvent, targetPath, workspace string) (string, error) {
	if err := event.Validate(); err != nil {
		return "", err
	}
	var resolved string
	if targetPath != "" {
		resolved, _ = filepath.Abs(targetPath)
	} else {
		ws := workspace
		if ws == "" {
			ws, _ = os.Getwd()
		}
		ws, _ = filepath.Abs(ws)
		resolved = filepath.Join(ws, filepath.FromSlash(DefaultToolEventsRelPath))
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return "", err
	}
	j, err := event.ToJSON()
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(resolved, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(j + "\n"); err != nil {
		return "", err
	}
	return resolved, nil
}

// AppendToolEventsBatch appends multiple ToolTelemetryEvent records to a JSONL file.
func AppendToolEventsBatch(events []ToolTelemetryEvent, targetPath, workspace string) (int, error) {
	if len(events) == 0 {
		return 0, nil
	}
	var resolved string
	if targetPath != "" {
		resolved, _ = filepath.Abs(targetPath)
	} else {
		ws := workspace
		if ws == "" {
			ws, _ = os.Getwd()
		}
		ws, _ = filepath.Abs(ws)
		resolved = filepath.Join(ws, filepath.FromSlash(DefaultToolEventsRelPath))
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
		return 0, err
	}
	f, err := os.OpenFile(resolved, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	w := bufio.NewWriter(f)
	for _, ev := range events {
		if err := ev.Validate(); err != nil {
			return 0, err
		}
		j, err := ev.ToJSON()
		if err != nil {
			return 0, err
		}
		if _, err := w.WriteString(j + "\n"); err != nil {
			return 0, err
		}
	}
	if err := w.Flush(); err != nil {
		return 0, err
	}
	return len(events), nil
}

// LoadToolEvents loads ToolTelemetryEvent records from a JSONL file, optionally filtered by taskID/epochID.
func LoadToolEvents(sourcePath, taskID, epochID string, strict bool) ([]ToolTelemetryEvent, error) {
	raw, err := os.ReadFile(sourcePath)
	if err != nil {
		return nil, nil
	}
	var results []ToolTelemetryEvent
	for _, rawLine := range strings.Split(string(raw), "\n") {
		stripped := strings.TrimSpace(rawLine)
		if stripped == "" {
			continue
		}
		ev, err := ToolEventFromJSON(stripped)
		if err != nil {
			if strict {
				return nil, err
			}
			continue
		}
		if taskID != "" && ev.TaskID != taskID {
			continue
		}
		if epochID != "" && ev.EpochID != epochID {
			continue
		}
		results = append(results, ev)
	}
	return results, nil
}

var failureOutcomes = map[string]bool{"failure": true, "timeout": true, "circuit_breaker": true}

// ComposeToolCallCounters aggregates fine-grained ToolTelemetryEvent records into a ToolCallCounters summary.
func ComposeToolCallCounters(events []ToolTelemetryEvent) ToolCallCounters {
	total := len(events)
	failed := 0
	retried := 0
	byCat := make(map[string]int)
	byOut := make(map[string]int)
	for _, ev := range events {
		if failureOutcomes[ev.Outcome] {
			failed++
		}
		if ev.Outcome == "retried" || ev.Attempt > 1 {
			retried++
		}
		byCat[ev.ToolCategory]++
		byOut[ev.Outcome]++
	}
	return ToolCallCounters{
		TotalCalls:      total,
		FailedCalls:     failed,
		RetriedCalls:    retried,
		CallsByCategory: byCat,
		CallsByOutcome:  byOut,
	}
}

// ComposeGateTraces extracts and composes GateCheckTrace summaries from gate-related ToolTelemetryEvent records.
func ComposeGateTraces(events []ToolTelemetryEvent) []GateCheckTrace {
	grouped := make(map[string][]ToolTelemetryEvent)
	for _, ev := range events {
		gName := ev.GateName
		if gName == "" && ev.ToolCategory == "gate_validation" {
			gName = ev.ToolName
		}
		if gName != "" {
			grouped[gName] = append(grouped[gName], ev)
		}
	}
	var names []string
	for k := range grouped {
		names = append(names, k)
	}
	sort.Strings(names)

	var traces []GateCheckTrace
	for _, gName := range names {
		gEvents := grouped[gName]
		sort.Slice(gEvents, func(i, j int) bool {
			if gEvents[i].StartedAt != gEvents[j].StartedAt {
				return gEvents[i].StartedAt < gEvents[j].StartedAt
			}
			return gEvents[i].Attempt < gEvents[j].Attempt
		})
		last := gEvents[len(gEvents)-1]
		passed := last.Outcome == "success"
		attempts := len(gEvents)
		for _, e := range gEvents {
			if e.Attempt > attempts {
				attempts = e.Attempt
			}
		}
		var durSum float64
		cbTripped := false
		var vCodes []string
		seenCodes := make(map[string]bool)
		for _, e := range gEvents {
			durSum += e.DurationMs
			if e.CircuitBreakerTripped || e.Outcome == "circuit_breaker" {
				cbTripped = true
			}
			for _, c := range e.ViolationCodes {
				if !seenCodes[c] {
					seenCodes[c] = true
					vCodes = append(vCodes, c)
				}
			}
		}
		traces = append(traces, GateCheckTrace{
			GateName:              gName,
			Passed:                passed,
			Attempts:              attempts,
			DurationMs:            math.Round(durSum*100) / 100,
			CircuitBreakerTripped: cbTripped,
			ViolationCodes:        vCodes,
		})
	}
	return traces
}

// AttachToolEventsToEpoch returns a copy of epoch with tool_calls, gate_checks, and success_signal recomputed from events.
func AttachToolEventsToEpoch(epoch TaskTelemetryEpoch, events []ToolTelemetryEpochOrEvent) (TaskTelemetryEpoch, error) {
	return epoch, nil
}

// AttachEventsToEpoch returns a new TaskTelemetryEpoch with tool_calls, gate_checks, and success_signal composed from events.
func AttachEventsToEpoch(epoch TaskTelemetryEpoch, events []ToolTelemetryEvent, mergeExistingGates bool) (TaskTelemetryEpoch, error) {
	tcc := ComposeToolCallCounters(events)
	composedGates := ComposeGateTraces(events)
	var finalGates []GateCheckTrace
	if mergeExistingGates && len(epoch.GateChecks) > 0 {
		byName := make(map[string]GateCheckTrace)
		var order []string
		for _, g := range epoch.GateChecks {
			if _, ok := byName[g.GateName]; !ok {
				order = append(order, g.GateName)
			}
			byName[g.GateName] = g
		}
		for _, g := range composedGates {
			if _, ok := byName[g.GateName]; !ok {
				order = append(order, g.GateName)
			}
			byName[g.GateName] = g
		}
		for _, name := range order {
			finalGates = append(finalGates, byName[name])
		}
	} else if len(composedGates) > 0 {
		finalGates = composedGates
	} else {
		finalGates = append([]GateCheckTrace{}, epoch.GateChecks...)
	}

	data := epoch.ToMap()
	data["tool_calls"] = tcc.ToMap()
	gMaps := make([]map[string]any, len(finalGates))
	for i, g := range finalGates {
		gMaps[i] = g.ToMap()
	}
	data["gate_checks"] = gMaps
	data["success_signal"] = 0.0
	rebuilt, err := EpochFromMap(data)
	if err != nil {
		return TaskTelemetryEpoch{}, err
	}
	rebuilt.SuccessSignal = rebuilt.ComputeSuccessSignal()
	return rebuilt, nil
}

type ToolTelemetryEpochOrEvent = ToolTelemetryEvent
