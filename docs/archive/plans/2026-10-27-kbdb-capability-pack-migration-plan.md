---
title: "Migrate graphtor-docs Capability Pack to kbdb and Harden MCP Read-Only & Workspace Conversion"
description: "Implementation plan for FCD7A8CB, 77052F07, AFB84344, C8C7198D, and 9D61A77E (deliberation 045-DL): rename the graphtor-docs capability pack to kbdb across registry, schemas, Go packages, templates, installed mirrors, startup scripts, and docs; preserve --read-only MCP posture in .mcp.json; and harden scripts/convert-to-kbdb.ps1."
doc_type: plan
date: 2026-10-27
status: reviewed
deliberation: "docs/decisions/2026-10-27-kbdb-capability-pack-migration-deliberation.md"
deliberation_id: "045-DL"
stash_entries:
  - FCD7A8CB
  - 77052F07
  - AFB84344
  - C8C7198D
  - 9D61A77E
requires_plan_hardening: "yes"
plan_review_verdict: "PASS"
plan_review_cycles: 2
plan_review_dispatch_mode: "multi-agent"
---

# Implementation Plan: Migrate `graphtor-docs` Capability Pack to `kbdb` and Harden MCP Read-Only & Workspace Conversion (`045-DL`)

## Mandatory Engram-First Codebase Search Directive

**OPERATOR DIRECTIVE (MANDATORY FOR SHIP AND ALL SUBAGENTS/SKILLS)**:
Always use `engram` first (`engram --workspace "C:\Source\GitHub\GSD" search|query-memory|symbols|map-code|impact|query-graph` or the registered engram MCP tool surface after verifying workspace binding with `engram --workspace "C:\Source\GitHub\GSD" workspace-status`) to search the codebase and trace symbol impact before falling back to `grep`, `glob`, or raw file reads. Every task execution and skill invocation (`harness-architect`, `build-feature`, `review`, `runtime-verification`) MUST execute Engram-first codebase lookup before broader file reads.

## Problem Frame

