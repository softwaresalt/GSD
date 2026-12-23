---
attempts:
    - artifact: docs/reviews/operational-evidence-slice-1-unblock-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 3
      plan_revision: 1
      verdict: FAIL
    - artifact: docs/reviews/operational-evidence-slice-1-unblock-plan-review.md
      attempt: 2
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 4
      plan_revision: 2
      verdict: FAIL
latest_artifact: docs/reviews/operational-evidence-slice-1-unblock-plan-review.md
latest_attempt: 2
p0_open: 0
p1_open: 4
plan_id: operational-evidence-slice-1-unblock
plan_path: docs/plans/2026-12-21-operational-evidence-slice-1-unblock-plan.md
plan_revision: 2
verdict: FAIL
---

## Latest Review Summary

# Slice 1 Plan Review - Attempt 2 (revision 2): FAIL

dispatch_mode: multi-agent
decision: FAIL
plan_graph_digest_sha256: f5ab354faf383f140bf0f074f99f1585b3fb4082b2cd163bac2bb88e422de7f0
reviewed_plan: docs/plans/2026-12-21-operational-evidence-slice-1-unblock-plan.md
plan_revision: 2
p0_open: 0
p1_open: 4

## Deterministic Gates (revision 2)

* `gsd gate cadence-check --mode plan-simulation --phase pre_approval`: PASS (18 tasks).
* `gsd gate pre-review --base main`: the same two MD041 findings on the immutable predecessor manifests; none on any Slice 1 artifact.

## Personas (targeted second pass: the four attempt-1 FAIL personas plus a Correctness regression check)

| Persona | Verdict | P0 | P1 | Notes |
|---|---|---|---|---|
| Architecture Strategist | FAIL | 0 | 1 | attempt-1 P1-1 and P1-3 resolved; P1-2 only partly (pin not threaded to U13/U17/U18) |
| Security Lens Reviewer | PASS | 0 | 0 | attempt-1 P1 resolved; eight P2 |
| Scope Boundary Auditor | PASS | 0 | 0 | attempt-1 P1 resolved; six P2 |
| Go Reviewer | FAIL | 0 | 3 | adapter directory deltas; clean-at-HEAD raw SHA; pin seam |
| Correctness Reviewer | FAIL | 0 | 2 | runbook order versus `final_commit_paths`; clean-at-HEAD raw SHA |

All three attempt-1 P1s were confirmed resolved at the contract level by at least one reviewer. The failures are new P1s found in the revised text.

## Consolidated P1 Findings (4 distinct)

1. **P1-A the pin is not threaded to the consumer and recompute path** (U13 `taskReceiptRequiresV2`, the shared chain-acceptance helper, U14 `validateTaskReceipt`, U17, U18; Architecture F1, Go F3).
   The U14 ancestor check and the U17/U18 chain recomputation need the real pinned commits, so those tests cannot be hermetic.
   Fix: `...WithPin(pin, ...)` variants in U13/U14, an unexported `pin` field on the lineage request defaulting to the real pin, thin production wrappers listed in the binding rule, and synthetic-pin tests in U17/U18.
2. **P1-B clean-at-HEAD uses raw worktree SHA-256 versus blob SHA-256** (`chain-committed` row, U3 `ChainCleanState`, U12; Go F2, Correctness P1-2).
   On this Windows checkout `core.autocrlf` makes clean files hash differently (the real v1 snapshot shows many clean files with unequal index and worktree digests), so legitimate mapped docs and queue paths would be refused.
   Fix: define clean as `git hash-object --path=<p>` oid equal to the HEAD blob oid (or `git diff --quiet HEAD -- <p>`) plus a clean `git status`, add `headBlobOID` to the state (the type also needs exported fields), and add a CRLF fixture that must be accepted.
3. **P1-C the v1-to-v3 relabel emits backlog directory entries that nothing classifies** (U2 adapter, Route step 5; Go F1).
   The v1 snapshot has no directory keys; v3 observation adds `.backlogit` and its subdirectories as new entries, which fall into `other` and refuse.
   Fix: an explicit v1-to-v3 observation-difference filter (or a closed directory class) with a real-shaped fixture, and a Ship-runtime dry classification before the route.
4. **P1-D the runbook order contradicts the `final_commit_paths` equality** (Disposition Contract runbook steps 3-5, V-STAGE-COMMIT Branch 2, U9, U11; Correctness P1-1).
   Resolving the older Stage records after `final_commit_paths` is computed adds them to the commit's path set, and changes the digests listed in `stage_checkpoints`.
   Fix: resolve the older Stage records first, then compute `final_commit_paths` and the digests, then create and resolve the disposition record; state that `final_commit_paths` includes the resolved older records.

## Material P2/P3 Findings For A Successor (not exhaustive)

