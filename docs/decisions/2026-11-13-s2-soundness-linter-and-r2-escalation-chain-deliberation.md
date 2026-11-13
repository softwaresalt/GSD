---
title: "Option 2 Deliberation: ART-02 Plan & Work-Item Soundness Linter (S2) and Ordered Escalation Chain (R2), plus 238-S Data-Currency Dispositions"
description: "Stage deliberation synthesizing C327A8DE (031-DL portfolio unit S2: ART-02 plan and work-item soundness linter) and C2EA31FA (040-DL D7 release R2: ordered escalation.chain dispatchability fallback) into Feature 232-F (Shipment 239-S), and recording the P-021 C5/C6 reconciliations and dispositions for 238-S follow-ups C425C777, E3F687A1, 9DCE6DAE, 3F04A4C4, A503F95D, C06ED1AE, D20DC8E6, and F7443620."
topic: "How should gsd stage portfolio unit S2 (ART-02 soundness linter, C327A8DE) and model-routing v2 release R2 (ordered escalation.chain, C2EA31FA) into a width-isolated, <=3-file-per-task release unit while discharging all 238-S Stage data-currency follow-ups?"
depth: "standard"
decision_status: "decided"
promoted_to: "plan"
doc_type: decision
date: "2026-11-13"
source_stash:
  - "C327A8DE"
  - "C2EA31FA"
  - "C425C777"
  - "E3F687A1"
  - "9DCE6DAE"
  - "3F04A4C4"
  - "A503F95D"
  - "C06ED1AE"
  - "D20DC8E6"
  - "F7443620"
linked_artifacts:
  - "docs/decisions/2026-08-31-dark-factory-staging-triage-and-shipment-portfolio.md"
  - "docs/decisions/2026-10-11-model-routing-v2-deliberation.md"
  - "docs/plans/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan.md"
  - "docs/reviews/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan-review.md"
  - "docs/closure/238-S-231-F-post-merge-closure.md"
tags:
  - "art-02"
  - "detectors"
  - "model-routing"
  - "escalation-chain"
  - "p-013.6"
  - "p-021"
---

# Option 2 Deliberation: ART-02 Plan & Work-Item Soundness Linter (`S2`) and Ordered Escalation Chain (`R2`)

## 1. Context & Problem Frame

With Shipment `238-S` (`231-F`) merged (`014b78734338dca7e1ecb2186255467485e44c11`), closed (`2880a77`), and archived (`archived_status: shipped`), the next eligible Stage cursor comprises two pre-deliberated feature units (**Option 2**) plus the Stage-owned data-currency follow-ups captured during `238-S`:

1. **`C327A8DE` (`031-DL` Portfolio Unit `S2` — `D-ART` Plan & Work-Item Soundness Linter)**:
   - Both prerequisites (`S0` / `148-F` and `S1` / `149-F`) are archived `done`.
   - `internal/detectors/art/` currently implements `ART-01` (`art01.go`, section markers). Portfolio Unit `S2` adds `ART-02` (`art02.go`), a deterministic, report-only soundness detector validating queued/active work items and plans for configurable task-width budgets (`<= 3` files default), backticked `## File Budget` entries, explicit `harness-surface:*` labels, non-empty `## Acceptance Criteria`, dependency and `parent_id` existence in queue/archive, non-self/non-cyclic dependencies, resolvable repo-relative `references:`, and sibling title deduplication under the same `parent_id`.
2. **`C2EA31FA` (`040-DL` Decision `D7`, Release `R2` — Ordered `escalation.chain`)**:
   - Prerequisite `215-S` (`R1-B`) is shipped and archived.
   - Extends `internal/modelrouting/resolver.go`, `schemas/harness-config/1.4.0.schema.json` (new versioned mirror, preserving `1.3.0.schema.json` byte-identical and chain-free), `schemas/harness-config.schema.json` (requiring `schema_version: "1.4.0"` whenever `escalation.chain` is present while retaining chain-free `1.3.0` compatibility), `internal/schemacontracts/`, `internal/verifyworkspace/`, and the 4 template+mirror pairs (`templates/instructions/escalation-protocol.instructions.md.tmpl` + `.github/instructions/escalation-protocol.instructions.md`, `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md`, `templates/agents/_ship.agent.md.tmpl` + `.github/agents/_ship.agent.md`, and `templates/policies/workflow-policies.md.tmpl` + `.github/policies/workflow-policies.md`) plus `.gsd/harness-manifest.yaml` checksums with an ordered, 1..3-level `escalation.chain` dispatchability fallback under `stage.escalation` and `ship.escalation`.

