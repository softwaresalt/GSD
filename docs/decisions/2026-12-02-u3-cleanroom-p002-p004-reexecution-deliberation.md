---
title: "Architectural Deliberation: Cleanroom P-002/P-004 Pre-Implementation RED-to-GREEN Re-Execution of U3 (244.003-T -> 244.017-T) in Shipment 251-S (Stash 8FE6855A)"
description: "Mandatory P-021 C6 deliberation over deferred scope expansion stash 8FE6855A: preserve P-002 Stage/harness-architect label separation, forbid retroactive backfill of archived 244.003-T, and authorize cleanroom superseding task 244.017-T (U17 / U3-R) under 244-F and active shipment 251-S."
topic: "How should Stage resolve archived task 244.003-T's missing harness-ready label and unrecorded pre-implementation P-004 whole-suite RED evidence on internal/gates/engine_registry.go while honoring P-002, P-004, P-007, P-010, and P-021?"
depth: "lightweight"
decision_status: "decided"
promoted_to: "plan"
doc_type: "decision"
source: "docs/decisions/2026-12-02-u3-cleanroom-p002-p004-reexecution-deliberation.md"
date: "2026-12-02"
source_stash:
  - "8FE6855A"
linked_artifacts:
  - "docs/plans/2026-11-29-single-binary-install-bootstrap-plan.md"
  - "docs/reviews/2026-11-29-single-binary-install-bootstrap-plan-review.md"
  - "docs/product-specs/2026-11-29-single-binary-install-bootstrap-intent.md"
compound_refs:
  - "docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md"
  - "docs/compound/2026-08-18-p015-cascade-classifier-override-deviation.md"
tags:
  - "p-002"
  - "p-004"
  - "p-010"
  - "p-021"
  - "harness-architect"
  - "251-s"
  - "244-f"
---

# Architectural Deliberation: Cleanroom `P-002`/`P-004` Re-Execution of `U3` (`244.003-T` -> `244.017-T`) in Shipment `251-S` (`8FE6855A`)

## Problem Frame & `P-021 C5/C6` Audit

In Run 1 (`ship-251-s-dark-1`) of active Shipment **`251-S`** (`244-F`, `feat/single-binary-install-bootstrap`), Task **`244.003-T`** (`U3`, `c9a4826`) implemented the `"1.13+"` (`>= 1.13.0, < 2.0.0`) same-major released SemVer floor in `internal/gates/engine_registry.go` (`internal/gates/engine_registry_test.go`, `internal/shipmentclose/shipmentclose_test.go`) without first invoking `harness-architect` to record pre-implementation canonical whole-suite `go test ./...` RED evidence and apply `harness-ready`. `_Ship` (`ship-251-s-dark-20`) halted at `.backlogit/checkpoints/checkpoint-20261202-181404.json` and captured Stash **`8FE6855A`** (`DEFERRED SCOPE EXPANSION: STAGE-HARVEST-HARNESS-READY`).

### Mandatory `P-021 C5/C6` Audit

* **Obligation (A) — Unconditional Duplicate Scan**: Scanned active `.backlogit/stash.jsonl`, archived `.backlogit/archive/stash.jsonl`, and `docs/closure/*.md` residual-risk records — **zero duplicates** for `244.003-T`'s missing `P-002`/`P-004` RED evidence / `harness-ready` disposition (`8FE6855A` is the unique capture).
* **Obligation (B) — Source-Ref Reconciliation**: `shipment=251-S`, `feature=244-F`, `originating_task=244.003-T`, `superseding_task=244.017-T`, `observed_revision=58330130c71d30e9983c6df65a05ac611caee2be` (code anchor `fd6fb3f20690fe25a40d24a2abc4235575ce0aab`), `pr=N/A`, `review_thread=N/A`, `DISCOVERY-STATUS: RECONCILED`.

## Research Findings

