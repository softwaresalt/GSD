---
title: "Workspace process accumulation and runtime locality RCA"
source: docs/decisions/2026-11-01-workspace-process-lifecycle-spike.md
doc_type: decision
description: "Evidence separates MCP session processes from Engram daemons, identifies lifecycle gaps, and defines deferred runtime-locality requirements."
docline:
  type: spike
  date: 2026-11-01
  time_box: "1h"
  conclusion: proceed
  confidence: medium
  linked_parent_work_item: null
  promoted_to: ["none"]
  tags: [process-lifecycle, mcp, runtime-installation, windows, bun]
observed_revision: "46bf4157b1001090efa6cd9b4f09e6d2eff35fb4"
observed_at: "2026-11-01T16:27:35Z"
---

# Workspace Process Accumulation and Runtime Locality RCA

## Goal

Explain the reported excess Engram servers and historical accumulation of more
than 20 instances each of gsd, Engram, and backlogit. Capture actionable follow-ups
for workspace-local GSD installation/update, bounded process lifetimes, and Bun
plus JavaScript MCP dependencies.

## Success Criteria

Classify live process roles and parents; trace launch and cleanup paths; separate
reproduced defects from hypotheses; preserve detailed, deduplicated stash intake
with acceptance checks. No runtime installation, source fix, or process termination
is included in this investigation.

## Scope Constraints

Source reads are limited to GSD. Machine process metadata is inspected read-only
to identify owners; other workspaces' source and configuration are not read.
Raw command lines and environment values are not persisted. Temporary files
created by the investigator must stay within this workspace.

## Investigation Approach

1. Classify process names, modes, binary paths, parents, and explicit workspace flags.
2. Consult prior supervision findings and the existing installation stash entry.
3. Trace MCP, startup, detached supervisor, installation, and update implementations.
4. Run finite local lifecycle probes and a non-mutating update dry-run.
5. Record confirmed findings, historical uncertainties, and follow-up acceptance checks.

## Findings

### Live Snapshot

These are historical observations, not a claim about the current process list.
UTC creation times and PID/parent PID distinguish ownership without storing
secret-bearing command lines.

| PID | Role | Parent PID | Workspace evidence | Created (UTC) |
|---|---|---|---|---|
| 5168 | Engram shim, tools binary | 35796, live Copilot | Workspace absent from argv | 2026-11-01T16:16:53Z |
| 60844 | Engram daemon, tools binary | 5168 | Explicit GSD workspace | 2026-11-01T16:16:53Z |
| 23092 | Engram shim, tools binary | 52740, live Copilot | Workspace absent from argv | 2026-11-01T16:16:52Z |
| 13420 | Engram daemon, tools binary | 23092 | Explicit backlogit workspace | 2026-11-01T16:16:52Z |
| 8712 | Engram daemon, debug binary | 13712, absent | Explicit engram source workspace | 2026-11-01T16:07:47Z |
| 45012 | GSD MCP | 35796, live Copilot | Explicit GSD path | 2026-11-01T16:16:53Z |
| 61376 | backlogit MCP, tools binary | 35796, live Copilot | Workspace absent from argv | 2026-11-01T16:16:53Z |
| 51300 | backlogit MCP, backlogit checkout binary | 52740, live Copilot | Explicit backlogit path | 2026-11-01T16:16:52Z |

Four Bun processes were also present: two children of Copilot 52740 and two
of Copilot 35796. A later count remained Engram=5, GSD=1, backlogit=2, Bun=4.
The Engram CLI verified a fresh index bound to GSD.

**Confirmed:** five Engram processes comprise two shims and three daemons,
not five daemons or four proven GSD-owned instances. The additional daemon is
bound to the engram source workspace and has no currently present parent.
Engram deliberately supports daemons surviving shims; absent parent alone does
not prove a leak before its idle timeout. Its CLI describes automatic
shim-to-daemon spawning. The local config comments describe a four-hour idle
timeout, but the extra daemon's effective timeout was not verified.

### Launch Multiplication and Lifetime

The root `.mcp.json` declares separate stdio launches for `engram shim`,
`backlogit mcp`, `gsd mcp`, Bun's kbdb proxy, and two `bunx` servers. Different
MCP clients can therefore legitimately create separate session-owned stdio
processes, even when they use the same workspace. A single-workspace daemon
guarantee is not equivalent to a single executable-process guarantee.

`internal/cli/cli.go:185-218` starts MCP with `context.Background()`.
`internal/ops/mcp.go:76-115` reads frames until input EOF. It contains no
workspace singleton acquisition or parent-liveness supervision. The context
check occurs after a frame is read, not while blocked awaiting input.
A finite real-binary initialize/EOF probe exited successfully in **0.031 s**.
Thus a normal EOF leak in GSD MCP was **not reproduced**.

`scripts/graphtor-mcp-shim.cjs` forwards client EOF only by ending child stdin.
Its error/child-close handlers terminate the child, but client EOF does not
invoke that termination path or start a bounded shutdown deadline. A finite
synthetic child that ignored EOF and naturally exited after 1500 ms made the
proxy wait **1.675 s**. This demonstrates the dependency on child cooperation,
not a proven leak in the real kbdb server. Abrupt proxy-parent death and Windows
descendant cleanup remain untested.

The startup script performs one-shot sidecar work before launching Copilot.
Both installed and template PowerShell launchers try `engram sync --direct`,
then fall back to daemon-backed `bind` and `sync` on failure. The installed CLI
supports `--direct`; an unsupported-option explanation is therefore not proven.
Neither launcher explicitly sets `ENGRAM_WORKSPACE` for those calls, despite
the prior documented inherited-workspace defect. The root Engram MCP config
also leaves workspace selection implicit. Stale inherited workspace bindings
remain a concrete risk, but the extra daemon's origin cannot be attributed
to this launcher from the available metadata.

