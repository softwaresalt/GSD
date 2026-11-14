---
title: "Wave 1 (Option 1) Implementation Plan: Post-240-S Stabilization, Detector External-Bundle Parity, Observation-Set/Gitlink/MCP Hardening, and Standard golangci-lint Restoration"
description: "Implementation plan for Feature 234-F / Shipment 241-S harvesting the 28 Wave 1 (Option 1) deferred scope expansions from 240-S, 238-S, and 232-S into 20 width-isolated tasks (<=3 files per task, size: S)."
doc_type: guide
source: docs/plans/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan.md
date: "2026-11-14"
plan_id: "post-240s-stabilization-detector-parity-and-linter"
artifact_version: 2
revision: 2
plan_revision: 2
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
  - "review attempt 1: REVISE (plan revision 1) -> docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md"
  - "revised to revision 2 addressing multi-persona + rubber-duck review findings: added internal/ops/reviewrecord.go:480 QF1003 switch fence to U14 and moved reviewrecord_test.go (6D11371E) to U17; aligned U10 newlyIgnoredPaths test fixture with --assume-unchanged .gitignore rule; added projectionAllowlistFunc seam and bundle.Close/ResolveContainedPath guards in U1; added filterDescendantTree T2 stub signature in U11; corrected internal/frontmatter/frontmatter.go and internal/startupscript/startupscript.go paths in U7/U8; clarified non-docs harness-surface:none posture on U4-U7 and added P-002 docs-only Verification Record table to U8"
  - "review attempt 1: PASS (plan revision 2) -\u003e docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md"
review_manifest: docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md
---

