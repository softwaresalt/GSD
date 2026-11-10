---
title: "Deliberation: Track B — Workspace-Root .gsd Runtime Install/Update, Pre-Built Versioned Release ZIP Delivery, Windows Atomic Replacement, and Manifest Provenance"
description: "Stage deliberation and grill-me crystallized intent (DARK_MODE_ACTIVE) for stash entries 4E313C26, 9EC66BB0, and 3F8CD2EF into Capability Track B"
doc_type: decision
source: docs/decisions/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-deliberation.md
date: 2026-11-01
status: decided
agent: stage
topic: "Workspace-local .gsd runtime executable and versioned pre-built release ZIP installation, self-update with Windows atomic replacement and rollback, and harness manifest provenance"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
linked_artifacts:
  - "docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md"
  - "docs/plans/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan.md"
stash_entries:
  - "4E313C26"
  - "9EC66BB0"
  - "3F8CD2EF"
requires_plan_hardening: "yes"
tags:
  - "runtime-install"
  - "self-update"
  - "versioned-zip"
  - "release-pipeline"
  - "windows-replacement"
  - "workspace-containment"
---

# Deliberation: Track B — Workspace-Root `.gsd` Runtime Install/Update, Pre-Built Versioned Release ZIP Delivery, Windows Atomic Replacement, and Manifest Provenance

## 1. Grill-Me Crystallized Intent Block (`GRILL_ME_INTENT_CRYSTALLIZED`)

* **Skill**: `grill-me` (Phase 0 / Movement 1 GROUND -> Movement 3 CRYSTALLIZE)
* **Mode**: `dark_factory_assumed` (`DARK_MODE_ACTIVE` under P-017; operator AFK; all codebase facts verified via `engram` CLI and direct source inspection; zero un-inferrable architectural or destructive boundaries)

### 1.1 Intent Summary

