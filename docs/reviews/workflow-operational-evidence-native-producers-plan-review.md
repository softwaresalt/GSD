---
attempts:
    - artifact: docs/reviews/workflow-operational-evidence-native-producers-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 10
      plan_revision: 1
      verdict: FAIL
    - artifact: docs/reviews/workflow-operational-evidence-native-producers-plan-review.md
      attempt: 2
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 5
      plan_revision: 2
      verdict: FAIL
latest_artifact: docs/reviews/workflow-operational-evidence-native-producers-plan-review.md
latest_attempt: 2
p0_open: 0
p1_open: 5
plan_id: workflow-operational-evidence-native-producers
plan_path: docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md
plan_revision: 2
verdict: FAIL
---

## Latest Review Summary

# Workflow Operational Evidence Native Producers: Plan Review

## Latest Review Summary

dispatch_mode: multi-agent
decision: FAIL
plan_graph_digest_sha256: ced1b0d6a4bb680b0e2ef1f8eb4165470cef3747bb346c4e0c9aa9ae6fab8be4

Attempt 2 of this plan lineage (`workflow-operational-evidence-native-producers`) reviewed plan revision 2 (18 units) with six independent reviewer personas. Result: P0 open 0, P1 open 5 (consolidated), verdict FAIL. This was the final pass permitted by the two-attempt lineage cap (`MaxPlanReviewPasses = 2`). The plan is NOT harvestable and no backlog items were created. The predecessor lineage `workflow-operational-budgets` (attempt 2 FAIL, 0 P0 / 3 P1) stays an immutable record, and attempt 1 of this lineage (revision 1, FAIL, 10 P1) is preserved below.

## Authority

dispatch_mode: multi-agent
decision: FAIL

Reviewed plan revision 2, the spec and the Option A decision record. Option A (cooperative native-producer evidence; no invoker authentication) was treated as settled and not re-litigated. The accepted residual limit was not reported as a defect.

## Deterministic Evidence

Pre-review reported no finding on the new documents (the only finding is the immutable predecessor review, out of scope). Native cadence plan-simulation at pre_approval passed for 18 units with digest ced1b0d6.... Render-self check passed with 0 changed paths. The revision 2 plan is LF.

## Persona Coverage

| Persona | Agent | Result |
| --- | --- | --- |
| Architecture Strategist | dispatched | FAIL: 1 P1, 6 P2 |
| Correctness Reviewer | dispatched | FAIL: 3 P1, 9 P2 |
| Security Lens Reviewer | dispatched | PASS: 0 P1, 5 P2, 1 P3 |
| Scope Boundary Auditor | dispatched | FAIL: 1 P1, 5 P2, 3 P3 |
| Go Reviewer | dispatched | PASS: 0 P1, 5 P2, 2 P3 |
| Agent-Native Parity Reviewer | dispatched | FAIL: 1 P1, 5 P2 |

## Attempt 1 P1 Disposition

All ten attempt 1 P1 findings (V-PARTA partition, self-attested V-STAGE-DOC, historical original-window delta and session set, unfalsifiable leaf-vs-controller, leaf-diff inputs and facade, U13 ordering, pre-PR chain target, docs-only mislabel, build-feature worker contract, Stage disposition contract) were confirmed RESOLVED by the reviewers, with the narrow residuals listed below.

## Consolidated Open P1 Findings (revision 2)

