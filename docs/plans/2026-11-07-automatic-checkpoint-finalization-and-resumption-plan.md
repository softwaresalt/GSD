---
title: "Automatic PR-Merge Checkpoint Finalization and Scoped Workflow Resumption"
description: "Specification and implementation plan (2C069ED0) for role-separated PR-merge checkpoint finalization (Regime A), post-merge crash auto-reconciliation with merge-OID ancestry and exact-head/supersession proof (Regime B), liveness-verified non-terminal resumption (Regime C), non-CAS lock+digest+receipt resolution over official backlogit CLI, and targeted carry-forward branch switching."
doc_type: guide
source: docs/plans/2026-11-07-automatic-checkpoint-finalization-and-resumption-plan.md
date: 2026-11-07
plan_id: "automatic-checkpoint-finalization-and-resumption"
revision: 2
plan_revision: 2
status: draft
requires_plan_hardening: "yes"
stash_refs:
  - "2C069ED0"
compound_refs:
  - "docs/compound/workflow-issues/post-plan-merge-branch-handoff-2026-11-07.md"
related_shipments:
  - "235-S (distinct C1 bootstrap boundary; not modified by this plan)"
source_history:
  - "created revision 1 (draft) from operator ruling 2C069ED0 and compound learning docs/compound/workflow-issues/post-plan-merge-branch-handoff-2026-11-07.md"
  - "revised to revision 2 (draft) remediating contract flaws: (1) complete frontmatter metadata and revision 2 tracking; (2) immutable schemas/harness-config/1.3.0.schema.json preservation with new 1.4.0 mirror, root pointer update, and fail-closed config validation/migration; (3) P-010/P-001 role separation in Regime A (Stage never runs pr-lifecycle; Orchestrator/Ship routes merge-completion evidence to owning role) and guarded producer link creation/supersession in checkpoint.context without invented backlogit CLI flags; (4) standard feat/* prefix vocabulary, explicit operation_kind + phase_completion_condition tuple, removal of ancestor-head fallback in favor of exact reviewed_head or verified machine supersession chain, and mergeCommit.oid ancestry proof; (5) strict Regime C separation of policy enablement vs. active scope grant vs. mandatory owner-liveness proof (same-parent completed-child or verified OS lease/termination proof; never satisfied across independent V1 sessions by naming scope, config true, stale DARK_MODE_ACTIVE, or age); (6) non-CAS lock + pre/post SHA-256 digest re-read + durable intent/completion receipts around official backlogit checkpoint resolve; and (7) split single-concern units (U1a..U5), atomic template/mirror parity rule, requirement traceability, runtime verification/closure criteria, and failure-first test matrix"
---

# Implementation Plan: Automatic PR-Merge Checkpoint Finalization & Scoped Resumption

## 1. Status Banner: Live Recovery Executed vs. Draft Product Specification

* **Live Incident Disposition (Completed 2026-11-07)**: Parent Orchestrator routed `_Ship` (`gpt-6.1-terra`) and recovered `.backlogit/checkpoints/checkpoint-20261106-172015.json` (`agent: "ship"`, `phase: "plan-publication-pr-review-blocked"`, PR 73) with explicit operator selection and confirmation. Owner verified `CheckpointV1` schema, PR 73 merged (`28446316cc537d3eea8cbec85179590a55493272`), review threads/gates/audits clean, and resolved the record via official `.\.bin\backlogit.exe checkpoint resolve checkpoint-20261106-172015.json`. Enumeration (`gsd checkpoint scan --json` + `backlogit checkpoint list`) confirmed `scan_total: 51, scan_valid: 51, scan_blocking: 0, active_count: 0`. `235-S` remains `queued` (not claimed).
* **Product Status (`status: draft`, Revision 2 — Specification Only, Not Yet Implemented)**: The automated merge-completion finalizer (`gsd checkpoint finalize-merged`), `sync-default-branch` operation, `1.4.0` config schema, and scoped resumption rules below are **product specifications for future implementation under `2C069ED0`**, not yet implemented in `internal/`, `schemas/`, `templates/`, or `.github/`. Do not invoke `gsd checkpoint finalize-merged` until U2 ships.
* **Why Coupled Codification Is Required**: Existing `no automatic resume under any condition`, `EXPLICIT OPERATOR SELECTION`, and `OPERATOR-CONFIRMED RESTORE` rules are pinned by Go anchor and state-machine tests (`internal/harnesssurfaces/ship_harness_activation_test.go`, `tests/fixtures/ship_activation/expected_anchors.json`, `internal/shipmentclose/ship_recovery_state_machine_test.go`, `tests/fixtures/ship_activation/recovery_traces.json`).

