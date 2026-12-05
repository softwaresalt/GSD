---
title: "Deliberation: Historical Checkpoint Schema Compatibility, Producer-Repair Attestations, and Spec Provenance (39B23187 + F6321F30)"
description: "Unified Stage deliberation resolving P-021 C6 for deferred scope expansion F6321F30, locking the checkpoint-repair-attestation-v1 wire schema and storage namespace for D8/D9, and confirming single-shipment combined-mode architecture for 39B23187"
doc_type: "decision"
source: "docs/decisions/2026-12-03-historical-checkpoint-schema-compatibility-deliberation.md"
date: "2026-12-03"
created_at: "2026-12-03T19:56:00Z"
status: "decided"
decision_status: "decided"
promoted_to: "docs/plans/2026-12-03-historical-checkpoint-schema-compatibility-plan.md"
agent: "stage"
source_stash:
  - "39B23187"
  - "F6321F30"
linked_artifacts:
  - "docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md"
  - "docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md"
tags:
  - "deliberation"
  - "p-021"
  - "checkpoint"
  - "schema-compatibility"
  - "repair-attestation"
---

# Deliberation: Historical Checkpoint Schema Compatibility, Producer-Repair Attestations, and Spec Provenance (`39B23187` + `F6321F30`)

## 1. Problem Frame & Intake Classification

This deliberation governs the bounded Option 1 Stage intake comprising two paired active stash entries:

1. **`39B23187` (`feature`, `high`) — Historical Checkpoint Schema Compatibility**: GSD currently validates all checkpoint JSON files using a single Go-native Checkpoint V1 model (`internal/checkpoint/decide.go`, `supportedSchemaVersion = 1`). Upgraded consumer workspaces carrying pre-V1 (`schema_version: 0`), schema-less AutoHarness records, uppercase enum variants (`"SHIPPED"`), torn archived JSON files, or `.disposition.json` quarantine sidecars under `<backlog_root>/archive/checkpoints/` experience false `CHECKPOINT_RECORD_MALFORMED` blocking failures (`exit 3`), halting `gsd session` startup (`internal/session/lease.go` `attestCheckpoint`).
2. **`F6321F30` (`task`, `medium`, `DEFERRED SCOPE EXPANSION: STAGE-CHECKPOINT-SPEC-SOURCE-REFS`)**: Captured during shipment `251-S` (`244-F`, Cycle 10 local review) to resolve seven external consumer-workspace `source_research` paths in `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` that do not exist in the GSD repository. Under `P-021 C6`, every `DEFERRED SCOPE EXPANSION` requires Stage deliberation regardless of size or mechanical simplicity before disposition.

### Duplicate Check & Contextual Grouping (Step 1 & Step 1.5)

* **Duplicate check**: Searched active backlog queue, archived stash (`.backlogit/archive/stash.jsonl`), and active stash for `STAGE-CHECKPOINT-SPEC-SOURCE-REFS`, `F6321F30`, and `39B23187`. Zero duplicate backlog items exist. Archived stash `A6A83F8B` (`docs/decisions/2026-12-01-checkpoint-spec-eof-newline-deliberation.md`) addressed a distinct trailing-LF newline defect during `251-S` and explicitly preserved `39B23187` for later intake; `F6321F30` is unique and not a duplicate.
* **Contextual grouping (Step 1.5)**: Intake comprises one feature-shaped entry (`39B23187`) and one task-shaped entry (`F6321F30`, `<2` task-shaped entries). Both entries are bidirectionally paired in the operator-approved Crystallized Intent specification (`docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md`, `D1`–`D15`, `AC1`–`AC9`) as a single cohesive Option 1 delivery.
* **Operator baseline**: All product-level frontier decisions (`D1`–`D12`) and repository facts (`D13`–`D15`) are settled in the companion Crystallized Intent spec. This deliberation formally resolves the two non-blocking technical design questions deferred to Stage `deliberate`:
  1. Formal `P-021 C6` disposition for `F6321F30`.
  2. Exact wire schema, namespace, and Continuity Resolver semantics for `checkpoint-repair-attestation-v1` (`D8`/`D9`), plus additive `harness-config` `1.7.0` schema-versioning and `Report` bucket invariants (`D3`/`D10`).

---

