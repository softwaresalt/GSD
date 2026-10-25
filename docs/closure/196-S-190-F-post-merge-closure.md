---
shipment_id: "196-S"
feature_id: "190-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "2ab654a0d5fb0ec833cafddfaf49067590bb3ab7"
close_path: "cascade"
close_evidence: "docs/closure/evidence/196-S-190-F-close-evidence.json"
---

# Post-Merge Closure: 196-S / 190-F

IM-10 harness-architect render parity: LF pin for the harness-architect template (`190.001-T`) and a byte-exact installed-mirror render test (`190.002-T`).

## Summary

- Feature PR #3 merged to `main` as `2ab654a0d5fb0ec833cafddfaf49067590bb3ab7` (merge commit).
- Shipment `196-S` closed via the P-015 `CASCADE` path (`gsd shipment cascade-close`); postcondition verdict `pass`.
- `196-S` is archived with `archived_status: shipped`; `190-F`, `190.001-T` and `190.002-T` are archived with `archived_status: done`.
- Skill reconcile pre-mode `PROCEED` (`.backlogit/reconcile/196-S-pre-20261025T161500Z.md`); post-mode `PROCEED` (`.backlogit/reconcile/196-S-post-20261025T162000Z.md`).
- Linked-deliberation disposition: none linked.
- Source stash `9144435A` was not an active stash entry at closure; no retirement was needed.

## Gate regression fixed during closure

The first cascade attempt exited `5` (`POSTCONDITION_MEMBER_MUTATED`) on `190.001-T` and `190.002-T`. `backlogit move --status done` relocates a task into `archive/` with `status: done` and `archived_status: null`; that is not truly archived (Member-Class Status Contract R-1). The cascade then correctly transitions it to `status: archived, archived_status: done`, but `compareMemberSnapshots` in `internal/gates/cascade_evidence.go` only tolerated that for `-F` members.

Fix: the tolerated `done -> archived` re-archive now applies to any member whose pre-state `status` is not `archived` (or to a feature member), still requiring an unchanged body and `parent_id`. A truly pre-archived non-feature member whose bytes change still fails closed. Unit test: `TestCompareMemberSnapshotsArchiveResidentDoneTask`.

## Compaction (P-020)

`compact-context` `target: all`: `docs/memory/` holds 0 files (below the 40-file / 500 KB threshold); Tier-1 scan-only no-op. `compaction_status: done`.

## Releasability

No runtime surfaces touched. Monitoring, rollback and owner: tool-only change; rollback by reverting the merge commit; owner: Ship/operator. Follow-ups: none.
