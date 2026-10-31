---
title: "Plan Review Attempt 02: Cascade-Close POSIX Liveness, Detached Supervisor Handshake, Anti-Fabrication Poll, and Lock/Evidence Concurrency Hardening Plan"
description: "Multi-persona plan review of docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md (revision 2) addressing PR #63 Copilot round-2 thread PRRT_kwDOVWDC_s6yLQzf"
doc_type: review
date: 2026-10-30
plan_id: "cascade-close-supervisor-and-concurrency"
plan_path: "docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md"
plan_revision: 2
attempt: 2
dispatch_mode: "multi-agent"
verdict: "PASS"
---

# Plan Review Report — Attempt 02 (`cascade-close-supervisor-and-concurrency`, Revision 2)

## 1. Review Summary & Verdict

* **Reviewed Plan**: `docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md` (revision 2)
* **Source Deliberation**: `docs/decisions/2026-10-30-cascade-close-supervisor-and-concurrency-deliberation.md`
* **Remediation Scope**: PR #63 Copilot round-2 review thread `PRRT_kwDOVWDC_s6yLQzf` (comment `4429385785` on `.backlogit/queue/223.003-T.md:51`)
* **Dispatch Mode**: `multi-agent` (Architecture Strategist, Security Lens Reviewer, Scope Boundary Auditor, Constitution Reviewer)
* **Verdict**: **`PASS`** (0 P0, 0 P1, 0 P2, 0 P3)

## 2. Multi-Persona Leaf Reviewer Results

### 2.1 Architecture Strategist — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* **Production Detached-Supervisor Launch & Lock Handoff (`223.003-T` / Unit 3)**: Unit 3 now explicitly includes `internal/cli/cli.go` and `internal/cli/cli_test.go` in its File Budget, specifies the `--supervisor-run <run_id>` / `--shim` background supervisor entry point in `runShipmentCascadeClose` (`internal/cli/cli.go`) dispatching to `shipmentclose.RunDetachedSupervisor`, and defines `PairLock.HandOffTo(supervisorPID)` + `AttachPairLock` in `internal/shipmentclose/journal_persist.go`.
* **Asynchronous `--detach` Execution Contract**: When `opts.Detach` is true (and not running inside the detached supervisor child), `RunCascadeClose` acquires the pair lock, writes `invoking` evidence and `authorize.json`, spawns the detached supervisor via `DetachSupervisorSpawner` (defaulting to `os.Executable()` in a detached process group while preserving injectable `DetachSupervisorSpawner` and `ExecuteShipSubprocessFunc` seams for deterministic unit tests), hands off pair-lock ownership to the supervisor PID (disarming the foreground caller's `defer lock.Release()`), waits briefly for `ack.json`, and returns exit `9` (`ExitRunning` / `ExitStarted`) without blocking on the slow `backlogit shipment ship` child.

### 2.2 Security Lens Reviewer — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* **Detached Supervisor Trust Verification (`A06AEEE1`, `EB8888A2`)**: Inside `RunDetachedSupervisor`, the background supervisor attaches to the handed-off pair lock (`AttachPairLock`), validates `authorize.json` via `AcknowledgeAndExtendAuthorize` and `ValidateSupervisorPreSpawn` (re-hashing `binary_sha256`, verifying `argv_sha256`, canonical `cwd == workspace`, and parameter bounds), writes `ack.json`, executes the `backlogit shipment ship` child, writes `exit.json` and the finalized `post_close` evidence record, and releases the pair lock via `defer supLock.Release()`.
* **Single-Flight Lock Continuity**: `lock.HandOffTo(supervisorPID)` rewrites the lock file's `owner_pid` before the foreground `--detach` process exits, ensuring no window exists where the pair lock is unowned or prematurely deleted by the foreground caller's `defer`.

### 2.3 Scope Boundary Auditor — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* **Prerequisite Ordering Preserved**: Unit 3 (`223.003-T`) delivers the production detached-supervisor launch, lock-ownership handoff, and end-to-end asynchronous `--detach` (exit `9`) -> `--poll` (exit `0`) verification before Unit 5 (`223.005-T`) removes the in-process limitation note in `shipment-reconcile/SKILL.md(.tmpl)`.
* **Width Isolation & 2-Hour Rule**: `223.003-T` remains `harness-surface:harness-architect` (`size: M`, `complexity: medium`), confined to `internal/shipmentclose/` and `internal/cli/`.

### 2.4 Constitution Reviewer — `PASS` (0 P0, 0 P1, 0 P2, 0 P3)
* Complies with all workspace constitution principles and policies `P-001`–`P-021`, including P-015 cascade-close supervision invariants and P-021 C1 in-scope review remediation.

## 3. Conclusion

Revision 2 of `docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md` is approved (`verdict: PASS`).
