---
title: "Deliberation: Post-237-S Engine Compatibility Propagation, Independent YAML Layer Decoding, Reference Build Boundary, Windows Supervisor Hardening, and Provenance Disposition"
description: "Stage deliberation (P-021 C5/C6) for Batch 1 deferred-scope-expansion stash entries 5C1888FB, 5A8ADF7B, 3420320E, ECFEEEBB, 65683A87, A20B041A, 264A3836, 28320D0E, 45CCBF59, and 399B5BEE into Feature 231-F / Shipment 238-S"
doc_type: deliberation
date: "2026-11-11"
status: decided
agent: stage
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
requires_plan_hardening: "yes"
---

# Deliberation: Post-237-S Engine Compatibility, Build Boundary, Windows Supervisor, and Provenance Hardening (`238-S` / `231-F`)

## 1. Problem Frame

Ten deferred-scope-expansion stash entries (`5C1888FB`, `5A8ADF7B`, `3420320E`, `ECFEEEBB`, `65683A87`, `A20B041A`, `264A3836`, `28320D0E`, `45CCBF59`, and `399B5BEE`), pre-selected by the Orchestrator as Batch 1 (`Option 1`) for Feature `231-F` and Shipment `238-S` under `DARK_MODE_ACTIVE` (P-017), address residual risks and follow-ups from `233-S` (`226-F`), `235-S` (`228-F`), and `237-S` (`230-F`):

1. **Explicit Target Workspace Propagation in Engine Compatibility Consumers (`5C1888FB`, `high` / `bug`)**:
   - `internal/gates/engine_registry.go` provides workspace-aware functions `AssessCascadeEngineSemanticsForWorkspace` and `EvaluateEngineRegistryCompatibilityForWorkspace`, but production consumers in `internal/verifyworkspace/verify.go` (`checkBacklogitEngineCompatibility` at line 2315) and `internal/shipmentclose/workflow.go` (`probeEngineSemantics` at line 144, called by `RunClassifyOnly` at line 330 and `RunCascadeClose` at lines 642 and 702) still invoke the unbound wrappers `EvaluateEngineRegistryCompatibility` and `AssessCascadeEngineSemantics` (`workspaceRoot == ""`).
   - Consequently, when `gsd verify-workspace --workspace <B>` or `gsd shipment cascade-close --workspace <B>` is run from caller workspace `A` (or with `GSD_WORKSPACE` set to `A`), workspace `B` inherits workspace `A`'s `.gsd/config.yaml` / `.gsd/backlog-registry.yaml` engine compatibility declarations. In addition, `checkBacklogitEngineCompatibility` formats its unverified-engine warning using the compiled slice `gates.VerifiedCascadeEngineMinorLines` rather than the target workspace's resolved cascade minor lines.

2. **Independent Flat and Nested YAML Layer Decoding in `LoadWorkspaceEngineCompatibility` (`5A8ADF7B`, `medium` / `bug`)**:
   - In `internal/gates/engine_registry.go` (`LoadWorkspaceEngineCompatibility`, lines 346–358), `.gsd/config.yaml` is decoded in a single `yaml.Unmarshal(data, &config)` call into a struct containing both inline flat `backlog` fields (`verified_cascade_minor_lines`, `verified_minor_lines`, `behaviors`) and nested `backlog.engine_compatibility`.
   - If the nested `backlog.engine_compatibility` block contains a malformed field (for example `verified_minor_lines: "invalid"` or a non-mapping `engine_compatibility: "bad"`), `yaml.Unmarshal` fails for the entire `config` struct and skips `apply(config.Backlog.engineCompatibilityYAML)`, silently discarding a valid flat restriction (such as `backlog.verified_cascade_minor_lines: []`) and leaving broader built-in defaults active.

