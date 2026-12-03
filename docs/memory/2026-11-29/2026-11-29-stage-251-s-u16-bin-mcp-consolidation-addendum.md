---
title: "Stage Session Memory: Scope Addendum — Feature 244-F / Shipment 251-S (Operator-Authorized Consolidation of tools/mcp to .bin/mcp as 244.016-T)"
description: "Stage session memory recording dedicated intake stash 4B6FFB62, Revision 3 plan update + multi-model delta Plan Review (PASS / HARVEST_ADMITTED), harvest of Wave 1 task 244.016-T (U16), blocks edges on 244.013-T and 244.014-T, Shipment 251-S manifest update on feat/single-binary-install-bootstrap, preservation of stash@{0} and live 251-S claim/archive transitions, and P-011 foreign gitlink protection."
doc_type: "memory"
date: "2026-11-29"
feature_id: "244-F"
shipment_id: "251-S"
compound_refs:
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-10-28-powershell-linux-containment-ci-counts-legacy-variable-seeding.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md"
  - "docs/compound/2026-08-18-p015-cascade-classifier-override-deviation.md"
  - "docs/compound/2026-08-12-windows-stale-process-exe-old-detection.md"
  - "docs/compound/2026-08-08-shell-pipeline-exit-status-masking-in-version-probes.md"
  - "docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md"
---

# Stage Session Memory: `244-F` / `251-S` Scope Addendum `U16` (`2026-11-30T05:28:22Z` -> `2026-11-30T06:12:00Z`)

## Session Metadata, Tool Availability & Startup Hygiene (`P-012` / `H6`)

* **Operating Mode**: Operator-authorized bounded Stage scope addition on active implementation branch `feat/single-binary-install-bootstrap` (`workflow.pr_mode: "combined"`, `74AF1E14`) for active shipment **`251-S`** (`244-F`).
* **Session-Start Dynamic Config Reload (`H6`)**:
  * Verified `.gsd/config.yaml` (`schema_version: "1.5.0"`): Stage route (`gemini-4-carbon` / `google` / `medium` / `long_context`, `exit_code: 0`) and escalation route (`gpt-6.2-sol` / `openai` / `high` / `long_context`, `exit_code: 0`).
* **Tool Availability (`P-012`)**:
  * `TOOL_OK: backlogit via cli` (`.\.bin\backlogit.exe` `v1.13.0`; `INDEX_SYNC_OK` at startup [`873` artifacts] and session exit [`874` artifacts]).
  * `TOOL_OK: gsd via cli` (`.\.bin\gsd.exe`) and `TOOL_OK: reviewer-subagent-dispatch` (`dispatch_mode: multi-agent`).
  * `ENGRAM_DEGRADED` and `KBDB_UNAVAILABLE` (for local GSD repository docs) declared once and handled via direct repository reads.
* **Git / Stash / Lease / Foreign-Path Isolation (`P-001` / `P-011`)**:
  * Preserved `stash@{0}` (`On feat/single-binary-install-bootstrap: operator-carry-forward-bin-mcp`, `e52722c2c8240ace6d1e30c9f50678357374463d`) untouched for `_Ship` to pop during `244.016-T` execution after `gsd gate leaf-diff --capture`.
  * Preserved active `_Ship` session lease `ship-251-s-dark-2` in gitignored `.gsd/runtime/` untouched.
  * Preserved all `6` foreign dirty submodule gitlinks (`references/{ai-skills,awesome-agents,mattpocock-eng-skills,skillopt,toon,waza}`) byte-identical per `P-011`.
  * Preserved and committed live `.backlogit/` transitions from `251-S` claim, archived `244.001-T` (`done`), archived `244.003-T` (`done`), and resolved `checkpoint-20261130-033231.json`.

## Intake Stash `4B6FFB62`, Plan `revision: 3` & Multi-Model Delta Review

1. **Dedicated Intake Stash (`Step 1` / `Step 5.6`)**:
   * Verified zero pre-existing active or archived stash duplicates for `tools/mcp -> .bin/mcp`, created dedicated intake stash **`4B6FFB62`** (`high` / `task`), harvested it into **`244.016-T`** under **`244-F`**, and confirmed `4B6FFB62` moved cleanly to `.backlogit/archive/stash.jsonl`.