The external documentation indexing and GraphRAG retrieval tool formerly named `graphtor-docs`
(`graphtor`, `.graphtor/`) has been renamed to **`kbdb`** (`kbdb` / `kbdb.exe`, `.kbdb/`, `kbdb`
MCP server). Per deliberation `045-DL` (`docs/decisions/2026-10-27-kbdb-capability-pack-migration-deliberation.md`),
covering stash entries `FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, and `9D61A77E`:

1. **Canonical Capability Pack Rename (`FCD7A8CB`)**: The external documentation-retrieval capability
   pack is renamed from `graphtor-docs` to `kbdb` across `templates/packs/capability-pack-registry.yaml`,
   JSON schemas (`schemas/capability-pack-registry.schema.json`, `schemas/harness-config.schema.json`
   + versioned mirrors, `schemas/harness-manifest.schema.json` + versioned mirrors,
   `schemas/workspace-profile.schema.json` + versioned mirrors,
   `schemas/tool-telemetry-event.schema.json` + versioned mirrors), Go packages
   (`internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`,
   `internal/testgraph/`), instruction/foundation/agent/skill/script templates and their installed
   `.github/` / root mirrors, `.gsd/{config,workspace-profile,harness-manifest}.yaml`, and active
   operator-facing documentation.
2. **Legacy Compatibility Tolerance (`FCD7A8CB`)**: Existing target workspaces whose
   `.gsd/config.yaml`, `.gsd/harness-manifest.yaml`, or `.gsd/workspace-profile.yaml` still list
   `graphtor-docs` (or `graphtor_docs:`) are tolerated gracefully via non-blocking
   `legacy-{config,manifest,profile}-capability-pack` warnings and
   `normalize-legacy-{config,manifest,profile}-capability-packs` migration proposals in
   `verify-workspace`, and `gsd install --packs` normalizes legacy `graphtor-docs` to `kbdb` with a
   `LEGACY_PACK_ALIAS` warning.
3. **Read-Only MCP Shim Posture (`77052F07`)**: `.mcp.json` must invoke `kbdb` via the stdio
   handshake shim with `--read-only` (`"command": "bun", "args": ["scripts/graphtor-mcp-shim.cjs", "kbdb", "serve", "--read-only"]`)
   while retaining `"x-kbdb-managed": true` and `"tools": ["*"]`, and `scripts/convert-to-kbdb.ps1`
   must preserve `--read-only` when converting MCP configs.
4. **Workspace Conversion Script Hardening (`AFB84344`, `C8C7198D`, `9D61A77E`)**:
   * `AFB84344`: `scripts/convert-to-kbdb.ps1` must enforce a shared containment + ancestor
     reparse-point guard (`Assert-WorkspaceContainedPath`) across all target files/directories and
     all ancestor segments up to `$workspaceRoot` before any write, copy, move, delete, or rename.
   * `C8C7198D`: `scripts/convert-to-kbdb.ps1` must process both executable-name pairs
     (`graphtor-docs.exe` -> `kbdb.exe` and `graphtor-docs` -> `kbdb`) in both `.kbdb/bin/` and
     standalone workspace-root / `target/release` / `target/debug` directories, and rewrite
     root-level `./graphtor-docs` / `.\graphtor-docs` MCP commands to `./kbdb` / `.\kbdb`.
   * `9D61A77E`: `scripts/convert-to-kbdb.ps1` must rewrite `.gitignore` rules written with an
     optional leading slash (`/.graphtor/`) and bare directory form (`.graphtor`, `/.graphtor`)
     while preserving rule anchoring.

## Requirements Trace

| Requirement | Source | Implementation Unit | Verification |
|---|---|---|---|
| **R1**: Rename `graphtor-docs` -> `kbdb` in `templates/packs/capability-pack-registry.yaml`, `schemas/capability-pack-registry.schema.json`, `schemas/harness-config*`, `schemas/harness-manifest*`, `schemas/workspace-profile*`, and `schemas/tool-telemetry-event*`; update `internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`, and `internal/testgraph/` with canonical `kbdb` support and non-blocking legacy `graphtor-docs` / `graphtor_docs` tolerance. | `FCD7A8CB`, `045-DL` | **U1** | `TestSupportedCapabilityPacksMatchRegistry`, `TestLegacyGraphtorDocsPackTolerance`, `TestDeriveTemplateVariablesKBDBAndLegacyFallback`, `TestLoadEnvLocalAndInstallEdgeCases` |
| **R2**: Rename `templates/instructions/graphtor-docs.instructions.md.tmpl` -> `templates/instructions/kbdb.instructions.md.tmpl` and `.github/instructions/graphtor-docs.instructions.md` -> `.github/instructions/kbdb.instructions.md`; migrate all `graphtor-docs` / `GRAPHTOR_*` / `.graphtor/` references across foundation, instruction, agent, skill, prompt, and startup-script templates + installed mirrors (`start.ps1`, `start.sh`, `AGENTS.md`, `.github/**`) and `.gsd/{config,workspace-profile,harness-manifest}.yaml` (refreshing LF-normalized SHA-256 checksums, `profile_hash`, and `config_hash`). | `FCD7A8CB`, `045-DL` | **U2** | `go test ./internal/verifyworkspace/...`, `gsd verify-workspace --workspace . --gsd-home . --json` |
| **R3**: Restore `--read-only` MCP posture via `scripts/graphtor-mcp-shim.cjs` in `.mcp.json` (`"args": ["scripts/graphtor-mcp-shim.cjs", "kbdb", "serve", "--read-only"]`) and `scripts/convert-to-kbdb.ps1` (`77052F07`); harden `scripts/convert-to-kbdb.ps1` with a shared workspace-root containment + ancestor reparse-point guard (`AFB84344`), dual executable-pair renames including extensionless binaries (`C8C7198D`), and anchored `.gitignore` rule rewrites (`9D61A77E`), verified by automated Go/PowerShell regression tests. | `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`, `045-DL` | **U3** | `TestMCPJsonKBDBReadOnlyShimPosture`, `TestConvertToKBDBScriptContainmentAndConversions` |
| **R4**: Update active operator-facing documentation (`docs/capability-packs.md`, `docs/installation.md`, `docs/environment-setup.md`, `docs/getting-started.md`, `docs/product-specs/gsd-framework-specifications.md`, `README.md`, and `CHANGELOG.md`) to `kbdb` without mutating historical records under `docs/{archive,closure,memory,plans,reviews,compound,spikes,decisions,telemetry}/` or `.backlogit/archive/`. | `FCD7A8CB`, `045-DL` | **U4** | `go test ./...`, `gsd verify-workspace --workspace . --gsd-home . --json` |

## Scope Boundaries and Multi-File Batch Sizing Rationale

* **In Scope**:
  * `templates/packs/capability-pack-registry.yaml`, JSON schemas under `schemas/`, and Go packages `internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`, and `internal/testgraph/`.
  * Renaming `templates/instructions/graphtor-docs.instructions.md.tmpl` -> `templates/instructions/kbdb.instructions.md.tmpl` and `.github/instructions/graphtor-docs.instructions.md` -> `.github/instructions/kbdb.instructions.md`, and updating all template, mirror, startup-script, and `.gsd/` metadata references to `kbdb`.
  * `.mcp.json`, `scripts/graphtor-mcp-shim.cjs`, and `scripts/convert-to-kbdb.ps1` (`77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`) plus automated regression tests in `internal/verifyworkspace/kbdb_conversion_test.go`.
  * Active operator-facing documentation (`docs/capability-packs.md`, `docs/installation.md`, `docs/environment-setup.md`, `docs/getting-started.md`, `docs/product-specs/gsd-framework-specifications.md`, `README.md`, `CHANGELOG.md`).
* **Out of Scope (Historical Provenance Boundary — Forbidden to Rewrite)**:
  * Historical closure, memory, plan, review, compound, spike, decision, and telemetry artifacts under `docs/archive/`, `docs/closure/`, `docs/memory/`, `docs/plans/`, `docs/reviews/`, `docs/compound/`, `docs/spikes/`, `docs/decisions/` (prior deliberations), `docs/telemetry/` (`082-F` point-in-time evidence maps), `.backlogit/archive/`, and `tests/fixtures/`.
* **Multi-File Batch Sizing Rationale (Primitive 2)**:
  * **U1 (`size: M`, `complexity: medium`)**: `templates/packs/capability-pack-registry.yaml`, `schemas/**`, `internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`, and `internal/testgraph/` must move together in one atomic unit because `TestSupportedCapabilityPacksMatchRegistry` and `TestRunInstallFromZipBundle` read `capability-pack-registry.yaml` and validate against `schemas/`. Because U1 simultaneously adds `"graphtor-docs"` to `LegacyUnsupportedPacks` and `RenamedCapabilityPacks` and supports both `KBDB_*` and `GRAPHTOR_*` variable derivation, `go test ./...` passes at the end of U1 before U2 migrates `.gsd/*.yaml` and the templates/mirrors.
  * **U2 (`size: M`, `complexity: low`)**: Renaming `graphtor-docs.instructions.md(.tmpl)` -> `kbdb.instructions.md(.tmpl)` and updating the coupled templates, installed mirrors, startup scripts, and `.gsd/{config,workspace-profile,harness-manifest}.yaml` checksums must land atomically so `TestVerifyWorkspaceOnRepository` (`gsd verify-workspace`) sees zero missing templates, zero unresolved placeholders, and zero checksum drift.
  * **U3 (`size: M`, `complexity: medium`)**: Updating `.mcp.json`, `scripts/graphtor-mcp-shim.cjs`, and `scripts/convert-to-kbdb.ps1` together with `internal/verifyworkspace/kbdb_conversion_test.go` isolates all 4 PR #21 deferred scope expansions (`77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`) into one focused script/config + test unit.
  * **U4 (`size: S`, `complexity: low`)**: Updating the 7 active documentation and changelog files is a mechanical prose synchronization unit with zero code or manifest impact.
  * Note on P-004 route labels: U1 and U3 declare `harness-surface:harness-architect` (U1 modifies production Go packages; U3 modifies executable conversion logic and security-sensitive containment checks in `scripts/convert-to-kbdb.ps1` and `.mcp.json`, so both execute with a non-empty expected-RED test roster via `harness-architect`). U2 and U4 declare `harness-surface:none` and take the standard code route with `harness-ready` and an empty expected-RED roster per P-004 item 4 (neither U2 nor U4 modifies production code/scripts, and U4 includes root `README.md` / `CHANGELOG.md` outside `docs/`).

## Implementation Units

### Unit U1: Migrate Capability-Pack Registry, Schemas, and Go Packages (`internal/schemacontracts`, `internal/verifyworkspace`, `internal/deploy`, `internal/testgraph`) to `kbdb` with Legacy `graphtor-docs` Tolerance

* **Size / Complexity**: `M` / `medium`
* **Declared Surface**: `harness-surface:harness-architect` (modifies production Go packages `internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`, and `internal/testgraph/`)
* **Owned Files**:
  * `templates/packs/capability-pack-registry.yaml`
  * `schemas/capability-pack-registry.schema.json`
  * `schemas/harness-config.schema.json`
  * `schemas/harness-config/1.0.0.schema.json`
  * `schemas/harness-config/1.1.0.schema.json`
  * `schemas/harness-config/1.2.0.schema.json`
  * `schemas/harness-config/1.3.0.schema.json`
  * `schemas/harness-manifest.schema.json`
  * `schemas/harness-manifest/1.0.0.schema.json`
  * `schemas/harness-manifest/1.1.0.schema.json`
  * `schemas/workspace-profile.schema.json`
  * `schemas/workspace-profile/1.0.0.schema.json`
  * `schemas/workspace-profile/1.1.0.schema.json`
  * `schemas/tool-telemetry-event.schema.json`
  * `schemas/tool-telemetry-event/1.0.0.schema.json`
  * `schemas/tool-telemetry-event/1.1.0.schema.json`
  * `internal/schemacontracts/schemacontracts.go`
  * `internal/schemacontracts/schemacontracts_test.go`
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/verify_test.go`
  * `internal/deploy/deploy.go`
  * `internal/deploy/deploy_test.go`
  * `internal/testgraph/testgraph.go`
* **Execution Posture**: test-first (P-002 / P-004 `harness-architect` RED-to-GREEN roster; use `engram --workspace "C:\Source\GitHub\GSD" search|symbols|map-code|impact` first before reading or editing files)
* **Changes**:
  1. **`templates/packs/capability-pack-registry.yaml` & `schemas/capability-pack-registry.schema.json`**:
     * In `templates/packs/capability-pack-registry.yaml`: replace the `graphtor-docs` pack entry with:
       * `id: "kbdb"`
       * `title: "KBDB"`
       * `purpose: "Indexed local documentation search and semantic retrieval via kbdb MCP server"`
       * `primitive_impact: [1, 6, 9]`
       * `eligibility_signals`:
         * `".kbdb/ directory exists at the workspace root"`
         * `".kbdb/config/sources.yaml or .kbdb/config/ directory exists"`
         * `".mcp.json (workspace root) or legacy editor settings reference kbdb or kbdb MCP tool names"`
         * `"kbdb binary is present on PATH or at .kbdb/bin/"`
       * `overlay_instruction: "templates/instructions/kbdb.instructions.md.tmpl"`
       * `mcp_requirements: ["kbdb"]`
       * `default_in_preset: ["full"]`
       * `retrieval_enforced: true`
       * Update header comment to name `kbdb` (and note that `graphtor-docs` was renamed to `kbdb` in `045-DL`).
     * In `schemas/capability-pack-registry.schema.json`: replace `"graphtor-docs"` with `"kbdb"` in `definitions.pack.properties.id.enum`.
  2. **JSON Schemas (`schemas/harness-config*`, `schemas/harness-manifest*`, `schemas/workspace-profile*`, `schemas/tool-telemetry-event*`)**:
     * In `schemas/harness-config.schema.json` and `schemas/harness-config/{1.0.0,1.1.0,1.2.0,1.3.0}.schema.json`:
       * Replace `"graphtor-docs"` with `"kbdb"` in `properties.capability_packs.items.enum`.
       * Add `properties.kbdb` object (`sources_path` default `".kbdb/config/sources.yaml"`, `binary_path` default `null` resolved from PATH or `'.kbdb/bin/'`, `embed_model_dir` default `null` written to `.env.local` as `KBDB_EMBED_MODEL_DIR` and defaulting to `'<workspace_root>/.kbdb/models/all-MiniLM-L6-v2'`), while retaining `properties.graphtor_docs` as a deprecated legacy property block so legacy configs do not fail schema validation.
       * In `1.1.0`, `1.2.0`, `1.3.0`, and root `harness-config.schema.json`, update `properties.sidecars.items.enum` to `["backlogit", "engram", "kbdb", "graphtor-docs"]` (and update description to `kbdb -> "kbdb"`, noting `"graphtor-docs"` is tolerated as a legacy sidecar alias).
     * In `schemas/harness-manifest.schema.json` and `schemas/harness-manifest/{1.0.0,1.1.0}.schema.json`:
       * Replace `"graphtor-docs"` with `"kbdb"` in `properties.capability_packs.items.enum` and `properties.capability_pack_overlays.items.properties.pack.enum` in `1.1.0` and root `harness-manifest.schema.json` (and add `"kbdb"` to both enums in `1.0.0.schema.json`).
     * In `schemas/workspace-profile.schema.json` and `schemas/workspace-profile/{1.0.0,1.1.0}.schema.json`:
       * Replace `"graphtor-docs"` with `"kbdb"` in `harness_recommendations.properties.capability_packs.items.enum` and `harness_recommendations.properties.recommendation_reasons.properties.capability_packs.items.properties.item.enum` in `1.1.0` and root `workspace-profile.schema.json` (and add `"kbdb"` to both enums in `1.0.0.schema.json`).
       * Add `properties.kbdb` object (`detected`, `mcp_configured`, `config_paths`, `sources_path`, `binary_path`, `embed_model_dir`, `instruction_markers`, `recommended`) with `.kbdb/` descriptions, while retaining `properties.graphtor_docs` as a deprecated legacy property block.
     * In `schemas/tool-telemetry-event.schema.json` and `schemas/tool-telemetry-event/{1.0.0,1.1.0}.schema.json`:
       * Update the `retrieval_pack` description example from `graphtor-docs` to `kbdb`.
  3. **`internal/schemacontracts/schemacontracts.go` & `internal/schemacontracts/schemacontracts_test.go`**:
     * Export `RenamedCapabilityPacks = map[string]string{"graphtor-docs": "kbdb"}` and add `"graphtor-docs": true` to `LegacyUnsupportedPacks`.
     * Update `removedPackSites` so that when `s` is in `RenamedCapabilityPacks` (or `FoldedCoreCapabilityPacks`), `site.Folded` (or legacy pack flag) is `true`, causing `CollectContractStateWarnings` to emit `legacyPackWarning(kind, path, site.Field, site.Pack)` (`kind: "legacy-{manifest,config,profile}-capability-pack"`) and `PlanSchemaContractMigrations` to emit `normalize-legacy-{manifest,config,profile}-capability-packs` without failing verification (`ReportHasFailures == false`).
     * Add `TestLegacyGraphtorDocsPackTolerance` in `internal/schemacontracts/schemacontracts_test.go` verifying that `config`, `manifest`, and `profile` documents listing `"graphtor-docs"` emit non-blocking `legacy-*-capability-pack` warnings and `normalize-legacy-*-capability-packs` migration proposals with zero strict schema blockers, and that `"kbdb"` produces zero warnings and zero errors.
  4. **`internal/verifyworkspace/verify.go`, `internal/verifyworkspace/verify_test.go`, and `internal/testgraph/testgraph.go`**:
     * In `internal/verifyworkspace/verify.go`:
       * Update `SupportedCapabilityPacks` to `map[string]bool{"agent-engram": true, "backlogit": true, "kbdb": true}`.
       * Update `retrievalEnforcedPacks` to `map[string]bool{"agent-engram": true, "kbdb": true, "graphtor-docs": true}` (recognizing canonical `kbdb` and tolerating legacy `graphtor-docs` before U2 migrates `.gsd/config.yaml`).
       * In `deriveTemplateVariables`:
         * Update `packToSidecar` to map `"kbdb": "kbdb"` and `"graphtor-docs": "kbdb"`.
         * Read `kbdbCfg, _ := profile["kbdb"].(map[string]any)`; if `kbdbCfg == nil`, fall back to `profile["graphtor_docs"].(map[string]any)`.
         * Resolve `kSources` from `strOr(kbdbCfg["sources_path"], "")`; if empty, check `.kbdb/config/sources.yaml`, `.kbdb/sources.yaml`, `.graphtor/config/sources.yaml`, `.graphtor/sources.yaml`, defaulting to `".kbdb/config/sources.yaml"`. Call `setDef("KBDB_SOURCES_PATH", kSources)` and `setDef("GRAPHTOR_SOURCES_PATH", kSources)`.
         * Resolve `kBin` from `strOr(kbdbCfg["binary_path"], "")`; if empty, check `exec.LookPath("kbdb")`, `.kbdb/bin/kbdb.exe`, `.kbdb/bin/kbdb`, `exec.LookPath("graphtor")`, `.graphtor/bin/graphtor-docs.exe`, `.graphtor/bin/graphtor-docs`, defaulting to `"kbdb"`. Call `setDef("KBDB_BINARY_PATH", kBin)` and `setDef("GRAPHTOR_BINARY_PATH", kBin)`.
       * In `resolveSourceTemplate` (`internal/verifyworkspace/verify.go`): when `tmpl` is `"instructions/graphtor-docs.instructions.md.tmpl"` or `"templates/instructions/graphtor-docs.instructions.md.tmpl"` and `templates/instructions/graphtor-docs.instructions.md.tmpl` does not exist in `gsdHome` (i.e., after U2's `git mv` to `kbdb.instructions.md.tmpl`), map the template path to `templates/instructions/kbdb.instructions.md.tmpl` so an un-migrated external target workspace manifest listing the legacy instruction template does not fail with a hard `missing-template-source` blocker while preserving all `88` rendered artifacts in the dogfood repo during U1.
     * In `internal/verifyworkspace/verify_test.go`:
       * Update `TestSupportedCapabilityPacksMatchRegistry` to expect `[]string{"agent-engram", "backlogit", "kbdb"}` and assert `"graphtor-docs"` is not in `SupportedCapabilityPacks` or `capability-pack-registry.yaml`.
       * Add `TestDeriveTemplateVariablesKBDBAndLegacyFallback` verifying `KBDB_SOURCES_PATH` and `KBDB_BINARY_PATH` derivation from `profile["kbdb"]` as well as fallback from legacy `profile["graphtor_docs"]`, plus `resolveSourceTemplate` fallback for legacy `instructions/graphtor-docs.instructions.md.tmpl`.
     * In `internal/testgraph/testgraph.go`:
       * Add `".kbdb": true` to `ignoredWalkDirs` alongside `".graphtor": true`.
  5. **`internal/deploy/deploy.go` & `internal/deploy/deploy_test.go`**:
     * In `detectPack(workspace, packName string)` (`internal/deploy/deploy.go`): check `packName == "kbdb"` and probe `.kbdb/bin/kbdb.exe` and `.kbdb/bin/kbdb` (while also retaining `.graphtor/bin/graphtor-docs(.exe)` fallback if `packName == "graphtor-docs"`).
     * In `RunInstall` Phase 1 preflight: probe `for _, mcp := range []string{"backlogit", "engram", "kbdb"}`.
     * In `RunInstall` Phase 4 scaffold (`default:` explicit `--packs` loop): if `p == "graphtor-docs"`, log `warnf("LEGACY_PACK_ALIAS: graphtor-docs is now kbdb; selecting kbdb")` and rewrite `p = "kbdb"` (skipping if `"kbdb"` is already in `selectedPacks`).
     * In `internal/deploy/deploy_test.go`: update `TestLoadEnvLocalAndInstallEdgeCases` to assert `[]string{"agent-engram", "backlogit", "kbdb"}` for `--packs all`, and add a test case verifying `--packs "backlogit,graphtor-docs"` logs `LEGACY_PACK_ALIAS` and selects `["backlogit", "kbdb"]`.
* **Acceptance Criteria**:
  * `SupportedCapabilityPacks` and `templates/packs/capability-pack-registry.yaml` contain exactly `agent-engram`, `backlogit`, and `kbdb`.
  * `go test ./internal/schemacontracts/... ./internal/verifyworkspace/... ./internal/deploy/... ./internal/testgraph/...` passes.

### Unit U2: Migrate Instruction, Foundation, Agent, Skill, Prompt, and Startup-Script Templates + Installed Mirrors + `.gsd/` Metadata to `kbdb`

* **Size / Complexity**: `M` / `low`
* **Declared Surface**: `harness-surface:none` (touches templates, installed mirrors, startup scripts, and `.gsd/` YAML metadata only; zero `.go` files modified)
* **Depends On**: U1
* **Owned Files**:
  * `templates/instructions/graphtor-docs.instructions.md.tmpl` (renamed via `git mv` to `templates/instructions/kbdb.instructions.md.tmpl`)
  * `templates/instructions/kbdb.instructions.md.tmpl`
  * `.github/instructions/graphtor-docs.instructions.md` (renamed via `git mv` to `.github/instructions/kbdb.instructions.md`)
  * `.github/instructions/kbdb.instructions.md`
  * `templates/instructions/capability-pack-enforcement.instructions.md.tmpl`
  * `.github/instructions/capability-pack-enforcement.instructions.md`
  * `templates/foundation/AGENTS.md.tmpl`
  * `AGENTS.md`
  * `templates/foundation/copilot-instructions.md.tmpl`
  * `.github/copilot-instructions.md`
  * `templates/foundation/constitution.instructions.md.tmpl`
  * `.github/instructions/constitution.instructions.md`
  * `.github/instructions/harness-architecture.instructions.md`
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `.github/agents/auto-mergeinstall.agent.md`
  * `.github/prompts/install-harness.prompt.md`
  * `templates/skills/brainstorm/SKILL.md.tmpl`
  * `.github/skills/brainstorm/SKILL.md`
  * `templates/skills/deliberate/SKILL.md.tmpl`
  * `.github/skills/deliberate/SKILL.md`
  * `templates/skills/impl-plan/SKILL.md.tmpl`
  * `.github/skills/impl-plan/SKILL.md`
  * `templates/skills/spike/SKILL.md.tmpl`
  * `.github/skills/spike/SKILL.md`
  * `.github/skills/install-harness/SKILL.md`
  * `.github/skills/tune-harness/SKILL.md`
  * `.github/skills/workspace-discovery/SKILL.md`
  * `templates/scripts/start.ps1.tmpl`
  * `templates/scripts/start.sh.tmpl`
  * `templates/scripts/.env.local.tmpl`
  * `start.ps1`
  * `start.sh`
  * `.gsd/config.yaml`
  * `.gsd/workspace-profile.yaml`
  * `.gsd/harness-manifest.yaml`
* **Execution Posture**: template + mirror synchronization and deterministic manifest checksum verification (use `engram --workspace "C:\Source\GitHub\GSD" search` first before file reads)
* **Changes**:
  1. **Rename and update `kbdb` instruction template and mirror**:
     * Use `git mv templates/instructions/graphtor-docs.instructions.md.tmpl templates/instructions/kbdb.instructions.md.tmpl` and `git mv .github/instructions/graphtor-docs.instructions.md .github/instructions/kbdb.instructions.md`.
     * Update `templates/instructions/kbdb.instructions.md.tmpl` and `.github/instructions/kbdb.instructions.md`:
       * Frontmatter `description: "KBDB workflow rules for indexed local documentation search, semantic retrieval, and doc-graph traversal"`
       * Heading `# KBDB Instructions`
       * Pack name `kbdb`, server name `kbdb`, degraded token `KBDB_UNAVAILABLE`, source configuration `{{KBDB_SOURCES_PATH}}` (resolved to `.kbdb/config/sources.yaml` in mirror), binary path `{{KBDB_BINARY_PATH}}` (resolved to `.kbdb/bin/kbdb.exe` in mirror), embedding model env var `KBDB_EMBED_MODEL_DIR` defaulting to `.kbdb/models/all-MiniLM-L6-v2`, data ownership `.kbdb/`, footer `Generated by gsd | Template: kbdb.instructions.md.tmpl`.
  2. **Update `capability-pack-enforcement` and foundation templates + mirrors**:
     * In `templates/instructions/capability-pack-enforcement.instructions.md.tmpl` and `.github/instructions/capability-pack-enforcement.instructions.md`: replace `graphtor-docs` with `kbdb` (`(agent-engram, kbdb)`, `.github/instructions/kbdb.instructions.md`, `<!-- defer:kbdb -->`, `| **kbdb** (indexed local documentation retrieval) | <!-- route:kbdb --> |`).
     * In `templates/foundation/AGENTS.md.tmpl` and `AGENTS.md`: replace `graphtor-docs` / `.graphtor/` with `kbdb` / `.kbdb/` and `kbdb.instructions.md`.
     * In `templates/foundation/copilot-instructions.md.tmpl` and `.github/copilot-instructions.md`: replace `graphtor-docs` / `.graphtor/` with `kbdb` / `.kbdb/` (`<!-- kbdb:start -->` .. `<!-- kbdb:end -->`, `## KBDB Documentation Retrieval — Capability Pack Overlay`, `.github/instructions/kbdb.instructions.md`).
     * In `templates/foundation/constitution.instructions.md.tmpl`, `.github/instructions/constitution.instructions.md` (bumping `**Version**: 1.1.0` -> `**Version**: 1.1.1` per Constitution Governance), and `.github/instructions/harness-architecture.instructions.md`: replace `graphtor-docs` / `.graphtor/` with `kbdb` / `.kbdb/`.
  3. **Update agent, skill, prompt, and startup-script templates + mirrors**:
     * In `templates/agents/{_stage,_ship}.agent.md.tmpl` and `.github/agents/{_stage,_ship,auto-mergeinstall}.agent.md`: replace `graphtor-docs` with `kbdb`, `.github/instructions/graphtor-docs.instructions.md` with `.github/instructions/kbdb.instructions.md`, `Step 0.1d: Graphtor-Docs Server Check` with `Step 0.1d: KBDB Server Check`, and `GRAPHTOR_OK` / `GRAPHTOR_UNAVAILABLE` with `KBDB_OK` / `KBDB_UNAVAILABLE`.
     * In `templates/skills/{brainstorm,deliberate,impl-plan,spike}/SKILL.md.tmpl` and `.github/skills/{brainstorm,deliberate,impl-plan,spike}/SKILL.md`: replace `graphtor-docs` with `kbdb` and `.github/instructions/graphtor-docs.instructions.md` with `.github/instructions/kbdb.instructions.md` (maintaining byte-exact render parity between each `.tmpl` and `.github/skills/<name>/SKILL.md`).
     * In `.github/skills/{install-harness,tune-harness,workspace-discovery}/SKILL.md` and `.github/prompts/install-harness.prompt.md`: replace `graphtor-docs` / `graphtor_docs` / `GRAPHTOR_*` / `.graphtor/` with `kbdb` / `KBDB_*` / `.kbdb/` (`{{KBDB_ENABLED}}`, `{{KBDB_DETECTED}}`, `{{KBDB_SOURCES_PATH}}`, `{{KBDB_BINARY_PATH}}`, `{{KBDB_EMBED_MODEL_DIR}}`, `{{KBDB_ENV_BLOCK}}`, `KBDB_EMBED_MODEL_DIR`, `kbdb_overlay_incomplete`), and note in `install-harness`, `tune-harness`, and `workspace-discovery` that legacy `graphtor-docs` / `graphtor_docs` entries in retained profiles/configs are normalized/tolerated as legacy aliases for `kbdb`.
     * In `templates/scripts/start.ps1.tmpl`, `templates/scripts/start.sh.tmpl`, `templates/scripts/.env.local.tmpl`, `start.ps1`, and `start.sh`: update sidecar name `"graphtor-docs"` -> `"kbdb"` (while accepting legacy `"graphtor-docs"` in the `start.ps1(.tmpl)` / `start.sh(.tmpl)` sidecar condition so un-migrated `sidecars` lists still trigger the `kbdb` sync), binary lookup `kbdb` / `.kbdb/bin/kbdb(.exe)`, warning messages `kbdb sync failed (non-fatal)`, and `{{KBDB_ENV_BLOCK}}`.
  4. **Update `.gsd/config.yaml`, `.gsd/workspace-profile.yaml`, and `.gsd/harness-manifest.yaml`**:
     * In `.gsd/config.yaml`: replace `"graphtor-docs"` with `"kbdb"` in `capability_packs` and `sidecars`.
     * In `.gsd/workspace-profile.yaml`: replace `"graphtor-docs"` with `"kbdb"` in `harness_recommendations.capability_packs` and `recommendation_reasons.capability_packs`, update signals to `.kbdb/bin/kbdb.exe` and `.kbdb/config/sources.yaml`, and rename top-level `graphtor_docs:` to `kbdb:` with `sources_path: ".kbdb/config/sources.yaml"`.
     * In `.gsd/harness-manifest.yaml`:
       * Replace `"graphtor-docs"` with `"kbdb"` in `capability_packs` and `capability_pack_overlays` (updating `overlay_targets` and `verification_checks` to `kbdb.instructions.md`, `KBDB_UNAVAILABLE`, `kbdb` section, and `route:kbdb`).
       * Update artifact entry `.github/instructions/graphtor-docs.instructions.md` to `path: ".github/instructions/kbdb.instructions.md"` and `template: "instructions/kbdb.instructions.md.tmpl"`.
       * Add `KBDB_SOURCES_PATH: ".kbdb/config/sources.yaml"` and `KBDB_BINARY_PATH: ".kbdb/bin/kbdb.exe"` in `variables_used`.
       * Recompute and update LF-normalized SHA-256 checksums for all modified manifest-tracked artifacts plus top-level `profile_hash` and `config_hash`.
* **Acceptance Criteria**:
  * `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` exits `0` with `status == "PASS"`, `0` blockers, `0` strict schema blockers, `0` unresolved placeholders, `88` rendered artifacts, `12` skipped artifacts (`100` total), and `0` `user-modified` checksum drift entries.
  * `go test ./internal/verifyworkspace/...` passes.

### Unit U3: Restore `.mcp.json` `--read-only` Shim Posture (`77052F07`) and Harden `scripts/convert-to-kbdb.ps1` (`AFB84344`, `C8C7198D`, `9D61A77E`) with Automated Regression Tests

* **Size / Complexity**: `M` / `medium`
* **Declared Surface**: `harness-surface:harness-architect` (modifies executable conversion logic and security-sensitive containment checks in `scripts/convert-to-kbdb.ps1` and `.mcp.json`, verified via RED-to-GREEN tests in `internal/verifyworkspace/kbdb_conversion_test.go`)
* **Depends On**: U1
* **Owned Files**:
  * `.mcp.json`
  * `scripts/graphtor-mcp-shim.cjs`
  * `scripts/convert-to-kbdb.ps1`
  * `internal/verifyworkspace/kbdb_conversion_test.go`
* **Execution Posture**: test-first (P-002 / P-004 `harness-architect` RED-to-GREEN roster; use `engram --workspace "C:\Source\GitHub\GSD" search` first; scaffold failing RED tests in `internal/verifyworkspace/kbdb_conversion_test.go` before applying the script and `.mcp.json` fixes)
* **Changes**:
  1. **`.mcp.json` and `scripts/graphtor-mcp-shim.cjs` (`77052F07`)**:
     * In `.mcp.json`: set the `"kbdb"` server entry to:
       ```json
       "kbdb": {
         "type": "stdio",
         "command": "bun",
         "args": ["scripts/graphtor-mcp-shim.cjs", "kbdb", "serve", "--read-only"],
         "x-kbdb-managed": true,
         "tools": ["*"]
       }
       ```
     * In `scripts/graphtor-mcp-shim.cjs`: update the header comments to document `kbdb serve --read-only` alongside legacy `graphtor-docs` while preserving the file path `scripts/graphtor-mcp-shim.cjs`.
  2. **`scripts/convert-to-kbdb.ps1` Hardening (`AFB84344`, `C8C7198D`, `9D61A77E`, `77052F07`)**:
     * **`AFB84344` (Shared Containment & Ancestor Reparse-Point Guard)**:
       * Reject `$WorkspacePath` at startup if `Test-IsReparsePoint $WorkspacePath` is true before resolving `$workspaceRoot`.
       * Add `Assert-WorkspaceContainedPath([string]$WorkspaceRoot, [string]$LiteralPath, [switch]$AllowRoot)`:
         * Rejects if `$WorkspaceRoot` itself is a reparse point.
         * Computes canonical/full paths via `[System.IO.Path]::GetFullPath($WorkspaceRoot)` and `[System.IO.Path]::GetFullPath($LiteralPath)`.
         * Verifies segment-boundary containment: unless `-AllowRoot` is set and `$LiteralPath` equals `$WorkspaceRoot`, `$fullTarget` must start with `$normalizedRoot + [System.IO.Path]::DirectorySeparatorChar` (using case-sensitive `Ordinal` on non-Windows or when per-directory case sensitivity is enabled on Windows, and `OrdinalIgnoreCase` otherwise).
         * Walks every relative segment from `$WorkspaceRoot` down to `$fullTarget`: for every existing directory or file along the chain, checks `Test-IsReparsePoint` (`Attributes -band [System.IO.FileAttributes]::ReparsePoint`) and throws `"Refusing to operate on symlink or junction along path: <current>"` if true, and verifies `(Resolve-Path -LiteralPath $current).Path` remains inside `$WorkspaceRoot`.
       * Invoke `Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath <path>` inside `Write-Utf8NoBom` and before every file/directory read, write, copy, move, delete, or rename in Steps 1–6:
         * Step 1: `$oldDir` (`.graphtor`) and `$newDir` (`.kbdb`).
         * Step 2: `$activeWsDir`, `$oldLock` (`graphtor.lock`), `$newLock` (`kbdb.lock`), `$binDir` (`.kbdb/bin`), all executable source/destination paths in `.kbdb/bin`, default in-workspace `target\release\kbdb.exe` binary source (plus `Test-IsReparsePoint` check on explicit `-BinaryPath`), and standalone directories `@('', 'target\release', 'target\debug')` and their executables.
         * Step 3: `$gitignorePath` (`.gitignore`).
         * Step 4: every candidate in `$mcpCandidates` (`.mcp.json`, `.vscode\mcp.json`, `.cursor\mcp.json`, `.github\copilot\mcp.json`), checking ancestor directories (`.vscode`, `.cursor`, `.github`, `.github\copilot`) via `Assert-WorkspaceContainedPath` before reading or writing.
         * Step 5: `$envLocalPath` (`.env.local`).
         * Step 6: `$configDir` (`.kbdb\config`) and each `$yamlFile.FullName` before reading or writing.
     * **`C8C7198D` (Dual Executable-Name Pairs Including Extensionless Binaries)**:
       * Define `$exePairs = @(@{ Old = 'graphtor-docs.exe'; New = 'kbdb.exe' }, @{ Old = 'graphtor-docs'; New = 'kbdb' })`.
       * In both `.kbdb/bin` and the standalone loop over `@('', 'target\release', 'target\debug')`, iterate over both pairs in `$exePairs`:
         * Validate both `$oldExePath` and `$newExePath` with `Assert-WorkspaceContainedPath`.
         * In `.kbdb/bin`, if `$newExePath` already exists alongside `$oldExePath`, remove the superseded `$oldExePath`; otherwise use `git mv` when tracked by git or `Rename-Item` when untracked.
         * In the standalone loop (`''`, `'target\release'`, `'target\debug'`), rename `$oldRootExe` -> `$newRootExe` (using `git mv` when tracked or `Rename-Item` otherwise) when `$oldRootExe` exists and `$newRootExe` does not.
     * **`9D61A77E` (`.gitignore` Rule Rewrite Preserving Anchoring)**:
       * Update Step 3 `.gitignore` replacement regexes so optional leading `/` and bare directory forms are rewritten while preserving anchoring:
         `-replace '(?m)^([ \t]*!?[ \t]*/?)\.graphtor(?=/|\r?$)', '$1.kbdb'`
         (converting `.graphtor/` -> `.kbdb/`, `/.graphtor/` -> `/.kbdb/`, `.graphtor` -> `.kbdb`, `/.graphtor` -> `/.kbdb`, and `/.graphtor/subpath` -> `/.kbdb/subpath` without matching `.graphtor-other`).
     * **`77052F07` (MCP Config Conversion Preserving `--read-only` and `./kbdb` Root Command)**:
       * In Step 4 MCP config conversion:
         * Protect `graphtor-mcp-shim.cjs` from accidental rename while replacing `graphtor-docs(\.exe)?` -> `kbdb$1` (including `"./graphtor-docs"` -> `"./kbdb"` and `".\\graphtor-docs"` -> `".\\kbdb"`).
         * Ensure that if an MCP server `"kbdb"` entry invokes `"serve"` without `"--read-only"` (e.g., `"args": ["serve"]` or `"args": ["scripts/graphtor-mcp-shim.cjs", "kbdb", "serve"]`), `"--read-only"` is appended immediately after `"serve"`, and any backslash `"scripts\\graphtor-mcp-shim.cjs"` arg is normalized to portable forward-slash `"scripts/graphtor-mcp-shim.cjs"`.
  3. **`internal/verifyworkspace/kbdb_conversion_test.go`**:
     * Add `TestMCPJsonKBDBReadOnlyShimPosture(t *testing.T)`: parses `.mcp.json` at the repo root and asserts `mcpServers.kbdb` has `command == "bun"`, `args == ["scripts/graphtor-mcp-shim.cjs", "kbdb", "serve", "--read-only"]`, `x-kbdb-managed == true`, and `tools == ["*"]`.
     * Add `TestConvertToKBDBScriptContainmentAndConversions(t *testing.T)`: invokes `powershell` / `pwsh` on `scripts/convert-to-kbdb.ps1` against isolated temp workspaces to verify:
       1. `9D61A77E`: `.gitignore` with `/.graphtor/`, `.graphtor/`, `/.graphtor`, `.graphtor`, and `.graphtor-keep` rewrites the first four to `/.kbdb/`, `.kbdb/`, `/.kbdb`, `.kbdb` and leaves `.graphtor-keep` untouched.
       2. `C8C7198D`: standalone root `graphtor-docs` (no `.exe`) and `target/release/graphtor-docs` and `.graphtor/bin/graphtor-docs` are renamed to `kbdb`, alongside `.exe` variants.
       3. `77052F07`: `.mcp.json` with `"graphtor-docs"` / `"kbdb"` and `"args": ["serve"]` or shim args is converted to `"kbdb"` with `"--read-only"` and `"x-kbdb-managed": true`.
       4. `AFB84344`: when an ancestor directory (such as `.vscode`, `.kbdb/config`, or `target/release`) is a directory junction or symlink pointing outside `$workspaceRoot`, `convert-to-kbdb.ps1` fails closed with a non-zero exit code and does not modify the external target.
