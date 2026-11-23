---
chunk_strategy: h1-h2-h3
description: "Portable product requirements specification for reducing GSD Ship pipeline AIC compute burn and wall-clock latency by 70-85% across six ranked workflow, model-routing, task-batching, test-gating, review-consolidation, closure, and capability-health optimizations while preserving all P-001 through P-021 safety invariants."
doc_type: guide
docline:
  author: Orchestrator
  dark_factory_ready: true
  date: "2026-11-23"
  handoff_status: ready_for_gsd_transfer
  requirement_ids:
    - R1
    - R2
    - R3
    - R4
    - R5
    - R6
  scope: deep
  status: draft-for-transfer
  target_workspace: gsd
ingested_at: "2026-11-23T03:32:24Z"
schema_version: "1.0"
source: docs/scratch/2026-11-23-gsd-ship-aic-and-latency-optimization-product-spec.md
title: "Product Spec — GSD Ship Pipeline AIC & Wall-Clock Optimization (R1–R6)"
---

> [!IMPORTANT]
> **Cross-Workspace Transfer Artifact (`backlogit` -> `gsd`).** This specification was authored from production dark-factory telemetry in `softwaresalt/backlogit` (Shipments `220-S`, `221-S`, and `222-S` running GSD `1.6.0`) and saved to ephemeral `docs/scratch/` for direct transfer into the upstream **`gsd` workspace**. It is self-contained and technology-agnostic across GSD consumer repositories. When copying this file into the `gsd` repository under `docs/product-specs/`, update frontmatter `doc_type: spec` and `source: docs/product-specs/2026-11-23-gsd-ship-aic-and-latency-optimization-product-spec.md`.

## 1. Problem Frame

### 1.1 Observed Field Telemetry

Across three consecutive GSD `1.6.0` dark-factory shipments (`P-017` `/gsd-dark-mode`), the fixed control-plane cost of `_Ship` exceeded the engineering complexity of the underlying code and documentation changes by an order of magnitude:

| Shipment | Actual Engineering Scope | Active -> Impl PR Merge | Full Shipment Span (incl. Closure PR) | Commits & Tool Volume |
| --- | --- | --- | --- | --- |
| **`220-S`** | 11 mechanical `docs-only` frontmatter edits + 1 manifest test (`12` tasks, `1` wave) | `4h05m` (`PR #668`) | **`~13h18m`** (`PR #668` + Closure `PR #669`) | `20` commits across `2` PRs |
| **`221-S`** | 1 Go path-validation fix + 1 two-file docs update (`2` tasks, `1` wave) | `56m` (`PR #670`) | **`~7h20m`** (`PR #670` + Closure `PR #671`) | `13` commits (`#671` required `4` closure review-fix rounds) |
| **`222-S`** | 9 mechanical `gofmt` command substitutions + 1 manifest test (`10` tasks, `4` waves) | **`>16h40m`** pre-PR | `>16h40m` before PR creation | `17` commits, **`1,350+` tool calls** (`~135` calls/task) |

GitHub Actions CI was **not** the primary bottleneck:

* Implementation PRs (`#668`, `#670`) completed full CI in **`9m23s`–`13m35s`**, and GitHub Copilot initial review arrived in **`~2m`**.
* Docs-only closure PRs (`#669`, `#671`) completed CI checks in **`4s`–`16s`**.

Instead, both wall-clock duration and AI Compute (`AIC` — premium model invocations and cumulative input/output tokens) were dominated by **policy-amplified local control-plane multipliers**:

