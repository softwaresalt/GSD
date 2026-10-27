---
shipment_id: "167-S"
feature_id: "159-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "c2a26e1afd45b36e21c18329dc2c796b5d7bec37"
close_path: "cascade"
close_evidence: "docs/closure/evidence/167-S-159-F-close-evidence.json"
---

# Post-Merge Closure: 167-S / 159-F

SHIP-9 — Backlog and docs traceability hygiene.

## Summary

- Feature PR #29 merged to `main` as `c2a26e1afd45b36e21c18329dc2c796b5d7bec37` (merge commit).
- `shipment-reconcile` `mode: pre` (`expected_status: done`) reported `PROCEED`: classifier `CASCADE`, qualifying feature set `["159-F"]`; report `.backlogit/reconcile/167-S-pre-20261027T171721Z.md`. Step 0(d) agreement check: `agreed`.
- Close path `cascade`: `gsd shipment cascade-close` (engine `VERIFIED`, exit 0, postcondition verdict `pass`); `167-S` archived with `archived_status: shipped`, `159-F` archived with `archived_status: done`; tasks `159.001-T` to `159.003-T` were already archived and were normalised.
- Linked-Deliberation Disposition: `linked_deliberation_ids: []` (`DISPOSITION_COMPLETE`, nothing archived).
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/167-S-post-20261027T172100Z.md`).
- Source stash entries are named only in the feature description prose (no `source_stash_id` custom field), so no manifest-derived stash retirement was performed.

## Initial cascade-close failure (disclosure)

The first mutating `cascade-close` attempt exited 6: backlogit's 10-second git-ancestry context deadline was exceeded under host load from duplicate `backlogit mcp` processes (`159.003-T` lineage check aborted). No mutations occurred. After the operator-authorized Option 1 (duplicate MCP processes stopped, failed evidence/journal/stale reports removed), a clean `--classify-only` and mutating `cascade-close` succeeded. Three `backlogit mcp` processes were still present at retry time and did not cause a failure.

## Engine verification evidence gap

The evidence record's `engine_verdict: VERIFIED` is tool-assigned without a binary SHA-256, version or commit identifying the engine probed; this is the gap tracked as `AE9B9055`. The verdict is recorded as reported, not independently proven.

## Pre-close evidence provenance

`docs/closure/evidence/167-S-159-F-classify-only-output.json` is the verbatim stdout of the standalone `--classify-only` run (record written at `2026-10-27T17:17:21Z`). The mutating run re-captured `pre_close` itself (`pre_close.captured_at` `2026-10-27T17:17:42Z`) and overwrote the evidence record, so the classify-only output file is retained as the earlier, separately captured pre-close classification; both report `CASCADE` / `VERIFIED`.

## Follow-ups

- Deferred entries captured in PR #29: `495204ED` (Go verifier for per-directory recursive P-020 property), `BAEB8393` (docs/plans Phase 2 consolidation); left active for Stage triage.
- `AE9B9055`: engine identity evidence for closure records.

## Compaction (P-020)

`compact-context` `target: all`: the `167-S` session memory was consolidated into `docs/memory/compacted/2026-10-27-167-s-ship9-compacted.md`; no verbose original existed to archive. `compaction_status: done`.

## Releasability

READY. Docs and backlog-only change; no runtime surfaces. Monitoring: markdownlint and `go test ./internal/frontmatter ./internal/verifyworkspace/...`. Rollback: revert merge commit `c2a26e1`. Owner: Ship/operator. Validation window: next Stage harvest.
