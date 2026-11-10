---
title: "Track B — Workspace-Root .gsd Runtime Install/Update, Pre-Built Versioned Release ZIP Delivery, Windows Atomic Replacement, and Manifest Provenance Plan"
description: "Deliver versioned release-built gsd-assets-v<version>.zip archives and SHA256SUMS (3F8CD2EF), workspace-root .gsd/ executable and bundle install with automatic Git ignore rules (4E313C26), workspace-scoped gsd update with self-copy refusal and Windows staged atomic replacement/rollback (9EC66BB0), and install/tune manifest provenance"
doc_type: guide
source: docs/plans/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan.md
date: 2026-11-01
plan_id: "track-b-workspace-runtime-and-versioned-zip-delivery"
artifact_version: 1
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "227-F"
shipment_id: "234-S"
deliberation_path: "docs/decisions/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-deliberation.md"
stash_entries:
  - "4E313C26"
  - "9EC66BB0"
  - "3F8CD2EF"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from deliberation docs/decisions/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-deliberation.md covering stash entries 4E313C26, 9EC66BB0, and 3F8CD2EF"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan-review-attempt-01.md"
  - "updated to revision 2 resolving independent rubber-duck findings F1 (P1), F2 (P1), F3 (P1), F7 (P2), F8 (P2), and non-blocking runtime-manifest/shared-file coordination notes: unified single executable/bundle compatibility policy (no silent highest-semver mismatch fallback), required single-resolution immutable tag + mandatory SHA256SUMS/header/completeness verification for remote and offline local sources, added OS-locked activation owner (.runtime-activate.lock) + activation-intent.json journal + runtime-manifest.json commit point with boundary crash recovery (Unit 4 / 227.006-T), added real Windows subprocess running-executable replacement and RestartRequired verification (Unit 5 / 227.007-T), and split oversized deploy units into 7 bounded <2h units (227.001-T..227.007-T)"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/review-history/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan-review-attempt-02.md"
review_manifest: docs/reviews/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan-review.md
---

# Implementation Plan: Track B — Workspace-Root `.gsd` Runtime Install/Update, Pre-Built Versioned Release ZIP Delivery, Windows Atomic Replacement, and Manifest Provenance

## Problem Frame

Stash entries `4E313C26` (`high` / `feature`), `9EC66BB0` (`medium` / `feature`), and `3F8CD2EF` (`medium` / `feature`), deliberated in `docs/decisions/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-deliberation.md`, address four architectural gaps in GSD's packaging, installation, and self-update pipeline:

1. **Release-Built Versioned ZIP Asset Delivery & Side-by-Side Coexistence (`3F8CD2EF` + Operator Ruling)**:
   - `.github/workflows/release.yml` currently builds only unversioned `dist/gsd-assets.zip` without `dist/gsd-assets-v<version>.zip` or `dist/SHA256SUMS`, and lacks `persist-credentials: false`, explicit least-privilege top-level permissions, and concurrency controls required by `.github/instructions/ci-security.instructions.md` and `.github/instructions/workflows.instructions.md`.
   - `internal/bundle/bundle.go` and `internal/version/version.go` do not yet resolve version-named archives (`gsd-assets-v<version>.zip`) stored side-by-side in `<workspace>/.gsd/` or verify package completeness (`ValidateCompleteness`) before activating a bundle.
2. **Workspace-Root `.gsd/` Runtime Executable + Bundle Installation & Ignore Rules (`4E313C26`)**:
   - `deploy.RunInstall` (`internal/deploy/deploy.go:454-482`) reuses the global `gsd_home` on ordinary `gsd install` without installing `gsd(.exe)` and the versioned `.zip` into `<workspace>/.gsd/`, and its `--bootstrap` path defaults to `~/.gsd` (`defaultGSDDir()`), violating sandbox/workspace containment in GitHub Copilot CLI sandboxes, Docker containers, and GitHub workspaces.
   - `RunInstall` does not add `.gitignore` / `.git/info/exclude` rules for the workspace-installed executable and bundle, and `registerEnvironment` writes to `~/.copilot` outside the workspace when `COPILOT_HOME` is unset.
3. **Real Version Acquisition, No-Build-on-Install/Update, and Windows Atomic Replacement/Rollback (`4E313C26`, `9EC66BB0`)**:
   - `deploy.RunUpdate` (`internal/deploy/deploy.go:732-873`) defaults `TargetDir` to `~/.gsd`, invokes `bundle.BuildZip` at update time if pointed at an unpacked source tree, and calls `copyFile(selfExe, targetExe)` when `ReleaseURL == ""` where `copyFile` silently returns `nil` when `src == dst` (`internal/deploy/deploy.go:692-694`), reporting a fake successful update without acquiring a newer release.
   - Direct `os.WriteFile` to a running `.gsd/gsd.exe` on Windows fails with `ERROR_SHARING_VIOLATION` and lacks workspace-confined staging (`.gsd/staging/`), SHA-256 verification, atomic rename replacement (`.prev.bak`), and rollback on failure.
4. **Source Archive Provenance in `install-harness` and `tune-harness` (`3F8CD2EF`)**:
   - `install-harness` and `tune-harness` skill templates and mirrors need explicit instructions for resolving `<workspace>/.gsd/gsd-assets-v<version>.zip` and recording source archive provenance (`gsd_home`, `gsd_version`, and `variables_used` keys `GSD_BUNDLE_PATH`, `GSD_BUNDLE_VERSION`, `GSD_BUNDLE_SHA256`, `GSD_RELEASE_TAG` in `.gsd/harness-manifest.yaml` alongside `.gsd/runtime-manifest.json`) without mutating immutable published schema mirrors (`schemas/harness-manifest/1.1.0.schema.json`).

## Rubber-Duck Findings Disposition Matrix (Revision 2)

