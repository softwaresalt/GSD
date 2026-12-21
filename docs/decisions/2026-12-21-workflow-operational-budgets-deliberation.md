---
title: "Separate workflow authority from task deliverable budgets"
description: "Choose a safe same-shipment repair for operational artifacts rejected by task-finish."
topic: "System-derived workflow operational budgets"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
linked_artifacts:
  - "docs/plans/2026-12-21-workflow-operational-budgets-plan.md"
tags:
  - "workflow-budget"
  - "task-finish"
  - "260-S"
---

# Separate Workflow Authority from Task Deliverable Budgets

## Problem Frame

Ship 260-S completed the two-file Git-fixture change in task 252.001-T, but its
native task-finish gate rejected a checkpoint and task log created during the
workflow as changes outside the immutable File Budget. Stage then captured the
contract gap in stash 5C59FB86. The requested outcome is a deterministic
workflow-operational budget distinct from leaf deliverables, plus a reviewed
repair task inside 260-S that blocks completion of 252.001-T until the gate is
fixed.

The original File Budget remains exactly
`internal/gates/branch_binding.go` and
`internal/gates/branch_binding_test.go`. The baseline commit, leaf snapshot,
foreign files, active branch, Ship lease, and Ship-owned checkpoint remain
unchanged. No task budget expansion, waiver, rebaseline, parallel branch, or
second shipment is part of the decision.

## Research Findings

* `internal/workflow/task_finish.go` fixes the authoritative File Budget at
  the dispatch boundary, checks committed task paths against it, then passes
  the complete post-snapshot leaf delta to the task-only
  `gates.VerifyLeafSurfaceBounds`.
* `internal/gates/leaf_diff.go` observes exact path state, including raw
  digests, existence, mode, Git index state, and Backlogit files. Its baseline
  presentation categories are not operation or role authorization.
* The active snapshot parses as
  `git-index-status-and-backlog-jsonl/v1`, with baseline
  `ba092c02ee243de9850c8000f0a2a7578db4a0c4`. Current source requires the
  `.../v3` scope. The recorded native failure and current source therefore
  cannot be treated as proof that the same runtime accepted this snapshot;
  Ship must verify the workspace binary/source relationship before its next
  gate attempt. The original snapshot must remain untouched either way.
* Backlogit task logs record actor, item, event type, and operation/phase
  details where applicable. Guarded GSD checkpoints carry role, session,
  shipment, phase, and recovery context. Evidence must bind these producers
  to the relevant operation and observed state; directory names alone are
  insufficient.
* `Resume` refuses role changes and requires a matching role/checkpoint.
  Active Ship checkpoint
  `.backlogit/checkpoints/checkpoint-20261221-025718.json` pauses Ship for
  Stage disposition; the Ship session is idle and the lease remains active.
  Stage can perform the authorized planning and backlog operations while
  preserving that lease. Ship, not Stage, resumes its own lease after handoff
  through the existing checkpoint-attested owner-dead path. A new
  role-transfer lease state is not needed for this sequence.
* No directly relevant compound learning was found by targeted search.
  Consulted learnings: the multi-phase scope matrix requires phase-specific
  authorization to remain coherent; bounded-review guidance rejects using
  same-file or relatedness as a substitute for exact scope.

## Options Evaluated

### Option A: Expand the task File Budget or waive the gate

Add checkpoint/log paths to the task allowlist, or skip their deltas at
task-finish. This is low effort but conflates controller authority with leaf
ownership, allows a task to self-expand, and cannot distinguish an authorized
workflow artifact from a leaf-authored file in the same directory.

### Option B: Rebaseline or replace the legacy snapshot

Capture a new snapshot after Stage changes, or replace the v1 snapshot with a
current-format snapshot. This is mechanically simple but erases the original
change boundary and cannot establish whether the completed two-file task was
the only leaf change. It is rejected.

### Option C: Versioned, identity-bound operational evidence

Keep the task File Budget exclusive. Capture the full observed delta and
classify workflow changes only when a canonical producer record binds the
exact path state to an allowed role, phase, operation, shipment, task, and
session. Use one classifier at dispatch/pre-commit, task-finish, and
receipt/pre-PR verification. Preserve foreign state and fail closed on
unmatched paths, malformed records, stale digests, or boundary escapes. Keep
legacy snapshots read-only and support only an explicit, validated v1
compatibility path; unknown versions remain blocked.

This best meets the stated trust boundary and provides reusable Stage/Ship
semantics without granting leaf workers controller authority.

