---
title: "Close receipt gate: membership at HEAD and lifecycle carry-forward"
description: "Deliberation for the last prerequisite of PR #149 (shipment 260-S): make the in-branch close receipt precheck accept a shipment whose membership and lifecycle records were committed after the last code commit, without weakening File Budget traceability."
topic: "internal/workflow close precheck: historical File Budget union and post-anchor carry-forward"
depth: "standard"
decision_status: "decided"
revision: 2
decided_at_utc: "2026-12-23T21:30:00Z"
source_stash_id: "32F1F054"
shipment_id: "260-S"
plan_id: "close-receipt-membership-lifecycle"
promoted_to: "docs/plans/2026-12-23-close-receipt-membership-lifecycle-plan.md"
linked_artifacts:
  - "docs/product-specs/2026-12-23-close-receipt-membership-lifecycle-spec.md"
  - "docs/plans/2026-12-23-close-receipt-membership-lifecycle-plan.md"
  - "docs/reviews/close-receipt-membership-lifecycle-plan-review.md"
  - "docs/memory/2026-12-23/close-gate-stage-intake.md"
  - "docs/closure/259-S-251-F-closure.md"
tags:
  - "260-S"
  - "close-bundle"
  - "gate"
---

# Close Receipt Gate: Membership at HEAD and Lifecycle Carry-Forward

## Problem Frame

`gsd shipment close-bundle --shipment 260-S --feature 252-F --in-branch --anchor-sha
d40bd436... --allow-cascade ...` exits 2 before any mutation:
`pre-close review receipt eligibility: review-fix commit changes path
internal/testgraph/testgraph.go outside the shipment File Budget`. The Stage
read-only analysis (2026-12-23) traced two defects in
`precheckInBranchWorkflowReviewReceipt` and a third one that the same precheck
reaches immediately afterwards. All three are gate defects, not implementation
defects in the shipment.

## Verified Evidence

- **B1: membership is resolved at the anchor.**
  `validateWorkflowReviewReceiptRequest` (`internal/workflow/lineage.go`, about
  lines 928-964) builds the allowed set with
  `workflowShipmentHistoricalOwnedPathUnion` (about 1386-1423). It reads the
  member list of the shipment record **at the anchor commit**
  (`workflowHistoricalShipmentManifestIDsContext`, about 1433-1470) and each
  member's File Budget at that commit (`workspace.go:135-163`). At `d40bd43` the
  committed `260-S.md` lists only 252-F and 252.001-T. The 253 task files exist at
  that commit (from `de00f9b`), but the membership edit stayed uncommitted until
  Ship's lifecycle commit `8327301`, which is after the code commits.
- **B2: post-anchor `.backlogit` lifecycle paths are rejected.** After the receipt
  check, the precheck (lineage.go about 1002-1038) requires every path changed
  between the anchor and HEAD to be validated prose or one of the two
  `stash.jsonl` files. `isWorkflowPureProsePath` (`hygiene.go:233-255`) rejects
  every `.backlogit/` path, and the committed-path list uses `--no-renames`
  (`workspace.go:234`), so a queue-to-archive move is a deletion (working-tree
  mode empty) plus an addition. Lifecycle commits after the anchor changed
  `queue/252-F.md`, `queue/260-S.md`, the six `queue->archive` task moves and
  `archive/253-F.md`.
- **B3: a committed Stage checkpoint resolve is also post-anchor.**
  `.backlogit/checkpoints/checkpoint-20261221-212037.json` (`39c9c23`, status
  flip only) is non-Markdown under `.backlogit/` and would be rejected next.
- **Observed lifecycle diffs** (anchor queue file versus HEAD archive file) change
  `status`, `updated_at`, top-level `dependencies` and `labels`, appended body
  text and `custom_fields.scheduler_baseline_claim`; none changes `## File
  Budget`.
- **Precedent:** 259-S passed the same check because its anchor changed only the
  two budgeted files of the sole member present at that commit
  (`docs/closure/259-S-251-F-closure.md`). The pre-PR lineage uses a different,
  current-membership union (`lineage.go` about 1232-1243), so pre-PR accepts what
  the close precheck rejects.
- `--reanchor-in-branch` is a post-close refresh (needs prior close evidence, a
  closure record and an archived shipment) and still re-runs the same validation;
  standalone `cascade-close` skips the receipt check but also the lease,
  approval and in-branch evidence shape, and combined mode would reject its
  output. Neither is a route.

## Options Considered

| Option | Verdict |
| --- | --- |
| A. Fix the gate as a small lineage inside this shipment, last prerequisite (selected) | Legitimate; the only sanctioned way to close 260-S. |
| B. `--reanchor-in-branch` | Rejected: requires an already-closed shipment; re-runs the same validation. |
| C. Empty or marker commit as anchor | Rejected: not sanctioned; an anchor must be code-affecting. |
| D. Standalone `cascade-close --sha` | Rejected: bypasses lease, approval, audit and in-branch evidence; combined mode rejects the result. |
| E. Operator-owned deviation with a scratch-patched binary | Fallback only, with explicit P-005 approval. |

## Decisions