| Finding | Severity | Summary of Critique | Disposition in Revision 2 | Target Unit(s) & Acceptance Check(s) |
|---|---|---|---|---|
| **F1** | **P1** | Updater performs multiple file replacements, not one atomic transaction; lacks workspace-scoped activation lock, durable commit point, and crash recovery across interruption boundaries. Concurrent updates share `.prev.bak`/alias/manifest and can clobber state. | Added `Unit 4` (`227.006-T`): acquires OS-level exclusive activation lock `<workspace>/.gsd/.runtime-activate.lock` (`acquireOSLockFile`, failing concurrent contenders with `ErrActivationLocked`), writes side-by-side `gsd-assets-v<target>.zip` first, writes durable `<workspace>/.gsd/activation-intent.json`, renames `targetExe` -> `targetExe.prev.bak` and staged binary -> `targetExe`, commits `runtime-manifest.json` via `ops.AtomicWriteFile` + `ops.SyncDirectoryDurable` (**single commit point**), updates `gsd-assets.zip`, and removes `activation-intent.json`. `RecoverInterruptedActivation` deterministically rolls back pre-commit interruptions and rolls forward post-commit interruptions. | `Unit 4` (`227.006-T`), `AC3b` |
| **F2** | **P1** | Windows running-executable replacement is not demonstrated by fixture renames / `BeforeActivateFn`; existing `gsd mcp` sessions continue running the old in-memory image after rename and require honest reporting (`InstalledVersion` vs. running session + `RestartRequired`). | Added `Unit 5` (`227.007-T`): adds `PreviousVersion`, `InstalledVersion`, `RunningBinaryReplacedWhileInUse`, `RestartRequired`, and `RestartNotice` to `UpdateReport` when `.prev.bak` is held open by a live process on Windows, and adds `internal/deploy/deploy_windows_live_test.go` spawning a real child `<tempWorkspace>/.gsd/gsd(.exe) mcp` subprocess holding the binary open during `RunUpdate`, testing second-contender lock refusal, live replacement, new-invocation version verification (`v1.7.0`), old-session survival (`v1.6.0`), and crash recovery across boundaries. | `Unit 5` (`227.007-T`), `AC3c` |
| **F3** | **P1** | Hardening promises digest checks, but Unit 3 checked `SHA256SUMS` only "when available" and checked only that the binary was "non-empty", and fetched `latest` assets in separate calls that can mix release generations. | Refactored `Unit 3` (`227.003-T`): resolves `latest` **once** to an immutable release tag `v<version>` before fetching `SHA256SUMS`, `gsd-<os>-<arch>[.exe]`, and `gsd-assets-v<version>.zip` from `.../releases/download/v<version>/`; requires mandatory `SHA256SUMS` verification of **both** the platform binary and `gsd-assets-v<version>.zip` for release downloads; requires `<source>/SHA256SUMS` or explicit `--sha256` + `--binary-sha256` flags for offline local `--source` packages (`ErrChecksumRequired`); and validates platform executable magic headers (PE `MZ` / ELF `\x7fELF` / Mach-O) plus `bundle.ValidateCompleteness`. | `Unit 3` (`227.003-T`), `AC3a` |
| **F7** | **P2** | Define ONE executable/bundle selection and compatibility policy across `bundle.ResolveArchiveInDir`, `version.Home`, `RunInstall`/`RunUpdate`, and `install-harness`/`tune-harness`; do not silently pick a mismatched highest-semver archive or ignore corrupted/stale `runtime-manifest.json`. | Refactored `Unit 1` (`227.001-T`): defines a single unified policy across `ResolveArchiveInDir`, `ResolveArchiveForVersion`, `version.Home()`, and `deploy.ResolveInstallHome()`. Corrupted, unknown-version, or incomplete `runtime-manifest.json` (or an uncommitted `activation-intent.json`) fails closed (`ErrRuntimeManifestInvalid` / `ErrActivationRecoveryRequired`); version mismatch between the running binary (`version.Version`) and `runtime-manifest.json` selects side-by-side `gsd-assets-v<version.Version>.zip` only when present and fails closed with `ErrBundleVersionMismatch` when absent (never silently falling back to an arbitrary highest-semver archive). | `Unit 1` (`227.001-T`), `AC1` |
| **F8** | **P2** | Decomposition/verification too broad: split oversized `RunInstall`/`RunUpdate` units into genuinely verifiable `<2h` milestones (acquisition/validation; exclusive activation/crash recovery; real Windows live-process activation; integration/docs). | Split Track B into 7 bounded `<2h` units (`227.001-T`..`227.007-T`): `Unit 1` (`227.001-T`: bundle/version resolution), `Unit 2` (`227.002-T`: `RunInstall` provisioning & ignore rules), `Unit 3` (`227.003-T`: `RunUpdate` immutable tag + mandatory checksum/header/completeness acquisition), `Unit 4` (`227.006-T`: exclusive `.runtime-activate.lock` + `activation-intent.json` + boundary crash recovery), `Unit 5` (`227.007-T`: real Windows running-process `gsd mcp` replacement & `RestartRequired` verification), `Unit 6` (`227.004-T`: `.github/workflows/release.yml` + `.gitignore`), and `Unit 7` (`227.005-T`: `install-harness`/`tune-harness` templates, mirrors, & manifest checksums, sized `M`/`low`). | `Units 1..7` (`227.001-T`..`227.007-T`) |
| **NB-B1** | **Non-blocking** | Explicit `RuntimeManifest` `schema_version: "1.0.0"` validation (refusing malformed/unknown versions) and cross-track shared-file coordination (`.gitignore`, `.gsd/harness-manifest.yaml`, `contracts_test.go`) when `234-S` follows `233-S`. | `ValidateRuntimeManifest` (`Unit 2` / `227.002-T`) enforces `schema_version == "1.0.0"` and 64-hex SHA-256 digests. `Units 6–7` (`227.004-T`, `227.005-T`) document reading the post-`233-S` committed `.gitignore`, `.gsd/harness-manifest.yaml`, and `contracts_test.go` on `main`. | `Unit 2` (`227.002-T`), `Unit 6` (`227.004-T`), `Unit 7` (`227.005-T`) |

## Requirements Trace

| Requirement ID | Source Stash / Decision / Finding | Description | Acceptance Check | Target Unit(s) |
|---|---|---|---|---|
| **R1** | `3F8CD2EF`, `D1`, `D2`, `D3`, `F7` | Implement `VersionedBundleFilename`, `ParseVersionedBundleFilename`, `ListVersionedArchivesInDir`, `ValidateCompleteness`, and the single unified version-paired archive resolution policy (`ResolveArchiveInDir`, `ResolveArchiveForVersion`, `version.Home()`) failing closed on corrupt/mismatched manifests or archives | `AC1` (`TestVersionedBundleResolutionAndCompatibilityPolicy`) | Unit 1 (`227.001-T`) |
| **R2** | `4E313C26`, `3F8CD2EF`, `D1`, `D2`, `D7`, `NB-B1` | Validate `RuntimeManifest` (`schema_version == "1.0.0"`), update `deploy.RunInstall` to provision `gsd(.exe)`, `gsd-assets-v<version>.zip`, `gsd-assets.zip`, and `runtime-manifest.json` under `<workspace>/.gsd/`, confine `--register` to `<workspace>`, and write `.gitignore` / `.git/info/exclude` rules | `AC2` (`TestRunInstallWorkspaceLocalRuntimeAndGitignore`) | Unit 2 (`227.002-T`) |
| **R3a** | `4E313C26`, `9EC66BB0`, `D1`, `D2`, `D5`, `F3`, `F8` | Update `deploy.RunUpdate` and `cli.runUpdate` to target `<workspace>/.gsd`, reject `copyFile(src == dst)` and unpacked source dirs, resolve `latest` once to an immutable tag `v<version>`, and enforce mandatory `SHA256SUMS` (or explicit `--sha256` + `--binary-sha256` offline flags), PE/ELF/Mach-O executable header validation, and `bundle.ValidateCompleteness` in `<workspace>/.gsd/staging/` | `AC3a` (`TestRunUpdateImmutableTagAndMandatoryChecksumValidation`) | Unit 3 (`227.003-T`) |
| **R3b** | `4E313C26`, `9EC66BB0`, `3F8CD2EF`, `D4`, `F1`, `F8` | Implement exclusive workspace activation lock (`<workspace>/.gsd/.runtime-activate.lock`), `activation-intent.json` journal, `runtime-manifest.json` single commit point, side-by-side archive preservation, and deterministic `RecoverInterruptedActivation` across pre-intent, pre-commit, and post-commit interruption boundaries | `AC3b` (`TestRuntimeActivationLockCommitPointAndCrashRecovery`) | Unit 4 (`227.006-T`) |
| **R3c** | `4E313C26`, `9EC66BB0`, `D4`, `F2`, `F8` | Report `PreviousVersion`, `InstalledVersion`, `RunningBinaryReplacedWhileInUse`, `RestartRequired`, and `RestartNotice` in `UpdateReport`, and verify real Windows running-executable (`gsd mcp` subprocess) replacement, second-contender lock refusal, and crash recovery in `internal/deploy/deploy_windows_live_test.go` | `AC3c` (`TestRunUpdateLiveRunningExecutableAndContention`) | Unit 5 (`227.007-T`) |
| **R4** | `3F8CD2EF`, `D1`, `D7` | Update `.github/workflows/release.yml` to pre-build `gsd-assets-v${version}.zip` + `gsd-assets.zip` and publish `SHA256SUMS` with full `ci-security.instructions.md` and `workflows.instructions.md` compliance, and update `.gitignore` | `AC4` (`TestReleaseWorkflowAndInstallTuneZipProvenanceContract`) | Unit 6 (`227.004-T`) |
| **R5** | `3F8CD2EF`, `4E313C26`, `D3`, `D6`, `F8`, `NB-B1` | Align `install-harness` and `tune-harness` skill templates/mirrors and `copilot-instructions.md(.tmpl)` for workspace-local `.gsd/gsd-assets-v<version>.zip` resolution and manifest provenance, and refresh `.gsd/harness-manifest.yaml` checksums | `AC4`, `AC5` (`gsd verify-workspace`) | Unit 7 (`227.005-T`) |

