package testgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
)

func TestSelectiveRunHasNoConstantTotalDeadline(t *testing.T) {
	dir := "."
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read package directory: %v", err)
	}

	parsed := make(map[string]*ast.File)
	constNames := make(map[string]bool)
	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", name, parseErr)
		}
		parsed[name] = file
		collectPackageConstants(file, constNames)
	}
	for name, file := range parsed {
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || !isContextDeadlineCall(call) || len(call.Args) < 2 {
				return true
			}
			if containsConstantDeadline(call.Args[1], constNames) {
				t.Errorf("%s:%d: constant deadline duration is forbidden", name, fset.Position(call.Pos()).Line)
			}
			return true
		})
	}

	negativeFixtures := []string{
		`package p; import ("context"; "time"); func f(ctx context.Context) { context.WithTimeout(ctx, 1800*time.Second) }`,
		`package p; import "context"; const Total = 3; func f(ctx context.Context) { context.WithDeadline(ctx, Total) }`,
	}
	for _, source := range negativeFixtures {
		file, parseErr := parser.ParseFile(token.NewFileSet(), "fixture.go", source, 0)
		if parseErr != nil {
			t.Fatalf("parse negative fixture: %v", parseErr)
		}
		fixtureConstants := make(map[string]bool)
		collectPackageConstants(file, fixtureConstants)
		found := false
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if ok && isContextDeadlineCall(call) && len(call.Args) >= 2 &&
				containsConstantDeadline(call.Args[1], fixtureConstants) {
				found = true
			}
			return true
		})
		if !found {
			t.Fatalf("negative fixture was not detected: %s", source)
		}
	}
}

func TestSelectiveRunSmallGraphUsesFastDefault(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	policy := timeoutTestPolicy(200*time.Millisecond, 5)
	var observed time.Duration
	result, err := runSelectiveSinceContextWithPolicy(
		context.Background(),
		ws,
		"timeout-fast",
		"",
		"",
		[]string{"pkg/c/c.go"},
		false,
		"",
		policy,
		func(ctx context.Context, _ procexec.ExecSpec) (procexec.ExecResult, error) {
			deadline, ok := ctx.Deadline()
			if !ok {
				t.Fatal("attempt context has no deadline")
			}
			observed = time.Until(deadline)
			return procexec.ExecResult{}, nil
		},
	)
	if err != nil {
		t.Fatalf("runSelectiveSinceContextWithPolicy: %v", err)
	}
	want := 401 * time.Millisecond
	// The fake returns immediately, so a large tolerance costs no wall time and
	// absorbs scheduler delay under heavily parallel `go test`.
	if delta := want - observed; delta < 0 || delta > 150*time.Millisecond {
		t.Fatalf("observed budget=%v, want %v (within 150ms)", observed, want)
	}
	if result.TimeoutDecision == nil || result.TimeoutDecision.InitialBudgetMs != want.Milliseconds() {
		t.Fatalf("timeout decision=%+v, want initial budget %dms", result.TimeoutDecision, want.Milliseconds())
	}
}

func TestSelectiveRunRecordsTimeoutTelemetry(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	policy := timeoutTestPolicy(2*time.Millisecond, 2)

	result, err := runTimeoutSelective(t, ws, "timeout-telemetry", policy, nil)
	assertTypedBudgetExhaustion(t, err, "ceiling")
	if result == nil || result.TimeoutDecision == nil {
		t.Fatalf("result=%+v, want timeout decision", result)
	}
	decision := result.TimeoutDecision
	if decision.SelectedTargets != 1 || decision.Attempts != 1 ||
		decision.Basis != "seed" || decision.Reason != "ceiling" ||
		len(decision.BudgetsMs) != 1 {
		t.Fatalf("unexpected timeout decision: %+v", decision)
	}

	graph, loadErr := Load(ws, "timeout-telemetry")
	if loadErr != nil {
		t.Fatalf("load graph: %v", loadErr)
	}
	record := graph.ExecutionLog[len(graph.ExecutionLog)-1]
	if record.TimeoutDecision == nil || !reflect.DeepEqual(record.TimeoutDecision, decision) {
		t.Fatalf("record timeout decision=%+v, want %+v", record.TimeoutDecision, decision)
	}
}

func TestSelectiveRunTimedOutRecordPersisted(t *testing.T) {
	t.Run("record", func(t *testing.T) {
		ws := setupGoWorkspaceFixture(t)
		const sensitiveOutput = "timeout-output-must-not-persist"
		_, err := runTimeoutSelective(t, ws, "timeout-record", timeoutTestPolicy(2*time.Millisecond, 2),
			func(ctx context.Context, _ procexec.ExecSpec) (procexec.ExecResult, error) {
				<-ctx.Done()
				return procexec.ExecResult{Stdout: []byte(sensitiveOutput)}, ctx.Err()
			})
		assertTypedBudgetExhaustion(t, err, "ceiling")

		graph, loadErr := Load(ws, "timeout-record")
		if loadErr != nil {
			t.Fatalf("load graph: %v", loadErr)
		}
		if len(graph.ExecutionLog) != 1 {
			t.Fatalf("execution log length=%d, want 1", len(graph.ExecutionLog))
		}
		record := graph.ExecutionLog[0]
		if record.Completed || !record.TimedOut {
			t.Fatalf("timeout record flags: Completed=%v TimedOut=%v", record.Completed, record.TimedOut)
		}
		if record.TimeoutDecision == nil || record.TimeoutDecision.Reason != "ceiling" {
			t.Fatalf("timeout record decision=%+v", record.TimeoutDecision)
		}
		raw, marshalErr := json.Marshal(record)
		if marshalErr != nil {
			t.Fatalf("marshal record: %v", marshalErr)
		}
		if strings.Contains(string(raw), sensitiveOutput) {
			t.Fatalf("timed-out record contains raw output: %s", raw)
		}
	})

	t.Run("save error is joined", func(t *testing.T) {
		ws := setupGoWorkspaceFixture(t)
		shipmentID := "timeout-save-error"
		_, err := runTimeoutSelective(t, ws, shipmentID, timeoutTestPolicy(2*time.Millisecond, 2),
			func(ctx context.Context, _ procexec.ExecSpec) (procexec.ExecResult, error) {
				path := GraphFilePath(ws, shipmentID)
				if mkdirErr := os.MkdirAll(path, 0o755); mkdirErr != nil {
					t.Fatalf("create save-error fixture: %v", mkdirErr)
				}
				<-ctx.Done()
				return procexec.ExecResult{}, ctx.Err()
			})
		assertTypedBudgetExhaustion(t, err, "ceiling")
		if !strings.Contains(err.Error(), "save timed-out selective test record:") {
			t.Fatalf("error=%v, want joined Save error", err)
		}
	})
}

