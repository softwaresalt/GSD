---
title: "Deliberation - Ship Velocity, Local Cross-OS Verification, Lean Dynamic Review & Two-Cycle Remediation Architecture"
description: "Architectural deliberation unifying stash entries 64E835D3 and 77D8685F into four sequenced combined-mode shipments with Engram-first dependency analysis, dynamic parallel review/fix-DAG execution, and CLI-first Windows lock elimination"
doc_type: decision
source: "docs/decisions/2026-12-05-ship-velocity-and-two-cycle-review-deliberation.md"
date: "2026-12-05"
created_at: "2026-12-05T18:05:00Z"
status: "accepted"
source_stash_ids:
  - "64E835D3"
  - "77D8685F"
intent_ref: "docs/product-specs/2026-12-05-ship-velocity-and-two-cycle-review-intent.md"
workflow_pr_mode: "combined"
---

# Deliberation: Ship Velocity, Local Cross-OS Verification, Lean Dynamic Review & Two-Cycle Remediation

## 1. Context & Problem Statement

Stash entries `64E835D3` (`R1–R10`, Two-Cycle Review-Fix Cap and Remediation Interview Loop) and `77D8685F` (`R1–R14`, Ship Velocity, Local Cross-OS Verification, and Lean Adversarial Review) target overlapping review-governance, CLI workflow, and template/mirror surfaces (`internal/ops/reviewgovernance.go`, `internal/cli/review_cmd.go`, `internal/cli/workflow_cmd.go`, `templates/agents/_ship.agent.md.tmpl`, `templates/skills/review/SKILL.md.tmpl`, `templates/skills/gsd-dark-mode/SKILL.md.tmpl`, and installed `.github/**` mirrors). Executing them uncoordinated or inside one giant shipment would repeat `251-S`'s 10–16 session context bloat and create conflicting edits on `reviewgovernance.go` and `record-cycle`.

All operator intent questions were resolved across two `gsd-interview-me` rounds (`docs/product-specs/2026-12-05-ship-velocity-and-two-cycle-review-intent.md`, `D1–D12`).

## 2. Architectural Options Evaluated & Decisions Made

### Decision A: Four Tight Sequenced Shipments (`S1 -> S2 -> S3 -> S4`) with Per-Shipment Plans

