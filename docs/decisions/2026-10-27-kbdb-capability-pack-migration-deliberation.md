---
title: "Deliberation: Migrate graphtor-docs Capability Pack to kbdb and Harden MCP Read-Only & Workspace Conversion"
description: "Stage deliberation (P-021 C6) for stash entries FCD7A8CB, 77052F07, AFB84344, C8C7198D, and 9D61A77E — renaming the graphtor-docs capability pack to kbdb with legacy tolerance, preserving --read-only MCP posture, and hardening scripts/convert-to-kbdb.ps1"
doc_type: deliberation
date: 2026-10-27
status: decided
deliberation_id: "045-DL"
agent: stage
stash_entries:
  - FCD7A8CB
  - 77052F07
  - AFB84344
  - C8C7198D
  - 9D61A77E
requires_plan_hardening: "yes"
---

# Deliberation: Migrate `graphtor-docs` Capability Pack to `kbdb` and Harden MCP Read-Only & Workspace Conversion

## Problem Frame

The external documentation indexing and GraphRAG retrieval binary/server formerly named
`graphtor-docs` (`graphtor`, `.graphtor/`) has been renamed to **`kbdb`** (`kbdb` / `kbdb.exe`,
`.kbdb/`, `kbdb` MCP server). Five active stash entries in Track 2 converge on this capability-pack
migration and its companion workspace-conversion script (`scripts/convert-to-kbdb.ps1`) and MCP
configuration (`.mcp.json`):

1. **`FCD7A8CB` (`high`, `feature`)**: Operator directive to rename/migrate the `graphtor-docs` /
   `graphtor` external capability pack, executable (`graphtor-docs` -> `kbdb`), MCP server
   identifier (`graphtor-docs` -> `kbdb`), config/directory references (`.graphtor/` -> `.kbdb/`),
   and all references across `templates/packs/capability-pack-registry.yaml`, templates, installed
   mirrors, schemas, startup scripts, and Go packages (`internal/schemacontracts/`,
   `internal/verifyworkspace/`, `internal/deploy/`, `internal/testgraph/`) to `kbdb`.
2. **`77052F07` (`high`, `task`, `DEFERRED SCOPE EXPANSION`)**: `.mcp.json` (and
   `scripts/convert-to-kbdb.ps1`) `kbdb` rename dropped the explicit `--read-only` MCP restriction.
   `.mcp.json` must preserve `--read-only` while retaining `tools: ["*"]`, `"x-kbdb-managed": true`,
   and the MCP stdio handshake shim (`bun scripts\graphtor-mcp-shim.cjs kbdb serve --read-only`).
3. **`AFB84344` (`medium`, `bug`, `DEFERRED SCOPE EXPANSION`)**: `scripts/convert-to-kbdb.ps1`
   validates only leaf files for reparse points, allowing writes or renames outside the workspace
   via directory symlink/junction ancestors (`.vscode`, `.kbdb/config`, `target/release`,
   `target/debug`, etc.). It requires a single shared containment guard validating resolved
   destinations and every ancestor up to `$workspaceRoot` before all writes, copies, moves, deletes,
   and renames.
4. **`C8C7198D` (`medium`, `bug`, `DEFERRED SCOPE EXPANSION`)**: `scripts/convert-to-kbdb.ps1`
   executable rename loop in the workspace root / `target/release` / `target/debug` only processes
   `graphtor-docs.exe` -> `kbdb.exe` and never renames standalone executables lacking an `.exe`
   suffix (`graphtor-docs` -> `kbdb`).
5. **`9D61A77E` (`medium`, `bug`, `DEFERRED SCOPE EXPANSION`)**: `scripts/convert-to-kbdb.ps1`
   only rewrites `.gitignore` rules starting with `^.graphtor/`, missing rules written with a
   leading slash (`/.graphtor/`) or bare directory form (`.graphtor` / `/.graphtor`).

## P-021 C5/C6 Traceability, Duplicate Scan, and Late-Identifier Reconciliation

### Source References Carried Forward (P-021 C2/C6)

* **`FCD7A8CB`** (operator capture-only intake, `2026-10-26T23:03:43Z`):
  * Originating shipment / feature / task / PR / review-thread ID: `N/A` (direct operator intake).
