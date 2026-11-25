---
title: "Architectural Deliberation: Stage & Ship Workflow Refactor, TokenMasterX Economics, TOON & Reference Codebase Integration"
description: "Deep architectural deliberation evaluating options for DAG-only Ship testing, two-speed review cadence (per-task rubber-duck + cycle-end adversarial), split vs combined PR modes, native Go TokenMasterX/TOON/session-isolation primitives, and tiered integration of reference codebases."
topic: "How should GSD refactor Stage, Ship, and Orchestrator workflows beyond stash 947C9FD0 to eliminate redundant full test runs and mid-loop adversarial reviews, support split vs combined Stage/Ship PR workflows, enforce one session per shipment, and integrate TokenMasterX, TOON, Conductor, AKV, STE-Pro-Max, Waza, SkillOpt, and Reality Check?"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
doc_type: "decision"
source: "docs/decisions/2026-11-24-stage-ship-workflow-and-reference-integration-deliberation.md"
date: "2026-11-24"
source_stash:
  - "947C9FD0"
  - "AE1BC5ED"
  - "F2271F07"
  - "507B2139"
  - "E547CB70"
linked_artifacts:
  - "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
  - "docs/product-specs/2026-11-23-gsd-ship-aic-and-latency-optimization-product-spec.md"
  - "docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md"
  - "docs/reference-library.md"
tags:
  - "workflow-refactor"
  - "test-graph-dag"
  - "rubber-duck"
  - "adversarial-review"
  - "pr-mode"
  - "tokenmasterx"
  - "toon"
  - "session-per-shipment"
---

# Architectural Deliberation: Stage & Ship Workflow Refactor, TokenMasterX Economics, TOON & Reference Codebase Integration

## Problem Frame

Production telemetry captured in stash `947C9FD0` (`docs/product-specs/2026-11-23-gsd-ship-aic-and-latency-optimization-product-spec.md`) demonstrated that GSD's control-plane ceremony dominates shipment cost and wall-clock time by an order of magnitude (`>16h40m` and `1,350+` tool calls on a 10-task mechanical shipment, vs `9–13m` for GitHub Actions CI). However, `947C9FD0` (`R1`–`R6`) only proposed local Ship-side patches.

A holistic diagnosis across `_stage.agent.md`, `_ship.agent.md(.tmpl)`, `_orchestrator.agent.md`, `internal/testgraph/testgraph.go`, and the 18 reference repositories in `.gitmodules` exposes **seven structural root causes** that require a unified Stage + Ship + CLI architecture refactor:

1. **Repeated Unfiltered Full-Suite Test Runs**: Running `{{TEST_COMMAND}}` (`go test ./...`) after tasks and waves burns `20–28m` per wave (`60–110m+` per shipment) when reverse-dependency DAG testing (`gsd test-graph`) can validate changed code in seconds and unfiltered regression is only needed **once** immediately before PR push.
2. **Excessive Multi-Model / Multi-Persona Reviews Inside Inner Loops**: Running multi-persona or 4-model `Adversarial Review` after minor changes or every micro-task spawns `35–55+` reviewer subagents per shipment. Inner-loop tasks need a fast **`rubber-duck`** sanity check; full **`Adversarial Review`** belongs strictly at the **end of a full Stage cycle** and the **end of a full Ship cycle**.
3. **Rigid 3-PR Ceremony Unsuited to Customer Environments**: Orchestrator Step 1.5 forces a separate `chore/stage-{id}` PR to `main` before Ship can start, plus a `feat/*` PR, plus a `post-merge/*` closure PR. Customer environments need explicit choice (`workflow.pr_mode`) between **Combined Single-PR** (Stage + Ship on one branch/PR) and **Split Two-PR** (Stage Plan PR reviewed/merged first, then Ship PR).
4. **Unbounded Prompt Prefix Churn, Eager Tool/Instruction Bulk & Unshaped Tool Output**: Always-loaded `applyTo: '**'` instructions (including SQL/YAML reference catalogs), full MCP tool schemas on leaf agents, and raw `go test`/JSON outputs re-bill `35k–60k+` tokens per turn and risk invalidating prompt caches if volatile strings appear in prefixes.
5. **Verbose JSON Payloads in LLM Context**: Passing pretty-printed JSON arrays (queue items, stash entries, DAG nodes, gate reports) wastes `40–55%` of structured-data tokens compared to `TOON` (`Token-Oriented Object Notation`).
6. **Missing Hard Session-Per-Shipment Isolation**: Chaining multiple shipments inside one long-lived session compounds transcript cost quadratically, while ad-hoc concurrent/restarted sessions risk split-brain state without a formal `1 Shipment == 1 Session` lease.
7. **Unintegrated Reference Ecosystem**: GSD pins world-class reference codebases (`tokenmasterx`, `toon`, `conductor`, `akv`, `STE-Pro-Max`, `waza`, `skillopt`, `reality-check`), yet lacks a cohesive architectural boundary deciding what compiles natively into `gsd` Go vs what plugs in as an optional offline/runtime pack.

