---
title: "Deliberation: Track A — Stateless One-and-Done CLI Contract, Bounded MCP Lifetimes, Direct Native KBDB MCP Integration, Canonical Workspace Env Binding, and Process Lifecycle Telemetry"
description: "Stage deliberation and grill-me crystallized intent for stash entries 7618A953, FD41A6DA, and 6B23AD1F into Capability Track A (226-F / 233-S)"
doc_type: decision
source: docs/decisions/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-deliberation.md
date: 2026-11-01
status: decided
agent: stage
topic: "Stateless one-and-done GSD runtime contract, bounded MCP shutdown, direct native kbdb serve --read-only integration replacing scripts/graphtor-mcp-shim.cjs, canonical workspace environment binding, and workspace-local process lifecycle telemetry"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
linked_artifacts:
  - "docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md"
  - "docs/plans/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan.md"
stash_entries:
  - "7618A953"
  - "FD41A6DA"
  - "6B23AD1F"
requires_plan_hardening: "yes"
tags:
  - "process-lifecycle"
  - "stateless-runtime"
  - "mcp"
  - "kbdb"
  - "engram-workspace"
  - "windows"
---

# Deliberation: Track A — Stateless One-and-Done CLI Contract, Bounded MCP Lifetimes, Direct Native KBDB MCP Integration, Canonical Workspace Env Binding, and Process Lifecycle Telemetry

## 1. Grill-Me Crystallized Intent Block (`GRILL_ME_INTENT_CRYSTALLIZED`)

* **Skill**: `grill-me` (Phase 0 / Movement 1 GROUND -> Movement 3 CRYSTALLIZE, updated for explicit operator ruling `6B23AD1F` and independent rubber-duck review findings `F4`, `F5`, `F6`, `F8`)
* **Mode**: `interactive` / `operator_ruling_applied` (initial `dark_factory_assumed` Revision 1 refactored in Revision 2 per explicit operator ruling `6B23AD1F` and refined in Revision 3 per operator-authorized rubber-duck findings `F4`, `F5`, `F6`, `F8`)

### 1.1 Intent Summary

