---
plan_id: close-receipt-membership-lifecycle
revision: 2
plan_revision: 2
plan_path: docs/plans/2026-12-23-close-receipt-membership-lifecycle-plan.md
title: "Close receipt gate: membership at HEAD and lifecycle carry-forward"
description: "Last prerequisite of PR #149 in shipment 260-S: two serial Go tasks that make the in-branch close receipt precheck accept membership and lifecycle records committed after the last code commit while keeping File Budget traceability."
doc_type: plan
status: planned
source: docs/decisions/2026-12-23-close-receipt-membership-lifecycle-deliberation.md
source_spec: docs/product-specs/2026-12-23-close-receipt-membership-lifecycle-spec.md
source_stash_id: "32F1F054"
shipment_id: "260-S"
created_at: "2026-12-23T21:40:00Z"
workflow_pr_mode: combined
enforce_session_per_shipment: true
implementation_branch: feat/hermetic-git-binding-fixtures
requires_plan_hardening: "yes"
plan_hardening_status: hardened
verification_cadence: per_task_full
skip_plan: false
skip_review: false
force_harvest_no_gates: false
owned_paths:
  - internal/workflow/lineage.go
  - internal/workflow/lineage_membership_test.go
  - internal/workflow/lifecycle_carry_forward.go
  - internal/workflow/lifecycle_carry_forward_test.go
review_manifest: docs/reviews/close-receipt-membership-lifecycle-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/close-receipt-membership-lifecycle-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/close-receipt-membership-lifecycle-plan-review.md"
---

# Close Receipt Gate: Membership at HEAD and Lifecycle Carry-Forward

## Problem Frame

`gsd shipment close-bundle --in-branch` for `260-S` fails in
`precheckInBranchWorkflowReviewReceipt` (`internal/workflow/lineage.go`): the
anchor `d40bd43` is judged against the member list committed at the anchor (which
lacks the 253 tasks), and the lifecycle commits after the anchor (queue-to-archive
moves, 252-F/260-S edits, a resolved Stage checkpoint) would be rejected next as
non-prose `.backlogit/` paths. The decision record
`docs/decisions/2026-12-23-close-receipt-membership-lifecycle-deliberation.md`
(D1-D5) and the spec
`docs/product-specs/2026-12-23-close-receipt-membership-lifecycle-spec.md` carry the
evidence, rationale and acceptance checks. This plan is deliberately small: two
serial tasks, one concern each, no framework, last prerequisite of PR #149.

Operator decisions (2026-12-23, binding): the recommendation is accepted: a minimal
gate-fix lineage inside `260-S`, two separate tasks (membership at HEAD limited to
tasks present at the anchor with budgets read at the anchor; lifecycle carry-forward
for `.backlogit` queue and archive records). Anything else found goes to stash under
P-021 C2 (recorded in `32F1F054`). Two defaults are recorded as adjustable decisions
(deliberation D2 and D3).

## Requirements Trace

| ID | Requirement | Unit |
| --- | --- | --- |
| R1-R3 | Membership at the precheck HEAD, budgets and presence at the anchor, same reference at both call sites, out-of-budget still rejected | U1 |
| R4-R7 | Lifecycle carry-forward by item ID, budget-bearing fields equal, checkpoint JSON, everything else rejected | U2 |
| R8 | No change to gates, session, shipmentclose, schemas, `252.001-T` budget | both (guard) |

## Implementation Units

### U1 (0.001-T): Resolve close-receipt membership at the precheck HEAD

