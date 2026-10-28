---
title: Installation
description: The authoritative install path for gsd — two-file executable + gsd-assets.zip package with native gsd install and gsd update
doc_type: guide
source: docs/installation.md
supersedes:
    - docs/getting-started.md#step-1-install-gsd-globally
---

> **Navigation**: [README](../README.md) · [Getting Started](getting-started.md) · [Installation](installation.md) · [Environment Setup](environment-setup.md) · [Primitives](primitives.md) · [Capability Packs](capability-packs.md) · [Tuning Guide](tuning-guide.md) · [Backlog Integration](backlog-integration.md) · [Credits](credits.md)

## Overview

gsd is installed **once to a global location** as a **two-file package** and invoked against target workspaces. The target workspace receives only the generated harness artifacts — never gsd engine files, templates, or schemas.

```text
┌──────────────────────────┐       ┌──────────────────────────┐
│  gsd (global two-file)   │       │  target workspace        │
│  ~/.gsd/                 │       │  ~/projects/my-app/      │
│    gsd (.exe)            │──────▶│  AGENTS.md               │
│    gsd-assets.zip        │ reads │  .github/agents/ ...     │
│  (read directly in-mem)  │ zip,  │  .backlog/  .gsd/        │
└──────────────────────────┘ output└──────────────────────────┘
```

GSD installs and updates as a **simple two-file combination** — with no `.ps1` or `.sh` installer scripts required:

1. `gsd` (`gsd.exe` on Windows) — the standalone compiled Go executable
2. `gsd-assets.zip` — the single Zip archive containing all templates, schemas, agents, skills, instructions, policies, and scripts

`gsd` reads templates, schemas, and assets **directly from `gsd-assets.zip` in memory** without unpacking the Zip file anywhere on disk (`gsd install`, `gsd update`, `gsd bundle list`, `gsd bundle read`, `gsd verify-workspace`, `gsd routing resolve`, `gsd setup-*`). To install or update GSD on any machine, simply place those two files (`gsd.exe` + `gsd-assets.zip`) into a directory on `PATH` (such as `~/.gsd/`) or run `gsd update`.

## One-Command Native Install (`gsd install`)

Run `gsd install` directly from the `gsd` executable in any target workspace:

```bash
gsd install --bootstrap --preset full
```

### What `gsd install` does (six phases)

`gsd install` executes a deterministic, single-pass sequence natively inside the Go binary:

| Phase | Action | Safety |
|---|---|---|
| **preflight** | Verify prerequisites (`git`; optional `gh` and the target CLI). Fail closed on missing hard prerequisites. Also detects per-pack **presence and version** for `backlogit`/`engram`/`kbdb` (`<tool> --version`; kbdb also checks `.kbdb/bin/`). | Read-only |
| **checklist** | Pre-merge-install checklist: prints a REPORT-ONLY per-pack recommended action (`retain-present` / `needs-install (deferred)` / `unsupported-undetectable`). Pass `--interactive` to opt into interactive prompts. | Read-only / report |
| **bootstrap** | Locate `gsd-assets.zip` (`gsd_home`), or when `--bootstrap` is passed, install/copy the two-file package (`gsd` + `gsd-assets.zip`) into `~/.gsd/`. | Out-of-cwd; gated behind explicit `--bootstrap` |
| **register** | Register the AI environment (`setup-vscode`, `setup-copilot-cli`, `setup-claude`, `setup-codex`) directly from `gsd-assets.zip`. | Per-environment config |
| **scaffold** | Read `templates/packs/capability-pack-registry.yaml` directly from `gsd-assets.zip` in memory and write `.gsd/config.yaml` with the preset and its resolved capability packs. Capability packs are external tool integrations (`agent-engram`, `backlogit`, `kbdb`); `standard` and `starter` resolve to `capability_packs: []`, and all internal skills and guardrails install with the core harness. | cwd-only; backup-before-overwrite; never clobbers `.env.local` |
| **compose** | **Handoff only** — prints `/install-harness preset=<preset>`. Template composition is performed by the AI agent reading directly from `gsd-assets.zip`. | cwd-only |
| **verify** | Runs `gsd verify-workspace` directly against `gsd-assets.zip` when `.gsd/harness-manifest.yaml` is present. | cwd-only |

