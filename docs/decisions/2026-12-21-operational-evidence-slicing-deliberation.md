---
title: "Slicing the operational-evidence repair into three plan lineages"
description: "Route-2 decision: decompose the unreviewable 18-unit operational-evidence plan into three materially distinct slices, each with its own plan lineage and review budget, under the committed Option A parent contract."
topic: "Operational-evidence repair: slicing and root cause"
depth: "standard"
decision_status: "decided"
promoted_to: "plan (Slice 1 review budget exhausted: FAIL; no harvest)"
decided_at_utc: "2026-12-21T20:10:00Z"
parent_decision: "docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md"
parent_spec: "docs/product-specs/2026-12-21-workflow-operational-evidence-native-producers-spec.md"
supersedes_decision: "docs/decisions/2026-12-21-plan-review-pass-extension-grant-deliberation.md"
predecessor_plan: "docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md"
predecessor_review: "docs/reviews/workflow-operational-evidence-native-producers-plan-review.md"
source_stash_id: "5C59FB86"
linked_artifacts:
  - "docs/plans/2026-12-21-operational-evidence-slice-1-unblock-plan.md"
tags:
  - "operational-evidence"
  - "slicing"
  - "260-S"
---

# Slicing the Operational-Evidence Repair into Three Plan Lineages

## Why This Record Exists

