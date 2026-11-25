---
title: "4-Wave Implementation Plan: GSD Stage & Ship Workflow Refactor, TokenMasterX Economics, TOON Serialization & One-Session-Per-Shipment"
description: "Authoritative 4-wave GSD implementation plan (revision 3) delivering DAG-only inner-loop testing, per-task rubber-duck + cycle-end Adversarial reviews, combined/split PR modes, native Go TOON + TokenMasterX output shaping, one-session-per-shipment leases + coarse CLI workflow composites, and STE-Pro-Max prompt diet + testdrive pack registration."
doc_type: plan
source: "docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md"
date: "2026-11-24"
plan_id: "stage-ship-workflow-and-reference-integration"
artifact_version: 3
revision: 3
plan_revision: 3
plan_review_cycles: 0
status: "draft"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
deliberation_path: "docs/decisions/2026-11-24-stage-ship-workflow-and-reference-integration-deliberation.md"
spec_path: "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
stash_entries:
  - "947C9FD0"
  - "E547CB70"
compound_refs:
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
---

# 4-Wave Implementation Plan: GSD Stage & Ship Workflow Refactor, TokenMasterX Economics, TOON Serialization & One-Session-Per-Shipment

## Problem Frame & Cross-Workspace Boundary

GSD's current Stage, Ship, and Orchestrator workflows incur severe AI Compute (`AIC`) and wall-clock amplification due to:

1. **Redundant full-suite test executions** inside `build-feature`, per-task validation, and wave boundaries (`4–5` runs of `go test ./...` per shipment instead of `1` pre-PR run), compounded by `internal/testgraph/testgraph.go` ignoring `templates/`, `schemas/`, and `.github/` contract-test impact edges.
2. **Over-invoked multi-persona and 4-model `Adversarial Review` passes** after minor edits and individual micro-tasks (`35–55+` subagent spawns/shipment) instead of running a fast per-task `rubber-duck` micro-review and reserving full `Adversarial Review` strictly for the **end of a full Stage cycle** and the **end of a full Ship cycle**.
3. **Inflexible 3-PR topology** (`_orchestrator.agent.md` Step 1.5 forcing a separate `chore/stage-*` PR to `main` + `feat/*` PR + `post-merge/*` closure PR) with no customer-friendly option to run a **combined Stage + Ship single PR** (`workflow.pr_mode: "combined"`) alongside an explicit **split Stage PR -> Ship PR** mode (`workflow.pr_mode: "split"`).
4. **High per-turn token overhead and prompt-cache pressure**: always-loaded `applyTo: '**'` reference catalogs, wide MCP tool lists on leaf agents, verbose JSON payloads where `TOON` (`references/toon`) saves `40–55%` tokens, unshaped `go test`/search outputs (`references/tokenmasterx`), and no `AKV`-style (`references/akv`) task-boundary tool-trace eviction.
5. **No machine-enforced one-session-per-shipment contract or coarse CLI step bundlers**: multi-shipment runs risk chaining shipments in a bloated session, while `6–10` sequential gate calls per task waste full-transcript LLM turns.

### Explicit Three-Workspace Boundary (`GSD` vs `intercom` vs `testdrive`)

* **Inside `GSD` (This 4-Wave Plan — `14` Units across Waves 1–4)**: Portable Go inner gates, `gsd test-graph` DAG engine, Schema `1.5.0` (`combined`/`split` PR modes), unified Stage/Ship/Orchestrator templates, native Go `TOON` (`internal/toon`), `TokenMasterX` output shaper/brief/`tokenomics`, `gsd session` lease, coarse `gsd workflow` CLI bundlers, `Verus`-inspired 3-step localized repair prompt, `STE-Pro-Max` prompt diet + `SkillC` gate, and `.bin/testdrive(.exe)` capability-pack registration.
* **Sibling `intercom` Workspace (gitignored local transfer spec `docs/scratch/2026-11-24-intercom-conductor-sdk-workflow-engine-product-spec.md`, not committed to GSD)**: Houses the outer `Conductor` declarative workflow engine over `github.com/github/copilot-sdk/go`, physical session lifecycle, and BubbleTea Fleet TUI + remote WebSocket human gates, invoking `gsd.exe` as zero-LLM `script` steps.
* **Sibling `testdrive` Workspace (`github.com/softwaresalt/testdrive`)**: Houses the standalone Go clean-room port of `Reality Check` (`.bin/testdrive(.exe)`), avoiding Python version collisions in consumer repos.
* **Maintainer-Only Offline R&D (Outside Core 4 Waves)**: `.bin/waza(.exe)` + `SkillOpt-Sleep` offline evaluations run upstream by GSD maintainers only and are never installed into consumer workspaces.

