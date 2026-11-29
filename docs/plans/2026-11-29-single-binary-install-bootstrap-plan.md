---
plan_id: "single-binary-install-bootstrap"
revision: 1
title: "Single-Binary Customer gsd install Bootstrap, .bin/ Capability-Pack Provisioning, v1.13.0+ Floor Supportability, and TUI-Ready Engine"
doc_type: "plan"
source: "docs/product-specs/2026-11-29-single-binary-install-bootstrap-intent.md"
date: "2026-11-29"
created_at: "2026-11-29T22:56:00Z"
status: "draft"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
stash_entries:
  - "13A813D4"
compound_refs:
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-10-28-powershell-linux-containment-ci-counts-legacy-variable-seeding.md"
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-08-18-p015-cascade-classifier-override-deviation.md"
review_manifest: docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md
source_history:
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md"
---

# Implementation Plan: Single-Binary Customer `gsd install` Bootstrap, `.bin/` Capability-Pack Provisioning, `v1.13.0+` Baseline Supportability & TUI-Ready Engine

## Problem Frame

In a clean customer environment (no local GSD repository checkout, no pre-staged `.bin/`, and no global `~/.gsd/` state), an operator downloading a single `gsd` release binary (`gsd-windows-amd64.exe`, `gsd-linux-amd64`, or `gsd-darwin-arm64`) and running `gsd install --workspace <dir>` hits five concrete gaps across `internal/deploy`, `internal/version`, `internal/bundle`, `internal/cli`, and `internal/gates`:

1. **Missing single-binary asset bootstrap & `.gsd/` vs `.bin/` split**: `deploy.RunInstall` (`internal/deploy/deploy.go`) fails with `ExitBootstrap` when no local `gsd-assets.zip` is pre-staged unless `--bootstrap` is passed, activates runtime artifacts into `<workspace>/.gsd/` rather than `<workspace>/.bin/`, defaults `deploy.RunUpdate` (`--workspace .` without `--target-dir`) to `<workspace>/.gsd/`, checks `.gsd/` rather than `.bin/` in `version.HomeE()` (`internal/version/version.go`) and `bundle.Open()` (`internal/bundle/bundle.go`), and leaks the build host's source path via `runtime.Caller(0)` in `version.HomeE()` while `.github/workflows/release.yml` omits `-trimpath`.
2. **Advisory-only capability-pack preflight**: `deploy.RunInstall` detects `backlogit`, `engram`, and `kbdb` on `PATH` as `REPORT ONLY` (`needs-install (deferred)`) instead of provisioning verified release binaries into `<workspace>/.bin/` from declarative registry metadata (`templates/packs/capability-pack-registry.yaml`, `schemas/capability-pack-registry.schema.json`).
3. **Brittle exact-minor `"1.13"` engine lock**: `internal/gates/engine_registry.go` (`VerifiedCascadeEngineMinorLines = []string{"1.13"}` and `BacklogitEngineCompatibilityRegistry`), `internal/gates/engine_registry_test.go:738`, `.gsd/config.yaml`, `templates/policies/workflow-policies.md.tmpl` (`.github/policies/workflow-policies.md`), and `templates/skills/shipment-reconcile/SKILL.md.tmpl` (`.github/skills/shipment-reconcile/SKILL.md`) hardcode exact minor `"1.13"`, rejecting future compatible releases (`1.14.0`, `1.15.0`, `2.0.0`) as `UNVERIFIED`.
4. **Incomplete runnable workspace surfaces & dogfood `.github/` leakage**: `deploy.RunInstall` scaffolds only `.gsd/config.yaml` and `.gsd/*` `.gitignore` entries; it does not write `.bin/` / `.env*` ignore rules ahead of binary/secret creation, does not render create-only `.env.local`, `start.ps1`, `start.sh`, or non-destructive `<workspace>/.mcp.json`, and defaults `--register` to `"copilot-cli"`, where `internal/cli/cli.go` (`copyFromBundleOrTree`) copies all 20 dogfood `.github/agents/*.md` and 36 `.github/skills/*/SKILL.md` files from `gsd-assets.zip` into consumer environments instead of seeding only the 8 universal installer/tuner bootstrap files into `<workspace>/.github/`.
5. **Monolithic CLI-bound install flow**: `deploy.RunInstall` interleaves filesystem discovery, `bufio.Reader` prompting, planning, network/disk mutation, and `fmt.Fprintf` console formatting in one function rather than exposing a headless 3-stage pipeline (`InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan`) ready for future TUI integration (Stash `3D6FA629` and `47971057`).

Origin specification: `docs/product-specs/2026-11-29-single-binary-install-bootstrap-intent.md`.

---

## Requirements Trace

| Requirement / Acceptance Check | Summary | Implementation Units |
|---|---|---|
| **R1 / AC1, AC2, AC3** | Auto-fetch SHA-256-verified `gsd-assets-v<ver>.zip` when missing (unless `--offline`), activate runtime into `<workspace>/.bin/`, default `gsd update --workspace` to `<workspace>/.bin/`, prioritize `.bin/` ahead of `.gsd/` in `HomeE`/`bundle.Open`/`ResolveInstallHomeE`, and remove `runtime.Caller(0)` from production `version.HomeE()` | `U4`, `U6`, `U10` |
| **R2 / AC4** | Harden `.github/workflows/release.yml` with `-trimpath` on all cross-OS `go build` invocations and an isolated post-build `--offline --home` bootstrap smoke check | `U5` |
| **R3 / AC2, AC5** | Declarative `runtime_distribution` schema + registry metadata and stdlib provisioner installing `backlogit` (`1.13.0+`), `engram` (`0.3.0-rc.1+`, preferring stable `>= 0.3.0`), and `kbdb` (`0.3.1+`, `kbdb-*` then `graphtor-docs-*` -> `.bin/kbdb(.exe)`) into `<workspace>/.bin/` with mandatory SHA-256 + header verification, `>= baseline` retention, `--offline`, and `--skip-pack-binaries` | `U1`, `U2`, `U7`, `U10` |
| **R4 / AC6** | Replace exact `"1.13"` matching with `"1.13+"` (`>= 1.13.0` released SemVer floor) across `engine_registry.go`, tests, policy/reconcile templates & mirrors, `.gsd/config.yaml`, `.gsd/harness-manifest.yaml`, and compatibility/verification docs while preserving exact/empty-slice config overrides | `U3`, `U11`, `U12`, `U13` |
| **R5 / AC7, AC8, AC9** | Write `.gitignore` (`.bin/`, `.env`, `.env.*`, `!.env.example`, `.gsd/*`) first; render create-only `.env.local` (`0600`), `start.ps1`/`start.sh` (preserving custom tails), and non-destructive `.mcp.json` (accepting `./.bin/gsd` in `TestOperationSubstrateActivationContract`); default `--register` to `workspace` seeding only the 8 universal `.github/` bootstrap files; filter `setup-*` helpers to the universal bootstrap allowlist | `U6`, `U8`, `U10`, `U11`, `U12`, `U13` |
| **R6 / AC10** | Factor `internal/deploy` into `InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan` with `ChecklistPrompter` and `InstallObserver` interfaces and zero new third-party dependencies in `go.mod` | `U9` |

---

## Implementation Units

All behavioral code units satisfy the 2-hour rule and strict `ART-02` width isolation (`<= 3` files per behavioral task; homogeneous template/mirror and documentation units carry `batch-homogeneity:mechanical` and `complexity: low`). No unit mixes Go source, JSON schemas, templates/mirrors, CI workflows, `.gsd/` dogfood state, and documentation.

### U1 (244.001-T): Extend `capability-pack-registry.schema.json` with optional `runtime_distribution` release contract

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:none`
* **Execution posture**: test-first (`saw_red -> green_after_red` via schema validation tests)
* **Files affected** (1):
  * `schemas/capability-pack-registry.schema.json`
* **Changes**:
  * Add optional `runtime_distribution` object property under `#/definitions/pack` (`additionalProperties: false`; keep `schema_version` `const: "1.0.0"` additive, matching the `243.001-T` `testdrive` precedent for this non-`SchemaContracts` catalog schema).
  * Define required fields inside `runtime_distribution`: `repo` (`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`), `binary_name` (`^[a-z0-9][a-z0-9_-]*$`), `min_supported_version` (SemVer pattern), `baseline_tag` (`^v[0-9]+\.[0-9]+\.[0-9]+`), `archive_format` (`enum: ["raw", "zip", "tar.gz"]`), `asset_patterns` (`additionalProperties: false`, platform keys `darwin/amd64`, `darwin/arm64`, `linux/amd64`, `linux/arm64`, `windows/amd64`, `windows/arm64` mapping to `minItems: 1` string arrays), and `baseline_sha256` (mapping asset filename -> `^[0-9a-f]{64}$`).
  * Define optional `archive_binary_candidates` (`minItems: 1` array of clean executable stem names) for archives whose upstream binary stem was renamed (e.g. `["kbdb", "graphtor-docs"]`).
