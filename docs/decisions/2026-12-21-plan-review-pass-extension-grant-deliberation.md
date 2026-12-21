---
title: "Bounded audited plan-review pass extension grant"
description: "Operator-authorized decision to add a single-use, audited review-reopening grant so a failed plan lineage can receive exactly one more review attempt without a reset, rename or waiver."
topic: "Plan-review pass cap and a bounded reopening capability"
depth: "standard"
decision_status: "superseded"
superseded_by: "docs/decisions/2026-12-21-operational-evidence-slicing-deliberation.md"
promoted_to: "none"
pending_artifacts_note: "SUPERSEDED: the spec and plan listed below were never created and are no longer wanted; the review cap is untouched. See superseded_by."
decided_at_utc: "2026-12-21T07:30:00Z"
superseded_at_utc: "2026-12-21T20:10:00Z"
source_stash_id: "B8500390"
related_stash_id: "5C59FB86"
linked_artifacts:
  - "docs/product-specs/2026-12-21-plan-review-pass-extension-grant-spec.md"
  - "docs/plans/2026-12-21-plan-review-pass-extension-grant-plan.md"
  - "docs/plans/2026-12-21-workflow-operational-evidence-native-producers-plan.md"
  - "docs/reviews/workflow-operational-evidence-native-producers-plan-review.md"
tags:
  - "plan-review"
  - "review-cap"
  - "260-S"
---

# Bounded Audited Plan-Review Pass Extension Grant

## Why This Record Exists

> **SUPERSEDED (2026-12-21).** The operator chose a real decomposition of the
> operational-evidence plan into three slices instead of a review-reopening
> grant (route 2; approval "I agree with all three suggestions"). See
> `docs/decisions/2026-12-21-operational-evidence-slicing-deliberation.md`.
> The grant specification and plan were **never created** (the spec creation was
> denied by a permission gate and is no longer wanted), the review cap
> `MaxPlanReviewPasses = 2` is untouched, and stash `B8500390` is archived as
> superseded. The text below is preserved as history only; nothing in it is
> authorized or pending.

The plan lineage `workflow-operational-evidence-native-producers` was reviewed
twice (attempt 1 revision 1: FAIL, 10 P1; attempt 2 revision 2: FAIL, 0 P0 and
5 P1). `internal/review/reviewrecord.go:64` sets `MaxPlanReviewPasses = 2` and
`ValidatePlanReviewPassBudget` (`:66-75`) refuses any attempt 3. The recorder is
called from `prepareInPlaceRecording` (`:574` with a manifest, `:585` without),
and `gsd op review record-result` (`internal/review/reviewops.go`,
`ReviewRecordResultSpec`) has no grant input.

The five attempt-2 findings are all precise, correctable text defects in the
plan. The plan cannot be re-reviewed because the cap is exhausted, and it is
not harvestable because `EvaluateHarvestAdmission`
(`internal/review/reviewvalidate.go:186-232`) needs a PASS at the exact plan
revision.

## Operator Authorization (verbatim, 2026-12-20T23:27Z)

> Authorize staging the bounded review-reopening prerequisite for Ship, then
> correcting and re-reviewing the existing operational-evidence plan. No reset,
> renamed lineage, or gate waiver.

## Options Considered

| Option | Verdict |
|---|---|
| A. Rename or copy the plan to a new `plan_id` to obtain a fresh budget | Rejected by the operator: it is a reset of the cap with no contract change. |
| B. Raise `MaxPlanReviewPasses` globally | Rejected: it silently weakens the gate for every lineage and needs no authorization evidence. |
| C. Use the legacy non-in-place `artifact_path` recording mode, which does not call the cap | Rejected: that is an undocumented bypass, effectively a waiver. Recorded as an out-of-scope observation (see below). |
| D. Add a dedicated, audited, single-use grant, consumed by exactly attempt 3 of the same lineage | **Chosen.** |

## Decision (Option D)

1. The default cap stays `2`. Without a valid grant every existing refusal is
   byte-for-byte unchanged (`reviewrecord_test.go` cap tests keep passing).
2. A grant is created only by a dedicated registered operation
   `review grant-pass` (`gsd op review grant-pass`). It is `MCP: false`, so the
   fail-closed `.mcp.json` allowlist equality is unaffected (precedents:
   `internal/checkpoint/amend.go` and `internal/checkpoint/create.go`).
3. A grant records: a unique grant id, `plan_id`, `plan_path`, manifest path,
   the SHA-256 of the normalized manifest, `latest_attempt` (must equal the
   cap), the latest verdict (must be `FAIL`), `p0_open` (must be present and
   `0`), `p1_open`, the reviewed plan revision, the operator's verbatim
   authorization text and UTC timestamp, the recording time, and the previous
   audit line's SHA-256 (hash chain).
4. At most one grant per plan lineage, ever (cumulative `+1`). A consumed grant
   still blocks a second grant.
5. A grant is consumed by exactly attempt 3 of the same plan, through an
   in-place `record-result` that supplies the grant id. Attempt 3 must carry a
   plan revision strictly greater than the reviewed revision, and the manifest
   must still hash to the granted state. The grant id is stored on the roster
   entry; consumption is derived from the roster, so no second mutable store can
   drift.
6. `EvaluateHarvestAdmission` is unchanged. A FAIL at attempt 3 is terminal.
7. Docs and templates (plan-review skill text, Stage agent text) are omitted
   from this prerequisite and recorded as a P3 deferral; templates are not
   render outputs, so any later text change is a separate, honestly scoped task.

## Honest Limit

This is cooperative evidence, in the same spirit as the operational-evidence
Option A. The operation cannot authenticate who invoked it. The recorded
operator authorization text, the append-only hash-chained audit, and the
roster `grant_id` are the controls. Nothing in this change claims caller
authentication or protection against a hostile same-user process.

The audit lives under `.gsd/gates/`, which is git-ignored (`.gitignore:30`), so
the audit file is local evidence only. The committed evidence is the manifest
roster entry that carries `grant_id` plus the recorded authorization text in
the committed review artifact.

## Pre-Existing Observation (out of scope)

`recordReviewResult` (`internal/review/reviewrecord.go:139-`) routes only
in-place recordings through the cap check. A legacy non-in-place recording with
a distinct `artifact_path` goes through `prepareRecording` and does not call
`ValidatePlanReviewPassBudget`. This is a pre-existing gap. It is not used, not
changed and not relied on here. A grant is refused outside in-place mode. A
follow-up backlog item may close it.

## Operator Decision Remaining

None. The operator has already chosen Option D (this record's decision). The
next operator action is the later, separate authorization text supplied when
`review grant-pass` is run on the operational-evidence manifest, after Ship has
landed this prerequisite.

## Sequencing

* The prerequisite is a new lineage `plan-review-pass-extension-grant` with its
  own two-pass review budget.
* It joins the existing active shipment `260-S` (the operator prefers the same
  shipment; no second shipment or branch) with no dependency edge onto
  `252.001-T`, so Ship can execute it while `252.001-T` stays blocked.
* The operational-evidence plan is corrected to revision 3 now without a
  recorded review, and is **not harvestable** until Ship lands this
  prerequisite and the operator-authorized grant is used for attempt 3.
