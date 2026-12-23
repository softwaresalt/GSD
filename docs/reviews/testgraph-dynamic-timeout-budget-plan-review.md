---
attempts:
    - artifact: docs/reviews/testgraph-dynamic-timeout-budget-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 4
      plan_revision: 2
      verdict: FAIL
    - artifact: docs/reviews/testgraph-dynamic-timeout-budget-plan-review.md
      attempt: 2
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 0
      plan_revision: 3
      verdict: PASS
latest_artifact: docs/reviews/testgraph-dynamic-timeout-budget-plan-review.md
latest_attempt: 2
p0_open: 0
p1_open: 0
plan_id: testgraph-dynamic-timeout-budget
plan_path: docs/plans/2026-12-22-testgraph-dynamic-timeout-budget-plan.md
plan_revision: 3
verdict: PASS
---

## Latest Review Summary

# Plan review: testgraph-dynamic-timeout-budget (attempt 2, plan revision 3, targeted delta)

dispatch_mode: multi-agent
decision: PASS

## Scope

Single targeted delta pass on the revision-3 fixes for the four P1s recorded in attempt 1
(0 P0, 4 P1). Personas that raised them or whose areas were touched: Go, Agent-Native
Parity, Correctness, Architecture. This is not a fresh full pass. An earlier unconverged
draft-stage pass (0 P0, 8 P1) remains unrecorded by design and is disclosed in
attempt 1 and in the plan.

## Attempt-1 P1 closure

1. U1 cleanup classification over joined errors: CLOSED (Go). The classifier walks error
   leaves (`Unwrap() []error` and `Unwrap() error`); ordinary only when every leaf is an
   `*exec.ExitError`, a context error, `os.ErrProcessDone` or `exec.ErrWaitDelay`;
   `errors.Join(ctxErr, terminateFailure)` on the Windows pre-resume path is a cleanup
   failure; tests expire the context inside the fake runner; the `Command:` label is
   restored. Correctness and Architecture found no new issue.
2. Numeric "broad" rule: CLOSED (Parity, Correctness). Stop when N > 14, or N / T > 0.5,
   or estimated_duration_sum_p90_ms > 1,200,000 (derivation floor(1800/125) = 14, verified;
   field names verified against `SelectionResult`).
3. Stall-rule tiebreaker: CLOSED (Parity). Operator-decided bounded exception: the runner's
   per-attempt budget governs `task-finish` and `gsd test-graph` runs after the rebuilt
   binary exists; circuit-breaker file unchanged; parent contexts still bound; stash
   C78FE219 alignment deferred.
4. Rebuild of `gsd` after U5: CLOSED (Parity). `go build -o .bin/gsd.exe ./cmd/gsd`, new
   SHA-256 recorded; bracket order revert, fresh snapshot, re-apply, `--since` = the new
   revert commit.

## Persona verdicts

Go PASS (0 P0, 0 P1, 1 P2); Agent-Native Parity PASS (0 P0, 0 P1, 2 P2); Correctness
PASS (0 P0, 0 P1, 3 P2); Architecture PASS (0 P0, 0 P1, 1 P2). Open P0: 0. Open P1: 0.

## P2 advisories carried to Ship (not plan edits; revision 3 is the single permitted fix pass)

Treat an absent `estimated_duration_sum_p90_ms` (omitempty) as 0 and rely on the N and
N / T conditions; define N as `len(selected_tests)`; skip the N / T condition when
T is 0; note that the leaf walk checks each leaf with `errors.As` for `*exec.ExitError`;
keep `go vet` and lint clean while U4's closure is unused until U5.

## Gate rationale

No P0 and no P1 remain after attempt 2: the plan may be harvested. No third pass.

## Plan review: testgraph-dynamic-timeout-budget (attempt 1, plan revision 2)

dispatch_mode: multi-agent
decision: FAIL

## Disclosure of the unrecorded draft-stage pass