* **Verification**:
  * Validate `templates/packs/capability-pack-registry.yaml` (with and without `runtime_distribution` entries, plus negative malformed `repo`, bad SHA-256, and unknown `archive_format` fixtures) against `schemas/capability-pack-registry.schema.json` via `internal/jsonschema` (`go test ./internal/jsonschema/... ./internal/verifyworkspace/...`).

### U2 (244.002-T): Populate `capability-pack-registry.yaml` with verified `runtime_distribution` metadata

* **Depends on**: `U1` (`244.001-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:none`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (1):
  * `templates/packs/capability-pack-registry.yaml`
* **Changes**:
  * Add `runtime_distribution` to `backlogit` (`repo: "softwaresalt/backlogit"`, `binary_name: "backlogit"`, `min_supported_version: "1.13.0"`, `baseline_tag: "v1.13.0"`, `archive_format: "raw"`, platform `backlogit-{darwin,linux,windows}-{amd64,arm64}(.exe)` patterns, and verified `v1.13.0` 64-hex `baseline_sha256` map: `darwin-amd64` `bdd5503fa5ed320f703938118b1d84a74cc0049aa44d8195bee942f631150bab`, `darwin-arm64` `e2de482fe4e2bd88d50a41a397221ef1eee0edc84b9d4e8a0936b95baf31a5e8`, `linux-amd64` `b79c9e5fa7eaf0ab1d74b4bef1fc902c21cbf4333cf45d0e043151388dc2f6c9`, `linux-arm64` `48a36e172c3aaa907a870ce912fd846d0ac16bb0d157eaa5073667743a659878`, `windows-amd64.exe` `62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0`, `windows-arm64.exe` `b340d59f0d188daa67d1370979154d36c7f5dbaf35a1b48cbdd3700a1f133209`).
  * Add `runtime_distribution` to `agent-engram` (`repo: "softwaresalt/agent-engram"`, `binary_name: "engram"`, `min_supported_version: "0.3.0-rc.1"`, `baseline_tag: "v0.3.0-rc.1"`, `archive_format: "tar.gz"` with `.zip` auto-detected on Windows asset suffix, `archive_binary_candidates: ["engram"]`, platform patterns for `darwin/arm64`, `linux/amd64`, `windows/amd64`, and verified `v0.3.0-rc.1` `baseline_sha256` map: `aarch64-apple-darwin.tar.gz` `03805de09126c86b0f433ecbc57e207473b3ac1699cbfc7ceddd2e9b1748a817`, `x86_64-pc-windows-msvc.zip` `324bc50060646c8eaba2097b2e5019807c19b8ef3d37fe4e0581de9b04357710`, `x86_64-unknown-linux-gnu.tar.gz` `ea6cf5fd16a7a265afa12d6b5ac9992d58f9fd772d1243ec1afc5915188730fb`).
  * Add `runtime_distribution` to `kbdb` (`repo: "softwaresalt/kbdb"`, `binary_name: "kbdb"`, `min_supported_version: "0.3.1"`, `baseline_tag: "v0.3.1"`, `archive_format: "tar.gz"` with `.zip` on Windows, `archive_binary_candidates: ["kbdb", "graphtor-docs"]`, ordered `asset_patterns` trying `kbdb-{tag}-{rust_target}.*` first then `graphtor-docs-{tag}-{rust_target}.*`, and verified `v0.3.1` `baseline_sha256` map: `aarch64-apple-darwin.tar.gz` `2388161ae8359c50dc5ae1a9010dbfed7ad7d31e15889543ac94083d745b0eaf`, `x86_64-apple-darwin.tar.gz` `c635a628bc4a3c19c96e9feaa050326ea3f9154a768482d48f3674036dbb4a12`, `x86_64-pc-windows-msvc.zip` `d7105b24d8b0817faae6f9a5f3926d11de99527fdbde4d603a338d06266b946f`, `x86_64-unknown-linux-gnu.tar.gz` `08701d61e3cce1f63ac2eef64446c1095b8b4746b3078bc331d9060fc1c97267`).
  * Leave `testdrive` untouched (preserving its exact 8 keys required by `TestTestdriveCapabilityPack`).
* **Verification**:
  * `go test ./internal/verifyworkspace/... -run "TestSupportedCapabilityPacksMatchRegistry|TestTestdriveCapabilityPack"` plus JSON-schema validation of `templates/packs/capability-pack-registry.yaml` against `schemas/capability-pack-registry.schema.json`.

### U3 (244.003-T): Implement `1.13+` SemVer floor supportability in `internal/gates/engine_registry.go`

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (2):
  * `internal/gates/engine_registry.go`
  * `internal/gates/engine_registry_test.go`
* **Changes**:
  * Define `MinBacklogitVersion = "1.13.0"` and update `VerifiedCascadeEngineMinorLines = []string{"1.13+"}` and every entry's `VerifiedMinorLines` in `BacklogitEngineCompatibilityRegistry` to `[]string{"1.13+"}`.
  * Introduce `matchesEngineLineSpec(releasedVersion, minorLine string, specs []string) bool`:
    * Exact `"<major>.<minor>"` token (e.g. `"1.13"`, `"1.14"`): matches `minorLine == token` (full backward compatibility for explicit operator pins).
    * Minor-floor `"<major>.<minor>+"` token (e.g. `"1.13+"`): converts to `<major>.<minor>.0` and matches any released `X.Y.Z` build where `bundle.CompareSemver(normVer, floorVer) >= 0`.
    * SemVer-floor `">=<major>.<minor>.<patch>"` token (e.g. `">=1.13.0"`): matches any released `X.Y.Z` build where `bundle.CompareSemver(normVer, floorVer) >= 0`.
    * Optional `min_version` and `min_cascade_version` scalar string fields in `engineCompatibilityYAML` / `decodeEngineCompatibilityLayer` (decoded atomically per layer while preserving independent flat/nested/registry layer isolation and alias-cycle rejection): normalize to `">=<semver>"` when valid released SemVer, rejecting malformed values for that layer alone.
    * Keep `releasedMinorLine(version)` strict (`^v?(\d+)\.(\d+)\.(\d+)$`) so `< 1.13.0` (`1.10.1`, `1.11.0`, `1.12.0`), prereleases (`1.13.0-rc1`, `1.14.0-rc1`), `+dirty`, and `-N-gSHA` pseudo builds always evaluate to `UNVERIFIED` (`SAFE_CLOSE`).
  * Update `internal/gates/engine_registry_test.go`: verify `1.13.0`, `v1.13.2`, `1.14.0`, `1.15.0`, and `2.0.0` return `VERIFIED` on the built-in `"1.13+"` floor; `1.12.0`, `1.13.0-rc1`, `1.14.0-rc1`, `1.13.0+dirty`, and `v1.13.0-829-ga623b0af` return `UNVERIFIED`; explicit exact override `verified_cascade_minor_lines: ["1.13"]` rejects `1.14.0`; `min_version` / `min_cascade_version` YAML overrides work; and `TestEngineRegistryWorkspaceDiscovery` tests an above-floor pin vs an exact pin cleanly.
* **Verification**:
  * `go test ./internal/gates/... ./internal/shipmentclose/...` (noting `TestEngineRegistry_YAMLConfigDecouplesAcceptedVersions` passes with both `"1.13"` and `"1.13+"` in `.gsd/config.yaml`).

### U4 (244.004-T): Prioritize `<workspace>/.bin` ahead of `.gsd` in `bundle.Open` & `version.HomeE` and remove `runtime.Caller(0)` leak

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
  * In `internal/bundle/bundle.go` (`Open`): when `sourcePath` is a directory without unpacked `templates/` + `schemas/`, check `ResolveArchiveForVersion(abs, "")`, then inspect `filepath.Join(abs, ".bin")` (rejecting symlink, Windows reparse point, or non-directory `.bin` fail-closed before calling `ResolveArchiveForVersion(binSub, "")`), and fall back to `filepath.Join(abs, ".gsd")` for legacy compatibility.
  * In `internal/version/version.go` (`resolveArchiveCandidate`): probe `dir`, then `filepath.Join(dir, ".bin")` (failing closed if `.bin` is a symlink/reparse point or carries an invalid/mismatched `runtime-manifest.json`), then `filepath.Join(dir, ".gsd")`.
  * Remove the `runtime.Caller(0)` block from `version.HomeE()` so compiled binaries never probe or disclose build-host checkout paths (while `cwd` ancestor walk continues to resolve the repository root during in-tree `go test` runs).
  * Add unit tests in `internal/version/version_test.go` covering: `.bin/` priority when both `.bin/` and `.gsd/` contain valid archives, `.gsd/` legacy fallback when `.bin/` is absent, symlinked `.bin/` refusal, and absence of `runtime.Caller(0)` source-tree fallback when `cwd`, `GSD_HOME`, `os.Executable()`, and `HOME` are isolated temp directories.
* **Verification**:
  * `go test ./internal/bundle/... ./internal/version/...`

### U5 (244.005-T): Harden `.github/workflows/release.yml` with `-trimpath` and `--offline --home` bootstrap smoke check

* **Depends on**: `U4` (`244.004-T`), `U10` (`244.010-T`)
* **Cadence**: `per_task_full`
* **Wave**: `7`
* **Surface**: `harness-surface:none`
* **Execution posture**: verification-first workflow hardening
* **Files affected** (1):
  * `.github/workflows/release.yml`
* **Changes**:
  * Add `-trimpath` to all three cross-OS `go build` invocations (`linux/amd64`, `darwin/arm64`, `windows/amd64`).
  * Add a descriptive post-build step `Smoke-verify built gsd-assets bundle and offline single-binary bootstrap` before `Create or update GitHub Release`:
    * Create an isolated workspace `"$RUNNER_TEMP/smoke-ws"` outside `$GITHUB_WORKSPACE` (and copy `dist/gsd-linux-amd64` to `"$RUNNER_TEMP/smoke-bin/gsd"`) so ancestor `cwd` / `exeDir` walks cannot see the checkout's unpacked `templates/`.
    * Run `"$RUNNER_TEMP/smoke-bin/gsd" bundle list --gsd-home "$GITHUB_WORKSPACE/dist/gsd-assets-v${{ steps.version.outputs.version }}.zip" >/dev/null`.
    * Run `"$RUNNER_TEMP/smoke-bin/gsd" install --workspace "$RUNNER_TEMP/smoke-ws" --preset starter --register none --offline --home "$GITHUB_WORKSPACE/dist/gsd-assets-v${{ steps.version.outputs.version }}.zip"`, and verify `"$RUNNER_TEMP/smoke-ws/.bin/gsd"`, `"$RUNNER_TEMP/smoke-ws/.bin/gsd-assets-v${{ steps.version.outputs.version }}.zip"`, and `"$RUNNER_TEMP/smoke-ws/.bin/runtime-manifest.json"` exist.
  * Preserve SHA-pinned actions and `persist-credentials: false` per `ci-security.instructions.md`.
* **Verification**:
  * YAML syntax check + action-SHA pin check + local execution of the exact `gsd bundle build` and `gsd install --offline --home` smoke sequence (`go test ./internal/cli/... ./internal/deploy/...`).

### U6 (244.006-T): Single-binary GSD `.bin/` bootstrap, `.gitignore` pre-write & `RunUpdate` `.bin/` default

* **Depends on**: `U4` (`244.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/deploy.go`
  * `internal/deploy/activate.go`
  * `internal/deploy/deploy_test.go`
* **Changes**:
  * Add `Offline bool`, `SkipPackBinaries bool`, `ReleaseURL string`, and `PackReleaseBaseURL string` to `InstallOptions` (setting `SkipPackBinaries: true` on existing non-network `Preset: "full"` / `Packs: "all"` / `Packs: "backlogit,..."` test fixtures in `deploy_test.go` so `U7` stays strictly within its 3-file budget and unit tests never make live `github.com` requests).
  * Update `ResolveInstallHomeE(explicitHome, workspace)` to check `<workspace>/.bin` ahead of `<workspace>/.gsd`.
  * Update `RunUpdate` default `targetDir` (when `opts.TargetDir == ""`) from `filepath.Join(baseWs, ".gsd")` to `filepath.Join(baseWs, ".bin")`, and update `RunInstall` runtime activation directory from `<ws>/.gsd` to `<ws>/.bin`.
  * Expand `runtimeIgnoreRules` (`EnsureWorkspaceRuntimeIgnoreRules`) to include `.bin/`, `.env`, `.env.*`, `!.env.example` alongside existing `.gsd/*` runtime rules, and execute `EnsureWorkspaceRuntimeIgnoreRules(wsAbs, "")` **before** activating binaries or scaffolding files (when `!opts.DryRun`).
  * Single-binary release bootstrap: when `ResolveInstallHomeE` returns `""` (no local matching `gsd-assets-v<version.Version>.zip` found):
    * If `opts.Offline` is true: fail closed immediately with `ExitBootstrap` and make zero HTTP requests.
    * If `opts.Offline` is false (and `!opts.DryRun`): acquire activation lock on `<ws>/.bin`, validate `ReleaseURL` (`validateReleaseEndpointURL`, HTTPS or loopback HTTP only), construct immutable tag URL `buildImmutableTagAssetBaseURL(baseURL, "v"+bundle.NormalizeSemver(version.Version))`, download `SHA256SUMS` + `gsd-assets-v<ver>.zip` into `<ws>/.bin/staging/`, verify `gsd-assets-v<ver>.zip` SHA-256 against `SHA256SUMS` (fail closed on missing entry or mismatch), stage running `os.Executable()` (or download matching platform binary if self-executable matches neither `SHA256SUMS` nor valid header), validate `ValidateExecutableHeader` and `bundle.ValidateCompleteness`, and atomically activate `gsd(.exe)`, `gsd-assets-v<ver>.zip`, `gsd-assets.zip`, and `runtime-manifest.json` in `<ws>/.bin/`.
  * Update `deploy_test.go` for `<ws>/.bin/` runtime activation + `RunUpdate` default target, and add `httptest` coverage for single-binary auto-fetch, SHA-256 mismatch refusal, HTTPS-to-HTTP redirect downgrade refusal, and `--offline` fail-closed.
* **Verification**:
  * `go test ./internal/deploy/...`

### U7 (244.007-T): Capability-pack binary provisioner (`backlogit`, `engram`, `kbdb` -> `<workspace>/.bin/`)

* **Depends on**: `U2` (`244.002-T`), `U6` (`244.006-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/packbins.go`
  * `internal/deploy/packbins_test.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * Extend `loadPackRegistry` structs in `internal/deploy/deploy.go` to decode `runtime_distribution` and wire `ProvisionSelectedPackBinaries` into `RunInstall` using `SkipPackBinaries` and `PackReleaseBaseURL` added in `U6`.
  * Implement `internal/deploy/packbins.go`:
    * **Contained `.bin/` version probe**: inspect `<ws>/.bin/<binary_name>(.exe)` first via `ops.ResolveContainedPath` + `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` (never following symlinks/junctions), run `--version` via `ops.ExecFixedArgv` with 5s timeout, extract SemVer token, and compare via `bundle.CompareSemver(installedVer, dist.MinSupportedVersion)`:
      * `>= 0`: retain (`Action: "retained"`, `RecommendedAction: "retain-present"`), never downgrade, zero network calls.
      * `< 0` or absent: if `opts.Offline` -> fail closed (`ExitBootstrap`); if `opts.SkipPackBinaries` -> skip cleanly; otherwise download and install/upgrade.
    * **Release resolution (`>= min_supported_version`, stable-preferred)**: query GitHub Releases API (`/repos/{owner}/{repo}/releases?per_page=20` or `/releases/latest`, attaching `Authorization: Bearer <token>` from `GITHUB_TOKEN`/`GH_TOKEN` **only** when the request host is `api.github.com` or an explicit loopback test host, and stripping `Authorization` on any cross-host redirect!). Select the highest non-draft release `>= min_supported_version`, preferring stable releases over prereleases once any stable `>= min_supported_version` exists (so `agent-engram` uses `v0.3.0-rc.1` today and automatically prefers `v0.3.0` as soon as tagged). Fall back to immutable `dist.BaselineTag` direct URL when API returns 403/429 rate-limit or when `/releases/latest` is older than a prerelease baseline.
    * **Mandatory SHA-256 verification**: verify downloaded asset bytes against `SHA256SUMS` asset in the selected release, GitHub Release API asset `digest: "sha256:<64hex>"`, or `dist.BaselineSHA256[assetName]` when installing `dist.BaselineTag`. Fail closed (`ErrChecksumRequired` / `ErrChecksumMismatch`) if no digest source resolves or digest mismatches.
    * **Safe Go stdlib extraction & atomic activation**: support `raw`, `.zip` (`archive/zip`), and `.tar.gz` (`compress/gzip` + `archive/tar`) in `<ws>/.bin/staging/`: enforce `maxArchiveEntries = 64` and `maxExtractedBinaryBytes = 256 << 20`, reject any archive entry with `..`, leading `/` or `\`, drive colon, symlink/hardlink/device/FIFO mode, match basename against `dist.ArchiveBinaryCandidates` in declared priority order (`kbdb(.exe)` first, `graphtor-docs(.exe)` fallback -> written as `<ws>/.bin/kbdb(.exe)`), run `ValidateExecutableHeader(stagedExe, runtime.GOOS)`, and atomically install `<ws>/.bin/<binary_name>(.exe)` (`0o755`) via `ops.AtomicWriteFile`. Never download KBDB HuggingFace model weights.
  * Add comprehensive `httptest` tests in `internal/deploy/packbins_test.go` covering `backlogit` raw, `engram` `.zip`/`.tar.gz` (`v0.3.0-rc.1` fallback + `v0.3.0` stable preference), `kbdb` `graphtor-docs-v0.3.1` -> `kbdb(.exe)` rename, `>= baseline` retention (`1.14.0` retained), `< baseline` upgrade (`1.12.0` -> `1.13.0`), digest mismatch refusal, zip-slip/tar-slip/symlink archive rejection, cross-host auth header stripping, and `--offline` fail-closed.
* **Verification**:
  * `go test ./internal/deploy/...`

### U8 (244.008-T): Scaffold `.env.local`, `start.{ps1,sh}`, `.mcp.json`, and 8-file `.github/` bootstrap seed

* **Depends on**: `U7` (`244.007-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/scaffold_surfaces.go`
  * `internal/deploy/scaffold_surfaces_test.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * **Create-only `.env.local` (`0o600`)**: render from bundled `templates/scripts/.env.local.tmpl` (`{{PROJECT_NAME}}`, `{{WORKSPACE_ROOT}}`, and `{{KBDB_ENV_BLOCK}}` setting `# KBDB_EMBED_MODEL_DIR=.kbdb/models/all-MiniLM-L6-v2` / `KBDB_EMBED_MODEL_DIR=.kbdb/models/all-MiniLM-L6-v2` when `kbdb` is selected, empty when unselected) **only** when `<ws>/.env.local` does not exist. Never overwrite an existing `.env.local` even when `opts.Force` is true; refuse symlink/reparse targets.
  * **Native Go `start.ps1` (`0o644`) & `start.sh` (`0o755`) rendering**: render from bundled `templates/scripts/start.{ps1,sh}.tmpl` resolving `{{PROJECT_NAME}}`, `{{COPILOT_EXE_PATH}}` (`"copilot"`), `{{COPILOT_CLI_ARGS_PS1}}` / `{{COPILOT_CLI_ARGS_SH}}` (`""`), and `{{ENABLED_SIDECARS_PS1}}` / `{{ENABLED_SIDECARS_SH}}` from `selectedPacks` (`backlogit`, `engram` for `agent-engram`, `kbdb`). Before writing over an existing `start.ps1` or `start.sh`, inspect via `startupscript.ClassifyStartupScript` and splice any `status == "customized"` tail onto the newly rendered script body (creating a `.bak` backup when overwriting an existing non-identical script with `--force`, and preserving customized scripts untouched when `!opts.Force` or updating with preserved tail). Emit pure LF (`\n`) for `start.sh`.
  * **Non-destructive `<ws>/.mcp.json` create/merge**: parse existing `<ws>/.mcp.json` if present (refusing symlink/reparse or malformed JSON fail-closed without clobbering); preserve all unrelated top-level keys and user-defined `mcpServers` entries; upsert `mcpServers.gsd` (`type: "stdio"`, `command: "./.bin/gsd.exe"` on Windows or `"./.bin/gsd"` on POSIX, `args: ["mcp"]`, `env: {"GSD_MCP_DEFAULT_FORMAT": "toon"}`, `tools: ops.DefaultRegistry().ProjectionAllowlist()`); add `mcpServers.engram` (`type: "stdio"`, `command: "./.bin/engram(.exe)"`, `args: ["shim"]`, `tools: ["*"]`) when `agent-engram` is selected (if absent or `--force`) and `mcpServers.kbdb` (`type: "stdio"`, `command: "./.bin/kbdb(.exe)"`, `args: ["serve", "--read-only"]`, `tools: ["*"]`) when `kbdb` is selected (if absent or `--force`); **never** add `backlogit` to `.mcp.json`.
  * **8-file `.github/` universal bootstrap seed & `--register workspace` default**: accept `"workspace"` in `validateRegister` and make `"workspace"` the default when `opts.Register == ""`. Export `UniversalBootstrapFiles` listing the exact 8 bundle paths:
    1. `.github/agents/auto-mergeinstall.agent.md`
    2. `.github/agents/auto-tune.agent.md`
    3. `.github/skills/workspace-discovery/SKILL.md`
    4. `.github/skills/install-harness/SKILL.md`
    5. `.github/skills/tune-harness/SKILL.md`
    6. `.github/skills/verify-harness/SKILL.md`
    7. `.github/prompts/install-harness.prompt.md`
    8. `.github/prompts/tune-harness.prompt.md`
    When `opts.Register == "workspace"`, seed missing files from those 8 paths into `<ws>/.github/` (with symlink/reparse containment checks; on `--force`, back up existing files to `<path>.<stamp>.bak` before refreshing; without `--force`, leave existing files untouched). Also include `backlog:\n  tool: "backlogit"\n  verified_cascade_minor_lines:\n    - "1.13+"\n  verified_minor_lines:\n    - "1.13+"` in newly scaffolded `.gsd/config.yaml` when `backlogit` is selected.
  * Add thorough unit tests in `internal/deploy/scaffold_surfaces_test.go` verifying `.gitignore`-first ordering, `.env.local` `0600` create-only invariance under `--force`, `start.{ps1,sh}` custom-tail preservation, `.mcp.json` non-destructive user-server preservation + zero `backlogit` entry + `ProjectionAllowlist()` parity, and exact 8-file `.github/` seeding (zero `_ship`/`_stage`/`_orchestrator` files written).
* **Verification**:
  * `go test ./internal/deploy/... ./internal/startupscript/... ./internal/verifyworkspace/... -run "Test|TestTestdriveCapabilityPack"`

### U9 (244.009-T): Factor `internal/deploy` into TUI-ready `InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan`

* **Depends on**: `U8` (`244.008-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/deploy/engine.go`
  * `internal/deploy/engine_test.go`
  * `internal/deploy/deploy.go`
* **Changes**:
  * Introduce UI-agnostic Footstep Architecture types and functions in `internal/deploy/engine.go` (using Go stdlib only — zero new dependencies in `go.mod` per Principle VI):
    * `WorkspaceInspection`: captures workspace containment status, prerequisite statuses (`git`, `gh`, optional CLI), resolved local `gsd_home` (if any), existing `.bin/` GSD runtime manifest, per-pack `PackDetection` (including `.bin/` version vs `min_supported_version`), and existing surface states (`.gitignore`, `.gsd/config.yaml`, `.env.local`, `start.ps1`, `start.sh`, `.mcp.json`, 8 `.github/` bootstrap files, `.gsd/harness-manifest.yaml`).
    * `ChecklistPrompter` interface (`SelectPacks(ctx context.Context, inspection *WorkspaceInspection) ([]PackDetection, []string, error)`) with `StdinChecklistPrompter` and `NonInteractiveChecklistPrompter`.
    * `BootstrapAction` (`ID`, `Phase`, `Summary`, `TargetPath`, `WillMutate`, `Reason`) and `BootstrapPlan` (`Workspace`, `Preset`, `Register`, `Offline`, `SkipPackBinaries`, `DryRun`, `Force`, `SelectedPacks`, `PackChecklist`, `Actions`).
    * `InstallObserver` interface (`OnActionStart(action BootstrapAction)`, `OnActionComplete(action BootstrapAction, status string, err error)`) with CLI stream observer and no-op/JSON observer.
    * `InspectWorkspace(ctx context.Context, opts InstallOptions) (*WorkspaceInspection, int, error)`, `BuildBootstrapPlan(ctx context.Context, inspection *WorkspaceInspection, opts InstallOptions, prompter ChecklistPrompter) (*BootstrapPlan, int, error)`, and `ExecuteBootstrapPlan(ctx context.Context, plan *BootstrapPlan, opts InstallOptions, observer InstallObserver) (*InstallReport, int)`.
  * Rewire `RunInstall` as a thin composition over `InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan`, extending `InstallReport` additively with `BinDir string`, `ProvisionedBinaries []ProvisionedBinaryReport`, and `PlannedActions []BootstrapAction` while keeping all existing `InstallReport` JSON fields backward-compatible.
  * Add unit tests in `internal/deploy/engine_test.go` driving each stage independently with custom mock `ChecklistPrompter` and `InstallObserver` implementations (proving a future BubbleTea TUI can inspect, render a plan preview, toggle packs, and observe step-by-step progress with zero stdout scraping).
* **Verification**:
  * `go test ./internal/deploy/...`

### U10 (244.010-T): Wire CLI install flags, restrict `setup-*` helpers to universal allowlist & accept `./.bin/gsd` in substrate contract test

* **Depends on**: `U9` (`244.009-T`)
* **Cadence**: `per_task_full`
* **Wave**: `6`
* **Surface**: `harness-surface:harness-architect`
* **Execution posture**: test-first (`saw_red -> green_after_red`)
* **Files affected** (3):
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
  * `internal/verifyworkspace/operation_substrate_contract_test.go`
* **Changes**:
  * In `internal/cli/cli.go`:
    * Update `runInstall` default `Register` from `"copilot-cli"` to `"workspace"`, and parse `--offline`, `--skip-pack-binaries`, and `--release-url <url>` flags (updating `InstallUsage` and `UpdateUsage` help text to reflect `<workspace>/.bin` default target and `--register workspace`).
    * Harden `runSetupCopilotCLIWithHome`, `runSetupClaudeWithHome`, and `runSetupCodexWithHome` (`copyFromBundleOrTree`) to filter copied `.github/agents` and `.github/skills` strictly against `deploy.UniversalBootstrapFiles` (`auto-mergeinstall.agent.md`, `auto-tune.agent.md`, and skills `workspace-discovery`, `install-harness`, `tune-harness`, `verify-harness`), so GSD's Go-dogfood `_orchestrator.agent.md`, `_stage.agent.md`, `_ship.agent.md`, `subagents/*`, and internal skills never leak into consumer environments even when an operator explicitly passes `--register copilot-cli|claude|codex` or runs `gsd setup-*`.
  * In `internal/verifyworkspace/operation_substrate_contract_test.go` (`TestOperationSubstrateActivationContract`): accept `"./.bin/gsd"` alongside `"gsd"` and `"./.bin/gsd.exe"` for `mcpServers.gsd.command`.
  * Add tests in `internal/cli/cli_test.go` covering `gsd install --offline`, `--skip-pack-binaries`, `--release-url`, default `--register workspace`, `gsd update --workspace <ws> --dry-run --json` targeting `<ws>/.bin`, and `setup-copilot-cli` / `setup-claude` / `setup-codex` copying only universal bootstrap artifacts (asserting `_ship.agent.md`, `_stage.agent.md`, and `build-feature/SKILL.md` are excluded).
* **Verification**:
  * `go test ./internal/cli/... ./internal/verifyworkspace/... ./cmd/gsd/...`

### U11 (244.011-T): Synchronize `1.13+` floor and single-binary install guidance across policy and skill templates/mirrors

* **Depends on**: `U3` (`244.003-T`), `U10` (`244.010-T`)
* **Cadence**: `per_task_full`
* **Wave**: `7`
* **Surface**: `harness-surface:none` (`batch-homogeneity:mechanical`, `complexity: low`)
* **Execution posture**: mechanical template-mirror parity update
* **Files affected** (6):
  * `templates/policies/workflow-policies.md.tmpl`
  * `.github/policies/workflow-policies.md`
  * `templates/skills/shipment-reconcile/SKILL.md.tmpl`
  * `.github/skills/shipment-reconcile/SKILL.md`
  * `.github/skills/install-harness/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Update P-015 in `templates/policies/workflow-policies.md.tmpl` and `.github/policies/workflow-policies.md` (plus a policy version-history row): update `"Verified engine-semantics lines: \`1.13+\`"` (baseline `v1.13.0` / commit `5d47e8d` SemVer floor `>= 1.13.0` for released `X.Y.Z` builds via `VerifiedCascadeEngineMinorLines` and `BacklogitEngineCompatibilityRegistry`, while `< 1.13.0` and prerelease/`+dirty`/pseudo builds remain `UNVERIFIED` -> `SAFE_CLOSE`).
  * Update `templates/skills/shipment-reconcile/SKILL.md.tmpl` and `.github/skills/shipment-reconcile/SKILL.md` in lockstep to cite `"Verified engine-semantics lines: \`1.13+\`"` (`>= 1.13.0` released floor anchored at `v1.13.0` / `5d47e8d`).
  * Update `.github/skills/install-harness/SKILL.md` to document that `gsd install` pre-provisions `<workspace>/.bin/` (`gsd`, `gsd-assets-v<ver>.zip`, and selected `backlogit`, `engram`, `kbdb` binaries), `.gitignore`, create-only `.env.local`, `start.{ps1,sh}`, `.mcp.json`, and the 8 universal `.github/` bootstrap files before `/install-harness` runs workspace discovery and harness composition.
  * Refresh LF-normalized staged git-blob SHA-256 checksums (`git cat-file blob :<path>`) in `.gsd/harness-manifest.yaml` for `.github/policies/workflow-policies.md`, `.github/skills/shipment-reconcile/SKILL.md`, and `.github/skills/install-harness/SKILL.md` in the same commit so `VerifyWorkspaceMap` passes at `U11` while `gates.ComputeOwnedPathsDigest` entry-scoped manifest hashing preserves `U11`'s receipt when `U12` updates `.gsd/config.yaml`.
  * Ensure all Markdown files preserve LF line endings, valid YAML frontmatter, zero unresolved `{{VARIABLE}}` placeholders in `.github/` mirrors, and MD001/MD025/MD041 heading compliance.
* **Verification**:
  * `gsd verify-workspace --workspace .`, `go test ./internal/frontmatter/... ./internal/markdownlintscope/...`, and `gsd gate line-endings`.

### U12 (244.012-T): Update `.gsd/config.yaml` to `1.13+` floor and refresh `.gsd/harness-manifest.yaml` config checksum

* **Depends on**: `U3` (`244.003-T`), `U11` (`244.011-T`)
* **Cadence**: `per_task_full`
* **Wave**: `8`
* **Surface**: `harness-surface:none`
* **Execution posture**: deterministic config + manifest checksum synchronization
* **Files affected** (2):
  * `.gsd/config.yaml`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * In `.gsd/config.yaml`: update `backlog.verified_cascade_minor_lines` and `backlog.verified_minor_lines` from `["1.13"]` to `["1.13+"]`.
  * Stage `.gsd/config.yaml` and compute its raw LF git-blob SHA-256 digest via subprocess (`git cat-file blob :.gsd/config.yaml` — never via PowerShell `>` or `Out-File` redirection per `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md`), updating `config_hash` and the `artifacts` entry for `.gsd/config.yaml` in `.gsd/harness-manifest.yaml`.
* **Verification**:
  * `gsd verify-workspace --workspace .` and `go test ./internal/gates/... ./internal/verifyworkspace/...`

### U13 (244.013-T): Align customer installation, startup, and backlogit compatibility documentation

* **Depends on**: `U10` (`244.010-T`), `U11` (`244.011-T`)
* **Cadence**: `per_task_full`
* **Wave**: `8`
* **Surface**: `harness-surface:none` (`batch-homogeneity:mechanical`, `complexity: low`)
* **Execution posture**: documentation synchronization & link/heading verification
* **Files affected** (6):
  * `README.md`
  * `docs/installation.md`
  * `docs/getting-started.md`
  * `docs/environment-setup.md`
  * `docs/backlogit-compatibility-matrix.md`
  * `docs/engine-line-verification.md`
* **Changes**:
  * Update `README.md`, `docs/installation.md`, `docs/getting-started.md`, and `docs/environment-setup.md` to document the single-binary customer `gsd install --workspace <dir>` workflow (`<workspace>/.bin/` activation of `gsd` + `gsd-assets-v<ver>.zip` + `backlogit`/`engram`/`kbdb`, `--offline` and `--skip-pack-binaries` flags, `--register workspace` default, create-only `.env.local`, Go-rendered `start.{ps1,sh}`, `.mcp.json` merge, and immediate `./start.ps1` -> `/install-harness` handoff, noting KBDB HuggingFace embedding weights remain owned by `kbdb` setup/sync).
  * Update `docs/backlogit-compatibility-matrix.md` and `docs/engine-line-verification.md` (with `ms.date: 2026-11-29`) to document the `"1.13+"` (`>= 1.13.0` released build) SemVer floor semantics, retired `< 1.13.0` lines (`1.10`, `1.11`, `1.12`), rejection of unreleased/prerelease/`+dirty` builds on `CASCADE`, and optional exact/empty-slice workspace override escape hatches.
  * Ensure MD001/MD025/MD041 heading hierarchy, valid frontmatter, and zero unescaped `|` characters inside inline code spans in Markdown tables.
* **Verification**:
  * `go test ./internal/frontmatter/... ./internal/markdownlintscope/... ./internal/detectors/...` and `gsd gate check`.

---

## Dependency Graph

* **Wave 1 (Independent foundations)**:
  * `U1` (`schemas/capability-pack-registry.schema.json`)
  * `U3` (`internal/gates/engine_registry.go` + test)
  * `U4` (`internal/bundle/bundle.go` + `internal/version/version.go` + test)
* **Wave 2 (Registry data & core `.bin/` deploy bootstrap)**:
  * `U2` depends on `U1`
  * `U6` depends on `U4`
* **Wave 3 (Capability-pack binary provisioner)**:
  * `U7` depends on `U2`, `U6`
* **Wave 4 (Runnable workspace surfaces)**:
  * `U8` depends on `U7`
* **Wave 5 (TUI-ready 3-stage Footstep engine)**:
  * `U9` depends on `U8`
* **Wave 6 (CLI flags, `setup-*` allowlist & substrate contract test)**:
  * `U10` depends on `U9`
* **Wave 7 (CI release workflow smoke check & synchronized policy/skill templates + mirrors)**:
  * `U5` depends on `U4`, `U10` (so `gsd install --offline --home` in `release.yml` executes against the wired CLI flag)
  * `U11` depends on `U3`, `U10`
* **Wave 8 (Dogfood `.gsd/` config/manifest checksums & customer docs)**:
  * `U12` depends on `U3`, `U11`
  * `U13` depends on `U10`, `U11`

Graph is a strict DAG with zero cycles.

---

## Decisions and Rationale

* **D1 — `.bin/` primary runtime directory with `.gsd/` read-fallback**: `AGENTS.md` Core Rule 1 establishes `<workspace>/.bin/` as the canonical owner of workspace-local executables (`gsd`, `backlogit`, `engram`, `kbdb`). Placing `gsd(.exe)`, `gsd-assets-v<ver>.zip`, `gsd-assets.zip`, and `runtime-manifest.json` in `<workspace>/.bin/` consolidates all binaries in one PATH-prepended directory while retaining `.gsd/` read-fallback in `version.HomeE()`, `bundle.Open()`, and `ResolveInstallHomeE()` so existing `.gsd/` installations keep working seamlessly until updated.
* **D2 — Remove `runtime.Caller(0)` from production `version.HomeE()` + add `-trimpath` to `release.yml`**: `runtime.Caller(0)` embeds the build machine's filesystem path into the binary unless `-trimpath` is set, and on a developer machine where the source checkout still exists on disk, a standalone binary tested in a clean customer directory silently falls back to the source checkout instead of exercising customer single-binary resolution. Removing `runtime.Caller(0)` from `HomeE()` and adding `-trimpath` eliminates both path disclosure and false-green devbox testing, while `cwd` ancestor walk preserves `version.Home()` in-repo `go test` behavior.
* **D3 — Stdlib-only archive extraction + triple-layered SHA-256 verification**: Go's standard library (`archive/zip`, `archive/tar`, `compress/gzip`, `crypto/sha256`) handles `.zip` and `.tar.gz` extraction cleanly without adding external dependencies (Principle I & Principle VI). Because `agent-engram` `v0.3.0-rc.1` publishes GitHub Release API `digest` fields without a standalone `SHA256SUMS` file while `backlogit` and `kbdb` publish both `SHA256SUMS` and API `digest`, supporting `SHA256SUMS` -> GitHub Release API `digest` -> pinned `baseline_sha256` (for `baseline_tag` fallback under unauthenticated API rate limits) guarantees fail-closed cryptographic verification across every pack.
* **D4 — `"1.13+"` SemVer floor with preserved exact/empty overrides**: Backlogit `1.13.0` (`5d47e8d`) stabilized flat-cascade shipment closure and single-artifact archival. Supporting `"1.13+"` (`>= 1.13.0` for released `X.Y.Z` builds) prevents future `backlogit` minor/major releases from breaking `CASCADE` or emitting false warnings, while keeping `releasedMinorLine` strict (rejecting prereleases, `+dirty`, and `-N-gSHA` dev builds) and preserving exact `"1.13"` / empty `[]` YAML overrides if an operator ever needs to quarantine a specific future release.
* **D5 — Headless Footstep Engine (`InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan`)**: Separating read-only inspection, selection/planning, and observed execution now satisfies Constitution Principle VI (no premature `bubbletea`/`huh` dependency before Stash `3D6FA629` deliberation) while guaranteeing zero throwaway code when TUI rendering wraps the engine.
* **D6 — Release & PR Topology (`workflow.pr_mode: "combined"`, `74AF1E14`)**: Per `.gsd/config.yaml` (`workflow.pr_mode: "combined"`), Stage commits staged planning/backlog/memory artifacts onto clean semantic branch `feat/single-binary-install-bootstrap` and hands that branch to one fresh Ship session for implementation -> one Draft PR -> Phase 2 in-branch `close-bundle` -> `gh pr ready` -> one merge commit (P-009).

---

## Risks and Caveats

* **Risk 1 — Foreign dirty working-tree files in this dogfood workspace (`P-011`)**: `.mcp.json`, `start.ps1`, `references/*`, and `tools/mcp/*` have pre-existing uncommitted operator modifications in the working tree.
  * *Mitigation*: None of `U1..U13` touch root `.mcp.json`, root `start.ps1`, `references/*`, or `tools/mcp/*` in this dogfood repository (`U8` scaffolds `<targetWorkspace>/.mcp.json` and `<targetWorkspace>/start.ps1` inside target customer/temp workspaces via `internal/deploy/scaffold_surfaces.go`, while `U10` updates `internal/verifyworkspace/operation_substrate_contract_test.go`). Both Stage and Ship commit strictly via literal pathspecs and verify foreign dirty paths remain byte-identical.
* **Risk 2 — Unauthenticated GitHub API rate limits (60 req/hr) on customer machines**: Querying `api.github.com/repos/.../releases` without a token can hit HTTP 403/429 on shared NAT IPs.
  * *Mitigation*: `packbins.go` uses `GITHUB_TOKEN` / `GH_TOKEN` when present (restricted to `api.github.com` / configured loopback origin, never leaked across redirects) and falls back to `/releases/latest` HTTP `Location` redirect probing (zero API quota) + `baseline_tag` direct download verified against `SHA256SUMS` or pinned `baseline_sha256`.
* **Risk 3 — Malicious or malformed release archives (zip-slip, tar-slip, symlinks, decompression bombs)**:
  * *Mitigation*: Reject any archive entry containing `..`, leading `/` or `\`, drive colon, or non-regular file mode (`ModeSymlink`, hardlink, device, FIFO); cap compressed download size (`256 MiB`), archive entry count (`64`), and decompressed binary read (`io.LimitReader` `256 MiB + 1`); verify SHA-256 **before** opening the archive; and verify PE/ELF/Mach-O magic headers **before** atomic activation.
* **Risk 4 — Existing `go test` suites calling `deploy.RunInstall` with `Preset: "full"` in hermetic CI**:
  * *Mitigation*: Update existing non-network `deploy_test.go` test cases that pass `Preset: "full"` / `Packs: "all"` without a mock release server to set `SkipPackBinaries: true`, while testing full binary provisioning against local `httptest.Server` instances in `packbins_test.go`.
* **Risk 5 — Windows CRLF remangling when refreshing `.gsd/harness-manifest.yaml` checksums (`115-S` learning)**:
  * *Mitigation*: `U12` computes checksums strictly from staged LF git blobs via `git cat-file blob :<path>` in a direct subprocess without shell redirection (`>` or `Out-File`).

---

## Plan Hardening Signals

* **public API, schema, or contract change**: **present** — extends `schemas/capability-pack-registry.schema.json` (`runtime_distribution`), adds CLI flags (`--offline`, `--skip-pack-binaries`, `--release-url`), changes default `--register` to `workspace` and `gsd update --workspace` default target to `<workspace>/.bin/`, and updates P-015 / `engine_registry.go` from exact `"1.13"` to `"1.13+"` SemVer floor.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — downloads and executes third-party capability-pack binaries (`backlogit`, `engram`, `kbdb`) and `gsd-assets-v<ver>.zip` from GitHub Releases, handles optional `GITHUB_TOKEN`/`GH_TOKEN` headers, extracts `.zip`/`.tar.gz` archives, and scaffolds `.env.local` (`0600`) and `.mcp.json`.
* **migration, backfill, destructive data/config action, or irreversible step**: **present** — transitions default runtime target from `.gsd/` to `.bin/` (with `.gsd/` read-fallback preserved) and safeguards operator-owned `.env.local`, `.mcp.json`, `.gsd/config.yaml`, and custom `start.{ps1,sh}` tails against destructive overwrite.
* **external integration, operator checkpoint, or external dependency**: **present** — integrates with GitHub Releases endpoints (`softwaresalt/GSD`, `softwaresalt/backlogit`, `softwaresalt/agent-engram`, `softwaresalt/kbdb`) and `.github/workflows/release.yml`.
* **high runtime, rollout, or rollback risk**: **present** — touches `gsd install`, `gsd update`, `version.HomeE()`, `bundle.Open()`, and `engine_registry.go` cascade-close verification.

Requires plan hardening: yes

---

## Runtime Verification and Closure

| Unit(s) | Runtime Surface Changed? | Runtime Verification Required Before Absorption | Operational Closure Expectations |
|---|---|---|---|
| `U1`, `U2` | No (schema & YAML catalog) | Schema validation + `TestSupportedCapabilityPacksMatchRegistry` + `TestTestdriveCapabilityPack` | Included in `verify-workspace` gate |
| `U3` | Yes (`gsd gate` / `cascade-close` / `verify-workspace` engine check) | Run `gsd verify-workspace --workspace .` and `go test ./internal/gates/...` confirming `v1.13.0` (`5d47e8d`) and `1.14.0+` report `VERIFIED` while `1.12.0` and `1.13.0-rc1` report `UNVERIFIED` | Record `engine_verdict: VERIFIED` and `"1.13+"` floor parity across all 4 single-source-of-truth artifacts |
| `U4`, `U6`, `U7`, `U8`, `U9`, `U10` | Yes (`gsd install`, `gsd update`, `gsd home`, `gsd bundle`, `gsd setup-*`) | Build `gsd(.exe)` into a clean temp dir outside the repo and execute: (1) `gsd install --workspace <tmpWs> --offline` -> fails closed (`ExitBootstrap`); (2) `gsd install --workspace <tmpWs> --release-url <httptest/local>` -> activates `.bin/gsd(.exe)` + `.bin/gsd-assets-v<ver>.zip` + `runtime-manifest.json`, writes `.gitignore`, `.env.local` (`0600`), `start.{ps1,sh}`, `.mcp.json`, and exact 8 `.github/` bootstrap files; (3) re-run with customized `.env.local`, `.mcp.json`, and `start.ps1` tail (`--force`) -> confirms zero clobbering | Closure artifact records CLI command-validator probes, rollback procedure (`git revert -m 1 <merge_sha>` + `.bin/*.old` / `runtime-manifest.json` rollback fields), owner (`operator`), and immediate post-merge validation window |
| `U5` | Yes (`.github/workflows/release.yml` tag-release pipeline) | Execute the exact `-trimpath` build + `gsd bundle build` + isolated `gsd install --offline --home` smoke sequence locally during runtime verification | Next `v*` tag push exercises the automated smoke gate prior to `gh release create/upload` |
| `U11`, `U12`, `U13` | No (templates, mirrors, dogfood config/manifest, docs) | `gsd verify-workspace --workspace .` (0 blockers) + `gsd gate line-endings` + `gsd gate check` | Manifest checksums verified against raw LF staged git blobs |

---

## Plan Hardening

### 1. Hardening Confirmation and Risk Triggers

Hardening is **required** (`Requires plan hardening: yes`). Five risk triggers apply: (1) supply-chain network acquisition and archive extraction of native executables into `<workspace>/.bin/`, (2) credential-bearing `GITHUB_TOKEN`/`GH_TOKEN` HTTP requests to GitHub API endpoints, (3) workspace containment and non-clobber invariants over secret/user-customized files (`.env.local`, `.mcp.json`, `start.{ps1,sh}`, `.gsd/config.yaml`), (4) `.bin/` ahead of `.gsd/` resolution precedence + removal of `runtime.Caller(0)` in `version.HomeE()`, and (5) widening P-015 backlogit engine compatibility from exact `"1.13"` to SemVer floor `"1.13+"`.

### 2. Reinforced Instructions and Compound Learnings Consulted

* **Instructions enforced**:
  * `.github/instructions/constitution.instructions.md` (Principles I Safety-First Go, II Test-First Development, III Workspace Isolation, IV CLI Workspace Containment, VI Single Responsibility — zero speculative TUI deps, XI Merge Commit History Preservation)
  * `.github/instructions/strict-safety.instructions.md` (closed-enum `ProposedAction` / `ActionRisk` / `ActionResult` contract)
  * `.github/instructions/go.instructions.md` (Go 1.22+ idioms, explicit sentinel error wrapping, `context.Context` propagation, stdlib preference)
  * `.github/instructions/ci-security.instructions.md` & `.github/instructions/workflows.instructions.md` (SHA-pinned actions, `persist-credentials: false`, least-privilege job permissions, `-trimpath`)
* **Compound learnings applied**:
  * `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` — Verified `schemas/capability-pack-registry.schema.json` is an unregistered catalog schema (not in `schemacontracts.SchemaContracts` and has no `schemas/capability-pack-registry/` snapshot directory), matching `243.001-T`; `schemas/harness-config/*.schema.json` requires zero edits because `backlog` allows `verified_cascade_minor_lines` / `verified_minor_lines` string arrays without a closed regex.
  * `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md` — `.bin/`, `.gsd/`, staging roots, and target files must be checked with `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` + `ops.ResolveContainedPath` (canonicalizing deepest existing ancestor + exact component match) so Windows junctions, symlinks, and 8.3 short paths under `%TEMP%` are handled safely.
  * `docs/compound/2026-10-28-powershell-linux-containment-ci-counts-legacy-variable-seeding.md` — Keep legacy `graphtor-docs` -> `kbdb` binary/archive fallback (`graphtor-docs-v0.3.1-*` -> `.bin/kbdb(.exe)`) and never assert untracked working-tree counts in CI tests.
  * `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` — Compute `.gsd/harness-manifest.yaml` SHA-256 digests exclusively from staged LF git blobs (`git cat-file blob :<path>` via subprocess raw bytes), never via PowerShell `>` or `Out-File`.
  * `docs/compound/2026-08-18-p015-cascade-classifier-override-deviation.md` — Keep `releasedMinorLine` strict in `engine_registry.go` so `"1.13+"` authorizes only released `X.Y.Z` builds `>= 1.13.0` and never authorizes prereleases or dirty/dev builds for `CASCADE`.

### 3. Protected Security, Containment, and Supply-Chain Invariants

1. **Transport & Redirect Security (`INV-SC-1`)**: All release/API URLs MUST pass `validateReleaseEndpointURL` (`https://` only, or `http://` strictly on loopback `127.0.0.1` / `::1` / `localhost` for `httptest`; link-local, unspecified, zoned IPv6, and RFC1918 private IP literals are refused). Redirects (`maxDownloadRedirects = 10`) MUST pass `validateDownloadRedirectURL`: HTTPS-to-HTTP downgrade and non-loopback-to-loopback redirects are refused. `Authorization: Bearer` (`GITHUB_TOKEN`/`GH_TOKEN`) MUST only be attached when the initial request host is `api.github.com` (or loopback `httptest` host) and MUST be stripped on any redirect to a different host (e.g. `objects.githubusercontent.com`).
2. **Mandatory Pre-Extraction SHA-256 & Header Verification (`INV-SC-2`)**: No downloaded bundle or capability-pack archive/executable may be unpacked into live `.bin/` or executed before its raw downloaded bytes match a 64-hex SHA-256 from `SHA256SUMS`, GitHub Release API `digest` (`sha256:...`), or pinned `baseline_sha256` (for `baseline_tag`). Extracted executables MUST pass `ValidateExecutableHeader` (`>= 4096` bytes + valid PE `MZ`, ELF `\x7fELF`, or Mach-O magic for `runtime.GOOS`) before atomic rename into `<workspace>/.bin/`.
3. **Archive Extraction Containment (`INV-SC-3`)**: `.zip` and `.tar.gz` readers MUST enforce `maxDownloadFileBytes` (`256 MiB`), `maxArchiveEntries` (`64`), and `io.LimitReader(rc, maxExtractedBinaryBytes+1)` (`256 MiB`), and MUST fail closed on any entry with `..` segments, rooted `/` or `\` prefixes, Windows drive/colon prefixes, or non-regular modes (`ModeSymlink`, tar `TypeSymlink`/`TypeLink`/`TypeChar`/`TypeBlock`/`TypeFifo`). Staging occurs exclusively inside `<workspace>/.bin/staging/<op-id>/` under `AcquireRuntimeActivationLock` and is cleaned up via `defer os.RemoveAll(stageDir)`.
4. **Secret & Customization Non-Clobber (`INV-SC-4`)**: `.gitignore` rules (`.bin/`, `.env`, `.env.*`, `!.env.example`, `.gsd/*`) MUST be written via `ops.AtomicWriteFile` **before** any binary or `.env.local` is created. `.env.local` MUST be written with mode `0o600` only when `os.Lstat` reports `fs.ErrNotExist` and MUST NEVER be overwritten even when `--force` is set (refusing symlink/reparse `.env.local` fail-closed). `.mcp.json` merge MUST preserve all existing user `mcpServers` entries and refuse malformed existing JSON rather than overwriting it. `start.ps1` and `start.sh` MUST preserve any `status == "customized"` tail detected by `startupscript.ClassifyStartupScript`.
5. **Monotonic Pack Binary Retention (`INV-SC-5`)**: When `<workspace>/.bin/<binary>(.exe)` is a regular non-symlink file whose `--version` output parses to SemVer `>= min_supported_version` (`bundle.CompareSemver >= 0`), `gsd install` MUST retain it (`retain-present`) without downloading or downgrading.

### 4. Strict-Safety Classification (`ProposedAction` / `ActionRisk` / `ActionResult`)

| Action ID | `summary` | `targets` | `change_kind` | `rollback` | `approval_required` | `ActionRisk` | `ActionResult` |
|---|---|---|---|---|---|---|---|
| `PA-1` | Auto-fetch SHA-256-verified `gsd-assets-v<ver>.zip` and atomically activate `gsd` runtime in `<workspace>/.bin/` (with `gsd update` defaulting to `.bin/` and `.bin/` prioritized over `.gsd/`) | `internal/deploy/deploy.go`, `internal/deploy/activate.go`, `internal/version/version.go`, `internal/bundle/bundle.go` | external call + local binary/archive activation | Atomic activation journal (`activation-intent.json`) + `RollbackExecutablePath` / `RollbackBundlePath` in `runtime-manifest.json`; repo revert via `git revert -m 1 <merge_sha>` | true (operator pre-approved in intake) | `high` | `planned` |
| `PA-2` | Download, SHA-256-verify, stdlib-extract, header-check, and install selected capability-pack binaries (`backlogit`, `engram`, `kbdb`) into `<workspace>/.bin/` | `schemas/capability-pack-registry.schema.json`, `templates/packs/capability-pack-registry.yaml`, `internal/deploy/packbins.go` | external call + binary provisioning | Stage inside `<ws>/.bin/staging/` and discard on any digest/header/containment error; `--offline` and `--skip-pack-binaries` opt out immediately; existing `>= baseline` binaries untouched | true (operator pre-approved in intake) | `high` | `planned` |
| `PA-3` | Replace exact `"1.13"` backlogit engine check with `"1.13+"` (`>= 1.13.0` released SemVer floor) across gates, config, policy, reconcile skill, manifest, and docs | `internal/gates/engine_registry.go`, `.gsd/config.yaml`, `templates/policies/workflow-policies.md.tmpl`, `templates/skills/shipment-reconcile/SKILL.md.tmpl`, `.gsd/harness-manifest.yaml`, `docs/engine-line-verification.md` | contract change + config update | Operator can pin exact minor lines (e.g. `["1.13"]`) or `[]` in `.gsd/config.yaml` without code changes to force `SAFE_CLOSE` immediately | false (pre-authorized by operator scope confirmation) | `moderate` | `planned` |
| `PA-4` | Scaffold `.gitignore` first, create-only `.env.local` (`0600`), custom-tail-preserving `start.{ps1,sh}`, non-destructive `.mcp.json`, and 8-file `.github/` bootstrap seed (`--register workspace` default + `setup-*` allowlist) | `internal/deploy/scaffold_surfaces.go`, `internal/cli/cli.go`, `internal/verifyworkspace/operation_substrate_contract_test.go` | local scaffold + config merge | Create-only `.env.local` never overwrites; `.gsd/config.yaml` and `--force` `.github/` refreshes write timestamped `.bak` backups; `.mcp.json` preserves user servers | false (pre-authorized by operator scope confirmation) | `moderate` | `planned` |
| `PA-5` | Add `-trimpath` and isolated `--offline --home` bootstrap smoke check to `.github/workflows/release.yml` | `.github/workflows/release.yml` | CI/release workflow hardening | Non-destructive fail-closed check before `gh release create`; revertible in one commit if runner layout changes | false (pre-authorized by operator scope confirmation) | `moderate` | `planned` |
| `PA-6` | Factor `internal/deploy` into UI-agnostic `InspectWorkspace -> BuildBootstrapPlan -> ExecuteBootstrapPlan` engine | `internal/deploy/engine.go`, `internal/deploy/deploy.go` | internal architectural refactoring | `RunInstall` signature and `InstallReport` existing JSON fields remain backward-compatible; full `deploy_test.go` suite guards parity | false | `low` | `planned` |

### 5. Deepened Runtime Verification, Rollback, and Review-Gate Capability Handling

* **Environment prechecks for Ship runtime verification**:
  1. Confirm foreign dirty paths in the dogfood repo (`.mcp.json`, `start.ps1`, `references/*`, `tools/mcp/*`) match their pre-session SHA-256/gitlink baseline before and after every task commit (`P-011`).
  2. Run `go build -trimpath -o <tempDir>/gsd(.exe) ./cmd/gsd` and execute customer bootstrap probes exclusively against `<tempDir>/customer-ws` (outside `$PWD` so ancestor discovery cannot touch the GSD repository root).
  3. Verify blocked/negative paths explicitly: `--offline` without bundle exits `ExitBootstrap` (`2`); tampered `SHA256SUMS` exits `ExitBootstrap` with `ErrChecksumMismatch` and leaves `<customer-ws>/.bin/` without an activated manifest; pre-populated `.env.local` (`SECRET=keep`) stays byte-identical after `gsd install --force`.
* **Operational closure & rollback triggers**:
  * *Monitoring signals*: `gsd verify-workspace --workspace .` (`0` blockers, `backlogit_engine_compatibility` `engine_verdict: VERIFIED`), `go test ./...` green, and `release.yml` smoke step status on next `v*` tag.
  * *Rollback triggers*: Any false-positive `CASCADE` authorization on an unreleased/pre-`1.13.0` `backlogit` binary, any clobber of existing `.env.local` / `.mcp.json` / custom `start.{ps1,sh}` tail, or any `release.yml` smoke failure on tag push.
  * *Rollback procedure*: Fast containment for engine floor is setting `backlog.verified_cascade_minor_lines: ["1.13"]` (or `[]`) in `.gsd/config.yaml`; full code rollback is a single merge-commit revert (`git revert -m 1 <merge_sha>`) per Principle XI / P-009.
* **Review-gate capability risks & P-012 fallback requirements**:
  * `plan-review` MUST probe subagent dispatch and record literal `dispatch_mode: multi-agent` (or `same-model-declared-degradation` / `single-agent-declared-degradation` if cross-model routing is unavailable) and `decision: PASS` / `FAIL` via `gsd op review record-result --in-place`.
  * Because `agent-engram` and `kbdb` MCP surfaces are degraded/unavailable in this session (`ENGRAM_DEGRADED`, `KBDB_UNAVAILABLE`), reviewer personas (`Learnings Researcher`, `Architecture Strategist`, `Security Lens Reviewer`, `Agent-Native Parity Reviewer`, `Constitution Reviewer`, `Scope Boundary Auditor`, and language/Go review) MUST be informed of `ENGRAM_DEGRADED` / `KBDB_UNAVAILABLE` and inspect `docs/compound/` and repository files directly.
  * Unresolved operator decisions blocking execution: **none** (both `agent-engram` `0.3.0-rc.1+` baseline and `--offline` / `--skip-pack-binaries` flags were explicitly confirmed by the operator).

## Plan Review

Review pass 1: **FAIL** (plan revision 1). See `docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md`.
