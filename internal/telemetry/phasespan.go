package telemetry

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/ops"
)

const (
	// PhaseSpanSchemaVersion is the canonical schema version for R1 phase span JSONL records.
	PhaseSpanSchemaVersion = "1.0.0"
	// DefaultPhaseSpansRelPath is the default workspace-relative path for R1 phase spans.
	DefaultPhaseSpansRelPath = ".gsd/telemetry/phase-spans.jsonl"
	// UnknownMetricValue is recorded explicitly when CPU or token measurements are unavailable.
	UnknownMetricValue = "unknown"
)

// PhaseName enumerates the 10 canonical execution phases for R1 phase spans.
type PhaseName string

const (
	PhaseIntake         PhaseName = "intake"
	PhasePlanning       PhaseName = "planning"
	PhaseHarness        PhaseName = "harness"
	PhaseImplementation PhaseName = "implementation"
	PhaseTests          PhaseName = "tests"
	PhaseReviews        PhaseName = "reviews"
	PhaseRemediation    PhaseName = "remediation"
	PhaseCoordination   PhaseName = "coordination"
	PhaseBlocked        PhaseName = "blocked"
	PhaseSuspended      PhaseName = "suspended"
)

// ValidPhaseNames lists all valid R1 phase names.
var ValidPhaseNames = map[PhaseName]bool{
	PhaseIntake:         true,
	PhasePlanning:       true,
	PhaseHarness:        true,
	PhaseImplementation: true,
	PhaseTests:          true,
	PhaseReviews:        true,
	PhaseRemediation:    true,
	PhaseCoordination:   true,
	PhaseBlocked:        true,
	PhaseSuspended:      true,
}

// PhaseSpan represents a single machine-readable UTC phase or command/reviewer span.
type PhaseSpan struct {
	SchemaVersion        string    `json:"schema_version"`
	SpanID               string    `json:"span_id"`
	TrancheID            string    `json:"tranche_id,omitempty"`
	ShipmentID           string    `json:"shipment_id,omitempty"`
	TaskID               string    `json:"task_id,omitempty"`
	Phase                PhaseName `json:"phase"`
	CommandOrReviewerID  string    `json:"command_or_reviewer_id"`
	HeadSHA              string    `json:"head_sha"`
	Scope                string    `json:"scope"`
	StartedAtUTC         string    `json:"started_at_utc"`
	EndedAtUTC           string    `json:"ended_at_utc"`
	DurationMs           int64     `json:"duration_ms"`
	ActiveCPUMs          any       `json:"active_cpu_ms"`
	TokenCount           any       `json:"token_count"`
	WallClockIsActiveCPU bool      `json:"wall_clock_is_active_cpu"`
	OverlapsTaskWindow   bool      `json:"overlaps_task_window,omitempty"`
}

// TranchePhaseValidationReport summarizes contiguous phase accounting for a tranche.
type TranchePhaseValidationReport struct {
	TrancheDurationMs    int64 `json:"tranche_duration_ms"`
	ContiguousSpanCount  int   `json:"contiguous_span_count"`
	ContiguousTotalMs    int64 `json:"contiguous_total_ms"`
	TaskWindowSpanCount  int   `json:"task_window_span_count"`
	TaskWindowExcludedMs int64 `json:"task_window_excluded_ms"`
	OverlapMs            int64 `json:"overlap_ms"`
	GapMs                int64 `json:"gap_ms"`
}

var testHookBeforePhaseSpanDirWalk func(wsAbs, relParent string)

func parseStrictUTCTimestamp(ts string) (time.Time, error) {
	if !strings.HasSuffix(ts, "Z") {
		return time.Time{}, fmt.Errorf("timestamp %q must use UTC 'Z' suffix", ts)
	}
	parsed, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse UTC timestamp %q: %w", ts, err)
	}
	return parsed.UTC(), nil
}

func isValidCommitHexSHA(sha string) bool {
	if len(sha) != 40 && len(sha) != 64 {
		return false
	}
	_, err := hex.DecodeString(sha)
	return err == nil
}

func normalizeOptionalMetric(val any) any {
	if val == nil {
		return UnknownMetricValue
	}
	if s, ok := val.(string); ok && strings.TrimSpace(s) == "" {
		return UnknownMetricValue
	}
	return val
}

