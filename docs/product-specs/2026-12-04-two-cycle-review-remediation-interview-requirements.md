---
title: "Product Spec - Two-Cycle Review-Fix Cap and Remediation Interview Loop"
description: "Requirements for lowering autonomous review-fix cycles from 3 to 2, auto-transitioning to gsd-interview-me (mode: remediation) with P-013.6 grounding, forbidding dark-mode auto-assumption, and preserving P-010 and P-021 C4"
doc_type: spec
source: "docs/product-specs/2026-12-04-two-cycle-review-remediation-interview-requirements.md"
date: "2026-12-04"
created_at: "2026-12-04T07:28:00Z"
related_stash_ids:
  - "77D8685F"
source_research:
  - "docs/product-specs/2026-12-02-ship-velocity-local-cross-os-and-lean-review-requirements.md"
  - "docs/compound/093-S-review-loop-convergence.md"
  - "docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md"
  - ".github/instructions/circuit-breaker.instructions.md"
  - ".github/instructions/github-pr-automation.instructions.md"
  - ".github/instructions/escalation-protocol.instructions.md"
  - ".github/policies/workflow-policies.md"
  - ".github/skills/gsd-interview-me/SKILL.md"
  - ".github/skills/gsd-dark-mode/SKILL.md"
  - ".github/skills/review/SKILL.md"
  - ".github/skills/pr-lifecycle/SKILL.md"
  - ".github/agents/_ship.agent.md"
  - ".github/agents/_orchestrator.agent.md"
  - "internal/ops/reviewgovernance.go"
  - "internal/ops/reviewrecord.go"
  - "internal/verifyworkspace/skillrefs_test.go"
scope: standard
handoff_status: ready_for_deliberation
source_stash_ids:
  - "64E835D3"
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

# Product Spec - Two-Cycle Review-Fix Cap and Remediation Interview Loop

## 1. Problem Statement

GSD currently allows up to **3 autonomous review-fix cycles** before halting on unresolved in-scope `P0`/`P1` findings (`circuit-breaker.instructions.md`, `github-pr-automation.instructions.md` section 1.8, `_ship.agent.md`, `pr-lifecycle/SKILL.md`). Empirical history across shipped and in-flight shipments shows that Cycle 3 rarely resolves simple mechanical defects; instead, it is the primary source of requirement creep and shared-infrastructure blast-radius expansion:

* **Clean shipments already converge in 1-2 cycles:** `249-S` converged in 2 local commits and 2 hosted Copilot rounds; `251-S` converged in 1 hosted Copilot round.
* **Cycle 3+ correlates with ambiguous threat models or contract boundaries, not typos:**
  * In `252-S`, Cycle 1 (`506e1f4`, `+749/-126`) and Cycle 2 (`f6cff17`, `+722/-114`) were followed by **Cycle 3 (`eb5707c`), which grew larger (`+817/-155`)** and mutated shared OS atomic-write infrastructure (`internal/ops/atomicwrite_adapters*.go`, `caswrite.go`) while still failing with 6 open P1s. A targeted 1-round operator interview immediately deferred multi-file CAS rollback hardening via `P-021 C2` (`A8D1A342`) and produced a small, converged Cycle 4 (`327536b`, `+224/-23`).
  * In `250-S`, multi-round hosted PR review burned 7 superseded in-branch close-evidence reanchors (`docs/closure/250-S-243-F-closure.md`).
  * In `093-S` (`docs/compound/093-S-review-loop-convergence.md`), empirical analysis independently identified **2 fix pushes -> escalate** as the optimal boundary before chasing non-convergent findings.
* **Pipeline asymmetry:** Stage already enforces `MaxPlanReviewPasses = 2` in Go (`internal/ops/reviewrecord.go`), whereas Ship still defaults to 3 prose-only cycles and halts with a generic `"Please advise"` rather than a structured, pre-grounded operator decision tree.

## 2. Goals and Non-Goals

### Goals

