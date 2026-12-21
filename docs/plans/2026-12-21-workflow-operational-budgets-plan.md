---
title: "Add workflow operational budgets"
description: "Separate authorized Stage and Ship operational deltas from immutable task deliverable budgets."
plan_id: "workflow-operational-budgets"
revision: 2
source: "docs/decisions/2026-12-21-workflow-operational-budgets-deliberation.md"
review_manifest: docs/reviews/workflow-operational-budgets-plan-review.md
status: "ready-for-review"
source_history:
  - "review attempt 1: FAIL (plan revision 2) -\u003e docs/reviews/workflow-operational-budgets-plan-review.md"
---

# Add Workflow Operational Budgets

## Problem Frame

`internal/workflow/task_finish.go` verifies that committed task paths remain
inside the pre-dispatch File Budget, then `gates.ComputeLeafDeltaAtHead`
compares the dispatch snapshot to the full observed tree and passes every
changed path to `gates.VerifyLeafSurfaceBounds`. That verifier intentionally
rejects Backlogit storage. The result is a correct separation of leaf ownership
but no separate, identity-bound authority for controller artifacts such as a
valid checkpoint or task log.

The repair must keep the original File Budget for 252.001-T unchanged, while
letting validated workflow operations account for their own exact operational
delta. It must not grant authority from a filename, suffix, directory prefix,
or caller-supplied path list. Unknown paths or malformed, stale, wrong-role,
wrong-phase, wrong-task, wrong-shipment, or out-of-workspace evidence remain
blocking.

The active 260-S snapshot at
`.gsd/runtime/tmp/260-S-252.001-T-leaf.json` declares
`git-index-status-and-backlog-jsonl/v1`; current `internal/gates/leaf_diff.go`
accepts only `git-index-status-and-backlog/v3`. Preserve the original snapshot
byte-for-byte and include a read-only compatibility path. Before any retry,
Ship must establish whether the workspace-local executable matches current
source. Stage does not run task-finish or alter the Ship lease/checkpoint.

## Scope and Non-goals

In scope: Stage/Ship role and phase authority; checkpoint, task-log, lifecycle
queue, receipt, and contained persistent runtime deltas; strict pre-commit,
task-finish, receipt-reuse, pre-PR, and Stage verification; explicit snapshot
and receipt compatibility; fail-first tests using canonical producers.

Out of scope: task File Budget migration or widening, blanket directory
exemptions, snapshot replacement/rebaseline, a new lease transfer state,
general sandbox/retention work, unrelated stash entries, source execution by
Stage, release/PR/merge actions, or a new external dependency.

## Requirements Trace

| Requirement | Implementation | Acceptance evidence |
|---|---|---|
| R1: Keep deliverables distinct from workflow authority. | U1, U2, U5 | AC1, AC2 |
| R2: Derive authority from role, phase, operation, identity, and configured root. | U2, U3, U4 | AC2, AC4, AC6 |
| R3: A delegated leaf cannot perform controller-only writes. | U2, U3, U4 | AC2, AC4 |
| R4: Preserve foreign state by exact state, not category. | U1, U2 | AC3 |
| R5: Validate containment, shape, identity, and fail closed. | U1, U2 | AC2, AC3, AC6 |
| R6: Apply one classifier at strict pre-commit, task-finish, receipt/pre-PR, and Stage verification. | U2-U6 | AC1, AC4, AC5 |
| R7: Keep product ownership/digests separate from versioned operational authority; define history policy. | U1, U2, U5, U6 | AC5, AC7 |
| R8: Define Stage/Ship responsibilities without expanding to unrelated agents. | U3, U7, U8 | AC4 |
| AC1: Canonical checkpoint/log delta passes without changing the File Budget. | U2, U4, U5 | Native task-finish acceptance |
| AC2: Unexpected, wrong-session/task, or unknown operational writes fail. | U2-U5 | Negative native CLI cases |
| AC3: Foreign checkpoint/log changes remain blocked. | U1, U2, U4 | Before/after path-state tests |
| AC4: Valid Stage/Ship rows pass; wrong role/phase and leaf escalation fail. | U2-U4, U7, U8 | Role/phase matrix |
| AC5: Tampered evidence/digests invalidate receipts and pre-PR reuse. | U5, U6 | Reuse refusal cases |
| AC6: Configured roots work; malformed/outside paths and observation cases fail closed. | U1-U4 | Containment and root matrix |
| AC7: Historical v1 snapshots/receipts are read-only and never silently upgraded. | U1, U5, U6 | Legacy compatibility cases |

## Implementation Units