1. **`P-002` / Stage Step 4.3 Role Separation**: Stage MUST declare exactly one `harness-surface:*` label (`harness-surface:harness-architect` for production Go code) at harvest time and is explicitly forbidden from applying `harness-ready` or `harness-verification-gated`. Only `harness-architect` (invoked by `_Ship` prior to implementation) may apply `harness-ready` after verifying compilation (`go build ./...`, `exit 0`) and whole-suite RED (`go test ./...`, `exit != 0` with every roster marker failing).
2. **`P-004` / `P-007` Archive Non-Fabrication**: Archived `.backlogit/archive/244.003-T.md` (`status: done`, `commit: c9a48260e6fcf60c3819c2de53b086665ee05af2`) must not be backfilled with `harness-ready` or fabricated RED evidence.
3. **Post-`c9a4826` Branch Coupling & Probe Sanitization Inspection**: Commit `1def970` (Cycle 6) added `SanitizedRuntimeProbeEnvironment()` and wired `cmd.Env = SanitizedRuntimeProbeEnvironment()` inside `ProbeBacklogitVersionCLI` (`internal/gates/engine_registry.go:829`), while Cycle 7 `fafc8b6a` restored `internal/shipmentclose/close_bundle.go:794` to `gates.SanitizedGitEnv()`, leaving `ProbeBacklogitVersionCLI` as the sole caller of `SanitizedRuntimeProbeEnvironment()`, and `c554d21` added a GoDoc clarification on `LoadWorkspaceEngineCompatibility`. Therefore, `244.017-T` MUST pin the pre-reset `HEAD` (`fd6fb3f20690fe25a40d24a2abc4235575ce0aab`) copy of `internal/gates/engine_registry.go`, retain BOTH `func SanitizedRuntimeProbeEnvironment()` AND `cmd.Env = SanitizedRuntimeProbeEnvironment()` inside `ProbeBacklogitVersionCLI` (plus the `c554d21` GoDoc) across RED and GREEN, verify `git diff fd6fb3f20690fe25a40d24a2abc4235575ce0aab -- internal/gates/engine_registry.go` is empty at GREEN completion, and include an env-stripping assertion in `TestEngineRegistryProbeBacklogitVersionCLI` (`internal/gates/engine_registry_test.go`).
4. **`P-004` Production-Stub Origin, Structured Runner Events & Shared `owned_paths_digest` Refresh**:
   * Every expected-RED roster test MUST exercise an explicit compilable production RED-phase stub on its own behavior path in `internal/gates/engine_registry.go` (`const MinBacklogitVersion = ""`, `matchesEngineLineSpec` stubbed to exact `"X.Y"` only / returning `false` on `"+"` and `">="` floor specs, and `min_version` / `min_cascade_version` stubbed in `decodeEngineCompatibilityLayer` without floor normalization).
   * `harness-architect` Steps 5.1–6 require invoking `go build ./...` (`exit 0`, `Compilation: PASS`) and the exact canonical whole-suite command `go test ./...` with no runner substitution (`exit != 0`, `Red Phase: CONFIRMED`, where Go flushes `--- FAIL: <TestName>` + each `244.017-T:<TestName>` marker on the failing `internal/gates` and `internal/shipmentclose` packages), then applying `harness-ready` + `harness_status: scaffolded` and persisting the Step 6 `P-004` RED evidence record into `244.017-T`'s `Implementation Notes` before GREEN (note: `gsd gate cadence-check --mode red-receipt --input` caps `--input` at `1 MiB` and is therefore not used for 38-package whole-suite `-json` streams).
   * Because `244.003-T` (`U3`) and `244.017-T` (`U17`) share the same 3-file budget, committing `244.017-T`'s test-file updates changes the `HEAD` blob digest checked by `gsd workflow pre-pr` across all `251-S` tasks; after `244.017-T` reaches GREEN and commits, `_Ship` MUST record fresh gitignored `.gsd/runtime/` `task-finish` and `rubber-duck-receipt` receipts for BOTH `244.017-T` AND `244.003-T` at the new `HEAD` without touching `.backlogit/archive/244.003-T.md` or `.backlogit/logs/244.003-T.jsonl`.

## Options Evaluated

### Option A: Authorize Cleanroom Superseding Re-Execution Task `244.017-T` (`U17` / `U3-R`) in `251-S` & Preserve `P-002` Stage Label Boundary (Recommended)

* **Description**: Keep Stage's `P-002` rule intact (Stage applies `harness-surface:harness-architect`, never `harness-ready`), leave archived `244.003-T` (`done`) un-backfilled, update `docs/plans/2026-11-29-single-binary-install-bootstrap-plan.md` to `revision: 4` adding Unit `U17` (`244.017-T`), harvest `8FE6855A` into `244.017-T` (`supersedes` `244.003-T`, claim-assigned to `251-S`), and have `_Ship` execute genuine cleanroom `c9a4826^` baseline -> `harness-architect` whole-suite RED -> `harness-ready` -> GREEN restoration on the 3 `U3` files.
* **Pros**: Produces genuine, auditable `P-002`/`P-004` whole-suite RED and GREEN evidence without fabricating history or violating `P-002` role separation; mirrors the proven `d7a0de7` (`244.016-T`) Stage addendum pattern.
* **Cons**: Requires one bounded `S` (`low` complexity) re-execution task in `251-S`.
* **Effort / Fit**: `low` / Exact fit.

