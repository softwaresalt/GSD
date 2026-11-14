---
title: "Compacted 240-S / 233-F Stage and Ship memory"
doc_type: memory
date: "2026-11-14"
shipment_id: "240-S"
feature_id: "233-F"
observed_revision: "3abfa85a7a221c4cc5e351152dd144ed8b1adbca"
---

# 240-S / 233-F Compacted Memory

## Completed Scope

Stage harvested Option 1 (`39AA674D`, `3F80F8A3`, `26A48A8C`, `70C6BECC`,
`7ABFE764`, `63061C4F`, `E968DB6B`, `0C91B025`) into feature `233-F` and ten
width-isolated tasks (`233.001-T` through `233.010-T`) under shipment `240-S`.
Ship delivered the `PAR-01` cross-surface golden parity detector and `DOC-01`
evidence & documentation validator registered in `gsd gate pre-review`,
`MergeRuntimeUnavailable` escalation plumbing cleanup, bounded Windows
transient rename retry in `AtomicWriteFile`, `ART-02` `backlogroot.Resolve` /
`ResolveContainedPath` / hermetic queue test hardening,
`CheckEscalationChainDirectiveParity` wiring in `VerifyWorkspaceMap`, harness
`1.4.0` migration and install/tune guidance, and graceful `agent-engram`
restore degradation across `backlogit.instructions.md`, `_stage.agent.md`, and
`_ship.agent.md` (with Ship `Fallback path` restoration). Stage's planning and
provenance details are preserved in the archived Stage memory.

Feature PR #95 merged as `3abfa85a7a221c4cc5e351152dd144ed8b1adbca` with
`last_code_affecting_head` `af902fa5dff6763011e51b855c08264a2b298c49`. Local
review outcome was `READY_WITH_FOLLOWUPS` (`P0=0, P1=0`, `AUDIT_FOLLOWUPS`);
Copilot shadow review was clean at round 4.

## Closure Outcome and Lessons

The CLI classified `CASCADE` with a `VERIFIED` 1.13.0 CLI engine. Ship
checkpoint `checkpoint-20261114-073331.json` preserved the pre-close
awaiting-approval state and was restored, summarized, and resolved after
operator confirmation. Inside an in-memory lock hold on
`.backlogit/queue/240-S.md`, Ship authored the Pre-Mode report, verified Step
0(d) `agreed`, executed detached pre-authorized `gsd shipment cascade-close`
(`--timeout 2010`, `265.4 s`, exit `0` on poll 9, `mutation_state: completed`,
`postcondition_verdict: pass`), released the lock, recorded
`DISPOSITION_COMPLETE` (`0` deliberation entries, `0` archival calls), and
verified `PROCEED` in Post-Mode. The feature, ten tasks, and shipment are
archived (`240-S` `archived_status: shipped`).

Lesson: when restoring prose sections in an agent prompt (`_ship.agent.md`
Fallback path) and when writing evidence-matching detectors (`DOC-01`), check
every consumer precondition (`shipment_id` created before `pre_claim` /
`ensure-branch`; missing/blank/symlink-broken `close_evidence` identity fields)
before opening hosted review.

The canonical records are
`docs/closure/evidence/240-S-233-F-close-evidence.json` and
`docs/closure/240-S-233-F-post-merge-closure.md`.

## Retained Follow-ups and Boundaries

Active and unchanged for Stage triage: the seven 238-S carry-over entries
(`D65CAF5A`, `7BF118CB`, `57C7F521`, `D79171F2`, `1EE7E1F1`, `238B4BF7`,
`382E0D40`) plus the nine 240-S deferred entries (`8D23AC6E`, `04FE1006`,
`89D1C522`, `1F226B5F`, `46D31390`, `52675F9F`, `D5542BBC`, `D83C5802`,
`029F34A8`).

## Archived Originals

- `docs/archive/memory/2026-11-14-stage-240-s-s3-s4-detectors-and-239s-stabilization.md`
- `docs/archive/memory/2026-11-14-ship-240-s-post-merge-closure.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
This summary is historical knowledge, never an automatic recovery cursor.