---
title: "Stage Session Memory: Track 2 — Migrate graphtor-docs Capability Pack to kbdb (220-S / 213-F)"
description: "Stage session continuity artifact for Track 2 under DARK_MODE_ACTIVE (P-017): deliberation 045-DL, reviewed plan, harvested feature 213-F and tasks 213.001-T..213.004-T, assembled shipment 220-S, and archived stash entries FCD7A8CB, 77052F07, AFB84344, C8C7198D, 9D61A77E."
doc_type: memory
date: 2026-10-28T01:19:30Z
agent: stage
session_id: "stage-2026-10-28-220-S"
shipment_id: "220-S"
feature_id: "213-F"
deliberation_id: "045-DL"
---

# Stage Session Memory: Track 2 — Migrate `graphtor-docs` Capability Pack to `kbdb` (`220-S` / `213-F`)

## Session Metadata

* **Recorded at (UTC)**: `2026-10-28T01:19:30Z`
* **Mode**: Dark Factory Mode (`DARK_MODE_ACTIVE`, P-017)
* **Resolved Route (P-013.5)**: `gemini-4-argon` / `google` / `high` / `long_context`
* **Tool Availability (Step 0.0 / 0.1)**: `ALL_TOOLS_OK` (`backlogit` MCP + CLI `1.12.0`), `INDEX_SYNC_OK`, `ENGRAM_OK: workspace bound` (`engram` CLI), `KBDB_OK` (`kbdb 0.3.1` CLI)
* **Crash-Resumption Check (Step 0)**: Zero active `stage`-owned checkpoints (`needs_quarantine: 0`, `quarantined: 0`)

## Stash Triage & P-021 C5/C6 Outcomes (Steps 1, 1.5, 1.8)

* **Consumed Stash Entries (5)**:
  * `FCD7A8CB` (`high`, `feature`): Rename/migrate `graphtor-docs` / `graphtor` capability pack, executable, MCP server, and `.graphtor/` paths to `kbdb` / `.kbdb/`.
  * `77052F07` (`high`, `task`, `DEFERRED SCOPE EXPANSION`, PR `#21` thread `PRRT_kwDOVWDC_s6whCWB`): Preserve `--read-only` MCP restriction via `scripts/graphtor-mcp-shim.cjs` in `.mcp.json` and `scripts/convert-to-kbdb.ps1`.
  * `AFB84344` (`medium`, `bug`, `DEFERRED SCOPE EXPANSION`, PR `#21` thread `PRRT_kwDOVWDC_s6whCWQ`): Shared workspace-root containment + ancestor reparse-point guard in `scripts/convert-to-kbdb.ps1`.
  * `C8C7198D` (`medium`, `bug`, `DEFERRED SCOPE EXPANSION`, PR `#21` thread `PRRT_kwDOVWDC_s6whCXK`): Dual executable-name pairs (`graphtor-docs.exe` -> `kbdb.exe` and `graphtor-docs` -> `kbdb`) in `scripts/convert-to-kbdb.ps1`.
  * `9D61A77E` (`medium`, `bug`, `DEFERRED SCOPE EXPANSION`, PR `#21` thread `PRRT_kwDOVWDC_s6whdhq`): Rewrite `.gitignore` rules with optional leading `/` and bare directory form in `scripts/convert-to-kbdb.ps1`.
* **Unconditional Duplicate Scan (Obligation A)**: `CLEAN DUPLICATE SCAN` — zero duplicate stash entries found.
* **Late-Identifier Reconciliation (Obligation B)**: `no late identifier needed` — all 4 deferred scope expansion entries (`77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`) carried complete source references at capture.

## Deliberation, Planning, Hardening, and Review (Steps 2 & 3)

* **Deliberation (`045-DL`)**: `docs/decisions/2026-10-27-kbdb-capability-pack-migration-deliberation.md` (and `.backlogit/queue/045-DL.md`, linked via `informs` to `213-F`).
* **Implementation Plan**: `docs/plans/2026-10-27-kbdb-capability-pack-migration-plan.md` (`requires_plan_hardening: "yes"`, includes mandatory Engram-first codebase search directive for Ship and all subagents/skills).
* **Plan Review**: `docs/reviews/2026-10-27-kbdb-capability-pack-migration-plan-review.md` (`dispatch_mode: multi-agent`, `decision: PASS` after Cycle 2 remediation of 2 P2 and 2 P3 findings).

## Harvested Backlog Hierarchy & Shipment Assembly (Steps 4, 5, 5.6)

* **Covering Feature**: `213-F` (`priority: high`)
* **Tasks**:
  * `213.001-T` (`size: M`, `complexity: medium`, `labels: ["harness-surface:harness-architect"]`) — Registry, JSON schemas, and Go packages (`internal/schemacontracts`, `internal/verifyworkspace`, `internal/deploy`, `internal/testgraph`) with legacy `graphtor-docs` tolerance.
  * `213.002-T` (`size: M`, `complexity: low`, `labels: ["harness-surface:none"]`, depends on `213.001-T`) — Templates, installed mirrors, startup scripts, and `.gsd/` metadata + checksums.
  * `213.003-T` (`size: M`, `complexity: medium`, `labels: ["harness-surface:harness-architect"]`, depends on `213.001-T`) — `.mcp.json` `--read-only` shim (`77052F07`) and `scripts/convert-to-kbdb.ps1` hardening (`AFB84344`, `C8C7198D`, `9D61A77E`) + regression tests.
  * `213.004-T` (`size: S`, `complexity: low`, `labels: ["harness-surface:none"]`, depends on `213.002-T`, `213.003-T`) — Active operator-facing documentation and `CHANGELOG.md`.
* **Shipment**: `220-S` (`labels: ["dag-root"]`, members: `["213-F", "213.001-T", "213.002-T", "213.003-T", "213.004-T"]`).
* **Step 5.5 Resolver Preflight**: `HARNESS_READY` (`exit_code: 0`, `reason_code: "ALL_SURFACES_PRESENT"`).
* **SHIP-8 Size-Composition Gate**: PASS (`unsized: 0` int, `histogram: {"M": 3, "S": 1}`).
* **Archived Stash Entries**: `FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`.

## Next Steps (Handoff to Orchestrator / Ship)

1. Orchestrator runs Step 1.5 (Staging Artifact Merge Gate) to commit the staged planning/backlog artifacts on `main` (leaving `.mcp.json`'s uncommitted working-tree edit untouched for Ship's feature-branch carry-forward).
2. Ship claims and executes shipment `220-S` (`213.001-T` -> `213.002-T` & `213.003-T` -> `213.004-T`), enforcing the mandatory Engram-first codebase search directive across all tasks and skills.