---

## 2. P-021 C5/C6 Triage & Reconciliation of `238-S` Stage Data-Currency Follow-Ups

Per `_stage.agent.md` Step 1 (`Deferred-Expansion Triage Obligations`, P-021 C5/C6), Stage executed both (A) unconditional duplicate detection across `.backlogit/stash.jsonl` and `.backlogit/archive/stash.jsonl` and (B) mandatory late-identifier reconciliation (`PR #89`, merge commit `014b78734338dca7e1ecb2186255467485e44c11`, closure `PR #90`, closure commit `2880a77`, and residual-risk records in `docs/closure/238-S-231-F-post-merge-closure.md` and `docs/closure/runtime-verification-238-s-2026-11-11.md`) for all eight `238-S` entries below:

| Stash ID | Originating Context & Late Identifiers Recovered | Duplicate Scan Outcome (A) & Late-ID Outcome (B) | Stage Disposition & Reconciled Artifact(s) |
|---|---|---|---|
| `C425C777` | Task `231.003-T`, Feature `231-F`, Shipment `238-S`, Feature `PR #89` (`014b787`); review thread: `N/A` (threadless local documentation-consistency audit finding recorded in `docs/closure/238-S-231-F-post-merge-closure.md`) | (A) Clean duplicate scan (`0` duplicates). (B) Recovered `PR #89` (`014b787`); `review-thread ID: N/A` stands as truthful terminal record. | **Reconciled & Archived**: Updated `.backlogit/reconcile/238-S-pre-20261111T231425Z.md` to clarify that `observed_revision: 7c458350f02067bbbb688868491b75275151322f` was the committed `HEAD` revision at intake (`2026-11-11T23:14:25Z`), while the member status table reflects the live working-tree `.backlogit/queue/` files immediately after `backlogit shipment claim 238-S` transitioned `238-S`, `231-F`, and `231.001-T`..`231.007-T` to `active`. |
| `E3F687A1` | Task `231.003-T`, Feature `231-F`, Shipment `238-S`, Feature `PR #89` (`014b787`), companion to `stash:70C6BECC`; review thread: `N/A` (threadless audit finding) | (A) Clean duplicate scan (`0` duplicates). (B) Recovered `PR #89` (`014b787`); `review-thread ID: N/A` stands. | **Reconciled & Archived**: Added `## Stage Triage & Current-Contract Note (70C6BECC / E3F687A1)` to `docs/bugs/2026-11-11-ship-upfront-harness-and-checkpoint-restore-bug-report.md` distinguishing the historical pre-`197-S`/`232-S` up-front Step 2 harness and startup Engram behavior from current `main`'s per-task `T1 -> T2 -> T3 -> Claim` loop and startup `ENGRAM_DEGRADED` vs. mid-session previously-bound-substrate rules. |
| `9DCE6DAE` | Task `231.007-T`, Feature `231-F`, Shipment `238-S`, Feature `PR #89` (`014b787`); candidate `CBBF7735` inspected; review thread: `N/A` | (A) Evaluated `DISCOVERY-STATUS: AMBIGUOUS CBBF7735`: `CBBF7735` was an earlier archived task-level note, whereas `9DCE6DAE` is the surviving Stage plan-reconciliation entry (`0` active duplicates). (B) Recovered `PR #89` (`014b787`); `review-thread ID: N/A` stands. | **Reconciled & Archived**: Updated `docs/plans/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan.md` Unit 7 (`231.007-T`) Verification Record so `E1`, `E2`, `E3`, `M1`, and `M2` record `Result: PASS`, matching `.backlogit/archive/231.007-T.md`. |
| `3F04A4C4` | Task `231.009-T`, Feature `231-F`, Shipment `238-S`, Feature `PR #89` (`014b787`); review thread: `N/A` | (A) Clean duplicate scan (`0` duplicates). (B) Recovered `PR #89` (`014b787`); `review-thread ID: N/A` stands. | **Reconciled & Archived**: Updated `.backlogit/archive/231.009-T.md` and the Dependency Graph in `docs/plans/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan.md` so both state `231.009-T` (`U0b`) depends on `231.003-T` (`U3`) and is a prerequisite before `231.004-T` (`U4`). |
| `A503F95D` | Task `231.009-T`, Feature `231-F`, Shipment `238-S`, Feature `PR #89` (`014b787`); review thread: `N/A` | (A) Clean duplicate scan (`0` duplicates). (B) Recovered `PR #89` (`014b787`); `review-thread ID: N/A` stands. | **Reconciled & Archived**: Updated `.backlogit/archive/231-F.md` summary and `references:` list to include `231.008-T`, `231.009-T`, and `231.010-T` along with `stash:3BF63C7A`, `stash:8F30C7A9`, `stash:F9F532F7`, `stash:AC6379EC`, and `stash:7AC860FA`. |
| `C06ED1AE` & `D20DC8E6` | Task `231.005-T`, Feature `231-F`, Shipment `238-S`, Feature `PR #89` (`014b787`, fix commit `f620629d2053bd1dedc8cc52d85581df416c5503`); review thread: `N/A` | (A) `C06ED1AE` explicitly tracks reassessment of `D20DC8E6` after commit `f620629d2053bd1dedc8cc52d85581df416c5503`. (B) Recovered `PR #89` (`014b787`) and commit `f620629d2053bd1dedc8cc52d85581df416c5503`; `review-thread ID: N/A` stands. | **Verified Resolved on `main` & Both Archived**: Verified that commit `f620629d2053bd1dedc8cc52d85581df416c5503` updated `ignoredWalkDir(wsAbs, dirPath)` and `shouldExcludeNestedModuleDir(wsAbs, dirPath)` in `internal/testgraph/testgraph.go` (lines 146–182) with unit tests in `internal/testgraph/testgraph_test.go` so `"references"` is excluded **only** when `filepath.Clean(dirPath) == filepath.Join(filepath.Clean(wsAbs), "references")`, preserving nested `references/` packages in source/test trees. Both `D20DC8E6` and `C06ED1AE` are satisfied and archived. |
| `F7443620` | Task `231.010-T`, Feature `231-F`, Shipment `238-S`, Feature `PR #89` (`014b787`), operator commit `f4a7f3ff6392c8d4111266d7f78abe977fa197e0`, archived `stash:C69F7F35`; review thread: `N/A` | (A) Evaluated `DISCOVERY-STATUS: AMBIGUOUS C69F7F35`: `C69F7F35` was archived during `238-S` after operator commit `f4a7f3ff6392c8d4111266d7f78abe977fa197e0`; `F7443620` is the surviving Stage provenance-publication item (`0` active duplicates). (B) Recovered `PR #89` (`014b787`) and commit `f4a7f3ff6392c8d4111266d7f78abe977fa197e0`; `review-thread ID: N/A` stands. | **Provenance Published & Archived**: Recorded in both this committed deliberation artifact (Section 2.1 below) and `docs/closure/238-S-231-F-post-merge-closure.md` the verifiable Stage and operator disposition of commit `f4a7f3ff6392c8d4111266d7f78abe977fa197e0`. |

