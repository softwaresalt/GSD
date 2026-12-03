---
title: "Product Spec - Historical Checkpoint Schema Compatibility"
description: "Requirements for schema-identified checkpoint history, immutable quarantine evidence, and additive legacy normalization overlays"
doc_type: spec
source: "docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md"
date: "2026-11-30"
source_stash_ids:
  - "39B23187"
  - "F6321F30"
companion_intent_spec: "docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md"
source_research:
  - "docs/design-docs/checkpoint-administrative-disposition.md"
  - "docs/decisions/2026-09-06-checkpoint-create-schema-reject-deliberation.md"
  - "docs/plans/2026-09-06-checkpoint-create-schema-reject-plan.md"
  - "internal/events/checkpoint_schema.go"
  - "internal/events/checkpoint_disposition_types.go"
  - ".backlogit/archive/checkpoints/checkpoint-20260406-171334.json"
  - ".backlogit/archive/checkpoints/checkpoint-20260406-171334.json.disposition.json"
scope: deep
handoff_status: ready_for_plan
dark_factory_ready: false
requirement_ids:
  - "R1"
  - "R2"
  - "R3"
  - "R4"
  - "R5"
  - "R6"
  - "R7"
  - "R8"
  - "R9"
  - "R10"
  - "R11"
  - "R12"
  - "R13"
  - "R14"
  - "R15"
  - "R16"
  - "R17"
  - "R18"
  - "R19"
  - "R20"
---

# Historical Checkpoint Schema Compatibility

## Problem Frame

The metaharness currently treats a recovery record's newest known schema as if it
were the record's original schema. A workspace upgraded across AutoHarness and
GSD releases can therefore contain valid historical recovery evidence that a
new scanner classifies as malformed solely because the scanner applies today's
closed Checkpoint V1 model to every JSON file it finds.

The 2026-11-30 scan illustrates the failure mode. It found 322 records, of
which 32 were reported as blocking quarantined records: 27 missing `status`,
four carrying schema version `0`, and one carrying the legacy status `SHIPPED`.
All 32 were historical files under `archive/checkpoints/`. They represented 16
checkpoint and `.disposition.json` pairs. No live active checkpoint existed for
shipment `223-S`.

Current workspace evidence explains the gap:

* `internal/events/checkpoint_schema.go` defines one Go-native Checkpoint V1
  model with `schema_version == 1`.
* Create-time legacy import may upgrade an in-window record before writing it,
  but that does not provide historical read compatibility for records already
  persisted by older product versions.
* Quarantine intentionally moves checkpoint bytes without rewriting them and
  writes a separate `.disposition.json` sidecar.
* The archive keeps historical evidence, but the workspace does not install a
  catalog of the historical schemas, identifiers, and adapters that governed
  those records when they were created.
* A `.disposition.json` sidecar is a different record type. Treating it as a
  checkpoint produces a false `missing status` failure.

The primary defect is not that old records exist. The defect is that the
metaharness does not preserve and consume the schema contract under which each
historical record was written.

The user-visible outcome must be compatibility, not looseness. GSD must
continue to fail closed on an unresolved live checkpoint while accepting older
records through an identified historical contract. A permissive parser that
merely ignores unknown fields would hide ambiguity and is not sufficient.

## Requirements

### Historical Schema Catalog

* **R1. Schema-identified records**: Every checkpoint family written by the
  product MUST carry a stable schema identifier and version. The current
  `schema_version` integer MAY remain one component, but GSD MUST be able to
  resolve it to an immutable schema definition and a product-generation
  namespace.
* **R2. Schema definitions shipped with GSD**: The GSD distribution MUST ship
  versioned definitions for every historical checkpoint and checkpoint-sidecar
  schema it claims to support, including recognized AutoHarness and pre-V1
  legacy forms.
* **R3. Workspace-pinned catalog**: A consumer workspace MUST retain or pin the
  schema catalog associated with the installed GSD release. A record MUST be
  classified against the exact catalog available to that workspace rather than
  only the current in-memory Go struct.
* **R4. Schema identity from explicit metadata**: For records that contain
  explicit schema metadata, the scanner MUST select the matching schema by
  identifier and version. It MUST NOT first attempt the current schema and then
  downgrade by trial and error.
* **R5. Legacy identification without silent invention**: For a historical
  record with no schema metadata, GSD MUST support a named legacy schema and a
  deterministic evidence-based classifier. The classifier MAY use record kind,
  known field signatures, creation era, producer marker, or a trusted manifest.
  It MUST NOT manufacture a schema version inside the original record.
