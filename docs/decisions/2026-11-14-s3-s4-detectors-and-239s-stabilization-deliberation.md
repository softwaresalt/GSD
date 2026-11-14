---
title: "Option 1 Deliberation: Cross-Surface Parity Detector PAR-01 (S3), Evidence & Documentation Detector DOC-01 (S4), and 239-S Stabilization Follow-Ups"
description: "Stage deliberation synthesizing portfolio units S3 (39AA674D: PAR-01 cross-surface golden parity detector) and S4 (3F80F8A3: DOC-01 evidence and documentation validator) with 239-S stabilization follow-ups (26A48A8C, 70C6BECC, 7ABFE764, 63061C4F, E968DB6B, 0C91B025) into Feature 233-F (Shipment 240-S), including P-021 C5/C6 duplicate detection and late-identifier reconciliation."
topic: "How should gsd stage portfolio units S3 (PAR-01, 39AA674D) and S4 (DOC-01, 3F80F8A3) alongside the six stabilization and 239-S follow-up items (26A48A8C, 70C6BECC, 7ABFE764, 63061C4F, E968DB6B, 0C91B025) into a width-isolated, <=3-file-per-task release unit (Feature 233-F / Shipment 240-S)?"
depth: "standard"
decision_status: "decided"
promoted_to: "plan"
doc_type: decision
date: "2026-11-14"
source_stash:
  - "39AA674D"
  - "3F80F8A3"
  - "26A48A8C"
  - "70C6BECC"
  - "7ABFE764"
  - "63061C4F"
  - "E968DB6B"
  - "0C91B025"
linked_artifacts:
  - "docs/decisions/2026-08-31-dark-factory-staging-triage-and-shipment-portfolio.md"
  - "docs/decisions/2026-11-13-s2-soundness-linter-and-r2-escalation-chain-deliberation.md"
  - "docs/plans/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan.md"
  - "docs/reviews/2026-11-14-s3-s4-detectors-and-239s-stabilization-plan-review.md"
  - "docs/closure/239-S-232-F-post-merge-closure.md"
  - "docs/bugs/2026-11-11-ship-upfront-harness-and-checkpoint-restore-bug-report.md"
tags:
  - "par-01"
  - "doc-01"
  - "art-02"
  - "detectors"
  - "atomicwrite"
  - "model-routing"
  - "checkpoint-restore"
  - "p-021"
---

# Option 1 Deliberation: Cross-Surface Parity (`S3` / `PAR-01`), Evidence & Documentation Validator (`S4` / `DOC-01`), and `239-S` Stabilization Follow-Ups

## 1. Context, Routing & Problem Frame

Under `DARK_MODE_ACTIVE` (P-017) with resolved Stage route `gemini-4-argon` / `google` / `high` / `long_context` (`tier3`, P-013.5) and escalation route `gpt-6.1-sol` / `openai` / `high` / `long_context` (P-013.6), Shipment `239-S` (`232-F`) is merged (`PR #92`, merge commit `a5f9732bce30515e3a4817789b52b62f2a3f29b7`, `last_code_affecting_head: f7db88fca3b9ddac5b798ebc4ec3428e56308159`) and closed (`docs/closure/239-S-232-F-post-merge-closure.md`, `archived_status: shipped`, `conditions: []`).

The operator selected **Option 1** for this staging run, combining the next two eligible deterministic pre-review detector units from `docs/decisions/2026-08-31-dark-factory-staging-triage-and-shipment-portfolio.md` (`S3` and `S4`) with the six stabilization and `239-S` follow-up items into a single covering feature (`233-F`, Shipment `240-S`):

1. **`39AA674D` (`critical/feature`, Portfolio Unit `S3` — `D-PAR` Cross-Surface Golden Parity Framework)**:
   Implement deterministic report-only detector `PAR-01` (`internal/detectors/par/par01.go` + `internal/detectors/par/par01_test.go`) validating cross-surface golden parity across template-to-installed-mirror enumeration in `.gsd/harness-manifest.yaml`, CLI vs. MCP projected operation parity between `.mcp.json` (`mcpServers.gsd.tools`) and `ops.DefaultRegistry().ProjectionAllowlist()`, and backlog registry operation/parameter consistency in `.gsd/backlog-registry.yaml` (and its template mirror `templates/backlog/registries/backlogit.registry.yaml`), and register `PAR-01` in `gsd gate pre-review` (`internal/cli/cli.go`).
2. **`3F80F8A3` (`high/feature`, Portfolio Unit `S4` — `S4-DOC` / `S4-PROV` API-Backed Evidence & Documentation Validator)**:
   Implement deterministic report-only detector `DOC-01` (`internal/detectors/doc/doc01.go` + `internal/detectors/doc/doc01_test.go`) validating documentation/closure/readiness frontmatter, `compaction_status` and `closure_status` vs. `conditions` completeness invariants aligned with `gates.ClosureArtifactComplete` (`internal/gates/closure_contract.go:1321–1380`), markdown table column count and heading structure consistency, repo-relative path containment/existence (`close_evidence`), backlog `shipment_id`/`feature_id` citation resolution, and structured closure evidence provenance agreement (`docs/closure/evidence/*.json` `shipment_id` matching closure frontmatter `shipment_id`), and register `DOC-01` in `gsd gate pre-review` (`internal/cli/cli.go`).