The `GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED` block (`D1..D12` and `AC1..AC10`) in `docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md` establishes the problem frame inputs for this deliberation.

---

## Research Findings

### Codebase Evidence (`Movement 1: GROUND`)

* **`internal/testgraph/testgraph.go`**: GSD *already* ships a cross-language (`Go`, `Python`, `TypeScript`, `Rust`) dependency graph builder and reverse-dependency selector (`gsd test-graph build|select|run`). However, two gaps prevent it from serving as the sole inner-loop test runner today:
  1. `ignoredWalkDirs` (`lines 128–149`) skips `templates`, `schemas`, and `.github`, causing template/schema tasks to return `NoTestsImpacted: true` instead of selecting `./internal/verifyworkspace`, `./internal/frontmatter`, or `./internal/schemacontracts`.
  2. `globalTriggerFiles` (`lines 111–126`) treats `.gsd/config.yaml` as a full-suite fallback trigger rather than mapping it to config/routing/verifyworkspace test packages.
* **Orchestrator Step 1.5 (`_orchestrator.agent.md:265–276`) & `pipeline-topology`**: Step 1.5 hard-halts with `STAGING_GATE_FAIL` unless `.backlogit/queue/{shipment_id}.md` is already on `origin/main`, making a single combined Stage+Ship PR impossible without a `workflow.pr_mode: combined` topology branch contract.
* **Template vs Dogfood Ship Drift**: `templates/agents/_ship.agent.md.tmpl` uses `Step 0..6` (with per-task `Step 4.4: Review Gate`), whereas `.github/agents/_ship.agent.md` uses `Step 0..5` (with post-loop `Step 3: Review Gate` except on docs-route tasks). Unifying both templates and mirrors onto one streamlined state machine removes a major maintenance hazard.
* **Eager Instruction Token Footprint**: `.github/instructions/backlogit-sql-schema.instructions.md` and `.github/instructions/backlogit-yaml-header-tooling.instructions.md` both set `applyTo: '**'`, injecting hundreds of lines of SQL/YAML reference tables into every turn even when no backlog SQL or frontmatter work is occurring.
* **Prior Compound Learnings**:
  * `2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md`: Any new keys in `schemas/harness-config.schema.json` (`workflow.pr_mode`, `workflow.enforce_session_per_shipment`, `test_graph.artifact_edges`) MUST bump `schema_version` to `"1.5.0"` while keeping `"1.3.0"` and `"1.4.0"` configs valid.
  * `2026-09-12-breaking-the-current-head-drift-review-loop.md`: Committed evidence must never self-reference mutable `HEAD` SHAs (`Anti-Self-Referential Readiness`).

### Reference Ecosystem Synthesis