**D1. Membership at the precheck HEAD (task T-A).** Members come from the 260-S
manifest at the **membership reference** (the HEAD the precheck already
resolves). A member task contributes to the union under one of two conditions: it is
also listed in the manifest at the anchor (existing treatment: queue or archive record
at the anchor), or it is listed only at the reference and its record at the anchor is
a regular file under `queue/` (not `archive/`) with a non-terminal status. Its File
Budget is read **at the anchor**. A member that fails both is excluded, never an
error. The
existing rule "at least one task member" is kept after exclusion. When the
membership reference is empty the legacy behavior (manifest at the fix commit)
is unchanged. `recordInBranchWorkflowReviewReceipt` resolves HEAD itself so both
validation call sites agree.

*Anti-laundering rationale.* A budget must have been written before the code it
excuses: the budget is read at the anchor, and a member listed only after the
anchor must be a still-open **queue** record (not archive, non-terminal status)
that existed at the anchor. A later manifest edit can therefore recognize only an
open task with a planned budget that pre-dated the commit; it cannot attach archived
or finished work, and it cannot create a budget. This is weaker than the old rule
(a listing committed before the code); the residual power is that a pre-existing
open task's budget can be recognized after the fact, which the review of manifest
edits and the closure evidence (members, budgets, anchor) are meant to catch.

**D2. Lifecycle carry-forward (task T-B).** For each post-anchor changed path under
`.backlogit/queue/` or `.backlogit/archive/`, evaluate by **item ID**, pairing a
queue deletion with the archive addition:

- the item must exist (queue or archive) at the anchor **and** at HEAD as a regular
  file (a new item created after the anchor is rejected);
- the normalized File Budget path list (`parseWorkflowFileBudget`) must be equal at
  the anchor and at HEAD; no File Budget on both sides (features, the shipment
  record) counts as equal, one-sided presence is refused;
- `custom_fields.allowed_files`, when present, must be equal; `artifact_type` and
  `id` must be unchanged.

Everything else that lifecycle legitimately changes (status, `updated_at`,
dependencies, labels, appended body text, `custom_fields.scheduler_baseline_claim`,
shipment `custom_fields.items`) is allowed. All other `.backlogit/` paths stay
rejected except the existing two `stash.jsonl` files and D3.

*Operator-wording adjustment (decision for the operator, recommended default
taken).* The operator's wording was "do not touch `## File Budget` or
`custom_fields`". Observed real lifecycle commits add
`custom_fields.scheduler_baseline_claim` (252-F, 252.001-T) and change the
shipment `custom_fields.items`, so a blanket `custom_fields` ban would still reject
a legitimate close. The plan protects the budget-bearing fields instead
(`## File Budget`, `allowed_files`). Veto this and the close cannot pass.

**D3. Stage checkpoint files (task T-B, necessary for the close).**
`.backlogit/checkpoints/checkpoint-<date>-<time>.json` direct-child regular files
are allowed post-anchor carry-forward when they are at most 1 MiB at HEAD and valid
JSON objects with `schema_version` 1 and string `agent` and `status` (deliberate
hardening; the observed need is one status flip). This is outside the literal
"queue|archive" scope, but without it the already-committed checkpoint-212037 flip
blocks the close permanently (decision for the operator, recommended yes).

**D4. Sequencing.** Two serial tasks; both edit `internal/workflow/lineage.go`.
Stage creates the new covering feature under 260-S, moves it queued to active
(legal path), harvests the tasks and **commits the membership before Ship's code**.
No edges to the archived tasks; the new tasks are the last code. Because the fixed
gate matters only at close time, T-A and T-B finish with the existing `.bin/gsd.exe`
(which already carries the testgraph fix); after T-B Ship rebuilds `.bin/gsd.exe`
from the post-T-B HEAD, records the SHA-256, takes the new last-code-affecting head
(T-B's final code commit), runs pre-PR on it and closes with the rebuilt binary.

**D5. Scope.** No SKILL.md or template change in these tasks (a template edit needs
the installed mirror under render-self and widens the budget; it moves to the
runbook follow-on, stash `32F1F054`). Anything else found goes to stash under P-021
C2: the standalone `cascade-close` gate bypass, the pre-PR versus close union
inconsistency, and the dry-run skip of the receipt precheck are recorded in
`32F1F054`.

## Stage-Side Contributing Cause

Stage's `de00f9b` left `260-S.md` out of its commit because the file mixed Ship's
lifecycle edits with Stage's membership edit, so the committed manifest lagged the
code. The mid-flight amendment protocol (commit membership before code, activate the
covering feature, record the amended budget) is captured in `32F1F054`.

## Risks

- The anchor changes: Ship must re-run pre-PR and hosted CI on the new
  last-code-affecting head.
- The fix is exercised by the rebuilt binary only at close; a defect would show up
  there. Mitigation: tests for each as-of and carry-forward case, including
  real-shaped lifecycle diffs.
- D2 and D3 widen what the precheck accepts after the anchor; each rule is limited
  by the equality checks above.

## Out of Scope

Rewriting history, reanchor semantics, `cascade-close` hardening, the SKILL.md note,
the lighter review tier, and any change to receipt schemas or File Budget parsing.
