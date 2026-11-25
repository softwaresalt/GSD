---
title: "Wave 3 Implementation Plan: One-Session-Per-Shipment Lease, Coarse Workflow Composites, Single-Branch Draft-PR Closure (74AF1E14), Cascade Supersession Lineage (52C8BF78), Tokenomics & End-to-End Shaper/TOON Adoption"
description: "Hardened Wave 3 implementation plan delivering internal/session exclusive leases and <=320t briefs, single-branch Draft-PR -> In-Branch Closure -> gh pr ready architecture (74AF1E14), cascade supersedes_run_id lineage preservation (52C8BF78), coarse gsd workflow CLI composites, first-class gsd shape and gsd tokenize CLIs, zero-LLM gsd tokenomics with Waza P50/P90/P99 test-duration TSVs, and homogeneous workflow template/mirror alignment."
doc_type: "plan"
source: "docs/plans/2026-11-25-wave3-session-lease-and-workflow-composites-plan.md"
date: "2026-11-25"
plan_id: "wave3-session-lease-and-workflow-composites"
revision: 1
status: "draft"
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
---

# Wave 3 Implementation Plan: One-Session-Per-Shipment Lease, Coarse Workflow Composites, Single-Branch Draft-PR Closure (`74AF1E14`), Cascade Supersession Lineage (`52C8BF78`), Tokenomics & End-to-End Shaper/TOON Adoption

## Problem Frame

Waves 1 and 2 of the 4-wave GSD Stage & Ship refactor have merged to `main` (`ba78d99` via PR `#119`, `a750d5d` via PR `#120`, and `ece3f24` via closure PR `#121`), establishing artifact-aware `gsd test-graph`, two-speed reviews (`rubber-duck` per task + cycle-end `Adversarial Review`), Schema `1.5.0` (`workflow.pr_mode: "combined"`), semantic-only branch naming (`V13`), native Go `internal/toon` (`SPEC v4.4`), `--format toon` read projections, and `internal/outputshape` (`ShapePure`, `Shape`, `FoldSearch`, `EstimateTokens`).

Four interlocking control-plane and token-economics gaps remain to be resolved in **Wave 3** (grounded in `docs/decisions/2026-11-25-wave3-closure-architecture-and-supersession-deliberation.md`, `docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md` `§3.4`–`§3.7`, and the `10` institutional learnings listed in `compound_refs`):

1. **No Machine-Enforced One-Session-Per-Shipment Lease or Prefix-Stable Brief (`R-SESSION-ISOLATION` / `AC7`, `AC9`, `R6.1`)**: Multi-shipment dark-mode runs lack a runtime lock preventing session reuse across shipments (`MULTI_SHIPMENT_SESSION_REUSE`) or split-brain concurrent Ship sessions (`SESSION_ALREADY_ACTIVE`), lack a `<= 320`-token `attempt == 1` `.gsd/runtime/shipment-brief.md` skipped on `Resume`, and lack a shared `.gsd/runtime/capability-health.json` TTL cache to stop subagents from re-probing degraded daemons.
2. **Multi-Turn Per-Task/Pre-PR Gate Orchestration & Two-PR Closure Overhead (`74AF1E14`, `52C8BF78`, `R5.2`, `R6.2`)**:
   * Agents still invoke `6–30` sequential CLI gates per task and closure instead of coarse zero-LLM composites (`gsd workflow task-finish`, `gsd workflow pre-pr`, `gsd shipment close-bundle`, `gsd compact-context --check`).
   * In `workflow.pr_mode: "combined"`, opening a separate `post-merge/{capability_slug}` second PR (`#121`) adds hours of extra ceremony, `internal/gates/topology.go` and `closure_contract.go` reject pre-promotion single-branch closure (`docs/closure/{shipment_id}-{feature_id}-closure.md`), Windows `DETACHED_PROCESS` supervision stalls Git ancestry checks (`exit 6`), and `internal/shipmentclose/workflow.go` drops `supersedes_run_id` when finalizing a mutating `cascade-close` after `--replace-pre-close` (`52C8BF78`).
3. **Unwired Wave 2 Tokenizer/Shaper (`internal/outputshape`) & Incomplete TOON Adoption**: `internal/outputshape` currently has zero callers outside `internal/outputshape/` — it is not exposed on the `gsd` CLI (`gsd shape`, `gsd tokenize`) or wired into `workflow` receipts, `session` brief validation, `test-graph` output, `tokenomics` savings accounting, or `.github/` workflow agent/skill templates alongside `--format toon` / `gsd format toon`.
4. **Missing Zero-LLM `gsd tokenomics` Ledger & `Waza` Package Duration TSVs (`AC9`)**: GSD lacks a deterministic `0`-LLM-call ledger aggregating session + telemetry + shaper/TOON token savings under `Waza`'s single-count session billing rule and exporting `P50`/`P90`/`P99` per-package test-duration TSVs consumed by `gsd test-graph`.

### Explicit Wave 3 Scope Boundary & Stash Disposition

* **In Scope (Wave 3 — `9` Width-Isolated Tasks across Units `U3.1`, `U3.2a`, `U3.2b`, `U3.2c`, `U3.2d`, `U3.3a`, `U3.3b`, `U3.4a`, and `U3.4b`)**:
  * `U3.1`: `internal/session` exclusive lease (with `AttemptRecord.Usage` per-attempt accounting and `phase: "in_branch_closed"` active-branch continuity through Phase 3), `Waza` `attempt++` checkpoint-attested `Resume`, `<= 320t` `attempt == 1` `shipment-brief.md` (`outputshape.EstimateTokens`), and `.gsd/runtime/capability-health.json` TTL cache (`R6.1`).
  * `U3.2a`: `internal/gates` single-branch closure contract (`{shipment_id}-{feature_id}-closure.md`, `closure_mode: "in_branch"`, 40-hex `last_code_affecting_head`, suffix-safe ordering checking `-post-merge-closure.md` before `-closure.md`, `ScanOpenClosureConditions` parity) and anti-spoofing `topology.go` `combined`-mode support for in-branch archived shipments (`archive/{shipment_id}.md` absent on `origin/<default>` + recognized closure artifact, honoring `--pr-mode` overrides).
  * `U3.2b`: `internal/shipmentclose` fail-closed `52C8BF78` `supersedes_run_id` preservation across all state transitions, attached `PrewriteCommitGraph` (`git commit-graph write --reachable`), dual-mode (`--in-branch --anchor-sha`, `--reanchor-in-branch` for post-promotion `P-021 C1` code fixes, and `--merge-sha`) `RunCloseBundle` (`< 15s`, pure `P-015` single-artifact `SAFE_CLOSE` finalizing `post_close` evidence and honest `merge_commit_sha: null` in `in_branch` mode), and `CheckCompactContextThresholds` (`R6.2`).
  * `U3.2d`: `internal/detectors/doc` (`DOC-01`) + `internal/checkpoint/finalize.go` extension for `{shipment_id}-{feature_id}-closure.md` (`in_branch` `last_code_affecting_head` validation and post-merge `VerifyCheckpointTerminalCondition` auto-finalization).
  * `U3.3a`: `internal/tokenomics` zero-LLM ledger (`Waza` single-count session billing over `AttemptRecord.Usage` + top-level `Usage`, `shaper_tokens_saved`, `toon_tokens_saved`) + `P50`/`P90`/`P99` `.gsd/runtime/test-durations.tsv` exporter + `internal/testgraph` duration-hint reader and `(cached)`-safe `ok`/`FAIL` per-package timing capture.
  * `U3.2c`: `internal/cli` first-class `gsd shape` (`gsd format shape`, CLI-validated `--max-tokens 1..2400`, default `raw` preserved) + `gsd tokenize` CLIs, `gsd workflow {task-finish,pre-pr,rubber-duck-receipt}` (deterministic `<= 120t` `.toon` task digests), `gsd shipment close-bundle`, `gsd compact-context --check`, and `gsd gate closure-evidence` single-branch/TOON support.
  * `U3.3b`: `internal/cli` `gsd session {acquire,resume,verify,status,release,brief,capability-health}` (preserving `raw` Markdown default on `brief`) and `gsd tokenomics` (`--format toon`, `table`, or `json`).
  * `U3.4a`: Pure homogeneous workflow policy/agent/skill template + `.github/` mirror + `.gsd/harness-manifest.yaml` batch (`19` files `<= 25`, `0` `.go` files, `3` subsystems, `batch_homogeneity: mechanical`, `complexity: low`, `harness-surface:none`) updating `workflow-policies.md` (`P-015`, `P-020`, `P-021 C5`), `_orchestrator`, `_stage`, `_ship`, `build-feature`, `pr-lifecycle`, `operational-closure`, `shipment-reconcile`, and `gsd-dark-mode` for `74AF1E14` Phase 1 -> Phase 2 -> Phase 3 (`1 Shipment == 1 Branch == 1 PR == 1 Merge`) and `--format toon` + `gsd shape` / `gsd workflow` adoption.
  * `U3.4b`: Isolated Go contract-test unit (`internal/verifyworkspace/workflow_refactor_contract_test.go`, `1` file, `size: S`, `complexity: low`, `harness-surface:none`) verifying single-branch Draft-PR closure, policy parity, and Shaper/TOON template contracts.
* **Strictly Out of Scope (Reserved for Wave 4 & Foreign File Exclusion)**:
  * Wave 4 surfaces: `STE-Pro-Max` 35–50% prose compression across `.github/{agents,instructions,skills}`, `--lean` agent frontmatter `tools:` pruning, scoped `applyTo` glob narrowing on reference instructions, native Go `SkillC` pre-completion evidence gate, and `.bin/testdrive(.exe)` capability-pack registration.
  * **Foreign Dirty Path Protection (`P-011`)**: `.mcp.json` is a Part B operator-edited foreign dirty file (`GSD_MCP_DEFAULT_FORMAT=toon`). Zero Wave 3 units touch `.mcp.json` or add `MCP: true` operations to `internal/ops.DefaultRegistry()` (`gsd op allowlist` == `.mcp.json` parity preserved untouched).
  * **Stash Provenance (`Step 5.6` / `P-021 C5`)**: `74AF1E14` and `52C8BF78` are 100% delivered by Wave 3 and linked for retirement at Wave 3 closure (`242-F` `custom_fields.source_stash_id: "74AF1E14"` plus closure retirement of `52C8BF78`), whereas `947C9FD0` and `E547CB70` span through Wave 4 and MUST remain active in `.backlogit/stash.jsonl` until Wave 4 closure.

---

## Requirements Trace