3. **`26A48A8C` (`low/bug`, P-021 `DEFERRED SCOPE EXPANSION` from `239-S`)**:
   Make `ops.AtomicWriteFile` / `ops.AtomicWriteFunc` (`internal/ops/atomicwrite.go`, consumed by `internal/deploy`) resilient against transient Windows Defender `ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION` when overwriting an existing `.zip` or destination file during `os.Rename` via bounded retry with exponential backoff, distinguishing transient lock contention on a writable regular file from permanent permission denials or missing directories.
4. **`70C6BECC` (`high/bug`, Companion Bug Report `docs/bugs/2026-11-11-ship-upfront-harness-and-checkpoint-restore-bug-report.md` Remediation 3)**:
   Update `templates/instructions/backlogit.instructions.md.tmpl` + `.github/instructions/backlogit.instructions.md`, `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md`, `templates/agents/_ship.agent.md.tmpl` + `.github/agents/_ship.agent.md`, and `.gsd/harness-manifest.yaml` checksums so mid-session `agent-engram` unreachability during checkpoint restore degrades gracefully (`ENGRAM_DEGRADED` / `TOOL_DEGRADED: agent-engram`) over `backlogit` `state_dump` (and `docs/memory/`), reserving fail-closed operator handoff strictly for when `backlogit` itself or the checkpoint `state_dump` is unreachable/malformed.
5. **`7ABFE764` (`low/task`, P-021 `DEFERRED SCOPE EXPANSION` from `239-S`)**:
   Consolidate `ART-02` (`internal/detectors/art/art02.go`) with shared backlog helpers (`backlogroot.Resolve` / `backlogroot.CandidateNames` / `backlogroot.IsSymlinkOrReparsePoint`), contain `art02RefExists` reference resolution against symlink/junction traversal outside `WorkspaceRoot` via `ops.ResolveContainedPath`, and make `TestART02ZeroFindingsOnCurrentRepositoryQueue` in `internal/detectors/art/art02_test.go` hermetic.
6. **`63061C4F` (`low/task`, P-021 `DEFERRED SCOPE EXPANSION` from `239-S`)**:
   Simplify escalation `--unavailable` token plumbing between `internal/cli/cli.go` (`mergeRoutingUnavailable` / `buildRoutingDocument`) and `internal/modelrouting/resolver.go` so runtime `--unavailable` tokens are classified cleanly (`MergeRuntimeUnavailable` routing catalog route names into `unavailable_routes` and model families into `unavailable_families` using shared constants and `unavailableList`), with regression tests.
7. **`E968DB6B` (`low/task`, P-021 `DEFERRED SCOPE EXPANSION` from `239-S`)**:
   Wire `CheckEscalationChainDirectiveParity` (`internal/verifyworkspace/verify.go`) into `VerifyWorkspaceMap` (`targeted_checks["escalation_chain_directive_parity"]`) and scope its stale-token check to the escalation directive window so directive drift is caught by `gsd verify-workspace` with unit test coverage in `internal/verifyworkspace/contracts_test.go`.
8. **`0C91B025` (`low/task`, P-021 `DEFERRED SCOPE EXPANSION` from `239-S`)**:
   Provide operator adoption guidance for `harness-config` `1.4.0`: add a `### Migrating from 1.3.0 to 1.4.0` section in `docs/tuning-guide.md`, update `.github/skills/install-harness/SKILL.md` (Step 3.4) and `.github/skills/tune-harness/SKILL.md` (Step 1.5e) for `1.4.0` `escalation.chain` / `unavailable_*` preservation and migration proposals, repair the `_ship` agent `Fallback path` anchor section in `.github/agents/_ship.agent.md` vs. `templates/agents/_ship.agent.md.tmpl`, and refresh `.gsd/harness-manifest.yaml` checksums.

### 1.1 `grill-me` Phase 0 Gate & Compound Learnings (Step 1.8)

* **`GRILL_ME_INTENT_CRYSTALLIZED` (Phase 0 non-blocking under `DARK_MODE_ACTIVE`)**: All 8 scoped stash items have explicit target files, deterministic acceptance checks, and zero un-inferrable architectural or destructive boundaries. Phase 0 passed without interactive operator prompts.
* **Step 1.8 Learnings Retrieved (`confidence: high`)**:
  - `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` & `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md`: Always use `ops.ResolveContainedPath(root, candidate)` so symlink or junction components are resolved before `..` traversal and verified within the resolved `WorkspaceRoot`.
  - `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md`: Compute `.gsd/harness-manifest.yaml` checksums over LF-normalized bytes (`ops.NormalizeManagedTextBytes` / `git cat-file -p :<path>`), never via PowerShell text redirection.
  - `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` (`RC-1` / `RC-2` / `RC-10`): Propagate contract updates across both `.tmpl` templates and installed `.github/` mirrors in atomic 3-file units (`template` + `mirror` + `.gsd/harness-manifest.yaml`), and avoid bare `[0-9]{3}-DL` tokens in backlog item descriptions when no `.backlogit/archive/<id>-DL.md` file exists on disk (referencing `docs/decisions/2026-08-31-dark-factory-staging-triage-and-shipment-portfolio.md` instead).

