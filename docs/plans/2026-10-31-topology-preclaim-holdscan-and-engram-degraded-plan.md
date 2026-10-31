---
title: "Full Pipeline-Topology Pre-Claim Evaluation, Non-Truncating Hold Scan, ENGRAM_DEGRADED Prune-on-Restore Alignment, and PollCascadeClose Post-Liveness Re-Read Plan"
description: "Emit predecessor_provenance and full 8-check array in runGatePipelineTopology (3C339DBD, 36FD5842 item 1); re-read outcome.json, exit.json, and post_close evidence after IsProcessAlive returns false in PollCascadeClose (7B41454B); and align _ship, _orchestrator, _stage, and backlogit instructions/templates for non-truncating hold scan and ENGRAM_DEGRADED prune-on-restore (36FD5842 items 2 & 3)"
doc_type: guide
source: docs/plans/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan.md
date: 2026-10-31
plan_id: "topology-preclaim-holdscan-and-engram-degraded"
artifact_version: 1
revision: 4
plan_revision: 4
plan_review_cycles: 4
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "225-F"
shipment_id: "232-S"
deliberation_path: "docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md covering stash entries 36FD5842, 3C339DBD, and 7B41454B"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-01.md"
  - "updated to revision 2 remediating all 6 PR #68 Copilot review findings (detect_before_consistency, missing/ambiguous predecessor fail-closed in shipment_readiness, post_claim/lifecycle active_shipment_invariant with CLAIM_NOT_OBSERVED exit 3, fail-closed worktree_topology with stage-worktree-marker.yaml validation, and full stash+queue hold scan coverage across pre_claim/post_claim/lifecycle and 1a-hold)"
  - "review attempt 2: PASS (plan revision 2) -> docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-02.md"
  - "updated to revision 3 remediating all 4 Round-2 PR #68 Copilot review findings (pre_claim target shipment live queue/ status==queued validation in shipment_readiness, preserving post_claim CLAIM_NOT_OBSERVED exit 3 after --force override of forceable blockers, making meta.json unavailable during post-liveness LoadJournal re-read in the evidence_record fallback subtest, and scoping stash.jsonl/queue/*.md hold scan paths to backlogit while preserving backlog-md no-stash exemption and full configured item-source scans)"
  - "review attempt 3: PASS (plan revision 3) -> docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-03.md"
  - "updated to revision 4 remediating PR #68 Round-3 Copilot review finding (preserving recorded postcondition_verdict and deriving exit code via closeExitFromEvidence in the post-liveness evidence_record fallback, with both passing and failing post_close evidence test cases)"
  - "review attempt 4: PASS (plan revision 4) -\u003e docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-04.md"
review_manifest: docs/reviews/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review.md
---

# Implementation Plan: Full Pipeline-Topology Pre-Claim Evaluation, Non-Truncating Hold Scan, ENGRAM_DEGRADED Prune-on-Restore Alignment, and PollCascadeClose Post-Liveness Re-Read (`232-S` / `225-F`)

## Problem Frame

Three stash entries (`36FD5842`, `3C339DBD`, and `7B41454B`) were deliberated in `docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md` to eliminate false halts and race conditions observed during `230-S` (`223-F`) intake/closure and `231-S` (`224-F`) crash recovery:

1. **Issue 2 (`3C339DBD` `medium` / `feature` + `36FD5842` item 1 `high` / `feature`) — Missing `predecessor_provenance` and incomplete `checks` in `runGatePipelineTopology` (`internal/cli/cli.go`, `internal/gates/topology.go`)**:
   - `_ship.agent.md` Step 0.5 items 1a, 3, and 5 and `_orchestrator.agent.md` Step 0 item 2b / Step 2 item 1 require `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` to emit top-level `"predecessor_provenance"` as one of `"explicit"`, `"declared_root"`, `"genesis"`, or `"unsequenced"` and to evaluate the complete 8-check array: `branch_ownership`, `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, and `worktree_cleanliness`.
   - `runGatePipelineTopology` in `internal/cli/cli.go` currently omits top-level `"predecessor_provenance"`, omits `branch_ownership`, `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, and `worktree_topology` from the `checks` array, and evaluates `hold_eligibility` only in `pre_claim` (omitting `post_claim` and `lifecycle`).

2. **`7B41454B` (`medium` / `bug`) — `PollCascadeClose` transient exit `7` race when supervisor finishes between journal load and `IsProcessAlive` (`internal/shipmentclose/workflow.go`)**:
   - In `PollCascadeClose`, the supervised-wrapper loop loads the journal (`LoadJournal(jDir)`) and evidence record (`loadEvidenceRecordMap(evPath)`) at the top of the iteration, sees `j.State == "running"`, and then calls `IsProcessAlive(j.WrapperPID)`.
   - When the detached supervisor finishes in the microsecond window between `LoadJournal(jDir)` and `IsProcessAlive(j.WrapperPID)` (writing `exit.json`, `outcome.json`, and `post_close` evidence before exiting), `IsProcessAlive` returns `false` and `PollCascadeClose` immediately returns a false exit `7` (`"supervised wrapper process is no longer alive; recovery available"`) instead of re-reading `outcome.json`, `exit.json`, and `post_close` evidence after `IsProcessAlive` returns `false`.

