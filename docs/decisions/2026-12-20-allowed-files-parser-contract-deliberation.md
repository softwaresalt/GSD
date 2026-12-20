---
title: "Schema-validated allowed_files and Stage-to-Ship parser parity"
description: "Operator-decided follow-up from canary 259-S, captured without expanding its frozen scope."
doc_type: decision
topic: allowed-files-parser-contract
depth: lightweight
decision_status: decided
promoted_to: none
source_stash_id: "33FF1749"
created_at: "2026-12-20T19:10:11Z"
tags:
  - stage-ship-parity
  - allowed-files
  - compatibility
  - deferred-scope
---

# Allowed Files and Stage-to-Ship Parser Contract

## Problem Frame

Canary shipment `259-S`, task `251.009-T`, exposed a Stage-to-Ship contract
gap: Stage harvested a Markdown table under `## File Budget`, while Ship's
`parseWorkflowFileBudget` reads bullet lines. The reviewed task therefore
blocked `task-finish` and receipt paths despite naming the correct two files.
The canary repair is strictly table-to-bullets normalization, not this migration.

The operator supplied the design decision and authorized stash capture plus
safe documentation-only deliberation. No interview is needed to select an
already-decided design. This artifact does not authorize planning, harvest,
implementation, shipment membership changes, or a new branch/worktree.

## Research Findings

- `internal/workflow/workspace.go`: `TaskOwnedPaths` reads the task at a
  committed revision, strips frontmatter, then calls `parseWorkflowFileBudget`.
  The parser starts at `## File Budget`, stops at the next heading, and reads
  dash bullets. `NormalizeOwnedPath` supplies existing path normalization and
  workspace-relative validation.
- `internal/gates/worktree.go`: `ShipmentOwnedPaths` separately reads legacy
  budget bullets from task files. Future planning must account for this
  reader so ownership checks do not silently lose migrated budgets.
- `internal/detectors/art/art02.go`: ART-02 validates task soundness and has a
  default three-file passenger width. Structured budgets must preserve
  passenger/luggage classification, companion completeness, and width isolation.
- The workspace's Backlogit task template has description, acceptance-criteria,
  and implementation-notes sections, but no file-budget section. The supported
  `update --description` route preserves a supplied complete Markdown body;
  an invented `--section file-budget` appended a stray marker instead.
- Local `backlogit update --help` exposes no structured custom-field writer.
  Confirm a sanctioned CLI write for `custom_fields.allowed_files` before
  implementation planning; never substitute a direct backlog-file edit.
- The gh-aw safe-outputs `allowed-files` comparison and the `applyTo` conclusion
  are operator-provided prior art, not independently verified external research.
  `applyTo` is an advisory glob relevance filter, not a hard enforcement budget.

Local learnings consulted: claim activation can cascade to shipment members;
never reset Ship's active state to simplify persistence. Historical stash/pop
workarounds and backlog hand-edit suggestions are superseded by current CLI-only
ownership rules. Keep mutations serialized, use semantic branches, and sync the
index after continuity writes. Engram is degraded and KBDB disabled; no indexed
or cross-model research is claimed.

## Options Evaluated

| Option | Benefit | Limitation | Disposition |
| --- | --- | --- | --- |
| Retain prose budgets with stricter Stage validation | Small initial change | Leaves the storage contract dependent on Markdown formatting | Historical compatibility only |
| Schema-validated `allowed_files` with legacy reads | Explicit enforcement and shared validation, while preserving history | Requires coordinated writers, readers, schema and gates | Operator-selected |
| Reuse `applyTo` | Familiar instruction-filter syntax | Advisory globs cannot define an exclusive exact-path enforcement contract | Rejected |

## Decision

1. New task budgets use frontmatter `custom_fields.allowed_files`
   (snake_case). It is an exclusive allowlist: every file a change touches must
   be listed. This is not an advisory relevance hint or an authorization bypass.
2. Version 1 lists exact repository-relative paths, normalized and validated
   through the same `NormalizeOwnedPath` contract. Glob support is deferred
   to a later explicitly versioned extension.
3. Stage harvest writes and validates the structured field. A pre-harvest gate
   invokes the same parser Ship consumes; an independently permissive Stage
   parser is not sufficient evidence.
4. `parseWorkflowFileBudget` / `TaskOwnedPaths` prefer `allowed_files`.
   Historical tasks without it retain the legacy bullet `## File Budget`
   fallback. An invalid present field must fail closed, not silently fall back
   or union with prose to widen the allowlist.
5. Plan frontmatter `allowed_files` replaces `owned_paths`. Read historical
   `owned_paths` for compatibility; this session does not migrate the canary's
   revision-4 plan or amend its existing PASS authority.
6. Receipts keep their internal `owned_paths_digest` name. Existing `--owned`
   and `--allowed-paths` CLI flag names remain unchanged, preserving historical
   receipt verification and normalized-path digest semantics.
7. Add a JSON schema under `schemas/` as future work, with validation composed
   with the shared path parser. Preserve ART-02's at-most-three passenger width,
   separate luggage, companion requirements, and task-domain isolation.
8. Do not reuse `applyTo`: its advisory glob selection semantics differ from
   this hard enforcement contract.

## Success Criteria for Later Planning

- A newly emitted structured task is accepted by the same parser used by Ship
  before harvest admits it. Missing/invalid new declarations are rejected.
- A touched path outside the canonical exact allowlist is rejected; malformed
  values and version-1 glob expressions cannot widen enforcement.
- Historical bullet-budget tasks and historical plan `owned_paths` remain
  readable; existing receipt fixtures retain digest and flag compatibility.
- Conflicting prose cannot widen a valid structured allowlist; invalid present
  declarations cannot downgrade to legacy parsing.
- ART-02 still enforces passenger/luggage width and companion rules against
  the effective budget.
- Every Backlogit write uses a confirmed workspace-local CLI operation.

These are requirements for a later reviewed plan, not claims of tests executed
or an implementation-unit/file budget allocated in this session.

## Risks and Open Planning Questions

Coordinating multiple existing readers is the principal migration risk. Reuse
one authoritative parse/validation contract and preserve the digest's effective
normalized paths rather than renaming historical receipts.

Before planning, confirm how the supported Backlogit CLI will emit the
structured field; the installed update surface does not advertise that seam.
Schema versioning, exact malformed-field diagnostics and migration sequencing
belong in the later plan. No bulk historical rewrite or glob extension is
authorized by this decision.

## Traceability and Next Action

Active stash `33FF1749` is a **feature**, priority **high**, explicitly marked
`DEFERRED SCOPE EXPANSION`. Active/archive stash and local decision/closure
searches found no positively confirmed same-contract entry to reuse; older
ART-02 refactoring and `applyTo` prompt-diet work are different contracts.
The new entry was created and re-read through the workspace-local CLI.

Deliberation was safe on `feat/zero-edge-retry-diagnostics`: only this new
documentation artifact and stash intake were written. Ship's lease, claim
state, implementation and shipment membership remain owned by Ship.
The entry stays active and is not consumed or archived. Do not harvest it
or add it to `259-S` or any other shipment in this session.

Next action: obtain separate operator authorization for implementation planning
after confirming the structured CLI writer; use this decision as the source.
