---
plan_id: "s4-windows-runtime-hygiene-and-routing-attestation"
revision: 2
plan_revision: 2
title: "S4: Windows Startup Temp Auto-Pruning, CLI-First MCP Shadow-Copy, Orchestrator P-013.5 Routing Attestation & Polyglot Parity"
doc_type: "plan"
source: "docs/product-specs/2026-12-05-ship-velocity-and-two-cycle-review-intent.md"
deliberation_ref: "docs/decisions/2026-12-05-ship-velocity-and-two-cycle-review-deliberation.md"
date: "2026-12-05"
created_at: "2026-12-05T18:16:00Z"
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
enforce_session_per_shipment: true
implementation_branch: "feat/windows-runtime-hygiene-and-routing-attestation"
depends_on_shipments:
  - "S3"
stash_entries:
  - "77D8685F"
compound_refs:
  - "docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md"
  - "docs/compound/2026-05-05-harness-config-round-trip-requirement.md"
  - "docs/compound/2026-05-06-template-variable-escaping-in-docs.md"
  - "docs/compound/2026-05-07-backlogit-shipment-status-constraints.md"
  - "docs/compound/2026-08-01-invocation-time-model-routing-enforcement.md"
  - "docs/compound/2026-08-05-116-S-copilot-escalation-and-ci-default-branch-fail-open.md"
  - "docs/compound/2026-08-12-windows-stale-process-exe-old-detection.md"
  - "docs/compound/2026-08-15-checksum-drift-fix-correctly-surfaces-preexisting-self-hosted-customization.md"
  - "docs/compound/2026-08-30-github-actions-push-event-github-head-ref-empty-string-not-absent.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-10-10-operator-staged-config-carry-forward-and-route-pin-cascade.md"
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
  - "docs/compound/2026-10-28-powershell-linux-containment-ci-counts-legacy-variable-seeding.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/p013-orchestrator-model-routing.md"
review_manifest: docs/reviews/2026-12-05-s4-windows-runtime-hygiene-and-routing-attestation-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-12-05-s4-windows-runtime-hygiene-and-routing-attestation-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-12-05-s4-windows-runtime-hygiene-and-routing-attestation-plan-review.md"
---

# Implementation Plan (S4): Windows Runtime Hygiene, CLI-First MCP Shadow-Copy, Orchestrator `P-013.5` Routing Attestation & Polyglot Parity

## Problem Frame

On Windows, (1) running `gsd mcp` directly from `.\.bin\gsd.exe` holds an exclusive OS image lock (`ERROR_SHARING_VIOLATION`) that blocks `go build -o .bin/gsd.exe` and `gsd update`, while thousands of unpruned `.gsd/runtime/tmp/go-build*` directories amplify Windows Defender handle-close latency; (2) depth-1 `_Stage`, `_Ship`, and review subagents lack a machine-verifiable `P-013.5` routing attestation envelope cross-checked against live `H6` config; and (3) customer workspaces across Go, `node-ts`, `python`, and `rust` need symmetric template/stack-pack/CI hooks inheriting S1–S3 velocity contracts.

Shipment **S4** (`77D8685F` R12–R14 + crystallized decisions `D6`, `D9`, `D11`; queued with explicit `blocks` edge on **S3**) keeps `.\.bin\gsd.exe` unrenamed and CLI-first while centralizing BOTH containment-safe 24h runtime temp pruning AND atomic Windows MCP shadow-copy staging in one hardened Go engine (`gsd runtime maintain`, called by `start.{ps1,sh}`, `gsd install`, and `gsd update`), updates `internal/verifyworkspace/verify.go` BEFORE migrating `.mcp.json`, adds machine-verifiable `gsd routing verify-attestation` with non-nil agent site registration, and delivers Go + polyglot stack-pack/CI parity inside one fresh `combined`-mode Ship session on semantic branch `feat/windows-runtime-hygiene-and-routing-attestation`.

## Requirements Trace

