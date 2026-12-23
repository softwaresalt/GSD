package testgraph

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestTimeoutPolicyInitialBudgetScalesWithTargets(t *testing.T) {
	policy := defaultTimeoutPolicy()
	one := mustBudgetPlan(t, mustBudgetInputs(t, []string{"one"}, nil, policy), policy)
	two := mustBudgetPlan(t, mustBudgetInputs(t, []string{"one", "two"}, nil, policy), policy)
	if two.InitialBudget <= one.InitialBudget {
		t.Fatalf("two-target initial budget %v <= one-target budget %v", two.InitialBudget, one.InitialBudget)
	}

	history := map[string]float64{"one": 10000, "two": 10000}
	one = mustBudgetPlan(t, mustBudgetInputs(t, []string{"one"}, history, policy), policy)
	two = mustBudgetPlan(t, mustBudgetInputs(t, []string{"one", "two"}, history, policy), policy)
	if two.InitialBudget <= one.InitialBudget {
		t.Fatalf("history two-target initial budget %v <= one-target budget %v", two.InitialBudget, one.InitialBudget)
	}
}

func TestTimeoutPolicyCeilingIsGraphRelative(t *testing.T) {
	policy := defaultTimeoutPolicy()
	policy.PerAttemptCeilingDisabled = true
	small := mustBudgetPlan(t, mustBudgetInputs(t, []string{"one"}, nil, policy), policy)
	large := mustBudgetPlan(
		t,
		mustBudgetInputs(t, []string{"one", "two", "three", "four"}, nil, policy),
		policy,
	)
	if large.Ceiling <= small.Ceiling {
		t.Fatalf("large graph ceiling %v <= small graph ceiling %v", large.Ceiling, small.Ceiling)
	}
	if small.Ceiling != 245*time.Second {
		t.Fatalf("small graph ceiling %v, want 245s", small.Ceiling)
	}
}

func TestTimeoutPolicySmallGraphKeepsFastDefault(t *testing.T) {
	policy := defaultTimeoutPolicy()
	plan := mustBudgetPlan(t, mustBudgetInputs(t, []string{"one"}, nil, policy), policy)
	want := []time.Duration{125 * time.Second, 187500 * time.Millisecond, 245 * time.Second}
	if !equalDurations(plan.Budgets, want) {
		t.Fatalf("small graph budgets %v, want %v", plan.Budgets, want)
	}
	if plan.InitialBudget >= plan.Ceiling {
		t.Fatalf("initial budget %v must be below ceiling %v", plan.InitialBudget, plan.Ceiling)
	}
}

func TestTimeoutPolicyBackoffSequenceBoundedByCeiling(t *testing.T) {
	policy := defaultTimeoutPolicy()
	policy.PerAttemptCeilingDisabled = true
	inputs := mustBudgetInputs(t, []string{"one", "two", "three"}, nil, policy)
	plan := mustBudgetPlan(t, inputs, policy)
	assertStrictBudgetSequence(t, plan)
	if got := plan.Budgets[len(plan.Budgets)-1]; got != plan.EffectiveCap {
		t.Fatalf("last budget %v, effective cap %v", got, plan.EffectiveCap)
	}
	if len(plan.Budgets) != 3 {
		t.Fatalf("budgets %v, want the initial, grown and clamped final attempts", plan.Budgets)
	}
	if plan.Budgets[1] != scaleDuration(plan.Budgets[0], policy.Growth) {
		t.Fatalf("second budget %v does not apply growth %v", plan.Budgets[1], policy.Growth)
	}

	policy.Headroom = policy.CeilingFactor
	oneAttempt := mustBudgetPlan(t, inputs, policy)
	if len(oneAttempt.Budgets) != 1 || oneAttempt.Budgets[0] != oneAttempt.EffectiveCap {
		t.Fatalf("headroom at ceiling produced %v, want one capped attempt", oneAttempt.Budgets)
	}
}

