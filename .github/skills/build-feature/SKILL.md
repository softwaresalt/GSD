---
name: build-feature
description: "Execute a harness loop — iteratively run tests, capture failures, fix code, and repeat until the harness passes or the circuit breaker trips"
---

# Build Feature

Implement a requested feature by continuously looping against a strict, compiling, but failing test harness until all tests pass.

## When to Use

Invoked by the ship agent when a task has the `harness-ready` label (code route) or the `harness-verification-gated` label (docs-only route; see Docs Route below). Not invoked directly by users.

## Inputs

* `task_id`: (Required) The backlog task ID to implement.
* `harness_cmd`: (Required) The test command to run (e.g., `go test ./...`).
* `shipment_id`: (Optional) Active shipment ID passed to `gsd test-graph run --shipment {shipment_id}` during Post-Loop Quality Gates (when omitted in standalone runs, run targeted package tests for the changed files).
* `prev_sha`: (Optional) Baseline `HEAD` commit SHA captured immediately before the task's edits and passed to `--since {prev_sha}` so selective regression runs only over the task's delta.

## Output

* All harness tests passing
* Code changes committed
* Task marked complete in backlog

## Docs Route

For a task carrying the `harness-verification-gated` label (P-002 docs-only route), `harness_cmd` is the task's recorded executable verification gate commands, each run exactly as recorded (literal command, recorded working directory) against its recorded pass criteria. The skill edits only the task's owned prose `.md` paths, never invents a RED phase, and never creates a stub, test or harness for the task. On this route, make the requested docs change to the owned paths first (implementation step), before entering the verification loop; the loop only repairs verification failures and never decides that implementation is unnecessary. Manual gates are executed and evidenced as recorded. The loop below and its circuit breaker still bound fix attempts: a failing recorded gate is fixed by correcting the docs, never by weakening or editing the recorded gate. On this route the Commit section below does not apply: do not stage, commit or complete the task, and return the changes to Ship, which commits after the completion checker passes. Ship runs the `gsd harness docs-only-check` baseline phase before this skill starts and the completion phase after it succeeds.

## Required Protocol

### Session-Bound Evidence & Output Contract (`74AF1E14`)

Before the harness loop, require `session_id` (or `GSD_SESSION_ID`); Ship establishes a fresh lease with `gsd ship start`.
Verify and reuse that lease; do not invoke gsd session acquire separately. If it is missing or invalid,
return to Ship for checkpoint-attested `gsd session resume` after operator-confirmed recovery. Verify the
one-shipment lease with `gsd session verify --shipment {shipment_id} --session-id {session_id} --format toon`. Capture verbose
test/build output through `gsd shape --kind go-test --stats --max-tokens 2400 --format toon` (equivalently
`gsd format toon` after shaping); use `gsd tokenize --budget 120 --format toon` for each compact task
digest. At task completion for a code task, Ship records a `gsd workflow task-finish
--shipment {shipment_id} --task {task_id} --head HEAD --baseline {leaf_snapshot} --owned {owned_paths_csv}
--session-id {session_id} --since {previous_sha} --runner "go test ./..."` receipt **after the
task commit**, then a separate
`gsd workflow rubber-duck-receipt --shipment {shipment_id} --task {task_id}
--head {reviewed_head} --verdict PASS --p0 0 --p1 0 --session-id {session_id}` receipt over the
same owned-path digest. The skill never
self-authorizes `--skip-rubber-duck-check`; the workflow's `pre-pr` call is the digest-binding authority.
Before that commit, run the strict read of the same snapshot while `HEAD` is unchanged:
`gsd gate leaf-diff --verify {leaf_snapshot} --allowed-paths {owned_paths_csv}`. The post-commit
`task-finish --head` path is explicitly the committed-head verification path; do not use it to skip
the pre-commit strict check.
Use `gsd tokenomics --shipment {shipment_id} --format toon` for the final bounded usage summary.

Route any destructive actions through the workspace's native approval path (`strict-safety`
classification when that pack is installed, otherwise local confirmation per AGENTS.md
safe-operations) rather than improvising approval.

When the `agent-engram` capability pack is installed, follow
`.github/instructions/agent-engram.instructions.md` throughout the loop: prefer indexed symbol and
impact lookup while diagnosing failures, verify the workspace is bound before trusting engram
results, and refresh stale indexes before concluding the code graph is wrong.

Before any review injection, the caller runs
`gsd review escape-prompt --max-tokens 150 --format toon`, adding
`--since {prev_sha}` only when the optional `prev_sha` is supplied.
If and only if a call that used `--since` fails with
`no escape checks fit 150-token budget`, retry once without `--since` and
carry the unfiltered `escape_checks` into the review request. Keep every other
failure blocking.

### The Harness Loop (5-Attempt Circuit Breaker)

**Before entering the loop**: Read coding standards once — constitution Principle I
and `go.instructions.md`. These apply to all fix attempts.
Do not re-read the full standards on every iteration; only do a targeted re-read
if working on a file in an unfamiliar module or if the error pattern changes.

