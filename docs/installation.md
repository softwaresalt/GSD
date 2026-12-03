---
title: Installation
description: Workspace-local installation of the GSD executable, asset bundle, tools, and harness
doc_type: guide
source: docs/installation.md
supersedes:
    - docs/getting-started.md#step-1-install-gsd-for-this-workspace
---

# Installation

> **Navigation**: [README](../README.md) · [Getting Started](getting-started.md) · [Installation](installation.md) · [Environment Setup](environment-setup.md) · [Primitives](primitives.md) · [Capability Packs](capability-packs.md) · [Tuning Guide](tuning-guide.md) · [Backlog Integration](backlog-integration.md) · [Credits](credits.md)

## Overview

GSD is installed **per workspace**. The workspace owns the executable, asset
bundle, external tools, generated harness artifacts, configuration, and mutable
state. The preferred executable location is the repository-root `.bin/`
directory.

```text
trusted distribution          one workspace sandbox
single gsd binary ───────────▶ .bin/
                              gsd + gsd-assets-v<version>.zip
                              backlogit + engram + kbdb
                              .github/
                              AGENTS.md
                              .gsd/
                              docs/
```

For normal customers, GSD starts from **one release executable**:

1. Download `gsd` (`gsd.exe` on Windows).
2. Run `gsd install --workspace <dir>`.

The executable resolves the immutable `v<version>` release, downloads
`SHA256SUMS` and `gsd-assets-v<version>.zip`, verifies the checksums and
executable header, and activates the runtime under `<workspace>/.bin/`. It also
provisions selected capability-pack binaries there. `gsd` reads templates,
schemas, and assets directly from the Zip in memory; it never extracts an
engine tree.

For later updates, the workspace target is `.bin/` by default:

```powershell
.\.bin\gsd.exe update --workspace . --target-dir .\.bin --register none
```

```bash
./.bin/gsd update --workspace .
```

`--target-dir` remains available as an explicit override.

## One-Command Native Install (`gsd install`)

Run the downloaded release executable directly; no pre-staged `.bin/`, source
checkout, or global `~/.gsd/` is required. The default `--register workspace`
mode seeds missing universal bootstrap files:

```powershell
.\gsd-windows-amd64.exe install --workspace . --preset full
```

```bash
./gsd-linux-amd64 install --workspace . --preset full
```

### What `gsd install` does (six phases)

`gsd install` executes a deterministic, single-pass sequence natively inside the Go binary:

| Phase | Action | Safety |
|---|---|---|
| **preflight** | Verify prerequisites (`git`; optional `gh` and the target CLI). Fail closed on missing hard prerequisites. Also detects per-pack **presence and version** for `backlogit`/`engram`/`kbdb` (`<tool> --version`; kbdb also checks `.kbdb/bin/`). | Read-only |
| **checklist** | Print detected pack versions and freeze the selected action set. Explicit `--packs` wins; interactive selection is available for TUI/headless-compatible planning. | Read-only plan |
| **bootstrap** | Resolve a local bundle or, on an implicit miss, download and verify the immutable release runtime into `<workspace>/.bin/`. Offline mode makes zero release requests and fails closed if no local `--home` can supply the runtime. | SHA-256, path, and executable-header checks |
| **register** | Default to workspace registration: seed exactly the eight universal `.github/` files; `vscode` uses `<workspace>/.vscode/settings.json`. Legacy client-global targets remain explicit compatibility options. | Non-destructive; backups on force |
| **scaffold** | Write `.gitignore` runtime rules before activation, retain or provision selected pack binaries under `.bin/`, write `.gsd/config.yaml`, and create runnable `.env.local`, `start.ps1`, `start.sh`, and merged `.mcp.json` surfaces. `.env.local` is create-only. | cwd-only; backup-before-overwrite; never clobbers `.env.local` |
| **compose** | **Handoff only** — prints `/install-harness preset=<preset>`. Template composition is performed by the AI agent reading directly from `gsd-assets.zip`. | cwd-only |
| **verify** | Runs `gsd verify-workspace` directly against `gsd-assets.zip` when `.gsd/harness-manifest.yaml` is present. | cwd-only |

### Flags (`gsd install`)

