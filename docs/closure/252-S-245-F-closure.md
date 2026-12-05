---
shipment_id: "252-S"
feature_id: "245-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: ad45887d13520ca17e799ff964fa43b62e0005bf
close_path: "safe_close"
close_evidence: docs/closure/evidence/252-S-245-F-close-evidence.json
conditions:
  - condition: "Deferred P-021 follow-ups B583B329, 890D35FC, 3441B9A5, A8D1A342, and 32D4B98C remain explicitly disclosed to Stage."
    satisfied: true
    evidence: "docs/closure/252-S-245-F-closure.md#follow-ups"
---

# 252-S / 245-F In-Branch Operational Closure

## Summary

Shipment `252-S` delivers historical checkpoint schema compatibility, guarded
amendments, producer-repair continuity, specification provenance, and the
associated CAS and path-hygiene verification. All 14 tasks are complete and all
fresh receipt pairs remain bound to their owned-path anchors.

Draft PR `#125` is the mutable readiness surface. The immutable last code-affecting revision is
`ad45887d13520ca17e799ff964fa43b62e0005bf`; this record does not assert that
the PR has merged.

## Close path and recovery evidence

The initial SAFE_CLOSE run restored the release scope to an engine-inert state
but encountered the old generic shipment-move contract. Completion used the
governed `shipment ship` operation under the recorded P-017 cascade
pre-authorization. The temporary code route was then reverted so an
unapproved SAFE_CLOSE cannot invoke cascade semantics. The completed retry
selected `SAFE_CLOSE`, recorded `EngineVerdict: VERIFIED`, archived shipment
`252-S` and feature `245-F`, and passed the post-close conditions in
`docs/closure/evidence/252-S-245-F-close-evidence.json`.

## Invariants and validator evidence

- Session: `ship-252-s-dark-1-r5`, transitioned to `in_branch_closed`.
- Phase 1 CI passed at `f137bbdf24f381a497b7f39b5d4b3f52af5c4e73` after
  rerunning unrelated flaky failure cases; both Copilot review-fix rounds passed
  local pre-PR verification at `ad45887d13520ca17e799ff964fa43b62e0005bf`.
- Local review: `READY_WITH_FOLLOWUPS`, `P0=0`, `P1=0`.
- Scoped lint: `golangci-lint run --new-from-rev main ./...` passed with zero
  issues.
- `go build ./...`, `go vet ./...`, line endings, and workspace verification
  passed.
- Go 1.24 Linux verification passed for `internal/ops` and
  `internal/checkpoint`.
- The second hosted-review delta pins schema publication under rooted
  directories and keeps rollback timestamp updates bound to the restored inode
  on POSIX and Windows.
- `gsd workflow pre-pr --linux-ci` passed all 37 tested packages; isolated
  Linux runtime was unavailable and no automation evidence was fabricated.
- P-020 invocation completed with `compaction_status: done`; this build exposes
  check-only compaction, so no archival mutation was attempted.
- Session continuity:
  `docs/memory/2026-12-05/2026-12-05-ship-252-s-in-branch-closure.md`.

## Source artifact cleanup

| Manifest source | Outcome |
| --- | --- |
| `39B23187` | retired/archived during source-scope harvest and no longer active |
| `F6321F30` | retired/archived during source-scope harvest and no longer active |

## Healthy, failure, and monitoring signals

Healthy operation means the CLI builds and starts, checkpoint scan/amend
operations preserve continuity, POSIX and Windows CAS publication remain
safe, Phase 2 CI stays green, and P-014/P-018 pass at the final PR head.

Failure signals include stale readiness evidence, a Linux CAS regression,
unresolved Copilot findings, invalid closure evidence, or a non-merge-commit
merge strategy. Monitor PR CI, the first full `main` CI run, CLI help,
checkpoint tests, workspace verification, lifecycle topology, and closure
evidence.

## Validation and ownership

- Owner: Ship/operator.
- Validation window: Phase 2 PR CI, P-014/P-018 verification, two-parent merge,
  and the first full `main` CI run.
- Rollback trigger: a runtime, closure-evidence, CI, or merge-strategy invariant
  fails.
- Rollback procedure: revert the resulting two-parent merge commit with
  `git revert -m 1 <merge_sha>`.

## Documentation consistency audit

Outcome: `AUDIT_FOLLOWUPS`. The bounded Phase 2 delta audit applies to this
closure artifact, its evidence record, and the continuity summary before commit.
This record names the immutable observed code revision and does not substitute
its own commit.

## Follow-ups

Stage-owned P-021 deferred scope disclosures:

- `B583B329`
- `890D35FC`
- `3441B9A5`
- `A8D1A342`
- `32D4B98C`

These disclosures remain `READY_WITH_FOLLOWUPS`; capture does not claim that
the underlying work is resolved.

## Releasability

Status: `READY_WITH_CONDITIONS`. Required build, test, lint, closure, and local
readiness evidence passed. Conditions are satisfied by explicit follow-up
capture and disclosure. Final release still requires Phase 2 current-head CI,
Copilot completion, merge-commit strategy, and dark-mode authorization.
