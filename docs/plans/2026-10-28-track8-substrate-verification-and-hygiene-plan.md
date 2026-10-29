---
title: "Track 8: Operation Substrate Projection, Installed-Workspace Surface Resolution, Verify-Workspace Containment, Hold-Aware Eligibility, and Deliberation Hygiene Plan"
description: "Deliver installed-workspace template resolution in harnesssurfaces (04617213), operation registry/MCP projection for review recording (13E449B2), verify-workspace path containment and dogfood self-install alignment (7FAD9511, 5939715B), source_deliberation_id planner discovery (D5BEB6E2, AD3ED956), and hold-aware eligibility in dag-readiness/pre_claim and Orchestrator/Ship (FCC31BAB)"
doc_type: plan
date: 2026-10-28
plan_id: "track8-substrate-verification-and-hygiene"
revision: 5
plan_review_cycles: 5
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "216-F"
shipment_id: "223-S"
deliberation_path: "docs/decisions/2026-10-28-track8-substrate-verification-and-hygiene-deliberation.md"
review_manifest: "docs/reviews/2026-10-28-track8-substrate-verification-and-hygiene-plan-review.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-28-track8-substrate-verification-and-hygiene-deliberation.md covering stash entries 04617213, 13E449B2, 7FAD9511, 5939715B, D5BEB6E2, AD3ED956, and FCC31BAB"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-01.md"
  - "updated to revision 2 remediating PR #48 Copilot review threads PRRT_kwDOVWDC_s6xXHrL (Unit 2 fresh-registry test isolation vs CLI populated-registry assertion), PRRT_kwDOVWDC_s6xXHq7 (Unit 4 dotted-ID clause boundary and task-only stash hold test), and PRRT_kwDOVWDC_s6xXHqg (Unit 4 bidirectional hold propagation and container-only hold test)"
  - "review attempt 2: PASS (plan revision 2) -> docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-02.md"
  - "updated to revision 3 remediating PR #48 round-2 Copilot review threads PRRT_kwDOVWDC_s6xXVEY (co-locating DefaultRegistry() registration in cli.go and verify.go init() with .mcp.json allowlist activation in Unit 2 so TestOperationSubstrateActivationContract passes at the end of Unit 2) and PRRT_kwDOVWDC_s6xXVD8 (adding explicit 216.002-T blocks dependency on 216.003-T and removing RegisterReviewOperations from Unit 3)"
  - "review attempt 3: PASS (plan revision 3) -> docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-03.md"
  - "updated to revision 4 remediating PR #48 round-3 Copilot review thread PRRT_kwDOVWDC_s6xXhxO (Unit 3 / 216.003-T separating lexical archive-entry validation when homeBundle != nil / gsdHome is gsd-assets.zip from filesystem directory containment via ops.ResolveContainedPath, plus regression test passing the gsd-assets.zip filename itself as gsdHome)"
  - "review attempt 4: PASS (plan revision 4) -> docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-04.md"
  - "updated to revision 5 remediating PR #48 round-4 Copilot review threads PRRT_kwDOVWDC_s6xXru9 (Unit 3 / 216.003-T selecting archive-only path strictly via homeBundle != nil && homeBundle.IsZip() and validating containment before every directory-backed bundle read, plus directory-backed symlink regression) and PRRT_kwDOVWDC_s6xXrvP (Unit 4 / 216.004-T evaluating holds independently of br.Status in pre_claim, refusing --force on STASH_HOLD_SCAN_UNAVAILABLE, auditing all overridden tokens, and adding forced-branch-block + unavailable-hold-scan regression)"
  - "review attempt 5: PASS (plan revision 5) -> docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-05.md"
---

# Implementation Plan: Track 8 — Operation Substrate Projection, Installed-Workspace Surface Resolution, Verify-Workspace Containment, Hold-Aware Eligibility, and Deliberation Hygiene (`223-S` / `216-F`)

## Problem Frame

Seven P-021 deferred-scope-expansion stash entries (`04617213`, `13E449B2`, `7FAD9511`, `5939715B`, `D5BEB6E2`, `AD3ED956`, `FCC31BAB`) were deliberated in `docs/decisions/2026-10-28-track8-substrate-verification-and-hygiene-deliberation.md`:

1. **`04617213` (`high`, `bug`, deferred from `197-S`)**: `classifySingleSurface` in `internal/harnesssurfaces/surfaces.go` reads source templates (`templates/<spec.Template>`) exclusively from `TrustRootWorkspace` (`--workspace`). In a generated/installed target workspace that holds only installed output (`.github/` and `.gsd/`) and no engine `templates/` directory, `gsd harness resolve` fails with `UNRESOLVED` / `TEMPLATE_NOT_FOUND`. It must fall back to the global installation (`gsd_home` / `version.Home()`) or the `gsd-assets.zip` bundle when the template is absent under `--workspace` (without copying engine templates into targets).
2. **`13E449B2` (`high`, `task`, deferred from `186-S`)**: `RecordReviewResult` and `RecoverReviewRecording` (`internal/ops/reviewrecord.go`) are not registered in `internal/ops.DefaultRegistry()`, leaving installed target-workspace agents without a supported CLI (`gsd op`) or MCP (`gsd mcp`) surface to record or recover plan-review verdicts. Both must be registered with `MCP: true`, `.mcp.json` `mcpServers.gsd.tools` updated in lockstep per `046-DL` F7, and `templates/skills/plan-review/SKILL.md.tmpl` + `.github/skills/plan-review/SKILL.md` updated to document the invocation.
3. **`7FAD9511` (`high`, `bug`, deferred from `219-S`)**: `internal/verifyworkspace/verify.go` constructs `wsFile` and `stagePath` from manifest `artifacts[].path` and resolves template paths in `resolveSourceTemplate` without `filepath.IsLocal` or `ops.ResolveContainedPath` containment checks under `stagingRoot`, `wsAbs`, and `gsdHome`.
4. **`5939715B` (`high`, `task`, deferred from `224-S`)**: On the current Go codebase, `gsd verify-workspace --workspace . --json` reports `0` blockers and `0` warnings, except:
   - `schema_contracts.config` reports `observed_version: "1.2.0"` (`status: "known-legacy"`, `migration_proposals: ["upgrade-config-contract-1.2.0-to-1.3.0"]`), requiring `.gsd/config.yaml` `schema_version` to be upgraded to `"1.3.0"` (with `.gsd/harness-manifest.yaml` `config_hash` and `.gsd/config.yaml` checksum refreshed).
   - 12 dogfood self-install entries in `.gsd/harness-manifest.yaml` report `skipped` (`"template source could not be resolved deterministically"`) because `workspaceSourceTemplates` in `internal/verifyworkspace/verify.go` does not recognize the intentional dogfood self-install descriptive markers (`"workspace-discovery output"`, `"global agent definition"`, `"global instruction definition"`, `"global skill definition"`, `"global prompt definition"`).
5. **`D5BEB6E2` (`medium`, `bug`, deferred from `221-S`) + `AD3ED956` (`low`, `task`, deferred from `221-S`)**: `discoverLinkedDeliberations` in `internal/gates/shipment_closure.go` (called by `internal/shipmentclose` `RunClassifyOnly` via `gates.EvaluateShipmentCascadeEligibility` and `gates.PlanLinkedDeliberationDispositions`) inspects `custom_fields` keys `deliberation_id`, `source_deliberation`, `deliberations`, and `linked_deliberations`, omitting `custom_fields.source_deliberation_id`.
6. **`FCC31BAB` (`high`, `task`, deferred from `208-S`)**: Safety-critical holds on shipments, features, tasks, or stash entries must be machine-readable and consumed by `gsd gate dag-readiness` and `gsd gate pipeline-topology --phase pre_claim`, and `_orchestrator.agent.md(.tmpl)` + `_ship.agent.md(.tmpl)` must require an untruncated stash scan in Orchestrator Step 0 and Ship Step 0.5 before any eligibility judgement or claim.

## Requirements Trace

