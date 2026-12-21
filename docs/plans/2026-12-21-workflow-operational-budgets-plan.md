---
title: "Add workflow operational budgets"
description: "Separate authorized Stage and Ship operational deltas from immutable task deliverable budgets."
plan_id: "workflow-operational-budgets"
revision: 3
source: "docs/decisions/2026-12-21-workflow-operational-budgets-deliberation.md"
review_manifest: docs/reviews/workflow-operational-budgets-plan-review.md
status: "ready-for-delta-review"
source_history:
  - "review attempt 1: FAIL (plan revision 2) -\u003e docs/reviews/workflow-operational-budgets-plan-review.md"
  - "review attempt 2: FAIL (plan revision 3) -\u003e docs/reviews/workflow-operational-budgets-plan-review.md"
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
delta. The same-shipment repair must land before 252.001-T can finish, so the
current equality-to-HEAD task-finish path cannot be used: a narrow recovery
path must verify the original task commit against the original snapshot, then
independently account for every later Stage and repair commit through 260-S.
No commit may be hidden, dropped, or reclassified by directory.

Authority must come from an authenticated GSD invocation context, the active
role lease/checkpoint, and canonical producer records. No caller-supplied role,
session ID, operation, or path list may create authority. A delegated leaf
must carry a distinct leaf invocation context even when it shares the
workspace and parent task; absent or ambiguous controller context fails
closed. No public record-writing CLI or MCP operation is added.

The active 260-S snapshot at
`.gsd/runtime/tmp/260-S-252.001-T-leaf.json` declares
`git-index-status-and-backlog-jsonl/v1`; current `internal/gates/leaf_diff.go`
accepts only `git-index-status-and-backlog/v3`. Preserve the original snapshot
byte-for-byte and include a read-only compatibility path. Before any retry,
Ship must establish whether the workspace-local executable matches current
source. The preserved Ship checkpoint
`.backlogit/checkpoints/checkpoint-20261221-025718.json` is the active recovery
record; earlier 021704, 024811, and 025056 records are resolved. Stage must use
the existing guarded handoff operations before the new verifier exists; it
must not modify the active Ship checkpoint or run task-finish.

## Scope and Non-goals

In scope: Stage/Ship role and phase authority; checkpoint, task-log, lifecycle
queue, receipt, and contained persistent runtime deltas; strict pre-commit,
task-finish, receipt-reuse, pre-PR, and Stage verification; explicit snapshot
and receipt compatibility; fail-first tests using canonical producers; and
one recovery-only historical verification route for 260-S / 252.001-T.

Out of scope: task File Budget migration or widening, blanket directory
exemptions, snapshot replacement/rebaseline, a new lease transfer state,
general sandbox/retention work, unrelated stash entries, source execution by
Stage, release/PR/merge actions, a new external dependency, a general
historical-task mode, or a new public CLI/MCP evidence-recording surface.

## Requirements Trace

| Requirement | Implementation | Acceptance evidence |
|---|---|---|
| R1: Keep deliverables distinct from workflow authority. | U1, U2, U5 | AC1, AC2 |
| R2: Derive authority from role, phase, operation, identity, and configured root. | U2, U3, U4 | AC2, AC4, AC6 |
| R3: A delegated leaf cannot perform controller-only writes. | U2-U4, U8-U9 | AC2, AC4 |
| R4: Preserve foreign state by exact state, not category. | U1, U2 | AC3 |
| R5: Validate containment, shape, identity, and fail closed. | U1, U2 | AC2, AC3, AC6 |
| R6: Apply one classifier at strict pre-commit, task-finish, receipt/pre-PR, and Stage verification. | U2-U7 | AC1, AC4, AC5 |
| R7: Keep product ownership/digests separate from versioned operational authority; define history policy. | U1, U2, U5-U7 | AC5, AC7 |
| R8: Define Stage/Ship responsibilities without expanding to unrelated agents. | U2-U4, U8-U9 | AC4 |
| AC1: Canonical checkpoint/log delta passes without changing the File Budget. | U2, U4-U6 | Native task-finish acceptance |
| AC2: Unexpected, wrong-session/task, or unknown operational writes fail. | U2-U6 | Negative native gate cases |
| AC3: Foreign checkpoint/log changes remain blocked. | U1-U4 | Before/after path-state tests |
| AC4: Valid Stage/Ship rows pass; wrong role/phase and leaf escalation fail. | U2-U4, U8-U9 | Role/phase matrix |
| AC5: Tampered evidence/digests invalidate receipts and pre-PR reuse. | U5-U7 | Reuse refusal cases |
| AC6: Configured roots work; malformed/outside paths and observation cases fail closed. | U1-U4 | Containment and root matrix |
| AC7: Historical v1 snapshots/receipts are read-only and never silently upgraded. | U1, U5-U7 | Legacy compatibility cases |

