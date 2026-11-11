---
id: 237-S-disposition-halt
shipment_id: 237-S
feature_id: 230-F
mode: safe-close
observed_revision: d000b636c8cd0ee9b65a87aa524f2ec01f5e656a
close_path: cascade
close_evidence: docs/closure/evidence/237-S-230-F-close-evidence.json
pre_report_path: .backlogit/reconcile/237-S-pre-20261111T081600Z.md
agreement_check: agreed
close_path_recommendation: CLOSED
linked_deliberation_disposition: []
unresolved_references: []
disposition_archive_calls: 0
disposition_gate: not-run
post_mode: not-run
recommendation: "HALT — worker preservation check detected Git index drift"
---

# Shipment 237-S Close Success and Worker Halt

## Completed Close

The normal reconcile lock was acquired successfully. Pre-mode returned
`PROCEED`, classifier `CASCADE`, qualifying feature IDs `[230-F]`.
Step 0(d) compared that exact pre-report with the classify-only evidence
within the same lock hold and returned `agreed`.

Both CLI invocations exited 0:

```text
.\.bin\gsd.exe shipment cascade-close --classify-only --shipment 237-S --feature 230-F --sha d000b636c8cd0ee9b65a87aa524f2ec01f5e656a --json
.\.bin\gsd.exe shipment cascade-close --shipment 237-S --feature 230-F --sha d000b636c8cd0ee9b65a87aa524f2ec01f5e656a --message "Merge pull request #85 from softwaresalt/feat/line-ending-checksum-normalization-verify-worksp" --author "Derek Williams" --timeout 300 --caller-wait 900 --json
```

The mutating result is `postcondition_verdict: pass`, `phase: post_close`,
`mutation_state: completed`, with no failures. The engine is the exact
workspace-local `.bin/backlogit.exe`, version `1.13.0`, commit `5d47e8d`,
probe surface `cli`, verdict `VERIFIED`.
Its recorded invocation ran from `2026-11-11T08:17:06.425195Z` to
`2026-11-11T08:18:45.238761Z`, duration 98.804 seconds, without timeout.

The requested 300-second timeout was retained. The evidence's legacy
recommended timeout is 1605 seconds; an observed recent-workspace
throughput bound from the six latest successful closures, 227-S through
232-S, was recalibrated before mutation: `F=0`, `P=16` seconds (rounded-up
maximum total duration per closure artifact), `N=6`, yielding
`B=ceil(1.5*(F+P*N))=144` seconds. These samples used engine 1.12.0,
not the current 1.13.0. The evidence's recommendation was not edited.
The installed skill's prose lists verified lines 1.11 and 1.12; the
authoritative CLI registry additionally verifies 1.13.

## Halt and Disposition

After the successful close, the worker's additional preservation assertion
failed because the raw Git index hash changed. Read-only diagnosis found
one staged change:

```text
R100 .backlogit/queue/237-S.md -> .backlogit/archive/237-S.md
```

No explicit staging command was issued by the worker. The index was clean
at the pre-mode baseline; the staged rename appeared during the authorized
close. This is an extra conservative worker check, not a failure of the
CLI's close-path postcondition gate. The worker nevertheless stopped under
the instruction to halt on an anomaly, without unstaging, retrying the
close, repairing data, or changing scope.

The pre-close disposition snapshot and post-close evidence's deliberation
plan both contain `entries: []`, with zero missing and zero applied.
Zero disposition archive calls occurred. No linked Stage artifact was
archived or edited. The disposition baseline and final disposition gate
were not run, so **DISPOSITION_COMPLETE is not claimed**. Formal post-mode
was not run and no post-mode report was produced.

The normal reconcile lock was released with its in-memory ownership token,
exit 0; release reported the expected warning that the original queue
shipment file no longer exists. No pair lock was deleted or altered by
the worker. Do not rerun the mutating cascade: its evidence is finalized.

## Read-Only Archive Verification

A separate read-only diagnostic after the halt verified exactly one
archive record and no queue twin for every identity below:

| ID | Archive path | Status | Archived status | Parent |
|---|---|---|---|---|
| 230-F | `.backlogit/archive/230-F.md` | archived | done | absent |
| 230.001-T | `.backlogit/archive/230.001-T.md` | archived | done | 230-F |
| 230.002-T | `.backlogit/archive/230.002-T.md` | archived | done | 230-F |
| 230.003-T | `.backlogit/archive/230.003-T.md` | archived | done | 230-F |
| 230.004-T | `.backlogit/archive/230.004-T.md` | archived | done | 230-F |
| 237-S | `.backlogit/archive/237-S.md` | archived | shipped | absent |

Every record carries merge commit
`d000b636c8cd0ee9b65a87aa524f2ec01f5e656a`.
`git ls-files --deleted -- .backlogit/archive/` returned no paths:
**zero archive deletions**. This diagnostic is not represented as a
completed, lock-held post-mode invocation.

## Safety Preservation

Read-only comparison against pre-close SHA-256 baselines found no byte
changes in `docs/plans/`, `docs/decisions/`, `docs/reviews/`,
`.backlogit/stash.jsonl`, the archive stash file when present, or the
untracked resolved `checkpoint-20261111-074935.json`.
The active stash SHA-256 remains
`f1c55e2d5d3416b6bd9860e1fcbb9b263ff1bcd4f4dc453b6b2920ff372fd9a6`.
The branch and HEAD remain unchanged. No reference submodule was staged.
No commit, push, PR operation, source/test/config edit, top-level closure
document, memory compaction, or stash mutation was performed.

The engine changed the authorized archive records and also updated
existing item event logs. Those changes and the staged shipment rename
remain untouched for the owning parent to inspect.

## Handoff

The cascade itself is successfully complete. The parent must explicitly
disposition the staged-rename observation and finish the empty-set
disposition and post-reconciliation under a normally acquired reconcile
lock. Do not recreate or overwrite the finalized evidence record.
Ignored helper scripts remain under `.proof-scratch/237-close/`; they
contain no lock capability token.
