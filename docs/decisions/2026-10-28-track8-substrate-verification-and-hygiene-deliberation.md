---
title: "Deliberation: Track 8 — Operation Substrate Projection, Installed-Workspace Surface Resolution, Verify-Workspace Containment, Hold-Aware Eligibility, and Deliberation Hygiene"
description: "Stage deliberation (P-021 C5/C6) for deferred-scope-expansion stash entries 04617213, 13E449B2, 7FAD9511, 5939715B, D5BEB6E2, AD3ED956, and FCC31BAB into Feature 216-F / Shipment 223-S"
doc_type: deliberation
date: 2026-10-28
status: decided
agent: stage
stash_entries:
  - "04617213"
  - "13E449B2"
  - "7FAD9511"
  - "5939715B"
  - "D5BEB6E2"
  - "AD3ED956"
  - "FCC31BAB"
requires_plan_hardening: "yes"
---

# Deliberation: Track 8 — Operation Substrate Projection, Installed-Workspace Surface Resolution, Verify-Workspace Containment, Hold-Aware Eligibility, and Deliberation Hygiene

## 1. Problem Frame

Following the completion of the Go CLI migration and the PR #35–#44 Copilot review remediation (`222-S` / `215-F`), seven high-signal P-021 deferred-scope-expansion stash entries remain across the core Go verification, operation-substrate, harness-resolution, and topology-eligibility surfaces:

1. **`04617213` (`high`, `bug`, deferred from `197-S`)**: `gsd harness resolve` (`classifySingleSurface` in `internal/harnesssurfaces/surfaces.go`) reads source templates (`templates/<spec.Template>`) exclusively from `TrustRootWorkspace` (`--workspace`). In a generated/installed target workspace that holds only installed output (`.github/**` and `.gsd/**`) and does not contain engine source templates (`templates/`), `classifySingleSurface` returns `UNRESOLVED` / `TEMPLATE_NOT_FOUND` (Core Rule 1: target workspaces never receive `gsd` engine files). Source templates must fall back to the global installation (`gsd_home` / `version.Home()`) or the `gsd-assets.zip` bundle when absent in `--workspace`.
2. **`13E449B2` (`high`, `task`, deferred from `186-S`)**: `RecordReviewResult` and `RecoverReviewRecording` (`internal/ops/reviewrecord.go`) implement the atomic 3-file review-result recorder required by `plan-review` and verified by `harvest`, but neither is registered in `internal/ops.DefaultRegistry()`. Installed target-workspace agents therefore have no CLI (`gsd op`) or MCP (`gsd mcp`) operation to invoke them. Both operations must be registered under the `review` namespace (`review_record_result` and `review_recover_recording`) with `MCP: true`, `.mcp.json` `mcpServers.gsd.tools` updated in lockstep per `046-DL` F7, and `templates/skills/plan-review/SKILL.md.tmpl` + `.github/skills/plan-review/SKILL.md` updated to document the CLI/MCP invocation.
3. **`7FAD9511` (`high`, `bug`, deferred from `219-S`)**: `VerifyWorkspaceMap` in `internal/verifyworkspace/verify.go` constructs `wsFile` and `stagePath` from manifest `artifacts[].path` (`filepath.Join(wsAbs, filepath.FromSlash(relPath))` and `filepath.Join(stagingRoot, filepath.FromSlash(relPath))`) and resolves template paths in `resolveSourceTemplate` without lexical (`filepath.IsLocal`) or symlink/reparse-point containment checks (`internal/ops/containment.go`). A crafted or drifted manifest entry with `..`, absolute paths, or symlinked parents could read or write outside `wsAbs`, `stagingRoot`, or `gsdHome`.
4. **`5939715B` (`high`, `task`, deferred from `224-S`)**: Empirical verification of `gsd verify-workspace --workspace . --json` on the current Go dogfood repository shows `blockers: 0`, `strict_schema_blockers: 0`, and `warnings: 0`, with two remaining alignment items:
   - `schema_contracts.config` reports `observed_version: "1.2.0"` (`status: "known-legacy"`, `migration_proposals: ["upgrade-config-contract-1.2.0-to-1.3.0"]`), because `.gsd/config.yaml` already removed the retired `agent-intercom` entry in `216-S` without bumping `schema_version` from `"1.2.0"` to `"1.3.0"`.
   - 12 dogfood self-install entries in `.gsd/harness-manifest.yaml` (`.gsd/workspace-profile.yaml` with `template: "workspace-discovery output"`, plus 11 global engine definitions in `.github/` with `template: "global agent definition"`, `"global instruction definition"`, `"global skill definition"`, `"global prompt definition"`) report `skipped` with `reason: "template source could not be resolved deterministically"` because `workspaceSourceTemplates` in `internal/verifyworkspace/verify.go` does not classify these intentional dogfood self-install descriptive markers.
