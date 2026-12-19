---
description: "Backlogit workflow rules for query-driven lookup, explicit dependency wiring, checkpoints, and execution traceability"
applyTo: '.backlogit/**,.backlog/**,.gsd/backlog-registry.yaml,.github/agents/**,.github/skills/**'
---

# Backlogit Instructions

Use these rules when the workspace enabled the `backlogit` capability pack. This pack deepens the
generic backlog integration with backlogit-native query, queue, dependency, continuity, and
traceability workflows.

When backlogit is configured, only its CLI or explicitly enabled MCP surface
may create, edit, rename, move, or delete files under `.backlogit/**`
or either supported Backlogit root (`.backlog/**`, `.backlogit/**`). This
prohibition follows `BACKLOGIT_WORKSPACE_DIR` overrides and is not limited to
the storage root selected at installation.
Agents and scripts must not mutate those files directly. GSD reconcile reports
belong in `.gsd/runtime/reconcile/`; durable closure evidence belongs in the
configured closure-docs directory.

## Workspace CLI-Only Override

This workspace uses backlogit **only through its workspace-local CLI**. This
override takes precedence over MCP examples and surface-selection defaults in
installed agents and instructions; it does not change other workspaces or tools.

* Invoke `.\.bin\backlogit.exe` from the workspace root, or resolve that exact
  executable under the root when the current directory differs. Pass `--cwd`
  with the workspace root explicitly. Never fall back to a global executable.
* Use the registry's `cli.binary` for the executable and the selected operation's
  `cli_command` for its argument contract. Replace the logical leading
  `backlogit` token with that binary; pass values as separate arguments, never
  through shell evaluation. Use `--no-update-check` and supported JSON output
  (`--jsonrpc` or command-specific `--format json`) for automated calls.
* `.mcp.json` deliberately does not register backlogit. Do not start
  `backlogit mcp`, use `--replace`, call backlogit MCP tools, or reconnect a
  backlogit daemon as a fallback. Retained registry MCP mappings describe
  upstream capabilities for template parity; they are inactive in this workspace.
* `start.ps1` places `.bin` first on PATH and runs a short-lived backlogit sync.
  When invoking guarded `.\.bin\gsd.exe checkpoint create` outside that launcher,
  also place the workspace `.bin` first on the child process PATH so the guard's
  delegated backlogit command selects the same local executable. Do not bypass
  the checkpoint guard with a raw create command.
* Operations with no registered CLI surface remain unavailable, notably
  `log_telemetry`, dry-run `merge_sync`, and deprecated `stash_remove`. Report
  `TOOL_UNAVAILABLE: {operation}` when requested; if the operation is a required
  gate, halt that workflow. Do not silently skip a required operation, fabricate
  telemetry, edit tool-managed files, or substitute sync for a dry-run preview.
  CLI telemetry harvesting is available but is not a replacement for
  `log_telemetry`.
* Preserve role boundaries, explicit destructive-action approval, single-active
  execution, and safe mutation sequencing. CLI-only access does not authorize
  concurrent writers or weaken any gate.

## Required Tool Surface

The workspace should expose a backlogit-style tool surface for these behaviors when the registry
advertises them:

* **query / SQL lookup** — retrieve targeted backlog state without scanning many markdown files
* **queue view** — list ready or grouped work in execution order
* **dependency operations** — create, remove, and inspect explicit work dependencies
* **memory / checkpoint** — persist concise agent continuity state between sessions or phases
* **comments** — append operator- or agent-visible execution notes to a task
* **commit tracking** — associate commits with task IDs for traceability
* **sync / rehydrate** — refresh the query index after operator out-of-band changes or Git branch switches and pulls; never use sync to justify an agent or script edit
* **hook event polling** — check priority signals at session start when the registry advertises hook operations

Use the workspace's registered backlogit operation names or aliases. Do not invent a parallel task
tracking system when backlogit is available.

## Surface Choice Protocol

