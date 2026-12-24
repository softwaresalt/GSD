package testgraph

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
)

func TestBudgetRunnerRetriesOnlyChildDeadline(t *testing.T) {
	plan := runnerTestPlan([]time.Duration{80 * time.Millisecond, 120 * time.Millisecond}, 120*time.Millisecond, 3)
	var observed []time.Duration
	calls := 0
	_, decision, err := runWithBudget(context.Background(), plan, func(ctx context.Context) (procexec.ExecResult, error) {
		observed = append(observed, observedDeadlineBudget(ctx))
		calls++
		if calls == 1 {
			<-ctx.Done()
			return procexec.ExecResult{}, ctx.Err()
		}
		return procexec.ExecResult{Stdout: []byte("ok")}, nil
	})
	if err != nil {
		t.Fatalf("runWithBudget: %v", err)
	}
	assertObservedBudgets(t, observed, plan.Budgets[:2])
	if calls != 2 {
		t.Fatalf("calls=%d, want 2", calls)
	}
	assertCompleteDecision(t, decision, plan, 2, plan.Budgets, "")
}

func TestBudgetRunnerNeverRetriesTestFailureOrExecError(t *testing.T) {
	plan := runnerTestPlan([]time.Duration{80 * time.Millisecond, 120 * time.Millisecond}, 120*time.Millisecond, 3)
	execFailure := errors.New("exec validation failed")
	tests := []struct {
		name   string
		result procexec.ExecResult
		err    error
	}{
		{name: "non-zero test exit", result: procexec.ExecResult{ExitCode: 7}},
		{name: "exec error", err: execFailure},
		{name: "non-deadline output error", err: procexec.ErrExecOutputTooLarge},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			result, _, err := runWithBudget(context.Background(), plan, func(context.Context) (procexec.ExecResult, error) {
				calls++
				return test.result, test.err
			})
			if calls != 1 {
				t.Fatalf("calls=%d, want 1", calls)
			}
			if result.ExitCode != test.result.ExitCode {
				t.Fatalf("exit code=%d, want %d", result.ExitCode, test.result.ExitCode)
			}
			if !errors.Is(err, test.err) {
				t.Fatalf("error=%v, want %v", err, test.err)
			}
		})
	}
}

func TestBudgetRunnerParentCancellationFailsClosed(t *testing.T) {
	t.Run("explicit cancellation", func(t *testing.T) {
		plan := runnerTestPlan([]time.Duration{100 * time.Millisecond}, 100*time.Millisecond, 1)
		ctx, cancel := context.WithCancel(context.Background())
		started := make(chan struct{})
		go func() {
			<-started
			cancel()
		}()
		calls := 0
		_, _, err := runWithBudget(ctx, plan, func(ctx context.Context) (procexec.ExecResult, error) {
			calls++
			close(started)
			<-ctx.Done()
			return procexec.ExecResult{}, ctx.Err()
		})
		if calls != 1 {
			t.Fatalf("calls=%d, want 1", calls)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error=%v, want wrapped parent cancellation", err)
		}
		if errors.Is(err, ErrTestBudgetExhausted) {
			t.Fatalf("parent cancellation returned budget exhaustion: %v", err)
		}
	})

	t.Run("parent deadline equals child deadline", func(t *testing.T) {
		budget := 250 * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), budget)
		defer cancel()
		plan := runnerTestPlan([]time.Duration{budget}, budget, 2)
		calls := 0
		_, decision, err := runWithBudget(ctx, plan, func(ctx context.Context) (procexec.ExecResult, error) {
			calls++
			<-ctx.Done()
			return procexec.ExecResult{}, ctx.Err()
		})
		if calls != 1 {
			t.Fatalf("calls=%d, want 1", calls)
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error=%v, want wrapped parent deadline", err)
		}
		if errors.Is(err, ErrTestBudgetExhausted) || decision.Reason != "" {
			t.Fatalf("parent-owned expiry was classified as retry exhaustion: decision=%+v err=%v", decision, err)
		}
	})
}

func TestBudgetRunnerChildNeverOutlivesParent(t *testing.T) {
	plan := runnerTestPlan([]time.Duration{2 * time.Second, 3 * time.Second}, 3*time.Second, 2)
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()
	parentDeadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("parent has no deadline")
	}
	calls := 0
	_, _, err := runWithBudget(ctx, plan, func(ctx context.Context) (procexec.ExecResult, error) {
		calls++
		deadline, ok := ctx.Deadline()
		if !ok {
			t.Fatal("attempt has no deadline")
		}
		if deadline.After(parentDeadline) {
			t.Fatalf("attempt deadline %v outlives parent %v", deadline, parentDeadline)
		}
		<-ctx.Done()
		return procexec.ExecResult{}, ctx.Err()
	})
	if calls != 1 {
		t.Fatalf("calls=%d, want 1", calls)
	}
	if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrTestBudgetExhausted) {
		t.Fatalf("error=%v, want parent deadline failure", err)
	}
}

