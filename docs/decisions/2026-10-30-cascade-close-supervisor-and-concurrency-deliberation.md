---
title: "Deliberation: Cascade-Close POSIX Liveness, Detached Supervisor Handshake, Anti-Fabrication Poll, and Lock/Evidence Concurrency Hardening"
description: "Stage deliberation (P-021 C5/C6) for stash entries 48FCA1E1, A06AEEE1, 45BC65BD, C980195A, 883C5ABE, EB8888A2, and F1AEC34D into Feature 223-F / Shipment 230-S"
doc_type: deliberation
date: 2026-10-30
status: decided
agent: stage
stash_entries:
  - "48FCA1E1"
  - "A06AEEE1"
  - "45BC65BD"
  - "C980195A"
  - "883C5ABE"
  - "EB8888A2"
  - "F1AEC34D"
requires_plan_hardening: "yes"
---

# Deliberation: Cascade-Close POSIX Liveness, Detached Supervisor Handshake, Anti-Fabrication Poll, and Lock/Evidence Concurrency Hardening (`230-S` / `223-F`)

## 1. Problem Frame

During the execution and local/post-merge review of shipments `218-S` (`211-F`, PR #8) and `226-S` (`219-F`, PR #57), seven deferred scope expansions (`P-021 C2`) were captured across `internal/shipmentclose/`, `internal/gates/`, and `templates/skills/shipment-reconcile/SKILL.md.tmpl`:

1. **`48FCA1E1` (`high` / `bug`, P-021 C2 from `226-S` / `219-F`)**:
   - In `internal/shipmentclose/primitives.go` (`IsProcessAlive`, line 446), the non-Windows branch calls `proc.Signal(os.Signal(nil))`. In Go's `os` package on Unix (`exec_unix.go`), `(*Process).Signal` asserts `sig.(syscall.Signal)`, which unconditionally fails when `sig` is `os.Signal(nil)`. Consequently, every PID except `os.Getpid()` is reported as dead (`false`) on Linux and macOS, defeating `RecoverCascadeClose`'s live-owner refusal, `PollCascadeClose`'s still-running detection, and `CheckRecordedProcessLiveness` lock takeover protection.
   - `EvaluateQuiescence` in `internal/shipmentclose/primitives.go` (line 592) computes `procDead := liveness.ProvablyDead || !liveness.Alive`, which treats a lock owner recorded on a different host (`Alive: false, ProvablyDead: false`) as dead. It must instead compute `procDead := liveness.ProvablyDead`.
2. **`A06AEEE1` (`medium` / `feature`, P-021 C2 from `226-S` / `219-F`)**:
   - `226-S` added `ResolveAuthorizeValiditySeconds`, `DefaultAuthorizeWindowSeconds`, `HostLoadPerArtifactSeconds`, and `ComputeCascadeTimeoutBudget` to `internal/shipmentclose/primitives.go`, but the Go `--detach` path still executes in-process without writing `authorize.json`, emitting `never_started` (`--poll` exit 2 with `phase_written: "pre_close"` when the authorization validity window expires before child spawn), or calling those helpers in `internal/shipmentclose/workflow.go`. Once wired, the `templates/skills/shipment-reconcile/SKILL.md.tmpl` and `.github/skills/shipment-reconcile/SKILL.md` rows that `226-S` qualified as contract/helper-only must be updated.
3. **`45BC65BD` (`medium` / `bug`, P-021 C2 from `226-S` / `219-F`)**:
   - `PollCascadeClose` in `internal/shipmentclose/workflow.go` fabricates unobserved verdicts: it defaults `postcondition_verdict` to `"pass"`, `engine_verdict` to `"VERIFIED"`, `classifier_verdict` to `"CASCADE"`, `selected_close_path` to `"cascade"`, and `phase_written` to `"post_close"` (even when the `post_close` write failed with exit 8 and only the `invoking` record exists on disk). It must read these fields from the journal and/or on-disk evidence record and return `nil` (or `"invoking"` for `phase_written` when only the `invoking` record exists, and `"pre_close"` on `never_started`) when unobserved.
4. **`C980195A` (`medium` / `bug`, P-021 C2 from `226-S` / `219-F`)**:
   - Concurrency and subprocess lifecycle gaps in `internal/shipmentclose/workflow.go`:
     - (1) `RunClassifyOnly` checks `lock, locked, _ := ObservePairLock(...); if locked && lock != nil`, so a torn, unreadable, or symlinked lock file (`locked == true, lock == nil`) fails open and allows the evidence record to be overwritten while a lock file is present.
     - (2) `RunClassifyOnly` never acquires the pair lock, and `RunCascadeClose` reads and validates the existing evidence record *before* calling `AcquirePairLock`, opening a TOCTOU window where concurrent invocations can clobber an `invoking` record or overwrite a finalized `post_close` record.
     - (3) `executeShipSubprocessDefault` sets no `cmd.WaitDelay` and does not terminate the child process group/tree on timeout, so a `backlogit shipment ship` child or grandchild holding stdout/stderr pipes open can hang `cmd.Run()` past `--timeout` while holding the pair lock.
5. **`883C5ABE` (`medium` / `bug`, P-021 C2 from `226-S` / `219-F`)**:
   - INV-12 and cascade evidence follow-ups across `internal/gates/shipment_closure.go`, `internal/gates/cascade_evidence.go`, and `internal/shipmentclose/workflow.go`:
     - (1) When a linked deliberation is corrupt or dual-homed (`Action == "corrupt"` in `ComputeLinkedDeliberationDisposition`), the pre-invocation disposition plan already knows this, yet `RunClassifyOnly` / `RunCascadeClose` still select `cascade` and run `backlogit shipment ship`, only to fail *after* mutating the backlog with `POSTCONDITION_DELIBERATION_UNARCHIVED` (exit 5, `mutation_state: "indeterminate"`).
     - (2) `ApplyLinkedDeliberationDispositions` (`internal/gates/shipment_closure.go`) silently `continue`s when `os.Stat(srcPath)` fails, ignores the `os.Remove(srcPath)` error after rename, drops `Outcome`, `ReasonCode`, and `LinkSources` on applied entries, and never emits `DeliberationActionApplyFailed`.
     - (3) `deriveMutationState` (`internal/shipmentclose/workflow.go`) checks member snapshots and `PostShipmentLocation == "queue"` without comparing the shipment record's own pre/post SHA-256 digest, so an in-place edit of `.backlogit/queue/{shipment_id}.md` would still be classified `"none"` and authorize `--replace-pre-close` supersession.
     - (4) `BuildCascadeEvidenceBundle` (`internal/gates/cascade_evidence.go`) slices `stderrSnippet[:MaxStderrSnippetChars]` by raw byte offset, which can split a multi-byte UTF-8 rune.
6. **`EB8888A2` (`medium` / `task`, P-021 C2 from `218-S` / `211-F`)**:
   - Detached/attached supervisor authentication and trust hardening in `internal/shipmentclose/`:
     - Cross-check `invoking.argv_sha256` and `tool.binary_sha256` (including pre-spawn binary re-hash) before spawning the child process;
     - Require `cwd == workspace` and bounded `timeout_seconds` (`[30, 3600]`), `stream_cap_bytes` (`[4096, 16*1024*1024]`), and `quiescence_grace_seconds` (`[1, 60]`);
     - Redact `--message` or HMAC-bind `argv_sha256` with the per-run `run_id` / `nonce` so the committed evidence record does not leak an unsalted hash of unredacted `--message` or raw `owner_host`/`owner_pid`;
     - Re-extend the authorization validity window after supervisor acknowledgement (`ack.json`) so slow pre-spawn probes do not trigger false `never_started` expiries;
     - Document in `shipment-reconcile/SKILL.md(.tmpl)` that `--confirm-owner-dead` and `--confirm-engine-stopped` are operator-only flags.
7. **`F1AEC34D` (`medium` / `task`, P-021 C2 from `218-S` / `211-F`)**:
   - Unify the recovery-availability predicate and exit-code mapping across `RunCascadeClose` / `RunClassifyOnly`, `PollCascadeClose`, and `RecoverCascadeClose` (`internal/shipmentclose/workflow.go`, `internal/shipmentclose/primitives.go`) into shared pure functions (`EvaluateRecoveryAvailability`, `DeriveCloseExitCode`) with table-driven parity tests, eliminating message-substring control flow and duplicate constants.

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR (Reconciled) | Originating Review-Thread / Comment ID |
|---|---|---|---|---|---|---|
| `48FCA1E1` | `bug` / `high` | `219.004-T` | `219-F` | `226-S` | `PR #57` (merge `5ddd22ef6d2328fa488a2047967af358037a6158`; closure `PR #58` merge `5964858`) | `N/A` (local Correctness review P1 `primitives.go:446`) |
| `A06AEEE1` | `feature` / `medium` | `219.004-T`, `219.005-T` | `219-F` | `226-S` | `PR #57` (merge `5ddd22ef6d2328fa488a2047967af358037a6158`; closure `PR #58` merge `5964858`) | `N/A` (`226-S` docs audit F1b/F2 and task reports) |
| `45BC65BD` | `bug` / `medium` | `219.004-T` | `219-F` | `226-S` | `PR #57` (merge `5ddd22ef6d2328fa488a2047967af358037a6158`; closure `PR #58` merge `5964858`) | `N/A` (`226-S` local review P2 `workflow.go:804`, P3 `primitives.go:610`) |
| `C980195A` | `bug` / `medium` | `219.002-T`, `219.004-T` | `219-F` | `226-S` | `PR #57` (merge `5ddd22ef6d2328fa488a2047967af358037a6158`; closure `PR #58` merge `5964858`) | `N/A` (`226-S` local Correctness review P2 `workflow.go:215, 207, 341`) |
| `883C5ABE` | `bug` / `medium` | `219.002-T`, `219.003-T`, `219.004-T` | `219-F` | `226-S` | `PR #57` (merge `5ddd22ef6d2328fa488a2047967af358037a6158`; closure `PR #58` merge `5964858`) | `N/A` (`226-S` local Correctness review P2 `cascade_evidence.go:407`, P3 `shipment_closure.go:1425`, `workflow.go:636`, `cascade_evidence.go:509`) |
| `EB8888A2` | `task` / `medium` | `211.016-T` | `211-F` | `218-S` | `PR #8` (merge `b741eb280510eff372280d4929b8e466cb745691`) | `N/A` (`218-S` local Security P3, Concurrency P3) |
| `F1AEC34D` | `task` / `medium` | `211.016-T` | `211-F` | `218-S` | `PR #8` (merge `b741eb280510eff372280d4929b8e466cb745691`) | `N/A` (`218-S` local Maintainability P2/P3) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional full-corpus scan across `.backlogit/stash.jsonl` for all entries touching `IsProcessAlive`, `EvaluateQuiescence`, `PollCascadeClose`, `ObservePairLock`, `AcquirePairLock`, `executeShipSubprocessDefault`, `ApplyLinkedDeliberationDispositions`, `deriveMutationState`, `ResolveAuthorizeValiditySeconds`, `ComputeCascadeTimeoutBudget`, `never_started`, `argv_sha256`, and `RecoverCascadeClose`:

* **Outcome**: **`CLEAN DUPLICATE SCAN`** (0 duplicate stash entries found).
* **Cross-entry overlap noted and consolidated cleanly within this batch**:
  * `48FCA1E1` and `45BC65BD` both identify the `EvaluateQuiescence` cross-host `procDead := liveness.ProvablyDead` fix in `internal/shipmentclose/primitives.go`; this is consolidated into Unit 1 (`223.001-T`).
  * `A06AEEE1` and `EB8888A2` both touch the supervisor `authorize.json` handshake, validity window extension (`ack.json`), and `templates/skills/shipment-reconcile/SKILL.md.tmpl` + `.github/skills/shipment-reconcile/SKILL.md`; the Go runtime supervisor handshake and trust checks are consolidated into Unit 3 (`223.003-T`) and the `shipment-reconcile` skill + manifest updates into Unit 5 (`223.005-T`).
* **Adjacent stash entries verified distinct (out of scope for Batch 2)**:
  * `B6D2B6FE` (foreground Popen handle reaping), `2B1DF5D6` (`internal/ops/reviewlock` `WaitDelay`), `E01BA307`, `320499CC`, `A5FA81C4`, and `3C45433A` were inspected and confirmed distinct from the 7 target entries in `CAP-A2`.

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Reconciled `PR N/A` across all 7 stash entries in place via `backlogit_stash_edit` using the authoritative Ship-owned post-merge closure records:

* **`48FCA1E1`, `A06AEEE1`, `45BC65BD`, `C980195A`, `883C5ABE`**: Reconciled `PR N/A` to **`PR #57 (merge commit 5ddd22ef6d2328fa488a2047967af358037a6158; closure PR #58 merge commit 5964858)`** from `docs/closure/226-S-219-F-post-merge-closure.md` via `backlogit_stash_edit`. `review-thread N/A` stands on all five entries as a truthful terminal record ("no late identifier found — pre-PR local review / closure documentation audit").
* **`EB8888A2`, `F1AEC34D`**: Reconciled `PR N/A` to **`PR #8 (b741eb280510eff372280d4929b8e466cb745691)`** from `docs/closure/218-S-211-F-post-merge-closure.md` via `backlogit_stash_edit`. `review-thread N/A` stands on both entries as a truthful terminal record ("no late identifier found — pre-PR local review").

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-10-16-cascade-close-killed-mid-run-leaves-invoking-record-and-stale-lock.md` (`confidence: high`)**:
   - Establishes the anti-fabrication rule across `cascade-close` modes: unobserved fields must never be defaulted to success values (`"pass"`, `"VERIFIED"`, `"CASCADE"`, `"post_close"`, `0`), and lock ownership liveness checks must distinguish `Alive`, `ProvablyDead`, and unverified cross-host owners.
2. **`docs/compound/2026-10-19-cascade-close-never-started-under-host-load.md` (`confidence: high`)**:
   - Details how heavy host I/O (Windows Defender real-time scanning) delays supervisor startup past a short fixed validity window, requiring `ResolveAuthorizeValiditySeconds(probeLatency)`, `DefaultAuthorizeWindowSeconds = 180`, validity window re-extension after `ack.json`, and rollback of `invoking` to `pre_close` with `never_started` (`--poll` exit 2) when the child was never spawned.
3. **`docs/compound/2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md` (`confidence: high`)**:
   - Establishes that `--replace-pre-close` may supersede a finalized `post_close` record only when `mutation_state == "none"` — which requires verifying that neither any manifest member nor the shipment record itself in `.backlogit/queue/` changed bytes (`883C5ABE` item 3).
4. **`docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md` (`confidence: high`)**:
   - Highlights the importance of platform-split process-group termination (`Setpgid: true` + `syscall.Kill(-pid, syscall.SIGKILL)` on Unix; `taskkill /T /F /PID` on Windows) paired with `cmd.WaitDelay` so child processes inheriting stdout/stderr pipes cannot hang the parent past timeout.

## 4. Options & Chosen Direction

### Decision D1 (`48FCA1E1`, `45BC65BD` part 2, `F1AEC34D`): Platform-Split POSIX Liveness (`syscall.Signal(0)`), Cross-Host `EvaluateQuiescence`, and Unified Pure Recovery/Exit-Code Functions

* **Options Considered**:
  * *Option A*: Keep a single `primitives.go` file with `runtime.GOOS` branches and leave `os.Signal(nil)` or ad-hoc `kill -0` external process calls. Rejected: `syscall.Signal(0)` requires platform build tags so Windows and Unix compile cleanly with native syscalls on Unix and `tasklist`/`taskkill` on Windows.
  * *Option B (Chosen)*:
    1. **Platform-Split Liveness & Process-Group Helpers (`internal/shipmentclose/liveness_unix.go` and `internal/shipmentclose/liveness_windows.go`)**:
       - In `liveness_unix.go` (`//go:build !windows`): implement `isProcessAlivePlatform(pid int) bool` using `proc, err := os.FindProcess(pid)` followed by `err = proc.Signal(syscall.Signal(0))`, returning `true` when `err == nil || errors.Is(err, syscall.EPERM)` (process exists under another UID) and `false` otherwise (`ESRCH`, `os.ErrProcessDone`). Also implement `configureSubprocessGroup(cmd *exec.Cmd)` setting `cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}` and `cmd.Cancel` sending `syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)`.
       - In `liveness_windows.go` (`//go:build windows`): implement `isProcessAlivePlatform(pid int) bool` using `tasklist /FI "PID eq <pid>" /NH /FO CSV` (resolving `%SystemRoot%\System32\tasklist.exe` when available) and `configureSubprocessGroup(cmd *exec.Cmd)` setting `cmd.Cancel` to terminate the process tree via `taskkill /T /F /PID <pid>` with `cmd.Process.Kill()` fallback.
    2. **Cross-Host `EvaluateQuiescence` Guard (`48FCA1E1`, `45BC65BD`)**:
       - In `EvaluateQuiescence` (`internal/shipmentclose/primitives.go`), change `procDead := liveness.ProvablyDead || !liveness.Alive` to `procDead := liveness.ProvablyDead`. When `!procDead`, record `fmt.Sprintf("Process PID %d is not provably dead (%s).", liveness.PID, liveness.Reason)` in `Reasons` so an unverified cross-host lock owner (`Alive: false, ProvablyDead: false`) never satisfies quiescence.
    3. **Unified Recovery-Availability and Exit-Code Pure Functions (`F1AEC34D`)**:
       - Define `EvaluateRecoveryAvailability(recordPhase string, lockObserved bool, lock *PairLock, ownerLiveness LivenessReport, wrapperAlive *bool) (recoveryAvailable bool, reasonCode string)` and `DeriveCloseExitCode(phase string, timedOut bool, childExitCode *int, postconditionVerdict string, postWriteFailed bool, neverStarted bool) (exitCode int, outcome string)` in `internal/shipmentclose/primitives.go`, along with shared constants (`KillWaitDuration = 5 * time.Second`, `OutcomeCompleted`, `OutcomeInvocationFailed`, `OutcomePostconditionFailed`, `OutcomePostWriteFailed`, `OutcomeNeverStarted`, `RunIDRegex`, `SHA40Regex`), and consume them across `RunClassifyOnly`, `RunCascadeClose`, `PollCascadeClose`, and `RecoverCascadeClose`.

### Decision D2 (`45BC65BD` part 1, `C980195A`): Anti-Fabrication `PollCascadeClose`, Lock-First Concurrency Ordering, and Torn-Lock Fail-Closed Refusal

* **Options Considered**:
  * *Option A*: Keep `ObservePairLock` in `RunClassifyOnly` without acquiring a pair lock and only fix the `lock == nil` check. Rejected: without `AcquirePairLock`, two concurrent `--classify-only --replace-pre-close` or `RunCascadeClose` calls can still race between `ObservePairLock` and `WriteEvidenceRecord`.
  * *Option B (Chosen)*:
    1. **Fail-Closed Lock Observation & Lock-First Ordering (`C980195A` items 1 & 2)**:
       - In `RunClassifyOnly`, first call `ObservePairLock(workspaceRoot, shipmentID, featureID)`; if `locked` is `true` (whether `lock != nil` OR `lock == nil` due to a torn, unreadable, or symlinked lock file), fail closed immediately with `ExitLocked (7)`. Then acquire the pair lock via `AcquirePairLock(workspaceRoot, shipmentID, featureID, runID, mode)` (`"replace_pre_close"` or `"classify_only"`) with `defer pairLock.Release()` *before* reading, validating, or superseding `evPath`.
       - In `RunCascadeClose`, acquire the pair lock via `AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, runID, mode)` with `defer lock.Release()` *before* reading and validating the existing `evPath` evidence record. If `AcquirePairLock` fails with `ExitLocked`, inspect `evPath` and `ObservePairLock` read-only via `EvaluateRecoveryAvailability` so `RecoveryAvailable` is accurately reported (`true` only when `phase == "invoking"` and no live owner holds the lock).
    2. **Subprocess `WaitDelay` and Process-Tree Kill (`C980195A` item 3)**:
       - In `executeShipSubprocessDefault`, call `configureSubprocessGroup(cmd)` and set `cmd.WaitDelay = KillWaitDuration` (`5 * time.Second`) so child processes inheriting stdout/stderr pipes cannot hang `cmd.Run()` after context timeout.
    3. **Anti-Fabrication `PollCascadeClose` (`45BC65BD` part 1)**:
       - Add `PhaseWritten string` (`json:"phase_written,omitempty"`) to `CloseJournal`.
       - In `PollCascadeClose`, read `ClassifierVerdict`, `EngineVerdict`, `SelectedClosePath`, `PostconditionVerdict`, and `PhaseWritten` from the journal (`CloseJournal`) and/or the on-disk evidence record (`evPath`) via `firstNonEmptyPtr`, returning `nil` when unobserved rather than defaulting to `"CASCADE"`, `"VERIFIED"`, `"cascade"`, `"pass"`, or `"post_close"`. When `j.Outcome == OutcomePostWriteFailed` or only the `invoking` evidence record exists on disk, return `PhaseWritten: strPtr("invoking")` and `PostconditionVerdict: nil`.

### Decision D3 (`A06AEEE1`, `EB8888A2`): Detached Supervisor Launch, Lock-Ownership Handoff, Authorization Handshake (`authorize.json`/`ack.json`/`exit.json`), `never_started` Emission, and Supervisor Trust Hardening

* **Options Considered**:
  * *Option A*: Keep `RunCascadeClose` synchronous in-process on `--detach` and only write `authorize.json`/`ack.json`/`exit.json` inline. Rejected (PR #63 Copilot round-2 thread `PRRT_kwDOVWDC_s6yLQzf`): running `RunCascadeClose` synchronously when `opts.Detach` is true blocks the caller on the slow `backlogit shipment ship` child instead of returning exit `9` (`ExitRunning` / `ExitStarted`) while the supervisor continues asynchronously, and leaves `223.005-T`'s removal of the in-process limitation unsubstantiated.
  * *Option B (Chosen)*:
    1. **Production Detached-Supervisor Launch, CLI Supervisor Entry Point (`--supervisor-run` / `--shim`), and Bounded Two-Way Pair-Lock Handoff Barrier with Startup Failure Cleanup (`internal/shipmentclose/workflow.go`, `internal/shipmentclose/journal_persist.go`, `internal/cli/cli.go`)**:
       - Define `ExitRunning = ExitStarted` (`9`) in `internal/shipmentclose/primitives.go` so `ExitRunning` and `ExitStarted` are synonymous exit-9 constants.
       - Add `HandOffTo(newOwnerPID int) error` and `ReclaimAndRelease() error` on `*PairLock`, plus `AttachPairLock(workspaceRoot, shipmentID, featureID, runID string, parentPID int, supervisorPID int) (*PairLock, error)` (governed by `DefaultLockHandoffTimeout = 5 * time.Second` and `LockHandoffPollInterval = 10 * time.Millisecond`, injectable for tests) in `internal/shipmentclose/journal_persist.go`:
         - `lock.HandOffTo(supervisorPID)` atomically updates the on-disk lock file's `owner_pid` to `supervisorPID` and disarms the foreground caller's `lock.Release()` (`lock.handedOff = true`) so the foreground `--detach` caller's `defer lock.Release()` does NOT release the pair lock once the live background supervisor takes ownership.
         - **Child-side handoff barrier (`AttachPairLock`)**: Because the OS can schedule the spawned supervisor child before the parent finishes `lock.HandOffTo(supervisorPID)`, `AttachPairLock` polls the pair lock file while `lock.RunID == runID` and `lock.OwnerPID == parentPID` (recorded in `authorize.json` as `ParentPID`) until `lock.OwnerPID == supervisorPID` is observed on disk (or fails closed if `DefaultLockHandoffTimeout` expires, `RunID` mismatches, or the lock disappears). Only *after* `AttachPairLock` observes `lock.OwnerPID == supervisorPID` and `ValidateSupervisorPreSpawn` passes does the child write `ack.json` (`AcknowledgeAndExtendAuthorize`) and arm `defer supLock.Release()`.
         - **Parent-side startup-ack barrier and startup failure cleanup (`RunCascadeClose`)**: After spawning the child (`supervisorPID`) and calling `lock.HandOffTo(supervisorPID)`, the parent waits up to a bounded startup-ack barrier (`DefaultSupervisorAckTimeout = 5 * time.Second`, injectable for tests) for `ack.json` (which proves the child completed `AttachPairLock` and took ownership) while also checking `IsProcessAlive(supervisorPID)` and `exit.json`. If the child exits before writing `ack.json` or `DefaultSupervisorAckTimeout` expires without `ack.json` (startup failure), the parent performs **startup failure cleanup**: it terminates the child if still alive, reclaims and releases the pair lock (`lock.ReclaimAndRelease()`), rolls the evidence record back from `invoking` to `pre_close`, records `state: "never_started"` (`OutcomeNeverStarted`, `phase_written: "pre_close"`), and returns `ExitInput (2)` instead of returning `ExitRunning (9)` with a dead worker and stranded `invoking` evidence.
       - Add a background supervisor CLI entry point in `internal/cli/cli.go` (`runShipmentCascadeClose`): accept `--supervisor-run <run_id>` (and `--shim` alias) alongside `--workspace`, `--shipment`, and `--feature`, dispatching to `shipmentclose.RunDetachedSupervisor(workspace, shipmentID, featureID, runID)`.
       - When `opts.Detach` is true (and not already inside `RunDetachedSupervisor`):
         - `RunCascadeClose` acquires the pair lock, writes the `invoking` evidence record and `authorize.json` (recording `ParentPID: os.Getpid()` plus `pre_close` snapshot and `shipArgv` in `CloseJournal`), and spawns the detached background supervisor process via an injectable `DetachSupervisorSpawner` (defaulting to launching `os.Executable()` with `shipment cascade-close --supervisor-run <run_id> --workspace <ws> --shipment <S> --feature <F>` in a detached process group via platform-specific `configureDetachedProcess(cmd)`, while preserving injectable `DetachSupervisorSpawner`, `SupervisorBeforeHandOffHook`, and `ShipSubprocessRunner` / `ExecuteShipSubprocessFunc` seams for deterministic unit tests).
         - `RunCascadeClose` hands off pair-lock ownership to the spawned `supervisorPID` via `lock.HandOffTo(supervisorPID)` and updates `journal.WrapperPID = supervisorPID` in `meta.json`.
         - `RunCascadeClose` waits on the bounded startup-ack barrier (`DefaultSupervisorAckTimeout = 5 * time.Second`) for `ack.json`. Once `ack.json` is observed, `RunCascadeClose` returns `ExitRunning` (`9`, `ExitStarted`) with `Message: "detached cascade-close supervisor started (status: running)"`, `EvidencePath: strPtr(evPath)`, `JournalPath: strPtr(jDir)`, `PhaseWritten: strPtr("invoking")`, `ClassifierVerdict: strPtr("CASCADE")`, `EngineVerdict: strPtr(engineVerdict)`, `SelectedClosePath: strPtr("cascade")` without blocking on the slow `backlogit shipment ship` child. If `exit.json` already recorded `never_started` or the child died / failed to write `ack.json` within `DefaultSupervisorAckTimeout`, `RunCascadeClose` executes the startup failure cleanup (terminating child if alive, `lock.ReclaimAndRelease()`, rolling `invoking` back to `pre_close` with `state: "never_started"`, and returning `ExitInput = 2`).
       - Inside the detached supervisor process (`RunDetachedSupervisor`):
         - Load `CloseJournal` (`meta.json`), `AuthorizeRecord` (`authorize.json`), and `invoking` evidence record (`evPath`).
         - Attach to the handed-off pair lock via `AttachPairLock(workspaceRoot, shipmentID, featureID, runID, auth.ParentPID, os.Getpid())` with `defer supLock.Release()`, polling across the bounded handoff barrier (`DefaultLockHandoffTimeout = 5 * time.Second`, `LockHandoffPollInterval = 10 * time.Millisecond`) while `lock.OwnerPID == auth.ParentPID` until `lock.OwnerPID == os.Getpid()` is observed on disk.
         - Execute the pre-ack expiry check and `ValidateSupervisorPreSpawn` (checking pre-spawn expiry, `argv_sha256`, `VerifyBinarySHA256`, canonical `cwd == workspace`, and parameter bounds), and only after both `AttachPairLock` and `ValidateSupervisorPreSpawn` pass, call `AcknowledgeAndExtendAuthorize` (writing `ack.json` and extending `expires_at_utc` by `DefaultAuthorizeWindowSeconds`).
         - Execute the `backlogit shipment ship` child via `ExecuteShipSubprocessFunc`, capture `stdout.raw`/`stderr.raw`, build the `CascadeEvidenceBundle`, write `exit.json`, `post_close` evidence record (`evPath`), and terminal `meta.json`/`outcome.json`, and release the pair lock on exit.
    2. **Authorization Handshake & Helper Consumption (`A06AEEE1`, `EB8888A2`)**:
       - Measure `probeLatency` from `probeEngineSemantics(opts.Resolved.Path)` (updating `probeEngineSemantics` to return `(gates.EngineSemanticsDecision, time.Duration, error)`).
       - Compute `validitySec := ResolveAuthorizeValiditySeconds(probeLatency)`, `windowSec := max(DefaultAuthorizeWindowSeconds, validitySec+SupervisionMarginSeconds)`, and `recommendedBudget := ComputeCascadeTimeoutBudget(len(preClass.ManifestItemIDs)+1, probeLatency >= 2*time.Second)` (consuming `DefaultAuthorizeWindowSeconds`, `HostLoadPerArtifactSeconds`, `ResolveAuthorizeValiditySeconds`, and `ComputeCascadeTimeoutBudget` in `internal/shipmentclose/workflow.go`). Record `authorize_validity_seconds`, `authorize_window_seconds`, and `recommended_timeout_budget` in `pre_close`.
       - Write `authorize.json` (`AuthorizeRecord`) into `jDir` before spawning, carrying `run_id`, `shipment_id`, `feature_id`, per-run `nonce`, `issued_at_utc`, `expires_at_utc`, `validity_seconds`, `window_seconds`, `recommended_timeout_budget`, `timeout_seconds`, `stream_cap_bytes`, `quiescence_grace_seconds`, canonical `workspace`, `binary_path`, `binary_sha256`, and HMAC/nonce-bound `argv_sha256`.
       - Upon supervisor entry (`AcknowledgeSupervisorHandshake`), verify `authorize.json` before extending `expires_at_utc` by `DefaultAuthorizeWindowSeconds` (`180`s) and writing `ack.json` (`EB8888A2`).
       - Immediately before spawning `backlogit shipment ship`, run `ValidateSupervisorPreSpawn`:
         - If the authorization validity window has expired (`SupervisorNowFunc().After(expiresAt)` before ack or after extended window), do NOT spawn the child: roll the evidence record back from `invoking` to `pre_close`, set `journal.State = "never_started"`, `journal.Outcome = OutcomeNeverStarted`, `journal.PhaseWritten = "pre_close"`, `exitCode = ExitInput (2)`, write `exit.json` and `meta.json`, and return `ExitInput (2)` with `PhaseWritten: strPtr("pre_close")` and failure `"the supervised run ended: never_started"`. When `PollCascadeClose` observes `j.State == "never_started"`, it likewise returns `ExitInput (2)` with `PhaseWritten: strPtr("pre_close")`, `PostconditionVerdict: nil`, and `Failures: ["the supervised run ended: never_started"]` (`A06AEEE1`).
         - Cross-check `auth.ArgvSHA256 == journal.ArgvSHA256 == invokingRecord["argv_sha256"]`, re-hash `opts.Resolved.Path` on disk (`VerifyBinarySHA256`) against `auth.BinarySHA256` and `invoking.tool.binary_sha256`, verify canonical `cwd == workspace`, and enforce bounds on `timeout_seconds` (`[30, 3600]`), `stream_cap_bytes` (`[4096, 16*1024*1024]`), and `quiescence_grace_seconds` (`[1, 60]`) (`EB8888A2`).
       - Redact `--message` in `RedactArgv(argv)` and compute `ArgvSHA256` / `ComputeBoundArgvSHA256(argv, nonce)` so the committed evidence record never leaks an unsalted SHA-256 over unredacted `--message` (`EB8888A2`).

### Decision D4 (`883C5ABE`): Pre-Invocation Corrupt/Dual-Homed Deliberation Gate, `ApplyLinkedDeliberationDispositions` Error Surfacing, Shipment Digest Check, and UTF-8 Rune-Safe `stderrSnippet`

* **Chosen Direction**:
  1. **Pre-Invocation Corrupt/Dual-Homed Deliberation Gate (`883C5ABE` item 1)**:
     - Add `HasCorruptOrAmbiguous() (bool, []string)` on `DispositionPlanResult` in `internal/gates/shipment_closure.go` (returning `true` whenever any entry has `Action == "corrupt"`, `Location == "corrupt"`, or `Outcome == LinkedOutcomeRetainedAmbiguous`).
     - In `RunClassifyOnly` and `RunCascadeClose` (`internal/shipmentclose/workflow.go`), if `delibPlan.HasCorruptOrAmbiguous()` is true, override `closeSel` to select `safe_close` (`ExitSafeCloseSelected = 3`, reason code `"LINKED_DELIBERATION_CORRUPT_OR_AMBIGUOUS"`, or `ExitRevalidationDrift = 4` if a prior `pre_close` record selected `cascade`) *before* invoking `backlogit shipment ship`.
  2. **`ApplyLinkedDeliberationDispositions` Error Surfacing & Metadata Preservation (`883C5ABE` item 2)**:
     - In `ApplyLinkedDeliberationDispositions` (`internal/gates/shipment_closure.go`), when `os.Stat(srcPath)` fails, or when writing/renaming/removing `srcPath` fails, record a `DeliberationDispositionEntry` with `Action: DeliberationActionApplyFailed` (`"apply_failed"`), `Outcome: LinkedOutcomeRetainedReadError`, `ReasonCode: "apply_failed"`, preserving `LinkSources`, `LinkedViaItems`, and `Reason: err.Error()` (and if `os.Remove(srcPath)` fails after `os.Rename(tmpDest, destPath)`, remove `destPath` so a dual-homed file is never created). On successful apply (`"applied_" + entry.Action`), preserve `Outcome: entry.Outcome`, `ReasonCode: entry.ReasonCode`, and `LinkSources: entry.LinkSources`.
  3. **Shipment Record Digest Comparison in `deriveMutationState` (`883C5ABE` item 3)**:
     - Capture `PreShipmentSHA256` and `PostShipmentSHA256` on `CascadeEvidenceBundle` (`internal/gates/cascade_evidence.go`) and check `bundle.PreShipmentSHA256 == "" || bundle.PostShipmentSHA256 != bundle.PreShipmentSHA256` in `deriveMutationState` (`internal/shipmentclose/workflow.go`) so any in-place edit of `.backlogit/queue/{shipment_id}.md` yields `mutation_state: "indeterminate"` rather than `"none"`.
  4. **UTF-8 Rune-Safe `stderrSnippet` Truncation (`883C5ABE` item 4)**:
     - In `BuildCascadeEvidenceBundle` (`internal/gates/cascade_evidence.go`), truncate `stderrSnippet` using `truncateUTF8Safe(stderrSnippet, MaxStderrSnippetChars)` (`utf8.RuneStart` walk) before appending `"...[truncated]"`.

## 5. Decomposition into 5 Execution Units (`223-F` / `230-S`)

1. **Unit 1 (`223.001-T`, `harness-surface:harness-architect`, `size: M`, `complexity: medium`)**: Platform-split POSIX `IsProcessAlive` (`syscall.Signal(0)`), cross-host `EvaluateQuiescence` (`liveness.ProvablyDead`), and shared pure `EvaluateRecoveryAvailability` / `DeriveCloseExitCode` helpers with live-child and parity tests (`48FCA1E1`, `45BC65BD` part 2, `F1AEC34D`).
2. **Unit 2 (`223.002-T`, `harness-surface:harness-architect`, `size: M`, `complexity: medium`, depends on `223.001-T`)**: Anti-fabrication `PollCascadeClose`, pair-lock acquisition before evidence read in `RunClassifyOnly` and `RunCascadeClose`, fail-closed torn-lock refusal, and subprocess `WaitDelay` + process-tree termination (`45BC65BD` part 1, `C980195A`, `F1AEC34D`).
3. **Unit 3 (`223.003-T`, `harness-surface:harness-architect`, `size: M`, `complexity: medium`, depends on `223.001-T`, `223.002-T`)**: Production detached-supervisor launch (`--detach` returning `ExitRunning = 9` asynchronously after `ack.json` while the supervisor executes in the background), CLI supervisor entry point (`--supervisor-run <run_id>` / `--shim` in `internal/cli/cli.go`), bounded two-way parent-to-child pair-lock handoff barrier with startup failure cleanup (`HandOffTo` / `AttachPairLock` polling while `OwnerPID == parentPID`, `DefaultSupervisorAckTimeout` + `ReclaimAndRelease` + rollback to `pre_close`/`never_started` on startup failure), supervisor authorization handshake (`authorize.json`, `ack.json`, `exit.json`), `never_started` emission (`--poll` exit 2), helper consumption (`ResolveAuthorizeValiditySeconds`, `DefaultAuthorizeWindowSeconds`, `HostLoadPerArtifactSeconds`, `ComputeCascadeTimeoutBudget`), and pre-spawn binary/argv/bounds trust hardening (`A06AEEE1`, `EB8888A2`).
4. **Unit 4 (`223.004-T`, `harness-surface:harness-architect`, `size: M`, `complexity: medium`, depends on `223.002-T`, `223.003-T`)**: Pre-invocation corrupt/dual-homed linked-deliberation gate, `ApplyLinkedDeliberationDispositions` `DeliberationActionApplyFailed` + metadata preservation, `deriveMutationState` shipment SHA-256 digest comparison, and UTF-8 rune-safe `stderrSnippet` truncation (`883C5ABE`).
5. **Unit 5 (`223.005-T`, `harness-surface:none`, `size: M`, `complexity: low`, depends on `223.003-T`, `223.004-T`)**: Update `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.github/skills/shipment-reconcile/SKILL.md`, and `.gsd/harness-manifest.yaml` checksums for wired supervisor handshake/helpers and operator-only `--confirm-owner-dead` / `--confirm-engine-stopped` flags (`A06AEEE1`, `EB8888A2`).
