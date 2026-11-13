---
title: "Option 2 Implementation Plan: ART-02 Plan & Work-Item Soundness Linter (S2) and Ordered Escalation Chain (R2)"
description: "Implementation plan for Feature 232-F / Shipment 239-S harvesting C327A8DE (031-DL portfolio unit S2: ART-02 soundness linter) and C2EA31FA (040-DL D7 release R2: ordered escalation.chain dispatchability fallback) and recording the 238-S Stage data-currency reconciliations (C425C777, E3F687A1, 9DCE6DAE, 3F04A4C4, A503F95D, C06ED1AE, D20DC8E6, F7443620)."
doc_type: guide
source: docs/plans/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan.md
date: "2026-11-13"
plan_id: "s2-soundness-linter-and-r2-escalation-chain"
artifact_version: 1
revision: 1
plan_revision: 1
plan_review_cycles: 0
status: "draft"
requires_plan_hardening: "yes"
feature_id: "232-F"
shipment_id: "239-S"
stash_entries:
  - "C327A8DE"
  - "C2EA31FA"
  - "C425C777"
  - "E3F687A1"
  - "9DCE6DAE"
  - "3F04A4C4"
  - "A503F95D"
  - "C06ED1AE"
  - "D20DC8E6"
  - "F7443620"
compound_refs:
  - "docs/compound/2026-08-08-schema-mirror-mutated-in-place-without-version-bump.md"
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from stash entries C327A8DE and C2EA31FA (plus 238-S Stage data-currency follow-ups C425C777, E3F687A1, 9DCE6DAE, 3F04A4C4, A503F95D, C06ED1AE, D20DC8E6, F7443620) and deliberation docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan-review.md"
review_manifest: docs/reviews/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan-review.md
---

