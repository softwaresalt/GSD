---
title: "Full Pipeline-Topology Pre-Claim Evaluation, Non-Truncating Hold Scan, ENGRAM_DEGRADED Prune-on-Restore Alignment, and PollCascadeClose Post-Liveness Re-Read Plan"
description: "Emit predecessor_provenance and full 7-check array in runGatePipelineTopology (3C339DBD, 36FD5842 item 1); re-read outcome.json, exit.json, and post_close evidence after IsProcessAlive returns false in PollCascadeClose (7B41454B); and align _ship, _orchestrator, _stage, and backlogit instructions/templates for non-truncating hold scan and ENGRAM_DEGRADED prune-on-restore (36FD5842 items 2 & 3)"
doc_type: guide
source: docs/plans/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan.md
date: 2026-10-31
plan_id: "topology-preclaim-holdscan-and-engram-degraded"
artifact_version: 1
revision: 1
plan_revision: 1
plan_review_cycles: 1
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "225-F"
shipment_id: "232-S"
deliberation_path: "docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md covering stash entries 36FD5842, 3C339DBD, and 7B41454B"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-01.md"
review_manifest: docs/reviews/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review.md
---

# Implementation Plan: Full Pipeline-Topology Pre-Claim Evaluation, Non-Truncating Hold Scan, ENGRAM_DEGRADED Prune-on-Restore Alignment, and PollCascadeClose Post-Liveness Re-Read (`232-S` / `225-F`)

## Problem Frame

Three stash entries (`36FD5842`, `3C339DBD`, and `7B41454B`) were deliberated in `docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md` to eliminate false halts and race conditions observed during `230-S` (`223-F`) intake/closure and `231-S` (`224-F`) crash recovery:

1. **Issue 2 (`3C339DBD` `medium` / `feature` + `36FD5842` item 1 `high` / `feature`) — Missing `predecessor_provenance` and incomplete `checks` in `runGatePipelineTopology` (`internal/cli/cli.go`, `internal/gates/topology.go`)**:
   - `_ship.agent.md` Step 0.5 item 3 and `_orchestrator.agent.md` Step 2 item 1 require `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` to emit top-level `"predecessor_provenance"` as one of `"explicit"`, `"declared_root"`, `"genesis"`, or `"unsequenced"` and to evaluate `branch_ownership`, `active_shipment_invariant`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, and `worktree_cleanliness`.
   - `runGatePipelineTopology` in `internal/cli/cli.go` currently omits top-level `"predecessor_provenance"` and omits `branch_ownership`, `active_shipment_invariant`, `shipment_readiness`, and `worktree_topology` from the `checks` array.

2. **`7B41454B` (`medium` / `bug`) — `PollCascadeClose` transient exit `7` race when supervisor finishes between journal load and `IsProcessAlive` (`internal/shipmentclose/workflow.go`)**:
   - In `PollCascadeClose`, the supervised-wrapper loop loads the journal (`LoadJournal(jDir)`) and evidence record (`loadEvidenceRecordMap(evPath)`) at the top of the iteration, sees `j.State == "running"`, and then calls `IsProcessAlive(j.WrapperPID)`.
   - When the detached supervisor finishes in the microsecond window between `LoadJournal(jDir)` and `IsProcessAlive(j.WrapperPID)` (writing `exit.json`, `outcome.json`, and `post_close` evidence before exiting), `IsProcessAlive` returns `false` and `PollCascadeClose` immediately returns a false exit `7` (`"supervised wrapper process is no longer alive; recovery available"`) instead of re-reading `outcome.json`, `exit.json`, and `post_close` evidence after `IsProcessAlive` returns `false`.

