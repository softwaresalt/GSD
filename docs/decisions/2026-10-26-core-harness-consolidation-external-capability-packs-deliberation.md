---
title: "Deliberation: Core Harness Consolidation and External-Tool-Only Capability Packs"
description: "Stage deliberation (P-021 C6) for stash entries 8DEEF042 and 0F6B2B3B — folding non-external-tool capability packs and all 14 uninstalled template skills into the core harness set while restricting capability packs to external tooling (agent-engram, backlogit, graphtor-docs)"
doc_type: deliberation
date: 2026-10-26
status: decided
deliberation_id: "044-DL"
agent: stage
stash_entries:
  - 8DEEF042
  - 0F6B2B3B
requires_plan_hardening: "yes"
---

# Deliberation: Core Harness Consolidation and External-Tool-Only Capability Packs

## Problem Frame

During shipment `163-S` (feature `155-F`, tasks `155.005-T` and `155.002-T`, merged in PR `#10`),
the de-risking investigation (`docs/compound/2026-10-25-capability-pack-attribution-source.md`)
established two structural facts:

1. **No machine-readable skill-to-pack attribution source exists**:
   `templates/packs/capability-pack-registry.yaml` listed 8 capability packs (`agent-engram`,
   `backlogit`, `browser-verification`, `continuous-learning`, `strict-safety`,
   `release-observability`, `adversarial-review`, `graphtor-docs`), none of which declared skill
   ownership, while 14 of the 29 template skills in `templates/skills/` (`brainstorm`,
   `browser-automation`, `build-feature`, `compound`, `compound-refresh`, `doc-review`, `evolve`,
   `harness-doctor`, `iterative-experiment`, `learn`, `observe`, `safety-modes`, `security-audit`,
   `skill-search`) were not installed in `.github/skills/` in the dogfood workspace (the 15th
   skill named in `8DEEF042`, `harness-architect`, was already installed in `.github/skills/`).
2. **Internal harness features do not belong in capability packs**:
   Only 3 capability packs integrate with an external binary or MCP server:
   * `agent-engram` (`engram` MCP daemon / CLI)
   * `backlogit` (`backlogit` MCP server / CLI)
   * `graphtor-docs` (`graphtor-docs` MCP server / CLI)

   The remaining 5 packs (`browser-verification`, `continuous-learning`, `strict-safety`,
   `release-observability`, `adversarial-review`) have `mcp_requirements: []` and consist entirely
   of internal markdown instructions, skills, and review subagents. Categorizing them as optional
   "capability packs" artificially fragments the installed harness, forces `CheckAgentSkillReferences`
   (`internal/verifyworkspace/skillrefs.go`) to carry a `KNOWN_TEMPLATE` workaround for uninstalled
   template skills, and motivated the deferred scope expansion `0F6B2B3B` (proposing a new
   declarative skill-to-pack attribution artifact and schema).

Per the operator's architectural directive:

> "at this point, I don't see the point of describing or categorizing many of these agents and
> skills as part of a capability pack that are not related to an external tool, such as engram,
> graphtor, and backlogit. We should simplify the install to include ALL of the features that not
> related to external tooling as aforementioned into the core set and only extend as 'capability
> packs' external tooling."

## P-021 C5/C6 Traceability, Duplicate Scan, and Late-Identifier Reconciliation

### Source References Carried Forward (P-021 C2/C6)

* **`8DEEF042`** (capture-at-closure follow-up from `163-S`):
  * Originating shipment: `163-S`
  * Originating feature: `155-F`
  * Originating task: `155.002-T`
  * Originating PR: `#10` (`157826293b5663ac039bbda37f49ac89b90dc956`)
  * Companion learning: `docs/compound/2026-10-25-capability-pack-attribution-source.md`
* **`0F6B2B3B`** (pre-PR `DEFERRED SCOPE EXPANSION`, supersedes pseudo-ID `DSE-S5-1`):
  * Originating shipment: `163-S`
  * Originating feature: `155-F`
  * Originating tasks: `155.005-T`, `155.002-T`
  * Originating PR: `#10` (reconciled from `N/A` via `docs/closure/163-S-155-F-post-merge-closure.md`)
  * Originating review-thread ID: `N/A` (originated from pre-PR local plan-review persona finding
    and operator ruling at `163-S` closure; no GitHub review thread existed)
  * Origin artifact: `docs/plans/2026-08-31-ship5-fail-closed-harness-gates-plan.md`

### Unconditional Duplicate Scan (Obligation A)

