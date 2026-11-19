---
title: gsd
description: Workspace-local, sandboxed agent harness framework that composes AI coding assistant primitives inside each repository
doc_type: guide
source: README.md
---

# gsd

A workspace-local, sandboxed agent harness framework that composes AI coding assistant primitives inside each repository. Discover your workspace's technology stack, then generate a customized set of agents, instructions, skills, prompts, policies, and constitutional foundations — all tailored to your codebase.

Each workspace owns its GSD executable, asset bundle, external-tool binaries,
harness artifacts, and mutable state. Put workspace tools in the root `.bin/`
directory and invoke them by an explicit workspace-relative path. A shared
release or source distribution may supply copies, but normal execution does not
discover or traverse a user-home installation.

## The Problem

Modern AI coding assistants (GitHub Copilot, Claude Code, Cursor, Codex) work dramatically better with structured guidance: agent definitions, skill workflows, coding instructions, review personas, and workflow policies. Building these from scratch for every repo is tedious. Maintaining them as the codebase evolves is worse.

## How It Works

```text
 Discover              Install               Tune
 ───────── ──────▶ ─────────── ──────▶ ─────────
 Scan workspace        Compose tailored       Adapt harness as
 profile: languages,   harness from the       the codebase,
 frameworks, build     10 universal           docs, and team
 tools, CI/CD          primitive templates    conventions evolve
```

```text
┌──────────────────────────┐       ┌──────────────────────────┐
│ shared distribution      │       │ one workspace sandbox    │
│ release / trusted source │──────▶│ .bin/                    │
│                          │ copy  │   gsd(.exe) + assets     │
│ no shared runtime state  │       │   backlogit, Engram, ... │
│                          │       │ .github/ harness output  │
│                          │       │ AGENTS.md                │
│                          │       │ .gsd/ config + state     │
└──────────────────────────┘       └──────────────────────────┘
```

## The 10 Primitives

Every effective agent harness implements these irreducible primitives ([deep reference](docs/primitives.md)):

| # | Primitive | Purpose |
|---|-----------|---------|
| 1 | **State, Context & Knowledge Retrieval** | Durable memory, checkpoints, retrieval, compaction |
| 2 | **Task Granularity & Horizon Scoping** | Decompose work to prevent error compounding |
| 3 | **Model Routing & Escalation** | Match model capability to task complexity |
| 4 | **Orchestration, Delegation & Lifecycle Handoffs** | Sequence agents through a feature/chore lifecycle |
| 5 | **Tool Execution, Safety Modes & Guardrails** | Safe environment mutation with policy enforcement |
| 6 | **Injection Points & Dynamic Reminders** | Surface constraints exactly when needed |
| 7 | **Observability & Evaluation** | Track agent efficacy, output quality, and entropy |
| 8 | **Workflow Policy** | Cross-agent sequencing and gate enforcement |
| 9 | **Repository Knowledge & Agent Legibility** | Structure the repo as a navigable knowledge base |
| 10 | **Operational Closure & Feedback** | Verify runtime behavior and close the delivery loop |

## Presets & Capability Packs

Start light and grow. Presets control the installation shape; capability packs overlay deeper behavior on top.

| Preset | Scope | Best For |
|---|---|---|
| **starter** | Core planning, execution, guardrails, repo knowledge | First adoption, smaller repos |
| **standard** | Full 10-primitive harness | Most application and service repositories |
| **full** | Full harness plus recommended capability packs | Teams wanting deeper verification |

| Pack | Purpose |
|---|---|
| **agent-engram** | Indexed search, code graph lookup, workspace binding |
| **backlogit** | backlogit-native query, queue, dependencies, memory/checkpoints, and traceability |
| **browser-verification** | Browser-aware runtime verification for web UIs |
| **continuous-learning** | Observation capture, instinct formation, learned artifacts |
| **strict-safety** | Explicit ProposedAction / ActionRisk / ActionResult tracking |
| **release-observability** | Richer operational closure and monitoring |
| **adversarial-review** | Multi-model consensus review and escalation |
| **kbdb** | Indexed local documentation search and semantic retrieval (formerly `graphtor-docs`) |

See [Capability Packs](docs/capability-packs.md) for the full overlay contract and pack details.

## Quick Start

GSD ships as a **two-file distribution package**: the compiled `gsd`
executable (`gsd.exe` on Windows) and `gsd-assets.zip`. Copy that distribution
into the workspace's root `.bin/` directory for normal use. `gsd` reads the
bundle directly in memory without extracting an engine tree into the
workspace. Full installation details live in the
**[Installation](docs/installation.md)** guide.

