---
title: "Deliberation: Incorporate First-Class grill-me Intent-Engineering Skill into the gsd Harness"
description: "Stage deliberation for stash entry F59A6535 (and boundary evaluation against 08D71FD5 / 030-DL) into Feature 221-F / Shipment 228-S"
doc_type: deliberation
date: 2026-10-30
status: decided
agent: stage
stash_entries:
  - "F59A6535"
requires_plan_hardening: "yes"
---

# Deliberation: Incorporate First-Class `grill-me` Intent-Engineering Skill into the `gsd` Harness (`228-S` / `221-F`)

## 1. Problem Frame

Operator directive (Batch 4 of 4) and stash entry `F59A6535` (`medium` / `feature`, promoted to `high` for `228-S`) identify a foundational gap at the front door of feature development in `gsd`:

* **Stash `F59A6535`**: *"Emphasize the grill-me skill (from one of the references submodules, e.g. mattpocock-eng-skills) as a key ingredient of feature development in the harness: intent engineering requires the engineer's intent to be made explicit, and without that interrogatory process the agent cannot suss out the necessary details and nuances of the desired outcome. Likely touches Stage front-door intake (brainstorm/deliberate/impl-plan), skill templates, and docs. Requires deliberation on where grill-me sits in the pipeline and how it is adapted env-agnostically."*
* **Operator Directive**: *"Finally, we need to ensure that the 'grill me' skill is incorporated into this harness from either the ATV Starter Kit or Phoenix submodules, whichever one it lives in."*

While `gsd` currently provides `brainstorm` (to structure requirements `R1..Rn` and scope boundaries into `{{DOCS_PRODUCT_SPECS}}/`) and `deliberate` (to compare 2–4 architectural options and record rationale into `{{DOCS_DECISIONS}}/`), neither skill provides a dedicated **interrogatory intent-engineering protocol** that:

1. Models operator intent and design decisions as a **dependency-ordered design tree** and interviews the operator in **frontier rounds** (only decisions whose prerequisites are settled and can be answered *now* without guessing).
2. Enforces strict **Fact vs. Decision Separation** (*"Finding facts is your job, never the user's"* — the agent researches codebase, configuration, and architectural facts itself before and between interview rounds, asking the operator only for genuine intent and trade-off decisions).
3. Uses a low-friction **recommendation-first question format** (`❓ **Q1** - **<title>**: <body>` followed by `➡️ **Recommended**: <answer worded so "yes" accepts it>`).
4. Follows the three-movement **ELICIT -> GROUND -> CRYSTALLIZE** loop (`atv-phoenix` `phoenix-think` / `phoenix-intent`) so the interview converges not on vague prose, but on a **crystallized intent statement**, a **shared domain glossary**, and **runnable objective acceptance checks** (failure-first `saw_red` -> `green_after_red` checkable criteria) before planning or coding begins.
5. Respects **Phase 0 Clarity Assessment** and **`DARK_MODE_ACTIVE` (P-017) Non-Blocking AFK Fallback** (`atv-starterkit` `brainstorming`): when requirements are already fully specified or the pipeline runs unattended in authorized dark mode, the skill grounds facts from the repository, records explicit `[ASSUMED]` decisions with rationale, and only halts (`DARK_MODE_HALTED`) if an un-inferrable architectural or security boundary cannot be safely assumed.

## 2. Submodule Provenance and Boundary Evaluation (`F59A6535` vs. `08D71FD5`)

### 2.1 Pre-Verified Submodule Provenance

Inspection of the pinned `.gitmodules` repositories establishes the exact three-source lineage to synthesize into `gsd`'s environment-agnostic `grill-me` skill:

