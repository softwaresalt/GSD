---
title: "Product Spec - Backlogit Checkpoint Repair Attestation Requirements"
description: "Handoff requirements for backlogit-owned checkpoint repair and GSD-readable checkpoint-repair-attestation-v1 evidence."
doc_type: spec
source: "docs/product-specs/2026-12-03-backlogit-checkpoint-repair-attestation-requirements.md"
date: "2026-12-03"
handoff_target: "softwaresalt/backlogit"
scope: handoff
handoff_status: ready_for_implementation
source_research:
  - "docs/product-specs/2026-12-03-historical-checkpoint-schema-compatibility-intent.md"
  - "docs/plans/2026-12-03-historical-checkpoint-schema-compatibility-plan.md"
  - "schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json"
  - "internal/checkpoint/types.go"
  - "internal/checkpoint/scan.go"
requirement_ids:
  - "D8"
  - "D9"
  - "AC6"
---

# Backlogit Checkpoint Repair Attestation Requirements

## Purpose

This specification hands the checkpoint repair-writer requirement to
`softwaresalt/backlogit`. Backlogit owns the backlog root and may repair bytes
that it previously wrote. GSD remains a read-only consumer of backlogit
checkpoint storage and only validates the repair evidence supplied by the
producer.

The contract lets GSD connect an original raw-byte SHA-256 to the current raw
bytes of a repaired record without rewriting, deleting, or repairing backlogit
files itself. The contract is additive: existing checkpoint bytes remain the
evidence source, and the repair attestation records how the producer changed
them.

## Ownership Boundary

* Backlogit MAY repair files it owns under
  `<backlog_root>/archive/checkpoints/`.
* Backlogit MUST NOT repair or reinterpret live
  `<backlog_root>/checkpoints/` recovery state as part of this flow.
* GSD MUST NOT write backlogit checkpoint or repair-attestation files.
* A repair attestation is evidence of a physical byte transition, not a
  checkpoint schema migration and not a lifecycle-state override.
* Amendments, disposition sidecars, and repair attestations are distinct
  evidence types with distinct namespaces.

## Canonical Storage Contract

For an attestation whose `target_path` is
`archive/checkpoints/<rel-path>`, the sole authoritative output location is:

```text
<backlog_root>/archive/checkpoint-repairs/<rel-path>.repair.json
```

`<rel-path>` is the exact slash-separated path after the
`archive/checkpoints/` prefix, including the target filename. For example:

```text
archive/checkpoints/checkpoint-20261203-010203.json
```

maps to:

```text
<backlog_root>/archive/checkpoint-repairs/checkpoint-20261203-010203.json.repair.json
```

Backlogit MUST preserve the relative directory shape. It MUST NOT place a
`.repair.json` file beside the target in `archive/checkpoints/`, under live
`checkpoints/`, or at an alternate metadata location. A repair-attestation file
MUST identify exactly one target and a target MUST have at most one canonical
attestation file.

## Schema Contract

The canonical producer contract is
`schemas/checkpoints/checkpoint-repair-attestation/1.0.0.schema.json`. The JSON
root is a closed object: unknown top-level properties, unknown `hops[]`
properties, and unknown `trust_anchor` properties are invalid.

### Top-Level Properties

| Property | Required | Contract |
|---|---|---|
| `schema_id` | yes | Constant string `checkpoint-repair-attestation`. |
| `schema_version` | yes | Constant string `1.0.0`. |
| `target_path` | yes | Canonical slash-separated repository-relative path to one archived checkpoint or disposition sidecar. It MUST start with `archive/checkpoints/`, MUST be at most 1024 characters, MUST NOT contain a backslash, NUL/control character, or `..` path component, and MUST name one real regular file. |
| `target_record_type` | yes | `checkpoint` or `disposition_sidecar`. It classifies the target; it does not grant permission to treat either type as the other. |
| `hops` | yes | Array of 1 through 64 repair-hop objects. Hops are retained in append order and are never rewritten or reordered. |

There are no other top-level properties.

### `hops[]` Required Properties