* **Acceptance Criteria**:
  * `go test -v ./internal/verifyworkspace -run "TestMCPJsonKBDBReadOnlyShimPosture|TestConvertToKBDBScriptContainmentAndConversions"` passes.

### Unit U4: Synchronize Active Operator-Facing Documentation and `CHANGELOG.md`

* **Size / Complexity**: `S` / `low`
* **Declared Surface**: `harness-surface:none` (touches documentation and changelog files only; zero `.go` files modified)
* **Depends On**: U2, U3
* **Owned Files**:
  * `docs/capability-packs.md`
  * `docs/installation.md`
  * `docs/environment-setup.md`
  * `docs/getting-started.md`
  * `docs/product-specs/gsd-framework-specifications.md`
  * `README.md`
  * `CHANGELOG.md`
* **Execution Posture**: documentation consistency synchronization (use `engram --workspace "C:\Source\GitHub\GSD" search` first; preserve historical provenance boundary)
* **Changes**:
  1. **`docs/capability-packs.md`**:
     * Replace `graphtor-docs` with `kbdb` in the `Current packs in gsd` table, `Retrieval-enforcement coordinator (agent-engram, kbdb)`, and `Example: kbdb as a formal overlay` (`kbdb.instructions.md`, `.kbdb/`, `.kbdb/config/sources.yaml`, `.kbdb/bin/`, `KBDB_UNAVAILABLE`), noting that `graphtor-docs` was renamed to `kbdb` (`045-DL`) and legacy `graphtor-docs` references are tolerated as non-blocking compatibility drift.
  2. **`docs/installation.md`, `docs/environment-setup.md`, `docs/getting-started.md`, `docs/product-specs/gsd-framework-specifications.md`, and `README.md`**:
     * Update active references from `graphtor-docs` / `.graphtor/` / `GRAPHTOR_EMBED_MODEL_DIR` to `kbdb` / `.kbdb/` / `KBDB_EMBED_MODEL_DIR` (preserving the historical `129-S` root-cause note in `docs/environment-setup.md` as historical context while showing current `sidecars: ["backlogit", "engram", "kbdb"]` and `.kbdb/` defaults).
  3. **`CHANGELOG.md`**:
     * Add an entry under `## [Unreleased]` documenting the `graphtor-docs` -> `kbdb` capability-pack migration (`FCD7A8CB`, `045-DL`), `.mcp.json` `--read-only` shim posture (`77052F07`), and `scripts/convert-to-kbdb.ps1` containment, executable-pair, and `.gitignore` hardening (`AFB84344`, `C8C7198D`, `9D61A77E`), while leaving historical lower release entries untouched.
