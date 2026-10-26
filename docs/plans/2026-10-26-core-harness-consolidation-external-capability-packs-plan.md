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
| **R3**: Update `deriveTemplateVariables` and `agent_skill_references` tests so all 14 newly installed core skill templates render with zero unresolved placeholders and resolve `INSTALLED`. | `8DEEF042`, `0F6B2B3B`, `044-DL` | **U1** (`212.001-T`) | `TestSkillRefsAllCoreTemplateSkillsResolveInstalled`, `TestVerifyWorkspaceOnRepository` |
| **R4**: Render and install the 14 remaining core template skills into `.github/skills/<name>/SKILL.md` (promoting leading `## <Title>` to `# <Title>` per P-008) plus `skill-search`'s companion scripts `scripts/search.{ps1,sh}`, and register their LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`. | `8DEEF042`, `044-DL`, `P-008` | **U2** (`212.002-T`) | `go test ./internal/verifyworkspace/...`, `gsd verify-workspace --workspace . --gsd-home . --json` |
| **R5**: Update `install-harness`, `tune-harness`, `workspace-discovery` skills, `install-harness.prompt.md`, `auto-mergeinstall.agent.md`, `harness-architecture` instructions, `docs/capability-packs.md`, `docs/installation.md`, and `CHANGELOG.md` (+ manifest checksums) to reflect the core-set consolidation and external-only capability packs. | `8DEEF042`, `044-DL` | **U3** (`212.003-T`) | `go test ./internal/verifyworkspace/...`, `gsd verify-workspace --workspace . --gsd-home . --json` |

## Scope Boundaries and Multi-File Batch Sizing Rationale

* **In Scope**:
  * Restricting `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` to `agent-engram`, `backlogit`, and `graphtor-docs`.
  * Legacy tolerance for the 5 folded internal pack names (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) in `internal/schemacontracts/`, `internal/verifyworkspace/`, and `internal/deploy/`.
  * Rendering and installing all 14 remaining template skills into `.github/skills/<name>/SKILL.md` (plus `scripts/search.ps1` and `scripts/search.sh` for `skill-search`) and registering them in `.gsd/harness-manifest.yaml`.
  * Synchronizing `.github/skills/{install-harness,tune-harness,workspace-discovery}/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/agents/auto-mergeinstall.agent.md`, `.github/instructions/harness-architecture.instructions.md`, `docs/capability-packs.md`, `docs/installation.md`, and `CHANGELOG.md`.
