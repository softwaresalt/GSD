---
plan_id: workflow-operational-evidence-native-producers
revision: 2
plan_revision: 2
plan_path: docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md
title: "Account for workflow operational evidence with cooperative native producers"
description: "Separate lease-bound, producer-validated Stage and Ship operational deltas from immutable task deliverable budgets, with an exact historical route for 260-S / 252.001-T."
doc_type: plan
status: planned
source: docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md
source_spec: docs/product-specs/2026-12-21-workflow-operational-evidence-native-producers-spec.md
source_stash_id: "5C59FB86"
supersedes_plan: docs/plans/2026-12-21-workflow-operational-budgets-plan.md
supersedes_review: docs/reviews/workflow-operational-budgets-plan-review.md
feature_id: "253-F"
shipment_id: "260-S"
created_at: "2026-12-21T05:45:00Z"
revised_at: "2026-12-21T06:05:00Z"
workflow_pr_mode: combined
enforce_session_per_shipment: true
implementation_branch: feat/hermetic-git-binding-fixtures
requires_plan_hardening: "yes"
plan_hardening_status: hardened
verification_cadence: per_task_full
skip_plan: false
skip_review: false
force_harvest_no_gates: false
review_manifest: docs/reviews/workflow-operational-evidence-native-producers-plan-review.md
predecessor_history:
  - "predecessor plan workflow-operational-budgets revision 3: review attempt 2 FAIL (0 P0 / 3 P1) -> docs/reviews/workflow-operational-budgets-plan-review.md; preserved immutable and superseded by this lineage because operator Option A changed R3/AC4/D10"
source_history:
  - "review attempt 2: FAIL (plan revision 2) -\u003e docs/reviews/workflow-operational-evidence-native-producers-plan-review.md"
---

# Account for Workflow Operational Evidence with Cooperative Native Producers

## Problem Frame

`internal/workflow/task_finish.go` verifies that committed task paths stay
inside the immutable File Budget, then `gates.ComputeLeafDeltaAtHead`
(`internal/gates/leaf_diff.go:376`) compares the dispatch snapshot with the full
observed tree and hands every changed path to `gates.VerifyLeafSurfaceBounds`
(`:431`), which rejects any Backlogit storage path through
`backlogroot.IsStoragePath`. A legitimate controller checkpoint or task log
written during a task therefore fails with
`RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`. That blocked 252.001-T
(`.backlogit/checkpoints/checkpoint-20261221-021704.json` and
`.backlogit/logs/252.001-T.jsonl`).

The repair keeps 252.001-T's File Budget exactly
`internal/gates/branch_binding.go` and `internal/gates/branch_binding_test.go`,
keeps its v1 snapshot `.gsd/runtime/tmp/260-S-252.001-T-leaf.json` (baseline
`ba092c02ee243de9850c8000f0a2a7578db4a0c4`) byte-for-byte, and lands inside the
same active shipment `260-S` as prerequisite tasks that block 252.001-T.

### Supersession of the predecessor lineage

The predecessor plan `workflow-operational-budgets` (revision 3) and its manifest
(attempt 2 FAIL, 0 P0 / 3 P1; cap `internal/review/reviewrecord.go:64-73`) stay
unchanged as audit history. They required a host-authenticated
controller-versus-leaf invoker (D10). No such primitive exists:
`internal/workflow/workspace.go:37-50` takes a caller `--session-id` and skips the
check when session enforcement is off; `internal/session/lease.go:440-455`
(`Verify`) and `:670-686` (`verifiedLease`) only compare that id to the active
lease. The operator accepted **Option A**
(`docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md`),
which changes R3, AC4 and D10. This plan is a materially different contract in a
new lineage with its own review budget, not a renamed copy. Revision 1 of this
plan received review attempt 1 (FAIL, 10 consolidated P1) recorded in the review
manifest; this revision 2 addresses every P1 and is the single targeted second pass.

### Honest residual limit

Evidence is **cooperative**. The CLI cannot authenticate its invoker, and
`session.Verify` is not claimed to. A deliberate hostile same-user process holding
copied credentials is not distinguished from the controller; the repository threat
model (`AGENTS.md` lines 38-46) does not promise that defense. Two further
consequences are stated, not hidden:

1. A leaf that inherits the controller's `GSD_SESSION_ID` and runs the public
   `gsd checkpoint create` (which does not verify a lease) or a Backlogit mutation
   produces bytes indistinguishable from controller evidence. The contract
   therefore **detects only invalid evidence**: wrong agent, wrong session, wrong
   shipment, malformed, non-canonical, unclaimed, unknown-class, rewritten-prefix,
   non-member and budget-section writes. It does not detect a well-formed write by
   the wrong actor. Leaf containment is the edit-only dispatch contract (U18) plus
   strict before/after state verification, not authentication.
2. `.gsd/runtime/**` (receipts, snapshots) and other classes excluded by
   `excludedLeafRuntimePath` (`leaf_diff.go:489-497`) are **not observed** by leaf
   verification. Receipt trust comes only from consumer recomputation (U14, U15).
   Snapshot capture (`gsd gate leaf-diff --capture`) carries no authority: a
   snapshot is a baseline that must equal HEAD and is only meaningful when
   verified; authority is evaluated at verification, not capture.

## Scope and Non-goals

In scope: a closed, shared classifier for operational deltas; lease/role/phase
authority; canonical producer validators; exact-state delta accounting; read-only
v1 snapshot compatibility; one recovery-only historical route for exactly
260-S / 252.001-T; a v2 task receipt for that route only; consumer and pre-PR chain
revalidation; pre-commit wiring through one declared, bounded CLI surface;
Stage/Ship/build-feature documentation.

Out of scope: File Budget migration or widening, `allowed_files`, blanket
directory exemptions, snapshot replacement or rebaseline, a new lease state or
role-transfer API, host identity or invoker authentication, sandbox/retention
work, unrelated stash entries (33FF1749, 21CEFF44, A92174A4 and others), a public
evidence-recording CLI or MCP tool, a second shipment, a new branch/worktree, and
any Stage execution of builds, tests or linters. The only CLI surface change is
the three optional identity flags on `gsd gate leaf-diff --verify` (U13).
`internal/workflow/close.go` is unchanged: the pre-PR receipt stays schema 1.0.0
(`close.go:444-476` accepts only that), so a v1 pre-PR receipt with recomputed
task-chain validation is chosen over a pre-PR schema bump.

## Requirements Trace

| ID | Requirement | Units | Acceptance evidence |
|---|---|---|---|
| R1 | Deliverables distinct from operational evidence | U1, U2, U11 | AC1, AC2 |
| R2 | Authority from lease role/session/phase, operation, root, identity | U3-U6 | AC2, AC4, AC6 |
| R3 (changed) | Controller categories accepted only via canonical producers; invalid evidence is refused; leaf containment is the edit-only dispatch contract plus strict state verification; no invoker authentication | U2-U6, U13, U16-U18 | AC2, AC4 |
| R4 | Foreign state preserved by exact bytes/mode/existence | U1, U2, U5 | AC3 |
| R5 | Containment, shape, identity, fail closed; enforcement-off fails closed for this classification | U2-U6 | AC2, AC4, AC6 |
| R6 | One classifier at pre-commit, task-finish and the historical route; receipt consumers recompute the historical chain | U6, U11-U15 | AC1, AC5 |
| R7 | Historical v1 snapshots/receipts read-only | U1, U9, U10, U14 | AC5, AC7 |
| R8 | Stage/Ship/build-feature responsibilities defined without scope sprawl | U3, U16-U18 | AC4 |
| R9 | Historical route for 260-S / 252.001-T exact accounting | U7-U10, U12, U15 | AC8 |