* **Outcome**: Make `gsd install` and `gsd update` workspace-contained by default, installing and updating the `gsd` (`gsd.exe`) runtime executable and pre-built version-named assets archive (`gsd-assets-v<version>.zip`, plus active alias/pointer and `.gsd/runtime-manifest.json`) directly under `<workspace>/.gsd/`, pre-built in the GitHub Actions release pipeline (`.github/workflows/release.yml`) with `SHA256SUMS` integrity evidence, side-by-side versioned archive coexistence (`3F8CD2EF`), Windows-safe staged replacement and rollback (`4E313C26`, `9EC66BB0`), automatic `.gitignore`/`.git/info/exclude` runtime artifact ignore rules, and source archive provenance recorded for `install-harness` and `tune-harness`.
* **Boundaries**:
  * **In Scope**:
    1. **Versioned Release ZIP Contract & Bundle Completeness (`internal/bundle/bundle.go`, `internal/version/version.go`, `.github/workflows/release.yml`)**:
       - Define `VersionedBundleFilename(ver string) string` (`gsd-assets-v<semver>.zip`), `ParseVersionedBundleFilename(name string) (string, bool)`, `ListVersionedArchivesInDir(dir string) ([]string, error)`, and `ValidateCompleteness(b *Bundle) error` (verifying required roots `templates/`, `schemas/`, `.github/agents/`, `.github/skills/`, `.github/instructions/`, `.github/prompts/`, `.github/policies/`, `scripts/`, `AGENTS.md`, `templates/packs/capability-pack-registry.yaml`, `templates/backlog/registries/`).
       - Update `ResolveArchiveInDir(dir string)` and `version.Home()` so workspace-local `<workspace>/.gsd/` and side-by-side versioned archives (`gsd-assets-v<version>.zip`) are resolved deterministically: (a) `.gsd/runtime-manifest.json` `bundle_path` when present and valid, (b) `gsd-assets-v<version.Version>.zip` matching the binary's version, (c) highest semver `gsd-assets-v*.zip` in `dir`, then (d) `gsd-assets.zip` / `gsd.zip`.
       - Update `.github/workflows/release.yml` (complying with `ci-security.instructions.md` and `workflows.instructions.md`: SHA-pinned actions, `persist-credentials: false`, explicit least-privilege job permissions) to build both `dist/gsd-assets-v${version}.zip` and `dist/gsd-assets.zip` via `./dist/gsd-linux-amd64 bundle build` and generate `dist/SHA256SUMS` covering all release binaries and ZIP archives.
    2. **Workspace-Root `.gsd/` Install & Git Ignore Rules (`internal/deploy/deploy.go`, `internal/cli/cli.go`)**:
       - `RunInstall` provisions `<workspace>/.gsd/gsd(.exe)` and `<workspace>/.gsd/gsd-assets-v<version>.zip` (plus `.gsd/gsd-assets.zip` and `.gsd/runtime-manifest.json`) directly from a pre-built release ZIP (never building a ZIP from unpacked templates during customer install/update).
       - Automatically ensure `<workspace>/.gitignore` (or `<workspace>/.git/info/exclude` when `--exclude-mode info-exclude` is selected) contains ignore rules for `.gsd/gsd`, `.gsd/gsd.exe`, `.gsd/*.exe`, `.gsd/*.old`, `.gsd/*.bak`, `.gsd/*.zip`, `.gsd/runtime-manifest.json`, `.gsd/staging/`, `.gsd/runtime/` while keeping `.gsd/config.yaml` and `.gsd/harness-manifest.yaml` unignored.
       - Confine `--register` (`copilot-cli`, `claude`, `codex`) during workspace install/update to workspace-local `.copilot`, `.claude`, `.codex` when `COPILOT_HOME`/`CLAUDE_CONFIG_DIR`/`CODEX_HOME` are unset, so clean-sandbox installs never write outside `<workspace>`.
    3. **Real Version Acquisition, Windows Staged Replacement & Atomic Rollback (`internal/deploy/deploy.go`)**:
       - `RunUpdate` defaults `TargetDir` to `<workspace>/.gsd` (where `--workspace` defaults to `.`).
       - Fix `copyFile` so `strings.EqualFold(srcAbs, dstAbs)` returns an explicit `ErrSameSourceAndDestination` error rather than silently returning `nil`, and remove the `os.Executable()` self-copy fallback from `RunUpdate` so update never fakes an upgrade by copying itself.
       - Stage downloads/copies inside `<workspace>/.gsd/staging/<run-id>/` (workspace-contained temp/cache), verify `SHA256SUMS` (when present or required via `--sha256`), verify bundle completeness (`bundle.ValidateCompleteness`) and binary non-empty/executable header validity, preserve side-by-side `gsd-assets-v<version>.zip` files in `<workspace>/.gsd/`, perform Windows-safe atomic rename replacement (`targetExe` -> `targetExe.prev.bak`, staged binary -> `targetExe`, update `.gsd/gsd-assets.zip` and `.gsd/runtime-manifest.json`), and automatically roll back to `.prev.bak` and the prior bundle/manifest if any step fails.
    4. **Manifest Provenance & Skill/Doc Alignment (`templates/skills/install-harness/SKILL.md.tmpl`, `.github/skills/install-harness/SKILL.md`, `templates/skills/tune-harness/SKILL.md.tmpl`, `.github/skills/tune-harness/SKILL.md`, `.gsd/harness-manifest.yaml`)**:
       - Document and wire workspace-local `.gsd/gsd-assets-v<version>.zip` resolution and provenance recording (`gsd_home`, `gsd_version`, and `variables_used` keys `GSD_BUNDLE_PATH`, `GSD_BUNDLE_VERSION`, `GSD_BUNDLE_SHA256`, `GSD_RELEASE_TAG` in `.gsd/harness-manifest.yaml` alongside `.gsd/runtime-manifest.json`), without mutating immutable published schema mirrors (`schemas/harness-manifest/1.1.0.schema.json`) in place.
  * **Out of Scope**:
    * Third-party runtime provisioning (`47971057`), Bun/MCP package locality (`43C4AB20`), TUI installer (`3D6FA629`), autonomous Copilot-spawning `gsd install` wrapper (`61336141`), and broad CLI epic (`62F0F6A8`).
    * Unpacking engine template/schema directories into the target workspace (strictly forbidden by Core Rule 1 and `3F8CD2EF`).

### 1.2 Settled Design-Tree Decisions (`D1..D7`)