## 2. Operator Ruling, Substrate Constraints, & Producer Link Lifecycle (`2C069ED0`)

* **Operator Directive (2026-11-07)**: *"(1) Codify the process needed to automate checkpoint recovery and workflow resumption so operator doesn't have to be chained waiting approve each checkpoint/interruption. Checkpoints should automatically be finalized as part of PR merge. Automatically! (2) Ship authorized."* (Paired with the `2026-11-07T05:29:03Z` automatic return-to-`main` and targeted carry-forward stash rulings in `2C069ED0` and `docs/compound/workflow-issues/post-plan-merge-branch-handoff-2026-11-07.md`.)
* **Pinned `.\.bin\backlogit.exe` v1.13.0 Substrate Constraints (No Invented Flags)**:
  1. `backlogit checkpoint create --state-dump <json>` enforces a **closed** top-level `CheckpointV1` namespace (`schema_version`, `agent`, `session_id`, `phase`, `status`, `created_at`, `updated_at`, `context`, `progress`, `resume_hint`) and **closed** `progress` object, while `context` is an **open** JSON object.
  2. `backlogit checkpoint list` supports only `--agent`, `--feature-id`, `--max-age-hours`, `--shipment-id`, `--status`. `get <filename>` and `resolve <filename>` take `<filename>` positionally with **no** `--pr`, `--merge-sha`, `--expected-sha256`, or `update` subcommand.
  3. `CheckpointV1` has **no** native heartbeat, OS lease, or CAS token (only `created_at`/`updated_at`). Age alone never proves session death.
* **Producer Link Creation & Supersession in `checkpoint.context` (`context.gsd_checkpoint_link_v1`)**:
  * All checkpoint creation MUST flow through the existing guarded producer `gsd checkpoint create --state-dump-file <path>` (`internal/checkpoint/create.go`, inventoried in `schemas/checkpoint-producer-inventory.json` for `adapter-impl`, `stage-step6`, `ship-closure`). Agents and Go code MUST NEVER hand-write or edit `.backlogit/checkpoints/*.json` on disk.
  * At creation time, the owning producer (`stage` or `ship`) embeds `context.gsd_checkpoint_link_v1`: `{link_version: 1, operation_kind, phase_completion_condition, repo, pr_number, branch, base_branch, base_head, publication_head, reviewed_head, expected_action, workflow_id, session_id, supersedes_checkpoint, owner_lease_id, worktree_path}`.
  * Because `backlogit` v1.13.0 has no `checkpoint update` command, when a PR number is assigned or a review-fix commit advances `publication_head` / `reviewed_head`, the owning role creates a successor checkpoint via `gsd checkpoint create --state-dump-file <path>` with `supersedes_checkpoint: "<prior_filename>"` and resolves `<prior_filename>` via official `backlogit checkpoint resolve <prior_filename>`.

## 3. Normative Specification: Three Distinct Regimes

