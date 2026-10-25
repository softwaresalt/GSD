package eval

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReviewSnapshotDiffAndCompareResults(t *testing.T) {
	beforeDir := t.TempDir()
	afterDir := t.TempDir()

	_ = os.WriteFile(filepath.Join(beforeDir, "main.py"), []byte("print('ok')\n"), 0o644)
	_ = os.WriteFile(filepath.Join(afterDir, "main.py"), []byte("print('ok')\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(afterDir, ".gsd"), 0o755)
	_ = os.MkdirAll(filepath.Join(afterDir, ".github", "agents"), 0o755)
	_ = os.WriteFile(filepath.Join(afterDir, ".github", "agents", "_ship.agent.md"), []byte("# Ship\n"), 0o644)
	manifestYAML := "artifacts:\n  - path: .github/agents/_ship.agent.md\n"
	_ = os.WriteFile(filepath.Join(afterDir, ".gsd", "harness-manifest.yaml"), []byte(manifestYAML), 0o644)

	diff := ReviewSnapshotDiff(beforeDir, afterDir, "case-01", []string{".github/agents/_ship.agent.md"}, []string{"nonexistent.md"})
	if !diff.Passed || diff.OverallScore != 1.0 {
		t.Fatalf("expected diff review pass with score 1.0, got %+v", diff)
	}

	baseRes := []CaseExecutionResult{
		{CaseID: "case-01", Passed: true, DiffReview: diff},
	}
	candRes := []CaseExecutionResult{
		{CaseID: "case-01", Passed: true, DiffReview: diff},
	}
	comp := CompareResults(baseRes, candRes)
	if comp.TotalCases != 1 || len(comp.Regressions) != 0 || len(comp.Unchanged) != 1 {
		t.Fatalf("unexpected CompareResults: %+v", comp)
	}
}
