---
plan_id: zero-edge-retry-diagnostics
revision: 4
plan_revision: 4
plan_path: docs/plans/2026-12-20-zero-edge-retry-diagnostics-plan.md
status: planned
title: "Preserve zero-edge retry stderr diagnostics"
doc_type: plan
source: docs/decisions/2026-12-20-zero-edge-retry-diagnostics-deliberation.md
created_at: "2026-12-20T09:03:15Z"
source_stash_id: "752683E0"
source_deliberation_id: "047-DL"
workflow_pr_mode: combined
enforce_session_per_shipment: true
implementation_branch: feat/zero-edge-retry-diagnostics
feature_id: "251-F"
shipment_id: "259-S"
requires_plan_hardening: "yes"
plan_hardening_status: hardened
verification_cadence: per_task_full
skip_plan: false
skip_review: false
force_harvest_no_gates: false
depends_on_shipments:
  - "255-S"
owned_paths:
  - internal/workflow/test_lanes.go
  - internal/workflow/workflow_test.go
review_manifest: docs/reviews/zero-edge-retry-diagnostics-plan-review.md
source_history:
  - "review attempt 1: PASS (plan revision 3) -\u003e docs/reviews/zero-edge-retry-diagnostics-plan-review.md"
  - "review attempt 2: PASS (plan revision 4) -\u003e docs/reviews/zero-edge-retry-diagnostics-plan-review.md"
---

# Preserve Zero-Edge Retry Stderr Diagnostics

## Problem Frame

Selected medium-priority bug `752683E0` is a deferred follow-up disclosed in
`docs/closure/255-S-248-F-closure.md`, now deliberated as `047-DL`.
The operator authorized this entry only and no implementation by Stage.

The live implementation is `internal/workflow/test_lanes.go`, not the
historical CLI file. `runWorkflowZeroEdgeFlakeRetry` receives a structured
summary and execution error from `preprci.RunIsolatedPackageRetry`, but that
helper's execution-error branch omits its result's stderr. The Workflow
recovering runner already joins original and retry diagnostics and preserves
the original result. Its existing regression supplies both stderr streams
without asserting their observability.

## Requirements Trace

| Check | Required behavior | Unit and verification |
| --- | --- | --- |
| AC1 | An admitted single zero-edge retry returning an execution error plus stderr exposes bounded labelled retry stderr in the aggregate | U1 existing regression adds retry stderr assertion |
| AC2 | Original package, failed test, assertion output, and original stderr remain observable | U1 existing regression asserts all original markers |
| AC3 | `errors.Is(err, retryCause)` remains true; original ExitCode, Stdout, and Stderr are unchanged; recovery remains false; exactly initial plus one retry executes | U1 existing regression retains cause/result/count checks and asserts no recovery |
| AC4 | Newly exposed stderr is redacted before UTF-8-safe truncation; retry diagnostic fragment stays at most 1536 bytes; original regression fixture stays at most 6 KiB | U1 bounded secret/UTF-8 stress scenario and existing bound assertion |
| AC5 | Retry admission, lane/flags, phase-2 bypass, ordinary execution/nonzero-exit behavior, and successful recovery do not change | U1 existing test group and package verification |

## Implementation Units

### U1 (251.009-T): Capture retry stderr locally and strengthen its regression

- **Domain**: Go Workflow runtime diagnostics with colocated regression coverage.
- **Wave**: 1.
- **Depends on**: none.
- **Shipment predecessor**: `255-S`.
- **Cadence**: `per_task_full`.
- **Execution posture**: test-first; Ship records `saw_red` before implementation
  and `green_after_red` afterward. Stage never manufactures execution receipts.
- **Size**: S, 60–90 minutes, below the two-hour ceiling.
- **Complexity**: low, independently assessed from confirmed existing capture,
  redaction, UTF-8 truncation, and cause-wrapping seams.
- **Harness declaration**: `harness-surface:harness-architect`; production code
  takes precedence over the mixed test budget. No route labels are assigned by Stage.

#### File Budget

| Owned path | Class | Role |
| --- | --- | --- |
| `internal/workflow/test_lanes.go` | Production Go, passenger | Retry-local capture and bounded diagnostic composition |
| `internal/workflow/workflow_test.go` | Go test, passenger | Existing regression and bounded stress case |

