---
title: "Plan Review Attempt 3: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants Plan"
doc_type: review
date: 2026-10-29
plan_id: "track8-substrate-concurrency-and-hold-hardening"
plan_path: "docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md"
plan_revision: 3
attempt: 3
dispatch_mode: "single-agent-declared-degradation"
verdict: "PASS"
decision: "PASS"
---

# Plan Review Attempt 3: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants (`224-S` / `217-F`, Revision 3)

dispatch_mode: single-agent-declared-degradation
decision: PASS

* **Declared P-012 Degradation**: `TOOL_DEGRADED: reviewer-subagent-dispatch — declared fallback: single-agent persona pass` (all 9 triggered persona rubrics from the Persona Rubric Adapter applied inline to `revision: 3`).
* **Reviewed Plan**: `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` (`plan_id: track8-substrate-concurrency-and-hold-hardening`, `revision: 3`, `plan_review_cycles: 3`).
* **Deliberation Artifact Verified**: `docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md` (`status: decided`, covering P-021 C2/C5/C6 obligations for `9152666E`, `F7ECBA29`, `E1A8A538`, `610CBAA9`, `A602872A`, `730C7684`, and `02D81D6E`).
* **PR #51 Round-2 Copilot Review Findings Remediated in Revision 3**:
  1. **Thread `PRRT_kwDOVWDC_s6xsUaX` (Comment `4416208421` / `PRRC_kwDOVWDC_s8AAAABBzn-JQ`, `medium`)**: Replaced the user-space read-then-unlink (`bytes`/`ModTime` recheck) stale-lock reclaim with an **OS-released kernel file lock** on `<manifest dir>/.<manifest>.review.lock` (`syscall.Flock(LOCK_EX|LOCK_NB)` with `os.SameFile` inode-identity verification and unlink-under-lock in `internal/ops/reviewlock_unix.go` on Unix; `syscall.CreateFile` with `shareMode = 0` and `FILE_FLAG_DELETE_ON_CLOSE` in `internal/ops/reviewlock_windows.go` on Windows), added `internal/ops/reviewlock_unix.go` and `internal/ops/reviewlock_windows.go` to `217.003-T`'s file budget, and required active-holder contention, killed-subprocess (`cmd.Process.Kill()`) crash-recovery, and deterministic two-reclaimer regression tests in `internal/ops/reviewrecord_test.go` across Deliberation §4.3, Plan Unit 3 (`217.003-T`), `## Plan Hardening` Trigger 3, and `.backlogit/queue/217.003-T.md`.
  2. **Thread `PRRT_kwDOVWDC_s6xsUbJ` (Comment `4416208500` / `PRRC_kwDOVWDC_s8AAAABBzn-dA`, `medium`)**: Defined sentinel error `ErrAtomicWriteParentSync` in `internal/ops/atomicwrite.go` for a committed rename followed by a parent-directory `fsync` error, updated `internal/ops/reviewrecord.go` (`recordReviewResult`, `rollback`, and `RecoverReviewRecording`) in Unit 4 (`217.004-T`) to set `wrote.artifact` / `wrote.manifest` / `wrote.plan` when `errors.Is(err, ErrAtomicWriteParentSync)` before calling `rollback(err)` (and retain `.review-pending.json` if rollback/recovery durability fails), added `internal/ops/reviewrecord.go` and `internal/ops/reviewrecord_test.go` to `217.004-T` with an explicit `blocks` dependency from `217.003-T` to `217.004-T`, and required injected post-rename parent-directory sync failure tests in `internal/ops/reviewrecord_test.go` across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4, and `.backlogit/queue/217.004-T.md`.

## Persona Coverage

| Persona | Installed Identity File | Mode | Findings | Verdict |
|---|---|---|---|---|
| **Constitution Reviewer** | `.github/agents/subagents/constitution-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Go Reviewer** | `.github/agents/subagents/correctness-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Scope Boundary Auditor** | `.github/agents/subagents/scope-boundary-auditor.agent.md` | Inline persona pass | 0 findings | PASS |
| **Learnings Researcher** | `.github/agents/subagents/learnings-researcher.agent.md` | Inline persona pass | 0 findings | PASS |
| **Architecture Strategist** | `.github/agents/subagents/architecture-strategist.agent.md` | Inline persona pass | 0 findings | PASS |
| **Agent-Native Parity Reviewer** | `.github/agents/subagents/agent-native-parity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Security Lens Reviewer** | `.github/agents/subagents/security-lens-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Template Integrity Reviewer** | `.github/agents/subagents/template-integrity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Schema-CLI-Docs Coupling Reviewer** | `.github/agents/subagents/schema-cli-docs-coupling-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |

## Rubric Evaluation Summary

1. **Constitution & D2 (`PREPARE -> VERIFY -> ACTIVATE`) Compliance**:
   * Units 1–4 (`217.001-T`..`217.004-T`) isolate all Go production and test changes under `harness-surface:harness-architect`, with `217.003-T` blocking `217.004-T` so `internal/ops/reviewrecord.go` has a single linear owner per wave.
   * Unit 5 (`217.005-T`) isolates all agent template (`templates/agents/_stage.agent.md.tmpl`, `templates/agents/_orchestrator.agent.md.tmpl`), installed mirror (`.github/agents/_stage.agent.md`, `.github/agents/_orchestrator.agent.md`), and `.gsd/harness-manifest.yaml` updates under `harness-surface:none`, with explicit `blocks` dependencies on `217.001-T`..`217.004-T`.
2. **Go Correctness, Concurrency, and Security Lens**:
   * Unit 1 (`217.001-T`) checks both `zf.UncompressedSize64 > uint64(maxBytes)` before allocation and `io.LimitReader(rc, limit)` during streaming (with `math.MaxInt64` saturation on `maxBytes + 1`) so neither a declared oversized entry nor a spoofed ZIP header can exhaust memory.
   * Unit 2 (`217.002-T`) closes the fail-open gaps in `loadHoldItems`, `EvaluateWorkspaceHolds`, and `LoadShipmentCoverageChecked` while preserving the existing audited `--force` semantics in `runGatePipelineTopology` (`STASH_HOLD_SCAN_UNAVAILABLE` is never overridable; `SHIPMENT_ON_HOLD` requires durable `AppendForceAudit`).
   * Unit 3 (`217.003-T`) uses an OS-released kernel file lock on `<manifest>.review.lock` (`syscall.Flock(LOCK_EX|LOCK_NB)` with `os.SameFile` inode-identity check on Unix; `syscall.CreateFile` with `shareMode = 0` and `FILE_FLAG_DELETE_ON_CLOSE` on Windows) so abrupt process termination releases the lock automatically in the kernel and concurrent reclaimers can never both acquire the lock.
   * Unit 4 (`217.004-T`) delivers 100% of `02D81D6E`, including `ErrAtomicWriteParentSync` on post-rename parent-directory sync failures and recorder rollback/recovery bookkeeping in `internal/ops/reviewrecord.go` so a post-rename sync error restores `manifestOld`/`planOld` and removes the artifact (or retains `.review-pending.json` if rollback fails).
3. **Template Integrity & Producer Inventory**:
   * Unit 5 (`217.005-T`) narrows `_orchestrator.agent.md(.tmpl)` to `{{BACKLOG_TOOLS_GUARDED}}` / `checkpoint.BacklogitTools` without adding Orchestrator as a `checkpoint-producer` in `schemas/checkpoint-producer-inventory.json`, and grants `gsd/review_record-result` and `gsd/review_recover-recording` to `_stage.agent.md(.tmpl)`.

## Gate Decision

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* Admitted for `harvest` at `plan_revision: 3`.
