---
title: "Ship Session Memory: 233-S (226-F) — Track A Stateless Runtime & Process Lifecycle"
description: "Ship session memory for Shipment 233-S (Feature 226-F, tasks 226.001-T..226.005-T), merged in PR #79 and closed via single-artifact safe-close"
doc_type: memory
date: 2026-11-10T10:14:00Z
agent: ship
shipment_id: "233-S"
feature_id: "226-F"
---

# Ship Session Memory: `233-S` (`226-F`)

* **Branch**: `feat/track-a-stateless-cli-contract-bounded-mcp-lifet` -> PR #79 merged to `main` as `7c4d124a2d97607e1f4cf0b7ae9f96f73fba5d4e` (two-parent merge commit: `867cd972026cb35c84b93c58d7b413a65d255224` and `02f61825889e2d9603448b7bbc92fe2ba48d8f44`).
* **Completed Tasks (`226.001-T`..`226.005-T`)**:
  * `226.001-T` (`737209c77f3057733d1fc5abff2f1234da312131`): `ops.ServeMCPWithOptions` cancellation (`io.Closer` reader/writer unblocking + `scannerDone` barrier + active `handleFrame` completion + `OnFrameStart`/`OnFrameComplete` hooks) and OS-locked (`acquireLifecycleLock`), `os.Root` handle-anchored `ops.RecordProcessLifecycleEvent` under `.gsd/runtime/process-lifecycle.jsonl` with 1 MiB rotation.
  * `226.003-T` (`d955a5d40a6cac391b2bd3891c20fd29132a30fb`): `RunKBDBDirectStdioConformance`, `TestKBDBDirectMCPStdioConformance`, and `TestMCPStdioConformanceRunnerWithMockServer` (`internal/cli/kbdb_direct_mcp_test.go`), verifying `DIRECT_NATIVE_READY` against real `kbdb 0.3.1` (`docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md`).
  * `226.002-T` (`225d531fb63e453d289323ced234415bf6a2ce19`): `signal.NotifyContext`, active-handler-paused `--idle-timeout` / `GSD_MCP_IDLE_TIMEOUT`, and `"start"`/`"exit"` `ProcessLifecycleEvent` logging in `runMCP` (`internal/cli/cli.go`, `internal/cli/cli_test.go`).
  * `226.005-T` (`063ba80e1a5d5eb7b462154ddc7d91bea431954b`): `.mcp.json` and `scripts/convert-to-kbdb.ps1` cutover to direct native `kbdb serve --read-only`, removal of `scripts/graphtor-mcp-shim.cjs`, and updates to `kbdb_conversion_test.go` and `mcp_runtime_test.go`.
  * `226.004-T` (`73581e129af6233ece9b3f90a428831d62c9c6b3`): `ENGRAM_WORKSPACE` export and `.gsd`/`.kbdb/bin`/workspace-root `PATH` prepending in `start.ps1(.tmpl)` and `start.sh(.tmpl)`, `docs/capability-packs.md` update, `.gitignore` `.gsd/runtime/` rule, `.gsd/harness-manifest.yaml` checksums, and `TestStartupScriptsAnchorEngramWorkspaceAndGSDPath`.
* **Reviews & CI**: 19 Copilot review findings across 4 rounds on PR #79 resolved (`23e33f5`, `e0c7f1a`, `f6aad25`, `02f6182`), `gsd gate copilot-review 79` returned `PASS` (0 blocking, 0 advisory, 19 resolved), and all CI checks green.
