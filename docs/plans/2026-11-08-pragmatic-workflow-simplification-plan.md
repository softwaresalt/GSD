---
title: "Pragmatic Workflow Simplification: Path-Intersection Ownership, Pathspec Custody, CAS Exponential Backoff, Time-Boxed In-Place Plan Review, Auto-Finalized Checkpoints, and Canonical LF Preflight"
description: "Implementation plan to relax, simplify, and remove six high-friction orchestration ceremonies across internal/cli, internal/gates, internal/ops, internal/checkpoint, internal/gitops, workflow policies, agents, and skills while preserving the six core safety and quality hard gates."
doc_type: guide
source: docs/plans/2026-11-08-pragmatic-workflow-simplification-plan.md
date: 2026-11-08
plan_id: "pragmatic-workflow-simplification"
artifact_version: 1
revision: 1
plan_revision: 1
plan_review_cycles: 1
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "229-F"
shipment_id: "236-S"
supersedes_shipment_id: "235-S"
supersedes_feature_id: "228-F"
stash_entries:
  - "DEF97955"
related_stash_entries:
  - "2E1DBD7B"
  - "D57D36F6"
  - "F5B98F8C"
  - "3420320E"
  - "ECFEEEBB"
compound_refs:
  - "docs/compound/workflow-issues/publication-gate-and-custody-handoff-preflight-2026-11-05.md"
  - "docs/compound/workflow-issues/post-plan-merge-branch-handoff-2026-11-07.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from stash entry DEF97955 superseding 235-S / 228-F per operator Option 1 selection on 2026-11-08 (informed by related deferred-expansion findings 2E1DBD7B, D57D36F6, F5B98F8C, 3420320E, and ECFEEEBB)"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/review-history/2026-11-08-pragmatic-workflow-simplification-plan-review-attempt-01.md"
review_manifest: docs/reviews/2026-11-08-pragmatic-workflow-simplification-plan-review.md
---

# Implementation Plan: Pragmatic Workflow Simplification

## Problem Frame

Recent multi-agent staging and shipping cycles (`235-S` / `228-F` across 27 plan revisions and 22 review attempts in `docs/plans/2026-11-04-backlogit-workflow-custody-handoff-plan.md`, PR 73 post-merge handoff in `docs/compound/workflow-issues/post-plan-merge-branch-handoff-2026-11-07.md`, and the `212-S` duration/efficacy audit in `EF9402A4`) demonstrated that six over-constrained workflow ceremonies cause severe wall-clock delays, false-positive halts, and recursive meta-work without improving code correctness or security:

1. **Mutating Read-Only Probes, Whole-Worktree Byte Freezing, & Single-Point Leaf Diffing (`internal/cli/cli.go:1040-1052`, `internal/gates/worktree.go:349-560`, `_ship.agent.md`)**:
   * In `internal/cli/cli.go:1040-1052`, running `gsd gate pipeline-topology --phase pre_claim` without `--capture-baseline` implicitly sets `capture = true` whenever `len(blocking) == 0 && !claimNotObserved`, mutating `.gsd/worktree-baseline.json` during supposedly read-only eligibility probes (`Step 0` item `2b` and P-017 activation preflight) and risking overwrite of a prior shipment's baseline.
   * In `internal/gates/worktree.go:467-506` and `ClassifyWorktreeDeltas` (`worktree.go:755-797`), `foreignDigestMutated` checks *every* baseline foreign file across the entire worktree—even files completely disjoint from the active shipment's or task's File Budget (`ShipmentOwnedPaths`, `worktree.go:807-858`)—and blocks on any unbaselined dirty file outside Carry-Forward (`blocking`).
   * During task execution (`_ship.agent.md` Step 2), leaf verification diffs against the pre-claim baseline union rather than a two-point leaf window (`pre_dispatch_state` captured *after* parent claim/bookkeeping writes → `post_leaf_state`), causing parent orchestration writes (e.g., `.backlogit/queue/<task_id>.md`, `backlogit:hooks_queue.jsonl`) to trigger false `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` halts.

2. **Multi-Step Stage → Ship Custody Ceremony (`workflow-custody/v1` & Isolated Index Plumbing)**:
   * The `workflow-custody/v1` offer/accept receipt protocol (`custody preview` → `custody offer` → `os.MkdirTemp` isolated `GIT_INDEX_FILE` `<runDirRel>/publication.index` → dual semantic/physical index SHA-256 + `mtime_ns` pre-unlink checks → `custody accept`) interacts fragilely with Git's `cache-tree` index extension rewrites and staging order (`custody_stale_digest` / `PUBLICATION_INDEX_LOCK_RETAINED`), when Stage's actual invariant is simply that only authorized Stage paths are committed and non-target worktree entries remain untouched.

3. **Sustained Process-Tree Writer Exclusion (`C1-WRITER-ACCEPTANCE`) vs. Optimistic Concurrency**:
   * Proving the negative—that no background IDE indexer, MCP server, or helper process can touch the worktree over a sustained multi-minute window (`C1-WRITER-ACCEPTANCE`)—is brittle on developer workstations. Short-lived OS file locks (`internal/ops/reviewlock_windows.go`, `reviewlock_unix.go`) combined with file-scoped Compare-and-Swap (CAS) pre/post SHA-256 verification and **exponential backoff with up to 3 retries** provide deterministic, self-healing concurrency safety on the exact target files being mutated.

4. **Unbounded Plan-Review Loops, Append-Only Errata Chains, & Self-Referential Prose Counts (`internal/ops/reviewrecord.go`, `.github/skills/plan-review/SKILL.md`, `.github/instructions/shipment-documentation-audit.instructions.md`)**:
   * `plan-review` currently permits unbounded review-edit-review cycles (22+ attempts on a single plan) and writes immutable `plan-review-attempt-NN.md` errata artifacts (`internal/ops/reviewrecord.go:30-35`) for minor prose repairs.
   * Furthermore, requiring committed Markdown artifacts to cite volatile self-referential counts (total file counts, own commit SHA, live worktree hashes) creates non-convergent fixed-point loops where editing the document invalidates the hash or count it cites.

5. **Manual Post-Merge Checkpoint Resolution & Manual Carry-Forward Stashing on Branch Switch (`internal/checkpoint/`, `internal/gitops/ensure.go`, `_orchestrator.agent.md` Step 1.5, `pr-lifecycle/SKILL.md` Step 6)**:
   * Active checkpoints for PR phases (`stage-pr-publication`, `plan-publication-pr-review-blocked`, `awaiting-pr-merge`) remain `active` after the PR merges or crashes post-merge, halting the next session's Step 0.0b recovery until the operator manually confirms resolution.
   * Returning from a merged `plan/*` or `chore/stage-*` branch to `main` fails when dirty carry-forward files (`.backlogit/stash.jsonl`, `.backlogit/archive/stash.jsonl`, `.gsd/carry-forward.yaml` paths) differ from stale local `main`, requiring manual `git stash push` / `git switch main` / `git pull --ff-only origin main` / `git stash apply --index` intervention.

6. **Windows CRLF vs. Git LF Byte-Hash Mismatches & Late Line-Ending Failures (`internal/ops/atomicwrite.go`, `internal/gates/worktree.go:634-656`)**:
   * `worktreeFileDigest` (`internal/gates/worktree.go:634-647`) hashes raw working-tree bytes (`CRLF` on Windows when `core.autocrlf=true`) while `indexFileDigest` (`worktree.go:650-656`) hashes Git-canonical `LF` staged blobs, causing false-positive `FOREIGN_FILE_OVERLAP` and post-commit verification failures.
   * Missing write-boundary `LF` normalization and a missing fast (`<30s`) preflight allowed 6 `CRLF` JSON files to trigger an avoidable 41-minute full-suite test rerun in `212-S`.

### Explicitly Preserved High-Value Hard Gates (`HG-1`..`HG-6`)

This simplification plan **strictly preserves** all six foundational safety and quality gates:

* **`HG-1` (P-001 & P-016 Single Active Implementation Worktree & Release-Unit Sequencing)**: At most one active Ship release unit and one active implementation worktree at a time; prohibited extra worktrees and unshipped `blocks` predecessors still fail closed.
* **`HG-2` (P-002 & P-004 TDD Red-Before-Green Verification Gate)**: Every code-route task still requires a compiling harness and non-vacuous expected-RED failure marker before implementation, followed by non-vacuous GREEN verification (rejecting `[no tests]`).
* **`HG-3` (P-009 Merge-Commit-Only History Preservation)**: All PR merges must use merge commits (`--merge`, verified two-parent `mergeCommit.oid`); squash and rebase merges remain forbidden.
* **`HG-4` (P-010 Role Boundaries)**: Stage never executes builds, code mutations, or PR merges; Ship never triages stash or authors plans; Orchestrator routes without executing owner mutations directly.
* **`HG-5` (P-014 & P-018 Current-HEAD Local Review Readiness & Copilot Review Gate)**: Every PR merge still requires a current-HEAD `## Local Review Readiness` block (`P0=0, P1=0`, full local build evidence) and a passing `gsd gate copilot-review` verdict (all threads resolved and body findings dispositioned).
* **`HG-6` (Principles III, IV, VII & P-015 Workspace Containment, Symlink/Reparse Rejection, & Safe Closure)**: All file operations resolve inside the canonical workspace root with symlink/junction rejection (`pathNoLinks`, `internal/ops/containment.go`), destructive commands require operator approval, and shipment closure uses single-artifact safe-close or verified P-015 cascade-close.

### Supersession of `235-S` / `228-F` and Related Stash Context (`DEF97955` Option 1)

Per operator Option 1 selection on `2026-11-08`, queued shipment `235-S` (`228-F`, tasks `228.001-T`..`228.005-T`) is placed on hold (`labels: ["dag-root", "on-hold", "hold:def97955"]` with an explicit `OperatorRuling` note) and superseded by `DEF97955` (`236-S` / `229-F`, tasks `229.001-T`..`229.013-T`), while leaving unrelated holds (`233-S` / `234-S`) untouched:

* **Provider Custody & CRLF/LF Findings Confirming Replacement (`2E1DBD7B`, `D57D36F6`, `F5B98F8C`)**:
  * `2E1DBD7B`: Confirmed that pinned `backlogit 1.13.0` (`5d47e8d`) `custodyDigest` applies `bytes.ReplaceAll(CRLF, LF)` before hashing (`custodyBlobDigest` and `custodyWorktreeDigest`), conflicting with `235-S`'s dual raw-worktree vs. Git-blob digest contract; replaced here by `RSR-2` (direct pathspec commits + Git tree diff) and `RSR-6c` (single Git-canonical `LF` digest domain via `canonicalGitBlobDigest`).
  * `D57D36F6`: Confirmed that `backlogit 1.13.0` `custodyAccept` and `VerifyCustodyState` do not recompute immutable candidate-set or post-commit patch digests; replaced here by `RSR-2` (`git diff-tree --no-commit-id --name-only -r -z HEAD` subset check and unchanged non-target `git status --porcelain=v1 -z`).
  * `F5B98F8C`: Confirmed that `backlogit 1.13.0` operator-custody nonce verification creates/removes a `.lock` file on an external nonce store outside the workspace root, conflicting with GSD workspace containment (`HG-6`); replaced here by `RSR-1b` (path-intersection ownership) and `RSR-3` (workspace-contained `CASWriteWithBackoff`).
* **Related Environment & Test-Suite Context (`3420320E`, `ECFEEEBB`)**:
  * `3420320E` (initialized `references/awesome-copilot` submodule exposing `cookbook/copilot-sdk/go/recipe` during repo-wide `go build ./...`) and `ECFEEEBB` (intermittent Windows `internal/shipmentclose` supervisor and lock test failures during full-suite `go test ./...`) are linked as related context for `229-F` / `236-S` while remaining separate deferred bug investigations.

---

## Requirements Trace

| Req ID | Source Recommendation / Gate | Target Implementation Action | Implementing Units |
|---|---|---|---|
| `RSR-1a` | Rec 1: Side-effect-free `pre_claim` probe | Remove implicit `capture = true` in `internal/cli/cli.go:1040-1052` when `--capture-baseline` is not passed; `pre_claim` without `--capture-baseline` never writes or overwrites `.gsd/worktree-baseline.json`. | `U1`, `U10b`, `U10c` |
| `RSR-1b` | Rec 1: Path-intersection ownership | Replace whole-worktree foreign freeze in `internal/gates/worktree.go` with path-intersection ownership: block with `FOREIGN_FILE_OVERLAP` only when `task_or_shipment_touched_paths ∩ dirty_foreign_paths != ∅`. Unrelated dirty/untracked files outside the File Budget are ignored (not staged, not committed, not blocking). | `U1`, `U8`, `U10b` |
| `RSR-1c` | Rec 1: Two-point leaf diffing | Capture `pre_dispatch_state` *after* parent claim/bookkeeping writes and immediately before leaf dispatch, and evaluate `pre_dispatch_state -> post_leaf_state` so caller claim writes never cause false `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` halts while any unauthorized leaf mutation fails closed. | `U2`, `U10b` |
| `RSR-2` | Rec 2: Stage → Ship custody simplification | Retire `workflow-custody/v1` offer/accept receipts, dual digest domains, `os.MkdirTemp` `publication.index`, and `mtime_ns` pre-unlink checks; replace with literal-pathspec commits (`git --literal-pathspecs add -- <stage_paths>` and `git --literal-pathspecs commit -F <msg> -- <stage_paths>`) verified via `git diff-tree --no-commit-id --name-only -r -z HEAD` subset check and unchanged non-target `git status --porcelain=v1 -z`. | `U8`, `U10a`, `U10b`, `U10c` |
| `RSR-3` | Rec 3: CAS + short-lived file locks with exponential backoff (up to 3 retries) | Retire `C1-WRITER-ACCEPTANCE` sustained process-tree quiescence gates; implement `CASWriteWithBackoff` in `internal/ops/caswrite.go` with pre-state SHA-256/size/inode snapshot, short-lived OS file lock, atomic temp-write + rename, post-state verification, and **exponential backoff with up to 3 retries** (`100ms`, `400ms`, `1600ms` + `[0, 50ms)` jitter) on lock/CAS contention, re-reading pre-state and re-verifying safety before each retry and failing closed with worktree intact after 3 retries. | `U3`, `U5`, `U6`, `U8` |
| `RSR-4a` | Rec 4: Time-boxed `plan-review` (max 1–2 passes) | Cap `plan-review` at 1 multi-persona pass + at most 1 targeted delta pass on P0/P1 fixes (`MaxPlanReviewPasses = 2`) before freezing planning and transitioning to code/TDD; defer P2/P3 findings to backlog/code review. | `U5`, `U9a`, `U10a` |
| `RSR-4b` | Rec 4: In-place Markdown edits & no volatile self-citations | Retire append-only `plan-review-attempt-NN.md` errata chains for prose/typos (`RecordInPlacePlanReview`); update plan and review summary in place (Git history is the immutable audit trail); prohibit requiring committed Markdown files to cite self-referential volatile counts, own commit SHAs, or live worktree hashes. | `U5`, `U8`, `U9a` |
| `RSR-5a` | Rec 5: Confirmed single-checkpoint finalization | Inspect terminal merge/closure proof (`gsd checkpoint finalize-merged --role <stage|ship>`) and finalize an explicitly selected and confirmed checkpoint (`--checkpoint <filename> --confirm`) in `internal/checkpoint/finalize.go` when the linked PR is verified `MERGED` (two-parent `mergeCommit.oid` ancestor of `origin/<base>`) or the linked shipment is `shipped`/`archived` with complete operational closure. | `U6`, `U9b`, `U10a`, `U10b`, `U10c` |
| `RSR-5b` | Rec 5: Automated carry-forward branch sync | Implement `gsd op git sync-main` (`internal/gitops/sync_main.go`) and wire into Orchestrator Step 1.5 and `pr-lifecycle` Step 6 to automatically stash dirty carry-forward files (`.backlogit/stash.jsonl`, `.backlogit/archive/stash.jsonl`, `.gsd/carry-forward.yaml` paths), switch to `main`, run `git pull --ff-only origin main`, and restore stashed carry-forward state with `--index`. | `U7`, `U9b`, `U10c` |
| `RSR-6a` | Rec 6: Write-boundary `LF` + UTF-8 no-BOM normalization | Enforce canonical `LF` (`\n`) + UTF-8 no-BOM at harness write boundaries (`AtomicWriteNormalizedText` in `internal/ops/atomicwrite.go`, wired into `writeWorktreeBaseline` in `U1`, `CASWriteWithBackoff` in `U3`, `RecordReviewResult` in `U5`, and checkpoint/template writers) with explicit `.bat`/`.cmd` `managed-crlf-exception` and binary/raw exclusions. | `U1`, `U3`, `U4`, `U5` |
| `RSR-6b` | Rec 6: Fast `<30s` non-mutating newline/encoding preflight | Add `gsd gate line-endings` (`EvaluateLineEndingPreflight` in `internal/gates/line_endings.go` and CLI subcommand dispatch in `internal/cli/cli.go`) executing in `<30s` before expensive test suites or reviews, detecting unexpected `CRLF`, mixed line endings, or UTF-8 BOM without mutating files, and failing closed on vacuous `[no tests]`. | `U1`, `U4`, `U10b` |
| `RSR-6c` | Rec 6: Single Git-canonical digest domain | Compare foreign/baseline files in a single Git-canonical content domain (`git hash-object` / LF-normalized SHA-256 via `canonicalGitBlobDigest` in `internal/gates/worktree.go`) so Windows `core.autocrlf` CRLF working-tree representations never cause false-positive `FOREIGN_FILE_OVERLAP`. | `U1`, `U8` |
| `HG-1`..`HG-6` | Preserved Hard Gates | Preserve P-001/P-016 single worktree & release sequencing, P-002/P-004 TDD Red/Green, P-009 merge-commit-only, P-010 role boundaries, P-014/P-018 local + Copilot review gates, and Principles III/IV/VII/P-015 containment & safe closure. | All units (`U1`..`U10c`) |

---

## Implementation Units

Every unit below is scoped to adhere strictly to the **2-Hour Rule** (at most 3 files, fewer than 5 functions, fewer than 4 test scenarios), **Width Isolation**, and **Atomic Milestones**. For template changes (`U8`..`U10c`), each `.tmpl` source is paired atomically with its installed `.github/` mirror so `gsd verify-workspace` render parity passes on every commit.

### Phase 1: Core Go Gate & Concurrency Substrate (`U1`–`U4`)

#### Unit 1 (`U1`): Side-Effect-Free `pre_claim` Probe, Path-Intersection Ownership, `gsd gate line-endings` CLI Dispatch, & Git-Canonical Digest Domain

* **Covers**: `RSR-1a`, `RSR-1b`, `RSR-6a`, `RSR-6b`, `RSR-6c`, `HG-1`, `HG-6`
* **Dependencies**: `U4` (`229.004-T`)
* **Execution Posture**: `test-first` (TDD Red → Green)
* **File Budget (3 files)**:
  * `internal/cli/cli.go`
  * `internal/gates/worktree.go`
  * `internal/gates/worktree_test.go`
