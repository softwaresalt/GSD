---
title: "Stage Session Memory: Track 8 Follow-Up Substrate, Concurrency, Hold-Scan & Agent Tool Hardening (224-S / 217-F)"
description: "Stage dark-mode pipeline session memory for Shipment 224-S / Feature 217-F (tasks 217.001-T..217.005-T)"
doc_type: memory
date: 2026-10-29
---

# Stage Session Memory: `224-S` / `217-F` (2026-10-29)

## Session Overview

* **Agent**: Stage (`gsd/pipeline/stage`)
* **Mode**: Dark Factory (`P-017`, `DARK_MODE_ACTIVE`, Option 1 / CAP-1)
* **Resolved Route**: `gemini-4-argon` / `google` / `high` / `long_context` (`TOOL_OK: routing-resolver-cli`)
* **Target Shipment**: `224-S` (Queued, `priority: high`, `labels: ["dag-root", "track-8", "p-021"]`)
* **Covering Feature**: `217-F` — *Track 8 Follow-Up: Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants*

## Consumed & Archived Stash Entries (Step 1 & Step 5.6)

All 7 in-scope P-021 C2 `DEFERRED SCOPE EXPANSION` entries passed the unconditional duplicate scan (Obligation A: `CLEAN DUPLICATE SCAN`, 0 duplicates), had their late PR identifiers reconciled in place via `backlogit_stash_edit` (Obligation B: `F7ECBA29` -> `PR #49`, `730C7684` -> `PR #43`, `02D81D6E` -> `PR #37`), were deliberated and planned, and were archived via `backlogit stash archive`:

1. `9152666E` (`medium`, `task`) -> `217.001-T`
2. `F7ECBA29` (`low`, `task`) -> `217.002-T`
3. `E1A8A538` (`medium`, `task`) -> `217.003-T`
4. `610CBAA9` (`medium`, `task`) -> `217.003-T`
5. `02D81D6E` (`low`, `task`) -> `217.004-T`
6. `A602872A` (`medium`, `task`) -> `217.005-T`
7. `730C7684` (`low`, `task`) -> `217.005-T`

## Artifacts Produced

* **Deliberation**: `docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md` (`status: decided`, `requires_plan_hardening: "yes"`)
* **Implementation Plan**: `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` (`plan_id: track8-substrate-concurrency-and-hold-hardening`, `revision: 6`, `plan_review_cycles: 6`, `status: reviewed`, `plan_hardening_status: hardened`)
* **Review Manifest & Immutable Attempts**:
  * `docs/reviews/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review.md` (`latest_attempt: 6`, `plan_revision: 6`, `verdict: PASS`)
  * `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-01.md`
  * `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-02.md`
  * `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-03.md`
  * `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-04.md`
  * `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-05.md`
  * `docs/reviews/review-history/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan-review-attempt-06.md`
* **PR #51 Inline Copilot Review Remediations (Revision 2 / Attempt 2)**:
  * **Thread `PRRT_kwDOVWDC_s6xryAq` (Comment `4415976076` / `PRRC_kwDOVWDC_s8AAAABBzZyjA`, `high`)**: Updated Deliberation Section 4.3, Plan Unit 3 (`217.003-T`) & `## Plan Hardening`, and `.backlogit/queue/217.003-T.md` to specify a stale-owner lock & recovery protocol on `<manifest>.review.lock`.
  * **Thread `PRRT_kwDOVWDC_s6xryBc` (Comment `4415976154` / `PRRC_kwDOVWDC_s8AAAABBzZy2g`, `medium`)**: Updated Deliberation Section 4.4, Plan Unit 4 (`217.004-T`) & `## Plan Hardening`, and `.backlogit/queue/217.004-T.md` to include 100% of `02D81D6E`'s `AtomicWrite` requirements in `217.004-T` (`internal/ops/atomicwrite.go` and `internal/ops/atomicwrite_test.go` added to file budget; symlink-destination refusal via `os.Lstat` before rename; and parent-directory `fsync` via `dir.Sync()` after `os.Rename` on POSIX).
