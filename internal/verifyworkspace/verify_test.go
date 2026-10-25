package verifyworkspace

import (
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

func TestVerifyWorkspaceOnRepository(t *testing.T) {
	home := version.Home()
	staging := t.TempDir()
	report, err := VerifyWorkspace(home, home, staging)
	if err != nil {
		t.Fatalf("VerifyWorkspace failed: %v", err)
	}
	if report.Status != "PASS" {
		t.Fatalf("expected VerifyWorkspace status PASS on repository, got %s (blockers=%v, strict=%v, unresolved=%v, checks=%v)",
			report.Status,
			report.Raw["blockers"],
			report.Raw["strict_schema_blockers"],
			report.Raw["unresolved"],
			report.Raw["targeted_checks"],
		)
	}
	rend, _ := report.Raw["rendered"].([]map[string]any)
	skip, _ := report.Raw["skipped"].([]map[string]any)
	if len(rend) != 63 || len(skip) != 12 {
		t.Fatalf("expected 63 rendered and 12 skipped artifacts, got rendered=%d, skipped=%d", len(rend), len(skip))
	}
}