---

## Bootstrap Execution Rule (`_Orchestrator` Milestone Handoff)

* **Wave 1 (`feat/agent-workflow-refactor`) — Operate OUTSIDE `_Orchestrator`**: Current `_Orchestrator` and `pipeline-topology` enforce the legacy multi-PR gate (`STAGING_GATE_FAIL` without a separate Stage PR on `origin/main` and `P-011` clean-`main` branch creation). Build and merge **Wave 1** directly on `feat/agent-workflow-refactor` outside `_Orchestrator`, applying the new discipline manually (DAG/package tests + `rubber-duck` per unit, then `1` full `go test ./...` + `1` `Adversarial Review` pre-PR).
* **Waves 2, 3 & 4 — Switch INTO the Refactored `_Orchestrator` (`workflow.pr_mode: "combined"`)**: Once Wave 1 merges to `main`, run Waves 2, 3, and 4 through the newly refactored `_Orchestrator` to dogfood single-PR Stage+Ship execution end-to-end.

---

## Requirements Trace

| Requirement / Check | Source | Target Wave & Units | Verification (`saw_red` -> `green_after_red`) |
|---|---|---|---|
| `R-TEST-DAG` / `AC1`, `AC2` | Spec §3.1 (`a`, `d`), `D1`, `D2` | **Wave 1 (`U1.1`, `U1.5`)** | `go test -count=1 ./internal/testgraph/... -run TestArtifactEdgesAndDAGInnerLoop` & `TestShipSingleFullRegressionAndRubberDuckLoop` |
| `R-REVIEW-CADENCE` / `AC2`, `AC3` | Spec §3.2 (`b`, `c`), `D3`, `947C9FD0` `R4` | **Wave 1 (`U1.4`, `U1.5`)** | `go test -count=1 ./internal/verifyworkspace/... -run "TestStageEndOfCycleAdversarialReviewContract\|TestShipSingleFullRegressionAndRubberDuckLoop"` |
| `R-PR-MODES` / `AC4` | Spec §3.3 (`e`), `D4` | **Wave 1 (`U1.2`, `U1.3`, `U1.4`)** | `go test -count=1 ./internal/gates/... ./internal/schemacontracts/... -run TestWorkflowPRModeSplitAndCombined` |
| `R-SEMANTIC-BRANCHES` / `AC11` | Spec §3.3.1, `D13` (`P-011` / Rule `V13`) | **Wave 1 (`U1.3`, `U1.4`, `U1.5`)** | `go test -count=1 ./internal/gates/... ./internal/detectors/art/... -run TestBranchRejectsBacklogArtifactIDs` |
| `R-TOON` / `AC5`, `AC6` | Spec §3.5 (`g`), `D6` (`references/toon`) | **Wave 2 (`U2.1`, `U2.2`)** | `go test -count=1 ./internal/toon/... ./internal/cli/... -run TestCLITOONFormatProjections` |
| `R-TOKENMASTERX` / `AC8`, `AC9`, `AC10` | Spec §3.4 (`f`), `D5`, `D9` (`tokenmasterx`, `akv`) | **Wave 2 (`U2.3`)**, **Wave 3 (`U3.1`, `U3.3`)**, **Wave 4 (`U4.1`, `U4.2`)** | `go test -count=1 ./internal/outputshape/... ./internal/tokenomics/... ./internal/verifyworkspace/...` |
| `R-SESSION-ISOLATION` / `AC7` | Spec §3.6 (`g`), `D7` (`conductor`, `waza`) | **Wave 3 (`U3.1`, `U3.2`)** | `go test -count=1 ./internal/session/... ./internal/cli/... -run TestOneSessionPerShipmentLease` |
| `R-FOUNDATION-CARRY` (`947C9FD0` `R1`, `R2`, `R5`, `R6`) | Spec §4, `D11` | **Wave 1 (`U1.2`, `U1.4`, `U1.5`)**, **Wave 3 (`U3.1`, `U3.2`)** | `go test -count=1 ./internal/modelrouting/... ./internal/gates/... ./internal/shipmentclose/...` |
| `R-REF-ECOSYSTEM` (`Verus` pattern, `STE`/`SkillC`, `testdrive` pack) | Spec §3.7 (`g`), `D8`, `D10` | **Wave 1 (`U1.5`)**, **Wave 3 (`U3.2`, `U3.3`)**, **Wave 4 (`U4.1`–`U4.3`)** | `go test -count=1 ./internal/gates/... ./internal/verifyworkspace/...` & `gsd verify-workspace --gsd-home .` |

---

## Implementation Units (4 Shippable GSD Waves)

### Wave 1: Core Workflow Refactor, Schema `1.5.0` (`combined`/`split` PRs), Artifact-Aware `gsd test-graph` & Two-Speed Reviews

