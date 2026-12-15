---
plan_id: "tooling-relief-review-nesting-windows-prepr-art02"
revision: 2
plan_revision: 2
title: "Tooling Relief: Adversarial Review Depth-1 Guard, Windows Pre-PR Pipe/Git-Storm Hardening & Language-Agnostic ART-02 Reform"
doc_type: "plan"
source: "docs/decisions/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-deliberation.md"
deliberation_ref: "docs/decisions/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-deliberation.md"
date: "2026-12-11"
created_at: "2026-12-11T18:10:00Z"
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
enforce_session_per_shipment: true
implementation_branch: "feat/tooling-relief-review-nesting-windows-prepr-art02"
queue_position: 1
stash_entries:
  - "F713D138"
  - "33BAE33D"
  - "B8666AD6"
  - "35B6EE3A"
compound_refs:
  - "docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-08-15-checksum-drift-fix-correctly-surfaces-preexisting-self-hosted-customization.md"
  - "docs/compound/2026-08-08-schema-mirror-mutated-in-place-without-version-bump.md"
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
  - "docs/compound/2026-10-16-safe-close-archive-resident-done-probe.md"
  - "docs/compound/2026-10-25-cascade-close-archive-resident-done-members.md"
  - "docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md"
  - "docs/compound/2026-08-01-invocation-time-model-routing-enforcement.md"
review_manifest: docs/reviews/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan-review.md"
---

# Implementation Plan: Tooling Relief — Adversarial Review Depth-1 Guard, Windows Pre-PR Pipe/Git-Storm Hardening & Language-Agnostic ART-02 Reform

## Problem Frame

Four high-priority operational bugs and friction points block fast, reliable unattended delivery on Windows and degrade Stage decomposition quality across GSD-installed workspaces:

1. **Recursive `Adversarial Review` self-nesting (`F713D138`)**: `templates/agents/adversarial-review.agent.md.tmpl` and `.github/agents/subagents/adversarial-review.agent.md` declare `subagent_depth: 2` with no anti-self-nesting guard, and `internal/verifyworkspace/verify.go` neither scans `.github/agents/subagents/*.agent.md` frontmatter nor enforces `subagent_depth == 1` + leaf-only dispatch on `adversarial-review.agent.md`.
2. **Windows `workflow pre-pr` and `ops.ExecFixedArgv` pipe-inheritance deadlocks (`33BAE33D`)**:
   * `runWorkflowPrePR` (`internal/cli/workflow_cmd.go:824`) constructs an unbounded `context.Background()`, preventing `cmd.WaitDelay` from firing when a child process stalls.
   * `ops.ExecFixedArgv` (`internal/ops/exec.go`) launches child processes without a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) or POSIX process-group (`Setpgid` + `-pid` `SIGKILL`) kill, allowing leaked grandchildren holding inherited stdout/stderr pipes to hang `cmd.Run()`.
   * `workflowPrePRRunner` (`internal/cli/workflow_cmd.go:5761`) runs Go package tests with unbounded parallelism on Windows instead of defaulting to `-p 2`, and child-spawning test helpers in `internal/cli`, `internal/deploy`, and `internal/gates` lack uniform `t.Cleanup` process-tree teardown.
3. **Windows `workflow pre-pr --linux-ci` Git-subprocess storm (`B8666AD6`)**:
   * `internal/cli/workflow_cmd.go` still invokes per-file `git ls-files -s -z`, `git ls-tree -z`, and `git show` subprocesses in `validateWorkflowPrePRReusePrerequisites` (`workflowWorkingTreePathMode`, `workflowWorkingTreeFrontmatterBlob` -> `workflowGitBlobAt`) and `workflowTaskOwnedPaths` / `workflowHistoricalShipmentManifestIDs` (often using `context.Background()`).
   * `internal/preprci/generic_gates.go` (`checkMarkdown`, `checkLineHygiene`) invokes per-file `git show HEAD:<rel>` and `git check-attr -z text eol -- <rel>` in loops over every changed file.
4. **Language-agnostic ART-02 width-cap reform & Stage File Budget completeness (`35B6EE3A`)**:
   * `internal/detectors/art/art02.go` counts every `## File Budget` line against `defaultMaxFilesPerTask = 3`, penalizing tasks that explicitly list colocated test files, `.gsd/harness-manifest.yaml`, and installed `.github/` mirrors.
   * ART-02 lacks a pre-harvest completeness check flagging any budgeted primary source file whose existing colocated test file on disk is absent from the shipment/feature union File Budget.
   * `templates/skills/impl-plan/SKILL.md.tmpl` (and installed `.github/skills/impl-plan/SKILL.md`, aligned with `harvest/SKILL.md(.tmpl)`) does not yet require Engram `impact_analysis` on changed symbols and a literal-surface grep across `templates/` + `.github/` when retiring or renaming CLI flags, gates, or readiness fields.

This shipment executes in `workflow.pr_mode: "combined"` on semantic branch `feat/tooling-relief-review-nesting-windows-prepr-art02`, prioritized at `custom_fields.queue_position: 1` ahead of `256-S` (leaving `256-S` untouched and `queued`). Every unit stays strictly within the existing `<= 3` file-budget cap so pre-harvest and post-harvest `gsd gate pre-review --base main` passes cleanly before `35B6EE3A` itself ships.

## Requirements Trace

| Stash ID | Requirement Summary | Implementation Units |
|---|---|---|
| `F713D138` | Tighten `templates/agents/adversarial-review.agent.md.tmpl` & `.github/agents/subagents/adversarial-review.agent.md` to `subagent_depth: 1`, explicitly forbid spawning `Adversarial Review` recursively (leaf personas only), preserve token ceiling `<= 2520`, refresh `.gsd/harness-manifest.yaml`, and align `.github/skills/install-harness/SKILL.md` depth reference from 2 to 1 | `U1`, `U13` |
| `F713D138` | Add template/verifier & contract checks in `internal/verifyworkspace/` rejecting `adversarial-review` `subagent_depth > 1` or missing section-anchored anti-self-nesting rule (failing closed on containment/read errors) and extending frontmatter scan to `.github/agents/subagents/*.agent.md` | `U2` |
| `33BAE33D` (2) | Harden `ops.ExecFixedArgv` with optional `Stdin io.Reader`, Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, mirroring `verifyrunner_windows.go`) and POSIX process-group (`Setpgid` + guarded `-pid` `SIGKILL`) teardown so leaked grandchildren holding inherited pipes cannot deadlock `cmd.Run()` | `U3`, `U4` |
| `33BAE33D` (1, 3a) | Replace unbounded `context.Background()` in `runWorkflowPrePR` with bounded `context.WithTimeout` (`20m` default + `--timeout` flag), propagate `ctx` into all pre-PR helpers including `workflowToolVersionFingerprint`, and default Windows `go test` pre-PR execution to bounded package parallelism (`-p 2`) at the host execution-flag boundary without mutating attested `--runner` argv | `U5` |
| `B8666AD6` | Eliminate remaining per-file `git ls-files` / `git ls-tree` / `git show` / `git check-attr` subprocess storms in `internal/cli/workflow_cmd.go` and `internal/preprci/generic_gates.go` via lazy `HEAD` lookups, chunked `ls-files`/`ls-tree`/`check-attr`, and supervised OID-only `ops.ExecFixedArgv` `cat-file --batch` | `U6`, `U7` |
| `33BAE33D` (3b) | Audit & harden spawned child-process test helpers across `internal/cli`, `internal/deploy` (`atomic.Bool` reaped-guarded `t.Cleanup` tree kill), and `internal/gates` (bounded `exec.CommandContext` + `WaitDelay` + `t.Deadline()`-aware build budget) | `U8`, `U9` |
| `35B6EE3A` (1, 2) | Implement language-agnostic ART-02 verifiable "passengers vs. luggage" width-cap classification (schema-valid `languages.primary`/`secondary`, exact-stem companion pairing, template-mirror pairing, archive-resident `done` union membership, strict non-symlink/non-reparse `os.OpenRoot` containment, `ValidateART02BudgetCompleteness` helper, and enforce-on-new-only scoping preserving `256-S`) | `U10` |
| `35B6EE3A` (3) | Mandate Engram `impact_analysis` (with empty-result grep corroboration) on changed symbols and literal-surface grep across `templates/` + `.github/` on CLI flag/gate/readiness-field retirement or rename in `impl-plan/SKILL.md(.tmpl)`, and align `harvest/SKILL.md(.tmpl)` with ART-02 passengers/luggage and pre-harvest completeness | `U11`, `U12` |