Two passenger files, no luggage or template/schema/CLI-domain work.
There is no existing exact-stem `internal/workflow/test_lanes_test.go`;
the established regression lives in `workflow_test.go` and is budgeted explicitly.
No file may be added to the budget without renewed scope review.

#### Changes

1. Write the regression assertions first in
   `TestWorkflowZeroEdgeFlakeRetry/RetryFailurePreservesOriginalAndRetryDiagnostics`.
   Assert both `original stderr diagnostic` and `retry stderr diagnostic`,
   retaining package/test/assertion/cause/result/count checks and the fixture's
   `len(diagnostic) <= 6<<10` check. Assert `recovering.recovered == false`.
2. In `runWorkflowZeroEdgeFlakeRetry`, allocate a fresh existing
   `workflowCapturingGuestRunner` around `request.Lane.Runner` and pass that
   wrapper to the single existing `preprci.RunIsolatedPackageRetry` invocation.
   Capture only this retry; do not wrap the initial phase or shared substrate.
3. Only on retry error, read the captured retry result's stderr and form a
   labelled excerpt using existing redaction and UTF-8-safe bounding helpers.
   Reserve at most 768 bytes for stderr; preserve room for context and retry
   metadata in the existing 1536-byte retry summary fragment. Include an
   explicit `<empty>` marker when there is no non-whitespace stderr.
   Put the excerpt inside that already-bounded diagnostic fragment; do not
   append a new unbounded fragment or rely on the shared execution-error text
   to carry stderr. Keep the existing bounded error wrapper and cause intact.
4. Keep original diagnostic assembly and returned original ExecResult unchanged.
   Do not mark recovery or record recovery telemetry on any retry error.
5. Add one table-driven bounded-stderr scenario under the same test group:
   execution error with large synthetic stderr, including a redaction-recognized
   synthetic secret and multibyte text at the truncation boundary. Assert
   stderr labelling, secret removal, valid UTF-8, the 1536-byte retry fragment
   ceiling, cause identity, and no extra execution/recovery. Keep ordinary
   short stderr coverage in the existing scenario.

#### Verification

Ship, not Stage, executes these in the existing physical workspace with all
temporary paths pinned inside it:

```text
go test -count=1 ./internal/workflow -run '^TestWorkflowZeroEdgeFlakeRetry$/^RetryFailurePreservesOriginalAndRetryDiagnostics$'
go test -count=1 ./internal/workflow -run '^TestWorkflowZeroEdgeFlakeRetry$'
go test -count=1 ./internal/workflow
```

The first command must show a genuine failing retry-stderr assertion before
production edits (`saw_red`). After implementation, the focused scenario,
bounded-stderr scenario, and unchanged admission/recovery cases must pass
(`green_after_red`). Existing error identity and original bytes are the
compatibility assertions; matching only the new stderr string is insufficient.
Ship runs its remaining required task-finish and canonical pre-PR gates; these
commands do not waive any harness, full-suite, build, lint, or CI obligations.

## Dependency Graph

One feature with one task; no subtasks or artificial task edges.
Shipment `259-S` contains feature `251-F` and task `251.009-T`, with no other
members. It has a `blocks` dependency on already-shipped predecessor `255-S`.
Before assembly, re-read its closure conditions and wire every unresolved
condition's backlog item if any; both conditions currently declare
`satisfied: true`, so none is currently open. No `dag-root` bypass.

## Decisions and Rationale

- D1–D4 from the deliberation are binding scope decisions for this plan.
- Reuse the existing retry-local capture seam to avoid changing the shared
  PrePRCI execution-error contract or adding a result field/interface.
- Preserve separate bounded cause and summary fragments, rather than placing
  stderr after arbitrarily long cause text where truncation could hide it.
- Keep one cohesive task: the source behavior and regression form one test-first
  Go unit, not separate template, schema, or docs work.
- `skip_plan: false` and `skip_review: false`: the skip-gate guard does not fire.

## Risks and Caveats

Large stderr can evict metadata if inserted without a reserved bound. Keep its
slice at most 768 bytes and the whole retry fragment at most 1536 bytes; preserve
original structured diagnostics independently. Existing capture is local to
one synchronous helper invocation; do not add shared state or parallel work.

Output may contain sensitive values: apply the existing redactor before
truncation. Do not introduce a new sanitizer policy. The stress fixture uses
synthetic data only. This plan does not solve `3D5841F4` aggregate multi-package
bounds or `C0171570` general execution-error bounds/redaction.

## Plan Hardening Signals

