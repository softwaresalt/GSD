---
title: "Compacted 244-S / 237-F Stage and Ship memory"
doc_type: memory
date: "2026-11-16"
shipment_id: "244-S"
feature_id: "237-F"
observed_revision: "ccd9d6597c2322654e93e1dbebe90d361f99e84b"
---

# 244-S / 237-F Compacted Memory

## Completed Scope

Stage harvested Option 2 Wave 3A (`EF9402A4` `R11`/`R12`/`R14`/`R15`) and the
four lock/containment stash items (`F6580E6A`, `716A4D73`, `3097EAF1`,
`B48A155F`) into feature `237-F` and eleven width-isolated tasks
(`237.001-T` through `237.011-T`, `0` inter-task file overlap) under shipment
`244-S` (wired with a `blocks` dependency on `243-S`), while retaining
`EF9402A4`, `0A2BA2DE`, `6E3E768E`, and `50F5C620` active in
`.backlogit/stash.jsonl`. Ship delivered:

- `237.001-T` & `237.002-T` (`F6580E6A`): Dead-PID (`IsProcessAlive`)
  stale-lock recovery with serialized `.recover` guard, `os.OpenRoot`,
  `InspectRegularSingleLinkFile`, `os.SameFile` leaf check, `"host"` metadata,
  Windows `ERROR_ACCESS_DENIED` fail-closed handling, and `hmac.Equal`
  `owner_digest` release verification in `internal/ops/caswrite.go`,
  `internal/ops/reviewlock_windows.go`, and `internal/checkpoint/finalize.go`.
- `237.003-T` (`716A4D73`): Single-handle `readVerifiedEvidenceRecord` /
  `ReadAndVerifyPairEvidenceRecord` containment and `shipment_id` /
  `feature_id` verification in `internal/shipmentclose/workflow.go`, later
  hardened in PR #107 Copilot rounds 1–3 with `checkCascadeFinalSizeBudget`,
  `rawEvidenceLeafPath`, and `ops.ErrLeafReplaced` retry in `PollCascadeClose`.
- `237.004-T` & `237.005-T` (`3097EAF1`): `os.Lstat`,
  `backlogroot.IsSymlinkOrReparsePoint`, and handle-bound `zip.NewReader` in
  `internal/bundle/bundle.go`, plus fail-closed `linkInPath` and `os.Lstat`
  backlog checks in `internal/docsonlycheck/docsonlycheck.go`.
- `237.006-T` & `237.007-T` (`B48A155F`): `IsGSDEngineTemplatesRoot` marker
  gate (with raw `os.Lstat` marker-path inspection) for `PAR-01` in
  `internal/detectors/par/par01.go`, and `invalid-gsd-home-bundle` blocker
  surfacing in `internal/verifyworkspace/verify.go`.
- `237.008-T`–`237.011-T` (`EF9402A4` Wave 3A): `isUnmanagedSlashPath`
  archive/checkpoint/reconcile/fixture exclusions in
  `internal/ops/atomicwrite.go`, `R12` Phase 2 Go/PowerShell cross-shell
  producer parity (`PowerShellWriteManagedTextScript`,
  `WriteManagedTextViaPowerShell`), LF-normalized close-journal/evidence writes
  and phase-aware byte caps in `internal/shipmentclose/journal_persist.go`,
  and `R14` automatic non-mutating line-ending preflight in `RunAllGates` plus
  optional `--base` in `gsd gate check` and fail-closed `--base <ref>` +
  `validateLineEndingFilterPaths` in `gsd gate line-endings`.

Feature PR #107 merged at `2026-11-16T15:18:32Z` as
`ccd9d6597c2322654e93e1dbebe90d361f99e84b` with `last_code_affecting_head`
`b071a85317d36c16e3f334637600bddefb3c9baa` and reviewed feature HEAD
`f8021ad52f19937bd20200fdc6f9a7acba174c6c` after 3 actionable Copilot review
rounds (`5` findings resolved/dispositioned, `0` unresolved), clean round 4
(`5922379412`), and 6/6 green CI checks.

## Closure Outcome and Lessons

Pre-close classified `CASCADE` with a `VERIFIED` 1.13.0 CLI engine (`5d47e8d`).
Ship checkpoint `checkpoint-20261116-152054.json` preserved the awaiting-approval
state across the destructive-approval gate, was restored under `ENGRAM_DEGRADED`,
summarized from `state_dump`, and resolved at `2026-11-16T17:03:47.9213593Z`.
Inside an in-memory lock hold on `.backlogit/queue/244-S.md` (acquired
`2026-11-16T17:04:03Z`), Ship authored the Pre-Mode report, confirmed Step 0(d)
`agreed`, executed detached pre-authorized `gsd shipment cascade-close --timeout 2078`
(`225.03 s`, exit `0` on poll #2, `mutation_state: completed`,
`postcondition_verdict: pass`), recorded `DISPOSITION_COMPLETE` (`0` linked
deliberations, `0` archival calls), verified `PROCEED` in Post-Mode, and
released the lock (`LOCK_RELEASE_EXIT=0` at `2026-11-16T17:08:44Z`). All 12
manifest members (`237-F` + `237.001-T`..`237.011-T`) carry `archived_status: done`
and `244-S` carries `archived_status: shipped`.

Lessons:
- Uncanonicalized path inspection (`rawEvidenceLeafPath` and raw `os.Lstat`
  marker checks) must precede `ResolveContainedPath` / `BuildEvidencePath`
  because canonicalization resolves symlinks before leaf checks inspect them.
- Distinguishing transient `ops.ErrLeafReplaced` from `ops.ErrPathEscape` lets
  polling safely retry concurrent atomic replacements without weakening
  symlink or FIFO rejection.
- Checking the projected `post_close` envelope against `MaxEvidenceJSONBytes`
  before invoking `shipment ship` prevents `invoking` evidence stalls after
  backlog mutation.

The canonical records are `docs/closure/evidence/244-S-237-F-close-evidence.json`
and `docs/closure/244-S-237-F-post-merge-closure.md`.

## Retained Follow-ups and Boundaries

Active in `.backlogit/stash.jsonl` on the committed branch for Stage triage:
`6EE60109` (`DiscoverChangedFiles` caller migration), `DF95BC45`
(`CompletionPhase` `isPartAAllowedPath` / `TakeSnapshot` containment),
`B1F86C75` (`SanitizedGitEnv` / `ERROR_SHARING_VIOLATION` / `CaptureFilePreState`
hardening), and reused `3BEC34F1` (`internal/shipmentclose/` recovery/liveness
group), alongside retained trackers `EF9402A4`, `0A2BA2DE`, `6E3E768E`, and
`50F5C620`.

## Archived Originals

- `docs/archive/memory/2026-11-16-stage-244-s-option2-workflow-efficiency-wave3a-and-lock-containment.md`
- `docs/archive/memory/2026-11-16-ship-244-s-option2-workflow-efficiency-wave3a-and-lock-containment.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
This summary is historical knowledge, never an automatic recovery cursor.
