---
title: "KBDB Direct Native MCP Stdio Conformance & RCA Spike (6B23AD1F, 7618A953)"
description: "Real-binary and supported-client MCP 2024-11-05 stdio conformance and root-cause analysis for direct native kbdb serve --read-only integration without scripts/graphtor-mcp-shim.cjs"
doc_type: spike
source: docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md
date: 2026-11-10T08:03:00Z
status: decided
verdict: DIRECT_NATIVE_READY
stash_refs:
  - "6B23AD1F"
  - "7618A953"
feature_id: "226-F"
shipment_id: "233-S"
task_id: "226.003-T"
---

# KBDB Direct Native MCP Stdio Conformance & RCA Spike (`6B23AD1F`, `7618A953`)

## 1. Environment & Binary Provenance

| Attribute | Observed Value |
|---|---|
| Workspace Root | `C:\Source\GitHub\GSD` |
| Resolved `kbdb` Binary Path | `C:\Source\GitHub\GSD\.bin\kbdb.exe` |
| `kbdb` Binary SHA-256 | `7c243c9318e303cf2b8627f83881b47d6da01a5a2306f6814a975294a77663ab` |
| `kbdb --version` Output | `kbdb 0.3.1` |
| Supported MCP Client Identity | `GitHub Copilot CLI 1.0.108` (`copilot --version`) |
| OS / Transport | Windows (`windows/amd64`), native `stdio` (`kbdb.exe serve --read-only`) |
| Registered Sources Observed | `3` read-only SQLite sources (`az-docs`, `eraser-io`, `mermaid`) |

## 2. Tier A — Normative MCP `2024-11-05` Standard Handshake & Lifecycle Conformance

Executed against `C:\Source\GitHub\GSD\.bin\kbdb.exe serve --read-only`:

1. **Standard Handshake Sequence (`initialize` -> await response -> `notifications/initialized` -> `tools/list` -> `get_status` / `list_sources`)**:
   - `initialize` (`id: 1`, `protocolVersion: "2024-11-05"`): returned valid JSON-RPC `2.0` response in `145.6 ms` with `serverInfo: {"name": "kbdb", "version": "0.3.1"}` and `capabilities.tools`.
   - `notifications/initialized`: accepted with zero protocol errors.
   - `tools/list` (`id: 2`): returned full read-only tool catalog (`get_chunk_by_id`, `get_document`, `get_status`, `list_sources`, `research_topic`, `search_local_docs`, `search_semantic`, `traverse_doc_links`) in `1.0 ms`.
   - `tools/call` (`get_status` / `list_sources`, `id: 3`): returned valid read-only status across all 3 indexed sources in `1.8 ms`.
2. **Stdin `EOF` Shutdown Latency & Orphan Check**:
   - Closing child `stdin` (`EOF`) caused `kbdb.exe serve --read-only` to exit cleanly (`exit_code: 0`) in `17.8 ms`–`22.8 ms` (well within the `<= 2000 ms` threshold) with `0` orphaned child processes.
3. **Reconnect & Concurrency Process-Count Plateau**:
   - **3x Sequential Connect -> Handshake -> EOF Cycles**:
     * Cycle 1: `exit_code = 0`, EOF latency = `22.1 ms`, active processes during session = `1`, post-EOF processes = `0`.
     * Cycle 2: `exit_code = 0`, EOF latency = `21.2 ms`, active processes during session = `1`, post-EOF processes = `0`.
     * Cycle 3: `exit_code = 0`, EOF latency = `22.8 ms`, active processes during session = `1`, post-EOF processes = `0`.
   - **2x Concurrent Client Sessions**:
     * Both concurrent `kbdb.exe serve --read-only` stdio processes opened the read-only SQLite stores (`az-docs.db`, `eraser-io.db`, `mermaid.db`), completed `initialize` + `tools/list` + `get_status`, plateaued at `1` process per active session (`2` total while both active), and returned to `0` processes within `< 30 ms` after `stdin` EOF.

## 3. Tier B — Early-Message Robustness & Supported-Client Observation (`F5`)

1. **Pipelined `initialize` + Immediate `notifications/initialized` + `tools/list` (Before Reading `stdout`)**:
   - Writing `initialize` (`id: 1`), `notifications/initialized`, and `tools/list` (`id: 2`) into `stdin` in a single buffered write before reading `stdout` succeeded cleanly on `kbdb 0.3.1`:
     * Both `id: 1` (`initialize`) and `id: 2` (`tools/list`) JSON-RPC responses were emitted in order, and closing `stdin` exited `0` in `26.5 ms`.
     * `early_message_pipelining_supported: true`
2. **Root-Cause Analysis Note on Stderr Pipe Draining**:
   - During startup, `kbdb 0.3.1` emits structured `INFO` diagnostics to `stderr` (database open posture, embedding model load, and STDIO server start). Any caller or test harness that attaches a pipe to `stderr` without draining it (instead of passing `io.Discard` / `os.DevNull` or reading `stderr` concurrently) can block once the OS pipe buffer fills. In `internal/cli/kbdb_direct_mcp_test.go`, `stderr` must be drained concurrently or directed to a bounded buffer / `io.Discard`.

## 4. Mandatory Disposition Verdict

* **Verdict**: `DIRECT_NATIVE_READY`
* **Rationale**: Real `kbdb 0.3.1` (`C:\Source\GitHub\GSD\.bin\kbdb.exe`) passes both Tier A normative MCP `2024-11-05` standard handshake/EOF/reconnect/concurrency checks and Tier B early-message pipelining natively over `stdio` without `bun` or `scripts/graphtor-mcp-shim.cjs`.
* **Downstream Action**: Unblocks `226.005-T` (`.mcp.json` and `scripts/convert-to-kbdb.ps1` direct native `kbdb serve --read-only` cutover and removal of `scripts/graphtor-mcp-shim.cjs`).
