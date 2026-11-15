---
title: "Wave 1 (Option 1) Implementation Plan: Post-240-S Stabilization, Detector External-Bundle Parity, Observation-Set/Gitlink/MCP Hardening, and Standard golangci-lint Restoration"
description: "Implementation plan for Feature 234-F / Shipment 241-S harvesting the 28 Wave 1 (Option 1) deferred scope expansions from 240-S, 238-S, and 232-S into 20 width-isolated tasks (<=3 files per task, size: S)."
doc_type: guide
source: docs/plans/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan.md
date: "2026-11-14"
plan_id: "post-240s-stabilization-detector-parity-and-linter"
artifact_version: 4
revision: 4
plan_revision: 4
plan_review_cycles: 2
status: "approved"
requires_plan_hardening: "yes"
feature_id: "234-F"
shipment_id: "241-S"
stash_entries:
  - "D83C5802"
  - "029F34A8"
  - "D5542BBC"
  - "04FE1006"
  - "89D1C522"
  - "8D23AC6E"
  - "52675F9F"
  - "1F226B5F"
  - "46D31390"
  - "57C7F521"
  - "D79171F2"
  - "7BF118CB"
  - "D65CAF5A"
  - "238B4BF7"
  - "01DBE1FC"
  - "7E378794"
  - "146EDEC1"
  - "AF567407"
  - "E70B8A56"
  - "6D11371E"
  - "9324B593"
  - "1415953F"
  - "06940D0C"
  - "69FCE80E"
  - "79C5F5D9"
  - "9F67B89B"
  - "89B18D97"
  - "2CA11B2F"
compound_refs:
  - "docs/compound/2026-10-25-ship6-renderer-derisking-findings.md"
  - "docs/compound/2026-05-05-harness-config-round-trip-requirement.md"
  - "docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md"
  - "docs/compound/2026-10-25-cascade-close-archive-resident-done-members.md"
  - "docs/compound/2026-08-12-windows-stale-process-exe-old-detection.md"
  - "docs/compound/2026-08-17-ci-skip-coverage-gap-prefer-pinned-binary-over-reimplementation.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from 28 Wave 1 (Option 1) stash entries and deliberation docs/decisions/2026-11-14-post-240s-stabilization-detector-parity-and-linter-deliberation.md"
  - "review attempt 1: FAIL (plan revision 1) -> docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md"
  - "revised to revision 2 addressing multi-persona + rubber-duck pass 1 findings: added internal/ops/reviewrecord.go:480 QF1003 switch fence to U14; aligned U10 newlyIgnoredPaths test fixture with --assume-unchanged .gitignore rule; added projectionAllowlistFunc seam and bundle.Close/ResolveContainedPath guards in U1; added filterDescendantTree T2 stub signature in U11; corrected internal/frontmatter/frontmatter.go and internal/startupscript/startupscript.go paths in U7/U8; clarified non-docs harness-surface:none posture on U4-U7 and added P-002 docs-only Verification Record table to U8"
  - "revised to revision 3 addressing pre-PR rubber-duck, Evidence Consistency Reviewer, and markdownlint findings: removed leading duplicate Latest Review Summary heading before H1 in plan-review manifest; restored review_manifest frontmatter path; restored harness-surface:harness-architect with behavioral RED helper stubs on production Go tasks; wired internal/checkpoint/finalize.go:343 through !isArchivedShipmentStatusValid(statusVal, archivedStatusVal) in U16; colocated internal/gitops/sync_main_test.go in U17; used registered shipment_ship_flat_cascade behavior ID in U19; and updated V1 fail-fast build command and V4 unresolved JSON field"
  - "review attempt 2: PASS (plan revision 3) -> docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md"
  - "revised to revision 4 addressing PR #97 Round 1 Copilot review findings (PRRT_kwDOVWDC_s63kqLQ, PRRT_kwDOVWDC_s63kqLV, PRRT_kwDOVWDC_s63kqLa, PRRT_kwDOVWDC_s63kqLh): specified that par01ResolveTemplateRoot / PAR-01 calls bundle.ResolveArchiveForVersion(dir, version.Version) only (never falling back to bundle.ResolveArchiveInDir), preserves bundle resolution errors (ErrBundleVersionMismatch, ErrRuntimeManifestInvalid) as high-severity PAR-01 findings, and includes a mismatched-version .gsd/gsd-assets-v0.0.1.zip regression subtest in TestPAR01ResolvesTemplatesFromExternalGSDHomeBundle in U1 (234.001-T); reconciled docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md frontmatter directly during 241-S staging on chore/stage-241-S and removed it from U4 (234.004-T, leaving a 2-file budget of templates/harness-config.yaml.tmpl and .gsd/harness-manifest.yaml); moved prepush_render_test.go:236 (9F67B89B QF1001) into U2 (234.002-T, 3 files), moved reviewrecord.go (QF1003 + UpsertReviewSectionFenced RED helper) into U11 (234.011-T, labels: [harness-surface:harness-architect], 3 files with reviewrecord_test.go and reviewlock_windows_test.go), allocated internal/ops/reviewlock_windows.go:133,150 (errcheck items 26-27 CloseHandle defers in IsProcessAlive and FindDescendantPIDs) to U14 (234.014-T, labels: [harness-surface:harness-architect], 3 files with lifecycle.go and mcp_test.go + explicit -E govet,errcheck and GOOS=windows golangci-lint verification), and scoped U20 (234.020-T, labels: [harness-surface:none], 3 files) to .golangci.yml, review_pattern_learning_contract_test.go, and kbdb_direct_mcp_test.go (D65CAF5A waitForMockProcessTreeExit descendant drain + TestWaitForMockProcessTreeExitDrainsDescendants), resulting in 14 harness-surface:harness-architect tasks (234.001-T..234.003-T, 234.009-T..234.019-T) and 6 harness-surface:none tasks (234.004-T..234.008-T, 234.020-T, of which 234.008-T is the P-002 docs-only route candidate and the other 5 touch only templates/docs/manifests/configs/_test.go files with zero production .go files)"
  - "re-verified on plan revision 4 (Attempt 2 updated for PR #97 Round 1 Copilot review remediation): PASS -> docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md"
review_manifest: docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md
---