* **Functions Modified / Added (4 functions)**:
  1. `runGatePipelineTopology` & `runGate` (`internal/cli/cli.go:1040-1052`): Remove the implicit `case "pre_claim": capture = true` and `case "post_claim": capture = true` fallback when `captureBaseline` (`--capture-baseline`) is `false`. Make `gsd gate pipeline-topology --phase pre_claim` (without `--capture-baseline`) 100% read-only and side-effect-free so it never writes or overwrites `.gsd/worktree-baseline.json`. When `--capture-baseline` is explicitly passed, refuse to overwrite an existing baseline owned by a different non-terminal shipment (`BASELINE_SHIPMENT_MISMATCH`). Also wire `case "line-endings":` in `runGate` (`internal/cli/cli.go`) to invoke `gates.EvaluateLineEndingPreflight` (`U4`) for `gsd gate line-endings [--json]`.
  2. `canonicalGitBlobDigest(workspace, rel string)` & `writeWorktreeBaseline` (`internal/gates/worktree.go`): Compute file content digests in a single Git-canonical `LF`-normalized domain (stripping `\r\n` → `\n` for managed text files matching Git's `hash-object` filter, while preserving exact bytes for binary/`.bat`/`.cmd` exceptions) so `worktreeFileDigest` and `indexFileDigest` never diverge solely due to Windows `core.autocrlf=true`, and migrate `writeWorktreeBaseline` to write via `ops.AtomicWriteNormalizedText` (`U4`).
  3. `EvaluatePathIntersectionOwnership(ownedPaths, dirtyForeignPaths []string)` (`internal/gates/worktree.go`): Compute `overlap = ownedPaths ∩ dirtyForeignPaths` (matching exact repo-relative paths and directory prefix boundaries). Return `FOREIGN_FILE_OVERLAP` if and only if `overlap != ∅`.
  4. `WorktreeCleanlinessCheck` & `ClassifyWorktreeDeltas` (`internal/gates/worktree.go:349-560, 755-797`): Replace whole-worktree foreign digest freezing and unbaselined foreign blocking with path-intersection ownership: dirty or untracked foreign files outside the carry-forward set and outside `ownedSet` (`task_or_shipment_touched_paths`) are classified as `foreign_ignored_paths` (not staged, not committed, not blocking) rather than triggering `WORKTREE_DIRTY` or `FOREIGN_FILE_OVERLAP`.
* **TDD Verification Scenarios (`internal/gates/worktree_test.go`, 3 scenarios)**:
  1. `TestPreClaimProbe_SideEffectFreeWithoutCaptureFlag`: Invoking `pipeline-topology --phase pre_claim` without `--capture-baseline` on a worktree with or without an existing `.gsd/worktree-baseline.json` leaves `.gsd/worktree-baseline.json` byte-for-byte untouched (or absent), and `gsd gate line-endings --json` dispatches to `EvaluateLineEndingPreflight`.
  2. `TestWorktreeCleanliness_PathIntersectionOwnership`: When `dirty_foreign_paths` contains `15` tracked modified and `59` untracked files disjoint from `ownedPaths`, `WorktreeCleanlinessCheck` passes (`WORKTREE_CLEAN` / `CARRY_FORWARD_ELIGIBLE`) and reports `foreign_ignored_paths`; when `ownedPaths` shares even 1 file with `dirty_foreign_paths`, it fails closed with `FOREIGN_FILE_OVERLAP`.
  3. `TestWorktreeCleanliness_CanonicalGitDigestDomain`: A file with `CRLF` working-tree bytes and identical `LF` staged index bytes under Windows `core.autocrlf` produces matching `canonicalGitBlobDigest` values and zero false-positive `FOREIGN_FILE_OVERLAP` or `divergent_paths` blocks, and `writeWorktreeBaseline` writes canonical `LF` bytes via `ops.AtomicWriteNormalizedText`.
* **Rollback Safety**: Self-contained in `internal/cli` and `internal/gates`; revert commit restores prior baseline capture and whole-worktree check.

#### Unit 2 (`U2`): Two-Point Leaf Diffing (`pre_dispatch_state` → `post_leaf_state` via `gsd gate leaf-diff`)

* **Covers**: `RSR-1c`, `HG-2`, `HG-6`
* **Dependencies**: `U1` (`229.001-T`)
* **Execution Posture**: `test-first` (TDD Red → Green)
* **File Budget (3 files)**:
  * `internal/gates/leaf_diff.go` (new)
  * `internal/gates/leaf_diff_test.go` (new)
  * `internal/cli/cli.go`
* **Functions Added / Modified (4 functions)**:
  1. `CaptureLeafDispatchSnapshot(workspace string) (*LeafDispatchSnapshot, error)` (`internal/gates/leaf_diff.go`): Captures the immediate pre-dispatch working-tree and index state (`HeadSHA` and per-path `{IndexMode, IndexRawSHA256, WorktreeRawSHA256, FileMode, Size, Exists, StatusCode}`) *after* parent orchestration claim/bookkeeping writes (`.backlogit/queue/<task_id>.md`, `backlogit:hooks_queue.jsonl`, telemetry begin, checkpoints) complete and immediately before leaf subagent/skill dispatch.
  2. `ComputeLeafDelta(workspace string, pre *LeafDispatchSnapshot) (*LeafDeltaReport, error)` (`internal/gates/leaf_diff.go`): Diffs current post-leaf working-tree/index state against `pre` (`pre_dispatch_state -> post_leaf_state`) using **raw-byte digests (`WorktreeRawSHA256`, `IndexRawSHA256`), `IndexMode`, working-tree `FileMode` (`os.FileMode` executable bit / file type), `Size`, and `Exists`** (reserving `canonicalGitBlobDigest` for cross-platform `U1` baseline comparisons), so newline-only (`CRLF -> LF`) or mode-only (`0644 -> 0755`) mutations to already-dirty files are detected alongside content/staging changes.
  3. `VerifyLeafSurfaceBounds(delta *LeafDeltaReport, allowedLeafPaths []string, allowProductionDelta bool) TopologyCheck` (`internal/gates/leaf_diff.go`): Verifies that every path in `delta.ChangedPaths` belongs to `allowedLeafPaths` (and during RED verification, that no production file outside the RED test/stub surface was mutated), returning `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` only when the leaf itself mutated an out-of-surface path after `pre_dispatch_state`.
  4. `runGateLeafDiff` (`internal/cli/cli.go`): Exposes the executable CLI adapter `gsd gate leaf-diff --capture <snapshot-file> [--json]` (persisting the snapshot to JSON, e.g., `.gsd/runtime/leaf-dispatch-<task_id>.json`) and `gsd gate leaf-diff --verify <snapshot-file> --allowed-paths <csv> [--allow-production-delta=<bool>] [--json]`.
* **TDD Verification Scenarios (`internal/gates/leaf_diff_test.go`, 3 scenarios)**:
  1. `TestLeafDiff_ParentClaimWritesBeforeSnapshotCauseZeroFalseHalts`: Simulates parent modifying `backlogit:211.015-T` and `backlogit:hooks_queue.jsonl` after `red_baseline_sha`, executes `gsd gate leaf-diff --capture` and `--verify` around a read-only leaf (`0` bytes changed by leaf), and verifies `VerifyLeafSurfaceBounds` passes with `0` `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` halts.
  2. `TestLeafDiff_LeafFurtherMutatesCallerTouchedFileFailsClosed`: If the leaf modifies even 1 additional byte, converts `CRLF -> LF`, or flips the file mode (`0644 -> 0755`) on a file *after* `CaptureLeafDispatchSnapshot`, `VerifyLeafSurfaceBounds` fails closed with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`.
  3. `TestLeafDiff_LeafMutatesDisjointForeignOrOutOfBudgetFileFailsClosed`: If the leaf modifies a file outside `allowedLeafPaths` (or deletes a preserved foreign file), `VerifyLeafSurfaceBounds` fails closed and identifies the exact offending path.
* **Rollback Safety**: Additive module in `internal/gates` and `leaf-diff` subcommand in `internal/cli/cli.go`.

#### Unit 3 (`U3`): Optimistic Concurrency (CAS), Write-Boundary LF Normalization, & Short-Lived File Locks with Exponential Backoff (Up to 3 Retries)

* **Covers**: `RSR-3`, `RSR-6a`, `HG-6`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **File Budget (3 files)**:
  * `internal/ops/atomicwrite.go`
  * `internal/ops/caswrite.go` (new)
  * `internal/ops/caswrite_test.go` (new)
* **Functions Modified / Added (4 functions)**:
  1. `NormalizeManagedTextBytes` & `AtomicWriteNormalizedText` (`internal/ops/atomicwrite.go`): Classifies `relPath` into `managed-lf`, `managed-crlf-exception` (`.bat`, `.cmd`), or `binary-raw`; strips UTF-8 BOM and normalizes `\r\n` → `\n` (preserving `CRLF` for `.bat`/`.cmd` and exact bytes for binary-raw paths) before atomic temp-write + fsync + rename; and `CaptureFilePreState(root, relPath string) (FilePreState, error)` (`internal/ops/caswrite.go`) validates workspace containment and symlink/reparse safety before snapshotting `{Exists, Size, Mode, ModTimeUnixNano, SHA256Hex, RawBytes}`.
  2. `computeBackoffDelay(retry int, randBytes func([]byte) error) time.Duration`: Computes deterministic exponential backoff for `retry ∈ {1, 2, 3}` using schedule `100ms` (retry 1), `400ms` (retry 2), `1600ms` (retry 3) (`100ms * 4^(retry-1)`) plus bounded cryptographic jitter in `[0, 50ms)`.
  3. `CASWriteWithBackoff(ctx context.Context, root, relPath string, cfg CASBackoffConfig, mutate func(pre FilePreState) ([]byte, error)) (CASWriteResult, error)`:
     * Enforces `MaxRetries = 3` (Attempt 0 initial try + up to 3 retries = at most 3 counted retries on contention, matching `MAXIMUM_RETRY_THRESHOLD = 3` in `.github/instructions/circuit-breaker.instructions.md`).
     * On each attempt: (a) captures `pre := CaptureFilePreState(root, relPath)` and runs `mutate(pre)` in memory to produce candidate bytes; (b) acquires the workspace-standard per-file lock `<dir>/.<base>.lock` via exclusive-create `acquireSharedFileLock` (`os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)`, matching `scripts/acquire_lock.sh` `set -C` and `scripts/acquire_lock.ps1` `FileMode::CreateNew`, writing `owner_digest` + `pid`/`agent`/`timestamp` metadata, returning `ErrRecordingActive` if `<dir>/.<base>.lock` already exists, and never opening, `flock`-acquiring, overwriting, or unlinking a pre-existing script-held lockfile unless this caller's capability token/inode matches); (c) **Check 1 (post-lock CAS)**: re-reads on-disk file state under lock and verifies `current.SHA256Hex == pre.SHA256Hex && current.Size == pre.Size && current.ModTimeUnixNano == pre.ModTimeUnixNano`; (d) stages and fsyncs the normalized candidate bytes (`NormalizeManagedTextBytes`) to a same-directory temp file, then performs **Check 2 (immediate pre-rename CAS)**: re-verifies `preRename := CaptureFilePreState(root, relPath)` equals `pre` (`SHA256Hex`, `Size`, `ModTimeUnixNano`) immediately prior to `os.Rename(tmpPath, targetPath)`; (e) if lock acquisition fails (`ErrRecordingActive`) or either Check 1 or Check 2 detects a concurrent modification (`ErrCASConflict`), removes any staged temp file, releases the lock (only if owned by this caller), checks `retry < 3`, sleeps `computeBackoffDelay(retry+1)` respecting `ctx.Done()`, and loops to re-read fresh `pre` state and re-run `mutate(pre)`; (f) after `os.Rename`, verifies `post.SHA256Hex == expectedSHA256` before verifying token/inode ownership and removing `<dir>/.<base>.lock`.
     * **Explicit Concurrency Scope**: Serializability is guaranteed across **cooperating writers** (that honor `<dir>/.<base>.lock`); Check 2 narrows—but cannot eliminate—the pre-rename race window against an uncooperative external editor saving between Check 2 and `os.Rename`. Where uncooperative external writes on touched files must be preserved, `U1` path-intersection ownership (`FOREIGN_FILE_OVERLAP`) and explicit operator quiescence remain required.
     * If contention persists after all 3 retries (4 total attempts: initial + 3 retries), fails closed with typed `ErrCASContentionExhausted` (`CAS_CONTENTION_EXHAUSTED`) while leaving the target file and worktree 100% intact.
  4. `CASBatchWriteWithBackoff(ctx context.Context, root string, targets []string, cfg CASBackoffConfig, mutateBatch func(pre map[string]FilePreState) (map[string][]byte, error)) error`: Deterministic lexicographically-ordered multi-file lock + two-point pre-rename CAS helper with rollback from in-memory `pre` snapshots on partial failure.
* **TDD Verification Scenarios (`internal/ops/caswrite_test.go`, 3 scenarios)**:
  1. `TestCASWriteWithBackoff_UncontendedSuccess`: Verifies Attempt 0 succeeds with `Retries: 0`, writes atomic LF-normalized content via `AtomicWriteNormalizedText` (preserving `.bat`/`.cmd` `CRLF` exceptions and binary-raw buffers), verifies post-write SHA-256, and removes `.<base>.lock`.
  2. `TestCASWriteWithBackoff_ContentionSucceedsWithinThreeRetries`: Exercises script-first / Go-second `.<base>.lock` contention on Attempt 0 (`100ms` backoff, verifying a script-created `.<base>.lock` with `owner_digest` is never overwritten or unlinked by Go while held) and a pre-Check-2 modification on Retry 1 (`400ms` backoff), verifying `mutate(pre)` is re-invoked with the updated bytes on Retry 2 and convergence succeeds with `Retries: 2` and zero lost updates.
  3. `TestCASWriteWithBackoff_ExhaustsAfterThreeRetriesFailClosed`: Injects persistent CAS/lock contention across Attempt 0 + Retries 1, 2, 3 (`100ms`, `400ms`, `1600ms`), asserts no 4th retry occurs (`Retries == 3`), returns `ErrCASContentionExhausted`, and proves the on-disk file and worktree are unmodified.
* **Rollback Safety**: Self-contained in `internal/ops/atomicwrite.go` and `internal/ops/caswrite.go`.

#### Unit 4 (`U4`): Fast (`<30s`) Non-Mutating Line-Ending Preflight Gate & `RunGateCheck` Vacuous-Test Rejection

* **Covers**: `RSR-6b`, `HG-2`, `HG-6`
* **Dependencies**: `U3` (`229.003-T`)
* **Execution Posture**: `test-first` (TDD Red → Green)
* **File Budget (3 files)**:
  * `internal/gates/core.go`
  * `internal/gates/line_endings.go` (new)
  * `internal/gates/line_endings_test.go` (new)
* **Functions Modified / Added (3 functions)**:
  1. `EvaluateLineEndingPreflight(workspace string, paths []string) (LineEndingPreflightReport, error)` (`internal/gates/line_endings.go`): Fast (`<30s` across `~1,690` files using bounded worker goroutines and `git ls-files -z --cached --others --exclude-standard`) **non-mutating** scan that reports `expected` vs `actual` line-ending class, `crlf_count`, `mixed_newline_count`, `bom_count`, and first offending byte offset per file, excluding `.gsd/worktree-baseline.json` foreign paths outside the shipment's owned set and `binary-raw` paths.
  2. `ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error` (`internal/gates/line_endings.go`): Rejects vacuous test runs (`[no tests to run]`, `testing: warning: no tests to run`, or `0` executed tests) as fail-closed errors (`VACUOUS_TEST_RUN_REFUSED`) so `[no tests]` never passes a RED or GREEN gate.
  3. `RunGateCheck` (`internal/gates/core.go:546`): Wires `ValidateNonVacuousTestRun(stdout, stderr, exitCode)` directly into test-command result evaluation in `RunGateCheck` so a zero-exit (`exitCode == 0`) test run that outputs `[no tests to run]` is marked failed (`VACUOUS_TEST_RUN_REFUSED`) rather than passing `gsd gate check`.
* **TDD Verification Scenarios (`internal/gates/line_endings_test.go`, 3 scenarios)**:
  1. `TestEvaluateLineEndingPreflight_NonMutatingRecallAndSpeed`: Seeds `CRLF`, mixed `LF`/`CRLF`, and UTF-8 BOM files alongside a `.bat` exception and a binary fixture; verifies `100%` detection accuracy, `0` bytes mutated on disk, and scan completion well under the `30s` budget.
  2. `TestValidateNonVacuousTestRun_RejectsNoTests`: Verifies `go test` output containing `[no tests to run]` with exit code `0` is rejected with `VACUOUS_TEST_RUN_REFUSED`.
  3. `TestRunGateCheck_ZeroExitVacuousTestRunFailsClosed`: Invokes `RunGateCheck` with a zero-exit test runner emitting `[no tests to run]` and verifies `RunGateCheck` fails closed with `VACUOUS_TEST_RUN_REFUSED`.
* **Rollback Safety**: Self-contained in `internal/gates/core.go` and `internal/gates/line_endings.go`.

---

### Phase 2: In-Place Review Recording, Auto-Finalized Checkpoints, & Automated Branch Sync (`U5`–`U7`)

#### Unit 5 (`U5`): Time-Boxed In-Place Plan Review Recording & Errata-Chain Retirement

* **Covers**: `RSR-3`, `RSR-4a`, `RSR-4b`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **File Budget (3 files)**:
  * `internal/ops/reviewrecord.go`
  * `internal/ops/reviewops.go`
  * `internal/ops/reviewrecord_test.go`
* **Functions Modified / Added (4 functions)**:
  1. `RecordReviewResult` (`internal/ops/reviewrecord.go`): Add support for in-place review recording mode (when `ArtifactPath == ""` or `ArtifactPath == ManifestPath` or `InPlace: true`): instead of requiring a new `docs/reviews/review-history/{slug}-plan-review-attempt-{NN}.md` file on every prose/typo edit, update the plan's `## Plan Review` section and `docs/reviews/{slug}-plan-review.md` manifest in place using `CASBatchWriteWithBackoff` (up to 3 exponential-backoff retries on lock/CAS contention), relying on Git commit history as the immutable audit trail.
  2. `RecordReviewResultSpec` (`internal/ops/reviewops.go`): Add optional `in_place` (`ParamBool`) parameter to `gsd op review record-result` and relax `artifact_path` from unconditionally required when `in_place: true` (defaulting `ArtifactPath` to `ManifestPath` in the operation handler).
  3. `ValidatePlanReviewPassBudget(manifest *ReviewManifest, verdict string) error` (`internal/ops/reviewrecord.go`): Enforce the time-boxed plan-review cap (`MaxPlanReviewPasses = 2`: Pass 1 full multi-persona pass + at most Pass 2 targeted delta pass on P0/P1 fixes). When `P0 == 0 && P1 == 0` (on Pass 1 or Pass 2), record `verdict: "PASS"` (with any P2/P3 observations recorded in the review summary / deferred to code review, never emitting a non-`PASS` `"ADVISORY"` verdict that `EvaluateHarvestAdmission` in `internal/ops/reviewvalidate.go:216-236` would reject) and transition to harvest/TDD; if P0/P1 still remain after Pass 2, return `ErrPlanReviewPassCapReached` to halt and escalate to the operator rather than spinning into Attempt 3..22.
  4. `prepareInPlaceRecording` (`internal/ops/reviewrecord.go`): Validates that neither the plan nor the review manifest contains self-referential volatile commit SHA placeholders or live worktree hashes, and prepares canonical `LF` bytes for atomic update.
