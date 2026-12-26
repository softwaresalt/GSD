# Changelog

## Unreleased

### Fixed

- **`start.ps1` no longer blocks file publication for the whole session
  (Windows):** its write-denying directory guards now close after startup
  creates and checks the runtime directories. While they stayed open, every
  rename into the workspace root, `.gsd`, `.gsd\runtime`, the temp directory and
  `.bin` failed with "being used by another process", which broke
  `gsd render-self` publication of the manifest and asset bundle. The
  delete-denying pins still last for the Copilot process. Restart the launcher to
  pick up the fix.

### Changed

- **Operation-substrate compatibility facades removed (Phase 2, Milestone 3):**
  all consumers now import `internal/safefs` and/or `internal/procexec`
  directly, and `internal/ops/safefs_compat.go` and
  `internal/ops/exec_compat.go` no longer exist. The behavior-preserving
  refactor retains `internal/ops` only for its operation-level contracts and
  services.

- **Operation-substrate facade migration batch 3a (Phase 2, Milestone 3):**
  `deploy`, `gates`, and `cli` now import `internal/safefs` and/or
  `internal/procexec` directly for every former compatibility-facade name.
  Files in these packages retain `internal/ops` only where they still consume
  non-facade operation APIs. The remaining facade consumers are `checkpoint`
  and `review`.

- **Operation-substrate facade migration batch 2 (Phase 2, Milestone 3):** the
  `detectors/par`, `detectors/art`, `detectors/doc`, `eval/benchmark`,
  `telemetry`, `gitops`, `session`, and `verifyworkspace` packages now use
  `internal/safefs` and/or `internal/procexec` directly for former facade names.
  Files that still consume operation contracts, registry APIs, capability-cache
  state, lifecycle recording, or verification policy retain `internal/ops` for
  those non-facade APIs. Remaining facade consumers are `checkpoint`, `cli`,
  `deploy`, `gates`, and `review`.

- **Facade-only operation consumers now import substrate owners directly (Phase 2, Milestone 3):** the
  `backlogexec`, `tokenomics`, `version`, `docsonlycheck`, `outputshape`, `bundle`, `reviewescape`, `testgraph`,
  `preprci`, `shipmentclose`, and `workflow` packages use `internal/safefs` and/or `internal/procexec` rather than
  `internal/ops`. The compatibility facades remain until all remaining facade consumers migrate.

- **Fixed-argv process executor extracted from `internal/ops` into `internal/procexec` (Phase 2, Milestone 3):**
  executable allowlisting, shell refusal, working-directory containment, environment and cancellation behavior,
  bounded output, and platform process-tree supervision now have a single lower-level owner. `internal/ops` keeps
  the verification runner, receipts, and sleep inhibition; existing `ops.X` callers remain source-compatible through
  `exec_compat.go`, with unchanged types and error identities. This behavior-preserving refactor does not change
  workflow policy, storage formats, receipts, or Backlogit semantics. See `docs/ARCHITECTURE.md`.

- **Filesystem substrate extracted from `internal/ops` into `internal/safefs` (Phase 2, Milestone 3):** workspace
  containment, bounded JSON reads, OS and shared file locks, managed-text atomic writes, and CAS writes (with their
  platform files, tests, and the frozen checkpoint corpus) now live in `internal/safefs`, which imports only the
  standard library, `x/sys`, and the leaf `internal/backlogroot`. `internal/ops` keeps operation contracts, the
  registry, MCP/CLI transport adapters, and subprocess execution, and exposes the moved API through a thin compatibility
  facade (`safefs_compat.go`) whose sentinel errors are the same values, so `errors.Is`/`errors.As` and every `ops.X`
  caller are unchanged. This is a behavior-preserving refactor with no change to storage formats, receipts, locking,
  CAS, containment, or Backlogit semantics. See `docs/ARCHITECTURE.md`.

- **`grill-me` skill renamed to `gsd-interview-me`:** the front-door Socratic intent-engineering skill is now
  `gsd-interview-me` (`templates/skills/gsd-interview-me/SKILL.md.tmpl` and `.github/skills/gsd-interview-me/SKILL.md`,
  emitting `GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED` while consumers continue accepting legacy
  `GRILL_ME_INTENT_CRYSTALLIZED`), updated across Stage routing, `brainstorm`, `deliberate`, `impl-plan`, `AGENTS.md`,
  `install-harness`, `.gsd/harness-manifest.yaml`, and documentation.

- **ART-02 soundness linter and ordered escalation chain (239-S / 232-F):** `gsd gate pre-review` now registers the
  ART-02 plan and work-item soundness linter (task width, backticked File Budget paths, exactly one
  `harness-surface:*` label, acceptance criteria, resolvable parent/dependency/reference links, dependency cycles and
  duplicate sibling titles). `gsd routing resolve --kind escalation` gains a repeatable `--unavailable` flag and the
  resolver gains an ordered `escalation.chain` (1 to 3 levels) with `ESCALATION_DEGRADED: chain-exhausted`,
  `AMBIGUOUS_ESCALATION_CONFIG` and `ROUTING_ESCALATION_CHAIN_INVALID`. The harness-config `1.4.0` schema adds
  `escalation.chain` and `unavailable_*`, `verify-workspace` validates the escalation configuration, and a contract
  test (`CheckEscalationChainDirectiveParity`) checks the escalation-chain directive parity of the
  escalation-protocol, Stage, Ship and workflow-policies artifacts (P-013.6); that parity check is not part of the
  `verify-workspace` report.

- **Cascade-close supervisor handshake, POSIX liveness and concurrency hardening (230-S / 223-F, CAP-A2):**
  `IsProcessAlive` is split per platform (`liveness_unix.go` probes with `Signal(0)` and treats `EPERM` as alive, which
  fixes every non-self PID reading as dead on Linux/macOS), and `EvaluateQuiescence` never treats an unverified
  cross-host lock owner as dead. `gsd shipment cascade-close --detach` now launches a real detached supervisor behind a
  bounded two-way pair-lock handoff and an `authorize.json` / `ack.json` / `exit.json` handshake with pre-spawn binary,
  argv, cwd and bounds verification, `--message` redaction and nonce-bound argv digests; a supervisor that never starts
  the engine rolls the evidence back to `pre_close` and reports `never_started` (exit 2, which `--detach` itself can now
  return; the shipment-reconcile skill routes it with a single retry). `--poll` no longer fabricates verdict or phase
  defaults, `--classify-only` and the mutating run take the pair lock before reading evidence and fail closed on a
  torn or symlinked lock, the ship subprocess runs in its own process group with a bounded `WaitDelay`, a corrupt or
  dual-homed linked deliberation forces `SAFE_CLOSE` before any mutation, an in-place edit of the shipment record is
  classified `indeterminate`, and `stderrSnippet` truncates on a UTF-8 rune boundary. `--confirm-owner-dead` and
  `--confirm-engine-stopped` are documented as strictly operator-only. The internal `--supervisor-run` and `--shim`
  entry points are not part of the supported CLI surface.

- **Track 8 substrate concurrency and hold hardening (224-S / 217-F):** review artifact bundles are streamed with
  bounded memory, queue and root hold scanning fails closed, and the review recorder serializes concurrent calls with a
  per-manifest OS-released lock whose contention surfaces as the typed `RECORDING_ACTIVE` refusal. The `internal/ops`
  exec, containment, atomic-write and recorder durability paths gain additional hardening, Stage gains the review MCP
  grants, and the Orchestrator's backlogit tool declaration is narrowed to the guarded enumerated tool list.
- **Guarded checkpoint producer path (172-F / 180-S, SHIP-22, 71200CBB):** checkpoints are now created only through
  `gsd checkpoint create (--state-dump-file <path> | --state-dump-json <json>)`, which validates a specific
  `resume_hint` and the closed V1 namespace strictly pre-write (mutually exclusive inputs, no public `--origin`,
  workspace-contained regular-file input, independent size/depth/string/collection bounds, fixed-argv delegation to the
  official backlogit create call) and writes nothing on any failure. `gsd checkpoint scan [--json]` (and the MCP
  `checkpoint_scan` operation) classify every historical record (`VALID`, `LEGACY_NO_SCHEMA_VERSION`, `QUARANTINED`) with
  the tokens `CHECKPOINT_LEGACY_HINTLESS_RESOLVED`, `CHECKPOINT_ACTIVE_HINTLESS` and `CHECKPOINT_RECORD_MALFORMED`, exit 3
  on a non-empty blocking set, and never rewrite a record. The Checkpoint Payload Contract, Stage and Ship (templates and
  installed mirrors), both backlog registries (`create_checkpoint` now maps to the guarded adapter), `.mcp.json` (the
  `backlogit` server grant is an enumerated list without raw `backlogit_create_checkpoint`; the `gsd` server projects
  `checkpoint_scan`) and the Ship/Stage tool declarations (`{{BACKLOG_TOOLS_GUARDED}}`) changed together in one
  activation commit. A typed producer inventory (`schemas/checkpoint-producer-inventory.json`) with bounded markers
  reconciles every producer surface.