| ID | Question | Decision | Source | Rationale |
|---|---|---|---|---|
| `D1` | Where and when is the GSD assets ZIP built? | Exclusively at **release build time** in `.github/workflows/release.yml` (via `gsd bundle build`) and published as a GitHub Release asset (`gsd-assets-v<version>.zip` + `gsd-assets.zip` + `SHA256SUMS`). Customer `gsd install` and `gsd update` retrieve the pre-built release ZIP (from GitHub Releases or an offline/local pre-built `.zip` source) and **never** invoke `bundle.BuildZip` at install/update time. | `operator` | Explicit operator ruling (`NEW B ZIP DELIVERY RULING MUST BE DURABLE IN UPDATED STASH/DECISION/PLAN/ACCEPTANCE`). |
| `D2` | How are executable and ZIP versions paired and how do multiple versioned ZIPs coexist side-by-side (`3F8CD2EF`, `F3`, `F7`)? | Release tag `v<version>` pairs `gsd-<os>-<arch>[.exe]` with `gsd-assets-v<version>.zip` and `SHA256SUMS`. When `--version` is omitted (`latest`), `RunUpdate` resolves `latest` **exactly once** to an immutable release tag `v<version>` before downloading `SHA256SUMS`, `gsd-<os>-<arch>[.exe]`, and `gsd-assets-v<version>.zip` from that single tag (`F3`). In `<workspace>/.gsd/`, each version keeps its `gsd-assets-v<version>.zip` side-by-side; `.gsd/runtime-manifest.json` (`schema_version: "1.0.0"`, validated on read/write) is the **single commit point** recording `active_version`, `release_tag`, `executable_path`, `executable_sha256`, `bundle_path`, `bundle_sha256`, `installed_bundles[]`, and `rollback` metadata. | `operator` + `repo-fact` | Prevents cross-generation asset mixing during `latest` downloads (`F3`) and defines a single deterministic commit point (`F1`, `F7`). |
| `D3` | What is the single canonical executable/bundle selection and compatibility policy across `bundle.ResolveArchiveInDir`, `version.Home`, `RunInstall`/`RunUpdate`, and `install-harness`/`tune-harness` (`F7`)? | **Single Unified Selection & Compatibility Policy (`F7`)**: (1) Explicit `--home`/`--gsd-home`/`GSD_HOME` override; (2) When `<dir>/runtime-manifest.json` exists, validate `schema_version == "1.0.0"`, `active_version`, and `bundle_path` (`gsd-assets-v<active_version>.zip`) — if `runtime-manifest.json` is malformed, unknown-version, points to a missing/incomplete archive, or an uncommitted `activation-intent.json` is present, **fail closed** (`ErrRuntimeManifestInvalid` / `ErrActivationRecoveryRequired`) rather than silently falling back to another `.zip`; if the running binary's `version.Version != active_version`, `ResolveArchiveForVersion(dir, version.Version)` selects `gsd-assets-v<version.Version>.zip` if present side-by-side in `dir` and fails closed with `ErrBundleVersionMismatch` if absent; (3) When `runtime-manifest.json` is absent in `dir`, select exact `gsd-assets-v<version.Version>.zip` if present, else fall back to legacy `gsd-assets.zip`/`gsd.zip` **only when no mismatched `gsd-assets-v*.zip` files exist** (never silently promoting an arbitrary "highest semver" archive that mismatches the binary version). | `repo-fact` (`F7`) | Eliminates silent cross-version asset mismatch and arbitrary highest-semver fallback across `bundle`, `version`, and `deploy`. |
| `D4` | How should `gsd install` and `gsd update` serialize concurrent activations, recover from mid-activation crashes, and replace a running `.gsd/gsd.exe` on Windows (`F1`, `F2`)? | **Exclusive Workspace Activation Lock + Intent Journal + `runtime-manifest.json` Single Commit Point (`F1`, `F2`)**: Acquire OS lock `<workspace>/.gsd/.runtime-activate.lock` (`acquireOSLockFile`, share mode `0` on Windows / `flock` on Unix; concurrent contenders fail closed with `ErrActivationLocked`). Stage and verify in `<workspace>/.gsd/staging/<op-id>/`, write side-by-side `gsd-assets-v<target>.zip` via `ops.AtomicWriteFile`, write `<workspace>/.gsd/activation-intent.json`, rename live `.gsd/gsd(.exe)` -> `.gsd/gsd(.exe).prev.bak`, rename staged binary -> `.gsd/gsd(.exe)`, atomically write `runtime-manifest.json` (**the commit point**), update `.gsd/gsd-assets.zip`, and remove `activation-intent.json`. `RecoverInterruptedActivation` rolls back pre-commit interruptions and rolls forward post-commit interruptions. On Windows (`F2`), if `.prev.bak` is held open by a live `gsd mcp` process, `UpdateReport` sets `RunningBinaryReplacedWhileInUse: true` and `RestartRequired: true` so operators/agents know in-memory `gsd mcp` sessions run `PreviousVersion` until restarted. | `repo-fact` (`F1`, `F2`) | Multiple file renames are not a single atomic OS operation; an exclusive lock + intent journal + single manifest commit point provides deterministic crash recovery and reader consistency. |
| `D5` | How should `gsd update` prevent self-copy no-ops (`copyFile(src == dst)`) and enforce checksums for both remote release downloads and offline local `--source` packages (`F3`)? | `copyFile` returns `ErrSameSourceAndDestination` when `srcAbs == dstAbs`, and `RunUpdate` removes the `os.Executable()` self-copy path and `bundle.BuildZip` call. Before activation, `RunUpdate` requires trusted checksum verification of **both** the platform executable (plus PE `MZ` / ELF `\x7fELF` / Mach-O magic header validation) and `gsd-assets-v<ver>.zip` (plus `bundle.ValidateCompleteness`): via mandatory `SHA256SUMS` on release downloads, and via `<source>/SHA256SUMS` or explicit `--sha256` + `--binary-sha256` flags on offline local `--source` packages (failing closed with `ErrChecksumRequired` if unverified). | `operator` + `repo-fact` (`F3`) | Closes the `F3` gap between hardening promises and "when available / non-empty" implementation prose. |
| `D6` | How should `install-harness` and `tune-harness` record source archive provenance in `.gsd/harness-manifest.yaml` without mutating immutable published schema mirrors? | Record runtime/bundle provenance in `.gsd/runtime-manifest.json` AND in `.gsd/harness-manifest.yaml` using existing `1.1.0` schema fields `gsd_home` (`.gsd/gsd-assets-v<version>.zip`), `gsd_version` (`<version>`), and `variables_used` (`GSD_BUNDLE_PATH`, `GSD_BUNDLE_VERSION`, `GSD_BUNDLE_SHA256`, `GSD_RELEASE_TAG`), keeping `schemas/harness-manifest/1.1.0.schema.json` byte-for-byte immutable per the `157-S` compound learning. | `repo-fact` | Avoids the recurring schema-mirror-mutation-in-place defect (`docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md`) while providing full cryptographic and version provenance in both manifests. |
| `D7` | How are runtime executable and ZIP artifacts ignored by Git in target workspaces? | `RunInstall` and `RunUpdate` idempotently ensure a managed `# gsd-runtime-ignore` block in `<workspace>/.gitignore` (or `<workspace>/.git/info/exclude` when `--exclude-mode info-exclude` is passed) ignoring `.gsd/gsd`, `.gsd/gsd.exe`, `.gsd/*.exe`, `.gsd/*.old`, `.gsd/*.bak`, `.gsd/*.zip`, `.gsd/runtime-manifest.json`, `.gsd/staging/`, and `.gsd/runtime/` while keeping `.gsd/config.yaml` and `.gsd/harness-manifest.yaml` trackable. | `operator` | Explicitly required by `4E313C26`. |

