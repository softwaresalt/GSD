---
plan_id: "s2-two-cycle-review-remediation-loop"
revision: 2
plan_revision: 2
title: "S2: Two-Cycle Review-Fix Cap, Read-Only Remediation Interview Loop & 13-Surface Parity"
doc_type: "plan"
source: "docs/product-specs/2026-12-05-ship-velocity-and-two-cycle-review-intent.md"
deliberation_ref: "docs/decisions/2026-12-05-ship-velocity-and-two-cycle-review-deliberation.md"
date: "2026-12-05"
created_at: "2026-12-05T18:12:00Z"
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
enforce_session_per_shipment: true
implementation_branch: "feat/two-cycle-review-remediation-loop"
depends_on_shipments:
  - "S1"
stash_entries:
  - "64E835D3"
compound_refs:
  - "docs/compound/093-S-review-loop-convergence.md"
  - "docs/compound/2026-05-05-agent-tool-list-completeness.md"
  - "docs/compound/2026-05-06-p010-agent-role-boundaries.md"
  - "docs/compound/2026-05-07-backlogit-shipment-status-constraints.md"
  - "docs/compound/2026-08-01-invocation-time-model-routing-enforcement.md"
  - "docs/compound/2026-08-12-hosted-review-catches-fail-closed-gaps-local-review-and-ci-miss.md"
  - "docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md"
  - "docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md"
  - "docs/compound/2026-10-25-capability-pack-attribution-source.md"
  - "docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md"
  - "docs/compound/2026-10-28-review-authority-admission-pitfalls.md"
  - "docs/compound/p013-orchestrator-model-routing.md"
review_manifest: docs/reviews/2026-12-05-s2-two-cycle-review-remediation-loop-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-12-05-s2-two-cycle-review-remediation-loop-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-12-05-s2-two-cycle-review-remediation-loop-plan-review.md"
---

# Implementation Plan (S2): Two-Cycle Review-Fix Cap, Read-Only Remediation Interview Loop & 13-Surface Parity

## Problem Frame

Ship currently permits up to 3 autonomous prose-only review-fix cycles across local review and hosted PR review (`github-pr-automation.instructions.md` §1.8), while Stage already enforces `MaxPlanReviewPasses = 2` in Go (`internal/ops/reviewrecord.go`). Empirical history (`093-S`, `250-S`, `252-S`) shows Cycle 3 correlates with requirement/threat-model ambiguity and shared-infrastructure blast-radius expansion rather than simple mechanical defects.

Shipment **S2** (`64E835D3` R1–R10 + crystallized decisions `D2`, `D12a`; queued with explicit `blocks` dependency on **S1**) enforces `MaxReviewFixCycles = 2` in Go (binding on `PlanReviewFixes`), integrates `R4` `REVIEW_NON_CONVERGENT` (Cycle-1 warn) and `BLAST_RADIUS_EXPANDED` (Cycle-1 early-trip on out-of-budget shared-infra edits) directly into S1's durable `.gsd/runtime/receipts/review/{shipment_id}.json` + `gsd review record-cycle`, adds strictly read-only `gsd-interview-me (mode: remediation)` with the `P-021 C4` four-disposition lock, mechanical `P-017` no-auto-assume dark-mode halt, and controller-resolved `P-013.6` grounding composition, and aligns all **13** paired template/dogfood surfaces inside one fresh `combined`-mode Ship session on semantic branch `feat/two-cycle-review-remediation-loop`.

## Requirements Trace