*(Immediate `~65–75%` wall-clock & AIC reduction; unlocks refactored `_Orchestrator` for Waves 2–4.)*

#### Unit `U1.1`: Extend `internal/testgraph` with Declarative `artifact_edges` & `--since <sha>` Incremental Selection

* **Files Affected (3 files)**:
  * `internal/testgraph/testgraph.go`
  * `internal/testgraph/testgraph_test.go`
  * `internal/cli/cli.go` (test-graph `--since <sha>` flag wiring)
* **Changes**:
  * Add `ArtifactEdge` glob-to-package rules (`templates/**`, `.github/**` -> `./internal/verifyworkspace`, `./internal/frontmatter`; `schemas/**` -> `./internal/schemacontracts`, `./internal/jsonschema`) and custom `.gsd/config.yaml` `test_graph.artifact_edges`.
  * Narrow `globalTriggerFiles` so `.gsd/config.yaml` runs targeted config/routing/verifyworkspace tests rather than triggering `FullSuiteFallback`; add `--since <sha>` to compute per-task touched files and emit impacted package paths for scoped `go vet`/`gofmt`.
* **Verification (`test-first`)**: `AC1` — `go test -count=1 ./internal/testgraph/... ./internal/cli/... -run "TestArtifactEdgesAndDAGInnerLoop\|TestTestGraph"`.

#### Unit `U1.2`: Bump `harness-config.schema.json` to `1.5.0` (`workflow.pr_mode`, Tier 2 `ship` Default & Mechanical Batch Sizing)

* **Files Affected (3 files)**:
  * `schemas/harness-config.schema.json`
  * `internal/schemacontracts/schemacontracts.go`
  * `internal/schemacontracts/schemacontracts_test.go`
* **Changes**:
  * Add conditional `1.5.0` schema support (preserving `1.3.0` and `1.4.0` compatibility) for `workflow.pr_mode` (`"combined" | "split"`, default `"combined"`), `workflow.enforce_session_per_shipment` (`true`), `workflow.output_format_llm` (`"toon" | "json"`), `test_graph.artifact_edges`, and `model_routing.ship` Tier 2 (`medium` / `default`) scaffolding defaults + `cost_override_acknowledged` (`947C9FD0` `R1`).
* **Verification (`test-first`)**: `AC4` — `go test -count=1 ./internal/schemacontracts/...`.

#### Unit `U1.3`: Update `branch.go`, `topology.go` & `sizing.go` for Semantic-Only Branch Names (`V13`), `combined`/`split` PR Modes & Mechanical Batches

* **Files Affected (4 files — cohesive `internal/gates` + `art` gate unit)**:
  * `internal/gates/branch.go` & `internal/gates/branch_test.go`
  * `internal/gates/topology.go` & `internal/gates/sizing.go`
* **Changes**:
  * **Hardened Semantic-Only Branch Naming (`R-SEMANTIC-BRANCHES` / `D13` / Rule `V13`)**: In `internal/gates/branch.go`, reject any branch short name or `custom_fields.implementation_branch` containing WIT/backlogit artifact IDs (`-S`, `-F`, `-T`, `-ST`, `-DL`, `-C`, `-B`, `-E`, `-SP`, or `chore/stage-<id>`) with `BRANCH_CONTAINS_BACKLOG_ID`; strip artifact tokens from `s.Title` in `titleAliasBranches`, drop the `s.ID` (`feat/247-s`) fallback, and remove `hasAliasOwnerPrefix` (`feat/<id>-*`) so all branch slugs (`feat/{capability_slug}`, `plan/{capability_slug}`, `post-merge/{capability_slug}`) stay 100% human/customer-meaningful while binding to shipments via `custom_fields.implementation_branch`.
  * Teach `pipeline-topology` (`pre_claim` and `lifecycle`) to enforce `origin/main` shipment manifest presence when `workflow.pr_mode == "split"`, while admitting same-branch Stage->Ship handoff on `feat/{capability_slug}` (cleanly branched from `origin/main` with committed Stage plan + `PASS` review manifest) when `workflow.pr_mode == "combined"`.
  * Teach `gsd gate size` (`sizing.go`) to score `batch_homogeneity: mechanical` tasks (`complexity: trivial | low`, up to `25` same-domain files) as `S`/`M` (`947C9FD0` `R2.3`).
* **Verification (`test-first`)**: `AC4`, `AC11` — `go test -count=1 ./internal/gates/... -run "TestBranchRejectsBacklogArtifactIDs\|TestWorkflowPRModeSplitAndCombined\|TestSize"`.

