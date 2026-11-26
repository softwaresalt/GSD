---
title: "Wave 3 Implementation Plan: One-Session-Per-Shipment Lease, Coarse Workflow Composites, Single-Branch Draft-PR Closure (74AF1E14), Cascade Supersession Lineage (52C8BF78), Tokenomics & End-to-End Shaper/TOON Adoption"
description: "Hardened Wave 3 implementation plan delivering internal/session exclusive leases and <=320t briefs, single-branch Draft-PR -> In-Branch Closure -> gh pr ready architecture (74AF1E14), cascade supersedes_run_id lineage preservation (52C8BF78), coarse gsd workflow CLI composites, first-class gsd shape and gsd tokenize CLIs, zero-LLM gsd tokenomics with Waza P50/P90/P99 test-duration TSVs, and homogeneous workflow template/mirror alignment."
doc_type: "plan"
source: "docs/plans/2026-11-25-wave3-session-lease-and-workflow-composites-plan.md"
date: "2026-11-25"
plan_id: "wave3-session-lease-and-workflow-composites"
revision: 2
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
master_plan_path: "docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md"
deliberation_path: "docs/decisions/2026-11-25-wave3-closure-architecture-and-supersession-deliberation.md"
spec_path: "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
stash_entries:
  - "74AF1E14"
  - "52C8BF78"
  - "947C9FD0"
  - "E547CB70"
compound_refs:
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md"
  - "docs/compound/2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md"
  - "docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md"
review_manifest: docs/reviews/2026-11-25-wave3-session-lease-and-workflow-composites-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-11-25-wave3-session-lease-and-workflow-composites-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-25-wave3-session-lease-and-workflow-composites-plan-review.md"
---

# Wave 3 Implementation Plan: One-Session-Per-Shipment Lease, Coarse Workflow Composites, Single-Branch Draft-PR Closure (`74AF1E14`), Cascade Supersession Lineage (`52C8BF78`), Tokenomics & End-to-End Shaper/TOON Adoption

## Problem Frame

Waves 1 and 2 of the 4-wave GSD Stage & Ship refactor have merged to `main` (`ba78d99` via PR `#119`, `a750d5d` via PR `#120`, and `ece3f24` via closure PR `#121`), establishing artifact-aware `gsd test-graph`, two-speed reviews (`rubber-duck` per task + cycle-end `Adversarial Review`), Schema `1.5.0` (`workflow.pr_mode: "combined"`), semantic-only branch naming (`V13`), native Go `internal/toon` (`SPEC v4.4`), `--format toon` read projections, and `internal/outputshape` (`ShapePure`, `Shape`, `FoldSearch`, `EstimateTokens`).

Four interlocking control-plane and token-economics gaps remain to be resolved in **Wave 3** (grounded in `docs/decisions/2026-11-25-wave3-closure-architecture-and-supersession-deliberation.md`, `docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md` `§3.4`–`§3.7`, and the `10` institutional learnings listed in `compound_refs`):

1. **No Machine-Enforced One-Session-Per-Shipment Lease or Prefix-Stable Brief (`R-SESSION-ISOLATION` / `AC7`, `AC9`, `R6.1`)**: Multi-shipment dark-mode runs lack a workspace-locked runtime lease preventing session reuse across shipments (`MULTI_SHIPMENT_SESSION_REUSE`) or split-brain concurrent Ship sessions (`SESSION_ALREADY_ACTIVE`), lack a `<= 320`-token `attempt == 1` `.gsd/runtime/shipment-brief.md` skipped on `Resume`, and lack `CAPABILITY_HEALTH:` subagent header projection over the canonical `ops.PhaseCapabilityCache` (`.gsd/runtime/capability-health-cache.json`) to stop subagents from re-probing degraded daemons.
2. **Multi-Turn Per-Task/Pre-PR Gate Orchestration & Two-PR Closure Overhead (`74AF1E14`, `52C8BF78`, `R5.2`, `R6.2`)**:
   * Agents still invoke `6–30` sequential CLI gates per task and closure instead of coarse zero-LLM composites (`gsd workflow task-finish`, `gsd workflow pre-pr`, `gsd shipment close-bundle`, `gsd compact-context --check`).
   * In `workflow.pr_mode: "combined"`, opening a separate `post-merge/{capability_slug}` second PR (`#121`) adds hours of extra ceremony, `internal/gates/topology.go`, `closure_contract.go`, `DOC-01`, and `checkpoint/finalize.go` reject pre-promotion single-branch closure (`docs/closure/{shipment_id}-{feature_id}-closure.md`), Windows `DETACHED_PROCESS` supervision stalls Git ancestry checks (`exit 6`), and `internal/shipmentclose/workflow.go` drops `supersedes_run_id` when finalizing a mutating `cascade-close` after `--replace-pre-close` (`52C8BF78`).
3. **Unwired Wave 2 Tokenizer/Shaper (`internal/outputshape`) & Incomplete TOON Adoption**: `internal/outputshape` currently has zero callers outside `internal/outputshape/` — it is not exposed on the `gsd` CLI (`gsd shape`, `gsd tokenize`) or wired into `workflow` receipts, `session` brief validation, `test-graph` output, `tokenomics` savings accounting, or `.github/` workflow agent/skill templates alongside `--format toon` / `gsd format toon`.
4. **Missing Zero-LLM `gsd tokenomics` Ledger & `Waza` Package Duration TSVs (`AC9`)**: GSD lacks a deterministic `0`-LLM-call ledger aggregating session + telemetry + shaper/TOON token savings under `Waza`'s single-count session billing rule and exporting `P50`/`P90`/`P99` per-package test-duration TSVs consumed by `gsd test-graph`.

### Explicit Wave 3 Scope Boundary & Stash Disposition

* **In Scope (Wave 3 — `12` Width-Isolated Tasks across Units `U3.1a`, `U3.1b`, `U3.2a`, `U3.2b`, `U3.2c`, `U3.2d`, `U3.2e`, `U3.2f`, `U3.3a`, `U3.3b`, `U3.4a`, and `U3.4b` — every Go unit `<= 3` files under `ART-02`)**:
  * `U3.1a`: Export `ops.AcquireOSLockFileInRoot(ctx context.Context, dirRoot *os.Root, lockLeaf string)` in `internal/ops` and add optional `SessionID` + `SessionAttempt` producer attribution fields on `telemetry.TaskTelemetryEpoch` (`3` files).
  * `U3.1b`: `internal/session` (`3` files) workspace-locked exclusive lease under `.gsd/runtime/sessions/.admission.lease.lock` (`AttemptRecord.Usage`, `phase: "in_branch_closed"` rejecting premature release until `--merge-sha` two-parent ancestry is verified and preserving prior `RecordUsage` when release omits token flags, `Waza` `attempt++` checkpoint-attested `Resume`), `<= 320t` `attempt == 1` `shipment-brief.md` (`outputshape.EstimateTokens`), and `CAPABILITY_HEALTH:` projection backed by canonical `ops.PhaseCapabilityCache` (`.gsd/runtime/capability-health-cache.json`, `R6.1` + `P-014` Tier A item 4).
  * `U3.2a`: `internal/gates` (`3` files) mode-aware pure byte validator `ValidateClosureBundleBytes` (`-post-merge-closure.md` before `-closure.md`, nested `post_close.postcondition_verdict == "pass"`, `merge_commit_sha == nil` + 40-hex `last_code_affecting_head` in `in_branch` mode, `ScanOpenClosureConditions` parity) and unified committed branch-bound `topology.go` `combined`-mode proof (verified `refs/remotes/origin/<defBranch>^{commit}` + `merge-base`, `<relBacklog>/archive/{S}.md` absent from both resolved trees, `<relBacklog>/queue/{S}.md` in `<mergeBase>..HEAD`, and committed `HEAD` `{S}-{F}-closure.md` `isInBranch == true`, with pending Phase 2 returning a distinct non-passing internal token).
  * `U3.2b`: `internal/shipmentclose` (`3` files: `workflow.go`, `supervisor.go`, `cascade_close_hardening_test.go`) pre-spawn & supervisor-admission locked `52C8BF78` `supersedes_run_id` validation (`ValidateSupervisorPreSpawn` + `rollbackInvokingEvidence` preserving typed `ExitLocked` with zero child spawn or evidence rewrite on malformed values), attached `PrewriteCommitGraph`, and `ClosureMode: "in_branch"` JSON `null` `merge_commit_sha` (`Detach: true` rejected with `ExitInput`).
  * `U3.2f`: `internal/shipmentclose` (`2` files: `close_bundle.go`, `close_bundle_test.go`) pair-locked journaled `P-015` verify-after-each `SAFE_CLOSE` via `ops.ExecFixedArgv`, per-closure approval-gated `RunCloseBundle` (`--allow-cascade --operator-reason` audited to `.gsd/gates/close-bundle-audit.jsonl`; defaults safely to `SAFE_CLOSE` or `CASCADE_APPROVAL_REQUIRED`), recoverable `O_CREATE|O_EXCL` `--reanchor-in-branch` requiring verified current `HEAD`, and `CheckCompactContextThresholds` (`R6.2`).
  * `U3.2d`: `internal/detectors/doc` (`DOC-01`) + `internal/checkpoint/finalize.go` (`3` files) validating `{S}-{F}-closure.md` and resolving `baseSHA := origin/<baseRef>^{commit}` **once** in `VerifyCheckpointTerminalCondition` for discovery, all three blob reads, and `last_code_affecting_head` ancestry verification.
  * `U3.3a`: `internal/tokenomics` + `internal/testgraph` (`3` files) producer-backed zero-LLM ledger (`Waza` single-count session billing keyed by explicit `(session_id, session_attempt)` with `EpochID` cross-sink deduplication and `EvidenceClass: "unavailable"` leaf-epoch fallback, `shaper_tokens_saved`, `toon_tokens_saved`), integer nearest-rank `P50`/`P90`/`P99` `.gsd/runtime/test-durations.tsv` exporter, and `testgraph.RunSelectiveSinceContext` (`ops.ExecFixedArgv`, `-cover`/CRLF/`(cached)`-safe timing capture, `EstimatedDurationSumP90Ms` scheduling hint).
  * `U3.2c`: `internal/cli` (`3` files: `format_output.go`, `cli.go`, `toon_cli_test.go`) first-class `gsd shape` (`gsd format shape`, pre-`Shape` `shipmentclose.Redact` + post-`Shape` `"Error"`-bypass truncation cap, `--max-tokens 1..2400` CLI validation, `raw` default preserved) + `gsd tokenize` CLIs, `gsd gate closure-evidence` single-branch/TOON support, `--format text|table|raw|toon|json` parsing, and **unconditional** CLI-boundary `session.Verify` + `EvaluateActiveShipmentInvariantWithPRMode` wiring on `pipeline-topology --phase lifecycle`.
  * `U3.2e`: `internal/cli` (`3` files: `cli.go`, `workflow_cmd.go`, `workflow_cmd_test.go`) `gsd workflow {task-finish,rubber-duck-receipt,pre-pr}` (mandatory `--session-id`/`GSD_SESSION_ID` `session.Verify`, shared canonical `owned_paths_digest` binding both `task-finish` and `rubber-duck-receipt` to `pre-pr`, `ops.ExecFixedArgv` runner allowlists, pre-`Shape` `Redact`, `<= 120t` `.toon` digests, `docsonlycheck`-derived `--docs-only`, audited `--skip-rubber-duck-check`), `gsd shipment close-bundle`, and `gsd compact-context --check`.
  * `U3.3b`: `internal/cli` (`3` files: `cli.go`, `session_tokenomics_cmd.go`, `session_tokenomics_cmd_test.go`) `gsd session {acquire,resume,verify,status,record-usage,release,brief,capability-health}` (`EvidenceClass: "unavailable"` default when token flags are omitted, `--evidence-class` for SDK hosts, live probed `capability-health` without `--set`) and `gsd tokenomics` (`--format toon|table|json`).
  * `U3.4a`: Pure homogeneous workflow policy/agent/skill/prompt template + `.github/` mirror + `.gsd/harness-manifest.yaml` batch (`23` files `<= 25`, `0` `.go` files, `3` roots `templates/`, `.github/`, `.gsd/`, `batch_homogeneity: mechanical`, `complexity: low`, `harness-surface:none`) updating `workflow-policies.md` (`P-001`, `P-007`, `P-010`, `P-015`, `P-020`, `P-021 C5`, `Amendment Log 1.49.0`), `_orchestrator`, `_stage`, `_ship` (including Role Boundary table), `build-feature`, `pr-lifecycle`, `operational-closure`, `shipment-reconcile`, `compact-context`, `gsd-dark-mode` skill, and `gsd-dark-mode.prompt.md`.
  * `U3.4b`: Isolated Go contract-test unit (`internal/verifyworkspace/workflow_refactor_contract_test.go`, `1` file, `size: S`, `complexity: low`, `harness-surface:none`) with positive + temp-copy negative mutation assertions across all `11` template+mirror pairs.
