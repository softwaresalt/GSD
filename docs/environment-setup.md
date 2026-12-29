---
title: Environment Setup
description: Configure each AI coding environment to use the current workspace's local GSD harness and .bin tools
---

# Environment Setup

> **Navigation**: [README](../README.md) · [Getting Started](getting-started.md) · [Installation](installation.md) · [Environment Setup](environment-setup.md) · [Primitives](primitives.md) · [Capability Packs](capability-packs.md) · [Tuning Guide](tuning-guide.md) · [Backlog Integration](backlog-integration.md) · [Credits](credits.md)

## Overview

GSD is environment-agnostic, but its recommended execution boundary is the
current workspace. Keep GSD, backlogit, Engram, kbdb, Bun, and other enabled
executables in `<workspace>/.bin/`. Launch the AI client from the workspace root
and use workspace-relative agent, skill, prompt, MCP, and tool paths. See
[Getting Started](getting-started.md) for workspace-local installation and
harness composition.

The release bootstrap is also workspace-native: a single downloaded GSD
executable runs `gsd install --workspace <dir>`, activates GSD plus the
versioned bundle under `.bin/`, and provisions selected `backlogit`, `engram`,
and `kbdb` binaries there. `--register workspace` is the default; it seeds the
eight universal `.github/` bootstrap files, creates a create-only `.env.local`,
renders `start.ps1` / `start.sh`, and merges `.mcp.json`. `--offline` makes zero
release requests, and `--skip-pack-binaries` leaves sidecar lifecycle to the
operator.

## VS Code with GitHub Copilot

Prefer repository-owned `.github/agents/`, `.github/skills/`, and
`.github/prompts/` discovery in the workspace. Do not make the workspace depend
on a user-profile copy of the GSD repository or a `gsd_home` path.

If the client requires explicit discovery paths, scope them to this workspace
using settings that the current client version supports. For example, a
workspace configuration can expose the installed artifact roots; use an
absolute workspace path only where that client cannot express a workspace
variable.

```jsonc
// Example shape only; use your client's supported workspace setting.
{
  "chat.agentFilesLocations":  { "${workspaceFolder}/.github/agents":  true },
  "chat.agentSkillsLocations": { "${workspaceFolder}/.github/skills":  true },
  "chat.promptFilesLocations": { "${workspaceFolder}/.github/prompts": true }
}
```

The existing `gsd setup-vscode` command is retained as legacy compatibility. It
writes user settings and may refer to a global/package location, so it is not a
hyper-local setup and is not the recommended path.

## GitHub Copilot CLI

Launch Copilot CLI from the workspace root with the workspace-local startup
script so tool paths, `.mcp.json`, backlog state, and agent memory all resolve
inside the same sandbox. The installed `.github/agents/`, `.github/skills/`,
and `.github/prompts/` artifacts are the workspace source of truth.

The current `gsd setup-copilot-cli` command and the Copilot plugin path are
legacy global-distribution mechanisms. They copy or install agent definitions
outside the workspace and should be treated as compatibility options, not the
normal GSD architecture.

## GitHub Copilot CLI — VS Code Background Sessions

VS Code integrates with the Copilot CLI as **background agent sessions** that run autonomously while you continue other work. VS Code installs and configures the Copilot CLI agent runtime automatically.

Use a workspace that has the agents and skills installed under `.github/`.
Global plugin copies are not required for a sandbox-local workspace and can
shadow newer workspace-owned content. If a legacy global copy must remain
available for another workflow, explicitly treat it as client-level
compatibility state rather than GSD workspace ownership.

To run the Auto-MergeInstall agent as a background session:

1. Open the Chat view (`Ctrl+Alt+I`)
2. Select **Copilot CLI** from the **Session Target** dropdown (or run **Chat: New Copilot CLI** from the Command Palette)
3. Optionally select **Auto-MergeInstall** from the **Agents** dropdown in the session (requires `github.copilot.chat.cli.customAgents.enabled` — experimental)
4. Type your install request in the session:

```text
Install a standard harness into this workspace
```

## GitHub Copilot CLI — Terminal

VS Code registers a **GitHub Copilot CLI** terminal profile. To open a session:

- Select the **+** dropdown in the Terminal panel and choose **GitHub Copilot CLI**, or
- Run **Terminal: Create New Terminal (With Profile)** from the Command Palette and select **GitHub Copilot CLI**, or
- Type `copilot` in any VS Code integrated terminal

VS Code handles authentication automatically. Once the session is open, type `/install-harness` to run the install prompt, or describe the task naturally.

For standalone Copilot CLI sessions outside VS Code, use the generated
`start.ps1` (or `start.sh`) at the workspace root. It sets workspace-local
state, prepends `.bin/`, synchronizes the selected sidecars, and launches the
configured client before the operator runs `/install-harness`. It does not
copy or refresh global agent files.

> **First install (before `start.ps1` exists):** The startup scripts are generated *by* the installer, so they do not exist yet. Use the VS Code terminal approach above — VS Code handles auth. The `start.ps1` / `start.sh` scripts are for subsequent sessions outside VS Code.

## Claude Code

Claude Code should read agents and skills from the current workspace. The
existing setup command:

```bash
./.bin/gsd setup-claude
```

is a legacy compatibility command that copies into `~/.claude/`. It is not a
sandbox-local setup and is not recommended. Prefer Claude's workspace-scoped
discovery mechanism when available.

## Codex

Codex should read the installed workspace skills. The existing setup command:

```bash
./.bin/gsd setup-codex
```

is a legacy compatibility command that writes into `~/.codex/`. It is not a
sandbox-local setup and can share stale skills across repositories.

## Cursor

Add gsd as an agent source in Cursor settings.

## Startup Scripts

Native `gsd install` renders `start.ps1` (PowerShell) and `start.sh` (bash) at
the workspace root; Auto-MergeInstall then composes the rest of the harness.
These scripts set workspace-local directories for AI agent state before
launching your AI CLI tool:

```powershell
# start.ps1 — generated by gsd
$env:COPILOT_HOME = ".\.copilot"   # workspace-local Copilot database and memories
$env:GITHUB_TOKEN = (gh auth token)
& "copilot"                        # or the full path configured in .gsd/config.yaml
```

```bash
# start.sh — generated by gsd
export COPILOT_HOME="./.copilot"
export GITHUB_TOKEN="$(gh auth token)"
"copilot"
```

By redirecting `COPILOT_HOME` (and optionally `ENGRAM_DATA_DIR` for agent-engram) to a workspace-local directory, the agent's memories, checkpoints, and database are stored inside the project and become visible to git. This keeps agent state isolated per project rather than shared across all workspaces.

Both `start.ps1` and `start.sh` also redirect agent temporary state to
`<workspace>/.gsd/runtime/tmp`. If `AGENT_TEMP_DIR` is unset or its value is
invalid or outside the workspace, the scripts use that default. They accept a
valid workspace-contained relative or absolute override from the inherited
environment or `.env.local`, then export the resolved value as
`AGENT_TEMP_DIR`, `TEMP`, `TMP`, and `TMPDIR`.
When using the default temp root, startup prunes only known stale temporary
directories (`go-build*`, `gsd-ci-check-*`, and `tmp-*`) older than seven days.
Persistent Go and golangci-lint caches, explicit contained overrides, and
unrelated directories are not pruned. Pre-PR snapshot creation likewise
prunes abandoned `gsd-ci-check-*` snapshots older than seven days; cleanup
errors are warnings rather than startup or CI blockers.

Before using the resolved directory, each script validates every component from
the workspace root to the temp directory. It refuses symlink or reparse-point
ancestors and creates missing relative segments one at a time. Windows uses
pinned directory handles while it walks and creates the segments; POSIX shells
anchor each step to the current directory with `cd -P` and `mkdir` instead of
recursively traversing a pathname. The complete path is checked again after
creation.