* **Acceptance Criteria**:
  * All edited Markdown files pass `MD001`, `MD025`, and `MD041` (P-008).
  * `go test ./...` and `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` pass with `0` blockers.

## Dependency Graph

```text
U1 (Registry + Schemas + Go schemacontracts/verifyworkspace/deploy/testgraph + Legacy Tolerance)
 ├──> U2 (Templates + Installed Mirrors + Startup Scripts + .gsd/ Config/Profile/Manifest Checksums)
 └──> U3 (.mcp.json --read-only Shim + scripts/convert-to-kbdb.ps1 Hardening + Regression Tests)
        └──> U4 (Active Docs + README.md + CHANGELOG.md Synchronization; depends on U2, U3)
```

The dependency graph is a DAG with zero cycles and zero file-ownership overlap across U1–U4.

## Plan Hardening Signals (REQUIRED)

* **Public API, schema, or contract change**: **Present** — updates `templates/packs/capability-pack-registry.yaml`, `schemas/capability-pack-registry.schema.json`, `schemas/harness-config*`, `schemas/harness-manifest*`, `schemas/workspace-profile*`, and `internal/schemacontracts/`.
* **Security, auth, permission, or compliance-sensitive behavior**: **Present** — enforces `--read-only` MCP server posture in `.mcp.json` (`77052F07`), prevents untracked `.kbdb/` data staging via `.gitignore` (`9D61A77E`), and closes ancestor directory symlink/junction escape paths in `scripts/convert-to-kbdb.ps1` (`AFB84344`).
* **Migration, backfill, destructive data/config action, or irreversible step**: **Present** — renames `templates/instructions/graphtor-docs.instructions.md.tmpl` -> `templates/instructions/kbdb.instructions.md.tmpl` and `.github/instructions/graphtor-docs.instructions.md` -> `.github/instructions/kbdb.instructions.md`, and migrates `.gsd/{config,workspace-profile,harness-manifest}.yaml` with legacy alias tolerance.
* **External integration, operator checkpoint, or external dependency**: **Present** — integrates with the external `kbdb` binary / MCP server and `scripts/graphtor-mcp-shim.cjs`.
* **High runtime, rollout, or rollback risk**: **Present** — touches manifest-tracked templates and mirrors verified by `gsd verify-workspace`.

