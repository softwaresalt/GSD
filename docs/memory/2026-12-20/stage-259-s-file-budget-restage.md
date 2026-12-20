---
title: "259-S Stage re-stage: File Budget repair and separate allowed_files intake"
doc_type: memory
agent: stage
timestamp: "2026-12-20T19:12:46Z"
shipment_id: "259-S"
branch: feat/zero-edge-retry-diagnostics
source_stash_id: "33FF1749"
---

# Canary File Budget Re-stage

## Authorized Scope and Outcome

The operator authorized a format-only repair of `251.009-T`, followed by
separate high-priority feature intake for `allowed_files`. All backlog mutations
used the workspace-local Backlogit CLI. No source, test, template, schema,
configuration, Ship memory, lease, branch binding, PR, merge or claim was changed.
Ship's implementation commit remains `f84cef3e07000f4830b9e667799132107d91fa7c`.
No task was completed or closed by Stage.

`backlogit update 251.009-T --description <complete corrected body>` was the
supported in-place route. It replaced only the File Budget table with the two
existing reviewed paths and removed the stray empty file-budget marker block.
The subsequent `backlogit get 251.009-T --format json` matched the expected body
exactly. All other fields were equal except CLI-managed `updated_at`, now
`2026-12-20T19:07:50.1829672Z`. Status remains active; the Ship claim
`custom_fields.scheduler_baseline_claim: 259-S`, sizing, labels, identity,
parent, references and acceptance criteria are preserved.

## Exact CLI-read File Budget

```text
## File Budget

- `internal/workflow/test_lanes.go`
- `internal/workflow/workflow_test.go`

Two passengers, no luggage. No existing exact-stem test_lanes_test.go; the established test file is budgeted explicitly. No other files or domains are authorized. Harness surface: harness-architect; the task declares harness-surface:harness-architect, never a route label.

```

The section ends at the next `## Acceptance Criteria` heading. There are no
other dash lines or file-budget markers. UTF-8 section SHA-256:
`03ca6391ff4eba0ac1c3ff02a9f3cba5b64a84f06eb36d67e9d632d093c7477c`.

## Persistence Boundary and Ship Next Action

The corrected task still contains Ship's uncommitted claim changes.
Stage's literal-path commit route would include those changes, so the task is
deliberately left uncommitted for Ship to carry forward under the operator's
explicit fallback. Stage does not stage `251-F.md`, `251.009-T.md`, `259-S.md`
or Ship's uncommitted blocker memory.

`TaskOwnedPaths` reads the task at the requested committed revision, not the
working tree. Therefore the data defect is repaired locally, but `--head HEAD`
is still blocked until Ship commits the corrected task with its own claim
metadata. Ship can then retry `gsd workflow task-finish` using its existing
lease `ship-259-s-243212b3`; Stage did not execute task-finish or any tests.

The revision-4 plan and existing PASS review authority are unchanged. Their
budget lists the same two paths; its explanatory table is not the task parser's
input. No scope/acceptance/dependency change requires a revision-5 plan or
another plan-review attempt.

## Separate Follow-up Intake

Stash `33FF1749`, **feature / high**, was created and re-read through the CLI.
It names the canary parser-contract gap and the operator-selected
`custom_fields.allowed_files` hard exclusive exact-path contract, future schema,
Stage/Ship shared parser gate, legacy budget/plan reads, preserved receipt names
and CLI flags, deferred versioned globs, ART-02 width isolation, and rejection of
advisory `applyTo` reuse.

Safe documentation-only `deliberate` produced:
`docs/decisions/2026-12-20-allowed-files-parser-contract-deliberation.md`.
The entry names that companion document and stays active. No new task, feature
queue item, shipment or membership was created. `harvest_ids` is empty.
Future planning needs separate authorization and confirmation of a supported
CLI writer for the structured custom field; the installed update help does not
advertise one.

## Gates, Degradation and Step Applicability

- TOOL_OK: local Backlogit and runtime GSD. Startup scan enumerated 191
  checkpoint records, with no blocking or active recovery candidates.
- Fresh configuration was schema-validated by the routing resolver. The
  configured Stage route is not claimed to have executed; current-model direct
  reasoning supplied the bounded deliberation. ENGRAM_DEGRADED: no callable
  bound/fresh surface. KBDB_UNAVAILABLE: disabled. Local learnings were used.
- Stage hook events were inspected and acknowledged through concrete seq 2162.
  The scope was operator-selected; no unrelated entry was silently classified.
- Grouping is inapplicable: one existing task repair and a separate feature.
  No new implementation plan or harvest is authorized; skip flags stay false.
- No shipment assembly is permitted without harvest output. Read-only checks
  confirm existing members `251-F`, `251.009-T`, in that order.
- Branch ownership passes with explicit selected branch
  `feat/zero-edge-retry-diagnostics`; no bind/rebind was needed.
  Pre-claim as a whole correctly blocks an already-active shipment:
  `PRECLAIM_ACTIVE_SHIPMENT_PRESENT`, `SHIPMENT_NOT_CLAIMABLE`, and
  `STAGING_MANIFEST_NOT_ON_MAIN` for the uncommitted claim manifest.
  This is not authorization to reset or reclaim it.
- Harness preflight: HARNESS_READY / ALL_SURFACES_PRESENT, exit 0.
  Strict size read-back: integer `unsized: 0`, mapping `histogram: {S: 1}`,
  PASS; `ruleset_version: null` is not a defect.
- Predecessor `255-S` has no open closure condition: both declared conditions
  are satisfied. No dependency mutation or `dag-root` bypass was performed.
- Ship feature/shipment, lease, baseline, blocker memory, plan and review
  bytes were preserved across the repair and read-only checks.
- No stash was consumed/promoted; archival is inapplicable. Keep `33FF1749`
  active. Guarded completion checkpoint `checkpoint-20261220-191435.json`
  was created and immediately resolved through the local CLI. It remains at
  `.backlogit/checkpoints/checkpoint-20261220-191435.json` with status resolved,
  valid V1 data and a specific resume hint. Active checkpoint read-back is zero;
  no active Stage recovery candidate remains.
- Commit only this memory, the new decision companion, the CLI-written stash,
  and the Stage-owned resolved checkpoint. Preserve non-target dirty paths'
  raw hashes, modes, existence and status across the commit. Final index sync
  follows all continuity mutations; its outcome and commit SHA are reported
  in the session response.

## Bounded End-of-Stage Review

Direct review covered correctness, scope, evidence consistency, compatibility
and Stage/Ship ownership. The exact parser-readable budget matches the reviewed
two-path scope; acceptance criteria and claim state are preserved. The separate
feature is capture-only, with explicit compatibility and shared-parser requirements,
not a new canary implementation authorization. The remaining canary blocker is
commit persistence at HEAD, clearly assigned to Ship.

Review dispatch is single-agent-declared-degradation: no independent personas
or cross-model consensus are claimed for this bounded direct-read evidence.
This review neither creates a new plan PASS nor declares the shipment ready.