## Implementation Units

### U1: Model exact deltas and versioned snapshots

**Changes:** Extend the leaf-delta model to retain exact before/after path
state, including existence, mode, raw digest, index/worktree state, and
capture lineage. Add a separate workflow-delta classifier; keep
`VerifyLeafSurfaceBounds` strict for leaf deliverables. Pin the version
semantics: v1 reads only its recorded Git/index and Backlogit JSONL state and
never claims `.gsd/runtime` observations; v3 preserves the current source
behavior (`git-index-status-and-backlog/v3`, Git status plus the configured
Backlogit roots, with `.gsd/runtime` excluded from Git-status discovery); v4
is the new capture contract and explicitly observes bounded persistent
operational runtime state. The v4 capture file is excluded by exact path;
explicit ephemeral/database exclusions remain narrow and tested. Legacy
conversion is in-memory only and cannot rewrite or replace the source.

**Files:** `internal/gates/leaf_diff.go`,
`internal/gates/operational_budget.go` (new),
`internal/gates/leaf_diff_test.go`,
`internal/gates/operational_budget_test.go` (new).
The two production files are passengers; each new or existing test file is
explicitly budgeted. No existing exact-stem test is omitted.

**Verification:** Test v1/v3/v4 decode and observation policy, exact state
deltas, unknown-scope refusal, immutable capture-path handling,
ignored/persistent runtime observation, malformed paths, and
changed/deleted/mode-modified foreign files. Write tests first. Ship runs
`go test ./internal/gates`.

**Estimate:** Size `M`, complexity `medium`; bounded to two production files,
two paired test files, and under two hours of human-equivalent effort.

### U2: Derive controller authority and operation evidence

**Changes:** Add private workflow APIs that consume a host-authenticated GSD
invocation context and the verified active role lease/checkpoint. The context
must identify `controller` versus `delegated_leaf`; it is supplied by the
agent runtime, not a CLI argument, environment override, or workspace
document. A delegated leaf receives no controller capability, even when it
shares the workspace and parent task. If the host cannot supply a unique
controller context, refuse controller evidence. Do not add a public
record/verify command or MCP tool. Do not accept caller-selected role, session
ID, operation, or operational path list.

Define the closed role × phase × operation × producer matrix in code and tests.
Stage planning/disposition may account only for its validated Stage
checkpoint, reviewed planning artifacts, and canonical Backlogit operations.
Ship dispatch/task-finish may account only for its active Ship checkpoint,
task-log and task-receipt producers. Ship pre-PR may read verified receipts
and create only the pre-PR receipt. Delegated leaves remain limited to the
task File Budget and cannot publish or resolve controller records. Apply the
same matrix to code and documentation tasks; path prefixes only locate
observations and never grant authority. Caller-supplied path lists are
preservation hints only and cannot enter the authorization result.

Evidence is selected by canonical producer identity and sequence, never mtime
or “latest file” globbing. Require exactly one record for each authorized
transition; reject missing, duplicate, partial, stale, conflicting, or
out-of-order records. The chain is one-way: immutable baseline and trusted
lease/checkpoint identity → canonical producer transition → exact observed
path-state validation → downstream task receipt → pre-PR receipt. A receipt
never authorizes its own publication; its digest excludes its own output path
and includes the normalized prior evidence chain.

