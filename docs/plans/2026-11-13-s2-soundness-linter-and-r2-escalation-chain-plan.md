---
title: "Option 2 Implementation Plan: ART-02 Plan & Work-Item Soundness Linter (S2) and Ordered Escalation Chain (R2)"
description: "Implementation plan for Feature 232-F / Shipment 239-S harvesting C327A8DE (031-DL portfolio unit S2: ART-02 soundness linter) and C2EA31FA (040-DL D7 release R2: ordered escalation.chain dispatchability fallback) and recording the 238-S Stage data-currency reconciliations (C425C777, E3F687A1, 9DCE6DAE, 3F04A4C4, A503F95D, C06ED1AE, D20DC8E6, F7443620)."
doc_type: guide
source: docs/plans/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan.md
date: "2026-11-13"
plan_id: "s2-soundness-linter-and-r2-escalation-chain"
artifact_version: 2
revision: 2
plan_revision: 2
plan_review_cycles: 1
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
  - "updated to revision 2 addressing staging PR #91 Round-1 and Round-2 Copilot review findings: full directed-graph cycle detection (3-node cycles & TargetFiles full-graph traversal in U1), 1.4.0-only escalation.chain and unavailable_routes/unavailable_families schema requirement with version-selected validation test (U4/U5), ModelRoutingKnownKeys unavailable_* registration (U3), gsd routing resolve --unavailable CLI runtime fallback + end-to-end schema-loaded CLI test (U2), and Stage/Ship agent & P-013.6 policy consumer updates + deterministic --unavailable re-invocation on dispatchability failure + manifest checksums + verifyworkspace parity test (U6..U10)"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan-review.md"
review_manifest: docs/reviews/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan-review.md
---

