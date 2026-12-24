---
title: "Replace the hard-coded test-graph deadline with a graph-relative timeout policy"
description: "Deliberation for the prerequisite that unblocks 252.001-T in shipment 260-S: a sliding, history-informed timeout budget with bounded deterministic retry-backoff for selective test execution."
topic: "Dynamic, graph-relative timeout for internal/testgraph selective test execution"
depth: "standard"
decision_status: "decided"
revision: 2
promoted_to: "docs/plans/2026-12-22-testgraph-dynamic-timeout-budget-plan.md"
decided_at_utc: "2026-12-22T03:10:00Z"
source_stash_id: "CC970366"
deferred_stash_id: "C78FE219"
shipment_id: "260-S"
task_id: "252.001-T"
linked_artifacts:
  - "docs/product-specs/2026-12-22-testgraph-dynamic-timeout-budget-spec.md"
  - "docs/plans/2026-12-22-testgraph-dynamic-timeout-budget-plan.md"
  - "docs/decisions/2026-12-21-unblock-252-001-t-reexecution-deliberation.md"
  - "docs/memory/2026-12-22/testgraph-timeout-stage-intake.md"
tags:
  - "260-S"
  - "testgraph"
  - "timeout"
---

# Graph-Relative Timeout Policy for Selective Test Execution

## Problem Frame

Ship re-executed `252.001-T` (route 1). The two commits `62cdd5b7` (revert) and
`aff5a227` (re-apply) are each confined to its two-path File Budget. The
serialized `gsd workflow task-finish` then selected 19 impacted packages (23
skipped) and failed with exit 2:
`selective tests: execute selective tests: context deadline exceeded`.
The cause is `internal/testgraph/testgraph.go:1534`:
`runCtx, cancel := context.WithTimeout(ctx, 1800*time.Second)` inside
`RunSelectiveSinceContext`. It is not an implementation defect in `252.001-T`.
(An earlier attempt hit Go's own 10 minute per-package `go test` watchdog in
`internal/cli` and `internal/deploy`; that is a runner flag concern and is not
changed here.)

Operator requirements, verbatim:

1. The timeout should NEVER be hard-coded, ever; that is an antipattern.
2. The timeout period should be based on a sliding scale relative to the number
   of items in the test graph itself and include retry-backoff algorithm that
   increases the timeout up to a relative scale point: relative to the test graph
   size itself.

Constraints from Ship and the operator: a separate prerequisite task (not a
widening of `252.001-T`), sequenced before it in `260-S`; the universal
45-minute build/test supervision budget in
`.github/instructions/circuit-breaker.instructions.md` is not changed; no
workaround, timeout waiver, baseline recapture or File Budget widening.

## Verified Grounding (line references checked on HEAD aff5a22)

- `internal/testgraph/testgraph.go:1534` is the only hard-coded deadline in the
  selective execution path. `procexec.ExecFixedArgv` (internal/procexec/exec.go)
  returns `ctx.Err()` when the context expires, kills the process group (Unix
  `Setpgid`/`Kill(-pid)`) or Job Object (Windows) through `cmd.Cancel`, waits up
  to `WaitDelay` 5s, and returns partial output. A non-zero exit is data
  (`ExecResult.ExitCode`), not an error.
- `internal/workflow/task_finish.go:22-36` creates `ctx := context.Background()`:
  task-finish carries **no parent deadline and no signal cancellation**. The
  1800s constant was therefore the only deadline in the path. Any error from
  `RunSelectiveSinceContext` becomes `selective tests: <err>` with exit 2
  (`task_finish.go:198-201`); a failed test returns the runner exit code
  (`task_finish.go:235-238`). The exit-2 vs runner-exit distinction already
  exists; the missing piece is a distinct, typed error message.
- `internal/cli/ship_cmd.go:98` gives `gsd ship ...` a 45 minute parent context
  that flows to `testgraph.RunSelectiveSinceContext` at `ship_cmd.go:341`.
  `internal/cli/test_graph_cmd.go:174` calls `RunSelectiveSince` with
  `context.Background()`.
- `RunRecord` already has unused `Completed`/`TimedOut` fields and
  `PackageDurationsMs` (testgraph.go:51-62); `SelectionResult` already carries
  `EstimatedDurationSumP90Ms` from `.gsd/runtime/test-durations.tsv`
  (`withDurationEstimate`, testgraph.go:1161-1206) and `TotalTestTargets`.
  The saved graph is plain `encoding/json`; no JSON Schema or golden file covers
  it (searched `schemas/`, repo root excluding docs), so additional `omitempty`
  fields are backward compatible.