---

## 2. P-021 C5/C6 Triage, Duplicate Scan & Late-Identifier Reconciliation

Per `_stage.agent.md` Step 1 (`Deferred-Expansion Triage Obligations`, P-021 C5/C6), Stage executed:
1. **(A) Unconditional Duplicate Detection**: Scanned all `365` active stash entries in `.backlogit/stash.jsonl` and `141` archived stash entries in `.backlogit/archive/stash.jsonl` across all 8 scoped IDs (`39AA674D`, `3F80F8A3`, `26A48A8C`, `70C6BECC`, `7ABFE764`, `63061C4F`, `E968DB6B`, `0C91B025`). **Outcome: `CLEAN DUPLICATE SCAN` (`0` duplicates found; `0` duplicate merges/archivals required).** Near-neighbors inspected and confirmed distinct: active `8A8409A3` concerns `internal/ops/reviewrecord.go` (from `225-S`), archived `4D4C28F0` and `E3F687A1` were prior companion-doc publication/historical-note tasks for `70C6BECC` already completed and archived in `236-S` and `239-S`.
2. **(B) Mandatory Late-Identifier Reconciliation**: Triggered on all five `239-S` `DEFERRED SCOPE EXPANSION` entries (`26A48A8C`, `7ABFE764`, `63061C4F`, `E968DB6B`, `0C91B025`) whose `SOURCE REFS` recorded `PR=N/A (pre-PR local review); review-thread=N/A.` at capture time. Stage recovered the originating `PR #92`, merge commit `a5f9732bce30515e3a4817789b52b62f2a3f29b7`, `last_code_affecting_head: f7db88fca3b9ddac5b798ebc4ec3428e56308159`, and closure record `docs/closure/239-S-232-F-post-merge-closure.md`, and updated all five entries in place via `backlogit stash edit <id> --text ... --jsonrpc` (while `review-thread=N/A` stands as a truthful terminal record for pre-PR local review threadless captures):

| Stash ID | Kind / Priority | Duplicate Scan (A) | Late-Identifier Reconciliation (B) | Stage Disposition & Target Unit(s) |
|---|---|---|---|---|
| `39AA674D` | `feature` / `critical` | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Not a deferred expansion (no `N/A` source refs). Normalized into portfolio unit `S3` (`D-PAR`). | **CONSUMED & ARCHIVED**: Full in-repo `gsd` detector unit `PAR-01` (`internal/detectors/par/par01.go` + `par01_test.go`) and `gsd gate pre-review` registration delivered in `233.001-T` (`U1`) and `233.003-T` (`U3`). |
| `3F80F8A3` | `feature` / `high` | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Not a deferred expansion (no `N/A` source refs). Normalized into portfolio unit `S4` (`S4-DOC` + `S4-PROV`). | **CONSUMED & ARCHIVED**: Full in-repo `gsd` detector unit `DOC-01` (`internal/detectors/doc/doc01.go` + `doc01_test.go`), covering both `S4-DOC` (closure/readiness frontmatter, table/heading/condition consistency, repo-relative path & backlog citations) and `S4-PROV` (closure frontmatter provenance agreement with `docs/closure/evidence/*.json`), plus `gsd gate pre-review` registration delivered in `233.002-T` (`U2`) and `233.003-T` (`U3`). |
| `D911A3B2` | `epic` / `critical` | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Program epic for `S1`–`S10` in `docs/decisions/2026-08-31-dark-factory-staging-triage-and-shipment-portfolio.md`. | **RETAINED ACTIVE (NOT ARCHIVED)**: Program epic remains active in `.backlogit/stash.jsonl` per portfolio rules while remaining units (`S5`–`S10`) are staged in subsequent cycles. |
| `26A48A8C` | `bug` / `low` (`DEFERRED SCOPE EXPANSION`) | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#92` (`a5f9732bce30515e3a4817789b52b62f2a3f29b7`, `f7db88fca3b9ddac5b798ebc4ec3428e56308159`, `docs/closure/239-S-232-F-post-merge-closure.md`); `review-thread=N/A` (threadless pre-PR local review) stands as truthful terminal record. | **CONSUMED & ARCHIVED**: Delivered in `233.004-T` (`U4`: `internal/ops/atomicwrite.go` + `internal/ops/atomicwrite_test.go`). |
| `70C6BECC` | `bug` / `high` | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Companion bug report `docs/bugs/2026-11-11-ship-upfront-harness-and-checkpoint-restore-bug-report.md` Remediation 3 (historical note already added in `239-S` via `E3F687A1`; downstream workspace drift tracked separately under `B60A27EC`). | **CONSUMED & ARCHIVED**: Delivered across `233.008-T` (`U8`), `233.009-T` (`U9`), and `233.010-T` (`U10`). |
| `7ABFE764` | `task` / `low` (`DEFERRED SCOPE EXPANSION`) | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#92` (`a5f9732bce30515e3a4817789b52b62f2a3f29b7`, `f7db88fca3b9ddac5b798ebc4ec3428e56308159`, `docs/closure/239-S-232-F-post-merge-closure.md`); `review-thread=N/A` stands. | **CONSUMED & ARCHIVED**: Delivered in `233.005-T` (`U5`: `internal/detectors/art/art02.go` + `internal/detectors/art/art02_test.go`). |
| `63061C4F` | `task` / `low` (`DEFERRED SCOPE EXPANSION`) | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#92` (`a5f9732bce30515e3a4817789b52b62f2a3f29b7`, `f7db88fca3b9ddac5b798ebc4ec3428e56308159`, `docs/closure/239-S-232-F-post-merge-closure.md`); `review-thread=N/A` stands. | **CONSUMED & ARCHIVED**: Delivered in `233.003-T` (`U3`: `internal/cli/cli.go`, `internal/cli/cli_test.go`, `internal/modelrouting/resolver.go`). |
| `E968DB6B` | `task` / `low` (`DEFERRED SCOPE EXPANSION`) | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#92` (`a5f9732bce30515e3a4817789b52b62f2a3f29b7`, `f7db88fca3b9ddac5b798ebc4ec3428e56308159`, `docs/closure/239-S-232-F-post-merge-closure.md`); `review-thread=N/A` stands. | **CONSUMED & ARCHIVED**: Delivered in `233.006-T` (`U6`: `internal/verifyworkspace/verify.go` + `internal/verifyworkspace/contracts_test.go`). |
| `0C91B025` | `task` / `low` (`DEFERRED SCOPE EXPANSION`) | **CLEAN DUPLICATE SCAN** (`0` duplicates) | Reconciled in place via `backlogit stash edit`: recovered `PR=#92` (`a5f9732bce30515e3a4817789b52b62f2a3f29b7`, `f7db88fca3b9ddac5b798ebc4ec3428e56308159`, `docs/closure/239-S-232-F-post-merge-closure.md`); `review-thread=N/A` stands. | **CONSUMED & ARCHIVED**: Delivered in `233.007-T` (`U7`), `233.008-T` (`U8`), and `233.010-T` (`U10`). |

