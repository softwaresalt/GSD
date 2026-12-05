---
plan_id: "historical-checkpoint-schema-compatibility"
revision: 2
plan_revision: 2
title: "Historical Checkpoint Schema Compatibility, Guarded Amendments, Producer-Repair Continuity & Spec Provenance"
doc_type: "plan"
source: "docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md"
date: "2026-12-03"
created_at: "2026-12-03T19:58:00Z"
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
workflow_pr_mode: "combined"
stash_entries:
  - "39B23187"
  - "F6321F30"
compound_refs:
  - "docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md"
  - "docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md"
  - "docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
review_manifest: docs/reviews/2026-12-03-historical-checkpoint-schema-compatibility-plan-review.md
source_history:
  - "review attempt 1: PASS (plan revision 2) -\u003e docs/reviews/2026-12-03-historical-checkpoint-schema-compatibility-plan-review.md"
---

# Implementation Plan: Historical Checkpoint Schema Compatibility, Guarded Amendments, Producer-Repair Continuity & Spec Provenance

## Problem Frame

GSD currently validates every JSON file under `<backlog_root>/checkpoints/` and `<backlog_root>/archive/checkpoints/` against a single Go-native Checkpoint V1 struct (`internal/checkpoint/decide.go`, `supportedSchemaVersion = 1`). Upgraded consumer workspaces carrying pre-V1 (`schema_version: 0`), schema-less AutoHarness records, uppercase enum variants (`"SHIPPED"`), torn archived JSON files, or `.disposition.json` quarantine sidecars suffer false `CHECKPOINT_RECORD_MALFORMED` blocking failures (`exit 3`), which halt startup and `gsd session` resumption (`internal/session/lease.go` `attestCheckpoint`).

In addition, companion requirements specification `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` retains seven non-existent consumer-workspace `source_research` references captured under deferred scope expansion `F6321F30` (`STAGE-CHECKPOINT-SPEC-SOURCE-REFS`).

Governing input artifacts:

* Requirements baseline (`R1`–`R20`): `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`
* Crystallized intent (`D1`–`D15`, `AC1`–`AC9`): `docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md`
* Stage deliberation (`P-021 C6` + `checkpoint-repair-attestation-v1` + `harness-config` `1.7.0`): `docs/decisions/2026-12-03-historical-checkpoint-schema-compatibility-deliberation.md`

---

## Requirements Trace

| Requirement / Acceptance Check | Summary | Implementation Units |
|---|---|---|
| **R1–R6, D1, D5 / AC2** | Six-schema checkpoint catalog (`gsd-checkpoint-v1`, `gsd-checkpoint-v0`, `autoharness-checkpoint-legacy`, `checkpoint-disposition-v1`, `checkpoint-amendment-v1`, `checkpoint-repair-attestation-v1`), explicit schema selection without trial-and-error downgrade, deterministic schema-less legacy classifier, explicit `UNKNOWN_SCHEMA`, lossless read-time ASCII enum case-folding (`"SHIPPED"` -> `"shipped"`, `"SHIP"` -> `"ship"`), strict canonical lowercase preserved in `OriginHarness` (`create`) | `U1`, `U4`, `U7`, `U13` |
| **R7–R9, D2, D3 / AC1** | Record-type pre-classification before schema validation (`checkpoint`, `disposition_sidecar`, `amendment`, `repair_attestation`, `unknown_json`), `.disposition.json` excluded from checkpoint `total` and reported under `sidecars`, explicit namespace boundaries (`checkpoints/`, `archive/checkpoints/`, `archive/checkpoint-amendments/`, `archive/checkpoint-repairs/`) | `U1`, `U7`, `U9` |
| **R10–R16, D2, D6, D7, D14 / AC4** | Byte-immutable archived checkpoints & sidecars; guarded CLI-only `gsd checkpoint amend` (`MCP: false`, preserving `.mcp.json` bijection) supporting `--preview`, `--apply`, `--supersede`, archive-only target containment, terminal-only projection, auto-computed raw-byte SHA-256, idempotent re-apply, and fail-closed `R15` integrity verification | `U1`, `U5`, `U6`, `U8`, `U9`, `U10` |
| **D8, D9 / AC5, AC6** | Raw-byte SHA-256 keying prior to JSON parsing for torn archived JSON files; `checkpoint-repair-attestation-v1` schema + pure Go Continuity Resolver (`pre_repair_sha256` -> `post_repair_sha256` verified for `producer: "backlogit"`); companion upstream `backlogit` handoff product-spec (`docs/product-specs/2026-12-03-backlogit-checkpoint-repair-attestation-requirements.md`) with contract test | `U1`, `U5`, `U6`, `U8`, `U9`, `U12`, `U13` |
| **R17–R19, D3, D10, D13 / AC3** | Additive `Report` contract (`Valid`, `Legacy`, `ArchivedUnresolved`, `Blocking`, plus `Sidecars`, `Amendments`, `Repairs` summaries and per-record `record_type`, `schema_id`, `compatibility_state`); six explicit compatibility states (`LIVE_ACTIVE`, `LIVE_TERMINAL`, `ARCHIVED_VALID`, `ARCHIVED_AMENDED`, `ARCHIVED_UNRESOLVED`, `UNKNOWN_SCHEMA`); default non-blocking archive unresolved (`exit 0`) vs. opt-in `--strict-archive` / MCP `strict_archive: true` / `harness-config` `1.7.0` `checkpoints.strict_archive: true` (`exit 3`); live `checkpoints/**` and `R15` integrity failures always block (`exit 3`) and preserve `session.Resume` (`attestCheckpoint`) | `U2`, `U4`, `U7`, `U9`, `U10` |
| **R3, R20, D4, D11 / AC7, AC9** | Embed `schemas/checkpoints/**` in `schemas/embed.go` & `gsd-assets.zip`; additive workspace pinning to `<workspace>/.gsd/schemas/checkpoints/` on `install`/`update`/`tune` (never deleting prior versions); `atomicwrite` (`ManagedTextUnmanaged`) & `reviewgovernance` path hygiene; self-improvement-safe SHA-256 pinning strictly on `schemas/checkpoints/**/*.schema.json` + golden fixtures (never hash-pinning prose Markdown); lockstep `backlogit.instructions.md(.tmpl)`, `install-harness`/`tune-harness` skills, and `.gsd/harness-manifest.yaml` | `U4`, `U5`, `U6`, `U11`, `U13`, `U14` |
| **F6321F30, D4, D12 / AC8** | Replace the 7 non-existent consumer-workspace `source_research` references in `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` with verified GSD-native repository paths | `U3` |

---

## Implementation Units (`14` Width-Isolated Tasks Across `7` Topological Waves)

Every behavioral Go task (`U4`–`U11`) owns `2–3` files (`<= 3` under `ART-02`), carries `harness-surface:harness-architect`, uses `Cadence: per_task_full`, and leaves `go test ./...` green and hermetic at its commit boundary. Schema (`U1`, `U2`), documentation (`U3`, `U12`), test/fixture-only (`U13`), and template/mirror (`U14`) tasks carry `harness-surface:none` (with `batch-homogeneity:mechanical` on homogeneous multi-file batches). Zero tasks mix production Go code with JSON schemas, documentation, or template/mirror surfaces. No task owns or touches any `references/*` foreign submodule path. Each wave (`1`–`7`) is a strict topological parallel anti-chain.

