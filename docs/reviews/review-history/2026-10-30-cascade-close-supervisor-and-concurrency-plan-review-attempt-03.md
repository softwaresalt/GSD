---
title: "Plan Review Attempt 03: Cascade-Close POSIX Liveness, Detached Supervisor Handshake, Anti-Fabrication Poll, and Lock/Evidence Concurrency Hardening Plan"
description: "Multi-persona plan review of docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md (revision 3) addressing PR #63 Copilot round-3 thread PRRT_kwDOVWDC_s6yLaiu"
doc_type: review
date: 2026-10-30
plan_id: "cascade-close-supervisor-and-concurrency"
plan_path: "docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md"
plan_revision: 3
attempt: 3
dispatch_mode: "multi-agent"
verdict: "PASS"
---

# Plan Review Report — Attempt 03 (`cascade-close-supervisor-and-concurrency`, Revision 3)

## 1. Review Summary & Verdict

* **Reviewed Plan**: `docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md` (revision 3)
* **Source Deliberation**: `docs/decisions/2026-10-30-cascade-close-supervisor-and-concurrency-deliberation.md`
* **Remediation Scope**: PR #63 Copilot round-3 review thread `PRRT_kwDOVWDC_s6yLaiu` (comment `4429451497` on `docs/reviews/review-history/2026-10-30-cascade-close-supervisor-and-concurrency-plan-review-attempt-02.md:28`)
* **Dispatch Mode**: `multi-agent` (Architecture Strategist, Security Lens Reviewer, Scope Boundary Auditor, Constitution Reviewer)
* **Verdict**: **`PASS`** (0 P0, 0 P1, 0 P2, 0 P3)

## 2. Multi-Persona Leaf Reviewer Results

### 2.1 Architecture Strategist — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* **Child-Side Bounded Lock Handoff Barrier (`AttachPairLock` in `internal/shipmentclose/journal_persist.go` & `RunDetachedSupervisor` in `internal/shipmentclose/workflow.go`)**: Because the OS scheduler can run the spawned supervisor child before the parent finishes `lock.HandOffTo(supervisorPID)`, `AttachPairLock` (governed by `DefaultLockHandoffTimeout = 5 * time.Second` and `LockHandoffPollInterval = 10 * time.Millisecond`, injectable for tests) polls the pair lock file while `lock.RunID == runID` and `lock.OwnerPID == parentPID` (recorded in `authorize.json` as `ParentPID`) until `lock.OwnerPID == supervisorPID` is observed on disk (failing closed if the barrier timeout expires, `RunID` mismatches, or the lock disappears). Only *after* `AttachPairLock` observes `lock.OwnerPID == supervisorPID` and `ValidateSupervisorPreSpawn` passes does the child write `ack.json` (`AcknowledgeAndExtendAuthorize`).
* **Parent-Side Startup-Ack Barrier & Startup Failure Cleanup (`RunCascadeClose` in `internal/shipmentclose/workflow.go`)**: After spawning the child (`supervisorPID`) and calling `lock.HandOffTo(supervisorPID)`, the parent waits up to a bounded startup-ack barrier (`DefaultSupervisorAckTimeout = 5 * time.Second`, injectable for tests) for `ack.json` while monitoring `IsProcessAlive(supervisorPID)` and `exit.json`. If the child exits before writing `ack.json` or `DefaultSupervisorAckTimeout` expires without `ack.json` (startup failure), the parent terminates the child if still alive, reclaims and releases the pair lock (`lock.ReclaimAndRelease()`), rolls the evidence record back from `invoking` to `pre_close`, records `state: "never_started"` (`OutcomeNeverStarted`, `phase_written: "pre_close"`), and returns `ExitInput (2)` instead of returning `ExitRunning (9)` with a dead worker and stranded `invoking` evidence.

### 2.2 Security Lens Reviewer — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* **Handshake Ordering & Lock Integrity (`A06AEEE1`, `EB8888A2`)**: `ack.json` is written strictly after `AttachPairLock` confirms `lock.OwnerPID == supervisorPID` and `ValidateSupervisorPreSpawn` verifies `binary_sha256`, `argv_sha256`, canonical `cwd == workspace`, and parameter bounds. Consequently, the parent's observation of `ack.json` is an authoritative proof that the background supervisor holds the pair lock and passed all pre-spawn trust checks; any failure prior to `ack.json` triggers deterministic parent-side cleanup (`lock.ReclaimAndRelease()` + rollback to `pre_close`/`never_started`).

### 2.3 Scope Boundary Auditor — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* **Deterministic Regression Coverage (`223.003-T` / Unit 3)**: Unit 3 and `223.003-T` explicitly require `TestDetachChildBeforeHandOffBarrierAndStartupFailureCleanup` covering both (a) forcing the spawned supervisor child into `AttachPairLock` before `lock.HandOffTo(supervisorPID)` via `SupervisorBeforeHandOffHook` and verifying clean completion (`exit 0` via `--poll`), and (b) simulating a supervisor child that exits before writing `ack.json` and verifying parent lock release, `invoking` -> `pre_close` (`never_started`) rollback, and `ExitInput (2)`.
* **Width Isolation & 2-Hour Rule**: `223.003-T` remains `harness-surface:harness-architect` (`size: M`, `complexity: medium`), confined to `internal/shipmentclose/` and `internal/cli/`.

### 2.4 Constitution Reviewer — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* Complies with all workspace constitution principles and policies `P-001`–`P-021`, including P-015 cascade-close supervision invariants and P-021 C1 in-scope review remediation.

## 3. Conclusion

Revision 3 of `docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md` is approved (`verdict: PASS`).