Keep package boundaries explicit: `internal/gates` owns pure path-state and
classifier types; `internal/session` validates runtime actor context against
the role lease; `internal/workflow` selects canonical producers and orders
evidence; CLI code calls existing workflow entry points without exposing a
new evidence-recording surface. `internal/gates/skillc_evidence.go` consumes
serialized receipt fields and must not import `internal/workflow`.

**Files:** `internal/workflow/operational_budget.go` (new),
`internal/workflow/operational_budget_test.go` (new),
`internal/session/invocation.go` (new),
`internal/session/invocation_test.go` (new). Keep the durable lease schema
unchanged; invocation context is runtime-only and must not persist a bearer
secret into workspace files.

**Verification:** First prove that the supported GSD host supplies a
runtime-only actor context that distinguishes controller and delegated-leaf
invocations and binds the controller to its active lease. If it does not,
stop before implementation and report the missing trust contract; never
replace it with an environment variable or caller-supplied session ID. Then
test the full role/phase/operation/producer matrix, valid and invalid host
contexts, a delegated leaf in the same workspace and parent task,
duplicate/conflicting records, stale chain, configured backlog roots,
containment failures, and receipt publication ordering. Assert no public
record command/tool is registered. Ship runs the targeted workflow and
session packages.

**Estimate:** Size `M`, complexity `high`; one private evidence contract plus
bounded session integration and paired tests.

### U3: Enforce Stage disposition verification

**Changes:** Extend the existing `gsd stage verify` flow to validate a current
Stage checkpoint and its exact operational transitions whenever the active
Stage context names a shipment. Do not add a new public command or shipment
flag. Keep Markdown, render, cadence, and DAG checks. A failure reports exact
paths and authority reasons and never resolves or replaces Ship's checkpoint.
For this first handoff, Stage uses existing guarded checkpoint/Backlogit
read-backs; it must not require the U3 verifier before Ship implements it.

**Files:** `internal/cli/stage_cmd.go`,
`internal/cli/stage_operational_budget_test.go` (new).

**Verification:** Native Stage CLI cases cover valid disposition, wrong
invocation, stale evidence, foreign Ship checkpoint, missing evidence, and
no-active-shipment backward compatibility. Ship runs the targeted CLI tests.

**Estimate:** Size `S`, complexity `medium`; one existing command and one
focused test file.

### U4: Bind strict leaf capture and pre-commit verification

**Changes:** Extend existing leaf snapshot capture to v4 with shipment/task
identity from the verified Ship context. Pre-commit verification uses the
shared classifier for validated controller transitions but keeps the task
File Budget strict and rejects every unmatched delta. Preserve explicit
read-only v1/v3 adapters; caller-supplied operational paths remain
preservation hints and never authorize writes.

**Files:** `internal/cli/gate_cmd.go`,
`internal/cli/leaf_diff_operational_test.go` (new).

**Verification:** Exercise the existing CLI with canonical checkpoint/task
log producers, allowed task files, unexpected code/docs, wrong actor/task,
stale snapshot, and the unchanged legacy-v1 snapshot. Ship runs the targeted
CLI tests.

**Estimate:** Size `S`, complexity `medium`; one existing command seam and one
test file.

### U5: Verify the original task at its historical commit

**Changes:** Keep the normal task-finish path unchanged for ordinary tasks.
For only `260-S` / `252.001-T`, select a recovery-only historical path from
the validated Stage disposition; no caller flag can opt into it. The Stage
disposition binds each Stage-owned commit to exact declared paths and
before/after digests; each repair commit must map to exactly one harvested
task receipt. Parse the
original v1 snapshot read-only, verify its raw digest and baseline
`ba092c02ee243de9850c8000f0a2a7578db4a0c4`, and verify original task commit
`5b2052ec1d0df0876ad9739427ad15d69f5f1488` contains exactly the immutable
two-file File Budget. Require candidate HEAD to descend from that task commit.
Walk the first-parent chain from the task commit to candidate HEAD and map
every intervening commit exactly once to either a validated Stage
disposition commit or a completed repair task in active 260-S. Reject merges,
unmapped commits, duplicate mappings, wrong budgets, incomplete dependencies,
and mismatched tree/path states. Do not rebaseline, rewrite the snapshot, or
turn the later repair paths into passengers of 252.001-T.

