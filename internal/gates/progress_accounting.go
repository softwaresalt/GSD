package gates

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ProgressReportSchemaVersion identifies the progress-accounting report.
const ProgressReportSchemaVersion = "1.0.0"

// TaskOriginKind separates release deliverables from repair/support overhead.
type TaskOriginKind string

// Task-origin kinds.
const (
	OriginDeliverable     TaskOriginKind = "original_deliverable"
	OriginSupportOrRepair TaskOriginKind = "support_or_repair"
)

// TrackedProgressItem is one done/not-done shipment task with immutable origin.
type TrackedProgressItem struct {
	ID     string         `json:"id"`
	Origin TaskOriginKind `json:"origin"`
	Done   bool           `json:"done"`
}

// BlockerRecord is one critical-path blocker start marker.
type BlockerRecord struct {
	ID           string    `json:"id"`
	OpenedAtUTC  time.Time `json:"opened_at_utc"`
	CriticalPath bool      `json:"critical_path,omitempty"`
	Description  string    `json:"description,omitempty"`
}

// BlockerAgeEntry reports the exact age of one unresolved blocker.
type BlockerAgeEntry struct {
	ID          string    `json:"id"`
	AgeSeconds  int64     `json:"age_seconds"`
	OpenedAtUTC time.Time `json:"opened_at_utc"`
	Description string    `json:"description,omitempty"`
}

// RemainingBudgets captures retry/review budget after the current task.
type RemainingBudgets struct {
	BuildAttemptsRemaining  int `json:"build_attempts_remaining,omitempty"`
	RepairAttemptsRemaining int `json:"repair_attempts_remaining,omitempty"`
	ReviewCyclesRemaining   int `json:"review_cycles_remaining,omitempty"`
	RetryBudgetRemaining    int `json:"retry_budget_remaining,omitempty"`
}

// ProgressReportInput is the raw, bounded progress state.
type ProgressReportInput struct {
	Items              []TrackedProgressItem `json:"items,omitempty"`
	Blockers           []BlockerRecord       `json:"blockers,omitempty"`
	Budgets            RemainingBudgets      `json:"budgets,omitempty"`
	NextConcreteAction string                `json:"next_concrete_action,omitempty"`
}

// ProgressReport keeps deliverable completion distinct from support overhead.
type ProgressReport struct {
	SchemaVersion                 string            `json:"schema_version"`
	OriginalDeliverablesDone      string            `json:"original_deliverables_done"`
	OriginalDeliverablesCount     int               `json:"original_deliverables_count"`
	OriginalDeliverablesCompleted int               `json:"original_deliverables_completed"`
	OriginalDeliverablesPct       float64           `json:"original_deliverables_pct"`
	SupportOrRepairTasksDone      string            `json:"support_or_repair_tasks_done"`
	AggregateShipmentTasksDone    string            `json:"aggregate_shipment_tasks_done"`
	FeatureComplete               bool              `json:"feature_complete"`
	CriticalPathBlockers          []BlockerAgeEntry `json:"critical_path_blockers,omitempty"`
	MaxBlockerAgeSeconds          int64             `json:"max_blocker_age_seconds"`
	Budgets                       RemainingBudgets  `json:"budgets,omitempty"`
	NextConcreteAction            string            `json:"next_concrete_action,omitempty"`
}

// Progress accounting errors.
var (
	ErrMissingNextConcreteAction     = errors.New("progress accounting: missing next concrete action")
	ErrMisleadingAggregateCompletion = errors.New("progress accounting: misleading aggregate completion claim")
)

var progressRatioRE = regexp.MustCompile(`(?i)\b([0-9]+)\s*/\s*([0-9]+)\b`)