Each registered backlogit operation may declare an MCP surface (`mcp_tool`), a CLI surface
(`cli_command`), or both. Every declared surface is an equal supported surface for that operation
(P-012): use either declared surface that works without trying the other first, report
`TOOL_OK: {operation} via {mcp|cli}`, report `TOOL_DEGRADED` naming the failed and selected surfaces
when the selected surface fails and another declared surface works, and halt with
`TOOL_UNAVAILABLE: {operation}` when no declared surface works. Never substitute an undeclared
command or a filesystem or cache edit. Pass CLI values as separate argument elements, and check
the first write's result before retrying a non-idempotent mutation on another surface. Hook
polling and acknowledgement follow the same choice, but acknowledge only the highest concrete
event sequence processed, never a derived signal. `log_telemetry` is MCP-only. `dispose_shipment`
(`backlogit_dispose_shipment` / `backlogit shipment dispose`) is not registered: it is deferred
until backlogit 194-F ships and is Stage-only when it does (backlogit condition G-B).

## Query-First Protocol

When inspecting backlog state:

1. Prefer targeted query operations over reading many `.backlog/` markdown files directly (`.backlog` is the default for new installs; legacy `.backlogit/` remains supported. When no valid `BACKLOGIT_WORKSPACE_DIR` override resolves the root, both roots present at once must fail closed until the operator resolves the ambiguity; a valid override resolves the root per precedence and is not itself an ambiguity).
2. Use direct item retrieval for current-state lookups.
3. Fall back to file reads only when the query surface cannot answer the question.

The goal is token-efficient lookup, not ritual compliance.

## Queue and Dependency Protocol

When selecting work or establishing execution order:

1. Prefer queue-aware operations for ready-work selection when supported.
2. Use explicit dependency operations to encode task ordering that truly matters.
3. Do not hide critical sequencing only in prose when the dependency graph can represent it.
4. Re-check unfinished dependencies before claiming a task that appears ready.

## Shipment Sequencing Protocol

When parcelling a chosen or calculated sequence of shipments — for example an
Orchestrator working a multi-shipment dark run one shipment at a time — reuse the
`queue view` + `item_deps` primitives rather than a standalone scheduler or a
sequence-manifest file. This protocol builds directly on the Queue and Dependency
Protocol above.

* **Select the next *eligible* shipment (execution)**: run
  `queue view --type shipment --status queued` as a first-pass filter. It returns
  **all** queued shipments in execution order (`custom_fields.queue_position`
  first, then priority); there is no separate shipment `blocked` status in
  backlogit 1.8.0. Then **re-check the candidate's `item_deps` + status before
  claiming** — per "Re-check unfinished dependencies before claiming" in the
  Queue and Dependency Protocol — rather than trusting the query alone: a stale or
  non-filtering `queue view` could surface a successor early. A queued shipment is
  only ELIGIBLE for claim once every `blocks`-type predecessor it depends on has
  reached `shipped`; if any predecessor remains unmet, skip/withhold the
  candidate. This matches the Ship agent's own readiness rule that treats unmet
  `dependencies` as blocking eligibility through `dependencies`, not through a
  shipment `blocked` status.
* **Queue-view readiness note (188-S)**: the backlogit HEAD `queue view` releases a
  shipment `blocks` edge only when the predecessor is `shipped`, so it hides blocked
  shipments earlier than backlogit 1.11. The Orchestrator already treats the queue listing as
  a first filter with `pre_claim` as the sole authority, so no queue-selection wording changes.
* **Reconstruct the full ordered sequence (scope / audit / resume)**: because
  every dependency-gated successor stays `status: queued` from creation and none
  are hidden behind a separate `blocked` status, an unfiltered shipment listing
  (not `queue view`, which can hide dependency-blocked successors) surfaces
  the complete candidate set; reserve `queue view` for eligibility selection.
  Traverse the `item_deps` blocks-edges across that
  set to rebuild the ordered sequence and its restart cursor, then evaluate which
  queued successors are currently eligible by checking whether all blocking
  predecessors have reached `shipped`. This is the ordered scope P-017 records as
  `DARK_MODE_SCOPE` resume/audit evidence.
* **Chain shipments into a self-enforcing sequence**: express ordering that must
  gate execution with `dep add <next-shipment> <prev-shipment> --type blocks`, so
  `<next-shipment>` cannot be claimed until `<prev-shipment>` has shipped.
* **Re-evaluate queued successors after each predecessor ships (required)**: once
  `<prev-shipment>` reaches `shipped`, its `blocks` edge is satisfied and every
  queued successor that depends on it becomes eligible on the very next explicit
  eligibility check. The closing owner — Ship's post-merge closure, or the
  Orchestrator immediately before its next queue selection — MUST simply
  re-evaluate queued successors against their `blocks` edges; no shipment-status
  mutation is performed or required. This is the supported backlogit 1.8.0 model
  documented in `docs/compound/2026-05-07-backlogit-shipment-status-constraints.md`
  and ratified by 109.019-T.