### 2.1 Committed Stage & Operator Provenance Attestation for Reference Submodule Gitlink Updates (`F7443620` / `C69F7F35`)

During `238-S` execution on branch `feat/238-s-post-237-s-engine-compatibility-reference` (`PR #89`), the 9 external reference submodules under `references/` (`references/awesome-agents`, `references/awesome-copilot`, `references/hve-core`, `references/mattpocock-eng-skills`, `references/reality-check`, `references/skillopt`, `references/tokenmasterx`, `references/toon`, and `references/waza`) had clean checked-out submodule `HEAD` commits that were ahead of the superproject's `160000` index gitlinks (`stash:C69F7F35`).

1. **Operator Disposition (`f4a7f3ff6392c8d4111266d7f78abe977fa197e0`)**: The repository operator (`Derek Williams <software.salt@gmail.com>`) explicitly authored and committed `f4a7f3ff6392c8d4111266d7f78abe977fa197e0` (`References updates`, `2026-11-12T23:00:21-08:00`) updating the 9 `references/*` superproject gitlink entries to match their clean checked-out submodule commits, without modifying any file inside any foreign submodule worktree.
2. **Engine Hardening (`231.010-T` / `7AC860FA`)**: In addition, task `231.010-T` implemented `GitlinkWorktreeFingerprint` in `internal/docsonlycheck/docsonlycheck.go` so `gsd harness docs-only-check` deterministically fingerprints clean submodule checkouts without failing closed when a submodule's checked-out commit differs from the index gitlink.
3. **Committed Traceability**: Both `f4a7f3ff6392c8d4111266d7f78abe977fa197e0` and `231.010-T` merged to `main` in `PR #89` (`014b78734338dca7e1ecb2186255467485e44c11`). This section and the corresponding table row in `docs/closure/238-S-231-F-post-merge-closure.md` provide the permanent, committed git-tracked provenance record requested by `stash:F7443620` (superseding the gitignored local task log `.backlogit/logs/231.007-T.jsonl`).