This loop is a skill-managed exception to the universal 3-retry circuit breaker
(per `circuit-breaker.instructions.md`). The 5-attempt limit governs within this
loop scope. However, if the same error reaches its third counted failure for the
same operation, the universal circuit breaker applies: stop and escalate.
Unrelated loop iterations do not advance that per-operation counter.
Track same-operation counters across the entire loop. A recurrence can match
any prior attempt in that operation's failure chain, not only the immediately
previous iteration. Distinct errors advance distinct per-operation counters.

```text
Attempt 1..5:
  1. Run harness_cmd → capture stdout/stderr
  2. If all tests pass → SUCCESS → exit loop
  3. Parse failure output → identify failing tests and error messages
  4. Match the failure against all prior same-operation chains → increment that operation's counter on recurrence; otherwise record a distinct per-operation counter
  5. Fix the code to address the specific failure
  6. Verify compilation: go build ./...
  7. If compilation fails → fix compilation errors first
  8. Loop back to step 1

After 5 failures → mark task as BLOCKED → exit
```

### Step-by-Step Detail

#### Step 1: Run the Harness

Execute `harness_cmd` and capture the full output. Record execution time.

**Stall timeouts**:

* Build/test commands: 45 minutes
* Other commands: 5 minutes

If the command exceeds the timeout, terminate and count it as a failed attempt.

#### Step 2: Evaluate Results

If all tests pass, proceed to quality gates.

#### Step 3: Parse Failures

Extract from the test output:

* Which tests failed
* The assertion or error message
* The file and line where the failure occurred
* The expected vs. actual values (if applicable)

When the `agent-engram` capability pack is installed, use engram-first lookup to inspect symbols,
callers, and affected regions before expanding into broader file-based searches.

#### Step 4: Re-read Standards

Before writing any fix, re-read the relevant coding standards:

* Constitution Principle I (safety-first language practices)
* Technology-specific instructions (`go.instructions.md`)
* Any instruction files matching the files being modified

#### Step 5: Fix the Code (Localized Error-Span Repair)

Apply the 3-step localized error-span repair discipline (distilled from Verus Proof Synthesis) to minimize wasted diagnostic tokens and avoid unintended collateral regressions:

1. **Extract Failing Span**: isolate the exact failing file, line span (`<= 40` lines around the diagnostic), assertion, and compiler/test error message rather than re-reading unrelated files.
2. **Targeted Hypothesis**: formulate a concise one-sentence root-cause hypothesis connecting the failing span to the test or contract expectation.
3. **Minimal Span Repair**: edit only the minimal code span needed to satisfy the failing assertion without rewriting surrounding working logic.

Do NOT:

* Modify the test to make it pass (tests are the specification)
* Add unrelated changes
* Refactor code not related to the failure
* Skip error handling to shortcut a fix

If the root cause is still unclear after repeated attempts, or the task touches a risky subsystem, invoke **safety-modes** in `investigate-first` or `freeze-scope` mode before continuing.

#### Step 6: Verify Compilation

Run `go build ./...` to confirm the fix compiles. If compilation fails, fix compilation errors before returning to the harness loop.

### Post-Loop Quality Gates

After the harness passes:

1. **Lint**: `golangci-lint run`
2. **Format**: `gofmt -l cmd internal`
   * If violations found: `gofmt -w cmd internal` and re-check
3. **DAG-scoped selective regression**: `gsd test-graph run --shipment {shipment_id} --since {prev_sha} --runner "go test ./..."` (argument-normalizes `--runner` — e.g. stripping `./...` even before trailing flags like `go test ./... -count=1`, normalizing `npm test` to `npm test --`, and running the configured full Cargo command for impacted Rust nodes rather than `.rs` file-path filters — while falling back to `go test ./...` when global build manifests change or when selective execution is unsupported; the unfiltered full test suite runs once at Ship Pre-PR, never after every minor task)
4. **Receipt binding**: verify the leaf snapshot strictly while `HEAD` is still at its capture value, commit the task result, then run `gsd workflow task-finish --head HEAD` with the same baseline/owned paths and the task's `--since` / `--runner` arguments before emitting the rubber-duck receipt. Ship may run `gsd workflow pre-pr` only after both receipts and the owned-path digest agree. `--format toon` is the default evidence projection when supported, not a replacement for raw logs during failure diagnosis.

### Commit

On the docs route, skip this section entirely: do not stage, commit or complete the task, and return the changes to Ship, which commits after the completion checker passes.

If all quality gates pass:

1. Stage all changes
2. Create a conventional commit message referencing the task ID
3. Report success to the caller

## Behavioral Constraints

* No subagent spawning (leaf executor)
* Never modify test files (tests are the specification)
* Maximum 5 attempts before circuit breaker trips (skill-managed exception; see `circuit-breaker.instructions.md`)
* The third counted failure of the same operation and error triggers the
  universal circuit breaker.
* Same-operation counters persist across all prior loop attempts; distinct
  errors advance distinct per-operation counters
* Read coding standards once at task start; targeted re-read for unfamiliar modules
* One file change per tool call

## Quality Criteria

* All harness tests pass
* No lint violations
* No format violations
* DAG-scoped selective regression tests pass (`gsd test-graph run`)
* Changes are scoped to the task requirements

## Model Routing

This skill operates at **Tier 2 (Standard)** — routine build loop execution and quality verification.

Generated by gsd | Template: build-feature/SKILL.md.tmpl