## Implementation Units

### Unit 1 (`227.001-T`): Single Canonical Executable/Bundle Selection & Compatibility Policy, Completeness Validation, and Workspace `.gsd` Home Resolution (`internal/bundle`, `internal/version`) (`F7`)

* **Source Stash IDs**: `3F8CD2EF`, `4E313C26`
* **Size / Complexity**: `M` / `medium` (~1.25 hours; 3 files)
* **Harness Surface**: `harness-surface:harness-architect`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: None
* **Files Affected** (3 files):
  * `internal/bundle/bundle.go`
  * `internal/bundle/bundle_test.go`
  * `internal/version/version.go`
* **Changes Required**:
  1. **`internal/bundle/bundle.go` (`F7`)**:
     - Define `RuntimeManifestFilename = "runtime-manifest.json"`, `ActivationIntentFilename = "activation-intent.json"`, `ErrRuntimeManifestInvalid = errors.New("runtime-manifest.json is malformed, unsupported, or references a missing/corrupt bundle")`, `ErrBundleVersionMismatch = errors.New("installed bundle archive version does not match executable version")`, and `ErrActivationRecoveryRequired = errors.New("interrupted runtime activation detected; recovery required")`.
     - Add `VersionedBundleFilename(ver string) string`, `ParseVersionedBundleFilename(name string) (string, bool)`, `CompareSemver(a, b string) int` (supporting `major.minor.patch` and `-prerelease` ordering), `ListVersionedArchivesInDir(dir string) ([]string, error)`, and `ValidateCompleteness(b *Bundle) error` (checking required entries across all `BundledRoots`: `templates/AGENTS.md.tmpl`, `templates/harness-config.yaml.tmpl`, `templates/packs/capability-pack-registry.yaml`, `templates/backlog/registries/backlogit.yaml`, `schemas/harness-config.schema.json`, `schemas/harness-manifest.schema.json`, `AGENTS.md`, `README.md`, and at least one file under each of `.github/agents`, `.github/skills`, `.github/instructions`, `.github/prompts`, `.github/policies`, `scripts`).
     - Implement `ResolveArchiveForVersion(dir, wantVersion string) (string, error)` and update `ResolveArchiveInDir(dir string)` / `Open(sourcePath string)` to enforce **one canonical selection & compatibility policy**:
       1. If `<dir>/activation-intent.json` exists and `<dir>/runtime-manifest.json` has not committed the intent's `target_version`, return `ErrActivationRecoveryRequired` rather than reading a half-swapped state.
       2. If `<dir>/runtime-manifest.json` exists: parse and validate `schema_version == "1.0.0"`, `active_version`, and `bundle_path` (must be a clean relative filename inside `dir` pointing to an existing regular `.zip` file). If invalid or missing on disk, fail closed with `ErrRuntimeManifestInvalid` (never silently falling back to another `.zip`). When `wantVersion != ""` and `wantVersion != active_version`, check if `VersionedBundleFilename(wantVersion)` exists side-by-side in `dir`; if so, select `VersionedBundleFilename(wantVersion)`, and if not, fail closed with `ErrBundleVersionMismatch`.
       3. If `<dir>/runtime-manifest.json` does NOT exist: when `wantVersion != ""` and `IsZipPath(filepath.Join(dir, VersionedBundleFilename(wantVersion)))` is true, select that exact version-paired archive. If other `gsd-assets-v*.zip` archives exist in `dir` that do not match `wantVersion`, fail closed with `ErrBundleVersionMismatch` (never silently picking an arbitrary highest-semver archive!). Only when no `gsd-assets-v*.zip` files exist in `dir`, fall back to `DefaultBundleFilename` (`gsd-assets.zip`) or `AltBundleFilename` (`gsd.zip`).
  2. **`internal/version/version.go` (`F7`)**:
     - Update `Home()` to use `bundle.ResolveArchiveForVersion(dir, Version)` when inspecting `<cwd-ancestor>/.gsd`, `exeDir`, and `~/.gsd`, while preserving unpacked `isGSDHome(dir)` for GSD source-repository development.
  3. **`internal/bundle/bundle_test.go`**:
     - Add `TestVersionedBundleResolutionAndCompatibilityPolicy` testing: exact version pairing (`1.6.0`), prerelease semver comparison (`1.7.0-rc.1 < 1.7.0`), side-by-side selection via `runtime-manifest.json`, fail-closed `ErrRuntimeManifestInvalid` on corrupt/stale `runtime-manifest.json`, fail-closed `ErrBundleVersionMismatch` when only a mismatched `gsd-assets-v9.9.9.zip` is present without a matching archive, and `ValidateCompleteness` pass/fail cases (`AC1`).

### Unit 2 (`227.002-T`): `RuntimeManifest` Schema Validation, Workspace-Root `.gsd/` Provisioning, Sandbox Registration Containment, and Automatic Git Ignore Rules in `RunInstall` (`internal/deploy`) (`NB-B1`)

* **Source Stash IDs**: `4E313C26`, `3F8CD2EF`
* **Size / Complexity**: `M` / `medium` (~1.25 hours; 2 files)
* **Harness Surface**: `harness-surface:harness-architect`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Unit 1 (`227.001-T`)
* **Files Affected** (2 files):
  * `internal/deploy/deploy.go`
  * `internal/deploy/deploy_test.go`
