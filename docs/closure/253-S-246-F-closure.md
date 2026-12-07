---
shipment_id: "253-S"
feature_id: "246-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: 9e9d674ae9cd6f44722551ffbc63ec15eec88dc3
close_path: "cascade"
close_evidence: docs/closure/evidence/253-S-246-F-close-evidence.json
conditions:
  - condition: "Deferred P-021 follow-ups 3D4A2BEA, 8773A812, 983E1E2D, 53D9A3CA, and D116A777 remain explicitly disclosed to Stage."
    satisfied: true
    evidence: "docs/closure/253-S-246-F-closure.md#follow-ups"
---

# 253-S / 246-F In-Branch Operational Closure

## Summary

Shipment `253-S` delivers the lean dynamic review packet and Fix-DAG CLI,
Engram-first impact selection, Git read MCP projections, deterministic reviewer
routing, and template/contract parity. Open PR `#126` is the mutable readiness
surface; this record does not assert that the PR has merged.

The immutable last code-affecting revision is
`9e9d674ae9cd6f44722551ffbc63ec15eec88dc3` after the required C1 immutable
tree-candidate fix, hosted-review follow-up fixes, and closure reanchor. The
successful combined close
selected `CASCADE`, verified the backlog engine, archived the complete scope as
shipped/done, and recorded postcondition `pass` at
`docs/closure/evidence/253-S-246-F-close-evidence.json`.

## Recovery and close evidence

The initial SAFE_CLOSE path archived `246-F` with
`archived_status: active`, which made the manifest non-terminal and caused the
closure fallback to reject a generic shipment move. Recovery restored `246-F`,
transitioned it through `queued -> active -> done`, archived it with
`archived_status: done`, and reran close-bundle under the operator-preauthorized
P-017 CASCADE authority. The final evidence records
`eligible_for_cascade_ship: true`, `mutation_state: completed`, and
`postcondition_verdict: pass`.

The first C1 review-fix commit `7493c5a2bf88cb1dfb063e4580fb445c3da11868`
and the final second/third-round fixes through
`cc36d336cb53a3f6439a9c2735607aaa72cda218` replaced the prior anchors using the
approved in-branch reanchor path after passing delta test and review proofs.
The immutable-tree authority fix
`2da79d75f018a363379f0c194f4c72ee6ee4ddd1` then reanchored the closure after
focused Go build/test evidence, CI verification, and a P0/P1 correctness delta
review. The hosted-review C1 fix
`9e9d674ae9cd6f44722551ffbc63ec15eec88dc3` reanchored it again after
merge-base authority and degraded Cycle-2 proof fixes passed.
Prior runs are retained immutably at
`docs/closure/evidence/253-S-246-F-close-evidence.superseded-3183ddd29b1cc9ca76fe152454c25f26.json`
and
`docs/closure/evidence/253-S-246-F-close-evidence.superseded-2e0818f6aa35ddb4da770212830079ab.json`,
and
`docs/closure/evidence/253-S-246-F-close-evidence.superseded-f436f1cc2d38cfaf13b64eb675d49c8f.json`,
and
`docs/closure/evidence/253-S-246-F-close-evidence.superseded-0d86ece4539e3661b7497f22a9111530.json`,
and
`docs/closure/evidence/253-S-246-F-close-evidence.superseded-3fe48b6c17da8ab804f9f10061f276ea.json`.
The current evidence's preserved `post_close.bundle.command_executed --sha`
records the original successful backlog shipment operation at
`646e48760f66ee094237ba6b59fb2fc351716ed2`; it is historical execution evidence,
not the mutable review anchor. The authoritative
reanchored value is the top-level `last_code_affecting_head` plus
`reanchored_at`, `supersedes_run_id`, and `superseded_sha256`.

## Invariants and validator evidence

- Active lease `ship-253-s-dark-3` transitioned to `in_branch_closed`.
- Phase 1 hosted CI passed at `98e79d903fb3b30000a7115984be9e5210d58602`.
- Flat local review remains `P0=0, P1=0`.
- `go test -p 2 ./...` passed.
- `go build ./...` passed.
- Isolated `internal/gates` and `internal/gitops` diagnostics passed.
- `gsd workflow pre-pr` passed; isolated local Linux runtime was unavailable and
  no unsupported automation evidence was fabricated.
- CLI runtime probe `go run ./cmd/gsd --help` exited successfully and printed
  the expected CLI help.
- `gsd verify-workspace --workspace . --gsd-home . --json` reported no blockers.
- Documentation consistency outcome is `AUDIT_FOLLOWUPS`, recorded at
  `docs/reviews/2026-12-06-253-s-documentation-audit-record.md`.

## Pre-deploy and rollout path

The release path is merge-only. Before merge, Phase 2 CI, P-014 local readiness,
P-018 Copilot completion, and the merge-commit strategy must all pass on the
current PR head. No runtime deployment or data migration is part of this
shipment.

## Healthy, failure, and monitoring signals

Healthy operation means the `gsd` CLI starts, workspace verification passes,
review packet and Fix-DAG commands retain deterministic behavior, lifecycle
topology passes, and closure evidence validates.

Failure signals are a failed hosted required check, stale local readiness,
unresolved Copilot review work, invalid closure evidence, a non-merge-commit
merge strategy, or a CLI startup regression. Monitor Phase 2 PR CI, the merge
commit, the first full `main` CI run, `gsd --help`, and workspace verification.

## Validation and rollback

- Owner: Ship/operator.
- Validation window: Phase 2 PR CI, P-014/P-018 completion, the two-parent
  merge, and the first full `main` CI run.
- Rollback trigger: a required CI/check fails or the CLI/review packet behavior
  regresses after merge.
- Rollback procedure: revert the resulting two-parent merge commit with normal
  P-009 merge-commit discipline and retain the closure evidence for diagnosis.

## Source artifact cleanup

| Manifest source | Outcome |
| --- | --- |
| `77D8685F` | skipped because it was already archived |
| `246-F`, `246.001-T` through `246.009-T` | no additional `source_stash_id` or `source_deliberation_id` declared |

No linked deliberation disposition entries were produced by the close evidence.

## Compaction

`compaction_status: done`. The bounded P-020 invocation compacted one fresh
`253-S` in-branch session-memory artifact into
`docs/memory/compacted/2026-12-07-253-s-compacted.md`; the verbose record is
retained at `docs/archive/memory/253-s-in-branch-closed.md`.

## Follow-ups

- `3D4A2BEA`: install-harness review-roster reconciliation.
- `8773A812`: baseline test/lint hygiene and bounded Windows test diagnosis.
- `983E1E2D`: Stage-owned evidence-consistency repairs.
- `53D9A3CA`: review-packet docs-only and root-package edge cases.
- `D116A777`: Stage-owned historical `170-S` closure data-currency repair.
These disclosures remain open outside this shipment and do not clear local
P0/P1 readiness.

## Releasability

`READY_WITH_CONDITIONS`. Build, test, runtime smoke, closure, compaction, and
local review evidence passed. Release remains contingent on current-HEAD Phase
2 CI, P-014 readiness, P-018 Copilot completion, two-parent `--merge` strategy,
and the pre-authorized dark-mode authorization state.