### Regime A — In-Session Role-Separated Merge-Completion Checkpoint Finalizer
Stage is strictly forbidden from PR creation/push/merge (`pr-lifecycle`) under P-010, and cross-role checkpoint resolution is forbidden under P-001. When an authorized PR workflow (**Orchestrator Step 1.5** for `chore/stage-{shipment_id}` staging PRs, or **Ship Step 6 / `pr-lifecycle` Step 6** for `plan/*` publication PRs and `feat/*` / `chore/*` implementation PRs) confirms a PR is `MERGED`:
1. **Verify Merge & `mergeCommit.oid` Ancestry Proof**: Query `gh pr view <pr_number> --json state,mergedAt,mergeCommit,headRefName,headRefOid,baseRefName` and `git fetch origin <baseRefName>`. Require `state == "MERGED"`, non-empty `mergeCommit.oid` (a P-009 merge commit with two parent commit IDs), exact match on `(repo, pr_number, headRefName, baseRefName)`, `git merge-base --is-ancestor <mergeCommit.oid> origin/<baseRefName>` (`exit 0`), and `git merge-base --is-ancestor <headRefOid> <mergeCommit.oid>` (`exit 0`, proving final reviewed PR head ancestry/binding; reject squash/rebase merges with `MERGE_STRATEGY_MISMATCH` irrespective of checkpoint `expected_action`).
2. **Route Completion Evidence to Owning Role (`stage` or `ship`)**:
   * If the completing workflow is **Ship** (`plan/*`, `feat/*`, non-staging `chore/*`), `ship` runs its own finalizer for `agent == "ship"` checkpoints.
   * If the completing workflow is **Orchestrator Step 1.5** (`chore/stage-*`) and an active `stage-pr-publication` checkpoint is owned by `stage`, Orchestrator **never** resolves it directly; Orchestrator routes the verified merge-proof tuple to **Stage** (or invokes the `stage`-scoped finalizer step) so `stage` resolves its own checkpoint.
3. **Completed-Phase & Exact Head / Supersession Predicate (`IsMergeCompletedPhase`)**:
   * Branch prefix alone is validated for route compatibility (`ValidateBranchRouteCompatibility`: `feat/*` [legacy alias `feature/*`], `chore/stage-*`, non-staging `chore/*`, `plan/*`, `post-merge/*`), never as sole phase proof. Completion requires explicit `(operation_kind, phase_completion_condition)` in `context.gsd_checkpoint_link_v1`:
     * `operation_kind: "stage_publication_pr"` (`chore/stage-*`, `agent: "stage"`) or `"plan_publication_pr"` (`plan/*`, `agent: "ship"`) with `phase_completion_condition == "pr_merged_to_base"`: completes ONLY `stage-pr-publication`, `plan-publication-pr-review-blocked`, `plan-publication-ci-blocked`, `plan-publication-awaiting-merge`. Never resolves `build`, `task-execution`, or `post-merge-closure`.
     * `operation_kind: "ship_implementation_pr"` (`feat/*`, non-staging `chore/*`, `agent: "ship"`) with `phase_completion_condition == "pr_merged_to_base"`: completes ONLY pre-merge PR phases (`pr-review-blocked`, `pr-ci-blocked`, `awaiting-pr-merge`). Never resolves `post-merge-closure`, `cascade-close`, `release-tag`, or `compact-context`.
     * `operation_kind: "post_merge_closure"` (`post-merge/*`, `agent: "ship"`): requires `phase_completion_condition == "closure_verified_and_archived"`; never satisfied by PR merge.
   * **Exact Final Head or Verified Supersession Chain (No Blind Ancestor Fallback)**: An older ancestor `publication_head` is **rejected** unless a contiguous, machine-verified `supersedes_checkpoint` chain of same-owner, same-`(repo, pr_number, branch, workflow_id, phase_completion_condition)` records links it to `headRefOid`. Otherwise `publication_head` and `reviewed_head` MUST equal the final accepted `headRefOid`.
4. **Guarded Non-CAS Resolution Before Return-to-`main`**: Execute the Section 4 guarded lock + pre/post digest + intent/completion receipt protocol around `backlogit checkpoint resolve <filename>` and `backlogit sync` before running `gsd op git sync-default-branch`.

