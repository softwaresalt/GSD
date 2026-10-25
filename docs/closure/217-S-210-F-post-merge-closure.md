---
shipment_id: "217-S"
feature_id: "210-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "d66e818b6d5fe4b87401c937cd99bb778a01a614"
close_path: "cascade"
close_evidence: "docs/closure/evidence/217-S-210-F-close-evidence.json"
---

# Post-Merge Closure: 217-S / 210-F

Operator-editable P-011 carry-forward configuration (`carry-forward.yaml`, `config.yaml`, self-reference).

## Summary

- Feature PR #1 merged to `main` as `d66e818b6d5fe4b87401c937cd99bb778a01a614` (merge commit).
- Shipment `217-S` closed via the P-015 `CASCADE` path (`gsd shipment cascade-close`); postcondition verdict `pass`.
- `217-S` is archived with `archived_status: shipped`; `210-F` and `210.001-T`..`210.007-T` are archived.
- Skill reconcile post-mode: `PROCEED` (`.backlogit/reconcile/217-S-post-20261025T093000Z.md`).
- Linked-deliberation disposition: none linked.

## Go-port regressions fixed during closure

`217-S` was the first shipment closed after the Python-to-Go port; the classifier wrongly returned `SAFE_CLOSE`.
Fixes in this closure branch:

1. `internal/gates/shipment_closure.go`: a live queued shipment in `active` (not only `shipped`) status is cascade-eligible; a qualifying root feature (`active`/`done`, no parent) is engine-inert.
2. `internal/gates/cascade_evidence.go`: an already-archived explicit feature member re-archived by the engine is not an unexpected mutation.
3. `internal/shipmentclose/workflow.go`: `backlogit shipment ship` now receives `--sha`.

Unit tests added in `internal/gates/gates_test.go`.

## Compaction (P-020)

`compact-context` `target: all`: `docs/memory/` holds 0 files (below the 40-file / 500 KB threshold); Tier-1 scan-only no-op. `compaction_status: done`.

## Releasability

No runtime surfaces touched. Monitoring, rollback and owner: tool-only change, rollback by reverting the merge commit; owner: Ship/operator. Follow-ups: none.
