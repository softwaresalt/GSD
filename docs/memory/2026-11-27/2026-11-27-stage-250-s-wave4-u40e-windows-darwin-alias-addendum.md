---
title: "Stage Session Memory: Wave 4 Scope Addendum 2 — Feature 243-F / Shipment 250-S (P-021 C6 Absorption of F470BE58 as 243.019-T)"
description: "Stage session memory recording operator-authorized P-021 C5/C6 reconciliation and deliberation of F470BE58, read-only forensic verification of internal/startupscript/startup_temp_reroute_test.go, revision 4 Wave 4 plan addendum + multi-agent delta Plan Review (PASS in docs/reviews/2026-11-27-wave4-u40e-windows-darwin-alias-addendum-plan-review.md), harvest of 243.019-T (U4.0e, 100% pairwise file-budget disjoint), and Shipment 250-S update on feat/prompt-diet-skillc-and-pre-pr-ci."
doc_type: "memory"
date: "2026-11-27"
feature_id: "243-F"
shipment_id: "250-S"
compound_refs:
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
  - "docs/compound/2026-05-05-agent-tool-list-completeness.md"
  - "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
  - "docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-08-21-ast-based-structural-regression-guards-beat-line-regex.md"
  - "docs/compound/2026-10-10-read-full-stash-text-for-holds-before-eligibility-or-claim.md"
---

# Stage Session Memory: Wave 4 `U4.0e` / `F470BE58` Scope Addendum 2 (`2026-11-27T17:51:42Z` -> `2026-11-27T18:15:00Z`)

## Session Metadata, Tool Availability & Startup Hygiene (`P-012` / `H6`)

* **Operating Mode**: Operator-authorized `DARK_MODE_ACTIVE` (`P-017`, `workflow.pr_mode: "combined"`) `_Stage` `P-021 C6` scope-addendum pass on active implementation branch `feat/prompt-diet-skillc-and-pre-pr-ci` absorbing pre-existing deferred scope expansion **`F470BE58`** into Wave 4 Shipment **`250-S`** (`243-F`) as prerequisite task **`243.019-T`** (`U4.0e`).
* **Session-Start Config & Route Check (`H6`)**:
  * Verified `.gsd/config.yaml` (`schema_version: "1.5.0"`, `workflow.pr_mode: "combined"`): escalation route resolved cleanly (`gpt-6.2-sol` / `openai` / `high` / `long_context`, `exit_code: 0`).
* **Tool Availability (`P-012`)**:
  * `TOOL_OK: backlogit via cli` (`.\.bin\backlogit.exe` `v1.13.0`; `ALL_TOOLS_OK`; `INDEX_SYNC_OK` at startup [`863` artifacts] and session exit [`864` artifacts]).
  * `TOOL_OK: reviewer-subagent-dispatch` (`dispatch_mode: multi-agent`).
  * `ENGRAM_DEGRADED — falling back to file-based exploration`; `KBDB_UNAVAILABLE — falling back to file-based doc search`.
* **Checkpoint & Foreign-Path Isolation (`P-001` / `P-011`)**:
  * Startup `gsd checkpoint scan --json`: `138` valid records (`0` legacy, `0` blocking, `0` active `stage`-owned checkpoints).
  * Left `.backlogit/checkpoints/*` (`checkpoint-20261127-024807.json` `resolved`, `checkpoint-20261127-050519.json` `resolved`, and `checkpoint-20261127-114556.json` `active`, owned by `_Ship` for resume) and Part B foreign dirty submodule gitlinks (`references/mattpocock-eng-skills`, `references/waza`) completely untouched.

## `P-021 C5/C6` Reconciliation, Read-Only Forensics & Delta Plan Review

1. **Stash `F470BE58` Reconciliation (`P-021 C5` Obligations `(A)` & `(B)`)**:
   * **Obligation `(A)` Unconditional Duplicate Scan**: Scanned all `370` active entries in `.backlogit/stash.jsonl` -> **`CLEAN DUPLICATE SCAN`** (`0` duplicates; `0E1BD25A` verified distinct as `StartupScriptContractVersion` `1.2.0` legacy classifier bump and `CF41AB28` verified distinct as `.bin/gsd` hook `PATH` lookup; `F4078D0A` `HOLD` untouched).
   * **Obligation `(B)` Late-Identifier Reconciliation**: Reconciled `F470BE58` in place via `backlogit stash edit F470BE58`, recovering **`pr=#122`**, **`merge_commit=df3b6ce8096d7567cc8fe09d0f899f53d27215e4`**, and **`last_code_affecting_head=379703db7c2fafc602b94808963df32e77d9a42e`** from `docs/closure/249-S-242-F-closure.md` and `docs/closure/2026-11-26-249-s-runtime-verification.md`, recording **`no late identifier found`** for threadless `review-thread=N/A`, setting `DISCOVERY-STATUS: RECONCILED` and `priority: high`, and keeping all `8` Wave 4 manifest-bound stash entries active in `.backlogit/stash.jsonl` for atomic retirement via `gsd shipment close-bundle` at Wave 4 closure.
