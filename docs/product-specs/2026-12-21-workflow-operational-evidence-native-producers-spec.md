---
title: "Cooperative native-producer evidence for workflow operational deltas: requirements"
description: "Superseding requirements for separating workflow operational evidence from task deliverable budgets under operator Option A."
doc_type: spec
status: decided
created_at: "2026-12-21T05:37:00Z"
source_shipment_id: "260-S"
source_task_id: "252.001-T"
source_session_id: "53bacaa7-74ec-4077-a646-81238246c231"
source_head: "5b2052ec1d0df0876ad9739427ad15d69f5f1488"
stash_id: "5C59FB86"
supersedes_spec: "docs/product-specs/2026-12-21-workflow-operational-budget-intake.md"
decision_record: "docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md"
implementation_authorized: false
---

# Workflow Operational Evidence: Superseding Requirements

## Outcome and Boundaries

A task's deliverable File Budget stays immutable and distinct from the
operational evidence a Stage or Ship controller legitimately produces while
that task runs (guarded checkpoints, task logs, lifecycle queue state, receipts
and contained persistent runtime state). One shared, closed classifier accounts
for operational deltas at pre-commit, task-finish, receipt reuse, pre-PR and
Stage disposition. Authority is **cooperative**: it is derived from the active
lease role/session/phase, exact shipment/task/path state and canonical producer
validators, not from authenticating the invoker.

This document defines requirements only. It authorizes **no implementation**:
code, tests and templates are written later by Ship, after a reviewed plan is
harvested and the shipment is claimed. Stage runs no builds, tests or linters.

The prior intake spec
`docs/product-specs/2026-12-21-workflow-operational-budget-intake.md` and its
prior plan are preserved immutable history. This spec supersedes only the
changed items: **R3, AC4 and D10** (see the decision record). R1, R2, R4-R9,
AC1-AC3, AC5-AC7 and D1-D9 carry forward verbatim.

The selected Git-fixture task keeps exactly
`internal/gates/branch_binding.go` and `internal/gates/branch_binding_test.go`.
Its source commit is `5b2052ec1d0df0876ad9739427ad15d69f5f1488`; baseline is
`ba092c02ee243de9850c8000f0a2a7578db4a0c4`; the immutable leaf snapshot is
`.gsd/runtime/tmp/260-S-252.001-T-leaf.json`. No claim, rebaseline, waiver,
branch/worktree, second shipment, PR or release is part of this spec.

## Requirements (changed and restated)