* **Changes Required**:
  1. **`internal/deploy/deploy.go`**:
     - Define `RuntimeManifestSchemaVersion = "1.0.0"`, `InstalledBundleRecord` (`Version`, `Path`, `SHA256`, `InstalledAtUTC`), and `RuntimeManifest` (`SchemaVersion`, `ActiveVersion`, `ReleaseTag`, `ExecutablePath`, `ExecutableSHA256`, `BundlePath`, `BundleSHA256`, `InstalledBundles`, `PreviousVersion`, `RollbackExecutablePath`, `RollbackBundlePath`, `UpdatedAtUTC`) with `ValidateRuntimeManifest(rm RuntimeManifest) error` (rejecting missing/unknown `schema_version`, non-semver versions, path traversal in `bundle_path`/`executable_path`, or non-64-hex SHA-256 digests), `ReadRuntimeManifest(gsdDir string)`, and `WriteRuntimeManifestAtomic(gsdDir string, rm RuntimeManifest) error` (using `ops.AtomicWriteFile` and `ops.SyncDirectoryDurable`).
     - Implement `EnsureWorkspaceRuntimeIgnoreRules(wsAbs, excludeMode string) (string, error)` that idempotently writes the `# gsd-runtime-ignore` block (`.gsd/gsd`, `.gsd/gsd.exe`, `.gsd/*.exe`, `.gsd/*.old`, `.gsd/*.bak`, `.gsd/*.zip`, `.gsd/runtime-manifest.json`, `.gsd/activation-intent.json`, `.gsd/staging/`, `.gsd/runtime/`) to `<wsAbs>/.gitignore` (or `<wsAbs>/.git/info/exclude` when `excludeMode == "info-exclude"`), refusing symlinked targets.
     - Update `RunInstall`:
       * Target runtime directory is `<wsAbs>/.gsd` (never `defaultGSDDir()` / `~/.gsd`).
       * When `resolvedHome` is a pre-built `.zip` archive (or directory containing a pre-built `.zip`) or `opts.Bootstrap` is true, provision `<wsAbs>/.gsd/gsd(.exe)`, `<wsAbs>/.gsd/gsd-assets-v<ver>.zip`, `<wsAbs>/.gsd/gsd-assets.zip`, and `<wsAbs>/.gsd/runtime-manifest.json` after verifying `bundle.ValidateCompleteness`.
       * Confine Phase 3 (`register`) to `<wsAbs>/.copilot`, `<wsAbs>/.claude`, `<wsAbs>/.codex` when `COPILOT_HOME`/`CLAUDE_CONFIG_DIR`/`CODEX_HOME` are unset in process env.
  2. **`internal/deploy/deploy_test.go`**:
     - Add `TestRunInstallWorkspaceLocalRuntimeAndGitignore` testing clean-sandbox `RunInstall`, `ValidateRuntimeManifest` malformed/unknown-version rejection, `.gitignore` rules via `git check-ignore`, config preservation, and zero writes outside `targetWs` (`AC2`).

### Unit 3 (`227.003-T`): Immutable Release Tag Resolution, Mandatory `SHA256SUMS` & Executable Header Verification, and Offline Pre-Built Checksum Enforcement in `RunUpdate` (`internal/deploy`, `internal/cli`) (`F3`, `F8`)

* **Source Stash IDs**: `4E313C26`, `9EC66BB0`, `3F8CD2EF`
* **Size / Complexity**: `M` / `medium` (~1.25 hours; 3 files)
* **Harness Surface**: `harness-surface:harness-architect`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Unit 2 (`227.002-T`)
* **Files Affected** (3 files):
  * `internal/deploy/deploy.go`
  * `internal/deploy/deploy_test.go`
  * `internal/cli/cli.go`
* **Changes Required**:
  1. **`internal/deploy/deploy.go` and `internal/cli/cli.go` (`F3`)**:
     - Define typed errors: `ErrSameSourceAndDestination`, `ErrPrebuiltBundleRequired`, `ErrChecksumManifestMissing`, `ErrChecksumMismatch`, `ErrChecksumRequired`, `ErrInvalidExecutableImage`, and `ErrDowngradeRefused`.
     - Update `copyFile(src, dst string, mode os.FileMode) error` to return `ErrSameSourceAndDestination` when `strings.EqualFold(srcAbs, dstAbs)`.
     - Extend `UpdateOptions` and `cli.runUpdate` with `--workspace` / `-w` (default `"."`), `--version` (target version/tag), `--sha256` (expected bundle SHA-256 for offline single-file sources), `--binary-sha256` (expected executable SHA-256 for offline sources without `SHA256SUMS`), and `--force` (allow same-version reinstall or downgrade). Default `TargetDir` to `filepath.Join(wsAbs, ".gsd")`.
     - **Single-Resolution Immutable Tag & Mandatory `SHA256SUMS` Verification (`F3`)**:
       * When `opts.SourceDir == ""`: if `opts.Version == ""` (default `latest`), resolve `latest` **exactly once** via `ResolveReleaseTag(ctx, baseURL)` to obtain the concrete immutable release version/tag `v<ver>` (refusing empty or non-semver tags), and construct the immutable tag asset base URL (`.../releases/download/v<ver>`).
       * Download `SHA256SUMS`, ` platformReleaseAssetName()`, and `bundle.VersionedBundleFilename(ver)` into `<targetAbs>/staging/update-<op-id>/`. Missing `SHA256SUMS` or missing entries for either the platform binary or `gsd-assets-v<ver>.zip` fails closed with `ErrChecksumManifestMissing`; any digest mismatch fails closed with `ErrChecksumMismatch` before touching `<targetAbs>`. Never fall back to an unversioned `gsd-assets.zip` from another release generation.
     - **Offline Local Pre-Built `--source` Contract (`F3`)**:
       * Remove `bundle.BuildZip` and `os.Executable()` self-copy from `RunUpdate`: if `opts.SourceDir` is an unpacked template tree without a pre-built `.zip`, fail closed with `ErrPrebuiltBundleRequired`.
       * Require either `<SourceDir>/SHA256SUMS` (verifying both the pre-built binary and `gsd-assets-v<ver>.zip`) OR explicit `--sha256` + `--binary-sha256` flags; if neither is provided, fail closed with `ErrChecksumRequired`.
     - **Binary Header & Bundle Completeness Verification (`F3`)**:
       * Implement `ValidateExecutableHeader(path, goos string) error` verifying the staged binary begins with a valid platform executable magic header (`MZ` on Windows, `\x7fELF` on Linux, Mach-O `0xfeedfacf`/`0xcffaedfe`/`0xcafebabe` on darwin) and has size `>= 4096` bytes (or test-fixture header in unit tests), and verify the staged `.zip` passes `bundle.ValidateCompleteness`.
  2. **`internal/deploy/deploy_test.go`**:
     - Add `TestRunUpdateImmutableTagAndMandatoryChecksumValidation` testing: (a) `copyFile(p, p)` returns `ErrSameSourceAndDestination`, (b) unpacked `SourceDir` returns `ErrPrebuiltBundleRequired`, (c) `latest` is resolved once to `v1.7.0` and all 3 assets (`SHA256SUMS`, binary, `gsd-assets-v1.7.0.zip`) are fetched from the immutable `v1.7.0` tag URL, (d) missing or tampered `SHA256SUMS` / binary / zip fails closed (`ErrChecksumManifestMissing` / `ErrChecksumMismatch`), (e) offline `SourceDir` without `SHA256SUMS` or `--sha256`+`--binary-sha256` fails closed with `ErrChecksumRequired`, and (f) invalid binary header fails with `ErrInvalidExecutableImage` (`AC3a`).