| Requirement | Source Stash / Deliberation | Target Unit |
|---|---|---|
| R1. `gsd harness resolve` (`classifySingleSurface` in `internal/harnesssurfaces/surfaces.go` and `internal/harnessread/reader.go`) falls back to `gsd_home` (`version.Home()`) or the `gsd-assets.zip` bundle when `templates/<spec.Template>` is absent under `--workspace`, preserving ledger recheck and `inputs_sha256` determinism | `04617213` | Unit 1 (`216.001-T`) |
| R2. Register `review_record-result` (`Namespace: "review"`, `Name: "record-result"`, `MCP: true`) and `review_recover-recording` (`Namespace: "review"`, `Name: "recover-recording"`, `MCP: true`) in `internal/ops` (`DefaultRegistry()` via `internal/cli/cli.go` `init()` and `internal/verifyworkspace/verify.go` `init()`), update `.mcp.json` (`mcpServers.gsd.tools`) in lockstep in the same unit so `TestOperationSubstrateActivationContract` passes immediately, and wire CLI (`gsd op`) and MCP (`gsd mcp`) handlers to `RecordReviewResult` and `RecoverReviewRecording` with full unit and CLI/MCP parity tests | `13E449B2` (Part A) | Unit 2 (`216.002-T`) |
| R3. Harden `internal/verifyworkspace/verify.go` manifest artifact path and template path handling with lexical/archive-entry validation (`filepath.IsLocal` + `io/fs.ValidPath` when `homeBundle != nil && homeBundle.IsZip()`, supporting `gsdHome` pointing directly to `gsd-assets.zip`) and `ops.ResolveContainedPath` directory containment under `stagingRoot`, `wsAbs`, and any directory-backed `gsdHome` (`homeBundle == nil || !homeBundle.IsZip()`), recording deterministic blockers (`unsafe-artifact-path` / `unsafe-template-path`) on traversal or symlink escape | `7FAD9511` | Unit 3 (`216.003-T`) |
| R4. Recognize intentional dogfood self-install descriptive `template` markers (`"workspace-discovery output"`, `"global agent definition"`, `"global instruction definition"`, `"global skill definition"`, `"global prompt definition"`) in `internal/verifyworkspace/verify.go` when `install_mode == "self-install"` (or in `workspaceSourceTemplates`) and add dogfood regression assertions in `internal/verifyworkspace` | `5939715B` (Go verifier) | Unit 3 (`216.003-T`) |
| R5. Update and verify `discoverLinkedDeliberations` (`internal/gates/shipment_closure.go`, consumed by `internal/shipmentclose`) to read `custom_fields.source_deliberation_id` in addition to `deliberation_id`, `source_deliberation`, `deliberations`, and `linked_deliberations`, with unit tests in `internal/gates` and `internal/shipmentclose` | `D5BEB6E2`, `AD3ED956` | Unit 3 (`216.003-T`) |
| R6. Implement machine-readable hold detection (`hold` / `on-hold` / `held` labels, `custom_fields.hold` / `custom_fields.on_hold`, `HOLD GATE` shipments, and untruncated active stash `HOLD:` clauses naming a live shipment or its manifest members) in `internal/gates` and wire into `gsd gate dag-readiness` and `gsd gate pipeline-topology --phase pre_claim` | `FCC31BAB` (Part A) | Unit 4 (`216.004-T`) |
| R7. Atomically update `templates/skills/plan-review/SKILL.md.tmpl` + `.github/skills/plan-review/SKILL.md`, `templates/agents/_orchestrator.agent.md.tmpl` + `.github/agents/_orchestrator.agent.md`, `templates/agents/_ship.agent.md.tmpl` + `.github/agents/_ship.agent.md`, upgrade `.gsd/config.yaml` `schema_version` to `"1.3.0"`, and refresh `.gsd/harness-manifest.yaml` checksums and `config_hash` in one atomic commit (verifying `.mcp.json` == `gsd op allowlist` read-only) | `13E449B2` (Part B), `FCC31BAB` (Part B), `5939715B` (Config & Manifest) | Unit 5 (`216.005-T`) |

## Implementation Units

### Unit 1 (`216.001-T`): `04617213` — Installed-Workspace Template Resolution in `internal/harnesssurfaces`

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first` (write failing installed-only workspace tests before modifying `reader.go` / `surfaces.go`)
* **Files Affected**:
  * `internal/harnessread/reader.go`
  * `internal/harnessread/reader_test.go`
  * `internal/harnesssurfaces/surfaces.go`
  * `internal/harnesssurfaces/surfaces_test.go`
* **Changes Required**:
  1. **`internal/harnessread/reader.go`**:
     - Add `TrustRootGSDHome TrustRoot = "gsd_home"` to the `TrustRoot` constants and accept `TrustRootGSDHome` in `ReadBytes`.
     - Add `OpenReaderWithHome(workspaceRoot, gsdHome string, limits *ReadLimits) (*Reader, error)` (while keeping `OpenReader(workspaceRoot string, limits *ReadLimits)` calling `OpenReaderWithHome(workspaceRoot, version.Home(), limits)` for backwards compatibility).
     - When `gsdHome != ""`, resolve `gsdHome` with `resolveRealPath(gsdHome)` and populate `roots[TrustRootGSDHome] = homeResolved`.
     - In `ReadBytes(TrustRootGSDHome, relativePath)`: if the on-disk file under `roots[TrustRootGSDHome]` returns `ErrPathNotFound`, check whether `gsd-assets.zip` exists inside `roots[TrustRootGSDHome]` (via `bundle.Open(rootPath)`), and if `b.Exists(displayPath)` is true, read the entry with `b.ReadFile(displayPath)` enforcing `MaxFileBytes` and `MaxTotalBytes` reservations identically to `readOpenFile`.
  2. **`internal/harnesssurfaces/surfaces.go`**:
     - Add `ResolveShipmentWithHome(workspaceRoot, gsdHome, shipmentID string, limits *harnessread.ReadLimits) (ResolutionResult, error)` (with `ResolveShipment(workspaceRoot, shipmentID string, limits *harnessread.ReadLimits)` delegating to `ResolveShipmentWithHome(workspaceRoot, version.Home(), shipmentID, limits)`).
     - In `classifySingleSurface`, read `fmt.Sprintf("%s/%s", templatesDir, spec.Template)` from `harnessread.TrustRootWorkspace` first ONLY when `filepath.Join(workspaceRoot, templatesDir)` exists (or try `TrustRootWorkspace` and, when `source.Error == harnessread.ErrPathNotFound` and `reader.HasRoot(harnessread.TrustRootGSDHome)`, omit the missing workspace probe from the ledger or fall back to `ledgeredRead(reader, ledger, harnessread.TrustRootGSDHome, fmt.Sprintf("%s/%s", templatesDir, spec.Template), StageTemplate, &sid)` so only the authoritative template read is recorded in `ledger` and `Usage().FilesClaimed` is not double-charged on fallback, or use `reader.HasWorkspaceTemplates()` to select `TrustRootWorkspace` vs `TrustRootGSDHome` before calling `ledgeredRead`). Selecting the root via `reader.TemplateTrustRoot(relPath)` (which returns `TrustRootWorkspace` when `<workspace>/<relPath>` exists on disk, and `TrustRootGSDHome` otherwise when `gsd_home` is configured) ensures exactly ONE `StageTemplate` ledger entry and ONE `filesClaimed` increment per surface!
  3. **Unit Tests (`internal/harnessread/reader_test.go`, `internal/harnesssurfaces/surfaces_test.go`)**:
     - Test `ResolveShipment` / `ResolveShipmentWithHome` on an installed-only target workspace (containing `.backlogit/`, `.gsd/harness-manifest.yaml`, and `.github/skills/harness-architect/SKILL.md`, with NO `templates/` directory in `--workspace`) where `gsd_home` provides `templates/skills/harness-architect/SKILL.md.tmpl` on disk -> returns `state: "HARNESS_READY"`, `reason_code: "ALL_SURFACES_PRESENT"`, `exit_code: 0`.
     - Test `ResolveShipmentWithHome` on an installed-only target workspace where `gsd_home` has no `templates/` directory on disk and provides `templates/skills/harness-architect/SKILL.md.tmpl` only inside `gsd-assets.zip` -> returns `state: "HARNESS_READY"`, `reason_code: "ALL_SURFACES_PRESENT"`, `exit_code: 0`.
     - Test that when the template is absent from both `--workspace` and `gsd_home`, `ResolveShipmentWithHome` still returns `UNRESOLVED` / `TEMPLATE_NOT_FOUND`.
* **Verification**:
  * `go test -v ./internal/harnessread/... ./internal/harnesssurfaces/...`

### Unit 2 (`216.002-T`): `13E449B2` (Part A — Go Registry & `.mcp.json` Lockstep) — Register `review_record-result` and `review_recover-recording` in `internal/ops` and Activate `.mcp.json` Allowlist

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/ops/reviewops.go` (new)
  * `internal/ops/reviewops_test.go` (new)
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
  * `internal/verifyworkspace/verify.go`
  * `.mcp.json`