### Regime B — Startup Interrupted-Finalization Auto-Reconciliation (Post-Merge Crash Recovery)
If a session crashes *after* PR merge succeeds on GitHub but *before* Regime A finishes, startup recovery (`_orchestrator.agent.md` Step 0.0b routing to `_stage.agent.md` Step 0 or `_ship.agent.md` Step 0) reconciles the already-completed terminal PR phase automatically **without an operator approval prompt** iff `CanAutoFinalizeCompletedPhase(rec)` holds:
1. **Total Corpus Scan & Triage**: `gsd checkpoint scan --json` exits `0` (`blocking.count == 0`). Any `CHECKPOINT_RECORD_MALFORMED`, `CHECKPOINT_ACTIVE_HINTLESS`, or `schema_version != 1` halts fail-closed.
2. **Torn-Intent Inspection First**: Check `.gsd/runtime/checkpoint-finalize/*.intent.json`. If a record on disk has `status == "resolved"` with a leftover `intent.json`, do **not** assume completion: re-verify the `intent.json` merge proof and emit `completed.json` + `backlogit sync` only if valid; otherwise halt fail-closed (`TORN_FINALIZE_INTENT_UNVERIFIED`).
3. **Exact Linkage, Merge-OID Ancestry, & Final Head / Supersession Proof**: For `rec.status == "active"`, require `rec.agent == caller_role`, `IsMergeCompletedPhase` true, `pr.state == "MERGED"`, `mergeCommit.oid` ancestor of `origin/<baseRefName>`, `headRefOid` ancestor of `mergeCommit.oid`, and exact `reviewed_head == headRefOid` (or verified `supersedes_checkpoint` chain to `headRefOid`). Never certify an unlinked ancestor head.
4. **Owner-Scoped Non-CAS Resolution**: Owning role (`rec.agent`) runs the Section 4 guarded resolve for `rec.filename` only. Unmatched or non-terminal checkpoints remain `active`. Offline/failed queries emit `AUTO_FINALIZE_PROOF_UNAVAILABLE` and fall back to operator selection/confirmation.

### Regime C — Non-Terminal Work Resumption Within Authorized Scope & Verified Liveness
Unlike Regimes A/B (which reconcile an already-completed phase via terminal merge proof and never need an approval prompt), reviving **unfinished** execution (`build`, mid-review fix loop, `post-merge-closure`) mutates workspace/branch state and requires **two independent proofs**:
1. **Axis 1 — Current Scope Authorization (Config Toggle != Grant; Stale Dark State != Authority)**:
   * `.gsd/config.yaml` `checkpoint_automation.auto_resume_authorized_scope: true` is a **policy capability enablement gate only** (`false` disables auto-resume globally), never an operator grant by itself.
   * Current scope grant requires either an explicit current-session operator directive covering `shipment_id`/`feature_id` or a validated **current-session** P-017 `DARK_MODE_ACTIVE` state (a historical/stale `DARK_MODE_ACTIVE` string inside a prior checkpoint never authorizes resumption).
2. **Axis 2 — Mandatory Owner-Liveness / Termination Proof (Naming Scope Never Proves Liveness)**:
   * Config `true`, `DARK_MODE_ACTIVE`, checkpoint age (`created_at`/`updated_at`), or the operator explicitly naming `shipment_id`/`feature_id` at startup **never proves the prior owner session has terminated**. Across independent pure-`CheckpointV1` sessions without a verified lease or parent-tree termination proof, silent auto-resume is **forbidden even when the scope is explicitly named** (must request operator confirmation).
   * Routine confirmation is skipped (`AUTO_RESUME_AUTHORIZED`) **only** when Axis 1 holds, exactly one active non-terminal candidate exists for `caller_role`, and **either**:
     * **(L1) Same-Parent Completed-Child Proof**: Resumption runs inside the same live parent Orchestrator process (`parent_run_id` / `session_id` lineage) after the parent runtime verified the prior child turn exited cleanly with zero concurrent child agents; **OR**
     * **(L2) Verified Exclusive Lease & Owner-Termination Proof**: `context.gsd_checkpoint_link_v1` binds `owner_lease_id` and `worktree_path == CWD`, and the local lease supervisor verifies via OS-level exclusive lock on `.gsd/runtime/checkpoint-owner.lock` + `(pid, process_start_time_ns, boot_id)` check that the prior owner process has terminated and the current process holds the exclusive lease.
