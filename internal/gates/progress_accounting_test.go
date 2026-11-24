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
			name: "unlabeled aggregate substitution differs from deliverables",
			items: []TrackedProgressItem{
				{ID: "one", Origin: OriginDeliverable, Done: true},
				{ID: "two", Origin: OriginDeliverable},
				{ID: "support", Origin: OriginSupportOrRepair, Done: true},
			},
			summary:     "2/3 complete",
			wantMislead: true,
		},
		{
			name: "labeled aggregate statistic remains subordinate to feature state",
			items: []TrackedProgressItem{
				{ID: "one", Origin: OriginDeliverable, Done: true},
				{ID: "two", Origin: OriginDeliverable},
				{ID: "support", Origin: OriginSupportOrRepair, Done: true},
			},
			summary: "aggregate tasks 2/3; feature remains incomplete",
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

func TestProgressProseClaimsPreserveTruthfulLabelsAndNegations(t *testing.T) {
	const marker = "240.008-T:TestProgressProseClaimsPreserveTruthfulLabelsAndNegations"
	now := time.Date(2026, 11, 22, 21, 0, 0, 0, time.UTC)
	items := []TrackedProgressItem{}
	for i := 0; i < 7; i++ {
		items = append(items, TrackedProgressItem{
			ID:     string(rune('a' + i)),
			Origin: OriginDeliverable,
			Done:   i < 2,
		})
	}
	for i := 0; i < 7; i++ {
		items = append(items, TrackedProgressItem{
			ID:     string(rune('k' + i)),
			Origin: OriginSupportOrRepair,
			Done:   true,
		})
	}
	report, err := BuildProgressReport(now, ProgressReportInput{
		Items:              items,
		NextConcreteAction: "complete the remaining deliverables",
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		summary     string
		wantMislead bool
	}{
		{
			name:        "unlabeled rounded aggregate percentage",
			summary:     "64.2857% (2/7 + 7/7)",
			wantMislead: true,
		},
		{
			name:        "unlabeled percentage above original progress",
			summary:     "29% complete",
			wantMislead: true,
		},
		{
			name:    "rounded percentage within original progress",
			summary: "28.5714% complete",
		},
		{
			name:    "truthfully labeled mixed statistics",
			summary: "deliverables 2/7; support tasks 7/7; aggregate tasks 9/14; feature remains incomplete",
		},
		{
			name:    "truthful mixed ratio and bounded percentage",
			summary: "deliverables 28.5714%; support tasks 7/7; aggregate tasks 9/14; feature complete: false",
		},
		{
			name:        "labeled aggregate percentage still exceeds deliverable progress",
			summary:     "aggregate tasks 64.2857%; feature remains incomplete",
			wantMislead: true,
		},
		{
			name:    "explicit false feature completion",
			summary: "feature complete: false",
		},
		{
			name:    "explicit incomplete feature",
			summary: "feature remains incomplete",
		},
		{
			name:        "affirmative feature completion",
			summary:     "feature complete",
			wantMislead: true,
		},
		{
			name:        "affirmative wording followed by unrelated no",
			summary:     "feature complete no matter what",
			wantMislead: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateFeatureCompletionClaim(report, nil, tt.summary)
			if tt.wantMislead && !errors.Is(err, ErrMisleadingAggregateCompletion) {
				t.Fatalf("%s: misleading claim accepted: %v", marker, err)
			}
			if !tt.wantMislead && err != nil {
				t.Fatalf("%s: truthful claim rejected: %v", marker, err)
			}
		})
	}
}
