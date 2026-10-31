---
title: "Deliberation: Dark-Factory Staging-Handoff Autonomy, Clean-Tree Contract Part A & Part B, and Topology/Closure Gate Hardening"
description: "Stage deliberation (P-021 C5/C6) for stash entries 3B15D28F, 1DBB2469, 635D7BAC, A851D81B, E148C09C, 0F2780DA, and C93F194B into Feature 222-F / Shipment 229-S (CAP-A1, Batch 1 of 3)"
doc_type: deliberation
date: 2026-10-30
status: decided
agent: stage
stash_entries:
  - "3B15D28F"
  - "1DBB2469"
  - "635D7BAC"
  - "A851D81B"
  - "E148C09C"
  - "0F2780DA"
  - "C93F194B"
requires_plan_hardening: "yes"
---

# Deliberation: Dark-Factory Staging-Handoff Autonomy, Clean-Tree Contract Part A & Part B, and Topology/Closure Gate Hardening (`229-S` / `222-F`)

## 1. Problem Frame

Batch 1 of 3 (`CAP-A1`) addresses seven tightly coupled stash entries spanning `internal/gates/`, `internal/docsonlycheck/`, `internal/verifyworkspace/`, `internal/cli/`, core agent/skill/policy templates (`templates/`), dogfood installed mirrors (`.github/`), and `docs/pipeline-topology-gate.md`:

1. **Dark-Factory Staging-Handoff Autonomy & P-017 Activation Preflight Parity (`3B15D28F`, `635D7BAC`)**:
   - **Staging-PR publication conflict (`3B15D28F`, Operator Intake, `high`/`bug`)**: P-017 (Dark Factory Autonomy Contract) pre-authorizes autonomous Stage -> Ship execution and scoped PR merges when `DARK_MODE_ACTIVE` is present with `merge_approval_pre_authorized: true`. However, the installed staging-handoff instructions in `templates/agents/_orchestrator.agent.md.tmpl` (Step 1.5), `.github/agents/_orchestrator.agent.md` (Step 1.5), `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, and `templates/policies/workflow-policies.md.tmpl` / `.github/policies/workflow-policies.md` still state "wait for operator-approved merge" or imply operator-only publication on `chore/stage-{shipment_id}` staging PRs without carving out autonomous execution under `DARK_MODE_ACTIVE` (`merge_approval_pre_authorized: true`).
   - **P-017 Activation Preflight Parity (`635D7BAC`, DSE from `209-S` / `202-F`)**: Shipment `209-S` delivered the dark-mode activation preflight probe (`gsd gate pipeline-topology --mode agent --shipment <head_id> --phase pre_claim --json`) and `DARK_MODE_PREFLIGHT_BLOCKED` stop token in `_orchestrator.agent.md(.tmpl)` and `feature-flow-dark.prompt.md(.tmpl)`, but deferred updating `templates/policies/workflow-policies.md.tmpl` (+ mirror) and `docs/pipeline-topology-gate.md` under P-021 C1.

2. **Two-Part Clean-Tree Contract, Stash-Reference Narrowing, and `pre_claim` Cleanliness Surfacing (`1DBB2469`, `E148C09C`, `A851D81B`)**:
   - **Clean-Tree Contract Part A (`1DBB2469` Part A, Operator Intake, `high`/`feature`)**: Operators routinely edit `<backlog_dir>/stash.jsonl` (`.backlogit/stash.jsonl` or `.backlog/stash.jsonl`), `.gitignore`, and `.gsd/config.yaml` during Stage/Ship runs. By policy and contract, these three files MUST ALWAYS be allowed to be dirty at any time: they must never block `worktree_cleanliness` (`internal/gates/worktree.go`, `internal/gates/carryforward.go`), P-011 branch creation, `pipeline-topology`, `docs-only-check` baseline/completion (`internal/docsonlycheck/docsonlycheck.go`, including the defer-capture sequence and `BACKLOG_PATH_NOT_LIFECYCLE`), or P-014 readiness gates, and may be committed alongside agent-owned files.
   - **Clean-Tree Contract Part B (`1DBB2469` Part B)**: Every OTHER file added or modified outside the current Stage/Ship operation must be tracked via a dynamic, agent-managed foreign-delta tracker (gitignored `.gsd/worktree-baseline.json`) and classified by the topology gate into `owned` / `foreign` / `allowed` (explicitly omitting the three Part A files from exclusion) so foreign operator edits are excluded from agent commits, while failing closed (`FOREIGN_FILE_OVERLAP`) when both operator and agent modified the same non-Part-A file.
   - **P-011 Stash-Reference Narrowing (`E148C09C`, DSE from `210-S` / `203-F`)**: Narrow what counts as a stash-referenced companion document in `internal/gates/worktree.go` and `internal/gates/carryforward.go`: require `.md` extension under the configured docs root, enforce a bounded file size cap (`DefaultMaxCarryForwardDocBytes = 1 << 20`, 1 MiB), and ignore quoted (`"docs/x.md"`, `'docs/x.md'`) or negative (`not `, `never `, `do not `) mentions.
   - **Expose `worktree_cleanliness` on blocked `pre_claim` results (`A851D81B`, DSE from `210-S` / `203-F`)**: Ensure `gsd gate pipeline-topology --phase pre_claim --json` always evaluates and exposes the `worktree_cleanliness` check (including `details.carry_forward_paths` and `details.stash_referenced_paths`) in `checks` and top-level `worktree_cleanliness` even when `pre_claim` is blocked by another check (`hold_eligibility`, `backlog_state`, or `branch_ownership`).

3. **Topology/Closure Gate Hardening & Template/Mirror Step-Reference Hygiene (`0F2780DA`, `C93F194B`, DSEs from `227-S` / `220-F`)**:
   - **Go Gate & Closure Contract Follow-Ups (`0F2780DA`)**:
     1. Update `ClosurePredicateRequirementDoc` in `internal/gates/closure_contract.go` and its verbatim quotation in `templates/skills/operational-closure/SKILL.md.tmpl` and `.github/skills/operational-closure/SKILL.md` to reflect the `220.001-T` rules (non-empty `condition` or legacy `description`, quoted UTC `Z` `due_utc` when present, and no open/malformed conditions under `READY`).
     2. Align `terminalBacklogStatuses` in `internal/gates/topology.go` to include `cancelled`, `abandoned`, `closed`, `accepted`, and `rejected`.
     3. Document in `docs/pipeline-topology-gate.md` that `gsd gate pipeline-topology --force` (operator-only) can override a `PREDECESSOR_CLOSURE_INCOMPLETE` block (audited in `.gsd/gates/pipeline-topology-force.jsonl`).
     4. Add the 5 unit tests in `internal/gates/gates_test.go` and `internal/cli/cli_test.go` (unreadable shipment record `perr != nil`, legacy date-prefixed closure filename, multiple canonical closures where one is incomplete, `conditions` as non-list under `READY`, and `branch_ownership` blocking together with `backlog_state`).
   - **Template Integrity & `OP_ADD_DEPENDENCY_MCP` Follow-Ups (`C93F194B`)**:
     1. Reword the Ship Role Boundary `Backlog` row and P-021 C5 clause in `.github/agents/_ship.agent.md`, `templates/agents/_ship.agent.md.tmpl`, and `workflow-policies.md(.tmpl)` to be step-number-neutral.
     2. Fix duplicate step number `7.` after `7a/7b/7c` in `templates/agents/_ship.agent.md.tmpl`.
     3. Reconcile Ship Role Boundary prose between template and mirror (`close shipments (single-artifact safe-close)`, `edit planning fields (scope, acceptance criteria)`, `Documentation / Knowledge` row, and P-010 self-check paragraph).
     4. Make `templates/skills/shipment-reconcile/SKILL.md.tmpl` and `.github/skills/shipment-reconcile/SKILL.md` step-number-neutral when referring to Ship post-merge closure.
     5. Add `"add_dependency": "OP_ADD_DEPENDENCY_MCP"` to `operationVariables` in `internal/verifyworkspace/verify.go`, document `{{OP_ADD_DEPENDENCY_MCP}}` in `.github/skills/install-harness/SKILL.md`, and use `{{OP_ADD_DEPENDENCY_MCP}}` in `templates/agents/{_ship,_stage}.agent.md.tmpl` and `templates/policies/workflow-policies.md.tmpl`.

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Marker | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Source Ref |
|---|---|---|---|---|---|---|---|
| `3B15D28F` | `bug` / `high` | Operator Intake | `N/A` | `N/A` | `N/A` | `N/A` | Operator intake during dark-factory run (2026-10-30) |
| `1DBB2469` | `feature` / `high` | Operator Intake | `N/A` | `N/A` | `N/A` | `N/A` | Operator two-part clean-tree contract specification (2026-10-23) |
| `635D7BAC` | `task` / `medium` | `DEFERRED SCOPE EXPANSION` | `202.002-T` | `202-F` | `209-S` | `#514` (reconciled) | `N/A` (pre-PR local review finding; no late thread surfaced) |
| `A851D81B` | `task` / `medium` | `DEFERRED SCOPE EXPANSION` | `203.006-T`, `203.001-T` | `203-F` | `210-S` | `#516` | `PRRT_kwDORzpWpM6rubJ7`, `PRRT_kwDORzpWpM6rubKR` (Copilot review `5499300196`, comments `4255148736`, `4255148778`) |
| `E148C09C` | `feature` / `medium` | `DEFERRED SCOPE EXPANSION` | `203.001-T`..`203.003-T` | `203-F` | `210-S` | `#516` (reconciled) | `N/A` (pre-PR local Security Reviewer P2 finding; no late thread surfaced) |
| `0F2780DA` | `task` / `low` | `DEFERRED SCOPE EXPANSION` | `220.001-T` | `220-F` | `227-S` | `#59` (`7340aee`, reconciled) | `N/A` (pre-PR local review finding; no late thread surfaced) |
| `C93F194B` | `task` / `low` | `DEFERRED SCOPE EXPANSION` | `220.003-T`..`220.005-T` | `220-F` | `227-S` | `#59` (`7340aee`, reconciled) | `N/A` (pre-PR local Template Integrity Reviewer finding; no late thread surfaced) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional full-corpus scan across `.backlogit/stash.jsonl` and `.backlogit/archive/stash.jsonl` for all 5 DSEs (`635D7BAC`, `A851D81B`, `E148C09C`, `0F2780DA`, `C93F194B`) and the 2 operator intake entries (`3B15D28F`, `1DBB2469`):