* **PR #51 Round-2 Copilot Review Remediations (Revision 3 / Attempt 3)**:
  * **Thread `PRRT_kwDOVWDC_s6xsUaX` (Comment `4416208421` / `PRRC_kwDOVWDC_s8AAAABBzn-JQ`, `medium`)**: Replaced the user-space read-then-unlink stale-lock reclaim with an **OS-released kernel file lock** on `<manifest>.review.lock` (`syscall.Flock(LOCK_EX|LOCK_NB)` with `os.SameFile` inode-identity verification and unlink-under-lock in `internal/ops/reviewlock_unix.go` on Unix; `syscall.CreateFile` with `shareMode = 0` and `FILE_FLAG_DELETE_ON_CLOSE` in `internal/ops/reviewlock_windows.go` on Windows), added `internal/ops/reviewlock_unix.go` and `internal/ops/reviewlock_windows.go` to `217.003-T`'s file budget, and required active-holder contention, killed-subprocess (`cmd.Process.Kill()`) crash-recovery, and deterministic two-reclaimer regression tests in `internal/ops/reviewrecord_test.go` across Deliberation §4.3, Plan Unit 3 (`217.003-T`), `## Plan Hardening`, and `.backlogit/queue/217.003-T.md`.
  * **Thread `PRRT_kwDOVWDC_s6xsUbJ` (Comment `4416208500` / `PRRC_kwDOVWDC_s8AAAABBzn-dA`, `medium`)**: Defined sentinel error `ErrAtomicWriteParentSync` in `internal/ops/atomicwrite.go` when `os.Rename` succeeds on disk and `syncParentDir` fails, adapted `internal/ops/reviewrecord.go` (`recordReviewResult`, `rollback`, and `RecoverReviewRecording`) in Unit 4 (`217.004-T`) so `ErrAtomicWriteParentSync` sets `wrote.artifact` / `wrote.manifest` / `wrote.plan` before calling `rollback(err)` (and retains `.review-pending.json` if rollback/recovery durability fails), added `internal/ops/reviewrecord.go` and `internal/ops/reviewrecord_test.go` to `217.004-T` with an explicit `blocks` dependency from `217.003-T` to `217.004-T`, and required injected post-rename parent-directory sync failure tests in `internal/ops/reviewrecord_test.go` across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening`, and `.backlogit/queue/217.004-T.md`.
* **PR #51 Round-3 Copilot Review Remediations (Revision 4 / Attempt 4)**:
  * **Thread `PRRT_kwDOVWDC_s6xs1P-` (Comment `4416427903` / `PRRC_kwDOVWDC_s8AAAABBz1Xfw`, `medium`)**: Updated `acquireManifestLock` and `acquireOSLockFile` across Deliberation §4.3, Plan Unit 3 (`217.003-T`), `## Plan Hardening` Trigger 3, and `.backlogit/queue/217.003-T.md` to resolve ONLY the parent directory via `containedRel` and join the literal `.review.lock` leaf filename without dereferencing the leaf, reject any symlink, reparse point, or non-regular file at `lockAbs` via `os.Lstat(lockAbs)` before opening and via no-follow open (`syscall.O_NOFOLLOW` on Unix in `internal/ops/reviewlock_unix.go`; `FILE_FLAG_OPEN_REPARSE_POINT` without `FILE_FLAG_DELETE_ON_CLOSE` plus `GetFileInformationByHandle` reparse/directory check on Windows in `internal/ops/reviewlock_windows.go`), and require a symlinked lock-leaf regression test in `internal/ops/reviewrecord_test.go` proving the symlink target file's contents and existence remain 100% untouched.
  * **Thread `PRRT_kwDOVWDC_s6xs1Qr` (Comment `4416427972` / `PRRC_kwDOVWDC_s8AAAABBz1XxA`, `medium`)**: Updated `RecoverReviewRecording` across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4, and `.backlogit/queue/217.004-T.md` so the roll-forward branch explicitly invokes `syncParentDir` on the plan, manifest, and artifact parent directories even when `sha256Hex(plan) == sha256Hex(in.PlanNew)` (the matching-hash branch reached when a prior recovery rename succeeded before its directory sync failed), retains `.review-pending.json` and returns an error wrapping `ErrAtomicWriteParentSync` whenever `syncParentDir` fails, clears `.review-pending.json` only after parent-directory durability succeeds, and requires a multi-retry recovery durability regression test in `internal/ops/reviewrecord_test.go`.