#### Unit `U1.4`: Refactor `_orchestrator`, `_stage`, `workflow-policies` & `gsd-dark-mode` Templates + Dogfood Mirrors

* **Files Affected (Homogeneous Template+Mirror Pair Batch — 8 files)**:
  * `templates/agents/_orchestrator.agent.md.tmpl` & `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl` & `.github/agents/_stage.agent.md`
  * `templates/policies/workflow-policies.md.tmpl` & `.github/policies/workflow-policies.md`
  * `templates/skills/gsd-dark-mode/SKILL.md.tmpl` & `.github/skills/gsd-dark-mode/SKILL.md`
* **Changes**:
  * **Orchestrator & Policy `P-011`**: Harden `P-011` to forbid backlogit artifact IDs in all branch slugs (`BRANCH_CONTAINS_BACKLOG_ID`); branch Step 1.5 on `workflow.pr_mode` (`combined` hands `feat/{capability_slug}` directly to a fresh Ship session for one unified PR; `split` publishes semantic `plan/{capability_slug}` Plan PR — replacing legacy `chore/stage-{shipment_id}` — awaits merge, and spawns a fresh Ship session on `feat/{capability_slug}`).
  * **Stage & `gsd-dark-mode`**: Require Stage to populate clean semantic `custom_fields.implementation_branch: "feat/{capability_slug}"` at shipment assembly, use `ART-02` (`< 5s`) + `rubber-duck` on intermediate drafts, group mechanical changes up to `25` files into `1–2` tasks (`R2`), and run **full `Adversarial Review` once at the end of the Stage cycle**.
* **Verification (`characterization-first`)**: `AC3`, `AC11` — `go test -count=1 ./internal/verifyworkspace/... -run TestStageEndOfCycleAdversarialReviewContract`.

#### Unit `U1.5`: Unify & Refactor `_ship` + Supporting Skills (`build-feature`, `impl-plan`, `harvest`, `review`, `plan-review`, `pr-lifecycle`) + Manifest

* **Files Affected (Homogeneous Skill/Agent Template+Mirror Batch + Contract Test + Manifest)**:
  * `templates/agents/_ship.agent.md.tmpl` & `.github/agents/_ship.agent.md`
  * `templates/skills/{build-feature,impl-plan,harvest,review,plan-review,pr-lifecycle}/SKILL.md.tmpl` & `.github/skills/{build-feature,impl-plan,harvest,review,plan-review,pr-lifecycle}/SKILL.md`
  * `internal/verifyworkspace/workflow_refactor_contract_test.go` & `.gsd/harness-manifest.yaml`
* **Changes**:
  * Unify `_ship` template and dogfood mirror onto the canonical 6-step lifecycle (`D12`): **DAG-only `gsd test-graph run` per task/wave** (zero mid-loop full test suites), **fast per-task `rubber-duck` micro-review** (`<= 2,400t`), **1x unfiltered `{{TEST_COMMAND}}` at Pre-PR**, **1x End-of-Ship `Adversarial Review`** pre-PR, docs-only persona pruning (`R4.2`), semantic-only `post-merge/{capability_slug}` / `plan/*` branch patterns in `_ship` and `pr-lifecycle` (`R-SEMANTIC-BRANCHES`), and mechanical closure zero-LLM-review fast-path (`R5.1`).
  * Embed the **`Verus Proof Synthesis` (`AutoVerus`/`VeruSAGE`) 3-step localized error-span repair pattern** (*Extract Failing Span -> Targeted Hypothesis -> Minimal Span Repair*) into `build-feature` while removing its post-loop unfiltered test run; refresh all LF SHA-256 checksums in `.gsd/harness-manifest.yaml`.
* **Verification (`test-first`)**: `AC2`, `AC11` — `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/...` and `go run ./cmd/gsd verify-workspace --workspace . --gsd-home . --json`.

---

### Wave 2: Native Go `TOON` Serialization (`references/toon`) & `TokenMasterX` Output Shaper (`references/tokenmasterx`)

#### Unit `U2.1`: Implement Zero-Dependency Go `TOON` Encoder/Decoder (`internal/toon`, SPEC v4.4)

* **Files Affected (3 files)**:
  * `internal/toon/toon.go`
  * `internal/toon/uniformity.go`
  * `internal/toon/toon_test.go`
* **Changes**:
  * Implement lossless JSON-model -> TOON encoding in pure Go stdlib: (1) inline primitive arrays (`tags[3]: a,b,c`), (2) uniform tabular arrays (`items[N]{f1,f2,nested{a,b}}:`), (3) keyed tabular maps (`nodes[N:]{dir,has_tests}:`), and (4) shape-adaptive uniformity guard (`uniformity >= 0.60` and `depth <= 4`; automatic compact-JSON fallback on irregular subtrees).