* **CLEAN DUPLICATE SCAN**: Scanned all active stash entries in `.backlogit/stash.jsonl` for
  `0F6B2B3B`, `8DEEF042`, `DSE-S5-1`, `155.002-T`, `155.005-T`, `capability-pack attribution`,
  and `capability-pack-registry`. `0F6B2B3B` (the pre-PR deferred scope expansion to build a
  declarative skill-to-pack attribution source) and `8DEEF042` (the `163-S` closure follow-up
  recording the operator's architectural decision to fold all non-external-tool packs and skills
  into core) address the same architectural boundary and are deliberated together in `044-DL`,
  with `8DEEF042` superseding `0F6B2B3B`. Adjacent entries `47971057` (interactive TUI runtime
  installer for external capability-pack binaries) and `24374649` (general agent-to-instruction
  cross-reference detector) are distinct expansions. Zero duplicate entries found; no duplicate
  merge/archive required.

### Late-Identifier Reconciliation (Obligation B)

* `0F6B2B3B` was captured during pre-PR Stage plan review of `163-S` with `PR number: N/A` and
  `review-thread ID: N/A`.
* Under Stage's C6 stash authority, `0F6B2B3B` was reconciled in place via `backlogit_stash_edit`:
  * **PR number**: recovered as `#10` (merge commit `157826293b5663ac039bbda37f49ac89b90dc956`)
    from `docs/closure/163-S-155-F-post-merge-closure.md` and
    `docs/compound/2026-10-25-capability-pack-attribution-source.md`.
  * **review-thread ID**: no late identifier found (`0F6B2B3B` originated from a pre-PR local
    plan-review persona finding and was resolved by the operator's architectural ruling during
    `163-S`, not a GitHub review thread); `N/A` stands as a truthful terminal record.

## Prior Learnings Consulted (Step 1.8)

* `docs/compound/2026-10-25-capability-pack-attribution-source.md` (`confidence: high`):
  Documented the exact probe over all 19 skills in the `155.005-T` table (14 uninstalled template
  skills + `harness-architect` already installed + 4 global skills) and all 8 entries in
  `templates/packs/capability-pack-registry.yaml`.
* `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md`
  (`confidence: high`): Frozen versioned schema mirrors under `schemas/<contract>/<version>.schema.json`
  must never be mutated in place without a schema version bump; legacy capability pack tolerance in
  `internal/schemacontracts/` handles compatibility drift without mutating historical schemas.
* `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` (`confidence: high`):
  All manifest checksums in `.gsd/harness-manifest.yaml` must be computed over LF-normalized file
  bytes, and installed skill templates must promote leading `## <Title>` headings to `# <Title>`
  to satisfy `MD041`/`MD025`/`MD001` under P-008.

## Options Considered

| Option | Description | Pros | Cons |
|---|---|---|---|
| **Option A: Build Skill-to-Pack Attribution Layer (`0F6B2B3B`)** | Keep all 8 capability packs and add a `skills:` array to `capability-pack-registry.yaml` + schema + verifier resolver. | Preserves prior 8-pack taxonomy. | Directly contradicts operator directive; adds permanent schema/resolver complexity for internal skills (`brainstorm`, `build-feature`, `compound`, `safety-modes`, etc.) that have no external tool dependency. |
| **Option B: Core Harness Consolidation + External-Only Capability Packs + Legacy Tolerance (Chosen)** | (1) Restrict capability packs to external tools (`agent-engram`, `backlogit`, `graphtor-docs`); (2) Fold `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and `adversarial-review` plus all 14 uninstalled template skills into the core harness install set; (3) Tolerate legacy config/manifest/profile occurrences of the 5 folded pack names as non-blocking warnings/migration proposals in `verify-workspace` and `gsd install`. | Eliminates artificial pack fragmentation; makes all 29 template skills (and all 19 skills from the `155.005-T` table) `INSTALLED` in the dogfood workspace; supersedes `0F6B2B3B`; preserves backward compatibility for existing workspaces without mutating frozen schemas. | Requires coordinated updates across registry, Go verifier/deploy/schemacontracts, 14 installed skills + manifest checksums, and installer/tuner/discovery docs. |
| **Option C: Hard-Reject Folded Pack Names in Verifier** | Remove the 5 internal packs and treat any existing `.gsd/config.yaml`, `harness-manifest.yaml`, or `workspace-profile.yaml` listing them as a strict schema blocker. | Simpler verifier logic. | Breaks existing installed workspaces on upgrade; violates the non-destructive tuning and legacy-tolerance precedent established in `216-S`. |

## Chosen Direction & Architectural Contract

Adopt **Option B**:

### 1. External-Tooling Capability Packs (the ONLY Capability Packs)

Only integrations backed by an external binary or MCP server are capability packs:

* `agent-engram` (`mcp_requirements: ["engram"]`, `default_in_preset: ["full"]`, `retrieval_enforced: true`)
* `backlogit` (`mcp_requirements: ["backlogit"]`, `default_in_preset: ["full"]`)
* `graphtor-docs` (`mcp_requirements: ["graphtor-docs"]`, `default_in_preset: ["full"]`, `retrieval_enforced: true`)

`templates/packs/capability-pack-registry.yaml` and `verifyworkspace.SupportedCapabilityPacks`
list **only** `agent-engram`, `backlogit`, and `graphtor-docs`.

### 2. Folded into Core Harness Set

* **5 Former Internal Pack Categories Folded into Core**:
  `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and
  `adversarial-review` are no longer capability packs; their instruction templates, review
  subagents, and workflow guidance are part of the standard core harness install set (Primitives
  1, 4, 5, 6, 7, 8, 9, 10).
