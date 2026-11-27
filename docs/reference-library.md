---
title: Reference Library
description: "Guide to the community agent and skill reference repositories indexed from references/ — how to browse, refresh, and use them for template curation"
doc_type: guide
source: docs/reference-library.md
---

# Reference Library

The `references/` directory contains a lightweight index of external
repositories that serve as source material for curating community templates in
`templates/community/`.

These repositories are **never deployed to target workspaces** and are
**not included in the distributable GSD asset bundle**. A legacy PyPI package
is a separate compatibility distribution path; it is not the recommended
way to provision a workspace sandbox and does not make the reference trees a
runtime dependency.

The submodules are registered in `.gitmodules` and can be initialised
individually by maintainers when deeper exploration of a reference repository
is needed:

```sh
git submodule update --init references/<name>
```

For example, to initialise the `awesome-copilot` reference locally:

```sh
git submodule update --init references/awesome-copilot
```

Leave submodules uninitialised in day-to-day gsd development; init
only the specific reference you are actively reading.

## VS Code Source Control Visibility

VS Code detects at most 10 submodules by default. This repository's
`.vscode/settings.json` enables submodule detection and raises
`git.detectSubmodulesLimit` to 50 so all currently registered references can
appear in Source Control when initialised.

If an initialised reference is missing from the Git view, run
**Developer: Reload Window** from the Command Palette to trigger detection
again. Uninitialised references still require `git submodule update --init`
before they can be used as local repositories.

## Repositories

### `references/awesome-copilot`