```powershell
# Windows: bootstrap or update this workspace's .bin copy.
# Run from a previously available local GSD executable or after copying
# the release's two files into .bin.
.\.bin\gsd.exe update --workspace . --target-dir .\.bin --register none

# Scaffold this workspace without global registration:
.\.bin\gsd.exe install --workspace . --home .\.bin --preset full --register none

# Bootstrap the installer/tuner agents, install/tune/discovery skills, and prompts into
# client-discoverable workspace paths (.github/...) before invoking /install-harness or /tune-harness.
# Extract only missing files; route existing-file updates through the reviewed
# merge/backup workflow (/install-harness or /tune-harness):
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

# Compose a harness (from the target workspace — reads directly from gsd-assets.zip without unpacking)
/install-harness preset=standard

# Run the full Stage -> Ship lifecycle through the Orchestrator
/feature-flow

# Prefer P-016 planning overlap when it will not create parallel implementation branches/worktrees
/feature-flow-parallel

# Run bounded P-017 dark factory mode through the Orchestrator
/feature-flow-dark

# Run deterministic verification against an installed workspace
.\.bin\gsd.exe verify-workspace --workspace . --gsd-home .\.bin
```

On POSIX systems, use the equivalent executable spelling
`./.bin/gsd` and `--target-dir ./.bin`. A current `gsd install` compatibility
path may mirror its executable and bundle under `.gsd/`; that is runtime
compatibility state, not the preferred tool-install location.

### MCP runtime prerequisites

Put JavaScript launchers and native tools under the workspace root `.bin/`
(`bun`, `bunx`, backlogit, Engram, kbdb, and GSD). Configure MCP and scripts
with workspace-relative commands such as `./.bin/gsd`; do not require user-home
discovery or a global `PATH` entry. If an MCP launcher must remain bare `bunx`
instead of verified `bunx --bun`, keep a workspace-local Node-compatible
runtime available because package shebangs may still delegate to Node.

See [Installation](docs/installation.md) for environment registration, install
methods, upgrade/migration steps, and the legacy `gsd_home` compatibility
order. Global and user-home lookup are compatibility behavior, not the
recommended sandbox-local setup.

If the target workspace is Git-backed, treat install and tune output as
feature-branch work. gsd may still generate local uncommitted changes
while you are on the default branch, but the intended review path is feature
branch plus pull request, not a direct commit or push to the default branch.

See [Getting Started](docs/getting-started.md) for the full walkthrough, including workspace configuration, install layers, selective installation, and post-install verification.

## Workflow Entry Points

After a harness is installed, the primary user-facing lifecycle entrypoints are:

| Prompt | Use When | What It Does |
|---|---|---|
| `/feature-flow` | You want the normal full lifecycle for the next feature or chore | Routes through the Orchestrator, which runs the standard sequential Stage -> Ship workflow |
| `/feature-flow-parallel` | You want the same lifecycle but prefer P-016-compliant planning overlap when safe | Routes through the Orchestrator, which lets Stage plan ahead only when doing so does not create parallel implementation branches/worktrees; otherwise it falls back to sequential mode |
| `/feature-flow-dark` | You want the same lifecycle in bounded P-017 dark factory mode | Routes through the Orchestrator using the exact `Run pipeline in dark mode` trigger, records `DARK_MODE_ACTIVE`, and keeps local review, merge, telemetry, and closure gates mandatory |

These are workflow aliases, not separate pipelines, over the existing Orchestrator workflow. They do not bypass Stage, Ship, the backlog model, or shipment policies. `feature-flow-parallel` does not authorize parallel implementation branches/worktrees; the only extra worktree exception is explicit Stage spike/research investigation with no implementation, template/source/config mutation, shipment claim, PR preparation, or Ship execution. `feature-flow-dark` is not a safety bypass: P-001, P-009, P-014, P-016, P-017, required checks, telemetry, and closure still apply.

## Documentation

| Document | Description |
|---|---|
| [Getting Started](docs/getting-started.md) | Install gsd, configure your workspace, compose a harness |
| [Installation](docs/installation.md) | Authoritative install path: scripted one-command deploy and manual pip/clone/plugin |
| [Environment Setup](docs/environment-setup.md) | Per-environment registration (VS Code, Copilot CLI, Claude Code, Codex, Cursor) |
| [Primitives](docs/primitives.md) | Deep reference for the 10 irreducible harness primitives |
| [Capability Packs](docs/capability-packs.md) | Overlay pattern, pack catalog, and composition rules |
| [Tuning Guide](docs/tuning-guide.md) | Maintain and adapt your harness as the codebase evolves, including checksum drift and schema-contract upgrades |
| [Backlog Integration](docs/backlog-integration.md) | Backlog tool detection, registry abstraction, and manual registration |
| [Credits](docs/credits.md) | Sources of inspiration, research, and tools that shaped gsd |
| [1.6.0 Release Notes](docs/releases/1.6.0-release-notes.md) | What changed in 1.6.0, with the [upgrade guide](docs/releases/1.6.0-upgrade-guide.md) for downstream workspaces |

## Acknowledgements

gsd builds on [METR Time Horizons research](docs/credits.md), [OpenAI harness engineering](docs/credits.md), [Anthropic Constitutional AI](docs/credits.md), [atv-starterkit](https://github.com/microsoft/atv-starterkit), [backlogit](https://github.com/softwaresalt/backlogit), and established software engineering practice. See [Credits](docs/credits.md) for the full breakdown.

## License

MIT
