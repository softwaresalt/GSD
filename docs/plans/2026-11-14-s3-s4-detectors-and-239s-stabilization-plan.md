---
title: "Option 1 Implementation Plan: Cross-Surface Parity Detector PAR-01 (S3), Evidence & Documentation Validator DOC-01 (S4), and 239-S Stabilization Follow-Ups"
description: "Implementation plan for Feature 233-F / Shipment 240-S harvesting 39AA674D (S3: PAR-01 cross-surface golden parity detector), 3F80F8A3 (S4: DOC-01 evidence and documentation validator), 26A48A8C (Windows transient access-denied retry in ops.AtomicWriteFile), 70C6BECC (graceful agent-engram degradation during checkpoint restore), 7ABFE764 (ART-02 backlogroot/containment/hermeticity hardening), 63061C4F (escalation --unavailable token plumbing), E968DB6B (wiring CheckEscalationChainDirectiveParity into verify-workspace), and 0C91B025 (harness-config 1.4.0 operator adoption guidance and _ship Fallback path repair)."
doc_type: guide
source: docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md
date: "2026-11-14"
plan_id: "s3-s4-detectors-and-239s-stabilization"
artifact_version: 4
revision: 4
plan_revision: 4
plan_review_cycles: 2
status: "approved"
requires_plan_hardening: "yes"
feature_id: "233-F"
shipment_id: "240-S"
stash_entries:
  - "39AA674D"
  - "3F80F8A3"
  - "26A48A8C"
  - "70C6BECC"
  - "7ABFE764"
  - "63061C4F"
  - "E968DB6B"
  - "0C91B025"
compound_refs:
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from stash entries 39AA674D, 3F80F8A3, 26A48A8C, 70C6BECC, 7ABFE764, 63061C4F, E968DB6B, and 0C91B025 and deliberation docs/decisions/2026-11-14-s3-s4-detectors-and-239s-stabilization-deliberation.md"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md"
  - "revised to revision 2 addressing staging PR #94 Round 1 Copilot review threads PRRT_kwDOVWDC_s63YnnL (beforeRename inside renameWithWindowsRetry loop), PRRT_kwDOVWDC_s63YnnV (authoritative backlogroot.Resolve error preservation in ART-02), and PRRT_kwDOVWDC_s63Ynnl (full 7-persona review coverage including Python Reviewer and Agent-Native Parity Reviewer)"
  - "revised to revision 3 addressing staging PR #94 Round 2 Copilot review threads PRRT_kwDOVWDC_s63YyRM (include internal/cli/** and internal/checkpoint/** in PAR-01 incremental trigger contract), PRRT_kwDOVWDC_s63YyRU (resolve configured closure directory via gates.ResolveClosureDir in DOC-01), and PRRT_kwDOVWDC_s63YyRZ (revalidate referencing closure artifacts when close_evidence JSON changes in DOC-01)"
  - "revised to revision 4 addressing staging PR #94 Round 3 Copilot review threads PRRT_kwDOVWDC_s63ZA3G (align DOC-01 Check 2 readiness, compaction_status, and conditions completeness rules with gates.ClosureArtifactComplete in internal/gates/closure_contract.go:1321-1380 and carry malformed/open-condition/due_utc regressions into Unit 2), PRRT_kwDOVWDC_s63ZA3K (temporal truthfulness of PAR-01 Day-One Zero Blast Radius: distinguish static staging pre-planning inspection from future Ship execution acceptance criterion), and PRRT_kwDOVWDC_s63ZA3V (temporal truthfulness of DOC-01 Day-One Zero Blast Radius: distinguish static staging pre-planning survey of the 37 closures from future Ship execution acceptance criterion)"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md"
  - "review attempt 2: PASS (plan revision 3) -\u003e docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md"
  - "review attempt 2: PASS (plan revision 4) -\u003e docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md"
review_manifest: docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md
---

# Implementation Plan: Cross-Surface Parity (`PAR-01`), Evidence & Documentation Validator (`DOC-01`), and `239-S` Stabilization Follow-Ups

## 1. Problem Frame & Requirements Trace