On macOS, the startup scripts recognize only the operating system's top-level
`/tmp`, `/var`, and `/etc` aliases when they point exactly to
`/private/tmp`, `/private/var`, and `/private/etc`, respectively. After
rewriting those aliases to their `/private/...` form, they apply the same strict
component-by-component validation. No symlink or reparse-point exception is
made for an ancestor below those approved system aliases.

The scripts preserve existing `GIT_CEILING_DIRECTORIES` entries and append the
resolved temp directory (plus path-form equivalents needed by Windows Git when
applicable). This stops Git discovery at the temp directory itself, so temporary
test checkouts under `.gsd/runtime/tmp` do not inherit the enclosing workspace
repository. The pre-push hooks apply the same temp containment rules. See
[In-repo TEMP containment for test runs and git hooks](compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md).

The startup scripts are runtime launchers only. They must never refresh agents
from a global source. Update workspace-owned artifacts through the
workspace-local tuner and review the resulting repository diff.

Sections for Claude Code and OpenAI Codex are included in each script as commented-out blocks; activate the one you need.

## MCP Runtime Prerequisites

JavaScript-based MCP tools require workspace-local Bun and `bunx` in `.bin/`.
Native servers such as backlogit, Engram, and kbdb remain separate workspace
executables in the same directory. Configure the workspace root `.mcp.json`
with explicit `./.bin/...` commands rather than requiring `PATH` or a
user-home binary.

The committed `.mcp.json` also retains the existing PowerShell wrappers for
Tavily and GitHub until 077-F resolves wrapper removal and replacement targets.
Those two legacy wrapper entries still require `pwsh` to be discoverable by the
client process. The GitHub entry also
requires an authenticated GitHub CLI (`gh auth status` succeeds) because it reads
`gh auth token` at launch instead of committing a literal token. The Tavily entry
still requires `TAVILY_API_KEY` in the environment before the server starts.

**Correction (2026-08-13, 120-F runtime-defect remediation):** the native
workspace-root entries (`backlogit`, `engram`, `kbdb`) do **not**
use `${workspaceFolder}`-style templating in their `.mcp.json` `env` blocks.
An earlier revision of this document (and of `.mcp.json` itself) incorrectly
assumed the standalone `copilot` CLI would substitute `${workspaceFolder}`
against the workspace-local `.env.local` key of the same name, the way a
VS Code-hosted MCP client resolves that editor variable. It does not:
`copilot` passes MCP server `env` values through completely literally, so a
committed `${workspaceFolder}` placeholder crashed Engram and graphtor-docs
(now `kbdb`; the pack was renamed in `045-DL`)
at launch every time (each exits immediately on the unresolved literal
path) while Copilot and backlogit — whose own `BACKLOGIT_WORKSPACE` value
happens to go unread — kept running, exactly matching the "Copilot is up
but Engram/kbdb never appear" symptom.

The fix removes those `env` overrides from `.mcp.json` entirely. Each
native tool already falls back correctly to its own CWD-relative default
(`backlogit`'s `--cwd`, Engram's workspace binding, kbdb's
`.kbdb/config/sources.yaml` / `.kbdb/graph.db` defaults) when the
variable is unset, **provided** the parent `copilot` process's own working
directory is the workspace root. `start.ps1`/`start.sh` now anchor that cwd
explicitly before launching Copilot (running the script from, or `cd`'d into,
the intended workspace root), so no operator action is required beyond
invoking the startup script from the intended workspace. The workspace-local
`.env.local` key `workspaceFolder` remains useful for other, explicitly-consuming
tooling, but it is **not** a `${...}` substitution source for `.mcp.json` and
must never be reintroduced as one.

Install Bun using the upstream installer for your platform:

```powershell
# Windows PowerShell
powershell -c "irm bun.sh/install.ps1 | iex"
```

```bash
# macOS / Linux
curl -fsSL https://bun.sh/install | bash
```

Where Bun is already available outside the workspace, this is legacy package
compatibility only. Copy the resulting `bun` / `bunx` launchers and their
required runtime into `.bin/` before registering workspace-local MCP commands.
Verify the workspace entrypoints with:

