---
title: "Dark-Factory Staging-Handoff Autonomy, Clean-Tree Contract Part A & Part B, and Topology/Closure Gate Hardening Plan"
description: "Deliver Clean-Tree Contract Part A & Part B, P-011 stash-reference narrowing, and pre_claim worktree_cleanliness surfacing in internal/gates/, internal/cli/, and internal/docsonlycheck/ (1DBB2469, E148C09C, A851D81B); ClosurePredicateRequirementDoc, terminalBacklogStatuses, and 5 topology/closure unit tests in internal/gates/ and internal/cli/ (0F2780DA); OP_ADD_DEPENDENCY_MCP derivation in internal/verifyworkspace/ (C93F194B); workflow-policies, operational-closure, shipment-reconcile, and pipeline-topology-gate.md alignment (3B15D28F, 1DBB2469, 635D7BAC, A851D81B, E148C09C, 0F2780DA, C93F194B); and Orchestrator, Stage, Ship, and install-harness template/mirror alignment (3B15D28F, 1DBB2469, C93F194B)"
doc_type: plan
date: 2026-10-30
plan_id: "dark-factory-autonomy-and-clean-tree"
artifact_version: 1
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "222-F"
shipment_id: "229-S"
deliberation_path: "docs/decisions/2026-10-30-dark-factory-autonomy-and-clean-tree-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-30-dark-factory-autonomy-and-clean-tree-deliberation.md covering stash entries 3B15D28F, 1DBB2469, 635D7BAC, A851D81B, E148C09C, 0F2780DA, and C93F194B"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/review-history/2026-10-30-dark-factory-autonomy-and-clean-tree-plan-review-attempt-01.md"
  - "updated revision 2 for PR #63 Copilot review threads PRRT_kwDOVWDC_s6yLCWw and PRRT_kwDOVWDC_s6yLCXO: added .gsd/worktree-baseline.json ignore rules (IsIgnoredRuntimeStatePath, .gitignore, and install-harness Step 3.2b) and Part B production capture/reader lifecycle wiring in internal/gates/ and internal/cli/cli.go"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/review-history/2026-10-30-dark-factory-autonomy-and-clean-tree-plan-review-attempt-02.md"
review_manifest: docs/reviews/2026-10-30-dark-factory-autonomy-and-clean-tree-plan-review.md
---

# Implementation Plan: Dark-Factory Staging-Handoff Autonomy, Clean-Tree Contract Part A & Part B, and Topology/Closure Gate Hardening (`229-S` / `222-F`)

## Problem Frame

Seven stash entries (`3B15D28F`, `1DBB2469`, `635D7BAC`, `A851D81B`, `E148C09C`, `0F2780DA`, and `C93F194B`) were deliberated in `docs/decisions/2026-10-30-dark-factory-autonomy-and-clean-tree-deliberation.md` (`CAP-A1`, Batch 1 of 3):

1. **Two-Part Clean-Tree Contract (`1DBB2469`), P-011 Stash-Reference Narrowing (`E148C09C`), and `pre_claim` Cleanliness Surfacing (`A851D81B`)**:
   - **Part A (`1DBB2469`)**: `<backlog_dir>/stash.jsonl`, `.gitignore`, and `.gsd/config.yaml` are always allowed by policy and contract to be dirty at any time; they never block `worktree_cleanliness`, P-011 branch creation, `pipeline-topology`, `docs-only-check` baseline/completion, or P-014 readiness gates, and may be committed alongside agent-owned files.
   - **Part B (`1DBB2469`)**: Dynamic, agent-managed foreign-delta tracker in gitignored `.gsd/worktree-baseline.json` classifying worktree deltas into `owned`, `foreign`, and `allowed` (omitting the three Part A files from exclusion) so foreign operator edits are excluded from agent commits, failing closed with `FOREIGN_FILE_OVERLAP` when both operator and agent modified the same non-Part-A file.
   - **Stash-reference narrowing (`E148C09C`)**: Require `.md` extension under the configured docs root, enforce `DefaultMaxCarryForwardDocBytes = 1 << 20` (1 MiB), and ignore quoted (`"..."`, `'...'`) or negative (`not `, `never `, `do not `) mentions.
   - **`pre_claim` cleanliness surfacing (`A851D81B`)**: Always evaluate and expose `worktree_cleanliness` (including `details.carry_forward_paths` and `details.stash_referenced_paths`) on `pre_claim` results in `internal/cli/cli.go` even when another check blocks.

2. **Closure/Topology Gate Hardening (`0F2780DA`) & `OP_ADD_DEPENDENCY_MCP` Variable Derivation (`C93F194B`)**:
   - Update `ClosurePredicateRequirementDoc` in `internal/gates/closure_contract.go` (+ verbatim skill quotation), align `terminalBacklogStatuses` in `internal/gates/topology.go` to include `cancelled`/`abandoned`/`closed`/`accepted`/`rejected`, document `--force` override of `PREDECESSOR_CLOSURE_INCOMPLETE` in `docs/pipeline-topology-gate.md`, and add the 5 unit tests in `internal/gates/gates_test.go` and `internal/cli/cli_test.go`.
   - Add `"add_dependency": "OP_ADD_DEPENDENCY_MCP"` in `internal/verifyworkspace/verify.go`, document `{{OP_ADD_DEPENDENCY_MCP}}` in `.github/skills/install-harness/SKILL.md`, and use `{{OP_ADD_DEPENDENCY_MCP}}` in `templates/agents/{_ship,_stage}.agent.md.tmpl` and `templates/policies/workflow-policies.md.tmpl`.