The operator chose route 2 ("a successor plan since the original plan clearly was
insufficient") and then approved three recommendations ("I agree with all three
suggestions", 2026-12-21T12:07 -08:00). This record captures the route, the slice
boundaries, the acceptance-criteria allocation and the honest limits. It is a real
decomposition, **not a cap evasion**: the predecessor plan
`workflow-operational-evidence-native-producers` (18 units) failed attempt 2 with
0 P0 / 5 P1 at the two-attempt cap (`internal/review/reviewrecord.go:64-75`), and
the work was too broad to review within two passes. The review cap is untouched and
no review-grant capability is built.

## Preserved Predecessor History (immutable, never edited)

* `docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md`
  revision 2 and its manifest
  `docs/reviews/workflow-operational-evidence-native-producers-plan-review.md`
  (attempt 1 FAIL, 10 P1; attempt 2 FAIL, 0 P0 / 5 P1).
* `docs/plans/2026-12-21-workflow-operational-budgets-plan.md` revision 3 and its
  manifest (attempt 2 FAIL, 0 P0 / 3 P1).
* The Option A parent decision and spec above stay the governing contract:
  cooperative native-producer evidence, no invoker authentication,
  `enforce_session_per_shipment` must be true for this classification.

## Root Cause (verified this session)

The gap surfaced in Ship but is a latent platform defect. Commit `a99358e`
(2026-12-18, "enforce the Backlogit write boundary in Ship, leaf verification and
verify-workspace") made leaf verification reject every Backlogit-storage write
between snapshot and task-finish (`internal/gates/leaf_diff.go`
`addLeafBacklogPaths` and `VerifyLeafSurfaceBounds`), with no carve-out for the
controller's own interruption and recovery records. Fast-path tasks (259-S) never
write in that window. The 252.001-T timeline (PST): claim 17:22-17:23, leaf snapshot
17:55:23, task commit `5b2052e` at 17:55:50, Ship log comment 18:13:15, Ship
checkpoint `checkpoint-20261221-021704.json` phase `task-finish-blocked`, later
Ship checkpoints `024811` and `025718` phase `stage-disposition-required`. That is
consistent with (inference, not verified from Ship's transcript) Ship correctly
recording a blocker and the retry then tripping over its own recovery records.
Stage's handoff has no dry run of the Ship gate chain, so no plan could have
predicted this. Unresolved for Ship: the workspace `.bin/gsd.exe` versus source
(snapshot scope v1 against the loader requirement `git-index-status-and-backlog/v3`).

## Decision: Three Slices, One Parent Contract

| Slice | Scope | Where it lands |
|---|---|---|
| 1 (`operational-evidence-slice-1-unblock`) | The minimum that lets Ship finish `252.001-T` without rebaselining, widening its two-file File Budget or rewriting the v1 snapshot: read-only v1 adapter, a historical-window classifier, the producer validators the window genuinely needs, the Stage disposition record, the exact 260-S / 252.001-T historical route, the v2 task receipt and its consumers, pre-PR chain recomputation | Active shipment `260-S`, as prerequisite tasks; the last Slice-1 task blocks `252.001-T` |
| 2 | Generalize to the ordinary task-finish path and `gsd gate leaf-diff --verify` (matrix rows 5 and 6), the shared classifier facade, ordinary-mode authority, `allowed_files`-free identity flags, remaining class generalization | Later shipment; deferred stash entry only |
| 3 | Stage, Ship and build-feature documentation and templates (matrix rows 2, 3, 9, 10, the steady-state rule, the worker contract) | Later shipment; deferred stash entry only |

Each slice is its own plan lineage with its own two-pass review budget. Slices 2
and 3 are captured now as deferred stash entries only. No second shipment, branch
or worktree is created.

## Acceptance-Criteria Allocation (parent spec AC1-AC8)

| Parent AC | Slice 1 | Slice 2 | Slice 3 |
|---|---|---|---|
| AC1 ordinary task-finish with operational evidence | not in scope | owner | doc text only |
| AC2 invalid evidence refused | historical window | ordinary path | docs |
| AC3 foreign state preserved | historical window | ordinary path | n/a |
| AC4 matrix rows | rows 1, 4, 7, 8 (rows 5 and 6 deferred; rows 2, 3, 9, 10 are documentation-only) | rows 5, 6 | rows 2, 3, 9, 10 text |
| AC5 tamper after approval | owner | extend | n/a |
| AC6 configured root, containment | validators (containment) | CLI-facing | n/a |
| AC7 v1 snapshot and receipts read-only | owner | n/a | n/a |
| AC8 historical 260-S / 252.001-T | owner | n/a | n/a |

## Allocation of the Five Attempt-2 P1s

| P1 | Slice | Resolution location |
|---|---|---|
| P1-A `harvest_ids` and admitted producer-touched IDs | 1 | Stage disposition record schema; V-QUEUE and V-LOG admission |
| P1-B Stage-record branch of V-CHECKPOINT | 1 | V-CHECKPOINT validator |
| P1-C one exact `paths_sha256` preimage plus golden vector | 1 | Stage disposition record and V-STAGE-COMMIT |
| P1-D steady-state rule versus bootstrap-only rule | 3 owns the permanent template text; Slice 1 states the bootstrap-only discipline in the Ship handoff and keeps the permanent text out of scope | Slice 3 plan; Slice 1 handoff notes |
| P1-E U12 file-budget overflow | 1 (dedicated file per unit, high-complexity accounting split) | Slice 1 unit budgets |

## Honest Limits

* Evidence stays cooperative. No invoker authentication is built or claimed; a
  well-formed write by the wrong actor is not detected.
* Slice 1 repairs only the recovery of `252.001-T`. Until Slice 2 lands, ordinary
  tasks that write Backlogit state between snapshot and task-finish keep failing
  today's strict check, so the bootstrap discipline (no controller write between
  snapshot capture and task-finish) remains required for Ship.
* The predecessor FAIL records remain the audit history. Nothing here edits or
  re-records them.

## Operator Decision Remaining

The route and the three recommendations were approved and executed. Slice 1 then used both
review passes of its own lineage (`operational-evidence-slice-1-unblock`): attempt 1 (revision 1,
digest `40db21ae...`) FAIL with 0 P0 / 3 P1, attempt 2 (revision 2, digest
`f5ab354faf383f140bf0f074f99f1585b3fb4082b2cd163bac2bb88e422de7f0`) FAIL with 0 P0 / 4 P1
(see `docs/reviews/operational-evidence-slice-1-unblock-plan-review.md`). All three attempt-1 P1s were
confirmed resolved; the four attempt-2 P1s are new (pin not threaded through U13/U14/U17/U18; raw-SHA
clean-at-HEAD signal unusable under `core.autocrlf`; v1-to-v3 directory observation deltas
unclassified; runbook order versus `final_commit_paths`). Nothing was harvested and shipment 260-S is
unchanged.

**Operator decision now required:** how to continue. A further genuinely distinct decomposition is
possible (for example splitting the pin and receipt consumers, the v1 adapter, and the commit-level
validators into separate lineages, each carrying the P1 and P2 dispositions from the manifest), or the
operator may choose a different disposition for the 252.001-T block. This record does not authorize a
third pass, a rename or copy of Slice 1, or any change to the review cap.
