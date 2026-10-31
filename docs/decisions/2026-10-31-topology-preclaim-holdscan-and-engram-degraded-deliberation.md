---
title: "Deliberation: Full Pipeline-Topology Pre-Claim Evaluation, Non-Truncating Hold Scan, ENGRAM_DEGRADED Prune-on-Restore Alignment, and PollCascadeClose Post-Liveness Re-Read"
description: "Stage deliberation (P-021 C5/C6) for stash entries 36FD5842, 3C339DBD, and 7B41454B into Feature 225-F / Shipment 232-S"
doc_type: decision
source: docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md
date: 2026-10-31
status: decided
agent: stage
stash_entries:
  - "36FD5842"
  - "3C339DBD"
  - "7B41454B"
requires_plan_hardening: "yes"
---

# Deliberation: Full Pipeline-Topology Pre-Claim Evaluation, Non-Truncating Hold Scan, ENGRAM_DEGRADED Prune-on-Restore Alignment, and PollCascadeClose Post-Liveness Re-Read (`232-S` / `225-F`)

## 1. Problem Frame

During the execution and post-merge closure of shipment `230-S` (`223-F`) and the subsequent intake attempt for shipment `231-S` (`224-F`), four interrelated harness/tooling defects surfaced across `internal/cli/cli.go`, `internal/gates/topology.go`, `internal/shipmentclose/workflow.go`, and the Stage/Ship/Orchestrator/backlogit templates and installed mirrors:

1. **Issue 2 (`3C339DBD` + `36FD5842` item 1) — Missing `predecessor_provenance` and incomplete `checks` array in `runGatePipelineTopology` (`internal/cli/cli.go`, `internal/gates/topology.go`)**:
   - `_ship.agent.md` Step 0.5 items 1a, 3, and 5 and `_orchestrator.agent.md` Step 0 item 2b / Step 2 item 1 instruct agents that `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` emits top-level `predecessor_provenance` (`"explicit"`, `"declared_root"`, `"genesis"`, or `"unsequenced"`) and evaluates the complete 8-check array: `branch_ownership`, `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, and `worktree_cleanliness`.
   - However, `runGatePipelineTopology` in `internal/cli/cli.go` currently emits only `hold_eligibility`, `backlog_state` (predecessor closure completeness), and `worktree_cleanliness` in `checks` (only appending `branch_ownership` to `blocking`, never to `checks`), omits `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, and `worktree_topology` from `checks`, evaluates `hold_eligibility` only in `pre_claim` (omitting `post_claim` and `lifecycle`), and never emits top-level `"predecessor_provenance"` in the JSON payload.
   - As a result, when `gpt-6.1-terra` ran `gsd gate pipeline-topology --mode agent --shipment 230-S --phase pre_claim --json` during `230-S` intake, it observed a missing `predecessor_provenance` field and halted on the base route, forcing an unnecessary escalation to `ship.escalation` (`gpt-6.1-sol`).

2. **Issue 3 (`36FD5842` item 2) — False `HOLD_SCAN_TRUNCATED` halt when `.backlogit/stash.jsonl` exceeds 20 KB (`templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`)**:
   - Step `1a-hold` in `_ship.agent.md(.tmpl)` and Step `2a-hold` in `_orchestrator.agent.md(.tmpl)` require an untruncated stash & backlog hold scan and state: *"If any read is truncated, halt fail-closed with `HOLD_SCAN_TRUNCATED`"* (or `HOLD_SCAN_UNKNOWN`).
   - `.backlogit/stash.jsonl` in this workspace has grown past 60 KB (~105 KB), which exceeds the 20 KB MCP tool-output inline preview threshold. When `gpt-6.1-terra` called unfiltered `backlogit_fetch_stash`, the MCP host saved the full output to a temp file and returned a 500-char preview (`Output too large to read at once...`), causing `gpt-6.1-terra` to halt immediately with `HOLD_SCAN_TRUNCATED` even though `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` already reads `.backlogit/stash.jsonl` and `.backlogit/queue/*.md` in full in Go (`gates.EvaluateWorkspaceHolds`) with zero truncation and fails closed with `STASH_HOLD_SCAN_UNAVAILABLE` if any file or line is unreadable.
   - Step `1a-hold` and Step `2a-hold` must explicitly establish `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json`'s Go-native `hold_eligibility` check (or targeted `backlogit_query_sql` / native file reads for mid-cycle re-scans) as the canonical untruncated hold scan, and explicitly forbid calling unfiltered `backlogit_fetch_stash` when `.backlogit/stash.jsonl` exceeds the 20 KB MCP output preview threshold.