* Lower the autonomous review-fix ceiling from `3` to **`2`** across both local End-of-Ship review and hosted PR review (`github-pr-automation.instructions.md` section 1.8 / `pr-lifecycle`), establishing uniform 2-pass symmetry with Stage's `MaxPlanReviewPasses = 2`.
* Add a strictly read-only, 1-round **`mode: remediation`** profile to `gsd-interview-me` that grounds unresolved in-scope findings against real operator intent before any Cycle 3 fix occurs.
* Compose `P-013.6` reasoning escalation (`ship.escalation`) with Movement 1 (`GROUND`) of `gsd-interview-me` so a stronger/independent model pre-builds the code-facts and recommendation-first decision tree (`Q1..Q4`).
* Preserve `P-017` dark-mode safety by forbidding `[ASSUMED]` auto-continuation in remediation mode and emitting a pre-grounded decision tree in the `DARK_MODE_HALTED` checkpoint for 1-line operator recovery.
* Preserve `P-010` role boundaries and `P-021 C4` scope non-expansion by locking `mode: remediation` to four legal disposition outcomes and read-only inline handoff.
* Enforce `MaxReviewFixCycles = 2` deterministically in Go (`internal/ops/reviewgovernance.go` and, when landed, `77D8685F`'s `gsd review record-cycle`) plus `verifyworkspace` parity contract tests across all paired templates and dogfood mirrors.

### Non-Goals

* Lowering mechanical retry ceilings (`MAXIMUM_RETRY_THRESHOLD = 3` in `internal/gates/core.go`, `build-feature` task loop limit `5`, `fix-ci` cycle limit `5`).
* Allowing `gsd-interview-me (mode: remediation)` to authorize net-new requirements inline (expanding scope still requires `P-021 C2` capture + `P-021 C6` Stage deliberation into a separate work unit).
* Counting `Post-Fix Delta Check` (non-consuming verification per `review/SKILL.md`) or pure `P-021 C2` out-of-scope deferrals as remediation-interview triggers.

## 3. Requirements

### Numeric Ceiling and Go Enforcement

* **R1 - Uniform Two-Cycle Review-Fix Cap:** Set `const MaxReviewFixCycles = 2` in `internal/ops/reviewgovernance.go` (parallel to `MaxPlanReviewPasses = 2` in `internal/ops/reviewrecord.go` and `MaxSemanticProsePasses = 1`). Cycle counting stays 0-based (Review 0 -> Fix 1 -> Review 1 -> Fix 2 -> Review 2): if Review 2 still reports unresolved in-scope `P0`/`P1` findings, autonomous fixing halts before Fix 3 and emits `REMEDIATION_INTERVIEW_REQUIRED`.
* **R2 - Hosted PR Review Parity:** Align hosted PR review-fix-push limits in `github-pr-automation.instructions.md` section 1.8 and `pr-lifecycle/SKILL.md` to `2` fix-push cycles (matching `093-S` 2-push convergence and avoiding costly `combined`-mode reanchor churn), while retaining `Same comment re-raised after fix: 2`.
* **R3 - Preserve Mechanical Ceilings and Delta-Check Exemption:** Keep `MAXIMUM_RETRY_THRESHOLD = 3`, `build-feature` (`5`), and `fix-ci` (`5`) unchanged. Preserve the `Post-Fix Delta Check` non-consumption rule (`review_pattern_learning_contract_test.go`). If every remaining finding after Cycle 2 fails `P-021 C1` (out of scope), apply standard `P-021 C2` capture + `C3` disposition without interrupting execution for a remediation interview.
* **R4 - Optional Non-Convergence / Blast-Radius Early Signal (`77D8685F` Synergy):** When `gsd review record-cycle` (`77D8685F` R7/R8) records review cycles, track per-cycle open `P0`/`P1` count, fix diff line growth, and whether fixes cross outside original task `owned_paths` into shared infrastructure (such as `internal/ops/**`). Surface deterministic `REVIEW_NON_CONVERGENT` / `BLAST_RADIUS_EXPANDED` signals so Cycle-1 spirals can optionally trip `REMEDIATION_INTERVIEW_REQUIRED` early.

### `gsd-interview-me` Remediation Mode

* **R5 - `mode: remediation` Contract:** Extend `gsd-interview-me/SKILL.md(.tmpl)` with `mode: intake | remediation` (default `intake`). In `mode: remediation`:
  * **Inputs:** `shipment_id`, `branch`, `cycle_count`, `open_findings[]` (ID, severity, path:line, reviewer persona, summary), `prior_fix_shas[]` (with diff shortstat), `handoff: inline` (locked), and `dark_factory: bool`.
  * **Movement 1 (`GROUND`):** Read exact code and diff lines for each open finding (never ask the operator facts readable from Git/code), classify each finding as `C1-Clear Mechanical Defect`, `C1-Boundary / Threat-Model Ambiguity`, or `C1-Out-of-Scope Expansion`, and compute blast-radius delta.
  * **Movement 2 (`ELICIT`):** Present at most **1 round** with a compact Code Facts table and **1-4 recommendation-first frontier questions (`Q1..Q4`)**, plus an explicit bounded cycle-extension choice (`+1` default, max `+2`, or `0`).
  * **Movement 3 (`CRYSTALLIZE`):** Emit `GSD_REMEDIATION_DISPOSITION_CRYSTALLIZED` containing a structured table (`Finding ID | Disposition | Narrowed Boundary / Invariant | Runnable Acceptance Check`) and explicit `cycle_extension_granted`.
* **R6 - `P-021 C4` Non-Expansion Disposition Lock:** Every finding in `mode: remediation` MUST resolve to one of exactly four legal outcomes:
  1. `FIX_IN_SCOPE` - confirms `P-021 C1` same-contract-surface and clarifies intended invariant within authorized scope;
  2. `DEFER_C2` - confirms out-of-scope expansion and routes to Ship's `P-021 C2`/`C5` capture-only stash entry for mandatory `P-021 C6` Stage deliberation;
  3. `ACCEPT_RESIDUAL` - narrows threat model or records explicit operator-accepted residual risk under `P-014`;
  4. `GRANT_EXTENSION` - grants a bounded `+1` (max `+2`) review-fix cycle extension strictly over the enumerated `FIX_IN_SCOPE` IDs.
  Net-new requirements MUST NEVER be authorized inline during an active Ship cycle.

### Policy Composition (`P-017`, `P-010`, `P-013.6`)

* **R7 - Dark Mode (`P-017`) No-Auto-Assume Rule:** In `mode: remediation`, `dark_factory: true` MUST NEVER resolve open nodes into `[ASSUMED]` decisions or authorize Cycle 3 autonomously. Instead, the agent executes Movement 1 (`GROUND`) autonomously, writes the pre-grounded `Q1..Q4` decision tree with recommended defaults into a guarded Checkpoint V1 (`phase: "review-cycle-2-remediation-interview"`), emits `DARK_MODE_HALTED`, clears `DARK_MODE_ACTIVE`, and stops for 1-line operator reply on return.
* **R8 - Role Boundary (`P-010`) Ownership:**
  * Under Orchestrator, Ship halts at Cycle 2 with its guarded `agent: ship` checkpoint and hands control to **Orchestrator** (Tier 3), which runs `gsd-interview-me (mode: remediation)` and routes `FIX_IN_SCOPE` + `GRANT_EXTENSION` back to Ship via checkpoint-attested `gsd session resume` (and `DEFER_C2` / architectural pivots to Stage).
  * In standalone Ship sessions (no Orchestrator present), Ship MAY invoke `gsd-interview-me (mode: remediation)` directly because it is strictly read-only (`handoff: inline` only; planning/spec handoffs `brainstorm|deliberate|plan|spec` are forbidden in remediation mode).
* **R9 - `P-013.6` Escalation Composition:** When `threshold_kind: review_fix_cycles` trips at `threshold_count: 2`, compile the `P-013.6` escalation payload and resolve `ship.escalation` (`gsd routing resolve --workspace . --site ship --kind escalation --json`). Use that independent/frontier route (degrading cleanly under `ESCALATION_DEGRADED` to Tier 3 when unavailable) to execute Movement 1 (`GROUND`) and synthesize the recommendation-first decision tree rather than terminating in an ungrounded `"Please advise"` halt.

### Lockstep Surface Parity and Verification

* **R10 - Paired Template, Dogfood Mirror, and Contract-Test Parity:** Propagate `MaxReviewFixCycles = 2`, `mode: remediation`, `P-021 C4` 4-disposition lock, `P-017` no-auto-assume halt, and `P-013.6` grounding composition in lockstep across all paired templates and installed mirrors (`circuit-breaker.instructions.md`, `github-pr-automation.instructions.md`, `escalation-protocol.instructions.md`, `workflow-policies.md`, `gsd-interview-me/SKILL.md`, `gsd-dark-mode/SKILL.md`, `pr-lifecycle/SKILL.md`, `_ship.agent.md`, `_orchestrator.agent.md`, `AGENTS.md`, `constitution.instructions.md`), and add a `verifyworkspace` contract test (`remediation_interview_contract_test.go` + `skillrefs_test.go` updates) preventing drift back to `3` or `[ASSUMED]` auto-continuation.

## 4. Acceptance Checks

1. `go test -count=1 ./internal/ops/... ./internal/verifyworkspace/...` verifies `MaxReviewFixCycles == 2`, `REMEDIATION_INTERVIEW_REQUIRED` triggers at cycle 2 with open in-scope `P0`/`P1`, and explicit operator extension record allows bounded `+1`/`+2` continuation.
2. Contract tests verify all 13 paired template and dogfood surfaces agree on the 2-cycle review-fix cap while keeping `MAXIMUM_RETRY_THRESHOLD = 3`, `build-feature = 5`, `fix-ci = 5`, and `Post-Fix Delta Check` non-consumption intact.
3. Contract tests verify `gsd-interview-me/SKILL.md(.tmpl)` explicitly forbids `[ASSUMED]` dark-mode continuation and planning/spec handoffs in `mode: remediation`, and enumerates all four `P-021 C4`-compliant dispositions.
4. Dry-run fixture test confirms that pure out-of-scope (`P-021 C1`-failing) Cycle-2 residuals auto-defer via `P-021 C2` without emitting `REMEDIATION_INTERVIEW_REQUIRED`.
5. `.\.bin\gsd.exe verify-workspace --workspace .` and `.\.bin\gsd.exe gate line-endings --base main --json` pass with zero blockers and zero violations.

## 5. Promotion & Intake Plan (Post-`252-S`)

This specification has been promoted to `docs/product-specs/2026-12-04-two-cycle-review-remediation-interview-requirements.md` and captured under Stage stash entry `64E835D3` for future deliberation and planning. It may be coordinated with queued stash `77D8685F` (`R7`/`R8` `gsd review prepare-packet` / `record-cycle`) if that dependency remains active during later Stage routing.