* **Honor `custom_fields.queue_position`** for explicit manual ordering among
  eligible shipments; set it when you need a deterministic order that priority
  alone does not express.
* **`dep_type` collapse note**: `dep_type` collapses to `blocks` on
  sync/rehydrate, so author sequencing edges with `--type blocks` explicitly and
  do not rely on other dependency types surviving a sync.
* **Reconciliation — queued shipment status + `item_deps` blocks-chain**: the
  `item_deps` blocks-edge is the sole dependency-gate mechanism. Shipment `status`
  only ever holds `queued`, `active`, `shipped`, or `abandoned`, and eligibility
  is computed as `status == "queued"` **and** every `blocks`-type predecessor
  is `status == "shipped"`. Use the blocks-edge to encode ordering and to audit
  which predecessor gated a queued successor; do not model dependency gating with
  a separate shipment `blocked` status. (Consistent with the Semantic Links vs
  Dependencies guidance below — `blocks` is an execution-blocking dependency, not
  an informational link.)

## Hook Signal Protocol

When hook event polling operations are supported:

1. Poll for unacknowledged hook events at session start before normal stash or shipment queue selection.
2. Treat returned hook events as higher-priority signals than raw queue scans.
3. Acknowledge only the highest processed concrete event sequence; never acknowledge derived signals.

## Operator Choice Presentation Rule

When an agent presents queue, stash, backlog, or triage choices to the
operator, make the session-output message self-contained, because the operator
may read it asynchronously:

1. Include each candidate's item ID, priority, kind or type, and a one-line
   summary.
2. Include the recommended ordering and the exact choice being requested.
3. State explicitly that operator selection or confirmation is awaited, and
   wait for it before proceeding.
4. Prefer self-contained messages over "see chat above" summaries.

## Continuity Protocol

At meaningful boundaries such as task completion, review handoff, or session end:

1. Write the normal markdown memory artifact required by the harness.
2. When memory or checkpoint operations are supported, also persist a concise structured summary through backlogit, conforming to the Checkpoint Payload Contract below.
3. Summaries should capture outcome, changed files or surfaces, decisions, blockers, and next steps.
4. Do not dump raw transcript logs into backlogit memory fields.

### Checkpoint Payload Contract

Applies to backlogit structured checkpoints only. The markdown `docs/memory/`
continuity artifact is a separate mechanism and takes no `schema_version`.

A backlogit structured checkpoint payload MUST:

1. declare `"schema_version": 1` as a top-level field — without it backlogit
   skips V1 validation and auto-population entirely and writes the payload
   through unvalidated;
2. be written only through the guarded adapter `gsd checkpoint create`
   (`--state-dump-file <path>` or `--state-dump-json <json>`, mutually
   exclusive), which validates the closed V1 namespace and a specific
   `resume_hint` strictly pre-write and then performs the official create
   operation itself — a producer never calls the raw create operation directly
   (neither the MCP tool nor the backlogit CLI form), and never writes a file
   into the checkpoints directory directly;
3. carry `agent` (`stage` or `ship`), `session_id`, `phase`, and a
   `resume_hint` specific enough to support a later recovery decision;
4. nest all domain data (feature/shipment/stash IDs, artifact paths, branch
   state, completed/blocked items, mode, route) inside the `context` object —
   these MUST NOT be hoisted to the top level;
5. rely on backlogit to populate `created_at`, `updated_at`, and `status`,
   which it does only when rule 1 is satisfied.

```json
{
  "schema_version": 1,
  "agent": "stage",
  "session_id": "stage-2026-08-17-example",
  "phase": "harvest",
  "resume_hint": "Harvest complete; next step is shipment assembly.",
  "context": {
    "feature_id": "130-F",
    "shipment_id": "139-S",
    "artifacts": { "plan": "docs/plans/example-plan.md" }
  }
}
```

### Historical Checkpoint Compatibility Policy

This policy classifies records that already exist without rewriting archived
checkpoint bytes. Producer enforcement remains in the guarded
`gsd checkpoint create` adapter; the read/scan surface is
`gsd checkpoint scan --json`. Workspace installs pin the complete catalog from
`schemas/checkpoints/**` additively under `.gsd/schemas/checkpoints/`.

