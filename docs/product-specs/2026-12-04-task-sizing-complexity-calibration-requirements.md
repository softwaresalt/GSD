---
title: "Product Spec - Empirical Task Sizing and Complexity Calibration"
description: "Requirements for zero-friction per-task execution actuals capture, read-only calibration rollups, and evidence-gated ruleset recalibration without conflating size and complexity"
doc_type: spec
source: "docs/product-specs/2026-12-04-task-sizing-complexity-calibration-requirements.md"
date: "2026-12-04"
created_at: "2026-12-04T02:43:00Z"
source_research:
  - "docs/size-complexity-reference.md"
  - ".github/skills/harvest/SKILL.md"
  - ".github/agents/_stage.agent.md"
  - "internal/gates/sizing.go"
  - "internal/gates/leaf_diff.go"
  - "internal/gates/skillc_evidence.go"
  - "internal/cli/workflow_cmd.go"
  - "internal/cli/session_tokenomics_cmd.go"
  - "internal/telemetry/context.go"
  - "internal/telemetry/epoch.go"
  - "internal/telemetry/phasespan.go"
  - "internal/tokenomics/ledger.go"
scope: standard
handoff_status: ready_for_deliberation
source_stash_ids:
  - "A263190D"
dark_factory_ready: false
requirement_ids:
  - "R1"
  - "R2"
  - "R3"
  - "R4"
  - "R5"
  - "R6"
  - "R7"
  - "R8"
  - "R9"
  - "R10"
---

# Product Spec - Empirical Task Sizing and Complexity Calibration

## 1. Problem Statement

GSD enforces a two-axis planning contract during Stage harvest (`size` in `{XS, S, M, L, XL}` with `size_source: agent` and `size_ruleset_version: ah-stage-sizing-v1`, plus independent `complexity` in `{trivial, low, medium, high}`), backed by deterministic file- and line-count thresholds in `internal/gates/sizing.go`.

Today, that planning contract operates **open-loop**:

1. **No task-start timestamp exists on the live Ship path.** `backlogit_claim_shipment` bulk-transitions every manifest task from `queued` to `active` simultaneously, so `done - active` measures queue wait rather than execution time (for example, `245.014-T` in `252-S` showed `5h 15m` elapsed from bulk claim when actual execution took `~15.5m`).
2. **Pre-task baselines are untimestamped.** `gates.LeafDispatchSnapshot` (`internal/gates/leaf_diff.go`) and `docs-only-check` baselines are captured immediately before task edits, but neither records `captured_at_utc`.
3. **Completion receipts omit actual effort and rework signals.** `workflowTaskReceipt` (`internal/cli/workflow_cmd.go`) records `created_at_utc` and token-shaper savings, but omits start time, session-clipped active duration, scoped diff volume (`files`, `lines_added`, `lines_deleted`), planned sizing metadata, model family, and retry counts.
4. **Raw commit/receipt deltas are corrupted by operational confounders.** Multi-attempt session resumes (`251-S` produced 20-24h inter-receipt deltas on `XS`/`S` tasks) and batched parallel wave commits (`250-S`, `252-S` Wave 1) distort naive wall-clock or full-commit diff attribution.
5. **Empirical drift is already visible.** In uninterrupted `252-S` Waves 2-7, 3-file Go code+test tasks planned as `M` (`400` LOC ceiling in `SizeThresholds`) landed at `1,166` LOC (`245.008-T`, `21.0m`) and `1,227` LOC (`245.009-T`, `27.7m`), and `245.010-T` planned as `S` (`150` LOC ceiling) landed at `355` LOC (`20.1m`), whereas mechanical batch `245.013-T` (`M/low`, 9 files, `236` LOC, `22.0m`) validated `MechanicalBatchThresholds`.
6. **Complexity lacks provenance parity.** `docs/size-complexity-reference.md` notes that `size` carries `size_source` and `size_ruleset_version`, whereas `complexity` has no equivalent ruleset-version provenance.

## 2. Goals and Non-Goals

### Goals

