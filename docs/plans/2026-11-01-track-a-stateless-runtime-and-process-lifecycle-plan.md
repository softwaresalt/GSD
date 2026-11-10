---
title: "Track A — Stateless One-and-Done CLI Contract, Bounded MCP Lifetimes, Direct Native KBDB MCP Integration, Canonical Workspace Env Binding, and Process Lifecycle Telemetry Plan"
description: "Harden ServeMCP and runMCP with signal/context cancellation and redacted .gsd/runtime/ process-lifecycle telemetry (7618A953, FD41A6DA); replace the scripts/graphtor-mcp-shim.cjs relay with direct native kbdb serve --read-only integration and source-level conformance/RCA verification (6B23AD1F); and anchor ENGRAM_WORKSPACE and .gsd/.kbdb/bin PATH in start.ps1(.tmpl) and start.sh(.tmpl)"
doc_type: guide
source: docs/plans/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan.md
date: 2026-11-01
plan_id: "track-a-stateless-runtime-and-process-lifecycle"
artifact_version: 1
revision: 3
plan_revision: 3
plan_review_cycles: 3
status: "reviewed"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "226-F"
shipment_id: "233-S"
deliberation_path: "docs/decisions/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-deliberation.md"
stash_entries:
  - "7618A953"
  - "FD41A6DA"
  - "6B23AD1F"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from deliberation docs/decisions/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-deliberation.md covering stash entries 7618A953 and FD41A6DA"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review-attempt-01.md"
  - "updated to revision 2 applying operator ruling 6B23AD1F (2026-11-01): rejected retaining/hardening scripts/graphtor-mcp-shim.cjs and refactored R3/AC3/Unit 3 and Unit 4 to replace the bun -> scripts/graphtor-mcp-shim.cjs relay with direct workspace-resolved native kbdb(.exe) serve --read-only stdio integration gated by source-level conformance/RCA verification"
  - "review attempt 2: PASS (plan revision 2) -> docs/reviews/review-history/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review-attempt-02.md"
  - "updated to revision 3 resolving independent rubber-duck findings F4 (P1), F5 (P2), F6 (P2), F8 (P2), and non-blocking lifecycle/shared-file coordination notes: split real-binary/client kbdb RCA precursor (Unit 3 / 226.003-T) from GSD .mcp.json/script cutover (Unit 4 / 226.005-T), separated normative MCP 2024-11-05 standard handshake from early-message robustness, specified scoped io.Closer cancellation + active-handler immunity from idle timer + real subprocess MCP lifecycle tests in Units 1-2, and added OS-locked lifecycle JSONL rotation and cross-track shared-file coordination"
  - "review attempt 3: PASS (plan revision 3) -\u003e docs/reviews/review-history/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review-attempt-03.md"
review_manifest: docs/reviews/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review.md
---

# Implementation Plan: Track A — Stateless One-and-Done CLI Contract, Bounded MCP Lifetimes, Direct Native KBDB MCP Integration, Canonical Workspace Env Binding, and Process Lifecycle Telemetry (`233-S` / `226-F`)

## Problem Frame

Stash entries `7618A953` (`high` / `bug`), `FD41A6DA` (`high` / `feature`), and operator ruling `6B23AD1F` (`high` / `chore`), grounded in `docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md` (`46bf4157b1001090efa6cd9b4f09e6d2eff35fb4`) and deliberated in `docs/decisions/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-deliberation.md`, require hardening GSD's process lifecycle, eliminating the obsolete `scripts/graphtor-mcp-shim.cjs` relay for `kbdb` in favor of direct native `kbdb(.exe) serve --read-only` integration with source-level conformance/RCA verification, and anchoring workspace environment bindings without fabricating unproven historical causes or applying indiscriminate executable-name locks:

1. **`internal/ops/mcp.go` (`ServeMCP`) and `internal/cli/cli.go` (`runMCP`)**:
   - `runMCP` currently passes `context.Background()` to `ops.ServeMCP`, which blocks inside `bufio.Scanner.Scan()` on `in.Read(...)` until stdin EOF. If a parent client hangs or a termination signal arrives while `sc.Scan()` is blocked waiting for a frame, `ctx.Err()` is not checked until after the next frame arrives.
   - No workspace-local process-lifecycle telemetry is emitted to record MCP session or supervisor start/exit outcomes (`PID`, `ParentPID`, `Role`, `CanonicalWorkspace`, `BinaryPath`, `Version`, `LaunchReason`, `ExitCode`, `ShutdownOutcome`, `StartedAtUTC`, `ExitedAtUTC`).
2. **Direct Native `kbdb serve --read-only` Integration vs. Legacy `scripts/graphtor-mcp-shim.cjs` Relay (`6B23AD1F`, superseding Revision 1)**:
   - `.mcp.json` currently launches `kbdb` via `bun -> scripts/graphtor-mcp-shim.cjs -> kbdb serve --read-only` (and `scripts/convert-to-kbdb.ps1` + `internal/verifyworkspace/kbdb_conversion_test.go` codify that relay).
   - Revision 1 of this plan assumed `scripts/graphtor-mcp-shim.cjs` should remain and receive a child-kill timeout timer. In `6B23AD1F`, the operator explicitly rejected retaining script relays to native servers: *"I don't think we should be using script relays to servers; that script was a bandaid for a real issue that should be fixed at the source."*
   - The comments in `scripts/graphtor-mcp-shim.cjs` describe a historical `initialize` / `notifications/initialized` ordering race from the `graphtor-docs` era, which is evidence of the legacy workaround rather than proof that current `kbdb(.exe)` or the current MCP client still fails without the relay or which component owns any remaining defect.
   - Therefore, Revision 2 replaces the rejected relay-hardening unit with **direct workspace-resolved native `kbdb(.exe) serve --read-only` stdio integration**, gated by a source-level conformance/RCA test suite (`TestKBDBDirectMCPStdioConformance`) that distinguishes proven source conformance/remediation from mere relay removal and fails closed with explicit external-owner attribution (`kbdb` vs. MCP client) if an upstream defect reproduces.