* **Verification (`test-first`)**: `AC5` — `go test -count=1 ./internal/toon/...` verifying round-trip losslessness and `>= 35%` token/byte reduction on real `.backlogit/stash.jsonl` and `dag-readiness` fixtures.

#### Unit `U2.2`: Wire `--format toon` Across `gsd` CLI Read Gates, MCP Projections & `gsd format toon` Pipe Adapter

* **Files Affected (3 files)**:
  * `internal/cli/format_output.go`
  * `internal/cli/cli.go`
  * `internal/cli/toon_cli_test.go`
* **Changes**:
  * Add `--format toon|json` to `dag-readiness`, `pipeline-topology`, `pre-review`, `test-graph`, `harness resolve`, `routing resolve`, and `checkpoint scan` (`--json` remains byte-identical for machine callers).
  * Add `gsd format toon` stdin/file converter so `backlogit queue/list/stash --format json | gsd format toon` emits compact TOON tables.
* **Verification (`test-first`)**: `AC6` — `go test -count=1 ./internal/cli/... -run TestCLITOONFormatProjections`.

#### Unit `U2.3`: Implement `TokenMasterX` Cache-Safe One-Shot Output Shaper (`internal/outputshape`)

* **Files Affected (2 files)**:
  * `internal/outputshape/shaper.go`
  * `internal/outputshape/shaper_test.go`
* **Changes**:
  * Implement deterministic one-shot output folding (`Shaping.guard_never_expands`, `Folds.unfold_foldSearchChecked`, `NavCap <= 2,400 tokens`): collapse passing `go test` packages to 1 summary line while preserving full failing test blocks, spilling raw output to `.gsd/runtime/logs/<hash>.log` only on truncation, and guaranteeing `len(shaped) <= len(raw)`.
* **Verification (`test-first`)**: `AC8` — `go test -count=1 ./internal/outputshape/...`.

---

### Wave 3: `gsd session` One-Session-Per-Shipment Lease, Coarse CLI Composites (`gsd workflow`), `AKV` Digests & `gsd tokenomics`

#### Unit `U3.1`: Implement `internal/session` Exclusive Lease, `Waza` Attempt Lineage, `<= 320t` Brief & Capability-Health Cache

* **Files Affected (3 files)**:
  * `internal/session/lease.go`
  * `internal/session/brief.go`
  * `internal/session/lease_test.go`
* **Changes**:
  * Persist atomic session leases at `.gsd/runtime/sessions/{shipment_id}.json`: enforce `1 Shipment == 1 Fresh Session` (`SESSION_ALREADY_ACTIVE` on live concurrent PID; `MULTI_SHIPMENT_SESSION_REUSE` on cross-shipment session reuse; `Waza`-style `attempt++` lineage on guarded checkpoint `Resume`).
  * Emit deterministic `<= 320`-token `.gsd/runtime/shipment-brief.md` **only** on `attempt == 1` (skipping on `Resume` to preserve provider prompt cache) and persist `.gsd/runtime/capability-health.json` TTL cache (`947C9FD0` `R6.1`).
* **Verification (`test-first`)**: `AC7`, `AC9` — `go test -count=1 ./internal/session/...`.

#### Unit `U3.2`: Coarse-Grained Deterministic CLI Composites (`gsd workflow task-finish / pre-pr`, `gsd shipment close-bundle` & `compact-context --check`)

* **Files Affected (3 files)**:
  * `internal/shipmentclose/close_bundle.go`
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * Collapse `6–30` sequential LLM orchestration turns into single deterministic Go CLI composites usable both by standalone CLI agents and as zero-LLM `script` steps by `intercom`'s Conductor engine:
    * `gsd workflow task-finish` (`leaf-diff` -> `line-endings` -> `test-graph run` -> `AKV` `.toon` task digest write -> state receipt),
    * `gsd workflow pre-pr` (verify all task `rubber-duck` receipts -> `1x` unfiltered test suite -> state receipt), and
    * `gsd shipment close-bundle` + `gsd compact-context --check` (`947C9FD0` `R5.2` & `R6.2`, `< 15s` deterministic post-merge closure + `gsd session release`).
* **Verification (`test-first`)**: `go test -count=1 ./internal/cli/... ./internal/shipmentclose/... -run "TestWorkflowComposite\|TestCloseBundle"`.

#### Unit `U3.3`: Zero-Token `gsd tokenomics` Ledger & `Waza` Package Test-Duration TSV Exporter

* **Files Affected (3 files)**:
  * `internal/tokenomics/ledger.go`
  * `internal/tokenomics/ledger_test.go`
  * `internal/cli/session_tokenomics_cmd.go`