2. **Plan `revision: 3` & Multi-Model Delta Review (`Step 3`)**:
   * Updated `docs/plans/2026-11-29-single-binary-install-bootstrap-plan.md` to `revision: 3` (`plan_revision: 3`, `16` tasks across `9` waves, `PA-7` closed-enum strict-safety classification).
   * Dispatched `Architecture Strategist` (`anchor_review`: `gpt-6.2-sol`, `high`), `Security Lens Reviewer`, and `Scope Boundary Auditor` (`dispatch_mode: multi-agent`), folding two critical anchor execution catches and one `P3` hardening note in place:
     1. Added `internal/startupscript/startup_temp_reroute_test.go` (`installWindowsStartupFixtures`) alongside `mcp_runtime_test.go` and `start_ps1_test.go` in `244.016-T`'s 8-file budget so `go test ./internal/startupscript/...` passes `100%` on Windows.
     2. Placed `start.ps1`'s LF git-blob SHA-256 refresh in `.gsd/harness-manifest.yaml` in downstream Wave 8 `244.013-T` (`U13`, blocked on `244.016-T` alongside `244.014-T`) rather than `244.016-T` so `244.016-T`'s deleted `tools/mcp/{install.ps1,package.json}` paths resolve via `workflow_cmd.go`'s non-manifest `MISSING`-blob digest branch instead of failing `gates.ComputeOwnedPathsDigest` (`git show HEAD:<rel>`), while `gsd verify-workspace --workspace .` already exits `0` (`0` blockers) at Wave 1.
     3. Documented dogfood `isGSDHome(wsAbs)` `start.{ps1,sh}` preservation in `244.010-T` (`U10`) and updated `Plan Hardening §5` to `PA-1..PA-7`.
   * Recorded `verdict: PASS` (`latest_attempt: 3`, `plan_revision: 3`, `p0_open: 0`, `p1_open: 0`, `plan_graph_digest_sha256: d35c28a989e0b3f347bb68e4bd580be88db3695f9eb7b7bb047ee83e954d5ef4`) in `docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md`.

## Harvest, Dependencies & Shipment `251-S` Verification (`Steps 4–5`)

* **Harvested Task `244.016-T`** (*`U16: Consolidate workspace MCP runtime from tools/mcp to .bin/mcp across .mcp.json, start.ps1, .gitignore & startupscript tests`*):
  * Parent: `244-F`; `status: active`; `priority: high`; `size: XS` (`size_source: agent`, `size_ruleset_version: ah-stage-sizing-v1`); `complexity: low`; `labels: [harness-surface:none, batch-homogeneity:mechanical]`; `source_stash_id: 4B6FFB62`; `scheduler_baseline_claim: 251-S`.
  * **8-File Budget**: `.mcp.json`, `start.ps1`, `tools/mcp/install.ps1`, `tools/mcp/package.json`, `.gitignore`, `internal/startupscript/mcp_runtime_test.go`, `internal/startupscript/start_ps1_test.go`, `internal/startupscript/startup_temp_reroute_test.go`.
  * **Dependencies**: Added `blocks` edges `244.013-T -> 244.016-T` and `244.014-T -> 244.016-T`.
* **Shipment `251-S` Preflight Gates**:
  * `251-S` manifest: `17` items (`244-F` + `16` tasks `244.001-T`..`244.016-T`); predecessor `250-S` verified `closure_status: "READY"` (`0` open conditions).
  * `gsd harness resolve --workspace . --shipment 251-S --json` -> **`HARNESS_READY`** (`exit_code: 0`).
  * `SHIP-8` `[SC-B1]` -> **PASS** (`unsized: 0`, `histogram: {"M": 4, "S": 7, "XS": 5}`, `skipped: []`).
  * `gsd gate cadence-check --mode plan-simulation --phase pre_approval` -> **`pass`** (`16` tasks).
  * `gsd gate pre-review --base main` -> **`0` findings** across all `5` detectors; `gsd gate line-endings --base main` -> **`0` violations**.

## Next Steps (Return Control to `_Ship` on `feat/single-binary-install-bootstrap`)

Return control to active `_Ship` session (`ship-251-s-dark-2`) on `feat/single-binary-install-bootstrap`: execute Wave 1 task **`244.016-T`** (capturing `leaf-diff` baseline first, then popping `stash@{0}`, updating `.gitignore` and all 3 `internal/startupscript/*_test.go` files, and running `gsd workflow task-finish`), then proceed through `244.004-T`..`244.015-T` (with `244.013-T` refreshing `start.ps1`'s LF checksum in `.gsd/harness-manifest.yaml` alongside `.github/*` mirrors), Draft PR, in-branch `close-bundle`, `gh pr ready`, and merge commit (P-009).