| Requirement / Decision | Summary | Implementation Units |
|---|---|---|
| `77D8685F` R12; `D11` | Single hardened Go engine (`gsd runtime maintain` + `internal/deploy`) owning: (a) containment-safe bottom-up 24h pruning strictly under `$RepoRoot/.gsd/runtime/tmp` (`go-build*`, `review-packet/*` — never an overridden `AGENT_TEMP_DIR`, never wiping durable `.gsd/runtime/receipts/review/*`, verifying every ancestor & nested child against symlinks/reparse points via `os.OpenRoot`), and (b) locked atomic Windows shadow-copy `.gsd/runtime/mcp-bin/gsd.exe` (`AcquireRuntimeActivationLock`, stage-fsync-SHA256-rename, `.old` rotation + traceable logs) wired across `RunInstall`/`ScaffoldWorkspaceSurfaces`, `RunUpdateContext`, `start.ps1(.tmpl)`, and `internal/verifyworkspace/verify.go` (`operationSubstrateCommandAllowed`) | `U1`, `U2`, `U3`, `U4`, `U5` |
| `77D8685F` R13 | Non-nil agent site registry in `buildRoutingDocument` + `gsd routing verify-attestation` cross-checking envelope `config_sha256`, live `H6` schema validation, `resolved_route`, and explicit `operator_override_provenance` (forbidden under `dark_factory: true`), propagated across `_orchestrator`, `_stage`, `_ship`, and `review/SKILL.md` within `wave4TokenContract` ceilings | `U3`, `U6`, `U7` |
| `77D8685F` R14; `D6`, `D9` | Go (first-class) + polyglot (`node-ts`, `python`, `rust`) Engram-first selective test & lean-review hooks across `templates/instructions/technology-{go,typescript,python,rust}.instructions.md.tmpl`, `.github/instructions/go.instructions.md`, `templates/ci/ci.yml.tmpl`, and `.github/workflows/ci.yml` (`{{CI_DEFAULT_BRANCH}}` fail-closed, `GITHUB_HEAD_REF == ""`, no schema `1.5.0` bump) | `U6`, `U7` |

## Implementation Units (`7` Width-Isolated Tasks Across `6` Strictly Monotonic Waves)

### U1 (249.001-T): Implement locked atomic Windows MCP shadow-copy staging and bottom-up 24h temp pruner wired into install/update (stage-only before U2 verifier admission) (R12, D11)

* **Depends on**: none *(shipment S4 is queued with `blocks` edge on S3)*
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/deploy/activate.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * Add `StageWindowsMCPShadowCopy(workspaceRoot, srcBinary)` in `internal/deploy/activate.go`:
    * Reuses `AcquireRuntimeActivationLock`, verifies component-by-component non-reparse-point regular-file/dir containment on `<workspace_root>`, `.bin`, `.\.bin\gsd.exe`, `.gsd`, `.gsd/runtime`, `.gsd/runtime/mcp-bin`, target `gsd.exe`, and every `*.old` candidate (keeping `.\.bin\gsd.exe` unrenamed and untouched).
    * Stages atomically to a temp file in `.gsd/runtime/mcp-bin/`, `fsync`s, verifies post-copy SHA-256 against `srcBinary`, renames any running prior copy aside to `gsd.<pid>.<nonce>.old` (degrading cleanly with a traceable diagnostic warning if `.old` rename is blocked, never failing `.\.bin\gsd.exe` CLI usage), atomically renames staged copy into `gsd.exe`, and prunes unlocked `*.old` files with traceable logs.
  * Add `PruneStaleRuntimeTmp(workspaceRoot, maxAge=24*time.Hour)` in `internal/deploy/activate.go` strictly anchored to `<workspace_root>/.gsd/runtime/tmp` (never honoring an overridden `AGENT_TEMP_DIR`): opens root via `os.OpenRoot`, verifies every ancestor (`.gsd`, `.gsd/runtime`, `.gsd/runtime/tmp`, `review-packet`) and every nested entry via `Lstat` / `backlogroot.IsSymlinkOrReparsePoint`, performs bottom-up non-following removal of `go-build*` and `review-packet/*` entries `> 24h`, preserves durable `.gsd/runtime/receipts/review/*`, and emits traceable summary/refusal logs.
  * Wire BOTH `StageWindowsMCPShadowCopy` (stage-only; `.mcp.json` still writes `./.bin/gsd.exe` until `U2` lands verifier admission so `go test ./...` stays 100% green at `U1`) AND `PruneStaleRuntimeTmp` into non-dry-run `RunInstall` and `RunUpdateContext` (`deploy.go`).
* **Verification**:
  * `saw_red`: `go test -count=1 ./internal/deploy/... -run "TestStageWindowsMCPShadowCopy|TestPruneStaleRuntimeTmp"` fails before implementation.
  * `green_after_red`: shadow staging, SHA-256 skip, locked `.old` handling, non-dry-run install/update pruning preserving durable review receipts, and nested junction refusal pass.