3. **Dark-Factory Staging-Handoff Autonomy (`3B15D28F`), P-017 Preflight Parity (`635D7BAC`), and Template/Mirror Step-Number Hygiene (`C93F194B`)**:
   - Reconcile Orchestrator Step 1.5, Stage Step 6, and P-017 so staging PR (`chore/stage-{shipment_id}`) creation, local review readiness verification, P-018 `copilot-review` gate verification, and merge (including P-017 admin fallback when pre-authorized) are explicitly autonomous under `DARK_MODE_ACTIVE` with `merge_approval_pre_authorized: true`.
   - Extend P-017 in `workflow-policies.md(.tmpl)` and `docs/pipeline-topology-gate.md` with the dark-mode activation preflight clause, `DARK_MODE_PREFLIGHT_BLOCKED`, and optional `preflight` field (`635D7BAC`).
   - Reword Ship Role Boundary `Backlog` row, P-021 C5, and `shipment-reconcile` to be step-number-neutral, fix duplicate step `7.` after `7a/7b/7c` in `templates/agents/_ship.agent.md.tmpl`, and reconcile Ship Role Boundary prose between template and mirror (`C93F194B`).

## Requirements & Traceability Matrix

| Requirement ID | Source Stash / Thread | Description | Target Unit |
|---|---|---|---|
| **R1** | `1DBB2469` (Part A & Part B), `E148C09C`, `A851D81B` | Implement Clean-Tree Contract Part A (`.gitignore`, `.gsd/config.yaml`, `<backlog_dir>/stash.jsonl` always allowed in `carryforward.go`, `worktree.go`, and `docsonlycheck.go`), Part B (`.gsd/worktree-baseline.json` foreign-delta tracker + `FOREIGN_FILE_OVERLAP` in `worktree.go`), `.md`-only + `1 MiB` cap + non-quoted/non-negative stash-reference narrowing (`E148C09C`), and `pre_claim` `worktree_cleanliness` evaluation/exposure in `internal/cli/cli.go` (`A851D81B`) | Unit 1 (`222.001-T`) |
| **R2** | `0F2780DA` (Items 1, 2, 4) | Update `ClosurePredicateRequirementDoc` in `internal/gates/closure_contract.go`, align `terminalBacklogStatuses` in `internal/gates/topology.go` to include `cancelled`/`abandoned`/`closed`/`accepted`/`rejected`, and add the 5 unit tests in `internal/gates/gates_test.go` and `internal/cli/cli_test.go` | Unit 2 (`222.002-T`) |
| **R3** | `C93F194B` (Item 5) | Add `"add_dependency": "OP_ADD_DEPENDENCY_MCP"` to `operationVariables` in `internal/verifyworkspace/verify.go` with unit tests in `internal/verifyworkspace/backlog_registry_parity_test.go` | Unit 3 (`222.003-T`) |
| **R4** | `3B15D28F`, `1DBB2469`, `635D7BAC`, `A851D81B`, `E148C09C`, `0F2780DA` (Items 1, 3), `C93F194B` (Items 1, 4, 5) | Update `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, `templates/skills/operational-closure/SKILL.md.tmpl`, `.github/skills/operational-closure/SKILL.md`, `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.github/skills/shipment-reconcile/SKILL.md`, `docs/pipeline-topology-gate.md`, and `.gsd/harness-manifest.yaml` | Unit 4 (`222.004-T`) |
| **R5** | `3B15D28F`, `1DBB2469`, `C93F194B` (Items 1, 2, 3, 5) | Update `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `.github/skills/install-harness/SKILL.md`, and `.gsd/harness-manifest.yaml` | Unit 5 (`222.005-T`) |

## Implementation Units

### Unit 1 (`222.001-T`): Clean-Tree Contract Part A & Part B, Stash-Reference Narrowing, and `pre_claim` Cleanliness Surfacing in `internal/gates/`, `internal/cli/`, and `internal/docsonlycheck/`