### U1: Model exact deltas and versioned snapshots

**Changes:** Extend the leaf-delta model to retain exact before/after path
state, including existence, mode, raw digest, index/worktree state, and
capture lineage. Add a separate workflow-delta classifier; keep
`VerifyLeafSurfaceBounds` strict for leaf deliverables. Preserve explicit
observation semantics for legacy v1 and current v3 snapshots, introduce the
next snapshot version for new captures, and reject unknown versions. New
captures observe bounded persistent operational runtime state; the capture
file itself remains excluded by exact path, while existing explicit
ephemeral/database exclusions remain narrow. Legacy conversion is in-memory
only and cannot rewrite or replace the source snapshot.

**Files:** `internal/gates/leaf_diff.go`,
`internal/gates/operational_budget.go` (new),
`internal/gates/leaf_diff_test.go`,
`internal/gates/operational_budget_test.go` (new).
The two production files are passengers; each new or existing test file is
explicitly budgeted. No existing exact-stem test is omitted.

**Verification:** Test v1/v3/v4 decode policy, exact state deltas, unknown
scope refusal, immutable capture-path handling, ignored/persistent runtime
observation, malformed paths, and changed/deleted/mode-modified foreign files.
Write tests first. Ship runs `go test ./internal/gates`.

**Estimate:** Size `M`, complexity `medium`; bounded to two production files,
two paired test files, and under two hours of human-equivalent effort.

### U2: Derive and persist role-bound operational evidence

**Changes:** Add a registered `gsd workflow operational-budget` operation with
`record` and `verify` modes. It records an exact delta envelope containing
schema version, shipment/task/session identity, role, closed phase/operation
values, baseline and snapshot digests, exact path-state transitions, and
digests of canonical producer records. Role is derived from a verified active
Ship lease or the verified active Stage checkpoint; callers cannot select a
role. Evidence paths are generated under the configured, contained state root.
The verifier derives candidate operations from validated checkpoint/log/
queue/receipt contents and the shipment/task manifest; a path prefix is only
an observation aid, never authorization. Unknown producers or unmatched
changes fail closed. The v1 adapter may authorize only state actually observed
by v1 or independently evidenced by a validated producer; it must not claim
that v1 captured `.gsd/runtime` state it excluded.

**Files:** `internal/workflow/operational_budget.go` (new),
`internal/workflow/operational_budget_test.go` (new),
`internal/cli/workflow_cmd.go`,
`internal/cli/operational_budget_test.go` (new).
The two new tests pair with their new production files; all four paths are in
the File Budget.

**Verification:** Test valid Stage/Ship records, stale baseline/evidence,
foreign session and task, unsupported phase/operation, malformed producer
records, configured backlog roots, containment failures, and interrupted or
duplicate record attempts. The command must return explicit refusal codes and
must not produce a success-shaped record after any failure. Ship runs
`go test ./internal/workflow ./internal/cli`.

**Estimate:** Size `M`, complexity `medium`; one small operation seam with a
bounded record schema and under two hours of human-equivalent effort.

### U3: Enforce Stage disposition verification

**Changes:** Make `gsd stage verify --shipment <id>` verify the current
Stage-owned operational evidence and active Stage checkpoint through the U2
contract, while retaining all existing Markdown, render, cadence, and DAG
checks. A failure reports the exact evidence/path and does not resolve or
replace Ship's active checkpoint. Verification without an applicable shipment
retains current behavior.

**Files:** `internal/cli/stage_cmd.go`,
`internal/cli/stage_operational_budget_test.go` (new).

**Verification:** Native Stage CLI cases cover a valid Stage disposition,
wrong Stage session, stale evidence, foreign Ship checkpoint, missing evidence,
and no-shipment backward compatibility. Ship runs `go test ./internal/cli`.

**Estimate:** Size `S`, complexity `medium`; one command surface and one
focused test file, under two hours.

### U4: Bind strict leaf capture and pre-commit verification

**Changes:** Extend `gsd gate leaf-diff --capture/--verify` to bind new
snapshots to shipment, task, and active Ship session identity. Verification
uses the shared U2 evidence classifier for controller-created operational
changes but keeps the task File Budget unchanged and fails for every
unmatched delta. Legacy snapshots without embedded identity are accepted only
through their explicit task-finish compatibility inputs and validated
checkpoint evidence.

**Files:** `internal/cli/gate_cmd.go`,
`internal/cli/leaf_diff_operational_test.go` (new).

**Verification:** Exercise the native CLI with a canonical checkpoint/task
log, an allowed task file, an unexpected code/doc file, wrong identity, stale
snapshot, and the unchanged legacy-v1 snapshot path. Ship runs
`go test ./internal/cli`.