3. **Non-Waivable Safety Gates**: Never authorizes P-014 merge without readiness/approval, admin bypass, destructive `cascade-close`, `workflow-custody/v1` `operator_verified` adoption, overwriting `.gsd/worktree-baseline.json`, or releasing holds.

## 4. Non-CAS Guarded Resolution Protocol & Gate Pseudocode

Because `backlogit` v1.13.0 `checkpoint get` / `resolve` lack native CAS (`--expected-sha256`), `internal/checkpoint/finalize.go` enforces cooperative atomicity using `internal/ops` primitives without ever hand-writing `.backlogit/checkpoints/<filename>` (true cross-tool CAS against uncooperative external writers is tracked as a dependent upstream `backlogit` contract addition `backlogit checkpoint resolve <filename> --expected-sha256 <hex>`):

```text
FUNCTION GuardedFinalizeMergedCheckpoint(workspace, caller_role, filename, expected_link):
  lock = AcquireExclusiveLock(workspace, ".gsd/runtime/checkpoint-finalize.lock") // FailClosed: FINALIZE_LOCK_CONTENDED
  DEFER ReleaseLock(lock)

  raw_pre, rec_pre = ReadAndClassifyContainedCheckpoint(workspace, filename) // Official get + contained read
  IF rec_pre.status == "resolved" AND HasValidCompletionReceipt(workspace, filename):
    RETURN Ok("ALREADY_RESOLVED_NOOP")
  IF rec_pre.agent != caller_role OR rec_pre.status != "active":
    RETURN Skip("ROLE_OR_STATUS_MISMATCH")

  D_pre = SHA256(raw_pre)
  proof = VerifyMergeAncestryAndHeadOrSupersession(workspace, rec_pre.context.gsd_checkpoint_link_v1, expected_link)
  IF NOT proof.verified:
    RETURN Refused("MERGE_PROOF_MISMATCH", proof.reason)

  WriteAtomicReceipt(workspace, ".gsd/runtime/checkpoint-finalize/" + filename + ".intent.json",
                     {filename, caller_role, expected_sha256: D_pre, updated_at: rec_pre.updated_at, proof})

  raw_post, rec_post = ReadAndClassifyContainedCheckpoint(workspace, filename)
  IF SHA256(raw_post) != D_pre OR rec_post.updated_at != rec_pre.updated_at OR rec_post.status != "active":
    HALT FailClosed("CHECKPOINT_CONCURRENT_MODIFICATION", filename) // Abort before resolve!

  ExecFixedArgv(["backlogit", "checkpoint", "resolve", filename]) // Official CLI mutation only
  verify_rec = ReadAndClassifyContainedCheckpoint(workspace, filename)
  IF verify_rec.status != "resolved":
    HALT FailClosed("RESOLVE_VERIFICATION_FAILED", filename)
  ExecFixedArgv(["backlogit", "sync"])
  PromoteIntentToCompletedReceipt(workspace, filename, proof)
  RETURN Ok("CHECKPOINT_AUTO_FINALIZED")
```

## 5. Technical Bootstrap Boundary for `235-S` (`C1` — Must Not Be Conflated)

