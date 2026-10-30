---
title: "Incorporate First-Class grill-me Intent-Engineering Skill into the gsd Harness Plan"
description: "Deliver templates/skills/grill-me/SKILL.md.tmpl and .github/skills/grill-me/SKILL.md synthesizing mattpocock-eng-skills (grill-me/grilling/grill-with-docs), atv-phoenix (phoenix-think/phoenix-intent), and atv-starterkit (brainstorming + P-017 dark mode), integrate grill-me across Stage front-door intake (_stage.agent.md, brainstorm, deliberate, impl-plan, AGENTS.md, install-harness), register in .gsd/harness-manifest.yaml and verifyworkspace tests, and update docs (F59A6535)"
doc_type: plan
date: 2026-10-30
plan_id: "grill-me-skill-incorporation"
artifact_version: 1
revision: 1
plan_revision: 1
plan_review_cycles: 0
status: "draft"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "221-F"
shipment_id: "228-S"
deliberation_path: "docs/decisions/2026-10-30-grill-me-skill-incorporation-deliberation.md"
stash_entries:
  - "F59A6535"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-30-grill-me-skill-incorporation-deliberation.md covering stash entry F59A6535 (and documenting boundary separation from 08D71FD5 / 030-DL)"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/review-history/2026-10-30-grill-me-skill-incorporation-plan-review-attempt-01.md"
review_manifest: docs/reviews/2026-10-30-grill-me-skill-incorporation-plan-review.md
---

# Implementation Plan: Incorporate First-Class `grill-me` Intent-Engineering Skill into the `gsd` Harness (`228-S` / `221-F`)

## Problem Frame

Stash entry `F59A6535` (`medium` / `feature`, promoted to `high` for `228-S`) and the operator's Batch 4 directive require incorporating `grill-me` into `gsd` as a first-class, environment-agnostic intent-engineering skill synthesized from three pinned reference submodules in `.gitmodules`:

1. **`references/mattpocock-eng-skills`** (`49dd158d1076134a641b33efb035946536778336` — `skills/productivity/grill-me/SKILL.md`, `skills/productivity/grilling/SKILL.md`, `skills/engineering/grill-with-docs/SKILL.md`):
   * Models operator intent and design choices as a **branching design tree** where root decisions unlock dependent child decisions.
   * Conducts the interview in **rounds over the current frontier** (1–4 questions whose prerequisites are settled and can be answered *now* without guessing).
   * Formats each frontier question with `❓ **Q1** - **<question title>**: <question body>` followed by `➡️ **Recommended**: <recommended answer worded so "yes" accepts it>`.
   * Enforces **Fact vs. Decision Separation**: *"Finding facts is your job, never the user's"* — the agent researches repository, configuration, and architectural facts itself before and between rounds, asking the operator only for genuine intent and trade-off decisions.
   * Captures a durable **Settled Design-Tree Decisions** table (`D1..Dn`) and a **Domain Glossary** (`grill-with-docs`).
2. **`references/atv-phoenix`** (`4402d2bf9e1214547b521ccdbc9c8aeb1a6cd12b` — `skills/phoenix-think/SKILL.md`, `skills/phoenix-intent/SKILL.md`):
   * Organizes intent engineering into three movements: **GROUND** (evidence-backed codebase research using Engram/KBDB or file-based search fallback), **ELICIT** (Socratic deep interview exposing hidden assumptions across **Outcome**, **Boundaries**, **Constraints**, and **Context**), and **CRYSTALLIZE** (converging on crystal-clear intent whose deliverable includes **runnable objective acceptance checks** with failure-first `saw_red` -> `green_after_red` verification criteria).
3. **`references/atv-starterkit`** (`ad996736b879be87c7755df5c5017d5336203bbc` — `pkg/scaffold/templates/skills/brainstorming/SKILL.md` + `gsd` Policy **P-017**):
   * Begins with **Phase 0 Clarity & Operating-Mode Assessment**: skips redundant questioning when all four intent dimensions and runnable acceptance checks are already explicit in the input, and provides a non-blocking AFK fallback when `DARK_MODE_ACTIVE` is active (grounding codebase facts, recording explicit `[ASSUMED]` decisions with rationale, and halting with `DARK_MODE_HALTED` only on un-inferrable architectural or security boundaries).

Per `docs/decisions/2026-10-30-grill-me-skill-incorporation-deliberation.md`, stash entry `08D71FD5` (`030-DL` multi-model adversarial dialectic agent) remains separate and active in `.backlogit/stash.jsonl` as the `030-DL` Decision D5 durability counter.

## Requirements Trace

