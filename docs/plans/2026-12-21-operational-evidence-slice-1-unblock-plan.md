---
plan_id: operational-evidence-slice-1-unblock
revision: 2
plan_revision: 2
plan_path: docs/plans/2026-12-21-operational-evidence-slice-1-unblock-plan.md
title: "Slice 1: unblock 252.001-T with a cooperative historical-window operational-evidence route"
description: "The minimum cooperative native-producer evidence needed for Ship to finish 252.001-T without rebaselining, widening its two-file File Budget or rewriting its v1 snapshot: read-only v1 snapshot adapter, historical-window path classes and producer validators, Stage disposition record, pinned 260-S / 252.001-T route, v2 task receipt and its consumers."
doc_type: plan
status: planned
source: docs/decisions/2026-12-21-operational-evidence-slicing-deliberation.md
source_parent_decision: docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md
source_spec: docs/product-specs/2026-12-21-workflow-operational-evidence-native-producers-spec.md
source_stash_id: "5C59FB86"
predecessor_plan: docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md
predecessor_review: docs/reviews/workflow-operational-evidence-native-producers-plan-review.md
feature_id: "bound-at-harvest"
shipment_id: "260-S"
created_at: "2026-12-21T20:30:00Z"
workflow_pr_mode: combined
enforce_session_per_shipment: true
implementation_branch: feat/hermetic-git-binding-fixtures
requires_plan_hardening: "yes"
plan_hardening_status: hardened
verification_cadence: per_task_full
skip_plan: false
skip_review: false
force_harvest_no_gates: false
review_manifest: docs/reviews/operational-evidence-slice-1-unblock-plan-review.md
predecessor_history:
  - "predecessor lineage workflow-operational-evidence-native-producers (18 units): review attempt 1 FAIL (10 P1), attempt 2 FAIL (0 P0 / 5 P1); preserved immutable in docs/reviews/workflow-operational-evidence-native-producers-plan-review.md"
  - "older lineage workflow-operational-budgets revision 3: review attempt 2 FAIL (0 P0 / 3 P1); preserved immutable in docs/reviews/workflow-operational-budgets-plan-review.md"
source_history:
  - "review attempt 1: FAIL (plan revision 1; 0 P0 / 3 P1) -> docs/reviews/operational-evidence-slice-1-unblock-plan-review.md"
  - "revision 2 resolves the three P1s (chain-committed class and V-CHAIN; HistoricalRoutePin value type threaded as a parameter; self-introducing Stage commit classified by its actual path set) and the material P2s; review attempt 2 is the last pass for this lineage"
  - "review attempt 2: FAIL (plan revision 2) -\u003e docs/reviews/operational-evidence-slice-1-unblock-plan-review.md"
---

# Slice 1: Unblock 252.001-T with a Cooperative Historical-Window Evidence Route

## Problem Frame