---

## 3. Technical Design Decisions for Feature `233-F` (`240-S`)

### D-S3.1: `PAR-01` Cross-Surface Golden Parity Detector (`internal/detectors/par/par01.go`, `233.001-T` & `233.003-T`)

* **Identity & Incremental Trigger Contract**:
  - `DetectorID = "PAR-01"`, `Domain = "cross_surface_parity"`, `Version = "1.0.0"`, `Category = "agent_surface"`, `TargetGlobs = []string{".gsd/**", ".gsd/harness-manifest.yaml", ".gsd/backlog-registry.yaml", ".mcp.json", "templates/**", ".github/**", "internal/ops/**", "internal/backlogsuf/**", "internal/cli/**", "internal/checkpoint/**"}`.
  - When `ctx.TargetFiles` is non-empty (`par01Triggered(ctx)`), `PAR-01` runs whenever any parity-bearing or operation-registration surface appears in `ctx.TargetFiles` (normalized to workspace-relative slash paths): `.mcp.json`, `.gsd/**` (including `.gsd/harness-manifest.yaml` and `.gsd/backlog-registry.yaml`), `templates/**`, `.github/**`, `internal/ops/**`, `internal/backlogsuf/**`, `internal/cli/**` (where `internal/cli/cli.go:1568–1580` registers review and git operations in `ops.DefaultRegistry()`), or `internal/checkpoint/**` (where `internal/checkpoint/scan.go` registers `checkpoint_scan` in `ops.DefaultRegistry()`). Including `internal/cli/**` and `internal/checkpoint/**` in `TargetGlobs` and `par01Triggered` ensures that a registration-only change in `internal/cli/cli.go` or `internal/checkpoint/scan.go` that alters `ops.DefaultRegistry().ProjectionAllowlist()` without touching `.mcp.json` or `internal/ops/` still triggers `PAR-01` during incremental `gsd gate pre-review --base <ref>` runs and catches omitted or unprojected MCP tools.
