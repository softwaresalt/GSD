---
attempts:
    - artifact: docs/reviews/close-receipt-membership-lifecycle-plan-review.md
      attempt: 1
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 2
      plan_revision: 1
      verdict: FAIL
    - artifact: docs/reviews/close-receipt-membership-lifecycle-plan-review.md
      attempt: 2
      dispatch_mode: multi-agent
      p0_open: 0
      p1_open: 0
      plan_revision: 2
      verdict: PASS
latest_artifact: docs/reviews/close-receipt-membership-lifecycle-plan-review.md
latest_attempt: 2
p0_open: 0
p1_open: 0
plan_id: close-receipt-membership-lifecycle
plan_path: docs/plans/2026-12-23-close-receipt-membership-lifecycle-plan.md
plan_revision: 2
verdict: PASS
---

# Plan review: close-receipt-membership-lifecycle (attempt 2, plan revision 2, targeted delta)

## Latest Review Summary

dispatch_mode: multi-agent
decision: PASS

## Scope

Targeted delta pass over plan revision 2 for the two attempt-1 P1 findings, with the
three personas that raised them. Operator decisions were treated as settled.

## Persona verdicts

- Correctness: PASS (0 P0, 0 P1, 1 P2). P1-1 (File Budget equality undefined for items
  without a section) CLOSED: normalized path-list comparison, absent on both sides equal,
  one-sided presence refused, parse failure refused. The U1 eligibility rule accepts the
  real history (253.00x-T and 253-F are queued queue records at anchor d40bd43; 252.001-T
  is in both manifests). P2: say what happens to non-task HEAD-only members.
- Go: PASS (0 P0, 0 P1, 2 P2). P1 CLOSED; the attempt-1 P2s are folded; the eligibility
  rule is implementable with existing functions. P2: section presence needs its own
  heading check because parseWorkflowFileBudget cannot tell absent from empty.
- Security Lens: PASS (0 P0, 0 P1, 1 P2). P1-2 (manifest laundering) CLOSED: HEAD-only
  members must be regular-file queue records with non-terminal status at the anchor.
  P2: an open task of another shipment hand-added to the manifest is not excluded.

## Findings and disposition

No P0 or P1 remains. The four P2 items are folded into plan U1 and U2 as one-line
clarifications (non-task members filtered, section-presence heading check, present-but-empty
as one-sided, advisory other-shipment exclusion). Plan revision stays 2 because no
contract changed.

## Open counts

p0_open: 0
p1_open: 0

## Plan review: close-receipt-membership-lifecycle (attempt 1, plan revision 1)

dispatch_mode: multi-agent
decision: FAIL

## Scope

Full six-persona pass over plan revision 1: two serial Go tasks that make the in-branch
close receipt precheck accept membership and lifecycle records committed after the last
code commit (task 1: membership at the precheck HEAD, limited to tasks present at the
anchor with budgets read at the anchor; task 2: lifecycle carry-forward for backlog queue
and archive records plus Stage checkpoint JSON). Operator decisions were treated as
settled; deliberation D2 and D3 are flagged adjustable defaults.

## Persona verdicts

- Architecture: PASS (0 P0, 0 P1, 6 P2).
- Correctness: FAIL (0 P0, 1 P1, 6 P2).
- Security Lens: FAIL (0 P0, 1 P1, 4 P2).
- Scope Boundary: PASS (0 P0, 0 P1, 4 P2).
- Go: FAIL (0 P0, 1 P1, 6 P2).
- Agent-Native Parity: PASS (0 P0, 0 P1, 4 P2).

## Open P1 findings (2 distinct, 0 P0)

1. **File Budget equality is undefined for items with no File Budget (Correctness, Go).**
   The only reader, `parseWorkflowFileBudget`, errors when the section is absent, and the
   real post-anchor lifecycle diffs touch features and the shipment record, which have no
   File Budget. Required: compare the normalized path lists from each side, treat absent on
   both sides as equal, refuse present on one side only, and include a feature and a
   shipment record in the real-shaped fixture.
2. **Post-hoc manifest laundering (Security).** Moving the membership reference to HEAD lets
   a later manifest edit attach any task file that already existed at the anchor (for
   example an archived or unrelated queued task with a wide budget) and excuse an
   out-of-budget anchor delta; the original gate required the listing at the anchor.
   Required: a member added after the anchor must be a queue record (not archive) at the
   anchor with a non-terminal status; add a negative test; correct the rationale wording.

## P2 advisories (cheap ones fold into revision 2)

Helper contract: call once on the residual `.backlogit` paths after the prose and stash
exceptions, return only an error, pass the resolved backlog-relative root; direct-child
`.md` with pattern-matched ID, frontmatter id equal to the filename ID, mode 100644 on both
revisions; compare `allowed_files` with a deep-equal that refuses one-sided presence;
checkpoint JSON: direct child, regular file, valid object, size cap; fail closed on read
errors and quote untrusted values; characterization versus failing-first labels; note the
dry-run skip and run classify-only with the rebuilt binary; commit membership before U1's
base; reanchor uses the HEAD reference too; U2 overrun stop rule.

## Gate rationale

No P0, two distinct P1. Per the review budget, revise to revision 2 and run the single
targeted second pass on the P1 fixes; a P0 or P1 after attempt 2 stops the cycle with no
harvest.