---

## 3. Technical Design Decisions for Feature `232-F` (`239-S`)

### D-S2.1: `ART-02` Plan & Work-Item Soundness Linter (`internal/detectors/art/art02.go`)

- **Scope & Day-One Zero Blast Radius (`031-DL` S2 invariant)**:
  `ART-02` (`DetectorIDART02 = "ART-02"`, `Version = "1.0.0"`, `Domain = "artifact_hygiene"`, `Category = "artifact_hygiene"`, `TargetGlobs = []string{".backlogit/queue/*-T.md", ".backlog/queue/*-T.md"}`) inspects active/queued task work items in `.backlogit/queue/*-T.md` and `.backlog/queue/*-T.md` (or explicit `ctx.TargetFiles` matching `*-T.md` inside a `queue` directory, never archived items in `.backlogit/archive/`).
- **Four Deterministic Soundness Checks**:
  1. **Task-Width Budget & Backtick Formatting (`ART-02/width-budget`, `ART-02/file-budget-format`)**:
     - Parses `## File Budget` bullets (`- ...` or `* ...`).
     - Default max files per task is `3` (overridable via `ctx.DetectorMetadata["max_files_per_task"]`). Emits a `high`-severity finding if `len(bullets) > maxFiles` or `len(bullets) == 0`.
     - Emits a `medium`-severity finding if any bullet in `## File Budget` does not wrap its path in backticks (`` - `<path>` ``).
  2. **Verification Surface & Acceptance Criteria (`ART-02/missing-harness-surface`, `ART-02/missing-acceptance-criteria`)**:
     - Verifies YAML frontmatter `labels` contains `harness-surface:harness-architect` or `harness-surface:none`.
     - Verifies `## Acceptance Criteria` section is present and non-empty.
  3. **Dependency & Reference Consistency (`ART-02/unresolved-parent`, `ART-02/unresolved-dependency`, `ART-02/dependency-cycle`, `ART-02/unresolved-reference`)**:
     - Verifies `parent_id` exists in `queue/` or `archive/`.
     - Verifies each ID in `dependencies` exists in `queue/` or `archive/`, and runs full directed-graph cycle detection (3-color DFS across all queued/active backlog items in the workspace so self-cycles `A -> A`, 2-node reciprocal cycles `A <-> B`, and multi-node cycles `A -> B -> C -> A` are all detected). When `ctx.TargetFiles` is non-empty, `ART-02` still loads the full queued/active dependency graph from the backlog root to traverse multi-hop paths across all queued nodes, while filtering emitted findings to cycles/items that touch at least one target file.
     - Verifies each repo-relative path in `references` (skipping `stash:*`, `pr:*`, `commit:*`, `http://*`, `https://*` tokens) resolves on disk under `ctx.WorkspaceRoot`.
  4. **Sibling Title Deduplication (`ART-02/duplicate-sibling-title`)**:
     - Across queued tasks sharing the same non-empty `parent_id`, detects normalized duplicate `title` strings and emits a `medium`-severity finding.