* **Strictly Out of Scope (Reserved for Wave 4 & Foreign File Exclusion)**:
  * Wave 4 surfaces: `STE-Pro-Max` 35–50% prose compression across `.github/{agents,instructions,skills}`, `--lean` agent frontmatter `tools:` pruning, scoped `applyTo` glob narrowing on reference instructions, native Go `SkillC` pre-completion evidence gate, and `.bin/testdrive(.exe)` capability-pack registration.
  * **Foreign Dirty Path Protection (`P-011`)**: `.mcp.json` is a Part B operator-edited foreign dirty file (`GSD_MCP_DEFAULT_FORMAT=toon`). Zero Wave 3 units touch `.mcp.json` or add `MCP: true` operations to `internal/ops.DefaultRegistry()` (`gsd op allowlist` == `.mcp.json` parity preserved untouched).
  * **Stash Provenance (`Step 5.6` / `P-021 C5`)**: Both `74AF1E14` and `52C8BF78` are manifest-bound for Wave 3 closure retirement (`242-F` `custom_fields.source_stash_id: "74AF1E14"` and `U3.2b` task `custom_fields.source_stash_id: "52C8BF78"` retired under `U3.4a`'s explicit manifest-member `source_stash_id` cleanup rule), whereas `947C9FD0` and `E547CB70` span through Wave 4 and MUST remain active in `.backlogit/stash.jsonl` until Wave 4 closure.

---

## Requirements Trace

| Requirement / Check | Authoritative Source | Wave 3 Units | Failure-First Verification (`saw_red` -> `green_after_red`) |
|---|---|---|---|
| `R-SESSION-ISOLATION` / `AC7` & `R6.1` (Workspace-locked session lease, `Waza` `attempt++` resume, `<= 320t` `attempt == 1` brief, `PhaseCapabilityCache` projection) | Product Spec `§1.4 AC7`, `§3.4.4`, `§3.6`, `D7`; `947C9FD0` `R6.1` | `U3.1a`, `U3.1b`, `U3.3b` | `saw_red`: `internal/session` stubs fail `lease_test.go` and `gsd session` subcommands fail `TestOneSessionPerShipmentLease`. `green_after_red`: `go test -count=1 ./internal/ops/... ./internal/session/... ./internal/cli/... -run TestOneSessionPerShipmentLease` proves serialized `.admission.lease.lock` acquisition, `SESSION_ALREADY_ACTIVE`, `MULTI_SHIPMENT_SESSION_REUSE`, `OTHER_SHIPMENT_SESSION_ACTIVE`, guarded checkpoint `Resume` (`attempt: 2`, brief skipped), `outputshape.EstimateTokens(brief) <= 320`, and `ops.PhaseCapabilityCache` reuse without manufactured `--set` flags. |
| `74AF1E14` & `R5.2` / `R6.2` (Single-Branch Draft-PR -> In-Branch Closure -> `gh pr ready`, audited `close-bundle`, commit-graph pre-write, `compact-context --check`, `DOC-01` & checkpoint finalizer) | Deliberation (`74AF1E14` Option C); `947C9FD0` `R5.2`, `R6.2`; `docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md` | `U3.2a`, `U3.2b`, `U3.2c`, `U3.2d`, `U3.2e`, `U3.2f`, `U3.4a`, `U3.4b` | `saw_red`: `closure_contract.go`, `doc01.go`, and `checkpoint/finalize.go` reject `{S}-{F}-closure.md` without `merge_commit_sha`, `topology.go` blocks `combined` `lifecycle` after in-branch archival, and `close-bundle` / `compact-context --check` do not exist. `green_after_red`: targeted `go test -count=1` runs over `./internal/gates/...`, `./internal/detectors/doc/...`, `./internal/checkpoint/...`, `./internal/shipmentclose/...`, `./internal/cli/...`, and `./internal/verifyworkspace/...` pass with `0` regressions on `*-post-merge-closure.md`. |
| `52C8BF78` (Pre-spawn fail-closed `supersedes_run_id` preservation across `--replace-pre-close` -> `cascade-close` / `recover` / `safe_close`) | Deliberation (`52C8BF78`); `docs/compound/2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md` | `U3.2b` | `saw_red`: `TestReplacePreClosePreservesSupersedesRunIDAcrossCascadeFinalize` fails because `invokingRecord` and `postCloseRecord` omit `supersedes_run_id`. `green_after_red`: `go test -count=1 ./internal/shipmentclose/... -run TestReplacePreClosePreservesSupersedesRunID` proves 32-hex `supersedes_run_id` survives re-replace, `safe_close` downgrade, attached `cascade-close`, detached supervisor, `RecoverCascadeClose`, and fails closed (`ExitLocked`) pre-spawn on malformed non-32-hex values. |
| `R-WORKFLOW-COMPOSITES` & End-to-End Shaper/TOON Adoption (`gsd shape`, `gsd tokenize`, `gsd workflow task-finish` / `pre-pr`, `.toon` task digests, template wiring) | Product Spec `§1.4 AC8`, `§3.4.3`, `§3.5`, `D8`, `D9`; Operator Steering | `U3.1b`, `U3.2b`, `U3.2c`, `U3.2e`, `U3.3a`, `U3.3b`, `U3.4a`, `U3.4b` | `saw_red`: `gsd shape`, `gsd tokenize`, and `gsd workflow` return exit `2` (unknown command). `green_after_red`: `go test -count=1 ./internal/cli/...` (`TestWorkflowComposite`, `TestShapeAndTokenizeCLI`) proves mandatory `--session-id` `session.Verify`, `ops.ExecFixedArgv` runner allowlists, pre-`Shape` `Redact` + post-`Shape` `<= 2,400t` cap, `.gsd/runtime/task-digests/{task_id}.toon` (`<= 120t` `DecodeAdaptive`-valid), diff-bound `pre-pr` receipts, and `gsd shape`/`gsd tokenize` containment. |
| `R-TOKENMASTERX` / `AC9` (`gsd tokenomics` zero-LLM single-count ledger + `Waza` `P50`/`P90`/`P99` package duration TSV -> `test-graph`) | Product Spec `§1.4 AC9`, `§3.4.5`, `D5`, `D10` (`references/waza`) | `U3.3a`, `U3.3b` | `saw_red`: `internal/tokenomics` and `gsd tokenomics` fail `TestTokenomicsReportAndShipmentBrief` and `TestDurationTSVExportFeedsTestGraph`. `green_after_red`: `go test -count=1 ./internal/tokenomics/... ./internal/testgraph/... ./internal/cli/...` (`TestTokenomics`, `TestDurationTSV`) proves producer-backed single-count session billing with `EpochID` cross-sink dedup, concrete `shaper_tokens_saved` + `toon_tokens_saved`, and `.gsd/runtime/test-durations.tsv` consumption in `testgraph`. |

---

## Implementation Units

### Unit `U3.1a`: Export Rooted OS-Released Kernel Lock in `internal/ops` & Add Session Producer Fields on `telemetry.TaskTelemetryEpoch`

* **Execution Posture**: `test-first` (`P1-1` / `P1-9` / `P-004`: add failing `<task-id>:<TestName>` lock-contention and symlink/hardlink refusal tests in `internal/ops/reviewlock_root_test.go` before exporting `AcquireOSLockFileInRoot` and adding optional epoch attribution fields).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/ops/reviewops.go`
  * `internal/ops/reviewlock_root_test.go`
  * `internal/telemetry/epoch.go`
* **Changes**:
  * Export `AcquireOSLockFileInRoot(ctx context.Context, dirRoot *os.Root, lockLeaf string) (func(), error)` in `internal/ops/reviewops.go` wrapping `acquireOSLockFileInRoot` (`internal/ops/reviewlock_unix.go` & `internal/ops/reviewlock_windows.go`), enforcing `O_NOFOLLOW` / `FILE_FLAG_OPEN_REPARSE_POINT`, `InspectRegularSingleLinkFile` (`nlink == 1`), `LockFileEx` / `syscall.Flock`, and post-lock `os.SameFile` identity verification (`MCP: false` — zero changes to `ops.DefaultRegistry()`).
  * Add backward-compatible optional producer fields `SessionID string` (`json:"session_id,omitempty"`) and `SessionAttempt int` (`json:"session_attempt,omitempty"`) to `telemetry.TaskTelemetryEpoch` (`ToMap` / `EpochFromMap` in `internal/telemetry/epoch.go`, auto-populated from `GSD_SESSION_ID` / `GSD_SESSION_ATTEMPT` when present) so both JSONL and SQLite telemetry sinks carry authoritative `(session_id, session_attempt)` attribution into `tokenomics` (`P1-9`).
* **Verification**:
  * `go test -count=1 ./internal/ops/... ./internal/telemetry/... -run "TestAcquireOSLockFileInRoot|TestEpoch"` (and `GOOS=linux go build ./internal/ops/...`).

---

### Unit `U3.1b`: Implement `internal/session` Workspace-Locked Lease, `Waza` Attempt Lineage, `<= 320t` Brief & `PhaseCapabilityCache` Projection

* **Execution Posture**: `test-first` (`AC7`, `AC9`, `P-004`: author compilable typed structs/enums and stubs in `lease.go` and `brief.go` alongside failing `<task-id>:<TestName>` tests in `lease_test.go`).
* **Dependencies**: `blocks` on `U3.1a` (uses `ops.AcquireOSLockFileInRoot`).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/session/lease.go`
  * `internal/session/brief.go`
  * `internal/session/lease_test.go`
* **Changes**:
  1. **Workspace-Scoped Admission Lock, Typed Go Model & Liveness Guards (`internal/session/lease.go`)**:
     * Define typed string `const` enums (`SessionRole`, `LeaseStatus`, `LeasePhase`, `ReasonCode`) and structured `*LeaseError{Code ReasonCode, Message string, Err error}` implementing `Unwrap()` (`errors.Is`/`errors.As`), and accept `ctx context.Context` as the first parameter on all I/O/lock functions (`Acquire`, `Resume`, `Verify`, `Status`, `RecordUsage`, `MarkInBranchClosed`, `Release`, `ListSessions`, `EmitShipmentBrief`, `ProjectCapabilityHealth`).
     * Validate `workspaceRoot` before `filepath.EvalSymlinks` (rejecting UNC `\\`/`//`, Windows device prefixes, drive-relative paths, and symlink/reparse roots via `backlogroot.IsSymlinkOrReparsePoint`, then verifying `<workspace>/.gsd` resolves inside `<workspace>` and is not a link). Open `.gsd/runtime/sessions` (`0o700`) via `os.OpenRoot` and serialize **all** `Acquire`, `Resume`, `RecordUsage`, `MarkInBranchClosed`, and `Release` mutations under **one workspace-scoped OS kernel lock** `.gsd/runtime/sessions/.admission.lease.lock` via `ops.AcquireOSLockFileInRoot` (`P1-1`: eliminates cross-shipment scan/publish TOCTOU races and concurrent `shipment-brief.md` clobber!).
     * Validate `shipmentID` (`gates.ValidateClosureID`), `sessionID` (`\A[A-Za-z0-9][A-Za-z0-9._:-]{0,127}\z`), `role` (`"ship"` or `"stage"`), and any caller-supplied `PID` (`pid > 1 && shipmentclose.IsProcessAlive(pid) == true` on the local host; reject dead/spoofed PIDs fail-closed!).
     * Persist `.gsd/runtime/sessions/{shipment_id}.json` (`SchemaVersion = "1.0.0"`): `shipment_id`, `session_id`, `role`, `pid`, `host`, `pr_mode`, `attempt` (`>= 1`), `status` (`"active"` or `"closed"`), `phase` (`"executing"` or `"in_branch_closed"`), `started_at_utc`, `updated_at_utc`, `in_branch_closed_at_utc`, `closed_at_utc`, `base_sha`, `anchor_sha`, `brief_emitted`, `brief_tokens`, `history` (`[]AttemptRecord` with per-attempt `Usage SessionUsage`), and current-attempt `usage` (`SessionUsage{InputTokens, CacheReadTokens, OutputTokens, Turns, AICCost, EvidenceClass}`, defaulting `EvidenceClass = "unavailable"` until `RecordUsage` or `Release` supplies real host counters!).
     * Under `.admission.lease.lock` when `workflow.enforce_session_per_shipment` is `true` (default `true`):
       * `Acquire`: rejects `session_id` with `MULTI_SHIPMENT_SESSION_REUSE` if found on any other shipment's current or historical attempts; rejects with `OTHER_SHIPMENT_SESSION_ACTIVE` (`P-001`) if any other shipment is `status == "active"` with a live or cross-host unverified PID; on `{shipment_id}.json`, idempotent re-acquire with matching `(session_id, pid, host)` completes `EmitShipmentBrief` if a prior crash left `attempt == 1 && !brief_emitted` without incrementing `attempt`, while mismatched/concurrent callers fail with `SESSION_ALREADY_ACTIVE` (live/unverified PID), `SESSION_RECOVERY_REQUIRED` (provably dead PID), or `SESSION_ALREADY_CLOSED`.
       * `Resume`: requires `checkpoint.Scan`-validated V1 checkpoint (`agent == role`, `context.shipment_id == shipmentID`), **strictly rejects `ConfirmOwnerDead: true` whenever same-host `shipmentclose.CheckRecordedProcessLiveness` reports `Alive == true`** (admitting `ConfirmOwnerDead` only when the recorded transient child PID is provably dead or cross-PID wrapper handoff has no live holder and no active cascade pair lock), archives the prior attempt + its `SessionUsage` into `history`, increments `attempt++`, sets `brief_emitted: false` (`BriefSkippedOnResume: true`), and never touches `.gsd/runtime/shipment-brief.md` (`FM-4`).
       * `Verify` / `RecordUsage` / `MarkInBranchClosed` / `Release`: `Verify` requires a non-empty `sessionID` matching the active lease (`SESSION_MISMATCH` if lease is missing/closed/mismatched, `MULTI_SHIPMENT_SESSION_REUSE` if used elsewhere) and admits `status == "active"` across both `phase == "executing"` and `phase == "in_branch_closed"` so Phase 2/3 operations remain lease-protected until `gh pr merge` succeeds (`P1-3`)! `RecordUsage` persists incremental attempt usage snapshots so crashed attempts retain recorded usage (`P1-9`). When `lease.Phase == "in_branch_closed"`, `Release` **requires** `--merge-sha <40-hex>` and verifies via `ops.ExecFixedArgv` (`git`) that `<merge-sha>` is a two-parent merge commit reachable on `refs/remotes/origin/<defBranch>` (or `<defBranch>`) with `git merge-base --is-ancestor <lease.AnchorSHA> <merge-sha>`, failing closed with `SESSION_RELEASE_PRE_MERGE_FORBIDDEN` on any premature pre-merge release attempt! When `Release` omits token-count flags, it preserves any previously recorded `lease.Usage` from `RecordUsage` intact rather than overwriting it with zeros.
  2. **Deterministic `<= 320`-Token Brief & Unified `ops.PhaseCapabilityCache` Projection (`internal/session/brief.go`)**:
     * `EmitShipmentBrief(ctx, ...)`: runs **only** on `attempt == 1` (`!brief_emitted`). Renders `.gsd/runtime/shipment-brief.md` with **zero volatile timestamps, PIDs, or UUIDs** (`FM-4`), iteratively trimming task/root/package previews — plus a terminal byte/UTF-8 rune-boundary clamp (`<= 1,280` bytes) — so `outputshape.EstimateTokens(brief) <= 320` holds unconditionally.
     * `ProjectCapabilityHealth(ctx, ...)`: unifies directly with `ops.NewPhaseCapabilityCache(workspaceRoot)` (`.gsd/runtime/capability-health-cache.json`, `P1-2`) rather than creating a second competing health file; runs bounded live `.bin/engram(.exe)` and `.bin/kbdb(.exe)` probes through `ProbeOrReuseCapabilitySurface` (zero caller-manufactured `--set` flags, honoring `P-014` Tier A item 4!) and formats `CAPABILITY_HEALTH: engram=<READY|DEGRADED|UNAVAILABLE> kbdb=<READY|DEGRADED|UNAVAILABLE>` (`R6.1`).
* **Verification**:
  * `go test -count=1 ./internal/session/...`: covers concurrent `Acquire` goroutine contention on both identical and distinct `session_id`/shipment pairs, interrupted `attempt == 1` brief recovery, live-PID `--confirm-owner-dead` refusal, dead-PID `--pid` refusal, checkpoint `Resume` (`attempt: 2`, brief byte-untouched), `RecordUsage` preservation into `history[].usage`, `PhaseCapabilityCache` projection, and `GOOS=linux go build ./internal/session/...`.

---

### Unit `U3.2a`: Pure Closure Bundle Byte Validator & Unified Branch-Bound Topology Proof (`internal/gates`)

* **Execution Posture**: `test-first` (`74AF1E14` / `P1-4` / `P1-5` / `P-004`: add failing `<task-id>:<TestName>` unit tests in `internal/gates/gates_test.go` before updating `closure_contract.go` and `topology.go`).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/gates/closure_contract.go`
  * `internal/gates/topology.go`
  * `internal/gates/gates_test.go`
* **Changes**:
  1. **Mode-Aware Pure Byte Validator `ValidateClosureBundleBytes` (`internal/gates/closure_contract.go`, `P1-5`)**:
     * Add `CanonicalInBranchClosureFilenameTemplate = "{shipment_id}-{feature_id}-closure.md"`, `CanonicalInBranchClosurePatternDoc = "{{DOCS_CLOSURE}}/{shipment_id}-{feature_id}-closure.md"`, `inBranchClosureFileRe`, `BuildInBranchClosurePath`, and `MatchCanonicalClosureFilename(name string) (shipmentID, featureID string, isInBranch, ok bool)` (**checking `canonicalClosureFileRe` `-post-merge-closure.md` BEFORE `inBranchClosureFileRe` `-closure.md`**).
     * Update `ClassifyClosureCandidates` to skip symlinks/non-regular entries (`e.Type().IsRegular()`) and prioritize `-post-merge-closure.md` before `-closure.md` in `CanonicalMatches`.
     * Expose pure, byte-slice-driven `ValidateClosureBundleBytes(closureFilename string, closureRaw, evidenceRaw, archivedShipmentRaw []byte, expectedShipmentID string) ClosureBundleValidationResult` (plus `ValidateClosureArtifactOnDisk` wrapper for regular-file workspace reads):
       * Validates `ClosureArtifactComplete(fm)` and `ValidateClosureConditions(fm, false)`.
       * Checks nested `post_close.postcondition_verdict == "pass"` (and `phase == "post_close"`, `shipment_id`, `feature_id`, `selected_close_path == close_path`) inside `evidenceRaw` whenever `close_evidence` is declared or `isInBranch == true` (preserving legacy pre-`192-F` `-post-merge-closure.md` files that omit `close_path`).
       * When `isInBranch == true`: requires `closure_mode == "in_branch"` (or omitted defaulting to `"in_branch"`), 40-hex `last_code_affecting_head` matching `evidence["last_code_affecting_head"]`, `merge_commit_sha == nil` in both Markdown and `evidenceRaw` (never fabricated pre-merge), and when `archivedShipmentRaw` is supplied, verifies `status == "shipped" || (status == "archived" && archived_status == "shipped")`.
       * When `isInBranch == false`: preserves 100% existing `-post-merge-closure.md` `merge_commit_sha` parity.
  2. **Unified Committed Branch-Bound Anti-Spoofing Proof in `topology.go` (`P1-4`)**:
     * Implement one shared helper `VerifyCombinedInBranchClosureProof(wsAbs, relBacklog, shipmentID, prModeOverride string)` called by **both** `EvaluatePRModeStagingAdmission` and `EvaluateActiveShipmentInvariantWithPRMode(workspace, shipmentID, phase, prModeOverride string)` (keeping `EvaluateActiveShipmentInvariant` delegating with `""` for backward compatibility):
       1. Resolves `<targetRef>` strictly against a verified remote ref (`git rev-parse --verify --quiet refs/remotes/origin/<defBranch>^{commit}`, failing closed with `STAGING_MANIFEST_NOT_ON_MAIN` whenever remote `origin` is absent or unfetched unless an explicit unit-test local-only seam is enabled!), and resolves `mergeBase := git merge-base HEAD <targetRef>` (failing closed on error).
       2. Confirms `<relBacklog>/archive/{shipment_id}.md` is absent from the resolved `<targetRef>` tree AND `<mergeBase>` tree (and local `refs/heads/<defBranch>` when present) via `git ls-tree <commit> -- <relBacklog>/archive/{shipment_id}.md` (`exit 0` with empty stdout == proven absent; non-zero exit == fail closed!).
       3. Confirms `<relBacklog>/queue/{shipment_id}.md` existed in `<mergeBase>..HEAD` (`git log -n 1 --format=%H <mergeBase>..HEAD -- <relBacklog>/queue/{shipment_id}.md` non-empty).
       4. **External CLI `lifecycle`/`ambient` checks ALWAYS enforce strict committed Phase 3 proof**: reads `HEAD:<relBacklog>/archive/{shipment_id}.md`, `HEAD:<closureRel>/{shipment_id}-{feature_id}-closure.md` (`MatchCanonicalClosureFilename` with **`isInBranch == true` ONLY** — historical `*-post-merge-closure.md` is rejected!), and `HEAD:docs/closure/evidence/{shipment_id}-{feature_id}-close-evidence.json` from `HEAD` and requires `ValidateClosureBundleBytes` + `git merge-base --is-ancestor <last_code_affecting_head> HEAD` to pass! Uncommitted mid-Phase-2 working-tree state never passes external `lifecycle`; `RunCloseBundle` runs its topology precheck *before* moving `queue/{S}.md` (while `HEAD` still carries `queue/{S}.md`!).
       5. Update `ScanOpenClosureConditions` (`topology.go:1671`) to use `MatchCanonicalClosureFilename`.
* **Verification**:
  * `go test -count=1 ./internal/gates/...`: covers unfetched-`origin` fail-closed refusal, stale-`origin` `merge-base` historical-shipment spoofing refusal, `*-post-merge-closure.md` spoofing refusal, uncommitted Phase 2 external `lifecycle` refusal, valid committed Phase 3 `combined` in-branch closure pass, `--pr-mode split` refusal, and 100% legacy `-post-merge-closure.md` compatibility.

---

### Unit `U3.2b`: `internal/shipmentclose` Pre-Spawn & Supervisor-Admission `52C8BF78` Lineage, `PrewriteCommitGraph` & `in_branch` Evidence Contract

* **Execution Posture**: `test-first` (`52C8BF78`, `74AF1E14`, `P1-7`, `P-004`: add failing `<task-id>:<TestName>` tests in `cascade_close_hardening_test.go` covering attached, detached-supervisor, rollback, and recovery paths before updating `workflow.go` and `supervisor.go`).
* **Dependencies**: `blocks` on `U3.2a`.
* **Files Affected (`3` files — exact `ART-02` width budget, explicitly owning `supervisor.go`!)**:
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/supervisor.go`
  * `internal/shipmentclose/cascade_close_hardening_test.go`
* **Changes**:
  1. **Pre-Spawn & Supervisor-Admission Locked `supersedes_run_id` Validation (`workflow.go` + `supervisor.go`, `52C8BF78` / `P1-7`)**:
     * Validate `supersedes_run_id` via `readVerifiedEvidenceRecord` + `extractValidSupersedesRunID` (`nil`/absent -> `("", nil)`; 32-hex lowercase -> `(s, nil)`; any other value -> typed `ExitLocked` refusal) at **every** locked admission boundary **before** any child process spawns or rollback rewrites (`RunClassifyOnly`, `RunCascadeClose`, `ValidateSupervisorPreSpawn` & `RunDetachedSupervisor` in `supervisor.go` preserving `ExitLocked` rather than mapping to `never_started` and performing zero `rollbackInvokingEvidence` rewrite on corrupt lineage, `rollbackInvokingEvidence`, and `RecoverCascadeClose`), passing the validated `supersedesRunID` directly into `cascadeRunState` -> `executeSupervisedClose`!
  2. **Attached `PrewriteCommitGraph` & `in_branch` JSON `null` `merge_commit_sha` (`workflow.go`)**:
     * Add `PrewriteCommitGraph(ctx context.Context, workspaceRoot string)` (`ops.ExecFixedArgv` running `git commit-graph write --reachable` with `gates.SanitizedGitEnv()`, `30s` timeout, attached lineage) invoked before `ExecuteShipSubprocessFunc`.
     * Update `validateCascadeIdentifiers` & `RunCascadeClose`: when `ClosureMode == "in_branch"`, reject `Detach: true` with `ExitInput`, validate 40-hex `LastCodeAffectingHead` (passing `--sha <LastCodeAffectingHead>` to `backlogit`), and write `"closure_mode": "in_branch"`, `"last_code_affecting_head": LastCodeAffectingHead`, and JSON `null` (`"merge_commit_sha": nil`) into `pre_close`, `invoking`, and `post_close` evidence records!
* **Verification**:
  * `go test -race -count=1 ./internal/shipmentclose/... -run "TestReplacePreClose|TestPrewriteCommitGraph|TestInBranchEvidence"` (and without `-race` where unsupported): proves malformed `supersedes_run_id` returns `ExitLocked` with `0` child spawns and `0` evidence rewrites across attached, detached-supervisor, rollback, and recovery paths, and proves `supersedes_run_id` + JSON `null` `merge_commit_sha` survive end-to-end.

---

### Unit `U3.2f`: Pair-Locked Journaled `P-015` `SAFE_CLOSE`, Approval-Gated `RunCloseBundle`, Recoverable `--reanchor-in-branch` & `P-020` Check (`internal/shipmentclose`)

* **Execution Posture**: `test-first` (`P0-1`, `P1-6`, `R5.2`, `R6.2`, `P-004`: author failing `<task-id>:<TestName>` tests in `close_bundle_test.go` and compilable stubs in `close_bundle.go`).
* **Dependencies**: `blocks` on `U3.2a` and `U3.2b`.
* **Files Affected (`2` files — `<= 3` `ART-02` width budget)**:
  * `internal/shipmentclose/close_bundle.go`
  * `internal/shipmentclose/close_bundle_test.go`
* **Changes**:
  * All exported functions (`CheckCompactContextThresholds`, `RunCloseBundle`) take `ctx context.Context` first, run `EvaluatePRModeStagingAdmission` + `EvaluateActiveShipmentInvariantWithPRMode` *before* mutating `queue/{S}.md`, execute subprocesses exclusively via `ops.ExecFixedArgv` (`gates.SanitizedGitEnv()`, `16 MiB` bounded output, SHA-256-pinned `Resolved.Path` verified by `VerifyBinarySHA256Func`, `!gates.IsOptionLike` on every positional ID/SHA), and scrub subprocess streams + diagnostics through `Redact` + `strings.ToValidUTF8` **before** calling `outputshape.Shape` (+ post-`Shape` `<= 2,400t` UTF-8 cap)!
  * **Per-Closure Destructive `CASCADE` Approval Gate (`P0-1`)**: Mutating `RunCascadeClose` runs **only** when `opts.AllowCascade` is `true` with a validated non-empty `opts.OperatorReason` appended atomically to `.gsd/gates/close-bundle-audit.jsonl`. Without `opts.AllowCascade`, `SelectedClosePath == "cascade"` halts cleanly at `pre_close` (`CASCADE_APPROVAL_REQUIRED`, `0` mutations) when `opts.RequireCascadeApproval` is `true`, or executes the non-destructive `P-015` `SAFE_CLOSE` path!
  * **Pair-Locked, Journaled Verify-After-Each `SAFE_CLOSE` (`P1-6`)**: Holds `AcquirePairLock` and writes `.gsd/gates/cascade-close/{S}-{F}.journal` (`mode: "safe_close"`), verifies pinned `backlogit` capabilities and member eligibility pre-mutation, archives each explicit manifest member one at a time via `ops.ExecFixedArgv` **re-verifying parent-feature and out-of-manifest survival + byte-invariance after EVERY individual operation** (halting immediately with `postcondition_verdict: "fail"` and `mutation_state: "indeterminate"` on any drift or non-zero exit without publishing a passing close!), transitions/archives `<shipment_id>` individually (never `shipment ship`), keeps `INV-12` separate and approval-gated, verifies `P-007` zero tracked archive deletions, and finalizes `close-evidence.json` (`phase: "post_close"`, `selected_close_path: "safe_close"`, `post_close.postcondition_verdict: "pass"`, preserving `supersedes_run_id`).
  * **Idempotent Recoverable `--reanchor-in-branch` Under Pair Lock (`P1-6`)**: Requires `opts.AllowReanchor` + `opts.OperatorReason` (audited to `.gsd/gates/close-bundle-audit.jsonl`), requires `opts.AnchorSHA` to equal the **verified current `HEAD` commit** (`git rev-parse --verify HEAD^{commit} == opts.AnchorSHA`) with passing delta test/review proof and `git merge-base --is-ancestor <oldAnchorSHA> <opts.AnchorSHA>` while `<targetRef>` still lacks `archive/{S}.md`, re-verifies archived manifest members + out-of-manifest invariance, writes `.superseded-<oldRunID>.json` via `os.OpenRoot` `O_CREATE|O_EXCL` (on retry after an interrupted mid-reanchor crash where `.superseded-<oldRunID>.json` already exists, verifies its SHA-256 matches the expected immutable predecessor record and resumes only incomplete `close-evidence.json` + `{S}-{F}-closure.md` atomic refresh steps!), and re-validates via `gates.ValidateClosureBundleBytes`.
  * **`CheckCompactContextThresholds(ctx, opts)` (`R6.2`)**: Skips symlinks/reparse points (`!backlogroot.IsSymlinkOrReparsePoint && IsRegular()`), enforces `<= 8 MiB` `utf8.Valid` reads, and returns `threshold_noop` (`CompactionStatus: "done"`) when `CandidatesFound == false`.
* **Verification**:
  * `go test -race -count=1 ./internal/shipmentclose/... -run "TestCloseBundle|TestSafeCloseVerifyAfterEach|TestReanchorInBranch|TestCompactContextThresholds"`: tests unapproved-`CASCADE` refusal/safe-close routing, mid-loop `SAFE_CLOSE` drift halt, interrupted `--reanchor-in-branch` retry at both backup and Markdown boundaries, and pre-`Shape` secret redaction.

---

### Unit `U3.2d`: Pinned Merged-Tree Single-Branch Closure Proof in `DOC-01` & `checkpoint/finalize.go` (`74AF1E14`)

* **Execution Posture**: `test-first` (`P1-5` / `P-004`: add failing `<task-id>:<TestName>` tests in `internal/detectors/doc/doc01_test.go` covering both `DOC-01` and `checkpoint.VerifyCheckpointTerminalCondition`).
* **Dependencies**: `blocks` on `U3.2a` (uses `gates.MatchCanonicalClosureFilename` and `gates.ValidateClosureBundleBytes`).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/detectors/doc/doc01.go`
  * `internal/checkpoint/finalize.go`
  * `internal/detectors/doc/doc01_test.go`
* **Changes**:
  1. **`DOC-01` Single-Branch `{S}-{F}-closure.md` Validation (`internal/detectors/doc/doc01.go`)**:
     * Extend `TargetGlobs` with `"**/*-closure.md"` and `"docs/closure/*-closure.md"`, and route `discoverClosureFiles`, `validateClosureArtifact`, and `checkCloseEvidence` through `gates.MatchCanonicalClosureFilename` + `gates.ValidateClosureBundleBytes` (`-post-merge-closure.md` checked before `-closure.md`, validating nested `post_close.postcondition_verdict == "pass"` and `in_branch` `last_code_affecting_head` + `merge_commit_sha == nil`).
  2. **Single-Resolved Commit SHA Proof in `VerifyCheckpointTerminalCondition` (`internal/checkpoint/finalize.go`, `P1-5`)**:
     * Resolve `baseCommitSHA := git rev-parse --verify origin/<baseRef>^{commit}` **exactly once** at entry, and use that immutable `baseCommitSHA` (never re-resolving mutable `origin/<baseRef>`) for `git ls-tree <baseCommitSHA>:<closureRelSlash>`, all three `git show <baseCommitSHA>:...` blob reads (`archive/{shipment_id}.md`, `{S}-{F}-post-merge-closure.md` preferred before `{S}-{F}-closure.md`, and `docs/closure/evidence/{S}-{F}-close-evidence.json`), `gates.ValidateClosureBundleBytes`, AND `git merge-base --is-ancestor <last_code_affecting_head> <baseCommitSHA>`!
* **Verification**:
  * `go test -count=1 ./internal/detectors/doc/... ./internal/checkpoint/...`: includes a regression test where `origin/<baseRef>` moves mid-finalization and verifies `baseCommitSHA` pins discovery, all 3 blobs, and ancestry atomically.

---

### Unit `U3.3a`: Producer-Backed `internal/tokenomics` Single-Count Ledger & `P50`/`P90`/`P99` TSV -> `internal/testgraph`

* **Execution Posture**: `test-first` (`AC9` / `P1-8` / `P1-9` / `P-004`: author compilable typed structs and stubs in `ledger.go` alongside failing `<task-id>:<TestName>` tests in `ledger_test.go`).
* **Dependencies**: `blocks` on `U3.1b` (`internal/tokenomics` imports `internal/session`).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/tokenomics/ledger.go`
  * `internal/testgraph/testgraph.go`
  * `internal/tokenomics/ledger_test.go`
* **Changes**:
  1. **Producer-Backed `Waza` Single-Count Billing & Cross-Sink Epoch Deduplication (`internal/tokenomics/ledger.go`, `P1-9`)**:
     * `BuildReport(ctx context.Context, opts ReportOptions) (TokenomicsReport, error)` performs contained `utf8.Valid` (`<= 8 MiB`) reads over `.gsd/runtime/sessions/*.json`, `.gsd/telemetry/*.jsonl` + SQLite (`telemetry.LoadFromSQLite` **deduplicated by `EpochID`** so dual-sink setups never double-count!), and `.gsd/runtime/receipts/{tasks,pre-pr}/*.json`.
     * **Explicit Producer Attribution & `Waza` Single-Count Precedence**:
       1. Deduplicated `TaskTelemetryEpoch` records associate to a lease attempt primarily by exact `(ep.SessionID, ep.SessionAttempt)` emitted by `U3.1a`'s producer fields across both JSONL and SQLite sinks, falling back to `(shipment_id, started_at in [attempt.StartedAtUTC, attempt.EndedAtUTC])` strictly for unambiguous legacy pre-Wave-3 records!
       2. For each attempt in `lease.History` + current `lease.Usage`: if `Usage.EvidenceClass` is `"exact"` or `"approximate"`, bill that `(session_id, attempt)` **once** from `SessionUsage` and use matching epochs strictly for stage breakdown; if `Usage.EvidenceClass == "unavailable"` (e.g., standalone CLI/IDE sessions or crashed attempts without host counters), sum only non-overlapping leaf epochs (`Subagent != "_Orchestrator"`) and mark `ShipmentBilling.EvidenceClass = "approximate"` (or `"unavailable"` when `0` token epochs exist — never claiming `"exact"` over incomplete active data per `Waza` `evidencestate/usage.go`!).
       3. Count `shaper_tokens_saved` and `toon_tokens_saved` strictly once per unique transformation source (`receipts/tasks/{task_id}.json` owns its `task-digests/{task_id}.toon` delta — never double-summing both the receipt and the `.toon` file!).
  2. **`ops.ExecFixedArgv` `RunSelectiveSinceContext`, `-cover`-Safe Timing Capture & Integer Nearest-Rank TSV (`internal/testgraph/testgraph.go` + `ledger.go`, `P1-8`, `P1-9`, `P1-10`)**:
     * Add `RunSelectiveSinceContext(ctx context.Context, ...)` in `internal/testgraph/testgraph.go` (with `RunSelectiveSince` delegating via `context.Background()`), executing test commands exclusively via `ops.ExecFixedArgv` against allowlisted test runners (`go`, `pytest`, `npx`, `npm`, `pnpm`, `yarn`, `cargo`) with `gates.SanitizedGitEnv()` and `16 MiB` bounded buffers (`P1-8`).
     * Parse per-line (`strings.TrimRight(line, "\r")`) Go package timings via `^(?:ok|FAIL)[ \t]+(\S+)[ \t]+([0-9]+(?:\.[0-9]+)?)s(?:[ \t]+.*)?$` (handling `-cover` trailing columns, skipping `(cached)`/`[no test files]`/`[build failed]`, and resolving `<import_path>` via `Graph.Nodes` `ImportPath -> Node.ID` map including root module `"."`).
     * In `ExportDurationTSV(ctx, workspace, outRelPath)`: exclude timed-out/incomplete runs, compute exact integer nearest-rank percentiles on ascending sorted `samples` (`idx := max(0, min(n-1, (pct*n+99)/100-1))` for `pct` in `{50, 90, 99}`, formatted with `strconv.FormatFloat(..., 'f', 3, 64)`), write `.gsd/runtime/test-durations.tsv` via `ops.AtomicWriteFile`, and populate `SelectionResult.EstimatedDurationSumP90Ms` (`json:"estimated_duration_sum_p90_ms,omitempty"`, documented honestly as a sum-of-package-P90 scheduling hint so legacy `--json` callers see zero breaking changes!).
* **Verification**:
  * `go test -count=1 ./internal/tokenomics/... ./internal/testgraph/...`: tests mixed shipments (`1` `"exact"` attempt + `1` crashed `"unavailable"` attempt + duplicated JSONL/SQLite `EpochID`s), single-source TOON/shaper savings accounting, `-cover`/CRLF/`(cached)` timing parsing, `ops.ExecFixedArgv` shell-runner rejection, and integer nearest-rank TSV -> `SelectImpacted` round-trip.

---

### Unit `U3.2c`: Format Adapter Extensions, First-Class `gsd shape` & `gsd tokenize` CLIs, `closure-evidence` `--format` & Topology Lease Hook (`internal/cli`)

* **Execution Posture**: `test-first` (`P1-3` / `P1-8` / `P1-9` / `P-004`: author failing `<task-id>:<TestName>` tests in `internal/cli/toon_cli_test.go` before updating `format_output.go` and `cli.go`).
* **Dependencies**: `blocks` on `U3.1b` and `U3.2a`.
* **Files Affected (`3` files — exact `ART-02` width budget, explicitly budgeting `format_output.go`!)**:
  * `internal/cli/format_output.go`
  * `internal/cli/cli.go`
  * `internal/cli/toon_cli_test.go`
* **Changes**:
  1. **Extended Format Parser & Byte-Identical `--json` / `raw` Guarantees (`internal/cli/format_output.go`)**:
     * Keep existing `runWithOutputFormat` (`--format toon|json`) untouched for Wave 2 commands, add `"closure-evidence"` to `runGateWithFormat` (`evaluateClosureEvidenceCLI` preserves `CanonicalClosurePatternDoc` on `*-post-merge-closure.md` for `FM-3` `--json` parity while reporting `CanonicalInBranchClosurePatternDoc` on `*-closure.md`), and add `parseExtendedOutputFormat` supporting `toon`, `json`, `text`, `table`, and `raw` plus `resolvePreferredStructuredFormat` (honoring `workflow.output_format_llm: "toon"` only when format is unset AND `--json` is absent AND command default is structured rather than `raw`, while letting human operators pass `--format text` or `--format table` at any time!).
  2. **First-Class `gsd shape` (`gsd format shape`), `gsd tokenize` & Lifecycle Lease Hook (`internal/cli/format_output.go` + `cli.go`)**:
     * `gsd shape` (and `gsd format shape` in `runFormat`): validates `--max-tokens` in `[1, 2400]` (exit `2` otherwise), reads contained files (`ops.ReadContainedReviewFile`) or saturated `io.LimitReader(stdin, MaxFormatInputBytes+1)` (`utf8.Valid` verified), scrubs input via `shipmentclose.Redact` **before** calling `outputshape.Shape` (`P1-8`), applies a deterministic UTF-8 rune-safe truncation fallback (`<= maxTokens * 4` bytes + redacted spill write) whenever `res.Bypassed && !ExactRead && res.TokensAfter > maxTokens` (closing the `"Error"`-prefix bypass!), and defaults to `raw` stdout unless `--stats`, `--json`, or `--format json|toon|text` is passed.
     * `gsd tokenize`: bounded `ops.ReadContainedReviewFile` / `io.LimitReader(stdin, MaxFormatInputBytes+1)` + `utf8.Valid` check, wrapping `outputshape.EstimateTokens`, `--compare-toon` (`toon.EncodeJSONBytesAdaptive` delta), and `--budget <max_tokens>` (exit `1` when `tokens > budget`).
     * In `runGatePipelineTopology` (`cli.go`): route `pipelineTopologyShipmentChecks` through `gates.EvaluateActiveShipmentInvariantWithPRMode(workspace, shipment, phase, prModeOverride)` so both topology checks share the exact same resolved PR mode, accept `[--session-id <sid>]` (falling back to `GSD_SESSION_ID`), and when `phase == "lifecycle"` and `shipment != ""` and `workflow.enforce_session_per_shipment` is `true`, **unconditionally** require `session.Verify(ctx, workspace, shipment, sessionID)` at the CLI composition boundary (failing closed when no active lease or `--session-id` exists, while keeping `internal/gates` import-free of `internal/session`!).
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestCLITOONFormatProjections|TestShapeAndTokenizeCLI|TestGateClosureEvidenceSingleBranch"`: verifies `gsd shape` / `gsd format shape` (`"Error"`-prefix `<= 2,400t` cap, pre-`Shape` secret redaction in both stdout and `.gsd/runtime/logs/*.log`, `--max-tokens 0` / `2401` exit `2`), `gsd tokenize --budget --compare-toon`, `closure-evidence` single-branch + `-post-merge-closure.md` `--json` parity, `pipeline-topology --phase lifecycle` missing-lease refusal, and `TestOpMCPParityDefaultRegistry`.

---

### Unit `U3.2e`: Coarse-Grained `gsd workflow` Composites, Approval-Gated `gsd shipment close-bundle` & `gsd compact-context --check` (`internal/cli`)

* **Execution Posture**: `test-first` (`P0-1` / `P1-3` / `P1-8` / `P-004`: author failing `<task-id>:<TestName>` tests in `internal/cli/workflow_cmd_test.go` before implementing `workflow_cmd.go` and registering in `cli.go`).
* **Dependencies**: `blocks` on `U3.1b`, `U3.2f`, `U3.2c`, and `U3.3a`.
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/cli/cli.go`
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  1. **Mandatory Session Verification, Shared Canonical `owned_paths_digest`, & `ops.ExecFixedArgv` (`internal/cli/workflow_cmd.go`, `P1-3`, `P1-8`)**:
     * Validate `--task` via `\A[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*-T\z` and open `.gsd/runtime/{task-digests,receipts}` via `os.OpenRoot`.
     * Whenever `workflow.enforce_session_per_shipment` is `true`, **require** `--session-id <sid>` (or `GSD_SESSION_ID` env var) and execute `session.Verify(ctx, workspace, shipmentID, sessionID)` **before** any gate, test run, or file write across `task-finish`, `rubber-duck-receipt`, `pre-pr`, and `shipment close-bundle`!
     * Define **one shared canonical `computeOwnedPathsDigest(workspace, commitOrHEAD, manifestOwnedPaths)`** (SHA-256 over sorted `(slash_rel_path, git_blob_oid_or_missing)` from the task's `## File Budget` in `<backlogRoot>/{queue,archive}/{task_id}.md`) used identically by `task-finish`, `rubber-duck-receipt`, AND `pre-pr`!
     * `gsd workflow task-finish`: derives docs-only status from actual git diff via `docsonlycheck` (requiring `--baseline` + `--owned` for code tasks so `leaf-diff` surface verification is never silently skipped!), runs `gates.CheckLineEndings`, runs `testgraph.RunSelectiveSinceContext` (`ops.ExecFixedArgv`), scrubs stdout+stderr via `shipmentclose.Redact` before `outputshape.Shape` (+ post-`Shape` `<= 2,400t` cap), writes `<= 120`-token `.gsd/runtime/task-digests/{task_id}.toon` (`toon.DecodeAdaptive`-verified), and writes `.gsd/runtime/receipts/tasks/{task_id}.json` bound to `(shipment_id, task_id, head_sha, owned_paths_digest)`.
     * `gsd workflow rubber-duck-receipt`: requires `--shipment <id> --task <task_id> --head <40-hex-ancestor-of-HEAD> --verdict <PASS|FAIL>` (`--session-id` verified), computing and binding the exact same `owned_paths_digest` at `--head`!
     * `gsd workflow pre-pr`: recomputes current `owned_paths_digest` at `HEAD` for every manifest task and requires BOTH `.gsd/runtime/receipts/tasks/{task_id}.json` (`passed == true`) AND `.gsd/runtime/receipts/rubber-duck/{task_id}.json` (`verdict == "PASS"`, `p0 == 0`, `p1 == 0`) to match `<shipment_id>` and current `owned_paths_digest` (so any edit to a task's owned files invalidates **both** receipts simultaneously, while unrelated commits to later tasks leave prior tasks' receipts valid!; any `--skip-rubber-duck-check` requires `--operator-reason` audited to `.gsd/gates/rubber-duck-override-audit.jsonl`), runs the `1x` unfiltered suite via `ops.ExecFixedArgv`, shapes redacted output (`<= 2,400t`), and writes `.gsd/runtime/receipts/pre-pr/{shipment_id}.json` bound to `(head_sha, candidate_tree_sha, canonical_runner)`.
  2. **Approval-Gated `gsd shipment close-bundle` & `gsd compact-context --check` (`workflow_cmd.go` + `cli.go`, `P0-1`)**:
     * `gsd shipment close-bundle`: requires verified `--session-id` / `GSD_SESSION_ID` pre-mutation, wires `AllowCascade` + `OperatorReason` (`--allow-cascade --operator-reason <reason>`), `RequireCascadeApproval` (`--require-cascade-approval`), `ReanchorInBranch` (`--reanchor-in-branch --allow-reanchor --operator-reason <reason>`), `PRModeOverride` (`--pr-mode`), and `SessionTransitionFunc` (`session.MarkInBranchClosed` on `--in-branch`, keeping the lease active through Phase 3 until post-merge `gsd session release`; `session.Release` on `--merge-sha`).
     * `gsd compact-context --check`: exposes `--format toon|json|text` over `shipmentclose.CheckCompactContextThresholds(ctx, opts)`.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestWorkflowComposite|TestCloseBundle|TestCompactContextCheck"`: proves missing/wrong `--session-id` fails closed before mutation, stale `rubber-duck` receipts invalidate when owned files change, unallowlisted `--runner "sh -c ..."` is rejected by `ops.ExecFixedArgv`, unapproved `CASCADE` never mutates via `shipment ship`, and `--format text|toon|json` works cleanly.

---

### Unit `U3.3b`: Wire `gsd session` & `gsd tokenomics` CLI Subcommands (`internal/cli`)

* **Execution Posture**: `test-first` (`AC7`, `AC9`, `P1-2`, `P1-9`, `P-004`: author failing `<task-id>:<TestName>` CLI integration tests in `internal/cli/session_tokenomics_cmd_test.go` before implementing `session_tokenomics_cmd.go` and registering in `cli.go`).
* **Dependencies**: `blocks` on `U3.1b`, `U3.3a`, and `U3.2e` (`cli.go` shared dispatcher serialization).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/cli/cli.go`
  * `internal/cli/session_tokenomics_cmd.go`
  * `internal/cli/session_tokenomics_cmd_test.go`
* **Changes**:
  1. **`gsd session` CLI Surface (`session_tokenomics_cmd.go` + `cli.go`)**:
     * Subcommands (`--format toon|json|text` via `parseExtendedOutputFormat`; `brief` defaults to `raw` Markdown):
       * `gsd session acquire --shipment <id> --session-id <sid> [--role ship|stage] [--pr-mode combined|split] [--pid <int>] [--workspace <path>] [--json] [--format toon|json|text]`
       * `gsd session resume --shipment <id> --session-id <new_sid> --checkpoint <filename> [--role ship|stage] [--confirm-owner-dead] [--pid <int>] [--workspace <path>] [--json] [--format toon|json|text]`
       * `gsd session verify --shipment <id> --session-id <sid> [--workspace <path>] [--json] [--format toon|json|text]`
       * `gsd session status [--shipment <id>] [--workspace <path>] [--json] [--format toon|json|text]`
       * `gsd session record-usage --shipment <id> --session-id <sid> --evidence-class <exact|approximate> --input-tokens <n> --output-tokens <n> [--cache-read-tokens <n>] [--turns <n>] [--aic-cost <float>] [--workspace <path>] [--json] [--format toon|json|text]`
       * `gsd session release --shipment <id> --session-id <sid> [--merge-sha <sha> | --anchor-sha <sha>] [--evidence-class <exact|approximate|unavailable>] [--input-tokens <n>] [--cache-read-tokens <n>] [--output-tokens <n>] [--turns <n>] [--aic-cost <float>] [--workspace <path>] [--json] [--format toon|json|text]` (defaults `EvidenceClass` to `"unavailable"` when token flags are omitted so standalone CLI/IDE runs fall back cleanly to `TaskTelemetryEpoch` leaf aggregation!)
       * `gsd session brief --shipment <id> [--resume] [--workspace <path>] [--json] [--format toon|json|raw]`
       * `gsd session capability-health [--phase <id>] [--index-token <tok>] [--header] [--workspace <path>] [--json] [--format toon|json|text]` (projects live/cached `.bin/{engram,kbdb}` probes via `ops.PhaseCapabilityCache` — **zero unprobed `--set` flags**, honoring `P-014` Tier A item 4!)
  2. **`gsd tokenomics` CLI Surface (`session_tokenomics_cmd.go` + `cli.go`)**:
     * `gsd tokenomics [--shipment <id>] [--since <iso-date>] [--export-durations-tsv [<path>]] [--workspace <path>] [--json] [--format toon|table|json|text]`: calls `tokenomics.BuildReport(ctx, ...)` and optional `tokenomics.ExportDurationTSV(ctx, ...)`.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestOneSessionPerShipmentLease|TestTokenomicsReportAndShipmentBrief|TestDurationTSVExportFeedsTestGraph"` (valid RE2 `|` alternation): exercises full `acquire -> verify -> duplicate-reject -> cross-shipment-reject -> record-usage -> checkpoint -> resume (attempt: 2, brief skipped) -> release`, probed `capability-health`, standalone `unavailable` vs SDK `exact` `tokenomics`, and TSV -> `gsd test-graph select`.

---

### Unit `U3.4a`: Pure Homogeneous Workflow Policy, Agent, Skill & Prompt Template + Mirror + Manifest Batch (`74AF1E14` & Shaper/TOON)

* **Execution Posture**: `characterization-first` (`batch_homogeneity: mechanical`, `complexity: low`, `harness-surface:none` — update all `11` template+mirror pairs synchronously within `<= 1,400` total changed lines so `gsd gate size` classifies as `SizeM`/`SizeL` without overflowing `MechanicalBatchThresholds[SizeL]`, refresh `.gsd/harness-manifest.yaml` LF-normalized SHA-256 checksums, and verify `gsd verify-workspace` + `./internal/frontmatter/...` green).
* **Dependencies**: `blocks` on `U3.2c`, `U3.2d`, `U3.2e`, and `U3.3b`.
* **Files Affected (`23` files `<= 25` mechanical-batch cap across `3` subsystems `templates/`, `.github/`, `.gsd/` — `0` `.go` files, `harness-surface:none`, `batch-homogeneity:mechanical`)**:
  * `templates/policies/workflow-policies.md.tmpl` & `.github/policies/workflow-policies.md`
  * `templates/agents/_orchestrator.agent.md.tmpl` & `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl` & `.github/agents/_stage.agent.md`
  * `templates/agents/_ship.agent.md.tmpl` & `.github/agents/_ship.agent.md`
  * `templates/skills/build-feature/SKILL.md.tmpl` & `.github/skills/build-feature/SKILL.md`
  * `templates/skills/pr-lifecycle/SKILL.md.tmpl` & `.github/skills/pr-lifecycle/SKILL.md`
  * `templates/skills/operational-closure/SKILL.md.tmpl` & `.github/skills/operational-closure/SKILL.md`
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl` & `.github/skills/shipment-reconcile/SKILL.md`
  * `templates/skills/compact-context/SKILL.md.tmpl` & `.github/skills/compact-context/SKILL.md`
  * `templates/skills/gsd-dark-mode/SKILL.md.tmpl` & `.github/skills/gsd-dark-mode/SKILL.md`
  * `templates/prompts/gsd-dark-mode.prompt.md.tmpl` & `.github/prompts/gsd-dark-mode.prompt.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  1. **Complete Tier 0 Constitutional Policy & Companion Skill/Prompt Alignment (`P1-4` Parity & Constitution `P2`)**:
     * In `workflow-policies.md` (`.tmpl` + mirror): synchronously update `P-001`, `P-007`, `P-010`, `P-015`, `P-020`, `P-021 C5` (permitting `custom_fields.source_stash_id` retirement across all explicit manifest members `items(S)` so multi-stash shipments retire every delivered stash cleanly without discretionary archival!), and append `Amendment Log 1.49.0` authorizing Phase 2 in-branch closure on `feat/{capability_slug}` in `workflow.pr_mode: "combined"` after Phase 1 CI passes on `last_code_affecting_head` while preserving post-merge closure in `workflow.pr_mode: "split"` and preserving per-closure destructive `CASCADE` approval (`P0-1`). Update `_ship.agent.md` (`.tmpl` + mirror) Role Boundary table to match `P-010`.
     * Update `compact-context/SKILL.md` (`.tmpl` + mirror) to document `gsd compact-context --check` (`threshold_noop` satisfying `P-020` when `candidates_found: false`) and `combined`-mode Phase 2 in-branch invocation, and update `gsd-dark-mode.prompt.md` (`.tmpl` + mirror) alongside `gsd-dark-mode/SKILL.md`!
  2. **`74AF1E14` Phase 1 -> Phase 2 -> Phase 3 Single-Branch Lifecycle & Shaper/TOON/Session Wiring**:
     * **Phase 1**: After `gsd workflow pre-pr --shipment {shipment_id} --session-id {session_id}` and `1x` End-of-Ship `Adversarial Review` converge on `last_code_affecting_head`, push `feat/{capability_slug}`, open Draft PR (`gh pr create --draft`), and run CI checks green on `last_code_affecting_head`.
     * **Phase 2**: Run `gsd shipment close-bundle --shipment {shipment_id} --session-id {session_id} --in-branch --anchor-sha {last_code_affecting_head} --format toon` (defaulting safely to verify-after-each `SAFE_CLOSE` unless per-closure `--allow-cascade --operator-reason` is authorized; prohibited from self-authorizing `--allow-cascade` or `--skip-rubber-duck-check`!), run LLM `compact-context` when `candidates_found: true`, retire manifest-bound `source_stash_id`s, author and validate `docs/closure/{shipment_id}-{feature_id}-closure.md` via `gsd gate closure-evidence`, run bounded candidate-tree Delta Re-Audit, and commit onto `feat/{capability_slug}`.
     * **Phase 3**: Push closure commits (triggering `synchronize` CI), promote via `gh pr ready <pr>`, request/verify Copilot review engagement + `gsd gate copilot-review` (`P-018`, re-anchoring via `gsd shipment close-bundle --shipment {shipment_id} --session-id {session_id} --in-branch --reanchor-in-branch --allow-reanchor --anchor-sha {new_head_sha} --operator-reason "P-021 C1 review fix <thread_or_commit>"` + refreshing `{S}-{F}-closure.md` if an in-scope `P-021 C1` code fix lands), merge once via `gh pr merge <pr> --merge` (`P-009`), and **immediately after merge succeeds**, run local `gsd session release --shipment {shipment_id} --session-id {session_id} --merge-sha {merged_sha}` (`0` post-merge git commits, `1 Shipment == 1 Branch == 1 PR == 1 Merge`).
     * Wire `gsd session`, `gsd workflow`, `gsd shape`, `gsd tokenize`, `--format toon` / `gsd format toon`, and `gsd tokenomics` across `_orchestrator`, `_stage`, `_ship`, `build-feature`, `pr-lifecycle`, and `gsd-dark-mode`, and refresh LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`.
* **Verification**:
  * `go test -count=1 ./internal/frontmatter/...` and `gsd verify-workspace --workspace . --gsd-home . --json` (`exit_code: 0`).

---

### Unit `U3.4b`: Positive & Negative Contract-Test Suite for `74AF1E14`, Policy Parity & Shaper/TOON Templates (`internal/verifyworkspace`)

* **Execution Posture**: `test-first` (`size: S`, `complexity: low`, `harness-surface:none` — includes temp-copy negative mutation assertions proving the test fails red whenever a required clause or template/mirror parity marker is stripped!).
* **Dependencies**: `blocks` on `U3.4a`.
* **Files Affected (`1` file — exact `ART-02` width budget)**:
  * `internal/verifyworkspace/workflow_refactor_contract_test.go`
* **Changes**:
  * Preserve all Wave 1 contract tests and add `TestSingleBranchDraftPRClosureAndShaperTOONContract` verifying all `11` template+mirror pairs (`workflow-policies.md` `1.49.0`, `_orchestrator`, `_stage`, `_ship`, `build-feature`, `pr-lifecycle`, `operational-closure`, `shipment-reconcile`, `compact-context`, `gsd-dark-mode` skill & prompt) plus negative mutation checks and a synthetic `combined` vs `split` topology/closure fixture assertion.
* **Verification**:
  * `go test -count=1 ./internal/verifyworkspace/... -run "TestStageEndOfCycleAdversarialReviewContract|TestShipSingleFullRegressionAndRubberDuckLoop|TestSingleBranchDraftPRClosureAndShaperTOONContract"`.

---

## Dependency Graph

```mermaid
flowchart LR
  U31a["U3.1a: internal/ops AcquireOSLockFileInRoot & telemetry session fields"] --> U31b["U3.1b: internal/session workspace lease, <=320t brief & PhaseCapabilityCache"]
  U31b --> U33a["U3.3a: internal/tokenomics Waza ledger & TSV + testgraph RunSelectiveSinceContext"]
  U31b --> U32c["U3.2c: CLI format_output, gsd shape/tokenize, closure-evidence & topology lease"]
  U32a["U3.2a: internal/gates ValidateClosureBundleBytes & branch-bound topology"] --> U32b["U3.2b: internal/shipmentclose 52C8BF78 workflow+supervisor & PrewriteCommitGraph"]
  U32a --> U32d["U3.2d: DOC-01 & checkpoint pinned-SHA closure proof"]
  U32a --> U32c
  U32a --> U32f["U3.2f: internal/shipmentclose journaled SAFE_CLOSE, close-bundle & P-020"]
  U32b --> U32f
  U31b --> U32e["U3.2e: CLI gsd workflow, close-bundle & compact-context"]
  U32f --> U32e
  U32c --> U32e
  U33a --> U32e
  U31b --> U33b["U3.3b: CLI gsd session & gsd tokenomics"]
  U33a --> U33b
  U32e --> U33b
  U32d --> U34a["U3.4a: 23-file homogeneous policy/agent/skill/prompt templates+mirrors + manifest"]
  U33b --> U34a
  U34a --> U34b["U3.4b: verifyworkspace positive+negative contract tests"]
```

* **Wave 1 (Parallel Roots — Disjoint Packages)**: `U3.1a` (`internal/ops` + `internal/telemetry`), `U3.2a` (`internal/gates`).
* **Wave 2 (Parallel Domain Foundations — Disjoint Packages)**: `U3.1b` (`internal/session`, depends on `U3.1a`), `U3.2b` (`internal/shipmentclose/{workflow.go,supervisor.go,cascade_close_hardening_test.go}`, depends on `U3.2a`), `U3.2d` (`internal/detectors/doc` + `internal/checkpoint`, depends on `U3.2a`).
* **Wave 3 (Parallel Engines & Base CLI — Disjoint Packages)**: `U3.2f` (`internal/shipmentclose/{close_bundle.go,close_bundle_test.go}`, depends on `U3.2a`, `U3.2b`), `U3.3a` (`internal/tokenomics` + `internal/testgraph`, depends on `U3.1b`), `U3.2c` (`internal/cli` format/shape/tokenize, depends on `U3.1b`, `U3.2a`).
* **Wave 4**: `U3.2e` (`internal/cli` workflow/close-bundle/compact-context, serialized after `U3.2c` on `cli.go` and depending on `U3.1b`, `U3.2f`, `U3.3a`).
* **Wave 5**: `U3.3b` (`internal/cli` session/tokenomics, serialized after `U3.2e` on `cli.go` and depending on `U3.1b`, `U3.3a`).
* **Wave 6**: `U3.4a` (`23` homogeneous non-Go template+mirror+manifest files, depends on `U3.2d`, `U3.3b`).
* **Wave 7**: `U3.4b` (`1` Go contract-test file, depends on `U3.4a`).

Zero cycles exist in the DAG, and every sequential `blocks` edge reflects a true compile, symbol, or shared-dispatcher (`internal/cli/cli.go`) dependency (`R2.2`).

---

## Decisions and Rationale

1. **One-Way Acyclic Package DAG (`cli -> tokenomics -> session -> shipmentclose -> gates` & `session -> ops`) + `SessionTransitionFunc` Callback**:
   * *Rationale*: Exporting `ops.AcquireOSLockFileInRoot` (`U3.1a`) and reusing `shipmentclose.IsProcessAlive` / `CheckRecordedProcessLiveness` + `ops.PhaseCapabilityCache` inside `internal/session` (`U3.1b`) eliminates duplicated OS syscall code and competing health files, while `shipmentclose.CloseBundleOptions.SessionTransitionFunc` (`MarkInBranchClosed` vs `Release`) keeps `gates` and `shipmentclose` 100% free of `session` imports.
2. **Dual-Mode (`in_branch` + `post_merge`) Closure Contract with Per-Closure `CASCADE` Approval (`74AF1E14`, `P0-1`)**:
   * *Rationale*: Eliminates `post-merge/*` branches and second closure PRs completely in `workflow.pr_mode: "combined"` (`1 Shipment == 1 Branch == 1 PR == 1 Merge`) while keeping `workflow.pr_mode: "split"` and all `61` historical `*-post-merge-closure.md` artifacts 100% valid, and gating mutating `CASCADE` behind explicit audited `--allow-cascade --operator-reason` (defaulting safely to journaled verify-after-each `SAFE_CLOSE`).
3. **Pre-Spawn Fail-Closed `supersedes_run_id` Validation (`52C8BF78`)**:
   * *Rationale*: Validating 32-hex `supersedes_run_id` via `readVerifiedEvidenceRecord` at every locked admission boundary before any subprocess spawns preserves replacement lineage across `classify-only`, `safe_close`, `cascade-close`, detached-supervisor, and `recover` paths while failing closed (`ExitLocked`) on malformed data.
4. **Preserve `--json` & `raw` Wire Contracts (`FM-3`) While Supporting `--format text|table|toon|json`**:
   * *Rationale*: Explicit `--json` always emits pure JSON and `gsd shape` / `gsd session brief` default to `raw` text/Markdown, while structured commands (`gsd workflow`, `gsd shipment close-bundle`, `gsd session`, `gsd tokenomics`, `gsd compact-context --check`) honor `workflow.output_format_llm: "toon"` by default and accept `--format text` / `table` for human terminal operators; zero `MCP: true` ops are added so `.mcp.json` stays untouched (`P-011`).

---

## Risks and Caveats

* **Risk 1 — Phase 3 `pipeline-topology` Spoofing or Unfetched Remote False Pass (`74AF1E14`)**:
  * *Mitigation*: `U3.2a`'s unified branch-bound proof verifies `refs/remotes/origin/<defBranch>^{commit}` and `merge-base`, proves `archive/{S}.md` is absent from both resolved trees via `git ls-tree`, proves `queue/{S}.md` existed in `<mergeBase>..HEAD`, and requires `{S}-{F}-closure.md` (`isInBranch == true`) bound via `ValidateClosureBundleBytes`.
* **Risk 2 — Phase 3 Post-Promotion Copilot Code-Fix Deadlock**:
  * *Mitigation*: `in_branch` Phase 2 keeps the session lease `status: "active"` (`phase: "in_branch_closed"`) until `gh pr merge` succeeds, and `close-bundle --in-branch --reanchor-in-branch --allow-reanchor` atomically moves the prior `post_close` evidence to `.superseded-<oldRunID>.json` (`O_CREATE|O_EXCL`) and refreshes `{S}-{F}-closure.md` before final push/merge.
* **Risk 3 — Orphaned or Concurrent Session Lease Races**:
  * *Mitigation*: `.gsd/runtime/sessions/.admission.lease.lock` (`ops.AcquireOSLockFileInRoot`) serializes all cross-shipment lease checks and brief writes; `--confirm-owner-dead` is refused whenever same-host `IsProcessAlive` is true.
* **Risk 4 — Double-Counting Subagent Tokens or Leaking Secrets in Spill Logs**:
  * *Mitigation*: `U3.3a` deduplicates epochs by `EpochID` across JSONL+SQLite and applies `Waza` single-count precedence, while `U3.2b`/`U3.2c`/`U3.2e` scrub all inputs via `shipmentclose.Redact` before `outputshape.Shape`.

---

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — exports `ops.AcquireOSLockFileInRoot`, adds `gsd session`, `gsd workflow`, `gsd shipment close-bundle`, `gsd compact-context --check`, `gsd shape` (`gsd format shape`), `gsd tokenize`, `gsd tokenomics`, and single-branch `docs/closure/{S}-{F}-closure.md` admission.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — acquires rooted OS kernel locks under `.gsd/runtime/`, enforces branch-bound anti-spoofing in `topology.go`, gates mutating `CASCADE` behind `--allow-cascade --operator-reason`, and executes subprocesses exclusively via `ops.ExecFixedArgv`.
* **migration, backfill, destructive data/config action, or irreversible step**: **present** — `gsd shipment close-bundle` orchestrates journaled `P-015` `SAFE_CLOSE` (or approval-gated `CASCADE`) and `O_EXCL` `--reanchor-in-branch` under `AcquirePairLock` and `P-007` safeguards.
* **external integration, operator checkpoint, or external dependency**: **present** — codifies `gh pr create --draft` -> in-branch closure -> `gh pr ready` -> single `--merge` -> `gsd session release` across `11` workflow policy/agent/skill/prompt template+mirror pairs.
* **high runtime, rollout, or rollback risk**: **present** — modifies `internal/ops`, `internal/gates`, `internal/shipmentclose`, `internal/detectors/doc`, `internal/checkpoint`, `internal/testgraph`, `internal/cli`, and `11` self-installed `.github/` workflow mirrors.

Requires plan hardening: yes

## Plan Hardening (`P-006`)

### 1. Risk Triggers, Protected Invariants & Consulted Institutional Learnings

* **Hardening Required**: Yes — 5 of 5 hardening signals are present across runtime locking, topology/closure gates, mutating `shipmentclose` orchestration, CLI dispatch, and self-installed `.github/` workflow mirrors.
* **Reinforced Instructions & `10` Consulted `docs/compound/` Learnings**:
  * `.github/instructions/go.instructions.md`, `.github/instructions/strict-safety.instructions.md`, `.github/instructions/backlogit.instructions.md`, `.github/policies/workflow-policies.md` (`P-001`–`P-021`), plus all `10` `compound_refs` declared in frontmatter:
    1. `2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md`: lexical containment before `MkdirAll`/`Lstat`, un-dereferenced `.admission.lease.lock` via `ops.AcquireOSLockFileInRoot`, `os.SameFile` post-lock check.
    2. `2026-10-28-safe-operation-primitive-pitfalls.md`: component-wise path containment, `<= 0` option clamping, saturated `(16<<20)+1` `stdin` lookahead, `utf8.Valid` before JSON/YAML/TSV/TOON decode, `ops.ExecFixedArgv` allowlists.
    3. `2026-10-28-checkpoint-producer-guard-pitfalls.md`: `gsd session resume` trusts only `checkpoint.Scan`-validated V1 checkpoints with non-empty `resume_hint` and matching `shipment_id`.
    4. `2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md`: `.gsd` realpath trust-root identity check and case-exact component prefix verification on Windows.
    5. `2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md`: attached `PrewriteCommitGraph` (`git commit-graph write --reachable`) before `backlogit` close and zero `DETACHED_PROCESS` usage in `close-bundle` / `in_branch` mode.
    6. `2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md`: immutable `O_CREATE|O_EXCL` `.superseded-<run_id>.json` backup + pre-spawn validated `supersedes_run_id` chain (`52C8BF78`).
    7. `2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md`: textual UNC/device rejection before `EvalSymlinks`, regular-entry-only discovery in `ClassifyClosureCandidates`, and truthful negative-record gate timing.
    8. `2026-09-12-breaking-the-current-head-drift-review-loop.md`: freeze `last_code_affecting_head` in Phase 1 before authoring Phase 2 in-branch closure commits (and `--reanchor-in-branch` on Phase 3 code fixes).
    9. `115-S-109-F-checksum-and-branch-ownership-patterns.md`: compute `.gsd/harness-manifest.yaml` checksums from LF-normalized bytes, never raw Windows CRLF reads.
    10. `2026-08-15-never-serialize-raw-operator-content-into-json-reports.md`: scrub secrets via `shipmentclose.Redact` **before** `outputshape.Shape` and bound diagnostic strings via `telemetry.SanitizeText`.

### 2. Lightweight 3-Threat Model & Pre-Mortem Safeguards (`FM-W3-1`..`FM-W3-6`)

* **Threat 1 (Most Likely — Cleartext Secret Persistence in `.gsd/runtime/logs/*.log` & Receipts)**:
  * *Safeguard (`FM-W3-1`)*: Scrub all subprocess/pipe text through `shipmentclose.Redact` + `strings.ToValidUTF8` **prior** to calling `outputshape.Shape`, apply a post-`Shape` UTF-8 cap (`<= maxTokens * 4`) when `"Error"`-prefixed inputs trigger `Bypassed: true`, and test with synthetic `ghp_`/`sk-`/`Bearer` tokens.
* **Threat 2 (Highest Impact — Unallowlisted `--runner` Execution or Unapproved Mutating `CASCADE` Close)**:
  * *Safeguard (`FM-W3-2`)*: Enforce `ops.ExecFixedArgv` allowlists across `pre-pr`, `testgraph.RunSelectiveSinceContext`, `SAFE_CLOSE`, and `--reanchor-in-branch`, require verified `--session-id`/`GSD_SESSION_ID` pre-mutation, and gate mutating `CASCADE` behind explicit audited `--allow-cascade --operator-reason` (`P0-1`).
* **Threat 3 (Most Subtle — Unfetched/Stale Remote Ref + Historical Closure Spoofing in `topology.go`)**:
  * *Safeguard (`FM-W3-3`)*: Verify `refs/remotes/origin/<defBranch>^{commit}` and `merge-base`, verify `archive/{S}.md` absence via `git ls-tree` on resolved commits, verify `<mergeBase>..HEAD` `queue/{S}.md` history, and accept only `isInBranch == true` `{S}-{F}-closure.md` bound via `ValidateClosureBundleBytes` (`FM-W3-4`..`FM-W3-6` preserve pre-spawn `supersedes_run_id`, `--json`/`raw` contracts, `<= 320t` brief immutability on `Resume`, and LF manifest checksums).

### 3. Strict-Safety `ProposedAction` / `ActionRisk` / `ActionResult` Ledger (`Section 4.3`)

| ID | `summary` | `targets` | `change_kind` | `ActionRisk` | `approval_required` | `rollback` | `ActionResult` |
|---|---|---|---|---|---|---|---|
| `PA-W3-1` | Export `ops.AcquireOSLockFileInRoot` + telemetry session producer fields and implement workspace-locked session leases, `<= 320t` `attempt == 1` brief, and `PhaseCapabilityCache` projection | `internal/ops/{reviewops.go,reviewlock_root_test.go}`, `internal/telemetry/epoch.go`, `internal/session/{lease.go,brief.go,lease_test.go}`, `internal/cli/session_tokenomics_cmd.go` | `runtime-lock-and-cli-addition` | `moderate` | `no (reversible additive runtime package; emergency toggle workflow.enforce_session_per_shipment: false)` | Set `workflow.enforce_session_per_shipment: false` in `.gsd/config.yaml` or two-parent `--merge` revert (`P-009`) | `planned` |
| `PA-W3-2` | Extend `closure_contract.go`, `topology.go`, `doc01.go`, and `checkpoint/finalize.go` with `ValidateClosureBundleBytes` and committed branch-bound `combined` closure proof | `internal/gates/{closure_contract.go,topology.go,gates_test.go}`, `internal/detectors/doc/{doc01.go,doc01_test.go}`, `internal/checkpoint/finalize.go` | `gate-contract-extension` | `high` | `yes (satisfied by DARK_MODE_ACTIVE Wave 3 scope + merge_approval_pre_authorized: true and P-014/P-018 PR merge gates)` | Switch `workflow.pr_mode: "split"` or revert via two-parent `--merge` revert commit | `planned` |
| `PA-W3-3` | Preserve `supersedes_run_id` across `workflow.go` + `supervisor.go` (`52C8BF78`), pre-write `git commit-graph`, and add journaled `P-015` `SAFE_CLOSE` + `--allow-cascade`-gated `close-bundle` + `--reanchor-in-branch` | `internal/shipmentclose/{workflow.go,supervisor.go,cascade_close_hardening_test.go,close_bundle.go,close_bundle_test.go}`, `internal/cli/workflow_cmd.go` | `closure-engine-orchestration` | `high` | `yes (plan/merge authorized via DARK_MODE_ACTIVE; runtime mutating CASCADE additionally requires per-closure --allow-cascade --operator-reason)` | Fall back to `SAFE_CLOSE` (default without `--allow-cascade`) or two-parent `--merge` revert | `planned` |
| `PA-W3-4` | Expose `gsd shape`, `gsd tokenize`, `gsd workflow` composites (`ops.ExecFixedArgv` + pre-`Shape` `Redact`), `gsd tokenomics` ledger, and `P50`/`P90`/`P99` `test-durations.tsv` -> `testgraph` | `internal/tokenomics/{ledger.go,ledger_test.go}`, `internal/testgraph/testgraph.go`, `internal/cli/{format_output.go,cli.go,workflow_cmd.go,session_tokenomics_cmd.go}` | `cli-and-telemetry-addition` | `moderate` | `no (additive projections; --json and raw pipe contracts preserved byte-identical)` | Remove `.gsd/runtime/test-durations.tsv` or two-parent `--merge` revert | `planned` |
| `PA-W3-5` | Align `11` workflow policy/agent/skill/prompt template+mirror pairs (`23` non-Go files) + `.gsd/harness-manifest.yaml` + `verifyworkspace` contract tests (`U3.4a`, `U3.4b`) | `templates/{policies,agents,skills,prompts}/**`, `.github/{policies,agents,skills,prompts}/**`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/workflow_refactor_contract_test.go` | `template-mirror-and-manifest-sync` | `high` | `yes (satisfied by operator steering + DARK_MODE_ACTIVE merge_approval_pre_authorized: true + verify-workspace & P-018 gates)` | Two-parent `--merge` revert of Wave 3 PR (`P-009`) | `planned` |

### 4. Review-Gate Capability Risks & Marker Contract (`P-012`)

* **Expected Plan-Review Dispatch Mode**: `TOOL_OK: reviewer-subagent-dispatch` -> `dispatch_mode: multi-agent` across all `7` triggered personas (`Constitution Reviewer`, `Python Reviewer` Go 1.24 rubric, `Scope Boundary Auditor`, `Learnings Researcher`, `Architecture Strategist` on `anchor_review: gpt-6.2-sol`, `Agent-Native Parity Reviewer`, and `Security Lens Reviewer`).
* **Degraded Fallback Rule**: If subagent or cross-model routing degrades at review time, record explicit `TOOL_DEGRADED` and literal `dispatch_mode: same-model-declared-degradation` or `dispatch_mode: single-agent-declared-degradation` alongside `decision: PASS` or `decision: FAIL` via `gsd op review record-result --in-place`. Silent fallback is forbidden (`P-012`).
* **Unresolved Operator Blockers**: None (`0` blockers; all Pass 1 `P0`/`P1`/`P2` items are incorporated in `revision: 2`).

---

## Runtime Verification and Closure

| Unit(s) | Runtime Surfaces Changed | Required Runtime Verification Before Closure | Operational Closure Expectations (`docs/closure/`) |
|---|---|---|---|
| `U3.1a`, `U3.1b`, `U3.3b` | `gsd session {acquire,resume,verify,status,record-usage,release,brief,capability-health}` | Exercise concurrent `acquire` (`<= 320t` brief verified by `gsd tokenize --budget 320`), `SESSION_ALREADY_ACTIVE`, `MULTI_SHIPMENT_SESSION_REUSE`, live-PID `--confirm-owner-dead` refusal, `record-usage` -> guarded checkpoint `resume` (`attempt: 2`, brief untouched) -> `release`, and `PhaseCapabilityCache` `capability-health` in an isolated temp workspace | Healthy signal: `1` active session lease per shipment, `0` child daemon re-probes when `DEGRADED`; Rollback trigger: false `SESSION_ALREADY_ACTIVE` on dead PID or brief `> 320t`; Owner: Ship / operator; Validation window: Wave 3 closure + Wave 4 dogfood run |
| `U3.2a`, `U3.2b`, `U3.2c`, `U3.2d`, `U3.2e`, `U3.2f` | `gsd workflow {task-finish,rubber-duck-receipt,pre-pr}`, `gsd shipment close-bundle`, `gsd compact-context --check`, `gsd gate closure-evidence`, `gsd shape`, `gsd tokenize` | Pipe synthetic `"Error..."` + secret-bearing test output through `gsd shape --kind go-test --stats --format toon` (proving `<= 2,400t` + `[REDACTED]` spill); run `task-finish` -> `rubber-duck-receipt` -> `pre-pr` -> `close-bundle --in-branch` (`SAFE_CLOSE` default + `--allow-cascade` audit + `--reanchor-in-branch`) + `compact-context --check` (`< 1s`) in a temp git+backlogit repo; verify `supersedes_run_id` preserved in `close-evidence.json` | Healthy signal: `close-bundle` `< 15s`, `0` Windows Git lineage timeouts, `0` secret leaks in `.gsd/runtime/logs/`, `<= 120t` `.toon` task digests; Rollback trigger: `P-007` archive deletion, missing `supersedes_run_id`, or `--json` wire drift |
| `U3.3a`, `U3.3b` | `gsd tokenomics`, `gsd test-graph` duration-TSV reader | Run `gsd tokenomics --export-durations-tsv --format toon` and `gsd tokenomics --format table`, then run `gsd test-graph select --format toon` and confirm `estimated_duration_sum_p90_ms` populates from `.gsd/runtime/test-durations.tsv` with `0` LLM calls | Healthy signal: `Waza` single-count session billing + `EpochID` cross-sink dedup (`0` inflation), concrete `shaper_tokens_saved` & `toon_tokens_saved` reported |
| `U3.4a`, `U3.4b` | Installed `.github/{policies,agents,skills,prompts}/**` & `.gsd/harness-manifest.yaml` | Run `gsd verify-workspace --workspace . --gsd-home . --json` (`exit_code: 0`, `0` checksum or unresolved-variable findings) and dogfood `74AF1E14` single-branch closure (`docs/closure/{shipment_id}-{feature_id}-closure.md` -> `gh pr ready` -> single `--merge` -> `gsd session release`) at Wave 3 closure! | Retires manifest-bound stash `74AF1E14` and `52C8BF78` cleanly while preserving `947C9FD0` and `E547CB70` active for Wave 4 |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-25-wave3-session-lease-and-workflow-composites-plan-review.md`.