3. **Protected Out-of-Closure-Scope Observation-Set Separation in `buildPreClose` (`65683A87`, `medium` / `bug`)**:
   - In `internal/shipmentclose/workflow.go` (`buildPreClose`, line 175), `pre_close.observation_set` is populated with `snapshotMaps(memberSnaps)` (the explicit manifest members that `safe-close` intentionally transitions and archives), rather than protected out-of-closure-scope artifacts.
   - Manifest member snapshots belong in `pre_close.manifest_members`, while `pre_close.observation_set` must record only protected out-of-closure-scope artifacts (non-manifest parent features of manifest tasks, out-of-manifest sibling/descendant items, and non-`already-archived` linked deliberations when `engine_verdict == "UNVERIFIED"`), excluding `shipment_id` and all `manifest_item_ids`.

4. **Windows `shipment-close` Supervisor Liveness, Handshake Timing, and Test-Binary Cleanup (`ECFEEEBB`, `high` / `bug`)**:
   - Reading `internal/shipmentclose/` (`liveness_windows.go`, `supervisor.go`, `supervisor_test.go`, `supervisor_hardening_test.go`, and `workflow_test.go`) reveals three compounding root causes on Windows:
     a. `isProcessAlivePlatform(pid int)` in `internal/shipmentclose/liveness_windows.go` spawns `tasklist.exe /FI "PID eq <pid>" /NH /FO CSV` on every call. Because `awaitSupervisorAck` and `terminateSupervisor` poll `IsProcessAlive` every `10ms`, parallel `go test ./...` runs trigger a storm of `tasklist.exe` process creations and WMI queries, stalling handshakes and causing `TestTerminateSupervisorKillsThroughRegisteredHandle` to take up to 85s.
     b. In `terminateSupervisor(pid int)` (`internal/shipmentclose/supervisor.go:363`), when `handle := supervisorProcessHandle(pid)` is non-nil, `trackSupervisorProcess`'s background `cmd.Wait()` goroutine deletes `supervisorProcs.m[pid]` as soon as the killed child is reaped. `gone()` then sees `supervisorProcessHandle(pid) == nil` and falls through to `!IsProcessAlive(pid)` (spawning `tasklist.exe` after `cmd.Wait()` already reaped the process).
     c. In `startHelperProcess` (`internal/shipmentclose/supervisor_test.go:69`), `exec.CommandContext(t.Context(), os.Args[0], ...)` cancels `helperPID` before `newDetachHarness`'s `t.Cleanup` drains `h.wg.Wait()`, and never waits on `<-done` in `t.Cleanup`. Similarly, `TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes` (`internal/shipmentclose/workflow_test.go:1278`) spawns `grandchild-short` (`shipmentclose.test.exe` sleeping 8s) and returns after `WaitDelay` (`5s`) while `grandchild-short` is still running for 3 more seconds, holding a Windows image lock on `shipmentclose.test.exe` that causes `go test` to fail with `Access is denied` during temp binary cleanup after printing `PASS`.

5. **Repository-Wide Go Build/Test & Test-Graph `references/` Exclusion (`3420320E`, `high` / `bug`)**:
   - When submodule `references/awesome-copilot` is initialized, it exposes `cookbook/copilot-sdk/go/recipe` with `.go` files importing `github.com/github/copilot-sdk/go` without a module boundary at `references/` or `references/awesome-copilot/`, causing `go build ./...` and `go test ./...` at the repository root to descend into `references/` and fail on the undeclared import.
   - Additionally, `internal/testgraph/testgraph.go` (`ignoredWalkDirs` and `buildGoGraph`) does not ignore `references` or nested `go.mod` module boundaries.
   - Placing a minimal Go module boundary file `references/go.mod` in the GSD repository (`references/go.mod`, outside all submodule worktrees) and excluding `references` + nested `go.mod` directories in `internal/testgraph/testgraph.go` prevents both Go toolchain `./...` walks and `gsd test-graph` from traversing into `references/` without mutating foreign submodule worktrees (`references/skillopt`, `references/tokenmasterx`, `references/waza`).

