---
title: "Single-Binary Customer gsd install Bootstrap, .bin/ Capability-Pack Provisioning, v1.13.0+ Baseline Supportability, and TUI-Ready Engine"
description: "Operator-approved intent and requirements specification for single-binary customer gsd install bootstrap, .bin/ capability-pack binary provisioning, v1.13.0+ SemVer floor supportability, and TUI-ready Footstep engine architecture."
doc_type: product-spec
created_at: "2026-11-29T22:55:00Z"
status: approved
---

# Single-Binary Customer `gsd install` Bootstrap Specification

## Problem Statement

In a clean customer environment (no local GSD checkout, no pre-staged `.bin/`, and no global GSD state), downloading only the `gsd` executable (for example `gsd-windows-amd64.exe` or `gsd-linux-amd64`) and running `gsd install --workspace <dir>` currently fails unless `gsd-assets.zip` was manually pre-placed or `--bootstrap` was passed, provisions runtime state under `.gsd/` instead of `<workspace>/.bin/`, does not download selected capability-pack binaries (`backlogit`, `engram`, `kbdb`), defaults `--register` to `copilot-cli` (which copies GSD's Go-dogfood `.github/` agents and skills into `.copilot/`), and pins `backlogit` engine verification to exact minor line `"1.13"` (rejecting `1.14.0+`).

## Crystallized Intent (`GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED`)

### Settled Design Decisions (`D1..D6`)

* **D1 (Single-binary GSD runtime bootstrap into `<workspace>/.bin/`)**: When no local matching `gsd-assets-v<version.Version>.zip` is resolved via `--home`, `GSD_HOME`, `<workspace>/.bin/`, `<workspace>/.gsd/`, or executable directory (and `--offline` is not set), `gsd install` automatically downloads `SHA256SUMS` and `gsd-assets-v<version.Version>.zip` from GitHub Releases (or `--release-url`), verifies SHA-256 digests, PE/ELF/Mach-O headers, and bundle completeness, and atomically activates `gsd(.exe)`, `gsd-assets-v<ver>.zip`, `gsd-assets.zip`, and `runtime-manifest.json` into `<workspace>/.bin/`. `gsd update --workspace .` (when `--target-dir` is omitted) also defaults to `<workspace>/.bin/`, and `.bin/` takes priority ahead of `.gsd/` in `version.HomeE()`, `bundle.Open()`, and `deploy.ResolveInstallHomeE()` while removing `runtime.Caller(0)` build-host path leakage from production `version.HomeE()`.
* **D2 (Release workflow hardening)**: `.github/workflows/release.yml` builds cross-OS binaries with `-trimpath` and runs a post-build `--offline --home` bootstrap smoke check outside the repository tree before publishing release assets.
* **D3 (Declarative `.bin/` capability-pack binary provisioning)**: `templates/packs/capability-pack-registry.yaml` and `schemas/capability-pack-registry.schema.json` gain optional `runtime_distribution` metadata for external binary packs (`backlogit` `1.13.0+`, `agent-engram` `0.3.0-rc.1+` preferring stable `>= 0.3.0` once tagged, and `kbdb` `0.3.1+` matching `kbdb-*` first with `graphtor-docs-*` fallback extracted as `.bin/kbdb(.exe)`). Installed binaries `>= min_supported_version` are retained (never downgraded); absent or `< min_supported_version` binaries are downloaded, SHA-256-verified (`SHA256SUMS`, GitHub Release API `digest`, or pinned `baseline_sha256`), extracted safely via Go stdlib (`archive/zip`, `archive/tar`, `compress/gzip`), header-validated, and atomically installed into `<workspace>/.bin/` unless `--offline` or `--skip-pack-binaries` is set. KBDB HuggingFace embedding weights are never auto-downloaded during `gsd install`.
* **D4 (`v1.13.0+` same-major SemVer floor supportability)**: `internal/gates/engine_registry.go` (`VerifiedCascadeEngineMinorLines` and `BacklogitEngineCompatibilityRegistry`), `.gsd/config.yaml`, P-015 policy templates/mirrors, `shipment-reconcile` templates/mirrors, `.gsd/harness-manifest.yaml`, and compatibility docs switch from exact `"1.13"` matching to `"1.13+"` (`>= 1.13.0` and `< 2.0.0` same-major floor for released `X.Y.Z` builds via `bundle.CompareSemver >= 0`, rejecting `< 1.13.0`, unseen breaking major `>= 2.0.0`, and unreleased prerelease/`+dirty`/`-N-gSHA` builds on `CASCADE`), while retaining backward-compatible exact-minor, `min_version`/`min_cascade_version`, and empty-slice config override semantics.
* **D5 (Minimum runnable workspace surfaces & dogfood-leak prevention)**: `gsd install` writes `.gitignore` rules (`.bin/`, `.env`, `.env.*`, `!.env.example`, `.gsd/*` runtime rules) before writing binaries or secrets; creates `.env.local` (`0600`) from `templates/scripts/.env.local.tmpl` only if missing (never overwriting even with `--force`); renders `start.ps1` and `start.sh` natively in Go preserving custom tails via `internal/startupscript`; non-destructively creates/merges `<workspace>/.mcp.json` (`mcpServers.gsd` with `ops.DefaultRegistry().ProjectionAllowlist()` + selected `engram` and native `kbdb serve --read-only`, preserving existing user servers, never registering `backlogit` MCP, and accepting POSIX `./.bin/gsd` in `TestOperationSubstrateActivationContract`); defaults `--register` to `workspace` seeding only the 8 universal `.github/` bootstrap files when missing (backup+refresh on `--force`); and restricts legacy `setup-*` helpers to the universal bootstrap allowlist so Go-dogfood `.github/` artifacts never leak into consumer workspaces.
* **D6 (TUI-ready Footstep Engine without speculative TUI dependencies)**: `internal/deploy` is factored into UI-agnostic `InspectWorkspace(ctx, opts)` -> `BuildBootstrapPlan(inspection, opts)` -> `ExecuteBootstrapPlan(ctx, plan, observer)` stages with `ChecklistPrompter` and `InstallObserver` interfaces so future BubbleTea TUI work (Stash `3D6FA629` and `47971057`) plugs directly onto the engine while adding zero third-party TUI dependencies today (Constitution Principle VI).

### Scope Boundaries (Non-Goals)

* Do NOT render tailored project harness artifacts (`AGENTS.md`, `constitution`, `_orchestrator`, `_stage`, `_ship`, language engineers, review personas, `ci.yml`, `.backlog/`, `docs/`) during `gsd install` — composition remains owned by `/install-harness` (`auto-mergeinstall`).
* Do NOT add `charmbracelet/bubbletea`, `huh`, or `lipgloss` dependencies in this shipment (deferred to Stash `3D6FA629`).
* Do NOT auto-download KBDB HuggingFace embedding weights during `gsd install` (deferred to `kbdb` setup/sync and Stash `47971057`).
* Do NOT write outside `<workspace>` by default or overwrite `.env.local`, custom `.mcp.json` entries, or custom `start.{ps1,sh}` tails.

### Verified Live Upstream Release Matrix

| Pack / Binary | Repository | Baseline (`>=`) | Asset Pattern | Format | Digest Authority |
|---|---|---|---|---|---|
| `gsd` | `softwaresalt/GSD` | Exact `v<version.Version>` | `gsd-{linux-amd64,darwin-arm64,windows-amd64.exe}` + `gsd-assets-v<ver>.zip` | Raw + Zip | `SHA256SUMS` |
| `backlogit` | `softwaresalt/backlogit` | `1.13.0` (`v1.13.0`) | `backlogit-{darwin,linux,windows}-{amd64,arm64}(.exe)` | Raw | `SHA256SUMS` + API `digest` + pinned `baseline_sha256` |
| `agent-engram` | `softwaresalt/agent-engram` | `0.3.0-rc.1` (`v0.3.0-rc.1`) | `engram-{tag}-{x86_64-pc-windows-msvc.zip,x86_64-unknown-linux-gnu.tar.gz,aarch64-apple-darwin.tar.gz}` | `.zip` / `.tar.gz` | API `digest` + `SHA256SUMS` (if present) + pinned `baseline_sha256` |
| `kbdb` | `softwaresalt/kbdb` | `0.3.1` (`v0.3.1`) | `kbdb-{tag}-{rust_target}.{zip,tar.gz}` then `graphtor-docs-{tag}-{rust_target}.{zip,tar.gz}` | `.zip` / `.tar.gz` | `SHA256SUMS` + API `digest` + pinned `baseline_sha256` |

### Objective Acceptance Checks (`AC1..AC10`)

* **AC1**: Running `gsd install --workspace <cleanDir>` with no local `gsd-assets*.zip` fetches `SHA256SUMS` and `gsd-assets-v<ver>.zip` from `--release-url` (or GitHub Releases), verifies digests and headers, and activates `gsd(.exe)`, `gsd-assets-v<ver>.zip`, `gsd-assets.zip`, and `runtime-manifest.json` in `<cleanDir>/.bin/`.
* **AC2**: `--offline` makes zero network requests and fails closed (`ExitBootstrap`) when required `.bin/` runtime or selected pack binaries are absent, while succeeding offline when pre-staged.
* **AC3**: `version.HomeE()`, `bundle.Open()`, and `deploy.ResolveInstallHomeE()` resolve `<workspace>/.bin/` ahead of `<workspace>/.gsd/`, `gsd update --workspace .` defaults to `<workspace>/.bin/`, and `version.HomeE()` contains no `runtime.Caller(0)` source-tree fallback.
* **AC4**: `.github/workflows/release.yml` passes `-trimpath` on all `go build` commands and executes an isolated `--offline --home` bootstrap smoke check before release upload.
* **AC5**: Selected capability-pack binaries (`backlogit`, `engram`, `kbdb`) are provisioned into `<workspace>/.bin/` from verified archives/executables when absent or `< min_supported_version`, retained without downgrade when `>= min_supported_version`, and skipped when `--skip-pack-binaries` is passed.
* **AC6**: `AssessCascadeEngineSemantics` and `EvaluateEngineRegistryCompatibility` return `VERIFIED` for released `1.13.0`, `1.13.2`, `1.14.0`, and `1.15.0` under the `"1.13+"` same-major floor (`>= 1.13.0, < 2.0.0`), and `UNVERIFIED` for `1.12.0`, `2.0.0`, `1.13.0-rc1`, `1.14.0-rc1`, `1.13.0+dirty`, and `v1.13.0-829-ga623b0af`.
* **AC7**: `.gitignore` rules (`.bin/`, `.env`, `.env.*`, `!.env.example`, `.gsd/*`) are written prior to binary/secret creation; `.env.local` is created (`0600`) only when missing and never overwritten even with `--force`.
* **AC8**: `start.ps1` and `start.sh` render natively in Go preserving custom tails; `.mcp.json` non-destructively merges `gsd` + selected `engram` / `kbdb` (`serve --read-only`), preserves user servers, omits `backlogit`, and `TestOperationSubstrateActivationContract` accepts `./.bin/gsd`.
* **AC9**: `--register` defaults to `workspace`, seeding only the 8 universal `.github/` bootstrap files when missing (backup+refresh on `--force`), and legacy `setup-*` helpers copy only the universal bootstrap allowlist (never Go-dogfood `_stage`/`_ship`/`_orchestrator` artifacts).
* **AC10**: `internal/deploy` exposes `InspectWorkspace`, `BuildBootstrapPlan`, and `ExecuteBootstrapPlan` with `ChecklistPrompter` and `InstallObserver` interfaces and zero new third-party dependencies in `go.mod`.
