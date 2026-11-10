---
title: "Compacted Session Memory: 233-S / 226-F — Track A Stateless Runtime & Process Lifecycle"
description: "Compacted Stage + Ship session memory for Shipment 233-S (Feature 226-F, tasks 226.001-T..226.005-T; source stash 7618A953, FD41A6DA, 6B23AD1F)"
doc_type: memory
date: 2026-11-10T10:14:00Z
shipment_id: "233-S"
feature_id: "226-F"
source_memories:
  - "docs/memory/2026-11-01/2026-11-01-stage-233-s-234-s-track-a-and-b.md"
  - "docs/archive/memory/2026-11-10-233-s-ship-closure.md"
---

# Compacted Memory: `233-S` / `226-F` (`7618A953`, `FD41A6DA`, `6B23AD1F`)

* **Delivered Capabilities (Track A)**:
  1. **Bounded `ServeMCP` & `runMCP` Lifetimes (`226.001-T`, `226.002-T`)**: `ops.ServeMCPWithOptions` with `io.Closer` reader/writer unblocking, `scannerDone` barrier, in-flight `handleFrame` completion (`context_canceled_in_flight`), `signal.NotifyContext`, and active-handler-paused `--idle-timeout` / `GSD_MCP_IDLE_TIMEOUT` (`[100ms, 24h]`).
  2. **OS-Locked, `os.Root`-Anchored Process-Lifecycle Telemetry (`226.001-T`, `226.002-T`)**: `ops.RecordProcessLifecycleEvent` writing `schema_version: "1.0.0"` records to `.gsd/runtime/process-lifecycle.jsonl` with 1 MiB rotation and single-link regular-file verification.
  3. **Direct Native `kbdb serve --read-only` MCP Integration (`226.003-T`, `226.005-T`)**: Verified `DIRECT_NATIVE_READY` on real `kbdb 0.3.1` (`docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md`), cut over `.mcp.json` and `scripts/convert-to-kbdb.ps1` to direct native `kbdb serve --read-only`, and removed `scripts/graphtor-mcp-shim.cjs`.
  4. **Workspace Env & `PATH` Binding (`226.004-T`)**: Unconditional `ENGRAM_WORKSPACE` export and `.gsd`/`.kbdb/bin`/workspace-root `PATH` prepending in `start.ps1(.tmpl)` and `start.sh(.tmpl)`.
* **Merge & Closure**: Merged in PR #79 (`7c4d124a2d97607e1f4cf0b7ae9f96f73fba5d4e`); closed in `docs/closure/233-S-226-F-post-merge-closure.md` (`READY`, `compaction_status: done`).