3. **`start.ps1`, `start.sh`, `templates/scripts/start.ps1.tmpl`, `templates/scripts/start.sh.tmpl`, and `docs/capability-packs.md`**:
   - Neither startup script nor its template exports `ENGRAM_WORKSPACE` anchored to the workspace root (`$PSScriptRoot` / `$script_dir`), leaving `engram sync --direct`, fallback `engram bind` + `engram sync`, and the launched Copilot session vulnerable to stale inherited `ENGRAM_WORKSPACE` environment variables (the exact precedence trap documented in `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md`).
   - Prepending `<workspace>/.gsd`, `<workspace>/.kbdb/bin` (when present), and `<workspace>` to `PATH` in `start.ps1(.tmpl)` and `start.sh(.tmpl)` ensures both workspace-local `.gsd/gsd(.exe)` and workspace-local `.kbdb/bin/kbdb(.exe)` resolve directly for `.mcp.json` (`"command": "kbdb"`, `"args": ["serve", "--read-only"]`) without any relay script.

## Rubber-Duck Findings Disposition Matrix (Revision 3)

| Finding | Severity | Summary of Critique | Disposition in Revision 3 | Target Unit(s) & Acceptance Check(s) |
|---|---|---|---|---|
| **F4** | **P1** | `kbdb` source/conformance evidence must be real (`kbdb` version/path, client identity/version, OS/transport, handshake/slow-init/EOF/reconnect/process-count evidence, owner classification). A synthetic CI harness is unit coverage, not proof production direct cutover is ready; missing real `kbdb` or unavailable host coverage must yield a `BLOCKED` prerequisite (`backlogit_return_blocked`), never a success-shaped skip. | Split `kbdb` work into an explicit **read-only real-binary + supported-client RCA/conformance precursor (`Unit 3` / `226.003-T`)** that blocks **GSD `.mcp.json` / `convert-to-kbdb.ps1` cutover (`Unit 4` / `226.005-T`)**. `226.003-T` requires the real `kbdb` binary (`KBDB_BINARY_UNAVAILABLE` blocks `226.005-T` if absent) and writes a durable evidence artifact (`docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md`) recording binary/client/OS provenance and owner classification (`DIRECT_NATIVE_READY`, `BLOCKED_EXTERNAL_KBDB_DEFECT`, `BLOCKED_EXTERNAL_CLIENT_DEFECT`, or `BLOCKED_HOST_PREREQUISITE_MISSING`). | `Unit 3` (`226.003-T`), `Unit 4` (`226.005-T`), `AC3a`, `AC3b` |
| **F5** | **P2** | Separate normative MCP `2024-11-05` standard handshake (`initialize` -> response -> `notifications/initialized` -> normal requests) from early-message robustness (`notifications/initialized` / `tools/list` before `initialize` response). Failing a synthetic premature sequence alone must not convict `kbdb` or block compliant direct integration unless actual supported client behavior requires it. | `Unit 3` (`226.003-T`) separates **Tier A (Normative MCP `2024-11-05` Standard Handshake & Lifecycle Conformance — mandatory gate)** from **Tier B (Early-Message Robustness & Actual Supported-Client Observation)**. Synthetic premature pipelining (Tier B-i) is diagnostic unless the actual supported client (`copilot` CLI, Tier B-ii) emits premature frames or fails direct launch. | `Unit 3` (`226.003-T`), `AC3a` |
| **F6** | **P2** | Specify cancelable scanner/channel ownership and cleanup for `io.Pipe` vs. real `os.Pipe`/stdin handles on Windows/Linux, cancellation while `handleFrame` is active, and idle-timer semantics ("no incoming traffic" is not idle while a handler is doing work; reset on outbound completion). Test real subprocess lifecycle + deterministic handler activity, not only a `30ms` `io.Pipe` surrogate. | `Unit 1` (`226.001-T`) scopes reader-close unblocking to `io.Closer` (`*os.File` pipes / `*io.PipeReader`) with a scanner-goroutine exit barrier (`done chan struct{}`), propagates `ctx` into active `handleFrame` calls, waits for in-flight handler completion before returning, and records `"context_canceled_in_flight"` vs. `"context_canceled_idle"`. `Unit 2` (`226.002-T`) pauses the idle timer while any request handler is in flight, resets it on both inbound frame receipt and outbound response completion, and tests real `os.Pipe`/subprocess `gsd mcp` lifecycle with active-handler immunity. | `Unit 1` (`226.001-T`), `Unit 2` (`226.002-T`), `AC1`, `AC2` |
| **F8** | **P2** | Decomposition/verification too broad: split `kbdb` investigation from cutover; ensure credible `<2h` file/function/scenario budgets; justify atomic template/mirror/manifest parity where required. | Split former Unit 3 into `Unit 3` (`226.003-T`: 2 files, real-binary/client RCA & conformance precursor) and `Unit 4` (`226.005-T`: 4 files, `.mcp.json` / `convert-to-kbdb.ps1` cutover + `scripts/graphtor-mcp-shim.cjs` removal), and sized `Unit 5` (`226.004-T`) as `M` / `low` with explicit justification for atomic `start.ps1(.tmpl)` + `start.sh(.tmpl)` + `.gsd/harness-manifest.yaml` render-parity verification. | `Unit 3` (`226.003-T`), `Unit 4` (`226.005-T`), `Unit 5` (`226.004-T`) |
| **NB-A1** | **Non-blocking** | Concurrent lifecycle JSONL writes/rotation, `schema_version` validation, error visibility on `stderr`, and cross-track shared-file coordination (`.gitignore`, `.gsd/harness-manifest.yaml`, `contracts_test.go`) when `234-S` follows `233-S`. | `RecordProcessLifecycleEvent` (`Unit 1` / `226.001-T`) validates `schema_version == "1.0.0"`, serializes writes and `1 MiB` atomic rotation under `<workspace>/.gsd/runtime/.process-lifecycle.lock` (`acquireOSLockFile`), and surfaces errors as `[WARN]` on `stderr`. `Unit 5` (`226.004-T`) documents shared-file ownership with `234-S`. | `Unit 1` (`226.001-T`), `Unit 2` (`226.002-T`), `Unit 5` (`226.004-T`) |