- Receipt schema `1.0.0` (`workflowTaskReceipt`) is not touched: a budget
  failure writes no receipt (the path returns before receipt creation).

## What "never hard-coded" can and cannot mean

A timeout is a function of the work. The honest reading adopted here:

- **Forbidden**: any constant *total* deadline (the 1800s defect). Enforced by a
  regression test that fails if a duration literal returns to a
  `context.WithTimeout` in `internal/testgraph/testgraph.go`.
- **Required**: the initial budget, the retry sequence and the ceiling are all
  *derived* from the graph: impacted-target count `N`, total targets `T`,
  per-target historical durations from the persisted `ExecutionLog` /
  `test-durations.tsv`.
- **Unavoidable**: some coefficients must exist (headroom factor, backoff
  growth factor, a per-target seed for targets with no history). They are
  *policy parameters*: dimensionless factors or per-target costs in a typed
  `TimeoutPolicy` struct with documented defaults, overridable per call, and
  recorded in telemetry. They are not totals. A fresh graph with no history uses
  a named per-target seed; once history exists the seed is not used. This is
  stated candidly rather than hidden.

## Options Considered

| Option | Verdict |
| --- | --- |
| A. Raise the constant | Rejected: violates requirement 1 outright. |
| B. Single graph-relative budget, no retry | Rejected: a single mis-estimate still fails; the operator specified retry-backoff. |
| C. **Graph-relative initial budget + bounded deterministic retry that grows the budget to a graph-relative ceiling (selected)** | Satisfies both requirements; rerun benefits from Go's test/build cache for packages that already passed. |
| D. Progress-extending single attempt (watch `go test -json` and extend on activity) | Rejected: runner-specific (Go only; pytest/npx/cargo differ), needs streaming output and a new parser; the operator asked for retry-backoff. No decisive defect found in C, so C stands. |

## Decisions

**D1. Inputs.** `N` = `len(SelectionResult.SelectedTests)`; `T` =
`TotalTestTargets`; `known` = per-selected-target durations from
`PackageDurationsMs` across `ExecutionLog` (max observed per target) and the
p90 values already read for `EstimatedDurationSumP90Ms`.

**D2. Per-target estimate and base estimate.**
`est(i)` = known duration if present, else the mean of known durations among the
selected targets, else `SeedPerTarget`. `E = sum est(i)`. The basis is recorded
as `history`, `mixed` or `seed`. **Inputs are untrusted** (the TSV and the
persisted `ExecutionLog` are editable on disk): any non-finite, negative or zero
duration is treated as unknown, each known duration is capped at
`PerTargetCapFactor * SeedPerTarget`, and every float-to-`time.Duration`
conversion and sum saturates (so a tampered or absurd value can neither inflate a
budget nor wrap negative into an instant timeout).

**D3. Initial budget.** The floor is applied to the *estimate*:
`E_eff = max(E, N * SeedPerTarget * FloorFraction)`, so a graph whose history is
implausibly fast still gets a per-target minimum, and a larger impacted set
never gets a smaller floor than a smaller one. `Overhead(N) = N * OverheadPerTarget`
(build/link cost scales with targets). `B0 = Headroom * E_eff + Overhead(N)`
(AC2: proportional, monotone in `N`). Defaults (policy parameters, not totals):
`Headroom 2.0`, `OverheadPerTarget 5s`, `SeedPerTarget 60s`, `FloorFraction 0.5`.

**D4. Graph-relative ceiling.** `Cmax = CeilingFactor * E_eff + Overhead(N)` with
`CeilingFactor 4.0` (a relative scale point: four times the graph-derived
estimate). The ceiling scales with the same `N`/history inputs, so it is
graph-relative and never a constant. `B0 <= Cmax` by construction because policy
validation requires `Headroom <= CeilingFactor`, `Growth >= 1.01`, all factors and
per-target costs positive, and `MaxAttempts` in 1..8; invalid policies fail closed.