**Estimate:** Size `S`, complexity `medium`; one CLI seam and one test file,
under two hours.

### U5: Enforce operational budgets at task-finish

**Changes:** Keep committed deliverable paths checked against the exact
pre-dispatch File Budget. Classify the complete post-snapshot delta with U2
before any success receipt is written. Add the validated operational-evidence
digest/version to the task receipt and require it for receipt reuse. Preserve
the current failure token for out-of-surface changes, with exact path and
authority reason. The task finish operation must not skip tests, relax the
strict leaf boundary, or write a receipt on incomplete verification.

**Files:** `internal/workflow/task_finish.go`,
`internal/workflow/receipts.go`,
`internal/workflow/workflow_test.go`.

**Verification:** Failure-first native task-finish cases cover AC1-AC3, stale
and tampered operational evidence, unchanged task File Budget, receipt
publication ordering, and the v1 active snapshot without rewriting it. Ship
runs `go test ./internal/workflow`.

**Estimate:** Size `M`, complexity `medium`; two production files and the
existing workflow test surface, under two hours.

### U6: Bind pre-PR receipt validity to operational evidence

**Changes:** Extend pre-PR receipt creation and reuse to bind the validated
operational-budget schema and evidence digest. Recompute/verify evidence
lineage before reusing a receipt; a stale, missing, old-schema, or tampered
record is not upgraded or treated as reusable. Keep existing tree, runner,
task receipt, and checkpoint lineage checks intact.

**Files:** `internal/workflow/pre_pr.go`,
`internal/workflow/workflow_test.go`.

**Verification:** Test fresh receipt recording and reuse, stale evidence,
modified checkpoint/log state, legacy receipt refusal, changed identity, and
existing pre-PR reuse invariants. Ship runs `go test ./internal/workflow`.

**Estimate:** Size `S`, complexity `medium`; one runtime file and the existing
workflow test surface, under two hours.

### U7: Document the Stage operation and mirror its template

**Changes:** Update Stage instructions to record the exact operational
disposition through the new GSD operation, then run Stage verification before
handoff. Preserve the active Ship lease/checkpoint and the rule that Stage
does not resume, claim, close, or implement Ship work.

**Files:** `templates/agents/_stage.agent.md.tmpl`,
`templates/self-install/agents/_stage.agent.md.tmpl`,
`.github/agents/_stage.agent.md`,
`.gsd/harness-manifest.yaml`.
The installed agent and manifest entry are tracked mirrors/luggage of the
source templates.

**Verification:** Render/check the self-install mirror and validate front
matter, cross-references, and exact Stage/Ship role boundary wording. Ship
performs the repository template gates; Stage does not run them.

**Estimate:** Size `S`, complexity `low`; a bounded template synchronization,
under two hours.

### U8: Document Ship capture/verification and mirror its templates

**Changes:** Update the Ship agent and `build-feature` skill to capture
shipment/task/session identity in each new leaf snapshot, run strict
pre-commit operational verification, record the task-finish evidence digest,
and require current evidence for pre-PR. Include the legacy-v1 rule and
prohibit replacing the 260-S snapshot or widening the original File Budget.
Preserve the user's preference that Ship delegate coding work to a `mai-code-2`
subagent at `medium` effort, with Ship retaining integration and gate
ownership.

**Files:** `templates/agents/_ship.agent.md.tmpl`,
`templates/self-install/agents/_ship.agent.md.tmpl`,
`templates/skills/build-feature/SKILL.md.tmpl`,
`.github/agents/_ship.agent.md`,
`.github/skills/build-feature/SKILL.md`,
`.gsd/harness-manifest.yaml`.
The two installed files and manifest entries are paired mirrors/luggage of
the three source templates.

**Verification:** Render/check the installed mirrors, validate front matter
and cross-references, and ensure the documented flags match the CLI. Ship
performs the repository template gates; Stage does not run them.

**Estimate:** Size `M`, complexity `low`; three source templates with paired
mirrors, under two hours of human-equivalent effort.

## Dependency Graph

```text
U1 -> U2 -> U3
          -> U4 -> U5 -> U6
U2 -----------------------> U7
U4 ----------------------------> U8
U5 ----------------------------> U8
U6 ----------------------------> U8
U7, U8 -> 252.001-T completion
```