## Requirements Trace

| Requirement ID | Source Stash / Decision / Finding | Description | Acceptance Check | Target Unit(s) |
|---|---|---|---|---|
| **R1** | `7618A953`, `FD41A6DA`, `D1`, `D2`, `D5`, `F6`, `NB-A1` | Make `ops.ServeMCP` cancellation-responsive with scoped `io.Closer` unblocking, scanner-goroutine exit barrier, and active-handler (`handleFrame`) completion semantics; implement OS-locked, `schema_version: "1.0.0"`-validated, redacted process-lifecycle JSONL logging (`ops.RecordProcessLifecycleEvent`) under `<workspace>/.gsd/runtime/process-lifecycle.jsonl` | `AC1` (`TestServeMCPContextCancellationAndActiveHandler`, `TestRecordProcessLifecycleConcurrencyRotationAndContainment`) | Unit 1 (`226.001-T`) |
| **R2** | `7618A953`, `FD41A6DA`, `D1`, `D2`, `D6`, `F6`, `NB-A1` | Wire `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)` and active-handler-aware `--idle-timeout` / `GSD_MCP_IDLE_TIMEOUT` (default `0` disabled; paused during active handler execution; reset on inbound frame and outbound response completion) into `runMCP` (`internal/cli/cli.go`), surface telemetry write errors as `[WARN]` on `stderr`, and verify with real subprocess `os.Pipe` lifecycle tests | `AC2` (`TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity`, `TestStatelessCLIOneAndDoneContract`) | Unit 2 (`226.002-T`) |
| **R3a** | `6B23AD1F`, `7618A953`, `D3`, `D6`, `F4`, `F5`, `F8` | Execute bounded read-only direct-binary (`kbdb serve --read-only`) and supported-client RCA/conformance precursor (`internal/cli/kbdb_direct_mcp_test.go` + `docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md`), separating Tier A (normative MCP `2024-11-05` standard handshake, EOF, reconnect plateau) from Tier B (early-message robustness vs. actual supported client behavior), and failing closed (`backlogit_return_blocked`) if real `kbdb` is absent or an upstream defect reproduces | `AC3a` (`TestKBDBDirectMCPStdioConformance` real-binary Tier A/Tier B + `2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md`) | Unit 3 (`226.003-T`) |
| **R3b** | `6B23AD1F`, `D3`, `F4`, `F8` | Gated on `Unit 3` (`226.003-T`) recording `DIRECT_NATIVE_READY`, cut over `.mcp.json`, `scripts/convert-to-kbdb.ps1`, and `internal/verifyworkspace/kbdb_conversion_test.go` to direct native `kbdb serve --read-only` launch and remove `scripts/graphtor-mcp-shim.cjs` | `AC3b` (`TestMCPJsonKBDBDirectReadOnlyPosture`, `TestConvertToKBDBScriptContainmentAndConversions`) | Unit 4 (`226.005-T`) |
| **R4** | `7618A953`, `FD41A6DA`, `6B23AD1F`, `D4`, `F8` | Unconditionally export `ENGRAM_WORKSPACE` anchored to the workspace root and prepend `<workspace>/.gsd`, `<workspace>/.kbdb/bin` (when present), and `<workspace>` to `PATH` in `start.ps1`, `start.sh`, `templates/scripts/start.ps1.tmpl`, and `templates/scripts/start.sh.tmpl`; remove stale `scripts/graphtor-mcp-shim.cjs` references from `start.ps1` and `docs/capability-packs.md`; ignore `.gsd/runtime/` in `.gitignore`; refresh `.gsd/harness-manifest.yaml` checksums | `AC4`, `AC5` (`TestStartupScriptsAnchorEngramWorkspaceAndGSDPath`, `gsd verify-workspace`) | Unit 5 (`226.004-T`) |

## Implementation Units

### Unit 1 (`226.001-T`): Scoped `ServeMCP` Cancellation, Active-Handler Completion Semantics, and OS-Locked Process Lifecycle Telemetry in `internal/ops` (`F6`, `NB-A1`)

* **Source Stash IDs**: `7618A953`, `FD41A6DA`
* **Size / Complexity**: `M` / `medium` (~1.5 hours; 3 files)
* **Harness Surface**: `harness-surface:harness-architect`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: None
* **Files Affected** (3 files):
  * `internal/ops/mcp.go`
  * `internal/ops/lifecycle.go` (new)
  * `internal/ops/mcp_test.go`