* **TDD Verification Scenarios (`internal/ops/reviewrecord_test.go`, 3 scenarios)**:
  1. `TestRecordReviewResult_InPlaceUpdatesPlanAndManifestWithoutErrataFiles`: Verifies Pass 1 and Pass 2 update `docs/plans/<slug>-plan.md` and `docs/reviews/<slug>-plan-review.md` in place (including transport-level `RecordReviewResultSpec` execution with `in_place: true` and omitted `artifact_path` plus end-to-end `EvaluateHarvestAdmission` `PASS` admission) with zero `review-history/*-attempt-NN.md` files created.
  2. `TestValidatePlanReviewPassBudget_CapsAtTwoPasses`: Verifies Pass 1 (`FAIL` with P1) → Pass 2 delta (`PASS` with P2/P3 deferred) succeeds and passes `EvaluateHarvestAdmission`, while a 3rd review pass attempt is refused with `ErrPlanReviewPassCapReached`.
  3. `TestRecordReviewResult_CASBackoffRecoversFromTransientLock`: Simulates transient manifest lock contention and verifies `RecordReviewResult` succeeds within 3 exponential-backoff retries (`100ms`, `400ms`, `1600ms`).
* **Rollback Safety**: Legacy `ArtifactPath` callers in existing tests continue to work when an explicit distinct history path is supplied; reverting restores strict per-attempt file creation.