* **Changes Required**:
  1. **`internal/ops/reviewops.go`**:
     - Define `ReviewRecordResultSpec() OperationSpec` (`Namespace: "review"`, `Name: "record-result"`, `MCP: true`, canonical name `"review_record-result"`):
       - Params:
         - `plan_path` (`ParamString`, required): workspace-relative path to the plan file.
         - `manifest_path` (`ParamString`, required): workspace-relative path to the review manifest file.
         - `artifact_path` (`ParamString`, required): workspace-relative path to the immutable review attempt artifact.
         - `artifact_body_file` (`ParamString`, optional): workspace-relative path to a contained regular file holding the attempt artifact markdown body (mutually exclusive with `artifact_body`).
         - `artifact_body` (`ParamString`, optional): inline markdown body for the attempt artifact (mutually exclusive with `artifact_body_file`).
         - `attempt` (`ParamInt`, required): 1-based attempt number.
         - `verdict` (`ParamString`, required): `"PASS"`, `"ADVISORY"`, or `"FAIL"`.
         - `plan_revision` (`ParamInt`, required): non-negative integer plan revision reviewed.
         - `dispatch_mode` (`ParamString`, optional): `"multi-agent"`, `"single-agent-declared-degradation"`, or `"same-model-declared-degradation"`, stored in `RosterExtras["dispatch_mode"]` when non-empty.
         - `workspace` (`ParamString`, optional): workspace directory (defaults to `"."`).
       - Handler validates that exactly one of `artifact_body_file` or `artifact_body` is provided (reading `artifact_body_file` via `ResolveContainedPath(ws, bodyFile)` + `ReadBoundedBytes`), calls `RecordReviewResult(ws, ReviewResult{...})`, and returns `OperationResult{Outcome: "RECORDED", OK: true, Code: "REVIEW_RESULT_RECORDED", Message: ..., Data: map[string]any{"manifest_path": ..., "artifact_path": ..., "plan_path": ..., "attempt": ..., "verdict": ..., "plan_revision": ...}}` on success, or `OperationResult{Outcome: "REFUSED", OK: false, Code: ..., Message: err.Error()}` on validation/recorder refusal.
     - Define `ReviewRecoverRecordingSpec() OperationSpec` (`Namespace: "review"`, `Name: "recover-recording"`, `MCP: true`, canonical name `"review_recover-recording"`):
       - Params:
         - `manifest_path` (`ParamString`, required): workspace-relative path to the review manifest file.
         - `workspace` (`ParamString`, optional): workspace directory (defaults to `"."`).
       - Handler calls `RecoverReviewRecording(ws, manifestPath)` and returns `OperationResult{Outcome: "RECOVERED", OK: true, Code: string(outcome), Message: ..., Data: map[string]any{"manifest_path": manifestPath, "recovery_outcome": string(outcome)}}` on success, or `OperationResult{Outcome: "REFUSED", OK: false, Code: "RECOVERY_FAILED", Message: err.Error()}` on error.
     - Define idempotent registration helper `RegisterReviewOperations(reg *Registry) error` that registers `ReviewRecordResultSpec()` and `ReviewRecoverRecordingSpec()` on `reg` (skipping if already registered on `reg`), without registering anything in an `internal/ops` `init()` so `ops.DefaultRegistry()` remains empty when `go test ./internal/ops` runs alone (`internal/ops/registry_test.go:252-258`).
  2. **`internal/ops/reviewops_test.go`**:
     - Keep all unit tests in `package ops` focused on `RegisterReviewOperations(NewRegistry())` against a **fresh `ops.NewRegistry()`** and direct `ReviewRecordResultSpec()` / `ReviewRecoverRecordingSpec()` handler validation (never mutating `ops.DefaultRegistry()`, preserving `TestDefaultRegistryIsStableAndEmpty` in `internal/ops/registry_test.go:252-258`).
  3. **`internal/cli/cli.go`, `internal/verifyworkspace/verify.go`, `.mcp.json`, and `internal/cli/cli_test.go` (Co-located Lockstep Registration & Allowlist Activation)**:
     - In `internal/cli/cli.go`'s `init()` AND in `internal/verifyworkspace/verify.go`'s `init()`, call `ops.RegisterReviewOperations(ops.DefaultRegistry())` (panicking on error; idempotent if already registered).
     - In `.mcp.json`, update `mcpServers.gsd.tools` from `["checkpoint_scan"]` to `["checkpoint_scan", "review_record-result", "review_recover-recording"]` **in the same Unit 2 task and commit** so `TestOperationSubstrateActivationContract` (`internal/verifyworkspace/operation_substrate_contract_test.go:211-212`) passes immediately at the end of Unit 2.
     - In `internal/cli/cli_test.go`, add a CLI integration test asserting that the populated production `ops.DefaultRegistry().ProjectionAllowlist()` (and `gsd op allowlist --json`) equals `[]string{"checkpoint_scan", "review_record-result", "review_recover-recording"}`.
* **Verification**:
  * `go test -v ./internal/ops/... ./internal/cli/... ./internal/verifyworkspace/... ./internal/checkpoint/...`

