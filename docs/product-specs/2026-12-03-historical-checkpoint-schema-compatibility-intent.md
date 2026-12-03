---
title: "Product Spec - Historical Checkpoint Schema Compatibility Crystallized Intent"
description: "Crystallized operator intent (D1-D15), domain glossary, producer-repair attestation boundary, self-improvement compatibility rules, and runnable failure-first acceptance checks (AC1-AC9) for Option 1 (39B23187 + F6321F30)"
doc_type: spec
source: "docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md"
date: "2026-12-03"
created_at: "2026-12-03T19:03:23Z"
status: approved
source_stash_ids:
  - "39B23187"
  - "F6321F30"
companion_requirements_spec: "docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md"
source_research:
  - "docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md"
  - "internal/checkpoint/types.go"
  - "internal/checkpoint/decide.go"
  - "internal/checkpoint/scan.go"
  - "internal/checkpoint/create.go"
  - "internal/checkpoint/finalize.go"
  - "internal/checkpoint/inventory.go"
  - "internal/checkpoint/register.go"
  - "internal/cli/checkpoint.go"
  - "internal/session/lease.go"
  - "internal/ops/atomicwrite.go"
  - "internal/ops/reviewgovernance.go"
  - "internal/schemacontracts/schemacontracts.go"
  - "schemas/embed.go"
  - "schemas/checkpoint-producer-inventory.json"
scope: deep
handoff_status: ready_for_deliberation
dark_factory_ready: false
decision_ids:
  - "D1"
  - "D2"
  - "D3"
  - "D4"
  - "D5"
  - "D6"
  - "D7"
  - "D8"
  - "D9"
  - "D10"
  - "D11"
  - "D12"
  - "D13"
  - "D14"
  - "D15"
acceptance_check_ids:
  - "AC1"
  - "AC2"
  - "AC3"
  - "AC4"
  - "AC5"
  - "AC6"
  - "AC7"
  - "AC8"
  - "AC9"
---

# Historical Checkpoint Schema Compatibility — Crystallized Intent

`GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED` (`mode: interactive`, `handoff: spec`)

This specification records the operator-approved **Crystallized Intent Block** for **Option 1** — Stash `39B23187` (*Historical Checkpoint Schema Compatibility*) and Stash `F6321F30` (*STAGE-CHECKPOINT-SPEC-SOURCE-REFS*). It resolves the open architecture, CLI, schema-pinning, provenance, producer-attestation, and self-improvement questions deferred in companion requirements specification `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` (`R1`–`R20`), and is bidirectionally linked from that document so Stage deliberation, implementation planning, and Ship execution consume both specifications together as a single delivery contract.

## 1. Intent Summary

### Outcome

Enable GSD and every GSD-installed consumer workspace to deterministically classify, validate, and audit historical checkpoint records, `.disposition.json` quarantine sidecars, append-only compatibility amendments, and `backlogit`-attested self-repairs across AutoHarness and GSD releases — without mutating `backlogit`-owned checkpoint files from GSD, without relaxing fail-closed live recovery (`checkpoints/**`), without breaking GSD's `compound` / `evolve` / `tune-harness` self-improvement lifecycle, and while handing off a concrete companion product specification for upstream `backlogit` repair-attestation support.

### Boundaries

#### In Scope