Precedence wording (first match wins versus the two refusing overlaps); `ChainCleanState` lacks the blob oid; V-QUEUE membership at commit level must come from the queue blob, not the live manifest; non-admitted member queue files must be byte-equal to the baseline;
V-REPAIR must refuse budgets or paths in the Stage hard-deny set, `close.go`, the 252.001-T budget and Part B; require mode `100644` and restrict `reconcile/**` extensions in Stage commits;
V-CHECKPOINT at commit level must accept only the Stage branch; folded-case matching for foreign, deliverable and hard-deny comparisons; untracked-path observation gaps (basename `.lock`/`.db*` exemption);
failed disposition record handling; stash IDs outside the ID grammar; control characters in paths; receipt write atomicity; the `HISTORICAL_ROUTE` refusal token; U16 sized S but extracts an inline tail (size M);
`CheckPinnedSnapshotAtRuntime` has no caller outside route step 1; harvested task bodies must use `## File Budget` with only path bullets; U14 -> U13 edge is unnecessary.

## Disposition

The lineage budget is spent (`MaxPlanReviewPasses = 2`): two passes recorded, final verdict FAIL with 0 P0 / 4 P1. Stage does **not** harvest, add to shipment 260-S, or revise this plan. Plan revision 2 and this manifest stay immutable as audit history. Any continuation requires an explicit operator decision (for example a further genuinely distinct decomposition with its own scope and lineage); it is not a cap reset.

## Slice 1 Plan Review - Attempt 1 (revision 1): FAIL

dispatch_mode: multi-agent
decision: FAIL
plan_graph_digest_sha256: 40db21aea1ed3ab915cd1c0f707e21ec1728f77e20bbae5cde22ef71f9282dc5
reviewed_plan: docs/plans/2026-12-21-operational-evidence-slice-1-unblock-plan.md
plan_revision: 1
p0_open: 0
p1_open: 3

## Deterministic Gates

* `gsd gate cadence-check --mode plan-simulation --phase pre_approval`: PASS (18 tasks).
* `gsd gate pre-review --base main`: two MD041 findings, both on the immutable predecessor manifests
  `docs/reviews/workflow-operational-budgets-plan-review.md` and
  `docs/reviews/workflow-operational-evidence-native-producers-plan-review.md` (out of scope; no finding on any Slice 1 artifact).
* `gsd render-self --check --no-bundle`: PASS, zero changes.
* Rubber-duck self-check: found the tool-state/stash overlap on `archive/stash.jsonl` and fixed it before review.

## Personas (six, parallel, read-only)

| Persona | Verdict | P0 | P1 | Notes |
|---|---|---|---|---|
| Architecture Strategist | FAIL | 0 | 1 | commit-accounted paths have no class |
| Correctness Reviewer | PASS | 0 | 0 | nine P2 |
| Security Lens Reviewer | FAIL | 0 | 1 | self-introducing commit not bound by V-STAGE-COMMIT |
| Scope Boundary Auditor | FAIL | 0 | 1 | pinned SHAs make hermetic tests unbuildable |
| Go Reviewer | FAIL | 0 | 2 | pin as value type; commit-accounted class (same as Architecture) |
| Agent-Native Parity Reviewer | PASS | 0 | 0 | five P2 |

## Consolidated P1 Findings (3 distinct)

1. **P1-1 commit-accounted paths have no class, validator or input** (Path-Class table, Historical Route step 5, U3, U10, U12; S1-AC1).
   Every path changed by a mapped Stage or repair commit appears in the snapshot-to-current delta and would fall into `other`.
   Fix: add a `chain-committed` class and validator, an injected mapped-commit path map, an explicit clean-at-HEAD signal, precedence rules and failure-first fixtures.
2. **P1-2 pinned constants cannot be reproduced by hermetic tests** (U2, U8, U11, U12, U15, U16).
   Fix: make the pin a value type threaded as a parameter; bind the real constants only at the `RunTaskFinish` call site and the receipt-identity predicate; test the literal constants once.
3. **P1-3 the self-introducing Stage commit is bound only by a self-declared path list** (Disposition Contract, Route step 4, U9, U11, U12).
   Fix: classify it by V-STAGE-COMMIT on its actual `diff-tree` path set; `final_commit_paths` is a cross-check only; add failure-first tests.

## Material P2 Findings To Resolve In Revision 2

Disposition/selector input direction (U5 versus U9); blob-in entry points for queue and checkpoint validators (U6, U5); U11 missing dependencies;
U2 depends on U1 and the compare mechanism; `Changes` JSON leak into the CLI output; resolution mechanics and quiesced final commit sequencing;
V-REPAIR repair set, immutable budget blobs and the dead tie-break; Skill-C v1 refusal and `task_head_sha` pin for the identity;
accounting digest reproducibility and stored mapping; unmapped Ship bookkeeping commits; archive/queue transitions and tool-state narrowing;
case-folding and stem grammar; commit-level mode and type checks; pre-receipt re-verification; canonical task-finish invocation and flag semantics;
shared task-finish tail instead of duplicated code; Stage runbook order; dependency edges among repair tasks; stash IDs and `resume_hint`;
speculative `mode` parameter; size minutes; live Ship acceptance step.

## Disposition

Verdict FAIL with 0 P0 and 3 P1. One targeted second pass (revision 2) is the remaining budget for this lineage. If a P1 survives it, Stage stops without harvest.