func validateMeasuredOrUnknown(name string, val any) error {
	switch v := val.(type) {
	case nil:
		return fmt.Errorf("%s must be non-negative number or %q", name, UnknownMetricValue)
	case string:
		if v != UnknownMetricValue {
			return fmt.Errorf("%s string value %q must be %q", name, v, UnknownMetricValue)
		}
		return nil
	case int:
		if v < 0 {
			return fmt.Errorf("%s must be non-negative, got %d", name, v)
		}
		return nil
	case int64:
		if v < 0 {
			return fmt.Errorf("%s must be non-negative, got %d", name, v)
		}
		return nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return fmt.Errorf("%s must be finite non-negative, got %v", name, v)
		}
		return nil
	case json.Number:
		f, err := v.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
			return fmt.Errorf("%s must be non-negative json number, got %q", name, v)
		}
		return nil
	default:
		return fmt.Errorf("%s has unsupported metric type %T", name, val)
	}
}

func (s PhaseSpan) withDefaults() PhaseSpan {
	if strings.TrimSpace(s.SchemaVersion) == "" {
		s.SchemaVersion = PhaseSpanSchemaVersion
	}
	s.ActiveCPUMs = normalizeOptionalMetric(s.ActiveCPUMs)
	s.TokenCount = normalizeOptionalMetric(s.TokenCount)
	return s
}

// Validate checks all R1 invariants on a PhaseSpan.
func (s PhaseSpan) Validate() error {
	if s.SchemaVersion != PhaseSpanSchemaVersion {
		return fmt.Errorf("unsupported phase span schema_version %q (want %q)", s.SchemaVersion, PhaseSpanSchemaVersion)
	}
	if strings.TrimSpace(s.SpanID) == "" {
		return errors.New("phase span span_id is required")
	}
	if !ValidPhaseNames[s.Phase] {
		return fmt.Errorf("invalid phase %q", s.Phase)
	}
	if strings.TrimSpace(s.CommandOrReviewerID) == "" {
		return errors.New("phase span command_or_reviewer_id is required")
	}
	if !isValidCommitHexSHA(s.HeadSHA) {
		return fmt.Errorf("phase span head_sha %q must be 40 or 64 hex characters", s.HeadSHA)
	}
	if strings.TrimSpace(s.Scope) == "" {
		return errors.New("phase span scope is required")
	}
	start, err := parseStrictUTCTimestamp(s.StartedAtUTC)
	if err != nil {
		return fmt.Errorf("started_at_utc: %w", err)
	}
	end, err := parseStrictUTCTimestamp(s.EndedAtUTC)
	if err != nil {
		return fmt.Errorf("ended_at_utc: %w", err)
	}
	if end.Before(start) {
		return fmt.Errorf("ended_at_utc (%s) precedes started_at_utc (%s)", s.EndedAtUTC, s.StartedAtUTC)
	}
	expectedDurMs := end.Sub(start).Milliseconds()
	if s.DurationMs != expectedDurMs {
		return fmt.Errorf("duration_ms %d does not match timestamp delta %d", s.DurationMs, expectedDurMs)
	}
	if s.WallClockIsActiveCPU {
		return errors.New("wall_clock_is_active_cpu must be false; wall-clock elapsed time cannot be reported as active CPU")
	}
	if err := validateMeasuredOrUnknown("active_cpu_ms", s.ActiveCPUMs); err != nil {
		return err
	}
	if err := validateMeasuredOrUnknown("token_count", s.TokenCount); err != nil {
		return err
	}
	return nil
}

