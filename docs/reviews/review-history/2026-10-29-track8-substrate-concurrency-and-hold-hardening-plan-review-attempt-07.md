---
title: "Plan Review Attempt 7: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants Plan"
doc_type: review
date: 2026-10-29
plan_id: "track8-substrate-concurrency-and-hold-hardening"
plan_path: "docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md"
plan_revision: 7
attempt: 7
dispatch_mode: "single-agent-declared-degradation"
verdict: "PASS"
decision: "PASS"
---

# Plan Review Attempt 7: Track 8 Follow-Up — Bounded Bundle Streaming, Hold-Scan Fail-Closed Semantics, Review-Recorder Concurrency & Liveness, Primitive Hardening, and Agent Tool Grants (`224-S` / `217-F`, Revision 7)

dispatch_mode: single-agent-declared-degradation
decision: PASS

* **Declared P-012 Degradation**: `TOOL_DEGRADED: reviewer-subagent-dispatch — declared fallback: single-agent persona pass` (all 9 triggered persona rubrics from the Persona Rubric Adapter applied inline to `revision: 7`).
* **Reviewed Plan**: `docs/plans/2026-10-29-track8-substrate-concurrency-and-hold-hardening-plan.md` (`plan_id: track8-substrate-concurrency-and-hold-hardening`, `revision: 7`, `plan_review_cycles: 7`).
* **Deliberation Artifact Verified**: `docs/decisions/2026-10-29-track8-substrate-concurrency-and-hold-hardening-deliberation.md` (`status: decided`, covering P-021 C2/C5/C6 obligations for `9152666E`, `F7ECBA29`, `E1A8A538`, `610CBAA9`, `A602872A`, `730C7684`, and `02D81D6E`).
* **PR #51 Round-6 Copilot Review Findings Remediated in Revision 7**:
  1. **Thread `PRRT_kwDOVWDC_s6xuSH1` (Comment `4417048532` / `PRRC_kwDOVWDC_s8AAAABB0bP1A`, `medium`)**: Updated the `RecoverReviewRecording` roll-back branch (`!rosterHas(...)` in `internal/ops/reviewrecord.go`) across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4 (`P-PRM-3`), and `.backlogit/queue/217.004-T.md` so that in addition to syncing `filepath.Dir(artifactAbs)` (when the directory exists) and `filepath.Dir(manifestAbs)`, `RecoverReviewRecording` MUST ALSO call `syncParentDir(filepath.Dir(planAbs))` before removing `intentAbs` (retaining `intentAbs` and returning an error wrapping `ErrAtomicWriteParentSync` if `syncParentDir(filepath.Dir(planAbs))` fails), and required a **separate-plan-directory rollback sync failure/retry regression test** in `internal/ops/reviewrecord_test.go` where `planAbs` is in `docs/plans/` and `manifestAbs`/`intentAbs` are in `docs/reviews/`, `rollback` restores `planOld` via rename (`AtomicWriteFile`) whose `syncParentDir(filepath.Dir(planAbs))` fails while manifest rollback succeeds (leaving `.review-pending.json` and `!rosterHas(...)`), a subsequent `RecoverReviewRecording` call enters `!rosterHas(...)` and fails when `syncParentDir(filepath.Dir(planAbs))` fails (retaining `.review-pending.json`), and a retry where `syncParentDir(filepath.Dir(planAbs))` succeeds clears `.review-pending.json` and returns `RecoveryRolledBack`.
  2. **Thread `PRRT_kwDOVWDC_s6xuSIZ` (Comment `4417048592` / `PRRC_kwDOVWDC_s8AAAABB0bQEA`, `high`)**: Updated the `RecoverReviewRecording` roll-back branch (`!rosterHas(...)` in `internal/ops/reviewrecord.go`) across Deliberation §4.4, Plan Unit 4 (`217.004-T`), `## Plan Hardening` Trigger 4 (`P-PRM-3`), and `.backlogit/queue/217.004-T.md` so that when `os.Remove(artifactAbs)` returns `os.IsNotExist` and `filepath.Dir(artifactAbs)` (e.g., `docs/reviews/review-history/`) does not exist (`os.IsNotExist` when `syncParentDir(filepath.Dir(artifactAbs))` opens `filepath.Dir(artifactAbs)`), `RecoverReviewRecording` treats `os.IsNotExist` on `filepath.Dir(artifactAbs)` as a valid no-op (the artifact parent directory was never created before the crash) rather than failing with `ENOENT`, while still requiring `syncParentDir(filepath.Dir(artifactAbs))` to succeed whenever `os.Remove(artifactAbs)` unlinked an existing artifact or `filepath.Dir(artifactAbs)` exists on disk (retaining `intentAbs` on any real sync error on an existing directory), and required a **crash-before-`MkdirAll` (`recordStepArtifact`) regression test** in `internal/ops/reviewrecord_test.go` where `docs/reviews/review-history/` does not exist yet, the recorder crashes at `recordStepArtifact` after persisting `.review-pending.json` in `docs/reviews/` and before `os.MkdirAll(filepath.Dir(p.artifactAbs), 0o755)`, and `RecoverReviewRecording` succeeds (`RecoveryRolledBack`), removes `.review-pending.json`, and unblocks subsequent `RecordReviewResult` calls.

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
   * Unit 3 (`217.003-T`) resolves the canonical manifest identity via `containedRel(realRoot, root, manifestRel)` in `acquireManifestLock` (so any in-workspace symlink alias `alias.md -> manifest.md` and `manifest.md` contend on the exact same canonical `.manifest.md.review.lock`) while constructing `lockAbs = filepath.Join(filepath.Dir(manifestAbs), "."+filepath.Base(manifestAbs)+".review.lock")` without passing `lockAbs` through `containedRel` / `ResolveContainedPath`, rejects symlink/reparse/non-regular lock leaves via `os.Lstat` and no-follow open (`syscall.O_NOFOLLOW` on Unix; `FILE_FLAG_OPEN_REPARSE_POINT` without `FILE_FLAG_DELETE_ON_CLOSE` plus `GetFileInformationByHandle` on Windows), and uses an OS-released kernel file lock (`syscall.Flock(LOCK_EX|LOCK_NB)` with `os.SameFile` inode-identity check on Unix; `syscall.CreateFile` with `shareMode = 0` on Windows).
   * Unit 4 (`217.004-T`) delivers 100% of `02D81D6E`, including `cmd.Dir = resolvedDir` assignment to the validated canonical absolute directory in `ExecFixedArgv`, `ErrAtomicWriteParentSync` on post-rename parent-directory sync failures, mandatory `syncParentDir(filepath.Dir(p.intentAbs))` in `createExclusive` before `wrote.intent = true` and before any artifact mutation, recorder rollback parent-directory sync durability (`syncParentDir` after `os.Remove(p.manifestAbs)` when `p.manifestOld == nil` and after `os.Remove(p.artifactAbs)` in `rollback` before clearing `p.intentAbs`), and mandatory `syncParentDir` durability in `RecoverReviewRecording` on both the roll-forward branch (including the matching-hash branch `sha256Hex(plan) == sha256Hex(in.PlanNew)`) and the roll-back branch (syncing `filepath.Dir(artifactAbs)` — treating `os.IsNotExist` on `filepath.Dir(artifactAbs)` as a valid no-op when `os.Remove(artifactAbs)` returned `os.IsNotExist` and the artifact parent directory was never created before the crash while still syncing when an artifact was unlinked or `filepath.Dir(artifactAbs)` exists on disk — `filepath.Dir(manifestAbs)`, and `filepath.Dir(planAbs)`) before removing `.review-pending.json`.
3. **Template Integrity & Producer Inventory**:
   * Unit 5 (`217.005-T`) narrows `_orchestrator.agent.md(.tmpl)` to `{{BACKLOG_TOOLS_GUARDED}}` / `checkpoint.BacklogitTools` without adding Orchestrator as a `checkpoint-producer` in `schemas/checkpoint-producer-inventory.json`, and grants `gsd/review_record-result` and `gsd/review_recover-recording` to `_stage.agent.md(.tmpl)`.

## Gate Decision

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* Admitted for `harvest` at `plan_revision: 7`.