* **5 Core Instruction Files (+ `adversarial-review` Subagent) Rendered/Installed and Consumer Activation Conditions Migrated**:
  * Update the opening headers of `templates/instructions/browser-verification.instructions.md.tmpl`,
    `templates/instructions/continuous-learning.instructions.md.tmpl`,
    `templates/instructions/strict-safety.instructions.md.tmpl`,
    `templates/instructions/release-observability.instructions.md.tmpl`, and
    `templates/instructions/adversarial-review.instructions.md.tmpl` from `"Use these rules when
    the workspace has enabled the <pack> capability pack"` to state that they are core harness
    instructions applicable whenever the corresponding runtime surface, safety, observability,
    learning, or multi-model review primitive is in play.
  * Render and install all 5 core instruction files (`.github/instructions/browser-verification.instructions.md`,
    `.github/instructions/continuous-learning.instructions.md`,
    `.github/instructions/strict-safety.instructions.md`,
    `.github/instructions/release-observability.instructions.md`, and
    `.github/instructions/adversarial-review.instructions.md`) plus the standalone multi-model
    review subagent `.github/agents/subagents/adversarial-review.agent.md` (from
    `templates/agents/adversarial-review.agent.md.tmpl`) in the dogfood workspace and register
    their LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`.
  * Migrate consumer activation conditions in `templates/foundation/AGENTS.md.tmpl` (+ `AGENTS.md`),
    `templates/foundation/copilot-instructions.md.tmpl`,
    `templates/skills/runtime-verification/SKILL.md.tmpl` (+ `.github/skills/runtime-verification/SKILL.md`),
    `templates/skills/review/SKILL.md.tmpl` (+ `.github/skills/review/SKILL.md`),
    `templates/skills/operational-closure/SKILL.md.tmpl` (+ `.github/skills/operational-closure/SKILL.md`),
    `templates/skills/plan-harden/SKILL.md.tmpl` (+ `.github/skills/plan-harden/SKILL.md`), and
    `templates/skills/safety-modes/SKILL.md.tmpl` (+ `.github/skills/safety-modes/SKILL.md`) from
    `"when the <pack> capability pack is installed/enabled"` to core surface/primitive activation
    conditions, ensuring core protocols remain active on a fresh `standard` installation with no
    capability packs (`capability_packs: []`) across (a) `gsd install --preset standard` CLI
    scaffolding + handoff, (b) `install-harness` agent composition writing the core artifacts +
    manifest before `gsd verify-workspace`, and (c) the deterministic Go test fixture
    `TestStandardPresetNoCapabilityPacksCoreProtocolsActive`.
* **14 Remaining Template Skills (+ 2 `skill-search` Companion Scripts) Installed as Core, with Multi-Root `SOURCE_GLOB` Derivation**:
  Render and install all 14 previously uninstalled skill templates from `templates/skills/<name>/SKILL.md.tmpl`
  into `.github/skills/<name>/SKILL.md` (plus `templates/skills/skill-search/scripts/search.{ps1,sh}`
  into `scripts/search.{ps1,sh}`) and register their LF-normalized SHA-256 checksums in
  `.gsd/harness-manifest.yaml`:
  `brainstorm`, `browser-automation`, `build-feature`, `compound`, `compound-refresh`,
  `doc-review`, `evolve`, `harness-doctor`, `iterative-experiment`, `learn`, `observe`,
  `safety-modes`, `security-audit`, and `skill-search`.
  In `deriveTemplateVariables` (`internal/verifyworkspace/verify.go`), derive `SOURCE_GLOB`
  across all declared source roots in `.gsd/workspace-profile.yaml` (`structure.source_dirs` slice
  when present, or `structure.source_layout` split on `,`, producing `"{cmd/gsd,internal}/**/*.go"`
  for the dogfood workspace and falling back to `<SOURCE_DIR>/**/*.<ext>` when only a single source
  root is declared) so `security-audit` scans all declared source roots including `cmd/gsd`.
  With `harness-architect` and the other 14 template skills already installed (plus the 4 global
  skills `install-harness`, `tune-harness`, `verify-harness`, `workspace-discovery`), all 19
  skills from the `155.005-T` audit table (`15` template skills + `4` global skills) and all 29
  template skills in `templates/skills/` (`33` total skills in `.github/skills/`) are `INSTALLED`
  in the dogfood workspace, bringing `.gsd/harness-manifest.yaml` to `86` rendered artifacts (`64`
  pre-existing + `14` skills + `2` `skill-search` scripts + `5` core instructions + `1`
  `adversarial-review` subagent) + `12` skipped artifacts = `98` total manifest entries.
  `CheckAgentSkillReferences` retains `SkillRefKnownTemplate` for partial/starter target workspaces
  (where only a subset of primitives is installed), while in the dogfood repository
  `internal/verifyworkspace/verify_test.go` unconditionally asserts the exact final post-U2 counts
  (`86` rendered, `12` skipped, `98` manifest entries), presence of all 5 core instructions and
  `.github/agents/subagents/adversarial-review.agent.md`, and `TestAgentSkillReferencesDogfoodWorkspace`
  unconditionally asserts that all 19 core skills (`15` template + `4` global) and all 29
  `CoreTemplateSkillNames` exist on disk in `.github/skills/` and resolve `SkillRefInstalled`
  (`"INSTALLED"`) with zero `KNOWN_TEMPLATE` exemptions.
* **`0F6B2B3B` Superseded**:
  Because every internal skill is now part of the core harness install set and external capability
  packs (`agent-engram`, `backlogit`, `graphtor-docs`) are governed by their MCP/instruction
  overlays rather than pack-gated skill subsets, no skill-to-pack attribution artifact is needed.

### 3. Backward Compatibility & Legacy Tolerance

* **Frozen Historical Schema Mirrors Untouched**:
  `schemas/capability-pack-registry.schema.json`, `schemas/harness-config/*.schema.json`,
  `schemas/harness-manifest/*.schema.json`, `schemas/workspace-profile/*.schema.json`, and root
  schema mirrors remain untouched (3-pack YAML registry instances remain valid against the
  existing enum in `schemas/capability-pack-registry.schema.json`).
* **Verifier & Schema-Contracts Legacy Tolerance (`internal/schemacontracts/`, `internal/verifyworkspace/`)**:
  Define `FoldedCorePacks` (`browser-verification`, `continuous-learning`, `strict-safety`,
  `release-observability`, `adversarial-review`). When an existing workspace's `config.yaml`,
  `harness-manifest.yaml`, or `workspace-profile.yaml` still lists any of the 5 folded pack names,
  `schemacontracts.CollectContractStateWarnings` / `ClassifySchemaError` emits a non-blocking
  compatibility warning (`legacy-config-capability-pack` / `legacy-manifest-capability-pack` /
  `legacy-profile-capability-pack`) and pairs it with the `normalize-legacy-*-capability-packs`
  migration proposal rather than failing verification. Unlike `RemovedCapabilityPacks`
  (`agent-intercom`), core instruction and subagent artifacts (`browser-verification.instructions.md`,
  `continuous-learning.instructions.md`, `strict-safety.instructions.md`,
  `release-observability.instructions.md`, `adversarial-review.instructions.md`, and
  `.github/agents/subagents/adversarial-review.agent.md`) are NOT flagged as removed/orphan
  overlays when present in `manifest.artifacts[]`.
* **Deploy / Install CLI Legacy Tolerance (`internal/deploy/`)**:
  `PresetDefaultPacks` for `full` returns the 3 external-tool packs (`agent-engram`, `backlogit`,
  `graphtor-docs`); `standard` and `starter` default to `[]` (all internal capabilities are core).
  When an operator passes any of the 5 folded pack names via `--packs`, `gsd install` logs a
  non-blocking `FOLDED_CORE_PACK: <pack> is now part of the core harness (ignored as capability pack)`
  warning and continues rather than failing with `ExitScaffold`.