AC1-AC8 are defined with failure-first conditions in
`docs/product-specs/2026-12-21-workflow-operational-evidence-native-producers-spec.md`.
Row coverage for AC4: every matrix row below names an enforcement point
(unit); rows with no code consumer are marked documentation-only and are tested
only as template content (AC4 is scoped to code-enforced rows 2, 4, 5, 6, 7, 8).

## Path-Class Partition and Closed Validator Set

Every observed changed path is first mapped by one pure, total function
`PathClass(path)` in U2 to **exactly one class**. The mapping uses only the
canonical path (`validLeafPath`: rejects `\`, `:`, NUL, empty, `.`/`..`, non-clean
segments), the configured backlog root (never a hard-coded `.backlogit`), the task
File Budget and the Part B baseline. Backlog-root and storage-prefix comparison is
case-insensitive (matching `backlogroot.IsStoragePath`); claim keys are the
canonical spelling. Classes are pairwise disjoint by construction; the one
permitted collision is `foreign` against `deliverable` (both exact-path sets), which
is refused as an overlap. Recognizing a class grants **no** authority: each class
has one validator that separately accepts or refuses.

| Class | Paths | Validator | Accepts only when (state transition) |
|---|---|---|---|
| deliverable | Exact path in the task's `## File Budget` (`TaskOwnedPaths` reads git blobs) | V-DELIV | Path in the immutable budget; in the historical route, HEAD blob equals the task commit blob |
| checkpoint | `<root>/checkpoints/<name>.json` | V-CHECKPOINT | absent-to-present only; `checkpoint.ClassifyBytes` valid V1; Ship record: `agent=ship`, `session_id` in the Ship session set, `context.shipment_id` equals the shipment. Any modification or deletion of a baseline-present record is refused |
| log | `<root>/logs/<stem>.jsonl` | V-LOG | Stem is the id of a shipment member; absent-to-present (wholly new) or prefix-preserving append: SHA-256 of the first `baseline.Size` bytes of the current file equals the baseline raw digest; every appended line is bounded, parses as one JSON object; truncation or deletion refused |
| queue | `<root>/queue/<stem>.md` | V-QUEUE | Frontmatter `id` equals stem; id is a shipment member (live manifest) or a `harvest_ids` entry named by the Stage disposition; the `## File Budget` section parsed by `parseWorkflowFileBudget` from the file equals the same parse of the baseline-commit blob (new items: created-only with a single budget heading, then immutable); more than one File Budget heading refused |
| stash | `<root>/stash.jsonl`, `<root>/archive/stash.jsonl` | V-STASH | Row 1 (Stage) only, via committed commit-level accounting; refused in every Ship window |
| tool-state | Closed code table of tool-managed files under the root (`hooks_queue.jsonl`, `telemetry.jsonl`, `memories.json`, Backlogit database files, `.locks/**`), enumerated from the preserved snapshot and the live root | V-TOOLSTATE | Accepted without content validation only in rows that legitimately run Backlogit (4, 7, Stage row 1); names not in the table (including `registry.yaml` and any config) are refused. Honest limit: content is not authenticated |
| foreign | Exact Part B paths from `.gsd/worktree-baseline.json` | V-FOREIGN | The path must not appear in the delta `Changes` at all (before/after `LeafPathState` carries mode and existence; digests alone cannot see chmod). Baseline determines membership only |
| other | Everything else (source, tests, config, `.gitignore`, `.gsd/**` except excluded runtime, templates, schemas, any unlisted backlog path) | none | Always refused |

`.gitignore`, `.gsd/config.yaml` and `.gsd/carry-forward.yaml` are **not** admitted
in any task window (a newly ignored untracked file would escape observation); they
are admitted only as budgeted deliverables or as commit-level Stage paths.

Commit-level validators (historical route and Row 1 only; they classify a *commit's
actual path set*, never a declaration):

| Validator | Accepts a commit only when |
|---|---|
| V-STAGE-COMMIT | Every path in `git diff-tree --no-commit-id --name-only -r -z <sha>` is in the Stage allow set: prose `.md` under the configured docs root (including memory, reviews, closure, plans, decisions, product-specs), `<root>/{queue,checkpoints,logs}/**` through their class validators, `<root>/stash.jsonl`, `<root>/archive/stash.jsonl`. Hard deny: `cmd/`, `internal/`, `templates/`, `schemas/`, `scripts/`, `.github/`, `.gsd/`, `tests/`, `*.go`, `*.yaml`, `*.tmpl`, and every path in any 260-S task File Budget. The commit must also be listed in the Stage disposition with a matching path-set digest |
| V-REPAIR | The commit's path set is a subset of exactly one repair task's File Budget, that task has a passing task receipt, and the commit is an ancestor of (or equal to) that receipt's `head_sha` |

Honest limit: V-LOG and V-TOOLSTATE cannot prove authorship of an appended line or
a tool-managed write, only validity, membership, prefix preservation and
closed-class membership. This is cooperative evidence.

## Authority Inputs

- One enforcement reader: `workflow.SessionEnforcement` (`workspace.go:329-349`).
  Absent config or unset key means `false`, which **refuses** for this
  classification (it is not the same default as the unexported
  `session.enforceSessions`). Authority is resolved **lazily**: only when the delta
  contains at least one non-deliverable path. A budget-only delta keeps today's
  strict path and behavior, including when enforcement is off (regression-tested).
- Lease: `session.Status(shipment)` must show `status=active`, role `ship`, the
  expected `pr_mode` and `phase=executing` for Ship rows. **Ship session set** =
  `lease.SessionID` ∪ `lease.History[].SessionID` for the same shipment, so an
  attested `gsd session resume` (which changes `lease.SessionID`) does not turn the
  controller's own earlier records into "another session". Row 1 additionally
  records the lease fingerprint (`session_id`, `role`, `phase`, `attempt`) read with
  `gsd session status --shipment <id> --json`; "unchanged" means these four values
  are equal (`updated_at_utc`, usage and brief fields may change).
- Identity for `gsd gate leaf-diff --verify`: optional `--shipment`, `--task`,
  `--session-id` (with `GSD_SESSION_ID` fallback). They are required only when the
  delta contains a non-deliverable path and then fail closed naming the missing
  value. No other flag or command is added.

## Per-Operation Authority Matrix

Phase vocabulary: **lease phase** (Ship rows) is the lease `phase`, currently
`executing` or `in_branch_closed` (`lease.go:69-70`); **checkpoint phase** is the V1
`phase` string. They are separate columns. Stage holds no lease. `enforce_session_per_shipment=false`
fails closed in every row that needs a lease.

| # | Operation | Producer (exact) | Lease phase / checkpoint phase / session | Allowed transition | Rejected crossing | Admitted state | Enforcement point |
|---|---|---|---|---|---|---|---|
| 1 | Stage readiness / disposition (documentation-only except the historical consumer) | `gsd checkpoint create` (agent `stage`), `backlogit` CLI for queue/shipment/stash, Stage literal-pathspec commit | no lease held; lease must remain role `ship`, `executing`, fingerprint unchanged; checkpoint phase `stage-disposition` for the disposition record; session = the Stage record's own `session_id`, never a Ship session | Stage docs, new backlog items, shipment membership for `harvest_ids`, stash archive, one disposition checkpoint | Stage writing source/tests/config/templates, Ship checkpoint, lease, or File Budget; any Stage commit after the disposition commit | V-STAGE-COMMIT paths, V-CHECKPOINT (stage), V-QUEUE, V-STASH | U8 (consumer); U16 documents |
| 2 | Ship dispatch capture | `gsd gate leaf-diff --capture` | none required (a baseline carries no authority; it must still equal HEAD) | Write one snapshot under `.gsd/runtime/tmp` | Capture over committed leaf work, rebaseline | capture file only (unobserved) | Documentation-only (U17) |
| 3 | Leaf editing | Edit-only worker (U18 contract, not authenticated) | no GSD identity claimed | Edit budgeted files | Any non-deliverable write; the verifier refuses invalid, unclaimed or foreign ones; a well-formed write by the wrong actor is the stated residual limit | V-DELIV only | U13 verify |
| 4 | Controller checkpoint / log | `gsd checkpoint create` (agent `ship`); logs only as a by-product of `backlogit update`, `backlogit move` and `backlogit shipment add` (never authored directly) | lease `executing`; checkpoint phase from the Ship phase set `{task-finish-blocked, stage-disposition-required, executing, handoff, session_complete}`; session in the Ship session set | One new Ship checkpoint, appended logs for member items | Other session/agent/shipment record, rewritten log prefix, non-member log, deletion | V-CHECKPOINT, V-LOG, V-QUEUE, V-TOOLSTATE | U4, U5 |
| 5 | Pre-commit verification | `gsd gate leaf-diff --verify --shipment --task --session-id` while HEAD equals snapshot HEAD | lease `executing`; session in the Ship session set | Delta = budget paths plus validated operational paths | Any unclaimed, doubly claimed, other-class or foreign delta | V-DELIV + operational validators; strict budget unchanged | U6, U13 |
| 6 | Commit | Ship literal-pathspec commit | lease `executing` | Commit only File Budget paths; operational files stay uncommitted until after task-finish | Operational or unrelated paths in the task commit | committed range path set subset of budget | U11 |
| 7 | Task-finish / receipt | `gsd workflow task-finish` | lease `executing`; session in the Ship session set | Ordinary: head == HEAD, budget-only commits, delta accounted (re-run after the runner), writes v1 receipt. Historical (260-S/252.001-T only, no flag): chain-verified, full delta classified, writes v2 receipt | Unmapped commit, merge, reorder, duplicate, budget drift, partial success, state change during the run | all validators | U11, U12 |
| 8 | Receipt reuse / pre-PR | `gsd workflow pre-pr`, `internal/workflow/lineage.go` batch, `reusableTaskFinishReceipt` | lease `executing`; session in the Ship session set | Recompute the task chain from `task_head_sha` to `verified_candidate_head_sha`; require that head to be an ancestor of the pre-PR candidate; reuse only if recomputation passes; pre-PR receipt stays 1.0.0 | v1 receipt where v2 is required (decided by identity), `2.0.0` for any other identity, tampered digest, stale head | verified receipts only | U14, U15 |
| 9 | Close | `gsd shipment close-bundle` (in-branch mode; unchanged `close.go`) | lease `in_branch_closed` | Consume the v1 pre-PR anchor | Treating a task receipt as a pre-PR anchor; Stage closing | existing `PrePRCloseAnchor` contract | Documentation-only |
| 10 | Recovery | Ship: checkpoint-attested `gsd session resume` (one fresh Ship session, resumed before any snapshot window); Stage: `gsd checkpoint scan` and its own checkpoint | same-role only | Resume exactly one valid owner record | Cross-role resume, hueless/ambiguous/malformed record, Stage touching Ship checkpoint/lease, a resume or checkpoint resolve inside a snapshot window | one valid owner-matching V1 record | Documentation-only |

## Stage Disposition Checkpoint Contract

One record per shipment and task, produced by `gsd checkpoint create` (agent
`stage`), checkpoint `phase: stage-disposition`, with all fields under the open
`context` object (top-level keys stay inside the V1 schema, which has
`additionalProperties: false`; the schema is unchanged):

```json
"context": {
  "shipment_id": "260-S",
  "task_id": "252.001-T",
  "stage_disposition": {
    "stage_commits": [ { "sha": "<40-hex>", "paths_sha256": "<64-hex>" } ],
    "final_commit_paths": [ "<repo-relative path>" ],
    "stage_checkpoints": [ { "path": "<repo-relative path>", "sha256": "<64-hex>" } ],
    "lease_fingerprint": { "session_id": "...", "role": "ship", "phase": "executing", "attempt": 1 }
  }
}
```

- `paths_sha256` is the SHA-256 of the LF-joined, byte-sorted path list printed by
  `git diff-tree --no-commit-id --name-only -r -z <sha>` (NUL split, each path
  followed by one LF). Stage can compute it with that git command and a standard
  SHA-256 utility; no new command is added.
- `stage_commits` is in first-parent chain order and lists every Stage commit
  *before* the self-introducing commit.
- The self-introducing commit is the unique chain commit that **adds** the
  disposition checkpoint file; its path set must equal `final_commit_paths` plus the
  checkpoint file itself (the record cannot contain its own SHA).
- `stage_checkpoints` lists the exact paths and SHA-256 of **uncommitted Stage
  records** that were created inside the original snapshot window and have no
  `context.shipment_id` (for example `checkpoint-20261221-025056.json`,
  `agent=stage`, `phase=intake-complete`); they are resolved by exact digest, not by
  live identity.
- Selector: exactly one `agent=stage`, `phase=stage-disposition` record whose
  `context.shipment_id` and `context.task_id` match; zero or two refuse. Its
  `session_id` must not be in the Ship session set. No Stage commit may follow the
  self-introducing commit; later Stage work requires a new route decision, not a
  second record.
- The three existing Stage commits to account are `f3000d8f81dff2b7f79043121183562da3b27cf9`,
  `d02bbb58ff49f0a1cf41e9c5cb830c62c2392d1c` and
  `6c0c032197784620076f8b40250b812d1a1bc843`. Their path sets contain only docs and
  the Stage checkpoint `checkpoint-20261221-050953.json`, all inside the Stage allow set.

## Historical Route (260-S / 252.001-T only; no caller flag)

Selected by exact identity, never by a flag or by receipt content. The pinned
constants live in one named table with a documented sunset (remove after
252.001-T closes): shipment `260-S`; task `252.001-T`; task commit
`5b2052ec1d0df0876ad9739427ad15d69f5f1488`; baseline
`ba092c02ee243de9850c8000f0a2a7578db4a0c4`; v1 snapshot path
`.gsd/runtime/tmp/260-S-252.001-T-leaf.json` with raw SHA-256
`51ea1eda427aa4ceb8f308be511fa6aadbe13533116c87301b9003e55f4d57ba`. A `2.0.0`
receipt for any other identity is refused. The branch for this route runs in
`RunTaskFinish` **before** the generic `changeBase`/`outsideOwned` committed-path
check (`task_finish.go:146-155`), which would otherwise reject the legitimate Stage
and repair commits, and it replaces that check only for this identity.

1. Load the v1 snapshot through the U1 read-only adapter; require its raw SHA-256
   and `head_sha` to equal the pinned values. Ordinary `--baseline` loading still
   refuses v1.
2. Verify the task commit has parent equal to the baseline and changes exactly the
   two-file budget; require the budget blobs at HEAD to equal the task commit blobs
   and no later chain commit touches them.
3. Require HEAD to descend from the task commit; walk the first-parent chain; reject
   merges.
4. Map each intervening commit exactly once: a Stage commit through V-STAGE-COMMIT
   (listed in the disposition, matching `paths_sha256`, in order, plus the unique
   self-introducing commit), or a repair commit through V-REPAIR. Unmapped,
   duplicate, reordered, extra or path-set-mismatched entries fail. Repair commits
   must precede nothing in the chain that is unmapped.
5. **Classify the full snapshot-to-current delta** (the thing that originally
   failed) with the U6 classifier in historical mode using the v1 adapter: every
   changed path gets one class. Paths that are clean at HEAD and touched only by
   mapped chain commits are accounted at commit level; uncommitted paths are
   classified live (Ship checkpoints `021704`, `024811`, `025718` under the Ship
   session set; `logs/252.001-T.jsonl` by prefix; the three dirty queue files by
   V-QUEUE; tool-state by the closed table; `stage_checkpoints` entries by exact
   digest; Part B paths by V-FOREIGN). A v1/v3 observation difference
   (`.engram`, `.copilot`) must compare equal; `.gsd/runtime` is never claimed as
   observed.
6. Run the remaining task-finish steps: line-ending preflight, selective tests
   (`Executed` evidence is required downstream by `skillc_evidence.go:132` and
   `lineage.go:765`), re-run the delta classification after the runner and before
   writing, and the Skill-C candidate check with `Candidate.HeadSHA` equal to the
   verified candidate head.
7. Emit one v2 receipt (`2.0.0`): `task_head_sha`, `verified_candidate_head_sha`,
   snapshot digest, File Budget digest, ordered accounting digest;
   `head_sha` mirrors `task_head_sha` so v1 readers keep working and per-path lineage
   (`lineage.go:880-925`) still holds because no later commit touches the two
   budget paths. `owned_paths_digest` is computed at `task_head_sha`. No partial
   success.

Ordering constraint: all Stage and repair commits must precede the pre-PR receipt
because `CodeTreeOID` (`internal/workflow/git_tree.go:307`) ignores only pure-prose
`.md` under backlog roots, docs/memory, docs/reviews and docs/closure, so tracked
checkpoint `.json` or non-prose commits after a receipt invalidate its reuse.
Commits after `verified_candidate_head_sha` (for example other 260-S task commits)
are governed by their own receipts and the existing per-path lineage; this plan adds
no new rule for them, and only requires `verified_candidate_head_sha` to be an
ancestor of the pre-PR candidate (row 8).

### Bootstrap constraint (documented risk)

Until U11 and U13 land, repair tasks U1-U10 are verified by today's strict path,
which fails on any controller artifact written between a task's snapshot and its
finish. Interim Ship discipline for U1-U10: between snapshot capture and
`task-finish`, make **no** controller write and **no Backlogit invocation of any
kind** (even a read may touch `hooks_queue.jsonl`, telemetry, database or `.locks`),
and perform no `gsd session resume`, checkpoint creation or checkpoint resolution.
If one is unavoidable, discard only that task's uncommitted leaf work and redispatch
with a fresh snapshot captured before any leaf edit. Never recapture over committed
leaf work, rebaseline or widen a budget. U11-U18 are verified by the new path.
U16-U18 are **not** the docs-only route: their budgets are under `templates`,
`.github` and `.gsd` and prose `.agent.md`/`skill.md` names, all deny-listed by
`internal/docsonlycheck/docsonlycheck.go:34-42`, so they take the code route with a
snapshot, `--baseline`, `--owned` and a selective runner.

## Implementation Units

Task IDs below are predicted from the monotonic Backlogit counters (features max
252-F; tasks use `<feature>.NNN-T`); they are bound to actual IDs after harvest and
a mismatch is repaired by one metadata revision. Every new test helper and type in
`internal/workflow` uses a distinct prefix (`operational`, `historicalChain`,
`receiptV2`) so it cannot collide with the 6000-line `workflow_test.go`; test
names avoid the existing `Historical` verification-batch symbols and `-run`
filters use the new prefixes. Tests are hermetic: they synthesize a v1 snapshot and
temporary Git repositories; the real 260-S artifacts are checked only by Ship at
runtime. Each unit is sized to 90-120 minutes or less.

### U1 (253.001-T): Model exact deltas and read-only v1 snapshot compatibility

- **Domain**: Go gates, leaf snapshot and delta model.
- **Wave**: 1.
- **Depends on**: none.
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/gates/leaf_diff.go`
- `internal/gates/leaf_diff_test.go`

#### Changes

Add an additive `Changes` field (`json:"changes,omitempty"`) to `LeafDeltaReport`
carrying per changed path the before and after `LeafPathState` (existence, mode,
digests, status); `ChangedPaths` and `VerifyLeafSurfaceBounds` stay strict and
unchanged. Export one read-only in-memory loader, `LoadLegacyLeafSnapshotV1`, for
the `git-index-status-and-backlog-jsonl/v1` shape (same path/state shape, 3113
entries in the preserved capture) plus a compare entry point that treats v1/v3
observation differences (`.engram`, `.copilot`) as equal and never claims
`.gsd/runtime`; it never rewrites the source file. `LoadLeafDispatchSnapshot` and
the v3 path still refuse v1. `PartitionLeafBaselineState` (`:96-155`), which hard-codes
`.backlogit` prefixes and has no production caller, is deleted or reduced to a
thin wrapper so no hard-coded backlog prefix survives in this file. `gates` must not
import `internal/checkpoint` or `internal/session` (both import `gates`).

#### Verification

Failure-first tests: exact before/after state on modified, deleted and mode-changed
paths; synthesized v1 decode without mutation (byte equality); v1/v3 equality for
tracked `.engram` and `.copilot`; unknown-scope refusal; v3 runtime exclusion not
broadened; `Changes` omitted from marshalled output when empty. Ship runs
`go test ./internal/gates`.

### U2 (253.002-T): Add the path-class partition and exactly-one classifier

- **Domain**: Go gates, pure classifier.
- **Wave**: 2.
- **Depends on**: U1 (253.001-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/gates/operational_accounting.go`
- `internal/gates/operational_accounting_test.go`

#### Changes

Implement `PathClass` (the disjoint partition above) over canonical paths, the
validator identifiers, and a pure `AccountOperationalDelta` that takes the U1 changes
plus injected per-class validator callbacks and an allowed-validator set for the
operation row (supplied by U3, which owns the row mapping). Zero classes, two
classes (including foreign-versus-deliverable), the `other` class, an unknown
validator, a validator not permitted for the row, missing evidence, or ambiguity is a
refusal naming the path. Pure: no file, process, checkpoint or session access, so it
cannot create an import cycle.

#### Verification

Table tests for the partition (every class, mixed-case backlog root, `.git`
segments, trailing dot/space, reparse-style and outside-root spellings), AC2/AC3/AC4
(duplicate class, unclaimed path, foreign mutation incl. chmod and delete, unknown
validator), and a no-overlap property test across a generated path set. Ship runs
`go test ./internal/gates`.

### U3 (253.003-T): Derive lease role, phase and session authority

- **Domain**: Go workflow, authority and operation matrix.
- **Wave**: 3.
- **Depends on**: U2 (253.002-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_authority.go`
- `internal/workflow/operational_authority_test.go`

#### Changes

Encode only matrix rows with a code consumer (4, 5, 6, 7, 8) as a table mapping row to
permitted lease role/phase/status and the allowed-validator set handed to U2. Resolve
authority from `session.Status` with `status=active`, build the Ship session set
(`SessionID` ∪ `History`), use the single enforcement reader
`workflow.SessionEnforcement` (absent or false refuses), and resolve lazily (only
when asked about a non-deliverable path). Missing lease, role/phase mismatch,
session outside the set, or enforcement off is a closed refusal. Code and test names
state that this does not authenticate the invoker. Rows 1-3, 9 and 10 stay
documentation-only (no authority code). No new lease state, no public command.

#### Verification

Matrix tests for every encoded row with allowed and crossing cases, enforcement off,
missing config, missing lease, resumed-session history, and a budget-only regression
(enforcement off, no lease, still passes the strict path). Ship runs
`go test ./internal/workflow -run Operational`.

### U4 (253.004-T): Validate checkpoint and task-log producers

- **Domain**: Go workflow, producer validators.
- **Wave**: 4.
- **Depends on**: U3 (253.003-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_producers.go`
- `internal/workflow/operational_producers_test.go`

#### Changes

V-CHECKPOINT: use `checkpoint.ClassifyBytes` / `ValidateCheckpointPayload`.
`internal/checkpoint` itself imports `gates`, `ops`, `procexec`, `backlogroot` and
`schemas`; `workflow` already imports `session`, which imports `checkpoint`, so
`workflow -> checkpoint` adds no cycle, while `gates -> checkpoint` would (hence U1/U2
stay pure). Enforce the transition rules in the class table: absent-to-present only,
agent, session set and `context.shipment_id` (missing fails closed), phase in the
Ship phase set. V-LOG: contained, bounded read; stem is a shipment member; wholly-new
or prefix-preserving append by hashing the first `baseline.Size` bytes of the current
file and comparing to the baseline raw digest; each appended line bounded and one
JSON object; truncation or deletion refused. Backlog root via `backlogroot`, never
hard-coded. Each validator hashes the bytes it reads and compares to the delta
`after` digest, size and mode (refuse on mismatch).

#### Verification

Valid checkpoint fixtures are produced by the real `gsd checkpoint create` code path
(`checkpoint.Create` with a runner) or a contract fixture that matches the canonical
writer's golden bytes, never hand-built JSON; valid log fixtures follow the canonical
Backlogit event line shape recorded in the fixture. Failures: wrong agent, session,
shipment; missing shipment; wrong phase; malformed; duplicate key; modified or
deleted baseline record; rewritten prefix; truncation; non-member log; digest
mismatch between delta and read. Ship runs `go test ./internal/workflow -run Operational`.

### U5 (253.005-T): Validate queue, tool-state, stash and foreign-state producers

- **Domain**: Go workflow, producer validators.
- **Wave**: 4.
- **Depends on**: U3 (253.003-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_state_producers.go`
- `internal/workflow/operational_state_producers_test.go`

#### Changes

V-QUEUE per the class table (id equals stem, shipment member or harvest id, File
Budget section parsed with `parseWorkflowFileBudget` at both blobs and equal,
single heading, new-item created-only). V-TOOLSTATE: closed code table enumerated
from the preserved snapshot and the live root layout; unlisted names refused.
V-STASH: refuses in every Ship window. V-FOREIGN: refuses any Part B path that appears
in `Changes`, using `gates.LoadWorktreeBaseline` for membership only and
before/after `FileMode`/existence for chmod and delete (a path unchanged is simply
absent from the delta; this is stated, so "unchanged foreign paths pass" is by
construction). Symlink/reparse and outside-root paths refused.

#### Verification

Budget-edit refusal; duplicate budget heading; new-item path; tool-state in and out
of the table (`registry.yaml` refused); foreign mutate, delete and chmod refusal;
configured non-default backlog root; containment failures. Ship runs
`go test ./internal/workflow -run Operational`.

### U6 (253.006-T): Expose one classifier entry point with bound reads

- **Domain**: Go workflow, shared classifier facade.
- **Wave**: 5.
- **Depends on**: U4 (253.004-T), U5 (253.005-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_classifier.go`
- `internal/workflow/operational_classifier_test.go`

#### Changes

Export `ClassifyOperationalDelta(ctx, Request) (Result, error)` where `Request`
carries workspace, operation row, shipment, task, session, the `LeafDeltaReport`
with `Changes`, the baseline snapshot, and a mode (`ordinary` or `historical`). It
composes U2-U5, performs lazy authority resolution, and returns a deterministic
result digest over the sorted path-class-validator-state tuples. It is the single
caller-facing entry used by U11, U12 and U13 so no consumer re-composes validators.
`workflow` already provides the callable surface to `cli`.

#### Verification

End-to-end table: valid operational delta passes; unclaimed, doubly classed, wrong
session, enforcement off with an operational path, and digest-mismatch cases refuse;
the result digest is stable and changes when any accepted path byte changes. Ship runs
`go test ./internal/workflow -run Operational`.

### U7 (253.007-T): Walk and constrain the historical first-parent chain

- **Domain**: Go workflow, Git topology.
- **Wave**: 3.
- **Depends on**: U2 (253.002-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/historical_chain.go`
- `internal/workflow/historical_chain_test.go`

#### Changes

Given task commit and candidate head, verify ancestry; require the task commit's
parent to equal the pinned baseline and its path set to equal the budget; enumerate
the first-parent chain with each commit's sorted path set and its path-set digest;
reject merges; apply the V-STAGE-COMMIT allow/deny path classes to each commit's
actual path set; assert the two budget blobs at the candidate equal the task commit
blobs. Holds the pinned-constant table (shipment, task, task commit, baseline,
snapshot SHA-256) with its sunset note. Pure Git plumbing via the existing fixed-argv
helpers; no mapping logic.

#### Verification

Real temporary-repository tests (not this checkout): linear chain, merge commit,
wrong parent, widened task commit, non-descendant head, a declared-but-source path
set (`internal/` in a Stage commit) refused, later commit touching a budget path
refused. Ship runs `go test ./internal/workflow -run historicalChain`.

### U8 (253.008-T): Bind commits to Stage dispositions and repair receipts

- **Domain**: Go workflow, historical accounting.
- **Wave**: 6.
- **Depends on**: U6 (253.006-T), U7 (253.007-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/historical_accounting.go`
- `internal/workflow/historical_accounting_test.go`

#### Changes

Parse and validate the Stage Disposition Checkpoint Contract above (location under
`context.stage_disposition`, digest algorithm, unique record selector, unique
self-introducing commit, `stage_checkpoints` digests, Stage session outside the Ship
session set, no later Stage commit). Map every chain commit exactly once to a
V-STAGE-COMMIT entry or a V-REPAIR receipt (path set subset of one repair budget,
passing receipt, commit ancestor of the receipt `head_sha`). Run the full
snapshot-to-current delta step through the U6 classifier in historical mode. Produce
the ordered accounting digest. Missing, duplicate, unmapped, reordered, extra or
path-set-mismatched entries fail.

#### Verification

Failure-first AC8 tests with synthesized fixtures that mirror the three Stage commit
path-set shapes and a synthetic repair commit; every failure mode; full-delta classification
including a resumed-session Ship checkpoint and a Stage record admitted only by
digest. Ship runs `go test ./internal/workflow -run historicalChain`.

### U9 (253.009-T): Define the v2 historical task receipt and its required-predicate

- **Domain**: Go workflow, receipts.
- **Wave**: 7.
- **Depends on**: U8 (253.008-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/receipts.go`
- `internal/workflow/receipts_v2_test.go`

#### Changes

Add the v2 task receipt (schema `2.0.0`) with `task_head_sha`,
`verified_candidate_head_sha`, snapshot digest, File Budget digest and accounting
digest; `head_sha` mirrors `task_head_sha`. Ordinary tasks keep writing v1. The
pre-PR receipt schema stays `1.0.0`. Add `taskReceiptRequiresV2(shipment, task)`,
decided **by identity** from the pinned table (never from receipt content), and a
validator that refuses `2.0.0` for any other identity. The receipt lives under
`.gsd/runtime`, which is excluded from leaf observation, so no self-path exclusion is
needed (drop that wording).

#### Verification

Round-trip; ordinary-path v1 unchanged; identity predicate (the pinned identity
requires v2; any other identity with `2.0.0` refused; hand-written v1 for the pinned
identity refused). Ship runs `go test ./internal/workflow -run receiptV2`.

### U10 (253.010-T): Accept the v2 task receipt in Skill-C evidence

- **Domain**: Go gates, Skill-C evidence.
- **Wave**: 8.
- **Depends on**: U9 (253.009-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: low.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/gates/skillc_evidence.go`
- `internal/gates/skillc_evidence_test.go`

#### Changes

`validateTaskReceipt` (`skillc_evidence.go:117-119`, `schema_version != "1.0.0"`)
also accepts `2.0.0` with the additional fields. `ModeTaskFinishCandidate`
(`:147-158`) compares the v2 `verified_candidate_head_sha` to `opts.HeadSHA` and
treats `task_head_sha` by ancestry; persisted and pre-PR modes accept v2 with the
same fields. The file must not import `internal/workflow`, `internal/checkpoint` or
`internal/session`. The tokenomics ledger reads receipts generically
(`internal/tokenomics/ledger.go:646-700`) and `internal/cli/review_cmd.go:1310-1338`
only calls `EvaluateSkillCEvidence`; neither needs an edit.

#### Verification

v1 and v2 acceptance in every mode, tamper refusal, head-mismatch refusal for the v2
candidate mode, unknown schema refusal. Ship runs `go test ./internal/gates -run SkillC`.

### U11 (253.011-T): Apply the classifier on the ordinary task-finish path

- **Domain**: Go workflow, task-finish.
- **Wave**: 6.
- **Depends on**: U6 (253.006-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/task_finish.go`
- `internal/workflow/task_finish_operational_test.go`

#### Changes

Replace the direct `VerifyLeafSurfaceBounds` call for non-docs tasks with: the
deliverable-class delta through the unchanged strict verifier plus non-deliverable
paths through `ClassifyOperationalDelta`. Keep `--head == HEAD`, budget immutability
and v1 receipts. Lease/enforcement resolution is lazy (non-deliverable paths only);
budget-only deltas keep today's path. **Re-run delta capture and classification after
the selective-test runner and before the receipt is written**, refusing if the result
digest differs from the pre-run digest. Filter `CapturePath` from `Changes` as it is
filtered from `ChangedPaths`. `reusableTaskFinishReceipt` (`:276`) is untouched here
(it keeps requiring `1.0.0`); U12 changes it after the U9 predicate exists.

#### Verification

AC1/AC2/AC3 native `task-finish` cases; ordinary strictness regression; enforcement
off with budget-only delta passes (existing
`TestWorkflowTaskFinishAcceptsCommittedHeadLeafSnapshot`-style cases keep passing);
state change during the runner refused. Ship runs `go test ./internal/workflow -run 'TaskFinish|operational'`.

### U12 (253.012-T): Add the exact 260-S / 252.001-T historical route

- **Domain**: Go workflow, recovery-only task-finish route.
- **Wave**: 9.
- **Depends on**: U8 (253.008-T), U9 (253.009-T), U10 (253.010-T), U11 (253.011-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/task_finish.go`
- `internal/workflow/task_finish_historical_test.go`

#### Changes

Implement the Historical Route steps 1-7: branch on the pinned identity before the
generic committed-path check, call U7/U8, run the remaining task-finish steps, and
write the v2 receipt only on complete success. No flag opts in; any other task stays
on the ordinary path. `reusableTaskFinishReceipt` (`task_finish.go:276`) uses the U9
predicate: for the pinned identity a `2.0.0` receipt is reusable only through this
route and v1 is refused; for every other identity v1 remains required and `2.0.0` is
refused, so a v2 receipt otherwise falls through to full re-verification. Extract the route body into a function in U8's file only if it
exceeds the two-hour bound; otherwise keep it local. No rebaseline, snapshot rewrite
or budget change. The literal invocation Ship uses is recorded in U17.

#### Verification

AC8 native tests with synthesized fixtures: passes after all repair receipts exist;
each failure mode refuses; snapshot bytes and File Budget unchanged; Skill-C
candidate check uses the verified candidate head; v2 never written on partial
success; `reusableTaskFinishReceipt` v1/v2 matrix by identity. Ship runs `go test ./internal/workflow -run 'TaskFinish|historicalChain'`.

### U13 (253.013-T): Wire pre-commit leaf verification to the classifier

- **Domain**: Go CLI, gate leaf-diff.
- **Wave**: 6.
- **Depends on**: U6 (253.006-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/cli/gate_cmd.go`
- `internal/cli/gate_leaf_diff_operational_test.go`

#### Changes

`gsd gate leaf-diff --verify` (`gate_cmd.go:114`) keeps strict leaf checks for
deliverable paths and calls `workflow.ClassifyOperationalDelta` for others. Add the
three optional flags `--shipment`, `--task`, `--session-id` (env `GSD_SESSION_ID`
fallback), required only when a non-deliverable path is present, failing closed with
the missing value named. `--capture` is unchanged and carries no authority (stated in
help text). Caller `--allowed-paths` stay budget hints; V-DELIV derives the budget
from `TaskOwnedPaths` when `--task` is given. The snapshot decode at `:229-236` is
routed through the U1 loaders; a legacy v1 snapshot is refused in `--verify` unless
the historical route is the caller (the CLI reports `LEGACY_SNAPSHOT_REFUSED`).
Filter `CapturePath` from `Changes` and keep `Changes` `omitempty` in output.

#### Verification

CLI cases: valid operational delta; unexpected path; wrong session; missing flag
named; legacy v1 snapshot refused; budget-only verify with no identity still passes.
Ship runs `go test ./internal/cli -run LeafDiff`.

### U14 (253.014-T): Preserve the v2 chain through lineage consumers

- **Domain**: Go workflow, lineage.
- **Wave**: 9.
- **Depends on**: U9 (253.009-T), U10 (253.010-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/lineage.go`
- `internal/workflow/lineage_receipt_v2_test.go`

#### Changes

Every receipt consumer in `lineage.go` uses the U9 predicate: the batch loader
(`:138-150`, which copies only a subset of fields) retains the v2 fields;
`validateWorkflowCachedTaskEvidence` (`:745-766`), `workflowTaskReceiptFresh`
(`:1042`), the sibling-lineage block (`:1279-1300`, `:1344-1357`),
`workflowShipmentOwnedPathUnion` (`:1473-1510`) and the non-batch paths
(`:885-896`, `:1500`) accept v2 only for the pinned identity and refuse v1 there; for
every other identity `2.0.0` is refused. Recompute the v2 chain from `task_head_sha`
to `verified_candidate_head_sha` through the U8 accounting and require tampering of
digest, head, identity or producer record to fail.

#### Verification

Tampered accounting digest, stale head, v1-where-v2-required, `2.0.0` for another
identity, producer-record and identity tampering, per-path lineage still passing at
`head_sha`. Ship runs `go test ./internal/workflow -run 'receiptV2|Lineage'`.

### U15 (253.015-T): Recompute the v2 chain in pre-PR and reuse

- **Domain**: Go workflow, pre-PR.
- **Wave**: 10.
- **Depends on**: U12 (253.012-T), U14 (253.014-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/pre_pr.go`
- `internal/workflow/pre_pr_historical_chain_test.go`

#### Changes

Pre-PR and receipt reuse (`pre_pr.go:185-214`, before the reuse decision) require
`verified_candidate_head_sha` to be an ancestor of the pre-PR candidate and re-run the
chain recomputation through the shared lineage batch. Commits after the verified head
are not re-mapped (row 8). The pre-PR receipt stays `1.0.0`; `close.go:444-476` is not
touched. If a failing test proves that the lineage change alone suffices, `pre_pr.go`
stays a passenger and only the test is added.

#### Verification

Ancestor refusal, non-ancestor candidate, later non-Stage commit after the verified
head (accepted when it does not touch the budget), tampered accounting digest, reuse
refusal on stale head, pre-PR receipt schema still `1.0.0`. Ship runs
`go test ./internal/workflow -run 'PrePR|receiptV2'`.

### U16 (253.016-T): Document the Stage disposition contract

- **Domain**: Stage template, self-install and installed mirrors.
- **Wave**: 11.
- **Depends on**: U13 (253.013-T), U15 (253.015-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: low.
- **Harness declaration**: `harness-surface:none`; templates, mirrors and registry only, **code route** (not docs-only).

#### File Budget

- `templates/agents/_stage.agent.md.tmpl`
- `templates/self-install/agents/_stage.agent.md.tmpl`
- `.github/agents/_stage.agent.md`
- `.gsd/harness-manifest.yaml`

#### Changes

Document: matrix rows 1 and 10; the Stage Disposition Checkpoint Contract above
(`context.stage_disposition` fields, the `paths_sha256` algorithm and git command, the
self-introducing commit rule, exact-digest `stage_checkpoints`, one record, created
last in the final Stage commit with memory docs inside that commit and no later Stage
commit or checkpoint); the explicit active-shipment assembly variant (add harvest
members to an active shipment, `blocks` edge on an active task, lease fingerprint
read with `gsd session status --shipment <id> --json`); the cooperative-evidence
limit; and that `gsd stage verify` always evaluates `pre_claim`
(`internal/cli/stage_cmd.go:153-156`), so it is not valid for an already-active
shipment. The Stage mutations stay on documented Backlogit commands. Do not add or
remove `checkpoint-producer` markers (`schemas/checkpoint-producer-inventory.json`
is outside the budget) and keep the Stage token ceiling (`_stage` <= 10600 tokens;
aggregate contract in `verifyworkspace/wave4_prompt_diet_and_surfaces_contract_test.go`).

#### Verification

Objective checks Ship runs: `.\.bin\gsd.exe render-self --workspace . --check --json`
reports zero changes before editing; after `render-self` the reported `changes`
equal exactly this unit's budget paths; never hand-edit the `.github` mirror or any
checksum; the rendered Stage agent contains the phrases `stage-disposition`,
`paths_sha256`, `stage_checkpoints`, `cooperative` and the `pre_claim` note; existing
template contract tests and the manifest validation assertions stay true. Ship uses
the code route: leaf snapshot, `--baseline`, `--owned`, selective runner.

### U17 (253.017-T): Document Ship capture, recovery and verification

- **Domain**: Ship template, self-install and installed mirrors.
- **Wave**: 12.
- **Depends on**: U16 (253.016-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: low.
- **Harness declaration**: `harness-surface:none`; templates, mirrors and registry only, **code route**.

#### File Budget

- `templates/agents/_ship.agent.md.tmpl`
- `templates/self-install/agents/_ship.agent.md.tmpl`
- `.github/agents/_ship.agent.md`
- `.gsd/harness-manifest.yaml`

#### Changes

Document matrix rows 2-9 (correct command `gsd shipment close-bundle`, not a
non-existent `gsd workflow close-bundle`); the named Backlogit mutations that append
logs (`backlogit update`, `backlogit move`, `backlogit shipment add`); the literal
`gsd gate leaf-diff --capture` and `--verify --shipment --task --session-id`
commands and snapshot naming convention; the ordering rule (no controller write or
Backlogit call between snapshot and task-finish; resume and checkpoint resolution
complete before any snapshot capture; Stage and repair commits precede the pre-PR
receipt); the bootstrap discipline; the historical route and its literal invocation
(`gsd workflow task-finish --shipment 260-S --task 252.001-T --head HEAD --baseline
.gsd/runtime/tmp/260-S-252.001-T-leaf.json --owned
internal/gates/branch_binding.go,internal/gates/branch_binding_test.go --session-id
<sid>`); the checkpoint payload minimum for evidence-bearing records (`agent`,
`session_id`, `phase` from the matrix set, `context.shipment_id`,
`context.task_ids`); and the cooperative-evidence limit. Ship keeps session
acquire/resume, close and merge ownership. Keep the Ship token ceiling (`_ship` <=
24500 tokens) and do not add or remove checkpoint-producer markers.

#### Verification

Same render-self pre/post change-set assertion as U16; the rendered Ship agent
contains `stage-disposition`, `session set`, `no Backlogit invocation`,
`shipment close-bundle` and the literal verify command; existing template contract
tests stay true. Code route with snapshot.

### U18 (253.018-T): Document the build-feature worker contract and task-finish flow

- **Domain**: build-feature skill template and installed mirror.
- **Wave**: 13.
- **Depends on**: U17 (253.017-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: low.
- **Harness declaration**: `harness-surface:none`; templates, mirrors and registry only, **code route**.

#### File Budget

- `templates/skills/build-feature/SKILL.md.tmpl`
- `.github/skills/build-feature/SKILL.md`
- `.gsd/harness-manifest.yaml`

#### Changes

Add the edit-only task-dispatch **worker contract** modelled on the Fix-DAG block:
the worker receives `owned_paths` and the snapshot path, may read and edit owned paths
only, may not run Git, use backlog tooling, write `.gsd/**` or the backlog root,
create checkpoints or logs, stage or commit, and returns its list of edited paths. The
**controller** (the Ship session; `build-feature` run in the Ship session is the
controller and the edit-only rule then applies to any separately dispatched worker)
then, in order: confirms all workers are terminal, runs `leaf-diff --verify` with the
identity flags, runs tests, makes a literal-pathspec commit of budget paths only
(replacing the current "Stage all changes" at the skill's Commit step 1), runs
`task-finish --head HEAD`, and only then completes the backlog task (replacing the
"Task marked complete in backlog" worker output). Update the current guidance at the
skill's lines ~40-50 and ~167 for the classified delta, v1 versus v2 receipts, and the
historical route limited to 260-S / 252.001-T. Keep the `--max-tokens 150` anchors.
Justification for this unit: build-feature is the consumer of the changed
`leaf-diff --verify` and `task-finish` contracts, though spec R8 names Stage and Ship
(R8 is read to include the dispatched-worker contract). The `gsd-dark-mode` skill and
Orchestrator also mention task-finish guidance and are explicitly out of scope here
(follow-up note only).

#### Verification

Same render-self pre/post change-set assertion; the rendered skill contains `edit-only`,
`literal-pathspec`, `--shipment` and `terminal`; no `git add -A` or "Stage all
changes" remains; existing template contract tests stay true. Code route with snapshot.

## Dependency Graph

```text
U1 -> U2 -> U3 -> U4 -> U6
            \-> U5 -> U6
      U2 -> U7
U6, U7 -> U8 -> U9 -> U10
U6 -> U11
U6 -> U13
U8, U9, U10, U11 -> U12
U9, U10 -> U14
U12, U14 -> U15
U13, U15 -> U16 -> U17 -> U18 -> 252.001-T completion
```

The graph is acyclic. The harvest creates feature 253-F with tasks 253.001-T through
253.018-T, all added to the existing active shipment `260-S` (preserving its
`blocks` edge on 259-S). An explicit `blocks` edge makes 252.001-T depend on
253.018-T (which transitively follows every other repair task); direction and
cycle-freedom are verified before it is written. Only IDs returned by this harvest
enter the shipment. No second shipment, branch, or worktree. Shared-file ordering:
`task_finish.go` is U11 then U12; `.gsd/harness-manifest.yaml` is U16 then U17 then
U18; `leaf_diff.go`, `receipts.go`, `lineage.go`, `pre_pr.go`, `gate_cmd.go` each have
one owner.

## Decisions and Rationale

1. Keep `VerifyLeafSurfaceBounds` strict; operational authority is a separate typed
   result, never a bypass inside the leaf allowlist.
2. Cooperative evidence: lease role/session/phase plus exact state plus closed
   validators over a disjoint path-class partition. No claim of invoker
   authentication; invalid-evidence detection only.
3. Commit-level validators classify a commit's actual path set; a checkpoint
   declaration binds a commit but never defines what its paths may be.
4. One-way chain: baseline and lease, canonical producer, observed state, task
   receipt, pre-PR receipt. A receipt never authorizes its own publication.
5. v1 snapshots and receipts remain immutable and read-only; the v2 receipt is
   written only by the historical route and required by identity.
6. Pre-PR receipt stays v1 and `close.go` is unchanged.
7. Preserve lease ownership: Stage never resumes, releases or edits the Ship lease
   or checkpoint.
8. Snapshot capture carries no authority; authority is evaluated at verification.

## Risks and Caveats

* Forgery or inherited-environment use by a same-user process is not detected
  (stated).
* V-LOG and V-TOOLSTATE prove validity, not authorship.
* Bootstrap: see the constraint above; may force redispatch of a repair task.
* Receipt reuse is sensitive to tracked non-prose commits (`CodeTreeOID`).
* Tool-state table must be verified against the live backlog layout by a contract
  fixture; an omitted file fails closed (refusal), never open.
* Predicted task IDs; a mismatch is repaired by one metadata revision.
* Plan size: 18 tasks, each at or under two hours; none is `complexity: high`.

## Plan Hardening Signals

| Signal | Present | Reason |
|---|---|---|
| Public API/schema/contract change | yes | Additive receipt v2, delta model and three optional CLI flags |
| Security/auth/permission-sensitive behavior | yes | Operational-evidence authority; fail-closed |
| Migration/destructive/irreversible action | no | No data migration; no history rewrite |
| External integration/operator checkpoint | yes | Active Ship lease and checkpoint preserved |
| High runtime/rollout/rollback risk | no | Additive, recovery-route-limited |

Requires plan hardening: yes.

## Plan Hardening

Freeze scope to each unit's File Budget. Retain existing sanitizer, containment,
fail-closed and no-publication-on-failure invariants.

| ProposedAction | ActionRisk | ActionResult |
|---|---|---|
| summary: add classifier, validators, v2 receipt and docs; targets: the per-unit File Budgets; change_kind: local edits by Ship; rollback: revert only Ship's scoped commits; approval_required: false for scoped Ship implementation | moderate | planned |
| summary: historical task-finish for 252.001-T; targets: v2 receipt under `.gsd/runtime/receipts/tasks`; change_kind: runtime write; rollback: delete only that receipt; approval_required: false | moderate | planned |
| summary: publish the combined release; targets: future shipment PR; change_kind: rollout; rollback: operator-approved merge-commit revert; approval_required: true | moderate | planned |

No destructive action is authorized. Engram is degraded and KBDB was not
consulted; narrow source reads and compound learnings replace them. Reviewer
capabilities are declared before review; record literal `dispatch_mode:` and
`decision:` markers. At most two review passes apply to this lineage; revision 2 is
the second.

## Runtime Verification and Closure

No new runtime surface beyond the three optional leaf-diff flags. Healthy: valid
operational deltas pass with the budget untouched; every crossing fails closed; the
historical route emits one v2 receipt only on complete accounting. Failure: unclassed
or doubly classed paths accepted, foreign state mutated, a partial receipt written, a
v1 receipt accepted where v2 is required, or a state change between classification and
receipt. Owner: Ship/operator. Rollback before merge: Ship reverts its scoped
commits; after merge, an approved P-009 revert.

## Workflow and Stage Gate Sequencing

`workflow.pr_mode: combined`: one semantic branch
`feat/hermetic-git-binding-fixtures`, one fresh Ship session, one Draft PR,
in-branch closure, `gh pr ready`, one merge. Stage stops at the verified assembly
into 260-S. `gsd stage verify` runs `pre_claim` against a queued shipment and is not
applicable to the already-active 260-S; Stage uses phase-correct manual gates and
states this. Ship claim, lease resume and implementation remain Ship-owned; the
existing Ship checkpoint stays untouched.

## Plan Review

Review pass 2: **FAIL** (plan revision 2). See `docs/reviews/workflow-operational-evidence-native-producers-plan-review.md`.