### 1.3 Domain Glossary

* **Versioned Assets Bundle (`gsd-assets-v<version>.zip`)**: The deterministic, pre-built ZIP archive produced by `gsd bundle build` in release CI containing all `BundledRoots` (`templates`, `schemas`, `.github/agents`, `.github/skills`, `.github/instructions`, `.github/prompts`, `.github/policies`, `scripts`, `AGENTS.md`, `README.md`).
* **Runtime Manifest (`.gsd/runtime-manifest.json`)**: Machine-readable workspace-local state file tracking the active `gsd` executable version/SHA-256, active versioned ZIP path/SHA-256, side-by-side installed bundles list, and rollback pointers.
* **Staged Atomic Replacement**: Downloading and validating incoming runtime artifacts inside `<workspace>/.gsd/staging/<id>/` before swapping the live executable and active bundle pointer with automatic rollback on failure.

### 1.4 Runnable Objective Acceptance Checks (`AC1..AC5`)

| ID | Check / Command | `saw_red` (Before Implementation) | `green_after_red` (After Implementation) |
|---|---|---|---|
| `AC1` | `go test -v ./internal/bundle -run TestVersionedBundleResolutionAndCompleteness` | Test fails because `VersionedBundleFilename`, `ValidateCompleteness`, and side-by-side `gsd-assets-v<ver>.zip` resolution in `ResolveArchiveInDir` do not exist. | `ResolveArchiveInDir` selects the active/version-paired `gsd-assets-v<ver>.zip` across side-by-side archives and `ValidateCompleteness` rejects incomplete archives. |
| `AC2` | `go test -v ./internal/deploy -run TestRunInstallWorkspaceLocalRuntimeAndGitignore` | Test fails because `RunInstall` does not copy `gsd(.exe)` and `gsd-assets-v<ver>.zip` into `<workspace>/.gsd/` or write `.gitignore` rules, and writes outside `<workspace>` if `COPILOT_HOME` is unset. | Clean sandbox `RunInstall` writes `<workspace>/.gsd/gsd(.exe)`, `<workspace>/.gsd/gsd-assets-v<ver>.zip`, `.gsd/runtime-manifest.json`, and `.gitignore` rules with zero writes outside `<workspace>`, confirmed by `git check-ignore`. |
| `AC3` | `go test -v ./internal/deploy -run TestRunUpdateRejectsSelfCopyAndPerformsStagedAtomicSwapWithRollback` | Test fails because `copyFile(src, src)` returns `nil`, `RunUpdate` defaults to `~/.gsd` and self-copies `os.Executable()`, and has no rollback on swap failure. | `RunUpdate` targets `<workspace>/.gsd`, rejects self-copy and unpacked source dirs, verifies `SHA256SUMS` + completeness in `.gsd/staging/`, keeps side-by-side `gsd-assets-v*.zip`, and rolls back `.gsd/gsd(.exe)` and `.gsd/runtime-manifest.json` on simulated replacement failure. |
| `AC4` | `go test -v ./internal/verifyworkspace -run TestReleaseWorkflowAndInstallTuneZipProvenanceContract` | Test fails because `.github/workflows/release.yml` does not build `gsd-assets-v${version}.zip` or `SHA256SUMS`, and `install-harness`/`tune-harness` do not document versioned `.gsd/gsd-assets-v<version>.zip` provenance. | `.github/workflows/release.yml` builds versioned ZIP + `SHA256SUMS` with `persist-credentials: false` and SHA-pinned actions, and `install-harness`/`tune-harness` templates & mirrors pass parity verification. |
| `AC5` | `./gsd.exe verify-workspace --workspace . --json` | N/A (regression gate after template/mirror edits) | Exits `0` with `0` blockers, `0` strict schema blockers, and `0` warnings. |