Requires plan hardening: yes

## Plan Hardening

### Hardening Need and Risk Triggers (P-006)

`Requires plan hardening: yes` because this plan modifies:

1. **Capability-pack registry, JSON schemas, and Go verifier/installer/contract packages** (`templates/packs/capability-pack-registry.yaml`, `schemas/**`, `internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`, `internal/testgraph/`).
2. **Security-sensitive MCP server flags and filesystem containment in `scripts/convert-to-kbdb.ps1`** (`77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`).
3. **Manifest-checksummed templates, installed dogfood mirrors, and startup scripts** (`templates/**`, `.github/**`, `start.ps1`, `start.sh`, `AGENTS.md`, `.gsd/harness-manifest.yaml`).

### Protected Invariants

* **INV-KBDB-1 (Canonical External Pack Set)**: `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` contain **only** `agent-engram`, `backlogit`, and `kbdb`.
* **INV-KBDB-2 (Non-Blocking Legacy `graphtor-docs` Tolerance)**: Any existing target workspace `.gsd/config.yaml`, `.gsd/harness-manifest.yaml`, or `.gsd/workspace-profile.yaml` listing `"graphtor-docs"` (or `graphtor_docs:`) produces a non-blocking `legacy-{config,manifest,profile}-capability-pack` warning and `normalize-legacy-{config,manifest,profile}-capability-packs` migration proposal (`ReportHasFailures == false`), and `gsd install --packs` normalizes `"graphtor-docs"` to `"kbdb"` with a `LEGACY_PACK_ALIAS` warning rather than failing with `ExitScaffold`.
* **INV-KBDB-3 (Read-Only MCP Shim Posture)**: `.mcp.json` invokes `kbdb` through `bun scripts/graphtor-mcp-shim.cjs kbdb serve --read-only` with `"x-kbdb-managed": true` and `"tools": ["*"]`, while `start.ps1` and `start.sh` run `kbdb sync` before launching the AI CLI tool so the read-only MCP server always serves a fresh index.
* **INV-KBDB-4 (Workspace Root Containment & Ancestor Reparse-Point Rejection)**: `scripts/convert-to-kbdb.ps1` validates every target path and every ancestor segment from `$workspaceRoot` to the target via `Assert-WorkspaceContainedPath`, refusing to read, write, copy, move, delete, or rename through any symlink or junction (`ReparsePoint`) or outside `$workspaceRoot`.
* **INV-KBDB-5 (Historical Provenance Immutability)**: Zero files under `docs/archive/`, `docs/closure/`, `docs/memory/`, `docs/plans/` (prior plans), `docs/reviews/` (prior reviews), `docs/compound/`, `docs/spikes/`, `docs/decisions/` (prior deliberations), `docs/telemetry/`, `.backlogit/archive/`, or `tests/fixtures/` are modified.
* **INV-KBDB-6 (Zero Unresolved Placeholders & Exact Manifest Checksums)**: Every rendered artifact in `.gsd/harness-manifest.yaml` (`88` rendered, `12` skipped, `100` total) resolves with zero `{{...}}` placeholders and matches its LF-normalized SHA-256 checksum (`0` `user-modified` entries).

