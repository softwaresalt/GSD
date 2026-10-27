---
shipment_id: "183-S"
feature_id: "177-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "f38bb63852f6ee3774361e2a73c434fd46d652db"
close_path: "cascade"
close_evidence: "docs/closure/evidence/183-S-177-F-close-evidence.json"
---

# Post-Merge Closure: 183-S / 177-F

Precursor spike on network-denied Linux container conformance isolation (source `7F9CB5E9`). Product artifacts: `docs/spikes/2026-09-18-conformance-isolation-findings.md` and `docs/spikes/2026-09-18-conformance-isolation-i1-gate.md` (documentation only; the temporary probe workflow was created and removed within the branch and never reached the `main` tree).

## Summary

- Feature PR #27 merged to `main` as `f38bb63852f6ee3774361e2a73c434fd46d652db` (merge commit, `--merge`; two parents verified); CI green (markdownlint, pipeline-topology, ci gate; `test` skipped by change detection) on the final head `d086881` (CI run 40466616648).
- Verdict emitted by the spike: `COMPOSED_STATE: ISOLATION_CHARACTERIZED | determined=7 | floor_invoked=0 | absent=0 | cleanup=PROVEN | checked=2026-10-27`. Shipping the spike does not harvest `181-S`; Stage owns that in a new session.
- Topology gates: `pre_claim`, `post_claim` and lifecycle passed.
- `shipment-reconcile` `mode: pre` (`expected_status: done`) wrote `.backlogit/reconcile/183-S-pre-20261027T072552Z.md`. Its timestamp (07:25:52Z) is the start of the standalone `gsd shipment cascade-close --classify-only` run (exit 0, `CASCADE`, engine `VERIFIED`, `mutation_possible: no`), whose stdout is retained verbatim in `docs/closure/evidence/183-S-177-F-classify-only-output.json`.
- Step 0(d) agreement check: `agreed`. The standalone classify-only result agrees with the Pre-Mode report and ran before the mutating invocation.
- Close: the mutating `gsd shipment cascade-close --detach` (default `--timeout`; for N = 8 members the budget by the skill's formula, B = ceil(1.5 * (800 + 45 * 8)) = 1740 s, is within the 1800 s default; the evidence record itself stores no budget or timeout value, only `timed_out: false`) captured its `pre_close` baseline at 07:27:01Z (`started_at` 07:27:01.30Z) and returned exit 0 with `postcondition_verdict: pass`; the evidence records the archive state verified at 07:30:44Z (`post_close.bundle.verified_at_utc`). `183-S` is archived with `archived_status: shipped` and `177-F` with `archived_status: done`. Evidence: `docs/closure/evidence/183-S-177-F-close-evidence.json` (tool output, not hand-edited).
- Linked-Deliberation Disposition: `DISPOSITION_COMPLETE`, empty set (`linked_deliberation_ids: []`).
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/183-S-post-20261027T073100Z.md`, written at 07:31:00Z after the close returned); no archive deletions.

## Documentation audit

- Outcome: `AUDIT_FINDINGS_RESOLVED`; evidence record `docs/reviews/2026-10-27-183-s-documentation-audit-record.md`; deferred follow-up IDs: `A5D05CAC`, `16E0FDC9`, `E03C7881`, `5B65BA9C`.
- Post-audit documentation created by closure (this record, the close evidence and classify-only output, the two reconcile reports, the compacted memory and its archived original) is covered by the instruction's bounded Delta Re-Audit before the closure PR is opened. The checked candidate is recorded in the closure PR's readiness block, because a committed record cannot name the commit that contains it. This record names only the immutable feature merge commit above.

## Destructive action record

- Action: mutating `gsd shipment cascade-close` (`backlogit shipment ship 183-S`), `ActionRisk`: high (destructive; moves the shipment and the feature from queue to archive and re-stamps seven already-archived tasks, 9 backlog artifacts touched). Reversible by reverting the closure PR; no data outside `.backlogit/` changed.
- Approval reference: the operator's dark-factory invocation for this session (`DARK_MODE_ACTIVE`, scope `182-S`, `183-S`, `167-S`) explicitly pre-authorized the full post-merge closure sequence, naming `shipment-reconcile` pre-mode, `gsd shipment cascade-close`, linked-deliberation disposition, post-mode and the closure PR merge. It waives no gate; the classify-only run and the pre-mode report ran first, and the tool-reported engine-semantics verdict (`engine_verdict: VERIFIED`, see the gap section below) was produced by the command itself rather than independently observed.
- `ActionResult`: exit 0, `postcondition_verdict: pass`, no unexpected mutations reported by the tool (`member_mutations_detected` empty). This is not byte identity: the eight pre/post SHA-256 values differ because archival re-stamped status and provenance/commit metadata on the seven already-archived tasks (`done` to `archived`), alongside the expected queue-to-archive moves; shipment `archived_status: shipped`. The generated evidence JSON is retained unchanged.

## Engine verification evidence gap

The evidence record's `engine_verdict: VERIFIED` is assigned by `gsd shipment cascade-close` itself; the record carries the executable path and the engine simulation, but no binary SHA-256, no probe surface, no version and no engine commit, so the engine's identity cannot be verified from the committed evidence. That gap is the command's, not this shipment's, and is already captured as deferred entry `AE9B9055` (reused, not duplicated; Stage owns it). This closure certifies the tool-reported postcondition (`pass`) and the absence of unexpected mutations as reported by the tool, not byte-identical snapshots and not an independent engine probe. The destructive close is not re-run and the generated verdict is not hand-edited to reconstruct the missing proof. `closure_status: READY` is retained on the same footing as the prior cascade closures; the operator may dispose otherwise.

## Pre-close evidence provenance

The standalone `--classify-only` run (started 07:25:52Z, exit 0) wrote a `pre_close` section and its stdout is retained verbatim in the classify-only output file; that earlier write was overwritten and is not in the committed evidence. The mutating run re-captured `pre_close` at 07:27:01Z immediately before invoking the cascade, so the committed evidence record's `pre_close.captured_at` is 07:27:01Z, not 07:25:52Z. Both runs report the same verdict (`CASCADE`), qualifying feature set (`[177-F]`) and engine verdict (`VERIFIED`). The classify-only output file carries no timestamp; 07:25:52Z is the console start time recorded before the run.

## Review

- Local review before PR: Evidence Consistency Reviewer (RC1-RC7 independently verified, zero P0/P1), Security Reviewer and Correctness Reviewer (both without shell access; their log-dependent claims were re-checked by Ship against the four Actions run logs). In-scope P2/P3 findings were fixed before PR; readiness `READY`, zero unresolved P0/P1.
- Pattern retrieval: `PATTERN_RETRIEVAL_EMPTY`.
- Copilot (PR #27): five reviews with bodies (`5663381391` on `ebf43d9`, `5663428015` on `5e615ec`, `5663469621` on `2bf6587`, `5663493429` on `64f923b`, `5663519730` on `d086881`). Inline threads: round 1 (3), round 2 (2) and round 3 (1) concerned overstated isolation claims or probe execution context; each was fixed by scoped disclosure in the findings (`2bf6587`, `64f923b`, `d086881`) or captured as a deferred P-021 C1 entry (`A5D05CAC`, `16E0FDC9`, `E03C7881`, `5B65BA9C`), replied to and resolved via GraphQL. One round 3 reply failed transiently after the thread was resolved and was re-posted immediately. Two threadless review-body findings were not dispositioned before the merge and are dispositioned here: (1) `5663493429`, audit record named revision `b5a713a` that predated corrections: fixed in this PR by re-naming the audit's observed revision to the final feature head `d086881` with a bounded delta re-audit note; (2) `5663519730`, `protected_symlinks` versus `protected_hardlinks` scope: fixed in this PR in the findings artifact. Numeric `Copilot-Review-Body-Disposition` comments for all five review IDs were posted on PR #27 (the earlier round 1 marker used a node ID, not the numeric ID). `gsd gate copilot-review 27 ...` returned `PASS` on head `d086881` before the merge, but that PASS did not cover these two body findings; this is an observed gate result, not verified finding completeness. Three review-fix cycles were used on the feature PR (the limit of three was reached).
- CI: the first CI run failed markdownlint MD041 on the heading-free one-line gate file. An attempted `.markdownlintignore` exemption was reverted because it moved the PR into the code lane and exposed a pre-existing `verifyworkspace` queue-count test failure on clean checkouts (`expected at least 100 active items in .backlogit/queue`); the gate file instead gained a `# I1 Gate` heading (one `I1_GATE:` line preserved). The queue-count test fragility is outside this shipment's scope and is noted for Stage.
- Compound checkpoint (pr-lifecycle Step 6b): the hosted findings recurred as one class (overstated or unqualified isolation claim in documentation) across three rounds, meeting the promotion threshold; no compound entry was written in this closure (not verified against existing compound guidance); the lesson is recorded in the compacted memory for Stage to promote if desired.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `custom_fields.source_stash_id` on 177-F / 183-S / tasks | none (field not set); source `7F9CB5E9` is not present as an active stash entry and was not archived by Ship |
| `custom_fields.source_deliberation_id` on 177-F / 183-S | none (field not set); no validated linked deliberation in the disposition report |
| Advisory stash `5E45691A` | left active for Stage; its K6 note was reflected in the findings artifact |

## Decisions

- Operator Option A1 (branch-scoped `push` trigger alongside `workflow_dispatch`) was applied because `workflow_dispatch` returns HTTP 404 for a workflow absent from the default branch; disclosed in the findings. The plan's `workflow_dispatch`-only constraint was relaxed for the branch only, with operator approval.
- The I1 gate file carries a `# I1 Gate` heading in addition to the single `I1_GATE:` line (MD041); the plan's literal "exactly one line" wording deviates and is disclosed.
- Telemetry `begin` was not run for the probe tasks in this resumed session (no telemetry context carried).
- The verdict manifest `docs/reviews/2026-09-18-conformance-isolation-spike-plan-review.md` cited by archived task bodies is absent from the branch tree; noted for Stage, no action taken.

## Follow-ups

- `A5D05CAC` (I5 byte-immutability probe), `16E0FDC9` (I7 per-hop GET and second-run re-probe), `E03C7881` (I5/I6 inside the sandbox), `5B65BA9C` (acquisition inside the container boundary): deferred P-021 entries, Stage-owned, relevant at 181-S re-harvest.
- `AE9B9055` (existing, reused): the cascade-close evidence record does not retain engine probe identity; Stage-owned.
- `.backlogit/queue` contains untracked local files while CI sees only tracked files, so the `TestGitmodulesAndBacklogIntegrity` queue-count assertion is environment-dependent; Stage-owned note.

## Compaction (P-020)

`compact-context` `target: all` ran its bounded Tier-1 consolidation of the just-closed release unit's memory: the session memory was consolidated into `docs/memory/compacted/2026-10-27-183-s-conformance-spike-compacted.md` and the original placed under `docs/archive/memory/2026-10-27-183-s-ship-closure.md`. Files compacted: 1; plans consolidated: 0; closure records compacted: 0. No other candidate qualified. `compaction_status: done`.

## Releasability

READY. This shipment adds findings, a gate artifact and an audit record and changes no runtime service surface, template, schema, agent or source code, so `runtime-verification` was not applicable. Monitoring: the next full CI run on `main` after this merge. Rollback: revert merge commit `f38bb63`. Owner: Ship/operator. Validation window: the next full CI run on `main` after this merge. Follow-ups: `A5D05CAC`, `16E0FDC9`, `E03C7881`, `5B65BA9C`.