| Property | Contract |
|---|---|
| `hop_index` | Integer greater than or equal to zero. Backlogit emits zero-based, contiguous indices in append order (`0`, `1`, ...). |
| `producer` | Constant string `backlogit`. |
| `producer_version` | Non-empty producer release string, 1 through 64 characters. It identifies the backlogit version that performed this repair. |
| `pre_repair_sha256` | Lowercase hexadecimal SHA-256 of the target's exact raw bytes immediately before the repair; exactly 64 characters. It MUST be computed before JSON parsing or newline normalization. |
| `post_repair_sha256` | Lowercase hexadecimal SHA-256 of the target's exact raw bytes after the repaired file is atomically installed; exactly 64 characters. |
| `repair_kind` | Exactly one of `newline_normalization`, `truncated_json_recovery`, `encoding_utf8_repair`, or `structural_format_repair`. |
| `repair_reason` | Non-empty bounded explanation, 1 through 2048 characters. It MUST state the concrete physical defect repaired without embedding sensitive checkpoint contents. |
| `repaired_at_utc` | RFC 3339 `date-time` string ending in `Z`. A local offset is not valid for this contract. |

### `hops[]` Optional Properties

| Property | Contract |
|---|---|
| `notes` | Optional operator- or producer-safe note of at most 2048 characters. It MUST NOT contain raw checkpoint content, secrets, credentials, or complete malformed JSON. |
| `trust_anchor` | Optional reserved object for a future authenticated-attestation extension. In v1 it is unauthenticated evidence and MUST NOT be presented as a signature-verification result. |

### `trust_anchor` Properties

All `trust_anchor` properties are optional in the v1 schema, but the object remains
closed. A partial object is valid; an omitted `trust_anchor`, an empty object,
and independently supplied optional fields all remain unauthenticated v1
evidence. A non-object value, unknown property, wrong type, or present
non-conforming value is malformed. GSD MUST report
`trust_anchor_verified: false` for every v1 combination, including partial
objects.

| Property | Contract |
|---|---|
| `scheme` | Non-whitespace string of 1 through 128 characters naming a future authentication or signature scheme. |
| `key_id` | Non-whitespace string of 1 through 128 characters naming the key intended by that future scheme. |
| `signature` | Non-whitespace string of 1 through 4096 characters carrying the future scheme's signature representation. |

Backlogit v1 writers SHOULD omit `trust_anchor` unless the containing value is
deliberately reserved for a future verifier. Supplying one now does not make the
attestation cryptographically trusted.

## V1 Trust Boundary

Version 1 is a local-producer continuity contract, not an authenticated
signature format. GSD verifies all of the following:

1. The JSON instance conforms to the closed v1 schema.
2. `producer` is exactly `backlogit`.
3. `target_path` resolves through the configured backlog root to one canonical
   regular file under `archive/checkpoints/`.
4. Every hash transition uses lowercase 64-character SHA-256 values.
5. The first `pre_repair_sha256`, every adjacent
   `post_repair_sha256 -> pre_repair_sha256` link, and the last
   `post_repair_sha256` agree with the evidence chain expected for the target.
6. Existing hops remain byte-logically unchanged and in contiguous append
   order.

The literal producer string is the complete v1 producer assertion. There is no
implicit authentication, PKI, remote trust, or identity proof. `trust_anchor`
reserves extension space; it is not a v1 verification mechanism. GSD may report
`trust_anchor_verified: false` for v1 records.

## Atomic Repair-and-Attest Sequence

Backlogit MUST perform each physical repair with the following ordered
sequence.

1. Resolve the target under the pinned `<backlog_root>` and reject symlinks,
   `..` traversal, cross-root paths, option-like or drive-qualified paths,
   directories, and non-regular files.
2. Open the target once under the pinned path and read its bounded raw bytes.
   Compute `pre_repair_sha256` from those bytes before JSON parsing, UTF-8
   conversion, or newline normalization.
3. Derive the repaired bytes in memory. If the resulting raw bytes are
   byte-identical to the original bytes, make no target write and append no
   repair hop.
4. Write the repaired target to a unique temporary file in the target directory
   using the workspace's atomic-write primitive. Flush and close it before
   replacement. Replace the target atomically only after a same-file and
   pre-hash recheck proves that the source bytes did not change concurrently.
5. Read the installed target through a pinned path and compute
   `post_repair_sha256` from its exact raw bytes. If this value differs from the
   repaired in-memory bytes, do not append a hop and report the torn or
   concurrent transition as an error.
6. Build the next hop with `hop_index` equal to the existing hop count and
   `pre_repair_sha256` equal to either the original pre-repair hash or the
   preceding hop's `post_repair_sha256`.
