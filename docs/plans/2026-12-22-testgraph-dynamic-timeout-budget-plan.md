---
plan_id: testgraph-dynamic-timeout-budget
revision: 3
plan_revision: 3
plan_path: docs/plans/2026-12-22-testgraph-dynamic-timeout-budget-plan.md
title: "Graph-relative timeout policy for selective test execution"
description: "Prerequisite for 252.001-T in shipment 260-S: replace the hard-coded 1800s deadline in RunSelectiveSinceContext with a graph-relative budget, bounded deterministic retry-backoff and a documented 75-minute per-attempt supervision ceiling."
doc_type: plan
status: planned
source: docs/decisions/2026-12-22-testgraph-dynamic-timeout-budget-deliberation.md
source_spec: docs/product-specs/2026-12-22-testgraph-dynamic-timeout-budget-spec.md
source_stash_id: "CC970366"
source_stash_deferred_id: "C78FE219"
shipment_id: "260-S"
created_at: "2026-12-22T00:55:00Z"
workflow_pr_mode: combined
enforce_session_per_shipment: true
implementation_branch: feat/hermetic-git-binding-fixtures
requires_plan_hardening: "yes"
plan_hardening_status: hardened
verification_cadence: per_task_full
skip_plan: false
skip_review: false
force_harvest_no_gates: false
owned_paths:
  - internal/procexec/exec.go
  - internal/procexec/exec_test.go
  - internal/testgraph/timeout_policy.go
  - internal/testgraph/timeout_policy_test.go
  - internal/testgraph/timeout_runner.go
  - internal/testgraph/timeout_runner_test.go
  - internal/testgraph/testgraph.go
  - internal/testgraph/testgraph_history_test.go
  - internal/testgraph/testgraph_timeout_test.go
review_manifest: docs/reviews/testgraph-dynamic-timeout-budget-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 2) -\u003e docs/reviews/testgraph-dynamic-timeout-budget-plan-review.md"
  - "review attempt 2: PASS (plan revision 3) -\u003e docs/reviews/testgraph-dynamic-timeout-budget-plan-review.md"
---

# Graph-Relative Timeout Policy for Selective Test Execution

## Problem Frame

`internal/testgraph/testgraph.go:1534` wraps every selective test run in
`context.WithTimeout(ctx, 1800*time.Second)`. A serialized `task-finish` that
selected 19 packages exceeded it and failed with exit 2, blocking `252.001-T`
(shipment `260-S`) although that task is correct. The operator requires that
timeouts are never hard-coded and instead scale with the test graph, with a
retry-backoff that grows the budget up to a graph-relative ceiling. The design
and its rationale are in
`docs/decisions/2026-12-22-testgraph-dynamic-timeout-budget-deliberation.md`
(D1-D13); acceptance checks are in
`docs/product-specs/2026-12-22-testgraph-dynamic-timeout-budget-spec.md`.
This plan is deliberately small: five units (the operator-approved maximum, after
the wiring unit was split to keep every unit small), one concern each, no framework.

### Review lineage disclosure

A six-persona review of an earlier, unconverged revision-1 draft of this same
plan was run at draft stage and **was not recorded** as an attempt: it found 0 P0
and 8 P1 (history inputs not exposed; non-finite/overflowing durations;
parent-versus-child discrimination; invisible `procexec` cleanup failure;
supervision clamp default; consumer contract; Ship selection discipline; vacuous
spec `-run` filters). The plan-review skill runs one full pass over the
**converged** plan, so this revision 2 folds all eight fixes and gets exactly one
full pass (attempt 1) plus at most one targeted delta pass (attempt 2). The
draft-stage findings are preserved in
`docs/memory/2026-12-22/testgraph-timeout-stage-intake.md`; nothing is reset or
evaded.

### Operator decisions (2026-12-21, binding)

- The 75-minute value is a **per-attempt (per test pass) ceiling**, not a
  cumulative cap: "75-minute ceiling needs to be per-test pass, NOT cumulative -
  that should be obvious in a backoff retry algo." Each attempt's budget is
  `min(graph-relative budget for that attempt, 75 minutes)` and never outlives the
  parent context. There is no cumulative cap on total time across attempts; total
  attempts are bounded by `MaxAttempts` and the parent context.
- Config override of the policy parameters is deferred (non-goal).
- The wiring work is split; five units is the operator-approved maximum, serial for
  now ("don't want to complicate things yet under unstable conditions").
- `252.001-T` finishes via Option a (a fresh revert plus re-apply bracket under a
  fresh snapshot; see Ship Execution Discipline).

