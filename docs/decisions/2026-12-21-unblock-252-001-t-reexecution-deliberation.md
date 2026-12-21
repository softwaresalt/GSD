---
title: "Unblock 252.001-T by re-executing it under a fresh snapshot"
description: "Operator-selected route for finishing 252.001-T in shipment 260-S without a new gate, a waiver, a rebaseline of the old window or a bespoke historical route."
topic: "Unblocking the completed Git-fixture task after its operational-write rejection"
depth: "standard"
decision_status: "decided"
promoted_to: "none"
decided_at_utc: "2026-12-21T21:05:00Z"
source_stash_id: "5C59FB86"
shipment_id: "260-S"
task_id: "252.001-T"
linked_artifacts:
  - "docs/decisions/2026-12-21-operational-evidence-slicing-deliberation.md"
  - "docs/plans/2026-12-21-operational-evidence-slice-1-unblock-plan.md"
  - "docs/reviews/operational-evidence-slice-1-unblock-plan-review.md"
  - "docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md"
  - "docs/reviews/workflow-operational-evidence-native-producers-plan-review.md"
  - "docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md"
  - "docs/product-specs/2026-12-21-workflow-operational-evidence-native-producers-spec.md"
  - "docs/closure/259-S-251-F-closure.md"
tags:
  - "260-S"
  - "task-finish"
  - "re-execution"
---

# Unblock 252.001-T by Re-executing It Under a Fresh Snapshot

## Problem Frame