* **Outcome**: **CLEAN DUPLICATE SCAN** across all 7 entries. Each expansion and operator intake entry resolves to a single unique stash entry ID with zero duplicate active or archived records. Near-neighbor `3C339DBD` (wiring `WorktreeCleanlinessCheck` into `runGatePipelineTopology`) is distinct andbelongs to a later batch, though our `A851D81B` implementation wires `WorktreeCleanlinessCheck` into `runGatePipelineTopology` `pre_claim` so `worktree_cleanliness` is always evaluated and exposed on `pre_claim` results.

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Inspected Ship-owned closure and compound records for every DSE carrying `N/A` in any source-ref field and updated the entries in place via `backlogit_stash_edit`:

* **`635D7BAC`**: Reconciled `PR N/A` to **`PR #514`** from `docs/compound/2026-10-12-requesting-copilot-review-via-graphql-bot-id.md` and updated `635D7BAC` in place via `backlogit_stash_edit`. `review thread N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local review finding").
* **`E148C09C`**: Reconciled `PR N/A` to **`PR #516`** from sibling `210-S` record `A851D81B` and updated `E148C09C` in place via `backlogit_stash_edit`. `review thread N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local Security Reviewer P2 finding").
* **`0F2780DA` & `C93F194B`**: Reconciled `PR number N/A` to **`PR #59` (merge commit `7340aee39861f6547f0370df78a5371c8fa97525`)** from `docs/closure/227-S-220-F-post-merge-closure.md` and updated both entries in place via `backlogit_stash_edit`. `review-thread ID N/A` stands as a truthful terminal record ("no late identifier found — pre-PR local review finding").
* **`A851D81B`**: All source-ref fields (`task 203.006-T`, `feature 203-F`, `shipment 210-S`, `PR 516`, `review threads PRRT_kwDORzpWpM6rubJ7 and PRRT_kwDORzpWpM6rubKR`) were already concrete at capture; reconciliation is an idempotent no-op.

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-10-10-operator-staged-config-carry-forward-and-route-pin-cascade.md` (`confidence: high`)**:
   - Explains how operator edits to `.gsd/config.yaml` previously blocked `pre_claim` as `WORKTREE_DIRTY` and required a manual stash-SHA workaround; directly informs Clean-Tree Contract Part A (`1DBB2469`).
2. **`docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md` (`confidence: high`)**:
   - Documents symlink/reparse-point containment (`pathNoLinks`, `os.Lstat`, `isReparsePoint`) on Windows; informs `carryForwardPathSafe` for `.gitignore` and `.gsd/config.yaml`.
3. **`docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md` (`confidence: high`)**:
   - Documents template variable resolution in `internal/verifyworkspace/verify.go` and the requirement to refresh `.gsd/harness-manifest.yaml` LF-normalized SHA-256 checksums whenever a `.github/` mirror is updated.

## 4. Options Considered & Chosen Direction

### 4.1 Decision D1 — Two-Part Clean-Tree Contract (`1DBB2469` Part A & Part B)

* **Option A (Chosen — Built-In Part A Carry-Forward + Dynamic `.gsd/worktree-baseline.json` Part B Foreign-Delta Tracker)**:
  * **Part A (`<backlog_dir>/stash.jsonl`, `.gitignore`, `.gsd/config.yaml`)**:
    1. In `internal/gates/carryforward.go` (`LoadCarryForwardConfig`): include `.gitignore` and `.gsd/config.yaml` alongside `.gsd/carry-forward.yaml` in the built-in `Files` list (while `Directories` already includes `<backlog_dir>/`, which covers `<backlog_dir>/stash.jsonl`).
    2. In `internal/gates/worktree.go` (`carryForwardPathSafe`): enforce `pathNoLinks(workspace, rel)` on `.gitignore` as well as `.gsd/` paths so a symlink or Windows reparse point replacing `.gitignore` or `.gsd/config.yaml` still fails closed.
    3. In `internal/docsonlycheck/docsonlycheck.go` (`CompletionPhase`): define `isPartAAllowedPath(rel, backlogRoot string) bool` matching exact `.gitignore`, `.gsd/config.yaml`, and `<backlogRoot>/stash.jsonl`. When a delta path is `.gitignore` or `.gsd/config.yaml` (and is a regular non-symlink entry), exempt it from `NOT_OWNED_PATH` and `DENY_LIST` implementation violations. When a delta path is `<backlogRoot>/stash.jsonl` (and is a regular non-symlink entry), exempt it from `BACKLOG_PATH_NOT_LIFECYCLE` even if it was already dirty at baseline or modified outside `wellFormedDeferredEntries`.
  * **Part B (Dynamic Foreign-Delta Tracker in `.gsd/worktree-baseline.json`)**:
    1. Define `WorktreeBaselinePath = ".gsd/worktree-baseline.json"`, `WorktreeBaselineSchemaVersion = "1.0.0"`, `TokenForeignFileOverlap = "FOREIGN_FILE_OVERLAP"`, `WorktreeBaselineEntry` (`Path string`, `IndexSHA256 string`, `WorktreeSHA256 string`), `WorktreeBaseline` (`SchemaVersion string`, `ShipmentID string`, `HeadSHA string`, `CapturedAtUTC string`, `ForeignPaths map[string]WorktreeBaselineEntry`), and `WorktreeDeltaClassification` (`Allowed []string`, `Owned []string`, `Foreign []string`, `Overlap []string`).
    2. **Ignore Rule & Runtime-State Exclusion (Self-Cleanliness Invariant)**:
       - Add `.gsd/worktree-baseline.json` to `IsIgnoredRuntimeStatePath` in `internal/gates/worktree.go` (alongside `.gsd/gates/`) and ignore it in `internal/docsonlycheck/docsonlycheck.go` so that even if `.gitignore` is absent or bypassed, the topology gate (`WorktreeCleanlinessCheck` / `EvaluateWorktreeCleanliness`) and `docs-only-check` treat `.gsd/worktree-baseline.json` as an ignored tool-managed state file and never report it as worktree dirt.
       - Add `.gsd/worktree-baseline.json` to `.gitignore` in this repository, and document `.gsd/worktree-baseline.json` in `.github/skills/install-harness/SKILL.md` (Step 3.2b `Update .gitignore`) so installed target workspaces receive the ignore rule automatically. Capturing `.gsd/worktree-baseline.json` in an otherwise clean worktree MUST leave `EvaluateWorktreeCleanliness` (`WorktreeCleanlinessCheck`) and `git status --porcelain` clean (`status: "pass"`).
    3. **Snapshot Helpers & Classification (`internal/gates/worktree.go`)**:
       - Implement `CaptureWorktreeBaseline(workspace, backlogPrefix, shipmentID string) (WorktreeBaseline, error)` (with backward-compatible 2-arg/3-arg helper coverage as needed), `LoadWorktreeBaseline(workspace string) (*WorktreeBaseline, error)`, and `ClassifyWorktreeDeltas(workspace, backlogPrefix string, baseline *WorktreeBaseline, agentOwnedPaths []string) (WorktreeDeltaClassification, error)`:
         - Explicitly omit the three Part A files (`<backlog_dir>/stash.jsonl`, `.gitignore`, `.gsd/config.yaml`), `.gsd/worktree-baseline.json` (`IsIgnoredRuntimeStatePath`), and carry-forward backlog paths from `ForeignPaths` exclusion so Part A files are never excluded from commits.
         - Classify dirty files into `Allowed` (Part A + carry-forward + ignored runtime state), `Owned` (in `agentOwnedPaths` and not in `baseline.ForeignPaths`), `Foreign` (in `baseline.ForeignPaths` and not in `agentOwnedPaths` with unchanged foreign digest), and `Overlap` (`FOREIGN_FILE_OVERLAP`: a non-Part-A path present in `baseline.ForeignPaths` that is ALSO in `agentOwnedPaths` or whose working-tree/index digest was mutated by the agent since baseline capture).
    4. **Production Capture Lifecycle & Reader Integration (`internal/gates/worktree.go`, `internal/gates/topology.go`, `internal/cli/cli.go`)**:
       - **Baseline Capture Caller**: During `gsd gate pipeline-topology --phase pre_claim` (when `pre_claim` passes on `main`) and via `gsd gate pipeline-topology --capture-baseline` (or automatic capture at `pre_claim` pass / `post_claim` first entry when `.gsd/worktree-baseline.json` is absent for the active shipment), `FilesystemTopologyReaders` / `runGatePipelineTopology` in `internal/cli/cli.go` calls `CaptureWorktreeBaseline` to persist `.gsd/worktree-baseline.json` recording all pre-existing non-Part-A dirty paths (`foreign_paths` with SHA-256 digests).
       - **Reader Integration & `agentOwnedPaths` Supply**: Implement `WorktreeBaselineReader` (`WorktreeBaseline() (*WorktreeBaseline, []string, error)`) on `FilesystemTopologyReaders` in `internal/gates/topology.go` / `internal/gates/worktree.go`, reading `.gsd/worktree-baseline.json` and deriving `agentOwnedPaths` from the active shipment's declared task target files in `<backlog_dir>/queue/*.md` (`File Budget` / `Files Affected` entries) plus optional `--owned-path <path>` CLI flags in `runGatePipelineTopology`.
       - **Phase Wiring (`pre_claim`, `post_claim`, `lifecycle`)**: Wire `EvaluateWorktreeCleanliness` (`WorktreeCleanlinessCheck`) during `pre_claim`, `post_claim`, and `lifecycle` phases in `runGatePipelineTopology` (`internal/cli/cli.go`) so that:
         - unchanged baseline paths are classified as `foreign` (`details["foreign_excluded_paths"]`, excluded from agent commits and non-blocking for cleanliness when disjoint from `agentOwnedPaths`), and
         - the gate fails closed (CLI exit 1) with `FOREIGN_FILE_OVERLAP` when any path in `foreign_paths` also appears in `agentOwnedPaths` or has its working-tree digest mutated by the agent since baseline capture.
* **Option B (Rejected)**: Static `.gsd/ignore` file maintained manually by the operator. Rejected because `1DBB2469` explicitly specifies a dynamic, agent-managed exclusion list (not a static operator file) that omits the three Part A files and fails closed on operator/agent file overlap.

### 4.2 Decision D2 — P-011 Stash-Reference Narrowing (`E148C09C`) and `pre_claim` Cleanliness Surfacing (`A851D81B`)

* **Stash-Reference Narrowing (`E148C09C`)**:
  * Define `DefaultMaxCarryForwardDocBytes = 1 << 20` (1 MiB) and `ResolveDocsRoot(workspace string) string` (reading `docs.root` from `.gsd/config.yaml` when valid, defaulting to `"docs"`).
  * In `stashDocCandidate(workspace string, e WorktreeEntry)`:
    - Require `e.Path` to lie under `<docsRoot>/`, end with `.md` (case-insensitive extension check `strings.HasSuffix(strings.ToLower(e.Path), ".md")`), pass `pathNoLinks(workspace, e.Path)`, and be a regular file with `info.Size() <= DefaultMaxCarryForwardDocBytes`.
  * In `StashReferencedPaths(candidates []string)`:
    - Reject tokens enclosed in double or single quotes (`"docs/foo.md"`, `'docs/foo.md'`) while preserving unquoted, backtick-quoted (`` `docs/foo.md` ``), and parenthesized (`(docs/foo.md)`) whole tokens.
    - Reject tokens preceded on the same clause by a negation phrase (`not `, `never `, `do not `, `don't `, `neither `, `nor `, `without `, `except `, case-insensitively, inspecting the text immediately preceding the token after stripping backticks/opening parens).
* **Expose `worktree_cleanliness` on `pre_claim` even when another check blocks (`A851D81B`)**:
  * In `internal/cli/cli.go` (`runGatePipelineTopology`, `phase == "pre_claim"`):
    - Always run `wc := gates.WorktreeCleanlinessCheck(workspace, &gates.FilesystemTopologyReaders{Workspace: workspace, BacklogPrefix: backlogPrefix})`, append its structured check map (`name`, `status`, `token`, `message`, `details`) to `checks`, and attach `payload["worktree_cleanliness"] = wcMap` on the `pre_claim` JSON output regardless of whether `branch_ownership`, `hold_eligibility`, or `backlog_state` also blocks. When `wc.Status == "blocked"`, append `blockingCheck{"worktree_cleanliness", wc.Token, wc.Message}` to `blocking`.

### 4.3 Decision D3 — Dark-Factory Staging-Handoff Autonomy (`3B15D28F`) & P-017 Preflight Parity (`635D7BAC`)

* Reconcile `templates/agents/_orchestrator.agent.md.tmpl` (Step 1.5), `.github/agents/_orchestrator.agent.md` (Step 1.5), `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, and `templates/policies/workflow-policies.md.tmpl` / `.github/policies/workflow-policies.md` (P-017):
  - In interactive mode (`DARK_MODE_ACTIVE` inactive or `merge_approval_pre_authorized: false`), `chore/stage-{shipment_id}` staging PRs wait for operator-approved merge.
  - When `DARK_MODE_ACTIVE` is active with `merge_approval_pre_authorized: true`, Orchestrator Step 1.5 autonomously creates `chore/stage-{shipment_id}`, commits staging artifacts (plus any Part A allowed files, while excluding any Part B foreign files), pushes, opens the staging PR to `{{DEFAULT_BRANCH}}` / `main`, runs current-HEAD local review readiness (P-014) and `gsd gate copilot-review` (P-018), and merges the staging PR autonomously with `--merge` (P-009), using `--admin --merge` when `admin_fallback_pre_authorized: true` and blocked solely by `REQUIRED_REVIEW_BLOCK`.
* Extend P-017 in `workflow-policies.md(.tmpl)` and `docs/pipeline-topology-gate.md` (`635D7BAC`) with the dark-mode activation preflight clause, the `DARK_MODE_PREFLIGHT_BLOCKED` stop condition and visibility event, and the optional `preflight` activation-record field.

### 4.4 Decision D4 — Closure/Topology Gate Hardening (`0F2780DA`) & Template/Mirror Hygiene (`C93F194B`)

* Update `ClosurePredicateRequirementDoc` in `internal/gates/closure_contract.go` and its verbatim quotation in `templates/skills/operational-closure/SKILL.md.tmpl` and `.github/skills/operational-closure/SKILL.md` (`0F2780DA` item 1).
* Align `terminalBacklogStatuses` in `internal/gates/topology.go` to include `cancelled`, `abandoned`, `closed`, `accepted`, and `rejected` (`0F2780DA` item 2).
* Document `--force` override of `PREDECESSOR_CLOSURE_INCOMPLETE` in `docs/pipeline-topology-gate.md` (`0F2780DA` item 3) and add the 5 unit tests in `internal/gates/gates_test.go` and `internal/cli/cli_test.go` (`0F2780DA` item 4).
* Add `"add_dependency": "OP_ADD_DEPENDENCY_MCP"` to `operationVariables` in `internal/verifyworkspace/verify.go`, document `{{OP_ADD_DEPENDENCY_MCP}}` in `.github/skills/install-harness/SKILL.md`, and use `{{OP_ADD_DEPENDENCY_MCP}}` in `templates/agents/{_ship,_stage}.agent.md.tmpl` and `templates/policies/workflow-policies.md.tmpl` (`C93F194B` item 5).
* Reword Ship Role Boundary `Backlog` row, P-021 C5, and `shipment-reconcile/SKILL.md(.tmpl)` to be step-number-neutral (`C93F194B` items 1 & 4), fix duplicate step `7.` in `templates/agents/_ship.agent.md.tmpl` (`C93F194B` item 2), and reconcile Ship Role Boundary prose between template and mirror (`C93F194B` item 3).