* **Changes**:
  * Wire `gsd session` and `gsd tokenomics [--shipment <id>] [--format toon|table|json]`: aggregate session + telemetry records using `Waza`'s single-count session billing rule (`input_tokens`, `cache_read_tokens`, `cache_hit_pct`, `output_tokens`, `aic_cost`, TOON/shaping savings) in `0` LLM calls, and export `P50`/`P90`/`P99` package duration TSVs feeding `gsd test-graph`.
* **Verification (`test-first`)**: `AC9` — `go test -count=1 ./internal/tokenomics/... ./internal/cli/... -run TestTokenomicsReportAndShipmentBrief`.

---

### Wave 4: `STE-Pro-Max` Static Prompt Diet, `--lean` Role Tool Lists, `SkillC` Evidence Gate & `testdrive` Pack Slot

#### Unit `U4.1`: Scope Cold Reference Instructions Out of Global `applyTo: '**'` & Enforce Prefix-Cache Stability

* **Files Affected (Homogeneous Instruction Template+Mirror Batch)**:
  * `templates/instructions/{backlogit-sql-schema,backlogit-yaml-header-tooling,agent-engram,kbdb,capability-pack-enforcement}.instructions.md.tmpl`
  * `.github/instructions/{backlogit-sql-schema,backlogit-yaml-header-tooling,agent-engram,kbdb,capability-pack-enforcement}.instructions.md`
* **Changes**:
  * Narrow `applyTo` on `backlogit-sql-schema` and `backlogit-yaml-header-tooling` from `'**'` to `'.backlogit/**,.backlog/**'` (saving `~4,500` tokens on every non-backlog turn), wire `.gsd/runtime/capability-health.json` `0ms` skip on `DEGRADED`, and strip any volatile header tokens (`Cache.bridge_prefix_stable`).
* **Verification (`test-first`)**: `AC10` — `go test -count=1 ./internal/verifyworkspace/... -run TestStaticPromptTokenBudgetAndPrefixStability`.

#### Unit `U4.2`: `TokenMasterX` `--lean` Agent `tools:` Frontmatter Pruning & `STE-Pro-Max` 35–50% Prose Diet

* **Files Affected**:
  * `templates/agents/{_orchestrator,_stage,_ship}.agent.md.tmpl` & `templates/agents/review/*.agent.md.tmpl`
  * `.github/agents/{_orchestrator,_stage,_ship}.agent.md` & `.github/agents/subagents/*.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Prune agent `tools:` frontmatter to minimal role profiles (`rubber-duck` and review personas strictly read-only; `_Orchestrator` zero edit tools; `_Stage` zero build/merge tools) and rewrite verbose prose in Relaxed Simplified Technical English (`STE-Pro-Max`) targeting `>= 35%` static prompt token reduction while preserving `100%` of machine-checked predicates.
* **Verification**: `AC10` + `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/...`.

#### Unit `U4.3`: `STE-Pro-Max` `SkillC` Pre-Completion Evidence Gate & `testdrive` Capability-Pack Registration

* **Files Affected (3 files + Template/Mirror Pair)**:
  * `internal/gates/skillc_evidence.go` & `internal/gates/skillc_evidence_test.go`
  * `templates/skills/runtime-verification/SKILL.md.tmpl` & `.github/skills/runtime-verification/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Implement `SkillC` automatic pre-completion verification checking that declared task inputs, `test-graph` receipts, `rubber-duck` receipts, and non-empty outputs agree with `HEAD` before task/shipment completion.
  * Register **`testdrive`** (`.bin/testdrive(.exe)` from sibling `github.com/softwaresalt/testdrive`) as an optional GSD capability pack and Primitive 10 `runtime-verification` / `closure-evidence` validator (`gsd_validator_evidence` block), invoked **once post-build** on UI/TUI/web/service shipments.
* **Verification (`test-first`)**: `go test -count=1 ./...` and `go run ./cmd/gsd verify-workspace --workspace . --gsd-home . --json`.

---

## Dependency Graph