* **Outcome**: Establish and enforce a deterministic, stateless one-and-done runtime contract for `gsd` CLI invocations with zero implicit permanent daemons, bounded shutdown deadlines and active-handler-aware idle/cancellation semantics for session-owned `gsd mcp` stdio processes (`F6`), **direct workspace-resolved native `kbdb(.exe) serve --read-only` MCP integration** split into an explicit **read-only real-binary + supported-client RCA/conformance precursor (`226.003-T`)** followed by **GSD `.mcp.json` / `convert-to-kbdb.ps1` cutover and `scripts/graphtor-mcp-shim.cjs` removal (`226.005-T`)** (`F4`, `F5`, `F8`), unconditional `ENGRAM_WORKSPACE` canonical workspace binding and `.gsd` + `.kbdb/bin` `PATH` priority in `start.ps1(.tmpl)` and `start.sh(.tmpl)` (`226.004-T`), and concurrent-safe, redacted, workspace-contained process-lifecycle telemetry under `<workspace>/.gsd/runtime/` so future process-accumulation incidents are reconstructible without inspecting foreign workspaces or persisting raw command lines/secrets.
* **Boundaries**:
  * **In Scope**:
    1. `internal/ops/mcp.go`, `internal/ops/lifecycle.go`, and `internal/cli/cli.go` (`F6` + non-blocking lifecycle notes):
       * Wire OS signal/cancellation context (`os.Interrupt`, `syscall.SIGTERM`) and scope reader-unblocking semantics explicitly: when `in` implements `io.Closer` (`*os.File` pipes in subprocesses or `*io.PipeReader`), `ServeMCP` closes `in` on `ctx.Done()` and waits on a scanner-goroutine exit barrier (`done chan struct{}`) within a bounded window (`100ms`); when `ctx.Done()` fires while `handleFrame(ctx, reg, line)` is actively executing, `ctx` cancellation propagates to the active handler, `ServeMCP` waits for the active handler to finish, dispatches no subsequent frame, and records `"context_canceled_in_flight"` vs. `"context_canceled_idle"`.
       * Ensure `--idle-timeout` / `GSD_MCP_IDLE_TIMEOUT` (default `0` disabled; when enabled, validated as a finite duration in `[100ms, 24h]`) is **paused while any request handler is in flight** and reset on both inbound frame receipt and outbound response completion so active tool calls are never killed as "idle".
       * Serialize concurrent writes and `1 MiB` rotation of `<workspace>/.gsd/runtime/process-lifecycle.jsonl` under `<workspace>/.gsd/runtime/.process-lifecycle.lock` (reusing `acquireOSLockFile` from `internal/ops/reviewlock_*.go` and `ops.AtomicWriteFile` / `SyncDirectoryDurable`), validate `schema_version == "1.0.0"`, and surface telemetry write errors as structured `[WARN]` diagnostics on `stderr` rather than silent failure.
    2. `internal/ops/` canonical workspace mutation ownership: ensure conflicting workspace mutations serialize per canonical workspace identity (`filepath.EvalSymlinks` + Windows case-folded volume/component comparison paired with exact canonical checks per `193-S` / `224-S` compound learnings) at the operation lock layer rather than a global `gsd.exe` process-name lock.
    3. **Explicit Split of `kbdb` Real-Binary/Client RCA Precursor (`226.003-T`) from Direct Native Cutover (`226.005-T`) (`6B23AD1F`, `F4`, `F5`, `F8`)**:
       * **Precursor Task (`226.003-T`, spike/RCA posture)**: Execute bounded read-only conformance and RCA against the **real `kbdb(.exe)` binary** (`<workspace>/.kbdb/bin/kbdb(.exe)` or `PATH` `kbdb`) and supported MCP client behavior, recording `kbdb` version/path/SHA-256, client identity/version, OS/transport, and observed results in `docs/decisions/2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md` and `internal/cli/kbdb_direct_mcp_test.go`. Separate **Tier A (Normative MCP `2024-11-05` Standard Handshake: `initialize` -> response -> `notifications/initialized` -> `tools/list` / `get_status` -> EOF shutdown + reconnect plateau)** from **Tier B (Early-Message Robustness: pipelined `notifications/initialized` / `tools/list` before `initialize` response, compared against actual supported client behavior)** (`F5`). Missing real `kbdb` binary or unavailable host coverage yields `BLOCKED_HOST_PREREQUISITE_MISSING` (`backlogit_return_blocked`), never a synthetic skip treated as production readiness (`F4`).
       * **Cutover Task (`226.005-T`, blocked by `226.003-T`)**: Only after `226.003-T` records `DIRECT_NATIVE_READY`, update `.mcp.json` (`mcpServers.kbdb` -> `"command": "kbdb"`, `"args": ["serve", "--read-only"]`), `scripts/convert-to-kbdb.ps1`, and `internal/verifyworkspace/kbdb_conversion_test.go`, and remove `scripts/graphtor-mcp-shim.cjs`. If `226.003-T` establishes a real upstream `kbdb` or MCP-client defect (`BLOCKED_EXTERNAL_KBDB_DEFECT` or `BLOCKED_EXTERNAL_CLIENT_DEFECT`), `226.005-T` remains blocked via its explicit `blocks` edge on `226.003-T` until the responsible external component ships its fix.
    4. `start.ps1`, `start.sh`, `templates/scripts/start.ps1.tmpl`, `templates/scripts/start.sh.tmpl`, `docs/capability-packs.md`, and `.gitignore` (`226.004-T`, blocked by `226.001-T`, `226.002-T`, `226.005-T`): force-export `ENGRAM_WORKSPACE` anchored to the workspace root (`$PSScriptRoot` / `$script_dir`), prepend `<workspace>/.gsd`, `<workspace>/.kbdb/bin` (when present), and `<workspace>` on `PATH`, update `docs/capability-packs.md` and `start.ps1` comments to remove stale `scripts/graphtor-mcp-shim.cjs` references, and ensure `.gsd/runtime/` is gitignored.
  * **Out of Scope**:
    * Hardening, extending, or replacing `scripts/graphtor-mcp-shim.cjs` (explicitly rejected by operator ruling `6B23AD1F`).
    * Modifying `kbdb` source code outside this repository or claiming a GSD change repaired an external repository.
    * Fabricating a root cause for the historical >20 process accumulation that was cleared by operator mass termination prior to `docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md`.
    * Indiscriminate global executable-name locks (`gsd.exe` singleton across the OS) or killing foreign workspace processes.
    * Modifying detached `cascade-close` worker semantics (`internal/shipmentclose/supervisor.go`), which must remain an explicit, bounded, pair-locked supervisor.
    * Workspace-local `.bun` provisioning (`43C4AB20`), config-routing redesign (`179E121C`), TUI (`3D6FA629`), third-party runtime provisioner (`47971057`), or broad CLI epic (`62F0F6A8`).
