---
shipment_id: "166-S"
feature_id: "158-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "dfbfbf4a31c087c38a35d54a345b3959c1648a93"
close_path: "cascade"
close_evidence: "docs/closure/evidence/166-S-158-F-close-evidence.json"
---

# Post-Merge Closure: 166-S / 158-F

SHIP-8 Stage size/complexity decomposition enforcement.

## Summary

- Feature PR #19 merged to `main` as `dfbfbf4a31c087c38a35d54a345b3959c1648a93` (merge commit); CI green (detect code changes, markdownlint, pipeline-topology, test, ci gate).
- Copilot review: 2 findings (reused-queued-shipment legacy-member exemption in `templates/agents/_stage.agent.md.tmpl`; case-sensitive block parity in `stage_sizing_enforcement_contract_test.go`). Both were fixed in `34fc006` and the threads resolved.
- Topology gate `gsd gate pipeline-topology --mode agent --shipment 166-S --phase lifecycle` passed before the closure attempts.
- `shipment-reconcile` `mode: pre` (`expected_status: done`) wrote `.backlogit/reconcile/166-S-pre-20261026T061511Z.md` for attempt 2 (classifier `CASCADE`, qualifying feature set `[158-F]`, `PROCEED`); the attempt-1 report `166-S-pre-20261026T061248Z.md` is retained as an audit record.
- Step 0(d) agreement check: `agreed`. The standalone `gsd shipment cascade-close --classify-only` run (exit 0, `CASCADE`, engine `VERIFIED`, evidence phase `pre_close`) agrees with the Pre-Mode report and ran before the mutating invocation.

## Close attempts (circuit breaker: attempt 2 of 3 succeeded)

- **Attempt 1 (failed)**: the mutating `gsd shipment cascade-close` ran `backlogit shipment ship 166-S`, which flipped the 166-S record to `shipped` and then failed with `persist item 158-F commit ... move temp over destination ... Access is denied` (transient Windows file-handle contention; exit 1, `postcondition_verdict: fail`). The finalized failure record is preserved unedited as `docs/closure/evidence/166-S-158-F-close-evidence-attempt1-failed.json`, SHA-256 `0B2F8A749EBB2B436A146129BCB5A71E37123E80C718E7E414241C90CED3738F` (hash verified identical after the move). Per `docs/compound/2026-10-23-cascade-close-failed-record-needs-authorized-move-aside.md`, the record was moved aside, never edited.
- **Recovery** (authorized by the operator's dark-mode recovery instruction for attempt 2 of 3; the discarded working-tree state was the tool's own partial write, fully reproducible by the rerun): `git checkout HEAD -- .backlogit/` reverted the partial write (166-S `shipped`, `158-F` moved to archive), the uncommitted `.backlogit/archive/158-F.md` was removed, and `backlogit sync` realigned the index with `HEAD` (`dfbfbf4`).
- **Attempt 2 (passed)**: `--classify-only` exit 0 (`CASCADE`, engine `VERIFIED`, phase `pre_close`); the mutating run exit 0, engine `VERIFIED`, `postcondition_verdict: pass`, evidence at `docs/closure/evidence/166-S-158-F-close-evidence.json`. `166-S` is archived with `archived_status: shipped`; `158-F` is archived (`archived_status: done`; it was still `active`, so the evidence classes it `inert_non_cascade_status`); `158.001-T` to `158.003-T` were already in `archive/` with status `done`, and the engine normalized their frontmatter (`status: archived`, `archived_status: done`, `commit`, `archived_from`) even though the evidence reports `member_mutations_detected: []`. `158-F` was archived as `done` by the engine's own cascade write, not by a separate done transition. Both evidence files are tool output and are not hand-edited.
- Engine-semantics evidence: the evidence JSON carries `engine_verdict: VERIFIED` without probe fields (gap tracked as stash `AE9B9055`). A contemporaneous probe, `backlogit version --no-update-check --format json`, returned `1.11.0`, the verified line `1.11` in `docs/engine-line-verification.md`.
- Linked-Deliberation Disposition: `DISPOSITION_COMPLETE`, empty (`linked_deliberation_ids == []`, empty dry-run `deliberation_plan`).
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/166-S-post-20261026T061630Z.md`); no archive deletions.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `custom_fields.source_stash_id` on 158-F / 166-S | not set; no stash entry to archive |

## Decisions

- The failed attempt was treated as a counted failure of the same operation. Unlike 223-S, the failure came after the shipment status write, so the working tree held partial state, which was reverted to `HEAD` before attempt 2.
- No closure state was hand-edited; the only manual file actions were the authorized move-aside of the failed evidence record and the restore of `.backlogit/` to `HEAD`.

## Follow-ups

All left active for Stage triage; owner Stage.

- Stash `5D768C0B` (`DEFERRED SCOPE EXPANSION`): document the SHIP-8 sizing enforcement in `docs/size-complexity-reference.md`, `docs/backlogit-operating-model.md` and `docs/backlogit-compatibility-matrix.md`.
- Stash `C754A19B` (`DEFERRED SCOPE EXPANSION`): define and enforce an aggregate shipment size/complexity budget.
- Stash `FE098366` (`DEFERRED SCOPE EXPANSION`): propagate per-task size ruleset provenance into the `size_composition` rollup.
- Stash `D456616B` (`DEFERRED SCOPE EXPANSION`): reconcile the registry's advertised feature set with backlogit's real capability surface.
- Stash `2940EA5F` (`DEFERRED SCOPE EXPANSION`): 168-S becomes claim-eligible once 166-S ships while harness-ready blocker `76EBDE6D` remains open.
- Tooling: the evidence `member_mutations_detected` list under-reports engine writes in both attempts (the `--message` also differed: attempt 1 used the default `chore(backlog): close 166-S (SHIP-8)`, attempt 2 the explicit merge-commit message; the traceability sha is identical).
- Tooling: `gsd shipment cascade-close` should tolerate or retry transient `Access is denied` renames, and `--replace-pre-close` should supersede finalized failure records (see the 2026-10-23 compound learning).

## Compaction (P-020)

`compact-context` `target: all` ran its bounded Tier-1 consolidation of the just-closed release unit's memory: the session memory was consolidated into `docs/memory/compacted/2026-10-26-166-s-ship8-compacted.md` and the original placed under `docs/archive/memory/2026-10-26-166-s-ship-closure.md`. Files compacted: 1; plans consolidated: 0; closure records compacted: 0. No other candidate qualified. `compaction_status: done`.

## Releasability

READY. SHIP-8 changes Stage agent templates, a Go contract test and docs; no runtime service surfaces, so `runtime-verification` was not applicable.
Monitoring: `go test ./...` runs `stage_sizing_enforcement_contract_test.go`. Rollback: revert merge commit `dfbfbf4`.
Owner: Ship/operator. Validation window: next Stage harvest. Follow-ups: see above.