7. Append the hop by writing a complete replacement attestation to a temporary
   file in the canonical repair directory, validating that replacement against
   schema `1.0.0`, and atomically renaming it into place. Existing hops MUST be
   preserved verbatim as JSON values and MUST never be rewritten or omitted.
8. Reopen and validate the completed attestation. If final verification fails,
   report the repair as incomplete and fail closed; do not conceal or delete the
   target-byte transition.

Target replacement and attestation replacement are two atomic file operations;
they cannot be one filesystem transaction. If a crash occurs after target
replacement but before attestation publication, the changed target is
deliberately unattested. GSD MUST NOT guess the missing transition. Backlogit
may finish that transition only by recovering the captured pre-hash, post-hash,
target identity, and hop data and publishing the canonical attestation before
claiming repair completion.

## Repair Selection

`repair_kind` identifies the physical transformation:

* `newline_normalization`: only changes line-ending bytes.
* `truncated_json_recovery`: restores a syntactically or physically truncated
  JSON document using producer-owned recovery evidence.
* `encoding_utf8_repair`: restores valid UTF-8 byte sequences.
* `structural_format_repair`: repairs a physical formatting or structural defect
  without inventing checkpoint lifecycle state.

Backlogit MUST select the narrowest truthful value. Repair MUST NOT silently
invent a missing live status, change a terminal checkpoint decision, or
normalize the semantic meaning of a historical record. A semantic repair that
cannot be represented by one of these physical defect classes is out of scope
and requires a separate reviewed amendment mechanism.

## GSD Continuity Verification

GSD consumes this contract through a pure read-time Continuity Resolver:

1. Classify the record by file type and archive namespace before JSON parsing.
2. Hash the current target bytes before parsing.
3. Load the one canonical attestation selected from `target_path`.
4. Validate all fields and every hop against v1 schema.
5. Verify that each adjacent hash transition is connected:
   `hop[N].post_repair_sha256 == hop[N+1].pre_repair_sha256`.
6. Verify that the chain's final post-hash equals the target's current raw-byte
   SHA-256.
7. Resolve the original evidence hash and later amendment/sidecar hashes
   through the verified chain without changing target bytes.
8. Report bounded hash, path, record type, hop count, and v1 trust metadata. Do
   not include raw checkpoint content or malformed bytes in machine output.

Missing, orphaned, duplicate, conflicting, path-mismatched, schema-invalid,
producer-invalid, hash-disconnected, or stale attestations fail closed. A GSD
scan MUST NOT reinterpret an unattested byte change as repaired evidence or fall
through to current-schema parsing.

## Cross-Tool Acceptance Criteria

Backlogit implementation is accepted when:

* Repairing an owned archived checkpoint writes exactly one canonical
  `<rel-path>.repair.json` under `archive/checkpoint-repairs/`.
* The attestation validates against v1 with every required top-level and hop
  property present and every optional property bounded as specified.
* The first `pre_repair_sha256` equals the target's pre-repair raw bytes and the
  last `post_repair_sha256` equals the atomically installed target bytes.
* Reapplying the same repair to byte-identical input is a no-op and emits no
  duplicate hop.
* A second distinct repair appends one connected hop without altering previous
  hops.
* All four `repair_kind` values are exercised by producer tests or explicitly
  rejected when their prerequisite recovery evidence is unavailable.
* Producer tests cover crash recovery between target replacement and
  attestation publication, concurrent target replacement, symlink and traversal
  rejection, and invalid/noncanonical storage paths.
* GSD `gsd checkpoint scan` validates the chain and preserves the original
  evidence hash while reporting the repaired target through the declared
  continuity transition.
* GSD rejects orphan attestations, misplaced attestations, duplicate target
  mappings, broken chains, unexpected producers, wrong schema versions, and
  unattested target-byte changes.
* No machine-readable report includes raw checkpoint payload bytes, credentials,
  or secret fixtures.

## Non-Goals

* GSD-side repair of backlogit-owned files.
* Live checkpoint auto-repair or automatic resumption.
* Authenticated signatures or PKI trust in v1.
* Checkpoint semantic migration, amendment authoring, or lifecycle-state
  normalization through this producer-repair contract.
* A relocation or deletion workflow for the original archived evidence.
