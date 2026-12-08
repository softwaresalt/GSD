---
shipment_id: "254-S"
feature_id: "247-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: e60d1f38bdc322bf75bda704d36e2e9a25f8a87c
close_path: "cascade"
close_evidence: docs/closure/evidence/254-S-247-F-close-evidence.json
conditions:
  - condition: "Current-HEAD Phase 2 CI, P-014 readiness, and P-018 completion requirements are explicitly documented as release contingencies."
    satisfied: true
    evidence: "docs/closure/254-S-247-F-closure.md#releasability"
  - condition: "Deferred P-021 follow-ups 757546FE, 1A84A7E3, 7B8AE73B, 7AED812C, and 7137C69A remain explicitly disclosed to Stage."
    satisfied: true
    evidence: "docs/closure/254-S-247-F-closure.md#follow-ups"
---

# 254-S / 247-F In-Branch Operational Closure

## Summary

Shipment `254-S` delivers the two-cycle review-fix cap, bounded remediation
extension governance, read-only remediation interview mode, P-017 dark-mode
halt behavior, and parity across the installed harness and templates.
Pull request `#127` is the mutable readiness surface; this record does not assert
that the pull request has merged.

The immutable last code-affecting revision is
`e60d1f38bdc322bf75bda704d36e2e9a25f8a87c`. The flat post-fix delta checks
reported P0=0 and P1=0 after the local P1 remediation and the Copilot review
rounds, including the operator-authorized +1 cycle. Phase 1 CI passed for the
draft PR at branch revision `9195c2a3b14609436fc11121157fe33f83e2559b`.

## Recovery and close evidence

The covering feature `247-F` was transitioned from active to done before the
shipment closure operation. The five manifest tasks were pre-close
engine-inert in archive with status `done`; their `archived_status` fields were
normalized by closure. The operator-preauthorized CASCADE close selected and
verified the closure engine, archived `247-F` and all five tasks with terminal
`archived_status: done`, archived shipment `254-S` with
`archived_status: shipped`, and recorded postcondition `pass` at
`docs/closure/evidence/254-S-247-F-close-evidence.json`.

The review-fix commit `5c2da933dcae91178ce62d84e575e8ed97c84ad3` advanced the
last code-affecting revision after the closure bundle had completed. The
approved in-branch reanchor preserved the earlier close operation at
`docs/closure/evidence/254-S-247-F-close-evidence.superseded-98ffe9330c2f12d2ba85dbdc3cb51bb1.json`
and updated the authoritative evidence only after focused build, test, and
review-proof validation passed.

The round-2 review-fix commit
`737521041090cd53e81a99e5364fab9d57e3f6b5` reanchored the closure again after
the case-variant inline-grant fix and C4 policy correction passed. The
intermediate evidence is retained at
`docs/closure/evidence/254-S-247-F-close-evidence.superseded-45d2bf4a2916e4542cdfa8394f9d572c.json`.

The final review-fix commit
`d246df425f1af462997a6e29368a9cf7d920203c` reanchored the closure after the
cross-host continuation prerequisite and test-contract hardening passed. Its
prior evidence is retained at
`docs/closure/evidence/254-S-247-F-close-evidence.superseded-d7749a50976b1b96f5110afcc16e9bcc.json`.

The operator-authorized +1 review-fix commit
`e60d1f38bdc322bf75bda704d36e2e9a25f8a87c` became the new last
code-affecting revision after the unattended remediation early-return contract
passed targeted verification and a flat P0=0/P1=0 delta review. The subsequent
closure reanchor updated the authoritative evidence without changing the
original close operation; its review proof is recorded at
`docs/reviews/2026-12-08-254-s-plus1-delta-review.md`. The prior evidence is
retained at
`docs/closure/evidence/254-S-247-F-close-evidence.superseded-f9b35c8f8550e44c8ff80a383a900b3d.json`.

No linked deliberation disposition was required. The source stash `64E835D3`
was already archived and required no further retirement.

## Invariants and validator evidence

- Active lease `ship-254-s-dark-3` transitioned to `in_branch_closed`.
- Phase 1 checks passed: `detect code changes`, `markdownlint`,
  `pipeline-topology (ambient)`, `test`, `copilot-review (P-018)`, and
  `ci gate`.
- `go build ./...` passed.
- `golangci-lint run --new-from-rev main` reported `0 issues`.
- Focused Go tests passed for `internal/ops`, `internal/cli`, and
  `internal/verifyworkspace`.
- `gsd verify-workspace --workspace . --json` reported no blockers.
- `gsd gate line-endings --base main --json` reported no violations.
- The CLI runtime smoke check `gsd --help` exited successfully.
- Documentation consistency outcome is `AUDIT_FOLLOWUPS`, recorded at
  `docs/reviews/2026-12-08-254-s-documentation-audit-record.md`.

## Pre-deploy and rollout path

The release path is merge-only. No deployment or data migration is part of this
shipment. Before merge, the closure commits must be pushed, the PR promoted from
Draft, hosted CI must remain green, and current-HEAD P-014 and P-018 gates must
pass. The merge must use a merge commit.

## Healthy, failure, and monitoring signals

Healthy operation means the `gsd` CLI starts, workspace verification and
continuation-planner contracts pass, lifecycle topology passes, and closure
evidence validates. Failure signals include stale readiness, unresolved Copilot
work, failed required checks, invalid receipt/planner binding, or a closure
evidence regression. Monitor Phase 2 PR CI, the two-parent merge, the first
full `main` CI run, `gsd --help`, and workspace verification.

## Validation and rollback

- Owner: Ship/operator.
- Validation window: Phase 2 PR CI, P-014/P-018 completion, the two-parent
  merge, and the first full `main` CI run.
- Rollback trigger: required CI/check failure or a CLI/review-governance
  regression after merge.
- Rollback procedure: revert the resulting two-parent merge commit under
  P-009 merge-commit discipline and preserve the closure evidence.

## Compaction

`compaction_status: done`. The mandatory P-020 preflight ran with
`gsd compact-context --check --format toon`. Candidate scanning found historical
threshold matches, but no completed-work memory artifact for `254-S` existed to
consolidate; no eligible fresh closure candidate was selected for destructive
compaction. This bounded scan satisfies the invocation floor without rewriting
historical artifacts outside shipment scope.

## Follow-ups

- `757546FE`: pre-existing repository-wide lint debt.
- `1A84A7E3`: pre-existing historical closure condition-evidence repair.
- `7B8AE73B`: process-level lock crash/reacquisition regression.
- `7AED812C`: Stage-owned agent-review ontofactory specification evidence repair.
- `7137C69A`: Stage-owned reference-artifact specification metadata repair.

These items remain open outside this shipment and do not clear or alter the
in-scope P0/P1 readiness result.

## Releasability

`READY_WITH_CONDITIONS`. Build, lint, focused tests, runtime smoke, Phase 1 CI,
closure, compaction invocation, documentation audit, and local review evidence
passed. Release remains contingent on current-HEAD Phase 2 CI, P-014 local
readiness, P-018 Copilot completion, and the pre-authorized merge-commit path.