## Implementation Units (`13` Width-Isolated Tasks Across `4` Strictly Monotonic Waves)

### U1: Tighten `adversarial-review` agent template and installed mirror to `subagent_depth: 1` with leaf-only anti-recursion guard (`F713D138`)

* **Depends on**: none
* **Wave**: `1`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (3):
  * `templates/agents/adversarial-review.agent.md.tmpl`
  * `.github/agents/subagents/adversarial-review.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Change frontmatter `subagent_depth: 2` to `subagent_depth: 1` in both `templates/agents/adversarial-review.agent.md.tmpl` and `.github/agents/subagents/adversarial-review.agent.md`.
  * Replace the `## Subagent Depth` body with an explicit depth-1 leaf-only contract: maximum 1 hop (`Adversarial Review` -> leaf persona subagents with `subagent_depth: 0` only); explicitly forbid spawning `Adversarial Review` (or any non-leaf coordinator/orchestrator agent) from inside `Adversarial Review`.
  * Reinforce the leaf-only prohibition in `### Phase 2: Mandatory Parallel Dispatch` while keeping total token count of `.github/agents/subagents/adversarial-review.agent.md` strictly `<= 2520` tokens (`wave4_prompt_diet_and_surfaces_contract_test.go`).
  * Refresh the raw-LF staged-blob SHA-256 checksum (`115-S` procedure) for `.github/agents/subagents/adversarial-review.agent.md` in `.gsd/harness-manifest.yaml`.
* **Execution posture**: test-first (verify `wave4_prompt_diet_and_surfaces_contract_test.go` and `verify-workspace` after edit).
* **Verification**:
  * `saw_red`: `gsd verify-workspace --workspace . --json` fails if mirror/template checksums drift before manifest update.
  * `green_after_red`: `go test -count=1 ./internal/verifyworkspace/... -run "TestStaticPromptTokenBudgetAndPrefixStability|TestRunVerify"` passes with zero checksum drift and `subagent_depth: 1`.

### U2: Add verifier and contract checks enforcing `adversarial-review` `subagent_depth: 1` and anti-self-nesting guard (`F713D138`)

