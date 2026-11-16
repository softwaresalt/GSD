---
title: "Ship Session Memory — Option 2: Workflow Efficiency Wave 3A (EF9402A4 R11/R12/R14/R15) & Lock/Containment Closure (Feature 237-F / Shipment 244-S)"
description: "Ship dark-factory session memory recording execution of 237.001-T..237.011-T under TDD Red->Green, multi-persona and rubber-duck review remediation, P-021 C2 deferred scope captures, and pre-PR readiness verification."
doc_type: memory
date: "2026-11-16"
shipment_id: "244-S"
feature_id: "237-F"
status: "in_progress"
---

# Ship Session Memory — Option 2 (`237-F` / `244-S`, `2026-11-16`)

## 1. Session & Routing Summary

* **Mode**: `DARK_MODE_ACTIVE` (P-017) starting from clean `main` at
  `40583307b136829920dffeaa54767d63f73a158e`.
* **Resolved Ship Route (`P-013.5`)**: `gemini-4-hydrogen` / `google` / `high` /
  `long_context` (`ROUTING_DEGRADED: context_tier` recorded at dispatch since
  runtime runs at `default` context tier).
* **Resolved Ship Escalation Route (`P-013.6`)**: `gpt-6.1-sol` / `openai` /
  `medium` / `long_context` (circuit not opened).
* **Backlogit Surface (`P-012`)**: CLI-only override via
  `.\.bin\backlogit.exe --cwd C:\Source\GitHub\GSD --no-update-check <subcommand> --jsonrpc`.
* **Startup Recovery & Claim**:
  * `gsd checkpoint scan --json`: `113` valid records, `0` legacy, `0` blocking;
    `0` active `ship`-owned checkpoints (`ZERO-CANDIDATE NORMAL STARTUP`).
  * `gsd gate pipeline-topology --mode agent --shipment 244-S --phase pre_claim --capture-baseline --json` passed.
  * Ensured shipment branch `feat/option-2-workflow-efficiency-wave-3a-ef9402a4-r1`
    via `gsd op git ensure-branch --shipment 244-S`.
  * Claimed `244-S` and verified `post_claim` topology gate (`active_shipments: ["244-S"]`).
  * Kept `.backlogit/queue/244-S.md`, `.backlogit/queue/237-F.md`, and
    `.backlogit/queue/237.001-T.md`..`.backlogit/queue/237.011-T.md` at
    `status: queued` in committed branch `HEAD`, tracking `done` and commit SHAs
    in working-tree `.backlogit/` for post-merge closure archival.

## 2. Task Execution Summary (`237.001-T`..`237.011-T`)

All 11 `harness-surface:harness-architect` tasks executed in strict DAG order
under TDD Red -> Green with `lifecycle` topology gates, `leaf-diff` surface
verification, `go test`, `go vet`, and `backlogit` completion + commit tracking:

1. `237.001-T` (`494be7d8e68dbc1fd6097bad64b00f9fa5e68964`): Dead-PID stale-lock
   recovery (`TryRecoverStaleSharedFileLock`), Windows `IsProcessAlive` seams
   and `ERROR_ACCESS_DENIED` fail-closed handling, `"host"` metadata, and
   `owner_digest` release verification in `internal/ops/`.
2. `237.002-T` (`97a8f4208d59c8f321ee711aea19691a47b0e279`): Dead-PID stale-lock
   recovery and `owner_digest` release verification in
   `internal/checkpoint/finalize.go`.
3. `237.003-T` (`3ca3992bf537a1801689c33ddbacafa7739daad3`):
   `MaxEvidenceJSONBytes` (`4 MiB`), `MaxPreCloseEvidenceJSONBytes` (`2 MiB`),
   and `ReadAndVerifyPairEvidenceRecord` single-handle containment and pair-ID
   checks in `internal/shipmentclose/workflow.go`.
4. `237.004-T` (`faf6739ec2ac228b8e6f700a605e0f4cca2510a6`): `os.Lstat`,
   `IsSymlinkOrReparsePoint`, and handle-bound `zip.NewReader` in
   `internal/bundle/bundle.go`.
5. `237.005-T` (`7778ec53b017e9291b7796e94687a8f6ab02d3f7`): Fail-closed
   `linkInPath` and `os.Lstat` backlog checks in
   `internal/docsonlycheck/docsonlycheck.go`.
6. `237.006-T` (`360ad2b8ccd33179a5fde13c36200722901105ef`):
   `IsGSDEngineTemplatesRoot` marker gate for `PAR-01` in
   `internal/detectors/par/par01.go`.
7. `237.007-T` (`ba09f3de876a8a615cc6036579da56c853108037`):
   `invalid-gsd-home-bundle` blocker surfacing in `VerifyWorkspaceMap`.
8. `237.008-T` (`40f49fa64e81ae21c1b65da35525be5e8f7115a4`): `R11`/`R15`
   unmanaged archive/checkpoint/reconcile exclusions and `R12` Phase 2
   `PowerShellWriteManagedTextScript` / `WriteManagedTextViaPowerShell` parity
   in `internal/ops/atomicwrite.go`.
9. `237.009-T` (`05065092216e903ba3f6c6827f4592b5e9cf201e`):
   `NormalizeCloseJSONBytes` and phase-aware evidence byte budgets in
   `internal/shipmentclose/journal_persist.go`.
10. `237.010-T` (`c95ef4a3528c4866f6c79f319d23b18f34002f99`): `R14` automatic
    non-mutating line-ending preflight in `RunAllGates` and strict
    NUL-delimited Git discovery in `internal/gates/core.go`.
11. `237.011-T` (`57956548df2e3ecd3f4c9ab89280faf2a6afe2e4`): Optional `--base`
    in `gsd gate check` and fail-closed `--base <ref>` in
    `gsd gate line-endings` in `internal/cli/cli.go`.

## 3. Local Review, Verification & Notes

* Multi-persona + `rubber-duck` review findings were remediated in
  `a3fd7e6e5127e29188967e380ecb16f27fae3d77`, PR #107 Copilot round-1
  findings (`PRRT_kwDOVWDC_s639qcN`, `PRRT_kwDOVWDC_s639qdU`,
  `PRRT_kwDOVWDC_s639qeV`) were resolved in
  `8a6fb42db8444f9e4b78e1e2c5705749526c9df3`, PR #107 Copilot round-2 finding
  (`PRRT_kwDOVWDC_s63-O2V`) was resolved in
  `3277a18d2d326d28c9a2bc8a886b8eebad2db941`, PR #107 Copilot round-3
  review-body finding (`PRR_kwDOVWDC_s8AAAABYPtlCw:body:1` on review
  `5922055435`) was resolved in `b071a85317d36c16e3f334637600bddefb3c9baa`
  (`last_code_affecting_head`), and
  out-of-scope pre-existing items were captured as P-021 C2 stash entries
  `6EE60109`, `DF95BC45`, and `B1F86C75` in
  `1caaee7f5741efbf5d987552858718376b720d24` (with `3BEC34F1` reused).
* Windows Defender host note: `internal/deploy` zip-overwrite tests pass when
  `TMP`/`TEMP` is set to `%LOCALAPPDATA%\Temp`, and
  `TestRecordAndReadProcessLifecycleEventsConcurrentRotation` passes under
  `-p 1` without parallel NTFS contention.
* Evidence record: `docs/closure/runtime-verification-244-s-2026-11-16.md`.
