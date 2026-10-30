---
title: "Cascade-Close Engine Compatibility Registry, Contemporaneous Engine Probe, Verification Hardening, and Stranded Deliberation Retirement Plan"
description: "Deliver the backlogit engine-behavior compatibility registry and verify-workspace drift probe (8928EC67, 62C1E11E, D1B35CEC), contemporaneous CLI version probe and pre-invocation re-probe in gsd shipment cascade-close (AE9B9055, D1B35CEC, 7B196DD3, 808566C7), Go-port cascade verification and INV-12 disposition planner hardening (E791FB0A, D6CCDE2C, D7E68F84, 808566C7), authorize window/timeout calibration, --replace-pre-close failed-attempt supersession, and --recover ordering/fact accuracy (69CE3329, 76120114, 92CCBA85, E99F6EC9), and policy/skill/runbook/manifest alignment (33004C12)"
doc_type: plan
date: 2026-10-30
plan_id: "cascade-close-engine-probe-and-registry"
artifact_version: 1
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "219-F"
shipment_id: "226-S"
deliberation_path: "docs/decisions/2026-10-30-cascade-close-engine-probe-and-registry-deliberation.md"
source_history:
  - "created revision 1 from deliberation docs/decisions/2026-10-30-cascade-close-engine-probe-and-registry-deliberation.md covering stash entries 8928EC67, 62C1E11E, AE9B9055, D1B35CEC, 7B196DD3, E791FB0A, D6CCDE2C, D7E68F84, 69CE3329, 76120114, 92CCBA85, E99F6EC9, 808566C7, and 33004C12"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-30-cascade-close-engine-probe-and-registry-plan-review-attempt-01.md"
  - "updated to revision 2 to remediate PR #54 Copilot review thread PRRT_kwDOVWDC_s6x1OH8 (add 219.003-T as a prerequisite of 219.002-T because 219.002-T reads preClass.QualifyingFeatureIDs and preClass.OutOfManifestDescendantIDs introduced by 219.003-T)"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/review-history/2026-10-30-cascade-close-engine-probe-and-registry-plan-review-attempt-02.md"
review_manifest: docs/reviews/2026-10-30-cascade-close-engine-probe-and-registry-plan-review.md
---

# Implementation Plan: Cascade-Close Engine Compatibility Registry, Contemporaneous Engine Probe, Verification Hardening, and Stranded Deliberation Retirement (`226-S` / `219-F`)

## Problem Frame

Fourteen stash entries (`8928EC67`, `62C1E11E`, `AE9B9055`, `D1B35CEC`, `7B196DD3`, `E791FB0A`, `D6CCDE2C`, `D7E68F84`, `69CE3329`, `76120114`, `92CCBA85`, `E99F6EC9`, `808566C7`, and `33004C12`) were deliberated in `docs/decisions/2026-10-30-cascade-close-engine-probe-and-registry-deliberation.md` (`CAP-7`):

1. **`8928EC67` (`high` / `feature`) + `62C1E11E` (`medium` / `task`) + `D1B35CEC` (`medium` / `task`)**: Generalize the single-constant cascade engine-semantics gate into a workspace-wide `BacklogitEngineCompatibilityRegistry` (`internal/gates/engine_registry.go`) covering `shipment_ship_flat_cascade`, `shipment_claim_cascade` (`62C1E11E`), `archive_item_single_artifact`, `archived_ids_transition_log`, `stash_archive_non_destructive`, and `checkpoint_schema_v1`, with verified minor lines `["1.11", "1.12"]`, released-builds-only version validation (`AssessCascadeEngineSemantics`), 2x2 close-path selection (`SelectClosePath`), and a `gsd verify-workspace` targeted check (`backlogit_engine_compatibility`).
2. **`AE9B9055` (`medium` / `bug`) + `D1B35CEC` (`medium` / `task`) + `7B196DD3` (`low` / `task`) + `808566C7` (`medium` / `bug`, part 2)**: Replace the hardcoded `engineVerdict := "VERIFIED"` literal in `internal/shipmentclose/workflow.go` (`RunClassifyOnly` and `RunCascadeClose`) with a contemporaneous CLI probe (`ProbeBacklogitVersionFunc`, `backlogit version --no-update-check --format json`) and pre-invocation re-probe against `VerifiedCascadeEngineMinorLines` (`1.11`, `1.12`), failing closed to `SAFE_CLOSE` (`ExitSafeCloseSelected = 3`, `ENGINE_SEMANTICS_UNVERIFIED`) on `--classify-only` when unverified and halting with `ExitRevalidationDrift = 4` on pre-invocation re-probe mismatch, and recording `pre_close.classifier_verdict`, `pre_close.qualifying_feature_ids`, `pre_close.engine_semantics`, `pre_close.close_path_selection`, `pre_close.linked_deliberation_disposition`, and `pre_close.out_of_manifest_descendants` in `docs/closure/evidence/{S}-{F}-close-evidence.json`.
3. **`E791FB0A` (`high` / `bug`) + `D6CCDE2C` (`medium` / `bug`) + `D7E68F84` (`medium` / `bug`) + `808566C7` (`medium` / `bug`, part 1)**:
   - Enforce the P-015 INV-6 non-manifest descendant inertness allowlist (`location == "archive"` and exact parsed string `status == "archived"`, no torn/duplicate records) over the transitive `parent_id` descendant walk from each qualifying root feature member in `EvaluateShipmentCascadeEligibility` (`internal/gates/shipment_closure.go`).
   - Distinguish `inert_already_archived` (`status == "archived"`) from `archive_resident_done` (`location == "archive"` and `status == "done"`) in `EvaluateShipmentCascadeEligibility` and `SimulateCascadeShipSemantics`.
   - Snapshot and verify byte-invariance of out-of-manifest descendants and disposition-set linked deliberations in `BuildCascadeEvidenceBundle` (`internal/gates/cascade_evidence.go`), remove the obsolete pre-1.11 `POSTCONDITION_DELIBERATION_UNARCHIVED` failure check during `execute_cascade_ship`, and update the `DiagnoseCascadeResult` pass summary to distinguish newly archived/normalized members from pre-archived byte-identical members (`808566C7`).
   - Implement `ComputeLinkedDeliberationDisposition` in `internal/gates/shipment_closure.go` with the closed 8-value `LinkedDeliberationOutcome` enum (`retained_read_error`, `retained_ambiguous`, `already-archived`, `retained_engine_unverified`, `retained_live_status`, `retained_shared_reference`, `retained_description_mention`, `archived`), scanning all three link sources (`source_deliberation_id`, description body regex, frontmatter `references`), enforcing the non-live status allowlist (`D6CCDE2C`), and retaining archive-resident non-`archived` records and `source_stash_id`-linked deliberations (`D7E68F84`).