3. **Issue 4 (`36FD5842` item 3) — `ENGRAM_DEGRADED` Prune-on-Restore false halt (`templates/instructions/backlogit.instructions.md.tmpl`, `.github/instructions/backlogit.instructions.md`, `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`)**:
   - At Step 0.1c / 0.1b, when `agent-engram` is configured in `.gsd/config.yaml` (`capability_packs: [backlogit, agent-engram, kbdb]`) but the Engram daemon fails to reach Ready within the startup budget or no Engram MCP tool surface is bound in the session, the agent logs `ENGRAM_DEGRADED` and is explicitly instructed to continue without halting.
   - However, `Checkpoint-Recovery / Prune-on-Restore Protocol` item 4 in `backlogit.instructions.md(.tmpl)` and `OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` item 3 in `_ship.agent.md(.tmpl)` and `_stage.agent.md(.tmpl)` state unconditionally that when `agent-engram` is installed and unreachable at restore, the agent must *"FAIL CLOSED to operator handoff — no prune, no resume"*, without distinguishing between:
     * **(a) Session-start `ENGRAM_DEGRADED` mode** (Step 0.1b/0.1c already declared `ENGRAM_DEGRADED` before any Engram session state was bound in this session, so there is no bound Engram session state to prune — only the restored checkpoint's `state_dump`), and
     * **(b) Mid-session loss of a previously bound `ENGRAM_OK` daemon** during restore (where bound Engram state exists in the session and cannot be read/pruned safely, which still fails closed to operator handoff).
   - Aligning item 4 of `Checkpoint-Recovery / Prune-on-Restore Protocol` and item 3 of `OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` so that when the session is already in `ENGRAM_DEGRADED` mode from Step 0.1b/0.1c, Prune-on-Restore logs `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` and proceeds with bounded `state_dump` summarization eliminates this contradiction.

4. **`7B41454B` — `PollCascadeClose` transient exit `7` race when supervisor finishes between journal load and `IsProcessAlive` (`internal/shipmentclose/workflow.go`)**:
   - Observed live during `230-S` post-merge closure (`docs/closure/230-S-223-F-post-merge-closure.md`): `PollCascadeClose` loads `outcome.json` / `exit.json` via `LoadJournal(jDir)` at the top of the poll loop, sees non-terminal `State == "running"`, and then calls `IsProcessAlive(j.WrapperPID)`.
   - When the detached supervisor finishes in the microsecond window between `LoadJournal(jDir)` and `IsProcessAlive(j.WrapperPID)` (writing `exit.json`, `outcome.json`, and the `post_close` evidence record, then exiting), `IsProcessAlive` returns `false`, and `PollCascadeClose` immediately returns a false exit `7` (`"supervised wrapper process is no longer alive; recovery available"`) based on the stale pre-probe journal snapshot instead of re-reading `LoadJournal(jDir)` and `loadEvidenceRecordMap(evPath)` after `IsProcessAlive` returns `false`.

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Shipment / Feature / Task | Originating PR & Commit | Review Thread / Source |
|---|---|---|---|---|
| `3C339DBD` | `feature` / `medium` | `217-S` / `210-F` / `210.005-T` | PR #1 | `PRRT_kwDOVWDC_s6v_qN3` (`DEFERRED SCOPE EXPANSION`) |
| `36FD5842` | `feature` / `high` | Operator Intake (`2026-10-31`, pairs with `3C339DBD` and `7B41454B`) | N/A (Operator front-door intake: `"Fix issues 2-4 when possible."`) | Operator intake after `230-S` closure & `231-S` recovery |
| `7B41454B` | `bug` / `medium` | `230-S` / `223-F` / `223.002-T`, `223.003-T` | Feature PR #66 (`805c30a8391d30fa7e53dee99abb98c2ee7f8441`), Closure PR #67 (`1c82e6c`) | `docs/closure/230-S-223-F-post-merge-closure.md` (`review-thread ID: N/A` — live post-merge closure observation) |

### 2.2 Unconditional Duplicate Detection Outcome (P-021 C5/C6 Obligation A)

An unconditional scan of `.backlogit/stash.jsonl` across all active entries for `runGatePipelineTopology`, `FilesystemTopologyReaders`, `predecessor_provenance`, `HOLD_SCAN_TRUNCATED`, `ENGRAM_DEGRADED`, and `PollCascadeClose` found:
- **Consolidated pair (`3C339DBD` + `36FD5842` item 1)**: `36FD5842` item 1 explicitly names and pairs with `3C339DBD`. Both entries are consumed together in Feature `225-F` / Task `225.001-T` and archived together at Step 5.6.
- **Clean duplicate scan for `36FD5842` items 2 & 3 and `7B41454B`**: No other active stash entry duplicates the non-truncating hold-scan alignment, the `ENGRAM_DEGRADED` prune-on-restore alignment, or the `PollCascadeClose` post-`IsProcessAlive` re-read race fix (`43FE0525` is unrelated Python-era task body text on `170-F`; `46FB462C` and `3BEC34F1` cover startup-ack cancellation arbitration and signal/lock helpers).
- **Recorded outcome**: `DUPLICATE_SCAN_CONSOLIDATED (3C339DBD + 36FD5842 item 1 consumed together in 225.001-T); CLEAN_DUPLICATE_SCAN for 36FD5842 items 2-3 and 7B41454B`.

### 2.3 Late-Identifier Reconciliation Outcome (P-021 C5/C6 Obligation B)

- `3C339DBD`: All five source-reference fields (`task 210.005-T`, `feature 210-F`, `shipment 217-S`, `PR #1`, `thread PRRT_kwDOVWDC_s6v_qN3`) were already concrete at capture time.
- `7B41454B`: Reconciled in place via `backlogit_stash_edit` from `docs/closure/230-S-223-F-post-merge-closure.md` with concrete source refs (`tasks 223.002-T / 223.003-T, feature 223-F, shipment 230-S, PR #66 merge commit 805c30a8391d30fa7e53dee99abb98c2ee7f8441, closure PR #67 commit 1c82e6c, review-thread ID: N/A — post-merge live cascade-close observation`).

## 3. Options Considered & Chosen Direction

### 3.1 Issue 2 (`3C339DBD` + `36FD5842` item 1): Full `runGatePipelineTopology` Evaluation & `predecessor_provenance`

- **Option A (Chosen)**: Extend `internal/gates/topology.go` and `runGatePipelineTopology` in `internal/cli/cli.go` so that:
  1. **Predecessor provenance & shipment readiness (`gates.EvaluateShipmentSequencingAndReadiness` in `internal/gates/topology.go`)**:
     - Inspects the target shipment's frontmatter in `queue/` (or `archive/`) and all shipment records across `DiscoverBacklogDirs(workspace)` (`queue/` and `archive/`).
     - Computes `predecessor_provenance`:
       * `"explicit"` when `shipmentDependencyIDs(fm)` has at least one `blocks` dependency;
       * `"declared_root"` when `labels` contains `"dag-root"`;
       * `"genesis"` when the target shipment is the sole shipment record (`artifact_type: shipment` or `*-S.md`) across `queue/` and `archive/`;
       * `"unsequenced"` otherwise.
     - Evaluates `shipment_readiness`:
       * In `pre_claim`: for **every** predecessor ID `dep` in `shipmentDependencyIDs(fm)` (`dependencies` / `blocks`), requires a readable, unambiguous record in `queue/` or `archive/` proving the predecessor reached a terminal shipped/completed state. Specifically:
         - If `dep` is missing from **both** `queue/` and `archive/`, is unreadable/malformed, or appears in **both** `queue/` and `archive/` (or has duplicate records across backlog directories — ambiguous state), blocks fail-closed with token `PREDECESSOR_NOT_SHIPPED` (`status: "blocked"`), never falling through to `"pass"`.
         - If `dep` is a shipment predecessor (matching `-[Ss]$` or `artifact_type == "shipment"`): it must exist in `archive/` with (`status == "archived"` and `archived_status == "shipped"`) or `status == "shipped"`; if it is in `queue/` (not `"shipped"`) or in `archive/` without `status == "shipped"` / `archived_status == "shipped"`, blocks with `PREDECESSOR_NOT_SHIPPED`.
         - If `dep` is a task predecessor (matching `-[Tt]$` or `artifact_type == "task"`): it must be `status == "done"` in `queue/` or in `archive/` with `status == "done"` or `archived_status == "done"`; otherwise blocks with `PREDECESSOR_NOT_SHIPPED`.
         - If `predecessor_provenance == "unsequenced"`, blocks with token `UNSEQUENCED_SHIPMENT` (`status: "blocked"`). Otherwise passes (`status: "pass"`, `predecessor_provenance` in details/message).
       * In `post_claim` / `lifecycle` / `ambient`: reports `shipment_readiness` with `status: "pass"` (and `predecessor_provenance` when `shipment != ""`).
  2. **Active-shipment invariant (`active_shipment_invariant` / `gates.EvaluateActiveShipmentInvariant`)**:
     - Scans `queue/` for shipment records (`artifact_type: shipment`) with `status: active`, enforcing phase-specific semantics matching `ActiveShipmentInvariantCheck` and Ship Step 0.5 item 5:
       * In `pre_claim`: requires zero `active` shipments across `queue/` (`PRECLAIM_ACTIVE_SHIPMENT_PRESENT` block if `>= 1` active shipment exists).
       * In `post_claim` and `lifecycle`: requires the target `--shipment` to be `active` AND the **sole** `active` shipment across the workspace (`status: "pass"`). If `phase == "post_claim"` and the target shipment is still `queued` with zero `active` shipments across the workspace, returns `status: "retry_required"`, `token: "CLAIM_NOT_OBSERVED"`, and `exit_code: 3` (which `--force` does not override). If a different shipment (`id != shipment`) is `active`, zero shipments are `active` (when target is not `queued` in `post_claim`, or in `lifecycle`), or multiple shipments are `active`, blocks (`status: "blocked"`, `exit_code: 1`) with `ACTIVE_SHIPMENT_INVARIANT_VIOLATED` / `MULTIPLE_ACTIVE_SHIPMENTS`.
       * In `ambient`: if more than one shipment in `queue/` has `status: active` (or an active shipment mismatches an explicit target), blocks with `MULTIPLE_ACTIVE_SHIPMENTS` / `ACTIVE_SHIPMENT_INVARIANT_VIOLATED`; otherwise passes (`status: "pass"`).
  3. **Detect-before-consistency (`detect_before_consistency` / `gates.EvaluateDetectBeforeConsistency`)**:
     - When `phase == "pre_claim"` and the target shipment's status in `queue/` is `"queued"`, enumerates the shipment's manifest task IDs (`custom_fields.items` entries ending in `-T`, excluding non-task entries such as `-F`) and reads each task record across `queue/` and `archive/`.
     - If any manifest task (`*-T`) is already `active` or `done` in `queue/`, or is in `archive/` with `status == "done"` or `archived_status == "done"`, blocks with token `SHIPMENT_STATE_INCONSISTENT` (`status: "blocked"`). Otherwise returns `status: "pass"`.
  4. **Worktree topology (`worktree_topology` / `gates.EvaluateWorktreeTopology`)**:
     - Runs `git worktree list --porcelain` (via `ops.ExecFixedArgv` with `gates.SanitizedGitEnv()`, or an injected `WorktreeTopologyReader` for hermetic tests).
     - Fails closed (`status: "blocked"`, `token: "WORKTREE_TOPOLOGY_UNAVAILABLE"` / `"WORKTREE_TOPOLOGY_BLOCKED"`) whenever `git worktree list --porcelain` fails or returns unparseable/empty output, reserving `status: "pass"` strictly for a verified topology.
     - If only the single primary workspace worktree is attached, returns `{"name": "worktree_topology", "status": "pass"}`.
     - Any extra worktree beyond the primary workspace worktree is blocked with `WORKTREE_TOPOLOGY_BLOCKED` unless that worktree carries a valid, schema-conforming `.gsd/stage-worktree-marker.yaml` verified via `ValidateStageWorktreeMarker` (regular file with no symlink/reparse point, `owner: "stage"`, `purpose` in `"spike"` or `"research"`, non-expired `expires_at` UTC ISO-8601 `Z` timestamp, and no implementation mutations outside spike/research docs) — never admitting an extra worktree based on `spike/` or `research/` branch or path naming alone.
  5. **Hold eligibility across `pre_claim`, `post_claim`, and `lifecycle` (`hold_eligibility`)**:
     - Runs `gates.EvaluateWorkspaceHolds(workspace)` across `pre_claim`, `post_claim`, AND `lifecycle` phases in `runGatePipelineTopology` (not only `pre_claim`), so invoking `gsd gate pipeline-topology --mode agent --shipment <id> --phase lifecycle --json` at task boundaries evaluates `EvaluateWorkspaceHolds` (scanning both `.backlogit/stash.jsonl` and all `.backlogit/queue/*.md` labels, `custom_fields`, and `HOLD GATE` records with full shipment/feature/task propagation).
  6. **Branch ownership (`branch_ownership`)**:
     - Always emits `{"name": "branch_ownership", "status": "pass"|"blocked", ...}` in `checks` (in addition to appending to `blocking` when `br.Status == "block"`), preserving exact precedence (`branch_ownership` first, `STASH_HOLD_SCAN_UNAVAILABLE` unoverridable by `--force`).
  7. **Top-level JSON payload fields**:
     - Emits `"predecessor_provenance": prov` at the top level of the JSON payload (string `"explicit" | "declared_root" | "genesis" | "unsequenced"` when `shipment != ""`, `nil` when `shipment == ""`), alongside the complete 8-check array (`branch_ownership`, `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, `worktree_cleanliness`).
- **Option B (Rejected)**: Require `backlogit.db` SQLite queries inside `runGatePipelineTopology`. Rejected because minimal CLI unit-test fixtures (`topoFixture` in `internal/cli/topology_branch_test.go`) write markdown files directly under `.backlogit/queue/` and `.backlogit/archive/` without initializing `backlogit.db`. Reading markdown frontmatter via `DiscoverBacklogDirs(workspace)` works identically in both real workspaces and minimal unit tests.

### 3.2 Issue 3 (`36FD5842` item 2): Non-Truncating Hold Scan in `_ship` and `_orchestrator`

- **Chosen Direction**: Update `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md` (Step `1a-hold`), `templates/agents/_orchestrator.agent.md.tmpl`, and `.github/agents/_orchestrator.agent.md` (Step `2a-hold`) to specify:
  1. When `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim|lifecycle --json` is available, its Go-native `hold_eligibility` check (`gates.EvaluateWorkspaceHolds`) reads `.backlogit/stash.jsonl` (`{{BACKLOG_DIRECTORY}}/stash.jsonl`) and `.backlogit/queue/*.md` (`{{BACKLOG_DIRECTORY}}/queue/*.md`) in full on disk without any 20 KB MCP tool-output truncation and fails closed with `STASH_HOLD_SCAN_UNAVAILABLE` on any unreadable/malformed record or `SHIPMENT_ON_HOLD` when a hold matches (including holds on labels, `custom_fields`, titles/descriptions, and `HOLD GATE` records with full shipment/feature/task propagation). Both intake (`pre_claim`) and task-boundary (`1a-hold`, `lifecycle`) hold scans MUST cover **both** `{{BACKLOG_DIRECTORY}}/stash.jsonl` and `{{BACKLOG_DIRECTORY}}/queue/*.md` (labels, `custom_fields`, titles/descriptions, and `HOLD GATE` records with shipment/feature/task propagation matching `EvaluateWorkspaceHolds` — either via `gsd gate pipeline-topology --mode agent --shipment {shipment_id} --phase pre_claim|lifecycle --json`'s `hold_eligibility` check or a direct untruncated file scan of both `{{BACKLOG_DIRECTORY}}/stash.jsonl` and `{{BACKLOG_DIRECTORY}}/queue/*.md`).
  2. Agents MUST NOT call unfiltered `backlogit_fetch_stash` (or `backlogit_get_metadata_catalog`) to perform the hold scan when `.backlogit/stash.jsonl` exceeds the 20 KB MCP tool-output inline preview threshold, because MCP host preview truncation (`Output too large to read at once...`) is a transport preview cap, not a truncated stash scan, and calling unfiltered `backlogit_fetch_stash` causes false `HOLD_SCAN_TRUNCATED` / `HOLD_SCAN_UNKNOWN` halts.

### 3.3 Issue 4 (`36FD5842` item 3): `ENGRAM_DEGRADED` Prune-on-Restore Alignment

- **Chosen Direction**: Update `templates/instructions/backlogit.instructions.md.tmpl`, `.github/instructions/backlogit.instructions.md` (`Checkpoint-Recovery / Prune-on-Restore Protocol` item 4), `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `templates/agents/_stage.agent.md.tmpl`, and `.github/agents/_stage.agent.md` (`OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` item 3) to distinguish:
  1. **Session already in `ENGRAM_DEGRADED` mode at startup (Step 0.1b / 0.1c)**: when `get_workspace_status` failed or timed out at session start (or no Engram MCP tool surface is bound in the session) so the session declared `ENGRAM_DEGRADED` before any Engram state was bound, there is no bound Engram session state to prune. On operator-confirmed restore, log `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only`, perform bounded read-select-summarize over the restored checkpoint's `state_dump` (preserving the active cursor, unresolved-checkpoint pointer, and gate verdicts), and proceed to resume.
  2. **Mid-session loss of a previously bound `ENGRAM_OK` daemon at restore**: when Step 0.1b / 0.1c succeeded (`ENGRAM_OK: workspace bound`) and Engram subsequently becomes unreachable when attempting to read/prune bound Engram state during restore, FAIL CLOSED to operator handoff — no prune and no resume.

### 3.4 `7B41454B`: `PollCascadeClose` Post-`IsProcessAlive` Re-Read

- **Chosen Direction**: In `internal/shipmentclose/workflow.go` (`PollCascadeClose`), extract or invoke a helper that evaluates terminal journal state (`OutcomeNeverStarted`, `TerminalJournalStates[j.State] && j.ExitCode != nil`) and terminal `post_close` evidence (`rec["phase"] == "post_close"`). When `IsProcessAlive(j.WrapperPID)` returns `false`, re-load the journal (`LoadJournal(jDir)`) and re-read the evidence record (`loadEvidenceRecordMap(evPath)`) *before* declaring `"supervised wrapper process is no longer alive; recovery available"` (exit `7`). If the re-loaded journal is now in a terminal state (or `OutcomeNeverStarted`) or the re-read evidence record is now in `phase == "post_close"`, return that terminal outcome (`exit 0` / `*j.ExitCode` with `outcome_source: "journal_outcome"` or `"evidence_record"`, `recovery_available: false`) instead of a false exit `7`. Add deterministic unit tests in `internal/shipmentclose/workflow_test.go` exercising the race where the supervisor transitions to terminal (`complete` / exit `0`) between the initial `LoadJournal` and the post-liveness re-read.

## 4. Decomposition & Sequencing Decision

We decompose Feature `225-F` (`Full Pipeline-Topology Pre-Claim Evaluation, Non-Truncating Hold Scan, ENGRAM_DEGRADED Prune-on-Restore Alignment, and PollCascadeClose Post-Liveness Re-Read`) into 3 width-isolated tasks under Shipment `232-S`:
1. **`225.001-T`** (`harness-surface:harness-architect`, `size: M`, `complexity: medium`): Wire `predecessor_provenance` and full 8-check array (`branch_ownership`, `active_shipment_invariant`, `detect_before_consistency`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, `worktree_cleanliness`) across `pre_claim`, `post_claim`, and `lifecycle` in `runGatePipelineTopology` (`internal/cli/cli.go`, `internal/gates/topology.go`, `internal/cli/cli_test.go`, `internal/cli/topology_branch_test.go`, `internal/gates/gates_test.go`).
2. **`225.002-T`** (`harness-surface:harness-architect`, `size: M`, `complexity: low`): Re-read `outcome.json`, `exit.json`, and `post_close` evidence after `IsProcessAlive` returns `false` in `PollCascadeClose` (`internal/shipmentclose/workflow.go`, `internal/shipmentclose/workflow_test.go`).
3. **`225.003-T`** (`harness-surface:none`, `size: M`, `complexity: low`, depends on `225.001-T`, `225.002-T`): Align `_ship.agent.md(.tmpl)`, `_orchestrator.agent.md(.tmpl)`, `_stage.agent.md(.tmpl)`, and `backlogit.instructions.md(.tmpl)` for non-truncating hold scan and `ENGRAM_DEGRADED` prune-on-restore, and refresh `.gsd/harness-manifest.yaml` checksums.

**Shipment Sequencing**: `232-S` depends on `230-S` (`blocks`, already shipped) and blocks `231-S` (`backlogit_add_dependency(item_id="231-S", depends_on="232-S", dep_type="blocks")`), so `232-S` ships immediately before `231-S`, ensuring `231-S` benefits from all four fixes during its intake, execution, and cascade-close!
