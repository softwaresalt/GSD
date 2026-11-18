---
description: "Shared development guidelines for the gsd project"
---

# gsd Development Guidelines

Last updated: 2026-03-31

gsd is a workspace-local, sandboxed agent harness framework. Each repository
owns its GSD executable and asset bundle plus external tools under `.bin/`, its
generated agents/skills/instructions under `.github/`, and its configuration and
mutable state under `.gsd/` and the configured docs/backlog roots. A shared
release/source package is only a distribution source; normal execution must not
depend on or write to a user-home installation.

gsd is environment-agnostic: it works with VS Code + GitHub Copilot, GitHub Copilot CLI, Codex, Cursor, Claude Code, or any environment that supports agent/skill conventions.

## Project Structure

```text
workspace/
  .bin/
    gsd(.exe)                    # Workspace-owned runtime
    gsd-assets.zip               # Workspace-owned asset bundle
    {engram,backlogit,kbdb,...}   # Workspace-owned supporting tools
  .github/
    agents/                              # Agents that power gsd itself
      auto-mergeinstall.agent.md         # Workspace discovery + harness composition
      auto-tune.agent.md                 # Iterative harness maintenance
    skills/
      install-harness/SKILL.md           # Multi-phase installation workflow
      tune-harness/SKILL.md              # Maintenance and tuning workflow
      workspace-discovery/SKILL.md       # Workspace tech stack discovery
    instructions/
      harness-architecture.instructions.md
    prompts/
      install-harness.prompt.md
      tune-harness.prompt.md
  templates/                             # Parameterized templates (read during install/tune)
    foundation/                          # Constitution, AGENTS.md, copilot-instructions
    agents/                              # Agent definition templates
    skills/                              # Skill workflow templates
    instructions/                        # Instruction file templates
    policies/                            # Policy registry templates
    prompts/                             # Prompt templates
    backlog/                             # Backlog structure templates
  schemas/                               # JSON schemas for profiles and manifests
  docs/                                  # Documentation
```

## Key Architectural Concept: Local Tools, Workspace-Owned Output and State

The workspace-local GSD bundle (`.bin/`, or a local `.gsd/` compatibility
mirror created by older/current compatibility commands) contains:
* **Templates** — `.tmpl` files with `{{VARIABLE}}` placeholders, read-only during install/tune
* **Schemas** — JSON schemas for validation of profiles, manifests, and registries
* **Agents & Skills** — The installer, tuner, and discovery workflows that execute the install/tune pipeline
* **Documentation** — Guides for installation, tuning, and customization

The workspace receives and owns:
* **Generated artifacts** — AGENTS.md, agent definitions, skills, instructions, policies, prompts
* **Backlog structure** — `.backlog/` directory with task/plan/review directories
* **Harness metadata** — `.gsd/` with workspace profile, manifest, and backlog registry
* **Workspace-local tools (preferred)** — `.bin/gsd(.exe)`, the side-by-side asset bundle, and enabled supporting executables
* **Runtime compatibility state (not the preferred install location)** — current code may mirror a GSD runtime and `.gsd/runtime-manifest.json` under `.gsd/`

The existing `gsd_home` resolver still has `GSD_HOME`, source/executable,
`.gsd`, and user-home compatibility fallbacks. Use an explicit
workspace-local `--home ./.bin` where the command supports it. Never rely on or
write to the user-home fallback during a sandbox-local install, tune, or
verification run.

## Core Concepts

### Templates

Templates are Markdown files with `{{VARIABLE}}` placeholders. The installer agent resolves these placeholders using the workspace profile during installation. Templates use the `.tmpl` extension to distinguish them from ready-to-use files.

Template variables follow these conventions:

* `{{UPPER_SNAKE_CASE}}` for all variables
* Variables are resolved from the workspace profile or derived during installation
* No nested variable references (variables cannot reference other variables)
* Unresolved variables in output files indicate an installation error

### Workspace Profile

The workspace profile is a YAML file produced by the workspace-discovery skill. It captures everything the installer needs to customize templates. The schema is defined in `schemas/workspace-profile.schema.json`.

### Harness Manifest

The harness manifest tracks what was installed, which templates were used, and the checksums of installed artifacts. The tuner uses this to detect drift. Schema: `schemas/harness-manifest.schema.json`.

### Backlog Tool Registry

The backlog tool registry is the abstraction layer between harness agents and the specific backlog management tool installed in a workspace. It maps abstract operations (create task, list tasks, move task) to tool-specific MCP tool names, CLI commands, field names, and status values. Pre-built registries for backlogit and backlog-md live in `templates/backlog/registries/`. Schema: `schemas/backlog-tool-registry.schema.json`.

### The 10 Primitives

1. State, Context & Knowledge Retrieval
2. Task Granularity & Horizon Scoping
3. Model Routing & Escalation
4. Orchestration, Delegation & Lifecycle Handoffs
5. Tool Execution, Safety Modes & Guardrails
6. Injection Points & Dynamic Reminders
7. Observability & Evaluation
8. Workflow Policy
9. Repository Knowledge & Agent Legibility
10. Operational Closure & Feedback