Before this revision, a six-persona review of an earlier, unconverged revision-1
draft of the same plan was run at draft stage. It found 0 P0 and 8 P1 (per-target
history not exposed; untrusted/non-finite durations; parent-versus-child deadline
discrimination; invisible procexec cleanup failure; supervision clamp default;
consumer/exit contract; Ship selection discipline; vacuous spec `-run` filters).
It was **not recorded** as an attempt because the plan-review skill runs the formal
full multi-persona pass once, on the converged plan; that draft-stage pass reviewed
an unconverged plan. It was not discarded: its findings are preserved in
`docs/memory/2026-12-22/testgraph-timeout-stage-intake.md`, all eight were folded
into revision 2, and every persona in this pass verified those folds. This pass is
attempt 1 of at most two for this lineage; attempt 2 is a single targeted delta.

## Scope

Full pass over converged revision 2: five serial units (U1 procexec cleanup sentinel,
U2 pure policy, U3 per-attempt retry loop, U4 behavior-preserving history extraction
and worker seam, U5 deadline replacement and telemetry), 75-minute per-attempt ceiling
with no cumulative cap, config override deferred, Option a for 252.001-T. Personas:
Architecture, Correctness, Security Lens, Scope Boundary, Go, Agent-Native Parity.

## Persona verdicts

- Architecture: PASS (0 P0, 0 P1, 4 P2).
- Correctness: PASS (0 P0, 0 P1, 4 P2).
- Security Lens: PASS (0 P0, 0 P1, 1 P2).
- Scope Boundary: PASS (0 P0, 0 P1, 4 P2).
- Go: FAIL (0 P0, 1 P1, 5 P2).
- Agent-Native Parity: FAIL (0 P0, 3 P1, 2 P2).

## Open P1 findings (4 distinct, 0 P0)

1. **U1 cleanup classification over joined errors (Go P1; also raised as P2 by
   Architecture, Correctness and Security).** `exec_windows.go` returns
   `errors.Join(ctxErr, terminateAndReapExecJob(...), closeProcess())` on the
   pre-resume expiry path; testing "is a context error" with `errors.Is/As` hides a
   joined terminate failure, so a retry could overlap an orphan. Fix: classify by
   walking the leaves (`Unwrap() []error` / `Unwrap() error`): ordinary only when
   every leaf is an `*exec.ExitError`, a context error or `os.ErrProcessDone`; add a
   test with `errors.Join(ctxErr, errors.New("terminate failed"))`; and word the U1
   tests so the fake runner expires the context itself (ExecFixedArgv returns at its
   pre-run `ctx.Err()` check before calling the runner seam).
2. **"Broad" impacted set undefined (Parity P1).** Give Ship a numeric stop rule for
   the read-only `gsd test-graph select --since <base> --json` precheck while the
   binary may still carry the 1800s deadline.
3. **Stall rule versus 75-minute attempt has no tiebreaker (Parity P1).** Add a Ship
   directive (without editing circuit-breaker policy) for post-U5 task-finish when an
   attempt can exceed 45 minutes.
4. **No step to rebuild/verify the `gsd` binary after U5 (Parity P1).** Add a build
   and proof step before the 252.001-T bracket, recording path and hash.

## P2 advisories (to fold into revision 3 where cheap)

Worker seam type (`func(context.Context, procexec.ExecSpec)`); reason precedence
(`ceiling`, then `max_attempts`, then `parent_deadline`); Growth near 1 stalls (validate
`Growth >= 1.01` or map non-increase to `ceiling`); parent-vs-child ordering after
cleanup overshoot is intentional fail-closed; stop-and-report overrun rule for U2/U5;
the 45-minute-parent wording (first attempt cut at the parent deadline OR retry
suppressed with `parent_deadline`); nine unique owned paths versus ten budget slots;
name tests for `max_attempts`, Save-join and no-raw-output; add
`TestSelectiveRunPublicWrapperUsesRealExec` and `TestTimeoutPolicyRejectsInvalidParameters`
to the spec commands; AST test cross-file constants; `exec.ErrWaitDelay`; `select`
writes only the ignored graph cache; state the bracket order explicitly; `ship verify`
(45-minute parent) versus `task-finish` (no parent) divergence note.

## Gate rationale

No P0, but four P1 remain (all fixable in text). Per the review budget, revise to
revision 3 and run the single targeted attempt 2 on these P1 fixes; a P0/P1 after
attempt 2 stops the cycle with no harvest.