### Unit 4 (`227.006-T` — New Task): Exclusive Workspace Activation Owner Lock, `activation-intent.json` Journal, `runtime-manifest.json` Single Commit Point, and Boundary Crash Recovery (`internal/deploy`) (`F1`, `F8`)

* **Source Stash IDs**: `4E313C26`, `9EC66BB0`, `3F8CD2EF`
* **Size / Complexity**: `M` / `medium` (~1.5 hours; 3 files)
* **Harness Surface**: `harness-surface:harness-architect`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Unit 3 (`227.003-T`)
* **Files Affected** (3 files):
  * `internal/deploy/activate.go` (new)
  * `internal/deploy/deploy.go`
  * `internal/deploy/activate_test.go` (new)
* **Changes Required**:
  1. **`internal/deploy/activate.go` and `internal/deploy/deploy.go` (`F1`)**:
     - Implement `AcquireRuntimeActivationLock(gsdDir string) (release func(), err error)` on `<gsdDir>/.runtime-activate.lock` using OS-level exclusive file locking (`CreateFile` share mode `0` + `FILE_FLAG_OPEN_REPARSE_POINT` on Windows; `flock(LOCK_EX|LOCK_NB)` + `O_NOFOLLOW` on Unix, matching `internal/ops/reviewlock_*.go`). Concurrent `RunInstall` or `RunUpdate` calls on the same workspace fail closed with `ErrActivationLocked`.
     - Define `ActivationIntent` (`SchemaVersion: "1.0.0"`, `OpID`, `Phase`, `PreviousVersion`, `TargetVersion`, `PrevExeBackupPath`, `StagedExePath`, `TargetBundlePath`, `TargetBundleSHA256`, `TargetExeSHA256`, `PriorManifest *RuntimeManifest`, `StartedAtUTC`) persisted at `<gsdDir>/activation-intent.json` via `ops.AtomicWriteFile`.
     - Implement `ActivateStagedRuntime(gsdDir string, staged StagedArtifacts, hook func(boundary string) error) (*RuntimeManifest, bool, error)`:
       * **Boundary 0 (Under `.runtime-activate.lock`)**: Run `RecoverInterruptedActivation(gsdDir)` first to clean up or recover any prior interrupted run.
       * **Boundary 1 (Pre-Commit Side-by-Side Bundle Placement)**: Write `<gsdDir>/gsd-assets-v<target>.zip` via `ops.AtomicWriteFile` (leaves `runtime-manifest.json` and `gsd-assets-v<prev>.zip` untouched for active readers).
       * **Boundary 2 (Durable Intent Journal)**: Write `<gsdDir>/activation-intent.json` via `ops.AtomicWriteFile` + `ops.SyncDirectoryDurable`.
       * **Boundary 3 (Binary Rename Swap)**: If `<gsdDir>/gsd(.exe)` exists, remove any unlocked stale `.prev.bak` (or use version-tagged `.gsd/gsd(.exe).v<prev>.bak` if `.prev.bak` is held open by an earlier process) and `os.Rename(targetExe, prevBakPath)`, then `os.Rename(stagedExePath, targetExe)`.
       * **Boundary 4 (Single Commit Point)**: Write `<gsdDir>/runtime-manifest.json` via `WriteRuntimeManifestAtomic` (`ops.AtomicWriteFile` + `ops.SyncDirectoryDurable`). Once `runtime-manifest.json` is committed on disk, the new generation `target_version` is authoritative!
       * **Boundary 5 (Post-Commit Alias & Cleanup)**: Update `<gsdDir>/gsd-assets.zip` from `gsd-assets-v<target>.zip` via `ops.AtomicWriteFile`, remove `<gsdDir>/activation-intent.json`, and attempt best-effort `os.Remove(prevBakPath)` (recording `inUse = true` if Windows returns `ERROR_ACCESS_DENIED` / `ERROR_SHARING_VIOLATION` because a live process still holds the old image open).
     - Implement `RecoverInterruptedActivation(gsdDir string) error`:
       * If `activation-intent.json` is absent: remove any leftover `<gsdDir>/staging/*` directories and return `nil`.
       * If `activation-intent.json` is present and `runtime-manifest.json` is absent or still records `active_version == intent.PreviousVersion` (**pre-commit crash**): if `targetExe` is missing or its SHA-256 does not match `intent.PriorManifest.ExecutableSHA256`, rename `intent.PrevExeBackupPath` -> `targetExe`; restore `intent.PriorManifest` if needed; remove `activation-intent.json` and staging dir (**roll-back**).
       * If `activation-intent.json` is present and `runtime-manifest.json` already records `active_version == intent.TargetVersion` with valid `targetExe` and `gsd-assets-v<target>.zip` (**post-commit crash**): ensure `gsd-assets.zip` matches `gsd-assets-v<target>.zip`, remove `activation-intent.json`, and clean staging dir (**roll-forward**).
  2. **`internal/deploy/activate_test.go`**:
     - Add `TestRuntimeActivationLockCommitPointAndCrashRecovery` testing: (a) concurrent activation lock refusal (`ErrActivationLocked`), (b) crash injected at Boundary 1 (pre-intent), Boundary 2 (post-intent pre-rename), Boundary 3 (post-rename pre-manifest-commit -> deterministic roll-back to `v1.6.0`), and Boundary 4 (post-manifest-commit pre-alias/cleanup -> deterministic roll-forward to `v1.7.0`), and (c) reader consistency before and after the commit point (`AC3b`).

### Unit 5 (`227.007-T` — New Task): Real Windows Running-Executable (`gsd mcp`) Replacement, Live Session Coexistence, and `RestartRequired` Verification (`internal/deploy`) (`F2`, `F8`)

* **Source Stash IDs**: `4E313C26`, `9EC66BB0`
* **Size / Complexity**: `M` / `medium` (~1.25 hours; 2 files)
* **Harness Surface**: `harness-surface:harness-architect`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Unit 4 (`227.006-T`)
* **Files Affected** (2 files):
  * `internal/deploy/deploy.go`
  * `internal/deploy/deploy_windows_live_test.go` (new)