6. **Workspace `golangci-lint` Configuration & Go Export-Data v5 Compatibility (`A20B041A`, `low` / `task`)**:
   - During `237-S`, `golangci-lint run` exited 7 because the host's prebuilt `golangci-lint 2.13.2` binary was compiled with an older Go compiler supporting export-data version 4 while the active Go 1.27 toolchain emits export-data version 5, and the repository lacked an explicit `.golangci.yml` configuration excluding `references/`.
   - Adding a canonical v2 `.golangci.yml` at the repository root (configuring `version: "2"`, `run.modules-download-mode: readonly`, and `references` path exclusion, with documented `GOTOOLCHAIN` / matching-compiler guidance and structural config test coverage) aligns the workspace linter configuration and documents deterministic remediation when host `golangci-lint` lags the active Go toolchain.

7. **Historical `237-S` / `230-F` Planning, Review, Memory, and Checkpoint Provenance Reconciliation (`264A3836`, `28320D0E`, `45CCBF59`, `399B5BEE`)**:
   - `264A3836`: Reconcile the `230-F` plan Problem Frame count and enumeration (`docs/plans/2026-11-10-line-ending-checksum-containment-and-sync-main-plan.md`) with all five harvested sources (`4FAFFB1E`, `56C42010`, `4F7B8BA7`, `21B5E77E`, and `8C075348`).
   - `28320D0E`: Reconcile every U4 planning, deliberation, review, and Stage-memory summary with the final disposition that `1.13` is YAML-only in `.gsd/config.yaml` and compiled Go defaults remain `1.11`/`1.12` (`1.10` where behavior-specific), while keeping the P-020 archived blob `docs/archive/memory/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md` byte-identical.
   - `45CCBF59`: Publish the explicit historical provenance reconstruction and disposition record `docs/reviews/2026-09-27-agent-skill-frontmatter-conformity-plan-review.md` and reconcile its citation in `docs/decisions/2026-11-10-line-ending-checksum-containment-and-sync-main-deliberation.md`.
   - `399B5BEE`: Publish an explicit provenance and resolving-replacement disposition document in `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md` for resolved checkpoint `.backlogit/checkpoints/checkpoint-20261111-045849.json` (whose `context.evidence` cites local-only aborted pre-U4 safe-close reports `.backlogit/reconcile/237-S-pre-20261111T045617Z.md` and `.backlogit/reconcile/237-S-safe-close-20261111T045617Z.md`) without rewriting `checkpoint-20261111-045849.json` itself.

---

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (All 6 Fields per Entry, P-021 C2/C6)