## 2. Problem Frame & P-021 Traceability

### 2.1 Source Stash Entries

| Stash ID | Kind | Priority | Summary & Provenance |
|---|---|---|---|
| `4E313C26` | `feature` | `high` | Operator intake (2026-11-01T00:44:46Z) + RCA addendum (`46bf4157b1001090efa6cd9b4f09e6d2eff35fb4`): default workspace-local `.gsd/` installation of `gsd(.exe)` and versioned `.zip` bundle, `.gitignore`/`.git/info/exclude` rules, workspace-scoped `gsd update` with real version acquisition and Windows-safe atomic replacement/rollback. |
| `9EC66BB0` | `feature` | `medium` | Operator intake (2026-10-24): `gsd update` from release assets or local pre-built artifacts without PyPI, with version comparison/downgrade guard, `--dry-run`, and rollback. |
| `3F8CD2EF` | `feature` | `medium` | Operator intake (2026-09-25): distribute and install GSD assets as version-named `.zip` files (`gsd-assets-v<version>.zip`) supporting side-by-side versions in `.gsd/`, zero-unpacking reads during `install-harness` and `tune-harness`, checksum/completeness verification, and manifest provenance. |

### 2.2 Unconditional Duplicate Scan & Late-Identifier Reconciliation (P-021 C5/C6)