* **Source Stash IDs**: `1DBB2469` (Part A & Part B), `E148C09C`, `A851D81B`
* **Size / Complexity**: `M` / `medium` (~1.75 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files Affected**:
  * `.gitignore`
  * `internal/gates/carryforward.go`
  * `internal/gates/worktree.go`
  * `internal/gates/topology.go`
  * `internal/gates/carryforward_test.go`
  * `internal/gates/worktree_test.go`
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
  * `internal/docsonlycheck/docsonlycheck.go`
  * `internal/docsonlycheck/docsonlycheck_test.go`
* **Changes Required**:
  1. **Clean-Tree Contract Part A (`1DBB2469` Part A)**:
     - In `internal/gates/carryforward.go` (`LoadCarryForwardConfig`):
       - Include `.gitignore` and `.gsd/config.yaml` alongside `CarryForwardConfigPath` (`.gsd/carry-forward.yaml`) in the built-in `Files` slice (`[]string{CarryForwardConfigPath, ".gitignore", ".gsd/config.yaml"}`), while `Directories` includes `normalizeDirPrefix(backlogDirPrefix)` (covering `<backlog_dir>/stash.jsonl`).
     - In `internal/gates/worktree.go` (`carryForwardPathSafe`):
       - Apply `pathNoLinks(workspace, rel)` when `rel == ".gitignore"` or `strings.HasPrefix(rel, carryForwardRoot)` so a symlink or reparse point at `.gitignore` or `.gsd/config.yaml` fails closed.
     - In `internal/docsonlycheck/docsonlycheck.go` (`CompletionPhase`):
       - Add helper `isPartAAllowedPath(rel, backlogRoot string) bool` returning `true` for `.gitignore`, `.gsd/config.yaml`, and `<backlogRoot>/stash.jsonl` (case-exact repo-relative POSIX paths).
       - In the `for _, p := range delta` loop in `CompletionPhase`:
         - When `p == ".gitignore"` or `p == ".gsd/config.yaml"`: verify `!linkInPath(repoRoot, p)` and `isRegularEntry(snap.Entries[p])` (if present in `snap.Entries`); when regular/deleted without links, exempt `p` from `NOT_OWNED_PATH` and `DENY_LIST` implementation violations.
         - When `p == backlogRoot+"/stash.jsonl"`: verify `!linkInPath(repoRoot, p)` and (if present in `snap.Entries`) `isRegularEntry(snap.Entries[p])`; when regular/deleted without links, exempt `p` from `BACKLOG_PATH_NOT_LIFECYCLE` whether it was already dirty at baseline or modified during the task.
  2. **Clean-Tree Contract Part B (`1DBB2469` Part B)**:
     - **Ignore Rule & Runtime-State Exclusion (`PRRT_kwDOVWDC_s6yLCWw`)**:
       - Add `.gsd/worktree-baseline.json` to `.gitignore` so `git status --porcelain` ignores the persisted baseline snapshot in clean worktrees.
       - Define `IsIgnoredRuntimeStatePath(rel string) bool` in `internal/gates/worktree.go` (matching `.gsd/worktree-baseline.json` alongside `.gsd/gates/` and runtime state paths) and filter `IsIgnoredRuntimeStatePath` in `WorktreeCleanlinessCheck` (`EvaluateWorktreeCleanliness`), `CaptureWorktreeBaseline`, `ClassifyWorktreeDeltas`, and `internal/docsonlycheck/docsonlycheck.go` so that even if `.gitignore` is absent or bypassed, the topology gate and `docs-only-check` treat `.gsd/worktree-baseline.json` as an ignored tool-managed state file and never report it as worktree dirt.
     - **Snapshot Helpers & Delta Classification (`internal/gates/worktree.go`)**:
       - Define `WorktreeBaselinePath = ".gsd/worktree-baseline.json"`, `WorktreeBaselineSchemaVersion = "1.0.0"`, `TokenForeignFileOverlap = "FOREIGN_FILE_OVERLAP"`, `WorktreeBaselineEntry` (`Path string`, `IndexSHA256 string`, `WorktreeSHA256 string`), `WorktreeBaseline` (`SchemaVersion string`, `ShipmentID string`, `HeadSHA string`, `CapturedAtUTC string`, `ForeignPaths map[string]WorktreeBaselineEntry`), and `WorktreeDeltaClassification` (`Allowed []string`, `Owned []string`, `Foreign []string`, `Overlap []string`).
       - Implement `IsPartAFile(rel, backlogPrefix string) bool` returning `true` for `.gitignore`, `.gsd/config.yaml`, and `<trimmedBacklogPrefix>/stash.jsonl`.
       - Implement `CaptureWorktreeBaseline(workspace, backlogPrefix string) (WorktreeBaseline, error)` (plus shipment-scoped helper as needed) and `LoadWorktreeBaseline(workspace string) (*WorktreeBaseline, error)`:
         - Snapshot dirty worktree paths outside Part A, outside `IsIgnoredRuntimeStatePath`, and outside `<backlogPrefix>/` + `.gsd/carry-forward.yaml` into `ForeignPaths` with their index and working-tree SHA-256 digests, and persist/load `.gsd/worktree-baseline.json` (explicitly omitting the three Part A files and `.gsd/worktree-baseline.json` from `ForeignPaths`).
       - Implement `ClassifyWorktreeDeltas(workspace, backlogPrefix string, baseline *WorktreeBaseline, agentOwnedPaths []string) (WorktreeDeltaClassification, error)`:
         - Classify each dirty path into `Allowed` (Part A files + carry-forward paths + ignored runtime state paths), `Owned` (in `agentOwnedPaths` and not in `baseline.ForeignPaths`), `Foreign` (in `baseline.ForeignPaths` and not in `agentOwnedPaths` with unchanged foreign digest), or `Overlap` (`FOREIGN_FILE_OVERLAP`: a non-Part-A path in `baseline.ForeignPaths` that is also in `agentOwnedPaths` or has its working-tree digest mutated by the agent since baseline capture).
     - **Production Capture Caller & Reader Integration (`PRRT_kwDOVWDC_s6yLCXO`, `internal/gates/topology.go`, `internal/gates/worktree.go`, `internal/cli/cli.go`)**:
       - **Baseline Capture Caller**: During `gsd gate pipeline-topology --phase pre_claim` (when `pre_claim` passes on `main`) and via `gsd gate pipeline-topology --capture-baseline` (or automatic capture at `pre_claim` pass / `post_claim` first entry when `.gsd/worktree-baseline.json` is absent for the active shipment), `FilesystemTopologyReaders` / `runGatePipelineTopology` in `internal/cli/cli.go` calls `CaptureWorktreeBaseline` to persist `.gsd/worktree-baseline.json` recording all pre-existing non-Part-A dirty paths (`foreign_paths` with SHA-256 digests).
       - **Reader Integration & `agentOwnedPaths` Supply**: Implement `WorktreeBaselineReader` (`WorktreeBaseline() (*WorktreeBaseline, []string, error)`) on `FilesystemTopologyReaders` in `internal/gates/topology.go` / `internal/gates/worktree.go` (reading `.gsd/worktree-baseline.json` and deriving `agentOwnedPaths` from the active shipment's declared task target files in `<backlog_dir>/queue/*.md` plus optional `--owned-path` CLI flags in `runGatePipelineTopology`), and wire `EvaluateWorktreeCleanliness` (`WorktreeCleanlinessCheck`) during `pre_claim`, `post_claim`, and `lifecycle` phases to:
         - classify unchanged baseline paths as `foreign` (`details["foreign_excluded_paths"]`, excluded from agent commits and non-blocking for cleanliness when disjoint from `agentOwnedPaths`), and
         - fail closed with `FOREIGN_FILE_OVERLAP` when any path in `foreign_paths` also appears in `agentOwnedPaths` or has its working-tree digest mutated by the agent since baseline capture.
  3. **P-011 Stash-Reference Narrowing (`E148C09C`)**:
     - In `internal/gates/worktree.go` and `internal/gates/carryforward.go`:
       - Define `DefaultMaxCarryForwardDocBytes = 1 << 20` (1 MiB) and `ResolveDocsRoot(workspace string) string` (reading `docs.root` from `.gsd/config.yaml` when valid, defaulting to `"docs"`).
       - Update `stashDocCandidate(workspace string, e WorktreeEntry)`:
         - Require `e.Path` to be under `<docsRoot>/`, have `.md` extension (`strings.HasSuffix(strings.ToLower(e.Path), ".md")`), pass `pathNoLinks(workspace, e.Path)`, and be a regular file with `info.Size() <= DefaultMaxCarryForwardDocBytes`.
       - Update `StashReferencedPaths(candidates []string)` in `internal/gates/worktree.go`:
         - Ignore tokens enclosed in double or single quotes (`"docs/x.md"`, `'docs/x.md'`) while still accepting unquoted, backtick-delimited (`` `docs/x.md` ``), and parenthesized (`(docs/x.md)`) whole tokens.
         - Ignore negative mentions where the token is immediately preceded on the same clause/line by a negation phrase (`not `, `never `, `do not `, `don't `, `neither `, `nor `, `without `, `except `, case-insensitively).
  4. **Expose `worktree_cleanliness` on `pre_claim` and wire cleanliness evaluation across `pre_claim`, `post_claim`, and `lifecycle` (`A851D81B`, `1DBB2469` Part B)**:
     - In `internal/cli/cli.go` (`runGatePipelineTopology`, at the end of the `phase == "pre_claim"` block after `branch_ownership`, `hold_eligibility`, and `backlog_state` so primary blocking token precedence is `branch_ownership -> hold_eligibility -> backlog_state -> worktree_cleanliness`, with `STASH_HOLD_SCAN_UNAVAILABLE` retaining highest override priority, and in `post_claim` / `lifecycle`):
       - Evaluate `wc := gates.WorktreeCleanlinessCheck(workspace, &gates.FilesystemTopologyReaders{Workspace: workspace, BacklogPrefix: backlogPrefix, ShipmentID: shipment, OwnedPaths: ownedPaths})`, append `wcMap` (with `name`, `status`, `token`, `message`, `details`) to `checks`, and set `payload["worktree_cleanliness"] = wcMap` on the JSON payload even when `branch_ownership`, `hold_eligibility`, or `backlog_state` blocks. If `wc.Status == "blocked"`, append `blockingCheck{"worktree_cleanliness", wc.Token, wc.Message}` to `blocking`.
       - In `internal/cli/cli_test.go`, update `TestGatePipelineTopologyPreClaimBlocksOnPredecessorClosureIncomplete` (L468–500) to `git add` + `git commit` the `docs/closure/8-S-8-F-post-merge-closure.md` fixture updates in the test repo so the final pass assertion is evaluated on a clean worktree.
* **Acceptance Criteria**:
  * Part A files (`.gitignore`, `.gsd/config.yaml`, `<backlog_dir>/stash.jsonl`) pass `WorktreeCleanlinessCheck` (`CARRY_FORWARD_ELIGIBLE`) and `docsonlycheck.CompletionPhase` without blocking.
  * Capturing `.gsd/worktree-baseline.json` in an otherwise clean worktree leaves `EvaluateWorktreeCleanliness` (`WorktreeCleanlinessCheck`) and `git status --porcelain` clean (`status: "pass"`), and `IsIgnoredRuntimeStatePath` ensures `.gsd/worktree-baseline.json` is never reported as worktree dirt even if `.gitignore` is absent or bypassed.
  * Part B `CaptureWorktreeBaseline`, `FilesystemTopologyReaders.WorktreeBaseline()`, and `ClassifyWorktreeDeltas` omit Part A files from `ForeignPaths`, classify unchanged foreign operator files as `Foreign` (`details["foreign_excluded_paths"]`), and fail closed with `FOREIGN_FILE_OVERLAP` when any path in `foreign_paths` also appears in `agentOwnedPaths` or has its working-tree digest mutated by the agent since baseline capture.
  * CLI integration tests in `internal/cli/cli_test.go` and `internal/gates/worktree_test.go` verify (i) end-to-end baseline capture at `pre_claim` + foreign-file exclusion during `lifecycle`, and (ii) CLI exit 1 with `FOREIGN_FILE_OVERLAP` when an agent-owned path overlaps or mutates a baseline foreign path.
  * `stashDocCandidate` and `StashReferencedPaths` reject non-`.md` files, files `> DefaultMaxCarryForwardDocBytes`, quoted mentions, and negative (`not `, `never `, `do not `) mentions.
  * `gsd gate pipeline-topology --mode agent --shipment <id> --phase pre_claim --json` includes `worktree_cleanliness` (with `details.carry_forward_paths` and `details.stash_referenced_paths`) even when blocked by a later check.
* **Verification**:
  * `go test -v ./internal/gates/... ./internal/docsonlycheck/... ./internal/cli/...`

### Unit 2 (`222.002-T`): `ClosurePredicateRequirementDoc`, `terminalBacklogStatuses`, and 5 Topology/Closure Unit Tests in `internal/gates/` and `internal/cli/`

* **Source Stash IDs**: `0F2780DA` (Items 1, 2, 4)
* **Size / Complexity**: `M` / `low` (~1.25 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `222.001-T`
* **Files Affected**:
  * `internal/gates/closure_contract.go`
  * `internal/gates/topology.go`
  * `internal/gates/gates_test.go`
  * `internal/cli/cli_test.go`
* **Changes Required**:
  1. **Update `ClosurePredicateRequirementDoc` in `internal/gates/closure_contract.go` (`0F2780DA` item 1)**:
     - Set `ClosurePredicateRequirementDoc` to:
       `"a closure artifact is accepted only when its frontmatter carries a compaction_status (or legacy compaction) of done or degraded AND a closure_status of READY (with no open or malformed conditions if conditions is present), or of READY_WITH_CONDITIONS with a non-empty conditions list in which every entry is a mapping with a non-empty condition string (or legacy description), satisfied: true (the literal boolean), a non-empty evidence reference, and, if due_utc is present, a quoted UTC ISO-8601 timestamp ending in Z"`
  2. **Align `terminalBacklogStatuses` in `internal/gates/topology.go` (`0F2780DA` item 2)**:
     - Update `terminalBacklogStatuses` in `internal/gates/topology.go` to include `"cancelled": true, "abandoned": true, "closed": true, "accepted": true, "rejected": true` alongside `"done": true, "shipped": true, "completed": true, "harvested": true, "archived": true`.
  3. **Add the 5 unit tests in `internal/gates/gates_test.go` and `internal/cli/cli_test.go` (`0F2780DA` item 4)**:
     - (1) CLI `perr != nil` (unreadable/malformed shipment record in `queue/<id>.md`) branch in `internal/cli/cli_test.go`;
     - (2) legacy date-prefixed closure filename (`2026-10-01-100-S-feature-closure.md`) evaluated by `EvaluatePredecessorClosureComplete`;
     - (3) multiple canonical closures for the same predecessor where one is complete (`READY`) and one is incomplete (`READY_WITH_CONDITIONS` with `satisfied: false`);
     - (4) `conditions` present as a non-list under `closure_status: "READY"` in `ClosureArtifactComplete`;
     - (5) `branch_ownership` (`IMPLEMENTATION_BRANCH_MALFORMED`) blocking together with `backlog_state` (`PREDECESSOR_CLOSURE_INCOMPLETE`) at `pre_claim`, verifying primary token ordering in `internal/cli/cli_test.go`.
* **Acceptance Criteria**:
  * All 5 unit tests and existing `internal/gates/...` and `internal/cli/...` suites pass.
  * Cancelled/abandoned/closed closure-condition tasks in `queue/` are treated as terminal by `backlogItemUnresolved`.
* **Verification**:
  * `go test -v ./internal/gates/... ./internal/cli/...`

### Unit 3 (`222.003-T`): `OP_ADD_DEPENDENCY_MCP` Variable Derivation in `internal/verifyworkspace/`

* **Source Stash IDs**: `C93F194B` (Item 5)
* **Size / Complexity**: `M` / `low` (~1.0 hour)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `222.002-T`
* **Files Affected**:
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/backlog_registry_parity_test.go`
* **Changes Required**:
  1. In `internal/verifyworkspace/verify.go` (`operationVariables` map):
     - Add `"add_dependency": "OP_ADD_DEPENDENCY_MCP"` so `deriveTemplateVariables` (in `verify.go`) and `registryScopedVariables` (in `toolscope.go`) derive `OP_ADD_DEPENDENCY_MCP` from `operations.add_dependency.mcp_tool` in the active backlog registry (`backlogit_add_dependency` for `backlogit`, `""` for `backlog-md`).
  2. In `internal/verifyworkspace/backlog_registry_parity_test.go`:
     - Add unit test verifying `operationVariables["add_dependency"] == "OP_ADD_DEPENDENCY_MCP"` and asserting that `deriveTemplateVariables` / `registryScopedVariables` populates `OP_ADD_DEPENDENCY_MCP: "backlogit_add_dependency"` for the dogfood workspace.
* **Acceptance Criteria**:
  * `deriveTemplateVariables` / `registryScopedVariables` resolves `{{OP_ADD_DEPENDENCY_MCP}}` to `backlogit_add_dependency` when `backlogit` is active, and `go test ./internal/verifyworkspace/...` passes.
* **Verification**:
  * `go test -v ./internal/verifyworkspace/...`

### Unit 4 (`222.004-T`): Workflow Policies, Operational-Closure, Shipment-Reconcile, and `pipeline-topology-gate.md` Alignment

* **Source Stash IDs**: `3B15D28F`, `1DBB2469`, `635D7BAC`, `A851D81B`, `E148C09C`, `0F2780DA` (Items 1, 3), `C93F194B` (Items 1, 4, 5)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:none` (templates, `.github/` mirrors, `docs/pipeline-topology-gate.md`, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `222.001-T`, `222.002-T`, `222.003-T`
* **Files Affected**:
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `templates/skills/operational-closure/SKILL.md.tmpl`
  * `.github/skills/operational-closure/SKILL.md`
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl`
  * `.github/skills/shipment-reconcile/SKILL.md`
  * `docs/pipeline-topology-gate.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/policies/workflow-policies.md.tmpl` & `.github/policies/workflow-policies.md`**:
     - **P-010 & P-021 C5 (`C93F194B` items 1 & 5)**:
       - In P-010 (`Ship MAY`), replace literal `backlogit_add_dependency` in `templates/policies/workflow-policies.md.tmpl` with `{{OP_ADD_DEPENDENCY_MCP}}` (resolved to `backlogit_add_dependency` in `.github/policies/workflow-policies.md`).
       - In P-021 C5, replace hardcoded step numbers (`"pre-merge Step 9 / post-merge Step 6"`, `"post-merge Step 7"`) with step-number-neutral phrasing (`"the pre-merge PR-lifecycle or post-merge operational-closure follow-up-stash step"`, `"the post-merge source-artifact cleanup step"`).
     - **P-011 (`1DBB2469` Part A & Part B, `E148C09C`, `A851D81B`)**:
       - Document the Two-Part Clean-Tree Contract: Part A always-allowed files (`{{BACKLOG_DIRECTORY}}/stash.jsonl`, `.gitignore`, `.gsd/config.yaml`) and Part B dynamic foreign-delta tracker in `.gsd/worktree-baseline.json` (`owned`/`foreign`/`allowed` classification, omitting Part A files from exclusion, and failing closed with `FOREIGN_FILE_OVERLAP` on overlap).
       - Update companion-document qualification rules (`E148C09C`): require `.md` extension under the configured docs root, enforce `DefaultMaxCarryForwardDocBytes` (`1 MiB`) size cap, and ignore quoted (`"..."`, `'...'`) or negative (`not `, `never `, `do not `) mentions.
       - Note that `pre_claim` always exposes the evaluated `worktree_cleanliness` result even when blocked by another check (`A851D81B`).
     - **P-017 (`3B15D28F`, `635D7BAC`)**:
       - Add the dark-mode activation preflight clause (scope-head `pre_claim` probe before `DARK_MODE_ACTIVE` is recorded), the `DARK_MODE_PREFLIGHT_BLOCKED` stop condition and visibility event token, and the optional `preflight` field in the activation contract (`635D7BAC`).
       - Explicitly state that when `DARK_MODE_ACTIVE` is in effect with `merge_approval_pre_authorized: true`, staging PR (`chore/stage-{shipment_id}`) creation, local review readiness verification (P-014), P-018 `copilot-review` gate verification, and merge (including P-017 admin fallback when pre-authorized) are autonomous (`3B15D28F`).
  2. **`templates/skills/operational-closure/SKILL.md.tmpl` & `.github/skills/operational-closure/SKILL.md` (`0F2780DA` item 1)**:
     - Update the verbatim quotation of `ClosurePredicateRequirementDoc` to match `internal/gates/closure_contract.go` byte for byte.
  3. **`templates/skills/shipment-reconcile/SKILL.md.tmpl` & `.github/skills/shipment-reconcile/SKILL.md` (`C93F194B` item 4)**:
     - Make references to Ship's closure step numbering-neutral (`"Ship post-merge closure"` instead of `"Ship Step 6"`).
  4. **`docs/pipeline-topology-gate.md` (`635D7BAC`, `A851D81B`, `E148C09C`, `0F2780DA` item 3, `1DBB2469`)**:
     - Document Part A always-allowed files and Part B `.gsd/worktree-baseline.json` + `FOREIGN_FILE_OVERLAP` (`1DBB2469`), `.md`-only + `1 MiB` size cap + non-quoted/non-negative companion-doc references (`E148C09C`), `pre_claim` always exposing `worktree_cleanliness` even when another check blocks (`A851D81B`), P-017 dark-mode activation preflight (`DARK_MODE_PREFLIGHT_BLOCKED`, `635D7BAC`), and `--force` audited override of `PREDECESSOR_CLOSURE_INCOMPLETE` (`0F2780DA` item 3).
  5. **`.gsd/harness-manifest.yaml`**:
     - Refresh LF-normalized SHA-256 checksums (and `OP_ADD_DEPENDENCY_MCP` in `variables_used` where applicable) for `.github/policies/workflow-policies.md`, `.github/skills/operational-closure/SKILL.md`, and `.github/skills/shipment-reconcile/SKILL.md`.
* **Acceptance Criteria**:
  * All modified template/mirror pairs are in exact parity and `.gsd/harness-manifest.yaml` checksums match LF-normalized bytes.
  * `operational-closure` verbatim quotation matches `gates.ClosurePredicateRequirementDoc`.
* **Verification**:
  * `go test -v ./internal/verifyworkspace/... ./internal/checkpoint/...`

### Unit 5 (`222.005-T`): Orchestrator, Stage, Ship, and `install-harness` Template & Mirror Alignment (`3B15D28F`, `1DBB2469`, `C93F194B`) and Manifest Checksum Refresh

* **Source Stash IDs**: `3B15D28F`, `1DBB2469`, `C93F194B` (Items 1, 2, 3, 5)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:none` (agent templates, `.github/` mirrors, `.github/skills/install-harness/SKILL.md`, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `222.003-T`, `222.004-T`
* **Files Affected**:
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `.github/skills/install-harness/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/agents/_orchestrator.agent.md.tmpl` & `.github/agents/_orchestrator.agent.md` (`3B15D28F`, `1DBB2469`)**:
     - Reconcile Step 1.5 (`Staging Artifact Merge Gate`) with P-017 so that when `DARK_MODE_ACTIVE` is active with `merge_approval_pre_authorized: true`, staging branch (`chore/stage-{shipment_id}`) creation, staging commit (including Part A allowed files and excluding Part B foreign files), PR creation, current-HEAD local review readiness verification (P-014), P-018 `copilot-review` gate verification, and merge (`--merge` per P-009, or `--admin --merge` under P-017 admin fallback when pre-authorized for `REQUIRED_REVIEW_BLOCK`) execute autonomously without waiting for manual operator-only publication.
  2. **`templates/agents/_stage.agent.md.tmpl` & `.github/agents/_stage.agent.md` (`3B15D28F`, `1DBB2469`, `E148C09C`, `C93F194B` item 5)**:
     - Update Stash Commit Guidance (P-011 carry-forward) and Step 6 handoff wording for Part A & Part B (`1DBB2469`), `.md`-only + `1 MiB` cap + non-quoted/non-negative companion-doc references (`E148C09C`), and autonomous Step 1.5 staging-PR publication under `DARK_MODE_ACTIVE` (`3B15D28F`).
     - Replace literal `backlogit_add_dependency` in `templates/agents/_stage.agent.md.tmpl` Step 5.5 item 4a.b with `{{OP_ADD_DEPENDENCY_MCP}}` (`C93F194B` item 5).
  3. **`templates/agents/_ship.agent.md.tmpl` & `.github/agents/_ship.agent.md` (`C93F194B` items 1, 2, 3, 5, `1DBB2469`)**:
     - Make the Ship Role Boundary `Backlog` row and P-021 C5 clause step-number-neutral (`C93F194B` item 1).
     - Fix duplicate step `7.` after `7a/7b/7c` in `templates/agents/_ship.agent.md.tmpl` Step 5 by renumbering subsequent steps cleanly (`C93F194B` item 2).
     - Reconcile Ship Role Boundary prose between template and mirror (`close shipments (single-artifact safe-close)`, `edit planning fields (scope, acceptance criteria)`, `Documentation / Knowledge` row, and P-010 self-check paragraph, `C93F194B` item 3).
     - Replace literal `backlogit_add_dependency` in `templates/agents/_ship.agent.md.tmpl` with `{{OP_ADD_DEPENDENCY_MCP}}` (`C93F194B` item 5).
     - Reference Part A always-allowed files and Part B `.gsd/worktree-baseline.json` + `FOREIGN_FILE_OVERLAP` in P-011 branch-creation and commit-staging guidance (`1DBB2469`).
  4. **`.github/skills/install-harness/SKILL.md` & `.gsd/harness-manifest.yaml` (`C93F194B` item 5, `1DBB2469` Part B)**:
     - Add `| {{OP_ADD_DEPENDENCY_MCP}} | Registry operations.add_dependency.mcp_tool | backlogit_add_dependency | _(empty string)_ |` to the operation variable resolution table in `.github/skills/install-harness/SKILL.md`.
     - Document `.gsd/worktree-baseline.json` in `.github/skills/install-harness/SKILL.md` Step 3.2b (`Update .gitignore`) target-workspace `.gitignore` entries so installed workspaces ignore the Part B foreign-delta baseline file.
     - Add `OP_ADD_DEPENDENCY_MCP: backlogit_add_dependency` to `variables_used` in `.gsd/harness-manifest.yaml` and refresh LF-normalized SHA-256 checksums for `.github/agents/_orchestrator.agent.md`, `.github/agents/_stage.agent.md`, `.github/agents/_ship.agent.md`, and `.github/skills/install-harness/SKILL.md`.
* **Acceptance Criteria**:
  * `.\gsd.exe verify-workspace --workspace . --json` exits 0 with 0 blockers and 0 checksum drift.
  * `go test ./...` passes across all packages.
* **Verification**:
  * `.\gsd.exe verify-workspace --workspace . --json`
  * `go test ./...`

## Plan Hardening (`P-006`)

Because this plan modifies `internal/gates/`, `internal/docsonlycheck/`, `internal/verifyworkspace/`, `internal/cli/`, `workflow-policies.md(.tmpl)`, two skills (`operational-closure`, `shipment-reconcile`), and all three pipeline agents (`_orchestrator`, `_stage`, `_ship`), `requires_plan_hardening: "yes"` applies. Pre-mortem failure modes and embedded mitigations:

* **FM-1 (Existing `worktree_test.go` and `carryforward_test.go` assertions on built-in `CarryForwardFiles`)**:
  * *Risk*: Existing tests in `internal/gates/carryforward_test.go` and `internal/gates/worktree_test.go` may assert exact slices for `CarryForwardConfig.Files` or test dirty `.gsd/config.yaml` behavior under committed `carry-forward.yaml`.
  * *Mitigation (embedded in Unit 1)*: Audit and update `internal/gates/carryforward_test.go` and `internal/gates/worktree_test.go` alongside `LoadCarryForwardConfig` so built-in `Files` (`[".gsd/carry-forward.yaml", ".gitignore", ".gsd/config.yaml"]`) and Part A/B tests are consistent, while preserving the security invariant that trust-bearing denylist paths (`.gsd/backlog-registry.yaml`, `.gsd/stage-worktree-marker.yaml`, `.gsd/gates/`) remain blocked.
* **FM-2 (`ClosurePredicateRequirementDoc` verbatim quotation parity across Go code and `operational-closure` skill)**:
  * *Risk*: Tests in `internal/verifyworkspace/` or `internal/gates/` compare `gates.ClosurePredicateRequirementDoc` against `templates/skills/operational-closure/SKILL.md.tmpl` and `.github/skills/operational-closure/SKILL.md`.
  * *Mitigation (embedded in Units 2 & 4)*: Check whether any Go test in `internal/gates/` or `internal/verifyworkspace/` asserts the exact string in `operational-closure/SKILL.md` during Unit 2; ensure both the Go constant and the skill quotation match byte-for-byte.
* **FM-3 (Existing contract tests in `internal/verifyworkspace/` pinning substrings in `_ship.agent.md`, `_stage.agent.md`, `_orchestrator.agent.md`, `shipment-reconcile/SKILL.md`, and `workflow-policies.md`)**:
  * *Risk*: Contract tests in `internal/verifyworkspace/` (including `TestCarryForwardPolicyAndShipWordingParity` in `internal/verifyworkspace/carryforward_test.go`, which pins `".gsd/carry-forward.yaml"`, `"committed `HEAD` copy"`, `"builtin-fallback"`, `"carry_forward_source"`, and `"MUST name every carried path"`) pin specific phrases or section headings in agent/skill/policy templates and mirrors.
  * *Mitigation (embedded in Units 3, 4, 5)*: Preserve all pinned marker blocks and required contract phrases (including the five `TestCarryForwardPolicyAndShipWordingParity` substrings) intact when expanding P-011, making step references numbering-neutral, and reconciling Role Boundary tables; add `OP_ADD_DEPENDENCY_MCP: backlogit_add_dependency` to `.gsd/harness-manifest.yaml` `variables_used` in Unit 4 (`222.004-T`) when `workflow-policies.md.tmpl` first consumes `{{OP_ADD_DEPENDENCY_MCP}}`, and refresh `.gsd/harness-manifest.yaml` LF-normalized SHA-256 checksums in each unit (`222.004-T` and `222.005-T`) that modifies a manifest-tracked mirror.

## Dependency Graph & Execution Order

* `222.001-T` (Unit 1: Clean-Tree Contract Part A & Part B, Stash-Reference Narrowing, and `pre_claim` Cleanliness Surfacing) — root task (`harness-surface:harness-architect`).
* `222.002-T` (Unit 2: `ClosurePredicateRequirementDoc`, `terminalBacklogStatuses`, and 5 Topology/Closure Unit Tests) — depends on `222.001-T` (`harness-surface:harness-architect`).
* `222.003-T` (Unit 3: `OP_ADD_DEPENDENCY_MCP` Variable Derivation in `internal/verifyworkspace/`) — depends on `222.002-T` (`harness-surface:harness-architect`).
* `222.004-T` (Unit 4: Workflow Policies, Operational-Closure, Shipment-Reconcile, and `pipeline-topology-gate.md` Alignment) — depends on `222.001-T`, `222.002-T`, `222.003-T` (`harness-surface:none`).
* `222.005-T` (Unit 5: Orchestrator, Stage, Ship, and `install-harness` Template & Mirror Alignment and Manifest Checksum Refresh) — depends on `222.003-T`, `222.004-T` (`harness-surface:none`).

## Plan Review

* **Manifest**: `docs/reviews/2026-10-30-dark-factory-autonomy-and-clean-tree-plan-review.md`
* **Attempt 1 Artifact**: `docs/reviews/review-history/2026-10-30-dark-factory-autonomy-and-clean-tree-plan-review-attempt-01.md`
* **Attempt 2 Artifact**: `docs/reviews/review-history/2026-10-30-dark-factory-autonomy-and-clean-tree-plan-review-attempt-02.md`
* `dispatch_mode: multi-agent`
* `decision: PASS`
* **Persona Verdicts**:
  * Architecture Strategist (`gpt-6.1-sol` anchor route): `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)
  * Security Lens Reviewer: `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)
  * Scope Boundary Auditor: `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)
  * Constitution Reviewer: `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`)