1. **Frontier/high-reasoning Ship orchestration**: Routing `_Ship` to a high-reasoning model (`gemini-4-hydrogen`, `reasoning_effort: "high"`) across a `1,350+` tool-call monolithic session re-bills the growing transcript quadratically on routine shell, git, snapshot, and status calls.
2. **Micro-task decomposition of homogeneous edits**: Enforcing `<= 2–3` files per task without a homogeneity exception turned single-pattern mechanical edits into `10`–`12` full task lifecycles (`leaf-diff` capture/verify, `build-feature` subagent spawn, dual red/green probes, `P-002.4` audits, item-log/checkpoint writes).
3. **Repeated repo-wide full test suites per wave**: `_ship.agent.md` Step 4.6 runs unfiltered `{{TEST_COMMAND}}` (`go test -timeout=30m ./...`, `~20–28m` locally on Windows) at the close of every wave whenever `open_red(w)` is empty, plus again at Step 5 (`4`–`5` full-suite runs in a 4-wave shipment).
4. **Inner-loop multi-persona reviews + unconditional 4-model adversarial reviews**: Step 4.4 spawns `3+` review personas after **every micro-task** (`30`–`40+` reviewer calls on a 10-task shipment), followed by 4-model `Adversarial Review` + `rubber-duck` pre-PR, and repeats the entire review topology on `post-merge/*` closure PRs (`40`–`55+` review subagent invocations per shipment).
5. **Mandatory full-ceremony second PR for post-merge closure (`Step 6.0`)**: Every shipment opens a `post-merge/*` PR that repeats local multi-model review, `P-014` readiness blocks, `P-018` Copilot polling, and review-fix re-arming (`~2.5`–`4h` on `221-S` after a `56m` implementation).
6. **Uncached degraded-daemon probes across subagent hops**: Child skills and review personas run in isolated context windows and independently re-probe down optional daemons (`engram`), incurring repeated `30s` readiness timeouts and wasted turns.

### 1.2 Target Outcome

Reduce per-shipment **AIC consumption by `70–85%`** and **end-to-end wall-clock duration by `70–85%`** across GSD-managed repositories without weakening any `P-001` through `P-021` safety, TDD, traceability, or review-readiness guarantee.

---

## 2. Executive Summary Matrix (`R1`–`R6`)

| Rank | Req ID | Capability / Optimization | Primary Upstream GSD Surfaces | Est. AIC Reduction | Est. Wall-Clock Reduction |
| --- | --- | --- | --- | --- | --- |
| **1** | **`R1`** | Route `model_routing.ship` to Tier 2 (`mai-code-2` / `medium`) with frontier escalation preserved | `schemas/harness-config.schema.json`, `gsd install`/`tune` defaults, `templates/agents/ship.agent.md.tmpl` | **`30–50%`** | `5–10%` (faster token generation) |
| **2** | **`R2`** | Cohesive homogeneous-batch task sizing (`1–2` tasks/wave for mechanical fan-out) | `templates/skills/{impl-plan,harvest}/SKILL.md.tmpl`, `templates/agents/stage.agent.md.tmpl`, `gsd gate size`/`pre-review` | **`35–55%`** | **`25–40%`** |
| **3** | **`R3`** | Scoped package tests per task/wave; unfiltered full test suite **once** at Step 5 pre-PR | `templates/agents/ship.agent.md.tmpl` (`Step 4.3`, `4.6`, `5`), `templates/skills/build-feature/SKILL.md.tmpl` | `10–20%` | **`30–70%`** (`60–110m` saved on multi-wave runs) |
| **4** | **`R4`** | Consolidate `review` from per-micro-task to wave/pre-PR & risk-gate 4-model `Adversarial Review` | `templates/agents/ship.agent.md.tmpl` (`Step 4.4`, `5`), `templates/skills/{review,gsd-dark-mode}/SKILL.md.tmpl` | **`40–60%`** (review pool) | **`15–25%`** |
| **5** | **`R5`** | Single-pass deterministic post-merge closure (skip LLM review fan-out on mechanical closure) | `templates/agents/ship.agent.md.tmpl` (`Step 6`), `templates/skills/{operational-closure,gsd-dark-mode}/SKILL.md.tmpl`, `gsd gate` | **`20–30%`** | **`25–40%`** (`2–4h` saved per shipment) |
| **6** | **`R6`** | Propagate `ENGRAM_DEGRADED` / capability health as a hard skip & fast-path `P-020` threshold no-op | `templates/instructions/{agent-engram,capability-pack-enforcement}.instructions.md.tmpl`, `templates/skills/{review,compact-context}/SKILL.md.tmpl`, `gsd` CLI | **`5–15%`** | Saves `30s × N` probes + idle compaction turns |

---

## 3. Detailed Functional Requirements