* **`TokenMasterX` (`references/tokenmasterx`)**: Proves in Lean 4 that (a) prompt caches stay valid only when static instructions/tool lists are prefix-identical across turns and earlier messages are never mutated (`Cache.bridge_prefix_stable`, `Cache.shaping_prefix_stable`), (b) pruning auxiliary tool schemas (`--lean`) cuts cold/per-turn cost by ~45–54%, (c) folding search/read outputs once at capture (`<= 2,400` tokens) never expands inputs, and (d) a `<= 320`-token repo brief injected *only* at `source == "new"` accelerates orientation without hurting `--resume` cache hits.
* **`TOON` (`references/toon`)**: Encodes uniform JSON arrays into `name[N]{col1,col2}:` CSV-like rows and uniform maps into `name[N:]{col1,col2}:` keyed rows, cutting token counts by ~40–55% while explicitly recommending JSON fallback for deeply nested or non-uniform trees.
* **`Conductor` (`references/conductor`) & `AKV` (`references/akv`)**: Conductor demonstrates deterministic zero-LLM `script`/`set`/`mcp` step execution with strict `run`/`resume` parity; AKV demonstrates dropping superseded prior-turn tool results (`TurnSelection(1)`) so active reasoning only pays for the current work unit.
* **`STE-Pro-Max`, `Waza`, `SkillOpt`, `Reality Check`**: Provide complementary layers — Relaxed STE static prompt compression + `SkillC` evidence checks (`STE-Pro-Max`), shard/duration histograms + single-count session usage + offline eval scenarios (`Waza`), offline sleep-time skill training gated by held-out benchmarks (`SkillOpt`), and scripted post-build UI/app verification (`Reality Check`).

---

## Options Evaluated

### Option A: Incremental Prompt-Only Patch (`947C9FD0` Baseline Only)

Apply only the Markdown template edits in `947C9FD0` (`R1`–`R6`), leaving `testgraph` unchanged, keeping Orchestrator's mandatory separate Stage PR, leaving JSON as the sole CLI/MCP output format, and treating `TokenMasterX`/reference repos as external user-installed plugins.

* **Pros**: Minimal Go code changes; fast initial edit.
* **Cons**:
  * Fails requirement `(e)` (cannot run combined Stage+Ship single PR).
  * Fails requirement `(d)` on template/schema/config tasks (`gsd test-graph` misses contract-test edges).
  * Fails requirements `(f)` and `(g)` (no native TOON, no enforced one-session-per-shipment lease, external Python/WSL friction on Windows for TokenMasterX).
  * Leaves ~40% of static prompt bulk and ~1,000+ boilerplate LLM tool calls untouched.
* **Effort**: Low | **Fit**: Poor (misses core operator requirements `d`, `e`, `f`, `g`).

### Option B: External Polyglot Runtime Wrapper (Embed Python Conductor + Python TokenMasterX + Node TOON CLI)

Wrap `gsd` execution inside external Python (`conductor`, `tokenmasterx`, `akv`, `skillopt`) and Node (`@toon-format/cli`) subprocesses shipped alongside `.bin/gsd.exe`.

* **Pros**: Direct reuse of upstream Python/TypeScript codebases.
* **Cons**:
  * **Violates GSD Core Rule 1 & Principle I/VI**: Turns GSD's clean, zero-dependency cross-platform Go binary into a fragile polyglot runtime requiring Python 3.12, WSL Ubuntu (`TokenMasterX` sandbox requirement on Windows!), and Node/pnpm in every consumer repo.
  * Subprocess startup latency and cross-language serialization eat away wall-clock gains on Windows.
* **Effort**: High | **Fit**: Poor (high operational fragility, breaks sandbox portability).

### Option C: Native Go Core Primitives + Two-Speed Workflow State Machine + Tiered Optional Reference Packs (Recommended)

Refactor the Stage/Ship/Orchestrator workflow templates and `gsd` Go CLI together:

1. **Workflow State Machine**: Enforce DAG-only `gsd test-graph` testing (extended with `artifact_edges`) + per-task `rubber-duck` micro-reviews inside Ship, single Pre-PR full regression, cycle-end-only `Adversarial Review` (1x end of Stage, 1x end of Ship), and configurable `workflow.pr_mode: combined | split`.
2. **Native Go Token & Session Engine**: Implement `internal/toon` (`--format toon`), `internal/outputshape` (`<= 2,400`-token one-shot shaping), `internal/session` (`1 Shipment == 1 Session` lease + `<= 320`-token `new`-session brief + `AKV`-style `.toon` task digests), `internal/tokenomics` (zero-token AIC/cache ledger), and deterministic `gsd workflow` composite step runners (`Conductor` pattern) directly in Go stdlib.
3. **Static Prompt Diet & Scoped Injection**: Apply `STE-Pro-Max` prose compression and narrow `applyTo` globs on reference-heavy instruction files (`backlogit-sql-schema`, `backlogit-yaml-header-tooling`) plus `--lean` role-scoped `tools:` lists.
4. **Optional Offline/Runtime Adapters**: Integrate `Waza` (eval scenarios & shard histograms), `SkillOpt` (offline `evolve` optimizer gated by held-out evals + PR review), and `Reality Check` (post-build `runtime-verification` adapter) as opt-in offline/runtime integrations that never bloat the inner Ship loop.

