---
title: "Ship Closure Session Memory: 224-S / 217-F"
doc_type: memory
date: 2026-10-29
agent: ship
shipment_id: "224-S"
feature_id: "217-F"
---

# Ship Closure Session Memory: `224-S` / `217-F` (2026-10-29)

* PR #52 merged to `main` as `f753ad750b673f2fd0cd8a17c98387bd0fa51feb` (merge commit, parents `11eb9f2` and `f79ccb7`) after three Copilot rounds; reviewed HEAD `f79ccb7decf74d3c7ab67acd73cff3e3daddf612`, last code-affecting HEAD `f79ccb7`. The P-018 `gsd gate copilot-review` gate returned PASS (3 findings, 0 unresolved) on `f79ccb7` immediately before merge; CI green (Linux `test` job exercised the Unix flock path).
* Tasks `217.001-T`..`217.005-T` done and archived. Per-task commits: `d1aec5c` (bounded bundle streaming), `aa175e8` (fail-closed hold scan), `65daf54` (per-manifest review lock), `2fd4e88` (exec/atomic-write/recorder/containment hardening), `c4455f9` (Stage review-tool grants, Orchestrator narrowing, manifest checksums).
* Review: 8 local personas, 0 P0/P1; one review-fix cycle (lock-name single source, doc and test robustness); Copilot round 1 (hard-link lock leaf, new-directory durability) deferred to stash `03D7E481` and `A0FBAC76`; round 2 (manifest path resolving to the workspace root escaped the lock path) fixed in `f79ccb7` with a regression test.
* Close path `cascade` (classifier `CASCADE`, runner `engine_verdict` literal `VERIFIED`, postcondition `pass`); `224-S` archived `shipped`, `217-F` archived `done`; no linked deliberations.
* Deferred stash captures: `03D7E481`, `C084040D`, `AA7B7BB0`, `33C5D598`, `9C58AB4D`, `FD7DA424`, `A39F430D`, `AED6CCCD`, `543A568A`, `A0FBAC76`.
* `verify-workspace` reports `skipped=12` (recorded workspace baseline, also in the `220-S` closure); the plan's `skipped: 0` expectation is not attainable here.

## Lessons

* Bound a derived lock path to the workspace before touching the filesystem; a manifest that resolves to the root makes `Dir(root)` escape.
* Cross-compile the Linux test binary and run it under WSL to exercise Unix-only lock code from a Windows host.
* A mutating `backlogit move ... done` with a commit SHA relocates the task record to `archive/` with `status: done`; this is tolerated by `shipment-reconcile` (classified by declared status).