### `R1` (Rank 1): Route `model_routing.ship` to Tier 2 (`medium`) by Default While Preserving Frontier Escalation and Security Review

#### Problem

`_Ship` is an execution coordinator: over `85%` of its turns execute deterministic protocol steps (`git status`, `backlogit_get_shipment`, `pipeline-topology`, `leaf-diff`, `shipment-reconcile`, PR status checks). Running `_Ship` on a frontier/high-reasoning route (`reasoning_effort: "high"`, `context_tier: "long_context"`) bills frontier reasoning tokens across hundreds of cumulative tool turns.

#### Requirements

* **`R1.1` (Default Role Route)**: Update GSD's default `model_routing.ship` profile (in `gsd install` scaffolding, preset defaults, and `templates/agents/ship.agent.md.tmpl` documentation) to inherit **Tier 2** (`model_tier: 2`, e.g., `mai-code-2` or the workspace's configured Tier 2 family) with `reasoning_effort: "medium"` and `context_tier: "default"`.
* **`R1.2` (Preserved Frontier Escalation & Anchor Review)**: Keep `model_routing.ship.escalation` (`P-013.6`) and `model_routing.anchor_review` pinned to Tier 3 / frontier high-reasoning models (e.g., `gpt-6.2-sol` at `reasoning_effort: "high"`) so circuit-breaker escalations, `Stage` architecture synthesis (`model_routing.stage`), and security-critical reviews retain maximum reasoning depth.
* **`R1.3` (Cost-Drift Advisory in `gsd verify-workspace` / `tune-harness`)**: Emit an advisory `COST_AMPLIFICATION_WARN` in `gsd verify-workspace` when `model_routing.ship` resolves to `reasoning_effort: "high"` or `"xhigh"` alongside a Tier 3 model family without an explicit `cost_override_acknowledged: true` annotation in `.gsd/config.yaml`.
* **`R1.4` (Wave-Bounded Context Compaction in `_Ship`)**: For multi-wave shipments (`>= 3` waves or `>= 6` tasks), instruct `_Ship` at `Step 4.6` wave completion to offload verbose wave command transcripts to `.gsd/staging/wave-{k}-summary.md` (`context-efficiency` Layer 1) rather than retaining raw test/lint stdout in working conversation history.

#### Acceptance Criteria

* **`AC-R1.1`**: Fresh `gsd install` and `gsd routing resolve --site ship --json` resolve `ship` to Tier 2 (`medium` effort, `default` context tier) unless explicitly overridden by the operator.
* **`AC-R1.2`**: `gsd routing resolve --site ship --kind escalation --json` continues to resolve to a distinct frontier `escalation` tuple (`ESCALATION_DEGRADED` remains `false`).
* **`AC-R1.3`**: `gsd verify-workspace --json` emits `COST_AMPLIFICATION_WARN` when `ship` is configured at frontier/`high` without `cost_override_acknowledged: true`.

---

### `R2` (Rank 2): Batch Homogeneous Mechanical Changes Into 1–2 Cohesive Tasks in a Single Wave

#### Problem

The constitutional `2-Hour Rule` heuristic (`< 3 files modified`) was designed for behavioral production code where cross-file coupling degrades LLM accuracy. Applied literally to homogeneous mechanical edits (such as updating `model_routing` frontmatter across `20` agent files in `220-S` or replacing `gofmt -l .` with `gofmt -l cmd internal tests scripts` across `9` markdown/build files in `222-S`), it fragments one atomic change into `10`–`12` tasks across `4` waves, multiplying per-task harness/snapshot/audit overhead `10x`.

#### Requirements

* **`R2.1` (Homogeneous-Batch Task Rule)**: Update `templates/instructions/constitution.instructions.md.tmpl`, `templates/agents/stage.agent.md.tmpl`, `templates/skills/impl-plan/SKILL.md.tmpl`, and `templates/skills/harvest/SKILL.md.tmpl` to define an explicit **Homogeneous Mechanical Batch** allowance under the `2-Hour Rule`:
  * When multiple files of the **same skill domain** (`Width Isolation` preserved) undergo the **same mechanical transformation** (`complexity: trivial | low`, e.g., token/path rename, frontmatter field propagation, uniform command-string update, or manifest checksum refresh), `Stage` MUST group them into **1–2 cohesive tasks in a single wave** (up to `25` homogeneous files per task) rather than slicing into 2-file micro-tasks.
