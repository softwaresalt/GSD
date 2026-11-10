---
title: "Compacted Session Memory: 236-S / 229-F — Pragmatic Workflow Simplification"
description: "Compacted Stage + Ship session memory for Shipment 236-S (Feature 229-F, tasks 229.001-T..229.013-T; source stash DEF97955)"
doc_type: memory
date: 2026-11-10T02:13:00Z
shipment_id: "236-S"
feature_id: "229-F"
source_memories:
  - "docs/archive/memory/2026-11-09-stage-236-s-pragmatic-workflow-simplification.md"
  - "docs/archive/memory/2026-11-10-236-s-ship-closure.md"
---

# Compacted Memory: `236-S` / `229-F` (`DEF97955`)

* **Scope & Supersession**: Shipment `236-S` (`229-F`, tasks `229.001-T`..`229.013-T` / `U1`..`U10c`) superseded held `235-S` (`228-F`, `hold:def97955`) per operator Option 1 selection on `2026-11-08` while preserving unrelated holds (`233-S`, `234-S`).
* **Delivered Capabilities (`RSR-1`..`RSR-6`, preserving `HG-1`..`HG-6`)**:
  1. **RSR-1 (`U1`, `U2`, `U8`, `U10b`, `U10c`)**: Side-effect-free `pre_claim` probes without `--capture-baseline`, path-intersection ownership (`EvaluatePathIntersectionOwnership`, `FOREIGN_FILE_OVERLAP` only when `ownedPaths ∩ dirtyForeignPaths != ∅`), and two-point leaf diffing (`pre_dispatch_state -> post_leaf_state` via `gsd gate leaf-diff`).
  2. **RSR-2 (`U8`, `U10a`, `U10b`, `U10c`)**: Direct literal-pathspec custody (`git --literal-pathspecs add/commit`) verified via `git diff-tree --no-commit-id --name-only -r -z HEAD` subset check and pre/post raw-byte SHA-256, mode, and existence verification on non-target dirty paths.
  3. **RSR-3 (`U3`, `U5`, `U6`, `U8`)**: Cooperating-writer `CASWriteWithBackoff` / `CASBatchWriteWithBackoff` with up to 3 exponential-backoff retries (`100ms`, `400ms`, `1600ms` + `[0, 50ms)` jitter).
  4. **RSR-4 (`U5`, `U8`, `U9a`, `U10a`)**: Time-boxed 2-pass plan review (`MaxPlanReviewPasses = 2`), in-place plan/manifest recording (`gsd op review record-result --in-place`), and prohibition of volatile self-referential counts/hashes in committed Markdown.
  5. **RSR-5 (`U6`, `U7`, `U9b`, `U10a`, `U10b`, `U10c`)**: Read-only checkpoint terminal-proof inspection and confirmed single-checkpoint finalization (`gsd checkpoint finalize-merged --role <stage|ship> [--checkpoint <filename> --confirm]`), plus automated carry-forward branch sync (`gsd op git sync-main --default-branch <branch>`).
  6. **RSR-6 (`U1`, `U3`, `U4`, `U8`, `U10b`)**: Write-boundary `LF` + UTF-8 no-BOM normalization (`AtomicWriteNormalizedText`), `<30s` non-mutating newline/encoding preflight (`gsd gate line-endings`) with vacuous-test-run rejection (`ValidateNonVacuousTestRun`), and single Git-canonical `LF` digest domain (`canonicalGitBlobDigest`).
* **Merge & Closure**: Merged in PR #76 (`16c63f74d66fbe9a6226c2744a21470845affd82`); closed in `docs/closure/236-S-229-F-post-merge-closure.md` (`READY`, `compaction_status: done`). Deferred follow-up: `D0D3CA90` (historical reference `21B5E77E` was recorded as not present in `.backlogit/stash.jsonl` in `checkpoint-20261109-214845.json`).
