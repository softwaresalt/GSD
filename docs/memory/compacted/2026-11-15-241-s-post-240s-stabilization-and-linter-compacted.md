---
title: "Compacted 241-S / 234-F Stage and Ship memory"
doc_type: memory
date: "2026-11-15"
shipment_id: "241-S"
feature_id: "234-F"
observed_revision: "c2f5f55bbe5fe8c94383a527df779a51beacc038"
---

# 241-S / 234-F Compacted Memory

## Completed Scope

Stage harvested 28 Wave 1 (Option 1) deferred scope expansions from `240-S`,
`238-S`, and `232-S` into feature `234-F` and twenty width-isolated tasks
(`234.001-T` through `234.020-T`) under shipment `241-S`. Ship delivered
external `GSDHome` / `gsd-assets*.zip` bundle parity for `PAR-01` and
`CheckEscalationChainDirectiveParityForWorkspace`, `schema_version: 1.4.0`
escalation-chain and unavailable-route template rendering slots in
`templates/harness-config.yaml.tmpl` and `deriveTemplateVariables`, manifest
checksum reconciliation, synchronized documentation and cross-references across
`docs/gates-reference.md`, `docs/design-docs/crash-resumption-prune-on-restore-protocol.md`,
`.github/agents/_orchestrator.agent.md`, `.github/skills/install-harness/SKILL.md`,
`.github/skills/tune-harness/SKILL.md`, `docs/tuning-guide.md`, and Go 1.23+
instructions, protected `pre_close.observation_set` baseline invariance in
`cascade-close`, recursive nested submodule gitlink fingerprinting in
`docs-only-check`, `TestMCPStdioConformanceRunnerWithMockServer` descendant-drain
hardening, standard linter remediations across `cmd/` and `internal/`, and
restoration of `linters.default: standard` in `.golangci.yml`. Stage's
planning and provenance details are preserved in the archived Stage memory.

Feature PR #98 merged at `2026-11-15T05:30:50Z` as
`c2f5f55bbe5fe8c94383a527df779a51beacc038` with `last_code_affecting_head`
`e8dc7e9d4d404229c7beb7b0e441bc9daac91e03` and reviewed feature HEAD
`ee9bc12a45de526721bb73c2bf9d52472899de8a`. Local review outcome was
`READY_WITH_FOLLOWUPS` (`P0=0, P1=0`, `AUDIT_FOLLOWUPS`); Copilot shadow review
completed four rounds and passed P-018 at `ee9bc12`, and all 6 GitHub CI
checks passed.

## Closure Outcome and Lessons

The CLI classified `CASCADE` with a `VERIFIED` 1.13.0 CLI engine (`5d47e8d`).
Ship checkpoint `checkpoint-20261115-053305.json` preserved the pre-close
awaiting-approval state and was restored under `ENGRAM_DEGRADED`, summarized
from `state_dump`, and resolved at `2026-11-15T05:36:00Z`. Inside an in-memory
lock hold on `.backlogit/queue/241-S.md` (acquired `2026-11-15T05:36:59Z`),
Ship authored the Pre-Mode report, refreshed `--classify-only --replace-pre-close`,
verified Step 0(d) `agreed`, executed detached pre-authorized
`gsd shipment cascade-close --timeout 2685` (`479.8 s`, exit `0` on poll #8,
`mutation_state: completed`, `postcondition_verdict: pass`), released the lock,
recorded `DISPOSITION_COMPLETE` (`0` deliberation entries, `0` archival calls),
and verified `PROCEED` in Post-Mode. The feature, twenty tasks, and shipment
are archived (`241-S` `archived_status: shipped`).

Lesson: when introducing new validation helpers (such as `IsStrictUTCTimestampZ`)
or updating CLI command handlers (`runGatePreReview`), verify semantic parity
with existing sibling validators (`closureDueUTC`) and CLI usage synopses
(`GateUsage`) before pushing to hosted review.

The canonical records are
`docs/closure/evidence/241-S-234-F-close-evidence.json` and
`docs/closure/241-S-234-F-post-merge-closure.md`.

## Retained Follow-ups and Boundaries

Active for Stage triage: the four `241-S` deferred entries (`716A4D73`,
`3097EAF1`, `B48A155F`, `60FD0764`), alongside remaining prior carry-over
entries in `.backlogit/stash.jsonl`.

## Archived Originals

- `docs/archive/memory/2026-11-14-stage-241-s-post-240s-stabilization-and-linter.md`
- `docs/archive/memory/241-s-post-merge-closure-awaiting-approval-memory.md`
- `docs/archive/memory/2026-11-15-ship-241-s-post-merge-closure.md`

P-020 `compact-context target: all` selects only these completed-release
memories. Planning surfaces and unrelated release memories are not mutated.
This summary is historical knowledge, never an automatic recovery cursor.
