---
title: "Wave 4 Implementation Plan: STE Prompt Diet, --lean Role Tool Lists, SkillC Evidence Gate, testdrive Pack Slot, Modular Pre-PR Linux CI Parity (154E1312 / CC5A1C6C) & PR-Escape Learning Loop (9B349077)"
description: "Hardened Wave 4 implementation plan (revision 4, concluding wave of 947C9FD0 / stage-ship-workflow-and-reference-integration) delivering cold instruction applyTo scoping, CAPABILITY_HEALTH 0ms skip, explicit enumerated --lean agent tool allowlists, >=35% STE static prompt compression, pre-persist SkillC evidence gate with entry+variable-scoped manifest digests, optional 1.6.0/1.2.0 testdrive capability pack, Windows atomic destination-asset replace hardening across activate/install/update (82469288), cross-platform Windows Git Bash Darwin alias acceptance in internal/startupscript (F470BE58), backend-neutral polyglot gsd workflow pre-pr --linux-ci + Go/golangci-lint export-data v5 adapter, authorship-verified zero-LLM gsd review harvest-pr + <=150t escape pre-injection + RC-01 pre-review detector, complete 657E396F route sync, and E547CB70 reference catalog."
doc_type: "plan"
source: "docs/plans/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-plan.md"
date: "2026-11-26"
plan_id: "wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop"
revision: 4
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
master_plan_path: "docs/plans/2026-11-24-stage-ship-workflow-and-reference-integration-plan.md"
deliberation_path: "docs/decisions/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-deliberation.md"
spec_path: "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
review_manifest: docs/reviews/2026-11-27-wave4-u40e-windows-darwin-alias-addendum-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -> docs/reviews/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -> docs/reviews/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-plan-review.md"
  - "review attempt 1: PASS (plan revision 3) -\u003e docs/reviews/2026-11-27-wave4-u40d-windows-atomic-replace-addendum-plan-review.md"
  - "review attempt 1: PASS (plan revision 4) -\u003e docs/reviews/2026-11-27-wave4-u40e-windows-darwin-alias-addendum-plan-review.md"
stash_entries:
  - "947C9FD0"
  - "E547CB70"
  - "154E1312"
  - "9B349077"
  - "CC5A1C6C"
  - "657E396F"
  - "82469288"
  - "F470BE58"
compound_refs:
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md"
  - "docs/compound/2026-05-05-agent-tool-list-completeness.md"
  - "docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md"
  - "docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-08-21-ast-based-structural-regression-guards-beat-line-regex.md"
  - "docs/compound/2026-10-10-read-full-stash-text-for-holds-before-eligibility-or-claim.md"
---

# Wave 4 Implementation Plan: `STE-Pro-Max` Prompt Diet, `--lean` Role Tool Lists, `SkillC` Evidence Gate, `testdrive` Pack Slot, Modular Pre-PR Linux CI Parity (`154E1312` / `CC5A1C6C`) & PR-Escape Learning Loop (`9B349077`)

## Problem Frame

Waves 1–3 (`247-S` PR `#119`, `248-S` PR `#120`/`#121`, and `249-S` PR `#122` merged at `df3b6ce`) delivered DAG-scoped `gsd test-graph`, two-speed `rubber-duck` + cycle-end `Adversarial Review` cadence, Schema `1.5.0` (`workflow.pr_mode: "combined"`), semantic-only branch slugs (`V13`), native Go `TOON` (`SPEC v4.4`), `outputshape`, `gsd session` exclusive leases + `<= 320t` briefs + `ops.PhaseCapabilityCache`, coarse `gsd workflow` composites, single-branch Draft-PR -> In-Branch Closure (`74AF1E14`), and `gsd tokenomics`.

**Wave 4** concludes the 4-wave refactor (`947C9FD0`) across five interlocking surfaces grounded in `docs/decisions/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-deliberation.md` and the `11` institutional learnings in `compound_refs`:

1. **Cold Reference Instruction Bloat, Capability Re-Probing & Stale Route Claims (`U4.1`, `657E396F`)**: `backlogit-sql-schema` (`2,523t`) and `backlogit-yaml-header-tooling` (`1,606t`) load on every non-backlog turn via `applyTo: '**'` (`4,129t` cold overhead); `agent-engram`, `kbdb`, and `capability-pack-enforcement` instructions lack a `0ms` skip using the 1-line `CAPABILITY_HEALTH:` header / `.gsd/runtime/capability-health-cache.json` on `DEGRADED`; and agent/instruction templates and mirrors plus `.gsd/harness-manifest.yaml` `variables_used.ANCHOR_REVIEW_FAMILY` carry stale routes (`gemini-4-argon`, `gpt-6.1-sol`, `gemini-4-hydrogen`, `claude-sonnet-5.5`/`anthropic` on Tier-2 subagents and `auto-mergeinstall`/`auto-tune`, `high` vs `medium` on `_stage`/`_orchestrator`, and `xhigh` vs `high` on `adversarial-review` + `11` Tier-1 subagents — `657E396F`).
2. **Agent Frontmatter Wildcard Bloat & Uncompressed Static Prose (`U4.2`, `AC10`)**: `.github/agents/**/*.md` (`20` files: `3` pipeline + `2` global installer/tuner + `15` `subagents/*.agent.md`) totals `90,684` tokens (`84,435t` across the `18` `U4.2` pipeline/subagent mirrors), while pipeline and reviewer agents declare broad `vscode`/`execute`/`edit` wildcards instead of explicit enumerated `--lean` sub-tool allowlists.
3. **Pre-Completion `SkillC` Gate, Entry+Variable-Scoped Manifest Digests, Optional `testdrive` Pack & `E547CB70` Catalog (`U4.3`)**: Task/shipment completion needs pre-persist `SkillC` verification (`internal/gates/skillc_evidence.go`) + entry+`variables_used`-scoped `.gsd/harness-manifest.yaml` digest projection (plus full-manifest verification at `workflow pre-pr`) so sequential manifest tasks never invalidate earlier receipts; additive `1.6.0`/`1.2.0` registration of `.bin/testdrive(.exe)` across schemas, `schemacontracts`, `deploy` (`1.6.0` config scaffolding when `testdrive` is selected), `verifyworkspace`, and `install-harness`; and truthful `docs/reference-library.md` + `docs/capability-packs.md` catalog updates (`E547CB70`).
4. **Windows-to-Linux Initial Draft-PR CI Failures (`154E1312` + `CC5A1C6C`)**: `gsd workflow pre-pr` needs a backend-neutral (`GuestRunner`), polyglot target-aware (`[]AdapterTarget`) substrate (`internal/preprci`) exporting `archive/tar`-verified `git archive` snapshots into `0700` WSL2 ext4, hardened `--cap-drop=ALL` Docker, or contained native-Linux `.gsd/runtime/tmp/` workspaces, running generic CI-parity gates (repo-wide + PR-diff pure-Go Markdown checks, candidate-built `gsd` ambient `pipeline-topology` inside a temporary `HEAD`-pinned Git clone with `GSD_SESSION_ID` stripped, LF/BOM checks) and the first concrete `golang` adapter (`GOOS=linux` cross-build/vet + per-package `go test -c`, `HEAD:<file>` `gofmt`, `+auto`-free `GOTOOLCHAIN=go<linterBuiltVersion>` resolving `CC5A1C6C`, and clean-HEAD `-race` + `golangci-lint`).
5. **Unclosed PR-Escape Learning Loop (`9B349077`)**: Hosted Copilot `RC-1..RC-12` escapes require an authorship-verified (`IsCopilotAuthor` + `TrustedDispositionPermissions`), zero-raw-prose zero-LLM harvester (`gsd review harvest-pr <pr>`), `<= 150`-token selection-time template-rendered `escape-prompt` pre-injection into `rubber-duck` and caller-invoked `Adversarial Review` (`.github/copilot-review-instructions.md` + `copilot-code-review.instructions.md`), and `<5s` read-only `RC-01` detector graduation (`graduate` preview-by-default vs `--apply`) in `gsd gate pre-review`.

### Explicit Scope Boundary, Foreign-File Protection & Stash Provenance

* **In Scope**: `19` width-isolated tasks (`243.001-T`..`243.019-T`, 100% pairwise file-budget disjoint across Go/Schema/Test tasks) across `9` waves — every Go code/test task strictly `<= 3` files (`ART-02`), zero Go/Schema files mixed into mechanical template+mirror+manifest batches (`<= 23` files each), and additive schema mirrors (`1.6.0` / `1.2.0`) preserving `1.3.0`/`1.4.0`/`1.5.0`/`1.1.0` snapshots byte-identical.
* **Out of Scope & Foreign Dirty Path Exclusion (`P-011`)**:
  * **NEVER** touch, stage, commit, or list Part B foreign dirty submodule paths `references/mattpocock-eng-skills`, `references/waza`, or any `references/*` path in any task's `## File Budget`.
  * **NEVER** touch `.gitmodules`, `.gsd/config.yaml`, `.gsd/workspace-profile.yaml`, or `.mcp.json`, and **NEVER** register `MCP: true` operations on `ops.DefaultRegistry()` (`gsd op allowlist == .mcp.json` preserved).
  * **Hold Respected**: Earlier stash `F4078D0A` (`HOLD`) is strictly excluded from Wave 4 harvest/claim and remains active in `.backlogit/stash.jsonl`.
* **Manifest-Bound Stash Retirement (`Step 5.6` / `74AF1E14` Combined Closure)**: Bind all `8` consumed Wave 4 stash entries `1:1` via `custom_fields.source_stash_id` (`947C9FD0` -> `243-F`, `154E1312` -> `243.002-T`, `9B349077` -> `243.003-T`, `E547CB70` -> `243.004-T`, `CC5A1C6C` -> `243.007-T`, `657E396F` -> `243.015-T`, `82469288` -> `243.018-T`, `F470BE58` -> `243.019-T`), retaining them active in `.backlogit/stash.jsonl` during Stage so `gsd shipment close-bundle` retires all `8` atomically at Wave 4 closure.

---

## Requirements Trace

