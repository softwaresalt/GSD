---
title: "Graph-relative timeout for selective test execution: requirements and acceptance checks"
description: "Requirements and failure-first acceptance checks AC1-AC7 for the testgraph dynamic timeout prerequisite of shipment 260-S."
doc_type: spec
status: decided
created_at: "2026-12-22T00:45:00Z"
source_shipment_id: "260-S"
source_task_id: "252.001-T"
source_session_id: "a10c947f-1722-47da-b04d-450f8911cf06"
source_head: "aff5a227eb26952ac661a463f018db126aeb0a19"
revision: 2
stash_id: "CC970366"
deferred_stash_id: "C78FE219"
decision_record: "docs/decisions/2026-12-22-testgraph-dynamic-timeout-budget-deliberation.md"
implementation_authorized: false
---

# Graph-Relative Timeout for Selective Test Execution

## Outcome and Boundaries

`internal/testgraph.RunSelectiveSinceContext` derives its attempt budgets,
retry sequence and graph-relative ceiling from the test graph (impacted-target
count, history). No constant total deadline remains: the only constant is the
named, documented **75-minute per-attempt supervision ceiling**
(`PerAttemptSupervisionCeiling`), applied as a `min()` clamp on each attempt's budget
and never passed to `context.WithTimeout` as a literal; there is **no cumulative cap**
on total time across attempts. It is an
operator-chosen bound (decision of 2026-12-21: "clamp retries at 75 minutes as the
outer limit; past experience has been that 45 minutes has not been enough
sometimes", clarified by the operator: "75-minute ceiling needs to be per-test pass,
NOT cumulative - that should be obvious in a backoff retry algo") and only the
largest graphs reach it. It **exceeds the repository's
unchanged 45-minute build/test supervision/stall rule**
(`.github/instructions/circuit-breaker.instructions.md`, Stall Detection): a
supervising agent that kills a command at 45 minutes defeats any attempt longer than
that, and `internal/cli/ship_cmd.go:98` gives its callers a 45-minute parent that
wins (child never outlives the parent). Alignment of the stall rule is routed to
deferred stash `C78FE219` for an operator policy decision (its text may still say
"cumulative"). The work is five serial units (the operator-approved maximum): a
`procexec` cleanup-failure sentinel, a pure policy, a retry loop, a
behavior-preserving history extraction and the wiring.
This document defines requirements only and authorizes **no implementation**; Ship
writes code and tests after the plan is reviewed and harvested. Stage runs no
builds or tests. Receipt schema `1.0.0`, lease/checkpoint code, circuit-breaker
policy and `252.001-T`'s File Budget are unchanged.

### Non-goals

Config/env override of policy parameters (deferred by the operator); auditing other
hard-coded timeouts (`C78FE219`); changing circuit-breaker policy; a general timeout
framework; Go's per-package `go test -timeout` watchdog; a `task-finish --timeout`
flag; receipt, lease or File Budget machinery changes.

## Requirements

- **R1** No `context.WithTimeout`/`WithDeadline` in `internal/testgraph` non-test
  code takes a duration literal, a package-level constant or a constant total; the
  only constant is the named 75-minute per-attempt ceiling used as a `min()` clamp.
- **R2** Initial budget grows monotonically and proportionally with impacted
  target count; a documented floor on the estimate keeps tiny graphs fast; history
  and the duration TSV are untrusted: non-finite, negative or zero values are
  unknown and known values are capped per target; conversions saturate.
- **R3** Retries re-run the whole command only after a per-attempt deadline
  expiry (`execErr != nil`, `errors.Is(execErr, context.DeadlineExceeded)`,
  attempt context expired) while the parent is live; the attempt budget is
  `a(k) = min(B0*Growth^k, Cmax, 75-minute per-attempt ceiling)`; all of these retry
  preconditions must hold: the failed attempt did not already run at the effective
  cap (else reason `ceiling`), the next budget is strictly larger, the next attempt
  fits in the remaining parent time (else `parent_deadline`) and attempts are below
  `MaxAttempts` (else `max_attempts`); no jitter, no sleeps; `MaxAttempts` is
  validated to 1..8; there is no cumulative cap on total time.
- **R4** Parent cancellation or deadline is never retried, never masked as a budget
  error and the child never outlives the parent (the unclamped budget is passed so
  `WithTimeout` inherits the parent deadline; the attempt error is read before
  `cancel()`; the parent is deemed to own the expiry when `ctx.Err() != nil` or the
  clock has reached `ctx.Deadline()`); `parent_deadline` is a budget-error reason
  only when a retry is suppressed while the parent is still live.
- **R5** Test failure, exec/allowlist errors, output-limit errors and
  `procexec.ErrExecCleanupFailed` are never retried.
- **R6** A typed `ErrTestBudgetExhausted` (also unwrapping
  `context.DeadlineExceeded`) distinct from a test failure. The machine-readable
  consumer contract is the stderr text of `gsd workflow task-finish`
  (`selective tests: execute selective tests: test budget exhausted: ...`, exit 2,
  no receipt); exit 2 alone is shared with other setup failures, and the
  `gsd test-graph` CLI returns 1 for the same condition (recorded divergence,
  deferred).
- **R7** Bounded telemetry as pointer fields so `omitempty` works on `RunResult`
  and `RunRecord`; a timed-out run persists `RunRecord{Completed:false,TimedOut:true}`;
  a failed `Save` is joined onto the returned error; no raw output is stored.
- **R8** Each attempt's budget is clamped at `PerAttemptSupervisionCeiling` (75
  minutes) by default; disabling it is an explicit policy field. There is **no
  cumulative cap** across attempts: total attempts are bounded by `MaxAttempts` and
  the parent context only (the seed-only 19-target example is 2375s, 3562.5s, 4500s
  with reason `ceiling`).