2. **Read-Only Forensic Root-Cause Findings (`internal/startupscript/startup_temp_reroute_test.go:774-850`)**:
   * **Production Scripts Verified Sound**: `start.sh` and `templates/scripts/start.sh.tmpl` (`lines 36-45, 126-135`) gate Darwin `/tmp`, `/var`, `/etc` -> `/private/{tmp,var,etc}` alias canonicalization strictly on `host_os == "Darwin"`, and `internal/startupscript/startupscript.go` is purely the static `1.1.0` contract classifier.
   * **Defect Confined to `assertSandboxedDarwinAliasSemantics` (`startup_temp_reroute_test.go`)**:
     1. *Uncanonicalized Windows `base` (`C:\...`) vs MSYS2 Git Bash POSIX `pwd -P` (`/c/...`)*: `base := t.TempDir()` on Windows is passed uncanonicalized (`C:\...\001`) into `alias-harness.sh` as `$sandbox`, leaving `candidate="$sandbox$logical"` as `C:\...\001/private/var/folders/xx/project` while MSYS2 Git Bash `physical="$(cd -P -- "$candidate" && pwd -P)"` outputs `/c/.../001/private/var/folders/xx/project`, causing `[[ "$physical" == "$candidate" ]]` (line 811) to fail unconditionally on Windows hosts where Developer Mode `os.Symlink` succeeds.
     2. *NTFS Relative Symlink Backslash Target & MSYS2 `readlink` Variants*: `os.Symlink(filepath.Join("private", alias), ...)` creates an NTFS directory symlink with backslash target `private\var`; normalizing `base` via `filepath.EvalSymlinks`, canonicalizing `$sandbox` via `cd -P && pwd -P` (+ optional `pwd -W` `win_sandbox`), stripping `\r` and converting `\`->`/` on single-hop `readlink` targets (with `MINGW*|MSYS*|CYGWIN*`-gated `tr '[:upper:]' '[:lower:]'` case-folding and zero multi-hop following), normalizing `harness` to LF, and stripping `CDPATH` resolves all Windows Git Bash representation mismatches cleanly.
3. **Deliberation, Plan `revision: 4` & Multi-Agent Delta Plan Review**:
   * Updated `docs/decisions/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-deliberation.md` and `docs/plans/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-plan.md` (`revision: 4`, `11` unique `compound_refs` preserved `1:1`).
   * Dispatched `Architecture Strategist`, `Security Lens Reviewer`, and `Scope Boundary Auditor` (`dispatch_mode: multi-agent`), receiving unanimous `PASS` (`0 P0, 0 P1, 0 P2, 0 P3`), and recorded `verdict: PASS` (`attempt: 1`, `plan_revision: 4`, `p0_open: 0`, `p1_open: 0`) via `gsd op review record-result --in-place` in `docs/reviews/2026-11-27-wave4-u40e-windows-darwin-alias-addendum-plan-review.md`.

## Harvest, Disjointness & Shipment `250-S` Verification (`Steps 4–5.6`)

* **Harvested Task `243.019-T`** (*`U4.0e`: Repair Cross-Platform Windows Git Bash Darwin Alias Acceptance in `internal/startupscript` (`F470BE58`)*):
  * Parent: `243-F`; `status: active`; `priority: high`; `size: XS` (`size_source: agent`, `size_ruleset_version: ah-stage-sizing-v1`); `complexity: low`; `labels: [harness-surface:none]`; `custom_fields.source_stash_id: "F470BE58"`; `custom_fields.scheduler_baseline_claim: 250-S`.
  * **100% Disjoint `## File Budget` (`1` file)**: `internal/startupscript/startup_temp_reroute_test.go` (`0` overlap with all `18` existing tasks `243.001-T`..`243.018-T` in `250-S`).
  * **Dependencies**: `243.019-T -> 243.001-T` (`done`), and `243.013-T -> 243.019-T` (`blocks`).
* **Shipment `250-S` & Predecessor Check**:
  * `250-S` now carries `20` items (`243-F` + `19` tasks `243.001-T`..`243.019-T`); `gsd harness resolve --workspace . --shipment 250-S --json` -> `HARNESS_READY` (`exit_code: 0`); `SHIP-8` `[SC-B1]` -> **PASS** (`unsized: 0`, `histogram: {"M": 10, "S": 7, "XS": 2}`); direct predecessor `249-S` verified `closure_status: "READY"` (`0` open conditions).
  * Committed archive/queue transitions for all `12` newly completed tasks (`243.002-T`..`243.012-T` and `243.018-T`, joining `243.001-T` for `13` total completed tasks) alongside Stage artifacts on `feat/prompt-diet-skillc-and-pre-pr-ci`.

## Next Steps (Return Control to `_Ship` on `feat/prompt-diet-skillc-and-pre-pr-ci`)

* Resume `_Ship` from active checkpoint `checkpoint-20261127-114556.json` on `feat/prompt-diet-skillc-and-pre-pr-ci`: execute prerequisite task **`243.019-T`** (`U4.0e`: `internal/startupscript/startup_temp_reroute_test.go`), then complete **`243.013-T`** (re-capturing a clean post-`243.019-T` leaf baseline/verification if needed for `workflowCommittedChangedPaths`, just as `243.005-T` did at `c9ecf88` after `243.018-T`), and continue `243.014-T`..`243.017-T`, `gsd workflow pre-pr --shipment 250-S --linux-ci`, and single-branch closure (`8` manifest-bound stash IDs: `947C9FD0`, `E547CB70`, `154E1312`, `9B349077`, `CC5A1C6C`, `657E396F`, `82469288`, `F470BE58`).