| Requirement / Check | Authoritative Source | Wave 4 Units | Failure-First Verification (`saw_red` -> `green_after_red`) |
|---|---|---|---|
| `U4.1` & `AC10` (Scoped cold `applyTo: '.backlogit/**,.backlog/**'`, `CAPABILITY_HEALTH:` `0ms` skip on `DEGRADED`, prefix-cache stability) | Master Plan `U4.1`; Spec `§1.4 AC10`, `§3.4.1`; `947C9FD0` `R6.1` | `U4.1`, `U4.1c`, `U4.6` | `saw_red`: `TestColdInstructionApplyToAndCapabilityHealthZeroMsSkip` fails because `backlogit-sql-schema` and `backlogit-yaml-header-tooling` declare `applyTo: '**'` and pack overlays lack `0ms` `CAPABILITY_HEALTH:` / `capability-health-cache.json` `DEGRADED` skip. `green_after_red`: `go test -count=1 ./internal/verifyworkspace/... -run "TestStaticPromptTokenBudgetAndPrefixStability|TestColdInstructionApplyTo"` passes with `0` blockers. |
| `U4.2`, `AC10` & `657E396F` (Explicit enumerated `--lean` `tools:` allowlists, `>= 35%` STE agent prose diet `84,435t -> <= 54,882t`, complete `657E396F` route sync, `100%` predicate survival) | Master Plan `U4.2`; Spec `§1.4 AC10`, `§3.4.2`, `D10`; Stash `657E396F` | `U4.0c`, `U4.1`, `U4.2a`, `U4.2b`, `U4.6` | `saw_red`: `TestStaticPromptTokenBudgetAndPrefixStability` and `TestLeanAgentToolFrontmatterProfiles` fail on `84,435t` agent token total, `vscode`/`execute`/`edit` wildcards on `_Orchestrator`/subagents, and stale `gemini-4-argon`/`gpt-6.1-sol`/`gemini-4-hydrogen`/`claude-sonnet-5.5`/`xhigh` tokens. `green_after_red`: `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/... ./internal/checkpoint/...` passes with `<= 54,882t` across the `18` `U4.2` mirrors (`>= 35%` reduction) and `0` parity/checksum failures. |
| `U4.3` & `E547CB70` (Pre-persist `SkillC` gate + entry+variable-scoped manifest digests, additive `1.6.0`/`1.2.0` `testdrive` pack + `deploy`/`install-harness`/`runtime-verification` parity, `docs/reference-library.md` catalog) | Master Plan `U4.3`; Spec `D10`; Stash `E547CB70` | `U4.0a`, `U4.3c`, `U4.0b`, `U4.1b`, `U4.3a`, `U4.0c`, `U4.4c`, `U4.5c`, `U4.1`, `U4.1c`, `U4.6` | `saw_red`: `skillc_evidence_test.go`, `schemacontracts_test.go`, and `deploy_test.go` fail on missing `EvaluateSkillCEvidence`, sequential manifest receipt invalidation, and `1.6.0` `testdrive` scaffolding. `green_after_red`: `go test -count=1 ./internal/gates/... ./internal/schemacontracts/... ./internal/testgraph/... ./internal/deploy/... ./internal/cli/... ./internal/verifyworkspace/... -run "TestSkillCEvidence|TestSequentialManifestTasksPreserveReceiptsAtPrePR|TestHarnessConfig1_6_0|TestTestdrive|TestRunInstall"` passes while `1.3.0`/`1.4.0`/`1.5.0`/`1.1.0` schema SHA-256 hashes stay byte-identical. |
| `154E1312` & `CC5A1C6C` (Backend-neutral polyglot `gsd workflow pre-pr --linux-ci` substrate, `archive/tar`-verified WSL2 ext4 / hardened Docker snapshot, candidate-built `gsd` ambient topology, `golang` cross-OS + `HEAD:<file>` `gofmt` + `+auto`-free `GOTOOLCHAIN` export-data v5 fix) | Stash `154E1312`; Stash `CC5A1C6C`; `.golangci.yml`; `.github/workflows/ci.yml` | `U4.0a`, `U4.4a`, `U4.0b`, `U4.4b`, `U4.4c`, `U4.2a`, `U4.6` | `saw_red`: `internal/preprci` tests and `gsd workflow pre-pr --linux-ci` fail (`unknown workflow argument: --linux-ci` and unpinned `GOTOOLCHAIN`). `green_after_red`: `go test -count=1 ./internal/preprci/... ./internal/cli/... -run "TestPrePRCI|TestGolangAdapter|TestWorkflowPrePRLinuxCI"` passes across `AdapterTarget` discovery, option-safe regexes, symlink-tar refusal, `HEAD`-pinned ambient topology, `HEAD:<file>` `gofmt`, `+auto`-free `GOTOOLCHAIN` export-data v5 compatibility, and WSL2/Docker classification. |
| `9B349077` (Authorship-verified zero-LLM `gsd review harvest-pr <pr>`, `<= 150t` selection-time template-rendered `escape-prompt`, read-only `<5s` `RC-01` detector graduation) | Stash `9B349077`; `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md`; `docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md` | `U4.5a`, `U4.5b`, `U4.5c`, `U4.1`, `U4.2a`, `U4.6` | `saw_red`: `gsd review` does not exist and `runGatePreReview` lacks `RC-01`. `green_after_red`: `go test -count=1 ./internal/reviewescape/... ./internal/detectors/rc/... ./internal/cli/... -run "TestHarvestPR|TestSelectEscapePrompt|TestRC01|TestReviewCLI"` proves authorship-verified idempotent observation dedup, `outputshape.EstimateTokens(prompt) <= 150` rendered from closed templates, preview-vs-`--apply` graduation, and `<5s` `RC-01` detection in `gsd gate pre-review`. |
| `82469288` (Windows NTFS atomic destination-asset replace & vacate-before-unlink hardening across `activate`, `install`, and `update` without `Access is denied`) | Stash `82469288` (`246-S` / `239-F` PR `#114`); Deliberation Addendum (`P-021 C6`) | `U4.0d`, `U4.1b` | `saw_red`: `atomicwrite_test.go` fails when replacing a regular destination held open with `FILE_SHARE_DELETE`, when `dst` is absent and `src` returns transient `syscall.Errno(5|32|33)`, or when `RemoveFileVacatePath` / `RenameFileReplaceAtomic` are absent, and Windows `go test -count=1 ./internal/deploy/...` intermittently hits `Access is denied`. `green_after_red`: `go test -count=1 ./internal/ops/... ./internal/deploy/...` passes reliably on Windows (including `TestRuntimeActivationLockCommitPointAndCrashRecovery`, `TestRunInstallFromZipBundle`, and `TestRunUpdateLiveRunningExecutableAndContention`) and Linux/Darwin. |
| `F470BE58` (Cross-platform Windows Git Bash Darwin alias acceptance in `internal/startupscript` `darwin_alias_semantics`) | Stash `F470BE58` (`249-S` / `242-F` PR `#122`); Deliberation Addendum 2 (`P-021 C6`) | `U4.0e` | `saw_red`: `go test -count=1 ./internal/startupscript -run TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment/darwin_alias_semantics` fails on Windows Git Bash (`trusted Darwin alias /var/folders/xx/project rejected`) because `base` (`C:\...`) mismatches MSYS2 `pwd -P` (`/c/...`) and NTFS relative symlinks emit `\`/`pwd -W` targets. `green_after_red`: `go test -count=1 ./internal/startupscript/...` and full `go test ./...` pass on Windows, Linux, and macOS while still rejecting `Linux` mode, untrusted `/var -> elsewhere`, and nested `/private/var/untrusted_link/project` symlinks. |

---

## Implementation Units (`19` Tasks Across `9` Waves)

### Wave 1: Parallel Foundation — Additive Schemas, `preprci` Core, `reviewescape` Core & `E547CB70` Docs (`4` Disjoint Tasks)

#### Unit `U4.0a` (`243.001-T`): Publish Additive `harness-config` `1.6.0`, `harness-manifest` `1.2.0`, `workspace-profile` `1.2.0` & `capability-pack-registry` Schemas

* **Execution Posture**: `characterization-first` (`batch-homogeneity:mechanical`, `size: S`, `complexity: low`, `harness-surface:none`).
* **Files Affected (`7` JSON Schema files — zero Go or template files; `1.3.0`, `1.4.0`, `1.5.0`, and `1.1.0` mirrors untouched)**:
  * `schemas/capability-pack-registry.schema.json`
  * `schemas/harness-config/1.6.0.schema.json`
  * `schemas/harness-config.schema.json`
  * `schemas/harness-manifest/1.2.0.schema.json`
  * `schemas/harness-manifest.schema.json`
  * `schemas/workspace-profile/1.2.0.schema.json`
  * `schemas/workspace-profile.schema.json`
* **Changes**:
  * Add `"testdrive"` to `definitions.pack.properties.id.enum` in `schemas/capability-pack-registry.schema.json`.
  * Publish `schemas/harness-config/1.6.0.schema.json` (`schema_version` `const: "1.6.0"`) and update root `schemas/harness-config.schema.json` (`schema_version` enum extended with `"1.6.0"`; `escalationChainFeatures` allowed at `["1.4.0", "1.5.0", "1.6.0"]`; `workflowRefactorFeatures` allowed at `["1.5.0", "1.6.0"]`; new `wave4Features` conditional requiring `"1.6.0"` when `capability_packs` contains `"testdrive"`, top-level `testdrive` [`additionalProperties: false`, `binary_path` only with relative-path pattern rejecting leading `-`, `:`, or `\\` UNC prefixes] is present, or `workflow.pre_pr` [`additionalProperties: false`: `linux_ci`, `require_linux_runtime`, `adapters`, `wsl_distro` matching `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`, `docker_image` matching `^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,199}$`] is present).
  * Publish `schemas/harness-manifest/1.2.0.schema.json` + root `schemas/harness-manifest.schema.json` and `schemas/workspace-profile/1.2.0.schema.json` + root `schemas/workspace-profile.schema.json` gating `"testdrive"` pack/profile blocks cleanly on `1.2.0` while preserving `1.0.0` and `1.1.0` validity.
* **Verification**: `go test -count=1 ./internal/jsonschema/... ./internal/schemacontracts/...`.

---

#### Unit `U4.4a` (`243.002-T`, `source_stash_id: 154E1312`): Implement Backend-Neutral Polyglot Pre-PR CI Substrate, Hardened `git archive` Snapshot & Generic CI Gates (`internal/preprci`)

* **Execution Posture**: `test-first` (`size: M`, `complexity: medium`, `harness-surface:harness-architect`).
* **Files Affected (`3` files)**:
  * `internal/preprci/substrate.go`
  * `internal/preprci/generic_gates.go`
  * `internal/preprci/substrate_test.go`
* **Changes**:
  * Define backend-neutral `GuestRunner` (`Exec(ctx context.Context, spec GuestExecSpec) (ops.ExecResult, error)`), `AdapterTarget` (`AdapterID string`, `ModuleRootRel string`), and `Adapter` interface (`ID() string`, `Detect(profile WorkspaceProfileSummary, cfg PrePRConfig, workspaceRoot string) []AdapterTarget`, `RunHostChecks(ctx context.Context, target AdapterTarget, req CheckRequest) (AdapterReport, error)`, `RunIsolatedLinuxChecks(ctx context.Context, guest GuestRunner, target AdapterTarget, req CheckRequest) (AdapterReport, error)`), discovering root and nested module manifests (`go.mod`, `Cargo.toml`, `package.json`, `pyproject.toml` excluding `references/`, `vendor/`, `node_modules/`, `.git/`, `.gsd/`, `.backlogit/`) and reporting non-Go targets without a registered adapter explicitly as `ADAPTER_NOT_REGISTERED_INFO` (never silently claiming tested parity).
  * **Hardened Option-Safe & Contained Snapshot Lifecycle (`P0-1` + `Principle IV`)**:
    1. Validate `wsl_distro` against `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` and `docker_image` against `^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,199}$` (rejecting `gates.IsOptionLike` / leading `-`).
    2. Pin `.gsd/runtime/tmp` via `os.OpenRoot`, write `git archive --format=tar --output <contained_tar> HEAD` via `ops.ExecFixedArgv` (`defer` cleanup), and **pre-scan the tarball in Go `archive/tar`** rejecting any symlink (`TypeSymlink`), hardlink (`TypeLink`), FIFO/device/char/block entry, absolute path, or `..` segment prior to extraction.
    3. When `runtime.GOOS == "linux"`, extract directly into a `0700` workspace-contained directory `.gsd/runtime/tmp/gsd-ci-check-<head12>-<rand16>` (`ExecSpec.WorkspaceRoot: snapshotDir`, `GIT_CEILING_DIRECTORIES` = `snapshotDir`) without touching host `/tmp`; on Windows/macOS, extract via `wsl.exe` (`Allowlist: []string{"wsl", "wsl.exe"}`, atomic `mkdir -m 0700 /tmp/gsd-ci-check-<head12>-<rand16>`, `wslpath` / `tar --force-local --no-same-owner --no-same-permissions -xf`, `stat -f -c %T` verifying native Linux `ext2/ext3`/`xfs`/`btrfs`/`tmpfs` and rejecting `9p`/`drvfs` `/mnt/c/...`, `defer` cleanup restricted to `^/tmp/gsd-ci-check-[0-9a-f]{12}-[0-9a-f]{16}$`) or hardened Docker (`docker create --cap-drop=ALL --security-opt=no-new-privileges --pids-limit=512 -- <image>` + `docker cp` + `defer docker rm -f <id>`).
    4. Construct a minimal allowlisted child environment for all host and guest runs (stripping `*_TOKEN`, `*_KEY`, `*_SECRET`, `*_PASSWORD`, `AWS_*`, `AZURE_*`, `GITHUB_*`, `GH_*`, `WSLENV`, `GSD_SESSION_ID`, `GSD_SESSION_ATTEMPT`, and rerouting `TEMP`, `TMP`, `TMPDIR`, `GOTMPDIR`, `GOLANGCI_LINT_CACHE` into contained `.gsd/runtime/tmp/` on host and inside `snapshotDir` in guest).
  * Classify Linux runtime execution deterministically (`ISOLATED_LINUX_EXECUTED_PASS`, `ISOLATED_LINUX_EXECUTED_FAIL`, `ISOLATED_LINUX_UNAVAILABLE` — failing closed on `UNAVAILABLE` when `RequireLinuxRuntime == true`).
  * Implement generic CI-parity gates in `generic_gates.go`: (1) in-process pure-Go `frontmatter` + `.markdownlint.json` (`MD001`/`MD025`/`MD041`/fence) checks over **both** `<mergeBase>..HEAD` changed `.md` blobs AND repo-wide tracked `**/*.md` blobs (excluding `.backlogit/` and `references/`, matching `scripts/markdownlint-changed.sh` with zero `.cmd`/`#!` script execution), (2) ambient topology backstop (`gate pipeline-topology --mode ci --phase ambient --json` with `GSD_SESSION_ID` stripped, executed inside a temporary single-checkout Git clone pinned to `HEAD` under `.gsd/runtime/tmp/topology-ci-<head12>-<rand16>` with `GIT_CEILING_DIRECTORIES` set so `git worktree list` and ref resolution succeed cleanly, using the candidate-built `gsd` binary when provided by the Go adapter), and (3) committed-blob LF/UTF-8 BOM hygiene; scrub outputs via `shipmentclose.Redact` + extended JWT/SAS/Slack/npm/PyPI token redaction + `strings.ToValidUTF8` before `outputshape.Shape`.
* **Verification**: `go test -count=1 ./internal/preprci/... -run "TestPrePRCISubstrate|TestTarSymlinkAndOptionInjectionRefusal|TestGenericCIGates|TestIsolatedLinuxClassification"`.

---

#### Unit `U4.5a` (`243.003-T`, `source_stash_id: 9B349077`): Implement Authorship-Verified Zero-LLM PR-Escape Harvester, `<= 150t` Selection-Time Template Renderer & Versioned Graduation Store (`internal/reviewescape`)

* **Execution Posture**: `test-first` (`size: M`, `complexity: medium`, `harness-surface:harness-architect`).
* **Files Affected (`3` files)**:
  * `internal/reviewescape/harvest.go`
  * `internal/reviewescape/prompt_and_graduate.go`
  * `internal/reviewescape/harvest_test.go`
* **Changes**:
  * Implement `HarvestPREscapes(ctx context.Context, opts HarvestOptions) (EscapeIndex, HarvestSummary, error)` (`0` LLM calls, strictly input-driven via live `gh api graphql` through `ops.ExecFixedArgv` or offline `--input-json` read via `ops.ReadContainedReviewFile` + `ops.ParseBoundedJSON`; dogfood PR `#119`/`#121`/`#122`/`#436` fixtures live strictly in `harvest_test.go`):
    1. **Trust & Prompt-Injection Boundary (`P1-4`)**: Require verified Copilot review authorship (`gates.CopilotBotLoginPrefixes`) on inline `reviewThreads` and non-threaded review-body findings (`Previously missed`, `Suppressed comments`) AND verified `gates.TrustedDispositionAssociations` / `TrustedDispositionPermissions` (`admin`/`maintain`/`write`) on `Copilot-Review-Body-Disposition` comments (`2026-10-08-copilot-review-body-findings-without-threads.md`).
    2. **Zero Raw PR Prose Persistence & Idempotent Dedup**: Classify `escaped_local_review: true` findings into `(rc_class, rule_slug)` (`RC-1..RC-12`), compute deterministic SHA-256 observation IDs over `(pr_number, source_kind, comment_or_review_id, rc_class, rule_slug)` so re-harvesting the same PR is 100% idempotent without inflating `occurrences`, store **zero** raw PR comment bodies, and persist `.gsd/continuous-learning/pr-escapes.json` (`schema_version: "1.0.0"`) atomically via `ops.ResolveContainedPath` + `ops.AtomicWriteFile` (Go 1.24 compatible).
  * Implement shared version-checking `ReadEscapeIndex(workspace string) (EscapeIndex, error)` (`ops.ReadContainedReviewFile` + `ops.ParseBoundedJSON`, validating `schema_version == "1.0.0"` and closed `(rc_class, rule_slug)` keys) and `SelectEscapePrompt(index EscapeIndex, changedFiles []string, maxTokens int) (EscapePromptSlice, error)` in `prompt_and_graduate.go`: **renders prompt text at selection time directly from the compiled Go template map** keyed by validated `(rc_class, rule_slug)` (never trusting persisted free-form strings), matches `changedFiles` against `path_globs`, selects top `3–5` checks, and enforces a hard `<= 150`-token ceiling (`outputshape.EstimateTokens`).
  * Implement read-only preview `EvaluateGraduations(index EscapeIndex, threshold int) []GraduationProposal` and mutating `ApplyGraduations(ctx context.Context, workspace string, threshold int) ([]GraduationProposal, error)`: maps recurring mechanical classes (`occurrences >= threshold`, default `3`) only to the closed set of opt-in compiled `RC-01` rule IDs (`RC01_ROLE_BOUNDARY_DRIFT`, `RC01_P014_AUTHORITY_LEAK`, alongside always-active built-ins `RC01_MD041_DOCS` and `RC01_COMPOUND_REFS_COUNT`) and writes `graduated_detectors` idempotently and atomically into `.gsd/continuous-learning/pr-escapes.json` only when `ApplyGraduations` (`--apply`) is invoked.
* **Verification**: `go test -count=1 ./internal/reviewescape/... -run "TestHarvestPRAuthorshipAndIdempotence|TestSelectEscapePromptBudget150AndAntiInjection|TestApplyGraduations"`.

---

#### Unit `U4.3c` (`243.004-T`, `source_stash_id: E547CB70`): Catalog `MrLesk/Backlog.md`, Reconcile `references/verus-proof` & Document `testdrive` Pack in `docs/`

* **Execution Posture**: `characterization-first` (`P-002` docs-route candidate: `2` prose `.md` files under `docs/` only, `size: XS`, `complexity: trivial`, `harness-surface:none`).
* **Files Affected (`2` files — zero `references/*`, `.gitmodules`, or manifest edits)**:
  * `docs/reference-library.md`
  * `docs/capability-packs.md`
* **Changes**:
  * In `docs/reference-library.md`: add `### references/verus-proof` (`microsoft/verus-proof-synthesis`) under `## Repositories` for `18/18` `.gitmodules` parity **and** remove the duplicate `[microsoft/verus-proof-synthesis]` bullet from `## External Design Provenance (Non-Submodule References)` so there is zero submodule-vs-non-submodule contradiction; expand `[MrLesk/Backlog.md]` (`E547CB70` `references/backlog-md` catalog provenance) with a structured catalog table and truthful non-submodule provenance note.
  * In `docs/capability-packs.md`: document optional external pack `testdrive` (`.bin/testdrive(.exe)`, Primitive `7` & `10`, `default_in_preset: []`, zero MCP requirement).
* **Verification**: `gsd harness docs-only-check` and `go test -count=1 ./internal/frontmatter/... ./internal/verifyworkspace/... -run "TestDocsFrontmatter|TestGitmodulesAndBacklogIntegrity"`.

---

### Wave 2: Parallel Prerequisite & Domain Layer — Windows Atomic Replace (`82469288`), Windows Git Bash Darwin Alias Acceptance (`F470BE58`), `schemacontracts`, `golang` Adapter (`CC5A1C6C`) & `RC-01` Detector (`5` Disjoint Go/Test Tasks)

#### Unit `U4.0d` (`243.018-T`, `source_stash_id: 82469288`): Harden Windows Atomic Destination Asset Replacement Across `activate`, `install` & `update` (`internal/ops` & `internal/deploy`)

* **Execution Posture**: `test-first` (`size: S`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.001-T` (`U4.0a`); blocks `243.005-T` (`U4.0b`) and `243.006-T` (`U4.1b`) so `workflow task-finish` standard `go test ./...` passes cleanly on Windows from `243.005-T` onward.
* **Files Affected (`3` files — 100% disjoint from `243.006-T` and every other task in `250-S`; zero `golang.org/x/sys/windows` imports in cross-platform files)**:
  * `internal/ops/atomicwrite.go`
  * `internal/ops/atomicwrite_test.go`
  * `internal/deploy/activate.go`
* **Changes**:
  * **Windows Stage-Aside Destination Replacement & Extended Retry Budget (`internal/ops/atomicwrite.go`)**:
    1. Widen `windowsRenameBackoffs` from `5` sleeps (`155ms`) to `9` sleeps (`5ms, 10ms, 20ms, 40ms, 80ms, 150ms, 250ms, 400ms, 600ms` = `1.555s` ceiling; mirror `@(5, 10, 20, 40, 80, 150, 250, 400, 600)` in `PowerShellWriteManagedTextScript`) so Windows Defender (`WdFilter.sys` / `MsMpEng.exe`) `.zip`/`.exe` scans under parallel `go test ./...` load never outlast the retry budget.
    2. Add bounded pre-stat retry (`lstatDestinationWithWindowsRetry`) in `atomicWriteFuncChecked` so a transient Windows `syscall.Errno` (`5`, `32`, `33`) from an expiring NTFS `DELETE_PENDING` ghost at `path` retries until `Lstat` succeeds or resolves to `fs.ErrNotExist` (still refusing symlinks, `os.ModeIrregular` junctions, and non-regular files fail-closed).
    3. Build sibling stage-aside/vacate paths from `clean := filepath.Clean(p)` (rejecting empty/root/`.`/`..` basenames and `:` ADS suffixes) with a process-wide `atomic.Uint64` monotonic counter (`.<leaf>.gsd-old-<pid>-<nano>-<seq>.tmp` and `.<leaf>.gsd-del-<pid>-<nano>-<seq>.tmp`) so same-tick Windows calls never collide.
    4. In `renameWithWindowsRetry`: (a) when `runtime.GOOS == "windows"`, `dst` is an existing writable regular file (`info.Mode().IsRegular() && info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0`), and direct `renameFile(src, dst)` fails with a concrete Windows transient `syscall.Errno` (`5`, `32`, `33` — never comparing `func` values and leaving synthetic `fs.ErrPermission` test seams untouched), re-verify `beforeRename()` when non-nil, stage `dst` aside to `.<leaf>.gsd-old-<pid>-<nano>-<seq>.tmp` via `os.Rename(dst, displaced)` (`0ms` on open `FILE_SHARE_DELETE` handles), and rename `src -> dst` — if `src -> dst` fails, retry `os.Rename(displaced, dst)` across bounded Windows backoffs, never unlink `displaced` if restore fails (`errors.Join`), and otherwise unlink `displaced` best-effort; (b) when `dst` does not exist and `src` is a regular file, retry on concrete Windows `syscall.Errno` (`5`, `32`, `33`) while keeping `1`-attempt fail-fast on synthetic `fs.ErrPermission` and read-only (`0o444`) destinations.
    5. Export `RenameFileReplaceAtomic(src, dst string) error` (validating regular non-symlink/non-irregular `src` via `os.Lstat`, short-circuiting `os.SameFile(srcInfo, dstInfo)`, and refusing symlink/`os.ModeIrregular`/directory `dst` before running `renameWithWindowsRetry`) and `RemoveFileVacatePath(path string) error` (idempotent on `fs.ErrNotExist`, enforcing `info.Mode().IsRegular() && info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0` via `os.Lstat`, and on Windows renaming regular `path` aside to `.<leaf>.gsd-del-<pid>-<nano>-<seq>.tmp` before `os.Remove` so `path` is vacated immediately with zero NTFS `DELETE_PENDING` ghost).
  * **Transactional Activation & Recovery Hardening (`internal/deploy/activate.go`)**:
    1. Add bounded Windows transient sharing/access-denied retry to `syncFileContents` (`os.OpenFile(path, os.O_RDWR, 0)`) so `WdFilter` PE scans right after staging `gsd.exe` cannot fail pre-activation sync, and check existing `verZipDst`/`targetExe` via `os.Lstat` (`IsRegular() && Mode()&(ModeSymlink|ModeIrregular) == 0`).
    2. Rewrite `removeOrQuarantineExecutable` to verify regular non-symlink/non-irregular `targetExe` via `os.Lstat`, rename `targetExe` to `quarantine` (`gsd(.exe).uncommitted.<nano>-<seq>.bak`) *before* best-effort `os.Remove(quarantine)` so `targetExe`'s filename is vacated immediately on NTFS before `prevExeBakAbs -> targetExe` rollback.
    3. Route `RecoverInterruptedActivation` and `activateStagedRuntimeLocked` path-reusing moves/removals (`verZipPath`, `priorBundleBakAbs`, `intentPath`, `runtime-manifest.json`, `prevExeBakAbs -> targetExe`, `priorBundleBakAbs -> verZipPath`, `targetExe -> prevBakPath`, `staged.StagedExePath -> targetExe`) through `ops.RenameFileReplaceAtomic` and `ops.RemoveFileVacatePath`. At `activate.go:670` (`prevBakPath` live-binary probe), stage `prevBakPath` aside to a sibling `.gsd-del-` temp path and call `os.Remove` on that temp path: if `os.Remove` fails (`SEC_IMAGE` mapped live child in `TestRunUpdateLiveRunningExecutableAndContention`), immediately rename the temp path back to `prevBakPath` (preserving `rm.RollbackExecutablePath`) and set `replacedWhileInUse = true`; if `os.Remove` succeeds, `prevBakPath` is already vacated so `os.Stat(targetExe + ".prev.bak")` deterministically returns `fs.ErrNotExist` even under `FILE_SHARE_DELETE` AV scans. In `SweepStaleExecutableBackups`, fail closed with `if _, err := os.Lstat(intentPath); err == nil || !errors.Is(err, fs.ErrNotExist) { return }`, skip `!e.Type().IsRegular()`, and sweep unlocked `gsd*.bak`, `*.gsd-del-*.tmp`, and `*.gsd-old-*.tmp` files.
  * **Failure-First Unit & Live Open-Handle Tests (`internal/ops/atomicwrite_test.go`)**:
    * Keep `exhausts_retry_budget` fast (`<20ms`) by overriding `windowsRenameBackoffs` in that subtest via `t.Cleanup` and asserting `len(windowsRenameBackoffs)+1` attempts; preserve all existing CAS/read-only/synthetic-missing-destination subtests; and add `TestAtomicWriteAndVacateHelpers_WindowsOpenHandleAndDeletePending` proving (1) `AtomicWriteFile` and `RenameFileReplaceAtomic` replace an existing `.zip` held open via `os.Open` (`FILE_SHARE_DELETE` on Windows) without `Access is denied` while the open reader still reads the full old bytes, (2) `RemoveFileVacatePath` vacates an open `.zip` path immediately so immediate `AtomicWriteFile` re-creation at the same path succeeds with `0` `DELETE_PENDING` errors, and (3) `syscall.Errno(32)` / `syscall.Errno(5)` on a vacant destination retries and succeeds.
* **Verification**: `go test -count=1 ./internal/ops/... ./internal/deploy/...` (and `GOOS=linux GOARCH=amd64 go vet ./internal/ops/... ./internal/deploy/...`).

---

#### Unit `U4.0e` (`243.019-T`, `source_stash_id: F470BE58`): Repair Cross-Platform Windows Git Bash Darwin Alias Acceptance in `internal/startupscript` (`F470BE58`)

* **Execution Posture**: `test-first` (`size: XS`, `complexity: low`, `harness-surface:none` — 100% test-only file budget).
* **Dependencies**: `blocks` on `243.001-T` (`U4.0a`); blocks `243.013-T` (`U4.1`) so `gsd workflow task-finish` full-suite `go test ./...` passes on Windows across `243.013-T`..`243.016-T`, `243.017-T`, and `gsd workflow pre-pr`.
* **Files Affected (`1` test file — `0` overlap with all `18` existing tasks `243.001-T`..`243.018-T` in `250-S`; `start.sh`, `templates/scripts/start.sh.tmpl`, and `internal/startupscript/startupscript.go` verified sound read-only and untouched)**:
  * `internal/startupscript/startup_temp_reroute_test.go`
* **Changes**:
  * **Host Temp-Base Canonicalization & Environment Hygiene (`assertSandboxedDarwinAliasSemantics`, `startup_temp_reroute_test.go:774-850`)**:
    1. Canonicalize `base := t.TempDir()` via `if evalBase, err := filepath.EvalSymlinks(base); err == nil { base = evalBase }` prior to creating `private/{tmp,var,etc}` and directory symlinks so Windows 8.3 short-name segments (`RUNNER~1`) and temp-root junctions are resolved identically to `canonicalTempBase` at line 161.
    2. Normalize `harness` line endings via `strings.ReplaceAll(harness, "\r\n", "\n")` before writing `alias-harness.sh`, and pass `cmd.Env = envWithoutKeys(nil, "CDPATH")` on every `exec.Command(bash, path, ...)` call inside `assertSandboxedDarwinAliasSemantics` so an exported `CDPATH` cannot pollute `cd -P` stdout inside command substitutions.
  * **Cross-Platform MSYS2 / Cygwin / POSIX `alias-harness.sh` Normalization (Bash 3.2-safe — zero `${var,,}` or unsafe array expansions)**:
    1. Validate `[[ -d "$sandbox" && ! -L "$sandbox" ]] || exit 1`, capture optional Win32 forward-slash sandbox path `win_sandbox="$(cd -P -- "$sandbox" && pwd -W 2>/dev/null || true)"` (`win_sandbox="${win_sandbox%/}"`), and canonicalize `sandbox="$(cd -P -- "$sandbox" && pwd -P)"` (stripping trailing `/` except root `/`) so `$sandbox` uses Bash's native POSIX representation (`/c/...` on Windows Git Bash, `/...` on Linux/macOS) matching `physical="$(cd -P -- "$candidate" && pwd -P)"`.
    2. When `[[ "$mode" == Darwin && "$logical" =~ ^/(var|tmp|etc)(/.*)?$ ]]`: enforce `[[ -L "$sandbox/$top" ]] || exit 1`, read single-hop `target="$(readlink "$sandbox/$top")"`, strip trailing `\r` (`target="${target%$'\r'}"`), convert Windows NTFS backslash separators `target="${target//\\//}"`, collapse duplicate `//`, and strip trailing `/` (without following multi-hop symlinks); accept when `target == "private/$top"` or `target == "$sandbox/private/$top"`, OR under `MINGW*|MSYS*|CYGWIN*` (`uname -s`) when `tr '[:upper:]' '[:lower:]'` case-folded `target` equals case-folded `"$sandbox/private/$top"` or `"${win_sandbox}/private/$top"` (when `win_sandbox` matches `^[A-Za-z]:/`), rewriting `logical="/private/$top$rest"`.
    3. Compute `candidate="${sandbox%/}$logical"` and `physical="$(cd -P -- "$candidate" && pwd -P)"` (stripping trailing `/`), requiring `[[ "$physical" == "$candidate" ]]` (with `MINGW*|MSYS*|CYGWIN*` case-folded equality fallback only if NTFS drive/component casing differs while non-symlinked physical identity holds).
  * **Expanded Regression Coverage**:
    * Verify trusted acceptance in `mode == "Darwin"` for BOTH relative symlink targets (`os.Symlink(filepath.Join("private", alias), ...)`) AND absolute `$base/private/<alias>` symlink targets (`/var/folders/xx/project` and `/tmp/project`), while preserving `mode == "Linux"` rejection, untrusted `/var -> elsewhere` rejection, chained multi-hop `/var -> hop -> private/var` rejection, and nested `/private/var/untrusted_link/project` rejection.
* **Verification**: Capture `saw_red` against existing `TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment/darwin_alias_semantics` on Windows before applying the fix, then verify `green_after_red` via `go test -count=1 ./internal/startupscript/...` and `GOOS=linux GOARCH=amd64 go test -c ./internal/startupscript -o <contained_tmp_bin>`.

---

#### Unit `U4.0b` (`243.005-T`): Establish Single `1.6.0`/`1.2.0` Schema Authority in `internal/schemacontracts` & `internal/testgraph`

* **Execution Posture**: `test-first` (`size: M`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.001-T` (`U4.0a`) and `243.018-T` (`U4.0d`).
* **Files Affected (`3` files)**:
  * `internal/schemacontracts/schemacontracts.go`
  * `internal/schemacontracts/schemacontracts_test.go`
  * `internal/testgraph/testgraph.go`
* **Changes**:
  * Keep `SchemaContracts["config"].CurrentVersion == "1.3.0"` and `SchemaContracts["manifest"|"profile"].CurrentVersion == "1.1.0"` (preserving `TestSchemaContractsSummaryAndMigrations` and avoiding false `known-legacy` migration warnings on this repo's `1.1.0` manifest/profile!), extend `KnownVersions` with `"1.6.0"` (`config`) and `"1.2.0"` (`manifest`, `profile`), and add additive-sibling `status = "current"` predicates in `SummarizeSchemaContract` + version resolution in `ResolveContractSchemaRelPath` for `config` `1.4.0|1.5.0|1.6.0` and `manifest`/`profile` `1.1.0|1.2.0`.
  * Widen `SupportsEscalationChainSchemaVersion` (`1.4.0|1.5.0|1.6.0`) and `SupportsWorkflowRefactorSchemaVersion` (`1.5.0|1.6.0`) as the **single version authority** across the codebase, add `SupportsWave4SchemaVersion("1.6.0")`, and replace `if kind != "config"` in `CheckVersionGatedContractFeatures` with a `switch kind` covering `config` (`workflow.pre_pr` + `testdrive` require `1.6.0`), `manifest` (`testdrive` requires `1.2.0`), and `profile` (`testdrive` requires `1.2.0`).
  * In `internal/testgraph/testgraph.go`: update `testgraph.go:241` to `!schemacontracts.SupportsWorkflowRefactorSchemaVersion(sv)`, set `schemas/**` `ArtifactEdge.Transitive = false` (`testgraph.go:186`, bounding `schemas/**` selective runs to direct schema consumers `./internal/{bundle,checkpoint,jsonschema,schemacontracts,verifyworkspace}` — Option 1), and raise `RunSelectiveSinceContext`'s timeout from `300s` to `1800s` (`testgraph.go:1533`); pin SHA-256 byte-immutability of `1.3.0`, `1.4.0`, `1.5.0`, and `1.1.0` schema mirrors in `schemacontracts_test.go`.
* **Verification**: `go test -count=1 ./internal/schemacontracts/... ./internal/testgraph/... -run "TestHarnessConfig1_6_0|TestSchemaContracts|TestArtifactEdges"`.

---

#### Unit `U4.4b` (`243.007-T`, `source_stash_id: CC5A1C6C`): Implement `GuestRunner`-Backed Go (`golang`) Pre-PR CI Adapter & `+auto`-Free `GOTOOLCHAIN` Pinning (`internal/preprci`)

* **Execution Posture**: `test-first` (`size: M`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.002-T` (`U4.4a`).
* **Files Affected (`2` files)**:
  * `internal/preprci/golang_adapter.go`
  * `internal/preprci/golang_adapter_test.go`
* **Changes**:
  * Implement `GolangAdapter` executing per `AdapterTarget.ModuleRootRel`:
    1. **Cross-OS Linux Compile & Per-Package Test Compile (`RunHostChecks`)**: Runs `GOOS=linux GOARCH=amd64 go build ./...` and `GOOS=linux GOARCH=amd64 go vet ./...` (and for `github.com/softwaresalt/GSD`, builds a fresh host-OS candidate `gsd` binary into `.gsd/runtime/tmp/candidate-gsd(.exe)` handed via `AdapterReport.CandidateGSDBinary` to `generic_gates.go`'s temporary `HEAD`-pinned Git checkout ambient `pipeline-topology` check!), then iterates **one package at a time** over `testgraph.SelectImpacted(...).SelectedTests` (`Node.HasTests == true`, plus `./internal/harnessread`, `./internal/harnesssurfaces`, `./internal/verifyworkspace` when module is `github.com/softwaresalt/GSD`) running `GOOS=linux GOARCH=amd64 go test -c <pkg> -o <contained_tmp_bin>` via `ops.ExecFixedArgv`.
    2. **CRLF-Immune Committed `HEAD:<file>` `gofmt` Check**: Checks `go/format.Source` byte equality on committed `HEAD:<path>` `.go` blobs changed in `<mergeBase>..HEAD` (excluding `references/`).
    3. **`CC5A1C6C` `+auto`-Free `GOTOOLCHAIN` Compatibility (`ResolveGolangCILintToolchainEnv`)**: Validates `.golangci.yml` via `gates.ValidateGolangCILintConfig`, inspects `golangci-lint` strictly via `ops.ExecFixedArgv("go", "version", "-m", <linterPath>)` (never executing unverified workspace binaries), and when host `GOVERSION` (`go1.27.x` export-data v5) exceeds the linter's compiled Go release, pins exact `GOTOOLCHAIN=go<linterBuiltVersion>` (**without** `+auto`, validated against `^go1\.[0-9]+(\.[0-9]+)?$`; probes local toolchain availability first and sets `GOSUMDB=sum.golang.org` while stripping `GONOSUMDB`/`GOPROXY` overrides only when toolchain download is explicitly enabled).
    4. **Isolated Linux Behavioral Pass (`RunIsolatedLinuxChecks` via `GuestRunner`)**: Runs `go test -race -count=1` over impacted + containment/verifyworkspace packages in `selective_preflight` mode (`--linux-ci`) or `./...` in `full_go_suite` mode (`--linux-ci-full`), plus `golangci-lint run`, reporting per-target executed vs skipped checks explicitly.
* **Verification**: `go test -count=1 ./internal/preprci/... -run "TestGolangAdapter|TestResolveGolangCILintToolchainEnv|TestCommittedGofmtBlobCheck"`.

---

#### Unit `U4.5b` (`243.008-T`): Implement Read-Only `<5s` `RC-01` Pre-Review Escape Detector (`internal/detectors/rc`)

* **Execution Posture**: `test-first` (`size: S`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.003-T` (`U4.5a`).
* **Files Affected (`2` files)**:
  * `internal/detectors/rc/rc01.go`
  * `internal/detectors/rc/rc01_test.go`
* **Changes**:
  * Implement `DetectRC01(ctx detectors.DetectorContext) []detectors.DetectorFinding`, `EntryRC01()` (non-empty `Description`, valid lowercase `Severity` in `{"critical","high","medium","low"}` and `Confidence` in `[0.0, 1.0]`), and `Register(reg *detectors.DetectorRegistry) (*detectors.DetectorRegistry, error)` (matching `art.Register`/`par.Register`/`doc.Register`):
    1. **Clean-Diff `0ms` Short-Circuit**: Immediately return `nil` when `ctx.TargetFiles != nil && len(ctx.TargetFiles) == 0` so `gsd gate pre-review --base HEAD` stays `<50ms` and never walks historical `docs/`.
    2. **Built-In vs Graduated Opt-In Rule Execution**: Always enforces core built-ins `RC01_MD041_DOCS` (`frontmatter.ParseFrontmatter` + heading check on changed `docs/{reviews,plans,decisions,closure,memory}/**/*.md`) and `RC01_COMPOUND_REFS_COUNT` (`compound_refs` YAML count vs linked review/memory count claims); activates opt-in graduated checks `RC01_ROLE_BOUNDARY_DRIFT` (`_stage`/`_orchestrator` role-boundary drift) and `RC01_P014_AUTHORITY_LEAK` (`ReviewerPayload` authority-field leak) when listed in `graduated_detectors[]` inside `.gsd/continuous-learning/pr-escapes.json` (read via `reviewescape.ReadEscapeIndex`, emitting a validation finding on any unknown rule ID).
* **Verification**: `go test -count=1 ./internal/detectors/rc/... -run TestRC01`.

---

### Wave 3: Parallel Gate, Verifier & `deploy` Layer (`3` Disjoint Go Tasks)

#### Unit `U4.1b` (`243.006-T`): Implement Contained `.bin/testdrive` Detection & Conditional `1.6.0` Scaffolding in `internal/deploy` (Sequenced After `U4.0b`/`U4.0d` & Ahead of `U4.1`)

* **Execution Posture**: `test-first` (`size: S`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.001-T` (`U4.0a`), `243.018-T` (`U4.0d`), and `243.005-T` (`U4.0b`).
* **Files Affected (`2` files)**:
  * `internal/deploy/deploy.go`
  * `internal/deploy/deploy_test.go`