func TestBudgetRunnerStopsAtCeiling(t *testing.T) {
	plan := runnerTestPlan([]time.Duration{80 * time.Millisecond, 120 * time.Millisecond}, 120*time.Millisecond, 4)
	observed := make([]time.Duration, 0, len(plan.Budgets))
	_, decision, err := runWithBudget(context.Background(), plan, func(ctx context.Context) (procexec.ExecResult, error) {
		observed = append(observed, observedDeadlineBudget(ctx))
		<-ctx.Done()
		return procexec.ExecResult{}, ctx.Err()
	})
	assertBudgetExhausted(t, err, "ceiling")
	assertObservedBudgets(t, observed, plan.Budgets)
	assertCompleteDecision(t, decision, plan, 2, plan.Budgets, "ceiling")
}

func TestBudgetRunnerStopsAtMaxAttempts(t *testing.T) {
	plan := runnerTestPlan(
		[]time.Duration{70 * time.Millisecond, 100 * time.Millisecond, 140 * time.Millisecond},
		140*time.Millisecond,
		2,
	)
	observed := make([]time.Duration, 0, 2)
	_, decision, err := runWithBudget(context.Background(), plan, func(ctx context.Context) (procexec.ExecResult, error) {
		observed = append(observed, observedDeadlineBudget(ctx))
		<-ctx.Done()
		return procexec.ExecResult{}, ctx.Err()
	})
	assertBudgetExhausted(t, err, "max_attempts")
	assertObservedBudgets(t, observed, plan.Budgets[:2])
	assertCompleteDecision(t, decision, plan, 2, plan.Budgets[:2], "max_attempts")
}

func TestBudgetRunnerPerAttemptCeilingCapsEachAttempt(t *testing.T) {
	policy := defaultTimeoutPolicy()
	policy.SeedPerTarget = 20 * time.Millisecond
	policy.OverheadPerTarget = 10 * time.Millisecond
	policy.PerAttemptCeiling = 70 * time.Millisecond
	policy.Growth = 2
	plan := mustBudgetPlan(t, budgetInputs{
		TargetCount: 1,
		Estimates:   []time.Duration{20 * time.Millisecond},
		Basis:       "seed",
	}, policy)
	observed := make([]time.Duration, 0, len(plan.Budgets))
	_, _, err := runWithBudget(context.Background(), plan, func(ctx context.Context) (procexec.ExecResult, error) {
		observed = append(observed, observedDeadlineBudget(ctx))
		<-ctx.Done()
		return procexec.ExecResult{}, ctx.Err()
	})
	assertBudgetExhausted(t, err, "ceiling")
	if len(observed) != len(plan.Budgets) {
		t.Fatalf("observed %d attempts, want %d", len(observed), len(plan.Budgets))
	}
	for index, budget := range observed {
		if budget > policy.PerAttemptCeiling+20*time.Millisecond {
			t.Fatalf("observed budget %d=%v exceeds per-attempt ceiling %v", index, budget, policy.PerAttemptCeiling)
		}
	}
}

func TestBudgetRunnerDoesNotCapCumulativeTime(t *testing.T) {
	ceiling := 90 * time.Millisecond
	plan := runnerTestPlan(
		[]time.Duration{40 * time.Millisecond, 60 * time.Millisecond, ceiling},
		ceiling,
		5,
	)
	observed := make([]time.Duration, 0, len(plan.Budgets))
	_, _, err := runWithBudget(context.Background(), plan, func(ctx context.Context) (procexec.ExecResult, error) {
		observed = append(observed, observedDeadlineBudget(ctx))
		<-ctx.Done()
		return procexec.ExecResult{}, ctx.Err()
	})
	assertBudgetExhausted(t, err, "ceiling")
	var total time.Duration
	for _, budget := range observed {
		total += budget
	}
	if len(observed) != len(plan.Budgets) {
		t.Fatalf("observed %d attempts, want all %d attempts", len(observed), len(plan.Budgets))
	}
	if total <= ceiling {
		t.Fatalf("cumulative observed budget %v was capped at %v", total, ceiling)
	}
}

func TestBudgetRunnerParentDeadlineSuppressesRetry(t *testing.T) {
	plan := runnerTestPlan([]time.Duration{100 * time.Millisecond, 800 * time.Millisecond}, 800*time.Millisecond, 3)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	observed := make([]time.Duration, 0, 1)
	_, decision, err := runWithBudget(ctx, plan, func(ctx context.Context) (procexec.ExecResult, error) {
		observed = append(observed, observedDeadlineBudget(ctx))
		<-ctx.Done()
		return procexec.ExecResult{}, ctx.Err()
	})
	assertBudgetExhausted(t, err, "parent_deadline")
	assertObservedBudgets(t, observed, plan.Budgets[:1])
	assertCompleteDecision(t, decision, plan, 1, plan.Budgets[:1], "parent_deadline")
}