* **Constraints**:
  * Preserve `.mcp.json` and `gsd op allowlist` parity (`checkpoint_scan`, `review_record-result`, `review_recover-recording`).
  * Preserve P-001, P-008, P-009, P-010, P-011, P-012, P-014, P-016, P-017, P-018, P-020, P-021, and Principle IV (CLI Workspace Containment).
  * Never persist raw argv or secret-bearing environment values in process-lifecycle records.

### 1.2 Settled Design-Tree Decisions (`D1..D6`)

| ID | Question | Decision | Source | Rationale |
|---|---|---|---|---|
| `D1` | How should the operator's "single instance for a workspace / stateless one-and-done" requirement (`FD41A6DA`) be reconciled with `gsd mcp` and detached `cascade-close`? | Enforce **stateless one-and-done execution** for all ordinary CLI commands (no implicit or permanent `gsd` daemon), retain **client-owned bounded stdio `gsd mcp`** with signal/EOF deadline shutdown, preserve **pair-locked detached `cascade-close` supervision**, and serialize conflicting workspace mutations by **canonical workspace lock ownership** rather than a global `gsd.exe` PID singleton. | `operator` + `repo-fact` | Verified in `docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md`: literal one-PID-per-workspace would break concurrent CLI invocations while an IDE/CLI holds `gsd mcp` open over stdio and would break `internal/shipmentclose/supervisor.go:45-66`. |
| `D2` | Should `gsd mcp` be removed in this shipment or retained as bounded client-owned stdio, and how must cancellation and idle timers behave (`F6`)? | Retain `gsd mcp` as client-owned stdio with `signal.NotifyContext`, scoped `io.Closer` pipe unblocking + scanner-goroutine exit barrier, active-handler cancellation propagation (`handleFrame`), and an optional `--idle-timeout` / `GSD_MCP_IDLE_TIMEOUT` (default `0` disabled) that is **paused while any request handler is in flight** and reset on both inbound frame receipt and outbound response completion. | `operator` + `repo-fact` | Prevents killing legitimate active tool executions (`F6`), avoids unverifiable cancellation promises on non-closable `io.Reader` mocks, and preserves `.mcp.json` / `gsd op allowlist` parity. |
| `D3` | How should the `kbdb` MCP integration and legacy `scripts/graphtor-mcp-shim.cjs` relay be handled (`6B23AD1F`, `F4`, `F5`, `F8`)? | **Split into a dedicated real-binary/client RCA & conformance precursor (`226.003-T`) blocking the GSD cutover task (`226.005-T`)**. `226.003-T` tests the **real `kbdb(.exe)` binary** and supported client behavior, separating **Tier A (normative MCP `2024-11-05` standard handshake: `initialize` -> response -> `notifications/initialized` -> requests -> EOF + reconnect plateau)** from **Tier B (premature pipelined messages before `initialize` response, evaluated against actual supported client behavior)** (`F5`). Missing real `kbdb` or unavailable host coverage yields `BLOCKED_HOST_PREREQUISITE_MISSING`, never a synthetic skip (`F4`). Only when `226.003-T` records `DIRECT_NATIVE_READY` does `226.005-T` cut over `.mcp.json`, `scripts/convert-to-kbdb.ps1`, and `kbdb_conversion_test.go` and remove `scripts/graphtor-mcp-shim.cjs`. | `operator` (`6B23AD1F`, `F4`, `F5`, `F8`) | Distinguishes unit-test protocol helpers from real production cutover readiness (`F4`), avoids convicting `kbdb` on synthetic premature pipelining alone (`F5`), and keeps tasks `<2h` (`F8`). |
| `D4` | How should `start.ps1(.tmpl)` and `start.sh(.tmpl)` prevent a stale inherited `ENGRAM_WORKSPACE` from binding Engram to a foreign checkout and resolve workspace-local `.gsd` and `.kbdb/bin` binaries? | Force-set `ENGRAM_WORKSPACE` to the canonical workspace root (`$PSScriptRoot` in PowerShell, `$script_dir` in Bash) unconditionally (overriding any ambient inherited value, matching the `129-S` post-closure rule) before running `engram` pre-warm or launching Copilot, and prepend `<workspace>/.gsd`, `<workspace>/.kbdb/bin` (when present), and `<workspace>` to `PATH`. | `repo-fact` + `operator` | Confirmed in `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md` ("Post-Closure Correction"): `ENGRAM_WORKSPACE` beats CWD in `engram`'s precedence rules; prepending `.kbdb/bin` lets direct `"command": "kbdb"` in `.mcp.json` resolve workspace-local `.kbdb/bin/kbdb(.exe)` without a wrapper script. |
| `D5` | Where and how should process-lifecycle diagnostic evidence (`7618A953`) be recorded safely under concurrent execution? | Append bounded, redacted JSONL records (`schema_version: "1.0.0"`, validated on read/write) to `<workspace>/.gsd/runtime/process-lifecycle.jsonl` serialized by OS lock `<workspace>/.gsd/runtime/.process-lifecycle.lock` (`acquireOSLockFile`) with atomic `1 MiB` rotation (`ops.AtomicWriteFile` / `SyncDirectoryDurable`) and explicit `[WARN]` stderr reporting on failure. | `operator` + `repo-fact` | Prevents interleaved JSONL writes or rotation races across concurrent CLI/MCP processes and ensures telemetry errors are visible on `stderr`. |
| `D6` | How should historical attribution of the >20 process incident and the `graphtor-mcp-shim.cjs` ordering comment be documented? | Document the >20 process incident as **unproven historical incident** (evidence destroyed by mass termination prior to spike `46bf4157b1001090efa6cd9b4f09e6d2eff35fb4`), and document the `graphtor-mcp-shim.cjs` `initialize`/`notifications/initialized` comment as **historical workaround rationale, not established proof of which current component (`kbdb` or MCP client) is defective today**. | `operator` (`7618A953`, `6B23AD1F`) | Prevents fabricating root causes or falsely attributing an unverified defect to `kbdb` or Copilot CLI without direct reproduction evidence. |