```bash
./.bin/bun --version
./.bin/bunx --version
```

Runtime facts verified for this workspace:

| Surface | Launcher | Runtime note |
|---|---|---|
| `.mcp.json` `context7` | `bunx --bun @upstash/context7-mcp` | Verified with `bunx --bun`; Bun-only launcher. |
| `.mcp.json` `tavily` | `bunx tavily-mcp@latest` inside the existing PowerShell guard | `bunx --bun` could not be verified because package-manifest download was refused during the bounded probe; keep Node available conservatively. |
| `.mcp.json` `github` | `bunx --bun @modelcontextprotocol/server-github` inside the existing PowerShell token wrapper | Verified with `bunx --bun`; Bun-only launcher. The deprecated package target and PowerShell wrapper remain intentionally unchanged for 077-F. |
| backlog-md registry | `bunx backlog.md mcp start` | The launcher was corrected from the unresolvable `backlog-md` name. `bunx --bun` could not be verified because package-manifest download was refused during the bounded probe; keep Node available conservatively. |

Bare `bunx` can still honor a package's `#!/usr/bin/env node` shebang and
delegate to Node. `bunx --bun` forces the Bun runtime; only claim Node is not
required for a launcher after that specific package initializes successfully
under `bunx --bun`.

### Local environment file (`.env.local`)

The installer also generates a gitignored `.env.local` at the workspace root. The
startup scripts load it before launching your AI CLI tool and export each
`KEY=VALUE` line as a process environment variable — but only when that variable
is not already set in the environment (a single pair of matching surrounding
quotes is stripped from the value):

```ini
# .env.local — gitignored per-developer overrides and secrets

# absolute workspace root, seeded at install
workspaceFolder=C:\Source\GitHub\my-app

# optional workspace-contained temp override
# AGENT_TEMP_DIR=.gsd/runtime/tmp

# optional per-developer secrets
# GITHUB_TOKEN=...
```

The loaders skip full-line comments (lines beginning with `#`) and blank lines,
but they do **not** strip inline trailing comments — a `KEY=value  # note` line
would export the literal `value  # note`. Keep annotations on their own comment
lines as shown above.

`.env.local` is generated **only if it does not already exist**, so re-running
install or tune never overwrites developer secrets. It matches the `.env.*`
gitignore pattern (excluding `.env.example`), so it is never committed. Use it
for machine-specific values such as `workspaceFolder` and for local secrets
(API keys, tokens) that should stay off the shared configuration surface.

Because `.env.local` is never regenerated, an existing install will not gain new
keys automatically.

When `kbdb` is selected, `.env.local` points
`KBDB_EMBED_MODEL_DIR` at `<workspace>/.kbdb/models/all-MiniLM-L6-v2`. GSD
does not fetch Hugging Face weights; KBDB setup/sync owns that download and
refresh lifecycle.

The merged `.mcp.json` keeps unrelated user servers, configures the workspace
`.bin/gsd` MCP entry, adds managed Engram/KBDB entries only when selected, and
never adds a backlogit MCP server. Default workspace-mode registration writes
discovery state inside the repository rather than in a user-global settings
directory.

`AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` can be set in `.env.local` before
startup. The loader honors those values only when the same variable is not
already present in the inherited environment. A valid `AGENT_TEMP_DIR` may be
relative to the workspace root or an absolute path inside it; `start.ps1` and
`start.sh` otherwise fall back to `<workspace>/.gsd/runtime/tmp`. A symlink or
reparse point at `.gsd`, any temp ancestor, or the resolved destination is
rejected rather than followed.

After `AGENT_TEMP_DIR` is validated and created, `TEMP`, `TMP`, and `TMPDIR` are
all set to the same path. Existing `.env.local` values for
`GIT_CEILING_DIRECTORIES` are retained, then the resolved temp path is appended.
On macOS, an absolute override under the approved `/tmp`, `/var`, or `/etc`
system aliases is rewritten to the corresponding `/private/{tmp,var,etc}`
physical path and subsequently validated one component at a time.