Only after the chain and all predecessor receipts validate may task-finish
publish a v2 task receipt. It records distinct `task_head_sha` and
`verified_candidate_head_sha`, the original snapshot digest, unchanged
File-Budget digest, and the digest of the ordered operational chain. The
receipt excludes its own output path from the evidence it attests. No success
receipt is written on partial verification.

**Files:** `internal/workflow/task_finish.go`,
`internal/workflow/receipts.go`,
`internal/workflow/task_finish_operational_budget_test.go` (new).

**Verification:** Native task-finish tests prove the original two-file commit
passes only after all 260-S predecessors are complete; missing, reordered,
duplicate, conflicting, merged, or unbudgeted intervening commits fail.
Verify the original snapshot bytes and File Budget remain unchanged and that
the ordinary current-HEAD path remains strict. Ship runs targeted workflow
tests.

**Estimate:** Size `L`, complexity `high`; historical recovery and receipt
publication across a verified commit chain.

### U6: Preserve operational evidence through receipt consumers

**Changes:** Upgrade task-receipt parsing to schema `2.0.0` with the distinct
task/candidate heads and evidence digests. Update historical lineage and
Skill-C evidence consumers to retain and validate those fields. Schema
`1.0.0` receipts remain readable for audit only; they are never upgraded,
reused as current evidence, or accepted as a v2 task-finish/pre-PR proof.
Reject multiple eligible receipts, stale sequence numbers, or conflicting
identity rather than choosing by modification time.

**Files:** `internal/workflow/lineage.go`,
`internal/gates/skillc_evidence.go`,
`internal/workflow/lineage_operational_budget_test.go` (new),
`internal/gates/skillc_evidence_test.go`.

**Verification:** Test legacy audit-only handling, v2 lineage round-trip,
wrong task/shipment/session, changed evidence digest, duplicate/conflicting
receipt selection, and ancestry against the current candidate. Ship runs the
targeted workflow and gates tests.

**Estimate:** Size `M`, complexity `medium`; two production consumers and
paired focused tests.

### U7: Bind pre-PR receipt validity to operational evidence

**Changes:** Extend pre-PR receipt creation and reuse to bind schema v2 and
the validated ordered evidence-chain digest. Recompute the chain before
reuse; missing, stale, legacy, or tampered records are refused. Keep existing
tree, runner, task receipt, and checkpoint lineage checks intact.

**Files:** `internal/workflow/pre_pr.go`,
`internal/workflow/pre_pr_operational_budget_test.go` (new).

**Verification:** Test fresh receipt recording/reuse, stale evidence,
modified checkpoint/log, legacy receipt refusal, changed identity, and
existing pre-PR reuse invariants. Ship runs targeted workflow tests.

**Estimate:** Size `S`, complexity `medium`; one runtime file and focused
tests.

### U8: Document Stage disposition and mirrors

**Changes:** Document the role/phase/producer matrix, authenticated invocation
context, exact path-state checks, and fail-closed behavior. For this handoff,
Stage must use the existing checkpoint and Backlogit operations and must not
wait for the future verifier. Preserve the active Ship lease/checkpoint;
Stage does not resume, claim, close, or implement Ship work.

**Files:** `templates/agents/_stage.agent.md.tmpl`,
`templates/self-install/agents/_stage.agent.md.tmpl`,
`.github/agents/_stage.agent.md`,
`.gsd/harness-manifest.yaml`.

**Verification:** Render/check mirrors and validate front matter,
cross-references, and the Stage/Ship role boundary. Ship performs these
repository checks; Stage runs none.

**Estimate:** Size `S`, complexity `low`.

