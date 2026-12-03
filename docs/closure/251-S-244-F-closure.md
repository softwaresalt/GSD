---
shipment_id: "251-S"
feature_id: "244-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
closure_mode: in_branch
merge_commit_sha: null
last_code_affecting_head: c93e15d69dd1c05f9259a339ea99cfc2fae1f862
close_path: "safe_close"
close_evidence: docs/closure/evidence/251-S-244-F-close-evidence.json
conditions:
  - condition: "Stage metadata provenance disclosures 0895EAAB, 15663B56, F5E68E25, and 6315B15C remain operator-accepted follow-ups; Ship did not modify Stage-owned planning data."
    satisfied: true
    evidence: "docs/closure/251-S-244-F-closure.md#follow-ups"
  - condition: "Residual-risk disclosures 5BD15410 and DECF38C7 remain visible release follow-ups under P-021."
    satisfied: true
    evidence: "docs/closure/251-S-244-F-closure.md#follow-ups"
---

# 251-S / 244-F In-Branch Operational Closure

## Summary

Shipment `251-S` delivers the single-binary workspace bootstrap, capability-pack
binary provisioning, `1.13+` compatibility floor, and TUI-ready Footstep engine.
All 18 tasks are archived as done and all task-finish/rubber-duck receipt pairs
remain bound to their owned-path anchors.

Draft PR `#124` is the mutable readiness surface. The immutable last
code-affecting revision is
`c93e15d69dd1c05f9259a339ea99cfc2fae1f862`; this record does not assert that
the PR has merged.

## Close path and recovery evidence

The first SAFE_CLOSE execution classified the shipment as
`CASCADE`/`VERIFIED` and archived the manifest members, but backlogit rejected
the generic `move 251-S --status shipped` command. The partial state was
completed through backlogit's governed `shipment ship 251-S` operation at the
same immutable anchor. The shipment and feature are archived, no source item was
reclassified by Ship, and the postcondition is recorded as pass in
`docs/closure/evidence/251-S-244-F-close-evidence.json`. The failed attempt is
preserved at
`docs/closure/evidence/251-S-244-F-close-evidence.superseded-c93e15d-safe-close.json`.

## Invariants and validator evidence

- Session: `ship-251-s-dark-26`, in-branch combined-mode closure evidence
  recorded; the lease remains active until post-merge release.
- Phase 1 Draft PR CI passed at `c93e15d69dd1c05f9259a339ea99cfc2fae1f862`.
- Local review: `READY_WITH_FOLLOWUPS`, `P0=0`, `P1=0`, with 10/10 ACK
  preflights.
- Copilot finding on unavailable MCP installer guidance was fixed in
  `c93e15d`, replied to, and resolved; the current-head P-018 gate passed.
- Runtime verification: `docs/closure/2026-12-03-251-s-runtime-verification.md`
  reports the required CLI-help probe as `PASS`.
- `verify-workspace`: 0 blockers and 0 warnings.
- Compaction: `compact-context --check` completed with `compaction_status:
  done`; this build exposes check-only compaction, so no Tier-1 archival mutation
  was attempted.
- Session continuity:
  `docs/memory/2026-12-03/2026-12-03-ship-251-s-in-branch-closure.md`.

## Source artifact cleanup

| Manifest source | Outcome |
| --- | --- |
| `13A813D4` | already archived as harvested |
| `4B6FFB62` | already archived as harvested |
| `8FE6855A` | already archived as harvested |
| `F40B724D` | already archived as harvested |
| `A6A83F8B` | archived; out-of-scope capture retained in history |
| `26ADE383` | archived; false-positive invocation finding disposition retained |
| `A3086E9A` | archived after reconciliation |

Operator-accepted residual and carry-forward stashes remain active as
non-blocking disclosures.

## Healthy, failure, and monitoring signals

Healthy operation means the CLI builds and starts, `gsd install` continues to
preserve local runtimes, Phase 1 and closure CI remain green, and the
P-014/P-018 gates pass at the final PR head. Failure signals include any
current-head CI failure, unresolved Copilot thread, stale readiness block,
invalid closure evidence, or non-merge-commit strategy.

Monitor the first full `main` CI run, `gsd --help`, `verify-workspace`, lifecycle
topology, closure evidence, and the installed bundle smoke checks.

## Validation and ownership

- Owner: Ship/operator.
- Validation window: PR closure CI, P-014/P-018 current-head verification,
  two-parent merge, and first full `main` CI.
- Rollback trigger: a required runtime, evidence, or merge-strategy invariant
  fails.
- Rollback procedure: revert the resulting two-parent merge commit with
  `git revert -m 1 <merge_sha>`.

## Documentation consistency audit

`AUDIT_FINDINGS_RESOLVED` for the pre-PR review. The bounded Phase 2 delta
audit is applied to these closure artifacts and the continuity summary before
commit; the record names the immutable observed revision and never substitutes
its own commit.

## Follow-ups

Stage-owned or operator-accepted follow-ups retained for disclosure:

- `0895EAAB`, `15663B56`, `F5E68E25`, `6315B15C`
- `5BD15410`, `DECF38C7`
- `39B23187`, `77D8685F`, `D116A777`
- `93674062`, `6CC6C494`, `8CD9213D`, `14828FE4`, `9C8D7F67`
- `E27E1D9C`, `34DCFFE6`, `62809BDF`
- `C1A9B34D`, `D932E04B`, `EF047BA9`, `416174CB`

These are `READY_WITH_FOLLOWUPS` disclosures, not resolved claims.

## Releasability

Status: `READY_WITH_CONDITIONS`. The required CLI validation passed. No release
blocker remains within shipment scope. The conditions above are satisfied by
explicit capture and disclosure; final release still requires current-head CI,
local readiness, Copilot completion, merge-commit strategy, and operator
authorization.

