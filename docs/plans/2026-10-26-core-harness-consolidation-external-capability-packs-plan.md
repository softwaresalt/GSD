---
title: "Core Harness Consolidation and External-Tool-Only Capability Packs"
description: "Implementation plan for 8DEEF042 and 0F6B2B3B (deliberation 044-DL): restrict capability packs to external tools (agent-engram, backlogit, graphtor-docs), fold 5 internal packs into core with legacy tolerance, render/install the 14 remaining core template skills into .github/skills/, and update installer/tuner/discovery skills and docs."
doc_type: plan
date: 2026-10-26
status: reviewed
deliberation: "docs/decisions/2026-10-26-core-harness-consolidation-external-capability-packs-deliberation.md"
deliberation_id: "044-DL"
stash_entries:
  - 8DEEF042
  - 0F6B2B3B
requires_plan_hardening: "yes"
plan_review_verdict: "PASS"
plan_review_cycles: 2
plan_review_dispatch_mode: "multi-agent"
---

# Implementation Plan: Core Harness Consolidation and External-Tool-Only Capability Packs (`044-DL`)

## Problem Frame

During shipment `163-S` (feature `155-F`, tasks `155.005-T` and `155.002-T`, PR `#10`), the
capability-pack attribution investigation (`docs/compound/2026-10-25-capability-pack-attribution-source.md`)
proved that no machine-readable artifact maps skills to capability packs, and that 5 of the 8
capability packs in `templates/packs/capability-pack-registry.yaml` (`browser-verification`,
`continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) plus 14
uninstalled template skills in `templates/skills/` have no external binary or MCP daemon
dependency.

Per the operator's architectural ruling (`8DEEF042`, superseding `0F6B2B3B` in `044-DL`):

1. **External-Tooling Capability Packs (the ONLY capability packs)**: `agent-engram`,
   `backlogit`, and `graphtor-docs`.
2. **Folded into Core Harness Set**: The 5 non-external-tool pack categories
   (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`,
   `adversarial-review`) and all 14 remaining uninstalled template skills (`brainstorm`,
   `browser-automation`, `build-feature`, `compound`, `compound-refresh`, `doc-review`, `evolve`,
   `harness-doctor`, `iterative-experiment`, `learn`, `observe`, `safety-modes`, `security-audit`,
   `skill-search`) become part of the standard core harness install set.
3. **Backward Compatibility / Legacy Tolerance**: Existing workspace profiles, manifests, and
   configs that still list any of the 5 folded pack names are tolerated gracefully (non-blocking
   advisory warning and migration proposal in `verify-workspace`; non-blocking folded-pack warning
   and skip in `gsd install --packs`; frozen historical schema mirrors untouched).

## Requirements Trace