func TestBudgetRunnerParentCancellationKeepsCleanupFailure(t *testing.T) {
	plan := runnerTestPlan([]time.Duration{time.Second, 2 * time.Second}, 2*time.Second, 2)
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	_, _, err := runWithBudget(ctx, plan, func(attempt context.Context) (procexec.ExecResult, error) {
		calls++
		cancel()
		<-attempt.Done()
		return procexec.ExecResult{}, errors.Join(attempt.Err(), fmt.Errorf("%w: terminate failed", procexec.ErrExecCleanupFailed))
	})
	if calls != 1 {
		t.Fatalf("calls=%d, want 1", calls)
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v, want wrapped parent cancellation", err)
	}
	if !errors.Is(err, procexec.ErrExecCleanupFailed) {
		t.Fatalf("error=%v, want the cleanup failure preserved", err)
	}
	if errors.Is(err, ErrTestBudgetExhausted) {
		t.Fatalf("parent cancellation returned budget exhaustion: %v", err)
	}
}

func TestBudgetRunnerNeverRetriesAfterCleanupFailure(t *testing.T) {
	plan := runnerTestPlan([]time.Duration{80 * time.Millisecond, 120 * time.Millisecond}, 120*time.Millisecond, 3)
	calls := 0
	_, _, err := runWithBudget(context.Background(), plan, func(ctx context.Context) (procexec.ExecResult, error) {
		calls++
		<-ctx.Done()
		return procexec.ExecResult{}, errors.Join(ctx.Err(), fmt.Errorf("%w: terminate failed", procexec.ErrExecCleanupFailed))
	})
	if calls != 1 {
		t.Fatalf("calls=%d, want 1", calls)
	}
	if !errors.Is(err, procexec.ErrExecCleanupFailed) {
		t.Fatalf("error=%v, want cleanup failure", err)
	}
	if errors.Is(err, ErrTestBudgetExhausted) {
		t.Fatalf("cleanup failure returned budget exhaustion: %v", err)
	}
}

func runnerTestPlan(budgets []time.Duration, cap time.Duration, maxAttempts int) budgetPlan {
	return budgetPlan{
		TargetCount:       1,
		Estimate:          2 * time.Millisecond,
		EffectiveEstimate: 2 * time.Millisecond,
		InitialBudget:     budgets[0],
		Budgets:           append([]time.Duration(nil), budgets...),
		Ceiling:           cap,
		EffectiveCap:      cap,
		Basis:             "seed",
		MaxAttempts:       maxAttempts,
	}
}

func observedDeadlineBudget(ctx context.Context) time.Duration {
	deadline, ok := ctx.Deadline()
	if !ok {
		return 0
	}
	return time.Until(deadline)
}

func assertObservedBudgets(t *testing.T, observed, want []time.Duration) {
	t.Helper()
	if len(observed) != len(want) {
		t.Fatalf("observed budgets %v, want %d entries %v", observed, len(want), want)
	}
	for index := range want {
		delta := want[index] - observed[index]
		if delta < 0 {
			delta = -delta
		}
		// Tolerance absorbs scheduler delay between WithTimeout and the fake's
		// first line under heavily parallel `go test`; budgets are >= 40ms apart.
		if delta > 25*time.Millisecond {
			t.Fatalf("observed budget[%d]=%v, want %v (delta %v)", index, observed[index], want[index], delta)
		}
	}
}

func assertBudgetExhausted(t *testing.T, err error, reason string) {
	t.Helper()
	var exhausted *BudgetExhaustedError
	if !errors.As(err, &exhausted) {
		t.Fatalf("error=%v, want *BudgetExhaustedError", err)
	}
	if !errors.Is(err, ErrTestBudgetExhausted) {
		t.Fatalf("error=%v, want ErrTestBudgetExhausted", err)
	}
	if exhausted.Decision.Reason != reason {
		t.Fatalf("reason=%q, want %q", exhausted.Decision.Reason, reason)
	}
}

func assertCompleteDecision(
	t *testing.T,
	decision *TimeoutDecision,
	plan budgetPlan,
	attempts int,
	budgets []time.Duration,
	reason string,
) {
	t.Helper()
	if decision == nil {
		t.Fatal("decision is nil")
	}
	wantMs := make([]int64, len(budgets))
	for index, budget := range budgets {
		wantMs[index] = budget.Milliseconds()
	}
	if decision.SelectedTargets != plan.TargetCount ||
		decision.EstimateMs != plan.Estimate.Milliseconds() ||
		decision.InitialBudgetMs != plan.InitialBudget.Milliseconds() ||
		decision.CeilingMs != plan.EffectiveCap.Milliseconds() ||
		decision.Attempts != attempts ||
		decision.Basis != plan.Basis ||
		decision.Reason != reason ||
		!equalInt64s(decision.BudgetsMs, wantMs) {
		t.Fatalf("decision=%+v, want populated decision for %d attempts with budgets %v reason %q",
			decision, attempts, wantMs, reason)
	}
}

func equalInt64s(left, right []int64) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