| Submodule & Pinned Commit | Source Skill Path(s) | Core Mechanics Contributed to `gsd` `grill-me` |
|---|---|---|
| **`references/mattpocock-eng-skills`** (`https://github.com/mattpocock/skills` @ `49dd158d1076134a641b33efb035946536778336`) | `skills/productivity/grill-me/SKILL.md`, `skills/productivity/grilling/SKILL.md`, `skills/engineering/grill-with-docs/SKILL.md` | **Design-Tree Frontier Interview**: maps decisions as a branching tree; interviews in rounds over the current **frontier** (1–4 questions whose prerequisites are settled); formats questions with `❓ **Q1** - **<title>**: <body>` and `➡️ **Recommended**: <recommendation worded so "yes" accepts>`; enforces **Fact vs. Decision Separation** (*"Finding facts is your job, never the user's"*); captures durable decision tables and domain glossary terms (`grill-with-docs`). |
| **`references/atv-phoenix`** (`https://github.com/All-The-Vibes/ATV-Phoenix` @ `4402d2bf9e1214547b521ccdbc9c8aeb1a6cd12b`) | `skills/phoenix-think/SKILL.md`, `skills/phoenix-intent/SKILL.md` | **Three Movements (`ELICIT -> GROUND -> CRYSTALLIZE`) + Runnable Objective Acceptance Checks**: Socratic deep interview across four dimensions (**Outcome**, **Boundaries**, **Constraints**, **Context**); evidence-backed codebase grounding between rounds; convergence on crystal-clear intent paired with concrete verifiable sub-goals and failure-first (`saw_red` -> `green_after_red`) runnable objective acceptance checks. |
| **`references/atv-starterkit`** (`https://github.com/All-The-Vibes/ATV-StarterKit` @ `ad996736b879be87c7755df5c5017d5336203bbc`) | `pkg/scaffold/templates/skills/brainstorming/SKILL.md` | **Phase 0 Requirement-Clarity & Operating-Mode Assessment**: evaluates up front whether intent is already explicit (skipping redundant interrogation) and provides a deterministic non-blocking fallback when `DARK_MODE_ACTIVE` (P-017) is running with an AFK operator. |

### 2.2 Boundary Evaluation: `F59A6535` vs. `08D71FD5` (`030-DL`)

We evaluated stash entry `08D71FD5` (`medium` / `feature`, linked to `030-DL`) for potential overlap with `F59A6535`:

* **`F59A6535` (`grill-me`)**: A **leaf-executor skill** (`templates/skills/grill-me/SKILL.md.tmpl` / `.github/skills/grill-me/SKILL.md`) that conducts a Socratic design-tree frontier interview **between the agent and the human operator** (with an explicit P-017 dark-mode AFK fallback) to make operator intent, design decisions, and runnable acceptance checks explicit before `brainstorm`, `deliberate`, or `impl-plan`.
* **`08D71FD5` (`030-DL`)**: A capture-only intake proposing a **multi-model adversarial dialectic agent** (where independent AI models challenge each other's positions and framing using model diversity). In `030-DL` Decision D5 (`2026-08-31`), `08D71FD5` was explicitly designated to **remain active in the stash as the durability counter** until a multi-model dialectical re-improvisation trigger fires.
* **Disposition**: `F59A6535` and `08D71FD5` are orthogonal along the human-intent vs. inter-model-dialectic axis. `F59A6535` is harvested into Feature `221-F` / Shipment `228-S` and archived at Step 5.6; `08D71FD5` remains active and untouched in `.backlogit/stash.jsonl` per `030-DL` Decision D5.
* **Unconditional Duplicate Scan & Late-Identifier Check (P-021 C5/C6)**: Full scan of `.backlogit/stash.jsonl` confirmed zero duplicate stash entries for `F59A6535` (`CLEAN DUPLICATE SCAN`; `F59A6535` is a native feature intake with no `N/A` deferred-expansion source-ref gaps).

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-10-25-capability-pack-attribution-source.md` & `044-DL` (`219-S` / `212-F`)**:
   * All template skills in `templates/skills/<name>/SKILL.md.tmpl` are part of the standard core harness install set (`Primitive 4`), rendered into `.github/skills/<name>/SKILL.md`, and registered in `.gsd/harness-manifest.yaml`.
   * `CoreTemplateSkillNames` in `internal/verifyworkspace/skillrefs.go` dynamically enumerates `templates/skills/*/SKILL.md.tmpl`. Adding `templates/skills/grill-me/SKILL.md.tmpl` increments the expected template skill count in `internal/verifyworkspace/verify_test.go` and `internal/verifyworkspace/skillrefs_test.go` from `29` to `30` (and total skills `33` to `34`, rendered manifest artifacts `88` to `89`, total manifest artifacts `100` to `101`).
   * Because `internal/verifyworkspace/verify_test.go` asserts that every skill returned by `CoreTemplateSkillNames` is present in `.github/skills/` and registered in `.gsd/harness-manifest.yaml`, creating `templates/skills/grill-me/SKILL.md.tmpl`, rendering `.github/skills/grill-me/SKILL.md`, registering it in `.gsd/harness-manifest.yaml`, and updating `verify_test.go` + `skillrefs_test.go` MUST happen in the same atomic task (`221.001-T`).
2. **`docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md`**:
   * `internal/verifyworkspace/toolscope_test.go` enforces an exact allowlist (`expectedToolScopedTemplates`) of templates containing `{{#TOOL_SCOPE ...}}` markers. `templates/skills/grill-me/SKILL.md.tmpl` delegates queue item creation to `brainstorm` or `deliberate` (or uses generic prose) and MUST NOT contain `{{#TOOL_SCOPE` or `{{/TOOL_SCOPE` strings (even in examples).
3. **`internal/frontmatter/frontmatter.go` (`037-DL` / `193-F` Skill Frontmatter Contract & P-008 Markdownlint)**:
   * Skill frontmatter MUST contain `name: grill-me` and `description: "<non-empty string>"`, and MUST NOT contain any model-routing or tier keys (`model`, `max_subagent_tier`, `subagent_depth`, `model_family`, `model_provider`, `reasoning_effort`, `context_tier`).
   * The first heading after YAML frontmatter MUST be `# Grill Me` (H1) to satisfy `MD041`, `MD025`, and `MD001` (P-008).

## 4. Options Evaluated

### Option A: First-Class `grill-me` Core Skill + Front-Door Integration Across `_Stage`, `brainstorm`, `deliberate`, and `impl-plan` (Recommended)

* **Description**:
  1. Create `templates/skills/grill-me/SKILL.md.tmpl` and its rendered dogfood mirror `.github/skills/grill-me/SKILL.md` as a first-class Primitive 4 core skill synthesizing the `mattpocock-eng-skills` Design-Tree Frontier Interview (`❓ **Q#**` + `➡️ **Recommended**`, Fact-vs-Decision separation, glossary capture), `atv-phoenix` `phoenix-think` / `phoenix-intent` (`ELICIT -> GROUND -> CRYSTALLIZE` + runnable objective acceptance checks with `saw_red` -> `green_after_red`), and `atv-starterkit` `brainstorming` Phase 0 Clarity Assessment + P-017 `DARK_MODE_ACTIVE` non-blocking fallback.
  2. Integrate `grill-me` into `templates/skills/{brainstorm,deliberate,impl-plan}/SKILL.md.tmpl` (+ `.github/skills/` mirrors) so `grill-me` can either precede `brainstorm`/`deliberate` as the front-door intent-engineering interview (`grill-me -> brainstorm / deliberate -> impl-plan`) or be invoked inline during Phase 1 of `brainstorm`/`deliberate` when operator intent has unresolved design-tree branches, handing off a `GRILL_ME_INTENT_CRYSTALLIZED` block with runnable objective acceptance checks into `impl-plan`.
  3. Integrate `grill-me` into `templates/agents/_stage.agent.md.tmpl` (+ `.github/agents/_stage.agent.md`), `templates/foundation/AGENTS.md.tmpl` (+ `AGENTS.md`), `.github/skills/install-harness/SKILL.md`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/{verify_test,skillrefs_test}.go`, and documentation (`docs/primitives.md`, `docs/credits.md`, `CHANGELOG.md`).
* **Pros**:
  * Makes `grill-me` directly invocable by operators (`/grill-me` or `"grill me on this feature"`) AND seamlessly callable by Stage, `brainstorm`, and `deliberate`.
  * Preserves single-responsibility modularity: `grill-me` owns **interrogatory intent elicitation & design-tree frontier convergence**, `brainstorm` owns **structured product requirements specs (`R1..Rn`)**, `deliberate` owns **architectural option comparison (`0XX-DL`)**, and `impl-plan` owns **technical unit decomposition**.
  * Zero schema changes (`INV-CP-2` preserved) and 100% compliant with `037-DL` leaf-executor skill semantics.
* **Cons**:
  * Requires updating `internal/verifyworkspace/verify_test.go` and `internal/verifyworkspace/skillrefs_test.go` skill/artifact counts (`29 -> 30`, `33 -> 34`, `88 -> 89`, `100 -> 101`) atomically with skill creation.

### Option B: Inline `grill-me` Mechanics Only Inside `brainstorm/SKILL.md.tmpl` (No Standalone `grill-me` Skill)

* **Description**: Do not create `templates/skills/grill-me/SKILL.md.tmpl`; instead add design-tree frontier questions only inside `brainstorm/SKILL.md.tmpl`.
* **Pros**: Fewer files to register in `.gsd/harness-manifest.yaml`.
* **Cons**: Violates the operator directive and stash `F59A6535` (*"ensure that the 'grill me' skill is incorporated into this harness"*); leaves operators unable to invoke `grill-me` directly; and misses feature/chore flows that route directly through `deliberate` or `impl-plan` without `brainstorm`.

### Option C: Implement `grill-me` as a Subagent-Dispatching Agent (`grill-me.agent.md.tmpl`)

* **Description**: Create `grill-me` as a standalone agent in `.github/agents/` rather than a skill in `.github/skills/`.
* **Pros**: Appears in the top-level agent dropdown.
* **Cons**: Violates `gsd`'s two-agent (`_Stage` / `_Ship` + `_Orchestrator`) consolidation architecture (see `AGENTS.md` Deprecated Agents table) and confuses human-facing Socratic interviewing (`F59A6535`, a leaf skill) with multi-model adversarial dialectic (`08D71FD5` / `030-DL`).

## 5. Trade-Off Comparison

| Criterion | Option A: First-Class `grill-me` Skill + Pipeline Integration | Option B: Inline in `brainstorm` Only | Option C: Standalone Agent |
|---|---|---|---|
| Honors operator directive & `F59A6535` | **Yes** (first-class `grill-me` skill + Stage front-door integration) | No (no `grill-me` skill) | Partial (wrong primitive type) |
| Architectural alignment (`037-DL`, `044-DL`) | **High** (leaf skill under Primitive 4, core harness install set) | Medium (bloats `brainstorm`) | Low (violates two-agent model) |
| Synthesizes `mattpocock` + `atv-phoenix` + `atv-starterkit` | **Full** (Design Tree + `ELICIT/GROUND/CRYSTALLIZE` + P-017 AFK gate) | Partial | Full |
| Blast radius & complexity | **Low-Medium** (4 focused tasks, zero production `.go` changes) | Low | High |

## 6. Decision and Chosen Architecture

**Decision**: Adopt **Option A**.

### 6.1 Pipeline Placement & Handoff Topology

```text
Operator Idea / Stash Entry
  │
  ▼
[grill-me]  ── Phase 0 Clarity & P-017 Dark-Mode Gate
  │             ├─ Movement 1: GROUND (agent researches codebase/docs facts first)
  │             ├─ Movement 2: ELICIT (Design-Tree Frontier rounds: ❓ Q# + ➡️ Recommended)
  │             └─ Movement 3: CRYSTALLIZE (Intent + Decisions + Glossary + Runnable Checks)
  │                emits: GRILL_ME_INTENT_CRYSTALLIZED
  ├──► [brainstorm]  (when shaping a product requirements spec R1..Rn in docs/product-specs/)
  ├──► [deliberate]  (when evaluating 2–4 architectural/design trade-off options in docs/decisions/)
  └──► [impl-plan]   (when intent & architecture are settled and ready for unit decomposition in docs/plans/)
```

### 6.2 Core Invariants of `grill-me`

1. **Phase 0 Clarity & Dark-Mode Gate (`atv-starterkit` + `P-017`)**:
   * Before asking any question, assess whether the four intent dimensions (**Outcome**, **Boundaries**, **Constraints**, **Context**) and runnable acceptance checks are already explicit.
   * When `DARK_MODE_ACTIVE` is active and the operator is AFK: never stall waiting for interactive replies on inferrable questions. Execute **Movement 1 (GROUND)** to resolve facts from the repository, convert remaining open design-tree nodes into explicit `[ASSUMED]` decisions with codebase-grounded rationale, and emit `GRILL_ME_INTENT_CRYSTALLIZED` (`mode: dark_factory_assumed`). Halt with `DARK_MODE_HALTED` only if an un-inferrable architectural or security boundary cannot be safely assumed.
2. **Fact vs. Decision Separation (`mattpocock-eng-skills` `grilling` + `atv-phoenix` `GROUND`)**:
   * *"Finding facts is your job, never the user's."* If a question can be answered by reading the repository, running Engram (`unified_search`, `list_symbols`, `impact_analysis`), querying KBDB (`search_local_docs`, `research_topic`), or scanning `{{DOCS_COMPOUND}}/`, the agent MUST research it before or between interview rounds rather than asking the operator.
3. **Design-Tree Frontier Rounds (`mattpocock-eng-skills` `grill-me` / `grilling`)**:
   * Maintain an explicit mental or scratchpad **Design Tree** where root decisions unlock dependent child branches.
   * Ask only the **current frontier** (1–4 questions whose prerequisites are settled). Never dump a flat questionnaire of downstream questions whose premise depends on an unanswered parent choice.
   * Format every frontier question with:
     * `❓ **Q<N>** - **<Short Decision Title>**: <Concise question exposing the trade-off or hidden assumption>`
     * `➡️ **Recommended**: <Concrete recommendation grounded in repo evidence, phrased so "yes" / "accept" confirms it>`
4. **Crystallized Intent & Runnable Objective Acceptance Checks (`atv-phoenix` `phoenix-think` / `phoenix-intent` + `mattpocock` `grill-with-docs`)**:
   * Terminate the interview once the design-tree frontier is empty and the operator confirms shared understanding (or at the `max_rounds: 4` circuit-breaker bound).
   * Produce a structured **Crystallized Intent Block** (embedded into the downstream requirements/deliberation/plan artifact or written as a standalone spec under `{{DOCS_PRODUCT_SPECS}}/{YYYY-MM-DD}-{slug}-intent.md` when `handoff: spec`):
     * **Intent Statement** (**Outcome**, **Boundaries** In/Out of Scope, **Constraints**, **Context**)
     * **Settled Design-Tree Decisions (`D1..Dn`)**
     * **Domain Glossary** (`grill-with-docs` shared vocabulary definitions)
     * **Runnable Objective Acceptance Checks (`AC1..ACn`)** specifying the observable verification command/condition and failure-first (`saw_red` -> `green_after_red`) expectation
     * **Assumptions & Deferred Questions**
   * Emit `GRILL_ME_INTENT_CRYSTALLIZED` in the session output.

### 6.3 Decomposition into Feature `221-F` / Shipment `228-S`

1. **`221.001-T` (Unit 1, `size: M`, `complexity: medium`, `harness-surface:none`)**: Author `templates/skills/grill-me/SKILL.md.tmpl` and rendered mirror `.github/skills/grill-me/SKILL.md`, register `.github/skills/grill-me/SKILL.md` in `.gsd/harness-manifest.yaml`, and update `internal/verifyworkspace/verify_test.go` and `internal/verifyworkspace/skillrefs_test.go` (`29 -> 30` template skills, `33 -> 34` total skills, `88 -> 89` rendered, `100 -> 101` manifest artifacts).
2. **`221.002-T` (Unit 2, `size: M`, `complexity: low`, `harness-surface:none`, depends on `221.001-T`)**: Integrate `grill-me` into `templates/skills/{brainstorm,deliberate,impl-plan}/SKILL.md.tmpl` and `.github/skills/{brainstorm,deliberate,impl-plan}/SKILL.md`, and refresh their LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`.
3. **`221.003-T` (Unit 3, `size: M`, `complexity: low`, `harness-surface:none`, depends on `221.002-T`)**: Integrate `grill-me` into `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md`, `templates/foundation/AGENTS.md.tmpl` + `AGENTS.md`, `.github/skills/install-harness/SKILL.md`, and `CHANGELOG.md`, and refresh their LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`.
4. **`221.004-T` (Unit 4, `size: S`, `complexity: low`, `harness-surface:none` docs-route candidate, depends on `221.003-T`)**: Document `grill-me` under Primitive 4 in `docs/primitives.md` and credit `mattpocock-eng-skills` (`grill-me`/`grilling`/`grill-with-docs`) and `atv-phoenix` (`phoenix-think`/`phoenix-intent`) alongside `atv-starterkit` (`brainstorming`) in `docs/credits.md`.