```mermaid
graph LR
  subgraph Wave1["Wave 1: Core Workflow, DAG Tests & PR Modes"]
    U11["U1.1: test-graph artifact_edges + --since"]
    U12["U1.2: Schema 1.5.0 (pr_mode, Tier 2 ship)"] --> U13["U1.3: topology pr_mode + mechanical sizing"]
    U13 --> U14["U1.4: _orchestrator + _stage refactor"]
    U11 --> U15["U1.5: _ship + skills (DAG + rubber-duck + 1x Adv + Verus repair)"]
    U14 --> U15
  end

  subgraph Wave2["Wave 2: TOON & Output Shaper"]
    U21["U2.1: internal/toon codec"] --> U22["U2.2: CLI/MCP --format toon"]
    U23["U2.3: internal/outputshape (<=2,400t)"]
  end

  subgraph Wave3["Wave 3: Session Lease, Composites & Tokenomics"]
    U31["U3.1: internal/session lease & <=320t brief"] --> U32["U3.2: gsd workflow composites + close-bundle"]
    U31 --> U33["U3.3: gsd tokenomics + Waza duration TSV"]
  end

  subgraph Wave4["Wave 4: STE Diet, --lean Tools, SkillC & testdrive Pack"]
    U41["U4.1: Scoped applyTo + prefix stability"] --> U42["U4.2: --lean tools + STE 35-50% diet"]
    U42 --> U43["U4.3: SkillC gate + testdrive pack slot"]
  end

  U15 --> U22
  U13 --> U31
  U21 --> U32
  U23 --> U32
  U21 --> U33
  U32 --> U41
```

Zero cycles exist in the unit dependency graph. Once Wave 1 merges, Waves 2, 3, and 4 execute sequentially under the refactored `_Orchestrator` in `combined` single-PR mode.

---

## Decisions and Rationale

1. **4-Wave Scope Boundary (`GSD` Core vs `intercom` SDK Engine vs `testdrive` Binary)**:
   * *Rationale*: Keeps `gsd.exe` pure, fast (`<50ms`), zero-Python, and free of `copilot-sdk/go` or browser/CDP bloat while giving `intercom` physical SDK orchestration and `testdrive` a standalone cross-platform binary.
2. **Front-Load Workflow + DAG Test Refactor into Wave 1 (Outside `_Orchestrator`)**:
   * *Rationale*: Unblocks immediate `65–75%` wall-clock/AIC savings and upgrades `_Orchestrator` + `pipeline-topology` first so Waves 2–4 dogfood the new single-PR workflow.
3. **Per-Task `rubber-duck` + 2x Cycle-End `Adversarial Review` + `Verus` Localized Span Repair**:
   * *Rationale*: Catches logic defects per task at `< 10%` of multi-persona review cost, converges repairs faster via localized error spans, and preserves full multi-model `Adversarial Review` at Stage exit and Ship exit.
4. **TOON as Ephemeral LLM Projection (`--format toon`), JSON/YAML on Disk**:
   * *Rationale*: Preserves 100% compatibility with Git, JSON Schemas, and CI scripts while shrinking structured LLM context payloads by `40–55%`.

---

## Risks and Caveats

* **Risk 1 — Contract-Test Coverage Gap Under DAG-Only Inner Loop**:
  * *Mitigation*: `U1.1` wires `templates/**`, `schemas/**`, and `.github/**` into `testgraph` `artifact_edges`, root manifest changes still trigger fallback, and the single Pre-PR unfiltered `{{TEST_COMMAND}}` acts as a 100% catch-all before `git push`.
* **Risk 2 — Stale Session Lease Blocking Legitimate Recovery**:
  * *Mitigation*: `U3.1` pairs cross-platform `IsProcessAlive(pid)` checks (`230-S`) with guarded `gsd checkpoint create` tokens on `gsd session resume`.
* **Risk 3 — Over-Aggressive STE Compression Dropping Machine-Checked Policy Tokens**:
  * *Mitigation*: `U4.2` runs after Wave 1's `workflow_refactor_contract_test.go` and existing `verifyworkspace`/`frontmatter` parity suites are in place, catching any missing marker immediately.

---

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — bumps `schemas/harness-config.schema.json` to `"1.5.0"`, adds `gsd session`, `gsd workflow`, `gsd tokenomics`, `gsd format toon`, `--format toon` flags, and updates Stage/Ship/Orchestrator workflow contracts.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — modifies `pipeline-topology` branch/manifest admission for `workflow.pr_mode: combined` and scopes agent `tools:` permissions (`--lean`).
* **migration, backfill, destructive data/config action, or irreversible step**: **absent** — `1.3.0` and `1.4.0` configs remain valid without forced migration; TOON is non-persisted read projection only.
* **external integration, operator checkpoint, or external dependency**: **present** — defines customer `split` vs `combined` PR semantics and optional `.bin/testdrive(.exe)` pack integration.
* **high runtime, rollout, or rollback risk**: **present** — refactors core `_stage`, `_ship`, and `_orchestrator` execution loops and unifies template/dogfood `_ship.agent.md`.

Requires plan hardening: yes

## Plan Hardening (`P-006`)

### 1. Pre-Mortem Failure Modes & Embedded Safeguards

* **FM-1 (Mutating `1.4.0` Schema in Place Trips Contract Ratchet)**:
  * *Safeguard*: `U1.2` strictly adds `"1.5.0"` to `schema_version` enum and gates new top-level blocks (`workflow`, `test_graph`) behind a `1.5.0` conditional `if/then` block, keeping all frozen `1.3.0` and `1.4.0` test fixtures green.