* **PR #51 Round-4 Copilot Review Remediations (Revision 5 / Attempt 5)**:
  * **Thread `PRRT_kwDOVWDC_s6xtZot` (Comment `4416669239` / `PRRC_kwDOVWDC_s8AAAABB0EGNw`, `medium`)**: Updated `acquireManifestLock` across Deliberation §4.3, Plan Unit 3 (`217.003-T`), `## Plan Hardening` Trigger 3, and `.backlogit/queue/217.003-T.md` so the lock path is derived from the **canonical manifest identity** (`manifestAbs, mRel, err := containedRel(realRoot, root, manifestRel)` — where `containedRel` resolves any in-workspace symlink alias `alias.md -> manifest.md` to the canonical `manifestAbs` and `mRel` so callers passing `alias.md` and callers passing `manifest.md` derive the exact same canonical `.manifest.md.review.lock` and canonical `.manifest.md.review-pending.json` and contend on the same lock) while constructing `lockAbs = filepath.Join(filepath.Dir(manifestAbs), "."+filepath.Base(manifestAbs)+".review.lock")` without ever passing `lockAbs` itself through `containedRel` / `ResolveContainedPath` / `EvalSymlinks` (preserving no-follow handling of the `.review.lock` leaf via `os.Lstat`, `syscall.O_NOFOLLOW` on Unix, and `FILE_FLAG_OPEN_REPARSE_POINT` without `FILE_FLAG_DELETE_ON_CLOSE` + `GetFileInformationByHandle` on Windows), and required an alias-versus-target contention regression test in `internal/ops/reviewrecord_test.go`.
  * **Thread `PRRT_kwDOVWDC_s6xtZpN` (Comment `4416669296` / `PRRC_kwDOVWDC_s8AAAABB0EGcA`, `medium`)**: Updated `createExclusive` across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4, and `.backlogit/queue/217.004-T.md` so `createExclusive(p.intentAbs, p.intentBytes)` calls `syncParentDir(filepath.Dir(p.intentAbs))` immediately after `f.Sync()` and `f.Close()`, before `wrote.intent = true` and before any artifact directory creation or artifact write in `review-history/` occurs (removing `p.intentAbs` and returning an error wrapping `ErrAtomicWriteParentSync` on failure without creating or mutating `p.artifactAbs`, `p.manifestAbs`, or `p.planAbs`), and required a distinct-directory intent-parent sync regression test in `internal/ops/reviewrecord_test.go`.