* **Pros**:
  * Satisfies 100% of `(a)`–`(g)` plus `947C9FD0` (`R1`–`R6`) in a single portable Go binary + technology-agnostic templates.
  * Zero Python/WSL/Node runtime lock-in for consumer workspaces.
  * Delivers multiplicative savings: fewer tasks (`R2`) × fewer tool calls (`Conductor` composite steps) × smaller static prefix (`STE` + `--lean` + scoped `applyTo`) × smaller tool payloads (`TOON` + `2,400t` shaper) × higher cache hit rate (`Prefix Stability` + `1 Session / Shipment`) × faster tests/reviews (`DAG` + `rubber-duck` + 2x cycle-end `Adversarial Review`).
* **Cons**: Larger upfront GSD engineering scope, mitigated by decomposing into 6 clean, independently shippable waves.
* **Effort**: Medium-High (structured across 6 waves) | **Fit**: Excellent.

---

## Trade-off Comparison

| Criterion | Option A: Prompt-Only (`947C9FD0`) | Option B: Polyglot Subprocess Wrapper | Option C: Native Go + Two-Speed Workflow + Tiered Packs |
|---|---|---|---|
| **Est. AIC Reduction** | `55–70%` | `75–85%` | **`80–90%`** |
| **Est. Wall-Clock Reduction** | `60–70%` | `50–65%` (hurt by subprocess/WSL overhead) | **`75–85%`** |
| **Combined vs Split PR Optionality (`e`)** | Missing | Partial | **First-class (`workflow.pr_mode: combined \| split`)** |
| **Windows / Cross-Platform Sandbox (`Core Rule 1`)** | Preserved | Broken (needs Python 3.12 + WSL + Node) | **100% Preserved (single Go binary)** |
| **Prompt Cache Hit Ratio** | Moderate (`~60–70%`) | High in BYOK only | **High (`85–95%`) across all hosts** |
| **One-Session-Per-Shipment Enforcement** | Advisory prose only | Conductor process-bound | **Hard CLI lease + topology-gate enforced** |

---

## Decision

Adopt **Option C (Native Go Core Primitives + Two-Speed Workflow State Machine + Three-Workspace Ecosystem Split)** across **4 cohesive waves in `GSD`**, paired with dedicated sibling Go workspaces for **`intercom`** (outer `Conductor` `copilot-sdk/go` workflow engine) and **`testdrive`** (clean-room Go port of `Reality Check` provisioned as `.bin/testdrive(.exe)`), while keeping `Verus` distilled strictly to its 3-step localized repair-loop prompt pattern and `Waza`/`SkillOpt` strictly as upstream maintainer offline evaluation/optimization tools. See `docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md` (`D1`–`D12`) and the 4-wave `GSD` plan (`docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md`, `revision: 2`).

### Key Architectural Guardrails

1. **Safety Invariants Preserved (`P-001`–`P-021`)**:
   * **TDD (`P-002`/`P-004`)**: Every code task still proves RED before implementation and GREEN via `gsd test-graph run` + task `harness_cmd`.
   * **Pre-Merge Full Suite**: Unfiltered `{{TEST_COMMAND}}` still runs **once** before every code PR push — zero unverified code ever reaches a PR.
   * **Adversarial Rigor (`P-014`)**: Full multi-model `Adversarial Review` still gates **every complete Stage cycle** and **every complete Ship cycle** before PR push; moving it out of the per-task inner loop eliminates noise and cost without lowering the final gate bar.
   * **Role Isolation (`P-010`) & Semantic Branch Naming (`P-011` / `V13`)**: Even when Stage and Ship share `feat/{capability_slug}` in `combined` mode, Stage executes in its Stage session before handing off to Ship's dedicated `gsd session acquire` session. Across **all** modes (`combined`, `split`, and `post-merge/*`), Git branch slugs are machine-enforced (`BRANCH_CONTAINS_BACKLOG_ID` in `internal/gates/branch.go`, `ART-02`, and `.githooks/pre-push`) to forbid backlogit artifact identifiers (`247-S`, `240-F`, `chore/stage-247-s`), binding branches to shipments cleanly via `custom_fields.implementation_branch` instead.