* **FM-2 (`combined` PR Mode Weakens `P-010` Role Boundary or `P-011` Clean-Branch Gate)**:
  * *Safeguard*: In `U1.3` and `U1.4`, `combined` mode still requires clean branch derivation from `origin/main`, Stage-only planning commits + `PASS` review manifest before Ship claims, and strict `P-010` prohibition on Ship editing stash triage or plan scope.
* **FM-3 (`--format toon` Breaks Existing JSON Consumers in Scripts/Tests)**:
  * *Safeguard*: Every existing `--json` flag keeps its exact JSON wire contract (`U2.2` regression test asserts byte-identical `--json` output); TOON is selected only via explicit `--format toon` or MCP `format: "toon"`.
* **FM-4 (Prompt-Cache Invalidation from Dynamic Timestamps or Session Paths)**:
  * *Safeguard*: `U3.1` and `U4.1` ensure static instructions and `.gsd/runtime/shipment-brief.md` (`attempt == 1` only) are never mutated mid-session.

### 2. Explicit `ProposedAction` / `ActionRisk` Ledger (`strict-safety`)

| ID | ProposedAction Summary | Targets | ActionRisk | Rollback Path |
|---|---|---|---|---|
| `PA-1` | Wave 1: `testgraph` `artifact_edges` + Schema `1.5.0` + `pipeline-topology` `pr_mode` + unified Stage/Ship/Orchestrator refactor | `internal/{testgraph,gates,schemacontracts,verifyworkspace}/`, `schemas/`, `templates/`, `.github/` | `high` | Set `workflow.pr_mode: "split"` in `.gsd/config.yaml` for 2-PR fallback, or `git revert` Wave 1 |
| `PA-2` | Wave 2: Native Go `internal/toon`, `--format toon`, and `internal/outputshape` (`<= 2,400t`) | `internal/{toon,outputshape,cli}/` | `moderate` | Additive packages + opt-in `--format toon`; `--json` untouched |
| `PA-3` | Wave 3: `internal/session` lease/brief, `gsd workflow` composites, `close-bundle`, and `gsd tokenomics` | `internal/{session,tokenomics,shipmentclose,cli}/` | `moderate` | `workflow.enforce_session_per_shipment: false` emergency toggle or `git revert` Wave 3 |
| `PA-4` | Wave 4: Scoped `applyTo`, `--lean` tool lists, 35–50% STE prompt diet, `SkillC` gate & `testdrive` pack slot | `internal/gates/`, `templates/{instructions,agents,skills}/`, `.github/` | `moderate` | Guarded by `verifyworkspace` + `frontmatter` contract tests; `git revert` Wave 4 |

---

## Runtime Verification and Closure

| Wave | Runtime Surfaces Changed | Required Runtime Verification Before Closure | Operational Closure Evidence (`docs/closure/`) |
|---|---|---|---|
| **Wave 1** | `gsd test-graph`, `pipeline-topology`, `_Orchestrator`/`_Stage`/`_Ship` | Run `gsd test-graph select` across Go + template + schema diffs (`0` false `NoTestsImpacted`) and `gsd verify-workspace --gsd-home .` (`0` blockers) | Healthy signal: selective test reduction `>= 70%`, `1x` Pre-PR full suite; Milestone unlocked: switch to `_Orchestrator` (`combined` mode) |
| **Wave 2** | `gsd format toon`, `--format toon` on gate/graph CLIs, output shaper | Pipe live `.backlogit/stash.jsonl` and `dag-readiness` JSON through `gsd format toon`; verify round-trip fidelity and `>= 35%` token reduction | Healthy signal: `0` `--json` regressions, `40–55%` smaller TOON payloads, `<= 2,400t` shaped outputs |
| **Wave 3** | `gsd session`, `gsd workflow`, `gsd shipment close-bundle`, `gsd tokenomics` | Exercise `acquire -> verify -> duplicate-reject -> checkpoint -> resume -> release`, `< 15s` `close-bundle`, and `gsd tokenomics --format toon` | Healthy signal: `1` session lease/shipment, shipment tool calls `< 120`, closure `< 5m` |
| **Wave 4** | Installed `.github/{agents,instructions,skills}`, `SkillC` gate, `testdrive` pack | Run `gsd tokenomics` before/after Wave 4 comparing cold-start input tokens and `cache_read_tokens` ratio (`>= 85%`) + full `verify-workspace` pass | Final 4-wave refactor closure retiring stash `947C9FD0` and `E547CB70` (`80–90%` AIC & `75–85%` wall-clock reduction verified) |