### 1.3 Domain Glossary

* **Stateless One-and-Done CLI**: Any ordinary `gsd <subcommand>` invocation executes synchronously in the caller's process and exits immediately with a deterministic exit code without spawning or leaving behind a background service.
* **Client-Owned Stdio MCP (`gsd mcp`)**: A per-client JSON-RPC 2.0 stdio server whose lifetime is strictly bounded by its client's stdin pipe and OS termination signals.
* **Direct Native `kbdb` MCP Integration (`6B23AD1F`)**: Launching `kbdb(.exe) serve --read-only` directly over stdio from `.mcp.json` without `bun` or `scripts/graphtor-mcp-shim.cjs`, verified against direct protocol ordering, EOF, and reconnect conformance checks.
* **Detached Cascade-Close Supervisor**: The single authorized background worker exception (`gsd shipment cascade-close --supervisor-run ...`), bounded by pair-scoped lock ownership, `authorize.json`/`ack.json`/`exit.json` handshake, and `--timeout`.
* **Canonical Workspace Identity**: The symlink-evaluated (`filepath.EvalSymlinks`), absolute workspace path used to scope locks, runtime telemetry, and sidecar environment bindings.

### 1.4 Runnable Objective Acceptance Checks (`AC1..AC5`)

| ID | Check / Command | `saw_red` (Before Implementation) | `green_after_red` (After Implementation) |
|---|---|---|---|
| `AC1` | `go test -v ./internal/ops -run TestServeMCPContextCancellationAndLifecycle` | Test fails because `ServeMCP` blocked on a stalled reader does not exit promptly on context cancellation and emits no lifecycle record. | `ServeMCP` returns within `<200ms` on context cancellation/EOF and writes a redacted start/exit record under `<workspace>/.gsd/runtime/process-lifecycle.jsonl`. |
| `AC2` | `go test -v ./internal/cli -run TestRunMCPBoundedShutdownAndTelemetry` | Test fails because `runMCP` passes `context.Background()` without signal/shutdown lifecycle instrumentation. | `runMCP` exits `0` on clean EOF, honors cancellation/idle timeout, and records redacted lifecycle telemetry inside `<workspace>/.gsd/runtime/`. |
| `AC3` | `go test -v ./internal/cli -run TestKBDBDirectMCPStdioConformance` and `go test -v ./internal/verifyworkspace -run TestMCPJsonKBDBDirectReadOnlyPosture` | Fails because `.mcp.json` still routes `kbdb` through `bun scripts/graphtor-mcp-shim.cjs`, `scripts/graphtor-mcp-shim.cjs` still exists, `kbdb_conversion_test.go` asserts the `bun` shim posture, and no direct native `kbdb serve --read-only` stdio conformance test exists. | Direct native `kbdb serve --read-only` stdio conformance test verifies normal handshake, pipelined slow-`initialize` ordering, stdin EOF/disconnect exit within deadline, and repeated reconnect process-count plateau (or fails closed with explicit `KBDB_SOURCE_DEFECT_REPRODUCED` / `MCP_CLIENT_ORDERING_DEFECT_REPRODUCED` owner attribution if an upstream defect reproduces); `.mcp.json`, `scripts/convert-to-kbdb.ps1`, and `kbdb_conversion_test.go` use direct `kbdb serve --read-only` with `scripts/graphtor-mcp-shim.cjs` removed. |
| `AC4` | `go test -v ./internal/verifyworkspace -run TestStartupScriptsAnchorEngramWorkspaceAndGSDPath` | Test fails because `start.ps1(.tmpl)` and `start.sh(.tmpl)` do not set `ENGRAM_WORKSPACE`, do not prepend `.gsd` and `.kbdb/bin` to `PATH`, and `docs/capability-packs.md` / `start.ps1` still reference `scripts/graphtor-mcp-shim.cjs`. | Both `start.ps1(.tmpl)` and `start.sh(.tmpl)` unconditionally set `ENGRAM_WORKSPACE` to the workspace root, prepend `.gsd`, `.kbdb/bin` (when present), and workspace root to `PATH`, remove stale shim references, and pass `gsd verify-workspace` with `0` blockers/warnings. |
| `AC5` | `./gsd.exe verify-workspace --workspace . --json` | N/A (regression gate after template/mirror edits) | Exits `0` with `blockers: []`, `strict_schema_blockers: []`, `warnings: []`, and all manifest checksums synchronized. |