- **Harvest review gate is fail-closed (180-F):** the previous ADVISORY-with-operator-authorization path in harvest is
  removed; an ADVISORY verdict now yields `HARVEST_REFUSED`. Harvest admission also validates the canonical manifest
  and cross-checks the roster entry for the latest attempt.

- **`graphtor-docs` capability pack renamed to `kbdb` (FCD7A8CB, 045-DL):** the external documentation-retrieval pack is
  now `kbdb` across the pack registry, JSON schemas, `schemacontracts`/`verifyworkspace`/`deploy`/`testgraph`, the
  `kbdb.instructions.md` overlay (template and installed mirror), foundation/agent/skill/prompt/startup-script
  templates and mirrors, `.gsd/` metadata, and active docs (`KBDB_*` variables, `.kbdb/` paths, `KBDB_OK` /
  `KBDB_UNAVAILABLE`). Legacy `graphtor-docs` / `graphtor_docs` entries stay tolerated as non-blocking
  `legacy-*-capability-pack` warnings with `normalize-legacy-*-capability-packs` proposals, and
  `gsd install --packs graphtor-docs` selects `kbdb` with a `LEGACY_PACK_ALIAS` warning.
- **`.mcp.json` read-only kbdb posture (77052F07):** `kbdb` is launched through
  `bun scripts/graphtor-mcp-shim.cjs kbdb serve --read-only`; `start.ps1`/`start.sh` keep running `kbdb sync` first.
- **`scripts/convert-to-kbdb.ps1` hardening (AFB84344, C8C7198D, 9D61A77E):** shared workspace-root containment and
  ancestor symlink/junction rejection (`Assert-WorkspaceContainedPath`), both executable-name pairs
  (`graphtor-docs.exe`/`graphtor-docs` -> `kbdb.exe`/`kbdb`) in `.kbdb/bin`, the workspace root, and
  `target/{release,debug}`, anchored `.gitignore` rewrites (`/.graphtor/`, `.graphtor`), and `--read-only` plus
  portable shim-path preservation in MCP configs, with regression tests.

- **Hosted-review pattern learning (170-S / 162-F, SHIP-12):** the review skill gains Step 1.5 Review-Pattern
  Retrieval, a conditional Evidence Consistency Reviewer persona (10-point, branch-tree-only checklist), a bounded
  Post-Fix Delta Check (RC-9 to RC-12, not a review-fix cycle), and a Stage-run report-only analysis posture;
  pr-lifecycle gains Step 3c (threaded and suppressed finding inventory) and Step 6b (bounded compound-promotion
  checkpoint and five metrics); github-pr-automation section 1.3 requires suppressed-findings enumeration; Ship gains
  pattern-retrieval recording and a Stage-handback rule for Stage-owned data-currency gaps; harness manifest
  checksums and template/dogfood parity tests cover all of it.

- **Installed backlog-registry parity and drift guard (165-S / 157-F, SHIP-7):** verified
  `.gsd/backlog-registry.yaml` is byte-identical to the backlogit registry template (zero delta; 54
  operations, 23 features including `sizing: true`) with its manifest checksum coupled, and added
  `internal/verifyworkspace/backlog_registry_parity_test.go`, a fail-closed value-parity guard with a closed
  override allow-list. The `backlog-md` registry now uses the correct MCP launcher `bunx backlog.md mcp start`
  and explicitly declares `features.shipments: false` (keep-but-demote; limited capability surface).
  `stash_remove` is documented as deprecated in favor of `stash_archive`.

- **Template variable-resolution correctness (164-S / 156-F, SHIP-6):** the renderer gains two opt-in
  template constructs and no template output changes unless a template uses one. `{{OMIT_IF_UNCONFIGURED}}`
  drops a whole line whose quality-gate variable is unconfigured (so sentinel strings such as
  `# no fourth quality gate configured` no longer reach rendered prose; applied to `fix-ci`).
  `{{#TOOL_SCOPE <tool>}}...{{/TOOL_SCOPE}}` binds the generic `{{OP_*}}`/`{{STATUS_*}}`/`{{FIELD_*}}`
  tokens inside a block to the block's declared backlog tool instead of the active tool (applied to the
  `backlog-md` branches of `brainstorm`, `deliberate`, `spike`, `_stage` and `_ship`; the `brainstorm`
  branch now renders `To Do`). The accepted tool names are derived at check time from
  `templates/backlog/registries/*.registry.yaml` plus the schema-declared no-registry sentinel. An
  unbound, unknown, nested or malformed block makes `gsd verify-workspace` (and `gsd install`) report a
  new `render-error` blocker (fields `kind`, `path`, `artifact`, `message`) naming the file and line.
  See `docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md`.

- **Core harness consolidation and external-only capability packs (219-S / 212-F, 044-DL):** capability
  packs are now strictly the external-tool integrations `agent-engram`, `backlogit`, and `kbdb` (renamed from `graphtor-docs`).
  `browser-verification`, `continuous-learning`, `strict-safety`, `release-observability`, and
  `adversarial-review` are part of the core harness: their 5 core instruction files, the
  `adversarial-review` subagent, and all 14 remaining template skills install with every preset, and
  consumer templates (AGENTS, copilot-instructions, `runtime-verification`, `review`,
  `operational-closure`, `plan-harden`) activate them by surface or primitive condition. Legacy pack
  names are tolerated with `FOLDED_CORE_PACK` and tuned as non-blocking `legacy-*-capability-pack`
  drift. The install, tune, and discovery skills, docs, and manifest checksums are updated, and
  `TestStandardPresetNoCapabilityPacksCoreProtocolsActive` verifies a `standard` install with
  `capability_packs: []`.

### Added

- **First-class `grill-me` intent-engineering skill (228-S / 221-F, F59A6535):** the new core skill
  (`templates/skills/grill-me/SKILL.md.tmpl` and `.github/skills/grill-me/SKILL.md`) is synthesized from
  `mattpocock-eng-skills` (design-tree frontier rounds, recommendation-first `❓ Q#` / `➡️ Recommended` questions,
  fact-versus-decision separation), `atv-phoenix` (GROUND, ELICIT, CRYSTALLIZE with runnable `saw_red` ->
  `green_after_red` acceptance checks), and `atv-starterkit` (Phase 0 clarity gate with a non-blocking P-017
  `DARK_MODE_ACTIVE` `[ASSUMED]` fallback). It is wired into the Stage agent front-door routing, `brainstorm`,
  `deliberate`, `impl-plan`, `AGENTS.md`, and `install-harness`, registered in the harness manifest, and documented in
  `docs/primitives.md` and `docs/credits.md`.
- **Fail-closed harness verification gates (163-S / 155-F):** CI gains a fail-closed `markdownlint`
  job and the checked-in pre-push hook treats a missing markdownlint as a failure; the shared scope
  script `scripts/markdownlint-changed.{sh,ps1}` selects changed Markdown against the merge-base
  (excluding `.backlogit/`). The pre-push generator templates carry the same required-gate branch, and
  P-019 gains an additive required-gate carve-out (the general warn-and-skip rule stays; markdownlint is
  the only required gate). `gsd verify-workspace` gains a fail-closed `agent_skill_references` check that
  resolves every installed-agent skill reference to `INSTALLED`, `KNOWN_TEMPLATE` or `DANGLING` (only
  `DANGLING` fails, with file and line). The docs frontmatter guard now also detects silent space-hash
  truncation. Existing workspaces pick up the new hook text through tune-harness.
- **Stage and harvest producer declaration contract (218-S / 211-F):** the harvest skill and Stage agent
  (templates and installed mirrors) now require exactly one `harness-surface:harness-architect` or
  `harness-surface:none` label on every task at creation (mixed-budget tasks that touch production code
  declare `harness-surface:harness-architect`; features never carry one; a missing declaration is never
  defaulted), and Stage Step 5.5 runs a read-only `gsd harness resolve` preflight after shipment assembly
  with explicit `HARNESS_READY`, `UNRESOLVED` and `NO_HARNESS` handling. A new verifyworkspace contract
  test pins the clauses, the harvest template/mirror parity, the manifest checksums and queue-wide
  `HARNESS_READY` resolution. Existing workspaces pick the new text up through tune-harness.
