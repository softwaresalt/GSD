---
title: "Stage Session Memory: 227-S / 220-F — CAP-1 Closure-Condition Lifecycle & Core gsd Ship/Reconcile Template Alignment"
description: "Stage session memory for Batch 3 of 4 (CAP-1) dark-mode staging into Shipment 227-S and Feature 220-F"
doc_type: memory
date: 2026-10-30T02:34:00Z
agent: stage
shipment_id: "227-S"
feature_id: "220-F"
---

# Stage Session Memory: `227-S` / `220-F` (`CAP-1`)

## Session Summary

* **Mode**: `DARK_MODE_ACTIVE` (P-017, Batch 3 of 4 — `CAP-1`)
* **Resolved Route (P-013.5)**: `stage` -> `gemini-4-argon` / `google` / `high` / `long_context`
* **Deliberation Artifact**: `docs/decisions/2026-10-30-closure-condition-lifecycle-and-template-alignment-deliberation.md`
* **Implementation Plan**: `docs/plans/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan.md` (`plan_id: "closure-condition-lifecycle-and-template-alignment"`, `revision: 1`, `requires_plan_hardening: "yes"`, `plan_hardening_status: "hardened"`)
* **Plan Review Manifest & Attempt**:
  * `docs/reviews/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan-review.md` (`verdict: PASS`)
  * `docs/reviews/review-history/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan-review-attempt-01.md`

## Harvested Hierarchy (`227-S` / `220-F`)

* **Shipment**: `227-S` (`priority: "high"`, `status: "queued"`, depends on `226-S` via `blocks` edge; NOT labeled `dag-root`)
* **Covering Feature**: `220-F` — `CAP-1: Closure-Condition Lifecycle & Core gsd Ship/Reconcile Template Alignment`
* **Tasks**:
  1. `220.001-T` (`harness-surface:harness-architect`, `size: M`, `complexity: medium`): Implement closure-condition validator, corpus linter, and open-condition scanner in `internal/gates/` (`9DC3BFCF` P6, `FD5BE5EA` P2, `E9595107` P4, `3E1939FD` P5)
  2. `220.002-T` (`harness-surface:none`, `size: M`, `complexity: medium`, depends on `220.001-T`): Align `operational-closure` skill, mirror, and `170-S` closure frontmatter for P2/P6, `merge_commit_sha`, and disposition advisories (`FD5BE5EA`, `9DC3BFCF`, `072B7DF6` Item 6, `3B43CE5A`)
  3. `220.003-T` (`harness-surface:none`, `size: M`, `complexity: medium`, depends on `220.002-T`): Align `shipment-reconcile` skill and `workflow-policies` for `LOCK_TOKEN`, Post-Mode `HALT` ordering, and P-015 invariants (`184EA051`, `072B7DF6` Items 1 & 5, `5C870EB2` Item 3, `AF0CC40E`, `46A985E5`, `9D8C4949`, `E5951CCC`)
  4. `220.004-T` (`harness-surface:none`, `size: M`, `complexity: medium`, depends on `220.002-T`, `220.003-T`): Align Ship agent template and mirror for P2 open-condition items, `cascade-close` approval separation, P-018 dark-mode PASS, and `mode:post` closure tasks (`FD5BE5EA`, `072B7DF6` Items 2 & 4, `5C870EB2` Items 1–2, `FD85BC61`, `72676271`)
  5. `220.005-T` (`harness-surface:none`, `size: M`, `complexity: low`, depends on `220.001-T`..`220.004-T`): Align Orchestrator Step 0 open-condition surfacing, Stage Step 5.5 predecessor check, and `harness-manifest` checksums (`E9595107` P4, `3E1939FD` P5, `072B7DF6` Item 2.3, `5C870EB2` Item 2, `F2D11D61`)

## Gate Verdicts & Archival

* **Resolver Preflight (`gsd harness resolve --workspace . --shipment 227-S --json`)**: `HARNESS_READY` (`exit_code: 0`, `reason_code: ALL_SURFACES_PRESENT`)
* **Size-Composition Gate (`SHIP-8`, `ah-stage-sizing-v1`)**: `PASS` (`unsized: 0`, `histogram: {"M": 5}`)
* **Archived Stash Entries (15)**: `FD5BE5EA`, `E9595107`, `3E1939FD`, `9DC3BFCF`, `F2D11D61`, `072B7DF6`, `5C870EB2`, `FD85BC61`, `72676271`, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, `E5951CCC`

## Next Steps

* Proceed to Stage Batch 4 of 4 or Ship execution of `225-S` -> `226-S` -> `227-S`.