U1 establishes the typed delta contract. U2 implements authority evidence.
Stage and strict leaf verification depend on that shared contract; task-finish
depends on strict verification, and pre-PR depends on the task receipt. Stage
and Ship guidance follows the implemented operations. After harvest, both U7
and U8 must be explicit blockers of existing task 252.001-T, and all eight
new tasks must be members of active shipment 260-S. Preserve its existing
`blocks` edge on 259-S.

## Decisions and Rationale

1. **Keep the leaf verifier strict.** Operational authority is a separate
   typed result, not a bypass inside `VerifyLeafSurfaceBounds`; this prevents
   task deliverables and controller paths from collapsing into one allowlist.
2. **Use one exact-state evidence contract.** Capture path, content/mode state,
   operation, role/phase, and shipment/task/session identity. This is more
   auditable than recognizing categories by location and supports foreign
   state preservation.
3. **Preserve history without silent migration.** New captures use the new
   scope. Declared v1/v3 snapshots have read-only adapters; v1's previously
   unobserved runtime state requires separate validated evidence. Unknown
   schemas and old receipts without the new evidence digest do not pass reuse.
4. **Preserve lease ownership.** Stage validates its own checkpoint and
   disposition; only the Ship owner resumes the active Ship lease using the
   existing same-role checkpoint-attested path.
5. **No new dependency.** Use existing Go JSON, `safefs`, `backlogroot`,
   `checkpoint`, and `session` contracts.

## Risks and Caveats

* **Authority self-assertion:** a path list supplied by an agent is not proof.
  Evidence must be emitted/validated by the registered GSD operation from
  canonical producer state and verified session/checkpoint identity.
* **Observation mismatch:** v1 omitted runtime paths and current source uses v3.
  Keep the original raw digest and lineage, compare only what that version
  observed, and require independent provenance for unobserved state.
* **Foreign changes:** another session may share the same operational root.
  Compare exact before/after state and refuse any unbound mutation, including
  a different checkpoint under a recognized directory.
* **Configured roots:** resolve the active Backlogit root through
  `backlogroot.Resolve`; never assume `.backlogit` or exempt the entire root.
* **Partial writes:** record/verify operations use bounded parsing and atomic
  writes; interruptions leave no success receipt. Recovery reports the exact
  incomplete identity and never overwrites existing evidence.
* **Plan scope:** no new branch, task budget edit, source change by Stage, or
  unrelated stash selection is permitted.

## Plan Hardening Signals

| Signal | Present? | Justification |
|---|---|---|
| Public API, schema, or contract change | yes | Snapshot, operational evidence, and receipt schemas change. |
| Security, auth, permission, or compliance-sensitive behavior | yes | The contract separates controller authority from delegated leaf writes. |
| Migration, backfill, destructive data/config action, or irreversible step | yes | Read-only compatibility is required for a live historical snapshot and receipts; no rewrite is allowed. |
| External integration, operator checkpoint, or external dependency | yes | Stage/Ship checkpoints and the active Ship session are part of recovery. |
| High runtime, rollout, or rollback risk | yes | A shared task-finish gate and pre-PR reuse path can block shipment progression. |

Requires plan hardening: yes

## Plan Hardening

Hardening was required because this plan changes a workflow authorization
contract, reads historical snapshot/receipt schemas, and touches task-finish,
pre-commit, and pre-PR gates. The active 260-S snapshot and Ship checkpoint are
protected inputs: the implementation must not rewrite them, replace the
snapshot, widen 252.001-T's File Budget, or resume/release the Ship lease.

### Reinforcing Context

Consulted the repository Constitution, strict-safety instructions, Go
instructions, current Stage/Ship role boundaries, `internal/gates/leaf_diff.go`,
`internal/workflow/task_finish.go`, `internal/workflow/receipts.go`,
`internal/workflow/pre_pr.go`, `internal/session/lease.go`, and the active
checkpoint evidence. Relevant learnings consulted:
`docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md`
and `docs/compound/2026-05-05-multi-phase-skill-scope-matrix.md`.
Engram CLI binding remains explicitly degraded; direct reads and narrow symbol
lookups are the fallback, not a claim that indexed retrieval succeeded.

### Risky Actions