func TestSelectiveRunBudgetErrorMessageContract(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	_, err := runTimeoutSelective(t, ws, "timeout-message", timeoutTestPolicy(2*time.Millisecond, 2), nil)
	consumerErr := fmt.Errorf("selective tests: %w", err)
	const prefix = "selective tests: execute selective tests: test budget exhausted:"
	if !strings.HasPrefix(consumerErr.Error(), prefix) {
		t.Fatalf("error=%q, want prefix %q", consumerErr, prefix)
	}
}

func TestSelectiveRunBudgetInputsUseHistory(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	const shipmentID = "timeout-history"
	g, err := Build(ws, shipmentID, "")
	if err != nil {
		t.Fatalf("build graph: %v", err)
	}
	g.ExecutionLog = []RunRecord{{
		PackageDurationsMs: map[string]float64{"./pkg/c": 40},
	}}
	if _, err := Save(g); err != nil {
		t.Fatalf("save history graph: %v", err)
	}

	policy := timeoutTestPolicy(10*time.Millisecond, 2)
	result, err := runSelectiveSinceContextWithPolicy(
		context.Background(),
		ws,
		shipmentID,
		"",
		"",
		[]string{"pkg/c/c.go"},
		false,
		"",
		policy,
		func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error) {
			return procexec.ExecResult{}, nil
		},
	)
	if err != nil {
		t.Fatalf("run selective with history: %v", err)
	}
	decision := result.TimeoutDecision
	if decision == nil {
		t.Fatal("timeout decision is nil")
	}
	if decision.Basis != "history" || decision.EstimateMs != 40 || decision.InitialBudgetMs != 81 {
		t.Fatalf("history decision=%+v, want basis=history estimate=40ms initial=81ms", decision)
	}
}

func TestSelectiveRunPublicWrapperUsesRealExec(t *testing.T) {
	ws := setupGoWorkspaceFixture(t)
	result, err := RunSelective(ws, "timeout-public", "", []string{"pkg/c/c.go"}, false, "")
	if err != nil {
		t.Fatalf("RunSelective: %v", err)
	}
	if !result.Executed || !result.Passed || result.ExitCode != 0 {
		t.Fatalf("real selective run result=%+v", result)
	}
	if result.TimeoutDecision == nil {
		t.Fatal("public wrapper did not record timeout decision")
	}
}

func timeoutTestPolicy(seed time.Duration, maxAttempts int) timeoutPolicy {
	return timeoutPolicy{
		Headroom:                  2,
		OverheadPerTarget:         time.Millisecond,
		SeedPerTarget:             seed,
		FloorFraction:             0.5,
		CeilingFactor:             2,
		Growth:                    1.5,
		MaxAttempts:               maxAttempts,
		PerTargetCapFactor:        4,
		PerAttemptCeiling:         time.Second,
		PerAttemptCeilingDisabled: false,
	}
}

func runTimeoutSelective(
	t *testing.T,
	workspace, shipmentID string,
	policy timeoutPolicy,
	run func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error),
) (*RunResult, error) {
	t.Helper()
	if run == nil {
		run = func(ctx context.Context, _ procexec.ExecSpec) (procexec.ExecResult, error) {
			<-ctx.Done()
			return procexec.ExecResult{}, ctx.Err()
		}
	}
	return runSelectiveSinceContextWithPolicy(
		context.Background(),
		workspace,
		shipmentID,
		"",
		"",
		[]string{"pkg/c/c.go"},
		false,
		"",
		policy,
		run,
	)
}

func assertTypedBudgetExhaustion(t *testing.T, err error, reason string) {
	t.Helper()
	var exhausted *BudgetExhaustedError
	if !errors.As(err, &exhausted) {
		t.Fatalf("error=%v, want *BudgetExhaustedError", err)
	}
	if !errors.Is(err, ErrTestBudgetExhausted) {
		t.Fatalf("error=%v, want ErrTestBudgetExhausted", err)
	}
	if exhausted.Decision.Reason != reason {
		t.Fatalf("budget reason=%q, want %q", exhausted.Decision.Reason, reason)
	}
}

func collectPackageConstants(file *ast.File, constants map[string]bool) {
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, name := range valueSpec.Names {
				constants[name.Name] = true
			}
		}
	}
}

func isContextDeadlineCall(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	return ok && (selector.Sel.Name == "WithTimeout" || selector.Sel.Name == "WithDeadline")
}

func containsConstantDeadline(expr ast.Expr, constants map[string]bool) bool {
	found := false
	ast.Inspect(expr, func(node ast.Node) bool {
		switch value := node.(type) {
		case *ast.BasicLit:
			found = true
		case *ast.Ident:
			if constants[value.Name] {
				found = true
			}
		}
		return !found
	})
	return found
}
