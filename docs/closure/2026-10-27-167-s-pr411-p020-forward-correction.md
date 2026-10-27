---
title: "167-S PR 411 P-020 Closure Forward Correction"
description: "Additive, dated, superseding correction of the PR 411 P-020 context-compaction closure claim, plus the per-directory recursive output-assertion table for compact-context reports"
doc_type: closure
date: 2026-10-27
status: decided
shipment: 167-S
feature: 159-F
task: 159.002-T
supersedes_claim_in: docs/closure/pr411-p020-context-compaction-closure.md
agent: ship
---

# 167-S PR 411 P-020 Closure Forward Correction

This is an additive, dated, explicitly superseding note (binding H1: correct forward only). It
does not rewrite or delete any merged artifact. The original claim is preserved verbatim below.

## Original claim (preserved verbatim)

The PR #411 closure record `docs/closure/pr411-p020-context-compaction-closure.md` asserted:

> docs/plans | 65 | 642 KB | 0

and stated:

> no further file qualifies

## Superseding correction (dated 2026-10-27)

**SUPERSEDED.** The original claim above is wrong and is superseded by this note. Re-assessment
after the PR #412 merge found three genuine plan-consolidation candidates carrying an appended
`## Plan Review` section, and `docs/plans` exceeded both the `max_files` and the `max_size_kb`
triggers (65 files and 642 KB against defaults of 40 files and 500 KB). The same counting error
recurred in the PR #412 floor artifact's first draft. Three instances shared one root cause:
assessing one target directory's criterion and generalizing the no-op to the others, although
each directory has its own Phase 2 criterion, and counting `docs/memory` root-only rather than
recursively.

The 65 file and 642 KB figures are historical values quoted from the task charter and cannot be
re-measured on the present tree; the later table reflects the tree after `208400a`. `supersedes_claim_in`
in the frontmatter names a path that no longer resolves (see the next paragraph).

Observation at the time of this correction: the file `docs/closure/pr411-p020-context-compaction-closure.md`
is no longer present on the tree (removed by the Go-port history cleanup `208400a`), so the
correction cannot be appended inside it and is recorded here instead. The original claim text
above is quoted from the 159.002-T task charter.

## Per-directory recursive output-assertion table

`compact-context` is a pure Markdown skill; there is no shared Go code path that performs its
count. Per plan review finding 2 the guard is therefore an assertion on the skill's own reported
output, so guard and skill cannot drift. Every Phase 1 assessment report and every Phase 2
candidate report produced by `compact-context` MUST satisfy all of these assertions. This note
changes no compact-context threshold or trigger. Until the deferred verifier (below) lands, this
table is a documentation-only contract: nothing mechanically enforces it, and it is not wired
into the skill text.

| # | Assertion on the skill's reported output |
|---|---|
| A1 | The report states one measurement row per directory in the effective `target` (`target: all` means `docs/memory/`, `docs/plans/` and `docs/closure/`; `target: memory` or `target: plans` means only that directory). A report omitting a directory that is in its effective target is non-conforming; no row is required, and no scan is forced, outside the requested target |
| A2 | Every row counts recursively (all files in all subdirectories), never root-only, and states file count and total size KB |
| A3 | Every row is compared against `max_files` and `max_size_kb` separately and reports each trigger result on its own |
| A4 | A no-op or "no further file qualifies" statement is made per directory with that directory's own Phase 2 criterion, and never generalized from another directory's result |
| A5 | Every artifact that meets a directory's Phase 2 candidate criteria is listed, regardless of whether another directory's triggers produced a no-op |

## Measurement at this correction (2026-10-27, branch `feat/167-s-backlog-docs-traceability-hygiene`)

Measured before the `167-S` artifacts were added to the tree.

| Directory | Files (recursive) | Size KB | Files trigger (40) | Size trigger (500 KB) |
|---|---|---|---|---|
| `docs/memory/` | 13 | 28.2 | not exceeded | not exceeded |
| `docs/plans/` | 38 | 1758.7 | not exceeded | exceeded |
| `docs/closure/` | 28 | 293.1 | not exceeded | not exceeded |

For comparison, `docs/memory/` counted root-only is 3 files, so a root-only count understates
the recursive total of 13.

## Deferred

A Go verifier that asserts these properties automatically in `internal/verifyworkspace/` is a
P-021 deferred capture (stash entry `495204ED`), because this shipment is bounded to `docs/**`
and `.backlogit/**`.