Resolving `checkpoint-20261106-172015.json` cleared **only** Step 0.0b (`active_count: 0`). It does **not** make `235-S` ready in-place in `C:\Source\GitHub\GSD` and does **not** waive `docs/plans/2026-11-04-backlogit-workflow-custody-handoff-plan.md` Revision 19 (`Risks` + `C1`, lines 505–531, 699): pre-change `.bin\gsd.exe` `pre_claim` unconditionally sets `capture = true` and calls `CaptureWorktreeBaselineForShipment`, which would overwrite `233-S`'s protected `.gsd/worktree-baseline.json` (`SHA256: 4EA50EBA1EB3E14FC29939C6BB33AF3BACF3CE4B0E4900345732698D2B3944B6`), and holds `hold:6b23ad1f` / `on-hold` on `233-S` and `226.003-T` remain active. `235-S` requires **`Option C1-A`** (operator-provisioned clean execution checkout of `origin/main` with fail-closed return boundary) or **`Option C1-Hold`** (keep `235-S` queued).

## 6. Bounded Implementation Units, File Budgets, & Dependency DAG

Each unit is scoped to <=6 files within the 2-hour rule. **Atomic Template/Mirror Parity Exception (`U4a`, `U4b`)**: because `gsd verify-workspace` enforces render/checksum parity between `templates/**.tmpl` and installed `.github/**` mirrors, each template and its installed mirror MUST ship in the same task.

| Unit | Surface (`size` / `complexity`) | File Budget | Key Changes | Depends On |
|---|---|---|---|---|
| **U1a: Config Schema `1.4.0` & Migration Contract** | `harness-architect` (`S` / `low`, 4 files) | `schemas/harness-config/1.4.0.schema.json`, `schemas/harness-config.schema.json`, `internal/schemacontracts/schemacontracts.go`, `internal/schemacontracts/schemacontracts_test.go` | Publish new `1.4.0.schema.json` + root pointer (preserving `1.3.0.schema.json` byte-exact); add closed `checkpoint_automation` block (`additionalProperties: false`); add `1.3.0 -> 1.4.0` migration and fail-closed unknown-key/unknown-version validation. | None |
| **U1b: Producer Link & Phase Classifier** | `harness-architect` (`S` / `medium`, 3 files) | `internal/checkpoint/types.go`, `internal/checkpoint/decide.go`, `internal/checkpoint/decide_test.go` | Validate `context.gsd_checkpoint_link_v1` in `OriginHarness`; implement `ValidateBranchRouteCompatibility` (`feat/*`, `chore/stage-*`, `chore/*`, `plan/*`, `post-merge/*`) and `IsMergeCompletedPhase` + supersession-chain validator. | None |
| **U2: Non-CAS `finalize-merged` & Liveness Locks** | `harness-architect` (`M` / `medium`, 4 files) | `internal/checkpoint/finalize.go`, `internal/checkpoint/finalize_test.go`, `internal/cli/checkpoint.go`, `internal/cli/checkpoint_args_test.go` | Implement `gsd checkpoint finalize-merged` with `.gsd/runtime/checkpoint-finalize.lock`, `D_pre == D_post` digest check before official `backlogit checkpoint resolve`, `intent.json`/`completed.json` recovery, `mergeCommit.oid` ancestry check, and `.gsd/runtime/checkpoint-owner.lock` liveness verifier. | U1a, U1b |
| **U3: Targeted Carry-Forward Branch-Switch Op** | `harness-architect` (`M` / `medium`, 3 files) | `internal/gitops/switch_sync.go`, `internal/gitops/switch_sync_test.go`, `internal/cli/op.go` | Implement `gsd op git sync-default-branch`: path-scoped `git --literal-pathspecs stash push -- <paths>`, `git switch`, `git pull --ff-only`, `git stash apply --index <stash_oid>`, pre/post working+index SHA-256 & mode check; drop `<stash_oid>` **only** after verified byte-exact restore and applicable approval; retain `<stash_oid>` on conflict (`CARRY_FORWARD_STASH_RESTORE_CONFLICT`); no external temp-copy workarounds. | None |
| **U4a: Agent Templates & Installed Mirrors** | `none` (`M` / `medium`, 6 files) | `templates/agents/{_orchestrator,_ship,_stage}.agent.md.tmpl`, `.github/agents/{_orchestrator,_ship,_stage}.agent.md` | Atomic template+mirror update: Orchestrator Step 0.0b/Step 1.5 (evidence routing to owning `stage` role; no cross-role resolve), Stage Step 0/Step 6 (`stage-step6` producer link), Ship Step 0/Step 6 (`ship-closure` producer link + Regimes A/B/C). | U2, U3 |
| **U4b: Skill & Instruction Templates + Mirrors** | `none` (`S` / `low`, 4 files) | `templates/skills/pr-lifecycle/SKILL.md.tmpl`, `.github/skills/pr-lifecycle/SKILL.md`, `templates/instructions/backlogit.instructions.md.tmpl`, `.github/instructions/backlogit.instructions.md` | Atomic template+mirror update: `pr-lifecycle` Steps 5b/6 (Ship-only; hand back to caller after `plan/*`/`chore/stage-*` merge) and `backlogit.instructions.md` (`gsd_checkpoint_link_v1` contract, preserving local CLI-only override). | U2, U3 |
| **U5: State-Machine, Race, & Anchor Parity Tests** | `harness-architect` (`M` / `medium`, 5 files) | `internal/harnesssurfaces/ship_harness_activation_test.go`, `tests/fixtures/ship_activation/expected_anchors.json`, `internal/shipmentclose/ship_recovery_state_machine_test.go`, `tests/fixtures/ship_activation/recovery_traces.json`, `internal/verifyworkspace/contracts_test.go` | Update anchor expectations, recovery state-machine traces, and schema contract parity tests for `1.4.0` and Regimes A/B/C. | U2, U4a, U4b |

