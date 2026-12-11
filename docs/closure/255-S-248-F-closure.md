---
shipment_id: "255-S"
feature_id: "248-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: 938b8cecc9af33ea59a3d1faa8f075d9efc0352c
close_path: "cascade"
close_evidence: docs/closure/evidence/255-S-248-F-close-evidence.json
conditions:
  - condition: "Current-HEAD Phase 2 CI, P-014 readiness, and P-018 completion remain explicit release contingencies."
    satisfied: true
    evidence: "docs/closure/255-S-248-F-closure.md#releasability"
  - condition: "Deferred follow-ups 255C70DF, 8DC35DB5, 752683E0, AA107A88, 3D5841F4, C0171570, BC9C6496, and 43A3908F remain explicitly disclosed to Stage."
    satisfied: true
    evidence: "docs/closure/255-S-248-F-closure.md#follow-ups"
---

# 255-S / 248-F In-Branch Operational Closure

## Summary

Shipment `255-S` delivers fast converged-head local pre-PR receipts, selective
Linux and host test lanes, bounded zero-edge flake recovery, serialized daemon
execution, and shipment-scoped shared-file receipt lineage with template and
verification parity. Pull request `#128` is the mutable readiness surface;
this record does not assert that the pull request has merged.

The immutable last code-affecting revision is
`938b8cecc9af33ea59a3d1faa8f075d9efc0352c`. The authorized +1 Correctness
Reviewer delta identified one ordering P1, which was remediated and the
affected check re-applied before this anchor. Final targeted verification and
Post-Fix review bound `P0=0` and `P1=0`; the nonblocking P2 residual risks
are disclosed below.

## Recovery and close evidence

Feature `248-F` was moved from active to done before the shipment close
operation. The seven manifest tasks were done and archive-resident before
closure. The operator-preauthorized P-017 cascade close selected `CASCADE`,
verified the backlog engine, normalized all eight manifest members with
`archived_status: done`, archived shipment `255-S` as shipped, and recorded
postcondition `pass` at
`docs/closure/evidence/255-S-248-F-close-evidence.json`.

No linked deliberation disposition was required.

## Invariants and validator evidence

- Active lease `ship-255-S-20261208T084543686Z` transitioned to
  `in_branch_closed`.
- Phase 1 required checks passed at
  `404324741a0195c545a2b7f98c32be5e155071e6`: `detect code changes`,
  `markdownlint`, `pipeline-topology (ambient)`, `test`,
  `copilot-review (P-018)`, and `ci gate`.
- The required non-Copilot Phase 1 jobs at
  `89c334952d82b52f5d280576ab4da332204c50d2` passed: `detect code changes`,
  `markdownlint`, `pipeline-topology (ambient)`, `test`, and `ci gate`.
  Current-HEAD P-018 completion remains a release contingency.
- The review-fix tree at
  `938b8cecc9af33ea59a3d1faa8f075d9efc0352c` passed focused CLI regressions,
  `go test -count=1 ./internal/verifyworkspace`, `go build ./...`,
  `golangci-lint run --new-from-rev main`, Markdown lint, workspace
  verification, line-ending verification, and the bounded Post-Fix
  remediation check with `P0=0, P1=0`.
- The fix-commit CI run at `938b8cecc9af33ea59a3d1faa8f075d9efc0352c`
  passed `detect code changes`, `markdownlint`,
  `pipeline-topology (ambient)`, `test`, and `ci gate` after one rerun of an
  unrelated startupscript fixture flake.
- Canonical
  `gsd workflow pre-pr --shipment 255-S --session-id ship-255-S-20261208T084543686Z --linux-ci`
  passed with `ISOLATED_LINUX_EXECUTED_PASS`.
- A redundant post-closure rerun at `f93a18b` reached the same unchanged Go
  code tree but exposed unrelated Windows fixture failures in
  `internal/docsonlycheck` and `internal/startupscript`; these were capture-only
  dispositions and did not mutate the authorized shipment surfaces.
- `go build ./...` passed.
- `golangci-lint run --new-from-rev main` reported `0 issues`.
- `gsd verify-workspace --workspace . --gsd-home . --json` reported no blockers.
- `gsd gate line-endings --base main --json` reported no newline, CRLF, BOM, or
  EOF violations.
