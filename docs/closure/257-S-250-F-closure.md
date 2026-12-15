---
shipment_id: "257-S"
feature_id: "250-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: a994e4ac1852c43c6af9409d5a4f4e3775b94a04
close_path: "safe_close"
close_evidence: docs/closure/evidence/257-S-250-F-close-evidence.json
conditions:
  - condition: "Current-HEAD Phase 2 CI, P-014 readiness, and P-018 completion remain explicit release contingencies."
    satisfied: true
    evidence: "docs/closure/257-S-250-F-closure.md#releasability"
  - condition: "The operator-approved ACCEPT_RESIDUAL boundary and all P-021 C2 follow-ups remain disclosed to Stage."
    satisfied: true
    evidence: "docs/closure/257-S-250-F-closure.md#follow-ups"
---

# 257-S / 250-F In-Branch Operational Closure

## Summary

Shipment `257-S` delivers the review nesting guard, Windows pre-PR process and
subprocess hardening, bounded workflow execution, receipt-lineage work, and
language-agnostic review/evidence consistency improvements recorded by
feature `250-F`. Pull request `#129` is the mutable readiness surface; this
record does not assert that the pull request has merged.

The immutable last code-affecting revision is
`a994e4ac1852c43c6af9409d5a4f4e3775b94a04`. The Phase 1 hosted Linux run at
`5ddc75323fa1455af2ccfcb13e85df0975cbe3e6` exposed a scheduler-sensitive
failure in the in-scope `250.008-T` EOF fixture. The bounded C1 repair owns the
stdout reader independently of `cmd.Wait`, synchronizes descendant
observation, and registers failure-safe orphan cleanup. Ten consecutive
targeted runs and scoped lint passed, and the flat-leaf delta review reported
`P0=0, P1=0`.

## Recovery and close evidence

The initial close-bundle invocation at the new code head partially completed
the safe-close member archival, then the obsolete direct shipment status
transition was refused by the installed backlogit CLI. The authorized
single-artifact recovery used `backlogit shipment ship 257-S` and completed
the shipment transition to `shipped` without touching any non-manifest member.
The close evidence path is
`docs/closure/evidence/257-S-250-F-close-evidence.json`; the final close-bundle
replay must replace the partial postcondition record and prove the completed
in-branch transition before release.

The six explicit source stashes `F713D138`, `33BAE33D`, `B8666AD6`,
`35B6EE3A`, `8CD9213D`, and `3AA05833` were archived. Other P-021 C2
follow-ups remain active. Shipment `256-S` remains untouched and queued.

## Invariants and validator evidence

- Active lease `ship-257-20261214T013200Z` is bound to this shipment.
- Canonical pre-PR evidence for
  `5ddc75323fa1455af2ccfcb13e85df0975cbe3e6` previously passed
  `host + ISOLATED_LINUX_EXECUTED_PASS`.
- The current C1 repair at
  `a994e4ac1852c43c6af9409d5a4f4e3775b94a04` passed the focused EOF suite ten
  consecutive times and `golangci-lint run --new-from-rev main` reported zero
  issues.
- The current-tree canonical `workflow pre-pr --linux-ci` pass, Phase 2 CI,
  P-014 readiness, and P-018 completion are required before release.
- The required CLI smoke is `gsd --help`; workspace verification, line endings,
  build, and full tests remain release gates.
- `.worktrees/*` was excluded from all operations and remained untouched.

## Validation and rollback

- Owner: Ship/operator.
- Validation window: current-HEAD Phase 2 CI, local readiness, Copilot
  completion, the two-parent merge, and first full `main` CI.
- Rollback trigger: required-check failure, runtime/process-tree regression,
  receipt-lineage failure, or closure-evidence inconsistency.
- Rollback procedure: revert the resulting merge commit under P-009 and retain
  this closure and evidence record.

## Source artifact cleanup

| Manifest source | Outcome |
| --- | --- |
| `F713D138` | archived |
| `33BAE33D` | archived |
| `B8666AD6` | archived |
| `35B6EE3A` | archived |
| `8CD9213D` | archived |
| `3AA05833` | archived |

## Compaction

`compaction_status: done`. The mandatory P-020
`gsd compact-context --check --format toon` invocation completed with
historical threshold candidates but no shipment-scoped compaction mutation.

## Documentation consistency audit

Outcome: `AUDIT_FOLLOWUPS`.

Evidence is recorded at
`docs/reviews/2026-12-11-257-s-shipment-documentation-audit.md`. The bounded
candidate-tree delta re-audit covered the `a994e4a` Linux CI repair and these
closure artifacts. No unresolved in-scope P0/P1 inconsistency remains.

## Follow-ups

The operator-approved `ACCEPT_RESIDUAL` note applies to the excluded Windows
junction `os.SameFile` aliasing edge case in `internal/preprci/substrate.go`.
The active Ship session recorded the 2026-12-14 UTC disposition as
`ACCEPT_RESIDUAL`; the independently persisted boundary is
`F6E3F216`.
No further code change is authorized within `257-S`.

All P-021 C2 observations remain active for Stage, including
`DB5C9415`, `08CA8DFC`, `B4E68BE2`, `C5CB9BDC`, `2CF12DFA`, `0C2861E9`,
`9EB8E72E`, `265D9604`, `26EB39DD`, `D77D4B00`, `6494974F`, `3DF4EB99`,
`83BAC60E`, `DE1AFF2D`, `938B7736`, `85CB1FBE`, `1CF798FB`, `E980C23D`,
`E961015F`, `F6E3F216`, and `2069C767`. The last entry captures the
out-of-scope close-bundle/backlogit transition and evidence-recovery defect
that prevents this run from fabricating a passing generated close record.

## Releasability

`READY_WITH_CONDITIONS`. The scoped implementation, Linux CI repair, targeted
tests, flat-leaf review, scoped lint, source-stash retirement, P-020
invocation, and documentation delta audit are complete. Release remains
contingent on current-HEAD canonical pre-PR, Phase 2 CI, P-014/P-018, and the
pre-authorized merge-commit path.