* Capture accurate, confounder-resistant per-task actuals automatically inside commands Ship already runs, with zero extra agent steps or LLM calls.
* Preserve strict **non-conflation** between `size` (volume/effort) and `complexity` (difficulty/uncertainty) during measurement, reporting, and recalibration.
* Provide a deterministic, read-only CLI rollup (`gsd tokenomics --calibration`) comparing planned `(size, complexity)` against empirical distributions across archived shipments.
* Establish an evidence-gated, versioned recalibration workflow (`ah-stage-sizing-v1` -> `ah-stage-sizing-v2`) integrated with continuous learning (`observe` / `learn` / `evolve`), preventing circular drift or model-speed overfitting.

### Non-Goals

* Automatic runtime mutation of `internal/gates/sizing.go`, Stage instructions, or `size_ruleset_version` thresholds.
* Replacing or weakening the existing two-axis 2-hour granularity gate or `batch-homogeneity:mechanical` contract.
* Requiring `backlogit` schema changes as a blocking prerequisite for Phase 1 capture or Phase 2 reporting.
* Charging operator idle time, CI polling waits, or cross-session resume gaps to a task's active duration.

## 3. Core Invariant: Orthogonal Axis Calibration

Recalibration MUST NOT collapse `size` and `complexity` into a single duration scalar:

| Axis | Meaning | Primary Empirical Signals | Required Stratification |
|---|---|---|---|
| `size` | Effort / volume (`XS`, `S`, `M`, `L`, `XL`) | Scoped `changed_files_count`, scoped `lines_added + lines_deleted`, session-clipped `active_duration_s` (`P50`), retroactive `gates.EstimateTaskSizeWithHomogeneity` bucket vs. `planned_size` | `size_ruleset_version`, `model_family`, `docs_only`, `batch_homogeneity` |
| `complexity` | Difficulty / uncertainty (`trivial`, `low`, `medium`, `high`) | Duration dispersion (`P90 / P50` ratio and IQR within same `size`), `rubber_duck` attempt count and cumulative blocking findings (`P0 + P1`), leaf-snapshot retry count, 2-hour breach rate, escalations, and post-task CI/review rework rate | `size`, `model_family`, `docs_only` |

## 4. Requirements

### Phase 1 - Zero-Friction Automatic Capture

