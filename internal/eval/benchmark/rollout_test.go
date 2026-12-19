package benchmark

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestEvaluateRolloutBenchmark(t *testing.T) {
	const marker = "240.009-T:TestEvaluateRolloutBenchmark"
	spec := RolloutBenchmarkSpec{
		BaselineSamples: []WorkloadPhaseRun{
			{Phase: "reviews", TotalDurationMs: 100, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 110, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 120, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 130, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 140, C1DefectsCaught: 3},
		},
		CandidateSamples: []WorkloadPhaseRun{
			{Phase: "reviews", TotalDurationMs: 105, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 115, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 125, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 135, C1DefectsCaught: 3},
			{Phase: "reviews", TotalDurationMs: 145, C1DefectsCaught: 3},
		},
		BaselineC1DefectsCaught: 99, CandidateC1DefectsCaught: 99,
		ProvisionalOverheadLimit: DefaultProvisionalOverheadLimit,
	}
	report, err := EvaluateRolloutBenchmark(spec)
	if err != nil || report.BaselineP50Ms != 120 || report.CandidateP50Ms != 125 ||
		report.CandidateP95Ms != 145 || report.BaselineC1DefectsCaught != 3 ||
		report.CandidateC1DefectsCaught != 3 || !report.WithinProvisionalOverheadTarget || !report.DefectRecallPreserved {
		t.Fatalf("%s: report=%#v err=%v", marker, report, err)
	}
	unsafe := spec
	unsafe.CandidateSamples = append([]WorkloadPhaseRun(nil), spec.CandidateSamples...)
	unsafe.CandidateSamples[0].AutoGateBypassTriggered = true
	if _, err := EvaluateRolloutBenchmark(unsafe); err == nil || !strings.Contains(err.Error(), ErrUnsafeTimeboxGateBypass.Error()) {
		t.Fatalf("%s: unsafe gate bypass accepted: %v", marker, err)
	}
	recallLoss := spec
	recallLoss.CandidateSamples = append([]WorkloadPhaseRun(nil), spec.CandidateSamples...)
	recallLoss.CandidateSamples[0].C1DefectsCaught = 2
	recallLossReport, err := EvaluateRolloutBenchmark(recallLoss)
	if err == nil || recallLossReport.DefectRecallPreserved {
		t.Fatalf("%s: varying favorable recall accepted: %#v %v", marker, recallLossReport, err)
	}
	lowRecall := spec
	lowRecall.BaselineSamples = append([]WorkloadPhaseRun(nil), spec.BaselineSamples...)
	lowRecall.CandidateSamples = append([]WorkloadPhaseRun(nil), spec.CandidateSamples...)
	for index := range lowRecall.BaselineSamples {
		lowRecall.BaselineSamples[index].C1DefectsCaught = 2
		lowRecall.CandidateSamples[index].C1DefectsCaught = 2
	}
	lowRecallReport, err := EvaluateRolloutBenchmark(lowRecall)
	if !errors.Is(err, ErrDefectRecallNotPreserved) || lowRecallReport.DefectRecallPreserved {
		t.Fatalf("%s: 2/2 recall accepted: %#v %v", marker, lowRecallReport, err)
	}
	tooSlow := spec
	tooSlow.CandidateSamples = append([]WorkloadPhaseRun(nil), spec.CandidateSamples...)
	for i := range tooSlow.CandidateSamples {
		tooSlow.CandidateSamples[i].TotalDurationMs += 20
	}
	tooSlowReport, err := EvaluateRolloutBenchmark(tooSlow)
	if err != nil || tooSlowReport.WithinProvisionalOverheadTarget {
		t.Fatalf("%s: >5%% overhead passed: %#v %v", marker, tooSlowReport, err)
	}
	invalid := spec
	invalid.CandidateSamples = invalid.CandidateSamples[:len(invalid.CandidateSamples)-1]
	if _, err := EvaluateRolloutBenchmark(invalid); err == nil {
		t.Fatalf("%s: unpaired samples accepted", marker)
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
	for _, args := range [][]string{{"add", "go.mod"}, {"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "benchmark fixture"}} {
		cmd = exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: git %v: %v: %s", marker, args, err, out)
		}
	}
	report, err := RunReferenceWorkloadBenchmark(context.Background(), root, ReferenceWorkloadSpec{Iterations: 5, SessionID: "benchmark"})
	if err != nil || report.Iterations != 5 || report.BaselineC1DefectsCaught != 3 || report.CandidateC1DefectsCaught != 3 ||
		!report.WithinProvisionalOverheadTarget || !report.DefectRecallPreserved {
		t.Fatalf("%s: report=%#v err=%v", marker, report, err)
	}
	jsonReport, markdown, err := RenderRolloutBenchmarkReport(report)
	if err != nil || len(jsonReport) == 0 || !strings.Contains(string(jsonReport), "\n") || !strings.Contains(markdown, "P95") {
		t.Fatalf("%s: rendered JSON=%q markdown=%q err=%v", marker, jsonReport, markdown, err)
	}
	tmpEntries, err := os.ReadDir(filepath.Join(root, ".gsd", "runtime", "tmp"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range tmpEntries {
		if strings.HasPrefix(entry.Name(), "rollout-") {
			t.Fatalf("%s: benchmark cache state leaked: %s", marker, entry.Name())
		}
	}
}

func TestReferenceWorkloadCapabilityReuseCoverage(t *testing.T) {
	const marker = "240.009-T:TestReferenceWorkloadCapabilityReuseCoverage"
	root := t.TempDir()
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: git init: %v: %s", marker, err, out)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.test\n\ngo 1.24.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "go.mod"}, {"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "benchmark fixture"}} {
		cmd = exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: git %v: %v: %s", marker, args, err, out)
		}
	}
	baselineRoot := t.TempDir()
	candidateRoot := t.TempDir()
	baseline := ops.NewPhaseCapabilityCache(baselineRoot)
	candidate := ops.NewPhaseCapabilityCache(candidateRoot)
	const operations = 5
	if _, _, _, err := runReferenceIteration(context.Background(), root, baseline,
		"baseline", "baseline-generation", operations, false); err != nil {
		t.Fatalf("%s: baseline: %v", marker, err)
	}
	if _, _, _, err := runReferenceIteration(context.Background(), root, candidate,
		"candidate", "candidate-generation", operations, true); err != nil {
		t.Fatalf("%s: candidate: %v", marker, err)
	}
	baselineTrace, err := baseline.ReadCapabilityTrace(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	candidateTrace, err := candidate.ReadCapabilityTrace(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	countEvents := func(trace []ops.CapabilityProbeEvent) (probes, reuses int) {
		for _, event := range trace {
			switch {
			case event.LiveProbe && !event.Reused:
				probes++
			case event.Reused:
				reuses++
			}
		}
		return probes, reuses
	}
	if probes, reuses := countEvents(baselineTrace); probes != operations || reuses != 0 {
		t.Fatalf("%s: baseline probes=%d reuses=%d, want %d/0", marker, probes, reuses, operations)
	}
	if probes, reuses := countEvents(candidateTrace); probes != 1 || reuses != operations-1 {
		t.Fatalf("%s: candidate probes=%d reuses=%d, want 1/%d", marker, probes, reuses, operations-1)
	}
}

func TestReferenceWorkloadRejectsEscapingCacheRootBeforeCreate(t *testing.T) {
	const marker = "240.009-T:TestReferenceWorkloadRejectsEscapingCacheRootBeforeCreate"
	root := t.TempDir()
	outside := t.TempDir()
	runtimeDir := filepath.Join(root, ".gsd", "runtime")
	if err := os.MkdirAll(runtimeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(runtimeDir, "tmp")); err != nil {
		t.Skipf("%s: symlink unavailable: %v", marker, err)
	}
	relative, cleanup, err := createReferenceBenchmarkRoot(root)
	if !errors.Is(err, safefs.ErrPathEscape) || relative != "" {
		cleanup()
		t.Fatalf("%s: escaping cache root accepted: relative=%q err=%v", marker, relative, err)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("%s: outside directory mutated before containment refusal: %v", marker, entries)
	}
}