// ValidateContiguousPhaseSpans verifies that contiguous non-overlapping phases cover
// [trancheStartUTC, trancheEndUTC] with zero overlap and zero gap while excluding
// OverlapsTaskWindow task markers from contiguous phase totals.
func ValidateContiguousPhaseSpans(spans []PhaseSpan, trancheStartUTC, trancheEndUTC string) (TranchePhaseValidationReport, error) {
	var report TranchePhaseValidationReport
	tStart, err := parseStrictUTCTimestamp(trancheStartUTC)
	if err != nil {
		return report, fmt.Errorf("tranche_start_utc: %w", err)
	}
	tEnd, err := parseStrictUTCTimestamp(trancheEndUTC)
	if err != nil {
		return report, fmt.Errorf("tranche_end_utc: %w", err)
	}
	if tEnd.Before(tStart) {
		return report, fmt.Errorf("tranche_end_utc (%s) precedes tranche_start_utc (%s)", trancheEndUTC, trancheStartUTC)
	}
	if len(spans) == 0 {
		return report, errors.New("no phase spans provided")
	}

	type parsedSpan struct {
		span  PhaseSpan
		start time.Time
		end   time.Time
	}
	var contiguous []parsedSpan
	for i, sp := range spans {
		sp = sp.withDefaults()
		if err := sp.Validate(); err != nil {
			return report, fmt.Errorf("span[%d] (%s): %w", i, sp.SpanID, err)
		}
		st, _ := parseStrictUTCTimestamp(sp.StartedAtUTC)
		en, _ := parseStrictUTCTimestamp(sp.EndedAtUTC)
		if sp.OverlapsTaskWindow {
			report.TaskWindowSpanCount++
			report.TaskWindowExcludedMs += sp.DurationMs
			continue
		}
		contiguous = append(contiguous, parsedSpan{span: sp, start: st, end: en})
	}
	if len(contiguous) == 0 {
		return report, errors.New("no contiguous phase spans found (only task-window markers present)")
	}

	sort.Slice(contiguous, func(i, j int) bool {
		if !contiguous[i].start.Equal(contiguous[j].start) {
			return contiguous[i].start.Before(contiguous[j].start)
		}
		return contiguous[i].end.Before(contiguous[j].end)
	})

	trancheDurMs := tEnd.Sub(tStart).Milliseconds()
	report.TrancheDurationMs = trancheDurMs
	report.ContiguousSpanCount = len(contiguous)

	if contiguous[0].start.Before(tStart) {
		return report, fmt.Errorf("first contiguous phase %s starts before tranche_start_utc", contiguous[0].span.SpanID)
	}
	if contiguous[0].start.After(tStart) {
		gap := contiguous[0].start.Sub(tStart).Milliseconds()
		report.GapMs = gap
		return report, fmt.Errorf("leading gap of %dms before first contiguous phase %s", gap, contiguous[0].span.SpanID)
	}

	var totalMs int64
	totalMs += contiguous[0].span.DurationMs
	for i := 1; i < len(contiguous); i++ {
		prev := contiguous[i-1]
		cur := contiguous[i]
		if cur.start.Before(prev.end) {
			overlap := prev.end.Sub(cur.start).Milliseconds()
			report.OverlapMs = overlap
			return report, fmt.Errorf("phase overlap of %dms between %s and %s", overlap, prev.span.SpanID, cur.span.SpanID)
		}
		if cur.start.After(prev.end) {
			gap := cur.start.Sub(prev.end).Milliseconds()
			report.GapMs = gap
			return report, fmt.Errorf("phase gap of %dms between %s and %s", gap, prev.span.SpanID, cur.span.SpanID)
		}
		totalMs += cur.span.DurationMs
	}

	last := contiguous[len(contiguous)-1]
	if last.end.Before(tEnd) {
		gap := tEnd.Sub(last.end).Milliseconds()
		report.GapMs = gap
		return report, fmt.Errorf("trailing gap of %dms after last contiguous phase %s", gap, last.span.SpanID)
	}
	if last.end.After(tEnd) {
		return report, fmt.Errorf("last contiguous phase %s ends after tranche_end_utc", last.span.SpanID)
	}
	report.ContiguousTotalMs = totalMs
	if totalMs != trancheDurMs {
		return report, fmt.Errorf("contiguous phase total %dms != tranche duration %dms", totalMs, trancheDurMs)
	}
	return report, nil
}

func ensureContainedParentDirs(wsAbs, relParent string) error {
	if testHookBeforePhaseSpanDirWalk != nil {
		testHookBeforePhaseSpanDirWalk(wsAbs, relParent)
	}
	wsRoot, err := os.OpenRoot(wsAbs)
	if err != nil {
		return fmt.Errorf("%w: open workspace root: %v", ops.ErrPathEscape, err)
	}
	defer func() { _ = wsRoot.Close() }()

	if relParent == "" || relParent == "." {
		return nil
	}
	curRoot := wsRoot
	defer func() {
		if curRoot != nil && curRoot != wsRoot {
			_ = curRoot.Close()
		}
	}()

	for _, seg := range strings.Split(filepath.ToSlash(relParent), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: invalid parent segment %q", ops.ErrPathEscape, seg)
		}
		if mkErr := curRoot.Mkdir(seg, 0o755); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
			return fmt.Errorf("%w: mkdir %s: %v", ops.ErrPathEscape, seg, mkErr)
		}
		preSt, lerr := curRoot.Lstat(seg)
		if lerr != nil {
			return fmt.Errorf("%w: lstat %s: %v", ops.ErrPathEscape, seg, lerr)
		}
		if !preSt.IsDir() || preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("%w: ancestor %s is not a regular directory", ops.ErrPathEscape, seg)
		}
		nextRoot, oerr := curRoot.OpenRoot(seg)
		if oerr != nil {
			return fmt.Errorf("%w: open root %s: %v", ops.ErrPathEscape, seg, oerr)
		}
		dotStat, dotErr := nextRoot.Stat(".")
		postSt, postErr := curRoot.Lstat(seg)
		if dotErr != nil || postErr != nil ||
			!dotStat.IsDir() || !postSt.IsDir() || postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
			!os.SameFile(preSt, dotStat) || !os.SameFile(dotStat, postSt) {
			_ = nextRoot.Close()
			return fmt.Errorf("%w: ancestor directory identity mismatch on %s", ops.ErrPathEscape, seg)
		}
		if curRoot != wsRoot {
			_ = curRoot.Close()
		}
		curRoot = nextRoot
	}
	return nil
}