#### Schema Catalog and Record Types

The catalog contains these six schemas, selected explicitly rather than through
trial-and-error downgrade:

| Schema ID | Version | Purpose |
|---|---|---|
| `gsd-checkpoint-v1` | `1.0.0` | Current V1 checkpoint |
| `gsd-checkpoint-v0` | `0.0.0` | Historical V0 checkpoint |
| `autoharness-checkpoint-legacy` | `1.0.0` | Deterministically classified schema-less legacy checkpoint |
| `checkpoint-disposition-v1` | `1.0.0` | Archived-checkpoint disposition sidecar |
| `checkpoint-amendment-v1` | `1.0.0` | Archived-checkpoint amendment and supersession chain |
| `checkpoint-repair-attestation-v1` | `1.0.0` | Producer repair continuity |

Classify by path and filename suffix before JSON schema validation:

* `<backlog_root>/checkpoints/*.json` and
  `<backlog_root>/archive/checkpoints/*.json` contain checkpoint records;
* `<backlog_root>/archive/checkpoints/*.disposition.json` contains disposition
  sidecars and never contributes to checkpoint `total`;
* `.gsd/checkpoints/amendments/<R>/*.amendment.json` contains current
  amendment records, where `<R>` is the resolved backlog root basename
  (`.backlog` or `.backlogit`);
* `.gsd/checkpoints/amendments/generations/<R>/<target>/<sha256>.amendment.json`
  retains superseded generations immutably by raw-byte SHA-256;
* `<backlog_root>/archive/checkpoint-amendments/*.amendment.json` contains
  historical records and is read-only; these records stay readable and are never
  written or lock-filed by `amend`;
* `<backlog_root>/archive/checkpoint-repairs/*.repair.json` contains repair
  attestations.

Keep these namespaces disjoint, including in atomic-write and review-governance
path hygiene. Archived checkpoint bytes and their sidecars are immutable.
Raw-byte SHA-256 values are computed before JSON parsing so a torn archived
record remains addressable.

On historical read/scan only, ASCII uppercase enum values are folded
losslessly to canonical lowercase (for example, `"SHIPPED"` becomes
`"shipped"` and `"SHIP"` becomes `"ship"`). `OriginHarness` creation retains
strict canonical lowercase; this read compatibility must not weaken producers.

#### Compatibility States and Blocking Rules

Every checkpoint record reports `record_type`, `schema_id`, and exactly one
compatibility state:

| State | Meaning |
|---|---|
| `LIVE_ACTIVE` | Non-terminal record under live `checkpoints/` |
| `LIVE_TERMINAL` | Terminal record under live `checkpoints/` |
| `ARCHIVED_VALID` | Valid archived record with no applied amendment |
| `ARCHIVED_AMENDED` | Valid archived record projected through an amendment |
| `ARCHIVED_UNRESOLVED` | Archived record that cannot be projected cleanly |
| `UNKNOWN_SCHEMA` | Record whose schema is not explicitly recognized |

Archived unresolved historical content is reported but non-blocking by default
(`exit 0`). Linked, oversized, unreadable, containment/read-failure, and
continuity/integrity failures are always blocking; malformed archive content is
non-blocking only as a historical content classification. The tightening is
monotonic: explicit
`gsd checkpoint scan --strict-archive`, MCP `strict_archive: true`, or
`harness-config` `1.7.0` `checkpoints.strict_archive: true` makes them blocking
(`exit 3`). Live `checkpoints/**` failures and R15 continuity/integrity failures
always block (`exit 3`); no option can downgrade them. Session resume continues
to require a passing checkpoint attestation.

The additive report contract retains `Valid`, `Legacy`,
`ArchivedUnresolved`, and `Blocking`, and separately summarizes `Sidecars`,
`Amendments`, and `Repairs`; report consumers must not infer those non-checkpoint
record counts from `total`.

The accepted status partition remains: NON-TERMINAL is `{active, queued}` and
TERMINAL is `{shipped, abandoned, resolved}`. `abandoned` is terminal and never
becomes a live recovery candidate merely because it lacks a resume hint.

#### Outcomes and Malformation