* **`77052F07`** (`DEFERRED SCOPE EXPANSION`):
  * Originating shipment: `170-S` (carry-forward commit `0096322`)
  * Originating feature: `162-F`
  * Originating task: `162.010-T`
  * Originating PR: `#21`
  * Originating review-thread ID: `PRRT_kwDOVWDC_s6whCWB` (`discussion_r4384208281`)
* **`AFB84344`** (`DEFERRED SCOPE EXPANSION`):
  * Originating shipment: `170-S` (carry-forward commit `0096322`)
  * Originating feature: `162-F`
  * Originating task: `162.010-T`
  * Originating PR: `#21`
  * Originating review-thread ID: `PRRT_kwDOVWDC_s6whCWQ` (`discussion_r4384208312`)
* **`C8C7198D`** (`DEFERRED SCOPE EXPANSION`):
  * Originating shipment: `170-S` (carry-forward commit `0096322`)
  * Originating feature: `162-F`
  * Originating task: `162.010-T`
  * Originating PR: `#21`
  * Originating review-thread ID: `PRRT_kwDOVWDC_s6whCXK` (`discussion_r4384208408`)
* **`9D61A77E`** (`DEFERRED SCOPE EXPANSION`):
  * Originating shipment: `170-S` (carry-forward commit `0096322`)
  * Originating feature: `162-F`
  * Originating task: `162.010-T`
  * Originating PR: `#21`
  * Originating review-thread ID: `PRRT_kwDOVWDC_s6whdhq` (`discussion_r4384393469`)

### Unconditional Duplicate Scan (Obligation A)

* **CLEAN DUPLICATE SCAN**: Scanned all active stash entries in `.backlogit/stash.jsonl` for
  `FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`, `kbdb`, `convert-to-kbdb`,
  `graphtor-docs`, and `PRRT_kwDOVWDC_s6wh`. Each of the 5 entries represents a distinct facet of
  the `graphtor-docs` -> `kbdb` migration and conversion hardening; adjacent entries `47971057`
  (interactive TUI runtime provisioning) and `3D6FA629` (BubbleTea TUI installer) are separate
  scopes. Zero duplicate stash entries found; no duplicate merge or archive required.

### Late-Identifier Reconciliation (Obligation B)

* All four `DEFERRED SCOPE EXPANSION` entries (`77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`)
  already carry concrete identifiers for every source-ref field (`task 162.010-T`, `feature 162-F`,
  `shipment 170-S`, `PR 21`, and their respective `PRRT_kwDOVWDC_s6wh*` review-thread IDs), with
  zero `N/A` source-ref fields. Reconciliation is a verified no-op (`no late identifier needed —
  all source-ref fields populated at capture`).

## Prior Learnings & Engram Code-Graph Analysis Consulted (Step 1.8)

* **Engram Code-Graph & Symbol Search (`ENGRAM_OK: workspace bound`)**:
  * Queried `engram --workspace "C:\Source\GitHub\GSD" workspace-status`, `search`, `symbols`,
    `map-code`, and `impact` across `internal/verifyworkspace/verify.go`,
    `internal/schemacontracts/schemacontracts.go`, `internal/deploy/deploy.go`, and
    `internal/testgraph/testgraph.go`.
  * Confirmed `kbdb 0.3.1` is installed on PATH (`kbdb --help`, `kbdb serve --help`,
    `kbdb status --json`, `kbdb manifest`), uses `.kbdb/config/sources.yaml` (`KBDB_SOURCES`),
    `.kbdb/graph.db` (`KBDB_DB_PATH`), and `KBDB_EMBED_MODEL_DIR`, supports `kbdb serve --read-only`,
    and exposes the exact same 8 MCP tool names (`search_local_docs`, `search_semantic`,
    `research_topic`, `traverse_doc_links`, `list_sources`, `get_chunk_by_id`, `get_document`,
    `get_status`).
* **Compound Learnings**:
  * `docs/compound/015-s-graphtor-docs-pack-registration.md` (`confidence: high`): Documents the
    10 capability-pack registration touchpoints and the separation between `config_paths[]` (MCP
    registration) and `sources_path` (`.kbdb/config/sources.yaml`).
  * `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md`
    (`confidence: high`): Explains why `start.ps1` and `start.sh` must run `kbdb sync` as a
    startup sidecar when `.mcp.json` runs `kbdb serve --read-only` through
    `scripts/graphtor-mcp-shim.cjs` (since `--read-only` disables background sync).
  * `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md`
    (`confidence: high`): Details path-segment boundary containment and reparse-point checks on
    Windows/POSIX.
  * `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` (`confidence: high`):
    Requires LF-normalized SHA-256 checksums in `.gsd/harness-manifest.yaml`.