### The 75-minute per-attempt ceiling, stated plainly

The per-attempt budget is graph-relative (`B0`, `Cmax` derive from impacted targets
and history). The 75 minutes is an **operator-chosen per-attempt supervision
ceiling**, a named, documented bound (`PerAttemptSupervisionCeiling`) applied as a
`min()` on each attempt's budget. It is never passed to `context.WithTimeout` as a
literal, it is not a total deadline and there is **no cumulative cap**. Worked
example (default policy, seed-only 19-target graph, no history): `E = 19*60s =
1140s`, `E_eff = max(1140s, 570s) = 1140s`, `Overhead = 19*5s = 95s`,
`B0 = 2*1140 + 95 = 2375s` (39.6 min), `Cmax = 4*1140 + 95 = 4655s` (77.6 min).
Attempts: 2375s (39.6 min), 3562.5s (59.4 min), then `min(5343.75s, 4655s, 4500s) =
4500s` (75 min, the per-attempt cap); the next budget would not be strictly larger,
so a timeout at the cap ends with reason `ceiling` after three attempts (worst case
about 174 minutes of total wall time if every attempt expires). Only the parent
context and `MaxAttempts` bound the total. Callers' parent contexts still win:
`task_finish.go` (`ctx := context.Background()`, line 38) and
`test_graph_cmd.go:174` carry no parent deadline; `internal/cli/ship_cmd.go:98` gives
its callers a 45-minute parent, so there the first attempt is cut at the parent
deadline (parent error, fail closed) and no retry starts. **Conflict, not changed
here:** the repository's build/test supervision/stall rule is 45 minutes
(`.github/instructions/circuit-breaker.instructions.md`, Stall Detection); a
supervising agent that kills a command at 45 minutes defeats any attempt longer than
that. This plan does not change that policy; alignment is routed to the deferred
stash `C78FE219` (whose text may still say "cumulative"; it is not edited).

### Non-goals

Config/env override of policy parameters; auditing other hard-coded timeouts
(`C78FE219`); changing circuit-breaker policy; changing receipts (schema `1.0.0`),
leases/sessions or File Budget machinery; a general timeout framework; Go's
per-package `go test -timeout` watchdog; a `task-finish --timeout` flag.

## Requirements Trace

| ID | Requirement | Unit |
| --- | --- | --- |
| AC1 | No constant total deadline: no `WithTimeout`/`WithDeadline` takes a literal or constant duration; the only constant is the named 75-minute per-attempt ceiling used as a `min()` clamp | U5 (AST), U2 (clamp) |
| AC2 | Initial budget scales proportionally with impacted-target count | U2 |
| AC3 | Retries use bounded deterministic backoff; each attempt stops at a graph-relative ceiling and never exceeds the 75-minute per-attempt ceiling; no cumulative cap | U2, U3 |
| AC4 | Parent cancellation, non-timeout errors and cleanup failure stay fail-closed | U1, U3 |
| AC5 | Small graphs keep a bounded fast default | U2, U5 |
| AC6 | Timeout decisions are typed, observable and pinned in the consumer message | U2, U5 |
| AC7 | `252.001-T` stays limited to its two paths | guard on every unit |

## Implementation Units

### U1 (0.001-T): Surface process-cleanup failure from the fixed-argv runner