| Outcome | Severity | Meaning |
|---|---|---|
| `CHECKPOINT_LEGACY_HINTLESS_RESOLVED` | reported, non-blocking | A terminal record with no usable `resume_hint`; enumerate its filename and exclude it from recovery candidates |
| `CHECKPOINT_ACTIVE_HINTLESS` | live BLOCKING; archive strict BLOCKING / default reported | A non-terminal record with a missing, empty, or whitespace-only `resume_hint`; live `checkpoints/` always blocks, while archived occurrences block only with `strict_archive` and otherwise remain archived-unresolved evidence |
| `CHECKPOINT_RECORD_MALFORMED` | archive-default report / live BLOCKING | The record cannot be classified structurally; `--strict-archive` additionally blocks archive occurrences |

Malformed inputs include an unparseable or truncated document, duplicate keys,
a non-object root, a missing or wrong-typed `status`, an unrecognized status,
an unknown/future schema, and wrong-typed required fields. An optional historical
JSON `null` is treated as absent. A schema-less terminal record is
deterministically legacy-classified; an active schema-less record is malformed.
No record is silently unclassified.

#### Guarded Amendments and Repair Attestations

Use `gsd checkpoint amend` only for an original target under
`archive/checkpoints/`; the original bytes need not already classify as terminal
or recognized. The amendment overlay itself must project a terminal status.
Live `checkpoints/` targets remain forbidden. The operation is CLI-only (`MCP: false`):
`--preview` is non-mutating; `--apply` publishes the current record under
`.gsd/checkpoints/amendments/<R>/` (the target path minus
`archive/checkpoints/`), never under the Backlogit-owned root. `--supersede` is
permitted only with `--apply`: retain the predecessor immutably before publishing
its replacement, linked with schema `1.0.0`'s `supersedes_amendment_sha256`.
Re-applying identical amendments is idempotent; an identical historical record
is reused at its historical path without writing the workspace store.
Report-facing amendment paths are workspace-relative, including historical
reuse; target paths stay backlog-root-relative. The amendment auto-computes and
binds the original target's raw-byte SHA-256, records its source schema and
terminal projection, and must fail closed on R15 integrity mismatch, path
escape, live targets, or an unverified supersession chain. Historical-only
records may have unverifiable older supersessions; a current chain must reach
the historical record when one exists. Never add this operation to MCP projection.
For sidecar targets, an amendment is supported only when the sidecar validates,
is 1:1 paired with a distinct archived checkpoint, and its projection is
`quarantine`, `retain`, or `supersede`; `resolve` is already terminal, and a
malformed or mismatched sidecar is not amendable. This projection never masks an
R15 sidecar, repair, or hash-continuity failure.

`checkpoint-repair-attestation-v1` records producer repairs under
`archive/checkpoint-repairs/*.repair.json`. Its ordered hops bind
`pre_repair_sha256` to `post_repair_sha256`; the Continuity Resolver verifies a
contiguous, cycle-free chain from the expected archived bytes to the current
bytes and recognizes `producer: "backlogit"` only. A missing, mismatched, or
unverifiable attestation is an R15 integrity failure and always blocks. Repair
attestations supplement rather than authorize edits to archived checkpoint
bytes.

## Traceability Protocol

When work changes backlog state materially:

1. Append concise comments for notable outcomes, blocked conditions, or handoff notes when supported.
2. Associate commits with task IDs when commit-tracking is supported.
3. Keep comments focused on operationally relevant facts rather than verbose narration.

## Index Freshness Rule

If `.backlog/` or legacy `.backlogit/` content was edited outside the usual backlogit mutation flow (and if both roots are present with no valid `BACKLOGIT_WORKSPACE_DIR` override resolving the root, fail closed until the operator resolves the ambiguity), refresh the index
before relying on query or queue output. Treat stale index results as suspect until rehydration completes.

## Data Ownership Rule

Treat backlogit's markdown files as the current-state source of truth, its query index as a
disposable cache, and its event or telemetry streams as append-only tool-managed history. Do not
edit generated cache artifacts directly.

## Stash Protocol

When stash operations are supported:

1. Use `fetch_stash` to list active stash entries, optionally filtering by `kind` or `priority`.
2. Use `stash` to add new intake items. Always set `kind` and `priority` at creation.
3. Use `stash_get` to inspect a single entry before triage decisions.
4. Use `stash_edit` to refine kind, priority, or text as understanding improves during triage.
5. Use `deliberate` to create a structured deliberation artifact from a stash entry before harvesting complex items.
6. Use `harvest_stash` to promote a stash entry into a work item (feature, task, or subtask). Set `parent_id` when the harvest target belongs under an existing feature.
7. Use `stash_archive` to retire consumed or obsolete entries. Prefer `stash_archive` over `stash_remove` — archiving preserves traceability; removal is destructive and deprecated.

