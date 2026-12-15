---
attempts:
    - artifact: docs/reviews/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 5
      plan_revision: 1
      verdict: FAIL
    - artifact: docs/reviews/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan-review.md
      attempt: 2
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 0
      plan_revision: 2
      verdict: PASS
latest_artifact: docs/reviews/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan-review.md
latest_attempt: 2
p0_open: 0
p1_open: 0
plan_id: tooling-relief-review-nesting-windows-prepr-art02
plan_path: docs/plans/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan.md
plan_revision: 2
verdict: PASS
---

# Tooling Relief Plan Review

## Latest Review Summary

dispatch_mode: multi-agent
decision: PASS

## Gate Decision and Rationale

**Verdict**: `PASS` (`P0: 0`, `P1: 0`, `P2: 0`, `P3: 0`) — plan revision `2` converged on Pass 2 of 2 (`MaxPlanReviewPasses = 2`). Ready for harvest into `.backlogit/` and priority-1 shipment assembly ahead of `256-S`.

* **Plan Hardening Required**: `yes` — satisfied (`## Plan Hardening` + `ProposedAction`/`ActionRisk` table covers `U1`–`U13` including `U8`/`U9`/`U13`, with Principle VIII `careful` + `freeze-scope` declared on `U3`/`U4`).
* **Bootstrap Rule Compliance**: All Pass 1 and Pass 2 reviewers dispatched strictly as **flat 1-hop leaf persona subagents** (`Adversarial Review` never invoked).

## Pass 2 Persona Coverage Table

| Persona | Mode | Model / Route | Verdict | Findings |
|---|---|---|---|---|
| Architecture Strategist | Flat 1-hop leaf subagent (Anchor) | `gpt-6.2-sol` (`high`) | PASS (converged after surgical U3/U5/U6/U8/U13 refinements) | 0 P0, 0 P1 |
| Go Reviewer | Flat 1-hop leaf subagent | Default runtime | PASS | 0 P0, 0 P1 |
| Security Lens Reviewer | Flat 1-hop leaf subagent | Default runtime | PASS | 0 P0, 0 P1 |

## Pass 1 Finding Closure Verification

### P1 Findings — All 5 Closed