### U1 (245.001-T): Publish six-schema checkpoint catalog under schemas/checkpoints/

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:none`
* **Size**: `M`
* **Complexity**: `low`
* **Batch Homogeneity**: `mechanical` (`batch-homogeneity:mechanical`)
* **Files affected** (6):
  * `schemas/checkpoints/gsd-checkpoint/1.0.0.schema.json`
  * `schemas/checkpoints/gsd-checkpoint/0.0.0.schema.json`
  * `schemas/checkpoints/autoharness-checkpoint-legacy/1.0.0.schema.json`
  * `schemas/checkpoints/checkpoint-disposition/1.0.0.schema.json`
  * `schemas/checkpoints/checkpoint-amendment/1.0.0.schema.json`
  * `schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json`
* **Changes**:
  * Author six canonical Draft-07 JSON Schema documents (`$schema: "http://json-schema.org/draft-07/schema#"`, stable `$id` under `https://softwaresalt.github.io/gsd/schemas/checkpoints/...`, `type: "object"`):
    1. `gsd-checkpoint/1.0.0.schema.json`: Closed V1 checkpoint payload (`schema_version: 1`, `agent`, `session_id`, `phase`, `status`, `created_at`, `updated_at`, `context`, `progress`, `resume_hint`; `additionalProperties: false`).
    2. `gsd-checkpoint/0.0.0.schema.json`: Historical V0 checkpoint payload (`schema_version: 0`, terminal/historical `status`, optional `agent`/`session_id`/`phase`/`created_at`/`updated_at`/`context`/`progress`/`resume_hint`, nullable optional fields).
    3. `autoharness-checkpoint-legacy/1.0.0.schema.json`: Pre-V1 schema-less AutoHarness terminal checkpoint (`status` required; no `schema_version`; known historical checkpoint/disposition keys only).
    4. `checkpoint-disposition/1.0.0.schema.json`: `.disposition.json` quarantine sidecar contract (`target_path`/`checkpoint_file`, `disposition`, `reason`, `actor`/`operator`, `timestamp`/`disposed_at_utc`, optional `original_sha256`/`sha256` 64-hex, optional `shipment_id`/`notes`).
    5. `checkpoint-amendment/1.0.0.schema.json`: Append-only overlay contract (`schema_id: "checkpoint-amendment"`, `schema_version: "1.0.0"`, `target_path` constrained to canonical `^archive/checkpoints/[^\x00-\x1f\\]+$` with no `..` segment or leading `/`, `target_sha256` 64-hex, `target_record_type`, `source_schema_id`, `target_compatibility_view`, `overlay` with terminal `status` (`shipped`|`abandoned`|`resolved`) and optional provenance fields, `assumptions` non-empty array (`minItems: 1`, `maxItems: 32`, item `maxLength: 1024`), `evidence` (`maxLength: 2048`), `actor` (`1..128`), `applied_at_utc` RFC 3339 `Z`, `reason` (`1..2048`), `note` (`maxLength: 2048`), optional `producer_generation` (`maxLength: 64`), optional `supersedes_amendment_sha256` 64-hex; `additionalProperties: false`).
    6. `checkpoint-repair-attestation/1.0.0.schema.json`: `backlogit` producer-repair attestation contract per Deliberation Decision 2 (`schema_id: "checkpoint-repair-attestation"`, `schema_version: "1.0.0"`, `target_path` constrained to canonical `^archive/checkpoints/[^\x00-\x1f\\]+$` with no `..` segment, `target_record_type`, non-empty ordered `hops[]` (`minItems: 1`, `maxItems: 64`) with `hop_index`, `producer: "backlogit"`, `producer_version` (`1..64`), `pre_repair_sha256` 64-hex, `post_repair_sha256` 64-hex, `repair_kind`, `repair_reason` (`1..2048`), `repaired_at_utc` RFC 3339 `Z`, optional `notes` (`maxLength: 2048`), optional `trust_anchor` closed object; `additionalProperties: false`).
* **Verification**:
  * `go test -count=1 ./internal/jsonschema/...` (`TestAllWorkspaceSchemasParseAndValidate` passes across all 6 new schemas) and `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations).

### U2 (245.002-T): Publish additive harness-config 1.7.0 schema for checkpoints.strict_archive

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:none`
* **Size**: `S`
* **Complexity**: `low`
* **Files affected** (2):
  * `schemas/harness-config/1.7.0.schema.json`
  * `schemas/harness-config.schema.json`
* **Changes**:
  * Publish new immutable snapshot `schemas/harness-config/1.7.0.schema.json` derived from `1.6.0.schema.json` with `$id` set to `.../1.7.0.schema.json`, `schema_version` `const: "1.7.0"`, and additive optional `checkpoints` object (`additionalProperties: false`, `properties: { strict_archive: { type: "boolean", default: false } }`). Leave `schemas/harness-config/1.6.0.schema.json` byte-untouched (`2026-08-30` compound learning).
  * Update the multi-version union schema `schemas/harness-config.schema.json`: add `"1.7.0"` to top-level `schema_version.enum` and existing `allOf` feature-version enums, widen `wave4Features` from `const: "1.6.0"` to `enum: ["1.6.0", "1.7.0"]`, add top-level `checkpoints` property definition, and add an `if`/`then` clause gating `checkpoints` to `schema_version: "1.7.0"` while keeping all `1.3.0`–`1.6.0` validations intact.
* **Verification**:
  * `go test -count=1 ./internal/jsonschema/... ./internal/schemacontracts/...` passes cleanly with zero edits to `1.6.0.schema.json`.