* **Changes**:
  * **Hardened Pack Detection (`P0-2` + `Security Lens` P1)**: Add `"testdrive"` to `RunInstall`'s Phase 1 detection slice (`deploy.go:1008`); in `detectPack`, resolve `<workspace>/.bin/testdrive.exe` and `<workspace>/.bin/testdrive` via `ops.ResolveContainedPath` + `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` refusal + `git ls-files --error-unmatch` refusal (refusing to auto-execute any Git-tracked workspace binary on an untrusted clone!) and probe `--version` strictly via `ops.ExecFixedArgv` (`gates.SanitizedGitEnv()`, bounded `MaxOutputBytes`) rather than raw `exec.CommandContext`.
  * **Conditional `1.6.0` Config Scaffolding & Atomic Config Replace**: In `RunInstall` (`deploy.go:1215`), emit `schema_version: "1.6.0"` when `slices.Contains(selectedPacks, "testdrive")` while preserving `schema_version: "1.3.0"` when `testdrive` is not selected (`PresetDefaultPacks("full")` stays at `3` packs via `default_in_preset: []`), and write `configPath` / backup (`deploy.go:1244, 1254`) via `ops.AtomicWriteFile` (leveraging `U4.0d` while keeping `deploy.go` exclusively owned by `243.006-T`).
  * Update `deploy_test.go:191` (`Packs: "all"`) to assert `len(rep.SelectedPacks) == len(RegistryPacks(repoRoot))` with dynamic interactive `Stdin` lines so `go test ./internal/deploy/...` is green **both** before `U4.1` (`3` packs) and at/after `U4.1` (`4` packs), use a temp-home fixture `capability-pack-registry.yaml` containing `testdrive` to prove `Packs: "testdrive"` `1.6.0` scaffolding + `VerifyWorkspaceMap` pass in Wave 3 before `U4.1` lands (while `U4.6` tests the live repo registry install after `U4.1`), and add symlink/tracked-binary refusal unit tests.