| Flag | Default | Purpose |
|---|---|---|
| `--workspace`, `-w` | `.` | Target workspace root |
| `--preset` | `full` | Install shape: `starter`, `standard`, `full` |
| `--packs` | *(preset defaults)* | Omitted resolves to the preset's default packs; `all` selects every registry pack (`agent-engram`, `backlogit`, `kbdb`); or pass a comma-separated subset. The legacy name `graphtor-docs` is accepted as an alias for `kbdb` and logs `LEGACY_PACK_ALIAS`. Folded core pack names (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) are ignored with `FOLDED_CORE_PACK` because they are part of the core harness |
| `--register` | `workspace` | AI environment: `workspace`, `vscode`, `copilot-cli`, `claude`, `codex`, `none` |
| `--home`, `--gsd-home` | *(auto)* | Explicit `gsd-assets.zip` (or directory) override |
| `--offline` | off | Forbid network acquisition; a missing runtime or selected pack binary exits `2` without HTTP requests |
| `--skip-pack-binaries` | off | Skip missing or below-minimum capability-pack binary provisioning |
| `--release-url` | GitHub Releases | Override the immutable release origin (HTTPS, or loopback HTTP in tests) |
| `--bootstrap` | off | Legacy compatibility alias for the same unified bootstrap plan |
| `--interactive` | off | Opt in to interactive check/uncheck prompts in the pre-merge-install checklist phase |
| `--dry-run` | off | Print the plan without mutating anything |
| `--force` | off | Overwrite an existing `.gsd/config.yaml` (a timestamped backup is written first) |
| `--json` | off | Emit structured JSON report |

### Examples

Preview the full plan without changing anything:

```bash
./.bin/gsd install --workspace . --dry-run
```

First-time bootstrap and workspace scaffold:

```bash
./gsd-linux-amd64 install --workspace . --preset full
```

Exit codes: `0` success, `1` preflight, `2` bootstrap, `3` register, `4` scaffold, `5` verify.

## Installing or Updating the Two-File Package (`gsd update`)

Install or update the workspace-local package without registering any
user-scoped configuration:

```bash
# From an existing workspace-local executable:
./.bin/gsd update --workspace .

# From a trusted local source checkout or versioned Zip:
./.bin/gsd update --workspace . --source /path/to/release-assets
```

For an offline first bootstrap, pass a verified local `--home` bundle. The `setup-*`
commands remain legacy compatibility mechanisms that write AI-client
configuration outside the workspace; they are not a sandbox-local install path
and should not be used as the normal recommendation.

## Verify the Installation

```bash
./.bin/gsd home
./.bin/gsd version
./.bin/gsd bundle list --gsd-home ./.bin
```

### How agents and CLI commands find `gsd-assets.zip`

Legacy `gsd_home` compatibility lookup currently occurs in this order:

1. Explicit `--home` / `GSD_HOME`
2. A version-matched archive in `<workspace>/.bin/`, then legacy `.gsd/`
3. A matching bundle next to the executable or in the source checkout
4. Legacy user-home `.gsd` fallback

Do not rely on item 4. Put all related tool executables under `.bin/`.

## After Installing

1. **Configure your workspace (optional)** — `gsd install` scaffolds `.gsd/config.yaml` automatically, or you can customize it manually. See [Getting Started → Configure Your Workspace](getting-started.md#step-2-configure-your-workspace-optional).
2. **Compose a harness** — run the agent installer against your workspace:

   ```text
   /install-harness preset=standard
   ```

   The generated `start.ps1`/`start.sh` loads `.env.local`, prepends `.bin/`,
   performs selected sidecar synchronization, and launches the configured AI
   client. Run `/install-harness` from that session. KBDB embedding-model
   weights are created by KBDB's own setup/sync path, never by `gsd install`.

   See [Getting Started → Install a Harness](getting-started.md#step-3-install-a-harness-into-a-target-workspace) for the full walkthrough.

## Next Steps

* **[Getting Started](getting-started.md)** — Full walkthrough, workspace configuration, and post-install verification
* **[Environment Setup](environment-setup.md)** — Per-environment registration
* **[Capability Packs](capability-packs.md)** — Overlay pattern and pack catalog
* **[Tuning Guide](tuning-guide.md)** — Maintain and adapt your harness as the codebase evolves