| ID | Requirement |
|---|---|
| R1 | Deliverable ownership and operational evidence are distinct; no operational path becomes a File Budget passenger. |
| R2 | Authority derives from the lease role/session/phase, the permitted operation, the configured backlog root and exact shipment/task identity. A path suffix alone never authorizes. |
| R3 (changed) | Controller-only categories are accepted only when a canonical producer validator recognizes the exact path class and state and the lease role/session/phase permit the operation; invalid, wrong-identity, malformed, unclaimed and unknown-class evidence is refused. Leaf containment is the explicit edit-only worker dispatch contract plus strict before/after state verification. **No invoker authentication is built or claimed**, so a well-formed write by the wrong actor is the stated residual limit. |
| R4 | Foreign state (Part B baseline digests, other sessions' checkpoints) is preserved by exact bytes, existence and mode. |
| R5 | Containment, shape and identity are validated; unknown, duplicate, ambiguous or missing evidence fails closed with named paths and reasons. `enforce_session_per_shipment=false` fails closed for this classification. |
| R6 | One classifier is applied at pre-commit, ordinary task-finish and the historical route; receipt consumers recompute the historical task chain at pre-PR and reuse. Stage disposition is consumed only by the historical route. |
| R7 | Product ownership digests stay separate from operational evidence; historical v1 snapshots and receipts are read-only and never silently upgraded. |
| R8 | Stage, Ship and build-feature (the dispatched worker contract and the changed `leaf-diff`/`task-finish` flow) responsibilities are defined by the operation matrix in the plan without expanding to unrelated agents. |
| R9 | The historical 260-S / 252.001-T window is accounted exactly: the original task commit, every Stage and repair commit and every operational artifact map once, with no hidden, dropped, rebaselined or widened budget (AC8). |

## Failure-First Acceptance Criteria

Every criterion must be written as a failing native test first (Ship runs the
tests; Stage runs none) and must use canonical producers, not hand-built bytes,
for the "valid" side.

| ID | Assertion | Failure-first / pass condition |
|---|---|---|
| AC1 | Capture a task baseline; produce a valid Ship checkpoint (guarded `checkpoint create`) and a valid task-log entry through canonical producers; commit only the two deliverable files; run native `task-finish`. | Today: `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` on the checkpoint and `.backlogit/logs/<task>.jsonl`. After: receipt written with no File Budget edit, rebaseline or waiver. |
| AC2 | Repeat with an unexpected code/doc path, an unknown operational file, a wrong-session checkpoint, a wrong-task log, a wrong-role or wrong-phase lease, and a missing lease. | Each fails before any success receipt with the exact path and reason; evidence that is malformed, non-canonical, unclaimed, of an unknown class, or under the wrong agent, session or shipment fails. A well-formed write by the wrong actor is not detectable and is the stated residual limit. |
| AC3 | Snapshot a foreign checkpoint or Part B file; modify, delete or chmod it while current-session artifacts are legitimate. | Foreign mutation is refused; unchanged foreign paths pass; category membership cannot hide it. |
| AC4 (changed) | Run each code-enforced operation-matrix row (2 is documentation-only; 4, 5, 6, 7, 8 are code-enforced) with its allowed lease role/phase, then with a crossing role/phase/session, with `enforce_session_per_shipment=false`, and with a duplicate or ambiguous class on one path. | Allowed rows pass; every crossing fails closed. Budget-only deltas keep the strict path even when enforcement is off. **Not asserted:** that a hostile same-user process, or a leaf inheriting the controller's `GSD_SESSION_ID`, is detected; the tests and docs state this limit. |
| AC5 | Tamper with a producer record, task/shipment identity, accounting digest or deliverable digest after approval; recheck receipt reuse and pre-PR. | Stale or tampered evidence is refused; File Budget stays immutable. |
| AC6 | Configured contained backlog root, malformed/outside paths, symlink/reparse paths and tracked/untracked/ignored observation cases. | Valid roots work with no hard-coded `.backlogit`; escapes fail. |
| AC7 | Read the preserved v1 snapshot (`git-index-status-and-backlog-jsonl/v1`) and v1 task receipts. | Read-only in-memory adaptation; source bytes unchanged; unsupported evidence yields an explicit disposition. The adapter never claims it observed `.gsd/runtime`. |
| AC8 (historical) | For 260-S/252.001-T only: original commit `5b2052e` verified against the v1 snapshot; every later first-parent commit mapped exactly once. | Missing, duplicate, merged, unmapped or reordered commits fail; success writes one v2 task receipt with distinct `task_head_sha` and `verified_candidate_head_sha`. |

## Operator Decisions

Exactly one operator decision was required by this staging cycle and has been
**made**: *accept Option A (cooperative native-producer contract with the stated
residual limit)*. It is recorded in the decision record dated 2026-12-21. No
further operator decision blocks plan authoring. Review-gate outcomes and any
residual-risk dispositions are reported after review, not pre-decided here.

## Related Work

`33FF1749` (allowed_files migration), `A92174A4` (review-fix commit hygiene),
`21CEFF44` and sandbox/retention work remain unselected and unchanged.
Learnings consulted:
`docs/compound/workflow-issues/post-plan-merge-branch-handoff-2026-11-07.md`
(carry-forward Part A/Part B custody; targeted, not blanket, state handling) and
`docs/compound/2026-05-05-multi-phase-skill-scope-matrix.md`.
