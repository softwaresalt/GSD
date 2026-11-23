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

func TestProgressTextRatiosMatchDeliverableCompletion(t *testing.T) {
	const marker = "240.008-T:TestProgressTextRatiosMatchDeliverableCompletion"
	now := time.Date(2026, 11, 22, 21, 0, 0, 0, time.UTC)
	tests := []struct {
		name        string
		items       []TrackedProgressItem
		summary     string
		wantMislead bool
	}{
		{
			name:    "one deliverable without support tasks",
			items:   []TrackedProgressItem{{ID: "one", Origin: OriginDeliverable}},
			summary: "deliverables 0/1 complete",
		},
		{
			name: "two deliverables without support tasks",
			items: []TrackedProgressItem{
				{ID: "one", Origin: OriginDeliverable, Done: true},
				{ID: "two", Origin: OriginDeliverable},
			},
			summary: "deliverables 1/2 complete; aggregate tasks 1/2",
		},
		{
			name: "aggregate substitution differs from deliverables",
			items: []TrackedProgressItem{
				{ID: "one", Origin: OriginDeliverable, Done: true},
				{ID: "two", Origin: OriginDeliverable},
				{ID: "support", Origin: OriginSupportOrRepair, Done: true},
			},
			summary:     "aggregate 2/3 complete",
			wantMislead: true,
		},
		{
			name: "100 percent remains misleading",
			items: []TrackedProgressItem{
				{ID: "one", Origin: OriginDeliverable},
			},
			summary:     "100% complete",
			wantMislead: true,
		},
		{
			name: "feature complete remains misleading",
			items: []TrackedProgressItem{
				{ID: "one", Origin: OriginDeliverable},
			},
			summary:     "feature complete",
			wantMislead: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			report, err := BuildProgressReport(now, ProgressReportInput{
				Items: tt.items, NextConcreteAction: "finish remaining deliverables",
			})
			if err != nil {
				t.Fatal(err)
			}
			err = ValidateFeatureCompletionClaim(report, nil, tt.summary)
			if tt.wantMislead && !errors.Is(err, ErrMisleadingAggregateCompletion) {
				t.Fatalf("%s: claim accepted: %v", marker, err)
			}
			if !tt.wantMislead && err != nil {
				t.Fatalf("%s: equivalent ratio rejected: %v", marker, err)
			}
		})
	}
}
