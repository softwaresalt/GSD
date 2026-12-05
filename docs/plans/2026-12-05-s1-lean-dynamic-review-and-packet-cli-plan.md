---
plan_id: "s1-lean-dynamic-review-and-packet-cli"
revision: 2
plan_revision: 2
title: "S1: Lean Dynamic Adversarial Review, Packet & Fix-DAG CLI, Engram-First Impact, and Read-Only Git MCP Projections"
doc_type: "plan"
source: "docs/product-specs/2026-12-05-ship-velocity-and-two-cycle-review-intent.md"
deliberation_ref: "docs/decisions/2026-12-05-ship-velocity-and-two-cycle-review-deliberation.md"
date: "2026-12-05"
created_at: "2026-12-05T18:10:00Z"
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
enforce_session_per_shipment: true
implementation_branch: "feat/lean-dynamic-review-and-packet-cli"
stash_entries:
  - "77D8685F"
compound_refs:
  - "docs/compound/093-S-review-loop-convergence.md"
  - "docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md"
  - "docs/compound/2026-05-05-agent-tool-list-completeness.md"
  - "docs/compound/2026-05-06-template-variable-escaping-in-docs.md"
  - "docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
  - "docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md"
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
  - "docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md"
  - "docs/compound/2026-10-28-review-authority-admission-pitfalls.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
review_manifest: docs/reviews/2026-12-05-s1-lean-dynamic-review-and-packet-cli-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-12-05-s1-lean-dynamic-review-and-packet-cli-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-12-05-s1-lean-dynamic-review-and-packet-cli-plan-review.md"
---

# Implementation Plan (S1): Lean Dynamic Adversarial Review, Packet & Fix-DAG CLI, Engram-First Impact & Git MCP Projections

## Problem Frame

End-of-Ship adversarial review currently dispatches up to 10 overlapping personas over the full branch diff on every cycle (including tiny 3-file Cycle `2+` bug fixes), relies on brittle free-text `REVIEWER_ACK` parsing and working-tree snapshot copies vulnerable to Windows `core.autocrlf` drift, lacks Go dogfood's `go-reviewer.agent.md` (still dispatching legacy `Python Reviewer`), and executes remediation sequentially without machine-checked disjoint file waves.

Shipment **S1** (`77D8685F` R4–R9 + crystallized decisions `D1–D9`, `D12b`) lands first in the `S1 -> S2 -> S3 -> S4` chain so Shipments S2, S3, and S4 immediately inherit 60–70% faster parallel dynamic reviews, Cycle `2+` 2-persona delta re-reviews, a single reusable Engram-first impact provider (shared by S3), and P-016-safe parallel fix-DAG waves inside one fresh `combined`-mode Ship session on semantic branch `feat/lean-dynamic-review-and-packet-cli` (`BRANCH_CONTAINS_BACKLOG_ID` / `74AF1E14`).

## Requirements Trace

| Requirement / Decision | Summary | Implementation Units |
|---|---|---|
| `77D8685F` R4–R6; `D3–D6` | Core Triad (`Correctness`, `Security`, cross-model `rubber-duck` inheriting maintainability) + dynamic extension-based language reviewer (dogfood `go-reviewer.agent.md`) + evidence-gated `Scope Boundary Auditor` + pared-down scenario-gated `Constitution Reviewer` (Principles V, VI, VII [NON-NEGOTIABLE], VIII + semantic policy/instruction drift; omitted principles mapped 1:1 to deterministic gates/personas) + diff-triggered `Concurrency`/`Architecture`/`Template Integrity`/`Schema-CLI-Docs`/`Agent-Native Parity` + phase-gated `Evidence Consistency` + Tier-B `docs-only` override | `U1`, `U2`, `U7`, `U8`, `U9` |
| `77D8685F` R7–R8; `D2`, `D7`, `D9`, `D12b` | `gsd review prepare-packet`, `validate-verdict`, `record-cycle`, and `plan-fixes` (`fix_dag.json` requiring complete canonical write sets, serializing uncertain/overlapping fixes, max 3 workers in single worktree per P-016), reusable Engram-first `ImpactProvider` in `internal/testgraph/engram_impact.go` (injected into `ops` with zero import cycle; `ENGRAM_WORKSPACE` bound; `HEAD` freshness checked; 1-hop default expanding to transitive on exported signature/type diff), canonical 1-based `review_pass` vs. 0-based `fix_cycles_completed`, durable shipment-scoped `.gsd/runtime/receipts/review/{shipment_id}.json`, caller-authenticated `json:"-"` `CallerAuthorityCycle1Proof` for `MinAdversarialDeltaDistinctModels = 2` | `U1`, `U2`, `U3`, `U4`, `U7`, `U8`, `U9` |
| `77D8685F` R9; `D8` | Containment-validated read-only `git_diff` (scalar `paths` `ParamString`) and `git_show_blob` MCP projections (`MCP: true`) via dedicated `RegisterGitReadOperations`, synced atomically via `ProjectionAllowlist()` across `cli.go`, `verify.go`, `.mcp.json`, `cli_test.go`, and reviewer `tools:` frontmatter | `U5`, `U6`, `U7`, `U8`, `U9` |

