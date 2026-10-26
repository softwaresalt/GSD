---
title: "SHIP-6 de-risking findings: renderer construct set, tool-scoped branch inventory, accepted tool-name set, baseline render"
date: 2026-10-25
problem_type: design
category: template-rendering
tags: [ship-6, renderer, tool-scoped-branches, h5, h6a]
---

# SHIP-6 de-risking findings: renderer construct set, tool-scoped branch inventory, accepted tool-name set, baseline render

Task 156.003-T (SHIP-6 plan H5 de-risking prerequisite). This task records four
measured findings and makes no production edit. Task 156.002-T consumes all four.
Measured at repository HEAD `77748cc` on 2026-10-25. This is a dated snapshot of
the pre-SHIP-6 renderer: Deliverable 1 and the baseline digests describe that
HEAD and are superseded by
`2026-10-25-template-tool-scope-and-gate-omission-authoring.md` for current
behavior (the brainstorm and fix-ci digests below changed by design in SHIP-6).

## Deliverable 1: current substitution mechanism

The renderer is `renderTemplate(source, variables)` in
`internal/verifyworkspace/verify.go`. Its whole behavior:

* Sort the variable names, then for each name run
  `strings.ReplaceAll(rendered, "{{"+name+"}}", value)` over the full source.
* There is no block construct, no conditional, no loop, no expression
  evaluation, no escaping and no error return. A `{{NAME}}` whose name is absent
  from the variable map is left in place and reported afterwards by
  `findUnresolvedPlaceholders` (which skips fenced code blocks).
* It is called from the staging render in `VerifyWorkspaceMap` and from tests
  (`verify_test.go`, `harness_architect_render_parity_test.go`).
* Variables come from `deriveTemplateVariables`. Manifest `variables_used` wins
  over derived values because `setDef` never overwrites an existing key. The
  backlog operation, status and field variables are derived from the single
  active registry (`.gsd/backlog-registry.yaml`) only.

Answer to "does any block or conditional construct exist": **No.** Option (B) is
a new construct, not an extension. Tool-scoped branches today are ordinary prose
lines whose tokens bind to the active registry, which is the defect.

## Deliverable 2: inventory of templates with tool-scoped branches

Measured by searching every `*.tmpl` for the "is the installed backlog tool"
phrasing (the only phrasing in use):

| Template | Lines | Branch tools |
|---|---|---|
| `templates/agents/_stage.agent.md.tmpl` | 702, 704 | `backlogit`, `backlog-md` |
| `templates/agents/_ship.agent.md.tmpl` | 707, 708, 1004, 1005 | `backlogit`, `backlog-md` |
| `templates/skills/brainstorm/SKILL.md.tmpl` | 219 | `backlog-md` |
| `templates/skills/spike/SKILL.md.tmpl` | 252 | `backlog-md` |
| `templates/skills/deliberate/SKILL.md.tmpl` | 202 | `backlog-md` |

Five templates, 9 branch occurrences. This is the corpus the H3 parity test must
enumerate. `templates/skills/runtime-verification/SKILL.md.tmpl:39` matches only
the word "manual" in unrelated prose and is not a tool-scoped branch.

## Deliverable 3: accepted backlog tool-name set (two sources)

**Source A: registry-derived.** Enumerate `templates/backlog/registries/` and
read `tool_name` from each `*.registry.yaml`. Measured listing:

| File | `tool_name` |
|---|---|
| `backlogit.registry.yaml` | `backlogit` |
| `backlog-md.registry.yaml` | `backlog-md` |

Source A is `{backlogit, backlog-md}`. It is open: adding a registry file adds a
name, so the check enumerates the directory and never uses a literal list.

**Source B: built-in no-registry fallback.** The source of truth is the backlog
tool enum in the schemas. Measured values:

| Schema | Property | Enum values |
|---|---|---|
| `schemas/workspace-profile.schema.json` | `backlog_tool.tool_name` | `backlogit`, `backlog-md`, `manual`, `null` |
| `schemas/harness-config.schema.json` | `backlog.tool` | `backlogit`, `backlog-md`, `manual` |

The schemas agree on the three names. They differ only in that
workspace-profile also admits `null` (unset), which is not a tool name. No
disagreement requiring a P-021 capture. The workspace-profile description states
the semantics: when `manual`, no registry is expected. `manual` is therefore a
sentinel meaning "no registry".

**Accepted set** is Source A union Source B, measured as
`{backlogit, backlog-md, manual}`.

* **No `manual.registry.yaml` exists and none is to be created.** A registry for a
  mode defined as "no registry" is a contradiction.
* Any schema enum value that is neither a registry `tool_name` nor the declared
  sentinel is a fail-closed error naming the value and both sources.
* The check binds tool identity only and reads no `features.*` flag (H6b).

## Deliverable 4: baseline corpus render

Command, run at HEAD before any change:
`gsd verify-workspace --workspace .` which stages the render of every manifest
artifact under `.gsd/staging/` (git-ignored).

* Rendered artifacts: **86** (12 skipped, 0 unresolved placeholders, 0 blockers).
* Per-file SHA-256 of the LF-normalized staged output, listed by path (PowerShell
  `Sort-Object` on the slash-normalized path), then hashed again as one text block
  of `<sha256>  <path>` lines gives the corpus root digest:
  `6dfd99bc2a2872b094b856b7bc24758649097ff91782d8a698613779d8d42fc9`.
* Digests of the five inventory templates' rendered outputs at baseline:

| Rendered path | SHA-256 |
|---|---|
| `.github/agents/_orchestrator.agent.md` (not in inventory, control) | `5acaacd36cddfe710783044280970d13f34a0cf008da86984667aa3815072fa2` |
| `.github/skills/brainstorm/SKILL.md` | `328dedf5140866f6ceab3917091faabc75ea4f6759e7c74af3e9e59c13123228` |
| `.github/skills/deliberate/SKILL.md` | `04682bac5f8a25e5668673945e37c234a625acdb9e283685b55a3bb19817df60` |
| `.github/skills/spike/SKILL.md` | `8d71a0b0cdc3eebd669de8ac76f3f5fa8fe6179a975defe5f3d6dc594ef4102f` |
| `.github/skills/fix-ci/SKILL.md` (task 156.001-T target) | `3a8e9e97ba6b73b4a5295582cff4811dcce2d1058875e2bb14e5a9ba549031df` |

The `_stage` and `_ship` agent templates do not appear in the staged render list
(they are not among the 86 staged outputs), so the H3 test in 156.002-T renders
the enumerated templates directly in-process. It compares the new renderer
against the legacy plain-substitution reference, so no stored digest file is
needed for the gate.

## Consumption by 156.002-T

1. No construct exists, so the work is a new one-level block construct.
2. The H3 parity corpus is the five templates in Deliverable 2.
3. The validation set is derived at check time from Source A plus Source B.
4. The baseline is the render recorded above and the in-process legacy reference.