| Stash ID | Marker / Kind / Priority | Originating Task | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Source Ref |
|---|---|---|---|---|---|---|
| `5C1888FB` | `DEFERRED SCOPE EXPANSION` / `bug` / `high` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 delivered in PR #85) | `N/A` (local review finding; no hosted review thread) |
| `5A8ADF7B` | `DEFERRED SCOPE EXPANSION` / `bug` / `medium` | `230.004-T` | `230-F` | `237-S` | `#85` | Review `5855421074` (PR #85 Round 3 body-only finding at `cc9525c65e5059139257e90b62164c6505065a0d`) |
| `3420320E` | `DEFERRED SCOPE EXPANSION` (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`) / `bug` / `high` | `228.001-T` | `228-F` | `235-S` | `N/A` (pre-PR local RED verification; `235-S` superseded by `236-S`) | `N/A` (threadless local build failure) |
| `ECFEEEBB` | `DEFERRED SCOPE EXPANSION` (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`) / `bug` / `high` | `228.001-T` | `228-F` | `235-S` | `N/A` (pre-PR local test suite run; `235-S` superseded by `236-S`) | `N/A` (threadless local test failure) |
| `65683A87` | `DEFERRED SCOPE EXPANSION` / `bug` / `medium` | `N/A (post-merge closure)` | `226-F` | `233-S` | `#80` | `PRRT_kwDOVWDC_s61pzWu` |
| `A20B041A` | `DEFERRED SCOPE EXPANSION` (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`) / `task` / `low` | `230.001-T` | `230-F` | `237-S` | `N/A` (pre-PR local task execution; delivered in PR #84, evidence `.backlogit/logs/230.001-T.jsonl`) | `N/A` (threadless local tooling limitation) |
| `264A3836` | `DEFERRED SCOPE EXPANSION` / `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 delivered in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |
| `28320D0E` | `DEFERRED SCOPE EXPANSION` / `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 delivered in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |
| `45CCBF59` | `DEFERRED SCOPE EXPANSION` / `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 delivered in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |
| `399B5BEE` | `DEFERRED SCOPE EXPANSION` / `task` / `medium` | `230.004-T` | `230-F` | `237-S` | `N/A` (pre-PR local review at `d8c71de35d039e18a61ae6a35d13665af73a917c`; U4 delivered in PR #85) | `N/A` (local Evidence Consistency Reviewer finding) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional duplicate scan across all 364 active entries in `.backlogit/stash.jsonl` and all archived entries in `.backlogit/archive/stash.jsonl`, prioritizing the three entries carrying `DISCOVERY-STATUS: LOOKUP-UNAVAILABLE` (`3420320E`, `ECFEEEBB`, `A20B041A`) as known-risk entries:

* **`5C1888FB`**: `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found.
* **`5A8ADF7B`**: `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found.
* **`3420320E`** (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`): `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found in active or archived stash.
* **`ECFEEEBB`** (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`): `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found in active or archived stash.
* **`65683A87`**: `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found.
* **`A20B041A`** (`DISCOVERY-STATUS: LOOKUP-UNAVAILABLE`): `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found in active or archived stash.
* **`264A3836`**: `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found.
* **`28320D0E`**: `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found.
* **`45CCBF59`**: `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found.
* **`399B5BEE`**: `CLEAN DUPLICATE SCAN` — unique entry in `.backlogit/stash.jsonl`; 0 duplicates found.

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

Inspected Ship-owned residual-risk records (`docs/closure/233-S-226-F-post-merge-closure.md`, `docs/closure/234-S-227-F-post-merge-closure.md`, `docs/closure/236-S-229-F-post-merge-closure.md`, `docs/closure/2026-11-11-237-s-runtime-verification.md`, `docs/closure/2026-11-11-237-s-u4-runtime-verification.md`, `docs/closure/237-S-230-F-post-merge-closure.md`, and `.backlogit/logs/230.001-T.jsonl`) for every entry with an `N/A` source-ref field:

* **`3420320E` & `ECFEEEBB`**: Captured on threadless local execution during `235-S` / `228-F` / `228.001-T` before `235-S` was superseded by `236-S` without opening a `235-S` implementation PR. Outcome: **no late identifier found** (`PR: N/A` and `review-thread: N/A` stand as truthful terminal records).
* **`65683A87`**: Captured during post-merge operational closure PR #80 (`233-S` / `226-F`, `review_thread=PRRT_kwDOVWDC_s61pzWu`) after all `226.001-T`..`226.005-T` tasks were completed. Outcome: **no late identifier found** (`task=N/A (post-merge closure)` stands as truthful terminal record; `PR=80` and `review_thread=PRRT_kwDOVWDC_s61pzWu` are already concrete).
* **`A20B041A`**: Captured on threadless local execution of `230.001-T` (`237-S` / `230-F`, `.backlogit/logs/230.001-T.jsonl`, later delivered in PR #84) and never raised as a hosted GitHub review thread (`docs/closure/2026-11-11-237-s-runtime-verification.md`, `docs/closure/237-S-230-F-post-merge-closure.md`). Outcome: **no late identifier found** (`PR: N/A` and `review-thread: N/A` stand as truthful terminal records per `docs/closure/2026-11-11-237-s-u4-runtime-verification.md`).
* **`5C1888FB`, `264A3836`, `28320D0E`, `45CCBF59`, `399B5BEE`**: Captured during pre-PR local review and documentation audit of `230.004-T` at commit `d8c71de35d039e18a61ae6a35d13665af73a917c` (`237-S` / `230-F`, subsequently delivered in U4 PR #85) and never opened as hosted GitHub review threads (`docs/closure/2026-11-11-237-s-u4-runtime-verification.md`, `docs/closure/237-S-230-F-post-merge-closure.md`). Outcome: **no late identifier found** (`PR: N/A` and `review-thread: N/A` stand as truthful terminal records).
* **`5A8ADF7B`**: All 6 source-ref fields (`PR #85`, review `5855421074`, task `230.004-T`, feature `230-F`, shipment `237-S`) are already concrete; reconciliation is an idempotent no-op.

---

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` (`confidence: high`)**:
   - `RC-3` (Unsatisfied producer contract / atomic layer validation), `RC-5` / `RC-10` (Cross-surface state currency and propagation completeness across planning, deliberation, review, and memory artifacts), and `RC-1` (Evidence-artifact content parity).
2. **`docs/compound/2026-09-27-175-s-closure-evidence-gate-hardening-lessons.md` (`confidence: high`)**:
   - Canonical closure discovery in `docs/closure/` attributes filenames matching `\A\d{4}-\d{2}-\d{2}-([A-Za-z0-9]+-[Ss])(?:-|\z)` or `\A([A-Za-z0-9]+-[Ss])(?:-|\z)` to shipments (`AttributeClosureCandidate` in `internal/gates/closure_contract.go:1072`). Any non-closure provenance document under `docs/closure/` must NOT start with `<date>-<id>-s-` or `<id>-S-` so `ClassifyClosureCandidates` never misclassifies it as an unrecognized closure candidate for `237-S`.
3. **`docs/compound/2026-10-16-cascade-close-killed-mid-run-leaves-invoking-record-and-stale-lock.md` & `docs/compound/2026-10-19-cascade-close-never-started-under-host-load.md` (`confidence: high`)**:
   - Windows process creation and Defender I/O contention amplify external subprocess polling costs during `shipment-close` supervisor handshakes.

---

## 4. Options Considered & Chosen Direction

### 4.1 Decision D1 — Per-Layer `yaml.Node` Decoding in `LoadWorkspaceEngineCompatibility` (`5A8ADF7B`)

* **Options**:
  - *Option A*: Keep a single struct unmarshal for `config.yaml` and ignore errors. (Rejected: `yaml.Unmarshal` aborts or partially populates struct fields when a sibling nested block has a type error.)
  - *Option B (Chosen)*: Unmarshal `config.yaml`'s `backlog` mapping into raw `yaml.Node` fields (separating the flat `backlog` mapping keys `verified_cascade_minor_lines`, `verified_minor_lines`, `behaviors` from the nested `engine_compatibility` `yaml.Node`) and decode each layer independently through a single atomic layer decoder (`decodeEngineCompatibilityLayer(node *yaml.Node) (engineCompatibilityYAML, bool)`).
* **Rationale**: A malformed nested `backlog.engine_compatibility` block (or a non-mapping `engine_compatibility` scalar/sequence, or a malformed field inside `backlog.engine_compatibility`) aborts only the nested layer while preserving a valid flat restriction in `backlog.verified_cascade_minor_lines` / `backlog.verified_minor_lines` (and vice versa). Within any single layer, a malformed `verified_cascade_minor_lines`, `verified_minor_lines`, or `behaviors` entry still aborts that entire layer atomically.

### 4.2 Decision D2 — Explicit Target Workspace Propagation in `verifyworkspace` and `shipmentclose` (`5C1888FB`)

* **Chosen Direction**:
  1. In `internal/verifyworkspace/verify.go`, pass `wsAbs` into `checkBacklogitEngineCompatibility(wsAbs)` and call `gates.EvaluateEngineRegistryCompatibilityForWorkspace(workspacePath, ver, commit, "cli")`. Format any `backlogit-engine-version-unverified` warning using the workspace's resolved cascade minor lines (`cascadeLines, _ := gates.LoadWorkspaceEngineCompatibility(workspacePath)`) rather than the compiled constant `gates.VerifiedCascadeEngineMinorLines`.
  2. In `internal/shipmentclose/workflow.go`, update `probeEngineSemantics(workspaceRoot, binaryPath string)` to call `gates.AssessCascadeEngineSemanticsForWorkspace(workspaceRoot, "cli", "cli", version, commit)` and pass `workspaceRoot` / `opts.Workspace` at all three call sites (`RunClassifyOnly` line 330, `RunCascadeClose` initial probe line 642, and `RunCascadeClose` pre-invocation re-probe line 702). Preserve unbound behavior when tests neither write `.gsd/config.yaml` nor `.gsd/backlog-registry.yaml` in `workspaceRoot` (`readEngineCompatibilityYAML` returns `os.ErrNotExist`, keeping compiled defaults `1.11`/`1.12`).

### 4.3 Decision D3 — Separating `pre_close.manifest_members` from Protected `pre_close.observation_set` in `buildPreClose` (`65683A87`)

* **Chosen Direction**:
  1. In `internal/shipmentclose/workflow.go`, update `buildPreClose` to record manifest member snapshots under `"manifest_members": snapshotMaps(memberSnaps)` and record only protected out-of-closure-scope artifact snapshots under `"observation_set": snapshotMaps(observationSnaps)`.
  2. Compute `observationSnaps` via `captureProtectedObservationSnapshots(storageRoot, preClass, engineDec, delibPlan)`:
     - Exclude `preClass.ShipmentID` and every ID in `preClass.ManifestItemIDs` (`closure_scope(S)`).
     - Include any non-manifest parent feature (`m.ParentID`) of a manifest task and any out-of-manifest children/descendants of those parent features or manifest features (`preClass.OutOfManifestDescendantIDs`), excluding disposition-set deliberation IDs when `engineDec.EngineVerdict == gates.EngineVerdictVerified`.
     - When `engineDec.EngineVerdict == gates.EngineVerdictUnverified`, include disposition-set linked deliberations whose `Outcome != gates.LinkedOutcomeAlreadyArchived` and whose file is readable.
     - Preserve deterministic sorted order by item ID and never include manifest members in `pre_close.observation_set`.

### 4.4 Decision D4 — Windows `shipment-close` Supervisor Liveness, Registered-Handle Termination, and Test-Binary Handle Release (`ECFEEEBB`)

* **Chosen Direction**:
  1. **Fast Win32 Kernel Liveness Probe (`internal/shipmentclose/liveness_windows.go`)**:
     - Verify `tasklist.exe` is resolvable via `resolveTasklistTool()` (preserving fail-closed `true` when `SystemRoot` and `PATH` are empty, as tested by `TestIsProcessAlivePlatformFailsClosedWhenTasklistCannotRun`).
     - Query the Windows kernel directly using `syscall.OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))` and `syscall.GetExitCodeProcess(handle, &exitCode)` (`STILL_ACTIVE == 259`), closing the handle immediately:
       - If `OpenProcess` succeeds and `GetExitCodeProcess` succeeds, return `exitCode == 259` in microseconds without spawning `tasklist.exe`.
       - If `OpenProcess` fails with `syscall.ERROR_INVALID_PARAMETER` (`errno == 87`, meaning the PID does not exist in the kernel process table), return `false`.
       - For any other error (such as `syscall.ERROR_ACCESS_DENIED` on a protected/elevated process), fall back to `tasklist.exe /FI "PID eq <pid>" /NH /FO CSV` with the 5s timeout (failing closed to `true` on error).
  2. **Registered-Handle Termination (`internal/shipmentclose/supervisor.go`)**:
     - In `terminateSupervisor(pid int)`, record `tracked := handle != nil` before falling back to `os.FindProcess(pid)`. When `tracked` is `true`, `gone()` returns `supervisorProcessHandle(pid) != handle` (which becomes `true` as soon as `trackSupervisorProcess`'s `cmd.Wait()` goroutine reaps the child and deletes `supervisorProcs.m[pid]`), avoiding redundant `IsProcessAlive(pid)` subprocess calls after the tracked child has already been reaped.
  3. **Deterministic Test Helper & Grandchild Cleanup (`internal/shipmentclose/supervisor_test.go`, `internal/shipmentclose/workflow_test.go`)**:
     - In `startHelperProcess(t *testing.T, mode string)` (`supervisor_test.go`), use `exec.Command` (so `t.Context()` does not cancel `helperPID` before `newDetachHarness`'s `t.Cleanup` drains `h.wg.Wait()`) and register a `t.Cleanup` that kills `cmd.Process` directly and waits on `<-done` before returning. Raise `newDetachHarness`'s `DefaultLockHandoffTimeout`, `waitSpawn`, and `waitResult` bounds from `3s` to `10s`.
     - In `TestShipSubprocessHelperProcess` and `TestExecuteShipSubprocessSucceedsWhenDescendantHoldsPipes` (`workflow_test.go`), write `grandchild-short`'s PID to `shipHelperPIDFileEnv` and kill/reap the grandchild in `t.Cleanup` so no `shipmentclose.test.exe` child process ever outlives the test and blocks Windows test-binary removal.

### 4.5 Decision D5 — `references/go.mod` Module Boundary, Test-Graph Exclusion, and `.golangci.yml` Alignment (`3420320E`, `A20B041A`)

* **Chosen Direction**:
  1. Create `references/go.mod` (`module github.com/softwaresalt/GSD/references\n\ngo 1.24.0\n`) in the GSD repository's `references/` directory (outside all submodule worktrees) so Go's `./...` package pattern matching at the repository root treats `references/` as a separate module boundary and never descends into `references/awesome-copilot/cookbook/copilot-sdk/go/recipe` or any other initialized submodule under `references/`.
  2. Update `internal/testgraph/testgraph.go` (`ignoredWalkDirs` and `buildGoGraph`) to exclude `"references": true` and skip any non-root subdirectory containing its own `go.mod` file, with regression tests in `internal/testgraph/testgraph_test.go`.
  3. Create a root `.golangci.yml` (`version: "2"`, `run.modules-download-mode: readonly`, `issues`/`linters` `exclusions.paths: ["^references/"]`, and inline comments documenting the Go compiler export-data v5 compatibility requirement when `go env GOVERSION` is newer than the Go version used to build `golangci-lint`), backed by a hermetic validation test in `internal/gates/golangci_config_test.go`.

### 4.6 Decision D6 — Dual Stage + Ship Disposition for Historical Provenance & Data-Currency Items (`264A3836`, `28320D0E`, `45CCBF59`, `399B5BEE`)

* **Chosen Direction**:
  1. **Stage-Owned Artifacts (reconciled directly by Stage in this session per P-010)**:
     - `docs/plans/2026-11-10-line-ending-checksum-containment-and-sync-main-plan.md` (`264A3836`, `28320D0E`)
     - `docs/decisions/2026-11-10-line-ending-checksum-containment-and-sync-main-deliberation.md` (`28320D0E`, `45CCBF59`)
     - `docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md` (`28320D0E`)
     - `docs/reviews/2026-09-27-agent-skill-frontmatter-conformity-plan-review.md` (`45CCBF59`)
     - `docs/memory/2026-11-11/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md` (`28320D0E`, preserving `docs/archive/memory/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md` byte-identical to its P-020 pre-compaction source blob).
  2. **Ship-Executed `harness-surface:none` Docs-Route Task (`231.007-T`)**:
     - Harvest `231.007-T` (`harness-surface:none`, `docs-route candidate`) owning `docs/closure/2026-11-11-historical-checkpoint-and-provenance-disposition.md` (named so it does not match `AttributeClosureCandidate`'s `<date>-<id>-s-` pattern).
     - Records the explicit local-only provenance and committed post-U4 resolving replacement mapping for resolved checkpoint `.backlogit/checkpoints/checkpoint-20261111-045849.json` (`399B5BEE`) without modifying the historical checkpoint JSON itself, and attests the completed `264A3836`, `28320D0E`, `45CCBF59`, and `399B5BEE` dispositions.