| Requirement / Decision | Summary | Implementation Units |
|---|---|---|
| `64E835D3` R1, R3, R4; `D2`, `D12a` | `const MaxReviewFixCycles = 2` and `MaxRemediationExtensionCycles = 2` in `internal/ops/reviewgovernance.go`, binding on `PlanReviewFixes`; required `c1_in_scope *bool` (forbidding `AUTO_DEFER_C2` on in-diff `P0` security/containment/behavioral findings); cumulative lifetime `extensions_granted_total <= 2` persisted in `.gsd/runtime/receipts/review/{shipment_id}.json` + `.gsd/gates/remediation-extension-audit.jsonl`; mechanical `--dark-mode` -> `DARK_MODE_HALTED`; `REVIEW_NON_CONVERGENT` (Cycle-1 warn) & `BLAST_RADIUS_EXPANDED` (Cycle-1 early-trip on edits outside shipment `owned_paths` into shared infra); preserve `MAXIMUM_RETRY_THRESHOLD = 3`, `build-feature = 5`, `fix-ci = 5`, `Post-Fix Delta Check` | `U1`, `U2`, `U5` |
| `64E835D3` R5–R9 | Strictly read-only `gsd-interview-me/SKILL.md(.tmpl)` (`mode: intake | remediation`, locked `handoff: inline`, zero file/checkpoint writes inside the skill); invoking controller (Orchestrator or standalone Ship) owns resolving `P-013.6` `ship.escalation` (falling back to operator halt under `ESCALATION_DEGRADED`), persisting guarded Checkpoint V1 on dark-mode halt, and writing canonical `.gsd/runtime/receipts/review/{shipment_id}-extension-grant.json`; `P-021 C4` 4-disposition lock (`FIX_IN_SCOPE`, `DEFER_C2`, `ACCEPT_RESIDUAL`, `GRANT_EXTENSION`) never expanding `owned_paths` | `U3`, `U4`, `U5` |
| `64E835D3` R2, R10 | Hosted PR §1.8 parity (`2` fix-push cycles), Constitution Governance version bump (`1.1.1 -> 1.2.0`) + rationale + sync impact report, lockstep **13** paired template/dogfood surfaces (`U3` 1 pair + `U4` 12 pairs), and windowed/section-scoped contract tests in `remediation_interview_contract_test.go` + `skillrefs_test.go` | `U3`, `U4`, `U5` |

## Implementation Units (`5` Width-Isolated Tasks Across `5` Strictly Monotonic Waves)

### U1 (247.001-T): Enforce MaxReviewFixCycles = 2, cumulative extension cap, mechanical dark-mode halt & C1-failing bypass in internal/ops/reviewgovernance.go