// BuildProgressReport validates origin classes and computes independent
// deliverable/support/aggregate completion views.
func BuildProgressReport(nowUTC time.Time, in ProgressReportInput) (ProgressReport, error) {
	report := ProgressReport{
		SchemaVersion:      ProgressReportSchemaVersion,
		Budgets:            in.Budgets,
		NextConcreteAction: strings.TrimSpace(in.NextConcreteAction),
	}
	originalDone, originalCount, supportDone, supportCount := 0, 0, 0, 0
	aggregateDone := 0
	for index, item := range in.Items {
		switch item.Origin {
		case OriginDeliverable:
			originalCount++
			if item.Done {
				originalDone++
			}
		case OriginSupportOrRepair:
			supportCount++
			if item.Done {
				supportDone++
			}
		default:
			return report, fmt.Errorf("progress item %d %q has invalid origin %q", index, item.ID, item.Origin)
		}
		if item.Done {
			aggregateDone++
		}
	}
	report.OriginalDeliverablesCount = originalCount
	report.OriginalDeliverablesCompleted = originalDone
	report.OriginalDeliverablesDone = fmt.Sprintf("%d/%d", originalDone, originalCount)
	if originalCount > 0 {
		report.OriginalDeliverablesPct = 100 * float64(originalDone) / float64(originalCount)
	}
	report.SupportOrRepairTasksDone = fmt.Sprintf("%d/%d", supportDone, supportCount)
	report.AggregateShipmentTasksDone = fmt.Sprintf("%d/%d", aggregateDone, len(in.Items))

	for index, blocker := range in.Blockers {
		if !blocker.CriticalPath {
			continue
		}
		if blocker.OpenedAtUTC.IsZero() {
			return report, fmt.Errorf("blocker %d has no opened_at_utc", index)
		}
		if blocker.OpenedAtUTC.After(nowUTC) {
			return report, fmt.Errorf("blocker %q opened after report time", blocker.ID)
		}
		age := int64(nowUTC.Sub(blocker.OpenedAtUTC) / time.Second)
		if age > report.MaxBlockerAgeSeconds {
			report.MaxBlockerAgeSeconds = age
		}
		report.CriticalPathBlockers = append(report.CriticalPathBlockers, BlockerAgeEntry{
			ID: blocker.ID, AgeSeconds: age, OpenedAtUTC: blocker.OpenedAtUTC.UTC(),
			Description: blocker.Description,
		})
	}
	report.FeatureComplete = originalCount > 0 && originalDone == originalCount && len(report.CriticalPathBlockers) == 0
	if (!report.FeatureComplete || len(report.CriticalPathBlockers) > 0) && report.NextConcreteAction == "" {
		return report, ErrMissingNextConcreteAction
	}
	return report, nil
}

// ValidateFeatureCompletionClaim refuses aggregate-ratio substitution while
// original deliverables or critical-path blockers remain unresolved.
func ValidateFeatureCompletionClaim(report ProgressReport, claimedPct *float64, proseSummary string) error {
	if report.FeatureComplete {
		return nil
	}
	aggregatePct, hasAggregatePct := progressAggregatePercent(report.AggregateShipmentTasksDone)
	const epsilon = 1e-6
	aggregateDiffers := hasAggregatePct &&
		math.Abs(aggregatePct-report.OriginalDeliverablesPct) > epsilon
	if claimedPct != nil {
		if math.IsNaN(*claimedPct) || math.IsInf(*claimedPct, 0) || *claimedPct < 0 || *claimedPct > 100 {
			return ErrMisleadingAggregateCompletion
		}
		if *claimedPct >= 100-epsilon {
			return ErrMisleadingAggregateCompletion
		}
		if *claimedPct > report.OriginalDeliverablesPct+epsilon {
			return ErrMisleadingAggregateCompletion
		}
		if aggregateDiffers && math.Abs(*claimedPct-aggregatePct) <= epsilon {
			return ErrMisleadingAggregateCompletion
		}
	}
	lower := strings.ToLower(strings.TrimSpace(proseSummary))
	if lower == "" {
		return nil
	}
	if strings.Contains(lower, "100%") || strings.Contains(lower, "100 percent") ||
		strings.Contains(lower, "feature complete") || strings.Contains(lower, "fully complete") {
		return ErrMisleadingAggregateCompletion
	}
	normalizedAggregate := strings.ReplaceAll(report.AggregateShipmentTasksDone, " ", "")
	compact := strings.ReplaceAll(lower, " ", "")
	if aggregateDiffers && normalizedAggregate != "" && strings.Contains(compact, normalizedAggregate) {
		return ErrMisleadingAggregateCompletion
	}
	for _, match := range progressRatioRE.FindAllStringSubmatch(lower, -1) {
		done, doneErr := strconv.Atoi(match[1])
		total, totalErr := strconv.Atoi(match[2])
		if doneErr == nil && totalErr == nil && total > 0 {
			pct := 100 * float64(done) / float64(total)
			if aggregateDiffers && math.Abs(pct-aggregatePct) <= epsilon {
				return ErrMisleadingAggregateCompletion
			}
		}
	}
	return nil
}

func progressAggregatePercent(ratio string) (float64, bool) {
	parts := strings.Split(strings.TrimSpace(ratio), "/")
	if len(parts) != 2 {
		return 0, false
	}
	done, doneErr := strconv.Atoi(parts[0])
	total, totalErr := strconv.Atoi(parts[1])
	if doneErr != nil || totalErr != nil || total <= 0 {
		return 0, false
	}
	return 100 * float64(done) / float64(total), true
}