- **Registry & CLI Wiring (`232.002-T`)**:
  `art.Register(reg)` in `internal/detectors/art/art01.go` registers both `Entry()` (`ART-01`) and `EntryART02()` (`ART-02`), so `gsd gate pre-review --base <ref> --json` in `internal/cli/cli.go` automatically runs both `ART-01` and `ART-02`.

### D-R2.1: Ordered `escalation.chain` in `internal/modelrouting/` (`040-DL` Decision `D7`)

- **Syntax & Bounds**:
  Under `model_routing.<role>.escalation` (`stage.escalation` or `ship.escalation`), operators may declare `chain`: a YAML sequence of `1..3` route-override mappings:
  ```yaml
  model_routing:
    stage:
      escalation:
        chain:
          - route: architect
          - model_family: claude-sonnet-5.5
            model_provider: anthropic
            reasoning_effort: high
  ```
- **Fail-Closed Validation & Extended H2 Ambiguity Guard**:
  1. `max_cycles` under any escalation block fails closed with `ROUTING_ESCALATION_CHAIN_INVALID` (P-013.6 authority-preservation invariant: escalation is analysis-only).
  2. `chain` declared alongside direct escalation fields (`model_family`, `model_provider`, `reasoning_effort`, `context_tier`) on the same `<role>.escalation` mapping fails closed with `AMBIGUOUS_ESCALATION_CONFIG`.
  3. `chain` declared on any `<role>.escalation` alongside a non-empty legacy flat `model_routing.escalation` fails closed with `AMBIGUOUS_ESCALATION_CONFIG` (`IsEscalationAmbiguous` extended).
  4. Non-slice `chain`, empty `chain` (`len == 0`), `len(chain) > 3`, non-mapping level entry, unknown keys on a level entry, or a level entry declaring neither `route` nor any of `model_family`/`model_provider`/`reasoning_effort` fails closed with `ROUTING_ESCALATION_CHAIN_INVALID`.
  5. `ModelRoutingKnownKeys` in `internal/modelrouting/resolver.go` includes `"unavailable_routes": true` and `"unavailable_families": true`; if present under `model_routing`, each must be a sequence of non-empty strings or `ValidateEscalationChain` fails closed with `ROUTING_ESCALATION_CHAIN_INVALID`.