4. **`69CE3329` (`medium` / `bug`) + `76120114` (`medium` / `bug`) + `92CCBA85` (`medium` / `bug`) + `E99F6EC9` (`medium` / `bug`)**:
   - Raise `DefaultAuthorizeValiditySeconds` to `120`s and `DefaultAuthorizeWindowSeconds` to `180`s in `internal/shipmentclose/`, configurable via `GSD_CASCADE_AUTHORIZE_VALIDITY_SECONDS` and scaled by `ResolveAuthorizeValiditySeconds(probeLatency)`, and add `ComputeCascadeTimeoutBudget(artifactCount int, hostLoaded bool) int`.
   - Record `mutation_state` (`"none"`, `"completed"`, `"indeterminate"`) on `post_close` evidence records and allow `RunClassifyOnly(..., replacePreClose=true)` to supersede a finalized `post_close` record whose `mutation_state == "none"` (when shipment remains in `queue/` with zero member mutations), preserving a backup copy at `docs/closure/evidence/{S}-{F}-close-evidence.superseded-{old_run_id}.json` (`92CCBA85`).
   - Fix `RecoverCascadeClose` (`internal/shipmentclose/workflow.go`) to run read-only reconstruction/eligibility checks before `TombstonePairLock` so an `ExitRecoveryRefused (10)` refusal never tombstones the lock; clean up recovery locks deterministically; record `nil` / `"unknown"` rather than fabricated `UTCNow()` / `0` when unobserved; and check `TruncationMarker` stream caps on finalize and recovery (`E99F6EC9`).
5. **`33004C12` (`low` / `task`) + Policy/Skill/Docs/Manifest Alignment**:
   - Align `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.github/skills/shipment-reconcile/SKILL.md`, `docs/engine-line-verification.md`, `docs/backlogit-compatibility-matrix.md`, and `.gsd/harness-manifest.yaml` checksums (`Verified engine-semantics lines: 1.11, 1.12`, registry references, 120s authorize validity, `--replace-pre-close` `mutation_state: none` supersession, and single retry routing on `never_started`), and retire stranded deliberations `038-DL`, `045-DL`, and `035-DL` via `backlogit_archive_item` at Stage Step 5.6.

## Requirements & Traceability Matrix

| Requirement ID | Source Stash / Thread | Description | Target Unit |
|---|---|---|---|
| **R1** | `8928EC67`, `62C1E11E`, `D1B35CEC` | Implement `BacklogitEngineCompatibilityRegistry` (6 entries including `shipment_claim_cascade` and `archive_item_single_artifact`), `VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}`, `AssessCascadeEngineSemantics` (released `X.Y.Z`/`vX.Y.Z` builds only), `SelectClosePath`, `ProbeBacklogitVersionCLI` (`ProbeBacklogitVersionFunc`), and `EvaluateEngineRegistryCompatibility` in `internal/gates/engine_registry.go`, and wire `backlogit_engine_compatibility` into `VerifyWorkspaceMap` (`internal/verifyworkspace/verify.go`) | Unit 1 (`219.001-T`) |
| **R2** | `AE9B9055`, `D1B35CEC`, `7B196DD3`, `808566C7` (part 2) | Replace hardcoded `engineVerdict := "VERIFIED"` in `RunClassifyOnly` and `RunCascadeClose` (`internal/shipmentclose/workflow.go`) with contemporaneous `ProbeBacklogitVersionFunc` + `AssessCascadeEngineSemantics` + `SelectClosePath` and pre-invocation re-probe (failing closed to `ExitSafeCloseSelected = 3` on `UNVERIFIED` and `ExitRevalidationDrift = 4` on re-probe drift), and emit `pre_close.classifier_verdict`, `pre_close.qualifying_feature_ids`, `pre_close.engine_semantics`, `pre_close.close_path_selection`, `pre_close.linked_deliberation_disposition`, and `pre_close.out_of_manifest_descendants` | Unit 2 (`219.002-T`) |
| **R3** | `E791FB0A`, `D6CCDE2C`, `D7E68F84`, `808566C7` (part 1) | Enforce transitive `parent_id` descendant walk and strict `status == "archived"` allowlist in `EvaluateShipmentCascadeEligibility`; distinguish `inert_already_archived` from `archive_resident_done`; verify out-of-manifest descendant and linked-deliberation byte-invariance and remove `POSTCONDITION_DELIBERATION_UNARCHIVED` during `execute_cascade_ship` in `BuildCascadeEvidenceBundle`/`DiagnoseCascadeResult`; update `DiagnoseCascadeResult` pass summary wording; and implement `ComputeLinkedDeliberationDisposition` with 3 link sources, status allowlist (`D6CCDE2C`), and archive-resident/stash-link guards (`D7E68F84`) | Unit 3 (`219.003-T`) |
| **R4** | `69CE3329`, `76120114`, `92CCBA85`, `E99F6EC9` | Add `DefaultAuthorizeValiditySeconds = 120`, `DefaultAuthorizeWindowSeconds = 180`, `ResolveAuthorizeValiditySeconds`, and `ComputeCascadeTimeoutBudget` in `internal/shipmentclose/primitives.go`; record `mutation_state` and allow `RunClassifyOnly(..., replacePreClose=true)` to supersede `post_close` records with `mutation_state == "none"` (with backup copy); and fix `RecoverCascadeClose` to run read-only checks before `TombstonePairLock`, clean up recovery locks, record `nil`/`"unknown"` for unobserved facts, and check `TruncationMarker` stream caps | Unit 4 (`219.004-T`) |
| **R5** | `8928EC67`, `76120114`, `808566C7`, `33004C12` | Update `workflow-policies.md(.tmpl)`, `shipment-reconcile/SKILL.md(.tmpl)`, `docs/engine-line-verification.md`, `docs/backlogit-compatibility-matrix.md`, and `.gsd/harness-manifest.yaml` checksums (`Verified engine-semantics lines: 1.11, 1.12`, registry references, 120s authorize validity, `--replace-pre-close` `mutation_state: none` supersession, single retry on `never_started`) | Unit 5 (`219.005-T`) |

