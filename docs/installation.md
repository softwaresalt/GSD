---
title: Installation
description: Workspace-local installation of the GSD executable, asset bundle, tools, and harness
doc_type: guide
source: docs/installation.md
supersedes:
    - docs/getting-started.md#step-1-install-gsd-for-this-workspace
---

> **Navigation**: [README](../README.md) · [Getting Started](getting-started.md) · [Installation](installation.md) · [Environment Setup](environment-setup.md) · [Primitives](primitives.md) · [Capability Packs](capability-packs.md) · [Tuning Guide](tuning-guide.md) · [Backlog Integration](backlog-integration.md) · [Credits](credits.md)

## Overview

GSD is installed **per workspace**. The workspace owns the executable, asset
bundle, external tools, generated harness artifacts, configuration, and mutable
state. The preferred executable location is the repository-root `.bin/`
directory.

```text
trusted distribution          one workspace sandbox
gsd + gsd-assets.zip ───────▶ .bin/
                              .github/
                              AGENTS.md
                              .gsd/
                              docs/
```

GSD distributes as a **two-file combination**:

1. `gsd` (`gsd.exe` on Windows) — the standalone compiled Go executable
2. `gsd-assets.zip` — the single Zip archive containing all templates, schemas, agents, skills, instructions, policies, and scripts

`gsd` reads templates, schemas, and assets directly from the Zip in memory; it
does not extract the engine tree. For a new workspace, copy the two files into
`.bin/` from a trusted release or source build. For later updates, invoke the
workspace-local executable with an explicit target:

```powershell
.\.bin\gsd.exe update --workspace . --target-dir .\.bin --register none
```

```bash
./.bin/gsd update --workspace . --target-dir ./.bin --register none
```

`--target-dir` is the supported local destination override. Omitting it uses
the current CLI's compatibility default of `<workspace>/.gsd`; that is not the
preferred tool location.

## One-Command Native Install (`gsd install`)

Run the workspace-local executable, then bootstrap any missing installer/tuner agents, install/tune/discovery skills, and prompts into client-discoverable workspace paths (`.github/...`) because `--register none` skips global client registration. Extract only missing files so existing local customizations are never overwritten without going through the reviewed merge/backup workflow (`/install-harness` or `/tune-harness`):

```powershell
.\.bin\gsd.exe install --workspace . --home .\.bin --preset full --register none
foreach ($entry in @(
  '.github/agents/auto-mergeinstall.agent.md',
  '.github/agents/auto-tune.agent.md',
  '.github/skills/install-harness/SKILL.md',
  '.github/skills/tune-harness/SKILL.md',
  '.github/skills/workspace-discovery/SKILL.md',
  '.github/prompts/install-harness.prompt.md',
  '.github/prompts/tune-harness.prompt.md'
)) {
  if (-not (Test-Path -LiteralPath $entry)) {
    .\.bin\gsd.exe bundle extract-file $entry --output $entry --gsd-home .\.bin
  }
}
```

```bash
./.bin/gsd install --workspace . --home ./.bin --preset full --register none
for entry in \
  .github/agents/auto-mergeinstall.agent.md \
  .github/agents/auto-tune.agent.md \
  .github/skills/install-harness/SKILL.md \
  .github/skills/tune-harness/SKILL.md \
  .github/skills/workspace-discovery/SKILL.md \
  .github/prompts/install-harness.prompt.md \
  .github/prompts/tune-harness.prompt.md; do
  [ -e "$entry" ] || ./.bin/gsd bundle extract-file "$entry" --output "$entry" --gsd-home ./.bin
done
```

### What `gsd install` does (six phases)

`gsd install` executes a deterministic, single-pass sequence natively inside the Go binary:

| Phase | Action | Safety |
|---|---|---|
| **preflight** | Verify prerequisites (`git`; optional `gh` and the target CLI). Fail closed on missing hard prerequisites. Also detects per-pack **presence and version** for `backlogit`/`engram`/`kbdb` (`<tool> --version`; kbdb also checks `.kbdb/bin/`). | Read-only |
| **checklist** | Pre-merge-install checklist: prints a REPORT-ONLY per-pack recommended action (`retain-present` / `needs-install (deferred)` / `unsupported-undetectable`). Pass `--interactive` to opt into interactive prompts. | Read-only / report |
| **bootstrap** | Resolve the bundle, or when `--bootstrap` is passed, provision a compatibility runtime under `<workspace>/.gsd/`. | Workspace-contained; prefer `.bin/` + `--home` for normal use |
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
| `--bootstrap` | off | Opt in to current `.gsd/` runtime-compatibility provisioning; not the preferred `.bin/` installation path |
| `--interactive` | off | Opt in to interactive check/uncheck prompts in the pre-merge-install checklist phase |
| `--dry-run` | off | Print the plan without mutating anything |
| `--force` | off | Overwrite an existing `.gsd/config.yaml` (a timestamped backup is written first) |
| `--json` | off | Emit structured JSON report |

### Examples

Preview the full plan without changing anything:

```bash
./.bin/gsd install --workspace . --home ./.bin --dry-run --register none
```

First-time bootstrap and workspace scaffold:

```bash
./.bin/gsd install --workspace . --home ./.bin --preset full --register none
for entry in \
  .github/agents/auto-mergeinstall.agent.md \
  .github/agents/auto-tune.agent.md \
  .github/skills/install-harness/SKILL.md \
  .github/skills/tune-harness/SKILL.md \
  .github/skills/workspace-discovery/SKILL.md \
  .github/prompts/install-harness.prompt.md \
  .github/prompts/tune-harness.prompt.md; do
  [ -e "$entry" ] || ./.bin/gsd bundle extract-file "$entry" --output "$entry" --gsd-home ./.bin
done
```

Exit codes: `0` success, `1` preflight, `2` bootstrap, `3` register, `4` scaffold, `5` verify.

## Installing or Updating the Two-File Package (`gsd update`)

Install or update the workspace-local package without registering any
user-scoped configuration:

```bash
# From an existing workspace-local executable:
./.bin/gsd update --workspace . --target-dir ./.bin --register none

# From a trusted local source checkout or versioned Zip:
./.bin/gsd update --workspace . --source /path/to/GSD --target-dir ./.bin --register none
```

For the first bootstrap, copy `gsd` / `gsd.exe` and `gsd-assets.zip` from a
trusted distribution into `.bin/`, then use the commands above. The `setup-*`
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
2. A matching bundle in the workspace
3. A matching bundle next to the executable or in the source checkout
4. Legacy user-home `.gsd` fallback

Do not rely on item 4. For deterministic sandbox-local execution, pass
`--home ./.bin` where supported, and put all related tool executables under
`.bin/`.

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
