---
title: "Deliberation: Stage Intake-Hygiene EOF Newline Correction for Historical Checkpoint Compatibility Spec (A6A83F8B)"
description: "Mandatory P-021 C6 deliberation for DEFERRED SCOPE EXPANSION stash entry A6A83F8B: append the missing terminal LF (0x0A) to Stage-owned docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md without harvesting a task into shipment 251-S."
doc_type: "decision"
source: "docs/decisions/2026-12-01-checkpoint-spec-eof-newline-deliberation.md"
date: "2026-12-01"
status: "decided"
decision_status: "decided"
promoted_to: "intake-hygiene-direct"
agent: "stage"
source_stash:
  - "A6A83F8B"
related_stash:
  - "39B23187"
linked_artifacts:
  - "docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md"
tags:
  - "deliberation"
  - "p-021"
  - "p-011"
  - "line-endings"
  - "stage-hygiene"
  - "251-s"
---

# Deliberation: Stage Intake-Hygiene EOF Newline Correction for Historical Checkpoint Compatibility Spec (A6A83F8B)

## Problem Frame & P-021 C6 Triage

During shipment `251-S` (`244-F`, single-binary install bootstrap) on branch `feat/single-binary-install-bootstrap`, `gsd gate line-endings --base main --json` exited `1` at observed revision `195e57b915b2700766dd8f23b4e57a5abb64d82f` with `missing_eof_newline_count: 1` on `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` (originally carried forward by `d4e0fe5`).

Under `P-021 C1` and `P-010`, Ship left the unrelated Stage-owned product specification untouched and recorded `DEFERRED SCOPE EXPANSION` stash entry `A6A83F8B` (`STAGE-251S-CHECKPOINT-SPEC-EOF`). Per `P-021 C6`, every `DEFERRED SCOPE EXPANSION` entry must enter Stage deliberation regardless of size or mechanical simplicity before disposition.

## Options Evaluated

1. **Option 1 — Direct Stage intake-hygiene correction without harvesting into `251-S` (Selected)**: Append the single missing trailing `LF` (`0x0A`, UTF-8 without BOM, `0` CR bytes) to `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`, record this deliberation artifact, archive `A6A83F8B`, and keep `39B23187` active in the stash.
2. **Option 2 — Harvest a repair task into shipment `251-S` (Rejected)**: `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` is a Stage-owned companion specification carried forward under `P-011` for future intake `39B23187`, not part of the `251-S` / `244-F` single-binary install contract. Injecting a task into `251-S` would mix unrelated feature contracts and needlessly mutate an active Ship-leased shipment.
3. **Option 3 — Defer repair until `39B23187` is staged (Rejected)**: Because `d4e0fe5` already resides in the `main..feat/single-binary-install-bootstrap` diff range, leaving the missing terminal newline in place continues to fail `gsd gate line-endings --base main --json` and blocks `251-S` gate convergence.

## Decision & Boundary Verification

Stage adopts **Option 1**:

* **Intake-hygiene correction**: Append the single missing trailing `LF` (`0x0A`) to Stage-owned `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`, preserving UTF-8 no-BOM encoding and `0` CR bytes.
* **No task harvest into `251-S`**: No backlog feature, task, or shipment manifest change is emitted; `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` remains Stage-owned companion documentation carried forward under `P-011` for active stash entry `39B23187`.
* **Stash lifecycle**: Archive only `A6A83F8B` upon completion; leave `39B23187` and all other active stash entries untouched for future Stage triage.
* **Ownership & worktree isolation (`P-010` / `P-011`)**: Leave Ship's active checkpoint (`.backlogit/checkpoints/checkpoint-20261201-220157.json`) and session lease (`.gsd/runtime/`) untouched, create no active Stage checkpoint, and stage/commit exclusively the four Stage-owned paths via literal pathspecs without touching the six foreign `references/*` submodule gitlinks.
