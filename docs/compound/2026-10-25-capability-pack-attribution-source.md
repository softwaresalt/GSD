---
problem_type: agent-workflow
category: harness-verification
root_cause: missing-machine-readable-skill-pack-attribution
tags: [ship-5, capability-packs, verify-harness, cross-reference, decision-p, h10, halt]
task: 155.005-T
feature: 155-F
date: 2026-10-25
source: docs/compound/2026-10-25-capability-pack-attribution-source.md
doc_type: learning
title: "155.005-T: Capability-pack attribution source for agent-to-skill resolution — HALT"
---

# 155.005-T: Capability-Pack Attribution Source — HALT

## Verdict: HALT (no declared machine-readable skill-to-pack source exists)

No declared, machine-readable source in this workspace attributes any skill to a
capability pack. Per the gated outcome (0F6B2B3B), creating one is a new product
capability and out of scope. This task records the finding and does not invent a
source or fall back to a hardcoded list (Decision P2). **155.002-T must be returned
to the operator for re-scoping.** No production files were edited.

## What Was Examined

| Candidate source | Result |
|---|---|
| `templates/packs/capability-pack-registry.yaml` (schema `schemas/capability-pack-registry.schema.json`) | Machine-readable and enumerable, but it lists 8 packs (`agent-engram`, `backlogit`, `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`, `graphtor-docs`). Each pack carries `overlay_instruction`, `eligibility_signals`, `mcp_requirements`, and `default_in_preset`. No field names a skill. |
| `.gsd/workspace-profile.yaml` `capability_packs` | Lists selected packs only (`backlogit`, `agent-engram`, `graphtor-docs`) with reasons and signals. No skills. |
| `.gsd/config.yaml` and `.gsd/harness-manifest.yaml` (`capability_packs`, `capability_pack_overlays`) | Selected packs, overlay targets, and verification checks. No skill-to-pack mapping. |
| `.github/instructions/capability-pack-enforcement.instructions.md` | Routes retrieval queries across packs (engram, graphtor-docs). It says nothing about skills. |
| Skill template frontmatter (`templates/skills/*/SKILL.md.tmpl`) | Only `name`, `description`, `argument-hint`, and `input` keys exist across all templates. No `pack`/`capability` key. |
| `docs/capability-packs.md` | Prose only. It names `safety-modes` under `strict-safety` and similar, so a human can derive some attribution, but it is not machine-readable and covers only some of the 15 skills. |
| `.github/skills/install-harness/SKILL.md` | Prose install conditions (for example "Install `skill-search` when Primitive 6 is selected"). Gating is by primitive or preset, not by a declared pack. |

A search of `cmd/`, `internal/`, and `schemas/` for `safety-modes` found no Go or
schema mapping either.

## Demonstration (commands actually run)

A PowerShell probe compared each skill against `.github/skills/` and `templates/skills/`,
then searched the five declared pack sources (registry, profile, config, manifest,
registry schema) for a whole-word mention of the skill name.

| Skill | Installed | Template | Mentioned in a declared pack source | Attribution possible? |
|---|---|---|---|---|
| brainstorm | False | True | none | No |
| browser-automation | False | True | none | No |
| build-feature | False | True | none | No |
| compound | False | True | incidental hits (`docs/compound` paths and prose) | No |
| compound-refresh | False | True | none | No |
| doc-review | False | True | none | No |
| evolve | False | True | none | No |
| harness-architect | **True** | True | manifest artifact entry only | n/a (installed) |
| harness-doctor | False | True | none | No |
| iterative-experiment | False | True | none | No |
| learn | False | True | none | No |
| observe | False | True | none | No |
| safety-modes | False | True | none | No |
| security-audit | False | True | none | No |
| skill-search | False | True | none | No |
| install-harness | True | False | n/a | INSTALLED |
| tune-harness | True | False | n/a | INSTALLED |
| verify-harness | True | False | n/a | INSTALLED |
| workspace-discovery | True | False | n/a | INSTALLED |
| no-such-skill (deliberately broken) | False | False | none | DANGLING |

## Per-Deliverable Outcome

1. **Identify the source: NOT FOUND for skills.** The only enumerable pack source is
   the registry above, which has no skill linkage.
2. **Classify the 15 template-only skills as PACK-GATED naming the pack: NOT
   POSSIBLE** from any declared source. Of the 14 uninstalled ones, none can be
   attributed. Under Decision P3 each would classify as DANGLING, which is exactly the
   false positive Decision P exists to prevent.
3. **Broken reference as DANGLING:** confirmed (`no-such-skill`: not installed, no
   template, no pack mention). The same rule also catches all 14 legitimately absent
   skills, so it cannot discriminate.
4. **Four global skills as INSTALLED:** confirmed (`install-harness`, `tune-harness`,
   `verify-harness`, `workspace-discovery` are present in `.github/skills/` with no
   template).

## Observed Reality: `harness-architect` Is Installed

The plan lists `harness-architect` as template-only and not installed. In this workspace
`.github/skills/harness-architect/` exists (it is also in `.gsd/staging/.github/skills/`
and the manifest). So only 14 of the 15 are currently absent; the plan's count is stale
for this skill. It resolves INSTALLED here, not PACK-GATED. It is also pack-unattributed
in every declared source.

## Implications and Options for the Operator

* A hardcoded allowlist is forbidden (P2), and a two-valued "must exist" check fails 14
  skills today.
* Resolving this requires a new capability, outside 155.002-T's scope. Options:
  1. Add a `skills:` list per pack to `templates/packs/capability-pack-registry.yaml`
     and its schema, including a decision for skills that belong to no pack (such as
     `brainstorm`, `build-feature`, `compound`, which look preset- or primitive-gated).
  2. Add a `pack` key to skill template frontmatter.
  3. Re-scope 155.002-T to drop the pack-gated dimension and leave the cross-reference
     check to installed skills only.
* If an attribution source is added later, the P5 fixtures (15 PACK-GATED, one
  DANGLING, four INSTALLED) from this report can be reused as acceptance cases.
