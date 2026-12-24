---
title: "Close-receipt membership and lifecycle gate fix: Stage intake and Ship handoff"
description: "Stage cycle for the last prerequisite of PR #149 in shipment 260-S: two serial gate-fix tasks (254.001-T, 254.002-T) under the active covering feature 254-F, reviewed PASS at attempt 2."
doc_type: memory
created_at: "2026-12-23T21:45:00Z"
shipment_id: "260-S"
task_id: "254-F"
stage_phase: harvested-and-assembled
stash_id: "32F1F054"
plan_id: "close-receipt-membership-lifecycle"
---

# Close-Receipt Membership and Lifecycle Gate Fix: Stage Cycle

## Outcome

- Review: attempt 1 FAIL (0 P0, 2 P1: File Budget equality undefined for items without a
  section; post-hoc manifest laundering), attempt 2 PASS (0 P0, 0 P1) at plan revision 2.
- Feature `254-F` (active) with tasks `254.001-T` (S/medium) and `254.002-T` (M/medium,
  blocked by `254.001-T`), all members of the active shipment `260-S`. Size composition
  `unsized: 0`; `gsd harness resolve` reports HARNESS_READY.
- Decision `docs/decisions/2026-12-23-close-receipt-membership-lifecycle-deliberation.md`,
  spec `docs/product-specs/2026-12-23-close-receipt-membership-lifecycle-spec.md`, plan
  `docs/plans/2026-12-23-close-receipt-membership-lifecycle-plan.md`, review manifest
  `docs/reviews/close-receipt-membership-lifecycle-plan-review.md`.
- Stash `32F1F054` was widened (mid-flight amendment protocol, lighter review tier,
  runbook, `cascade-close` bypass, pre-PR versus close union inconsistency, `--dry-run`
  skipping the receipt gate). It stays active; the SKILL.md note is deferred to it.

## Adjustable defaults (operator wording deviations)

- D2: the carry-forward protects `## File Budget` and `custom_fields.allowed_files`
  instead of banning every `custom_fields` change, because real lifecycle commits add
  `scheduler_baseline_claim` and change shipment `items`.
- D3: Stage checkpoint JSON under `.backlogit/checkpoints/` is admitted (direct child,
  at most 1 MiB, object with `schema_version` 1), because commit `39c9c23` already
  carries a checkpoint flip after the anchor.

## Ship handoff

1. Continue shipment 260-S (the same Ship session and lease; Stage does not touch it).
2. Claim `254.001-T`, then `254.002-T`, on the existing rebuilt `.bin/gsd.exe`. Both use
   a leaf snapshot, saw_red then green_after_red for the named tests, and a narrow
   `--since` task-finish. No Backlogit or checkpoint writes between snapshot and task-finish.
3. After `254.002-T`, rebuild once (`go build -o .bin/gsd.exe ./cmd/gsd`) and record the
   SHA-256.
4. The new last-code-affecting head is `254.002-T`'s final code commit. Re-run pre-PR and
   hosted CI on it; hosted CI re-runs on the pushed head.
5. Refresh the stale classify-only evidence with `--classify-only --replace-pre-close`
   (a destructive approval) using the rebuilt binary; a `--dry-run` preview does not
   exercise the receipt gate.
6. Close with the rebuilt binary (`close-bundle --in-branch`) at the new anchor.
7. Not authorized without a separate operator decision: push, ready, merge, cascade-close.