* **R6. Unsupported schema semantics**: When no historical schema or deterministic
  classifier matches a record, GSD MUST return an explicit `unknown_schema`
  state with bounded evidence. It MUST NOT reinterpret that record through the
  current schema and present the resulting field errors as the authoritative
  cause.

### Record Type Separation

* **R7. Type-aware scanning**: The scanner MUST classify a file by record type
  before schema validation. A checkpoint, quarantine disposition sidecar,
  amendment, audit record, and unrelated JSON file MUST have separate parsers,
  schemas, and result classes.
* **R8. Sidecar recognition**: Files ending in `.disposition.json` MUST be
  validated as `CheckpointDispositionRecord`-family records under their own
  historical schema catalog. They MUST NOT be validated as checkpoint records
  and MUST NOT be reported for missing checkpoint fields such as `status`.
* **R9. Namespace boundaries**: Active checkpoint storage, archived checkpoint
  storage, quarantine sidecars, audit logs, and future amendment storage MUST
  have explicit, documented boundaries. Recursive directory scans MUST apply a
  type allowlist rather than infer record type from the `.json` extension alone.

### Immutable Evidence and Additive Amendments

* **R10. Archive immutability**: Quarantined checkpoint bytes and their existing
  disposition sidecars MUST remain byte-for-byte immutable. A historical schema
  normalization MUST NOT rewrite, rename, replace, or delete the original
  evidence as part of this feature.
* **R11. Append-only amendment records**: GSD MUST support an additive amendment
  artifact that supplies a compatibility overlay for one archived record.
  The artifact MUST identify the target by repository-relative path, original
  SHA-256, record type, original schema identifier, and, when applicable, the
  historical producer generation.
* **R12. Assumption provenance**: An amendment that supplies or normalizes a field
  such as `status` MUST record the added value, the evidence used, every
  assumption applied, the operator or approved agent identity, the UTC action
  time, a reason, and a note describing why the value was selected.
* **R13. Schema migration provenance**: An amendment for a legacy `schema_version:
  0` or schema-less record MUST record the source schema and the target
  compatibility view. It MUST distinguish a read-only compatibility projection
  from a persisted schema migration so consumers do not misreport the original
  bytes as rewritten V1 data.
* **R14. Overlay-only resolution**: Scanner and recovery logic MUST combine the
  immutable original and the validated amendment only in memory to produce an
  explicit compatibility view. The original file MUST remain the evidence source;
  the amendment MUST remain a separate provenance source.
* **R15. Amendment integrity**: An amendment MUST be rejected when its recorded
  original hash no longer matches, when multiple conflicting amendments target
  one record, when a required field or assumption is missing, or when the
  selected schema does not support the proposed compatibility view.
* **R16. Idempotent and auditable application**: Applying the same valid amendment
  twice MUST be idempotent. The resulting report MUST show the original path and
  hash, amendment path and hash, source schema, compatibility view, operator,
  timestamp, and assumptions without requiring the original archive bytes to
  change.

### Recovery and Safety Semantics

* **R17. Live checkpoints remain fail-closed**: An unresolved, malformed, or
  ambiguous record in the live checkpoint namespace MUST continue to block the
  owning agent from starting a new shipment or resuming unrelated work. The
  historical compatibility feature MUST not bypass or automatically resolve
  live recovery state.
* **R18. Archived records use compatibility classification**: An archived
  quarantined record with no valid amendment MUST be reported as historical
  unresolved evidence, not as an active recovery checkpoint. It may be a gate
  only in an explicitly selected strict-archive audit mode. Default session
  startup MUST not confuse archived, already-dispositioned evidence with a live
  resume cursor.
* **R19. Compatibility states are explicit**: GSD MUST expose stable result states
  for at least `LIVE_ACTIVE`, `LIVE_TERMINAL`, `ARCHIVED_VALID`,
  `ARCHIVED_AMENDED`, `ARCHIVED_UNRESOLVED`, and `UNKNOWN_SCHEMA`. State selection
  MUST be deterministic and included in machine-readable scan output.
* **R20. Product-upgrade continuity**: GSD upgrades MUST preserve support for every
  schema previously declared supported. Removing a historical schema requires a
  documented compatibility policy, a release migration path, and a deliberate
  breaking-change decision; a routine scanner refactor MUST NOT invalidate older
  records.

## Success Criteria

* A GSD upgrade does not change the validation outcome of an unchanged historical
  record when its original schema remains in the supported catalog.
* A Checkpoint V0 or AutoHarness-era record is identified by its historical
  schema and validated with that definition, even when current Checkpoint V1 is
  stricter or has different required fields.
* A `.disposition.json` file is never counted as a checkpoint.
* The 16 archived checkpoint and sidecar pairs from the 2026-11-30 scan can be
  represented by append-only amendments, each with an explicit assumption note
  and original SHA-256, without changing any original archived byte.