## Options Considered

| Option | Description | Pros | Cons |
|---|---|---|---|
| **Option A: Hard Cutover Without Legacy `graphtor-docs` Alias Tolerance** | Replace `graphtor-docs` with `kbdb` everywhere and treat any existing `.gsd/config.yaml`, `harness-manifest.yaml`, or `workspace-profile.yaml` containing `graphtor-docs` or `graphtor_docs` as a strict schema blocker. | Slightly less compatibility code in `internal/schemacontracts/`. | Breaks existing target workspaces on upgrade before `tune-harness` or `convert-to-kbdb.ps1` runs; violates non-destructive tuning rules. |
| **Option B: Canonical `kbdb` Cutover + Non-Blocking Legacy `graphtor-docs` Tolerance + Read-Only MCP Shim + `convert-to-kbdb.ps1` Hardening (Chosen)** | (1) Make `kbdb` the canonical external capability pack in `capability-pack-registry.yaml`, schemas, Go packages, templates, installed mirrors, startup scripts, and `.gsd/` metadata; (2) Tolerate legacy `graphtor-docs` pack entries in `schemacontracts`, `verifyworkspace`, and `deploy` as non-blocking legacy warnings/aliases and retain `graphtor_docs` schema/variable fallback; (3) Restore `bun scripts\graphtor-mcp-shim.cjs kbdb serve --read-only` in `.mcp.json` and `convert-to-kbdb.ps1`; (4) Harden `convert-to-kbdb.ps1` with a shared containment + ancestor reparse-point guard, dual executable-pair renames, and anchored `.gitignore` rewrites. | Satisfies all 5 stash entries (`FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`); preserves backward compatibility for existing target workspaces; keeps `go test ./...` and `gsd verify-workspace` green at every commit. | Requires coordinated updates across schemas, Go packages, templates, mirrors, and PowerShell conversion script. |
| **Option C: Keep `graphtor-docs` Canonical and Only Add `kbdb` as a CLI Alias** | Leave templates, schemas, and registry named `graphtor-docs` and only accept `kbdb` as an alias in `gsd install`. | Smaller diff. | Directly contradicts operator directive `FCD7A8CB` ("all references to graphtor and graphtor-docs, including the executable and MCP server should now be changed to reference kbdb"). |

## Chosen Direction & Architectural Contract

Adopt **Option B**:

### 1. Canonical Pack Name (`kbdb`) and Legacy `graphtor-docs` Tolerance

* **Registry (`templates/packs/capability-pack-registry.yaml`) & `schemas/capability-pack-registry.schema.json`**:
  * Replace pack `id: "graphtor-docs"` with `id: "kbdb"`, `title: "KBDB"`,
    `purpose: "Indexed local documentation search and semantic retrieval via kbdb MCP server"`,
    `eligibility_signals` referencing `.kbdb/`, `.kbdb/config/sources.yaml`, `.mcp.json` (`kbdb`),
    and `kbdb` binary on PATH or `.kbdb/bin/`,
    `overlay_instruction: "templates/instructions/kbdb.instructions.md.tmpl"`,
    `mcp_requirements: ["kbdb"]`, `default_in_preset: ["full"]`, `retrieval_enforced: true`.
* **Schemas (`schemas/harness-config*`, `schemas/harness-manifest*`, `schemas/workspace-profile*`, `schemas/tool-telemetry-event*`)**:
  * Update `capability_packs` enums (and `capability_pack_overlays[*].pack` /
    `recommendation_reasons.capability_packs[*].item` enums) in `schemas/harness-config.schema.json`,
    `schemas/harness-config/{1.0.0,1.1.0,1.2.0,1.3.0}.schema.json`,
    `schemas/harness-manifest.schema.json`, `schemas/harness-manifest/{1.0.0,1.1.0}.schema.json`,
    `schemas/workspace-profile.schema.json`, and
    `schemas/workspace-profile/{1.0.0,1.1.0}.schema.json` so `"kbdb"` is the canonical external pack
    identifier.
  * In `harness-config` schemas (`1.1.0`, `1.2.0`, `1.3.0`, root), update `sidecars.items.enum` to
    `["backlogit", "engram", "kbdb", "graphtor-docs"]` (canonical `"kbdb"` plus legacy
    `"graphtor-docs"` so legacy `sidecars` arrays do not fail schema validation before migration).
  * In `harness-config` and `workspace-profile` schemas, add the canonical `kbdb` object property
    (`.kbdb/config/sources.yaml`, `.kbdb/bin/`, `.kbdb/models/all-MiniLM-L6-v2`,
    `KBDB_EMBED_MODEL_DIR`) while retaining `graphtor_docs` as a deprecated legacy property block.
