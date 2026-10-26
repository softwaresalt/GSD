---
type: session-memory
date: 2026-10-26
shipment: 164-S
feature: 156-F
status: complete
---

# Session Memory - 164-S / 156-F (SHIP-6 template variable-resolution correctness)

## Per-task pre-claim step

* T1: `gsd harness resolve --workspace . --shipment 164-S --json`, then `gsd harness verdict` printed
  `accepted HARNESS_READY ALL_SURFACES_PRESENT 0`.
* T2/T3 on `156.001-T` and `156.002-T`: the Go adaptation of the harness-architect Python marker convention was
  a compiling stub or unwired implementation plus tests that failed with named `156.00x-T:<case>` markers,
  recorded as backlogit comments, then the `harness-ready` label.
* Backlogit moved each task straight to `archive/` on `move --status done`.

## Execution and review

* PR #15 merged as `37f9acc4efffd9b111ceaacafec2babc1883f6db` (merge commit, two parents); CI green.
* Seven review personas (no shell, diff file under `.proof-scratch/`): 0 P0/P1; in-scope P2/P3 fixed in
  `44f8cd0`; four out-of-scope items captured as stash `B28063A9`, `6AE84DE7`, `89BCBAB3` (feature PR) and
  `808566C7` (closure review).
* Copilot round 1: 1 finding (no-registry check skipped for the active tool), fixed in `1b7989c`, thread
  resolved. Round 2: body-only note on install-harness marker handling, dispositioned to `B28063A9`.

## Learnings

* A global "drop line if gate unconfigured" rule would have touched pre-push scripts, CI and AGENTS tables, so the
  omission is an explicit per-line opt-in marker.
* The dogfood mirrors are hand-rendered and differ from a `verify-workspace` staged render (heading level,
  manifest variables), so mirrors were edited to match the template output and checksums refreshed from raw bytes.