#### Unit 6 (`U6`): Checkpoint Terminal Proof Inspection & Confirmed Single-Checkpoint Finalization (`gsd checkpoint finalize-merged`)

* **Covers**: `RSR-3`, `RSR-5a`, `HG-3`, `HG-4`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **File Budget (3 files)**:
  * `internal/checkpoint/finalize.go` (new)
  * `internal/checkpoint/finalize_test.go` (new)
  * `internal/cli/checkpoint.go`
* **Functions Modified / Added (4 functions)**:
  1. `VerifyCheckpointTerminalCondition(ctx context.Context, workspace string, rec CheckpointRecord, ghRunner CommandRunner) (TerminalProof, error)` (`internal/checkpoint/finalize.go`): Checks whether an `active` checkpoint owned by `callerRole` (`stage` or `ship`) is linked to either:
     * (a) for pre-merge PR phases (`stage-pr-publication`, `plan-publication-pr-review-blocked`, `plan-publication-ci-blocked`, `plan-publication-awaiting-merge`, `pr-review-blocked`, `pr-ci-blocked`, `awaiting-pr-merge`), a GitHub PR whose state is verified `MERGED` with a two-parent P-009 `mergeCommit.oid` that is an ancestor of `origin/<baseRefName>` and has `headRefOid` as an ancestor (`git merge-base --is-ancestor`); **OR**
     * (b) for shipment/closure phases, **both** an archived shipment record in `<backlog_dir>/archive/<shipment_id>.md` (resolved via `backlogroot.Resolve(workspace, nil)` matching `internal/checkpoint/scan.go:120` across `.backlog`, `.backlogit`, and `BACKLOGIT_WORKSPACE_DIR` overrides) whose status is `shipped` or `status: archived` with `archived_status: shipped` **and** a committed operational-closure artifact `docs/closure/<shipment_id>-*-post-merge-closure.md` on `origin/<baseRefName>` with `closure_status` in `{"READY", "READY_WITH_CONDITIONS"}` and `compaction_status` in `{"done", "degraded"}` (P-020), so an interrupted post-archive / pre-closure-completion checkpoint remains `active`.
  2. `AutoFinalizeCheckpointWithCAS(ctx context.Context, workspace, callerRole, filename string, confirmed bool, proof TerminalProof) (FinalizeResult, error)` (`internal/checkpoint/finalize.go`): Requires an explicit single `filename` (basename only) and `confirmed == true` (refusing unconfirmed or batch resolution so individual confirmed recovery is never bypassed), acquires the cooperating-writer lock `.gsd/runtime/checkpoint-finalize.lock` with up to 3 exponential-backoff retries (`100ms`, `400ms`, `1600ms`), verifies `CaptureFilePreState` before terminal proof and immediately prior to invoking the portable delegate (`internal/checkpoint/create.go:49-62`) for `checkpoint resolve <filename>` + `sync`, and verifies post-delegate that `status == "resolved"` and all immutable fields (`schema_version`, `agent`, `session_id`, `phase`, `created_at`, `resume_hint`, `context`) match the pre-state snapshot (restoring the pre-state bytes via `AtomicWriteNormalizedText` and failing closed on any pre-delegate mutation, post-delegate immutable-field drift, or `rec.Agent != callerRole` mismatch; native upstream `--expected-sha256` support in `backlogit checkpoint resolve` is dispositioned as deferred upstream item `D0D3CA90`).
  3. `AutoFinalizeEligibleCheckpoints(ctx context.Context, workspace, callerRole string) ([]TerminalProof, error)` (`internal/checkpoint/finalize.go`): Strictly read-only inspector (performing zero checkpoint mutations) that scans active checkpoints for `callerRole` and returns `[]TerminalProof` for candidates satisfying `VerifyCheckpointTerminalCondition` (`gates.ClosureArtifactComplete` in `gates.ResolveClosureDir`).
  4. `runCheckpointFinalizeMerged(args []string, stdout, stderr io.Writer) int` (`internal/cli/checkpoint.go`): Exposes `gsd checkpoint finalize-merged --role <stage|ship> [--checkpoint <filename> --confirm] [--pr <n>] [--shipment <id>] [--json]` on the CLI (read-only candidate inspection when `--checkpoint` is omitted; single-checkpoint resolution only when both `--checkpoint <filename>` and `--confirm` are passed).
* **TDD Verification Scenarios (`internal/checkpoint/finalize_test.go`, 3 scenarios)**:
  1. `TestAutoFinalize_ConfirmedMergedPRResolvesNamedPublicationCheckpoint`: Verifies read-only inspection returns `TerminalProof` without mutating the checkpoint, and passing explicit `--checkpoint <filename> --confirm` resolves the named `plan-publication-pr-review-blocked` checkpoint via the portable delegate.
  2. `TestAutoFinalize_ConfirmedShippedArchiveWithClosureEvidenceResolvesNamedCheckpoint`: Verifies an explicitly selected and confirmed (`--checkpoint <filename> --confirm`) checkpoint whose `context.shipment_id` is archived `shipped` AND passes `gates.ClosureArtifactComplete` in `gates.ResolveClosureDir` is resolved across `.backlog`, `.backlogit`, and `BACKLOGIT_WORKSPACE_DIR` override fixtures.
  3. `TestAutoFinalize_RefusesUnconfirmedBatchOrInterruptedPostArchiveOrCrossRoleCheckpoints`: Verifies that omitting `--checkpoint` or `--confirm`, an active `build` checkpoint on an open PR, an archived `shipped` shipment with incomplete closure / unmet `READY_WITH_CONDITIONS` conditions, a squash-merged PR (P-009 violation), or a `stage`-owned checkpoint inspected by `ship` (P-010 role boundary) is NOT resolved and remains `active`.
* **Rollback Safety**: Additive subcommand `gsd checkpoint finalize-merged` and `internal/checkpoint/finalize.go`; `gsd checkpoint create` and `gsd checkpoint scan` are unchanged.

#### Unit 7 (`U7`): Automated Carry-Forward Branch Sync (`gsd op git sync-main`)

* **Covers**: `RSR-5b`, `HG-1`, `HG-6`
* **Dependencies**: `U1` (`229.001-T`)
* **Execution Posture**: `test-first` (TDD Red → Green)
* **File Budget (3 files)**:
  * `internal/gitops/sync_main.go` (new)
  * `internal/gitops/sync_main_test.go` (new)
  * `internal/cli/cli.go`
* **Functions Added / Modified (4 functions)**:
  1. `SyncMainWithCarryForward(ctx context.Context, workspace, defaultBranch string) ops.OperationResult` (`internal/gitops/sync_main.go`):
     * Verifies `workspaceIsRepoTop(ctx, workspace)` and validates `defaultBranch` (default `"main"`).
     * Loads the effective P-011 carry-forward set via `gates.LoadCarryForwardConfig(workspace, backlogPrefix)` (`.backlogit/stash.jsonl`, `.backlogit/archive/stash.jsonl`, `.backlogit/**`, `.gitignore`, `.gsd/config.yaml`, and committed `.gsd/carry-forward.yaml` paths) plus any stash-referenced `docs/` companion files.
     * Identifies dirty carry-forward paths in `git status --porcelain=v1 -z`. If non-empty, records their pre-stash index and working-tree canonical SHA-256 digests and runs path-scoped `git --literal-pathspecs stash push -u -m "gsd-sync-main-carry-forward" -- <dirty_carry_forward_paths...>` (leaving unrelated foreign files untouched in place).
     * Runs `git switch <defaultBranch>` and `git pull --ff-only origin <defaultBranch>`.
     * If a carry-forward stash was created, runs `git stash apply --index <stash_oid>`, verifies post-restore working-tree and index SHA-256 digests match the pre-stash snapshot, and drops `<stash_oid>` only after digest verification succeeds (retaining `<stash_oid>` in `refs/stash` on any conflict or digest mismatch so zero data is ever lost).
  2. `collectDirtyCarryForwardPaths(workspace string) ([]string, map[string]FileDigestPair, error)` (`internal/gitops/sync_main.go`): Filters `WorktreeStatus()` to dirty carry-forward paths and captures pre-stash digests.
  3. `SyncMainSpec() ops.OperationSpec` (`internal/gitops/sync_main.go`): Declares the `git` / `sync-main` operation (`gsd op git sync-main [--default-branch main] [--json]`, `MCP: false`).
  4. `registerGitOps()` (`internal/cli/cli.go:1208`): Registers `gitops.SyncMainSpec()` in `ops.DefaultRegistry()` alongside `gitops.Spec()` at the CLI composition layer (avoiding an `ops -> gitops -> ops` import cycle).
