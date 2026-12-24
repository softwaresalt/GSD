---
title: "Separate workflow operational budgets from task deliverable ownership"
description: "Grounded Stage intake of the task-finish blocker reported by Ship 260-S."
doc_type: spec
status: decided
created_at: "2026-12-21T02:47:50Z"
source_shipment_id: "260-S"
source_task_id: "252.001-T"
source_session_id: "53bacaa7-74ec-4077-a646-81238246c231"
source_head: "5b2052ec1d0df0876ad9739427ad15d69f5f1488"
stash_id: "5C59FB86"
implementation_authorized: true
---

# Workflow Operational Budget: Stage Intake

## Outcome and Boundaries

Define a deterministic, system-derived budget for workflow-produced operational
artifacts, separate from a task's deliverable File Budget. Apply the distinction
consistently to Stage and Ship, their phase transitions, verification and
receipts, without granting a leaf worker its controller's write authority.

The operator requested automatic categorical budgeting in the child Ship
conversation, then explicitly routed the contract gap to this parent Stage
session. This document accepts that handoff as new planning scope. It is not
an implementation plan, reviewed harvest, executable shipment, waiver, or
authority to broaden `252.001-T`.

The selected Git-fixture task retains exactly:

- `internal/gates/branch_binding.go`
- `internal/gates/branch_binding_test.go`

Its source commit is `5b2052ec1d0df0876ad9739427ad15d69f5f1488`.
Shipment `260-S`, task `252.001-T` and the Ship lease remain active and blocked.
No new branch/worktree, claim, shipment scope, PR or release action is authorized.

## Grounded Evidence

| Evidence | Meaning |
| --- | --- |
| `internal/gates/leaf_diff.go:94-150`, `PartitionLeafBaselineState` | Baseline presentation recognizes checkpoint/log/queue prefixes and caller-supplied operational paths; it is not operation/role/phase authorization. |
| `internal/gates/leaf_diff.go:374-435`, `ComputeLeafDeltaAtHead` and private worker | Post-commit verification compares snapshot and current path states, preserving ancestor/head checks, then returns all changed paths. |
| `internal/gates/leaf_diff.go:438-476`, `VerifyLeafSurfaceBounds` | The leaf surface check rejects backlog storage paths even when an allowance might otherwise match. Do not remove that leaf-worker boundary globally. |
| `internal/workflow/task_finish.go:135-156` | The authoritative deliverable File Budget is fixed at the change boundary; committed task paths must remain inside it. |
| `internal/workflow/task_finish.go:171-186` | Task-finish computes the full leaf delta, removes only the snapshot capture path, and passes the result to the task-only leaf bounds check. |
| `internal/gates/leaf_diff.go:275-295,488-532` | Some untracked runtime categories are already excluded; backlog paths are independently observed, even outside Git status. A new design must inventory these differences rather than assume all categories currently behave alike. |

Ship reports the actual rejected operational paths as:

- `.backlogit/checkpoints/checkpoint-20261221-021704.json`
- `.backlogit/logs/252.001-T.jsonl`

Stage read the existing source and child turn reports; Stage did not rerun
tests, task-finish, receipt generation, builds or linters. Ship's owner report
states native exit `1`, status `blocked`, token
`RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`, naming both paths above.
No dedicated failure capture file was emitted; evidence is the original
native output and task evidence path `.backlogit/logs/252.001-T.jsonl`.
No new RED or GREEN receipt is claimed here.

Earlier blockers are no longer the active diagnosis: the operator approved
a separate published Backlogit fixture, which Ship reports checksum-verified;
the relevant fixture tests and isolated deployment test then passed.
`.bin/backlogit.exe` was not replaced. Do not seek approval for that already
approved fixture again or treat the earlier package timeout as a proven
individual-test defect.

## Requirements for Deliberation