* **`R2.2` (True-Dependency-Only Wave Splitting)**: Prohibit creating sequential `blocks` waves between tasks unless Task B **cannot compile, parse, or pass its scoped verification** without Task A's declaration/output landing first (for example, `Makefile`, `make.ps1`, and `.gsd/workspace-profile.yaml` in `222-S` have zero mutual compile dependency and belong in **Wave 1** together, not Waves 1 -> 2 -> 3).
* **`R2.3` (`gsd gate size` & `plan-review` Alignment)**: Update `gsd gate size` and `Scope Boundary Auditor` / `plan-review` heuristics so a task with `complexity: trivial` or `low` touching `4`–`25` files under a declared `batch_homogeneity: mechanical` attribute is scored `S` or `M` (not rejected as oversized `XL`), while behavioral code changes (`complexity: medium | high`) retain the strict `<= 3–4` file heuristic.

#### Acceptance Criteria

* **`AC-R2.1`**: `impl-plan` and `harvest` templates explicitly forbid splitting single-pattern mechanical edits of the same artifact domain into `> 2` tasks or sequential waves without a compile/data dependency.
* **`AC-R2.2`**: `plan-review` flags artificial micro-slicing (`>= 5` `XS`/`trivial` tasks in the same domain with identical verification patterns) as a `P2` `OVER_FRAGMENTED_WAVE` finding recommending consolidation.
* **`AC-R2.3`**: `gsd gate size` accepts `batch_homogeneity: mechanical` without inflating task size to `XL` solely on file count when `complexity` is `trivial` or `low`.

---

### `R3` (Rank 3): Run Scoped Package Tests Per Task/Wave and Execute Unfiltered Full Suite Once Pre-PR

#### Problem

Currently, quality gates are executed redundantly at three nested levels:

1. `build-feature` Post-Loop Quality Gates run build, lint, format, and tests per task.
2. `_ship.agent.md` Step 4.3 re-runs task verification + static checks per task.
3. `_ship.agent.md` Step 4.6 runs `go test -run=^$ ./...`, `go vet ./...`, `golangci-lint run`, `gofmt`, every wave member's scoped command, **and** unfiltered `{{TEST_COMMAND}}` (`go test -timeout=30m ./...`) at the end of **every wave** where `open_red(w)` is empty — followed by `_ship.agent.md` Step 5 running the entire unfiltered suite **again** before opening the PR.

#### Requirements

* **`R3.1` (Per-Task Gate Scope — `build-feature` & `Step 4.3`)**:
  * For `harness-ready` code tasks: `build-feature` runs only the task's scoped `harness_cmd`, declared `green_regression_cmds`, and package-scoped `gofmt` / `go vet` on the modified package(s). `_Ship` Step 4.3 verifies the `build-feature` result artifact and `leaf-diff` surface bounds without re-executing the identical test/lint commands a second time when `HEAD` has not changed.
  * For `docs-only` `harness-exempt` tasks: skip Go compile, `go vet`, `golangci-lint`, and `gofmt` entirely; run only the task's `exempt_verification_command`, `P-002.4` path-scope diff check, and scoped `docs lint` / `markdownlint` on the touched Markdown files.
* **`R3.2` (Intermediate Wave Gate Scope — `Step 4.6`)**:
  * On intermediate waves (`wave_k` where `remaining_queued_tasks > 0`), `Step 4.6` runs: (a) fast workspace compile check (`go test -run=^$ -count=1 ./...`), (b) each wave member's scoped command + `green_regression_cmds`, and (c) selective impacted-package tests via `gsd test-graph` (when available, else direct modified packages) — **never** the unfiltered repo-wide `{{TEST_COMMAND}}`.
  * On the final wave, merge `Step 4.6`'s unfiltered suite obligation directly into `Step 5` (`Pre-PR Final Quality Gates`) so the unfiltered repo-wide `{{TEST_COMMAND}}` executes **exactly once** on the converged branch `HEAD` prior to PR creation.