### U9: Document Ship capture, recovery, and verification

**Changes:** Update Ship and `build-feature` instructions to use v4 for new
captures, keep the 260-S v1 snapshot immutable, apply the historical
task-finish route only to the validated 260-S/252.001-T disposition, and
preserve the task-versus-candidate head distinction in receipts. Include
pre-commit, task-finish, receipt-reuse, pre-PR and P-014 canonical local
verification. Preserve the user's request to delegate coding to a
`mai-code-2` subagent at `medium`; the leaf receives no controller capability,
and Ship retains integration and gate ownership.

**Files:** `templates/agents/_ship.agent.md.tmpl`,
`templates/self-install/agents/_ship.agent.md.tmpl`,
`templates/skills/build-feature/SKILL.md.tmpl`,
`.github/agents/_ship.agent.md`,
`.github/skills/build-feature/SKILL.md`,
`.gsd/harness-manifest.yaml`.

**Verification:** Render/check the installed mirrors, validate front matter
and cross-references, and ensure the documented flow matches the implemented
contracts. Ship performs repository quality gates; Stage runs none.

**Estimate:** Size `M`, complexity `low`; three source templates with paired
mirrors.

## Lifecycle Applicability and Evidence Selection

The shared contract is mandatory for every Stage/Ship operation that changes
observed workflow state, independent of whether the task is code or
documentation. The Stage verifier runs it when the active Stage context has a
shipment; an ordinary Stage session without shipment state keeps current
behavior. Ship applies it at dispatch/pre-commit, task-finish, receipt reuse,
and pre-PR. Callers may provide preserved-path hints to avoid overwriting
foreign state, but those hints never authorize a path or transition.

Resolve one authority source per operation: the unique active role lease plus
its currently referenced, matching checkpoint, then the canonical producer
record for the operation. Do not select by directory scan, mtime, or a
caller-supplied path. A stale checkpoint, multiple active candidates, an
identity conflict, or a gap/duplicate in producer sequence is a hard refusal.
The historical 260-S recovery path additionally requires the preserved Ship
checkpoint `checkpoint-20261221-025718.json`, a Stage disposition checkpoint
bound to 260-S/252.001-T, and a complete first-parent commit chain from
5b2052e to candidate HEAD. Resolved historical checkpoints are read-only
context; they cannot override the active checkpoint.

| Role and phase | Canonical producer | Authority boundary |
|---|---|---|
| Stage planning/harvest/disposition | Verified Stage lease/checkpoint, reviewed plan/review artifacts, Backlogit operation records | Only declared Stage artifacts and validated queue/shipment transitions; no source or Ship-lease writes |
| Ship dispatch | Verified Ship lease/checkpoint and v4 snapshot capture | Only baseline and session/task identity capture |
| Ship implementation | Leaf task commit plus Ship-owned checkpoint/task-log producers | Leaf commit stays inside its immutable File Budget; controller artifacts require controller invocation context |
| Ship task-finish | Historical chain verifier for 260-S/252.001-T; normal verifier otherwise | Verify all prior transitions, then emit one downstream task receipt |
| Ship pre-PR | Validated task/rubber-duck receipts and candidate tree | Read verified evidence and emit only the pre-PR receipt |
| Delegated leaf | Its own delegated invocation context | File Budget only; cannot create, resolve, or reuse controller evidence |

## Dependency Graph

```text
U1 -> U2 -> U3
          -> U4 -> U5 -> U6 -> U7
U2 ---------------------------> U8
U2 -> U3 -> U8
U2 -> U4 -> U9
U5 -> U9
U6 -> U9
U7 -> U9
U8, U9 -> 252.001-T completion
```

U1 defines exact path state and snapshot compatibility. U2 defines trusted
authority, the matrix, and one-way evidence ordering. U3 and U4 integrate
Stage and leaf verification. U5 validates the original task plus every
intervening same-shipment commit; U6 and U7 preserve that proof through
consumers and pre-PR. U8/U9 document the same contract. All nine harvested
tasks must be members of active shipment 260-S, with the final documentation
task(s) transitively blocking existing 252.001-T. Preserve 260-S's existing
`blocks` edge on 259-S.