- **Domain**: Go `internal/procexec`, error classification only.
- **Wave**: 1.
- **Depends on**: none.
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first through the existing private `runFixedArgvCommand` seam.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/procexec/exec.go`
- `internal/procexec/exec_test.go`

#### Changes

Add exported sentinel `ErrExecCleanupFailed`. In `ExecFixedArgv`, when the context has
expired and `runErr` is non-nil, classify `runErr` by **walking its leaves**
(`Unwrap() []error` for joins, `Unwrap() error` otherwise; never `errors.Is`/`errors.As`
alone, which would find an ordinary leaf inside a join and hide a failed terminate).
`runErr` is **ordinary** only when every leaf is an `*exec.ExitError`, a context error,
`os.ErrProcessDone` or `exec.ErrWaitDelay` (the process exited about when the context
expired; documented as ordinary); in that case keep returning plain `ctx.Err()`. When
any leaf is something else (the Windows Job terminate/quiesce failures joined in
`runFixedArgvWindowsJob`, including `errors.Join(ctxErr, terminateFailure)` on the
pre-resume expiry path, and the Unix `exec: ...cleanup process group` error), return
`errors.Join(ctx.Err(), fmt.Errorf("%w: %v", ErrExecCleanupFailed, runErr))`. This
keeps `errors.Is(err, context.DeadlineExceeded)` true for every existing caller and
adds only an additional signal; the non-expired-context paths, output-limit handling
and exit-code reporting are unchanged. No change to `exec_windows.go` or
`exec_unix.go`, and no new dependency.

#### Verification

Failure-first with the existing `runFixedArgvCommand` test seam (restored with
`t.Cleanup`). `ExecFixedArgv` returns at its pre-run `ctx.Err()` check before the
seam is called, so each fake runner must itself expire the context (cancel the parent
or block on `ctx.Done()`) and then return its error. `TestExecFixedArgvCleanupFailureIsDistinct`
(expired context plus a fake runner returning a non-ExitError error, and a second case
returning `errors.Join(ctxErr, errors.New("terminate failed"))`: `errors.Is` for both
`ErrExecCleanupFailed` and `context.DeadlineExceeded`) and
`TestExecFixedArgvOrdinaryKillKeepsPlainContextError` (expired context plus an
`ExitError`, a context error, `os.ErrProcessDone`, `exec.ErrWaitDelay` and a join of
only ordinary leaves: result is the plain context error, not `ErrExecCleanupFailed`;
existing deadline tests unchanged). Command:
`go test -count=1 -v ./internal/procexec -run 'TestExecFixedArgvCleanupFailureIsDistinct|TestExecFixedArgvOrdinaryKillKeepsPlainContextError'`
then `go test -count=1 ./internal/procexec`. The AC7 guard applies to this unit too.

### U2 (0.002-T): Pure timeout policy, input sanitization and typed budget error

- **Domain**: Go `internal/testgraph`, pure functions.
- **Wave**: 2.
- **Depends on**: U1 (0.001-T).
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first (compiling scaffold returning a constant budget, so the scaling assertions fail for real).
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/testgraph/timeout_policy.go`
- `internal/testgraph/timeout_policy_test.go`

#### Changes

Unexported types and functions (this package is the only consumer); export only
`ErrTestBudgetExhausted`, `*BudgetExhaustedError` and the telemetry type
`TimeoutDecision`. Add `timeoutPolicy` (`Headroom`, `OverheadPerTarget`,
`SeedPerTarget`, `FloorFraction`, `CeilingFactor`, `Growth`, `MaxAttempts`,
`PerTargetCapFactor`, `PerAttemptCeiling`, `PerAttemptCeilingDisabled`),
`defaultTimeoutPolicy()` (documented defaults from the deliberation) and the named,
documented constant `PerAttemptSupervisionCeiling = 75 * time.Minute`
(operator-chosen **per-attempt** supervision ceiling; the default policy's
`PerAttemptCeiling`; it is applied only as a `min()` clamp on each attempt's budget,
is never passed to `WithTimeout` as a literal and is not a cumulative cap). Add `budgetInputsFromHistory`
(pure; takes the selected node IDs, a per-node p90 map and the `ExecutionLog`
per-package durations) which treats any non-finite, negative or zero duration as
unknown, caps each known duration at `PerTargetCapFactor * SeedPerTarget` (a tampered
history or TSV cannot inflate a budget), takes the max observed per target and fills
unknown targets with the mean of the known ones, else the seed, recording the basis
`history|mixed|seed`. Add pure `planBudgets(inputs, policy)` returning
`E`, `E_eff = max(E, N*SeedPerTarget*FloorFraction)`, `B0 = Headroom*E_eff +
N*OverheadPerTarget`, `Cmax = CeilingFactor*E_eff + N*OverheadPerTarget` and the
sequence `a(k) = min(B0*Growth^k, Cmax, PerAttemptCeiling)` built iteratively, clamped at every step
(the sequence ends at the first attempt whose budget equals the effective cap
`min(Cmax, PerAttemptCeiling)`; it is strictly increasing before that),
using saturating float-to-`time.Duration` conversion (`>= float64(math.MaxInt64)`
saturates; `math.Ceil` rounding; saturating sums) and `MaxAttempts` (validated
`1..8`); there is no cumulative accounting or total cap in the policy. `N == 0`
is a validation error, not zero budgets. Validation requires all policy values
finite and positive, `Growth >= 1.01` (so the rounded sequence cannot stall below
the cap), `Headroom <= CeilingFactor`, `PerAttemptCeiling > 0`
unless `PerAttemptCeilingDisabled`, and rejects invalid policies (fail closed, never
defaulting silently). Add sentinel `ErrTestBudgetExhausted` and
`*BudgetExhaustedError` (attempt count, `budgets_ms` bounded by `MaxAttempts`, ceiling
ms, basis, reason `ceiling|parent_deadline|max_attempts`) whose message
starts `test budget exhausted:`, with `Is(ErrTestBudgetExhausted)` and `Unwrap()` to
`context.DeadlineExceeded`; the message carries only numbers and enum values. No I/O,
no clock, no globals.