### Option D: Add a new suspend/resume lease state for Stage

Introduce role transfer or a suspended lease so Stage can amend the active
manifest. This would add a new session contract and recovery state. The active
Ship checkpoint already gates Stage disposition, and the existing owner-dead
resume path can return the lease to Ship in the same role. The additional
lease API is unnecessary and is not included.

## Trade-off Comparison

| Criterion | A: widen/waive | B: rebaseline | C: operational evidence | D: new lease state |
|---|---|---|---|---|
| Preserves original task ownership | no | no | yes | yes |
| Distinguishes producer from path category | no | no | yes | unrelated |
| Retains historical evidence | no | no | yes, read-only | yes |
| Change and recovery risk | low effort, high policy risk | medium | medium/high, bounded by fail-closed checks | high and unnecessary |
| Fits same active shipment | superficially | superficially | yes | not required |

## Decision

Choose Option C. The implementation plan will separate the immutable leaf
File Budget from a versioned workflow-operational evidence contract. Each
accepted operational delta must be derived from a canonical producer record
with exact path-state evidence and matching role/phase/operation and
shipment/task/session identity. Controller authority additionally requires a
host-authenticated controller-versus-delegated-leaf invocation context bound
to the active lease; if unavailable, the gate fails closed. Prefixes and
directory categories may help locate records, but never grant authority. The
ordinary leaf verifier remains strict; workflow authority is a separate,
explicit input to the shared classification contract. No public
record-writing command or MCP tool is added.

The first delivery covers Stage and Ship and the checkpoint, task-log,
lifecycle queue, receipt, and contained runtime categories from the intake.
It must use the same fail-closed classifier for pre-commit verification,
post-commit task-finish, and receipt/pre-PR validation. The tests exercise
native producer and gate paths, not only a path classifier.

For compatibility, the existing v1 snapshot remains byte-for-byte unchanged.
The new code may read it through a bounded, explicit legacy adapter that
validates only the state the v1 observer actually recorded; it must not claim
that v1 observed `.gsd/runtime`, rewrite, silently upgrade, or replace it.
Current v3 and new v4 observer semantics are separately specified; unknown or
invalid evidence blocks. Before Ship re-enters the gate, it must also
establish whether the installed workspace-local executable matches the source
revision, because the saved snapshot scope differs from the current source
scope.

Stage will add a separately reviewed repair feature and task to active shipment
260-S. The new repair task will be an explicit prerequisite of 252.001-T,
without changing the original task's File Budget. Stage will preserve the
active Ship lease and checkpoint; after Stage disposition, Ship resumes as
Ship from its checkpoint with the existing owner-dead confirmation. The
upstream 259-S edge remains provenance and is not changed. The user prefers
the eventual coding work to be delegated to a `mai-code-2` subagent at
`medium` effort; the Ship handoff must preserve that preference.

Because the repair must land before 252.001-T can finish, its historical
task-finish route will separately verify the original task commit against the
original snapshot and immutable two-file File Budget, then account for every
intervening Stage and repair commit through exact dispositions/receipts. This
route is limited to 260-S / 252.001-T; no caller flag can opt into it. If the
trusted controller-versus-leaf invocation context is unavailable, the
implementation blocks rather than substituting caller-controlled identity.

This decision authorizes reviewed planning, harvest, dependency wiring,
shipment assembly, and the specified Stage checkpoint. It does not authorize
Stage source edits, build/test/lint execution, claim/close, push, PR, or merge.

## Rejected Alternatives

Option A weakens immutable deliverable ownership and permits broad path-based
exemptions. Option B destroys the original observation boundary. Option D
adds a new cross-role lease state despite an existing checkpoint-gated
Stage-to-Ship sequence. None is needed to put the repair inside 260-S.

## Unresolved Questions

No operator decision remains open. Ship must resolve the observed
workspace-binary/source version relationship and confirm the host supplies the
required authenticated invocation context before implementation/task-finish;
it must not use either investigation to rebaseline or change the task File
Budget.

## Risks and Mitigations

* An overly broad operational classifier could hide leaf writes. Require an
  exact operation record, identity, and before/after state match; unknown
  paths remain rejected.
* A malformed or tampered historical snapshot could be misread. Preserve raw
  bytes and digest, parse only the declared v1 form, and fail closed on
  mismatched scope, lineage, or state.
* Stage changes could race a live Ship writer. Preserve the active checkpoint
  as the handoff gate, confirm the prior process is absent, make no Ship
  changes, and require Ship's guarded resume only after Stage handoff.
