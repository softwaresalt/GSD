---
shipment_id: "229-S"
feature_id: "222-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "ad1e99d737e021d0a99b97ae86b17c2f777e5bec"
close_path: "cascade"
close_evidence: "docs/closure/evidence/229-S-222-F-close-evidence.json"
conditions: []
---

# Post-Merge Closure: 229-S / 222-F

CAP-A1 (Batch 1 of 3): dark-factory staging-handoff autonomy, the Two-Part Clean-Tree Contract (Part A always-allowed files, Part B `.gsd/worktree-baseline.json` foreign-delta tracker with `FOREIGN_FILE_OVERLAP`), P-011 stash-reference narrowing, `pre_claim` `worktree_cleanliness` surfacing, closure and topology gate hardening, `OP_ADD_DEPENDENCY_MCP` derivation, and Orchestrator, Stage, Ship and `install-harness` template and mirror alignment.

## Summary

- Feature PR #64 merged to `main` as `ad1e99d737e021d0a99b97ae86b17c2f777e5bec` (merge commit, two parents verified: `47fc829` and `c6da11a`); reviewed HEAD and PR HEAD `c6da11a7eaec4c039f9a3c15086e8670a36ceaba`, last code-affecting HEAD `7e82f2edee2dca25cf7692cba3d33aa510626170`.
- Tasks `222.001-T`..`222.005-T` completed and archived. Per-task commits: `874f7fd` (clean-tree Part A/B, stash-reference narrowing, `pre_claim` cleanliness surfacing), `30f8496` (closure predicate doc, terminal backlog statuses, topology and closure tests), `84dd4ed` (`OP_ADD_DEPENDENCY_MCP` derivation), `f9c9c7c` (policies, closure and reconcile skills, topology gate doc), `2c9d3e4` (Orchestrator, Stage, Ship and `install-harness` templates and mirrors). Review-fix commits: `b7d3ba3`, `8bb05c3`, `126f115`, `b1d4b2c`, `f64d0fd` and `7e82f2e`. The three code tasks took the harness-ready route (RED record before claim); `222.004-T` and `222.005-T` declare `harness-surface:none`.
- Review: Copilot review on PR #64 ran four rounds with in-scope findings fixed by the commits above. `gsd gate copilot-review 64 --repo softwaresalt/GSD --enforcement auto` returned PASS on `c6da11a` (0 blocking, 0 advisory, 11 resolved threads and review-body findings dispositioned) after one 300 s `REVIEW_TIMEOUT` re-armed by the re-review request and a second 540 s wait, and was re-run immediately before merge (PASS). CI (`ci gate`, `detect code changes`, `markdownlint`, `pipeline-topology (ambient)`, `test`) was green.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/229-S-pre-20261031T042600Z.md`; the filename timestamp is nominal, the frontmatter `timestamp` is the observed file write time `04:25:36Z`, which lies after the pre-close record capture (`pre_close.captured_at` `04:25:28Z`) and before the mutating run started (`invocation.started_at` `04:25:43Z`)): classifier `CASCADE`, qualifying features `[222-F]`. Step 0(d) agreement check: `agreed` (the evidence record's `pre_close.classifier_verdict: CASCADE`, `qualifying_feature_ids: [222-F]`, `selected_close_path: cascade` and `engine_verdict: VERIFIED` match the Pre-Mode report).
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 (engine `VERIFIED` on the CLI surface, backlogit 1.12.0 / `718e710`); the mutating `--detach --timeout 2500` run (budget `B = ceil(1.5 * (800 + 45 * 7)) = 1673` s, raised above the default for host-load margin) finished inside the acknowledgement window with exit 0, postcondition `pass`, 75.5 s command duration, `member_mutations_detected: []`. `229-S` is archived with `archived_status: shipped`; `222-F` and tasks `222.001-T`..`222.005-T` are archived (`archived_status: done`). No direct `backlogit shipment ship` call was made by Ship.
- Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` with no archival: the disposition set was empty. `mode: post` returned `PROCEED` (`.backlogit/reconcile/229-S-post-20261031T042800Z.md`; nominal filename timestamp, observed file write time `04:27:12Z` after the run finished at `04:26:58Z`).

## Close path and verification gaps

- **Engine line (contemporaneous)**: `pre_close.engine_semantics` records the contemporaneous CLI probe (`probe_surface: cli`, version `1.12.0`, commit `718e710`) and `engine_verdict: VERIFIED`; the mutating run re-probed without difference.
- **Closure-condition governance**: no open (`satisfied: false`) closure condition remains for this shipment (`conditions: []`), so no `closure-condition` tracking task or successor `blocks` edge was needed.
- **Lock handling**: the single-writer lock token was captured once and held in memory only (never written to disk) across Pre-Mode, the classify-only run, the detached mutating run and release with `-Token` (`RELEASE_EXIT=0`); no other writer was active. The release printed a warning that the target file no longer existed because the cascade had archived it; this is the expected already-moved case.
- **Workspace binary**: verification used a temporary rebuilt binary under the Git-ignored `.proof-scratch/`, deleted before commit; the root `gsd.exe` is not rebuilt by this closure.
- **Operator edit in the worktree**: `.gsd/config.yaml` carries an operator `model_routing.ship.escalation` edit (not part of this shipment). `.gsd/config.yaml` is a Part A always-allowed path and is excluded from Part B baseline capture, so `FOREIGN_FILE_OVERLAP` does not protect it; it was preserved by explicitly excluding it from staging (this closure stages only named paths) and is not committed by this closure.
- **Review-thread reply handling**: the REST comment id in the activation directive returned HTTP 404 for the REST reply endpoint, so the reply and resolution were posted through the GraphQL thread node (`PRRT_kwDOVWDC_s6yNNg3`, comment node `PRRC_kwDOVWDC_s8AAAABCA_jVg`); no stray comment was created.

## Releasability

Status `READY` (workspace profile: releasability not required; `runtime_surfaces.cli: true` applies). The change adds Go gate and docs-only-check behavior, policy text, skill and agent template text, and tests.

- Invariants to preserve: the two-part clean-tree contract (Part A files `.gitignore`, `.gsd/config.yaml` and `<backlog>/stash.jsonl` always allowed dirty; Part B `.gsd/worktree-baseline.json` is Git-ignored and `FOREIGN_FILE_OVERLAP` halts when Ship's own work touches a foreign path); the baseline-side ignore scan passes `--exclude-from` in Git precedence order with the HEAD `.gitignore` rules last; templates and mirrors stay in render parity with manifest checksums (`gsd verify-workspace` 0 drift); `TestCarryForwardPolicyAndShipWordingParity` substrings stay in the Ship agent text.
- Monitoring plan: CI on `main` (`test`, `markdownlint`, `pipeline-topology`); `gsd verify-workspace` (0 blockers, 0 warnings, 89 rendered, 12 skipped); `gsd gate copilot-review` on every subsequent PR; watch `WORKTREE_DIRTY` and `FOREIGN_FILE_OVERLAP` outcomes on the next Ship claims. Rollback trigger: a `verify-workspace` blocker or false `FOREIGN_FILE_OVERLAP` or `WORKTREE_DIRTY` halt on legitimate carry-forward state. Rollback procedure: `git revert -m 1 ad1e99d737e021d0a99b97ae86b17c2f777e5bec` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: starts at this merge. Batches 2 and 3 of CAP-A1 (`230-S`, `231-S`) were already staged on 2026-10-30, before this feature merged, so those runs cannot validate the merged staging behavior. Completion criterion: (1) the first Stage session run in dark mode after this merge publishes its staging branch (`chore/stage-{shipment_id}`) through PR creation, P-014 and P-018 verification and `--merge` without waiting for operator-only publication, and (2) the next Ship claim after this merge reports `worktree_cleanliness` on its `pre_claim` result with `WORKTREE_CLEAN` or `CARRY_FORWARD_ELIGIBLE` and no false `FOREIGN_FILE_OVERLAP`. Until both are observed, the validation window stays open. Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/222-f-dark-factory-autonomy-and-clean-tree` at merged `main` (`ad1e99d`) on 2026-10-31 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| build | `go build ./...` | exit 0 |
| vet | `go vet ./...` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, blockers 0, warnings 0, 89 rendered, 12 skipped |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, 24 valid records, no blocking records (before this session's closure checkpoint was created and resolved) |
| test suite | `go test -count=1 ./...` | every package `ok` on the merged tree |
| copilot-review gate | `gsd gate copilot-review 64 --repo softwaresalt/GSD --enforcement auto` | PASS (exit 0) |

Verdict: `PASS`; no release blocker. Scratch material lives under the Git-ignored `.proof-scratch/` and is not committed.

## Documentation audit

Feature audit outcome: audited; template and mirror pairs and manifest checksums consistent (`verify-workspace` 0 drift), no deferred audit findings; the PR body Documentation Consistency Audit records the same outcome at the reviewed HEAD. Delta re-audit of the closure artifacts created in this closure: candidate tree of the closure branch before commit, no inconsistency found.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `custom_fields.source_stash_id` on 222-F / 229-S | not set; the seven consumed stash entries (`3B15D28F`, `1DBB2469`, `635D7BAC`, `A851D81B`, `E148C09C`, `0F2780DA`, `C93F194B`) were already archived by Stage harvest, so there is no entry to retire |
| `custom_fields.source_deliberation_id` / `linked_deliberation_disposition` | no `source_deliberation_id` set; disposition set empty (`DISPOSITION_COMPLETE`, zero archivals); the source deliberation document `docs/decisions/2026-10-30-dark-factory-autonomy-and-clean-tree-deliberation.md` is a plan reference, not a backlog deliberation record |

Report: `[SHIP] Source artifacts archived: 0 stash, 0 deliberations`.

## Decisions

- **Operator-authorized review-cycle extension (P-021 C4)**: the per-PR review-fix cycle bound was reached on PR #64. The operator explicitly authorized one bounded additional review-fix cycle, in the `DARK_MODE_ACTIVE` activation contract, to fix the single remaining in-scope Copilot thread (`PRRC_kwDOVWDC_s8AAAABCA_jVg`, Git ignore-source precedence in the baseline-side ignore scan). That finding passed the P-021 C1 same-contract-surface test as a completion of the authorized clean-tree change, so it was fixed directly (`7e82f2e`, with `TestNewlyIgnoredPathsHonorsGitIgnoreSourcePrecedence`). The extension did not open any other out-of-scope expansion; out-of-scope findings stayed captured as deferred entries (`E3B2BD22`, `630040C3`, `3B787D6C`).
- Followed the skill's CASCADE routing under the dark-mode destructive-command pre-authorization (`gsd shipment cascade-close` for `229-S` named in the activation contract); the mutating run used `--detach`.
- Merged PR #64 with `--merge` under the pre-authorized merge approval after P-014 (local readiness at the current HEAD) and P-018 (PASS) with green CI; the admin fallback was not needed or used.
- Escalation route: this closure ran on `ship.escalation` after three pre-work halts on the base `ship` route; `.gsd/config.yaml` and `.github/agents/_ship.agent.md` were left as found.

## Follow-ups

- Stash `E3B2BD22`, `630040C3`, `3B787D6C` (deferred scope expansions on Part B baseline lifecycle hardening and baseline lifecycle edge cases, captured per P-021 C2, to be triaged by Stage). Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-31-229-s-dark-factory-autonomy-and-clean-tree-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-30-stage-229-s-dark-factory-autonomy-and-clean-tree.md`, `docs/archive/memory/2026-10-31-229-s-ship-closure.md` |
| Redirect stub (keeps the Stage checkpoint `context.memory_path` navigable) | `docs/memory/2026-10-30/2026-10-30-stage-229-s-dark-factory-autonomy-and-clean-tree.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
