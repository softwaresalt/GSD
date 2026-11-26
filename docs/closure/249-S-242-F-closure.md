---
shipment_id: "249-S"
feature_id: "242-F"
closure_status: "READY"
compaction_status: "done"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: 379703db7c2fafc602b94808963df32e77d9a42e
close_path: "cascade"
close_evidence: docs/closure/evidence/249-S-242-F-close-evidence.json
conditions: []
---

# 249-S / 242-F In-Branch Operational Closure

## Summary

Shipment `249-S` completed Wave 3's session leases, workflow composites,
single-branch closure, tokenomics, and TOON adoption. The in-branch CASCADE
close classified and verified the complete manifest, archived shipment
`249-S` as `shipped`, archived feature `242-F` as `done`, and recorded a
passing `post_close.postcondition_verdict`.

The Draft PR is `#122`; this closure is intentionally committed in-branch and
does not assert that the PR has merged. The immutable code anchor is
`379703db7c2fafc602b94808963df32e77d9a42e` after the approved
`--reanchor-in-branch` passes for both Copilot review-fix rounds.

## Invariants and validator evidence

- Active lease: `ship-249-S-dark-resume`, transitioned to `in_branch_closed`.
- Phase 1 hosted CI passed at Draft PR HEAD
  `5a87cd84621c8319da6eeb2471afdf95e0131545`.
- Runtime verification: `docs/closure/2026-11-26-249-s-runtime-verification.md`.
- Final local delta review: `P0=0, P1=0`.
- Copilot round 1 fixed historical telemetry attribution and build-feature
  task-finish receipt syntax; the reanchor preserves superseded evidence.
- Copilot round 2 fixed atomic session attribution, post-commit receipt
  binding, configured full-suite runner attestation, and completed-work
  compaction candidate selection.
- Closure evidence: `docs/closure/evidence/249-S-242-F-close-evidence.json`.
- Operator approval: `docs/closure/evidence/249-S-242-F-operator-approval.json`.
- `gsd compact-context --check` found candidates; bounded 249-S Tier-1 memory
  compaction completed.

## Healthy, failure, and monitoring signals

Healthy operation means the `gsd` CLI builds and runs, lifecycle topology passes,
closure evidence validates, and the in-branch lease transition remains
idempotent. Failure signals are a missing/invalid closure bundle, stale branch
ownership, a non-idempotent close retry, or a regression in rooted atomic
session persistence.

Monitor the first post-merge `main` CI run, `gsd verify-workspace`, the lifecycle
topology gate, and the CLI help smoke check. Roll back by reverting the final
two-parent merge commit if a required invariant regresses.

## Validation and ownership

- Owner: Ship/operator.
- Validation window: Draft PR CI, Copilot completion on the current HEAD, the
  merge, and the first full `main` CI run.
- Rollback trigger: any required CI gate, closure evidence predicate, lease
  release invariant, or CLI smoke check fails.
- Rollback procedure: revert the two-parent merge commit with normal P-009
  merge-commit discipline and preserve the closure evidence for diagnosis.

## Source artifact cleanup

| Manifest source | Outcome |
| --- | --- |
| `74AF1E14` (`242-F`) | archived |
| `52C8BF78` (`242.004-T`) | archived |
| `947C9FD0` | retained active for Wave 4 |
| `E547CB70` | retained active for Wave 4 |
| `154E1312` | retained active for Stage triage |
| Other `DEFERRED SCOPE EXPANSION` entries | retained active |

No linked deliberation was present in the close evidence disposition set.

## Compaction

`compaction_status: done`. The bounded P-020 invocation compacted one fresh
`249-S` session-memory artifact into
`docs/memory/compacted/2026-11-26-249-s-close-bundle-compacted.md`; the verbose
record is retained at
`docs/archive/memory/2026-11-26-ship-249-s-close-bundle-and-continuity.md`.
No plan or historical closure artifact was consolidated.

## Follow-ups

- `D116A777`: historical Stage-owned `170-S` closure data-currency gap.
- `F470BE58`: local Windows Darwin alias fixture observation; Linux CI passed.
- `774EA549`: Stage remediated MD041 in
  `7381e28d034265c1f6097b0ce9e2714705599cf8`; retained for Stage triage.
- `CC5A1C6C`: local linter/toolchain compatibility follow-up.
- `3F38AFD8`, `C0429682`, `E33290C9`: original P1 capture records; local
  review is clean and Stage disposition remains pending.
- `154E1312`: Wave 4 pre-PR Linux CI parity intake.

## Releasability

`READY` with no open conditions. Release remains contingent on current-HEAD
P-014 readiness, green CI, P-018 Copilot completion, and the explicit
two-parent `--merge` strategy before the session lease is released.