## Decisions and Rationale

1. **Keep the leaf verifier strict.** Operational authority is a separate
   typed result, not a bypass inside `VerifyLeafSurfaceBounds`; this prevents
   task deliverables and controller paths from collapsing into one allowlist.
2. **Use trusted, exact-state evidence.** The actor class comes from the
   runtime invocation context and is bound to the verified role lease and
   checkpoint. Canonical producer transitions and exact path state—not
   directory names, caller IDs, or hashes alone—authorize an operational
   delta.
3. **Keep evidence one-way.** Baseline/lease → canonical operation → observed
   transition → task receipt → pre-PR receipt. A receipt cannot validate its
   own write; conflicting or duplicate evidence blocks.
4. **Preserve history without silent migration.** v1 and v3 snapshots stay
   immutable and retain their distinct observer semantics. New captures use
   v4. Schema-1 receipts are audit-only; schema-2 receipts bind task and
   candidate heads separately.
5. **Use recovery only for the blocked task.** Historical verification is
   gated by the validated Stage disposition and exact 260-S/252.001-T
   identity; the normal current-HEAD path remains unchanged.
6. **Preserve lease ownership.** Stage uses its own checkpoint and existing
   guarded operations. Only Ship resumes the active Ship lease through the
   same-role checkpoint-attested path.
7. **No new dependency or public evidence API.** Keep the operational
   evaluator private to GSD's workflow packages and reuse Go JSON, `safefs`,
   `backlogroot`, `checkpoint`, and `session`.

## Risks and Caveats

* **Authority self-assertion:** session IDs and content hashes alone do not
  prove who performed an operation. Require a host-authenticated
  controller/leaf invocation context bound to the active lease; if unavailable,
  fail closed. No new public caller-written evidence API is allowed.
* **Evidence self-authorization:** publish receipts only after validating
  earlier producer transitions. Canonical selection is by unique producer ID
  and sequence; ambiguous or duplicate records fail closed.
* **Observation mismatch:** v1 omitted `.gsd/runtime`; current v3 excludes it
  from Git-status discovery while separately observing configured Backlogit
  roots. Preserve each version's raw bytes and observer semantics; never
  synthesize unobserved state.
* **Foreign changes:** another session may share the same operational root.
  Compare exact before/after state and refuse any unbound mutation, including
  a different checkpoint under a recognized directory.
* **Historical closure:** the original task commit is not current HEAD after
  same-shipment repair. The recovery path must verify the original two-file
  delta and every intervening first-parent commit; missing or duplicate
  evidence is a blocker, not a reason to reset the baseline.
* **Configured roots:** resolve the active Backlogit root through
  `backlogroot.Resolve`; never assume `.backlogit` or exempt the entire root.
* **Partial writes:** private evidence validation uses bounded parsing and
  atomic downstream receipt writes; interruption leaves no success receipt.
  Recovery reports exact incomplete identity and never overwrites evidence.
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
pre-commit, and pre-PR gates. The safety mode is **investigate-first**, followed
by **freeze-scope** to shipment 260-S, task 252.001-T, and the per-unit File
Budgets below. The active 260-S snapshot and Ship checkpoint are protected
inputs: the implementation must not rewrite them, replace the snapshot, widen
252.001-T's File Budget, or resume/release the Ship lease.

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
| Add a private, versioned operational authority contract and recovery-only historical verification for 260-S/252.001-T. | `internal/gates/**`, `internal/workflow/**`, `internal/session/**`, corresponding tests and workflow templates | code and contract change | Halt before task/PR closure on any uncertainty; preserve original snapshot, File Budget, lease, and checkpoints. Never rewrite history or alter pre-existing state. | yes | high | approved |
| Read historical v1/v3 snapshots and v1 receipts without mutating or silently upgrading them; emit v2 receipts only after complete chain verification. | `.gsd/runtime/tmp/260-S-252.001-T-leaf.json`, snapshot/receipt readers, test fixtures | compatibility change | Refuse historical verification and leave the existing snapshot/checkpoints untouched. | yes | high | approved |
| Add the reviewed repair items/dependencies to active shipment 260-S and archive consumed stash 5C59FB86 only after verified assembly. | `.backlogit/queue/260-S.md`, new generated queue items, `.backlogit/stash.jsonl`, Stage checkpoint | backlog state transition | Use only the workspace-local Backlogit CLI. Verify each read-back before proceeding; if assembly or archive read-back fails, stop and preserve the stash and active Ship checkpoint. Use only a supported official restore operation if rollback is necessary. | yes | moderate | approved |

