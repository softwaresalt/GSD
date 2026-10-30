---
title: "Ship Session Memory: 227-S / 220-F — CAP-1 Closure-Condition Lifecycle & Core gsd Ship/Reconcile Template Alignment"
description: "Ship session memory for the dark-mode execution of 227-S / 220-F through merge and post-merge closure"
doc_type: memory
date: 2026-10-30
agent: ship
shipment_id: "227-S"
feature_id: "220-F"
---

# Ship Session Memory: `227-S` / `220-F`

## Execution

* Dark mode (`DARK_MODE_ACTIVE`, P-017); route `ship` -> `claude-sonnet-5.5` / `anthropic` / `medium` / `long_context`.
* Startup: all backlog tools OK (MCP); index sync `{"indexed":588}`; checkpoint scan 19 valid / 0 blocking; untruncated hold scan found no hold naming 227-S/220-F; `pre_claim` pass; branch `feat/cap-1-closure-condition-lifecycle-core-gsd-ship` via `gsd op git ensure-branch`; claim + `post_claim` pass. Claiming moved all manifest members to `active` (backlogit 1.12 claim semantics).
* `220.001-T` (`harness-ready`, RED observed with stub markers, then GREEN): `ebdfa4f`. `220.002-T`..`220.005-T` (`harness-surface:none`, template + mirror edits delegated to a general-purpose subagent per task, commits and backlog moves by Ship): `cd3143b`, `cdf493d`, `c96dee6`, `b12e2b0`.
* Local review: Correctness Reviewer (1 P1 — `READY` closure with an open condition was complete; 4 P2; P3s) and Template Integrity Reviewer (5 P2; P3s). In-scope fixes in `ec7c6ce`; out-of-scope captured as stash `C93F194B` and `0F2780DA` (P-021 C2).
* PR #59 opened; CI green; Copilot review rounds: (1) 4 inline threads on `ec7c6ce` fixed in `26d5128`; (2) 1 thread on `26d5128` fixed in `98f974e`; (3) 3 review-body findings on `98f974e` fixed in `1de4218` with the `Copilot-Review-Body-Disposition: 5709938102` marker; P-018 PASS on `1de4218`, re-run immediately before merge. Merged with `--merge` as `7340aee39861f6547f0370df78a5371c8fa97525` (two parents).
* Closure: `shipment-reconcile` pre/post reports, `gsd shipment cascade-close --classify-only` (CASCADE, engine VERIFIED) then the mutating `--detach` run (exit 0, postcondition `pass`, `mutation_state: completed`), evidence `docs/closure/evidence/227-S-220-F-close-evidence.json`.

## Decisions and deviations

* Did not introduce the plan's `{{OP_ADD_DEPENDENCY_MCP}}` variable (not in the variable vocabulary; unresolved placeholder risk for other installs): the templates carry the literal `backlogit_add_dependency`; captured in stash `C93F194B`.
* Stage placement: Stage predecessor open-condition check landed as step 4a in the Stage template/mirror because tests treat the text up to step 6 as the size-composition block.
* `gsd.exe` in the workspace root is held open by running MCP servers, so post-merge verification used a rebuilt temporary binary under `.proof-scratch/` (deleted afterward); the root `gsd.exe` is stale (v1.6.0 before this shipment) and should be rebuilt when the MCP servers are restarted.
* Lock handling: the lock token was held in memory by one supervising command that released it right after the mutating run (before the post-close phase), a small deviation from retaining it until Post-Mode step 6; no other writer was active.
* The full `go test ./...` takes about 6 minutes (internal/gates alone about 2-6 minutes); targeted package runs were used between tasks and the full suite before the last task commit and in CI.

## Lessons

* Pre-claim style gates that read configuration must resolve relative workspaces, honor `docs.root` / `docs.subdirectories.closure`, and allow dot-prefixed roots; Copilot found all three.
* A new `blocks` edge onto a task is satisfied by `done`, not `shipped`: Orchestrator eligibility text must distinguish task and shipment predecessors.
* Reuse a recorded `backlog_item_id` on closure resume instead of creating a duplicate tracking task.