## 2. Decision 1 — Formal P-021 C6 Disposition for `F6321F30`

### Options Evaluated

1. **Option 1A — Harvest `F6321F30` into the Option 1 shipment as a dedicated `harness-surface:none` documentation provenance task (`U3`) (Selected)**: Replace the seven non-existent external consumer-workspace `source_research` paths in `docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md` with verified GSD-native repository paths (`docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md`, `internal/checkpoint/{types,decide,scan,create,register}.go`, `internal/cli/checkpoint.go`, `internal/session/lease.go`, `internal/ops/atomicwrite.go`, `schemas/embed.go`). Ship executes the edit during Option 1 implementation and verifies `AC8` red-to-green cleanly.
2. **Option 1B — Edit the requirements spec directly inside Stage prior to harvest (Rejected)**: Mutating an operator-designated carry-forward spec in Stage would bypass Ship's `AC8` (`saw_red` -> `green_after_red`) verification and conflate Stage intake with implementation execution (`P-010`).
3. **Option 1C — Exempt the requirements spec from cross-reference validation (Rejected)**: Violates GSD Quality Gate 4 (cross-reference integrity) and operator decision `D4` (GSD-native provenance).

### Decision

Adopt **Option 1A**. `F6321F30` is deliberated, admitted into Option 1 as dedicated docs-route candidate task `U3` (`harness-surface:none`, `size: XS`, `complexity: trivial`), and archived alongside `39B23187` upon shipment assembly.

---

## 3. Decision 2 — `checkpoint-repair-attestation-v1` Wire Schema, Namespace & Continuity Resolver (`D8`/`D9`)

### Options Evaluated