## Implementation Units

### Unit 1 (`219.001-T`): Backlogit Engine-Behavior Compatibility Registry & `verify-workspace` Drift Probe

* **Source Stash IDs**: `8928EC67` (`high` / `feature`), `62C1E11E` (`medium` / `task`), `D1B35CEC` (`medium` / `task`)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: None
* **Files Affected**:
  * `internal/gates/engine_registry.go` (new)
  * `internal/gates/engine_registry_test.go` (new)
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/verify_test.go`
* **Changes Required**:
  1. **`internal/gates/engine_registry.go`**:
     - Define `VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}`.
     - Define `EngineBehaviorEntry` (`ID`, `AssumedBehavior`, `VerifiedMinorLines`, `EngineCommit`, `EngineTest`, `ContractSurfaces`, `FallbackOnUnverified`) and `BacklogitEngineCompatibilityRegistry` containing the six canonical entries:
       1. `shipment_ship_flat_cascade` (`1.11`, `1.12`; `5a4b70dd` / `718e710`, `TestUArchiveCandidateFlat_UnlistedLinkedDeliberationIsUntouched`; P-015 / `shipment-reconcile` Cascade Close Sub-Procedure; fallback `SAFE_CLOSE` with `ENGINE_SEMANTICS_UNVERIFIED`)
       2. `shipment_claim_cascade` (`1.10`, `1.11`, `1.12`; P-002.7 Claim-Cascade Gate, absorbing `62C1E11E`; fallback `VERIFY_MEMBER_STATUS_AFTER_CLAIM`)
       3. `archive_item_single_artifact` (`1.11`, `1.12`; `internal/core/archive.go` `ArchiveItem`; P-015 `SAFE_CLOSE` and INV-12 Linked-Deliberation Disposition; fallback `VERIFY_AFTER_EACH_SINGLE_ARCHIVE`)
       4. `archived_ids_transition_log` (`1.10`, `1.11`, `1.12`; `internal/core/shipment_lifecycle.go` `archiveItems`; P-015 two-set `allowed_ids`/`required_ids` gate)
       5. `stash_archive_non_destructive` (`1.11`, `1.12`; `internal/core/stash.go`; Stage P-021 C5/C6 duplicate archival & Step 5.6)
       6. `checkpoint_schema_v1` (`1.11`, `1.12`; `CheckpointV1`; Stage/Ship/Orchestrator crash-resumption protocol)
     - Implement `AssessCascadeEngineSemantics(probeSurface, expectedSurface, version, commit string) EngineSemanticsDecision`:
       - Require `probeSurface != ""` and `probeSurface == expectedSurface` (`"cli"` or `"mcp"`).
       - Validate `version` against strict released semver `^v?(\d+)\.(\d+)\.(\d+)$` (no pre-release `-rc`/`-alpha`/`-dev`, no `+dirty` build metadata, no `-N-gSHA` pseudo-version).
       - Check that `fmt.Sprintf("%s.%s", major, minor)` is present in `VerifiedCascadeEngineMinorLines` (`1.11`, `1.12`) and verified in `BacklogitEngineCompatibilityRegistry` for `shipment_ship_flat_cascade` and `archive_item_single_artifact`.
       - Return `EngineSemanticsDecision{ProbeSurface: probeSurface, Version: version, Commit: commit, MinorLine: minorLine, EngineVerdict: "VERIFIED"|"UNVERIFIED", ReasonCode: "ENGINE_SEMANTICS_VERIFIED"|"ENGINE_SEMANTICS_UNVERIFIED", VerifiedMinorLines: VerifiedCascadeEngineMinorLines}`.
     - Implement `SelectClosePath(classifierVerdict, classifierReason string, engineDecision EngineSemanticsDecision) ClosePathSelection` implementing the 2x2 selection table (`CASCADE` + `VERIFIED` -> `selected_close_path: "cascade"`, `reason_code: classifierReason`; `CASCADE` + `UNVERIFIED` -> `selected_close_path: "safe_close"`, `reason_code: "ENGINE_SEMANTICS_UNVERIFIED"`; `SAFE_CLOSE` + `*` -> `selected_close_path: "safe_close"`, `reason_code: classifierReason`).
     - Implement `ProbeBacklogitVersionCLI(binaryPath string, timeout time.Duration) (version, commit string, latency time.Duration, err error)` and injectable `ProbeBacklogitVersionFunc = ProbeBacklogitVersionCLI` running `<binaryPath> version --no-update-check --format json` with `context.WithTimeout` and extracting `version` (or `current`) and `commit`.
     - Implement `EvaluateEngineRegistryCompatibility(version, commit, surface string) EngineRegistryProbeReport` checking all six `BacklogitEngineCompatibilityRegistry` entries against the probed version.
  2. **`internal/verifyworkspace/verify.go`**:
     - When `registry["tool_name"] == "backlogit"`, run `checkBacklogitEngineCompatibility` and record `targetedChecks["backlogit_engine_compatibility"]`:
       - If the `backlogit` binary is found on `PATH` (or `GSD_BACKLOGIT_BIN`), probe its version via `gates.ProbeBacklogitVersionFunc` and evaluate `gates.EvaluateEngineRegistryCompatibility`. Record `ok: true`, `probed: true`, `version`, `commit`, `engine_verdict`, and `unverified_entries`. If any registry entry is unverified for the installed version, append an advisory warning (`kind: "backlogit-engine-version-unverified"`) so operators see drift before destructive operations run without breaking hermetic/CI environments that pin older structural-check binaries (`v1.9.0` in `ci.yml`).
       - If `backlogit` is not on `PATH` (e.g., hermetic unit test temp dirs), record `ok: true`, `probed: false`, `status: "binary_not_installed"`.
  3. **`internal/gates/engine_registry_test.go` & `internal/verifyworkspace/verify_test.go`**:
     - Unit tests covering `AssessCascadeEngineSemantics` (released `1.11.0`, `v1.11.7`, `1.12.0` -> `VERIFIED`; `1.10.1`, `1.13.0`, `1.12.0-rc1`, `1.12.0+dirty`, `v1.11.0-829-ga623b0af`, surface mismatch `mcp` vs `cli`, empty version -> `UNVERIFIED`), `SelectClosePath` (all 4 quadrants), `EvaluateEngineRegistryCompatibility`, and `VerifyWorkspace` `backlogit_engine_compatibility` check.
* **Verification**:
  * `go test -v ./internal/gates -run TestEngineRegistry`
  * `go test -v ./internal/verifyworkspace -run TestVerifyWorkspace`

### Unit 2 (`219.002-T`): Contemporaneous Engine Probe, Pre-Invocation Re-Probe, and `pre_close` Evidence Contract in `internal/shipmentclose/workflow.go`

* **Source Stash IDs**: `AE9B9055` (`medium` / `bug`), `D1B35CEC` (`medium` / `task`), `7B196DD3` (`low` / `task`), `808566C7` (`medium` / `bug`, part 2)
* **Size / Complexity**: `M` / `medium` (~1.5 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `219.001-T`, `219.003-T` (`blocks` — `219.001-T` introduces `ProbeBacklogitVersionFunc`, `AssessCascadeEngineSemantics`, and `SelectClosePath` in `internal/gates/engine_registry.go`, and `219.003-T` introduces `QualifyingFeatureIDs` and `OutOfManifestDescendantIDs` on `CascadeEligibilityResult` in `internal/gates/shipment_closure.go`)
* **Files Affected**:
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/shipmentclose_test.go`
* **Changes Required**:
  1. **`internal/shipmentclose/workflow.go`**:
     - In `RunClassifyOnly` and `RunCascadeClose`, replace the hardcoded `engineVerdict := "VERIFIED"` with a contemporaneous call to `gates.ProbeBacklogitVersionFunc(resolved.Path, 30*time.Second)` + `gates.AssessCascadeEngineSemantics("cli", "cli", ver, commit)` and `gates.SelectClosePath(rawClassifierVerdict, preClass.ReasonCode, engineDec)`.
     - In `RunClassifyOnly`:
       - When `preClass.EligibleForCascadeShip` is true (`rawClassifierVerdict == "CASCADE"`) and `engineDec.EngineVerdict == "VERIFIED"`, set `selectedClosePath = "cascade"` and `exitCode = ExitOK (0)`.
       - When `engineDec.EngineVerdict == "UNVERIFIED"`, set `selectedClosePath = "safe_close"`, `engineVerdict = "UNVERIFIED"`, and `exitCode = ExitSafeCloseSelected (3)` (even when `rawClassifierVerdict == "CASCADE"`).
     - Populate `pre_close` in the evidence record (`RunClassifyOnly` and `RunCascadeClose`) with:
       - `classifier_verdict`: `rawClassifierVerdict` (`"CASCADE"` or `"SAFE_CLOSE"`),
       - `qualifying_feature_ids`: `preClass.QualifyingFeatureIDs` (sorted slice, empty when `rawClassifierVerdict != "CASCADE"`),
       - `engine_semantics`: `engineDec.ToMap()` (`probe_surface`, `version`, `commit`, `minor_line`, `engine_verdict`, `reason_code`, `verified_minor_lines`),
       - `close_path_selection`: `closeSel.ToMap()` (`classifier_verdict`, `engine_verdict`, `selected_close_path`, `reason_code`),
       - `linked_deliberation_disposition`: `delibPlan.ToMap()`,
       - `out_of_manifest_descendants`: snapshots of `preClass.OutOfManifestDescendantIDs`.
     - In `RunCascadeClose`:
       - If a prior `pre_close` evidence record exists on disk, inspect its `selected_close_path`, `classifier_verdict`, and `pre_close.engine_semantics`. If the prior `pre_close` record selected `"cascade"` and the fresh classification or engine probe differs (`!preClass.EligibleForCascadeShip`, `engineDec.EngineVerdict != "VERIFIED"`, or exact `(probe_surface, version, commit, engine_verdict)` mismatch against the prior `pre_close.engine_semantics`), halt immediately with `ExitRevalidationDrift (4)` (`HALT — cascade pre-invocation revalidation drift detected`) without writing or mutating anything!
       - During pre-invocation revalidation in `RunCascadeClose`, re-run `gates.EvaluateShipmentCascadeEligibility`, `gates.PlanLinkedDeliberationDispositions`, and `gates.ProbeBacklogitVersionFunc(opts.Resolved.Path, 30*time.Second)`, and verify exact equality of `(probe_surface, version, commit, engine_verdict)` against the initial probe; any difference or re-probe error halts with `ExitRevalidationDrift (4)`.
  2. **`internal/shipmentclose/shipmentclose_test.go`**:
     - Default `gates.ProbeBacklogitVersionFunc` in test setup or provide deterministic test stubs returning `("1.12.0", "718e710", 5*time.Millisecond, nil)` so existing and new tests are hermetic without requiring an external `backlogit` binary on `PATH`.
     - Add unit tests verifying:
       - `1.11.0` and `1.12.0` probe -> `engine_verdict: "VERIFIED"`, `selected_close_path: "cascade"`, `ExitOK (0)`, with `pre_close.engine_semantics`, `pre_close.classifier_verdict`, `pre_close.qualifying_feature_ids`, `pre_close.close_path_selection`, and `pre_close.linked_deliberation_disposition` populated.
       - Unverified version (`1.13.0`, `1.12.0+dirty`) or probe error on `--classify-only` -> `classifier_verdict: "CASCADE"`, `engine_verdict: "UNVERIFIED"`, `selected_close_path: "safe_close"`, `ExitSafeCloseSelected (3)`.
       - Pre-invocation engine re-probe drift (version or commit changed between `--classify-only` / initial probe and pre-invocation re-probe) -> `ExitRevalidationDrift (4)` with zero subprocess execution.
