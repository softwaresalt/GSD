---
title: "Decided plan: Migrate graphtor-docs Capability Pack to kbdb and Harden MCP Read-Only and Workspace Conversion"
doc_type: decided-plan
status: shipped
created: 2026-10-28
supersedes: docs/archive/plans/2026-10-27-kbdb-capability-pack-migration-plan.md
shipment: 220-S
feature: 213-F
tasks: [213.001-T, 213.002-T, 213.003-T, 213.004-T]
deliberation_id: "045-DL"
merge_commit: 5797d0a208aa2627144d6f353681ed031bd79e8c
pr: 32
plan_review_verdict: PASS
---

# Decided plan: graphtor-docs to kbdb migration (`220-S` / `213-F`)

Consolidated from the hardened, multi-persona reviewed plan (verdict `PASS`, 2 review cycles: 2 P2 and 2 P3 findings raised in cycle 1, all remediated, none unresolved). The verbose original and its appended review are archived at `docs/archive/plans/2026-10-27-kbdb-capability-pack-migration-plan.md`; the standalone review is `docs/reviews/2026-10-27-kbdb-capability-pack-migration-plan-review.md`.

## Decision

Deliberation `045-DL` (Option B): canonicalize the external documentation-retrieval pack as `kbdb` (`kbdb` binary, `.kbdb/`, `kbdb` MCP server) across the capability-pack registry, JSON schemas, Go packages, templates, installed mirrors, startup scripts and docs, while tolerating legacy `graphtor-docs` without blocking. Covers stash `FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`.

## Implementation units

| Unit | Task | Scope |
| --- | --- | --- |
| U1 | `213.001-T` | Registry, schemas (with versioned mirrors) and Go packages `internal/schemacontracts`, `internal/verifyworkspace`, `internal/deploy`, `internal/testgraph`; legacy `graphtor-docs` alias tolerance; `resolveSourceTemplate` maps the legacy instruction template path to the `kbdb` template. |
| U2 | `213.002-T` | Rename the instruction template and installed mirror to `kbdb`; migrate templates, mirrors, `start.ps1`/`start.sh` (sidecar check accepts `kbdb` and legacy `graphtor-docs`), `.gsd/` config, profile and manifest with refreshed LF-normalized checksums; bump the constitution version 1.1.0 to 1.1.1. |
| U3 | `213.003-T` | Restore the `--read-only` shim posture in `.mcp.json` (`77052F07`); harden `scripts/convert-to-kbdb.ps1`: shared containment and ancestor reparse-point guard applied before every read and write, including MCP candidate files and `.kbdb/config` YAML (`AFB84344`), dual executable-name pairs (`C8C7198D`), anchored `.gitignore` rewrites (`9D61A77E`); regression tests in `internal/verifyworkspace/kbdb_conversion_test.go`. |
| U4 | `213.004-T` | Active operator documentation and `CHANGELOG.md`, preserving the historical provenance boundary. |

Dependency order: U1, then U2 and U3, then U4 (U4 depends on U2 and U3).

## Protected invariants

* `INV-KBDB-1`: supported pack set is exactly `agent-engram`, `backlogit`, `kbdb`.
* `INV-KBDB-2`: legacy `graphtor-docs` in a target `.gsd/` file yields non-blocking warnings and migration proposals; `gsd install --packs` normalizes it to `kbdb` with `LEGACY_PACK_ALIAS`.
* `INV-KBDB-3`: `.mcp.json` runs `kbdb serve --read-only` through the shim; startup scripts run `kbdb sync` first.
* `INV-KBDB-4`: `convert-to-kbdb.ps1` never reads, writes or renames through a symlink, junction or path outside the workspace root.
* `INV-KBDB-5`: historical provenance directories are not modified by the migration.
* `INV-KBDB-6`: no unresolved placeholders; 88 rendered, 12 skipped, 0 `user-modified` manifest entries.

## Verification, risk and rollback

* Risk: `moderate` (contract, schema and manifest-tracked template changes); no runtime service surface.
* Checks: `go test ./...`, `gsd verify-workspace --workspace . --gsd-home . --json` (0 blockers, 0 strict schema blockers, 0 unresolved), CI `test`, `markdownlint`, `topology-check`, `ci-gate`.
* Rollback trigger: contract or `verify-workspace` regression traced to this change; procedure: revert merge commit `5797d0a`.

## Rejected alternatives

Option A (hard cutover with legacy `graphtor-docs` treated as a strict schema blocker) and Option C (keep `graphtor-docs` canonical, add `kbdb` only as a CLI alias), both rejected in `045-DL`.
