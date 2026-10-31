---
title: "Cascade-Close POSIX Liveness, Detached Supervisor Handshake, Anti-Fabrication Poll, and Lock/Evidence Concurrency Hardening Plan"
description: "Deliver platform-split POSIX IsProcessAlive (syscall.Signal(0)), cross-host EvaluateQuiescence, and shared pure recovery/exit-code helpers (48FCA1E1, 45BC65BD, F1AEC34D); anti-fabrication PollCascadeClose, lock-first concurrency ordering, torn-lock refusal, and subprocess WaitDelay/tree kill (45BC65BD, C980195A, F1AEC34D); detached/attached supervisor authorization handshake (authorize.json/ack.json/exit.json), never_started emission, helper wiring, and trust hardening (A06AEEE1, EB8888A2); INV-12 corrupt/dual-homed pre-invocation gate, ApplyLinkedDeliberationDispositions error surfacing, deriveMutationState shipment digest check, and UTF-8 rune-safe stderrSnippet truncation (883C5ABE); and shipment-reconcile skill/manifest alignment (A06AEEE1, EB8888A2)"
doc_type: plan
date: 2026-10-30
plan_id: "cascade-close-supervisor-and-concurrency"
artifact_version: 1
revision: 3
plan_revision: 3
plan_review_cycles: 3
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "223-F"
shipment_id: "230-S"
deliberation_path: "docs/decisions/2026-10-30-cascade-close-supervisor-and-concurrency-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-30-cascade-close-supervisor-and-concurrency-deliberation.md covering stash entries 48FCA1E1, A06AEEE1, 45BC65BD, C980195A, 883C5ABE, EB8888A2, and F1AEC34D"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review-attempt-01.md"
  - "revised to revision 2 addressing PR #63 Copilot round-2 thread PRRT_kwDOVWDC_s6yLQzf"
  - "review attempt 2: PASS (plan revision 2) -> docs/reviews/review-history/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review-attempt-02.md"
  - "revised to revision 3 addressing PR #63 Copilot round-3 thread PRRT_kwDOVWDC_s6yLaiu"
  - "review attempt 3: PASS (plan revision 3) -\u003e docs/reviews/review-history/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review-attempt-03.md"
review_manifest: docs/reviews/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review.md
---

# Implementation Plan: Cascade-Close POSIX Liveness, Detached Supervisor Handshake, Anti-Fabrication Poll, and Lock/Evidence Concurrency Hardening (`230-S` / `223-F`)

## Problem Frame

