---
title: "Compacted 245-S / 238-F Stage and Ship memory"
doc_type: memory
date: "2026-11-17"
shipment_id: "245-S"
feature_id: "238-F"
observed_revision: "b8d0de1c858ddffab6d8fd0f8fe52961eb38e992"
---

# 245-S / 238-F Compacted Memory

## Completed Scope

Stage harvested Option 1 (`EF9402A4` Wave 3B `R1`/`R4`/`R6`/`R19`, pre-push
in-repo temp containment `B99B661D` + pre-push slice of `A34432A2`, and
post-`243-S`/`244-S` stabilization `6EE60109`, `DF95BC45`, `B1F86C75`,
`0A2BA2DE`, `6E3E768E`, `50F5C620`) into Feature `238-F` and twelve
width-isolated tasks (`238.001-T`..`238.012-T`, `29` unique files, `0`
inter-task overlap) under Shipment `245-S` (`blocks` on `244-S`), retaining
`EF9402A4` and `A34432A2` active in `.backlogit/stash.jsonl`. Ship delivered:

* `238.001-T` (`6EE60109`): Migrated `DiscoverChangedFiles` callers in
  `internal/testgraph/testgraph.go` (`RunSelective`) and `internal/cli/cli.go`
  (`runGatePreReview`, `runTestGraph` `select`) to `DiscoverChangedFilesStrict` /
  `DiscoverChangedFilesSinceBase` while preserving `GIT_CEILING_DIRECTORIES`.
* `238.002-T` (`DF95BC45`): Removed `stash.jsonl` from `isPartAAllowedPath` so
  `CompletionPhase` reaches `stashAppendProblem`, hardened `sanitizedGitEnv`
  case-insensitively, and enforced workspace-root `os.OpenRoot` containment
  across `readRegularWorktreeFile` and `worktreeEntry`.
* `238.003-T` & `238.004-T` (`B1F86C75`): Hardened `EvaluateLineEndingPreflight`
  with `SanitizedGitEnv` and handle-bound `readPreflightCandidateFile`, retried
  transient `ERROR_SHARING_VIOLATION` in `acquireOSLockFile`, and hardened
  `CaptureFilePreState` with `os.OpenRoot` + `InspectRegularSingleLinkFile`.
* `238.005-T` (`0A2BA2DE`): Hardened `deploy.ResolveReleaseTag`, `RunUpdate`,
  and `downloadFile` URL/loopback/private/zoned-IP/semver/redirect/size
  bounds.
* `238.006-T` (`6E3E768E`, `50F5C620`): Repaired `install-harness/SKILL.md`
  Status Variables table header and Step 4.4 item 8 `gsd-dark-mode` checks,
  updated `install-harness.prompt.md`, and refreshed `.gsd/harness-manifest.yaml`
  checksums.
* `238.007-T` & `238.008-T` (`B99B661D`, pre-push slice of `A34432A2`): Enforced
  in-repo `AGENT_TEMP_DIR` (`.gsd/runtime/tmp`, pre-creation ancestor
  symlink/reparse checks, glob/newline rejection) and `GIT_CEILING_DIRECTORIES`
  containment across `.githooks/pre-push.{ps1,sh}` and
  `templates/scripts/pre-push-quality-gates.{ps1,sh}.tmpl`, plus cross-platform
  behavioral tests in `internal/startupscript/pre_push_temp_containment_test.go`.
* `238.009-T`–`238.012-T` (`EF9402A4` Wave 3B): Implemented `R1` UTC `PhaseSpan`
  recorder (`internal/telemetry/phasespan.go`), `R6`+`R19` six-category
  `ClassifyExecutionFault` and external counter/token authority
  (`internal/gates/fault_classifier.go`), and `R4` portable verification runner
  (`internal/ops/verifyrunner.go`), Windows non-breakaway Job Object supervision
  (`internal/ops/verifyrunner_windows.go`), and Linux dedicated `Setsid: true`
  subreaper supervision (`internal/ops/verifyrunner_linux.go`) with
  `syncBoundedBuffer`, tree-digest binding, vacuous refusal, and panic stack
  trace fidelity.
* Operator carry-forward (`49ecbb0e`, `P-011`/`P-017`): Committed
  `internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`,
  and `scripts/convert-to-gsd.ps1` after all 12 tasks completed.

Feature PR #110 merged at `2026-11-17T15:59:58Z` as
`b8d0de1c858ddffab6d8fd0f8fe52961eb38e992` (reviewed HEAD
`dcaed6aa4b80b66cfa830bf52c4210afd7937096`) after 3 actionable Copilot review
rounds (`4` findings resolved, `0` unresolved), clean round 4 (`5941871719`),
and 6/6 green CI checks.

## Closure Outcome and Lessons

Pre-close classified `CASCADE` with `VERIFIED` `backlogit 1.13.0` (`5d47e8d`,
CLI surface). Under explicit per-closure operator confirmation (`Confirmed`),
mutating `gsd shipment cascade-close` completed (`exit_code: 0`, `279.29 s`,
`postcondition_verdict: pass`), archiving `245-S` (`archived_status: shipped`),
`238-F` (`archived_status: done`), and `238.001-T`..`238.012-T`
(`archived_status: done`). Checkpoint `checkpoint-20261117-160345.json` was
resolved (`2026-11-17T17:38:18Z`), file lock `.245-S.md.lock` released cleanly,
and P-020 compaction completed (`compaction_status: done`).

Retained follow-ups in `.backlogit/stash.jsonl`: `FFB9DD27`, `D8F3F295`,
`A5D46E9E`, `7F8514CC` (alongside active living trackers `EF9402A4`, `A34432A2`).

## Archived Originals

- `docs/archive/memory/2026-11-16-stage-option1-workflow-efficiency-wave3b-and-post244s-stabilization.md`
- `docs/archive/memory/2026-11-17-ship-245-s-option1-workflow-efficiency-wave3b-and-stabilization.md`
