---
title: "Compacted 237-S / 230-F Stage and Ship memory"
doc_type: memory
date: "2026-11-11"
shipment_id: "237-S"
feature_id: "230-F"
observed_revision: "d000b636c8cd0ee9b65a87aa524f2ec01f5e656a"
---

# 237-S / 230-F Compacted Memory

## Completed Scope

Stage harvested five requests into four tasks: contained installed-artifact
reads and LF-normalized checksums, verified SyncMain three-way restore,
LF/gate regression coverage, and YAML engine-compatibility configuration.
The parent specification `EF9402A4` remains available for subsequent waves.
Stage's detailed planning and source-provenance history is preserved in
the archived original, not rewritten by Ship.

Staging PR #83 merged as `adde230908189793939a8de99f0decf0932ffeb6`.
PR #84 merged U1–U3 as `131cd075d6d8fac5a447600e629d5b789868f4ed`,
with code head `b84d4fbf8daac22bfa9b2c09f4e89b12f8a67f9f`.
PR #85 merged U4 as `d000b636c8cd0ee9b65a87aa524f2ec01f5e656a`,
with code head `cc9525c65e5059139257e90b62164c6505065a0d`.
Compiled engine defaults remain 1.11/1.12; repository YAML enables 1.13.
Any historical contrary Stage summary remains a captured Stage follow-up,
not the current technical contract.

## Closure Outcome and Lessons

The rebuilt CLI classified CASCADE with a VERIFIED 1.13.0 CLI engine.
Pre-reconcile and Step 0(d) agreement passed. The separately authorized
destructive close exited 0 with native postconditions pass. Feature,
four tasks, and shipment are archived; shipment archived status is shipped.
No stash entry, plan, decision, review, or linked deliberation was archived
by Ship.

A worker's extra raw index-hash assertion paused on the engine's staged
shipment rename. That target mutation was accepted; cascade was not rerun.
The original queue-path lock had been released, and reacquisition refused
the now-absent target. Completion held a normal advisory lock on the
archive-resident shipment. This disclosed lock-path/lifetime deviation
does not recreate continuous pre-close custody.
Empty-set disposition finished with byte/location/index invariance pass;
post-mode returned PROCEED, with zero archive deletions.

The immutable evidence and canonical operational record are
`docs/closure/evidence/237-S-230-F-close-evidence.json` and
`docs/closure/237-S-230-F-post-merge-closure.md`.
They do not contain their own commit identity. Current closure-PR review,
checks, authorization, and merge state belong to its mutable GitHub record.

Known hosted-review lessons: validate lexical paths before cache lookup;
make merge-file scratch paths absolute; discover registry-only workspaces;
dereference YAML aliases; validate layers atomically; preserve independent
flat/nested restriction semantics. The last remains accepted residual risk,
not a completed fix. Full implementation validation and operator waivers
are recorded in the historical runtime reports.

## Retained Follow-ups and Boundaries

`5C1888FB`, `28320D0E`, `399B5BEE`, `45CCBF59`, `264A3836`,
`A20B041A`, and `5A8ADF7B` remain active and unchanged.
Stage owns data-currency, provenance, source-count, and separate-scope
triage. Run this release's CLI checks from the target repository cwd.
Lint is tooling-blocked, not claimed passing. KBDB failures are waived;
TEMP/TMP are unchanged. Three foreign reference paths remain excluded.

## Archived Originals

- `docs/archive/memory/2026-11-11-stage-237-s-line-ending-checksum-containment-sync-main.md`
- `docs/archive/memory/2026-11-11-ship-237-s-line-ending-checksum-containment-sync-main.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
Archive text is preserved with the repository's required LF normalization.
This summary is historical knowledge, never an automatic recovery cursor.