#### Verification

Failure-first, explicit names (a filter that selects zero tests is a failure; Ship
confirms at least one `--- PASS` for each filter):
`TestTimeoutPolicyInitialBudgetScalesWithTargets`,
`TestTimeoutPolicyCeilingIsGraphRelative`,
`TestTimeoutPolicySmallGraphKeepsFastDefault`,
`TestTimeoutPolicyBackoffSequenceBoundedByCeiling` (strictly increasing until the
clamp; the clamped final step; `Headroom == CeilingFactor` gives one attempt),
`TestTimeoutPolicyPerAttemptCeilingClamp` (default carries the 75-minute constant; budgets
for a small graph are far below it; a large graph's attempt is clamped to it; the
seed-only 19-target example yields 2375s, 3562.5s, 4500s; disabling is
explicit; no cumulative cap exists in the sequence), `TestTimeoutPolicyRejectsInvalidParameters` (including `N == 0`,
`MaxAttempts > 8`), `TestTimeoutPolicyIgnoresNonFiniteHistory` (`Inf`, `NaN`, `1e300`,
negative: budgets positive, finite and monotone), `TestBudgetExhaustedErrorIsTyped`
(`errors.As` plus `errors.Is` for both targets). Command:
`go test -count=1 -v ./internal/testgraph -run 'TestTimeoutPolicy|TestBudgetExhaustedError'`
then `go test -count=1 ./internal/testgraph`. Backoff and ceiling assertions use
computed budgets, never elapsed wall time.

### U3 (0.003-T): Bounded retry loop with cancellation inheritance