* **Out of Scope (Explicit Boundaries)**:
  * Mutating any JSON schema under `schemas/` (`INV-CP-2`).
  * Auxiliary onboarding/guide prose in `docs/getting-started.md`, `docs/tuning-guide.md`, or `.github/agents/_ship.agent.md` (deferred as follow-up hygiene outside this shipment's file budget).
* **Multi-File Batch Sizing Rationale (Primitive 2)**:
  * **U1 (`212.001-T`, `size: M`, `complexity: medium`)**: `templates/packs/capability-pack-registry.yaml`, `internal/schemacontracts/`, `internal/verifyworkspace/`, and `internal/deploy/` must move in a single atomic commit because `internal/deploy/deploy_test.go` reads `capability-pack-registry.yaml` directly; splitting registry and Go test updates across tasks would break `go test ./...` at the intermediate commit.
  * **U2 (`212.002-T`, `size: M`, `complexity: low`)**: Rendering the 14 template skills (plus 9 one-line H2->H1 title promotions and 2 copied `skill-search` scripts) and registering them in `.gsd/harness-manifest.yaml` is a single mechanical batch. Both U2 and U3 declare `harness-surface:none` and take the standard code route with `harness-ready` and an empty expected-RED roster per P-004 item 4 (not `harness-verification-gated`, because their owned paths include `templates/`, `.github/`, `scripts/`, and `.gsd/`).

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
       * Update `TestVerifyWorkspaceOnRepository` so it asserts `len(skip) == 12`, `len(rend) >= 64`, and `len(rend)+len(skip) == len(manifestArtifacts)` (passing both at 64 rendered in U1 and at 80 rendered after U2 installs the 14 remaining template skills + 2 `skill-search` scripts). When `len(rend) >= 80`, also assert that all 29 `CoreTemplateSkillNames` exist under `.github/skills/<name>/SKILL.md` in the repository.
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

### Unit U2 (`212.002-T`): Render and Install the 14 Remaining Core Template Skills (+ 2 `skill-search` Scripts) into `.github/skills/` and Register Manifest Checksums

* **Size / Complexity**: `M` / `low`
* **Declared Surface**: `harness-surface:none` (touches `templates/skills/*/SKILL.md.tmpl`, `.github/skills/*/SKILL.md`, `scripts/search.{ps1,sh}`, and `.gsd/harness-manifest.yaml` only; zero production `.go` files; takes the code route with `harness-ready` and an empty expected-RED roster per P-004 item 4)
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
  * `.gsd/harness-manifest.yaml`
* **Execution Posture**: verification-backed template rendering and manifest registration
* **Changes**:
  1. **Template hygiene in `templates/skills/` before rendering**:
     * Promote the leading `## <Title>` heading (first heading after YAML frontmatter) to `# <Title>` in the 9 skill templates that currently begin with H2 (`brainstorm`, `build-feature`, `compound`, `compound-refresh`, `evolve`, `learn`, `observe`, `safety-modes`, `skill-search`) so both the `.tmpl` sources and the rendered `.github/skills/<name>/SKILL.md` files satisfy `MD041`/`MD025`/`MD001` (P-008) and remain byte-identical under `renderTemplate`.
     * In `templates/skills/doc-review/SKILL.md.tmpl` (lines 33–34, 190–194, 287), state that when `{{ALT_DOC_REVIEW_PROVIDER}}` or `{{ALT_DOC_REVIEW_FAMILY}}` resolves to an empty string or `"none"`, the skill falls back to Tier 2 defaults (matching U1's `"none"` default binding).
     * In `templates/skills/brainstorm/SKILL.md.tmpl` (lines 219–223), replace `{{OP_CREATE_MCP}}` and `{{STATUS_QUEUED}}` inside the `When backlog-md is the installed backlog tool` sentence with `backlog-md`'s literal `task_create` and `"To Do"` (keeping `{{STATUS_QUEUED}}` in the generic backlog-tool sentence at line 218), avoiding the `backlog-md` mis-rendering defect fixed in PR #409 while keeping `.tmpl` and `.github/skills/brainstorm/SKILL.md` in byte-exact render parity.
  2. **Manifest `variables_used`**:
     * Add the resolved variables required by the 14 skills to `variables_used` in `.gsd/harness-manifest.yaml` (`HARNESS_MANIFEST_PATH`, `GSD_VERSION`, `ALT_DOC_REVIEW_PROVIDER`, `ALT_DOC_REVIEW_FAMILY`, `AGENTIC_CONFIG_GLOB`, `FILE_EXT`, `SOURCE_GLOB`, `DOCS_SECURITY`, `SECURITY_CONFIG_RULES`, `SECURITY_OWASP_PATTERNS`, `BROWSER_CLI`, `BROWSER_HEADLESS_FLAG`, `CONTINUOUS_LEARNING_DIR`, `CONTINUOUS_LEARNING_PROMOTION_THRESHOLD`, `EXPERIMENT_BRANCH_PREFIX`, `EXPERIMENT_RESULTS_DIR`, `STATUS_QUEUED`, `OP_CREATE_MCP`, `FIELD_TITLE`, `FIELD_DESCRIPTION`, `FIELD_STATUS`, `FIELD_LABELS`), using the exact single-line backtick-free and pipe-free strings for `SECURITY_CONFIG_RULES` and `SECURITY_OWASP_PATTERNS` defined in U1.
  3. **Render 14 skills and copy 2 `skill-search` companion scripts**:
     * Render all 14 skill templates with LF line endings into `.github/skills/<name>/SKILL.md`:
       `brainstorm`, `browser-automation`, `build-feature`, `compound`, `compound-refresh`, `doc-review`, `evolve`, `harness-doctor`, `iterative-experiment`, `learn`, `observe`, `safety-modes`, `security-audit`, and `skill-search`.
     * Copy `templates/skills/skill-search/scripts/search.ps1` and `templates/skills/skill-search/scripts/search.sh` with LF line endings into `scripts/search.ps1` and `scripts/search.sh`.
  4. **Register in `.gsd/harness-manifest.yaml`**:
     * Register all 14 `.github/skills/<name>/SKILL.md` entries in `.gsd/harness-manifest.yaml` `artifacts:` with their primitive number, `template: "skills/<name>/SKILL.md.tmpl"`, LF-normalized SHA-256 `checksum`, and provenance `note`, plus `scripts/search.ps1` and `scripts/search.sh` with `primitive: 6` and `template: "skill-search pack script"`.
* **Acceptance Criteria**:
  * All 14 newly installed `.github/skills/<name>/SKILL.md` files and `scripts/search.{ps1,sh}` exist on disk, bringing `.github/skills/` to all 29 template skills + 4 global skills (33 total skills; all 19 skills from the `155.005-T` probe table `INSTALLED`).
  * `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` reports `0` blockers, `0` strict schema blockers, `0` unresolved placeholders, `80` rendered artifacts (`64 + 14 skills + 2 skill-search scripts`), and `unchanged` checksum status for all 16 newly registered artifacts.
  * `go test ./internal/verifyworkspace/... ./internal/frontmatter/...` passes.

### Unit U3 (`212.003-T`): Update `install-harness`, `tune-harness`, `workspace-discovery` Skills, `install-harness.prompt.md`, `auto-mergeinstall.agent.md`, `harness-architecture` Instructions, and Documentation (`docs/capability-packs.md`, `docs/installation.md`, `CHANGELOG.md`)

* **Size / Complexity**: `M` / `low`
* **Declared Surface**: `harness-surface:none` (touches `.github/skills/*/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/agents/auto-mergeinstall.agent.md`, `.github/instructions/harness-architecture.instructions.md`, `docs/*.md`, `CHANGELOG.md`, and `.gsd/harness-manifest.yaml` only; zero production `.go` files; takes the code route with `harness-ready` and an empty expected-RED roster per P-004 item 4)
* **Depends On**: U2 (`212.002-T`)
* **Owned Files**:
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
* **Execution Posture**: documentation and global skill/prompt/agent synchronization with manifest checksum verification
* **Changes**:
  1. **`.github/skills/install-harness/SKILL.md`, `.github/prompts/install-harness.prompt.md`, and `.github/agents/auto-mergeinstall.agent.md`**:
     * Update the `capability_packs` input parameter, Step 1.3 preset table, and Step 2.5 overlay tables in `.github/skills/install-harness/SKILL.md` (and the matching `capability_packs` lists and post-install notes in `.github/prompts/install-harness.prompt.md` and `.github/agents/auto-mergeinstall.agent.md`) so only external-tool integrations (`agent-engram`, `backlogit`, `graphtor-docs`) are capability packs (`full` preset defaults to `agent-engram`, `backlogit`, `graphtor-docs`; `standard` and `starter` default to `[]`). Also note in `install-harness/SKILL.md` that `{{ALT_DOC_REVIEW_PROVIDER}}` / `{{ALT_DOC_REVIEW_FAMILY}}` default to `"none"` (or empty string), triggering Tier 2 fallback in `doc-review`.
     * Document that the 5 former internal pack categories (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) and all 14 previously pack/conditional template skills are part of the core harness install set.
     * Add a `Folded Core Packs` legacy-tolerance rule alongside `Retired capability packs`: when an operator or retained config/profile passes one of the 5 folded pack names, log `FOLDED_CORE_PACK: <pack> is now part of the core harness (ignored as capability pack)`, drop it from `capability_packs`, and continue.
  2. **`.github/skills/tune-harness/SKILL.md` and `.github/skills/workspace-discovery/SKILL.md`**:
     * In `workspace-discovery/SKILL.md`: recommend only external-tool capability packs (`agent-engram`, `backlogit`, `graphtor-docs`) in `harness_recommendations.capability_packs`; treat runtime/safety/observability/learning signals as core primitive configuration signals; ignore the 5 folded pack names from legacy profiles with `FOLDED_CORE_PACK`.
     * In `tune-harness/SKILL.md`: treat the 5 folded pack names in legacy configs/manifests/profiles as non-blocking `legacy-*-capability-pack` compatibility drift (proposing removal of the redundant `capability_packs` list entries while keeping the core instructions and skills installed).
  3. **`.github/instructions/harness-architecture.instructions.md`**:
     * Note: `.github/instructions/harness-architecture.instructions.md` is a source-controlled global instruction definition (`template: "global instruction definition"` in `.gsd/harness-manifest.yaml`, with no `.tmpl` counterpart). Update its Capability-Pack Overlay Model and Primitive 1/5/7/10 sections so capability packs are defined strictly as external-tooling integrations (`agent-engram`, `backlogit`, `graphtor-docs`), while `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`, and `observe`/`learn`/`evolve` are documented as core primitive capabilities.
  4. **`docs/capability-packs.md`, `docs/installation.md`, and `CHANGELOG.md`**:
     * In `docs/capability-packs.md`: restrict the `Current packs in gsd` table to `agent-engram`, `backlogit`, and `graphtor-docs`; add a `Folded into the Core Harness Set (219-S / 212-F)` section explaining that `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and `adversarial-review` (plus all 14 remaining template skills) are now part of the core harness set and detailing the non-blocking legacy tolerance in `verify-workspace` and `gsd install`.
     * In `docs/installation.md`: update the `--packs` and `scaffold` phase documentation to state that capability packs are external tool integrations (`agent-engram`, `backlogit`, `graphtor-docs`), while all internal skills and guardrails install with the core harness.
     * In `CHANGELOG.md`: add an entry under `## [Unreleased]` documenting the core harness consolidation and external-tool-only capability pack boundary (`219-S` / `212-F`, `044-DL`).
  5. **`.gsd/harness-manifest.yaml`**:
     * Refresh the LF-normalized SHA-256 checksums for `.github/skills/install-harness/SKILL.md`, `.github/skills/tune-harness/SKILL.md`, `.github/skills/workspace-discovery/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/agents/auto-mergeinstall.agent.md`, and `.github/instructions/harness-architecture.instructions.md`.
* **Acceptance Criteria**:
  * All updated skills, prompts, agents, instructions, and docs consistently state that only `agent-engram`, `backlogit`, and `graphtor-docs` are capability packs and that the 5 former internal packs + 14 template skills belong to the core harness set.
  * `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` reports `0` blockers, `0` strict schema blockers, and `0` `user-modified` checksum drift entries.
  * All edited Markdown files pass `MD001`, `MD025`, and `MD041` (P-008) and `go test ./internal/frontmatter/...`.

## Dependency Graph

```text
U1 / 212.001-T (Registry + Go verifier/schemacontracts/deploy + skillrefs tests)
  └──> U2 / 212.002-T (Render & install 14 core template skills + manifest checksums)
         └──> U3 / 212.003-T (Update install/tune/discovery skills, harness-architecture, docs, CHANGELOG + manifest checksums)
```

The dependency graph is linear and acyclic (`212.001-T -> 212.002-T -> 212.003-T`), with single-task
sequential ownership of `.gsd/harness-manifest.yaml` across `U2 -> U3`.

## Plan Hardening

### Hardening Need and Risk Triggers (P-006)

`Requires plan hardening: yes` because this plan modifies:

1. **The capability-pack registry and Go installer/verifier contracts** (`templates/packs/capability-pack-registry.yaml`, `internal/verifyworkspace/`, `internal/schemacontracts/`, `internal/deploy/`).
2. **Multiple skill template families and the installed dogfood harness manifest** (14 rendered skills in `.github/skills/` + `.gsd/harness-manifest.yaml`).
3. **Cross-artifact migration / backward-compatibility behavior** for existing workspaces whose `.gsd/config.yaml`, `.gsd/harness-manifest.yaml`, or `.gsd/workspace-profile.yaml` still list any of the 5 folded pack names.

### Protected Invariants

* **INV-CP-1 (External-Tool Boundary)**: `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` contain **only** `agent-engram`, `backlogit`, and `graphtor-docs`.
* **INV-CP-2 (Frozen Historical Schema Immutability)**: No file under `schemas/` is mutated in place; existing `schemas/capability-pack-registry.schema.json` and versioned `schemas/harness-config/*.schema.json`, `schemas/harness-manifest/*.schema.json`, and `schemas/workspace-profile/*.schema.json` remain byte-identical.
* **INV-CP-3 (Graceful Legacy Tolerance, Non-Blocking)**: A workspace config, manifest, or profile listing any of `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, or `adversarial-review` produces a non-blocking `legacy-*-capability-pack` warning and migration proposal (`ReportHasFailures == false`), and `gsd install --packs` skips folded pack names with a `FOLDED_CORE_PACK` warning rather than exiting non-zero.
* **INV-CP-4 (Core Instruction Preservation)**: Unlike `RemovedCapabilityPacks` (`agent-intercom`), the instruction files `browser-verification.instructions.md`, `continuous-learning.instructions.md`, `strict-safety.instructions.md`, and `release-observability.instructions.md` are NOT flagged as removed/orphan overlays when listed in `manifest.artifacts[]`.
* **INV-CP-5 (Zero Unresolved Placeholders & P-008 Heading Conformance)**: Every one of the 14 newly installed `.github/skills/<name>/SKILL.md` files renders with zero unresolved `{{...}}` placeholders outside fenced code blocks, starts with a single `# <Title>` H1 after YAML frontmatter (`MD041`/`MD025`/`MD001`), and matches its LF-normalized SHA-256 checksum in `.gsd/harness-manifest.yaml`.

### Reinforcing Instructions and Prior Learnings Consulted

* `docs/compound/2026-10-25-capability-pack-attribution-source.md` — exact inventory of the 15 template skills (`harness-architect` already installed + 14 uninstalled) and 4 global skills.
* `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` — never mutate frozen versioned schemas in place.
* `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` — compute `.gsd/harness-manifest.yaml` checksums over raw LF bytes and promote leading `##` skill headings to `#`.
* `.github/instructions/harness-architecture.instructions.md` and `.github/policies/workflow-policies.md` (P-002, P-004, P-006, P-008, P-010, P-021).

### Risky Actions (`ProposedAction` / `ActionRisk` / `ActionResult`)

| ProposedAction | Targets | ActionRisk | Approval / Containment | Initial ActionResult |
|---|---|---|---|---|
| **PA-1**: Restrict `templates/packs/capability-pack-registry.yaml` from 8 packs to the 3 external-tool packs (`agent-engram`, `backlogit`, `graphtor-docs`) and update `internal/deploy/` + `internal/verifyworkspace/`. | `templates/packs/capability-pack-registry.yaml`, `internal/deploy/`, `internal/verifyworkspace/` | `moderate` | Authorized by operator directive (`8DEEF042`); paired with `isFoldedCorePack` and `FoldedCoreCapabilityPacks` tolerance in the same commit (`212.001-T`) so no test or CLI caller breaks. | `approved` |
| **PA-2**: Render and install 14 core template skills into `.github/skills/<name>/SKILL.md` and register 14 new `artifacts:` entries + `variables_used` in `.gsd/harness-manifest.yaml`. | `templates/skills/*/SKILL.md.tmpl`, `.github/skills/*/SKILL.md`, `.gsd/harness-manifest.yaml` | `moderate` | Sequenced after U1 (`deriveTemplateVariables` and dynamic `TestVerifyWorkspaceOnRepository` count check); verified with `gsd verify-workspace` and `go test ./internal/verifyworkspace/...`. | `approved` |
| **PA-3**: Update global installer/tuner/discovery skills and `harness-architecture.instructions.md` and refresh their `.gsd/harness-manifest.yaml` checksums. | `.github/skills/{install-harness,tune-harness,workspace-discovery}/SKILL.md`, `.github/instructions/harness-architecture.instructions.md`, `.gsd/harness-manifest.yaml` | `low` | Single-task ownership of `.gsd/harness-manifest.yaml` in U3 (after U2 completes); verified by `TestVerifyWorkspaceOnRepository`. | `approved` |

### Added Verification, Monitoring, Rollback, and Operator Checkpoints

* **Environment Prechecks**:
  * Confirm `go test ./internal/verifyworkspace/... ./internal/schemacontracts/... ./internal/deploy/... ./internal/frontmatter/...` passes before and after each unit.
  * Run `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` after U2 and U3 to confirm `0` blockers, `0` strict schema blockers, `0` unresolved placeholders, `80` rendered artifacts, and `0` `user-modified` checksum entries.
* **Negative & Boundary Tests Added in U1**:
  * `TestSupportedCapabilityPacksMatchRegistry`: fails if `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` diverge or include any of the 5 folded internal packs.
  * `TestFoldedCoreCapabilityPacksLegacyTolerance`: verifies `config`, `manifest`, and `profile` maps containing `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and `adversarial-review` produce `legacy-*-capability-pack` warnings and `normalize-legacy-*-capability-packs` migration proposals with zero strict schema blockers.
  * `TestLoadEnvLocalAndInstallEdgeCases`: verifies `gsd install --packs "backlogit,strict-safety,continuous-learning"` logs `FOLDED_CORE_PACK` warnings and succeeds with `SelectedPacks == ["backlogit"]`.
  * `TestSkillRefsAllCoreTemplateSkillsResolveInstalled`: verifies all 29 template skills in `templates/skills/` resolve `SkillRefInstalled` (`"INSTALLED"`) when installed.
* **Monitoring & Rollback**:
  * **Monitoring signals**: `verify-workspace` `targeted_checks.agent_skill_references`, `targeted_checks.frontmatter_conformity`, `checksum_scan`, and `rendered` count (`80`).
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
| F6 | P2 | Scope Boundary | Clarify why `CheckAgentSkillReferences` retains `SkillRefKnownTemplate` for partial/starter target workspaces while adding a direct check in `TestVerifyWorkspaceOnRepository` (once `len(rend) >= 80`) that all 29 `CoreTemplateSkillNames` exist in `.github/skills/` in the dogfood repository. | **FIXED**: Updated U1 (`212.001-T` Changes 2 & 5) and `044-DL` to document `SkillRefKnownTemplate` retention for partial/starter workspaces and assert all 29 `CoreTemplateSkillNames` are installed in the dogfood repo once `len(rend) >= 80`. |
| F7 | P3 | Architecture / Scope / Constitution | Delegate `verifyworkspace.FoldedCorePacks` -> `schemacontracts.FoldedCoreCapabilityPacks` and `deploy.isFoldedCorePack` -> `verifyworkspace.IsFoldedCorePack`; document the multi-file batch sizing rationale and note that U2/U3 take the standard code route with `harness-ready` and an empty expected-RED roster per P-004 item 4. | **FIXED**: Incorporated across `## Scope Boundaries and Multi-File Batch Sizing Rationale` and Units U1, U2, and U3. |

### Cycle 2 Verdict (Post-Remediation)

All P1, P2, and P3 findings from the 5 dispatched persona subagents have been remediated in
`docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md` and
`docs/decisions/2026-10-26-core-harness-consolidation-external-capability-packs-deliberation.md`.
Zero P0 or P1 findings remain.

dispatch_mode: multi-agent
decision: PASS