**D5. Retry and backoff.** A *retry* is a re-run of the whole selected command
**only** when (a) the per-attempt child deadline expired
(`attemptCtx.Err() == context.DeadlineExceeded`) and (b) the parent context is
still live. Never retried: non-zero runner exit (test failure), exec/allowlist
or output-limit errors, `procexec.ErrExecCleanupFailed`, any parent cancellation or
parent deadline expiry.
Per-attempt budget `a(k) = min(B0 * Growth^k, Cmax, PerAttemptCeiling)`, `Growth 1.5`, `k = 0..`.
Deterministic, **no jitter**: this is a single local process (no thundering
herd), and jitter would make receipts and tests non-reproducible. There is no
sleep between attempts; "backoff" means the budget grows. Retry preconditions (all
required): a child-deadline expiry with a live parent; the failed attempt did not
already run at the effective per-attempt cap `min(Cmax, PerAttemptCeiling)` (if it
did, stop with reason `ceiling`); the next budget is strictly larger than the failed
one; the next attempt fits in the remaining parent time (else `parent_deadline`);
and attempts are below `MaxAttempts` (default 5, policy parameter, validated 1..8;
else `max_attempts`). There is **no cumulative cap** on total time across attempts.

**D6. Parent interaction (no cumulative accounting).** Per attempt `<= min(Cmax,
PerAttemptCeiling)`. The total across attempts is bounded only by `MaxAttempts` and
the parent context. The loop passes the attempt budget (clamped to the per-attempt
ceiling, never to the parent) and lets
`context.WithTimeout(parent, a)` inherit the parent deadline, reads
`attemptCtx.Err()` **before** calling `cancel()` (never `defer` in the loop) and
treats the expiry as parent-owned when `ctx.Err() != nil` or the clock has reached
`ctx.Deadline()`; this removes the race in which a child timer fires a few
nanoseconds before the parent's. Mid-attempt parent expiry returns the wrapped parent
error; the typed reason `parent_deadline` is used only when a retry is suppressed
while the parent is still live because the next budget does not fit in the remaining
parent time. `procexec` has killed and reaped the process
group/job before returning (a cleanup overshoot of up to about 7s, `WaitDelay` 5s
plus the Windows job quiesce 2s, is real but only affects the parent-fit check), so no
attempt overlaps the next (and a cleanup failure, D13, is never retried).

**D7. The 75-minute per-attempt ceiling (operator decision D-OP1, settled).**
The operator's reply: "1-4 authorized. 5. clamp retries at 75 minutes as the outer
limit; past experience has been that 45 minutes has not been enough sometimes. 6.
Deferal is fine for now. 7. Option a". The operator then clarified: "75-minute
ceiling needs to be per-test pass, NOT cumulative - that should be obvious in a
backoff retry algo." Each attempt is clamped at 75 minutes; there is **no cumulative
cap**. Stated candidly: (a) the actual per-attempt budget is graph-relative and only
the largest graphs reach the clamp. Re-derived under per-attempt semantics for a
seed-only 19-target graph (default policy): `E = 1140s`, `Overhead = 95s`,
`B0 = 2375s` (39.6 min), `Cmax = 4655s` (77.6 min); attempts 2375s, 3562.5s (59.4
min), then `min(5343.75s, 4655s, 4500s) = 4500s` (75 min); the next budget would not
be strictly larger, so a timeout at the cap ends with reason `ceiling` after three
attempts. Worst-case wall time is about 174 minutes; only `MaxAttempts` and the
parent context bound the total. (b) 75 minutes is an operator-chosen per-attempt
supervision ceiling, a named documented constant `PerAttemptSupervisionCeiling`
applied only as a `min()` clamp on each attempt's budget, never passed to
`WithTimeout` as a literal and not a total deadline; the child never outlives the
parent context and, when the parent has less time remaining, the run fails closed;
(c) it **exceeds the repository's unchanged 45-minute build/test supervision/stall
rule** (`.github/instructions/circuit-breaker.instructions.md`, Stall Detection):
a supervising agent that kills a command at 45 minutes defeats any attempt longer
than that. That conflict is stated, not resolved, here: Stage does not change that
policy, and alignment is deferred to stash `C78FE219` for an operator policy decision
(its text may still say "cumulative"; it is not edited).
Callers' parent contexts bound each attempt: `internal/workflow/task_finish.go:38`
(`ctx := context.Background()`) and `internal/cli/test_graph_cmd.go:174`
(`context.Background()`) carry no parent deadline, so 75 minutes is the effective
per-attempt cap there; `internal/cli/ship_cmd.go:98` uses `45*time.Minute`, so the
first attempt is cut at that parent deadline (parent error, fail closed) and no retry
Disabling the clamp is an explicit policy field, not a default. **Operator
exception (decided 2026-12-22):** for `gsd workflow task-finish` and `gsd test-graph`
runs of these tasks after the post-U5 rebuild, the runner's per-attempt budget
governs; a supervising agent waits for the runner's typed outcome instead of killing
at 45 minutes and still stops on the typed budget-exhausted outcome; the circuit-breaker
file is not changed and parent contexts such as `ship_cmd.go:98` still bound the run.