### U2 (249.002-T): Admit Windows MCP shadow path in verifyworkspace/verify.go and switch install/update MCP publication + substrate/deploy tests (R12)

* **Depends on**: `U1` (`249.001-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `low`
* **Files affected** (4):
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/operation_substrate_contract_test.go`
  * `internal/deploy/scaffold_surfaces.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * Update `operationSubstrateCommandAllowed` in `internal/verifyworkspace/verify.go` FIRST to admit normalized `./.gsd/runtime/mcp-bin/gsd.exe` alongside `gsd`, `./.bin/gsd`, and `./.bin/gsd.exe`, preserving stdio, `["mcp"]`, and exact `ProjectionAllowlist()` tool equality, and report a diagnostic warning if `.gsd/runtime/mcp-bin/gsd.exe` is missing or SHA-256-stale relative to `./.bin/gsd.exe` on Windows.
  * Now that verifier admission is live, switch `ScaffoldWorkspaceSurfaces` (`scaffold_surfaces.go`, staging before writing Windows `.mcp.json` with zero `${workspaceFolder}`) AND wire managed Windows `.mcp.json` migration into non-dry-run `RunUpdateContext` (`deploy.go`) immediately after successful shadow staging so updating a legacy workspace transitions its launch target to `.\.gsd\runtime\mcp-bin\gsd.exe` without requiring re-registration.
  * Add positive/negative tests in `operation_substrate_contract_test.go` (and `deploy_test.go` / `scaffold_surfaces_test.go` via `U3`) covering fresh install, legacy workspace update migration, shadow parity, and nested junction refusal.
* **Verification**:
  * `go test -count=1 ./internal/verifyworkspace/... ./internal/deploy/... -run "TestOperationSubstrate|TestScaffold|TestStageWindowsMCPShadowCopy|TestRunUpdate"`

### U3 (249.003-T): Expose gsd runtime maintain CLI, wire agent site registry, implement gsd routing verify-attestation & update deploy/startup MCP tests (R12, R13)

* **Depends on**: `U2` (`249.002-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (4):
  * `internal/cli/cli.go`
  * `internal/modelrouting/resolver.go`
  * `internal/modelrouting/resolver_test.go`
  * `internal/startupscript/mcp_runtime_test.go`
* **Changes**:
  * Expose `gsd runtime maintain --workspace <path> [--prune-tmp] [--stage-mcp-shadow]` in `internal/cli/cli.go` invoking `deploy.PruneStaleRuntimeTmp` and `deploy.StageWindowsMCPShadowCopy` (single hardened Go owner shared by `start.ps1`, `start.sh`, `gsd install`, and `gsd update`).
  * Wire a non-nil registered agent site catalog into `buildRoutingDocument` (`cli.go`) so `gsd routing resolve --site agent:<id>` resolves review subagent sites cleanly.
  * Add `VerifyRoutingAttestation` (`resolver.go`) + `gsd routing verify-attestation` (`cli.go`): ALWAYS runs live `H6` `.gsd/config.yaml` precheck + schema validation and computes live `config_sha256` + `ResolveSite`, cross-checking the Orchestrator envelope (`config_sha256`, `resolved_route`, optional `model_provider` string-type check, explicit `operator_override_provenance` rejected under `dark_factory: true`, and `ROUTING_DEGRADED` propagation). Fails closed on schema failure, stale `config_sha256`, or unattested mismatch; never bypasses `H6`.
  * Prepare `internal/startupscript/mcp_runtime_test.go` to accept both `.\.bin\gsd.exe` and `.\.gsd\runtime\mcp-bin\gsd.exe` transitionally (and test legacy workspace `RunUpdateContext` migration without re-registration) so `U4`'s dogfood `.mcp.json` switch stays 100% `go test ./...` green.
* **Verification**:
  * `go test -count=1 ./internal/modelrouting/... ./internal/cli/... ./internal/startupscript/... -run "TestRoutingAttestation|TestRuntimeMaintain|TestMCP"`

### U4 (249.004-T): Wire start.ps1, start.sh, .mcp.json, and harness-manifest to gsd runtime maintain and Windows shadow path (R12)

* **Depends on**: `U3` (`249.003-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:none`
* **Batch Homogeneity**: `batch-homogeneity:mechanical`
* **Size / Complexity**: `S` / `low`
* **Files affected** (6):
  * `templates/scripts/start.ps1.tmpl`
  * `templates/scripts/start.sh.tmpl`
  * `start.ps1`
  * `start.sh`
  * `.mcp.json`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Invoke `.\.bin\gsd.exe runtime maintain --workspace $RepoRoot --prune-tmp --stage-mcp-shadow` from `start.ps1(.tmpl)` (using `[\\/]` splits and segment-wise `Join-Path`; zero raw `Remove-Item -Recurse` or raw `Copy-Item`; preserving intentional dogfood customizations) and `./.bin/gsd runtime maintain --workspace "$REPO_ROOT" --prune-tmp` from `start.sh(.tmpl)`.
  * Update dogfood `.mcp.json` `mcpServers.gsd.command` to `.\.gsd\runtime\mcp-bin\gsd.exe` (keeping `args: ["mcp"]`, zero `${workspaceFolder}`, exact S1 5-tool allowlist) and refresh LF-normalized `.gsd/harness-manifest.yaml`.
* **Verification**:
  * `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers) and `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations).

### U5 (249.005-T): Lock down nested-junction pruning, Linux-CI negative containment, and Windows lock-freedom tests in internal/startupscript (R12)

* **Depends on**: `U4` (`249.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/startupscript/startup_temp_reroute_test.go`
  * `internal/startupscript/mcp_runtime_test.go`
* **Changes**:
  * Add tests verifying: (a) `>24h` `go-build*` and `review-packet/*` are pruned while `<24h` dirs and `.gsd/runtime/receipts/review/*` stay untouched, (b) **nested** junction/symlink traps inside a `>24h` dir AND ancestor-junction traps on `.gsd`/`.gsd/runtime`/`.gsd/runtime/tmp` are refused with zero target deletion (with negative tests on Linux CI), and (c) `.\.bin\gsd.exe` remains writable/replaceable while `.gsd/runtime/mcp-bin/gsd.exe` is executing (tightening `mcp_runtime_test.go` to require the shadow path on Windows).
* **Verification**:
  * `go test -count=1 ./internal/startupscript/...`

### U6 (249.006-T): Propagate Orchestrator P-013.5 routing attestation and Go + polyglot stack-pack/CI parity across paired templates and mirrors (R13, R14)

* **Depends on**: `U4` (`249.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:none`
* **Batch Homogeneity**: `batch-homogeneity:mechanical`
* **Size / Complexity**: `M` / `low`
* **Files affected** (16):
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `templates/skills/review/SKILL.md.tmpl`
  * `.github/skills/review/SKILL.md`
  * `templates/instructions/technology-go.instructions.md.tmpl`
  * `.github/instructions/go.instructions.md`
  * `templates/instructions/technology-typescript.instructions.md.tmpl`
  * `templates/instructions/technology-python.instructions.md.tmpl`
  * `templates/instructions/technology-rust.instructions.md.tmpl`
  * `templates/ci/ci.yml.tmpl`
  * `.github/workflows/ci.yml`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Update `_orchestrator`, `_stage`, `_ship`, and `review/SKILL.md` paired templates/mirrors (preserving `{{#TOOL_SCOPE}}` blocks, zero hardcoded model IDs in `.tmpl`, staying strictly within `wave4TokenContract` ceilings) to emit and cross-check the `P-013.5` routing attestation envelope via `gsd routing verify-attestation` (always preserving live `H6` reload & `ROUTING_DEGRADED` propagation).
  * Document Go (first-class) + polyglot (`node-ts` `vitest --changed`/`jest --changedSince`, `python`, `rust`) Engram-first selective test + cached zero-edge hooks with conservative full-suite fallback in the respective `technology-*.instructions.md.tmpl` stack-pack surfaces (keeping language-agnostic `templates/ci/ci.yml.tmpl` & Go `.github/workflows/ci.yml` clean, preserving `{{CI_DEFAULT_BRANCH}}` fail-closed and `GITHUB_HEAD_REF == ""` push-event safety, zero `.gsd/config.yaml` `1.5.0` schema changes, escaped `\{\{VAR\}\}`).
* **Verification**:
  * `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers) and `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations).

### U7 (249.007-T): Add windowed routing attestation, wave4 token-budget, and Go/polyglot render parity contract tests in internal/verifyworkspace (R13, R14)

* **Depends on**: `U5` (`249.005-T`), `U6` (`249.006-T`)
* **Cadence**: `per_task_full`
* **Wave**: `6`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (2):
  * `internal/verifyworkspace/routing_attestation_and_polyglot_contract_test.go`
  * `internal/verifyworkspace/wave4_prompt_diet_and_surfaces_contract_test.go`
* **Changes**:
  * Add scoped/windowed contract assertions verifying `_orchestrator`, `_stage`, `_ship`, and `review/SKILL.md` template/mirror parity on `gsd routing verify-attestation`, live `H6` reload preservation, `ROUTING_DEGRADED` propagation, and `TestStaticPromptTokenBudgetAndPrefixStability` compliance.
  * Render and verify Go, Node/TS, Python, and Rust template fixtures ensuring zero unresolved GSD `{{...}}` placeholders (distinct from GitHub Actions `${{...}}` expressions) and intact `{{CI_DEFAULT_BRANCH}}` fail-closed behavior.
* **Verification**:
  * `go test -count=1 ./internal/verifyworkspace/... ./internal/startupscript/... ./internal/deploy/... ./internal/modelrouting/...`

## Plan Hardening (`P-006`)

* **Required**: `yes` (mutates recursive temp cleanup, `.old` binary deletion, `.mcp.json` launch target, and `_Orchestrator` routing attestation).
* **Safety Posture (Principle VIII)**: `careful` + `freeze-scope`.
* **Consulted Learnings & Instructions**: All 17 `compound_refs` in frontmatter plus `.github/instructions/strict-safety.instructions.md`, `.github/instructions/constitution.instructions.md`, `.github/policies/workflow-policies.md`.
* **P-012 Review Gate Carry-Forward**: `dispatch_mode: multi-agent`, `decision: PASS` (recorded in `docs/reviews/2026-12-05-s4-windows-runtime-hygiene-and-routing-attestation-plan-review.md` upon Pass 2 admission).
* **Invariants**:
  * `INV-S4-1`: `.\.bin\gsd.exe` is NEVER renamed, moved, or replaced with an MCP-only tool; CLI-first execution is 100% preserved.
  * `INV-S4-2`: `PruneStaleRuntimeTmp` and `StageWindowsMCPShadowCopy` anchor strictly to canonical `<workspace_root>/.gsd/runtime/{tmp,mcp-bin}` (never `AGENT_TEMP_DIR`), verify every ancestor and nested entry against symlinks/reparse points/junctions via `os.OpenRoot`, never touch durable `.gsd/runtime/receipts/review/*`, and emit traceable diagnostic logs.
  * `INV-S4-3`: Depth-1 routing attestation ALWAYS cross-checks live `H6` schema validation and `config_sha256` via `gsd routing verify-attestation`, propagates `ROUTING_DEGRADED`, rejects `operator_override_provenance` under `dark_factory: true`, and keeps `.tmpl` files 100% free of hardcoded provider/model IDs.
* **Rollback Plan**: Single-branch (`feat/windows-runtime-hygiene-and-routing-attestation`) revert prior to merge.

### ProposedAction / ActionRisk Ledger

| ID | summary | targets | change_kind | rollback | ActionRisk | approval_required | ActionResult |
|---|---|---|---|---|---|---|---|
| `PA-S4-1` | Stage locked atomic Windows MCP shadow copy (`.old` rotation/cleanup), update `verify.go` allowlist & switch Windows `.mcp.json` | `internal/deploy/{activate,deploy,scaffold_surfaces}.go`, `internal/verifyworkspace/verify.go`, `.mcp.json` | `mcp_launch_target_and_old_binary_cleanup` | `git revert` restoring `.\\.bin\\gsd.exe` in `.mcp.json` | `high` | `true` | `planned` |
| `PA-S4-2` | Implement hardened Go bottom-up 24h runtime temp pruning (`go-build*`, `review-packet/*`) invoked from `start.{ps1,sh}` (bounded scratch housekeeping per Principle VII) | `internal/deploy/activate.go`, `internal/cli/cli.go`, `templates/scripts/start.{ps1,sh}.tmpl`, `start.{ps1,sh}` | `automated_scratch_directory_deletion` | `git revert` removing `--prune-tmp` call from startup scripts | `destructive` | `true` | `planned` |
| `PA-S4-3` | Add `gsd routing verify-attestation`, agent site registry, and Go/polyglot stack-pack parity across paired surfaces | `internal/modelrouting/resolver*.go`, `internal/cli/cli.go`, `templates/**`, `.github/**` | `routing_attestation_and_template_parity` | `git revert` | `moderate` | `false` | `planned` |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-12-05-s4-windows-runtime-hygiene-and-routing-attestation-plan-review.md`.
