---
title: "Ship Closure Session Memory: 225-S / 218-F"
doc_type: memory
date: 2026-10-30
agent: ship
shipment_id: "225-S"
feature_id: "218-F"
---

# Ship Closure Session Memory: `225-S` / `218-F` (2026-10-30)

* PR #55 merged to `main` as `142869559213f22389fa0dbee5b73388b0220064` (merge commit, parents `731bbfa` and `912943b`) after two Copilot rounds (3 inline threads, all fixed, replied and resolved); reviewed HEAD `912943b7dad8854fa2ba3eb85a8682d65ec0abb2`. The P-018 `gsd gate copilot-review` gate returned PASS (3 findings, 0 unresolved) on `912943b` immediately before merge; CI green.
* Tasks `218.001-T`..`218.006-T` done and archived. Per-task commits: `c74bd12` (review lock leaf: hard-link refusal, Windows contention retry, case-folded lock, alias-aware intent), `b4ac659` (config-derived recorder allow-list, durable ancestor dirs, rollback and recovery hardening), `14c082f` (hold-scan and DAG fail-closed), `9ec0cd4` (bounded-read, containment, bundle, exec edge cases), `835f23d` (structural tool-grant tests), `727121a` (P-002/P-004 clarifications, policy 1.42.0, manifest checksums).
* Review: Correctness, Security and Evidence Consistency personas plus a post-fix delta check; the intent-marker symlink-unlink P1 was fixed in `c81f6a3` (with `mkdirAllDurable` re-sync, `BuildZip` ancestor refusal) and the `BuildZip` junction-leaf gap in `2f30e78`. Copilot round 1 (exact tool-name match, Go stub panics) fixed in `0832495`; round 2 (language-specific RED roster evaluation) fixed in `912943b`.
* Deferred stash captures: `C1177E75` (`artifact_body_file` read-source allow-list), `50BB65EE` (named blocker routed to Stage: P-002/P-004 `harness-surface:none` route-label wording vs Ship agent T1-T3 text), `2B1DF5D6` (P2/P3 follow-up group and pre-existing items), `8A8409A3` (delta-review P3s).
* Close path `cascade` (classifier `CASCADE`, runner `engine_verdict` literal `VERIFIED` with no contemporaneous probe record, postcondition `pass`); `225-S` archived `shipped`, `218-F` archived `done`; no linked deliberations. Installed backlogit 1.12.0 is a P-015 listed verified engine line.
* `verify-workspace` reports `skipped=12` (recorded workspace baseline).

## Lessons

* A recovery path that resolves a marker leaf with `EvalSymlinks` can unlink an arbitrary workspace file; derive marker paths from the resolved parent plus basename and `Lstat` the leaf.
* On Windows a junction `Lstat`s as `ModeDir|ModeIrregular`; test `ModeSymlink|ModeIrregular` for symlink and junction refusal.
* Policy text that adds a Go RED convention must also update every roster-evaluation line that hardcodes the Python `ERROR` outcome, and must not let a stub panic abort the package test binary.
* `backlogit move ... done` archives the task record immediately; commit the backlog state as an isolated `chore(backlog)` commit before the feature PR so hosted reviewers see it.