`internal/shipmentclose/supervisor.go:45-66` deliberately re-executes GSD for
detached cascade closure. `detach_windows.go:10-19` explicitly allows it to
survive the caller. Its process-handle tracking and pair-scoped closure
coordination must be preserved; this is not evidence of unbounded spawning.
A literal "only one gsd.exe process" requirement conflicts with this existing
parent/worker design and with concurrent CLI plus stdio MCP sessions.

### Installation and Update

Existing stash **4E313C26** already requests `.gsd`-root executable and bundle
installation. Related update intake **9EC66BB0** is stale about a missing
command: native `update` / `self-update` already dispatch in the current Go CLI.

`RunInstall` creates workspace `.gsd/config.yaml`, but ordinary install reuses
the resolved GSD home rather than copying the runtime into workspace `.gsd`.
Its `--bootstrap` path uses `defaultGSDDir()`, which selects the user's home
directory. `RunUpdate` defaults to the same external location. A
`gsd update --dry-run --register none --json` confirmed that default without
writing there.

`copyFile` returns success when source and destination paths are equal.
Without an explicit release URL, `RunUpdate` tries copying the currently
running executable and can mark it updated without acquiring a newer binary.
Windows replacement of a running workspace-local executable needs a designed,
bounded handoff with rollback; direct overwrite is not a safe assumed fix.

### Bun and MCP Dependency Locality

Observed Bun resolution was the global tools binary. `.mcp.json` uses bare
`bun` and `bunx`, with unpinned `@upstash/context7-mcp` and `tavily-mcp`
package arguments. It declares neither workspace-local package paths nor
workspace-local cache/install policy. `.gitignore` has no `.bun/` rule.
Actual Bun cache locations were not inspected; global cache use is a risk,
not an asserted observation.

### What Was Tried and Failed

The broad MCP stash listing and one verbose shell result triggered automatic
tool-host overflow captures outside the workspace. Those files were not
opened or used. Subsequent backlog queries were bounded. This violates the
operator's requested output locality and is recorded rather than hidden.
No process termination, dependency installation, or runtime update was executed.

### Remaining Unknowns

The operator's historical 20+ process counts cannot be reconstructed after
mass termination. No retained evidence proves a restart loop, recursive spawn,
duplicate client registration, or failed Windows cleanup caused that incident.
Engram and backlogit daemon/server internals were outside the source-read
boundary. Global/editor MCP configuration and effective environments of other
clients were not inspected. A full historical RCA remains open.

## Recommendation

**Conclusion:** Proceed with bounded follow-up investigation and planning.
**Confidence:** High for current roles and source gaps; medium for remediation
direction; low for attribution of the historical accumulation.

Keep ordinary GSD CLI commands one-and-done, without automatic daemon startup.
Define whether MCP is retained as client-owned stdio, removed in favor of CLI
parity, or multiplexed over an explicitly designed shared transport. Do not
apply an indiscriminate global singleton that breaks protocol sessions or
required worker/recovery commands. Serialize conflicting mutations by canonical
workspace identity and operation ownership. Any retained service must have
one owner per canonical workspace and bounded lifecycle/restart behavior.

Provision GSD executable plus assets directly into workspace `.gsd`, with
workspace-local update targeting, explicit version acquisition, verified assets,
atomic/bounded Windows replacement, rollback, and binary/bundle ignore rules.
Install Bun under workspace-root `.bun` with all Bun-backed MCP packages and
caches confined there; pin dependencies and configure direct local launches
rather than launch-time `bunx` package acquisition.

## Next Steps and Acceptance Checks

Follow-ups were persisted through backlogit's official stash operations:
**7618A953** (process RCA), **FD41A6DA** (one-shot/singleton contract),
**43C4AB20** (workspace-local Bun/MCP), and an evidence addendum to existing
**4E313C26** (workspace-local GSD install/update). These are intake records,
not implemented runtime changes.

- Capture restart-loop evidence using bounded, redacted, workspace-local records:
  PID, parent identity/start time, role, canonical workspace, binary/version,
  transport owner, launch reason, attempt, exit, and shutdown outcome.
- Run two-client/two-workspace lifecycle tests, including repeated reconnect,
  stdin EOF, client crash, inherited wrong-workspace environment, and failed
  prewarm. Counts must plateau at the documented role budget.
- Test daemon ownership across path case/alias variants and concurrent starts;
  verify stale-owner handling without signaling unrelated PID-reused processes.
- Test closure worker recovery and timeout semantics before changing lifetimes.
- Verify installation and update from a clean sandbox write only beneath the
  workspace, preserve configuration, select a genuinely newer runtime, and
  recover safely from Windows replacement failures.
- With global Bun absent and network disabled after provisioning, verify every
  Bun-backed MCP server starts from `.bun`, remains workspace-bound, and shuts
  down cleanly. `git check-ignore` must cover runtime/package/cache artifacts.

## References

- `.mcp.json`; `.gitignore`; `.engram/config.toml`.
- `start.ps1`; `templates/scripts/start.ps1.tmpl`.
- `internal/cli/cli.go:185-218, 222-283, 3047-3190`.
- `internal/ops/mcp.go:76-115`; `scripts/graphtor-mcp-shim.cjs`.
- `internal/shipmentclose/supervisor.go:45-94`; `internal/shipmentclose/detach_windows.go:10-19`.
- `internal/deploy/deploy.go:130-176, 454-482, 564-664, 684-704, 732-873`.
- `docs/compound/129-s-supervisor-engram-graphtor-startup-and-review-hardening.md`.
- Existing stash `4E313C26`, related `9EC66BB0`, `62F0F6A8`, and `47971057`.