- **Domain**: Go `internal/testgraph`, attempt loop.
- **Wave**: 3.
- **Depends on**: U2 (0.002-T).
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first with a fake run function that blocks on its context.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/testgraph/timeout_runner.go`
- `internal/testgraph/timeout_runner_test.go`

#### Changes

Add private `runWithBudget(ctx, plan budgetPlan, run func(context.Context) (procexec.ExecResult, error))`
returning the result, a bounded `*TimeoutDecision` and an error (the seam is a
function parameter, not a mutable global). Per attempt: pass the attempt budget
`a(k)` (already clamped to the per-attempt ceiling, but not to the parent) to
`context.WithTimeout(ctx, a(k))` so the parent deadline is inherited, call `run`, read
`attemptCtx.Err()` **before** calling `cancel()` (call it explicitly after the read;
never `defer` in the loop), then classify: success or a non-zero exit code returns
immediately (never retried); the expiry is **parent-owned** when `ctx.Err() != nil`
or the clock has reached `ctx.Deadline()`, and then the wrapped parent error is
returned (never `ErrTestBudgetExhausted`); a retry happens only when `execErr != nil`,
`errors.Is(execErr, context.DeadlineExceeded)`, the attempt context expired with
`DeadlineExceeded`, and the error is not `procexec.ErrExecCleanupFailed` (a cleanup
failure, exec/allowlist or output-limit error returns immediately, fail closed).
**Retry preconditions** (all required): a child-deadline expiry with a live parent;
the failed attempt did not already run at the effective per-attempt cap (it did:
stop with reason `ceiling`); the next budget is strictly larger than the failed
one; the next attempt fits in the remaining parent time (`ctx.Deadline()` minus now
is at least the next budget; otherwise stop with reason `parent_deadline`); and the
attempt count is below `MaxAttempts` (otherwise reason `max_attempts`). When several
stop conditions hold at once the reason precedence is fixed: `ceiling`, then
`max_attempts`, then `parent_deadline`. The 75-minute
value is a **per-attempt** ceiling only: there is **no cumulative cap** on total time
across attempts; total attempts are bounded by `MaxAttempts` and the parent
context. Deterministic: no jitter, no sleep. `procexec` keeps process-group/Job
cleanup and the loop starts the next attempt only after `run` has returned. No
exported API.

#### Verification

Failure-first. The fake `run` records the `ctx.Deadline()` it observes and blocks on
`ctx.Done()`; assertions use the observed budgets, never elapsed wall time, and use
ms-scale policies so tests stay fast and deterministic. Explicit names:
`TestBudgetRunnerRetriesOnlyChildDeadline`,
`TestBudgetRunnerNeverRetriesTestFailureOrExecError`,
`TestBudgetRunnerParentCancellationFailsClosed` (includes a parent deadline equal to
the clamped child deadline: one attempt, wrapped parent error),
`TestBudgetRunnerChildNeverOutlivesParent`, `TestBudgetRunnerStopsAtCeiling` (an
attempt that ran at the effective cap and expired ends with reason `ceiling`),
`TestBudgetRunnerStopsAtMaxAttempts` (reason `max_attempts` when `MaxAttempts` ends the
sequence before the cap),
`TestBudgetRunnerPerAttemptCeilingCapsEachAttempt` (no observed attempt budget exceeds
the per-attempt ceiling), `TestBudgetRunnerDoesNotCapCumulativeTime` (the sum of
observed attempt budgets may exceed the per-attempt ceiling; retries continue until
the cap, `MaxAttempts` or the parent forbids), `TestBudgetRunnerParentDeadlineSuppressesRetry`
(remaining parent time below the next budget: reason `parent_deadline`),
`TestBudgetRunnerNeverRetriesAfterCleanupFailure`. Commands (plain `|`):
`go test -count=1 -v ./internal/testgraph -run 'TestBudgetRunnerRetriesOnlyChildDeadline|TestBudgetRunnerNeverRetriesTestFailureOrExecError|TestBudgetRunnerParentCancellationFailsClosed|TestBudgetRunnerChildNeverOutlivesParent|TestBudgetRunnerStopsAtCeiling|TestBudgetRunnerStopsAtMaxAttempts|TestBudgetRunnerPerAttemptCeilingCapsEachAttempt|TestBudgetRunnerDoesNotCapCumulativeTime|TestBudgetRunnerParentDeadlineSuppressesRetry|TestBudgetRunnerNeverRetriesAfterCleanupFailure'`
then `go test -count=1 ./internal/testgraph`. Assertions must fail if the loop retries
on any error, retries after parent cancel or a cleanup failure, exceeds a per-attempt
ceiling, or imposes a cumulative cap.

### U4 (0.004-T): Behavior-preserving history extraction and private worker seam

- **Domain**: Go `internal/testgraph`, refactor only; the old deadline constant is still present.
- **Wave**: 4.
- **Depends on**: U3 (0.003-T).
- **Cadence**: `per_task_full`.
- **Execution posture**: characterization-first; tests are written against a compiling scaffold (an extraction helper that returns an empty map) so they fail for real, then pass once the extraction is real, with no change in observable behavior.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/testgraph/testgraph.go`
- `internal/testgraph/testgraph_history_test.go`

#### Changes

Extract the p90-by-node reader out of `withDurationEstimate` (testgraph.go:1161-1206)
into a helper that returns the per-node map (a target with no TSV row stays
**absent**, not zero) and have `withDurationEstimate` use it with byte-for-byte
unchanged output (`EstimatedDurationSumP90Ms`). Add a private
`selectedTargetDurations(g, sel)` that merges that map with `g.ExecutionLog`
`PackageDurationsMs` into the input `budgetInputsFromHistory` (U2) consumes. Move the
body of `RunSelectiveSinceContext` into a private worker
`runSelectiveSinceContext(ctx, ..., run func(context.Context, procexec.ExecSpec) (procexec.ExecResult, error))`
(the `252.001-T` private-seam pattern: no mutable global, no exported bypass; the worker
builds the `ExecSpec` after `resolveSelectiveRunner` and the environment setup, passes it
to `run`, and wraps the call into the context-only closure that U3's `runWithBudget`
takes); the
three public wrappers (`RunSelective`, `RunSelectiveSince`,
`RunSelectiveSinceContext`) always forward the real `procexec.ExecFixedArgv`. The
`policy` parameter is added in U5, where it is first used, to avoid an unused
parameter. The `1800*time.Second` deadline, telemetry, error text and persisted
records are **unchanged** in this unit. No other file changes.

#### Verification