* **`R3.3` (Diff-Classified Re-Verification on PR Review Fixes)**: When a PR review-fix commit (`Step 5` / `fix-ci`) modifies **only** Markdown, backlog, or documentation files (`0` code/build/config paths touched), record `Full local build: unchanged since <code_head_sha> (docs-only delta)` and run only `docs lint` + `markdownlint` + `line-endings` rather than re-running the 25-minute Go test suite.

#### Acceptance Criteria

* **`AC-R3.1`**: A 4-wave code shipment with zero review-fix code changes executes unfiltered `{{TEST_COMMAND}}` **1 time** locally (at `Step 5` pre-PR), down from `4`–`5` times.
* **`AC-R3.2`**: A `docs-only` shipment (`0` code/test/build files modified across `main..HEAD`) executes `0` unfiltered `go test -timeout=30m ./...` runs while still running any explicitly affected integration/manifest contract test selectors (e.g., `./tests/integration`).
* **`AC-R3.3`**: `Step 4.3` consumes verified `build-feature` execution telemetry matching current `HEAD` without duplicating identical subcommands back-to-back.

---

### `R4` (Rank 4): Move Standard `review` From Per-Micro-Task to Wave/Pre-PR and Risk-Gate `Adversarial Review`

#### Problem

`_ship.agent.md` Step 4.4 dispatches the multi-persona `review` skill (`3+` subagents) after every individual task commit inside the wave loop, then runs shipment-level review again at Step 5, and `/gsd-dark-mode` Step 2 forces 4-model `Adversarial Review` + `rubber-duck` unconditionally on every implementation PR **and** every closure PR — even for routine documentation or formatting tasks.

#### Requirements

* **`R4.1` (Retire Per-Task Inner-Loop Multi-Persona Review)**: Remove multi-persona `review` skill dispatch from the per-task inner loop (`Step 4.4` in `templates/agents/ship.agent.md.tmpl`). Run structured multi-persona `review` (`mode: report-only`) **once per shipment at Step 5 (Pre-PR)** over the complete `main..HEAD` branch diff (with an optional lightweight `rubber-duck` checkpoint at wave boundaries only when a wave contains `>= 3` `medium`/`high`-complexity code tasks).
* **`R4.2` (Diff-Surface-Aware Persona Pruning in `review/SKILL.md.tmpl`)**: Replace the unconditional "3 always-on personas" rule when the diff contains zero source-code files:
  * **Pure `docs-only` / `backlog-only` diff**: Dispatch `Scope Boundary Auditor` + `Template Integrity Reviewer` (or `Constitution Reviewer`) only (`<= 2` personas; skip `Go Reviewer`, `SQLite Reviewer`, `Concurrency Reviewer`, and `Learnings Researcher`).
  * **Code diff**: Keep standard language/correctness/constitution personas active.
* **`R4.3` (Risk-Gated 4-Model `Adversarial Review` in `/gsd-dark-mode`)**: Align `templates/skills/gsd-dark-mode/SKILL.md.tmpl` Step 2 with `templates/instructions/adversarial-review.instructions.md.tmpl`:
  * **Every code/plan PR in dark mode**: Run surface-matched standard `review` (`mode: report-only`) **plus `rubber-duck`**.
  * **Escalate to 4-model `Adversarial Review` ONLY when**:
    1. Standard `review` or `rubber-duck` surfaces `>= 3` `P0`/`P1` findings;
    2. Diff touches declared high-risk/security surfaces (`auth`, `crypto`, `custody`, `trust`, `SafeResolve`/`os.Root` containment, `exec`/subprocess boundaries, or lifecycle transaction journals);
    3. Shipment priority is `critical`; or
    4. The operator explicitly passes `adversarial: required` on `/gsd-dark-mode`.
* **`R4.4` (Incremental Delta Re-Review on Fix Commits)**: When a pre-PR or Copilot review-fix commit touches `<= 3` files, re-review `prev_reviewed_head..HEAD` (plus full-file context of the `<= 3` touched files) with `rubber-duck` + the `1`–`2` domain-relevant personas rather than re-dispatching the entire `4`–`10` persona roster across untouched files.

#### Acceptance Criteria