* **Unconditional Duplicate Scan (Obligation A)**: Consolidated `4E313C26`, `9EC66BB0`, and `3F8CD2EF` into Capability Track B (`DUPLICATE_SCAN_CONSOLIDATED`). Verified that `61336141` (autonomous Copilot-spawning CLI wrapper), `43C4AB20` (Bun/MCP locality), `3D6FA629` (TUI), and `47971057` (third-party runtime provisioner) are distinct and remain untouched in stash per `DARK_MODE_ACTIVE` scope boundaries.
* **Late-Identifier Reconciliation (Obligation B)**: All three entries are operator front-door intakes (`no late identifier found — operator front-door intakes`). Historical Python/PyPI assumptions in `9EC66BB0` were reconciled append-only via `backlogit_stash_edit`.

## 3. Options Evaluated & Trade-off Comparison

### Option A (Chosen): Pre-Built Release-CI Versioned ZIP (`gsd-assets-v<version>.zip` + `SHA256SUMS`) + Workspace-Root `.gsd/` Runtime Install/Update + `.gsd/runtime-manifest.json` Side-by-Side Selection & Atomic Windows Rollback

* **Pros**:
  - Satisfies the operator's explicit release-CI pre-built ZIP ruling (`install`/`update` never build a ZIP from unpacked source directories).
  - Supports multiple side-by-side `gsd-assets-v<version>.zip` archives in `<workspace>/.gsd/` (`3F8CD2EF`) while maintaining `.gsd/gsd-assets.zip` compatibility and `.gsd/runtime-manifest.json` active-version/rollback pointers.
  - Preserves 100% workspace/sandbox containment (Principle IV) for downloads, staging (`.gsd/staging/`), environment registration, and Git ignore rules.
  - Avoids mutating immutable published schema mirrors (`schemas/harness-manifest/1.1.0.schema.json`).
* **Cons**: Requires updating `TestRunUpdateProducesTwoFileInstall` and `TestLoadEnvLocalAndInstallEdgeCases` in `internal/deploy/deploy_test.go` to supply pre-built `.zip` fixtures (as `TestRunInstallFromZipBundle` already does) rather than raw unpacked repo roots.

### Option B (Rejected): Build ZIP On-the-Fly at Customer `gsd install` / `gsd update` Time

* **Reason for Rejection**: Explicitly forbidden by the operator's ruling ("The full templates/schemas/engine agent-skill/config and other files required by merge-install/tune-harness are pre-built into the versioned ZIP by the release CI pipeline... Install/update retrieves selected release ZIP; it must not build ZIP at customer install/update time").

### Option C (Rejected): Unpack Versioned ZIP into `<workspace>/.gsd/templates/` on Install

* **Reason for Rejection**: Violates Core Rule 1 ("Never mix gsd engine files with target workspace output"), `3F8CD2EF` ("installs into workspaces from the installed Zip file rather than a set of installed directories and files"), and the prompt ("do not globally extract engine tree into target workspace").

| Criterion | Option A (Chosen) | Option B (Client BuildZip) | Option C (Unpack Engine Tree) |
|---|---|---|---|
| Compliance with Operator ZIP Ruling | Full | Violates ruling | Violates ruling |
| Side-by-Side Versioned Archives (`3F8CD2EF`) | Supported (`gsd-assets-v<ver>.zip`) | Partial | Unsupported |
| Windows Running-Binary Safety | Atomic rename + `.prev.bak` rollback | Direct write fails on locked `.exe` | Direct write fails on locked `.exe` |

## 4. Decision and Promotion

* **Decision**: Adopt **Option A** and promote directly to `docs/plans/2026-11-01-track-b-workspace-runtime-and-versioned-zip-delivery-plan.md` for harvest into **Feature `227-F` / Shipment `234-S`**, sequenced immediately after `233-S` via an explicit `blocks` dependency (`234-S` depends on `233-S`).
