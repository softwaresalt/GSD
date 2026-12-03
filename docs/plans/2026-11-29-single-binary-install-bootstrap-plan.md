---
plan_id: "single-binary-install-bootstrap"
revision: 5
plan_revision: 5
title: "Single-Binary Customer gsd install Bootstrap, .bin/ Capability-Pack Provisioning, v1.13.0+ Floor Supportability, and TUI-Ready Engine"
doc_type: "plan"
source: "docs/product-specs/2026-11-29-single-binary-install-bootstrap-intent.md"
date: "2026-11-29"
created_at: "2026-11-29T22:56:00Z"
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
stash_entries:
  - "13A813D4"
  - "4B6FFB62"
  - "8FE6855A"
  - "F40B724D"
compound_refs:
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-10-28-powershell-linux-containment-ci-counts-legacy-variable-seeding.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md"
  - "docs/compound/2026-08-18-p015-cascade-classifier-override-deviation.md"
  - "docs/compound/2026-08-12-windows-stale-process-exe-old-detection.md"
  - "docs/compound/2026-08-08-shell-pipeline-exit-status-masking-in-version-probes.md"
  - "docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md"
review_manifest: docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md"
  - "review attempt 3: PASS (plan revision 3) -\u003e docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md"
  - "review attempt 4: PASS (plan revision 4) -\u003e docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md"
  - "review attempt 5: PASS (plan revision 5) -\u003e docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md"
---

# Implementation Plan: Single-Binary Customer `gsd install` Bootstrap, `.bin/` Capability-Pack Provisioning, `v1.13.0+` Baseline Supportability & TUI-Ready Engine

## Problem Frame

In a clean customer environment (no local GSD repository checkout, no pre-staged `.bin/`, and no global `~/.gsd/` state), an operator downloading a single `gsd` release binary (`gsd-windows-amd64.exe`, `gsd-linux-amd64`, or `gsd-darwin-arm64`) and running `gsd install --workspace <dir>` hits five concrete gaps across `internal/deploy`, `internal/version`, `internal/bundle`, `internal/cli`, `internal/verifyworkspace`, and `internal/gates`:

1. **Missing single-binary asset bootstrap, lookup-miss ambiguity & `.gsd/` vs `.bin/` split**: `deploy.RunInstall` (`internal/deploy/deploy.go`) relies on `ResolveInstallHomeE` -> `version.HomeE()` (`internal/version/version.go`, which returns `"."` on miss and leaks the build host's source path via `runtime.Caller(0)`) and accepts unvalidated `bundle.Open(dir)` directory results or returns raw `--home`/`GSD_HOME` strings on open error, activates runtime artifacts into `<workspace>/.gsd/` rather than `<workspace>/.bin/`, defaults `deploy.RunUpdate` (`--workspace .` without `--target-dir`) to `<workspace>/.gsd/`, probes `.gsd/` rather than `.bin/` across `HomeE`, `bundle.Open`, `PAR-01`, and `verify-workspace`, and builds cross-OS binaries in `.github/workflows/release.yml` without `-trimpath`.
2. **Advisory-only capability-pack preflight**: `deploy.RunInstall` detects `backlogit`, `engram`, and `kbdb` on `PATH` as `REPORT ONLY` (`needs-install (deferred)`) instead of provisioning verified release binaries into `<workspace>/.bin/` from declarative registry metadata (`templates/packs/capability-pack-registry.yaml`, `schemas/capability-pack-registry.schema.json`) with a parity-tested compiled fallback for pre-bundle planning.
3. **Brittle exact-minor `"1.13"` engine lock**: `internal/gates/engine_registry.go` (`VerifiedCascadeEngineMinorLines = []string{"1.13"}` and `BacklogitEngineCompatibilityRegistry`), `internal/gates/engine_registry_test.go:738`, `internal/shipmentclose/shipmentclose_test.go:377`, `.gsd/config.yaml`, `templates/policies/workflow-policies.md.tmpl` (`.github/policies/workflow-policies.md`), and `templates/skills/shipment-reconcile/SKILL.md.tmpl` (`.github/skills/shipment-reconcile/SKILL.md`) hardcode exact minor `"1.13"`, rejecting compatible same-major `1.x` releases (`1.14.0`, `1.15.0`) as `UNVERIFIED`.
4. **Incomplete runnable workspace surfaces & dogfood `.github/` leakage**: `deploy.RunInstall` scaffolds only `.gsd/config.yaml` and `.gsd/*` `.gitignore` entries; it does not write `.bin/` / root `/.env*` ignore rules ahead of binary/secret creation, does not render create-only `.env.local`, `start.ps1`, `start.sh`, or non-destructive `<workspace>/.mcp.json`, and defaults `--register` to `"copilot-cli"`, where `internal/cli/cli.go` (`copyFromBundleOrTree` / `copyTree`) copies all 20 dogfood `.github/agents/*.md` and 36 `.github/skills/*/SKILL.md` files into consumer environments while discarding write errors instead of seeding only the 8 universal installer/tuner bootstrap files into `<workspace>/.github/`.
5. **Monolithic CLI-bound install flow**: `deploy.RunInstall` interleaves filesystem discovery, `bufio.Reader` prompting, planning, network/disk mutation, and `fmt.Fprintf` console formatting in one function rather than exposing a headless 3-stage pipeline (`InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan`) where `BootstrapPlan` is the sole execution authority ready for future TUI integration (Stash `3D6FA629` and `47971057`).

Origin specification: `docs/product-specs/2026-11-29-single-binary-install-bootstrap-intent.md`.

---

## Requirements Trace

| Requirement / Acceptance Check | Summary | Implementation Units |
|---|---|---|
| **R1 / AC1, AC2, AC3** | Fail-closed bundle lookup miss (`bundle.Open` / `HomeE` / `GIT_CEILING_DIRECTORIES`), auto-fetch SHA-256-verified `gsd-assets-v<ver>.zip` + verified executable when missing (unless `--offline`), activate runtime into `<workspace>/.bin/`, default `gsd update --workspace` to `<workspace>/.bin/`, prioritize `.bin/` ahead of `.gsd/` across `HomeE`/`bundle.Open`/`ResolveInstallHomeE`/`PAR-01`/`verify-workspace`, and remove `runtime.Caller(0)` from production `version.HomeE()` | `U4`, `U5`, `U6`, `U7`, `U8` |
| **R2 / AC4** | Harden `.github/workflows/release.yml` (drop unused `id-token: write`, add `-trimpath` to cross-OS `go build` invocations, pass `VERSION` via `env:`, and run isolated `--offline --home` bootstrap + no-`--home` self-discovery smoke check) | `U12` |
| **R3 / AC2, AC5** | Declarative `runtime_distribution` schema + registry metadata + parity-tested compiled fallback catalog and stdlib provisioner installing `backlogit` (`1.13.0+`), `engram` (`0.3.0-rc.1+`, preferring stable `>= 0.3.0`), and `kbdb` (`0.3.1+`, `kbdb-*` then `graphtor-docs-*` -> `.bin/kbdb(.exe)`) into `<workspace>/.bin/` with `git ls-files` tracked-binary refusal, mandatory SHA-256 + header verification, Windows `.exe.old` move-aside, `>= baseline` retention, `--offline`, and `--skip-pack-binaries` | `U1`, `U2`, `U6`, `U8`, `U9` |
| **R4 / AC6** | Replace exact `"1.13"` matching with `"1.13+"` (`>= 1.13.0, < 2.0.0` same-major released SemVer floor) across `engine_registry.go`, `engine_registry_test.go`, `shipmentclose_test.go`, policy/reconcile/config templates & mirrors, `.gsd/config.yaml`, `.gsd/harness-manifest.yaml`, compatibility/verification docs, and `2026-09-29` compound runbook while preserving exact, `min_version`/`min_cascade_version`, and empty-slice `[]` overrides (with virgin pre-`WORK_STARTED` verbatim-RED-to-GREEN execution in `U18` superseding `U17` / `U3` while keeping archived `244.003-T` and `244.017-T` untouched) | `U3`, `U13`, `U14`, `U15`, `U17`, `U18` |
| **R5 / AC7, AC8, AC9** | Harden `LoadEnvLocal`; write `.gitignore` (`.bin/`, `/.env`, `/.env.*`, `!/.env.example`, `.gsd/backups/`, `.gsd/*`, removing obsolete `tools/mcp/*` rules) first; render create-only `.env.local` (`0600`), `start.ps1`/`start.sh` (preserving custom tails), and non-destructive `.mcp.json` (`x-kbdb-managed: true`, accepting `./.bin/gsd` in `TestOperationSubstrateActivationContract`, and consolidating dogfood workspace MCP runtime from `tools/mcp` to `.bin/mcp` across `.mcp.json`, `start.ps1`, `internal/startupscript/*_test.go`, and `.gsd/harness-manifest.yaml`); default `--register` to `workspace` across `install` & `update` seeding only the 8 universal `.github/` bootstrap files; enforce workspace-contained `vscode` & `setup-*` universal allowlist + checked UTC `Z` backups | `U5`, `U7`, `U8`, `U10`, `U13`, `U14`, `U15`, `U16` |
| **R6 / AC10** | Factor `internal/deploy` into `InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan` (`BootstrapPlan` as sole execution authority, zero raw operator content in JSON reports, structured JSON on failure exits) with `ChecklistPrompter` and `InstallObserver` interfaces and zero new third-party dependencies in `go.mod` | `U7`, `U8`, `U11` |

---

## Implementation Units (`18` Width-Isolated Tasks Across `9` Waves)

Every behavioral Go task (`U3`..`U11`, `U17`, `U18`) owns `1–3` files (`<= 3` under `ART-02`), carries `harness-surface:harness-architect`, and leaves `go test ./...` green and hermetic at its commit boundary. Homogeneous template/mirror (`U13`, `10` files), documentation (`U15`, `7` files), and dogfood `.bin/mcp` consolidation (`U16`, `8` non-production config/script/deletion/`*_test.go` files) tasks carry `batch-homogeneity:mechanical` and `complexity: low`. Zero tasks mix production Go source with JSON schemas, templates/mirrors, CI workflows, or documentation.

### U1 (244.001-T): Extend capability-pack-registry.schema.json with optional runtime_distribution contract

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:none`
* **Execution posture**: additive schema contract definition (`jsonschema` Go positive/negative fixture assertions run in `U9` `packbins_test.go` to preserve strict schema-vs-Go width isolation)
* **Files affected** (1):
  * `schemas/capability-pack-registry.schema.json`
* **Changes**:
  * Add optional `runtime_distribution` object property under `#/definitions/pack` (`additionalProperties: false`; keep `schema_version` `const: "1.0.0"` additive, matching `243.001-T` for this non-`SchemaContracts` catalog schema).
  * Define required fields inside `runtime_distribution`: `repo` (`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`), `binary_name` (`^[a-z0-9][a-z0-9_-]*$`), `min_supported_version` (SemVer pattern), `baseline_tag` (`^v[0-9]+\.[0-9]+\.[0-9]+`), `archive_format` (`enum: ["raw", "zip", "tar.gz"]`), `asset_patterns` (`additionalProperties: false`, platform keys `darwin/amd64`, `darwin/arm64`, `linux/amd64`, `linux/arm64`, `windows/amd64`, `windows/arm64` mapping to `minItems: 1` string arrays), and `baseline_sha256` (mapping asset filename -> `^[0-9a-f]{64}$`).
  * Define optional `archive_binary_candidates` (`minItems: 1` array of clean executable stem names, e.g. `["kbdb", "graphtor-docs"]`).
* **Verification**:
  * Validate `schemas/capability-pack-registry.schema.json` syntax and validate `templates/packs/capability-pack-registry.yaml` against it (`go test ./internal/jsonschema/... ./internal/verifyworkspace/...`).

### U2 (244.002-T): Populate capability-pack-registry.yaml with verified runtime_distribution metadata

* **Depends on**: `U1` (`244.001-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:none`
* **Execution posture**: catalog data population & schema verification
* **Files affected** (1):
  * `templates/packs/capability-pack-registry.yaml`
* **Changes**:
  * Add `runtime_distribution` to `backlogit` (`repo: "softwaresalt/backlogit"`, `binary_name: "backlogit"`, `min_supported_version: "1.13.0"`, `baseline_tag: "v1.13.0"`, `archive_format: "raw"`, platform `backlogit-{darwin,linux,windows}-{amd64,arm64}(.exe)` patterns, and verified `v1.13.0` 64-hex `baseline_sha256` map: `darwin-amd64` `bdd5503fa5ed320f703938118b1d84a74cc0049aa44d8195bee942f631150bab`, `darwin-arm64` `e2de482fe4e2bd88d50a41a397221ef1eee0edc84b9d4e8a0936b95baf31a5e8`, `linux-amd64` `b79c9e5fa7eaf0ab1d74b4bef1fc902c21cbf4333cf45d0e043151388dc2f6c9`, `linux-arm64` `48a36e172c3aaa907a870ce912fd846d0ac16bb0d157eaa5073667743a659878`, `windows-amd64.exe` `62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0`, `windows-arm64.exe` `b340d59f0d188daa67d1370979154d36c7f5dbaf35a1b48cbdd3700a1f133209`).
  * Add `runtime_distribution` to `agent-engram` (`repo: "softwaresalt/agent-engram"`, `binary_name: "engram"`, `min_supported_version: "0.3.0-rc.1"`, `baseline_tag: "v0.3.0-rc.1"`, `archive_format: "tar.gz"` with `.zip` auto-detected on Windows asset suffix, `archive_binary_candidates: ["engram"]`, platform patterns for `darwin/arm64`, `linux/amd64`, `windows/amd64`, and verified `v0.3.0-rc.1` `baseline_sha256` map: `aarch64-apple-darwin.tar.gz` `03805de09126c86b0f433ecbc57e207473b3ac1699cbfc7ceddd2e9b1748a817`, `x86_64-pc-windows-msvc.zip` `324bc50060646c8eaba2097b2e5019807c19b8ef3d37fe4e0581de9b04357710`, `x86_64-unknown-linux-gnu.tar.gz` `ea6cf5fd16a7a265afa12d6b5ac9992d58f9fd772d1243ec1afc5915188730fb`).
  * Add `runtime_distribution` to `kbdb` (`repo: "softwaresalt/kbdb"`, `binary_name: "kbdb"`, `min_supported_version: "0.3.1"`, `baseline_tag: "v0.3.1"`, `archive_format: "tar.gz"` with `.zip` on Windows, `archive_binary_candidates: ["kbdb", "graphtor-docs"]`, ordered `asset_patterns` trying `kbdb-{tag}-{rust_target}.*` first then `graphtor-docs-{tag}-{rust_target}.*`, and verified `v0.3.1` `baseline_sha256` map: `aarch64-apple-darwin.tar.gz` `2388161ae8359c50dc5ae1a9010dbfed7ad7d31e15889543ac94083d745b0eaf`, `x86_64-apple-darwin.tar.gz` `c635a628bc4a3c19c96e9feaa050326ea3f9154a768482d48f3674036dbb4a12`, `x86_64-pc-windows-msvc.zip` `d7105b24d8b0817faae6f9a5f3926d11de99527fdbde4d603a338d06266b946f`, `x86_64-unknown-linux-gnu.tar.gz` `08701d61e3cce1f63ac2eef64446c1095b8b4746b3078bc331d9060fc1c97267`).
  * Leave `testdrive` untouched (preserving its exact 8 keys required by `TestTestdriveCapabilityPack`).
* **Verification**:
  * `go test ./internal/verifyworkspace/... -run "TestSupportedCapabilityPacksMatchRegistry|TestTestdriveCapabilityPack"`

### U3 (244.003-T): Implement same-major 1.13+ SemVer floor supportability in internal/gates/engine_registry.go

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/gates/engine_registry.go`
  * `internal/gates/engine_registry_test.go`
  * `internal/shipmentclose/shipmentclose_test.go`
* **Changes**:
  * Define `MinBacklogitVersion = "1.13.0"` and update `VerifiedCascadeEngineMinorLines = []string{"1.13+"}` and every entry's `VerifiedMinorLines` in `BacklogitEngineCompatibilityRegistry` to `[]string{"1.13+"}`.
  * Introduce `matchesEngineLineSpec(releasedVersion, minorLine string, specs []string) bool`:
    * Keep `releasedMinorLine(version)` strict (`^v?(\d+)\.(\d+)\.(\d+)$`) so prereleases (`1.13.0-rc1`, `1.14.0-rc1`), `+dirty`, and `-N-gSHA` pseudo builds are rejected before spec evaluation.
    * Exact `"<major>.<minor>"` token (e.g. `"1.13"`, `"1.14"`): matches `minorLine == token` (preserving exact-minor operator pins).
    * Same-major floor `"<major>.<minor>+"` token (e.g. `"1.13+"`) and `">=<major>.<minor>.<patch>"` token (e.g. `">=1.13.0"`): match a released `X.Y.Z` build **if and only if** its major version equals `<major>` (`X == 1`) AND `bundle.CompareSemver(normVer, floorVer) >= 0` (`>= 1.13.0` and `< 2.0.0`, per `docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md` so unseen breaking major version `2.0.0` fails closed to `UNVERIFIED` / `SAFE_CLOSE` unless a `2.x` floor is explicitly verified and listed).
    * Support optional `min_version` and `min_cascade_version` scalar string fields in `decodeEngineCompatibilityLayer` (valid released `X.Y.Z` SemVer only, atomic per-layer decoding preserving independent flat/nested/registry layer isolation and alias-cycle rejection) with deterministic same-layer precedence: an explicit sequence on `verified_cascade_minor_lines` / `verified_minor_lines` (including an empty restriction `[]`) ALWAYS takes precedence over `min_cascade_version` / `min_version` in the same layer; `min_cascade_version` / `min_version` applies only when the corresponding list field is omitted/null in that layer, normalizing `"X.Y.Z"` to `">=X.Y.Z"` (same-major floor).
  * Update `internal/gates/engine_registry_test.go` and `internal/shipmentclose/shipmentclose_test.go:377`: verify `1.13.0`, `v1.13.2`, `1.14.0`, and `1.15.0` return `VERIFIED` on built-in `"1.13+"`; `1.12.0`, `2.0.0`, `1.13.0-rc1`, `1.14.0-rc1`, `1.13.0+dirty`, and `v1.13.0-829-ga623b0af` return `UNVERIFIED` (`ExitSafeCloseSelected` in `shipmentclose_test.go`); explicit `["1.13"]` rejects `1.14.0`; and explicit `[]` beats `min_version: "1.13.0"` in the same layer.
* **Verification**:
  * `go test ./internal/gates/... ./internal/shipmentclose/...`

### U4 (244.004-T): Centralize .bin-first archive resolution, return empty HomeE on miss, honor GIT_CEILING_DIRECTORIES & remove runtime.Caller(0)

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/bundle/bundle.go`
  * `internal/version/version.go`
  * `internal/version/version_test.go`
* **Changes**:
  * In `internal/bundle/bundle.go`:
    * Export `ResolveWorkspaceArchiveForVersion(dir, wantVersion string) (string, error)` checking `ResolveArchiveForVersion(dir, wantVersion)` first, then `<dir>/.bin` (rejecting symlink, Windows reparse point, or non-directory `.bin` with `%w` `ops.ErrPathEscape` and propagating any invalid/mismatched `.bin/runtime-manifest.json` or `ErrActivationRecoveryRequired` fail-closed without falling back to `.gsd`), then `<dir>/.gsd` (with the same symlink/reparse `%w` `ops.ErrPathEscape` check).
    * In `bundle.Open(sourcePath)`: wrap all symlink/reparse refusals with `%w` (`ops.ErrPathEscape`), check unpacked `templates/` + `schemas/` first, then delegate directory archive lookup to `ResolveWorkspaceArchiveForVersion(abs, "")`, and preserve the existing directory-backed `&Bundle{sourcePath: abs, isZip: false}` fallback when neither archive sub-directory exists so existing low-level directory-bundle callers (`bundle_test.go` `newFixtureDirBundle` and `verifyworkspace/skillrefs_test.go`) remain 100% green at Wave 1 while `HomeE()` and `ResolveInstallHomeE` (`U7`) enforce `isGSDHome` / `ValidateCompleteness` / version-matched archive validation.
  * In `internal/version/version.go`:
    * Delegate `resolveArchiveCandidate(dir)` to `bundle.ResolveWorkspaceArchiveForVersion(dir, Version)`. When `GSD_HOME` is explicitly set to a directory, require either a valid `Version`-matched archive or `isGSDHome(env)` (failing closed with an error rather than returning an unvalidated directory).
    * Honor `GIT_CEILING_DIRECTORIES` in `HomeE()`'s `cwd` ancestor walk (canonicalizing deepest existing ancestors to handle Windows 8.3 short paths and matching exact path components per `2026-10-05` & `2026-10-06`) so in-repo `.proof-scratch/<shipment>/tmp` test directories never walk up into the enclosing GSD checkout.
    * Remove the `runtime.Caller(0)` block from `HomeE()` and return `"", nil` (instead of `"."`) when no valid archive or `isGSDHome` directory is found.
  * Add unit tests in `internal/version/version_test.go` proving `.bin/` priority over `.gsd/`, refusal to fall back from corrupt/symlinked `.bin/` to `.gsd/`, `HomeE() == ""` on miss, invalid `GSD_HOME` directory error propagation, `GIT_CEILING_DIRECTORIES` boundary stop (including Windows 8.3 paths), and absence of `runtime.Caller(0)` leakage.
* **Verification**:
  * `go test ./internal/bundle/... ./internal/version/... ./internal/verifyworkspace/...`

### U5 (244.005-T): Align PAR-01, verify-workspace .bin/backlogit probe & POSIX ./.bin/gsd substrate contract test

* **Depends on**: `U4` (`244.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/detectors/par/par01.go`
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/operation_substrate_contract_test.go`
* **Changes**:
  * In `internal/detectors/par/par01.go`: update workspace bundle lookup to use `bundle.ResolveWorkspaceArchiveForVersion` so `<workspace>/.bin` takes precedence ahead of `<workspace>/.gsd`.
  * In `internal/verifyworkspace/verify.go`: update `backlogit_engine_compatibility` binary resolution to honor explicit `GSD_BACKLOGIT_BIN` first, then probe contained `<targetWorkspace>/.bin/backlogit(.exe)` (verifying regular file, non-symlink/reparse, and not git-tracked) before falling back to `PATH`, so `verify-workspace` immediately after `gsd install` probes the workspace's own `.bin/backlogit`.
  * In `internal/verifyworkspace/operation_substrate_contract_test.go` (`TestOperationSubstrateActivationContract`): accept POSIX `"./.bin/gsd"` alongside `"gsd"` and `"./.bin/gsd.exe"` for `mcpServers.gsd.command`.
* **Verification**:
  * `go test ./internal/detectors/... ./internal/verifyworkspace/...`

### U6 (244.006-T): Harden activate.go Windows reparse checks & add shared .exe.old sidecar replacement helper

* **Depends on**: `U4` (`244.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (2):
  * `internal/deploy/activate.go`
  * `internal/deploy/activate_test.go`
* **Changes**:
  * Add `backlogroot.IsSymlinkOrReparsePoint` checks (wrapping `ops.ErrPathEscape`) to `AcquireRuntimeActivationLock` and `ensureSafeStagingRoot` in `internal/deploy/activate.go`.
  * Implement and test `ActivateSidecarBinaryLocked(binDir, binaryName, stagedExePath string) (replacedWhileInUse bool, err error)` in `activate.go` (reusing `activate.go`'s Windows move-aside `<binary>.exe -> <binary>.exe.old` + `ops.RenameFileReplaceAtomic` + rollback-on-failure mechanics under `binDir`'s activation lock per `docs/compound/2026-08-12-windows-stale-process-exe-old-detection.md`) so `U9` (`packbins.go`) upgrades `< min_supported_version` executables safely on Windows even when an MCP daemon holds `<binary>.exe` open, surfacing `RestartRequired: true` when move-aside was used.
* **Verification**:
  * `go test ./internal/deploy/... -run "TestRuntimeActivation|TestActivateSidecarBinary"`

### U7 (244.007-T): Implement single-binary GSD .bin/ bootstrap, LoadEnvLocal hardening, .gitignore pre-write & RunUpdate .bin/ default

* **Depends on**: `U6` (`244.006-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/deploy.go`
  * `internal/deploy/deploy_test.go`
  * `internal/deploy/deploy_windows_live_test.go`
* **Changes**:
  * Extend `InstallOptions` with `Offline bool`, `SkipPackBinaries bool`, `ReleaseURL string`, `PackReleaseBaseURL string`, and `PackAuthToken string` (test-only loopback token); extend `UpdateOptions` with `Offline bool`; add `"workspace"` to `validateRegister`; export `UniversalBootstrapFiles` listing the exact 8 `.github/` paths (`.github/agents/auto-mergeinstall.agent.md`, `.github/agents/auto-tune.agent.md`, `.github/skills/workspace-discovery/SKILL.md`, `.github/skills/install-harness/SKILL.md`, `.github/skills/tune-harness/SKILL.md`, `.github/skills/verify-harness/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.github/prompts/tune-harness.prompt.md`); and resolve a single `AcquisitionPolicy` (`AllowNetwork: !opts.Offline`, `ProvisionPacks: !opts.SkipPackBinaries`) shared across normal `gsd install`, legacy `--bootstrap` (treated as a compatibility alias for the unified bootstrap path rather than a separate `RunUpdate` side-door), and `RunUpdate` (`UpdateOptions.Offline`).
  * Harden `LoadEnvLocal(wsAbs)`: verify `<ws>` and `<ws>/.env.local` via `ops.ResolveContainedPath` + `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` before reading, refuse git-tracked `.env.local` (`git ls-files --error-unmatch -- .env.local` via `ChildGitEnv()`), fold key names with `strings.ToUpper(name)`, and reject process/transport/execution override keys and prefixes (`GSD_*`, `PATH`, `PATHEXT`, `HTTP_PROXY`, `HTTPS_PROXY`, `ALL_PROXY`, `NO_PROXY`, `SSL_CERT_FILE`, `SSL_CERT_DIR`, `LD_*`, `DYLD_*`, `GODEBUG`, `GIT_*`, `HOME`, `USERPROFILE`, `COPILOT_HOME`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GITHUB_TOKEN`, `GH_TOKEN`).
  * Enforce a single version-aware lookup contract in `ResolveInstallHomeE(explicitHome, workspace)`:
    * Include `errors.Is(err, ops.ErrPathEscape)` in `isRuntimePolicyError` so any policy/containment/version-mismatch error halts lookup immediately.
    * When an explicit override (`explicitHome` or `GSD_HOME`) is set: validate direct `.zip` via `bundle.ValidateDirectArchiveForVersion(cand, version.Version)`, directory archive via `bundle.ResolveWorkspaceArchiveForVersion(cand, version.Version)`, or unpacked source tree via `bundle.Open(cand)` with `!b.IsZip()` AND `bundle.ValidateCompleteness(b) == nil`; **any** invalid/bare/wrong-version explicit override returns an error (never returning the unvalidated path string and never falling through to remote download).
    * When both `explicitHome` and `GSD_HOME` are empty: check **only** `bundle.ResolveWorkspaceArchiveForVersion(workspace, version.Version)` (`<ws>/.bin` then `<ws>/.gsd`, version-matched to `version.Version`) and `bundle.ResolveArchiveForVersion` on `exeDir`/`exeDir/data` of `os.Executable()` (never walking external `cwd` ancestors outside `<workspace>` or `~/.gsd`), returning `"", nil` as the sole implicit-miss state.
    * Unless self-installing in the GSD source checkout (`isGSDHome(wsAbs)`), ALWAYS activate `<workspace>/.bin/gsd(.exe)`, `gsd-assets-v<ver>.zip`, `gsd-assets.zip`, and `runtime-manifest.json` (synthesizing `stagedZip` via `bundle.BuildZip(resolvedHome, stagedZip)` when an explicit unpacked `HomePath: repoRoot` was supplied, as in `deploy_test.go:196` and `TestTestdriveCapabilityPack`).
  * Single-binary release bootstrap (`ctx context.Context` threaded into `downloadFile` and tag/asset fetchers): on implicit miss (`resolvedHome == ""`), fail closed (`ExitBootstrap`, zero HTTP calls) if `!policy.AllowNetwork`; otherwise download `SHA256SUMS` + `gsd-assets-v<ver>.zip` from `buildImmutableTagAssetBaseURL(releaseURL, "v"+normVer)` into `<ws>/.bin/staging/`, verify `gsd-assets-v<ver>.zip` against `SHA256SUMS`, reuse `os.Executable()` **only** when its SHA-256 equals `sums[platformReleaseAssetName()]` AND `ValidateExecutableHeader` succeeds (`!matchesSHA256 || !validHeader` downloads the platform binary from the same tag URL and verifies its `SHA256SUMS` digest + header), validate `bundle.ValidateCompleteness`, and activate in `<ws>/.bin/`.
  * Expand `EnsureWorkspaceRuntimeIgnoreRules` (checking `backlogroot.IsSymlinkOrReparsePoint`) with `.bin/`, `/.env`, `/.env.*`, `!/.env.example`, and `.gsd/backups/` alongside `.gsd/*` runtime rules, executing **before** binary activation or file writes.
  * Switch `RunUpdate` default `TargetDir` to `<ws>/.bin`, default `RunUpdate.Register` to `"workspace"` when `Workspace != ""` (and `"none"` when `Workspace == ""`), update `wsForReg` to recognize both `".bin"` and `".gsd"`, enforce workspace-contained `COPILOT_HOME`/`CLAUDE_CONFIG_DIR`/`CODEX_HOME` in `withWorkspaceRegistrationEnv`, and return non-nil structured `InstallReport` / `UpdateReport` (`Status: "failed"`, `ExitCode`, `Phase`, `Error`) on all error exits.
  * Update `deploy_test.go` (setting `SkipPackBinaries: true` on **all** non-network pack-selecting test fixtures including `Preset: "full"`, `Packs: "all"`, and explicit-pack fixtures at lines `216`, `232`, and `265`, plus adding tests for single-binary `httptest` fetch, `--offline` + `--bootstrap --offline` zero-request refusal, bare/wrong-version `--home` refusal, and case-folded `LoadEnvLocal` denylist) and `deploy_windows_live_test.go` (`<ws>/.bin` target).
* **Verification**:
  * `go test ./internal/deploy/...`

### U8 (244.008-T): Wire CLI install flags, enforce --register workspace/vscode containment, harden setup-* & keep cli_test.go hermetic

* **Depends on**: `U5` (`244.005-T`), `U7` (`244.007-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (2):
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
* **Changes**:
  * Sequenced ahead of `U9` (`packbins.go`) so `cli_test.go:280` passes `--skip-pack-binaries` before default pack provisioning is enabled in `RunInstall`, keeping `gsd test-graph run` 100% hermetic at every wave.
  * In `internal/cli/cli.go`:
    * Parse `--offline`, `--skip-pack-binaries`, and `--release-url <url>` in `runInstall` (and `--offline` in `runUpdate`); update top-level `Usage`, `InstallUsage`, and `UpdateUsage` help strings to advertise `--register workspace|vscode|copilot-cli|claude|codex|none`, `--offline`, `--skip-pack-binaries`, and `--release-url`; pre-scan `args` for `--json` so CLI flag-parse errors and `--interactive --json` preflight rejections also emit structured failed JSON payloads on `stdout`; change `runInstall` default `Register` to `"workspace"` and `runUpdate` default `Register` to `""` (deferring to `RunUpdate`'s `"workspace"` when `--workspace` is set vs `"none"` when omitted).
    * Forward `rest` (`args []string`) in `RunWith` (`cli.go:495-503`) into standalone `runSetup{VSCode,CopilotCLI,Claude,Codex}` (parsing `--force`/`--help` and failing closed on unknown flags), and bind workspace/force context into `RegisterFn` closures; handle `case "workspace":` without duplicate overwrite passes; for `--register vscode` inside workspace-scoped `install`/`update`, write workspace-contained `<ws>/.vscode/settings.json` pointing to `.github/{agents,skills,prompts}` (never mutating OS-global user settings and never joining `.github/...` onto a `.zip` path; standalone `gsd setup-vscode` refuses `.zip` paths cleanly).
    * Harden `copyFromBundleOrTree` and `copyTree` to return `error` (propagating non-zero exit codes on any read/mkdir/backup/write error per Principle I), enforce `deploy.UniversalBootstrapFiles` across **both** the `bundle.Open` zip branch and `copyTree` directory fallback, check `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` + `ops.AtomicWriteFile`, and require `--force` (writing checked UTC `Z` backups under `<ws>/.gsd/backups/` when workspace-contained or `<dst>.<UTC>.bak` for standalone global `setup-*`) before overwriting existing files.
  * Add tests in `internal/cli/cli_test.go` covering `--offline`, `--skip-pack-binaries`, `--release-url`, `--json` structured error output, `--interactive --json` rejection, default `--register workspace`, workspace-contained `--register vscode`, and `setup-*` universal allowlist + non-clobber/error propagation.
* **Verification**:
  * `go test ./internal/cli/... ./cmd/gsd/...`

### U9 (244.009-T): Implement capability-pack binary provisioner (packbins.go) with parity-tested compiled catalog fallback

* **Depends on**: `U2` (`244.002-T`), `U7` (`244.007-T`), `U8` (`244.008-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/packbins.go`
  * `internal/deploy/packbins_test.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * Provide a compiled fallback pack catalog in `internal/deploy/packbins.go` (guarded by `packbins_test.go` asserting 1:1 deep equality with `templates/packs/capability-pack-registry.yaml` AND validating positive/negative fixtures against `schemas/capability-pack-registry.schema.json` via `internal/jsonschema`) so `loadPackRegistry("")` resolves `default_in_preset`, `runtime_distribution`, and pack validation identically before bundle download and in `--dry-run`.
  * Implement `ProvisionSelectedPackBinaries(ctx context.Context, ...)` in `packbins.go` and wire into `deploy.go` (including updating `detectPack` for `<ws>/.bin/<pack>` and legacy `<ws>/.kbdb/bin/kbdb`):
    * **Contained, git-untracked version probe**: validate `<ws>/.bin/<binary>(.exe)` (and legacy `<ws>/.kbdb/bin/kbdb`) via `ops.ResolveContainedPath` + `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` AND run `git ls-files --error-unmatch -- <candidate>` (`ChildGitEnv()`) **before** executing `--version`; if git-tracked, refuse immediately (`ExitBootstrap`: `tracked-binary refused`). Run `--version` via `ops.ExecFixedArgv` with `ctx` + 5s timeout, requiring `ExitCode == 0` (`2026-08-08`) before parsing SemVer and comparing via `bundle.CompareSemver(installedVer, dist.MinSupportedVersion)`:
      * `>= 0`: retain (`retain-present`, never downgrade, zero HTTP requests).
      * `< 0` or absent: if `SkipPackBinaries` -> skip cleanly; else if `Offline` -> fail closed (`ExitBootstrap`, zero HTTP requests); else download and provision.
    * **Release resolution & strict token scoping**: query GitHub Releases API preferring stable releases `>= min_supported_version` over prereleases (so `agent-engram` uses `v0.3.0-rc.1` today and automatically prefers `v0.3.0+` once tagged), falling back to `dist.BaselineTag` on 403/429 rate-limit or older `/releases/latest`. Attach ambient `GITHUB_TOKEN`/`GH_TOKEN` **strictly** when `Scheme == "https" && Host == "api.github.com"` (using `opts.PackAuthToken` only for loopback `httptest` tests), and strip `Authorization` in `CheckRedirect` whenever `Scheme` or `Host` (including port) differs from the initial request.
    * **Authoritative SHA-256 verification**: whenever `selectedTag == dist.BaselineTag` on the default release origin and `dist.BaselineSHA256[assetName]` is defined, require downloaded bytes to match `dist.BaselineSHA256[assetName]` (and cross-check `SHA256SUMS` / API `digest` when present); for newer `> baseline_tag` releases, require `SHA256SUMS` or GitHub Release API `digest: "sha256:<64hex>"` (cross-checking both when both exist). Fail closed on missing or mismatched digest.
    * **Safe Go stdlib extraction & Windows-safe activation**: stage inside `<ws>/.bin/staging/<op-id>/` under `AcquireRuntimeActivationLock`; wrap `*gzip.Reader` in `io.LimitReader(gz, (512<<20)+1)` and candidate file reads in `io.LimitReader(rc, (256<<20)+1)` with `maxArchiveEntries = 64`; skip clean directory entries (`tar.TypeDir` / `IsDir()`) after rejecting `..`, leading `/`/`\`, and `:`, while failing closed on symlinks, hardlinks, devices, FIFOs, and irregular modes; select matching binary from `dist.ArchiveBinaryCandidates` (`kbdb` then `graphtor-docs` -> `.bin/kbdb(.exe)`); verify `ValidateExecutableHeader`; and activate via `ActivateSidecarBinaryLocked` (`U6`), recording `RestartRequired` in `ProvisionedBinaryReport`. Never download KBDB HuggingFace embedding weights.
* **Verification**:
  * `go test ./internal/deploy/... ./internal/cli/...`

### U10 (244.010-T): Scaffold create-only .env.local, Go-rendered start.{ps1,sh}, non-destructive .mcp.json & 8-file .github/ bootstrap seed

* **Depends on**: `U9` (`244.009-T`)
* **Cadence**: `per_task_full`
* **Wave**: `6`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/scaffold_surfaces.go`
  * `internal/deploy/scaffold_surfaces_test.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * Reject control characters (`\r`, `\n`, `\x00`) in `PROJECT_NAME` and `WORKSPACE_ROOT` before rendering templates, and enforce `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` on every ancestor and target path.
  * **Create-only `.env.local` (`0o600`)**: render from `templates/scripts/.env.local.tmpl` (`{{PROJECT_NAME}}`, `{{WORKSPACE_ROOT}}`, and `{{KBDB_ENV_BLOCK}}` emitting a leading blank line, `#` comment, and uncommented `KBDB_EMBED_MODEL_DIR=<filepath.Join(wsAbs, ".kbdb", "models", "all-MiniLM-L6-v2")>` when `kbdb` is selected, or `""` when unselected) **only** when `os.Lstat` reports `fs.ErrNotExist`. Never overwrite `.env.local` even under `--force` (guard exact `0o600` / `0o755` permission-bit assertions in `scaffold_surfaces_test.go` with `runtime.GOOS != "windows"`).
  * **Native Go `start.ps1` (`0o644`) & `start.sh` (`0o755`, LF-only) rendering**: read existing `.gsd/config.yaml` `ai_tools.copilot_cli.{exe_path,args}` (rejecting `\r`, `\n`, `\x00`, `"`, `$`, and `` ` `` in `exe_path` and single-quote-escaping `args` matching `verifyworkspace` `powershellQuotedList`/`posixQuotedList`, or probing contained untracked non-symlink `<ws>/.bin/copilot(.exe)` before defaulting to `"copilot"` / empty args); format `{{ENABLED_SIDECARS_PS1}}` as comma-separated quoted strings (`"backlogit", "engram", "kbdb"`) and `{{ENABLED_SIDECARS_SH}}` as space-separated quoted strings (`"backlogit" "engram" "kbdb"`); preserve custom tails on disk for both `"customized"` and `"known-legacy"` classifications (`startupscript.ClassifyStartupScript`), and when `isGSDHome(wsAbs)` is true (dogfood checkout), preserve existing custom dogfood `start.{ps1,sh}` scripts intact rather than replacing their `.bin/mcp` preflight checks with a consumer template; and write checked UTC `Z` backups under `<ws>/.gsd/backups/` before `--force` updates.
  * **Non-destructive `<ws>/.mcp.json` create/merge**: refuse symlink/reparse or malformed JSON fail-closed; preserve unrelated top-level keys and user `mcpServers` entries; upsert `mcpServers.gsd` (`type: "stdio"`, `command: "./.bin/gsd.exe"` on Windows or `"./.bin/gsd"` on POSIX, `args: ["mcp"]`, `env: {"GSD_MCP_DEFAULT_FORMAT": "toon"}`, `tools: ops.DefaultRegistry().ProjectionAllowlist()`); add `mcpServers.engram` (`type: "stdio"`, `command: "./.bin/engram(.exe)"`, `args: ["shim"]`, `tools: ["*"]`, preserving existing customized `engram` server unless `--force`) when `agent-engram` is selected and `mcpServers.kbdb` (`type: "stdio"`, `command: "./.bin/kbdb(.exe)"`, `args: ["serve", "--read-only"]`, `"x-kbdb-managed": true`, `tools: ["*"]`, preserving existing customized `kbdb` unless `--force` and migrating any `x-graphtor-managed` `graphtor-docs` entry) when `kbdb` is selected; **never** add `backlogit` to `.mcp.json`.
  * **8-file `.github/` universal bootstrap seed**: execute once per invocation via a single shared helper when `Register == "workspace"` (or `"vscode"`, ahead of `<ws>/.vscode/settings.json`), seeding missing files from `UniversalBootstrapFiles` into `<ws>/.github/`; on `--force`, write checked UTC `Z` backups under `<ws>/.gsd/backups/<UTC>/` (propagating any backup error fail-closed before overwrite); without `--force`, leave existing files untouched. Keep newly scaffolded `.gsd/config.yaml` clean (omitting redundant `verified_*_minor_lines` overrides so workspaces inherit `U3`'s `"1.13+"` built-in floor while preserving existing operator config on backup/non-force).
* **Verification**:
  * `go test ./internal/deploy/... ./internal/startupscript/... ./internal/verifyworkspace/... -run "Test|TestTestdriveCapabilityPack"`

### U11 (244.011-T): Factor internal/deploy into TUI-ready InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan engine

* **Depends on**: `U10` (`244.010-T`)
* **Cadence**: `per_task_full`
* **Wave**: `7`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/engine.go`
  * `internal/deploy/engine_test.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * Implement UI-agnostic Footstep Architecture stages in `internal/deploy/engine.go` (Go stdlib only — zero new dependencies in `go.mod` per Principle VI):
    * `InspectWorkspace(ctx context.Context, opts InstallOptions) (*WorkspaceInspection, int, error)`: read-only discovery using the bundle's `capability-pack-registry.yaml` when `resolvedHome != ""` (failing closed if a custom bundle omits required `runtime_distribution` for a selected provisionable pack when `!SkipPackBinaries`) or the parity-tested compiled catalog when `resolvedHome == ""`, recording only safe status/digest/byte-length metadata (NEVER storing raw `.env.local`, `.mcp.json` env, or custom `start.{ps1,sh}` tail content in structs per `2026-08-15-never-serialize-raw-operator-content-into-json-reports.md`).
    * `ChecklistPrompter` interface (`SelectPacks(ctx context.Context, inspection *WorkspaceInspection) ([]PackDetection, []string, error)`) with `StdinChecklistPrompter` and `NonInteractiveChecklistPrompter`; explicit `opts.Packs != ""` (`--packs`) remains authoritative for `SelectedPacks` while `ChecklistPrompter` drives interactive pack selection when `--packs` is omitted (preserving `deploy_test.go:190` parity).
    * `BuildBootstrapPlan(ctx context.Context, inspection *WorkspaceInspection, opts InstallOptions, prompter ChecklistPrompter) (*BootstrapPlan, int, error)`: produces an immutable, self-contained `BootstrapPlan` freezing `AcquisitionPolicy`, `SelectedPacks`, `PackChecklist`, effective `RuntimeDistribution` records per planned pack action, `Actions`, and `RegisterRunner` so `--dry-run --json` on a clean single-binary directory emits the exact same `selected_packs` and `planned_actions` as a live run and execution never re-selects packs or reinterprets a newly downloaded catalog.
    * `ExecuteBootstrapPlan(ctx context.Context, plan *BootstrapPlan, observer InstallObserver) (*InstallReport, int, error)`: takes `BootstrapPlan` as the **sole execution authority** (no duplicate `InstallOptions` parameter), re-verifying workspace containment and local binary state at execution time without expanding the approved action set, and emitting `InstallObserver` callbacks (`OnActionStart`, `OnActionComplete`).
  * Rewire `RunInstall` as a thin CLI adapter over `InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan`, and add `engine_test.go` covering custom mock `ChecklistPrompter`/`InstallObserver` TUI flows, clean single-binary `--dry-run --json` vs live action-list parity, custom-bundle missing-distribution handling, `ctx` cancellation, and synthetic-secret JSON non-leakage.
* **Verification**:
  * `go test ./internal/deploy/... ./internal/cli/...`

### U12 (244.012-T): Harden .github/workflows/release.yml with -trimpath, least-privilege permissions & self-discovery smoke check

* **Depends on**: `U8` (`244.008-T`), `U11` (`244.011-T`)
* **Cadence**: `per_task_full`
* **Wave**: `8`
* **Surface**: `harness-surface:none`
* **Execution posture**: CI/release workflow hardening
* **Files affected** (1):
  * `.github/workflows/release.yml`
* **Changes**:
  * Remove the unused `id-token: write` job permission so `release` declares only `contents: write` (`ci-security.instructions.md`), while preserving full 40-hex action SHA pins and `persist-credentials: false`.
  * Add `-trimpath` to all three cross-OS `go build` invocations (`linux/amd64`, `darwin/arm64`, `windows/amd64`).
  * Add post-build step `Smoke-verify built gsd-assets bundle and offline single-binary bootstrap` passing `VERSION: ${{ steps.version.outputs.version }}` via step `env:`:
    * Create `"$RUNNER_TEMP/smoke-bin"` and `"$RUNNER_TEMP/smoke-ws"` outside `$GITHUB_WORKSPACE`, copy `dist/gsd-linux-amd64` to `"$RUNNER_TEMP/smoke-bin/gsd"`, `unset GSD_HOME`, and `cd "$RUNNER_TEMP/smoke-ws"` with `HOME="$RUNNER_TEMP/smoke-home"` and `GIT_CEILING_DIRECTORIES="$RUNNER_TEMP"`.
    * Run `"$RUNNER_TEMP/smoke-bin/gsd" install --workspace "$RUNNER_TEMP/smoke-ws" --preset starter --register workspace --offline --home "$GITHUB_WORKSPACE/dist/gsd-assets-v$VERSION.zip"`.
    * Assert `.bin/gsd`, `.bin/gsd-assets-v$VERSION.zip`, `.bin/runtime-manifest.json`, `.env.local`, `start.sh`, `.mcp.json`, and `.github/agents/auto-mergeinstall.agent.md` exist, AND invoke `"$RUNNER_TEMP/smoke-ws/.bin/gsd" home` + `"$RUNNER_TEMP/smoke-ws/.bin/gsd" bundle list >/dev/null` from `"$RUNNER_TEMP/smoke-ws"` **without** `--gsd-home` (with `GSD_HOME` unset), asserting `"$RUNNER_TEMP/smoke-ws/.bin/gsd" home` resolves to `"$RUNNER_TEMP/smoke-ws/.bin/gsd-assets-v$VERSION.zip"`.
* **Verification**:
  * Workflow YAML validation + local execution of the smoke-check sequence (`go test ./internal/cli/... ./internal/deploy/...`).

### U13 (244.013-T): Synchronize 1.13+ same-major floor, config round-trip rules & .bin/ bundle paths across templates and mirrors

* **Depends on**: `U3` (`244.003-T`), `U11` (`244.011-T`), `U16` (`244.016-T`)
* **Cadence**: `per_task_full`
* **Wave**: `8`
* **Surface**: `harness-surface:none` (`batch-homogeneity:mechanical`, `complexity: low`)
* **Execution posture**: mechanical template-mirror & manifest checksum synchronization
* **Files affected** (10):
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl`
  * `.github/skills/shipment-reconcile/SKILL.md`
  * `templates/harness-config.yaml.tmpl`
  * `.github/skills/install-harness/SKILL.md`
  * `.github/skills/tune-harness/SKILL.md`
  * `.github/agents/auto-mergeinstall.agent.md`
  * `.github/agents/auto-tune.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Update `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md`: update token `"Verified engine-semantics lines: \`1.13+\`"` and all surrounding P-015 / `INV-4` / `INV-11` clauses (`exclusively on the 1.13 line`, `sole verified v1.13.0 / 5d47e8d line`) to state the same-major released SemVer floor `1.13+` (`>= 1.13.0` and `< 2.0.0` for released `X.Y.Z` builds anchored at `v1.13.0` / `5d47e8d`, while `< 1.13.0`, `>= 2.0.0`, and unreleased builds select `SAFE_CLOSE`), and append an Amendment Log row keeping `{{DATE}}` in `.tmpl` and `2026-11-29` in `.github/policies/workflow-policies.md`.
  * Update `templates/skills/shipment-reconcile/SKILL.md.tmpl` and `.github/skills/shipment-reconcile/SKILL.md` (Step 0(c) lines 794, 811–815 and `INV-4`/`INV-11` lines 2080–2087) from literal `X.Y` list membership / `sole verified` wording to the `1.13+` same-major released SemVer floor rule.
  * Update `templates/harness-config.yaml.tmpl`, `.github/skills/install-harness/SKILL.md` (Step 3.4 + lines 456, 546–576, 658, 1420–1461, 1647–1703), `.github/skills/tune-harness/SKILL.md` (line 1163), `.github/agents/auto-mergeinstall.agent.md` (Step 0 lines 48–50), and `.github/agents/auto-tune.agent.md` (Step 0 line 55) so: (1) `backlog.verified_cascade_minor_lines`, `backlog.verified_minor_lines`, `backlog.min_version`, `backlog.min_cascade_version`, and `backlog.engine_compatibility` round-trip intact across `/install-harness` and `/tune-harness`; (2) `<workspace>/.bin/gsd-assets-v<ver>.zip` and `<workspace>/.bin/runtime-manifest.json` are referenced ahead of legacy `.gsd/`; and (3) both `auto-mergeinstall` and `auto-tune` Step 0 direct operators to `gsd install --workspace <dir>`.
  * Refresh staged LF git-blob SHA-256 checksums (`git cat-file blob :<path>`) in `.gsd/harness-manifest.yaml` for all modified `.github/` artifacts in this unit AND for `start.ps1` (`git cat-file blob HEAD:start.ps1`, modified in prerequisite Wave 1 `U16` / `244.016-T`; kept in `U13` rather than `U16` so `U16`'s deleted `tools/mcp/*` paths use `workflow_cmd.go`'s non-manifest `MISSING`-blob digest branch instead of failing `gates.ComputeOwnedPathsDigest` `git show`).
* **Verification**:
  * `gsd verify-workspace --workspace .`, `go test ./internal/frontmatter/... ./internal/markdownlintscope/... ./internal/verifyworkspace/...`, and `gsd gate line-endings`.

### U14 (244.014-T): Update .gsd/config.yaml to 1.13+ floor and refresh .gsd/harness-manifest.yaml config checksum

* **Depends on**: `U3` (`244.003-T`), `U13` (`244.013-T`), `U16` (`244.016-T`)
* **Cadence**: `per_task_full`
* **Wave**: `9`
* **Surface**: `harness-surface:none`
* **Execution posture**: deterministic config + manifest checksum synchronization
* **Files affected** (2):
  * `.gsd/config.yaml`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * In `.gsd/config.yaml`: update `backlog.verified_cascade_minor_lines` and `backlog.verified_minor_lines` from `["1.13"]` to `["1.13+"]`.
  * Compute raw LF git-blob SHA-256 via subprocess (`git cat-file blob :.gsd/config.yaml`), update ONLY `config_hash` and the `.gsd/config.yaml` `artifacts` entry in `.gsd/harness-manifest.yaml`, and verify `U13`'s entry-scoped `gates.ComputeOwnedPathsDigest` receipt is identical before and after `U14`.
* **Verification**:
  * `gsd verify-workspace --workspace .` and `go test ./internal/gates/... ./internal/verifyworkspace/...`

### U15 (244.015-T): Align customer installation, compatibility, engine-verification & 2026-09-29 compound runbook docs

* **Depends on**: `U11` (`244.011-T`), `U13` (`244.013-T`)
* **Cadence**: `per_task_full`
* **Wave**: `9`
* **Surface**: `harness-surface:none` (`batch-homogeneity:mechanical`, `complexity: low`)
* **Execution posture**: documentation & runbook synchronization
* **Files affected** (7):
  * `README.md`
  * `docs/installation.md`
  * `docs/getting-started.md`
  * `docs/environment-setup.md`
  * `docs/backlogit-compatibility-matrix.md`
  * `docs/engine-line-verification.md`
  * `docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md`
* **Changes**:
  * Update `README.md`, `docs/installation.md`, `docs/getting-started.md`, and `docs/environment-setup.md` to document single-binary `gsd install --workspace <dir>` (`<workspace>/.bin/` activation of `gsd`, `gsd-assets-v<ver>.zip`, `backlogit`, `engram`, `kbdb`; `--offline` and `--skip-pack-binaries`; `--register workspace` default; create-only `.env.local`; Go-rendered `start.{ps1,sh}`; `.mcp.json` merge; `./start.ps1` -> `/install-harness` handoff; and `kbdb` setup/sync ownership of embedding model weights).
  * Update `docs/backlogit-compatibility-matrix.md` and `docs/engine-line-verification.md` (`ms.date: 2026-11-29`) and append a dated `2026-11-29` supersession/floor note to `docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md` (per its Step 3 coupled runbook) documenting the `"1.13+"` same-major released SemVer floor (`>= 1.13.0, < 2.0.0`), fail-closed `UNVERIFIED` -> `SAFE_CLOSE` handling of `< 1.13.0`, `>= 2.0.0`, and prerelease/`+dirty` builds, and exact/empty-slice config overrides.
* **Verification**:
  * `go test ./internal/frontmatter/... ./internal/markdownlintscope/... ./internal/detectors/...` and `gsd gate line-endings`.

### U16 (244.016-T): Consolidate workspace MCP runtime from tools/mcp to .bin/mcp across .mcp.json, start.ps1, .gitignore & startupscript tests

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:none` (`batch-homogeneity:mechanical`, `complexity: low`)
* **Execution posture**: operator-authorized carry-forward path consolidation + contract test sync (`stash@{0}` popped by Ship after `leaf-diff --capture`; `start.ps1` manifest checksum refreshed in downstream Wave 8 `U13`)
* **Files affected** (8):
  * `.mcp.json`
  * `start.ps1`
  * `tools/mcp/install.ps1`
  * `tools/mcp/package.json`
  * `.gitignore`
  * `internal/startupscript/mcp_runtime_test.go`
  * `internal/startupscript/start_ps1_test.go`
  * `internal/startupscript/startup_temp_reroute_test.go`
* **Changes**:
  * Carry forward the operator's `stash@{0}` (`operator-carry-forward-bin-mcp`) changes inside `244.016-T` execution (after `gsd gate leaf-diff --capture`): point `context7` and `tavily` in `.mcp.json` to `.bin\mcp\node_modules\...`, update `start.ps1` sidecar entrypoint checks and recovery guidance to `.bin\mcp\node_modules\...` / `.bin\mcp\install.ps1`, and delete obsolete `tools/mcp/install.ps1` and `tools/mcp/package.json`.
  * Remove obsolete `tools/mcp/node_modules/` and `tools/mcp/*.lock` entries from `.gitignore` (`.bin/` already ignores `.bin/mcp/`).
  * Update all three startupscript test suites — `internal/startupscript/mcp_runtime_test.go` (`TestWorkspaceMCPLocalExecutables`), `internal/startupscript/start_ps1_test.go` (`TestWorkspaceStartupLocalSidecars`), and `internal/startupscript/startup_temp_reroute_test.go` (`installWindowsStartupFixtures`) — from `tools/mcp/node_modules/` (`"tools", "mcp", "node_modules"`) to `.bin/mcp/node_modules/` (`".bin", "mcp", "node_modules"`) so `go test ./internal/startupscript/...` passes 100% on Windows and POSIX.
  * Keep `.gsd/harness-manifest.yaml` (`start.ps1` LF git-blob SHA-256 refresh) in downstream Wave 8 `U13` (`244.013-T`, which blocks on `U16` alongside `U14`) so `U16`'s deleted `tools/mcp/*` paths resolve via `workflow_cmd.go`'s `MISSING`-blob digest branch rather than failing `gates.ComputeOwnedPathsDigest` (`git show HEAD:<rel>`), while `gsd verify-workspace --workspace .` already exits `0` with `0` blockers at Wave 1 and `start.ps1` reaches `"unchanged"` checksum parity in `U13`.
* **Verification**:
  * `go test -count=1 ./internal/startupscript/... ./internal/verifyworkspace/...`, `gsd verify-workspace --workspace .` (`0` blockers), and `gsd gate line-endings --base main`.

### U17 (244.017-T): U3-R: Cleanroom P-002/P-004 pre-implementation RED-to-GREEN re-execution of same-major 1.13+ SemVer floor in internal/gates/engine_registry.go

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: cleanroom `P-002`/`P-004` test-first (`saw_red -> harness-ready -> green_after_red`) superseding Run 1's un-gated `244.003-T` (`c9a4826`) without mutating archived `244.003-T`
* **Files affected** (3):
  * `internal/gates/engine_registry.go`
  * `internal/gates/engine_registry_test.go`
  * `internal/shipmentclose/shipmentclose_test.go`
* **Changes**:
  * Pin the current verified `fd6fb3f20690fe25a40d24a2abc4235575ce0aab` (`HEAD`) bytes of `internal/gates/engine_registry.go`, then reset `internal/gates/engine_registry.go`, `internal/gates/engine_registry_test.go`, and `internal/shipmentclose/shipmentclose_test.go` to their pre-implementation `main` (`c9a4826^`) exact-`"1.13"` baseline while retaining BOTH `func SanitizedRuntimeProbeEnvironment() []string` AND its `cmd.Env = SanitizedRuntimeProbeEnvironment()` call inside `ProbeBacklogitVersionCLI` (`1def970`, its sole active caller after `fafc8b6a` restored `close_bundle.go:794` to `gates.SanitizedGitEnv()`) plus the `c554d21` GoDoc comment on `LoadWorkspaceEngineCompatibility`.
  * Define explicit compilable production RED-phase stubs in `internal/gates/engine_registry.go` covering every behavior path exercised by the 5 expected-RED roster tests (`P-004` production-stub origin requirement): (a) `const MinBacklogitVersion = ""`, (b) `VerifiedCascadeEngineMinorLines = []string{"1.13"}` and `BacklogitEngineCompatibilityRegistry` `VerifiedMinorLines: []string{"1.13"}` paired with a RED-phase `matchesEngineLineSpec(releasedVersion, minorLine string, specs []string) bool` stub that matches exact `"X.Y"` tokens only and returns `false` (unimplemented floor sentinel) on `"+"` and `">="` floor tokens, and (c) `min_version` / `min_cascade_version` stub fields on `engineCompatibilityYAML` / `decodeEngineCompatibilityLayer` that parse without normalizing or applying floor specs.
  * Invoke `harness-architect` to scaffold 5 pairwise-distinct top-level `244.017-T:<TestName>` expected-RED roster tests across `internal/gates/engine_registry_test.go` and `internal/shipmentclose/shipmentclose_test.go` (each reaching its corresponding production RED-phase stub above and emitting its `244.017-T:<TestName>` marker once on the top-level `Test*` failure window rather than inside `t.Run` subtests):
    1. `244.017-T:TestEngineRegistryBuiltin113SameMajorFloor` (`MinBacklogitVersion == "1.13.0"`, `VerifiedCascadeEngineMinorLines == ["1.13+"]`, and all 6 `BacklogitEngineCompatibilityRegistry` entries carry `["1.13+"]` with `5d47e8d` on `shipment_ship_flat_cascade`),
    2. `244.017-T:TestEngineRegistrySameMajorFloorVerifiesNewer1xAndRejectsMajor2` (`1.14.0` and `1.15.0` -> `VERIFIED`; `2.0.0` and `1.14.0-rc1` -> `UNVERIFIED`),
    3. `244.017-T:TestEngineRegistrySameMajorSpecsPreserveExactPins` (`["1.13"]` rejects `1.14.0`/`1.15.0` while accepting `1.13.9`; `[">=1.14.0"]` accepts `1.14.0`/`1.15.0` while rejecting `2.0.0`),
    4. `244.017-T:TestEngineRegistryMinimumVersionLayerPrecedence` (`min_cascade_version` / `min_version` normalize to `>=X.Y.Z` same-major floors while explicit `[]` and `["1.13"]` sequences take same-layer precedence and invalid minimums reject atomically),
    5. `244.017-T:TestEngineProbeVerifiedSelectsCascadeSameMajorFloor` (`internal/shipmentclose/shipmentclose_test.go`: `1.14.0` and `1.15.0` select `CASCADE` / `VERIFIED` rather than failing closed to `SAFE_CLOSE`).
  * Execute `harness-architect` Steps 5.1–6 strictly before writing GREEN logic: confirm `go build ./...` exits `0` (`Compilation: PASS`), invoke the exact canonical whole-suite command `go test ./...` with no runner substitution (`exit != 0`, `Red Phase: CONFIRMED`, verifying every one of the 5 `244.017-T:<TestName>` roster tests is discovered and reported as a named `FAIL` carrying its stub-originated marker in the flushed failing-package output), apply `harness-ready` + `harness_status: scaffolded` via `backlogit update 244.017-T`, and persist the durable Step 6 `P-004` RED evidence record (task ID `244.017-T`, exact command `go test ./...`, native non-zero exit code, `1:1` roster test -> `244.017-T:<TestName>` `FAIL` table, and characterization/structural tests listed apart from the roster) into `244.017-T`'s `Implementation Notes` section (avoiding `gsd gate cadence-check --mode red-receipt --input`, whose `1 MiB` `--input` reader cap cannot ingest multi-megabyte whole-suite `-json` streams across 38 Go packages).
  * Restore the complete `1.13+` (`>= 1.13.0, < 2.0.0`) floor implementation in `internal/gates/engine_registry.go` (verifying `git diff fd6fb3f20690fe25a40d24a2abc4235575ce0aab -- internal/gates/engine_registry.go` is empty so `SanitizedRuntimeProbeEnvironment()`, its `ProbeBacklogitVersionCLI` `cmd.Env` call site, and the `c554d21` GoDoc are preserved byte-for-byte), add a `TestEngineRegistryProbeBacklogitVersionCLI` subtest in `internal/gates/engine_registry_test.go` asserting non-allowlisted caller env vars (e.g. `GITHUB_TOKEN`) are stripped, retain all 5 `244.017-T:*` roster tests + full `TestEngineRegistry*` / `TestEngineProbe*` coverage, confirm `go build ./...` (`exit 0`) + canonical whole-suite `go test ./...` (`exit 0`), and after committing `244.017-T` refresh gitignored `.gsd/runtime/` `gsd workflow task-finish` and `gsd workflow rubber-duck-receipt` receipts for BOTH `244.017-T` AND `244.003-T` at the new `HEAD` (without modifying `.backlogit/archive/244.003-T.md` or `.backlogit/logs/244.003-T.jsonl`) so `gsd workflow pre-pr` verifies matching `owned_paths_digest` across all `17` shipment tasks.
* **Verification**:
  * `go build ./...` (`exit 0`), pre-GREEN canonical whole-suite `go test ./...` (`exit != 0` with all 5 `244.017-T:*` markers failing + Step 6 `P-004` RED evidence record persisted on `244.017-T`), `git diff fd6fb3f20690fe25a40d24a2abc4235575ce0aab -- internal/gates/engine_registry.go` (`empty`), `go test -count=1 ./internal/gates/... ./internal/shipmentclose/...` (`exit 0`), and post-GREEN canonical whole-suite `go test ./...` (`exit 0`).

### U18 (244.018-T): U3-R2: Virgin pre-WORK_STARTED P-002/P-004 verbatim-RED-to-GREEN execution of same-major 1.13+ SemVer floor in internal/gates/engine_registry.go

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: virgin pre-`WORK_STARTED` `P-002`/`P-004` test-first (`reset 57cb128 -> canonical whole-suite RED + bounded red-receipt + 5 verbatim failure lines + harness-ready BEFORE WORK_STARTED: 251-S -> WORK_STARTED: 251-S -> code-only leaf snapshot -> green_after_red -> 6 receipts verified -> done`) superseding `244.017-T` while preserving archived `.backlogit/archive/244.003-T.md` and `.backlogit/archive/244.017-T.md` untouched (`0` diff bytes)
* **Files affected** (3):
  * `internal/gates/engine_registry.go`
  * `internal/gates/engine_registry_test.go`
  * `internal/shipmentclose/shipmentclose_test.go`
* **Changes**:
  * **Stage handoff & claim-assigned baseline (`combined` mode on already-active `251-S`)**: Stage harvests `F40B724D` into `244.018-T` under `244-F` (`status: active`, `custom_fields.scheduler_baseline_claim: 251-S`, `labels: [harness-surface:harness-architect]`, `244.018-T --supersedes--> 244.017-T`, with `U18` as the sole unit marker in `244.018-T.md` and **zero** `WORK_STARTED` log events), keeps historical `244.003-T` and `244.017-T` (`done`) untouched in `251-S` without reactivating either, updates `244-F` to `revision: 5` (`18` tasks), and hands off on `feat/single-binary-install-bootstrap` for operator/orchestrator-confirmed `_Ship` resumption from `.backlogit/checkpoints/checkpoint-20261202-235226.json` advancing the cursor to `244.018-T`.
  * **Step 1 — Pre-implementation baseline reset commit (before any `WORK_STARTED` on `244.018-T`)**: Pin `fb59c30d4396aaad638d1026bb7172dea66df5c8` across all 3 `U3` files for post-GREEN parity/rollback, then commit a local-only reset (never pushed or closed upon) of `internal/gates/engine_registry.go`, `internal/gates/engine_registry_test.go`, and `internal/shipmentclose/shipmentclose_test.go` to commit `57cb12859197a1b9dadac5f08df132a6fffdeb7b` pre-implementation baseline (which retains `func SanitizedRuntimeProbeEnvironment() []string`, `cmd.Env = SanitizedRuntimeProbeEnvironment()` inside `ProbeBacklogitVersionCLI`, and the `c554d21` GoDoc on `LoadWorkspaceEngineCompatibility` while resetting `engine_registry.go` to exact `"1.13"`; note `internal/verifyworkspace` expects `"1.13+"` until Step 4 restores GREEN), leaving `244.018-T` with zero `WORK_STARTED` log events.
  * **Step 2 — Pre-`WORK_STARTED` whole-suite RED + bounded `red-receipt` + verbatim 5-line `P-004` comment + `harness-ready`**: Stage explicit compilable production RED-phase stubs in `internal/gates/engine_registry.go` (`const MinBacklogitVersion = ""`, exact-`"X.Y"`-only `matchesEngineLineSpec` returning `false` on `"+"` and `">="` floor tokens, and unapplied `min_version` / `min_cascade_version` layer decode stubs) plus the 5 pairwise-distinct top-level `244.018-T:<TestName>` expected-RED roster tests (`244.018-T:TestEngineRegistryBuiltin113SameMajorFloor`, `244.018-T:TestEngineRegistrySameMajorFloorVerifiesNewer1xAndRejectsMajor2`, `244.018-T:TestEngineRegistrySameMajorSpecsPreserveExactPins`, `244.018-T:TestEngineRegistryMinimumVersionLayerPrecedence`, and `244.018-T:TestEngineProbeVerifiedSelectsCascadeSameMajorFloor`, each exercising its production RED stub and printing its `244.018-T:<TestName>` failure line once on the top-level `Test*` failure window); confirm `go build ./...` (`exit 0`, `Compilation: PASS`) and canonical whole-suite `go test ./...` with no runner substitution (`exit != 0`, `Red Phase: CONFIRMED` across all 5 `244.018-T:*` markers); validate a bounded native `RedReceiptProof` JSON (`<= 1 MiB`, embedding the native `go test -json ./internal/gates ./internal/shipmentclose` stdout stream and all 5 `244.018-T:<TestName>` `expected_roster_assertion_ids`) via `gsd gate cadence-check --workspace . --mode red-receipt --input <proof.json> --json` (`status: pass`); and record + commit the complete `P-004` RED comment / `Implementation Notes` evidence record **including all 5 verbatim printed `244.018-T:<TestName>` failure lines** + apply `harness-ready` (`--harness-status scaffolded`) onto `244.018-T` **chronologically BEFORE** any `WORK_STARTED: 251-S` event.
  * **Step 3 — Authoritative `WORK_STARTED` event & clean code-only leaf boundary**: Record `WORK_STARTED: 251-S` on `244.018-T` strictly AFTER the `P-004` verbatim-RED comment, `red-receipt` pass, and `harness-ready` (`scaffolded`) transition are durably persisted (committing any caller-owned `.backlogit/queue/244.018-T.md` metadata edit first so `HEAD` is clean before capturing the code-only pre-GREEN `gsd gate leaf-diff --capture` snapshot), and strictly BEFORE writing or restoring GREEN implementation.
  * **Step 4 — GREEN restoration, 6-receipt verification & completion**: Restore the verified GREEN `1.13+` (`>= 1.13.0, < 2.0.0`) SemVer floor implementation (`git diff fb59c30d4396aaad638d1026bb7172dea66df5c8 -- internal/gates/engine_registry.go` empty, and `git diff fb59c30d4396aaad638d1026bb7172dea66df5c8 -- internal/gates/engine_registry_test.go internal/shipmentclose/shipmentclose_test.go` differing solely in `244.017-T:` -> `244.018-T:` across the 5 roster markers so `SanitizedRuntimeProbeEnvironment()`, `cmd.Env = SanitizedRuntimeProbeEnvironment()` inside `ProbeBacklogitVersionCLI`, `TestEngineRegistryProbeBacklogitVersionCLI/strips_caller_token`, and full `TestEngineRegistry*` / `TestEngineProbe*` coverage are 100% preserved), confirm `go build ./...` (`exit 0`) + canonical whole-suite `go test ./...` (`exit 0`), commit ONLY the 3 `U3` File Budget paths at `$codeAnchorHead`, bind and verify all 6 gitignored `.gsd/runtime/` receipts (`gsd workflow task-finish` and `gsd workflow rubber-duck-receipt` for **`244.018-T`**, **`244.017-T`**, and **`244.003-T`** against the active Ship session, code-only leaf snapshot, and `$codeAnchorHead`), then transition `244.018-T` to `done` (re-verifying `owned_paths_digest` freshness at `gsd workflow pre-pr`) without modifying historical `.backlogit/archive/244.003-T.md`, `.backlogit/archive/244.017-T.md`, `.backlogit/logs/244.003-T.jsonl`, or `.backlogit/logs/244.017-T.jsonl`.
* **Verification**:
  * Chronological log verification (`P-004` RED comment with all 5 verbatim `244.018-T:<TestName>` failure lines + `gsd gate cadence-check --mode red-receipt` `pass` + `harness-ready` / `scaffolded` timestamp strictly precedes `WORK_STARTED: 251-S` in `.backlogit/logs/244.018-T.jsonl`), `go build ./...` (`exit 0`), pre-`WORK_STARTED` canonical whole-suite `go test ./...` (`exit != 0` across all 5 `244.018-T:*` markers), `git diff fb59c30d4396aaad638d1026bb7172dea66df5c8 -- internal/gates/engine_registry.go` (`empty`) + test coverage parity on `engine_registry_test.go` and `shipmentclose_test.go`, post-GREEN canonical whole-suite `go test ./...` (`exit 0`), all 6 `.gsd/runtime/` receipts verified at `$codeAnchorHead`, and `0` diff bytes on `.backlogit/archive/244.003-T.md` and `.backlogit/archive/244.017-T.md`.

---

## Dependency Graph

* **Wave 1 (Independent foundations, operator `.bin/mcp` consolidation & cleanroom `U3-R` / `U3-R2` `P-002`/`P-004` remediation)**: `U1` (`244.001-T`), `U3` (`244.003-T`), `U4` (`244.004-T`), `U16` (`244.016-T`), `U17` (`244.017-T`), `U18` (`244.018-T`)
* **Wave 2 (Pack catalog, verifier/detector `.bin` precedence, activation helpers)**: `U2` (`244.002-T` <- `U1`), `U5` (`244.005-T` <- `U4`), `U6` (`244.006-T` <- `U4`)
* **Wave 3 (Core `.bin/` single-binary GSD bootstrap & `LoadEnvLocal` hardening)**: `U7` (`244.007-T` <- `U6`)
* **Wave 4 (CLI flags, `setup-*` allowlist/containment & hermetic `cli_test.go`)**: `U8` (`244.008-T` <- `U5`, `U7`)
* **Wave 5 (Capability-pack binary provisioner + compiled catalog fallback)**: `U9` (`244.009-T` <- `U2`, `U7`, `U8`)
* **Wave 6 (Runnable workspace surfaces `.env.local`, `start.{ps1,sh}`, `.mcp.json`, 8-file `.github/`)**: `U10` (`244.010-T` <- `U9`)
* **Wave 7 (TUI-ready 3-stage Footstep engine)**: `U11` (`244.011-T` <- `U10`)
* **Wave 8 (CI release smoke gate & synchronized templates/mirrors)**: `U12` (`244.012-T` <- `U8`, `U11`), `U13` (`244.013-T` <- `U3`, `U11`, `U16`)
* **Wave 9 (Dogfood `.gsd/config.yaml` + manifest checksum & customer/runbook docs)**: `U14` (`244.014-T` <- `U3`, `U13`, `U16`), `U15` (`244.015-T` <- `U11`, `U13`)

Graph is a strict DAG with zero cycles and 100% wave-green intermediate commits.

---

## Decisions and Rationale

* **D1 — Centralized `.bin/` primary runtime resolution with fail-closed miss semantics**: `bundle.ResolveWorkspaceArchiveForVersion` consolidates `.bin`-ahead-of-`.gsd` lookup across `bundle.Open`, `version.HomeE`, `deploy.ResolveInstallHomeE`, and `PAR-01` while keeping `bundle.Open(dir)`'s low-level directory-reader fallback intact for existing directory fixtures (`bundle_test.go`, `skillrefs_test.go`), returning `""` from `version.HomeE()` on lookup miss, failing closed on invalid explicit `--home`/`GSD_HOME` overrides, and refusing fallback from corrupt/symlinked `.bin/` state.
* **D2 — Remove `runtime.Caller(0)` + honor `GIT_CEILING_DIRECTORIES` + `-trimpath`**: Eliminates build-host path disclosure, ensures in-repo `.proof-scratch/<shipment>/tmp` tests behave identically to clean customer machines, and verifies standalone `.bin/gsd` self-discovery in `release.yml`.
* **D3 — Stdlib extraction, authoritative `baseline_sha256`, git-tracked binary refusal & Windows `.exe.old` move-aside**: Zero external Go dependencies (Principles I & VI); refuses git-tracked `.bin/` binaries and `.env.local` hijacks; enforces `BaselineSHA256` authoritatively on `BaselineTag`; restricts ambient `GITHUB_TOKEN` strictly to `https://api.github.com`; and reuses `activate.go`'s Windows move-aside mechanics when upgrading in-use sidecar `.exe` files.
* **D4 — Same-major `"1.13+"` (`>= 1.13.0, < 2.0.0`) SemVer floor**: Authorizes compatible released `1.x` builds (`1.13.0`, `1.14.0`, `1.15.0`) automatically while failing closed to `SAFE_CLOSE` on `< 1.13.0`, unseen breaking major `>= 2.0.0` (`2026-09-29` runbook), and unreleased/dirty builds, with deterministic `[]` > list > `min_version` override precedence.
* **D5 — Single-authority `BootstrapPlan` + parity-tested compiled catalog fallback**: Allows `InspectWorkspace`, `BuildBootstrapPlan`, `--dry-run --json`, and future BubbleTea TUI previews (`3D6FA629`) to compute identical pack selections and action plans before `gsd-assets-v<ver>.zip` is downloaded, without `ExecuteBootstrapPlan` accepting duplicate `InstallOptions`.
* **D6 — Release & PR Topology (`workflow.pr_mode: "combined"`, `74AF1E14`)**: Stage commits staged artifacts onto clean semantic branch `feat/single-binary-install-bootstrap` and hands off to one fresh Ship session for TDD execution -> one Draft PR -> in-branch `close-bundle` -> `gh pr ready` -> one merge commit (P-009).

---

## Risks and Caveats

* **Risk 1 — Foreign dirty working-tree submodule gitlinks & active Ship recovery checkpoints (`P-011`)**: All 11 foreign dirty `references/*` submodule gitlinks recorded in `.gsd/worktree-baseline.json` (`references/{ai-skills,awesome-agent-skills,awesome-agents,awesome-copilot,conductor,hve-core,mattpocock-eng-skills,skillopt,tokenmasterx,toon,waza}`) AND `_Ship`'s untracked checkpoints `.backlogit/checkpoints/checkpoint-20261202-224928.json` and `.backlogit/checkpoints/checkpoint-20261202-235226.json` are strictly preserved untouched, while the operator's `tools/mcp -> .bin/mcp` edits (`.mcp.json`, `start.ps1`, `tools/mcp/{install.ps1,package.json}`) were absorbed cleanly in Wave 1 `U16` (`244.016-T`). `U1..U18` are 100% disjoint from `references/*` and `_Ship`'s untracked checkpoints, and all Stage/Ship commits use explicit file-level `--literal-pathspecs` (never broad `git add .backlogit`) with pre/post SHA-256/gitlink verification.
* **Risk 2 — Untrusted cloned workspace `.bin/` or `.env.local` hijack**: Mitigated by `git ls-files --error-unmatch` refusal on `.bin/*`, `.kbdb/bin/*`, and `.env.local`, `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint`, and `LoadEnvLocal` denylisting of `GSD_HOME`, `HTTPS_PROXY`, `SSL_CERT_FILE`, `PATH`, `GITHUB_TOKEN`, etc.
* **Risk 3 — Unauthenticated GitHub API rate limits & redirect token leakage**: Mitigated by sending ambient `GITHUB_TOKEN` strictly to `https://api.github.com` (stripping on any scheme/host:port redirect) and falling back to `/releases/latest` `Location` header + `baseline_tag` verified against `BaselineSHA256`.
* **Risk 4 — Malicious archives & Windows locked `.exe` upgrades**: Mitigated by pre-open SHA-256 verification, `512 MiB` gunzip + `256 MiB` entry + `64`-entry caps, zip/tar-slip & symlink/hardlink/device refusal, PE/ELF/Mach-O header checks, and `ActivateSidecarBinaryLocked` `.exe.old` move-aside with `RestartRequired` reporting.
* **Risk 5 — Windows CRLF remangling on `.gsd/harness-manifest.yaml` checksums**: Mitigated by computing SHA-256 strictly from `git cat-file blob :<path>` raw subprocess stdout (`U13`, `U14`).

---

## Plan Hardening Signals

* **public API, schema, or contract change**: **present** — extends `schemas/capability-pack-registry.schema.json`, adds `--offline` / `--skip-pack-binaries` / `--release-url`, defaults `--register` to `workspace` and `gsd update --workspace` target to `<workspace>/.bin/`, and updates P-015 / `engine_registry.go` to `"1.13+"` (`>= 1.13.0, < 2.0.0`).
* **security, auth, permission, or compliance-sensitive behavior**: **present** — downloads/verifies/extracts native executables into `<workspace>/.bin/`, scopes `GITHUB_TOKEN`/`GH_TOKEN`, hardens `LoadEnvLocal` against untrusted repos, and scaffolds create-only `.env.local` (`0600`) and `.mcp.json`.
* **migration, backfill, destructive data/config action, or irreversible step**: **present** — transitions default runtime target from `.gsd/` to `.bin/` (retaining `.gsd/` read-fallback) and protects `.env.local`, `.mcp.json`, `.gsd/config.yaml`, and custom `start.{ps1,sh}` tails.
* **external integration, operator checkpoint, or external dependency**: **present** — integrates with GitHub Releases endpoints and `.github/workflows/release.yml`.
* **high runtime, rollout, or rollback risk**: **present** — touches `gsd install`, `gsd update`, `version.HomeE()`, `bundle.Open()`, and `engine_registry.go`.

Requires plan hardening: yes

---

## Runtime Verification and Closure

| Unit(s) | Runtime Surface Changed? | Runtime Verification Required Before Absorption | Operational Closure Expectations |
|---|---|---|---|
| `U1`, `U2` | No (schema & YAML catalog) | `jsonschema` validation + `TestSupportedCapabilityPacksMatchRegistry` + `TestTestdriveCapabilityPack` | Covered by `verify-workspace` gate |
| `U3`, `U17`, `U18` | Yes (`gsd gate` / `cascade-close` / `verify-workspace` engine check; `U18` supersedes `U17` / `U3` with virgin pre-`WORK_STARTED` verbatim 5-line `P-004` RED + `harness-ready` -> `WORK_STARTED: 251-S` -> GREEN) | `gsd verify-workspace --workspace .` + pre-`WORK_STARTED` canonical whole-suite `go test ./...` (`exit != 0` across all 5 `244.018-T:*` markers + verbatim 5-line `P-004` RED comment + `harness-ready` before `WORK_STARTED: 251-S`) + post-GREEN `go test ./...` (`exit 0`) confirming `1.13.0` and `1.14.0` -> `VERIFIED` and `1.12.0`, `2.0.0`, `1.13.0-rc1` -> `UNVERIFIED` | Record `engine_verdict: VERIFIED`, `244.018-T` pre-`WORK_STARTED` verbatim `P-004` RED evidence + refreshed `.gsd/runtime/` receipts for `244.018-T`, `244.017-T` & `244.003-T` (`244.018-T --supersedes--> 244.017-T --supersedes--> 244.003-T`, historical archive files untouched), and `"1.13+"` (`>= 1.13.0, < 2.0.0`) parity across all coupled surfaces |
| `U4`..`U11` | Yes (`gsd install`, `gsd update`, `gsd home`, `gsd bundle`, `gsd setup-*`) | Build `-trimpath` binary into workspace-contained `.proof-scratch/<shipment>/tmp/bin/gsd(.exe)` with `TEMP`, `TMP`, `TMPDIR`, and `GIT_CEILING_DIRECTORIES` pinned to `.proof-scratch/<shipment>/tmp` (`Principle IV` / `2026-10-06`) and verify: (1) `--offline` without bundle fails closed (`ExitBootstrap`, JSON report on `--json`); (2) local `httptest` release install provisions `.bin/gsd(.exe)`, `.bin/gsd-assets-v<ver>.zip`, `.bin/{backlogit,engram,kbdb}`, `.gitignore`, `.env.local`, `start.{ps1,sh}`, `.mcp.json`, and exact 8 `.github/` files; (3) `--force` re-run preserves `.env.local`, user `.mcp.json` servers, and custom `start.ps1` tail; (4) git-tracked `.bin/backlogit` or `.env.local` is refused | Closure artifact records contained CLI validator probes, rollback procedure (`git revert -m 1 <merge_sha>` + `.bin/*.old` / `runtime-manifest.json` rollback fields), owner (`operator`), and post-merge validation window |
| `U12` | Yes (`.github/workflows/release.yml`) | Execute the exact `-trimpath` + `bundle build` + isolated `--offline --home` + no-`--home` `bundle list` smoke sequence inside `.proof-scratch/<shipment>/tmp` | Automated smoke gate runs prior to `gh release create/upload` on next `v*` tag |
| `U13`, `U14`, `U15`, `U16` | Dogfood workspace runtime config (`U16`: `.mcp.json`, `start.ps1`) + templates, mirrors, config/manifest, docs (`U13`–`U15`) | `go test -count=1 ./internal/startupscript/...`, `gsd verify-workspace --workspace .` (0 blockers), verify `U16` and `U13` `ComputeOwnedPathsDigest` survive downstream `.gsd/harness-manifest.yaml` updates, and run `gsd gate line-endings` + `gsd gate check` | Manifest checksums verified against raw LF staged git blobs; `tools/mcp` consolidated to `.bin/mcp` |

---

## Plan Hardening

### 1. Hardening Confirmation, Safety Mode, and Risk Triggers

Hardening is **required** (`Requires plan hardening: yes`). Pursuant to Constitution **Principle VIII**, Ship MUST execute this plan under explicit **`careful` + `freeze-scope`** safety modes: enumerate supply-chain/containment checks in TDD tests before implementation, freeze mutations strictly to each task's declared `## File Budget`, and keep all temporary runtime probes inside workspace-contained `.proof-scratch/<shipment>/tmp`.

### 2. Reinforced Instructions and Compound Learnings Consulted

* **Instructions enforced**:
  * `.github/instructions/constitution.instructions.md` (Principles I–XI and Core Rules 1–8)
  * `.github/instructions/strict-safety.instructions.md` (closed-enum `ProposedAction` / `ActionRisk` / `ActionResult` contract)
  * `.github/instructions/go.instructions.md` (Go 1.22+ / 1.24 idioms, `ctx context.Context` first parameter, `%w` sentinel error wrapping, zero discarded write errors, stdlib preference)
  * `.github/instructions/ci-security.instructions.md` & `.github/instructions/workflows.instructions.md` (SHA-pinned actions, `persist-credentials: false`, least-privilege `contents: write` only, `env:` variable passing, `-trimpath`)
* **Compound learnings applied (`10` `compound_refs`, 1:1 parity with frontmatter)**:
  * `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` — Confirmed `schemas/capability-pack-registry.schema.json` is an unmirrored catalog schema outside `SchemaContracts`, and `schemas/harness-config/*.schema.json` stays untouched.
  * `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md` — Enforce `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` + `ops.ResolveContainedPath` (canonicalizing deepest existing ancestor + exact component comparison) across `.bin/`, `.gsd/`, `.env.local`, `.mcp.json`, `.github/`, and ceiling checks.
  * `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md` — Honor `GIT_CEILING_DIRECTORIES` in `version.HomeE()` and keep all Ship build/smoke probes inside `<repo>/.proof-scratch/<shipment>/tmp` (Principle IV).
  * `docs/compound/2026-10-28-powershell-linux-containment-ci-counts-legacy-variable-seeding.md` — Preserve `kbdb` -> `graphtor-docs` archive/MCP migration fallback and avoid untracked-file count assertions in CI tests.
  * `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` — Compute `.gsd/harness-manifest.yaml` checksums exclusively from `git cat-file blob :<path>` raw subprocess stdout.
  * `docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md` — Cap `"1.13+"` to same-major released SemVer (`>= 1.13.0, < 2.0.0`) so `2.0.0` fails closed to `SAFE_CLOSE`, and update this compound learning in `U15` per its Step 3 runbook.
  * `docs/compound/2026-08-18-p015-cascade-classifier-override-deviation.md` — Preserve machine-checkable close-path selection without manual prose overrides.
  * `docs/compound/2026-08-12-windows-stale-process-exe-old-detection.md` — Use locked `.exe -> .exe.old` move-aside (`ActivateSidecarBinaryLocked`) and surface `RestartRequired` when replacing in-use Windows sidecar binaries.
  * `docs/compound/2026-08-08-shell-pipeline-exit-status-masking-in-version-probes.md` — Require exit code `0` from `--version` probes before parsing SemVer for `retain-present`.
  * `docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md` — Never store raw `.env.local`, `.mcp.json` env, or custom `start.{ps1,sh}` tails in `WorkspaceInspection`, `BootstrapPlan`, or `InstallReport` JSON structs.

### 3. Protected Security, Containment, and Supply-Chain Invariants

1. **Transport, Redirect & Token Security (`INV-SC-1`)**: All release/API URLs MUST pass `validateReleaseEndpointURL` (`https://` or loopback `http://` only; private/link-local/unspecified/zoned IPs refused) and `validateDownloadRedirectURL` (max 10 hops, no `HTTPS -> HTTP` downgrade, no non-loopback-to-loopback redirect). Ambient `GITHUB_TOKEN`/`GH_TOKEN` MUST be attached **strictly** when `Scheme == "https" && Host == "api.github.com"` (loopback tests use explicit `PackAuthToken`), and `CheckRedirect` MUST strip `Authorization` whenever `Scheme` or `Host` (including port) changes.
2. **Mandatory Pre-Extraction SHA-256 & Header Verification (`INV-SC-2`)**: Reuse `os.Executable()` in `U7` ONLY when its SHA-256 matches `SHA256SUMS` AND `ValidateExecutableHeader` passes (`!matchesSHA256 || !validHeader` triggers verified platform download). In `U9`, enforce `dist.BaselineSHA256[assetName]` authoritatively whenever `selectedTag == dist.BaselineTag` on default origin, cross-check `SHA256SUMS` vs API `digest` when both exist, and validate `ValidateExecutableHeader` before atomic/move-aside activation.
3. **Archive Extraction Containment (`INV-SC-3`)**: Bound compressed downloads (`256 MiB`), total gunzip stream (`io.LimitReader(gz, (512<<20)+1)`), candidate binary bytes (`256 MiB`), and archive entry count (`64`); skip clean directory entries (`tar.TypeDir` / `IsDir()`) while failing closed on `..`, leading `/`/`\`, `:`, symlinks, hardlinks, devices, and FIFOs inside `<ws>/.bin/staging/<op-id>/` under `AcquireRuntimeActivationLock`.
4. **Secret, `LoadEnvLocal`, Backup & JSON Non-Leakage (`INV-SC-4`)**: `LoadEnvLocal` MUST reject symlinks/reparse points, git-tracked `.env.local` files, and sensitive override keys (`GSD_HOME`, `HTTPS_PROXY`, `SSL_CERT_FILE`, `PATH`, `GITHUB_TOKEN`, etc.). Write `.gitignore` (`.bin/`, `/.env`, `/.env.*`, `!/.env.example`, `.gsd/backups/`, `.gsd/*`) first; write `.env.local` (`0o600`) create-only; strip/reject `\r\n\0` in `PROJECT_NAME`/`WORKSPACE_ROOT`; write checked UTC `Z` backups under `<ws>/.gsd/backups/` before `--force` refreshes; and never serialize raw operator file content into `--json` reports.
5. **Untracked Monotonic Pack Binary Retention (`INV-SC-5`)**: Every workspace-local binary candidate (`<ws>/.bin/<pack>` and `<ws>/.kbdb/bin/kbdb`) MUST pass `ops.ResolveContainedPath` + `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` + `git ls-files --error-unmatch` refusal **before** executing `--version`, and MUST exit `0` with SemVer `>= min_supported_version` before retention.

### 4. Strict-Safety Classification (`ProposedAction` / `ActionRisk` / `ActionResult`)

| Action ID | `summary` | `targets` | `change_kind` | `rollback` | `approval_required` | `ActionRisk` | `ActionResult` |
|---|---|---|---|---|---|---|---|
| `PA-1` | Auto-fetch SHA-256-verified `gsd-assets-v<ver>.zip` + verified executable and atomically activate `gsd` runtime in `<workspace>/.bin/` (with `gsd update` defaulting to `.bin/` and `.bin/` prioritized over `.gsd/`) | `internal/deploy/deploy.go`, `internal/deploy/activate.go`, `internal/version/version.go`, `internal/bundle/bundle.go` | external call + local binary/archive activation | Atomic activation journal (`activation-intent.json`) + `RollbackExecutablePath` / `RollbackBundlePath` in `runtime-manifest.json`; repo revert via `git revert -m 1 <merge_sha>` | true | `high` | `approved` |
| `PA-2` | Download, SHA-256-verify, stdlib-extract, header-check, and install/upgrade selected capability-pack binaries (`backlogit`, `engram`, `kbdb`) into `<workspace>/.bin/` via Windows-safe `.exe.old` move-aside | `schemas/capability-pack-registry.schema.json`, `templates/packs/capability-pack-registry.yaml`, `internal/deploy/packbins.go`, `internal/deploy/activate.go` | external call + binary provisioning | Stage inside `<ws>/.bin/staging/` and discard on error; `<binary>.exe.old` move-aside rollback on activation failure + explicit prior release tag re-install; `--offline` and `--skip-pack-binaries` opt out | true | `high` | `approved` |
| `PA-3` | Replace exact `"1.13"` backlogit engine check with `"1.13+"` (`>= 1.13.0, < 2.0.0` same-major released SemVer floor) across gates, config, policy, reconcile skill, manifest, docs, and `2026-09-29` runbook | `internal/gates/engine_registry.go`, `.gsd/config.yaml`, `templates/policies/workflow-policies.md.tmpl`, `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.gsd/harness-manifest.yaml`, `docs/engine-line-verification.md` | contract change + config update | Operator can pin exact `["1.13"]` or `[]` in `.gsd/config.yaml` (preserved across `/install-harness` and `/tune-harness`) to force `SAFE_CLOSE` immediately | false | `moderate` | `approved` |
| `PA-4` | Harden `LoadEnvLocal`; scaffold `.gitignore` first, create-only `.env.local` (`0600`), custom-tail-preserving `start.{ps1,sh}`, non-destructive `.mcp.json`, and 8-file `.github/` bootstrap seed (`--register workspace` default + contained `vscode`/`setup-*` allowlist) | `internal/deploy/scaffold_surfaces.go`, `internal/cli/cli.go`, `internal/verifyworkspace/verify.go`, `internal/detectors/par/par01.go` | local scaffold + config merge | Create-only `.env.local` never overwrites; `--force` refreshes write checked UTC `Z` backups under `.gsd/backups/`; `.mcp.json` preserves user servers | false | `moderate` | `approved` |
| `PA-5` | Drop unused `id-token: write`, add `-trimpath`, and add isolated `--offline --home` + self-discovery smoke check to `.github/workflows/release.yml` | `.github/workflows/release.yml` | CI/release workflow hardening | Non-destructive fail-closed check before `gh release create`; revertible in one commit | false | `moderate` | `approved` |
| `PA-6` | Factor `internal/deploy` into UI-agnostic `InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan` engine with single-authority `BootstrapPlan` | `internal/deploy/engine.go`, `internal/deploy/deploy.go` | internal architectural refactoring | `RunInstall` signature and `InstallReport` existing JSON fields remain backward-compatible; full `deploy_test.go` & `cli_test.go` suites guard parity | false | `low` | `approved` |
| `PA-7` | Carry forward operator-authorized `tools/mcp -> .bin/mcp` runtime directory consolidation (`stash@{0}`), delete obsolete `tools/mcp/{install.ps1,package.json}`, remove obsolete `tools/mcp/*` `.gitignore` lines, update all 3 `internal/startupscript/*_test.go` suites (`U16` / `244.016-T`), and refresh `start.ps1` checksum in `.gsd/harness-manifest.yaml` in `U13` (`244.013-T`) | `.mcp.json`, `start.ps1`, `tools/mcp/install.ps1`, `tools/mcp/package.json`, `.gitignore`, `internal/startupscript/mcp_runtime_test.go`, `internal/startupscript/start_ps1_test.go`, `internal/startupscript/startup_temp_reroute_test.go`, `.gsd/harness-manifest.yaml` | config change + deletion | `.bin/mcp` is already byte-identical on disk; `git revert` restores `tools/mcp/{install.ps1,package.json}` and `.mcp.json`/`start.ps1` paths in one commit | true | `destructive` | `approved` |
| `PA-8` | Cleanroom `P-002`/`P-004` pre-implementation RED-to-GREEN re-execution of `U3` (`U17` / `244.017-T`, superseding archived `244.003-T` via `8FE6855A`): reset the 3 `U3` files to `c9a4826^` (retaining `SanitizedRuntimeProbeEnvironment()` + its `ProbeBacklogitVersionCLI` `cmd.Env` call site + `c554d21` GoDoc + explicit production RED-phase stubs), confirm `go build ./...` (`exit 0`) and canonical whole-suite `go test ./...` (`exit != 0` across 5 top-level `244.017-T:<TestName>` markers), persist the `harness-architect` Step 6 `P-004` RED evidence record + `harness-ready` + `harness_status: scaffolded` on `244.017-T`, restore byte-identical `fd6fb3f` `engine_registry.go` + env-stripping test to GREEN (`go test ./...` `exit 0`), and refresh `.gsd/runtime/` receipts for both `244.017-T` and `244.003-T` | `internal/gates/engine_registry.go`, `internal/gates/engine_registry_test.go`, `internal/shipmentclose/shipmentclose_test.go` | contract verification + TDD re-execution | Pin pre-reset `fd6fb3f` `engine_registry.go` and verify zero `git diff fd6fb3f -- internal/gates/engine_registry.go` at GREEN completion; archived `244.003-T` stays untouched | false | `moderate` | `approved` |
| `PA-9` | Virgin pre-`WORK_STARTED` `P-002`/`P-004` verbatim-RED-to-GREEN execution (`U18` / `244.018-T`, superseding `244.017-T` via `F40B724D` while preserving archived `244.003-T.md` and `244.017-T.md` at `0` diff bytes): commit local-only reset of the 3 `U3` files to `57cb12859197a1b9dadac5f08df132a6fffdeb7b`, stage compilable production RED stubs + 5 `244.018-T:<TestName>` roster tests, validate bounded `RedReceiptProof` via `cadence-check --mode red-receipt` and persist the `P-004` RED comment with all 5 verbatim printed failure lines + `harness-ready` (`scaffolded`) chronologically BEFORE `WORK_STARTED: 251-S`, record `WORK_STARTED: 251-S`, capture a code-only pre-GREEN leaf snapshot, restore `fb59c30d4396aaad638d1026bb7172dea66df5c8` GREEN (`go test ./...` `exit 0`, test coverage parity preserved), bind and verify all 6 `.gsd/runtime/` receipts for `244.018-T`, `244.017-T`, and `244.003-T` at `$codeAnchorHead`, then mark `244.018-T` `done` | `internal/gates/engine_registry.go`, `internal/gates/engine_registry_test.go`, `internal/shipmentclose/shipmentclose_test.go` | contract verification + chronological TDD re-execution | Never push or close on the temporary `57cb128` reset commit; on interruption before GREEN, `git checkout fb59c30d4396aaad638d1026bb7172dea66df5c8 -- internal/gates/engine_registry.go internal/gates/engine_registry_test.go internal/shipmentclose/shipmentclose_test.go` restores all 3 files immediately while archived `244.003-T` and `244.017-T` remain untouched (`0` diff bytes) | false | `moderate` | `approved` |

### 5. Deepened Runtime Verification, Rollback, and Review-Gate Capability Handling

* **Environment prechecks for Ship runtime verification**:
  1. Confirm all foreign dirty `references/*` submodule gitlinks in the dogfood repo match their pre-session gitlink baseline before and after every task commit (`P-011`), never stage `_Ship`'s untracked `.backlogit/checkpoints/checkpoint-20261202-224928.json` or `.backlogit/checkpoints/checkpoint-20261202-235226.json` until `_Ship` explicitly resolves `ship-251-s-dark-23` (always stage `.backlogit/` edits via explicit file-level `--literal-pathspecs`), and pop `stash@{0}` (`operator-carry-forward-bin-mcp`) inside Wave 1 `244.016-T` strictly after `gsd gate leaf-diff --capture`.
  2. Create `<repo>/.proof-scratch/<shipment>/tmp` (cleaned up before commit), pin `TEMP`, `TMP`, `TMPDIR`, and `GIT_CEILING_DIRECTORIES` to `<repo>/.proof-scratch/<shipment>/tmp` (`Principle IV` + `2026-10-06`), build `go build -trimpath -o .proof-scratch/<shipment>/tmp/bin/gsd(.exe) ./cmd/gsd`, and run customer bootstrap probes inside `.proof-scratch/<shipment>/tmp/customer-ws`.
  3. Verify blocked/negative paths explicitly: `--offline` without bundle exits `ExitBootstrap` (`2`) with valid JSON on `--json`; tampered `SHA256SUMS` exits `ExitBootstrap` with `ErrChecksumMismatch`; git-tracked `.bin/backlogit` or `.env.local` is refused before execution/load; pre-populated `.env.local` (`SECRET=keep`) stays byte-identical after `gsd install --force` and never appears in `--json` output.
* **Operational closure & rollback triggers**:
  * *Monitoring signals*: `gsd verify-workspace --workspace .` (`0` blockers, `backlogit_engine_compatibility` `engine_verdict: VERIFIED`), `go test ./...` green, and `release.yml` smoke step status on next `v*` tag.
  * *Rollback triggers*: Any false-positive `CASCADE` authorization on `< 1.13.0`, `>= 2.0.0`, or unreleased `backlogit` builds, any clobber of `.env.local` / `.mcp.json` / custom `start.{ps1,sh}` tails, or any `release.yml` smoke failure.
  * *Rollback procedure*: Fast containment for engine floor is setting `backlog.verified_cascade_minor_lines: ["1.13"]` (or `[]`) in `.gsd/config.yaml`; full code rollback is `git revert -m 1 <merge_sha>` per Principle XI / P-009.
* **Review-gate capability risks & P-012 fallback requirements**:
  * `plan-review` records literal `dispatch_mode: multi-agent` and `decision: PASS` / `FAIL` via `gsd op review record-result --in-place` (`MaxPlanReviewPasses = 2`).
  * `ENGRAM_DEGRADED` and `KBDB_UNAVAILABLE` are surfaced explicitly per P-012; all reviewer personas inspect `docs/compound/` and repository files directly.
  * Unresolved operator decisions blocking execution: **none** (`PA-1..PA-9` pre-approved in operator/orchestrator intake, including `PA-7` via stash `4B6FFB62`, `PA-8` via deliberation on stash `8FE6855A`, and `PA-9` via cleanroom intake stash `F40B724D`).

## Plan Review

Review pass 5: **PASS** (plan revision 5; `dispatch_mode: multi-agent`, `decision: PASS`). See `docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md`.
