---
plan_id: "s3-fast-local-prepr-and-receipt-lineage"
revision: 2
plan_revision: 2
title: "S3: Zero-Duplication Local Pre-PR Receipts, Engram-First Selective Caching, Serialized Daemon Lane, Shared-File Receipts & 0-Edge Flake Retry"
doc_type: "plan"
source: "docs/product-specs/2026-12-05-ship-velocity-and-two-cycle-review-intent.md"
deliberation_ref: "docs/decisions/2026-12-05-ship-velocity-and-two-cycle-review-deliberation.md"
date: "2026-12-05"
created_at: "2026-12-05T18:14:00Z"
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
enforce_session_per_shipment: true
implementation_branch: "feat/fast-local-prepr-and-receipt-lineage"
depends_on_shipments:
  - "S2"
stash_entries:
  - "77D8685F"
compound_refs:
  - "docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md"
  - "docs/compound/2026-05-06-p012-tool-availability-gate-and-dispatch.md"
  - "docs/compound/2026-05-07-backlogit-shipment-status-constraints.md"
  - "docs/compound/2026-08-08-schema-mirror-mutated-in-place-without-version-bump.md"
  - "docs/compound/2026-08-12-hosted-review-catches-fail-closed-gaps-local-review-and-ci-miss.md"
  - "docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md"
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
  - "docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-10-16-closure-evidence-window-timestamp-precision-and-fail-closed-event-parsing.md"
  - "docs/compound/2026-10-19-ship-branch-naming-slow-backlogit-cli-and-concurrent-mutation-flakes.md"
  - "docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md"
  - "docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md"
review_manifest: docs/reviews/2026-12-05-s3-fast-local-prepr-and-receipt-lineage-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-12-05-s3-fast-local-prepr-and-receipt-lineage-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-12-05-s3-fast-local-prepr-and-receipt-lineage-plan-review.md"
---

# Implementation Plan (S3): Zero-Duplication Local Pre-PR, Selective Caching, Serialized Daemon Lane, Shared-File Receipts & 0-Edge Flake Retry

## Problem Frame