### Reinforcing Instructions and Prior Learnings Consulted

* `docs/compound/015-s-graphtor-docs-pack-registration.md` — capability-pack registration touchpoints and `sources_path` vs `config_paths[]` separation.
* `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md` — `serve --read-only` requires explicit startup sidecar `sync` in `start.ps1` / `start.sh`.
* `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md` — path-segment containment and reparse-point checking on Windows and POSIX.
* `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` — LF-normalized SHA-256 checksum computation in `.gsd/harness-manifest.yaml`.
* `.github/instructions/strict-safety.instructions.md` and `.github/policies/workflow-policies.md` (P-002, P-004, P-006, P-008, P-010, P-011, P-021).

### Risky Actions (`ProposedAction` / `ActionRisk` / `ActionResult`)

| ProposedAction | Targets | ActionRisk | Approval / Containment | Initial ActionResult |
|---|---|---|---|---|
| **PA-1**: Rename `graphtor-docs` -> `kbdb` across `templates/packs/capability-pack-registry.yaml`, JSON schemas (`schemas/**`), and Go packages (`internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`, `internal/testgraph/`). | `templates/packs/capability-pack-registry.yaml`, `schemas/**`, `internal/**` | `moderate` | Authorized by operator intake `FCD7A8CB`; paired with `LegacyUnsupportedPacks["graphtor-docs"]`, `RenamedCapabilityPacks`, `sidecars` legacy enum tolerance, and `KBDB_*`/`GRAPHTOR_*` dual variable binding in the same commit (U1). | `approved` |
| **PA-2**: Rename `templates/instructions/graphtor-docs.instructions.md.tmpl` -> `templates/instructions/kbdb.instructions.md.tmpl` and `.github/instructions/graphtor-docs.instructions.md` -> `.github/instructions/kbdb.instructions.md` via `git mv`, update all templates/mirrors/startup scripts and `.gsd/{config,workspace-profile,harness-manifest}.yaml`, and refresh LF-normalized SHA-256 checksums. | `templates/**`, `.github/**`, `start.ps1`, `start.sh`, `AGENTS.md`, `.gsd/*.yaml` | `moderate` | Sequenced in U2 after U1; verified with `gsd verify-workspace --workspace . --gsd-home . --json` and `go test ./internal/verifyworkspace/...`. | `approved` |
| **PA-3**: Restore `--read-only` shim args in `.mcp.json` and harden `scripts/convert-to-kbdb.ps1` with `Assert-WorkspaceContainedPath`, dual executable-pair renames, and anchored `.gitignore` rewrites. | `.mcp.json`, `scripts/graphtor-mcp-shim.cjs`, `scripts/convert-to-kbdb.ps1`, `internal/verifyworkspace/kbdb_conversion_test.go` | `low` | Verified in isolated `t.TempDir()` workspaces by `TestMCPJsonKBDBReadOnlyShimPosture` and `TestConvertToKBDBScriptContainmentAndConversions`. | `approved` |