- The required CLI validator probe `gsd --help` exited successfully and printed
  the expected command surface.

## Pre-deploy and rollout path

The release path is merge-only. No deployment, migration, service process, or
data transition is part of this shipment. Before merge, the closure commit must
be pushed, the PR promoted from Draft, Phase 2 CI must remain green, and
current-HEAD P-014 and P-018 gates must pass. The merge must create a merge
commit.

## Healthy, failure, and monitoring signals

Healthy operation means the CLI starts, canonical pre-PR reuse remains bound to
the code-relevant tree, receipt lineage survives shared-file history, selective
and isolated Linux lanes pass, and lifecycle topology plus closure evidence
validate.

Failure signals are a required-check failure, stale readiness, unresolved
Copilot review work, invalid closure evidence, receipt reuse against changed
runtime state, or a zero-edge recovery that loses failed-package diagnostics.
Monitor Phase 2 PR CI, the two-parent merge, the first full `main` CI run,
`gsd --help`, and workspace verification.

## Validation and rollback

- Owner: Ship/operator.
- Validation window: Phase 2 PR CI, P-014/P-018 completion, the two-parent
  merge, and the first full `main` CI run.
- Rollback trigger: a required check fails or the CLI/pre-PR behavior regresses
  after merge.
- Rollback procedure: revert the resulting two-parent merge commit under P-009
  merge-commit discipline and retain the receipt and closure evidence.

## Source artifact cleanup

| Manifest source | Outcome |
| --- | --- |
| `77D8685F` | skipped because it was already archived |
| `248-F` and `248.001-T` through `248.007-T` | no additional `source_stash_id` or `source_deliberation_id` declared |

The close evidence records an empty linked-deliberation disposition.

## Compaction

`compaction_status: done`. The mandatory P-020 preflight ran with
`gsd compact-context --check --format toon`. Historical threshold candidates
were found, but no completed-work memory artifact for `255-S` existed to
consolidate and no fresh closure artifact had been finalized at scan time; no
eligible historical artifact was selected for destructive compaction. This
bounded scan satisfies the combined-mode invocation floor without rewriting
artifacts outside shipment scope.

## Documentation consistency audit

Outcome: `AUDIT_FOLLOWUPS`.

The audit applied to the shipment documentation and evidence tree at observed
code revision `938b8cecc9af33ea59a3d1faa8f075d9efc0352c`, then to the bounded
candidate-tree re-anchor delta before its commit. No unresolved in-scope P0/P1
inconsistency remained. Existing out-of-scope findings are captured as
`255C70DF`, `8DC35DB5`, `752683E0`, `AA107A88`, `3D5841F4`, `C0171570`,
`BC9C6496`, and `43A3908F`.

## Follow-ups

- `255C70DF`: stale historical manifest provenance-note maintenance.
- `8DC35DB5`: canonical pre-PR command and cross-surface test-breadth hardening.
- `752683E0`: preserve retry stderr in the aggregated zero-edge failure
  diagnostic and assert it.
- `AA107A88`: independently reproduce and stabilize the Windows gitlink and
  raced-symlink fixture failures observed by the redundant closure-HEAD
  pre-PR rerun.
- `3D5841F4`: bound aggregate failed-package diagnostics across all failed
  packages.
- `C0171570`: apply redaction and size bounds to execution-error diagnostics.
- `BC9C6496`: retain target and manifest detail for unregistered adapter
  targets.
- `43A3908F`: make dark-mode prompt and install-harness guidance conditional
  on registered Linux adapter availability; the paths are outside `255-S`'s
  File Budget.

These disclosures remain open outside the shipment and do not clear or alter
the in-scope `P0=0, P1=0` readiness result.

## Releasability

`READY_WITH_CONDITIONS`. Build, lint, focused and canonical suite evidence,
runtime smoke, Phase 1 CI, close-bundle verification, P-020 invocation,
documentation audit, and local review passed. Release remains contingent on
current-HEAD Phase 2 CI, P-014 local readiness, P-018 Copilot completion, and
the pre-authorized merge-commit path.