| Requirement | Source | Implementation Unit | Verification |
|---|---|---|---|
| **R1**: Restrict `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` to external tools only (`agent-engram`, `backlogit`, `graphtor-docs`). | `8DEEF042`, `044-DL` | **U1** (`212.001-T`) | `TestSupportedCapabilityPacksMatchRegistry`, `TestRunInstallFromZipBundle` |
| **R2**: Tolerate the 5 folded internal pack names (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) gracefully in `internal/schemacontracts/`, `internal/verifyworkspace/`, and `internal/deploy/` without mutating frozen schemas. | `8DEEF042`, `044-DL` | **U1** (`212.001-T`) | `TestFoldedCoreCapabilityPacksLegacyTolerance`, `TestLoadEnvLocalAndInstallEdgeCases` |
| **R3**: Update `deriveTemplateVariables` and `agent_skill_references` tests so all 14 newly installed core skill templates and 4 core instruction templates render with zero unresolved placeholders and all dogfood skill references resolve `INSTALLED` (using a transitional count check in U1 and tightening `verify_test.go` in U2 to exact final counts `84`/`12`/`96` and unconditional `TestAgentSkillReferencesDogfoodWorkspace`). | `8DEEF042`, `0F6B2B3B`, `044-DL` | **U1** (`212.001-T`), **U2** (`212.002-T`) | `TestSkillRefsAllCoreTemplateSkillsResolveInstalled`, `TestVerifyWorkspaceOnRepository`, `TestAgentSkillReferencesDogfoodWorkspace` |
| **R4**: Update the headers of the 4 core instruction templates (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`), render and install the 14 remaining core template skills into `.github/skills/<name>/SKILL.md` (promoting leading `## <Title>` to `# <Title>` per P-008 and migrating `safety-modes/SKILL.md.tmpl`'s `strict-safety` activation condition) plus `skill-search`'s companion scripts `scripts/search.{ps1,sh}` and the 4 core instruction files into `.github/instructions/<name>.instructions.md`, register all 20 artifacts in `.gsd/harness-manifest.yaml` (`84` rendered, `12` skipped, `96` total), and tighten `internal/verifyworkspace/verify_test.go` to require the final artifact set and check all core skills unconditionally. | `8DEEF042`, `044-DL`, `P-008` | **U2** (`212.002-T`) | `go test ./internal/verifyworkspace/...`, `gsd verify-workspace --workspace . --gsd-home . --json` |
| **R5**: Migrate consumer activation conditions in `templates/foundation/AGENTS.md.tmpl` (+ `AGENTS.md`), `templates/foundation/copilot-instructions.md.tmpl`, `templates/instructions/adversarial-review.instructions.md.tmpl`, `templates/skills/runtime-verification/SKILL.md.tmpl` (+ mirror), `templates/skills/review/SKILL.md.tmpl` (+ mirror), `templates/skills/operational-closure/SKILL.md.tmpl` (+ mirror), and `templates/skills/plan-harden/SKILL.md.tmpl` (+ mirror) from capability-pack guards to core surface/primitive conditions; update `install-harness`, `tune-harness`, `workspace-discovery` skills, `install-harness.prompt.md`, `auto-mergeinstall.agent.md`, `harness-architecture` instructions, `docs/capability-packs.md`, `docs/installation.md`, and `CHANGELOG.md` (+ manifest checksums); and verify a fresh `standard` installation with no capability packs (`capability_packs: []`). | `8DEEF042`, `044-DL` | **U3** (`212.003-T`) | `TestStandardPresetNoCapabilityPacksCoreProtocolsActive`, `go test ./internal/verifyworkspace/...`, `gsd verify-workspace --workspace . --gsd-home . --json` |

## Scope Boundaries and Multi-File Batch Sizing Rationale

* **In Scope**:
  * Restricting `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` to `agent-engram`, `backlogit`, and `graphtor-docs`.
  * Legacy tolerance for the 5 folded internal pack names (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) in `internal/schemacontracts/`, `internal/verifyworkspace/`, and `internal/deploy/`.
  * Updating the headers of the 4 core instruction templates (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`), rendering and installing all 14 remaining template skills into `.github/skills/<name>/SKILL.md`, copying `scripts/search.ps1` and `scripts/search.sh` for `skill-search`, rendering and installing `.github/instructions/{browser-verification,continuous-learning,strict-safety,release-observability}.instructions.md`, registering all 20 artifacts in `.gsd/harness-manifest.yaml` (`84` rendered, `12` skipped, `96` total), and tightening `internal/verifyworkspace/verify_test.go` (`TestVerifyWorkspaceOnRepository` and `TestAgentSkillReferencesDogfoodWorkspace`).
  * Migrating consumer activation conditions in `templates/foundation/AGENTS.md.tmpl` (+ `AGENTS.md`), `templates/foundation/copilot-instructions.md.tmpl`, `templates/instructions/adversarial-review.instructions.md.tmpl`, `templates/skills/{runtime-verification,review,operational-closure,plan-harden}/SKILL.md.tmpl` (+ `.github/skills/{runtime-verification,review,operational-closure,plan-harden}/SKILL.md`) from capability-pack guards to core surface/primitive conditions, and verifying on a fresh `standard` installation with no capability packs (`capability_packs: []`).
  * Synchronizing `.github/skills/{install-harness,tune-harness,workspace-discovery}/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/agents/auto-mergeinstall.agent.md`, `.github/instructions/harness-architecture.instructions.md`, `docs/capability-packs.md`, `docs/installation.md`, and `CHANGELOG.md`.
* **Out of Scope (Explicit Boundaries)**:
  * Mutating any JSON schema under `schemas/` (`INV-CP-2`).
  * Auxiliary onboarding/guide prose in `docs/getting-started.md`, `docs/tuning-guide.md`, or `.github/agents/_ship.agent.md` (deferred as follow-up hygiene outside this shipment's file budget).
* **Multi-File Batch Sizing Rationale (Primitive 2)**:
  * **U1 (`212.001-T`, `size: M`, `complexity: medium`)**: `templates/packs/capability-pack-registry.yaml`, `internal/schemacontracts/`, `internal/verifyworkspace/`, and `internal/deploy/` must move in a single atomic commit because `internal/deploy/deploy_test.go` reads `capability-pack-registry.yaml` directly; splitting registry and Go test updates across tasks would break `go test ./...` at the intermediate commit. U1 uses a transitional count check in `verify_test.go` (`len(rend) >= 64`) solely so `go test ./...` passes before U2 installs the 20 new core artifacts.
  * **U2 (`212.002-T`, `size: M`, `complexity: low`)**: Rendering the 14 template skills (plus 9 one-line H2->H1 title promotions, `safety-modes` core activation wording, 2 copied `skill-search` scripts, and the 4 core instruction templates/mirrors), registering all 20 artifacts in `.gsd/harness-manifest.yaml`, and tightening `internal/verifyworkspace/verify_test.go` to the exact final counts (`84`/`12`/`96`) and unconditional `TestAgentSkillReferencesDogfoodWorkspace` check is a single cohesive batch. Both U2 and U3 declare `harness-surface:none` and take the standard code route with `harness-ready` and an empty expected-RED roster per P-004 item 4 (not `harness-verification-gated`, because their owned paths include `templates/`, `.github/`, `scripts/`, `.gsd/`, and `_test.go` files, with zero production `.go` files).
  * **U3 (`212.003-T`, `size: M`, `complexity: low`)**: Migrating the pack-gated consumer activation paragraphs in `AGENTS.md.tmpl` (+ `AGENTS.md`), `copilot-instructions.md.tmpl`, `adversarial-review.instructions.md.tmpl`, and the 4 already-installed skill templates/mirrors (`runtime-verification`, `review`, `operational-closure`, `plan-harden`) alongside the global installer/tuner/discovery skills, docs, manifest checksum refreshes, and `TestStandardPresetNoCapabilityPacksCoreProtocolsActive` verification keeps all consumer activation and documentation updates in one self-contained unit within the 2-hour budget.

## Implementation Units

### Unit U1 (`212.001-T`): Update Capability-Pack Registry, Go Verifier (`internal/verifyworkspace/`), and Deploy/Schema-Contract Packages for External-Only Capability Packs and Legacy Tolerance

* **Size / Complexity**: `M` / `medium`
* **Declared Surface**: `harness-surface:harness-architect` (modifies production Go packages `internal/verifyworkspace/`, `internal/schemacontracts/`, and `internal/deploy/`)
* **Owned Files**:
  * `templates/packs/capability-pack-registry.yaml`
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/verify_test.go`
  * `internal/verifyworkspace/skillrefs.go`
  * `internal/verifyworkspace/skillrefs_test.go`
  * `internal/schemacontracts/schemacontracts.go`
  * `internal/schemacontracts/schemacontracts_test.go`
  * `internal/deploy/deploy.go`
  * `internal/deploy/deploy_test.go`
* **Execution Posture**: test-first (P-002 / P-004 `harness-architect` RED-to-GREEN roster for new exported verifier/contract symbols)
* **Changes**:
  1. **`templates/packs/capability-pack-registry.yaml`**:
     * Retain **only** the 3 external-tool capability packs under `packs:`:
       * `agent-engram` (`mcp_requirements: ["engram"]`, `default_in_preset: ["full"]`, `retrieval_enforced: true`)
       * `backlogit` (`mcp_requirements: ["backlogit"]`, `default_in_preset: ["full"]`)
       * `graphtor-docs` (`mcp_requirements: ["graphtor-docs"]`, `default_in_preset: ["full"]`, `retrieval_enforced: true`)
     * Remove `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and `adversarial-review` from `packs:` and document in the registry header comment that those 5 non-external-tool categories are folded into the core harness install set (`044-DL`).
  2. **`internal/verifyworkspace/verify.go` and `internal/verifyworkspace/verify_test.go`**:
     * Export `SupportedCapabilityPacks = map[string]bool{"agent-engram": true, "backlogit": true, "graphtor-docs": true}` and `FoldedCorePacks = schemacontracts.FoldedCoreCapabilityPacks` (delegating to the single authoritative map in `internal/schemacontracts`), plus helpers `IsSupportedCapabilityPack(packID string) bool` and `IsFoldedCorePack(packID string) bool`.
     * In `deriveTemplateVariables`, bind defaults for the variables consumed by `doc-review/SKILL.md.tmpl`, `harness-doctor/SKILL.md.tmpl`, `build-feature/SKILL.md.tmpl`, and `security-audit/SKILL.md.tmpl`:
       * `FORMAT_FIX_COMMAND`: `strOr(formatCfg["fix_command"], strOr(formatCfg["command"], ""))`
       * `ALT_DOC_REVIEW_PROVIDER`: `strOr(altDoc["model_provider"], "none")` (from `mr["alt_doc_review"]`)
       * `ALT_DOC_REVIEW_FAMILY`: `strOr(altDoc["model_family"], "none")`
       * `HARNESS_MANIFEST_PATH`: `strOr(harnessCfg["manifest_path"], ".gsd/harness-manifest.yaml")`
       * `GSD_VERSION`: `strOr(manifest["gsd_version"], "1.6.0")`
       * `DOCS_SECURITY`: `docsRoot + "/security"`
       * `AGENTIC_CONFIG_GLOB`: `".github/**,.vscode/**"`
       * `FILE_EXT`: derived from primary language (`"go"` for Go, `"py"` for Python, `"rs"` for Rust, `"ts"` for TypeScript, `"*"` fallback)
       * `SOURCE_GLOB`: `strOr(vars["SOURCE_DIR"], "src") + "/**/*." + vars["FILE_EXT"]`
       * `SECURITY_CONFIG_RULES`: single-line, backtick-free, pipe-free summary string (`"No hardcoded credentials or tokens; least-privilege workflow permissions; input validation on instruction and hook surfaces"`) so Markdown table cells (`| \`{{SECURITY_CONFIG_RULES}}\` |`) in `security-audit/SKILL.md.tmpl` remain valid.
       * `SECURITY_OWASP_PATTERNS`: single-line, backtick-free, pipe-free summary string (`"Command injection via exec.Command; path traversal and symlink or reparse escapes; unsafe deserialization; hardcoded secrets; SSRF in HTTP clients"`).
     * In `internal/verifyworkspace/verify_test.go`:
       * Update `TestVerifyWorkspaceOnRepository` to use the interim/relaxed count (`len(skip) == 12`, `len(rend) >= 64`, and `len(rend)+len(skip) == len(manifestArtifacts)`) **only as a transitional step for U1** so `go test ./...` passes at the end of U1 before U2 installs the 20 new core artifacts (Unit U2 then tightens `internal/verifyworkspace/verify_test.go` to require the exact final counts `len(rend) == 84`, `len(skip) == 12`, and `len(manifestArtifacts) == 96` and unconditionally check all core skills and instructions).
       * Add `TestSupportedCapabilityPacksMatchRegistry` asserting `SupportedCapabilityPacks` equals the exact set of pack IDs in `templates/packs/capability-pack-registry.yaml` (`agent-engram`, `backlogit`, `graphtor-docs`) and is disjoint from `FoldedCorePacks`.
  3. **`internal/schemacontracts/schemacontracts.go` and `internal/schemacontracts/schemacontracts_test.go`**:
     * Export `FoldedCoreCapabilityPacks = map[string]bool{"browser-verification": true, "continuous-learning": true, "strict-safety": true, "release-observability": true, "adversarial-review": true}` (single authoritative definition) and add all 5 pack names to `LegacyUnsupportedPacks`.
     * Extend `CollectContractStateWarnings` to inspect `manifest` (`capability_packs`, `capability_pack_overlays[*].pack`), `config` (`capability_packs`), and `profile` (`harness_recommendations.capability_packs`, `harness_recommendations.recommendation_reasons.capability_packs[*].item`) for any `FoldedCoreCapabilityPacks` entry and emit a non-blocking `legacy-{kind}-capability-pack` warning.
     * Broaden `RemovedPackSiteKey(warning map[string]any) string` in `internal/schemacontracts/schemacontracts.go` so it returns `fmt.Sprintf("%v|%v|%v", warning["path"], warning["field"], warning["legacy_value"])` for both `RemovedPackWarningKind` (`"removed-capability-pack"`) and `legacy-{manifest,config,profile}-capability-pack` warnings, ensuring `VerifyWorkspaceMap` (`internal/verifyworkspace/verify.go:1469,1481`) deduplicates warnings across `CollectContractStateWarnings` and `ClassifySchemaError` while triggering the `normalize-legacy-{kind}-capability-packs` migration proposal and keeping `ReportHasFailures` `false`.
     * Do NOT add the 5 folded packs to `RemovedCapabilityPacks`: their core instruction files (`browser-verification.instructions.md`, `continuous-learning.instructions.md`, `strict-safety.instructions.md`, `release-observability.instructions.md`) remain valid core artifacts when present in `manifest.artifacts[]`.
     * Add `TestFoldedCoreCapabilityPacksLegacyTolerance` in `internal/schemacontracts/schemacontracts_test.go` covering `config`, `manifest`, and `profile` documents that still list the 5 folded pack names.
  4. **`internal/deploy/deploy.go` and `internal/deploy/deploy_test.go`**:
     * Add `isFoldedCorePack(packID string) bool` delegating to `verifyworkspace.IsFoldedCorePack(packID)`.
     * In `RunInstall` Phase 4 (`scaffold`):
       * When `--packs` is omitted and `selectedPacks` is empty because `opts.Preset` is `"starter"` or `"standard"`, log `"  [..]   %s preset with no explicit packs: no capability packs by default.\n"` rather than warning that preset defaults could not be enumerated.
       * When `--packs` is `"all"`, `RegistryPacks` returns the 3 external-tool packs (`agent-engram`, `backlogit`, `graphtor-docs`).
       * When `--packs` explicitly includes any of the 5 folded pack names, emit `warnf("FOLDED_CORE_PACK: %s is now part of the core harness (ignored as capability pack)", p)` and skip adding it to `selectedPacks` instead of failing with `ExitScaffold`.
     * Update `internal/deploy/deploy_test.go` (`TestRunInstallFromZipBundle` and `TestLoadEnvLocalAndInstallEdgeCases`) to expect `len(rep.SelectedPacks) == 3` (`agent-engram`, `backlogit`, `graphtor-docs`) for `full` preset and `--packs all`, and add a test case verifying that passing folded pack names in `--packs` (`"backlogit,strict-safety,continuous-learning"`) succeeds with `ExitOK` and leaves `selectedPacks == ["backlogit"]`.
  5. **`internal/verifyworkspace/skillrefs.go` and `internal/verifyworkspace/skillrefs_test.go`**:
     * Add `CoreTemplateSkillNames(gsdHome, workspacePath string) ([]string, error)` in `internal/verifyworkspace/skillrefs.go` returning the sorted list of all skill directory names in `templates/skills/` that contain `SKILL.md.tmpl`. Retain `SkillRefKnownTemplate` in `CheckAgentSkillReferences` for partial/starter target workspaces that install only a subset of primitives.
     * In `internal/verifyworkspace/skillrefs_test.go`, add `TestSkillRefsAllCoreTemplateSkillsResolveInstalled` verifying that when all core template skills from `CoreTemplateSkillNames` are installed in `.github/skills/`, every reference resolves `SkillRefInstalled` (`"INSTALLED"`), and strengthen `TestSkillRefsLiveWorkspaceHasNoDangling` to assert that every agent-to-skill reference in the live repository resolves `SkillRefInstalled` (`"INSTALLED"`) with zero `DANGLING` and zero `KNOWN_TEMPLATE` statuses.
* **Acceptance Criteria**:
  * `templates/packs/capability-pack-registry.yaml` lists only `agent-engram`, `backlogit`, and `graphtor-docs` and validates against `schemas/capability-pack-registry.schema.json`.
  * `go test ./internal/verifyworkspace/... ./internal/schemacontracts/... ./internal/deploy/...` and `go test ./...` pass with zero failures.

### Unit U2 (`212.002-T`): Render and Install the 14 Remaining Core Template Skills (+ 2 `skill-search` Scripts) and 4 Core Instruction Files into `.github/skills/` and `.github/instructions/`, Register Manifest Checksums, and Tighten `verify_test.go`

* **Size / Complexity**: `M` / `low`
* **Declared Surface**: `harness-surface:none` (touches `templates/skills/*/SKILL.md.tmpl`, `templates/instructions/*.instructions.md.tmpl`, `.github/skills/*/SKILL.md`, `.github/instructions/*.instructions.md`, `scripts/search.{ps1,sh}`, `.gsd/harness-manifest.yaml`, and `internal/verifyworkspace/verify_test.go` only; zero production `.go` files; takes the code route with `harness-ready` and an empty expected-RED roster per P-004 item 4)
* **Depends On**: U1 (`212.001-T`)
* **Owned Files**:
  * `templates/skills/brainstorm/SKILL.md.tmpl` and `.github/skills/brainstorm/SKILL.md`
  * `templates/skills/browser-automation/SKILL.md.tmpl` and `.github/skills/browser-automation/SKILL.md`
  * `templates/skills/build-feature/SKILL.md.tmpl` and `.github/skills/build-feature/SKILL.md`
  * `templates/skills/compound/SKILL.md.tmpl` and `.github/skills/compound/SKILL.md`
  * `templates/skills/compound-refresh/SKILL.md.tmpl` and `.github/skills/compound-refresh/SKILL.md`
  * `templates/skills/doc-review/SKILL.md.tmpl` and `.github/skills/doc-review/SKILL.md`
  * `templates/skills/evolve/SKILL.md.tmpl` and `.github/skills/evolve/SKILL.md`
  * `templates/skills/harness-doctor/SKILL.md.tmpl` and `.github/skills/harness-doctor/SKILL.md`
  * `templates/skills/iterative-experiment/SKILL.md.tmpl` and `.github/skills/iterative-experiment/SKILL.md`
  * `templates/skills/learn/SKILL.md.tmpl` and `.github/skills/learn/SKILL.md`
  * `templates/skills/observe/SKILL.md.tmpl` and `.github/skills/observe/SKILL.md`
  * `templates/skills/safety-modes/SKILL.md.tmpl` and `.github/skills/safety-modes/SKILL.md`
  * `templates/skills/security-audit/SKILL.md.tmpl` and `.github/skills/security-audit/SKILL.md`
  * `templates/skills/skill-search/SKILL.md.tmpl`, `.github/skills/skill-search/SKILL.md`, `scripts/search.ps1`, and `scripts/search.sh`
  * `templates/instructions/browser-verification.instructions.md.tmpl` and `.github/instructions/browser-verification.instructions.md`
  * `templates/instructions/continuous-learning.instructions.md.tmpl` and `.github/instructions/continuous-learning.instructions.md`
  * `templates/instructions/strict-safety.instructions.md.tmpl` and `.github/instructions/strict-safety.instructions.md`
  * `templates/instructions/release-observability.instructions.md.tmpl` and `.github/instructions/release-observability.instructions.md`
  * `.gsd/harness-manifest.yaml`
  * `internal/verifyworkspace/verify_test.go`
* **Execution Posture**: verification-backed template rendering, manifest registration, and exact final-count test tightening
* **Changes**:
  1. **Template hygiene and core-protocol header migration in `templates/skills/` and `templates/instructions/` before rendering**:
     * Promote the leading `## <Title>` heading (first heading after YAML frontmatter) to `# <Title>` in the 9 skill templates that currently begin with H2 (`brainstorm`, `build-feature`, `compound`, `compound-refresh`, `evolve`, `learn`, `observe`, `safety-modes`, `skill-search`) so both the `.tmpl` sources and the rendered `.github/skills/<name>/SKILL.md` files satisfy `MD041`/`MD025`/`MD001` (P-008) and remain byte-identical under `renderTemplate`.
     * In `templates/skills/doc-review/SKILL.md.tmpl` (lines 33–34, 190–194, 287), state that when `{{ALT_DOC_REVIEW_PROVIDER}}` or `{{ALT_DOC_REVIEW_FAMILY}}` resolves to an empty string or `"none"`, the skill falls back to Tier 2 defaults (matching U1's `"none"` default binding).
     * In `templates/skills/brainstorm/SKILL.md.tmpl` (lines 219–223), replace `{{OP_CREATE_MCP}}` and `{{STATUS_QUEUED}}` inside the `When backlog-md is the installed backlog tool` sentence with `backlog-md`'s literal `task_create` and `"To Do"` (keeping `{{STATUS_QUEUED}}` in the generic backlog-tool sentence at line 218), avoiding the `backlog-md` mis-rendering defect fixed in PR #409 while keeping `.tmpl` and `.github/skills/brainstorm/SKILL.md` in byte-exact render parity.
     * In `templates/skills/safety-modes/SKILL.md.tmpl` (lines 34–37, 127–148), replace `"When the strict-safety capability pack is installed"` / `"When the strict-safety capability pack is enabled"` with core protocol wording: agents always follow `.github/instructions/strict-safety.instructions.md` to classify risky work as `ProposedAction` entries with `ActionRisk` and `ActionResult`, and when `strict_safety.enabled` is `true` (or as part of the core strict-safety decision gate) the safety checklist operates as a hard decision gate alongside Constitutional Principle VII.
     * In the 4 core instruction templates (`templates/instructions/browser-verification.instructions.md.tmpl`, `templates/instructions/continuous-learning.instructions.md.tmpl`, `templates/instructions/strict-safety.instructions.md.tmpl`, and `templates/instructions/release-observability.instructions.md.tmpl`, including line 28 of `release-observability.instructions.md.tmpl`), replace `"Use these rules when the workspace enabled the <pack> capability pack"` / `"This pack ..."` with core harness instruction headers stating that these rules are part of the core harness and apply whenever the corresponding surface or primitive is in play (browser-backed UI runtime verification for `browser-verification`; recurring-practice observation and instinct promotion for `continuous-learning`; elevated-risk or destructive work classification for `strict-safety`; runtime-affecting or deployment-sensitive release units for `release-observability`).
  2. **Manifest `variables_used`**:
     * Add the 24 resolved variables required by the 14 skills and 4 core instructions to `variables_used` in `.gsd/harness-manifest.yaml` (`HARNESS_MANIFEST_PATH`, `GSD_VERSION`, `ALT_DOC_REVIEW_PROVIDER`, `ALT_DOC_REVIEW_FAMILY`, `AGENTIC_CONFIG_GLOB`, `FILE_EXT`, `SOURCE_GLOB`, `DOCS_SECURITY`, `SECURITY_CONFIG_RULES`, `SECURITY_OWASP_PATTERNS`, `BROWSER_CLI`, `BROWSER_HEADLESS_FLAG`, `CONTINUOUS_LEARNING_DIR`, `CONTINUOUS_LEARNING_CAPTURE_HOOKS`, `CONTINUOUS_LEARNING_ENVIRONMENT_ADAPTER`, `CONTINUOUS_LEARNING_PROMOTION_THRESHOLD`, `EXPERIMENT_BRANCH_PREFIX`, `EXPERIMENT_RESULTS_DIR`, `STATUS_QUEUED`, `OP_CREATE_MCP`, `FIELD_TITLE`, `FIELD_DESCRIPTION`, `FIELD_STATUS`, `FIELD_LABELS`), using the exact single-line backtick-free and pipe-free strings for `SECURITY_CONFIG_RULES` and `SECURITY_OWASP_PATTERNS` defined in U1.
  3. **Render 14 skills, copy 2 `skill-search` companion scripts, and render 4 core instructions**:
     * Render all 14 skill templates with LF line endings into `.github/skills/<name>/SKILL.md`:
       `brainstorm`, `browser-automation`, `build-feature`, `compound`, `compound-refresh`, `doc-review`, `evolve`, `harness-doctor`, `iterative-experiment`, `learn`, `observe`, `safety-modes`, `security-audit`, and `skill-search`.
     * Copy `templates/skills/skill-search/scripts/search.ps1` and `templates/skills/skill-search/scripts/search.sh` with LF line endings into `scripts/search.ps1` and `scripts/search.sh`.
     * Render the 4 core instruction templates with LF line endings into `.github/instructions/browser-verification.instructions.md`, `.github/instructions/continuous-learning.instructions.md`, `.github/instructions/strict-safety.instructions.md`, and `.github/instructions/release-observability.instructions.md`.
  4. **Register all 20 artifacts in `.gsd/harness-manifest.yaml`**:
     * Register all 14 `.github/skills/<name>/SKILL.md` entries in `.gsd/harness-manifest.yaml` `artifacts:` with their primitive number, `template: "skills/<name>/SKILL.md.tmpl"`, LF-normalized SHA-256 `checksum`, and provenance `note`; `scripts/search.ps1` and `scripts/search.sh` with `primitive: 6` and `template: "skill-search pack script"`; and the 4 core instruction files (`.github/instructions/browser-verification.instructions.md` `primitive: 7`, `.github/instructions/continuous-learning.instructions.md` `primitive: 1`, `.github/instructions/strict-safety.instructions.md` `primitive: 5`, `.github/instructions/release-observability.instructions.md` `primitive: 10`) with `template: "instructions/<name>.instructions.md.tmpl"` and LF-normalized SHA-256 checksums.
  5. **Tighten `internal/verifyworkspace/verify_test.go` to exact final counts and unconditional core-skill verification**:
     * Replace U1's transitional `len(rend) >= 64` check in `TestVerifyWorkspaceOnRepository` (`internal/verifyworkspace/verify_test.go`) with the exact final post-U2 counts: `len(rend) == 84`, `len(skip) == 12`, and `len(manifestArtifacts) == 96` (`len(rend)+len(skip) == 96`), and unconditionally assert (with no `if len(rend) >= ...` guard) that all 29 `CoreTemplateSkillNames` exist in `.github/skills/<name>/SKILL.md` and all 4 core instruction files (`browser-verification.instructions.md`, `continuous-learning.instructions.md`, `strict-safety.instructions.md`, `release-observability.instructions.md`) exist in `.github/instructions/` and in `manifest.artifacts[]`.
     * Add `TestAgentSkillReferencesDogfoodWorkspace` in `internal/verifyworkspace/verify_test.go` unconditionally asserting that all 15 template skills + 4 global skills (`19` total core skills from the `155.005-T` probe table, and all `29` `CoreTemplateSkillNames` + `4` global skills = `33` total skills in `.github/skills/`) exist on disk in `.github/skills/<name>/SKILL.md` and that `CheckAgentSkillReferences(home, home)` returns zero failures with every reference in `rep.Refs` resolving `SkillRefInstalled` (`"INSTALLED"`) — zero `KNOWN_TEMPLATE` exemptions allowed in the dogfood workspace once U2 completes.
* **Acceptance Criteria**:
  * All 14 newly installed `.github/skills/<name>/SKILL.md` files, `scripts/search.{ps1,sh}`, and the 4 core instruction files (`.github/instructions/{browser-verification,continuous-learning,strict-safety,release-observability}.instructions.md`) exist on disk, bringing `.github/skills/` to all 29 template skills + 4 global skills (`33` total skills; all `19` core skills from the `155.005-T` probe table `INSTALLED`).
  * `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` reports `0` blockers, `0` strict schema blockers, `0` unresolved placeholders, `84` rendered artifacts (`64 + 14 skills + 2 skill-search scripts + 4 core instructions`), `12` skipped artifacts (`96` total manifest entries), and `unchanged` checksum status for all 20 newly registered artifacts.
  * `TestVerifyWorkspaceOnRepository` and `TestAgentSkillReferencesDogfoodWorkspace` in `internal/verifyworkspace/verify_test.go` pass (`go test ./internal/verifyworkspace/... ./internal/frontmatter/...`).

### Unit U3 (`212.003-T`): Migrate Consumer Activation Conditions to Core Protocols, Update `install-harness` / `tune-harness` / `workspace-discovery` Skills and Docs, and Verify Fresh `standard` Install (`capability_packs: []`)

* **Size / Complexity**: `M` / `low`
* **Declared Surface**: `harness-surface:none` (touches `templates/foundation/*.tmpl`, `templates/instructions/adversarial-review.instructions.md.tmpl`, `templates/skills/{runtime-verification,review,operational-closure,plan-harden}/SKILL.md.tmpl`, `AGENTS.md`, `.github/skills/*/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/agents/auto-mergeinstall.agent.md`, `.github/instructions/harness-architecture.instructions.md`, `docs/*.md`, `CHANGELOG.md`, `.gsd/harness-manifest.yaml`, and `internal/verifyworkspace/verify_test.go` only; zero production `.go` files; takes the code route with `harness-ready` and an empty expected-RED roster per P-004 item 4)
* **Depends On**: U2 (`212.002-T`)
* **Owned Files**:
  * `templates/foundation/AGENTS.md.tmpl` and `AGENTS.md`
  * `templates/foundation/copilot-instructions.md.tmpl`
  * `templates/instructions/adversarial-review.instructions.md.tmpl`
  * `templates/skills/runtime-verification/SKILL.md.tmpl` and `.github/skills/runtime-verification/SKILL.md`
  * `templates/skills/review/SKILL.md.tmpl` and `.github/skills/review/SKILL.md`
  * `templates/skills/operational-closure/SKILL.md.tmpl` and `.github/skills/operational-closure/SKILL.md`
  * `templates/skills/plan-harden/SKILL.md.tmpl` and `.github/skills/plan-harden/SKILL.md`
  * `.github/skills/install-harness/SKILL.md`
  * `.github/skills/tune-harness/SKILL.md`
  * `.github/skills/workspace-discovery/SKILL.md`
  * `.github/prompts/install-harness.prompt.md`
  * `.github/agents/auto-mergeinstall.agent.md`
  * `.github/instructions/harness-architecture.instructions.md`
  * `docs/capability-packs.md`
  * `docs/installation.md`
  * `CHANGELOG.md`
  * `.gsd/harness-manifest.yaml`
  * `internal/verifyworkspace/verify_test.go`
* **Execution Posture**: consumer activation migration, global skill/prompt/agent/doc synchronization, manifest checksum verification, and fresh `standard` installation verification
* **Changes**:
  1. **Migrate consumer activation conditions in foundation, instruction, and skill templates + installed mirrors**:
     * **`templates/foundation/AGENTS.md.tmpl` (lines 56–59, 117–190) and `AGENTS.md`**:
       * In `templates/foundation/AGENTS.md.tmpl`: replace `"When the strict-safety capability pack is installed"` at line 56 with unconditional core protocol wording (`For elevated-risk or destructive work, agents MUST also follow .github/instructions/strict-safety.instructions.md...`); rename the 5 folded sections at lines 117–175 from `### Capability Overlay — <name>` (`"When the <name> capability pack is installed..."`) to `### Core Protocol — <Name>` (`Browser Verification`, `Continuous Learning`, `Strict Safety`, `Release Observability`, `Adversarial Review`) activated by their core surface/primitive condition rather than a capability pack; and update `### Capability Overlay Interaction Rules` (lines 187–189) so `strict-safety` is referenced as a core protocol rather than `"when strict-safety is enabled"`.
       * In `AGENTS.md`: note in `## Enabled Capability Packs` that capability packs are strictly external-tool integrations (`backlogit`, `agent-engram`, `graphtor-docs`), while core workflow protocols (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) are always active as part of the core harness.
     * **`templates/foundation/copilot-instructions.md.tmpl` (lines 123–170) and `templates/instructions/adversarial-review.instructions.md.tmpl` (lines 8–10)**:
       * In `templates/foundation/copilot-instructions.md.tmpl`: migrate the `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and `adversarial-review` sections from `"When the workspace enabled the <pack> capability pack:"` to core workflow protocol conditions.
       * In `templates/instructions/adversarial-review.instructions.md.tmpl`: replace `"Use these rules when the workspace has enabled the adversarial-review capability pack"` with core harness instruction wording for multi-model review escalation.
     * **`templates/skills/runtime-verification/SKILL.md.tmpl` (lines 5, 43–57, 106) and `.github/skills/runtime-verification/SKILL.md`**:
       * Promote leading `## Runtime Verification` to `# Runtime Verification` in `templates/skills/runtime-verification/SKILL.md.tmpl` for byte-exact parity with `.github/skills/runtime-verification/SKILL.md` and P-008 compliance.
       * Migrate lines 43–57 and line 106 in both `.tmpl` and mirror from `"When the {browser-verification,strict-safety,release-observability} capability pack is installed/enabled"` to core surface/primitive conditions (`When verifying browser-visible UI flows`, `When verification covers elevated-risk or destructive work`, `When verifying runtime-affecting or deployment-sensitive changes`, and `Use **browser** mode only when browser tooling is available for the target web UI surface`).
     * **`templates/skills/review/SKILL.md.tmpl` (lines 11–14, 198–200) and `.github/skills/review/SKILL.md`**:
       * Migrate lines 11–14 from `"When the strict-safety capability pack is installed, also follow .github/instructions/strict-safety.instructions.md"` to unconditional core review protocol wording, and migrate lines 198–200 from `"When the adversarial-review capability pack is installed and this review surfaces 3 or more P0/P1 findings"` to `"When this review surfaces 3 or more P0/P1 findings (or the diff touches security-sensitive or compliance-critical surfaces), recommend escalation to the adversarial-review agent for multi-model consensus validation before blocking the build"` in both `.tmpl` and mirror.
     * **`templates/skills/operational-closure/SKILL.md.tmpl` (lines 5, 38–54) and `.github/skills/operational-closure/SKILL.md`**:
       * Promote leading `## Operational Closure` to `# Operational Closure` in `templates/skills/operational-closure/SKILL.md.tmpl` for byte-exact parity with `.github/skills/operational-closure/SKILL.md` and P-008 compliance.
       * Migrate lines 38–54 in both `.tmpl` and mirror from `"When the {browser-verification,strict-safety,release-observability} capability pack is installed"` to core surface/primitive conditions (`When browser runtime surfaces were verified`, `For elevated-risk changes, follow .github/instructions/strict-safety.instructions.md`, `For runtime-affecting or deployment-sensitive release units, follow .github/instructions/release-observability.instructions.md`).
     * **`templates/skills/plan-harden/SKILL.md.tmpl` (lines 42–45) and `.github/skills/plan-harden/SKILL.md`**:
       * Migrate lines 42–45 in both `.tmpl` and mirror from `"When the strict-safety capability pack is installed, also follow .github/instructions/strict-safety.instructions.md"` to unconditional core protocol wording (`Follow .github/instructions/strict-safety.instructions.md: classify risky actions, approval boundaries, and expected rollback states explicitly rather than leaving them implicit`).
  2. **`.github/skills/install-harness/SKILL.md`, `.github/prompts/install-harness.prompt.md`, and `.github/agents/auto-mergeinstall.agent.md`**:
     * Update the `capability_packs` input parameter, Step 1.3 preset table, Step 2.2 core instructions list, and Step 2.5 overlay tables in `.github/skills/install-harness/SKILL.md` (and the matching `capability_packs` lists and post-install notes in `.github/prompts/install-harness.prompt.md` and `.github/agents/auto-mergeinstall.agent.md`) so only external-tool integrations (`agent-engram`, `backlogit`, `graphtor-docs`) are capability packs (`full` preset defaults to `agent-engram`, `backlogit`, `graphtor-docs`; `standard` and `starter` default to `[]`), while the 4 core instruction files (`browser-verification.instructions.md`, `continuous-learning.instructions.md`, `strict-safety.instructions.md`, `release-observability.instructions.md`) and all 14 previously pack/conditional template skills are installed as part of the standard core harness install set. Also note in `install-harness/SKILL.md` that `{{ALT_DOC_REVIEW_PROVIDER}}` / `{{ALT_DOC_REVIEW_FAMILY}}` default to `"none"` (or empty string), triggering Tier 2 fallback in `doc-review`.
     * Add a `Folded Core Packs` legacy-tolerance rule alongside `Retired capability packs`: when an operator or retained config/profile passes one of the 5 folded pack names, log `FOLDED_CORE_PACK: <pack> is now part of the core harness (ignored as capability pack)`, drop it from `capability_packs`, and continue.
  3. **`.github/skills/tune-harness/SKILL.md` and `.github/skills/workspace-discovery/SKILL.md`**:
     * In `workspace-discovery/SKILL.md`: recommend only external-tool capability packs (`agent-engram`, `backlogit`, `graphtor-docs`) in `harness_recommendations.capability_packs`; treat runtime/safety/observability/learning signals as core primitive configuration signals; ignore the 5 folded pack names from legacy profiles with `FOLDED_CORE_PACK`.
     * In `tune-harness/SKILL.md`: treat the 5 folded pack names in legacy configs/manifests/profiles as non-blocking `legacy-*-capability-pack` compatibility drift (proposing removal of the redundant `capability_packs` list entries while keeping the core instructions and skills installed).
  4. **`.github/instructions/harness-architecture.instructions.md`**:
     * Note: `.github/instructions/harness-architecture.instructions.md` is a source-controlled global instruction definition (`template: "global instruction definition"` in `.gsd/harness-manifest.yaml`, with no `.tmpl` counterpart). Update its Capability-Pack Overlay Model and Primitive 1/5/7/10 sections so capability packs are defined strictly as external-tooling integrations (`agent-engram`, `backlogit`, `graphtor-docs`), while `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`, and `observe`/`learn`/`evolve` are documented as core primitive capabilities.
  5. **`docs/capability-packs.md`, `docs/installation.md`, and `CHANGELOG.md`**:
     * In `docs/capability-packs.md`: restrict the `Current packs in gsd` table to `agent-engram`, `backlogit`, and `graphtor-docs`; add a `Folded into the Core Harness Set (219-S / 212-F)` section explaining that `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and `adversarial-review` (plus the 4 core instruction files and all 14 remaining template skills) are now part of the core harness set and detailing the non-blocking legacy tolerance in `verify-workspace` and `gsd install`.
     * In `docs/installation.md`: update the `--packs` and `scaffold` phase documentation to state that capability packs are external tool integrations (`agent-engram`, `backlogit`, `graphtor-docs`), while all internal skills and guardrails install with the core harness.
     * In `CHANGELOG.md`: add an entry under `## [Unreleased]` documenting the core harness consolidation and external-tool-only capability pack boundary (`219-S` / `212-F`, `044-DL`).
  6. **Refresh `.gsd/harness-manifest.yaml` checksums and verify a fresh `standard` installation with `capability_packs: []`**:
     * Refresh the LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml` for `AGENTS.md`, `.github/skills/runtime-verification/SKILL.md`, `.github/skills/review/SKILL.md`, `.github/skills/operational-closure/SKILL.md`, `.github/skills/plan-harden/SKILL.md`, `.github/skills/install-harness/SKILL.md`, `.github/skills/tune-harness/SKILL.md`, `.github/skills/workspace-discovery/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/agents/auto-mergeinstall.agent.md`, and `.github/instructions/harness-architecture.instructions.md`.
     * Add `TestStandardPresetNoCapabilityPacksCoreProtocolsActive` in `internal/verifyworkspace/verify_test.go` (and run a fresh `gsd install --workspace <tmp> --preset standard --register none` verification) confirming that a fresh `standard` installation with no capability packs (`capability_packs: []`) renders and validates `AGENTS.md`, the 4 core instruction files (`browser-verification.instructions.md`, `continuous-learning.instructions.md`, `strict-safety.instructions.md`, `release-observability.instructions.md`), and the core skills (`runtime-verification`, `review`, `operational-closure`, `plan-harden`, `safety-modes`) with `status == "PASS"`, `0` blockers, `0` unresolved placeholders, and zero `"capability pack is installed"` / `"enabled the <pack> capability pack"` gating on any of the 5 folded core protocols.
* **Acceptance Criteria**:
  * All consumer templates (`AGENTS.md.tmpl`, `copilot-instructions.md.tmpl`, `adversarial-review.instructions.md.tmpl`, `runtime-verification/SKILL.md.tmpl`, `review/SKILL.md.tmpl`, `operational-closure/SKILL.md.tmpl`, `plan-harden/SKILL.md.tmpl`) and their installed mirrors activate the 5 folded core protocols by surface/primitive condition rather than capability-pack presence, and `TestStandardPresetNoCapabilityPacksCoreProtocolsActive` passes on a fresh `standard` workspace with `capability_packs: []`.
  * All updated skills, prompts, agents, instructions, and docs consistently state that only `agent-engram`, `backlogit`, and `graphtor-docs` are capability packs and that the 5 former internal packs + 4 core instructions + 14 template skills belong to the core harness set.
  * `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` reports `0` blockers, `0` strict schema blockers, `84` rendered artifacts, `12` skipped artifacts (`96` total manifest entries), and `0` `user-modified` checksum drift entries.
  * All edited Markdown files pass `MD001`, `MD025`, and `MD041` (P-008) and `go test ./...` passes.

## Dependency Graph

```text
U1 / 212.001-T (Registry + Go verifier/schemacontracts/deploy + skillrefs tests + transitional verify_test.go count)
  └──> U2 / 212.002-T (Render & install 14 core template skills + 2 scripts + 4 core instructions + manifest checksums + tighten verify_test.go to 84/12/96 & unconditional TestAgentSkillReferencesDogfoodWorkspace)
         └──> U3 / 212.003-T (Migrate consumer activation conditions + update install/tune/discovery skills, harness-architecture, docs, CHANGELOG + manifest checksums + TestStandardPresetNoCapabilityPacksCoreProtocolsActive)
```

The dependency graph is linear and acyclic (`212.001-T -> 212.002-T -> 212.003-T`), with single-task
sequential ownership of `.gsd/harness-manifest.yaml` and `internal/verifyworkspace/verify_test.go` across the chain.

## Plan Hardening

### Hardening Need and Risk Triggers (P-006)

`Requires plan hardening: yes` because this plan modifies:

1. **The capability-pack registry and Go installer/verifier contracts** (`templates/packs/capability-pack-registry.yaml`, `internal/verifyworkspace/`, `internal/schemacontracts/`, `internal/deploy/`).
2. **Multiple skill/instruction/foundation template families and the installed dogfood harness manifest** (14 rendered skills in `.github/skills/`, 2 `skill-search` scripts in `scripts/`, 4 rendered core instruction files in `.github/instructions/`, consumer activation migrations in `AGENTS.md` and 4 installed skills, plus `.gsd/harness-manifest.yaml`).
3. **Cross-artifact migration / backward-compatibility behavior** for existing workspaces whose `.gsd/config.yaml`, `.gsd/harness-manifest.yaml`, or `.gsd/workspace-profile.yaml` still list any of the 5 folded pack names.

### Protected Invariants

* **INV-CP-1 (External-Tool Boundary)**: `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` contain **only** `agent-engram`, `backlogit`, and `graphtor-docs`.
* **INV-CP-2 (Frozen Historical Schema Immutability)**: No file under `schemas/` is mutated in place; existing `schemas/capability-pack-registry.schema.json` and versioned `schemas/harness-config/*.schema.json`, `schemas/harness-manifest/*.schema.json`, and `schemas/workspace-profile/*.schema.json` remain byte-identical.
* **INV-CP-3 (Graceful Legacy Tolerance, Non-Blocking)**: A workspace config, manifest, or profile listing any of `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, or `adversarial-review` produces a non-blocking `legacy-*-capability-pack` warning and migration proposal (`ReportHasFailures == false`), and `gsd install --packs` skips folded pack names with a `FOLDED_CORE_PACK` warning rather than exiting non-zero.
* **INV-CP-4 (Core Instruction Installation & Preservation)**: Unlike `RemovedCapabilityPacks` (`agent-intercom`), the 4 core instruction files (`browser-verification.instructions.md`, `continuous-learning.instructions.md`, `strict-safety.instructions.md`, `release-observability.instructions.md`) are installed in `.github/instructions/`, registered in `.gsd/harness-manifest.yaml`, and NOT flagged as removed/orphan overlays when listed in `manifest.artifacts[]`, and all consumer templates (`AGENTS.md.tmpl`, `copilot-instructions.md.tmpl`, `runtime-verification`, `review`, `operational-closure`, `plan-harden`, `safety-modes`) activate them via core surface/primitive conditions even when `capability_packs: []`.
* **INV-CP-5 (Zero Unresolved Placeholders, P-008 Heading Conformance & Exact Final Verification)**: Every newly installed or updated `.github/skills/<name>/SKILL.md` and `.github/instructions/<name>.instructions.md` file renders with zero unresolved `{{...}}` placeholders outside fenced code blocks, starts with a single `# <Title>` H1 after YAML frontmatter (`MD041`/`MD025`/`MD001`), and matches its LF-normalized SHA-256 checksum in `.gsd/harness-manifest.yaml`; `TestVerifyWorkspaceOnRepository` and `TestAgentSkillReferencesDogfoodWorkspace` unconditionally enforce the exact post-U2 counts (`84` rendered, `12` skipped, `96` manifest entries) and `INSTALLED` status for all 19 core skills (`15` template + `4` global) and all 29 `CoreTemplateSkillNames`.

### Reinforcing Instructions and Prior Learnings Consulted

* `docs/compound/2026-10-25-capability-pack-attribution-source.md` — exact inventory of the 15 template skills (`harness-architect` already installed + 14 uninstalled) and 4 global skills.
* `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` — never mutate frozen versioned schemas in place.
* `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` — compute `.gsd/harness-manifest.yaml` checksums over raw LF bytes and promote leading `##` skill headings to `#`.
* `.github/instructions/harness-architecture.instructions.md` and `.github/policies/workflow-policies.md` (P-002, P-004, P-006, P-008, P-010, P-021).

### Risky Actions (`ProposedAction` / `ActionRisk` / `ActionResult`)

| ProposedAction | Targets | ActionRisk | Approval / Containment | Initial ActionResult |
|---|---|---|---|---|
| **PA-1**: Restrict `templates/packs/capability-pack-registry.yaml` from 8 packs to the 3 external-tool packs (`agent-engram`, `backlogit`, `graphtor-docs`) and update `internal/deploy/` + `internal/verifyworkspace/`. | `templates/packs/capability-pack-registry.yaml`, `internal/deploy/`, `internal/verifyworkspace/` | `moderate` | Authorized by operator directive (`8DEEF042`); paired with `isFoldedCorePack` and `FoldedCoreCapabilityPacks` tolerance in the same commit (`212.001-T`) so no test or CLI caller breaks. | `approved` |
| **PA-2**: Render and install 14 core template skills + 2 `skill-search` scripts + 4 core instruction files, register 20 new `artifacts:` entries + 24 `variables_used` in `.gsd/harness-manifest.yaml`, and tighten `verify_test.go` to exact `84`/`12`/`96` counts and unconditional `TestAgentSkillReferencesDogfoodWorkspace`. | `templates/skills/*/SKILL.md.tmpl`, `templates/instructions/*.instructions.md.tmpl`, `.github/skills/*/SKILL.md`, `.github/instructions/*.instructions.md`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go` | `moderate` | Sequenced after U1 (`deriveTemplateVariables` and transitional `TestVerifyWorkspaceOnRepository` count check); verified with `gsd verify-workspace` and `go test ./internal/verifyworkspace/...`. | `approved` |
| **PA-3**: Migrate consumer activation conditions in `AGENTS.md.tmpl` (+ `AGENTS.md`) and 4 installed skills (`runtime-verification`, `review`, `operational-closure`, `plan-harden`), update global installer/tuner/discovery skills and `harness-architecture.instructions.md`, refresh `.gsd/harness-manifest.yaml` checksums, and verify on a fresh `standard` installation with `capability_packs: []`. | `templates/foundation/*.tmpl`, `templates/skills/*/SKILL.md.tmpl`, `AGENTS.md`, `.github/skills/*/SKILL.md`, `.github/instructions/harness-architecture.instructions.md`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go` | `low` | Single-task sequential ownership of `.gsd/harness-manifest.yaml` and `internal/verifyworkspace/verify_test.go` in U3 (after U2 completes); verified by `TestVerifyWorkspaceOnRepository` and `TestStandardPresetNoCapabilityPacksCoreProtocolsActive`. | `approved` |

### Added Verification, Monitoring, Rollback, and Operator Checkpoints

* **Environment Prechecks**:
  * Confirm `go test ./internal/verifyworkspace/... ./internal/schemacontracts/... ./internal/deploy/... ./internal/frontmatter/...` passes before and after each unit.
  * Run `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` after U2 and U3 to confirm `0` blockers, `0` strict schema blockers, `0` unresolved placeholders, `84` rendered artifacts, `12` skipped artifacts (`96` total manifest entries), and `0` `user-modified` checksum entries.
* **Negative & Boundary Tests Added Across U1–U3**:
  * `TestSupportedCapabilityPacksMatchRegistry` (U1): fails if `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` diverge or include any of the 5 folded internal packs.
  * `TestFoldedCoreCapabilityPacksLegacyTolerance` (U1): verifies `config`, `manifest`, and `profile` maps containing `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and `adversarial-review` produce `legacy-*-capability-pack` warnings and `normalize-legacy-*-capability-packs` migration proposals with zero strict schema blockers.
  * `TestLoadEnvLocalAndInstallEdgeCases` (U1): verifies `gsd install --packs "backlogit,strict-safety,continuous-learning"` logs `FOLDED_CORE_PACK` warnings and succeeds with `SelectedPacks == ["backlogit"]`.
  * `TestSkillRefsAllCoreTemplateSkillsResolveInstalled` (U1) & `TestAgentSkillReferencesDogfoodWorkspace` (U2): verifies all 29 template skills in `templates/skills/` and all 19 core skills from the `155.005-T` table (`15` template + `4` global) exist on disk in `.github/skills/` and resolve `SkillRefInstalled` (`"INSTALLED"`) with zero `KNOWN_TEMPLATE` exemptions.
  * `TestStandardPresetNoCapabilityPacksCoreProtocolsActive` (U3): verifies a fresh `standard` installation with `capability_packs: []` renders and validates the core foundation, instruction, and skill artifacts with `status == "PASS"` and keeps the 5 folded core protocols active without capability-pack guards.
* **Monitoring & Rollback**:
  * **Monitoring signals**: `verify-workspace` `targeted_checks.agent_skill_references`, `targeted_checks.frontmatter_conformity`, `checksum_scan`, and `rendered` count (`84`).
  * **Rollback triggers**: any `strict_schema_blockers`, `blockers`, `unresolved` placeholders, or `DANGLING` skill references in `verify-workspace` or CI (`test` / `markdownlint` jobs).
  * **Rollback procedure**: `git revert` the shipment merge commit (or per-task commits on the feature branch before merge). Because frozen schemas are untouched and legacy tolerance is additive, reverting cleanly restores the 8-pack registry and manifest state.
  * **Owner & Validation Window**: Ship agent / operator; validated immediately in pre-PR local review, `gsd verify-workspace`, and PR CI (`test`, `markdownlint`, `topology-check`, `ci-gate`).
* **Review-Gate Capability Risks**:
  * Subagent dispatch is available in this Stage session (`TOOL_OK: reviewer-subagent-dispatch`). All 5 review personas (`Architecture Strategist`, `Scope Boundary Auditor`, `Constitution Reviewer`, `Template Integrity Reviewer`, `Schema-CLI-Docs Coupling Reviewer`) are dispatched in parallel (`dispatch_mode: multi-agent`), and literal `dispatch_mode:` and `decision:` markers are recorded in both `docs/reviews/2026-10-26-core-harness-consolidation-external-capability-packs-plan-review.md` and the `## Plan Review` section below.
* **Unresolved Operator Decisions**: None. The operator directive (`8DEEF042`) explicitly settled the external-tool capability pack boundary.

Requires plan hardening: yes

## Plan Review

dispatch_mode: multi-agent
TOOL_OK: reviewer-subagent-dispatch
Dispatched personas (5): Architecture Strategist, Scope Boundary Auditor, Constitution Reviewer,
Template Integrity Reviewer, Schema-CLI-Docs Coupling Reviewer.
Review artifact: `docs/reviews/2026-10-26-core-harness-consolidation-external-capability-packs-plan-review.md`

### Cycle 1 Findings & Dispositions

decision: FAIL (2 P1, 5 P2, 5 P3)

| ID | Sev | Persona | Finding | Disposition |
|---|---|---|---|---|
| F1 | P1 | Template Integrity / Scope Boundary / Schema-CLI-Docs Coupling | Unit U2 (`212.002-T`) installed `.github/skills/skill-search/SKILL.md` without its two mandatory companion scripts `scripts/search.ps1` and `scripts/search.sh` (`templates/skills/skill-search/scripts/search.{ps1,sh}`), which `skill-search/SKILL.md` invokes, `install-harness` Step 2.4 requires copying, `tune-harness` Step 1.4 item 6 treats as P0 Breaking if absent, and `internal/verifyworkspace/verify.go` (`resolveSourceTemplate`) already resolves via `template: "skill-search pack script"`. | **FIXED**: Included `scripts/search.ps1` and `scripts/search.sh` in U2's Owned Files and `.gsd/harness-manifest.yaml` registration (`primitive: 6`, `template: "skill-search pack script"`), updating the expected post-U2 `rendered` count from `78` to `80` (`64 + 14 skills + 2 skill-search scripts`). |
| F2 | P1 | Template Integrity | (a) Binding `ALT_DOC_REVIEW_PROVIDER` and `ALT_DOC_REVIEW_FAMILY` to `"none"` in U1/U2 avoids empty backticks when rendered, but `templates/skills/doc-review/SKILL.md.tmpl` and `.github/skills/install-harness/SKILL.md` only specified Tier 2 fallback when those variables were empty strings. (b) `{{SECURITY_CONFIG_RULES}}` and `{{SECURITY_OWASP_PATTERNS}}` are interpolated inside single backticks in Markdown table cells in `security-audit/SKILL.md.tmpl`, so their values must exclude backticks, pipes, and newlines. | **FIXED**: Updated U2 to clarify in `templates/skills/doc-review/SKILL.md.tmpl` (and U3 in `install-harness/SKILL.md`) that both empty strings and `"none"` trigger Tier 2 fallback, and specified exact single-line, backtick-free, pipe-free values for `SECURITY_CONFIG_RULES` and `SECURITY_OWASP_PATTERNS` in U1 and U2. |
| F3 | P2 | Schema-CLI-Docs Coupling | `schemacontracts.RemovedPackSiteKey` (`internal/schemacontracts/schemacontracts.go:404`) only returned a deduplication key for `RemovedPackWarningKind` (`"removed-capability-pack"`), so `VerifyWorkspaceMap` would not deduplicate `legacy-{manifest,config,profile}-capability-pack` warnings across `CollectContractStateWarnings` and `ClassifySchemaError`. | **FIXED**: Specified in U1 (`212.001-T` Change 3) that `RemovedPackSiteKey` is broadened to return `path\|field\|legacy_value` for both `RemovedPackWarningKind` and `legacy-{manifest,config,profile}-capability-pack` warnings. |
| F4 | P2 | Template Integrity | `templates/skills/brainstorm/SKILL.md.tmpl` (lines 219–223) interpolated `{{OP_CREATE_MCP}}` and `{{STATUS_QUEUED}}` inside a clause explicitly scoped to `When backlog-md is the installed backlog tool` (repeating the PR #409 round-3 defect), and `deriveTemplateVariables` lacked a profile fallback for `FORMAT_FIX_COMMAND`. | **FIXED**: Updated U2 to replace `{{OP_CREATE_MCP}}`/`{{STATUS_QUEUED}}` in `brainstorm/SKILL.md.tmpl`'s `backlog-md` clause with `backlog-md`'s literal `task_create` and `"To Do"` (preserving render parity), and added `FORMAT_FIX_COMMAND` fallback derivation in U1 (`deriveTemplateVariables`). |
| F5 | P2 | Scope Boundary / Template Integrity / Schema-CLI-Docs Coupling | Unit U3 (`212.003-T`) updated `install-harness/SKILL.md` without its direct callers `.github/prompts/install-harness.prompt.md` and `.github/agents/auto-mergeinstall.agent.md`, both of which still list all 8 capability packs. | **FIXED**: Added `.github/prompts/install-harness.prompt.md` and `.github/agents/auto-mergeinstall.agent.md` (plus their manifest checksum refreshes) to U3, and added an explicit `## Scope Boundaries` section documenting out-of-scope onboarding/agent prose files. |
| F6 | P2 | Scope Boundary | Clarify why `CheckAgentSkillReferences` retains `SkillRefKnownTemplate` for partial/starter target workspaces while adding a direct check in `TestVerifyWorkspaceOnRepository` that all 29 `CoreTemplateSkillNames` exist in `.github/skills/` in the dogfood repository. | **FIXED**: Updated U1 (`212.001-T`) and U2 (`212.002-T`) and `044-DL` to document `SkillRefKnownTemplate` retention for partial/starter workspaces and unconditionally assert in U2 (`verify_test.go`) that all 29 `CoreTemplateSkillNames` and all 19 core skills are installed in the dogfood repo. |
| F7 | P3 | Architecture / Scope / Constitution | Delegate `verifyworkspace.FoldedCorePacks` -> `schemacontracts.FoldedCoreCapabilityPacks` and `deploy.isFoldedCorePack` -> `verifyworkspace.IsFoldedCorePack`; document the multi-file batch sizing rationale and note that U2/U3 take the standard code route with `harness-ready` and an empty expected-RED roster per P-004 item 4. | **FIXED**: Incorporated across `## Scope Boundaries and Multi-File Batch Sizing Rationale` and Units U1, U2, and U3. |
| F8 | P1 | Copilot PR #12 Review (`PRRT_kwDOVWDC_s6wHKae`) | Removing the 5 folded pack names leaves core protocols inactive because unowned consumers still require those packs (`templates/foundation/AGENTS.md.tmpl:143–176`, `templates/skills/runtime-verification/SKILL.md.tmpl:43–57`, `templates/skills/review/SKILL.md.tmpl:198–200`, `templates/skills/operational-closure/SKILL.md.tmpl:38–54`, `templates/skills/plan-harden/SKILL.md.tmpl:42–45`, `templates/skills/safety-modes/SKILL.md.tmpl`, and the 4 core instruction templates). | **FIXED**: Extended U2 (`212.002-T`) to update the headers of the 4 core instruction templates (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`), render/install `.github/instructions/{browser-verification,continuous-learning,strict-safety,release-observability}.instructions.md`, and register them in `.gsd/harness-manifest.yaml` (`84` rendered, `12` skipped, `96` total), and extended U3 (`212.003-T`) to migrate consumer activation conditions in `AGENTS.md.tmpl` (+ `AGENTS.md`), `copilot-instructions.md.tmpl`, `adversarial-review.instructions.md.tmpl`, `runtime-verification`, `review`, `operational-closure`, and `plan-harden` (+ mirrors and checksums) and verify a fresh `standard` installation with `capability_packs: []` (`TestStandardPresetNoCapabilityPacksCoreProtocolsActive`). |
| F9 | P2 | Copilot PR #12 Review (`PRRT_kwDOVWDC_s6wHKam`) | Keeping a relaxed `len(rend) >= 64` check and gating the all-core-skills assertion behind `len(rend) >= ...` in `verify_test.go` allows removing a newly installed core skill and its manifest entry without failing `TestVerifyWorkspaceOnRepository`. | **FIXED**: Restricted the relaxed count check to U1 (`212.001-T`) as a transitional step only, and gave U2 (`212.002-T`) ownership of `internal/verifyworkspace/verify_test.go` to require the exact final counts (`len(rend) == 84`, `len(skip) == 12`, `len(manifestArtifacts) == 96`) and unconditionally assert in `TestVerifyWorkspaceOnRepository` and `TestAgentSkillReferencesDogfoodWorkspace` that all 15 template skills + 4 global skills (`19` core skills from `155.005-T`, and all `29` `CoreTemplateSkillNames`) exist in `.github/skills/` and resolve `INSTALLED` (zero `KNOWN_TEMPLATE` exemptions). |

### Cycle 2 Verdict (Post-Remediation)

All P1, P2, and P3 findings from the 5 dispatched persona subagents and PR #12 Copilot review have been remediated in
`docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md`,
`docs/decisions/2026-10-26-core-harness-consolidation-external-capability-packs-deliberation.md`,
and the harvested backlog items (`212-F`, `212.001-T`, `212.002-T`, `212.003-T`).
Zero P0 or P1 findings remain.

dispatch_mode: multi-agent
decision: PASS