**D8. Cancellation inheritance.** Parent cancel/deadline is never retried and is
not masked as a budget error: the attempt returns the parent error wrapped as
before (`execute selective tests: ...`). Process cleanup stays in `procexec`; the
retry loop only observes completion of `ExecFixedArgv`, and retries only when
`execErr != nil` and `errors.Is(execErr, context.DeadlineExceeded)` and the attempt
context expired and the error is not `ErrExecCleanupFailed`.

**D9. Error and exit distinction.** New sentinel `ErrTestBudgetExhausted` and
`*BudgetExhaustedError` (attempt count, per-attempt budgets in ms bounded by
`MaxAttempts`, ceiling ms, basis, reason `ceiling|parent_deadline|max_attempts`)
whose message begins `test budget exhausted:` and which also unwraps to
`context.DeadlineExceeded` so existing `errors.Is` checks keep working.
`task-finish` maps any error to exit 2 with `selective tests: <err>` and a failing
test to the runner's exit code. Exit 2 is shared with other setup failures and a
runner can exit 2 itself, so the **machine-readable contract is the stderr text**
`selective tests: execute selective tests: test budget exhausted:`, pinned by a
test; no consumer code change is needed (verified for `task-finish`). Recorded
divergence: `gsd test-graph` (`test_graph_cmd.go:174-200`) returns 1 for the same
condition and `ship_cmd.go:341` drops the telemetry; deferred, not fixed here.

**D10. Telemetry (bounded, `omitempty`).** `RunResult.TimeoutDecision` and the
`RunRecord` summary are **pointer** fields (a struct value would defeat
`omitempty`): `basis`, `selected_targets`, `estimate_ms`, `initial_budget_ms`,
`ceiling_ms`, `attempts`, `budgets_ms` (<= MaxAttempts <= 8 entries), `reason`
when exhausted; the existing `TimedOut`/`Completed` fields are set and a timed-out
run is persisted as a record with `Completed=false`; a failed `Save` is joined
onto the returned error. No raw output is stored; error text carries only numbers
and enum values. Receipt schema `1.0.0` unchanged.

**D11. Defaults and small graphs (AC5).** `N=1`, no history:
`E = 60s`, `E_eff = max(60s, 30s) = 60s`, `B0 = 2*60s + 5s = 125s`,
`Cmax = 4*60s + 5s = 245s`; budgets 125s, 187.5s, 245s (three attempts).
Existing small-graph runs keep a bounded, fast default; a real run of a few fast
packages completes first attempt.

**D12. Scope boundary.** One policy for the selective test execution path.
Other hard-coded timeouts (`ship_cmd.go:98`, `workflow.go:26`, one-minute and
five-second contexts, runner watchdogs) are *not* touched; a deferred stash
entry `C78FE219` captures an audit and the 45-to-75-minute stall-rule alignment.

**D13. Cleanup failure must be visible (own unit).** `procexec.ExecFixedArgv`
returns plain `ctx.Err()` even when process-group/Job cleanup failed (Windows
terminate/quiesce failure, Unix kill error), so a retry could start while
descendants still run. A sentinel `ErrExecCleanupFailed` is joined to the context
error only when the run error is neither an `*exec.ExitError`, a context error nor
`os.ErrProcessDone`; ordinary kill outcomes are unchanged and
`errors.Is(err, context.DeadlineExceeded)` stays true. This keeps cleanup in
`procexec`, costs two files, and is the first of five serial units (five is the
operator-approved maximum, after the wiring unit was split into a behavior-preserving
history-extraction/worker-seam unit and the behavior-changing wiring unit; the
operator also chose serial execution "for now ... under unstable conditions").

## Review lineage disclosure (unrecorded draft-stage pass)