| ID | Required invariant |
| --- | --- |
| R1 | Deliverable ownership and workflow authority are distinct. A system budget must not become extra task passengers or a manual per-task path list. |
| R2 | Derive operational categories deterministically from the trusted workflow contract, configured workspace/backlog root, acting role, phase, permitted operation and relevant session/shipment/task identity. A path suffix or directory match alone is insufficient authority. |
| R3 | Classify verified controller-produced changes separately from leaf-authored changes. A leaf must still fail for unauthorized checkpoint/log/queue/receipt writes, including inside a recognized operational directory. |
| R4 | Preserve pre-existing foreign state by raw bytes, existence and modes. In particular, another session's checkpoint must not become mutable merely because it shares a category with the current session's checkpoint. |
| R5 | Validate workspace containment and allowed artifact shape/identity through existing guarded producers. Wrong owner, wrong phase, traversal, unknown category, malformed evidence and unexpected writes fail closed with named paths/reasons. |
| R6 | Use one coherent classification contract at pre-dispatch, strict pre-commit verification, post-commit task-finish and receipt/pre-PR verification. Do not silently drop operational changes from all observation or apply a blanket backlog/runtime exemption. |
| R7 | Keep product-code digest/ownership distinct from versioned operational authority evidence. Changes to trusted policy or evidence must not self-expand a task's budget or cause stale receipts to remain valid. Specify historical-receipt compatibility explicitly. |
| R8 | Define Stage and Ship matrices, including controller versus delegated leaf responsibilities. Generalize the contract so other governed workflows can adopt it, but do not expand initial delivery to unrelated agents/integrations. |

Candidate categories to evaluate include guarded checkpoints and their
resolution, task event logs, lifecycle queue updates, native receipts and
contained ignored runtime state. This is a requirements inventory, not an
approved wildcard allowlist for any category.

## Failure-First Acceptance Matrix

Future harnesses must exercise the native gate/receipt path, not only a
classifier unit test. The implementing plan must bind these assertions to
real task IDs, immutable baseline/head and the canonical producer APIs.
For Go package coverage, the relevant current package commands are
`go test ./internal/gates ./internal/workflow`; Stage does not run them.

| ID | Concrete assertion | Failure-first / pass condition |
| --- | --- | --- |
| AC1 | After capturing a task baseline, use canonical controller operations to create its own valid checkpoint and task log, commit only the original two deliverable files, then invoke native `gsd workflow task-finish` with unchanged baseline/owned values. | Current failure is out-of-surface operational paths. Future pass creates a valid task receipt without a File Budget edit, rebaseline or waiver; all normal regression gates still run. |
| AC2 | Repeat with an unexpected code/doc path, unknown operational artifact, wrong-session checkpoint or wrong-task log. | Each attempt fails before success receipt publication, with the exact unexpected path/authority reason. |
| AC3 | Snapshot a pre-existing foreign checkpoint, then modify/delete it or alter its mode while also producing legitimate current-session artifacts. | Verification rejects the foreign mutation; unchanged foreign paths pass. A directory/category match cannot hide the mutation. |
| AC4 | Run the equivalent Stage and Ship role/phase cases, and a delegated leaf that attempts a controller-only write. | Authorized matrix rows pass; wrong-role, wrong-phase, wrong-operation and leaf-controller crossings fail. |
| AC5 | Tamper with policy identity, operation evidence, task/shipment identity or deliverable digest after approval. Recheck native receipt/pre-PR verification. | Stale/tampered evidence is refused; the committed task File Budget remains immutable. |
| AC6 | Use a configured contained backlog root, malformed/outside paths and the existing tracked/untracked/ignored observation cases. | Valid configured roots work without hard-coded `.backlogit` assumptions; boundary escapes and unexpected writes are rejected. |
| AC7 | Read representative historical snapshots/receipts under the deliberately chosen compatibility policy. | Existing evidence is not silently rewritten or upgraded to new authority. Unsupported evidence produces an explicit disposition. |

## Decisions Already Supplied