# Implementation Plan: Post-`240-S` Stabilization, Detector External-Bundle Parity, Observation-Set/Gitlink/MCP Hardening, and Standard `golangci-lint` Restoration (`234-F` / `241-S`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `234-F` (Shipment `241-S`, blocked by `240-S`), harvesting the 28 Wave 1 (Option 1) deferred scope expansions deliberated in `docs/decisions/2026-11-14-post-240s-stabilization-detector-parity-and-linter-deliberation.md`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-PAR01-EXT` | `D83C5802`, `D5542BBC` (`D1`) | Extend `PAR-01` (`internal/detectors/par/par01.go` + `par01_test.go`) to resolve template and backlog-registry sources via configured `GSDHome` / `bundle.Bundle` (`ctx.DetectorMetadata["gsd_home"]`, `GSD_HOME`, `<ws>/.gsd` via `bundle.ResolveArchiveForVersion(dir, version.Version)` only — preserving resolution errors such as `ErrBundleVersionMismatch` or `ErrRuntimeManifestInvalid` as `high`-severity `PAR-01` findings and never falling back to `bundle.ResolveArchiveInDir`, `version.Home()`) when `templates/` is outside `ctx.WorkspaceRoot`, and take the union of `ops.DefaultRegistry().ProjectionAllowlist()` and `canonicalMCPTools` in `checkMCPParity` so partial `DefaultRegistry` initialization in isolated tests never falsely flags projected tools. | `U1` (`234.001-T`) |
| `R-VERIFY-EXT` | `029F34A8`, `04FE1006`, `9324B593`, `9F67B89B` (`D2`, `D6`) | Add `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs string, homeBundle *bundle.Bundle)` in `internal/verifyworkspace/verify.go` and wire `VerifyWorkspaceMap` to validate ordinary consumer installations against external `homeAbs` / `homeBundle` templates; extend `deriveTemplateVariables` to populate `1.4.0` config rendering variables (`CONFIG_SCHEMA_VERSION`, `UNAVAILABLE_ROUTES_YAML`, `UNAVAILABLE_FAMILIES_YAML`, `STAGE_ESCALATION_CHAIN_YAML`, `STAGE_ESCALATION_DIRECT_PREFIX`, `SHIP_ESCALATION_CHAIN_YAML`, `SHIP_ESCALATION_DIRECT_PREFIX`); wrap `defer ...Close()` calls in `verify.go` (`9324B593`); and simplify `prepush_render_test.go:236` (`9F67B89B` `QF1001`). | `U2` (`234.002-T`) |
| `R-CLI-POLISH` | `D5542BBC`, `01DBE1FC` (`D1`, `D6`) | Document `gsd gate pre-review [--base <ref>] [--json]` in top-level `Usage` and `GateUsage` (`internal/cli/cli.go`), wrap `defer f.Close()` in `readBoundedPath` (`01DBE1FC`) and convert the `inString` escape `else if` chain at line 3139 to a `switch`, and extend `collectDeclaredModelFamilies` in `internal/modelrouting/resolver.go` so catalog route entries (`routes.<name>`), `escalation.chain` route/tier refs, and `orchestrator` default families are included alongside `TierFallbackDict`. | `U3` (`234.003-T`) |
| `R-TMPL-140` | `04FE1006`, `89D1C522` (`D2`) | Update `templates/harness-config.yaml.tmpl` with `1.4.0` rendering slots (`{{CONFIG_SCHEMA_VERSION}}`, `{{UNAVAILABLE_ROUTES_YAML}}`, `{{UNAVAILABLE_FAMILIES_YAML}}`, `{{STAGE_ESCALATION_CHAIN_YAML}}`, `{{STAGE_ESCALATION_DIRECT_PREFIX}}`, `{{SHIP_ESCALATION_CHAIN_YAML}}`, `{{SHIP_ESCALATION_DIRECT_PREFIX}}`) and refresh `.gsd/harness-manifest.yaml` `config_hash` and `.gsd/config.yaml` checksum (`89D1C522`; `docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md` frontmatter reconciled directly by Stage during `241-S` staging on `chore/stage-241-S`). | `U4` (`234.004-T`) |
| `R-DOCS-GATES-GO` | `8D23AC6E`, `57C7F521` | Synchronize `docs/gates-reference.md` (`Detector Registry & gsd gate pre-review` section) with `internal/cli/cli.go` `runGatePreReview` and all four built-in detectors (`ART-01`, `ART-02`, `PAR-01`, `DOC-01`), and qualify `range-over-func` iterator guidance for Go 1.23+ in `templates/instructions/technology-go.instructions.md.tmpl` and `.github/instructions/go.instructions.md`. | `U5` (`234.005-T`) |
| `R-DOCS-ORCH-SKILLS` | `52675F9F`, `1F226B5F`, `46D31390`, `04FE1006` | Align `templates/agents/_orchestrator.agent.md.tmpl` + `.github/agents/_orchestrator.agent.md` and `docs/design-docs/crash-resumption-prune-on-restore-protocol.md` with `70C6BECC` graceful `agent-engram` restore degradation; wrap the inline `capability-pack-deferral` HTML comment markers in `.github/skills/install-harness/SKILL.md` in a fenced code block so `ART-01` emits `0` findings; update Python-era module references and document `targeted_checks.escalation_chain_directive_parity` / `model_routing_escalation` across `docs/tuning-guide.md`, `install-harness/SKILL.md`, and `tune-harness/SKILL.md`; and refresh `.gsd/harness-manifest.yaml` checksums. | `U6` (`234.006-T`), `U7` (`234.007-T`), `U8` (`234.008-T`) |
| `R-CASCADE-OBS` | `D79171F2` (`D3`) | Enforce protected `pre_close.observation_set` baseline invariance across `executeSupervisedClose` and `RecoverCascadeClose` (`internal/shipmentclose/workflow.go` + `workflow_test.go`), failing closed (`postcondition_verdict: "fail"`, `ExitPostconditionFailed` = exit `4`, `mutation_state: "indeterminate"`) if any non-manifest parent, sibling, out-of-manifest descendant, or unverified deliberation in `pre_close.observation_set` is mutated, moved, or deleted during `backlogit shipment ship`. | `U9` (`234.009-T`) |
| `R-DOCSONLY-GITLINK` | `7BF118CB`, `7E378794` (`D4`) | Harden `GitlinkWorktreeFingerprint` (`internal/docsonlycheck/docsonlycheck.go` + `docsonlycheck_test.go`) to recursively verify nested `160000` submodules (up to `maxSubmoduleDepth = 8`) with `--ignore-submodules=none`, `newlyIgnoredPaths`, and index-to-HEAD commit SHA equality, and wrap `defer os.Remove(baseFile)` at line 1299 (`7E378794`). | `U10` (`234.010-T`) |
| `R-MCP-ORPHAN` | `D65CAF5A`, `E70B8A56`, `6D11371E` (`D5`) | Wrap `defer syscall.CloseHandle(h)` at `internal/ops/reviewlock_windows_test.go:84` (`E70B8A56`) with Windows behavioral test `TestAcquireAndReleaseOSLockFileClosesHandleCleanly` and wrap `defer os.Remove(probe)` at `internal/ops/reviewrecord_test.go:1274` (`6D11371E`) alongside `reviewrecord.go:480` `QF1003` in `U11` (`234.011-T`), and harden `runSingleKBDBSession` / `TestMCPStdioConformanceRunnerWithMockServer` (`internal/cli/kbdb_direct_mcp_test.go`) with pre-`Wait()` descendant sampling, a 250ms exit-propagation poll (`waitForMockProcessTreeExit`), a 2s `stderrEOF` drain timeout, and portable cross-platform test `TestWaitForMockProcessTreeExitDrainsDescendants` in `U20` (`234.020-T`). | `U11` (`234.011-T`), `U20` (`234.020-T`) |
| `R-LINT-STANDARD` | `238B4BF7`, `146EDEC1`, `AF567407`, `6D11371E`, `1415953F`, `06940D0C`, `69FCE80E`, `79C5F5D9`, `9F67B89B`, `89B18D97`, `2CA11B2F` (`D6`) | Remediate all remaining `errcheck`, `ineffassign`, `staticcheck`, and `unused` findings across `internal/ops` (including `internal/ops/reviewlock_windows.go:133,150` on Windows in `U14`), `internal/checkpoint`, `internal/gitops`, `internal/harnesssurfaces`, `internal/gates`, and `internal/verifyworkspace` in width-isolated `<= 3`-file tasks (`U2`, `U11`..`U20`) and restore `linters.default: standard` in `.golangci.yml` in `U20` (`234.020-T`). | `U2` (`234.002-T`), `U11` (`234.011-T`) .. `U20` (`234.020-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, obeys P-004 surface declarations (**`14` `harness-surface:harness-architect` tasks**: `234.001-T`..`234.003-T`, `234.009-T`..`234.019-T` covering every task that modifies production `.go` code; **`6` `harness-surface:none` tasks**: `234.004-T`..`234.008-T`, `234.020-T`, of which `234.008-T` is the P-002 docs-only route candidate and the other `5` touch only templates/docs/manifests/configs/`_test.go` files, with zero production `.go` files), and fits well within the 2-hour rule (`size: S` across all `20` tasks `234.001-T`..`234.020-T`, `unsized: 0`, `histogram: {"S": 20}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

### Unit 1 (`234.001-T`): `PAR-01` External `GSDHome` / Runtime Bundle Template & Registry Resolution + Partial-Registry Guard

* **Covers**: `R-PAR01-EXT` (`D83C5802`, `D5542BBC`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/detectors/par/par01.go`
  - `internal/detectors/par/par01_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/detectors/par/par01.go`, add package-private seam `var projectionAllowlistFunc = func() []string { return ops.DefaultRegistry().ProjectionAllowlist() }`.
     - In `internal/detectors/par/par01_test.go`, add roster test `TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity(t *testing.T)` (with marker `234.001-T:TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity`, including `TestPAR01ResolvesTemplatesFromExternalGSDHomeBundle`) asserting:
       * When a consumer workspace has `.gsd/harness-manifest.yaml` and `.gsd/backlog-registry.yaml` but no in-workspace `templates/` directory, and an external `gsd_home` (passed via `ctx.DetectorMetadata["gsd_home"]` or `GSD_HOME` or `<ws>/.gsd/gsd-assets.zip`) provides `templates/`, `Detect(ctx)` validates manifest `*.tmpl` existence and backlog-registry template parity against that external source: emitting `0` findings when all referenced templates exist and match, and emitting `PAR-01` findings when a referenced `.tmpl` is missing from the external bundle/home or when `.gsd/backlog-registry.yaml` drifts from the external bundle's `templates/backlog/registries/backlogit.registry.yaml`;
       * **Mismatched-version bundle regression subtest** (`TestPAR01ResolvesTemplatesFromExternalGSDHomeBundle`): when `<ws>/.gsd` contains only a versioned bundle archive `.gsd/gsd-assets-v0.0.1.zip` that mismatches `version.Version` (or an invalid `.gsd/runtime-manifest.json`), `PAR-01` rejects the mismatched bundle and emits a `high`-severity `PAR-01` finding preserving the `bundle.ResolveArchiveForVersion` resolution error (`ErrBundleVersionMismatch` / `ErrRuntimeManifestInvalid`) rather than falling back to `bundle.ResolveArchiveInDir` or silently accepting incompatible templates;
       * When `projectionAllowlistFunc` is temporarily overridden in the test to return only `[]string{"checkpoint_scan"}` (simulating partial `DefaultRegistry` initialization without mutating the global `ops.DefaultRegistry()`), `.mcp.json` declaring the 3 canonical tools `["checkpoint_scan", "review_record-result", "review_recover-recording"]` produces `0` false-positive unprojected-tool findings.
  2. **GREEN phase (`build-feature` T3)**:
     - Update `checkManifestParity`, `checkBacklogRegistryParity`, and `checkMCPParity` in `internal/detectors/par/par01.go` to resolve external template sources (`par01ResolveTemplateRoot` / `openExternalTemplateSource`) via `ctx.DetectorMetadata["gsd_home"]` -> `GSD_HOME` -> `<ws>/.gsd` calling `bundle.ResolveArchiveForVersion(dir, version.Version)` **only** (never falling back to `bundle.ResolveArchiveInDir(dir)` when `ResolveArchiveForVersion` returns an error, because `ResolveArchiveForVersion` already falls back to legacy `gsd-assets.zip`/`gsd.zip` when no mismatched versioned archive exists; when `bundle.ResolveArchiveForVersion(dir, version.Version)` returns an error such as `ErrBundleVersionMismatch` or `ErrRuntimeManifestInvalid`, preserve that error and emit a `high`-severity `PAR-01` finding; open any resolved archive with `bundle.Open`, close via `defer func() { _ = b.Close() }()`, and use `b.Exists` when `b.IsZip()` and `ops.ResolveContainedPath(b.SourcePath(), ...)` when `!b.IsZip()`) -> `version.Home()` when `templates/` is absent from `ctx.WorkspaceRoot`, and merge `canonicalMCPTools` with `projectionAllowlistFunc()` in `checkMCPParity`, without modifying `internal/detectors/par/par01_test.go`.

### Unit 2 (`234.002-T`): Ordinary-Consumer `CheckEscalationChainDirectiveParity`, `1.4.0` `deriveTemplateVariables` Slots, `verify.go` `errcheck` & `prepush_render_test` `QF1001` Cleanup

* **Covers**: `R-VERIFY-EXT`, `R-LINT-STANDARD` (`029F34A8`, `04FE1006`, `9324B593`, `9F67B89B`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/contracts_test.go`
  - `internal/verifyworkspace/prepush_render_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/verifyworkspace/verify.go`, add stub signature `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs string, homeBundle *bundle.Bundle) []string` returning `nil` in RED.
     - In `internal/verifyworkspace/prepush_render_test.go`, simplify line 236 (`9F67B89B` `QF1001`) to `return !strings.Contains(rendered, `run_required_gate "Docs"`) && !strings.Contains(rendered, `Invoke-RequiredGate "Docs"`)` (moved from `U20` into `U2` where it shares package `verifyworkspace`).
     - In `internal/verifyworkspace/contracts_test.go`, add roster test `TestOrdinaryConsumerEscalationParityAnd140ConfigTemplateVariables(t *testing.T)` (with marker `234.002-T:TestOrdinaryConsumerEscalationParityAnd140ConfigTemplateVariables`) asserting:
       * In an ordinary consumer workspace `wsAbs` that contains `.gsd/harness-manifest.yaml` and the 4 installed escalation mirrors under `.github/` (with **no** `templates/` directory in `wsAbs` and `install_mode: "full"`), `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs, nil)` and `VerifyWorkspaceMap(wsAbs, homeAbs, t.TempDir())` run `targeted_checks["escalation_chain_directive_parity"]`, reporting `ok: true` when mirrors and external templates are valid and `ok: false` (plus an `escalation-chain-directive-parity` blocker) when a required token is missing from a consumer mirror or a stale model claim (`gpt-6-sol`) is injected into the mirror's escalation section;
       * `deriveTemplateVariables` populates `CONFIG_SCHEMA_VERSION` (`"1.3.0"` by default, `"1.4.0"` when `config["schema_version"] == "1.4.0"`), `UNAVAILABLE_ROUTES_YAML`, `UNAVAILABLE_FAMILIES_YAML`, `STAGE_ESCALATION_CHAIN_YAML`, `STAGE_ESCALATION_DIRECT_PREFIX`, `SHIP_ESCALATION_CHAIN_YAML`, and `SHIP_ESCALATION_DIRECT_PREFIX` (forcing direct `STAGE_ESCALATION_*` / `SHIP_ESCALATION_*` fields to `""` and `*_DIRECT_PREFIX` to `"# "` when `<role>.escalation.chain` is declared, and keeping `*_CHAIN_YAML = ""` and `*_DIRECT_PREFIX = ""` when chain-free).
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `CheckEscalationChainDirectiveParityForWorkspace` and wire it into `VerifyWorkspaceMap` in `internal/verifyworkspace/verify.go`; extend `deriveRouteFamilyVariables` / `deriveTemplateVariables` with the `1.4.0` template variables; and wrap the 3 bare `defer ...Close()` calls at lines 1080, 1095, and 1666 in `internal/verifyworkspace/verify.go` as `defer func() { _ = ...Close() }()`, without modifying `internal/verifyworkspace/contracts_test.go` or `internal/verifyworkspace/prepush_render_test.go`.

### Unit 3 (`234.003-T`): CLI `gsd gate pre-review` Usage Synopsis, `readBoundedPath` `errcheck` Cleanup & `collectDeclaredModelFamilies` Coverage

* **Covers**: `R-CLI-POLISH` (`D5542BBC`, `01DBE1FC`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/cli/cli.go`
  - `internal/modelrouting/resolver.go`
  - `internal/cli/cli_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/cli/cli_test.go`, add roster test `TestGatePreReviewUsageSynopsisAndDeclaredModelFamiliesCatalogFallback(t *testing.T)` (with marker `234.003-T:TestGatePreReviewUsageSynopsisAndDeclaredModelFamiliesCatalogFallback`) asserting:
       * `Usage` contains `gsd gate pre-review` and `GateUsage` contains `gsd gate pre-review --base <ref> [--json]`;
       * `modelrouting.MergeRuntimeUnavailable(mr, []string{"claude-sonnet-5", "gpt-5.4"})` classifies `"claude-sonnet-5"` (inherited via a catalog route `routes.fast_code: {tier: "tier2"}` when `tier2` is omitted from `mr`) and `"gpt-5.4"` (`OrchestratorDefaultFamily` when `orchestrator: {}` is declared without `model_family`) solely into `unavailable_families` (and not `unavailable_routes`);
       * Calling `readBoundedPath` on a valid temp file and an oversized temp file returns the expected bytes/error and closes the file handle before returning so `os.Remove` succeeds immediately on Windows.
  2. **GREEN phase (`build-feature` T3)**:
     - Update `Usage`, `GateUsage`, `readBoundedPath` (`defer func() { _ = f.Close() }()`), and the `inString` escape `switch` in `internal/cli/cli.go`, and extend `collectDeclaredModelFamilies` in `internal/modelrouting/resolver.go` to include catalog route tier fallbacks (`TierFallbackDict`), chain level route/tier fallbacks, and `OrchestratorDefaultFamily`, without modifying `internal/cli/cli_test.go`.

### Unit 4 (`234.004-T`): `1.4.0` `templates/harness-config.yaml.tmpl` Rendering Slots & Manifest Checksum Reconciliation

* **Covers**: `R-TMPL-140` (`04FE1006`, `89D1C522`)
* **Dependencies**: `234.002-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/harness-config.yaml.tmpl`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `templates/harness-config.yaml.tmpl` to use `schema_version: "{{CONFIG_SCHEMA_VERSION}}"`, add `{{OMIT_IF_UNCONFIGURED}}  unavailable_routes: {{UNAVAILABLE_ROUTES_YAML}}` and `{{OMIT_IF_UNCONFIGURED}}  unavailable_families: {{UNAVAILABLE_FAMILIES_YAML}}` under `model_routing:`, and add `{{OMIT_IF_UNCONFIGURED}}      chain: {{STAGE_ESCALATION_CHAIN_YAML}}` + `{{STAGE_ESCALATION_DIRECT_PREFIX}}` on the 4 direct Stage escalation lines (and `SHIP_ESCALATION_*` equivalents under `ship.escalation:`).
  2. Refresh top-level `config_hash` and `artifacts[path==".gsd/config.yaml"].checksum` in `.gsd/harness-manifest.yaml` to the LF-normalized SHA-256 of the settled `.gsd/config.yaml` (`HEAD:.gsd/config.yaml` from `d8c71de`: `b8a2c66ef10b1be61aee698fc136c520802396cace959107a62eee68aaf2c42c`, or the operator-settled `.gsd/config.yaml` blob at execution time). Note: the `89D1C522` frontmatter drift in `docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md` (`status: "approved"`, `artifact_version: 4`, `plan_review_cycles: 2`) was reconciled directly by Stage during `241-S` staging (`chore/stage-241-S`) so Ship never mutates a planning artifact.

### Unit 5 (`234.005-T`): Synchronize `docs/gates-reference.md` Detector Registry Contract & Qualify Go 1.23+ `range-over-func` Guidance

* **Covers**: `R-DOCS-GATES-GO` (`8D23AC6E`, `57C7F521`)
* **Dependencies**: `234.001-T`, `234.003-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `docs/gates-reference.md`
  - `templates/instructions/technology-go.instructions.md.tmpl`
  - `.github/instructions/go.instructions.md`
* **Changes**:
  1. Update `## Detector Registry & gsd gate pre-review` in `docs/gates-reference.md` to document the `runGatePreReview` CLI behavior in `internal/cli/cli.go` (`--base <ref>` option-injection guard rejecting leading `-`, `gates.DiscoverChangedFiles(".", false, baseRef)`, `--json` JSON report vs. Markdown summary output, exit codes `0` and `2`, and all four registered built-in detectors `ART-01`, `ART-02`, `PAR-01`, and `DOC-01` alongside the `.gsd/config.yaml` `detectors:` schema contract).
  2. Update `templates/instructions/technology-go.instructions.md.tmpl` and `.github/instructions/go.instructions.md` (`General Rules` bullet 1) to qualify `range-over-func` iterators as a Go 1.23+ feature (`enhanced net/http routing patterns (Go 1.22+) and range-over-func iterators (Go 1.23+) where the target Go version supports them`).

### Unit 6 (`234.006-T`): Align `_orchestrator.agent.md` Template/Mirror with `70C6BECC` & Go `verify-workspace` Naming

* **Covers**: `R-DOCS-ORCH-SKILLS` (`52675F9F` Orchestrator part, `46D31390` Orchestrator part)
* **Dependencies**: `234.004-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/agents/_orchestrator.agent.md.tmpl`
  - `.github/agents/_orchestrator.agent.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update Step 0.0b item 11 (`Degraded fallback — backlogit unreachable`) in `templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md` so it explicitly distinguishes `backlogit` (and checkpoint `state_dump`) unreachability — which fails closed to operator handoff with no auto-resume — from `agent-engram` unreachability at restore time, which degrades gracefully in the owning agent (`ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` / `TOOL_DEGRADED: agent-engram`) over `backlogit` `state_dump` and `docs/memory/` per `70C6BECC`.
  2. Update the Python-era `verify_workspace` identifier in `templates/agents/_orchestrator.agent.md.tmpl` and `.github/agents/_orchestrator.agent.md` (`Session-Start Dynamic Reload` section) to `verify-workspace` (`internal/verifyworkspace`).
  3. Refresh `.github/agents/_orchestrator.agent.md`'s LF-normalized SHA-256 checksum in `.gsd/harness-manifest.yaml`.

### Unit 7 (`234.007-T`): Relocate `ART-01` Inline Marker Prose & Modernize Go References in `install-harness` and `tune-harness` Skills

* **Covers**: `R-DOCS-ORCH-SKILLS` (`1F226B5F`, `46D31390` skills part, `04FE1006` skill table part)
* **Dependencies**: `234.006-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `.github/skills/install-harness/SKILL.md`
  - `.github/skills/tune-harness/SKILL.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. In `.github/skills/install-harness/SKILL.md` (lines 905–906), move the literal `capability-pack-deferral` open/close HTML comment markers out of inline prose into a fenced `html` code block so `ART-01` (`gsd gate pre-review --base main --json`) emits `0` findings on `.github/skills/install-harness/SKILL.md` (`1F226B5F`).
  2. In `.github/skills/install-harness/SKILL.md` and `.github/skills/tune-harness/SKILL.md`, update Python-era module/symbol references (`verify_workspace.py`, `_compose_site_route_variables`, `internal/frontmatter_contract.py`, `internal/startup_script_contract.py` / `classify_startup_script`, `RETRIEVAL_ENFORCED_PACKS`) to their Go equivalents (`internal/verifyworkspace/verify.go`, `composeArtifactVariables` / `deriveRouteFamilyVariables`, `internal/frontmatter/frontmatter.go`, `internal/startupscript/startupscript.go` / `ClassifyStartupScript`, `retrievalEnforcedPacks`), document `targeted_checks.escalation_chain_directive_parity` and `targeted_checks.model_routing_escalation` (`46D31390`), and add rows for `{{CONFIG_SCHEMA_VERSION}}`, `{{UNAVAILABLE_ROUTES_YAML}}`, `{{UNAVAILABLE_FAMILIES_YAML}}`, `{{STAGE_ESCALATION_CHAIN_YAML}}`, `{{STAGE_ESCALATION_DIRECT_PREFIX}}`, `{{SHIP_ESCALATION_CHAIN_YAML}}`, and `{{SHIP_ESCALATION_DIRECT_PREFIX}}` to the Config Write-Back Variables table (`04FE1006`).
  3. Refresh the LF-normalized SHA-256 checksums for `.github/skills/install-harness/SKILL.md` and `.github/skills/tune-harness/SKILL.md` in `.gsd/harness-manifest.yaml`.

### Unit 8 (`234.008-T`): Align Crash-Resumption Design Doc & `docs/tuning-guide.md` Frontmatter/Targeted-Checks Reference

* **Covers**: `R-DOCS-ORCH-SKILLS` (`52675F9F` design-doc part, `46D31390` tuning-guide part)
* **Dependencies**: `234.002-T`
* **Execution Posture**: `docs-route candidate` (`harness-surface:none`; qualifies under P-002 docs-only route)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `docs/design-docs/crash-resumption-prune-on-restore-protocol.md`
  - `docs/tuning-guide.md`
* **Changes**:
  1. Update Core contract 8 (around line 73) and the Degraded-mode handling table in `docs/design-docs/crash-resumption-prune-on-restore-protocol.md` to match the `70C6BECC` contract: `backlogit`'s `state_dump` (and `docs/memory/`) is the authoritative checkpoint substrate whose unreachability/malformation fails closed to operator handoff, whereas `agent-engram` unreachability at restore time (at startup or mid-session) degrades gracefully (`ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` / `TOOL_DEGRADED: agent-engram`) over `state_dump` and `docs/memory/` and proceeds to resume.
  2. Update `docs/tuning-guide.md` (`46D31390`) to replace `internal/frontmatter_contract.py` with `internal/frontmatter/frontmatter.go` (`CheckAgent`, `CheckSkill`, `AgentProfileFor`), fix the duplicate `Agent, tier-routed` row in the `Key Sets by Profile` table (distinguishing `Agent, tier-routed` vs. `Agent, plugin-global`), and document `VerifyWorkspaceMap` `targeted_checks.escalation_chain_directive_parity` and `targeted_checks.model_routing_escalation`.
* **Verification Record (`234.008-T` P-002 Docs-Only Route)**:
  - **Executable Gates**:

| Gate ID | Command | Working Directory | Pass Criteria | Result |
|---|---|---|---|---|
| `E1` | `npx --yes markdownlint-cli2 "docs/design-docs/crash-resumption-prune-on-restore-protocol.md" "docs/tuning-guide.md"` | `.` | Exit `0` with `0` errors | `PENDING` |

  - **Manual Gates**:

| Gate ID | Source Path | Target Path | Pass/Fail Criteria | Required Evidence | Result |
|---|---|---|---|---|---|
| `M1` | `internal/frontmatter/frontmatter.go` | `docs/tuning-guide.md` | `docs/tuning-guide.md` names `internal/frontmatter/frontmatter.go`, distinguishes `Agent, tier-routed` from `Agent, plugin-global`, and documents `targeted_checks.escalation_chain_directive_parity` and `targeted_checks.model_routing_escalation`; `crash-resumption-prune-on-restore-protocol.md` Core contract 8 matches `70C6BECC` | Line references in task completion note | `PENDING` |

### Unit 9 (`234.009-T`): Enforce Protected `observation_set` Baseline Invariance Across `cascade-close`

* **Covers**: `R-CASCADE-OBS` (`D79171F2`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/shipmentclose/workflow.go`
  - `internal/shipmentclose/workflow_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/shipmentclose/workflow_test.go`, add roster test `TestCascadeCloseEnforcesProtectedObservationSetInvariance(t *testing.T)` (with marker `234.009-T:TestCascadeCloseEnforcesProtectedObservationSetInvariance`) asserting that:
       * When a mock `ExecuteShipSubprocessFunc` archives the shipment and manifest members (exit 0) **and** mutates or moves a non-manifest parent feature or non-manifest sibling task recorded in `pre_close.observation_set` (which is not in `OutOfManifestDescendantIDs`), `RunCascadeClose` fails closed with `ExitPostconditionFailed` (exit `4`), `PostconditionVerdict == "fail"`, `mutation_state == "indeterminate"`, reuses the existing canonical diagnosis code `"POSTCONDITION_MEMBER_MUTATED"` from `gates.CascadeFailureDiagnosisCodes` (`internal/gates/cascade_evidence.go`), and records the protected observation-set mutation in `post_close`;
       * Likewise, when `RecoverCascadeClose` recovers an `invoking` record whose `pre_close.observation_set` parent/sibling artifact was mutated or moved, `RecoverCascadeClose` records `postcondition_verdict: "fail"` with `failure_diagnosis_code: "POSTCONDITION_MEMBER_MUTATED"` and returns `ExitPostconditionFailed` (exit `4`).
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `verifyObservationSetInvariance(storageRoot string, preCloseRecord any)` in `internal/shipmentclose/workflow.go` and enforce it in both `executeSupervisedClose` and `RecoverCascadeClose` (setting `bundle.FailureDiagnosisCode = "POSTCONDITION_MEMBER_MUTATED"` when `bundle.FailureDiagnosisCode == "NONE"` or `""`, without adding a new code to the closed `gates.CascadeFailureDiagnosisCodes` set) without modifying `internal/shipmentclose/workflow_test.go`.

### Unit 10 (`234.010-T`): Harden `docs-only-check` Recursive Submodule Gitlink Fingerprinting & `baseFile` Cleanup

* **Covers**: `R-DOCSONLY-GITLINK` (`7BF118CB`, `7E378794`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/docsonlycheck/docsonlycheck.go`
  - `internal/docsonlycheck/docsonlycheck_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/docsonlycheck/docsonlycheck_test.go`, add roster test `TestGitlinkWorktreeFingerprintRejectsDeeplyNestedIgnoredSubmoduleAndNewlyIgnoredFiles(t *testing.T)` (with marker `234.010-T:TestGitlinkWorktreeFingerprintRejectsDeeplyNestedIgnoredSubmoduleAndNewlyIgnoredFiles`) asserting:
       * In a 3-level submodule hierarchy (`repo -> module -> nested -> deep`) where `nested/.gitmodules` sets `submodule.deep.ignore = all` and `module/.gitmodules` sets `submodule.nested.ignore = all`, `GitlinkWorktreeFingerprint(repo, "module")` succeeds when all levels are clean and returns `("", false)` when `deep` has a modified/untracked file or detached HEAD commit drift;
       * When an untracked file inside `module` or `nested` is hidden from `git status` by an uncommitted `.gitignore` rule marked `git update-index --assume-unchanged .gitignore` (`newlyIgnoredPaths`), `GitlinkWorktreeFingerprint(repo, "module")` returns `("", false)` and leaves no temporary `.gsd-docsonly-exclude-*` files behind.
  2. **GREEN phase (`build-feature` T3)**:
     - Implement recursive `gitlinkWorktreeFingerprintDepth` (checking `--ignore-submodules=none`, `newlyIgnoredPaths`, and nested `160000` index-to-HEAD commit SHA parity up to `maxSubmoduleDepth = 8`) and wrap `defer func() { _ = os.Remove(baseFile) }()` at line 1299 in `internal/docsonlycheck/docsonlycheck.go`, without modifying `internal/docsonlycheck/docsonlycheck_test.go`.

### Unit 11 (`234.011-T`): Remediate `QF1003` & Handle/Probe Cleanup in `internal/ops/reviewrecord.go`, `reviewrecord_test.go`, and `reviewlock_windows_test.go`

* **Covers**: `R-MCP-ORPHAN`, `R-LINT-STANDARD` (`238B4BF7`, `E70B8A56`, `6D11371E`)
* **Dependencies**: `234.003-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewrecord.go`
  - `internal/ops/reviewrecord_test.go`
  - `internal/ops/reviewlock_windows_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/reviewrecord.go`, add stub `func UpsertReviewSectionFenced(body, heading, replacement string) string` returning `""` in RED.
     - In `internal/ops/reviewrecord_test.go`, wrap `defer os.Remove(probe)` at line 1274 in `filesystemIsCaseInsensitive` as `defer func() { _ = os.Remove(probe) }()` (`6D11371E`) and add cross-platform RED roster test `TestUpsertReviewSectionFenced(t *testing.T)` (with marker `234.011-T:TestUpsertReviewSectionFenced`) calling `UpsertReviewSectionFenced` on Markdown containing ```` ``` ```` and `~~~` fenced code blocks with embedded `## Plan Review` headings.
     - In `internal/ops/reviewlock_windows_test.go` (`//go:build windows`), wrap `defer syscall.CloseHandle(h)` at line 84 as `defer func() { _ = syscall.CloseHandle(h) }()` (`E70B8A56`) and add Windows behavioral unit test `TestAcquireAndReleaseOSLockFileClosesHandleCleanly(t *testing.T)` asserting that `acquireOSLockFile` acquires and releases a lock leaf cleanly (closing the OS file handle so the lock file is unlinked on release and immediately re-acquirable) and exercising `IsProcessAlive` and `FindDescendantPIDs`.
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `UpsertReviewSectionFenced(body, heading, replacement string) string` in `internal/ops/reviewrecord.go` delegating to `upsertReviewSection(body, heading, replacement)`, and convert `if fence == "" { fence = mark } else if fence == mark { fence = "" }` at `internal/ops/reviewrecord.go:480` to `switch fence { case "": fence = mark; case mark: fence = "" }` (`QF1003`), without modifying `internal/ops/reviewrecord_test.go` or `internal/ops/reviewlock_windows_test.go`.

### Unit 12 (`234.012-T`): Remediate `errcheck` Findings in `internal/ops/boundedreader.go`, `exec.go`, and `exec_test.go`

* **Covers**: `R-LINT-STANDARD` (`146EDEC1`, `AF567407`, `238B4BF7`)
* **Dependencies**: `234.011-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/boundedreader.go`
  - `internal/ops/exec.go`
  - `internal/ops/exec_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/boundedreader.go`, add stub `func ReadBoundedJSONAndVerifyClosed(path string, limits BoundedLimits) (ReadResult, error)` returning `ReadResult{}, errors.New("234.012-T: unimplemented")` in RED.
     - In `internal/ops/exec_test.go`, update line 54 `os.Stdout.WriteString(a + "\n")` to `_, _ = os.Stdout.WriteString(a + "\n")` (`AF567407`) and add behavioral roster test `TestOpsBoundedReaderAndExecReleaseFileHandles(t *testing.T)` (with marker `234.012-T:TestOpsBoundedReaderAndExecReleaseFileHandles`) calling `ReadBoundedJSONAndVerifyClosed`, `ReadBoundedJSON`, and `rejectScriptExecutable` on valid JSON, oversized files, and `#!` shebang scripts in `t.TempDir()` and verifying both functions return expected results (`ErrExecShellForbidden` on shebang scripts) and close their file handles before returning so `os.Remove` succeeds immediately on Windows.
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `ReadBoundedJSONAndVerifyClosed` in `internal/ops/boundedreader.go` and wrap `defer f.Close()` at `internal/ops/boundedreader.go:79` (`146EDEC1`) and `internal/ops/exec.go:292` as `defer func() { _ = f.Close() }()` without modifying `internal/ops/exec_test.go`.

### Unit 13 (`234.013-T`): Remediate `errcheck` & `staticcheck` Findings in `internal/ops/caswrite.go`, `containment.go`, and `registry_test.go`

* **Covers**: `R-LINT-STANDARD` (`79C5F5D9`, `238B4BF7`)
* **Dependencies**: `234.012-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/caswrite.go`
  - `internal/ops/containment.go`
  - `internal/ops/registry_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/containment.go`, add stub `func ClassifyDriveRelativeCandidate(c string) bool` returning `false` in RED.
     - In `internal/ops/registry_test.go`, replace `DefaultRegistry() != DefaultRegistry()` at line 253 with `r1, r2 := DefaultRegistry(), DefaultRegistry(); if r1 == nil || r1 != r2` (`79C5F5D9` `SA4000`) and add behavioral roster test `TestOpsCaptureFilePreStateAndDriveRelativeContainment(t *testing.T)` (with marker `234.013-T:TestOpsCaptureFilePreStateAndDriveRelativeContainment`) calling `CaptureFilePreState` on a contained regular file in `t.TempDir()` (verifying `Exists == true`, `SHA256Hex`, and immediate file handle release) and calling `ClassifyDriveRelativeCandidate` / `isWindowsNonLocalOrAmbiguous` across drive-relative (`"C:foo"`, `"Z:"`), UNC (`"\\\\server\\share"`), and drive-rooted (`"C:\\foo"`, `"C:/foo"`) inputs.
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer f.Close()` at `internal/ops/caswrite.go:71` as `defer func() { _ = f.Close() }()`, implement `ClassifyDriveRelativeCandidate`, and simplify `internal/ops/containment.go:214` (`QF1001`) to `if len(c) >= 2 && c[1] == ':' && (len(c) < 3 || (c[2] != '\\' && c[2] != '/'))` without modifying `internal/ops/registry_test.go`.

### Unit 14 (`234.014-T`): Remediate `errcheck` Findings in `internal/ops/lifecycle.go`, `reviewlock_windows.go`, and `mcp_test.go`

* **Covers**: `R-LINT-STANDARD` (`238B4BF7`)
* **Dependencies**: `234.013-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/lifecycle.go`
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/mcp_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/lifecycle.go`, add stub `func RecordAndReadProcessLifecycleEvents(workspace string, ev ProcessLifecycleEvent) ([]ProcessLifecycleEvent, error)` returning `nil, errors.New("234.014-T: unimplemented")` in RED.
     - In `internal/ops/mcp_test.go`, wrap `defer pw.Close()`, `defer prIn3.Close()`, `defer pwIn3.Close()`, and `defer prOut3.Close()` (lines 246, 312–314) as `defer func() { _ = ...Close() }()`, and add cross-platform behavioral roster test `TestOpsLifecycleEventAndProcessLivenessHandles(t *testing.T)` (with marker `234.014-T:TestOpsLifecycleEventAndProcessLivenessHandles`) calling `RecordAndReadProcessLifecycleEvents`, `RecordProcessLifecycleEvent`, `IsProcessAlive(os.Getpid())`, and `FindDescendantPIDs(os.Getpid())` on a temp workspace with `.gsd/runtime` (verifying the JSONL event is recorded, all `os.Root` directory handles are closed, and process-liveness/descendant handle helpers release handles cleanly).
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer wsRoot.Close()`, `defer gsdRoot.Close()`, and `defer rtRoot.Close()` at lines 164, 173, and 179 of `internal/ops/lifecycle.go` as `defer func() { _ = ...Close() }()` and implement `RecordAndReadProcessLifecycleEvents`; and in `internal/ops/reviewlock_windows.go`, wrap `defer syscall.CloseHandle(h)` in `IsProcessAlive` at line 133 and `defer syscall.CloseHandle(snap)` in `FindDescendantPIDs` at line 150 (`238B4BF7` `errcheck` items 26–27) as `defer func() { _ = syscall.CloseHandle(...) }()`, without modifying `internal/ops/mcp_test.go`. Verify with `GOOS=windows go vet ./internal/ops/...`, `GOTOOLCHAIN=go1.27.0 golangci-lint run --default=none -E govet,errcheck ./internal/ops/...`, and `GOOS=windows GOTOOLCHAIN=go1.27.0 golangci-lint run --default=none -E govet,errcheck ./internal/ops/...`.

### Unit 15 (`234.015-T`): Remediate `errcheck` Findings in `internal/checkpoint/create.go` and `inventory.go`

* **Covers**: `R-LINT-STANDARD` (`238B4BF7`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/checkpoint/create.go`
  - `internal/checkpoint/inventory.go`
  - `internal/checkpoint/finalize_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/checkpoint/inventory.go`, add stub `func DiscoverMarkersInWorkspace(root string, scanRoots []string) ([]Marker, []Violation, error)` returning `nil, nil, errors.New("234.015-T: unimplemented")` in RED.
     - In `internal/checkpoint/finalize_test.go`, add behavioral roster test `TestCheckpointReadStateDumpAndDiscoverMarkersCloseHandles(t *testing.T)` (with marker `234.015-T:TestCheckpointReadStateDumpAndDiscoverMarkersCloseHandles`) calling `DiscoverMarkersInWorkspace`, `DiscoverMarkers`, and `readContainedFile` on temp marker surfaces and state-dump JSON files in `t.TempDir()` and verifying both functions return the expected markers/bytes and close their file handles so `os.Remove` succeeds immediately on Windows.
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `DiscoverMarkersInWorkspace` in `internal/checkpoint/inventory.go` and wrap `defer f.Close()` at `internal/checkpoint/create.go:229` and `internal/checkpoint/inventory.go:190` as `defer func() { _ = f.Close() }()` without modifying `internal/checkpoint/finalize_test.go`.

### Unit 16 (`234.016-T`): Remediate `errcheck` & `QF1001` Findings in `internal/checkpoint/scan.go` and `finalize.go`

* **Covers**: `R-LINT-STANDARD` (`238B4BF7`)
* **Dependencies**: `234.015-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/checkpoint/scan.go`
  - `internal/checkpoint/finalize.go`
  - `internal/checkpoint/activation_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/checkpoint/finalize.go`, add stub `func isArchivedShipmentStatusValid(status, archivedStatus string) bool` returning `false` in RED.
     - In `internal/checkpoint/activation_test.go`, add behavioral roster test `TestCheckpointScanClassifyFileAndArchivedShipmentStatusCheck(t *testing.T)` (with marker `234.016-T:TestCheckpointScanClassifyFileAndArchivedShipmentStatusCheck`) calling `classifyFile` on a temp checkpoint JSON file (verifying the classification `Outcome` and file handle release) and calling `isArchivedShipmentStatusValid` across `("shipped", "")` (`true`), `("shipped", "shipped")` (`true`), `("archived", "shipped")` (`true`), `("archived", "done")` (`false`), `("archived", "abandoned")` (`false`), and `("queued", "")` (`false`).
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer f.Close()` at `internal/checkpoint/scan.go:79` as `defer func() { _ = f.Close() }()`, implement `isArchivedShipmentStatusValid(status, archivedStatus string) bool` in `internal/checkpoint/finalize.go` with the positive validity predicate `return status == "shipped" || (status == "archived" && archivedStatus == "shipped")`, and wire the production guard at `internal/checkpoint/finalize.go:343` (`statusVal`, `archivedStatusVal`) to replace `if statusVal != "shipped" && !(statusVal == "archived" && archivedStatusVal == "shipped")` with `if !isArchivedShipmentStatusValid(statusVal, archivedStatusVal)` (eliminating `!(...)` and satisfying `QF1001` while preserving exact boolean semantics), so the production finalization path delegates directly to `isArchivedShipmentStatusValid`, without modifying `internal/checkpoint/activation_test.go`.

### Unit 17 (`234.017-T`): Remediate `errcheck` in `internal/gitops/sync_main.go` with Colocated `sync_main_test.go` and `ineffassign` in `internal/harnesssurfaces/verdict_test.go`

* **Covers**: `R-LINT-STANDARD` (`1415953F`, `238B4BF7`)
* **Dependencies**: `234.014-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/gitops/sync_main.go`
  - `internal/gitops/sync_main_test.go`
  - `internal/harnesssurfaces/verdict_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/gitops/sync_main.go`, add stub `func ThreeWayMergeCarryForward(ctx context.Context, workspace, rel string, currentBytes, baseBytes, otherBytes []byte) (bool, string, bool)` returning `false, "", false` in RED.
     - In `internal/gitops/sync_main_test.go` (colocated `gitops` test file), add behavioral roster test `TestThreeWayMergeCarryForwardCleansUpTempDir(t *testing.T)` (with marker `234.017-T:TestThreeWayMergeCarryForwardCleansUpTempDir`) calling `ThreeWayMergeCarryForward` in a temp workspace and asserting that the 3-way merge digest succeeds (`ok == true`, `exists == true`, non-empty SHA-256 digest) and removes its `.gsd-sync-main-*` temporary directory before returning.
     - In `internal/harnesssurfaces/verdict_test.go`, remove the ineffectual `task = ...` assignment in the `if kind == "unresolved"` branch at line 36 (`1415953F`).
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `ThreeWayMergeCarryForward` and wrap `defer os.RemoveAll(dir)` at `internal/gitops/sync_main.go:82` as `defer func() { _ = os.RemoveAll(dir) }()` without modifying `internal/gitops/sync_main_test.go` or `internal/harnesssurfaces/verdict_test.go`.

### Unit 18 (`234.018-T`): Remediate `staticcheck` `QF1001` & `S1007` in `internal/gates/carryforward.go` and `closure_contract.go`

* **Covers**: `R-LINT-STANDARD` (`06940D0C`, `69FCE80E`, `238B4BF7`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/gates/carryforward.go`
  - `internal/gates/closure_contract.go`
  - `internal/gates/line_endings_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/gates/closure_contract.go`, add stub `func IsStrictUTCTimestampZ(s string) bool` returning `false` in RED.
     - In `internal/gates/line_endings_test.go`, add behavioral roster test `TestGatesCarryForwardPathCharsetAndStrictUTCTimestampZ(t *testing.T)` (with marker `234.018-T:TestGatesCarryForwardPathCharsetAndStrictUTCTimestampZ`) calling `validateCarryForwardPath` across valid (`".gsd/state_1-a.json"`, `".gsd/cache/"`) and invalid (`".gsd/bad$char"`, `".gsd/a@b"`, `".gsd/gates/foo"`) paths and calling `IsStrictUTCTimestampZ` across valid (`"2026-11-14T20:00:00Z"`, `"2026-11-14T20:00:00.123456789Z"`) and invalid (`"2026-11-14T20:00:00+00:00"`, `"2026-11-14 20:00:00Z"`) timestamps.
  2. **GREEN phase (`build-feature` T3)**:
     - Simplify `internal/gates/carryforward.go:267` (`06940D0C`) to `if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '.' && r != '_' && r != '-'`, implement `IsStrictUTCTimestampZ`, and change `strictUTCTimestampZRe` at `internal/gates/closure_contract.go:1043` (`69FCE80E`) to use a raw string literal ``regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?Z$`)`` without modifying `internal/gates/line_endings_test.go`.

### Unit 19 (`234.019-T`): Remediate `errcheck`, `QF1003` & `unused` in `internal/gates/engine_registry.go`, `worktree.go`, and `gates_test.go`

* **Covers**: `R-LINT-STANDARD` (`2CA11B2F`, `238B4BF7`)
* **Dependencies**: `234.018-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/gates/engine_registry.go`
  - `internal/gates/worktree.go`
  - `internal/gates/gates_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/gates/engine_registry.go`, add stub `func ResolveBehaviorEngineLines(workspaceRoot, behaviorID string) ([]string, bool)` returning `nil, false` in RED.
     - In `internal/gates/gates_test.go`, remove the unused helper function `human` at line 1110 (`2CA11B2F`) and add behavioral roster test `TestGatesLoadWorkspaceEngineCompatibilitySequenceAndMappingOverrides(t *testing.T)` (with marker `234.019-T:TestGatesLoadWorkspaceEngineCompatibilitySequenceAndMappingOverrides`) calling `LoadWorkspaceEngineCompatibility` and `ResolveBehaviorEngineLines` on a temp workspace whose `.gsd/config.yaml` and `.gsd/backlog-registry.yaml` exercise both `yaml.SequenceNode` (`behaviors: { shipment_ship_flat_cascade: ["0.9"] }`) and `yaml.MappingNode` (`behaviors: { shipment_ship_flat_cascade: { verified_minor_lines: ["0.10"] } }`) overrides for the registered behavior key `"shipment_ship_flat_cascade"` and release all `os.Root` / file handles cleanly.
  2. **GREEN phase (`build-feature` T3)**:
     - In `internal/gates/engine_registry.go`, implement `ResolveBehaviorEngineLines`, wrap `defer root.Close()`, `defer dir.Close()`, and `defer f.Close()` (lines 426, 431, 445) as `defer func() { _ = ...Close() }()`, and convert `if resolved.Kind == yaml.SequenceNode ... else if resolved.Kind == yaml.MappingNode` (line 505) to `switch resolved.Kind` (`QF1003`); in `internal/gates/worktree.go`, remove unused helpers `foreignDigestMutated` (line 738) and `sortedForeignPaths` (line 933), without modifying `internal/gates/gates_test.go`.

### Unit 20 (`234.020-T`): Restore `linters.default: standard` in `.golangci.yml`, Remediate `review_pattern_learning_contract_test` `QF1001` & Fix `kbdb_direct_mcp_test` Descendant Drain

* **Covers**: `R-MCP-ORPHAN`, `R-LINT-STANDARD` (`238B4BF7`, `89B18D97`, `D65CAF5A`)
* **Dependencies**: `234.001-T`, `234.002-T`, `234.003-T`, `234.009-T`, `234.010-T`, `234.011-T`, `234.014-T`, `234.016-T`, `234.017-T`, `234.019-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; touches only config + `_test.go` files with zero production `.go` files, skips T2/T3, no route label — executed directly in Ship Step 2 item 4 via recorded `go test` / `go vet` / `golangci-lint` verification commands)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `.golangci.yml`
  - `internal/verifyworkspace/review_pattern_learning_contract_test.go`
  - `internal/cli/kbdb_direct_mcp_test.go`
* **Changes**:
  1. Update root `.golangci.yml` (`238B4BF7`) so `linters.default` is `"standard"` (enabling `errcheck`, `govet`, `ineffassign`, `staticcheck`, and `unused`), preserving `version: "2"`, `run.modules-download-mode: readonly`, `linters.exclusions.paths: ["^references/"]`, `issues.max-issues-per-linter: 0`, `issues.max-same-issues: 0`, and the `GOTOOLCHAIN` export-data v5 compatibility notes, and verify zero findings on Windows (`GOOS=windows`) as well as the default host target.
  2. In `internal/verifyworkspace/review_pattern_learning_contract_test.go`, simplify line 180 (`89B18D97` `QF1001`) to `if i1 < 0 || i1 >= i15 || i15 >= i2`, and add unit test `TestGolangciLintConfigRestoresStandardDefaultSet(t *testing.T)` unmarshaling root `.golangci.yml` via `gopkg.in/yaml.v3` into a typed config struct and asserting `Version == "2"`, `Linters.Default == "standard"`, `Run.ModulesDownloadMode == "readonly"`, and `Linters.Exclusions.Paths` contains `"^references/"`.
  3. In `internal/cli/kbdb_direct_mcp_test.go` (cross-platform, compiled on all OS targets including Linux CI), update `runSingleKBDBSession` and `TestMCPStdioConformanceRunnerWithMockServer` (`D65CAF5A`) to sample descendants *before* `cmd.Wait()` completes (removing the post-`Wait()` `sampleDescendants()` call after `cmd.Wait()` closes `childPID`'s OS handle), poll `trackedDescendants` for up to `250ms` after parent exit via `waitForMockProcessTreeExit`, raise `stderrEOF` drain wait from `300ms` to `2s`, ensure the `GSD_TEST_SPAWN_ORPHAN=1` child is drained before `TestMCPStdioConformanceRunnerWithMockServer` returns, and add portable cross-platform unit test `TestWaitForMockProcessTreeExitDrainsDescendants(t *testing.T)` exercising mock MCP subprocess tree exit and descendant draining (`ops.FindDescendantPIDs` / `ops.IsProcessAlive` / `runSingleKBDBSession`).

---

## 3. Plan Hardening (P-006)

* **Requires plan hardening**: `yes` (touches `internal/detectors/par/`, `internal/verifyworkspace/`, `internal/cli/`, `internal/modelrouting/`, `internal/shipmentclose/`, `internal/docsonlycheck/`, `internal/ops/`, `internal/checkpoint/`, `internal/gitops/`, `internal/gates/`, `templates/harness-config.yaml.tmpl`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/skills/`, `.gsd/harness-manifest.yaml`, and `.golangci.yml`).

### 3.1 Protected Invariants

1. **`INV-EXT-BUNDLE-1` (`PAR-01` & `VerifyWorkspaceMap` External-Bundle Parity)**: Both `PAR-01` (`internal/detectors/par/par01.go`) and `CheckEscalationChainDirectiveParityForWorkspace` (`internal/verifyworkspace/verify.go`) preserve existing workspace-contained `templates/` verification for self-installs while deterministically validating ordinary consumer workspaces against external `GSDHome` / `bundle.Bundle` (`gsd-assets*.zip`) using `bundle.ResolveArchiveForVersion(dir, version.Version)` only (never falling back to `bundle.ResolveArchiveInDir`, and preserving bundle resolution errors as `high`-severity `PAR-01` findings) and `ops.ResolveContainedPath` / `validateTemplateRel` containment guards.
2. **`INV-140-CONFIG-2` (`1.4.0` Config Rendering Round-Trip Without `AMBIGUOUS_ESCALATION_CONFIG`)**: `templates/harness-config.yaml.tmpl` and `deriveTemplateVariables` render `1.3.0` and chain-free `1.4.0` configs byte-compatibly with existing behavior, and when `<role>.escalation.chain` is configured at `1.4.0`, emit `chain:` while commenting out (`# `) the 4 direct escalation keys on that role so neither `schemas/harness-config/1.4.0.schema.json` (`chainWithDirectEscalationFields`) nor `CheckModelRoutingEscalationConfig` (`AMBIGUOUS_ESCALATION_CONFIG`) is ever triggered.
3. **`INV-OBS-SET-3` (`cascade-close` Protected `observation_set` Invariance)**: `executeSupervisedClose` and `RecoverCascadeClose` (`internal/shipmentclose/workflow.go`) verify post-close byte and location invariance across every item captured in `pre_close.observation_set` (including non-manifest parent features and sibling tasks), failing closed with `ExitPostconditionFailed` (exit `4`) and `postcondition_verdict: "fail"` on any mutation, move, or deletion.
4. **`INV-GITLINK-4` (Recursive Submodule Cleanliness & Commit Parity in `docs-only-check`)**: `GitlinkWorktreeFingerprint` (`internal/docsonlycheck/docsonlycheck.go`) recursively inspects nested `160000` gitlinks up to `maxSubmoduleDepth = 8` with `--ignore-submodules=none` and `newlyIgnoredPaths`, refusing to fingerprint any submodule tree with dirty/untracked/newly-ignored nested files or nested `160000` index-to-HEAD commit drift.
5. **`INV-SURFACE-LINT-5` (P-004 Surface Alignment & Standard `golangci-lint` Restoration)**: Every unit whose `## File Budget` modifies production `.go` code (**`14` `harness-surface:harness-architect` tasks**: `234.001-T`..`234.003-T`, `234.009-T`..`234.019-T`) carries `harness-surface:harness-architect` and executes T2/T3 TDD Red -> Green with behavioral RED helper stubs and test immutability in T3, while the **`6` `harness-surface:none` tasks** (`234.004-T`..`234.008-T`, `234.020-T`, of which `234.008-T` is the P-002 docs-only route candidate and the other `5` touch only templates/docs/manifests/configs/`_test.go` files, with zero production `.go` files) carry `harness-surface:none`, culminating in `U20` (`234.020-T`) restoring `linters.default: standard` in `.golangci.yml` with zero findings across `cmd/` and `internal/` (including Windows `GOOS=windows`).

### 3.2 Action Risk Table (`strict-safety`)

| Unit(s) | `ProposedAction` | `ActionRisk` | Mitigation & Verification |
|---|---|---|---|
| `U1`–`U3` (`234.001-T`..`234.003-T`) | External-bundle `PAR-01` & `VerifyWorkspaceMap` parity, `1.4.0` `deriveTemplateVariables`, and CLI `pre-review` usage | `moderate` | Contained path resolution (`ops.ResolveContainedPath`) and `bundle.ResolveArchiveForVersion(dir, version.Version)` error preservation; verified by `go test ./internal/detectors/par/... ./internal/verifyworkspace/... ./internal/cli/... ./internal/modelrouting/...` |
| `U4`–`U8` (`234.004-T`..`234.008-T`) | Update `harness-config.yaml.tmpl`, `_orchestrator.agent.md`, `install-harness`/`tune-harness` skills, docs, and `.gsd/harness-manifest.yaml` checksums | `moderate` | Serialized manifest dependency chain `U2 -> U4 -> U6 -> U7`; verified by `gsd verify-workspace --workspace . --json` and `gsd gate pre-review --base main --json` |
| `U9`–`U11` (`234.009-T`..`234.011-T`) | `cascade-close` observation-set invariance, recursive gitlink fingerprinting, and `reviewrecord.go` `QF1003` + Windows lock-test/probe handle cleanup | `moderate` | Bounded recursion (`maxSubmoduleDepth = 8`) and tagged `switch fence` + deferred handle cleanup; verified by `go test ./internal/shipmentclose/... ./internal/docsonlycheck/... ./internal/ops/...` |
| `U12`–`U20` (`234.012-T`..`234.020-T`) | Remediate 39 standard-linter findings (including `reviewlock_windows.go:133,150` in `U14`), drain `kbdb_direct_mcp_test` descendants, and restore `linters.default: standard` in `.golangci.yml` | `moderate` | Behavior-preserving `defer func() { _ = ... }()`, De Morgan `QF1001`, raw regex `S1007`, dead-helper removal, and pre-`Wait()` descendant sampling; verified by `go test ./...`, `go vet ./...`, `GOOS=windows go vet ./...`, and `golangci-lint run` |

### 3.3 Failure Modes & Edge-Case Matrix

| Edge Case | Expected Deterministic Behavior |
|---|---|
| Consumer workspace has no in-workspace `templates/` and no valid `GSDHome` / `.gsd/gsd-assets*.zip` bundle, OR `.gsd/` contains only a mismatched versioned bundle (`gsd-assets-v0.0.1.zip`) | When no external bundle exists at all, `PAR-01` skips `.tmpl` source existence checks while still enforcing `.gsd/harness-manifest.yaml` installed-artifact existence, `.mcp.json` allowlist parity, and `.gsd/backlog-registry.yaml` internal consistency. When `.gsd/` contains a mismatched versioned archive or invalid `runtime-manifest.json`, `bundle.ResolveArchiveForVersion(dir, version.Version)` returns `ErrBundleVersionMismatch` / `ErrRuntimeManifestInvalid` and `PAR-01` emits a `high`-severity `PAR-01` finding rather than falling back to `bundle.ResolveArchiveInDir`. |
| Operator config at `schema_version: "1.4.0"` declares `stage.escalation.chain` while `manifest["variables_used"]` retains legacy `STAGE_ESCALATION_FAMILY` | `deriveTemplateVariables` overrides `STAGE_ESCALATION_*` direct fields to `""` and sets `STAGE_ESCALATION_DIRECT_PREFIX = "# "` whenever `stage.escalation.chain` is present, preventing `AMBIGUOUS_ESCALATION_CONFIG`. |
| `backlogit shipment ship` mutates or archives a non-manifest parent feature or sibling task recorded in `pre_close.observation_set` | `verifyObservationSetInvariance` in `internal/shipmentclose/workflow.go` detects the digest/location change against `pre_close.observation_set` and fails closed with `ExitPostconditionFailed` (exit `4`) and `postcondition_verdict: "fail"`. |
| Windows recycles a PID from another concurrent test package after `runSingleKBDBSession`'s `cmd.Wait()` closes `childPID`'s OS handle | `runSingleKBDBSession` in `internal/cli/kbdb_direct_mcp_test.go` (`U20`) samples descendants only before `cmd.Wait()` completes (removing the post-`Wait()` `sampleDescendants()` call), polls `trackedDescendants` for up to `250ms` via `waitForMockProcessTreeExit`, and waits up to `2s` for `stderrEOF`, preventing false-positive orphaned-descendant failures. |
| Host `golangci-lint` binary was compiled with Go 1.27.0 (export-data v4) while active `go` on PATH is Go 1.27.4 (export-data v5) | `.golangci.yml` retains the `A20B041A` / `8F30C7A9` `GOTOOLCHAIN=go1.27.0` compatibility documentation, and `U20` (`234.020-T`) verifies both `go vet ./...` / `GOOS=windows go vet ./...` / `go test ./...` and `GOTOOLCHAIN=go1.27.0 golangci-lint run` exit `0`. |

---

## 4. Dependency Graph & Execution Waves

```text
Wave A (Parallel Roots):
  U1  (234.001-T: PAR-01 external bundle + ResolveArchiveForVersion error preservation + partial registry)
  U2  (234.002-T: verifyworkspace ordinary-consumer parity + 1.4.0 vars + verify.go errcheck + prepush_render_test QF1001)
  U3  (234.003-T: cli Usage/GateUsage + readBoundedPath errcheck + resolver collectDeclaredModelFamilies)
  U9  (234.009-T: shipmentclose observation_set baseline invariance)
  U10 (234.010-T: docsonlycheck recursive gitlink fingerprint + baseFile errcheck)
  U15 (234.015-T: checkpoint create.go + inventory.go errcheck)
  U18 (234.018-T: gates carryforward.go QF1001 + closure_contract.go S1007)

Wave B (Depends on Wave A):
  U4  (234.004-T: harness-config.yaml.tmpl 1.4.0 slots + manifest checksum reconciliation) [depends on U2]
  U5  (234.005-T: docs/gates-reference.md + Go 1.23+ range-over-func instruction) [depends on U1, U3]
  U8  (234.008-T: crash-resumption design doc + docs/tuning-guide.md) [depends on U2]
  U11 (234.011-T: ops reviewrecord.go QF1003 + reviewrecord_test.go + reviewlock_windows_test.go) [depends on U3]
  U16 (234.016-T: checkpoint scan.go errcheck + finalize.go QF1001) [depends on U15]
  U19 (234.019-T: gates engine_registry.go + worktree.go + gates_test.go) [depends on U18]

Wave C (Depends on Wave B):
  U6  (234.006-T: _orchestrator.agent.md 70C6BECC + verify-workspace + manifest) [depends on U4]
  U12 (234.012-T: ops boundedreader.go + exec.go + exec_test.go errcheck) [depends on U11]

Wave D (Depends on Wave C):
  U7  (234.007-T: install-harness/SKILL.md ART-01 + tune-harness/SKILL.md + manifest) [depends on U6]
  U13 (234.013-T: ops caswrite.go + containment.go + registry_test.go) [depends on U12]

Wave E (Depends on Wave D):
  U14 (234.014-T: ops lifecycle.go + reviewlock_windows.go + mcp_test.go) [depends on U13]

Wave F (Depends on Wave E):
  U17 (234.017-T: gitops sync_main.go + gitops sync_main_test.go + harnesssurfaces verdict_test.go) [depends on U14]

Wave G (Final Linter Suite Restoration & MCP Descendant Drain — Depends on All Go & Linter Units):
  U20 (234.020-T: restore .golangci.yml linters.default: standard + review_pattern_learning_contract_test QF1001 + kbdb_direct_mcp_test descendant drain)
      [depends on U1, U2, U3, U9, U10, U11, U14, U16, U17, U19]
```

---

## 5. Verification Record

| Gate ID | Kind | Command / Check | Working Directory | Pass Criteria | Result |
|---|---|---|---|---|---|
| `V1` | Executable | `go build -o .\.bin\gsd.exe ./cmd/gsd && go test ./...` | `.` | Exit `0`; fails fast if `go build` fails, builds fresh `.\.bin\gsd.exe` before running `V4`–`V6`, and all packages pass | `PENDING` (Ship execution) |
| `V2` | Executable | `go vet ./... && GOOS=windows go vet ./...` | `.` | Exit `0`; zero diagnostics across both default host and `GOOS=windows` targets | `PENDING` (Ship execution) |
| `V3` | Executable | `GOTOOLCHAIN=go1.27.0 golangci-lint run && GOOS=windows GOTOOLCHAIN=go1.27.0 golangci-lint run` | `.` | Exit `0`; `0 issues.` across both default host and explicit `GOOS=windows` targets with `linters.default: standard` in `.golangci.yml` (including Windows `GOOS=windows` files such as `internal/ops/reviewlock_windows.go`) | `PENDING` (Ship execution) |
| `V4` | Executable | `.\.bin\gsd.exe verify-workspace --workspace . --json` | `.` | Exit `0`; `blockers: []`, `unresolved: []`, `escalation_chain_directive_parity.ok == true` (run against the freshly built `.\.bin\gsd.exe` from `V1`) | `PENDING` (Ship execution) |
| `V5` | Executable | `.\.bin\gsd.exe gate pre-review --base main --json` | `.` | Exit `0`; `ART-01`, `ART-02`, `PAR-01`, `DOC-01` all `ran` (`ART-01`, `ART-02`, and `PAR-01` report `0` findings; `DOC-01` reports `0` findings on all newly modified/complete closures, and `1` expected historical finding on `170-S-162-F-post-merge-closure.md` only when carry-forward `.gsd/config.yaml` is dirty in the worktree) | `PENDING` (Ship execution) |
| `V6` | Executable | `.\.bin\gsd.exe gate line-endings --json` | `.` | Exit `0`; `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0` | `PENDING` (Ship execution) |
| `V7` | Executable | `npx --yes markdownlint-cli2 "docs/**/*.md" ".github/**/*.md"` | `.` | Exit `0`; zero MD001/MD025/MD041 violations (P-008) | `PENDING` (Ship execution) |

## Plan Review

Review pass 2: **PASS** (plan revision 3; re-verified **PASS** on plan revision 4 after PR #97 Round 1 Copilot review remediation). See `docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md`.