Seven deferred scope expansions (`48FCA1E1`, `A06AEEE1`, `45BC65BD`, `C980195A`, `883C5ABE`, `EB8888A2`, and `F1AEC34D`) from shipments `218-S` (`211-F`, PR #8) and `226-S` (`219-F`, PR #57) were deliberated in `docs/decisions/2026-10-30-cascade-close-supervisor-and-concurrency-deliberation.md` (`CAP-A2`, Batch 2 of 3):

1. **`48FCA1E1` (`high` / `bug`) & `45BC65BD` (`medium` / `bug`, part 2) & `F1AEC34D` (`medium` / `task`)**:
   - `IsProcessAlive` in `internal/shipmentclose/primitives.go` calls `proc.Signal(os.Signal(nil))` on non-Windows, which always fails Go's `syscall.Signal` type assertion and reports every non-self PID as dead on Linux/macOS. Split platform-specific liveness and process-group helpers into `internal/shipmentclose/liveness_unix.go` (`//go:build !windows`, calling `proc.Signal(syscall.Signal(0))` and treating `nil` and `syscall.EPERM` as alive) and `internal/shipmentclose/liveness_windows.go` (`//go:build windows`).
   - Fix `EvaluateQuiescence` in `internal/shipmentclose/primitives.go` so `procDead := liveness.ProvablyDead` (never treating an unverified cross-host `!liveness.Alive` lock owner as dead).
   - Unify the recovery-availability predicate and exit-code mapping into shared pure functions (`EvaluateRecoveryAvailability`, `DeriveCloseExitCode`) and consolidated constants in `internal/shipmentclose/primitives.go` with table-driven parity tests (`F1AEC34D`).
2. **`45BC65BD` (`medium` / `bug`, part 1) & `C980195A` (`medium` / `bug`) & `F1AEC34D` (`medium` / `task`)**:
   - Eliminate fabricated verdict defaults in `PollCascadeClose` (`internal/shipmentclose/workflow.go`): read `postcondition_verdict`, `engine_verdict`, `classifier_verdict`, `selected_close_path`, and `phase_written` from the journal (`CloseJournal`) and/or on-disk evidence record and return `nil` (or `"invoking"` for `phase_written` when `post_close` write failed or only the `invoking` record exists) when unobserved, rather than defaulting to `"pass"`, `"VERIFIED"`, `"CASCADE"`, `"cascade"`, and `"post_close"`.
   - Harden `cascade-close` lock and evidence concurrency (`C980195A`):
     - (1) In `RunClassifyOnly`, fail closed (`ExitLocked = 7`) whenever `ObservePairLock` returns `locked == true` even when `lock == nil` (torn, unreadable, or symlinked lock file);
     - (2) Acquire the pair lock (`AcquirePairLock`) *before* reading, validating, or superseding the existing evidence record in `RunClassifyOnly` (`--replace-pre-close` and `--classify-only`) and `RunCascadeClose` so concurrent runs cannot clobber an `invoking` record or overwrite a finalized `post_close`;
     - (3) Configure `configureSubprocessGroup(cmd)` and set `cmd.WaitDelay = KillWaitDuration` (`5 * time.Second`) in `executeShipSubprocessDefault` so child processes inheriting pipes are killed on timeout and cannot hang `cmd.Run()` while holding the pair lock.
3. **`A06AEEE1` (`medium` / `feature`) & `EB8888A2` (`medium` / `task`)**:
   - Wire the production detached-supervisor launch, bounded two-way parent-to-child pair-lock handoff barrier with startup failure cleanup, and detached/attached supervisor authorization handshake (`authorize.json`, `ack.json`, `exit.json`) in `internal/shipmentclose/` and `internal/cli/cli.go`:
     - When `opts.Detach` is true (and not running inside the detached supervisor child itself), `RunCascadeClose` acquires the pair lock, writes `invoking` evidence and `authorize.json` (including `ParentPID: os.Getpid()`), spawns the detached background supervisor process (`gsd shipment cascade-close --supervisor-run <run_id> ...` or `--shim` with `DetachSupervisorSpawner`, defaulting to launching `os.Executable()` in a detached process group while preserving injectable `DetachSupervisorSpawner`, `SupervisorBeforeHandOffHook`, and `ShipSubprocessRunner` / `ExecuteShipSubprocessFunc` seams for unit tests), hands off pair-lock ownership to the spawned supervisor PID in the lock file (`lock.HandOffTo(supervisorPID)`), and waits up to a bounded startup-ack barrier (`DefaultSupervisorAckTimeout = 5 * time.Second`, injectable for tests) for `ack.json` while monitoring `IsProcessAlive(supervisorPID)` and `exit.json`. Once `ack.json` is observed, `RunCascadeClose` returns exit `9` (`ExitRunning` / `ExitStarted`) without blocking on the slow `backlogit shipment ship` child. If the child exits before writing `ack.json` or `DefaultSupervisorAckTimeout` expires without `ack.json` (startup failure), the parent performs **startup failure cleanup**: it terminates the child if still alive, reclaims and releases the pair lock (`lock.ReclaimAndRelease()`), rolls the evidence record back from `invoking` to `pre_close`, records `state: "never_started"` (`OutcomeNeverStarted`, `phase_written: "pre_close"`), and returns `ExitInput (2)` instead of returning `ExitRunning (9)` with a dead worker and stranded `invoking` evidence;
     - The detached supervisor process (`RunDetachedSupervisor` invoked via `--supervisor-run <run_id>` / `--shim` in `runShipmentCascadeClose`) calls `AttachPairLock` (governed by `DefaultLockHandoffTimeout = 5 * time.Second` and `LockHandoffPollInterval = 10 * time.Millisecond`, injectable for tests), which polls the pair lock file while `lock.RunID == runID` and `lock.OwnerPID == parentPID` (recorded in `authorize.json` as `ParentPID`) until `lock.OwnerPID == supervisorPID` is observed on disk (or fails closed if the barrier timeout expires, `RunID` mismatches, or the lock disappears). Only *after* `AttachPairLock` observes `lock.OwnerPID == supervisorPID` and `ValidateSupervisorPreSpawn` passes does the child write `ack.json` (`AcknowledgeAndExtendAuthorize`), execute the `backlogit shipment ship` child, write `exit.json` and the finalized `post_close` evidence record, and release the pair lock;
     - Consume `ResolveAuthorizeValiditySeconds(probeLatency)`, `DefaultAuthorizeWindowSeconds`, `HostLoadPerArtifactSeconds`, and `ComputeCascadeTimeoutBudget` in `internal/shipmentclose/workflow.go`;
     - Re-extend the authorization validity window after supervisor acknowledgement (`ack.json`) (`EB8888A2`);
     - Emit `never_started` (`--poll` exit 2 with `phase_written: "pre_close"` and failure `"the supervised run ended: never_started"`) and roll the evidence record back from `invoking` to `pre_close` when the authorization validity window expires before child spawn (`A06AEEE1`);
     - Cross-check `invoking.argv_sha256` and `tool.binary_sha256` (including pre-spawn binary re-hash), require canonical `cwd == workspace` and bounded `timeout_seconds` / `stream_cap_bytes` / `quiescence_grace_seconds`, and redact `--message` / HMAC-bind `argv_sha256` with the per-run `nonce` (`EB8888A2`).
4. **`883C5ABE` (`medium` / `bug`)**:
   - Check the pre-invocation disposition plan (`delibPlan.HasCorruptOrAmbiguous()`) for corrupt or dual-homed linked deliberations before invoking the cascade in `RunClassifyOnly` and `RunCascadeClose` (forcing `safe_close` with exit 3 or halting on revalidation drift with exit 4 before mutation, instead of letting the cascade mutate the backlog and fail post-mutation with `POSTCONDITION_DELIBERATION_UNARCHIVED`);
   - Surface `os.Stat` / `os.Remove` errors in `ApplyLinkedDeliberationDispositions` (`internal/gates/shipment_closure.go`) with `DeliberationActionApplyFailed` (rolling back `destPath` if `os.Remove(srcPath)` fails) and preserve `Outcome`, `ReasonCode`, and `LinkSources` on applied entries;
   - Compare the shipment record's own pre/post SHA-256 digest (`PreShipmentSHA256` vs `PostShipmentSHA256`) in `deriveMutationState` (`internal/shipmentclose/workflow.go` and `internal/gates/cascade_evidence.go`) so an in-place edit of `.backlogit/queue/{shipment_id}.md` is classified `"indeterminate"` rather than `"none"`;
   - Truncate `stderrSnippet` in `BuildCascadeEvidenceBundle` (`internal/gates/cascade_evidence.go`) on a valid UTF-8 rune boundary (`utf8.RuneStart` / `utf8.ValidString`).
5. **Skill & Manifest Alignment (`A06AEEE1`, `EB8888A2`)**:
   - Update `templates/skills/shipment-reconcile/SKILL.md.tmpl` and `.github/skills/shipment-reconcile/SKILL.md` to remove the `226-S` contract/helper-only qualifications on `never_started` and `ResolveAuthorizeValiditySeconds` / `ComputeCascadeTimeoutBudget`, document that `--confirm-owner-dead` and `--confirm-engine-stopped` are strictly operator-only flags, and update `.gsd/harness-manifest.yaml` checksums.

## Requirements & Traceability Matrix

| Requirement ID | Source Stash | Description | Target Unit(s) |
|---|---|---|---|
| **R1** | `48FCA1E1`, `45BC65BD` (part 2) | Split POSIX/Windows liveness into `liveness_unix.go` (`proc.Signal(syscall.Signal(0))`, treating `nil` and `syscall.EPERM` as alive) and `liveness_windows.go`, fix `EvaluateQuiescence` (`procDead := liveness.ProvablyDead`), and add live-child and cross-host quiescence regression tests | Unit 1 (`223.001-T`) |
| **R2** | `F1AEC34D` | Define shared pure functions `EvaluateRecoveryAvailability` and `DeriveCloseExitCode` plus shared constants (`KillWaitDuration`, journal outcomes, regexes) in `internal/shipmentclose/primitives.go` with table-driven parity tests, and wire them across `RunClassifyOnly`, `RunCascadeClose`, `PollCascadeClose`, and `RecoverCascadeClose` | Unit 1 (`223.001-T`), Unit 2 (`223.002-T`) |
| **R3** | `45BC65BD` (part 1) | Eliminate fabricated verdict defaults (`"pass"`, `"VERIFIED"`, `"CASCADE"`, `"cascade"`, `"post_close"`) in `PollCascadeClose`; read fields from the journal and/or evidence record and return `nil` (or `"invoking"` / `"pre_close"` for `phase_written`) when unobserved | Unit 2 (`223.002-T`) |
| **R4** | `C980195A` | Fail closed (`ExitLocked = 7`) in `RunClassifyOnly` when `ObservePairLock` returns `locked == true` even if `lock == nil`; acquire `AcquirePairLock` *before* reading/validating evidence in `RunClassifyOnly` and `RunCascadeClose`; set `cmd.WaitDelay` and terminate child process group/tree on timeout in `executeShipSubprocessDefault` | Unit 1 (`223.001-T`), Unit 2 (`223.002-T`) |
| **R5** | `A06AEEE1`, `EB8888A2` | Implement production detached-supervisor launch (`--detach` returning exit `9` / `ExitRunning` after `ack.json` without blocking on `backlogit shipment ship`), CLI background supervisor entry point (`--supervisor-run <run_id>` / `--shim` in `internal/cli/cli.go`), bounded two-way parent-to-child pair-lock handoff barrier with startup failure cleanup (`HandOffTo` / `AttachPairLock` polling while `OwnerPID == parentPID`, `DefaultSupervisorAckTimeout` + `ReclaimAndRelease` + rollback to `pre_close`/`never_started` on startup failure), supervisor handshake (`authorize.json`, `ack.json` validity re-extension, `exit.json`), `never_started` emission (`--poll` exit 2 with `phase_written: "pre_close"`), helper wiring (`ResolveAuthorizeValiditySeconds`, `DefaultAuthorizeWindowSeconds`, `HostLoadPerArtifactSeconds`, `ComputeCascadeTimeoutBudget`), pre-spawn binary/argv/bounds verification, and `--message` redaction / nonce-bound `argv_sha256` | Unit 3 (`223.003-T`) |
| **R6** | `883C5ABE` | Force `safe_close` (exit 3) or halt on drift (exit 4) before cascade invocation when `delibPlan.HasCorruptOrAmbiguous()` is true; surface `os.Stat`/`os.Remove` errors with `DeliberationActionApplyFailed` and preserve `Outcome`/`ReasonCode`/`LinkSources` in `ApplyLinkedDeliberationDispositions`; compare shipment pre/post SHA-256 digest in `deriveMutationState`; truncate `stderrSnippet` on a valid UTF-8 rune boundary | Unit 4 (`223.004-T`) |
| **R7** | `A06AEEE1`, `EB8888A2` | Update `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.github/skills/shipment-reconcile/SKILL.md`, and `.gsd/harness-manifest.yaml` checksums for wired supervisor handshake/helpers and operator-only `--confirm-owner-dead` / `--confirm-engine-stopped` flags | Unit 5 (`223.005-T`) |

## Implementation Units

### Unit 1 (`223.001-T`): Platform-Split POSIX `IsProcessAlive` (`syscall.Signal(0)`), Cross-Host `EvaluateQuiescence`, and Shared Pure Recovery/Exit-Code Helpers

* **Source Stash IDs**: `48FCA1E1` (`high` / `bug`), `45BC65BD` (`medium` / `bug`, part 2), `F1AEC34D` (`medium` / `task`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files / Target Files**:
  * `internal/shipmentclose/primitives.go`
  * `internal/shipmentclose/liveness_unix.go` (new)
  * `internal/shipmentclose/liveness_windows.go` (new)
  * `internal/shipmentclose/primitives_test.go` (new)
  * `internal/shipmentclose/shipmentclose_test.go`
* **Changes Required**:
  1. **`internal/shipmentclose/liveness_unix.go` (`//go:build !windows`)**:
     - Implement `isProcessAlivePlatform(pid int) bool`:
       - Call `proc, err := os.FindProcess(pid)`; if `err != nil`, return `false`.
       - Call `err = proc.Signal(syscall.Signal(0))`; return `err == nil || errors.Is(err, syscall.EPERM)`.
     - Implement `configureSubprocessGroup(cmd *exec.Cmd)`:
       - Set `cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}`.
       - Set `cmd.Cancel = func() error { if cmd.Process == nil { return nil }; if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) { return cmd.Process.Kill() }; return nil }`.
  2. **`internal/shipmentclose/liveness_windows.go` (`//go:build windows`)**:
     - Implement `isProcessAlivePlatform(pid int) bool`:
       - Run `tasklist /FI "PID eq <pid>" /NH /FO CSV` with a 5-second timeout (preferring `filepath.Join(os.Getenv("SystemRoot"), "System32", "tasklist.exe")` when present on disk, falling back to `"tasklist"`), and return `strings.Contains(out.String(), fmt.Sprintf("%q", strconv.Itoa(pid)))`.
     - Implement `configureSubprocessGroup(cmd *exec.Cmd)`:
       - Set `cmd.Cancel = func() error { if cmd.Process == nil { return nil }; tk := "taskkill"; if sr := os.Getenv("SystemRoot"); sr != "" { if p := filepath.Join(sr, "System32", "taskkill.exe"); fileExists(p) { tk = p } }; _ = exec.Command(tk, "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run(); return cmd.Process.Kill() }`.
  3. **`internal/shipmentclose/primitives.go`**:
     - Update `IsProcessAlive(pid int) bool` to delegate to `isProcessAlivePlatform(pid)` after `if pid <= 0 { return false }` and `if pid == os.Getpid() { return true }`.
     - Update `EvaluateQuiescence` so `procDead := liveness.ProvablyDead` (removing `|| !liveness.Alive`). When `!procDead`, append `fmt.Sprintf("Process PID %d is not provably dead (%s).", liveness.PID, liveness.Reason)` to `reasons`.
     - Add shared constants (`KillWaitDuration = 5 * time.Second`, `OutcomeCompleted = "completed"`, `OutcomeInvocationFailed = "invocation_failed"`, `OutcomePostconditionFailed = "postcondition_failed"`, `OutcomePostWriteFailed = "post_write_failed"`, `OutcomeNeverStarted = "never_started"`, `SHA40Regex`, `RunIDRegex`) and shared pure functions (`F1AEC34D`):
       - `EvaluateRecoveryAvailability(recordPhase string, lockObserved bool, lock *PairLock, ownerLiveness LivenessReport, wrapperAlive *bool) (recoveryAvailable bool, reasonCode string)`:
         - If `recordPhase != "invoking"`, returns `(false, "phase_not_invoking")`.
         - If `wrapperAlive != nil && *wrapperAlive`, returns `(false, "wrapper_alive")`.
         - If `lockObserved && lock == nil`, returns `(true, "lock_torn_or_unreadable")` (or requires `--confirm-owner-dead` during `--recover`, while signaling to `--poll` / `RunCascadeClose` that recovery is the next inspection path).
         - If `lockObserved && lock != nil && ownerLiveness.Alive`, returns `(false, "lock_owner_alive")`.
         - Returns `(true, "orphaned_invoking")`.
       - `DeriveCloseExitCode(phase string, timedOut bool, childExitCode *int, postconditionVerdict string, postWriteFailed bool, neverStarted bool) (exitCode int, outcome string)`:
         - Pure deterministic mapping covering `neverStarted` (`ExitInput = 2`, `OutcomeNeverStarted`), `postWriteFailed` (`ExitPostWriteFailed = 8`, `OutcomePostWriteFailed`), `timedOut` (`ExitInvocationIndeterminate = 6`, `OutcomeInvocationFailed`), `childExitCode != nil && *childExitCode != 0` (`ExitInvocationIndeterminate = 6`, `OutcomeInvocationFailed`), `postconditionVerdict == "pass"` (`ExitOK = 0`, `OutcomeCompleted`), and default/fail (`ExitPostconditionFailed = 5`, `OutcomePostconditionFailed`).
  4. **`internal/shipmentclose/primitives_test.go` & `internal/shipmentclose/shipmentclose_test.go`**:
     - Add `TestIsProcessAliveLiveChildAndDeadProcess` (spawning a long-lived child process via `exec.Command(os.Args[0], "-test.run=^$")` or platform sleep, asserting `IsProcessAlive(childPID) == true` while running and `IsProcessAlive(childPID) == false` after kill + `Wait()`).
     - Add `TestEvaluateQuiescenceCrossHostOwnerNotDead` (verifying `LivenessReport{PID: 4242, Host: "remote-host", Alive: false, ProvablyDead: false}` yields `ProcessDead: false` and `Quiescent: false`).
     - Add table-driven parity tests `TestEvaluateRecoveryAvailabilityParity` and `TestDeriveCloseExitCodeParity`.
* **Verification**:
  * `go test -v ./internal/shipmentclose -run "TestIsProcessAlive|TestEvaluateQuiescence|TestEvaluateRecoveryAvailability|TestDeriveCloseExitCode"`

### Unit 2 (`223.002-T`): Anti-Fabrication `PollCascadeClose`, Pair-Lock Acquisition Ordering, Torn-Lock Fail-Closed Refusal, and Subprocess `WaitDelay`/Tree Termination

* **Source Stash IDs**: `45BC65BD` (`medium` / `bug`, part 1), `C980195A` (`medium` / `bug`), `F1AEC34D` (`medium` / `task`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `223.001-T` (`blocks`)
* **Files / Target Files**:
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/journal_persist.go`
  * `internal/shipmentclose/workflow_test.go` (new)
  * `internal/shipmentclose/shipmentclose_test.go`
  * `internal/shipmentclose/cascade_close_hardening_test.go`
* **Changes Required**:
  1. **`internal/shipmentclose/journal_persist.go`**:
     - Add `PhaseWritten string` (`json:"phase_written,omitempty"`) to `CloseJournal`.
  2. **`internal/shipmentclose/workflow.go` (`C980195A` — Lock-First Concurrency & Torn-Lock Refusal)**:
     - In `RunClassifyOnly`:
       - Check `lockObs, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)`. If `locked` is `true`:
         - When `lockObs != nil`, return `ExitLocked (7)` with `fmt.Sprintf("pair lock is already held by PID %d", lockObs.OwnerPID)`.
         - When `lockObs == nil` (torn, unreadable, or symlinked lock file), fail closed with `ExitLocked (7)` and message `"pair lock exists but is unreadable, torn, or a symlink"`!
       - Acquire the pair lock *before* reading or validating `evPath`: `runID := NewRunID()`, `lockMode := "classify_only"` (or `"replace_pre_close"` when `replacePreClose` is true), `pairLock, lockErr := AcquirePairLock(workspaceRoot, shipmentID, featureID, runID, lockMode)`, with `defer pairLock.Release()`.
       - When reading `evPath` under the lock, use `EvaluateRecoveryAvailability` (`F1AEC34D`) when `existing["phase"] == "invoking"` (`RecoveryAvailable: boolPtr(true)`).
     - In `RunCascadeClose`:
       - Acquire the pair lock (`AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, runID, mode)`) immediately after CLI option validation and *before* reading/validating the existing `evPath` evidence record (`C980195A` item 2).
       - If `AcquirePairLock` returns `ExitLocked`, inspect `evPath` and `ObservePairLock` read-only via `inspectLockedPairRecoveryAvailable(opts.Workspace, opts.ShipmentID, opts.FeatureID, evPath)` (using `EvaluateRecoveryAvailability`) so `RecoveryAvailable` is accurately populated on lock refusal.
       - Once the lock is held, read and validate `evPath` (`priorRecord`): if `existing["phase"] == "invoking"` or `"post_close"`, use `EvaluateRecoveryAvailability` (`recAvail, _ := EvaluateRecoveryAvailability(phaseStr, false, nil, LivenessReport{}, nil)`) and return `ExitLocked (7)`.
     - In `executeShipSubprocessDefault` (`C980195A` item 3):
       - Call `configureSubprocessGroup(cmd)` and set `cmd.WaitDelay = KillWaitDuration` (`5 * time.Second`).
     - In `RunCascadeClose` finalization (`F1AEC34D`):
       - Use `DeriveCloseExitCode("post_close", timedOut, &rc, postVerdict, false, false)` to compute `(finalExit, jOutcome)`.
       - On `WriteEvidenceRecord` failure (`ExitPostWriteFailed = 8`), set `journal.PhaseWritten = "invoking"`, `journal.ClassifierVerdict = "CASCADE"`, `journal.EngineVerdict = engineVerdict`, `journal.SelectedClosePath = "cascade"`, `journal.PostconditionVerdict = ""` (unwritten to evidence!).
       - On `WriteEvidenceRecord` success, set `journal.PhaseWritten = "post_close"`.
  3. **`internal/shipmentclose/workflow.go` (`45BC65BD` — Anti-Fabrication `PollCascadeClose`)**:
     - Add helper `loadEvidenceRecordMap(evPath string) map[string]any` that safely reads and unmarshals `evPath` (returning `nil` if missing/unreadable/non-regular/symlink).
     - In `PollCascadeClose`:
       - Never pass `"CASCADE"`, `"VERIFIED"`, `"cascade"`, `"pass"`, or `"post_close"` as fallback defaults!
       - When `LoadJournal(jDir)` fails and `rec := loadEvidenceRecordMap(evPath)` is used:
         - For `rec["phase"] == "post_close"`: extract `pc, _ := rec["post_close"].(map[string]any)`, `verdictPtr := recordString(pc, "postcondition_verdict")`, `verdictStr := ""` (if `verdictPtr != nil { verdictStr = *verdictPtr }`), `ec, _ := DeriveCloseExitCode("post_close", false, nil, verdictStr, false, false)`, and return `PhaseWritten: strPtr("post_close")`, `ClassifierVerdict: recordString(rec, "classifier_verdict")`, `EngineVerdict: recordString(rec, "engine_verdict")`, `SelectedClosePath: recordString(rec, "selected_close_path")`, `PostconditionVerdict: verdictPtr`.
         - For `rec["phase"] == "invoking"`: check `ObservePairLock` + `CheckRecordedProcessLiveness` + `EvaluateRecoveryAvailability`; return `ClassifierVerdict: recordString(rec, "classifier_verdict")`, `EngineVerdict: recordString(rec, "engine_verdict")`, `SelectedClosePath: recordString(rec, "selected_close_path")`, `PostconditionVerdict: nil`, `PhaseWritten: strPtr("invoking")`.
       - When `LoadJournal(jDir)` succeeds:
         - Also load `rec := loadEvidenceRecordMap(evPath)` as fallback source for fields recorded in `evPath`.
         - Resolve `classifier := firstNonEmptyPtr(j.ClassifierVerdict, recordStringVal(rec, "classifier_verdict"))`, `engine := firstNonEmptyPtr(j.EngineVerdict, recordStringVal(rec, "engine_verdict"))`, `selected := firstNonEmptyPtr(j.SelectedClosePath, recordStringVal(rec, "selected_close_path"))`, `postVerdict := firstNonEmptyPtr(j.PostconditionVerdict, postCloseVerdictVal(rec))`, and `phaseWritten := resolvePollPhaseWritten(j, rec)` (returning `"pre_close"` when `j.State == "never_started"`, `"invoking"` when `j.Outcome == OutcomePostWriteFailed` or `rec["phase"] == "invoking"`, `j.PhaseWritten` when non-empty, `recordStringVal(rec, "phase")` when non-empty, or `nil` when unobserved!).
  4. **`internal/shipmentclose/workflow_test.go`, `internal/shipmentclose/shipmentclose_test.go`, & `internal/shipmentclose/cascade_close_hardening_test.go`**:
     - Add `TestRunClassifyOnlyFailsClosedOnTornOrSymlinkLock` (`C980195A` item 1).
     - Add `TestRunCascadeCloseAndClassifyOnlyAcquireLockBeforeEvidenceRead` (`C980195A` item 2).
     - Add `TestExecuteShipSubprocessKillsChildHoldingPipesOnTimeout` (`C980195A` item 3).
     - Add `TestPollCascadeCloseNeverFabricatesUnobservedVerdictsOrPhase` (`45BC65BD` part 1, including `post_write_failed` where only `invoking` exists on disk, missing verdicts in journal, and active/dead wrapper states).
* **Verification**:
  * `go test -v ./internal/shipmentclose -run "TestRunClassifyOnly|TestRunCascadeClose|TestExecuteShipSubprocess|TestPollCascadeClose"`

### Unit 3 (`223.003-T`): Production Detached-Supervisor Launch, Bounded Two-Way Lock Handoff Barrier with Startup Failure Cleanup, Supervisor Authorization Handshake (`authorize.json`/`ack.json`/`exit.json`), `never_started` Emission, and Trust Hardening

* **Source Stash IDs**: `A06AEEE1` (`medium` / `feature`), `EB8888A2` (`medium` / `task`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `223.001-T`, `223.002-T` (`blocks`)
* **Files / Target Files**:
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/journal_persist.go`
  * `internal/shipmentclose/primitives.go`
  * `internal/shipmentclose/workflow_test.go`
  * `internal/shipmentclose/cascade_close_hardening_test.go`
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
* **Changes Required**:
  1. **`internal/shipmentclose/primitives.go` & `internal/shipmentclose/journal_persist.go`**:
     - Define `ExitRunning = ExitStarted` (`9`) in `internal/shipmentclose/primitives.go`.
     - Add `"never_started": true` to `ValidJournalStates` and `TerminalJournalStates`.
     - Define `DefaultLockHandoffTimeout = 5 * time.Second`, `LockHandoffPollInterval = 10 * time.Millisecond`, and `DefaultSupervisorAckTimeout = 5 * time.Second` (injectable for tests).
     - Add `handedOff bool` to `PairLock` and implement `HandOffTo(newOwnerPID int) error`, `ReclaimAndRelease() error`, and `AttachPairLock(workspaceRoot, shipmentID, featureID, runID string, parentPID int, supervisorPID int) (*PairLock, error)` in `internal/shipmentclose/journal_persist.go`:
       - `lock.HandOffTo(supervisorPID)` updates `lock.OwnerPID = supervisorPID`, atomically rewrites the lock file on disk so `ObservePairLock` sees `OwnerPID == supervisorPID`, and sets `lock.handedOff = true` so the foreground `--detach` caller's `defer lock.Release()` is a no-op and does NOT release the pair lock once the live background supervisor takes ownership.
       - `lock.ReclaimAndRelease()` re-arms `lock.handedOff = false` and removes the lock file on disk when the parent cleans up a failed detached supervisor startup (where the child exited before writing `ack.json` or the startup-ack barrier expired without `ack.json`).
       - **Child-side bounded handoff barrier (`AttachPairLock`)**: Because the OS can schedule the spawned supervisor child before the parent finishes `lock.HandOffTo(supervisorPID)`, `AttachPairLock` (governed by `DefaultLockHandoffTimeout = 5 * time.Second` and `LockHandoffPollInterval = 10 * time.Millisecond`, injectable for tests) polls the pair lock file while `lock.RunID == runID` and `lock.OwnerPID == parentPID` (recorded in `authorize.json` as `ParentPID`) until `lock.OwnerPID == supervisorPID` is observed on disk (or fails closed if the barrier timeout expires, `RunID` mismatches, or the lock disappears). Once `lock.OwnerPID == supervisorPID` is observed, `AttachPairLock` returns a `*PairLock` whose `defer supLock.Release()` removes the lock file only when the background supervisor finishes finalizing `post_close` (or rolls back to `pre_close` on `never_started`).
     - Implement `RedactArgv(argv []string) []string` (replacing the argument value immediately following `"--message"` with `"[REDACTED_MESSAGE]"` and applying `Redact` to all elements) and `ComputeBoundArgvSHA256(argv []string, nonce string) string` (computing HMAC-SHA256 / domain-separated SHA-256 over `RedactArgv(argv)` and `nonce`, and updating `ArgvSHA256(argv)` to hash `RedactArgv(argv)` so the unredacted `--message` is never hashed raw in committed evidence records, per `EB8888A2`).
     - Define `AuthorizeRecord` (`authorize.json`, including `ParentPID int` `json:"parent_pid"`), `AckRecord` (`ack.json`), and `ExitRecord` (`exit.json`), with helpers:
       - `WriteAuthorizeRecord(jDir string, auth AuthorizeRecord) error` and `LoadAuthorizeRecord(jDir string) (*AuthorizeRecord, error)`
       - `AcknowledgeAndExtendAuthorize(jDir string, auth *AuthorizeRecord, now time.Time, windowSeconds int) (*AckRecord, error)`: verifies `!now.After(expiresAt)`, writes `ack.json` (`run_id`, `nonce`, `acknowledged_at_utc`, `extended_expires_at_utc`), and extends `auth.ExpiresAtUTC` by `windowSeconds` (`DefaultAuthorizeWindowSeconds = 180`) in `authorize.json` (`EB8888A2`).
       - `WriteExitRecord(jDir string, state string, exitCode int, phaseWritten string, failures []string) error`.
  2. **`internal/shipmentclose/workflow.go` & `internal/cli/cli.go`**:
     - Update `probeEngineSemantics(binaryPath string)` to return `(gates.EngineSemanticsDecision, time.Duration, error)` passing through the measured `latency` from `gates.ProbeBacklogitVersionFunc`.
     - In `buildPreClose` (called by `RunClassifyOnly` and `RunCascadeClose`), consume `ResolveAuthorizeValiditySeconds(probeLatency)`, `DefaultAuthorizeWindowSeconds`, `HostLoadPerArtifactSeconds`, and `ComputeCascadeTimeoutBudget(len(preClass.ManifestItemIDs)+1, probeLatency >= 2*time.Second)` (`A06AEEE1`), recording `authorize_validity_seconds`, `authorize_window_seconds`, and `recommended_timeout_budget` in `pre_close`.
     - Add injectable clock/hook/spawner seams `SupervisorNowFunc = func() time.Time { return time.Now().UTC() }`, `SupervisorPreAckDelayFunc func()`, `SupervisorPreSpawnDelayFunc func()`, `SupervisorBeforeHandOffHook func()`, and `DetachSupervisorSpawner = spawnDetachedSupervisorDefault` (plus `ShipSubprocessRunner` / `ExecuteShipSubprocessFunc`) for deterministic unit and end-to-end testing.
     - In `RunCascadeClose`:
       - Record `"tool": map[string]any{"binary_path": opts.Resolved.Path, "binary_sha256": opts.Resolved.SHA256}`, `"argv_sha256": journal.ArgvSHA256`, and `"argv_match": true` on `invokingRecord` (without leaking raw `owner_host`/`owner_pid` into the committed evidence record, per `EB8888A2`).
       - Write `authorize.json` in `jDir` with `ParentPID: os.Getpid()`, `ValiditySeconds: ResolveAuthorizeValiditySeconds(probeLatency)`, `WindowSeconds: DefaultAuthorizeWindowSeconds`, `RecommendedTimeoutBudget: ComputeCascadeTimeoutBudget(...)`, `TimeoutSeconds: timeout`, `StreamCapBytes: StreamCapBytes`, `QuiescenceGraceSeconds: QuiescenceGraceSeconds`, `Workspace: opts.Workspace`, `BinaryPath: opts.Resolved.Path`, `BinarySHA256: opts.Resolved.SHA256`, and `ArgvSHA256: journal.ArgvSHA256`.
       - **When `opts.Detach` is `true` (and not running inside the detached supervisor child itself)**:
         1. Spawn the detached background supervisor process via `DetachSupervisorSpawner(opts.Workspace, opts.ShipmentID, opts.FeatureID, journal.RunID)` — defaulting to launching `os.Executable()` with `shipment cascade-close --supervisor-run <run_id> --workspace <workspace> --shipment <shipment_id> --feature <feature_id>` in a detached process group (`configureSubprocessGroup(cmd)` / `cmd.Start()`, recording `supervisorPID := cmd.Process.Pid`).
         2. Invoke `if SupervisorBeforeHandOffHook != nil { SupervisorBeforeHandOffHook() }` (allowing tests to force the child into `AttachPairLock` before `HandOffTo` runs), then hand off pair-lock ownership to `supervisorPID` via `lock.HandOffTo(supervisorPID)` and update `journal.WrapperPID = supervisorPID` in `meta.json`.
         3. **Parent-side startup-ack barrier and startup failure cleanup**: Wait up to a bounded startup-ack barrier (`DefaultSupervisorAckTimeout = 5 * time.Second`, injectable for tests) for `ack.json` (which proves the child completed `AttachPairLock`, passed `ValidateSupervisorPreSpawn`, and took ownership) while also checking `IsProcessAlive(supervisorPID)` and `exit.json`:
            - Once `ack.json` is observed on disk, return `CascadeCloseOutcome{ExitCode: ExitRunning, Message: "detached cascade-close supervisor started (status: running)", EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir), PhaseWritten: strPtr("invoking"), ClassifierVerdict: strPtr("CASCADE"), EngineVerdict: strPtr(engineVerdict), SelectedClosePath: strPtr("cascade")}` (`ExitRunning = 9`) without blocking on the slow `backlogit shipment ship` child.
            - If `exit.json` already recorded `never_started`, or if the child exits before writing `ack.json` (`!IsProcessAlive(supervisorPID)` without `ack.json`), or if `DefaultSupervisorAckTimeout` expires without `ack.json` (startup failure), perform **startup failure cleanup**: terminate the child if still alive, reclaim and release the pair lock (`lock.ReclaimAndRelease()`), roll the evidence record on disk back from `invoking` to `pre_close`, record `journal.State = "never_started"`, `journal.Outcome = OutcomeNeverStarted`, `journal.PhaseWritten = "pre_close"`, write `exit.json` and `meta.json`, and return `ExitInput (2)` (`PhaseWritten: strPtr("pre_close")`, `RecoveryAvailable: boolPtr(false)`, `Failures: []string{"the supervised run ended: never_started"}`) instead of returning `ExitRunning (9)` with a dead worker and stranded `invoking` evidence.
       - **Detached Supervisor Process (`RunDetachedSupervisor` in `internal/shipmentclose/workflow.go` and `--supervisor-run <run_id>` / `--shim` in `internal/cli/cli.go` `runShipmentCascadeClose`)**:
         1. In `internal/cli/cli.go` (`runShipmentCascadeClose`), accept `--supervisor-run <run_id>` (and `--shim` alias) with `--workspace`, `--shipment`, and `--feature`, dispatching to `shipmentclose.RunDetachedSupervisor(workspace, shipmentID, featureID, runID)` and returning its exit code.
         2. `RunDetachedSupervisor` loads `meta.json` (`CloseJournal`), `authorize.json` (`AuthorizeRecord`), and `evPath` (`invoking` record), then attaches to the handed-off pair lock via `supLock, err := AttachPairLock(workspaceRoot, shipmentID, featureID, runID, auth.ParentPID, os.Getpid())` (which polls while `lock.RunID == runID` and `lock.OwnerPID == auth.ParentPID` until `lock.OwnerPID == os.Getpid()` is observed on disk, or fails closed if `DefaultLockHandoffTimeout` expires, `RunID` mismatches, or the lock disappears) with `defer supLock.Release()`, and executes the supervisor handshake and child invocation (`executeSupervisedClose`):
            - Check pre-ack expiry (`SupervisorNowFunc().After(issuedExpiresAt)`): if expired before supervisor acknowledgement, emit `never_started`!
            - Run `ValidateSupervisorPreSpawn` (`EB8888A2`):
              * Cross-check `auth.ArgvSHA256 == journal.ArgvSHA256` and `invokingRecord["argv_sha256"] == journal.ArgvSHA256`.
              * Re-hash `opts.Resolved.Path` (`VerifyBinarySHA256(opts.Resolved.Path, opts.Resolved.SHA256)`) when `opts.Resolved.Path` is a file on disk (or via `VerifyBinarySHA256Func` seam so hermetic unit tests using `"backlogit"` stub binary path continue to pass while tampered binaries fail closed!).
              * Verify canonical `cwd == workspace` and bounds: `30 <= auth.TimeoutSeconds <= 3600`, `4096 <= auth.StreamCapBytes <= 16*1024*1024`, `1 <= auth.QuiescenceGraceSeconds <= 60`.
            - Only *after* `AttachPairLock` observes `lock.OwnerPID == supervisorPID` and `ValidateSupervisorPreSpawn` passes, acknowledge startup and re-extend `authorize.json` validity window via `AcknowledgeAndExtendAuthorize(jDir, &auth, SupervisorNowFunc(), DefaultAuthorizeWindowSeconds)` (`EB8888A2`), writing `ack.json`, and check post-extension pre-spawn expiry (`SupervisorNowFunc().After(extendedExpiresAt)` after `SupervisorPreSpawnDelayFunc`).
            - On `never_started` (`A06AEEE1`):
              * Roll the evidence record on disk back from `invoking` to `pre_close` (preserving `run_id`, `pre_close`, and `captured_at`).
              * Set `journal.State = "never_started"`, `journal.Outcome = OutcomeNeverStarted`, `journal.PhaseWritten = "pre_close"`, `ec := ExitInput (2)`, `journal.ExitCode = &ec`, `journal.Failures = []string{"the supervised run ended: never_started"}`, save `meta.json` and `exit.json`, and release the pair lock.
              * Return `CascadeCloseOutcome{ExitCode: ExitInput, Message: "the supervised run ended: never_started", EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir), PhaseWritten: strPtr("pre_close"), ClassifierVerdict: strPtr("CASCADE"), EngineVerdict: strPtr(engineVerdict), SelectedClosePath: strPtr("cascade"), RecoveryAvailable: boolPtr(false), Failures: []string{"the supervised run ended: never_started"}}`.
            - Otherwise, set `journal.State = "spawned"`, execute the `backlogit shipment ship` child via `ExecuteShipSubprocessFunc`, write `stdout.raw`/`stderr.raw`, build the `CascadeEvidenceBundle`, write `exit.json`, the finalized `post_close` evidence record (`evPath`), and terminal `meta.json`, and release the pair lock via `defer supLock.Release()`.
       - When `opts.Detach` is `false` (attached mode), `RunCascadeClose` runs the same `executeSupervisedClose` handshake and child execution in-process while holding `lock`.
     - In `PollCascadeClose`:
       - When `j.State == "never_started"` or `j.Outcome == OutcomeNeverStarted`, return `ExitCode: ExitInput (2)`, `Message: "the supervised run ended: never_started"`, `PhaseWritten: strPtr("pre_close")`, `PostconditionVerdict: nil`, `OutcomeSource: strPtr("journal_outcome")`, `RecoveryAvailable: boolPtr(false)`, `Failures: []string{"the supervised run ended: never_started"}` (`A06AEEE1`).
  3. **`internal/shipmentclose/workflow_test.go`, `internal/shipmentclose/cascade_close_hardening_test.go`, & `internal/cli/cli_test.go`**:
     - Add `TestDetachSpawnsAsyncSupervisorHoldsLockAndCompletesViaPoll`: end-to-end test proving that a slow close continues asynchronously after `--detach` returns exit `9` (`ExitRunning` / `ExitStarted`), holds the pair lock under the supervisor PID while running (`PollCascadeClose` returns exit `9` while in flight and concurrent `RunCascadeClose` is refused with `ExitLocked = 7`), and completes to exit `0` (`post_close`, `ack.json` + `exit.json` written, lock released) through subsequent `--poll` invocations, while preserving an injectable runner/spawner (`DetachSupervisorSpawner` / `ExecuteShipSubprocessFunc`) for deterministic unit tests.
     - Add `TestDetachChildBeforeHandOffBarrierAndStartupFailureCleanup`:
       * (a) **Child-before-handoff barrier test**: inject a synchronization hook (`SupervisorBeforeHandOffHook`) that forces the spawned supervisor child to enter `AttachPairLock` *before* the parent calls `lock.HandOffTo(supervisorPID)`, verifying that `AttachPairLock` waits across the handoff barrier while `lock.OwnerPID == parentPID` until `HandOffTo` completes, writes `ack.json`, and finishes the run cleanly (`exit 0` via `--poll`).
       * (b) **Startup-failure cleanup test**: simulate a supervisor child that exits before writing `ack.json` (or fails startup before `ack.json`), verifying that the parent never returns `ExitRunning (9)`, reclaims and releases the pair lock (`lock.ReclaimAndRelease()`), rolls `invoking` back to `pre_close` (`state: "never_started"`), and returns `ExitInput (2)`.
     - Add `TestSupervisorHandshakeAckExtendsWindowAndSpawns` (`A06AEEE1`, `EB8888A2`).
     - Add `TestSupervisorNeverStartedRollsBackToPreCloseAndPollReturnsExit2` (`A06AEEE1`).
     - Add `TestSupervisorPreSpawnTrustChecksRejectTamperedBinaryOrArgvOrBounds` (`EB8888A2`).
     - Add `TestArgvSHA256RedactsMessageAndOmitsHostPIDFromCommittedEvidence` (`EB8888A2`).
     - Add CLI test coverage in `internal/cli/cli_test.go` for `gsd shipment cascade-close --detach` / `--supervisor-run` / `--poll`.
* **Verification**:
  * `go test -v ./internal/shipmentclose -run "TestDetach|TestSupervisor|TestArgvSHA256"`
  * `go test -v ./internal/cli -run "TestCascadeClose"`

### Unit 4 (`223.004-T`): INV-12 Corrupt/Dual-Homed Pre-Invocation Gate, `ApplyLinkedDeliberationDispositions` Error Surfacing, `deriveMutationState` Shipment Digest Check, and UTF-8 Rune-Safe `stderrSnippet`

* **Source Stash IDs**: `883C5ABE` (`medium` / `bug`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `223.002-T`, `223.003-T` (`blocks`)
* **Files / Target Files**:
  * `internal/gates/shipment_closure.go`
  * `internal/gates/cascade_evidence.go`
  * `internal/shipmentclose/workflow.go`
  * `internal/gates/linked_deliberations_test.go`
  * `internal/gates/gates_test.go`
  * `internal/shipmentclose/workflow_test.go`
  * `internal/shipmentclose/cascade_close_hardening_test.go`
* **Changes Required**:
  1. **`internal/gates/shipment_closure.go` (`883C5ABE` items 1 & 2)**:
     - Add `HasCorruptOrAmbiguous() (bool, []string)` to `DispositionPlanResult`:
       - Inspect `r.Entries`: for any entry where `e.Action == "corrupt"` or `e.Location == "corrupt"` or `e.Outcome == LinkedOutcomeRetainedAmbiguous`, collect `e.DeliberationID`. Return `len(ids) > 0, ids`.
     - In `ApplyLinkedDeliberationDispositions` (`internal/gates/shipment_closure.go`):
       - Define helper `recordApplyFailed := func(entry DeliberationDispositionEntry, reason string) DeliberationDispositionEntry` returning a copy of `entry` with `Action: DeliberationActionApplyFailed`, `Outcome: LinkedOutcomeRetainedReadError`, `ReasonCode: "apply_failed"`, `LinkSources: entry.LinkSources`, `LinkedViaItems: entry.LinkedViaItems`, and `Reason: reason`.
       - When `_, err := os.Stat(srcPath); err != nil`, do NOT silently `continue`: append `recordApplyFailed(entry, fmt.Sprintf("cannot stat deliberation source %s: %v", srcPath, err))` to `updatedEntries` and continue.
       - When `ParseMarkdownFrontmatter`, `yaml.Marshal`, `os.WriteFile`, or `os.Rename` fails on an entry, append `recordApplyFailed(entry, err.Error())` to `updatedEntries`.
       - When `srcPath != destPath`, check `if rmErr := os.Remove(srcPath); rmErr != nil`: roll back `destPath` (`_ = os.Remove(destPath)`) so a dual-homed copy is not left in both `queue/` and `archive/`, and append `recordApplyFailed(entry, fmt.Sprintf("failed to remove queue source %s after archive write: %v", srcPath, rmErr))` to `updatedEntries`!
       - On a successful apply (`"applied_" + entry.Action`), preserve `LinkSources: entry.LinkSources`, `Outcome: entry.Outcome` (defaulting to `LinkedOutcomeArchived` if empty), and `ReasonCode: entry.ReasonCode` (defaulting to `"archived"` if empty).
  2. **`internal/gates/cascade_evidence.go` (`883C5ABE` items 3 & 4)**:
     - Add `PreShipmentSHA256 string` to `BuildCascadeEvidenceOptions` and `PreShipmentSHA256 string` (`json:"pre_shipment_sha256,omitempty"`) + `PostShipmentSHA256 string` (`json:"post_shipment_sha256,omitempty"`) to `CascadeEvidenceBundle` (and `ToMap()`).
     - In `BuildCascadeEvidenceBundle`, compute `postShipSHA := hashRegularFile(postShipPath)` (using the `postLoc, postShipPath, postFM := LocateItemFile(root, opts.ShipmentID)` call) and set `PreShipmentSHA256: opts.PreShipmentSHA256` and `PostShipmentSHA256: postShipSHA`.
     - Replace `if len(stderrSnippet) > MaxStderrSnippetChars { stderrSnippet = stderrSnippet[:MaxStderrSnippetChars] + "...[truncated]" }` with `truncateUTF8Safe(stderrSnippet, MaxStderrSnippetChars)` walking backward with `!utf8.RuneStart` (and ensuring `utf8.ValidString`) before appending `"...[truncated]"`.
  3. **`internal/shipmentclose/workflow.go` (`883C5ABE` items 1 & 3)**:
     - In `RunClassifyOnly` and `RunCascadeClose`:
       - After computing `closeSel := gates.SelectClosePath(...)` and `delibPlan := gates.ComputeLinkedDeliberationDisposition(...)`, check `if hasCorrupt, corruptIDs := delibPlan.HasCorruptOrAmbiguous(); hasCorrupt && closeSel.SelectedClosePath == gates.ClosePathCascade`:
         - Override `closeSel.SelectedClosePath = gates.ClosePathSafeClose` and `closeSel.ReasonCode = "LINKED_DELIBERATION_CORRUPT_OR_AMBIGUOUS"` (updating `preClass.Summary` / outcome message to note `fmt.Sprintf("SAFE_CLOSE forced: linked deliberation(s) %v are corrupt or dual-homed", corruptIDs)`).
         - Note that in `RunCascadeClose`, if a prior `pre_close` record selected `cascade` and a linked deliberation subsequently became corrupt/dual-homed before `RunCascadeClose`, `closeSel.SelectedClosePath != gates.ClosePathCascade` triggers `driftOutcome()` (`ExitRevalidationDrift = 4`) before any cascade invocation runs!
     - In `RunCascadeClose`, capture `preShipObs := ObserveShipmentState(storageRoot, opts.ShipmentID, nil)` before spawning `backlogit shipment ship` and pass `PreShipmentSHA256: preShipObs.ShipmentSHA256` into `gates.BuildCascadeEvidenceBundle`.
     - In `deriveMutationState`, check `if bundle.PreShipmentSHA256 == "" || bundle.PostShipmentSHA256 != bundle.PreShipmentSHA256 { return "indeterminate" }` so any in-place modification to the shipment file in `queue/` yields `"indeterminate"` rather than `"none"`.
  4. **`internal/gates/linked_deliberations_test.go`, `internal/gates/gates_test.go`, & `internal/shipmentclose/workflow_test.go`**:
     - Add `TestCorruptOrDualHomedLinkedDeliberationForcesSafeClosePreMutation` (`883C5ABE` item 1).
     - Add `TestApplyLinkedDeliberationDispositionsSurfacesStatAndRemoveErrorsAndPreservesFields` (`883C5ABE` item 2).
     - Add `TestDeriveMutationStateDetectsInPlaceShipmentEdit` (`883C5ABE` item 3).
     - Add `TestBuildCascadeEvidenceBundleTruncatesStderrOnUTF8RuneBoundary` (`883C5ABE` item 4).
* **Verification**:
  * `go test -v ./internal/gates -run "TestCorrupt|TestApplyLinkedDeliberation|TestBuildCascadeEvidenceBundle"`
  * `go test -v ./internal/shipmentclose -run "TestCorrupt|TestDeriveMutationState"`

### Unit 5 (`223.005-T`): Update `shipment-reconcile` Skill Template/Mirror for Wired Supervisor Handshake & Operator-Only Recovery Flags, and Sync `.gsd/harness-manifest.yaml` Checksums

* **Source Stash IDs**: `A06AEEE1` (`medium` / `feature`), `EB8888A2` (`medium` / `task`)
* **Size / Complexity**: `M` / `low` (~1.0 hour)
* **Harness Surface**: `harness-surface:none`
* **Dependencies**: `223.003-T`, `223.004-T` (`blocks`)
* **Files / Target Files**:
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl`
  * `.github/skills/shipment-reconcile/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/skills/shipment-reconcile/SKILL.md.tmpl` & `.github/skills/shipment-reconcile/SKILL.md`**:
     - In the Step 0(c) routing table (`--poll` exit 2 `never_started` row): remove the `226-S` qualification `(the current Go --detach runs the engine in-process and does not emit this state; see deferred entry A06AEEE1)` and state that `gsd shipment cascade-close` writes `authorize.json` / `ack.json` / `exit.json` in `.gsd/gates/cascade-close/{shipment_id}-{feature_id}.journal/` and emits `never_started` (`--poll` exit 2 with `phase_written: pre_close` and failure `the supervised run ended: never_started`) when the authorization validity window expires before child spawn.
     - In the Cascade Close Sub-Procedure **Timeout sizing (192-F)** paragraph: remove `but the current detach path does not yet consume them (deferred entry A06AEEE1), so Ship does not rely on them` and state that `RunClassifyOnly` and `RunCascadeClose` consume `ResolveAuthorizeValiditySeconds(probeLatency)`, `DefaultAuthorizeWindowSeconds` (`180` s), `HostLoadPerArtifactSeconds` (`115` s), and `ComputeCascadeTimeoutBudget(N, hostLoaded)` in `internal/shipmentclose/workflow.go`, recording `authorize_validity_seconds`, `authorize_window_seconds`, and `recommended_timeout_budget` in `pre_close` and re-extending the authorization validity window in `authorize.json` upon supervisor acknowledgement (`ack.json`).
     - In the Step 0(c) recovery routing / `--recover` documentation: explicitly state that `--confirm-owner-dead` and `--confirm-engine-stopped` are **operator-only flags** that agents (`Ship`, `Stage`, `Orchestrator`) MUST NEVER pass autonomously without explicit in-session operator confirmation (`EB8888A2`).
  2. **`.gsd/harness-manifest.yaml`**:
     - Recompute the SHA-256 checksum of `.github/skills/shipment-reconcile/SKILL.md` and update its entry in `.gsd/harness-manifest.yaml` so `gsd verify-workspace --workspace . --json` passes with 0 blockers and 0 warnings.
* **Verification**:
  * `gsd verify-workspace --workspace . --json`
  * `npx markdownlint-cli2 "templates/skills/shipment-reconcile/SKILL.md.tmpl" ".github/skills/shipment-reconcile/SKILL.md"`

## Plan Hardening Analysis (P-006)

### 1. Blast Radius & Cross-Boundary Coupling
* **Runtime CLI / Gate Packages (`internal/shipmentclose/`, `internal/gates/`)**:
  * `IsProcessAlive` and `EvaluateQuiescence` govern lock takeover safety in `RecoverCascadeClose` and running-state detection in `PollCascadeClose`. Fixing `proc.Signal(syscall.Signal(0))` on POSIX and `procDead := liveness.ProvablyDead` in `EvaluateQuiescence` closes a P1 cross-platform correctness bug without changing the CLI flag surface.
  * Acquiring `AcquirePairLock` *before* reading `evPath` in `RunClassifyOnly` and `RunCascadeClose` closes the TOCTOU window between evidence inspection and lock acquisition while preserving the exact exit-code contract (`ExitLocked = 7` on contention, `ExitInput = 2` on plain `--classify-only` when `pre_close` already exists, `ExitSafeCloseSelected = 3` when `safe_close` is selected).
  * Wiring `authorize.json`, `ack.json`, and `exit.json` in `RunCascadeClose` preserves backward compatibility with existing unit tests (`TestMain` in `shipmentclose_test.go` and `cascade_close_hardening_test.go`) because `VerifyBinarySHA256` checks on-disk SHA-256 when `Resolved.Path` is a file path and delegates to `VerifyBinarySHA256Func` when tests pass a virtual binary name (`"backlogit"`).
* **Template & Installed Mirror Parity**:
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl` and `.github/skills/shipment-reconcile/SKILL.md` must remain in strict parity (differing only where `{{VARIABLE}}` placeholders resolve to `.backlogit` / `backlogit_*` / `queued` / `active` / `done` in the installed mirror) and `.gsd/harness-manifest.yaml` must carry the updated SHA-256 checksum of `.github/skills/shipment-reconcile/SKILL.md`.

### 2. Invariants Preserved
* **Single-Writer Lock Invariant (`C980195A`)**: Neither `RunClassifyOnly` nor `RunCascadeClose` reads, validates, or writes `docs/closure/evidence/{S}-{F}-close-evidence.json` without first holding the pair lock (`.gsd/gates/cascade-close/{S}-{F}.lock`), and any torn, unreadable, or symlinked lock file fails closed with `ExitLocked (7)`.
* **Anti-Fabrication Invariant (`45BC65BD`)**: `PollCascadeClose` never fabricates `"pass"`, `"VERIFIED"`, `"CASCADE"`, `"cascade"`, or `"post_close"` when a field is absent or when `WriteEvidenceRecord` failed with `ExitPostWriteFailed (8)`.
* **Pre-Mutation Safety Invariant (`A06AEEE1`, `883C5ABE`, `EB8888A2`)**:
  * When `authorize.json` expires before child spawn, the child is never spawned, the evidence record rolls back to `pre_close`, and `never_started` exits 2.
  * When a linked deliberation is corrupt or dual-homed (`delibPlan.HasCorruptOrAmbiguous()`), `safe_close` (exit 3) or drift (exit 4) is forced *before* `backlogit shipment ship` is invoked.
  * When `.backlogit/queue/{shipment_id}.md` is mutated in place during a failed run (`PreShipmentSHA256 != PostShipmentSHA256`), `deriveMutationState` returns `"indeterminate"` so `--replace-pre-close` refuses supersession (`ExitLocked = 7`).

### 3. Rollback & Recovery Plan
* All changes are confined to `internal/shipmentclose/`, `internal/gates/`, `internal/cli/`, `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.github/skills/shipment-reconcile/SKILL.md`, and `.gsd/harness-manifest.yaml`.
* Each unit (`223.001-T`..`223.005-T`) compiles cleanly and passes `go test ./...` at its commit boundary, allowing per-unit or whole-shipment `git revert`.

## Plan Review

* **Review Manifest**: `docs/reviews/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review.md`
* **Attempt 1 (`plan_revision: 1`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review-attempt-01.md`
* **Attempt 2 (`plan_revision: 2`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review-attempt-02.md` (verified production detached-supervisor launch, `--supervisor-run`/`--shim` CLI entry point in `internal/cli/cli.go`, pair-lock ownership handoff via `HandOffTo`/`AttachPairLock`, and end-to-end asynchronous `--detach` exit `9` -> `--poll` exit `0` acceptance criterion addressing PR #63 Copilot round-2 thread `PRRT_kwDOVWDC_s6yLQzf`).
* **Attempt 3 (`plan_revision: 3`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review-attempt-03.md` (verified bounded two-way parent-to-child lock handoff barrier in `AttachPairLock` polling while `OwnerPID == parentPID` until `OwnerPID == supervisorPID`, parent startup-ack barrier `DefaultSupervisorAckTimeout` with startup failure cleanup `lock.ReclaimAndRelease()` + rollback from `invoking` to `pre_close` / `never_started` returning `ExitInput = 2`, and deterministic `TestDetachChildBeforeHandOffBarrierAndStartupFailureCleanup` regression test requirement addressing PR #63 Copilot round-3 thread `PRRT_kwDOVWDC_s6yLaiu`).