### Flags (`gsd install`)

| Flag | Default | Purpose |
|---|---|---|
| `--workspace`, `-w` | `.` | Target workspace root |
| `--preset` | `full` | Install shape: `starter`, `standard`, `full` |
| `--packs` | *(preset defaults)* | Omitted resolves to the preset's default packs; `all` selects every registry pack (`agent-engram`, `backlogit`, `kbdb`); or pass a comma-separated subset. The legacy name `graphtor-docs` is accepted as an alias for `kbdb` and logs `LEGACY_PACK_ALIAS`. Folded core pack names (`browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, `adversarial-review`) are ignored with `FOLDED_CORE_PACK` because they are part of the core harness |
| `--register` | `copilot-cli` | AI environment: `vscode`, `copilot-cli`, `claude`, `codex`, `none` |
| `--home`, `--gsd-home` | *(auto)* | Explicit `gsd-assets.zip` (or directory) override |
| `--bootstrap` | off | Opt in to populating `~/.gsd/` with `gsd` + `gsd-assets.zip` |
| `--interactive` | off | Opt in to interactive check/uncheck prompts in the pre-merge-install checklist phase |
| `--dry-run` | off | Print the plan without mutating anything |
| `--force` | off | Overwrite an existing `.gsd/config.yaml` (a timestamped backup is written first) |
| `--json` | off | Emit structured JSON report |

### Examples

Preview the full plan without changing anything:

```bash
gsd install --dry-run
```

First-time bootstrap and workspace scaffold:

```bash
gsd install --bootstrap --preset full --register copilot-cli
```

Exit codes: `0` success, `1` preflight, `2` bootstrap, `3` register, `4` scaffold, `5` verify.

## Installing or Updating the Two-File Package (`gsd update`)

To install or update the global two-file package (`~/.gsd/gsd` + `~/.gsd/gsd-assets.zip`) and refresh your AI environment registration:

```bash
# Update ~/.gsd/gsd and ~/.gsd/gsd-assets.zip and register Copilot CLI
gsd update

# Update from a local source checkout or zip bundle
gsd update --source . --target-dir ~/.gsd
```

Or copy the two files (`gsd` / `gsd.exe` and `gsd-assets.zip`) directly into any directory on `PATH` and run:

```bash
gsd setup-copilot-cli   # or setup-vscode, setup-claude, setup-codex
```

## Verify the Installation

```bash
gsd home          # prints the path to gsd-assets.zip (or source directory)
gsd version       # prints the version
gsd bundle list   # lists entries inside gsd-assets.zip without unpacking
```

### How agents and CLI commands find `gsd-assets.zip`

The `gsd_home` path is resolved in this order:

1. `GSD_HOME` environment variable (pointing to `gsd-assets.zip` or its directory)
2. `gsd-assets.zip` alongside the `gsd` (`gsd.exe`) executable
3. Output of `gsd home` (if on `PATH`)
4. `~/.gsd/gsd-assets.zip` (or `~/.gsd/`) default

## After Installing

1. **Configure your workspace (optional)** — `gsd install` scaffolds `.gsd/config.yaml` automatically, or you can customize it manually. See [Getting Started → Configure Your Workspace](getting-started.md#step-2-configure-your-workspace-optional).
2. **Compose a harness** — run the agent installer against your workspace:

   ```text
   /install-harness preset=standard
   ```

   See [Getting Started → Install a Harness](getting-started.md#step-3-install-a-harness-into-a-target-workspace) for the full walkthrough.

## Next Steps

* **[Getting Started](getting-started.md)** — Full walkthrough, workspace configuration, and post-install verification
* **[Environment Setup](environment-setup.md)** — Per-environment registration
* **[Capability Packs](capability-packs.md)** — Overlay pattern and pack catalog
* **[Tuning Guide](tuning-guide.md)** — Maintain and adapt your harness as the codebase evolves