// AppendPhaseSpan validates span and appends it as an LF-normalized JSONL line
// under workspace-contained relPath using handle-confined parent directory creation and CASWriteWithBackoff.
func AppendPhaseSpan(ctx context.Context, workspace, relPath string, span PhaseSpan) error {
	if strings.TrimSpace(relPath) == "" {
		relPath = DefaultPhaseSpansRelPath
	}
	span = span.withDefaults()
	if err := span.Validate(); err != nil {
		return err
	}
	wsAbs, err := ops.ResolveContainedPath(workspace, ".")
	if err != nil {
		return err
	}
	resolvedPath, err := ops.ResolveContainedPath(wsAbs, relPath)
	if err != nil {
		return err
	}
	relFromWS, err := filepath.Rel(wsAbs, resolvedPath)
	if err != nil || relFromWS == "." || relFromWS == ".." || strings.HasPrefix(relFromWS, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %q", ops.ErrPathEscape, relPath)
	}
	relSlash := filepath.ToSlash(relFromWS)
	relParent := filepath.ToSlash(filepath.Dir(relFromWS))
	if err := ensureContainedParentDirs(wsAbs, relParent); err != nil {
		return err
	}
	line, err := json.Marshal(span)
	if err != nil {
		return err
	}
	_, err = ops.CASWriteWithBackoff(ctx, wsAbs, relSlash, ops.CASBackoffConfig{}, func(pre ops.FilePreState) ([]byte, error) {
		var buf bytes.Buffer
		if pre.Exists && len(pre.RawBytes) > 0 {
			norm := bytes.ReplaceAll(pre.RawBytes, []byte("\r\n"), []byte("\n"))
			buf.Write(norm)
			if !bytes.HasSuffix(norm, []byte("\n")) {
				buf.WriteByte('\n')
			}
		}
		buf.Write(line)
		buf.WriteByte('\n')
		return buf.Bytes(), nil
	})
	return err
}

// LoadPhaseSpans reads and validates phase span JSONL records from workspace-contained relPath.
func LoadPhaseSpans(workspace, relPath string) ([]PhaseSpan, error) {
	if strings.TrimSpace(relPath) == "" {
		relPath = DefaultPhaseSpansRelPath
	}
	wsAbs, err := ops.ResolveContainedPath(workspace, ".")
	if err != nil {
		return nil, err
	}
	resolvedPath, err := ops.ResolveContainedPath(wsAbs, relPath)
	if err != nil {
		return nil, err
	}
	relFromWS, err := filepath.Rel(wsAbs, resolvedPath)
	if err != nil || relFromWS == "." || relFromWS == ".." || strings.HasPrefix(relFromWS, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("%w: %q", ops.ErrPathEscape, relPath)
	}
	raw, _, err := ops.ReadContainedReviewFile(wsAbs, filepath.ToSlash(relFromWS), 64<<20)
	if err != nil {
		return nil, err
	}
	var spans []PhaseSpan
	for idx, rawLine := range bytes.Split(raw, []byte("\n")) {
		trimmed := bytes.TrimSpace(rawLine)
		if len(trimmed) == 0 {
			continue
		}
		var sp PhaseSpan
		if err := json.Unmarshal(trimmed, &sp); err != nil {
			return nil, fmt.Errorf("parse phase span line %d: %w", idx+1, err)
		}
		if err := sp.Validate(); err != nil {
			return nil, fmt.Errorf("invalid phase span line %d: %w", idx+1, err)
		}
		spans = append(spans, sp)
	}
	return spans, nil
}