| ID | Decision | Source |
| --- | --- | --- |
| D1 | Automatically derive a workflow budget distinct from task deliverables. | Operator statements in child turns 5-6, forwarded to Stage. |
| D2 | The model applies to Stage and Ship and is role/phase aware. | Operator handoff and existing role boundaries. |
| D3 | Do not unblock `260-S` by adding operational files to its File Budget, waiving the gate or hiding changes. | Child handoff and immutable-budget contract. |
| D4 | Keep one physical implementation branch/worktree; preserve the active Ship's files, lease and recovery ownership. | Repository P-001/P-010/P-016. |
| D5 | Preserve the original File Budget, task baseline, and leaf snapshot; do not waive or rebaseline. | Operator's restaging direction and approved recovery decision. |
| D6 | Add a reviewed repair feature/task to active shipment 260-S and make it a prerequisite for finishing 252.001-T. Do not create another shipment or implementation branch. | Operator's explicit same-shipment direction. |
| D7 | Use exact, versioned producer evidence for workflow deltas; path categories alone never authorize writes. Keep historical snapshots immutable and reject unknown versions/evidence. | `docs/decisions/2026-12-21-workflow-operational-budgets-deliberation.md`. |
| D8 | Preserve Ship's active lease/checkpoint while Stage plans. Ship resumes as Ship through the existing checkpoint-attested owner-dead path; do not add a role-transfer lease state. | Active checkpoint `checkpoint-20261221-025718.json` and `internal/session/lease.go`. |
| D9 | Because the repair must precede completion of 252.001-T inside 260-S, verify its original commit against the original snapshot, then account for every later same-shipment commit through an explicit historical path. Do not widen the File Budget or rebaseline. | Same-shipment restaging decision; plan U5. |
| D10 | Controller evidence requires host-authenticated actor context bound to the active lease; delegated leaves do not inherit controller authority. If the host cannot provide it, fail closed. No public evidence-recording command/tool is added. | Plan U2 and reviewer findings. |

## Deliberation Outcome

The evidence, options, compatibility policy, and selected same-shipment
delivery sequence are recorded in
`docs/decisions/2026-12-21-workflow-operational-budgets-deliberation.md`.
The implementation plan is
`docs/plans/2026-12-21-workflow-operational-budgets-plan.md`. The active
snapshot parses as v1 while current source requires v3; Ship must verify the
workspace binary/source relationship before the next task-finish attempt.
This is a technical acceptance item, not permission to replace the snapshot.

## Related Work and Retrieval

`33FF1749` owns schema-backed `allowed_files` and legacy parser migration;
it remains unselected and does not solve the operational-authority distinction.
`A92174A4` owns mixed review-fix commit hygiene, not this classifier contract.
`21CEFF44` and the sandbox/retention work remain unselected.

Relevant learnings are
`docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md`
(a different contract is new work, not completion of the same-file fix) and
`docs/compound/2026-05-05-multi-phase-skill-scope-matrix.md`
(phase-specific conditions must stay consistent with the shared scope matrix).

Engram CLI binding failed to reach Ready; `ENGRAM_DEGRADED` is explicit.
Grounding used known source paths and narrow fallback lookup. Configured Stage
routing resolved, but this runtime cannot attest that configured family;
`ROUTING_DEGRADED` remains disclosed. No independent review is claimed.

## Intake Persistence and Ship Ownership

Stage linked this document from high-priority bug stash `5C59FB86`. It remains
unarchived until the reviewed feature/task is assembled and verified in 260-S.
The active Ship lease and its checkpoint are preserved. Stage owns the
reviewed planning and backlog amendment; Ship remains prohibited from resuming
until that disposition is complete. Stage must preserve exact existing and
foreign state. The new operational-evidence contract must reconcile
Stage-owned planning/backlog deltas without changing the original task's
File Budget or snapshot.

Ship alone owns replacement/resolution of its recovery checkpoint.
The current active V1 recovery checkpoint is
`.backlogit/checkpoints/checkpoint-20261221-025718.json`; checkpoint scan
verified it active and the 021704, 024811, and 025056 records resolved. It
preserves the original baseline/head, task File Budget, and no-resume-until-
Stage-disposition hint. Stage must not modify or resolve it. The branch remains `feat/hermetic-git-binding-fixtures`. The original source
task commit remains
`5b2052ec1d0df0876ad9739427ad15d69f5f1488`; a separate Stage plan-review
artifact commit now follows it and must be accounted for as Stage-owned
history, not as a 252.001-T deliverable.