* **Changes Required**:
  1. **`internal/deploy/deploy.go` (`F2`)**:
     - Extend `UpdateReport` with:
       * `PreviousVersion string` (`json:"previous_version,omitempty"`)
       * `InstalledVersion string` (`json:"installed_version"` )
       * `RunningBinaryReplacedWhileInUse bool` (`json:"running_binary_replaced_while_in_use"`)
       * `RestartRequired bool` (`json:"restart_required"`)
       * `RestartNotice string` (`json:"restart_notice,omitempty"`)
     - When `ActivateStagedRuntime` reports that `prevBakPath` was replaced while held open by a running process (or when a live `gsd` process is mapped from `targetExe`), set `RunningBinaryReplacedWhileInUse: true`, `RestartRequired: true`, and `RestartNotice: "Updated on-disk runtime from v<prev> to v<new>; existing long-lived gsd mcp stdio sessions continue running v<prev> in memory until the MCP client session is restarted."`
     - On subsequent `RunUpdate` / `RunInstall` invocations, sweep and remove any unlocked `.gsd/gsd*.bak` files left from earlier in-use replacements whose processes have since exited.
  2. **`internal/deploy/deploy_windows_live_test.go` (`F2`)**:
     - Add `TestRunUpdateLiveRunningExecutableAndContention`:
       * Builds or copies a real executable (the test binary or `gsd` binary) into `<tempWorkspace>/.gsd/gsd(.exe)` (`v1.6.0`) and spawns a **real child subprocess** holding `<tempWorkspace>/.gsd/gsd(.exe)` open on a blocked stdio pipe (simulating a live `gsd mcp` session).
       * While the child subprocess is alive and holding the executable image mapped, runs `RunUpdate` to upgrade `<tempWorkspace>/.gsd/` to `v1.7.0` (with verified `SHA256SUMS` and `gsd-assets-v1.7.0.zip`).
       * Asserts: (1) `RunUpdate` succeeds with exit code `0`, (2) on Windows, `rep.RunningBinaryReplacedWhileInUse == true` and `rep.RestartRequired == true`, (3) the new on-disk `<tempWorkspace>/.gsd/gsd(.exe)` has the `v1.7.0` digest and side-by-side `gsd-assets-v1.6.0.zip` + `gsd-assets-v1.7.0.zip` both exist, (4) the still-running `v1.6.0` child subprocess is not forcibly killed and exits `0` cleanly when its stdin pipe is closed, and (5) a simulated mid-activation failure while the child holds `v1.6.0` open rolls back `.prev.bak` -> `gsd(.exe)` cleanly after the child closes (`AC3c`).

### Unit 6 (`227.004-T`): Release CI Workflow Pre-Built Versioned ZIP (`gsd-assets-v<version>.zip`) & `SHA256SUMS` Publication and CI Security Compliance (`.github/workflows/release.yml`, `.gitignore`)

* **Source Stash IDs**: `3F8CD2EF`, `4E313C26`
* **Size / Complexity**: `S` / `low` (~45 minutes; 3 files)
* **Harness Surface**: `harness-surface:none`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Unit 1 (`227.001-T`)
* **Files Affected** (3 files):
  * `.github/workflows/release.yml`
  * `.gitignore`
  * `internal/verifyworkspace/contracts_test.go`
* **Changes Required**:
  1. **`.github/workflows/release.yml`**:
     - Comply with `.github/instructions/ci-security.instructions.md` and `.github/instructions/workflows.instructions.md`:
       * Set workflow-level `permissions: contents: read` and job-level `permissions: contents: write, id-token: write`.
       * Add `concurrency: { group: release-${{ github.ref }}, cancel-in-progress: false }`.
       * Add `persist-credentials: false` on `actions/checkout@34e114876b0b11c390a56381ad16ebd13914f8d5 # v4`.
     - In `Build cross-platform gsd binaries and gsd-assets.zip bundle`:
       * Build `dist/gsd-linux-amd64`, `dist/gsd-darwin-arm64`, `dist/gsd-windows-amd64.exe`.
       * Pre-build the versioned archive: `./dist/gsd-linux-amd64 bundle build --source . --output "dist/gsd-assets-v${{ steps.version.outputs.version }}.zip"`.
       * Copy `cp "dist/gsd-assets-v${{ steps.version.outputs.version }}.zip" dist/gsd-assets.zip`.
       * Generate and verify `dist/SHA256SUMS` across all five release artifacts (`gsd-linux-amd64`, `gsd-darwin-arm64`, `gsd-windows-amd64.exe`, `gsd-assets-v${{ steps.version.outputs.version }}.zip`, `gsd-assets.zip`).
  2. **`.gitignore` (Cross-Track Coordination `NB-B1`)**:
     - Read the post-`233-S` `.gitignore` on `main` (preserving `.gsd/runtime/` added by `226.004-T`) and add ignore patterns for workspace-local runtime artifacts: `.gsd/gsd`, `.gsd/gsd.exe`, `.gsd/*.exe`, `.gsd/*.old`, `.gsd/*.bak`, `.gsd/*.zip`, `.gsd/runtime-manifest.json`, `.gsd/activation-intent.json`, and `gsd-assets-v*.zip`.
  3. **`internal/verifyworkspace/contracts_test.go`**:
     - Add `TestReleaseWorkflowAndInstallTuneZipProvenanceContract` verifying `.github/workflows/release.yml` security hygiene (`permissions: contents: read` at root, `persist-credentials: false`, SHA-pinned actions) and pre-built `gsd-assets-v${{ steps.version.outputs.version }}.zip` + `SHA256SUMS` generation (`AC4`).

### Unit 7 (`227.005-T`): `install-harness` and `tune-harness` Versioned Archive Provenance & Workspace-Local `.gsd/` Guidance Alignment (`templates/skills/`, `.github/skills/`, `copilot-instructions`, `.gsd/harness-manifest.yaml`) (`F7`, `F8`, `NB-B1`)