### U3 (245.003-T): Resolve GSD-native source_research provenance in 2026-11-30 checkpoint spec

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:none`
* **Size**: `XS`
* **Complexity**: `trivial`
* **Docs-Route Candidate**: yes (prose `.md` under `docs/` only, explicit owned path, no deny-list path)
* **Files affected** (1):
  * `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`
* **Changes**:
  * Fulfill deliberated stash `F6321F30` (`P-021 C6`, `D4`, `AC8`): replace the seven non-existent consumer-workspace `source_research` frontmatter entries (`docs/design-docs/checkpoint-administrative-disposition.md`, `docs/decisions/2026-09-06-...`, `docs/plans/2026-09-06-...`, `internal/events/checkpoint_*.go`, `.backlogit/archive/checkpoints/checkpoint-20260406-171334.json*`) with verified GSD-native repository paths (`docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md`, `internal/checkpoint/types.go`, `internal/checkpoint/decide.go`, `internal/checkpoint/scan.go`, `internal/checkpoint/create.go`, `internal/checkpoint/register.go`, `internal/cli/checkpoint.go`, `internal/session/lease.go`, `internal/ops/atomicwrite.go`, `schemas/embed.go`). Preserve all body requirements (`R1`–`R20`) and handoff markers intact.
* **Verification**:
  * Run `AC8` Python check (`saw_red` fails on 7 missing paths before edit; `green_after_red` exits `0` with `missing == []` across all `docs/product-specs/*checkpoint*.md` files).

### U4 (245.004-T): Embed schemas/checkpoints/ in schemas/embed.go and register harness-config 1.7.0 in internal/schemacontracts

* **Depends on**: `U1` (`245.001-T`), `U2` (`245.002-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `S`
* **Complexity**: `low`
* **Files affected** (3):
  * `schemas/embed.go`
  * `internal/schemacontracts/schemacontracts.go`
  * `internal/schemacontracts/schemacontracts_test.go`
* **Changes**:
  * In `schemas/embed.go`, embed `//go:embed checkpoints/*/*.schema.json` into `CheckpointSchemasFS embed.FS` and expose deterministic sorted helper `CheckpointSchemaPaths() ([]string, error)` so runtime scanning, amendment validation, and workspace pinning work with or without an unpacked source tree.
  * In `internal/schemacontracts/schemacontracts.go`, add `"1.7.0"` to `SchemaContracts["config"].KnownVersions`, add `SupportsCheckpointConfigSchemaVersion(version string) bool`, extend `SupportsEscalationChainSchemaVersion`, `SupportsWorkflowRefactorSchemaVersion`, and `SupportsWave4SchemaVersion` to include `"1.7.0"`, gate `checkpoints` to `"1.7.0"` in `CheckVersionGatedContractFeatures`, and treat `"1.7.0"` as `"current"` in `SummarizeSchemaContract`.
  * In `internal/schemacontracts/schemacontracts_test.go`, pin the SHA-256 digest of immutable `schemas/harness-config/1.6.0.schema.json` alongside `1.3.0`–`1.5.0`, add positive/negative validation tests for `1.7.0` (`checkpoints.strict_archive: true|false`, unknown key rejection, and `1.6.0` rejecting `checkpoints`), and verify `schemas.CheckpointSchemaPaths()` returns all 6 embedded checkpoint schemas.
* **Verification**:
  * `go test -count=1 ./schemas/... ./internal/schemacontracts/...` passes.

### U5 (245.005-T): Register archive/checkpoint-amendments/ and archive/checkpoint-repairs/ in internal/ops/atomicwrite

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `S`
* **Complexity**: `low`
* **Files affected** (3):
  * `internal/ops/atomicwrite.go`
  * `internal/ops/atomicwrite_adapters.go`
  * `internal/ops/atomicwrite_test.go`
* **Changes**:
  * Add `"/archive/checkpoint-amendments/"` and `"/archive/checkpoint-repairs/"` to ALL three `ManagedTextUnmanaged` path lists: `isUnmanagedSlashPath` and `PowerShellWriteManagedTextScript()` in `internal/ops/atomicwrite.go`, plus both Python and PowerShell adapter snippets in `internal/ops/atomicwrite_adapters.go`, so newline normalization never mutates raw amendment or repair-attestation bytes across custom `backlog_root` names (`D7`, `D15`, `AC9`).
  * Add table-driven assertions in `internal/ops/atomicwrite_test.go` confirming both `.backlogit/archive/checkpoint-amendments/x.amendment.json` and `.backlogit/archive/checkpoint-repairs/x.repair.json` (plus `.backlog/` variants and embedded script parity) classify as `ManagedTextUnmanaged`.
* **Verification**:
  * `go test -count=1 ./internal/ops/...` passes (`AC9` atomicwrite clause).

### U6 (245.006-T): Add archive/checkpoint-amendments/ and archive/checkpoint-repairs/ to Tier A exclusions in internal/ops/reviewgovernance

* **Depends on**: none
* **Cadence**: `per_task_full`
* **Wave**: `1`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `XS`
* **Complexity**: `low`
* **Files affected** (2):
  * `internal/ops/reviewgovernance.go`
  * `internal/ops/reviewgovernance_test.go`
* **Changes**:
  * Add `path.Join(backlogRoot, "archive", "checkpoint-amendments")` and `path.Join(backlogRoot, "archive", "checkpoint-repairs")` alongside `archive/checkpoints` in `internal/ops/reviewgovernance.go` so findings touching amendment or repair-attestation evidence files are never downgraded to Tier B prose (`D7`, `AC9`).
  * Add unit tests in `internal/ops/reviewgovernance_test.go` covering `.backlog/` and `.backlogit/` paths under both new directories.
* **Verification**:
  * `go test -count=1 ./internal/ops/...` passes.

### U7 (245.007-T): Implement historical schema catalog, type-first classification & read-time case-folding in internal/checkpoint

* **Depends on**: `U4` (`245.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `M`
* **Complexity**: `medium`
* **Files affected** (3):
  * `internal/checkpoint/types.go`
  * `internal/checkpoint/decide.go`
  * `internal/checkpoint/decide_test.go`
* **Changes**:
  * In `internal/checkpoint/types.go`, define typed enums and additive structures:
    * `RecordType`: `RecordTypeCheckpoint`, `RecordTypeDispositionSidecar`, `RecordTypeAmendment`, `RecordTypeRepairAttestation`, `RecordTypeUnknownJSON`.
    * `CompatibilityState`: `CompatLiveActive` (`LIVE_ACTIVE`), `CompatLiveTerminal` (`LIVE_TERMINAL`), `CompatArchivedValid` (`ARCHIVED_VALID`), `CompatArchivedAmended` (`ARCHIVED_AMENDED`), `CompatArchivedUnresolved` (`ARCHIVED_UNRESOLVED`), `CompatUnknownSchema` (`UNKNOWN_SCHEMA`).
    * `SchemaID` constants (`gsd-checkpoint-v1`, `gsd-checkpoint-v0`, `autoharness-checkpoint-legacy`, `checkpoint-disposition-v1`, `checkpoint-amendment-v1`, `checkpoint-repair-attestation-v1`, `unknown`).
    * Additive `TokenAmendmentIntegrityFailed`, `Outcome.SchemaID`, `Outcome.CompatibilityState`, `Outcome.NormalizedStatus`, `ScanOptions{StrictArchive bool}`, and summary structs `SidecarResult`, `AmendmentResult`, `RepairResult`.
  * In `internal/checkpoint/decide.go`:
    * Implement `ClassifyRecordType(relPath string) RecordType` (namespace- and suffix-aware: `.disposition.json`, `.amendment.json`, `.repair.json`, else `.json`; callers enforce live vs. archive namespace authority so archive-only record types inside live `checkpoints/**` always fail closed as `Blocking: true`, `R9`/`R17`).
    * Implement `foldASCIIEnum(s string) string` applied ONLY in `OriginHistorical` (`status`, `agent`, and sidecar disposition enums — e.g. `"SHIPPED"` -> `"shipped"`, `"SHIP"` -> `"ship"`). Keep `validateHarness` (`OriginHarness`) strictly canonical lowercase (`D5`).
    * Select historical schema by explicit `schema_version` without trial-and-error downgrade (`R4`):
      * `1` -> `gsd-checkpoint-v1`
      * `0` -> `gsd-checkpoint-v0` (all terminal `V0` records resolve strictly to `Class: ClassLegacyNoSchemaVersion` and `CompatibilityState: CompatArchivedValid`/`CompatLiveTerminal` — never `ClassValid`, matching Deliberation §4 and `session.Resume` `attestCheckpoint`; non-terminal `V0` blocks as `ClassQuarantined`/`TokenRecordMalformed`)
      * Any other integer (`2`, `-1`, etc.) -> keep `Token: TokenRecordMalformed` and `Class: ClassQuarantined`, carrying `UNKNOWN_SCHEMA` solely via additive `Outcome.CompatibilityState = CompatUnknownSchema` and `Outcome.SchemaID = SchemaUnknown` (`R6`, preserving `decide_test.go`, `scan_test.go`, and unowned `corpus_audit_test.go` greenness!).
    * For schema-less objects (`R5`, `D5`): classify as `autoharness-checkpoint-legacy` (`ClassLegacyNoSchemaVersion`) iff recognized terminal `status` (post ASCII case-fold) AND all keys belong to the known checkpoint/disposition key allowlist; otherwise keep `Token: TokenRecordMalformed` with `Outcome.CompatibilityState = CompatUnknownSchema` (or `CompatArchivedUnresolved` when missing `status` in archive context). Never manufacture `schema_version` into the record.
    * Sanitize historical error `Reason` strings (`INV-HC-4`): emit fixed bounded error descriptions without interpolating raw untrusted JSON values, duplicate key names, or raw decoder syntax snippets into `Outcome.Reason`.
    * Implement `ValidateDispositionSidecar(data []byte)` validating `.disposition.json` against `checkpoint-disposition-v1` (with ASCII enum case-folding on disposition strings, extracting optional `original_sha256`/`sha256`, never requiring checkpoint `status`).
  * In `internal/checkpoint/decide_test.go`:
    * Replace pre-V0 `"zero schema_version"` entry in `TestEveryMalformedClass` with `"negative schema_version": rec(-1, "resolved", "h")` and `"non-terminal v0": rec(0, "active", "h")`.
    * Add `TestHistoricalCatalogAndCaseFoldEquivalence` (`AC2`) covering `gsd-checkpoint-v1`, `gsd-checkpoint-v0` (`ClassLegacyNoSchemaVersion`), `autoharness-checkpoint-legacy`, uppercase `"SHIPPED"`/`"SHIP"`, unrecognized schema-less JSON (`CompatUnknownSchema` with `TokenRecordMalformed`), disposition sidecar validation, secret-non-interpolation in `Outcome.Reason`, and strict `OriginHarness` rejection of uppercase enums.
