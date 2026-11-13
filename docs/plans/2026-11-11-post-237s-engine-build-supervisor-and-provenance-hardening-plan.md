---
title: "Post-237-S Engine Compatibility Propagation, Independent YAML Layer Decoding, Reference Build Boundary, Windows Supervisor Hardening, and Provenance Disposition"
description: "Implementation plan for Feature 231-F / Shipment 238-S harvesting deferred-scope-expansion stash entries 5C1888FB, 5A8ADF7B, 3420320E, ECFEEEBB, 65683A87, A20B041A, 264A3836, 28320D0E, 45CCBF59, and 399B5BEE."
doc_type: guide
source: docs/plans/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan.md
date: "2026-11-11"
plan_id: "post-237s-engine-build-supervisor-and-provenance-hardening"
artifact_version: 1
revision: 1
plan_revision: 1
plan_review_cycles: 0
status: "draft"
requires_plan_hardening: "yes"
feature_id: "231-F"
shipment_id: "238-S"
stash_entries:
  - "5C1888FB"
  - "5A8ADF7B"
  - "3420320E"
  - "ECFEEEBB"
  - "65683A87"
  - "A20B041A"
  - "264A3836"
  - "28320D0E"
  - "45CCBF59"
  - "399B5BEE"
compound_refs:
  - "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
  - "docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md"
  - "docs/compound/2026-10-16-cascade-close-killed-mid-run-leaves-invoking-record-and-stale-lock.md"
  - "docs/compound/2026-10-19-cascade-close-never-started-under-host-load.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from stash entries 5C1888FB, 5A8ADF7B, 3420320E, ECFEEEBB, 65683A87, A20B041A, 264A3836, 28320D0E, 45CCBF59, and 399B5BEE and deliberation docs/decisions/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-deliberation.md"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan-review.md"
review_manifest: docs/reviews/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan-review.md
---

# Implementation Plan: Post-237-S Engine Compatibility Propagation, Independent YAML Layer Decoding, Reference Build Boundary, Windows Supervisor Hardening, and Provenance Disposition

## Problem Frame

This plan implements Feature `231-F` / Shipment `238-S`, harvesting ten `DEFERRED SCOPE EXPANSION` stash entries (`5C1888FB`, `5A8ADF7B`, `3420320E`, `ECFEEEBB`, `65683A87`, `A20B041A`, `264A3836`, `28320D0E`, `45CCBF59`, and `399B5BEE`) deliberated in `docs/decisions/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-deliberation.md`:

1. **Independent Flat and Nested YAML Layer Decoding in `LoadWorkspaceEngineCompatibility` (`5A8ADF7B`)**:
   - `LoadWorkspaceEngineCompatibility` (`internal/gates/engine_registry.go:346-358`) unmarshals `.gsd/config.yaml`'s flat `backlog` fields (`verified_cascade_minor_lines`, `verified_minor_lines`, `behaviors`) and nested `backlog.engine_compatibility` in one `yaml.Unmarshal(data, &config)` call. A malformed nested `backlog.engine_compatibility` block causes `yaml.Unmarshal` to fail for the whole struct and skip applying a valid flat restriction (or vice versa).
2. **Explicit Target Workspace Propagation in `verifyworkspace` and `shipmentclose` Consumers (`5C1888FB`)**:
   - `checkBacklogitEngineCompatibility` in `internal/verifyworkspace/verify.go:2309` and `probeEngineSemantics` in `internal/shipmentclose/workflow.go:139` call the unbound `EvaluateEngineRegistryCompatibility` and `AssessCascadeEngineSemantics` (`workspaceRoot == ""`), allowing target workspace `B` to inherit caller workspace `A`'s engine compatibility configuration.
3. **Separating Manifest Member Snapshots from Protected Out-of-Scope Observation-Set Snapshots in `buildPreClose` (`65683A87`)**:
   - `buildPreClose` (`internal/shipmentclose/workflow.go:160`) populates `pre_close.observation_set` with `snapshotMaps(memberSnaps)` (the manifest members that `safe-close` transitions), rather than recording manifest member snapshots under `pre_close.manifest_members` and reserving `pre_close.observation_set` strictly for protected out-of-closure-scope artifacts.
4. **Windows `shipment-close` Supervisor Liveness, Registered-Handle Termination, and Test-Binary Cleanup (`ECFEEEBB`)**:
   - `isProcessAlivePlatform` (`internal/shipmentclose/liveness_windows.go`) spawns `tasklist.exe` on every 10ms poll tick during supervisor handshakes; `terminateSupervisor` (`internal/shipmentclose/supervisor.go:363`) falls through to `!IsProcessAlive(pid)` after `trackSupervisorProcess`'s `cmd.Wait()` removes the registered handle; and `startHelperProcess` (`supervisor_test.go`) plus `TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes` (`workflow_test.go`) allow child `shipmentclose.test.exe` processes to outlive test completion and trigger Windows `Access is denied` errors during test-binary cleanup.
5. **Repository-Wide Go Build/Test & Test-Graph `references/` Module Boundary Exclusion (`3420320E`)**:
   - When `references/awesome-copilot` is initialized, `cookbook/copilot-sdk/go/recipe` exposes `.go` files with an undeclared `github.com/github/copilot-sdk/go` import, breaking `go build ./...` and `go test ./...` at the repository root, while `internal/testgraph/testgraph.go` also lacks `references` and nested `go.mod` boundary exclusions.
6. **Workspace `golangci-lint` Configuration & Go Export-Data v5 Compatibility (`A20B041A`)**:
   - The repository lacks a root `.golangci.yml` v2 configuration excluding `references/` and documenting the Go compiler export-data version 5 alignment (`GOTOOLCHAIN` / matching Go compiler build) when the host's `golangci-lint` binary lags the active Go toolchain.