3. **Issue 3 (`36FD5842` item 2) & Issue 4 (`36FD5842` item 3) — Non-truncating hold scan and `ENGRAM_DEGRADED` Prune-on-Restore alignment (`templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, `templates/instructions/backlogit.instructions.md.tmpl`, `.github/instructions/backlogit.instructions.md`, `.gsd/harness-manifest.yaml`)**:
   - Step `1a-hold` in `_ship.agent.md(.tmpl)` and Step `2a-hold` in `_orchestrator.agent.md(.tmpl)` must establish `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json`'s Go-native `hold_eligibility` check (which reads `.backlogit/stash.jsonl` and `.backlogit/queue/*.md` in full on disk without any 20 KB MCP tool-output truncation and fails closed with `STASH_HOLD_SCAN_UNAVAILABLE`) or targeted `backlogit_query_sql` / native file scans as the canonical untruncated hold scan, and explicitly forbid calling unfiltered `backlogit_fetch_stash` when `.backlogit/stash.jsonl` exceeds the 20 KB MCP preview threshold.
   - `Checkpoint-Recovery / Prune-on-Restore Protocol` item 4 in `backlogit.instructions.md(.tmpl)` and `OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` item 3 in `_ship.agent.md(.tmpl)` and `_stage.agent.md(.tmpl)` must specify that when `agent-engram` is already in `ENGRAM_DEGRADED` mode at session start (Step 0.1b / 0.1c — the daemon failed to reach Ready or no Engram MCP surface is bound in the session, so there is no bound Engram session state to prune), Prune-on-Restore logs `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` and proceeds with bounded `state_dump` summarization instead of failing closed (while still failing closed to operator handoff if a previously bound `ENGRAM_OK` daemon becomes unreachable mid-session at restore).

## Requirements & Traceability Matrix

| Requirement ID | Source Stash | Description | Target Unit(s) |
|---|---|---|---|
| **R1** | `3C339DBD`, `36FD5842` (item 1) | Compute `predecessor_provenance` (`"explicit"`, `"declared_root"`, `"genesis"`, `"unsequenced"`), evaluate `branch_ownership`, `active_shipment_invariant`, `shipment_readiness`, `worktree_topology`, `worktree_cleanliness`, `hold_eligibility`, and `backlog_state`, and emit top-level `"predecessor_provenance"` and full `checks` array in `runGatePipelineTopology` while preserving full backward compatibility with minimal unit-test fixtures | Unit 1 (`225.001-T`) |
| **R2** | `7B41454B` | Re-read `outcome.json`, `exit.json` (`LoadJournal`), and `post_close` evidence (`loadEvidenceRecordMap`) after `IsProcessAlive(j.WrapperPID)` returns `false` in `PollCascadeClose` before returning exit `7` (`recovery_available`), with deterministic unit tests | Unit 2 (`225.002-T`) |
| **R3** | `36FD5842` (items 2 & 3) | Align `_ship.agent.md(.tmpl)` and `_orchestrator.agent.md(.tmpl)` Step `1a-hold`/`2a-hold` for non-truncating hold scan, align `backlogit.instructions.md(.tmpl)`, `_ship.agent.md(.tmpl)`, and `_stage.agent.md(.tmpl)` for `ENGRAM_DEGRADED` prune-on-restore, and refresh `.gsd/harness-manifest.yaml` checksums | Unit 3 (`225.003-T`) |

## Implementation Units

### Unit 1 (`225.001-T`): Emit `predecessor_provenance` and Full `branch_ownership`, `active_shipment_invariant`, `shipment_readiness`, `worktree_topology`, `worktree_cleanliness`, `hold_eligibility`, and `backlog_state` Checks in `runGatePipelineTopology`

* **Source Stash IDs**: `3C339DBD` (`medium` / `feature`), `36FD5842` (`high` / `feature`, item 1)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files / Target Files**:
  * `internal/gates/topology.go`
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
  * `internal/gates/gates_test.go`
* **Changes Required**:
  1. **`internal/gates/topology.go`**:
     - Define token constants:
       * `TokenPreclaimActiveShipmentPresent = "PRECLAIM_ACTIVE_SHIPMENT_PRESENT"`
       * `TokenMultipleActiveShipments = "MULTIPLE_ACTIVE_SHIPMENTS"`
       * `TokenPredecessorNotShipped = "PREDECESSOR_NOT_SHIPPED"`
       * `TokenUnsequencedShipment = "UNSEQUENCED_SHIPMENT"`
       * `TokenWorktreeTopologyBlocked = "WORKTREE_TOPOLOGY_BLOCKED"`
     - Implement `EvaluateShipmentSequencingAndReadiness(workspace, shipmentID, phase string) (provenance string, check TopologyCheck)`:
       * Scan `DiscoverBacklogDirs(workspace)` (`queue/` and `archive/`) for shipment records (`artifact_type: shipment` or filename matching `-[Ss]\.md$`).
       * Locate the target `shipmentID` record's frontmatter `fm`.
       * Determine `provenance`:
         - If `fm != nil` and `len(shipmentDependencyIDs(fm)) > 0`: `provenance = "explicit"`.
         - Else if `fm != nil` and `shipmentHasLabel(fm, "dag-root")`: `provenance = "declared_root"`.
         - Else if `totalShipmentRecords == 1` (the target `shipmentID` is the sole shipment record across `queue/` and `archive/`): `provenance = "genesis"`.
         - Else: `provenance = "unsequenced"`.
       * In `phase == "pre_claim"` (when `fm != nil`):
         - Check each shipment dependency `dep` (matching `-[Ss]$`) in `shipmentDependencyIDs(fm)`: if `dep` exists in `queue/` (status not `"shipped"`), or exists in `archive/` with neither `status: "shipped"` nor `archived_status: "shipped"`, return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "blocked", Token: TokenPredecessorNotShipped, Message: fmt.Sprintf("shipment %s blocked: predecessor %s has not shipped", shipmentID, dep), Details: map[string]any{"predecessor_provenance": provenance, "unshipped_predecessor": dep}}`.
         - If `provenance == "unsequenced"`, return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "blocked", Token: TokenUnsequencedShipment, Message: fmt.Sprintf("shipment %s has no explicit blocks predecessor and no dag-root label in a multi-shipment workspace", shipmentID), Details: map[string]any{"predecessor_provenance": provenance}}`.
       * Otherwise return `provenance`, `TopologyCheck{Name: "shipment_readiness", Status: "pass", Message: fmt.Sprintf("shipment %s readiness verified (predecessor_provenance=%s)", shipmentID, provenance), Details: map[string]any{"predecessor_provenance": provenance}}`.
     - Implement `EvaluateActiveShipmentInvariant(workspace, shipmentID, phase string) TopologyCheck`:
       * Scan `queue/` directories in `DiscoverBacklogDirs(workspace)` for regular `.md` files with `artifact_type: shipment` and `status: active`.
       * In `phase == "pre_claim"`: if any active shipment record in `queue/` has `id != shipmentID`, return `TopologyCheck{Name: "active_shipment_invariant", Status: "blocked", Token: TokenPreclaimActiveShipmentPresent, Message: fmt.Sprintf("another shipment (%s) is already active in queue", otherID)}`. (Note: if `id == shipmentID`, do not block so post-claim/branch `pre_claim` re-runs and `topoFixture` unit tests pass.)
       * In `post_claim` / `lifecycle` / `ambient`: if more than one shipment in `queue/` has `status: active`, return `TopologyCheck{Name: "active_shipment_invariant", Status: "blocked", Token: TokenMultipleActiveShipments, Message: "multiple active shipments present in queue"}`.
       * Otherwise return `TopologyCheck{Name: "active_shipment_invariant", Status: "pass", Message: "single-active shipment invariant satisfied"}`.
     - Implement `EvaluateWorktreeTopology(workspace string) TopologyCheck`:
       * Run `git worktree list --porcelain` in `workspace` via `ops.ExecFixedArgv` with `SanitizedGitEnv()`.
       * If `git` fails or is not a repo (e.g. non-git temp dir in unit tests) or only 1 worktree block is present, return `TopologyCheck{Name: "worktree_topology", Status: "pass", Message: "single worktree active"}`.
       * If additional worktrees are attached whose branch is not an explicit `refs/heads/spike/` or `refs/heads/research/` branch (or path under a spike/research worktree), return `TopologyCheck{Name: "worktree_topology", Status: "blocked", Token: TokenWorktreeTopologyBlocked, Message: "prohibited or ambiguous parallel worktree detected"}`.
  2. **`internal/cli/cli.go` (`runGatePipelineTopology`)**:
     - Always append `branch_ownership` to `checks` (`status: "pass"` when `br.Status == "pass"`, `status: "blocked"` with `"token": br.Token` and `"message": br.Message` when `br.Status == "block"`).
     - Evaluate and append `active_shipment_invariant`, `shipment_readiness` (recording `predecessor_provenance`), and `worktree_topology` to `checks` (and to `blocking` when `Status == "blocked"`).
     - Preserve the exact existing evaluation and precedence of `hold_eligibility`, `backlog_state` (`EvaluatePredecessorClosureComplete`), and `worktree_cleanliness` (`branch_ownership` blocks first when present, and `STASH_HOLD_SCAN_UNAVAILABLE` remains unoverridable by `--force`).
     - Emit `"predecessor_provenance"` at the top level of `payload` (the string `"explicit" | "declared_root" | "genesis" | "unsequenced"` when `shipment != ""`, or `nil` when `shipment == ""`).
  3. **`internal/cli/cli_test.go` & `internal/gates/gates_test.go`**:
     - Add unit tests verifying:
       * `predecessor_provenance` top-level JSON emission across all 4 values (`"explicit"`, `"declared_root"`, `"genesis"`, `"unsequenced"`);
       * Full `checks` array presence (`branch_ownership`, `active_shipment_invariant`, `shipment_readiness`, `hold_eligibility`, `backlog_state`, `worktree_topology`, `worktree_cleanliness`) on `pre_claim`;
       * `PRECLAIM_ACTIVE_SHIPMENT_PRESENT` when a different shipment (`8-S`) is `active` in `queue/`;
       * `PREDECESSOR_NOT_SHIPPED` when a `blocks` predecessor shipment is still `queued` in `queue/`;
       * All existing `internal/cli/` and `internal/gates/` tests continue to pass without regression.
* **Verification**:
  * `go test -v ./internal/cli -run "TestGatePipelineTopology|TestGatePreClaim"`
  * `go test -v ./internal/gates -run "TestEvaluateShipmentSequencing|TestEvaluateActiveShipment"`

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
       * Re-load the journal (`j2, err2 := LoadJournal(jDir)`) and re-read the evidence record (`rec2 := loadEvidenceRecordMap(evPath)`).
       * If `err2 == nil`:
         - Update `j = j2`, `rec = rec2`, `phaseWritten = resolvePollPhaseWritten(j, rec)`, `classifier = observedField(j.ClassifierVerdict, rec, "classifier_verdict")`, `engine = observedField(j.EngineVerdict, rec, "engine_verdict")`, and `selected = observedField(j.SelectedClosePath, rec, "selected_close_path")`.
         - Re-check `if j.State == OutcomeNeverStarted || j.Outcome == OutcomeNeverStarted` and `if TerminalJournalStates[j.State] && j.ExitCode != nil`: if either holds, return that terminal `CascadeCloseOutcome` (`OutcomeSource: "journal_outcome"`, `RecoveryAvailable: false` on terminal completion) immediately instead of falling through to exit `7`!
       * Also check if `rec2["phase"] == "post_close"` (in case the evidence record reached `post_close` even if `LoadJournal` failed or raced): if so, return the terminal `post_close` `CascadeCloseOutcome` (`OutcomeSource: "evidence_record"`, `RecoveryAvailable: false`).
       * Only when the re-read journal and evidence record are STILL non-terminal after `IsProcessAlive` returned `false` does `PollCascadeClose` return `ExitLocked (7)` (`"supervised wrapper process is no longer alive; recovery available"`).
  2. **`internal/shipmentclose/workflow_test.go`**:
     - Add deterministic unit test `TestPollCascadeCloseReReadsJournalAndEvidenceAfterWrapperExitsMidPoll`:
       * Writes a running journal (`State: "running"`, `WrapperPID: 424242`) and `invoking` evidence before `PollCascadeClose` starts.
       * Overrides `pollIsProcessAliveFunc` so that when `PollCascadeClose` probes `WrapperPID`, the hook writes the completed terminal journal (`State: "complete"`, `Outcome: "complete"`, `ExitCode: 0`, `PhaseWritten: "post_close"`, `PostconditionVerdict: "pass"`) and `post_close` evidence record, then returns `false` (simulating the exact `230-S` race where the wrapper wrote `exit.json`/`outcome.json` and exited right before `IsProcessAlive`).
       * Asserts `PollCascadeClose` returns `ExitCode == ExitOK (0)`, `OutcomeSource == "journal_outcome"`, `PostconditionVerdict == "pass"`, and `RecoveryAvailable == false` (never a transient exit `7`).
       * Also test the sub-case where `outcome.json` is absent/unreadable on re-read but `evPath` has transitioned to `phase: "post_close"`, asserting `ExitCode == ExitOK (0)` and `OutcomeSource == "evidence_record"`.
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
     - Update Step `1a-hold` in `_ship.agent.md(.tmpl)` and Step `2a-hold` in `_orchestrator.agent.md(.tmpl)` so that:
       * When the `pipeline-topology` gate is installed, `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json`'s Go-native `hold_eligibility` check (`gates.EvaluateWorkspaceHolds`) is the canonical untruncated stash & backlog hold scan for pre-claim/eligibility: it reads `.backlogit/stash.jsonl` (`{{BACKLOG_DIRECTORY}}/stash.jsonl`) and `.backlogit/queue/*.md` (`{{BACKLOG_DIRECTORY}}/queue/*.md`) in full on disk without any 20 KB MCP tool-output truncation and fails closed with `STASH_HOLD_SCAN_UNAVAILABLE` on any unreadable/malformed record or `SHIPMENT_ON_HOLD` when a hold matches.
       * For mid-cycle task-boundary re-scans (once the shipment is `active`) or when scanning outside `pre_claim`, use targeted `backlogit_query_sql` queries or a direct untruncated file scan over `{{BACKLOG_DIRECTORY}}/stash.jsonl` (`.backlogit/stash.jsonl` in the installed mirror) filtering for the target shipment, feature, and task IDs and hold keywords (`HOLD:`, `on-hold`, `must not be claimed`, `do not claim`, `HOLD GATE`).
       * Explicitly instruct agents **NOT** to call unfiltered `backlogit_fetch_stash` when `{{BACKLOG_DIRECTORY}}/stash.jsonl` (`.backlogit/stash.jsonl` in the installed mirror) exceeds the 20 KB MCP tool-output inline preview threshold (note: use the literal tool names `backlogit_query_sql` and `backlogit_fetch_stash` in both `.tmpl` and `.md` files rather than unregistered `OP_QUERY_MCP` / `OP_FETCH_STASH_MCP` placeholders so `VerifyWorkspaceMap` renders zero unresolved placeholders), because MCP host preview truncation (`Output too large to read at once...`) is a transport preview cap, not a truncated stash scan, and must not trigger a false `HOLD_SCAN_TRUNCATED` / `HOLD_SCAN_UNKNOWN` halt.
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
| **Elevation of Privilege (Gate Bypass)** | `internal/gates/topology.go` (`active_shipment_invariant`, `shipment_readiness`) | Allowing `topoFixture`'s single-shipment `9-S` (`status: active`) to pass `pre_claim` must not weaken real multi-shipment enforcement: `active_shipment_invariant` blocks whenever any *other* shipment (`id != shipmentID`) is `active` in `queue/`, and `shipment_readiness` blocks whenever any `blocks` predecessor shipment is unshipped or when `predecessor_provenance == "unsequenced"` in a workspace with >1 shipment record. |

### 2. Failure Modes & Backward Compatibility

* **Minimal CLI test fixtures (`topoFixture` in `internal/cli/topology_branch_test.go`)**:
  - `topoFixture` creates a single shipment `.backlogit/queue/9-S.md` (`status: active`) and runs `runTopo(t, ws, "pre_claim")`.
  - Under Unit 1:
    * `active_shipment_invariant` sees only `9-S` (`id == shipmentID`) in `queue/`, so it passes (`status: "pass"`).
    * `shipment_readiness` sees either `dependencies: [8-S]` (`predecessor_provenance: "explicit"`, with `8-S.md` in `archive/` having `archived_status: shipped`) or a single shipment `9-S` in `ws` (`predecessor_provenance: "genesis"`), so it passes (`status: "pass"`).
    * `worktree_topology` sees a single worktree in `ws`, so it passes (`status: "pass"`).
    * Primary blocking token precedence is preserved: `branch_ownership` (`IMPLEMENTATION_BRANCH_MALFORMED`, `BRANCH_MISMATCH`) is evaluated first, `hold_eligibility` (`STASH_HOLD_SCAN_UNAVAILABLE`) outranks `--force`, and `PREDECESSOR_CLOSURE_INCOMPLETE` remains primary when `branch_ownership` and `hold_eligibility` pass.

### 3. Rollback & Recovery Plan

* All 3 units are cleanly isolated (`225.001-T` in `internal/cli/` + `internal/gates/`, `225.002-T` in `internal/shipmentclose/`, `225.003-T` in `templates/` + `.github/` + `.gsd/harness-manifest.yaml`) and can be reverted per-commit or as a whole shipment merge commit.

## Plan Review

* **Review Manifest**: `docs/reviews/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review.md`
* **Attempt 1 (`plan_revision: 1`)**: `PASS` (`multi-agent`) -> `docs/reviews/review-history/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan-review-attempt-01.md`