* **Verification**:
  * `go test -v ./internal/shipmentclose -run TestEngineProbe`

### Unit 3 (`219.003-T`): Go-Port Cascade Verification & INV-12 Disposition Planner Hardening in `internal/gates/`

* **Source Stash IDs**: `E791FB0A` (`high` / `bug`), `D6CCDE2C` (`medium` / `bug`), `D7E68F84` (`medium` / `bug`), `808566C7` (`medium` / `bug`, part 1)
* **Size / Complexity**: `M` / `medium` (~1.75 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `219.001-T`
* **Files Affected**:
  * `internal/gates/shipment_closure.go`
  * `internal/gates/cascade_evidence.go`
  * `internal/gates/linked_deliberations_test.go`
  * `internal/gates/gates_test.go`
* **Changes Required**:
  1. **Transitive `parent_id` Descendant Walk & Strict `status == "archived"` Allowlist (`internal/gates/shipment_closure.go`, `E791FB0A` item 1)**:
     - Add `QualifyingFeatureIDs []string` and `OutOfManifestDescendantIDs []string` to `CascadeEligibilityResult` (and serialize both in `ToMap()`).
     - Build a complete workspace child index across `.backlogit/queue/` and `.backlogit/archive/` by unioning explicit `children` lists on parent items with reverse `parent_id` links from every item file in `queue/` and `archive/`.
     - For each qualifying root feature member (`artifact_type == "feature"` and `parent_id == nil`), walk its transitive descendants via BFS/DFS and collect all descendant IDs outside `closure_scope(S)` (`manifestSet[id] == false` and `id != shipmentID`) into sorted `OutOfManifestDescendantIDs`.
     - Enforce the P-015 INV-6 allowlist predicate on every out-of-manifest descendant:
       - Must resolve via `LocateItemFile` to `location == "archive"` (never `"queue"`, `"corrupt"`, or `"missing"` when discovered on disk), and its raw YAML `status` field must be a `string` equal to `"archived"` (`statusStr, ok := fm["status"].(string); ok && statusStr == "archived"` — no `strings.TrimSpace` or casefolding broadening).
       - Any out-of-manifest descendant in `queue/`, torn/corrupt, or in `archive/` with `status != "archived"` (e.g., `status: done` or non-string `status: true`) is appended to `UnsafeExtraLiveChildren` with `addReason("UNSAFE_EXTRA_LIVE_CHILDREN")`.
  2. **Archive-Resident `done` Member Classification (`internal/gates/shipment_closure.go`, `808566C7` item 2)**:
     - In `SimulateCascadeShipSemantics`, classify `location == "archive"` members with `status == "archived"` into `InertAlreadyArchived`, and `location == "archive"` members with `status == "done"` (relocated by `backlogit move --status done` but not yet `status: archived` per R-1) into `WouldMutateItems` (or a dedicated `ArchiveResidentDone []string` field serialized in `ToMap()`), accurately reflecting that the cascade transitions archive-resident `done` members to `status: archived`.
  3. **Post-Cascade Snapshot & Flat Deliberation Postcondition (`internal/gates/cascade_evidence.go`, `E791FB0A` items 2 & 3, `808566C7` item 1)**:
     - Add `PreOutOfManifestSnapshots []MemberEvidenceSnapshot`, `PostOutOfManifestSnapshots []MemberEvidenceSnapshot`, `PreDeliberationSnapshots []MemberEvidenceSnapshot`, and `PostDeliberationSnapshots []MemberEvidenceSnapshot` to `BuildCascadeEvidenceOptions` and `CascadeEvidenceBundle`.
     - Verify in `BuildCascadeEvidenceBundle` that every out-of-manifest descendant and every disposition-set linked deliberation remains byte-identical (`postSnap.SHA256 == preSnap.SHA256` and `postSnap.Location == preSnap.Location`) across `execute_cascade_ship`; any change is appended to `MemberMutationsDetected` (`POSTCONDITION_MEMBER_MUTATED`).
     - In `DiagnoseCascadeResult`, remove the obsolete pre-1.11 check that triggered `POSTCONDITION_DELIBERATION_UNARCHIVED` when `deliberationPlan.Entries` contained `Action == "transition_and_archive"` during `execute_cascade_ship` (under the flat 1.11/1.12 contract, the cascade leaves linked deliberations untouched and INV-12 runs after `cascade-close`; keep `POSTCONDITION_DELIBERATION_UNARCHIVED` only when an explicit caller passes a post-INV-12 unapplied failure or corrupt deliberation).
     - Update the `DiagnoseCascadeResult` pass summary (`808566C7` item 1): count how many manifest members had identical pre/post `SHA256` (`unchangedCount`) vs. how many underwent expected archive transition/normalization (`transitionedCount = len(preSnaps) - unchangedCount`). When `transitionedCount == 0`, keep `"P-015 cascade closure verified for %s: shipment archived with archived_status='shipped' and all %d member(s) remained unmutated."`; when `transitionedCount > 0`, emit `"P-015 cascade closure verified for %s: shipment archived with archived_status='shipped' and all %d member(s) verified in archive (%d transitioned/normalized, %d pre-archived byte-identical; 0 unexpected mutations)."`
  4. **INV-12 `ComputeLinkedDeliberationDisposition` Planner Parity (`internal/gates/shipment_closure.go`, `E791FB0A`, `D6CCDE2C`, `D7E68F84`)**:
     - Expand `discoverLinkedDeliberations` (and add `ComputeLinkedDeliberationDisposition(workspace, shipmentID, engineVerdict, storageRoot string) DispositionPlanResult`) to scan all explicit manifest members across all three gsd-defined link sources:
       1. `custom_fields.source_deliberation_id` (plus `deliberation_id`, `source_deliberation`, `deliberations`, `linked_deliberations`), recording link kind `"source_deliberation_id"`;
       2. Markdown description body scanned with `\b(?:DL\d+|[0-9]+(?:\.[0-9]+)*-DL)\b`, recording link kind `"description"`;
       3. Frontmatter `references` list entries scanned with the same regex, recording link kind `"references"`;
       while excluding `shipmentID` and every ID in `closure_scope(S)` (H10).
     - Assign each discovered deliberation an `Outcome` from the closed 8-value `LinkedDeliberationOutcome` enum (`retained_read_error`, `retained_ambiguous`, `already-archived`, `retained_engine_unverified`, `retained_live_status`, `retained_shared_reference`, `retained_description_mention`, `archived`) and a `ReasonCode` on `DeliberationDispositionEntry`:
       - Dual-homed / corrupt / unreadable / symlink -> `Outcome: "retained_read_error"` (or `"retained_ambiguous"` when dual-homed across `queue/` and `archive/`).
       - `location == "archive"` and exact string `status == "archived"` -> `Outcome: "already-archived"`, `Action: "noop_already_archived"`.
       - `location == "archive"` and `status != "archived"` (`D7E68F84`) -> `Outcome: "retained_live_status"`, `ReasonCode: "archive_resident_status_not_archived"`, `Action: "retained"`.
       - `engineVerdict != ""` and `engineVerdict != "VERIFIED"` -> `Outcome: "retained_engine_unverified"`, `ReasonCode: "retained_engine_unverified"`, `Action: "retained"`.
       - Status allowlist (`D6CCDE2C`): require raw YAML `fm["status"]` to be a `string` in `NonLiveDeliberationStatusAllowlist` (`"queued"`, `"done"`, `"accepted"`, `"rejected"`, `"Harvested"`, `"Completed"`, `"Deferred"`, `"Superseded"`). If `status` is `"active"`, `"blocked"`, or `"review"`, return `Outcome: "retained_live_status"`, `ReasonCode: "retained_live_status"`; if `status` is missing, non-string (e.g. `bool`), or any other unknown string (e.g. `"Active"`, `"in-progress"`), fail closed to `Outcome: "retained_live_status"`, `ReasonCode: "unknown_or_invalid_status"`.
       - Engine stash-link guard (`D7E68F84`): if `custom_fields.source_stash_id` is non-empty on the deliberation, retain it (`Outcome: "retained_shared_reference"`, `ReasonCode: "retained_source_stash_link"`, `Action: "retained"`).
       - Shared-reference guard: if any live work item outside `closure_scope(S)`, any unshipped shipment outside `shipmentID`, or any active stash entry in `.backlogit/stash.jsonl` references `dlID`, retain it (`Outcome: "retained_shared_reference"`, `ReasonCode: "retained_shared_reference"`).
       - Weak-link guard: if `dlID` was linked only via `"description"` or `"references"` (not `"source_deliberation_id"`), retain it (`Outcome: "retained_description_mention"`, `ReasonCode: "retained_description_mention"`).
       - Otherwise -> `Outcome: "archived"`, `ReasonCode: "archived"`, `Action: "transition_and_archive"`.
  5. **Unit Tests (`internal/gates/linked_deliberations_test.go`, `internal/gates/gates_test.go`)**:
     - Add unit tests for transitive `parent_id` out-of-manifest descendant inertness allowlist (`status: "archived"` passes; `status: "done"` in `archive/`, `status: true`, or torn record fails closed with `UNSAFE_EXTRA_LIVE_CHILDREN`), flat post-cascade linked-deliberation byte-invariance (queued linked deliberation does not trigger `POSTCONDITION_DELIBERATION_UNARCHIVED` during `execute_cascade_ship`, while a mutated linked deliberation triggers `POSTCONDITION_MEMBER_MUTATED`), `DiagnoseCascadeResult` summary wording (`808566C7`), and `ComputeLinkedDeliberationDisposition` (`D6CCDE2C` unknown/non-string status allowlist, `D7E68F84` archive-resident non-`archived` and `source_stash_id` retention, H10 exclusion, and shared-reference scan).
* **Verification**:
  * `go test -v ./internal/gates -run "TestDiscoverLinkedDeliberations|TestComputeLinkedDeliberation|TestCascadeClassifier|TestCompareMemberSnapshots"`

### Unit 4 (`219.004-T`): Cascade-Close Authorize Window, Timeout Calibration, `--replace-pre-close` Failed-Attempt Supersession, and `--recover` Ordering/Fact Accuracy

* **Source Stash IDs**: `69CE3329` (`medium` / `bug`), `76120114` (`medium` / `bug`), `92CCBA85` (`medium` / `bug`), `E99F6EC9` (`medium` / `bug`)
* **Size / Complexity**: `M` / `medium` (~1.75 hours)
* **Harness Surface**: `harness-surface:harness-architect`
* **Dependencies**: `219.002-T`, `219.003-T`
* **Files Affected**:
  * `internal/shipmentclose/primitives.go`
  * `internal/shipmentclose/workflow.go`
  * `internal/shipmentclose/journal_persist.go`
  * `internal/shipmentclose/shipmentclose_test.go`
* **Changes Required**:
  1. **Authorize Validity & Timeout Calibration (`internal/shipmentclose/primitives.go`, `69CE3329`, `76120114`)**:
     - Define constants in `internal/shipmentclose/primitives.go`:
       - `DefaultAuthorizeValiditySeconds = 120` (raised from 30s so detached supervisor stalls of 40–60s under Windows Defender / heavy I/O do not expire before spawn)
       - `DefaultAuthorizeWindowSeconds = 180` (raised from 60s)
       - `ReferenceFixedSeconds = 800`
       - `ReferencePerArtifactSeconds = 45`
       - `HostLoadPerArtifactSeconds = 115`
     - Implement `ResolveAuthorizeValiditySeconds(probeLatency time.Duration) int`:
       - Check `GSD_CASCADE_AUTHORIZE_VALIDITY_SECONDS`; if set and parses to an integer in `[30, 600]`, use it.
       - Otherwise compute `adaptive := int(4*probeLatency.Seconds()) + 30` and return `max(DefaultAuthorizeValiditySeconds, min(600, adaptive))`.
     - Implement `ComputeCascadeTimeoutBudget(artifactCount int, hostLoaded bool) int`:
       - Compute `B = ceil(1.5 * (F + P * max(1, artifactCount)))` using `P = ReferencePerArtifactSeconds` (or `HostLoadPerArtifactSeconds` when `hostLoaded` is true), clamped to `[30, 3600]`.
  2. **`--replace-pre-close` Supersession of Failed `mutation_state: "none"` Records (`internal/shipmentclose/workflow.go`, `92CCBA85`)**:
     - In `RunCascadeClose`, compute and record `"mutation_state"` on `postCloseRecord`:
       - When `rc != 0` (or pre-mutation failure) AND `postCloseBundle.PostShipmentLocation == "queue"` AND `len(postCloseBundle.MemberMutationsDetected) == 0` AND all manifest members have identical pre/post `SHA256` and `Location`, set `postCloseRecord["mutation_state"] = "none"`.
       - When `finalExit == ExitOK`, set `postCloseRecord["mutation_state"] = "completed"`.
       - Otherwise set `postCloseRecord["mutation_state"] = "indeterminate"`.
     - In `RunClassifyOnly` when `replacePreClose == true` and `existing["phase"] == "post_close"`:
       - Check whether `existing["mutation_state"] == "none"` (and verify live on-disk state confirms the shipment is still in `queue/`).
       - If so, preserve the existing failed record by atomically writing its raw bytes to `docs/closure/evidence/{S}-{F}-close-evidence.superseded-{old_run_id}.json`, allow `RunClassifyOnly` to proceed, and record `"supersedes_run_id": existing["run_id"]` on the new `pre_close` evidence record!
       - If `existing["mutation_state"] != "none"` (or shipment is already in `archive/`), continue refusing with `ExitLocked (7)` (`cannot replace finalized post_close evidence record with mutation_state != none`).
  3. **`--recover` Ordering, Lock Cleanup, Fact Accuracy, and Stream Truncation (`internal/shipmentclose/workflow.go`, `internal/shipmentclose/journal_persist.go`, `E99F6EC9`)**:
     - **(a) Reconstruct/eligibility before lock takeover**: In `RecoverCascadeClose`, validate the `invoking` record, check lock liveness (`--confirm-owner-dead`), load/check the journal (`--confirm-engine-stopped`), and evaluate live postconditions (`ObserveShipmentState` / quiescence / event log attribution) *before* calling `TombstonePairLock`. If any check refuses recovery with `ExitRecoveryRefused (10)`, return immediately without tombstoning the lock!
     - **(b) Recovery lock acquisition & cleanup**: After `TombstonePairLock` (when `!opts.DryRun`), acquire a recovery `PairLock` (`mode: "recover"`) and `defer recLock.Release()` so the lock is always cleaned up after `WriteEvidenceRecord` completes; and if a prior `--recover` crashed after writing `post_close` but before releasing its `mode: "recover"` lock, allow a subsequent `--recover` (when the lock owner is provably dead) to clean up the orphaned recovery lock.
     - **(c) Honest unobserved facts (`nil` / `"unknown"`)**: In `RecoverCascadeClose`, inspect the journal (`LoadJournal(jDir)`) when present. Only populate `invocation.finished_at` and `invocation.exit_code` with concrete values when the journal reached a terminal state with a recorded `FinishedAtUTC` and `ExitCode` (`mode = "journal_complete"`). When reconstructing without a complete journal (`mode = "journal_partial"` or `"postconditions_only"`), set `invocation["finished_at"] = nil` and `invocation["exit_code"] = nil` and record `"finished_at": "unknown"` and `"exit_code": "unknown"` in `recovery.facts` (never fabricating `UTCNow()` or `0`).
     - **(d) Stream cap truncation check**: Add `WriteCappedStream(path string, data string) (bool, error)` in `internal/shipmentclose/journal_persist.go` that caps output at `StreamCapBytes` and appends `TruncationMarker` when truncated. Check for `TruncationMarker` (or `len(stderr) > StreamCapBytes`) in both `RunCascadeClose` and `RecoverCascadeClose`; when truncated during recovery, downgrade `recoveryMode` from `"journal_complete"` to `"journal_partial"` and record `"stderr_truncated": true` in `recovery.facts`.
  4. **Unit Tests (`internal/shipmentclose/shipmentclose_test.go`)**:
     - Add unit tests covering:
       - `ResolveAuthorizeValiditySeconds` (default 120s, env override, latency scaling) and `ComputeCascadeTimeoutBudget`.
       - `RunClassifyOnly(..., replacePreClose=true)` superseding a `post_close` record with `mutation_state: "none"` (verifying backup file `.superseded-{run_id}.json` and `supersedes_run_id`), while still refusing `mutation_state: "completed"` or `"indeterminate"`.
       - `RecoverCascadeClose` leaving the `.lock` file untouched when refusing with `ExitRecoveryRefused (10)` (e.g., missing journal without `--confirm-engine-stopped`).
       - `RecoverCascadeClose` recording `invocation.finished_at == nil`, `invocation.exit_code == nil`, and `recovery.facts.finished_at == "unknown"` on `postconditions_only` / `journal_partial`, and cleaning up its lock after writing `post_close`.
* **Verification**:
  * `go test -v ./internal/shipmentclose/...`

### Unit 5 (`219.005-T`): Policy, Skill, Runbook, Compatibility Matrix, and Manifest Checksum Alignment

* **Source Stash IDs**: `8928EC67`, `76120114`, `808566C7`, `33004C12`
* **Size / Complexity**: `S` / `low` (~1.0 hour)
* **Harness Surface**: `harness-surface:none` (templates, installed mirrors, documentation, and `.gsd/harness-manifest.yaml` only — zero `.go` files)
* **Dependencies**: `219.001-T`, `219.002-T`, `219.003-T`, `219.004-T`
* **Files Affected**:
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl`
  * `.github/skills/shipment-reconcile/SKILL.md`
  * `docs/engine-line-verification.md`
  * `docs/backlogit-compatibility-matrix.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/skills/shipment-reconcile/SKILL.md.tmpl` & `.github/skills/shipment-reconcile/SKILL.md`**:
     - Update the Engine-semantics gate token from `Verified engine-semantics lines: \`1.11\`` to `Verified engine-semantics lines: \`1.11\`, \`1.12\`` (matching `.github/policies/workflow-policies.md`).
     - Update self-hosting implementation references from `internal/gates/shipment_closure.py` to `internal/gates/shipment_closure.go` and `internal/gates/engine_registry.go`.
     - Document the calibrated 120s `DefaultAuthorizeValiditySeconds` (180s window, `GSD_CASCADE_AUTHORIZE_VALIDITY_SECONDS`), host-load timeout sizing (`P = 115s` under heavy host I/O), `--classify-only --replace-pre-close` supersession of failed `post_close` records with `mutation_state: "none"`, and when a single retry (or attached `--caller-wait` fallback) is permitted after `--poll` exit 2 `never_started` with `phase_written: pre_close`.
  2. **`templates/policies/workflow-policies.md.tmpl` & `.github/policies/workflow-policies.md`**:
     - In P-015, reference `BacklogitEngineCompatibilityRegistry` (`internal/gates/engine_registry.go`) as the authoritative registry delivered for `8928EC67` and add a policy amendment log entry.
  3. **`docs/engine-line-verification.md` & `docs/backlogit-compatibility-matrix.md`**:
     - Update `docs/engine-line-verification.md` to reference `internal/gates/engine_registry.go` (`VerifiedCascadeEngineMinorLines`), document the `1.12.0` (`718e710`) verification alongside `1.11.0` (`131577c`), and set the final token to `Verified engine-semantics lines: \`1.11\`, \`1.12\``.
     - Update `docs/backlogit-compatibility-matrix.md` to mark backlogit engine line `v1.12.0` as **Compatible now** (verified lines `1.11`, `1.12`) and document the `verify-workspace` `backlogit_engine_compatibility` targeted check.
  4. **`.gsd/harness-manifest.yaml`**:
     - Refresh the SHA-256 checksums for `.github/policies/workflow-policies.md` and `.github/skills/shipment-reconcile/SKILL.md` so `gsd verify-workspace --workspace . --json` exits 0 with 0 blockers.
* **Verification**:
  * `.\gsd.exe verify-workspace --workspace . --json`
  * `go test -v ./internal/verifyworkspace/...`

## Plan Hardening (`P-006`)

Because this plan modifies safety-critical closure gates (`internal/gates/`), the mutating `gsd shipment cascade-close` workflow (`internal/shipmentclose/`), `verify-workspace` (`internal/verifyworkspace/`), and paired policy/skill templates (`workflow-policies.md`, `shipment-reconcile/SKILL.md`), `requires_plan_hardening: "yes"` applies. Pre-mortem failure modes and embedded mitigations:

* **FM-1 (Hermetic test failure when `backlogit` binary is absent or mocked)**:
  * *Risk*: Replacing the hardcoded `engineVerdict := "VERIFIED"` in `RunClassifyOnly` and `RunCascadeClose` with a real CLI subprocess call (`backlogit version --no-update-check --format json`) could cause existing unit tests in `internal/shipmentclose/shipmentclose_test.go` (which pass a dummy `ResolvedBinary{Path: "backlogit"}` in temp directories) or `TestVerifyWorkspaceOnRepository` (in CI environments where `backlogit` may be `v1.9.0` or absent) to fail or select `SAFE_CLOSE`.
  * *Mitigation (embedded in Units 1 & 2)*:
    1. In `internal/gates/engine_registry.go`, `ProbeBacklogitVersionFunc` is an injectable package-level function variable. When `ResolveBacklogitBinaryFunc` is overridden or in `shipmentclose_test.go`, tests can inject a deterministic `ProbeBacklogitVersionFunc` stub, and `ProbeBacklogitVersionCLI` is tested with both real/mocked JSON outputs and failure modes.
    2. In `internal/verifyworkspace/verify.go`, `backlogit_engine_compatibility` records `ok: true` with `probed: false` when `backlogit` is not installed on `PATH`, and emits a non-blocking warning (keeping `ok: true` unless registry structure itself is corrupt) when a CI container has an older `backlogit` binary installed on `PATH`, so `TestVerifyWorkspaceOnRepository` remains 100% green in CI (`ci.yml` pins `v1.9.0`).
* **FM-2 (False-positive `UNSAFE_EXTRA_LIVE_CHILDREN` on manifest members during transitive `parent_id` walk)**:
  * *Risk*: Walking `parent_id` descendants from the covering root feature will visit the shipment's own manifest tasks (`219.001-T`..`219.005-T`), which often reside in `archive/` with `status: done` (relocated by `backlogit move --status done`, not yet `status: archived`). If the strict `status == "archived"` allowlist were applied to manifest members instead of only *out-of-manifest* descendants, every normal shipment would fail cascade eligibility!
  * *Mitigation (embedded in Unit 3)*: The strict `location == "archive" && status == "archived"` INV-6 allowlist is applied strictly to descendants **outside `closure_scope(S)`** (`!manifestSet[descID] && descID != shipmentID`). Explicit manifest members continue to use the manifest-member terminality rules (`status == "done"` or `"shipped"` or `"archived"` with terminal `archived_status`).
* **FM-3 (Unsafe supersession of a `post_close` record that actually mutated the backlog)**:
  * *Risk*: Allowing `--classify-only --replace-pre-close` to overwrite any `post_close` record could erase audit evidence of a real cascade mutation (`92CCBA85`).
  * *Mitigation (embedded in Unit 4)*: `RunClassifyOnly(..., replacePreClose=true)` may supersede an existing `post_close` record **only** when `existing["mutation_state"] == "none"` AND a live disk check confirms the shipment still resides in `queue/` AND the superseded record is preserved verbatim at `docs/closure/evidence/{S}-{F}-close-evidence.superseded-{old_run_id}.json` with `supersedes_run_id` recorded in the new `pre_close` record.
* **FM-4 (`--recover` tombstoning a lock before refusing with `ExitRecoveryRefused = 10`)**:
  * *Risk*: If `TombstonePairLock` runs before journal/engine-stopped/postcondition checks, a refused `--recover` call destroys the lock file and consumes the operator's `--confirm-owner-dead` assertion (`E99F6EC9` a).
  * *Mitigation (embedded in Unit 4)*: `RecoverCascadeClose` performs all read-only validation, liveness, journal, and postcondition checks *before* `TombstonePairLock`, so any `ExitRecoveryRefused (10)` return is 100% non-mutating.
* **FM-5 (Template / mirror / manifest checksum drift in Unit 5)**:
  * *Risk*: Editing `.github/policies/workflow-policies.md` or `.github/skills/shipment-reconcile/SKILL.md` without updating their `.tmpl` sources and `.gsd/harness-manifest.yaml` SHA-256 checksums will fail `gsd verify-workspace`.
  * *Mitigation (embedded in Unit 5)*: Unit 5 updates both template/mirror pairs and refreshes `.gsd/harness-manifest.yaml` checksums in the same task, verified with `.\gsd.exe verify-workspace --workspace . --json`.

## Dependency Graph & Execution Order

* `219.001-T` (Unit 1: Engine Compatibility Registry & `verify-workspace` probe) — root task, no dependencies.
* `219.003-T` (Unit 3: Go-Port Cascade Verification & INV-12 Disposition Planner in `internal/gates/`) — depends on `219.001-T` (adds `QualifyingFeatureIDs` and `OutOfManifestDescendantIDs` to `CascadeEligibilityResult`).
* `219.002-T` (Unit 2: Contemporaneous Engine Probe & `pre_close` Evidence Contract in `workflow.go`) — depends on `219.001-T` and `219.003-T` (consumes `ProbeBacklogitVersionFunc`/`AssessCascadeEngineSemantics`/`SelectClosePath` from `219.001-T` and `preClass.QualifyingFeatureIDs`/`preClass.OutOfManifestDescendantIDs` from `219.003-T`).
* `219.004-T` (Unit 4: Authorize Window, Timeout Calibration, `--replace-pre-close` Supersession, and `--recover` Hardening in `internal/shipmentclose/`) — depends on `219.002-T` and `219.003-T` (serializes edits to `internal/shipmentclose/workflow.go` and `shipmentclose_test.go`).
* `219.005-T` (Unit 5: Policy, Skill, Runbook, Compatibility Matrix, and Manifest Checksum Alignment) — depends on `219.001-T`, `219.002-T`, `219.003-T`, `219.004-T` (`harness-surface:none`).