* **Changes Required**:
  1. **`internal/ops/mcp.go` (`F6`)**:
     - Run `bufio.Scanner` in a dedicated reader goroutine communicating via `frames := make(chan scanResult, 1)` and `scannerDone := make(chan struct{})` (`defer close(scannerDone)`).
     - **Scoped Reader Cancellation Contract**: When `ctx.Done()` fires while `ServeMCP` is waiting between frames, if `in` implements `io.Closer` (such as `*os.File` pipes in subprocesses or `*io.PipeReader`), `ServeMCP` calls `_ = closer.Close()` to unblock the pending `Read` and waits up to `100ms` on `scannerDone` so the reader goroutine exits without leaking. Document explicitly that for non-closable `io.Reader` implementations, the caller owns unblocking `Read`.
     - **In-Flight Handler Cancellation Semantics**: While `handleFrame(ctx, reg, line)` is executing, `ctx` is passed directly into `handleFrame`. If `ctx.Done()` fires during `handleFrame`, `ServeMCP` waits for the active `handleFrame` call to return, writes its response if `out` is still writable, and immediately exits the frame loop before reading or dispatching any subsequent frame. Expose a helper or callback so `runMCP` can distinguish `"context_canceled_idle"` from `"context_canceled_in_flight"`.
  2. **`internal/ops/lifecycle.go` (`NB-A1`)**:
     - Define `LifecycleSchemaVersion = "1.0.0"` and `ProcessLifecycleEvent` (`SchemaVersion`, `PID`, `ParentPID`, `Role`, `CanonicalWorkspace`, `BinaryPath`, `Version`, `TransportOwner`, `LaunchReason`, `Attempt`, `Event` in `"start"|"exit"`, `ExitCode`, `ShutdownOutcome` in `"running"|"eof"|"context_canceled_idle"|"context_canceled_in_flight"|"idle_timeout"|"parse_error"|"write_error"|"startup_rejected"`, `StartedAtUTC`, `ExitedAtUTC`), plus `ValidateProcessLifecycleEvent(ev ProcessLifecycleEvent) error` (refusing unknown or missing `schema_version` or invalid enum fields).
     - Implement `RecordProcessLifecycleEvent(workspace string, ev ProcessLifecycleEvent) error`:
       * Resolve `workspace` via `filepath.EvalSymlinks` and `filepath.Abs`. If `<workspace>/.gsd` does not exist, return `nil` (clean no-op for non-GSD directories); if `.gsd`, `.gsd/runtime`, or `process-lifecycle.jsonl` is a symlink or reparse point (`os.Lstat`), return a typed containment error.
       * Acquire OS lock `<workspace>/.gsd/runtime/.process-lifecycle.lock` via `acquireOSLockFile` (with bounded retry for concurrent writers) before appending or rotating.
       * Under lock, if `process-lifecycle.jsonl` size + new record exceeds `DefaultMaxLifecycleLogBytes` (`1 << 20`, 1 MiB), rotate `process-lifecycle.jsonl` to `process-lifecycle.jsonl.1` atomically and sync the directory (`SyncDirectoryDurable`), then append the JSONL line with `0o600` permissions and `f.Sync()`.
       * Never serialize raw `os.Args` or environment variables.
  3. **`internal/ops/mcp_test.go`**:
     - Add `TestServeMCPContextCancellationAndActiveHandler` (testing both idle pipe cancellation with `scannerDone` verification and mid-handler `ctx` cancellation while a slow registered test operation is in flight, verifying the active handler finishes and a queued second frame is not dispatched) and `TestRecordProcessLifecycleConcurrencyRotationAndContainment` (testing 8 concurrent goroutines appending across the rotation threshold with zero corrupted JSONL lines, `schema_version` validation, and symlink refusal).

### Unit 2 (`226.002-T`): Signal-Aware `runMCP`, Active-Handler-Safe Idle Timer, Visible Telemetry Warnings, and Real Subprocess Lifecycle Verification in `internal/cli` (`F6`, `NB-A1`)

* **Source Stash IDs**: `7618A953`, `FD41A6DA`
* **Size / Complexity**: `M` / `medium` (~1.25 hours; 2 files)
* **Harness Surface**: `harness-surface:harness-architect`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Unit 1 (`226.001-T`)
* **Files Affected** (2 files):
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
* **Changes Required**:
  1. **`internal/cli/cli.go` (`F6`, `NB-A1`)**:
     - Update `runMCP` to parse optional `--idle-timeout <duration>` or `GSD_MCP_IDLE_TIMEOUT` (default `0` = disabled; when non-empty/non-zero, must be a valid finite duration in `[100ms, 24h]`, else exit `2` with usage error on `stderr`).
     - Wrap the `ServeMCP` context with `signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)`.
     - **Active-Handler-Safe Idle Timer**: Implement an activity tracker hooked into `ServeMCP` frame boundaries (`OnFrameStart`, `OnFrameComplete`): when `--idle-timeout` is enabled, the timer runs **only while no request handler is in flight**; `OnFrameStart` stops/pauses the idle timer when a frame enters `handleFrame`, and `OnFrameComplete` resets and restarts the timer after the outbound response is written. Thus a long-running tool call is never killed as "idle".
     - Record `"start"` and `"exit"` `ops.ProcessLifecycleEvent` records; if `ops.RecordProcessLifecycleEvent` returns an error, emit `[WARN] gsd mcp: lifecycle telemetry: <err>` to `stderr` rather than silently discarding it.
  2. **`internal/cli/cli_test.go`**:
     - Add `TestRunMCPSubprocessLifecycleAndActiveHandlerIdleImmunity`:
       * Spawns a **real `gsd` child subprocess** (`exec.Command` running the test binary in `gsd mcp` mode over real OS pipes `cmd.StdinPipe()` / `cmd.StdoutPipe()`) on Windows/Linux, verifying `initialize` -> `tools/list` -> stdin `Close()` exits `0` cleanly and writes valid `"start"` and `"exit"` (`shutdown_outcome: "eof"`) records in `.gsd/runtime/process-lifecycle.jsonl`.
       * Verifies active-handler immunity: with `--idle-timeout 120ms`, a handler taking `250ms` completes and returns its JSON-RPC response without being killed, after which `120ms` of true post-response silence triggers clean `"idle_timeout"` shutdown.
       * Verifies invalid `--idle-timeout -5s` or `--idle-timeout bogus` fails closed with exit code `2`.

### Unit 3 (`226.003-T` — Precursor Spike/RCA): Bounded Read-Only Direct-Binary `kbdb serve --read-only` & Supported-Client Conformance/RCA Precursor (`6B23AD1F`, `7618A953`, `F4`, `F5`, `F8`)

* **Source Stash IDs**: `6B23AD1F`, `7618A953`
* **Size / Complexity**: `M` / `medium` (~1.25 hours; 2 files)
* **Harness Surface**: `harness-surface:none`
* **Execution Posture**: `spike` / `investigate-first` (prerequisite gate for Unit 4 / `226.005-T`)
* **Dependencies**: None (blocks `226.005-T`)
* **Files Affected** (2 files):
  * `internal/cli/kbdb_direct_mcp_test.go` (new)
  * `docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md` (new RCA & conformance evidence artifact)
