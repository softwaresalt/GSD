---
title: "Compacted 238-S / 231-F Stage and Ship memory"
doc_type: memory
date: "2026-11-13"
shipment_id: "238-S"
feature_id: "231-F"
observed_revision: "014b78734338dca7e1ecb2186255467485e44c11"
---

# 238-S / 231-F Compacted Memory

## Completed Scope

Stage harvested the Batch 1 source stash requests (ten of the fifteen
operator-listed entries) into feature `231-F` and ten tasks (`231.001-T` through `231.010-T`): independent flat/nested YAML engine
layer decoding, target-workspace propagation in `verify-workspace` and
shipment close, observation-set separation, Windows supervisor liveness and
helper cleanup, the `references/` Go module and test-graph boundary,
`golangci-lint` v2 configuration, docs-only gitlink fingerprinting,
configurable KBDB conformance timeouts, startup-sidecar test hardening, and
historical 237-S / 230-F provenance disposition. Stage's detailed planning
and provenance history is preserved in the archived original, not rewritten
by Ship.

Feature PR #89 merged as `014b78734338dca7e1ecb2186255467485e44c11` with
`last_code_affecting_head` `35a63c8de4efff1e373446e7e39e2f7c119b8f59`.
Local review outcome was `READY_WITH_FOLLOWUPS` with `P0=0, P1=0`; the
Copilot shadow review was clean at round 2.

## Closure Outcome and Lessons

The CLI classified `CASCADE` with a `VERIFIED` 1.13.0 CLI engine. The
Pre-Mode report was authored before the lock hold, so the Step 0(d)
agreement check is a disclosed deviation and is not recorded as `agreed`
(follow-up `382E0D40`). The separately operator-authorized destructive
`gsd shipment cascade-close` ran detached with `--timeout 2010`, exited 0,
and recorded `post_close`, `mutation_state: completed`, postconditions
`pass`. The feature, ten tasks, and shipment are archived (shipment
`archived_status: shipped`). The shipment lock was held across
the detached run. The disposition set was empty; no deliberation was
archived. All 15 operator-listed source stash entries had already been
archived by Stage, so Ship archived none.

The canonical records are `docs/closure/evidence/238-S-231-F-close-evidence.json`
and `docs/closure/238-S-231-F-post-merge-closure.md`.

## Retained Follow-ups and Boundaries

Fourteen deferred entries remain active and unchanged for Stage triage:
`D65CAF5A`, `D20DC8E6`, `7BF118CB`, `57C7F521`, `D79171F2`, `C425C777`,
`E3F687A1`, `9DCE6DAE`, `3F04A4C4`, `A503F95D`, `C06ED1AE`, `F7443620`,
`1EE7E1F1`, and `238B4BF7`, plus closure follow-up `382E0D40` (Step 0(d)
lock-hold deviation). Seven of the fourteen are named Stage
data-currency or provenance blockers (`C425C777`, `E3F687A1`, `9DCE6DAE`,
`3F04A4C4`, `A503F95D`, `C06ED1AE`, `F7443620`).

## Archived Originals

- `docs/archive/memory/2026-11-11-stage-238-s-engine-build-supervisor-and-provenance-hardening.md`
- `docs/archive/memory/2026-11-13-ship-238-s-post-merge-closure.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
This summary is historical knowledge, never an automatic recovery cursor.