### Unit 3 (`216.003-T`): `7FAD9511`, `D5BEB6E2`, `AD3ED956` & `5939715B` (Go) — Harden `internal/verifyworkspace` Path Containment & Self-Install Alignment + Add `source_deliberation_id` to `discoverLinkedDeliberations`

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Dependencies**: `216.002-T` (Unit 2 already registers `ops.RegisterReviewOperations(ops.DefaultRegistry())` in `internal/verifyworkspace/verify.go` `init()`; sequencing Unit 3 after Unit 2 avoids concurrent edits to `internal/verifyworkspace/verify.go`)
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/verify_test.go`
  * `internal/gates/shipment_closure.go`
  * `internal/gates/gates_test.go`
  * `internal/shipmentclose/shipmentclose_test.go`
* **Changes Required**:
  1. **`internal/verifyworkspace/verify.go` (`7FAD9511` — Path Containment)**:
     - Using `"github.com/softwaresalt/GSD/internal/ops"` (already imported in `verify.go` by Unit 2), add `resolveContainedVerifyPath(root, relPath string) (string, error)` (`validateContainedWorkspacePath`) that checks `relPath != ""`, `!strings.ContainsRune(relPath, ':')`, `!strings.HasPrefix(relPath, "/")`, `!strings.HasPrefix(relPath, `\`)`, `filepath.IsLocal(filepath.FromSlash(relPath))`, and calls `ops.ResolveContainedPath(root, relPath)` (plus `os.Lstat` rejecting symlinks/reparse points on the leaf when it exists on disk).
     - In `VerifyWorkspaceMap` and `resolveSourceTemplate`:
       - Validate each manifest artifact's `relPath` against both `wsAbs` (`wsFile, wsErr := resolveContainedVerifyPath(wsAbs, relPath)`) and `stagingRoot` (`stagePath, stageErr := resolveContainedVerifyPath(stagingRoot, relPath)`). If either fails, append a blocker `map[string]any{"kind": "unsafe-artifact-path", "path": relPath, "message": ...}` to `blockers` and `continue` before any `os.Stat`, `os.ReadFile`, `os.MkdirAll`, or `os.WriteFile`.
       - Separate **archive-entry validation** (only when `homeBundle != nil && homeBundle.IsZip()`) from **filesystem directory containment** (whenever `homeBundle == nil || !homeBundle.IsZip()`, because `bundle.Open(gsdHome)` in `internal/bundle/bundle.go:95–105` also returns a non-nil directory-backed `*bundle.Bundle` with `IsZip() == false` whose `ReadFile` directly calls `os.ReadFile`):
         - First validate `tmplRel` lexically for all template paths (`strings.TrimSpace(tmplRel) != ""`, `!filepath.IsAbs(tmplRel)`, `filepath.VolumeName(tmplRel) == ""`, `filepath.IsLocal(filepath.FromSlash(tmplRel))`, and `io/fs.ValidPath(path.Join("templates", filepath.ToSlash(tmplRel)))` with no `..` or `\` segments); if lexical validation fails, record an `unsafe-template-path` blocker (`map[string]any{"kind": "unsafe-template-path", "path": tmplStr, "artifact": relPath, "message": ...}`) immediately without reading from either bundle or disk.
         - Only when `homeBundle != nil && homeBundle.IsZip()` (including when `gsdHome` is itself the path to `gsd-assets.zip` or a directory containing `gsd-assets.zip`), read `bundleRel := path.Join("templates", filepath.ToSlash(tmplRel))` via `homeBundle.ReadFile(bundleRel)` using that lexical/archive-entry validation without calling `ops.ResolveContainedPath(gsdHome, ...)`.
         - Whenever `homeBundle == nil || !homeBundle.IsZip()` (i.e. `gsdHome` is a source directory on disk, even when `bundle.Open(gsdHome)` returned a non-nil directory-backed `*bundle.Bundle`), validate filesystem containment via `validateContainedWorkspacePath(gsdHome, filepath.Join("templates", filepath.FromSlash(tmplRel)))` / `resolveContainedVerifyPath(homeAbs, ...)` (`ops.ResolveContainedPath`) **before** any read (whether via `homeBundle.ReadFile` or `os.ReadFile`), and for `mode == "workspace"` call `resolveContainedVerifyPath(wsAbs, relPath)`. If filesystem containment fails (including when a lexically valid template path under `<gsdHome>/templates/...` is a symlink escaping `gsdHome`), append an `unsafe-template-path` blocker to `blockers` and `continue`.
  2. **`internal/verifyworkspace/verify.go` (`5939715B` — Dogfood Self-Install Exemption)**:
     - Expand `workspaceSourceTemplates` in `internal/verifyworkspace/verify.go` to include the intentional dogfood self-install descriptive markers:
       - `"workspace-discovery output": true`
       - `"global agent definition": true`
       - `"global instruction definition": true`
       - `"global skill definition": true`
       - `"global prompt definition": true`
     - This ensures all 12 self-install artifacts in `.gsd/harness-manifest.yaml` resolve deterministically via `mode == "workspace"` (`skipped: 0`) when running `gsd verify-workspace --workspace . --json`.
  3. **`internal/gates/shipment_closure.go` (`D5BEB6E2` & `AD3ED956` — `source_deliberation_id` Discovery)**:
     - In `discoverLinkedDeliberations` (`internal/gates/shipment_closure.go:409`), update the `custom_fields` key list from:
       `[]string{"deliberation_id", "source_deliberation", "deliberations", "linked_deliberations"}`
       to:
       `[]string{"deliberation_id", "source_deliberation", "source_deliberation_id", "deliberations", "linked_deliberations"}`
       so both string and list values under `custom_fields.source_deliberation_id` on the shipment or any manifest member are discovered by `EvaluateShipmentCascadeEligibility`, `PlanLinkedDeliberationDispositions`, and `shipmentclose.RunClassifyOnly`.
  4. **Unit Tests (`internal/verifyworkspace/verify_test.go`, `internal/gates/gates_test.go`, `internal/shipmentclose/shipmentclose_test.go`)**:
     - Test `VerifyWorkspaceMap` with manifest artifact paths containing `../escape.md`, absolute paths, and symlinked parent directories under `wsAbs`, `stagingRoot`, and a directory `gsdHome` -> rejected with `unsafe-artifact-path` / `unsafe-template-path` blocker and zero writes outside `stagingRoot`.
     - Test both `homeBundle` modes in `internal/verifyworkspace/verify_test.go`:
       1. Passing a `gsd-assets.zip` filename itself as `gsdHome` (`homeBundle != nil && homeBundle.IsZip()`) -> valid bundled templates resolve cleanly via `homeBundle.ReadFile(bundleRel)` with zero `unsafe-template-path` blockers while a traversal template path (`../outside.tmpl`) is rejected as `unsafe-template-path`.
       2. Passing a directory-backed `gsdHome` (`homeBundle != nil && !homeBundle.IsZip()`, containing `templates/` and `schemas/` directories on disk so `bundle.Open(gsdHome)` returns a non-nil directory-backed `*bundle.Bundle`) where a lexically valid template path under `templates/` is a symlink pointing outside `gsdHome` -> rejected with an `unsafe-template-path` blocker before any file read occurs.
     - Test `VerifyWorkspaceMap` on the repository dogfood workspace (with a temporary staging dir) verifying `0` blockers, `0` strict schema blockers, `0` warnings, and `0` skipped entries.
     - Test `EvaluateShipmentCascadeEligibility`, `PlanLinkedDeliberationDispositions`, and `shipmentclose.RunClassifyOnly` when a shipment or feature/task member declares `custom_fields.source_deliberation_id: "046-DL"` -> `046-DL` is included in `LinkedDeliberationIDs` and `deliberation_plan.entries`.
* **Verification**:
  * `go test -v ./internal/verifyworkspace/... ./internal/gates/... ./internal/shipmentclose/...`

### Unit 4 (`216.004-T`): `FCC31BAB` (Part A — Go Gates) — Hold-Aware Eligibility in `dag-readiness` and `pipeline-topology` `pre_claim`

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/gates/holds.go` (new)
  * `internal/gates/holds_test.go` (new)
  * `internal/gates/topology.go`
  * `internal/cli/cli.go`
  * `internal/cli/topology_branch_test.go`
* **Changes Required**:
  1. **`internal/gates/holds.go`**:
     - Define token constants:
       - `TokenShipmentOnHold = "SHIPMENT_ON_HOLD"`
       - `TokenStashHoldScanUnavailable = "STASH_HOLD_SCAN_UNAVAILABLE"`
     - Define `HoldRecord struct { TargetID string; Source string; Reason string }` and `EvaluateWorkspaceHolds(workspace string) (map[string][]HoldRecord, error)`:
       - Inspect all queued backlog items in `<backlog_dir>/queue/*.md`:
         - If an item has label `"hold"`, `"on-hold"`, `"held"`, or `"hold:*"` (case-insensitive), or `custom_fields.hold` / `custom_fields.on_hold` set to `true` or a non-empty string (other than `"false"` / `"none"`), record a `HoldRecord` on that item's `ID`.
         - If a queued shipment's title begins with `"HOLD GATE"` (case-insensitive, e.g., `"HOLD GATE - 168-S ..."`), extract every shipment/feature/task ID (`\b\d+(?:\.\d+)*-(?:S|F|T|ST)\b`) referenced in its title or description (excluding its own ID) and record a `HoldRecord` on each referenced target ID (`Source: "hold_gate:" + shipmentID`), as well as on the `HOLD GATE` shipment itself.
       - Perform an untruncated scan of active entries (`status != "archived"`) in `<backlog_dir>/stash.jsonl` (using `ops.ResolveContainedPath` and bounded size check `<= 8 MiB`, failing closed with an error if `stash.jsonl` is a symlink, unreadable, invalid UTF-8, or malformed JSONL):
         - For each active stash entry whose text contains an explicit hold clause (`(?i)\bHOLD:\s*((?:[^\r\n;|.]|\.\d)+)` or `(?i)\bmust not be claimed\b` / `\bdo not claim\b` within a clause delimited only by newlines, `;`, `|`, or sentence-ending periods not followed by a digit `[0-9]`, so dotted task/subtask IDs such as `216.004-T` are preserved intact and never split at `.`), extract target IDs (`\b\d+(?:\.\d+)*-(?:S|F|T|ST)\b`) named in that hold clause.
         - For each extracted target ID that is currently **live in `queue/`** (skipping historical references to shipments/items already in `archive/` so resolved historical holds on archived items do not false-positive), record a `HoldRecord` (`Source: "stash:" + entryID`) on that target ID.
       - Apply **bidirectional hold propagation** across the queued hierarchy (`parent_id` edges and shipment `custom_fields.items` manifests):
         - **Upward propagation (member/child -> parent feature & covering shipment)**: if any child task/subtask or feature carries a `HoldRecord`, propagate that hold upward to its `parent_id` ancestors (`Source: "child:" + childID + " (" + rec.Source + ")"`) and to every queued shipment `S` whose manifest (`custom_fields.items`) contains that item or its parent feature (`Source: "member:" + memberID + " (" + rec.Source + ")"`), so `pre_claim` on `S` blocks with `SHIPMENT_ON_HOLD`.
         - **Downward propagation (container shipment & parent feature -> manifest members & descendant tasks/subtasks)**: if a queued shipment `S` carries a direct hold (via label, `custom_fields.hold`, `HOLD GATE`, or stash `HOLD:` clause), propagate that hold downward to every manifest member (`custom_fields.items`) of `S` (`Source: "shipment:" + shipmentID + " (" + rec.Source + ")"`); and if a feature or parent task `P` carries a direct or shipment-propagated hold, propagate that hold downward to all of its child/descendant tasks and subtasks whose `parent_id` resolves to `P` (`Source: "parent:" + parentID + " (" + rec.Source + ")"`).
  2. **`internal/cli/cli.go` (`runGatePipelineTopology` & `runGateDAGReadiness`) & `internal/gates/topology.go`**:
     - In `runGatePipelineTopology`: when `phase == "pre_claim"`, call `EvaluateWorkspaceHolds(workspace)` **independently of the `branch_ownership` verdict (`br.Status`)** — do NOT gate hold evaluation behind `if br.Status == "pass"` (because `runGatePipelineTopology` in `internal/cli/cli.go:859–878` can otherwise return `status: "pass"` for a `br.Status == "block"` when `--force` is supplied):
       - Even when `branch_ownership` returns `block` (e.g., `BRANCH_MISMATCH`) and `--force` is supplied, `EvaluateWorkspaceHolds(workspace)` still runs and appends its `hold_eligibility` check entry to `checks`.
       - If `EvaluateWorkspaceHolds` returns an error, block fail-closed with `TokenStashHoldScanUnavailable` (`status: "block"`, `exit_code: 1`, `token: "STASH_HOLD_SCAN_UNAVAILABLE"`, `checks: [..., {"name": "hold_eligibility", "status": "blocked", "token": "STASH_HOLD_SCAN_UNAVAILABLE", "message": err.Error()}]`). `STASH_HOLD_SCAN_UNAVAILABLE` (`HOLD_SCAN_UNAVAILABLE`) is an integrity error that `--force` **NEVER overrides** — if `--force` is passed when `EvaluateWorkspaceHolds` errors, `runGatePipelineTopology` refuses the override and returns `status: "block"`, `exit_code: 1`.
       - If `holds[shipment]` is non-empty, append `{"name": "hold_eligibility", "status": "blocked", "token": "SHIPMENT_ON_HOLD", "message": ...}` to `checks` and block with `TokenShipmentOnHold` (`status: "block"`, `exit_code: 1`), unless `--force` is passed with durable `AppendForceAudit` that explicitly records every overridden blocking check/token (`overridden_token` / `overridden_tokens`, including both `br.Token` and `SHIPMENT_ON_HOLD` when both `branch_ownership` and `hold_eligibility` were overridden).
     - In `SelectNextEligibleTasksWithHolds` / `runGateDAGReadiness`:
       - Call `EvaluateWorkspaceHolds(workspace)`. If an error occurs, report `status: "degraded"`, `degraded_reason: err.Error()`, `ready_set: []string{}`.
       - When filtering candidate tasks/subtasks for `ready_set` and `next_eligible`, check whether the candidate's own ID, its `parent_id` ancestor feature/task, or any covering queued shipment ID carries a `HoldRecord` (enforced both by downward propagation in `EvaluateWorkspaceHolds` and by explicit ancestor/container lookup in `SelectNextEligibleTasksWithHolds`). Exclude any held candidate from `ready_set` / `next_eligible`, add `hold:<source>` to `blocked_tasks[id]`, include `"held_items"` in the JSON payload, and if all otherwise-ready candidates are held, set `next_eligible: nil` and `next_eligible_reason: "held"`.
  3. **Unit Tests (`internal/gates/holds_test.go`, `internal/cli/topology_branch_test.go`)**:
     - Test holds from: (a) `labels: [hold]` on a container shipment (`9-S` / `223-S`) or parent feature (`216-F`) where individual tasks carry no direct hold (verifying downward propagation removes all member/child tasks from `ready_set` and `next_eligible`), (b) `custom_fields.hold: "awaiting deliberation"` on a manifest task (verifying upward propagation blocks `pre_claim` on the covering shipment with `SHIPMENT_ON_HOLD`), (c) `HOLD GATE` shipment in `queue/`, (d) a 5 KB active stash entry where `HOLD: shipment 9-S must not be claimed` appears at byte offset > 3.5 KB (proving untruncated scan and downward propagation to `9-S`'s tasks), and (e) a dotted task-only stash hold (`HOLD: task 216.004-T do not claim until deliberation. Follow-up note`) proving clause boundary extraction preserves `216.004-T` without splitting on the `.` between digits and propagates upward to `216-F` and `223-S`.
     - Verify `gsd gate pipeline-topology --mode agent --shipment 9-S --phase pre_claim --json` returns `status: "block"`, `exit_code: 1`, `token: "SHIPMENT_ON_HOLD"`.
     - Test a forced branch block (`BRANCH_MISMATCH` with `--force`) combined with: (i) an unavailable hold scan (`STASH_HOLD_SCAN_UNAVAILABLE`, e.g., corrupt `.backlogit/stash.jsonl`), proving hold evaluation runs even when `br.Status != "pass"` and `--force` still fails closed (`status: "block"`, `exit_code: 1`, `token: "STASH_HOLD_SCAN_UNAVAILABLE"`), and (ii) a held shipment (`SHIPMENT_ON_HOLD`) with `--force`, proving hold evaluation runs when `br.Status != "pass"` and the force-audit entry explicitly audits the hold override alongside the branch override.
     - Verify `gsd gate dag-readiness --workspace <ws> --json` excludes both directly held tasks and container-held tasks (held via covering shipment or parent feature) from `ready_set` and `next_eligible`, and reports `held_items`.
* **Verification**:
  * `go test -v ./internal/gates/... ./internal/cli/...`

### Unit 5 (`216.005-T`): `13E449B2` (Part B), `FCC31BAB` (Part B) & `5939715B` — Atomic Template, Mirror, `.gsd/config.yaml` (1.3.0), & `.gsd/harness-manifest.yaml` Activation

* **Harness Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Dependencies**: `216.002-T`, `216.003-T`, `216.004-T`
* **Execution Posture**: `atomic-activation` (D2 ACTIVATE commit — templates, mirrors, `.gsd/config.yaml`, and `.gsd/harness-manifest.yaml` checksums updated together)
* **Files Affected**:
  * `.gsd/config.yaml`
  * `templates/skills/plan-review/SKILL.md.tmpl`
  * `.github/skills/plan-review/SKILL.md`
  * `templates/agents/_orchestrator.agent.md.tmpl`
  * `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`.mcp.json` Allowlist Parity Check (Read-Only)**:
     - Verify `.mcp.json` `mcpServers.gsd.tools` (updated in Unit 2 in lockstep with `DefaultRegistry()` registration) equals `gsd op allowlist` (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`).
  2. **`templates/skills/plan-review/SKILL.md.tmpl` and `.github/skills/plan-review/SKILL.md`**:
     - In Step 5 item 1 (`Record via RecordReviewResult`), document the registered CLI and MCP invocations:
       `gsd op review record-result --plan-path <plan_path> --manifest-path <manifest_path> --artifact-path <artifact_path> --artifact-body-file <path> --attempt <n> --verdict <PASS|ADVISORY|FAIL> --plan-revision <rev> --dispatch-mode <mode> --json` (or MCP tool `review_record-result`) and `gsd op review recover-recording --manifest-path <manifest_path> --json` (or MCP tool `review_recover-recording`).
  3. **`templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md`**:
     - In Step 0 (`State Assessment`, item 2b / item 3), require an **untruncated stash & backlog hold scan** before any eligibility judgement or routing to Ship: every active stash entry in `.backlogit/stash.jsonl` (or `.backlog/stash.jsonl`) that references a candidate shipment, feature, or task ID must be read in full (never truncated at ~760 characters or 25 grep hits; if any stash read is truncated, fail closed as `HOLD_SCAN_UNKNOWN`), and any candidate with a `HOLD:` directive, `hold` label, `custom_fields.hold`, or `HOLD GATE` shipment is classified `INELIGIBLE: SHIPMENT_ON_HOLD`.
  4. **`templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md`**:
     - In Step 0.5 (`Shipment Intake` / `Work Intake`, before step 3a / step 3 `pre_claim` and before step 4 claim), require an **untruncated stash & backlog hold scan** across all active stash entries referencing the target `shipment_id`, its covering `feature_id`, or any manifest `task_id`: search full entry text for hold directives (`HOLD:`, `must not be claimed`, `do not claim`) and check for `hold` labels / `custom_fields.hold` / `HOLD GATE` shipments; if any stash read is truncated or any hold matches, halt fail-closed (`SHIPMENT_ON_HOLD` / `HOLD_SCAN_TRUNCATED`) before branch creation or shipment claim.
  5. **`.gsd/config.yaml`**:
     - Upgrade `schema_version: "1.2.0"` to `schema_version: "1.3.0"` (completing `upgrade-config-contract-1.2.0-to-1.3.0` from `5939715B`).
  6. **`.gsd/harness-manifest.yaml`**:
     - Refresh the LF-normalized SHA-256 checksums (`git cat-file -p :<path>`) for:
       - `.gsd/config.yaml` (both `artifacts[].checksum` and top-level `config_hash`)
       - `.github/skills/plan-review/SKILL.md`
       - `.github/agents/_orchestrator.agent.md`
       - `.github/agents/_ship.agent.md`
* **Verification**:
  * `go test -count=1 ./...`
  * `go run ./cmd/gsd op allowlist --json` (matches `.mcp.json` `mcpServers.gsd.tools`)
  * `go run ./cmd/gsd verify-workspace --workspace . --json` (exits 0 with `blockers: 0`, `strict_schema_blockers: 0`, `warnings: 0`, `skipped: 0`, `migration_proposals: 0`, and `schema_contracts.config.status == "current"` at `"1.3.0"`).

## Dependency Order

* **Wave 1 (Root Go Units — `harness-surface:harness-architect`)**:
  * `216.001-T` (Unit 1: `internal/harnessread` + `internal/harnesssurfaces` installed-workspace template fallback)
  * `216.002-T` (Unit 2: `internal/ops` `review_record-result` and `review_recover-recording` registration in `internal/cli/cli.go` `init()` and `internal/verifyworkspace/verify.go` `init()`, plus lockstep `.mcp.json` allowlist activation)
* **Wave 2 (Dependent Go Units — `harness-surface:harness-architect`, depend on `216.002-T`)**:
  * `216.003-T` (Unit 3: `internal/verifyworkspace` containment & self-install alignment + `internal/gates` `source_deliberation_id` discovery — depends on `216.002-T` because both touch `internal/verifyworkspace/verify.go` and `verify.go` `init()` calls `ops.RegisterReviewOperations` introduced in `216.002-T`)
  * `216.004-T` (Unit 4: `internal/gates` + `internal/cli` hold-aware eligibility in `dag-readiness` and `pipeline-topology` `pre_claim` — depends on `216.002-T` because both touch `internal/cli/cli.go`)
* **Wave 3 (Atomic Activation — `harness-surface:none`)**:
  * `216.005-T` (Unit 5: templates, mirrors, `.gsd/config.yaml` `1.3.0`, and `.gsd/harness-manifest.yaml` checksums — depends on `216.002-T`, `216.003-T`, `216.004-T`)

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — registers two new MCP-projected operations (`review_record-result`, `review_recover-recording`), adds `TrustRootGSDHome` fallback to `gsd harness resolve`, adds `SHIPMENT_ON_HOLD` to `gsd gate pipeline-topology --phase pre_claim` and `held_items` to `gsd gate dag-readiness`, and upgrades `.gsd/config.yaml` `schema_version` to `"1.3.0"`.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — hardens `internal/verifyworkspace/verify.go` against path traversal and symlink escapes under `wsAbs`, `stagingRoot`, and `gsdHome` (`7FAD9511`), and enforces safety-critical holds in `pre_claim` and `dag-readiness` (`FCC31BAB`).
* **migration, backfill, destructive data/config action, or irreversible step**: **present** — upgrades `.gsd/config.yaml` contract version from `1.2.0` to `1.3.0` (`5939715B`).
* **external integration, operator checkpoint, or external dependency**: **present** — updates `.mcp.json` `mcpServers.gsd.tools` allowlist in lockstep with `ops.DefaultRegistry().ProjectionAllowlist()`.
* **high runtime, rollout, or rollback risk**: **present** — touches manifest-tracked installed mirrors (`.github/skills/plan-review/SKILL.md`, `.github/agents/_orchestrator.agent.md`, `.github/agents/_ship.agent.md`, `.gsd/config.yaml`).

Requires plan hardening: yes

## Runtime Verification and Closure

* **Changed Runtime Surfaces**:
  * `runtime_surfaces.cli: true` (`gsd harness resolve`, `gsd op review record-result`, `gsd op review recover-recording`, `gsd mcp`, `gsd verify-workspace`, `gsd gate dag-readiness`, `gsd gate pipeline-topology`).
* **Runtime Verification Probes**:
  1. `go build -o gsd.exe ./cmd/gsd && .\gsd.exe --help` (exits 0).
  2. `.\gsd.exe op list --json` and `.\gsd.exe op allowlist --json` (exits 0; lists `review_record-result` and `review_recover-recording` matching `.mcp.json`).
  3. `.\gsd.exe verify-workspace --workspace . --json` (exits 0; `blockers: 0`, `warnings: 0`, `skipped: 0`, `migration_proposals: 0`, `schema_contracts.config.observed_version: "1.3.0"`).
  4. `.\gsd.exe gate dag-readiness --workspace . --json` (exits 0; includes `held_items`).
  5. `go test -count=1 ./...` (exits 0 across all packages).
* **Operational Closure Expectations**:
  * Post-merge closure artifact `docs/closure/223-S-216-F-post-merge-closure.md` with runtime command validator evidence, rollback procedure (`git revert -m 1 <merge_sha>`), and P-020 context compaction.

## Plan Hardening

### 1. Risk Triggers and Protected Invariants

* **Trigger 1 (`04617213` — Installed-Workspace Surface Resolution Determinism, Unit 1)**:
  * *Invariant P-SURF-1*: `classifySingleSurface` MUST record exactly one `StageTemplate` entry in `ledger` per surface whether the template is read from `TrustRootWorkspace` or `TrustRootGSDHome`, so `runRecheck` re-reads the same root and `computeInputsSHA256` remains deterministic.
  * *Invariant P-SURF-2*: Engine templates MUST NEVER be copied into target workspaces; fallback reads directly from `gsd_home/templates/` or `gsd_home/gsd-assets.zip`.
* **Trigger 2 (`13E449B2` — Operation Registry & MCP Projection Lockstep, Unit 2)**:
  * *Invariant P-OPS-1*: `ops.DefaultRegistry()` MUST remain empty when `go test ./internal/ops` runs in isolation (`internal/ops/registry_test.go:252-258`), while `ops.DefaultRegistry().ProjectionAllowlist()` in `internal/cli` and `internal/verifyworkspace` MUST equal `.mcp.json`'s `mcpServers.gsd.tools` immediately at the end of Unit 2 (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`) so `TestOperationSubstrateActivationContract` (`internal/verifyworkspace/operation_substrate_contract_test.go:211-212`) passes at the end of Unit 2 and every subsequent unit.
  * *Invariant P-OPS-2*: `review_record-result` MUST enforce `ops.ResolveContainedPath` on `plan_path`, `manifest_path`, `artifact_path`, and `artifact_body_file` (when supplied), and `TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces` MUST continue to pass with the exact 4-surface list.
* **Trigger 3 (`7FAD9511` & `5939715B` — Verify-Workspace Path Containment & Self-Install Contract, Unit 3)**:
  * *Invariant P-VER-1*: `VerifyWorkspaceMap` MUST validate every manifest `artifacts[].path` with `filepath.IsLocal` and `ops.ResolveContainedPath` against both `wsAbs` and `stagingRoot`, and every template path lexically (`filepath.IsLocal` and `io/fs.ValidPath(path.Join("templates", filepath.ToSlash(tmplRel)))`) first; the archive-only path (`homeBundle.ReadFile(bundleRel)` without `ops.ResolveContainedPath`) is taken **only when `homeBundle != nil && homeBundle.IsZip()`** (supporting `gsdHome` as the `gsd-assets.zip` filename itself), whereas whenever `homeBundle == nil || !homeBundle.IsZip()` (including when `bundle.Open(gsdHome)` returns a non-nil directory-backed `*bundle.Bundle`), `ops.ResolveContainedPath` MUST validate containment against `homeAbs` (or `wsAbs` for workspace-sourced templates) before any read.
  * *Invariant P-VER-2*: After Units 3 and 5, `gsd verify-workspace --workspace . --json` MUST report `blockers: 0`, `strict_schema_blockers: 0`, `warnings: 0`, `skipped: 0`, and `migration_proposals: 0`.
* **Trigger 4 (`FCC31BAB` — Hold-Aware Eligibility & Untruncated Stash Scan, Units 4 & 5)**:
  * *Invariant P-HOLD-1*: `EvaluateWorkspaceHolds` MUST read the full `.backlogit/stash.jsonl` (up to the 8 MiB safety bound, never truncating individual entries or stopping at 25 matches), preserve dotted task/subtask IDs (`216.004-T`) across `HOLD:` clause boundary extraction (`(?i)\bHOLD:\s*((?:[^\r\n;|.]|\.\d)+)`), run in `pre_claim` **independently of `br.Status`** (never skipped when `br.Status == "block"` with `--force`), and fail closed (`STASH_HOLD_SCAN_UNAVAILABLE`, which `--force` NEVER overrides) if `stash.jsonl` is a symlink, unreadable, or malformed.
  * *Invariant P-HOLD-2*: Historical stash entries whose `HOLD:` clause names only already-archived shipments/items (`archive/`) MUST NOT block active/queued shipments, whereas any active stash `HOLD:` clause or frontmatter `hold` label/`custom_fields.hold` naming a live queued shipment, feature, or task MUST propagate bidirectionally (upward from member/child to parent feature and covering shipment to block `pre_claim` with `SHIPMENT_ON_HOLD`, and downward from container shipment and parent feature to manifest members and descendant tasks/subtasks to exclude them from `dag-readiness` `ready_set` and `next_eligible`), and any permitted `--force` override of `SHIPMENT_ON_HOLD` MUST be explicitly audited in `AppendForceAudit` alongside any overridden branch token.
* **Trigger 5 (D2 Atomic Activation & Checksum Parity, Unit 5)**:
  * *Invariant P-ACT-1*: Unit 5 (`216.005-T`) carries `harness-surface:none`, touches zero Go files, and updates `.gsd/config.yaml`, templates, installed mirrors, and `.gsd/harness-manifest.yaml` checksums (`config_hash` + artifact checksums computed from LF-normalized staged blobs) in a single atomic commit.

### 2. Reinforced Instructions and Learnings Consulted

* `docs/compound/2026-10-10-read-full-stash-text-for-holds-before-eligibility-or-claim.md` — untruncated stash scan and gate-enforced hold eligibility.
* `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` — component-by-component containment via `ops.ResolveContainedPath`.
* `docs/compound/2026-10-28-review-authority-admission-pitfalls.md` — preserve 4-surface review-verdict consumer invariant and full manifest validation.
* `docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md` — D2 atomic template + mirror + manifest activation.

### 3. Risky Action Classification (`strict-safety`)

| ProposedAction | Target Surface | ActionRisk | Approval / Pre-Authorization | Rollback / Mitigation |
|---|---|---|---|---|
| `ExtendHarnessReadAndSurfaceResolver` | `internal/harnessread/reader.go`, `internal/harnesssurfaces/surfaces.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; unit tests cover workspace, `gsd_home`, and `gsd-assets.zip` bundle resolution |
| `RegisterReviewOperationsAndActivateMCPAllowlist` | `internal/ops/reviewops.go`, `internal/cli/cli.go`, `internal/verifyworkspace/verify.go`, `.mcp.json` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; CLI, MCP, and `TestOperationSubstrateActivationContract` tests verify exact schema and allowlist parity |
| `HardenVerifyWorkspaceAndDeliberationDiscovery` | `internal/verifyworkspace/verify.go`, `internal/gates/shipment_closure.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; traversal and dogfood self-install tests pin behavior |
| `AddHoldEligibilityToGates` | `internal/gates/holds.go`, `internal/gates/topology.go`, `internal/cli/cli.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert unit commit; unit tests verify hold detection and non-blocking of archived historical holds |
| `ActivateTemplatesMirrorsAndConfig130` | `.gsd/config.yaml`, `templates/**`, `.github/**`, `.gsd/harness-manifest.yaml` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | LF-normalized index-blob SHA-256 verification before commit; `git revert` restores all files atomically |

### 4. Added Verification, Rollback, Monitoring, and Operator-Checkpoint Detail

* **Pre-commit Index-Snapshot Verification (Unit 5)**: Stage modified files first, compute SHA-256 over `git cat-file -p :<path>` (LF-normalized index blob) for `.gsd/config.yaml`, `.github/skills/plan-review/SKILL.md`, `.github/agents/_orchestrator.agent.md`, and `.github/agents/_ship.agent.md`, update `.gsd/harness-manifest.yaml` (`config_hash` and `artifacts[].checksum`), stage `.gsd/harness-manifest.yaml`, and verify `go test ./...` and `gsd verify-workspace --workspace . --json` before committing.
* **Rollback Procedure**: Whole-shipment rollback via `git revert -m 1 <merge_commit_sha>`; per-unit rollback via `git revert <unit_commit_sha>`.
* **Unresolved Operator Decisions**: None.

## Plan Review

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* **Declared Degradation (P-012)**: `TOOL_DEGRADED: reviewer-subagent-dispatch — declared fallback: single-agent persona pass`
* **Manifest Authority**: `docs/reviews/2026-10-28-track8-substrate-verification-and-hygiene-plan-review.md` (`latest_attempt: 5`, `verdict: PASS`, `plan_revision: 5`)
* **Immutable Attempt Artifacts**:
  * Attempt 1 (`plan_revision: 1`): `docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-01.md`
  * Attempt 2 (`plan_revision: 2`): `docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-02.md`
  * Attempt 3 (`plan_revision: 3`): `docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-03.md`
  * Attempt 4 (`plan_revision: 4`): `docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-04.md`
  * Attempt 5 (`plan_revision: 5`): `docs/reviews/review-history/2026-10-28-track8-substrate-verification-and-hygiene-plan-review-attempt-05.md`
* **Plan Hardening Gate (P-006)**: Required (`Requires plan hardening: yes`) and satisfied (`## Plan Hardening` present with protected invariants P-SURF-1..P-ACT-1 and `strict-safety` `ProposedAction` / `ActionRisk` table).

### Persona Coverage

| Persona | Installed Identity File | Execution Mode | Findings | Verdict |
|---|---|---|---|---|
| **Constitution Reviewer** | `.github/agents/subagents/constitution-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Go Reviewer** | `.github/agents/subagents/correctness-reviewer.agent.md` | Inline persona pass | 0 open (`P3-1` + PR #48 Round 1–4 fixes verified) | PASS |
| **Scope Boundary Auditor** | `.github/agents/subagents/scope-boundary-auditor.agent.md` | Inline persona pass | 0 findings | PASS |
| **Learnings Researcher** | `.github/agents/subagents/learnings-researcher.agent.md` | Inline persona pass | 0 findings | PASS |
| **Architecture Strategist** | `.github/agents/subagents/architecture-strategist.agent.md` | Inline persona pass | 0 open (`PRRT_kwDOVWDC_s6xXVEY` & `PRRT_kwDOVWDC_s6xXVD8` fixes verified) | PASS |
| **Agent-Native Parity Reviewer** | `.github/agents/subagents/agent-native-parity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Security Lens Reviewer** | `.github/agents/subagents/security-lens-reviewer.agent.md` | Inline persona pass | 0 open (`P3-2` + PR #48 Round 1–4 Unit 3 & Unit 4 fixes verified) | PASS |
| **Template Integrity Reviewer** | `.github/agents/subagents/template-integrity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Schema-CLI-Docs Coupling Reviewer** | `.github/agents/subagents/schema-cli-docs-coupling-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |

### Findings by Severity

* **P0 / P1 / P2**: None (0 open).
* **Remediated in Revision 5 (PR #48 Round-4 Copilot Review Threads)**:
  * **`PRRT_kwDOVWDC_s6xXru9` (Unit 3 `216.003-T` — Select Archive-Only Path with `homeBundle != nil && homeBundle.IsZip()` and Validate Containment Before Directory-Backed Bundle Reads)**: Because `bundle.Open(gsdHome)` (`internal/bundle/bundle.go:95–105`) also returns a non-nil `*bundle.Bundle` with `IsZip() == false` for a source directory whose `ReadFile` directly calls `os.ReadFile`, Unit 3 now selects the archive-only path (`homeBundle.ReadFile(bundleRel)` without `ops.ResolveContainedPath`) strictly when `homeBundle != nil && homeBundle.IsZip()`, validates filesystem containment via `ops.ResolveContainedPath` before every read whenever `homeBundle == nil || !homeBundle.IsZip()`, and requires both zip-backed and directory-backed symlink regression tests in `internal/verifyworkspace/verify_test.go`.
  * **`PRRT_kwDOVWDC_s6xXrvP` (Unit 4 `216.004-T` — Evaluate Holds Independently of `br.Status` in `pre_claim`, Refuse `--force` on `STASH_HOLD_SCAN_UNAVAILABLE`, and Audit Hold Overrides)**: Removed the `br.Status == "pass"` precondition on `EvaluateWorkspaceHolds(workspace)` in `runGatePipelineTopology` (`pre_claim`) so a forced branch `block` (`BRANCH_MISMATCH` with `--force`) never skips hold detection or unreadable-stash refusal (`STASH_HOLD_SCAN_UNAVAILABLE` is never overridden by `--force`), explicitly records all overridden tokens (`BRANCH_MISMATCH` and `SHIPMENT_ON_HOLD`) in `AppendForceAudit`, and requires a regression test combining a forced branch block with `STASH_HOLD_SCAN_UNAVAILABLE` and with `SHIPMENT_ON_HOLD`.
* **Remediated in Revision 4 (PR #48 Round-3 Copilot Review Thread)**:
  * **`PRRT_kwDOVWDC_s6xXhxO` (Unit 3 `216.003-T` — Separate Archive-Entry Validation from Filesystem Directory Containment when `gsdHome` is `gsd-assets.zip`)**: Separated lexical archive-entry validation (`strings.TrimSpace(tmplRel) != ""`, `!filepath.IsAbs(tmplRel)`, `filepath.VolumeName(tmplRel) == ""`, `filepath.IsLocal(filepath.FromSlash(tmplRel))`, and `io/fs.ValidPath(path.Join("templates", filepath.ToSlash(tmplRel)))` with no `..` or `\` segments) when reading `bundleRel` via `homeBundle.ReadFile(bundleRel)` from `ops.ResolveContainedPath` filesystem directory containment (invoked only when resolving on-disk template files under a directory `gsdHome` or workspace root `wsAbs`), and added a required regression test in `internal/verifyworkspace/verify_test.go` passing the `gsd-assets.zip` filename itself as `gsdHome`.
* **Remediated in Revision 3 (PR #48 Round-2 Copilot Review Threads)**:
  * **`PRRT_kwDOVWDC_s6xXVEY` (Units 2, 3, & 5 — `TestOperationSubstrateActivationContract` Lockstep)**: Co-located `ops.RegisterReviewOperations(ops.DefaultRegistry())` in `internal/cli/cli.go`'s `init()` and `internal/verifyworkspace/verify.go`'s `init()` with updating `.mcp.json` (`mcpServers.gsd.tools`) to `["checkpoint_scan", "review_record-result", "review_recover-recording"]` in Unit 2 (`216.002-T`), and removed `.mcp.json` from Unit 5 (`216.005-T`)'s file budget so `TestOperationSubstrateActivationContract` (`internal/verifyworkspace/operation_substrate_contract_test.go:211-212`) passes immediately at the end of Unit 2 and every subsequent unit.
  * **`PRRT_kwDOVWDC_s6xXVD8` (Unit 3 `216.003-T` Dependency on Unit 2 `216.002-T`)**: Removed `ops.RegisterReviewOperations` from Unit 3's scope (now completed in Unit 2) and added `216.002-T` as an explicit `blocks` dependency of `216.003-T` (`216.002-T -> 216.003-T`) in both backlogit and the plan's Dependency Order section so Unit 3 never runs before Unit 2 or conflicts on `internal/verifyworkspace/verify.go`.
* **Remediated in Revision 2 (PR #48 Round-1 Copilot Review Threads)**:
  * **`PRRT_kwDOVWDC_s6xXHrL` (Unit 2 `216.002-T`)**: Kept `internal/ops/reviewops_test.go` focused on `RegisterReviewOperations(NewRegistry())` against a fresh registry so `ops.DefaultRegistry()` remains empty when `go test ./internal/ops` runs alone (`internal/ops/registry_test.go:252-258`), and moved the populated `ops.DefaultRegistry().ProjectionAllowlist()` assertion (`checkpoint_scan`, `review_record-result`, `review_recover-recording`) to `internal/cli/cli_test.go`.
  * **`PRRT_kwDOVWDC_s6xXHq7` (Unit 4 `216.004-T`)**: Replaced the naive `[^\n.|]+` clause regex with `(?i)\bHOLD:\s*((?:[^\r\n;|.]|\.\d)+)` so periods inside dotted task/subtask IDs (`216.004-T`) are preserved, and added a required regression test for `HOLD: task 216.004-T do not claim until deliberation`.
  * **`PRRT_kwDOVWDC_s6xXHqg` (Unit 4 `216.004-T`)**: Specified bidirectional hold propagation (upward from member/child to parent feature and covering shipment; downward from container shipment and parent feature to manifest members and descendant tasks/subtasks) and ancestor/container hold checks in `SelectNextEligibleTasksWithHolds` / `dag-readiness`, plus a required regression test proving a container-only hold on a shipment (`223-S` / `9-S`) or feature (`216-F`) removes its tasks from `ready_set` and `next_eligible`.
* **P3 (Advisory, Revision 1 — Already Incorporated)**:
  * **`P3-1` (Go Reviewer — Unit 1 `internal/harnesssurfaces/surfaces.go`)**: When selecting between `TrustRootWorkspace` and `TrustRootGSDHome` for `StageTemplate`, select the trust root before calling `ledgeredRead` so that an installed-only workspace does not record a failed `TrustRootWorkspace` read in `ledger` or consume two `filesClaimed` slots for a single surface template. (Already incorporated into Unit 1's specification.)
  * **`P3-2` (Security Lens Reviewer — Unit 4 `internal/gates/holds.go`)**: When scanning `.backlogit/stash.jsonl` for `HOLD:` clauses, verify that the target ID referenced in the hold clause corresponds to a live item in `queue/` (or a manifest member of a live shipment in `queue/`) so historical hold clauses on already-archived shipments (such as `3FC709F9` on archived `208-S`) do not block unrelated live work, while any hold naming a live queued shipment/feature/task blocks fail-closed. (Already incorporated into Unit 4's specification.)
* **Runtime Verification & Operational Closure**: Plan-level runtime verification probes and operational closure expectations are specified above; execution is **pending Ship's implementation and closure of `223-S`**.