* **Changes Required**:
  1. **`internal/cli/kbdb_direct_mcp_test.go` (`F4`, `F5`)**:
     - Implement reusable conformance runner `RunKBDBDirectStdioConformance(ctx, kbdbBinPath, workspaceDir)` and `TestKBDBDirectMCPStdioConformance`:
       * **Tier A — Normative MCP `2024-11-05` Standard Handshake & Lifecycle Conformance (Mandatory Gate)**:
         1. Send `initialize` request (`id: 1`), await valid JSON-RPC `initialize` response before sending `notifications/initialized`, then call `tools/list` (`id: 2`) and read-only `get_status` (`id: 3`), verifying `--read-only` mode and workspace binding.
         2. Close child stdin (`EOF`) and verify the native `kbdb` process exits within `<= 2.0s` with zero orphaned descendants.
         3. Execute 3 sequential connect -> handshake -> EOF cycles and 2 concurrent client sessions, verifying process counts plateau at `1` per active session and return to `0` on EOF.
       * **Tier B — Early-Message Robustness & Supported-Client Observation (`F5`)**:
         1. Test pipelined `initialize` (`id: 1`) + immediate `notifications/initialized` + `tools/list` (`id: 2`) written before reading stdout.
         2. Record whether Tier B-1 succeeds or fails as a separate diagnostic field (`early_message_pipelining_supported: true|false`) without conflating it with Tier A normative compliance.
       * Keep a separate unit test `TestMCPStdioConformanceRunnerWithMockServer` for testing the runner's own framing/timeout logic in CI, while `TestKBDBDirectMCPStdioConformance` requires the real `kbdb` binary when `GSD_REQUIRE_REAL_KBDB=1` (failing closed with `KBDB_BINARY_UNAVAILABLE` if absent).
  2. **`docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md` (`F4`, `F5`)**:
     - Execute the real-binary probe (`GSD_REQUIRE_REAL_KBDB=1`) against `<workspace>/.kbdb/bin/kbdb(.exe)` (or `PATH` `kbdb`) and supported MCP client (`copilot --version`) and record:
       * Exact `kbdb` binary path, SHA-256, and `--version` output; MCP client identity and version; OS/transport.
       * Tier A results (standard handshake, `--read-only` tool list, stdin EOF exit latency, 3x sequential / 2x concurrent reconnect process-count plateau).
       * Tier B results (early-message pipelining behavior and actual supported MCP client handshake behavior).
       * **Mandatory Disposition Verdict**:
         - `DIRECT_NATIVE_READY`: Real `kbdb` binary is present, Tier A passes, and supported MCP client handshake succeeds (either because Tier B-1 passes or because the supported client follows standard Tier A ordering). Unblocks `Unit 4` (`226.005-T`).
         - `BLOCKED_EXTERNAL_KBDB_DEFECT` / `BLOCKED_EXTERNAL_CLIENT_DEFECT` / `BLOCKED_HOST_PREREQUISITE_MISSING`: Real `kbdb` is absent on the host, or Tier A / supported-client direct launch fails. Records the exact owner (`kbdb` vs. MCP client), reproduction trace, and required fixed version in `6B23AD1F`, and halts by calling `backlogit_return_blocked` on `226.003-T` so `226.005-T` cannot be claimed or executed.

### Unit 4 (`226.005-T` — Direct Cutover): `.mcp.json` & `scripts/convert-to-kbdb.ps1` Direct Native `kbdb serve --read-only` Cutover and `scripts/graphtor-mcp-shim.cjs` Removal (`6B23AD1F`, `F4`, `F8`)

* **Source Stash IDs**: `6B23AD1F`, `7618A953`
* **Size / Complexity**: `S` / `low` (~45 minutes; 5 tightly coupled config/script/test files)
* **Harness Surface**: `harness-surface:none`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Unit 3 (`226.003-T` — must have recorded `DIRECT_NATIVE_READY`)
* **Files Affected** (5 files):
  * `.mcp.json`
  * `scripts/convert-to-kbdb.ps1`
  * `scripts/graphtor-mcp-shim.cjs` (removed)
  * `internal/verifyworkspace/kbdb_conversion_test.go`
  * `internal/startupscript/mcp_runtime_test.go`
* **Changes Required**:
  1. **`.mcp.json`**:
     - Cut `mcpServers.kbdb` over from `"command": ".\\.bin\\bun.exe", "args": ["--no-install", "scripts\\graphtor-mcp-shim.cjs", ".\\.bin\\kbdb.exe", "serve", "--read-only"]` (or `"command": "bun"`) to direct native workspace-local launch:
       ```json
       "kbdb": {
         "type": "stdio",
         "command": ".\\.bin\\kbdb.exe",
         "args": ["serve", "--read-only"],
         "x-kbdb-managed": true,
         "tools": ["*"]
       }
       ```
  2. **`scripts/convert-to-kbdb.ps1` and `scripts/graphtor-mcp-shim.cjs`**:
     - Update `scripts/convert-to-kbdb.ps1` Step 4 (`Update MCP client configuration files`) so any legacy `.mcp.json` entry using `"command": "bun"` (or `".\\.bin\\bun.exe"`) with `"scripts/graphtor-mcp-shim.cjs"` wrapping `graphtor-docs` or `kbdb` is rewritten to direct `kbdb` (`"serve", "--read-only"`).
     - Remove `scripts/graphtor-mcp-shim.cjs`.
  3. **`internal/verifyworkspace/kbdb_conversion_test.go` and `internal/startupscript/mcp_runtime_test.go`**:
     - Update `TestMCPJsonKBDBReadOnlyShimPosture` (renamed/aliased to `TestMCPJsonKBDBDirectReadOnlyPosture`), `TestConvertToKBDBScriptContainmentAndConversions` (`mcp_read_only_and_root_command`), and `TestWorkspaceMCPLocalExecutables` to assert direct `kbdb` (`".\\.bin\\kbdb.exe"` in workspace `.mcp.json`, `"kbdb"` in generic converted configs) with `"args": ["serve", "--read-only"]` and zero `scripts/graphtor-mcp-shim.cjs` references, and verify `scripts/graphtor-mcp-shim.cjs` does not exist on disk.

### Unit 5 (`226.004-T`): Unconditional `ENGRAM_WORKSPACE` & `.gsd` / `.kbdb/bin` `PATH` Anchoring in Startup Scripts (`start.ps1`, `start.sh`, Templates) and `docs/capability-packs.md` / `.gitignore` / Manifest Alignment (`7618A953`, `FD41A6DA`, `6B23AD1F`, `F8`, `NB-A1`)

