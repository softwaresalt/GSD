---
title: "Plan Review Attempt 4: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants Plan"
doc_type: review
date: 2026-10-29
plan_id: "track8-substrate-concurrency-and-hold-hardening"
plan_path: "docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md"
plan_revision: 4
attempt: 4
dispatch_mode: "single-agent-declared-degradation"
verdict: "PASS"
decision: "PASS"
---

# Plan Review Attempt 4: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants (`224-S` / `217-F`, Revision 4)

dispatch_mode: single-agent-declared-degradation
decision: PASS

* **Declared P-012 Degradation**: `TOOL_DEGRADED: reviewer-subagent-dispatch — declared fallback: single-agent persona pass` (all 9 triggered persona rubrics from the Persona Rubric Adapter applied inline to `revision: 4`).
* **Reviewed Plan**: `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` (`plan_id: track8-substrate-concurrency-and-hold-hardening`, `revision: 4`, `plan_review_cycles: 4`).
* **Deliberation Artifact Verified**: `docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md` (`status: decided`, covering P-021 C2/C5/C6 obligations for `9152666E`, `F7ECBA29`, `E1A8A538`, `610CBAA9`, `A602872A`, `730C7684`, and `02D81D6E`).
* **PR #51 Round-3 Copilot Review Findings Remediated in Revision 4**:
  1. **Thread `PRRT_kwDOVWDC_s6xs1P-` (Comment `4416427903` / `PRRC_kwDOVWDC_s8AAAABBz1Xfw`, `medium`)**: Updated `acquireManifestLock` and `acquireOSLockFile` across Deliberation §4.3, Plan Unit 3 (`217.003-T`), `## Plan Hardening` Trigger 3, and `.backlogit/queue/217.003-T.md` so `<manifest dir>/.<manifest>.review.lock` resolves ONLY its parent directory via `containedRel` and joins the literal lock leaf filename without dereferencing the leaf, checks `os.Lstat(lockAbs)` before opening to reject any symlink, reparse point, or non-regular file with `ErrPathEscape`, opens without following links (`syscall.O_NOFOLLOW` on Unix in `internal/ops/reviewlock_unix.go`; `FILE_FLAG_OPEN_REPARSE_POINT` without `FILE_FLAG_DELETE_ON_CLOSE` plus `GetFileInformationByHandle` reparse/directory check on Windows in `internal/ops/reviewlock_windows.go`), and requires a symlinked lock-leaf regression test in `internal/ops/reviewrecord_test.go` proving the symlink target file's contents and existence remain 100% untouched.
  2. **Thread `PRRT_kwDOVWDC_s6xs1Qr` (Comment `4416427972` / `PRRC_kwDOVWDC_s8AAAABBz1XxA`, `medium`)**: Updated `RecoverReviewRecording` across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4, and `.backlogit/queue/217.004-T.md` so the roll-forward branch explicitly invokes `syncParentDir` on the plan, manifest, and artifact parent directories even when `sha256Hex(plan) == sha256Hex(in.PlanNew)` (the matching-hash branch reached after a prior recovery rename succeeded before its directory sync failed), retains `.review-pending.json` and returns an error wrapping `ErrAtomicWriteParentSync` whenever `syncParentDir` fails, clears `.review-pending.json` only after parent-directory durability succeeds, and requires a multi-retry recovery durability regression test in `internal/ops/reviewrecord_test.go`.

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
   * Unit 3 (`217.003-T`) resolves only the parent directory of `<manifest>.review.lock` via `containedRel`, joins the literal lock leaf without dereferencing it, rejects symlink/reparse/non-regular lock leaves via `os.Lstat` and no-follow open (`syscall.O_NOFOLLOW` on Unix; `FILE_FLAG_OPEN_REPARSE_POINT` without `FILE_FLAG_DELETE_ON_CLOSE` plus `GetFileInformationByHandle` on Windows), and uses an OS-released kernel file lock (`syscall.Flock(LOCK_EX|LOCK_NB)` with `os.SameFile` inode-identity check on Unix; `syscall.CreateFile` with `shareMode = 0` on Windows) so abrupt process termination releases the lock automatically in the kernel, concurrent reclaimers can never both acquire the lock, and symlinked lock leaves never touch their target file.
   * Unit 4 (`217.004-T`) delivers 100% of `02D81D6E`, including `ErrAtomicWriteParentSync` on post-rename parent-directory sync failures, recorder rollback bookkeeping in `recordReviewResult`, and mandatory `syncParentDir` durability in `RecoverReviewRecording` (including the matching-hash branch `sha256Hex(plan) == sha256Hex(in.PlanNew)`) before removing `.review-pending.json`.
3. **Template Integrity & Producer Inventory**:
   * Unit 5 (`217.005-T`) narrows `_orchestrator.agent.md(.tmpl)` to `{{BACKLOG_TOOLS_GUARDED}}` / `checkpoint.BacklogitTools` without adding Orchestrator as a `checkpoint-producer` in `schemas/checkpoint-producer-inventory.json`, and grants `gsd/review_record-result` and `gsd/review_recover-recording` to `_stage.agent.md(.tmpl)`.

## Gate Decision

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* Admitted for `harvest` at `plan_revision: 4`.