* **Depends on**: none *(shipment S2 is queued with `blocks` edge on S1)*
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/ops/reviewgovernance.go`
  * `internal/ops/reviewgovernance_test.go`
* **Changes**:
  * Add `const MaxReviewFixCycles = 2` and `const MaxRemediationExtensionCycles = 2`.
  * Implement `EvaluateReviewFixCycleBudget(in ReviewFixCycleInput) (ReviewFixCycleDecision, error)`:
    * Enforces monotonic state transitions over S1's durable `.gsd/runtime/receipts/review/{shipment_id}.json` under the receipt lock: baseline `Pass 1/Fix 0 -> Pass 2/Fix 1 -> Pass 3/Fix 2`, an idempotent **same-pass grant transition** (`REMEDIATION_INTERVIEW_REQUIRED -> CONTINUE` on the same `(shipment_id, subject_id, head_oid, review_pass)` when a valid operator grant is applied without advancing `review_pass`), and bounded post-cap transitions (`Pass 3 + grant -> Fix 3 -> Pass 4`, up to cumulative `+2` max -> `Pass 5`), preventing replay or unapproved pass skips.
    * Validates required `c1_in_scope *bool` (rejecting `nil`/missing -> fail closed); forbids `AUTO_DEFER_C2` for any `P0` security/containment/behavioral finding targeting a path modified in `branch.diff` without explicit operator disposition.
    * When zero in-scope `P0`/`P1` findings remain and only `c1_in_scope == false` residuals exist, emits `AUTO_DEFER_C2` (no remediation interview triggered, R3).
    * Tracks cumulative `extensions_granted_total` bound to `(shipment_id, subject_id, ancestor_head_oid)` hard-capped at `MaxRemediationExtensionCycles` (`2`); requires non-empty enumerated `fix_in_scope_ids`, fails closed back to `REMEDIATION_INTERVIEW_REQUIRED` on any unenumerated `P0`/`P1`, rejects grants containing `dark_factory: true` or `[ASSUMED]` provenance, and forbids expanding `owned_paths` via `FIX_IN_SCOPE`/`GRANT_EXTENSION`.
    * When `in.DarkMode` is true and `REMEDIATION_INTERVIEW_REQUIRED` trips, emits deterministic `DARK_MODE_HALTED` and unconditionally rejects extension grants.
    * Emits `REVIEW_NON_CONVERGENT` warning at Cycle 1 when open `P0`/`P1` fails to decrease or fix diff grows; emits `BLAST_RADIUS_EXPANDED` + early `REMEDIATION_INTERVIEW_REQUIRED` at Cycle 1 strictly when fix paths cross outside shipment `owned_paths` into shared infrastructure (`internal/ops/**`, `internal/gates/**`, `internal/session/**`, `internal/deploy/**`).
* **Verification**:
  * `saw_red`: `go test -count=1 ./internal/ops/... -run "TestMaxReviewFixCycles|TestEvaluateReviewFixCycleBudget"` fails before implementation.
  * `green_after_red`: all table-driven tests pass (Pass 1/2/3 transitions, idempotent same-pass grant transition, post-cap transitions, nil `c1_in_scope` fail-closed, in-diff `P0` non-deferral, cumulative extension cap, dark-mode halt, Cycle-1 warn vs. shared-infra early-trip).

### U2 (247.002-T): Atomically activate CONTINUE budget writer in record-cycle, fail-closed planner gate in reviewfixdag.go, and extension-grant audit logging

* **Depends on**: `U1` (`247.001-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `low`
* **Files affected** (3):
  * `internal/ops/reviewfixdag.go`
  * `internal/cli/review_cmd.go`
  * `internal/cli/review_cmd_test.go`
* **Changes**:
  * Atomically activate BOTH the affirmative `CONTINUE` budget decision writer in `gsd review record-cycle` (`review_cmd.go`) AND the fail-closed planner gate in `PlanReviewFixes` (`reviewfixdag.go`) in the same commit (requiring a current affirmative `budget_status == CONTINUE` persisted in `.gsd/runtime/receipts/review/{shipment_id}.json` bound to `(shipment_id, subject_id, head_oid, review_pass)`, rejecting missing, stale, `REMEDIATION_INTERVIEW_REQUIRED`, or `DARK_MODE_HALTED` decisions).
  * Compute per-cycle open `P0`/`P1` delta, fix diff line delta, and `owned_paths` boundary crossing via `ops.EvaluateReviewFixCycleBudget`.
  * Add `--dark-mode` and `--extension-grant-file <path>` (canonical shared path `.gsd/runtime/receipts/review/{shipment_id}-extension-grant.json`), validating `<path>` strictly via `ResolveContainedPath` (allowlisted under `.gsd/runtime/` or workspace docs/scratch, regular non-symlink file, `<= 64 KiB`), and appending an immutable audit entry to `.gsd/gates/remediation-extension-audit.jsonl` whenever an extension grant is applied.
* **Verification**:
  * `go test -count=1 ./internal/ops/... ./internal/cli/... -run "TestReviewRecordCycle|TestPlanReviewFixesBudgetGate"`

### U3 (247.003-T): Add strictly read-only mode: remediation to gsd-interview-me template and dogfood mirror

* **Depends on**: `U2` (`247.002-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `templates/skills/gsd-interview-me/SKILL.md.tmpl`
  * `.github/skills/gsd-interview-me/SKILL.md`
* **Changes**:
  * Add `mode: intake | remediation` (default `intake`).
  * Specify `mode: remediation` contract verbatim per R5–R9:
    * **Strictly read-only**: locked `handoff: inline` (forbid `brainstorm|deliberate|plan|spec` handoffs); zero writes to source, config, backlog, plans, specs, git, or checkpoints inside the skill itself (the invoking Orchestrator/Ship controller persists any dark-mode Checkpoint V1 or `.gsd/runtime/receipts/review/{shipment_id}-extension-grant.json`).
    * Movement 1 (`GROUND`): invoked by Orchestrator/Ship after controller resolves `P-013.6` `ship.escalation` route (emitting `ESCALATION_DEGRADED` and falling back to operator halt when unavailable or same-route); classifies findings (`C1-Clear Mechanical Defect`, `C1-Boundary / Threat-Model Ambiguity`, `C1-Out-of-Scope Expansion`) and computes blast-radius delta.
    * Movement 2 (`ELICIT`): max 1 round, compact Code Facts table, `1–4` recommendation-first frontier questions (`Q1..Q4`), bounded extension choice (`+1` default, max `+2`, or `0`).
    * Movement 3 (`CRYSTALLIZE`): emit `GSD_REMEDIATION_DISPOSITION_CRYSTALLIZED` with strict `P-021 C4` 4-disposition lock (`FIX_IN_SCOPE`, `DEFER_C2`, `ACCEPT_RESIDUAL`, `GRANT_EXTENSION`); explicitly forbid authorizing net-new requirements or expanding `owned_paths` / `File Budget` outside Stage re-entry.
    * `P-017` dark-mode no-auto-assume rule: `dark_factory: true` MUST NEVER resolve open nodes into `[ASSUMED]` decisions in remediation mode; return pre-grounded `Q1..Q4` payload to controller for Checkpoint V1 (`phase: "review-cycle-2-remediation-interview"`) + `DARK_MODE_HALTED` + clear `DARK_MODE_ACTIVE`.
* **Verification**:
  * `.\.bin\gsd.exe gate line-endings --base main --json` and template/mirror diff check.

### U4 (247.004-T): Align 12 remaining paired template and dogfood surfaces (13 total with U3), hosted PR §1.8 parity & Constitution Governance v1.2.0 amendment

* **Depends on**: `U3` (`247.003-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:none`
* **Batch Homogeneity**: `batch-homogeneity:mechanical`
* **Size / Complexity**: `M` / `low`
* **Files affected** (25):
  * `templates/instructions/circuit-breaker.instructions.md.tmpl`
  * `.github/instructions/circuit-breaker.instructions.md`
  * `templates/instructions/github-pr-automation.instructions.md.tmpl`
  * `.github/instructions/github-pr-automation.instructions.md`
  * `templates/instructions/escalation-protocol.instructions.md.tmpl`
  * `.github/instructions/escalation-protocol.instructions.md`
  * `templates/instructions/adversarial-review.instructions.md.tmpl`
  * `.github/instructions/adversarial-review.instructions.md`
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `templates/skills/review/SKILL.md.tmpl`
  * `.github/skills/review/SKILL.md`
  * `templates/skills/gsd-dark-mode/SKILL.md.tmpl`
  * `.github/skills/gsd-dark-mode/SKILL.md`
  * `templates/skills/pr-lifecycle/SKILL.md.tmpl`
  * `.github/skills/pr-lifecycle/SKILL.md`
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
  * `templates/foundation/AGENTS.md.tmpl`
  * `AGENTS.md`
  * `templates/foundation/constitution.instructions.md.tmpl`
  * `.github/instructions/constitution.instructions.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Narrow every legacy unconditional "3 cycles" review-fix statement across all 12 paired surfaces (completing all **13** paired surfaces with `U3`) to `MaxReviewFixCycles = 2` and hosted PR §1.8 `2` fix-push cycles (keeping `Same comment re-raised after fix: 2`, `MAXIMUM_RETRY_THRESHOLD = 3`, `build-feature = 5`, `fix-ci = 5`, and `Post-Fix Delta Check` non-consumption intact).
  * Specify typed local + hosted review handoff into `gsd-interview-me (mode: remediation)` and controller-owned persistence of `.gsd/runtime/receipts/review/{shipment_id}-extension-grant.json` + guarded Checkpoint V1 on dark-mode halt (`P-017`) and `P-013.6` `ship.escalation` grounding (symmetrically for Orchestrator and standalone Ship via explicit `P-010` read-only `mode: remediation` carve-out in `workflow-policies.md(.tmpl)`).
  * Perform Constitution Governance amendment protocol in `constitution.instructions.md(.tmpl)`: bump `Version: 1.1.1 -> 1.2.0`, record amendment rationale & sync impact report, append corresponding amendment row in `workflow-policies.md(.tmpl)`, preserve `{{#TOOL_SCOPE}}` blocks & escaped `\{\{VAR\}\}`, and refresh `.gsd/harness-manifest.yaml`.
* **Verification**:
  * `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers) and `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations).

### U5 (247.005-T): Add windowed 13-surface remediation interview contract tests, skill-ref parity checks & C1-failing auto-deferral dry-run fixture

* **Depends on**: `U4` (`247.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/verifyworkspace/remediation_interview_contract_test.go`
  * `internal/verifyworkspace/skillrefs_test.go`
* **Changes**:
  * Use section-scoped/windowed assertions verifying all 13 enumerated paired template and dogfood surfaces agree on the 2-cycle review-fix cap, constitution version `1.2.0` + sync impact report, `P-010` read-only `mode: remediation` carve-out, `P-017` dark-mode no-auto-assume halt, `P-021 C4` 4-disposition lock + non-expansion of `owned_paths`, while preserving `MAXIMUM_RETRY_THRESHOLD = 3`, `build-feature = 5`, `fix-ci = 5`, and `Post-Fix Delta Check` non-consumption.
  * Keep `skillrefs_test.go` grounded strictly in declared installed/template skill presence (no hardcoded capability-pack allowlist).
  * Add dry-run fixture test confirming pure `P-021 C1`-failing Cycle-2 residuals emit `AUTO_DEFER_C2` without emitting `REMEDIATION_INTERVIEW_REQUIRED`.
* **Verification**:
  * `go test -count=1 ./internal/ops/... ./internal/verifyworkspace/...`

## Plan Hardening (`P-006`)

* **Required**: `yes` (mutates circuit-breaker ceilings, dark-mode halt gates, constitution version `1.2.0`, and 13 paired governance surfaces).
* **Safety Posture (Principle VIII)**: `careful` + `freeze-scope`.
* **Consulted Learnings & Instructions**: All 12 `compound_refs` in frontmatter plus `.github/instructions/strict-safety.instructions.md`, `.github/instructions/constitution.instructions.md`, `.github/policies/workflow-policies.md`.
* **P-012 Review Gate Carry-Forward**: `dispatch_mode: multi-agent`, `decision: PASS` (recorded in `docs/reviews/2026-12-05-s2-two-cycle-review-remediation-loop-plan-review.md` upon Pass 2 admission).
* **Invariants**:
  * `INV-S2-1`: `MAXIMUM_RETRY_THRESHOLD = 3`, `build-feature = 5`, `fix-ci = 5`, and `Post-Fix Delta Check` non-consumption are never altered.
  * `INV-S2-2`: `mode: remediation` is strictly read-only, never allows `[ASSUMED]` auto-continuation in dark mode (enforced mechanically in Go + prose), and never authorizes net-new requirements or `owned_paths` expansion (`P-021 C4`).
  * `INV-S2-3`: Pure `P-021 C1`-failing findings (excluding in-diff `P0` security/containment/behavioral defects) bypass remediation interview and flow through standard `P-021 C2`/`C5` capture.
* **Rollback Plan**: Single-branch (`feat/two-cycle-review-remediation-loop`) revert prior to merge.

### ProposedAction / ActionRisk Ledger

| ID | summary | targets | change_kind | rollback | ActionRisk | approval_required | ActionResult |
|---|---|---|---|---|---|---|---|
| `PA-S2-1` | Enforce binding `MaxReviewFixCycles = 2`, cumulative extension cap, mechanical dark-mode halt & R4 signals in Go | `internal/ops/{reviewgovernance,reviewfixdag}*.go`, `internal/cli/review_cmd*.go` | `governance_engine_enforcement` | `git revert` on `feat/two-cycle-review-remediation-loop` | `moderate` | `false` | `planned` |
| `PA-S2-2` | Add read-only `mode: remediation`, bump Constitution to `1.2.0`, and align all 13 paired governance/policy/agent surfaces | `templates/**`, `.github/**`, `AGENTS.md`, `.gsd/harness-manifest.yaml` | `constitution_and_governance_amendment` | `git revert` restoring Constitution `1.1.1` and 13 paired surfaces | `high` | `true` | `planned` |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-12-05-s2-two-cycle-review-remediation-loop-plan-review.md`.