* **Six-schema checkpoint catalog (`schemas/checkpoints/**`)**: Ship canonical versioned JSON Schemas and deterministic Go classifiers for `gsd-checkpoint-v1`, `gsd-checkpoint-v0` (`schema_version: 0`), `autoharness-checkpoint-legacy` (pre-V1 schema-less terminal records), `checkpoint-disposition-v1` (`.disposition.json`), `checkpoint-amendment-v1`, and `checkpoint-repair-attestation-v1`, embedded via `schemas/embed.go`, bundled in `gsd-assets.zip`, and additively pinned into `<workspace>/.gsd/schemas/checkpoints/` during `install`, `tune`, and `update`.
* **Type-first scanning & lossless read-time enum case-folding**: Classify files by record type before schema validation; exclude `.disposition.json` sidecars, amendments, and repair attestations from checkpoint `total`; and apply lossless ASCII lower-casing (`strings.EqualFold` / ASCII lower) to closed enum strings (`status`, `agent`, and sidecar disposition enums, e.g. `"SHIPPED"` -> `"shipped"`) on read/scan only.
* **Guarded CLI-only amendment authoring (`gsd checkpoint amend`)**: Provide `--preview` and `--apply` (`MCP: false`) targeting `<backlog_root>/archive/checkpoints/**` only, writing deterministic append-only overlays under `<backlog_root>/archive/checkpoint-amendments/` with auto-computed target raw-byte SHA-256, assumption provenance, idempotent re-apply, and explicit `--supersede` chaining.
* **`backlogit` producer-repair attestation verification + upstream handoff spec**: Deliberate and ship GSD's `checkpoint-repair-attestation-v1` schema and hash-chain Continuity Resolver (`pre_repair_sha256` -> `post_repair_sha256` emitted by producer `"backlogit"`) so `backlogit` self-repairs of prior buggy/newline-broken files never invalidate GSD amendments or sidecars, **and** author a companion product specification (`docs/product-specs/*-backlogit-checkpoint-repair-attestation-requirements.md`) to hand off the repair-writer requirements to the `backlogit` workspace (`softwaresalt/backlogit`).
* **Additive `gsd checkpoint scan` & explicit `strict_archive` gate**: Preserve top-level `valid`/`legacy`/`blocking` buckets for existing `gsd session` and startup callers while adding per-record `record_type` + `compatibility_state` (`LIVE_ACTIVE`, `LIVE_TERMINAL`, `ARCHIVED_VALID`, `ARCHIVED_AMENDED`, `ARCHIVED_UNRESOLVED`, `UNKNOWN_SCHEMA`) and dedicated `sidecars`, `amendments`, and `repairs` summaries. Keep `ARCHIVED_UNRESOLVED` and archived `UNKNOWN_SCHEMA` non-blocking by default (`exit 0`), blocking only when explicit `strict_archive` mode is requested, while live `checkpoints/**` anomalies and broken/conflicting/unattested hash mismatches (`R15`) always block (`exit 3`).
* **GSD-native provenance cleanup (`F6321F30`), raw-byte hygiene, and self-improvement-safe continuity tests**: Replace the 7 broken `source_research` paths in `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` with GSD-native repository paths; add `<backlog_root>/archive/checkpoint-amendments/` (and repair attestations) to `atomicwrite` (`ManagedTextUnmanaged`) and `reviewgovernance`; update `backlogit.instructions.md(.tmpl)` in lockstep; and restrict SHA-256 immutability assertions strictly to versioned `schemas/checkpoints/**` JSON Schema files (never freezing agent, skill, or instruction Markdown).

#### Out of Scope

* Direct rewriting, newline normalization, renaming, or deletion of `<backlog_root>/checkpoints/**` or `<backlog_root>/archive/checkpoints/**` files by `gsd` itself (`backlogit` owns its storage files).
* Implementing the `backlogit` CLI/engine repair-writer inside the `GSD` repository (delivered via the companion `backlogit` handoff product-spec for execution in `softwaresalt/backlogit`).
* Relaxing `gsd checkpoint create` (`OriginHarness`), which remains strictly V1 closed-namespace with canonical lowercase enums and mandatory non-empty `resume_hint`.
* Amending live checkpoints under `<backlog_root>/checkpoints/**` or projecting non-terminal (`active` / `queued`) compatibility states via amendments.
* Byte-pinning or substring-freezing agent, skill, or instruction Markdown in ways that obstruct `compound`, `compound-refresh`, `observe` -> `learn` -> `evolve`, or `tune-harness`.

### Constraints

* **CLI Workspace Containment (Constitution Principle IV)**: No test, build, or Stage/Ship step in `GSD` may read or mutate an external sibling checkout; consumer shapes (`schema_version: 0`, uppercase `"SHIPPED"`, schema-less AutoHarness records, `.disposition.json` pairs, torn JSON bytes, and repair chains) are verified via committed synthetic fixtures under `internal/checkpoint/testdata/`.
* **Downgrade & Rollback Safety**: Amendments live in `<backlog_root>/archive/checkpoint-amendments/` rather than inside `archive/checkpoints/` so an older `gsd` binary without type allowlisting never misclassifies amendment JSON files as malformed checkpoints.
* **MCP Projection Parity**: `.mcp.json`'s `gsd` tools list (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`) must remain in exact bijection with `ops.DefaultRegistry().ProjectionAllowlist()`; `gsd checkpoint amend` registers with `MCP: false`.
* **Self-Improvement Compatibility**: GSD's continuous-learning loop (`compound` -> `docs/compound/**`, `observe` -> `learn` -> `evolve` -> `learned-*` instructions/skills, `gsd review graduate`, and `tune-harness` non-destructive drift merges) must remain fully operational. Schema SHA-256 immutability tests cover only `schemas/checkpoints/**/*.schema.json` data contracts, while doc/instruction tests check only structural token presence.
* **P-021 C6 Deliberation Gate**: Because `F6321F30` is a `DEFERRED SCOPE EXPANSION` (`Requires deliberation: yes`) and `D8`/`D9` introduce the cross-tool `checkpoint-repair-attestation-v1` schema, Stage MUST produce a unified deliberation artifact (`-DL`) covering `39B23187` + `F6321F30` + `D1`–`D15` before `impl-plan` and `harvest`.