func TestTimeoutPolicyPerAttemptCeilingClamp(t *testing.T) {
	if PerAttemptSupervisionCeiling != 75*time.Minute {
		t.Fatalf("PerAttemptSupervisionCeiling=%v, want 75m", PerAttemptSupervisionCeiling)
	}
	policy := defaultTimeoutPolicy()
	if policy.PerAttemptCeiling != PerAttemptSupervisionCeiling || policy.PerAttemptCeilingDisabled {
		t.Fatalf("default per-attempt ceiling = %v, disabled=%v", policy.PerAttemptCeiling, policy.PerAttemptCeilingDisabled)
	}

	small := mustBudgetPlan(t, mustBudgetInputs(t, []string{"one"}, nil, policy), policy)
	for _, budget := range small.Budgets {
		if budget >= PerAttemptSupervisionCeiling {
			t.Fatalf("small graph budget %v unexpectedly reaches supervision ceiling", budget)
		}
	}

	targets := make([]string, 19)
	for i := range targets {
		targets[i] = string(rune('a' + i))
	}
	largeInputs := mustBudgetInputs(t, targets, nil, policy)
	large := mustBudgetPlan(t, largeInputs, policy)
	want := []time.Duration{2375 * time.Second, 3562500 * time.Millisecond, 4500 * time.Second}
	if !equalDurations(large.Budgets, want) {
		t.Fatalf("19-target budgets %v, want %v", large.Budgets, want)
	}
	var total time.Duration
	for _, budget := range large.Budgets {
		if budget > PerAttemptSupervisionCeiling {
			t.Fatalf("attempt budget %v exceeds per-attempt ceiling", budget)
		}
		total = addDuration(total, budget)
	}
	if total <= PerAttemptSupervisionCeiling {
		t.Fatalf("cumulative budgets %v unexpectedly capped at %v", total, PerAttemptSupervisionCeiling)
	}

	disabled := policy
	disabled.PerAttemptCeilingDisabled = true
	disabled.PerAttemptCeiling = 0
	unclamped := mustBudgetPlan(t, largeInputs, disabled)
	if unclamped.EffectiveCap != unclamped.Ceiling || unclamped.EffectiveCap <= large.EffectiveCap {
		t.Fatalf("disabled effective cap %v, graph ceiling %v, default cap %v",
			unclamped.EffectiveCap, unclamped.Ceiling, large.EffectiveCap)
	}
}

func TestTimeoutPolicyRejectsInvalidParameters(t *testing.T) {
	valid := defaultTimeoutPolicy()
	inputs := budgetInputs{
		TargetCount: 1,
		Estimates:   []time.Duration{time.Minute},
		Basis:       "seed",
	}
	tests := []struct {
		name   string
		mutate func(*timeoutPolicy)
	}{
		{"max attempts zero", func(p *timeoutPolicy) { p.MaxAttempts = 0 }},
		{"max attempts over eight", func(p *timeoutPolicy) { p.MaxAttempts = 9 }},
		{"growth below minimum", func(p *timeoutPolicy) { p.Growth = 1.0 }},
		{"headroom above ceiling", func(p *timeoutPolicy) { p.Headroom = p.CeilingFactor + 1 }},
		{"zero ceiling", func(p *timeoutPolicy) { p.PerAttemptCeiling = 0 }},
		{"zero overhead", func(p *timeoutPolicy) { p.OverheadPerTarget = 0 }},
		{"zero seed", func(p *timeoutPolicy) { p.SeedPerTarget = 0 }},
		{"zero floor", func(p *timeoutPolicy) { p.FloorFraction = 0 }},
		{"nan factor", func(p *timeoutPolicy) { p.CeilingFactor = math.NaN() }},
		{"infinite factor", func(p *timeoutPolicy) { p.PerTargetCapFactor = math.Inf(1) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			policy := valid
			test.mutate(&policy)
			if _, err := planBudgets(inputs, policy); err == nil {
				t.Fatalf("invalid policy accepted: %+v", policy)
			}
		})
	}

	if _, err := budgetInputsFromHistory(nil, nil, valid); err == nil {
		t.Fatal("zero-target history input accepted")
	}
	if _, err := planBudgets(budgetInputs{}, valid); err == nil {
		t.Fatal("zero-target plan accepted")
	}
	if _, err := planBudgets(budgetInputs{TargetCount: 1, Estimates: []time.Duration{0}, Basis: "seed"}, valid); err == nil {
		t.Fatal("zero estimate accepted")
	}
}