* **Go Packages (`internal/schemacontracts/`, `internal/verifyworkspace/`, `internal/deploy/`, `internal/testgraph/`)**:
  * In `internal/schemacontracts/schemacontracts.go`: add `"graphtor-docs": true` to
    `LegacyUnsupportedPacks` and export `RenamedCapabilityPacks = map[string]string{"graphtor-docs": "kbdb"}`.
    Extend `removedPackSites` so a `manifest`, `config`, or `profile` still listing `"graphtor-docs"`
    emits a non-blocking `legacy-{kind}-capability-pack` warning (deduplicated via
    `RemovedPackSiteKey`) and triggers the `normalize-legacy-{kind}-capability-packs` migration
    proposal (`ReportHasFailures == false`). Also tolerate legacy
    `.github/instructions/graphtor-docs.instructions.md` / `instructions/graphtor-docs.instructions.md.tmpl`
    in target manifests without blocking.
  * In `internal/verifyworkspace/verify.go`:
    * `SupportedCapabilityPacks = map[string]bool{"agent-engram": true, "backlogit": true, "kbdb": true}`.
    * `retrievalEnforcedPacks = map[string]bool{"agent-engram": true, "kbdb": true, "graphtor-docs": true}`.
    * `packToSidecar` maps `"kbdb": "kbdb"` (and `"graphtor-docs": "kbdb"`).
    * `deriveTemplateVariables` reads `profile["kbdb"]` (falling back to `profile["graphtor_docs"]`),
      resolves `KBDB_SOURCES_PATH` (defaulting to `.kbdb/config/sources.yaml`) and
      `KBDB_BINARY_PATH` (checking `kbdbCfg["binary_path"]`, `exec.LookPath("kbdb")`,
      `.kbdb/bin/kbdb.exe`, `.kbdb/bin/kbdb`, default `"kbdb"`), and sets both `KBDB_SOURCES_PATH` /
      `KBDB_BINARY_PATH` and legacy aliases `GRAPHTOR_SOURCES_PATH` / `GRAPHTOR_BINARY_PATH`.
  * In `internal/deploy/deploy.go`:
    * `detectPack` checks `kbdb` on PATH and `.kbdb/bin/kbdb(.exe)`.
    * `RunInstall` preflight probes `[]string{"backlogit", "engram", "kbdb"}`.
    * `RunInstall` `--packs` normalizes legacy `"graphtor-docs"` to `"kbdb"` with a non-blocking
      `LEGACY_PACK_ALIAS: graphtor-docs is now kbdb; selecting kbdb` warning (deduplicating if
      `kbdb` is already present).
  * In `internal/testgraph/testgraph.go`: add `".kbdb": true` to `ignoredWalkDirs` alongside
    `".graphtor": true`.

### 2. Instruction Template Rename, Mirrors, Startup Scripts, and `.gsd/` Metadata

* Rename `templates/instructions/graphtor-docs.instructions.md.tmpl` ->
  `templates/instructions/kbdb.instructions.md.tmpl` and
  `.github/instructions/graphtor-docs.instructions.md` ->
  `.github/instructions/kbdb.instructions.md` via `git mv`, updating all content to `kbdb`,
  `{{KBDB_SOURCES_PATH}}`, `{{KBDB_BINARY_PATH}}`, `KBDB_EMBED_MODEL_DIR`, `.kbdb/`, and
  `KBDB_UNAVAILABLE`.
