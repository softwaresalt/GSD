package gates

import (
	"errors"
	"testing"
	"time"
)

func TestProgressAccounting(t *testing.T) {
	const marker = "240.008-T:TestProgressAccounting"
	now := time.Date(2026, 11, 22, 21, 0, 0, 0, time.UTC)
	items := []TrackedProgressItem{}
	for i := 0; i < 7; i++ {
		items = append(items, TrackedProgressItem{ID: string(rune('a' + i)), Origin: OriginDeliverable, Done: i < 2})
	}
	for i := 0; i < 7; i++ {
		items = append(items, TrackedProgressItem{ID: string(rune('k' + i)), Origin: OriginSupportOrRepair, Done: true})
	}
	report, err := BuildProgressReport(now, ProgressReportInput{
		Items: items, Blockers: []BlockerRecord{
			{ID: "blocker-1", OpenedAtUTC: now.Add(-90 * time.Second), CriticalPath: true},
			{ID: "support-noise", OpenedAtUTC: now.Add(-24 * time.Hour)},
		},
		NextConcreteAction: "complete deliverable c",
	})
	if err != nil || report.OriginalDeliverablesDone != "2/7" || report.SupportOrRepairTasksDone != "7/7" ||
		report.AggregateShipmentTasksDone != "9/14" || report.FeatureComplete ||
		len(report.CriticalPathBlockers) != 1 || report.MaxBlockerAgeSeconds != 90 {
		t.Fatalf("%s: report=%#v err=%v", marker, report, err)
	}
	aggregate := 100.0 * 9.0 / 14.0
	if err := ValidateFeatureCompletionClaim(report, &aggregate, "aggregate 9/14"); !errors.Is(err, ErrMisleadingAggregateCompletion) {
		t.Fatalf("%s: aggregate claim accepted: %v", marker, err)
	}
	zero, err := BuildProgressReport(now, ProgressReportInput{NextConcreteAction: "define deliverables"})
	if err != nil || zero.OriginalDeliverablesPct != 0 {
		t.Fatalf("%s: zero-deliverable report=%#v err=%v", marker, zero, err)
	}
}
