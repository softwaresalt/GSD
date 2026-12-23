package testgraph

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"
)

// PerAttemptSupervisionCeiling is the operator-chosen upper bound for one
// selective-test attempt. It is a per-attempt clamp, not a cumulative cap.
const PerAttemptSupervisionCeiling = 75 * time.Minute

// ErrTestBudgetExhausted identifies a selective test run whose retry budget
// cannot safely be extended.
var ErrTestBudgetExhausted = errors.New("test budget exhausted")

type timeoutPolicy struct {
	Headroom                  float64
	OverheadPerTarget         time.Duration
	SeedPerTarget             time.Duration
	FloorFraction             float64
	CeilingFactor             float64
	Growth                    float64
	MaxAttempts               int
	PerTargetCapFactor        float64
	PerAttemptCeiling         time.Duration
	PerAttemptCeilingDisabled bool
}

type budgetInputs struct {
	TargetCount int
	Estimates   []time.Duration
	Basis       string
}

type budgetPlan struct {
	TargetCount       int
	Estimate          time.Duration
	EffectiveEstimate time.Duration
	InitialBudget     time.Duration
	Budgets           []time.Duration
	Ceiling           time.Duration
	EffectiveCap      time.Duration
	Basis             string
	MaxAttempts       int
}

// TimeoutDecision describes the bounded timeout-policy decision for one run.
type TimeoutDecision struct {
	Basis           string  `json:"basis"`
	SelectedTargets int     `json:"selected_targets"`
	EstimateMs      int64   `json:"estimate_ms"`
	InitialBudgetMs int64   `json:"initial_budget_ms"`
	CeilingMs       int64   `json:"ceiling_ms"`
	Attempts        int     `json:"attempts"`
	BudgetsMs       []int64 `json:"budgets_ms"`
	Reason          string  `json:"reason,omitempty"`
}

// BudgetExhaustedError reports why a selective test run stopped retrying.
type BudgetExhaustedError struct {
	Decision TimeoutDecision
}

func (e *BudgetExhaustedError) Error() string {
	if e == nil {
		return "test budget exhausted:"
	}
	attempts := max(min(e.Decision.Attempts, 8), 0)
	budgets := e.Decision.BudgetsMs
	if len(budgets) > attempts && attempts > 0 {
		budgets = budgets[:attempts]
	}
	if len(budgets) > 8 {
		budgets = budgets[:8]
	}
	return fmt.Sprintf(
		"test budget exhausted: attempts=%d budgets_ms=%v ceiling_ms=%d basis=%s reason=%s",
		attempts,
		budgets,
		max(e.Decision.CeilingMs, 0),
		enumBasis(e.Decision.Basis),
		enumReason(e.Decision.Reason),
	)
}

// Is reports both the sentinel budget condition and the deadline condition.
func (e *BudgetExhaustedError) Is(target error) bool {
	return target == ErrTestBudgetExhausted || target == context.DeadlineExceeded
}

// Unwrap preserves the existing deadline classification.
func (e *BudgetExhaustedError) Unwrap() error {
	return context.DeadlineExceeded
}

func defaultTimeoutPolicy() timeoutPolicy {
	return timeoutPolicy{
		Headroom:           2.0,
		OverheadPerTarget:  5 * time.Second,
		SeedPerTarget:      60 * time.Second,
		FloorFraction:      0.5,
		CeilingFactor:      4.0,
		Growth:             1.5,
		MaxAttempts:        5,
		PerTargetCapFactor: 4.0,
		PerAttemptCeiling:  PerAttemptSupervisionCeiling,
	}
}

func (p timeoutPolicy) validate() error {
	factors := []struct {
		name  string
		value float64
	}{
		{"headroom", p.Headroom},
		{"floor_fraction", p.FloorFraction},
		{"ceiling_factor", p.CeilingFactor},
		{"growth", p.Growth},
		{"per_target_cap_factor", p.PerTargetCapFactor},
	}
	for _, factor := range factors {
		if math.IsNaN(factor.value) || math.IsInf(factor.value, 0) || factor.value <= 0 {
			return fmt.Errorf("timeout policy %s must be finite and positive", factor.name)
		}
	}
	if p.OverheadPerTarget <= 0 || p.SeedPerTarget <= 0 {
		return errors.New("timeout policy per-target durations must be positive")
	}
	if p.Growth < 1.01 {
		return errors.New("timeout policy growth must be at least 1.01")
	}
	if p.Headroom > p.CeilingFactor {
		return errors.New("timeout policy headroom exceeds ceiling factor")
	}
	if p.MaxAttempts < 1 || p.MaxAttempts > 8 {
		return errors.New("timeout policy max attempts must be between 1 and 8")
	}
	if !p.PerAttemptCeilingDisabled && p.PerAttemptCeiling <= 0 {
		return errors.New("timeout policy per-attempt ceiling must be positive")
	}
	return nil
}