5. **`D5BEB6E2` (`medium`, `bug`, deferred from `221-S`) + `AD3ED956` (`low`, `task`, deferred from `221-S`)**: `discoverLinkedDeliberations` in `internal/gates/shipment_closure.go` (consumed by `internal/shipmentclose` `RunClassifyOnly` via `gates.EvaluateShipmentCascadeEligibility` and `gates.PlanLinkedDeliberationDispositions`) inspects `custom_fields` keys `deliberation_id`, `source_deliberation`, `deliberations`, and `linked_deliberations`, omitting `custom_fields.source_deliberation_id` (the field name referenced by `shipment-reconcile`). Adding `source_deliberation_id` aligns the Go planner with the `shipment-reconcile` skill contract, and harvesting `D5BEB6E2` + `AD3ED956` clears the last active stash referrers to `046-DL` so `046-DL` (along with unreferenced stranded deliberations `041-DL`..`044-DL`) can be archived by Stage.
6. **`FCC31BAB` (`high`, `task`, deferred from `208-S`)**: Safety-critical holds on shipments, features, tasks, or stash entries (such as stash `3FC709F9` on `208-S` or `207-S` HOLD GATE on `168-S`) were previously invisible to `gsd gate dag-readiness` and `gsd gate pipeline-topology --phase pre_claim`, and Orchestrator Step 0 / Ship Step 0.5 read truncated stash text. We must make holds machine-readable (via `hold` / `on-hold` / `held` labels, `custom_fields.hold` / `custom_fields.on_hold`, `HOLD GATE` shipment titles, and active stash entries carrying a `HOLD:` clause naming a target shipment/feature/task ID) and consumed by both `dag-readiness` and `pipeline-topology` `pre_claim`, while updating `_orchestrator.agent.md(.tmpl)` and `_ship.agent.md(.tmpl)` to require an untruncated stash scan before eligibility judgement or claim.

## 2. P-021 C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread ID |
|---|---|---|---|---|---|---|
| `04617213` | `bug` / `high` | `191.003-T` | `191-F` | `197-S` | `#5` | `PRRT_kwDOVWDC_s6wDTNq` |
| `13E449B2` | `task` / `high` | `180.007-T` | `180-F` | `186-S` | `#39` | `PRRT_kwDOVWDC_s6xMFYo` |
| `7FAD9511` | `bug` / `high` | `212.001-T` | `212-F` | `219-S` | `#13` (reconciled from `N/A`) | `N/A` (local Security Reviewer P1/P2 finding) |
| `5939715B` | `task` / `high` | `217-F` closure | `217-F` | `224-S` | `#554` | `N/A` (operator closure decision 2026-10-23) |
| `D5BEB6E2` | `bug` / `medium` | `214.006-T` | `214-F` | `221-S` | `#36` | `PRRC_kwDOVWDC_s8AAAABBlZ4Ag` |
| `AD3ED956` | `task` / `low` | `214.006-T` | `214-F` | `221-S` | `#35` (feature PR) / `#36` (closure PR) | `N/A` (post-merge closure capture; paired with `D5BEB6E2`) |
| `FCC31BAB` | `task` / `high` | `201.002-T`, `201.003-T`, `201.005-T`, `201.006-T`, `201.008-T` | `201-F` | `208-S` | `#511` | `PRRT_kwDORzpWpM6rB1WB` |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional full-corpus scan across all active stash entries in `.backlogit/stash.jsonl` keyed on stash IDs, originating task/feature/shipment IDs, PR numbers, review-thread IDs, and technical subject tokens (`classifySingleSurface`, `TEMPLATE_NOT_FOUND`, `RecordReviewResult`, `RecoverReviewRecording`, `verify.go`, `IsLocal`, `discoverLinkedDeliberations`, `source_deliberation_id`, `Hold-aware eligibility`, `verify-workspace --workspace .`):