# Implementation Plan: Post-`240-S` Stabilization, Detector External-Bundle Parity, Observation-Set/Gitlink/MCP Hardening, and Standard `golangci-lint` Restoration (`234-F` / `241-S`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `234-F` (Shipment `241-S`, blocked by `240-S`), harvesting the 28 Wave 1 (Option 1) deferred scope expansions deliberated in `docs/decisions/2026-11-14-post-240s-stabilization-detector-parity-and-linter-deliberation.md`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-PAR01-EXT` | `D83C5802`, `D5542BBC` (`D1`) | Extend `PAR-01` (`internal/detectors/par/par01.go` + `par01_test.go`) to resolve template and backlog-registry sources via configured `GSDHome` / `bundle.Bundle` (`ctx.DetectorMetadata["gsd_home"]`, `GSD_HOME`, `<ws>/.gsd`, `version.Home()`) when `templates/` is outside `ctx.WorkspaceRoot`, and take the union of `ops.DefaultRegistry().ProjectionAllowlist()` and `canonicalMCPTools` in `checkMCPParity` so partial `DefaultRegistry` initialization in isolated tests never falsely flags projected tools. | `U1` (`234.001-T`) |
| `R-VERIFY-EXT` | `029F34A8`, `04FE1006`, `9324B593` (`D2`) | Add `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs string, homeBundle *bundle.Bundle)` in `internal/verifyworkspace/verify.go` and wire `VerifyWorkspaceMap` to validate ordinary consumer installations against external `homeAbs` / `homeBundle` templates; extend `deriveTemplateVariables` to populate `1.4.0` config rendering variables (`CONFIG_SCHEMA_VERSION`, `UNAVAILABLE_ROUTES_YAML`, `UNAVAILABLE_FAMILIES_YAML`, `STAGE_ESCALATION_CHAIN_YAML`, `STAGE_ESCALATION_DIRECT_PREFIX`, `SHIP_ESCALATION_CHAIN_YAML`, `SHIP_ESCALATION_DIRECT_PREFIX`); and wrap `defer ...Close()` calls in `verify.go` (`9324B593`). | `U2` (`234.002-T`) |
| `R-CLI-POLISH` | `D5542BBC`, `01DBE1FC` (`D1`, `D6`) | Document `gsd gate pre-review [--base <ref>] [--json]` in top-level `Usage` and `GateUsage` (`internal/cli/cli.go`), wrap `defer f.Close()` in `readBoundedPath` (`01DBE1FC`) and convert the `inString` escape `else if` chain at line 3139 to a `switch`, and extend `collectDeclaredModelFamilies` in `internal/modelrouting/resolver.go` so catalog route entries (`routes.<name>`), `escalation.chain` route/tier refs, and `orchestrator` default families are included alongside `TierFallbackDict`. | `U3` (`234.003-T`) |
| `R-TMPL-140` | `04FE1006`, `89D1C522` (`D2`) | Update `templates/harness-config.yaml.tmpl` with `1.4.0` rendering slots (`{{CONFIG_SCHEMA_VERSION}}`, `{{UNAVAILABLE_ROUTES_YAML}}`, `{{UNAVAILABLE_FAMILIES_YAML}}`, `{{STAGE_ESCALATION_CHAIN_YAML}}`, `{{STAGE_ESCALATION_DIRECT_PREFIX}}`, `{{SHIP_ESCALATION_CHAIN_YAML}}`, `{{SHIP_ESCALATION_DIRECT_PREFIX}}`), reconcile `docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md` frontmatter (`status: "approved"`, `artifact_version: 4`, `plan_review_cycles: 2`), and refresh `.gsd/harness-manifest.yaml` `config_hash` and `.gsd/config.yaml` checksum. | `U4` (`234.004-T`) |
| `R-DOCS-GATES-GO` | `8D23AC6E`, `57C7F521` | Synchronize `docs/gates-reference.md` (`Detector Registry & gsd gate pre-review` section) with `internal/cli/cli.go` `runGatePreReview` and all four built-in detectors (`ART-01`, `ART-02`, `PAR-01`, `DOC-01`), and qualify `range-over-func` iterator guidance for Go 1.23+ in `templates/instructions/technology-go.instructions.md.tmpl` and `.github/instructions/go.instructions.md`. | `U5` (`234.005-T`) |
| `R-DOCS-ORCH-SKILLS` | `52675F9F`, `1F226B5F`, `46D31390`, `04FE1006` | Align `templates/agents/_orchestrator.agent.md.tmpl` + `.github/agents/_orchestrator.agent.md` and `docs/design-docs/crash-resumption-prune-on-restore-protocol.md` with `70C6BECC` graceful `agent-engram` restore degradation; wrap the inline `capability-pack-deferral` HTML comment markers in `.github/skills/install-harness/SKILL.md` in a fenced code block so `ART-01` emits `0` findings; update Python-era module references and document `targeted_checks.escalation_chain_directive_parity` / `model_routing_escalation` across `docs/tuning-guide.md`, `install-harness/SKILL.md`, and `tune-harness/SKILL.md`; and refresh `.gsd/harness-manifest.yaml` checksums. | `U6` (`234.006-T`), `U7` (`234.007-T`), `U8` (`234.008-T`) |
| `R-CASCADE-OBS` | `D79171F2` (`D3`) | Enforce protected `pre_close.observation_set` baseline invariance across `executeSupervisedClose` and `RecoverCascadeClose` (`internal/shipmentclose/workflow.go` + `workflow_test.go`), failing closed (`postcondition_verdict: "fail"`, `ExitPostconditionFailed` = exit `4`, `mutation_state: "indeterminate"`) if any non-manifest parent, sibling, out-of-manifest descendant, or unverified deliberation in `pre_close.observation_set` is mutated, moved, or deleted during `backlogit shipment ship`. | `U9` (`234.009-T`) |
| `R-DOCSONLY-GITLINK` | `7BF118CB`, `7E378794` (`D4`) | Harden `GitlinkWorktreeFingerprint` (`internal/docsonlycheck/docsonlycheck.go` + `docsonlycheck_test.go`) to recursively verify nested `160000` submodules (up to `maxSubmoduleDepth = 8`) with `--ignore-submodules=none`, `newlyIgnoredPaths`, and index-to-HEAD commit SHA equality, and wrap `defer os.Remove(baseFile)` at line 1299 (`7E378794`). | `U10` (`234.010-T`) |
| `R-MCP-ORPHAN` | `D65CAF5A`, `E70B8A56` (`D5`) | Guard `ops.FindDescendantPIDs` (`internal/ops/reviewlock_windows.go`) with `syscall.GetProcessTimes` (`childCreationTime >= parentCreationTime`) against recycled Windows PIDs, wrap `defer syscall.CloseHandle` calls (`reviewlock_windows.go` + `reviewlock_windows_test.go`), and harden `runSingleKBDBSession` / `TestMCPStdioConformanceRunnerWithMockServer` (`internal/cli/kbdb_direct_mcp_test.go`) with pre-`Wait()` descendant sampling, a 250ms exit-propagation poll, and a 2s `stderrEOF` drain timeout. | `U11` (`234.011-T`) |
| `R-LINT-STANDARD` | `238B4BF7`, `146EDEC1`, `AF567407`, `6D11371E`, `1415953F`, `06940D0C`, `69FCE80E`, `79C5F5D9`, `9F67B89B`, `89B18D97`, `2CA11B2F` (`D6`) | Remediate all remaining `errcheck`, `ineffassign`, `staticcheck`, and `unused` findings across `internal/ops`, `internal/checkpoint`, `internal/gitops`, `internal/harnesssurfaces`, `internal/gates`, and `internal/verifyworkspace` in width-isolated `<= 3`-file tasks (`U12`..`U20`) and restore `linters.default: standard` in `.golangci.yml` in `U20` (`234.020-T`). | `U12` (`234.012-T`) .. `U20` (`234.020-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, obeys P-004 surface declarations (`labels: [harness-surface:harness-architect]` on all 15 Go/linter units `U1`..`U3`, `U9`..`U20`; `labels: [harness-surface:none]` on the 5 template/docs/manifest units `U4`..`U8`), and fits well within the 2-hour rule (`size: S` across all `20` tasks `234.001-T`..`234.020-T`, `unsized: 0`, `histogram: {"S": 20}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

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
     - In `internal/detectors/par/par01_test.go`, add roster test `TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity(t *testing.T)` (with marker `234.001-T:TestPAR01ExternalBundleTemplateAndRegistryResolutionAndPartialRegistryMCPParity`) asserting:
       * When a consumer workspace has `.gsd/harness-manifest.yaml` and `.gsd/backlog-registry.yaml` but no in-workspace `templates/` directory, and an external `gsd_home` (passed via `ctx.DetectorMetadata["gsd_home"]` or `GSD_HOME` or `<ws>/.gsd/gsd-assets.zip`) provides `templates/`, `Detect(ctx)` validates manifest `*.tmpl` existence and backlog-registry template parity against that external source: emitting `0` findings when all referenced templates exist and match, and emitting `PAR-01` findings when a referenced `.tmpl` is missing from the external bundle/home or when `.gsd/backlog-registry.yaml` drifts from the external bundle's `templates/backlog/registries/backlogit.registry.yaml`;
       * When `projectionAllowlistFunc` is temporarily overridden in the test to return only `[]string{"checkpoint_scan"}` (simulating partial `DefaultRegistry` initialization without mutating the global `ops.DefaultRegistry()`), `.mcp.json` declaring the 3 canonical tools `["checkpoint_scan", "review_record-result", "review_recover-recording"]` produces `0` false-positive unprojected-tool findings.
  2. **GREEN phase (`build-feature` T3)**:
     - Update `checkManifestParity`, `checkBacklogRegistryParity`, and `checkMCPParity` in `internal/detectors/par/par01.go` to resolve external template sources via `ctx.DetectorMetadata["gsd_home"]` -> `GSD_HOME` -> `<ws>/.gsd` (`bundle.ResolveArchiveInDir` / `bundle.Open`, closed with `defer func() { _ = b.Close() }()`, using `b.Exists` when `b.IsZip()` and `ops.ResolveContainedPath(b.SourcePath(), ...)` when `!b.IsZip()`) -> `version.Home()` when `templates/` is absent from `ctx.WorkspaceRoot`, and merge `canonicalMCPTools` with `projectionAllowlistFunc()` in `checkMCPParity`, without modifying `internal/detectors/par/par01_test.go`.

### Unit 2 (`234.002-T`): Ordinary-Consumer `CheckEscalationChainDirectiveParity`, `1.4.0` `deriveTemplateVariables` Slots & `verify.go` `errcheck` Cleanup

* **Covers**: `R-VERIFY-EXT` (`029F34A8`, `04FE1006`, `9324B593`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/contracts_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/verifyworkspace/verify.go`, add stub signature `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs string, homeBundle *bundle.Bundle) []string` returning `nil` in RED.
     - In `internal/verifyworkspace/contracts_test.go`, add roster test `TestOrdinaryConsumerEscalationParityAnd140ConfigTemplateVariables(t *testing.T)` (with marker `234.002-T:TestOrdinaryConsumerEscalationParityAnd140ConfigTemplateVariables`) asserting:
       * In an ordinary consumer workspace `wsAbs` that contains `.gsd/harness-manifest.yaml` and the 4 installed escalation mirrors under `.github/` (with **no** `templates/` directory in `wsAbs` and `install_mode: "full"`), `CheckEscalationChainDirectiveParityForWorkspace(wsAbs, homeAbs, nil)` and `VerifyWorkspaceMap(wsAbs, homeAbs, t.TempDir())` run `targeted_checks["escalation_chain_directive_parity"]`, reporting `ok: true` when mirrors and external templates are valid and `ok: false` (plus an `escalation-chain-directive-parity` blocker) when a required token is missing from a consumer mirror or a stale model claim (`gpt-6-sol`) is injected into the mirror's escalation section;
       * `deriveTemplateVariables` populates `CONFIG_SCHEMA_VERSION` (`"1.3.0"` by default, `"1.4.0"` when `config["schema_version"] == "1.4.0"`), `UNAVAILABLE_ROUTES_YAML`, `UNAVAILABLE_FAMILIES_YAML`, `STAGE_ESCALATION_CHAIN_YAML`, `STAGE_ESCALATION_DIRECT_PREFIX`, `SHIP_ESCALATION_CHAIN_YAML`, and `SHIP_ESCALATION_DIRECT_PREFIX` (forcing direct `STAGE_ESCALATION_*` / `SHIP_ESCALATION_*` fields to `""` and `*_DIRECT_PREFIX` to `"# "` when `<role>.escalation.chain` is declared, and keeping `*_CHAIN_YAML = ""` and `*_DIRECT_PREFIX = ""` when chain-free);
       * AST/source check on `internal/verifyworkspace/verify.go` confirming `root.Close()`, `f.Close()`, and `homeBundle.Close()` deferred calls wrap their error returns (`defer func() { _ = ...Close() }()`).
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `CheckEscalationChainDirectiveParityForWorkspace` and wire it into `VerifyWorkspaceMap` in `internal/verifyworkspace/verify.go`; extend `deriveRouteFamilyVariables` / `deriveTemplateVariables` with the `1.4.0` template variables; and wrap the 3 bare `defer ...Close()` calls at lines 1080, 1095, and 1666 in `internal/verifyworkspace/verify.go` as `defer func() { _ = ...Close() }()`, without modifying `internal/verifyworkspace/contracts_test.go`.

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
       * Source/AST check on `internal/cli/cli.go` confirming `readBoundedPath` wraps `f.Close()` in `defer func() { _ = f.Close() }()`.
  2. **GREEN phase (`build-feature` T3)**:
     - Update `Usage`, `GateUsage`, `readBoundedPath` (`defer func() { _ = f.Close() }()`), and the `inString` escape `switch` in `internal/cli/cli.go`, and extend `collectDeclaredModelFamilies` in `internal/modelrouting/resolver.go` to include catalog route tier fallbacks (`TierFallbackDict`), chain level route/tier fallbacks, and `OrchestratorDefaultFamily`, without modifying `internal/cli/cli_test.go`.

### Unit 4 (`234.004-T`): `1.4.0` `templates/harness-config.yaml.tmpl` Rendering Slots & `240-S` Plan/Manifest Metadata Reconciliation

* **Covers**: `R-TMPL-140` (`04FE1006`, `89D1C522`)
* **Dependencies**: `234.002-T`
* **Execution Posture**: `non-docs harness-surface:none` (code route; skips T2/T3, no route label)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/harness-config.yaml.tmpl`
  - `docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `templates/harness-config.yaml.tmpl` to use `schema_version: "{{CONFIG_SCHEMA_VERSION}}"`, add `{{OMIT_IF_UNCONFIGURED}}  unavailable_routes: {{UNAVAILABLE_ROUTES_YAML}}` and `{{OMIT_IF_UNCONFIGURED}}  unavailable_families: {{UNAVAILABLE_FAMILIES_YAML}}` under `model_routing:`, and add `{{OMIT_IF_UNCONFIGURED}}      chain: {{STAGE_ESCALATION_CHAIN_YAML}}` + `{{STAGE_ESCALATION_DIRECT_PREFIX}}` on the 4 direct Stage escalation lines (and `SHIP_ESCALATION_*` equivalents under `ship.escalation:`).
  2. Reconcile `docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md` frontmatter (`status: "approved"`, `artifact_version: 4`, `plan_review_cycles: 2`, matching `docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md` Attempt 2 `PASS` on plan revision 4).
  3. Refresh top-level `config_hash` and `artifacts[path==".gsd/config.yaml"].checksum` in `.gsd/harness-manifest.yaml` to the LF-normalized SHA-256 of the settled `.gsd/config.yaml` (`HEAD:.gsd/config.yaml` from `d8c71de`: `b8a2c66ef10b1be61aee698fc136c520802396cace959107a62eee68aaf2c42c`, or the operator-settled `.gsd/config.yaml` blob at execution time).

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
       * When a mock `ExecuteShipSubprocessFunc` archives the shipment and manifest members (exit 0) **and** mutates or moves a non-manifest parent feature or non-manifest sibling task recorded in `pre_close.observation_set` (which is not in `OutOfManifestDescendantIDs`), `RunCascadeClose` fails closed with `ExitPostconditionFailed` (exit `4`), `PostconditionVerdict == "fail"`, `mutation_state == "indeterminate"`, and records the protected observation-set mutation in `post_close`;
       * Likewise, when `RecoverCascadeClose` recovers an `invoking` record whose `pre_close.observation_set` parent/sibling artifact was mutated or moved, `RecoverCascadeClose` records `postcondition_verdict: "fail"` and returns `ExitPostconditionFailed` (exit `4`).
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `verifyObservationSetInvariance(storageRoot string, preCloseRecord any)` in `internal/shipmentclose/workflow.go` and enforce it in both `executeSupervisedClose` and `RecoverCascadeClose` without modifying `internal/shipmentclose/workflow_test.go`.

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
       * When an untracked file inside `module` or `nested` is hidden from `git status` by an uncommitted `.gitignore` rule marked `git update-index --assume-unchanged .gitignore` (`newlyIgnoredPaths`), `GitlinkWorktreeFingerprint(repo, "module")` returns `("", false)`;
       * Source/AST check on `internal/docsonlycheck/docsonlycheck.go` confirming `os.Remove(baseFile)` in `newlyIgnoredPaths` is wrapped in `defer func() { _ = os.Remove(baseFile) }()`.
  2. **GREEN phase (`build-feature` T3)**:
     - Implement recursive `gitlinkWorktreeFingerprintDepth` (checking `--ignore-submodules=none`, `newlyIgnoredPaths`, and nested `160000` index-to-HEAD commit SHA parity up to `maxSubmoduleDepth = 8`) and wrap `defer func() { _ = os.Remove(baseFile) }()` at line 1299 in `internal/docsonlycheck/docsonlycheck.go`, without modifying `internal/docsonlycheck/docsonlycheck_test.go`.

### Unit 11 (`234.011-T`): Fix Intermittent Orphaned-Descendant False Positives & Handle Cleanup in `reviewlock_windows` and `kbdb_direct_mcp_test`

* **Covers**: `R-MCP-ORPHAN` (`D65CAF5A`, `E70B8A56`)
* **Dependencies**: `234.003-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/reviewlock_windows_test.go`
  - `internal/cli/kbdb_direct_mcp_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/reviewlock_windows.go`, add stub `func filterDescendantTree(parentPID int, childrenOf map[int][]int, creationTime map[int]uint64) []int` returning `nil` in RED.
     - In `internal/ops/reviewlock_windows_test.go`, wrap `defer syscall.CloseHandle(h)` at line 84 as `defer func() { _ = syscall.CloseHandle(h) }()` (`E70B8A56`) and add roster test `TestFindDescendantPIDsFiltersPreExistingRecycledParentPIDAndChecksCloseHandle(t *testing.T)` (with marker `234.011-T:TestFindDescendantPIDsFiltersPreExistingRecycledParentPIDAndChecksCloseHandle`) asserting that `filterDescendantTree` excludes a child entry whose creation timestamp predates its parent's creation timestamp (`childCreationTime < parentCreationTime`, simulating Windows PID reuse) while retaining valid descendants (`childCreationTime >= parentCreationTime`), and verifying via AST inspection that `internal/ops/reviewlock_windows.go` has zero bare `defer syscall.CloseHandle(...)` statements.
     - In `internal/cli/kbdb_direct_mcp_test.go`, update `runSingleKBDBSession` and `TestMCPStdioConformanceRunnerWithMockServer` (`D65CAF5A`) to sample descendants *before* `cmd.Wait()` completes (removing the post-`Wait()` `sampleDescendants()` call), poll `trackedDescendants` for up to `250ms` after parent exit, raise `stderrEOF` drain wait from `300ms` to `2s`, and ensure the `GSD_TEST_SPAWN_ORPHAN=1` child exits cleanly.
  2. **GREEN phase (`build-feature` T3)**:
     - Implement `filterDescendantTree` and `processCreationTime` (via `syscall.GetProcessTimes`, closing the handle with `defer func() { _ = syscall.CloseHandle(h) }()`) in `FindDescendantPIDs`, and wrap both `defer syscall.CloseHandle(...)` calls at lines 133 and 150 in `internal/ops/reviewlock_windows.go` without modifying `*_test.go`.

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
     - In `internal/ops/exec_test.go`, update line 54 `os.Stdout.WriteString(a + "\n")` to `_, _ = os.Stdout.WriteString(a + "\n")` (`AF567407`) and add roster test `TestOpsBoundedReaderAndExecDeferCloseChecked(t *testing.T)` (with marker `234.012-T:TestOpsBoundedReaderAndExecDeferCloseChecked`) using `go/parser` + `go/ast` to assert that `internal/ops/boundedreader.go` and `internal/ops/exec.go` contain zero bare `defer <ident>.Close()` statements.
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer f.Close()` at `internal/ops/boundedreader.go:79` (`146EDEC1`) and `internal/ops/exec.go:292` as `defer func() { _ = f.Close() }()` without modifying `internal/ops/exec_test.go`.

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
     - In `internal/ops/registry_test.go`, replace `DefaultRegistry() != DefaultRegistry()` at line 253 with `r1, r2 := DefaultRegistry(), DefaultRegistry(); if r1 == nil || r1 != r2` (`79C5F5D9` `SA4000`) and add roster test `TestOpsCaswriteAndContainmentLintInvariants(t *testing.T)` (with marker `234.013-T:TestOpsCaswriteAndContainmentLintInvariants`) asserting via AST/source inspection that `internal/ops/caswrite.go` has no bare `defer f.Close()` and `internal/ops/containment.go` has no negated conjunction `!(len(c) >= 3 && ...)` (`QF1001`).
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer f.Close()` at `internal/ops/caswrite.go:71` as `defer func() { _ = f.Close() }()` and simplify `internal/ops/containment.go:214` to `if len(c) >= 2 && c[1] == ':' && (len(c) < 3 || (c[2] != '\\' && c[2] != '/'))` without modifying `internal/ops/registry_test.go`.

### Unit 14 (`234.014-T`): Remediate `errcheck` & `QF1003` Findings in `internal/ops/lifecycle.go`, `reviewrecord.go`, and `mcp_test.go`

* **Covers**: `R-LINT-STANDARD` (`238B4BF7`)
* **Dependencies**: `234.013-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/lifecycle.go`
  - `internal/ops/reviewrecord.go`
  - `internal/ops/mcp_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/mcp_test.go`, wrap `defer pw.Close()`, `defer prIn3.Close()`, `defer pwIn3.Close()`, and `defer prOut3.Close()` (lines 246, 312–314) as `defer func() { _ = ...Close() }()`, and add roster test `TestOpsLifecycleAndReviewRecordLintInvariants(t *testing.T)` (with marker `234.014-T:TestOpsLifecycleAndReviewRecordLintInvariants`) asserting via `go/parser` + `go/ast` that `internal/ops/lifecycle.go` contains zero bare `defer <ident>.Close()` statements and `internal/ops/reviewrecord.go` uses a `switch fence` statement in `upsertReviewSection` rather than `if fence == "" ... else if fence == mark` (`QF1003`).
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer wsRoot.Close()`, `defer gsdRoot.Close()`, and `defer rtRoot.Close()` at lines 164, 173, and 179 of `internal/ops/lifecycle.go` as `defer func() { _ = ...Close() }()`, and convert `if fence == "" { fence = mark } else if fence == mark { fence = "" }` at `internal/ops/reviewrecord.go:480` to `switch fence { case "": fence = mark; case mark: fence = "" }`, without modifying `internal/ops/mcp_test.go`.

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
     - In `internal/checkpoint/finalize_test.go`, add roster test `TestCheckpointCreateAndInventoryDeferCloseChecked(t *testing.T)` (with marker `234.015-T:TestCheckpointCreateAndInventoryDeferCloseChecked`) asserting via `go/parser` + `go/ast` that `internal/checkpoint/create.go` and `internal/checkpoint/inventory.go` contain zero bare `defer f.Close()` statements.
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer f.Close()` at `internal/checkpoint/create.go:229` and `internal/checkpoint/inventory.go:190` as `defer func() { _ = f.Close() }()` without modifying `internal/checkpoint/finalize_test.go`.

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
     - In `internal/checkpoint/activation_test.go`, add roster test `TestCheckpointScanAndFinalizeLintInvariants(t *testing.T)` (with marker `234.016-T:TestCheckpointScanAndFinalizeLintInvariants`) asserting via AST/source inspection that `internal/checkpoint/scan.go` has no bare `defer f.Close()` and `internal/checkpoint/finalize.go` has no `!(statusVal == "archived" && ...)` `QF1001` expression.
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer f.Close()` at `internal/checkpoint/scan.go:79` as `defer func() { _ = f.Close() }()` and simplify `internal/checkpoint/finalize.go:343` to `if statusVal != "shipped" && (statusVal != "archived" || archivedStatusVal != "shipped")` without modifying `internal/checkpoint/activation_test.go`.

### Unit 17 (`234.017-T`): Remediate `errcheck` in `internal/gitops/sync_main.go` & `reviewrecord_test.go` and `ineffassign` in `internal/harnesssurfaces/verdict_test.go`

* **Covers**: `R-LINT-STANDARD` (`6D11371E`, `1415953F`, `238B4BF7`)
* **Dependencies**: `234.014-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/gitops/sync_main.go`
  - `internal/ops/reviewrecord_test.go`
  - `internal/harnesssurfaces/verdict_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/reviewrecord_test.go`, wrap `defer os.Remove(probe)` at line 1274 as `defer func() { _ = os.Remove(probe) }()` (`6D11371E`).
     - In `internal/harnesssurfaces/verdict_test.go`, remove the ineffectual `task = ...` assignment in the `if kind == "unresolved"` branch at line 36 (`1415953F`) and add roster test `TestGitopsSyncMainDeferRemoveAllChecked(t *testing.T)` (with marker `234.017-T:TestGitopsSyncMainDeferRemoveAllChecked`) parsing `filepath.Join("..", "gitops", "sync_main.go")` via `go/parser` + `go/ast` to assert that `internal/gitops/sync_main.go` wraps `os.RemoveAll(dir)` in a checked deferred closure (`defer func() { _ = os.RemoveAll(dir) }()`).
  2. **GREEN phase (`build-feature` T3)**:
     - Wrap `defer os.RemoveAll(dir)` at `internal/gitops/sync_main.go:82` as `defer func() { _ = os.RemoveAll(dir) }()` without modifying `*_test.go`.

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
     - In `internal/gates/line_endings_test.go`, add roster test `TestGatesCarryForwardAndClosureContractStaticcheckInvariants(t *testing.T)` (with marker `234.018-T:TestGatesCarryForwardAndClosureContractStaticcheckInvariants`) asserting via source/AST inspection that `internal/gates/carryforward.go` contains no `!(r >= 'a'` `QF1001` negation and `internal/gates/closure_contract.go` defines `strictUTCTimestampZRe` using a raw backtick string literal (`S1007`).
  2. **GREEN phase (`build-feature` T3)**:
     - Simplify `internal/gates/carryforward.go:267` (`06940D0C`) to `if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '.' && r != '_' && r != '-'` and change `strictUTCTimestampZRe` at `internal/gates/closure_contract.go:1043` (`69FCE80E`) to use a raw string literal ``regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?Z$`)`` without modifying `internal/gates/line_endings_test.go`.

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
     - In `internal/gates/gates_test.go`, remove the unused helper function `human` at line 1110 (`2CA11B2F`) and add roster test `TestGatesEngineRegistryAndWorktreeLintInvariants(t *testing.T)` (with marker `234.019-T:TestGatesEngineRegistryAndWorktreeLintInvariants`) asserting via `go/parser` + `go/ast` that `internal/gates/engine_registry.go` contains zero bare `defer <ident>.Close()` calls and uses a `switch resolved.Kind` statement (`QF1003`), and that `internal/gates/worktree.go` defines neither `foreignDigestMutated` nor `sortedForeignPaths` (`unused`).
  2. **GREEN phase (`build-feature` T3)**:
     - In `internal/gates/engine_registry.go`, wrap `defer root.Close()`, `defer dir.Close()`, and `defer f.Close()` (lines 426, 431, 445) as `defer func() { _ = ...Close() }()` and convert `if resolved.Kind == yaml.SequenceNode ... else if resolved.Kind == yaml.MappingNode` (line 505) to `switch resolved.Kind`; in `internal/gates/worktree.go`, remove unused helpers `foreignDigestMutated` (line 738) and `sortedForeignPaths` (line 933), without modifying `internal/gates/gates_test.go`.

### Unit 20 (`234.020-T`): Restore `linters.default: standard` in `.golangci.yml` & Remediate `verifyworkspace` `QF1001` Test Findings

* **Covers**: `R-LINT-STANDARD` (`238B4BF7`, `9F67B89B`, `89B18D97`)
* **Dependencies**: `234.001-T`, `234.002-T`, `234.003-T`, `234.009-T`, `234.010-T`, `234.011-T`, `234.014-T`, `234.016-T`, `234.017-T`, `234.019-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `.golangci.yml`
  - `internal/verifyworkspace/prepush_render_test.go`
  - `internal/verifyworkspace/review_pattern_learning_contract_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/verifyworkspace/prepush_render_test.go`, simplify line 236 (`9F67B89B` `QF1001`) to `return !strings.Contains(rendered, `run_required_gate "Docs"`) && !strings.Contains(rendered, `Invoke-RequiredGate "Docs"`)`, and add roster test `TestGolangciLintConfigRestoresStandardDefaultSet(t *testing.T)` (with marker `234.020-T:TestGolangciLintConfigRestoresStandardDefaultSet`) parsing root `.golangci.yml` as YAML and asserting `linters.default == "standard"` (and `linters.exclusions.paths` contains `"^references/"`).
     - In `internal/verifyworkspace/review_pattern_learning_contract_test.go`, simplify line 180 (`89B18D97` `QF1001`) to `if i1 < 0 || i1 >= i15 || i15 >= i2`.
  2. **GREEN phase (`build-feature` T3)**:
     - Update root `.golangci.yml` (`238B4BF7`) so `linters.default` is `"standard"` (enabling `errcheck`, `govet`, `ineffassign`, `staticcheck`, and `unused`), preserving `version: "2"`, `run.modules-download-mode: readonly`, `linters.exclusions.paths: ["^references/"]`, `issues.max-issues-per-linter: 0`, `issues.max-same-issues: 0`, and the `GOTOOLCHAIN` export-data v5 compatibility notes, without modifying `*_test.go`.

---

## 3. Plan Hardening (P-006)

* **Requires plan hardening**: `yes` (touches `internal/detectors/par/`, `internal/verifyworkspace/`, `internal/cli/`, `internal/modelrouting/`, `internal/shipmentclose/`, `internal/docsonlycheck/`, `internal/ops/`, `internal/checkpoint/`, `internal/gitops/`, `internal/gates/`, `templates/harness-config.yaml.tmpl`, `templates/agents/_orchestrator.agent.md.tmpl`, `.github/skills/`, `.gsd/harness-manifest.yaml`, and `.golangci.yml`).

### 3.1 Protected Invariants

1. **`INV-EXT-BUNDLE-1` (`PAR-01` & `VerifyWorkspaceMap` External-Bundle Parity)**: Both `PAR-01` (`internal/detectors/par/par01.go`) and `CheckEscalationChainDirectiveParityForWorkspace` (`internal/verifyworkspace/verify.go`) preserve existing workspace-contained `templates/` verification for self-installs while deterministically validating ordinary consumer workspaces against external `GSDHome` / `bundle.Bundle` (`gsd-assets*.zip`) using `ops.ResolveContainedPath` and `validateTemplateRel` containment guards.
2. **`INV-140-CONFIG-2` (`1.4.0` Config Rendering Round-Trip Without `AMBIGUOUS_ESCALATION_CONFIG`)**: `templates/harness-config.yaml.tmpl` and `deriveTemplateVariables` render `1.3.0` and chain-free `1.4.0` configs byte-compatibly with existing behavior, and when `<role>.escalation.chain` is configured at `1.4.0`, emit `chain:` while commenting out (`# `) the 4 direct escalation keys on that role so neither `schemas/harness-config/1.4.0.schema.json` (`chainWithDirectEscalationFields`) nor `CheckModelRoutingEscalationConfig` (`AMBIGUOUS_ESCALATION_CONFIG`) is ever triggered.
3. **`INV-OBS-SET-3` (`cascade-close` Protected `observation_set` Invariance)**: `executeSupervisedClose` and `RecoverCascadeClose` (`internal/shipmentclose/workflow.go`) verify post-close byte and location invariance across every item captured in `pre_close.observation_set` (including non-manifest parent features and sibling tasks), failing closed with `ExitPostconditionFailed` (exit `4`) and `postcondition_verdict: "fail"` on any mutation, move, or deletion.
4. **`INV-GITLINK-4` (Recursive Submodule Cleanliness & Commit Parity in `docs-only-check`)**: `GitlinkWorktreeFingerprint` (`internal/docsonlycheck/docsonlycheck.go`) recursively inspects nested `160000` gitlinks up to `maxSubmoduleDepth = 8` with `--ignore-submodules=none` and `newlyIgnoredPaths`, refusing to fingerprint any submodule tree with dirty/untracked/newly-ignored nested files or nested `160000` index-to-HEAD commit drift.
5. **`INV-T2-T3-LINT-5` (`T2`/`T3` Test Immutability & Standard `golangci-lint` Restoration)**: Every `harness-surface:harness-architect` task (`U1`..`U3`, `U9`..`U20`) includes at least one non-test target file (production `.go` or `.golangci.yml`) and at least one `*_test.go` file (`<= 3` files total), applying any `*_test.go` lint fixes in T2 (`harness-architect`) and modifying only non-test files in T3 (`build-feature`), culminating in `U20` (`234.020-T`) restoring `linters.default: standard` in `.golangci.yml` with zero findings across `cmd/` and `internal/`.

### 3.2 Action Risk Table (`strict-safety`)

| Unit(s) | `ProposedAction` | `ActionRisk` | Mitigation & Verification |
|---|---|---|---|
| `U1`–`U3` (`234.001-T`..`234.003-T`) | External-bundle `PAR-01` & `VerifyWorkspaceMap` parity, `1.4.0` `deriveTemplateVariables`, and CLI `pre-review` usage | `moderate` | Contained path resolution (`ops.ResolveContainedPath`); verified by `go test ./internal/detectors/par/... ./internal/verifyworkspace/... ./internal/cli/... ./internal/modelrouting/...` |
| `U4`–`U8` (`234.004-T`..`234.008-T`) | Update `harness-config.yaml.tmpl`, `_orchestrator.agent.md`, `install-harness`/`tune-harness` skills, docs, and `.gsd/harness-manifest.yaml` checksums | `moderate` | Serialized manifest dependency chain `U2 -> U4 -> U6 -> U7`; verified by `gsd verify-workspace --workspace . --json` and `gsd gate pre-review --base main --json` |
| `U9`–`U11` (`234.009-T`..`234.011-T`) | `cascade-close` observation-set invariance, recursive gitlink fingerprinting, and Windows process-tree creation-time guard | `moderate` | Bounded recursion (`maxSubmoduleDepth = 8`) and `GetProcessTimes` guard; verified by `go test ./internal/shipmentclose/... ./internal/docsonlycheck/... ./internal/ops/... ./internal/cli/...` |
| `U12`–`U20` (`234.012-T`..`234.020-T`) | Remediate 39 standard-linter findings and restore `linters.default: standard` in `.golangci.yml` | `moderate` | Behavior-preserving `defer func() { _ = ... }()`, De Morgan `QF1001`, raw regex `S1007`, and dead-helper removal; verified by `go test ./...`, `go vet ./...`, and `golangci-lint run` |

### 3.3 Failure Modes & Edge-Case Matrix

| Edge Case | Expected Deterministic Behavior |
|---|---|
| Consumer workspace has no in-workspace `templates/` and no valid `GSDHome` / `.gsd/gsd-assets*.zip` bundle | `PAR-01` skips `.tmpl` source existence checks (avoiding false positives when no external bundle is configured) while still enforcing `.gsd/harness-manifest.yaml` installed-artifact existence, `.mcp.json` allowlist parity, and `.gsd/backlog-registry.yaml` internal consistency. |
| Operator config at `schema_version: "1.4.0"` declares `stage.escalation.chain` while `manifest["variables_used"]` retains legacy `STAGE_ESCALATION_FAMILY` | `deriveTemplateVariables` overrides `STAGE_ESCALATION_*` direct fields to `""` and sets `STAGE_ESCALATION_DIRECT_PREFIX = "# "` whenever `stage.escalation.chain` is present, preventing `AMBIGUOUS_ESCALATION_CONFIG`. |
| `backlogit shipment ship` mutates or archives a non-manifest parent feature or sibling task recorded in `pre_close.observation_set` | `verifyObservationSetInvariance` in `internal/shipmentclose/workflow.go` detects the digest/location change against `pre_close.observation_set` and fails closed with `ExitPostconditionFailed` (exit `4`) and `postcondition_verdict: "fail"`. |
| Windows recycles a PID from another concurrent test package into `runSingleKBDBSession`'s `childPID`, and an older process still has `th32ParentProcessID == childPID` | `FindDescendantPIDs` in `internal/ops/reviewlock_windows.go` checks `GetProcessTimes` (`childCreationTime >= parentCreationTime`) and excludes the older unrelated process, preventing false-positive orphaned-descendant failures. |
| Host `golangci-lint` binary was compiled with Go 1.27.0 (export-data v4) while active `go` on PATH is Go 1.27.4 (export-data v5) | `.golangci.yml` retains the `A20B041A` / `8F30C7A9` `GOTOOLCHAIN=go1.27.0` compatibility documentation, and `U20` (`234.020-T`) verifies both `go vet ./...` / `go test ./...` and `GOTOOLCHAIN=go1.27.0 golangci-lint run` exit `0`. |

---

## 4. Dependency Graph & Execution Waves

```text
Wave A (Parallel Roots):
  U1  (234.001-T: PAR-01 external bundle + partial registry)
  U2  (234.002-T: verifyworkspace ordinary-consumer parity + 1.4.0 vars + verify.go errcheck)
  U3  (234.003-T: cli Usage/GateUsage + readBoundedPath errcheck + resolver collectDeclaredModelFamilies)
  U9  (234.009-T: shipmentclose observation_set baseline invariance)
  U10 (234.010-T: docsonlycheck recursive gitlink fingerprint + baseFile errcheck)
  U15 (234.015-T: checkpoint create.go + inventory.go errcheck)
  U18 (234.018-T: gates carryforward.go QF1001 + closure_contract.go S1007)

Wave B (Depends on Wave A):
  U4  (234.004-T: harness-config.yaml.tmpl 1.4.0 slots + 240-S plan/manifest drift) [depends on U2]
  U5  (234.005-T: docs/gates-reference.md + Go 1.23+ range-over-func instruction) [depends on U1, U3]
  U8  (234.008-T: crash-resumption design doc + docs/tuning-guide.md) [depends on U2]
  U11 (234.011-T: reviewlock_windows CreationTime guard + kbdb_direct_mcp_test) [depends on U3]
  U16 (234.016-T: checkpoint scan.go errcheck + finalize.go QF1001) [depends on U15]
  U19 (234.019-T: gates engine_registry.go + worktree.go + gates_test.go) [depends on U18]

Wave C (Depends on Wave B):
  U6  (234.006-T: _orchestrator.agent.md 70C6BECC + verify-workspace + manifest) [depends on U4]
  U12 (234.012-T: ops boundedreader.go + exec.go + exec_test.go errcheck) [depends on U11]

Wave D (Depends on Wave C):
  U7  (234.007-T: install-harness/SKILL.md ART-01 + tune-harness/SKILL.md + manifest) [depends on U6]
  U13 (234.013-T: ops caswrite.go + containment.go + registry_test.go) [depends on U12]

Wave E (Depends on Wave D):
  U14 (234.014-T: ops lifecycle.go + reviewrecord.go + mcp_test.go) [depends on U13]

Wave F (Depends on Wave E):
  U17 (234.017-T: gitops sync_main.go + ops reviewrecord_test.go + harnesssurfaces verdict_test.go) [depends on U14]

Wave G (Final Linter Suite Restoration — Depends on All Go & Linter Units):
  U20 (234.020-T: restore .golangci.yml linters.default: standard + verifyworkspace QF1001 tests)
      [depends on U1, U2, U3, U9, U10, U11, U14, U16, U17, U19]
```

---

## 5. Verification Record

| Gate ID | Kind | Command / Check | Working Directory | Pass Criteria | Result |
|---|---|---|---|---|---|
| `V1` | Executable | `go test ./...` | `.` | Exit `0`; all packages pass | `PENDING` (Ship execution) |
| `V2` | Executable | `go vet ./...` | `.` | Exit `0`; zero diagnostics | `PENDING` (Ship execution) |
| `V3` | Executable | `GOTOOLCHAIN=go1.27.0 golangci-lint run` | `.` | Exit `0`; `0 issues.` with `linters.default: standard` in `.golangci.yml` | `PENDING` (Ship execution) |
| `V4` | Executable | `.\.bin\gsd.exe verify-workspace --workspace . --json` | `.` | Exit `0`; `blockers: []`, `unresolved_placeholders: []`, `escalation_chain_directive_parity.ok == true` | `PENDING` (Ship execution) |
| `V5` | Executable | `.\.bin\gsd.exe gate pre-review --base main --json` | `.` | Exit `0`; `ART-01`, `ART-02`, `PAR-01`, `DOC-01` all `ran` (`ART-01`, `ART-02`, and `PAR-01` report `0` findings; `DOC-01` reports `0` findings on all newly modified/complete closures, and `1` expected historical finding on `170-S-162-F-post-merge-closure.md` only when carry-forward `.gsd/config.yaml` is dirty in the worktree) | `PENDING` (Ship execution) |
| `V6` | Executable | `.\.bin\gsd.exe gate line-endings --json` | `.` | Exit `0`; `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0` | `PENDING` (Ship execution) |
| `V7` | Executable | `npx --yes markdownlint-cli2 "docs/**/*.md" ".github/**/*.md"` | `.` | Exit `0`; zero MD001/MD025/MD041 violations (P-008) | `PENDING` (Ship execution) |

## Plan Review

Review pass 1: **PASS** (plan revision 2). See `docs/reviews/2026-11-14-post-240s-stabilization-detector-parity-and-linter-plan-review.md`.
