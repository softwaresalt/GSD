---
title: "Workflow-budget gap received from Ship 260-S"
description: "Persistent capture-only Stage handoff; no expansion of active Ship scope."
doc_type: memory
created_at: "2026-12-21T02:50:07Z"
stash_id: "5C59FB86"
shipment_id: "260-S"
stage_phase: disposition-ready-for-ship
---

# Workflow-Budget Stage Intake

The operator routed the child Ship's new contract gap to this parent Stage.
High-priority bug stash `5C59FB86` preserves the evidence and operator direction.
Requirements, code references, failure-first acceptance matrix and open
delivery decisions are in
`docs/product-specs/2026-12-21-workflow-operational-budget-intake.md`.

Native task-finish returned exit 1 / blocked /
`RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` for Ship's checkpoint and task log.
Baseline presentation recognizes operational categories, but post-commit
verification still compares the full delta with deliverable-only ownership.
Do not treat the baseline prefix list as a provenance/authorization policy.

Separate trusted workflow authority from immutable deliverable ownership;
preserve foreign state, leaf/controller separation, containment and digest-bound
receipts. Before harvest, deliberate on producer evidence, historical
compatibility and safe sequencing around already-active `260-S`.
No new shipment is claimed or presented as execution-ready.

Ship remains idle and blocked, owning its active lease and guarded V1 checkpoint
`.backlogit/checkpoints/checkpoint-20261221-025718.json`. Checkpoint scan
verified 021704, 024811, and 025056 resolved. Stage has not modified or
resolved the active Ship checkpoint. Earlier fixture and timeout
investigations are resolved per Ship's report, not pending approval.

The original task source commit remains
`5b2052ec1d0df0876ad9739427ad15d69f5f1488` on
`feat/hermetic-git-binding-fixtures`; Stage artifact commits now follow it.
No branch/worktree switch, code/test/config
edit, test/build/linter run, rebaseline, task-budget change, waiver, receipt,
PR or release action occurred. Prior active stash records and Ship/foreign
files were hash/mode checked unchanged around the intake write.

The decision, spec, and this memo remain Stage-owned carry-forward artifacts.
The first reviewed plan and its failed review manifest were committed together
before revision 3; that Stage commit is not part of 252.001-T's File Budget and
must be classified through the eventual Stage disposition. No backlog
assembly, stash archive, or shipment mutation has occurred. This memo is a
companion of the intake, not a recovery restore source.
The workspace-local Engram CLI exists, but its workspace-status command did
not reach Ready; the MCP status call also failed admission against an invalid
default root. Engram retrieval is degraded; narrow reads supplied grounding.
Backlogit's workspace-local index sync completed before indexed state was read.
Configured Stage routing cannot be attested by this runtime.

The first multi-persona review was recorded as FAIL (one P0, seven P1).
Revision 3 closed the historical task-finish P0, but the one allowed targeted
delta review was also recorded as FAIL with three P1s: no supported
host-to-workflow actor-context bridge, an incomplete role/phase/producer
matrix, and the unplanned pre-PR close-anchor receipt consumer. The review
pass budget is exhausted. Harvest, backlog assembly, and stash archival are
blocked; do not revise/re-review this plan or resume Ship without a new
operator disposition. The plan and manifest preserve exact findings.

## Follow-up Evidence and Corrected Conclusions

Recorded at `2026-12-21T05:08:15Z`. The operator challenged the blanket claim
that neither restaging nor a preceding shipment could be staged. That claim
was overbroad and is withdrawn.

The requested read-only investigation was dispatched explicitly through
`task` to `_Stage` with `claude-sonnet-5.5` and `reasoning_effort: high`.
It was design grounding, not another plan-review pass. No review verdict,
plan revision, File Budget, snapshot, lease, or shipment was changed.

### Existing Plan Admission

`internal/review/reviewrecord.go:64-73` defines
`MaxPlanReviewPasses = 2` and rejects another recording when the existing
manifest's latest attempt is at least two. The in-place recorder applies
that check at `reviewrecord.go:574`. No operator-reopen parameter is
registered for `review record-result`.

`internal/review/reviewvalidate.go:186-232` requires a normalized, correctly
bound manifest with a real latest attempt whose verdict is PASS at the
current plan revision. The existing attempt-2 FAIL therefore does not
authorize harvest. A copied plan cannot inherit another plan's PASS.
This is a constraint on the existing plan, not proof that every genuinely
different prerequisite is forbidden.

### Staging Versus Lease Admission

The current shipment read-back reports `260-S` active, containing only
`252-F` and `252.001-T`, with a blocks dependency on `259-S` and
`size_composition.unsized: 0`.

`internal/session/lease.go:788-800` rejects another active shipment's owner
only when that process is alive or not provably dead. The read-only owner
check printed:

```text
HOST_MATCH=True
LEASE_PROCESS_RUNNING=False
```

Thus the retained active lease alone does not prove a different shipment
could never be admitted. This observation is not a claim, lease release,
owner-dead resume confirmation, or complete pre-claim verdict.
`lease.go:597-610` still requires in-branch closure and merge ancestry for
ordinary combined-mode release. Stage must not invoke that release.