* **Verification**:
  * `go test -count=1 -run TestHistoricalCatalogAndCaseFoldEquivalence ./internal/checkpoint/...` and `go test -count=1 ./internal/checkpoint/...` pass (`AC2`).

### U8 (245.008-T): Implement append-only amendment overlay model, Amend operation & backlogit Continuity Resolver

* **Depends on**: `U5` (`245.005-T`), `U7` (`245.007-T`)
* **Cadence**: `per_task_full`
* **Wave**: `4`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `M`
* **Complexity**: `medium`
* **Files affected** (3):
  * `internal/checkpoint/amend.go`
  * `internal/checkpoint/continuity.go`
  * `internal/checkpoint/amend_test.go`
* **Changes**:
  * In `internal/checkpoint/amend.go`:
    * Add a workspace-contained schema catalog loader `loadCatalogSchema(workspace, relSchemaPath string) ([]byte, error)` (`R3`) that resolves `<workspace>/.gsd/schemas/checkpoints/<relSchemaPath>` with component-by-component `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` containment when present and falls back to embedded `schemas.CheckpointSchemasFS` when absent.
    * Define `AmendmentRecord`, `AmendmentOverlay`, `AmendRequest`, and `Amend(ctx, workspace, req) ops.OperationResult` plus `AmendSpec()` (`Namespace: "checkpoint"`, `Name: "amend"`, `MCP: false`, `D7`/`D14`).
    * Enforce archive-only target containment rooted strictly at `<backlog_root>/archive/checkpoints` (read) and `<backlog_root>/archive/checkpoint-amendments` (write), with component-by-component `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` checks on both read target and write output path (including parent creation), plus single-open `SameFile` bounded read rejecting oversized files (`len(data) > scanLimits.MaxBytes`) BEFORE computing SHA-256 (`2026-10-28` learnings, `INV-HC-3`).
    * Enforce terminal-only overlay projection (`shipped`, `abandoned`, `resolved`), mandatory `--actor`, `--reason`, and non-empty `--assumption`(s), canonical `target_path == "archive/checkpoints/" + <rel>`, and auto-computed target raw-byte `sha256` before JSON parsing (`D6`, `D8`).
    * Compute deterministic target amendment path `<backlog_root>/archive/checkpoint-amendments/<rel>.amendment.json`.
    * Support `--preview` (zero disk writes, prints canonical overlay + target SHA-256) and `--apply` (CAS/atomic write via `ops.CASWriteWithBackoff` / `ops.AtomicWriteFile`, leaving `<backlog_root>/archive/checkpoints/<rel>` byte-identical):
      * Identical existing amendment -> idempotent exit-`0` no-op (`R16`).
      * Differing existing amendment without `--supersede` -> fail closed (`R15`).
      * Differing existing amendment with `--supersede` -> verify pre-state SHA-256 and record `supersedes_amendment_sha256` before atomic CAS replacement (`D6`).
    * Validate every authored and loaded amendment against `checkpoint-amendment/1.0.0.schema.json` via `loadCatalogSchema`.
  * In `internal/checkpoint/continuity.go`:
    * Define `RepairAttestationRecord`, `RepairHop`, `ContinuityResult` (including `RepairHops int`, `TrustAnchorVerified bool`, `AttestationPath`, `AttestationSHA256`), and pure Go `ResolveHashContinuity(expectedSHA, actualSHA string, attestations []*RepairAttestationRecord) (ContinuityResult, error)`.
    * Validate `.repair.json` records strictly against `checkpoint-repair-attestation/1.0.0.schema.json` via `loadCatalogSchema` plus semantic invariants: `1:1` binding of on-disk `<rel>.repair.json` to `target_path == "archive/checkpoints/" + <rel>`, `producer == "backlogit"`, sequential `hop_index` (`0..N-1`), `pre_repair_sha256 != post_repair_sha256`, cycle detection, contiguous `hops[i].post_repair_sha256 == hops[i+1].pre_repair_sha256`, terminal `hops[last].post_repair_sha256 == actualSHA`, malformed `trust_anchor` rejection, and `expectedSHA` matching `actualSHA` or some `hops[k].pre_repair_sha256`. Emit `TrustAnchorVerified: false` whenever continuity relies on an unsigned v1 `backlogit` attestation.
    * Reject unattested byte changes, non-`backlogit` producers, cycles, broken links, mismatched `target_path`, or conflicting attestations with typed `R15` integrity errors.
  * In `internal/checkpoint/amend_test.go`:
    * Implement `TestCheckpointAmendLifecycleAndIntegrity` (`AC4`: preview, apply, target byte immutability, idempotent re-apply, conflict refusal, `--supersede` hash chain, live-target refusal, non-terminal refusal, symlinked output dir refusal, `MCP: false`) and `TestTornArchiveAndProducerRepairAttestationChain` (`AC5`: torn raw-byte SHA-256 keying, 1-hop & 2-hop `backlogit` repair chains, unattested tamper rejection, non-`backlogit` producer rejection, cycle rejection, `target_path` mismatch rejection, `TrustAnchorVerified: false` audit flag).
* **Verification**:
  * `go test -count=1 -run "TestCheckpointAmendLifecycleAndIntegrity|TestTornArchiveAndProducerRepairAttestationChain" ./internal/checkpoint/...` passes (`AC4`, `AC5`).

### U9 (245.009-T): Upgrade internal/checkpoint/scan.go & register.go for type-aware scanning, overlays & strict_archive

* **Depends on**: `U8` (`245.008-T`)
* **Cadence**: `per_task_full`
* **Wave**: `5`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `M`
* **Complexity**: `medium`
* **Files affected** (3):
  * `internal/checkpoint/scan.go`
  * `internal/checkpoint/register.go`
  * `internal/checkpoint/scan_test.go`