Ship finished the code of task 252.001-T (commit
`5b2052ec1d0df0876ad9739427ad15d69f5f1488`, parent baseline
`ba092c02ee243de9850c8000f0a2a7578db4a0c4`, exactly the two budget files
`internal/gates/branch_binding.go` and `internal/gates/branch_binding_test.go`) but cannot
pass `gsd workflow task-finish`: `gates.ComputeLeafDeltaAtHead`
(`internal/gates/leaf_diff.go:376`) compares the dispatch snapshot with the full observed
tree and `gates.VerifyLeafSurfaceBounds` (`:431`) rejects every Backlogit storage path
(`backlogroot.IsStoragePath`) with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`. Commit `a99358e`
introduced that boundary with no carve-out for the controller's own interruption and
recovery records, so Ship's own checkpoints and the task log (and Stage's later
planning commits) now count as out-of-surface writes. The v1 snapshot
`.gsd/runtime/tmp/260-S-252.001-T-leaf.json` (scope
`git-index-status-and-backlog-jsonl/v1`, raw SHA-256
`51ea1eda427aa4ceb8f308be511fa6aadbe13533116c87301b9003e55f4d57ba`) is also refused by
the source loader, which requires scope `git-index-status-and-backlog/v3`.

Slice 1 is the **smallest** repair that lets Ship finish 252.001-T **without** rebaselining,
widening the two-file File Budget or rewriting the v1 snapshot, as prerequisite tasks inside
the already-active shipment `260-S` that block 252.001-T. It is a **historical-window**
route for exactly shipment `260-S` and task `252.001-T`. It does **not** change the ordinary
task-finish path, the `gsd gate leaf-diff` command line, `close.go`, schemas, templates or
configuration. Generalization (the ordinary path, `leaf-diff --verify`) is Slice 2 and the
documentation/templates are Slice 3 (both deferred stash entries; see the slicing decision).

### Predecessor FAIL records (immutable audit history, cited not edited)

The parent contract is **Option A** (cooperative native-producer evidence; no invoker
authentication; `enforce_session_per_shipment` must be true;
`docs/decisions/2026-12-21-workflow-operational-evidence-native-producers-deliberation.md`
and the spec). The predecessor 18-unit plan failed attempt 2 with five P1 findings and
exhausted its two-attempt budget (`internal/review/reviewrecord.go:64-75`). The slicing
decision (`docs/decisions/2026-12-21-operational-evidence-slicing-deliberation.md`)
splits that work into three materially distinct scoped plans. This plan is a new lineage
with a smaller scope; it is neither a copy nor a rename of the predecessor and does not
touch the review cap. Allocation of the five attempt-2 P1s:

| Predecessor P1 | Resolved here by |
|---|---|
| harvest_ids missing from the disposition record | Stage Disposition Contract (`harvest_ids`, `admitted_item_ids`) and U6, U9 |
| V-CHECKPOINT lacks a Stage-record branch | Class table and U5 (both branches) and U9 |
| `paths_sha256` preimage ambiguous | One exact preimage and golden vectors (below), U8 |
| steady-state rule contradicted by bootstrap-only rule | Bootstrap discipline lives only in this plan and the Ship handoff notes; the permanent template text is Slice 3 |
| U12 out-of-budget conditional edit | Dedicated route file (U15) and a separate hook unit (U16), each within budget |

### Honest residual limit (cooperative evidence)

The CLI cannot authenticate its invoker, and `session.Verify` is not claimed to. A
deliberate hostile same-user process holding copied credentials is not distinguished from the
controller (the repository threat model, `AGENTS.md` lines 38-46, does not promise that
defense). The contract **detects only invalid evidence**: wrong agent, wrong session, wrong
shipment, malformed or non-canonical content, rewritten prefixes, non-members, budget
edits, unknown classes and foreign-state changes. It does **not** detect a well-formed
write by the wrong actor. V-LOG, V-QUEUE and V-TOOLSTATE prove validity, not authorship.
`.gsd/runtime/**` is **never claimed as observed** (`excludedLeafRuntimePath`,
`leaf_diff.go:489-497`); receipt trust comes only from consumer recomputation (U13-U18).

## Scope and Non-goals

In scope (each item maps to units below): an additive exact before/after delta model; a
read-only v1 snapshot adapter and the pinned identity table; a pure path-class
partition; lease/role/session authority for the historical rows; canonical producer
validators (V-CHECKPOINT for both Ship and Stage records, V-LOG, V-QUEUE, V-TOOLSTATE,
V-FOREIGN, V-STAGE-COMMIT, V-REPAIR); the Stage disposition record; a first-parent chain
walker; the closed classifier facade used by the historical route only; the exact
260-S / 252.001-T route; the v2 task receipt and every consumer that must accept it
(`reusableTaskFinishReceipt` at `task_finish.go:267`, `lineage.go`, `pre_pr.go`,
`EvaluateSkillCEvidence` in `skillc_evidence.go`).

Out of scope (deferred or excluded): the ordinary task-finish path and
`gsd gate leaf-diff --verify` wiring and flags (Slice 2); Stage, Ship and build-feature
documentation and templates (Slice 3); File Budget migration or widening, `allowed_files`,
directory exemptions, snapshot replacement or rebaseline; new lease states or
role-transfer APIs; invoker authentication; a public evidence-recording CLI or MCP tool;
a second shipment, branch or worktree; any change to `close.go`, `schemas/`, `templates/`,
`.github/` or `.gsd/config.yaml`; unrelated stash entries.

The pre-PR receipt stays schema `1.0.0` (`internal/workflow/close.go:444-476` accepts only
that), so `close.go` is unchanged. Only the historical-route **task** receipt becomes
`2.0.0`.

## Requirements Trace

| ID | Requirement | Units | Slice-1 acceptance |
|---|---|---|---|
| R1 | Deliverables are distinct from operational evidence | U1, U3, U10 | S1-AC1 |
| R2 | Authority from lease role/session/phase, operation, root and identity | U4-U7, U10 | S1-AC1, S1-AC5 |
| R3 (Option A) | Evidence accepted only via canonical producers; invalid evidence refused; no invoker authentication | U3-U12 | S1-AC1, S1-AC5 |
| R4 | Foreign state preserved by exact bytes, mode and existence | U1, U3, U7 | S1-AC1 |
| R5 | Containment, shape, identity; fail closed; enforcement off refuses | U3-U7 | S1-AC5, S1-AC6 |
| R6 | One classifier for the historical route; consumers recompute the chain | U10, U12, U15-U18 | S1-AC4 |
| R7 | v1 snapshots and receipts stay read-only | U2, U13, U14, U17 | S1-AC2, S1-AC4 |
| R9 | Exact historical accounting for 260-S / 252.001-T | U8, U9, U11, U12, U15 | S1-AC3 |

Slice-1 acceptance criteria (failure-first, hermetic):

* **S1-AC1** the historical-window delta (synthesized fixtures that mirror the real
  shapes) is fully classified: every path gets exactly one class and one validator
  (including `chain-committed` paths: mapped and clean at HEAD accepted; unmapped, mapped-but-dirty and
  blob-mismatched refused); unclaimed, doubly claimed, unknown, foreign and `other` paths refuse.
* **S1-AC2** the v1 snapshot adapter reads the real-shaped v1 bytes without mutating them,
  rejects unknown scopes and never claims `.gsd/runtime`; the ordinary loader still refuses v1.
* **S1-AC3** the first-parent chain `(task_commit, verified_head]` is walked and every commit is mapped
  exactly once to a disposition-listed Stage commit (or the self-introducing commit, classified on its
  actual path set) or a repair receipt; unmapped, duplicate, reordered,
  extra and path-set-mismatched entries fail; a final commit that declares or touches a denied path fails.
* **S1-AC4** the v2 receipt is required by identity, accepted by every consumer only for
  the pinned identity, recomputed at pre-PR, and every tamper case fails.
* **S1-AC5** every validator's closed accept/refuse table is exercised, including
  enforcement off, missing lease, wrong agent/session/shipment.
* **S1-AC6** the configured backlog root is used (never hard-coded), containment and
  canonical-path rules refuse escapes.
* **S1-AC7** (regression) ordinary tasks, budget-only deltas and v1 receipts for any other
  identity behave exactly as today.

## Path-Class Partition (historical-window scope)

Every observed changed path is mapped by one pure, total function `PathClass(path)`
(U3) to **exactly one** class using only the canonical path (`validLeafPath`: rejects `\`,
`:`, NUL, empty, `.`/`..`, non-clean segments), the configured backlog root (via
`backlogroot`, never a hard-coded `.backlogit`), the task File Budget and the Part B
baseline. Backlog-root and storage-prefix comparison is case-insensitive (as in
`backlogroot.IsStoragePath`). **One case-folding rule for the whole table** (class, tool-state names
and stash paths): every comparison folds ASCII case on the canonical path; a path whose folded
form matches a class but whose exact spelling differs from the canonical spelling is refused as
`other`. Classes are pairwise disjoint by construction with a fixed **precedence** (a path is
tested in this order, first match wins and later matches are an overlap that refuses):
`foreign`, `deliverable`, `chain-committed` (only when clean at HEAD, see its row), `checkpoint`, `log`, `queue`, `stash`, `tool-state`,
`other`. Two overlaps are possible and both refuse: `foreign` against any other class (Part B
paths are never classified for acceptance), and `deliverable` against `chain-committed`
(a budget path may never be accounted as a Stage or repair path). Recognizing a
class grants **no** authority: each class has one validator that separately accepts or
refuses. Only the classes the historical window genuinely needs exist in Slice 1; any
other path is `other` (always refused).

| Class | Paths | Validator | Accepts only when |
|---|---|---|---|
| deliverable | Exact path in the task `## File Budget` (`TaskOwnedPaths` reads git blobs) | V-DELIV (existing strict check) | Path in the immutable budget; HEAD blob equals the task-commit blob |
| chain-committed | Any path changed by at least one **mapped chain commit** (a Stage commit mapped by V-STAGE-COMMIT or a repair commit mapped by V-REPAIR) and not in another class above it in the precedence list. The path set is an **injected input** (`MappedCommitPaths`: path to the ordered list of `{commit, blob oid, mode}` entries), produced by U12 from the mapped chain and handed to the U10 facade; U3 never derives it | V-CHAIN | **All** of: the path appears in `MappedCommitPaths`; it is **clean at HEAD** (the worktree raw SHA-256 equals the SHA-256 of the blob at HEAD, mode equal, existence equal, and `git status` shows no change for it); the blob at HEAD equals the blob of the **last** mapped commit that touched it (oid and mode); it is touched by **no unmapped** commit in the chain (guaranteed by the chain map). **Dirty rule**: `chain-committed` applies only when the path is clean at HEAD; a path that is in `MappedCommitPaths` but dirty is **skipped by this class** and falls through to the live classes below it (checkpoint, log, queue, stash, tool-state), and when none of those claims it the path is `other` and refused (a mapped but dirty docs path is therefore refused). Deleted-in-commit paths are accepted only when absent at HEAD and in the worktree |
| checkpoint | `<root>/checkpoints/<name>.json` | V-CHECKPOINT | Absent-to-present; `checkpoint.ClassifyBytes` valid V1. **Ship branch**: `agent=ship`, `session_id` in the Ship session set, any non-empty `phase`, `context.shipment_id` equals the shipment. **Stage branch**: `agent=stage`, `session_id` NOT in the Ship session set, any non-empty `phase` except that `stage-disposition` is accepted only for the single record named by the **injected `dispositionView`** (selected record path, its SHA-256 and the allow-list of digests, produced by U9 and passed in; U5 never selects a record itself and never imports U9); committed Stage records are read from the commit blob, uncommitted Stage records (no `context.shipment_id`) only by exact SHA-256 listed in `stage_checkpoints`. Modification or deletion of a baseline-present record is refused, except that a Stage record **resolved** through the approved `backlogit checkpoint resolve` operation is accepted at commit level when it still passes `ClassifyBytes` and differs from its parent blob only in `status` (`active` to `resolved`) and `updated_at`; **U9 is the single owner of the resolved-record rule** (it hands U5 and U11 the same predicate) and the unit fixture records the exact observed resolved bytes. Every read is contained (regular file, no symlink or reparse point, inside the configured root) and entry points take **bytes or blob content**, so commit-level validation reads blobs and never the working tree |
| log | `<root>/logs/<stem>.jsonl` | V-LOG | Stem is a shipment member or an `admitted_item_ids` entry; wholly new, or prefix-preserving append: SHA-256 of the first `baseline.Size` bytes of the current file equals the baseline raw digest; every appended line is bounded and parses as one JSON object; truncation or deletion refused |
| queue | `<root>/queue/<stem>.md` | V-QUEUE | Frontmatter `id` equals stem (stem grammar: the ID grammar below, no separators, no dots beyond the numbered form); stem is a shipment member (live manifest) or in `admitted_item_ids`; the `## File Budget` section parsed by `parseWorkflowFileBudget` (`workspace.go:263`, which does not refuse duplicates, so V-QUEUE **counts `## File Budget` headings itself** and refuses more than one) equals the same parse of the baseline-commit blob (new items: created-only with one budget heading, then immutable). **V-QUEUE is validity-only**: it does not prove who wrote the file, and frontmatter other than `id` is not frozen for admitted items (bounded only by the admitted-id allow-list and by the failure-first status-flip test on non-target members; the honest limit applies). Deletion or move of a queue file (into `archive/`) is accepted only for an admitted id whose archive counterpart exists and whose bytes are equal; otherwise refused. Entry points take the file bytes and the baseline blob bytes |
| tool-state | Static literal table of tool-managed names under the root, checked against a live-layout fixture | V-TOOLSTATE | Accepted without content validation only for the historical rows; names not in the table (including `registry.yaml` and any config) are refused. Content is not authenticated (honest limit) |
| stash | `<root>/stash.jsonl`, `<root>/archive/stash.jsonl` | V-STASH (inside V-STAGE-COMMIT) | Commit level only, in a mapped Stage commit; any live uncommitted change is refused |
| foreign | Exact Part B paths from `.gsd/worktree-baseline.json` | V-FOREIGN | The path must not appear in the delta `Changes` at all (before/after `LeafPathState` carries mode and existence, so chmod and delete are visible); the baseline determines membership only. A Part B path may also appear in another class's set (for example a budget path or a mapped commit path); both outcomes refuse, and V-STAGE-COMMIT additionally refuses any Stage commit whose path set intersects the Part B baseline paths |
| other | Everything else (source, tests, config, `.gitignore`, `.gsd/**`, templates, schemas, unlisted backlog paths) | none | Always refused |

`.gitignore`, `.gsd/config.yaml` and `.gsd/carry-forward.yaml` are **not** admitted as live
deltas; they are admitted only as budgeted deliverables or as commit-level Stage paths.

Tool-state table (static literal, one source of truth, verified against the fixture
`internal/workflow/testdata/operational_backlog_layout.txt` that records the live
layout): top-level files `backlogit.db` (+ `-shm`, `-wal`), `hooks_queue.jsonl`,
`memories.json`, `telemetry.jsonl`; and under the root `.locks/**`, `queue/.*.lock`,
`reconcile/**`, `runtime/**`, and **narrowed archive entries**: only `archive/<stem>.md` where
`<stem>` is an admitted or member ID under the ID grammar (the queue-to-archive move); every other
`archive/**` path (including `archive/checkpoints/**` and `archive/queue/**`) is refused, and
`archive/stash.jsonl` is the stash class, which keeps the partition disjoint. `templates/**` and
`ops/**` are **not** in the table (a template or ops directory can be executed by tooling, so they
fail closed; the fixture proves the historical window never changed them). Never in the table:
`registry.yaml`, `config.yaml`, `header-def.yaml`, `hooks.yaml`, `migration.yaml`,
`stash.jsonl`, `checkpoints/**`, `logs/**`, `queue/*.md`. An omitted name fails closed
(refusal), never open.

**ID grammar** (`harvest_ids`, `admitted_item_ids`, log and queue stems, archive stems): the
canonical backlog ID forms `^[0-9]+(\.[0-9]+)?-(T|F|S|DL|C|D)$` (features, tasks, shipments and
the other numbered kinds), validated by one function, with no separator, no `..`, no case
variance and no trailing dot or space; a traversal-shaped value is refused by a dedicated test.

Commit-level validators (they classify a commit's **actual** path set, never a declaration; they
read blobs with `git diff-tree --raw -z --no-renames` and accept only regular-file modes
`100644` or `100755` for added or modified entries; renames, copies, symlinks (`120000`),
gitlinks (`160000`) and type changes are refused):

| Validator | Accepts a commit only when |
|---|---|
| V-STAGE-COMMIT | Every path in `git diff-tree --no-commit-id --name-only -r -z <sha>` is in the Stage allow set: prose `.md` under the configured docs root (memory, reviews, closure, plans, decisions, product-specs), and `<root>/{queue,checkpoints}/**`, `<root>/stash.jsonl`, `<root>/archive/stash.jsonl` through their class rules above, and tracked tool-managed names from the narrowed V-TOOLSTATE table (`<root>/telemetry.jsonl`, `<root>/memories.json`, `<root>/reconcile/**`, narrowed `<root>/archive/<stem>.md`). Hard deny (repository-root paths, not the backlog root's own subdirectories): `cmd/`, `internal/`, `templates/`, `schemas/`, `scripts/`, `.github/`, `.gsd/`, `tests/`, `*.go`, `*.yaml`, `*.tmpl`, every path in any 260-S task File Budget, and every Part B baseline path. **Two acceptance branches.** *Branch 1 (ordinary Stage commit)*: listed in `stage_commits` with a matching `paths_sha256`. *Branch 2 (the self-introducing disposition commit)*: it cannot list itself, so it is accepted only when it is the unique chain commit that adds the selected disposition checkpoint file **and** its actual `diff-tree` path set passes the **same** allow set and hard-deny set as Branch 1 (including the budget-path and Part B denial) **and** that path set equals `final_commit_paths` plus the checkpoint file. `final_commit_paths` is only a cross-check; it never authorizes a path, and a commit that declares a denied path or touches a denied path through the checkpoint fails the same way as any other commit |
| V-REPAIR | The commit path set is a subset of exactly one repair task's File Budget. The **candidate repair set is the `harvest_ids` tasks** (the tasks this harvest created); each candidate budget is read from an **immutable blob** (the budget section in the queue blob at the disposition commit, which V-QUEUE froze), never from the working tree. A path that appears in more than one candidate budget is **refused** (all Slice 1 budgets are disjoint, so there is no tie-break), that task has a passing task receipt, and the commit is an ancestor of (or equal to) that receipt `head_sha`. A commit touching 252.001-T's own budget paths or any non-candidate task budget is refused |

## Authority Inputs

* One enforcement reader: `workflow.SessionEnforcement` (`workspace.go:329-349`); absent or
  `false` **refuses** for this classification (it is not the same default as the
  unexported `session.enforceSessions`). The historical route always needs authority, so
  resolution is not lazy there.
* **Invoker session** (the `--session-id` of `gsd workflow task-finish`) must equal the
  **current** `lease.SessionID` (already checked by `verifyWorkflowSession`,
  `workspace.go:37`; the route re-checks that the lease is `status=active`, role `ship`,
  `pr_mode` combined, `phase=executing`).
* **Ship session set** = `lease.SessionID` ∪ `lease.History[].SessionID` for the same
  shipment. It applies to **record provenance only** (an earlier session's Ship checkpoint
  is acceptable after an attested resume); it never replaces the invoker check.
* **lease_fingerprint consumer rule**: the disposition's `lease_fingerprint`
  (`session_id`, `role`, `phase`, `attempt`) matches when `role` is `ship` and either
  (a) `session_id` and `attempt` equal the current lease and `phase` is `executing`, or
  (b) `session_id` equals a `lease.History[]` session id of the same shipment (rule (b)
  deliberately ignores `attempt` and `phase`: an earlier session's record is accepted only as
  provenance, never as current authority). Anything
  else refuses (the lease changed in a way Stage did not see).
* Lease state is read through `internal/session` (`workflow` may import it; `gates` must
  **not** import `internal/session` or `internal/checkpoint`, which import `gates`).

## Operation Matrix (Slice 1 scope)

Rows with a code consumer in Slice 1 are 1 (Stage disposition consumer), 4, 7 and 8.
Rows 5-6 (pre-commit verification, commit) are Slice 2; rows 2, 3, 9, 10 are
documentation-only (Slice 3). Phase vocabulary: **lease phase** is the lease `phase`
(`executing`, `in_branch_closed`); **checkpoint phase** is the V1 `phase` string.

| # | Operation | Producer | Lease / checkpoint phase / session | Allowed | Rejected | Enforcement |
|---|---|---|---|---|---|---|
| 1 | Stage disposition consumer | `gsd checkpoint create` (agent `stage`), Backlogit CLI, Stage literal-pathspec commits | no Stage lease; Ship lease unchanged (fingerprint rule); Stage record session outside the Ship session set | Stage docs, new backlog items, shipment membership for `harvest_ids`, stash archive, one disposition record | Stage writing source/tests/config, a Ship checkpoint, the lease or a File Budget; any Stage commit after the disposition commit | U9, U11 |
| 4 | Controller checkpoint / log | `gsd checkpoint create` (agent `ship`); logs as a by-product of Backlogit commands | lease `executing`; **any non-empty checkpoint phase**; session in the Ship session set | New Ship checkpoint; appended logs for member or admitted items | Other session, agent or shipment; rewritten log prefix; non-member log; deletion | U5, U6 |
| 7 | Task-finish / receipt (historical) | `gsd workflow task-finish`, no flag | lease `executing`; invoker equals current lease session | Chain-verified, full delta classified, writes the v2 receipt | Unmapped commit, merge, reorder, duplicate, budget drift, partial success, state change during the run | U10-U12, U15, U16 |
| 8 | Receipt reuse / pre-PR | `gsd workflow pre-pr`, `lineage.go` batch, `reusableTaskFinishReceipt` | lease `executing`; session in the Ship set | Recompute the chain from `task_head_sha` to `verified_candidate_head_sha`; that head an ancestor of the pre-PR candidate; pre-PR receipt stays 1.0.0 | v1 receipt where v2 is required (decided by identity), `2.0.0` for any other identity, tampered digest, stale head | U13-U18 |

## Stage Disposition Checkpoint Contract

One record per shipment and task, produced by `gsd checkpoint create` (agent `stage`),
checkpoint `phase: stage-disposition`, with all fields under the open `context` object
(top-level keys stay inside the V1 schema, which is unchanged):

```json
"context": {
  "shipment_id": "260-S",
  "task_id": "252.001-T",
  "stage_disposition": {
    "stage_commits": [ { "sha": "<40-hex>", "paths_sha256": "<64-hex>" } ],
    "final_commit_paths": [ "<repo-relative path>" ],
    "stage_checkpoints": [ { "path": "<repo-relative path>", "sha256": "<64-hex>" } ],
    "harvest_ids": [ "<id returned by the harvest>" ],
    "admitted_item_ids": [ "<id>" ],
    "lease_fingerprint": { "session_id": "...", "role": "ship", "phase": "executing", "attempt": 1 }
  }
}
```

* **`harvest_ids`** is the exact ID list returned by the harvest. **`admitted_item_ids`**
  is `harvest_ids` plus **every other item whose queue, archive or log file any
  Stage-run Backlogit command touched or will touch before the final commit** (the shipment id,
  `252.001-T`, `252-F`, `259-S` if touched, and every dependency-edge endpoint) plus every
  **producer-touched** ID Stage observed (for example the archived stash-consumption targets).
  `harvest_ids` is a subset of `admitted_item_ids`; both use the ID grammar above.
  V-QUEUE and V-LOG admit a stem only if it is a live shipment member or in
  `admitted_item_ids`.
* **`paths_sha256` (single exact preimage)**: take each path printed by
  `git diff-tree --no-commit-id --name-only -r -z --no-renames <sha>` (NUL-split), sort the paths
  **byte-wise**, append exactly **one LF (0x0A) after every path including the last**,
  concatenate, and take the lowercase hex SHA-256. It is **not** an LF-join (no trailing
  LF would give a different digest). Merge and root commits are refused and an **empty path set
  is refused**. Golden vectors,
  each recomputed from a real git command on a real commit (they are **documentation and a Ship
  runtime preflight only**, because hermetic tests cannot assume those commits exist):

  | Commit | Paths | `paths_sha256` |
  |---|---|---|
  | `f3000d8f81dff2b7f79043121183562da3b27cf9` | 2 | `e9c5a663608aed0d05d5c813c1099ab9ea327abfb66f701741c42f656dcf8e82` |
  | `6c0c032197784620076f8b40250b812d1a1bc843` | 2 | `18ef0eed759db319a5aa91952e0388cd577ed471e1516a13cb76f46fd32373ed` |
  | `d02bbb58ff49f0a1cf41e9c5cb830c62c2392d1c` | 5 | `2101339b1f8d34e6ad993c795d477c879a0cb45b02fa8643f1888544edc6b45d` |

  The U8 unit test builds a synthetic commit in a temporary repository and asserts the digest
  against an independently built literal preimage (the real commits are not assumed to
  exist in a shallow clone).
* `stage_commits` is in first-parent chain order and lists every Stage commit **before**
  the self-introducing commit. The self-introducing commit is the unique chain commit
  that **adds** the disposition checkpoint file. **It is classified by V-STAGE-COMMIT Branch 2
  on its actual `diff-tree` path set** (same allow set, hard-deny set, budget-path and Part B
  denial as every other Stage commit); its path set must also equal `final_commit_paths`
  plus the checkpoint file itself (the record cannot contain its own SHA). `final_commit_paths`
  is a **cross-check only and never an authorization**: declaring a denied path, or touching one
  without declaring it, fails the commit either way.
* `stage_checkpoints` lists exact paths and SHA-256 of **uncommitted** Stage records
  created inside the snapshot window that have no `context.shipment_id`.
* Selector: exactly one `agent=stage`, `phase=stage-disposition` record whose
  `context.shipment_id` and `context.task_id` match; zero or two refuse (a failed or
  superseded disposition attempt must be resolved and **not committed**, and a second
  disposition record in the chain refuses the whole route). Its `session_id` must not be in
  the Ship session set. U9 produces the **`dispositionView`** (selected path, SHA-256, digest
  allow-list, resolved predicate) that U5 and U11 consume. No Stage commit may follow the
  self-introducing commit.
* **Resolution mechanics and Stage runbook order** (checkpoint file bytes are fixed at creation, and
  the resolved form is what is committed; `final_commit_paths` is fixed before side effects):
  1. finish every Backlogit mutation (harvest, `shipment add`, `dep add`, stash archive) and sync;
  2. quiesce Backlogit (no further Backlogit invocation until the commit; `backlogit checkpoint
     cleanup` must **not** run before the final commit);
  3. compute `final_commit_paths` from `git status` for the Stage-owned set;
  4. create the disposition record with `gsd checkpoint create` (it is created `active`);
  5. resolve it (and the older Stage records) in place with `backlogit checkpoint resolve`
     (the resolved bytes are what the commit carries; the observed resolved bytes are recorded
     in the U9 fixture);
  6. verify `git diff-tree` subset and foreign-path hashes, then commit with literal pathspecs.
  The permanent template wording of this runbook is Slice 3. The resolve operation can be denied
  by a permission gate; if so Stage records the state and reports, it never rewrites a record by hand.
* The four Stage commits in the chain after the task commit, with full SHAs and the
  recomputed `paths_sha256` (golden vectors above for the first three):
  `f3000d8f81dff2b7f79043121183562da3b27cf9`, `d02bbb58ff49f0a1cf41e9c5cb830c62c2392d1c`,
  `6c0c032197784620076f8b40250b812d1a1bc843` and
  `2b307db7c29658c58ea6eb22edc2dd1e3c78e7f3` (7 paths,
  `2a572efd076860e24b436d90e51a426bb5088a1702eb4e8298b03824ce4480cc`). The final self-introducing commit
  follows them.

## Historical Route (260-S / 252.001-T only; no caller flag)

Selected by exact identity, never by a flag or by receipt content. The pinned constants live
in **one** exported `internal/gates` table (so Skill-C can enforce it) with a documented sunset
owner (the removal is allocated to a follow-up stash entry captured by this Stage session, and
the pin is removed after 252.001-T closes). **The pin is a value type**
`HistoricalRoutePin{Shipment, Task, TaskCommit, Baseline, SnapshotPath, SnapshotSHA256}`
**threaded as an explicit parameter** through the chain walker (U8), the accounting (U12) and the
route body (U15), so every hermetic test builds its own synthetic pin and temporary repository and
never needs the real SHAs. The real constants are bound **only** at two places: the `RunTaskFinish`
call site (U16) and the identity predicate `taskReceiptRequiresV2` plus Skill-C (U13, U14); there is
no mutable test override variable in production code. The literal constants are asserted **once**,
by a U2 test that compares the exported constant values with the literals below. A separate
**Ship-runtime read-only check** (U2 provides the function; Ship runs it before the route) loads the
real v1 snapshot and compares its raw SHA-256 and `head_sha` with the pin. Pinned values:
shipment `260-S`; task `252.001-T`; task commit
`5b2052ec1d0df0876ad9739427ad15d69f5f1488`; baseline
`ba092c02ee243de9850c8000f0a2a7578db4a0c4`; v1 snapshot path
`.gsd/runtime/tmp/260-S-252.001-T-leaf.json` with raw SHA-256
`51ea1eda427aa4ceb8f308be511fa6aadbe13533116c87301b9003e55f4d57ba`.

**Canonical invocation (the only supported one, for Ship):**
`gsd workflow task-finish --shipment 260-S --task 252.001-T --head HEAD --session-id <current lease session>
--baseline .gsd/runtime/tmp/260-S-252.001-T-leaf.json --owned internal/gates/branch_binding.go,internal/gates/branch_binding_test.go`
(plus the existing optional `--since`/`--runner` flags). For the pinned identity the route
**cross-checks** `--baseline` and `--owned` against the pin and the File Budget and refuses any
mismatch; it never trusts them as authority. The rubber-duck receipt for the task commit is
produced separately by the existing `gsd workflow rubber-duck-receipt` with `--head
5b2052ec1d0df0876ad9739427ad15d69f5f1488`.

The identity branch in `RunTaskFinish` is placed **after** the session verification (`:47`) and
**before** both the reuse call (`:86-87`) and the `opts.baseline` load
(`gates.LoadLeafDispatchSnapshot`, `task_finish.go` ~:103, which refuses v1); the reuse path never
accepts `2.0.0` for the pinned identity, so a pinned-identity run always goes through the route. It replaces
the generic `changeBase`/`outsideOwned` committed-path check (~:146-155) **only** for the
pinned identity (that check would reject the legitimate Stage and repair commits). For every
other identity the existing flow is untouched.

1. Load the v1 snapshot through the U2 read-only adapter; require its raw SHA-256 and
   `head_sha` to equal the pinned values. The ordinary loader still refuses v1.
2. Verify the task commit has parent equal to the baseline and changes exactly the two-file
   budget; require the budget blobs at HEAD to equal the task-commit blobs and no later
   chain commit to touch them.
3. Require HEAD to descend from the task commit; the **chain is the first-parent range
   `(task_commit, verified_head]`** (excluding the task commit, including the verified head);
   reject merges. **Bootstrap rule**: Ship makes no other commit and no other 260-S task commit
   inside this range before `verified_head`; any unmapped commit refuses.
4. Map each intervening commit exactly once: a Stage commit (V-STAGE-COMMIT Branch 1: listed in the
   disposition, matching `paths_sha256`, in order; plus Branch 2 for the unique self-introducing commit,
   classified on its **actual** path set) or a repair commit (V-REPAIR). Unmapped, duplicate,
   reordered, extra or path-set-mismatched entries fail. U12 then builds the `MappedCommitPaths`
   input (path to ordered `{commit, blob oid, mode}`) from the mapping.
5. **Classify the full snapshot-to-current delta** (the thing that originally failed) with
   the U10 facade handed `MappedCommitPaths`: paths clean at HEAD and touched only by mapped
   chain commits are class `chain-committed` (V-CHAIN); uncommitted paths are classified live (Ship
   checkpoints under the Ship session set; `logs/252.001-T.jsonl` by prefix; the dirty queue files
   by V-QUEUE; tool-state by the closed table; `stage_checkpoints` by exact digest; Part B paths
   by V-FOREIGN). The v1 adapter drops only untracked `.gsd/runtime` entries (never claimed as
   observed) and untracked `.engram`/`.copilot` entries; a tracked change is still refused.
   The unobserved set is wider than `.gsd/runtime`: `.bin`, `.engram`, `.kbdb`, `.copilot`,
   `.proof-scratch`, `tools/mcp/node_modules`, `*.lock`, `*.db*`; none of it is claimed.
6. Run the remaining task-finish steps: line-ending preflight, selective tests
   (`Executed` evidence is required downstream by `skillc_evidence.go` and `lineage.go`),
   re-run the delta classification after the runner and before writing (refuse if the result
   digest differs), and the Skill-C candidate check with `CandidateTaskReceipt.HeadSHA` equal to the
   **task head** and `VerifiedCandidateHeadSHA` equal to the verified head. **Immediately before the
   receipt write**: re-resolve HEAD, re-walk the chain and re-compare the accounting and live-state
   digests; any difference refuses.
7. Emit one v2 receipt (`2.0.0`): `task_head_sha`, `verified_candidate_head_sha`, snapshot
   digest, File Budget digest, ordered accounting digest (which includes the per-commit mapping,
   so a repair mapping is pinned inside the receipt); `head_sha` mirrors `task_head_sha`
   so v1 readers keep working and per-path lineage holds because no later commit touches the
   two budget paths. `owned_paths_digest` and `code_tree_oid` are computed at the **verified
   candidate head**. No partial success.

**Accounting digest preimage** (commit-level inputs only, so it is reproducible at pre-PR
without the live working tree): SHA-256 over the ordered lines
`<sha> LF <paths_sha256> LF <mapping> LF` for each chain commit in first-parent order
(`mapping` is `stage` or `repair:<task-id>`), then `snapshot_sha256 LF budget_sha256 LF`.
The live uncommitted-state classification is checked at task-finish and its result digest is
stored in the receipt but is **not** part of the pre-PR recomputation. The per-commit mapping
(`stage` or `repair:<task-id>`) is stored in the receipt and re-derived by the consumer (a repair
mapping is re-validated against that task's passing receipt), so a mismatch fails.

Ordering constraint: all Stage and repair commits precede the pre-PR receipt because
`CodeTreeOID` (`internal/workflow/git_tree.go:307`) ignores only pure-prose `.md` under backlog
roots, docs/memory, docs/reviews and docs/closure, so tracked non-prose commits after a
receipt invalidate its reuse. Commits after `verified_candidate_head_sha` (other 260-S task
commits) are governed by their own receipts and the existing per-path lineage.

## Bootstrap Discipline (this plan and the Ship handoff only)

The new route does not exist while its own repair tasks are implemented, so U1-U18 are verified
by **today's strict path**, which fails on any controller artifact written between a task's
snapshot capture and its `task-finish`. Interim Ship discipline for U1-U18: between snapshot
capture and `task-finish`, make **no** controller write and **no Backlogit invocation of any
kind** (even a read may touch `hooks_queue.jsonl`, telemetry, the database or `.locks`), and
perform no `gsd session resume`, checkpoint creation or checkpoint resolution. If one is
unavoidable, discard only that task's uncommitted leaf work and redispatch with a fresh snapshot
captured before any leaf edit. Never recapture over committed leaf work, rebaseline or widen a
budget. The permanent Ship template wording (steady-state rule) is Slice 3 and is **not**
authored here. **Binary/source relationship**: the workspace `.bin/gsd.exe` can differ from
source (the historical snapshot is v1 while the source loader requires v3). Ship must establish
that relationship first, and after U18 must rebuild the `gsd` binary from source (Ship-owned) so
the pinned route exists in the binary that runs `workflow task-finish` for 252.001-T. **Binary
probe (Ship, before the 252.001-T run)**: the rebuilt binary is checked by a dry
`gsd workflow task-finish` invocation for the pinned identity before any disposition record exists:
the route refuses with a named `HISTORICAL_ROUTE` reason (it exists in the binary) and writes no
receipt, whereas a binary without the route would fall into the strict path and report the v1 snapshot error. **Live acceptance check (Ship, last)**:
the real `gsd workflow task-finish` for 252.001-T emits exactly one `2.0.0` receipt and
`gsd workflow pre-pr` accepts it. Ship does **not** call `shipment return-blocked`, does not release
or resume the lease for this, and does not interleave other 260-S task commits before the verified
head. **Verbatim copy rule**: this Bootstrap Discipline paragraph is copied verbatim into every
harvested task body and the Stage memo. The `dep add` edges between repair tasks are written by
Stage at harvest, not by Ship. Stage runs
no build, test or linter.

## Implementation Units

Task IDs are **plan-local placeholders** (`0.001-T`...); real backlog IDs are bound at harvest and
recorded in the Stage memo and each task body. Each unit is at most two hours, at most four
files and one pattern. Estimate bands (human-equivalent): `S` is 45-75 minutes and `M` is 90-115
minutes; none is `complexity: high`. Every new test helper and type in `internal/workflow` uses a distinct
prefix (`operational`, `historical`, `receiptV2`) so it cannot collide with the large
`workflow_test.go`; test function names use the capitalized `-run` anchors given per unit
(`LeafChanges`, `LegacyLeafSnapshot`, `OperationalAccounting`, `OperationalAuthority`,
`OperationalProducers`, `OperationalQueue`, `OperationalToolState`, `HistoricalChain`,
`HistoricalDisposition`, `OperationalClassifier`, `HistoricalCommits`, `HistoricalAccounting`,
`ReceiptV2`, `SkillCV2`, `HistoricalRoute`, `HistoricalHook`, `LineageV2`, `PrePRV2`; none
exist in the repository today). A filter that selects zero tests is a failure: Ship runs
`go test -count=1 -v <pkg> -run '<anchor>'` and confirms at least one `--- PASS`. Tests are
hermetic: they synthesize a v1 snapshot and temporary Git repositories; the real 260-S
artifacts are checked only by Ship at runtime. Every Go unit is
`harness-surface:harness-architect`.

### U1 (0.001-T): Model exact before/after deltas

- **Domain**: Go gates, leaf delta model.
- **Wave**: 1.
- **Depends on**: none.
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/gates/leaf_diff.go`
- `internal/gates/leaf_diff_test.go`

#### Changes

Add an additive `Changes` field to `LeafDeltaReport` carrying, for
each changed path, the before and after `LeafPathState` (existence, mode, digests, status).
It is tagged `json:"-"` (or populated only by a separate entry point), so the `gsd gate leaf-diff`
JSON output is **byte-identical** to today. `CapturePath` is filtered **inside the compute
function** for both `ChangedPaths` and `Changes`, so no consumer re-filters it.
`ChangedPaths` and `VerifyLeafSurfaceBounds` stay strict and unchanged. `gates` must not import
`internal/checkpoint` or `internal/session`.

#### Verification

Failure-first: exact before/after state on modified, deleted and mode-changed paths;
`CapturePath` absent from both; marshalled `LeafDeltaReport` JSON unchanged by the field (golden
bytes); existing leaf-diff
tests unchanged. Ship runs `go test -count=1 -v ./internal/gates -run 'LeafChanges|LeafDelta'`
and then the package.

### U2 (0.002-T): Read-only v1 snapshot adapter and the pinned identity table

- **Domain**: Go gates, legacy snapshot and pin.
- **Wave**: 2.
- **Depends on**: U1 (0.001-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/gates/leaf_snapshot_v1.go`
- `internal/gates/leaf_snapshot_v1_test.go`
- `internal/gates/historical_route_pin.go`
- `internal/gates/historical_route_pin_test.go`

#### Changes

**Adapter mechanism** (read-only, in memory, never rewrites the file): `LoadLegacyLeafSnapshotV1`
decodes the `git-index-status-and-backlog-jsonl/v1` shape, **relabels the in-memory snapshot to the
v3 scope**, and then the existing `ComputeLeafDeltaAtHead` (via the U1 entry point) runs unchanged.
Unknown scopes are rejected. After the compute, the adapter **drops only untracked entries** that
`excludedLeafRuntimePath` or the `.engram`/`.copilot` observation difference explain (including
`.gsd/runtime`, which is **never claimed as observed**); a **tracked** change in those paths is still
refused. `LoadLeafDispatchSnapshot` and the v3 path keep refusing v1.
Export the value type `HistoricalRoutePin` and the single constructed instance
`HistoricalRoutePinned()` with the constants above, `IsHistoricalRouteIdentity(shipment, task)` and
`CheckPinnedSnapshotAtRuntime(workspace, pin)` (the Ship-runtime read-only compare of the real v1
file's raw SHA-256 and `head_sha` against the pin). The value type is the only thing other units take as a
parameter; there is **no mutable override**. The adapter runs **before** any `opts.baseline` load by
design (the call-site ordering is U16).

#### Verification

Synthesized v1 decode without mutation (byte equality of the source file); v1 relabel plus compute;
untracked `.engram`, `.copilot` and `.gsd/runtime` dropped, a **tracked** change in the same paths
refused; unknown-scope refusal; v3 runtime exclusion not broadened; **one test asserts the literal
pinned constants** (the only test that does); identity predicate exact-match and non-match;
`CheckPinnedSnapshotAtRuntime` against a synthetic pin and file (match and mismatch). Ship runs
`go test -count=1 -v ./internal/gates -run 'LegacyLeafSnapshot|HistoricalRoutePin'`.

### U3 (0.003-T): Path-class partition and exactly-one accounting

- **Domain**: Go gates, pure classifier.
- **Wave**: 2.
- **Depends on**: U1 (0.001-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/gates/operational_accounting.go`
- `internal/gates/operational_accounting_test.go`

#### Changes

Implement `PathClass` (the disjoint partition above, including the `chain-committed` class and the
fixed precedence) over canonical paths, the validator identifiers, and a pure
`AccountOperationalDelta` that takes the U1 `Changes`, the injected `MappedCommitPaths` input, the Part B
set, injected per-class validator callbacks and an allowed-validator set for the operation row.
Zero classes, two classes (including foreign-versus-deliverable and deliverable-versus-chain-committed),
the `other` class, an unknown validator, a validator not permitted for the row, missing evidence, or
ambiguity is a refusal naming the path. The **clean-at-HEAD signal** is an input per path
(`ChainCleanState{headBlobSHA256, worktreeSHA256, mode, exists, statusClean}` supplied by U12);
`chain-committed` requires every field to agree. Pure: no file, process, checkpoint or session access.

#### Verification

Table tests for the partition (every class, mixed-case backlog root, `.git` segments, trailing
dot/space, reparse-style and outside-root spellings, a configured non-default backlog root),
duplicate class, unclaimed path, foreign mutation including chmod and delete, unknown validator,
and a no-overlap property test across a generated path set. **Failure-first chain-committed
fixtures**: a mapped docs path clean at HEAD is accepted; an unmapped docs path refused; a mapped but
dirty docs path refused; a blob or mode mismatch refused; a mapped checkpoint path that is dirty falls
through to the checkpoint class. Ship runs
`go test -count=1 -v ./internal/gates -run 'OperationalAccounting'`.

### U4 (0.004-T): Lease role, phase and session authority

- **Domain**: Go workflow, authority for the historical rows.
- **Wave**: 3.
- **Depends on**: U3 (0.003-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_authority.go`
- `internal/workflow/operational_authority_test.go`

#### Changes

Encode rows 1, 4, 7 and 8 as a table mapping row to permitted lease role/phase/status and the
allowed-validator set handed to U3. Resolve authority from `session.Status` with
`status=active`; build the Ship session set (`SessionID` ∪ `History`); require the invoker
session to equal the **current** `lease.SessionID`; implement the `lease_fingerprint` consumer
rule above; use the single enforcement reader `workflow.SessionEnforcement` (absent or `false`
refuses). Code and test names state that this does not authenticate the invoker. No new lease
state, no public command.

#### Verification

Matrix tests for each encoded row with allowed and crossing cases, enforcement off, missing
config, missing lease, resumed-session history (record acceptable, invoker not), fingerprint
match by current lease and by history, role mismatch. Ship runs
`go test -count=1 -v ./internal/workflow -run 'OperationalAuthority'`.

### U5 (0.005-T): V-CHECKPOINT (Ship and Stage branches) and V-LOG

- **Domain**: Go workflow, producer validators.
- **Wave**: 4.
- **Depends on**: U4 (0.004-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_producers.go`
- `internal/workflow/operational_producers_test.go`

#### Changes

V-CHECKPOINT via `checkpoint.ClassifyBytes` (`workflow` already reaches `internal/checkpoint`
through `session`, so no new cycle) implementing **both** the Ship and the Stage branch exactly
as in the class table, including the Stage disposition phase reservation, committed-blob reads
(**bytes-in entry points**; commit-level callers pass blob bytes), exact-digest admission of
uncommitted Stage records and the resolved-record rule. The disposition selection is **injected as
`dispositionView`** produced by U9 (U5 neither selects nor imports U9; the dependency edge is
U9 consuming U5's types, and the view type is defined in U5). V-LOG: contained,
bounded read; stem is a member or admitted id; wholly-new or prefix-preserving append by hashing
the first `baseline.Size` bytes of the current file; each appended line bounded and one JSON
object; truncation or deletion refused. V-LOG shares this file and is a small bounded function; it
is the same pattern (a bytes-in validator with the same digest check), which is why it stays in this
unit and the unit stays at most two hours. Backlog root via `backlogroot`. Each validator hashes the
bytes it reads and compares to the delta `after` digest, size and mode (refuse on mismatch).

#### Verification

Valid checkpoint fixtures are produced by the real `gsd checkpoint create` code path
(`checkpoint.Create` with a runner) or a contract fixture matching the canonical writer's golden
bytes, never hand-built JSON; log fixtures follow the canonical Backlogit event line shape
recorded in the fixture. Failures: wrong agent, session, shipment; missing shipment; empty phase;
Stage record whose session is in the Ship set; a second `stage-disposition` record; malformed;
duplicate key; modified or deleted baseline record; rewritten prefix; truncation; non-member log;
digest mismatch between delta and read. Ship runs
`go test -count=1 -v ./internal/workflow -run 'OperationalProducers'`.

### U6 (0.006-T): V-QUEUE

- **Domain**: Go workflow, queue producer validator.
- **Wave**: 4.
- **Depends on**: U4 (0.004-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_queue_producer.go`
- `internal/workflow/operational_queue_producer_test.go`

#### Changes

V-QUEUE per the class table: frontmatter `id` equals stem; membership from the live shipment
manifest or `admitted_item_ids`; the `## File Budget` section parsed with `parseWorkflowFileBudget`
from both the file **bytes** and the baseline-commit **blob bytes** and compared; the validator
**counts `## File Budget` headings itself** and refuses more than one; new items
created-only; queue-to-archive moves per the class table; validity-only (honest limit). Backlog root
via `backlogroot`; symlink/reparse and outside-root paths refused.

#### Verification

Budget-edit refusal; duplicate budget heading (the parser itself does not refuse it); new-item path;
id/stem mismatch; non-member refusal; admitted-id acceptance; **a status flip on a non-target member
refused**; configured non-default backlog root; containment failures; the archive-move rule. Ship
runs `go test -count=1 -v ./internal/workflow -run 'OperationalQueue'`.

### U7 (0.007-T): V-TOOLSTATE and V-FOREIGN

- **Domain**: Go workflow, tool-state and foreign-state validators.
- **Wave**: 4.
- **Depends on**: U4 (0.004-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_toolstate_producer.go`
- `internal/workflow/operational_toolstate_producer_test.go`
- `internal/workflow/testdata/operational_backlog_layout.txt`

#### Changes

V-TOOLSTATE: the static literal table above, checked by a contract test against the fixture
`operational_backlog_layout.txt` (a recorded list of the live layout names; every fixture name is
classified as exactly one of table-member or refused, so an omitted real name fails the test, not
production). V-FOREIGN: refuses any Part B path that appears in `Changes`, using
`gates.LoadWorktreeBaseline` for membership only and before/after mode/existence for chmod and
delete (an unchanged foreign path is simply absent from the delta, so unchanged foreign paths pass
by construction; this is stated, not hidden).

#### Verification

Tool-state in and out of the table (`registry.yaml` and `config.yaml` refused; `.locks/**`,
`telemetry.jsonl` accepted; `templates/**`, `ops/**`, `archive/checkpoints/**`, `archive/queue/**` and
non-admitted `archive/<stem>.md` refused; `archive/stash.jsonl` not tool-state); fixture-vs-table
equivalence; foreign mutate, delete and chmod
refusal; unchanged foreign pass. Ship runs
`go test -count=1 -v ./internal/workflow -run 'OperationalToolState'`.

### U8 (0.008-T): Historical first-parent chain and the path-set digest

- **Domain**: Go workflow, Git topology.
- **Wave**: 3.
- **Depends on**: U2 (0.002-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/historical_chain.go`
- `internal/workflow/historical_chain_test.go`

#### Changes

Given a **`HistoricalRoutePin` value passed as a parameter** (never a package-level constant read),
the task commit and candidate head: verify ancestry; require the task commit's parent to
equal `pin.Baseline` and its path set to equal the budget; enumerate the first-parent range
`(task_commit, verified_head]` with each commit's byte-sorted path set and its `paths_sha256`
(single exact preimage above, `--no-renames`, one function `pathSetDigest`); reject merges, root
commits and empty path sets; assert the two budget blobs at the candidate equal the task-commit blobs.
Pure Git plumbing through the existing fixed-argv helpers; no mapping logic.

#### Verification

Real temporary-repository tests (not this checkout) with a **synthetic pin built by the test**:
linear chain; merge commit; wrong parent;
widened task commit; non-descendant head; later commit touching a budget path; empty path set; the
`paths_sha256` test (synthetic commit, independently built literal preimage, one trailing
LF per path, differs from the LF-join form). Ship runs
`go test -count=1 -v ./internal/workflow -run 'HistoricalChain'`.

### U9 (0.009-T): Stage disposition record contract

- **Domain**: Go workflow, disposition parsing and validation.
- **Wave**: 5.
- **Depends on**: U5 (0.005-T), U8 (0.008-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/historical_disposition.go`
- `internal/workflow/historical_disposition_test.go`

#### Changes

Parse and validate the Stage Disposition Checkpoint Contract: location under
`context.stage_disposition`, `paths_sha256` algorithm, unique selector, unique self-introducing
commit (adds the checkpoint file; its path set equals `final_commit_paths` plus the file, a
cross-check only), `stage_checkpoints` digests, `harvest_ids` and `admitted_item_ids` (non-empty,
validated with the ID grammar; `harvest_ids` a subset of `admitted_item_ids`), Stage session outside
the Ship session set, `lease_fingerprint` through the U4 rule, no later Stage commit. U9 **produces the
`dispositionView`** (selected path, SHA-256, digest allow-list) that U5 and U11 take as an input and
is the **single owner of the resolved-record rule** (the status-only `active` to `resolved` diff), exposed
as one predicate over blob bytes.

#### Verification

Missing or duplicate record, wrong shipment/task, record session inside the Ship set, missing
`harvest_ids`, `harvest_ids` not a subset of `admitted_item_ids`, traversal-shaped IDs, tampered
digest, wrong self-introducing commit, later Stage commit, a second disposition record, the resolved-record
predicate against the recorded observed bytes (and a non-status diff refused). Ship runs
`go test -count=1 -v ./internal/workflow -run 'HistoricalDisposition'`.

### U10 (0.010-T): Closed classifier facade (historical rows only)

- **Domain**: Go workflow, shared classifier entry point.
- **Wave**: 5.
- **Depends on**: U2 (0.002-T), U3 (0.003-T), U5 (0.005-T), U6 (0.006-T), U7 (0.007-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/operational_classifier.go`
- `internal/workflow/operational_classifier_test.go`

#### Changes

Export `ClassifyOperationalDelta(ctx, Request) (Result, error)` with `Request` carrying workspace,
operation row, shipment, task, session, the `LeafDeltaReport` with `Changes`, the baseline
snapshot, the injected **`MappedCommitPaths`** and per-path **`ChainCleanState`** inputs (produced by U12)
and the injected `dispositionView`. There is **no `mode` parameter** (the speculative parameter is
dropped; the Slice 2 ordinary-path plan adds whatever entry it needs, and an unknown operation row is
refused). It composes U3-U7, resolves authority through U4,
and returns a deterministic result digest over the sorted path-class-validator-state tuples.

#### Verification

End-to-end table: valid operational delta passes; unclaimed, doubly classed, wrong session,
enforcement off, unknown operation row and digest-mismatch cases refuse; **mapped docs path clean at HEAD
accepted, unmapped refused, mapped but dirty refused, blob mismatch refused** (through the facade);
the result digest is stable
and changes when any accepted path byte changes. Ship runs
`go test -count=1 -v ./internal/workflow -run 'OperationalClassifier'`.

### U11 (0.011-T): Commit-level validators V-STAGE-COMMIT and V-REPAIR

- **Domain**: Go workflow, commit-level validators.
- **Wave**: 6.
- **Depends on**: U6 (0.006-T), U7 (0.007-T), U8 (0.008-T), U9 (0.009-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/historical_commits.go`
- `internal/workflow/historical_commits_test.go`

#### Changes

V-STAGE-COMMIT (both acceptance branches, allow set, hard-deny set, every path in any 260-S task File
Budget and every Part B baseline path denied, disposition listing, matching `paths_sha256`, regular-file
mode checks, no renames/copies/symlinks/gitlinks) and V-REPAIR (candidate set = the `harvest_ids` tasks with budgets
read from immutable blobs, subset of exactly one budget, multi-budget paths refused, passing task
receipt, ancestor-of-`head_sha`). Each queue, checkpoint and stash path inside a Stage commit is
validated by its class rule at commit level through the **bytes-in entry points** of U5 and U6 and the U9 resolved-record predicate
(V-STASH lives here), reading blobs, never the working tree.

#### Verification

Real temporary repositories mirroring the five recorded Stage path-set shapes (docs only; docs plus
a checkpoint; docs, checkpoint, queue and stash) accepted; a Stage commit touching `internal/`,
`.github/`, a budget path, a Part B path or `*.yaml` refused; **a final self-introducing commit that
declares a denied path in `final_commit_paths` and one that touches a denied path without declaring it
are both refused**; a symlink, rename and mode-`160000` entry refused; repair subset, non-ancestor receipt,
a multi-budget path (refused, no tie-break), a non-candidate task budget and no-qualifying-task
cases; a resolved Stage record accepted only for the status-only
diff. Ship runs `go test -count=1 -v ./internal/workflow -run 'HistoricalCommits'`.

### U12 (0.012-T): Chain mapping, full-delta step and the accounting digest

- **Domain**: Go workflow, historical accounting.
- **Wave**: 7.
- **Depends on**: U8 (0.008-T), U9 (0.009-T), U10 (0.010-T), U11 (0.011-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/historical_accounting.go`
- `internal/workflow/historical_accounting_test.go`

#### Changes

Map every chain commit exactly once to a V-STAGE-COMMIT entry or a V-REPAIR receipt (U8 pin value
passed in); build the **`MappedCommitPaths`** input and the per-path `ChainCleanState` (head blob
SHA-256 versus worktree SHA-256, mode, existence, `git status` clean; reads only the working
tree and Git); run the full snapshot-to-current delta through the U10 classifier (v1 adapter);
produce the ordered accounting digest by the commit-level preimage above and a separate live-state
result digest. Missing, duplicate, unmapped, reordered, extra or path-set-mismatched entries fail.
Accounting is split from U11 so each unit stays below the two-hour and high-complexity limits.

#### Verification

Failure-first with synthesized fixtures mirroring the five Stage commit shapes plus a synthetic
repair commit; every failure mode; full-delta classification including a resumed-session Ship
checkpoint, a Stage record admitted only by digest, a mapped docs path clean at HEAD (accepted), a mapped
path dirtied after the commit (refused) and an unmapped extra commit (refused); the commit-level digest
reproduced without the working tree. Ship runs `go test -count=1 -v ./internal/workflow -run 'HistoricalAccounting'`.

### U13 (0.013-T): v2 task receipt and the identity predicate

- **Domain**: Go workflow, receipts.
- **Wave**: 8.
- **Depends on**: U12 (0.012-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/receipts.go`
- `internal/workflow/receipts_v2_test.go`

#### Changes

Add the v2 task receipt (schema `2.0.0`) with `task_head_sha`, `verified_candidate_head_sha`,
snapshot digest, File Budget digest, accounting digest and live-state result digest; `head_sha`
mirrors `task_head_sha`. Ordinary tasks keep writing v1. The pre-PR receipt schema stays `1.0.0`.
Add `taskReceiptRequiresV2(shipment, task)` decided **by identity** from the U2 pin (never from
receipt content), a validator that refuses `2.0.0` for any other identity, and one shared
chain-acceptance helper that recomputes the chain through U8/U11/U12 for the other consumers. The
receipt lives under `.gsd/runtime` (not observed by leaf verification), so no self-path exclusion
is needed.

#### Verification

Round-trip; ordinary-path v1 unchanged; identity predicate (pinned identity requires v2; any other
identity with `2.0.0` refused; hand-written v1 for the pinned identity refused). Ship runs
`go test -count=1 -v ./internal/workflow -run 'ReceiptV2'`.

### U14 (0.014-T): Accept the v2 task receipt in Skill-C evidence

- **Domain**: Go gates, Skill-C evidence.
- **Wave**: 9.
- **Depends on**: U13 (0.013-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: low.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/gates/skillc_evidence.go`
- `internal/gates/skillc_evidence_test.go`

#### Changes

`validateTaskReceipt` (`skillc_evidence.go:117-119`, `schema_version != "1.0.0"`) accepts `2.0.0`
**only** for the pinned identity (U2 table) with the additional fields, requires
`task_head_sha` to equal `pin.TaskCommit` for that identity and **refuses v1 for the pinned identity**;
`ModeTaskFinishCandidate`
(`:147-158`) compares the v2 `verified_candidate_head_sha` to `opts.HeadSHA` (`CandidateTaskReceipt.HeadSHA`
is the **task head**, `VerifiedCandidateHeadSHA` the verified head) and treats
`task_head_sha` by ancestry; persisted and pre-PR modes accept v2 with the same fields. The gates file
holds only structural acceptance; **trust comes from the consumer recomputation in `workflow`**, not
from Skill-C. The file
must not import `internal/workflow`, `internal/checkpoint` or `internal/session`. The tokenomics
ledger reads receipts generically (`internal/tokenomics/ledger.go:646-700`) and
`internal/cli/review_cmd.go:1310-1338` only calls `EvaluateSkillCEvidence`; neither needs an edit.

#### Verification

v1 and v2 acceptance in every mode, `2.0.0` for another identity refused, tamper refusal,
head-mismatch refusal for the v2 candidate mode, unknown schema refusal. Ship runs
`go test -count=1 -v ./internal/gates -run 'SkillCV2|SkillC'`.

### U15 (0.015-T): The exact 260-S / 252.001-T route body

- **Domain**: Go workflow, recovery-only task-finish route.
- **Wave**: 10.
- **Depends on**: U2 (0.002-T), U12 (0.012-T), U13 (0.013-T), U14 (0.014-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/task_finish_historical.go`
- `internal/workflow/task_finish_historical_test.go`

#### Changes

A new file holding the Historical Route steps 1-7 as one function that takes the **`HistoricalRoutePin`
value** and **injected shared-tail callbacks** (line-ending preflight, selective-test runner, post-runner
re-classification, Skill-C candidate check, receipt writer). U16 closes those callbacks over the
**existing** `RunTaskFinish` implementations, so there is exactly **one** implementation of the tail
(this unit does not duplicate it; the callbacks are defined in this file as an interface and U16 provides the
existing code as the implementation). It loads the snapshot via the U2 adapter, runs
U8/U9/U11/U12, cross-checks `--baseline`/`--owned` against the pin, re-resolves HEAD and re-compares the
digests immediately before the write, and writes the v2 receipt only on complete
success. No flag opts in. No rebaseline, snapshot rewrite or budget change.

#### Verification

Route tests with **synthetic pin, snapshot and temporary repositories** and fake callbacks: passes after all
repair receipts exist; each failure mode
refuses; a HEAD change between classification and write refuses; snapshot bytes and File Budget unchanged;
Skill-C candidate check uses the task head and the verified head; v2 never written on partial success.
Ship runs `go test -count=1 -v ./internal/workflow -run 'HistoricalRoute'`.

### U16 (0.016-T): Hook the identity branch into task-finish and reuse

- **Domain**: Go workflow, task-finish call site.
- **Wave**: 11.
- **Depends on**: U15 (0.015-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/task_finish.go`
- `internal/workflow/task_finish_historical_hook_test.go`

#### Changes

In `RunTaskFinish`, branch on the pinned identity (the real constants are bound **here**, via the U2
`HistoricalRoutePinned()` value, passed into the U15 function) **after** session verification (`:47`)
and **before** the reuse call (`:86-87`), the `opts.baseline` load and the generic committed-path
check (the three ordering points above); every other identity keeps the existing
flow byte-for-byte. The U15 shared-tail callbacks are closed over the existing task-finish code here.
`reusableTaskFinishReceipt` (`task_finish.go:267`) uses the U13 predicate: for
the pinned identity it **never** accepts `2.0.0` (the route always re-verifies) and refuses v1; for every
other identity v1 remains required and `2.0.0` is refused, so a v2 receipt otherwise falls through to
full re-verification.

#### Verification

Hook tests: pinned identity enters the route (before any baseline load or reuse); other identities are
unchanged (S1-AC7 regression);
`reusableTaskFinishReceipt` v1/v2 matrix by identity; ordering (the v1 snapshot is not passed to
`LoadLeafDispatchSnapshot` for the pinned identity). Ship runs
`go test -count=1 -v ./internal/workflow -run 'HistoricalHook'` and then `-run 'TaskFinish'`.

### U17 (0.017-T): Preserve the v2 chain through lineage consumers

- **Domain**: Go workflow, lineage.
- **Wave**: 10.
- **Depends on**: U13 (0.013-T), U14 (0.014-T).
- **Cadence**: `per_task_full`.
- **Size**: M; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/lineage.go`
- `internal/workflow/lineage_receipt_v2_test.go`

#### Changes

Every receipt consumer in `lineage.go` uses the U13 predicate and shared helper: the batch loader
(`~:138-150`, which copies only a subset of fields) retains the v2 fields;
`validateWorkflowCachedTaskEvidence` (`~:745-766`), `workflowTaskReceiptFresh` (`:1042`), the
sibling-lineage block (`~:1279-1357`), `workflowShipmentOwnedPathUnion` (`~:1473-1510`) and the
non-batch paths (`~:885-896`) accept v2 only for the pinned identity and refuse v1 there; for every
other identity `2.0.0` is refused. Recompute the v2 chain from `task_head_sha` to
`verified_candidate_head_sha` and require tampering of digest, head, identity or producer record to fail.
Mechanical change through the helper; no new logic. U17 has more than five call sites, so it is the
largest M unit (about 110 minutes); if Ship's own estimate exceeds two hours it records a blocker and returns to Stage
rather than widening the file budget.

#### Verification

Tampered accounting digest, stale head, v1-where-v2-required, `2.0.0` for another identity, identity
tampering, per-path lineage still passing at `head_sha`. Ship runs
`go test -count=1 -v ./internal/workflow -run 'LineageV2'` and then `-run 'Lineage'`.

### U18 (0.018-T): Recompute the v2 chain in pre-PR and reuse

- **Domain**: Go workflow, pre-PR.
- **Wave**: 12.
- **Depends on**: U16 (0.016-T), U17 (0.017-T).
- **Cadence**: `per_task_full`.
- **Size**: S; **Complexity**: medium.
- **Harness declaration**: `harness-surface:harness-architect`.

#### File Budget

- `internal/workflow/pre_pr.go`
- `internal/workflow/pre_pr_historical_chain_test.go`

#### Changes

Pre-PR and receipt reuse (`pre_pr.go:185-214`, before the reuse decision) require
`verified_candidate_head_sha` to be an ancestor of the pre-PR candidate and re-run the chain
recomputation through the shared lineage batch. Commits after the verified head are not re-mapped.
The pre-PR receipt stays `1.0.0`; `close.go` is not touched. If a failing test proves that the
lineage change alone suffices, `pre_pr.go` stays a passenger and only the test is added.

#### Verification

Ancestor refusal; non-ancestor candidate; later non-Stage commit after the verified head (accepted
when it does not touch the budget); tampered accounting digest; reuse refusal on stale head;
pre-PR receipt schema still `1.0.0`. Ship runs `go test -count=1 -v ./internal/workflow -run 'PrePRV2'`
and then `-run 'PrePR'`.

## Dependency Graph

```text
U1 -> U2 -> U8 -> U9 -> U11 -> U12
U1 -> U3 -> U4 -> U5 -> U9
                U4 -> U6 -> U10
                U4 -> U7 -> U10
U6, U7 -> U11
U2, U3, U5, U6, U7 -> U10 -> U12
U12 -> U13 -> U14 -> U15 -> U16
U13, U14 -> U17
U16, U17 -> U18 -> 252.001-T (blocked by the last unit)
```

The graph is acyclic. Harvest creates one feature (no `harness-surface` label) with tasks for
U1-U18, all added to the existing active shipment `260-S` (preserving its `blocks` dependency on
259-S). An explicit `blocks` edge makes `252.001-T` depend on the task bound to U18 (which
transitively follows every other repair task); the direction is verified against `backlogit dep`
semantics and cycle-freedom is checked before the edge is written. **Edge literals** (the `dep add`
direction was verified: `backlogit dep add <item> <depends-on> --type blocks` makes `<item>` depend
on `<depends-on>`, the same direction as the existing `260-S -> 259-S (blocks)`): each unit edge is
`backlogit dep add <U-n real id> <U-m real id> --type blocks` for every "Depends on" entry above,
and the unblock edge is `backlogit dep add 252.001-T <U18 real id> --type blocks`. **The unit-to-unit
edges are written by Stage at harvest** (Ship writes none). Ship must not call `shipment return-blocked`.
**Only the earlier repair tasks
stay executable while 252.001-T is blocked.** Only IDs returned by this harvest enter the shipment.
No second shipment, branch or worktree. The pin removal after 252.001-T closes (sunset) is owned by the
deferred follow-up stash entry captured by this Stage session (recorded in the memo with its ID).
Shared-file ordering: `task_finish.go` is touched only by
U16; `receipts.go` only by U13; `lineage.go` only by U17; `pre_pr.go` only by U18. U18 is the
**last** task; `pre_pr.go` is conditional (a passenger if the lineage change suffices) and the unit
is valid when only its test file changes.

## Decisions and Rationale

1. Keep `VerifyLeafSurfaceBounds` strict; operational authority is a separate typed result, never a
   bypass inside the leaf allowlist.
2. Cooperative evidence: lease role/session/phase plus exact state plus closed validators over a
   disjoint path-class partition. No claim of invoker authentication.
3. Commit-level validators classify a commit's actual path set; a checkpoint declaration binds a commit
   but never defines what its paths may be.
4. One-way chain: baseline and lease, canonical producer, observed state, task receipt, pre-PR receipt. A
   receipt never authorizes its own publication.
5. v1 snapshots and receipts stay immutable and read-only; the v2 receipt is written only by the
   historical route and required by identity.
6. The pre-PR receipt stays v1 and `close.go` is unchanged.
7. Preserve lease ownership: Stage never resumes, releases or edits the Ship lease or checkpoint.
8. Slice 1 is the historical window only; the ordinary path, the CLI and the documentation are later slices.

## Risks and Caveats

* Forgery or inherited-environment use by a same-user process is not detected (stated).
* V-LOG, V-QUEUE and V-TOOLSTATE prove validity, not authorship; frontmatter other than `id` on admitted
  queue items is not frozen.
* Until Slice 2 lands, ordinary tasks keep today's strict behavior and the bootstrap discipline above.
* 252.001-T is currently `active` and gains a `blocks` edge; Ship must treat it as blocked until U18's
  receipt exists, without releasing, resuming or closing it.
* Receipt reuse is sensitive to tracked non-prose commits (`CodeTreeOID`).
* The resolved-Stage-record diff rule depends on the exact bytes the checkpoint-resolve operation
  writes; the unit fixture records them and a drift fails closed.
* Plan size: 18 tasks, each at most two hours; none is `complexity: high`.

## Plan Hardening Signals

| Signal | Present | Reason |
|---|---|---|
| Public API/schema/contract change | yes | Additive receipt v2 and delta model; no CLI flag change |
| Security/auth/permission-sensitive behavior | yes | Operational-evidence authority; fail-closed |
| Migration/destructive/irreversible action | no | No data migration; no history rewrite |
| External integration/operator checkpoint | yes | Active Ship lease and checkpoint preserved |
| High runtime/rollout/rollback risk | no | Additive, recovery-route-limited |

Requires plan hardening: yes.

## Plan Hardening

Freeze scope to each unit's File Budget. Retain the existing sanitizer, containment, fail-closed and
no-publication-on-failure invariants.

| ProposedAction | ActionRisk | ActionResult |
|---|---|---|
| summary: add delta model, adapter, validators, v2 receipt and consumers; targets: the per-unit File Budgets; change_kind: local edits by Ship; rollback: revert only Ship's scoped commits; approval_required: false for scoped Ship implementation | moderate | planned |
| summary: historical task-finish for 252.001-T; targets: v2 receipt under `.gsd/runtime/receipts/tasks`; change_kind: runtime write; rollback: delete only that receipt; approval_required: false | moderate | planned |
| summary: publish the combined release; targets: future shipment PR; change_kind: rollout; rollback: operator-approved merge-commit revert; approval_required: true | moderate | planned |

No destructive action is authorized. Engram is degraded and KBDB was not consulted; narrow source
reads and compound learnings replace them. Reviewer capabilities are declared before review; record
literal `dispatch_mode:` and `decision:` markers. At most two review passes apply to this lineage.

## Runtime Verification and Closure

No new runtime surface. Healthy: the historical window classifies and the route emits one v2 receipt
only on complete accounting; every crossing fails closed. Failure: unclassed or doubly classed paths
accepted, foreign state mutated, a partial receipt written, a v1 receipt accepted where v2 is required,
or a state change between classification and receipt. Owner: Ship/operator. Rollback before merge: Ship
reverts its scoped commits; after merge, an approved P-009 revert.

## Workflow and Stage Gate Sequencing

`workflow.pr_mode: combined`: one semantic branch `feat/hermetic-git-binding-fixtures`, one fresh Ship
session, one Draft PR, in-branch closure, `gh pr ready`, one merge. Stage stops at the verified assembly
into 260-S. `gsd stage verify` evaluates `pre_claim` and is not applicable to the already-active 260-S
(a `restage` mode is a deferred follow-up); Stage uses phase-correct manual gates and states this. Ship
claim, lease resume and implementation remain Ship-owned; the existing Ship checkpoint stays untouched.

## Plan Review

Review pass 2: **FAIL** (plan revision 2). See `docs/reviews/operational-evidence-slice-1-unblock-plan-review.md`.