* **`AC-R4.1`**: A 10-task non-security shipment executes `<= 6` total review subagent calls pre-PR (1 surface-matched `review` pass + `rubber-duck`), down from `35`–`55+`.
* **`AC-R4.2`**: Security-touching diffs (matching configured path/keyword triggers such as `session_mux.go` path containment in `221-S`) automatically trigger full 4-model `Adversarial Review` + `rubber-duck`, preserving `100%` security coverage.
* **`AC-R4.3`**: Every PR's `## Local Review Readiness` block records `Review tier: standard+rubber-duck | adversarial+rubber-duck (trigger: <reason>)` for full auditability.

---

### `R5` (Rank 5): Streamline Step 6 Post-Merge Closure to Eliminate Full-Ceremony Second PR Overhead

#### Problem

Opening a second `post-merge/{slug}` PR with full LLM review (`Adversarial Review` + `rubber-duck` + `review`), `P-014` readiness blocks, `P-018` 15-minute Copilot review polling, and multi-round bot-comment disposition adds `2`–`4+` hours and `8`–`15` LLM subagent calls to every shipment, even when the closure diff consists solely of deterministic `backlogit_ship_shipment` archival moves and closure/compaction Markdown reports.

#### Requirements

* **`R5.1` (Deterministic Gate Substitution for Mechanical `post-merge/*` Closure PRs)**: Update `templates/agents/ship.agent.md.tmpl` (`Step 6.0`), `templates/skills/gsd-dark-mode/SKILL.md.tmpl`, and `templates/instructions/github-pr-automation.instructions.md.tmpl` (§1.10) so that when a `post-merge/*` closure branch diff (`origin/main..HEAD`) is **strictly confined to allowlisted closure paths** (`<storage_root>/{queue,archive,reconcile,checkpoints}/**`, `<storage_root>/stash.jsonl`, `<storage_root>/hooks_queue.jsonl`, `docs/closure/**`, `docs/memory/**`):
  1. **Zero LLM review subagents are spawned** (`skip` `review`, `Adversarial Review`, and `rubber-duck`); local review readiness (`P-014`) is satisfied deterministically by `gsd gate closure-evidence --json` (`PASS`), `shipment-reconcile` (`pre`/`safe-close`/`post` `PROCEED`/`CLOSED`), `backlogit docs lint` (`0` violations), `markdownlint-cli2` (`0` issues), and `P-007` zero-archive-deletion verification, emitting `Outcome: READY (deterministic-closure-gate)`.
  2. When workspace configuration sets `closure_pr.copilot_review: skip_on_mechanical_closure` (default `true` for dark mode when all paths match the mechanical closure allowlist), `gsd gate copilot-review` returns `NOT_APPLICABLE (MECHANICAL_CLOSURE_ALLOWLIST)` in `0s` without waiting `2`–`15` minutes for bot review on machine-generated archive moves — while failing closed to full `required` Copilot review if **any** path outside the closure allowlist (such as `docs/ARCHITECTURE.md`, `AGENTS.md`, `docs/design-docs/**`, or source code) appears in the diff!
* **`R5.2` (Single-Command Closure Bundler — `gsd shipment close-bundle`)**: Provide a single deterministic CLI orchestrator (`gsd shipment close-bundle --shipment <id> --merge-sha <sha> --json`) that executes `pipeline-topology --phase lifecycle`, `shipment-reconcile` (`pre` -> `safe-close` -> `post`), `P-007` check, `close-evidence.json` generation, `closure-evidence` validation, and allowlisted `git add` staging in **one tool call** (`< 15s`) instead of `25`–`40` sequential agent tool calls.
* **`R5.3` (Direct-Push Fast Path When Branch Protection Permits)**: Mirror Orchestrator Step 1.5's deterministic probe: if `closure_pr.allow_direct_push_when_unprotected: true` and `git push origin HEAD:main` succeeds on unprotected repositories, skip creating a second PR entirely; on protected `main` (like `backlogit`), open and merge the mechanical `post-merge/*` PR automatically once fast docs-only CI (`~15s`) passes.

#### Acceptance Criteria