### Added Verification, Monitoring, Rollback, and Operator Checkpoints

* **Environment Prechecks**:
  * Confirm `engram --workspace "C:\Source\GitHub\GSD" workspace-status` is bound and used first before file reads in every unit.
  * Confirm `go test ./internal/schemacontracts/... ./internal/verifyworkspace/... ./internal/deploy/... ./internal/testgraph/...` passes after each unit.
  * Run `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` after U2, U3, and U4 to confirm `status == "PASS"`, `0` blockers, `0` strict schema blockers, `0` unresolved placeholders, `88` rendered artifacts, `12` skipped artifacts (`100` total), and `0` `user-modified` checksum entries.
* **Negative & Boundary Tests Added Across U1 & U3**:
  * `TestSupportedCapabilityPacksMatchRegistry` (U1): fails if `templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks` diverge from `{"agent-engram", "backlogit", "kbdb"}` or still include `"graphtor-docs"`.
  * `TestLegacyGraphtorDocsPackTolerance` (U1): verifies `config`, `manifest`, and `profile` maps containing `"graphtor-docs"` emit non-blocking `legacy-*-capability-pack` warnings and `normalize-legacy-*-capability-packs` migration proposals with zero strict schema blockers.
  * `TestDeriveTemplateVariablesKBDBAndLegacyFallback` (U1): verifies `KBDB_SOURCES_PATH` and `KBDB_BINARY_PATH` are derived from `profile["kbdb"]` and fall back cleanly to `profile["graphtor_docs"]`.
  * `TestLoadEnvLocalAndInstallEdgeCases` (U1): verifies `gsd install --packs "backlogit,graphtor-docs"` logs `LEGACY_PACK_ALIAS` and selects `["backlogit", "kbdb"]`.
  * `TestMCPJsonKBDBReadOnlyShimPosture` & `TestConvertToKBDBScriptContainmentAndConversions` (U3): verifies `.mcp.json` `--read-only` shim configuration, `.gitignore` anchored rule rewrites (`/.graphtor/`, `.graphtor`), extensionless + `.exe` binary renames (`C8C7198D`), and fail-closed rejection of symlink/junction ancestors (`AFB84344`).