* **Three Golden Parity Checks**:
  1. **Template-to-Installed-Mirror Enumeration Agreement (`.gsd/harness-manifest.yaml`)**:
     - Parses `.gsd/harness-manifest.yaml` `artifacts[]`.
     - Verifies each entry's `path` resolves inside `ctx.WorkspaceRoot` via `ops.ResolveContainedPath` and exists as a regular file on disk.
     - For any entry whose `template` ends with `.tmpl` (resolved under `templates/` when `templates/` exists in `ctx.WorkspaceRoot`), verifies the source `.tmpl` file exists as a regular file inside `ctx.WorkspaceRoot`.
  2. **CLI vs. MCP Projected Operation Parity (`.mcp.json` vs. `ops.DefaultRegistry()`)**:
     - When `.mcp.json` exists and declares `mcpServers.gsd.tools`, compares the declared tool list against `ops.DefaultRegistry().ProjectionAllowlist()` (falling back to the canonical projected allowlist `[]string{"checkpoint_scan", "review_record-result", "review_recover-recording"}` when `ops.DefaultRegistry().ProjectionAllowlist()` is empty in unit tests that have not imported `internal/cli` op registrations).
     - Emits a `high`-severity finding if `.mcp.json` lists a wildcard (`*`), an unprojected tool, or omits a projected operation.
  3. **Backlog Registry Operation & Parameter Consistency (`.gsd/backlog-registry.yaml`)**:
     - Validates `.gsd/backlog-registry.yaml` via `backlogsuf.RegistryCLISurfaceErrors(registry, nil)`.
     - Verifies every operation under `operations:` declares at least one surface (`mcp_tool` or `cli_command`), and that every `{{placeholder}}` in `cli_command` is declared in the operation's `params` (as key or value) or top-level `field_mapping` (as key or value).
     - When `templates/backlog/registries/<tool_name>.registry.yaml` exists in `ctx.WorkspaceRoot`, verifies that `.gsd/backlog-registry.yaml` and the template registry declare the exact same set of operation keys and matching `mcp_tool` / `params` maps.
* **Staging Pre-Planning Inspection vs. Ship Execution Day-One Zero Blast Radius Acceptance Criterion**: At staging time, Stage performed a static pre-planning inspection of `.gsd/harness-manifest.yaml`, `.mcp.json`, and `.gsd/backlog-registry.yaml` (and `templates/backlog/registries/backlogit.registry.yaml`) on disk confirming the target surfaces are currently aligned; `internal/detectors/par/` does not yet exist in this staging snapshot because `U1` (`233.001-T`) and `U3` (`233.003-T`) are queued for Ship execution. As a **required Ship execution acceptance criterion** for `U1` (`233.001-T`) and `U3` (`233.003-T`), once `internal/detectors/par/` is implemented and registered by Ship, running `PAR-01` (`TestPAR01ZeroFindingsOnCurrentRepository` and `gsd gate pre-review`) against the clean repository workspace MUST produce `0` findings (Day-One Zero Blast Radius acceptance criterion).

### D-S4.1: `DOC-01` Evidence & Documentation Validator (`internal/detectors/doc/doc01.go`, `233.002-T` & `233.003-T`)