* `gsd checkpoint scan` reports `ARCHIVED_AMENDED` for the amended records,
  preserves full audit details, and does not block startup because of
  successfully amended archive history.
* If a live checkpoint is malformed, ambiguous, or owned by an incomplete
  session, the scanner still blocks startup exactly as before.
* A missing, conflicting, or checksum-mismatched amendment produces a bounded
  structured failure and does not fall through to current-schema parsing.
* Installing a new GSD bundle retains every prior schema required by the
  compatibility matrix, and automated contract tests detect schema loss or
  accidental reinterpretation.

## Scope Boundaries

### In Scope

* GSD checkpoint scan and recovery classification behavior
* GSD schema packaging, version identifiers, and consumer installation
* AutoHarness and GSD checkpoint record compatibility
* Historical checkpoint, quarantine sidecar, and amendment record types
* Append-only amendment artifact shape and integrity rules
* Immutable archived evidence
* Operator and agent provenance for normalization assumptions
* CLI and machine-readable scan output
* Regression and compatibility tests across supported schema versions

### Out of Scope

* Automatic inference of a missing active checkpoint status
* Automatic repair or resumption of a live malformed checkpoint
* Rewriting or deleting quarantined checkpoint evidence
* General migration of all backlog artifact schemas
* Relaxing the closed namespace or validation rules for current Checkpoint V1
* Allowing unsupported future schema versions by default
* Changing backlog feature, task, or shipment lifecycle states

## Key Decisions

* **D1. Preserve original evidence**: Quarantined records and disposition
  sidecars remain immutable. Historical compatibility is represented through
  schemas plus additive amendments, not edits to archive files.
* **D2. Distinguish record type from schema version**: A disposition sidecar is
  not an old checkpoint. File type classification precedes schema resolution.
* **D3. Preserve a versioned schema catalog in product assets and consumer
  workspaces**: GSD must not retain only the newest struct and rely on the code
  version that happens to run today.
* **D4. No permissive fallback**: An unknown record is not accepted by ignoring
  fields. It receives an explicit unknown-schema state and requires a reviewed
  schema or amendment.
* **D5. Separate compatibility from lifecycle state**: A read-time amendment does
  not silently change the original record's disposition, status, or resumability.
  It supplies a named compatibility view and provenance for that view.

## Assumptions

* Existing quarantine archives are intended to remain durable audit evidence.
* The 16 archived pairs involved in shipment `223-S` were administratively
  quarantined before the current GSD scan, as shown by their sidecar records.
* Some pre-V1 records lack enough explicit metadata to infer every missing field
  deterministically. Those records require an operator-reviewed amendment rather
  than inference during scan.
* The GSD source release process can include non-executable JSON Schema or an
  equivalent canonical schema definition alongside installer and runtime code.
* The consumer workspace may cache or pin the catalog, but the GSD bundle remains
  the authoritative source for supported historical schemas.

## Outstanding Questions

### Resolve Before Planning

None. The product outcome is defined: historical schemas and immutable additive
amendments are required; in-place archive repair is not the selected model.

### Deferred to Planning

* The canonical amendment storage path and whether amendments live beside the
  archive or in a dedicated metadata directory
* Whether the schema catalog uses JSON Schema, versioned generated Go adapters,
  or both while preserving one canonical contract
* The exact CLI shape for previewing and applying amendments
* The source-format compatibility rules for AutoHarness versions that had no
  formal schema identifier
* Whether strict archive-audit mode is enabled per command, policy, or both
* The minimum supported historical release set for the first implementation

## Handoff

This proposal is intentionally not linked into this workspace's backlog. It is
ready to be carried into the source GSD workspace for stash inclusion and normal
GSD deliberation, planning, review, and harvest.

**BRAINSTORM_HANDOFF_READY**: path
`docs/product-specs/2026-11-30-checkpoint-historical-schema-compatibility-requirements.md`;
unresolved questions are deferred to planning; handoff target is source-GSD
backlog intake.

**GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED**: companion intent specification
`docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md`
settles all `Deferred to Planning` items via operator-approved decisions `D1`–`D15`
(including case-fold enum equivalence, `gsd checkpoint amend`, `backlogit`
producer-repair attestation + upstream `backlogit` handoff product-spec,
self-improvement-safe continuity checks, and GSD-native provenance resolution for
Stash `F6321F30`) and defines runnable failure-first acceptance checks `AC1`–`AC9`.
Stage `deliberate` and `impl-plan` for Stash `39B23187` + `F6321F30` MUST consume
both documents together as mandatory Option 1 delivery inputs.