To configure the Copilot CLI path or extra arguments (e.g. `--remote`), set them in
`.gsd/config.yaml` before running install or tune:

```yaml
ai_tools:
  copilot_cli:
    exe_path: "C:\\Tools\\ghcpcli\\copilot.exe"   # Windows example
    # exe_path: "/usr/local/bin/copilot"           # macOS/Linux example
    args: []                                       # e.g. ["--remote"] to always launch with --remote

# Sidecar syncs start.ps1/start.sh perform before launching the tool, derived at
# merge-install time from the capability packs enabled for this workspace.
sidecars: ["backlogit", "engram", "kbdb"] # this repository currently enables backlogit only
```

`start.ps1`/`start.sh` load `.env.local`, run the sidecar syncs listed in
`sidecars`, resolve the configured tool, and launch it directly, all natively
in the script itself — no delegated helper process, PTY relay, or remote
control surface.

## Local Linux Verification (WSL)

`gsd workflow pre-pr --linux-ci` runs race-enabled Go tests in a real Linux
environment. On Linux hosts it runs natively. On Windows, select a WSL 2
distribution explicitly:

```yaml
schema_version: "1.6.0"
workflow:
  pre_pr:
    wsl_distro: "Ubuntu-26.04"
```

With `wsl_distro` set, verification uses that distribution or fails with a
diagnostic. It never falls back to Docker. Without it, GSD still prefers the
default WSL distribution when `go` is on its non-interactive `PATH`, and uses
Docker otherwise.

The distribution needs:

- Go, found on `PATH`, in `/usr/local/go/bin` or in `$HOME/sdk/go/bin`. Shell
  profile settings do not apply to `wsl --exec`.
- A C compiler and libc headers for `-race`, for example
  `sudo apt-get install -y gcc libc6-dev`.
- Git, and the workspace drive automounted at `/mnt/<drive>`.

Check readiness without changing anything:

```powershell
wsl -d Ubuntu-26.04 --exec sh -c 'command -v gcc git; ls "$HOME/sdk/go/bin/go" /usr/local/go/bin/go'
```

What the runner touches:

| Location | Contents | Retention |
|---|---|---|
| Guest `/tmp/gsd-ci-<workspace>-<slot>` | Checkout of the candidate commit, test temp files | Removed after each run, after its processes are killed |
| Workspace `.gsd/runtime/preprci-wsl-cache` | Go build and module caches | Reused between runs |

Each run claims the first free slot, `0` to `15`, with a `<slot>.owner` link
beside it that names the run, so concurrent runs never share a directory. Slot
paths stay the same between runs, which lets Go reuse its build cache. A crashed
run can leave its slot occupied until WSL restarts.

The guest checkout is native because mounted Windows drives do not keep Linux
file modes and can fail `git init`. Only the committed candidate is carried in.

When verifying GSD itself, place the checksum-verified Linux `backlogit` and
`backlogit-legacy` assets listed in `.github/workflows/ci.yml` under
`.gsd/runtime/tmp/published-backlogit/`. Tests that require PowerShell skip when
`pwsh` is not installed in the distribution.

To run the opt-in checks against a real distribution:

```powershell
$env:GSD_TEST_WSL_DISTRO = 'Ubuntu-26.04'
go test ./internal/preprci -run '^TestWSLIntegration' -v -count=1
```

To roll back without Docker, revert the change that introduced explicit
selection and rely on hosted CI as the Linux gate, running local pre-PR without
`--linux-ci` (and without `require_linux_runtime`). That drops local Linux
coverage, so it is an operator decision. After the revert, automatic selection
needs Docker whenever the distribution has no `go` on its non-interactive
`PATH`, whether or not `wsl_distro` is still set.

## Next Steps

- **[Getting Started](getting-started.md)** — Install gsd and compose a harness
- **[Tuning Guide](tuning-guide.md)** — Maintain and adapt your harness over time
