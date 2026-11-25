---
title: "Product Spec — Stage & Ship Workflow Streamlining, TokenMasterX Economics, TOON Serialization & Reference Ecosystem Integration (v2)"
description: "Comprehensive v2 product specification superseding and expanding stash 947C9FD0 (R1-R6) across DAG-only inner-loop testing, single pre-PR full regression, per-task rubber-duck micro-reviews, cycle-end-only adversarial reviews, split vs combined Stage/Ship PR modes, native TokenMasterX + AKV + STE-Pro-Max token economics, TOON serialization, one-session-per-shipment enforcement, and reference codebase integration."
doc_type: spec
source: docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md
date: "2026-11-24"
schema_version: "2.0"
supersedes:
  - "docs/product-specs/2026-11-23-gsd-ship-aic-and-latency-optimization-product-spec.md"
stash_refs:
  - "947C9FD0"
  - "AE1BC5ED"
  - "F2271F07"
  - "507B2139"
  - "E547CB70"
---

# Product Spec — Stage & Ship Workflow Streamlining, TokenMasterX Economics, TOON Serialization & Reference Ecosystem Integration (v2)

## 1. Crystallized Intent Block (`GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED`)

* `event: GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED`
* `mode: dark_factory_assumed`
* `date_utc: 2026-11-24T08:25:00Z`
* `skill: gsd-interview-me`

### 1.1 Intent Summary

* **Outcome**: Re-architect GSD's Stage, Ship, and Orchestrator workflows — going substantially beyond the initial `947C9FD0` (`R1`–`R6`) Ship-only optimization transfer spec — to achieve an **80–90% reduction in AI Compute (`AIC`) and 75–85% reduction in end-to-end wall-clock latency** while improving customer-environment ergonomics and preserving every `P-001`–`P-021` safety, TDD, and traceability guarantee.
* **Boundaries**:
  * *In Scope*:
    1. **DAG-Only Inner-Loop Testing & Single Pre-PR Full Regression (`R-TEST-DAG`)**: Run `gsd test-graph` reverse-dependency DAG tests over actual changed files (extended with template/schema/config -> contract-test impact edges) throughout Ship tasks and waves; run the unfiltered full regression suite **exactly once** immediately before initiating an actual PR push.
    2. **Two-Speed Review Cadence (`R-REVIEW-CADENCE`)**: Run fast, single-subagent **`rubber-duck` micro-reviews** after each task inside Ship (and on intermediate Stage plan drafts); restrict full multi-model **`Adversarial Review`** to **at most twice**: once at the end of a full Stage cycle and once at the end of a full Ship cycle.
    3. **Customer-Environment PR Topology Modes (`R-PR-MODES`)**: First-class optionality (`workflow.pr_mode: combined | split`) between (i) **Combined Single-PR Mode** (Stage + Ship execute on one `feat/{slug}` branch and merge via a single customer-legible PR) and (ii) **Split Two-PR Mode** (Stage opens a dedicated Plan/Backlog PR through merge before Ship executes on a separate implementation PR).
    4. **Deep `TokenMasterX` + `AKV` + `STE-Pro-Max` Token Economics (`R-TOKENMASTERX`)**: Prefix-stable append-only prompt caching, role-scoped `--lean` tool declarations, cache-safe one-shot output shaping (`<= 2,400` tokens), `<= 320`-token one-shot shipment brief at `source == "new"`, task-boundary tool-trace compaction (`AKV` `TurnSelection(1)` pattern), STE prompt diet across `.github/` artifacts, and zero-token `gsd tokenomics` reporting.
    5. **Native Go `TOON` Serialization (`R-TOON`)**: Lossless JSON-to-TOON (`Token-Oriented Object Notation`, SPEC v4.4) encoding in Go (`internal/toon`, `--format toon`) for all uniform tabular/keyed LLM-facing outputs across `gsd` CLI/MCP operations and backlog projections while keeping JSON/YAML on disk.
    6. **Strict One-Session-Per-Shipment Enforcement (`R-SESSION-ISOLATION`)**: Dedicated `gsd session` lease and Orchestrator dispatch boundary enforcing **exactly one isolated fresh Ship session per shipment** (preventing cross-shipment context bleed in multi-shipment runs and preventing concurrent split-brain sessions, with guarded checkpoint lineage on crash/compaction).
    7. **Reference Ecosystem Integration & Carry-Forward of `947C9FD0` (`R-REF-ECOSYSTEM`, `R-FOUNDATION-CARRY`)**: Structured native/adapter integration of `conductor`, `akv`, `STE-Pro-Max`, `waza`, `skillopt`, `reality-check`, `atv-phoenix`, and `hve-core`, plus seamless absorption of `947C9FD0` (`R1` Tier 2 Ship routing, `R2` homogeneous batching up to 25 files, `R5` deterministic mechanical closure, `R6` capability-health caching).
  * *Out of Scope*: Making external Python/Node/WSL runtimes mandatory dependencies of the core `gsd` Go binary (all runtime-critical capabilities compile into the standalone `gsd` Go binary; Python/Node reference tools integrate as optional offline/evaluation packs).
* **Constraints**:
  * Preserve `P-001`–`P-021`, Principle II (Red-to-Green TDD), Principle IV (Workspace Containment), Principle VII (Destructive Approval), and Principle XI (`--merge` commits only).
  * Bump `schemas/harness-config.schema.json` cleanly from `1.4.0` to `1.5.0` (never mutating a released schema version in place, per compound learning `157-s-149-f-schema-mutation-in-place-third-occurrence`) while keeping `1.3.0` and `1.4.0` configs backward-compatible.
  * Keep template/mirror parity across `templates/**` and `.github/**` with LF-normalized manifest checksums.
* **Context**: Grounded in production telemetry from `947C9FD0` (`1,350+` tool calls and `>16h` wall-clock on mechanical shipments), `internal/testgraph/testgraph.go`, `_orchestrator.agent.md` Step 1.5, `_stage.agent.md`, `_ship.agent.md(.tmpl)`, and all 18 reference submodules in `.gitmodules`.

### 1.2 Settled Design-Tree Decisions (`D1`–`D12`)