* **Identity, Configured Closure Directory Resolution & Incremental Scope**:
  - `DetectorID = "DOC-01"`, `Domain = "documentation_evidence"`, `Version = "1.0.0"`, `Category = "artifact_hygiene"`, `TargetGlobs = []string{"**/*-post-merge-closure.md", "docs/closure/*-post-merge-closure.md", ".gsd/config.yaml", ".gsd/workspace-profile.yaml"}`.
  - **Configured Closure Directory Resolution (`gates.ResolveClosureDir`)**: `DOC-01` resolves the workspace's configured closure directory via `gates.ResolveClosureDir(root)` (`internal/gates/closure_contract.go:1243–1290`), which reads `docs.root` and `docs.subdirectories.closure` from `.gsd/config.yaml` (e.g., `documentation/releases`), validates that both are clean relative slash paths contained within `root`, and falls back to `docs/closure` only when `.gsd/config.yaml` or those keys are absent. If `gates.ResolveClosureDir(root)` returns an error (such as malformed `.gsd/config.yaml`, path traversal, or symlink escape), `DOC-01` emits a `high`-severity `DOC-01/closure-dir-invalid` finding against `.gsd/config.yaml` and halts enumeration.
  - **Full-Scan & Incremental Scope (`close_evidence` Provenance Revalidation)**:
    * Let `<closure_dir>` be the workspace-relative slash path of the directory returned by `gates.ResolveClosureDir(root)` (e.g., `docs/closure` or `documentation/releases`).
    * In full-scan mode (`len(ctx.TargetFiles) == 0`), `DOC-01` inspects all `<closure_dir>/*-post-merge-closure.md` files.
    * In incremental mode (`len(ctx.TargetFiles) > 0`), `DOC-01` builds its candidate closure Markdown validation set as the union of:
      (a) every changed `<closure_dir>/*-post-merge-closure.md` file present in `ctx.TargetFiles`, AND
      (b) whenever `.gsd/config.yaml`, `.gsd/workspace-profile.yaml`, any non-Markdown file under `<closure_dir>/` (such as `<closure_dir>/evidence/*.json`), or any `.json` path appears in `ctx.TargetFiles` (including evidence-only changes, deleted evidence files, or mixed changes where closure `A` is modified in `ctx.TargetFiles` alongside closure `B`'s referenced `close_evidence` JSON), every closure Markdown file in `<closure_dir>/*-post-merge-closure.md` whose `close_evidence` resolves to a changed/deleted path in `ctx.TargetFiles` (or all `<closure_dir>/*-post-merge-closure.md` files when `.gsd/config.yaml` or `.gsd/workspace-profile.yaml` changed) is included in the validation set so closure `B` is revalidated and provenance drift (`DOC-01/evidence-identity-mismatch` or missing evidence) is never missed.
* **Four Deterministic Checks (`S4-DOC` + `S4-PROV`)**:
  1. **Closure Frontmatter & Filename Identity (`S4-DOC`)**:
     - Verifies valid YAML frontmatter containing non-empty `shipment_id`, `feature_id`, `closure_status`, `compaction_status`, `merge_commit_sha` (matching `^[0-9a-f]{40}$`), `close_path`, and `close_evidence`.
     - Verifies the filename prefix `<shipment_id>-<feature_id>-post-merge-closure.md` matches frontmatter `shipment_id` and `feature_id`.
  2. **Readiness Status, Compaction Status & Conditions Completeness Invariant (`S4-DOC`, aligned with `gates.ClosureArtifactComplete` in `internal/gates/closure_contract.go:1321–1380`)**:
     - Enforces (or directly delegates to) the exact `gates.ClosureArtifactComplete(frontmatter)` predicate (`internal/gates/closure_contract.go:1321–1380`), emitting a `high`-severity `DOC-01/closure-status-invalid` finding whenever any readiness, compaction, or condition completeness requirement is violated:
       * `compaction_status` (or legacy `compaction`) must be `"done"` or `"degraded"` (any other value, including `"pending"` or empty, emits a `high`-severity `DOC-01/closure-status-invalid` finding);
       * `closure_status` must be `"READY"` or `"READY_WITH_CONDITIONS"` (any other value, such as `"BLOCKED"` or empty, emits a `high`-severity `DOC-01/closure-status-invalid` finding);
       * when `closure_status == "READY"`, `conditions` (if present and non-nil) must be a list (`[]any`) where every entry is a mapping (`map[string]any`) with literal boolean `satisfied: true` (rejecting non-list `conditions`, non-map entries, missing/non-bool `satisfied`, or `satisfied: false` with `DOC-01/closure-status-invalid`);
       * when `closure_status == "READY_WITH_CONDITIONS"`, `conditions` must be a non-empty list (`[]any`) of mappings (`map[string]any`) where **every** entry has: (i) a non-empty `condition` (or legacy `description` / `id` / `summary`) text field (`closureConditionText(cm, true) != ""`), (ii) a literal boolean `satisfied: true` (`cm["satisfied"].(bool) == true`), (iii) a non-empty trimmed `evidence` string (`strings.TrimSpace(ev) != ""`), and (iv) if `due_utc` is present and non-empty, a valid quoted RFC3339 UTC (`Z`) timestamp (`closureDueUTC(cm["due_utc"])` matching `^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?Z$` and parsing as a real instant via `time.RFC3339Nano`) — so `conditions: [{}]`, an unsatisfied condition (`satisfied: false`), a non-boolean `satisfied` (e.g., `"true"`), a satisfied condition missing `evidence`, or a malformed/unquoted/non-UTC `due_utc` is rejected with a `high`-severity `DOC-01/closure-status-invalid` finding, matching `gates.ClosureArtifactComplete`.
  3. **Markdown Table Column Count & Heading Consistency (`S4-DOC`)**:
     - Outside fenced code blocks (`` ``` `` or `~~~`), verifies the document body has at least one non-empty markdown heading and that every markdown table has uniform column counts across its header, separator, and data rows.
  4. **Repo-Relative Evidence Path, Backlog Citations & Provenance Agreement (`S4-DOC` + `S4-PROV`)**:
     - Verifies `close_evidence` resolves inside `ctx.WorkspaceRoot` via `ops.ResolveContainedPath` to an existing regular JSON file, parses that JSON file, and verifies its `shipment_id` field (when present) matches frontmatter `shipment_id` (emitting `DOC-01/evidence-identity-mismatch` on disagreement).
     - When a backlog directory (`.backlogit` or `.backlog`) exists in `ctx.WorkspaceRoot`, verifies `shipment_id` and `feature_id` resolve in `queue/` or `archive/`.
* **Staging Pre-Planning Survey vs. Ship Execution Day-One Zero Blast Radius Acceptance Criterion**: At staging time, Stage performed a static pre-planning survey of the `37` existing `docs/closure/*-post-merge-closure.md` files on disk (used to scope `DOC-01`'s frontmatter and schema rules, observing `36` complete closure artifacts with `compaction_status: "done"` and `READY` / `satisfied: true` `READY_WITH_CONDITIONS` alongside `1` historical open-condition closure `170-S-162-F-post-merge-closure.md` carrying `satisfied: false` on condition `RA-2`); `internal/detectors/doc/` does not yet exist in this staging snapshot because `U2` (`233.002-T`) and `U3` (`233.003-T`) are queued for Ship execution. As a **required Ship execution acceptance criterion** for `U2` (`233.002-T`) and `U3` (`233.003-T`), once `internal/detectors/doc/` is implemented and registered by Ship, running `DOC-01` (`TestDOC01ZeroFindingsOnCurrentRepository` and `gsd gate pre-review`) over the repository's complete `docs/closure/*-post-merge-closure.md` corpus MUST produce `0` findings across all complete closures (while verifying that an open `satisfied: false` closure such as `170-S-162-F-post-merge-closure.md` is flagged with `DOC-01/closure-status-invalid` until attested, and produces `0` findings once attested in a test fixture; Day-One Zero Blast Radius acceptance criterion).

### D-ROUTE.1: Escalation `--unavailable` Token Plumbing (`63061C4F`, `233.003-T`)

* Export `EscalationChainMaxLevels = 3`, `KeyUnavailableRoutes = "unavailable_routes"`, and `KeyUnavailableFamilies = "unavailable_families"` in `internal/modelrouting/resolver.go`.
* Add `MergeRuntimeUnavailable(modelRouting map[string]any, tokens []string)` in `internal/modelrouting/resolver.go`, reusing `unavailableList`:
  - If a trimmed non-empty token matches a declared catalog route name in `model_routing.routes`, merge it into `model_routing[KeyUnavailableRoutes]` only.
  - If a token matches a configured `model_family` (in any tier, role, catalog route, or escalation block) and is not a declared catalog route name, merge it into `model_routing[KeyUnavailableFamilies]` only.
  - Only when a token is ambiguous (matches both or neither, e.g., when a chain level references an undeclared catalog route or an unconfigured family) is it merged into both lists so fail-closed skip semantics are preserved.
* Replace the duplicate dual-write in `buildRoutingDocument` (`internal/cli/cli.go`) with `modelrouting.MergeRuntimeUnavailable(mr, unavailable)`.

### D-OPS.1 (`D-26A48A8C`): Windows Transient `ERROR_ACCESS_DENIED` Retry in `ops.AtomicWriteFile` (`26A48A8C`, `233.004-T`)

* In `internal/ops/atomicwrite.go`, introduce a package-level replaceable seam `var renameFile = os.Rename` (alias `atomicRenameFunc`) and helper `renameWithWindowsRetry(src, dst string, beforeRename func() error) error` (alias `renameWithRetry`) called by `atomicWriteFuncChecked` (and thus `atomicWriteNormalizedChecked`, `AtomicWriteFile`, `AtomicWriteFunc`, and `casAttempt` in `internal/ops/caswrite.go:366-393`).
* Inside the retry loop (`attempt = 0..5`, up to 6 total attempts with bounded exponential backoff `5ms, 10ms, 20ms, 40ms, 80ms`, total `155ms`), invoke `beforeRename()` immediately before **every** `renameFile(tmpName, path)` attempt — including initial attempt `0` and after each backoff sleep before retry attempts `1..5`:
  - If `beforeRename()` returns a non-nil error on any attempt (such as `ErrCASConflict` from destination content/digest modification or lost lock ownership in `internal/ops/caswrite.go:366-393`), abort immediately without calling `renameFile(tmpName, path)` again, return `fmt.Errorf("atomic write: pre-rename check: %w", err)`, and let `atomicWriteFuncChecked`'s deferred cleanup remove `tmpName` while leaving the destination `path` untouched.
* When `renameFile(tmpName, path)` returns an error:
  - Check whether the error is a transient destination lock/access error (`errors.Is(err, fs.ErrPermission)` or Windows `ERROR_ACCESS_DENIED = 5` / `ERROR_SHARING_VIOLATION = 32` / `ERROR_LOCK_VIOLATION = 33`) AND `path` already exists on disk as a writable regular file (`os.Lstat(path)` is regular and `info.Mode().Perm()&0o200 != 0`).
  - If so and retries remain (`attempt < 5`), sleep for the backoff duration and then re-run `beforeRename()` at the start of the next iteration before attempting `renameFile(tmpName, path)`.
  - If `path` does not exist, is read-only (`info.Mode().Perm()&0o200 == 0`), or fails with any non-transient error, return `fmt.Errorf("atomic write: rename: %w", err)` immediately on the first attempt without sleeping.
* In `internal/ops/atomicwrite_test.go`, include a regression test verifying that if destination contents change or lock ownership is lost (`beforeRename` fails after a transient `fs.ErrPermission` / `ERROR_ACCESS_DENIED` on attempt `0`), `atomicWriteFuncChecked` / `atomicWriteNormalizedChecked` aborts immediately before the next retry attempt without calling `renameFile` again, removes `tmpName`, and leaves the modified destination untouched.

### D-ART02.1 (`D-7ABFE764`): `ART-02` Authoritative `backlogroot.Resolve`, Symlink Containment & Hermetic Test (`7ABFE764`, `233.005-T`)

* In `internal/detectors/art/art02.go`:
  - Replace hardcoded `art02BacklogRoots = []string{".backlogit", ".backlog"}` with authoritative backlog root resolution via `backlogroot.Resolve(root, nil)` (`internal/backlogroot/backlogroot.go`), and **never** fall back to scanning `backlogroot.CandidateNames` when `backlogroot.Resolve(root, nil)` returns an error.
  - When `resolvedRoot, err := backlogroot.Resolve(root, nil)` returns an error:
    * Allow non-applicability (`0` findings, stop enumeration) **only** when the backlog is genuinely absent with no override (`_, hasOverride := os.LookupEnv(backlogroot.OverrideEnv); !hasOverride` and `var unavail *backlogroot.UnavailableError; errors.As(err, &unavail) && !unavail.Ambiguous && unavail.Reason == "backlog directory is unavailable"`).
    * For **any other error** from `backlogroot.Resolve(root, nil)` — including dual-root ambiguity (`unavail.Ambiguous == true` when both `.backlog` and `.backlogit` exist with no override), an invalid or unavailable `BACKLOGIT_WORKSPACE_DIR` override (`hasOverride == true`), or a symlink/reparse-point backlog root (`unavail.Reason == "backlog directory is a symlink or reparse point"` via `backlogroot.IsSymlinkOrReparsePoint`) — emit a `high`-severity `DetectorFinding` (`ART-02/backlog-root-error`: `fmt.Sprintf("Backlog root resolution failed (ART-02/backlog-root-error): %v", err)`) and stop enumeration immediately without scanning candidate directories.
  - When `backlogroot.Resolve(root, nil)` succeeds, enumerate `queue/` and `archive/` exclusively under that single resolved root (`filepath.Base(resolvedRoot)`).
  - Update `art02RefExists(root, ref string) bool` to call `ops.ResolveContainedPath(root, clean)` and verify `info, err := os.Stat(resolved); err == nil && info.Mode().IsRegular()`, rejecting any symlink or junction reference that escapes `root`.
* In `internal/detectors/art/art02_test.go`:
  - Make `TestART02ZeroFindingsOnCurrentRepositoryQueue` hermetic by building an isolated temp workspace (`t.TempDir()`) populated with a deterministic snapshot of valid queued/archived items and referenced files.
  - Add regression tests in `TestART02RejectsSymlinkEscapingReferenceAndRespectsBacklogRootOverride` covering: (1) symlink reference pointing outside `WorkspaceRoot` rejected by `art02RefExists`, (2) dual-root ambiguity (`.backlog` + `.backlogit` both present with no override) emitting a `high`-severity `ART-02/backlog-root-error` finding and stopping enumeration, (3) invalid or unavailable `BACKLOGIT_WORKSPACE_DIR` override (or symlinked backlog root) emitting a `high`-severity `ART-02/backlog-root-error` finding and stopping enumeration without falling back to another directory, (4) valid `BACKLOGIT_WORKSPACE_DIR=.backlog` override selecting `.backlog` when both directories exist, and (5) genuinely absent backlog with no override returning `0` findings.

### D-VERIFY.1: Wire `CheckEscalationChainDirectiveParity` into `VerifyWorkspaceMap` (`E968DB6B`, `233.006-T`)

* In `internal/verifyworkspace/verify.go`:
  - Scope `CheckEscalationChainDirectiveParity`'s `escalationChainStaleTokens` scan to the escalation directive window (`extractEscalationDirectiveWindow(text)`) so historical notes outside the escalation section cannot cause false positives.
  - Wire `CheckEscalationChainDirectiveParity(wsAbs)` into `VerifyWorkspaceMap` under `targetedChecks["escalation_chain_directive_parity"]` whenever the workspace is a self-install (`manifest["install_mode"] == "self-install"` or all 4 escalation template+mirror pairs exist under `wsAbs`).

### D-ADOPT.1 & D-PRUNE.1: `1.4.0` Adoption Guidance (`0C91B025`, `233.007-T`) & Mid-Session `agent-engram` Restore Degradation (`70C6BECC`, `233.008-T`..`233.010-T`)

* **`233.007-T` (`U7`)**: Add `### Migrating from 1.3.0 to 1.4.0` in `docs/tuning-guide.md` and update `.github/skills/install-harness/SKILL.md` (Step 3.4) and `.github/skills/tune-harness/SKILL.md` (Step 1.5e) to document preserving `<role>.escalation.chain` and `model_routing.unavailable_*` in `1.4.0` configs and proposing the `1.3.0` -> `1.4.0` bump when adopting ordered escalation chains.
* **`233.008-T` (`U8`), `233.009-T` (`U9`), `233.010-T` (`U10`)**: Update `templates/instructions/backlogit.instructions.md.tmpl` + `.github/instructions/backlogit.instructions.md` (`U8`), `templates/agents/_stage.agent.md.tmpl` + `.github/agents/_stage.agent.md` (`U9`), and `templates/agents/_ship.agent.md.tmpl` + `.github/agents/_ship.agent.md` (`U10`, including restoring the `**Fallback path — direct invocation without a Stage-prepared shipment**:` block in `.github/agents/_ship.agent.md` to match its template and anchor pointer) plus `.gsd/harness-manifest.yaml` LF-normalized SHA-256 checksums so that mid-session `agent-engram` unreachability at checkpoint restore degrades gracefully (`ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only` / `TOOL_DEGRADED: agent-engram`) over `backlogit` `state_dump` and `docs/memory/`, reserving fail-closed operator handoff strictly for when `backlogit` itself or the checkpoint `state_dump` is unreachable or malformed.