## 2. Problem Frame & P-021 Traceability

### 2.1 Source Stash Entries

| Stash ID | Kind | Priority | Summary & Provenance |
|---|---|---|---|
| `7618A953` | `bug` | `high` | RCA follow-up on reported >20 `gsd.exe`, `engram.exe`, and `backlogit.exe` processes; grounded by `docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md` at revision `46bf4157b1001090efa6cd9b4f09e6d2eff35fb4`. |
| `FD41A6DA` | `feature` | `high` | Operator intake (2026-11-01): bounded per-workspace execution, stateless one-and-done CLI contract, no implicit permanent daemon, deterministic workspace mutation ownership, and bounded MCP/worker lifetimes. |
| `6B23AD1F` | `chore` | `high` | Operator ruling (2026-11-01): reject retaining/hardening `scripts/graphtor-mcp-shim.cjs`; replace the `bun -> scripts/graphtor-mcp-shim.cjs -> kbdb serve --read-only` relay with direct native `kbdb(.exe) serve --read-only` integration and source-level defect reproduction/resolution. |

### 2.2 Unconditional Duplicate Scan & Late-Identifier Reconciliation (P-021 C5/C6)

* **Unconditional Duplicate Scan (Obligation A)**: Scanned active stash entries for process lifecycle, MCP EOF shutdown, `kbdb` direct MCP integration, `ENGRAM_WORKSPACE` startup binding, and singleton/one-and-done CLI contracts. `7618A953`, `FD41A6DA`, and `6B23AD1F` form the scoped Track A set (`CLEAN_DUPLICATE_SCAN`; historical shim bug entries `8CB606F8` and `C9E87CE9` are superseded relay history noted in `6B23AD1F`; Bun/MCP locality `43C4AB20` and broad CLI epic `62F0F6A8` remain out of scope).
* **Late-Identifier Reconciliation (Obligation B)**: `7618A953`, `FD41A6DA`, and `6B23AD1F` are front-door operator/RCA intake entries (`2026-11-01`) with concrete spike evidence `docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md` (`46bf4157b1001090efa6cd9b4f09e6d2eff35fb4`); no missing PR/thread identifiers apply (`no late identifier found — front-door RCA and operator ruling intake`).