func budgetInputsFromHistory(
	selected []string,
	observedMs map[string]float64,
	policy timeoutPolicy,
) (budgetInputs, error) {
	if err := policy.validate(); err != nil {
		return budgetInputs{}, err
	}
	if len(selected) == 0 {
		return budgetInputs{}, errors.New("timeout budget requires at least one selected target")
	}

	maxPerTarget := scaleDuration(policy.SeedPerTarget, policy.PerTargetCapFactor)
	known := make(map[string]time.Duration, len(selected))
	knownSum := time.Duration(0)
	knownCount := 0
	for _, target := range selected {
		value, ok := observedMs[target]
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
			continue
		}
		estimate := durationFromMilliseconds(value)
		if estimate > maxPerTarget {
			estimate = maxPerTarget
		}
		if previous, ok := known[target]; ok {
			if estimate <= previous {
				continue
			}
			knownSum = addDuration(knownSum-previous, estimate)
		} else {
			knownSum = addDuration(knownSum, estimate)
			knownCount++
		}
		known[target] = estimate
	}

	fill := policy.SeedPerTarget
	basis := "seed"
	if knownCount > 0 {
		fill = time.Duration(int64(knownSum) / int64(knownCount))
		basis = "mixed"
		if knownCount == len(selected) {
			basis = "history"
		}
	}

	estimates := make([]time.Duration, 0, len(selected))
	for _, target := range selected {
		if estimate, ok := known[target]; ok {
			estimates = append(estimates, estimate)
		} else {
			estimates = append(estimates, fill)
		}
	}
	return budgetInputs{
		TargetCount: len(selected),
		Estimates:   estimates,
		Basis:       basis,
	}, nil
}

func planBudgets(inputs budgetInputs, policy timeoutPolicy) (budgetPlan, error) {
	if err := policy.validate(); err != nil {
		return budgetPlan{}, err
	}
	if inputs.TargetCount <= 0 {
		return budgetPlan{}, errors.New("timeout budget target count must be positive")
	}
	if len(inputs.Estimates) != inputs.TargetCount {
		return budgetPlan{}, errors.New("timeout budget inputs must cover selected targets")
	}
	if !validBasis(inputs.Basis) {
		return budgetPlan{}, errors.New("timeout budget inputs contain an invalid basis")
	}

	estimate := time.Duration(0)
	for _, value := range inputs.Estimates {
		if value <= 0 {
			return budgetPlan{}, errors.New("timeout budget estimates must be positive")
		}
		estimate = addDuration(estimate, value)
	}
	floor := scaleDuration(
		multiplyDuration(policy.SeedPerTarget, int64(inputs.TargetCount)),
		policy.FloorFraction,
	)
	effectiveEstimate := max(estimate, floor)
	overhead := multiplyDuration(policy.OverheadPerTarget, int64(inputs.TargetCount))
	initial := addDuration(scaleDuration(effectiveEstimate, policy.Headroom), overhead)
	ceiling := addDuration(scaleDuration(effectiveEstimate, policy.CeilingFactor), overhead)
	if initial > ceiling {
		return budgetPlan{}, errors.New("timeout policy initial budget exceeds ceiling")
	}

	effectiveCap := ceiling
	if !policy.PerAttemptCeilingDisabled && policy.PerAttemptCeiling < effectiveCap {
		effectiveCap = policy.PerAttemptCeiling
	}
	plan := budgetPlan{
		TargetCount:       inputs.TargetCount,
		Estimate:          estimate,
		EffectiveEstimate: effectiveEstimate,
		InitialBudget:     initial,
		Ceiling:           ceiling,
		EffectiveCap:      effectiveCap,
		Basis:             inputs.Basis,
		MaxAttempts:       policy.MaxAttempts,
	}

	next := min(initial, effectiveCap)
	for range policy.MaxAttempts {
		plan.Budgets = append(plan.Budgets, next)
		if next == effectiveCap {
			break
		}
		grown := min(scaleDuration(next, policy.Growth), effectiveCap)
		if grown <= next {
			grown = effectiveCap
		}
		next = grown
	}
	return plan, nil
}

func durationFromMilliseconds(value float64) time.Duration {
	return scaleDuration(time.Millisecond, value)
}

func scaleDuration(value time.Duration, factor float64) time.Duration {
	if value <= 0 || factor <= 0 || math.IsNaN(factor) {
		return 0
	}
	scaled := float64(value) * factor
	if math.IsNaN(scaled) || scaled <= 0 {
		return 0
	}
	if math.IsInf(scaled, 1) || scaled >= float64(math.MaxInt64) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(math.Ceil(scaled))
}

func multiplyDuration(value time.Duration, factor int64) time.Duration {
	if factor <= 0 || value <= 0 {
		return 0
	}
	if value > time.Duration(math.MaxInt64/factor) {
		return time.Duration(math.MaxInt64)
	}
	return value * time.Duration(factor)
}

func addDuration(left, right time.Duration) time.Duration {
	if left < 0 || right < 0 {
		return 0
	}
	if left > time.Duration(math.MaxInt64)-right {
		return time.Duration(math.MaxInt64)
	}
	return left + right
}

func validBasis(basis string) bool {
	return basis == "history" || basis == "mixed" || basis == "seed"
}

func enumBasis(basis string) string {
	if validBasis(basis) {
		return basis
	}
	return "seed"
}

func enumReason(reason string) string {
	switch reason {
	case "ceiling", "parent_deadline", "max_attempts":
		return reason
	default:
		return "max_attempts"
	}
}