* **`AC-R5.1`**: On a mechanical closure diff (allowlisted backlog archive + `docs/closure/` + `docs/memory/` paths only), Step 6 spawns **`0` review subagents** and completes PR creation -> CI -> merge in **`< 5` minutes** (down from `2.5`–`4` hours).
* **`AC-R5.2`**: Any `post-merge/*` branch that modifies a non-allowlisted file (e.g., `docs/ARCHITECTURE.md`, `.github/**`, or `*.go`) automatically escalates back to full `P-014` LLM review + `P-018` Copilot review.
* **`AC-R5.3`**: `P-007` archive integrity, `shipment-reconcile` (`pre`/`safe-close`/`post`), `gsd gate closure-evidence`, and `P-020` `compact-context` remain `100%` mandatory and fail-closed.

---

### `R6` (Rank 6): Propagate Capability-Pack Health (`ENGRAM_DEGRADED`) Across Subagents and Fast-Path `P-020` Compaction No-Ops

#### Problem

1. When an optional capability daemon (`agent-engram` or `kbdb`) is unreachable at session start, the parent agent logs `ENGRAM_DEGRADED` after a `30s` timeout (+ `30s` retry = `60s`). Every child skill and subagent (`review` Step 2.5, `build-feature`, `harness-architect`, `learnings-researcher`) lacks shared health state and re-probes the dead daemon, multiplying `30s` timeouts and wasted tool calls across the session.
2. `P-020` mandates invoking the `compact-context` skill at every post-merge closure even when `docs/memory/` is well below all thresholds (`<= 10` feature checkpoints, `<= 40` files, `<= 500 KB`) and `0` decided plans are ready for archival, spending LLM turns to conclude "nothing to compact".

#### Requirements

* **`R6.1` (Ephemeral Workspace Capability Health Cache + Payload Propagation)**:
  * Persist session-probed capability pack health to `.gsd/staging/capability-health.json` (gitignored, bounded TTL default `15m`, recording `{pack, status: "READY"|"DEGRADED"|"UNAVAILABLE", checked_at_utc, workspace_root}`).
  * Require `_Orchestrator`, `_Stage`, `_Ship`, and coordinator skills (`review`, `plan-review`) to include a structured `CAPABILITY_HEALTH:` header in every subagent prompt (`engram=DEGRADED`, `kbdb=READY`, etc.).
  * Update `templates/instructions/agent-engram.instructions.md.tmpl`, `templates/instructions/kbdb.instructions.md.tmpl`, `templates/instructions/capability-pack-enforcement.instructions.md.tmpl`, and `templates/skills/review/SKILL.md.tmpl` (Step 2.5) so **any agent or skill receiving `engram=DEGRADED` in its prompt OR observing an unexpired `DEGRADED` entry in `.gsd/staging/capability-health.json` MUST skip probing the daemon (`0ms`)** and route immediately to the declared fallback with `[PACK-ROUTING] ... reason="inherited ENGRAM_DEGRADED"`.
* **`R6.2` (Deterministic Zero-Token `P-020` Threshold Precheck)**:
  * Add `gsd compact-context --check --workspace . --json` (deterministic Python/CLI check inspecting checkpoint count, `docs/memory/` file count and total bytes, `docs/scratch/` age `> 7d`, and finalized plans).
  * When `--check` reports `candidates_found: false` (`exit 0`), `_Ship` Step 6 item 8 records `compaction_status: done` (`P-020` satisfied via deterministic `threshold_noop` evidence) **without** loading or executing the full LLM `compact-context` skill. Full LLM consolidation runs only when `candidates_found: true`.

#### Acceptance Criteria

* **`AC-R6.1`**: Across an entire shipment session when `engram` is offline, `engram workspace-status` is probed at most **once** (with its single protocol retry) at phase start (`<= 60s` total across all parent and child agents, `0` child re-probes).
* **`AC-R6.2`**: When `docs/memory/` is below all configured thresholds and has zero archival candidates, `gsd compact-context --check --json` completes in `< 1s` with `0` LLM calls and satisfies `gsd gate closure-evidence`'s `compaction_status: done` requirement.

---

## 4. Preserved Constitutional & Policy Invariants (`P-001`–`P-021`)