- **Ship lifecycle Unit D (197-S / 191-F):** `gsd harness verdict --shipment ID --status INT
  --stdout-file PATH --stderr-file PATH` is the Ship-side validated-document consumer for a captured
  `gsd harness resolve --json` run. It accepts only one schema-valid (`harness-resolution` 1.0.0)
  UTF-8 JSON document with consistent shipment, state, reason, integer `exit_code` and process status
  and an empty stderr, printing `accepted <state> <reason_code> <exit_code>` (exit 0) or
  `resolver-not-observed <sub-code>` (exit 1; usage errors exit 2). The Ship agent (template and
  installed mirror) now runs a per-task pre-claim step T1 -> T2 -> T3 -> Claim (captures under the
  Git-ignored `.proof-scratch/harness-resolve/`) in place of the run-once harness preparation, and
  replaces session-start docs-memory restore with a Restore Contract (rules 1-4) that routes every
  restore through the recovery state machine. Structural and recovery-trace tests cover both surfaces.
- **Configurable P-011 carry-forward (210-F / 217-S):** the operator-owned `.gsd/carry-forward.yaml`
  (schema `carry-forward` 1.0.0) lists exact files and directory prefixes under `.gsd/` that the
  `pre_claim` `worktree_cleanliness` check carries onto the shipment branch instead of blocking. The
  backlog directory and the file's own path are built in. The set is read only from the committed
  `HEAD` copy and fails closed to the built-ins on a missing or invalid copy; the trust-bearing
  `.gsd/backlog-registry.yaml`, `.gsd/stage-worktree-marker.yaml`, and `.gsd/gates/` can never be
  configured. Install creates the file from `templates/foundation/carry-forward.yaml.tmpl` only when
  absent, tune never overwrites it, `verify-workspace` validates it (advisory
  `carry-forward-schema-invalid`), and Ship names every carried path and `carry_forward_source` in the
  isolated first-commit message (workflow-policies 1.40.0). Documented in `docs/gates-reference.md`.
  Warning: carry-forward only clears P-011 for `.gsd/config.yaml`; a `model_routing` edit still
  requires route pins, installed Stage/Ship mirrors, manifest checksums, and `config_hash` to ship
  together.

## 1.6.0 - 2026-10-23

### Added