Before this revision a six-persona review was run over an earlier, unconverged
revision-1 draft of this same plan. It found **0 P0 and 8 P1**: per-target history
not exposed, untrusted/non-finite durations, parent-versus-child deadline
discrimination, invisible cleanup failure, supervision clamp default, the
consumer/exit contract, Ship selection discipline and vacuous `\|` spec filters.
It is **not recorded as a review attempt** because the plan-review skill runs the
formal full multi-persona pass **once, on the converged plan** at the end of Stage
planning; that draft-stage pass reviewed an unconverged plan. It is not discarded or
used to reset anything: the findings are preserved in
`docs/memory/2026-12-22/testgraph-timeout-stage-intake.md`, all eight are folded
into revision 2, and this lineage still gets exactly one full pass (attempt 1 on the
converged revision 2) and at most one targeted delta pass (attempt 2); a P0/P1 after
attempt 2 stops the cycle. The older lineages (three 18-unit plans that failed the
cap) remain immutable history.

## Rejected Over-Engineering

No general timeout framework, no config/schema surface in this prerequisite (the
policy type is unexported and exercised through a private worker seam), no
receipt/lease/checkpoint/File Budget changes, no `task-finish --timeout` flag.

## Out of Scope / Non-Goals

- Config-file or env overrides for the policy parameters (operator decision D-OP2:
  deferred, a non-goal of this prerequisite).
- Audit of other hard-coded timeouts and alignment of the 45-minute stall rule with
  the 75-minute ceiling (deferred stash `C78FE219`).
- Go's per-package `go test -timeout` watchdog flag; the `gsd test-graph` CLI exit
  code divergence.

## Operator Decisions (settled)

Operator reply (2026-12-21T18:45 -08:00): "1-4 authorized. 5. clamp retries at 75
minutes as the outer limit; past experience has been that 45 minutes has not been
enough sometimes. 6. Deferal is fine for now. 7. Option a".

- **D-OP1 (retry ceiling): 75 minutes per attempt, no cumulative cap**, defined in
  D7; supersedes the earlier recommendation of 45 minutes and the earlier cumulative
  reading ("75-minute ceiling needs to be per-test pass, NOT cumulative").
- **D-OP2 (parameter source): deferred.** Defaults ship in code; no config/env
  override in this prerequisite (non-goal).
- **D-OP3 (how 252.001-T finishes): Option a.** After the prerequisite lands Ship
  performs **another revert plus re-apply bracket** under a **fresh snapshot** at the
  quiescent post-prerequisite HEAD, runs task-finish in that clean window with a
  narrow `--since` (the new revert commit) and obtains the receipt. The preserved
  `leaf-r2` snapshot is **not** reused for the final task-finish; the original
  snapshot and `leaf-r2` stay preserved as evidence. No recapture of the failed
  window, waiver or File Budget widening.

## Why leaf-r2 cannot be reused (verified)

Two independent mechanisms, both checked in the code. First,
`internal/workflow/task_finish.go`: with `--baseline`, `changeBase` is the
snapshot's `HeadSHA` (`62cdd5b7`), and `workflowCommittedChangedPaths(changeBase,
head)` followed by `changedOutsideOwned` rejects any committed path outside the
task's File Budget (`committed paths outside the authoritative File Budget`); the
prerequisite's `internal/procexec`/`internal/testgraph` commits are exactly such
paths. Second, `internal/gates/leaf_diff.go`: `ComputeLeafDeltaAtHead`
(lines 376-430) compares every path recorded in the snapshot (3135 in `leaf-r2`)
with the current state, and `VerifyLeafSurfaceBounds` rejects any changed path
outside the budget and always rejects Backlogit storage paths
(`backlogroot.IsStoragePath`), so later commits, Stage documents, new queue items
and shipment membership all count out-of-surface (`RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`).
Re-running against `leaf-r2` would therefore fail by construction; a fresh
snapshot taken after the prerequisite and Stage records are committed puts them in
the baseline. This confirms, rather than differs from, the earlier finding.

## Provenance

Source: Ship child session handoff for `260-S` (attempt 2, session
`a10c947f-1722-47da-b04d-450f8911cf06`), forwarded by the operator to this Stage
session. Stash `CC970366` (the prerequisite, bug/high) and `C78FE219` (deferred
audit plus stall-rule alignment, feature/medium) were created after the operator's
2026-12-21 authorization; an earlier attempt to capture them was refused by the
runtime and was not retried or worked around.
