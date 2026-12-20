---
title: "Preserve zero-edge retry stderr diagnostics"
doc_type: decision
source: docs/decisions/2026-12-20-zero-edge-retry-diagnostics-deliberation.md
created_at: "2026-12-20T09:02:00Z"
source_stash_id: "752683E0"
source_deliberation_id: "047-DL"
predecessor_shipment_id: "255-S"
status: decided
depth: lightweight
promote_to: plan
---

# Zero-Edge Retry Diagnostics Deliberation

## Problem Frame

The operator selected only medium-priority bug `752683E0` and authorized bounded
autonomous planning, not implementation. This is a closure-disclosed deferred
scope expansion from `docs/closure/255-S-248-F-closure.md`; deliberation is
mandatory. Its two recorded closure conditions are satisfied.

An admitted phase-1 zero-edge retry returning an execution error and stderr
must preserve both the original failure and bounded retry stderr in the
aggregated diagnostic. The existing execution error must remain reachable
through `errors.Is`; failure must never become recovery.

## Grounded Evidence

- The historical source plan names `internal/cli/workflow_cmd.go`, but that file
  now delegates to `internal/workflow`. Do not execute stale file budgets.
- `internal/workflow/test_lanes.go`, `runWorkflowZeroEdgeFlakeRetry`, calls
  `preprci.RunIsolatedPackageRetry` and joins a bounded cause with structured
  retry diagnostics. Its recovering runner preserves the original result and
  joins original phase-1 structured diagnostics and output.
- `internal/preprci/golang_adapter.go`, `runGoTestJSONWithEnvironment`, parses
  stdout but returns an execution-error wrapper without stderr when Exec
  returns an error. The ordinary nonzero-exit path already includes stderr.
- `workflowCapturingGuestRunner` in `internal/workflow/test_lanes.go` already
  records execution results and exposes `Result()`. Reuse it locally for the
  single retry; no substrate interface or shared error-format change is needed.
- `TestWorkflowZeroEdgeFlakeRetry/RetryFailurePreservesOriginalAndRetryDiagnostics`
  in `internal/workflow/workflow_test.go` already supplies
  `original stderr diagnostic`, `retry stderr diagnostic`, and a retry cause.
  Its assertions omit the two stderr markers.
- The current workflow excerpt bound is 1536 bytes, with redaction and valid
  UTF-8. The existing representative aggregate regression bound is 6 KiB.

## Learnings and Retrieval

Engram workspace-status and daemon-status both failed to reach Ready.
`ENGRAM_DEGRADED`: binding/freshness could not be verified; no further broad
Engram search, indexing, daemon repair, public research, or broad rg/glob was
attempted. Known-path reads and bounded literal caller/provenance checks were
used. KBDB is disabled, not an unavailable required server.

The predecessor supplied the exact local compound references. Consulted:

- `docs/compound/2026-05-06-p012-tool-availability-gate-and-dispatch.md`:
  declare tool degradation; never substitute raw Backlogit edits.
- `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md`:
  distinguish sink-specific diagnostics/redaction and verify workspace binding.
- `docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md`:
  live code outranks stale budgets; validate explicit branch ownership.
- `docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md`:
  guarded checkpoint writes, nonempty resume hints, and fail-closed scans.
- `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md`:
  keep scratch/verification outputs in the workspace.
- `docs/compound/2026-10-19-ship-branch-naming-slow-backlogit-cli-and-concurrent-mutation-flakes.md`:
  sequence mutations; its historical ID-bearing branch advice is superseded by
  the current semantic-only branch contract.

## Options

| Option | Benefit | Cost and scope | Decision |
| --- | --- | --- | --- |
| Retry-local capture using the existing Workflow wrapper | Preserves stderr without changing all execution errors | Two owned Go files, under two hours | Selected |
| Modify the shared PrePRCI execution-error type | Exposes stderr to every caller | Broadens the sibling execution-error work and requires more paired tests | Rejected |
| Assert current error text without fixing data loss | Minimal edit | Retry stderr cannot reach the current aggregate | Rejected |

## Decision

D1: Use a fresh `workflowCapturingGuestRunner` around the original retry lane
runner only for the one isolated retry. Pass it to the existing retry helper;
keep the lane, flags, request, and retry count unchanged.

D2: On retry error, include a separately labelled, redacted, UTF-8-safe stderr
excerpt inside the existing bounded retry-diagnostic fragment, rather than
appending raw output or adding an unbounded aggregate fragment. Reserve
bounded space for retry metadata; use at most 768 bytes for the stderr excerpt.
Retain the existing 1536-byte fragment ceiling and cause wrapping.

D3: Strengthen the existing regression with assertions for both stderr markers,
original assertion/test/package metadata, retry cause identity, original result
bytes, exactly two executions, no recovery, and the existing 6 KiB fixture bound.
Add a bounded UTF-8/redaction stress case within the same test group.

D4: One feature and one cohesive behavioral task, no artificial subtasks or
dependency chain. Owned paths are only `internal/workflow/test_lanes.go` and
`internal/workflow/workflow_test.go`; estimated effort 60–90 minutes, size S,
complexity low independently assessed from the established capture/error seams.

## Scope and Promotion

Plan now. No interview is needed: success and boundaries are explicit.
No spike is needed: exact data loss and an existing capture seam are confirmed.
No operator decision remains unresolved.

Do not expand into `3D5841F4` aggregate failed-package bounds, `C0171570` general
execution-error hardening, or any other disclosed follow-up. Do not alter retry
admission, phase-2 behavior, successful recovery, telemetry, stash capture,
PrePRCI public types, templates, schemas, configuration, or release policy.
No other stash entry was selected or promoted.