1. P1-A `harvest_ids` is referenced by the V-QUEUE/V-LOG membership predicate and matrix row 1 but is not a field of the Stage disposition record; the admitted-id set also omits producer-touched non-task items (the shipment queue file, parent features, Stage-created feature and tasks). The record is one-shot, so the omission cannot be repaired after the disposition commit. (Architecture NEW-1; Correctness N2.)
2. P1-B V-CHECKPOINT defines only Ship-record rules (`agent=ship`, Ship session set, Ship phase set); there is no Stage-record branch, yet the committed Stage checkpoints in the historical window (and the disposition record itself) are Stage records and are routed through the class validators by V-STAGE-COMMIT. (Correctness N1; Scope N5.)
3. P1-C The `paths_sha256` preimage is stated both as LF-joined and as each path followed by one LF; the one-shot disposition record cannot be recovered after a Stage/Ship hash disagreement. Needs one exact preimage and a golden vector. (Correctness N3.)
4. P1-D The permanent Ship template text in U17 would carry the bootstrap discipline ("no Backlogit invocation between snapshot and task-finish"), contradicting matrix row 4 that admits the controller checkpoint and Backlogit-produced logs in the window. Needs a steady-state rule. (Parity N-P1-1.)
5. P1-E U12 contains a conditional edit of a file outside its File Budget (extracting the route body into U8's file); the unit also risks exceeding the two-hour bound. Needs a dedicated route file in U12's budget or removal of the clause. (Scope N1-P1; also Architecture P2-2 and Correctness N10.)

## Material P2 and P3 Items For A Future Lineage

Accounting-digest preimage undefined and not recomputable at pre-PR (commit-level inputs only); tool-state table incomplete versus the live backlog layout (`runtime/**`, `queue/.*.lock`, `archive/**`, directory entries) and must be a static literal with a live-layout fixture; live `stash.jsonl` handling and Stage-owned dirty queue/log files must be committed in the final Stage commit; Ship checkpoint phase set applied retroactively; invoker session must equal the current lease session while the Ship session set applies only to record provenance; `lease_fingerprint` consumer rule; U10 cannot enforce the identity pin inside `gates` (move the pinned constants to `gates` or scope the claim); v1 snapshot adapter must run before the `opts.baseline` load in `task_finish.go`; U13 flag validation (`workflowTaskPattern`, `ValidateClosureID`) and `--allowed-paths` precedence; `excludedLeafRuntimePath` repo-wide basename exemption understatement; vacuous lowercase `-run` filters; unsatisfiable `render-self` changed-set assertion for U16-U18 (templates are not render outputs; `.bin/gsd-assets.zip` appears unless `--no-bundle`); disposition record status (`resolved` at creation); dispatch-mode reconciliation in U17/U18; V-REPAIR shared-file tie-break; AC4 row list should be 4-8; U17 verify command needs `--allowed-paths`; U14 sizing ceiling.

## Findings

P0 open: 0. P1 open: 5. FAIL at revision 2. The lineage review cap is exhausted: do not harvest, do not create backlog items, and do not rename or copy this plan to reset the cap. Any further work requires an explicit operator decision.

## Attempt 1 Record (preserved)

Attempt 1 reviewed plan revision 1 (16 units, digest bc4d25bd8482c789a83fa5c9ae053e5bba6bba82481b9c222f6b7faf121f999b): P0 0, P1 10, FAIL. The ten P1 findings were V-PARTA partition overlap, self-attested V-STAGE-DOC, historical route gaps and session set, unfalsifiable leaf-versus-controller, leaf-diff inputs and facade, U13 ordering, pre-PR chain target, docs-only mislabel for the template units, missing build-feature worker contract, and the undefined Stage disposition checkpoint. Revision 2 resolved all ten.

## Latest Review Summary

dispatch_mode: multi-agent
decision: FAIL
plan_graph_digest_sha256: bc4d25bd8482c789a83fa5c9ae053e5bba6bba82481b9c222f6b7faf121f999b

Attempt 1 of this plan lineage (`workflow-operational-evidence-native-producers`) reviewed plan revision 1 with six independent reviewer personas. Result: P0 open 0, P1 open 10 (consolidated), so the verdict is FAIL. The predecessor lineage `workflow-operational-budgets` (attempt 2 FAIL, 0 P0 / 3 P1) is a separate, immutable record and does not count against this lineage. One targeted second pass (attempt 2) remains; it is the last pass for this lineage and a surviving P1 stops the Stage cycle without harvest.

## Workflow Operational Evidence Native Producers: Plan Review

## Authority

dispatch_mode: multi-agent
decision: FAIL

Reviewed plan revision 1, the spec and the Option A decision record. Option A (cooperative native-producer evidence; no invoker authentication) was treated as settled and not re-litigated. The old three P1s are closed or superseded: the unauthenticated-invoker defect by Option A, the matrix defect by a ten-row matrix (still incomplete, see P1-6 to P1-10), and the pre-PR consumer defect by keeping the pre-PR receipt at 1.0.0 with `close.go` unchanged.

## Deterministic Evidence

Pre-review reported no finding on the new documents. Native cadence plan-simulation at pre_approval passed for 16 units with digest bc4d25bd... . Render-self check passed with 0 changed paths. Newline preflight reported CRLF in the three new Stage documents, which is a formatting condition to resolve before PASS.

## Persona Coverage

| Persona | Agent | Result |
| --- | --- | --- |
| Architecture Strategist | dispatched | FAIL: 3 P1 |
| Correctness Reviewer | dispatched | FAIL: 6 P1 |
| Security Lens Reviewer | dispatched | FAIL: 2 P1 |
| Scope Boundary Auditor | dispatched | FAIL: 2 P1 |
| Go Reviewer | dispatched | FAIL: 2 P1 |
| Agent-Native Parity Reviewer | dispatched | FAIL: 5 P1 |

## Consolidated P1 Findings (required revision 2 dispositions)

1. P1-1 Validator partition: V-PARTA claims the whole backlog prefix and config files, so every checkpoint, log and queue path has two claimants (refused under exactly-one) or V-PARTA becomes a blanket exemption; backlog tool state (`hooks_queue.jsonl`, `.locks`, db, telemetry, shipment and feature queue files) has no claimant. Needs a disjoint path-class partition and a tool-state class.
2. P1-2 V-STAGE-DOC is self-attested: a checkpoint-declared SHA and path set does not constrain what the paths are, so declared source or config commits would be admitted. Needs a closed deny and allow path class enforced on the actual commit path set, `agent==stage`, and budget-blob invariants for 252.001-T.
3. P1-3 Historical route never discharges the original window delta: the uncommitted checkpoint and log that blocked 252.001-T are never classified, and V-CHECKPOINT session equality refuses legitimate resumed-session records (`lease.go` Resume changes `lease.SessionID`). Needs a full snapshot-to-current classification step, an exact digest list from the Stage disposition, and the accepted Ship session set as current plus history.
4. P1-4 Leaf-versus-controller crossing is unfalsifiable by byte validators; AC2 and Row 3 wording must be restated as detection of invalid, wrong-identity, wrong-shipment, malformed, unclaimed and unknown writes only, with the inherited-environment case in the residual limit.
5. P1-5 `gsd gate leaf-diff` has no shipment, task or session input and capture has no authority unit; U11 forbids new flags. Needs a declared bounded surface plus a single exported classifier facade and an owner for matrix Row 2.
6. P1-6 U13 (Skill-C accepts 2.0.0) is ordered after U10 and U12 although `EvaluateSkillCEvidence` in task-finish candidate and lineage persisted modes rejects v2; the candidate mode also requires `receipt.HeadSHA == opts.HeadSHA`.
7. P1-7 Pre-PR and reuse chain recomputation has no target head; recomputing to the candidate head makes every later Ship operational commit unmappable. Needs recomputation to `verified_candidate_head_sha` with an ancestry proof and an explicit post-verified commit rule.
8. P1-8 U14 to U16 are mislabelled as docs-route candidates although `docsonlycheck` deny-lists `.github`, `.gsd`, `templates`, `.agent.md` and `skill.md`; they use the code route with a snapshot.
9. P1-9 The edit-only leaf dispatch contract is not expressible for the dispatched `build-feature` worker (it commits with stage-all, runs task-finish, completes the backlog task); no worker-facing and controller-facing contract exists for ordinary tasks.
10. P1-10 The Stage disposition checkpoint contract (field names, location under `context`, digest algorithm, unique-record selector, self-introduction rule, Stage session source) is undefined where U7 consumes it.

## Material P2 and P3 Items Carried Into Revision 2

P2: V-FOREIGN must use before/after `Changes` for mode and existence; U9 authority resolved lazily only for non-budget paths; one receipt-v2-required predicate across every consumer including `reusableTaskFinishReceipt`; TOCTOU re-validation after the runner and bytes bound to the delta digest; pin the historical constants and snapshot digest; transition rules per validator (checkpoint absent-to-present, log prefix-preserving, queue per item, new-item rule); `gsd workflow close-bundle` does not exist (use `gsd shipment close-bundle`); name backlogit mutations that append logs; render-self pre/post change-set assertion; single enforcement reader; checkpoint minimum payload and phase vocabulary; hermetic synthesized fixtures for U1, U7, U10; split U5, U10 and U12 where they plausibly exceed two hours; wave renumbering; import-graph claim correction (`gates` must not import `checkpoint` or `session`); `Changes` omitempty and capture-path filter.

## Findings

P0 open: 0. P1 open: 10. FAIL at revision 1. Do not harvest. Revision 2 is the single targeted second pass; a remaining P1 after attempt 2 halts this lineage.