1. **Option 2A — Per-target append-only `<rel-path>.repair.json` under `<backlog_root>/archive/checkpoint-repairs/` with ordered `hops[]` array and optional `trust_anchor` (Selected)**:
   * **Canonical storage namespace & strict authority (`R9`)**: `<backlog_root>/archive/checkpoint-repairs/<rel-path>.repair.json` (where `<rel-path>` is the target's slash-normalized path relative to `<backlog_root>/archive/checkpoints/`, e.g., `checkpoint-20260406-171334.json.repair.json`). Parallel to `<backlog_root>/archive/checkpoint-amendments/<rel-path>.amendment.json`.
   * **Downgrade safety & misplaced-file rejection**: Storing canonical repair attestations outside `archive/checkpoints/` ensures older `gsd` binaries without record-type allowlisting never misclassify `.repair.json` files as malformed checkpoints. Canonical `archive/checkpoint-repairs/` and `archive/checkpoint-amendments/` are the **sole authoritative** continuity and overlay stores: any misplaced `.amendment.json` or `.repair.json` inside `archive/checkpoints/` is NEVER trusted for overlays or continuity and fails closed as an `R9`/`R15` blocking anomaly (`exit 3`). Similarly, any `.disposition.json`, `.amendment.json`, or `.repair.json` inside live `<backlog_root>/checkpoints/**` ALWAYS fails closed (`Blocking: true`, `exit 3`, `R9`/`R17`).
   * **Schema contract (`schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json`)**: Closed Draft-07 JSON Schema (`additionalProperties: false`) requiring:
     * `schema_id`: `"checkpoint-repair-attestation"` (`const`)
     * `schema_version`: `"1.0.0"` (`const`)
     * `target_path`: canonical backlog-root-relative path `archive/checkpoints/<rel>` (no `..`, no leading `/`, no `\`, no control characters), strictly bound `1:1` to the file's on-disk `<rel-path>` under `archive/checkpoint-repairs/`
     * `target_record_type`: `"checkpoint"` | `"disposition_sidecar"`
     * `hops`: non-empty ordered array (`minItems: 1`, `maxItems: 64`) of repair hop objects (`additionalProperties: false`):
       * `hop_index`: integer (`>= 0`, strictly sequential `0..N-1`)
       * `producer`: `"backlogit"` (`const`)
       * `producer_version`: non-empty SemVer string (`maxLength: 64`)
       * `pre_repair_sha256`: 64-char lowercase hex SHA-256 of exact raw bytes before repair
       * `post_repair_sha256`: 64-char lowercase hex SHA-256 of exact raw bytes after repair (`pre_repair_sha256 != post_repair_sha256`)
       * `repair_kind`: enum `["newline_normalization", "truncated_json_recovery", "encoding_utf8_repair", "structural_format_repair"]`
       * `repair_reason`: non-empty bounded string (`1..2048` chars)
       * `repaired_at_utc`: RFC 3339 UTC timestamp ending in `Z`
       * `notes`: optional string (`<= 2048` chars)
       * `trust_anchor`: optional reserved object (`additionalProperties: false`; optional `scheme`, `key_id`, `signature`) reserved for future cryptographic signing without breaking `1.0.0` consumers; in v1 `producer: "backlogit"` is an unauthenticated local-producer attestation and scan reports emit `trust_anchor_verified: false` alongside `repair_hops` for explicit audit visibility.
   * **Continuity Resolver (`internal/checkpoint/continuity.go`)**: Pure Go hash-chain verifier applied to BOTH amendments AND `.disposition.json` sidecars that carry `original_sha256`/`sha256`. Given an amendment/sidecar `expectedSHA` and the current target file's raw-byte `actualSHA`:
     1. Direct match (`expectedSHA == actualSHA`) succeeds with `0` repair hops.
     2. Otherwise, resolves the target's repair attestation from `archive/checkpoint-repairs/<rel>.repair.json`, verifies `1:1` `target_path` binding and target existence, schema validity, `producer == "backlogit"`, sequential `hop_index`, cycle-free contiguous chain (`hops[i].post_repair_sha256 == hops[i+1].pre_repair_sha256`), `hops[last].post_repair_sha256 == actualSHA`, and that `expectedSHA` matches some `hops[k].pre_repair_sha256`.
     3. Any broken link, unattested hash mismatch, non-`backlogit` producer, cycle, orphan attestation whose target is missing, misplaced file, conflicting duplicate repair files, malformed `trust_anchor`, or malformed `.repair.json` fails closed as an `R15` integrity error (`blocking: true`, `exit 3` in ALL modes, including default non-strict scan).
2. **Option 2B — Single repository-wide append-only repair ledger JSONL file (Rejected)**: Introduces merge contention across branches, forces whole-ledger re-parsing for single-record verification, and lacks the clean 1:1 `<rel-path>` addressing symmetry with `<backlog_root>/archive/checkpoint-amendments/<rel-path>.amendment.json`.
3. **Option 2C — Store `.repair.json` exclusively inside `archive/checkpoints/` (Rejected)**: Breaks downgrade safety for older `gsd` binaries that walk `archive/checkpoints/**/*.json` without record-type allowlisting.

### Decision

Adopt **Option 2A**. Both GSD's Continuity Resolver and the companion upstream `backlogit` handoff product specification (`docs/product-specs/2026-12-03-backlogit-checkpoint-repair-attestation-requirements.md`, `AC6`) will lock onto `schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json`. Both `archive/checkpoint-amendments/` and `archive/checkpoint-repairs/` will be registered in `internal/ops/atomicwrite` (`ManagedTextUnmanaged`) and `internal/ops/reviewgovernance` (Tier A evidence exclusions).

---

## 4. Decision 3 — Additive `harness-config` `1.7.0` & `Report` Bucket Invariants (`D3`, `D10`)

### Schema-Mutation-in-Place Prevention (Compound Learning `2026-08-30`)

`schemas/harness-config/1.6.0.schema.json` is already published on `main` (`93114b6`) and immutable. Adding optional `checkpoints.strict_archive: bool` (`D10`) MUST NOT mutate `1.6.0.schema.json` in place. Instead:

* Publish additive `schemas/harness-config/1.7.0.schema.json` (preserving `1.6.0.schema.json` byte-identical with a pinned SHA-256 assertion in `internal/schemacontracts/schemacontracts_test.go`) and update the multi-version root union schema `schemas/harness-config.schema.json` (adding `"1.7.0"` to `schema_version.enum`, widening `wave4Features` from `const: "1.6.0"` to `enum: ["1.6.0", "1.7.0"]`, adding top-level `checkpoints` property, and gating `checkpoints` on `schema_version: "1.7.0"`).
* Register `1.7.0` in `internal/schemacontracts/schemacontracts.go` (`KnownVersions`, `SupportsCheckpointConfigSchemaVersion`, `CheckVersionGatedContractFeatures` gating `checkpoints` on `1.7.0`, and `SummarizeSchemaContract` treating `1.7.0` as `current`).
* Keep this repository's `.gsd/config.yaml` unchanged (`schema_version: "1.5.0"`); absent `checkpoints.strict_archive` defaults to `false`, and effective strictness is monotonic (`configStrict || explicitStrict`).

### Additive `Report` Bucket Partitioning (`D3`, `D13`)

Existing callers and tests (`internal/session/lease.go`, `internal/checkpoint/corpus_audit_test.go`, `internal/checkpoint/scan_test.go`) rely on:
* `validClass(r.Class)` accepting `{VALID, LEGACY_NO_SCHEMA_VERSION, QUARANTINED}`.
* `TokenRecordMalformed` remaining intact in `validateHistorical` for unsupported `schema_version` and unrecognized schema-less JSON (expressing `UNKNOWN_SCHEMA` through additive `CompatibilityState` and `SchemaID`).
* Non-empty `rep.Blocking.Count` exiting `3` (`ScanExitBlocking`) and rejecting `session.Resume`.
* Live corpus records partitioning cleanly into `Valid`, `Legacy`, and `Blocking`.

To preserve 100% backward compatibility while preventing non-blocking `ARCHIVED_UNRESOLVED` / archived `UNKNOWN_SCHEMA` records from being falsely counted as `Valid` or falsely blocking startup:
* Keep `RecordResult.Class` within `{VALID, LEGACY_NO_SCHEMA_VERSION, QUARANTINED}` and add `RecordType`, `SchemaID`, `CompatibilityState`, `SHA256`, `ByteLength`, and bounded amendment/repair provenance fields (carrying hashes/counts/codes only — never raw operator file bytes or untrusted JSON key/value strings, per compound learning `2026-08-15`).
* Add `ArchivedUnresolved Bucket` alongside `Valid`, `Legacy`, and `Blocking`, plus dedicated `Sidecars`, `Amendments`, and `Repairs` summaries excluded from checkpoint `Total`.
* In default mode (`strict_archive == false`):
  * Live `checkpoints/**` anomalies (including any `.disposition.json`/`.amendment.json`/`.repair.json` misplaced in live `checkpoints/**`) and all `R15` integrity failures (including unattested sidecar/amendment hash mismatches, orphan/mismatched-target overlays, misplaced `.amendment.json`/`.repair.json` in `archive/checkpoints/`, and malformed sidecars) land in `Blocking` (`exit 3`).
  * `ARCHIVED_VALID` (V1 with hint) -> `Valid`; `ARCHIVED_VALID` (V0 / legacy hintless / `autoharness-checkpoint-legacy`) and `ARCHIVED_AMENDED` -> `Legacy` (`ClassLegacyNoSchemaVersion`); ANY unamended archived non-terminal (`active`/`queued`), hintless-active, malformed, missing-status, torn, or unknown-schema record under `archive/checkpoints/**` (absent an `R15` integrity failure) -> `ARCHIVED_UNRESOLVED` or `UNKNOWN_SCHEMA` in `ArchivedUnresolved` (`Blocking: false`, `exit 0`).
* In `--strict-archive` / `strict_archive: true` / `checkpoints.strict_archive: true` mode:
  * `ARCHIVED_UNRESOLVED` and archived `UNKNOWN_SCHEMA` set `Blocking: true` and move into `Blocking` (`exit 3`).
* For any corpus without unresolved archived records (including GSD's own live corpus and existing `scan_test.go` live fixtures), `ArchivedUnresolved.Count == 0`, preserving `Valid + Legacy + Blocking == Total` identically.

---

## 5. Delivery Packaging & Single-Shipment Confirmation

Under `workflow.pr_mode: "combined"` (`74AF1E14`), all Option 1 work (`39B23187` + `F6321F30` + `D1`–`D15` + `AC1`–`AC9`) ships as **one cohesive shipment** on semantic branch `feat/historical-checkpoint-schema-compatibility`, decomposed into `14` width-isolated tasks across `7` topological waves (`U1`–`U14`), each respecting the 2-hour rule, `ART-02` file-budget width limits, and `P-004` `harness-surface` separation.
