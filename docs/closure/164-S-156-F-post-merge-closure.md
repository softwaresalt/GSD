---
shipment_id: "164-S"
feature_id: "156-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "37f9acc4efffd9b111ceaacafec2babc1883f6db"
close_path: "cascade"
close_evidence: "docs/closure/evidence/164-S-156-F-close-evidence.json"
---

# Post-Merge Closure: 164-S / 156-F

SHIP-6 template variable-resolution correctness (stash D00CB293 and 57A43F55).

## Summary

- Feature PR #15 merged to `main` as `37f9acc4efffd9b111ceaacafec2babc1883f6db` (merge commit, two parents); CI green (test, markdownlint, pipeline-topology, ci gate).
- Local multi-persona review (correctness, security, maintainability, architecture, constitution, template integrity, schema/CLI/docs coupling): 0 P0, 0 P1. In-scope findings fixed in `44f8cd0`.
- Copilot review: round 1 raised 1 finding (no-registry sentinel check skipped for the active tool), fixed in `1b7989c` with a regression test and resolved. Round 2 left a review-body note on install-harness marker handling, dispositioned to deferred stash `B28063A9` with a `Copilot-Review-Body-Disposition` comment. `gsd gate copilot-review 15` returned `PASS`.
- Topology gate `gsd gate pipeline-topology --mode agent --shipment 164-S --phase lifecycle` passed before closure.
- `shipment-reconcile` `mode: pre` (`expected_status: done`) ran under the shipment lock before any closure mutation and wrote `.backlogit/reconcile/164-S-pre-20261026T044652Z.md` (`reconstructed: false`): classifier `CASCADE`, qualifying feature set `[156-F]`, `PROCEED`.
- Step 0(d) agreement check: `agreed`. The contemporaneous pre-close `gsd shipment cascade-close --classify-only` evidence record reported `CASCADE` and engine `VERIFIED`, matching the Pre-Mode verdict and feature set.
- Close path `cascade`: the mutating `gsd shipment cascade-close` (`--detach`, final exit 0, engine `VERIFIED`, postcondition verdict `pass`) ran `backlogit shipment ship 164-S`; `164-S` archived with `archived_status: shipped` and `156-F` archived. Tasks `156.001-T` to `156.003-T` were already archived `done` and the ship normalised their metadata to status `archived`.
- Linked-Deliberation Disposition: `DISPOSITION_COMPLETE`, empty (`pre_close.linked_deliberation_disposition` is `null`; no manifest member links a deliberation).
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/164-S-post-20261026T045004Z.md`); no archive deletions.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stash `D00CB293` | not in the active stash (already retired); nothing to archive |
| Stash `57A43F55` | not in the active stash (already retired); nothing to archive |

## Decisions

- Option (B), an installer-resolved one-level block, was implemented as specified; no per-tool tokens, no schema or registry change (H4).
- Omission is an explicit per-line opt-in marker rather than a global rule, to keep unmarked templates byte-identical (H3).
- Only the `backlog-md` branches that rendered wrong were converted; correct `backlogit` branches were left as plain prose.

## Follow-ups

- Stash `B28063A9` (`DEFERRED SCOPE EXPANSION`): teach the LLM-driven install-harness render path the two new markers.
- Stash `6AE84DE7`: replace the prose-scraped no-registry sentinel with a structured schema field (needs deliberation; H4 forbade a schema change here).
- Stash `89BCBAB3`: plan path typo `backlog.tool_name` should read `backlog_tool.tool_name` (Stage-owned plan).
- All three left active for Stage triage.

## Compaction (P-020)

`compact-context` `target: all`: `docs/memory/` holds 7 files (about 21 KB), well below the 40-file / 500 KB threshold; no candidate qualified, so the run was a Tier-1 scan-only no-op. `compaction_status: done`.

## Releasability

READY. The change touches the Go renderer, templates, two installed mirrors and docs; no runtime service surfaces, so `runtime-verification` was not applicable.
Monitoring: `go test ./...` guards the contract, including whole-corpus render parity and the tool-scope fail-closed cases. Rollback: revert merge commit `37f9acc`.
Owner: Ship/operator. Validation window: next Stage harvest. Follow-ups: see above.