* **TDD Verification Scenarios (`internal/gitops/sync_main_test.go`, 3 scenarios)**:
  1. `TestSyncMain_StashesDirtyCarryForwardSwitchesPullsAndRestoresIndex`: On a `plan/test` branch where `.backlogit/archive/stash.jsonl` and `.backlogit/stash.jsonl` have staged+unstaged changes that would be overwritten by switching to stale local `main`, `SyncMainWithCarryForward` stashes them, switches to `main`, fast-forwards to `origin/main`, restores both index and working-tree state via `--index`, and verifies exact SHA-256 parity.
  2. `TestSyncMain_PreservesDisjointForeignFilesInPlace`: Dirty foreign files outside carry-forward that do not conflict with `main` remain in the working tree untouched across `SyncMainWithCarryForward`.
  3. `TestSyncMain_RetainsStashAndFailsClosedOnRestoreConflict`: If `origin/main` modified a carry-forward file in a conflicting way, `git stash apply --index` refusal returns `CARRY_FORWARD_RESTORE_CONFLICT` and retains the stash commit in `refs/stash` without data loss.
* **Rollback Safety**: Registered as a discrete `git sync-main` operation in `internal/gitops` and `internal/cli/cli.go:1208`; revert removes `sync_main.go` and its CLI registration line.

---

### Phase 3: Workflow Policy, Skill, and Agent Template Simplification (`U8`–`U10c`)

#### Unit 8 (`U8`): Workflow Policy Registry & Documentation Audit Simplification

* **Covers**: `RSR-1b`, `RSR-2`, `RSR-3`, `RSR-4b`, `RSR-6c`, `HG-1`..`HG-6`
* **Execution Posture**: `test-first` (contract test update → template + mirror edit)
* **File Budget (2 paired template+mirror surfaces / 4 files)**:
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `templates/instructions/shipment-documentation-audit.instructions.md.tmpl`
  * `.github/instructions/shipment-documentation-audit.instructions.md`
* **Key Changes**:
  1. **P-011 (Two-Part Clean-Tree Contract → Path-Intersection Ownership & Git-Canonical Digest Domain)**: Update P-011 in `workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` so pre-existing dirty/untracked foreign files block with `FOREIGN_FILE_OVERLAP` **only** when `task_or_shipment_touched_paths ∩ dirty_foreign_paths != ∅`. Specify that foreign/baseline digests are compared in the single Git-canonical `LF` content domain (`git hash-object`), and authorize `gsd op git sync-main` targeted carry-forward stash/restore across branch switches.
  2. **Stage → Ship Custody & Concurrency Policy**: Replace references to `workflow-custody/v1` offer/accept receipts, isolated `publication.index`, and `C1-WRITER-ACCEPTANCE` sustained process-tree writer exclusion with: (a) direct literal-pathspec commits verified by `git diff-tree --no-commit-id --name-only -r -z HEAD` subset check PLUS pre/post raw-byte SHA-256, mode (`IndexMode` and working-tree permissions/type), and existence verification on all non-target dirty paths (halting fail-closed if a pre-commit hook mutated any non-target dirty file), and (b) `CASWriteWithBackoff` (short-lived file lock + pre/post SHA-256 CAS + exponential backoff with up to 3 retries: `100ms`, `400ms`, `1600ms` for cooperating writers).
  3. **Anti-Self-Referential Volatility Rule (`templates/instructions/shipment-documentation-audit.instructions.md.tmpl` & `.github/instructions/shipment-documentation-audit.instructions.md` Category 3 & 5)**: Explicitly prohibit requiring committed Markdown files (plans, reviews, compound learnings, closure records, backlog items) to cite volatile self-referential counts (total repo/allowlist file counts, own commit SHAs, or live worktree hashes).
* **Verification Scenarios (2 scenarios)**:
  1. `go test -count=1 ./internal/verifyworkspace/...`: Confirms template-to-mirror render parity across both `workflow-policies.md(.tmpl)` and `shipment-documentation-audit.instructions.md(.tmpl)` (including `TestAuditInstructionExistsWithParity` in `shipment_documentation_audit_contract_test.go`).
  2. `gsd gate line-endings`: Confirms 0 `CRLF` or BOM bytes in all 4 modified policy/instruction files.
* **Rollback Safety**: Atomic template + installed mirror commit; revert restores previous policy prose.

#### Unit 9a (`U9a`): Time-Boxed & In-Place `plan-review` Skill Simplification

* **Covers**: `RSR-4a`, `RSR-4b`
* **Execution Posture**: `test-first` (contract check → template + mirror edit)
* **File Budget (2 files)**:
  * `templates/skills/plan-review/SKILL.md.tmpl`
  * `.github/skills/plan-review/SKILL.md`
* **Key Changes**:
  1. **Time-Boxed 2-Pass Cap (`MaxPlanReviewPasses = 2`)**: Update `Workflow` Step 4 and Step 5 in `plan-review` so a plan undergoes **at most 1 full multi-persona review pass + at most 1 targeted delta pass** on P0/P1 fixes before freezing planning and transitioning to `harvest` / TDD. When `P0 == 0 && P1 == 0`, record `verdict: "PASS"` (with any P2/P3 observations recorded in-place as advisory notes or deferred to code review) so `EvaluateHarvestAdmission` (`verdict == "PASS"`) admits the plan to harvest, never triggering a 3rd plan-review pass.
  2. **In-Place Updates Over Errata Chains**: Update Step 5 (`Record the Review`) to record the review summary and manifest in place (`gsd op review record-result --in-place` / updating `## Plan Review` on the plan and `docs/reviews/{slug}-plan-review.md` on the branch) rather than generating append-only `docs/reviews/review-history/{slug}-plan-review-attempt-{NN}.md` files for prose/typo iterations.
  3. **No Volatile Self-Citations**: Instruct reviewers under `Scope Boundary Auditor` and `Constitution Reviewer` never to request self-referential file-count denominators, own-commit SHAs, or live worktree hashes in plans.
* **Verification Scenarios (2 scenarios)**:
  1. `go test -count=1 -run 'TestVerifyWorkspace|TestRender' ./internal/verifyworkspace/...`: Verifies exact template/mirror parity and frontmatter conformity.
  2. `go test -count=1 ./internal/ops/...`: Verifies review recorder contract tests pass with in-place mode.
* **Rollback Safety**: Paired template + mirror edit; single-commit revert.

#### Unit 9b (`U9b`): `pr-lifecycle` Post-Merge Auto-Finalization & Return-to-`main` Handoff

* **Covers**: `RSR-5a`, `RSR-5b`, `HG-3`, `HG-5`
* **Execution Posture**: `test-first` (contract check → template + mirror edit)
* **File Budget (2 files)**:
  * `templates/skills/pr-lifecycle/SKILL.md.tmpl`
  * `.github/skills/pr-lifecycle/SKILL.md`
* **Key Changes**:
  1. **Step 6 Confirmed Single-Checkpoint Finalization**: Immediately after `gh pr merge --merge` succeeds and `state == "MERGED"` (with two-parent `mergeCommit.oid`) is confirmed, when an explicit single checkpoint has been selected and confirmed (`--checkpoint <filename> --confirm`), invoke `gsd checkpoint finalize-merged --role <calling_role> --checkpoint <filename> --confirm --pr <pr_number>` to resolve that named PR-phase checkpoint; without `--checkpoint` and `--confirm`, `gsd checkpoint finalize-merged` runs in strictly read-only inspection mode.
  2. **Step 6 Branch Transition Distinction (Plan/Staging PRs vs. Ship Implementation PRs)**: Clarify Step 6 item 2 so that while Ship implementation PRs (`feat/*`, non-staging `chore/*`) proceed to Ship's `post-merge/` closure branch, **plan-publication and staging PRs** (`plan/*`, `chore/stage-*`) automatically invoke `gsd op git sync-main` to stash dirty carry-forward files, switch back to `main` (`<DEFAULT_BRANCH>`), fast-forward `main` to `origin/main`, and restore carry-forward state with `--index`.
* **Verification Scenarios (2 scenarios)**:
  1. `go test -count=1 -run 'TestVerifyWorkspace|TestRender' ./internal/verifyworkspace/...`: Verifies template-to-mirror parity for `pr-lifecycle`.
  2. `go test -count=1 ./internal/gitops/... ./internal/checkpoint/...`: Verifies the referenced CLI/op commands match registered specs.
* **Rollback Safety**: Paired template + mirror edit; single-commit revert.

#### Unit 10a (`U10a`): Stage Agent Simplification (`_stage.agent.md` & Template)

* **Covers**: `RSR-2`, `RSR-4a`, `RSR-5a`, `HG-4`
* **Execution Posture**: `test-first` (contract test update → template + mirror edit)
* **File Budget (2 files)**:
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
* **Key Changes**:
  1. **Direct Pathspec Commits + Git Tree Diff + Non-Target Raw Digest Verification (`RSR-2`)**: Replace `workflow-custody/v1` preview/offer receipt ceremony with direct literal-pathspec commits (`git --literal-pathspecs add -- <stage_paths>` and `git --literal-pathspecs commit -F <msg_file> -- <stage_paths>`) verified by checking that `git diff-tree --no-commit-id --name-only -r -z HEAD` is a subset of `<stage_paths>`, non-target `git status --porcelain=v1 -z` entries are unchanged, AND pre/post raw-byte SHA-256, mode (`IndexMode` and working-tree permissions/type), and existence states on all non-target dirty paths are identical (halting fail-closed if a pre-commit hook mutated any non-target dirty file).
  2. **Time-Boxed Plan Review (`RSR-4a`)**: Update Stage Step 3 (`plan-review` gate) to enforce the 1 multi-persona pass + at most 1 delta pass cap (`MaxPlanReviewPasses = 2`) and in-place plan/manifest updates.
  3. **Confirmed Single-Checkpoint Finalization (`RSR-5a`)**: Preserve Stage Step 0's individual single-checkpoint selection and operator-confirmation recovery contract while using read-only `gsd checkpoint finalize-merged --role stage` to inspect terminal merge/closure proof and `gsd checkpoint finalize-merged --role stage --checkpoint <filename> --confirm` only after explicit single-checkpoint selection and confirmation.
