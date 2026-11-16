---
title: "Compacted 242-S / 235-F Stage and Ship memory"
doc_type: memory
date: "2026-11-16"
shipment_id: "242-S"
feature_id: "235-F"
observed_revision: "7698dd5dad16ca8a59effb1cf626d2af6ecab9cd"
---

# 242-S / 235-F Compacted Memory

## Completed Scope

Stage harvested Wave 2 (Option 4) of `EF9402A4` (`R12`, `R14`, `R5`) plus gate,
checkpoint, and review-recorder hardening (`08ED26C7`, `DDB1E557`, `D0D3CA90`,
`3097EAF1` Case (b) `baseRef`, `712B7D3C`, `587D82C1`, `1211C319`, `9749EC1C`)
into feature `235-F` and ten width-isolated tasks (`235.001-T` through
`235.010-T`) under shipment `242-S`. Ship delivered:

- `235.001-T` (`R12` Phase 1 Go foundation): canonical `ManagedTextClass`
  classification, full-buffer UTF-8/NUL validation, `NormalizeManagedTextBytesForPath`,
  `AtomicWriteManagedText`, and `AtomicWriteManagedTextForRelPath` in
  `internal/ops/atomicwrite.go` (preserving unmanaged directory exclusions when
  the caller passes a workspace-relative classification path separately from an
  absolute write destination).
- `235.002-T` (`R14` Phase 1 Go foundation): `ClassifyManagedTextPath`,
  `lone_cr_count`, `missing_eof_newline_count` (evaluated prior to the
  clean-tracked CRLF shortcut, alongside clean-tracked lone-CR scanning and
  full-buffer `utf8.Valid` checking for exact-8192-byte files), `elapsed_ms`,
  and `scanned_count` in `internal/gates/line_endings.go` and
  `internal/cli/cli.go`.
- `235.003-T` (`R5`, `R12`): `PartitionLeafBaselineState` (exact hook-log
  filename matching, `15` tracked + `59` untracked + `211.015-T` counterexample
  coverage) in `internal/gates/leaf_diff.go` and `writeWorktreeBaseline` wired
  through `ops.AtomicWriteManagedTextForRelPath` in `internal/gates/worktree.go`.
- `235.004-T` (`08ED26C7`, `DDB1E557`): `os.OpenRoot` per-segment no-follow
  traversal, `InspectRegularSingleLinkFile` (`Nlink == 1`), `ErrReadContainedOversized`,
  `verifyAncestorsStillReachable` across lookups and post-read verification,
  `ErrPathEscape` wrapping on post-`Lstat` disappearances and unavailable roots,
  and platform-separator-aware splitting in `internal/ops/reviewlock_unix.go` and
  `reviewlock_windows.go`.
- `235.005-T` (`08ED26C7`): `VerifyAuditFileSingleLink` wired into
  `appendAuditJSONL` in `internal/gates/force_audit.go`.
- `235.006-T` (`DDB1E557`, `R12`): `ReadContainedReviewSurface`,
  `captureContainedPreState`, `casBatchContainedInPlace` (with `ErrAtomicWriteParentSync`
  target registration before rollback), bounded `maxIntentBytes`,
  quarantined-manifest rollback refusal, and forward normalization in
  `internal/ops/reviewrecord.go` and `reviewvalidate.go`.
- `235.007-T` (`DDB1E557`): lexical `lexRel` allowlist in
  `ReadAllowedArtifactBodyFile` and contained `readBounded` in
  `internal/ops/reviewops.go` and `reviewconsumers.go`.
- `235.008-T` (`D0D3CA90`, `3097EAF1`): `VerifyCheckpointUnchangedBeforeResolve`,
  absolute Case (b) archive path containment, and `baseRef` validation in
  `internal/checkpoint/finalize.go`.