This plan implements Feature `233-F` (Shipment `240-S`), harvesting Option 1 (`39AA674D`, `3F80F8A3`, `26A48A8C`, `70C6BECC`, `7ABFE764`, `63061C4F`, `E968DB6B`, `0C91B025`) deliberated in `docs/decisions/2026-11-14-s3-s4-detectors-and-239s-stabilization-deliberation.md`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-PAR01-DET` (`R-PAR-01`) | `39AA674D` (`S3` / `D-PAR` / `D-S3.1`) | Implement deterministic report-only detector `PAR-01` (`internal/detectors/par/par01.go` + `internal/detectors/par/par01_test.go`) with `TargetGlobs` and `par01Triggered` incremental trigger prefixes covering `.gsd/**`, `.mcp.json`, `templates/**`, `.github/**`, `internal/ops/**`, `internal/backlogsuf/**`, `internal/cli/**` (CLI review/git op registrations in `internal/cli/cli.go:1568–1580`), and `internal/checkpoint/**` (`checkpoint_scan` registration in `internal/checkpoint/scan.go`), validating (1) `.gsd/harness-manifest.yaml` template-to-installed-mirror enumeration and workspace containment, (2) `.mcp.json` `mcpServers.gsd.tools` vs. `ops.DefaultRegistry().ProjectionAllowlist()` parity, and (3) `.gsd/backlog-registry.yaml` operation/parameter/placeholder consistency and template registry parity (`templates/backlog/registries/<tool_name>.registry.yaml`). | `U1` (`233.001-T`), `U3` (`233.003-T`) |
| `R-DOC01-DET` (`R-DOC-01`) | `3F80F8A3` (`S4` / `S4-DOC` + `S4-PROV` / `D-S4.1`) | Implement deterministic report-only detector `DOC-01` (`internal/detectors/doc/doc01.go` + `internal/detectors/doc/doc01_test.go`) resolving the configured closure directory via `gates.ResolveClosureDir(root)` (`internal/gates/closure_contract.go:1243–1290`, honoring `docs.root` and `docs.subdirectories.closure` in `.gsd/config.yaml`, falling back to `docs/closure` when absent, and emitting `high`-severity `DOC-01/closure-dir-invalid` if `gates.ResolveClosureDir` fails) for both full-scan discovery (`<closure_dir>/*-post-merge-closure.md`) and incremental `ctx.TargetFiles` matching (inspecting changed closure `.md` files AND revalidating any `<closure_dir>/*-post-merge-closure.md` whose `close_evidence` resolves to a changed/deleted path in `ctx.TargetFiles`, or all closures when `.gsd/config.yaml`, `.gsd/workspace-profile.yaml`, or an evidence/JSON path under `<closure_dir>` changes), validating (1) required frontmatter keys (`shipment_id`, `feature_id`, `closure_status`, `compaction_status`, 40-hex `merge_commit_sha`, `close_path`, `close_evidence`) and filename prefix agreement, (2) readiness, `compaction_status` (`done` or `degraded`), and `closure_status` vs. `conditions` completeness invariants aligned with `gates.ClosureArtifactComplete` (`internal/gates/closure_contract.go:1321–1380`, rejecting `conditions: [{}]`, unsatisfied `satisfied: false`, non-boolean `satisfied`, missing `condition`/`description` text or `evidence`, and invalid/unquoted `due_utc` with a `high`-severity `DOC-01/closure-status-invalid` finding), (3) non-empty headings and uniform markdown table column counts outside fenced code blocks, and (4) contained `close_evidence` JSON existence, `shipment_id` provenance agreement (`S4-PROV`, `DOC-01/evidence-identity-mismatch`), and backlog `shipment_id`/`feature_id` resolution. | `U2` (`233.002-T`), `U3` (`233.003-T`) |
| `R-CLI-UNAVAIL` | `63061C4F` (`239-S` follow-up) & `39AA674D` / `3F80F8A3` | Register `PAR-01` and `DOC-01` alongside `ART-01` and `ART-02` in `runGatePreReview` (`internal/cli/cli.go`), and simplify escalation `--unavailable` token plumbing via `modelrouting.MergeRuntimeUnavailable(mr, unavailable)` in `internal/modelrouting/resolver.go` and `internal/cli/cli.go` with regression tests in `internal/cli/cli_test.go`. | `U3` (`233.003-T`) |
| `R-ATOMIC-WIN` | `26A48A8C` (`239-S` follow-up / `D-26A48A8C`) | Harden `atomicWriteFuncChecked` (`internal/ops/atomicwrite.go`) against transient Windows Defender `ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION` on existing writable regular destination files during `os.Rename` via a replaceable `renameFile` seam and bounded exponential-backoff retry (`renameWithWindowsRetry` / `renameWithRetry`, up to 6 attempts / `155ms` max budget) that invokes `beforeRename()` immediately before **every** rename attempt (including after each backoff sleep) and aborts immediately if `beforeRename()` fails, with unit/regression tests in `internal/ops/atomicwrite_test.go`. | `U4` (`233.004-T`) |
| `R-ART02-HARDEN` | `7ABFE764` (`239-S` follow-up / `D-7ABFE764`) | Consolidate `ART-02` (`internal/detectors/art/art02.go`) with `backlogroot.Resolve(root, nil)` as the sole authoritative root selector (preserving dual-root ambiguity, invalid/unavailable `BACKLOGIT_WORKSPACE_DIR` override, and symlink/reparse root errors as `high`-severity `ART-02/backlog-root-error` findings and stopping enumeration rather than falling back to scanning `backlogroot.CandidateNames`, allowing non-applicability only for a genuinely absent backlog with no override), contain `art02RefExists` via `ops.ResolveContainedPath`, and make `TestART02ZeroFindingsOnCurrentRepositoryQueue` in `internal/detectors/art/art02_test.go` hermetic with dual-root ambiguity, invalid-override, and symlink-escape test coverage. | `U5` (`233.005-T`) |
| `R-VERIFY-PARITY` | `E968DB6B` (`239-S` follow-up) | Wire `CheckEscalationChainDirectiveParity` into `VerifyWorkspaceMap` (`targetedChecks["escalation_chain_directive_parity"]`) in `internal/verifyworkspace/verify.go` and scope stale-token checks to the escalation directive window, with unit test coverage in `internal/verifyworkspace/contracts_test.go`. | `U6` (`233.006-T`) |
| `R-ADOPT-140` | `0C91B025` (`239-S` follow-up) | Add `### Migrating from 1.3.0 to 1.4.0` to `docs/tuning-guide.md`, update `.github/skills/install-harness/SKILL.md` (Step 3.4) and `.github/skills/tune-harness/SKILL.md` (Step 1.5e) for `1.4.0` `escalation.chain` / `unavailable_*` preservation and migration proposals, and repair the `_ship` agent `Fallback path` section in `.github/agents/_ship.agent.md` vs. `templates/agents/_ship.agent.md.tmpl`. | `U7` (`233.007-T`), `U8` (`233.008-T`), `U10` (`233.010-T`) |
| `R-PRUNE-RESTORE` | `70C6BECC` (Bug Report Remediation 3) | Update `templates/instructions/backlogit.instructions.md.tmpl` + `.github/instructions/backlogit.instructions.md`, `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md`, `templates/agents/_ship.agent.md.tmpl` + `.github/agents/_ship.agent.md`, and `.gsd/harness-manifest.yaml` checksums so mid-session `agent-engram` unreachability at checkpoint restore degrades gracefully (`ENGRAM_DEGRADED` / `TOOL_DEGRADED: agent-engram`) over `backlogit` `state_dump` and `docs/memory/`. | `U8` (`233.008-T`), `U9` (`233.009-T`), `U10` (`233.010-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, obeys P-004 surface declarations (`labels: [harness-surface:harness-architect]` on all Go units `U1`..`U6`; `labels: [harness-surface:none]` on the four docs/skill/template/mirror/manifest units `U7`..`U10`), and fits well within the 2-hour rule (`size: S` across all `10` tasks `233.001-T`..`233.010-T`, `unsized: 0`, `histogram: {"S": 10}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

### Unit 1 (`233.001-T`): `PAR-01` Cross-Surface Golden Parity Detector in `internal/detectors/par/`

* **Covers**: `R-PAR01-DET` / `R-PAR-01` (`39AA674D`, `D-S3.1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/detectors/par/par01.go`
  - `internal/detectors/par/par01_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Create `internal/detectors/par/par01.go` (`package par`) defining `DetectorID = "PAR-01"`, `Domain = "cross_surface_parity"`, `Version = "1.0.0"`, `Category = "agent_surface"`, `Description`, `TargetGlobs = []string{".gsd/**", ".gsd/harness-manifest.yaml", ".gsd/backlog-registry.yaml", ".mcp.json", "templates/**", ".github/**", "internal/ops/**", "internal/backlogsuf/**", "internal/cli/**", "internal/checkpoint/**"}`, `Detect(ctx detectors.DetectorContext) []detectors.DetectorFinding` (returning `nil` in RED), `Entry() detectors.DetectorEntry`, and `Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error)`.
     - Create `internal/detectors/par/par01_test.go` with:
       * `TestPAR01CrossSurfaceParityDetectsViolationsAndPassesValidWorkspace`: constructs a temporary workspace and verifies `Detect` emits `0` findings on a valid workspace (matching `.gsd/harness-manifest.yaml` installed files and `.tmpl` templates, `.mcp.json` `mcpServers.gsd.tools` matching `ops.DefaultRegistry().ProjectionAllowlist()`, and `.gsd/backlog-registry.yaml` matching `templates/backlog/registries/backlogit.registry.yaml` with valid `cli_command` placeholders and hook commands), and emits findings (`DetectorID == "PAR-01"`) for:
         1. a missing installed artifact or missing `.tmpl` source template in `.gsd/harness-manifest.yaml`,
         2. `.mcp.json` `mcpServers.gsd.tools` containing a wildcard `"*"`, an unprojected tool name, or omitting a projected tool from `ProjectionAllowlist()`,
         3. `.gsd/backlog-registry.yaml` declaring an operation with neither `mcp_tool` nor `cli_command`, a `cli_command` `{{placeholder}}` absent from both `params` and `field_mapping`, a `backlogsuf.RegistryCLISurfaceErrors` violation (e.g., `log_telemetry` declaring `cli_command`), or an operation key mismatch against `templates/backlog/registries/backlogit.registry.yaml`,
         4. a registration-only incremental change in `internal/cli/cli.go` or `internal/checkpoint/scan.go` (supplied via `ctx.TargetFiles = []string{"internal/cli/cli.go"}` and `ctx.TargetFiles = []string{"internal/checkpoint/scan.go"}`) triggering `PAR-01` execution (`Status == "ran"` / `StatusRan` via `detectors.AssembleSignals`) and detecting `.mcp.json` vs. `ProjectionAllowlist()` drift when a projected tool is omitted or unprojected.
       * `TestPAR01ZeroFindingsOnCurrentRepository`: Ship execution Day-One Zero Blast Radius acceptance test (since `internal/detectors/par/` does not exist at staging time and is created by Ship in `U1`) that runs `Detect(detectors.NewDetectorContext(repoRoot))` against the repository root once `PAR-01` is implemented and asserts `0` findings.
  2. **GREEN phase (`build-feature`)**:
     - Implement `Detect` (including `par01Triggered(ctx)` matching `.mcp.json` and prefixes `.gsd/`, `templates/`, `.github/`, `internal/ops/`, `internal/backlogsuf/`, `internal/cli/`, and `internal/checkpoint/` when `len(ctx.TargetFiles) > 0`), `Entry`, and `Register` in `internal/detectors/par/par01.go` without modifying `internal/detectors/par/par01_test.go`.

### Unit 2 (`233.002-T`): `DOC-01` Evidence & Documentation Validator Detector in `internal/detectors/doc/`

* **Covers**: `R-DOC01-DET` / `R-DOC-01` (`3F80F8A3`, `D-S4.1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/detectors/doc/doc01.go`
  - `internal/detectors/doc/doc01_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - Create `internal/detectors/doc/doc01.go` (`package doc`) defining `DetectorID = "DOC-01"`, `Domain = "documentation_evidence"`, `Version = "1.0.0"`, `Category = "artifact_hygiene"`, `Description`, `TargetGlobs = []string{"**/*-post-merge-closure.md", "docs/closure/*-post-merge-closure.md", ".gsd/config.yaml", ".gsd/workspace-profile.yaml"}`, `Detect(ctx detectors.DetectorContext) []detectors.DetectorFinding` (returning `nil` in RED), `Entry() detectors.DetectorEntry`, and `Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error)`.
     - Create `internal/detectors/doc/doc01_test.go` with:
       * `TestDOC01EvidenceAndDocumentationValidatorDetectsViolationsAndPassesValidClosure`: constructs temporary workspaces and verifies `Detect` emits `0` findings on a valid `200-S-150-F-post-merge-closure.md` artifact, and covers:
         1. missing or unparseable YAML frontmatter, missing required frontmatter keys, malformed `merge_commit_sha` (not 40-char lowercase hex), or filename prefix mismatch against `shipment_id` / `feature_id`,
         2. **Readiness, `compaction_status`, and `conditions` completeness (`gates.ClosureArtifactComplete` in `internal/gates/closure_contract.go:1321–1380`, `DOC-01/closure-status-invalid`)**: (i) `compaction_status` not in `{"done", "degraded"}` (e.g., `"pending"` or empty), (ii) `closure_status: "READY"` with non-list `conditions`, non-map entry, non-boolean `satisfied`, or an unsatisfied condition (`satisfied: false`), and (iii) `closure_status: "READY_WITH_CONDITIONS"` with an empty `conditions` list, a malformed empty mapping `conditions: [{}]` (missing `condition`/`description` text), an unsatisfied condition (`satisfied: false`), a non-boolean `satisfied` (e.g., `"true"`), a satisfied condition with missing/whitespace `evidence`, or a condition with an invalid/non-UTC/unquoted/impossible `due_utc` (e.g., `"2026-11-05T00:00:00-07:00"`, `"2026-02-30T00:00:00Z"`, or unquoted YAML date), while passing a valid `READY_WITH_CONDITIONS` closure where every condition has non-empty `condition` text, literal boolean `satisfied: true`, non-empty `evidence`, and optional valid quoted RFC3339 UTC `Z` `due_utc`,
         3. a markdown table with inconsistent column counts outside fenced code blocks or a document body with no markdown heading,
         4. missing/escaping `close_evidence` file, `close_evidence` JSON `shipment_id` disagreeing with frontmatter `shipment_id` (`S4-PROV`, `DOC-01/evidence-identity-mismatch`), or unresolved `shipment_id` / `feature_id` in `.backlogit/queue/` and `.backlogit/archive/`,
         5. **non-default configured closure directory (`gates.ResolveClosureDir`)**: a workspace whose `.gsd/config.yaml` configures `docs.root: "documentation"` and `docs.subdirectories.closure: "releases"` (discovering and validating `documentation/releases/*-post-merge-closure.md` in both full-scan and incremental `ctx.TargetFiles` modes), plus an invalid `.gsd/config.yaml` closure directory (e.g., `docs.subdirectories.closure: "../escape"`) emitting a `high`-severity `DOC-01/closure-dir-invalid` finding,
         6. **incremental `close_evidence` JSON revalidation (evidence-only & mixed changes)**: (a) an evidence-only incremental change where `ctx.TargetFiles` contains only closure `B`'s referenced `close_evidence` JSON path (mutated with a mismatched `shipment_id` or deleted), and (b) a mixed incremental change where valid closure `A`'s Markdown file and closure `B`'s referenced `close_evidence` JSON (mutated with a mismatched `shipment_id`) are both in `ctx.TargetFiles` while closure `B`'s Markdown file is not in `ctx.TargetFiles`, verifying in both cases that closure `B` is revalidated and emits `DOC-01/evidence-identity-mismatch` (or missing-evidence finding on deletion).
       * `TestDOC01ZeroFindingsOnCurrentRepository`: Ship execution Day-One Zero Blast Radius acceptance test (since `internal/detectors/doc/` does not exist at staging time and is created by Ship in `U2`) that runs `Detect` against the repository's `docs/closure/*-post-merge-closure.md` corpus once `DOC-01` is implemented and asserts `0` findings across all complete closure artifacts (the 36 `ClosureArtifactComplete` closures on disk, while verifying that the 1 historical open-condition closure `170-S-162-F-post-merge-closure.md` with `satisfied: false` on `RA-2` emits `DOC-01/closure-status-invalid` until attested and produces `0` findings once attested in a test copy).
  2. **GREEN phase (`build-feature`)**:
     - Implement `Detect` (resolving the closure directory via `gates.ResolveClosureDir(root)`, emitting `DOC-01/closure-dir-invalid` on error, enforcing `gates.ClosureArtifactComplete(frontmatter)` from `internal/gates/closure_contract.go:1321–1380` for Check 2 with `DOC-01/closure-status-invalid`, and in incremental mode `len(ctx.TargetFiles) > 0` inspecting both changed `<closure_dir>/*-post-merge-closure.md` files and every `<closure_dir>/*-post-merge-closure.md` whose `close_evidence` resolves to a changed/deleted target file or all closures when `.gsd/config.yaml`, `.gsd/workspace-profile.yaml`, or an evidence/JSON path changes), `Entry`, and `Register` in `internal/detectors/doc/doc01.go` without modifying `internal/detectors/doc/doc01_test.go`.

### Unit 3 (`233.003-T`): Register `PAR-01` & `DOC-01` in `gsd gate pre-review` and Simplify Escalation `--unavailable` Plumbing

* **Covers**: `R-PAR01-DET`, `R-DOC01-DET`, `R-CLI-UNAVAIL` (`39AA674D`, `3F80F8A3`, `63061C4F`)
* **Dependencies**: `233.001-T`, `233.002-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/cli/cli.go`
  - `internal/cli/cli_test.go`
  - `internal/modelrouting/resolver.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/modelrouting/resolver.go`, add exported constants `EscalationChainMaxLevels = 3`, `KeyUnavailableRoutes = "unavailable_routes"`, `KeyUnavailableFamilies = "unavailable_families"`, and stub `MergeRuntimeUnavailable(modelRouting map[string]any, tokens []string)` (no-op in RED).
     - In `internal/cli/cli_test.go`, add roster test `TestGatePreReviewRegistersPAR01AndDOC01AndMergeRuntimeUnavailableClassifiesTokens(t *testing.T)` asserting:
       * `runGatePreReview([]string{"--base", "HEAD", "--json"}, &stdout, &stderr)` exits `0` and emits a JSON report whose `outcomes` array includes `"ART-01"`, `"ART-02"`, `"PAR-01"`, and `"DOC-01"`;
       * `modelrouting.MergeRuntimeUnavailable(mr, []string{"architect", "claude-sonnet-5.5"})` on a `model_routing` map declaring `routes: {"architect": {"tier": "tier3", "model_family": "gpt-6.1-sol"}}` and `tier3: {"model_family": "claude-sonnet-5.5"}` places `"architect"` only in `mr["unavailable_routes"]` (not in `mr["unavailable_families"]`) and `"claude-sonnet-5.5"` only in `mr["unavailable_families"]` (not in `mr["unavailable_routes"]`), while `gsd routing resolve --kind escalation --unavailable ...` continues to advance across chain levels and exit `1` on exhaustion.
  2. **GREEN phase (`build-feature`)**:
     - Implement `MergeRuntimeUnavailable` in `internal/modelrouting/resolver.go` (reusing `unavailableList` and `KeyUnavailableRoutes` / `KeyUnavailableFamilies`).
     - Update `runGatePreReview` in `internal/cli/cli.go` to register `par.Register(reg)` and `doc.Register(reg)` alongside `art.Register(nil)`, and update `buildRoutingDocument` in `internal/cli/cli.go` to call `modelrouting.MergeRuntimeUnavailable(mr, unavailable)` without modifying `internal/cli/cli_test.go`.

### Unit 4 (`233.004-T`): Bounded Windows Transient `ERROR_ACCESS_DENIED` Retry in `ops.AtomicWriteFile`

* **Covers**: `R-ATOMIC-WIN` (`26A48A8C` / `D-26A48A8C`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/atomicwrite.go`
  - `internal/ops/atomicwrite_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/ops/atomicwrite.go`, add replaceable seam `var renameFile = os.Rename` (alias `atomicRenameFunc`) called by `atomicWriteFuncChecked`.
     - In `internal/ops/atomicwrite_test.go`, add roster test `TestAtomicWriteFile_RetriesTransientAccessDeniedOnExistingWritableDestination(t *testing.T)` asserting that:
       * When `renameFile` fails 3 times with `fs.ErrPermission` (simulating transient Windows Defender `ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION` while overwriting an existing writable `.zip` file) and succeeds on attempt 4, `AtomicWriteFile` succeeds, commits the new content, and leaves zero temporary files behind;
       * When `atomicWriteNormalizedChecked` / `atomicWriteFuncChecked` is called with a `beforeRename` callback (`internal/ops/caswrite.go:366-393`), `beforeRename()` is invoked immediately before **every** `renameFile(tmpName, path)` attempt (both on initial attempt `0` and after each backoff sleep before retry attempts `1..5`); if destination contents change or lock ownership is lost during backoff (`beforeRename` returns an error on attempt `1` after a transient `fs.ErrPermission` on attempt `0`), `atomicWriteFuncChecked` aborts immediately without calling `renameFile` again, removes `tmpName`, and leaves the modified destination untouched;
       * When `renameFile` fails with `fs.ErrPermission` on a **non-existent** destination or a **read-only** (`0o444`) destination, or fails with a non-permission error (`fs.ErrNotExist`), `AtomicWriteFile` does NOT retry (`attempts == 1`) and returns the error immediately;
       * When transient `fs.ErrPermission` persists past the retry budget (6 attempts), `AtomicWriteFile` returns the wrapped rename error and removes the temporary file.
  2. **GREEN phase (`build-feature`)**:
     - Implement `renameWithWindowsRetry(src, dst string, beforeRename func() error) error` (alias `renameWithRetry`) in `internal/ops/atomicwrite.go` (up to 6 attempts with `5ms, 10ms, 20ms, 40ms, 80ms` backoff when `isTransientRenameError(err)` holds and `path` exists as a writable regular file, running `beforeRename()` immediately before every `renameFile(src, dst)` attempt and aborting immediately if `beforeRename()` returns an error) without modifying `internal/ops/atomicwrite_test.go`.

### Unit 5 (`233.005-T`): Consolidate `ART-02` with `backlogroot` & `ops.ResolveContainedPath` and Make Live-Queue Test Hermetic

* **Covers**: `R-ART02-HARDEN` (`7ABFE764` / `D-7ABFE764`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/detectors/art/art02.go`
  - `internal/detectors/art/art02_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/detectors/art/art02_test.go`, add roster test `TestART02RejectsSymlinkEscapingReferenceAndRespectsBacklogRootOverride(t *testing.T)` asserting that:
       * A task in `.backlogit/queue/` whose `references:` entry points to an in-workspace symlink targeting a file outside `WorkspaceRoot` is flagged by `DetectART02` with an `"unresolved reference"` finding (`ops.ResolveContainedPath` containment);
       * When both `.backlog` and `.backlogit` exist with no `BACKLOGIT_WORKSPACE_DIR` override (`Ambiguous == true`), `DetectART02` emits a `high`-severity backlog-root error finding (`ART-02/backlog-root-error` / `multiple backlog directories are present`) and stops enumeration without scanning candidate directories;
       * When `BACKLOGIT_WORKSPACE_DIR` is set to an invalid or unavailable directory (e.g., `BACKLOGIT_WORKSPACE_DIR=invalid` or pointing to a missing `.backlog` directory while `.backlogit` exists) or when a backlog directory is a symlink (`backlogroot.IsSymlinkOrReparsePoint`), `DetectART02` emits a `high`-severity backlog-root error finding (`ART-02/backlog-root-error`) and stops enumeration rather than falling back to `.backlogit`;
       * When both `.backlog` and `.backlogit` exist and `BACKLOGIT_WORKSPACE_DIR=.backlog` is set, `DetectART02` selects `.backlog` authoritatively via `backlogroot.Resolve` and enumerates only `.backlog`;
       * When neither `.backlog` nor `.backlogit` exists and `BACKLOGIT_WORKSPACE_DIR` is unset (genuinely absent backlog), `DetectART02` returns `0` findings;
       * Make `TestART02ZeroFindingsOnCurrentRepositoryQueue` hermetic so it validates a self-contained temp workspace (`newArt02Workspace`) without depending on mutable live `.backlogit/queue/` state.
  2. **GREEN phase (`build-feature`)**:
     - Update `DetectART02`, `loadART02Items`, and `art02RefExists` in `internal/detectors/art/art02.go` so `backlogroot.Resolve(root, nil)` is the sole authoritative backlog root selector (emitting a `high`-severity `ART-02/backlog-root-error` finding and stopping enumeration on any `backlogroot.Resolve` error except a genuinely absent backlog with no override, and never falling back to scanning `backlogroot.CandidateNames`) and `art02RefExists` uses `ops.ResolveContainedPath` without modifying `internal/detectors/art/art02_test.go`.

### Unit 6 (`233.006-T`): Wire `CheckEscalationChainDirectiveParity` into `VerifyWorkspaceMap` & Scope Directive Window

* **Covers**: `R-VERIFY-PARITY` (`E968DB6B`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/contracts_test.go`
* **Changes**:
  1. **RED phase (`harness-architect` T2)**:
     - In `internal/verifyworkspace/contracts_test.go`, extend `TestEscalationChainDirectiveParity` (or add `TestVerifyWorkspaceReportsEscalationChainDirectiveParity`) asserting that:
       * `VerifyWorkspaceMap(home, home, t.TempDir())` populates `targeted_checks["escalation_chain_directive_parity"]` with `ok: true` on a clean copy of the workspace and `ok: false` (plus a blocker/error entry) when an escalation directive token is mutated in `.github/agents/_ship.agent.md`;
       * A retired model name appearing outside the escalation directive section (e.g., in an unrelated historical note at the top of `.github/agents/_ship.agent.md`) does not trigger a false-positive stale-route-claim error, whereas the same retired model name inside the `Escalation` section is flagged.
  2. **GREEN phase (`build-feature`)**:
     - Update `CheckEscalationChainDirectiveParity` (scoping the stale-token check to `extractEscalationDirectiveWindow(mirrorText)`) and wire `targetedChecks["escalation_chain_directive_parity"]` into `VerifyWorkspaceMap` in `internal/verifyworkspace/verify.go` without modifying `internal/verifyworkspace/contracts_test.go`.

### Unit 7 (`233.007-T`): Operator Adoption Guidance for `harness-config` `1.4.0` in `docs/tuning-guide.md`, `install-harness`, and `tune-harness`

* **Covers**: `R-ADOPT-140` (`0C91B025` part 1)
* **Dependencies**: `233.006-T`
* **Execution Posture**: `verification-gated` (`harness-surface:none`)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `docs/tuning-guide.md`
  - `.github/skills/install-harness/SKILL.md`
  - `.github/skills/tune-harness/SKILL.md`
* **Changes**:
  1. Add `### Migrating from 1.3.0 to 1.4.0` in `docs/tuning-guide.md` (immediately after `### Migrating from 1.1.0 to 1.2.0`) documenting when to stay on `1.3.0` vs. adopt `1.4.0` (`stage.escalation.chain`, `ship.escalation.chain`, `model_routing.unavailable_routes`, `model_routing.unavailable_families`), how `verify-workspace` validates `1.4.0` configs against `schemas/harness-config/1.4.0.schema.json`, and how `gsd routing resolve --kind escalation --unavailable` interacts with `1.4.0` chains vs. `1.3.0` chain-free configs.
  2. Update `.github/skills/install-harness/SKILL.md` (Step 3.4) to state that any operator-authored `<role>.escalation.chain`, `model_routing.unavailable_routes`, and `model_routing.unavailable_families` in a `1.4.0` config are carried over verbatim across re-install/merge-install, while configs below `1.4.0` omit those `1.4.0`-only keys.
  3. Update `.github/skills/tune-harness/SKILL.md` (Step 1.5e) to state that tune preserves operator-authored `<role>.escalation.chain` and `model_routing.unavailable_*` in `1.4.0` configs verbatim and proposes an opt-in `1.3.0` to `1.4.0` schema version bump when the operator adopts ordered escalation chains or static unavailability lists.

### Unit 8 (`233.008-T`): Graceful `agent-engram` Restore Degradation in `backlogit.instructions.md` (Template + Mirror) & Manifest Checksums

* **Covers**: `R-PRUNE-RESTORE` (`70C6BECC` part 1) and `R-ADOPT-140` manifest checksums (`0C91B025`)
* **Dependencies**: `233.007-T`
* **Execution Posture**: `verification-gated` (`harness-surface:none`)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/instructions/backlogit.instructions.md.tmpl`
  - `.github/instructions/backlogit.instructions.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `## Checkpoint-Recovery / Prune-on-Restore Protocol` (Applicability and Item 4) in `templates/instructions/backlogit.instructions.md.tmpl` and `.github/instructions/backlogit.instructions.md` so that `backlogit`'s `state_dump` (and `docs/memory/`) is treated as the authoritative checkpoint substrate and `agent-engram` as an optional context source: when `agent-engram` is unreachable at restore time (whether already `ENGRAM_DEGRADED` at startup OR becoming unreachable mid-session after an earlier `ENGRAM_OK`), log `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` (or `TOOL_DEGRADED: agent-engram`), perform bounded read-select-summarize directly over the restored `backlogit` `state_dump` and `docs/memory/` (preserving the Prune allowlist: active cursor, unresolved-checkpoint pointer, and gate verdicts), and proceed to resume — reserving fail-closed operator handoff strictly for when `backlogit` itself or the checkpoint `state_dump` is unreachable or malformed.
  2. Refresh the LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml` for `.github/instructions/backlogit.instructions.md`, `.github/skills/install-harness/SKILL.md`, and `.github/skills/tune-harness/SKILL.md`.

### Unit 9 (`233.009-T`): Graceful `agent-engram` Restore Degradation in `_stage.agent.md` (Template + Mirror + Manifest Checksum)

* **Covers**: `R-PRUNE-RESTORE` (`70C6BECC` part 2)
* **Dependencies**: `233.008-T`
* **Execution Posture**: `verification-gated` (`harness-surface:none`)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/agents/_stage.agent.md.tmpl`
  - `.github/agents/_stage.agent.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` Step 3 in `templates/agents/_stage.agent.md.tmpl` and `.github/agents/_stage.agent.md` so that whenever `agent-engram` is unreachable at restore time (whether `ENGRAM_DEGRADED` at startup or unreachable mid-session when attempting to read/prune state at restore), Stage logs `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` (or `TOOL_DEGRADED: agent-engram`), summarizes the restored checkpoint's `state_dump` (and `docs/memory/`) within the Prune allowlist bounds, and proceeds to resume — reserving fail-closed operator handoff strictly for when `backlogit` itself or the checkpoint `state_dump` is unreachable/malformed.
  2. Refresh the LF-normalized SHA-256 checksum for `.github/agents/_stage.agent.md` in `.gsd/harness-manifest.yaml`.

### Unit 10 (`233.010-T`): Graceful `agent-engram` Restore Degradation & Fallback Path Parity in `_ship.agent.md` (Template + Mirror + Manifest Checksum)

* **Covers**: `R-PRUNE-RESTORE` (`70C6BECC` part 3) and `R-ADOPT-140` `_ship` Fallback path repair (`0C91B025`)
* **Dependencies**: `233.009-T`
* **Execution Posture**: `verification-gated` (`harness-surface:none`)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/agents/_ship.agent.md.tmpl`
  - `.github/agents/_ship.agent.md`
  - `.gsd/harness-manifest.yaml`
* **Changes**:
  1. Update `OWNER-EXCLUSIVE, OPERATOR-CONFIRMED RESTORE` Step 3 in `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md` so that whenever `agent-engram` is unreachable at restore time (whether `ENGRAM_DEGRADED` at startup or unreachable mid-session when attempting to read/prune state at restore), Ship logs `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` (or `TOOL_DEGRADED: agent-engram`), summarizes the restored checkpoint's `state_dump` (and `docs/memory/`) within the Prune allowlist bounds, and proceeds to resume — reserving fail-closed operator handoff strictly for when `backlogit` itself or the checkpoint `state_dump` is unreachable/malformed.
  2. Restore the `**Fallback path — direct invocation without a Stage-prepared shipment**:` section in `.github/agents/_ship.agent.md` (immediately after `<!-- P-002.7:END -->`, matching `templates/agents/_ship.agent.md.tmpl` lines 314–335) and align the H6 anchor reference `(see the Fallback path in the Work Intake section above)` across both `templates/agents/_ship.agent.md.tmpl` and `.github/agents/_ship.agent.md`.
  3. Refresh the LF-normalized SHA-256 checksum for `.github/agents/_ship.agent.md` in `.gsd/harness-manifest.yaml`.

---

## 3. Plan Hardening (P-006)

* **Requires plan hardening**: `yes` (touches `internal/ops/atomicwrite.go`, `internal/cli/cli.go`, `internal/modelrouting/resolver.go`, `internal/verifyworkspace/verify.go`, `internal/detectors/`, and 3 core agent/instruction template+mirror pairs plus `.gsd/harness-manifest.yaml`).

### 3.1 Protected Invariants

1. **`INV-S3-1` (`PAR-01` Report-Only, Registration-Aware Triggering & Day-One Zero Blast Radius Acceptance Criterion)**: `PAR-01` is deterministic and report-only (`Status == "ran"`), includes `internal/cli/**` and `internal/checkpoint/**` alongside `.gsd/**`, `.mcp.json`, `templates/**`, `.github/**`, `internal/ops/**`, and `internal/backlogsuf/**` in both `TargetGlobs` and `par01Triggered(ctx)` so registration-only changes in `internal/cli/cli.go` or `internal/checkpoint/scan.go` trigger parity validation in incremental `gate pre-review --base` runs, never mutates workspace files, and is gated by the required Ship execution Day-One Zero Blast Radius acceptance criterion (`U1` / `U3`) that once `internal/detectors/par/` is implemented and registered by Ship (following Stage's static pre-planning inspection of `.gsd/harness-manifest.yaml`, `.mcp.json`, and `.gsd/backlog-registry.yaml`), running `PAR-01` against the clean `GSD` repository workspace MUST emit `0` findings.
2. **`INV-S4-2` (`DOC-01` Report-Only, `gates.ResolveClosureDir` Discovery, `gates.ClosureArtifactComplete` Readiness, `close_evidence` Revalidation & Day-One Zero Blast Radius Acceptance Criterion)**: `DOC-01` is deterministic and report-only (`Status == "ran"`), resolves the configured closure directory via `gates.ResolveClosureDir(root)` (`internal/gates/closure_contract.go:1243–1290`, emitting `DOC-01/closure-dir-invalid` on error and defaulting to `docs/closure` when unconfigured), enforces `gates.ClosureArtifactComplete(frontmatter)` (`internal/gates/closure_contract.go:1321–1380`) for `compaction_status` (`done` or `degraded`) and `closure_status` vs. `conditions` completeness (`DOC-01/closure-status-invalid`), revalidates referencing `<closure_dir>/*-post-merge-closure.md` files whenever their referenced `close_evidence` JSON is modified or deleted in `ctx.TargetFiles` (including evidence-only and mixed changes alongside another closure `.md` edit), validates all closure artifacts using `ops.ResolveContainedPath`, and is gated by the required Ship execution Day-One Zero Blast Radius acceptance criterion (`U2` / `U3`) that once `internal/detectors/doc/` is implemented and registered by Ship (following Stage's static pre-planning survey of the 37 `docs/closure/*-post-merge-closure.md` files on disk: 36 complete closures plus 1 historical open-condition closure `170-S-162-F-post-merge-closure.md`), running `DOC-01` MUST emit `0` findings across all complete closure artifacts in `GSD` and on incremental `gsd gate pre-review` runs.
3. **`INV-OPS-3` / `INV-WIN-4` (`ops.AtomicWriteFile` Safety, Per-Attempt `beforeRename`, & Bounded Retry)**: `ops.AtomicWriteFile` still refuses symlink and non-regular destinations, writes via a same-directory temp file, fsyncs before close, invokes `beforeRename()` immediately before **every** `renameFile(tmpName, path)` attempt inside the retry loop (aborting immediately and removing `tmpName` if `beforeRename()` fails after backoff, preserving `internal/ops/caswrite.go:366-393` CAS digest and lock-ownership checks), and retries `os.Rename` **only** when the destination already exists as a writable regular file and `os.Rename` returns a transient permission/sharing error (`<= 6` attempts, `<= 155ms` total sleep budget).
4. **`INV-ART02-4` / `INV-ART02-5` (`ART-02` Authoritative `backlogroot.Resolve`, Containment & Hermeticity)**: `ART-02` uses `backlogroot.Resolve(root, nil)` as its sole authoritative backlog root selector and never falls back to scanning `backlogroot.CandidateNames` on a `backlogroot.Resolve` error (preserving dual-root ambiguity, invalid/unavailable `BACKLOGIT_WORKSPACE_DIR` override, and symlink/reparse root errors as `high`-severity `ART-02/backlog-root-error` findings and stopping enumeration immediately, while returning `0` findings only for a genuinely absent backlog with no override); `art02RefExists` rejects any reference path that escapes `WorkspaceRoot` via symlinks or junctions (`ops.ResolveContainedPath`), and `art02_test.go` unit tests are hermetic against live `.backlogit/queue/` mutations.
5. **`INV-PRUNE-5` (`backlogit` Authoritative Checkpoint Substrate & Paired Mirror Checksums)**: Checkpoint restore treats `backlogit`'s `state_dump` (and `docs/memory/`) as authoritative and `agent-engram` as an optional context source that degrades gracefully (`ENGRAM_DEGRADED` / `TOOL_DEGRADED: agent-engram`) whenever unreachable at startup or mid-session, while failing closed whenever `backlogit` or `state_dump` is unreachable/malformed; all modified `.github/` mirrors match their LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`.

### 3.2 Action Risk Table (`strict-safety`)

| Unit | `ProposedAction` | `ActionRisk` | Mitigation & Verification |
|---|---|---|---|
| `U1` (`233.001-T`) | Add report-only `PAR-01` detector (`internal/detectors/par/`) | `safe` | Pure read-only detector; verified by `go test ./internal/detectors/par/...` |
| `U2` (`233.002-T`) | Add report-only `DOC-01` detector (`internal/detectors/doc/`) | `safe` | Pure read-only detector using `ops.ResolveContainedPath`; verified by `go test ./internal/detectors/doc/...` |
| `U3` (`233.003-T`) | Register `PAR-01`/`DOC-01` in `runGatePreReview` & classify `--unavailable` tokens | `moderate` | Preserves `ART-01`/`ART-02` registration and existing `--unavailable` CLI behavior; verified by `go test ./internal/cli/... ./internal/modelrouting/...` |
| `U4` (`233.004-T`) | Add bounded retry on transient Windows rename lock in `ops.AtomicWriteFile` | `moderate` | Bounded to 6 attempts (`155ms` max) on existing writable regular destination files; verified by `go test ./internal/ops/... ./internal/deploy/...` |
| `U5` (`233.005-T`) | Harden `ART-02` backlogroot & symlink reference containment | `safe` | Uses `backlogroot.Resolve` and `ops.ResolveContainedPath`; verified by `go test ./internal/detectors/art/...` |
| `U6` (`233.006-T`) | Wire `CheckEscalationChainDirectiveParity` into `VerifyWorkspaceMap` | `safe` | Scoped to escalation directive window and self-install/present pairs; verified by `go test ./internal/verifyworkspace/...` |
| `U7`–`U10` (`233.007-T`..`233.010-T`) | Update docs, global skills, template+mirror pairs, and `.gsd/harness-manifest.yaml` checksums | `moderate` | Sequential dependency chain `U7 -> U8 -> U9 -> U10` prevents manifest conflicts; verified by `gsd verify-workspace --workspace . --json` and `gsd gate line-endings --json` |

### 3.3 Failure Modes & Edge-Case Matrix

| Edge Case | Expected Deterministic Behavior |
|---|---|
| `ops.DefaultRegistry()` has no registered ops in an isolated package test running `PAR-01` | `PAR-01` falls back to the canonical projected allowlist `["checkpoint_scan", "review_record-result", "review_recover-recording"]` when `ops.DefaultRegistry().List()` is empty. |
| Registration-only change in `internal/cli/cli.go` (`internal/cli/cli.go:1568–1580`) or `internal/checkpoint/scan.go` alters `ProjectionAllowlist()` without touching `.mcp.json` or `internal/ops/` | `PAR-01`'s `TargetGlobs` and `par01Triggered(ctx)` include `internal/cli/**` and `internal/checkpoint/**`, so incremental `gsd gate pre-review --base <ref>` runs `PAR-01` (`Status == "ran"`) and detects `.mcp.json` vs. `ProjectionAllowlist()` drift. |
| Workspace configures a non-default closure directory in `.gsd/config.yaml` (e.g., `docs.root: "documentation"`, `docs.subdirectories.closure: "releases"`) or has an invalid `docs.subdirectories.closure` | `DOC-01` resolves the closure directory via `gates.ResolveClosureDir(root)` (`internal/gates/closure_contract.go:1243–1290`) for both full-scan discovery (`<closure_dir>/*-post-merge-closure.md`) and incremental `ctx.TargetFiles` matching; if `gates.ResolveClosureDir(root)` returns an error, `DOC-01` emits a `high`-severity `DOC-01/closure-dir-invalid` finding against `.gsd/config.yaml` and stops enumeration. |
| Incremental `ctx.TargetFiles` modifies closure `A`'s `.md` file alongside closure `B`'s referenced `close_evidence` JSON (or modifies/deletes only closure `B`'s `close_evidence` JSON) without modifying closure `B`'s `.md` file | `DOC-01` includes every `<closure_dir>/*-post-merge-closure.md` whose `close_evidence` resolves to a changed/deleted target file (as well as changed closure `.md` files) in the incremental validation set, revalidating closure `B` and emitting `DOC-01/evidence-identity-mismatch` (or missing-evidence finding). |
| Closure frontmatter violates `gates.ClosureArtifactComplete` (`internal/gates/closure_contract.go:1321–1380`): `compaction_status` not in `{"done", "degraded"}`, `closure_status == "READY"` with open/malformed `conditions`, or `closure_status == "READY_WITH_CONDITIONS"` with `conditions: [{}]`, `satisfied: false`, non-boolean `satisfied`, missing `condition`/`description` text or `evidence`, or invalid/unquoted `due_utc` | `DOC-01` Check 2 delegates to `gates.ClosureArtifactComplete(frontmatter)` (or enforces its exact predicate) and emits a `high`-severity `DOC-01/closure-status-invalid` finding so incomplete or malformed closures can never be reported as clean. |
| `os.Rename` fails with `fs.ErrPermission` on a read-only (`0o444`) or non-existent destination | `renameWithWindowsRetry` / `renameWithRetry` checks that the destination exists as a regular file with write permission (`mode.Perm()&0o200 != 0`) before retrying; read-only or missing destinations fail on attempt 1 with zero sleep. |
| Destination file content changes or CAS lock ownership is lost (`beforeRename` fails in `internal/ops/caswrite.go:366-393`) during backoff between rename attempts | `renameWithWindowsRetry` / `renameWithRetry` invokes `beforeRename()` immediately before **every** rename attempt (including after each backoff sleep); when `beforeRename()` returns an error, it aborts immediately without calling `renameFile` again, removes `tmpName`, and leaves the modified destination untouched. |
| Both `.backlog` and `.backlogit` exist with no `BACKLOGIT_WORKSPACE_DIR` override, or `BACKLOGIT_WORKSPACE_DIR` is invalid/unavailable | `ART-02` calls `backlogroot.Resolve(root, nil)` as the sole authoritative root selector, emits a `high`-severity `ART-02/backlog-root-error` finding preserving the `backlogroot.Resolve` error, and stops enumeration immediately without scanning `backlogroot.CandidateNames`; `0` findings are returned only when the backlog is genuinely absent with no override. |
| Symlink inside `docs/` pointing outside `WorkspaceRoot` cited in task `references:` or closure `close_evidence` | `ops.ResolveContainedPath` rejects the symlink escape with `ErrPathEscape`, and `ART-02` / `DOC-01` emits an unresolved-reference / invalid-evidence finding. |
| `agent-engram` was `ENGRAM_OK` at session start but times out during checkpoint restore | Agent logs `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` (or `TOOL_DEGRADED: agent-engram`), summarizes `state_dump` within the Prune allowlist bounds, and resumes without halting. |

### 3.4 Rollback & Monitoring

* **Rollback**: Single-PR revert via `git revert -m 1 <merge_sha>`, or per-task reverse topological revert (`233.010-T` -> `233.009-T` -> `233.008-T` -> `233.007-T` -> `233.006-T`, `233.005-T`, `233.004-T`, and `233.003-T` -> `233.002-T` / `233.001-T`).
* **Monitoring**: Verify `go build ./...`, `go test ./...` (including `internal/deploy` on Windows), `golangci-lint run`, `gofmt -l cmd internal`, `.\.bin\gsd.exe gate pre-review --base main --json` (`ART-01`, `ART-02`, `PAR-01`, `DOC-01` all `ran` with `0` findings), `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers, `escalation_chain_directive_parity.ok == true`), and `.\.bin\gsd.exe gate line-endings --json` (`crlf_count: 0`).

---

## 4. Dependency Graph

```text
233.001-T (U1: PAR-01 detector in internal/detectors/par/par01.go + par01_test.go) ──┐
                                                                                     ├──> 233.003-T (U3: register PAR-01 & DOC-01 in cli.go + MergeRuntimeUnavailable in resolver.go & cli_test.go)
233.002-T (U2: DOC-01 detector in internal/detectors/doc/doc01.go + doc01_test.go) ──┘
233.004-T (U4: bounded Windows rename retry in internal/ops/atomicwrite.go + atomicwrite_test.go)
233.005-T (U5: ART-02 backlogroot/containment/hermetic test in internal/detectors/art/art02.go + art02_test.go)
233.006-T (U6: wire CheckEscalationChainDirectiveParity in internal/verifyworkspace/verify.go + contracts_test.go)
  └──> 233.007-T (U7: 1.4.0 adoption guide in docs/tuning-guide.md + install-harness/SKILL.md + tune-harness/SKILL.md)
         └──> 233.008-T (U8: backlogit.instructions.md.tmpl + mirror + .gsd/harness-manifest.yaml checksums)
                └──> 233.009-T (U9: _stage.agent.md.tmpl + mirror + .gsd/harness-manifest.yaml checksum)
                       └──> 233.010-T (U10: _ship.agent.md.tmpl + mirror + .gsd/harness-manifest.yaml checksum)
```

## Plan Review

Review pass 2: **PASS** (plan revision 4). See `docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md`.
