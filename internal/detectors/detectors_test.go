package detectors

import (
	"strings"
	"testing"
)

func TestDetectorRegistryAndAssembler(t *testing.T) {
	reg := NewDetectorRegistry()
	err := reg.Register(DetectorEntry{
		DetectorID:  "TST-01",
		Domain:      "artifact_hygiene",
		Version:     "1.0.0",
		Description: "Test detector",
		Category:    "artifact_hygiene",
		Fn: func(ctx DetectorContext) []DetectorFinding {
			return []DetectorFinding{
				{
					DetectorID:        "TST-01",
					Category:          "artifact_hygiene",
					Severity:          "medium",
					Summary:           "Found sample issue",
					AffectedArtifacts: []string{"README.md"},
					Recommendation:    "Fix README.md",
					RemediationType:   "manual",
					Confidence:        0.95,
				},
			}
		},
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	tmp := t.TempDir()
	ctx := NewDetectorContext(tmp)
	report := AssembleSignals(reg, ctx, AssembleOptions{})

	if vErrs := ValidateReportDict(report, ""); len(vErrs) != 0 {
		t.Fatalf("assembled report failed validation: %v", vErrs)
	}

	md := RenderMarkdownSummary(report)
	if !strings.Contains(md, "TST-01") || !strings.Contains(md, "Found sample issue") {
		t.Fatalf("unexpected markdown summary: %s", md)
	}
}