- **Domain**: Go `internal/workflow`, historical File Budget union.
- **Wave**: 1.
- **Depends on**: none.
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first against a compiling scaffold that ignores the membership reference, so the new fixtures fail for real.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/lineage.go`
- `internal/workflow/lineage_membership_test.go`

#### Changes

Add an optional `MembershipRef string` to `workflowReviewReceiptWriterRequest`
(lineage.go ~43; empty means "member list at the fix commit", the legacy behavior kept
for existing callers and the existing test). Change
`workflowShipmentHistoricalOwnedPathUnion(ctx, workspace, shipmentID, commit)` to also
take the membership reference. When the reference is set, read the member list at the
reference (reuse `workflowHistoricalShipmentManifestIDsContext`) and, for the
anchor-membership comparison, the member list at `commit`. Eligibility of a task member:

- a member that is also listed in the manifest at `commit` keeps the existing treatment
  (its queue or archive record at `commit`);
- a member listed only at the reference (added after the anchor) is eligible **only if**
  its record at `commit` is a regular file (mode 100644) under `queue/`, **not** under
  `archive/`, and its frontmatter `status` is non-terminal (not `done`, `archived` or
  `shipped`). This keeps the anti-laundering property: a later manifest edit can only
  recognize a still-open task that existed, with its planned budget, before the code,
  and cannot attach archived or unrelated finished work;
- an ineligible or absent member is **excluded**, never an error; the budget of an
  eligible member is read at `commit`. Non-task members (features, the shipment record)
  contribute no budget and are filtered out as before;
- advisory hardening (Review P2, implementer may fold if cheap): exclude a HEAD-only
  member that another shipment manifest at `commit` already lists.

Read both candidate records (queue and archive) for a member in one tree read through
one unexported helper that returns (found, location, bytes) and parse the budget from
those same bytes; a read error is propagated, only a definitive missing entry counts as
absent. Keep the "no task members" error after exclusion.
`precheckInBranchWorkflowReviewReceipt` sets `MembershipRef` to the `currentHead` it
already resolves; `recordInBranchWorkflowReviewReceipt` resolves `HEAD` itself and sets
the same reference, so both validation call sites agree (the `--reanchor-in-branch` path,
which skips the precheck, therefore also validates with HEAD membership; reanchor
semantics are otherwise unchanged). Other callers keep an empty reference. No change to
File Budget parsing, receipts or `close.go`.

#### Verification

Failure-first (`saw_red`) for `TestCloseReceiptMembershipResolvesAtPrecheckHead` and
`TestCloseReceiptMembershipRecordMatchesPrecheck`; the remaining tests are
**characterization guards** (green before and after) and are labelled as such by Ship.
Explicit names, plain `|`: `TestCloseReceiptMembershipResolvesAtPrecheckHead` (open task
file exists at the anchor, listed only in the HEAD manifest: accepted),
`TestCloseReceiptMembershipOutOfBudgetStillRejected`,
`TestCloseReceiptMembershipExcludesTasksAbsentAtAnchor` (task created after the anchor
does not excuse the delta), `TestCloseReceiptMembershipExcludesArchivedOrTerminalTaskAddedAfterAnchor`
(an archive-resident or `done` task added to the HEAD manifest does not excuse the delta),
`TestCloseReceiptMembershipKeepsAnchorBudget` (a budget widened after the anchor is not
read), `TestCloseReceiptMembershipEmptyRefKeepsLegacyBehavior`,
`TestCloseReceiptMembershipRequiresTaskMember`, `TestCloseReceiptMembershipRecordMatchesPrecheck`.
Commands: spec C-A1, C-A2, C-A3, then `go test -count=1 ./internal/workflow`; Ship
requires a `--- PASS` line for every named test. Fixtures reuse `mustWorkflowGit` and
`writeWorkflowHarnessFile` from `workflow_test.go`, write the backlog registry and test
backlogit binary as `newWorkflowReceiptLineageFixture` does, and build a real git
history (manifest and task files committed at distinct commits); temporary storage is
`t.TempDir()` under the TMP/TEMP that Ship pins to `.gsd/runtime/tmp`.

### U2 (0.002-T): Allow lifecycle carry-forward after the anchor

- **Domain**: Go `internal/workflow`, post-anchor carry-forward.
- **Wave**: 2.
- **Depends on**: U1 (0.001-T).
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first; a scaffold that keeps the old rejection fails the real-shaped lifecycle fixture.
- **Size**: M; **Complexity**: medium (estimated at or under two hours: one new helper file, one call-site edit, one test file).
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/lineage.go`
- `internal/workflow/lifecycle_carry_forward.go`
- `internal/workflow/lifecycle_carry_forward_test.go`

#### Changes

Add `lifecycle_carry_forward.go` with an unexported helper
`workflowLifecycleCarryForwardCheck(ctx, workspace, relBacklog, anchor, head, residualPaths) error`
that returns only an error (the first refusal, iterating item IDs in sorted order). The
precheck's post-anchor loop (lineage.go ~1002-1038) keeps the existing prose and
`stash.jsonl` exceptions, **collects the residual `.backlogit/` paths** it would
otherwise refuse, and calls the helper **once** after the loop; a refused path keeps the
existing error prefix and appends the helper's reason. The helper skips entirely (all
residual paths refused) when `relBacklog` is empty. Paths and values in error text are
formatted with `%q` and never echo YAML or JSON parse text; a git read error is
propagated, only a definitive missing entry counts as absent. Read each revision's
records in two batched `workflowReadGitPathsAtRevision` calls (anchor and head). Rules:

1. Paths `<relBacklog>/queue/<ID>.md` and `<relBacklog>/archive/<ID>.md` (direct-child
   `.md`, `<ID>` matching the existing task, feature or shipment ID patterns, no nested
   directories) are evaluated per item ID; a queue deletion plus an archive addition is
   one move. The item must exist (queue or archive) at the anchor and at HEAD as a
   regular file (mode 100644 on both revisions); the frontmatter `id` must equal the
   filename ID at both revisions and `artifact_type` must be unchanged. The File Budget
   comparison is the normalized path list that `parseWorkflowFileBudget` returns for the
   anchor and HEAD bodies (so CRLF and trailing whitespace are tolerated): an item with
   **no `## File Budget` on both sides counts as equal** (features, the shipment
   record), present on one side only is refused, and a parse failure on a side that
   has the section is refused. Because `parseWorkflowFileBudget` returns the same error
   for an absent and an empty section, the helper detects section presence with its own
   heading check; a present-but-empty section on one side only counts as one-sided
   presence. `custom_fields.allowed_files` is decoded as `any` and
   compared with deep equality, refusing one-sided presence or a changed value
   (policy-only guard: no Go consumer exists today). Status, `updated_at`,
   dependencies, labels, body text, `custom_fields.scheduler_baseline_claim` and the
   shipment `custom_fields.items` may change.
2. `<relBacklog>/checkpoints/checkpoint-*.json`, a direct child, regular file (mode
   100644) at HEAD, at most 1 MiB, valid JSON whose top level is a non-nil object with
   `schema_version` equal to 1 and string `agent` and `status`, is accepted. The
   size cap and shape check are deliberate hardening (the observed need is a status
   flip of an already-committed checkpoint).
3. Every other `.backlogit/` path, and any item absent at the anchor, is refused.

Do not use the working-tree mode for these paths (a deleted queue file has none);
use the committed trees. No change to `hygiene.go`, `close.go` or any package outside
`internal/workflow`. If this task overruns two hours Ship stops and reports; the
checkpoint rule (3 tests) is the natural carve-out for an operator-approved follow-up,
and no budget is widened.

#### Verification

Failure-first (`saw_red`) for `TestCarryForwardAllowsQueueToArchiveLifecycleMove`,
`TestPrecheckAcceptsRealShapedLifecycleAfterAnchor` and `TestCarryForwardAllowsCheckpointJSON`;
the rejection tests are **characterization guards**. Explicit names, plain `|`:
`TestCarryForwardAllowsQueueToArchiveLifecycleMove`,
`TestCarryForwardAllowsItemsWithoutFileBudget` (a feature and a shipment record with no
budget move or change), `TestPrecheckAcceptsRealShapedLifecycleAfterAnchor` (history
shaped like 260-S: code anchor, then membership/claim edits with
`scheduler_baseline_claim` and shipment `items` changes, queue-to-archive moves of a
task and a feature, a checkpoint status flip and a stash capture),
`TestCarryForwardRejectsFileBudgetEdit` (including one-sided presence),
`TestCarryForwardRejectsAllowedFilesEdit`, `TestCarryForwardRejectsItemAbsentAtAnchor`,
`TestCarryForwardRejectsNonRegularOrNestedRecord` (symlink, 100755, nested path,
non-`.md`, id/artifact_type change), `TestCarryForwardRejectsOtherBacklogPaths`,
`TestCarryForwardKeepsProseAndStashRules`, `TestCarryForwardAllowsCheckpointJSON`,
`TestCarryForwardRejectsInvalidCheckpointJSON` (`null`, array, missing
`schema_version`, 1 MiB + 1 bytes, nested path). Commands: spec C-B1, C-B2, C-B3, then
`go test -count=1 ./internal/workflow`; Ship requires a `--- PASS` line for every named
test. AC7 guard:
`git diff --name-only <task base>..HEAD -- internal/gates internal/session internal/shipmentclose`
prints nothing.

## Dependency Graph