### Option B: Retroactively Backfill `harness-ready` on Archived `244.003-T`

* **Description**: Edit `.backlogit/archive/244.003-T.md` to add `harness-ready` without pre-implementation RED evidence.
* **Pros**: Zero code steps.
* **Cons**: Directly violates `P-004`, `P-007`, `_Ship` checkpoint `checkpoint-20261202-181404.json`, and `8FE6855A`.
* **Effort / Fit**: Disqualified.

### Option C: Have Stage Apply `harness-ready` During Harvest

* **Description**: Change Stage harvest to apply `harness-ready` alongside `harness-surface:harness-architect`.
* **Pros**: None.
* **Cons**: Directly violates `P-002` and Stage Step 4.3 (`only harness-architect applies a route label` after whole-suite RED verification).
* **Effort / Fit**: Disqualified.

## Trade-off Comparison

| Criterion | Option A (Cleanroom `244.017-T` Re-Execution) | Option B (Archive Backfill) | Option C (Stage Applies `harness-ready`) |
|---|---|---|---|
| `P-002` & `P-004` Compliance | Full (genuine pre-impl RED + `harness-architect` label) | Violates `P-004` & `P-007` | Violates `P-002` |
| Historical Archive Integrity | Preserved (`244.003-T` untouched, `supersedes` link) | Mutates archived record | N/A |
| `251-S` Unblocking | Immediate & deterministic | Rejected by audit | Rejected by `T1` / `P-002` |

## Decision

Adopt **Option A**: promote `8FE6855A` into `docs/plans/2026-11-29-single-binary-install-bootstrap-plan.md` (`revision: 4`) as Unit **`U17`** (**`244.017-T`**, `U3-R`), harvest `8FE6855A` under **`244-F`** with `harness-surface:harness-architect`, wire `244.017-T --supersedes--> 244.003-T` without mutating `244.003-T`'s body or `done` status, and add `244.017-T` to active Shipment **`251-S`** (`status: active`, `scheduler_baseline_claim: "251-S"`).

## Rejected Alternatives

* **Option B** is rejected because fabricating or backfilling RED readiness on an archived task violates `P-004` and `P-007`.
* **Option C** is rejected because Stage applying `harness-ready` before `harness-architect` runs whole-suite RED would defeat the `P-002` role-separation invariant.

## Unresolved Questions

* Post-`251-S` future harness improvement (outside `251-S` installer scope): whether `gsd workflow task-finish` or `SkillC` should deterministically refuse completion of a `harness-surface:harness-architect` task when `harness-ready` is absent from its backlogit labels.

## Risks and Mitigations

* **Risk — Silent regression of `ProbeBacklogitVersionCLI` environment sanitization (`1def970`)**: Because `fafc8b6a` restored `close_bundle.go:794` to `gates.SanitizedGitEnv()`, `ProbeBacklogitVersionCLI` (`engine_registry.go:829`) is the sole caller of `SanitizedRuntimeProbeEnvironment()`. Mitigated by pinning pre-reset `fd6fb3f` `engine_registry.go`, retaining both `SanitizedRuntimeProbeEnvironment()` and `cmd.Env = SanitizedRuntimeProbeEnvironment()` across RED and GREEN, verifying `git diff fd6fb3f20690fe25a40d24a2abc4235575ce0aab -- internal/gates/engine_registry.go` is empty at GREEN completion, and adding an env-stripping subtest in `TestEngineRegistryProbeBacklogitVersionCLI`.
* **Risk — Missing RED roster record or stale `244.003-T` `owned_paths_digest` at `pre-pr`**: Mitigated by executing `harness-architect` Steps 5.1–6 (`go build ./...` `exit 0` + canonical `go test ./...` `exit != 0` across 5 top-level `Test*` roster functions routed through explicit production RED stubs, persisting the Step 6 `P-004` RED evidence record + `harness-ready` + `harness_status: scaffolded` on `244.017-T` before GREEN), and refreshing gitignored `.gsd/runtime/` `task-finish` + `rubber-duck-receipt` receipts for both `244.017-T` and `244.003-T` at the post-GREEN `HEAD` while leaving archived `244.003-T` untouched.