* **R1 - Timestamp Pre-Task Baselines:** Add optional `captured_at_utc` (RFC 3339 UTC `Z`) to `gates.LeafDispatchSnapshot` (`internal/gates/leaf_diff.go`) and to `docs-only-check` baseline snapshots. Missing `captured_at_utc` in historical snapshots MUST remain readable without error.
* **R2 - Session-Clipped Active Duration:** During `gsd workflow task-finish` (`internal/cli/workflow_cmd.go`), derive `dispatched_at_utc` from the passed `--baseline` snapshot and compute `active_duration_s` by intersecting `[dispatched_at_utc, created_at_utc]` with active session attempt intervals in `.gsd/runtime/sessions/<shipment>.json`. Record explicit `duration_quality` in `{exact, session_clipped, no_baseline}`. Never fabricate or default missing duration to `0` as if it were exact.
* **R3 - Owned-Scope Diff Volume:** Compute `changed_files_count`, `lines_added`, and `lines_deleted` in `gsd workflow task-finish` strictly over `git diff --numstat <changeBase> <head> -- <owned...>` (using the task's resolved File Budget paths) so parallel/shared wave commits never double-count unrelated files.
* **R4 - Planned Sizing and Route Provenance on Task Receipts:** Populate additive fields on `workflowTaskReceipt` (`planned_size`, `planned_complexity`, `size_ruleset_version`, `batch_homogeneity`, `docs_only`, `model_family`) using `telemetry.ExtractBacklogSizing` (`internal/telemetry/context.go`) and `.gsd/config.yaml` (`model_routing.ship.model_family`). All new fields MUST be additive and backward-compatible with `CandidateTaskReceipt` (`internal/gates/skillc_evidence.go`) and historical receipts.
* **R5 - Rework Counter Preservation on Rubber-Duck Receipts:** When `gsd workflow rubber-duck-receipt` writes a receipt for a `task_id` that already has a prior receipt in the same shipment/session, preserve and increment `attempt_count` (starting at `1`) and `cumulative_blocking_findings` (`p0 + p1`) rather than silently overwriting prior failure attempts.

### Phase 2 - Read-Only Calibration Rollup

* **R6 - Read-Only Calibration CLI:** Extend `gsd tokenomics` (`internal/cli/session_tokenomics_cmd.go`, `internal/tokenomics/ledger.go`) with `--calibration` supporting `--shipment <id>`, `--since <RFC3339|duration>`, and `--format toon|table|json`. Command execution MUST be deterministic, read-only, and require zero LLM calls.
* **R7 - Separate Size and Complexity Calibration Matrices:** `gsd tokenomics --calibration` MUST join persisted task receipts, rubber-duck receipts, session leases, and archived/queued backlog metadata to emit two distinct matrices:
  * **Size Calibration Matrix:** Per `(size_ruleset_version, model_family, docs_only, batch_homogeneity, planned_size)`: sample count `n`, `P50`/`P90` `active_duration_s` (excluding `no_baseline` from timing percentiles while reporting excluded count), `P50`/`P90` scoped files and LOC, retroactive `gates.EstimateTaskSizeWithHomogeneity` match/under-size/over-size rates.
  * **Complexity Calibration Matrix:** Per `(model_family, docs_only, planned_complexity)`: sample count `n`, `P90/P50` duration dispersion ratio, multi-attempt `rubber_duck` retry rate, mean cumulative blocking findings, 2-hour gate breach rate, and post-task rework rate (`*-ci-fix`, `*-copilot-fix` / leaf retry snapshots).
* **R8 - Explicit Data-Quality Hygiene:** Exclude or explicitly segregate low-quality records (`no_baseline`, missing `planned_size`, legacy receipts predating Phase 1) and report exact coverage counts (`included`, `excluded_no_baseline`, `excluded_unsized`) so operators never mistake sparse or legacy samples for calibrated evidence.

### Phase 3 - Governed Recalibration Loop

* **R9 - Continuous-Learning Observation Handoff (No Auto-Mutation):** During `operational-closure`, allow appending a normalized summary of `--calibration` drift signals (such as repeated under-sizing of Go code+test tasks relative to `SizeThresholds`) into `.gsd/continuous-learning/observations/`. Runtime code MUST NEVER auto-edit `internal/gates/sizing.go`, templates, or ruleset versions.
* **R10 - Versioned Ruleset Promotion Gate (`ah-stage-sizing-v1` -> `v2`):** Any threshold or rubric recalibration (for example separating production LOC from test-harness LOC in `SizeThresholds`, tightening split guidance for high-LOC Go tasks, or adding complexity ruleset provenance) MUST require:
  1. Evidence across at least `3` completed shipments (matching `continuous_learning.promotion_threshold: 3` in `.gsd/config.yaml`),
  2. Explicit Stage deliberation (`docs/decisions/`) comparing blast-radius and context-budget impact so faster models do not silently inflate task sizes,
  3. An explicit ruleset version bump (`ah-stage-sizing-v2`) propagated in lockstep across `internal/gates/sizing.go`, `templates/skills/harvest/SKILL.md.tmpl`, `.github/skills/harvest/SKILL.md`, and `docs/size-complexity-reference.md`.

## 5. Acceptance Checks

1. Unit tests verify `LeafDispatchSnapshot` and `docs-only-check` snapshots serialize `captured_at_utc` in RFC 3339 UTC (`Z`) and still deserialize legacy snapshots lacking that field.
2. Unit tests verify `active_duration_s` accurately clips a multi-attempt session pause (e.g., 10-hour gap between attempt 1 archive and attempt 2 resume is excluded; `duration_quality: "session_clipped"`).
3. Unit tests verify scoped diff stats count only `owned` paths even when a commit modifies unrelated files in the same wave.
4. Unit tests verify repeated `gsd workflow rubber-duck-receipt` invocations for the same `task_id` increment `attempt_count` and accumulate blocking findings without losing the latest verdict.
5. Unit tests verify `gsd tokenomics --calibration --format json` and `--format toon` produce deterministic, separate Size and Complexity matrices over mixed historical + enriched receipts without failing on legacy records.
6. Contract test verifies `gsd tokenomics --calibration` performs zero writes to `.gsd/`, `.backlogit/`, or `docs/`.

## 6. Promotion & Intake Plan (Post-`252-S`)

This specification has been promoted to `docs/product-specs/2026-12-04-task-sizing-complexity-calibration-requirements.md` and captured under Stage stash entry `A263190D` for future deliberation and planning.