- **R9** `252.001-T` remains limited to `internal/gates/branch_binding.go` and
  `internal/gates/branch_binding_test.go`.
- **R10** `internal/procexec`: when the context has expired and the run error is
  neither an `*exec.ExitError`, a context error nor `os.ErrProcessDone`,
  `ExecFixedArgv` returns `errors.Join(ctx.Err(), ErrExecCleanupFailed...)`; ordinary
  kill outcomes keep returning the plain context error.

## Acceptance Checks (failure-first)

Each check records `saw_red` (a real failing assertion against a compiling
scaffold or the unmodified code, never a compiler error or synthetic receipt)
before implementation and `green_after_red` afterward. Commands are run by Ship,
never by Stage; `GOTMPDIR`/`TEMP`/`TMP` stay inside the workspace's ignored
`.gsd/runtime/tmp`. Go `-run` patterns use plain `|` alternation inside the
anchored group; every filter must select at least one test, and Ship confirms at
least one `--- PASS` per filter (a filter that matches nothing is a failure, never a
green). Assertions on budgets use computed or observed `ctx.Deadline()` values, not
elapsed wall time.

| ID | Requirement | Runnable check | saw_red | green_after_red |
| --- | --- | --- | --- | --- |
| AC1 | R1 no constant total deadline | `go test -count=1 -v ./internal/testgraph -run 'TestSelectiveRunHasNoConstantTotalDeadline'` parses every non-test file in `internal/testgraph` with `go/parser` and fails on any `WithTimeout`/`WithDeadline` call whose duration argument contains a `BasicLit` or an identifier resolving to a package-level constant; negative fixtures prove both forms are caught; `TestTimeoutPolicyPerAttemptCeilingClamp` pins `PerAttemptSupervisionCeiling` at 75 minutes and proves it is applied only as a per-attempt clamp | fails on unmodified code at `1800*time.Second` | passes after wiring |
| AC2 | R2 proportional initial budget, untrusted inputs | command C2 (below) asserts `B0(N=2N0) > B0(N=N0)` within a stated tolerance for seed-only and history inputs, and that `Inf`, `NaN`, `1e300` and negative history yield positive, finite, monotone budgets | fails with a constant-returning scaffold | passes with the formula |
| AC3 | R3/R8 bounded backoff: each attempt stops at a graph-relative ceiling and never exceeds the 75-minute per-attempt ceiling; no cumulative cap | command C3 (below) asserts budgets increase by the growth factor until the cap, the clamped final step, `Headroom == CeilingFactor` gives one attempt, no attempt budget exceeds `Cmax` or the per-attempt ceiling, the sum of attempt budgets may exceed the per-attempt ceiling, attempts `<= MaxAttempts`, the ceiling scales with `N`, an attempt that ran at the cap and expired ends with reason `ceiling`, and a retry whose next budget does not fit in the remaining parent time is suppressed with reason `parent_deadline` | fails with a no-retry, uncapped or cumulatively capped scaffold | passes |
| AC4 | R4/R5/R10 cancellation and cleanup fail-closed | commands C4a and C4b (below): parent cancel/expiry mid-attempt (including a parent deadline equal to the clamped child deadline) gives exactly one attempt and the wrapped parent error, never `ErrTestBudgetExhausted`; a cleanup failure is never retried; ordinary kill outcomes keep the plain context error | fails with a scaffold that retries on any error or a `procexec` that discards cleanup failure | passes |
| AC5 | small-graph fast default | command C5 (below) asserts `N=1` with no history gives the documented default `B0` (125s with the default policy) below `Cmax`; the wired test uses the private worker seam and asserts the budget the fake run observed through `ctx.Deadline()`, not toolchain timing | fails with a floor-less scaffold | passes |
| AC6 | R6/R7 observable decisions and consumer contract | command C6 (below) asserts `errors.As` to `*BudgetExhaustedError` plus `errors.Is` for `ErrTestBudgetExhausted` and `context.DeadlineExceeded`, bounded `budgets_ms`, the persisted timed-out `RunRecord`, history changing the telemetry basis through the real wiring, and the exact `execute selective tests: test budget exhausted:` message wrapped as `task-finish` prints it | fails without the fields and message | passes |
| AC7 | R9 `252.001-T` stays two-path | `git diff --name-only aff5a227eb26952ac661a463f018db126aeb0a19..HEAD -- internal/gates` prints nothing while the prerequisite is being implemented (it ends when 252.001-T's own Option-a bracket starts), and the `## File Budget` section of `.backlogit/queue/252.001-T.md` still lists exactly the two paths | n/a (guard; red if any gate file is touched) | empty diff |

### Commands (run by Ship; plain `|` inside Go `-run` patterns)

```text
C2   go test -count=1 -v ./internal/testgraph -run 'TestTimeoutPolicyInitialBudgetScalesWithTargets|TestTimeoutPolicyIgnoresNonFiniteHistory'
C3   go test -count=1 -v ./internal/testgraph -run 'TestTimeoutPolicyBackoffSequenceBoundedByCeiling|TestTimeoutPolicyCeilingIsGraphRelative|TestTimeoutPolicyPerAttemptCeilingClamp|TestBudgetRunnerStopsAtCeiling|TestBudgetRunnerStopsAtMaxAttempts|TestBudgetRunnerRetriesOnlyChildDeadline|TestBudgetRunnerPerAttemptCeilingCapsEachAttempt|TestBudgetRunnerDoesNotCapCumulativeTime|TestBudgetRunnerParentDeadlineSuppressesRetry'
C4a  go test -count=1 -v ./internal/testgraph -run 'TestBudgetRunnerParentCancellationFailsClosed|TestBudgetRunnerNeverRetriesTestFailureOrExecError|TestBudgetRunnerChildNeverOutlivesParent|TestBudgetRunnerNeverRetriesAfterCleanupFailure'
C4b  go test -count=1 -v ./internal/procexec -run 'TestExecFixedArgvCleanupFailureIsDistinct|TestExecFixedArgvOrdinaryKillKeepsPlainContextError'
C5   go test -count=1 -v ./internal/testgraph -run 'TestTimeoutPolicySmallGraphKeepsFastDefault|TestSelectiveRunSmallGraphUsesFastDefault'
C4h  go test -count=1 -v ./internal/testgraph -run 'TestWithDurationEstimateOutputUnchangedAfterExtraction|TestP90ReaderLeavesUnknownTargetsAbsent|TestSelectedTargetDurationsMergesP90AndExecutionLog|TestSelectiveWorkerUsesInjectedRunner|TestSelectiveWorkerPropagatesRunnerError'
C6   go test -count=1 -v ./internal/testgraph -run 'TestBudgetExhaustedErrorIsTyped|TestSelectiveRunRecordsTimeoutTelemetry|TestSelectiveRunTimedOutRecordPersisted|TestSelectiveRunBudgetErrorMessageContract|TestSelectiveRunBudgetInputsUseHistory'
```

C4h is the behavior-preserving guard for the history-extraction/worker-seam task
(the old constant deadline is still present there; existing tests stay green).
Package gates after the focused checks: `go test -count=1 ./internal/procexec`,
`go test -count=1 ./internal/testgraph ./internal/tokenomics`. Per task, Ship
bootstraps with no Backlogit/checkpoint writes between the leaf snapshot and
`task-finish`, runs the read-only `gsd test-graph select --since <base> --json`
precheck and stops for an operator decision when `N > 14`, or `N / T > 0.5`, or
`estimated_duration_sum_p90_ms > 1,200,000` (derivation in the plan's Ship Execution
Discipline; it applies while the binary still carries the 1800s deadline, that is to
every task through U5). After Ship rebuilds `gsd` once from the post-U5 HEAD
(`go build -o .bin/gsd.exe ./cmd/gsd`, new SHA-256 recorded), the runner's own
per-attempt budget governs `task-finish` and `gsd test-graph` runs of these tasks (a
bounded operator exception; the circuit-breaker file is unchanged; parent contexts
still bound the run). Task-finish for these tasks must use
their own narrow selection (`--since` the task's own base commit), not the broad
full-closure selection that timed out for `252.001-T`.

## 252.001-T finishing route (operator decision 7: Option a)

After the prerequisite lands, Ship performs **another revert plus re-apply bracket**
for `252.001-T` under a **fresh leaf snapshot** captured at the quiescent
post-prerequisite HEAD (so the prerequisite commits, Stage documents and queue items
are in the baseline), runs task-finish in that clean window with a narrow `--since`
(the new revert commit, as `62cdd5b7` was for the first bracket) and obtains the
receipt. Mirror the acceptance checks AC-R1..AC-R5 of
`docs/decisions/2026-12-21-unblock-252-001-t-reexecution-deliberation.md`: each new
commit's path set is a subset of the two budget paths; the original snapshot
(`260-S-252.001-T-leaf.json`, SHA-256 `51ea1eda427aa4ceb8f308be511fa6aadbe13533116c87301b9003e55f4d57ba`)
and `leaf-r2.json` stay unchanged and preserved as evidence; the new snapshot is a
distinct file; `git diff aff5a227eb26952ac661a463f018db126aeb0a19 HEAD -- <two budget paths>`
is empty after re-apply; task-finish exits 0 and writes its receipt. No recapture of
the failed window, waiver or File Budget widening.

**Why `leaf-r2` is not reused** (verified in the code): with `--baseline`,
`internal/workflow/task_finish.go` takes `changeBase = snapshot.HeadSHA` (the
`62cdd5b7` snapshot head), derives `workflowCommittedChangedPaths(changeBase, head)`
and rejects any committed path outside the task's File Budget; the prerequisite's
`internal/procexec` and `internal/testgraph` commits would be exactly that. Separately
`internal/gates/leaf_diff.go` `ComputeLeafDeltaAtHead` compares **every** path in the
snapshot (3135 in `leaf-r2`) against the current state, and `VerifyLeafSurfaceBounds`
rejects any changed path outside the budget and always rejects Backlogit storage paths
(`backlogroot.IsStoragePath`), so later commits, Stage documents and new queue items
would count out-of-surface.

## Settled Decisions

D-OP1 (retry ceiling: 75 minutes **per attempt**, no cumulative cap), D-OP2 (config override) and D-OP3 (252.001-T route)
are settled by the operator in the decision record (75 minutes per attempt; deferred; Option a).
No open operator decision remains for the spec; the 45-to-75-minute stall-rule
alignment is deferred stash `C78FE219`.
