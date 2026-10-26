---
title: "Compacted memory: 165-S / 157-F SHIP-7 installed backlog-registry parity restoration and drift guard"
date: 2026-10-26
shipment: "165-S"
feature: "157-F"
doc_type: memory
---

# Compacted memory: 165-S / 157-F

Consolidates `docs/archive/memory/2026-10-26-165-s-ship-closure.md` (the session memory for this release unit).

## Decisions

* The installed backlogit registry was already byte-identical to its template (zero delta, 54 operations, 23
  features); no regeneration or manifest checksum refresh was needed.
* The parity guard (`internal/verifyworkspace/backlog_registry_parity_test.go`) keeps installed-only paths as INFO
  and exempts only `mcp_server.command`, `mcp_server.transport`, `cli.binary` and `directory`.
* The `backlog-md` launcher is `bunx backlog.md mcp start` (Copilot verified the `mcp start` entry point), with
  `features.shipments: false` declared.

## Outcomes

* PR #17 merged as `12d79c701b34a441e9b83e0c9dd8b6ad38301a82`; seven-persona review had 0 P0/P1; Copilot raised two
  findings (launcher fixed, CI filter deferred).
* Cascade close of 165-S passed with an empty linked-deliberation disposition.

## Learnings

* Verify upstream facts from the upstream README; the vendored submodule is not checked out.
* The CI paths-filter excludes `.gsd/**`, so registry-only PRs skip the parity test.

## Follow-ups

Stash `37CE0C32`, `BFB71C49`, `A0CB7681` (see `docs/closure/165-S-157-F-post-merge-closure.md`).