* **Source Stash IDs**: `7618A953`, `FD41A6DA`, `6B23AD1F`
* **Size / Complexity**: `M` / `low` (~1.25 hours; 8 files — atomic template/mirror/manifest parity unit)
* **Harness Surface**: `harness-surface:none`
* **Execution Posture**: `test-first` (`saw_red` -> `green_after_red`)
* **Dependencies**: Units 1 (`226.001-T`), 2 (`226.002-T`), 4 (`226.005-T`)
* **Files Affected** (8 files — justified atomic template/mirror/manifest set per `F8`: modifying `start.ps1.tmpl` and `start.sh.tmpl` requires simultaneously updating their installed mirrors `start.ps1` and `start.sh` and their checksums in `.gsd/harness-manifest.yaml` so `gsd verify-workspace` passes with 0 drift):
  * `start.ps1`
  * `templates/scripts/start.ps1.tmpl`
  * `start.sh`
  * `templates/scripts/start.sh.tmpl`
  * `docs/capability-packs.md`
  * `.gitignore`
  * `.gsd/harness-manifest.yaml`
  * `internal/verifyworkspace/contracts_test.go`
* **Changes Required**:
  1. **`start.ps1` and `templates/scripts/start.ps1.tmpl`**:
     - Preserve the workspace-local `.bin` PATH prefix (`$workspaceBinDirectory`), `BUN_INSTALL` / `BUN_INSTALL_CACHE_DIR` / `TEMP` / `TMP` / `TMPDIR` settings, and `.bin` / `tools\mcp\node_modules` preflight checks in `start.ps1` (verified by `internal/startupscript/start_ps1_test.go`), and prepend `Join-Path $PSScriptRoot ".gsd"`, `Join-Path $PSScriptRoot ".kbdb\bin"`, and `$PSScriptRoot` to `$env:PATH` when not already present so workspace-local `.gsd/gsd.exe` and `.kbdb/bin/kbdb.exe` are resolved alongside `.bin`.
     - Immediately after setting `$env:COPILOT_HOME` and `$env:ENGRAM_DATA_DIR`, unconditionally set `$env:ENGRAM_WORKSPACE = $PSScriptRoot` (citing the `129-S` env-precedence rule).
     - Update the `kbdb` sync comment in `start.ps1` to refer to `.mcp.json`'s direct `kbdb serve --read-only` launch rather than `scripts/graphtor-mcp-shim.cjs`.
  2. **`start.sh` and `templates/scripts/start.sh.tmpl`**:
     - Prepend `$script_dir/.gsd`, `$script_dir/.kbdb/bin`, and `$script_dir` to `PATH`.
     - Unconditionally `export ENGRAM_WORKSPACE="$script_dir"` alongside `COPILOT_HOME` and `ENGRAM_DATA_DIR`.
  3. **`docs/capability-packs.md` and `.gitignore`**:
     - Update `docs/capability-packs.md` (line 529) to state that `.mcp.json` runs `kbdb serve --read-only` directly over stdio (removing the stale `bun scripts/graphtor-mcp-shim.cjs` description).
     - Add `.gsd/runtime/` under the `.gsd/` ignored runtime state block in `.gitignore`.
  4. **`.gsd/harness-manifest.yaml` and `internal/verifyworkspace/contracts_test.go` (Cross-Track Coordination Note `NB-A1`)**:
     - Update the LF-normalized SHA-256 checksums for `start.ps1` and `start.sh` in `.gsd/harness-manifest.yaml`.
     - Add `TestStartupScriptsAnchorEngramWorkspaceAndGSDPath` in `internal/verifyworkspace/contracts_test.go` asserting that `start.ps1(.tmpl)` and `start.sh(.tmpl)` force-set `ENGRAM_WORKSPACE`, prepend `.gsd` and `.kbdb/bin` to `PATH`, contain no `graphtor-mcp-shim.cjs` references, and pass `gsd verify-workspace` with 0 blockers.
     - **Cross-Track Shared-File Coordination (`233-S` -> `234-S`)**: Shipment `233-S` ships before `234-S` (`234-S` has an explicit `blocks` dependency on `233-S`). When `234-S` (`227.004-T` / `227.005-T`) later edits `.gitignore`, `.gsd/harness-manifest.yaml`, and `internal/verifyworkspace/contracts_test.go`, it branches from merged `233-S` on `main`, reads the current committed files, and preserves `233-S`'s `.gsd/runtime/` ignore rule, `start.ps1`/`start.sh` manifest checksums, and `TestStartupScriptsAnchorEngramWorkspaceAndGSDPath`.

## Dependency Graph

```text
Unit 1 (226.001-T: internal/ops MCP & OS-locked lifecycle log) ──► Unit 2 (226.002-T: internal/cli runMCP & subprocess/idle tests) ──┐
                                                                                                                                      ├──► Unit 5 (226.004-T: start.ps1/sh + templates + docs + .gitignore + manifest)
Unit 3 (226.003-T: real-binary/client kbdb RCA & conformance precursor) ──► Unit 4 (226.005-T: .mcp.json/convert-to-kbdb cutover) ────┘
```

## Decisions and Rationale

* **Client-Owned Stdio `gsd mcp` with Bounded Cancellation (`D1`, `D2`)**: Preserves `.mcp.json` and `gsd op allowlist` parity while ensuring `ServeMCP` never hangs on an orphaned pipe or signal.
* **Direct Native `kbdb serve --read-only` Integration & Two-Branch Source-Ownership Gate (`D3`, `6B23AD1F`, superseding Revision 1)**: Eliminates the `bun -> scripts/graphtor-mcp-shim.cjs` bandaid relay. Rather than assuming the historical `graphtor-docs` ordering bug still exists or silently deleting the relay without verification, `Unit 3` (`226.003-T`) runs direct native stdio conformance checks (`TestKBDBDirectMCPStdioConformance`) first and blocks with explicit upstream owner attribution if a real server/client defect reproduces.
* **Force-Anchored `ENGRAM_WORKSPACE` & Workspace `.gsd` / `.kbdb/bin` `PATH` (`D4`)**: Matches `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md` ("Post-Closure Correction") so an inherited `ENGRAM_WORKSPACE` never binds Engram to a foreign repo, and ensures bare `"command": "kbdb"` in `.mcp.json` finds workspace-local `.kbdb/bin/kbdb(.exe)`.