* **`04617213` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for `classifySingleSurface` / `TEMPLATE_NOT_FOUND` in installed-only workspaces.
* **`13E449B2` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for exposing `RecordReviewResult` / `RecoverReviewRecording` via `gsd op` and `gsd mcp`.
* **`7FAD9511` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for `internal/verifyworkspace/verify.go` path traversal / `filepath.IsLocal` containment hardening.
* **`5939715B` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for dogfood `verify-workspace` self-install alignment (`50434138` and `BCD87392` are older historical Python-era entries on unrelated checks).
* **`D5BEB6E2` + `AD3ED956` (`PAIRED COMPLEMENTARY ENTRIES — CONSOLIDATED IN HARVEST`)**: `AD3ED956` was captured during `221-S` post-merge closure (`PR #35`) for the Stage disposition of `046-DL`, and `D5BEB6E2` was captured on the `221-S` closure PR (`PR #36`, review comment `PRRC_kwDOVWDC_s8AAAABBlZ4Ag`) identifying the underlying `discoverLinkedDeliberations` (`custom_fields.source_deliberation_id`) planner mismatch. Stage already cross-referenced both entries in `222-S`, and both are harvested together into `216-F` / `216.003-T` and archived together in Step 5.6.
* **`FCC31BAB` (`CLEAN DUPLICATE SCAN`)**: Zero duplicate active stash entries found for hold-aware eligibility in `dag-readiness` / `pre_claim` and untruncated stash scanning in Orchestrator/Ship (`3FC709F9` is the specific `208-S` disposition-marker permission rule, not the hold-eligibility gate mechanism).

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Inspected Ship-owned closure and residual-risk records (`docs/closure/219-S-212-F-post-merge-closure.md`, `docs/closure/221-S-214-F-post-merge-closure.md`, and `docs/memory/compacted/2026-10-28-221-s-operation-substrate-compacted.md`) for every entry carrying `N/A` in any source-reference field:

* **`7FAD9511`**: Recorded with `PR N/A, review-thread N/A` because it was captured during the local pre-PR Security Reviewer pass on `212.001-T` (`219-S`). From `docs/closure/219-S-212-F-post-merge-closure.md`, `219-S` shipped via feature **PR #13** (merge commit `a17be1b169ef2c15a2536ec1679977838d265b9a`). Reconciled originating PR to `PR #13`; `review-thread: N/A` stands as a truthful terminal record (local pre-PR security review finding, no GitHub review thread).
* **`AD3ED956`**: Recorded with `PR 35, review-thread N/A` during `221-S` post-merge closure before closure PR #36 was opened. From `docs/closure/221-S-214-F-post-merge-closure.md` and companion entry `D5BEB6E2`, the corresponding closure PR is **PR #36** and the Copilot review comment on the planner mismatch is **`PRRC_kwDOVWDC_s8AAAABBlZ4Ag`**. Reconciled in the source-reference table above.
* **`5939715B`**: Recorded with `Source: PR #554, 224-S/217-F closure` from the operator's 2026-10-23 release-tag decision (no GitHub review thread existed). `review-thread: N/A` stands as a truthful terminal record ("no late identifier found — operator closure decision").

