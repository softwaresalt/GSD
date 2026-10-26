---
title: "Stage Session Memory: 219-S / 212-F Core Harness Consolidation and External-Tool-Only Capability Packs"
description: "Stage session continuity record for stash entries 8DEEF042 and 0F6B2B3B (deliberation 044-DL, feature 212-F, tasks 212.001-T..212.003-T, shipment 219-S)"
doc_type: memory
date: 2026-10-26
agent: stage
shipment_id: "219-S"
feature_id: "212-F"
deliberation_id: "044-DL"
---

# Stage Session Memory: `219-S` / `212-F` (`2026-10-26T01:31:30Z`)

## Summary

Executed the complete Stage pipeline for stash entries `8DEEF042` and `0F6B2B3B` per the operator's architectural directive:

* **External-Tooling Capability Packs (the ONLY capability packs)**: `agent-engram`, `backlogit`, and `graphtor-docs`.
* **Folded into Core Harness Set**: The 5 non-external-tool pack categories (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`), their 5 core instruction files (`.github/instructions/{browser-verification,continuous-learning,strict-safety,release-observability,adversarial-review}.instructions.md`), `.github/agents/subagents/adversarial-review.agent.md`, and all 14 remaining uninstalled template skills (`brainstorm`, `browser-automation`, `build-feature`, `compound`, `compound-refresh`, `doc-review`, `evolve`, `harness-doctor`, `iterative-experiment`, `learn`, `observe`, `safety-modes`, `security-audit`, `skill-search`, plus `scripts/search.{ps1,sh}`, with multi-root `SOURCE_GLOB` derivation across `structure.source_dirs` / `structure.source_layout`) move into the standard core harness install set.
* **Supersession of `0F6B2B3B`**: Eliminates the need for a skill-to-pack attribution layer for internal skills.
* **Legacy Tolerance**: Existing workspace configs, manifests, and profiles listing any of the 5 folded pack names emit non-blocking `legacy-*-capability-pack` warnings and migration proposals in `verify-workspace` (`FOLDED_CORE_PACK` warning in `gsd install --packs`) while keeping frozen historical schemas untouched.

## Artifacts Created & Updated

* **Deliberation (`044-DL`)**:
  * `.backlogit/queue/044-DL.md` (linked via `informs` to `212-F`)
  * `docs/decisions/2026-10-26-core-harness-consolidation-external-capability-packs-deliberation.md`
* **Implementation Plan & Hardening**:
  * `docs/plans/2026-10-26-core-harness-consolidation-external-capability-packs-plan.md` (`requires_plan_hardening: "yes"`, `plan_review_verdict: "PASS"`)
* **Multi-Persona Adversarial Plan Review**:
  * `docs/reviews/2026-10-26-core-harness-consolidation-external-capability-packs-plan-review.md` (`dispatch_mode: multi-agent`, `decision: PASS`)
* **Harvested Backlog Hierarchy**:
  * Feature `212-F`: *Core Harness Consolidation and External-Tool-Only Capability Packs (8DEEF042, 0F6B2B3B)* (`priority: high`, zero `harness-surface:*` labels)
  * Task `212.001-T`: *Update capability-pack registry, Go verifier (internal/verifyworkspace/), and deploy/schema-contract packages for external-only capability packs and legacy tolerance* (`labels: ["harness-surface:harness-architect"]`, `size: M`, `complexity: medium`; derives `SOURCE_GLOB` across all declared `structure.source_dirs` / `structure.source_layout` roots with `TestDeriveTemplateVariablesMultiRootSourceGlob` and uses transitional count in `verify_test.go` for U1 only)
  * Task `212.002-T`: *Render and install the 14 remaining core template skills (+ 2 skill-search scripts), 5 core instruction files, and adversarial-review subagent, register manifest checksums, and tighten verify_test.go* (`labels: ["harness-surface:none"]`, `size: M`, `complexity: low`, depends on `212.001-T`; renders/installs the 5 core instructions `browser-verification.instructions.md`, `continuous-learning.instructions.md`, `strict-safety.instructions.md`, `release-observability.instructions.md`, `adversarial-review.instructions.md` with updated core headers + `.github/agents/subagents/adversarial-review.agent.md` alongside the 14 skills + 2 scripts, registers all 22 artifacts in `.gsd/harness-manifest.yaml` for `86` rendered / `12` skipped / `98` total, and tightens `internal/verifyworkspace/verify_test.go` to exact `86`/`12`/`98` counts and unconditional `TestAgentSkillReferencesDogfoodWorkspace`)
  * Task `212.003-T`: *Migrate consumer activation conditions to core protocols, update install/tune/discovery skills and docs (+ manifest checksums), and verify fresh standard install* (`labels: ["harness-surface:none"]`, `size: M`, `complexity: low`, depends on `212.002-T`; migrates consumer activation conditions in `AGENTS.md.tmpl` + `AGENTS.md`, `copilot-instructions.md.tmpl`, `adversarial-review.instructions.md.tmpl` + mirror, `adversarial-review.agent.md.tmpl` + mirror, `runtime-verification`, `review`, `operational-closure`, and `plan-harden` + mirrors and checksums, updates global installer/tuner/discovery skills and docs, and verifies a fresh `standard` install with `capability_packs: []` across separated CLI scaffolding+handoff, `install-harness` composition, and `TestStandardPresetNoCapabilityPacksCoreProtocolsActive`)
* **PR #12 Copilot Review Remediation (`2026-10-26T01:58:00Z` Round 1, `2026-10-26T02:23:00Z` Round 2)**:
  * `PRRT_kwDOVWDC_s6wHKae` (comment `4373322657`, P1): Extended `044-DL`, the implementation plan, `212.002-T`, and `212.003-T` to update the headers of the core instruction templates, render/install and register them in `.gsd/harness-manifest.yaml`, migrate consumer activation conditions in `AGENTS.md.tmpl` (+ `AGENTS.md`), `copilot-instructions.md.tmpl`, `adversarial-review.instructions.md.tmpl`, `runtime-verification/SKILL.md.tmpl` (+ mirror), `review/SKILL.md.tmpl` (+ mirror), `operational-closure/SKILL.md.tmpl` (+ mirror), `plan-harden/SKILL.md.tmpl` (+ mirror), and `safety-modes/SKILL.md.tmpl` (+ mirror) from capability-pack guards to core surface/primitive conditions, and verify a fresh `standard` installation with `capability_packs: []` (`TestStandardPresetNoCapabilityPacksCoreProtocolsActive`).
  * `PRRT_kwDOVWDC_s6wHKam` (comment `4373322676`, P2): Restricted the relaxed `len(rend) >= 64` check in `internal/verifyworkspace/verify_test.go` to `212.001-T` (U1) as a transitional step only, and gave `212.002-T` (U2) ownership of `internal/verifyworkspace/verify_test.go` to require the exact final counts (`len(rend) == 86`, `len(skip) == 12`, `len(manifestArtifacts) == 98`) and unconditionally assert in `TestVerifyWorkspaceOnRepository` and `TestAgentSkillReferencesDogfoodWorkspace` that all 15 template skills + 4 global skills (`19` total core skills from `155.005-T`, and all `29` `CoreTemplateSkillNames`), all 5 core instruction files, and `.github/agents/subagents/adversarial-review.agent.md` exist on disk and resolve `INSTALLED` (zero `KNOWN_TEMPLATE` exemptions).
  * `PRRT_kwDOVWDC_s6wHYf2` (comment `4373414226`, P2): Updated `SOURCE_GLOB` derivation in `212.001-T` (U1) and `212.002-T` (U2) so `deriveTemplateVariables` derives `SOURCE_GLOB` across all declared `structure.source_dirs` / `structure.source_layout` roots in `.gsd/workspace-profile.yaml` (`"{cmd/gsd,internal}/**/*.go"` when multiple source roots exist, falling back to `<SOURCE_DIR>/**/*.<ext>` when only a single source root is declared), bound `SOURCE_GLOB: "{cmd/gsd,internal}/**/*.go"` in `.gsd/harness-manifest.yaml` `variables_used`, and added `TestDeriveTemplateVariablesMultiRootSourceGlob` in `internal/verifyworkspace/verify_test.go`.
  * `PRRT_kwDOVWDC_s6wHYgD` (comment `4373414247`, P1): Included rendering, installation, and `.gsd/harness-manifest.yaml` registration of both `templates/instructions/adversarial-review.instructions.md.tmpl` -> `.github/instructions/adversarial-review.instructions.md` and `templates/agents/adversarial-review.agent.md.tmpl` -> `.github/agents/subagents/adversarial-review.agent.md` (plus `ALT_REVIEW_PROVIDER`/`ALT_REVIEW_FAMILY` `"none"` defaults) in `212.002-T` (U2) and `212.003-T` (U3), adjusted the exact post-U2 counts to `86` rendered / `12` skipped / `98` total (`22` new artifacts), and required presence checks for both artifacts in `TestVerifyWorkspaceOnRepository` and `TestStandardPresetNoCapabilityPacksCoreProtocolsActive`.
  * `PRRT_kwDOVWDC_s6wHYgM` (comment `4373414259`, P2): Clearly separated (a) `gsd install --preset standard`'s CLI scaffolding + handoff step (`internal/deploy/deploy.go:600–621`), (b) the required `install-harness` agent composition step that writes the core artifacts and `.gsd/harness-manifest.yaml` before checking rendered artifacts and running `gsd verify-workspace`, and (c) the deterministic Go test fixture (`TestStandardPresetNoCapabilityPacksCoreProtocolsActive` in `internal/verifyworkspace/verify_test.go`).
* **Assembled Shipment (`219-S`)**:
  * `.backlogit/queue/219-S.md` (`priority: high`, `labels: ["dag-root"]`, `items: ["212-F", "212.001-T", "212.002-T", "212.003-T"]`)
  * Step 5.5 Resolver Preflight (`.\gsd.exe harness resolve --workspace . --shipment 219-S --json`): `state: "HARNESS_READY"`, `exit_code: 0`, `reason_code: "ALL_SURFACES_PRESENT"`
* **Archived Consumed Stash Entries**:
  * `8DEEF042` (`status: archived`)
  * `0F6B2B3B` (`status: archived`, after P-021 C6 reconciliation of `PR number: #10`)

## Next Steps

* Hand off shipment `219-S` (`covering_feature: 212-F`) to the Ship agent (`_Ship`) for execution (`212.001-T -> 212.002-T -> 212.003-T`).