| ID | Question | Decision | Source | Rationale |
|---|---|---|---|---|
| `D1` | When may unfiltered full regression (`{{TEST_COMMAND}}`) run during a shipment? | Run unfiltered full regression **at most once**, at Ship's Pre-PR Push Gate (`Step 4` / template `Step 5`) after all tasks have converged (and `0` times on pure prose `docs-only` diffs); never after individual tasks or intermediate waves. | `operator` | Eliminates 4–5x `20–28m` redundant full-suite test runs per shipment while keeping pre-push branch health 100% verified. |
| `D2` | How are tests selected and executed throughout Ship task and wave loops? | Exclusively via `gsd test-graph run --shipment <id>` reverse-dependency DAG traversal over actual touched files, extended with configurable artifact-to-contract-test edges (`templates/**`, `schemas/**`, `.github/**`) so non-Go harness changes also run their exact contract tests without full-suite fallback. | `operator` + `repo-fact` | `internal/testgraph/testgraph.go` currently skips `templates/`, `schemas/`, and `.github/` in `ignoredWalkDirs`; adding declarative artifact impact edges closes that gap cleanly. |
| `D3` | What is the exact cadence for `rubber-duck` vs `Adversarial Review`? | **Per-task inner loop**: lightweight single-agent `rubber-duck` review (`prev_task_head..HEAD`, `<= 2,400`-token diff/context slice) before advancing to the next task. **Full `Adversarial Review`**: at most **once at the end of a full Stage cycle** (converged plan + harvested shipment graph) and **once at the end of a full Ship cycle** (converged `base..HEAD` diff pre-PR). | `operator` | Preserves fast defect detection after every task via `rubber-duck` while cutting 35–55+ multi-persona/adversarial subagent spawns down to 2 high-value cycle-end gates. |
| `D4` | How should Stage and Ship PR topology support both autonomous pipelines and customer environments? | Add `workflow.pr_mode: "combined" \| "split"` in `.gsd/config.yaml` (`1.5.0`) + CLI/prompt overrides. **`combined` (default `[ASSUMED]`)**: Stage commits plan + backlog onto a clean semantic branch `feat/{capability_slug}` and hands off directly to Ship on the same branch for a **single combined Stage+Ship PR**. **`split`**: Stage opens a semantic `plan/{capability_slug}` Plan PR to `main` and awaits merge before Ship runs on a separate `feat/{capability_slug}` PR. | `operator` + `assumed` | Directly satisfies customer workflows (either "review plan PR first, then code PR" or "deliver plan + code in one PR") and removes Orchestrator Step 1.5's rigid staging-merge bottleneck when `combined` is selected. |
| `D5` | How should `TokenMasterX` principles integrate without breaking GSD's standalone Go sandbox? | Port TokenMasterX's 5 core mechanisms natively into Go + templates (`[ASSUMED]`): (1) immutable static prompt prefix (`0` volatile timestamps/UUIDs in headers), (2) role-scoped `--lean` tool lists, (3) one-shot lossless output folding (`<= 2,400` tokens) in `gsd` CLI/MCP, (4) `<= 320`-token shipment brief injected once at `source == "new"` (skipped on `--resume`), and (5) zero-token `gsd tokenomics` CLI ledger. | `operator` + `assumed` | Achieves TokenMasterX's ~45–54% token/cold-cost reduction across Windows/macOS/Linux without requiring WSL Ubuntu or Python 3.12 runtime hooks. |
| `D6` | Where should JSON-to-TOON (`references/toon`) conversion apply, and what stays JSON? | Implement native Go `internal/toon` (SPEC v4.4 inline, tabular, and keyed-tabular forms) and expose `--format toon` (defaulting MCP LLM-facing read projections to `toon` when tabular uniformity `>= 60%`). Keep **all persisted files on disk, JSON Schema validation, and machine-to-machine CLI `--json` flags strictly JSON/YAML** (`[ASSUMED]`). | `operator` + `assumed` | Matches `references/toon`'s own design rule: *"use JSON programmatically, and encode it as TOON for LLM input"*, saving 40–55% structured payload tokens with zero schema/storage breakage. |
| `D7` | What does "enforce one session per shipment" mean operationally across Orchestrator, Ship, and crash recovery? | **Two-sided session boundary (`[ASSUMED]`)**: (1) *Upper bound (no multi-shipment bleed)*: Orchestrator MUST spawn a fresh isolated Ship session per shipment and terminate it at Step 6 closure — never reusing one context window across two shipments. (2) *Lower bound (no split-brain / ad-hoc session sprawl)*: `gsd session acquire --shipment <id>` binds an exclusive lease `.gsd/runtime/sessions/{shipment_id}.json`; a second session is refused unless resuming via a guarded `gsd checkpoint create` token (`attempt++` lineage). | `operator` + `assumed` | Prevents both quadratic transcript growth across chained dark-mode shipments and untracked multi-session drift within a single shipment. |
| `D8` | How should `Conductor` (`references/conductor`) workflow-control principles split between `intercom` and `GSD`? | **Two-layer split (`operator`)**: (1) Outer SDK workflow orchestration (`copilot-sdk/go`, physical session creation/teardown, Fleet TUI, remote WebSocket human gates) lives in the **`intercom` workspace** (`github.com/softwaresalt/intercom-go`); (2) **`GSD`** implements coarse-grained deterministic CLI composite steps (`gsd workflow task-finish / pre-pr`, `gsd shipment close-bundle`) and state-machine transition guards so `GSD` works standalone in any CLI/IDE *and* serves as `intercom`'s zero-LLM `script` step backend. | `operator` + `repo-fact` | Matches each repo's boundary: `intercom` owns `copilot-sdk/go`, while `gsd` stays a host-agnostic workspace CLI. |
| `D9` | How should `AKV` (`references/akv`) cache/context eviction integrate on hosted APIs (Copilot/OpenAI/Anthropic/Gemini) that do not expose SGLang `drop_message`? | Dual-path integration (`[ASSUMED]`): (1) On standard hosted APIs, apply **append-only task-boundary digesting** (write `.gsd/runtime/task-digests/{task_id}.toon` and bound raw tool outputs via one-shot shaping at append time so prefix caches never invalidate); (2) For self-hosted BYOK/SGLang endpoints, document optional `akv.agent.CachePolicy` (`TurnSelection(1)`) pass-through metadata. | `assumed` | Mutating earlier messages on hosted APIs invalidates prompt caches (`TokenMasterX` `Cache.shaping_prefix_stable`); bounding outputs at append time + session-per-shipment gives hosted APIs the benefits without cache busts. |
| `D10` | How should `STE-Pro-Max`, `Reality Check`, `Verus Proof Synthesis`, `Waza`, and `SkillOpt` integrate? | **Clean ecosystem split (`operator`)**: (1) `STE-Pro-Max`: apply 35–50% Relaxed STE prose diet across `.github/{agents,instructions,skills}` + native Go `SkillC` pre-completion evidence gate; (2) `Reality Check`: clean-room Go port in a **separate `testdrive` workspace** (`github.com/softwaresalt/testdrive` -> `.bin/testdrive(.exe)` capability pack for Primitive 10, avoiding Python `>=3.13` collisions); (3) `Verus Proof Synthesis`: glean **only** the localized 3-step error-span repair pattern (`Infer -> Refine -> Repair`) in `build-feature` and leave Verus/Z3 out; (4) `Waza` + `SkillOpt`: maintainer-only upstream offline skill evaluation/optimization (porting only Waza's ~300-LOC attempt-lineage, duration TSV, and single-count session billing rules into `gsd`). | `operator` | Keeps `gsd.exe` lean and zero-Python, gives `testdrive` portable static binaries, and avoids formal-methods bloat. |
| `D11` | How does this v2 spec relate to stash `947C9FD0` (`R1`–`R6`)? | **Subsumes and supersedes `947C9FD0`**: incorporates `R1` (Tier 2 default `ship` route), `R2` (homogeneous mechanical batching up to 25 files), `R5` (`gsd shipment close-bundle` + mechanical closure fast-path), and `R6` (`.gsd/runtime/capability-health.json` + `gsd compact-context --check`) directly alongside the expanded Stage/Ship architecture. | `operator` + `repo-fact` | Ensures zero lost requirements from `backlogit` field telemetry while resolving the deeper architectural bottlenecks identified by the operator. |
| `D12` | Should `_ship.agent.md.tmpl` (`Steps 0..6`) and dogfood `.github/agents/_ship.agent.md` (`Steps 0..5`) step numbering be unified during this refactor? | **Yes (`[ASSUMED]`)**: unify both template and dogfood mirror onto one canonical 6-step Ship state machine (`Step 0` Intake/Session -> `Step 1` Preflight/Test-Graph Build -> `Step 2` Task Loop + DAG Tests + `rubber-duck` -> `Step 3` Pre-PR Single Full Suite + End-of-Ship `Adversarial Review` -> `Step 4` PR Lifecycle -> `Step 5` Deterministic Post-Merge Closure & Session Release). | `repo-fact` + `assumed` | Eliminates chronic cross-file step-number drift uncovered during Movement 1 GROUND. |
| `D13` | May Git branch slugs ever include backlogit artifact identifiers (`247-S`, `240-F`, `240.001-T`, `040-DL`, `chore/stage-247-s`, etc.)? | **Strictly prohibited and fail-closed (`BRANCH_CONTAINS_BACKLOG_ID` / Rule `V13` in `internal/gates/branch.go`, `P-011`, `ART-02`, and `.githooks/pre-push`)**: All branches (`feat/{capability_slug}`, `fix/{capability_slug}`, `chore/{capability_slug}`, `plan/{capability_slug}`, `post-merge/{capability_slug}`) MUST use clean, customer-meaningful semantic capability slugs ONLY. `titleAliasBranches` strips artifact tokens from titles and drops `s.ID` fallback; `hasAliasOwnerPrefix` (`feat/<id>-*`) is removed; traceability lives exclusively in backlog metadata (`custom_fields.implementation_branch` + `backlogit track_commit`). | `operator` + `repo-fact` | Backlogit IDs (`247-s`, `240-f`) are meaningless noise in customer Git repositories and PR histories; machine enforcement in `branch.go` guarantees zero leakage. |

### 1.3 Domain Glossary

* **AIC (AI Compute)**: Total billed LLM compute across a shipment, driven by `(model billing multiplier) × (uncached input tokens + cached input weight + reasoning/output tokens) × (turn count)`.
* **DAG-Only Inner-Loop Testing**: Running only reverse-dependency-impacted package and contract tests (`gsd test-graph run`) after task and wave edits, deferring unfiltered `{{TEST_COMMAND}}` to a single Pre-PR gate.
* **`rubber-duck` Micro-Review**: A fast, single-subagent review pass over a completed task's diff (`prev_task_head..HEAD`) checking logic errors, design flaws, and scope creep before the next task starts.
* **Cycle-End `Adversarial Review`**: Full multi-model consensus review executed strictly at two macro boundaries: (1) end of a complete Stage cycle, and (2) end of a complete Ship cycle prior to PR push.
* **`workflow.pr_mode`**: Workspace/invocation setting choosing either `combined` (Stage + Ship on one branch and one PR) or `split` (Stage Plan PR merged to `main` first, followed by Ship Implementation PR).
* **Prefix-Stable Prompt**: A system/instruction/tool-schema prefix containing zero per-turn or per-session volatile tokens (timestamps, random IDs, live counters), enabling `>85–95%` provider prompt-cache hit rates.
* **One-Shot Output Shaping**: Deterministic folding/truncation applied *once* when a tool result enters context (`<= 2,400` tokens), never mutating prior turns so provider KV caches remain valid.
* **TOON (`Token-Oriented Object Notation`)**: Lossless, compact human/LLM-readable serialization of JSON arrays and uniform objects (`items[N]{col1,col2}:`) reducing structured data tokens by 40–55%.
* **Shipment Session Lease**: Exclusive runtime lock and lineage record (`.gsd/runtime/sessions/{shipment_id}.json`) enforcing `1 Shipment == 1 Fresh Dedicated Ship Session`.

### 1.4 Runnable Objective Acceptance Checks (`AC1`–`AC10`)

| Check ID | Target Command / Assertion | `saw_red` Signal (Before Implementation) | `green_after_red` Pass Condition |
|---|---|---|---|
| `AC1` | `go test -count=1 ./internal/testgraph/... -run TestArtifactEdgesAndDAGInnerLoop` | Fails because `ignoredWalkDirs` skips `templates/`, `schemas/`, and `.github/` and `Select` returns `NoTestsImpacted: true` on template/schema edits. | `Select` maps touched `templates/**`, `schemas/**`, and `.github/**` paths to configured contract test packages (`./internal/verifyworkspace`, `./internal/frontmatter`, `./internal/schemacontracts`) without triggering `FullSuiteFallback`. |
| `AC2` | `go test -count=1 ./internal/verifyworkspace/... -run TestShipSingleFullRegressionAndRubberDuckLoop` | Fails because `_ship.agent.md(.tmpl)` runs `{{TEST_COMMAND}}` per wave and invokes multi-persona `review` inside the per-task loop. | Contract test verifies `_ship.agent.md(.tmpl)` runs `gsd test-graph run` + `rubber-duck` per task, zero unfiltered `{{TEST_COMMAND}}` in task/wave loops, and exactly one unfiltered `{{TEST_COMMAND}}` + one `Adversarial Review` at the Pre-PR gate. |
| `AC3` | `go test -count=1 ./internal/verifyworkspace/... -run TestStageEndOfCycleAdversarialReviewContract` | Fails because Stage lacks a single end-of-cycle `Adversarial Review` gate over the converged plan + harvested shipment graph. | Contract test verifies `_stage.agent.md(.tmpl)` uses `ART-02` + `rubber-duck` on intermediate drafts and runs `Adversarial Review` once at Stage cycle completion. |
| `AC4` | `go test -count=1 ./internal/gates/... ./internal/schemacontracts/... -run TestWorkflowPRModeSplitAndCombined` | Fails because `harness-config.schema.json` is at `1.4.0` without `workflow.pr_mode` and `pipeline-topology` rejects a `combined` branch carrying uncommitted-to-`main` shipment manifests. | `schema_version: "1.5.0"` validates `workflow.pr_mode` (`combined` \| `split`), `1.3.0`/`1.4.0` remain valid, and `pipeline-topology` enforces `origin/main` manifest presence in `split` mode while permitting same-branch Stage->Ship handoff on `feat/*` in `combined` mode. |
| `AC5` | `go test -count=1 ./internal/toon/...` | Fails (`package internal/toon` does not exist). | `internal/toon` passes round-trip and golden tests across inline arrays, uniform tabular arrays (`[N]{fields}:`), keyed tabular maps (`[N:]{fields}:`), escaping, and non-uniform JSON fallback, demonstrating `>= 35%` byte/token reduction on backlog/DAG fixtures. |
| `AC6` | `go test -count=1 ./internal/cli/... -run TestCLITOONFormatProjections` | Fails (`--format toon` rejected on `dag-readiness`, `test-graph`, `harness resolve`, and `checkpoint scan`). | All targeted read commands accept `--format toon`, emit valid TOON, and keep `--json` output byte-for-byte unchanged. |
| `AC7` | `go test -count=1 ./internal/session/... ./internal/cli/... -run TestOneSessionPerShipmentLease` | Fails (`internal/session` and `gsd session` subcommands do not exist). | `gsd session acquire --shipment 250-S` creates an exclusive lease, rejects a second concurrent session ID with `SESSION_ALREADY_ACTIVE` (exit `1`), accepts checkpoint-attested `--resume` (`attempt: 2`), and releases cleanly at closure. |
| `AC8` | `go test -count=1 ./internal/outputshape/... -run TestOutputShaperNeverExpandsAndCapsTokens` | Fails (`internal/outputshape` does not exist). | Conformance tests modeled on TokenMasterX `Shaping.guard_never_expands` and `Folds.unfold_foldSearchChecked` prove output shaping never increases byte/token length, caps outputs at `<= 2,400` estimated tokens, and preserves `100%` of failing test names/locations. |
| `AC9` | `go test -count=1 ./internal/tokenomics/... ./internal/cli/... -run TestTokenomicsReportAndShipmentBrief` | Fails (`gsd tokenomics` and `gsd session brief` do not exist). | `gsd session brief --shipment <id>` emits a deterministic `<= 320`-token brief on `new` sessions (no-op on `--resume`), and `gsd tokenomics` aggregates telemetry/session-store tokens, cache-hit ratio, and AIC per shipment in `0` LLM calls. |
| `AC10` | `go test -count=1 ./internal/verifyworkspace/... -run TestStaticPromptTokenBudgetAndPrefixStability` | Fails because static instruction/agent templates exceed target token ceiling or contain volatile header placeholders. | Static prompt budget check verifies `.github/{agents,instructions}` contain zero per-turn volatile header tokens and meet the `>= 30%` STE-compressed token budget target with `gsd verify-workspace --gsd-home .` reporting `0` blockers. |
| `AC11` | `go test -count=1 ./internal/gates/... -run TestBranchRejectsBacklogArtifactIDs` | Fails because `branch.go` (`titleAliasBranches`, `hasAliasOwnerPrefix`, `ValidateBranchShortName`) currently emits/accepts `feat/247-s`, `chore/stage-247-s`, and `feat/247-s-240-f-*`. | `ValidateBranchShortName` (Rule `V13`), `ResolveExpectedBranches`, and `EvaluateBranchTopology` reject any branch containing WIT/backlogit ID tokens (`-S`, `-F`, `-T`, `-ST`, `-DL`, `-C`, `-B`, `-E`, `-SP`) with `BRANCH_CONTAINS_BACKLOG_ID`, strip inline ID tokens when deriving `title_alias` slugs, and resolve clean semantic slugs (`feat/toon-codec`, `plan/toon-codec`). |

### 1.5 Assumptions & Residual Open Questions

* **`[ASSUMED]` `D4` Default PR Mode**: `workflow.pr_mode` defaults to `"combined"` for standard single-developer/customer repos (1 PR per shipment) while `"split"` can be enabled in `.gsd/config.yaml` (`workflow.pr_mode: "split"`) or per run (`--pr-mode split`) when human sign-off on the Stage Plan PR is desired before Ship begins. *(Override-ready: trivial 1-line default flip if operator prefers `"split"` as the dogfood default in `.gsd/config.yaml`.)*
* **`[ASSUMED]` `D5`/`D6` Zero External Runtime Lock-In**: TokenMasterX shaping/brief/tokenomics and TOON encoding are implemented natively in Go inside `gsd` so Windows, macOS, and Linux sandboxes gain 100% of the savings with zero Python/Node/WSL installation burden.
* **Post-Refactor Maintainer R&D (`OQ-1` — Non-Blocking, Outside Core 4 GSD Waves)**: Upstream offline `Waza` + `SkillOpt-Sleep` optimization of `templates/skills/*/SKILL.md.tmpl` (`AE1BC5ED` / `F2271F07`) runs strictly as maintainer R&D after GSD Waves 1–4 land and is never required in consumer workspaces.

---

## 2. Architecture Overview: Before vs. After

```mermaid
flowchart TB
  subgraph Legacy["Current Workflow (3 PRs, 4-5 Full Test Runs, 35-55+ Reviewer Spawns)"]
    S0["Stage Triage & Plan"] --> MPR["Multi-Persona Plan Review (x2-3 rounds)"]
    MPR --> S15["Orchestrator Step 1.5: Stage PR #1 -> Merge -> Sync main"]
    S15 --> TLoop["Ship Task Loop (10 micro-tasks)"]
    TLoop --> TFull["Per-Task/Wave Full Test Suite (20-28m x 4-5)"]
    TLoop --> TRev["Per-Task Multi-Persona Review (3+ subagents x 10)"]
    TRev --> Adv1["Pre-PR 4-Model Adversarial Review + Full Suite"]
    Adv1 --> PR2["Implementation PR #2 -> Copilot Loop -> Merge"]
    PR2 --> PR3["Post-Merge Closure PR #3 + Full Adversarial/Copilot Review"]
  end

  subgraph Streamlined["Refactored Workflow (1 Combined PR or 2 Split PRs, DAG Tests, 2 Cycle-End Adversarial Gates)"]
    N0["Stage Intake (gsd-interview-me -> deliberate -> impl-plan)"] --> N1["Draft Gate: ART-02 (<5s) + rubber-duck"]
    N1 --> N2["End-of-Stage Adversarial Review (1x per Stage cycle)"]
    N2 -->|pr_mode = split| SplitPR["Optional Stage Plan PR -> Stakeholder Merge"]
    N2 -->|pr_mode = combined| Sess["gsd session acquire (1 Fresh Session / Shipment + <=320t Brief)"]
    SplitPR --> Sess
    Sess --> BatchLoop["Cohesive Task Loop (Homogeneous Batching <=25 files)"]
    BatchLoop --> DagTest["gsd test-graph run (DAG-Only Impacted Tests + TOON Output)"]
    DagTest --> RD["Quick Per-Task rubber-duck Micro-Review (<=2,400t)"]
    RD -->|More tasks + AKV Task-Digest Compaction| BatchLoop
    RD -->|All tasks done| PrePR["Pre-PR Gate: 1x Full Regression + 1x End-of-Ship Adversarial Review"]
    PrePR --> ShipPR["Push & PR Lifecycle (Combined or Ship PR) + Fast Deterministic Closure"]
  end
```

---

## 3. Detailed Pillar Requirements

### 3.1 Pillar 1 (`a` & `d`): DAG-Only Inner-Loop Testing & Single Pre-PR Full Regression

1. **Mandatory DAG-Only Testing Throughout Ship (`gsd test-graph`)**:
   * At Ship `Step 1` (Preflight), run `gsd test-graph build --shipment <id> --base <base-ref> --format toon`.
   * After every task (`Step 2`) and at intermediate wave boundaries, run **only** `gsd test-graph run --shipment <id> --since <prev_tested_sha> --format toon` plus the task's own failure-first `harness_cmd`.
   * **Forbid** running unfiltered `{{TEST_COMMAND}}` (`go test ./...`, `pytest`, `npm test`) inside `build-feature`, per-task validation, or intermediate wave boundaries.
2. **Artifact-to-Contract-Test DAG Extension (`internal/testgraph`)**:
   * Extend `internal/testgraph/testgraph.go` with declarative `artifact_edges` (defaulting GSD's own `templates/**` and `.github/{agents,skills,instructions,prompts,policies}/**` -> `./internal/verifyworkspace` + `./internal/frontmatter`, and `schemas/**` -> `./internal/schemacontracts` + `./internal/jsonschema`).
   * Narrow `globalTriggerFiles` so `.gsd/config.yaml` edits trigger config/routing/verifyworkspace contract packages rather than forcing a blind repo-wide full-suite fallback mid-loop; reserve `FullSuiteFallback` inside the inner loop strictly for root compiler/dependency manifests (`go.mod`, `go.sum`, `package.json`, `pyproject.toml`, `Cargo.toml`).
3. **Single Pre-PR Unfiltered Full Regression**:
   * Execute unfiltered `{{TEST_COMMAND}}` **once** at the Pre-PR Push Gate on the converged branch `HEAD` immediately before `git push` / `gh pr create`.
   * If a subsequent Copilot/PR review-fix commit touches code, run `gsd test-graph run` during repair and one pre-push verification once all findings in the round are addressed; if the fix is pure prose/docs, skip code builds/tests (`R3.3`).

### 3.2 Pillar 2 (`b` & `c`): Per-Task `rubber-duck` Micro-Reviews & Cycle-End-Only `Adversarial Review`

1. **Inner-Loop Per-Task `rubber-duck` Review**:
   * Immediately after each task passes its scoped `gsd test-graph run` and `leaf-diff` surface verification, invoke `rubber-duck` (`1` fast subagent, `0` nested subagents) over `prev_task_head..HEAD` (with TOON-encoded changed-symbol summary, capped at `<= 2,400` tokens).
   * `rubber-duck` checks **only** meaningful logic errors, missed edge cases, broken invariants, and `P-021 C1` scope violations — ignoring trivial prose/style nitpicks (`B2E20BBF`).
   * In-scope `P0`/`P1` defects are fixed immediately while the task context is warm (max `2` micro-fix iterations); out-of-scope observations are captured via `P-021 C2` without stalling the task loop.
2. **End-of-Cycle `Adversarial Review` (Strictly 2 Macro Boundaries)**:
   * **Boundary 1 — End of Full Stage Cycle**: While drafting/iterating a plan, Stage uses deterministic `gsd gate pre-review` (`ART-01`, `ART-02`, `< 5s`) + a single `rubber-duck` pass. Full multi-model `Adversarial Review` (or multi-persona `plan-review` consensus) executes **once** at the end of the Stage cycle over the complete staged package (deliberation + plan + harvested task/shipment DAG) before Stage handoff or Stage PR creation.
   * **Boundary 2 — End of Full Ship Cycle**: After all shipment tasks have completed their `rubber-duck` micro-reviews and the single Pre-PR full regression suite is green, Ship executes **one** full `Adversarial Review` over the converged `base..HEAD` diff before opening/pushing the PR.
   * **No Post-Fix Full Re-Fan-Out**: Remediation commits (`<= 3` files) after the end-of-Ship `Adversarial Review` or hosted Copilot review are verified with `gsd test-graph run` + a bounded delta `rubber-duck` check, never a second 4-model `Adversarial Review` fan-out (unless a fix touches a newly introduced security/containment surface).

### 3.3 Pillar 3 (`e`): Optionality Between Split Stage/Ship PRs and Combined Single PR (`workflow.pr_mode`)

Configure via `.gsd/config.yaml` (`schema_version: "1.5.0"`):

```yaml
workflow:
  pr_mode: "combined" # "combined" | "split"
  enforce_session_per_shipment: true
  output_format_llm: "toon" # "toon" | "json"
```

| Dimension | Mode A: `combined` (Single Stage + Ship PR) | Mode B: `split` (Stage PR -> Ship PR) |
|---|---|---|
| **Target Environment** | Fast customer delivery, solo/small teams, cohesive feature branches, low PR ceremony | Regulated/enterprise customer repos requiring human architecture/plan sign-off before coding |
| **Branch Topology (`R-SEMANTIC-BRANCHES`)** | Stage creates `feat/{capability_slug}` (zero backlog IDs!) from `main`, commits plan + backlog/shipment artifacts (recording `implementation_branch: "feat/{capability_slug}"` on the shipment), runs End-of-Stage `Adversarial Review`, and hands off **on the same branch** to a fresh Ship session | Stage creates `plan/{capability_slug}` (zero backlog IDs; replaces legacy `chore/stage-{shipment_id}`), runs End-of-Stage `Adversarial Review`, opens **PR #1 (Plan & Backlog)** to `main`, and awaits merge |
| **Orchestrator Step 1.5** | Satisfied on-branch (`pipeline-topology --phase pre_claim --pr-mode combined` verifies staged artifacts are committed cleanly on `feat/{capability_slug}` derived from `origin/main`) | Enforces `origin/main` merge of PR #1 (`git show origin/main:<backlogDir>/queue/{shipment_id}.md`) before spawning the Ship session on `feat/{capability_slug}` |
| **Closure Handling** | Pre-merge readiness + docs audit land on `feat/{capability_slug}`; post-merge archive runs via `gsd shipment close-bundle` (`post-merge/{capability_slug}` if `main` is protected — never `post-merge/{shipment_id}-*`) | Ship opens **PR #2 (Implementation)** from `feat/{capability_slug}` to `main` after `rubber-duck` task loop + 1x full suite + End-of-Ship `Adversarial Review`, followed by `R5` fast-path closure |
| **Total PRs / Shipment** | **1 primary PR** (+ deterministic fast-path archive commit/PR if `main` is protected) | **2 primary PRs** (1 Plan PR + 1 Ship PR) |

#### 3.3.1 Hardened Semantic-Only Branch Naming Contract (`R-SEMANTIC-BRANCHES` / `P-011` / Rule `V13`)

Backlogit artifact identifiers (`247-S`, `240-F`, `240.001-T`, `040-DL`, `chore/stage-247-s`, `post-merge/247-s-*`) have zero meaning to downstream customers inspecting Git branches or PR lists and **MUST NOT appear in any Git branch slug**:

1. **Deterministic Validator Rule `V13` (`internal/gates/branch.go`)**:
   * Reject any branch short name or `custom_fields.implementation_branch` containing WIT/backlogit artifact tokens (`(?i)(?:^|[/-])\d{1,5}(?:[.-]\d{1,5})*-(?:s|f|t|st|c|b|e|sp|d|dl)(?:$|[/-])` or legacy `chore/stage-\d+`) with `BRANCH_CONTAINS_BACKLOG_ID`.
   * Update `titleAliasBranches` to strip parenthetical/inline artifact tokens from `s.Title` before slugifying and **remove `s.ID` (`feat/247-s`) from `titleAliasBranches`** and **remove `hasAliasOwnerPrefix` (`feat/247-s-*`)**.
2. **Metadata-Only Traceability**:
   * Stage sets `custom_fields.implementation_branch: "feat/{capability_slug}"` on the shipment record at creation time and Ship links commits via `backlogit track_commit` — preserving 100% deterministic branch-ownership verification (`ResolutionExplicitContract`) with clean customer-facing branch names.
3. **End-to-End Enforcement Surfaces**:
   * Enforced across `gsd gate pipeline-topology`, `gsd gate pre-review` (`ART-02` scanning `implementation_branch` and plan branch references), `.githooks/pre-push`, Policy `P-011` (`workflow-policies.md`), `_orchestrator`, `_stage`, `_ship`, and `pr-lifecycle` (`plan/*` replacing `chore/stage-*`).

### 3.4 Pillar 4 (`f`): Deep `TokenMasterX` Principles Integration

1. **Prefix-Stable System & Instruction Layout (`Cache.bridge_prefix_stable`)**:
   * Strip all dynamic session paths, timestamps, git SHAs, and mutable counters from static `.github/instructions/*.md`, `AGENTS.md`, and agent definitions; pass dynamic state strictly in user/tool turns at the tail of the conversation so provider prompt caches never miss on Turn 1..N.
2. **Role-Scoped `--lean` Tool Declarations (`Routing.excluded_subset_lean`)**:
   * Partition tool declarations into minimal role profiles:
     * `_Orchestrator`: routing, topology, queue/DAG read, session lease, subagent dispatch (`0` file-edit or browser tools).
     * `_Stage`: search/read (`engram`, `kbdb`, `view`/`grep`/`glob`), `docs/` write, backlog planning CLI, review recorder (`0` build/PR-merge tools).
     * `_Ship` coordinator vs `build-feature` leaf vs `rubber-duck` reviewer (read-only diff + symbol slice only, `0` MCP mutation schemas).
3. **Cache-Safe One-Shot Output Shaping (`internal/outputshape`, `<= 2,400` tokens)**:
   * `gsd` CLI/MCP commands shape verbose outputs *once* before returning to the agent:
     * `go test` / runner output: collapse passing packages/tests to a single summary line (`ok 38 packages in 4.2s`); retain verbatim failure blocks + stack traces capped at `2,400` tokens with a workspace-local `.gsd/runtime/logs/<cmd-hash>.log` pointer for deep inspection.
     * `grep` / `glob` / `verify-workspace`: lossless path-prefix grouping (already proven in ripgrep path grouping, extended uniformly across `gsd` commands) so shaping never expands byte or token count (`Shaping.guard_never_expands`).
4. **One-Shot Shipment Brief (`gsd session brief`, `<= 320` tokens) + Task-Boundary Eviction (`AKV`)**:
   * Generate `.gsd/runtime/shipment-brief.md` (`<= 320` tokens) once when `gsd session acquire` starts a fresh Ship session: lists shipment ID, PR mode, ordered task waves, owned file budget, `test-graph` impacted packages, and `CAPABILITY_HEALTH` (`engram`/`kbdb` status from `.gsd/runtime/capability-health.json`, `R6.1`). Never regenerate/re-inject mid-session or on `--resume`.
   * At each task completion (`AKV` `TurnSelection(1)` principle), persist a compact `<= 120`-token task receipt (`.gsd/runtime/task-digests/{task_id}.toon`) and instruct `_Ship` to reference only task receipts rather than re-reading prior task diffs or verbose logs.
5. **Zero-Token `gsd tokenomics` CLI**:
   * Provide `gsd tokenomics [--shipment <id>] [--since <date>] [--format toon|table|json]` aggregating `.gsd/runtime/sessions/`, `gsd telemetry` epochs, and Copilot CLI `session_usage` (`input_tokens`, `cache_read_tokens`, `output_tokens`, `cost` AIC, cache-hit %, and shaping/TOON token savings) with **zero model calls**.

### 3.5 Pillar 5 (`g` Part 1): JSON-to-TOON Conversion (`internal/toon`)

1. **Canonical Go Implementation (`internal/toon`)**:
   * Support TOON SPEC v4.4:
     * **Inline primitive arrays**: `tags[3]: stage,ship,toon`
     * **Uniform tabular arrays**: `tasks[4]{id,status,size,surface}:` followed by comma-delimited rows
     * **Nested field groups**: `metrics{tokens{in,cached,out},duration_ms}` folded into tabular headers
     * **Keyed tabular maps**: `nodes[3:]{dir,has_tests,impacted}:`
   * **Shape-Adaptive Guard**: Automatically measure uniformity before encoding; if an array/object tree is deeply irregular (`uniformity < 0.60` or `depth > 4`), keep compact JSON for that subtree so TOON never degrades readability or token count.
2. **Adoption Surfaces**:
   * Add `--format toon` across `gsd gate dag-readiness`, `gsd gate pipeline-topology`, `gsd gate pre-review`, `gsd test-graph {build,select,run}`, `gsd harness resolve`, `gsd routing resolve`, `gsd checkpoint scan`, `gsd tokenomics`, and `gsd op` MCP responses (`format: "toon"`).
   * Add `gsd op backlog-toon` (or `gsd format toon`) piping `.\.bin\backlogit.exe ... --format json` output into TOON so Stage/Orchestrator/Ship read 350-entry stash/queue/DAG tables in **~45% fewer tokens**.
   * **Hard Invariant**: Disk persistence (`.gsd/*.yaml`, `.gsd/*.json`, `.backlogit/**`, `close-evidence.json`, JSON Schemas) remains `100%` JSON/YAML.

### 3.6 Pillar 6 (`g` Part 2): Strict One-Session-Per-Shipment Management (`gsd session`)

1. **Invariant**: `1 Shipment == 1 Dedicated Fresh Ship Session` (plus `1 Dedicated Stage Session` per Stage batch).
2. **Lifecycle Commands (`internal/session` + `gsd session`)**:
   * `gsd session acquire --shipment <id> --role ship --session-id <id> [--pr-mode combined|split]`:
     * Verifies no active lease exists for `<id>` (or any other active shipment under `P-001`).
     * Writes atomic lease `.gsd/runtime/sessions/<id>.json` (`schema_version: "1.0.0"`, `shipment_id`, `session_id`, `role`, `pid`, `host`, `pr_mode`, `attempt: 1`, `started_at_utc`, `base_sha`, `status: "active"`).
     * Emits the one-shot `<= 320`-token shipment brief and initializes `.gsd/runtime/capability-health.json` once for the entire session.
   * `gsd session verify --shipment <id> --session-id <id>`:
     * Checked by `pipeline-topology --phase lifecycle` before task commits and PR push; fails closed with `SESSION_MISMATCH` if an unleased or wrong session attempts to mutate the shipment, or `MULTI_SHIPMENT_SESSION_REUSE` if a session ID already closed an earlier shipment!
   * `gsd session checkpoint-handoff --shipment <id> --checkpoint <id>` / `gsd session resume --shipment <id> --session-id <new_id> --checkpoint <id>`:
     * The **only** permitted continuation when an OS crash or hard context ceiling interrupts a shipment mid-flight: requires a valid guarded `gsd checkpoint create` record, increments `attempt` (`Waza` execution-attempt lineage), prunes superseded turns (`backlogit` Prune-on-Restore), and binds `<new_id>` into the same shipment lease record.
   * `gsd session release --shipment <id> --session-id <id> --merge-sha <sha>`:
     * Executed automatically inside `gsd shipment close-bundle`, recording final per-session `tokenomics` roll-up (`1` authoritative session billing record per shipment) and marking the lease `closed`.

### 3.7 Pillar 7 (`g` Part 3): Reference Codebase Integration Matrix

| Reference Repository | Core Strength | Integration Target & Mechanism | Adoption Shape |
|---|---|---|---|
| **`references/tokenmasterx`** | Lean-proved cache stability, `--lean` tool pruning, `<=2,400t` output shaping, `<=320t` repo brief, `/tokenomics` | `internal/outputshape`, `internal/tokenomics`, `gsd session brief`, role-scoped agent `tools:` frontmatter, prefix-stable templates | **Native Go in `GSD` + Core Templates** (Waves 2–4) |
| **`references/toon`** | Lossless compact tabular/keyed encoding of JSON (`SPEC v4.4`, -40–55% tokens) | `internal/toon` Go package + `--format toon` across all LLM-consumed `gsd` CLI/MCP read surfaces & backlog projections | **Native Go Codec in `GSD`** (Wave 2) |
| **`references/conductor`** | Deterministic YAML/script/set/MCP workflow routing with zero LLM orchestration overhead & `run`/`resume` parity | **Outer SDK engine** built in **`intercom`** (`copilot-sdk/go` + Fleet TUI); **inner coarse CLI composites** (`gsd workflow task-finish / pre-pr`, `close-bundle`) built in **`GSD`** | **Two-Layer Go Port (`intercom` + `GSD` Wave 3)** |
| **`references/akv`** | Turn-based KV/message eviction (`TurnTrigger`, `TurnSelection(1)`, `TurnReposition`) | Task-boundary context eviction into `.gsd/runtime/task-digests/{task_id}.toon` + optional BYOK SGLang `CachePolicy` hint | **Core `GSD` Ship Protocol** (Wave 3) |
| **`references/STE-Pro-Max`** | Relaxed Simplified Technical English prose compression + `SkillC` input/evidence/output gate | 35–50% token-diet rewrite of `.github/{agents,instructions,skills}` + `SkillC` pre-completion evidence verification in `internal/gates` | **Core Template Diet + Gate Check** (Wave 4) |
| **`references/reality-check`** | Evidence-backed black-box app/browser verification ("as little model as possible", reusable scripts) | Clean-room standalone Go port in **separate `testdrive` workspace** (`github.com/softwaresalt/testdrive` -> `.bin/testdrive(.exe)` capability pack for Primitive 10) | **Separate Go Repo + `GSD` Pack Slot** (Wave 4 hook) |
| **`references/verus-proof`** | `AutoVerus` (`Infer -> Refine -> Repair`) & `VeruSAGE` localized verifier-driven repair | Distill **only** the localized error-span 3-step repair prompt into `build-feature/SKILL.md.tmpl`; omit Verus/Z3 toolchain | **Prompt Pattern Only** (Wave 1) |
| **`references/waza`** | Go eval runner, test-duration shard histograms (`P50`/`P90`/`P99`), attempt lineage, single-count session billing | Port ~300-LOC attempt lineage, single-session billing, and package duration TSV into `GSD`; keep `.bin/waza(.exe)` for upstream maintainer evals | **Hybrid: 3 Tiny Contracts in `GSD` (Wave 3) + Maintainer Eval CLI** |
| **`references/skillopt`** | `SkillOpt-Sleep` offline validation-gated skill prompt optimization (`best_skill.md`, zero runtime calls) | Maintainer-only upstream offline skill optimizer paired with `Waza` held-out scenarios (never installed into consumer workspaces) | **Upstream Maintainer R&D Only** (Post-Wave 4) |
| **`references/atv-phoenix` & `references/hve-core`** | Failure-first `saw_red -> green_after_red` acceptance checks & convention-driven prompt modularity | Already seeded in `gsd-interview-me`; extend `AC#` trace enforcement into `gsd workflow pre-pr` | **Core Intake/Plan Contract** (Waves 1 & 3) |

---

## 4. Additional Streamlining & Reliability Improvements Identified in GROUND

1. **Absorb `947C9FD0` (`R1`, `R2`, `R5`, `R6`) Completely**:
   * **Tier 2 Default Ship Route (`R1`)**: Default `model_routing.ship` to Tier 2 (`medium` effort, `default` context) while keeping `stage`, `anchor_review`, and `ship.escalation` at Tier 3 (`high` effort).
   * **Homogeneous Mechanical Batching (`R2`)**: Allow up to `25` same-domain files in `1–2` tasks (`batch_homogeneity: mechanical`) in `impl-plan`, `harvest`, `ART-02`, and `gsd gate size` so mechanical refactors never explode into 12 micro-tasks.
   * **Single-Command Deterministic Post-Merge Closure (`R5`)**: `gsd shipment close-bundle` + mechanical-closure fast-path (`0` LLM review subagents when `post-merge/*` touches only allowlisted archive/closure/memory paths) + `gsd compact-context --check` `< 1s` threshold precheck (`R6.2`).
2. **Unify `_ship.agent.md.tmpl` and Dogfood `.github/agents/_ship.agent.md` (`D12`)**:
   * Eliminate the longstanding `Step 0..6` vs `Step 0..5` structural divergence so template improvements render cleanly into GSD's own dogfood harness.
3. **Cold-Reference Extraction from Always-Loaded Instructions**:
   * Move bulky reference-only tables (e.g., 250-line SQLite query examples in `backlogit-sql-schema.instructions.md` and YAML field catalogs in `backlogit-yaml-header-tooling.instructions.md` currently carrying `applyTo: '**'`) out of eager `applyTo: '**'` global injection into scoped `applyTo: '.backlogit/**,.backlog/**'` or on-demand `docs/references/` files — immediately saving **`~4,500` tokens on every single turn** across all sessions!