## Semantic Links Protocol

When link operations are supported:

1. Use typed links (`add_link`, `remove_link`, `get_links`) for relationships that are informational — `related_to`, `duplicate_of`, `informs`, `supersedes`, `spike_ref`.
2. Use dependency operations (`add_dependency`, `remove_dependency`) for relationships that are execution-blocking — `blocks`, `relates_to`, `parent_of`.
3. Do not duplicate a dependency as a link or vice versa. Each relationship type has one home.
4. Note the naming similarity: `related_to` (link, informational) vs `relates_to` (dependency, execution-blocking). When in doubt, ask: "Does this relationship block execution?" If yes, use a dependency. If no, use a link.
5. Before creating a `duplicate_of` link, verify the entries are truly duplicates, not just related.
6. Use `get_links` to inspect existing relationships before adding new ones to avoid redundancy.

## Discovery & Introspection Protocol

When discovery operations are supported:

1. Use `get_metadata_catalog` to retrieve the full catalog of available metadata and configuration at session start.
2. Use `get_wit_metadata` to inspect field definitions, allowed values, and constraints for a specific artifact type before creating or updating items.
3. Use `list_types` to discover the set of artifact types the workspace supports.
4. Use `list_templates` to discover available artifact templates for structured creation.
5. Use `get_version` to confirm the backlogit version when diagnosing compatibility issues.
6. Use `export_command_map` to generate a human-readable command reference when onboarding or debugging.
7. Use `merge_sync` with `dry_run: true` to preview index drift before committing a full sync.
8. Before authoring a complex `backlogit_query_sql` query, read `.github/instructions/backlogit-sql-schema.instructions.md` for the current cache schema and supported examples.
9. When inspecting frontmatter field mutability, read `.github/instructions/backlogit-yaml-header-tooling.instructions.md` before changing an artifact.

## Checkpoint-Recovery / Prune-on-Restore Protocol