- **Dispatchability, Runtime `--unavailable` Advancement & Same-Route Selection**:
  - For each level `i` in `0..len(chain)-1`, resolve `(model_family, model_provider, reasoning_effort, context_tier)` via:
    * when `route` is set: level field override (`<role>.escalation.chain[<i>].<field>`) -> catalog route delta (`routes.<name>.<field>`) -> catalog route's base tier (`<tier>.<field>`) -> `tier3` fallback;
    * when `route` is unset: level field (`<role>.escalation.chain[<i>].<field>`) -> `tier3` fallback (`tier3.<field>`), and `context_tier` -> `tier3.context_tier` -> `"default"`.
  - **Config-declared and runtime unavailability**: Skip level `i` if its `route` name appears in `model_routing.unavailable_routes` or its resolved `model_family` appears in `model_routing.unavailable_families`. Unavailability comes from two merged sources:
    1. **Workspace config (`schema_version: "1.4.0"`)**: optional `model_routing.unavailable_routes` and `model_routing.unavailable_families` string arrays in `.gsd/config.yaml`.
    2. **CLI runtime flag (`--unavailable <family_or_route>`)**: `gsd routing resolve` (`runRouting` / `buildRoutingDocument` in `internal/cli/cli.go`) accepts repeatable or comma-separated `--unavailable <family_or_route>` flags and merges those tokens into `model_routing.unavailable_routes` and `model_routing.unavailable_families` *after* schema validation of `.gsd/config.yaml` before calling `modelrouting.ResolveSite` (exercised end-to-end via the public CLI entry point `Run([]string{"routing", "resolve", ...})` in `TestRoutingResolveEscalationChainUnavailableConfigAndCLIFlag` in `internal/cli/cli_test.go`).
    3. **Deterministic agent advancement & immediate chain-free exhaustion on dispatchability failure**: when the acting agent (`_stage.agent.md` or `_ship.agent.md`) invokes `gsd routing resolve --workspace . --site <role> --kind escalation --json` and the runtime cannot dispatch the returned `model_family`, the agent re-invokes `gsd routing resolve --workspace . --site <role> --kind escalation --unavailable <failed_family> --json` (accumulating `--unavailable` flags across consecutive dispatchability failures without ever re-executing the failed work operation). When `<role>.escalation.chain` is configured, this advances deterministically to the next dispatchable level in `<role>.escalation.chain` until a dispatchable route is selected or all chain levels are exhausted (`ESCALATION_DEGRADED: route-unavailable` / `ESCALATION_DEGRADED: same-route`). When a **chain-free** escalation route (direct nested `<role>.escalation`, legacy flat `model_routing.escalation`, or `tier3` fallback) has its resolved `model_family` in `unavailable_families` (or `unavailable_routes`), `resolveEscalation` in `internal/modelrouting/resolver.go` immediately records `Degraded: ["ESCALATION_DEGRADED: chain-exhausted"]` so `gsd routing resolve --kind escalation --unavailable <failed_family>` on a chain-free config immediately exits `1` (`exit_code: 1`) with `ESCALATION_DEGRADED: chain-exhausted` and the consumer halts immediately to the operator instead of retrying in a loop.
  - Skip level `i` if its `(model_family, model_provider, reasoning_effort)` tuple equals the acting role's own resolved route tuple (when the role is configured or installed) OR equals an earlier skipped level's tuple.
  - Select the first level that is both dispatchable and not a same-route no-op (`source = "nested_chain"`).
  - If all chain levels are skipped, return the final level's resolved values with `Degraded` containing `"ESCALATION_DEGRADED: same-route"` (or `"ESCALATION_DEGRADED: route-unavailable"` when skipped due to unavailability); on a chain-free escalation route whose resolved `model_family` is in `unavailable_families` (or `unavailable_routes`), immediately return `Degraded: ["ESCALATION_DEGRADED: chain-exhausted"]`.

### D-R2.2: Schema 1.4.0 Mirror & Root Schema Alignment (`232.004-T`, `232.005-T`)

- Publish `schemas/harness-config/1.4.0.schema.json` as a new versioned mirror while keeping `schemas/harness-config/1.3.0.schema.json` byte-identical and chain-free (pinned by SHA-256 `9de9ffa9b439c0d885b84c2ef2cb10e96c034c74f97745e979dce463f911d0f8`).
- Add optional `unavailable_routes` and `unavailable_families` (`type: "array"`, `items: {type: "string", minLength: 1}`) to `model_routing.properties` in both `schemas/harness-config/1.4.0.schema.json` and root `schemas/harness-config.schema.json`, gated to `schema_version: "1.4.0"` alongside `stage.escalation.chain` and `ship.escalation.chain` (while `1.3.0.schema.json` remains immutable and rejects them), and validate them in `CheckModelRoutingEscalationConfig` in `internal/verifyworkspace/verify.go`.
- Register `"1.4.0"` in `SchemaContracts["config"].KnownVersions` in `internal/schemacontracts/schemacontracts.go` while preserving `CurrentVersion: "1.3.0"` (and treating both `"1.3.0"` and `"1.4.0"` as `status: "current"` in `SummarizeSchemaContract`) so `.gsd/config.yaml` (`schema_version: "1.3.0"` without `escalation.chain`) remains valid and warning-free against `schemas/harness-config/1.3.0.schema.json`.
- Require `schema_version: "1.4.0"` whenever `escalation.chain`, `unavailable_routes`, or `unavailable_families` is used in `.gsd/config.yaml`: `schemas/harness-config/1.4.0.schema.json` and the root `schemas/harness-config.schema.json` enforce that `stage.escalation.chain`, `ship.escalation.chain`, `model_routing.unavailable_routes`, and `model_routing.unavailable_families` are only valid when `schema_version` is `"1.4.0"`, while chain-free `"1.3.0"` configs remain valid under both the root schema and `1.3.0.schema.json`.
- Test the version-selected validation path (`schemacontracts.ReadContractSchemaBytes("config", ...)`) in `232.005-T` (`internal/verifyworkspace/verify_test.go`) and the end-to-end schema-loaded CLI path via `Run([]string{"routing", "resolve", ...})` in `232.002-T` (`internal/cli/cli_test.go`) to verify that `schema_version: "1.4.0"` with `escalation.chain` and `unavailable_routes`/`unavailable_families` passes, runtime `--unavailable` advances across chain levels and immediately returns `ESCALATION_DEGRADED: chain-exhausted` (`exit_code: 1`) on a chain-free config, `schema_version: "1.3.0"` with `escalation.chain` or `unavailable_routes`/`unavailable_families` fails version-selected schema validation, and chain-free `schema_version: "1.3.0"` passes.

