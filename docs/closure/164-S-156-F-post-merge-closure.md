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
- Step 0(d) agreement check: `agreed`. The contemporaneous pre-close classification agrees with the Pre-Mode report: the standalone `gsd shipment cascade-close --classify-only` run (exit 0, `CASCADE`, engine `VERIFIED`, evidence phase `pre_close`) and the evidence record's `pre_close.pre_classification` both give `CASCADE` with the single feature member `156-F`; the evidence `pre_close.captured_at` precedes the mutating invocation's `started_at`. The Pre-Mode report was written at 04:46:52Z, before any closure mutation.
- Close path `cascade`: the mutating `gsd shipment cascade-close` (`--detach`, final exit 0, engine `VERIFIED`, postcondition verdict `pass`) ran `backlogit shipment ship 164-S`; `164-S` archived with `archived_status: shipped` and `156-F` archived. Tasks `156.001-T` to `156.003-T` were already archived `done` and the ship normalised their metadata (status `archived`, `archived_from`, `archived_status: done`, `commit` stamped), and moved `156-F` from `queue/` to `archive/`. The evidence JSON's summary line "all 4 member(s) remained unmutated" and `member_mutations_detected: []` refer only to the engine-inert check; the member SHA-256 changes are this expected archive normalisation (see follow-up stash `808566C7`). The evidence file is tool output and is not hand-edited.
- Linked-Deliberation Disposition: `DISPOSITION_COMPLETE`, empty. The evidence record carries `pre_close.pre_classification.linked_deliberation_ids == []` and `pre_close.deliberation_plan.entries == []` (dry run); no manifest member links a deliberation.
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/164-S-post-20261026T045004Z.md`); no archive deletions.
- `gsd gate closure-evidence --path docs/closure/164-S-156-F-post-merge-closure.md --shipment 164-S --json` returned exit 0 (`passed: true`) with the finalized frontmatter.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stash `D00CB293` | absent from `backlogit stash list` at closure (already retired); nothing to archive |
| Stash `57A43F55` | absent from `backlogit stash list` at closure (already retired); nothing to archive |

## Decisions

- Option (B), an installer-resolved one-level block, was implemented as specified; no per-tool tokens, no schema or registry change (H4).
- Omission is an explicit per-line opt-in marker rather than a global rule, to keep unmarked templates byte-identical (H3).
- Only the `backlog-md` branches that rendered wrong were converted; correct `backlogit` branches were left as plain prose.

## Follow-ups

All left active for Stage triage; owner Stage.

- Stash `B28063A9` (`DEFERRED SCOPE EXPANSION`): teach the LLM-driven install-harness render path the two new markers. The Copilot round-2 review-body note was dispositioned into this entry.
- Stash `6AE84DE7`: replace the prose-scraped no-registry sentinel with a structured schema field (needs deliberation; H4 forbade a schema change here).
- Stash `89BCBAB3`: `docs/plans/2026-08-31-ship6-template-variable-resolution-correctness-plan.md` names `backlog.tool_name`; the real schema path is `backlog_tool.tool_name` (Stage-owned plan).
- Stash `808566C7`: cascade-close evidence says members "remained unmutated" despite SHA changes, and the classifier's inertness predicate treats archive-resident `done` members as inert although Ship Step 5(c) and the skill define inert as `status: archived` (needs deliberation; also present in 219-S).

## Compaction (P-020)

`compact-context` `target: all` ran its bounded Tier-1 consolidation of the just-closed release unit's memory (the completed-work rule): the verbose session memory `docs/memory/2026-10-26-164-s-ship-closure.md` was consolidated into `docs/memory/compacted/2026-10-26-164-s-ship6-compacted.md` and the original moved (not deleted) to `docs/archive/memory/2026-10-26-164-s-ship-closure.md`. Files compacted: 1; plans consolidated: 0; closure records compacted: 0 (this release unit's closure is only minutes old); active task checkpoints preserved: 0 for this unit. No other candidate qualified (`docs/memory/` is far below the 40-file / 500 KB thresholds). `compaction_status: done`.

## Releasability

READY. The change touches the Go renderer, templates, two installed mirrors and docs; no runtime service surfaces, so `runtime-verification` was not applicable.
Monitoring: `go test ./...` guards the contract, including whole-corpus render parity and the tool-scope fail-closed cases. Rollback: revert merge commit `37f9acc`.
Owner: Ship/operator. Validation window: next Stage harvest. Follow-ups: see above.