### Native Stage Verification

The read-only command was:

```text
.\.bin\gsd.exe stage verify --shipment 260-S --plan docs\plans\2026-12-21-workflow-operational-budgets-plan.md --format toon
```

It exited 1. Render-self and DAG checks passed; the report also returned:

```text
docs/reviews/workflow-operational-budgets-plan-review.md: MD025 H1 count 0
SHIPMENT_NOT_CLAIMABLE: target shipment must be a queued shipment in the live queue
CADENCE_EMPTY_PLAN_GRAPH: plan has no structured U<n> units
```

`internal/cli/stage_cmd.go:153-156` invokes shipment readiness at
`pre_claim`, even for an active shipment. That queued-only result is not
evidence that active-shipment restaging is forbidden.
`stage_cmd.go:169-180` separately requires a parseable cadence graph.
The missing review heading and cadence representation are real artifact
defects, not the three P1 findings already recorded.

### Unresolved Operator Disposition

The child operator requested deterministic categorical workflow budgets;
the host-authenticated invoker requirement was added by the prior planning
and review, not supplied by the operator. Current session verification
matches caller-supplied identity to a lease; it does not authenticate a
host controller or distinguish a same-credential hostile leaf.

The recommended substantive alternative is canonical producer evidence,
lease/session consistency, exact state comparisons, and the existing
edit-only-worker boundary, explicitly without hostile same-user invoker
authentication. This must not be a renamed copy of the failed plan or a
disguised third review. Preserve the rejected design and failed manifest.

The operator was asked to authorize that changed contract and a genuinely
superseding Stage cycle, retaining the preference for a prerequisite within
260-S. The question was not answered because the operator was unavailable.
Do not treat the suggested default as authorization, change the security
contract, fabricate PASS, or present a shipment as execution-ready.

The configured Stage escalation route resolved successfully, but Engram
remains unavailable for the prescribed asynchronous analysis handoff:
`ESCALATION_DEGRADED`. The explicit Sonnet investigation does not reset any
review budget. Keep the active Ship checkpoint untouched. Next action:
obtain an explicit contract disposition, then select a legitimate planning
route and apply its gates; do not resume the failed operation automatically.

The guarded adapter recorded Stage recovery checkpoint
`.backlogit/checkpoints/checkpoint-20261221-050953.json` for this session.
It carries the pending decision and does not authorize automatic re-entry.
It is the only active Stage recovery candidate; the Ship checkpoint remains
separately owned and unchanged.

## Superseding Cycle Outcome (recorded 2026-12-21T06:10Z)

The operator accepted Option A (cooperative native-producer evidence; no
invoker authentication) and authorized the superseding record set:

- `docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md`
- `docs/product-specs/2026-12-21-workflow-operational-evidence-native-producers-spec.md`
- `docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md`
  (new lineage `workflow-operational-evidence-native-producers`)
- `docs/reviews/workflow-operational-evidence-native-producers-plan-review.md`

The old lineage (`workflow-operational-budgets`, attempt 2 FAIL, 3 P1) is
unchanged. The new lineage used both permitted passes: attempt 1 (revision 1,
16 units) FAIL with 10 P1; attempt 2 (revision 2, 18 units, digest
`ced1b0d6a4bb680b0e2ef1f8eb4165470cef3747bb346c4e0c9aa9ae6fab8be4`) FAIL with
0 P0 / 5 P1. All ten attempt-1 P1 findings were confirmed resolved. The five
open P1 findings are: (A) `harvest_ids` missing from the Stage disposition
record while V-QUEUE depends on it; (B) V-CHECKPOINT has no Stage-record
branch; (C) the `paths_sha256` preimage is ambiguous; (D) the permanent Ship
template text would carry the bootstrap-only rule that contradicts matrix row
4; (E) U12 has an out-of-budget conditional edit. Security and Go reviewers
returned PASS.

The lineage cap is exhausted. Nothing was harvested: no feature, task,
dependency edge, shipment member, or stash archive was created. Stash
`5C59FB86` stays active. Shipment `260-S`, task `252.001-T`, the v1 snapshot,
and the Ship lease and checkpoint `025718` are untouched. Residual evidence
limit (stated and accepted): a well-formed write by the wrong actor, or a leaf
that inherits the controller session environment, is not detectable.

Next action requires a new operator decision: either authorize a further
superseding lineage that folds in the five P1 dispositions (plus the
carried P2 list in the review manifest) or choose a different disposition.
Do not append a third attempt to either lineage and do not rename or copy a
plan to reset a cap.

## Route-2 Cycle Outcome (recorded 2026-12-21T20:50Z)

The operator approved route 2 ("I agree with all three suggestions"): three slices under the Option A
parent contract; supersede the review-grant artifacts; capture five process-gap follow-ups.

Done (Stage-owned, preserved):

- Slicing decision `docs/decisions/2026-12-21-operational-evidence-slicing-deliberation.md`.
- Grant deliberation `docs/decisions/2026-12-21-plan-review-pass-extension-grant-deliberation.md`
  marked `decision_status: superseded` (no grant spec or plan was created; the review cap is untouched).