## Implementation Units (`9` Width-Isolated Tasks Across `6` Strictly Monotonic Waves)

Every behavioral Go unit (`U1..U6`) owns `<= 4` files (`harness-surface:harness-architect`, `<= 2h` scope) and leaves `go test ./...` green at every commit boundary; zero Go import cycles (`internal/ops` never imports `internal/testgraph` or `internal/gates`). Pre-switch test compatibility (`U7`), homogeneous template/mirror updates (`U8`, `batch-homogeneity:mechanical`), and post-switch strict lock-down contract tests (`U9`) carry `harness-surface:none`.

### U1 (246.001-T): Implement LF-normalized Git-object review packet exporter and deterministic dynamic roster engine in internal/ops/reviewpacket.go

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/ops/reviewpacket.go`
  * `internal/ops/reviewpacket_test.go`
* **Changes**:
  * Define dependency-safe `ImpactProvider` interface (`ResolveImpact(ctx, workspace, baseOID, headOID, deltaPaths) (ImpactNeighborhood, error)`) and local `isOptionLikeRef` / lexical POSIX path validator inside `internal/ops` (zero imports of `internal/testgraph` or `internal/gates`).
  * Implement `PrepareReviewPacket(ctx, workspace, impactProvider, opts)`:
    * Resolve `base` and `head` to canonical 40-hex commit OIDs via `ExecFixedArgv` with scrubbed Git env (`GIT_DIR`/`GIT_WORK_TREE` stripped) and `--no-ext-diff --no-textconv --no-color`.
    * Create `.gsd/runtime/tmp/review-packet/{head_oid}/` strictly via component-wise `os.Root` / `ResolveContainedPath` (rejecting symlinks/reparse points and unsafe names); cap file count (`maxReviewPayloadFiles`) and byte size (`maxReviewPayloadBytes`).
    * Export LF-normalized committed blobs (`git show {head_oid}:{path}`), never materializing Git symlinks (`mode 120000` emitted as safe text metadata) and skipping gitlinks (`mode 160000`). Write `branch.diff`, `delta.diff` (`review_pass >= 2`), `impact_neighborhood.json`, `required_roster.json`, and `escape_checks.json`.
  * Implement deterministic dynamic roster engine: Core Triad (`Correctness Reviewer`, `Security Reviewer` skipped ONLY when `ResolveReviewProseRoots` + `ClassifyReviewFindingTier` proves all changed files are regular `100644` `ReviewTierSemantic` prose excluding `docs/closure/evidence/**`, cross-model `rubber-duck`), dynamic extension language reviewer (`*.go` -> `Go Reviewer`, `*.py`/`*.ts`/`*.tsx`/`*.js`/`*.rs` when installed), `Concurrency Reviewer`, `Architecture Strategist` (Cycle 1 `>3` pkgs / new module / public CLI-schema-MCP contract; Cycle `2+` only if remediation adds a new package), `Template Integrity Reviewer`, `Schema-CLI-Docs Coupling Reviewer`, `Agent-Native Parity Reviewer`, evidence-gated `Scope Boundary Auditor` (Stage `plan-review`, Cycle-1 `>3` pkgs or `>5` files, or new CLI flags/config keys/schemas; never small Cycle `2+` bug fixes), scenario-gated pared `Constitution Reviewer` (policies/instructions/governance ops/dependency manifests only), phase-gated `Evidence Consistency Reviewer`, and `docs-only` override (`Evidence Consistency Reviewer` + `rubber-duck`, flagged `docs_only_tier_b: true`).
* **Verification**:
  * `saw_red`: `go test -count=1 ./internal/ops/... -run "TestPrepareReviewPacket|TestDynamicRoster"` fails before implementation.
  * `green_after_red`: all tests pass (`<1s` packet build, CRLF-immune Git blob normalization, `120000`/`160000` safety, Tier-A prose exclusion, dynamic roster matrix).

### U2 (246.002-T): Implement strict JSON verdict validator, Fix-DAG planner, durable shipment cycle receipt, and Cycle 2+ delta coverage matrix in internal/ops

* **Depends on**: `U1` (`246.001-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (3):
  * `internal/ops/reviewfixdag.go`
  * `internal/ops/reviewfixdag_test.go`
  * `internal/ops/reviewgovernance.go`
* **Changes**:
  * Add `internal/ops/reviewfixdag.go`:
    * `ValidateReviewerVerdict(raw []byte, expected ReviewerExpectation)`: pre-checks `utf8.Valid(raw)`, supports caller-bound envelope wrapping leaf persona JSON arrays (preserving `TestReviewTierPrecedenceContract` & existing `ValidateReviewerPayloadPreflight` path/fingerprint/tombstone checks), requires `schema_version`, `persona`, `review_pass` (1-based), `fix_cycles_completed` (0-based), `ack_head_sha` (40-hex), `scope_mode` (`full_branch` | `delta`), `verdict` (`PASS` | `FAIL`), and `findings[]` with required `*bool` `c1_in_scope` (reject `nil`/missing).
    * Durable shipment-scoped cycle receipt store under `.gsd/runtime/receipts/review/{shipment_id}.json` (outside 24h-pruned `tmp/`, component-wise contained + lock leaf via canonical workspace identity, propagating non-ENOENT read errors) binding Cycle 1 `(subject_id, base_oid, cycle1_head_oid, distinct_model_routes)` and subsequent fix commits + untouched-file `PASS` continuity.
    * `PlanReviewFixes(findings, impactEdges, maxWorkers=3)` emitting `fix_dag.json`: requires complete canonical `owned_paths` (including colocated tests/generated outputs) for every in-scope `P0`/`P1` node, enforces `maxWorkers <= 3`, fails closed on overlapping write sets in any parallel wave, and serializes uncertain or import-dependent work into sequential waves.
  * Update `internal/ops/reviewgovernance.go`:
    * Add `const MinAdversarialDeltaDistinctModels = 2` and caller-authenticated `json:"-"` `CallerAuthorityCycle1Proof` + `CallerAuthorityDocsOnlyTierB` on `ReviewCoverageRequest` (rejecting any untrusted JSON-supplied downgrade).
    * Admit `>= 2` distinct authenticated model routes on `Cycle >= 2` ONLY when `CallerAuthorityCycle1Proof` proves a qualifying `>=3`-model Pass 1 for the same `SubjectID` whose `Cycle1HeadOID` is a Git ancestor of current `HEAD`; admit 2-persona Tier-B `docs_only` route strictly when `CallerAuthorityDocsOnlyTierB` is true (never granting Cycle-1 code-review delta credit for a later docs-to-code transition).
    * Separate persona assignment from distinct-model counting so rosters with `len(personas) > len(routes)` assign every selected persona without omission.
* **Verification**:
  * `saw_red`: `go test -count=1 ./internal/ops/... -run "TestValidateReviewerVerdict|TestPlanReviewFixes|TestDurableReviewCycleReceipt"` fails before implementation.
  * `green_after_red`: all verdict, DAG disjointness/serialization, durable receipt, and Cycle-2+ downgrade-resistance tests pass.

### U3 (246.003-T): Implement reusable Engram-first ImpactProvider with testgraph fallback and reviewgovernance matrix tests

* **Depends on**: `U2` (`246.002-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (3):
  * `internal/testgraph/engram_impact.go`
  * `internal/testgraph/engram_impact_test.go`
  * `internal/ops/reviewgovernance_test.go`
* **Changes**:
  * Implement `NewEngramFirstImpactProvider` in `internal/testgraph/engram_impact.go` (reused directly by S1 `review_cmd.go` AND S3 `workflow_cmd.go` — zero duplicate AST parsers):
    * Force-set `ENGRAM_WORKSPACE=<resolved workspace root>` on every `engram` subprocess (`ExecFixedArgv` + `--`/option-like rejection on all diff-derived args, bounded output).
    * Verify Engram index freshness against committed `HEAD`; resolve 1-hop direct callers via `engram map-code` / `engram impact` / `engram query-graph` when exported signatures are unchanged, auto-expanding to transitive reverse-deps when exported signatures/types change in `delta.diff`.
    * On Engram unavailability/degradation/staleness, fall back cleanly to `internal/testgraph` with explicit `source: "testgraph_fallback"` and `symbol_level_proven: false` metadata so callers know fallback is package-level.
  * Add `internal/ops/reviewgovernance_test.go` unit tests covering `MinAdversarialDeltaDistinctModels = 2` (admitted with valid ancestor Pass-1 proof, rejected on foreign/stale/JSON-spoofed proof), Tier-B `docs-only`, docs-to-code transition, and `len(personas) > len(routes)` full coverage.
* **Verification**:
  * `go test -count=1 ./internal/testgraph/... ./internal/ops/... -run "TestEngramFirstImpact|TestBuildReviewCoverageMatrix"`

### U4 (246.004-T): Expose gsd review prepare-packet, validate-verdict, record-cycle, and plan-fixes CLI commands

* **Depends on**: `U3` (`246.003-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/cli/review_cmd.go`
  * `internal/cli/review_cmd_test.go`
* **Changes**:
  * Wire `gsd review prepare-packet`, `validate-verdict`, `record-cycle`, and `plan-fixes` in `internal/cli/review_cmd.go` behind thin CLI handlers delegating to `internal/ops` and injecting `testgraph.NewEngramFirstImpactProvider`.
  * Persist and load shipment-scoped `.gsd/runtime/receipts/review/{shipment_id}.json`, populate caller-authenticated `CallerAuthorityCycle1Proof` (verifying `merge-base --is-ancestor`), derive `CallerAuthorityDocsOnlyTierB` directly from the committed `(baseOID, headOID)` tree via `U1`'s `ResolveReviewProseRoots` + `ClassifyReviewFindingTier` (never trusting packet JSON), test docs-only admission and docs-to-code transition rejection through the CLI, compute Cycle `2+` dispatch set (originating `FAIL` persona(s) + `rubber-duck` + conditional `Security`/`Concurrency` only on uncleared delta tokens), and support `--format toon|json|text`.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestReview"`

### U5 (246.005-T): Implement and unit-test read-only containment-validated git_diff and git_show_blob MCP ops (inactive until U6)

* **Depends on**: `U1` (`246.001-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/ops/gitops_mcp.go`
  * `internal/ops/gitops_mcp_test.go`
* **Changes**:
  * Implement `RegisterGitReadOperations(reg *Registry)` (separate from `RegisterReviewOperations` so `reviewops_test.go` stays untouched, and NOT wired into `DefaultRegistry` yet so `go test ./...` and `.mcp.json` allowlist parity stay 100% green at `U5`'s commit) registering `git_diff` (`base_rev`, `head_rev`, optional scalar CSV `paths` `ParamString`, optional `max_bytes` clamped to hard `1 MiB` server ceiling) and `git_show_blob` (`rev`, `path`, optional `max_bytes` clamped to hard `256 KiB` server ceiling) with `MCP: true`.
  * Validate revs by rejecting `:`, `@{`, `..`, control chars, and option-like prefixes, resolving strictly via `git rev-parse --verify --end-of-options <rev>^{commit}`; validate paths as lexical repo-relative POSIX paths (rejecting `..`, leading `/`, `\`, `:`, `.git/`, NUL, Windows unsafe names); execute via `ExecFixedArgv` with scrubbed Git env, `--no-ext-diff --no-textconv --no-color`, `--` separator, `limit+1` bounded reader saturation with explicit `truncated: true` marker, LF normalization, and binary (`NUL`) rejection.
* **Verification**:
  * `go test -count=1 ./internal/ops/... -run "TestGitReadMCP"`

### U6 (246.006-T): Atomically activate RegisterGitReadOperations across cli.go, verify.go, .mcp.json, and cli_test.go

* **Depends on**: `U5` (`246.005-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `S` / `low`
* **Files affected** (4):
  * `internal/cli/cli.go`
  * `internal/verifyworkspace/verify.go`
  * `internal/cli/cli_test.go`
  * `.mcp.json`
* **Changes**:
  * Wire `ops.RegisterGitReadOperations(reg)` atomically into both `internal/cli/cli.go` and `internal/verifyworkspace/verify.go` (keeping `ProjectionAllowlist()` as the single source of truth consumed by `scaffold_surfaces.go`), update `.mcp.json` `mcpServers.gsd.tools` and `TestProductionRegistryAllowlistMatchesMCPConfig` (`cli_test.go`) in the same commit to the exact 5 projected tools (`checkpoint_scan`, `git_diff`, `git_show_blob`, `review_record-result`, `review_recover-recording`).
* **Verification**:
  * `go test -count=1 ./internal/cli/... ./internal/verifyworkspace/... -run "TestProductionRegistryAllowlist|TestOperationSubstrate"`

### U7 (246.007-T): Prepare transitional wave4 and tier-precedence contract tests for Go Reviewer and read-only Git MCP reviewer tools

* **Depends on**: `U4` (`246.004-T`), `U6` (`246.006-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/verifyworkspace/wave4_prompt_diet_and_surfaces_contract_test.go`
  * `internal/verifyworkspace/review_tier_precedence_contract_test.go`
* **Changes**:
  * Add transitional support in `wave4TemplateForAgent` (`case "go-reviewer", "python-reviewer":` -> `technology-reviewer.agent.md.tmpl`), admit `gsd/git_diff` and `gsd/git_show_blob` in reviewer `wave4ExpectedTools`, and generalize the legacy Python assertion in `review_tier_precedence_contract_test.go` so `go test ./...` stays 100% green both before and immediately after `U8` migrates the templates and dogfood mirrors.
* **Verification**:
  * `go test -count=1 ./internal/verifyworkspace/... -run "TestWave4|TestReviewTierPrecedence"`

### U8 (246.008-T): Update review, plan-review, Ship, dark-mode, and persona templates + dogfood mirrors

* **Depends on**: `U7` (`246.007-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:none`
* **Batch Homogeneity**: `batch-homogeneity:mechanical`
* **Size / Complexity**: `M` / `low`
* **Files affected** (23):
  * `templates/skills/review/SKILL.md.tmpl`
  * `.github/skills/review/SKILL.md`
  * `.github/skills/plan-review/SKILL.md` *(regenerated from `templates/skills/plan-review/SKILL.md.tmpl` so `plan-review` targets `go-reviewer.agent.md`, never deleted `python-reviewer.agent.md`)*
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `templates/skills/gsd-dark-mode/SKILL.md.tmpl`
  * `.github/skills/gsd-dark-mode/SKILL.md`
  * `templates/agents/adversarial-review.agent.md.tmpl`
  * `.github/agents/subagents/adversarial-review.agent.md`
  * `templates/instructions/adversarial-review.instructions.md.tmpl`
  * `.github/instructions/adversarial-review.instructions.md`
  * `templates/agents/review/constitution-reviewer.agent.md.tmpl`
  * `.github/agents/subagents/constitution-reviewer.agent.md`
  * `templates/agents/review/scope-boundary-auditor.agent.md.tmpl`
  * `.github/agents/subagents/scope-boundary-auditor.agent.md`
  * `templates/agents/review/correctness-reviewer.agent.md.tmpl`
  * `.github/agents/subagents/correctness-reviewer.agent.md`
  * `templates/agents/review/security-reviewer.agent.md.tmpl`
  * `.github/agents/subagents/security-reviewer.agent.md`
  * `templates/agents/review/technology-reviewer.agent.md.tmpl`
  * `.github/agents/subagents/go-reviewer.agent.md`
  * `.github/agents/subagents/python-reviewer.agent.md` *(remove stale dogfood Python reviewer from Go workspace; operator-approved destructive action `PA-S1-3`)*
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Update `review/SKILL.md(.tmpl)`, `_ship.agent.md(.tmpl)` (preserving `{{#TOOL_SCOPE}}` blocks & escaped `\{\{VAR\}\}`), `gsd-dark-mode/SKILL.md(.tmpl)`, `adversarial-review.agent.md(.tmpl)` + installed mirror, and `adversarial-review.instructions.md(.tmpl)` + installed mirror: mandatory parallel subagent reviewer fan-out, `gsd review prepare-packet` / `validate-verdict` / `record-cycle` / `plan-fixes`, Ship single-worktree parallel disjoint-file fix waves (`<= 3` workers, strictly file-edit-only within node `owned_paths`, zero `git`/`.backlogit/`/`.gsd/` worker mutations, post-wave `git diff --name-only` containment check before Ship's single consolidated verification + commit), retire `Maintainability Reviewer` into frontier `rubber-duck`, preserve `Post-Fix Delta Check` non-consumption.
  * Pare `constitution-reviewer.agent.md(.tmpl)` strictly to Principles V, VI, **VII (NON-NEGOTIABLE)**, VIII + semantic policy/instruction drift (explicitly mapping I/II/III/IV/IX/X/XI to their deterministic gates/personas); add evidence-gated trigger rules to `scope-boundary-auditor.agent.md(.tmpl)`.
  * Grant `gsd/git_diff, gsd/git_show_blob` in reviewer `tools:` frontmatter (`correctness-reviewer`, `security-reviewer`, `technology-reviewer` + mirrors), generate `.github/agents/subagents/go-reviewer.agent.md`, regenerate `.github/skills/plan-review/SKILL.md` so every required persona resolves to an installed agent, remove stale dogfood `python-reviewer.agent.md`, and refresh LF-normalized `.gsd/harness-manifest.yaml` checksums.
* **Verification**:
  * `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers) and `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations).

### U9 (246.009-T): Lock down strict lean dynamic review, 251-S defect-class fixture, and Go Reviewer contract tests in internal/verifyworkspace

* **Depends on**: `U8` (`246.008-T`)
* **Cadence**: `per_task_full`
* **Wave**: `6`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/verifyworkspace/lean_review_contract_test.go`
  * `internal/verifyworkspace/wave4_prompt_diet_and_surfaces_contract_test.go`
* **Changes**:
  * Add `lean_review_contract_test.go` asserting Core Triad + dynamic extension routing (`go-reviewer.agent.md` present, stale `python-reviewer.agent.md` absent, every persona referenced by `review` and `plan-review` resolves to an installed `.github/agents/subagents/*.agent.md`), pared `Constitution Reviewer` (V/VI/VII/VIII + policy drift; I/II/III/IV/IX/X/XI mapped to deterministic gates), evidence-gated `Scope Boundary Auditor`, parallel fan-out + single-worktree `fix_dag.json` worker containment rules, and synthetic `251-S` defect fixtures (`U4`, `U7`, `U8`, `U11`, `U12`, `SourceKind` `P0`) routed to the 3–5 dynamic roster.
  * Tighten `wave4_prompt_diet_and_surfaces_contract_test.go` post-migration to require `go-reviewer` and exact `gsd/git_diff`, `gsd/git_show_blob` reviewer tool parity.
* **Verification**:
  * `go test -count=1 ./internal/verifyworkspace/...`

## Plan Hardening (`P-006`)

* **Required**: `yes` (mutates review governance, MCP allowlist, paired agent/skill templates, and removes stale dogfood `python-reviewer.agent.md`).
* **Safety Posture (Principle VIII)**: `careful` + `freeze-scope`.
* **Consulted Learnings & Instructions**: All 12 `compound_refs` in frontmatter plus `.github/instructions/strict-safety.instructions.md`, `.github/instructions/constitution.instructions.md`, `.github/policies/workflow-policies.md`.
* **P-012 Review Gate Carry-Forward**: `dispatch_mode: multi-agent`, `decision: PASS` (recorded in `docs/reviews/2026-12-05-s1-lean-dynamic-review-and-packet-cli-plan-review.md` upon Pass 2 admission).
* **Invariants**:
  * `INV-S1-1`: `PrepareReviewPacket` and `git_diff`/`git_show_blob` read strictly from committed Git objects (`--no-ext-diff --no-textconv`, scrubbed Git env), reject option-like/colon/traversal refs & paths, and enforce hard byte caps.
  * `INV-S1-2`: `BuildReviewCoverageMatrix` requires `>=3` distinct authenticated models on Cycle 1 for code/Tier-A diffs, admits the 2-persona Tier-B `docs_only` route ONLY when caller-derived `CallerAuthorityDocsOnlyTierB` is proven from committed `(baseOID, headOID)` (never granting Cycle-1 code-review delta credit for a later docs-to-code transition), and admits `2` distinct models on Cycle `2+` ONLY via caller-authenticated `json:"-"` `CallerAuthorityCycle1Proof` backed by durable `.gsd/runtime/receipts/review/{shipment_id}.json` + Git ancestry.
  * `INV-S1-3`: `PlanReviewFixes` fails closed on overlapping write sets in any parallel wave; Ship's parallel fix workers (`<=3`) are strictly file-edit-only within node `owned_paths` inside the single active worktree (`P-016`) with a mandatory post-wave `git diff --name-only` containment check before Ship's single commit.
  * `INV-S1-4`: `Post-Fix Delta Check` non-consumption contract (`review_pattern_learning_contract_test.go`) and zero Go import cycles remain 100% green.
* **Rollback Plan**: Single-branch (`feat/lean-dynamic-review-and-packet-cli`) revert prior to merge; `.gsd/runtime/tmp/review-packet/` is gitignored transient scratch.

### ProposedAction / ActionRisk Ledger

| ID | summary | targets | change_kind | rollback | ActionRisk | approval_required | ActionResult |
|---|---|---|---|---|---|---|---|
| `PA-S1-1` | Add read-only Git object packet, Fix-DAG, Engram-first impact, and Cycle 2+ governance engine | `internal/ops/{reviewpacket,reviewfixdag,reviewgovernance}*.go`, `internal/testgraph/engram_impact*.go`, `internal/cli/review_cmd*.go` | `additive_code_and_governance` | `git revert` on `feat/lean-dynamic-review-and-packet-cli` | `moderate` | `false` | `planned` |
| `PA-S1-2` | Project read-only `git_diff` & `git_show_blob` into `gsd mcp`, `cli.go`, `verify.go`, and `.mcp.json` | `internal/ops/gitops_mcp*.go`, `internal/cli/cli*.go`, `internal/verifyworkspace/verify.go`, `.mcp.json` | `mcp_allowlist_expansion` | `git revert` restoring 3-tool allowlist | `moderate` | `false` | `planned` |
| `PA-S1-3` | Update paired review/Ship/persona templates, generate `go-reviewer.agent.md`, and delete stale tracked `.github/agents/subagents/python-reviewer.agent.md` | `templates/**`, `.github/**`, `.gsd/harness-manifest.yaml` | `template_parity_and_tracked_file_deletion` | `git checkout main -- .github/agents/subagents/python-reviewer.agent.md` + branch revert | `destructive` | `true` | `planned` |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-12-05-s1-lean-dynamic-review-and-packet-cli-plan-review.md`.