Chain: U1 -> U2 (waves 1, 2), serial because both edit `lineage.go`. Parent feature
is created first and moved queued to active (legal path) so the closure classifier
accepts it; both tasks join the existing active shipment `260-S`. No edges to the
archived work (`252.001-T`, `253-*` are untouched). Real IDs bind at harvest; no
`dag-root` label. Only features and tasks are shipment members. The membership and the
feature activation are committed at Stage **before** U1's base commit, so both task
files exist at every later anchor.

## Decisions and Rationale

D1-D5 of the deliberation bind. The membership fix keeps the anti-laundering
property in this form: the budget is read at the anchor, and a member added after the
anchor must be a still-open queue record that existed at the anchor. It does not
claim the old rule's property (a listing committed before the code); the residual
power is recognizing a pre-existing open task's planned budget, which the review of
manifest edits and the closure evidence cover. The
carry-forward rule protects the budget-bearing fields rather than banning every
`custom_fields` change, because real lifecycle commits add
`scheduler_baseline_claim` and change shipment `items`. Checkpoint JSON is admitted
because an already-committed Stage checkpoint resolve is post-anchor.

## Risks and Caveats

- Ship must re-run pre-PR and hosted CI on the new last-code-affecting head.
- The fix matters only at close time, so a defect would surface there; mitigated by
  real-shaped fixtures.
- No SKILL.md/template change here (needs render-self and widens the budget); it moves
  to the runbook follow-on (stash `32F1F054`).

## Ship Execution Discipline

Bootstrap discipline applies to each task: no Backlogit or checkpoint writes
between the leaf snapshot and `task-finish`; use a narrow `--since` (the task's own
base commit). The existing rebuilt `.bin/gsd.exe` (which carries the testgraph
budget fix) runs both tasks; the runner's per-attempt budget governs. After U2
lands, Ship rebuilds `.bin/gsd.exe` **once** from that HEAD
(`go build -o .bin/gsd.exe ./cmd/gsd`), records the SHA-256, takes the new
last-code-affecting head (U2's final code commit), re-runs pre-PR and hosted CI on it,
refreshes the stale classify-only evidence record (`--replace-pre-close`, a destructive
approval), and closes with the rebuilt binary; run `--classify-only --replace-pre-close`
with the rebuilt binary too (the record embeds the binary SHA-256). A `--dry-run`
preview does **not** exercise the receipt gate (the precheck runs only for the
mutating `--in-branch` close), so a clean preview proves nothing about it; the mutating
close fails with exit 2 and `pre-close review receipt eligibility: ...` before any
mutation. Run both `-run` filters with plain `|`.
Any earlier binary must not be used for the close.

## Plan Hardening Signals

| Signal | Present | Reason |
| --- | --- | --- |
| Public API/schema/contract change | no | Private functions and an optional struct field; no schema |
| Security/auth/permission-sensitive behavior | yes | A gate that enforces File Budget traceability must not be weakened |
| Migration/destructive/irreversible action | no | None |
| External integration/operator checkpoint | yes | Two adjustable defaults (deliberation D2, D3) |
| High runtime/rollout/rollback risk | no | Revert the two commits to restore the old gate |

Requires plan hardening: yes.

## Plan Hardening

| ProposedAction | ActionRisk | ActionResult |
| --- | --- | --- |
| summary: add a membership reference and a lifecycle carry-forward helper in `internal/workflow`; targets: the four budgeted paths; change_kind: local edit; rollback: revert the task commits; approval_required: false for ordinary scoped Ship implementation | moderate | planned |

No destructive action is authorized. Engram is degraded and KBDB is unavailable;
this is tooling degradation, not a review or admission bypass.

## Runtime Verification and Closure

Healthy: the in-branch close precheck accepts the 260-S history at the new anchor,
rejects an out-of-budget anchor delta, a File Budget edit after the anchor and an
unrelated `.backlogit/` path. Owner: Ship/operator. Rollback before merge: revert the
scoped commits; after merge: approved merge-commit revert.

## Workflow and Stage Gate Sequencing

`workflow.pr_mode: combined`: one selected branch `feat/hermetic-git-binding-fixtures`
and the existing active shipment `260-S`; no second shipment, branch or worktree.
Stage stops at the verified handoff: no implementation, build, test, claim, close,
push, PR, ready or merge.

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/close-receipt-membership-lifecycle-plan-review.md`.