This section defines the bounded context-pruning behavior an owning agent (Stage or Ship)
applies when it restores a checkpoint it has been explicitly operator-confirmed to resume
(see each owner agent template's Crash-Resumption / Startup Recovery Protocol, and the
Orchestrator's owner-exclusive routing in its own template). It reuses the existing
backlogit checkpoint API and the existing context-efficiency / P-020 compaction substrate —
it does not introduce a new checkpoint-schema field or a new runtime engine.

**Applicability — engram-pack-conditioned, not a backlogit-only blocker**: this
prune-on-restore step applies only when the `agent-engram` capability pack is
installed/active in this workspace (there may be bound context state to prune). When
`agent-engram` is NOT installed, prune-on-restore is a supported, non-degraded no-op:
skip directly from restore to resume (restore → resume, no prune/gate step) — a
backlogit-only installation is never forced to halt at pruning, because a package with
no engram pack has no engram-bound state to summarize in the first place. This static
configuration fact (`agent-engram` not installed) is distinct from the runtime-degradation
cases in point 4 below: `backlogit`'s `state_dump` (and `docs/memory/`) is the
authoritative checkpoint substrate and `agent-engram` is an optional context source, so
whenever `agent-engram` is unreachable at restore time (whether at startup or
mid-session), the owning agent logs `ENGRAM_DEGRADED` / `TOOL_DEGRADED: agent-engram`
and performs bounded checkpoint-only summarization.

1. **Bounded read-select-summarize on restore**: the owner sequence is
   restore → prune/gate → resume, never restore → resume → prune. After the operator
   explicitly confirms and the checkpoint's `state_dump` is loaded (restore), but BEFORE
   execution resumes, read the restored `state_dump` and any bound engram state, then
   produce a bounded summary of that state rather than replaying the full
   action-observation history verbatim. Prune-on-restore drops ONLY superseded
   action-observation history — turns and tool traces that have already been synthesized
   into the recorded state and are no longer needed to continue the work. Only after this
   prune/gate step completes (or is explicitly not needed, per the Applicability note
   above) does the owning agent resume execution from the recorded phase.
2. **Prune allowlist (never prune)**: the following are NEVER pruned, regardless of how old
   or verbose the surrounding history is:
   * the active-shipment / active-task cursor (the single-active resumption point),
   * the unresolved-checkpoint pointer itself (the checkpoint being resumed),
   * recorded gate verdicts (quality gates, review verdicts, CI/PR gate outcomes).
   These three classes of state are safety-critical to resuming correctly and must survive
   pruning intact.
3. **Ties to the existing context-efficiency / P-020 substrate**: prune-on-restore is a
   restore-time application of the same context-efficiency discipline used elsewhere in the
   harness (session memory checkpoints, `compact-context`, P-020 compaction). It does not
   invent a separate pruning engine, schema, or storage surface.
4. **Graceful `agent-engram` degradation at restore (`backlogit` authoritative)**:
   `backlogit`'s `state_dump` (and `docs/memory/`) is the authoritative checkpoint
   substrate and `agent-engram` is an optional context source. Whenever `agent-engram`
   is unreachable at restore time — whether already `ENGRAM_DEGRADED` at startup OR
   becoming unreachable mid-session after an earlier `ENGRAM_OK: workspace bound` — log
   `ENGRAM_DEGRADED: skipping engram prune on restore; summarizing checkpoint state_dump only`
   (or `TOOL_DEGRADED: agent-engram`), apply bounded read-select-summarize directly over
   the restored `backlogit` `state_dump` and `docs/memory/` while preserving the Prune
   allowlist (active cursor, unresolved-checkpoint pointer, and recorded gate verdicts),
   and proceed to resume. Do not attempt to prune unavailable Engram state or replay the
   full action-observation history, and do not fail closed merely because `agent-engram`
   is unreachable. Fail-closed operator handoff is reserved strictly for when `backlogit`
   itself or the checkpoint `state_dump` is unreachable, unreadable, or malformed:
   without a readable, valid, explicitly selected checkpoint there is no restore or resume.
   These cases preserve P-012 and are distinct from the supported backlogit-only no-prune
   path when `agent-engram` is absent.
5. **No unresolved placeholders**: any workspace-specific customization point in this section
   resolves fully at install time — installed output must never retain an unresolved template
   variable placeholder — and the protocol stays technology-agnostic (no provider or binary
   hardcoding).

## Lifecycle Hygiene Protocol

When lifecycle and maintenance operations are supported:

1. Use `archive_item` to move completed or abandoned artifacts to the archive. Include `commit_sha` when archiving work that has a final commit for traceability.
2. Use `adopt_item` to re-parent orphaned tasks under the correct feature when hierarchy errors are detected.
3. Run `doctor` periodically (at session start or after bulk edits) to detect orphaned artifacts and duplicate IDs. Use `fix_orphans: true` only when confident the detected orphans should be archived.
4. **Use `cleanup_checkpoints` to prune stale checkpoint files, but ONLY after every active checkpoint has reached ACTUAL resolution or an explicit separate archival/abandonment decision — a fail-closed operator handoff is NEITHER and does NOT satisfy this gate.** `cleanup_checkpoints` (retention-based) archives checkpoints that are either resolved OR merely older than the retention cutoff — including still-`active` records. A fail-closed operator handoff, by design, performs NO resolve and deliberately leaves the checkpoint `active`/unresolved so the recovery candidate is preserved for the next session; treating handoff as sufficient disposition would let `cleanup_checkpoints` archive that exact checkpoint immediately afterward purely for being old, erasing the unresolved state the handoff existed to protect. Require, for every checkpoint returned by the owner-scoped ZERO-CANDIDATE / EXPLICIT-OPERATOR-SELECTION enumeration, ONE of: (a) `status: resolved` via `resolve_checkpoint` after a confirmed successful resume, or (b) a separate, explicit, named operator decision to archive or abandon that specific checkpoint (distinct from, and never implied by, a fail-closed handoff) — BEFORE invoking `cleanup_checkpoints` against that same checkpoint population. A checkpoint left in the `active`/unresolved state by a fail-closed handoff MUST remain excluded from `cleanup_checkpoints` eligibility regardless of its age until one of these two explicit dispositions occurs. Override `retention_days` only when the default is inappropriate.
5. Treat hygiene findings as first-class maintenance signals — address orphans and duplicates promptly rather than allowing them to accumulate.

Generated by gsd | Template: backlogit.instructions.md.tmpl
