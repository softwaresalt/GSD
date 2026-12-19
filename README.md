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
│ single release binary    │ build │   gsd(.exe) + assets zip │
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

GSD can start from one downloaded release executable (`gsd` or `gsd.exe`).
Run it with `install --workspace <dir>` in a clean workspace; the executable
fetches and SHA-256-verifies the matching versioned `gsd-assets-v<version>.zip`,
activates `gsd`, the bundle, and the runtime manifest in `<workspace>/.bin/`,
and provisions selected `backlogit`, `engram`, and `kbdb` release binaries there.
Use `--offline` with a local `--home` archive for a network-free bootstrap, and
use `--skip-pack-binaries` when the operator will manage those tools.

For Backlogit, `1.13.0` is the minimum supported version and `v1.13.0` is the
default release. GSD verifies the default asset against its compiled SHA-256
for the current platform; it does not select the latest release. To approve
a specific newer release, pass `--backlogit-release-tag <tag>` and
`--backlogit-sha256 <hex>` together with `--packs backlogit`. Supply a SHA-256
you trust for that release's OS/architecture asset. GSD checks the staged
digest and reported version before replacing `.bin/backlogit` (or
`.bin/backlogit.exe` on Windows).

Later installs can verify and retain the approved binary offline using its
workspace-local approval. GSD does not downgrade or accept unknown bytes on
the strength of their reported version. The published `v1.12.0` binary can
migrate to the default. If only a `.old` backup remains after an interrupted
replacement, GSD refuses provisioning rather than treating it as a fresh
install. For other unmanaged binaries, use
`--skip-pack-binaries` to leave Backlogit under operator control without
probing or adopting it. Approval for ordinary use does not certify a
binary for shipment close.

`--register workspace` is the default. It seeds only the eight universal
installer/tuner bootstrap files in `.github/`, creates `.env.local` once,
renders Go-owned `start.ps1` and `start.sh`, and merges `.mcp.json`
non-destructively. `gsd` reads the bundle directly without extracting an engine
tree. Full installation details live in the **[Installation](docs/installation.md)**
guide.

```powershell
# Windows: run a downloaded release binary in a clean workspace.
.\gsd-windows-amd64.exe install --workspace . --preset full

# Offline source (no release network requests):
.\gsd-windows-amd64.exe install --workspace . --offline `
  --home .\dist\gsd-assets-v1.6.0.zip --preset starter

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
`./.bin/gsd`. A legacy compatibility runtime may still exist under `.gsd/`, but
normal activation and self-discovery use `<workspace>/.bin/`.

After bootstrap, `start.ps1` or `start.sh` launches the configured AI client from
the workspace. Run `/install-harness` there to compose the full harness. The
native installer never downloads KBDB's Hugging Face embedding weights;
workspace KBDB `setup` and `sync` commands own that data.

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

### Closing a shipment on Backlogit

`gsd ship close` and `gsd shipment close-bundle` share one Backlogit close path.
`gsd ship close <shipment> --dry-run` previews, without mutation, whether the
installed engine can close the shipment with a verified cascade. To authorize
it, rerun with `--allow-cascade --operator-reason "<reason>"`; an eligible
cascade without that approval is refused, on both commands and without any
mutation, with the result code `CASCADE_APPROVAL_REQUIRED`. If
the classifier or engine check cannot prove the path safe, the command refuses
before changing shipment members. GSD never substitutes a filesystem edit or a
generic move to `shipped`, and neither command silently converts a safe-close
attempt into a cascade. For a larger shipment, `--timeout <seconds>` sets the
native command's execution budget (30–3600 seconds).

Both commands require a certified workspace-owned Backlogit `v1.13.0` build:
the published Windows and Linux amd64 build `2e0de25`, or the tested Windows
amd64 build `5d47e8d`. An untested platform, version, or commit is refused
before shipment archival. The shipment timeout governs the Backlogit shipment
command; linked dispositions have a separate bounded allowance of 30 seconds
plus 15 seconds per candidate, capped at 300 seconds, within the wrapper's
supervision window. Archival is verified, then linked deliberations are
dispositioned, and only then is the session finalized.

Before the irreversible call, GSD binds the shipment manifest, the stash links,
and every protected file under the backlog root (config, templates,
checkpoints, reconcile and history records) to digests, and after it accepts
only the manifest-linked effects. The only writes tolerated are the engine's
own runtime state: `backlogit.db` with its `-wal`/`-shm` sidecars,
`hooks_queue.jsonl`, the `.locks/` directory, `logs/<id>.jsonl` for the
shipment, its members, and the linked deliberations, and the bootstrap copy of
the published engine (`backlogit` on Linux, `backlogit.exe` on Windows) that
Backlogit installs beside its data. Verification cost is
bounded: a backlog of more than 2500 protected files or 64 MiB, or more than 18
linked dispositions, is refused at preflight, before any mutation, with
`BACKLOG_SIZE_UNSUPPORTED` naming the measured and allowed values; no timeout is
raised and no verification is skipped. The per-entry audit record (digests
before and after each linked deliberation, and its live referrers) is kept in
the close evidence file under `docs/closure/evidence/`, never in the backlog.

If native close verified shipment archival but stopped during linked
deliberation work, rerun `gsd ship close` with the same close commit, session,
and explicit cascade approval. The durable checkpoint resumes only unfinished
deliberations, never shipment archival. If a crash left a pair lock, first
preview recovery and confirm the old Backlogit child has exited before
releasing that lock. Evidence still in phase `invoking` cannot prove whether
archival ran, so a rerun is refused with `OPERATOR_RECOVERY_REQUIRED`. The close
outcome is not provable, and GSD will not replay the close or infer completion;
`gsd shipment cascade-close --recover` also refuses a record that carries
pending linked dispositions. Inspect the shipment and its linked deliberations
with the workspace-local `backlogit` CLI (`.bin/backlogit`), resolve it there,
and do not retry the close blindly.

To run the real-engine close tests (both commands, end to end) locally, point
`GSD_TEST_BACKLOGIT` at the published `v1.13.0` executable for your platform,
as an absolute path or a path relative to the checkout (for example
`$env:GSD_TEST_BACKLOGIT='.gsd/runtime/fixtures/backlogit.exe'`), then run
`go test ./internal/cli -run 'TestShipRealBacklogit' -count=1 -v`. The file's
SHA-256 must match the published build or the tests fail. Without the variable
they use the checkout's `.bin/backlogit` and skip only when it is absent; CI
sets `GSD_REQUIRE_PUBLISHED_BACKLOGIT=true`, so a missing fixture fails there.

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