## 7. Requirement Traceability, Failure-First Test Matrix, & Closure Criteria

### Requirement Traceability
* **R1 (Immutable Schema Evolution)**: `1.3.0.schema.json` untouched; `1.4.0.schema.json` + root pointer + fail-closed migration -> `U1a`, `U5` (`T12`).
* **R2 (Role Separation & Official Producer/Resolver)**: Stage never runs `pr-lifecycle`; Orchestrator routes `chore/stage-*` merge evidence to `stage`; `gsd checkpoint create` writes `context.gsd_checkpoint_link_v1`; official `backlogit checkpoint resolve` only -> `U1b`, `U2`, `U4a`, `U4b` (`T7`, `T8`).
* **R3 (Exact Merge-OID Ancestry & Head/Supersession Proof)**: `feat/*`/`chore/stage-*`/`chore/*`/`plan/*`/`post-merge/*` vocabulary, explicit `(operation_kind, phase_completion_condition)`, `mergeCommit.oid` ancestry, exact `reviewed_head` or verified `supersedes_checkpoint` chain -> `U1b`, `U2` (`T1`, `T3`, `T4`, `T10`).
* **R4 (Strict Regime C Liveness vs. Scope Authority)**: Policy bool != grant; stale dark mode != grant; naming scope across independent V1 sessions without lease/same-parent proof halts for confirmation -> `U2`, `U4a`, `U5` (`T11`).
* **R5 (Non-CAS Lock + Digest + Torn-Intent Recovery)**: `.gsd/runtime/checkpoint-finalize.lock`, `D_pre == D_post` re-read, `intent.json`/`completed.json` -> `U2` (`T2`, `T8`, `T9`).
* **R6 (Safe Carry-Forward Stash Restore & Retention on Conflict)**: `sync-default-branch` drops stash only after byte-exact working+index SHA-256/mode verification and applicable approval -> `U3` (`T13`).