## Development Conventions

### File Naming

* Templates: `{name}.{ext}.tmpl` (e.g., `constitution.instructions.md.tmpl`)
* Agent definitions: `{name}.agent.md`
* Skills: `{skill-name}/SKILL.md`
* Instructions: `{name}.instructions.md`
* Prompts: `{name}.prompt.md`
* Memory date folders (`docs/memory/{YYYY-MM-DD}/`) use the UTC date, and all recorded dates and times are UTC (`Z`); see `.github/instructions/output-timestamps.instructions.md`.

### Template Authoring

When creating or modifying templates:

* Use `{{VARIABLE_NAME}}` for all customization points
* Document every variable in the install-harness SKILL.md variable resolution table
* Test templates against at least 3 different technology profiles (e.g., Rust, TypeScript, Python)
* Templates must produce valid Markdown when all variables are resolved
* Templates must not contain technology-specific content outside of variable blocks

### Quality Gates

Templates are documentation artifacts, not code. Quality is verified through:

1. YAML frontmatter validity
2. Markdown structure (headings, code fences, tables)
3. Variable completeness (no `{{...}}` in output after resolution)
4. Cross-reference integrity (all referenced files, skills, agents exist)

<!-- engram:start -->
## Engram Agent Memory — Capability Pack Overlay

Engram is expected to be registered through the workspace-root `.mcp.json`, which is the canonical shared MCP configuration surface across agent IDEs. Editor-local MCP files or settings may still exist as compatibility fallbacks, but they are not the preferred committed integration path.

### Canonical Guidance

Follow `.github/instructions/agent-engram.instructions.md` for the authoritative Engram workflow: lifecycle checks, workspace binding, freshness rules, search routing, code-graph lookup, and fallback behavior.

### Common Tool Families

The active environment should expose an Engram-style tool surface covering these families:

| Tool Family | Common Operations |
|------|---------|
| `lifecycle / status` | `get_daemon_status`, `get_workspace_status`, `set_workspace` |
| `indexing / freshness` | `index_workspace`, `sync_workspace`, `flush_state` |
| `semantic / contextual search` | `unified_search`, `query_memory` |
| `code graph lookup` | `list_symbols`, `map_code`, `impact_analysis`, `query_graph` |

Use the workspace's registered Engram tool names or aliases rather than assuming one specific client or transport.
<!-- engram:end -->

<!-- backlogit:start -->
## Backlogit Backlog Management — Capability Pack Overlay

Backlogit uses only the workspace-local `.\.bin\backlogit.exe` CLI in this workspace;
it is deliberately absent from `.mcp.json`. Do not start or call its MCP server,
and do not fall back to a globally installed executable. Follow the
Workspace CLI-Only Override in `.github/instructions/backlogit.instructions.md`,
including its explicit treatment of operations without a CLI surface.

### Canonical Guidance

Backlogit is the structured backlog tool for this workspace. The abstraction layer is `.gsd/backlog-registry.yaml`, which maps abstract operations (create/list/move task, claim shipment, track commit) to CLI commands using its pinned local `cli.binary`. Retained MCP mappings are inactive upstream capability declarations, not permission to use MCP here. Prefer queue-aware and dependency-aware backlogit operations over reading many backlog markdown files into context, and refresh the index after out-of-band edits before trusting query results.

### Common Tool Families

| Tool Family | Common Operations |
|------|---------|
| `queue / lookup` | `get_queue`, `list_items`, `get_item`, `search_items` |
| `state / lifecycle` | `move_item`, `claim_shipment`, `add_to_shipment`, `archive_item` |
| `dependencies` | `add_dependency`, `get_dependencies`, `remove_dependency` |
| `traceability` | `track_commit`, `append_comment`, `save_memory` |
| `index / freshness` | `sync_index` |

Use registered CLI operations with the workspace-local executable rather than
backlogit MCP tools or parallel markdown trackers.
<!-- backlogit:end -->

<!-- kbdb:start -->
## KBDB Documentation Retrieval — Capability Pack Overlay

KBDB is expected to be registered through the workspace-root `.mcp.json`, the canonical shared MCP configuration surface across agent IDEs. Editor-local MCP files or settings may still exist as compatibility fallbacks, but they are not the preferred committed integration path.

### Canonical Guidance

Follow `.github/instructions/kbdb.instructions.md` for the authoritative kbdb workflow: server lifecycle checks, indexed search routing, doc-link traversal, source configuration, and fallback behavior. Prefer indexed documentation retrieval over broad web search or raw filesystem scan when the server is reachable and sources are indexed.

### Common Tool Families

| Tool Family | Common Operations |
|------|---------|
| `keyword / semantic search` | `search_local_docs`, `search_semantic`, `research_topic` |
| `doc navigation` | `traverse_doc_links`, `get_document`, `get_chunk_by_id` |
| `sources / status` | `list_sources`, `get_status` |

Use the workspace's registered kbdb tool names rather than assuming one specific client or transport.
<!-- kbdb:end -->