* **Depends on**: `U1`
* **Wave**: `2`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `S` / `low`
* **Files affected** (3):
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/lean_review_contract_test.go`
  * `internal/verifyworkspace/verify_test.go`
* **Changes**:
  * In `internal/verifyworkspace/verify.go`:
    * Extend the frontmatter conformity loop to also scan `.github/agents/subagents/*.agent.md` using `frontmatter.ParseFrontmatter` + `frontmatter.CheckAgent`.
    * Add a blocking targeted check `adversarial_review_depth_guard` reading `.github/agents/subagents/adversarial-review.agent.md` via `readInstalled`: distinguish `os.ErrNotExist` (not installed -> skip) from containment, symlink, or I/O errors (FAIL CLOSED — never treat non-`os.ErrNotExist` read errors as absent!).
    * Validate frontmatter `subagent_depth` strictly as integer `== 1` (rejecting bool, string, float, missing, `< 1`, or `> 1`), AND anchor anti-self-nesting assertions specifically to the `## Subagent Depth` and `### Phase 2: Mandatory Parallel Dispatch` sections (forbidding recursive `Adversarial Review` spawning and restricting dispatch to leaf personas only).
  * In `internal/verifyworkspace/lean_review_contract_test.go`: assert both `templates/agents/adversarial-review.agent.md.tmpl` and `.github/agents/subagents/adversarial-review.agent.md` declare integer `subagent_depth: 1` and contain the section-anchored anti-self-nesting leaf-only rule under `## Subagent Depth` and `### Phase 2: Mandatory Parallel Dispatch`.
  * In `internal/verifyworkspace/verify_test.go`: add targeted tests covering `PASS` (depth 1 + anchored anti-recursion guard), `FAIL` (`subagent_depth: 2` / non-integer), `FAIL` (depth 1 without section-anchored anti-recursion guard), and `FAIL` (containment/symlink read error on `adversarial-review.agent.md`).
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: new tests in `internal/verifyworkspace/verify_test.go` fail before `adversarial_review_depth_guard` and subagent frontmatter scanning are implemented in `verify.go`.
  * `green_after_red`: `go test -count=1 ./internal/verifyworkspace/...` passes completely (including `TestStaticPromptTokenBudgetAndPrefixStability`).

### U3: Harden `ops.ExecFixedArgv` with Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) process-tree isolation and optional `Stdin` (`33BAE33D`, `B8666AD6`)

* **Depends on**: none
* **Wave**: `1`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Safety Mode (Principle VIII)**: `careful` + `freeze-scope`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (3):
  * `internal/ops/exec.go`
  * `internal/ops/exec_windows.go`
  * `internal/ops/exec_test.go`
* **Changes**:
  * In `internal/ops/exec.go`:
    * Add optional `Stdin io.Reader` to `ExecSpec` (nil default preserves all existing callers; enables supervised `git cat-file --batch` in `U6`/`U7`).
    * Extract process execution behind package-level hook `var runFixedArgvCommand = runFixedArgvDefault`, keeping ALL validation (allowlist, shell/shebang rejection, working-dir containment) and ALL exit-code/context/overflow error mapping single-sourced in `internal/ops/exec.go` (platform hooks return `(cmdExitErr error, waitDelayErr bool)` / raw `Wait` error so `exec.go` owns error translation uniformly).
  * In `internal/ops/exec_windows.go` (`//go:build windows`): register `runFixedArgvWindowsJob` in `init()`, mirroring `internal/ops/verifyrunner_windows.go` deterministically:
    * Create an anonymous non-breakaway Job Object (`windows.CreateJobObject`) configured strictly with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` (forbid `JOB_OBJECT_LIMIT_BREAKAWAY_OK`, `CREATE_BREAKAWAY_FROM_JOB`, and `DETACHED_PROCESS` per `2026-11-25` learning so console handle lineage stays intact).
    * Start child with `CREATE_SUSPENDED` (`0x00000004`), attach via `windows.OpenProcess` + `windows.AssignProcessToJobObject`, and wire `cmd.Cancel = func() error { return windows.TerminateJobObject(job, 1) }`.
    * Immediately check `runCtx.Err() != nil` after `AssignProcessToJobObject` BEFORE calling `resumeSuspendedProcess` (aborting cleanly without resuming an already-cancelled child).
    * Close `procHandle` immediately after `resumeSuspendedProcess` (and on every early error path). Do NOT spawn any uncancellable `WaitForSingleObject(procHandle, INFINITE)` watcher goroutine (avoiding handle-reuse UB and pipe-drain races with `TestBoundedBufferConcurrentWriteAndWaitDelaySafety`).
    * On every post-`Start` error path BEFORE job assignment succeeds (`OpenProcess` or `AssignProcessToJobObject` failure), explicitly call `cmd.Process.Kill()` and reap via `cmd.Wait()` (because `TerminateJobObject` does not kill an unassigned suspended child — matching `verifyrunner_windows.go`); on every error path AFTER job assignment succeeds, call `windows.TerminateJobObject(job, 1)` and reap via `cmd.Wait()`, all BEFORE `defer windows.CloseHandle(job)`.
    * Keep `cmd.WaitDelay = 5 * time.Second`, and after `cmd.Wait()` returns run `windows.TerminateJobObject(job, 1)` + a bounded `JobObjectBasicAccountingInformation` quiescence loop (`ActiveProcesses == 0`) before `CloseHandle(job)` so leaked pipe-holding grandchildren are deterministically terminated before `ExecFixedArgv` returns.
  * In `internal/ops/exec_test.go`: add tests verifying (a) a pipe-holding grandchild (`GSD_OPS_EXEC_PIPE_HOLDER=1`) is terminated promptly and does not survive `ExecFixedArgv` return (checking `IsProcessAlive` / bounded wall time), (b) context cancellation kills both child and grandchild cleanly, (c) pre-assignment `AssignProcessToJobObject` failure with a non-cancelling parent context explicitly kills and reaps the suspended child without hanging, (d) `ExecSpec.Stdin` pipes bytes cleanly to a supervised child, and (e) existing `TestBoundedBufferConcurrentWriteAndWaitDelaySafety` remains race-free.
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: new grandchild-termination and `Stdin` tests in `internal/ops/exec_test.go` fail before `exec.go` + `exec_windows.go` changes are implemented.
  * `green_after_red`: `go test -count=1 ./internal/ops/... -run "TestExecFixedArgv|TestBoundedBuffer"` passes on Windows and compiles cleanly on Linux.

### U4: Add POSIX process-group (`Setpgid` + guarded `-pid` `SIGKILL`) process-tree teardown to `ops.ExecFixedArgv` (`33BAE33D`)

* **Depends on**: `U3`
* **Wave**: `2`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Safety Mode (Principle VIII)**: `careful` + `freeze-scope`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/ops/exec_unix.go`
  * `internal/ops/exec_test.go`
* **Changes**:
  * In `internal/ops/exec_unix.go` (`//go:build unix`): register `runFixedArgvUnixPGID` in `init()`:
    * Set `cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}` so the child leads its own dedicated POSIX process group (`pgid == cmd.Process.Pid`; note POSIX process groups provide best-effort teardown for same-group descendants and do not claim Linux subreaper guarantees).
    * Guard ALL negative-PID group kills strictly with `pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()` (never `pid > 0`, which would permit `kill(-1, SIGKILL)`).
    * Inside `cmd.Cancel`, send `syscall.Kill(-pid, syscall.SIGKILL)` and map `syscall.ESRCH` to `os.ErrProcessDone`.
    * Bound post-`Wait` group kill strictly to non-clean exit, cancelled context, stdout/stderr overflow, or `errors.Is(waitErr, exec.ErrWaitDelay)` paths (ignoring `syscall.ESRCH`) to avoid PID-reuse TOCTOU on clean exits.
    * Return the raw `cmd.Wait()` result to `internal/ops/exec.go` so exit-code and `ErrWaitDelay` error mapping stays single-sourced in `exec.go`.
  * In `internal/ops/exec_test.go`: extend the grandchild process-tree termination test so it asserts grandchild termination on both Windows (Job Object) and POSIX (`Setpgid` process group), plus a guard unit test for the PGID safety predicate.
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: POSIX grandchild-survival test fails on Linux before `exec_unix.go` is registered.
  * `green_after_red`: `go test -count=1 ./internal/ops/...` passes on both Windows host and Linux CI (`--linux-ci`).

### U5: Add bounded `--timeout` (`20m` default) to `runWorkflowPrePR`, propagate `ctx`, and default Windows host `go test` parallelism to `-p 2` (`33BAE33D`)

* **Depends on**: `U4`
* **Wave**: `3`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * Add `defaultWorkflowPrePRTimeout = 20 * time.Minute` and `--timeout` value flag to `parseWorkflowArgs` / `workflowOptions` (`--timeout <duration>` and `--timeout=<duration>`), unifying duplicate-flag tracking under `seen["--timeout"]`, explicitly rejecting empty `--timeout=`, non-parseable, or `<= 0` durations with exit code `2`, and documenting `--timeout` in `WorkflowUsage`.
  * Replace unbounded `ctx := context.Background()` in `runWorkflowPrePR` (`internal/cli/workflow_cmd.go:824`) with `ctx, cancel := context.WithTimeout(context.Background(), opts.timeout); defer cancel()`, emitting structured timeout expiry diagnostics when `ctx.Err() == context.DeadlineExceeded`.
  * Propagate `ctx` into all helpers invoked under `runWorkflowPrePR`:
    * Route `workflowToolVersionFingerprint` (`workflow_cmd.go:5295`) with a bounded 5s child timeout AND `cmd.WaitDelay = 5 * time.Second` (or supervised `ops.ExecFixedArgv`) so pipe drain is bounded even if a version probe leaks a grandchild.
    * Keep existing `workflowTaskOwnedPaths` and `computeOwnedPathsDigest` signatures as thin backward-compatible wrappers delegating to context-aware `workflowTaskOwnedPathsContext(ctx, ...)` and `computeOwnedPathsDigestContext(ctx, ...)` so external callers in `internal/cli/review_cmd.go` stay untouched and green within `U5`'s 2-file budget; thread `ctx` directly into `workflowHistoricalShipmentManifestIDs`, `workflowWorkingTreePathMode`, and `workflowWorkingTreeFrontmatterBlob` so timeout cancellation and `cmd.WaitDelay` fire uniformly.
  * Keep `workflowPrePRRunner` returning the UNMODIFIED attested `argv` (so `CanonicalRunner` and `OSArchToolFingerprint` receipts and tests stay bit-identical!).
  * Add pure helper `workflowApplyWindowsGoTestHostParallelism(goos string, runnerArgv []string, hostFlags []string, goflagsEnv string) ([]string, bool)` (passing `goos` explicitly instead of mutating a package global):
    * When `goos == "windows"` and `workflowIsGoTestRunner(runnerArgv)` and neither `runnerArgv` (before `-args`), `hostFlags` (before `-args`), nor `goflagsEnv` (`GOFLAGS`) already declares `-p` or `-p=`, prepend `-p`, `2` ONLY to the Windows host execution `HostFlags` (leaving the attested `runnerArgv` and Linux guest execution untouched) and record effective `-p 2` host-flag observability in pre-PR output/receipt diagnostics.
  * In `internal/cli/workflow_cmd_test.go`: add tests for (a) `--timeout` parsing (default `20m`, valid override, duplicate `--timeout` / `--timeout=`, empty `--timeout=`, zero/negative rejection), (b) expired `--timeout` cancelling `runWorkflowPrePR` with structured timeout diagnostic, and (c) Windows host `-p 2` injection preserving unmodified `CanonicalRunner`/`OSArchToolFingerprint` while honoring explicit `-p` before `-args`, `GOFLAGS=-p=4`, and non-Windows no-op.
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: new `--timeout`, `ctx` propagation, and Windows host `-p 2` tests fail before implementation.
  * `green_after_red`: `go test -count=1 ./internal/cli/... -run "TestWorkflowPrePR"` passes.

### U6: Eliminate per-file Git-subprocess storm in `internal/cli/workflow_cmd.go` via lazy `HEAD` and supervised OID-only batching (`B8666AD6`)

* **Depends on**: `U5`
* **Wave**: `4`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * Eliminate all remaining `O(N)` per-file Git subprocess spawning in pre-PR verification while routing all batched Git execution through `ops.ExecFixedArgv` (using `ExecSpec.Stdin` from `U3`, inheriting Windows Job Object / POSIX PGID teardown, `WorkspaceRoot` containment, `gates.SanitizedGitEnv()`, `--no-optional-locks`, `--literal-pathspecs`, and bounded stderr):
    * In `validateWorkflowPrePRReusePrerequisites`: collect non-skipped dirty/deleted paths first; on a clean tree, skip `HEAD` tree enumeration completely (lazy `HEAD` lookup — avoid full-repo `git ls-tree -r` on clean trees!). When non-skipped dirty/deleted paths exist, batch index modes via chunked `git --no-optional-locks --literal-pathspecs ls-files -s -z -- <paths...>` (`< 16 KiB` argv chunks) and resolve ONLY the required `HEAD` path modes + verified 40-hex blob OIDs via chunked NUL-delimited `git --no-optional-locks --literal-pathspecs ls-tree -z HEAD -- <paths...>` (skipping non-blobs such as `160000` gitlinks / `120000` symlinks).
    * Implement a bounded, streaming OID-only batch reader (`workflowReadGitBlobsByOID` via `ops.ExecFixedArgv` invoking `git --no-optional-locks cat-file --batch` with ONLY verified 40-hex OIDs fed over `Stdin` in bounded chunks, enforcing both per-blob `workflowReadLimit` and aggregate memory caps, failing closed on malformed headers/separators).
    * Move batching **above** the per-task receipt, digest, and shipment-member loops in three explicit commit-grouped, deduplicated phases whose results are reused across receipt validators without altering digest semantics:
      1. **Phase A (manifests)**: collect all required historical shipment manifest `(commit, relPath)` lookups across the outer loop, group by commit, deduplicate paths and resolved OIDs, and fetch in one chunked `ls-tree -z` -> OID-only `cat-file --batch` pass per distinct commit.
      2. **Phase B (task File Budgets)**: parse member IDs from the fetched manifests, collect all task File Budget `(commit, relPath)` lookups across all receipts/members, group by commit, deduplicate, and fetch in one batched pass per distinct commit.
      3. **Phase C (digest & lineage inputs)**: collect all owned-path digest inputs (avoiding per-task `gates.ComputeOwnedPathsDigest` Git re-reads by feeding pre-resolved per-commit blob/mode snapshots or reusing cached per-commit `workflowGitTreeSnapshot` results without changing digest semantics) and commit-lineage inputs (memoizing/batching per unique commit pair so receipts sharing a commit do not re-spawn Git lineage or blob subprocesses).
      Also route single-path `workflowGitBlobAt` / `workflowWorkingTreeFrontmatterBlob` through the same supervised helper (shared cleanly inside `workflow_cmd.go` within the `<= 3`-file bootstrap budget).
  * In `internal/cli/workflow_cmd_test.go`: add tests verifying (a) clean-tree `validateWorkflowPrePRReusePrerequisites` skips full `HEAD` `ls-tree`, (b) multi-file dirty/deleted pure-prose validation produces identical accept/reject decisions with `O(1)` supervised batched Git calls, (c) multi-task same-commit historical receipt / digest / lineage validation counts **all** spawned Git subprocesses and confirms the count scales strictly with distinct commits and chunks (not with repeated task validation) while preserving byte-identical digest hashes, (d) non-blob modes (`120000` symlink / `160000` gitlink) and malformed/oversize blobs fail closed, and (e) `ctx` cancellation terminates batched calls promptly.
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: new clean-tree lazy-lookup and OID-only batched-Git tests fail before batching refactor.
  * `green_after_red`: `go test -count=1 ./internal/cli/... -run "TestWorkflow"` passes.

### U7: Eliminate per-file `git show` and `git check-attr` storm in `internal/preprci/generic_gates.go` via attr-first filtering and supervised OID-only batching (`B8666AD6`)

* **Depends on**: `U4`
* **Wave**: `3`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/preprci/generic_gates.go`
  * `internal/preprci/generic_gates_test.go`
* **Changes**:
  * In `internal/preprci/generic_gates.go`:
    * Validate `mergeBase` fails closed if empty or starting with `-` (preventing option injection into `git diff`).
    * Compute changed tracked files once in `RunGenericCIGates` instead of twice (`checkMarkdown` + `checkLineHygiene`).
    * Run chunked `gitLineAttributesBatch(ctx, workspace, paths)` via `ops.ExecFixedArgv` (`git --no-optional-locks --literal-pathspecs check-attr -z text eol -- <chunk...>`, `< 16 KiB` argv chunks, keying parsed records strictly by `fields[i]` path from the NUL-delimited triples) **BEFORE** fetching any blobs, filtering the fetch set exclusively to markdown files and managed-text files so unmanaged binaries are never fetched into memory and never trigger OOM or size-cap failures!
    * Resolve the filtered paths to verified 40-hex blob OIDs via chunked NUL-delimited `git --no-optional-locks --literal-pathspecs ls-tree -z HEAD -- <chunk...>` (skipping non-blobs), then stream blob contents in bounded OID-only chunks via `ops.ExecFixedArgv` (`Stdin` from `U3`) invoking `git --no-optional-locks cat-file --batch` with per-blob and aggregate memory caps, sharing fetched blobs between `checkMarkdown` and `checkLineHygiene`.
  * Create `internal/preprci/generic_gates_test.go`: table-driven tests covering multi-file markdown frontmatter/MD025 H1 validation, UTF-8/BOM/CRLF managed-text checks, unmanaged binary skip BEFORE blob fetch (asserting large unmanaged binary does not fail size cap), leading-`-` `mergeBase` rejection, missing/renamed files, and `O(1)` batched subprocess execution.
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: new `generic_gates_test.go` attr-first binary-skip and OID-batching tests fail before refactor.
  * `green_after_red`: `go test -count=1 ./internal/preprci/...` passes.

### U8: Harden spawned child-process test helpers with reaped-guarded `t.Cleanup` process-tree kills in `internal/cli` and `internal/deploy` (`33BAE33D`)

* **Depends on**: `U4`
* **Wave**: `3`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (3):
  * `internal/cli/cli_test.go`
  * `internal/cli/kbdb_direct_mcp_test.go`
  * `internal/deploy/deploy_windows_live_test.go`
* **Changes**:
  * Enforce strict **single `Wait` ownership** per spawned child process across all three test files (when a waiter goroutine already owns `cmd.Wait()`, `t.Cleanup` kills the child/validated descendants and joins that waiter via its completion channel rather than calling a second `cmd.Wait()`; where no separate waiter goroutine exists, guard `t.Cleanup` with an `atomic.Bool` `reaped` sentinel set upon normal `cmd.Wait()` completion) AND guard all descendant kills with `dpid > 1 && dpid != os.Getpid()` so happy-path and timeout paths never double-`Wait()` or kill reused OS PIDs:
    * In `internal/cli/cli_test.go` (`TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity`): register `t.Cleanup` immediately after `cmd.Start()` and `cmd2.Start()` that closes stdio pipes, terminates live descendants (`ops.FindDescendantPIDs(pid)` with `dpid > 1 && dpid != os.Getpid()`), kills the child process, and either joins the existing waiter goroutine channel (`cmd2`) or drains `cmd.Wait()` via the single `reaped` owner (`cmd`) with a bounded deadline.
    * In `internal/cli/kbdb_direct_mcp_test.go` (`TestWaitForMockProcessTreeExitDrainsDescendants`): register `t.Cleanup` immediately after `cmd.Start()` that kills the child and validated descendants and joins the existing `<-done` waiter channel on abnormal exit (never calling a second `cmd.Wait()`).
    * In `internal/deploy/deploy_windows_live_test.go` (`TestRunUpdateLiveRunningExecutableAndContention`): strengthen existing `t.Cleanup` after `cmd.Start()` with single-owner `atomic.Bool` `reaped` sentinel and validated `ops.FindDescendantPIDs` cleanup before killing `cmd.Process` and draining `cmd.Wait()`.
* **Execution posture**: characterization-first (verify existing tests stay green under `-race` where supported and leak zero child processes even on forced subtest failure).
* **Verification**:
  * `saw_red` / `green_after_red`: `go test -count=1 ./internal/cli/... -run "TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity|TestWaitForMockProcessTreeExitDrainsDescendants|TestMCPStdioConformanceRunnerWithMockServer"` and `go test -count=1 ./internal/deploy/... -run "TestRunUpdateLiveRunningExecutableAndContention"` pass cleanly with zero double-`Wait()` races or surviving helper PIDs.

### U9: Harden spawned child-process test helpers with bounded `exec.CommandContext` and `WaitDelay` in `internal/gates` (`33BAE33D`)

* **Depends on**: `U4`
* **Wave**: `3`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (3):
  * `internal/gates/engine_registry_test.go`
  * `internal/gates/leaf_diff_test.go`
  * `internal/gates/line_endings_test.go`
* **Changes**:
  * Audit and harden all `exec.Command` test helpers in `internal/gates/engine_registry_test.go`, `internal/gates/leaf_diff_test.go`, and `internal/gates/line_endings_test.go` (none of which call `cmd.Start()` — keep helpers simple with no dead `t.Cleanup` descendant loops):
    * Replace unbounded `exec.Command(...)` with `exec.CommandContext(ctx, ...)` backed by a bounded `context.WithTimeout` (respecting `t.Deadline()` and giving `go build` helpers at least `2m` budget while keeping `git` helpers at `30s`) + `cmd.WaitDelay = 5 * time.Second` + `defer cancel()`.
* **Execution posture**: characterization-first.
* **Verification**:
  * `green_after_red`: `go test -count=1 ./internal/gates/... -run "TestEngineRegistry|TestLeafDiff|TestLineEndings"` passes cleanly with bounded child execution.

### U10: Implement language-agnostic ART-02 verifiable "passengers vs. luggage" width cap and pre-harvest colocated-test completeness check (`35B6EE3A`)

* **Depends on**: none
* **Wave**: `1`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (3):
  * `internal/detectors/art/art02.go`
  * `internal/detectors/art/art02_companions.go`
  * `internal/detectors/art/art02_test.go`
* **Changes**:
  * Create `internal/detectors/art/art02_companions.go`:
    * Load optional `.gsd/workspace-profile.yaml` (and `.gsd/harness-manifest.yaml` when building `manifestMap`) using strict non-symlink/non-reparse containment (`ops.ReadContainedReviewFile` + `backlogroot.IsSymlinkOrReparsePoint` on `.gsd` directory and leaf, max `1 MiB`), reading ONLY schema-valid `languages.primary` and `languages.secondary` from `workspace-profile.yaml` (no unschematized keys; 100% compatible with schema `1.0.0`/`1.1.0`/`1.2.0`). Fall back to universal built-in polyglot patterns ONLY on confirmed `os.ErrNotExist` (fail closed with a finding/error on symlink, reparse point, oversize, or malformed YAML!).
    * Normalize and validate every extracted backtick path token (rejecting `..`, absolute, drive, or UNC segments) before classification.
    * Implement `art02ClassifyBudgetPaths(profile, manifestMap, paths)` separating **passengers** (primary objective-driving files counted against `effMaxFiles`) from **verifiably paired luggage** (closing both the 0-passenger and 1-passenger + N-unrelated-files loopholes):
      1. Exact-stem colocated test companion paired with a primary source passenger in the same task (derived strictly from `languages.primary`/`secondary` mapped to the built-in polyglot table: `*_test.go`, `*.test.{ts,tsx,js,jsx,mjs,cjs}`, `*.spec.{ts,tsx,js,jsx,mjs,cjs}`, `__tests__/*`, `test_*.py`, `*_test.py`, `*_test.rs`, `*Tests.cs`, `*Test.{cs,java,kt}`). Unmatched test files count as passengers.
      2. Installed `.github/` mirror paired with its corresponding `templates/` passenger in the same task (via canonical template->mirror mapping or `.gsd/harness-manifest.yaml` `template`/`path` entries). Unmatched `.github/` files count as passengers.
      3. `.gsd/harness-manifest.yaml` ONLY when paired with at least one installed `.github/` mirror in the same task. Unpaired `.gsd/harness-manifest.yaml` counts as a passenger.
      4. Zero-passenger / unpaired fallback: non-mechanical tasks with unpaired luggage count those entries as passengers so only `batch-homogeneity:mechanical` (`complexity: trivial|low`) expands batch width.
    * Implement `art02ColocatedTestCandidates(profile, primaryPath)` returning exact-stem colocated test candidates for primary source files across Go, TypeScript/JavaScript, Python, Rust, C#, Java, and Kotlin.
    * Implement `art02ExistingRegularContainedFile(workspaceRoot, relPath)` probing disk existence via segment-by-segment `os.OpenRoot` `Lstat` + `backlogroot.IsSymlinkOrReparsePoint` (regular non-symlink/non-reparse file only — never `os.Stat` on an `EvalSymlinks`-dereferenced path).
  * Update `internal/detectors/art/art02.go`:
    * Parse shipment manifests (`*-S.md` `custom_fields.items`) alongside queued/active tasks AND `archive/`-resident `done` task members (`2026-10-16` / `2026-10-25` learnings) so ART-02 computes each task's complete **shipment union File Budget** (falling back to sibling tasks under the same `parent_id` feature across `queue/` + `archive/` when no open shipment contains the task).
    * Apply the `<= effMaxFiles` width check against the **passenger count** (reporting both passenger and luggage counts in any width-exceeded message), while continuing to require backtick formatting on ALL File Budget entries.
    * Extract reusable `ValidateART02BudgetCompleteness` helper (called by `DetectART02` and callable pre-harvest): for every budgeted primary source file (passenger) on tasks created on or after the enforce-on-new cutoff (`created_at >= 2026-12-11T00:00:00Z` or absent `created_at`, or explicit `enforce_companion_completeness: true` metadata — preserving untouched pre-existing `256-S` / `249.001-T` on live full-queue runs), check via `art02ExistingRegularContainedFile` whether an existing exact-stem colocated test file on disk is absent from the shipment/feature union File Budget; emit a `medium` ART-02 finding naming task ID, primary source file, and missing test path when absent.
  * Update `internal/detectors/art/art02_test.go`:
    * Update existing `max_files_per_task=1` fixture to use 2 passengers so it continues testing width violation cleanly.
    * Add table-driven tests across Go, TypeScript, Python, and Rust profiles covering:
      1. `3` passengers + `3` exact-stem paired tests + paired `.github/` mirror + `.gsd/harness-manifest.yaml` -> PASS.
      2. `4` passengers + `0` luggage -> FAIL (width exceeded).
      3. `1` passenger + `3` UNRELATED test/`.github/` files (unpaired luggage loophole) -> FAIL.
      4. `0` passengers + `4` test-only or `.github/`-only files (non-mechanical) -> FAIL.
      5. Malformed or symlinked `.gsd/workspace-profile.yaml` -> FAIL CLOSED (no silent fallback).
      6. Pre-harvest completeness via `ValidateART02BudgetCompleteness` and `DetectART02`: missing existing colocated test -> FAIL; colocated test present in same task, active sibling, or `archive/`-resident `done` sibling -> PASS; symlinked test file -> ignored/refused safely; pre-cutoff legacy task (`created_at: 2026-12-05T...`) -> PASS (no regression on `256-S`).
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: new verifiable-pairing, fail-closed profile containment, archive-resident union, and `ValidateART02BudgetCompleteness` tests in `art02_test.go` fail before implementation.
  * `green_after_red`: `go test -count=1 ./internal/detectors/art/...` passes completely.

### U11: Require Engram `impact_analysis`, literal-surface grep, and ART-02 passengers/luggage budgeting in `impl-plan` (`35B6EE3A`)

* **Depends on**: `U1`, `U10`
* **Wave**: `2`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (3):
  * `templates/skills/impl-plan/SKILL.md.tmpl`
  * `.github/skills/impl-plan/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * In `templates/skills/impl-plan/SKILL.md.tmpl` and `.github/skills/impl-plan/SKILL.md`:
    * Under `### Phase 2: Research the Codebase`: add a mandatory **Pre-Budget Blast-Radius & Surface Completeness** rule requiring `impl-plan` to:
      1. Run Engram `impact_analysis` on every changed, renamed, or retired symbol — corroborating any empty `impact_analysis` result with workspace grep (`129-s` learning) and falling back to workspace caller/reference grep when `ENGRAM_DEGRADED` or `agent-engram` is not installed.
      2. Run a literal-surface grep across `templates/` and `.github/` (plus `schemas/` and docs where applicable) whenever retiring or renaming CLI flags, gates, or readiness fields so every affected source, test, template, and mirror file is discovered and budgeted up front.
    * Under `#### Implementation Units`: document the ART-02 verifiable "passengers vs. luggage" distinction (primary objective-driving files counted against `<= 3`; exact-stem paired colocated tests, paired installed `.github/` mirrors, and paired `.gsd/harness-manifest.yaml` explicitly listed as tracked luggage) and note that ART-02 flags budgeted primary source files missing existing colocated tests from the shipment union File Budget.
  * Refresh the raw-LF staged-blob SHA-256 checksum (`115-S`) for `.github/skills/impl-plan/SKILL.md` in `.gsd/harness-manifest.yaml`.
* **Execution posture**: test-first (confirm `verify-workspace` and full `./internal/verifyworkspace/...` contract suite including `TestStaticPromptTokenBudgetAndPrefixStability` pass with zero unresolved placeholders or checksum drift).
* **Verification**:
  * `green_after_red`: `gsd verify-workspace --workspace . --json` and `go test -count=1 ./internal/verifyworkspace/...` pass.

### U12: Align `harvest` skill template and installed mirror with ART-02 "passengers vs. luggage" and pre-harvest completeness (`35B6EE3A`)

* **Depends on**: `U11`
* **Wave**: `3`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (3):
  * `templates/skills/harvest/SKILL.md.tmpl`
  * `.github/skills/harvest/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * In `templates/skills/harvest/SKILL.md.tmpl` and `.github/skills/harvest/SKILL.md`:
    * Update Phase 3 shaping rule 1 to reflect ART-02 verifiable "passengers vs. luggage" width budgeting (counting primary objective-driving passengers against `<= 3` while explicitly listing paired colocated test companions, paired `.github/` mirrors, and paired `.gsd/harness-manifest.yaml` as luggage in `## File Budget`) and require verifying that every budgeted primary source file's existing colocated test file appears in the shipment union File Budget before completing harvest.
    * Preserve all existing `harness-surface:*` and sizing/complexity contract paragraphs intact so `stage_harvest_surface_contract_test.go` and `stage_sizing_enforcement_contract_test.go` remain 100% green.
  * Refresh the raw-LF staged-blob SHA-256 checksum (`115-S`) for `.github/skills/harvest/SKILL.md` in `.gsd/harness-manifest.yaml`.
* **Execution posture**: test-first.
* **Verification**:
  * `green_after_red`: `go test -count=1 ./internal/verifyworkspace/...` (including `TestStageHarvest`, `TestStageSizing`, `TestStaticPromptTokenBudgetAndPrefixStability`, and `TestRunVerify`) passes with zero drift.

### U13: Align `install-harness` global skill depth documentation to depth 1 and add contract assertions for `install-harness`, `impl-plan`, and `harvest` rules (`F713D138`, `35B6EE3A`)

* **Depends on**: `U2`, `U12`
* **Wave**: `4`
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (3):
  * `.github/skills/install-harness/SKILL.md`
  * `.gsd/harness-manifest.yaml`
  * `internal/verifyworkspace/lean_review_contract_test.go`
* **Changes**:
  * In `.github/skills/install-harness/SKILL.md` (source-controlled global skill definition — no separate `.tmpl` file exists in `templates/`): update the Step 2.2 item 5 reference describing `adversarial-review.agent.md` from `"at depth 2 (dispatches multiple parallel reviewer instances)"` to `"at depth 1 (dispatches multiple parallel leaf persona subagents only; never self-nests)"` so install guidance matches `U1`/`U2` with zero depth-2 drift.
  * Refresh the raw-LF staged-blob SHA-256 checksum (`115-S`) for `.github/skills/install-harness/SKILL.md` in `.gsd/harness-manifest.yaml`.
  * In `internal/verifyworkspace/lean_review_contract_test.go`: add explicit contract assertions verifying (a) `.github/skills/install-harness/SKILL.md` describes `adversarial-review.agent.md` at depth 1 (never depth 2), (b) `templates/skills/impl-plan/SKILL.md.tmpl` and `.github/skills/impl-plan/SKILL.md` mandate Engram `impact_analysis` (with empty-result grep corroboration), literal-surface grep across `templates/` and `.github/`, and ART-02 passengers/luggage budgeting, and (c) `templates/skills/harvest/SKILL.md.tmpl` and `.github/skills/harvest/SKILL.md` mandate ART-02 passengers/luggage and pre-harvest colocated-test completeness.
* **Execution posture**: test-first.
* **Verification**:
  * `saw_red`: new `install-harness` depth-1 assertion in `lean_review_contract_test.go` fails before updating `.github/skills/install-harness/SKILL.md`.
  * `green_after_red`: `gsd verify-workspace --workspace . --json` and `go test -count=1 ./internal/verifyworkspace/...` (including `TestStaticPromptTokenBudgetAndPrefixStability`) pass with zero drift.

## Dependency Graph

```text
Wave 1 (parallel, disjoint files):
  U1  (adversarial-review tmpl/mirror/manifest)
  U3  (internal/ops/exec.go + exec_windows.go + exec_test.go)
  U10 (internal/detectors/art/art02*.go)

Wave 2 (depends on Wave 1, disjoint files):
  U2  <- U1               (internal/verifyworkspace/*)
  U4  <- U3               (internal/ops/exec_unix.go + exec_test.go)
  U11 <- U1, U10          (impl-plan tmpl/mirror + .gsd/harness-manifest.yaml)

Wave 3 (depends on Wave 2, disjoint files):
  U5  <- U4               (internal/cli/workflow_cmd.go + workflow_cmd_test.go)
  U7  <- U4               (internal/preprci/generic_gates.go + generic_gates_test.go)
  U8  <- U4               (internal/cli/*_test.go + internal/deploy/deploy_windows_live_test.go)
  U9  <- U4               (internal/gates/*_test.go)
  U12 <- U11              (harvest tmpl/mirror + .gsd/harness-manifest.yaml)

Wave 4 (depends on Wave 3, disjoint files):
  U6  <- U5               (internal/cli/workflow_cmd.go + workflow_cmd_test.go)
  U13 <- U2, U12          (.github/skills/install-harness/SKILL.md + .gsd/harness-manifest.yaml + internal/verifyworkspace/lean_review_contract_test.go)
```

* Strictly acyclic DAG across 4 monotonic waves.
* No two tasks in the same wave ever write the same file (including `.gsd/harness-manifest.yaml`: `U1` Wave 1 -> `U11` Wave 2 -> `U12` Wave 3 -> `U13` Wave 4; `lean_review_contract_test.go`: `U2` Wave 2 -> `U13` Wave 4; `exec_test.go`: `U3` Wave 1 -> `U4` Wave 2; `workflow_cmd*.go`: `U5` Wave 3 -> `U6` Wave 4).

## Decisions and Rationale

1. **Bootstrap `<= 3` total files per task**: Every unit `U1`–`U13` lists at most 3 files total so the current `ART-02` detector passes with zero violations before `U10` ships.
2. **Preserve attested `--runner` argv before host `-p 2` injection (`U5`)**: `workflowPrePRRunner` returns the unmodified attested `argv` (preserving `CanonicalRunner` and `OSArchToolFingerprint`); Windows `-p 2` is applied exclusively at the host execution-flag boundary via a pure helper accepting explicit `goos` while honoring explicit `-p` before `-args` and `GOFLAGS`.
3. **Reuse `internal/ops` Job Object & descendant primitives (`U3`, `U8`)**: `exec_windows.go` mirrors `verifyrunner_windows.go` (non-breakaway `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, no `DETACHED_PROCESS`, `runCtx.Err()` check before resume, immediate `procHandle` close, post-`Wait` quiescence loop, no uncancellable watcher goroutine), while `U8` test cleanups reuse `ops.FindDescendantPIDs` behind an `atomic.Bool` `reaped` sentinel.
4. **Supervised OID-only Git batching & attr-first binary filtering (`U6`, `U7`)**: Both `workflow_cmd.go` and `generic_gates.go` route batched `git cat-file --batch` through `ops.ExecFixedArgv` (`ExecSpec.Stdin`) with verified 40-hex OIDs from NUL-delimited `ls-tree -z` in bounded chunks (`< 16 KiB` argv chunks for `ls-files`/`ls-tree`/`check-attr`), skipping full `HEAD` scans on clean trees (`U6`) and filtering unmanaged binaries via `gitLineAttributesBatch` BEFORE fetching blobs (`U7`).
5. **Backward-compatible schema-valid workspace profile reading & enforce-on-new-only completeness (`U10`)**: ART-02 reads only schema-valid `languages.primary`/`secondary` from `.gsd/workspace-profile.yaml` via `ops.ReadContainedReviewFile` + non-reparse checks (failing closed on non-`os.ErrNotExist` errors, zero unschematized keys, zero mutation of `schemas/workspace-profile.schema.json`), includes `archive/`-resident `done` task members in shipment/feature union budgets, and scopes completeness enforcement to tasks created on/after `2026-12-11T00:00:00Z` so pre-existing untouched `256-S` remains 100% green.

## Risks and Caveats

* **Token ceiling on `adversarial-review.agent.md` (`U1`)**: `wave4_prompt_diet_and_surfaces_contract_test.go` enforces `<= 2520` tokens. Keep anti-recursion edits tight and verify via `go test ./internal/verifyworkspace/...`.
* **Windows Job Object nesting & console lineage (`U3`)**: Windows 8+ / Server 2012+ supports nested Job Objects natively; strictly forbid `JOB_OBJECT_LIMIT_BREAKAWAY_OK`, `CREATE_BREAKAWAY_FROM_JOB`, and `DETACHED_PROCESS`; handle `AssignProcessToJobObject` errors fail-closed (terminate job, reap `cmd.Wait()`, close handles).
* **Normal exit with leaked pipe-holding grandchild (`U3`, `U4`)**: `exec.Cmd.Wait()` bounds pipe wait via `cmd.WaitDelay = 5 * time.Second`; Windows runs post-`Wait` `TerminateJobObject` + `JobObjectBasicAccountingInformation` quiescence loop, while Unix bounds post-`Wait` `Kill(-pid, SIGKILL)` strictly to non-clean/cancelled/overflow/`ErrWaitDelay` paths with `pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()`.
* **False positives in ART-02 pre-harvest completeness (`U10`)**: Limit colocated-test completeness to **existing** regular non-symlink/non-reparse files probed via `os.OpenRoot` `Lstat` + `backlogroot.IsSymlinkOrReparsePoint`, matching exact-stem companions of primary passengers, with enforce-on-new-only scoping (`created_at >= 2026-12-11T00:00:00Z`) so brand-new files and untouched legacy `256-S` never trigger false positives.

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — adds `--timeout` CLI flag on `gsd workflow pre-pr`, optional `Stdin` on `ops.ExecSpec`, extends `ART-02` width/completeness semantics, and adds `adversarial_review_depth_guard` blocking verifier check.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — `ops.ExecFixedArgv` enforces workspace containment and non-breakaway OS process-tree isolation (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` / POSIX `Setpgid`), and `ART-02` enforces non-symlink/non-reparse `os.OpenRoot` containment.
* **migration, backfill, destructive data/config action, or irreversible step**: **absent** — no schema migration or destructive backfill; queue item `256-S` remains untouched.
* **external integration, operator checkpoint, or external dependency**: **absent** — uses standard library and existing `golang.org/x/sys` dependency already in `go.mod`.
* **high runtime, rollout, or rollback risk**: **present** — `ops.ExecFixedArgv` is shared across CLI, gates, pre-PR, and MCP operations; a regression in Windows handle lifecycle or Unix process-group signaling could disrupt all subprocess execution.

Requires plan hardening: yes

## Plan Hardening

### Strict-Safety Action Risk Classification (`ProposedAction` / `ActionRisk`)

| ProposedAction | Unit(s) | ActionRisk | Safeguards & Invariants |
|---|---|---|---|
| Modify `ops.ExecFixedArgv` process lifecycle with optional `Stdin`, Windows Job Object (`CREATE_SUSPENDED` + `AssignProcessToJobObject` + `TerminateJobObject` + quiescence loop, mirroring `verifyrunner_windows.go`) and Unix `Setpgid` + guarded `-pid` `SIGKILL` | `U3`, `U4` | `high` | Principle VIII `careful` + `freeze-scope`; single-source validation & error mapping in `exec.go`; forbid `DETACHED_PROCESS` and breakaway flags; check `runCtx.Err()` before resume; close `procHandle` immediately; reap `cmd.Wait()` before `CloseHandle(job)`; guard Unix kill with `pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()`, map `ESRCH` -> `os.ErrProcessDone`, bound post-`Wait` kill to non-clean/cancel/overflow/`ErrWaitDelay`. |
| Add `--timeout` + bounded `context.WithTimeout` + `ctx` propagation + Windows host `-p 2` default to `runWorkflowPrePR` | `U5` | `medium` | Unify `seen["--timeout"]`, reject empty `--timeout=` / `<= 0` before spawn; never mutate attested `workflowPrePRRunner` argv (`CanonicalRunner`/`OSArchToolFingerprint`); apply `-p 2` only to Windows host flags via explicit `goos` helper honoring `-p` before `-args` and `GOFLAGS`. |
| Replace per-file Git subprocesses with lazy `HEAD` lookups, attr-first binary filtering, and supervised OID-only `ops.ExecFixedArgv` `cat-file --batch` | `U6`, `U7` | `medium` | Route through `ops.ExecFixedArgv` (`Stdin`, Job Object/PGID, `WorkspaceRoot`, `gates.SanitizedGitEnv()`, `--no-optional-locks`, `--literal-pathspecs`); reject leading-`-` `mergeBase`; resolve only verified 40-hex blob OIDs via NUL-delimited `ls-tree -z` (skipping non-blobs); filter unmanaged binaries via `gitLineAttributesBatch` BEFORE blob fetch; enforce per-blob & aggregate memory caps and `< 16 KiB` argv chunks. |
| Harden spawned child-process test helpers (`atomic.Bool` reaped-guarded `t.Cleanup` in `internal/cli`/`internal/deploy`; bounded `exec.CommandContext` + `WaitDelay` in `internal/gates`) | `U8`, `U9` | `low` | Guard `t.Cleanup` with `atomic.Bool` `reaped` sentinel and `dpid > 1 && dpid != os.Getpid()` to prevent double-`Wait()` and PID-reuse kills; drop dead cleanup loops in `internal/gates` and honor `t.Deadline()` (`>= 2m` for `go build`). |
| Extend `verify-workspace` to scan `.github/agents/subagents/*.agent.md` and enforce section-anchored `adversarial_review_depth_guard` | `U2` | `medium` | Run `U1` before `U2`; fail closed on any non-`os.ErrNotExist` error from `readInstalled`; validate strict integer `subagent_depth == 1` and anchor anti-recursion check to `## Subagent Depth` and `### Phase 2: Mandatory Parallel Dispatch`. |
| Update `ART-02` verifiable luggage pairing and add `ValidateART02BudgetCompleteness` pre-harvest check | `U10` | `medium` | Read only schema-valid `languages.primary`/`secondary` via `ops.ReadContainedReviewFile` + non-reparse checks (fallback ONLY on `os.ErrNotExist`); require verifiable luggage pairing; include `archive/`-resident `done` members in shipment/feature union; probe disk files via segment-wise `os.OpenRoot` `Lstat` + reparse check; scope completeness to tasks created on/after `2026-12-11T00:00:00Z` to preserve `256-S`. |
| Update template/mirror skill & agent files + global `install-harness` skill + contract assertions + `.gsd/harness-manifest.yaml` raw-LF checksums | `U1`, `U11`, `U12`, `U13` | `low` | Update template (where applicable), installed mirror, and `.gsd/harness-manifest.yaml` atomically in serialized waves (`U1` -> `U11` -> `U12` -> `U13`); compute SHA-256 over raw LF staged blobs (`115-S`); validate with `gsd verify-workspace` and full `./internal/verifyworkspace/...` including `TestStaticPromptTokenBudgetAndPrefixStability`. |

### Failure Modes & Rollback Triggers

1. **Windows handle leak or `AssignProcessToJobObject` failure under nested jobs**: Every pre-assignment failure (`OpenProcess`/`AssignProcessToJobObject`) explicitly kills (`cmd.Process.Kill()`) and reaps (`cmd.Wait()`) the suspended child, and every post-assignment error branch terminates the job and reaps via `cmd.Wait()` before closing `procHandle` and `job`. Rollback trigger: any `TestExecFixedArgv` hang or `ERROR_ACCESS_DENIED` on Windows CI -> revert `U3` commit cleanly before merge.
2. **Unix `Kill(-pid, SIGKILL)` hitting wrong PGID or reused PID**: Guard strictly on `Setpgid: true` AND `pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()`, and invoke post-`Wait` group kill only on non-clean/cancelled/overflow/`ErrWaitDelay` paths. Rollback trigger: any Linux CI `--linux-ci` signal termination of the test runner -> revert `U4`.
3. **Pre-PR `--timeout` too tight for cold `--linux-ci-full`**: `20m` default is configurable via `--timeout <dur>` so operators or full-matrix runs can pass `--timeout 45m` without code changes.
4. **ART-02 false positive blocking existing `256-S` queue**: Enforce-on-new-only cutoff (`2026-12-11T00:00:00Z`) keeps untouched legacy `256-S` (`249.001-T`, `2026-12-05`) exempt, and before merge `gsd gate pre-review --base main` runs against the live repository queue to verify zero unintended findings.

## Runtime Verification and Closure

| Surface | Units | Required Runtime Verification Before Absorption | Operational Closure Expectations |
|---|---|---|---|
| `gsd verify-workspace` CLI | `U1`, `U2`, `U11`, `U12`, `U13` | `.\.bin\gsd.exe verify-workspace --workspace . --json` exits `0` with `adversarial_review_depth_guard.ok == true`, `frontmatter_conformity.ok == true`, zero checksum/placeholder errors, and `go test -count=1 ./internal/verifyworkspace/...` (including `TestStaticPromptTokenBudgetAndPrefixStability`) green | Record verifier JSON pass in shipment closure evidence; rollback via git revert of PR merge commit |
| `ops.ExecFixedArgv` cross-OS subprocess substrate | `U3`, `U4`, `U8`, `U9` | `go test -count=1 ./internal/ops/... ./internal/cli/... ./internal/deploy/... ./internal/gates/...` passes on Windows AND Linux (`--linux-ci`) with zero leaked grandchild processes or double-`Wait()` races | Record Windows + Linux CI pass receipts in closure artifact |
| `gsd workflow pre-pr` CLI | `U5`, `U6`, `U7` | `gsd workflow pre-pr --shipment <id> --linux-ci` completes cleanly within the bounded `20m` timeout with lazy `HEAD`, attr-first filtering, supervised OID-only Git batching, and Windows host `-p 2` default | Record pre-PR receipt timing and `--linux-ci` pass status in closure artifact; owner: Ship / Orchestrator |
| `gsd gate pre-review` (`ART-02`) | `U10` | `go test -count=1 ./internal/detectors/art/...` passes across Go/TS/Py/Rust fixtures AND `.\.bin\gsd.exe gate pre-review --base main` passes cleanly on the live queue (including `256-S`) | Record ART-02 gate pass in closure artifact |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-plan-review.md`.

## Operator-Authorized Amendment (U14 / 250.014-T)

The operator explicitly authorized adding one focused task (`U14` / `250.014-T`) to feature `250-F` and active shipment `257-S` to resolve the transient Windows `Access is denied` (`errno 5`) directory-rename failure in `internal/ops/reviewpacket.go:1391-1420` (`TestPrepareReviewPacketPersistsAuthoritativeRoster`), which actively blocks `257-S`'s canonical `workflow pre-pr` gate (referenced by active stash `6494974F`; `6494974F`, `3DF4EB99`, and `83BAC60E` remain active and `256-S` remains untouched and `queued`).

### U14: Add Windows retry/backoff to review packet directory replacement (`250.014-T`)

* **Depends on**: `250.004-T` (already `done`)
* **Wave**: `5` (post-recovery operator-authorized amendment)
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `S` / `low`
* **Reference Stash**: `6494974F` (kept active — also tracks unrelated KBDB/Git flakes)
* **Files affected** (2):
  * `internal/ops/reviewpacket.go`
  * `internal/ops/reviewpacket_test.go`
* **Changes**:
  * Route the directory rename/swap operations in `publishReviewPacket` (`internal/ops/reviewpacket.go:1391-1420`: `finalPath -> backupPath`, `stagePath -> finalPath`, quarantine `finalPath -> stagePath`, and rollback `backupPath -> finalPath`) through a Windows-safe retry helper that retries transient Windows `ERROR_ACCESS_DENIED` (`errno 5`) and `ERROR_SHARING_VIOLATION` (`errno 32`) errors with bounded backoff consistent with `internal/ops/atomicwrite.go` (`windowsRenameBackoffs`), while failing immediately on non-transient errors.
  * Add deterministic unit tests in `internal/ops/reviewpacket_test.go` proving transient `errno 5` and `errno 32` errors during sealed packet replacement retry and succeed, while non-transient errors fail immediately without retrying.
* **Verification**:
  * `go test ./internal/ops/...` passes cleanly.
  * `golangci-lint run --new-from-rev main` passes with 0 findings.

## Operator-Authorized Amendment (U15 / 250.015-T)

The operator explicitly authorized adding one focused task (`U15` / `250.015-T`) to feature `250-F` and active shipment `257-S` to close the pre-existing Windows ancestor-swap TOCTOU race in `start.ps1:260-282` and `templates/scripts/start.ps1.tmpl` (`TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment/raced_ancestor_swap_stays_contained`, source stash `8CD9213D`), which actively blocks `257-S`'s canonical `workflow pre-pr` gate. Stash `8CD9213D` remains active in `.backlogit/stash.jsonl` so Ship's Phase 2 in-branch `close-bundle` retires it atomically alongside `F713D138`, `33BAE33D`, `B8666AD6`, and `35B6EE3A` (while `3DF4EB99`, `83BAC60E`, and `6494974F` remain active and `256-S` remains untouched and `queued`).

### U15: Close Windows startup ancestor-swap TOCTOU window in `start.ps1` (`250.015-T`)

* **Depends on**: `250.014-T` (already `done`)
* **Wave**: `6` (post-recovery operator-authorized amendment)
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `S` / `medium`
* **Source Stash**: `8CD9213D` (kept active for atomic retirement during `257-S` Phase 2 `close-bundle`)
* **Files affected** (3):
  * `templates/scripts/start.ps1.tmpl`
  * `start.ps1`
  * `internal/startupscript/startup_temp_reroute_test.go`
* **Changes**:
  * In `templates/scripts/start.ps1.tmpl` and `start.ps1` (lines 260–282): eliminate the Windows ancestor-swap TOCTOU window by pinning each directory segment handle with `CreateFileW` (`FILE_FLAG_BACKUP_SEMANTICS | FILE_FLAG_OPEN_REPARSE_POINT`, share mode `0x3` without `FILE_SHARE_DELETE`), verifying directory and non-reparse-point attributes directly on the pinned handle via `GetFileInformationByHandle` (instead of path-based `Get-Item -LiteralPath`) before creating or descending into the next child segment, and using single-segment creation (`CreateDirectoryW`) so no child entry is ever created through a swapped symlink.
  * Preserve full parity between `templates/scripts/start.ps1.tmpl` and `start.ps1`. Note: `start.ps1` is tracked in `.gsd/harness-manifest.yaml` (`template: "scripts/start.ps1.tmpl"`), so Ship must refresh `start.ps1`'s raw-LF staged-blob SHA-256 checksum in `.gsd/harness-manifest.yaml` (already owned by `257-S`'s shipment union File Budget via `250.001-T`/`250.011-T`/`250.012-T`/`250.013-T`) and verify `gsd verify-workspace --workspace . --json` reports zero checksum drift.
  * Strengthen/verify `TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment` in `internal/startupscript/startup_temp_reroute_test.go` so `raced_ancestor_swap_stays_contained` passes deterministically across repeated runs.
* **Verification**:
  * `go test -count=5 -run TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment ./internal/startupscript` passes cleanly with zero entries outside the fixture workspace.
  * `.\.bin\gsd.exe verify-workspace --workspace . --json` passes with zero checksum drift on `start.ps1`.

## Operator-Authorized Amendment (U16 / 250.016-T)

The operator explicitly authorized adding one focused task (`U16` / `250.016-T`) to feature `250-F` and active shipment `257-S` to harden `DiscoverAdapterTargets` (`internal/preprci/substrate.go`, source stash `3AA05833`) so `.worktrees/` (actively used by the operator), `.proof-scratch/`, and all `.`-prefixed directories are excluded by design and `excludedRoots` is configurable via `.gsd/config.yaml` rather than hardcoded. Stash `3AA05833` remains active in `.backlogit/stash.jsonl` so Ship's Phase 2 in-branch `close-bundle` retires it atomically alongside `F713D138`, `33BAE33D`, `B8666AD6`, `35B6EE3A`, and `8CD9213D` (while `3DF4EB99`, `83BAC60E`, `6494974F`, `DE1AFF2D`, `938B7736`, `85CB1FBE`, and `1CF798FB` remain active and `256-S` remains untouched and `queued`).

### U16: Make pre-PR `DiscoverAdapterTargets` root exclusions configurable and exclude all dot-prefixed directories (`250.016-T`)

* **Depends on**: `250.015-T` (already `done`)
* **Wave**: `7` (post-recovery operator-authorized amendment)
* **Cadence**: `per_task_full`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `S` / `low`
* **Source Stash**: `3AA05833` (kept active for atomic retirement during `257-S` Phase 2 `close-bundle`)
* **Files affected** (2):
  * `internal/preprci/substrate.go`
  * `internal/preprci/substrate_test.go`
* **Changes**:
  * Add `ExcludedRoots []string` (`json:"excluded_roots,omitempty" yaml:"excluded_roots,omitempty"`) to `PrePRConfig` in `internal/preprci/substrate.go`, loaded from `.gsd/config.yaml` `workflow.pre_pr.excluded_roots` via `LoadPrePRConfig`.
  * Provide `DefaultExcludedRoots()` returning the default root exclusions (`references`, `vendor`, `node_modules`, `.git`, `.gsd`, `.backlogit`, `.bin`, `.copilot`, `.proof-scratch`, `.worktrees`).
  * Exclude all `.`-prefixed directories by design during `DiscoverAdapterTargets` / `DiscoverAdapterTargetsWithConfig` (checking `strings.HasPrefix(name, ".")` for any directory segment, in addition to merged default + configured `ExcludedRoots`), while preserving `DiscoverAdapterTargets(workspace, adapters)` signature compatibility (loading workspace `PrePRConfig` when present and falling back to defaults if `.gsd/config.yaml` is absent).
  * Add deterministic unit tests in `internal/preprci/substrate_test.go` proving: (a) `.worktrees/*`, `.proof-scratch/*`, and arbitrary `.foo/*` directories containing `go.mod` are skipped by default; (b) default non-dot roots (`references`, `vendor`, `node_modules`) remain skipped; (c) custom `workflow.pre_pr.excluded_roots` entries in `.gsd/config.yaml` (e.g., `scratch_out`) are honored; (d) legitimate nested modules remain discovered.
* **Verification**:
  * `go test ./internal/preprci/...` passes cleanly.
  * `golangci-lint run --new-from-rev main` passes with 0 findings.