### Failure-First Verification & State-Machine Test Matrix
1. **T1 (Post-merge crash & startup auto-reconcile)**: Active `plan-publication-pr-review-blocked` checkpoint + verified merged PR (`mergeCommit.oid` on `origin/main`, `reviewed_head == headRefOid`) -> auto-resolved by owning role (`exit 0`), zero prompt.
2. **T2 (Idempotent duplicate finalize)**: Running `finalize-merged` when `status == "resolved"` and `completed.json` is valid exits `0` (`ALREADY_RESOLVED_NOOP`).
3. **T3 (Mismatched head / unmerged PR / missing `mergeCommit.oid` ancestry)**: Refuses auto-finalize (`MERGE_PROOF_MISMATCH`) and leaves checkpoint `active`.
4. **T4 (Phase not completed by merge)**: Merged `plan/*` PR with active `build` checkpoint, or merged `feat/*` PR with active `post-merge-closure` checkpoint -> stays `active` (`PHASE_NOT_COMPLETED_BY_MERGE`).
5. **T5 (Malformed or unknown `schema_version: 2`)**: Fails closed (`CHECKPOINT_RECORD_MALFORMED`, `exit 3`) before any finalize or resume.
6. **T6 (Mixed active set)**: Auto-finalizes ONLY the proved completed-phase record; leaves remaining active records untouched for operator selection/confirmation.
7. **T7 (Cross-role exclusion, P-001/P-010)**: `stage` caller never resolves `ship` checkpoint (`ROLE_OR_STATUS_MISMATCH`); Orchestrator never resolves `stage` checkpoint directly.
8. **T8 (Concurrent checkpoint mutation during proof evaluation)**: Fault-injection test mutates `<filename>` between `D_pre` read and pre-resolve `D_post` re-read -> aborts fail-closed (`CHECKPOINT_CONCURRENT_MODIFICATION`) with zero `backlogit checkpoint resolve` call.
9. **T9 (Crash after `resolve` before `completed.json` / evidence)**: Simulated crash leaves `status: "resolved"` + `intent.json` without `completed.json` -> next run detects torn state, re-verifies merge proof before completing receipt + `backlogit sync`, or halts (`TORN_FINALIZE_INTENT_UNVERIFIED`) if proof fails.
10. **T10 (Older ancestor `publication_head` without supersession chain)**: Checkpoint recording an earlier commit on the PR branch without a verified `supersedes_checkpoint` chain to `headRefOid` is rejected (`ANCESTOR_HEAD_UNLINKED`).
11. **T11 (Independent V1 session with named scope, config `true`, and `DARK_MODE_ACTIVE` but no lease/same-parent proof)**: Refuses silent auto-resume (`LIVENESS_PROOF_MISSING`) and halts for explicit operator confirmation.
12. **T12 (Schema `1.3.0` byte-exact & fail-closed config validation)**: `schemas/harness-config/1.3.0.schema.json` SHA-256 unchanged; unknown `checkpoint_automation` key or unknown `schema_version` fails closed.
13. **T13 (Carry-forward stash conflict retains stash OID)**: `sync-default-branch` with conflicting target file retains `<stash_oid>` in `refs/stash`, never runs `git stash drop`, and halts (`CARRY_FORWARD_STASH_RESTORE_CONFLICT`).

### Runtime Verification & Closure Criteria (P-006 Hardened)
* **Protected Invariants**: (1) `schemas/harness-config/1.3.0.schema.json` and `.gsd/worktree-baseline.json` (`4EA50EBA...`) remain untouched; (2) no checkpoint file is mutated outside official `backlogit checkpoint create`/`resolve`; (3) no auto-finalize without verified `mergeCommit.oid` ancestry + exact `reviewed_head` (or verified supersession chain) + `IsMergeCompletedPhase`; (4) no Regime C auto-resume across independent sessions without verified exclusive lease/termination or same-parent completed-child proof; (5) no `git stash drop` without byte-exact working+index SHA-256 and mode verification.
* **Closure Gate for Future Shipment (`2C069ED0`)**: `go test ./internal/schemacontracts/... ./internal/checkpoint/... ./internal/gitops/... ./internal/harnesssurfaces/... ./internal/shipmentclose/... ./internal/verifyworkspace/...` and `gsd verify-workspace` pass with zero drift.

