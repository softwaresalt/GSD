---
shipment_id: "165-S"
feature_id: "157-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "12d79c701b34a441e9b83e0c9dd8b6ad38301a82"
close_path: "cascade"
close_evidence: "docs/closure/evidence/165-S-157-F-close-evidence.json"
---

# Post-Merge Closure: 165-S / 157-F

SHIP-7 installed backlog-registry parity restoration and drift guard.

## Summary

- Feature PR #17 merged to `main` as `12d79c701b34a441e9b83e0c9dd8b6ad38301a82` (merge commit); CI green (test, markdownlint, pipeline-topology, ci gate).
- 157.001-T verified a zero-delta baseline: `.gsd/backlog-registry.yaml` is byte-identical to the backlogit registry template (SHA-256 `f1fe8ea8...4b41d8`, before equals after; 54 operations including `stash_remove`, 23 features including `sizing: true` and `scheduler_baseline_claim: false`, sizing field map present in both `update_task.params` and `field_mapping`). The manifest checksum already matched and `gsd verify-workspace` passes. No policy, role or approval surface changed.
- 157.002-T added the fail-closed parity guard `internal/verifyworkspace/backlog_registry_parity_test.go`. 157.003-T corrected the `backlog-md` launcher to `bunx backlog.md mcp start` and declared `features.shipments: false`.
- Local multi-persona review (correctness, security, maintainability, architecture, constitution, template integrity, schema/CLI/docs coupling): 0 P0, 0 P1. In-scope findings were fixed; out-of-scope findings were captured as stash entries.
- Copilot review: 2 findings. The launcher finding was fixed in `9183809` and resolved. The CI-filter finding was deferred to stash `A0CB7681` with a reply citing the entry and resolved. `gsd gate copilot-review 17` returned `PASS`.
- Topology gate `gsd gate pipeline-topology --mode agent --shipment 165-S --phase lifecycle` passed before closure.
- `shipment-reconcile` `mode: pre` (`expected_status: done`) ran under the shipment lock before any closure mutation and wrote `.backlogit/reconcile/165-S-pre-20261026T052723Z.md` (`reconstructed: false`): classifier `CASCADE`, qualifying feature set `[157-F]`, `PROCEED`.
- Step 0(d) agreement check: `agreed`. The standalone `gsd shipment cascade-close --classify-only` run (exit 0, `CASCADE`, engine `VERIFIED`, evidence phase `pre_close`) agrees with the Pre-Mode report, and ran before the mutating invocation. The Pre-Mode report was written at 05:27:23Z, before the evidence `pre_close.captured_at` of 05:27:38Z and the mutating `backlogit shipment ship` call.
- Close path `cascade`: the mutating `gsd shipment cascade-close` (`--detach`, exit 0, engine `VERIFIED`, postcondition verdict `pass`) ran `backlogit shipment ship 165-S`; `165-S` archived with `archived_status: shipped` and `157-F` archived (`archived_status: done`, the feature was still `active` when the ship archived it; the evidence classes it `inert_non_cascade_status`). Tasks `157.001-T` to `157.003-T` were already archived `done`. The evidence file is tool output and is not hand-edited.
- Engine-semantics evidence: the generated evidence JSON records `engine_verdict: VERIFIED` but no probe fields (the tool assigns the label; gap captured as stash `AE9B9055`). A contemporaneous probe on the CLI surface the close used, `backlogit version --no-update-check --format json` at closure, returned version `1.11.0`, commit `131577c`, which is the verified line `1.11` in `docs/engine-line-verification.md`. The evidence JSON is preserved unedited.
- Linked-Deliberation Disposition: `DISPOSITION_COMPLETE`, empty. The evidence record carries `pre_close.pre_classification.linked_deliberation_ids == []` and an empty dry-run `deliberation_plan`.
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/165-S-post-20261026T052814Z.md`); no archive deletions.
- `gsd gate closure-evidence --path docs/closure/165-S-157-F-post-merge-closure.md --shipment 165-S --json` returned exit 0 (`passed: true`) with the finalized frontmatter.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stash `2E67938C`, `6443A499`, `0A86267A`, `56803680` | no active line with those ids in `.backlogit/stash.jsonl` at closure (already retired); nothing to archive |

## Decisions

- The zero-delta baseline satisfied the diff and regeneration steps; the historical 23-operation and 7-feature count gate was superseded.
- The parity guard follows the task contract literally; tightening it is a deferred follow-up.
- The `backlog-md` launcher fix went one step beyond the task text (`mcp start`, not bare `mcp`), because Copilot showed upstream registers the server only under `mcp start`; this stays within the same contract surface (the launcher command).
- `stash_remove` stays declared for parity. It is deprecated in favor of `stash_archive`; the template carries no machine-readable deprecation marker (documented as a finding).

## Follow-ups

All left active for Stage triage; owner Stage.

- Stash `37CE0C32` (`DEFERRED SCOPE EXPANSION`): stale `bunx backlog-md` in `schemas/backlog-tool-registry.schema.json` and the workspace-discovery skill probe.
- Stash `BFB71C49` (`DEFERRED SCOPE EXPANSION`, needs deliberation): harden the parity guard (validate override values, fail on installed-only operations and features).
- Stash `AE9B9055` (`DEFERRED SCOPE EXPANSION`): cascade-close evidence records no engine-version probe fields (Copilot PR #18 finding).
- Stash `A0CB7681` (`DEFERRED SCOPE EXPANSION`): the CI paths-filter excludes `.gsd/**`, so registry-only PRs skip the parity test.

## Compaction (P-020)

`compact-context` `target: all` ran its bounded Tier-1 consolidation of the just-closed release unit's memory: the session memory was consolidated into `docs/memory/compacted/2026-10-26-165-s-ship7-compacted.md` and the original placed under `docs/archive/memory/2026-10-26-165-s-ship-closure.md`. Files compacted: 1; plans consolidated: 0; closure records compacted: 0. No other candidate qualified. `compaction_status: done`.

## Releasability

READY. The change touches a Go test, the `backlog-md` registry template (the backlogit registry template and installed registry are unchanged) and docs; no runtime service surfaces, so `runtime-verification` was not applicable.
Monitoring: `go test ./...` runs the parity guard (except for registry-only PRs, see `A0CB7681`). Rollback: revert merge commit `12d79c7`.
Owner: Ship/operator. Validation window: next Stage harvest. Follow-ups: see above.