* **Option A1 (Rejected — 1 mega-shipment or 3 larger shipments)**: Combining all 24 requirements or merging S1+S2 into a 10+ task shipment bloats Ship's context window, increases Cycle-1 review surface, and delays lean delta review benefits.
* **Option A2 (Selected — 4 tight sequenced shipments, 4–6 tasks each)**:
  1. **S1 (`feat/lean-dynamic-review-and-packet-cli`)**: `77D8685F` R4–R9 + parallel review fan-out + deterministic Go `fix_dag.json` + Ship single-worktree parallel disjoint-file fix dispatch + Go dogfood `go-reviewer.agent.md` + evidence-gated `Scope Boundary` + pared-down scenario-gated `Constitution Reviewer` + Engram-first impact neighborhood. *Ships first so S2, S3, and S4 immediately benefit from 60–70% faster reviews and parallel fix waves.*
  2. **S2 (`feat/two-cycle-review-remediation-loop`)** *(blocked by S1)*: `64E835D3` R1–R10 (`MaxReviewFixCycles = 2`, `gsd-interview-me mode: remediation`, `P-021 C4` 4-disposition lock, `P-017` dark-mode halt, `P-013.6` grounding, `R4` early-trip/warning wired straight onto S1's `gsd review record-cycle`, 13-surface parity).
  3. **S3 (`feat/fast-local-prepr-and-receipt-lineage`)** *(blocked by S2)*: `77D8685F` R1–R3, R10–R11 (tree-SHA pre-PR receipt reuse, Engram-first + `testgraph`-fallback selective `-count=1` + cached 0-edge packages, phase-2 `-p 1` live-daemon lane on schema `1.5.0`, shipment-scoped shared-file receipt lineage, in-session 1x 0-edge flake retry + `P-021 C2` capture).
  4. **S4 (`feat/windows-runtime-hygiene-and-routing-attestation`)** *(blocked by S3)*: `77D8685F` R12–R14 (containment-safe 24h startup temp pruning, Windows transient shadow-copy `.gsd/runtime/mcp-bin/gsd.exe` keeping `.\.bin\gsd.exe` unrenamed and CLI-first, `_Orchestrator` `P-013.5` routing attestation envelope, Go + polyglot template/CI parity).
* **Session & Artifact Hygiene**: Each shipment has its own focused, self-contained plan under `docs/plans/` and executes in **one fresh isolated Ship session** (`workflow.pr_mode: "combined"`, `enforce_session_per_shipment: true`) closed cleanly at end-of-shipment so context stays lean and costs stay low.

### Decision B: `agent-engram`-First Dependency & Impact Resolution (Zero Parser Duplication)

* **Finding**: `agent-engram` is already installed and 100% indexed in GSD (`29,035` symbols, `211,573` graph edges) and exposes native CLI/MCP commands `engram map-code`, `engram impact`, `engram query-graph`, and `engram sync`. Meanwhile `internal/testgraph/testgraph.go` currently implements lightweight regex/AST import scanning for Go/Py/TS/Rust.
* **Decision**: Establish a unified **Engram-First Graph Provider** contract in S1 and S3:
  1. Probe `agent-engram` (when configured in `.gsd/config.yaml` and healthy); resolve direct/transitive callers (`impact_neighborhood.json`), `fix_dag.json` cross-file dependency edges, and `R2` selective test-package impact directly from `agent-engram`.
  2. Fall back cleanly (with explicit `ENGRAM_DEGRADED` / `ENGRAM_UNINSTALLED` provenance tag) to `internal/testgraph` ONLY when `agent-engram` is absent or degraded.
  3. **Hard non-duplication rule**: Do NOT build or expand polyglot AST parsers inside `internal/testgraph`; all future language graph follow-ups (`.NET/C#`, non-Go `preprci`) integrate Engram-first with conservative full-suite fallback.

### Decision C: Dynamic Activity/Language Reviewer Roster & Pared-Down Governance Personas

* **Finding**: Dogfood `.github/agents/subagents/` still ships a stale `python-reviewer.agent.md` despite `.gsd/workspace-profile.yaml` declaring `languages.primary: go`, while `Constitution Reviewer` repeats Principles II/III/IV/IX/X/XI already enforced by deterministic CLI gates.
* **Decision**:
  * **Core Always-On Triad (3)**: `Correctness Reviewer`, `Security Reviewer` (skipped on pure `docs/**` prose-only routes), and `rubber-duck` (routed to `model_routing.anchor_review`, inheriting semantic maintainability/coherence).
  * **Dynamic Language Reviewer**: Regenerate `go-reviewer.agent.md` in GSD dogfood; `gsd review prepare-packet` selects installed language reviewers by changed file extensions (`*.go`, `*.py`, `*.ts/*.tsx/*.js`, `*.rs`).
  * **Activity- & Evidence-Gated Specialists**:
    * `Concurrency Reviewer` (concurrency/locking/process hunks)
    * `Architecture Strategist` (Stage `plan-review` + Cycle 1 `>3` packages / new module / public CLI-schema-MCP contract)
    * `Template Integrity Reviewer` (`templates/**`, `.github/**`, `schemas/**`)
    * `Schema-CLI-Docs Coupling Reviewer` (co-changed `schemas/**` + `internal/cli/**` + `docs/**` / install-tune skills)
    * `Agent-Native Parity Reviewer` (`internal/ops/mcp*`, `.mcp.json`, agent-exposed tools)
    * `Scope Boundary Auditor` (**evidence-gated**: Stage `plan-review`, Cycle-1 `>3`-package or `>5`-file diffs, or diffs adding new CLI flags/config keys/schemas; never small Cycle `2+` bug fixes)
    * `Constitution Reviewer` (**pared down** to Principles V, VI, VIII + semantic policy/instruction drift only; **scenario-gated** to `.github/policies/**`, `.github/instructions/**`, `templates/policies/**`, `templates/instructions/**`, `internal/ops/**` governance, or dependency manifests)
    * `Evidence Consistency Reviewer` (phase-gated strictly to Stage `plan-review` and Ship closure / `docs/closure/**` / `docs/reviews/**` / gate-read frontmatter)
  * **Retired from Auto-Dispatch**: `Maintainability Reviewer` (folded into frontier `rubber-duck` + `golangci-lint`).
  * **Docs-Only Override**: `Evidence Consistency Reviewer` + cross-model `rubber-duck` + deterministic gates.

### Decision D: Mandatory Parallel Review Fan-Out & Ship Single-Worktree Fix-DAG (`P-016`)

* **Protocol**:
  1. Review coordinator spawns **all personas in `required_roster.json` simultaneously in parallel** (read-only leaf executors, `subagent_depth: 0`, consuming the committed LF-normalized packet at `ack_head_sha`).
  2. Aggregator validates all JSON verdicts (`gsd review validate-verdict`), deduplicates findings, routes `c1_in_scope == false` to `P-021 C2` capture, and runs `gsd review plan-fixes` to produce wave-ordered `fix_dag.json` using file ownership + Engram/`testgraph` import edges.
  3. `gsd review plan-fixes` **deterministically guarantees** that no two nodes in the same parallel wave share any file path.
  4. Ship stays in its **single active worktree** (`P-016`), dispatches up to `max_parallel_fix_workers = 3` disjoint `general-purpose` workers per wave (each strictly locked to its node's `owned_paths`), waits for wave completion, executes subsequent dependent waves, and performs **one consolidated targeted verification + atomic git commit** before Cycle `2+` delta re-review.

### Decision E: Windows Transient Shadow-Copy (S4) vs. MCP Serialized CLI-Command-Queue Proxy Broker (Deferred Deliberation)

* **Operator Question**: *"Have you considered creating an MCP proxy that effectively composes CLI commands and ensures that CLI commands are executed in a queued order rather than failing some on file locks?"*
* **Analysis**:
  * **Two distinct lock problems**:
    1. **OS Executable Image Lock on Windows (`ERROR_SHARING_VIOLATION`)**: Holding `.bin/gsd.exe` open as a long-lived MCP stdio process prevents `go build -o .bin/gsd.exe` and `gsd update`. Even a serialized MCP command-queue proxy cannot overwrite its *own* running `.exe` on Windows unless the proxy binary lives outside `.bin/gsd.exe` or uses shadow-copy staging.
    2. **Concurrent Mutating CLI/File Contention** (e.g., concurrent `backlogit`, `git`, `go build`, or receipt writes from parallel workers or multiple IDE clients): A **serialized MCP CLI-command-queue proxy broker** (composing `gsd` / `backlogit` / `engram` CLI invocations through a single FIFO/DAG-aware workspace queue with per-resource locks, clean timeouts, and structured TOON/JSON results) is a high-leverage architectural pattern for eliminating concurrent lock failures across agent tools — AND directly intersects Stash `63BF3820` (CLI-first integration architecture).
  * **Trade-off**: Building a full serialized MCP CLI-queue broker requires careful security/containment design (strict allowlist dispatch, no raw shell strings per `P-001 D1`, cancellation/timeout semantics, deadlock prevention, stdin/stdout framing, and crash recovery) — far beyond S4's narrow Windows runtime hygiene scope.
  * **Decision**:
    * **In S4 (Immediate, Minimal, CLI-First)**: Keep `.\.bin\gsd.exe` unrenamed as the primary CLI tool and stage a transient Windows-only shadow copy at `.gsd/runtime/mcp-bin/gsd.exe` (via `start.ps1` / `gsd install` / `gsd update` with `.old` rename-aside & cleanup) for `.mcp.json`'s `mcp` stdio launch. Zero new daemon, zero CLI lock.
    * **Upfront Deliberation Stash Follow-Up**: Capture a dedicated Stage deliberation stash entry (*"MCP Serialized CLI-Command-Queue Proxy Broker for Lock-Free Concurrent Agent Tool Execution"*, cross-referenced to `63BF3820`) so we can design it properly with security review and P-001 operation-substrate guarantees in a dedicated future cycle.

### Decision F: Cycle Numbering, Distinct Models on Cycle `2+`, and Schema `1.5.0` Preservation

* Separate `review_pass` (`1`-based) from `fix_cycles_completed` (`0`-based, cap `MaxReviewFixCycles = 2`) in `internal/ops/reviewgovernance.go` and `gsd review record-cycle`.
* Enforce `MinAdversarialDistinctModels = 3` on Cycle 1 (`full_branch`) and `MinAdversarialDeltaDistinctModels = 2` on Cycle `2+` (`delta`) strictly when Cycle 1 passed with `>=3` distinct models.
* Keep `.gsd/config.yaml` at `schema_version: "1.5.0"` (no in-place schema mutation); partition phase-2 serialized `-p 1` live-daemon tests via deterministic Go test-name matcher (`TestLiveDaemon*` + `TestKBDBDirectMCPStdioConformance`).

## 3. Risks & Mitigations

| Risk | Severity | Mitigation |
|---|---|---|
| Existing `verifyworkspace` contract tests break when `review/SKILL.md` and `Constitution Reviewer` are updated | High | Explicitly update contract tests in the same shipment (`S1` U5, `S2` U4) while preserving `Post-Fix Delta Check` non-consumption and `MAXIMUM_RETRY_THRESHOLD = 3`. |
| Parallel Ship fix workers race on a shared file inside the single worktree | High | `gsd review plan-fixes` enforces strict disjointness of `owned_paths` across every parallel wave in Go; overlapping files automatically serialize into sequential waves. |
| `agent-engram` daemon unavailable/stale during CI or customer runs without Engram pack | Medium | Unified graph provider probes Engram first and falls back fail-closed to `internal/testgraph` (and full-suite `-count=1` on global build triggers), recording explicit provenance. |
| Windows `.gsd/runtime/mcp-bin/gsd.exe` shadow copy becomes stale after `go build -o .bin/gsd.exe` | Medium | `start.ps1`, `gsd install`, and `gsd update` refresh the shadow copy by SHA-256 comparison with Windows-safe `.old` rename-aside and stale pruning. |

## 4. Handoff to Implementation Planning

Proceed to four focused, self-contained implementation plans under `docs/plans/`:
1. `docs/plans/2026-12-05-s1-lean-dynamic-review-and-packet-cli-plan.md`
2. `docs/plans/2026-12-05-s2-two-cycle-review-remediation-loop-plan.md`
3. `docs/plans/2026-12-05-s3-fast-local-prepr-and-receipt-lineage-plan.md`
4. `docs/plans/2026-12-05-s4-windows-runtime-hygiene-and-routing-attestation-plan.md`
