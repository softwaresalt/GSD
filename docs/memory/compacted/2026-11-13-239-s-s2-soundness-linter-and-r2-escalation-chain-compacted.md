---
title: "Compacted 239-S / 232-F Stage and Ship memory"
doc_type: memory
date: "2026-11-13"
shipment_id: "239-S"
feature_id: "232-F"
observed_revision: "a5f9732bce30515e3a4817789b52b62f2a3f29b7"
---

# 239-S / 232-F Compacted Memory

## Completed Scope

Stage harvested Option 2 (stash `C327A8DE` and `C2EA31FA`) into feature `232-F`
and ten width-isolated tasks (`232.001-T` through `232.010-T`), and reconciled
eight 238-S data-currency and provenance blockers. Ship delivered the ART-02
plan and work-item soundness linter registered in `gsd gate pre-review`, the
ordered `escalation.chain` resolver with `gsd routing resolve --unavailable`,
the harness-config `1.4.0` schema and contract, the `verify-workspace`
escalation configuration check and the escalation directive-parity contract
test, and the P-013.6 escalation-protocol, Stage, Ship, and workflow-policies
documentation (template and installed mirrors). Stage's detailed planning and
provenance history is preserved in the archived original, not rewritten by
Ship.

Feature PR #92 merged as `a5f9732bce30515e3a4817789b52b62f2a3f29b7` with
`last_code_affecting_head` `f7db88fca3b9ddac5b798ebc4ec3428e56308159`. Local
review outcome was `READY_WITH_FOLLOWUPS` with `P0=0, P1=0`; Copilot shadow
review was clean at round 3.

## Closure Outcome and Lessons

The CLI classified `CASCADE` with a `VERIFIED` 1.13.0 CLI engine. A dedicated
lock-holder process kept the shipment lock across the Pre-Mode report, the
`--classify-only` run, the detached destructive `gsd shipment cascade-close`
(pre-authorized, `--timeout 2010`, exit 0, `mutation_state: completed`), the
disposition, and post-mode, so the Step 0(d) agreement is recorded as
`agreed`. The feature, ten tasks, and shipment are archived (shipment
`archived_status: shipped`). The disposition set held `031-DL` (unresolved
reference) and `040-DL` (already archived); nothing was archived by Ship.

Lesson: documentation written during the review-fix pass, after the last
persona review, escaped to hosted review three times (RC-1). Verify new prose
against the implementation before pushing.

The canonical records are
`docs/closure/evidence/239-S-232-F-close-evidence.json` and
`docs/closure/239-S-232-F-post-merge-closure.md`.

## Retained Follow-ups and Boundaries

Active and unchanged for Stage triage: the 238-S carry-over entries
(`D65CAF5A`, `7BF118CB`, `57C7F521`, `D79171F2`, `1EE7E1F1`, `238B4BF7`,
`382E0D40`) plus the five 239-S deferred entries (`26A48A8C`, `7ABFE764`,
`63061C4F`, `E968DB6B`, `0C91B025`).

## Archived Originals

- `docs/archive/memory/2026-11-13-stage-239-s-s2-soundness-linter-and-r2-escalation-chain.md`
- `docs/archive/memory/2026-11-13-ship-239-s-post-merge-closure.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
This summary is historical knowledge, never an automatic recovery cursor.