## Risks and Caveats

* **Potential Upstream `kbdb` or MCP Client Defect Reproduction**: If `TestKBDBDirectMCPStdioConformance` against the installed `kbdb(.exe)` binary reproduces a pipelined `initialize` ordering hang or an EOF leak, `226.003-T` must halt fail-closed, record the reproduction and owner (`kbdb` vs. client) in `6B23AD1F`, and return `226.003-T` blocked (`backlogit_return_blocked`) on the upstream source fix — never re-introducing a script relay or claiming a GSD fix for an external repository.
* **Goroutine Leak in `ServeMCP` Unit Tests**: `ServeMCP` tests use `io.Pipe` (whose `Close()` immediately unblocks `Read`), and `runMCP` closes `stdin` if it implements `io.Closer` on context cancellation.
* **Template/Mirror Checksum Drift**: Editing `start.ps1(.tmpl)` and `start.sh(.tmpl)` requires refreshing `.gsd/harness-manifest.yaml` checksums in Unit 4 and verifying with `gsd verify-workspace --workspace . --json`.

## Plan Hardening Signals

* **public API, schema, or contract change**: **Present** — formalizes the stateless CLI + bounded `gsd mcp` runtime contract, introduces `.gsd/runtime/process-lifecycle.jsonl` (`schema_version: "1.0.0"`), and switches `.mcp.json` `kbdb` from the Bun/Node shim to direct `kbdb serve --read-only`.
* **security, auth, permission, or compliance-sensitive behavior**: **Present** — process-lifecycle telemetry must never log raw argv or environment secrets, and must refuse symlink/reparse targets inside `.gsd/runtime/`.
* **migration, backfill, destructive data/config action, or irreversible step**: **Present** — retires `scripts/graphtor-mcp-shim.cjs` and updates `scripts/convert-to-kbdb.ps1` and `.mcp.json`.
* **external integration, operator checkpoint, or external dependency**: **Present** — direct native `kbdb(.exe) serve --read-only` integration and `engram` workspace binding in startup scripts, with a fail-closed external-owner escalation gate if `kbdb` fails direct conformance.
* **high runtime, rollout, or rollback risk**: **Present** — modifies `ServeMCP` frame loop, `.mcp.json` `kbdb` launch, and startup scripts.

`Requires plan hardening: yes`

## Runtime Verification and Closure

* **Affected Runtime Surfaces**: `gsd mcp` CLI/stdio surface (`internal/cli/cli.go`, `internal/ops/mcp.go`), `.mcp.json` direct `kbdb serve --read-only` launch, `scripts/convert-to-kbdb.ps1`, and startup launchers (`start.ps1`, `start.sh`).
* **Runtime Verification Probes**:
  1. `go build -o gsd.exe ./cmd/gsd` and `./gsd.exe --help` (exit `0`).
  2. `go test -count=1 ./internal/ops ./internal/cli ./internal/verifyworkspace` (all green, including `TestKBDBDirectMCPStdioConformance` and `TestMCPJsonKBDBDirectReadOnlyPosture`).
  3. Finite real-binary `./gsd.exe mcp` initialize + EOF probe (exits `0` in `< 0.2s` and writes redacted `.gsd/runtime/process-lifecycle.jsonl`).
  4. Direct native `kbdb serve --read-only` stdio initialize + `notifications/initialized` + `tools/list` + EOF probe (exits `0` within bounded deadline with no `bun` or `graphtor-mcp-shim.cjs` process).
  5. `./gsd.exe verify-workspace --workspace . --json` (exit `0`, `0` blockers, `0` warnings).
* **Operational Closure Artifact**: `docs/closure/233-S-226-F-post-merge-closure.md` with monitoring checklist (`gsd mcp` exit behavior, direct `kbdb serve --read-only` handshake/EOF behavior, `.gsd/runtime/process-lifecycle.jsonl` redaction/rotation, `engram workspace-status` binding), rollback trigger (any MCP handshake regression or startup script failure), and rollback procedure (`git revert -m 1 <merge_sha>`).

## Plan Hardening

### 1. Risk Triggers and Protected Invariants

* **Triggers**: Modification of `ops.ServeMCP` frame loop, addition of `.gsd/runtime/process-lifecycle.jsonl` telemetry, removal of `scripts/graphtor-mcp-shim.cjs` in favor of direct `kbdb serve --read-only` in `.mcp.json`, and environment variable / `PATH` updates in `start.ps1(.tmpl)` / `start.sh(.tmpl)`.
* **Protected Invariants**:
  1. **Zero Script Relays for Native `kbdb` (`6B23AD1F`)**: `.mcp.json` launches `kbdb serve --read-only` directly without `bun` or `scripts/graphtor-mcp-shim.cjs`; no replacement wrapper or relay is introduced.
  2. **Honest Source-Ownership Attribution (`6B23AD1F`)**: Removing the relay is gated on `TestKBDBDirectMCPStdioConformance` passing; if an upstream `kbdb` or MCP-client defect reproduces, `226.003-T` halts fail-closed and blocks on the external owner rather than fabricating a local workaround or claiming a GSD fix for another repo.
  3. **Zero Secret / Argv Leakage**: `ProcessLifecycleEvent` never serializes raw `os.Args` or environment variables; only fixed role tokens, PIDs, canonical workspace path, binary path, version, and exit/shutdown status are persisted.
  4. **Workspace & Link Containment (Principle IV)**: `RecordProcessLifecycleEvent` refuses to write if `<workspace>/.gsd`, `<workspace>/.gsd/runtime`, or `process-lifecycle.jsonl` is a symlink or reparse point, and is a clean no-op when `<workspace>/.gsd` does not exist.
  5. **Allowlist & Protocol Parity (P-001 / D1)**: `gsd op allowlist` and `.mcp.json` `mcpServers.gsd.tools` remain untouched and identical (`checkpoint_scan`, `review_record-result`, `review_recover-recording`).
  6. **Detached Supervisor Preservation**: `internal/shipmentclose/supervisor.go` detached `cascade-close` worker is untouched and never blocked by `runMCP`.