# Implementation Plan: ART-02 Plan & Work-Item Soundness Linter (`S2`) and Ordered Escalation Chain (`R2`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `232-F` (Shipment `239-S`), harvesting Option 2 (`C327A8DE` and `C2EA31FA`) and recording the completed Stage data-currency reconciliations from `238-S` (`C425C777`, `E3F687A1`, `9DCE6DAE`, `3F04A4C4`, `A503F95D`, `C06ED1AE`, `D20DC8E6`, `F7443620`) deliberated in `docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-ART02-DET` | `C327A8DE` (`031-DL` S2) | Implement `ART-02` (`internal/detectors/art/art02.go`) validating queued/active backlog task items for width budgets (`<= 3` files default), backticked `## File Budget` paths, `harness-surface:*` labels, non-empty `## Acceptance Criteria`, resolvable `parent_id`/`dependencies`/`references`, non-self/non-cyclic dependencies, and duplicate sibling titles under the same `parent_id`. | `U1` (`232.001-T`) |
| `R-ART02-CLI` | `C327A8DE` (`031-DL` S2) | Register `ART-02` alongside `ART-01` in `art.Register` (`internal/detectors/art/art01.go`) so `gsd gate pre-review --base <ref> --json` in `internal/cli/cli.go` executes both `ART-01` and `ART-02`. | `U2` (`232.002-T`) |
| `R-ESC-CHAIN` | `C2EA31FA` (`040-DL` D7 R2) | Extend `internal/modelrouting/resolver.go` with ordered `escalation.chain` (1..3 levels) under `<role>.escalation.chain`, dispatchability filtering (`unavailable_routes` / `unavailable_families`), per-level same-route guard against the acting role's route and earlier skipped levels, `AMBIGUOUS_ESCALATION_CONFIG` (H2 extended), and `ROUTING_ESCALATION_CHAIN_INVALID` (`max_cycles` rejected). | `U3` (`232.003-T`) |
| `R-ESC-SCHEMA` | `C2EA31FA` (`040-DL` D7 R2) | Publish `schemas/harness-config/1.4.0.schema.json` (preserving `1.3.0.schema.json` byte-identical), register `"1.4.0"` in `internal/schemacontracts/schemacontracts.go`, update `schemas/harness-config.schema.json` (`enum: ["1.3.0", "1.4.0"]`), and wire `CheckModelRoutingEscalationConfig` into `internal/verifyworkspace/verify.go`. | `U4` (`232.004-T`), `U5` (`232.005-T`) |
| `R-ESC-DOCS` | `C2EA31FA` (`040-DL` D7 R2) | Update `templates/instructions/escalation-protocol.instructions.md.tmpl`, `.github/instructions/escalation-protocol.instructions.md`, and `.gsd/harness-manifest.yaml` checksum with contract verification helpers in `internal/verifyworkspace/`. | `U6` (`232.006-T`), `U7` (`232.007-T`), `U8` (`232.008-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, uses **`labels: [harness-surface:harness-architect]`** (`1 .go` file + `1 _test.go` file + at most `1` schema/template/mirror/manifest file), and fits well within the 2-hour rule (`size: XS` or `S`, `complexity: low` or `medium`).

### Unit 1 (`232.001-T`): `ART-02` Plan & Work-Item Soundness Linter Detector in `internal/detectors/art/`

* **Covers**: `R-ART02-DET` (`C327A8DE`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/detectors/art/art02.go`
  - `internal/detectors/art/art02_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Create `internal/detectors/art/art02.go` (`package art`) defining `DetectorIDART02 = "ART-02"`, `DescriptionART02`, `DetectART02(ctx detectors.DetectorContext) []detectors.DetectorFinding` (returning `nil` in RED), `EntryART02() detectors.DetectorEntry`, and `RegisterART02(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error)`.
     - Create `internal/detectors/art/art02_test.go` with:
       * `TestART02SoundnessLinterDetectsViolationsAndPassesValidQueue`: constructs a temporary workspace with `.backlogit/queue/` and `.backlogit/archive/`, verifies `DetectART02` emits `0` findings on a valid 3-file task with `harness-surface:harness-architect`, backticked `## File Budget`, non-empty `## Acceptance Criteria`, existing `parent_id`/`dependencies`, and existing repo-relative `references:`, and emits findings (`DetectorID == "ART-02"`) for:
         1. width budget exceeded (`4` files in `## File Budget` when `max_files_per_task` is default `3`),
         2. un-backticked path in `## File Budget` (`- internal/foo/bar.go`),
         3. missing `harness-surface:*` label and empty `## Acceptance Criteria`,
         4. non-existent `parent_id`, non-existent `dependencies` ID, 2-node dependency cycle (`200.001-T <-> 200.002-T`), and missing repo-relative file in `references:` (while ignoring `stash:*`, `pr:*`, `commit:*`),
         5. duplicate `title` across two queued sibling tasks under the same `parent_id`.
       * `TestART02ZeroFindingsOnCurrentRepositoryQueue`: runs `DetectART02(detectors.NewDetectorContext(repoRoot))` against the repository root and asserts `0` findings.
  2. **GREEN phase (`build-feature`)**:
     - Implement `DetectART02`, `EntryART02`, and `RegisterART02` in `internal/detectors/art/art02.go` without modifying `internal/detectors/art/art02_test.go`.

### Unit 2 (`232.002-T`): Register `ART-02` in `art.Register` & Wire into `gsd gate pre-review`

* **Covers**: `R-ART02-CLI` (`C327A8DE`)
* **Dependencies**: `232.001-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: XS`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/detectors/art/art01.go`
  - `internal/cli/cli.go`
  - `internal/cli/cli_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add roster test `TestGatePreReviewRegistersART01AndART02(t *testing.T)` in `internal/cli/cli_test.go` asserting that `art.Register(nil)` registers both `"ART-01"` and `"ART-02"` (`reg.DetectorIDs()` contains `"ART-02"`), and that `runGatePreReview([]string{"--base", "HEAD", "--json"}, &stdout, &stderr)` exits `0` and emits a JSON report whose `outcomes` array includes both `detector_id: "ART-01"` and `detector_id: "ART-02"` (fails RED while `art.Register` only registers `ART-01`).
  2. **GREEN phase (`build-feature`)**:
     - Update `Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error)` in `internal/detectors/art/art01.go` to also call `RegisterART02(reg)` (and ensure `runGatePreReview` in `internal/cli/cli.go` passes `--workspace` or uses `art.Register(nil)` cleanly) without modifying `internal/cli/cli_test.go`.

### Unit 3 (`232.003-T`): Ordered `escalation.chain` Resolver & Extended H2 Ambiguity Guard in `internal/modelrouting/`

* **Covers**: `R-ESC-CHAIN` (`C2EA31FA` / `040-DL` D7 R2)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/modelrouting/resolver.go`
  - `internal/modelrouting/modelrouting_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/modelrouting/resolver.go`, add stub `ValidateEscalationChain(modelRouting map[string]any, role string) string` returning `""`.
     - In `internal/modelrouting/modelrouting_test.go`, add roster tests:
       * `TestResolveEscalationChainDispatchabilityAndSameRouteFallback`: tests (a) a 2-level `stage.escalation.chain` where level 0 matches Stage's own route (same-route no-op) and level 1 (`route: "architect"` or direct fields) is selected with `ResolutionChain` entries prefixed `stage.escalation.chain[1].*` and `len(Degraded) == 0`; (b) a 3-level `ship.escalation.chain` where level 0's `route` is in `model_routing.unavailable_routes` (or `model_family` in `model_routing.unavailable_families`), level 1 is same-route as level 0 or Ship's route, and level 2 is selected; (c) an exhausted chain where all levels are same-route or unavailable returns `ESCALATION_DEGRADED: same-route` (or `ESCALATION_DEGRADED: route-unavailable`); and (d) `EffectiveEscalationRoute` and `EffectiveEscalationContextTier` return the chain-selected values.
       * `TestValidateEscalationChainAmbiguityAndInvalidShapes`: tests that (a) `chain` alongside direct `model_family`/`model_provider`/`reasoning_effort`/`context_tier` on the same `<role>.escalation` block returns `AMBIGUOUS_ESCALATION_CONFIG`, (b) `chain` alongside a non-empty legacy flat `model_routing.escalation` causes `IsEscalationAmbiguous` to return `true` and `ResolveSite(..., "escalation", ...)` to return `AMBIGUOUS_ESCALATION_CONFIG`, and (c) `max_cycles`, empty `chain: []`, 4-level `chain`, non-slice `chain`, or level missing both `route` and route fields returns `ROUTING_ESCALATION_CHAIN_INVALID`.
  2. **GREEN phase (`build-feature`)**:
     - Implement `ValidateEscalationChain`, `EscalationBlockHasChain`, updated `NestedEscalationDeclared`, updated `IsEscalationAmbiguous`, chain resolution in `resolveEscalation`, and chain-aware `EffectiveEscalationRoute` / `EffectiveEscalationContextTier` in `internal/modelrouting/resolver.go` without modifying `internal/modelrouting/modelrouting_test.go`.

### Unit 4 (`232.004-T`): Publish `schemas/harness-config/1.4.0.schema.json` Mirror & Register `"1.4.0"` in `internal/schemacontracts/`

* **Covers**: `R-ESC-SCHEMA` part 1 (`C2EA31FA`)
* **Dependencies**: `232.003-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/schemacontracts/schemacontracts.go`
  - `internal/schemacontracts/schemacontracts_test.go`
  - `schemas/harness-config/1.4.0.schema.json`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add stub `SupportsEscalationChainSchemaVersion(version string) bool` returning `false` in `internal/schemacontracts/schemacontracts.go`.
     - Add roster test `TestHarnessConfig1_4_0EscalationChainSchemaAndPreserved1_3_0Mirror` in `internal/schemacontracts/schemacontracts_test.go` asserting:
       * `SupportsEscalationChainSchemaVersion("1.4.0") == true` and `SupportsEscalationChainSchemaVersion("1.3.0") == false`;
       * `schemas/harness-config/1.3.0.schema.json` is byte-identical to its pinned SHA-256 `9de9ffa9b439c0d885b84c2ef2cb10e96c034c74f97745e979dce463f911d0f8`;
       * `ResolveContractSchemaPath("config", root, map[string]any{"schema_version": "1.4.0"})` resolves to `schemas/harness-config/1.4.0.schema.json` and `SummarizeSchemaContract("config", ".gsd/config.yaml", map[string]any{"schema_version": "1.4.0"})["status"] == "current"`;
       * `jsonschema.ValidateFile` on `schemas/harness-config/1.4.0.schema.json` accepts a `1.4.0` config with `stage.escalation.chain` (1..3 levels) and rejects (a) `chain: []`, (b) 4-level `chain`, (c) `max_cycles: 2`, (d) `chain` + direct `model_family` on `stage.escalation`, and (e) `stage.escalation.chain` + non-empty flat `model_routing.escalation`.
  2. **GREEN phase (`build-feature`)**:
     - Create `schemas/harness-config/1.4.0.schema.json` and update `internal/schemacontracts/schemacontracts.go` (`KnownVersions` includes `"1.4.0"`, `SummarizeSchemaContract` treats `"1.4.0"` as `"current"` for `"config"`, and `SupportsEscalationChainSchemaVersion` returns `strings.TrimSpace(version) == "1.4.0"`) without modifying `internal/schemacontracts/schemacontracts_test.go`.

### Unit 5 (`232.005-T`): Update Root `schemas/harness-config.schema.json` & Wire `CheckModelRoutingEscalationConfig` in `internal/verifyworkspace/`

* **Covers**: `R-ESC-SCHEMA` part 2 (`C2EA31FA`)
* **Dependencies**: `232.004-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/verify_test.go`
  - `schemas/harness-config.schema.json`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add stub `CheckModelRoutingEscalationConfig(mr map[string]any) []string` returning `nil` in `internal/verifyworkspace/verify.go`.
     - Add roster test `TestVerifyWorkspaceEscalationChainValidation` in `internal/verifyworkspace/verify_test.go` asserting (a) `CheckModelRoutingEscalationConfig` returns errors on `AMBIGUOUS_ESCALATION_CONFIG` and `ROUTING_ESCALATION_CHAIN_INVALID` (`max_cycles`, empty `chain`, >3 levels) and returns `0` errors on a valid `stage.escalation.chain`, and (b) `schemas/harness-config.schema.json` validates both `schema_version: "1.3.0"` and `schema_version: "1.4.0"` configs with `escalation.chain` while rejecting ambiguous `chain` + direct fields or `max_cycles`.
  2. **GREEN phase (`build-feature`)**:
     - Implement `CheckModelRoutingEscalationConfig(mr map[string]any) []string` and wire it into `VerifyWorkspaceMap` (`targetedChecks["model_routing_escalation"]`) in `internal/verifyworkspace/verify.go`, and update `schemas/harness-config.schema.json` (`schema_version` `enum: ["1.3.0", "1.4.0"]`, `escalationChainLevel`, `nonEmptyEscalationBlock`, `stage.escalation.chain`, `ship.escalation.chain`) without modifying `internal/verifyworkspace/verify_test.go`.

### Unit 6 (`232.006-T`): Update `templates/instructions/escalation-protocol.instructions.md.tmpl` & Template Contract Check

* **Covers**: `R-ESC-DOCS` part 1 (`C2EA31FA`)
* **Dependencies**: `232.005-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: XS`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/contracts_test.go`
  - `templates/instructions/escalation-protocol.instructions.md.tmpl`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add stub `CheckEscalationProtocolTemplateContract(home string) []string` returning `[]string{"unimplemented"}` in `internal/verifyworkspace/verify.go`.
     - Add roster test `TestEscalationProtocolTemplateContract` in `internal/verifyworkspace/contracts_test.go` asserting `CheckEscalationProtocolTemplateContract(version.Home())` returns `0` errors and verifies `templates/instructions/escalation-protocol.instructions.md.tmpl` documents `escalation.chain`, `gsd routing resolve`, `AMBIGUOUS_ESCALATION_CONFIG`, `ROUTING_ESCALATION_CHAIN_INVALID`, and `max_cycles` rejection.
  2. **GREEN phase (`build-feature`)**:
     - Update `templates/instructions/escalation-protocol.instructions.md.tmpl` and implement `CheckEscalationProtocolTemplateContract(home string) []string` in `internal/verifyworkspace/verify.go` without modifying `internal/verifyworkspace/contracts_test.go`.

### Unit 7 (`232.007-T`): Update Installed `.github/instructions/escalation-protocol.instructions.md` Mirror & Mirror Contract Check

* **Covers**: `R-ESC-DOCS` part 2 (`C2EA31FA`)
* **Dependencies**: `232.006-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: XS`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/contracts_test.go`
  - `.github/instructions/escalation-protocol.instructions.md`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add stub `CheckEscalationProtocolInstalledMirror(home string) []string` returning `[]string{"unimplemented"}` in `internal/verifyworkspace/verify.go`.
     - Add roster test `TestEscalationProtocolInstalledMirror` in `internal/verifyworkspace/contracts_test.go` asserting `CheckEscalationProtocolInstalledMirror(version.Home())` returns `0` errors and verifies `.github/instructions/escalation-protocol.instructions.md` contains `escalation.chain`, `gsd routing resolve`, `AMBIGUOUS_ESCALATION_CONFIG`, `ROUTING_ESCALATION_CHAIN_INVALID`, and no stale `gpt-6-sol` or `claude-opus-5.5` workspace route claims.
  2. **GREEN phase (`build-feature`)**:
     - Update `.github/instructions/escalation-protocol.instructions.md` and implement `CheckEscalationProtocolInstalledMirror(home string) []string` in `internal/verifyworkspace/verify.go` without modifying `internal/verifyworkspace/contracts_test.go`.

### Unit 8 (`232.008-T`): Refresh `.gsd/harness-manifest.yaml` Checksum for `escalation-protocol.instructions.md` & Checksum Parity Check

* **Covers**: `R-ESC-DOCS` part 3 (`C2EA31FA`)
* **Dependencies**: `232.007-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: XS`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/contracts_test.go`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add stub `CheckEscalationProtocolManifestChecksum(home string) error` returning `errors.New("unimplemented")` in `internal/verifyworkspace/verify.go`.
     - Add roster test `TestEscalationProtocolManifestChecksum` in `internal/verifyworkspace/contracts_test.go` asserting `CheckEscalationProtocolManifestChecksum(version.Home()) == nil` (which verifies the `checksum` for `.github/instructions/escalation-protocol.instructions.md` in `.gsd/harness-manifest.yaml` matches the LF-normalized SHA-256 of `.github/instructions/escalation-protocol.instructions.md` on disk).
  2. **GREEN phase (`build-feature`)**:
     - Implement `CheckEscalationProtocolManifestChecksum(home string) error` in `internal/verifyworkspace/verify.go` and update `.gsd/harness-manifest.yaml`'s `checksum` (and `note`) for `.github/instructions/escalation-protocol.instructions.md` to match the LF-normalized SHA-256 of `.github/instructions/escalation-protocol.instructions.md` without modifying `internal/verifyworkspace/contracts_test.go`.

---

## 3. Plan Hardening (P-006)

### 3.1 Learnings & Instructions Consulted
* `docs/compound/2026-08-08-schema-mirror-mutated-in-place-without-version-bump.md` & `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` (`schemas/harness-config/1.3.0.schema.json` immutability)
* `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` (LF-normalized SHA-256 checksum synchronization in `.gsd/harness-manifest.yaml`)
* `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` (`RC-1`..`RC-12` template/mirror/schema/CLI parity)

### 3.2 Protected Invariants
* **INV-S2-1 (Day-One Zero Blast Radius on Existing Backlog Archive)**: `ART-02` inspects only active/queued task items (`.backlogit/queue/*-T.md` / `.backlog/queue/*-T.md` or explicit `TargetFiles` in `queue/`) and never flags historical archived items under `.backlogit/archive/`.
* **INV-R2-1 (Authority-Preservation Invariant — P-013.6)**: Escalation remains a single-hop, analysis-only handoff (`ESCALATION_DEGRADED` + operator halt when all chain levels are exhausted). `max_cycles` and re-attempt keys are rejected at both schema and resolver layers (`ROUTING_ESCALATION_CHAIN_INVALID`).
* **INV-R2-2 (Extended H2 Ambiguity Fail-Closed)**: Declaring `chain` alongside direct escalation fields (`model_family`, `model_provider`, `reasoning_effort`, `context_tier`) on the same `<role>.escalation` mapping, or alongside a non-empty legacy flat `model_routing.escalation`, fails closed (`AMBIGUOUS_ESCALATION_CONFIG`).
* **INV-R2-3 (`1.3.0` Schema Mirror Immutability & Dogfood Config Compatibility)**: `schemas/harness-config/1.3.0.schema.json` remains byte-identical (SHA-256 `9de9ffa9b439c0d885b84c2ef2cb10e96c034c74f97745e979dce463f911d0f8`), and `.gsd/config.yaml` (`schema_version: "1.3.0"`) remains `status: "current"` with zero migration warnings.
* **INV-R2-4 (Strict `<= 3` Files Per Task & Manifest Checksum Parity)**: Every task in `232-F` (`232.001-T`..`232.008-T`) touches at most 3 files, carries `labels: [harness-surface:harness-architect]`, and leaves `.gsd/harness-manifest.yaml` in checksum parity with `.github/instructions/escalation-protocol.instructions.md`.

### 3.3 ProposedAction / ActionRisk Table

| ProposedAction | ActionRisk | Approval / Gate |
|---|---|---|
| Add `ART-02` soundness detector & wire into `art.Register` / `gsd gate pre-review` (`232.001-T`, `232.002-T`) | low | TDD unit tests (`art02_test.go`, `cli_test.go`) + `plan-review` |
| Extend `internal/modelrouting/resolver.go` with ordered `escalation.chain` & H2/H3 guards (`232.003-T`) | medium | TDD unit tests (`modelrouting_test.go`) |
| Publish `schemas/harness-config/1.4.0.schema.json` & update root `harness-config.schema.json` (`232.004-T`, `232.005-T`) | medium | Pinned SHA-256 test for `1.3.0` mirror + `schemacontracts_test.go` + `verify_test.go` |
| Update `escalation-protocol.instructions.md` template, mirror, and `.gsd/harness-manifest.yaml` checksum (`232.006-T`..`232.008-T`) | low | `contracts_test.go` + `gsd verify-workspace` + `gsd gate line-endings` |

### 3.4 Rollback & Monitoring
* **Rollback**: Single-PR revert via `git revert -m 1 <merge_sha>`, or per-task reverse topological revert (`232.008-T` -> `232.007-T` -> `232.006-T` -> `232.005-T` -> `232.004-T` -> `232.003-T` and `232.002-T` -> `232.001-T`).
* **Monitoring**: Verify `go build ./...`, `go test ./...`, `GOTOOLCHAIN=go1.27.0 golangci-lint run`, `gofmt -l cmd internal`, `.\.bin\gsd.exe verify-workspace --workspace . --json`, and `.\.bin\gsd.exe gate line-endings --json`.

---

## 4. Dependency Graph

```text
232.001-T (U1: ART-02 detector in internal/detectors/art/art02.go + art02_test.go)
  └──> 232.002-T (U2: wire ART-02 into art.Register & gsd gate pre-review in art01.go, cli.go, cli_test.go)

232.003-T (U3: ordered escalation.chain resolver & H2/H3 guards in resolver.go + modelrouting_test.go)
  └──> 232.004-T (U4: schemas/harness-config/1.4.0.schema.json + schemacontracts.go + schemacontracts_test.go)
         └──> 232.005-T (U5: schemas/harness-config.schema.json + verify.go + verify_test.go)
                └──> 232.006-T (U6: templates/instructions/escalation-protocol.instructions.md.tmpl + verify.go + contracts_test.go)
                       └──> 232.007-T (U7: .github/instructions/escalation-protocol.instructions.md + verify.go + contracts_test.go)
                              └──> 232.008-T (U8: .gsd/harness-manifest.yaml checksum refresh + verify.go + contracts_test.go)
```

## Plan Review

Review pass 1: **PASS** (plan revision 1). See `docs/reviews/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan-review.md`.