### Context

* Stash `39B23187` names `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` as its `COMPANION DOC`. That companion requirements specification now links directly to this intent specification in both its YAML frontmatter (`companion_intent_spec`) and its `## Handoff` section, ensuring Stage and Ship include both specifications and all `D1`–`D15` / `AC1`–`AC9` requirements in Option 1 delivery.
* In GSD's own repository today, `gsd checkpoint scan --json` reports `total: 168, valid: 168, legacy: 0, blocking: 0` (all `schema_version: 1`: `156 resolved`, `12 abandoned`), whereas upgraded consumer workspaces contain historical `schema_version: 0`, schema-less AutoHarness records, uppercase `"SHIPPED"` statuses, torn JSON files, and `.disposition.json` quarantine sidecars.

## 2. Settled Design-Tree Decisions (`D1..D15`)

| ID | Question | Decision | Source | Rationale |
|---|---|---|---|---|
| `D1` | Which historical schema families ship in v1, and how are uppercase legacy enum values like `"SHIPPED"` handled? | Ship canonical JSON Schemas + deterministic Go classifiers under `schemas/checkpoints/` for `gsd-checkpoint-v1`, `gsd-checkpoint-v0`, `autoharness-checkpoint-legacy`, `checkpoint-disposition-v1`, and `checkpoint-amendment-v1` (plus `checkpoint-repair-attestation-v1` per `D9`), and treat pure ASCII case differences on closed enums (e.g. `"SHIPPED"` -> `"shipped"`) as lossless mechanical equivalence requiring no amendment. | `operator` | Pure case conversion is a deterministic comparison rule with zero value substitution or semantic guessing, eliminating unnecessary amendments on historical case variants. |
| `D2` | Should Option 1 ship an amendment CLI, and where are amendments stored? | Ship guarded `gsd checkpoint amend` (`--preview` and `--apply`, requiring `--target`, `--actor`, `--reason`, and `--assumption`, auto-computing target `sha256`) writing append-only files to `<backlog_root>/archive/checkpoint-amendments/`, while recognizing `.disposition.json` sidecars in-place under `archive/checkpoints/`. | `operator` | Keeps `archive/checkpoints/` byte-untouched (`R10`) and prevents older `gsd` binaries from misclassifying amendment JSON files as malformed checkpoints on rollback. |
| `D3` | Should `gsd checkpoint scan --json` replace or additively extend the existing 3-bucket `Report` contract? | Extend `scan --json` additively: retain top-level `valid`, `legacy`, and `blocking` for startup/`gsd session` compatibility; exclude sidecars, amendments, and repair attestations from checkpoint `total` into dedicated report sections; add per-record `record_type` and `compatibility_state`; and make `ARCHIVED_UNRESOLVED` and archived `UNKNOWN_SCHEMA` non-blocking by default (`exit 0`), blocking only under `--strict-archive` while live `checkpoints/**` issues and `R15` integrity failures always exit `3`. | `operator` | Preserves backward compatibility with `internal/session/lease.go` and startup callers while stopping archived history and sidecars from falsely halting new sessions (`R17`–`R19`). |
| `D4` | How are schemas pinned in consumer workspaces, and how is `F6321F30` provenance handled? | Embed `schemas/checkpoints/**` in `gsd` + `gsd-assets.zip` and materialize an additive-only pinned `.gsd/schemas/checkpoints/` copy on `install`/`tune`/`update`. Treat operator-added specs and stash entries in GSD as **GSD-native provenance**: resolve `F6321F30` simply by replacing the 7 non-existent `source_research` paths in `2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` with GSD's real repo paths. | `operator` | Avoids overcomplicated external-workspace provenance ceremony while satisfying GSD's Category 7 cross-reference integrity gate (`R3`, `R20`). |
| `D5` | Does enum case-folding apply to `create` or only `read`/`scan`, and what distinguishes `autoharness-checkpoint-legacy` from `UNKNOWN_SCHEMA`? | Apply ASCII case-folding on closed enums (`status`, `agent`, and sidecar disposition enums) on **read/scan only** (`gsd checkpoint create` remains strict canonical lowercase). Classify a schema-less JSON object as `autoharness-checkpoint-legacy` iff it carries a recognized terminal `status` (post case-fold) and only known checkpoint/disposition keys; otherwise classify as `UNKNOWN_SCHEMA` (or `ARCHIVED_UNRESOLVED` if `status` is missing). | `operator` | Preserves strict canonical V1 authoring while preventing arbitrary schema-less JSON from being silently accepted (`R4`–`R6`). |
| `D6` | What may `gsd checkpoint amend` overlay, and how do repeated or updated amendments behave? | Restrict `gsd checkpoint amend` strictly to `<backlog_root>/archive/checkpoints/**` targets and terminal compatibility projections (`shipped`, `abandoned`, `resolved`). Emit one deterministic `<rel-path>.amendment.json` per target: identical re-application is an idempotent no-op, while differing overlay values fail closed unless `--supersede` records `supersedes_amendment_sha256`. | `operator` | Enforces `R14`–`R17`: live checkpoints can never be amended around fail-closed recovery, identical runs are idempotent, and conflicting overlays fail closed unless explicitly superseded with hash provenance. |
| `D7` | Should `gsd checkpoint amend` be exposed over MCP, how does MCP `checkpoint_scan` support strict mode, and how are amendment bytes protected? | Keep `gsd checkpoint amend` CLI-only (`MCP: false`); add optional `strict_archive: bool` (default `false`) to `checkpoint_scan` matching CLI `--strict-archive`; and register `archive/checkpoint-amendments/` (and repair attestations) in `atomicwrite` (`ManagedTextUnmanaged`) and `reviewgovernance`. | `operator` | Preserves `.mcp.json` projection parity, prevents unguarded MCP amendment writes, and stops newline conversion from invalidating SHA-256 digests across Windows and Linux. |
| `D8` | How are physically torn/unparseable JSON files in `archive/checkpoints/` handled, and can `backlogit` repair its own prior buggy files? | Key amendments and `.disposition.json` sidecars to the target's **raw-byte SHA-256** prior to JSON parsing so attested torn files in `archive/checkpoints/` resolve to `ARCHIVED_AMENDED` or `ARCHIVED_UNRESOLVED` (non-blocking by default). Additionally, allow `backlogit` (as owning storage tool) to repair malformed/newline-broken files created by buggy prior `backlogit` versions via an explicit hash-transition attestation, backed by a companion product-spec handoff to `backlogit`. | `operator` | Honors tool data ownership: GSD stays read-only on `backlogit` files, while `backlogit` can repair its own historical defects without breaking GSD hash verification. |
| `D9` | What is the Option 1 delivery boundary between GSD and `backlogit` for producer-repair attestations? | Stage deliberates the `checkpoint-repair-attestation-v1` contract; Option 1 implements **GSD's schema + hash-chain Continuity Resolver** (`pre_repair_sha256` -> `post_repair_sha256` verified for producer `"backlogit"`, rejecting unattested byte changes) **and** delivers a companion handoff product-spec in `docs/product-specs/` for the `backlogit` workspace (`softwaresalt/backlogit`) to implement the repair writer. | `operator` | Decouples GSD's Option 1 shipment from an upstream `backlogit` release cycle while guaranteeing lockstep contract alignment via a durable handoff product-spec. |
| `D10` | When does `strict_archive` block workflows? | Keep `strict_archive` **explicit opt-in only** (CLI `--strict-archive`, MCP `strict_archive: true`, or optional `.gsd/config.yaml` `checkpoints.strict_archive: true` defaulting to `false`) — never auto-enabled in default startup, `gsd session`, `pre-pr`, or `verify-workspace` unless configured. Corrupt, conflicting, or unattested hash-mismatched amendments/repairs (`R15`) always fail closed in all modes. | `operator` | Prevents GSD upgrades from unexpectedly breaking `pre-pr` or `verify-workspace` in consumer workspaces carrying historical unamended archives (`R18`). |
| `D11` | How do `R20` continuity tests and template updates avoid interfering with `compound` / `evolve` self-improvement? | Pin SHA-256 immutability **only** on versioned JSON Schema files (`schemas/checkpoints/**/*.schema.json`) and synthetic JSON fixture `compatibility_state` outcomes. Update `backlogit.instructions.md(.tmpl)` + `.gsd/harness-manifest.yaml` in lockstep using only lightweight structural-token checks — never hash-freezing or verbatim-pinning agent, skill, or instruction Markdown. | `operator` | Protects GSD's self-improving harness lifecycle (`compound` in `docs/compound/**`, `evolve` `learned-*` artifacts, `gsd review graduate`, and `tune-harness` merges) from brittle prose-lock test failures while strictly enforcing data-schema continuity (`R20`). |
| `D12` | How is this Crystallized Intent persisted and guaranteed to be included in Option 1 delivery? | Write this specification to `docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md` (`handoff: spec`) and add bidirectional frontmatter + `## Handoff` links in `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` (the `COMPANION DOC` already cited by Stash `39B23187`), stopping after crystallization without executing Option 1. | `operator` | Any Stage or Ship session reading Stash `39B23187` traverses directly from its `COMPANION DOC` into this crystallized intent specification, guaranteeing traceability and resumption fidelity. |
| `D13` | Where does `gsd session` couple to `checkpoint.Scan`? | `internal/session/lease.go` (`attestCheckpoint`) invokes `checkpoint.Scan(workspace)` and rejects session resume whenever `report.Blocking.Count > 0`. | `repo-fact` | Verified at `internal/session/lease.go`; confirms why `ARCHIVED_UNRESOLVED` must leave default `report.Blocking` while live `checkpoints/**` and `R15` integrity errors remain in `report.Blocking`. |
| `D14` | How does MCP tool registration constrain `checkpoint` operations? | `internal/checkpoint/register.go` registers operations on `ops.DefaultRegistry()`, whose `ProjectionAllowlist()` must match `.mcp.json` (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`). | `repo-fact` | Verified at `.mcp.json` and `internal/checkpoint/register.go`; confirms `checkpoint_amend` must set `MCP: false` while `checkpoint_scan` stays `MCP: true`. |
| `D15` | How does GSD prevent newline conversion from mutating archived checkpoint hashes? | `internal/ops/atomicwrite.go` and `internal/ops/atomicwrite_adapters.go` classify `/archive/checkpoints/`, `/.backlogit/checkpoints/`, and `/.backlog/checkpoints/` as `ManagedTextUnmanaged`. | `repo-fact` | Verified at `internal/ops/atomicwrite.go` and `internal/ops/atomicwrite_adapters.go`; confirms `/archive/checkpoint-amendments/` must join the same unmanaged byte-preserving path set. |

## 3. Domain Glossary

* **Checkpoint Schema Catalog**: The versioned set of JSON Schema definitions under `schemas/checkpoints/` embedded in `gsd`, distributed in `gsd-assets.zip`, and additively pinned into `<workspace>/.gsd/schemas/checkpoints/`.
* **Case-Fold Enum Equivalence**: Deterministic, read-only ASCII lower-casing applied to closed enum strings (`status`, `agent`, and disposition enums) when classifying existing/historical records, treating pure case differences (`"SHIPPED"` vs `"shipped"`) as identical without mutating files or requiring an amendment.
* **Record-Type Pre-Classification**: Classifying every file under checkpoint storage namespaces into `checkpoint`, `disposition_sidecar` (`*.disposition.json`), `amendment` (`*.amendment.json`), `repair_attestation` (`*.repair.json`), or `unknown_json` **before** selecting a schema validator.
* **Compatibility State**: The deterministic per-checkpoint result state emitted by `gsd checkpoint scan`: `LIVE_ACTIVE`, `LIVE_TERMINAL`, `ARCHIVED_VALID`, `ARCHIVED_AMENDED`, `ARCHIVED_UNRESOLVED`, or `UNKNOWN_SCHEMA`.
* **Append-Only Compatibility Amendment**: A read-time overlay artifact under `<backlog_root>/archive/checkpoint-amendments/` bound to an archived checkpoint's raw-byte SHA-256 (or attested repair chain) supplying terminal compatibility metadata and explicit assumption provenance without modifying archived bytes.
* **Producer-Repair Attestation (`checkpoint-repair-attestation-v1`)**: A `backlogit`-authored provenance artifact recording `producer: "backlogit"`, `producer_version`, `pre_repair_sha256`, `post_repair_sha256`, `repair_reason`, and `repaired_at_utc` when a newer `backlogit` version repairs malformed or newline-broken checkpoint bytes written by an older `backlogit` version, preserving GSD amendment/sidecar hash continuity.
* **Continuity Resolver**: The pure Go hash-chain verifier in `internal/checkpoint` that validates whether an amendment or sidecar referencing `pre_repair_sha256` connects cleanly through zero or more valid `checkpoint-repair-attestation-v1` links to the current file's `post_repair_sha256`.
* **Strict-Archive Audit Mode (`strict_archive`)**: An opt-in audit flag (`--strict-archive` on CLI, `strict_archive: true` on MCP `checkpoint_scan`, or `checkpoints.strict_archive: true` in `.gsd/config.yaml`) under which `ARCHIVED_UNRESOLVED` and archived `UNKNOWN_SCHEMA` records enter `blocking` (`exit 3`).
* **GSD-Native Operator Provenance**: The governance rule that any specification, stash entry, or plan intentionally placed into the GSD repository by the operator has GSD provenance and cites GSD-resolvable paths rather than external sibling workspace paths.

## 4. Runnable Objective Acceptance Checks (`AC1..AC9`)

Every acceptance check below names a concrete runnable command or assertion, its expected pre-implementation failure signal (`saw_red`), and its post-implementation pass condition (`green_after_red`).

* **AC1 — Type-Aware Scanning & `.disposition.json` Sidecar Separation (`R7`, `R8`, `D2`, `D3`)**
  * **Command**: `go test -count=1 -run TestScanSeparatesDispositionSidecarsAndAmendments ./internal/checkpoint/...`
  * **`saw_red`**: Against current `HEAD`, placing a valid `checkpoint-20260406-171334.json.disposition.json` fixture under `<backlog_root>/archive/checkpoints/` increments checkpoint `total` and fails `Scan` with `CHECKPOINT_RECORD_MALFORMED` (`missing status`), exiting `3` (or the test target does not yet exist).
  * **`green_after_red`**: `Scan` classifies `.disposition.json` as `record_type: "disposition_sidecar"` under `checkpoint-disposition-v1`, excludes it from checkpoint `total`, reports it in `sidecars`, and exits `0`.

* **AC2 — Historical Schema Catalog & Lossless Read-Time Enum Case-Folding (`R1`–`R6`, `D1`, `D5`)**
  * **Command**: `go test -count=1 -run TestHistoricalCatalogAndCaseFoldEquivalence ./internal/checkpoint/...`
  * **`saw_red`**: Against current `HEAD`, `{"schema_version":0,"status":"resolved","resume_hint":"ok"}` fails with `schema_version 0 is not understood (only 1)` and `{"schema_version":1,"status":"SHIPPED","resume_hint":"ok"}` fails with `unrecognized status "SHIPPED"` (`ClassQuarantined`, `Blocking: true`).
  * **`green_after_red`**: Historical reads resolve `schema_version: 0` via `gsd-checkpoint-v0`, resolve schema-less terminal checkpoint shapes via `autoharness-checkpoint-legacy`, fold `"SHIPPED"` -> `"shipped"` and `"SHIP"` -> `"ship"` without requiring an amendment, classify unrecognized schema-less JSON as `UNKNOWN_SCHEMA`, and keep `gsd checkpoint create` (`OriginHarness`) rejecting uppercase `"SHIPPED"` or `"SHIP"` at write time.

* **AC3 — Default Non-Blocking Archive vs. `--strict-archive` & `gsd session` Continuity (`R17`–`R19`, `D3`, `D10`, `D13`)**
  * **Command**: `go test -count=1 -run TestScanArchiveBlockingModesAndSessionAttestation ./internal/checkpoint/... ./internal/session/...`
  * **`saw_red`**: Against current `HEAD`, an unamended `archive/checkpoints/missing-status.json` causes `checkpoint.Scan` to return `Blocking.Count == 1` (`ExitCode() == 3`) and causes `session.Resume` (`attestCheckpoint`) to fail with `checkpoint scan contains blocking records`, while `gsd checkpoint scan --strict-archive` exits `2` (`unknown argument "--strict-archive"`).
  * **`green_after_red`**: With unamended `archive/checkpoints/missing-status.json` and clean `checkpoints/`, default `gsd checkpoint scan --json` (and MCP `checkpoint_scan` with default `strict_archive: false`) reports `compatibility_state: "ARCHIVED_UNRESOLVED"`, `blocking.count == 0`, exits `0`, and permits `gsd session` operations; passing `--strict-archive` (or `strict_archive: true` / config opt-in) exits `3` with the archived record in `blocking`; and any malformed or active-hintless record in live `checkpoints/` always exits `3` in both modes.

* **AC4 — Guarded CLI-Only `gsd checkpoint amend`, Idempotency, `--supersede` & `R15` Integrity (`R10`–`R16`, `D2`, `D6`, `D7`, `D14`)**
  * **Command**: `go test -count=1 -run TestCheckpointAmendLifecycleAndIntegrity ./internal/checkpoint/... ./internal/cli/...`
  * **`saw_red`**: Against current `HEAD`, `gsd checkpoint amend` fails with exit `2` (`unknown subcommand "amend"`).
  * **`green_after_red`**: `gsd checkpoint amend --preview` prints the proposed overlay without writing; `--apply` writes `<backlog_root>/archive/checkpoint-amendments/<rel>.amendment.json` leaving `<backlog_root>/archive/checkpoints/<rel>` byte-identical (verified by SHA-256) and transitions the record to `ARCHIVED_AMENDED`; re-running identical `--apply` is an idempotent exit-`0` no-op; differing overlay values without `--supersede` fail closed; targeting `checkpoints/**` or non-terminal status fails closed; tampering with target bytes without a valid repair attestation causes `scan` to exit `3` (`R15`); and `ops.DefaultRegistry().ProjectionAllowlist()` stays identical to `.mcp.json` (`MCP: false` on `amend`).

* **AC5 — Torn Archived JSON Raw-Byte Keying & `backlogit` Producer-Repair Continuity Resolver (`D8`, `D9`)**
  * **Command**: `go test -count=1 -run TestTornArchiveAndProducerRepairAttestationChain ./internal/checkpoint/...`
  * **`saw_red`**: Against current `HEAD`, a truncated JSON file in `archive/checkpoints/` fails `ParseBoundedJSON` into `Blocking` (`exit 3`) before any sidecar or raw-byte SHA-256 check, and no `checkpoint-repair-attestation-v1` resolver exists.
  * **`green_after_red`**: A truncated file in `archive/checkpoints/` attested by a `.disposition.json` sidecar or raw-byte SHA-256 amendment resolves to `ARCHIVED_UNRESOLVED` or `ARCHIVED_AMENDED` (`exit 0` by default); when a valid `checkpoint-repair-attestation-v1` record chains `pre_repair_sha256` -> `post_repair_sha256` with `producer: "backlogit"`, existing amendments/sidecars referencing `pre_repair_sha256` remain valid (`ARCHIVED_AMENDED` / `ARCHIVED_VALID`); and an unattested byte change or broken hash chain fails closed (`exit 3`).

* **AC6 — Companion `backlogit` Handoff Product-Spec Deliverable (`D8`, `D9`)**
  * **Command**: `go test -count=1 -run TestBacklogitRepairAttestationHandoffSpecContract ./internal/checkpoint/...`
  * **`saw_red`**: Against current `HEAD`, no `docs/product-specs/*-backlogit-checkpoint-repair-attestation-requirements.md` handoff specification exists.
  * **`green_after_red`**: Option 1 delivers a valid `doc_type: spec` document under `docs/product-specs/` defining the upstream `backlogit` checkpoint self-repair + `checkpoint-repair-attestation-v1` writer requirements, and a contract test verifies that every required field in `schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json` is documented in the handoff spec with zero unresolved broken references.

* **AC7 — Consumer Workspace Pinning & Self-Improvement-Safe Schema Continuity (`R3`, `R20`, `D4`, `D11`)**
  * **Command**: `go test -count=1 -run TestCheckpointCatalogPinningAndSchemaContinuity ./internal/deploy/... ./internal/schemacontracts/... ./internal/checkpoint/...`
  * **`saw_red`**: Against current `HEAD`, `schemas/checkpoints/` and `<workspace>/.gsd/schemas/checkpoints/` do not exist.
  * **`green_after_red`**: `install`/`tune`/`update` materialize `schemas/checkpoints/**` into `<workspace>/.gsd/schemas/checkpoints/` additively (never deleting prior schema versions on upgrade); `go test` pins SHA-256 digests of versioned `schemas/checkpoints/**/*.schema.json` files and golden-fixture `compatibility_state` outcomes; and no test hash-pins agent, skill, or instruction Markdown prose (verified by confirming `learned-*` overlays and `docs/compound/**` additions pass all checkpoint tests untouched).

* **AC8 — GSD-Native Provenance Resolution on Checkpoint Product Specs (`F6321F30`, `D4`, `D12`)**
  * **Command**: `python -c "import pathlib, yaml; root=pathlib.Path('.'); specs=list(root.glob('docs/product-specs/*checkpoint*.md')); assert len(specs)>=2; missing=[(str(s),p) for s in specs for p in (yaml.safe_load(s.read_text(encoding='utf-8').split('---',2)[1]).get('source_research') or []) if not (root/p).exists()]; assert not missing, missing"`
  * **`saw_red`**: Against current `HEAD`, running this command fails on all 7 non-existent `source_research` entries in `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`.
  * **`green_after_red`**: After Stage deliberates `F6321F30` and Option 1 replaces those 7 entries with GSD-native repository paths, the command exits `0` with `missing == []` across all checkpoint product specs.

* **AC9 — Instruction Template Parity, Raw-Byte Line-Endings & Workspace Verification (`D7`, `D11`, `D15`)**
  * **Command**: `.\.bin\gsd.exe verify-workspace --workspace . && .\.bin\gsd.exe gate line-endings --json && go test -count=1 ./internal/checkpoint/... ./internal/ops/... ./internal/verifyworkspace/...`
  * **`saw_red`**: Prior to updating paired templates/mirrors and `atomicwrite`/`reviewgovernance` path rules, `<backlog_root>/archive/checkpoint-amendments/x.amendment.json` is not classified as `ManagedTextUnmanaged` in `internal/ops/atomicwrite_test.go`, and `backlogit.instructions.md(.tmpl)` lacks the `ARCHIVED_AMENDED` / `ARCHIVED_UNRESOLVED` / `gsd checkpoint amend` contract.
  * **`green_after_red`**: `atomicwrite` and `reviewgovernance` treat `archive/checkpoint-amendments/` identically to `archive/checkpoints/`, `templates/instructions/backlogit.instructions.md.tmpl` and `.github/instructions/backlogit.instructions.md` (+ `.gsd/harness-manifest.yaml` checksums) match in lockstep, `gsd gate line-endings` reports 0 violations, and all targeted Go test suites pass.

## 5. Assumptions and Residual Open Questions

### Explicit Assumptions

* None (`0` unconfirmed `[ASSUMED]` product decisions; all 12 design-tree frontier branches `D1`–`D12` were explicitly confirmed and refined by the operator across Rounds 1–3, and `D13`–`D15` were verified directly against repository source code).

### Residual Open Questions

* **Blocking Questions**: **None (`0`)**.
* **Deferred to Stage `deliberate` (Non-Blocking Technical Design Inputs)**:
  1. **Exact JSON layout of `checkpoint-repair-attestation-v1` (`D8`/`D9`)**: Stage `deliberate` will lock the exact field-level schema (single append-only repair ledger vs. per-file `<target>.repair.json` array of `{pre_repair_sha256, post_repair_sha256, producer, producer_version, repair_kind, repair_reason, repaired_at_utc}` hops, plus whether optional `backlogit` `trust-anchor` signature properties are reserved in v1) so GSD's Continuity Resolver and the companion `backlogit` handoff product-spec share one identical schema.
  2. **Unified P-021 C6 Deliberation Record (`F6321F30` + `39B23187`)**: Stage `deliberate` will record the formal P-021 C6 disposition for `F6321F30` alongside the `39B23187` design decisions before `impl-plan` and `harvest`.

## 6. Stage Delivery Linkage

* **Upstream Stash Targets**: `39B23187` (`high`, `feature`) and `F6321F30` (`medium`, `task`, `DEFERRED SCOPE EXPANSION`).
* **Bidirectional Spec Pair**:
  * Requirements Baseline (`R1`–`R20`): `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`
  * Crystallized Intent (`D1`–`D15`, `AC1`–`AC9`): `docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md` (this file)
* **Required Stage Sequence When Invoked**: `deliberate` (covering `39B23187` + `F6321F30` + `checkpoint-repair-attestation-v1` schema) -> `impl-plan` (mapping every `R1`–`R20`, `D1`–`D15`, and `AC1`–`AC9` including the companion `backlogit` handoff product-spec task) -> `plan-harden` (if triggered) -> `plan-review` -> `harvest`.