### 2.4 Stranded Deliberation Queue & Stash Hygiene Evaluation

* **`33004C12` and `038-DL`**: Stash entry `33004C12` specifies: *"TRIGGER: when both active stash entries `1263B218` and `8928EC67` are harvested or archived (or no active stash entry still cites `038-DL`), Stage decides `038-DL`'s disposition."* Verified via `backlogit_stash_get` that `8928EC67` remains active in `.backlogit/stash.jsonl`. Therefore, `33004C12` and `.backlogit/queue/038-DL.md` MUST remain untouched (queued/active).
* **Unreferenced Stranded Deliberations in `.backlogit/queue/`**: Full-text grep of `.backlogit/stash.jsonl` across all 12 queued deliberations (`032-DL`, `035-DL`, `036-DL`, `037-DL`, `038-DL`, `040-DL`, `041-DL`, `042-DL`, `043-DL`, `044-DL`, `045-DL`, `046-DL`) confirms:
  * **`041-DL`, `042-DL`, `043-DL`, `044-DL`**: Have **zero** active stash referrers (`216-S`, `217-S`, `218-S`, `219-S` all shipped and closed).
  * **`046-DL`**: Referenced only by `AD3ED956` and `D5BEB6E2` (`221-S` shipped and closed). Once `AD3ED956` and `D5BEB6E2` are harvested into `216-F` / `216.003-T` and archived in Step 5.6, `046-DL` has **zero** remaining active stash referrers.
  * **Disposition Decision**: Archive `041-DL`, `042-DL`, `043-DL`, `044-DL`, and `046-DL` via `backlogit archive <id>` during Step 5.6. Leave `032-DL`, `035-DL`, `036-DL`, `037-DL`, `038-DL`, `040-DL`, and `045-DL` in `.backlogit/queue/` because active stash entries outside this scope still reference them.

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-10-10-read-full-stash-text-for-holds-before-eligibility-or-claim.md` (`confidence: high`)**: Documents the exact root cause of `FCC31BAB` — a safety-critical hold written in stash text or a hold-gate shipment must be machine-readable to `dag-readiness` and `pre_claim`, and Orchestrator Step 0 / Ship Step 0.5 must perform an untruncated scan of active stash entries naming the target shipment/feature/task ID and fail closed if truncated.
2. **`docs/compound/2026-10-28-review-authority-admission-pitfalls.md` (`confidence: high`)**: `RecordReviewResult` validates the canonical review manifest and binds `plan_id` and `plan_path`; exposing it via `gsd op` / `gsd mcp` must preserve all containment and validation guarantees.
3. **`docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` (`confidence: high`)**: Path containment must resolve components in order (`ops.ResolveContainedPath` / `filepath.IsLocal` + `EvalSymlinks` containment) and reject symlinks/reparse points rather than relying on `filepath.Clean` alone.

## 4. Options & Chosen Direction

### 4.1 `04617213` — Installed-Workspace Template Resolution in `internal/harnesssurfaces` (`216.001-T`)

* **Analysis**: `classifySingleSurface` in `internal/harnesssurfaces/surfaces.go` currently reads `templates/<spec.Template>` from `harnessread.TrustRootWorkspace`. In the `gsd` dogfood repo, `templates/` exists under `--workspace`, so `TrustRootWorkspace` succeeds. In any external target workspace where `gsd` was installed (`gsd install`), `--workspace` contains only `.github/` and `.gsd/` (never `templates/`), so `reader.ReadBytes(harnessread.TrustRootWorkspace, "templates/skills/harness-architect/SKILL.md.tmpl")` fails with `PATH_NOT_FOUND` -> `TEMPLATE_NOT_FOUND`.
* **Chosen Direction**:
  1. Extend `harnessread` with a third trust root `TrustRootGSDHome TrustRoot = "gsd_home"` (rooted at `version.Home()` by default, or an optional override on `OpenReader` / `OpenReaderWithHome(workspaceRoot, gsdHome string, limits *ReadLimits)`), plus bundle fallback (`internal/bundle.Open(gsdHome)`) when the on-disk `gsd_home/templates/<spec.Template>` file is absent (two-file distribution `gsd` + `gsd-assets.zip`).
  2. In `classifySingleSurface`, attempt `ledgeredRead(reader, ledger, harnessread.TrustRootWorkspace, fmt.Sprintf("%s/%s", templatesDir, spec.Template), StageTemplate, &sid)` first when `templates/` exists in `--workspace`. If that returns `harnessread.ErrPathNotFound`, fall back deterministically to reading `templates/<spec.Template>` from `gsd_home` (via `TrustRootGSDHome` or the `gsd-assets.zip` bundle in `gsd_home`), recording the read in the ledger so `runRecheck` and `computeInputsSHA256` remain 100% deterministic and tamper-evident!
  3. Add unit tests in `internal/harnesssurfaces` covering an installed-only target workspace (no `templates/` directory in `--workspace`, resolved via `gsd_home` directory and via `gsd-assets.zip` bundle).

### 4.2 `13E449B2` — Register `review_record_result` and `review_recover_recording` in `internal/ops` (`216.002-T` & `216.005-T`)

* **Analysis**: `RecordReviewResult(root string, r ReviewResult)` and `RecoverReviewRecording(root, manifestRel string)` already exist in `internal/ops/reviewrecord.go`.
* **Chosen Direction**:
  1. **Part A — Go Registry & `.mcp.json` Lockstep Activation (`216.002-T`, `harness-surface:harness-architect`)**:
     - Create `internal/ops/reviewops.go` (and `internal/ops/reviewops_test.go`) defining `ReviewRecordResultSpec()` (`Namespace: "review"`, `Name: "record-result"`, `CanonicalName: "review_record-result"`, `MCP: true`), `ReviewRecoverRecordingSpec()` (`Namespace: "review"`, `Name: "recover-recording"`, `CanonicalName: "review_recover-recording"`, `MCP: true`), and an idempotent helper `RegisterReviewOperations(reg *ops.Registry) error`.
     - Register both operations on `ops.DefaultRegistry()` in `internal/cli/cli.go`'s `init()` AND in `internal/verifyworkspace/verify.go`'s `init()`, and update `.mcp.json` `mcpServers.gsd.tools` to `["checkpoint_scan", "review_record-result", "review_recover-recording"]` **in the same Unit 2 (`216.002-T`) commit** so `TestOperationSubstrateActivationContract` (`internal/verifyworkspace/operation_substrate_contract_test.go:211-212`) and `internal/cli/cli_test.go` pass immediately at the end of Unit 2 while `internal/ops.DefaultRegistry()` remains empty when `go test ./internal/ops` runs alone (`internal/ops/registry_test.go:252-258`). Unit 3 (`216.003-T`) declares an explicit `blocks` dependency on `216.002-T` so `verify.go`'s `init()` registration is already present before Unit 3 runs.
     - Parameters for `review` `record-result`:
       - `plan_path` (`ParamString`, required): workspace-relative path to the plan file.
       - `manifest_path` (`ParamString`, required): workspace-relative path to the review manifest file.
       - `artifact_path` (`ParamString`, required): workspace-relative path to the immutable attempt artifact to write.
       - `artifact_body_file` (`ParamString`, required): workspace-relative path to a file containing the artifact markdown body (or `artifact_body` string, mutually exclusive or `artifact_body_file` / `artifact_body` so both CLI file-based and MCP inline invocations are ergonomic and contained inside the workspace).
       - `attempt` (`ParamInt`, required): 1-based attempt number.
       - `verdict` (`ParamString`, required): `"PASS"`, `"ADVISORY"`, or `"FAIL"`.
       - `plan_revision` (`ParamInt`, required): reviewed plan revision.
       - `dispatch_mode` (`ParamString`, required: `"multi-agent"`, `"single-agent-declared-degradation"`, or `"same-model-declared-degradation"`), stored in `RosterExtras["dispatch_mode"]`.
       - `workspace` (`ParamString`, optional, default `"."`): workspace root directory.
     - Parameters for `review` `recover-recording`:
       - `manifest_path` (`ParamString`, required): workspace-relative path to the review manifest file.
       - `workspace` (`ParamString`, optional, default `"."`): workspace root directory.
     - Keep `internal/ops/reviewops_test.go` focused on testing `RegisterReviewOperations` and the individual `OperationSpec` handlers against a fresh `ops.NewRegistry()`, and assert the populated production `ops.DefaultRegistry().ProjectionAllowlist()` (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`) in `internal/cli/cli_test.go` and via `TestOperationSubstrateActivationContract` in `internal/verifyworkspace`.
  2. **Part B — Atomic Skill Template/Mirror, Config, and Manifest Activation (`216.005-T`, `harness-surface:none`)**:
     - Verify `.mcp.json` `mcpServers.gsd.tools` matches `gsd op allowlist` (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`, activated in Unit 2 in lockstep with `DefaultRegistry()` registration).
     - Update `templates/skills/plan-review/SKILL.md.tmpl` and `.github/skills/plan-review/SKILL.md` to document the concrete CLI (`gsd op review record-result ...` and `gsd op review recover-recording ...`) and MCP (`review_record-result`, `review_recover-recording`) invocations.

### 4.3 `7FAD9511`, `D5BEB6E2`, `AD3ED956`, and `5939715B` (Go Verifier) — `internal/verifyworkspace` Containment & Dogfood Self-Install Exemption + `internal/gates` Deliberation Discovery (`216.003-T`)

* **Chosen Direction**:
  1. **`7FAD9511` (`internal/verifyworkspace/verify.go`)**:
     - Add a helper `resolveContainedVerifyPath(root, rel string) (string, error)` (`validateContainedWorkspacePath`) in `internal/verifyworkspace/verify.go` that validates `filepath.IsLocal(filepath.FromSlash(rel))` and uses `ops.ResolveContainedPath(root, rel)` (plus `os.Lstat` regular-file / no-symlink check on existing files) before reading `wsFile` under `wsAbs`, writing `stagePath` under `stagingRoot`, or reading workspace-sourced files under `wsAbs` (`mode == "workspace"`).
     - Separate **archive-entry validation** (when `homeBundle != nil` / `gsdHome` points to a `.zip` bundle file such as `gsd-assets.zip`) from **filesystem directory containment** (when resolving on-disk template files under a directory `gsdHome`):
       - First validate `tmplRel` lexically for all template paths (`strings.TrimSpace(tmplRel) != ""`, `!filepath.IsAbs(tmplRel)`, `filepath.VolumeName(tmplRel) == ""`, `filepath.IsLocal(filepath.FromSlash(tmplRel))`, and `io/fs.ValidPath(path.Join("templates", filepath.ToSlash(tmplRel)))` with no `..` or `\` segments); if lexical validation fails, record an `unsafe-template-path` blocker immediately without reading from either bundle or disk.
       - When `homeBundle != nil` (including when `gsdHome` is itself the path to `gsd-assets.zip`), read `bundleRel := path.Join("templates", filepath.ToSlash(tmplRel))` via `homeBundle.ReadFile(bundleRel)` using that lexical/archive-entry validation — do NOT call `ops.ResolveContainedPath(gsdHome, ...)` when `gsdHome` is a regular `.zip` file!
       - Only when resolving a template from the filesystem under a directory `gsdHome` (when `homeBundle == nil` or on fallback when `gsdHome` is a directory on disk) call `validateContainedWorkspacePath(gsdHome, filepath.Join("templates", filepath.FromSlash(tmplRel)))` (`ops.ResolveContainedPath`).
     - When a manifest artifact entry fails lexical locality or containment under `wsAbs`, `stagingRoot`, or a directory `gsdHome`, record a deterministic blocker (`kind: "unsafe-artifact-path"` or `"unsafe-template-path"`) in `report["blockers"]` and skip reading/writing that entry rather than traversing outside the root. Require a regression test in `internal/verifyworkspace/verify_test.go` (`216.003-T`) that passes the `gsd-assets.zip` filename itself as `gsdHome` and verifies that valid bundled templates resolve cleanly with zero `unsafe-template-path` blockers while a traversal template path (`../outside.tmpl`) is still rejected as `unsafe-template-path`.
  2. **`5939715B` Go Self-Install Alignment (`internal/verifyworkspace/verify.go`)**:
     - Expand `workspaceSourceTemplates` in `internal/verifyworkspace/verify.go` to include the dogfood self-install descriptive markers used in `.gsd/harness-manifest.yaml` when `manifest["install_mode"] == "self-install"` (or in `workspaceSourceTemplates`): `"workspace-discovery output"`, `"global agent definition"`, `"global instruction definition"`, `"global skill definition"`, and `"global prompt definition"`, so that dogfood self-install workspace artifacts whose source of truth is the workspace file itself are verified via `mode == "workspace"` (`workspace-copied` in staging, `skipped: 0`) instead of reporting `skipped: 12 ("template source could not be resolved deterministically")`.
  3. **`D5BEB6E2` & `AD3ED956` (`internal/gates/shipment_closure.go`)**:
     - Update `discoverLinkedDeliberations` in `internal/gates/shipment_closure.go` (which backs `internal/shipmentclose` `RunClassifyOnly` via `gates.EvaluateShipmentCascadeEligibility` and `gates.PlanLinkedDeliberationDispositions`) to inspect `"source_deliberation_id"` in `custom_fields` alongside `"deliberation_id"`, `"source_deliberation"`, `"deliberations"`, and `"linked_deliberations"`.
     - Add unit tests in `internal/gates/gates_test.go` and `internal/shipmentclose/shipmentclose_test.go` verifying that `custom_fields.source_deliberation_id` (both string and string-list forms) is discovered by `discoverLinkedDeliberations`, `EvaluateShipmentCascadeEligibility`, `PlanLinkedDeliberationDispositions`, and `shipmentclose.RunClassifyOnly`.

### 4.4 `FCC31BAB` — Hold-Aware Eligibility in `dag-readiness` and `pipeline-topology` `pre_claim` (`216.004-T` & `216.005-T`)

* **Chosen Direction**:
  1. **Part A — Go Gates (`216.004-T`, `harness-surface:harness-architect`)**:
     - Define a deterministic hold detector in `internal/gates` (e.g., `internal/gates/holds.go` + `internal/gates/holds_test.go`) that inspects:
       a. **Backlog item / shipment frontmatter**: labels `hold`, `on-hold`, `held`, or `hold:*`; boolean or non-empty string `custom_fields.hold` or `custom_fields.on_hold`; or a shipment in `queue/` whose title starts with `HOLD GATE` naming a target shipment/feature/task ID.
       b. **Active stash entries (`.backlogit/stash.jsonl` / `.backlog/stash.jsonl`)**: untruncated scan of every active stash entry (`status != "archived"`) for explicit hold directives (`(?i)\bHOLD:\s*((?:[^\r\n;|.]|\.\d)+)` or `(?i)\bmust not be claimed\b` / `\bdo not claim\b` within a `HOLD` clause, where clause boundaries split on newlines, `;`, `|`, or sentence-ending periods not followed by a digit so dotted task/subtask IDs such as `216.004-T` are preserved intact) that reference a live queued target shipment ID (`\b\d+-S\b`), feature ID (`\b\d+-F\b`), or task/subtask ID (`\b\d+(?:\.\d+)+-(?:T|ST)\b`). Historical references where the target ID is already in `archive/` (and not in `queue/`) are ignored so resolved historical holds do not false-positive. If `.backlogit/stash.jsonl` is present but unreadable, a symlink, or exceeds the 8 MiB safety bound, fail closed (`STASH_HOLD_SCAN_UNAVAILABLE`).
       c. **Bidirectional hold propagation (upward and downward)**:
          - *Upward (member/child -> parent feature & covering shipment)*: a hold on a task, subtask, or feature propagates upward to its `parent_id` ancestors and to any queued shipment whose manifest (`custom_fields.items`) contains that item or its parent feature (`Source: "member:" + memberID + " (" + rec.Source + ")"`), blocking `pre_claim` on that shipment with `SHIPMENT_ON_HOLD`.
          - *Downward (container shipment & parent feature -> manifest members & descendant tasks/subtasks)*: a hold on a container shipment (e.g., `223-S`) propagates downward to every manifest member (`custom_fields.items`) of that shipment (`Source: "shipment:" + shipmentID + " (" + rec.Source + ")"`), and a hold on a parent feature (e.g., `216-F`) or parent task propagates downward to all child/descendant tasks and subtasks via `parent_id` (`Source: "parent:" + parentID + " (" + rec.Source + ")"`). In addition, eligibility filtering in `SelectNextEligibleTasksWithHolds` / `dag-readiness` checks each candidate task/subtask's own ID, its `parent_id` chain, and any covering queued shipment ID so that a container-only hold on a shipment or feature removes all of its member/child tasks from `ready_set` and `next_eligible`.
     - Wire hold detection into:
       - `gsd gate pipeline-topology --phase pre_claim`: when the target shipment (or any of its manifest members, or an active stash `HOLD:` clause naming the shipment or its manifest members) is held, block with token `SHIPMENT_ON_HOLD` (`status: "block"`, `exit_code: 1`), naming the hold source (e.g., `label:hold`, `custom_fields.hold`, `hold_gate:<id>`, or `stash:<stash_id>`) in the message and `checks` array.
       - `gsd gate dag-readiness`: exclude held tasks/subtasks (including tasks held via downward propagation from a held covering shipment or parent feature) from `ready_set` / `next_eligible`, record held item IDs and reasons in `held_items` (and `blocked_tasks`), and set `next_eligible_reason: "held"` when candidates are otherwise ready but held.
  2. **Part B — Orchestrator & Ship Agent Templates and Mirrors (`216.005-T`, `harness-surface:none`)**:
     - Update `templates/agents/_orchestrator.agent.md.tmpl`, `.github/agents/_orchestrator.agent.md`, `templates/agents/_ship.agent.md.tmpl`, and `.github/agents/_ship.agent.md` to require an untruncated stash scan for holds (`HOLD:`, `must not be claimed`, `do not claim`) in Orchestrator Step 0 and Ship Step 0.5 before any eligibility judgement or shipment claim, failing closed if any stash read is truncated.

### 4.5 D2 PREPARE / VERIFY / ACTIVATE Atomicity & Task Width Isolation

To honor P-004 (`harness-surface` separation) and D2 atomicity:
* Tasks `216.001-T`..`216.004-T` carry `harness-surface:harness-architect` (`216.002-T` co-locates `internal/ops/reviewops.go`, `internal/cli/cli.go` `init()`, `internal/verifyworkspace/verify.go` `init()`, and `.mcp.json` allowlist activation so `TestOperationSubstrateActivationContract` passes immediately at the end of Unit 2; `216.003-T` and `216.004-T` both depend on `216.002-T`).
* Task `216.005-T` depends on `216.002-T`, `216.003-T`, and `216.004-T`, touches ONLY templates (`templates/`), installed mirrors (`.github/`), `.gsd/config.yaml` (`schema_version: "1.3.0"`), and `.gsd/harness-manifest.yaml` (checksums and `config_hash` refreshed in the same atomic commit), and carries `harness-surface:none`.