Every optimization in `R1`–`R6` eliminates **redundant re-proving of unchanged state** while keeping every governing safety gate fail-closed:

| Policy / Principle | How `R1`–`R6` Preserves the Invariant |
| --- | --- |
| **`P-001` (Single Active Release Unit)** | Unchanged: one active shipment at a time through merge and Step 6 closure. |
| **`P-002` / `P-004` (Red-First TDD & Honest Exemptions)** | Unchanged: every code task still requires an observed RED assertion before implementation and GREEN scoped verification; `R2` only groups homogeneous mechanical edits into fewer tasks. |
| **`P-007` (Archive Integrity)** | Unchanged: `shipment-reconcile` (`pre`/`safe-close`/`post`) and zero-archive-deletion checks still run on every closure (`R5.2` automates them deterministically). |
| **`P-009` (Merge-Commit-Only)** | Unchanged: all implementation and closure merges continue to enforce two-parent `--merge` commits. |
| **`P-010` (Stage / Ship Role Isolation)** | Unchanged: `Stage` owns triage/planning/harvest (`R2`); `Ship` owns branch/build/PR/closure (`R1`, `R3`–`R6`). |
| **`P-012` (Tool Availability & Declared Degradation)** | Strengthened by `R6.1`: degradation is probed once, explicitly declared, cached with a bounded TTL, and inherited without silent fallback. |
| **`P-013.5` / `P-013.6` (Model Routing & Escalation)** | Strengthened by `R1`: Tier 2 handles routine execution while Tier 3 frontier models remain wired for `Stage` planning, `anchor_review`, and circuit-breaker escalation. |
| **`P-014` & `P-018` (Local Review Readiness & Copilot Gate)** | Unchanged on all implementation PRs and any closure PR touching non-mechanical docs/code; `R5.1` substitutes deterministic machine verification only when a closure diff is `100%` confined to allowlisted archival/closure paths. |
| **`P-020` (Mandatory Post-Merge Compaction Floor)** | Preserved by `R6.2`: the `P-020` check runs on `100%` of closures, using a `< 1s` CLI threshold gate for no-op runs and invoking LLM summarization whenever thresholds fire. |
| **`P-021` (Bounded Fix-Cycle Scope & `C2` Deferral)** | Unchanged: all out-of-scope review findings continue to be captured via `DEFERRED SCOPE EXPANSION` rather than fixed inline. |

---

## 5. Recommended Implementation Sequence in the `gsd` Workspace

1. **Wave 1 — Zero-Schema Template & Routing Quick Wins (`R1.1`–`R1.2`, `R4`, `R6.1`)**:
   * Update `ship.agent.md.tmpl`, `review/SKILL.md.tmpl`, `gsd-dark-mode/SKILL.md.tmpl`, `agent-engram.instructions.md.tmpl`, `capability-pack-enforcement.instructions.md.tmpl`, and default `model_routing.ship` Tier 2 bindings.
   * **Immediate payoff**: ~`50–65%` AIC reduction on the very next `gsd update` + `tune-harness` pass.
2. **Wave 2 — Batching & Single-Full-Suite Gate Refinements (`R2`, `R3`, `R1.3`–`R1.4`)**:
   * Update `stage.agent.md.tmpl`, `impl-plan/SKILL.md.tmpl`, `harvest/SKILL.md.tmpl`, `build-feature/SKILL.md.tmpl`, `ship.agent.md.tmpl` (`Step 4.3` / `Step 4.6` / `Step 5`), and `gsd gate size` / `verify-workspace`.
   * **Immediate payoff**: Cuts multi-wave local test execution by `60–110+` minutes and eliminates 10-task micro-fragmentation.
3. **Wave 3 — Deterministic Single-Pass Closure Engine (`R5`, `R6.2`)**:
   * Implement `gsd shipment close-bundle`, `gsd compact-context --check`, and mechanical-closure fast-path support in `gsd gate copilot-review`, `operational-closure/SKILL.md.tmpl`, and `ship.agent.md.tmpl` (`Step 6.0`).
   * **Immediate payoff**: Cuts post-merge closure from `2.5–4` hours to `< 5` minutes per shipment, achieving the full **`70–85%` combined AIC and wall-clock reduction**.