### D-R2.3: Strict `<= 3` Files Per Task & Complete Consumer/Policy Coverage (`232.001-T`..`232.010-T`)

To guarantee every task has `<= 3` files in `## File Budget` while covering all escalation-route consumers (`escalation-protocol.instructions.md`, `_stage.agent.md`, `_ship.agent.md`) and P-013.6 policy copies (`workflow-policies.md`) required by `C2EA31FA` (all `10` tasks `232.001-T`..`232.010-T` sized `size: S`, `unsized: 0`, `histogram: {"S": 10}`, `PASS` under `[SC-B1]` / `[SC-B5]`):
- `232.001-T`..`232.005-T` are `harness-surface:harness-architect` Go RED/GREEN tasks (`<= 3` files each) covering `ART-02`, `art.Register` / `gsd gate pre-review` + `gsd routing resolve --unavailable` CLI wiring in `runRouting` / `buildRoutingDocument` and schema-loaded regression tests via `Run([]string{"routing", "resolve", ...})` (`232.002-T`, depending on `232.001-T`, `232.003-T`, `232.004-T`), `internal/modelrouting/resolver.go` (`232.003-T`), `schemas/harness-config/1.4.0.schema.json` + `internal/schemacontracts/` (`232.004-T`), and `schemas/harness-config.schema.json` + `internal/verifyworkspace/` (`232.005-T`).
- `232.006-T`..`232.009-T` are four atomic 3-file non-docs `harness-surface:none` tasks (`<template>.tmpl` + `<installed_mirror>.md` + `.gsd/harness-manifest.yaml` checksum refresh in the same commit) updating `escalation-protocol.instructions.md`, `_stage.agent.md`, `_ship.agent.md`, and `workflow-policies.md` (P-013.6) so all consumers prescribe `gsd routing resolve --workspace . --site <role> --kind escalation [--unavailable <failed_family>] --json` (re-invoking with accumulated `--unavailable <failed_family>` on runtime dispatchability failure without re-executing the failed work operation, advancing across `escalation.chain` levels or immediately halting on `ESCALATION_DEGRADED: chain-exhausted` when a chain-free route's family is unavailable) and the documented fallback (`<role>.escalation.chain` -> direct `<role>.escalation` -> legacy flat `escalation` -> `tier3`).
- `232.010-T` (`2` files: `internal/verifyworkspace/verify.go` + `internal/verifyworkspace/contracts_test.go`, `labels: [harness-surface:harness-architect]`) adds `CheckEscalationChainDirectiveParity` and `TestEscalationChainDirectiveParity` verifying all 4 template+mirror pairs (including `escalation.chain`, `gsd routing resolve`, `--unavailable`, `ESCALATION_DEGRADED: chain-exhausted`, `AMBIGUOUS_ESCALATION_CONFIG`, and `ROUTING_ESCALATION_CHAIN_INVALID`) and their `.gsd/harness-manifest.yaml` LF-normalized SHA-256 checksums.