- `235.009-T` (`712B7D3C`, `587D82C1`): `ComputeSameHeadStateFingerprint`,
  `VerifySameHeadReviewStateFreshness`, latest-review blocking, intra-pass
  `headRefOid` drift detection, strict non-null `[]any` array validation across
  all three GraphQL `nodes` checks, and full 4-connection multi-page
  post-pagination re-verification in `internal/gates/copilot_review.go`.
- `235.010-T` (`1211C319`, `9749EC1C`): reconciled `docs/copilot-review-gate.md`.

Feature PR #101 merged at `2026-11-16T01:04:42Z` as
`7698dd5dad16ca8a59effb1cf626d2af6ecab9cd` with `last_code_affecting_head`
`8e244fec321fad2764452e2c121466a961f209e4` and reviewed feature HEAD
`85887e8e5f5c3cc9f0edcca057714ccb8b8a64b0` after 4 Copilot shadow-review rounds
(`14` resolved, `0` unresolved, P-018 `PASS`) and 6/6 green CI checks.

## Closure Outcome and Lessons

The CLI classified `CASCADE` with a `VERIFIED` 1.13.0 CLI engine (`5d47e8d`).
Ship checkpoint `checkpoint-20261116-010644.json` preserved the awaiting-approval
state across the destructive-approval gate, was restored under `ENGRAM_DEGRADED`,
summarized from `state_dump`, and resolved at `2026-11-16T02:01:38.8696385Z`.
Inside an in-memory lock hold on `.backlogit/queue/242-S.md` (acquired
`2026-11-16T02:02:42Z`), Ship authored the Pre-Mode report, confirmed Step 0(d)
`agreed`, executed detached pre-authorized `gsd shipment cascade-close --timeout 2010`
(`211.26 s`, exit `0` on poll #4, `mutation_state: completed`,
`postcondition_verdict: pass`), recorded `DISPOSITION_COMPLETE` (`0` deliberation
entries, `0` archival calls), verified `PROCEED` in Post-Mode, and released the
lock (`LOCK_RELEASE_EXIT=0`). All 11 manifest members (`235-F` + `235.001-T`..`235.010-T`)
carry `archived_status: done` and `242-S` carries `archived_status: shipped`.

Lessons:
- When a path exclusion predicate intentionally ignores absolute paths (so
  workspace-contained temp dirs under `.bin/tmp` are not misclassified as
  unmanaged), atomic writers taking absolute paths must accept the
  workspace-relative classification path separately (`AtomicWriteManagedTextForRelPath`).
- Handle-confined `os.Root` readers must re-verify both the workspace root
  directory pathname and ancestor chain on both ordinary-absence (`ENOENT`) and
  post-read acceptance paths, and wrap post-`Lstat` open failures with `ErrPathEscape`.
- When an operator commits a config edit onto an implementation branch after
  local review, update Ship continuity notes before push so `RC-5` cross-surface
  state currency stays aligned.

The canonical records are `docs/closure/evidence/242-S-235-F-close-evidence.json`
and `docs/closure/242-S-235-F-post-merge-closure.md`.

## Retained Follow-ups and Boundaries

Active in `.backlogit/stash.jsonl` for Stage triage: `F6580E6A` (captured during
`242-S` local review: dead-PID stale-lock recovery and `owner_digest` check for
`acquireSharedFileLock` / `acquireFinalizeLock`), partial/retained trackers
`EF9402A4`, `D0D3CA90`, `712B7D3C`, `587D82C1`, prior `241-S` follow-ups
(`716A4D73`, `3097EAF1`, `B48A155F`, `60FD0764`), and operator intakes (`4CBA8629`,
`826368E0`).

## Archived Originals

- `docs/archive/memory/2026-11-15-stage-242-s-option4-workflow-efficiency-and-gate-hardening.md`
- `docs/archive/memory/2026-11-15-ship-242-s-option4-workflow-efficiency-and-gate-hardening.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
This summary is historical knowledge, never an automatic recovery cursor.