Failure-first, explicit names:
`TestWithDurationEstimateOutputUnchangedAfterExtraction` (fixture TSV: identical sum
before and after the extraction), `TestP90ReaderLeavesUnknownTargetsAbsent`,
`TestSelectedTargetDurationsMergesP90AndExecutionLog` (max observed per target;
unknown stays unknown), `TestSelectiveWorkerUsesInjectedRunner` (a fake runner's
exit code, output and package timings flow through to `RunResult`/`RunRecord` exactly
as with the real runner), `TestSelectiveWorkerPropagatesRunnerError`. Commands
(plain `|`):
`go test -count=1 -v ./internal/testgraph -run 'TestWithDurationEstimateOutputUnchangedAfterExtraction|TestP90ReaderLeavesUnknownTargetsAbsent|TestSelectedTargetDurationsMergesP90AndExecutionLog|TestSelectiveWorkerUsesInjectedRunner|TestSelectiveWorkerPropagatesRunnerError'`,
then `go test -count=1 ./internal/testgraph ./internal/tokenomics` (existing tests
unchanged and green: behavior is preserved). The AC7 guard applies.

### U5 (0.005-T): Replace the constant deadline with the graph-relative budget and telemetry

- **Domain**: Go `internal/testgraph`, `RunSelectiveSinceContext` worker.
- **Wave**: 5.
- **Depends on**: U4 (0.004-T).
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first; the AST regression fails on the unmodified `1800*time.Second`.
- **Size**: M (estimated at or under two hours: one call site, three small structs/fields, one persisted record, one new test file); **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/testgraph/testgraph.go`
- `internal/testgraph/testgraph_timeout_test.go`

#### Changes

Add the `policy timeoutPolicy` parameter to the private worker (the public wrappers
always forward `defaultTimeoutPolicy()` and the real `procexec.ExecFixedArgv`).
Replace the `1800*time.Second` deadline with `budgetInputsFromHistory` (fed by
`selectedTargetDurations`) -> `planBudgets` -> `runWithBudget` around the run
function. Add pointer telemetry fields `TimeoutDecision *TimeoutDecision`
(`json:"timeout_decision,omitempty"`) on `RunResult` and a bounded summary on
`RunRecord`, setting the existing `TimedOut`/`Completed` fields (a struct value would
defeat `omitempty`). Persist a `RunRecord{Completed:false,TimedOut:true}` before
returning the typed error and join a failed `Save` onto the returned error; a
parent-cancel error persists nothing new beyond today. The error text stays
`execute selective tests: ...` wrapping the typed error. No `task_finish.go`, CLI,
config, schema or receipt change: `task-finish`
(`internal/workflow/task_finish.go:198-201`) prints `selective tests: <err>` and
exits 2, and a failing test returns the runner exit code; because exit 2 is shared
with other setup failures the machine-readable contract is the stderr text
`selective tests: execute selective tests: test budget exhausted:`, pinned by a test.
Recorded, not fixed: `gsd test-graph` (`test_graph_cmd.go:174-200`) returns 1 for the
same condition. The graph JSON has no schema or golden file; the new fields are
additive.

#### Verification

Failure-first, explicit names: `TestSelectiveRunHasNoConstantTotalDeadline` (go/parser
over every non-test file in `internal/testgraph`: no `WithTimeout`/`WithDeadline`
duration argument containing a `BasicLit` or an identifier resolving to a
package-level constant; negative fixtures prove both forms are caught),
`TestSelectiveRunSmallGraphUsesFastDefault` (private worker; asserts the budget the
fake run observed via `ctx.Deadline()`, not toolchain timing),
`TestSelectiveRunRecordsTimeoutTelemetry`, `TestSelectiveRunTimedOutRecordPersisted`,
`TestSelectiveRunBudgetErrorMessageContract` (wraps the error exactly as `task-finish`
does and asserts the prefix), `TestSelectiveRunBudgetInputsUseHistory` (history
changes basis and estimate through the real wiring),
`TestSelectiveRunPublicWrapperUsesRealExec`. Commands (plain `|`):
`go test -count=1 -v ./internal/testgraph -run 'TestSelectiveRunHasNoConstantTotalDeadline|TestSelectiveRunSmallGraphUsesFastDefault|TestSelectiveRunRecordsTimeoutTelemetry|TestSelectiveRunTimedOutRecordPersisted|TestSelectiveRunBudgetErrorMessageContract|TestSelectiveRunBudgetInputsUseHistory|TestSelectiveRunPublicWrapperUsesRealExec'`,
then `go test -count=1 ./internal/testgraph ./internal/tokenomics` (the tokenomics
ledger tests call `RunSelectiveSinceContext`). AC7 guard while the prerequisite is
implemented: `git diff --name-only aff5a227eb26952ac661a463f018db126aeb0a19..HEAD -- internal/gates`
prints nothing, and the `## File Budget` section of `.backlogit/queue/252.001-T.md`
still lists exactly its two paths.