## 3. Research Findings

1. **Live Snapshot vs. Historical Incident (`docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md`)**:
   - The confirmed live snapshot had 5 `engram` processes (2 Copilot-owned shims + 1 GSD daemon + 1 backlogit daemon + 1 extra debug daemon bound to `C:\Source\GitHub\engram` whose parent PID `13712` was absent), 1 `gsd mcp` process, 2 `backlogit mcp` processes, and 4 `bun` processes.
   - Normal `gsd mcp` initialize + stdin EOF exited `0` in `0.031s`.
   - The historical >20 process accumulation was terminated before forensic capture and remains unproven; attributing it to a single fabricated cause would violate evidence integrity.
2. **Concrete Source Gaps & Operator Ruling `6B23AD1F` on `kbdb` Relay**:
   - `internal/cli/cli.go:185-218` (`runMCP`) passes `context.Background()` to `ops.ServeMCP` (`internal/ops/mcp.go:76-115`), which blocks inside `sc.Scan()` on `in.Read(...)` with no signal cancellation, no idle/shutdown deadline when cancelling, and no process-lifecycle diagnostic record.
   - `.mcp.json` currently launches `kbdb` via `bun -> scripts/graphtor-mcp-shim.cjs -> kbdb serve --read-only` (and `scripts/convert-to-kbdb.ps1` + `internal/verifyworkspace/kbdb_conversion_test.go` codify that relay). While the RCA spike noted that `scripts/graphtor-mcp-shim.cjs` lacked a child-kill deadline on client EOF, the operator ruled in `6B23AD1F` that **using a script/Bun relay for a native binary (`kbdb.exe`) is itself an undesirable bandaid that adds an extra process layer and masks any real client/server protocol defect**. Note that the shim's comments about `initialize` / `notifications/initialized` ordering are historical workaround commentary from the `graphtor-docs` era, **not** established proof that current `kbdb` or the current MCP client still fails without the shim.
   - `start.ps1`, `start.sh`, `templates/scripts/start.ps1.tmpl`, and `templates/scripts/start.sh.tmpl` set `COPILOT_HOME` and `ENGRAM_DATA_DIR` (with no-clobber fallback), but never set `ENGRAM_WORKSPACE`. Per `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md`, an inherited `ENGRAM_WORKSPACE` overrides CWD and binds Engram to the wrong workspace. Furthermore, prepending `<workspace>/.gsd` and `<workspace>/.kbdb/bin` (when present) to `PATH` allows direct `.mcp.json` launches of `gsd` and `kbdb` without wrapper scripts.