2. **TOON Boundary Discipline**:
   * TOON is strictly an **ephemeral LLM context/output projection** (`--format toon`). All committed files, manifests, checkpoints, and schemas remain canonical JSON or YAML.

---

## Rejected Alternatives

* **Option A (`947C9FD0` Prompt-Only)**: Rejected because it leaves Orchestrator's mandatory multi-PR staging gate intact, misses template/schema contract edges in `testgraph`, lacks TOON and session-lease enforcement, and leaves static prompt/tool-schema bulk unaddressed.
* **Option B (Polyglot Python/Node Runtime Dependencies)**: Rejected because requiring Python 3.12, WSL Ubuntu, and Node.js inside every consumer repository violates GSD Principle I (Safety-First Go), Principle VI (Single Responsibility / minimal dependencies), and cross-platform Windows-native execution.
* **Mutating Historical Transcript Messages on Standard Hosted APIs**: Rejected because rewriting earlier messages invalidates provider prefix caches (`TokenMasterX` `Cache.shaping_prefix_stable`); one-shot append-time shaping + `1 Session / Shipment` achieves superior net billing savings.

---

## Unresolved Questions

* **`OQ-1` (Post-Wave 4 Maintainer R&D — Non-Blocking)**: Exact CLI/script wrapper for running upstream maintainer-only `SkillOpt-Sleep` + `Waza` evaluations over `templates/skills/*/SKILL.md.tmpl`. Intentionally kept outside the 4 core `GSD` delivery waves and never installed into consumer workspaces.

---

## Risks and Mitigations

| Risk | Severity | Mitigation |
|---|---|---|
| **R-1: Missing edge in `gsd test-graph` skips an impacted test mid-shipment** | Medium | (1) Add explicit `artifact_edges` for `templates/**`, `schemas/**`, and `.github/**`; (2) keep root manifest changes (`go.mod`, `package.json`, etc.) as automatic full-suite fallbacks; (3) **always run the unfiltered full regression suite once at the Pre-PR gate** before pushing, guaranteeing 0 escaped regressions. |
| **R-2: `combined` PR mode conflicts with `pipeline-topology` `origin/main` check** | High | Gate `pipeline-topology` explicitly on resolved `workflow.pr_mode`: `split` retains strict `origin/main` manifest verification, whereas `combined` verifies clean branch derivation from `origin/main` + committed Stage artifacts + valid `PASS` review manifest on `feat/{slug}`. |
| **R-3: Orphaned `gsd session` lease after power loss or hard kill** | Medium | Store `pid`, `host`, and `started_at_utc` in `.gsd/runtime/sessions/{shipment_id}.json`; reuse GSD's cross-platform `IsProcessAlive` + guarded `gsd checkpoint scan` so `gsd session resume --checkpoint <id>` safely recovers dead-PID leases while active-PID leases fail closed. |
| **R-4: TOON encoding degrades LLM comprehension on deeply nested irregular JSON** | Low | Enforce TOON's own uniformity heuristic (`uniformity >= 0.60`, `depth <= 4`) inside `internal/toon`; irregular subtrees automatically stay compact JSON. |
| **R-5: Schema `1.4.0` -> `1.5.0` migration breaks existing `.gsd/config.yaml` files** | High | Follow the `040-DL` conditional schema pattern in `schemas/harness-config.schema.json`: `1.3.0` and `1.4.0` configs remain 100% valid with safe compiled defaults (`pr_mode: "combined"`, `enforce_session_per_shipment: true`); `schema_version: "1.5.0"` is required only when `1.5.0` keys (`workflow`, `test_graph`) are explicitly authored. |