* **Verification Scenarios (2 scenarios)**:
  1. `go test -count=1 ./internal/verifyworkspace/...`: Verifies `_stage.agent.md` template/mirror parity, tool scope, and stage harvest/sizing contracts.
  2. `go test -count=1 ./internal/modelrouting/...`: Verifies Stage frontmatter and model routing integrity.
* **Rollback Safety**: Paired template + mirror edit; single-commit revert.

#### Unit 10b (`U10b`): Ship Agent Simplification (`_ship.agent.md` & Template)

* **Covers**: `RSR-1a`, `RSR-1b`, `RSR-1c`, `RSR-2`, `RSR-5a`, `RSR-6b`, `HG-1`..`HG-6`
* **Execution Posture**: `test-first` (contract test update → template + mirror edit)
* **File Budget (2 files)**:
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
* **Key Changes**:
  1. **Non-Mutating `pre_claim` & Explicit `--capture-baseline` (`RSR-1a`, `RSR-1b`)**: Update Ship Step 0.5 so read-only `pre_claim` classification runs never mutate `.gsd/worktree-baseline.json`, and baseline capture uses `--capture-baseline` once at authoritative claim time under path-intersection ownership (`task_or_shipment_touched_paths ∩ dirty_foreign_paths == ∅`).
  2. **Two-Point Leaf Diffing in Task Loop (`RSR-1c`)**: Update Ship Step 2 so `pre_dispatch_state` is captured via `gsd gate leaf-diff --capture` *after* task claim (`move_item` / `WORK_STARTED`), docs-route baseline, and `telemetry begin` writes complete and immediately before leaf execution, and post-leaf verification checks `pre_dispatch_state -> post_leaf_state` via `gsd gate leaf-diff --verify`.
  3. **Retire `workflow-custody/v1` Accept & Isolated Index Plumbing (`RSR-2`)**: Replace `custody accept` and `os.MkdirTemp` `publication.index` steps with direct literal-pathspec commit + `git diff-tree --no-commit-id --name-only -r -z HEAD` verification + pre/post raw-byte SHA-256, mode, and existence verification on non-target dirty paths.
  4. **Fast `<30s` Line-Ending Preflight (`RSR-6b`) & Confirmed Single-Checkpoint Finalization (`RSR-5a`)**: Run `gsd gate line-endings` before full-suite `go test ./...` or `review` in Step 2/Step 3, and preserve Ship Step 0's individual single-checkpoint selection and operator-confirmation recovery contract while supporting read-only `gsd checkpoint finalize-merged --role ship` candidate inspection and `gsd checkpoint finalize-merged --role ship --checkpoint <filename> --confirm` for an explicitly selected and confirmed checkpoint.
* **Verification Scenarios (2 scenarios)**:
  1. `go test -count=1 ./internal/verifyworkspace/... ./internal/harnesssurfaces/... ./internal/shipmentclose/...`: Verifies Ship template/mirror parity and recovery/activation anchors.
  2. `go test -count=1 ./internal/gitops/...`: Verifies Ship branch consumption contracts.
* **Rollback Safety**: Paired template + mirror edit; single-commit revert.

#### Unit 10c (`U10c`): Orchestrator Agent Simplification (`_orchestrator.agent.md` & Template)

* **Covers**: `RSR-1a`, `RSR-2`, `RSR-5a`, `RSR-5b`, `HG-1`, `HG-4`
* **Execution Posture**: `test-first` (contract test update → template + mirror edit)
* **File Budget (2 files)**:
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
* **Key Changes**:
  1. **Step 0.0b Read-Only Terminal Proof Inspection (`RSR-5a`)**: Preserve Step 0.0b's single-checkpoint selection, operator confirmation, and owner-exclusive routing contract while using read-only `gsd checkpoint finalize-merged --role <stage|ship>` (without `--checkpoint`) to surface terminal merge/closure proof alongside active checkpoint candidates for confirmed owner resolution.
  2. **Step 0 / Activation Preflight Side-Effect-Free Guarantee (`RSR-1a`)**: Document that `gsd gate pipeline-topology --mode agent --shipment {id} --phase pre_claim --json` in Step 0 item `2b` and P-017 Activation Preflight is 100% read-only and never writes `.gsd/worktree-baseline.json`.
  3. **Step 1.5 Automated Branch Sync (`RSR-5b`) & Pathspec Publication (`RSR-2`)**: After any staging/plan PR merges (both standard and dark-mode Step 1.5 paths), require running `gsd op git sync-main` so dirty carry-forward files (`.backlogit/stash.jsonl`, `.backlogit/archive/stash.jsonl`, `.gsd/carry-forward.yaml` paths) are automatically stashed, local `main` is checked out and fast-forwarded to `origin/main`, and carry-forward state is restored with `--index` before Step 2 routes to Ship.
* **Verification Scenarios (2 scenarios)**:
  1. `go test -count=1 ./internal/verifyworkspace/...`: Verifies Orchestrator template/mirror parity and frontmatter/tool-scope contracts.
  2. `go test -count=1 ./internal/cli/...`: Verifies topology branch and CLI integration tests pass.
* **Rollback Safety**: Paired template + mirror edit; single-commit revert.

---

## Dependency Graph

The implementation units form an acyclic directed graph (DAG) organized into three waves:

```text
Wave 1 (Core Go Gate & Normalization Foundations):
  U3 (CAS + Write-boundary LF normalization + Short-lived file locks with 3 retries)
  U4 (Fast <30s line-ending preflight + RunGateCheck vacuous-test rejection) <-- depends on U3
  U1 (Side-effect-free pre_claim + Path-intersection + line-endings CLI)     <-- depends on U4
  U2 (Two-point leaf diffing + gsd gate leaf-diff CLI adapter)               <-- depends on U1

Wave 2 (Go Consumers of Wave 1 CAS, Normalization, & CLI):
  U5 (Time-boxed in-place plan review recording)       <-- depends on U3, U4
  U6 (Checkpoint auto-finalization: finalize-merged)   <-- depends on U3, U4
  U7 (Automated carry-forward branch sync: sync-main)  <-- depends on U1, U2

Wave 3 (Policy, Skill, and Agent Templates + Installed Mirrors):
  U8   (Workflow policies & doc audit instructions)    <-- depends on U1, U3, U5
  U9a  (plan-review skill template + mirror)           <-- depends on U5, U8
  U9b  (pr-lifecycle skill template + mirror)          <-- depends on U6, U7, U8
  U10a (_stage agent template + mirror)                <-- depends on U8, U9a
  U10b (_ship agent template + mirror)                 <-- depends on U1, U2, U4, U6, U8, U9b
  U10c (_orchestrator agent template + mirror)         <-- depends on U1, U6, U7, U8, U9b
```

No circular dependencies exist across any units.

---

## Decisions and Rationale

1. **Exponential Backoff with Up to 3 Retries (`100ms`, `400ms`, `1600ms` + `[0, 50ms)` Jitter) Instead of Single Retry or Process-Tree Quiescence (`RSR-3`)**:
   * *Decision*: Replace `C1-WRITER-ACCEPTANCE` sustained process-tree writer exclusion with file-scoped CAS + short-lived OS locks and an exponential backoff loop capped at 3 retries (`Attempt 0` initial try + `Retry 1` at `100ms`, `Retry 2` at `400ms`, `Retry 3` at `1600ms` plus bounded `[0, 50ms)` cryptographic jitter).
   * *Rationale*: Background IDE language servers (`gopls`), Git status monitors, or concurrent read/index probes typically hold file handles or update metadata for `50ms`–`800ms`. A single immediate retry can still collide with a `300ms` background flush, whereas `100ms` → `400ms` → `1600ms` (total wait `~2.1s` max) bridges transient workstation contention while strictly respecting `MAXIMUM_RETRY_THRESHOLD = 3` in `.github/instructions/circuit-breaker.instructions.md`. Re-reading `FilePreState` and re-running the in-memory transform before each retry guarantees serializable updates and zero lost writes.

2. **Path-Intersection Ownership Over Whole-Worktree Byte Freezing (`RSR-1b`)**:
   * *Decision*: Block with `FOREIGN_FILE_OVERLAP` if and only if `task_or_shipment_touched_paths ∩ dirty_foreign_paths != ∅`.
   * *Rationale*: When an operator has unrelated work-in-progress or diagnostic files outside the shipment's File Budget, freezing the entire worktree forces constant manual baseline recaptures or stashing. As long as Stage and Ship stage/commit exclusively via explicit literal pathspecs (`git --literal-pathspecs add/commit -- <owned_paths>`) and verify via `git diff-tree` and two-point leaf diffs that disjoint foreign paths were never touched, disjoint dirty files cannot leak into commits or corrupt task execution.