3. **Issue 3 (`36FD5842` item 2) & Issue 4 (`36FD5842` item 3) — Non-truncating hold scan and `ENGRAM_DEGRADED` Prune-on-Restore alignment (`templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, `templates/instructions/backlogit.instructions.md.tmpl`, `.github/instructions/backlogit.instructions.md`, `.gsd/harness-manifest.yaml`)**:
   - Step `1a-hold` in `_ship.agent.md(.tmpl)` and Step `2a-hold` in `_orchestrator.agent.md(.tmpl)` must establish `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim|lifecycle --json`'s Go-native `hold_eligibility` check (which reads `.backlogit/stash.jsonl` and `.backlogit/queue/*.md` in full on disk for the `backlogit` adapter without any 20 KB MCP tool-output truncation and fails closed with `STASH_HOLD_SCAN_UNAVAILABLE`) or targeted `backlogit_query_sql` / native file scans as the canonical untruncated hold scan for `backlogit`, preserve the explicit no-stash exemption and full configured item-source scan for adapters without a stash (`backlog-md`), and explicitly forbid calling unfiltered `backlogit_fetch_stash` when `.backlogit/stash.jsonl` exceeds the 20 KB MCP preview threshold.
   - `Checkpoint-Recovery / Prune-on-Restore Protocol` item 4 in `backlogit.instructions.md(.tmpl)` and `OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` item 3 in `_ship.agent.md(.tmpl)` and `_stage.agent.md(.tmpl)` must specify that when `agent-engram` is already in `ENGRAM_DEGRADED` mode at session start (Step 0.1b / 0.1c — the daemon failed to reach Ready or no Engram MCP surface is bound in the session, so there is no bound Engram session state to prune), Prune-on-Restore logs `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` and proceeds with bounded `state_dump` summarization instead of failing closed (while still failing closed to operator handoff if a previously bound `ENGRAM_OK` daemon becomes unreachable mid-session at restore).

## Requirements & Traceability Matrix

| Requirement ID | Source Stash | Description | Target Unit(s) |
|---|---|---|---|
| **R1** | `3C339DBD`, `36FD5842` (item 1) | Compute `predecessor_provenance` (`"explicit"`, `"declared_root"`, `"genesis"`, `"unsequenced"`), validate target shipment live `queue/` existence/uniqueness/`status == "queued"` in `pre_claim`, evaluate `branch_ownership`, `active_shipment_invariant` (preserving `post_claim` `CLAIM_NOT_OBSERVED` exit 3 across `--force` overrides), `detect_before_consistency`, `shipment_readiness`, `worktree_topology`, `worktree_cleanliness`, `hold_eligibility` (across `pre_claim`, `post_claim`, and `lifecycle`), and `backlog_state`, and emit top-level `"predecessor_provenance"` and full 8-check array in `runGatePipelineTopology` | Unit 1 (`225.001-T`) |
| **R2** | `7B41454B` | Re-read `meta.json` (`LoadJournal(jDir)`) and `post_close` evidence (`loadEvidenceRecordMap(evPath)`) after `IsProcessAlive(j.WrapperPID)` returns `false` in `PollCascadeClose` before returning exit `7` (`recovery_available`), preserving the recorded `postcondition_verdict` and deriving the exit code via `closeExitFromEvidence` in the `evidence_record` fallback, with deterministic unit tests covering `journal_outcome` and both passing and failing `evidence_record` fallback cases | Unit 2 (`225.002-T`) |
| **R3** | `36FD5842` (items 2 & 3) | Align `_ship.agent.md(.tmpl)` and `_orchestrator.agent.md(.tmpl)` Step `1a-hold`/`2a-hold` so `backlogit` intake and task-boundary hold scans cover both `stash.jsonl` and `queue/*.md` with full hold propagation matching `EvaluateWorkspaceHolds` without 20 KB MCP preview truncation while preserving the no-stash exemption and full configured item-source scan for adapters without a stash (`backlog-md`), align `backlogit.instructions.md(.tmpl)`, `_ship.agent.md(.tmpl)`, and `_stage.agent.md(.tmpl)` for `ENGRAM_DEGRADED` prune-on-restore, and refresh `.gsd/harness-manifest.yaml` checksums | Unit 3 (`225.003-T`) |

## Implementation Units

### Unit 1 (`225.001-T`): Emit `predecessor_provenance` and Full 8-Check Array (`branch_ownership`, `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, `worktree_cleanliness`) in `runGatePipelineTopology`

* **Source Stash IDs**: `3C339DBD` (`medium` / `feature`), `36FD5842` (`high` / `feature`, item 1)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files / Target Files**:
  * `internal/gates/topology.go`
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
  * `internal/cli/topology_branch_test.go`
  * `internal/gates/gates_test.go`
* **Changes Required**:
  1. **`internal/gates/topology.go`**:
     - Define token constants:
       * `TokenPreclaimActiveShipmentPresent = "PRECLAIM_ACTIVE_SHIPMENT_PRESENT"`
       * `TokenActiveShipmentInvariantViolated = "ACTIVE_SHIPMENT_INVARIANT_VIOLATED"`
       * `TokenMultipleActiveShipments = "MULTIPLE_ACTIVE_SHIPMENTS"`
       * `TokenClaimNotObserved = "CLAIM_NOT_OBSERVED"`
       * `TokenShipmentStateInconsistent = "SHIPMENT_STATE_INCONSISTENT"`
       * `TokenShipmentNotClaimable = "SHIPMENT_NOT_CLAIMABLE"`
       * `TokenShipmentReadinessUnavailable = "SHIPMENT_READINESS_UNAVAILABLE"`
       * `TokenPredecessorNotShipped = "PREDECESSOR_NOT_SHIPPED"`
       * `TokenUnsequencedShipment = "UNSEQUENCED_SHIPMENT"`
       * `TokenWorktreeTopologyBlocked = "WORKTREE_TOPOLOGY_BLOCKED"`
       * `TokenWorktreeTopologyUnavailable = "WORKTREE_TOPOLOGY_UNAVAILABLE"`
     - Implement `EvaluateShipmentSequencingAndReadiness(workspace, shipmentID, phase string) (provenance string, check TopologyCheck)`:
       * Scan `DiscoverBacklogDirs(workspace)` (`queue/` and `archive/`) for shipment records (`artifact_type: shipment` or filename matching `-[Ss]\.md$`), tracking live `queue/` matches, `archive/` matches, and any unreadable/malformed target files for `shipmentID`.
       * Locate the target `shipmentID` record's frontmatter `fm`.
       * Determine `provenance`:
         - If `fm != nil` and `len(shipmentDependencyIDs(fm)) > 0`: `provenance = "explicit"`.
         - Else if `fm != nil` and `shipmentHasLabel(fm, "dag-root")`: `provenance = "declared_root"`.
         - Else if `fm != nil` and `totalShipmentRecords == 1` (the target `shipmentID` is a valid shipment record and is the sole shipment record across `queue/` and `archive/`): `provenance = "genesis"`.
         - Else: `provenance = "unsequenced"`.
       * In `phase == "pre_claim"`:
         - **Target-record validation first (fail-closed before predecessor provenance or readiness can pass)**:
           * Verify that the target `shipmentID` exists as a **unique, schema-valid live record in `<backlog_root>/queue/<shipment_id>.md` (not duplicated in `archive/` or across backlog directories) with exact `artifact_type == "shipment"` and `status == "queued"`**.
           * If the target record is missing from `queue/` (including when it exists only in `archive/`), is malformed/unreadable, is duplicated across `queue/` and `archive/` (or across multiple backlog directories), does not have `artifact_type == "shipment"`, or has any `status` other than `"queued"` (such as `"abandoned"`, `"shipped"`, `"active"`, or legacy `"blocked"`), fail closed immediately with `TopologyCheck{Name: "shipment_readiness", Status: "blocked", Token: TokenShipmentNotClaimable` (or `TokenShipmentReadinessUnavailable` when unreadable/malformed), `Message: ..., Details: map[string]any{"predecessor_provenance": provenance, ...}}` **before** evaluating predecessor provenance or readiness (so a sole `"abandoned"` or `"shipped"` shipment — which would otherwise receive `"genesis"` provenance, have zero active shipments, and skip the queued-only consistency check — or a missing/malformed/duplicate target record can never pass `pre_claim`).
         - For **every** predecessor ID `dep` in `shipmentDependencyIDs(fm)` (`dependencies` / `blocks`), require a readable, unambiguous record across `queue/` and `archive/` proving the predecessor reached a terminal shipped/completed state:
           * If `dep` is missing from **both** `queue/` and `archive/`, is unreadable/malformed, or exists in **both** `queue/` and `archive/` (or has duplicate records across backlog directories — ambiguous state), return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "blocked", Token: TokenPredecessorNotShipped, Message: fmt.Sprintf("shipment %s blocked: predecessor %s has no unambiguous terminal record", shipmentID, dep), Details: map[string]any{"predecessor_provenance": provenance, "unshipped_predecessor": dep}}` (fail-closed, never falling through to `"pass"`).
           * For a shipment predecessor (`dep` matching `-[Ss]$` or `artifact_type == "shipment"`): the record must exist in `archive/` with (`status == "archived"` and `archived_status == "shipped"`) or `status == "shipped"`; if it is in `queue/` (status not `"shipped"`) or in `archive/` with neither `status: "shipped"` nor `archived_status: "shipped"`, return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "blocked", Token: TokenPredecessorNotShipped, Message: fmt.Sprintf("shipment %s blocked: predecessor %s has not shipped", shipmentID, dep), Details: map[string]any{"predecessor_provenance": provenance, "unshipped_predecessor": dep}}`.
           * For a task predecessor (`dep` matching `-[Tt]$` or `artifact_type == "task"`): the record must have `status == "done"` in `queue/` or exist in `archive/` with `status == "done"` or `archived_status == "done"`; otherwise return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "blocked", Token: TokenPredecessorNotShipped, Message: fmt.Sprintf("shipment %s blocked: predecessor task %s is not done", shipmentID, dep), Details: map[string]any{"predecessor_provenance": provenance, "unshipped_predecessor": dep}}`.
         - If `provenance == "unsequenced"`, return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "blocked", Token: TokenUnsequencedShipment, Message: fmt.Sprintf("shipment %s has no explicit blocks predecessor and no dag-root label in a multi-shipment workspace", shipmentID), Details: map[string]any{"predecessor_provenance": provenance}}`.
       * Otherwise return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "pass", Message: fmt.Sprintf("shipment %s readiness verified (predecessor_provenance=%s)", shipmentID, provenance), Details: map[string]any{"predecessor_provenance": provenance}}`.
     - Implement `EvaluateActiveShipmentInvariant(workspace, shipmentID, phase string) TopologyCheck`:
       * Scan `queue/` directories in `DiscoverBacklogDirs(workspace)` for regular `.md` files with `artifact_type: shipment`, recording active shipments (`status == "active"`) and the target `shipmentID`'s status.
       * In `phase == "pre_claim"`: require zero `active` shipments (`Status: "blocked"`, `Token: TokenPreclaimActiveShipmentPresent` if `>= 1` active shipment exists in `queue/`). (Update `topoFixture` / `runTopo` in `internal/cli/topology_branch_test.go` so `pre_claim` fixtures use `status: queued` on `9-S.md` while `post_claim`/`lifecycle` fixtures use `status: active`.)
       * In `phase == "post_claim"` and `phase == "lifecycle"`: require the target `shipmentID` to be `active` AND the **sole** `active` shipment across the workspace (`Status: "pass"`).
         - If `phase == "post_claim"` and the target `shipmentID` is still `queued` with zero `active` shipments across the workspace, return `TopologyCheck{Name: "active_shipment_invariant", Status: "retry_required", Token: TokenClaimNotObserved, Message: fmt.Sprintf("shipment %s is still queued with zero active shipments; claim not yet observed", shipmentID)}`.
         - If more than one shipment is `active` in `queue/`, return `TopologyCheck{Name: "active_shipment_invariant", Status: "blocked", Token: TokenMultipleActiveShipments, Message: "multiple active shipments present in queue"}`.
         - If a different shipment (`id != shipmentID`) is the sole `active` shipment, or zero shipments are `active` (in `lifecycle`, or in `post_claim` when target is not `queued`), return `TopologyCheck{Name: "active_shipment_invariant", Status: "blocked", Token: TokenActiveShipmentInvariantViolated, Message: fmt.Sprintf("target shipment %s is not the sole active shipment", shipmentID)}`.
       * In `phase == "ambient"`: if more than one shipment in `queue/` has `status: active`, return `Status: "blocked"`, `Token: TokenMultipleActiveShipments`; if 1 active shipment exists and `shipmentID != ""` and `activeID != shipmentID`, return `Status: "blocked"`, `Token: TokenActiveShipmentInvariantViolated`; otherwise return `Status: "pass"`.
     - Implement `EvaluateDetectBeforeConsistency(workspace, shipmentID, phase string) TopologyCheck`:
       * When `phase == "pre_claim"` and the target `shipmentID` record in `queue/` has `status == "queued"`, inspect its manifest (`custom_fields.items`), filter to task artifacts (IDs ending in `-T`, excluding non-task entries such as `-F`), and read each task's status across `queue/` and `archive/`.
       * If any manifest task (`*-T`) has `status == "active"` or `status == "done"` in `queue/`, or exists in `archive/` with `status == "done"` or `archived_status == "done"`, return `TopologyCheck{Name: "detect_before_consistency", Status: "blocked", Token: TokenShipmentStateInconsistent, Message: fmt.Sprintf("shipment %s is queued but manifest task %s is already %s", shipmentID, taskID, taskStatus)}`.
       * Otherwise return `TopologyCheck{Name: "detect_before_consistency", Status: "pass", Message: "shipment manifest task states consistent with shipment status"}`.
     - Implement `EvaluateWorktreeTopology(workspace string) TopologyCheck`:
       * Run `git worktree list --porcelain` in `workspace` via `ops.ExecFixedArgv` with `SanitizedGitEnv()` (or an optional injected `WorktreeTopologyReader` for hermetic non-git unit tests).
       * If `git worktree list --porcelain` fails or returns unparseable/empty output, fail closed with `TopologyCheck{Name: "worktree_topology", Status: "blocked", Token: TokenWorktreeTopologyUnavailable, Message: "git worktree list failed or returned unparseable output"}` — never returning `"pass"` when worktree topology is unknown!
       * If only the single primary workspace worktree block is present, return `TopologyCheck{Name: "worktree_topology", Status: "pass", Message: "single worktree active"}`.
       * For any extra worktree beyond the primary workspace worktree, validate `.gsd/stage-worktree-marker.yaml` inside that worktree via `ValidateStageWorktreeMarker` (must be a regular file with no symlink/reparse point, valid YAML with `owner: "stage"`, `purpose` in `"spike"` or `"research"`, a valid non-expired `expires_at` UTC ISO-8601 `Z` timestamp, and no implementation mutations in that worktree). If any extra worktree lacks a valid, non-expired Stage marker or contains implementation work, return `TopologyCheck{Name: "worktree_topology", Status: "blocked", Token: TokenWorktreeTopologyBlocked, Message: "prohibited or ambiguous parallel worktree detected"}` — never admitting an extra worktree based on `spike/` or `research/` branch or path naming alone.
  2. **`internal/cli/cli.go` (`runGatePipelineTopology`)**:
     - Always append `branch_ownership` to `checks` (`status: "pass"` when `br.Status == "pass"`, `status: "blocked"` with `"token": br.Token` and `"message": br.Message` when `br.Status == "block"`).
     - Evaluate and append `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness` (recording `predecessor_provenance`), and `worktree_topology` to `checks` (and to `blocking` when `Status == "blocked"`).
     - Track `claimNotObserved` (`asi.Status == "retry_required"`, `Token: TokenClaimNotObserved`, `exit_code: 3` in `post_claim` when the target shipment is still `queued` with zero active shipments) independently of `len(blocking) == 0`:
       * If `len(blocking) > 0` without `--force` (or when `--force` cannot override `STASH_HOLD_SCAN_UNAVAILABLE` or `AppendForceAudit` fails), the hard block (`status: "block"`, `exit_code: 1`, `token: primary.token`) wins.
       * If `len(blocking) == 0` **OR** after `--force` successfully overrides all forceable `blocking` checks (recording `force_audit_log`), if `claimNotObserved` is true, preserve `claimNotObserved` so the gate returns top-level `status: "retry_required"`, `token: "CLAIM_NOT_OBSERVED"`, `exit_code: 3`, and `message: asi.Message` (with `force_audit_log` preserved when `--force` overrode forceable blockers) — never returning `status: "pass"` / `exit_code: 0`, because `--force` cannot fabricate an unobserved claim!
     - Evaluate `hold_eligibility` (`gates.EvaluateWorkspaceHolds(workspace)`) across `pre_claim`, `post_claim`, AND `lifecycle` phases (not only `pre_claim`), preserving `STASH_HOLD_SCAN_UNAVAILABLE` as strictly unoverridable by `--force`.
     - Preserve the exact existing evaluation and precedence of `backlog_state` (`EvaluatePredecessorClosureComplete`) and `worktree_cleanliness` (`branch_ownership` blocks first when present, and `STASH_HOLD_SCAN_UNAVAILABLE` remains unoverridable by `--force`).
     - Emit `"predecessor_provenance"` at the top level of `payload` (the string `"explicit" | "declared_root" | "genesis" | "unsequenced"` when `shipment != ""`, or `nil` when `shipment == ""`).
  3. **`internal/cli/cli_test.go`, `internal/cli/topology_branch_test.go` & `internal/gates/gates_test.go`**:
     - Update `topoFixture` / `runTopo` and `TestGatePipelineTopologyPreClaimBlocksOnShipmentHold` in `internal/cli/topology_branch_test.go` so `pre_claim` uses a `queued` target shipment (`9-S`), `post_claim`/`lifecycle` use an `active` target shipment (`9-S`), and `post_claim`/`lifecycle` also enforce `hold_eligibility` (`SHIPMENT_ON_HOLD`).
     - Add unit tests verifying:
       * `predecessor_provenance` top-level JSON emission across all 4 values (`"explicit"`, `"declared_root"`, `"genesis"`, `"unsequenced"`);
       * Full 8-check array presence (`branch_ownership`, `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, `worktree_cleanliness`) on `pre_claim`;
       * `detect_before_consistency`: clean queued shipment (`status: "pass"`) and queued shipment with an `active` or `done` manifest task (`status: "blocked"`, `token: "SHIPMENT_STATE_INCONSISTENT"`);
       * `shipment_readiness` target-state and predecessor validation in `pre_claim`:
         - target-state regression test cases: missing target shipment record (`SHIPMENT_NOT_CLAIMABLE`), malformed/unreadable target shipment record (`SHIPMENT_READINESS_UNAVAILABLE`), duplicate target shipment across `queue/` and `archive/` (`SHIPMENT_NOT_CLAIMABLE`), and sole `abandoned` or `shipped` target shipment in `pre_claim` (`SHIPMENT_NOT_CLAIMABLE`, verifying it does not pass via `"genesis"` provenance);
         - predecessor regression test cases: `PREDECESSOR_NOT_SHIPPED` when a `blocks` predecessor shipment is still `queued` in `queue/`, and `PREDECESSOR_NOT_SHIPPED` when a `blocks` predecessor ID is missing from both `queue/` and `archive/` (or duplicated across `queue/` and `archive/`);
       * `active_shipment_invariant`: `PRECLAIM_ACTIVE_SHIPMENT_PRESENT` in `pre_claim` when any shipment is `active`, `CLAIM_NOT_OBSERVED` (`status: "retry_required"`, `exit_code: 3`) in `post_claim` when the target shipment is still `queued` with zero active shipments, `CLAIM_NOT_OBSERVED` (`status: "retry_required"`, `exit_code: 3`) preserved when combined with a forceable blocker (e.g. `branch_ownership`) and `--force` (verifying `force_audit_log` is recorded while `exit_code` remains `3` and `token` is `"CLAIM_NOT_OBSERVED"`), and `ACTIVE_SHIPMENT_INVARIANT_VIOLATED` / `MULTIPLE_ACTIVE_SHIPMENTS` (`exit_code: 1`) in `post_claim`/`lifecycle` when a different shipment is `active` or multiple shipments are `active`;
       * `worktree_topology`: fails closed (`WORKTREE_TOPOLOGY_UNAVAILABLE` / `WORKTREE_TOPOLOGY_BLOCKED`) when `git worktree list` fails or is run outside a git repo, blocks extra worktrees on `spike/` branches that lack a valid `.gsd/stage-worktree-marker.yaml`, and passes an extra worktree only when a valid non-expired Stage `.gsd/stage-worktree-marker.yaml` is present;
       * All existing `internal/cli/` and `internal/gates/` tests continue to pass without regression.
* **Verification**:
  * `go test -v ./internal/cli -run "TestGatePipelineTopology|TestGatePreClaim"`
  * `go test -v ./internal/gates -run "TestEvaluateShipmentSequencing|TestEvaluateActiveShipment|TestEvaluateDetectBefore|TestEvaluateWorktreeTopology"`

### Unit 2 (`225.002-T`): Re-Read `outcome.json`, `exit.json`, and `post_close` Evidence After `IsProcessAlive` in `PollCascadeClose`

* **Source Stash IDs**: `7B41454B` (`medium` / `bug`)
* **Size / Complexity**: `M` / `low` (~1.0 hour)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files / Target Files**:
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/workflow_test.go`
* **Changes Required**:
  1. **`internal/shipmentclose/workflow.go` (`PollCascadeClose`)**:
     - Introduce an injectable liveness probe seam ` pollIsProcessAliveFunc = IsProcessAlive` (or use a helper in `PollCascadeClose`) so deterministic tests can simulate the supervisor completing between the top-of-loop `LoadJournal(jDir)` and `IsProcessAlive(j.WrapperPID)`.
     - When `wrapperAlive` is `false` (after `pollIsProcessAliveFunc(j.WrapperPID)` returns `false`):
       * Re-load the journal (`j2, err2 := LoadJournal(jDir)`, which reads `meta.json` in `jDir` per `internal/shipmentclose/journal_persist.go:272–302`) and re-read the evidence record (`rec2 := loadEvidenceRecordMap(evPath)`).
       * If `err2 == nil`:
         - Update `j = j2`, `rec = rec2`, `phaseWritten = resolvePollPhaseWritten(j, rec)`, `classifier = observedField(j.ClassifierVerdict, rec, "classifier_verdict")`, `engine = observedField(j.EngineVerdict, rec, "engine_verdict")`, and `selected = observedField(j.SelectedClosePath, rec, "selected_close_path")`.
         - Re-check `if j.State == OutcomeNeverStarted || j.Outcome == OutcomeNeverStarted` and `if TerminalJournalStates[j.State] && j.ExitCode != nil`: if either holds, return that terminal `CascadeCloseOutcome` (`OutcomeSource: "journal_outcome"`, `RecoveryAvailable: false` on terminal completion) immediately instead of falling through to exit `7`!
       * If `err2 != nil` and `rec2["phase"] == "post_close"` (when `LoadJournal(jDir)` failed during the post-liveness re-read because `meta.json` became unreadable/missing while a finalized `post_close` evidence record was written at `evPath`): match the existing `evidence_record` fallback at `internal/shipmentclose/workflow.go:975–991` by preserving the recorded `postcondition_verdict` (`verdict := postCloseVerdict(rec2)`), `classifier_verdict` (`recordString(rec2, "classifier_verdict")`), `engine_verdict` (`recordString(rec2, "engine_verdict")`), `selected_close_path` (`recordString(rec2, "selected_close_path")`), and failure details, and deriving `ExitCode` via `ec, _ := closeExitFromEvidence(rec2, derefString(verdict))` with `OutcomeSource: strPtr("evidence_record")` and `RecoveryAvailable: boolPtr(false)` — **never** forcing `PostconditionVerdict: "pass"` or `ExitOK (0)` when the finalized `post_close` record reports a failed postcondition (`ExitPostconditionFailed = 5`), child failure (`ExitInvocationIndeterminate = 6`), or timeout (`ExitInvocationIndeterminate = 6`).
       * Only when the re-read journal and evidence record are STILL non-terminal after `IsProcessAlive` returned `false` does `PollCascadeClose` return `ExitLocked (7)` (`"supervised wrapper process is no longer alive; recovery available"`).
  2. **`internal/shipmentclose/workflow_test.go`**:
     - Add deterministic unit test `TestPollCascadeCloseReReadsJournalAndEvidenceAfterWrapperExitsMidPoll`:
       * Writes a running journal (`meta.json` with `State: "running"`, `WrapperPID: 424242`) and `invoking` evidence before `PollCascadeClose` starts.
       * **Subtest 1 (`journal_outcome`)**: overrides `pollIsProcessAliveFunc` so that when `PollCascadeClose` probes `WrapperPID`, the hook writes the completed terminal journal (`meta.json` with `State: "complete"`, `Outcome: "complete"`, `ExitCode: 0`, `PhaseWritten: "post_close"`, `PostconditionVerdict: "pass"`) and `post_close` evidence record, then returns `false` (simulating the exact `230-S` race where the wrapper wrote its terminal journal and exited right before `IsProcessAlive`). Asserts `PollCascadeClose` returns `ExitCode == ExitOK (0)`, `OutcomeSource == "journal_outcome"`, `PostconditionVerdict == "pass"`, and `RecoveryAvailable == false` (never a transient exit `7`).
       * **Subtest 2 (`evidence_record` fallback — passing and failing `post_close` records)**: overrides `pollIsProcessAliveFunc` so that after the initial `LoadJournal(jDir)` succeeds at the top of the poll iteration, the hook makes `meta.json` unavailable in `jDir` (removes or corrupts `filepath.Join(jDir, "meta.json")` so `LoadJournal(jDir)` fails during the post-liveness re-read, since `LoadJournal` reads `meta.json`) while writing a finalized `post_close` evidence record at `evPath`, then returns `false`. Verifies **both**:
         - a **passing** `post_close` evidence record (`invocation: {"exit_code": 0, "timed_out": false}`, `post_close: {"postcondition_verdict": "pass"}`), asserting `ExitCode == ExitOK (0)`, `OutcomeSource == "evidence_record"`, `PostconditionVerdict == "pass"`, and `RecoveryAvailable == false`; and
         - a **failing** `post_close` evidence record (e.g., `invocation: {"exit_code": 0, "timed_out": false}`, `post_close: {"postcondition_verdict": "fail"}` -> `ExitCode == ExitPostconditionFailed (5)` derived via `closeExitFromEvidence`, preserving the recorded non-pass `PostconditionVerdict == "fail"`, `OutcomeSource == "evidence_record"`, and `RecoveryAvailable == false`, as well as non-zero child exit / timeout -> `ExitInvocationIndeterminate (6)` with preserved non-pass `PostconditionVerdict`).
* **Verification**:
  * `go test -v ./internal/shipmentclose -run "TestPollCascadeClose"`

### Unit 3 (`225.003-T`): Align `_ship.agent.md(.tmpl)`, `_orchestrator.agent.md(.tmpl)`, `_stage.agent.md(.tmpl)`, and `backlogit.instructions.md(.tmpl)` for Non-Truncating Hold Scan and `ENGRAM_DEGRADED` Prune-on-Restore, and Refresh `.gsd/harness-manifest.yaml` Checksums

* **Source Stash IDs**: `36FD5842` (`high` / `feature`, items 2 & 3)
* **Size / Complexity**: `M` / `low` (~1.0 hour)
* **Harness Surface**: `harness-surface:none`
* **Dependencies**: `225.001-T`, `225.002-T` (`blocks`)
* **Files / Target Files**:
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `templates/instructions/backlogit.instructions.md.tmpl`
  * `.github/instructions/backlogit.instructions.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **Non-truncating hold scan alignment (`templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md` Step `1a-hold`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md` Step `2a-hold`)**:
     - Update Step `1a-hold` in `_ship.agent.md(.tmpl)` and Step `2a-hold` in `_orchestrator.agent.md(.tmpl)` with explicit adapter scoping:
       * **For the `backlogit` adapter**: when the `pipeline-topology` gate is installed, `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` (at intake/pre-claim) and `gsd gate pipeline-topology --mode agent --shipment <id> --phase lifecycle --json` (at mid-cycle task boundaries once the shipment is `active`) evaluate the Go-native `hold_eligibility` check (`gates.EvaluateWorkspaceHolds`) as the canonical untruncated stash & backlog hold scan: it reads `{{BACKLOG_DIRECTORY}}/stash.jsonl` (`.backlogit/stash.jsonl`) and `{{BACKLOG_DIRECTORY}}/queue/*.md` (`.backlogit/queue/*.md`) in full on disk without any 20 KB MCP tool-output truncation and fails closed with `STASH_HOLD_SCAN_UNAVAILABLE` on any unreadable/malformed record or `SHIPMENT_ON_HOLD` when a hold matches (including holds on queue item labels, `custom_fields`, titles/descriptions, and `HOLD GATE` records with full shipment/feature/task propagation). For mid-cycle task-boundary re-scans (`1a-hold`) or when scanning without the topology gate under `backlogit`, require every scan to cover **both** `{{BACKLOG_DIRECTORY}}/stash.jsonl` (`.backlogit/stash.jsonl`) AND `{{BACKLOG_DIRECTORY}}/queue/*.md` (`.backlogit/queue/*.md` — labels, `custom_fields`, titles/descriptions, and `HOLD GATE` records) with the same shipment/feature/task hold propagation as `EvaluateWorkspaceHolds` (either via `gsd gate pipeline-topology --mode agent --shipment {shipment_id} --phase lifecycle --json`'s `hold_eligibility` check or a direct untruncated file scan of both `{{BACKLOG_DIRECTORY}}/stash.jsonl` and `{{BACKLOG_DIRECTORY}}/queue/*.md`).
       * **For adapters without a stash (such as `backlog-md`)**: preserve the shared templates' explicit no-stash exemption — state explicitly that no stash scan applies and require a complete, untruncated scan of all work items across the adapter's configured item sources, labels, fields, and titles/descriptions in full (never requiring `backlogit`-specific `stash.jsonl` or `queue/*.md` paths when `backlog-md` or another non-backlogit adapter is configured).
       * Explicitly instruct agents using `backlogit` **NOT** to call unfiltered `backlogit_fetch_stash` when `{{BACKLOG_DIRECTORY}}/stash.jsonl` (`.backlogit/stash.jsonl` in the installed mirror) exceeds the 20 KB MCP tool-output inline preview threshold (note: use the literal tool names `backlogit_query_sql` and `backlogit_fetch_stash` in both `.tmpl` and `.md` files rather than unregistered `OP_QUERY_MCP` / `OP_FETCH_STASH_MCP` placeholders so `VerifyWorkspaceMap` renders zero unresolved placeholders), because MCP host preview truncation (`Output too large to read at once...`) is a transport preview cap, not a truncated stash scan, and must not trigger a false `HOLD_SCAN_TRUNCATED` / `HOLD_SCAN_UNKNOWN` halt.
  2. **`ENGRAM_DEGRADED` Prune-on-Restore alignment (`templates/instructions/backlogit.instructions.md.tmpl`, `.github/instructions/backlogit.instructions.md`, `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`)**:
     - In `Checkpoint-Recovery / Prune-on-Restore Protocol` item 4 of `backlogit.instructions.md(.tmpl)` and `OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` item 3 of `_ship.agent.md(.tmpl)` and `_stage.agent.md(.tmpl)`:
       * Distinguish between:
         1. **Session already in `ENGRAM_DEGRADED` mode from session-start readiness check (Step 0.1b / 0.1c)**: when the Engram daemon failed to reach Ready at startup or no Engram MCP tool surface is bound in the session, no Engram session state was bound in this session. On operator-confirmed restore, log `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only`, apply bounded read-select-summarize over the restored checkpoint's `state_dump` (preserving the active cursor, unresolved-checkpoint pointer, and gate verdicts), and proceed to resume.
         2. **Mid-session loss of a previously bound `ENGRAM_OK` daemon at restore**: when Step 0.1b / 0.1c bound the workspace (`ENGRAM_OK: workspace bound`) and Engram subsequently becomes unreachable when attempting to read/prune bound Engram state during restore, FAIL CLOSED to operator handoff — no prune and no resume.
  3. **`.gsd/harness-manifest.yaml` Checksum Sync**:
     - Recompute the LF-normalized SHA-256 checksums of `.github/agents/_ship.agent.md`, `.github/agents/_orchestrator.agent.md`, `.github/agents/_stage.agent.md`, and `.github/instructions/backlogit.instructions.md` and update their entries in `.gsd/harness-manifest.yaml` so `gsd verify-workspace --workspace . --json` reports 0 blockers and 0 warnings.
* **Verification**:
  * `gsd verify-workspace --workspace . --json`
  * `go test ./...`

## Plan Hardening Analysis (P-006)

* **Requires plan hardening**: `yes` (touches `internal/cli/`, `internal/gates/`, `internal/shipmentclose/`, and 4 core agent/instruction templates + installed mirrors).
* **Plan hardening status**: `hardened`

### 1. STRIDE & Trust-Boundary Analysis

| Threat Category | Surface | Threat & Mitigation |
|---|---|---|
| **Spoofing / Tampering** | `internal/gates/topology.go` (`EvaluateShipmentSequencingAndReadiness`, `EvaluateActiveShipmentInvariant`) | Symlinked or non-regular `.md` files in `queue/` or `archive/` could spoof shipment status or dependencies. Mitigation: use `os.Lstat` and `info.Mode().IsRegular()` (via `closureFrontmatterOf` / `containedRegularFile`) and reject non-regular files and symlinks fail-closed. |
| **Repudiation / Information Disclosure** | `internal/cli/cli.go` (`runGatePipelineTopology`) | `--force` override on `PRECLAIM_ACTIVE_SHIPMENT_PRESENT`, `PREDECESSOR_NOT_SHIPPED`, `UNSEQUENCED_SHIPMENT`, or `WORKTREE_TOPOLOGY_BLOCKED` must be recorded in `AppendForceAudit` alongside `overridden_tokens` and `overridden_checks`; `STASH_HOLD_SCAN_UNAVAILABLE` remains strictly unoverridable by `--force`. |
| **Denial of Service (False Halts)** | `_ship.agent.md`, `_orchestrator.agent.md`, `_stage.agent.md`, `backlogit.instructions.md`, `PollCascadeClose` | Unfiltered `backlogit_fetch_stash` on a >20 KB `.backlogit/stash.jsonl`, missing `predecessor_provenance` in `pre_claim` JSON, `ENGRAM_DEGRADED` at session start during checkpoint restore, and the `PollCascadeClose` post-liveness race all caused false halts during `230-S`/`231-S`. Mitigated across Units 1–3. |
| **Elevation of Privilege (Gate Bypass)** | `internal/gates/topology.go` (`active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, `worktree_topology`) | Every check is strictly fail-closed: `active_shipment_invariant` requires zero active shipments in `pre_claim` and requires the target shipment to be the sole active shipment in `post_claim`/`lifecycle` (returning `CLAIM_NOT_OBSERVED` exit 3 when still `queued` with zero active in `post_claim`, preserved even when `--force` overrides forceable blockers); `detect_before_consistency` blocks queued shipments with `active`/`done` manifest tasks (`SHIPMENT_STATE_INCONSISTENT`); `shipment_readiness` in `pre_claim` first requires the target shipment to exist as a unique, schema-valid live record in `queue/` with `status: queued` (`SHIPMENT_NOT_CLAIMABLE` / `SHIPMENT_READINESS_UNAVAILABLE`), then requires an unambiguous terminal record for every `blocks` predecessor (blocking missing or duplicate records with `PREDECESSOR_NOT_SHIPPED`); and `worktree_topology` blocks command/parse failures and requires a valid `.gsd/stage-worktree-marker.yaml` on any extra worktree. |

### 2. Failure Modes & Backward Compatibility

* **Minimal CLI test fixtures (`topoFixture` in `internal/cli/topology_branch_test.go`)**:
  - `topoFixture` / `runTopo` in `internal/cli/topology_branch_test.go` initializes a real git repository and writes `.backlogit/queue/9-S.md` (`status: queued` when testing `pre_claim`, `status: active` when testing `post_claim` and `lifecycle`).
  - Under Unit 1:
    * `active_shipment_invariant` sees zero active shipments in `pre_claim` (`9-S` is `queued`) and sees `9-S` as the sole active shipment in `post_claim` and `lifecycle`, so it passes (`status: "pass"`).
    * `detect_before_consistency` sees no `active`/`done` manifest tasks on `queued` `9-S` in `pre_claim`, so it passes (`status: "pass"`).
    * `shipment_readiness` sees either `dependencies: [8-S]` (`predecessor_provenance: "explicit"`, with `8-S.md` in `archive/` having `archived_status: shipped`) or a single shipment `9-S` in `ws` (`predecessor_provenance: "genesis"`), so it passes (`status: "pass"`).
    * `worktree_topology` verifies `git worktree list --porcelain` in `ws` (a real git repo with a single worktree), so it passes (`status: "pass"`).
    * Primary blocking token precedence is preserved: `branch_ownership` (`IMPLEMENTATION_BRANCH_MALFORMED`, `BRANCH_MISMATCH`) is evaluated first, `hold_eligibility` (`STASH_HOLD_SCAN_UNAVAILABLE`) outranks `--force`, and `PREDECESSOR_CLOSURE_INCOMPLETE` remains primary when `branch_ownership` and `hold_eligibility` pass.

### 3. Rollback & Recovery Plan

* All 3 units are cleanly isolated (`225.001-T` in `internal/cli/` + `internal/gates/`, `225.002-T` in `internal/shipmentclose/`, `225.003-T` in `templates/` + `.github/` + `.gsd/harness-manifest.yaml`) and can be reverted per-commit or as a whole shipment merge commit.

## Plan Review

* **Review Manifest**: `docs/reviews/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review.md`
* **Attempt 1 (`plan_revision: 1`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-01.md`
* **Attempt 2 (`plan_revision: 2`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-02.md`
* **Attempt 3 (`plan_revision: 3`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-03.md`
* **Attempt 4 (`plan_revision: 4`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-04.md`