| Requirement / Check | Authoritative Source | Wave 3 Units | Failure-First Verification (`saw_red` -> `green_after_red`) |
|---|---|---|---|
| `R-SESSION-ISOLATION` / `AC7` & `R6.1` (Exclusive session lease, `Waza` `attempt++` resume, `<= 320t` `attempt == 1` brief, `capability-health.json` TTL cache) | Product Spec `§1.4 AC7`, `§3.4.4`, `§3.6`, `D7`; `947C9FD0` `R6.1` | `U3.1`, `U3.3b` | `saw_red`: `internal/session` stubs fail `lease_test.go` and `gsd session` subcommands fail `TestOneSessionPerShipmentLease`. `green_after_red`: `go test -count=1 ./internal/session/... ./internal/cli/... -run TestOneSessionPerShipmentLease` proves exclusive `.gsd/runtime/sessions/{shipment_id}.json` acquisition, `SESSION_ALREADY_ACTIVE`, `MULTI_SHIPMENT_SESSION_REUSE`, `OTHER_SHIPMENT_SESSION_ACTIVE`, guarded checkpoint `Resume` (`attempt: 2`, brief skipped), `outputshape.EstimateTokens(brief) <= 320`, and TTL-bounded `capability-health.json` reuse. |
| `74AF1E14` & `R5.2` / `R6.2` (Single-Branch Draft-PR -> In-Branch Closure -> `gh pr ready`, `close-bundle`, commit-graph pre-write, `compact-context --check`, `DOC-01` & checkpoint finalizer) | Deliberation (`74AF1E14` Option C); `947C9FD0` `R5.2`, `R6.2`; `docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md` | `U3.2a`, `U3.2b`, `U3.2c`, `U3.2d`, `U3.4a`, `U3.4b` | `saw_red`: `closure_contract.go`, `doc01.go`, and `checkpoint/finalize.go` reject `{S}-{F}-closure.md` without `merge_commit_sha`, `topology.go` blocks `combined` `lifecycle` after in-branch archival, and `close-bundle` / `compact-context --check` do not exist. `green_after_red`: targeted `go test -count=1` runs over `./internal/gates/...`, `./internal/detectors/doc/...`, `./internal/checkpoint/...`, `./internal/shipmentclose/...`, `./internal/cli/...`, and `./internal/verifyworkspace/...` pass with `0` regressions on `*-post-merge-closure.md`. |
| `52C8BF78` (Preserve `supersedes_run_id` across `--replace-pre-close` -> mutating `cascade-close` / detached / `recover` / `safe_close`) | Deliberation (`52C8BF78`); `docs/compound/2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md` | `U3.2b` | `saw_red`: `TestReplacePreClosePreservesSupersedesRunIDAcrossCascadeFinalize` fails because `invokingRecord` and `postCloseRecord` omit `supersedes_run_id`. `green_after_red`: `go test -count=1 ./internal/shipmentclose/... -run TestReplacePreClosePreservesSupersedesRunID` proves 32-hex `supersedes_run_id` survives re-replace, `safe_close` downgrade, attached `cascade-close`, detached supervisor, `RecoverCascadeClose`, and fails closed (`ExitLocked`) on malformed non-32-hex values. |
| `R-WORKFLOW-COMPOSITES` & End-to-End Shaper/TOON Adoption (`gsd shape`, `gsd tokenize`, `gsd workflow task-finish` / `pre-pr`, `.toon` task digests, template wiring) | Product Spec `§1.4 AC8`, `§3.4.3`, `§3.5`, `D8`, `D9`; Operator Steering | `U3.1`, `U3.2b`, `U3.2c`, `U3.3a`, `U3.3b`, `U3.4a`, `U3.4b` | `saw_red`: `gsd shape`, `gsd tokenize`, and `gsd workflow` return exit `2` (unknown command). `green_after_red`: `go test -count=1 ./internal/cli/...` (`TestWorkflowComposite`, `TestShapeAndTokenizeCLI`) proves `task-finish` runs `leaf-diff` -> `line-endings` -> shaped `test-graph run` (`<= 2,400t`) -> `.gsd/runtime/task-digests/{task_id}.toon` (`<= 120t` hard-capped) -> receipt, `pre-pr` enforces `rubber-duck` receipts + `1x` full suite, and `gsd shape`/`gsd tokenize` enforce containment and token caps. |
| `R-TOKENMASTERX` / `AC9` (`gsd tokenomics` zero-LLM single-count ledger + `Waza` `P50`/`P90`/`P99` package duration TSV -> `test-graph`) | Product Spec `§1.4 AC9`, `§3.4.5`, `D5`, `D10` (`references/waza`) | `U3.3a`, `U3.3b` | `saw_red`: `internal/tokenomics` and `gsd tokenomics` fail `TestTokenomicsReportAndShipmentBrief` and `TestDurationTSVExportFeedsTestGraph`. `green_after_red`: `go test -count=1 ./internal/tokenomics/... ./internal/testgraph/... ./internal/cli/...` (`TestTokenomics`, `TestDurationTSV`) proves single-count session billing (`0` double-counted subagent epochs), concrete `shaper_tokens_saved` + `toon_tokens_saved`, and `.gsd/runtime/test-durations.tsv` consumption in `testgraph`. |

---

## Implementation Units

### Unit `U3.1`: Implement `internal/session` Exclusive Lease, `Waza` Attempt Lineage, `<= 320t` Brief & Capability-Health Cache