- **Model route catalog, subagent site bindings, and harness-config schema `1.2.0` (208-F / 215-S):**
  `model_routing` gains two optional keys. `routes` is a catalog of named tier deltas (a required
  `tier` plus optional field overrides; never a parallel tier taxonomy) and `bindings` maps an
  installed subagent site (`agent:<id>`) to a catalog route or a bare tier, with optional per-field
  overrides. A subagent resolves under one of two never-mixed branches: unbound from its template
  default tier, bound from the binding's route only (the template default tier is never a
  field-level fallback). Explicit `TIER_<N>_*` `config.overrides` stay a render-time layer outside
  the resolver and win over a bound route. `verify-workspace` adds the `routing_catalog_integrity`,
  `routing_inert_keys`, `routing_unknown_keys`, `routing_anchor_alias_free`, and
  `subagent_route_drift` checks: an unknown site (`ROUTING_UNKNOWN_SITE`) or a binding on a managed
  agent whose template default tier cannot be established
  (`ROUTING_BINDING_UNRESOLVED_SITE`) fails, `routing_catalog_integrity` also fails closed with
  `ROUTING_SITE_REGISTRY_UNAVAILABLE` when non-empty `bindings` are declared and the site registry
  cannot be built (empty `bindings` never raise it), installed subagent frontmatter is drift-checked
  against the route the renderer writes only in workspaces that declare `bindings` (otherwise
  non-blocking `info`), and at `1.2.0` an unknown `model_routing` key or a YAML anchor, alias, or
  merge key fails (advisory below `1.2.0`). Tune proposes `refresh-route-frontmatter` updates and
  catalog extraction, proposal only. The P-013.5 policy gains a "Route catalog and site bindings"
  clause and fail-closed items (registry version-history 1.36.0). Migration: a `1.1.0` config stays
  valid and resolves identically (the `1.1.0` schema is retained unchanged); bump
  `schema_version` to `1.2.0` to use `routes` and `bindings` (see `docs/tuning-guide.md`, "Route
  Catalog and Site Bindings"). No routing value changes in this repository. Expected template
  drift in installed workspaces: workflow-policies (re-run tune-harness); a fresh install renders
  the config template at `1.2.0` with empty `routes` and `bindings` blocks.

- **`cascade-close` journaling, `--detach`/`--poll`, and `--recover` (211-F / 218-S):** the mutating
  `gsd shipment cascade-close` now writes a durable, Git-ignored output journal, so a wrapper killed
  mid-ship no longer loses the engine result. `--detach` hands the run to a detached supervisor behind an
  authorization barrier and returns exit `9` (or, if the supervised run already finished inside the acknowledgement
  window, that run's final exit code, routed as the mutating row); the read-only `--poll [--wait <s>]` reports a supervised run (exit `9`
  while running, its final exit code once ended, exit `7` with `recovery_available` when the supervisor is gone);
  `--caller-wait` (or `GSD_CALLER_WAIT_SECONDS`) makes an attached run exit `2` before anything runs when the
  caller would give up before `--timeout` + 600 s. `--recover [--dry-run]` (exit `10` on refusal) rebuilds an orphaned
  `invoking` evidence record, or rolls a never-started run back to `pre_close`, without invoking `backlogit` or
  touching a backlog artifact; recovered records carry an additive `recovery` block and the closure-evidence gate
  prints an advisory. Ship and `shipment-reconcile` now require `--detach` + `--poll` (or an attached run with a
  sufficient declared wait). See `docs/gates-reference.md`. Expected template drift in installed workspaces: the
  `_ship` agent, `shipment-reconcile` and `operational-closure` skills, and the `circuit-breaker` instruction.

- **`gsd routing resolve` (207-F / 214-S):** a read-only, fail-closed CLI that
  resolves a `stage`, `ship`, or `orchestrator` model route (or its escalation route) from
  `.gsd/config.yaml` to one JSON document, from the new pure
  `gsd.model_routing` resolver that `verify-workspace` now delegates to (outputs
  unchanged). `--kind escalation` applies to `stage` and `ship` only; `orchestrator` with
  `escalation` is unsupported and exits `2`. Exit `0` resolved, `1` resolved with a declared degradation, `2` unresolved or
  invalid configuration, including a YAML anchor, alias, or merge key under `model_routing`
  in a config declaring schema 1.2.0 (shared guard `model_routing_yaml`). No config key,
  schema, or routing value changes.
- **Claim-marker consumption contract (P-002.8, `marker_contract_version: 1`; 205-F / 212-S):**
  the workflow policy registry publishes the consumer contract for backlogit's
  `custom_fields.scheduler_baseline_claim` marker (producer
  `scheduler-baseline-marker/v1`), and Ship applies it in Step 3 (claim-assigned
  admission, `WAVE_NO_PROGRESS` / `WAVE_CLAIM_STATE_INDETERMINATE` halts, plus the narrow M4 operator-resumed exception) and Step 4.1
  (`WORK_STARTED: <S>` start record). It is gated by the new opt-in registry feature
  `features.scheduler_baseline_claim` (default `false`; no behavior change when off).
  Registry version-history 1.35.0. See `docs/claim-marker-consumption.md` for the
  operator opt-in and the operator-only `CONDITION_B_ATTESTED` follow-up. Expected
  template drift in installed workspaces: workflow-policies, `_ship` agent, and the
  backlogit registry template (re-run tune-harness).
- **`context_tier` on model routes and agent frontmatter (194-F / 200-S)**: every
  `model_routing` route (`tier1`/`tier2`/`tier3`, `orchestrator`, `stage`, `ship`,
  the legacy flat `escalation`, and nested `<role>.escalation`) and tier-routed
  agent frontmatter accept an optional `context_tier` (`default` |
  `long_context`), a provider-agnostic context-capacity class. It falls back per
  field like the other route fields and resolves to `default` when unset; a
  runtime that cannot honor a non-`default` tier records
  `ROUTING_DEGRADED: context_tier` and continues at the default context.
- **Fresh-install Ship route seed (194-F / 200-S)**: `install-harness` seeds a
  `model_routing.ship` route on a fresh install whose config has no `ship` key.
  An existing `ship` route is never overwritten.
- **Backlog CLI as a first-class peer of MCP (214-F / 221-S)**: the backlogit registry now
  declares `cli_command` for `poll_hook_events` (`backlogit hooks poll`), `ack_hook_events`
  (`backlogit hooks ack`), `append_comment`, `save_memory`, `add_to_shipment`, `stash_edit`,
  `stash_get`, `deliberate` and the metadata operations, each checked against the installed
  CLI. P-012 (workflow policy `1.38.0`) treats every declared MCP or CLI surface as an equal
  supported surface per operation and reports `TOOL_OK: {operation} via {mcp|cli}`,
  `TOOL_DEGRADED`, or `TOOL_UNAVAILABLE`. `log_telemetry` stays MCP-only and
  `dispose_shipment` stays unregistered until backlogit ships it. Expected template drift in
  installed workspaces: workflow-policies, the Stage/Ship/Orchestrator agents, the backlog
  instructions and the backlogit registry template (re-run tune-harness).
- **Verification-gated docs-only task route (216-F / 223-S, G3):** a task may take a
  `harness-verification-gated` route instead of `harness-ready` when it is documentation-only. The new offline,
  deterministic `gsd harness docs-only-check` (`--phase baseline` and `--phase completion`; schema
  `docs-only-check.schema.json`) records a start-SHA baseline and proves completion without running a shell.
  Ship, `harness-architect`, `build-feature`, harvest and Stage are amended; P-002 and P-004 are amended
  (workflow policy `1.39.0`); ambiguity fails closed. See `docs/gates-reference.md`. Expected template drift in
  installed workspaces: workflow-policies and the Stage/Ship agents and skills (re-run tune-harness).
- **Backlogit engine-line verification runbook (215-F / 222-S, engine line):**
  `docs/engine-line-verification.md` documents the probe a candidate backlogit engine line must pass before
  joining the verified cascade engine-semantics set. `1.11` stays the only verified line; `1.12` and any other
  line remain `UNVERIFIED` (SAFE_CLOSE) until the runbook probe passes, and pin tests lock the set.
- **Shipment-reconcile post-169-S hygiene (206-F / 213-S):** the `shipment-reconcile` skill keys its Safe-Close
  skip on shipment status using status placeholders rather than hard-coded values, halts on a refused
  move-to-done in Safe-Close step 4, carries the P-002.7 cross-references, and calibrates its timeout guidance.

### Changed

- **Capability-pack assertions and rendered content conditional on enabled packs (213-F / 220-S, G4):**
  `verify-workspace` no longer unconditionally requires `### agent-engram` in the remote-operator guidance of
  the foundation `copilot-instructions`, and the claim-ordering assertion is scoped to the backlogit pack, so a
  workspace without an optional pack no longer fails verification for that pack's content.
- **Agent-engram guidance names only registered tools (212-F / 219-S, G1):** the `agent-engram` instruction
  template, its installed mirror and the pinning test now direct graph traversal through the single registered
  `query_graph` tool (`operation` = `neighborhood`, `find_path`, or `transitive_closure`) instead of the
  unregistered `query_graph_neighborhood` helper and Cypher-style wording.
- **UTC mandatory for all recorded dates and times (204-F, shipment 211-S):**
  the output-timestamps instruction, the foundation copilot-instructions and AGENTS
  templates, and the compact-context skill state the UTC rule, and a new P7 contract
  test rejects offset-bearing ISO-8601 date-time literals (T-separated) in templates and manifest-recorded installed mirrors.
  Expected template drift in installed workspaces: output-timestamps,
  copilot-instructions, AGENTS, and compact-context (re-run tune-harness).

- **Stash-referenced companion-document carry-forward (203-F, stash FB6F9FE0):**
  the `pipeline-topology` `pre_claim` `worktree_cleanliness` check now treats a NEW
  file under `docs/` as carry-forward eligible (`CARRY_FORWARD_ELIGIBLE`) when its
  exact repo-relative path is a whole token in an active entry of the working-copy
  `stash.jsonl` of the resolved backlog root (path containment enforced; a
  missing, symlinked, non-regular, or malformed stash qualifies nothing). New `details` keys:
  `stash_referenced_paths` (present on every result that reads worktree status:
  `WORKTREE_CLEAN`, `CARRY_FORWARD_ELIGIBLE`, `WORKTREE_DIRTY`; absent on
  `WORKTREE_STATUS_UNAVAILABLE` and on a skipped check) and `stash_reference_warning`; the
    `CARRY_FORWARD_ELIGIBLE` and `WORKTREE_DIRTY` message wording changed. Policy
  P-011 is amended (registry version-history 1.34.0): the carry-forward set adds
  these documents (intake only: no triage, no scope change), Ship may commit
  mid-cycle stash intake as an isolated `chore(backlog): carry forward stash intake`
  commit, and Stage commits each entry's companion documents with the entry.
  Expected template drift in installed workspaces: `_ship.agent.md`,
  `_stage.agent.md`, and `workflow-policies.md` (re-run tune-harness).

- **Copilot review-body findings gate (201-F, stash 38D29192)**:
  `gsd gate copilot-review` now reads each Copilot review's `body` and the
  PR conversation comments. A completed Copilot review that carries threadless
  findings (`Previously missed`, `Suppressed comments`, or unanchored open findings)
  BLOCKS with the new verdict `UNDISPOSITIONED_BODY_FINDINGS` until a trusted PR
  comment (OWNER, MEMBER, or COLLABORATOR) carries
  `Copilot-Review-Body-Disposition: <review databaseId>`. The PASS set, exit codes,
  enforcement modes, `--max-wait`, and audited `--force` are unchanged. Previously
  such a review-body-only finding passed as `SATISFIED`. The `--json` output gains
  `undispositioned_body_finding_review_ids` and `advisory`. Rollout: an open PR that
  already handled body findings must post a disposition comment for each affected
  review before the gate passes; merged PRs are not re-checked. A truncated `comments(last:100)` page that still hides
  a required disposition is `DETECTION_AMBIGUOUS` (BLOCK), and the human message names the
  cause; the operator action is to post a fresh disposition comment per affected review so
  the marker sits in the newest 100 comments.

- **copilot-review gate decodes `gh` output as UTF-8 (208-S round 8):** the gate read `gh` output with the locale codec, so on a Windows default locale a review body containing a character whose UTF-8 bytes include a byte undefined in cp1252 (for example U+1D4B3) failed closed as `VERIFY_FAILED` on every such PR. Output is now captured as bytes and decoded as UTF-8. Malformed UTF-8 still BLOCKs.

- **Ship/Stage frontmatter bound to role variables (194-F / 200-S)**:
  `_ship.agent.md.tmpl` and `_stage.agent.md.tmpl` now render their
  `model_family` / `model_provider` / `reasoning_effort` / `context_tier` from the
  `SHIP_*` / `STAGE_*` role variables (falling back per field to tier2 / tier3).
  Output is unchanged for workspaces without a role route; a workspace with a
  `stage` or `ship` route sees its installed agent frontmatter change on the next
  re-render.
- **Config-authoritative route verification (194-F / 200-S)**:
  `gsd verify-workspace` resolves route precedence from the config
  (`config.overrides` > `config.model_routing` > manifest `variables_used`) and
  emits a `ROUTE_VARIABLE_STALE` warning when the manifest's recorded route
  variables disagree with the config. Remediate with a tune re-render. A
  `config.overrides` entry for a `*_CONTEXT_TIER` variable outside
  `default`/`long_context` (empty is allowed only for the raw
  `*_ESCALATION_CONTEXT_TIER` variables) fails the `context_tier_overrides`
  check and is never rendered.
- **Stricter Orchestrator directive check (194-F / 200-S)**: verify now requires
  `context_tier` and `ROUTING_DEGRADED: context_tier` inside both the Stage and
  Ship invocation-site windows of the installed `_orchestrator` agent. An
  `_orchestrator` installed by an earlier release **fails verification** until a
  tune re-render adopts the updated template.
- **harness-config schema 1.1.0 edited in place (194-F / 200-S, decision D-C5)**:
  the additive `context_tier` field was added to the existing 1.1.0 schema with
  no `schema_version` bump, so configs without it stay valid. A config written by
  this release that uses `context_tier` requires gsd at or above this
  release; earlier releases' strict 1.1.0 validation can reject it under the same
  `schema_version` identifier.
- **Ship `max_subagent_tier` (194-F / 200-S)**: the Ship agent template
  (`templates/agents/_ship.agent.md.tmpl`) now declares `max_subagent_tier: 3`
  (was `2`), matching the installed Ship mirror (operator ruling 5b). Every newly
  rendered Ship agent gets `3`; existing installs see expected template drift on
  the next tune.
- **Frontmatter conformity (193-F / 199-S)**: `gsd verify-workspace` now
  checks the YAML frontmatter of every agent (`*.agent.md` under `.github/agents/`
  and a configured `distribution.local_agents_dir`) and every skill root
  (`.github/skills/*/SKILL.md`) against the shared contract in
  `gsd.frontmatter_contract`, reported as
  `targeted_checks.frontmatter_conformity`. Verify now **fails closed** on managed
  agent and skill frontmatter nonconformity (manifest-rendered, community, and
  gsd-source artifacts — for example a bare `model:` key, a routing key on a
  skill, a missing skill `name:`, or a missing tier/route key on a tier-routed
  agent), whatever the artifact's checksum status. Workspace-authored and
  unknown-provenance files are advisory only: one `frontmatter-conformity` warning
  per file, never a failure. The remediation is a re-render (or community
  reinstall) of an unchanged managed file, or the emitted
  `frontmatter-conformity` migration proposal; every proposal other than
  `rerender` / `reinstall-community` requires operator review. A previously green
  install can therefore go red when a managed artifact is genuinely nonconformant.
- The agent and skill templates edited for this contract (18 skill templates gain
  `name:`, and the community `adr-generator` agent gains tier-routed keys) cause
  **expected template drift** in target workspaces on the next tune — for community
  templates this surfaces as `source_checksum` drift. Re-render to adopt the
  conformant templates.

### Removed

- **The `agent-intercom` capability pack (209-F / 216-S):** the pack, its overlay instruction
  (`agent-intercom.instructions.md`), its registry entry, its `agent_intercom` profile block, its
  verify assertions, and every remote-channel step woven through the agents, skills, policies, and
  foundation docs (heartbeat, progress broadcasts, auto-check approval routing, transmit and standby
  waits) are removed. Normative operator-visible events are retained as session-output summaries:
  the Dark Factory Visibility Protocol (the eight `DARK_MODE_*` and handoff events, plus the
  degraded-visibility halt rules) now lives in the P-017 section of the workflow policy,
  P-005/P-010/P-016/P-017 violations are reported in the session output, and clarification waits,
  operator-choice presentations, and destructive-action approval are channel-neutral. The constitution
  advances to `1.1.0` and the workflow policy registry to `1.37.0`. The telemetry `route_kind:
  "intercom"` vocabulary value stays, because published, versioned telemetry contracts still list it.
  Expected template drift in installed workspaces: the workflow-policies mirror (the P-017 Dark
  Factory Visibility Protocol; the required `dark_factory_visibility_contract` check fails
  verification on installs whose policy mirror lacks it) and the agent, skill, foundation, and
  constitution (`1.1.0`) mirrors drift until the operator re-runs tune-harness.
- **Schema contract bumps:** `workspace-profile` and `harness-manifest` advance to `1.1.0` and
  `harness-config` to `1.3.0`; each drops the pack from its pack enums, and the profile drops the
  `agent_intercom` property. The `0.9.0`, `1.0.0`, `1.1.0`, and `1.2.0` mirrors that were already
  published stay byte-identical, so a document pinned to a frozen version keeps validating against the
  contract it was written for.
- **Legacy tolerance:** an installed profile, manifest, or config that still lists the retired pack
  degrades to a non-blocking `removed-capability-pack` warning (independent of its pinned schema
  version) plus a `remove-retired-capability-pack` migration proposal instead of failing verification.
  `install-harness`, `workspace-discovery`, and `scripts/deploy-harness.{sh,ps1}` print
  `RETIRED_PACK: agent-intercom ignored` and continue when the pack is requested explicitly, instead of
  failing with `Unknown pack`; `all` never expands to the retired pack, and the wrappers now scaffold
  `.gsd/config.yaml` at the current config schema version (`1.3.0`) instead of `1.0.0`.
  `tune-harness` reports the retired capability pack as a drift category
  and offers a proposal-only cleanup (the orphan instruction file is deleted only when its checksum
  still matches the manifest). Expected template drift in installed workspaces: most agents, skills,
  instructions, and the foundation docs; re-run tune-harness.
- **Deferred-doc deletion:** `docs/deferred/agent-intercom-opt-in-nonmcp.md` and its `.patch` are
  deleted. The record stays in git history and PR #253 (shipment 101-S); the patch targeted files this
  removal deletes or rewrites and could no longer be applied.

## 1.5.0 - 2026-08-30

### Added

- Added an opt-in, disabled-by-default Copilot CLI output-compression experiment, with benchmark/evidence plumbing and a follow-up hardening pass for fail-safe passthrough and honest benchmark reporting. (088-F / 093-S; 089-F / 094-S)
- Added multi-model review-routing improvements, including anchor-review route defaults, plurality-confidence handling, and normalized reviewer persona install paths under `.github/agents/subagents/`. (091-F / 096-S)
- Added deterministic telemetry event journaling/execution epochs, plus backlogit telemetry evidence mapping onto the shared `ToolTelemetryEvent` / `ExecutionEpoch` contract with a distinct task-level `complexity` dimension. (084-F / 107-S; 108-F / 113-S)
- Added a structural-navigation benchmark suite with scenario corpus loading, isolated telemetry capture, correctness scoring, A/B delta reporting, and reproducibility controls. (085-F / 111-S)
- Added first-class task `size` and `complexity` planning metadata, with fail-closed validation and granularity-gate enforcement across Stage/harvest flows. (107-F / 112-S)
- Added `gsd gate pipeline-topology` in staged A/B/C rollout form, covering local lifecycle checks, hook/install integration, and remote CI backstop use, plus read-only DAG readiness / critical-path reporting. (109-F / 114-S; 109-F / 115-S; 109-F / 116-S; 110-F / 117-S)
- Added read-only shipment-record status diagnostics, operator-confirmed crash-resumption / prune-on-restore rules, and a deterministic `next_eligible` resumption advisory. (112-F / 118-S; 111-F / 119-S; 115-F / 123-S)
- Added a canonical CheckpointV1 payload contract for backlog checkpoints, including `schema_version: 1`, official write paths, required top-level resume metadata, and `context`-nested domain payloads. (130-F / 139-S)
- Added installation/restore of the policy registry plus the review-persona layer into generated workspaces, backed by end-to-end verification. (148-F / 156-S)
- Added a report-only pre-review detector SDK: detector registry/schema, applicability engine, DAG assembly, append-only reporting, `gsd gate pre-review`, and the first ART-01 detector. (149-F / 157-S)

### Changed

- The backlog storage-root contract is now `.backlog`-first (`BACKLOGIT_WORKSPACE_DIR` -> `.backlog` -> `.backlogit`) for new/default lookup, while existing `.backlogit` workspaces remain fully supported and are **not** expected to self-migrate. (126-F / 135-S; 129-F / 138-S)
- **F02FD596**: Added a nested per-role escalation hierarchy for P-013.6
  telemetry-driven auto-escalation. `model_routing.stage.escalation` and
  `model_routing.ship.escalation` now take precedence over the legacy flat
  `model_routing.escalation` (retained, DEPRECATED, for backward
  compatibility), which in turn falls back per-field to `model_routing.tier3`.
  Declaring both a non-empty legacy flat `escalation` and any nested
  `<role>.escalation` is AMBIGUOUS and fails closed at both the schema level
  (`harness-config.schema.json` / `harness-config/1.1.0.schema.json`) and the
  `verify_workspace` loader/verification layer (H2). The `ESCALATION_DEGRADED`
  same-route guard is now role-scoped: it compares the acting role's own
  resolved escalation tuple only against that same role's own resolved role
  route, never a different role's route (H3). A nested override missing some
  sub-fields falls back per-field to `tier3` only, never to the legacy flat
  route (H4). Updated `escalation-protocol.instructions.md` (template and
  installed mirror), `workflow-policies.md.tmpl` (P-013.6, changelog `1.18.0`),
  `_stage.agent.md.tmpl` / `_ship.agent.md.tmpl`, and
  `install-harness/SKILL.md`'s variable-resolution table accordingly.
- **F02FD596 schema-versioning fix (PR #316 Copilot review)**: The nested
  `stage.escalation`/`ship.escalation` properties and the model_routing-level
  ambiguity `not` constraint were initially added in place to the published
  `harness-config/1.0.0.schema.json` mirror, which made the "1.0.0" version
  identifier ambiguous (an old 1.0.0 validator would reject a document using
  the new nested override; the patched-in-place 1.0.0 validator would accept
  it) — forbidden by the versioned-contract discipline in
  `internal/schema_contracts.py`. Fixed by restoring
  `harness-config/1.0.0.schema.json` to its exact pre-F02FD596 bytes and
  publishing the nested-escalation additions under a new
  `harness-config/1.1.0.schema.json` mirror instead (mirroring the
  tool-telemetry-event v1.0->v1.1 precedent). `schema_contracts.py`'s
  `current_version`/`known_versions` for the `config` contract now track
  `1.1.0`; the root `schemas/harness-config.schema.json` and
  `templates/harness-config.yaml.tmpl`'s default `schema_version` both bumped
  to `1.1.0`; this repository's own dogfood `.gsd/config.yaml` bumped
  its `schema_version` to `1.1.0` accordingly (no escalation data values
  changed). A config declaring `schema_version: 1.0.0` continues to validate
  unmodified against the untouched, restored 1.0.0 contract; adopting nested
  per-role escalation requires declaring `schema_version: 1.1.0`.
- Renamed this repository's own dogfood Stage/tier3 model-routing assignment
  from `claude-opus-4.8` to `claude-opus-5` in `.gsd/config.yaml`,
  `_stage.agent.md`, `_orchestrator.agent.md` (and its template), and the
  illustrative examples in `install-harness/SKILL.md`,
  `harness-config.yaml.tmpl`, `getting-started.md`, and
  `orchestrator-model-routing-spec.md`. This is a dogfood configuration/
  documentation update only; the flat/legacy `claude-opus-4.8` string remains
  a valid, unrestricted `model_family` value for any workspace that chooses
  it — no schema enum or install default forces this specific family.
- **P-021**: Added a new "Bounded Fix-Cycle Scope Containment and Deferred
  Expansion Capture" policy to the workflow policy registry
  (`workflow-policies.md.tmpl`, Amendment Log `1.20.0`). C1 defines a narrow
  same-contract-surface scope test (with a worked discrimination drawn from
  `docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md`)
  that rejects "same file/function/PR/subsystem" or "related" as sufficient
  in-scope tests and resolves genuine ambiguity out of scope. C2 mandates a
  six-field capture payload (greppable `DEFERRED SCOPE EXPANSION` token,
  one-sentence expansion statement, C1-citing rationale, independently-judged
  PR-number/review-thread-ID/task/feature/shipment source refs with explicit
  `N/A` for unavailable identifiers, a `requires deliberation` flag, and
  kind/provisional priority) that is never conditional on a PR or thread
  existing. C3 requires bounded resolution of the in-scope finding, with the
  deferred-entry reference obligation conditional on actual review-thread
  availability — reply-then-resolve where a thread exists, residual-risk-record
  citation alone where none exists (pre-PR local review, build/CI findings) —
  plus a C3 symmetric guard that a same-surface completion must be fixed, not
  deferred. C4 makes the boundary unconditional: no authorization, including
  explicit operator authorization, expands the fix cycle that discovered the
  expansion in place; authorization can only open a separate forward work unit
  through the normal C2-capture-then-C6-deliberation intake path. C5 gives Ship
  a capture-only stash carve-out (create for capture only; no triage,
  prioritization, edit, harvest, deliberation, or discretionary removal/archival
  — while the existing manifest-derived post-merge source-stash retirement
  remains allowed). C6 requires every captured entry to route through Stage's
  `deliberate` skill before any planning. C7 is the violation action (P-005
  telemetry, `violation_policy: P-021`, halt). Relationship subsections tie
  P-021 to P-010 (the C5 carve-out is a narrow addition to Ship's existing Role
  Boundary), P-017 (preserved in full in dark factory mode), and P-018 (a
  threadless C3 discharge raises no P-018 obligation, since P-018 governs review
  threads only).
- Renamed the two dogfood pipeline agent definitions and their templates from
  dot-prefixed to underscore-prefixed filenames: the Stage and Ship agents now
  live at `_stage.agent.md` / `_ship.agent.md` (and `_stage.agent.md.tmpl` /
  `_ship.agent.md.tmpl`), with frontmatter `name` handles updated to `_Stage`
  and `_Ship`. Cross-references across docs, instructions, `.gitattributes`, the
  workspace profile, installer/tuner logic, tests, and the harness manifest were
  swept to the new names, and `.gitattributes` now pins both agent files to LF
  for portable checksums. `verify_workspace` retains the previous dot-prefixed
  filenames and handles as legacy migration aliases so existing installs upgrade
  cleanly.
- Removed the redundant per-agent `model_tier` frontmatter integer from all
  agent definitions (templates and installed instances). Config-driven agent
  model routing is unchanged: each agent's tier is bound by the `model_routing`
  map in `.gsd/config.yaml` and resolved at install time into its
  `model_family` / `model_provider` / `reasoning_effort` frontmatter, while
  `max_subagent_tier` continues to declare the delegation ceiling. P-013.1 and
  P-013.4 were reframed from "declared `model_tier`" to config-resolved tier,
  `verify-workspace` now validates only `max_subagent_tier`, and the doc-review
  frontmatter check recommends `max_subagent_tier` instead of `model_tier`.
- Reverted the Python supervisor architecture in favor of self-contained start scripts, superseding earlier Plan-1 supervisor/`gsd run`-style contract assumptions. (127-F / 136-S)
- Expanded operator-facing capability-pack documentation and runtime detection: Engram tool-surface guidance was corrected, capability-pack runtime availability became bounded/detectable, and cross-pack telemetry/evidence mapping was documented. (099-F / 104-S; 114-F / 122-S; 082-F / 120-S)
- `verify-workspace` now derives and composes template variables to match the install-harness contract, including role-aware routing values, shell-safe quoting for generated args, and fail-closed unresolved-variable behavior; the dogfood workspace now verifies at 0 unresolved / 0 blockers / 0 warnings. (142-F / 150-S)
- Introduced an explicit paired-edit maintenance contract for intentional template <-> dogfood divergence, so the allowed divergent pair set is pinned and verified rather than drifting silently. (137-F / 145-S)
- The cascade-close contract now matches real backlog behavior: pre-archived manifest members are handled explicitly, Ship derives an executable set that skips pre-archived superseded tasks, and the postcondition uses `allowed_ids` / `required_ids` semantics instead of raw manifest-equality assumptions. (132-F / 141-S; 139-F / 147-S; 147-F / 155-S)
- Compound/history documentation became stricter and clearer: `docs/compound` entries now require self-referential `source` semantics and standard docline fields, and the large P-020 history compaction pass repaired live status claims, dangling refs, operator-decision restoration, and supersession markers in historical docs. (140-F / 148-S; 146-F / 154-S; PR #411 / no shipment)

### Fixed

- Hardened the telemetry subsystem with idempotent disabled summaries, better provenance visibility, reusable JSONL scanning, Ship-lifecycle freshness coverage, and monotonic derived-size accounting. (092-F / 097-S)
- Fixed invocation-time model-routing enforcement and the escalation contract so verifier/template checks stay in sync, including the additive `resolved_escalation_route` payload field. (104-F / 108-S; 106-F / 110-S; PR #348 / no shipment)
- Fixed dark-factory multi-shipment sequencing and Ship claim integrity so queued-with-active-work anomalies fail closed instead of silently proceeding. (101-F / 105-S; 102-F / 106-S)
- Fixed the topology gate's predecessor logic and closure gating: the directional predecessor predicate no longer suppresses the target's own numeric fallback incorrectly, and releasability/closure completeness checks are enforced correctly. (131-F / 140-S; 109-F / 114-S; 109-F / 115-S)
- Fixed startup-script contract migration detection so `start.ps1` / `start.sh` are evaluated against the current thin-shim contract, ambiguous customized scripts surface for manual review, and preserved custom tails are summarized safely instead of being serialized raw into JSON reports. (125-F / 134-S)
- Fixed spike/docline and compound-frontmatter conformance end-to-end: valid spike `docline` nesting, restored workspace-wide docline lint traversal, required `source`/`doc_type` coverage in `docs/compound`, and stronger `source`-value validation. (128-F / 137-S; 138-F / 146-S; 136-F / 144-S; 140-F / 148-S; 146-F / 154-S)
- Removed accidentally committed root JSON outputs and added a tracked-root allowlist guard so stray `verify-workspace --format json` artifacts do not reappear in the repository root. (133-F / 142-S)
- Fixed Windows-local canonical test execution by containing destructive ambient `GIT_CONFIG_*` environment mutations; the supported Windows full-suite path now runs green, and a related topology `_run_git` failure path no longer launders infrastructure errors into misleading gate diagnoses. (144-F / 152-S)
- Hardened the circuit-breaker checkpoint format: an H1 heading now separates the frontmatter from the failure-chain body (fixing MD041), and the four free-form frontmatter values (`agent`, `skill`, `operation`, `identity`) are now prescribed as JSON string literals instead of naive double-quoting, fixing silent truncation and parse failures on embedded quotes, backslashes, colon-space, and space-hash. (150-F / 158-S)
- Refreshed a stale `harness-manifest.yaml` checksum for `workspace-discovery/SKILL.md` that had not been updated since the file's content last changed, which was causing `verify_workspace` to falsely report the file as user-modified. (150-F / 158-S)

### Deprecated

- The legacy flat `model_routing.escalation` key is retained only as a compatibility fallback; per-role `model_routing.stage.escalation` / `.ship.escalation` is the forward path. (113-F / 121-S)
- Legacy dot-prefixed Stage/Ship dogfood agent filenames/handles are compatibility aliases only; `_stage.agent.md`, `_ship.agent.md`, `_Stage`, and `_Ship` are the canonical names. (113-F / 121-S)
- Ship's post-merge source-stash retirement should now use stash-archive semantics; `backlogit_stash_remove` is no longer the prescribed cleanup route for that path. (137-F / 145-S)

## 1.4.11 - 2026-07-08

### Fixed

- Fixed new-artifact detection so the P-017 dark-factory trigger shim
  (`feature-flow-dark.prompt.md`) is never annotated `applicable: true` on
  primitive membership alone. Its documented install rule requires both
  Primitive 4 **and** P-017 opt-in, but applicability was derived solely from
  `primitives_installed`, so a workspace with Primitive 4 but no P-017 opt-in
  would have been offered the dark-mode shim as an auto-installable Growth
  artifact (a scope/policy over-reach given tune Step 4.2 installs
  `applicable: true` entries by default). Policy-gated prompts now carry a
  `requires_opt_in` annotation that forces `applicable: null` (operator-decides),
  and the tune-harness skill was updated to never auto-install an entry carrying
  `requires_opt_in` without explicit operator opt-in.

## 1.4.10 - 2026-07-08

### Added

- Added new-artifact (uninstalled template) detection to `verify-workspace`. The
  deterministic drift scan only re-hashed artifacts already recorded in the
  manifest, so templates newly added by a harness upgrade (for example new prompt
  variants) had no manifest entry and were invisible to tune's drift detection.
  The new `_scan_uninstalled_templates` scan diffs the `gsd_home`
  template catalog against installed artifacts — matching by manifest artifact
  path, manifest template source, community-template install path, and file
  presence on disk — and surfaces uninstalled templates as advisory
  `new-artifact` findings in `new_artifacts[]`. The scan is scoped conservatively
  to the prompt class (extensible) and annotates each prompt finding with its
  documented install rule and applicability against the installed primitive set.
  Findings are advisory and never fail verification.
- Documented the new-artifact flow in the tune-harness skill: `verify-workspace`
  now feeds `new_artifacts[]` into a new Step 1.3b (New Artifact Detection),
  categorizes them as Growth drift, and installs accepted, applicable entries in
  Step 4.2 (Generate New Artifacts).

## 1.4.9 - 2026-07-08

### Added

- Added a stable, filename-independent `id:` frontmatter field to the three
  pipeline agents (`_orchestrator`/`gsd/pipeline/orchestrator`,
  `.stage`/`gsd/pipeline/stage`, `.ship`/`gsd/pipeline/ship`) in
  both the templates and the installed mirrors, so an agent can be recognized as
  a pipeline agent even after an arbitrary rename.
- Added agent-identity migration detection to `verify-workspace`: it scans the
  agent directories and emits `contract: agent-identity` migration proposals when
  an installed pipeline agent drifted from its canonical filename or `name:`.
  Detection prefers the stable `id:` (survives arbitrary renames) and falls back
  to a legacy filename/`name:` alias registry (`orchestrator`/`dispatch`,
  `stage`, `ship`) for agents authored before the `id:` field existed. Elective
  and review/research agents are never proposed for renaming.
- Documented the agent-identity standardization workflow in the install-harness
  (Step 2.4) and tune-harness (Step 1.5b) skills, including the `id:`-preferred
  detection rules and the back-up / rename / cross-reference / manifest
  reconciliation procedure.

### Changed

- Restricted the globally distributed plugin agents to `auto-mergeinstall` and
  `auto-tune` only (explicit `.gsd/harness-manifest.yaml` `agents` array). The pipeline agents
  (`_orchestrator`, `.stage`, `.ship`) are local-only and are no longer eligible
  for global distribution.
- Stopped the startup scripts and the `setup-copilot-cli` / `setup-claude`
  helpers from copying the two global plugin agents into a workspace-local
  `.copilot`. Those agents are upgraded globally and must remain the versions
  used during an upgrade, not local installs. The startup script headers and the
  environment-setup guide were corrected accordingly.
- Updated the default model routing for new installs (tier2 →
  `claude-sonnet-5`, tier3 → `claude-opus-4.8`) and refreshed the illustrative
  model examples across the orchestrator agent template, harness-config
  template, harness-config schemas, and telemetry reference.

## 1.4.8 - 2026-07-08

### Added

- Added a tracked `templates/scripts/.env.local.tmpl` template that seeds a
  gitignored `.env.local` at the workspace root with a `workspaceFolder` anchor.
  It is generated only when absent, so per-developer secrets and machine-specific
  values survive re-installs and tunes.
- Added a parity `.env.local` loader to the bash startup script (`start.sh` and
  `start.sh.tmpl`) matching the PowerShell loader: each `KEY=VALUE` line is
  exported only when the variable is unset, one matching pair of surrounding
  quotes is stripped, and trailing whitespace is trimmed.
- Added a graphtor-docs-conditional `GRAPHTOR_EMBED_MODEL_DIR` entry to
  `.env.local` (via the `{{GRAPHTOR_ENV_BLOCK}}` variable), defaulting to
  `<workspace_root>/.graphtor/models/all-MiniLM-L6-v2` and overridable through the
  new `graphtor_docs.embed_model_dir` field in the harness-config and
  workspace-profile schemas.

### Changed

- Wired `.env.local` generation through the install-harness skill (new
  `{{WORKSPACE_ROOT}}` variable, only-if-absent generation, and gitignore
  negation that keeps the tracked `.tmpl` while ignoring the rendered file) and
  documented the workflow in the environment-setup guide.

## 1.4.7 - 2026-07-06

### Added

- Added deterministic validation gates for the gsd CLI, including the
  `lifecycle_hooks` configuration schema, gate diff discovery, glob matching,
  injection-safe subprocess execution, `gsd gate check`, correction
  reports, force-audit behavior, and gate policy tests.
- Added install-manifest gsd version recording and placeholder
  verification so installed workspaces can compare against the current
  gsd version.
- Added telemetry capture foundations with execution epochs, JSONL/SQLite sinks,
  capture CLI support, and documentation for the telemetry contract.
- Added evaluation-runner foundations, including model-matrix loading,
  frozen-state execution, deterministic reviewer-matrix diff grading,
  comparative baseline summaries, and `eval run` CLI wiring.
- Added shipment-closure safety hardening: P-015 single-artifact safe-close
  policy, shipment reconciliation updates, and Ship closure guidance to avoid
  backlogit shipment cascade side effects.
- Added manifest placeholder scan coverage for scalar fields such as
  `.gsd/harness-manifest.yaml` `gsd_version`.
- Added P-016 single-implementation-branch/worktree policy coverage across the
  foundation, Orchestrator, Stage, Ship, entrypoint prompts, verification, and
  closure surfaces.
- Added P-017 dark factory mode semantics, including explicit trigger phrases,
  bounded scope, local-review-first merge readiness, admin fallback rules,
  operator-visible telemetry, `/feature-flow-dark`, and verification coverage.
- Added output timestamp instructions and intercom progress timestamp weaving for
  long-running agent phases.
- Added `gsd gate check --json` `repeated_failure` metadata and
  `--no-count` advisory/manual gate-check mode for backlogit gate-broker
  integration.

### Changed

- Kept workspace MCP and local environment configuration out of tracked release
  artifacts, and updated startup behavior to preserve local environment values.
- Made the sequential single-PR-at-a-time workflow the explicit default.
- Removed deprecated per-agent `model_routing` frontmatter in favor of
  `model_tier` / `max_subagent_tier`, while preserving config-level
  `model_routing` tier bindings.
- Required a successful full local build before code-changing PRs are submitted
  or updated, and documented the non-applicability path for docs/backlog-only
  PRs.
- Documented the CI build-action scope decision for reducing unnecessary build
  runs on non-code changes.
- Recorded the reference-adoption evaluation spike and its follow-on guidance
  for future template curation work.

### Fixed

- Fixed eval CLI help-token handling so only a leading help token triggers usage
  output.
- Fixed unified-diff parsing for added lines whose content begins with `+++ `.
- Fixed dark-factory verification so policy-only installs do not trigger
  dark-mode checks unless the dark prompt artifact is installed.
- Normalized invalid `repeated_failure.action` values to `block` and made
  `--force` mutually exclusive with `--no-count` to avoid ambiguous gate
  counter behavior.

## 1.4.6 - 2026-06-24

### Changed

- Renamed the source-controlled workflow agents and their templates for sort
  priority and explicit identity: `orchestrator.agent.md` →
  `_orchestrator.agent.md` (`_Orchestrator`), `stage.agent.md` →
  `.stage.agent.md` (`.Stage`), and `ship.agent.md` → `.ship.agent.md`
  (`.Ship`). Updated the dogfood harness manifest, workspace profile, install
  guidance, verification logic, tests, and documentation to match the new
  filenames and frontmatter identities (PR #112).
- Added developer-friendly Orchestrator workflow entrypoints:
  `/feature-flow` for the standard sequential Stage → Ship lifecycle and
  `/feature-flow-parallel` for the pipelined preference path. The prompts,
  installer wiring, user-facing docs, and regression tests now treat them as
  aliases over the existing Orchestrator workflow rather than a separate
  pipeline (PR #113).
- Standardized on a tracked workspace-root `.mcp.json` as the canonical shared
  MCP configuration surface across agent IDEs. Removed tracked editor-specific
  `.vscode/mcp.json` and `.cursor/mcp.json`, made the shared config portable,
  and updated discovery/install/tuning guidance so editor-local MCP files are
  treated only as legacy compatibility fallbacks (PR #113).

## 1.4.5 - 2026-05-18

### Changed

- Clarified the stable Python CLI install path across README, getting-started
  docs, and CLI guidance so users switch from Git-URL or `uv tool` installs to
  the PyPI wheel with an explicit uninstall-then-reinstall migration step.
- Synchronized the packaged plugin manifests with the 1.4.5 Python distribution
  version so release metadata stays aligned across `pyproject.toml`,
  `.gsd/harness-manifest.yaml`, and `.gsd/harness-manifest.yaml`.

## 1.4.4 - 2026-05-17

### Changed

- Hardened the Copilot Review Merge Gate (P-014) across the full Ship pipeline:
  added defense-in-depth pre-merge verification (§1.9) to `ship.agent.md`,
  `pr-lifecycle/SKILL.md.tmpl`, and `workflow-policies.md.tmpl`. Every PR —
  including post-merge closure PRs — must pass the paginated GraphQL thread-
  resolution check against the current HEAD before merge is presented or
  executed (PR #90, shipment 036-S follow-up).
- Installed `github-pr-automation.instructions.md` with §1.9 pre-merge
  readiness gate and §1.10 post-merge closure PR Copilot surveillance protocol.
  Ship agents now enforce Copilot review freshness and zero-unresolved-thread
  requirements as a non-negotiable pre-merge step (PR #90).

### Fixed

- Corrected `035-S` archive frontmatter: status set to `shipped`, commit SHA
  aligned to the actual merge SHA (`38a6c77`). Reconciled post-merge closure
  artifacts from PR #89 follow-up (PR #91, shipment 036-S).
- Archived 036-S shipment artifacts and session memory; corrected
  `archived_from` queue paths in frontmatter (chore/036-S-post-merge-closure).

## 1.4.3 - 2026-05-17

### Added

- Added full capability-pack overlay weave for all three capability packs:
  `agent-engram`, `agent-intercom`, and `graphtor-docs`. Each pack is now
  woven coherently across Stage and Ship agent templates, the install-harness
  SKILL, and copilot-instructions. A partially-woven or isolated instruction
  file is no longer a valid overlay — all packs must touch every declared
  overlay target (PR #86, shipment 034-S).

### Changed

- Strengthened P-001 (single top-level release-unit completion): Ship execution
  is now blocked until the full post-merge release closure for the current
  shipment is complete. This closes the policy gap where a Ship session could
  begin before the previous release cycle was fully recorded and tagged
  (PR #86 commit 943c079).

- Fixed `binary_on_path` → `binary_path` field-name drift in
  `schemas/workspace-profile.schema.json`, `docs/capability-packs.md`, and
  `.gsd/workspace-profile.yaml` to match the canonical field name
  established in the workspace-discovery SKILL and emitted by actual
  workspace-profile output (039.007-T, stash 8FDEC777).

## 1.4.2 - 2026-05-17

### Added

- Added a PyPI-backed release pipeline: on every `v*` tag push, the release
  workflow builds a wheel and sdist, validates with twine, publishes to PyPI
  via OIDC Trusted Publisher, smoke-tests the published package, and creates
  or updates the GitHub Release. `uv tool install gsd` and
  `uv tool upgrade gsd` now resolve from PyPI rather than requiring a
  Git URL clone. The Git URL remains valid as an explicit snapshot or developer
  install path.

### Changed

- Packaged the already-merged PR #80 template and startup-script changes into the v1.4.2 release for downstream merge-install propagation.
- Preserved the intentional `start.ps1` / `templates/scripts/start.ps1.tmpl` launch flow, including Engram/backlogit startup, non-fatal GitHub token lookup, and `--remote` Copilot launch behavior.
- Added a defense-in-depth pre-merge Copilot review readiness gate across the GitHub PR automation instructions, Ship template, and PR lifecycle skill.

## 1.4.0 - 2026-05-11

### Added

- Added context-efficiency instruction template teaching agents tool result offloading, committed change eviction, and proactive compaction triggers (Primitive 1).
- Added role enforcement system for the two-agent Stage/Ship workflow: fail-closed pre-mutation self-check, Role Boundary tables in both agent templates, conditional weaving based on two-agent model detection, and verify_workspace assertions for role consistency.
- Added orchestrator elective agent routing: Auto-MergeInstall and Auto-Tune are now invocable as optional subagents from the Orchestrator with concurrency constraints and intercom events.
- Added compact-context intercom broadcasts for agent-intercom capability pack (Phase 1 start, Phase 2 candidates, Phase 4 completion).

### Changed

- Synchronized backlogit capability pack with full MCP surface (53/53 tools): added 23 missing operation mappings across stash management, semantic links, lifecycle, discovery/metadata, telemetry, deliberation, and maintenance categories.
- Synchronized agent-engram capability pack with full MCP surface (20/20 tools): added 8 missing tools including query_graph_neighborhood, observability/diagnostics tools, and documented resilience features.
- Updated install-harness to register context-efficiency instruction universally and role-enforcement instruction conditionally.

## 1.3.4 - 2026-04-27

### Added

- Added GitHub Copilot CLI plugin and self-hosted marketplace manifests so Copilot CLI users can install gsd through a registered marketplace and browse it from Copilot CLI.
- Added deterministic regression coverage that keeps `pyproject.toml`, `internal/__init__.py`, `.gsd/harness-manifest.yaml`, and `.gsd/harness-manifest.yaml` version fields in sync across release bumps.

### Changed

- Updated CLI help text to recommend the Copilot CLI plugin install path, deprecate `setup-copilot-cli`, and describe the CLI as both an agent path resolver and a user-facing setup and verification surface.
- Corrected marketplace metadata versioning so the published marketplace manifest matches the `1.3.4` package/plugin release.

### Documentation

- Updated README and environment setup guidance to document the recommended Copilot CLI plugin install flow and the optional marketplace registration flow.

## 1.3.2 - 2026-04-26

### Changed

- Added branch management guardrails to Ship agent template: Branch Retention (NON-NEGOTIABLE) directive in Step 5 prevents premature checkout of the default branch while a feature PR is pending; Post-Merge Branch Protocol (NON-NEGOTIABLE) in Step 6 requires all closure work on a dedicated `post-merge/{feature_slug}` branch with its own PR; Branch Management Rules section consolidates the constraints.
- Added branch retention and post-merge branch protocol to pr-lifecycle skill template: Step 5 now includes a NON-NEGOTIABLE branch retention directive; Step 6 explicitly prohibits working on the default branch after merge.
- Added `ship_branch_management` and `pr_lifecycle_branch_retention` foundation assertions to `verify-workspace` so installed harnesses are validated for the new branch management markers.

## 1.3.1 - 2026-04-26

### Changed

- Enforced deterministic step-sequence execution in the Stage agent template with a NON-NEGOTIABLE step sequence contract, forward pointers after harvest, mandatory shipment assembly language, and a pre-summary verification gate that halts if `shipment_id` is missing.
- Hardened Ship agent fallback path to recommend running Stage first when no shipment exists, rather than silently proceeding with direct assembly.
- Added `stage_shipment_determinism` foundation assertion to `verify-workspace` so installed harnesses are validated for the new determinism markers.
- Added three behavioral constraints to Stage prohibiting: skipping shipment assembly, handing off feature ID instead of shipment ID, and presenting summary before all steps complete.

## 1.3.0 - 2026-04-25

### Added

- Recognized legacy `0.9.0` schema contracts for harness config, workspace profile, and harness manifest, with explicit migration proposals instead of treating them as unknown contract failures.
- Added backlogit SQL schema and YAML frontmatter/tooling instruction templates so backlog-aware harnesses can use `backlogit_query_sql` and field-level tooling guidance deterministically.
- Added deterministic regression coverage for backlogit overlay docs, intercom review workflow ordering, foundation copilot guidance, and install/tune branch-safety guidance.

### Changed

- Expanded `verify-workspace` targeted checks and warning reporting so repeated compatibility drift is grouped into clearer summaries while preserving the underlying finding count.
- Updated install and tune workflow guidance to keep generated output on feature branches or as local uncommitted changes pending pull-request review, rather than recommending direct default-branch commit or push.
- Replaced heuristic backlogit stale-artifact cleanup with explicit source-artifact cleanup driven by stable backlogit metadata when the `backlogit` capability pack is enabled.

### Documentation

- Updated README, Getting Started, Tuning Guide, Capability Packs, and backlogit integration docs to match the current install/tune behavior, schema-contract handling, and backlogit overlay surface.