In Shipment `251-S`, local verification burned multi-hour wall-clock time due to (1) repeating full-suite `go test ./...` before `gsd workflow pre-pr --linux-ci` and after docs/closure commits, (2) running `-count=1` on untouched `0`-edge packages on both host and WSL Linux (and destroying WSL's `GOCACHE` on every invocation), (3) running `TestKBDBDirectMCPStdioConformance` (`91s`, spawning `kbdb serve` + ONNX) concurrently with 30+ compiling packages, (4) invalidating earlier sibling task receipts whenever a later task or `P-021 C1` review fix updated a shared file like `internal/deploy/deploy.go`, and (5) cold checkpoint-restart ceremonies triggered by single-occurrence Windows flakes in untouched `0`-edge packages.

Shipment **S3** (`77D8685F` R1–R3, R10–R11 + crystallized decisions `D9`, `D10`; queued with explicit `blocks` edge on **S2**) keeps 100% of host + Linux cross-OS verification strictly local before PR push, reuses S1's single Engram-first impact provider (`internal/testgraph/engram_impact.go`), preserves `.gsd/config.yaml` at `1.5.0`, defers any `P-021 C2` flake stash capture strictly until AFTER all test lanes finish (zero mid-suite `.backlogit/` mutation), and executes inside one fresh `combined`-mode Ship session on semantic branch `feat/fast-local-prepr-and-receipt-lineage`.

## Requirements Trace

| Requirement / Decision | Summary | Implementation Units |
|---|---|---|
| `77D8685F` R1 | Fail-closed code-relevant tree digest (reusing `ops.ResolveReviewProseRoots` + `ClassifyReviewFindingTier`, excluding ONLY regular `100644` non-evidence pure-prose `.md`/`.txt` files; hashing `.github/**`, `templates/**`, `AGENTS.md`, `schemas/**`, `docs/closure/evidence/**`, `.backlogit/` manifests) + `PRE_PR_RECEIPT_REUSED` short-circuit (`<2s`) bound to `(shipment_id, code_tree_digest, merge_base_sha, canonical_runner, linux_ci_mode, linux_ci_status, skipped_rubber, os_arch_tool_fingerprint)` + clean working-tree check + override validation before short-circuit + unskipped fast non-code hygiene checks; route all converged-head full-suite runs through `pre-pr` | `U1`, `U6`, `U7` |
| `77D8685F` R2, R3; `D9`, `D10` | Reuse S1's `testgraph.NewEngramFirstImpactProvider` (with `ENGRAM_WORKSPACE`, freshness check, and explicit non-Go harness triggers for `templates/**`/`.github/**`/`schemas/**`/`start.*`/`.mcp.json`/`.gsd/**` -> `internal/verifyworkspace`/`internal/startupscript` or `FullSuiteFallback`) + persistent contained WSL `GOCACHE` + two-phase `RunTwoPhaseGoTests` (Phase 1 selective `-count=1` impacted / cached `0`-edge; Phase 2 serialized `-p 1` for `TestLiveDaemon*` + `TestKBDBDirectMCPStdioConformance`, keeping `.gsd/config.yaml` at `1.5.0`) wired cleanly into both host `runWorkflowPrePR` and WSL guest | `U2`, `U3`, `U7` |
| `77D8685F` R10 | Shipment-scoped shared-file task receipt lineage in `workflow_cmd.go`: validate each receipt at historical `receipt.HeadSHA` (with `EvaluateSkillCEvidence` synchronized to verified `receipt.HeadSHA` + `receipt.OwnedPathsDigest`), traverse `git rev-list --full-history`, require sibling commits to include `<path>` in their own `owned_paths` + valid receipts, and bind `P-021 C1` review/closure commits strictly to S1's durable `.gsd/runtime/receipts/review/{shipment_id}.json` (never commit-message prose) | `U4` |
| `77D8685F` R11 | In-session 1x isolated single-package retry (`-p 1 -count=1` in the **exact failing host or WSL guest lane** with matching flags including `-race`, rejecting build/setup/timeout/`WARNING: DATA RACE` fail-closed); record redacted `ZERO_EDGE_FLAKE_RECOVERED` in receipt during execution and defer full 6-field `P-021 C2` stash capture + `P-021 C3` residual-risk citation strictly until AFTER all host + WSL test lanes finish (workspace-resolved `backlogit` via `exec.LookPath` + `ExecFixedArgv`, redacted `<= 2 KiB` excerpt, fail closed on capture error) | `U5` |

## Implementation Units (`7` Width-Isolated Tasks Across `6` Strictly Monotonic Waves)

### U1 (248.001-T): Implement fail-closed code-relevant tree-SHA digest and bound PRE_PR_RECEIPT_REUSED short-circuit in workflow_cmd.go (R1)

* **Depends on**: none *(shipment S3 is queued with `blocks` edge on S2)*
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * Add `computeCodeRelevantTreeDigest(ctx, workspace, head)` using scrubbed Git env (`GIT_DIR`/`GIT_WORK_TREE` stripped) and `ops.ResolveReviewProseRoots` + `ops.ClassifyReviewFindingTier`: hash unambiguous NUL-framed `(mode, blob_oid, path)` tuples from `git ls-tree -r <head>`, excluding ONLY regular (`mode 100644`) non-evidence pure-prose `.md`/`.txt` files (never excluding `.github/**`, `templates/**`, `AGENTS.md`, `schemas/**`, `docs/closure/evidence/**`, `.backlogit/` manifests, symlinks, or executable files).
  * Validate `<shipment>` as a safe single path token, validate/audit `--skip-rubber-duck-check` BEFORE checking receipt reuse, verify clean working tree on code-relevant paths, and bind `PRE_PR_RECEIPT_REUSED` strictly to `(shipment_id, code_tree_digest, merge_base_sha, canonical_runner, linux_ci_mode, linux_ci_status, skipped_rubber, os_arch_tool_fingerprint)` with `receipt.Passed == true` and ancestor proof (`merge-base --is-ancestor`).
  * Forbid mode downgrade: **every** effective Linux-enabled reuse path (`--linux-ci`, `--linux-ci-full`, and config-driven `workflow.pre_pr.linux_ci: true`) MUST verify `receipt.LinuxCIStatus == IsolatedLinuxExecutedPass` (plus full-mode match for `--linux-ci-full`; add test verifying a full-mode receipt recorded with Linux unavailable cannot be reused), and non-skipped rubber-duck rejects `SkippedRubber == true`. Scope `PRE_PR_RECEIPT_REUSED` strictly to bypassing redundant host/WSL Go test execution while retaining fast non-code hygiene checks (`line-endings` / `verify-workspace` / `P-008`).
* **Verification**:
  * `saw_red`: `go test -count=1 ./internal/cli/... -run "TestWorkflowPrePRTreeSHAReceiptReuse"` fails before implementation.
  * `green_after_red`: docs-only commit reuses receipt in `<2s`; unavailable-to-required Linux transition, dirty code tree, invalid override, and code/template/evidence edits invalidate receipt.

### U2 (248.002-T): Add persistent contained WSL GOCACHE, two-phase selective/serialized Go runner, and structured go test -json failure parser in internal/preprci (R2, R3, D10)

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (3):
  * `internal/preprci/substrate.go`
  * `internal/preprci/golang_adapter.go`
  * `internal/preprci/golang_adapter_test.go`
* **Changes**:
  * Update `wslLinuxGuestRunner` (`substrate.go`) so WSL guest executions share a persistent, contained workspace-keyed Linux cache directory (`GOCACHE`/`GOMODCACHE` outside the ephemeral `/tmp/gsd-ci-*` snapshot deletion) enabling real content-addressed cache hits for `0`-edge packages across invocations while keeping snapshot isolation and `GIT_CEILING_DIRECTORIES` intact.
  * Extend `CheckRequest` with `ImpactedTests []string`, `ZeroEdgeTests []string`, `FullSuiteFallback bool`, and `SerializedDaemonPattern` (default `^(TestLiveDaemon|TestKBDBDirectMCPStdioConformance)` — zero `.gsd/config.yaml` `1.5.0` schema changes).
  * Expose shared `RunTwoPhaseGoTests` (used by both host pre-PR and `GolangAdapter.RunIsolatedLinuxChecks`):
    * **Phase 1**: run `ImpactedTests` with `-count=1 -skip <SerializedDaemonPattern>` and `ZeroEdgeTests` WITHOUT `-count=1` (full `-count=1` on `--linux-ci-full` or `FullSuiteFallback`).
    * **Phase 2**: run `-p 1 -count=1 -run <SerializedDaemonPattern>` on packages containing matching daemon tests.
  * Parse `go test -json` output strictly on LF lines, returning structured `FailedPackages []string`, `HasDataRace bool` (`WARNING: DATA RACE`), `HasBuildOrTimeoutError bool`, and exposing a same-lane `RunIsolatedPackageRetry` helper matching exact host/guest flags (including `-race`).
* **Verification**:
  * `go test -count=1 ./internal/preprci/... -run "TestGolangAdapterSelective|TestSerializedDaemonLane|TestWSLContainedCache"`

### U3 (248.003-T): Wire S1's Engram-first ImpactProvider and U2's two-phase selective/daemon runner into runWorkflowPrePR (host + WSL) (R2, R3, D9)

* **Depends on**: `U1` (`248.001-T`), `U2` (`248.002-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * Resolve impact **once** per `runWorkflowPrePR` invocation using S1's `testgraph.NewEngramFirstImpactProvider` (no duplicate Engram resolver; `ENGRAM_WORKSPACE` bound; `HEAD` freshness verified) against committed `(merge_base, HEAD)`.
  * Map non-Go harness surfaces (`templates/**`, `.github/**`, `schemas/**`, `start.*`, `.mcp.json`, `.gsd/**`) explicitly to `internal/verifyworkspace`/`internal/startupscript` (or `FullSuiteFallback = true` on `go.mod`/`go.sum`/`.gsd/gates.yaml`) so modified non-Go contract assets are never misclassified as `0`-edge.
  * Pass the single exhaustive `(ImpactedTests, ZeroEdgeTests, FullSuiteFallback)` partition to BOTH host Go pre-PR execution (`preprci.RunTwoPhaseGoTests`, eliminating duplicate unselective host runs) and `runWorkflowLinuxCIPreparedGuestWithConfig`, preserving non-Go `--runner` behavior verbatim.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestWorkflowPrePRSelectiveAndDaemonWiring"`

### U4 (248.004-T): Implement shipment-scoped shared-file task receipt lineage and synchronized SkillC evidence validation in workflow_cmd.go (R10)

* **Depends on**: `U3` (`248.003-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * Validate each task receipt and rubber-duck receipt at its historical `receipt.HeadSHA` (`completion_commit_sha`, verified ancestor of `HEAD`) against the task's historical `owned_paths` and `receipt.OwnedPathsDigest`, and pass that lineage-verified `(receipt.HeadSHA, receipt.OwnedPathsDigest)` to `gates.EvaluateSkillCEvidence` without weakening SkillC execution checks.
  * For every path in `owned` modified in `receipt.HeadSHA..HEAD`, traverse `git rev-list --full-history receipt.HeadSHA..HEAD -- <path>` (scrubbed Git env; rejecting unverified merge commits modifying `<path>`) and require every modifying commit to be either:
    1. The `HeadSHA` of a sibling task receipt in the **same active shipment manifest** whose own `owned_paths` includes `<path>` and whose task, SkillC, and rubber-duck receipts pass at that commit; OR
    2. A `fix_commit_sha` recorded in S1's durable `.gsd/runtime/receipts/review/{shipment_id}.json` (the sole authoritative attestation for both `P-021 C1` review-fix and in-branch closure commits, bound to `(shipment_id, fix_commit_sha)`, whose changed paths remain strictly inside the shipment's union `File Budget` and carry subsequent passing verification; wire `runShipmentCloseBundle` in `workflow_cmd.go` to record its in-branch closure commit into `.gsd/runtime/receipts/review/{shipment_id}.json` atomically before activating lineage validation, never trusting prose commit messages, and test the full path from `close-bundle` -> receipt recording -> `runWorkflowPrePR` plus rejection of stale or unrelated review receipts).
  * Fail closed on any unattested, budget-expanding, or unrelated sibling edit.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestWorkflowSharedFileReceiptLineage"`

### U5 (248.005-T): Implement same-lane 1x isolated 0-edge flake retry and post-suite P-021 C2 stash capture (R11)

* **Depends on**: `U4` (`248.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Files affected** (2):
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * When Phase-1/Phase-2 host OR WSL execution returns structured failing packages with `HasDataRace == false && HasBuildOrTimeoutError == false`, and every failing package matches strict Go package-path regex (`!IsOptionLike`), is confirmed `0`-edge by `U3`'s impact result, and has zero diff in `main...HEAD`, run exactly **1 bounded isolated retry** (`-p 1 -count=1`) in the **exact failing host or WSL guest lane** with matching flags (including `-race`).
  * **Zero mid-suite `.backlogit/` mutations**: during test execution, record only a redacted `ZERO_EDGE_FLAKE_RECOVERED` telemetry record (`preprci.RedactOutput` + token/credential scrubber, capped `<= 2 KiB`) in memory / pre-PR receipt.
  * Strictly **after** ALL host + WSL test lanes finish cleanly, execute the deferred `P-021 C2` stash capture via workspace-resolved `backlogit` (`GSD_BACKLOGIT_BIN` -> `.bin/backlogit(.exe)` resolved via `exec.LookPath` before `ExecFixedArgv`, invoking `backlogit stash add -- <text>` against `backlogroot.Resolve`), populating all 6 mandatory `P-021 C2` fields + `P-021 C3` residual-risk citation (recording captured stash ID in pre-PR output). Fail closed if capture fails or if retry fails or any failing package has `>= 1` edge; include synthetic secret-redaction regression test.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestWorkflowZeroEdgeFlakeRetry"`

### U6 (248.006-T): Update Ship, pr-lifecycle, dark-mode, and github-pr-automation templates + dogfood mirrors routing converged-head full-suite runs through pre-pr

* **Depends on**: `U5` (`248.005-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:none`
* **Batch Homogeneity**: `batch-homogeneity:mechanical`
* **Size / Complexity**: `S` / `low`
* **Files affected** (9):
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `templates/skills/pr-lifecycle/SKILL.md.tmpl`
  * `.github/skills/pr-lifecycle/SKILL.md`
  * `templates/skills/gsd-dark-mode/SKILL.md.tmpl`
  * `.github/skills/gsd-dark-mode/SKILL.md`
  * `templates/instructions/github-pr-automation.instructions.md.tmpl`
  * `.github/instructions/github-pr-automation.instructions.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Route every converged-head full-suite verification entry point (pre-PR, post-review rerun, hosted review canonical test step) through `gsd workflow pre-pr --linux-ci` (forbidding redundant standalone manual `go test ./...` while keeping targeted repair checks), document `PRE_PR_RECEIPT_REUSED`, post-suite `ZERO_EDGE_FLAKE_RECOVERED` stash commit/carry-forward handling, and refresh LF-normalized `.gsd/harness-manifest.yaml`.
* **Verification**:
  * `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers) and `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations).

### U7 (248.007-T): Add pre-PR velocity parity and 1.5.0 schema byte-immutability contract tests in internal/verifyworkspace

* **Depends on**: `U6` (`248.006-T`)
* **Cadence**: `per_task_full`
* **Wave**: `6`
* **Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Files affected** (1):
  * `internal/verifyworkspace/prepr_velocity_contract_test.go`
* **Changes**:
  * Add pure Go contract tests asserting paired template/mirror parity on single pre-PR execution, `PRE_PR_RECEIPT_REUSED`, `ZERO_EDGE_FLAKE_RECOVERED`, and a byte-immutability check confirming `schemas/harness-config/1.5.0.schema.json` remains unchanged.
* **Verification**:
  * `go test -count=1 ./internal/verifyworkspace/... -run "TestPrePRVelocity|TestWorkflowRefactor"`

## Plan Hardening (`P-006`)

* **Required**: `yes` (mutates pre-PR verification caching, task-receipt lineage integrity, and post-suite `P-021 C2` flake capture).
* **Safety Posture (Principle VIII)**: `careful` + `freeze-scope`.
* **Consulted Learnings & Instructions**: All 14 `compound_refs` in frontmatter plus `.github/instructions/strict-safety.instructions.md`, `.github/instructions/constitution.instructions.md`, `.github/policies/workflow-policies.md`.
* **P-012 Review Gate Carry-Forward**: `dispatch_mode: multi-agent`, `decision: PASS` (recorded in `docs/reviews/2026-12-05-s3-fast-local-prepr-and-receipt-lineage-plan-review.md` upon Pass 2 admission).
* **Invariants**:
  * `INV-S3-1`: Local cross-OS (`--linux-ci`) verification is NEVER offloaded to cloud CI; every impacted package runs `-count=1` on both host and Linux guest, and `PRE_PR_RECEIPT_REUSED` never downgrades Linux or rubber-duck verification modes or skips fast non-code hygiene checks.
  * `INV-S3-2`: `.gsd/config.yaml` remains strictly on `schema_version: "1.5.0"` (`0` bytes changed in `schemas/harness-config/1.5.0.schema.json`).
  * `INV-S3-3`: Any unattested, out-of-budget, or unrelated sibling edit touching a shared file fails receipt lineage closed; any `>=1`-edge failure, data race, build/timeout error, or failed 0-edge retry fails closed immediately.
  * `INV-S3-4`: Zero new language AST parsers are added to `internal/testgraph`; S1's Engram-first provider is reused with `ENGRAM_WORKSPACE` bound and `HEAD` freshness verified.
  * `INV-S3-5`: Zero `.backlogit/` mutations occur mid-suite during host or WSL tests; post-suite `P-021 C2` flake capture redacts secrets (`<= 2 KiB`) and fails closed on capture failure.
* **Rollback Plan**: Single-branch (`feat/fast-local-prepr-and-receipt-lineage`) revert prior to merge.

### ProposedAction / ActionRisk Ledger

| ID | summary | targets | change_kind | rollback | ActionRisk | approval_required | ActionResult |
|---|---|---|---|---|---|---|---|
| `PA-S3-1` | Add bound tree-SHA pre-PR receipt reuse, Engram-first wiring, shared-file lineage & post-suite 0-edge flake retry in `workflow_cmd.go` | `internal/cli/workflow_cmd*.go` | `verification_pipeline_update` | `git revert` on `feat/fast-local-prepr-and-receipt-lineage` | `moderate` | `false` | `planned` |
| `PA-S3-2` | Add persistent contained WSL `GOCACHE` and two-phase selective/serialized `-p 1` Go runner in `preprci` | `internal/preprci/{substrate,golang_adapter}*.go` | `cross_os_runner_optimization` | `git revert` restoring stateless `-count=1` runner | `moderate` | `false` | `planned` |
| `PA-S3-3` | Update Ship/PR/dark-mode paired surfaces & add pre-PR velocity contract tests | `templates/**`, `.github/**`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/prepr_velocity_contract_test.go` | `template_and_contract_parity` | `git revert` | `low` | `false` | `planned` |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-12-05-s3-fast-local-prepr-and-receipt-lineage-plan-review.md`.