* **PR #51 Round-5 Copilot Review Remediations (Revision 6 / Attempt 6)**:
  * **Thread `PRRT_kwDOVWDC_s6xt4T1` (Comment `4416876319` / `PRRC_kwDOVWDC_s8AAAABB0QvHw`, `medium`)**: Updated `ExecFixedArgv` (`internal/ops/exec.go`) across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4 (`P-PRM-1`), and `.backlogit/queue/217.004-T.md` so that after resolving `resolvedDir, err := ResolveContainedPath(spec.WorkspaceRoot, spec.Dir)` (or canonicalizing `spec.Dir` via `filepath.Abs` + `filepath.EvalSymlinks` when `spec.WorkspaceRoot == ""`) and verifying via `os.Stat(resolvedDir)` that `resolvedDir` is an existing directory, `ExecFixedArgv` assigns `cmd.Dir = resolvedDir` (and passes `resolvedDir` to `rejectScriptExecutable`) rather than assigning the raw `spec.Dir`, and required a regression test in `internal/ops/exec_test.go` where the caller's `cwd` is outside `spec.WorkspaceRoot` and `spec.Dir` is a relative subdirectory (`"child"`), proving `ExecFixedArgv` executes inside `<WorkspaceRoot>/child` rather than `<cwd>/child`.
  * **Thread `PRRT_kwDOVWDC_s6xt4Um` (Comment `4416876391` / `PRRC_kwDOVWDC_s8AAAABB0QvZw`, `medium`)**: Updated `rollback()` and `RecoverReviewRecording()` (`internal/ops/reviewrecord.go`) across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4 (`P-PRM-3`), and `.backlogit/queue/217.004-T.md` so `rollback` calls `syncParentDir(filepath.Dir(p.manifestAbs))` immediately after `os.Remove(p.manifestAbs)` (when `wrote.manifest` is true and `p.manifestOld == nil`) and calls `syncParentDir(filepath.Dir(p.artifactAbs))` immediately after `os.Remove(p.artifactAbs)` (when `wrote.artifact` is true), appending any sync errors to `rerrs` before checking `rerrs` so `p.intentAbs` is retained whenever syncing any rollback-mutated directory fails (and only when all rollback restores/deletions and their parent-directory syncs succeed does `rollback` remove `p.intentAbs` and sync `filepath.Dir(p.intentAbs)`); updated the `RecoverReviewRecording` roll-back branch (`!rosterHas(...)`) to call `syncParentDir(filepath.Dir(artifactAbs))` and `syncParentDir(filepath.Dir(manifestAbs))` before removing `intentAbs` even if `artifactAbs` was already unlinked on an earlier attempt (`os.IsNotExist(err)`); and required a distinct-directory rollback durability regression test in `internal/ops/reviewrecord_test.go`.

## Harvested Backlog Hierarchy & Gate Verdicts

* **Feature**: `217-F` (no `harness-surface:*` label)
* **Tasks**:
  * `217.001-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`): Bounded Streaming Reader API in `internal/bundle` & `internal/harnessread` (`9152666E`)
  * `217.002-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`): Fail-Closed Queue-Item & Backlog-Root Hold Scanning in `internal/gates/holds.go` (`F7ECBA29`)
  * `217.003-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`): Per-Manifest OS-Released Kernel File Locking (`reviewlock_unix.go` / `reviewlock_windows.go`) & Recorder/Recovery Liveness Coordination in `internal/ops/reviewrecord.go` (`E1A8A538`, `610CBAA9`)
  * `217.004-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`, depends on `217.003-T`): Harden `internal/ops` Execution, AtomicWrite (`ErrAtomicWriteParentSync` + `reviewrecord.go` rollback/recovery bookkeeping) & Path Containment Primitives (`02D81D6E`)
  * `217.005-T` (`harness-surface:none`, `size: S`, `complexity: low`, depends on `217.001-T`..`217.004-T`): Atomic Template, Mirror, and Manifest Activation for Stage MCP Review Tool Grants and Orchestrator Backlogit Tool Narrowing (`A602872A`, `730C7684`)
* **Verification Gate Results**:
  * **Resolver Preflight (`gsd harness resolve --workspace . --shipment 224-S --json`)**: `state: "HARNESS_READY"`, `reason_code: "ALL_SURFACES_PRESENT"`, `exit_code: 0`
  * **SHIP-8 Size-Composition Gate (`ah-stage-sizing-v1`)**: `unsized: 0` (int), `histogram: {"M": 4, "S": 1}` -> `PASS` (`SC-B1`)
  * **Pipeline-Topology Pre-Claim Gate (`gsd gate pipeline-topology --mode agent --shipment 224-S --phase pre_claim --json`)**: `status: "pass"`, `exit_code: 0`

## Next Steps (Handoff to Ship)

* Commit Stage artifacts on `main` (or route via Orchestrator) and invoke **Ship** for Shipment **`224-S`** (Feature **`217-F`**).