| ProposedAction summary | targets | change_kind | rollback | approval_required | ActionRisk | ActionResult |
|---|---|---|---|---|---|---|
| Add a separate, versioned operational authority contract to Stage/Ship gates and receipts. | `internal/gates/**`, `internal/workflow/**`, `internal/cli/**`, corresponding tests and workflow templates | code and contract change | Halt before task/PR closure on any uncertainty; revert only the task's own changes in a new safe commit if needed. Never rewrite history or alter pre-existing state. | yes | high | approved |
| Read historical v1/v3 snapshots and receipts without mutating or silently upgrading them. | `.gsd/runtime/tmp/260-S-252.001-T-leaf.json`, snapshot/receipt readers, test fixtures | compatibility change | Disable/refuse the compatibility path and leave the existing snapshot and checkpoint untouched. | yes | high | approved |
| Add the reviewed repair items/dependencies to active shipment 260-S and archive consumed stash 5C59FB86 only after verified assembly. | `.backlogit/queue/260-S.md`, new generated queue items, `.backlogit/stash.jsonl`, Stage checkpoint | backlog state transition | Use only the workspace-local Backlogit CLI. Verify each read-back before proceeding; if assembly or archive read-back fails, stop and preserve the stash and active Ship checkpoint. Use only a supported official restore operation if rollback is necessary. | yes | moderate | approved |

Approval is grounded in the operator's explicit authorization to implement the
recommendation and restage within 260-S. That authorization does not permit
Stage source edits, changing the Ship lease/checkpoint, task-finish attempts,
tests/builds/linters, claim/close, push, PR, or merge.

### Reinforced Verification and Recovery

* The active snapshot must be read and hashed without rewriting; the legacy
  adapter accepts only documented v1/v3 shapes and must preserve the raw source
  digest. Any unknown field/version or missing lineage is a blocker.
* Record and verify operations are bounded, workspace-contained, identity
  checked, and atomic. A record is not accepted merely because its path is
  under `.backlogit/` or `.gsd/runtime/`.
* Each applicable lifecycle gate evaluates the same classifier and current
  evidence digest. A missing, stale, malformed, or mismatched record blocks
  before a success receipt is written or reused.
* AC1 and AC2 are tested together against the native command path; AC3/AC4
  cover foreign-owner and role-boundary cases; AC5/AC7 cover tampering and
  history; AC6 covers configured roots and containment.
* If the workspace executable/source revision relationship is not established,
  Ship must stop before retrying task-finish. Hosted CI alone is insufficient
  for the canonical workspace gate.
* Rollback trigger: any evidence mismatch, foreign-path change, changed task
  File Budget, stale Ship checkpoint, or failed local canonical gate. Response:
  stop, preserve branch/snapshot/lease, publish no success receipt, and return
  the exact blocking contract for operator disposition.
* Operational owner is Ship. No production rollout is in scope. The local
  validation window ends only after all U1-U8 checks, the 260-S assembly
  read-back, successful same-role Ship recovery, and task-finish proof. Ship
  owns subsequent PR/CI/closure gates.

### Review-Gate Capability Contract

Run all always-on plan-review personas and every triggered cross-model
persona. Reviewer subagent dispatch is available in this session. If no
model-specific route is available, declare
`TOOL_DEGRADED: model-specific-review-routing` and
`dispatch_mode: same-model-declared-degradation`; do not skip Architecture,
Agent-Native Parity, or Security Lens. The recorded review must bind this
revision and include literal `dispatch_mode:` and `decision:` markers. Harvest
remains blocked until the manifest admits this exact revision as `PASS`.

## Runtime Verification and Closure

These are Ship-owned checks and are not run during Stage planning.

* U1-U2: targeted Go tests establish version parsing, exact state comparison,
  producer identity, malformed evidence refusal, and workspace containment.
* U3-U4: native `gsd stage verify` and `gsd gate leaf-diff` executions prove
  allowed Stage/Ship operations pass while wrong-role, wrong-phase, wrong-task,
  foreign, and unexpected paths fail.
* U5-U6: native `gsd workflow task-finish` and pre-PR receipt tests prove the
  task budget remains immutable, the 260-S historical snapshot remains
  unchanged, success receipts require complete evidence, and stale receipts
  cannot be reused.
* U7-U8: `gsd render-self --workspace . --check` and the existing frontmatter,
  Markdown, unresolved-variable, and cross-reference gates prove template
  alignment. The operation must not change user-home state.
* End-to-end acceptance must use a disposable in-repository test fixture and
  canonical checkpoint/backlog producers. It must demonstrate AC1-AC7 before
  Ship marks 252.001-T done. A hosted CI pass alone does not substitute for
  the workspace-local canonical gates.
* Closure remains the existing Ship lifecycle. Keep 260-S open and the Ship
  checkpoint active through implementation; only Ship may resume, finish
  tasks, run shipment verification, and prepare later PR work. Any mismatch
  blocks without changing the original snapshot or File Budget.

## Plan Review

Review pass 1: **FAIL** (plan revision 2). See `docs/reviews/workflow-operational-budgets-plan-review.md`.
