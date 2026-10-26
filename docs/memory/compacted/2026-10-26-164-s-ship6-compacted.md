---
title: "Compacted memory: 164-S / 156-F SHIP-6 template variable-resolution correctness"
date: 2026-10-26
shipment: "164-S"
feature: "156-F"
doc_type: memory
---

# Compacted memory: 164-S / 156-F

Consolidates `docs/archive/memory/2026-10-26-164-s-ship-closure.md` (the session memory for this release unit).

## Decisions

* Two opt-in renderer constructs, no general templating: `{{OMIT_IF_UNCONFIGURED}}` (per-line gate omission with
  list renumbering) and one-level `{{#TOOL_SCOPE <tool>}}...{{/TOOL_SCOPE}}` (tokens bind to the declared tool).
* Accepted tool names are derived at check time (registry `tool_name` set plus the schema-declared no-registry
  sentinel); unbound, unknown, nested, malformed blocks and empty registry values fail closed; no feature-flag reads.
* Omission is a per-line opt-in, not global, because a global rule would have touched pre-push scripts, CI and
  AGENTS tables. Only the `backlog-md` branches that rendered wrong were converted.

## Outcomes

* PR #15 merged as `37f9acc4efffd9b111ceaacafec2babc1883f6db`; seven-persona review had 0 P0/P1; Copilot raised one
  finding (no-registry check skipped for the active tool), fixed in `1b7989c`.
* Cascade close of 164-S passed; closure PR #16 carries the closure artifact and evidence.

## Learnings

* Dogfood mirrors are hand-rendered and differ from a `verify-workspace` staged render, so edit them to match the
  template output and refresh manifest checksums from raw LF bytes.
* Backlogit archives a task as soon as it is moved to `done`; the cascade close then only normalises metadata.

## Follow-ups

Stash `B28063A9`, `6AE84DE7`, `89BCBAB3`, `808566C7` (see `docs/closure/164-S-156-F-post-merge-closure.md`).