| Signal | Present | Reason |
| --- | --- | --- |
| Public API/schema/contract change | yes | Observable retry diagnostic contract changes; no API/type/schema change |
| Security/auth/permission/compliance-sensitive behavior | yes | Newly visible stderr must use existing redaction before bounding |
| Migration/backfill/destructive/irreversible action | no | Local Go behavior, no stored data transition |
| External integration/operator checkpoint/dependency | no | Existing runner seam only; no daemon/server requirement |
| High runtime/rollout/rollback risk | no | One bounded failure branch; retry policy unchanged |

Requires plan hardening: yes.

## Plan Hardening

`plan-harden` applied before review. Safety posture: freeze-scope.
Consulted the decision's compound references plus constitution, Go,
strict-safety, Backlogit, Engram, and timestamp instructions.

Protected invariants: AC1–AC5; exactly one same-lane retry; unchanged original
result and cause chain; no recovery on error; existing 1536-byte fragment ceiling
and representative 6 KiB aggregate fixture bound; no raw stderr sink.

| ProposedAction | ActionRisk | ActionResult |
| --- | --- | --- |
| summary: capture one retry and include its bounded redacted stderr; targets: the two owned Go paths; change_kind: local edit; rollback: Ship reverts this task's scoped changes; approval_required: false for ordinary bounded Ship edits | moderate | planned |
| summary: publish the eventual release; targets: future combined PR; change_kind: rollout; rollback: operator-approved revert of the merge commit; approval_required: true under Ship's applicable merge authority | moderate | planned |

No destructive action is authorized. Stage's selected-entry archival is a
traceability-preserving CLI archive only after successful assembly; deletion,
force operations, branch rebinding, and foreign-file overwrite remain forbidden.

Review capability: local Backlogit CLI and atomic GSD review recorder are available.
Engram is degraded; local compound evidence is carried forward. Reviewer route
availability must be declared before review; every selected persona must be covered
with literal `dispatch_mode:` and `decision:` markers in the recorded authority.
At most one full pass and one targeted P0/P1 delta pass.

## Runtime Verification and Closure

Changed surface: the shared host/guest Go Workflow retry failure diagnostic.
The fake-runner regression must reproduce the admitted initial failure followed
by a retry execution error plus stderr, without launching a real failing suite.
No new CLI/MCP action, routing, guest adapter, or configuration is introduced.

Healthy signal: original and retry stderr plus structured original failure data
are visible, the cause remains inspectable, and retry error remains failure.
Failure signals: missing diagnostics, leaked synthetic secret, invalid UTF-8,
excess fragment size, changed original bytes, extra retry, or false recovery.

Operational closure owner: Ship/operator. Validation window: focused/package
checks, canonical local pre-PR verification, combined PR Phase 2 CI, merge,
and first main CI. Rollback trigger: any protected invariant fails or runtime
verification regresses. Before merge, Ship reverts only its scoped task changes;
after merge, rollback requires an approved merge-commit revert. Preserve evidence.
Ship creates the shipment-specific in-branch closure under `docs/closure/`;
Stage does not create closure or PR assessments.

## Workflow and Release Semantics

`workflow.pr_mode: combined`, `74AF1E14`: semantic selected branch
`feat/zero-edge-retry-diagnostics`, one fresh Ship session, one Draft PR,
in-branch close-bundle, `gh pr ready`, and one P-009 merge commit.
Stage owns only planning/backlog persistence and the verified shipment handoff.
No claim, source edit, test/build/lint run, push, PR creation, or merge by Stage.

## Stage Gate Sequencing

The initial draft was checked with the post-harvest cadence validator before
Backlogit had allocated task IDs, producing `CADENCE_EMPTY_PLAN_GRAPH`.
That invocation did not replace the required End-of-Stage plan review.

Complete deterministic pre-review and the persona review before harvest, then
bind each implementation-unit heading to its real harvested task ID. This
administrative binding does not change the reviewed unit's scope, acceptance
criteria, dependencies, cadence, or file budget. Run Stage verification against
the assembled shipment and the task-ID-bound plan before issuing the handoff.
Never invent task IDs, create unreviewed tasks, or waive a failing assembly gate.

## Plan Review

dispatch_mode: single-agent-declared-degradation
decision: PASS

Review pass 2: **PASS** (plan revision 4). See `docs/reviews/zero-edge-retry-diagnostics-plan-review.md`.