* **Monitoring & Rollback**:
  * **Monitoring signals**: `verify-workspace` `targeted_checks.capability_pack_enforcement`, `targeted_checks.frontmatter_conformity`, `checksum_scan`, and `rendered` count (`88`).
  * **Rollback triggers**: any `strict_schema_blockers`, `blockers`, `unresolved` placeholders, or failing tests in `go test ./...` or CI.
  * **Rollback procedure**: `git revert` the shipment merge commit (or per-task commits on the feature branch before merge).
  * **Owner & Validation Window**: Ship agent / operator; validated in pre-PR local review, `gsd verify-workspace`, and PR CI (`test`, `markdownlint`, `topology-check`, `ci-gate`).
* **Review-Gate Capability Risks**:
  * Reviewer subagent dispatch is available in this Stage session (`TOOL_OK: reviewer-subagent-dispatch`). All triggered personas (`Constitution Reviewer`, `Scope Boundary Auditor`, `Learnings Researcher`, `Architecture Strategist`, `Agent-Native Parity Reviewer`, `Security Lens Reviewer`, `Template Integrity Reviewer`, `Schema-CLI-Docs Coupling Reviewer`) will be dispatched (`dispatch_mode: multi-agent`), and literal `dispatch_mode:` and `decision:` markers will be recorded in both `docs/reviews/2026-10-27-kbdb-capability-pack-migration-plan-review.md` and the `## Plan Review` section of this plan.
* **Unresolved Operator Decisions**: None.

## Plan Review

dispatch_mode: multi-agent
TOOL_OK: reviewer-subagent-dispatch
Dispatched personas (5 subagents + 1 inline declared fallback): Architecture Strategist, Scope Boundary Auditor, Constitution Reviewer, Template Integrity Reviewer, Schema-CLI-Docs Coupling Reviewer, Security Lens Reviewer (inline pass after subagent returned empty output).
Review artifact: `docs/reviews/2026-10-27-kbdb-capability-pack-migration-plan-review.md`

### Persona Coverage Table

| Persona | Mode | Findings | Verdict |
|---|---|---|---|
| **Architecture Strategist** | Dispatched subagent | 1 P2 (`F1`), 1 P3 (`F2`) | Remediated -> PASS |
| **Scope Boundary Auditor** | Dispatched subagent | 0 findings | PASS |
| **Constitution Reviewer** | Dispatched subagent | 1 P3 (`F3`) | Remediated -> PASS |
| **Template Integrity Reviewer** | Dispatched subagent | 0 findings | PASS |
| **Schema-CLI-Docs Coupling Reviewer** | Dispatched subagent | 0 findings | PASS |
| **Security Lens Reviewer** | Dispatched subagent (empty) -> Inline rubric pass | 1 P2 (`F4`) | Remediated -> PASS |

### Cycle 1 Findings & Dispositions

decision: ADVISORY (0 P0, 0 P1, 2 P2, 2 P3) — all 4 findings remediated in Cycle 2

| ID | Sev | Persona | Finding | Disposition |
|---|---|---|---|---|
| F1 | P2 | Architecture Strategist | Deliberation `045-DL` requires tolerating legacy `.github/instructions/graphtor-docs.instructions.md` / `instructions/graphtor-docs.instructions.md.tmpl` in external target manifests without blocking, but once U2 renames `templates/instructions/graphtor-docs.instructions.md.tmpl` -> `templates/instructions/kbdb.instructions.md.tmpl`, `resolveSourceTemplate` in `internal/verifyworkspace/verify.go` would fail to find `instructions/graphtor-docs.instructions.md.tmpl` for an un-migrated target manifest and emit a `missing-template-source` blocker. | **FIXED**: Updated U1 (`internal/verifyworkspace/verify.go`) so `resolveSourceTemplate` maps `"instructions/graphtor-docs.instructions.md.tmpl"` / `"templates/instructions/graphtor-docs.instructions.md.tmpl"` to `"templates/instructions/kbdb.instructions.md.tmpl"` when the legacy template path is absent on disk, and added coverage in `TestDeriveTemplateVariablesKBDBAndLegacyFallback`. |
| F2 | P3 | Architecture Strategist | If an existing workspace's `.gsd/config.yaml` explicitly lists `sidecars: ["backlogit", "engram", "graphtor-docs"]`, `start.ps1.tmpl` and `start.sh.tmpl` should accept both `"kbdb"` and legacy `"graphtor-docs"` in their sidecar condition so the `kbdb` sync still runs prior to config normalization. | **FIXED**: Updated U2 (`start.ps1(.tmpl)` and `start.sh(.tmpl)`) to accept both `"kbdb"` and legacy `"graphtor-docs"` in the sidecar enablement check. |
| F3 | P3 | Constitution Reviewer | Per Constitution Governance, amending `.github/instructions/constitution.instructions.md` to rename the `graphtor-docs` overlay to `kbdb` should bump `**Version**: 1.1.0` -> `**Version**: 1.1.1`. | **FIXED**: Updated U2 Step 2 to bump `**Version**: 1.1.0` -> `**Version**: 1.1.1` in `.github/instructions/constitution.instructions.md`. |
| F4 | P2 | Security Lens Reviewer (inline pass) | In `scripts/convert-to-kbdb.ps1` (`AFB84344`), `Assert-WorkspaceContainedPath` must also run before reading MCP candidate files (`.vscode\mcp.json`, `.cursor\mcp.json`, `.github\copilot\mcp.json`) and `.kbdb\config\*.yaml` files (not only inside `Write-Utf8NoBom`), and `$WorkspacePath` and explicit `-BinaryPath` must be checked for `Test-IsReparsePoint` so symlinked workspace roots or symlinked source binaries are rejected before any read or copy. | **FIXED**: Updated U3 (`scripts/convert-to-kbdb.ps1` Change 2) to check `Test-IsReparsePoint` on `$WorkspacePath` and `-BinaryPath` and to call `Assert-WorkspaceContainedPath` before reading or writing every MCP candidate and `.kbdb\config\*.yaml` file. |

### Cycle 2 Verdict (Post-Remediation)

All P2 and P3 findings from Cycle 1 have been remediated in `docs/plans/2026-10-27-kbdb-capability-pack-migration-plan.md`. Zero P0, P1, or P2 findings remain.

dispatch_mode: multi-agent
decision: PASS