## Dependency Graph

Chain: U1 -> U2 -> U3 -> U4 -> U5 (waves 1 to 5, strictly serial for now: the operator
does not want to complicate things under unstable conditions). Five is the
operator-approved maximum. The parent feature is created first; all five tasks belong
to the existing active shipment `260-S` (the same shipment as `252.001-T`; no second
shipment). After harvest, `252.001-T` is blocked by the **last** task, U5
(`dep add 252.001-T <U5 task>`; semantics: the first ID depends on the second), so
U1-U4 remain executable first. Real IDs bind at harvest; no `dag-root` label or
exception is used. No subtasks; only features and tasks are shipment members.

## Decisions and Rationale

D1-D13 of the deliberation bind, and the operator decisions are settled there:
D-OP1 a 75-minute **per-attempt** ceiling (no cumulative cap), D-OP2 config override
deferred (a non-goal), D-OP3 Option a for `252.001-T`. The policy is parameterized and
derived, never a constant total deadline; the 75 minutes is a documented `min()` clamp
on each attempt's budget. Retry reruns benefit from Go's build/test cache for
packages that already passed. The `procexec` sentinel exists so a retry never
overlaps an orphaned process. The wiring was split (U4 behavior-preserving, U5 the
behavior change) to keep each task small.

## Risks and Caveats

- Seed-only estimates are a named per-target parameter, not learned until history
  exists, and history/TSV inputs are untrusted (sanitized, capped, saturating).
- With no cumulative cap, a graph whose every attempt expires can run long: the
  seed-only 19-target example is about 174 minutes of wall time (39.6 + 59.4 + 75
  minutes) before `ceiling` is reported. Only `MaxAttempts` and the parent context
  bound the total; the operator chose this.
- Callers with a parent context are still capped by it: `ship_cmd.go:98` uses a
  45-minute parent, so there the first attempt is cut at the parent deadline (parent
  error, fail closed) and no retry starts.
- The 75-minute per-attempt ceiling exceeds the repository's unchanged 45-minute
  build/test stall rule; outside the bounded exception below, a supervising agent that
  kills at 45 minutes defeats any attempt longer than that. Alignment is deferred to
  stash `C78FE219` (its text may still say "cumulative"; it is not edited here).
- Go's per-package `go test` 10-minute watchdog is a runner flag, not changed.
- Timing tests must be deterministic (observed deadlines, ms-scale policies).
- Until U5 lands the `gsd` binary may still carry the 1800s deadline, so an earlier
  task's own task-finish can hit it if its selection is broad.

## Ship Execution Discipline