## 4. Options Evaluated

### Option A (Chosen — Revision 2): Stateless One-and-Done CLI + Bounded Client-Owned Stdio `gsd mcp` + Direct Native `kbdb serve --read-only` Integration (Gated by Source-Level Conformance/RCA) + Unconditional `ENGRAM_WORKSPACE` Binding + Redacted `.gsd/runtime/` Lifecycle Telemetry

* **Description**:
  1. Formalize and enforce the stateless one-and-done CLI contract: ordinary CLI commands never spawn persistent background daemons.
  2. Harden `gsd mcp` (`internal/ops/mcp.go`, `internal/cli/cli.go`) with signal-aware context cancellation, an interruptible/closable reader wrapper so context cancellation or EOF exits within a bounded deadline (`<= 200ms`), and workspace-confined redacted process-lifecycle JSONL logging (`.gsd/runtime/process-lifecycle.jsonl`).
  3. Replace the `bun -> scripts/graphtor-mcp-shim.cjs -> kbdb serve --read-only` relay with direct native `kbdb(.exe) serve --read-only` integration (`6B23AD1F`), gated by `TestKBDBDirectMCPStdioConformance` (`internal/cli/kbdb_direct_mcp_test.go`) which tests direct native `kbdb serve --read-only` across normal handshake, pipelined slow-`initialize`/`notifications/initialized` ordering, client stdin EOF/disconnect, repeated reconnect process-count plateau, and `--read-only` workspace binding:
     - **When direct conformance passes**: update `.mcp.json`, `scripts/convert-to-kbdb.ps1`, and `internal/verifyworkspace/kbdb_conversion_test.go` to launch `kbdb serve --read-only` directly and remove `scripts/graphtor-mcp-shim.cjs`.
     - **If a reproducible defect in `kbdb` or the MCP client is observed**: fail closed without cutting over `.mcp.json`, record the proven owner (`kbdb` vs. MCP client), reproduction trace, and required fixed version in `6B23AD1F`, and return `226.003-T` blocked on that external source fix — never keeping or adding a relay bandaid and never claiming a GSD edit repaired another repository.
  4. Update `start.ps1`, `start.sh`, `templates/scripts/start.ps1.tmpl`, `templates/scripts/start.sh.tmpl`, and `docs/capability-packs.md` to unconditionally export `ENGRAM_WORKSPACE` to the workspace root, prepend `<workspace>/.gsd`, `<workspace>/.kbdb/bin` (when present), and `<workspace>` to `PATH`, remove stale shim documentation, and update `.gsd/harness-manifest.yaml` checksums.