Approval is grounded in the operator's explicit authorization to implement the
recommendation and restage within 260-S. That authorization does not permit
Stage source edits, changing the Ship lease/checkpoint, task-finish attempts,
tests/builds/linters, claim/close, push, PR, or merge.

### Reinforced Verification and Recovery

* Read and hash the active snapshot without rewriting it. v1/v3 readers preserve
  their declared observation sets; v4 defines the full new observation set.
  Unknown fields/versions or missing lineage block.
* Every lifecycle gate uses the same classifier and uniquely selected
  producer chain. No success receipt is written/reused before the whole chain
  and the caller's controller context validate.
* AC1/AC2 use native producers and gates; AC3/AC4 cover foreign state and
  controller/leaf separation; AC5/AC7 cover tampering, duplicate evidence,
  historical receipts, and ordered commits; AC6 covers configured roots and
  containment.
* The historical route verifies baseline→original task commit separately from
  original task commit→candidate HEAD. It requires exact completion evidence
  for every intervening commit and never mutates the immutable File Budget.
* If the workspace executable/source revision relationship is not established,
  Ship must stop before retrying task-finish. Hosted CI alone is insufficient
  for the canonical workspace gate.
* Rollback trigger: any evidence mismatch, foreign-path change, changed task
  File Budget, stale Ship checkpoint, or failed local canonical gate. Response:
  stop, preserve branch/snapshot/lease, publish no success receipt, and return
  the exact blocking contract for operator disposition.
* Operational owner is Ship. No production rollout is in scope. The local
  validation window ends only after all U1-U9 checks, the 260-S assembly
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

* U1-U2: targeted Go tests establish v1/v3/v4 observer semantics, exact state
  comparison, authenticated controller/leaf context, producer identity,
  malformed evidence refusal, and workspace containment.
* U3-U4: native `gsd stage verify` and `gsd gate leaf-diff` executions prove
  allowed Stage/Ship operations pass while wrong-role, wrong-phase, wrong-task,
  foreign, and unexpected paths fail.
* U5-U7: native task-finish, lineage, Skill-C and pre-PR tests prove the
  original task commit is exactly the two-file budget, every later commit is
  accounted for, the historical snapshot stays byte-identical, and v1
  receipts cannot be reused as v2 evidence.
* U8-U9: `gsd render-self --workspace . --check`, `gofmt`, `go vet ./...`,
  `golangci-lint run`, `go build -o .bin/gsd.exe ./cmd/gsd`, targeted Go tests,
  and the existing frontmatter,
  Markdown, unresolved-variable, and cross-reference gates prove template
  alignment and compilation. Ship runs these checks; Stage runs none. The
  operation must not change user-home state.
* End-to-end acceptance must use a disposable in-repository test fixture and
  canonical checkpoint/backlog producers. It must demonstrate AC1-AC7 before
  Ship marks 252.001-T done. A hosted CI pass alone does not substitute for
  the workspace-local canonical gates.
* Closure remains the existing Ship lifecycle. Keep 260-S open and the Ship
  checkpoint active through implementation; only Ship may resume, finish
  tasks, run shipment verification, and prepare later PR work. Any mismatch
  blocks without changing the original snapshot or File Budget.

## Plan Review

Review pass 2: **FAIL** (plan revision 3). See `docs/reviews/workflow-operational-budgets-plan-review.md`.