Ship's bootstrap discipline applies to every task here: no Backlogit or checkpoint
writes between leaf snapshot capture and `task-finish`; `task-finish` uses a narrow
`--since` (the task's own base commit) and is never run with the broad full-closure
selection that timed out for `252.001-T`.

**Numeric precheck rule (binary that still carries the 1800-second deadline: every
task through U5 itself).** Before each task's `task-finish`, run the read-only
`gsd test-graph select --since <base> --json` (it writes only the ignored
`.gsd/test-graphs/` cache; no tracked or Backlogit write) and read `N` = the number of
selected test targets, `T` = `total_test_targets` and `P` =
`estimated_duration_sum_p90_ms`. **Stop** and report `N`, `T`, `P` to the operator
without running `task-finish` when any holds: `N > 14`, or `N / T > 0.5`, or
`P > 1,200,000` ms. Derivation: 14 is `floor(1800 s / 125 s)`, where 125 s is the
default policy's initial per-target budget (`2*60 s + 5 s`) and 1800 s is the old
deadline; one half of the graph's targets is a near-full-suite run, the shape that
already timed out; 1,200,000 ms is two thirds of the old deadline, leaving headroom
for build time. Stop behavior is exactly: no run, no workaround, no recapture, no
waiver, no File Budget widening; the operator chooses. Expected consequence:
`internal/procexec` (U1) is imported by about sixteen packages, so U1's closure will
probably trip the rule and Ship will stop for an operator decision there; Stage does
not pre-decide it.

**Runner-governs exception (operator decision, bounded and documented).** For
`gsd workflow task-finish` and `gsd test-graph` runs of these tasks **after the rebuilt
binary below exists**, the runner's own per-attempt budget governs: a supervising agent
waits for the runner's typed outcome instead of killing the command at 45 minutes, and
still stops on the typed `test budget exhausted:` outcome. Parent contexts still bound
the run (`ship_cmd.go:98` uses 45 minutes). The circuit-breaker instruction file is
**not changed**, the 45-minute rule otherwise stays, and alignment remains deferred
stash `C78FE219`. The numeric precheck rule above is informational (record `N`, `T`, `P`)
for runs governed by the rebuilt binary.

**Rebuild `gsd` once, after U5 lands (Ship-owned).** The fix lives in the binary, so
after U5's code is committed Ship rebuilds from that HEAD per AGENTS.md Development
Workflow (`go build -o .bin/gsd.exe ./cmd/gsd`), records the new SHA-256, and uses that
binary for the `252.001-T` bracket. This supersedes the route-1 "do not rebuild"
guidance only for this post-U5 point; every earlier task uses the existing binary.

**252.001-T after the rebuild (operator decision 7, Option a); order is revert, then
fresh snapshot, then re-apply.** (1) Create the revert commit of the delivered change
(its path set is a subset of the two budget paths). (2) Capture a **fresh** leaf
snapshot to a new file name at that quiescent HEAD (so the prerequisite commits, Stage
documents and queue items are in the baseline). (3) Re-apply the two blobs as one
commit (path set a subset of the two budget paths). (4) Run task-finish in that clean
window with a narrow `--since` = the new revert commit and obtain the receipt, mirroring
AC-R1..AC-R5 of
`docs/decisions/2026-12-21-unblock-252-001-t-reexecution-deliberation.md`
(`git diff aff5a227eb26952ac661a463f018db126aeb0a19 HEAD -- <two budget paths>` is empty
after re-apply). The preserved `leaf-r2` snapshot is not reused: `task_finish.go` derives
the committed delta from the snapshot's `HeadSHA` and rejects committed paths outside
the File Budget, and `ComputeLeafDeltaAtHead` compares every snapshot path while
`VerifyLeafSurfaceBounds` rejects Backlogit storage paths, so later commits, Stage
documents and queue items would count out-of-surface. The original snapshot and
`leaf-r2` stay preserved as evidence. No recapture of the failed window, waiver or
File Budget widening. A `ship verify` run (45-minute parent) may suppress a retry with
`parent_deadline` on a graph that passed `task-finish` (no parent deadline); that is
expected.

## Plan Hardening Signals

| Signal | Present | Reason |
| --- | --- | --- |
| Public API/schema/contract change | no | Additive pointer `omitempty` fields, a new typed error and a `procexec` sentinel; no schema file |
| Security/auth/permission-sensitive behavior | yes | Process cleanup, fail-closed cancellation and untrusted history inputs must not regress |
| Migration/destructive/irreversible action | no | None |
| External integration/operator checkpoint | yes | 45-versus-75-minute policy alignment is an operator decision (`C78FE219`) |
| High runtime/rollout/rollback risk | no | Single execution path; revert the five commits to restore the old behavior |

Requires plan hardening: yes.

## Plan Hardening

| ProposedAction | ActionRisk | ActionResult |
| --- | --- | --- |
| summary: add a `procexec` cleanup sentinel, a pure policy, a retry loop, a behavior-preserving refactor and the wiring; targets: the ten budgeted paths; change_kind: local edit; rollback: revert the task commits; approval_required: false for ordinary scoped Ship implementation | moderate | planned |

No destructive action is authorized. Engram is degraded and KBDB is unavailable;
this is tooling degradation, not a review or admission bypass.

## Runtime Verification and Closure

Healthy: a quick selective run completes in one attempt with telemetry; a forced
child-deadline expiry retries with growing budgets up to the ceiling and returns
`ErrTestBudgetExhausted`; parent cancellation returns immediately with no retry
and no orphan process. Failure: any constant total deadline reappears, a
non-timeout error is retried, a retry outlives its parent, or the receipt schema
changes. Owner: Ship/operator. Rollback before merge: revert the scoped commits;
after merge: approved merge-commit revert. Ship writes the in-branch closure.

## Workflow and Stage Gate Sequencing

`workflow.pr_mode: combined`: all work stays on the single selected branch
`feat/hermetic-git-binding-fixtures` and the existing active shipment `260-S`;
no second shipment, branch or worktree. Stage stops at the verified handoff:
no implementation, build, test, claim, close, push, PR or merge. Review scope
first, then admit before parent-first harvest.

## Plan Review

Review pass 2: **PASS** (plan revision 3). See `docs/reviews/testgraph-dynamic-timeout-budget-plan-review.md`.
