package testgraph

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
)

func runWithBudget(
	ctx context.Context,
	plan budgetPlan,
	run func(context.Context) (procexec.ExecResult, error),
) (procexec.ExecResult, *TimeoutDecision, error) {
	decision := &TimeoutDecision{
		Basis:           plan.Basis,
		SelectedTargets: plan.TargetCount,
		EstimateMs:      plan.Estimate.Milliseconds(),
		InitialBudgetMs: plan.InitialBudget.Milliseconds(),
		CeilingMs:       plan.EffectiveCap.Milliseconds(),
	}
	for index, budget := range plan.Budgets {
		if index >= plan.MaxAttempts {
			decision.Reason = "max_attempts"
			return procexec.ExecResult{}, decision, &BudgetExhaustedError{Decision: *decision}
		}
		decision.Attempts = index + 1
		decision.BudgetsMs = append(decision.BudgetsMs, budget.Milliseconds())

		attemptCtx, cancel := context.WithTimeout(ctx, budget)
		result, execErr := run(attemptCtx)
		attemptErr := attemptCtx.Err()
		cancel()

		if execErr == nil {
			return result, decision, nil
		}
		if result.ExitCode != 0 {
			return result, decision, execErr
		}
		if parentErr := parentContextError(ctx); parentErr != nil {
			wrapped := fmt.Errorf("execute test attempt under parent: %w", parentErr)
			if errors.Is(execErr, procexec.ErrExecCleanupFailed) {
				// Keep the cleanup-failure signal: descendants may still be running.
				wrapped = errors.Join(wrapped, execErr)
			}
			return result, decision, wrapped
		}
		if !errors.Is(execErr, context.DeadlineExceeded) ||
			!errors.Is(attemptErr, context.DeadlineExceeded) ||
			errors.Is(execErr, procexec.ErrExecCleanupFailed) {
			return result, decision, execErr
		}

		reason := ""
		switch {
		case budget >= plan.EffectiveCap:
			reason = "ceiling"
		case decision.Attempts >= plan.MaxAttempts || index+1 >= len(plan.Budgets):
			reason = "max_attempts"
		case plan.Budgets[index+1] <= budget:
			reason = "max_attempts"
		case !nextBudgetFitsParent(ctx, plan.Budgets[index+1]):
			reason = "parent_deadline"
		}
		if reason != "" {
			decision.Reason = reason
			return result, decision, &BudgetExhaustedError{Decision: *decision}
		}
	}
	decision.Reason = "max_attempts"
	return procexec.ExecResult{}, decision, &BudgetExhaustedError{Decision: *decision}
}

func parentContextError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline, ok := ctx.Deadline()
	if ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return nil
}

func nextBudgetFitsParent(ctx context.Context, budget time.Duration) bool {
	deadline, ok := ctx.Deadline()
	return !ok || time.Until(deadline) >= budget
}
