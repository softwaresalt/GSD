---
title: "Backlogit engine-line verification runbook"
description: "Runbook for probing a candidate backlogit engine line before it may join the verified cascade engine-semantics set."
ms.date: 2026-11-22
ms.topic: how-to
keywords:
  - gsd
  - backlogit
  - engine semantics
  - cascade close
  - compatibility
---

> **Navigation**: [README](../README.md) · [Backlogit Compatibility Matrix](backlogit-compatibility-matrix.md) · [Backlog Integration](backlog-integration.md)

## Purpose

The P-015 cascade close path (`CASCADE`) is permitted only on a backlogit
engine line whose archive and ship semantics were verified against engine
source and tests. The sole active verified line is `1.13` (`1.13.0`,
commit `5d47e8d`). Lines `1.10`, `1.11`, and `1.12` are retired historical
provenance and MUST NOT authorize a close. **Never widen the set by version
number alone.**

## Single source of truth

Four artifacts must always name the same verified set and are changed together:

1. The variable `VerifiedCascadeEngineMinorLines` in
   `internal/gates/engine_registry.go` (currently `[]string{"1.13"}`),
   together with the per-entry `VerifiedMinorLines` of
   `BacklogitEngineCompatibilityRegistry` in the same file.
2. The P-015 verified-lines token (see the final section) in
   `templates/policies/workflow-policies.md.tmpl` and its installed copy
   `.github/policies/workflow-policies.md` (currently `1.13`).
3. The `shipment-reconcile` skill, `templates/skills/shipment-reconcile/SKILL.md.tmpl`
   and its installed copy `.github/skills/shipment-reconcile/SKILL.md`.
4. `.gsd/config.yaml`, whose `backlog.verified_cascade_minor_lines` and
   `backlog.verified_minor_lines` lists remain pinned to the same `1.13` line.

The gate function is `AssessCascadeEngineSemantics` (`internal/gates/engine_registry.go`), and
`SelectClosePath` composes it with the classifier verdict. A close consults the
contemporaneous CLI engine probe (`ProbeBacklogitVersionFunc`, which runs
`backlogit version --no-update-check --format json`) and records its
`probe_surface`, `version`, `commit`, and `engine_verdict` in the `pre_close`
evidence record, along with `classifier_verdict`, `qualifying_feature_ids`,
`engine_semantics`, `close_path_selection`, `linked_deliberation_disposition`,
and `out_of_manifest_descendants`. Any result other than
`VERIFIED` (unverified line, unreleased or unparseable build, stale probe, or a
probe of a different surface) selects `SAFE_CLOSE` with reason
`ENGINE_SEMANTICS_UNVERIFIED`. This fallback applies to initial path selection
only. Once `CASCADE` has been selected and recorded, a changed or failed
revalidation halts the close; it is never a permission to switch to `SAFE_CLOSE`.

## Probe procedure

1. Install or build the candidate backlogit. Only a released build can qualify.
   A pre-release, `+dirty`, or `-N-gSHA` development build is rejected before
   the minor line is checked and stays unverified whatever the comparison
   shows; the procedure qualifies a future released line, never such a build.
2. Create a throwaway workspace (never this repository's `.backlogit/`) with a
   small shipment whose manifest lists only the feature and its intended tasks.
   Create an already-archived `parent_id` descendant and a linked deliberation
   outside the manifest, so they are non-members.
3. Run `gsd shipment cascade-close --classify-only --shipment <S>
   --feature <F> --sha <40-hex merge sha> --workspace <throwaway path> --json`
   against the throwaway workspace (all four arguments are required), and run
   the engine version probe on the same surface (CLI or MCP) that the close
   path will invoke.
4. Compare the candidate's `ArchiveItem` and `ShipShipment` cascade semantics with
   the repository-pinned `v1.13.0` / `5d47e8d` facts in
   `internal/gates/engine_registry.go` and this runbook's **Verified lines**
   record:
   * an already-archived out-of-manifest `parent_id` descendant is left untouched;
   * a linked deliberation that is not an explicit manifest member is left
     independent;
   * `ArchiveItem` side effects (linked stash archival) are unchanged.
5. Only if every comparison matches, update `VerifiedCascadeEngineMinorLines` and the
   affected `BacklogitEngineCompatibilityRegistry` entries, the P-015 token,
   `.gsd/config.yaml`, and the `shipment-reconcile` skill in one change, and extend
   the pin tests in `internal/gates/engine_registry_test.go`.
6. Record the probe (version, commit, surface, comparison result) in
   [Backlogit Compatibility Matrix](backlogit-compatibility-matrix.md).

If any comparison differs or cannot be performed, leave the line unverified.
Closes then use `SAFE_CLOSE`.

## Verified lines

| Line | Release | Engine commit | Verification |
|---|---|---|---|
| `1.13` | `1.13.0` | `5d47e8d` | Active verified line. Probed on the CLI surface on 2026-11-22 with throwaway `050-S` / `050-F` / `050.001-T`, an archived out-of-manifest `050.002-T`, an unlisted `001-DL`, and a single-artifact `060-T` archive; flat-cascade membership boundaries and single-artifact effects matched the registry assumptions. |

Lines `1.10`, `1.11`, and `1.12` remain historical provenance for earlier
probes only. They are retired from `VerifiedCascadeEngineMinorLines` and every
entry in `BacklogitEngineCompatibilityRegistry`; installed builds on those
lines report `UNVERIFIED`.

`VerifiedCascadeEngineMinorLines` in `internal/gates/engine_registry.go` lists
exactly these lines. `gsd verify-workspace` reports an installed backlogit
outside them through the advisory `backlogit_engine_compatibility` check (see
the [Backlogit Compatibility Matrix](backlogit-compatibility-matrix.md)).

## Verified set

Verified engine-semantics lines: `1.13`
