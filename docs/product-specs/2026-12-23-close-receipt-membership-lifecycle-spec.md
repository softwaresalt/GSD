---
title: "Close receipt gate: requirements and acceptance checks"
description: "Requirements and failure-first acceptance checks for the membership-at-HEAD and lifecycle carry-forward fix of the in-branch close receipt precheck."
doc_type: spec
status: decided
revision: 2
created_at: "2026-12-23T21:35:00Z"
source_shipment_id: "260-S"
stash_id: "32F1F054"
decision_record: "docs/decisions/2026-12-23-close-receipt-membership-lifecycle-deliberation.md"
implementation_authorized: false
---

# Close Receipt Gate: Requirements and Acceptance Checks

## Outcome and Boundaries

`gsd shipment close-bundle --in-branch` accepts a combined-mode shipment whose
membership and lifecycle records were committed after the last code commit, while
every code path changed by the anchor stays traceable to a File Budget that existed
at the anchor. This document defines requirements only and authorizes **no
implementation**. Stage runs no builds or tests. Receipt schemas, File Budget
parsing, reanchor, `cascade-close` and templates are unchanged.

## Requirements

- **R1 (T-A)** The shipment member list is read at the precheck HEAD. A member also
  listed at the anchor keeps the existing treatment. A member listed only at HEAD
  counts only if its record at the anchor is a regular file under `queue/` (not
  `archive/`) with a non-terminal status; its File Budget is read at the anchor.
  Absent or ineligible members are excluded, not errors; at least one task member
  must remain; an empty membership reference keeps the legacy
  manifest-at-fix-commit behavior.
- **R2 (T-A)** Both validation call sites (the precheck and
  `recordInBranchWorkflowReviewReceipt`) use the same HEAD reference.
- **R3 (T-A)** A path outside the union at the anchor is still rejected with
  `outside the shipment File Budget`, including a budget widened after the anchor.
- **R4 (T-B)** Post-anchor `.backlogit/queue|archive` changes are accepted per item ID
  only when the item exists at the anchor and at HEAD as a regular file (mode 100644)
  with a pattern-matched ID, a direct-child `.md` path and frontmatter `id` equal to
  the filename ID; the normalized File Budget path list that `parseWorkflowFileBudget`
  returns is equal on both sides (absent on both sides is equal, one-sided presence is
  refused); `custom_fields.allowed_files` deep-equals when present (one-sided presence
  refused); `artifact_type` is unchanged; a queue deletion plus an archive addition is
  one move.
- **R5 (T-B)** Other lifecycle fields may change (status, `updated_at`,
  dependencies, labels, body text, `custom_fields.scheduler_baseline_claim`,
  shipment `custom_fields.items`).
- **R6 (T-B)** `.backlogit/checkpoints/checkpoint-*.json`, a direct-child regular file
  of at most 1 MiB at HEAD whose JSON top level is an object with `schema_version`
  1 and string `agent` and `status`, is accepted.
- **R7 (T-B)** Every other `.backlogit/` path, non-prose path, and any item absent
  at the anchor stays rejected; the existing prose and `stash.jsonl` rules are
  unchanged.
- **R8** No change to `internal/gates`, receipt schema `1.0.0`, `close_bundle.go`,
  `session`, or `252.001-T`'s budget.

## Acceptance Checks (failure-first)

Each check records `saw_red` against a compiling scaffold or the unmodified code
(a real failing assertion, never a compiler error or synthetic receipt) before
implementation, and `green_after_red` afterward. Ship runs the commands; Stage runs
none. Temporary storage stays under the ignored `.gsd/runtime/tmp`. Go `-run`
patterns use plain `|`; Ship confirms at least one `--- PASS` per filter.

| ID | Requirement | Check |
| --- | --- | --- |
| AC1 | R1 | command C-A1: anchor changes an owned path of a task whose file exists at the anchor but which is in the manifest only at HEAD: accepted; unmodified code rejects |
| AC2 | R1, R3 | command C-A2: a task created after the anchor, or a budget widened after the anchor, does not excuse the anchor delta: rejected |
| AC3 | R1, R2 | command C-A3: empty membership reference keeps legacy behavior; no task members after exclusion is an error; precheck and record agree |
| AC4 | R4, R5 | command C-B1: real-shaped queue-to-archive moves, `scheduler_baseline_claim` and shipment items changes are accepted through `precheckInBranchWorkflowReviewReceipt` |
| AC5 | R4, R7 | command C-B2: a `## File Budget` edit, an `allowed_files` edit, an item absent at the anchor and an unrelated `.backlogit/` path are each rejected |
| AC6 | R6 | command C-B3: checkpoint JSON accepted; oversized or non-object JSON rejected |
| AC7 | R8 | `git diff --name-only <base>..HEAD -- internal/gates internal/session internal/shipmentclose` prints nothing |

### Commands (Ship runs)

```text
C-A1  go test -count=1 -v ./internal/workflow -run 'TestCloseReceiptMembershipResolvesAtPrecheckHead|TestCloseReceiptMembershipOutOfBudgetStillRejected'
C-A2  go test -count=1 -v ./internal/workflow -run 'TestCloseReceiptMembershipExcludesTasksAbsentAtAnchor|TestCloseReceiptMembershipExcludesArchivedOrTerminalTaskAddedAfterAnchor|TestCloseReceiptMembershipKeepsAnchorBudget'
C-A3  go test -count=1 -v ./internal/workflow -run 'TestCloseReceiptMembershipEmptyRefKeepsLegacyBehavior|TestCloseReceiptMembershipRequiresTaskMember|TestCloseReceiptMembershipRecordMatchesPrecheck'
C-B1  go test -count=1 -v ./internal/workflow -run 'TestCarryForwardAllowsQueueToArchiveLifecycleMove|TestCarryForwardAllowsItemsWithoutFileBudget|TestPrecheckAcceptsRealShapedLifecycleAfterAnchor'
C-B2  go test -count=1 -v ./internal/workflow -run 'TestCarryForwardRejectsFileBudgetEdit|TestCarryForwardRejectsAllowedFilesEdit|TestCarryForwardRejectsItemAbsentAtAnchor|TestCarryForwardRejectsNonRegularOrNestedRecord|TestCarryForwardRejectsOtherBacklogPaths|TestCarryForwardKeepsProseAndStashRules'
C-B3  go test -count=1 -v ./internal/workflow -run 'TestCarryForwardAllowsCheckpointJSON|TestCarryForwardRejectsInvalidCheckpointJSON'
```

Package gate after the focused checks: `go test -count=1 ./internal/workflow`.

## Open Decisions

Two operator-adjustable defaults are recorded in the decision record: D2 protects
`## File Budget` and `allowed_files` rather than banning every `custom_fields`
change, and D3 admits Stage checkpoint JSON. Both are needed for the close to
pass.