7. **Historical `237-S` / `230-F` Planning, Review, Memory, and Checkpoint Provenance Reconciliation (`264A3836`, `28320D0E`, `45CCBF59`, `399B5BEE`)**:
   - Stage-owned planning (`264A3836`, `28320D0E`), deliberation (`28320D0E`, `45CCBF59`), review (`28320D0E`, `45CCBF59`), and Stage memory redirect (`28320D0E`) files are reconciled by Stage during this session, and a dedicated `harness-surface:none` docs-route task (`231.007-T`) publishes the durable provenance and resolving-replacement disposition record `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md` for resolved checkpoint `checkpoint-20261111-045849.json` (`399B5BEE`) and attests all four provenance/data-currency closures.

### P-021 Source References Carried Forward

| Stash ID | Kind / Priority | Originating Task | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Source Ref |
|---|---|---|---|---|---|---|
| `5C1888FB` | `bug` / `high` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 in PR #85) | `N/A` (local review finding) |
| `5A8ADF7B` | `bug` / `medium` | `230.004-T` | `230-F` | `237-S` | `#85` | Review `5855421074` (PR #85 Round 3 body-only finding) |
| `3420320E` | `bug` / `high` | `228.001-T` | `228-F` | `235-S` | `N/A` (`235-S` superseded by `236-S`) | `N/A` (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`; threadless local build failure) |
| `ECFEEEBB` | `bug` / `high` | `228.001-T` | `228-F` | `235-S` | `N/A` (`235-S` superseded by `236-S`) | `N/A` (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`; threadless local test failure) |
| `65683A87` | `bug` / `medium` | `N/A (post-merge closure)` | `226-F` | `233-S` | `#80` | `PRRT_kwDOVWDC_s61pzWu` |
| `A20B041A` | `task` / `low` | `230.001-T` | `230-F` | `237-S` | `N/A` (delivered in PR #84; `.backlogit/logs/230.001-T.jsonl`) | `N/A` (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`; threadless local tooling limitation) |
| `264A3836` | `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |
| `28320D0E` | `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |
| `45CCBF59` | `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |
| `399B5BEE` | `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |

### Requires Plan Hardening (P-006)

`Requires plan hardening: yes` — This plan spans 4 internal Go packages (`internal/gates`, `internal/verifyworkspace`, `internal/shipmentclose`, `internal/testgraph`), a repository module boundary (`references/go.mod`), workspace linter configuration (`.golangci.yml`), and historical provenance documentation (`docs/closure/`). Hardening is embedded in the `## Plan Hardening (P-006)` section below.

---

## Requirements Trace

| Req ID | Source Stash | Target Implementation Action | Implementing Unit |
|---|---|---|---|
| `R-YL-1` | `5A8ADF7B` | Decode flat `backlog` (`verified_cascade_minor_lines`, `verified_minor_lines`, `behaviors`) and nested `backlog.engine_compatibility` YAML layers independently via `yaml.Node` per-layer decoding in `LoadWorkspaceEngineCompatibility` (`internal/gates/engine_registry.go`) so a malformed nested `backlog.engine_compatibility` block never discards a valid flat restriction (and vice versa), while keeping each individual layer atomic. | `231.001-T` (`U1`) |
| `R-VW-EC` | `5C1888FB` (part 1) | Propagate `wsAbs` into `checkBacklogitEngineCompatibility(wsAbs)` in `internal/verifyworkspace/verify.go` (`EvaluateEngineRegistryCompatibilityForWorkspace(workspacePath, ver, commit, "cli")`) and format unverified-engine warning messages with the workspace's resolved cascade minor lines instead of `gates.VerifiedCascadeEngineMinorLines`. | `231.002-T` (`U2`) |
| `R-SC-EC` | `5C1888FB` (part 2) | Propagate `workspaceRoot` / `opts.Workspace` into `probeEngineSemantics(workspaceRoot, binaryPath)` (`AssessCascadeEngineSemanticsForWorkspace(workspaceRoot, "cli", "cli", version, commit)`) across `RunClassifyOnly` and `RunCascadeClose` (initial probe and pre-invocation re-probe) in `internal/shipmentclose/workflow.go`. | `231.003-T` (`U3`) |
| `R-SC-OB` | `65683A87` | Separate manifest member snapshots (`pre_close.manifest_members`) from protected out-of-closure-scope artifact snapshots (`pre_close.observation_set`) in `buildPreClose` (`internal/shipmentclose/workflow.go:160`) via `captureProtectedObservationSnapshots`, ensuring `pre_close.observation_set` excludes `shipment_id` and all `manifest_item_ids`. | `231.003-T` (`U3`) |
| `R-SC-WIN` | `ECFEEEBB` | Harden Windows process liveness in `internal/shipmentclose/liveness_windows.go` (using `syscall.OpenProcess` + `syscall.GetExitCodeProcess` after verifying `tasklist` resolution, with `tasklist.exe` fallback on `ERROR_ACCESS_DENIED`), fix `terminateSupervisor` (`internal/shipmentclose/supervisor.go`) so tracked handles reaped by `trackSupervisorProcess` do not fall through to `!IsProcessAlive(pid)`, and ensure `startHelperProcess` (`supervisor_test.go`) and `TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes` (`workflow_test.go`) deterministically kill and reap helper/grandchild test-binary processes before test cleanup completes. | `231.003-T` (`U3`), `231.004-T` (`U4`) |
| `R-REF-MOD` | `3420320E` | Add `references/go.mod` (`module github.com/softwaresalt/GSD/references`, `go 1.24.0`) to establish a Go module boundary at `references/` without mutating any foreign submodule worktree, and exclude `references` + nested `go.mod` directories in `internal/testgraph/testgraph.go`. | `231.005-T` (`U5`) |
| `R-LINT-CFG` | `A20B041A` | Add root `.golangci.yml` (`version: "2"`, `run.modules-download-mode: readonly`, `references/` path exclusion, and documented Go export-data v5 / `GOTOOLCHAIN` alignment) with hermetic config validation in `internal/gates/golangci_config_test.go`. | `231.006-T` (`U6`) |
| `R-PROV-237` | `264A3836`, `28320D0E`, `45CCBF59`, `399B5BEE` | Reconcile `230-F` Stage-owned plan/deliberation/review/memory summaries and publish `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md` documenting the local-only pre-U4 safe-close evidence and committed post-U4 resolving replacements for `checkpoint-20261111-045849.json` without rewriting the historical checkpoint JSON. | Stage session + `231.007-T` (`U7`) |

---

## Implementation Units

Every unit below obeys the **2-Hour Rule** (≤3 files, <5 functions, <4 test scenarios per task) and **Width Isolation**.

### Unit 1 (`231.001-T`): Independent Flat and Nested YAML Layer Decoding in `LoadWorkspaceEngineCompatibility`

* **Covers**: `R-YL-1` (`5A8ADF7B`)
* **Dependencies**: `231.005-T` (`references/go.mod` module-boundary bootstrap precedes `U1` so `go build ./...` succeeds during `U1` harness verification when `references/awesome-copilot` is initialized)
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  * `internal/gates/engine_registry.go`
  * `internal/gates/engine_registry_test.go`
* **Functions Modified / Added (2 functions in `internal/gates/engine_registry.go`)**:
  1. `decodeEngineCompatibilityLayer(node *yaml.Node) (engineCompatibilityYAML, bool)`:
     - Resolves `yaml.AliasNode` chains with cycle detection on the layer mapping node and on each `verified_cascade_minor_lines`, `verified_minor_lines`, and `behaviors` field node.
     - Requires the layer root (when present and non-null) to be a `yaml.MappingNode`, rejecting unknown/malformed field types atomically for that single layer (`return engineCompatibilityYAML{}, false`) so a malformed field inside a layer never partially applies that layer.
  2. `LoadWorkspaceEngineCompatibility(workspaceRoot string) ([]string, map[string][]string)`:
     - Unmarshals `config.yaml`'s `backlog` mapping into a struct whose flat fields (`verified_cascade_minor_lines`, `verified_minor_lines`, `behaviors`) and nested `engine_compatibility` field are captured as independent `yaml.Node` subtrees.
     - Evaluates and applies the flat `backlog` layer (`decodeEngineCompatibilityLayer` over the flat `backlog` fields) independently of the nested `backlog.engine_compatibility` node (`decodeEngineCompatibilityLayer(&config.Backlog.Compatibility)`), and then independently evaluates `backlog-registry.yaml`'s `engine_compatibility` node.
     - Ensures that when `backlog` declares a valid flat restriction (e.g., `verified_cascade_minor_lines: []` or `verified_minor_lines: ["1.11"]`) AND `backlog.engine_compatibility` is malformed (e.g., `engine_compatibility: "bad"` or `engine_compatibility.verified_minor_lines: "bad"` or `engine_compatibility.behaviors: "bad"`), the valid flat restriction remains in effect while only the malformed nested layer is ignored (and vice versa).
* **TDD Verification Scenarios (`internal/gates/engine_registry_test.go`, 2 scenarios)**:
  1. `TestEngineRegistry_MalformedNestedBlockPreservesValidFlatRestriction`: Verifies that when `.gsd/config.yaml` sets a valid flat restriction (`backlog.verified_cascade_minor_lines: []` or `backlog.verified_minor_lines: ["1.11"]`) alongside a malformed nested `backlog.engine_compatibility` block (scalar `engine_compatibility: "invalid"`, non-sequence `engine_compatibility.verified_minor_lines: 42`, non-sequence `engine_compatibility.verified_cascade_minor_lines: {bad: 1}`, or cyclic/malformed `engine_compatibility.behaviors`), `LoadWorkspaceEngineCompatibility`, `AssessCascadeEngineSemanticsForWorkspace`, and `EvaluateEngineRegistryCompatibilityForWorkspace` preserve the flat restriction and do not revert to the broader compiled defaults.
  2. `TestEngineRegistry_MalformedFlatFieldPreservesValidNestedLayer`: Verifies that when a flat `backlog` field is malformed (e.g. `backlog.verified_cascade_minor_lines: "not-a-list"`) while nested `backlog.engine_compatibility` is valid (e.g. restricting `verified_cascade_minor_lines: ["1.11"]`), the flat layer is rejected atomically and the valid nested `backlog.engine_compatibility` layer is still applied.

### Unit 2 (`231.002-T`): Propagate Explicit Target Workspace into `verify-workspace` Engine Compatibility Assessment

* **Covers**: `R-VW-EC` (`5C1888FB` part 1)
* **Dependencies**: `231.001-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/verify_test.go`
* **Functions Modified (2 functions in `internal/verifyworkspace/verify.go`)**:
  1. `checkBacklogitEngineCompatibility(workspacePath string) (map[string]any, []map[string]any)`:
     - Calls `gates.EvaluateEngineRegistryCompatibilityForWorkspace(workspacePath, ver, commit, "cli")` instead of the unbound `gates.EvaluateEngineRegistryCompatibility(ver, commit, "cli")`.
     - Resolves `cascadeLines, _ := gates.LoadWorkspaceEngineCompatibility(workspacePath)` and formats the `backlogit-engine-version-unverified` warning message using `strings.Join(cascadeLines, ", ")` instead of the compiled slice `gates.VerifiedCascadeEngineMinorLines`.
  2. `VerifyWorkspaceMap(workspacePath, gsdHome, stagingDir string)`:
     - Passes `wsAbs` to `checkBacklogitEngineCompatibility(wsAbs)` at line 2241.
* **TDD Verification Scenarios (`internal/verifyworkspace/verify_test.go`, 2 scenarios)**:
  1. `TestVerifyWorkspace_EngineCompatibilityUsesTargetWorkspaceNotCallerEnv`: Sets `GSD_WORKSPACE` (and cwd) to caller workspace `A` (which authorizes `1.14` in `.gsd/config.yaml`) while running `VerifyWorkspaceMap` against target workspace `B` (which restricts `verified_minor_lines: ["1.11", "1.12"]`, or vice versa where `A` restricts to `["1.11"]` and `B` authorizes `["1.11", "1.12", "1.13", "1.14"]`) with a stubbed `1.14.0` backlogit version probe; verifies `targeted_checks["backlogit_engine_compatibility"]` and `warnings` reflect target workspace `B`'s YAML exclusively and never inherit caller workspace `A`.
  2. `TestVerifyWorkspace_UnverifiedEngineWarningReportsWorkspaceMinorLines`: Verifies that when target workspace `B` configures custom `verified_cascade_minor_lines: ["1.11", "1.12", "1.13"]` and probes an unverified `1.15.0` binary, the `backlogit-engine-version-unverified` warning lists `1.11, 1.12, 1.13` rather than only the compiled `1.11, 1.12`.

### Unit 3 (`231.003-T`): `shipmentclose` Target Workspace Engine Compatibility Propagation, `buildPreClose` Observation-Set Separation, and Subprocess Test Grandchild Cleanup

* **Covers**: `R-SC-EC` (`5C1888FB` part 2), `R-SC-OB` (`65683A87`), `R-SC-WIN` (`ECFEEEBB` grandchild cleanup in `workflow_test.go`)
* **Dependencies**: `231.001-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: M`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/shipmentclose_test.go`
  * `internal/shipmentclose/workflow_test.go`
* **Functions Modified / Added (3 functions in `internal/shipmentclose/workflow.go`)**:
  1. `probeEngineSemantics(workspaceRoot, binaryPath string) (gates.EngineSemanticsDecision, time.Duration, error)`:
     - Calls `gates.AssessCascadeEngineSemanticsForWorkspace(workspaceRoot, "cli", "cli", version, commit)` instead of `gates.AssessCascadeEngineSemantics("cli", "cli", version, commit)`.
     - Wired with `workspaceRoot` in `RunClassifyOnly` (line 330) and `opts.Workspace` in `RunCascadeClose` (initial probe at line 642 and pre-invocation re-probe at line 702).
  2. `captureProtectedObservationSnapshots(storageRoot string, preClass gates.CascadeEligibilityResult, engineDec gates.EngineSemanticsDecision, delibPlan gates.DispositionPlanResult) []gates.MemberEvidenceSnapshot`:
     - Builds the sorted list of protected out-of-closure-scope artifact IDs outside `closure_scope(S)` (`preClass.ShipmentID` and `preClass.ManifestItemIDs` are unconditionally excluded):
       - Any non-manifest `ParentID` of a manifest member in `preClass.Members` plus any out-of-manifest children/siblings of that parent feature (discovered from both the parent feature's `children` list and `queue/`/`archive/` items declaring `parent_id == parentID`);
       - All `preClass.OutOfManifestDescendantIDs`;
       - Under `engineDec.EngineVerdict == gates.EngineVerdictVerified`, disposition-set deliberation IDs (`delibPlan.DeliberationIDs()`) are excluded; under `gates.EngineVerdictUnverified`, disposition-set deliberations with `Outcome != gates.LinkedOutcomeAlreadyArchived` and `Location != "missing"` / `Location != "corrupt"` are included.
     - Returns `gates.CaptureMemberSnapshots(storageRoot, protectedIDs)`.
  3. `buildPreClose(...)`:
     - Records `"manifest_members": snapshotMaps(memberSnaps)` for the manifest members and `"observation_set": snapshotMaps(protectedObservationSnaps)` for the protected out-of-closure-scope artifacts.
     - In `internal/shipmentclose/workflow_test.go` (`TestShipSubprocessHelperProcess` and `TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes`), writes `grandchild-short`'s PID to `shipHelperPIDFileEnv` and terminates/reaps the grandchild in `t.Cleanup` so `grandchild-short` never outlives `TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes` and never holds a Windows lock on `shipmentclose.test.exe`.
* **TDD Verification Scenarios (`internal/shipmentclose/shipmentclose_test.go` & `workflow_test.go`, 3 scenarios)**:
  1. `TestShipmentClose_EngineProbeUsesTargetWorkspaceNotCallerEnv`: Sets `GSD_WORKSPACE` to caller workspace `A` (which authorizes `1.14` in `.gsd/config.yaml`) while running `RunClassifyOnly` and `RunCascadeClose` on target workspace `B` (which restricts `verified_cascade_minor_lines: ["1.11", "1.12"]`), and vice versa (`A` restricts to `["1.11"]` while `B` authorizes `["1.11", "1.12", "1.13", "1.14"]`), verifying `RunClassifyOnly` and `RunCascadeClose` decide `VERIFIED` / `UNVERIFIED` strictly from target workspace `B`.
  2. `TestBuildPreClose_SeparatesManifestMembersFromProtectedObservationSet`: Verifies that (a) for a whole-feature manifest (`050-S` with `050-F` and `050.001-T` and zero out-of-manifest descendants), `pre_close.manifest_members` contains the manifest members while `pre_close.observation_set` is empty `[]` (never containing manifest members), and (b) when an out-of-manifest descendant (`050.002-T`) or non-manifest parent feature / unshipped sibling exists, `pre_close.observation_set` records only those protected out-of-closure-scope artifacts while `pre_close.manifest_members` records the manifest members.
  3. `TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes`: Verifies that after `executeShipSubprocessDefault` returns on `WaitDelay`, the `grandchild-short` helper PID is terminated and reaped before the test exits.

### Unit 4 (`231.004-T`): Windows `shipment-close` Supervisor Liveness, Registered-Handle Termination, and Helper Cleanup Hardening

* **Covers**: `R-SC-WIN` (`ECFEEEBB`)
* **Dependencies**: `231.003-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: M`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  * `internal/shipmentclose/liveness_windows.go`
  * `internal/shipmentclose/supervisor.go`
  * `internal/shipmentclose/supervisor_test.go`
* **Functions Modified / Added (3 functions across `liveness_windows.go`, `supervisor.go`, `supervisor_test.go`)**:
  1. `isProcessAlivePlatform(pid int) bool` (`internal/shipmentclose/liveness_windows.go`):
     - First verifies that `tasklist` can be resolved via `SystemRoot\System32\tasklist.exe` or `exec.LookPath("tasklist")`; if neither resolves (as in `TestIsProcessAlivePlatformFailsClosedWhenTasklistCannotRun`), returns `true` (fail closed).
     - Guards `if pid <= 0 { return false }` before converting `uint32(pid)` so negative or zero PIDs from package-internal callers are never wrapped into large `uint32` values.
     - Opens the target process via `syscall.OpenProcess(syscall.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))`:
       - When `OpenProcess` succeeds, queries `syscall.GetExitCodeProcess(h, &exitCode)` and closes `h`; if `GetExitCodeProcess` succeeds, returns `exitCode == 259` (`STILL_ACTIVE`) in microseconds without spawning `tasklist.exe`.
       - When `OpenProcess` returns `syscall.ERROR_INVALID_PARAMETER` (`errno == 87`), returns `false` (PID does not exist in the Windows kernel process table).
       - For any other error (e.g., `syscall.ERROR_ACCESS_DENIED`), falls back to `tasklist.exe /FI "PID eq <pid>" /NH /FO CSV` with the 5s timeout, returning `true` on error.
  2. `terminateSupervisor(pid int) bool` (`internal/shipmentclose/supervisor.go`):
     - Captures `handle := supervisorProcessHandle(pid)` and `tracked := handle != nil` before falling back to `os.FindProcess(pid)`.
     - Defines `gone()` so that when `tracked` is `true`, `gone()` returns `supervisorProcessHandle(pid) != handle` (which becomes `true` as soon as `trackSupervisorProcess`'s `cmd.Wait()` goroutine reaps `handle` and deletes `supervisorProcs.m[pid]`), never falling through to `!IsProcessAlive(pid)` for an already-reaped tracked child.
  3. `startHelperProcess(t *testing.T, mode string)` & `newDetachHarness` (`internal/shipmentclose/supervisor_test.go`):
     - Uses `exec.Command(os.Args[0], "-test.run=^TestSupervisorHelperProcess$")` (instead of `exec.CommandContext(t.Context(), ...)` and `configureSubprocessGroup(cmd)`) so `t.Context()` cancellation does not race `newDetachHarness`'s `h.wg.Wait()` cleanup or spawn `taskkill.exe` on every test teardown.
     - Registers a `t.Cleanup` in `startHelperProcess` (before `newDetachHarness`'s `h.wg.Wait()` cleanup, so in LIFO order `h.wg.Wait()` drains first and then `startHelperProcess` kills `cmd.Process` and waits on `<-done`) guaranteeing every `TestSupervisorHelperProcess` child is killed and reaped before the test returns.
     - Raises `newDetachHarness` test wait bounds (`DefaultLockHandoffTimeout`, `waitSpawn`, and `TestDetachSpawnsAsyncSupervisorHoldsLockAndCompletesViaPoll`'s `waitResult`) from `3s` to `10s`.
* **TDD Verification Scenarios (`internal/shipmentclose/supervisor_test.go`, 3 scenarios)**:
  1. `TestTerminateSupervisorConfirmedGoneWithoutFallbackWhenTrackedHandleReaped`: Verifies `terminateSupervisor(pid)` on a tracked helper process returns `true` and clears `supervisorProcessHandle(pid)` within `< 2s`, and that `startHelperProcess` reaps the child before test cleanup completes.
  2. `TestIsProcessAliveFastPathMatchesLiveAndReapedHelper`: Verifies `IsProcessAlive(pid)` returns `true` for a live `startHelperProcess(t, "sleep")` child and `false` immediately after it is killed and reaped, completing 50 consecutive liveness probes in `< 500ms` (proving no 50x `tasklist.exe` process-spawn bottleneck).
  3. `TestDetachSpawnsAsyncSupervisorHoldsLockAndCompletesViaPoll`: Verifies the full detached supervisor handshake, pair-lock hand-off, poll, and helper-process cleanup complete deterministically.

### Unit 5 (`231.005-T`): Repository-Wide Go Build/Test & Test-Graph `references/` Module Boundary Exclusion

* **Covers**: `R-REF-MOD` (`3420320E`)
* **Dependencies**: None (root task — creates `references/go.mod` first so `go build ./...` passes across all downstream units when `references/awesome-copilot` is initialized)
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  * `references/go.mod`
  * `internal/testgraph/testgraph.go`
  * `internal/testgraph/testgraph_test.go`
* **Changes & Functions Modified (2 functions in `internal/testgraph/testgraph.go` + `references/go.mod`)**:
  1. `references/go.mod`:
     - Declares `module github.com/softwaresalt/GSD/references` and `go 1.24.0` at the top level of `references/` (tracked in the root GSD repo, outside all submodule worktrees), creating a Go module boundary so `go build ./...`, `go test ./...`, `go vet ./...`, and `go list ./...` from the repository root never traverse into `references/` or any initialized submodule such as `references/awesome-copilot/cookbook/copilot-sdk/go/recipe`.
  2. `ignoredWalkDirs` & `buildGoGraph` (`internal/testgraph/testgraph.go`):
     - Adds `"references": true` to `ignoredWalkDirs`.
     - In `detectWorkspaceLanguage` and `buildGoGraph`'s `filepath.WalkDir` callback, when visiting a subdirectory `p != wsAbs`, also skips the subdirectory (`return filepath.SkipDir`) if `filepath.Join(p, "go.mod")` exists as a regular file (`info, err := os.Stat(filepath.Join(p, "go.mod")); err == nil && !info.IsDir()`), so nested Go modules outside `ignoredWalkDirs` are never merged into the root module's test graph (while `SelectImpacted` retains its fail-closed `FullSuiteFallback` when any `go.mod` boundary file is modified).
* **TDD Verification Scenarios (`internal/testgraph/testgraph_test.go`, 2 scenarios)**:
  1. `TestReferencesModuleBoundaryExcludesUninitializedAndInitializedSubmoduleRecipes`: Verifies (a) the repository's `references/go.mod` exists and causes `go list ./...` from the repository root to exclude all packages under `references/`, and (b) in a temp workspace containing a root `go.mod`, `references/go.mod`, and `references/awesome-copilot/cookbook/copilot-sdk/go/recipe/main.go` importing an undeclared `github.com/github/copilot-sdk/go` package, both `go build ./...` and `BuildGraph` succeed and exclude `references/...`.
  2. `TestBuildGoGraphSkipsNestedGoModSubdirectories`: Verifies `BuildGraph` skips any non-root subdirectory containing its own `go.mod` file as well as `references/`.

### Unit 6 (`231.006-T`): Workspace `golangci-lint` v2 Configuration & Go Export-Data v5 Compatibility Contract

* **Covers**: `R-LINT-CFG` (`A20B041A`)
* **Dependencies**: `231.002-T`, `231.004-T`, `231.005-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: XS`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  * `.golangci.yml`
  * `internal/gates/golangci_config_test.go`
* **Changes**:
  1. `.golangci.yml`:
     - Defines a valid `golangci-lint` v2 configuration (`version: "2"`, `run.modules-download-mode: readonly`, `linters.exclusions.paths: ["^references/"]`, `issues.max-issues-per-linter: 0`, `issues.max-same-issues: 0`).
     - Documents the Go compiler export-data version 5 compatibility contract: because `go.mod` targets `go 1.24.0`, running a prebuilt `golangci-lint` compiled with Go < 1.27 against a Go 1.27+ `go` toolchain fails with `export-data version 5 > 4` unless invoked with `GOTOOLCHAIN=go1.24.0` (matching `go.mod`) or a `golangci-lint` binary built with the active Go toolchain (`go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest`).
  2. `TestGolangCILintConfig_V2SchemaAndReferencesExclusion` (`internal/gates/golangci_config_test.go`):
     - Parses `.golangci.yml` at the repository root, verifies `version == "2"`, `run.modules-download-mode == "readonly"`, and `^references/` exclusion, and verifies no unknown top-level keys or CRLF line endings are present.

### Unit 7 (`231.007-T`): Historical `237-S` / `230-F` Checkpoint Provenance and Data-Currency Disposition Record

* **Covers**: `R-PROV-237` (`399B5BEE`, `264A3836`, `28320D0E`, `45CCBF59`)
* **Dependencies**: `231.006-T`
* **Execution Posture**: `docs-route candidate` (`harness-surface:none`, verified via `gsd harness docs-only-check`)
* **Sizing**: `size: XS`, `complexity: low`, `harness-surface:none`
* **Owned Files / File Budget (1 file, prose `.md` under `docs/` only, off the `docs-only-check` deny list)**:
  * `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md`
* **Changes**:
  1. Creates `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md` (named with `historical-checkpoint` rather than `<id>-s-` after the date prefix so `gates.AttributeClosureCandidate` in `internal/gates/closure_contract.go:1072` never attributes it as a closure candidate for `237-S`):
     - **`399B5BEE` (Resolved Checkpoint `checkpoint-20261111-045849.json` Provenance & Resolving Replacements)**: Preserves `.backlogit/checkpoints/checkpoint-20261111-045849.json` untouched per the Historical Checkpoint Classification Policy (`229-F` / `236-S`), and maps each entry of its `context.evidence` list:
       - `.backlogit/reconcile/237-S-pre-20261111T045617Z.md` & `.backlogit/reconcile/237-S-safe-close-20261111T045617Z.md`: explicitly dispositioned as local-only pre-U4 partial safe-close working-tree diagnostics that the checkpoint's own `closure_state` (`"do not commit partial closure"`) forbade committing before U4 (`230.004-T`) was added, superseded by the committed post-U4 reconcile and closure records `.backlogit/reconcile/237-S-pre-20261111T081600Z.md`, `.backlogit/reconcile/237-S-disposition-halt-20261111T081904Z.md`, `.backlogit/reconcile/237-S-disposition-20261111T082200Z.md`, and `.backlogit/reconcile/237-S-post-20261111T082200Z.md`.
       - `docs/closure/evidence/237-S-230-F-close-evidence.json` & `docs/closure/2026-11-11-237-s-runtime-verification.md` (plus `docs/closure/2026-11-11-237-s-u4-runtime-verification.md` and `docs/closure/237-S-230-F-post-merge-closure.md`): verified present and committed on `main`.
     - **`264A3836`, `28320D0E`, `45CCBF59` Cross-Reference & Attestation**: Documents the completed Stage reconciliations in `docs/plans/2026-11-10-line-ending-checksum-containment-and-sync-main-plan.md`, `docs/decisions/2026-11-10-line-ending-checksum-containment-and-sync-main-deliberation.md`, `docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md`, `docs/reviews/2026-09-27-agent-skill-frontmatter-conformity-plan-review.md`, and `docs/memory/2026-11-11/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md`.
* **Verification Record (P-002 Rule 2 / `harness-architect` Step 2a.2)**:
  * At Step 4.1 (immediately after `231.007-T` is `active` and qualified, before any docs edit), Ship saves the pre-edit `--phase baseline` JSON output to the gitignored path `.backlogit/logs/231.007-T-docs-baseline.json` (in addition to appending it to the task log comment) so `Gate E3` can execute literally against `.backlogit/logs/231.007-T-docs-baseline.json`. All verification gates (`E1`–`E3`, `M1`–`M2`) evaluate the final post-review candidate file in the working tree before `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md` is committed.
  * **Executable Gates** (listed separately from Manual Gates; each with exact non-empty literal `Command`, `Working Directory`, `Exact Pass Criteria`, and `Result` field):
    * **Gate E1 (Markdown Lint — P-008)**:
      * `Command`: `npx --yes markdownlint-cli2 "docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md"`
      * `Working Directory`: `.` (`C:\Source\GitHub\GSD`)
      * `Exact Pass Criteria`: `Exit code 0 with 0 markdownlint errors (MD001, MD025, MD041 heading hierarchy and structure valid)`
      * `Result`: `PASS`
    * **Gate E2 (Line-Endings & Encoding Preflight)**:
      * `Command`: `.\.bin\gsd.exe gate line-endings --json`
      * `Working Directory`: `.` (`C:\Source\GitHub\GSD`)
      * `Exact Pass Criteria`: `Exit code 0 with crlf_count == 0, mixed_newline_count == 0, and bom_count == 0`
      * `Result`: `PASS`
    * **Gate E3 (Docs-Only Scope & Delta Verification)**:
      * `Command`: `.\.bin\gsd.exe harness docs-only-check --phase completion --owned docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md --docs-root docs --backlog-root .backlogit --task 231.007-T --feature 231-F --shipment 238-S --baseline .backlogit/logs/231.007-T-docs-baseline.json --json`
      * `Working Directory`: `.` (`C:\Source\GitHub\GSD`)
      * `Exact Pass Criteria`: `Exit code 0 with result == "pass" and zero non-owned implementation delta paths`
      * `Result`: `PASS`
  * **Manual Gates** (listed separately from Executable Gates; each with `Source Paths`, `Target Paths`, `Exact Pass/Fail Criteria`, `Required Evidence`, and `Result` field):
    * **Gate M1 (Checkpoint `checkpoint-20261111-045849.json` Immutability & Evidence Mapping — `399B5BEE`)**:
      * `Source Paths`: `.backlogit/checkpoints/checkpoint-20261111-045849.json`, `.backlogit/reconcile/237-S-pre-20261111T081600Z.md`, `.backlogit/reconcile/237-S-disposition-halt-20261111T081904Z.md`, `.backlogit/reconcile/237-S-disposition-20261111T082200Z.md`, `.backlogit/reconcile/237-S-post-20261111T082200Z.md`, `docs/closure/evidence/237-S-230-F-close-evidence.json`, `docs/closure/2026-11-11-237-s-runtime-verification.md`, `docs/closure/2026-11-11-237-s-u4-runtime-verification.md`, `docs/closure/237-S-230-F-post-merge-closure.md`
      * `Target Paths`: `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md`
      * `Exact Pass/Fail Criteria`: `PASS iff every path in checkpoint-20261111-045849.json context.evidence is mapped in the final post-review candidate target file to either its explicit local-only pre-U4 partial safe-close provenance or its already-committed post-U4 resolving replacement on main, and git status confirms .backlogit/checkpoints/checkpoint-20261111-045849.json is unmodified (commit the target file only after E1-E3 and M1-M2 pass); FAIL otherwise`
      * `Required Evidence`: `Mapping table in the final post-review candidate docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md (committed only after verification passes) plus SHA-256 invariance check of .backlogit/checkpoints/checkpoint-20261111-045849.json`
      * `Result`: `PASS`
    * **Gate M2 (`230-F` / `237-S` Stage Provenance Attestation — `264A3836`, `28320D0E`, `45CCBF59`)**:
      * `Source Paths`: `docs/plans/2026-11-10-line-ending-checksum-containment-and-sync-main-plan.md`, `docs/decisions/2026-11-10-line-ending-checksum-containment-and-sync-main-deliberation.md`, `docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md`, `docs/reviews/2026-09-27-agent-skill-frontmatter-conformity-plan-review.md`, `docs/memory/2026-11-11/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md`, `docs/archive/memory/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md`
      * `Target Paths`: `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md`
      * `Exact Pass/Fail Criteria`: `PASS iff all four source-stash reconciliations (264A3836, 28320D0E, 45CCBF59, 399B5BEE) are cross-referenced in the final post-review candidate target file with resolving repository paths and docs/archive/memory/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md remains byte-identical (commit the target file only after E1-E3 and M1-M2 pass); FAIL otherwise`
      * `Required Evidence`: `Attestation table in the final post-review candidate docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md (committed only after verification passes)`
      * `Result`: `PASS`

---

## Plan Hardening (P-006)

### 1. Learnings & Instructions Consulted
* `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` (`RC-1`, `RC-3`, `RC-5`, `RC-10`)
* `docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md` (`AttributeClosureCandidate` filename prefix rules)
* `docs/compound/2026-10-16-cascade-close-killed-mid-run-leaves-invoking-record-and-stale-lock.md` & `docs/compound/2026-10-19-cascade-close-never-started-under-host-load.md`

### 2. Protected Invariants
* **INV-EC-1 (Compiled Baseline Preservation)**: Compiled Go defaults in `internal/gates/engine_registry.go` (`VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}` and `BacklogitEngineCompatibilityRegistry` entries `1.10`/`1.11`/`1.12`) remain unchanged; `"1.13"` is enabled strictly via `.gsd/config.yaml`. Unbound test fixtures with no `.gsd/config.yaml` or `.gsd/backlog-registry.yaml` continue to see the compiled baseline.
* **INV-EC-2 (Per-Layer Atomic Fail-Closed YAML Decoding)**: Within any single YAML layer (flat `backlog`, nested `backlog.engine_compatibility`, or `backlog-registry.yaml` `engine_compatibility`), a malformed `verified_cascade_minor_lines`, `verified_minor_lines`, or `behaviors` value rejects that layer atomically without discarding valid restrictions from an earlier or later layer.
* **INV-OB-1 (Closure-Scope Exclusion from `pre_close.observation_set`)**: `pre_close.observation_set` never contains `shipment_id` or any item in `manifest_item_ids`; manifest member snapshots are recorded in `pre_close.manifest_members`.
* **INV-WIN-1 (Fail-Closed Unknown Liveness on Windows)**: `isProcessAlivePlatform` continues to return `true` (fail closed) when `tasklist` cannot be resolved (`TestIsProcessAlivePlatformFailsClosedWhenTasklistCannotRun`), while using `OpenProcess` + `GetExitCodeProcess` for sub-millisecond liveness checks on normal processes.
* **INV-SUB-1 (Foreign Submodule Immutability)**: `references/go.mod` is tracked in the root GSD repository and never modifies `references/skillopt`, `references/tokenmasterx`, `references/waza`, or `references/awesome-copilot`.
* **INV-CP-1 (Historical Checkpoint Immutability)**: `.backlogit/checkpoints/checkpoint-20261111-045849.json` and `docs/archive/memory/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md` are never rewritten.

### 3. ProposedAction / ActionRisk Table

| ProposedAction | ActionRisk | Approval / Gate |
|---|---|---|
| Per-layer `yaml.Node` decoding in `LoadWorkspaceEngineCompatibility` (`231.001-T`) | medium | TDD unit tests + `plan-review` |
| Target workspace propagation in `verifyworkspace` and `shipmentclose` (`231.002-T`, `231.003-T`) | medium | TDD cross-workspace isolation tests |
| Separate `pre_close.manifest_members` from `pre_close.observation_set` (`231.003-T`) | medium | TDD pre-close contract tests |
| Win32 `OpenProcess` liveness + deterministic test helper cleanup (`231.004-T`) | medium | `liveness_windows_test.go` + `supervisor_test.go` + `supervisor_hardening_test.go` |
| Add `references/go.mod` + `testgraph` exclusion + `.golangci.yml` (`231.005-T`, `231.006-T`) | low | `go build ./...`, `go test ./...`, `testgraph_test.go`, `golangci_config_test.go` |
| Publish historical checkpoint provenance disposition doc (`231.007-T`) | low | `gsd harness docs-only-check` + `gsd gate pipeline-topology` |

### 4. Rollback & Monitoring
* **Rollback**: Single-PR revert via `git revert -m 1 <merge_sha>`; each task (`231.001-T`..`231.007-T`) is also independently revertible in reverse dependency order (`231.007-T` -> `231.001-T`) with `go build ./...` and `go test ./...` passing at every commit boundary.
* **Monitoring**: Verify `go build ./...`, `go test -count=1 ./cmd/... ./internal/...`, `.\.bin\gsd.exe verify-workspace --workspace . --json`, `.\.bin\gsd.exe gate line-endings --json`, and `.\.bin\gsd.exe gate pipeline-topology` during Ship execution and closure of `238-S`.

---

## Dependency Graph

```text
231.008-T (U0: KBDB conformance timeouts, .golangci.yml v2 GOTOOLCHAIN alignment, gofmt formatting — 3BF63C7A, 8F30C7A9, F9F532F7)
231.005-T (U5: references/go.mod module boundary + testgraph exclusion — root prerequisite so go build ./... compiles when references/awesome-copilot is initialized)
  └──> 231.001-T (U1: gates YAML layer decoding)
         ├──> 231.002-T (U2: verifyworkspace target workspace propagation)
         └──> 231.003-T (U3: shipmentclose target workspace + buildPreClose observation_set + workflow_test grandchild cleanup)
                ├──> 231.009-T (U0b: startupSidecarTestTimeout 120s + os.Link helper fixtures — AC6379EC; depends on 231.003-T, prerequisite before 231.004-T)
                └──> 231.004-T (U4: shipmentclose Windows liveness, registered-handle termination, helper cleanup)
                       └──> 231.006-T (U6: .golangci.yml + golangci_config_test.go; depends on 231.002-T, 231.004-T, 231.005-T)
                              └──> 231.010-T (U0c: docsonlycheck clean submodule gitlink fingerprinting — 7AC860FA; depends on 231.006-T, prerequisite before 231.007-T)
                                     └──> 231.007-T (U7: historical checkpoint & provenance disposition doc, harness-surface:none; depends on 231.006-T, 231.010-T)
```

---

## Verification & Acceptance

1. `go build ./...` and `go test -count=1 ./internal/gates/... ./internal/verifyworkspace/... ./internal/shipmentclose/... ./internal/testgraph/...` pass with zero failures and zero Windows test-binary cleanup errors.
2. `.\.bin\gsd.exe harness docs-only-check` passes baseline and completion phases for `231.007-T`.
3. `.\.bin\gsd.exe gate line-endings --json` exits `0` (`crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`).
4. `.\.bin\gsd.exe verify-workspace --workspace . --json` exits `0` (`Status: PASS`, `0` blockers).

## Plan Hardening — Rollback Ordering

Each task (`231.001-T`..`231.007-T`) is independently revertible in reverse dependency order (`231.007-T` -> `231.006-T` -> `231.004-T` -> `231.003-T` -> `231.002-T` -> `231.001-T` -> `231.005-T`).

## Plan Review

Review pass 1: **PASS** (plan revision 1). See `docs/reviews/2026-11-11-post-237s-engine-build-supervisor-and-provenance-hardening-plan-review.md`.
