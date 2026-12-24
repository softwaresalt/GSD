package testgraph

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/softwaresalt/GSD/internal/procexec"
)

func TestWithDurationEstimateOutputUnchangedAfterExtraction(t *testing.T) {
	g := durationHistoryGraph(t)
	selection := SelectionResult{SelectedTests: []string{"./pkg/a", "./pkg/b"}}

	got := withDurationEstimate(g, selection)
	const legacySum = 300.0
	if got.EstimatedDurationSumP90Ms != legacySum {
		t.Fatalf("EstimatedDurationSumP90Ms=%v, want legacy sum %v", got.EstimatedDurationSumP90Ms, legacySum)
	}
}

func TestP90ReaderLeavesUnknownTargetsAbsent(t *testing.T) {
	g := durationHistoryGraph(t)

	got := readP90DurationsByNode(g)
	if got["./pkg/a"] != 125 {
		t.Fatalf("pkg/a p90=%v, want last-row value 125", got["./pkg/a"])
	}
	if got["./pkg/b"] != 175 {
		t.Fatalf("pkg/b p90=%v, want 175", got["./pkg/b"])
	}
	if value, ok := got["./pkg/unknown"]; ok {
		t.Fatalf("unknown target unexpectedly present with value %v", value)
	}
}

func TestSelectedTargetDurationsMergesP90AndExecutionLog(t *testing.T) {
	g := durationHistoryGraph(t)
	g.ExecutionLog = []RunRecord{
		{PackageDurationsMs: map[string]float64{"./pkg/a": 150, "./pkg/b": 160}},
		{PackageDurationsMs: map[string]float64{"./pkg/a": 140, "./pkg/b": 190}},
	}
	selection := SelectionResult{
		SelectedTests: []string{"./pkg/a", "./pkg/b", "./pkg/unknown"},
	}

	got := selectedTargetDurations(g, selection)
	if got["./pkg/a"] != 150 {
		t.Fatalf("pkg/a duration=%v, want max 150", got["./pkg/a"])
	}
	if got["./pkg/b"] != 190 {
		t.Fatalf("pkg/b duration=%v, want max 190", got["./pkg/b"])
	}
	if value, ok := got["./pkg/unknown"]; ok {
		t.Fatalf("unknown target unexpectedly present with value %v", value)
	}
}

func TestSelectedTargetDurationsIgnoresNonFiniteP90BeforeMerge(t *testing.T) {
	g := durationHistoryGraph(t)
	writeFile(t, g.Workspace, ".gsd/runtime/test-durations.tsv", ""+
		"package\t50th_ms\tp90_ms\tp99_ms\tsamples\n"+
		"example.com/demo/pkg/a\t10\tNaN\t110\t1\n"+
		"example.com/demo/pkg/b\t20\t+Inf\t185\t1\n")
	g.ExecutionLog = []RunRecord{
		{PackageDurationsMs: map[string]float64{"./pkg/a": 150, "./pkg/b": 160}},
	}
	selection := SelectionResult{SelectedTests: []string{"./pkg/a", "./pkg/b"}}

	got := selectedTargetDurations(g, selection)
	if got["./pkg/a"] != 150 {
		t.Fatalf("pkg/a duration=%v, want recorded 150 despite NaN p90", got["./pkg/a"])
	}
	if got["./pkg/b"] != 160 {
		t.Fatalf("pkg/b duration=%v, want recorded 160 despite +Inf p90", got["./pkg/b"])
	}
}

