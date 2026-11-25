---
title: "248-S / 241-F post-merge operational closure"
doc_type: closure
date: "2026-11-25"
shipment_id: "248-S"
feature_id: "241-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "a750d5d42ab9213e121e98ca487f86d974c10154"
last_code_affecting_head: "f6624878463a3dab82b45223286e01869518e643"
feature_pr: 120
close_path: "cascade"
close_evidence: "docs/closure/evidence/248-S-241-F-close-evidence.json"
conditions: []
---

# 248-S / 241-F Post-Merge Closure

## Summary

Feature PR #120 merged as two-parent merge commit
`a750d5d42ab9213e121e98ca487f86d974c10154`. The immutable final
code-affecting feature HEAD is
`f6624878463a3dab82b45223286e01869518e643`.
These are immutable observations; mutable closure-PR readiness owns the
current-HEAD claim.

Shipment `248-S` delivered Feature `241-F`: the native Go TOON SPEC v4.4
codec, adaptive JSON fallback, TOON CLI/MCP projections, the `gsd format toon`
adapter, and the TokenMasterX output shaper.

## Closure Execution

- Pre-mode reports:
  `.backlogit/reconcile/248-S-pre-20261125T091213Z.md` and the current-lock
  report `.backlogit/reconcile/248-S-pre-20261125T163900Z.md`; both record
  `recommendation: PROCEED`.
- The Step 0(d) agreement check is `agreed`: the current pre-mode report and
  replacement close evidence both select `CASCADE` with qualifying Feature
  `241-F`.
- The earlier exit-6, no-mutation run was operator-reviewed and replaced with
  approved `--replace-pre-close` evidence. Its intentional audit copy is
  `docs/closure/evidence/248-S-241-F-close-evidence.superseded-147f424d312a0ebec63afbdbe3b4b9bd.json`.
- `git commit-graph write --reachable` completed before the retry.
- The attached mutating close used backlogit `1.13.0` / `5d47e8d`, exited `0`,
  and returned `postcondition_verdict: "pass"`.
- Linked-deliberation disposition returned `DISPOSITION_COMPLETE` over an empty
  disposition set.
- P-007 archive integrity found 0 deleted tracked archive files.
- Post-mode:
  `.backlogit/reconcile/248-S-post-20261125T164200Z.md`, recommendation
  `PROCEED`.

## Risky Action Record

- Proposed action: mutating named-shipment `CASCADE` close for `248-S`.
- Risk: destructive backlog lifecycle transition.
- Approval: the operator explicitly approved `248-S replace-pre-close and
  cascade-close retry` for the restored checkpoint
  `checkpoint-20261125-092947.json`.
- Immutable operator disposition:
  `docs/closure/evidence/248-S-241-F-operator-approval.json`.
- Result: applied successfully; close postconditions passed.
- Rollback: any later release regression uses a P-009 two-parent merge revert.
  Closure-state corruption follows the shipment-reconcile approval-gated
  rollback procedure.

## Runtime and Validator Evidence

- Required CLI smoke probe passed: the packaged `gsd` help surface exits `0`.
- `go vet ./...` passed.
- `go test -count=1 ./internal/verifyworkspace/...` passed on the closure
  branch, including the carried-forward KBDB direct/shim MCP posture.
- `go test -count=1 ./internal/startupscript -run
  "TestWorkspaceMCP|TestWorkspaceBacklogit"` passed.
- Feature PR #120 required checks passed: `detect code changes`, `markdownlint`,
  `pipeline-topology (ambient)`, `test`, `copilot-review (P-018)`, and `ci gate`.
- The uniform live checkpoint corpus reduced 22,775 JSON bytes / 5,694 tokens
  to 13,450 TOON bytes / 3,363 tokens (`40.94%` reduction).
- `outputshape.ShapePure` reduced 660,827 bytes / 165,207 tokens to 9,600 bytes /
  2,400 tokens while satisfying the never-expands invariant.
- Detailed immutable runtime evidence:
  `docs/closure/2026-11-25-248-s-runtime-verification.md`.
- Monitoring owner: Ship / repository operator.
- Healthy signals: CLI startup, byte-identical JSON contracts, bounded shaped
  output, and deterministic close-evidence gates.
- Rollback triggers: CLI parsing/startup regression, JSON projection drift,
  output expansion or cap violation, or closure postcondition failure.
- Validation window: merged-feature CI plus the next normal Windows and Linux
  operator use.

## Review Metrics

PR #120 had two valid Copilot findings in the `RC-3` producer-contract class.
Both escaped local review and CI. The first was observed in hosted review at
`2026-11-25T08:14:17Z` and dispositioned by fix
`a11d1b06ed885ccd6afdfd83ec446af1435be7cc` plus the clean final review at
`2026-11-25T08:41:43Z`; elapsed final disposition time was 27 minutes 26
seconds. The second was first observed at `2026-11-25T08:20:44Z`; elapsed
time to the clean final review was 20 minutes 59 seconds.

- Recurrence rate: 1 of 2 valid findings recurred across a second review.
- First-detected phase: hosted Copilot review.
- Escaped-to-hosted-review count: 2.
- Time-to-disposition: non-negative as recorded above.
- Class coverage: 2 of 2 findings classified as `RC-3`; 100%.
- Promoted class: `RC-3` appended to the compound taxonomy.
- Windows `DETACHED_PROCESS` lineage learning:
  `docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md`.

## P-020 Compaction

Mandatory `compact-context target: all` completed with
`compaction_status: done`.

- Compacted memory:
  `docs/memory/compacted/2026-11-25-248-s-post-merge-closure-compacted.md`
- Archived verbose memory:
  `docs/archive/memory/2026-11-25-stage-248-s-wave2-toon-and-output-shaper.md`
  and
  `docs/archive/memory/2026-11-25-ship-248-s-wave2-toon-and-output-shaper.md`
- No plan or old closure record qualified for compaction.

## Documentation Audit

Outcome: `AUDIT_FOLLOWUPS`. The closure candidate audit is recorded in
`docs/reviews/2026-11-25-248-s-closure-delta-audit.md`. The feature audit remains
`AUDIT_FOLLOWUPS` for the captured Stage-owned compound-reference discrepancy
`C6FDC6F9`; no in-scope inconsistency remains. The closure delta is covered by
the bounded candidate-tree audit named in that record and performed before the
closure PR is opened.

## Workspace Carry-Forward

The closure branch also carries the operator-requested MCP posture and
reference updates: the local KBDB Bun shim, dual local KBDB posture tests,
updated reference gitlinks, registration of `references/verus-proof`, and
the cleaned ignored Part B worktree baseline.

## Source Artifact Cleanup

- `241-F` declares no `custom_fields.source_stash_id` or
  `custom_fields.source_deliberation_id`.
- Source entries `947C9FD0` and `E547CB70`, named in the multi-wave scope,
  remain active for later Wave 4 closure and were not archived.
- The linked-deliberation disposition report contains an empty set; no
  independent archival was attempted.

## Follow-Ups

- `C6FDC6F9`: existing Stage-owned documentation-evidence discrepancy.
- `74AF1E14`: Wave 3/4 single-branch Draft-PR-to-ready closure architecture
  capture.
- `52C8BF78`: preserve `supersedes_run_id` across replace-then-mutate
  cascade-close finalization.
- `DB2E092B`: existing Stage-owned archived `harness_status` lifecycle
  currency finding; reused, not recaptured.

## Outcome

Operational closure is `READY`. `conditions: []` is empty, P-020 compaction is
complete, CASCADE postconditions pass, and Shipment `248-S` is closed.