* Update `templates/instructions/capability-pack-enforcement.instructions.md.tmpl` (+ mirror),
  `templates/foundation/{AGENTS.md.tmpl,copilot-instructions.md.tmpl,constitution.instructions.md.tmpl}`
  (+ mirrors `AGENTS.md`, `.github/copilot-instructions.md`,
  `.github/instructions/constitution.instructions.md`), `templates/agents/{_stage,_ship}.agent.md.tmpl`
  (+ mirrors `.github/agents/{_stage,_ship,auto-mergeinstall}.agent.md`),
  `templates/skills/{brainstorm,deliberate,impl-plan,spike}/SKILL.md.tmpl` (+ mirrors and
  `.github/skills/{install-harness,tune-harness,workspace-discovery}/SKILL.md`),
  `.github/prompts/install-harness.prompt.md`, `.github/instructions/harness-architecture.instructions.md`,
  `templates/scripts/{start.ps1.tmpl,start.sh.tmpl,.env.local.tmpl}`, `start.ps1`, `start.sh`, and
  `.gsd/{config.yaml,workspace-profile.yaml,harness-manifest.yaml}`.

### 3. `.mcp.json` Read-Only Shim Preservation (`77052F07`) & `scripts/convert-to-kbdb.ps1` Hardening (`AFB84344`, `C8C7198D`, `9D61A77E`)

* **`.mcp.json` & `scripts/graphtor-mcp-shim.cjs` (`77052F07`)**:
  * Configure `.mcp.json` `"kbdb"` entry with `"command": "bun"`,
    `"args": ["scripts\\graphtor-mcp-shim.cjs", "kbdb", "serve", "--read-only"]`,
    `"x-kbdb-managed": true`, and `"tools": ["*"]`.
  * Update `scripts/graphtor-mcp-shim.cjs` comments and error diagnostics to reference `kbdb`
    (`kbdb / graphtor-docs`) while preserving the `scripts/graphtor-mcp-shim.cjs` path.
* **`scripts/convert-to-kbdb.ps1` (`AFB84344`, `C8C7198D`, `9D61A77E`, `77052F07`)**:
  * **`AFB84344` (Shared Containment + Ancestor Reparse-Point Guard)**: Implement
    `Assert-WorkspaceContainedPath` validating that every target path and every existing ancestor
    from `$workspaceRoot` down to the target resolves strictly inside `$workspaceRoot` (at a
    directory-separator boundary) and carries no `ReparsePoint` attribute before any write, copy,
    move, delete, or rename (`.graphtor`, `.kbdb`, `.kbdb/bin`, `.kbdb/config`, `.vscode`,
    `.cursor`, `.github/copilot`, `target`, `target/release`, `target/debug`, `.gitignore`,
    `.mcp.json`, `.env.local`).
  * **`C8C7198D` (Dual Executable-Name Pairs)**: Process both executable-name pairs
    (`graphtor-docs.exe` -> `kbdb.exe` and `graphtor-docs` -> `kbdb`) in both `.kbdb/bin/` and
    standalone workspace-root / `target/release` / `target/debug` directories, and rewrite
    root-level MCP command references (`./graphtor-docs`, `.\graphtor-docs`) to `./kbdb` / `.\kbdb`.
  * **`9D61A77E` (`.gitignore` Rule Rewrite)**: Rewrite `.gitignore` ignore entries matching
    `(?m)^(\s*!?\s*/?)\.graphtor(?=/|\r?$)` to `$1.kbdb` so `/.graphtor/`, `.graphtor/`,
    `/.graphtor`, and `.graphtor` all convert to `.kbdb` while preserving leading/trailing slash
    anchoring.
  * **`77052F07` (MCP `--read-only` Preservation in Conversion Script)**: Ensure MCP config
    conversion preserves/restores `"--read-only"` when rewriting `graphtor-docs` / `kbdb` `serve`
    args and retains `scripts\\graphtor-mcp-shim.cjs`, `"x-kbdb-managed": true`, and
    `"tools": ["*"]`.

### 4. Historical Provenance Boundary

* Historical records under `docs/archive/`, `docs/closure/`, `docs/memory/`, `docs/plans/`,
  `docs/reviews/`, `docs/compound/`, `docs/spikes/`, `docs/decisions/` (prior deliberations),
  `docs/telemetry/` (point-in-time `082-F` telemetry evidence maps), `.backlogit/archive/`, and
  `tests/fixtures/` MUST NOT be rewritten.
* Active operator-facing documentation (`docs/capability-packs.md`, `docs/installation.md`,
  `docs/environment-setup.md`, `docs/getting-started.md`,
  `docs/product-specs/gsd-framework-specifications.md`, `README.md`, and `CHANGELOG.md`) is updated
  to reflect `kbdb`.
