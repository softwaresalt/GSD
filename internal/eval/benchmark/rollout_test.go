package benchmark

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEvaluateRolloutBenchmark(t *testing.T) {
	const marker = "240.009-T:TestEvaluateRolloutBenchmark"
	spec := RolloutBenchmarkSpec{
		BaselineSamples:         []WorkloadPhaseRun{{Phase: "reviews", TotalDurationMs: 100}, {Phase: "reviews", TotalDurationMs: 110}, {Phase: "reviews", TotalDurationMs: 120}, {Phase: "reviews", TotalDurationMs: 130}, {Phase: "reviews", TotalDurationMs: 140}},
		CandidateSamples:        []WorkloadPhaseRun{{Phase: "reviews", TotalDurationMs: 105}, {Phase: "reviews", TotalDurationMs: 115}, {Phase: "reviews", TotalDurationMs: 125}, {Phase: "reviews", TotalDurationMs: 135}, {Phase: "reviews", TotalDurationMs: 145}},
		BaselineC1DefectsCaught: 3, CandidateC1DefectsCaught: 3,
		ProvisionalOverheadLimit: DefaultProvisionalOverheadLimit,
	}
	report, err := EvaluateRolloutBenchmark(spec)
	if err != nil || report.BaselineP50Ms != 120 || report.CandidateP50Ms != 125 ||
		report.CandidateP95Ms != 145 || !report.WithinProvisionalOverheadTarget || !report.DefectRecallPreserved {
		t.Fatalf("%s: report=%#v err=%v", marker, report, err)
	}
	unsafe := spec
	unsafe.CandidateSamples = append([]WorkloadPhaseRun(nil), spec.CandidateSamples...)
	unsafe.CandidateSamples[0].AutoGateBypassTriggered = true
	if _, err := EvaluateRolloutBenchmark(unsafe); err == nil || !strings.Contains(err.Error(), ErrUnsafeTimeboxGateBypass.Error()) {
		t.Fatalf("%s: unsafe gate bypass accepted: %v", marker, err)
	}
}

func TestReferenceWorkloadRolloutBenchmarkReport(t *testing.T) {
	const marker = "240.009-T:TestReferenceWorkloadRolloutBenchmarkReport"
	root := t.TempDir()
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: git init: %v: %s", marker, err, out)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test\n\ngo 1.24.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report, err := RunReferenceWorkloadBenchmark(context.Background(), root, ReferenceWorkloadSpec{Iterations: 5, SessionID: "benchmark"})
	if err != nil || report.Iterations != 5 || report.BaselineC1DefectsCaught != 3 || report.CandidateC1DefectsCaught != 3 ||
		!report.WithinProvisionalOverheadTarget {
		t.Fatalf("%s: report=%#v err=%v", marker, report, err)
	}
	jsonReport, markdown, err := RenderRolloutBenchmarkReport(report)
	if err != nil || len(jsonReport) == 0 || !strings.Contains(string(jsonReport), "\n") || !strings.Contains(markdown, "P95") {
		t.Fatalf("%s: rendered JSON=%q markdown=%q err=%v", marker, jsonReport, markdown, err)
	}
}