3. **Two-Point Leaf Diffing (`pre_dispatch_state` → `post_leaf_state`) (`RSR-1c`)**:
   * *Decision*: Keep `red_baseline_sha` for commit-history provenance, but evaluate leaf file-mutation bounds against a snapshot taken *immediately before leaf dispatch* (`pre_dispatch_state`, after parent claim/comment/telemetry writes finish).
   * *Rationale*: Directly resolves the `211.015-T` (`U2i`) failure documented in `EF9402A4`, where parent claim writes to `backlogit:211.015-T` and `backlogit:hooks_queue.jsonl` caused a read-only leaf (`0` bytes changed) to fail with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`.

4. **Single Git-Canonical (`LF`) Digest Domain + Write-Boundary Normalization (`RSR-6`)**:
   * *Decision*: Normalize all managed text writes to `LF` + UTF-8 no-BOM at the `internal/ops/atomicwrite.go` boundary (with explicit `.bat`/`.cmd` `CRLF` exception) and compare foreign/baseline digests in the Git-canonical `LF` domain.
   * *Rationale*: Eliminates both root causes of Windows `CRLF` friction: (a) tools writing `CRLF` JSON/YAML/Markdown files that fail repo linters after a 40-minute test suite, and (b) `worktreeFileDigest` (`CRLF`) disagreeing with `indexFileDigest` (`LF`) under `core.autocrlf=true`.

---

## Risks and Caveats

| Risk | Severity | Mitigation |
|---|---|---|
| **Template / Installed Mirror Drift During Phase 3 Rollout** | High | Every template unit (`U8`, `U9a`, `U9b`, `U10a`, `U10b`, `U10c`) pairs the `templates/**.tmpl` file with its `.github/**` installed mirror in the same atomic commit and runs `go test ./internal/verifyworkspace/...` before completion. |
| **Existing Anchor Tests Pinning Legacy Custody or Recovery Prose** | Medium | In `U10b` and `U10c`, inspect `internal/harnesssurfaces/ship_harness_activation_test.go` and `internal/shipmentclose/ship_recovery_state_machine_test.go` so updated recovery/custody prose preserves required safety anchors (owner-exclusive recovery, fail-closed quarantine scan, P-014 merge gate). |
| **Carry-Forward Stash Restore Conflict When `origin/main` Modified the Same Line of `stash.jsonl`** | Medium | `SyncMainWithCarryForward` (`U7`) uses `git stash apply --index <stash_oid>` (never `git stash pop`), verifies post-apply digests, and retains `<stash_oid>` in `refs/stash` while failing closed with `CARRY_FORWARD_RESTORE_CONFLICT` if a merge conflict occurs, guaranteeing zero data loss. |
| **Persistent External Lock Holding Target File Beyond 3 Exponential Retries (`~2.1s`)** | Low | `CASWriteWithBackoff` (`U3`) aborts cleanly before a 4th retry, removes any owned transient temp file, leaves the original file untouched, and returns `CAS_CONTENTION_EXHAUSTED` for circuit-breaker logging. |

---

## Plan Hardening Signals

* **public API, schema, or contract change**: **Present** — modifies `gsd gate pipeline-topology` (`pre_claim` read-only contract and path-intersection cleanliness rules), adds `gsd gate line-endings`, adds `gsd checkpoint finalize-merged`, adds `gsd op git sync-main`, and updates P-011 / Stage / Ship / Orchestrator workflow contracts.
* **security, auth, permission, or compliance-sensitive behavior**: **Present** — modifies worktree containment/cleanliness gates, file-locking/CAS concurrency primitives, and automatic checkpoint finalization rules (`HG-4` role boundaries and `HG-3` merge-commit ancestry proofs must remain fail-closed).
* **migration, backfill, destructive data/config action, or irreversible step**: **Absent** — all operations are non-destructive; `git stash apply --index` retains the stash ref on conflict, and `CASWriteWithBackoff` preserves target files intact on contention.
* **external integration, operator checkpoint, or external dependency**: **Present** — `gsd checkpoint finalize-merged` queries GitHub PR merge state (`gh pr view`) and local Git ancestry (`git merge-base --is-ancestor`).
* **high runtime, rollout, or rollback risk**: **Present** — self-hosting dogfood rollout updates both Go gate implementations and the active `.github/` agent/skill definitions.

Requires plan hardening: yes

### Plan Hardening (`strict-safety` & P-006 Guardrails)

| Action ID | `ProposedAction` Summary & Targets | `ActionRisk` | Rollback & Containment Guardrail | Verification Gate |
|---|---|---|---|---|
| `PA-1` | Remove implicit baseline write from `pre_claim` without `--capture-baseline` and switch `WorktreeCleanlinessCheck` to path-intersection ownership (`internal/cli/cli.go`, `internal/gates/worktree.go`). | `moderate` | `--capture-baseline` remains available for explicit claim-time capture; cross-shipment non-terminal baselines still refuse overwrite (`BASELINE_SHIPMENT_MISMATCH`); revert of `U1` restores prior behavior. | `go test -count=1 ./internal/cli/... ./internal/gates/...` |
| `PA-2` | Implement `CASWriteWithBackoff` (Attempt 0 + up to 3 exponential retries: `100ms`, `400ms`, `1600ms` + `[0, 50ms)` jitter) in `internal/ops/caswrite.go`. | `moderate` | All writes use same-directory temp file + fsync + atomic rename (`AtomicWriteNormalizedText`); symlink/reparse leaves are rejected via `FILE_FLAG_OPEN_REPARSE_POINT` / `O_NOFOLLOW`; failure after retry 3 leaves original file untouched. | `go test -count=1 -run TestCASWriteWithBackoff ./internal/ops/...` |
| `PA-3` | Inspect terminal merge/closure proof and finalize explicitly selected and confirmed checkpoints in `gsd checkpoint finalize-merged` (`internal/checkpoint/finalize.go`), and automate carry-forward branch sync in `gsd op git sync-main` (`internal/gitops/sync_main.go`). | `high` | Checkpoint finalization requires explicit `--checkpoint <filename> --confirm`, verified `MERGED` state + two-parent `mergeCommit.oid` ancestry (`P-009`) + matching `callerRole` (`P-010`) or archived `shipped` status with complete closure evidence; `sync-main` uses path-scoped `git stash push` and retains `stash_oid` on any `--index` apply conflict. | `go test -count=1 ./internal/checkpoint/... ./internal/gitops/...` |
| `PA-4` | Retire `workflow-custody/v1` and `C1-WRITER-ACCEPTANCE` across policy, skill, and agent templates + mirrors (`U8`–`U10c`). | `moderate` | Ship template and `.github/` mirror pairs atomically; preserve all 6 Hard Gates (`HG-1`..`HG-6`). | `go test -count=1 ./internal/verifyworkspace/...` |

---

## Runtime Verification and Closure

| Unit(s) | Changed Runtime Surface | Pre-Merge Runtime Verification Probe | Operational Closure Evidence (`READY` Criteria) |
|---|---|---|---|
| `U1`, `U2` | CLI: `gsd gate pipeline-topology` & leaf delta verifier (`internal/cli`, `internal/gates`) | Run `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` on a worktree with disjoint dirty foreign files; confirm exit `0`, zero modifications to `.gsd/worktree-baseline.json`, and `0` false `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` halts after caller claim writes. | Healthy signal: `pre_claim` probe latency `<2s` with `0` baseline mutations; rollback trigger: any false-negative on overlapping `ownedPaths ∩ dirtyForeignPaths`. |
| `U3`, `U5` | CLI/MCP Op: `gsd op review record-result` & `CASWriteWithBackoff` (`internal/ops`) | Run `go test -race -count=1 ./internal/ops/...` exercising concurrent lock/CAS contention across 3 exponential retries (`100ms`, `400ms`, `1600ms`) and in-place review recording. | Healthy signal: `0` torn writes or stale `.cas.lock` files; `plan-review` completes within `<= 2` passes with zero `review-history/*-attempt-NN.md` errata files for prose edits. |
| `U4` | CLI Gate: `gsd gate line-endings` & `AtomicWriteNormalizedText` (`internal/gates`, `internal/ops`) | Run `gsd gate line-endings --json` across the full repository (`~1,690` files); confirm non-mutating scan completes in `<30s` with `0` unexpected `CRLF` or UTF-8 BOM findings and non-vacuous test runner enforcement. | Healthy signal: preflight execution `<30s`, `0` full-suite test reruns caused by `CRLF` drift. |
| `U6`, `U7` | CLI: `gsd checkpoint finalize-merged` & `gsd op git sync-main` (`internal/checkpoint`, `internal/gitops`) | Execute hermetic integration tests verifying confirmed single-checkpoint post-merge resolution (`--checkpoint <filename> --confirm`) and `plan/*` → `main` branch transition with dirty `.backlogit/stash.jsonl` and `.backlogit/archive/stash.jsonl` preserved via `--index`. | Healthy signal: confirmed named checkpoint resolves cleanly after PR merge and automatic return to synchronized `main` without manual `git stash` intervention. |
| `U8`–`U10c` | Installed `.github/` policies, skills, and agents + `templates/` mirrors | Run `go test -count=1 ./internal/verifyworkspace/... ./internal/harnesssurfaces/... ./internal/shipmentclose/...` and `markdownlint`. | Healthy signal: `100%` template-to-mirror checksum parity, `0` unresolved `<VARIABLE>` placeholder tokens, and all 6 Hard Gates (`HG-1`..`HG-6`) active. |

---

## Plan Review

```text
dispatch_mode: single-agent-declared-degradation
decision: PASS
```

* **Manifest Authority**: `docs/reviews/2026-11-08-pragmatic-workflow-simplification-plan-review.md` (`latest_attempt: 1`, `plan_revision: 1`, `verdict: PASS`)
* **Immutable Review Artifact**:
  * Attempt 1 (`plan_revision: 1`, `verdict: PASS`): `docs/reviews/review-history/2026-11-08-pragmatic-workflow-simplification-plan-review-attempt-01.md`
* **Hardening Requirement (P-006)**: Required (`Requires plan hardening: yes`) and satisfied (`### Plan Hardening` present with `PA-1`..`PA-4` `strict-safety` classifications, rollback guardrails, and verification gates).
* **Persona Coverage (Attempt 1 — Declared Single-Agent Rubric Pass)**: All 7 selected personas covered inline (`Constitution Reviewer`, `Python / Go Reviewer`, `Scope Boundary Auditor`, `Learnings Researcher`, `Architecture Strategist`, `Agent-Native Parity Reviewer`, `Security Lens Reviewer`) — 0 P0, 0 P1, 0 P2, 1 P3 advisory (`P3-1`: explicit `--literal-pathspecs` flag on `git stash push` in `U7`, applied in place).
* **Gate Admission**: `HARVEST_ADMITTED` (`verdict: PASS` at `plan_revision: 1`).