### 2. Reinforced Instructions and Learnings Consulted

* `.github/instructions/constitution.instructions.md` (Principles I, II, III, IV, V)
* `.github/instructions/strict-safety.instructions.md` (`ProposedAction` / `ActionRisk` / `ActionResult` classification)
* `.github/instructions/kbdb.instructions.md` (`kbdb` server lifecycle and `.kbdb/bin/kbdb.exe` resolution)
* `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md` (`ENGRAM_WORKSPACE` env precedence over CWD; redaction discipline)
* `docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md` (`Lstat` symlink/reparse refusal on runtime files)
* `docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md` (RCA baseline)

### 3. Risky Actions Classification (`strict-safety`)

| ID | `ProposedAction` Summary | `targets` | `change_kind` | `ActionRisk` | `approval_required` | `rollback` | `ActionResult` |
|---|---|---|---|---|---|---|---|
| `PA-A1` | Make `ops.ServeMCP` cancellation-aware (scoped `io.Closer` unblocking + `scannerDone` barrier + in-flight `handleFrame` completion) and write OS-locked, `schema_version: "1.0.0"`-validated `.gsd/runtime/process-lifecycle.jsonl` records with 1 MiB atomic rotation | `internal/ops/mcp.go`, `internal/ops/lifecycle.go`, `internal/ops/mcp_test.go` | local edit (runtime/MCP) | `moderate` | `false` (non-destructive, scoped to `.gsd/runtime/`) | `git revert <unit-1-commit>` | `planned` |
| `PA-A2` | Wire `signal.NotifyContext`, active-handler-paused `--idle-timeout` / `GSD_MCP_IDLE_TIMEOUT`, and visible `[WARN]` telemetry error logging into `runMCP` with real subprocess `os.Pipe` lifecycle tests | `internal/cli/cli.go`, `internal/cli/cli_test.go` | local edit (CLI/MCP) | `moderate` | `false` | `git revert <unit-2-commit>` | `planned` |
| `PA-A3a` | Execute bounded read-only real-binary (`kbdb serve --read-only`) & supported-client RCA/conformance precursor (`226.003-T`), separating Tier A standard handshake from Tier B early-message robustness and blocking `226.005-T` if real `kbdb` is absent or an upstream defect reproduces | `internal/cli/kbdb_direct_mcp_test.go`, `docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md` | read-only conformance probe & spike record | `moderate` | `false` | `git revert <unit-3-commit>` | `planned` |
| `PA-A3b` | Gated on `226.003-T` (`DIRECT_NATIVE_READY`), switch `.mcp.json` and `scripts/convert-to-kbdb.ps1` to direct `kbdb serve --read-only`, update `kbdb_conversion_test.go`, and remove `scripts/graphtor-mcp-shim.cjs` (`226.005-T`) | `.mcp.json`, `scripts/convert-to-kbdb.ps1`, `scripts/graphtor-mcp-shim.cjs`, `internal/verifyworkspace/kbdb_conversion_test.go` | config & script removal (gated by `226.003-T` conformance) | `high` | `false` (explicitly directed by operator ruling `6B23AD1F`; gated on `226.003-T` `DIRECT_NATIVE_READY`) | `git revert <unit-4-commit>` | `planned` |
| `PA-A4` | Unconditionally export `ENGRAM_WORKSPACE`, prepend `.gsd` and `.kbdb/bin` to `PATH` in `start.ps1(.tmpl)` and `start.sh(.tmpl)`, update `docs/capability-packs.md`, `.gitignore`, and `.gsd/harness-manifest.yaml` (`226.004-T`) | `start.ps1`, `start.sh`, `templates/scripts/start.ps1.tmpl`, `templates/scripts/start.sh.tmpl`, `docs/capability-packs.md`, `.gitignore`, `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/contracts_test.go` | config/template/doc change | `moderate` | `false` | `git revert <unit-5-commit>` | `planned` |

### 4. Review-Gate Capability Risks and Markers

* `plan-review` must record its Attempt 3 verdict for `plan_revision: 3` atomically via `gsd-review_record-result` (`RecordReviewResult`) into `docs/reviews/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review.md` (preserving Attempts 1 and 2 byte-for-byte in the roster) and update `## Plan Review` with literal `dispatch_mode:` and `decision:` markers matching the manifest.
* Shipment `233-S` and Task `226.003-T` were released from hold (`hold:6b23ad1f` / `on-hold`) on `2026-11-10` under operator Option A following completion of `236-S` (`DEF97955`).

## Plan Review

```text
dispatch_mode: single-agent-declared-degradation
decision: PASS
```

* **Manifest Authority**: `docs/reviews/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review.md` (`latest_attempt: 3`, `plan_revision: 3`, `verdict: PASS`)
* **Immutable Review Artifacts**:
  * Attempt 1 (`plan_revision: 1`, `verdict: PASS`): `docs/reviews/review-history/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review-attempt-01.md`
  * Attempt 2 (`plan_revision: 2`, `verdict: PASS`): `docs/reviews/review-history/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review-attempt-02.md`
  * Attempt 3 (`plan_revision: 3`, `verdict: PASS`): `docs/reviews/review-history/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan-review-attempt-03.md`
* **Hardening Requirement (P-006)**: Required (`Requires plan hardening: yes`) and satisfied (`## Plan Hardening` updated for Revision 3 with `PA-A1..PA-A4` `strict-safety` classifications).
* **Persona Coverage (Attempt 3 — Declared Single-Agent Rubric Pass)**: All 7 selected personas covered inline (`Constitution Reviewer`, `Python / Go Reviewer`, `Scope Boundary Auditor`, `Learnings Researcher`, `Architecture Strategist`, `Agent-Native Parity Reviewer`, `Security Lens Reviewer`) — 0 P0, 0 P1, 0 P2, 0 P3 (resolving rubber-duck findings `F4`, `F5`, `F6`, `F8`, `NB-A1`).
* **Gate Admission**: `HARVEST_ADMITTED` (`verdict: PASS` at `plan_revision: 3`).


