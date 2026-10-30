---
title: "Ship Session Memory: 228-S / 221-F — First-Class grill-me Intent-Engineering Skill"
description: "Ship session memory for the dark-mode execution of 228-S / 221-F through merge and post-merge closure"
doc_type: memory
date: 2026-10-30
agent: ship
shipment_id: "228-S"
feature_id: "221-F"
---

# Ship Session Memory: `228-S` / `221-F`

## Execution

* Dark mode (`DARK_MODE_ACTIVE`, P-017); route `ship` -> `claude-sonnet-5.5` / `anthropic` / `medium` / `long_context`.
* Startup: backlog tools OK (MCP); index sync `{"indexed":590}`; checkpoint scan 20 valid / 0 blocking and no active `ship`-owned checkpoint; untruncated hold scan found only the historical `HOLD:` naming `208-S` (no hold on 228-S/221-F); `pre_claim` pass (run twice); branch `feat/incorporate-first-class-grill-me-intent-engineer` via `gsd op git ensure-branch`; claim + `post_claim` pass. Claiming moved every manifest member to `active` (backlogit 1.12 claim semantics; `features.scheduler_baseline_claim` is false so no `WORK_STARTED` marker was needed).
* Per-task harness resolve: `gsd harness resolve` + `harness verdict` -> `accepted HARNESS_READY NO_SURFACES_REQUIRED 0` (run once for the shipment, after the first three tasks; all four tasks declare `harness-surface:none`).
* Tasks (Ship edited directly; no build-feature delegation for `harness-surface:none`): `221.001-T` `384a52a` (grill-me template + mirror + manifest entry + count assertions), `221.002-T` `c009f45` (brainstorm/deliberate/impl-plan), `221.003-T` `28ba7ba` (Stage agent, AGENTS, install-harness, CHANGELOG), `221.004-T` `ae0e6fb` (docs/primitives.md, docs/credits.md). Manifest checksums were refreshed in every task that changed a tracked mirror.
* Local review: Template Integrity Reviewer — no P0/P1; 2 P2 + 3 P3 (dark-mode `handoff: ask` resolution, `plan` handoff path to `impl-plan`, Stage halt wording, brainstorm frontier-round exception, Stage checklist), all in scope and fixed in `b71c6a9`.
* PR #61 opened; CI green; `gsd gate copilot-review` PASS on `1adc6a8` (0 findings), re-run immediately before merge. Merged with `--merge` as `8ff0bab3658941a519d335790cb2f39d67a2ca11` (two parents verified).
* Closure: `shipment-reconcile` pre/post reports, `gsd shipment cascade-close --classify-only` (CASCADE, engine VERIFIED) then the mutating `--detach` + `--poll` run under a supervising script (exit 0, postcondition `pass`), evidence `docs/closure/evidence/228-S-221-F-close-evidence.json`. Linked-Deliberation Disposition retained `030-DL` (no record) and `037-DL` (shared reference); nothing archived.

## Decisions and deviations

* `221.004-T` was planned as a P-002 docs-route candidate but carried no `harness-verification-gated` label and no structured verification record, so the docs-only route could not be entered; it ran under the `harness-surface:none` path with its recorded acceptance commands (markdownlint, `backlogit docs lint`, `go test ./...`, verify-workspace). Captured as a Stage-owned named blocker and stash `39AE50D7` (P-021 C2).
* The `create` tool wrote CRLF into the new template; the working copy was normalized to LF (git blob was already LF via `.gitattributes`).
* Mirrors are not byte renders of the templates for brainstorm/deliberate/impl-plan (leading `## Title` is promoted to `# Title`); edits were applied to both files in lockstep and verified by `gsd verify-workspace` plus the verifyworkspace tests.

## Lessons

* The root `gsd.exe` is locked by MCP servers; verification used a temporary binary under the Git-ignored `.proof-scratch/`.
* A supervising script that holds the pair-lock token in memory is the simplest safe way to run classify-only, the detached mutation and the poll loop, and release the lock afterwards.