* **Changes**:
  * In `internal/checkpoint/scan.go`:
    * Add `ScanWithOptions(workspace string, opts ScanOptions) (Report, error)` and keep `Scan(workspace string)` delegating to it. Enforce **monotonic strictness**: read optional `.gsd/config.yaml` (`checkpoints.strict_archive`) via symlink-safe bounded read (failing closed with scan error if `.gsd/config.yaml` is symlinked, oversized, or invalid YAML; absent file/key defaults to `false`), and compute `effectiveStrict = configStrict || opts.StrictArchive` so MCP/CLI callers can tighten policy but never downgrade a configured `strict_archive: true` (`D10`).
    * Walk `checkpoints/`, `archive/checkpoints/`, `archive/checkpoint-amendments/`, and `archive/checkpoint-repairs/` using `inspectStoreDir` fail-closed symlink/reparse checks (`2026-10-28` learning).
    * Read each file ONCE under `scanLimits` (`Open` -> `SameFile` -> `LimitReader`); reject oversized files (`len(data) > scanLimits.MaxBytes`) immediately as blocking before computing SHA-256; otherwise compute raw-byte `sha256` + `byte_length` BEFORE UTF-8/JSON parsing (`D8`). Never embed raw operator file bytes or raw untrusted JSON snippets (`q.Detail`) into `Report` (`2026-08-15` learning, `INV-HC-4`).
    * Enforce strict namespace boundaries (`R7`–`R9`, `R17`):
      * In live `<backlog_root>/checkpoints/**`: ANY `.disposition.json`, `.amendment.json`, or `.repair.json` file ALWAYS fails closed as `Blocking: true` (`exit 3`, `R9`/`R17` namespace violation), never silently excluded into `Sidecars`/`Amendments`/`Repairs`.
      * In `<backlog_root>/archive/checkpoints/**`: `.disposition.json` files classify as `disposition_sidecar` (excluded from checkpoint `Total`, reported in `Sidecars`); any misplaced `.amendment.json` or `.repair.json` inside `archive/checkpoints/**` is NEVER trusted for overlays/continuity and fails closed as `Blocking: true` (`exit 3`, `R9`/`R15`).
      * In `archive/checkpoint-amendments/` and `archive/checkpoint-repairs/`: enforce strict `1:1` binding between on-disk `<rel>` path and `record.target_path == "archive/checkpoints/" + <rel>`, rejecting path mismatches, live targets, and orphan amendments/repairs whose target file is missing from `archive/checkpoints/` as `Blocking: true` (`exit 3`, `R15`) in ALL modes!
    * Validate `.disposition.json` sidecars via `ValidateDispositionSidecar` and, whenever `original_sha256` or `sha256` is present, verify continuity against the paired target's raw-byte SHA-256 via `ResolveHashContinuity` (`AC5`): malformed sidecars, missing/symlinked targets, or unattested sidecar hash mismatches ALWAYS resolve to `Blocking: true` (`exit 3`, `R15`) in ALL modes.
    * Resolve in-memory overlay views (`R14`–`R16`) combining immutable archived checkpoint bytes + validated amendment + optional `backlogit` repair chain (`ResolveHashContinuity`):
      * Valid overlay -> `ARCHIVED_AMENDED` (`ClassLegacyNoSchemaVersion`, `Blocking: false`, full audit metadata: `original_sha256`, `amendment_path`, `amendment_sha256`, `source_schema`, `compatibility_view`, `actor`, `applied_at_utc`, `assumptions`, `repair_hops`, `trust_anchor_verified`).
      * Broken/conflicting/mismatched amendment or broken repair attestation (`R15`) -> `Blocking: true` (`exit 3` in ALL modes, never falling through to current-schema parsing).
      * Any unamended non-terminal (`active`/`queued`), hintless-active, malformed, missing-status, torn JSON (with or without sidecar), or unknown-schema record under `archive/checkpoints/**` (absent an `R15` integrity failure) -> `ARCHIVED_UNRESOLVED` / `UNKNOWN_SCHEMA` in `ArchivedUnresolved` bucket (`Blocking: false`, `exit 0` by default; `Blocking: true`, `exit 3` when `effectiveStrict == true`).
      * Live `checkpoints/**` anomalies -> always `Blocking: true` (`exit 3`).
    * Update `ScanSpec()` (`MCP: true`) to declare optional boolean parameter `strict_archive` (default `false`, keeping `origin` strictly rejected!).
  * In `internal/checkpoint/register.go`:
    * Register `AmendSpec()` (`MCP: false`) alongside `CreateSpec()` and `ScanSpec()`, preserving `.mcp.json` allowlist bijection (`["checkpoint_scan", "review_record-result", "review_recover-recording"]`, `D14`).
  * In `internal/checkpoint/scan_test.go`:
    * Update pre-existing `TestScanCoversArchiveCheckpointsWithDisjointIdentifiers` (asserting archived hintless-active lands in `ArchivedUnresolved` with `Blocking.Count == 0` under default `Scan`, and moves to `Blocking` under `StrictArchive: true`) and `TestScanOriginIsNotAParameter` (asserting `origin` is absent and `strict_archive` is the sole optional boolean parameter).
    * Add `TestScanSeparatesDispositionSidecarsAndAmendments` (`AC1`), `TestScanArchiveBlockingModesAndSessionAttestation` (`AC3` scanner half), sidecar `original_sha256` repair-chain continuity & tamper failure (`AC5`), live-namespace misplaced `.disposition.json`/`.amendment.json`/`.repair.json` fail-closed tests, orphan/mismatched-`target_path` `R15` fail-closed tests, monotonic `strict_archive` config precedence test, and synthetic secret non-leakage assertion (`AKIA_FAKE_SECRET_TOKEN_...` planted in `status`/key/malformed positions absent from marshaled `Report` JSON).
* **Verification**:
  * `go test -count=1 ./internal/checkpoint/...` passes (`AC1`, `AC3`, `AC5`, live corpus invariants).

### U10 (245.010-T): Wire gsd checkpoint scan --strict-archive, gsd checkpoint amend CLI & session attestation tests

* **Depends on**: `U9` (`245.009-T`)
* **Cadence**: `per_task_full`
* **Wave**: `6`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `S`
* **Complexity**: `low`
* **Files affected** (3):
  * `internal/cli/checkpoint.go`
  * `internal/cli/checkpoint_scan_test.go`
  * `internal/session/lease_test.go`