* **Pros**: Honors operator ruling `6B23AD1F`; eliminates an unnecessary Bun/Node relay process per session; distinguishes proof of direct native conformance / upstream source remediation from mere relay removal; preserves `.mcp.json` and `gsd op allowlist` parity and detached `cascade-close` supervision.
* **Cons**: If native `kbdb serve --read-only` exhibits an actual upstream defect during `226.003-T` conformance testing, `226.003-T` must block on an external `kbdb`/client release rather than closing inside GSD alone.
* **Effort**: Medium (4 bounded tasks, ~1–1.5h each).
* **Fit**: High — satisfies 100% of `7618A953`, `FD41A6DA`, and `6B23AD1F`.

### Option B (Rejected / Superseded Revision 1 Direction): Retain `scripts/graphtor-mcp-shim.cjs` and Add `GRAPHTOR_SHIM_EOF_TIMEOUT_MS` Kill Timer

* **Description**: Keep `.mcp.json` launching `bun scripts/graphtor-mcp-shim.cjs kbdb serve --read-only` and add an EOF timeout timer to the Node/Bun proxy script.
* **Reason for Rejection**: Explicitly rejected by operator ruling `6B23AD1F` (`"I don't think we should be using script relays to servers; that script was a bandaid for a real issue that should be fixed at the source"`). Keeping the relay perpetuates extra Bun processes and hides whether any underlying handshake or EOF bug even exists in `kbdb`.

### Option C (Rejected): Global OS Mutex / Single `gsd.exe` PID Per Workspace or Unauthorized Removal of `gsd mcp`

* **Reason for Rejection**: A global `gsd.exe` PID lock deadlocks CLI calls while `gsd mcp` is open and breaks `internal/shipmentclose/supervisor.go`; removing `gsd mcp` violates `gsd op allowlist` == `.mcp.json` projection parity (`FD41A6DA`).

## 5. Trade-off Comparison

| Criterion | Option A (Chosen — Direct `kbdb` + Source Conformance) | Option B (Rejected — Harden `graphtor-mcp-shim.cjs`) | Option C (Rejected — Global PID Lock / Drop `gsd mcp`) |
|---|---|---|---|
| Compliance with `6B23AD1F` | Full (eliminates script relay; verifies source) | Violates `6B23AD1F` (retains bandaid relay) | N/A |
| Process Overhead per Session | Lowest (no extra Bun proxy process for `kbdb`) | Higher (+1 Bun proxy process per client) | Breaks concurrent CLI + MCP + supervisor |
| Alignment with `7618A953` & `FD41A6DA` | Complete | Partial | Violates worker/MCP coexistence |

## 6. Decision, Risks, and Promotion

* **Decision**: Adopt **Option A (Revision 2)** and promote to `docs/plans/2026-11-01-track-a-stateless-runtime-and-process-lifecycle-plan.md` (`revision: 2`) for **Feature `226-F` / Shipment `233-S`**.
* **Risks and Mitigations**:
  * *Risk*: Native `kbdb(.exe) serve --read-only` or a supported MCP client could still have a real `initialize` / `notifications/initialized` pipelining or stdin-EOF defect once the shim is removed.
  * *Mitigation*: `Unit 3` (`226.003-T`) runs deterministic direct-stdio conformance probes (`TestKBDBDirectMCPStdioConformance`) against `kbdb(.exe) serve --read-only` (and a synthetic protocol harness) *before* finalizing the cutover. If an upstream defect reproduces, `226.003-T` halts fail-closed, records the responsible component (`kbdb` vs. client) and reproduction trace in `6B23AD1F`, and returns `226.003-T` blocked on the upstream fix rather than silently shipping a broken direct config or re-introducing a script relay.
  * *Risk*: `kbdb` binary installed only at `<workspace>/.kbdb/bin/kbdb(.exe)` might not be found by bare `"command": "kbdb"` in `.mcp.json` if `.kbdb/bin` is not on `PATH`.
  * *Mitigation*: `Unit 4` (`226.004-T`) prepends `<workspace>/.kbdb/bin` (when present) and `<workspace>/.gsd` to `PATH` in `start.ps1(.tmpl)` and `start.sh(.tmpl)` before launching the AI CLI host.