func TestSelectiveWorkerUsesInjectedRunner(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	const shipmentID = "history-worker"
	var receivedSpec procexec.ExecSpec
	fakeResult := procexec.ExecResult{
		Stdout:   []byte("ok  \texample.com/demo/pkg/c\t0.250s\n"),
		Stderr:   []byte("worker stderr"),
		ExitCode: 7,
	}

	result, err := runSelectiveWorkerForTest(t, ws, shipmentID,
		func(_ context.Context, spec procexec.ExecSpec) (procexec.ExecResult, error) {
			receivedSpec = spec
			return fakeResult, nil
		},
	)
	if err != nil {
		t.Fatalf("runSelectiveSinceContext failed: %v", err)
	}
	if len(receivedSpec.Argv) == 0 || receivedSpec.Argv[0] != filepath.Clean(receivedSpec.Argv[0]) {
		t.Fatalf("runner received unexpected argv: %v", receivedSpec.Argv)
	}
	if receivedSpec.Dir != ws || receivedSpec.WorkspaceRoot != ws {
		t.Fatalf("runner spec roots: Dir=%q WorkspaceRoot=%q, want %q", receivedSpec.Dir, receivedSpec.WorkspaceRoot, ws)
	}
	if receivedSpec.MaxOutputBytes != 16<<20 {
		t.Fatalf("MaxOutputBytes=%d, want %d", receivedSpec.MaxOutputBytes, 16<<20)
	}
	if result.ExitCode != 7 || result.Passed || !result.Executed {
		t.Fatalf("unexpected RunResult: %+v", result)
	}
	if result.Stdout != string(fakeResult.Stdout) || result.Stderr != string(fakeResult.Stderr) {
		t.Fatalf("runner output was not preserved: %+v", result)
	}

	graph, err := Load(ws, shipmentID)
	if err != nil {
		t.Fatalf("load graph: %v", err)
	}
	if len(graph.ExecutionLog) != 1 {
		t.Fatalf("execution log length=%d, want 1", len(graph.ExecutionLog))
	}
	record := graph.ExecutionLog[0]
	if record.ExitCode != 7 || record.Passed || !record.Completed {
		t.Fatalf("unexpected RunRecord: %+v", record)
	}
	if record.PackageDurationsMs["./pkg/c"] != 250 {
		t.Fatalf("package duration=%v, want 250", record.PackageDurationsMs["./pkg/c"])
	}
	if !slices.Equal(record.SelectedTests, []string{"./pkg/c"}) {
		t.Fatalf("selected tests=%v, want ./pkg/c", record.SelectedTests)
	}
}

func TestSelectiveWorkerPropagatesRunnerError(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	runErr := errors.New("injected runner failure")

	result, err := runSelectiveWorkerForTest(t, ws, "history-worker-error",
		func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
			return procexec.ExecResult{}, runErr
		},
	)
	if result != nil {
		t.Fatalf("result=%+v, want nil", result)
	}
	if !errors.Is(err, runErr) {
		t.Fatalf("error=%v, want wrapped injected runner error", err)
	}
}

func runSelectiveWorkerForTest(
	t *testing.T,
	workspace, shipmentID string,
	run func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error),
) (*RunResult, error) {
	t.Helper()
	return runSelectiveSinceContext(
		context.Background(),
		workspace,
		shipmentID,
		"",
		"",
		[]string{"pkg/c/c.go"},
		false,
		"",
		run,
	)
}

func durationHistoryGraph(t *testing.T) *Graph {
	t.Helper()
	workspace := t.TempDir()
	writeFile(t, workspace, ".gsd/runtime/test-durations.tsv", ""+
		"package\t50th_ms\tp90_ms\tp99_ms\tsamples\n"+
		"example.com/demo/pkg/a\t10\t100\t110\t1\n"+
		"example.com/demo/pkg/a\t10\t125\t135\t2\n"+
		"example.com/demo/pkg/b\t20\t175\t185\t1\n")
	return &Graph{
		Workspace: workspace,
		Nodes: map[string]*Node{
			"./pkg/a":       {ID: "./pkg/a", ImportPath: "example.com/demo/pkg/a"},
			"./pkg/b":       {ID: "./pkg/b", ImportPath: "example.com/demo/pkg/b"},
			"./pkg/unknown": {ID: "./pkg/unknown", ImportPath: "example.com/demo/pkg/unknown"},
		},
	}
}