# Implementation Plan: ART-02 Plan & Work-Item Soundness Linter (`S2`) and Ordered Escalation Chain (`R2`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `232-F` (Shipment `239-S`), harvesting Option 2 (`C327A8DE` and `C2EA31FA`) and recording the completed Stage data-currency reconciliations from `238-S` (`C425C777`, `E3F687A1`, `9DCE6DAE`, `3F04A4C4`, `A503F95D`, `C06ED1AE`, `D20DC8E6`, `F7443620`) deliberated in `docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-ART02-DET` | `C327A8DE` (`031-DL` S2) | Implement `ART-02` (`internal/detectors/art/art02.go`) validating queued/active backlog task items for width budgets (`<= 3` files default), backticked `## File Budget` paths, `harness-surface:*` labels, non-empty `## Acceptance Criteria`, resolvable `parent_id`/`dependencies`/`references`, full directed-graph cycle detection (3-color DFS across all queued/active nodes for self-cycles, 2-node cycles, and multi-node cycles `A -> B -> C -> A`, traversing the full queued graph even when `TargetFiles` limits reporting), and duplicate sibling titles under the same `parent_id`. | `U1` (`232.001-T`) |
| `R-ART02-CLI` | `C327A8DE` (`031-DL` S2) & `C2EA31FA` (`040-DL` D7 R2) | Register `ART-02` alongside `ART-01` in `art.Register` (`internal/detectors/art/art01.go`) so `gsd gate pre-review --base <ref> --json` executes both `ART-01` and `ART-02`, AND wire repeatable/comma-separated `--unavailable <family_or_route>` into `gsd routing resolve` (`runRouting` / `buildRoutingDocument` in `internal/cli/cli.go`) with an end-to-end schema-loaded CLI regression test via `Run([]string{"routing", "resolve", ...})` in `internal/cli/cli_test.go`. | `U2` (`232.002-T`) |
| `R-ESC-CHAIN` | `C2EA31FA` (`040-DL` D7 R2) | Extend `internal/modelrouting/resolver.go` (`ModelRoutingKnownKeys` including `unavailable_routes` and `unavailable_families`) with ordered `escalation.chain` (1..3 levels) under `<role>.escalation.chain`, config-declared and runtime `--unavailable` dispatchability filtering (`unavailable_routes` / `unavailable_families`, including immediate `ESCALATION_DEGRADED: chain-exhausted` when a chain-free direct nested `<role>.escalation`, legacy flat `escalation`, or `tier3` fallback escalation route's resolved `model_family` is in `unavailable_families` or `unavailable_routes`), per-level same-route guard against the acting role's route and earlier skipped levels, `AMBIGUOUS_ESCALATION_CONFIG` (H2 extended), and `ROUTING_ESCALATION_CHAIN_INVALID` (`max_cycles` and malformed `unavailable_*` rejected). | `U3` (`232.003-T`) |
| `R-ESC-SCHEMA` | `C2EA31FA` (`040-DL` D7 R2) | Publish `schemas/harness-config/1.4.0.schema.json` (preserving `1.3.0.schema.json` byte-identical and chain-free) with `stage.escalation.chain`, `ship.escalation.chain`, `model_routing.unavailable_routes`, and `model_routing.unavailable_families`, register `"1.4.0"` in `internal/schemacontracts/schemacontracts.go`, update root `schemas/harness-config.schema.json` (`enum: ["1.3.0", "1.4.0"]` while requiring `schema_version: "1.4.0"` whenever `escalation.chain`, `unavailable_routes`, or `unavailable_families` is present and retaining chain-free `1.3.0` compatibility), and wire `CheckModelRoutingEscalationConfig` + version-selected schema validation tests into `internal/verifyworkspace/`. | `U4` (`232.004-T`), `U5` (`232.005-T`) |
| `R-ESC-DOCS` | `C2EA31FA` (`040-DL` D7 R2) | Update all 4 escalation template+mirror pairs (`escalation-protocol.instructions.md`, `_stage.agent.md`, `_ship.agent.md`, and `workflow-policies.md` P-013.6) and their `.gsd/harness-manifest.yaml` checksums to consume `gsd routing resolve --workspace . --site <role> --kind escalation [--unavailable <failed_family>] --json` (re-invoking with accumulated `--unavailable <failed_family>` on runtime dispatchability failure without re-executing the failed work operation, advancing across `escalation.chain` levels or immediately halting on `ESCALATION_DEGRADED: chain-exhausted` when a chain-free route's family is unavailable) and the documented `escalation.chain` fallback, backed by `CheckEscalationChainDirectiveParity` in `internal/verifyworkspace/`. | `U6` (`232.006-T`), `U7` (`232.007-T`), `U8` (`232.008-T`), `U9` (`232.009-T`), `U10` (`232.010-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, obeys P-004 surface declarations (`labels: [harness-surface:harness-architect]` on all Go units `U1`..`U5` and `U10`; `labels: [harness-surface:none]` on the four atomic 3-file template+mirror+manifest sync units `U6`..`U9`), and fits well within the 2-hour rule (`size: S` across all `10` tasks `232.001-T`..`232.010-T`, `unsized: 0`, `histogram: {"S": 10}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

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
         4. non-existent `parent_id`, non-existent `dependencies` ID, self-dependency (`A -> A`), 2-node dependency cycle (`200.001-T <-> 200.002-T`), 3-node directed dependency cycle (`200.010-T -> 200.011-T -> 200.012-T -> 200.010-T`), and missing repo-relative file in `references:` (while ignoring `stash:*`, `pr:*`, `commit:*`),
         5. `TargetFiles` scoping over a 3-node cycle (`ctx.TargetFiles` containing only `.backlogit/queue/200.010-T.md` still loads the full queued dependency graph across `200.010-T`, `200.011-T`, and `200.012-T` and reports the cycle on `200.010-T.md`),
         6. duplicate `title` across two queued sibling tasks under the same `parent_id`.
       * `TestART02ZeroFindingsOnCurrentRepositoryQueue`: runs `DetectART02(detectors.NewDetectorContext(repoRoot))` against the repository root and asserts `0` findings.
  2. **GREEN phase (`build-feature`)**:
     - Implement `DetectART02` (including 3-color DFS directed-cycle detection across the full queued/active dependency graph, even when `ctx.TargetFiles` restricts which files' findings are emitted), `EntryART02`, and `RegisterART02` in `internal/detectors/art/art02.go` without modifying `internal/detectors/art/art02_test.go`.

### Unit 2 (`232.002-T`): Register `ART-02` in `art.Register`, Wire `--unavailable` into `gsd routing resolve`, & Add End-to-End CLI Tests

* **Covers**: `R-ART02-CLI` (`C327A8DE`) and `R-ESC-CHAIN` CLI runtime availability (`C2EA31FA`)
* **Dependencies**: `232.001-T`, `232.003-T`, `232.004-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/detectors/art/art01.go`
  - `internal/cli/cli.go`
  - `internal/cli/cli_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add roster test `TestGatePreReviewRegistersART01AndART02(t *testing.T)` in `internal/cli/cli_test.go` asserting that `art.Register(nil)` registers both `"ART-01"` and `"ART-02"` (`reg.DetectorIDs()` contains `"ART-02"`), and that `runGatePreReview([]string{"--base", "HEAD", "--json"}, &stdout, &stderr)` exits `0` and emits a JSON report whose `outcomes` array includes both `detector_id: "ART-01"` and `detector_id: "ART-02"` (fails RED while `art.Register` only registers `ART-01`).
     - Add end-to-end schema-loaded CLI regression test `TestRoutingResolveEscalationChainUnavailableConfigAndCLIFlag(t *testing.T)` in `internal/cli/cli_test.go` exercising the public CLI entry point `Run([]string{"routing", "resolve", ...})` (`runRouting` / `buildRoutingDocument` in `internal/cli/cli.go`) and asserting that it:
       * (a) loads and schema-validates a `schema_version: "1.4.0"` `.gsd/config.yaml` declaring `model_routing.unavailable_routes` / `model_routing.unavailable_families` and a 3-level `stage.escalation.chain`, skipping the config-denied level without `CONFIG_SCHEMA_INVALID` and selecting the next dispatchable level;
       * (b) accepts repeatable and comma-separated `--unavailable <family_or_route>` flags (`Run([]string{"routing", "resolve", "--workspace", ws, "--site", "stage", "--kind", "escalation", "--unavailable", level0Family, "--json"})`), merging runtime `--unavailable` values into `model_routing.unavailable_routes` and `model_routing.unavailable_families` after schema validation of `.gsd/config.yaml` so runtime dispatchability failures advance deterministically to the next level in `escalation.chain` even when the first level is not in a static config denylist;
       * (c) exits `1` (`exit_code: 1`) with `ESCALATION_DEGRADED: route-unavailable` when all chain levels are marked unavailable via `--unavailable`; and
       * (d) exits `1` (`exit_code: 1`) immediately with `ESCALATION_DEGRADED: chain-exhausted` when `--unavailable <failed_family>` matches the resolved escalation `model_family` on a **chain-free** configuration (e.g., `schema_version: "1.3.0"` or `"1.4.0"` using direct nested `<role>.escalation`, legacy flat `escalation`, or `tier3` fallback), preventing infinite retry loops on non-chain configs.
  2. **GREEN phase (`build-feature`)**:
     - Update `Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error)` in `internal/detectors/art/art01.go` to also call `RegisterART02(reg)`.
     - Update `runRouting` and `buildRoutingDocument` in `internal/cli/cli.go` (`internal/cli/cli.go:2800–2957`) to parse repeatable/comma-separated `--unavailable <family_or_route>` flags and merge non-empty runtime unavailability tokens into `model_routing.unavailable_routes` and `model_routing.unavailable_families` on the schema-validated config map before calling `modelrouting.ResolveSite`, without modifying `internal/cli/cli_test.go`.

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
       * `TestResolveEscalationChainDispatchabilityAndSameRouteFallback`: tests (a) a 2-level `stage.escalation.chain` where level 0 matches Stage's own route (same-route no-op) and level 1 (`route: "architect"` or direct fields) is selected with `ResolutionChain` entries prefixed `stage.escalation.chain[1].*` and `len(Degraded) == 0`; (b) a 3-level `ship.escalation.chain` where level 0's `route` is in `model_routing.unavailable_routes` (or `model_family` in `model_routing.unavailable_families`, tested with both `[]any` from YAML/JSON and `[]string` from CLI runtime injection), level 1 is same-route as level 0 or Ship's route, and level 2 is selected; (c) an exhausted chain where all levels are same-route or unavailable returns `ESCALATION_DEGRADED: same-route` (or `ESCALATION_DEGRADED: route-unavailable`); (d) a **chain-free** escalation route (direct nested `<role>.escalation`, legacy flat `escalation`, or `tier3` fallback) whose resolved `model_family` is in `unavailable_families` (or `unavailable_routes`) immediately returns `Degraded: ["ESCALATION_DEGRADED: chain-exhausted"]`; (e) `CheckModelRoutingYAML` accepts `unavailable_routes` and `unavailable_families` under `model_routing` because both keys are registered in `ModelRoutingKnownKeys`; and (f) `EffectiveEscalationRoute` and `EffectiveEscalationContextTier` return the chain-selected values.
       * `TestValidateEscalationChainAmbiguityAndInvalidShapes`: tests that (a) `chain` alongside direct `model_family`/`model_provider`/`reasoning_effort`/`context_tier` on the same `<role>.escalation` block returns `AMBIGUOUS_ESCALATION_CONFIG`, (b) `chain` alongside a non-empty legacy flat `model_routing.escalation` causes `IsEscalationAmbiguous` to return `true` and `ResolveSite(..., "escalation", ...)` to return `AMBIGUOUS_ESCALATION_CONFIG`, and (c) `max_cycles`, empty `chain: []`, 4-level `chain`, non-slice `chain`, level missing both `route` and route fields, or non-list/blank-item `unavailable_routes`/`unavailable_families` returns `ROUTING_ESCALATION_CHAIN_INVALID`.
  2. **GREEN phase (`build-feature`)**:
     - Add `"unavailable_routes": true` and `"unavailable_families": true` to `ModelRoutingKnownKeys` and implement `ValidateEscalationChain`, `EscalationBlockHasChain`, updated `NestedEscalationDeclared`, updated `IsEscalationAmbiguous`, chain resolution and chain-free `unavailable_families`/`unavailable_routes` immediate exhaustion (`ESCALATION_DEGRADED: chain-exhausted`) in `resolveEscalation`, and chain-aware `EffectiveEscalationRoute` / `EffectiveEscalationContextTier` in `internal/modelrouting/resolver.go` without modifying `internal/modelrouting/modelrouting_test.go`.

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
       * `jsonschema.ValidateFile` on `schemas/harness-config/1.4.0.schema.json` accepts a `1.4.0` config with `stage.escalation.chain` (1..3 levels) and optional `model_routing.unavailable_routes` / `model_routing.unavailable_families` (arrays of non-empty strings), and rejects (a) `chain: []`, (b) 4-level `chain`, (c) `max_cycles: 2`, (d) `chain` + direct `model_family` on `stage.escalation`, (e) `stage.escalation.chain` + non-empty flat `model_routing.escalation`, and (f) empty-string or non-string items in `unavailable_routes` / `unavailable_families`.
  2. **GREEN phase (`build-feature`)**:
     - Create `schemas/harness-config/1.4.0.schema.json` (including `stage.escalation.chain`, `ship.escalation.chain`, `model_routing.unavailable_routes`, and `model_routing.unavailable_families`) and update `internal/schemacontracts/schemacontracts.go` (`KnownVersions` includes `"1.4.0"`, `SummarizeSchemaContract` treats `"1.4.0"` as `"current"` for `"config"`, and `SupportsEscalationChainSchemaVersion` returns `strings.TrimSpace(version) == "1.4.0"`) without modifying `internal/schemacontracts/schemacontracts_test.go`.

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
     - Add roster test `TestVerifyWorkspaceEscalationChainValidation` in `internal/verifyworkspace/verify_test.go` asserting:
       * (a) `CheckModelRoutingEscalationConfig` returns errors on `AMBIGUOUS_ESCALATION_CONFIG` and `ROUTING_ESCALATION_CHAIN_INVALID` (`max_cycles`, empty `chain`, >3 levels, or invalid `unavailable_routes` / `unavailable_families`) and returns `0` errors on a valid `stage.escalation.chain` with `unavailable_routes` and `unavailable_families`;
       * (b) the version-selected validation path (`schemacontracts.ReadContractSchemaBytes("config", ...)`) and root `schemas/harness-config.schema.json` both accept `schema_version: "1.4.0"` with `escalation.chain`, `unavailable_routes`, and `unavailable_families`, both reject `schema_version: "1.3.0"` when `escalation.chain`, `unavailable_routes`, or `unavailable_families` is present (`escalation.chain` and `unavailable_*` require `1.4.0` because the immutable `1.3.0.schema.json` mirror rejects them), both accept chain-free `schema_version: "1.3.0"` configs, and both reject ambiguous `chain` + direct fields or `max_cycles` on `1.4.0`.
  2. **GREEN phase (`build-feature`)**:
     - Implement `CheckModelRoutingEscalationConfig(mr map[string]any) []string` and wire it into `VerifyWorkspaceMap` (`targetedChecks["model_routing_escalation"]`) in `internal/verifyworkspace/verify.go`, and update `schemas/harness-config.schema.json` (`schema_version` `enum: ["1.3.0", "1.4.0"]`, `escalationChainLevel`, `nonEmptyEscalationBlock`, `stage.escalation.chain`, `ship.escalation.chain`, `model_routing.unavailable_routes`, `model_routing.unavailable_families`, and top-level rule requiring `schema_version: "1.4.0"` whenever `stage.escalation.chain`, `ship.escalation.chain`, `model_routing.unavailable_routes`, or `model_routing.unavailable_families` is present) without modifying `internal/verifyworkspace/verify_test.go`.

### Unit 6 (`232.006-T`): Synchronize `escalation-protocol.instructions.md` Template, Installed Mirror & `.gsd/harness-manifest.yaml` Checksum

* **Covers**: `R-ESC-DOCS` part 1 (`C2EA31FA`)
* **Dependencies**: `232.005-T`
* **Execution Posture**: non-docs `harness-surface:none` atomic 3-file sync
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/instructions/escalation-protocol.instructions.md.tmpl`
  - `.github/instructions/escalation-protocol.instructions.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `templates/instructions/escalation-protocol.instructions.md.tmpl` and `.github/instructions/escalation-protocol.instructions.md` to document `gsd routing resolve --workspace . --site <role> --kind escalation [--unavailable <failed_family>] --json` as the primary normative resolver, deterministic runtime chain advancement via repeated `--unavailable <failed_family>` flags on dispatchability failure without re-executing the failed work operation (and immediate `ESCALATION_DEGRADED: chain-exhausted` with operator halt when a chain-free escalation route's resolved `model_family` is passed via `--unavailable`), ordered `model_routing.<role>.escalation.chain` (`1..3` levels with `unavailable_routes`/`unavailable_families` dispatchability and per-level same-route evaluation), `AMBIGUOUS_ESCALATION_CONFIG` (H2 extended), `ROUTING_ESCALATION_CHAIN_INVALID` (`max_cycles` rejection), and current `.gsd/config.yaml` routes (removing stale `gpt-6-sol` and `claude-opus-5.5` claims from `.github/instructions/escalation-protocol.instructions.md`).
  2. Refresh the LF-normalized SHA-256 `checksum` for `.github/instructions/escalation-protocol.instructions.md` in `.gsd/harness-manifest.yaml` in the same commit.

### Unit 7 (`232.007-T`): Synchronize `_stage.agent.md` Template, Installed Mirror & `.gsd/harness-manifest.yaml` Checksum

* **Covers**: `R-ESC-DOCS` part 2 (`C2EA31FA`)
* **Dependencies**: `232.006-T`
* **Execution Posture**: non-docs `harness-surface:none` atomic 3-file sync
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/agents/_stage.agent.md.tmpl`
  - `.github/agents/_stage.agent.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `Escalation Protocol — Consecutive Planning Failures` (step 2 `Resolve the escalation route` and step 3 `Same-route guard`) in `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` to consume `gsd routing resolve --workspace . --site stage --kind escalation --json` (and on runtime dispatchability failure of the returned `model_family`, re-invoke `gsd routing resolve --workspace . --site stage --kind escalation --unavailable <failed_family> --json`, accumulating `--unavailable` flags without re-executing the failed planning step until a dispatchable chain level is selected or `ESCALATION_DEGRADED` — including immediate `ESCALATION_DEGRADED: chain-exhausted` on a chain-free escalation route — is returned) with the documented fallback (`stage.escalation.chain` [ordered 1..3-level dispatchability and per-level same-route fallback, `040-DL` D7] -> direct `stage.escalation` fields [F02FD596] -> legacy flat `model_routing.escalation` [DEPRECATED] -> `model_routing.tier3` per-field fallback) and align `.github/agents/_stage.agent.md` with current `.gsd/config.yaml` (`stage.escalation: gpt-6.1-sol / openai / high / long_context`).
  2. Refresh the LF-normalized SHA-256 `checksum` for `.github/agents/_stage.agent.md` in `.gsd/harness-manifest.yaml` in the same commit.

### Unit 8 (`232.008-T`): Synchronize `_ship.agent.md` Template, Installed Mirror & `.gsd/harness-manifest.yaml` Checksum

* **Covers**: `R-ESC-DOCS` part 3 (`C2EA31FA`)
* **Dependencies**: `232.007-T`
* **Execution Posture**: non-docs `harness-surface:none` atomic 3-file sync
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/agents/_ship.agent.md.tmpl`
  - `.github/agents/_ship.agent.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `Escalation Protocol — Consecutive Task Failures` (step 2 `Resolve the escalation route` and step 3 `Same-route guard`) in `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md` to consume `gsd routing resolve --workspace . --site ship --kind escalation --json` (and on runtime dispatchability failure of the returned `model_family`, re-invoke `gsd routing resolve --workspace . --site ship --kind escalation --unavailable <failed_family> --json`, accumulating `--unavailable` flags without re-executing the failed task operation until a dispatchable chain level is selected or `ESCALATION_DEGRADED` — including immediate `ESCALATION_DEGRADED: chain-exhausted` on a chain-free escalation route — is returned) with the documented fallback (`ship.escalation.chain` [ordered 1..3-level dispatchability and per-level same-route fallback, `040-DL` D7] -> direct `ship.escalation` fields [F02FD596] -> legacy flat `model_routing.escalation` [DEPRECATED] -> `model_routing.tier3` per-field fallback) and align `.github/agents/_ship.agent.md` with current `.gsd/config.yaml` (`ship: gpt-6.1-terra / openai / medium`, `ship.escalation: gpt-6.1-sol / openai / medium / long_context`).
  2. Refresh the LF-normalized SHA-256 `checksum` for `.github/agents/_ship.agent.md` in `.gsd/harness-manifest.yaml` in the same commit.

### Unit 9 (`232.009-T`): Synchronize P-013.6 in `workflow-policies.md` Template, Installed Mirror & `.gsd/harness-manifest.yaml` Checksum

* **Covers**: `R-ESC-DOCS` part 4 (`C2EA31FA`)
* **Dependencies**: `232.008-T`
* **Execution Posture**: non-docs `harness-surface:none` atomic 3-file sync
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/policies/workflow-policies.md.tmpl`
  - `.github/policies/workflow-policies.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `### P-013.6 — Telemetry-driven Auto-escalation Protocol` in `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` to specify `gsd routing resolve --workspace . --site <role> --kind escalation [--unavailable <failed_family>] --json` (re-invoking with accumulated `--unavailable <failed_family>` on runtime dispatchability failure without re-executing the failed operation, and immediately returning `ESCALATION_DEGRADED: chain-exhausted` when a chain-free escalation route's resolved `model_family` is unavailable), ordered `model_routing.<role>.escalation.chain` (`1..3` levels with `unavailable_routes`/`unavailable_families` dispatchability and per-level same-route evaluation), `AMBIGUOUS_ESCALATION_CONFIG` (H2 extended), `ROUTING_ESCALATION_CHAIN_INVALID` (`max_cycles` rejection), and `schema_version: "1.4.0"` requirement for `escalation.chain` and `unavailable_routes`/`unavailable_families`.
  2. Refresh the LF-normalized SHA-256 `checksum` for `.github/policies/workflow-policies.md` in `.gsd/harness-manifest.yaml` in the same commit.

### Unit 10 (`232.010-T`): Add `CheckEscalationChainDirectiveParity` & Contract Tests in `internal/verifyworkspace/`

* **Covers**: `R-ESC-DOCS` part 5 (`C2EA31FA`)
* **Dependencies**: `232.006-T`, `232.007-T`, `232.008-T`, `232.009-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/contracts_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Add stub `CheckEscalationChainDirectiveParity(home string) []string` returning `[]string{"unimplemented"}` in `internal/verifyworkspace/verify.go`.
     - Add roster test `TestEscalationChainDirectiveParity` in `internal/verifyworkspace/contracts_test.go` asserting `CheckEscalationChainDirectiveParity(version.Home())` returns `0` errors and verifies all 4 template+mirror pairs (`escalation-protocol.instructions.md`, `_stage.agent.md`, `_ship.agent.md`, `workflow-policies.md`) contain `escalation.chain`, `gsd routing resolve`, `--unavailable`, `ESCALATION_DEGRADED: chain-exhausted`, `AMBIGUOUS_ESCALATION_CONFIG`, and `ROUTING_ESCALATION_CHAIN_INVALID`, contain zero stale `gpt-6-sol` or `claude-opus-5.5` claims in installed mirrors, and match their LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`.
  2. **GREEN phase (`build-feature`)**:
     - Implement `CheckEscalationChainDirectiveParity(home string) []string` in `internal/verifyworkspace/verify.go` without modifying `internal/verifyworkspace/contracts_test.go`.

---

## 3. Plan Hardening (P-006)

### 3.1 Learnings & Instructions Consulted
* `docs/compound/2026-08-08-schema-mirror-mutated-in-place-without-version-bump.md` & `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` (`schemas/harness-config/1.3.0.schema.json` immutability)
* `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` (LF-normalized SHA-256 checksum synchronization in `.gsd/harness-manifest.yaml`)
* `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` (`RC-1`..`RC-12` template/mirror/schema/CLI parity)

### 3.2 Protected Invariants
* **INV-S2-1 (Day-One Zero Blast Radius on Existing Backlog Archive & Full Queued Cycle Detection)**: `ART-02` inspects only active/queued task items (`.backlogit/queue/*-T.md` / `.backlog/queue/*-T.md` or explicit `TargetFiles` in `queue/`), never flags historical archived items under `.backlogit/archive/`, and traverses the full queued dependency graph via 3-color DFS so multi-node cycles (`A -> B -> C -> A`) are caught even when `TargetFiles` restricts reporting.
* **INV-R2-1 (Authority-Preservation Invariant — P-013.6)**: Escalation remains a single-hop, analysis-only handoff (`ESCALATION_DEGRADED` + operator halt when all chain levels are exhausted). `max_cycles` and re-attempt keys are rejected at both schema and resolver layers (`ROUTING_ESCALATION_CHAIN_INVALID`).
* **INV-R2-2 (Extended H2 Ambiguity Fail-Closed)**: Declaring `chain` alongside direct escalation fields (`model_family`, `model_provider`, `reasoning_effort`, `context_tier`) on the same `<role>.escalation` mapping, or alongside a non-empty legacy flat `model_routing.escalation`, fails closed (`AMBIGUOUS_ESCALATION_CONFIG`).
* **INV-R2-3 (`1.3.0` Schema Mirror Immutability & `1.4.0` Chain Requirement)**: `schemas/harness-config/1.3.0.schema.json` remains byte-identical (SHA-256 `9de9ffa9b439c0d885b84c2ef2cb10e96c034c74f97745e979dce463f911d0f8`) and chain-free; `escalation.chain` requires `schema_version: "1.4.0"` under both version-selected validation and root `schemas/harness-config.schema.json`, while `.gsd/config.yaml` (`schema_version: "1.3.0"` without `chain`) remains `status: "current"` with zero migration warnings.
* **INV-R2-4 (Strict `<= 3` Files Per Task & Atomic Manifest Checksum Parity)**: Every task in `232-F` (`232.001-T`..`232.010-T`) touches at most 3 files, and each installed mirror modification (`232.006-T`..`232.009-T`) atomically updates `.gsd/harness-manifest.yaml` in the same commit.

### 3.3 ProposedAction / ActionRisk Table

| ProposedAction | ActionRisk | Approval / Gate |
|---|---|---|
| Add `ART-02` soundness detector (with 3-color DFS full cycle detection) & wire into `art.Register` / `gsd gate pre-review` (`232.001-T`, `232.002-T`) | low | TDD unit tests (`art02_test.go`, `cli_test.go`) + `plan-review` |
| Extend `internal/modelrouting/resolver.go` with ordered `escalation.chain` & H2/H3 guards (`232.003-T`) | medium | TDD unit tests (`modelrouting_test.go`) |
| Publish `schemas/harness-config/1.4.0.schema.json` & update root `harness-config.schema.json` requiring `1.4.0` for `chain` (`232.004-T`, `232.005-T`) | medium | Pinned SHA-256 test for `1.3.0` mirror + `schemacontracts_test.go` + version-selected test in `verify_test.go` |
| Synchronize `escalation-protocol.instructions.md`, `_stage.agent.md`, `_ship.agent.md`, and `workflow-policies.md` templates/mirrors + `.gsd/harness-manifest.yaml` checksums + `CheckEscalationChainDirectiveParity` (`232.006-T`..`232.010-T`) | low | `contracts_test.go` + `gsd verify-workspace` + `gsd gate line-endings` |

### 3.4 Rollback & Monitoring
* **Rollback**: Single-PR revert via `git revert -m 1 <merge_sha>`, or per-task reverse topological revert (`232.010-T` -> `232.009-T` -> `232.008-T` -> `232.007-T` -> `232.006-T` -> `232.005-T` -> `232.004-T` -> `232.003-T` and `232.002-T` -> `232.001-T`).
* **Monitoring**: Verify `go build ./...`, `go test ./...`, `GOTOOLCHAIN=go1.27.0 golangci-lint run`, `gofmt -l cmd internal`, `.\.bin\gsd.exe verify-workspace --workspace . --json`, and `.\.bin\gsd.exe gate line-endings --json`.

---

## 4. Dependency Graph

```text
232.001-T (U1: ART-02 detector in internal/detectors/art/art02.go + art02_test.go) ─────────────────────────┐
                                                                                                             ├──> 232.002-T (U2: wire ART-02 into art.Register & --unavailable into gsd routing resolve in art01.go, cli.go, cli_test.go)
232.003-T (U3: ordered escalation.chain resolver & H2/H3 guards in resolver.go + modelrouting_test.go) ──────┤
  └──> 232.004-T (U4: schemas/harness-config/1.4.0.schema.json + schemacontracts.go + schemacontracts_test.go)┘
         └──> 232.005-T (U5: schemas/harness-config.schema.json + verify.go + verify_test.go)
                └──> 232.006-T (U6: escalation-protocol.instructions.md.tmpl + mirror + .gsd/harness-manifest.yaml)
                       └──> 232.007-T (U7: _stage.agent.md.tmpl + mirror + .gsd/harness-manifest.yaml)
                              └──> 232.008-T (U8: _ship.agent.md.tmpl + mirror + .gsd/harness-manifest.yaml)
                                     └──> 232.009-T (U9: workflow-policies.md.tmpl + mirror + .gsd/harness-manifest.yaml)
                                            └──> 232.010-T (U10: CheckEscalationChainDirectiveParity in verify.go + contracts_test.go)
```

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-plan-review.md`.