| Requirement ID | Source | Description | Target Unit | Verification |
|---|---|---|---|---|
| **R1** | `F59A6535`, Operator Directive, `037-DL`, `P-008` | Create `templates/skills/grill-me/SKILL.md.tmpl` and `.github/skills/grill-me/SKILL.md` conforming to `037-DL` skill frontmatter (`name: grill-me`, `description: "..."`, zero model-routing/tier keys), H1 `# Grill Me` heading (`P-008`), byte-exact render parity under `renderTemplate`, and zero `{{#TOOL_SCOPE` markers, synthesizing Design-Tree Frontier rounds (`❓ **Q#**` + `➡️ **Recommended**`), Fact-vs-Decision separation, `GROUND -> ELICIT -> CRYSTALLIZE` movements, runnable objective acceptance checks (`saw_red` -> `green_after_red`), and Phase 0 Clarity + `P-017` `DARK_MODE_ACTIVE` fallback. | **Unit 1** (`221.001-T`) | `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/...` |
| **R2** | `F59A6535`, `044-DL` (`219-S`) | Register `.github/skills/grill-me/SKILL.md` (`primitive: 4`, `template: "skills/grill-me/SKILL.md.tmpl"`) in `.gsd/harness-manifest.yaml` and update `internal/verifyworkspace/verify_test.go` and `internal/verifyworkspace/skillrefs_test.go` atomically (`CoreTemplateSkillNames` `29 -> 30`, total skills `33 -> 34`, rendered artifacts `88 -> 89`, total manifest artifacts `100 -> 101`) so `go test ./...` and `gsd verify-workspace` pass at the Unit 1 commit boundary. | **Unit 1** (`221.001-T`) | `go test -count=1 ./internal/verifyworkspace/...`, `.\gsd.exe verify-workspace --workspace . --json` |
| **R3** | `F59A6535` | Integrate `grill-me` into `templates/skills/{brainstorm,deliberate,impl-plan}/SKILL.md.tmpl` and `.github/skills/{brainstorm,deliberate,impl-plan}/SKILL.md` (with byte-exact template/mirror parity and refreshed LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`) so `brainstorm` and `deliberate` invoke or accept `grill-me`'s `GRILL_ME_INTENT_CRYSTALLIZED` design-tree decisions and runnable objective acceptance checks, and `impl-plan` maps those runnable checks into `Requirements Trace` and `Implementation Units`. | **Unit 2** (`221.002-T`) | `go test -count=1 ./internal/verifyworkspace/...`, `.\gsd.exe verify-workspace --workspace . --json` |
| **R4** | `F59A6535` | Integrate `grill-me` into `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md` (Role bullets, Named skills list, Step 1/Step 2 front-door intent-elicitation routing with P-017 dark-mode fallback), `templates/foundation/AGENTS.md.tmpl` + `AGENTS.md` (`Release Unit Pipeline` diagram and `Available Skills` table), `.github/skills/install-harness/SKILL.md` (Primitive 4 table and Step 2.5 Skill Layer), `CHANGELOG.md`, and `.gsd/harness-manifest.yaml` checksums. | **Unit 3** (`221.003-T`) | `go test -count=1 ./internal/verifyworkspace/...`, `.\gsd.exe verify-workspace --workspace . --json` |
| **R5** | `F59A6535` | Document `grill-me` under Primitive 4 in `docs/primitives.md` and credit `mattpocock-eng-skills` (`grill-me` / `grilling` / `grill-with-docs`) and `atv-phoenix` (`phoenix-think` / `phoenix-intent`) alongside `atv-starterkit` (`brainstorming`) in `docs/credits.md`. | **Unit 4** (`221.004-T`) | `npx markdownlint-cli2 "docs/primitives.md" "docs/credits.md"` |

## Scope Boundaries and Multi-File Batch Sizing Rationale

* **In Scope**:
  * Authoring `templates/skills/grill-me/SKILL.md.tmpl` and `.github/skills/grill-me/SKILL.md` and registering the installed mirror in `.gsd/harness-manifest.yaml` with updated skill/artifact count assertions in `internal/verifyworkspace/verify_test.go` and `internal/verifyworkspace/skillrefs_test.go`.
  * Integrating `grill-me` into `brainstorm`, `deliberate`, and `impl-plan` templates and mirrors.
  * Integrating `grill-me` into `_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md`, `AGENTS.md.tmpl` + `AGENTS.md`, `.github/skills/install-harness/SKILL.md`, and `CHANGELOG.md`.
  * Updating `docs/primitives.md` and `docs/credits.md`.
* **Out of Scope**:
  * Modifying any production Go code under `cmd/` or `internal/` (`CoreTemplateSkillNames` and `CheckAgentSkillReferences` in `internal/verifyworkspace/skillrefs.go` already discover `templates/skills/*/SKILL.md.tmpl` and `.github/skills/*/SKILL.md` dynamically).
  * Modifying any JSON schema under `schemas/` (`INV-CP-2`).
  * Implementing the multi-model adversarial dialectic agent described in `08D71FD5` (`030-DL`), which remains governed by `030-DL` Decision D5.
* **Multi-File Batch Sizing Rationale (Primitive 2)**:
  * **Unit 1 (`221.001-T`, `size: M`, `complexity: medium`, 5 files)**: `templates/skills/grill-me/SKILL.md.tmpl`, `.github/skills/grill-me/SKILL.md`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go`, and `internal/verifyworkspace/skillrefs_test.go` MUST move in a single atomic commit because `CoreTemplateSkillNames` scans `templates/skills/` on disk and `TestVerifyWorkspaceOnRepository` / `TestSkillRefsAllCoreTemplateSkillsResolveInstalled` immediately assert that all 30 template skills are installed in `.github/skills/` and registered in `.gsd/harness-manifest.yaml`.
  * **Unit 2 (`221.002-T`, `size: M`, `complexity: low`, 7 files)**: Paired template + mirror edits across the 3 upstream planning skills (`brainstorm`, `deliberate`, `impl-plan`) plus `.gsd/harness-manifest.yaml` checksum refreshes for the 3 mirrors form a single cohesive skill-layer batch (~1.25 hours).
  * **Unit 3 (`221.003-T`, `size: M`, `complexity: low`, 7 files)**: Paired template + mirror edits for `_stage.agent.md(.tmpl)` and `AGENTS.md(.tmpl)` plus `.github/skills/install-harness/SKILL.md`, `CHANGELOG.md`, and `.gsd/harness-manifest.yaml` checksum refreshes form a single cohesive agent/foundation/installer registration batch (~1.25 hours).
  * **Unit 4 (`221.004-T`, `size: S`, `complexity: low`, 2 files)**: Pure `docs/` prose update (`docs/primitives.md`, `docs/credits.md`) qualifying as a P-002 docs-route candidate (~0.5 hours).

## Implementation Units

### Unit 1 (`221.001-T`): Create `grill-me` Skill Template & Installed Mirror, Register in `.gsd/harness-manifest.yaml`, and Update `verifyworkspace` Skill/Artifact Count Tests

* **Source Stash IDs**: `F59A6535`
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Declared Surface**: `harness-surface:none` (templates, installed mirror, manifest, and `_test.go` files only; zero production `.go` files)
* **Dependencies**: None
* **File Budget**:
  * `templates/skills/grill-me/SKILL.md.tmpl` (new)
  * `.github/skills/grill-me/SKILL.md` (new)
  * `.gsd/harness-manifest.yaml`
  * `internal/verifyworkspace/verify_test.go`
  * `internal/verifyworkspace/skillrefs_test.go`
* **Execution Posture**: test-first / structural-verification-first (`TestAllTemplateFrontmatterConformity`, `TestVerifyWorkspaceOnRepository`, `TestAgentSkillReferencesDogfoodWorkspace`, `TestSkillRefsAllCoreTemplateSkillsResolveInstalled`)
* **Detailed Changes**:
  1. **`templates/skills/grill-me/SKILL.md.tmpl` & `.github/skills/grill-me/SKILL.md`**:
     * **Frontmatter (`037-DL` / `193-F` contract)**:
       ```yaml
       ---
       name: grill-me
       description: "Socratic design-tree frontier interview and intent-engineering skill — separate codebase facts from operator decisions, resolve branching design-tree questions in rounds with recommended defaults, and converge on crystal-clear intent with runnable objective acceptance checks before brainstorm, deliberate, or impl-plan"
       ---
       ```
       Include ZERO model-routing or tier keys (`model`, `max_subagent_tier`, `subagent_depth`, `model_family`, `model_provider`, `reasoning_effort`, `context_tier` are forbidden on skills).
     * **Heading Hierarchy (`P-008`)**: Start with `# Grill Me` (single H1), followed by `##` and `###` sections with blank lines around all lists, tables, and fenced code blocks.
     * **Template Variables Used** (all already bound in `.gsd/harness-manifest.yaml` `variables_used` and `deriveTemplateVariables`):
       * `{{DOCS_COMPOUND}}` (`docs/compound`)
       * `{{DOCS_PRODUCT_SPECS}}` (`docs/product-specs`)
       * `{{DOCS_DECISIONS}}` (`docs/decisions`)
       * `{{DOCS_PLANS}}` (`docs/plans`)
       * `{{DOCS_MEMORY}}` (`docs/memory`)
       * `{{BACKLOG_DIRECTORY}}` (`.backlogit`)
       * Do NOT include any `{{#TOOL_SCOPE` or `{{/TOOL_SCOPE` markers so `internal/verifyworkspace/toolscope_test.go` (`expectedToolScopedTemplates`) remains unchanged.
     * **Required Sections in `SKILL.md.tmpl` / `SKILL.md`**:
       * `## When to Use`: Invoked at the front door of feature/chore development (`/grill-me`, `"grill me"`, Stage Step 1/Step 2 intake, or Phase 1 of `brainstorm`/`deliberate`) whenever operator intent has hidden assumptions, underspecified boundaries, or branching design trade-offs that must be made explicit before planning.
       * `## Inputs`: `topic` (required), `depth` (`lightweight` | `standard` | `deep`, default `standard`), `max_rounds` (integer `1..4`, default `3`), `handoff` (`brainstorm` | `deliberate` | `plan` | `spec` | `inline` | `ask`, default `ask`), `dark_factory` (boolean, default `false`).
       * `## Output`: A structured **Crystallized Intent Block** (carried inline into `brainstorm`, `deliberate`, or `impl-plan`, or written to `{{DOCS_PRODUCT_SPECS}}/{YYYY-MM-DD}-{slug}-intent.md` with `doc_type: spec` when `handoff: spec`), plus the `GRILL_ME_INTENT_CRYSTALLIZED` session-output event.
       * `## Required Protocol`:
         * Capability pack routing (`agent-engram` for code relationships/symbols/impact analysis; `kbdb` for indexed local documentation lookup; file-based grep/glob/view fallback).
         * **Phase 0: Requirement-Clarity & Operating-Mode Gate (`atv-starterkit` + `P-017`)**:
           * Evaluate whether **Outcome**, **Boundaries** (in/out of scope), **Constraints**, **Context**, and **Runnable Objective Acceptance Checks** are already explicit. If all five are explicit, skip interactive rounds and proceed directly to **Movement 3 (CRYSTALLIZE)**.
           * **Dark Factory Mode (`DARK_MODE_ACTIVE` under P-017)**: When `dark_factory: true` or `DARK_MODE_ACTIVE` is active and the operator is AFK, do NOT stall on interactive questions for inferrable design branches. Run **Movement 1 (GROUND)** to establish codebase facts, resolve open design-tree frontier nodes into explicit `[ASSUMED]` decisions with codebase-grounded rationale, and emit `GRILL_ME_INTENT_CRYSTALLIZED` (`mode: dark_factory_assumed`). Halt with `DARK_MODE_HALTED` only when an un-inferrable architectural, destructive, or security boundary cannot be safely assumed.
         * **Movement 1 — GROUND: Fact vs. Decision Separation (`mattpocock-eng-skills` `grilling` + `atv-phoenix` `phoenix-think`)**:
           * *"Finding facts is your job, never the user's."* Before asking any question (and between rounds whenever an operator answer opens a new codebase area), inspect existing code, schemas, templates, tests, and `{{DOCS_COMPOUND}}/`. Never ask the operator a question that reading the repository can answer.
         * **Movement 2 — ELICIT: Design-Tree Frontier Rounds (`mattpocock-eng-skills` `grill-me`/`grilling` + `atv-phoenix` Socratic Four Dimensions)**:
           * Map open decisions across **Outcome**, **Boundaries**, **Constraints**, and **Context** as a **Design Tree** where parent decisions unlock or prune child branches.
           * In each round (bounded by `max_rounds`, max 4 rounds per circuit-breaker discipline), ask **only the current frontier** (1–4 independent decisions whose prerequisites are settled and can be answered *now* without guessing).
           * Format every frontier question with the recommendation-first structure so replying `"yes"` (or `"1: yes, 2: yes"`) accepts the recommended defaults:
             ```markdown
             ❓ **Q1** - **<Short Decision Title>**: <Focused question exposing the trade-off or hidden assumption>
             ➡️ **Recommended**: <Concrete recommendation grounded in repo evidence, worded so "yes" accepts it>
             ```
           * Wait for the operator's response before advancing to the next round. After each response, update the Design Tree, prune inapplicable branches, run targeted **Movement 1 (GROUND)** checks if new code surfaces were named, and present the next frontier until the frontier is empty.
         * **Movement 3 — CRYSTALLIZE: Explicit Intent, Glossary, & Runnable Objective Acceptance Checks (`atv-phoenix` `phoenix-think`/`phoenix-intent` + `mattpocock` `grill-with-docs`)**:
           * Produce the **Crystallized Intent Block** containing:
             1. **Intent Summary** (**Outcome**, **Boundaries: In Scope / Out of Scope**, **Constraints**, **Context**)
             2. **Settled Design-Tree Decisions (`D1..Dn`)** table (`ID`, `Question`, `Decision`, `Source: operator | repo-fact | assumed`, `Rationale`)
             3. **Domain Glossary** (key terms and invariants clarified during the interview, preventing terminology drift across plan and code)
             4. **Runnable Objective Acceptance Checks (`AC1..ACn`)** (concrete verifiable checks specifying the target command/assertion, expected failure-first `saw_red` signal before implementation, and `green_after_red` pass condition)
             5. **Assumptions & Residual Open Questions**
           * Emit `GRILL_ME_INTENT_CRYSTALLIZED` in session output and execute the selected `handoff` (`brainstorm`, `deliberate`, `plan`, `spec`, or `inline`).
       * `## Non-Goals and Role Boundary` (P-010: leaf-executor intake skill; never writes production code, mutates templates/configs, claims shipments, creates implementation branches/worktrees, or opens PRs).
       * `## Quality Criteria`, `## Resumption Protocol`, `## Model Routing` (`Tier 3 (Frontier)` in prose body, with provenance footer `Generated by gsd | Template: grill-me/SKILL.md.tmpl`).
  2. **`.gsd/harness-manifest.yaml`**:
     * Append the `.github/skills/grill-me/SKILL.md` entry under `artifacts:` (with `primitive: 4`, `template: "skills/grill-me/SKILL.md.tmpl"`, and `checksum:` set to the LF-normalized SHA-256 of `.github/skills/grill-me/SKILL.md`).
  3. **`internal/verifyworkspace/verify_test.go` & `internal/verifyworkspace/skillrefs_test.go`**:
     * In `internal/verifyworkspace/verify_test.go`:
       * `TestVerifyWorkspaceOnRepository`: update expected `len(rend)` from `88` to `89`, `len(rend)+len(skip)` from `100` to `101`, `len(arts)` from `100` to `101`, and `len(names)` (`CoreTemplateSkillNames`) from `29` to `30`.
       * `TestAgentSkillReferencesDogfoodWorkspace`: update expected `len(names)` from `29` to `30` and `len(all)` from `33` to `34`.
     * In `internal/verifyworkspace/skillrefs_test.go`:
       * `TestSkillRefsAllCoreTemplateSkillsResolveInstalled`: update expected `len(names)` from `29` to `30`.
* **Acceptance Criteria**:
  1. `.github/skills/grill-me/SKILL.md` is the byte-exact render of `templates/skills/grill-me/SKILL.md.tmpl` under `renderTemplate` using `.gsd/harness-manifest.yaml` `variables_used`, with zero unresolved `{{...}}` placeholders and LF line endings.
  2. `TestAllTemplateFrontmatterConformity`, `TestToolScopeWholeCorpusParity`, `TestVerifyWorkspaceOnRepository`, `TestAgentSkillReferencesDogfoodWorkspace`, and `TestSkillRefsAllCoreTemplateSkillsResolveInstalled` pass under `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/...`.
  3. `.\gsd.exe verify-workspace --workspace . --json` exits 0 with `status: "PASS"`, `blockers: []`, `strict_schema_blockers: []`, and `rendered: 89`, `skipped: 12`.

---

### Unit 2 (`221.002-T`): Integrate `grill-me` into `brainstorm`, `deliberate`, and `impl-plan` Skill Templates, Mirrors, and Manifest Checksums

* **Source Stash IDs**: `F59A6535`
* **Size / Complexity**: `M` / `low` (~1.25 hours)
* **Declared Surface**: `harness-surface:none` (skill templates, installed mirrors, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `221.001-T` (`blocks`)
* **File Budget**:
  * `templates/skills/brainstorm/SKILL.md.tmpl`
  * `.github/skills/brainstorm/SKILL.md`
  * `templates/skills/deliberate/SKILL.md.tmpl`
  * `.github/skills/deliberate/SKILL.md`
  * `templates/skills/impl-plan/SKILL.md.tmpl`
  * `.github/skills/impl-plan/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Execution Posture**: characterization-first / template-mirror parity
* **Detailed Changes**:
  1. **`templates/skills/brainstorm/SKILL.md.tmpl` & `.github/skills/brainstorm/SKILL.md`**:
     * In the introductory overview and `## When to Use`: clarify how `brainstorm` pairs with `grill-me` (`grill-me` conducts the Socratic design-tree frontier interview to expose hidden assumptions, separate repo facts from operator decisions, and crystallize intent + runnable objective acceptance checks; `brainstorm` structures that crystallized intent into stable requirement IDs `R1..Rn`, scope boundaries, and a durable product-spec artifact at `{{DOCS_PRODUCT_SPECS}}/{YYYY-MM-DD}-{slug}-requirements.md`).
     * In `### Phase 2: Elicit Requirements` (`#### Step 2.1`): state that when `Standard` or `Deep` scope has branching design decisions or hidden assumptions across Outcome, Boundaries, Constraints, or Context (and no `GRILL_ME_INTENT_CRYSTALLIZED` block was passed in), `brainstorm` applies `grill-me`'s **Design-Tree Frontier** discipline (researching repo facts first via **GROUND**, asking only settled-prerequisite frontier questions formatted with `❓ **Q#**` and `➡️ **Recommended**`, and converging on **Runnable Objective Acceptance Checks** `AC1..ACn` in Phase 3 `Success Criteria`).
     * Preserve existing `{{#TOOL_SCOPE backlog-md}}` block in `templates/skills/brainstorm/SKILL.md.tmpl` intact so `TestToolScopedTemplatesRenderForEveryBinding` continues to pass.
  2. **`templates/skills/deliberate/SKILL.md.tmpl` & `.github/skills/deliberate/SKILL.md`**:
     * In `## Deliberate` overview and `### Phase 1: Frame the Problem` (`#### Step 1.2: Understand the Request`): integrate `grill-me` handoff and frontier-question discipline — when a feature or architectural topic arrives with underspecified intent or unasked branching decisions (and no prior `GRILL_ME_INTENT_CRYSTALLIZED` block), run `grill-me` (or apply its **GROUND -> ELICIT -> CRYSTALLIZE** frontier rounds with `❓ **Q#**` + `➡️ **Recommended**` and Fact-vs-Decision separation) before generating options in Phase 3, and carry the settled design-tree decisions (`D1..Dn`), domain glossary, and runnable objective acceptance checks (`AC1..ACn`) into the Problem Frame and Decision sections of the deliberation artifact (respecting P-017 `DARK_MODE_ACTIVE` non-blocking `[ASSUMED]` fallback when unattended).
     * Preserve existing `{{#TOOL_SCOPE backlog-md}}` block in `templates/skills/deliberate/SKILL.md.tmpl` intact.
  3. **`templates/skills/impl-plan/SKILL.md.tmpl` & `.github/skills/impl-plan/SKILL.md`**:
     * In `## Inputs` and `### Phase 1: Understand the Source`: accept a `GRILL_ME_INTENT_CRYSTALLIZED` block (either embedded in the source deliberation / brainstorm requirements spec or from a `{{DOCS_PRODUCT_SPECS}}/{YYYY-MM-DD}-{slug}-intent.md` spec), extract its settled design-tree decisions (`D1..Dn`), domain glossary, and runnable objective acceptance checks (`AC1..ACn`), and map each `AC#` into `#### Requirements Trace` and the verification / failure-first (`saw_red` -> `green_after_red`) test expectations of `#### Implementation Units`. State that if critical design-tree branches remain unresolved when invoked interactively, `impl-plan` routes back to `grill-me` before decomposing units.
  4. **`.gsd/harness-manifest.yaml`**:
     * Refresh the LF-normalized SHA-256 checksums for `.github/skills/brainstorm/SKILL.md`, `.github/skills/deliberate/SKILL.md`, and `.github/skills/impl-plan/SKILL.md`.
* **Acceptance Criteria**:
  1. `templates/skills/{brainstorm,deliberate,impl-plan}/SKILL.md.tmpl` render byte-identically to `.github/skills/{brainstorm,deliberate,impl-plan}/SKILL.md` (with `{{#TOOL_SCOPE backlog-md}}` rendered via `RenderTemplateWithToolScopes` for `brainstorm` and `deliberate`).
  2. `go test -count=1 ./internal/verifyworkspace/...` and `.\gsd.exe verify-workspace --workspace . --json` pass with 0 blockers and 0 checksum drift.

---

### Unit 3 (`221.003-T`): Integrate `grill-me` into Stage Agent (`_stage.agent.md.tmpl` + Mirror), Foundation (`AGENTS.md.tmpl` + `AGENTS.md`), `install-harness/SKILL.md`, `CHANGELOG.md`, and Manifest Checksums

* **Source Stash IDs**: `F59A6535`
* **Size / Complexity**: `M` / `low` (~1.25 hours)
* **Declared Surface**: `harness-surface:none` (agent/foundation templates, installed mirrors, global installer skill, `CHANGELOG.md`, and `.gsd/harness-manifest.yaml` only)
* **Dependencies**: `221.002-T` (`blocks`)
* **File Budget**:
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `templates/foundation/AGENTS.md.tmpl`
  * `AGENTS.md`
  * `.github/skills/install-harness/SKILL.md`
  * `CHANGELOG.md`
  * `.gsd/harness-manifest.yaml`
* **Execution Posture**: characterization-first / template-mirror parity
* **Detailed Changes**:
  1. **`templates/agents/_stage.agent.md.tmpl` & `.github/agents/_stage.agent.md`**:
     * In `## Role`: add bullet `* invoke the grill-me skill at front-door intake when operator intent has hidden assumptions or branching design decisions that must be made explicit before brainstorm, deliberate, or impl-plan`.
     * In `## Skill Loading Strategy -> ### Named skills` (in `templates/agents/_stage.agent.md.tmpl`): add `grill-me` and `brainstorm` alongside `deliberate`, `spike`, `impl-plan`, `plan-harden`, `plan-review`, `harvest`.
     * In `### Step 2: Deliberation` (`templates/agents/_stage.agent.md.tmpl`) and `### Step 2: Route Work` (`.github/agents/_stage.agent.md`):
       * Add explicit front-door intent-engineering routing: when a feature, chore, or task group has underspecified operator intent, unstated scope boundaries, or branching design-tree trade-offs, invoke the `grill-me` skill (`skills/grill-me/SKILL.md`) before or at the start of `brainstorm` / `deliberate` to run the **GROUND -> ELICIT -> CRYSTALLIZE** design-tree frontier interview (`❓ **Q#**` + `➡️ **Recommended**`, Fact-vs-Decision separation) and converge on a `GRILL_ME_INTENT_CRYSTALLIZED` block with runnable objective acceptance checks. In `DARK_MODE_ACTIVE` (P-017) with an AFK operator, `grill-me` runs its non-blocking Phase 0 / GROUND / `[ASSUMED]` crystallization path without stalling on interactive prompts unless an un-inferrable architectural or security boundary forces `DARK_MODE_HALTED`.
       * Note: `CheckAgentSkillReferences` (`internal/verifyworkspace/skillrefs.go`) will automatically parse `invoke the grill-me skill` and `skills/grill-me/SKILL.md` in `.github/agents/_stage.agent.md` and verify that `.github/skills/grill-me/SKILL.md` resolves `INSTALLED`.
  2. **`templates/foundation/AGENTS.md.tmpl` & `AGENTS.md`**:
     * In `templates/foundation/AGENTS.md.tmpl` (`## Release Unit Pipeline`): update the Stage pipeline block to:
       ```text
       Idea/Research
         → Stage agent
            → grill-me skill (intent elicitation & design-tree frontier interview)
            → brainstorm skill or deliberate skill or spike skill
            → impl-plan skill → plan-harden skill (when needed) → plan-review skill → harvest skill
            → Step 5.5 scope guard for shipment assembly
       ```
     * In `AGENTS.md` (`## Available Skills` table): add row `| grill-me | Socratic design-tree frontier interview and intent engineering (GROUND -> ELICIT -> CRYSTALLIZE) with runnable objective acceptance checks |`.
  3. **`.github/skills/install-harness/SKILL.md`**:
     * In the `Map primitives to template groups` table (`| 4 - Orchestration |`): add `skills/grill-me` alongside `skills/deliberate`, `skills/brainstorm`, `skills/spike`, `skills/impl-plan`.
     * In `#### Step 2.5: Skill Layer` (`2. Universal skills`): add bullet `* grill-me/SKILL.md — Install when Primitive 4 is selected. Front-door Socratic design-tree frontier interview and intent-engineering skill (GROUND -> ELICIT -> CRYSTALLIZE) that makes operator intent and runnable objective acceptance checks explicit before brainstorm, deliberate, or impl-plan.`.
  4. **`CHANGELOG.md`**:
     * Under `## Unreleased -> ### Added`, add a concise entry for `228-S` / `221-F` (`F59A6535`): incorporating the first-class `grill-me` intent-engineering skill (`templates/skills/grill-me/SKILL.md.tmpl` and `.github/skills/grill-me/SKILL.md`) synthesized from `mattpocock-eng-skills`, `atv-phoenix`, and `atv-starterkit`, and wiring it across `_Stage`, `brainstorm`, `deliberate`, `impl-plan`, `AGENTS.md`, and `install-harness`.
  5. **`.gsd/harness-manifest.yaml`**:
     * Refresh the LF-normalized SHA-256 checksums for `.github/agents/_stage.agent.md`, `AGENTS.md`, and `.github/skills/install-harness/SKILL.md`.
* **Acceptance Criteria**:
  1. `CheckAgentSkillReferences` (`go test -count=1 ./internal/verifyworkspace -run "TestSkillRefs|TestAgentSkillReferences"`) confirms `.github/agents/_stage.agent.md`'s reference to `grill-me` resolves `INSTALLED` with 0 failures.
  2. `.\gsd.exe verify-workspace --workspace . --json` exits 0 with `status: "PASS"`, `blockers: []`, `warnings: []`, and 0 checksum drift across all 101 manifest-tracked artifacts.

---

### Unit 4 (`221.004-T`): Document `grill-me` in `docs/primitives.md` and `docs/credits.md`

* **Source Stash IDs**: `F59A6535`
* **Size / Complexity**: `S` / `low` (~0.5 hours)
* **Declared Surface**: `harness-surface:none` (**P-002 docs-route candidate**: file budget touches only prose `.md` files under `docs/` and zero deny-list paths)
* **Dependencies**: `221.003-T` (`blocks`)
* **File Budget**:
  * `docs/primitives.md`
  * `docs/credits.md`
* **Execution Posture**: documentation verification (`markdownlint-cli2` + `backlogit_docs_lint`)
* **Detailed Changes**:
  1. **`docs/primitives.md`**:
     * Under `## Primitive 4: Orchestration, Delegation, and Lifecycle Handoffs -> ### The Solution`, add **`Grill-Me Skill`** at the front of the pipeline list (renumbering items `1..11` cleanly):
       `1. **Grill-Me Skill**: Front-door Socratic intent-engineering and design-tree frontier interview — separate repository facts (which the agent researches itself via GROUND) from operator trade-off decisions (ELICIT in frontier rounds using recommendation-first ❓ Q# / ➡️ Recommended questions), and converge on crystallized intent with runnable objective acceptance checks (CRYSTALLIZE) before brainstorm, deliberate, or impl-plan (with a non-blocking P-017 dark-mode fallback when unattended).`
  2. **`docs/credits.md`**:
     * Under `## Frameworks and Projects`:
       * In `### atv-starterkit`, add a table row crediting `pkg/scaffold/templates/skills/brainstorming/SKILL.md` (Phase 0 requirement-clarity assessment and dark-mode non-blocking intake) as an input to `grill-me/SKILL.md.tmpl` and `brainstorm/SKILL.md.tmpl`.
       * Add `### mattpocock-eng-skills` (`https://github.com/mattpocock/skills`) crediting `grill-me`, `grilling`, and `grill-with-docs` for the Design-Tree Frontier Interview model, recommendation-first `❓ Q#` / `➡️ Recommended` question format, strict Fact-vs-Decision separation (*"Finding facts is your job, never the user's"*), and domain glossary capture in `templates/skills/grill-me/SKILL.md.tmpl`.
       * Add `### atv-phoenix` (`https://github.com/All-The-Vibes/ATV-Phoenix`) crediting `phoenix-think` and `phoenix-intent` for the three-movement `ELICIT -> GROUND -> CRYSTALLIZE` Socratic intent lifecycle across Outcome, Boundaries, Constraints, and Context, and for converging on runnable objective acceptance checks (`saw_red` -> `green_after_red`) in `templates/skills/grill-me/SKILL.md.tmpl`.
* **Acceptance Criteria**:
  1. `npx markdownlint-cli2 "docs/primitives.md" "docs/credits.md"` passes with 0 errors (`MD001`, `MD025`, `MD041`, P-008).
  2. `backlogit_docs_lint` on `docs/primitives.md` and `docs/credits.md` reports `valid: true` (`violation_count: 0`).
  3. `go test -count=1 ./...` and `.\gsd.exe verify-workspace --workspace . --json` pass with 0 errors.

## Dependency Graph

* **Within Shipment `228-S` (`221-F`)**:
  `221.001-T` (Unit 1: `grill-me` skill + manifest + `verifyworkspace` count tests)
    `-> 221.002-T` (Unit 2: `brainstorm`, `deliberate`, `impl-plan` integration + manifest checksums)
    `-> 221.003-T` (Unit 3: `_stage.agent.md`, `AGENTS.md`, `install-harness`, `CHANGELOG.md` + manifest checksums)
    `-> 221.004-T` (Unit 4: `docs/primitives.md` & `docs/credits.md` docs-route candidate)
* **Cross-Shipment DAG Sequencing**:
  * `225-S` (`dag-root`) -> `226-S` (`blocks` on `225-S`) -> `227-S` (`blocks` on `226-S`) -> **`228-S` (`blocks` on `227-S`)**.
  * Why `228-S` blocks on `227-S`: Unit 3 (`221.003-T`) touches `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, and `.gsd/harness-manifest.yaml`, which are also modified by `227-S` Unit 5 (`220.005-T`). Sequencing `228-S` after `227-S` guarantees zero merge conflicts on `_stage.agent.md(.tmpl)` and `.gsd/harness-manifest.yaml`.

## Decisions and Rationale

1. **Synthesize All Three Submodules (`mattpocock-eng-skills`, `atv-phoenix`, `atv-starterkit`) into One Cohesive `grill-me` Skill**:
   * Rather than picking only one submodule's framing, combining `mattpocock`'s **Design-Tree Frontier + Fact-vs-Decision Separation + `❓ Q#`/`➡️ Recommended` format** with `atv-phoenix`'s **`GROUND -> ELICIT -> CRYSTALLIZE` + Runnable Objective Acceptance Checks (`saw_red` -> `green_after_red`)** and `atv-starterkit`'s **Phase 0 Clarity + P-017 Dark-Mode AFK Fallback** produces an intent-engineering skill that works both interactively and in dark factory mode.
2. **Atomic Registration in Unit 1 (`221.001-T`)**:
   * Because `CoreTemplateSkillNames` dynamically scans `templates/skills/*/SKILL.md.tmpl` and `verify_test.go` / `skillrefs_test.go` assert exact skill and manifest artifact counts (`29 -> 30`, `33 -> 34`, `88 -> 89`, `100 -> 101`), Unit 1 bundles skill creation, mirror rendering, `.gsd/harness-manifest.yaml` registration, and test count updates into one atomic commit so `go test ./...` never breaks between tasks.
3. **Keep `08D71FD5` (`030-DL`) Separate and Active**:
   * `08D71FD5` is a multi-model dialectical challenger agent governed by `030-DL` Decision D5's durability trigger gate, whereas `grill-me` (`F59A6535`) is an operator-facing Socratic intent-engineering leaf skill. Keeping `08D71FD5` active preserves `030-DL` D5.

## Risks and Caveats

* **Risk 1 (Cross-shipment `.gsd/harness-manifest.yaml` and `_stage.agent.md` merge ordering)**: `225-S`, `226-S`, and `227-S` also refresh checksums in `.gsd/harness-manifest.yaml`, and `227-S` edits `_stage.agent.md(.tmpl)`.
  * *Mitigation*: Wire `228-S` with an explicit `blocks` dependency on `227-S` (and do NOT apply `dag-root` to `228-S`), and during Ship execution of `228-S` recompute all modified manifest checksums from the live LF-normalized git blobs after `227-S` is merged.
* **Risk 2 (`toolscope_test.go` H3 failure if `{{#TOOL_SCOPE` appears in `grill-me/SKILL.md.tmpl`)**:
  * *Mitigation*: `templates/skills/grill-me/SKILL.md.tmpl` uses zero `{{#TOOL_SCOPE` or `{{/TOOL_SCOPE` tokens (even inside examples), keeping `expectedToolScopedTemplates` in `internal/verifyworkspace/toolscope_test.go` unchanged.

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — adds a new core template skill (`templates/skills/grill-me/SKILL.md.tmpl` + `.github/skills/grill-me/SKILL.md`) to the `gsd` harness contract and updates `.gsd/harness-manifest.yaml` and `internal/verifyworkspace/` skill/artifact count assertions.
* **security, auth, permission, or compliance-sensitive behavior**: **absent** — `grill-me` is a read-and-interview markdown skill with no privilege elevation or external network execution.
* **migration, backfill, destructive data/config action, or irreversible step**: **absent** — additive core skill and template/mirror integration.
* **external integration, operator checkpoint, or external dependency**: **present** — defines operator interactive frontier interview rounds and P-017 `DARK_MODE_ACTIVE` AFK fallback behavior.
* **high runtime, rollout, or rollback risk**: **present** — modifies multiple core skill templates (`brainstorm`, `deliberate`, `impl-plan`), `_stage.agent.md(.tmpl)`, `AGENTS.md(.tmpl)`, `.github/skills/install-harness/SKILL.md`, and `.gsd/harness-manifest.yaml`.

Requires plan hardening: yes

## Plan Hardening (`P-006`)

### 1. Pre-Mortem Failure Modes & Embedded Safeguards

* **FM-1 (`TestVerifyWorkspaceOnRepository` / `TestSkillRefsAllCoreTemplateSkillsResolveInstalled` fails after adding `templates/skills/grill-me/SKILL.md.tmpl`)**:
  * *Cause*: `CoreTemplateSkillNames` scans `templates/skills/` on disk; adding a 30th skill without simultaneously installing `.github/skills/grill-me/SKILL.md`, registering it in `.gsd/harness-manifest.yaml`, and updating `29 -> 30`, `33 -> 34`, `88 -> 89`, `100 -> 101` in `verify_test.go` and `skillrefs_test.go` breaks `go test ./internal/verifyworkspace/...`.
  * *Safeguard (embedded in Unit 1)*: Unit 1 (`221.001-T`) atomically owns `templates/skills/grill-me/SKILL.md.tmpl`, `.github/skills/grill-me/SKILL.md`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify_test.go`, and `internal/verifyworkspace/skillrefs_test.go`.
* **FM-2 (`TestAllTemplateFrontmatterConformity` fails on `grill-me/SKILL.md.tmpl`)**:
  * *Cause*: Including `model_family`, `max_subagent_tier`, `subagent_depth`, or `context_tier` in a skill's YAML frontmatter triggers `FM_FORBIDDEN_KEY` under `frontmatter.CheckSkill` (`037-DL`).
  * *Safeguard (embedded in Unit 1)*: `templates/skills/grill-me/SKILL.md.tmpl` frontmatter carries only `name: grill-me` and `description: "..."`; model routing (`Tier 3 (Frontier)`) is documented in the `## Model Routing` prose section at the bottom of the file, matching `brainstorm`, `deliberate`, and `impl-plan`.
* **FM-3 (`CheckAgentSkillReferences` fails when `_stage.agent.md` references `grill-me`)**:
  * *Cause*: If `_stage.agent.md` references `invoke the grill-me skill` before `.github/skills/grill-me/SKILL.md` is installed on disk, `CheckAgentSkillReferences` reports `KNOWN_TEMPLATE` instead of `INSTALLED`, failing `TestAgentSkillReferencesDogfoodWorkspace`.
  * *Safeguard (embedded in Dependency Graph)*: Unit 1 (`221.001-T`) installs `.github/skills/grill-me/SKILL.md` first; Unit 3 (`221.003-T`) depends on Unit 2 -> Unit 1 and adds the `invoke the grill-me skill` reference to `_stage.agent.md(.tmpl)` only after `.github/skills/grill-me/SKILL.md` is installed.
* **FM-4 (CRLF vs. LF checksum drift on Windows in `.gsd/harness-manifest.yaml`)**:
  * *Cause*: Writing `.github/skills/grill-me/SKILL.md` or updated mirrors with CRLF line endings produces a SHA-256 mismatch against LF-normalized git blobs.
  * *Safeguard (embedded in Units 1–3)*: `.gitattributes` pins `.github/skills/**/SKILL.md text eol=lf`, `.github/** text eol=lf`, `templates/** text eol=lf`, and `AGENTS.md text eol=lf`. All templates and mirrors MUST be written with LF (`\n`) line endings and their checksums computed over the exact LF bytes (`sha256Bytes` / `git hash-object` or `verify-workspace`).
* **FM-5 (`grill-me` blocks unattended `DARK_MODE_ACTIVE` runs under P-017)**:
  * *Cause*: An unconditional interactive interview loop would stall when the operator is AFK in dark factory mode.
  * *Safeguard (embedded in Unit 1 & Unit 2/3)*: Phase 0 of `grill-me` explicitly checks for `dark_factory: true` / `DARK_MODE_ACTIVE` and executes the non-blocking **GROUND -> `[ASSUMED]` Design-Tree Resolution -> CRYSTALLIZE** path, halting with `DARK_MODE_HALTED` only on un-inferrable architectural or security boundaries.

### 2. Strict-Safety Action Classification (`strict-safety.instructions.md`)

| Action ID | `ProposedAction` | Target Surface | `ActionRisk` | Approval Path & Rollback | `ActionResult` (Stage) |
|---|---|---|---|---|---|
| **SA-1** | Create `templates/skills/grill-me/SKILL.md.tmpl` + `.github/skills/grill-me/SKILL.md`, register in `.gsd/harness-manifest.yaml`, and update `verify_test.go` / `skillrefs_test.go` counts (`29->30`, `88->89`, `100->101`) | `templates/skills/grill-me/`, `.github/skills/grill-me/`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/` | `low` (additive core skill + test count updates) | Pre-authorized by operator Batch 4 directive; rollback via `git revert` of Unit 1 commit | `planned` |
| **SA-2** | Integrate `grill-me` into `brainstorm`, `deliberate`, `impl-plan`, `_stage.agent.md`, `AGENTS.md`, `install-harness`, and `docs/{primitives,credits}.md` | `templates/`, `.github/`, `AGENTS.md`, `docs/` | `low` (additive workflow integration, byte-exact mirror parity verified by `gsd verify-workspace`) | Pre-authorized by operator Batch 4 directive; rollback via `git revert` of Unit 2–4 commits | `planned` |

## Runtime Verification and Closure

* **Changed Runtime / Verifier Surfaces**:
  * Template & installed skill corpus (`templates/skills/grill-me/SKILL.md.tmpl`, `.github/skills/grill-me/SKILL.md`, `brainstorm`, `deliberate`, `impl-plan`, `_stage.agent.md`, `AGENTS.md`, `install-harness/SKILL.md`, `.gsd/harness-manifest.yaml`).
* **Runtime Verification Commands**:
  * `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` (`status: "PASS"`, `rendered: 89`, `skipped: 12`, `blockers: []`, `strict_schema_blockers: []`, `unresolved: []`, `warnings: []`).
  * `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/...`
  * `npx markdownlint-cli2 "templates/skills/grill-me/SKILL.md.tmpl" ".github/skills/grill-me/SKILL.md" "docs/primitives.md" "docs/credits.md" "CHANGELOG.md"`
* **Operational Closure Expectations**:
  * Post-merge closure artifact at `docs/closure/228-S-221-F-post-merge-closure.md` verifying all 4 tasks (`221.001-T`..`221.004-T`) are archived, `F59A6535` is archived, `08D71FD5` remains active per `030-DL` D5, and `gsd verify-workspace` reports `PASS`.