func TestTimeoutPolicyIgnoresNonFiniteHistory(t *testing.T) {
	policy := defaultTimeoutPolicy()
	selected := []string{"inf", "nan", "huge", "negative", "zero", "known"}
	observed := map[string]float64{
		"inf":      math.Inf(1),
		"nan":      math.NaN(),
		"huge":     1e300,
		"negative": -1,
		"zero":     0,
		"known":    2000,
	}
	inputs := mustBudgetInputs(t, selected, observed, policy)
	if inputs.Basis != "mixed" {
		t.Fatalf("basis=%q, want mixed", inputs.Basis)
	}
	if got := inputs.Estimates[2]; got != 4*time.Minute {
		t.Fatalf("huge known history was not capped: estimate %v", got)
	}
	for i := 0; i < 2; i++ {
		if inputs.Estimates[i] != 121*time.Second {
			t.Fatalf("unknown %q estimate %v, want 121s mean", selected[i], inputs.Estimates[i])
		}
	}
	plan := mustBudgetPlan(t, inputs, policy)
	assertStrictBudgetSequence(t, plan)
	for _, budget := range plan.Budgets {
		// time.Duration is an integer: it can neither be NaN nor Inf, so assert
		// positivity and that no saturated overflow value was produced.
		if budget <= 0 || budget == time.Duration(math.MaxInt64) {
			t.Fatalf("unsafe budget %v", budget)
		}
	}
}

func TestBudgetExhaustedErrorIsTyped(t *testing.T) {
	original := &BudgetExhaustedError{Decision: TimeoutDecision{
		Attempts:  2,
		BudgetsMs: []int64{1000, 1500},
		CeilingMs: 1500,
		Basis:     "seed",
		Reason:    "ceiling",
	}}
	var err error = original
	var typed *BudgetExhaustedError
	if !errors.As(err, &typed) {
		t.Fatalf("errors.As(%T) failed: %v", err, err)
	}
	if !errors.Is(err, ErrTestBudgetExhausted) {
		t.Fatalf("errors.Is(ErrTestBudgetExhausted) failed: %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("errors.Is(context.DeadlineExceeded) failed: %v", err)
	}
	if got := err.Error(); !strings.HasPrefix(got, "test budget exhausted:") {
		t.Fatalf("error %q lacks required prefix", got)
	}

	bounded := &BudgetExhaustedError{Decision: TimeoutDecision{
		Attempts:  20,
		BudgetsMs: make([]int64, 20),
		CeilingMs: -1,
		Basis:     "secret value",
		Reason:    "secret reason",
	}}
	message := bounded.Error()
	if strings.Contains(message, "secret") || strings.Count(message, "0") > 10 {
		t.Fatalf("error message is not enum-only and bounded: %q", message)
	}
}

func mustBudgetInputs(
	t *testing.T,
	selected []string,
	observed map[string]float64,
	policy timeoutPolicy,
) budgetInputs {
	t.Helper()
	inputs, err := budgetInputsFromHistory(selected, observed, policy)
	if err != nil {
		t.Fatal(err)
	}
	return inputs
}

func mustBudgetPlan(t *testing.T, inputs budgetInputs, policy timeoutPolicy) budgetPlan {
	t.Helper()
	plan, err := planBudgets(inputs, policy)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func equalDurations(got, want []time.Duration) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func assertStrictBudgetSequence(t *testing.T, plan budgetPlan) {
	t.Helper()
	if len(plan.Budgets) == 0 {
		t.Fatal("empty budget sequence")
	}
	for i, budget := range plan.Budgets {
		if budget > plan.EffectiveCap {
			t.Fatalf("budget[%d]=%v exceeds effective cap %v", i, budget, plan.EffectiveCap)
		}
		if i > 0 && budget <= plan.Budgets[i-1] {
			t.Fatalf("budget sequence is not strictly increasing: %v", plan.Budgets)
		}
	}
}