* **Source Stash IDs**: `3F8CD2EF`, `4E313C26`
* **Size / Complexity**: `M` / `low` (~1.25 hours; 7 files — justified atomic template/mirror/manifest parity unit per `F8`)
* **Harness Surface**: `harness-surface:none`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Units 4 (`227.006-T`), 5 (`227.007-T`), 6 (`227.004-T`)
* **Files Affected** (7 files — atomic template/mirror/manifest set required so `gsd verify-workspace` observes 0 render/checksum drift):
  * `templates/skills/install-harness/SKILL.md.tmpl`
  * `.github/skills/install-harness/SKILL.md`
  * `templates/skills/tune-harness/SKILL.md.tmpl`
  * `.github/skills/tune-harness/SKILL.md`
  * `templates/foundation/copilot-instructions.md.tmpl`
  * `.github/copilot-instructions.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/skills/install-harness/SKILL.md.tmpl` and `.github/skills/install-harness/SKILL.md`**:
     - Document the single canonical `gsd_home` resolution and version-compatibility policy (`GSD_HOME` -> `gsd home` -> `<workspace>/.gsd/runtime-manifest.json` active `bundle_path` `gsd-assets-v<version>.zip` verified against `version.Version` -> `<workspace>/.gsd/gsd-assets.zip` -> `~/.gsd/`, failing closed on corrupt/mismatched manifests or interrupted activations).
     - Specify that `install-harness` reads templates and schemas directly from the pre-built versioned ZIP without unpacking engine directories into the workspace, and records source archive provenance in `.gsd/harness-manifest.yaml` (`gsd_home`, `gsd_version`, and `variables_used` keys `GSD_BUNDLE_PATH`, `GSD_BUNDLE_VERSION`, `GSD_BUNDLE_SHA256`, `GSD_RELEASE_TAG`) alongside `.gsd/runtime-manifest.json`.
  2. **`templates/skills/tune-harness/SKILL.md.tmpl` and `.github/skills/tune-harness/SKILL.md`**:
     - Document side-by-side versioned archive selection in `<workspace>/.gsd/` (`gsd-assets-v<version>.zip`), drift comparison against the active archive recorded in `.gsd/runtime-manifest.json` / `.gsd/harness-manifest.yaml`, and updating `gsd_home`, `gsd_version`, and `GSD_BUNDLE_*` provenance in `.gsd/harness-manifest.yaml` after tuning.
  3. **`templates/foundation/copilot-instructions.md.tmpl` and `.github/copilot-instructions.md`**:
     - Clarify that target workspaces carry `.gsd/gsd(.exe)` and pre-built versioned `.gsd/gsd-assets-v<version>.zip` (ignored by Git) for sandbox-contained operation while never unpacking engine directories into the workspace.
  4. **`.gsd/harness-manifest.yaml` (Cross-Track Coordination `NB-B1`)**:
     - Read the post-`233-S` `.gsd/harness-manifest.yaml` on `main` (preserving `233-S`'s `start.ps1`/`start.sh` checksums) and refresh LF-normalized SHA-256 checksums for `install-harness/SKILL.md`, `tune-harness/SKILL.md`, and `.github/copilot-instructions.md`, verifying 0 drift via `gsd verify-workspace --workspace . --json` (`AC5`).

## Dependency Graph

```text
Unit 1 (227.001-T: bundle/version policy) ──┬──► Unit 2 (227.002-T: RunInstall .gsd & .gitignore) ──► Unit 3 (227.003-T: RunUpdate tag & SHA256SUMS) ──► Unit 4 (227.006-T: lock/intent/recovery) ──► Unit 5 (227.007-T: Windows live-exe test) ──┐
                                            │                                                                                                                                                                                                    ├──► Unit 7 (227.005-T: install/tune skills + manifest)
                                            └──► Unit 6 (227.004-T: .github/workflows/release.yml + .gitignore + contract test) ─────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

## Decisions and Rationale

* **Pre-Built Release ZIP Only (`D1`)**: Enforces the operator's ruling that release CI builds `gsd-assets-v<version>.zip` and `install`/`update` never build a ZIP from unpacked templates at customer install/update time.
* **Side-by-Side Versioned Archives + `runtime-manifest.json` (`D2`, `D3`)**: Allows multiple `gsd-assets-v<version>.zip` files to coexist in `<workspace>/.gsd/` for upgrades and instant rollback while maintaining `.gsd/gsd-assets.zip` compatibility.
* **Immutable Published Schema Mirrors Preserved (`D6`)**: Provenance is recorded via `.gsd/runtime-manifest.json` and existing `1.1.0` `harness-manifest.yaml` fields (`gsd_home`, `gsd_version`, `variables_used`), leaving `schemas/harness-manifest/1.1.0.schema.json` untouched (`157-S` compound lesson).

## Risks and Caveats

* **Existing `deploy_test.go` Fixtures**: `TestRunUpdateProducesTwoFileInstall` currently passes `SourceDir: repoRoot` (an unpacked directory). Unit 3 updates that test to pass a pre-built release fixture directory and adds explicit tests asserting that passing an unpacked directory without a pre-built `.zip` returns `ErrPrebuiltBundleRequired`.
* **Windows File Locking During Self-Update**: `RunUpdate` never overwrites `targetExe` in place; it stages in `<targetDir>/staging/`, renames `targetExe` to `targetExe.prev.bak`, and renames the verified staged binary into `targetExe`, rolling back from `targetExe.prev.bak` if any step fails.

## Plan Hardening Signals

* **public API, schema, or contract change**: **Present** — updates `gsd install` and `gsd update` default target directory to `<workspace>/.gsd`, adds `.gsd/runtime-manifest.json` and `gsd-assets-v<version>.zip` contract, and refuses `copyFile(src == dst)` and install/update-time `BuildZip`.
* **security, auth, permission, or compliance-sensitive behavior**: **Present** — modifies `.github/workflows/release.yml` (must obey `ci-security.instructions.md`), enforces `SHA256SUMS` and `bundle.ValidateCompleteness` before activating downloaded binaries/archives, and enforces symlink/workspace containment.
* **migration, backfill, destructive data/config action, or irreversible step**: **Present** — replaces `.gsd/gsd(.exe)` during `gsd update` (mitigated by `.prev.bak` atomic rename + rollback and preserving `.gsd/config.yaml`).
* **external integration, operator checkpoint, or external dependency**: **Present** — GitHub Release asset naming and `SHA256SUMS` contract between `.github/workflows/release.yml` and `internal/deploy/deploy.go`.
* **high runtime, rollout, or rollback risk**: **Present** — Windows running-executable replacement and `version.Home()` resolution order.

`Requires plan hardening: yes`

## Runtime Verification and Closure

* **Affected Runtime Surfaces**: `gsd install`, `gsd update`, `gsd home`, `gsd bundle` (`internal/deploy`, `internal/bundle`, `internal/version`, `internal/cli`).
* **Runtime Verification Probes**:
  1. `go build -o gsd.exe ./cmd/gsd` and `./gsd.exe --help` (exit `0`).
  2. `go test -count=1 ./internal/bundle ./internal/version ./internal/deploy ./internal/cli ./internal/verifyworkspace` (all green).
  3. Isolated sandbox `gsd install --workspace <tmp> --home <prebuilt-zip> --register none --json` and `gsd update --workspace <tmp> --source <prebuilt-v2> --register none --json` verifying `.gsd/gsd(.exe)`, side-by-side `.gsd/gsd-assets-v*.zip`, `.gsd/runtime-manifest.json`, and `git check-ignore`.
  4. `./gsd.exe verify-workspace --workspace . --json` (exit `0`, `0` blockers, `0` warnings).
* **Operational Closure Artifact**: `docs/closure/234-S-227-F-post-merge-closure.md` with monitoring checklist, rollback trigger (any false failure in `gsd install`, `gsd update`, or `release.yml`), and rollback procedure (`git revert -m 1 <merge_sha>`).

## Plan Hardening

### 1. Risk Triggers and Protected Invariants

* **Triggers**: Changing `RunInstall` and `RunUpdate` default target paths to `<workspace>/.gsd`, enforcing pre-built ZIP archives, replacing executables on Windows, and modifying `.github/workflows/release.yml`.
* **Protected Invariants**:
  1. **No Customer-Time ZIP Build**: `RunInstall` and `RunUpdate` never invoke `bundle.BuildZip`; ZIPs are pre-built by `gsd bundle build` in release CI.
  2. **Zero Engine Unpacking in Target Workspaces (Core Rule 1)**: `gsd-assets-v<version>.zip` stays a compressed archive inside `<workspace>/.gsd/`; `templates/` and `schemas/` are never extracted into the target workspace.
  3. **Strict Sandbox & CWD Containment (Principle IV)**: Staging, downloads,backups, and default environment registration stay inside `<workspace>/.gsd/` (and `<workspace>/.copilot`, `.claude`, `.codex`), refusing symlinks and reparse points.
  4. **CI Security Hygiene (`ci-security.instructions.md`)**: `.github/workflows/release.yml` uses SHA-pinned actions, `persist-credentials: false`, top-level `contents: read`, and job-level `contents: write`.
  5. **Immutable Schema Mirrors Preserved (`157-S`)**: `schemas/harness-manifest/1.1.0.schema.json` is never modified in place.

### 2. Reinforced Instructions and Learnings Consulted

* `.github/instructions/ci-security.instructions.md` and `.github/instructions/workflows.instructions.md`
* `.github/instructions/constitution.instructions.md` (Principles I, II, III, IV, VII)
* `.github/instructions/strict-safety.instructions.md`
* `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md`
* `docs/compound/2026-08-12-windows-stale-process-exe-old-detection.md`
* `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md`

### 3. Risky Actions Classification (`strict-safety`)

| ID | `ProposedAction` Summary | `targets` | `change_kind` | `ActionRisk` | `approval_required` | `rollback` | `ActionResult` |
|---|---|---|---|---|---|---|---|
| `PA-B1` | Add versioned archive helpers (`gsd-assets-v<version>.zip`), `ValidateCompleteness`, and unified fail-closed compatibility policy (`ResolveArchiveInDir`, `ResolveArchiveForVersion`, `version.Home`) (`227.001-T`) | `internal/bundle/bundle.go`, `internal/bundle/bundle_test.go`, `internal/version/version.go` | local edit (contract/resolution) | `moderate` | `false` | `git revert <unit-1-commit>` | `planned` |
| `PA-B2` | Validate `RuntimeManifest` (`schema_version == "1.0.0"`), update `RunInstall` to provision `<workspace>/.gsd/gsd(.exe)`, `gsd-assets-v<version>.zip`, and `runtime-manifest.json`, confine registration to `<workspace>`, and write `.gitignore` rules (`227.002-T`) | `internal/deploy/deploy.go`, `internal/deploy/deploy_test.go` | local edit (installer behavior) | `high` | `false` (non-destructive; preserves existing `.gsd/config.yaml` and backs up before `--force`) | `git revert <unit-2-commit>` | `planned` |
| `PA-B3a` | Resolve `latest` once to an immutable release tag `v<version>`, enforce mandatory `SHA256SUMS` (or offline `--sha256` + `--binary-sha256` flags), PE/ELF/Mach-O executable header validation, and `bundle.ValidateCompleteness` in `<workspace>/.gsd/staging/`, and refuse `copyFile(src == dst)` and unpacked source dirs (`227.003-T`) | `internal/deploy/deploy.go`, `internal/cli/cli.go`, `internal/deploy/deploy_test.go` | local edit (acquisition & cryptographic validation) | `high` | `false` | `git revert <unit-3-commit>` | `planned` |
| `PA-B3b` | Implement exclusive OS activation lock (`.gsd/.runtime-activate.lock`), `activation-intent.json` journal, `runtime-manifest.json` single commit point, and `RecoverInterruptedActivation` boundary recovery (`227.006-T`) | `internal/deploy/activate.go`, `internal/deploy/deploy.go`, `internal/deploy/activate_test.go` | local edit (activation concurrency & crash recovery) | `high` | `false` | Deterministic boundary roll-back / `git revert <unit-4-commit>` | `planned` |
| `PA-B3c` | Report `RunningBinaryReplacedWhileInUse` and `RestartRequired` in `UpdateReport` and verify real Windows running-executable (`gsd mcp` subprocess) replacement and lock contention (`227.007-T`) | `internal/deploy/deploy.go`, `internal/deploy/deploy_windows_live_test.go` | local edit & live subprocess test | `high` | `false` | `git revert <unit-5-commit>` | `planned` |
| `PA-B4` | Update `.github/workflows/release.yml` to build `gsd-assets-v${version}.zip` + `gsd-assets.zip` and `SHA256SUMS` with `persist-credentials: false` and least-privilege permissions (`227.004-T`) | `.github/workflows/release.yml`, `.gitignore`, `internal/verifyworkspace/contracts_test.go` | CI workflow & ignore update | `high` | `false` | `git revert <unit-6-commit>` | `planned` |
| `PA-B5` | Align `install-harness`, `tune-harness`, and `copilot-instructions` templates/mirrors and refresh `.gsd/harness-manifest.yaml` checksums (`227.005-T`) | `templates/skills/**`, `.github/skills/**`, `templates/foundation/**`, `.github/copilot-instructions.md`, `.gsd/harness-manifest.yaml` | template/mirror/manifest update | `moderate` | `false` | `git revert <unit-7-commit>` | `planned` |

### 4. Review-Gate Capability Risks and Markers

* `plan-review` must record its Attempt 2 verdict for `plan_revision: 2` atomically via `gsd-review_record-result` (`RecordReviewResult`) into `docs/reviews/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan-review.md` (preserving Attempt 1 byte-for-byte in the roster) and update `## Plan Review` with literal `dispatch_mode:` and `decision:` markers matching the manifest before `harvest` updates are finalized.
* Zero unresolved operator decisions block Track B planning; Shipment `234-S` remains sequenced behind `233-S` via its explicit `blocks` dependency.

## Plan Review

```text
dispatch_mode: single-agent-declared-degradation
decision: PASS
```

* **Manifest Authority**: `docs/reviews/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan-review.md` (`latest_attempt: 2`, `plan_revision: 2`, `verdict: PASS`)
* **Immutable Review Artifacts**:
  * Attempt 1 (`plan_revision: 1`, `verdict: PASS`): `docs/reviews/review-history/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan-review-attempt-01.md`
  * Attempt 2 (`plan_revision: 2`, `verdict: PASS`): `docs/reviews/review-history/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan-review-attempt-02.md`
* **Hardening Requirement (P-006)**: Required (`Requires plan hardening: yes`) and satisfied (`## Plan Hardening` updated for Revision 2 with `PA-B1`, `PA-B2`, `PA-B3a`, `PA-B3b`, `PA-B3c`, `PA-B4`, `PA-B5` `strict-safety` classifications).
* **Persona Coverage (Attempt 2 — Declared Single-Agent Rubric Pass)**: All 7 selected personas covered inline (`Constitution Reviewer`, `Python / Go Reviewer`, `Scope Boundary Auditor`, `Learnings Researcher`, `Architecture Strategist`, `Agent-Native Parity Reviewer`, `Security Lens Reviewer`) — 0 P0, 0 P1, 0 P2, 0 P3 (resolving rubber-duck findings `F1`, `F2`, `F3`, `F7`, `F8`, `NB-B1`).
* **Gate Admission**: `HARVEST_ADMITTED` (`verdict: PASS` at `plan_revision: 2`).