* **Verification**: `go test -count=1 ./internal/deploy/...`.

---

#### Unit `U4.3a` (`243.009-T`): Implement Pre-Persist `SkillC` Evidence Gate, Entry+Variable-Scoped Manifest Digest & `topology.go` `1.6.0` Authority (`internal/gates`)

* **Execution Posture**: `test-first` (`size: M`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.005-T` (`U4.0b`).
* **Files Affected (`3` files)**:
  * `internal/gates/skillc_evidence.go`
  * `internal/gates/skillc_evidence_test.go`
  * `internal/gates/topology.go`
* **Changes**:
  * **Single Version Authority in `topology.go`**: Update `HasConfiguredWorkflowPRMode` and `ResolveWorkflowPRMode` (`internal/gates/topology.go` lines `50, 56, 79`) to delegate directly to `schemacontracts.SupportsWorkflowRefactorSchemaVersion(sv)`.
  * **Context-First Entry+Variable-Scoped `ComputeOwnedPathsDigest` (`P1-1` + Go 1.24)**: Export `ComputeOwnedPathsDigest(ctx context.Context, workspace, commitOrHEAD string, owned []string) (string, error)`: hashes each owned blob at `commitOrHEAD`, EXCEPT when `.gsd/harness-manifest.yaml` appears alongside sibling owned paths (`len(owned) > 1`), where `.gsd/harness-manifest.yaml` is projected canonically to `(schema_version, artifacts[] entries whose path is in owned, AND variables_used keys referenced via {{VAR}} in owned .tmpl files or declared under optional ## Manifest Variables in the task body)` so later sequential manifest tasks (`U4.1c`, `U4.2a`, `U4.2b`) never invalidate earlier tasks' receipts while any drift in a task's own files, manifest entries, or owned `variables_used` keys fails closed.
  * **Unified Pre-Persist & Persisted `EvaluateSkillCEvidence(ctx context.Context, opts SkillCEvidenceOptions)` (`P1-2`)**:
    1. Validates `--task` (`workflowTaskPattern`) and `--shipment` (`ValidateClosureID`), resolves `HEAD` (`40`-hex SHA), and reads each task's `## File Budget` strictly from committed git blobs (`git show {resolved_40_hex}:<rel>`, never working-tree files).
    2. Verifies every declared `## File Budget` path present in `HEAD` is a regular non-symlink blob (`100644`/`100755`) with `size > 0` (unless in `AllowedDeletedPaths`) and clean in `git status` (`SKILLC_UNCOMMITTED_OWNED_DRIFT`).
    3. Internal `CandidateTaskReceipt` validation is used exclusively by `runWorkflowTaskFinish` (`ModeTaskFinishCandidate`) **before** persisting `.gsd/runtime/receipts/tasks/{task_id}.json`; persisted verification (`ModeTaskPersisted` for `--task <id>` and `ModePrePR` for `--shipment <id>`) reads persisted receipts via Go 1.24-compatible `ops.ReadContainedReviewFile` + `ops.ParseBoundedJSON` (permitting `SkipRubberDuckCheck` only when `.gsd/gates/rubber-duck-override-audit.jsonl` read via `ops.ReadContainedReviewFile` contains a matching `(shipment_id, head_sha, non_empty_operator_reason)` record).
* **Verification**: `go test -count=1 ./internal/gates/... -run "TestSkillCEvidence|TestComputeOwnedPathsDigestEntryScopedManifest|TestWorkflowPRMode"`.

---

#### Unit `U4.0c` (`243.010-T`): Wire `1.6.0` Authority, `configAuthoritative` `ANCHOR_REVIEW_*` & Contained `testdrive` Pack in `internal/verifyworkspace`

* **Execution Posture**: `test-first` (`size: S`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.005-T` (`U4.0b`).
* **Files Affected (`2` files)**:
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/verify_test.go`
* **Changes**:
  * Delegate `verify.go:2261` (`COST_AMPLIFICATION_WARN`) to `schemacontracts.SupportsWorkflowRefactorSchemaVersion(cfgSV)`.
  * Make `ANCHOR_REVIEW_PROVIDER`, `ANCHOR_REVIEW_FAMILY`, and `ANCHOR_REVIEW_REASONING_EFFORT` (`verify.go:530-533`) follow `configAuthoritative` (honoring `.gsd/config.yaml` `model_routing.anchor_review` + `overrides` over stale `manifest.variables_used`, `657E396F`).
  * Register `"testdrive"` in `SupportedCapabilityPacks` (`retrievalEnforcedPacks["testdrive"] == false`, zero MCP requirement), validate any configured `testdrive.binary_path` / `TESTDRIVE_BINARY_PATH` (default `.bin/testdrive`) via `ops.ResolveContainedPath` (rejecting UNC, drive-escape, and `..` paths), and update `TestSupportedCapabilityPacksMatchRegistry` in `verify_test.go` so `go test ./internal/verifyworkspace/...` stays green both before and after `U4.1`.
* **Verification**: `go test -count=1 ./internal/verifyworkspace/... -run "TestSupportedCapabilityPacksMatchRegistry|TestTestdrivePack|TestAnchorReviewConfigAuthoritative"`.

---

### Wave 4: Parallel CLI Wiring — `gsd workflow` & `gsd review` / `gsd gate` (`2` Disjoint Go Tasks)

#### Unit `U4.4c` (`243.011-T`): Wire Pre-Persist `SkillC`, Hardened Override Audit & `preprci` (`--linux-ci`) into `gsd workflow` (`internal/cli`)

* **Execution Posture**: `test-first` (`size: M`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.007-T` (`U4.4b`), `243.009-T` (`U4.3a`), and `243.010-T` (`U4.0c`).
* **Files Affected (`2` files — disjoint from `cli.go`)**:
  * `internal/cli/workflow_cmd.go`
  * `internal/cli/workflow_cmd_test.go`
* **Changes**:
  * Delegate `computeOwnedPathsDigest` and receipt freshness checks to `gates.ComputeOwnedPathsDigest(ctx, ...)` and `gates.EvaluateSkillCEvidence(ctx, ...)`.
  * In `runWorkflowTaskFinish`: validate in-memory `CandidateTaskReceipt` via `gates.EvaluateSkillCEvidence(..., ModeTaskFinishCandidate)` **before** persisting `.gsd/runtime/receipts/tasks/{task_id}.json` so a failed `task-finish` never leaves a usable `passed: true` receipt on disk.
  * Harden `appendWorkflowJSONL` to open via `*os.Root` (`os.OpenRoot`) + `ops.InspectRegularSingleLinkFile`; in `runWorkflowPrePR`, accept `--format=<val>` as well as `--format <val>`, add `--linux-ci`, `--linux-ci-full`, `--no-linux-ci`, and `--require-linux-runtime` to `WorkflowUsage` and `parseWorkflowArgs`, write `rubber-duck-override-audit.jsonl` *before* `gates.EvaluateSkillCEvidence(..., ModePrePR)` (recording `RubberDuckOverrideReason` in `workflowPrePRReceipt`), run full-manifest checksum verification via `verifyworkspace` whenever any task in the shipment touched `.gsd/harness-manifest.yaml` at `HEAD`, and invoke `preprci.RunPrePRCI(ctx, ...)` when active (recording `linux_ci_status: "SKIPPED_NOT_REQUESTED"` when inactive, or `linux_ci_mode` [`selective_preflight` vs `full_go_suite`], `adapters_ran`, `checks_executed`, `checks_skipped`).
  * Add `TestSequentialManifestTasksPreserveReceiptsAtPrePR` (3 sequential manifest-updating tasks passing `pre-pr`, failing closed on cross-task file, manifest-entry, or owned-`variables_used` tamper) and `TestFailedTaskFinishLeavesNoReceipt`.
* **Verification**: `go test -count=1 ./internal/cli/... -run "TestWorkflowComposite|TestSequentialManifestTasksPreserveReceiptsAtPrePR|TestFailedTaskFinishLeavesNoReceipt|TestWorkflowPrePRLinuxCI"`.

---

#### Unit `U4.5c` (`243.012-T`): Wire `gsd review {harvest-pr,escape-prompt,graduate}`, Lease-Free `gsd gate skillc-evidence` & `RC-01` in `runGatePreReview` (`internal/cli`)

* **Execution Posture**: `test-first` (`size: M`, `complexity: medium`, `harness-surface:harness-architect`).
* **Dependencies**: `blocks` on `243.003-T` (`U4.5a`), `243.008-T` (`U4.5b`), and `243.009-T` (`U4.3a`).
* **Files Affected (`3` files — disjoint from `workflow_cmd.go`)**:
  * `internal/cli/review_cmd.go`
  * `internal/cli/cli.go`
  * `internal/cli/review_cmd_test.go`
* **Changes**:
  * Create `internal/cli/review_cmd.go` implementing `gsd review {harvest-pr,escape-prompt,graduate}` with strict option-safe validation (`<pr>` matching `^[1-9][0-9]{0,9}$`, `--repo` matching `^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}/[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`, `--max-tokens 1..150`, `graduate` **read-only preview by default** and mutating `.gsd/continuous-learning/pr-escapes.json` via `ApplyGraduations` **only** when `--apply` is passed, accepting both `--format <val>` and `--format=<val>` across `toon|json|text`).
  * Update `internal/cli/cli.go`:
    * Add `case "review": return runReview(rest, stdout, stderr)` in `RunWith` + `Usage`.
    * Add lease-free persisted-evidence verifier `gsd gate skillc-evidence --shipment <id> [--task <id>] [--skip-rubber-duck-check --operator-reason <reason>] [--workspace <path>] [--json] [--format toon|json|text]` (`--task` runs `ModeTaskPersisted`; omitting `--task` runs `ModePrePR` across all manifest tasks; when `--skip-rubber-duck-check` is passed, validates `--operator-reason` via `gates.ValidateOperatorReason` and appends the override audit record via the shared `os.OpenRoot` + `ops.InspectRegularSingleLinkFile` helper before calling `gates.EvaluateSkillCEvidence`).
    * In `runGatePreReview`: chain `if err == nil { reg, err = rc.Register(reg) }`, wire `--workspace <path>` into `gates.DiscoverChangedFilesSinceBase(workspace, baseRef)` (normalizing `if changed == nil { changed = []string{} }` so `DetectRC01` short-circuits in `0ms` on empty diffs) and `detectors.NewDetectorContext(workspace)`, add opt-in `--fail-on-findings`, and **preserve the exact substring `gsd gate pre-review --base <ref> [--json]`** in `GateUsage` (`cli_test.go:1212`).
* **Verification**: `go test -count=1 ./internal/cli/... -run "TestReviewCLI|TestGateSkillCEvidence|TestGatePreReview|TestCLITOONFormatProjections_PreReview"`.

---

### Waves 5–8: Sequential Manifest-Safe Non-Go Batches (`<= 23` Files Each)

#### Unit `U4.1` (`243.013-T`): Scope Cold Instructions, Wire `CAPABILITY_HEALTH:` `0ms` Skip, Sync Instruction Routes (`657E396F`), Register 8-Key `testdrive` Pack & Update `runtime-verification`/`evolve`

* **Execution Posture**: `characterization-first` (`batch-homogeneity:mechanical`, `size: M`, `complexity: low`, `harness-surface:none`).
* **Dependencies**: `blocks` on `243.006-T` (`U4.1b`), `243.010-T` (`U4.0c`), `243.011-T` (`U4.4c`), `243.012-T` (`U4.5c`), and `243.019-T` (`U4.0e`).
* **Files Affected (`23` non-Go files `<= 25` — zero `.go` or `.schema.json` files)**:
  * `templates/instructions/backlogit-sql-schema.instructions.md.tmpl` & `.github/instructions/backlogit-sql-schema.instructions.md`
  * `templates/instructions/backlogit-yaml-header-tooling.instructions.md.tmpl` & `.github/instructions/backlogit-yaml-header-tooling.instructions.md`
  * `templates/instructions/agent-engram.instructions.md.tmpl` & `.github/instructions/agent-engram.instructions.md`
  * `templates/instructions/kbdb.instructions.md.tmpl` & `.github/instructions/kbdb.instructions.md`
  * `templates/instructions/capability-pack-enforcement.instructions.md.tmpl` & `.github/instructions/capability-pack-enforcement.instructions.md`
  * `templates/instructions/escalation-protocol.instructions.md.tmpl` & `.github/instructions/escalation-protocol.instructions.md`
  * `templates/instructions/adversarial-review.instructions.md.tmpl` & `.github/instructions/adversarial-review.instructions.md`
  * `templates/instructions/copilot-code-review.instructions.md.tmpl` & `.github/instructions/copilot-code-review.instructions.md`
  * `.github/copilot-review-instructions.md`
  * `templates/packs/capability-pack-registry.yaml`
  * `templates/skills/runtime-verification/SKILL.md.tmpl` & `.github/skills/runtime-verification/SKILL.md`
  * `templates/skills/evolve/SKILL.md.tmpl` & `.github/skills/evolve/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Change `applyTo: '**'` to `applyTo: '.backlogit/**,.backlog/**'` on `backlogit-sql-schema` and `backlogit-yaml-header-tooling` templates + mirrors (`4,129t` cold-turn savings).
  * Wire `0ms` skip on `DEGRADED`/`UNAVAILABLE` across `agent-engram`, `kbdb`, and `capability-pack-enforcement` templates + mirrors: treat the 1-line `CAPABILITY_HEALTH:` prompt header as the primary zero-I/O `0ms` signal for subagents, with case-insensitive `projections[*].health.status` (`degraded`/`unavailable` or `healthy == false`) in `.gsd/runtime/capability-health-cache.json` for top-level coordinators (never reading multi-MB raw cache files into LLM context and dropping non-existent `.gsd/runtime/capability-health.json`); preserve all `cpeSafeguardMarkers` and `BEGIN/END:capability-pack-*` markers and strip any volatile header tokens.
  * Synchronize `657E396F` routes in `escalation-protocol.instructions.md(.tmpl)`, `adversarial-review.instructions.md(.tmpl)` (also updating `adversarial-review` guidance for caller-owned persistence + caller-passed `escape_checks`), and `.gsd/harness-manifest.yaml` (`variables_used.ANCHOR_REVIEW_FAMILY: "gpt-6.2-sol"` and `TESTDRIVE_BINARY_PATH: ".bin/testdrive"` — explicitly declared under `## Manifest Variables` on `243.013-T`).
  * Synchronize `9B349077` `gsd review escape-prompt --max-tokens 150` and `gsd review graduate` / `RC-01` across `.github/copilot-review-instructions.md`, `copilot-code-review.instructions.md(.tmpl)` (preserving `excludeAgent: 'cloud-agent'` and `applyTo: '**'`), and `evolve/SKILL.md(.tmpl)`.
  * Populate all **8 required schema fields** (`id: "testdrive"`, `title: "Testdrive"`, `purpose`, `primitive_impact: [7, 10]`, `eligibility_signals`, `overlay_instruction: ""`, `mcp_requirements: []`, `default_in_preset: []`) in `templates/packs/capability-pack-registry.yaml` and wire `{{TESTDRIVE_BINARY_PATH}}` / `.bin/testdrive(.exe)` `gsd_validator_evidence` post-build execution into `runtime-verification/SKILL.md(.tmpl)`; refresh LF SHA-256 checksums in `.gsd/harness-manifest.yaml`.
* **Verification**: `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/... ./internal/deploy/...`.

---

#### Unit `U4.1c` (`243.014-T`): Synchronize `testdrive` Variable Table, `1.6.0`/`1.2.0` Install Rules & `backlogit` Reference Pointers (`7` Non-Go Files)

* **Execution Posture**: `characterization-first` (`batch-homogeneity:mechanical`, `size: S`, `complexity: low`, `harness-surface:none`).
* **Dependencies**: `blocks` on `243.013-T` (`U4.1`).
* **Files Affected (`7` non-Go files `<= 25` — zero `.go` or `.schema.json` files)**:
  * `AGENTS.md`
  * `.github/skills/install-harness/SKILL.md`
  * `.github/prompts/install-harness.prompt.md`
  * `templates/harness-config.yaml.tmpl`
  * `templates/instructions/backlogit.instructions.md.tmpl` & `.github/instructions/backlogit.instructions.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Update `AGENTS.md`, `.github/skills/install-harness/SKILL.md` (adding `{{TESTDRIVE_BINARY_PATH}}` to the variable resolution table per Copilot Rule 11, listing `testdrive` as the 4th optional external capability pack, preserving `1.6.0`/`1.2.0` `workflow.pre_pr`/`testdrive` blocks on write-back, and exempting `overlay_instruction: ""` packs from requiring an `.instructions.md` overlay file in Step 4.2), `.github/prompts/install-harness.prompt.md`, and `templates/harness-config.yaml.tmpl`.
  * Add concise on-demand pointers in `backlogit.instructions.md(.tmpl)` directing agents to read `.github/instructions/backlogit-sql-schema.instructions.md` before authoring complex `backlogit_query_sql` queries and `.github/instructions/backlogit-yaml-header-tooling.instructions.md` when inspecting frontmatter field mutability; refresh LF SHA-256 checksums in `.gsd/harness-manifest.yaml`.
* **Verification**: `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/...`.

---

#### Unit `U4.2a` (`243.015-T`, `source_stash_id: 657E396F`): Apply Explicit Enumerated `--lean` `tools:` Allowlists, `STE-Pro-Max` `>= 35%` Prose Diet, `657E396F` Route Sync & `154E1312`/`9B349077` Hooks Across Pipeline Agents, Workflow Skills & Core Reviewers

* **Execution Posture**: `characterization-first` (`batch-homogeneity:mechanical`, `size: M`, `complexity: low`, `harness-surface:none`).
* **Dependencies**: `blocks` on `243.014-T` (`U4.1c`).
* **Files Affected (`23` non-Go files `<= 25` — zero `.go` or `.schema.json` files)**:
  * `templates/agents/_orchestrator.agent.md.tmpl` & `.github/agents/_orchestrator.agent.md`
  * `templates/agents/_stage.agent.md.tmpl` & `.github/agents/_stage.agent.md`
  * `templates/agents/_ship.agent.md.tmpl` & `.github/agents/_ship.agent.md`
  * `templates/agents/adversarial-review.agent.md.tmpl` & `.github/agents/subagents/adversarial-review.agent.md`
  * `templates/skills/build-feature/SKILL.md.tmpl` & `.github/skills/build-feature/SKILL.md`
  * `templates/skills/review/SKILL.md.tmpl` & `.github/skills/review/SKILL.md`
  * `templates/skills/pr-lifecycle/SKILL.md.tmpl` & `.github/skills/pr-lifecycle/SKILL.md`
  * `templates/agents/review/constitution-reviewer.agent.md.tmpl` & `.github/agents/subagents/constitution-reviewer.agent.md`
  * `templates/agents/review/scope-boundary-auditor.agent.md.tmpl` & `.github/agents/subagents/scope-boundary-auditor.agent.md`
  * `templates/agents/review/evidence-consistency-reviewer.agent.md.tmpl` & `.github/agents/subagents/evidence-consistency-reviewer.agent.md`
  * `templates/agents/review/schema-cli-docs-coupling-reviewer.agent.md.tmpl` & `.github/agents/subagents/schema-cli-docs-coupling-reviewer.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * **Explicit Enumerated `--lean` `tools:` Allowlists (`P1-5` + `activation_test.go` Single-Line Parity)**:
    * Keep `tools:` as a **single-line comma-separated scalar** on `_orchestrator`, `_stage`, and `_ship`, preserving `{{BACKLOG_TOOLS_GUARDED}}` in `.tmpl` and the exact `checkpoint.BacklogitToolDeclarations()` list in `.github/agents/{_orchestrator,_stage,_ship}.agent.md` (`FD7DA424` dogfood-vs-consumer parity; Stage/Ship verb boundaries enforced by `P-010` + `RC-01`).
    * Replace bare `vscode` and `execute` group wildcards (and any `search/*` shorthand) with **explicit enumerated tool allowlists** across both `.tmpl` and `.md`:
      * `_Orchestrator`: `read/readFile, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages, agent/runSubagent, execute/runInTerminal, {{BACKLOG_TOOLS_GUARDED}}, todo`.
      * `_Stage`: `read/readFile, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages, edit/createDirectory, edit/createFile, edit/editFiles, agent/runSubagent, execute/runInTerminal, gsd/review_record-result, gsd/review_recover-recording, {{BACKLOG_TOOLS_GUARDED}}, todo`.
      * `_Ship`: `read/readFile, read/problems, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages, edit/createDirectory, edit/createFile, edit/editFiles, edit/rename, agent/runSubagent, execute/runInTerminal, execute/getTerminalOutput, execute/sendToTerminal, execute/killTerminal, execute/runTests, gsd/review_record-result, gsd/review_recover-recording, {{BACKLOG_TOOLS_GUARDED}}, todo`.
      * `adversarial-review`: `read/readFile, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages, agent/runSubagent` (rewriting Phases 6–7, Output, and Quality Criteria so callers execute `gsd review escape-prompt`, pass `escape_checks` in, and persist/apply returned proposals).
      * `evidence-consistency-reviewer`: `read/readFile, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages, execute/runInTerminal` (`git show HEAD:`/`git grep`, zero `edit/*`).
      * `constitution-reviewer`, `scope-boundary-auditor`, and `schema-cli-docs-coupling-reviewer`: `read/readFile, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages` (`zero edit/*`, `zero execute/*`).
  * **Complete `657E396F` Route Sync**: Update `_orchestrator` (`templates/agents/_orchestrator.agent.md.tmpl:567-568` + mirror) and `_stage` to `gemini-4-carbon`/`google`/`medium`, `_ship` and `evidence-consistency-reviewer` to `mai-code-2`/`microsoft`/`high`, `adversarial-review` (`reasoning_effort: "high"`, `anchor_review_family: "gpt-6.2-sol"`, `Reviewer-B: mai-code-2`, `Reviewer-C: gemini-4-carbon`), and `constitution-reviewer` / `scope-boundary-auditor` / `schema-cli-docs-coupling-reviewer` (`reasoning_effort: "high"`).
  * **Relaxed `STE-Pro-Max` `>= 35%` Prose Diet & Pinned Slice Anchors (`P1-7`)**: Compress `_orchestrator` (`<= 10,200t`), `_stage` (`<= 10,200t`), `_ship` (`<= 23,500t`), and `adversarial-review` (`<= 2,500t`) while preserving: (1) `_stage`'s `stageBlockStart = "**size-composition read-back gate ("` through `"\n6. **Record"` and literal `` `features.sizing: true` (the same ``, (2) `review/SKILL.md(.tmpl)` fence-inclusive zero-`{{...}}` outside `manifest.VariablesUsed` (use single-brace `{prev_sha}`) + exact `2`-occurrence `Python Reviewer` full-file render parity, (3) `pr-lifecycle/SKILL.md(.tmpl)` `* **` + `` `combined` `` + `**`, `* **` + `` `split` `` + `**`, and `"Shape diagnostics with"` slice anchors + byte-exact `Step 3c` / `Step 6b` / `Stage-Handback Rule` / `Operation Substrate Invocation Contract`, and (4) standalone unnested `{{#TOOL_SCOPE backlog-md}}` / `{{/TOOL_SCOPE}}` lines.
  * **Wire `154E1312` & `9B349077` Workflow Hooks**: Wire `gsd workflow pre-pr --shipment {shipment_id} --linux-ci --format toon` into `_ship` Step 3 and `pr-lifecycle` before `gh pr create --draft`; wire caller-executed `gsd review escape-prompt --since {prev_sha} --max-tokens 150 --format toon` into `build-feature`, `_ship`, and `review`; wire `gsd review harvest-pr <pr> --format toon` into `pr-lifecycle`; refresh LF SHA-256 checksums in `.gsd/harness-manifest.yaml`.
* **Verification**: `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/... ./internal/checkpoint/...`.

---

#### Unit `U4.2b` (`243.016-T`): Apply Read-Only `--lean` `tools:` Allowlists, Complete `657E396F` Tier-1/Tier-2 Route Sync & STE Compression Across Remaining `10` Subagent Pairs + `auto-mergeinstall` & `auto-tune`

* **Execution Posture**: `characterization-first` (`batch-homogeneity:mechanical`, `size: M`, `complexity: low`, `harness-surface:none`).
* **Dependencies**: `blocks` on `243.015-T` (`U4.2a`).
* **Files Affected (`23` non-Go files `<= 25` — zero `.go` or `.schema.json` files)**:
  * `templates/agents/review/architecture-strategist.agent.md.tmpl` & `.github/agents/subagents/architecture-strategist.agent.md`
  * `templates/agents/review/technology-reviewer.agent.md.tmpl` & `.github/agents/subagents/python-reviewer.agent.md`
  * `templates/agents/review/security-reviewer.agent.md.tmpl` & `.github/agents/subagents/security-reviewer.agent.md`
  * `templates/agents/review/security-lens-reviewer.agent.md.tmpl` & `.github/agents/subagents/security-lens-reviewer.agent.md`
  * `templates/agents/review/agent-native-parity-reviewer.agent.md.tmpl` & `.github/agents/subagents/agent-native-parity-reviewer.agent.md`
  * `templates/agents/review/template-integrity-reviewer.agent.md.tmpl` & `.github/agents/subagents/template-integrity-reviewer.agent.md`
  * `templates/agents/review/concurrency-reviewer.agent.md.tmpl` & `.github/agents/subagents/concurrency-reviewer.agent.md`
  * `templates/agents/review/correctness-reviewer.agent.md.tmpl` & `.github/agents/subagents/correctness-reviewer.agent.md`
  * `templates/agents/review/maintainability-reviewer.agent.md.tmpl` & `.github/agents/subagents/maintainability-reviewer.agent.md`
  * `templates/agents/research/learnings-researcher.agent.md.tmpl` & `.github/agents/subagents/learnings-researcher.agent.md`
  * `.github/agents/auto-mergeinstall.agent.md` & `.github/agents/auto-tune.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Prune `tools:` frontmatter on all `10` remaining review/research persona pairs to the exact enumerated read-only allowlist `read/readFile, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages` (**zero** `edit/*`, **zero** `execute/*`, zero wildcards, and zero mutation MCP tools) and apply Relaxed STE prose tightening.
  * Synchronize `reasoning_effort: "xhigh" -> "high"` across all `8` Tier-1 subagent mirrors in this batch (`architecture-strategist`, `python-reviewer`, `agent-native-parity-reviewer`, `template-integrity-reviewer`, `concurrency-reviewer`, `correctness-reviewer`, `maintainability-reviewer`, `learnings-researcher`), and synchronize Tier-2 `claude-sonnet-5.5`/`anthropic` -> `mai-code-2`/`microsoft` (`reasoning_effort: "high"`) on `security-reviewer`, `security-lens-reviewer`, `.github/agents/auto-mergeinstall.agent.md`, and `.github/agents/auto-tune.agent.md` (`657E396F`); refresh LF SHA-256 checksums in `.gsd/harness-manifest.yaml`.
* **Verification**: `go test -count=1 ./internal/verifyworkspace/... ./internal/frontmatter/...`.

---

### Wave 9: End-to-End Wave 4 Contract Verification (`AC10`)

#### Unit `U4.6` (`243.017-T`): Add `AC10` `TestStaticPromptTokenBudgetAndPrefixStability` & Wave 4 Surface Contract Suite (`internal/verifyworkspace`)

* **Execution Posture**: `test-first` (`1` test-only file, `size: S`, `complexity: low`, `harness-surface:none`).
* **Dependencies**: `blocks` on `243.013-T` (`U4.1`), `243.014-T` (`U4.1c`), `243.015-T` (`U4.2a`), and `243.016-T` (`U4.2b`).
* **Files Affected (`1` file)**:
  * `internal/verifyworkspace/wave4_prompt_diet_and_surfaces_contract_test.go`
* **Changes**:
  * Implement `TestStaticPromptTokenBudgetAndPrefixStability` (`AC10`) + companion contract tests with both positive repository checks and temp-copy negative mutation subtests:
    1. **Static Token Budget (`>= 35%` `U4.2` Reduction)**: Measures `outputshape.EstimateTokens` across the `18` `U4.2` `.github/agents/**` mirrors (`3` pipeline + `15` `subagents/*.agent.md`; pre-Wave-4 measured baseline: `84,435` tokens) and enforces `total <= 54,882` tokens (`>= 35.0%` reduction), per-file ceilings (`_ship <= 24,500t`, `_orchestrator <= 10,600t`, `_stage <= 10,600t`, `adversarial-review <= 2,520t`), and cold `applyTo: '**'` instruction total ceiling (`<= 56,177t`).
    2. **Prefix-Cache Stability (`Cache.bridge_prefix_stable`)**: Verifies zero volatile per-turn/per-session timestamp, random UUID, or live PID/SHA placeholders in `.github/agents/**` and `.github/instructions/**`, plus `0ms` `CAPABILITY_HEALTH:` / `capability-health-cache.json` `DEGRADED` skip clauses in `agent-engram`, `kbdb`, and `capability-pack-enforcement`.
    3. **Explicit Enumerated `--lean` Tool Allowlists, Recursive Subagent Frontmatter & Complete `657E396F` Route Sync**: Recursively walks all `20` `.github/agents/**/*.agent.md` files (including all `15` `.github/agents/subagents/*.agent.md` files) via `frontmatter.ParseFrontmatter` + `frontmatter.CheckAgent` (`ProfileTierRouted`); asserts **exact enumerated role allowlists** across templates and mirrors (zero bare `vscode`/`execute`/`search/*` wildcards, zero `edit/*` on `_orchestrator` + all `15` subagents, zero `execute/*` on `adversarial-review` + the `13` non-terminal leaf subagents with `execute/runInTerminal` permitted solely on `evidence-consistency-reviewer`, zero `execute/runTests` on `_stage`), zero `gemini-4-argon`, `gpt-6.1-sol`, `gemini-4-hydrogen`, `claude-sonnet-5.5`, or `reasoning_effort: "xhigh"` across `templates/{agents,instructions}/**`, `.github/{agents,instructions}/**`, and `harness-manifest.yaml` `variables_used`, and `VerifyWorkspaceMap` (with `stubBacklogitEngineProbe`) `0` blockers + `0` Wave-4 regression warnings (`COST_AMPLIFICATION_WARN`, `schema-contract-*`, `removed-capability-pack`, `unsafe-installed-artifact`).
    4. **`testdrive` (`4`-Pack Exactness & Live Install), `154E1312` & `9B349077` Wiring**: Pins exact `4`-pack bijection (`agent-engram`, `backlogit`, `kbdb`, `testdrive` with all 8 schema keys and `default_in_preset: []`), runs a live-registry `deploy.RunInstall(..., Packs: "testdrive")` + `VerifyWorkspaceMap` integration check, and asserts `{{TESTDRIVE_BINARY_PATH}}` in `install-harness/SKILL.md` + `harness-manifest.yaml`, `gsd_validator_evidence` in `runtime-verification`, `gsd workflow pre-pr` `--linux-ci` in `_ship` + `pr-lifecycle`, and `gsd review harvest-pr` + `escape-prompt` (`<= 150` tokens) across `build-feature`, `review`, `pr-lifecycle`, `copilot-code-review.instructions.md`, and `.github/copilot-review-instructions.md`.
* **Verification**: `go test -count=1 ./internal/verifyworkspace/... -run "TestStaticPromptTokenBudgetAndPrefixStability|TestLeanAgentToolFrontmatterProfiles|TestColdInstructionApplyTo|TestTestdriveCapabilityPack|TestPREscapeLoopAndPrePRLinuxCI"`.

---

## Dependency Graph

```mermaid
graph LR
  subgraph W1["Wave 1 (Foundation)"]
    T1["243.001-T (U4.0a: Schemas 1.6.0/1.2.0)"]
    T2["243.002-T (U4.4a: preprci Core - 154E1312)"]
    T3["243.003-T (U4.5a: reviewescape Core - 9B349077)"]
    T4["243.004-T (U4.3c: docs - E547CB70)"]
  end
  subgraph W2["Wave 2 (Prerequisite & Domain)"]
    T18["243.018-T (U4.0d: atomicwrite + activate.go - 82469288)"]
    T19["243.019-T (U4.0e: startupscript Darwin Alias - F470BE58)"]
    T5["243.005-T (U4.0b: schemacontracts + testgraph)"]
    T7["243.007-T (U4.4b: golang Adapter - CC5A1C6C)"]
    T8["243.008-T (U4.5b: RC-01 Detector)"]
  end
  subgraph W3["Wave 3 (Gates, Verifier & deploy)"]
    T6["243.006-T (U4.1b: deploy 1.6.0 + testdrive)"]
    T9["243.009-T (U4.3a: SkillC + topology)"]
    T10["243.010-T (U4.0c: verifyworkspace)"]
  end
  subgraph W4["Wave 4 (CLI)"]
    T11["243.011-T (U4.4c: workflow_cmd.go)"]
    T12["243.012-T (U4.5c: review_cmd.go + cli.go)"]
  end
  subgraph W5["Wave 5 (Instructions/Pack/Skills)"]
    T13["243.013-T (U4.1: 23 Non-Go Files)"]
  end
  subgraph W6["Wave 6 (Installer/Governance)"]
    T14["243.014-T (U4.1c: 7 Non-Go Files)"]
  end
  subgraph W7["Wave 7 (Pipeline Agents & Core Reviewers)"]
    T15["243.015-T (U4.2a: 23 Non-Go Files - 657E396F)"]
  end
  subgraph W8["Wave 8 (Remaining Subagents + Global Agents)"]
    T16["243.016-T (U4.2b: 23 Non-Go Files)"]
  end
  subgraph W9["Wave 9 (AC10 Contract Suite)"]
    T17["243.017-T (U4.6: wave4 Contract Tests)"]
  end

  T1 --> T18
  T1 --> T19
  T1 --> T5
  T18 --> T5
  T1 --> T6
  T18 --> T6
  T5 --> T6
  T2 --> T7
  T3 --> T8
  T5 --> T9
  T5 --> T10
  T7 --> T11
  T9 --> T11
  T10 --> T11
  T3 --> T12
  T8 --> T12
  T9 --> T12
  T6 --> T13
  T10 --> T13
  T11 --> T13
  T12 --> T13
  T19 --> T13
  T13 --> T14
  T14 --> T15
  T15 --> T16
  T13 --> T17
  T14 --> T17
  T15 --> T17
  T16 --> T17
```

---

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — publishes additive `schemas/harness-config/1.6.0.schema.json`, `schemas/harness-manifest/1.2.0.schema.json`, `schemas/workspace-profile/1.2.0.schema.json`, `gsd review {harvest-pr,escape-prompt,graduate}`, `gsd gate skillc-evidence`, `gsd workflow pre-pr --linux-ci`, and `RC-01` detector.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — enforces explicit enumerated `--lean` agent `tools:` frontmatter allowlists, executes hardened isolated WSL2/Docker subprocesses in `preprci`, verifies authorship + closed-template anti-injection in `reviewescape`, and validates `.bin/testdrive` containment in `deploy`.
* **migration, backfill, destructive data/config action, or irreversible step**: **absent** — `1.3.0`/`1.4.0`/`1.5.0`/`1.1.0` configs/manifests/profiles remain `"current"` without forced migration; `testdrive` has `default_in_preset: []`.
* **external integration, operator checkpoint, or external dependency**: **present** — integrates optional `.bin/testdrive(.exe)`, optional WSL2/Docker Linux runtime probes, and `gh api graphql` PR-escape harvesting.
* **high runtime, rollout, or rollback risk**: **present** — compresses `18` `.github/agents/**` templates/mirrors (`>= 35%` token reduction) checked by `verifyworkspace` parity suites.

Requires plan hardening: yes

## Plan Hardening (`P-006`)

### 1. Institutional Learnings Mapping (`11` Unique `compound_refs` Mapped `1:1`)

1. `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` -> `U4.0a`/`U4.0b` publish new `1.6.0` and `1.2.0` schema files and assert SHA-256 byte-immutability on published `1.3.0`, `1.4.0`, `1.5.0`, and `1.1.0` snapshots while keeping `CurrentVersion` at `1.3.0`/`1.1.0` with additive-sibling `"current"` status.
2. `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` -> `U4.1`, `U4.1c`, `U4.2a`, `U4.2b` compute `.gsd/harness-manifest.yaml` SHA-256 digests strictly over raw LF bytes (`git cat-file -p :<path>`), never PowerShell `>` redirects, and `U4.4b` checks `gofmt` over committed `HEAD:<file>` LF blobs.
3. `docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md` -> `U4.1`, `U4.2a`, `U4.2b` keep `{{#TOOL_SCOPE backlog-md}}` and `{{OMIT_IF_UNCONFIGURED}}` markers intact on standalone unnested lines and re-render `.github/` mirrors atomically.
4. `docs/compound/2026-05-05-agent-tool-list-completeness.md` -> `U4.2a`/`U4.2b` keep `edit/createFile`+`edit/editFiles` on `_Stage` (`docs/` artifacts) and `_Ship`, delegate `adversarial-review` report/remediation writes to its caller, and strip `edit/*` across `_Orchestrator` and all `15` `.github/agents/subagents/*.agent.md` files without contradictory prose.
5. `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` -> `U4.5a`/`U4.5b` ground `gsd review harvest-pr`, `<= 150t` `escape-prompt`, and `RC-01` directly in `RC-1..RC-12`.
6. `docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md` -> `U4.5a` harvests both GraphQL `reviewThreads` AND non-threaded review-body `Previously missed`/`Suppressed comments` + `Copilot-Review-Body-Disposition` markers.
7. `docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md` -> `U4.3a` (`SkillC` + entry+variable-scoped manifest digest) and `U4.5b` (`RC-01`) validate ancestor `head_sha` + entry+variable-scoped `owned_paths_digest` rather than invalidating prior receipts or forcing self-referential SHA rewrites.
8. `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` -> `U4.1b`, `U4.3a`, `U4.4a`, `U4.4b`, `U4.5a` enforce Go 1.24-compatible `ops.ExecFixedArgv`, `ops.ResolveContainedPath`, `ops.ReadContainedReviewFile` + `ops.ParseBoundedJSON`, `ops.AtomicWriteFile`, `16 MiB` bounded buffers, and `utf8.Valid` prechecks.
9. `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md` -> `U4.4a` pins host `TEMP`/`TMP`/`TMPDIR`/`GOTMPDIR`/`GOLANGCI_LINT_CACHE` inside `.gsd/runtime/tmp/` (and extracts directly into `.gsd/runtime/tmp/gsd-ci-check-*` on native Linux, plus a temporary `HEAD`-pinned Git clone for ambient `pipeline-topology`) while pinning `GIT_CEILING_DIRECTORIES` to each temp directory.
10. `docs/compound/2026-08-21-ast-based-structural-regression-guards-beat-line-regex.md` -> `U4.5b` (`RC-01`) and `U4.6` (`AC10`) use structural YAML/frontmatter and heading-sliced section parsers rather than brittle line-number regexes.
11. `docs/compound/2026-10-10-read-full-stash-text-for-holds-before-eligibility-or-claim.md` -> Full-text inspection of `F4078D0A` confirmed its active `HOLD` clause, keeping `F4078D0A` untouched while implementing `154E1312`.

### 2. Security-Focused 3-Threat Model & Pre-Mortem Safeguards (`FM-W4-1`..`FM-W4-6`)

* **Threat 1 (Highest Impact — CLI Option Injection, Symlink Tar Escape, Unhardened Containers, or Untrusted `.bin/testdrive` Execution)**:
  * *Safeguard (`FM-W4-1`)*: Anchor `wsl_distro` (`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`) and `docker_image` (`^[A-Za-z0-9][A-Za-z0-9._:/@-]{0,199}$`) to leading alphanumeric chars (rejecting `-`); allowlist `{"git", "go", "golangci-lint", "wsl", "wsl.exe", "docker", "gsd"}` in `ops.ExecFixedArgv` (zero `markdownlint` `.cmd`/`#!` shims); pre-scan `git archive` tar headers in Go `archive/tar` rejecting symlinks/hardlinks/devices/`..` before `mkdir -m 0700` + `tar --no-same-owner --no-same-permissions --force-local -xf`; harden Docker with `--cap-drop=ALL --security-opt=no-new-privileges --pids-limit=512 --` + `defer docker rm -f`; pin `+auto`-free `GOTOOLCHAIN=go<linterBuiltVersion>` via `go version -m`; and probe `.bin/testdrive` in `deploy.go` only after `ops.ResolveContainedPath` + `os.Lstat` symlink refusal + `git ls-files --error-unmatch` refusal.
* **Threat 2 (Most Subtle — Stored Indirect Prompt Injection or Credential Leakage via `reviewescape` & `preprci` Logs)**:
  * *Safeguard (`FM-W4-2`)*: `HarvestPREscapes` requires verified `IsCopilotAuthor` + `TrustedDispositionPermissions`, stores SHA-256 observation IDs with **zero** raw PR comment bodies, and `SelectEscapePrompt` renders prompt text at selection time strictly from a closed Go template map via `ReadEscapeIndex`; `preprci` strips all `*_TOKEN`/`*_KEY`/`*_SECRET`/`*_PASSWORD`/`AWS_*`/`AZURE_*`/`GITHUB_*`/`GH_*`/`WSLENV` vars from child envs and scrubs JWT/SAS/Slack/npm/PyPI + `shipmentclose.Redact` patterns before `outputshape.Shape`.
* **Threat 3 (Most Likely — Privilege Bypass via Tool Wildcards, Sequential Manifest Receipt Invalidation, or STE Predicate Drift)**:
  * *Safeguard (`FM-W4-3`..`FM-W4-6`)*: Replace all `vscode`/`execute`/`search/*` wildcards with explicit enumerated sub-tool allowlists (`zero edit/*` across `_orchestrator` and all `15` `subagents/*.agent.md`; `zero execute/*` across `adversarial-review` and `13` leaf subagents); compute entry+`variables_used`-scoped `.gsd/harness-manifest.yaml` digests in `gates.ComputeOwnedPathsDigest` + full-manifest verification in `workflow pre-pr` + pre-persist `CandidateTaskReceipt` validation in `SkillC`; sequence `U4.1b` (`deploy`) and `U4.0c` (`verifyworkspace`) in Wave 3 ahead of Wave 5 `U4.1`; and preserve all pinned `*_contract_test.go` / `activation_test.go` slice anchors.

### 3. Strict-Safety `ProposedAction` / `ActionRisk` / `ActionResult` Ledger

| ID | `summary` | `targets` | `change_kind` | `ActionRisk` | `approval_required` | `rollback` | `ActionResult` |
|---|---|---|---|---|---|---|---|
| `PA-W4-1` | Publish additive `1.6.0`/`1.2.0` schemas, single `schemacontracts` version authority + Option 1 `testgraph` `schemas/**` direct-edge scoping, Windows atomic destination-asset replace/vacate hardening (`82469288`), cross-platform Windows Git Bash Darwin alias fixture hardening (`F470BE58`), and contained `.bin/testdrive` detection + `1.6.0` scaffolding in `deploy` & `verifyworkspace` | `schemas/**`, `internal/{ops,startupscript,schemacontracts,testgraph,deploy,verifyworkspace}/**` | `schema-and-pack-execution-surface` | `high` | `yes (satisfied by DARK_MODE_ACTIVE Wave 4 U4.3 + operator 82469288 & F470BE58 authorizations + merge_approval_pre_authorized: true; refuses Git-tracked/symlinked .bin/testdrive)` | Two-parent `--merge` revert (`P-009`) | `planned` |
| `PA-W4-2` | Implement pre-persist `SkillC` evidence gate, entry+variable-scoped manifest digest, hardened `os.OpenRoot` override audit, and `topology.go` `1.6.0` delegation | `internal/gates/{skillc_evidence*,topology.go}`, `internal/cli/{workflow_cmd.go,cli.go}` | `gate-contract-addition` | `high` | `yes (satisfied by DARK_MODE_ACTIVE Wave 4 scope + merge_approval_pre_authorized: true and P-014/P-018 gates)` | Two-parent `--merge` revert (`P-009`) | `planned` |
| `PA-W4-3` | Implement backend-neutral `internal/preprci` (`GuestRunner`, `archive/tar` guard, hardened Docker/`0700` WSL2, stripped env) + `golang` adapter + `+auto`-free `GOTOOLCHAIN` (`154E1312`, `CC5A1C6C`) | `internal/preprci/**`, `internal/cli/workflow_cmd.go` | `pre-pr-ci-runner` | `high` | `yes (satisfied by operator 154E1312 Wave 4 intake + DARK_MODE_ACTIVE scope)` | Pass `--no-linux-ci` emergency flag or two-parent `--merge` revert | `planned` |
| `PA-W4-4` | Implement authorship-verified zero-raw-prose `internal/reviewescape` (`gsd review harvest-pr / escape-prompt / graduate`) and read-only `<5s` `RC-01` detector (`9B349077`) | `internal/reviewescape/**`, `internal/detectors/rc/**`, `internal/cli/{review_cmd.go,cli.go}` | `external-graphql-and-prompt-preinjection` | `high` | `yes (satisfied by operator 9B349077 Wave 4 intake + DARK_MODE_ACTIVE scope; selection-time closed-template rendering eliminates prompt injection)` | Two-parent `--merge` revert (`P-009`) | `planned` |
| `PA-W4-5` | Narrow cold `applyTo`, wire `CAPABILITY_HEALTH:` `0ms` skip, apply explicit enumerated `--lean` `tools:` + `>= 35%` STE prose diet, sync all `657E396F` routes, sync `install-harness`/`testdrive`, and catalog `E547CB70` | `templates/**`, `.github/**`, `AGENTS.md`, `docs/{reference-library,capability-packs}.md`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/wave4_*_test.go` | `template-mirror-and-manifest-sync` | `high` | `yes (satisfied by DARK_MODE_ACTIVE Wave 4 scope + merge_approval_pre_authorized: true + verify-workspace & P-018 gates)` | Two-parent `--merge` revert (`P-009`) | `planned` |

### 4. Review-Gate Capability Risks & Marker Contract (`P-012`)

* **Expected Plan-Review Dispatch Mode**: `TOOL_OK: reviewer-subagent-dispatch` -> `dispatch_mode: multi-agent` across all `7` personas (`Architecture Strategist` on `anchor_review: gpt-6.2-sol`, `Security Lens Reviewer`, `Agent-Native Parity Reviewer`, `Constitution Reviewer`, `Scope Boundary Auditor`, `Python Reviewer` Go 1.24 rubric, and `Template Integrity Reviewer`), recorded in place via `gsd op review record-result --in-place` (`MaxPlanReviewPasses = 2`).
* **Degraded Fallback Rule**: Log `TOOL_DEGRADED` and record `same-model-declared-degradation` or `single-agent-declared-degradation` if subagent/model dispatch degrades; never silently fall back (`P-012`).

---

## Runtime Verification and Closure

| Unit(s) | Runtime Surfaces Changed | Required Runtime Verification Before Closure | Operational Closure Expectations (`docs/closure/`) |
|---|---|---|---|
| `U4.0a`, `U4.0d`, `U4.0e`, `U4.0b`, `U4.1b`, `U4.0c`, `U4.1`, `U4.1c`, `U4.3c` | Additive `1.6.0`/`1.2.0` schemas, Windows atomic destination-asset replace/vacate (`82469288`), Windows Git Bash Darwin alias acceptance (`F470BE58`), `capability-pack-registry.yaml` (`testdrive`), `deploy` `--packs all`/`testdrive`, cold `applyTo`, `CAPABILITY_HEALTH:` `0ms` skip, `docs/` catalogs | Run `gsd verify-workspace --workspace . --gsd-home . --json` (`0` blockers, `0` Wave-4 regression warnings), native Windows `go test -count=1 ./internal/ops/... ./internal/deploy/... ./internal/startupscript/...` (`0` `Access is denied` or `darwin_alias_semantics` failures), and `gsd install` tests (`Preset: "full"` `3` packs at `1.3.0`; `--packs testdrive` and `--packs all` `4` packs at `1.6.0`) | Healthy signal: `4,129t` cold backlogit SQL/YAML instructions excluded from non-backlog turns; Windows `activate`/`install`/`update` and `darwin_alias_semantics` pass cleanly; `1.3.0`/`1.4.0`/`1.5.0`/`1.1.0` schema SHA-256 digests unchanged |
| `U4.2a`, `U4.2b`, `U4.6` | `.github/agents/**`, `templates/agents/**`, `.gsd/harness-manifest.yaml` | Run `gsd tokenize` over `.github/agents/**` proving `18` `U4.2` mirrors `<= 54,882t` (`>= 35%` reduction from `84,435t`), `gsd tokenomics --format toon`, and `AC10` `TestStaticPromptTokenBudgetAndPrefixStability` | Healthy signal: `>= 35%` static agent token reduction, `0` `edit/*` on `_Orchestrator` + `15` subagents, `0` stale `gemini-4-argon`/`gpt-6.1-sol`/`gemini-4-hydrogen`/`claude-sonnet-5.5`/`xhigh` tokens |
| `U4.4a`, `U4.4b`, `U4.3a`, `U4.4c` | `gsd gate skillc-evidence`, `gsd workflow task-finish`, `gsd workflow pre-pr --linux-ci` (`golang` adapter + `CC5A1C6C`) | Dogfood `gsd workflow pre-pr --shipment 250-S --linux-ci --format toon` live before opening Draft PR (verifying sequential manifest receipts preserved, `GOOS=linux` cross-compile, `HEAD:<file>` `gofmt`, `HEAD`-pinned candidate-`gsd` ambient topology without `GSD_SESSION_ID`, `+auto`-free `GOTOOLCHAIN` `golangci-lint`, and clean-`HEAD` WSL2/Docker classification) | Healthy signal: catches Linux/markdownlint/topology/`golangci-lint` issues locally before Draft PR push |
| `U4.5a`, `U4.5b`, `U4.5c` | `gsd review {harvest-pr,escape-prompt,graduate}`, `gsd gate pre-review` (`RC-01`) | Run `gsd review escape-prompt --files internal/gates/skillc_evidence.go,.github/agents/_ship.agent.md --max-tokens 150 --format toon`, `gsd review harvest-pr` over PR fixture, `gsd review graduate` preview + `--apply`, and `gsd gate pre-review --base main --fail-on-findings --format toon` (`<5s`, `0` findings) | Final Wave 4 single-branch closure (`250-S-243-F-closure.md`) retiring all `8` manifest-bound stash entries (`947C9FD0`, `E547CB70`, `154E1312`, `9B349077`, `CC5A1C6C`, `657E396F`, `82469288`, `F470BE58`) while keeping `F4078D0A` (`HOLD`) untouched |

## Plan Review

Review pass 1: **PASS** (plan revision 4). See `docs/reviews/2026-11-27-wave4-u40e-windows-darwin-alias-addendum-plan-review.md`.