Task 252.001-T (shipment 260-S, branch `feat/hermetic-git-binding-fixtures`) is
implemented in commit `5b2052ec1d0df0876ad9739427ad15d69f5f1488`, whose path set
is exactly its File Budget (`internal/gates/branch_binding.go` and
`internal/gates/branch_binding_test.go`). `gsd workflow task-finish` rejected it
with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` because Ship's own interruption
records (a task-log comment and a `task-finish-blocked` checkpoint) were written
between the leaf snapshot and `task-finish`, and leaf verification counts every
Backlogit write in that window as leaf delta.

Two plan lineages were staged to fix this in place
(`workflow-operational-budgets` and `workflow-operational-evidence-native-producers`),
and a third decomposition (Slice 1) was staged after them. All three ended FAIL
at the two-pass review cap. Slice 1 grew to 18 units and 79 KB, larger than the
plan it was meant to shrink, because about ten of its units exist only to
account for one already-completed task under its original v1 snapshot.

## Operator Decision

The operator was shown three routes and replied `1` to the form
(`2026-12-21T12:56 -08:00`):

1. Ship re-executes 252.001-T (revert and re-apply under a fresh snapshot); the
   steady-state fix becomes a small separate plan afterward and the historical
   machinery is dropped.
2. Keep building the in-place historical rescue as further split plans.
3. A one-time operator-accepted disposition with a fresh baseline.

Route 1 is selected. The cleanup items offered in the same form (commit the
captured stash entries, archive stash `B8500390`, resolve superseded Stage
checkpoints) were **not** separately answered. The permission gate also refused
creating a replacement Stage handoff checkpoint ("lacks specific human
authorization"), so none of those items were performed. They remain explicit
operator decisions: the eight new stash entries are still uncommitted in
`.backlogit/stash.jsonl`, `B8500390` is still active, and Stage checkpoints
`050953`, `060730` and `204023` are still active.

## Evidence

* The original task commit changes only the two budget paths
  (`git diff-tree --no-commit-id --name-only -r 5b2052e`).
* Every commit after it up to `913b0572b26a33fc5fbe91e808eba794d1433619` is a
  Stage artifact commit (documents, Stage checkpoints and `stash.jsonl`).
* Snapshot `.gsd/runtime/tmp/260-S-252.001-T-leaf.json` is scope
  `git-index-status-and-backlog-jsonl/v1`, base
  `ba092c02ee243de9850c8000f0a2a7578db4a0c4`, SHA-256
  `51ea1eda427aa4ceb8f308be511fa6aadbe13533116c87301b9003e55f4d57ba`.
* The workspace executable `.bin/gsd.exe` has SHA-256
  `4c46aff8b77933b7e70786d4d46567e8b3e1a037773cbb09b7aa313d06bd7580` and was last
  written `2026-12-18T17:08:32Z`. That is before commit `a99358e` (2026-12-18
  19:33 -08:00, "enforce the Backlogit write boundary in Ship, leaf verification
  and verify-workspace") and before `d6cf49e` (2026-12-19), which both changed
  `internal/gates/leaf_diff.go`. Current source requires snapshot scope
  `git-index-status-and-backlog/v3`, so the executable, not the snapshot, is
  stale relative to source.
* Shipment 259-S merged in PR #147 (`d295da9`, 2026-12-20) after that executable
  was built, and its closure records a precedent for this route: its
  implementation "was reverted and re-applied" (`docs/closure/259-S-251-F-closure.md`).
  That 259-S ran on this executable is an inference from timestamps, not a
  verified fact.
* Timeline (PST) for 252.001-T: leaf snapshot written 17:55:23, task commit
  17:55:50, Ship log comment 18:13:15, `task-finish-blocked` checkpoint 18:17.
  That the retry failed on its own recovery records is consistent with this
  timeline and with the reported token, but is not verified from Ship's
  transcript.

## Options Evaluated

| Criterion | 1. Re-execute | 2. Historical rescue | 3. One-time disposition |
|---|---|---|---|
| New production code before 252.001-T can finish | none | about 11 units, still unreviewed | none |
| Keeps old snapshot, commit and File Budget untouched | yes | yes | yes |
| Fresh leaf verification of the delivered change | yes | indirect, by commit accounting | no, empty window |
| Review risk | none (no plan to review) | high; two lineages already failed | none |
| Gate waiver or exception | none | none | needs explicit operator acceptance |
| Cost | two small commits and one task run | several Stage and Ship cycles | low, but weakest evidence |

## Decision

Choose route 1. Ship re-executes 252.001-T in place inside 260-S: no new task,
no harvest, no new shipment, no branch change and no change to the File Budget.
Stage hands the shipment back with this record and a runbook. No source, test
or configuration file is changed by Stage.

The steady-state defect (controller interruption records inside a task window
fail leaf verification) is not fixed by this route and remains captured in
stash `5C59FB86`. It is to be re-planned as a small, separately reviewed plan
after 252.001-T finishes, without the historical-route units. Slice 2 and
Slice 3 stash entries keep their meaning; their dependency on "Slice 1" now
means that steady-state fix.

## Runbook for Ship (verify each command against `--help`; Stage cannot run these gates)

1. **Resume as Ship.** Recheck the recorded lease owner (PID 80916 on host
   `cpc-dewil-45sls` was not running when Stage checked). Resume only from
   `.backlogit/checkpoints/checkpoint-20261221-025718.json` through the
   checkpoint-attested path (`gsd session resume --shipment 260-S --session-id
   <new> --checkpoint checkpoint-20261221-025718.json --role ship
   --confirm-owner-dead`). Finish every checkpoint resolution and Backlogit write
   **before** step 4. Do not edit or resolve any Stage checkpoint.
2. **Do not rebuild or replace `.bin/gsd.exe` first.** Record its SHA-256 and
   version in Ship's checkpoint. Whether current source behaves correctly in a
   real task window is unproven, because `a99358e` has not been exercised by a
   shipment run. If a required gate refuses to run with this executable, stop and
   return to Stage rather than rebuilding silently.
3. **Revert the delivered commit.** Create one revert commit of `5b2052e`; verify
   with `git diff-tree --no-commit-id --name-only -r HEAD` that it touches only
   the two budget paths.
4. **Capture a fresh snapshot to a new file name**, for example
   `.gsd/runtime/tmp/260-S-252.001-T-leaf-r2.json`, using the executable's own
   capture command. Never overwrite, move or delete the original snapshot.
5. **Re-apply the reviewed content.** Restore exactly the two blobs of
   `5b2052e` (an edit-only worker, preferably a `mai-code-2` subagent at medium
   effort per the operator's preference, or a plain controller restore). There is
   no new design work.
6. **Verify and commit.** Run the leaf verification against the new snapshot with
   the two budget paths as the allowed set, run the task's own verification
   commands, and commit exactly the two paths.
7. **Finish.** Run `gsd workflow task-finish --shipment 260-S --task 252.001-T
   --head HEAD --baseline <new snapshot> --owned
   internal/gates/branch_binding.go,internal/gates/branch_binding_test.go
   --session-id <sid>`.
8. **Bootstrap discipline.** Between steps 4 and 7 make no Backlogit write, no
   task comment, no status change and no checkpoint. If the window is
   interrupted, do not write a recovery record into it; abandon the window and
   repeat from step 3, or return to Stage. A recovery record inside the window
   reproduces the original rejection.
9. **After success only:** update task status and logs, resolve Ship's own
   checkpoint, and continue Ship's normal flow.

## Acceptance Checks

| ID | Check | Red before | Green after |
|---|---|---|---|
| AC-R1 | The revert commit and the re-apply commit each have a path set that is a subset of the two budget paths | no such commits | both subsets hold |
| AC-R2 | SHA-256 of `.gsd/runtime/tmp/260-S-252.001-T-leaf.json` equals the value recorded above | unchanged | unchanged |
| AC-R3 | The new snapshot is a different file from the original | absent | present |
| AC-R4 | `git diff 5b2052e HEAD -- <two budget paths>` is empty after re-apply | not applicable | empty |
| AC-R5 | `gsd workflow task-finish` for 252.001-T exits 0 and writes its receipt | exit 1, `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` | exit 0 |

## Risks and Mitigations

* **Another interruption.** A timeout inside the window recreates the original
  defect. Mitigation: bootstrap discipline above, targeted verification
  commands that finish within their timeouts, and the steady-state fix plan.
* **Executable and source drift.** The stricter current source is untested in a
  real window. Mitigation: use the existing executable for this run and handle
  the rebuild as a separate, recorded decision.
* **Two extra commits in the combined PR history.** The revert and re-apply are
  visible in the branch. This matches the 259-S precedent and is not a waiver.
* **Ship's checkpoint hint.** It requires preserving the original snapshot,
  baseline, receipts and File Budget; this route preserves all of them and adds
  a second window rather than replacing the first.

## Rejected Alternatives

Route 2 repeats a large, twice-failed design for a single completed task. Route 3
leaves an empty verification window and would be an explicit exception that the
operator has not requested.

## Unresolved Questions

* Whether `.bin/gsd.exe` should be rebuilt from current source, and when.
* The size and review route of the steady-state fix, to be decided when it is
  re-planned.

## Honest Limits

Stage has not run any gate on the re-execution route; its feasibility rests on
source reading and the 259-S precedent. Ship must verify every step, and any
refusal returns the shipment to Stage without a waiver.