1. **P1-1 (`U3` Windows Job Object lifecycle & console lineage) — CLOSED**: Dropped uncancellable `WaitForSingleObject` watcher goroutine; mirrors `internal/ops/verifyrunner_windows.go` (non-breakaway `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, forbids `DETACHED_PROCESS`/`CREATE_BREAKAWAY_FROM_JOB`, `runCtx.Err() != nil` check before `resumeSuspendedProcess`, immediate `procHandle` close, explicit `cmd.Process.Kill()` + `cmd.Wait()` on pre-assignment `OpenProcess`/`AssignProcessToJobObject` failures with non-cancelling parent test, post-assignment `TerminateJobObject` + `cmd.Wait()` before `CloseHandle(job)`, post-`Wait` quiescence loop via `JobObjectBasicAccountingInformation`, single-sourced validation/error mapping in `internal/ops/exec.go`, plus optional `ExecSpec.Stdin io.Reader`).
2. **P1-2 (`U4` POSIX `Setpgid` safety) — CLOSED**: Guards all negative-PID kills with `pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()`, maps `syscall.ESRCH` -> `os.ErrProcessDone` in `cmd.Cancel`, bounds post-`Wait` group kill to non-clean/cancelled/overflow/`ErrWaitDelay` paths, and centralizes error mapping in `internal/ops/exec.go`.
3. **P1-3 (`U5` Windows `-p 2` attestation & `ctx` propagation) — CLOSED**: Preserves unmodified `workflowPrePRRunner` attested `argv` (`CanonicalRunner`/`OSArchToolFingerprint`); injects `-p 2` only at the Windows host `HostFlags` boundary via pure helper taking explicit `goos` (honoring `-p` before `-args` and `GOFLAGS`, leaving Linux guest untouched); bounds `workflowToolVersionFingerprint` with 5s timeout + `WaitDelay` (or `ops.ExecFixedArgv`); keeps `workflowTaskOwnedPaths`/`computeOwnedPathsDigest` as backward-compatible wrappers so `internal/cli/review_cmd.go` callers remain untouched; unifies `seen["--timeout"]` and rejects empty `--timeout=`.
4. **P1-4 (`U6`/`U7` supervised OID-only Git batching & streaming) — CLOSED**: Routes batched `git cat-file --batch` through `ops.ExecFixedArgv` (`ExecSpec.Stdin`), resolving verified 40-hex blob OIDs via chunked NUL-delimited `ls-tree -z` (skipping non-blobs); `U6` skips `HEAD` enumeration on clean trees and lifts historical receipt/digest/lineage batching above per-task loops in 3 explicit commit-grouped deduplicated phases (manifests -> task budgets -> digest & lineage inputs) verified by counting all spawned Git subprocesses; `U7` rejects empty/leading-`-` `mergeBase` and runs `gitLineAttributesBatch` (keyed by `fields[i]`) BEFORE blob fetch so unmanaged binaries never hit memory/size caps.
5. **P1-5 (`U10` ART-02 containment, verifiable luggage pairing, archive-resident `done` members, schema compliance & `256-S` compatibility) — CLOSED**: Drops unschematized keys (uses schema-valid `languages.primary`/`secondary` only; fallback ONLY on `os.ErrNotExist`); reads `.gsd/workspace-profile.yaml` and `.gsd/harness-manifest.yaml` via `ops.ReadContainedReviewFile` + `backlogroot.IsSymlinkOrReparsePoint`; probes colocated tests via segment-wise `os.OpenRoot` `Lstat` + reparse check; normalizes/validates backtick paths; enforces verifiable luggage pairing (exact-stem test companion, template-mirror pair, manifest with installed mirror); includes `archive/`-resident `done` members in shipment/feature union budgets; extracts reusable `ValidateART02BudgetCompleteness`; updates `art02_test.go` `max_files_per_task=1` fixture to 2 passengers; scopes completeness to `created_at >= 2026-12-11T00:00:00Z` preserving untouched `256-S`.

### P2 Findings — All 7 Closed

1. **P2-1 (`U13` `install-harness` depth-2 drift) — CLOSED**: Serialized Wave 4 unit `U13` updates source-controlled global skill `.github/skills/install-harness/SKILL.md` (no separate `.tmpl` exists), refreshes `.gsd/harness-manifest.yaml`, and adds contract assertions in `internal/verifyworkspace/lean_review_contract_test.go`.
2. **P2-2 (`U2` fail-closed `readInstalled` & anchored check) — CLOSED**: Distinguishes `os.ErrNotExist` from containment/symlink/I/O errors, validates strict integer `subagent_depth == 1`, anchors anti-recursion checks to `## Subagent Depth` and `### Phase 2: Mandatory Parallel Dispatch`, and narrows `saw_red` to `verify_test.go`.
3. **P2-3 (`U6` lazy HEAD snapshot) — CLOSED**: Skips full `HEAD` tree enumeration on clean trees.
4. **P2-4 (`U8` single `Wait` ownership & PID-reuse safety) — CLOSED**: Enforces strict single `Wait` ownership (joining existing waiter channel on `cmd2`/`done`; `atomic.Bool` `reaped` sentinel where no separate waiter exists) + `dpid > 1 && dpid != os.Getpid()`.
5. **P2-5 (`U9` dead cleanup path in `internal/gates`) — CLOSED**: Simplified to bounded `exec.CommandContext` + `cmd.WaitDelay = 5 * time.Second` (`t.Deadline()`-aware, `>= 2m` for `go build`) with dead cleanup loops removed.
6. **P2-6 (Plan Hardening table) — CLOSED**: `U8`/`U9` and `U13` added to `ProposedAction`/`ActionRisk` table.
7. **P2-7 (`U11`/`U12`/`U13` TDD, contract assertions & exact token test name) — CLOSED**: Deliberation D5/D6 aligned (`U1`–`U13`), contract assertions owned by `U13` in `lean_review_contract_test.go`, `TestStaticPromptTokenBudgetAndPrefixStability` named accurately, raw-LF manifest hashing (`115-S`) and empty `impact_analysis` grep corroboration (`129-s`) included.

## Structural Checks

* **Units**: `13` width-isolated tasks (`U1`–`U13`), every unit strictly `<= 3` total files (bootstrap ART-02 compliant).
* **DAG**: Strictly acyclic across `4` monotonic waves; disjoint same-wave file ownership (`.gsd/harness-manifest.yaml` serialized `U1` -> `U11` -> `U12` -> `U13`; `lean_review_contract_test.go` serialized `U2` -> `U13`; `exec_test.go` serialized `U3` -> `U4`; `workflow_cmd*.go` serialized `U5` -> `U6`).

## Gate Decision and Rationale

**Verdict**: `FAIL` (`P0: 0`, `P1: 5`, `P2: 7`, `P3: 4`) — plan revision `1` requires targeted hardening revisions before harvest (`MaxPlanReviewPasses = 2`; Pass 1 of 2).

* **Plan Hardening Required**: `yes` — satisfied structurally (`## Plan Hardening` + `ProposedAction`/`ActionRisk` table present), with P1/P2 gaps in `U3`, `U4`, `U5`, `U6`/`U7`, `U8`/`U9`, `U10`, and `U2` to close in revision `2`.
* **Bootstrap Rule Compliance**: All 6 reviewers dispatched as **flat 1-hop leaf persona subagents** (no `Adversarial Review` invoked).

## Persona Coverage Table

| Persona | Mode | Model / Route | Findings |
|---|---|---|---|
| Constitution Reviewer | Flat 1-hop leaf subagent | Default runtime | 0 P0, 2 P1, 3 P2, 3 P3 |
| Go Reviewer | Flat 1-hop leaf subagent | Default runtime | 0 P0, 7 P1, 4 P2, 0 P3 |
| Scope Boundary Auditor | Flat 1-hop leaf subagent | Default runtime | 0 P0, 0 P1, 3 P2, 1 P3 |
| Learnings Researcher | Flat 1-hop leaf subagent | Default runtime | 0 P0, 3 P1, 4 P2, 3 P3 |
| Architecture Strategist | Flat 1-hop leaf subagent (Anchor) | `gpt-6.2-sol` (`high`) | 0 P0, 6 P1, 3 P2, 0 P3 |
| Security Lens Reviewer | Flat 1-hop leaf subagent | Default runtime | 0 P0, 4 P1, 2 P2, 1 P3 |

## Deduplicated Findings by Severity

### P1 (Blocking — Must Fix in Revision 2)

1. **P1-1 (`U3` Windows Job Object lifecycle & console lineage)**: Drop the uncancellable `WaitForSingleObject(procHandle, INFINITE)` watcher goroutine (Win32 handle-reuse UB & races with pipe draining / `TestBoundedBufferConcurrentWriteAndWaitDelaySafety`). Mirror `internal/ops/verifyrunner_windows.go`: check `runCtx.Err() != nil` after `AssignProcessToJobObject` before `resumeSuspendedProcess`, close `procHandle` immediately after resume, reap via `cmd.Wait()` on every post-`Start` error path before `defer CloseHandle(job)`, run post-`Wait` `TerminateJobObject` + `JobObjectBasicAccountingInformation` quiescence loop, explicitly forbid `DETACHED_PROCESS` (`2026-11-25` learning), and keep validation/exit-code mapping single-sourced in `internal/ops/exec.go`.
2. **P1-2 (`U4` POSIX `Setpgid` safety)**: Guard `pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()` (never `pid > 0`, which permits `kill(-1, SIGKILL)`). Map `syscall.ESRCH` inside `cmd.Cancel` to `os.ErrProcessDone`. Bound post-`Wait` group kill to non-clean/cancelled/overflow/`ErrWaitDelay` paths to avoid PID-reuse TOCTOU, and keep error mapping centralized in `internal/ops/exec.go`.
3. **P1-3 (`U5` Windows `-p 2` attestation & `ctx` propagation)**: Never mutate the attested `argv` returned by `workflowPrePRRunner` (it feeds `CanonicalRunner` and `OSArchToolFingerprint` asserted by existing tests). Apply Windows `-p 2` only at the effective execution-flag boundary (honoring explicit flags before `-args` and `GOFLAGS`, leaving Linux guest untouched). Also propagate `ctx` into `workflowToolVersionFingerprint` (`workflow_cmd.go:5295`), unify `seen["--timeout"]`, and reject empty `--timeout=`.
4. **P1-4 (`U6`/`U7` supervised OID-only Git batching & streaming)**: Do not spawn unsupervised raw `exec.CommandContext` with newline-framed `<rev>:<rel>` queries or unbounded in-memory blob maps. Add optional `Stdin io.Reader` to `ops.ExecSpec` (in `U3`) so batched Git commands inherit Job Object/PGID teardown, `WorkspaceRoot` containment, `gates.SanitizedGitEnv()`, and bounded stderr. Resolve target paths to verified 40-hex blob OIDs via NUL-delimited `git --no-optional-locks --literal-pathspecs ls-tree -z` (skipping non-blobs), pass only hex OIDs in bounded chunks to `git --no-optional-locks cat-file --batch`, and in `U7` run `gitLineAttributesBatch` (keyed by `fields[i]`, rejecting leading-`-` `mergeBase`) BEFORE fetching blobs so unmanaged binaries never trigger OOM or size-cap failures.
5. **P1-5 (`U10` ART-02 containment, verifiable luggage pairing, archive-resident `done` members, schema compliance & `256-S` compatibility)**:
   * Drop unschematized `test.companion_patterns` / `structure.test_companion_patterns` keys (derive from schema-valid `languages.primary`/`secondary` only; fall back to built-in defaults only on `os.ErrNotExist`).
   * Enforce strict non-symlink/non-reparse containment (`ops.ReadContainedReviewFile` + `backlogroot.IsSymlinkOrReparsePoint` on `.gsd`/leaf; segment-wise `os.OpenRoot` `Lstat` + reparse check for colocated tests — never `os.Stat` on `EvalSymlinks`-resolved paths; normalize extracted backtick paths before classification).
   * Require verifiable luggage pairing (exact-stem source-test pair, template-mirror pair, or `.gsd/harness-manifest.yaml` with a mirror in the same task) to close the 1-passenger + N-unrelated-files loophole.
   * Include `archive/`-resident `done` task members in shipment/feature union File Budgets (`2026-10-16`/`2026-10-25` learnings).
   * Extract reusable `ValidateART02BudgetCompleteness` helper, update existing `art02_test.go` `max_files_per_task=1` fixture to 2 passengers, and scope completeness enforcement cleanly so untouched pre-existing `256-S` (`249.001-T`) is not broken.

### P2 (Moderate — Address in Revision 2)

1. **P2-1 (`install-harness` depth-2 drift)**: Add serialized 3-file unit `U13` updating `templates/skills/install-harness/SKILL.md.tmpl`, `.github/skills/install-harness/SKILL.md` (line 1273), and `.gsd/harness-manifest.yaml` from depth 2 to depth 1.
2. **P2-2 (`U2` fail-closed `readInstalled` & anchored check)**: Distinguish `os.ErrNotExist` from containment/symlink/read errors in `verify.go`; anchor anti-self-nesting assertions to `## Subagent Depth` and `### Phase 2: Mandatory Parallel Dispatch`; strictly validate `subagent_depth` as integer `== 1`; narrow `saw_red` accurately to `verify_test.go`.
3. **P2-3 (`U6` lazy HEAD snapshot)**: Avoid full-repo `git ls-tree -r` on clean trees in `validateWorkflowPrePRReusePrerequisites`; load `HEAD` modes/blobs lazily only when non-skipped dirty/deleted paths require lookup.
4. **P2-4 (`U8` PID-reuse & double-`Wait` race)**: Guard `t.Cleanup` with an `atomic.Bool` `reaped` sentinel + `dpid > 1 && dpid != os.Getpid()` so happy-path runs never double-`Wait()` or kill reused PIDs.
5. **P2-5 (`U9` dead cleanup path in `internal/gates`)**: None of `internal/gates/*_test.go` call `cmd.Start()`; simplify `U9` to bounded `exec.CommandContext` + `cmd.WaitDelay = 5 * time.Second` (with `>= 2m` / `t.Deadline()`-aware budget for `go build`) and drop dead `t.Cleanup` descendant loops.
6. **P2-6 (Plan Hardening table)**: Add `U8`/`U9` to the `ProposedAction`/`ActionRisk` table.
7. **P2-7 (`U11`/`U12` TDD & prompt-diet verification)**: Record `U12` explicitly in deliberation `D5`, add contract assertions / full `./internal/verifyworkspace/...` (including `TestWave4PromptDiet`) verification, and note raw-LF manifest hashing (`115-S`) and empty `impact_analysis` grep corroboration (`129-s`).
   *Note*: Learnings Researcher's P2 about `{shipment-id}-` branch prefix is intentionally superseded by `BRANCH_CONTAINS_BACKLOG_ID` (`74AF1E14`, enforced by `gates.ValidateSemanticBranchSlug` in `art02.go:121`), which forbids backlog IDs in branch names.

### P3 (Advisory)

1. Declare Principle VIII safety mode (`careful` + `freeze-scope`) on high-risk units `U3`/`U4`.
2. Emit structured timeout expiry diagnostics and effective `-p 2` host-flag observability in `U5`.
3. Pass `goos` explicitly to `U5` helper instead of mutable package-global `var workflowGOOS`.
4. Note U6/U7 shared batch helper decomposition cleanly within the bootstrap `<= 3`-file budget.