- Deferred stash entries: Slice 2 `705F89CF`, Slice 3 `56DE46D7`; follow-ups `235F1144` (restage mode for
  `gsd stage verify`), `8C80564B` (return-to-Stage protocol), `1A0EF00E` (no hard-coded predicted IDs),
  `BAE949FD` (Stage pre-handoff dry run of the Ship gate chain), `3A66D4D8` (plan slicing and
  program-lineage conventions).
- Slice 1 plan `docs/plans/2026-12-21-operational-evidence-slice-1-unblock-plan.md` (revision 2, 18 units)
  and manifest `docs/reviews/operational-evidence-slice-1-unblock-plan-review.md`: attempt 1 FAIL
  (0 P0 / 3 P1, revision 1), attempt 2 FAIL (0 P0 / 4 P1, revision 2, digest
  `f5ab354faf383f140bf0f074f99f1585b3fb4082b2cd163bac2bb88e422de7f0`). The two-pass budget is spent.

Not done (deliberate stop; the Slice 1 P1 rule): no harvest, no feature or task, no dependency edge, no
`shipment add` to 260-S, no `blocks` edge onto 252.001-T. Stash `5C59FB86` stays active. Stash `B8500390`
(grant, superseded) could not be archived: the permission gate denied the archive request and it was not
retried; its text carries a superseded note and the operator must archive it. Shipment 260-S is **not**
Ship-ready for 252.001-T: that task still cannot pass `task-finish` and nothing unblocks it.

The four attempt-2 P1s (precise fixes are in the manifest): (A) thread `HistoricalRoutePin` through U13, U14,
U17, U18 with `...WithPin` variants; (B) define clean-at-HEAD through git's normalization
(`git hash-object --path` oid or `git diff --quiet HEAD`), not raw SHA-256, and add `headBlobOID` and
exported fields; (C) the v1-to-v3 relabel needs an explicit directory-observation filter with a real-shaped
fixture and a Ship dry classification; (D) the runbook must resolve older Stage records before computing
`final_commit_paths` and the `stage_checkpoints` digests.

Next action requires an operator decision (see the slicing decision): a further genuinely distinct
decomposition (for example separate lineages for the pin and receipt consumers, the v1 adapter, and the
commit-level validators, each carrying the manifest dispositions) or another disposition for the
252.001-T block. Do not add a third pass to Slice 1 and do not rename or copy it to reset the cap.

## Route-1 Disposition (recorded 2026-12-21T21:10Z)

The operator replied `1` to the unblock-route form: **Ship re-executes 252.001-T under a fresh snapshot**.
The record is `docs/decisions/2026-12-21-unblock-252-001-t-reexecution-deliberation.md`; it supersedes the
"Next action requires an operator decision" paragraph above. No new task, harvest, shipment, branch or
File Budget change results; 260-S keeps exactly 252-F and 252.001-T.

- **Why this route:** Slice 1 was 18 units (79 KB), about ten of them only to account for one completed
  task under its v1 snapshot. The 259-S closure already used revert and re-apply as a precedent.
- **What Ship does** (runbook and acceptance checks AC-R1 to AC-R5 are in the decision record): resume as
  Ship from checkpoint `checkpoint-20261221-025718.json`; keep the existing `.bin/gsd.exe` for this run
  (written 2026-12-18T17:08:32Z, before `a99358e`; stricter current source is untested in a real window);
  revert `5b2052e`; capture a new snapshot under a new file name; restore the two reviewed blobs; verify and
  commit exactly the two budget paths; run `task-finish` with no Backlogit or checkpoint write in the window.
- **Preserved pre-state:** original snapshot SHA-256
  `51ea1eda427aa4ceb8f308be511fa6aadbe13533116c87301b9003e55f4d57ba`; `.bin/gsd.exe` SHA-256
  `4c46aff8b77933b7e70786d4d46567e8b3e1a037773cbb09b7aa313d06bd7580`; HEAD before this disposition
  `913b0572b26a33fc5fbe91e808eba794d1433619`. Ship checkpoint `025718` was not touched.
- **Still open:** the steady-state defect fix stays in stash `5C59FB86` for a later small plan without the
  historical-route units; Slice 2 `705F89CF` and Slice 3 `56DE46D7` now depend on that fix. The failed
  lineages (budgets, native-producers, Slice 1) stay as immutable reference designs and are not to be built.
- **Honest limits:** Stage ran no gate on this route; every step needs Ship verification, and any refusal
  returns the shipment to Stage without a waiver.
- **Cleanup (completed on explicit operator approval):** the cleanup items in the same form were first refused
  by the permission gate, then approved action by action on 2026-12-21. Stage handoff checkpoint
  `checkpoint-20261221-212037.json` (phase `handoff`) was created; the eight stash entries were committed
  (`015fb98`); `B8500390` was archived as a deliberate exception (superseded, not consumed); Stage checkpoints
  `050953`, `060730` and `204023` were resolved in place. The only active Stage checkpoint is `212037`; Ship's
  `025718` remains the recovery gate and was not touched.
