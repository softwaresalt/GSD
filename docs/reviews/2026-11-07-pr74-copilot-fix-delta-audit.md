---
title: "PR 74 Copilot fix delta audit"
description: "Bounded evidence audit of the first hosted-review fix batch for shipment 235-S planning publication."
doc_type: review
source: docs/reviews/2026-11-07-pr74-copilot-fix-delta-audit.md
date: 2026-11-07
shipment_id: "235-S"
plan_revision: 24
review_attempt: 19
audit_outcome: AUDIT_FINDINGS_RESOLVED
observed_parent_commit: "27b97c151867f610682f0f3d4af435479112e3aa"
observed_candidate_tree: "4fa93f45142c6d0f641de4d8b02fe21f7e4f8940"
---

# PR 74 Copilot Fix Delta Audit

## Observed Scope and Coverage

The named 16-file candidate resolves review `5811554031` without implementing
shipment 235-S or executing the preservation procedure. This record is added
after observing that candidate and never identifies its own containing commit.

Stage's three-provider review selected plan revision 24 and attempt 19.
Independent rubber-duck and evidence-consistency reviews checked the recovery
delta. Their remaining propagation finding was corrected in all seven backlog
summaries and verified by readback.

## Findings Resolved

| Comment | Resolution |
|---|---|
| `4501287638` | Every partially completed preparation step has a journaled reverse-order unwind, including restoration of the original baseline. |
| `4501287655` | Interrupted index and working changes are preserved before branch transition. An active claim remains suspended with its baseline and cursor intact; no unsupported reset operation is invoked. |
| `4501287665` | Pre-merge abort and post-merge interrupted closure are separate modes. Merged code and active closure state are never rolled back to the pre-implementation revision. |
| `4501287682` | Pre-merge restoration checks original snapshots, not fields that only exist after implementation. Post-closure restoration checks the merged contract. |

All four comments belong to PR 74 and have review threads. Replies and thread
resolution occur only after the fixing commit is pushed.

## Evidence and Readiness Boundaries

Attempt 18 remains immutable. Its malformed historical `plan_path` field is
explicitly disclosed as an erratum; attempt 19 contains the correct path and is
the selected authority. The seven backlog summaries now consistently identify
revision 24, attempt 19 and that historical erratum.

The initial audit's revision 22 / attempt 17 selection applies only to its
observed candidate `9fe4e39a7c3288db939fef744ff113cd413f06dc`, not the current
manifest or current-HEAD readiness. That initial audit is unchanged.

YAML, Markdown and Git whitespace checks apply to the fix publication.
The original protection snapshot and unrelated staged work remain unchanged.
The PR body owns readiness for the pushed HEAD; a fresh Copilot review and
applicable CI checks are still required before merge.