* **Execution Posture**: `test-first` (`AC7`, `AC9`, `P-004`: author compilable stubs in `lease.go` and `brief.go` alongside failing `<task-id>:<TestName>` tests in `lease_test.go` before green implementation).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/session/lease.go`
  * `internal/session/brief.go`
  * `internal/session/lease_test.go`
* **Changes**:
  1. **Workspace Containment & OS-Released Lease Locking (`internal/session/lease.go`)**:
     * Validate `workspaceRoot` before `filepath.EvalSymlinks` (rejecting UNC `\\`/`//`, Windows device prefixes, drive-relative paths, and symlink/reparse roots via `backlogroot.IsSymlinkOrReparsePoint`, then verifying `<workspace>/.gsd` resolves inside `<workspace>` and is not a link). Open/create `.gsd/runtime/sessions` (`0o700`) and `.gsd/runtime` via Go 1.24 `os.OpenRoot` / `ops.AtomicWriteFile`, and coordinate mutations per shipment with an un-dereferenced OS-released lock leaf `.gsd/runtime/sessions/.{shipment_id}.lease.lock` (`docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md`).
     * Validate identifiers strictly before any filesystem call: `shipmentID` via `gates.ValidateClosureID(shipmentID, "shipment_id")`, `sessionID` matching `^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$` (no `/`, `\`, `..`, or control characters), and `role` in `{"ship", "stage"}`.
     * Persist `.gsd/runtime/sessions/{shipment_id}.json` (`SchemaVersion = "1.0.0"`): `shipment_id`, `session_id`, `role`, `pid`, `host`, `pr_mode` (`"combined"` or `"split"`), `attempt` (`>= 1`), `status` (`"active"` or `"closed"`), `phase` (`"executing"` or `"in_branch_closed"`), `started_at_utc`, `updated_at_utc`, `in_branch_closed_at_utc`, `closed_at_utc`, `base_sha`, `anchor_sha`, `brief_emitted`, `brief_tokens`, `history` (`[]AttemptRecord` preserving `attempt`, `session_id`, `pid`, `host`, `started_at_utc`, `ended_at_utc`, `checkpoint_ref`, and per-attempt `Usage *SessionUsage` so crashed/superseded attempt tokens are never lost or double-billed!), and current-attempt `usage` (`SessionUsage{InputTokens, CacheReadTokens, OutputTokens, Turns, AICCost, EvidenceClass}`).
     * Reuse `shipmentclose.CheckRecordedProcessLiveness` / `shipmentclose.IsProcessAlive` (one-way import `internal/session -> internal/shipmentclose`; zero circular imports and zero duplicated platform syscall code).
     * Honor `.gsd/config.yaml` `workflow.enforce_session_per_shipment` (compiled default `true` when absent; fail closed on malformed non-bool config):
       * `Acquire`: scans all regular `*.json` lease records in `.gsd/runtime/sessions/` (`utf8.Valid` + `<= 1 MiB` bounded reads):
         1. Rejects `session_id` with `MULTI_SHIPMENT_SESSION_REUSE` if it matches any other shipment's current `session_id` or `history[].session_id`.
         2. Rejects with `OTHER_SHIPMENT_SESSION_ACTIVE` (`P-001`) if any other shipment has `status == "active"` with a live or cross-host unverified owner PID.
         3. On `{shipment_id}.json`: idempotent success if `status == "active"` with matching `(session_id, pid, host)`; `SESSION_ALREADY_ACTIVE` if `status == "active"` with a live/unverified PID on a different `session_id` or `pid`; `SESSION_RECOVERY_REQUIRED` if `status == "active"` with a provably dead PID (forcing `Resume` so `attempt++` is never bypassed); `SESSION_ALREADY_CLOSED` if `status == "closed"`.
       * `Resume`: requires a valid `checkpointFilename` verified via `checkpoint.Scan` + `ops.ReadContainedReviewFile` (`schema_version == 1`, `agent == role`, `context.shipment_id == shipmentID`), verifies the prior owner PID is provably dead (or explicit `ConfirmOwnerDead: true` on same-host wrapper exit when no active cascade pair lock is held), rejects reused `newSessionID` (`MULTI_SHIPMENT_SESSION_REUSE` / `SESSION_ID_UNCHANGED`), archives the prior attempt (including its `SessionUsage`) into `history`, resets top-level `usage` for the new attempt, increments `attempt++`, sets `brief_emitted: false` for the resumed attempt, and sets `BriefSkippedOnResume: true` without touching `.gsd/runtime/shipment-brief.md` (`FM-4`).
       * `Verify` / `Status` / `MarkInBranchClosed` / `Release` / `ListSessions`: `Verify` fails closed with `SESSION_MISMATCH` or `MULTI_SHIPMENT_SESSION_REUSE` (while admitting `status == "active"` across both `phase == "executing"` and `phase == "in_branch_closed"`, so Phase 3 post-`gh pr ready` Copilot remediation commits on the same leased Ship session never hit `SESSION_ALREADY_CLOSED`!); in `in_branch` Phase 2 `RunCloseBundle`, `MarkInBranchClosed` records `anchor_sha` + `in_branch_closed_at_utc` while keeping `status == "active"` until Phase 3 readiness/merge invokes final `Release` (`status = "closed"`), whereas `post_merge` `RunCloseBundle` calls final `Release` directly.
  2. **Deterministic `<= 320`-Token Brief & Capability-Health TTL Cache (`internal/session/brief.go`)**:
     * `EmitShipmentBrief`: called **only** when `attempt == 1` (`Acquire` first creation; never on `Resume`). Builds `.gsd/runtime/shipment-brief.md` with **zero volatile timestamps, PIDs, or random IDs** (`FM-4` prompt-cache prefix stability): renders `shipment_id`, `pr_mode`, `implementation_branch`, topological task waves from `<backlogRoot>/queue/`, compact file-budget directory roots, `testgraph` impacted package count/list (when `.gsd/test-graphs/{shipment_id}.json` exists), and the `CAPABILITY_HEALTH:` line. Enforces `outputshape.EstimateTokens(brief) <= MaxBriefTokens` (`320` tokens = `1,280` bytes ceiling, folding long task/package lists deterministically and verifying post-render `EstimateTokens(brief) <= 320`).
     * `WriteCapabilityHealth` / `ReadCapabilityHealth`: persists `.gsd/runtime/capability-health.json` (`SchemaVersion = "1.0.0"`, default TTL `15 * time.Minute`, clamped to `[1s, 24h]`) recording per-pack `{pack, status: "READY"|"DEGRADED"|"UNAVAILABLE", checked_at_utc, expires_at_utc, reason}` and emitting `FormatCapabilityHealthHeader` (`CAPABILITY_HEALTH: engram=READY kbdb=READY`) so subagents/skills seeing unexpired `DEGRADED`/`UNAVAILABLE` skip live daemon probes in `0ms` (`947C9FD0` `R6.1`).
* **Verification**:
  * `go test -count=1 ./internal/session/...`: covers `Acquire` (`attempt == 1` + `<= 320t` brief), idempotent re-acquire, `SESSION_ALREADY_ACTIVE` (live current-process PID), `SESSION_RECOVERY_REQUIRED` (dead PID without checkpoint), `MULTI_SHIPMENT_SESSION_REUSE`, `OTHER_SHIPMENT_SESSION_ACTIVE`, guarded checkpoint `Resume` (`attempt: 2`, brief byte-untouched), `Verify`, `Release`, `CapabilityHealth` TTL expiry/hit, and symlink/reparse/traversal rejection.

---

### Unit `U3.2a`: Extend `internal/gates` for Single-Branch Pre-Promotion Closure (`74AF1E14`) & In-Branch Archived Topology

* **Execution Posture**: `test-first` (`74AF1E14` / `P-004`: add failing `<task-id>:<TestName>` unit tests in `internal/gates/gates_test.go` before extending `closure_contract.go` and `topology.go`).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/gates/closure_contract.go`
  * `internal/gates/topology.go`
  * `internal/gates/gates_test.go`
* **Changes**:
  1. **Single-Branch In-Branch Closure Naming & Evidence Contract (`internal/gates/closure_contract.go`)**:
     * Add `CanonicalInBranchClosureFilenameTemplate = "{shipment_id}-{feature_id}-closure.md"`, `CanonicalInBranchClosurePatternDoc = "{{DOCS_CLOSURE}}/{shipment_id}-{feature_id}-closure.md"`, and `inBranchClosureFileRe = regexp.MustCompile(\x60\A(?P<shipment_id>[A-Za-z0-9]+-S)-(?P<feature_id>[A-Za-z0-9]+-F)-closure\.md\z\x60)` alongside existing `canonicalClosureFileRe` (`-post-merge-closure.md`), keeping all existing exported constants intact so zero callers break.
     * Add `BuildInBranchClosurePath(closureDir, shipmentID, featureID, workspaceRoot string) (string, error)` using the exact `ValidateClosureID` + pre-resolve textual/component containment discipline of `BuildClosurePath` (`docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md`).
     * Update `ClassifyClosureCandidates` to skip symlinks/reparse points (`e.Type().IsRegular()` check per `175-S` Lesson 2) and classify both `canonicalClosureFileRe` (`-post-merge-closure.md`, tested FIRST because `-post-merge-closure.md` ends with `-closure.md`) and `inBranchClosureFileRe` (`-closure.md`) into `CanonicalMatches`; expose `MatchCanonicalClosureFilename(name string) (shipmentID, featureID string, isInBranch, ok bool)` for shared use across `gates`, `cli`, `DOC-01`, and `checkpoint`.
     * Add `ValidateClosureArtifactBinding(frontmatter map[string]any, isInBranchFilename bool, workspaceRoot, encodedShipment, encodedFeature string) (failedCheck string, message string, ok bool)`:
       * Calls `ClosureArtifactComplete(frontmatter)` first (`compaction_status` in `{"done", "degraded"}` and valid `closure_status` + `conditions`).
       * Validates `close_path` in `{"cascade", "safe_close"}` and `close_evidence == fmt.Sprintf("docs/closure/evidence/%s-%s-close-evidence.json", encodedShipment, encodedFeature)` when `close_path` or `close_evidence` is present (and required on all new `-closure.md` artifacts; backward-compatible on pre-`192-F` historical `-post-merge-closure.md` files that predate `close_path`).
       * When `isInBranchFilename` is `true` (or `closure_mode == "in_branch"`): requires `last_code_affecting_head` to be a valid 40-char lowercase hex SHA (`gitSHA40Re`), forbids fabricating `merge_commit_sha` pre-merge (must be absent or `nil`), and requires `close_evidence` on disk as a regular file whose `shipment_id`, `feature_id`, `selected_close_path == close_path`, `closure_mode == "in_branch"`, `last_code_affecting_head == frontmatter["last_code_affecting_head"]`, and `phase == "post_close"` with `postcondition_verdict == "pass"` all match!
       * When `isInBranchFilename` is `false` (`-post-merge-closure.md` with `closure_mode` empty or `"post_merge"`): preserves 100% existing behavior, verifying `merge_commit_sha` (when present) matches `close_evidence`'s `merge_commit_sha`.
  2. **`combined`-Mode Anti-Spoofing In-Branch Archived Shipment Topology Support (`internal/gates/topology.go`)**:
     * In `EvaluatePRModeStagingAdmission` (`mode == "combined"`): when `phase == "lifecycle"` and `HEAD:<relBacklog>/queue/{shipment_id}.md` is absent because `74AF1E14` Phase 2 archived `{shipment_id}.md` in-branch onto `feat/{capability_slug}`, admit `archive/{shipment_id}.md` **ONLY** when: (a) `<backlogDir>/archive/{shipment_id}.md` exists as a regular file with `status == "shipped" || (status == "archived" && archived_status == "shipped")`, (b) `origin/<defBranch>:<relBacklog>/archive/{shipment_id}.md` (or `<defBranch>:<relBacklog>/archive/{shipment_id}.md` when `origin` is absent) does **NOT** exist (proving archival happened on THIS branch and preventing historical-shipment spoofing!), and (c) either `HEAD:<relBacklog>/archive/{shipment_id}.md` is committed accompanied by a recognized `{shipment_id}-*-closure.md` candidate in `<closureDir>` OR `<relBacklog>/queue/{shipment_id}.md` is present in `HEAD~1`/branch history during the active Phase 2 close commit; record `Details["in_branch_archived"] = true`. `phase == "pre_claim"` continues to require clean committed `HEAD:<relBacklog>/queue/{shipment_id}.md` strictly!
     * Add `EvaluateActiveShipmentInvariantWithPRMode(workspace, shipmentID, phase, prModeOverride string)` (keeping `EvaluateActiveShipmentInvariant` delegating with `""` for backward compatibility, and wiring `prModeOverride` in `cli.go`) so `--pr-mode split|combined` CLI overrides are honored: when `phase == "lifecycle"` and `mode == "combined"` and `len(active) == 0` and `targetCount == 0` in `queue/`, admit `shipmentID` in `archive/` (`archived_status: "shipped"`) subject to the exact same `origin/<defBranch>` non-existence anti-spoofing check!
     * Update `ScanOpenClosureConditions` (`internal/gates/topology.go:1671`) to extract fallback shipment IDs via `MatchCanonicalClosureFilename` so open closure conditions in `{S}-{F}-closure.md` are enforced identically to `-post-merge-closure.md`.
* **Verification**:
  * `go test -count=1 ./internal/gates/...`: verifies `{S}-{F}-closure.md` pre-promotion validation (`last_code_affecting_head` + `close_evidence` binding, symlink rejection, malformed SHA rejection), 100% compatibility across existing `-post-merge-closure.md` tests, and `combined`-mode `pipeline-topology` `lifecycle` + `ambient` passes before and after in-branch shipment archival on `feat/{capability_slug}` (while `split` mode and `pre_claim` still fail closed if `queue/{S}.md` is missing).

---

### Unit `U3.2b`: `internal/shipmentclose` Supersession Lineage (`52C8BF78`), Commit-Graph Pre-Write, Dual-Mode `close-bundle` & `P-020` Threshold Evaluator

* **Execution Posture**: `test-first` (`52C8BF78`, `74AF1E14`, `R5.2`, `R6.2`, `P-004`: add failing `<task-id>:<TestName>` tests in `cascade_close_hardening_test.go` and compilable stubs in `close_bundle.go` before green implementation).
* **Dependencies**: `blocks` on `U3.2a` (uses `gates.BuildInBranchClosurePath` and `gates.ValidateClosureArtifactBinding`).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/close_bundle.go`
  * `internal/shipmentclose/cascade_close_hardening_test.go`
* **Changes**:
  1. **Fail-Closed End-to-End `supersedes_run_id` Lineage Preservation (`52C8BF78` in `internal/shipmentclose/workflow.go`)**:
     * Add helper `extractValidSupersedesRunID(rec map[string]any) (string, error)`: if `supersedes_run_id` is absent or `nil`, returns `("", nil)`; if present as a 32-hex lowercase string matching `runIDRe`, returns `(s, nil)`; if present as any non-string or malformed string, fails closed with an error mapped to `ExitLocked` so tampered/corrupt replacement lineage is never silently dropped!
     * Propagate validated `supersedesRunID` across: (a) `RunClassifyOnly(..., replacePreClose=true)` over an existing `pre_close` record, (b) `RunCascadeClose`'s `safe_close` downgrade `pre_close` record, (c) `invokingRecord` (before `checkCascadeFinalSizeBudget`), (d) `cascadeRunState.supersedesRunID` -> `executeSupervisedClose`'s `postCloseRecord` (with fallback read from on-disk `invoking["supersedes_run_id"]` so detached supervisor runs in `supervisor.go` preserve it automatically), and (e) `RecoverCascadeClose` / `rollbackInvokingEvidence`.
  2. **Attached Commit-Graph Pre-Write, Honest `in_branch` Provenance & Post-Promotion Re-Anchoring (`internal/shipmentclose/workflow.go` + `close_bundle.go`)**:
     * Add `PrewriteCommitGraphFunc` (defaulting to running `git commit-graph write --reachable` via `ops.ExecFixedArgv` with `gates.SanitizedGitEnv()`, `30s` timeout, attached lineage) invoked inside `executeSupervisedClose` before `ExecuteShipSubprocessFunc` and at step 3 of `RunCloseBundle`, eliminating the 10s Windows `DETACHED_PROCESS` consoleless Git ancestry timeout (`docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md`) while treating read-only/commit-graph-unsupported test repos as a recorded non-fatal diagnostic.
     * Extend `RunCascadeCloseOptions` (and `RunClassifyOnlyWithOptions`, keeping `RunClassifyOnly` 100% signature-compatible!) with optional `ClosureMode string` (`"in_branch"` or `"post_merge"`) and `LastCodeAffectingHead string`: in `"in_branch"` mode (`74AF1E14`), `AnchorSHA` (`last_code_affecting_head`) satisfies the 40-hex `--sha` passed to `backlogit shipment ship <id> --sha <anchor_sha>` (proving every task commit is an ancestor of `last_code_affecting_head` on `feat/{capability_slug}`) while `close-evidence.json` honestly records `"closure_mode": "in_branch"`, `"last_code_affecting_head": anchorSHA`, and `"merge_commit_sha": null` (never fabricating a pre-merge SHA as `merge_commit_sha`!).
     * Add `ReanchorInBranch bool` (`--reanchor-in-branch`) in `RunCloseBundle`: if Phase 3 hosted Copilot review after `gh pr ready` requires an in-scope `P-021 C1` code fix `newAnchorSHA` after Phase 2 already moved `{shipment_id}.md` to `archive/` (`archived_status: "shipped"`), `RunCloseBundle` verifies `origin/<default>:<relBacklog>/archive/{shipment_id}.md` is still absent (not yet merged), verifies `git merge-base --is-ancestor <oldAnchorSHA> <newAnchorSHA>`, moves the prior `in_branch` `post_close` `close-evidence.json` to `.superseded-<oldRunID>.json`, and writes a refreshed `in_branch` `post_close` evidence record carrying `"supersedes_run_id": oldRunID` and `"last_code_affecting_head": newAnchorSHA`!
  3. **Deterministic `< 15s` `RunCloseBundle` (`P-015`-Pure `SAFE_CLOSE`) & `CheckCompactContextThresholds` (`internal/shipmentclose/close_bundle.go`, `R5.2` & `R6.2`)**:
     * Implement `CheckCompactContextThresholds(opts CompactCheckOptions) (CompactCheckResult, error)` (`R6.2`): zero-LLM `< 1s` scan of `<docsRoot>/memory/`, `<docsRoot>/plans/`, `<docsRoot>/closure/`, `<docsRoot>/scratch/`, and `<backlogRoot>/checkpoints/` checking: (a) active/completed feature checkpoint count `> 10`, (b) `docs/memory/` regular file count `> MaxFiles` (`40`) or total bytes `> MaxSizeKB * 1024` (`500 KiB`), (c) completed-work uncompacted memory files or plans with appended `## Plan Review` sections whose feature is archived/done, and (d) `docs/scratch/` files older than `7` days. Returns `CandidatesFound bool`, `CompactionStatus` (`"done"` via `"threshold_noop"` when `CandidatesFound == false`, else `"action_required"`), candidate paths, and byte/file totals.
     * Implement `RunCloseBundle(opts CloseBundleOptions) CloseBundleOutcome`:
       1. Validates `shipment_id`, `feature_id` (resolved from manifest if omitted), `ClosureMode` (`"in_branch"` requiring 40-hex `AnchorSHA`, or `"post_merge"` requiring 40-hex `MergeSHA`), `Message`, `Author`, and workspace containment.
       2. Verifies `gates.EvaluatePRModeStagingAdmission` + `gates.EvaluateActiveShipmentInvariantWithPRMode` (`lifecycle`).
       3. Runs `PrewriteCommitGraphFunc(workspace)`.
       4. When not `--reanchor-in-branch`, runs `RunClassifyOnlyWithOptions` (attached, never `--detach`):
          * When `SelectedClosePath == "cascade"` (`exit 0`): runs attached `RunCascadeClose` (`Detach: false`) and requires `ExitCode == 0` and `postcondition_verdict == "pass"`.
          * When `SelectedClosePath == "safe_close"` (`exit 3`): **never invokes `backlogit shipment ship` (`P-015`)**; instead archives only explicit manifest member IDs one artifact at a time (`move <member> --status done` if needed -> `archive <member> --commit-sha <sha>`), moves `<shipment_id>` to `shipped` and archives `<shipment_id>` as a single artifact (`archived_status: "shipped"`), verifies post-member and out-of-manifest byte invariance (`0` unexpected mutations), and finalizes `docs/closure/evidence/{S}-{F}-close-evidence.json` to `phase: "post_close"`, `selected_close_path: "safe_close"`, `mutation_state: "completed"`, `post_close.postcondition_verdict: "pass"` (preserving `supersedes_run_id`)!
       5. Applies `INV-12` linked-deliberation disposition when `applied_count > 0` is authorized and runs `VerifyZeroTrackedArchiveDeletions` (`P-007`: `git status --porcelain=v1 -z -- <relBacklog>/archive` checking zero `D` deleted tracked archive files).
       6. Runs `CheckCompactContextThresholds` (`P-020` `R6.2`) and, when `opts.ClosureArtifactPath != ""`, validates it with `gates.ValidateClosureArtifactBinding`.
       7. Invokes optional `opts.SessionTransitionFunc` callback (`session.MarkInBranchClosed` in `in_branch` mode so Phase 3 remediation stays authorized under the same session lease, or `session.Release` in `post_merge` mode) and shapes verbose subprocess output through `outputshape.Shape` (`<= 2,400` tokens).
* **Verification**:
  * `go test -count=1 ./internal/shipmentclose/...`: verifies `52C8BF78` across all 5 transition paths + fail-closed malformed `supersedes_run_id` (`ExitLocked`), `PrewriteCommitGraph`, `RunCloseBundle` in `in_branch` (`merge_commit_sha: null`), `--reanchor-in-branch` (ancestry check + `.superseded-<id>.json`), `post_merge`, and `P-015`-pure `SAFE_CLOSE` `post_close` finalization, `P-007` archive-deletion block, and `CheckCompactContextThresholds`.

---

### Unit `U3.2d`: Extend `DOC-01` & Checkpoint Auto-Finalizer for Single-Branch `{S}-{F}-closure.md` (`74AF1E14`)

* **Execution Posture**: `test-first` (`74AF1E14` / `P-004`: add failing `<task-id>:<TestName>` unit tests in `internal/detectors/doc/doc01_test.go` covering both `DOC-01` and `checkpoint.VerifyCheckpointTerminalCondition` before green implementation).
* **Dependencies**: `blocks` on `U3.2a` (consumes `gates.MatchCanonicalClosureFilename` and `gates.ValidateClosureArtifactBinding`).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/detectors/doc/doc01.go`
  * `internal/checkpoint/finalize.go`
  * `internal/detectors/doc/doc01_test.go`
* **Changes**:
  1. **Single-Branch `{S}-{F}-closure.md` Validation in `DOC-01` (`internal/detectors/doc/doc01.go`)**:
     * Extend `TargetGlobs` with `"**/*-closure.md"` and `"docs/closure/*-closure.md"`, and update `discoverClosureFiles`, `validateClosureArtifact`, and `checkCloseEvidence` using `gates.MatchCanonicalClosureFilename` (`-post-merge-closure.md` checked before `-closure.md`; legacy date-prefixed `{YYYY-MM-DD}-*-closure.md` and `*-closure-summary.md` excluded from canonical write validation).
     * For `isInBranch == true` (`{S}-{F}-closure.md`): validate 40-hex `last_code_affecting_head`, forbid pre-merge `merge_commit_sha`, and verify `close_evidence` JSON `closure_mode == "in_branch"` + `last_code_affecting_head` parity while keeping all Markdown heading/table/citation checks identical to `-post-merge-closure.md`.
  2. **Post-Merge Checkpoint Finalization Parity (`internal/checkpoint/finalize.go`)**:
     * Update `VerifyCheckpointTerminalCondition` (`internal/checkpoint/finalize.go:374`) to match either `{shipmentID}-{featureID}-post-merge-closure.md` or `{shipmentID}-{featureID}-closure.md` on `origin/<baseRef>:<closureRelSlash>` via `gates.MatchCanonicalClosureFilename`, ensuring `gsd checkpoint finalize-merged` recognizes merged single-branch `combined`-mode shipments cleanly.
* **Verification**:
  * `go test -count=1 ./internal/detectors/doc/... ./internal/checkpoint/...`: verifies `DOC-01` (`0` findings on valid `{S}-{F}-closure.md`, high-severity findings on missing/mismatched `last_code_affecting_head` or `close_evidence`, `0` regressions on `-post-merge-closure.md`) and `VerifyCheckpointTerminalCondition` terminal proof on `{S}-{F}-closure.md`.

---

### Unit `U3.3a`: Zero-LLM `internal/tokenomics` Single-Count Ledger, Shaper/TOON Savings & `Waza` `P50`/`P90`/`P99` Duration TSV -> `test-graph`

* **Execution Posture**: `test-first` (`AC9` / `P-004`: scaffold compilable stubs in `internal/tokenomics/ledger.go` alongside failing `<task-id>:<TestName>` unit tests in `internal/tokenomics/ledger_test.go` before green implementation).
* **Dependencies**: `blocks` on `U3.1` (`internal/tokenomics` imports `internal/session` types `LeaseRecord`, `AttemptRecord`, and `SessionUsage` directly).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/tokenomics/ledger.go`
  * `internal/testgraph/testgraph.go`
  * `internal/tokenomics/ledger_test.go`
* **Changes**:
  1. **Zero-LLM Single-Count Session Billing & Shaper/TOON Savings Ledger (`internal/tokenomics/ledger.go`)**:
     * Contained workspace reads (`utf8.Valid`, `<= 8 MiB` per file, skipping symlinks/reparse points) across `.gsd/runtime/sessions/*.json` (`session.LeaseRecord`), `.gsd/telemetry/*.jsonl` (+ `.gsd/telemetry/telemetry.db` via `telemetry.LoadFromSQLite`), `.gsd/runtime/receipts/**/*.json`, and `.gsd/runtime/task-digests/*.toon`.
     * **`Waza` Single-Count Session Billing Rule (`D10` / `references/waza/internal/evidencestate/usage.go`)**:
       * Group records by `shipment_id` (supporting optional `ShipmentID` and `SinceUTC` ISO-8601 filters).
       * Sum each distinct `(session_id, attempt)` **once** across both `lease.History[].Usage` (prior resumed/crashed attempts) and `lease.Usage` (current/final attempt) whenever `EvidenceClass` is in `{"exact", "approximate"}` — never double-summing nested subagent/task `TaskTelemetryEpoch` records tagged with any billed `session_id` (using epochs strictly for per-stage breakdown metadata!). Fall back to summing `TaskTelemetryEpoch.TokenUsage` only for unleased/legacy shipments or attempts with `EvidenceClass == "unavailable"`.
       * Compute `cache_hit_pct = 100.0 * float64(cache_read_tokens) / float64(max(1, input_tokens+cache_read_tokens))` (`0.0` when both are `0`), tier-weighted `aic_cost` (`tier1 = 0.25x`, `tier2 = 1.0x`, `tier3 = 3.0x`, cached input weighted at `0.10x` uncached), concrete `shaper_tokens_saved` (summed `max(0, tokens_before - tokens_after)` across workflow/shaper receipts), and concrete `toon_tokens_saved` (summed `max(0, json_tokens - toon_tokens)` across `.gsd/runtime/task-digests/*.toon` and TOON projection receipts, verified with `outputshape.EstimateTokens` + `toon.DecodeAdaptive`).
       * Render deterministic `TokenomicsReport` in JSON, adaptive TOON (`toon.EncodeJSONBytesAdaptive`), and aligned ASCII `table` formats in `0` LLM calls.
  2. **`Waza` `P50`/`P90`/`P99` Package Test-Duration TSV Export & `internal/testgraph` Integration (`internal/tokenomics/ledger.go` + `internal/testgraph/testgraph.go`)**:
     * In `internal/testgraph/testgraph.go`:
       * Extend `RunRecord` with `PackageDurationsMs map[string]float64` (`json:"package_durations_ms,omitempty"`), parsing Go `^(?:ok|FAIL)\s+(\S+)\s+([0-9]+(?:\.[0-9]+)?)s\s*$` lines from `stdoutBuf` in `RunSelectiveSince`, cleanly skipping `(cached)` lines without error, and mapping `<import_path>` back to graph node IDs (`./internal/...`).
       * Extend `SelectionResult` with `EstimatedP90Ms float64` (`json:"estimated_p90_ms,omitempty"`). When `<workspace>/.gsd/runtime/test-durations.tsv` exists as a contained regular file (`<= 1 MiB`), `SelectImpacted` parses its `p50_ms`/`p90_ms` rows to compute `EstimatedP90Ms` across `selectedTests` (keeping `selectedTests` slice order deterministic/lexicographical by default so existing `testgraph_test.go` assertions remain 100% green, and exposing `OrderSelectedTestsByDuration(g, selectedTests)` for fast-fail ascending-`P50` execution when requested!).
     * In `internal/tokenomics/ledger.go`:
       * Implement `ComputePackageDurationStats(workspace string) ([]PackageDurationStat, error)` and `ExportDurationTSV(workspace, outRelPath string) (string, []PackageDurationStat, error)` (defaulting `outRelPath` to `.gsd/runtime/test-durations.tsv` via `ops.AtomicWriteFile` with containment checks), computing deterministic nearest-rank `P50`, `P90`, and `P99` milliseconds across all `.gsd/test-graphs/*.json` `ExecutionLog` records and writing canonical LF TSV (`package\tsamples\tp50_ms\tp90_ms\tp99_ms\n`).
* **Verification**:
  * `go test -count=1 ./internal/tokenomics/... ./internal/testgraph/...`: verifies `Waza` single-count billing deduplication across multi-attempt `History[].Usage` + `Usage` (`0` inflation), `cache_hit_pct` & `aic_cost` math, `shaper_tokens_saved` + `toon_tokens_saved` aggregation, `(cached)`/`FAIL` line handling, `P50`/`P90`/`P99` TSV export, and round-trip consumption by `testgraph.SelectImpacted` (`EstimatedP90Ms > 0`) with zero regressions in existing `testgraph_test.go`.

---

### Unit `U3.2c`: First-Class `gsd shape` & `gsd tokenize` CLIs, `gsd workflow` Composites, `close-bundle`, `compact-context --check` & `closure-evidence` CLI Wiring

* **Execution Posture**: `test-first` (`P-004`: add failing `<task-id>:<TestName>` CLI tests in `internal/cli/workflow_cmd_test.go` before wiring `workflow_cmd.go` and `cli.go`).
* **Dependencies**: `blocks` on `U3.1`, `U3.2a`, and `U3.2b`.
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/cli/cli.go`
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  1. **First-Class Tokenizer & Token Shaper CLI (`gsd shape`, `gsd format shape`, `gsd tokenize` in `internal/cli/workflow_cmd.go` + `cli.go`)**:
     * `gsd shape` (and subcommand alias `gsd format shape`): supports `--kind <auto|go-test|search|paths|raw>` (default `auto`: detects `go-test` `=== RUN` / `--- FAIL:` / `ok \t`, else `search` `path:line:`, else `paths`), `--max-tokens <1..2400>` (default `2400`; explicitly validated at CLI parse time in `[1, 2400]`, exiting `2` on `<= 0`, `> 2400`, or non-integer values rather than silently clamping), `--no-spill`, `--exact-read`, `--stats`, `--workspace <path>` (default `.`), `--input <path>` (or positional `<path>` / `-` / `stdin` bounded via `io.LimitReader(stdin, MaxFormatInputBytes+1)`), and `--format <raw|json|toon>` (default `raw` text pipe output, NEVER overridden by `workflow.output_format_llm`; when `--stats` or `--json` or `--format json|toon` is passed, emits `{shaped, kind, bypassed, folded, truncated, tokens_before, tokens_after, tokens_saved, spill_path}` in JSON or TOON). Uses `ops.ReadContainedReviewFile` for file inputs (`P1-4` Wave 2 containment parity).
     * `gsd tokenize`: deterministic zero-LLM token counter & budget verifier wrapping `outputshape.EstimateTokens` (plus `--compare-toon` measuring JSON vs `toon.EncodeJSONBytesAdaptive` token delta and `--budget <max_tokens>` exiting `1` when `tokens > budget`, supporting `--workspace`, `--input`, `--json`, and `--format <toon|json|raw>`).
  2. **Coarse-Grained Deterministic CLI Composites (`gsd workflow` in `internal/cli/workflow_cmd.go`)**:
     * `gsd workflow task-finish --shipment <id> --task <task_id> [--session-id <sid>] [--base <ref>] [--since <sha>] [--owned <path> ...] [--baseline <snapshot_path>] [--runner <cmd>] [--docs-only] [--workspace <path>] [--json] [--format toon|json]`:
       1. When `--session-id` is supplied (or an active lease exists and `enforce_session_per_shipment` is `true`), verifies session lease ownership via `session.Verify`.
       2. Runs `leaf-diff` bounds verification when `--baseline` and `--owned` are supplied, and runs `gates.CheckLineEndings` (`line-endings` preflight) over changed files.
       3. Unless `--docs-only`, executes `testgraph.RunSelectiveSince` (`--shipment <id> --since <sha>`) and shapes combined test stdout+stderr through `outputshape.Shape` (`ToolKindGoTest`, `MaxTokens: 2400`, spilling truncated logs to `.gsd/runtime/logs/<sha256>.log`).
       4. Deterministically bounds and encodes the `AKV`-style task digest at `.gsd/runtime/task-digests/{task_id}.toon` via `toon.EncodeAdaptive` so **`outputshape.EstimateTokens(digest) <= 120` (`<= 480` bytes) holds strictly even on 25-file mechanical batches** (recording `task_id`, `shipment_id`, 12-char `head`, `touched_count`, up to `4` head paths + `+N` overflow count, `tests_count`, `passed`, `tokens_after`, and basename `spill_log`, iteratively trimming path preview entries until `EstimateTokens(digest) <= 120`), and persists full lists in `.gsd/runtime/receipts/tasks/{task_id}.json` (`tokens_before`, `tokens_after`, `shaper_tokens_saved`, `toon_tokens_saved`, `spill_path`, `digest_path`).
     * `gsd workflow rubber-duck-receipt --shipment <id> --task <task_id> --verdict <PASS|FAIL> [--head <sha>] [--p0 <n>] [--p1 <n>] [--summary <text>] [--workspace <path>] [--json] [--format toon|json]`: records a machine-verifiable per-task `rubber-duck` micro-review receipt at `.gsd/runtime/receipts/rubber-duck/{task_id}.json` (`SanitizeText` bounded summary, `<= 512` chars).
     * `gsd workflow pre-pr --shipment <id> [--session-id <sid>] [--base <ref>] [--runner <cmd>] [--docs-only] [--skip-rubber-duck-check] [--workspace <path>] [--json] [--format toon|json]`:
       1. Loads manifest task IDs for `<shipment_id>` and verifies every task has a passing `.gsd/runtime/receipts/rubber-duck/{task_id}.json` (`verdict == "PASS"`, `p0 == 0`, `p1 == 0`) unless `--skip-rubber-duck-check` is explicitly passed with `--operator-reason`.
       2. Auto-detects or honors `--docs-only`: runs the `1x` unfiltered test suite (`go test ./...` or `--runner <cmd>`, `0x` on verified pure `docs-only` diff), shapes stdout+stderr through `outputshape.Shape` (`ToolKindGoTest`, `<= 2,400` tokens), and writes `.gsd/runtime/receipts/pre-pr/{shipment_id}.json`.
  3. **`gsd shipment close-bundle`, `gsd compact-context --check` & `gsd gate closure-evidence` Wiring (`cli.go` + `workflow_cmd.go`)**:
     * Extend `runShipment` in `cli.go` to dispatch `close-bundle` -> `runShipmentCloseBundle`, wiring `shipmentclose.CloseBundleOptions.SessionTransitionFunc` (`session.MarkInBranchClosed` on `--in-branch`, `session.ReleaseForCloseBundle` on `--merge-sha`), supporting `--in-branch --anchor-sha <40-hex>`, `--reanchor-in-branch`, and `--merge-sha <40-hex>`, `--feature <id>`, `--closure-path <path>`, `--session-id <id>`, `--message`, `--author`, `--json`, and `--format toon|json`.
     * Dispatch top-level `gsd compact-context --check [--target all|memory|plans] [--threshold-days 14] [--max-files 40] [--max-size-kb 500] [--workspace <path>] [--json] [--format toon|json]`.
     * Update `evaluateClosureEvidenceCLI` & `runGateWithFormat` (`gsd gate closure-evidence`) using `gates.MatchCanonicalClosureFilename` (`-post-merge-closure.md` matched BEFORE `-closure.md`!) + `gates.ValidateClosureArtifactBinding`, plus `--format toon|json` (keeping `--json` output schema backward-compatible!).
     * Shared `resolvePreferredStructuredFormat`: keeps `--json` strictly JSON (`FM-3`), honors explicit `--format toon|json`, NEVER overrides raw-default commands (`gsd shape`, `gsd session brief`), and defaults structured stdout on `gsd workflow`, `gsd shipment close-bundle`, and `gsd compact-context --check` to `FormatTOON` when `.gsd/config.yaml` declares `workflow.output_format_llm: "toon"`. Zero changes to `ops.DefaultRegistry()` MCP projection (`TestMCPAllowlistParity` stays untouched).
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestWorkflowComposite\|TestCloseBundle\|TestCompactContextCheck\|TestShapeAndTokenizeCLI\|TestGateClosureEvidenceSingleBranch"`: verifies all new commands, exit codes (`0`/`1`/`2`), `outputshape` truncation + `.gsd/runtime/logs/<hash>.log` spill, `.toon` task digest `<= 120t`, `pre-pr` missing-`rubber-duck` refusal, in-branch + post-merge `close-bundle` + automatic `session release`, `--json` vs `--format toon` / `workflow.output_format_llm` behavior, and `TestMCPAllowlistParity`.

---

### Unit `U3.3b`: Wire `gsd session` & `gsd tokenomics` CLI Subcommands (`internal/cli`)

* **Execution Posture**: `test-first` (`AC7`, `AC9`, `P-004`: author failing `<task-id>:<TestName>` CLI integration tests in `internal/cli/session_tokenomics_cmd_test.go` before implementing `session_tokenomics_cmd.go` and registering in `cli.go`).
* **Dependencies**: `blocks` on `U3.1`, `U3.3a`, and `U3.2c` (`cli.go` shared dispatcher serialization).
* **Files Affected (`3` files — exact `ART-02` width budget)**:
  * `internal/cli/cli.go`
  * `internal/cli/session_tokenomics_cmd.go`
  * `internal/cli/session_tokenomics_cmd_test.go`
* **Changes**:
  1. **`gsd session` CLI Surface (`internal/cli/session_tokenomics_cmd.go` + `cli.go`)**:
     * Subcommands:
       * `gsd session acquire --shipment <id> --session-id <sid> [--role ship|stage] [--pr-mode combined|split] [--pid <int>] [--workspace <path>] [--json] [--format toon|json]`
       * `gsd session resume --shipment <id> --session-id <new_sid> --checkpoint <filename> [--role ship|stage] [--confirm-owner-dead] [--pid <int>] [--workspace <path>] [--json] [--format toon|json]`
       * `gsd session verify --shipment <id> --session-id <sid> [--workspace <path>] [--json] [--format toon|json]`
       * `gsd session status [--shipment <id>] [--workspace <path>] [--json] [--format toon|json]`
       * `gsd session release --shipment <id> --session-id <sid> [--anchor-sha <sha> | --merge-sha <sha>] [--input-tokens <n>] [--cache-read-tokens <n>] [--output-tokens <n>] [--turns <n>] [--aic-cost <float>] [--workspace <path>] [--json] [--format toon|json]`
       * `gsd session brief --shipment <id> [--resume] [--workspace <path>] [--json] [--format toon|json|raw]` (defaults to `raw` Markdown `<= 320` tokens on `attempt == 1` — never overridden by `workflow.output_format_llm`; deterministic no-op on `--resume` or `attempt > 1`)
       * `gsd session capability-health [--set engram=READY|DEGRADED|UNAVAILABLE] [--set kbdb=READY|DEGRADED|UNAVAILABLE] [--ttl <duration>] [--header] [--workspace <path>] [--json] [--format toon|json]`
     * Exit codes: `0` on success, `1` on lease/verification refusal (`SESSION_ALREADY_ACTIVE`, `MULTI_SHIPMENT_SESSION_REUSE`, `OTHER_SHIPMENT_SESSION_ACTIVE`, `SESSION_RECOVERY_REQUIRED`, `SESSION_MISMATCH`), `2` on invalid CLI arguments.
  2. **`gsd tokenomics` CLI Surface (`internal/cli/session_tokenomics_cmd.go` + `cli.go`)**:
     * `gsd tokenomics [--shipment <id>] [--since <iso-date>] [--export-durations-tsv [<path>]] [--workspace <path>] [--json] [--format toon|table|json]`:
       * Aggregates session leases, telemetry epochs, workflow/shaper receipts, and `.toon` task digests via `tokenomics.BuildReport` (`0` LLM calls).
       * When `--export-durations-tsv` is passed (defaulting path to `.gsd/runtime/test-durations.tsv` when no value follows or `--export-durations-tsv=<path>`), writes the `P50`/`P90`/`P99` TSV consumed by `gsd test-graph` and embeds `durations_tsv_path` + `package_count` in the report.
       * Supports `--format toon`, `--format table`, and `--format json` (`--json`), honoring `workflow.output_format_llm: "toon"` when neither `--json` nor `--format` is specified.
* **Verification**:
  * `go test -count=1 ./internal/cli/... -run "TestOneSessionPerShipmentLease\|TestTokenomicsReportAndShipmentBrief\|TestDurationTSVExportFeedsTestGraph"` (`AC7`, `AC9`): exercises `acquire -> verify -> duplicate-reject (SESSION_ALREADY_ACTIVE) -> cross-shipment-reject (MULTI_SHIPMENT_SESSION_REUSE) -> guarded checkpoint create -> resume (attempt: 2, brief skipped) -> release`, `capability-health` TTL caching, `gsd tokenomics --format toon|table|json`, and `--export-durations-tsv` -> `gsd test-graph select --format toon`.

---

### Unit `U3.4a`: Pure Homogeneous Workflow Policy, Agent & Skill Template + Mirror + Manifest Batch (`74AF1E14` & Shaper/TOON)

* **Execution Posture**: `characterization-first` (`batch_homogeneity: mechanical`, `complexity: low`, `harness-surface:none` — update all `9` template+mirror pairs synchronously, refresh `.gsd/harness-manifest.yaml` LF-normalized SHA-256 checksums, and verify `gsd verify-workspace` + `./internal/frontmatter/...` green).
* **Dependencies**: `blocks` on `U3.2c`, `U3.2d`, and `U3.3b` (documents the exact finalized CLI flags and `DOC-01`/checkpoint rules).
* **Files Affected (`19` files `<= 25` mechanical-batch cap across `3` subsystems `templates/`, `.github/`, `.gsd/` — `0` `.go` files, `harness-surface:none`, `batch-homogeneity:mechanical`)**:
  * `templates/policies/workflow-policies.md.tmpl` & `.github/policies/workflow-policies.md`
  * `templates/agents/_orchestrator.agent.md.tmpl` & `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl` & `.github/agents/_stage.agent.md`
  * `templates/agents/_ship.agent.md.tmpl` & `.github/agents/_ship.agent.md`
  * `templates/skills/build-feature/SKILL.md.tmpl` & `.github/skills/build-feature/SKILL.md`
  * `templates/skills/pr-lifecycle/SKILL.md.tmpl` & `.github/skills/pr-lifecycle/SKILL.md`
  * `templates/skills/operational-closure/SKILL.md.tmpl` & `.github/skills/operational-closure/SKILL.md`
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl` & `.github/skills/shipment-reconcile/SKILL.md`
  * `templates/skills/gsd-dark-mode/SKILL.md.tmpl` & `.github/skills/gsd-dark-mode/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  1. **Tier 0 Policy & `74AF1E14` Single-Branch Draft-PR -> In-Branch Closure -> `gh pr ready` Closure Architecture (`1 Shipment == 1 Branch == 1 PR == 1 Merge` in `workflow.pr_mode: "combined"`)**:
     * In `workflow-policies.md` (`.tmpl` + mirror): update `P-015`, `P-020`, and `P-021 C5` so that in `workflow.pr_mode: "combined"`, in-branch closure archival (`close-bundle --in-branch`), `P-020` `compact-context`, and `source_stash_id` retirement are explicitly authorized on `feat/{capability_slug}` during Phase 2 once Phase 1 CI checks pass on `last_code_affecting_head` (while keeping post-merge execution in `workflow.pr_mode: "split"`).
     * Across `_ship` (`Step 4` & `Step 5`), `pr-lifecycle`, `operational-closure`, `shipment-reconcile`, `_orchestrator`, and `gsd-dark-mode`:
       * **Phase 1 (Draft PR & Code-Affecting CI)**: In `workflow.pr_mode: "combined"`, after `gsd workflow pre-pr` and `1x` End-of-Ship `Adversarial Review` converge on `last_code_affecting_head`, push `feat/{capability_slug}` and open the PR in **Draft mode** (`gh pr create --draft`) carrying the §1.9 `## Local Review Readiness` block, and poll GitHub Actions CI checks to green on `last_code_affecting_head`.
       * **Phase 2 (In-Branch Closure on `feat/{capability_slug}`)**: Execute all closure steps **in-place on `feat/{capability_slug}`** without creating a `post-merge/*` branch or second PR: run `gsd shipment close-bundle --shipment {shipment_id} --in-branch --anchor-sha {last_code_affecting_head} --format toon` (which runs pre-reconcile, `git commit-graph write --reachable`, attached `cascade-close` or `safe-close`, `INV-12` deliberation disposition, `P-007` archive check, `gsd compact-context --check`, and `session.MarkInBranchClosed`), run LLM `compact-context` (`target: all`) only when `compact-context --check` reports `candidates_found: true`, retire `source_stash_id` (`P-021 C5`), write `docs/closure/{shipment_id}-{feature_id}-closure.md` (`closure_mode: "in_branch"`, `last_code_affecting_head`, `close_path`, `close_evidence`), validate with `gsd gate closure-evidence --path docs/closure/{shipment_id}-{feature_id}-closure.md --shipment {shipment_id} --format toon`, run bounded candidate-tree Delta Re-Audit, and commit the closure/archive artifacts directly onto `feat/{capability_slug}` (`docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md`).
       * **Phase 3 (Push Closure Commit, Promote `gh pr ready`, Request/Verify `P-018` Copilot Gate & Single `--merge`)**: Push Phase 2 closure commits onto `feat/{capability_slug}` (triggering `pull_request` `synchronize` CI checks on the exact Phase 3 `HEAD`), promote the Draft PR to Ready for Review via `gh pr ready <pr>`, explicitly request/verify GitHub Copilot review engagement on current `HEAD` (`docs/compound/2026-10-12-requesting-copilot-review-via-graphql-bot-id.md`) and run `gsd gate copilot-review` (`P-018`, using `close-bundle --in-branch --reanchor-in-branch` if an in-scope `P-021 C1` code fix lands during Phase 3) + §1.9 readiness, run final `gsd session release`, and merge once via `gh pr merge <pr> --merge` (`P-009`) upon single operator or `DARK_MODE_ACTIVE` pre-authorized approval (`1 Shipment == 1 Branch == 1 PR == 1 Merge`). Preserve `post-merge/{capability_slug}` closure semantics when `workflow.pr_mode: "split"`.
  2. **End-to-End Session Lease, Workflow Composite, Shaper (`gsd shape` / `gsd tokenize`) & TOON (`--format toon` / `gsd format toon`) Adoption**:
     * Wire `gsd session acquire` / `resume` / `release` / `capability-health` (`CAPABILITY_HEALTH:` subagent header propagation, `947C9FD0` `R6.1`), `gsd workflow task-finish` / `rubber-duck-receipt` / `pre-pr` (referencing `.gsd/runtime/task-digests/{task_id}.toon` instead of re-reading prior task diffs), `gsd shape` / `gsd tokenize` for bounding verbose test/search outputs (`<= 2,400t`), `--format toon` + `backlogit ... | gsd format toon` on structured reads, and `gsd tokenomics --format toon` into `_orchestrator`, `_stage`, `_ship`, `build-feature`, `pr-lifecycle`, and `gsd-dark-mode`.
     * Refresh LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml` (`docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md`).
* **Verification**:
  * `go test -count=1 ./internal/frontmatter/...` and `gsd verify-workspace --workspace . --gsd-home . --json` (`0` blockers, `0` checksum mismatches, `0` unresolved `{{VARIABLE}}` placeholders in `.github/**`).

---

### Unit `U3.4b`: Contract-Test Suite for Single-Branch Draft-PR Closure, Policy Parity & Shaper/TOON Templates (`internal/verifyworkspace`)

* **Execution Posture**: `test-first` (`size: S`, `complexity: low`, `harness-surface:none` — isolated `1`-file Go contract-test unit keeping `U3.4a` 100% domain-pure).
* **Dependencies**: `blocks` on `U3.4a`.
* **Files Affected (`1` file — exact `ART-02` width budget)**:
  * `internal/verifyworkspace/workflow_refactor_contract_test.go`
* **Changes**:
  * Preserve every existing Wave 1 contract-test assertion (`TestStageEndOfCycleAdversarialReviewContract`, `TestShipSingleFullRegressionAndRubberDuckLoop`, `TestCostAmplificationWarnResolvesInheritedAndStringTierRoutes`) and add `TestSingleBranchDraftPRClosureAndShaperTOONContract` verifying template+mirror parity across `workflow-policies.md`, `_orchestrator`, `_stage`, `_ship`, `build-feature`, `pr-lifecycle`, `operational-closure`, `shipment-reconcile`, and `gsd-dark-mode` for: (a) `gh pr create --draft` -> `close-bundle --shipment` `--in-branch` -> `{shipment_id}-{feature_id}-closure.md` -> `gh pr ready` (`1 Shipment == 1 Branch == 1 PR == 1 Merge`), (b) `gsd session acquire` / `capability-health`, (c) `gsd workflow task-finish` / `pre-pr`, and (d) `gsd shape` / `gsd tokenize` + `--format toon` / `gsd format toon` wiring.
* **Verification**:
  * `go test -count=1 ./internal/verifyworkspace/... -run "TestStageEndOfCycleAdversarialReviewContract|TestShipSingleFullRegressionAndRubberDuckLoop|TestSingleBranchDraftPRClosureAndShaperTOONContract"`.

---

## Dependency Graph

```mermaid
flowchart LR
  U31["U3.1: internal/session lease, <=320t brief & capability-health"] --> U33a["U3.3a: internal/tokenomics ledger & P50/P90/P99 TSV -> testgraph"]
  U31 --> U32c["U3.2c: CLI gsd shape, tokenize, workflow, close-bundle & compact-context"]
  U32a["U3.2a: internal/gates single-branch closure & combined topology"] --> U32b["U3.2b: internal/shipmentclose 52C8BF78, commit-graph, close-bundle & P-020 check"]
  U32a --> U32d["U3.2d: DOC-01 & checkpoint finalize single-branch closure"]
  U32a --> U32c
  U32b --> U32c
  U31 --> U33b["U3.3b: CLI gsd session & gsd tokenomics"]
  U33a --> U33b
  U32c --> U33b
  U32c --> U34a["U3.4a: Homogeneous policy/agent/skill templates+mirrors + manifest"]
  U32d --> U34a
  U33b --> U34a
  U34a --> U34b["U3.4b: verifyworkspace contract tests"]
```

* **Wave 1 (Parallel Roots — Disjoint Packages)**: `U3.1` (`internal/session`), `U3.2a` (`internal/gates`).
* **Wave 2 (Parallel Domain Engines — Disjoint Packages)**: `U3.2b` (`internal/shipmentclose`, depends on `U3.2a`), `U3.2d` (`internal/detectors/doc` + `internal/checkpoint`, depends on `U3.2a`), `U3.3a` (`internal/tokenomics` + `internal/testgraph`, depends on `U3.1`).
* **Wave 3**: `U3.2c` (`internal/cli` workflow/shaper/close-bundle, depends on `U3.1`, `U3.2a`, `U3.2b`).
* **Wave 4**: `U3.3b` (`internal/cli` session/tokenomics, serialized after `U3.2c` on `internal/cli/cli.go` and depending on `U3.1`, `U3.3a`).
* **Wave 5**: `U3.4a` (`19` homogeneous policy/agent/skill templates + `.github/` mirrors + `.gsd/harness-manifest.yaml`, depends on `U3.2c`, `U3.2d`, `U3.3b`).
* **Wave 6**: `U3.4b` (`internal/verifyworkspace/workflow_refactor_contract_test.go`, depends on `U3.4a`).

Zero cycles exist in the DAG, and every sequential `blocks` edge reflects a true compile, symbol, or shared-dispatcher (`internal/cli/cli.go`) dependency (`R2.2`).

---

## Decisions and Rationale

1. **One-Way Package Import `cli -> session -> shipmentclose` + Injected `ReleaseSessionFunc` Callback**:
   * *Rationale*: Reuses `shipmentclose.IsProcessAlive` / `CheckRecordedProcessLiveness` inside `internal/session` without duplicating platform `syscall` files while allowing `shipmentclose.RunCloseBundle` to release the active session lease via callback without creating a circular import.
2. **Dual-Mode (`in_branch` + `post_merge`) Closure Contract (`74AF1E14`)**:
   * *Rationale*: Eliminates `post-merge/*` branches and second closure PRs completely in `workflow.pr_mode: "combined"` (`1 Shipment == 1 Branch == 1 PR == 1 Merge`) while keeping `workflow.pr_mode: "split"` and all `61` historical `*-post-merge-closure.md` artifacts 100% valid.
3. **Propagate `supersedes_run_id` Across Both In-Memory State and On-Disk `invoking` Record (`52C8BF78`)**:
   * *Rationale*: Reading `supersedes_run_id` from `priorRecord` in `RunCascadeClose` and falling back to on-disk `invoking["supersedes_run_id"]` in `executeSupervisedClose` fixes attached, detached-supervisor, `safe_close`-downgrade, and `RecoverCascadeClose` paths simultaneously in `workflow.go` without widening file count to `supervisor.go`.
4. **Preserve `--json` Wire Contracts (`FM-3`) While Defaulting New Wave 3 Agent Commands to `workflow.output_format_llm`**:
   * *Rationale*: Explicit `--json` always emits pure JSON for machine callers, while new LLM-facing Wave 3 commands (`gsd workflow`, `gsd session`, `gsd tokenomics`, `gsd compact-context --check`) honor `.gsd/config.yaml` `workflow.output_format_llm: "toon"` when neither `--json` nor `--format` is passed, and zero `MCP: true` ops are added so `.mcp.json` stays untouched (`P-011`).

---

## Risks and Caveats

* **Risk 1 — Phase 3 `pipeline-topology` False Block After In-Branch Shipment Archival (`74AF1E14`)**:
  * *Mitigation*: `U3.2a` explicitly teaches `EvaluatePRModeStagingAdmission` and `EvaluateActiveShipmentInvariant` in `internal/gates/topology.go` to admit `archive/{shipment_id}.md` (`archived_status: "shipped"`) during `combined`-mode `lifecycle`/`ambient` checks while keeping `pre_claim` strict.
* **Risk 2 — Self-Referential Commit SHA Drift During In-Branch Closure**:
  * *Mitigation*: Phase 1 freezes `last_code_affecting_head` on the final code/template commit before Phase 2 authors `docs/closure/{shipment_id}-{feature_id}-closure.md` as an evidence-only commit (`docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md`).
* **Risk 3 — Orphaned Session Lease Blocking Crash Recovery**:
  * *Mitigation*: `gsd session acquire` returns `SESSION_RECOVERY_REQUIRED` on dead-PID leases, and `gsd session resume --checkpoint <filename>` validates the guarded V1 checkpoint via `checkpoint.Scan`, increments `attempt++`, and binds the new session cleanly.
* **Risk 4 — Double-Counting Subagent Tokens in `gsd tokenomics`**:
  * *Mitigation*: `U3.3a` enforces `Waza`'s single-count session billing rule keyed by `(session_id, attempt)` whenever session-level `UsageSummary` is recorded.

---

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — adds `gsd session`, `gsd workflow`, `gsd shipment close-bundle`, `gsd compact-context --check`, `gsd shape` (`gsd format shape`), `gsd tokenize`, `gsd tokenomics`, and single-branch `docs/closure/{S}-{F}-closure.md` closure-evidence admission.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — creates OS-locked runtime leases/receipts under `.gsd/runtime/`, updates `pipeline-topology` in-branch archival admission in `combined` mode, and runs subprocesses (`git commit-graph`, `backlogit`, test runners) under `ops.ExecFixedArgv` / sanitized environments.
* **migration, backfill, destructive data/config action, or irreversible step**: **present** — `gsd shipment close-bundle` orchestrates mutating `backlogit` shipment archival (`cascade` or `safe_close`) under `P-015` / `P-007` safeguards.
* **external integration, operator checkpoint, or external dependency**: **present** — codifies `gh pr create --draft` -> in-branch closure -> `gh pr ready` -> single `--merge` lifecycle across workflow templates and mirrors.
* **high runtime, rollout, or rollback risk**: **present** — modifies `internal/gates/topology.go`, `internal/gates/closure_contract.go`, `internal/shipmentclose/workflow.go`, `internal/testgraph/testgraph.go`, `internal/cli/cli.go`, and `8` core workflow agent/skill template+mirror pairs.

Requires plan hardening: yes

## Plan Hardening (`P-006`)

### 1. Risk Triggers, Protected Invariants & Consulted Institutional Learnings

* **Hardening Required**: Yes — 5 of 5 hardening signals are present across runtime locking, topology/closure gates, mutating `shipmentclose` orchestration, CLI dispatch, and self-installed `.github/` workflow mirrors.
* **Reinforced Instructions & `10` Consulted `docs/compound/` Learnings**:
  * `.github/instructions/go.instructions.md`, `.github/instructions/strict-safety.instructions.md`, `.github/instructions/backlogit.instructions.md`, `.github/policies/workflow-policies.md` (`P-001`–`P-021`), plus all `10` `compound_refs` declared in frontmatter:
    1. `2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md`: lexical containment before `MkdirAll`/`Lstat`, un-dereferenced `.{shipment_id}.lease.lock` OS-released locks, `os.SameFile` post-lock check.
    2. `2026-10-28-safe-operation-primitive-pitfalls.md`: component-wise path containment, `<= 0` option clamping, saturated `(16<<20)+1` `stdin` lookahead, `utf8.Valid` before JSON/YAML/TSV/TOON decode.
    3. `2026-10-28-checkpoint-producer-guard-pitfalls.md`: `gsd session resume` trusts only `checkpoint.Scan`-validated V1 checkpoints with non-empty `resume_hint` and matching `shipment_id`.
    4. `2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md`: `.gsd` realpath trust-root identity check and case-exact component prefix verification on Windows.
    5. `2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md`: attached `PrewriteCommitGraph` (`git commit-graph write --reachable`) before `backlogit shipment ship` and zero `DETACHED_PROCESS` usage in `close-bundle`.
    6. `2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md`: immutable `.superseded-<run_id>.json` backup + unbroken `supersedes_run_id` chain (`52C8BF78`).
    7. `2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md`: textual UNC/device rejection before `EvalSymlinks`, regular-entry-only discovery in `ClassifyClosureCandidates`, and truthful negative-record gate timing.
    8. `2026-09-12-breaking-the-current-head-drift-review-loop.md`: freeze `last_code_affecting_head` in Phase 1 before authoring Phase 2 in-branch closure commits.
    9. `115-S-109-F-checksum-and-branch-ownership-patterns.md`: compute `.gsd/harness-manifest.yaml` checksums from LF-normalized bytes (`git hash-object` / LF-normalized SHA-256), never raw Windows CRLF reads.
    10. `2026-08-15-never-serialize-raw-operator-content-into-json-reports.md`: scrub secrets and bound diagnostic strings via `shipmentclose.Redact` / `telemetry.SanitizeText` in all receipts and JSON/TOON outputs.

### 2. Pre-Mortem Failure Modes & Embedded Safeguards (`FM-W3-1`..`FM-W3-6`)

* **`FM-W3-1` (Path Traversal / UNC / Reparse Escape Under `.gsd/runtime/`)**:
  * *Safeguard*: Reject UNC, device, drive-relative, and symlink/reparse `--workspace` inputs prior to `EvalSymlinks`; validate all `shipment_id`, `task_id`, and `session_id` tokens against strict anchored regexes; verify `<workspace>/.gsd` realpath containment; and write via `ops.AtomicWriteFile` / `os.OpenRoot`.
* **`FM-W3-2` (`pipeline-topology` Rejecting Phase 3 Pushes After Phase 2 In-Branch Archival)**:
  * *Safeguard*: `U3.2a` adds explicit tests proving `EvaluatePRModeStagingAdmission` and `EvaluateActiveShipmentInvariant` pass in `combined` `lifecycle` and `ambient` phases once `{shipment_id}.md` transitions from `queue/` to `archive/` (`archived_status: "shipped"`), while still blocking `pre_claim` and `split` mode if `queue/{shipment_id}.md` is missing.
* **`FM-W3-3` (`supersedes_run_id` Lost on Detached Supervisor or `safe_close` Downgrade)**:
  * *Safeguard*: `U3.2b` propagates `supersedes_run_id` across `RunClassifyOnly` re-replace, `RunCascadeClose` (`safe_close` fallback + `invokingRecord`), `executeSupervisedClose` (including fallback read of on-disk `invoking["supersedes_run_id"]` for detached supervisor runs), and `RecoverCascadeClose`.
* **`FM-W3-4` (`workflow.output_format_llm: "toon"` Breaking `--json` Callers or `.mcp.json` Parity)**:
  * *Safeguard*: Explicit `--json` always emits pure JSON (`FM-3`); zero `MCP: true` ops are registered in `ops.DefaultRegistry()`; and `.mcp.json` is excluded from every unit's File Budget (`P-011`).
* **`FM-W3-5` (`shipment-brief.md` Exceeding `320` Tokens or Busting Prompt Cache on `Resume`)**:
  * *Safeguard*: `EmitShipmentBrief` strips all volatile fields, truncates/folds member lists deterministically until `outputshape.EstimateTokens(brief) <= 320` holds, and `Resume` (`attempt > 1`) is tested to leave `shipment-brief.md` mtime/bytes untouched.
* **`FM-W3-6` (Template/Mirror Drift or CRLF Checksum Mismatch in `.gsd/harness-manifest.yaml`)**:
  * *Safeguard*: `U3.4` edits every `.tmpl` and `.github/` mirror in lockstep, computes LF-normalized SHA-256 digests, and gates completion on `gsd verify-workspace --workspace . --gsd-home . --json` (`exit_code: 0`).

### 3. Strict-Safety `ProposedAction` / `ActionRisk` / `ActionResult` Ledger (`Section 4.3`)

| ID | `summary` | `targets` | `change_kind` | `ActionRisk` | `approval_required` | `rollback` | `ActionResult` |
|---|---|---|---|---|---|---|---|
| `PA-W3-1` | Implement exclusive runtime session lease, OS lock leaf, `<= 320t` `attempt == 1` brief, and `capability-health.json` TTL cache | `internal/session/{lease.go,brief.go,lease_test.go}`, `internal/cli/session_tokenomics_cmd.go` | `runtime-lock-and-cli-addition` | `moderate` | `no (reversible additive runtime package; emergency toggle workflow.enforce_session_per_shipment: false)` | Set `workflow.enforce_session_per_shipment: false` in `.gsd/config.yaml` or `git revert --no-edit <merge_sha>` (`P-009`) | `planned` |
| `PA-W3-2` | Extend `closure_contract.go`, `topology.go`, `doc01.go`, and `checkpoint/finalize.go` to admit single-branch `{S}-{F}-closure.md` (`in_branch`) and anti-spoofed `combined`-mode in-branch archived shipments | `internal/gates/{closure_contract.go,topology.go,gates_test.go}`, `internal/detectors/doc/{doc01.go,doc01_test.go}`, `internal/checkpoint/finalize.go` | `gate-contract-extension` | `high` | `no (backward-compatible extension covered by unit + topology regression tests; P-017 pre-authorized)` | Switch `workflow.pr_mode: "split"` or revert via two-parent `--merge` revert commit | `planned` |
| `PA-W3-3` | Preserve `supersedes_run_id` (`52C8BF78`), pre-write `git commit-graph`, and add attached dual-mode `gsd shipment close-bundle` (`--reanchor-in-branch` + `P-015`-pure `SAFE_CLOSE`) + `compact-context --check` | `internal/shipmentclose/{workflow.go,close_bundle.go,cascade_close_hardening_test.go}`, `internal/cli/workflow_cmd.go` | `closure-engine-orchestration` | `high` | `yes at runtime when mutating CASCADE or replace-pre-close executes unless per-closure pre-authorized; Stage planning is non-mutating` | Fall back to step-by-step `shipment-reconcile` `SAFE_CLOSE` or two-parent `--merge` revert | `planned` |
| `PA-W3-4` | Expose `gsd shape`, `gsd tokenize`, `gsd workflow` composites, `gsd tokenomics` single-count ledger, and `P50`/`P90`/`P99` `test-durations.tsv` -> `testgraph` | `internal/tokenomics/{ledger.go,ledger_test.go}`, `internal/testgraph/testgraph.go`, `internal/cli/{cli.go,workflow_cmd.go,session_tokenomics_cmd.go}` | `cli-and-telemetry-addition` | `moderate` | `no (read-only/additive runtime projections; --json and raw pipe contracts preserved byte-identical)` | Remove `.gsd/runtime/test-durations.tsv` (restores default `testgraph` behavior) or two-parent `--merge` revert | `planned` |
| `PA-W3-5` | Align `9` workflow policy/agent/skill template+mirror pairs + `.gsd/harness-manifest.yaml` + `verifyworkspace` contract tests for `74AF1E14` Draft-PR single-branch closure and Shaper/TOON usage | `templates/{policies,agents,skills}/**`, `.github/{policies,agents,skills}/**`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/workflow_refactor_contract_test.go` | `template-mirror-and-manifest-sync` | `high` | `no (guarded by verify-workspace checksum/placeholder parity and contract tests)` | Two-parent `--merge` revert of Wave 3 PR (`P-009`) | `planned` |

### 4. Review-Gate Capability Risks & Marker Contract (`P-012`)

* **Expected Plan-Review Dispatch Mode**: `TOOL_OK: reviewer-subagent-dispatch` -> `dispatch_mode: multi-agent` across all `7` triggered personas (`Constitution Reviewer`, `Python Reviewer` Go 1.24 rubric, `Scope Boundary Auditor`, `Learnings Researcher`, `Architecture Strategist` on `anchor_review: gpt-6.2-sol`, `Agent-Native Parity Reviewer`, and `Security Lens Reviewer`), plus `rubber-duck` sanity pass.
* **Degraded Fallback Rule**: If subagent or cross-model routing degrades at review time, record explicit `TOOL_DEGRADED` and literal `dispatch_mode: same-model-declared-degradation` or `dispatch_mode: single-agent-declared-degradation` alongside `decision: PASS` or `decision: FAIL` via `gsd op review record-result --in-place`. Silent fallback is forbidden (`P-012`).
* **Unresolved Operator Blockers**: None (`0` blockers; both operator steering directives — full `74AF1E14` absorption and full tokenizer/shaper + TOON CLI/template integration — are incorporated directly into `revision: 1`).

---

## Runtime Verification and Closure

| Unit(s) | Runtime Surfaces Changed | Required Runtime Verification Before Closure | Operational Closure Expectations (`docs/closure/`) |
|---|---|---|---|
| `U3.1`, `U3.3b` | `gsd session {acquire,resume,verify,status,release,brief,capability-health}` | Exercise live `acquire` (`<= 320t` brief verified by `gsd tokenize --budget 320`), duplicate PID rejection (`SESSION_ALREADY_ACTIVE`), cross-shipment rejection (`MULTI_SHIPMENT_SESSION_REUSE`), guarded checkpoint `resume` (`attempt: 2`, brief untouched), `capability-health` TTL hit, and `release` in an isolated temp workspace | Healthy signal: `1` active session lease per shipment, `0` child daemon re-probes when `DEGRADED`; Rollback trigger: false `SESSION_ALREADY_ACTIVE` on dead PID or brief `> 320t`; Owner: Ship / operator; Validation window: Wave 3 closure + Wave 4 dogfood run |
| `U3.2a`, `U3.2b`, `U3.2c` | `gsd workflow {task-finish,rubber-duck-receipt,pre-pr}`, `gsd shipment close-bundle`, `gsd compact-context --check`, `gsd gate closure-evidence`, `gsd shape`, `gsd tokenize` | Pipe live test/JSON outputs through `gsd shape --kind go-test --stats --format toon` and `gsd tokenize --compare-toon`; execute `task-finish` -> `rubber-duck-receipt` -> `pre-pr` -> `close-bundle --in-branch` (`< 15s`) + `compact-context --check` (`< 1s`) in a temp git+backlogit repo; verify `supersedes_run_id` preserved in `close-evidence.json` | Healthy signal: `close-bundle` `< 15s`, `0` Windows Git lineage timeouts, `<= 2,400t` shaped outputs, `<= 120t` `.toon` task digests; Rollback trigger: `P-007` archive deletion, missing `supersedes_run_id`, or `--json` wire drift |
| `U3.3a`, `U3.3b` | `gsd tokenomics`, `gsd test-graph` duration-TSV reader | Run `gsd tokenomics --export-durations-tsv --format toon` and `gsd tokenomics --format table`, then run `gsd test-graph select --format toon` and confirm `estimated_p90_ms` populates from `.gsd/runtime/test-durations.tsv` with `0` LLM calls | Healthy signal: single-count session billing (`0` inflation), concrete `shaper_tokens_saved` & `toon_tokens_saved` reported |
| `U3.4a`, `U3.4b` | Installed `.github/{policies,agents,skills}/**` & `.gsd/harness-manifest.yaml` | Run `gsd verify-workspace --workspace . --gsd-home . --json` (`exit_code: 0`, `0` checksum or unresolved-variable findings) and dogfood `74AF1E14` single-branch closure (`docs/closure/{shipment_id}-{feature_id}-closure.md` -> `gh pr ready` -> single `--merge`) at Wave 3 closure! | Retires stash `74AF1E14` and `52C8BF78` cleanly while preserving `947C9FD0` and `E547CB70` active for Wave 4 |

## Plan Review

Review pass 1: **FAIL** (plan revision 1). See `docs/reviews/2026-11-25-wave3-session-lease-and-workflow-composites-plan-review.md`.
