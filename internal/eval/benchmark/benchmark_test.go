package benchmark

import (
	"strings"
	"testing"
)

func TestBenchmarkEvaluationHarnessAndReports(t *testing.T) {
	scenarios := DefaultScenarios()
	if len(scenarios) != 10 {
		t.Fatalf("expected 10 default scenarios, got %d", len(scenarios))
	}
	for _, sc := range scenarios {
		if err := sc.Validate(); err != nil {
			t.Fatalf("scenario %s failed validation: %v", sc.ScenarioID, err)
		}
	}

	cfg := DefaultSuiteConfig("suite-01", "1.6.0", "claude-sonnet-5")
	harness, err := NewEvaluationHarness(cfg, scenarios[:3], nil)
	if err != nil {
		t.Fatalf("NewEvaluationHarness failed: %v", err)
	}
	report, err := harness.Run()
	if err != nil {
		t.Fatalf("harness.Run failed: %v", err)
	}
	if !report.ControlsValidation.IsValid || report.AggregateMetrics.TotalRuns != 9 {
		t.Fatalf("unexpected benchmark report: %+v", report)
	}

	tmp := t.TempDir()
	jsonPath, mdPath, err := WriteReports(report, tmp, "bench")
	if err != nil || jsonPath == "" || mdPath == "" {
		t.Fatalf("WriteReports failed: %v", err)
	}
	md := GenerateMarkdownScorecard(report)
	if !strings.Contains(md, "SC-01") || !strings.Contains(md, "pass@1") {
		t.Fatalf("unexpected scorecard markdown: %s", md)
	}
}