**Source**: [github/awesome-copilot](https://github.com/github/awesome-copilot)

The richest reference in the library. Contains production-proven harness
artifacts across all major categories:

| Directory | Contents |
|---|---|
| `agents/` | Agent definition files (`.agent.md`) |
| `skills/` | Skill workflow files (`SKILL.md`) |
| `instructions/` | Instruction files (`.instructions.md`) |
| `hooks/` | Git hook scripts |
| `workflows/` | GitHub Actions workflows |
| `cookbook/` | Annotated examples and patterns |
| `plugins/` | Editor integration plugins |

**Best for**: Discovering established agent and skill patterns maintained by
the GitHub Copilot team.

---

### `references/awesome-agent-skills`

**Source**: [VoltAgent/awesome-agent-skills](https://github.com/VoltAgent/awesome-agent-skills)

A curated index of agent skill patterns.

**Best for**: Discovering skill patterns for specific problem domains.

---

### `references/awesome-claude-skills`

**Source**: [ComposioHQ/awesome-claude-skills](https://github.com/ComposioHQ/awesome-claude-skills)

Claude-focused skill implementations with composable, action-oriented
patterns. Contains working skill directories organized by domain.

**Best for**: Claude-specific skill patterns and composition approaches.

---

### `references/ai-skills`

**Source**: [iliaal/ai-skills](https://github.com/iliaal/ai-skills)

General-purpose AI skill patterns in a `skills/` directory layout.

**Best for**: Model-agnostic skill implementations suitable for broad
adaptation.

---

### `references/awesome-agents`

**Source**: [kyrolabs/awesome-agents](https://github.com/kyrolabs/awesome-agents)

A curated index of agent frameworks, tools, and patterns from across the
ecosystem.

**Best for**: Discovery and research — identifying frameworks and patterns
worth evaluating for template curation.

---

### `references/agent-skills`

**Source**: [CommandCodeAI/agent-skills](https://github.com/CommandCodeAI/agent-skills)

Composable agent skill implementations organized under a `skills/` directory.

**Best for**: Concrete, composable skill implementations ready for adaptation.

---

### `references/mattpocock-eng-skills`

**Source**: [mattpocock/skills](https://github.com/mattpocock/skills)

General-purpose skill implementations and patterns collected in a dedicated
`skills/` repository.

**Best for**: Additional composable skill examples and lightweight workflow
patterns suitable for adaptation.

---

### `references/atv-starterkit`

**Source**: [All-The-Vibes/ATV-StarterKit](https://github.com/All-The-Vibes/ATV-StarterKit)

Starter-kit assets spanning plugins, command surfaces, documentation, and
supporting packages for agent-oriented workflows.

**Best for**: Broader end-to-end reference patterns that combine skills with
supporting tooling and repository structure.

---

### `references/atv-phoenix`

**Source**: [All-The-Vibes/ATV-Phoenix](https://github.com/All-The-Vibes/ATV-Phoenix)

An intent-to-outcome verification and recovery harness for GitHub Copilot and
Microsoft Scout. Phoenix formalizes runnable acceptance checks, drives
bounded self-healing loops, and treats red-to-green trace evidence as the
source of truth rather than self-reported completion.

**Best for**: Evaluation of failure-first acceptance gates, self-healing
workflow patterns, long-horizon goal execution, and measured learning loops
that remain human-gated.

---

### `references/hve-core`

**Source**: [microsoft/hve-core](https://github.com/microsoft/hve-core)

Hypervelocity Engineering (HVE) Core, a prompt and agent library for GitHub
Copilot combining specialized agents, reusable prompts, coding instructions,
and validated skills into one convention-driven AI workflow system.

**Best for**: Convention-driven Copilot agent/prompt/instruction/skill
patterns and structured AI workflow building blocks. Treat as a source of
patterns and learning — the upstream project describes itself as highly
opinionated and rapidly evolving, not a stable platform or production
dependency.

---

### `references/tokenmasterx`

**Source**: [All-The-Vibes/TokenMasterX](https://github.com/All-The-Vibes/TokenMasterX)

A token-economics harness layer for Claude Code and GitHub Copilot CLI that
routes structural code-understanding questions to a prebuilt code graph
instead of re-deriving them via repeated transcript grepping, plus a
"Brainspace" compression layer for raw tool output already in context.

**Best for**: Patterns for bounding per-turn re-derivation cost in
code-understanding agent harnesses (graph-routed queries, context
compression) as a source of ideas for reducing gsd's own
context/token footprint.

---

### `references/STE-Pro-Max`

**Source**: [shyamsridhar123/STE-Pro-Max](https://github.com/shyamsridhar123/STE-Pro-Max)

An agent plugin for GitHub Copilot, Claude Code, and Codex that turns dense
documents and systems into short briefs, visual explanations, and interactive
mini-labs, using Simplified Technical English (STE) style writing guidance.

**Best for**: Patterns for clear, concise agent-authored prose and
explanation skills, and for packaging one skill set across multiple agent
environments.

---

### `references/toon`

**Source**: [toon-format/toon](https://github.com/toon-format/toon)

Token-Oriented Object Notation (TOON), a compact, human-readable serialization
of the JSON data model designed for LLM prompts, with a TypeScript SDK, CLI,
and benchmarks.

**Best for**: Shrinking structured JSON data placed into LLM context (tabular
backlog queues, stash listings, DAG readiness matrices, `test-graph` selections,
and telemetry roll-ups) via GSD's planned native Go `internal/toon` (`--format toon`)
projection layer while keeping canonical JSON/YAML on disk.

---

### `references/skillopt`

**Source**: [microsoft/SkillOpt](https://github.com/microsoft/SkillOpt)

Executive strategy and offline self-evolution framework (`SkillOpt` / `SkillOpt-Sleep`)
that treats agent `SKILL.md` documents as trainable parameters behind a held-out
validation gate, adding zero inference-time model calls at deployment.

**Best for**: Offline, validation-gated optimization of GSD skill templates inside
the `observe -> learn -> evolve` loop, ensuring candidate skill edits only land
when held-out benchmark scores improve and a human reviews the resulting PR.

---

### `references/waza`

**Source**: [microsoft/waza](https://github.com/microsoft/waza)

A Go CLI for evaluating agent workflows, skills, and custom agents across
repeatable scenarios, graders, execution-attempt lineage, shard duration
histograms, and authoritative single-count session usage accounting.

**Best for**: Offline harness/skill evaluation scenarios, package test-duration
histograms (`P50`/`P90`/`P99`) feeding `gsd test-graph`, attempt-lineage recovery
patterns, and strict per-session AIC/token attribution.

---

### `references/conductor`

**Source**: [microsoft/conductor](https://github.com/microsoft/conductor)

A deterministic YAML workflow engine for multi-agent pipelines across GitHub
Copilot and Claude, featuring zero-LLM `script`, `set`, and direct `mcp` steps,
strict `run`/`resume` parity, provider capability contracts, and Fleet TUI
session management.

**Best for**: Two-layer Go integration — housing the outer `copilot-sdk/go`
workflow orchestrator and Fleet TUI in **`intercom`** (`github.com/softwaresalt/intercom-go`)
while building coarse-grained deterministic CLI composite steps (`gsd workflow`,
`gsd shipment close-bundle`) and `acquire`/`resume` session leases in **`GSD`**.

---

### `references/akv`

**Source**: [thu-nics/AKV](https://github.com/thu-nics/AKV)

Cache Engineering for Agents (`CachePolicy` with `TurnTrigger`, `TurnSelection`,
and `TurnReposition`), combining agent-side policies for dropping superseded
prior-turn tool outputs with KV-cache position compaction.

**Best for**: Task-boundary context eviction in long-running Ship sessions
(retaining full tool output only for the active task while compacting completed
tasks into `.toon` receipts, plus optional `CachePolicy` metadata for self-hosted
SGLang/BYOK endpoints).

---

### `references/verus-proof`

**Source**: [microsoft/verus-proof-synthesis](https://github.com/microsoft/verus-proof-synthesis)

The `microsoft/verus-proof-synthesis` repository is a registered submodule and
is included in the 18/18 `.gitmodules` catalog. GSD adopts only its localized
three-step error-span repair discipline (`Extract Failing Span -> Targeted
Hypothesis -> Minimal Span Repair`) in `build-feature`; the Rust, Verus, and Z3
toolchains are not adopted.

---

## External Design Provenance (Non-Submodule References)

The upstream projects below inform GSD design and companion workspaces without
being registered in `.gitmodules`:

* **[microsoft/amplifier-smart-tool-reality-check](https://github.com/microsoft/amplifier-smart-tool-reality-check)** —
  design inspiration for **`testdrive`** (`github.com/softwaresalt/testdrive`),
  maintained in its own dedicated Go workspace and distributed as an optional
  `.bin/testdrive(.exe)` Primitive 10 (`runtime-verification`) capability pack.
* **[MrLesk/Backlog.md](https://github.com/MrLesk/Backlog.md)** — upstream
  comparison reference for GSD's `backlog-md` adapter registry
  (`templates/backlog/registries/backlog-md.registry.yaml`).

  | Catalog surface | Observed design |
  |---|---|
  | Human entry point | Markdown backlog files |
  | Agent entry point | Stable command-oriented task operations |
  | Lifecycle | Queue and archived-state separation |
  | Integration posture | Adapter-compatible, no submodule checkout |

  Provenance: this project was cataloged through the `references/backlog-md`
  name in intake `E547CB70`; it is intentionally **not** registered in
  `.gitmodules`, and no `references/*` checkout is required by this documentation.

---

## Keeping references current

On Windows, run `references\pull-submodules.bat` to pull each registered submodule
with `git pull --ff-only origin <branch>`. The script reads each `branch` from
`.gitmodules`, prints the target, and stops on the first failure or missing
branch/initialised checkout. It works from any current directory and does not
switch branches: detached HEADs stay detached. Divergent history is never
merged or reset. Requires Git on `PATH`.

The submodule registrations in `.gitmodules` are the index of record for these
external repositories. This document (`docs/reference-library.md`) is the
human-readable catalog.

To update the library:

1. Edit `.gitmodules` to add, remove, or rename upstream submodule entries.
2. Run `git submodule sync` after editing `.gitmodules`.
3. Update this document's **Repositories** section to reflect catalog changes.
4. When curating a template, record the exact upstream repository, path, and
   commit or release you used in the curated template metadata.

## How to use references for template curation

1. **Open** the relevant reference submodule path (e.g., `references/awesome-copilot/`) for
   patterns that solve a real harness need. First initialise the submodule:
   `git submodule update --init references/<name>`

2. **Read the source file** to understand the pattern's assumptions, inputs,
   and outputs.

3. **Check the license** — verify the license of the specific reference repo
   and pinned commit you are drawing from. Licenses can vary and change over
   time. Record the license in the curated template's YAML frontmatter
   alongside the source attribution.

4. **Adapt** — replace hard-coded values with `{{VARIABLE}}` placeholders.
   Technology-specific content must be extracted into variables or removed.

5. **Place** the adapted template in `templates/community/` following the
   naming convention documented in `templates/community/README.md`.

6. **Register** any new template variables in the variable resolution table
   in `.github/skills/install-harness/SKILL.md`.

7. **Validate** by resolving all variables manually against at least three
   technology profiles (Rust, Go, Python/TypeScript) and confirming the
   output is valid Markdown with no unresolved `{{...}}`.

8. **Register in the community template registry** — add an entry to
   `templates/community/registry.yaml` with the template's metadata so
   install and tune workflows can discover it. See the
   [Community Template Registry](#community-template-registry) section below.

## Community Template Registry

The registry at `templates/community/registry.yaml` catalogs every curated
community template with structured metadata. It enables the installer and
tuner to select relevant templates by matching entries against the workspace
profile — without scanning raw template file content.

**Schema**: `schemas/community-template-registry.schema.json`

### What the registry provides

Each entry contains:

| Field | Purpose |
|---|---|
| `template_id` | Unique kebab-case slug (e.g., `code-review-checklist`) |
| `artifact_type` | `agent`, `skill`, `instruction`, or `prompt` |
| `title` / `description` | Human-readable summary detailed enough for the installer to assess relevance |
| `source_repo` / `source_path` | Attribution to the upstream reference repository and original file |
| `license` | License of the source repository |
| `template_path` | Path to the `.tmpl` file inside the workspace-local GSD bundle/source selected as `gsd_home` |
| `applicable_profiles` | Technology profile tags this template applies to (e.g., `any`, `python`, `web-app`) |
| `prerequisite_packs` | Capability packs required for the template to be useful |
| `tags` | Freeform tags for categorization and search |
| `variables_introduced` | New `{{VARIABLE}}` names beyond the standard set |
| `primitives_deepened` | Which of the 10 primitives this template relates to |

### How the installer uses it

During Step 1.3a of the install-harness skill, the installer:

1. Reads the registry from the workspace-local bundle/source selected as `gsd_home`
2. Filters entries by `applicable_profiles` and `prerequisite_packs`
3. Ranks matches by profile overlap and primitive relevance
4. Presents the ranked list to the operator for opt-in selection
5. Records installed community templates in the harness manifest

Community templates are **never auto-installed** — the operator always
chooses which to include.

### How the tuner uses it

During Step 1.6 of the tune-harness skill, the tuner checks for community
template drift: templates removed from the registry, new matches for the
workspace profile, prerequisite packs no longer satisfied, and checksum
changes from upstream updates.

## What NOT to do

* Do not copy files from `references/` directly into `templates/` without
  adapting them — unparameterized templates will install technology-specific
  content into every target workspace.
* Do not vendor large upstream repositories into `references/` via copied
  trees — only register them as submodules so they remain excluded from the
  PyPI wheel and end-users never encounter large checkout trees.
  The `references/` submodules are intentionally in-repo developer references;
  they are excluded from PyPI distribution targets and end-users install from
  PyPI without ever traversing the submodule trees.
* Do not treat `references/` as a mirror — it is an index of upstream sources,
  not a vendored content store.
* Do not add `references/` content to `pyproject.toml` distribution targets —
  these files must never be packaged into the gsd wheel or distribution.