* **Changes**:
  * In `internal/cli/checkpoint.go`:
    * Update `runCheckpointScan` to parse `--strict-archive` (passing `checkpoint.ScanOptions{StrictArchive: strictArchive}` to `checkpoint.ScanWithOptions`; monotonic strictness honors configured `checkpoints.strict_archive: true` even when `--strict-archive` is omitted) and display concise summary counts for `sidecars`, `amendments`, `repairs`, and `archived_unresolved` in text mode.
    * Add `runCheckpointAmend` handling `gsd checkpoint amend` (`--preview`, `--apply`, `--target <path>`, `--status <shipped|abandoned|resolved>`, `--actor <id>`, `--reason <text>`, `--assumption <text>` repeatable, `--note <text>`, `--supersede`, `--json`), updating `CheckpointUsage`.
  * In `internal/cli/checkpoint_scan_test.go`:
    * Add CLI tests for `gsd checkpoint scan --strict-archive` (`exit 0` default vs `exit 3` strict on unamended archive, `exit 3` in both modes on live blocking or `R15` tamper), CLI/MCP parity on `strict_archive`, `TestCheckpointAmendLifecycleAndIntegrityCLI` (matching `AC4`'s `-run TestCheckpointAmendLifecycleAndIntegrity` filter across `./internal/cli/...` for `--preview`/`--apply`/`--supersede`), and `.mcp.json` / `ProjectionAllowlist()` parity check.
  * In `internal/session/lease_test.go`:
    * Add `TestScanArchiveBlockingModesAndSessionAttestation` (`AC3` session half) verifying `session.Resume` (`attestCheckpoint`) succeeds when `archive/checkpoints/` holds an unamended `ARCHIVED_UNRESOLVED` record (default mode), while failing closed when live `checkpoints/` has a blocking record or when an archive amendment fails `R15` hash integrity.
* **Verification**:
  * `go test -count=1 -run TestScanArchiveBlockingModesAndSessionAttestation ./internal/checkpoint/... ./internal/session/...`, `go test -count=1 -run TestCheckpointAmendLifecycleAndIntegrity ./internal/checkpoint/... ./internal/cli/...`, and `go test -count=1 ./internal/cli/... ./internal/session/...` pass (`AC3`, `AC4`).

### U11 (245.011-T): Pin schemas/checkpoints/** additively into .gsd/schemas/checkpoints/ on install & update

* **Depends on**: `U4` (`245.004-T`)
* **Cadence**: `per_task_full`
* **Wave**: `3`
* **Surface**: `harness-surface:harness-architect`
* **Size**: `M`
* **Complexity**: `medium`
* **Files affected** (3):
  * `internal/deploy/scaffold_surfaces.go`
  * `internal/deploy/deploy.go`
  * `internal/deploy/scaffold_surfaces_test.go`
* **Changes**:
  * In `internal/deploy/scaffold_surfaces.go`, implement `PinCheckpointSchemas(workspace, homePath string) ([]string, error)`:
    * Reads all `schemas/checkpoints/**/*.schema.json` from the active bundle (`bundle.Open(homePath)` when available, falling back to embedded `schemas.CheckpointSchemasFS`).
    * Materializes each schema file into `<workspace>/.gsd/schemas/checkpoints/<family>/<version>.schema.json` with strict workspace containment (`scaffoldTarget`, rejecting symlinks/reparse points) and **additive-only** semantics: creates missing schema files and leaves pre-existing schema versions untouched on upgrade (never deletes prior versions, `R3`/`R20`/`D4`).
    * Invoke `PinCheckpointSchemas` inside `ScaffoldWorkspaceSurfaces`.
  * In `internal/deploy/deploy.go`, invoke `PinCheckpointSchemas` during `RunUpdateContext` using the resolved workspace root (`wsForReg` fallback when `opts.Workspace` is empty) and the newly activated `verZipDst` bundle path whenever `<workspace>/.gsd` exists (additive, non-destructive upgrade pinning for `gsd update`).
  * In `internal/deploy/scaffold_surfaces_test.go`, add `TestCheckpointCatalogPinningAndSchemaContinuity` (`AC7` deploy half) verifying `install` and `update` materialize all 6 schemas under `<workspace>/.gsd/schemas/checkpoints/`, preserve a pre-existing legacy `.gsd/schemas/checkpoints/gsd-checkpoint/0.0.0.schema.json` (or prior custom historical version) on upgrade, and fail closed on symlink escape.
* **Verification**:
  * `go test -count=1 -run TestCheckpointCatalogPinningAndSchemaContinuity ./internal/deploy/...` and `go test -count=1 ./internal/deploy/...` pass (`AC7`).

### U12 (245.012-T): Author upstream backlogit producer-repair attestation handoff product specification

* **Depends on**: `U1` (`245.001-T`)
* **Cadence**: `per_task_full`
* **Wave**: `2`
* **Surface**: `harness-surface:none`
* **Size**: `S`
* **Complexity**: `low`
* **Docs-Route Candidate**: yes (prose `.md` under `docs/` only, explicit owned path, no deny-list path)
* **Files affected** (1):
  * `docs/product-specs/2026-12-03-backlogit-checkpoint-repair-attestation-requirements.md`
* **Changes**:
  * Author a complete `doc_type: spec` handoff product specification targeting the upstream `softwaresalt/backlogit` repository (`D8`, `D9`, `AC6`), covering:
    * Problem statement & ownership boundary (`backlogit` owns checkpoint bytes; `gsd` stays read-only on `backlogit` files).
    * Canonical repair-attestation storage path `<backlog_root>/archive/checkpoint-repairs/<rel-path>.repair.json` (sole authoritative location; never write `.repair.json` inside `archive/checkpoints/` or live `checkpoints/`).
    * Exact field-by-field contract matching every required and optional property of `schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json` (`schema_id`, `schema_version`, `target_path`, `target_record_type`, `hops`, `hop_index`, `producer`, `producer_version`, `pre_repair_sha256`, `post_repair_sha256`, `repair_kind`, `repair_reason`, `repaired_at_utc`, `notes`, `trust_anchor`).
    * Explicit v1 unauthenticated local-producer trust boundary (`producer: "backlogit"` string verification in v1; reserved `trust_anchor` extension point for future signed attestations).
    * Atomic repair-and-attest sequence (compute `pre_repair_sha256` before write -> write repaired checkpoint atomically -> compute `post_repair_sha256` -> append hop atomically; never rewrite existing hops; no-op if `pre == post`).
    * Cross-tool verification and acceptance criteria for `softwaresalt/backlogit` + GSD `gsd checkpoint scan`.
    * Only GSD-resolvable `source_research` references (zero broken paths).
* **Verification**:
  * Valid YAML frontmatter, clean Markdown headings, zero broken references (`AC8` check passes across all `docs/product-specs/*checkpoint*.md`), and `AC6` contract test passes in `U13`.

### U13 (245.013-T): Add committed golden fixtures, LF pin & self-improvement-safe schema-continuity contract tests

* **Depends on**: `U9` (`245.009-T`), `U11` (`245.011-T`), `U12` (`245.012-T`)
* **Cadence**: `per_task_full`
* **Wave**: `6`
* **Surface**: `harness-surface:none`
* **Size**: `M`
* **Complexity**: `low`
* **Batch Homogeneity**: `mechanical` (`batch-homogeneity:mechanical`)
* **Files affected** (9):
  * `.gitattributes`
  * `internal/checkpoint/testdata/v1-valid.json`
  * `internal/checkpoint/testdata/v1-uppercase-shipped.json`
  * `internal/checkpoint/testdata/v0-terminal.json`
  * `internal/checkpoint/testdata/autoharness-legacy.json`
  * `internal/checkpoint/testdata/disposition-sidecar.json.disposition.json`
  * `internal/checkpoint/testdata/torn-archive.json`
  * `internal/checkpoint/testdata/repair-attestation.json.repair.json`
  * `internal/checkpoint/continuity_contract_test.go`
* **Changes**:
  * Add `internal/checkpoint/testdata/** text eol=lf` to `.gitattributes` (matching `internal/ops/testdata/manifests/**`) so Windows `core.autocrlf=true` never alters raw-byte SHA-256 fixture digests across Windows and Linux CI.
  * Commit 7 synthetic, workspace-contained JSON test fixtures under `internal/checkpoint/testdata/` (Constitution Principle IV — zero external sibling workspace reads).
  * In `internal/checkpoint/continuity_contract_test.go`:
    * `TestCheckpointCatalogPinningAndSchemaContinuity` (`AC7`, `R20`, `D11`): pins SHA-256 digests of all 6 versioned `schemas/checkpoints/**/*.schema.json` files (strictly data-schema files, NEVER agent/skill/instruction Markdown prose!), verifies golden-fixture `compatibility_state` outcomes, verifies workspace-pinned `.gsd/schemas/checkpoints/` lookup (`R3`), and proves self-improvement compatibility by verifying that synthetic `learned-*` instruction/skill overlays and `docs/compound/**` additions inside a temp workspace leave all checkpoint scan & catalog outcomes untouched.
    * `TestBacklogitRepairAttestationHandoffSpecContract` (`AC6`, `D9`): parses `schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json` and verifies that every top-level required property and every `hops.items` required property is explicitly documented in `docs/product-specs/2026-12-03-backlogit-checkpoint-repair-attestation-requirements.md`, and that every `source_research` path in that spec resolves in the repository.
* **Verification**:
  * `go test -count=1 -run "TestCheckpointCatalogPinningAndSchemaContinuity|TestBacklogitRepairAttestationHandoffSpecContract" ./internal/checkpoint/... ./internal/deploy/... ./internal/schemacontracts/...` passes (`AC6`, `AC7`).

### U14 (245.014-T): Sync backlogit.instructions.md(.tmpl), install/tune skills & harness-manifest.yaml in lockstep

* **Depends on**: `U5` (`245.005-T`), `U6` (`245.006-T`), `U10` (`245.010-T`), `U11` (`245.011-T`), `U13` (`245.013-T`)
* **Cadence**: `per_task_full`
* **Wave**: `7`
* **Surface**: `harness-surface:none`
* **Size**: `S`
* **Complexity**: `low`
* **Batch Homogeneity**: `mechanical` (`batch-homogeneity:mechanical`)
* **Files affected** (5):
  * `templates/instructions/backlogit.instructions.md.tmpl`
  * `.github/instructions/backlogit.instructions.md`
  * `.github/skills/install-harness/SKILL.md`
  * `.github/skills/tune-harness/SKILL.md`
  * `.gsd/harness-manifest.yaml`
* **Changes**:
  * Update `templates/instructions/backlogit.instructions.md.tmpl` and rendered mirror `.github/instructions/backlogit.instructions.md` in exact lockstep to document:
    * Historical Schema Catalog (`schemas/checkpoints/**`, pinned in `.gsd/schemas/checkpoints/`).
    * Record-type pre-classification (`.disposition.json`, `.amendment.json`, `.repair.json`) and ASCII enum case-folding on historical read/scan only.
    * Six compatibility states (`LIVE_ACTIVE`, `LIVE_TERMINAL`, `ARCHIVED_VALID`, `ARCHIVED_AMENDED`, `ARCHIVED_UNRESOLVED`, `UNKNOWN_SCHEMA`), default non-blocking archived unresolved vs. explicit `--strict-archive` opt-in, and always-blocking live/`R15` integrity semantics.
    * Guarded CLI-only `gsd checkpoint amend` (`--preview`, `--apply`, `--supersede`) and `checkpoint-repair-attestation-v1` continuity resolution.
  * Update `.github/skills/install-harness/SKILL.md` and `.github/skills/tune-harness/SKILL.md` with lightweight additive `.gsd/schemas/checkpoints/` catalog pinning guidance (never deleting prior schema versions, never hash-pinning prose Markdown per `D11`).
  * Refresh `.gsd/harness-manifest.yaml` LF SHA-256 checksums for `.github/instructions/backlogit.instructions.md`, `.github/skills/install-harness/SKILL.md`, and `.github/skills/tune-harness/SKILL.md`, using only lightweight structural-token assertions (`ARCHIVED_AMENDED`, `ARCHIVED_UNRESOLVED`, `gsd checkpoint amend`, `D11`).
* **Verification**:
  * `.\.bin\gsd.exe verify-workspace --workspace .`, `.\.bin\gsd.exe gate line-endings --base main --json`, and `go test -count=1 ./internal/checkpoint/... ./internal/ops/... ./internal/verifyworkspace/...` all pass (`AC9`).

---

## Release & Workflow Semantics (`workflow.pr_mode: "combined"`, `74AF1E14`)

* **Single-PR Combined Mode**: `workflow.pr_mode: "combined"` (`1 Shipment == 1 Branch == 1 PR == 1 Merge`).
* **Semantic Implementation Branch**: `feat/historical-checkpoint-schema-compatibility` (strictly customer-meaningful slug; zero backlogit artifact IDs, satisfying `BRANCH_CONTAINS_BACKLOG_ID`).
* **Stage Ownership**: Stage commits ONLY the 4 operator-designated `carry_forward` paths plus Stage planning, deliberation, review, memory, and backlog/shipment artifacts onto `feat/historical-checkpoint-schema-compatibility` via direct literal-pathspec git commands. Stage creates NO PR, runs NO builds/tests, edits NO source/schema/doc implementation targets, and NEVER stages or touches any of the 11 foreign `references/*` submodule paths (`P-011`).
* **Ship Execution Lifecycle**: One fresh Ship session acquires a lease (`gsd session acquire`), claims the assembled shipment on `feat/historical-checkpoint-schema-compatibility`, executes `U1`–`U14` in dependency/wave order (with `harness-architect` TDD RED-to-GREEN on `U4`–`U11`), opens a single Draft PR (`gh pr create --draft`), passes Phase 1 CI + local adversarial review + hosted Copilot review, executes Phase 2 in-branch `close-bundle`, marks `gh pr ready`, performs one merge commit (`gh pr merge --merge`, Principle XI), and runs `gsd session release`.

---

## Plan Hardening (`P-006`)

Because this plan modifies fail-closed checkpoint recovery gates, workspace-pinned JSON Schemas, raw-byte SHA-256 verification, and `atomicwrite`/`reviewgovernance` safety boundaries, plan hardening is **mandatory** (`requires_plan_hardening: "yes"`).

### §1 Security & Fail-Closed Invariants

* **INV-HC-1 (Live Recovery Fail-Closed, `R17`)**: Any malformed, torn, duplicate-key, unknown-schema, or non-terminal hintless record under `<backlog_root>/checkpoints/**` — as well as any archive-only record type (`.disposition.json`, `.amendment.json`, `.repair.json`) misplaced under live `<backlog_root>/checkpoints/**` — MUST always resolve to `Blocking: true` (`exit 3`) regardless of `strict_archive`, and `gsd checkpoint amend` MUST reject any target outside `<backlog_root>/archive/checkpoints/**` and any non-terminal projection (`active`, `queued`).
* **INV-HC-2 (Archive Byte Immutability & `R15` Fail-Closed Integrity, `R10`/`R15`)**: `gsd` MUST never rewrite, rename, normalize newlines on, or delete any file under `<backlog_root>/archive/checkpoints/**`. Canonical `archive/checkpoint-amendments/` and `archive/checkpoint-repairs/` are the sole authoritative overlay/continuity stores with strict `1:1` `<rel>`-to-`target_path` binding. Any amendment or `.disposition.json` sidecar hash mismatch lacking a valid `backlogit` repair chain, any orphan amendment/repair with missing target, any misplaced `.amendment.json`/`.repair.json` inside `archive/checkpoints/**`, any conflicting duplicate amendment without `--supersede`, any non-`backlogit` repair producer, any repair cycle, or any malformed `.disposition.json`/`.amendment.json`/`.repair.json` MUST resolve to `Blocking: true` (`exit 3`) in ALL modes (default and `--strict-archive`). In v1, `producer: "backlogit"` is an unauthenticated local-producer attestation (`trust_anchor` optional/reserved); scan reports emit `repair_hops` and `trust_anchor_verified: false` whenever continuity relies on an unsigned repair attestation, and fail closed if a malformed `trust_anchor` is present.
* **INV-HC-3 (No Unbounded/Symlink Reads & Containment, Principle III/IV)**: Every checkpoint, sidecar, amendment, repair attestation, config file, and pinned schema file MUST be resolved within workspace containment, checked component-by-component via `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` (on both read and write paths), opened once with `os.SameFile` verification, and read under `io.LimitReader` (`MaxBytes`), rejecting oversized files (`len(data) > MaxBytes`) BEFORE computing SHA-256. Symlinks and reparse points inside checkpoint/amendment/repair directories MUST surface as blocking anomalies, never silently skipped.
* **INV-HC-4 (Zero Raw Operator Content in JSON Reports)**: Scan reports and amendment previews MUST never serialize raw unparsed operator file bytes, arbitrary unknown JSON document bodies, or raw untrusted JSON key/value/syntax snippets into `RecordResult.Reason` or any JSON report field; they emit only bounded metadata (`sha256`, `byte_length`, `record_type`, `schema_id`, `compatibility_state`, fixed bounded reason/code).
* **INV-HC-5 (MCP Projection Parity, Monotonic Strictness & Origin Isolation, `D7`/`D10`/`D14`)**: `Origin` remains unreachable from CLI and MCP. `checkpoint_amend` registers with `MCP: false`; `.mcp.json` `gsd.tools` stays in exact bijection with `ops.DefaultRegistry().ProjectionAllowlist()`. Effective strictness is monotonic (`configStrict || explicitStrict`), so callers can tighten policy but never downgrade a workspace configured with `checkpoints.strict_archive: true`.
* **INV-HC-6 (Schema Immutability & Self-Improvement Safety, `R20`/`D11`)**: Already-published `schemas/harness-config/1.6.0.schema.json` stays byte-identical (`1.7.0` is purely additive). SHA-256 continuity assertions pin ONLY versioned `schemas/checkpoints/**/*.schema.json` files and synthetic fixtures — never agent, skill, or instruction Markdown prose.

### Section 2: Institutional Learnings Mapping (`4` Unique `docs/compound/` Learnings, 1:1 with Frontmatter `compound_refs`)

| Learning Artifact | Constraint Carried Forward | Units Enforcing |
|---|---|---|
| `docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md` | Missing store != unreadable/symlink store (`inspectStoreDir` fail-closed); single-open `SameFile` + bounded read; JSON `null` in optional historical fields treated as absent; every file under `schemas/` must be valid JSON Schema (`$schema` + `type`); single-registry `.mcp.json` allowlist parity | `U1`, `U4`, `U7`, `U8`, `U9`, `U10` |
| `docs/compound/2026-08-30-157-s-149-f-schema-mutation-in-place-third-occurrence.md` | Never mutate published `schemas/harness-config/1.6.0.schema.json` in place; publish additive `1.7.0.schema.json`, keep `1.6.0` byte-identical with pinned SHA-256 assertion, and register `1.7.0` version gates in `internal/schemacontracts` | `U2`, `U4` |
| `docs/compound/2026-08-15-never-serialize-raw-operator-content-into-json-reports.md` | Never serialize raw operator-controlled bytes from torn/unknown checkpoint files into scan JSON reports; emit only `sha256`, `byte_length`, and bounded reason codes, verified with synthetic secret-token non-leakage test | `U8`, `U9` |
| `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` | Component-by-component containment against symlink `..` escapes, defaulted/saturated bounded readers, and explicit `utf8.Valid` check before JSON decoding while retaining raw bytes for SHA-256 hashing | `U8`, `U9`, `U11` |

### §3 Execution Safety Posture (Principle VIII)

* **Active safety modes**: **`careful`** (checkpoint scanner gates session startup and recovery; every failure path must remain fail-closed) + **`freeze-scope`** (strictly bounded to `39B23187` + `F6321F30` + `D1`–`D15` + `AC1`–`AC9`; zero edits to `backlogit` source repo, zero edits to live `.backlogit/archive/checkpoints/`, zero edits to `references/*`).

### §4 ProposedAction Risk & Authority Ledger

| Action ID | ProposedAction | ActionRisk | `approval_required` | ActionResult | Mitigation / Rollback |
|---|---|---|---|---|---|
| `PA-1` | Publish 6 new versioned JSON Schemas under `schemas/checkpoints/` and additive `schemas/harness-config/1.7.0.schema.json` (`U1`, `U2`, `U4`) | `low` | `false` | `approved` | Purely additive files; published `1.6.0.schema.json` stays byte-identical and SHA-256 pinned; revert via `git revert` |
| `PA-2` | Extend `internal/ops/atomicwrite` and `internal/ops/reviewgovernance` unmanaged/Tier-A path sets for `archive/checkpoint-amendments/` and `archive/checkpoint-repairs/` (`U5`, `U6`) | `low` | `false` | `approved` | Additive path guards only; existing managed paths unchanged; verified by `go test ./internal/ops/...` |
| `PA-3` | Refactor `internal/checkpoint` classification, scanning, Continuity Resolver, and CLI-only `amend` (`U7`, `U8`, `U9`, `U10`) | `moderate` | `false` | `approved` | Live `checkpoints/**` fail-closed semantics preserved; `TestLiveCorpusInvariants`, `AC1`–`AC5`, and `session.Resume` tests guard regressions; rollback via `git revert` |
| `PA-4` | Add additive-only `.gsd/schemas/checkpoints/` pinning to `deploy.ScaffoldWorkspaceSurfaces` and `deploy.RunUpdateContext` (`U11`) | `low` | `false` | `approved` | Additive-only writes inside `.gsd/schemas/checkpoints/`; never deletes existing schema files; symlink-contained |
| `PA-5` | Update `source_research` in `2026-11-30` spec (`U3`) and publish upstream `backlogit` handoff spec (`U12`) + golden fixtures (`U13`) | `low` | `false` | `approved` | Pure docs/test fixtures; verified by `AC6`, `AC7`, `AC8` |
| `PA-6` | Update `backlogit.instructions.md(.tmpl)`, `install-harness`/`tune-harness` skills, and `.gsd/harness-manifest.yaml` checksums (`U14`) | `low` | `false` | `approved` | Verified in lockstep by `gsd verify-workspace`, `gsd gate line-endings`, and `AC9` without prose-freezing |

### §5 Rollback & Downgrade Safety

* Amendments live in `<backlog_root>/archive/checkpoint-amendments/` and repair attestations live in `<backlog_root>/archive/checkpoint-repairs/` rather than inside `archive/checkpoints/`. Downgrading to an older `gsd` binary that walks only `checkpoints/` and `archive/checkpoints/` therefore never encounters or misclassifies `.amendment.json` or `.repair.json` files.
* Workspace-pinned `.gsd/schemas/checkpoints/` files are additive-only and passive to older binaries.
* Every commit boundary (`U1`–`U14`) is independently revertible without leaving broken builds, tests, or schema contracts.

## Plan Review

Review pass 1: **PASS** (plan revision 2). See `docs/reviews/2026-12-03-historical-checkpoint-schema-compatibility-plan-review.md`.
