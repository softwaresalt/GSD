---
title: "Session memory: 165-S / 157-F SHIP-7 registry parity closure"
date: 2026-10-26
shipment: "165-S"
feature: "157-F"
doc_type: memory
---

# Session memory: 165-S / 157-F

## Session

Ship executed 165-S end to end (AFK, operator-authorized). Feature PR #17 merged as
`12d79c701b34a441e9b83e0c9dd8b6ad38301a82`; the closure PR follows on `post-merge/157-f-ship7-backlog-registry-parity`.

## Decisions

* 157.001-T verified a ZERO-DELTA baseline: `.gsd/backlog-registry.yaml` and the backlogit registry template are
  byte-identical (474 lines on disk; the 460-line figure in the task text was a stale count, SHA-256 `f1fe8ea86d5da6b09e20cdddbad79f53159dd518847a3ce7516b78da7b4b41d8`, 54
  operations, 23 features, sizing field map in `update_task.params` and `field_mapping`). The manifest checksum
  already matched, so no regeneration or checksum refresh was needed.
* The parity guard follows the task contract literally (installed-only paths are INFO; the four machine-local fields
  are exempt). Tightening it was deferred (stash `BFB71C49`).
* Copilot proved the upstream `backlog.md` MCP entry point is `mcp start`, so the launcher is
  `bunx backlog.md mcp start`, one step beyond the task text, fixed within the same contract surface.

## Learnings

* The vendored `references/backlog-md` submodule is not checked out; verify upstream facts from the upstream README.
* The CI `code` paths-filter excludes `.gsd/**`, so a registry-only PR skips the parity test (stash `A0CB7681`).
* Backlogit archives a task when it is moved to `done`; `gsd shipment cascade-close` needs `--message` and
  `--author`.
* `backlog-md` declares 11 registry operations; the task text's "39 of 96" counts something else.

## Follow-ups

Stash `37CE0C32` (stale `bunx backlog-md` in the schema example and the workspace-discovery skill), `BFB71C49`,
`A0CB7681`.
