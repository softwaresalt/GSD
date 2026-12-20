---
title: Architecture
description: High-level gsd architecture and ownership boundaries.
---

# Architecture

## Product Boundary

gsd is a hyper-local, workspace-sandboxed agent harness framework. Every
workspace owns the GSD executable, asset bundle, external-tool binaries,
generated harness artifacts, and mutable state. The preferred tool location is
the repository-root `.bin/` directory; harness metadata and configuration live
under `.gsd/`, and generated agent artifacts live under `.github/` and the
configured docs/backlog roots.

Release archives and trusted source checkouts are distribution sources, not a
shared runtime boundary. Copy or update a distribution into each workspace;
do not make normal execution depend on a user-home directory, a globally
installed executable, or state shared by multiple workspaces. Current GSD code
retains legacy discovery and a `.gsd/` runtime compatibility mirror, but those
paths are compatibility behavior rather than the intended workspace-local
architecture.

## Dogfood Rendering

`gsd render-self --workspace .` is the canonical way to materialize this
checkout's templates. It uses `.gsd/harness-manifest.yaml` to resolve variables
and tool scopes, refreshes the manifest hashes, and rebuilds
`.bin/gsd-assets.zip` by default. Custom and non-template artifacts are hashed
but not overwritten. The artifact fields `mode: custom` and `template_source`
require manifest schema version `1.3.0`; older versions remain readable without
those fields. Use `--check` to detect drift without writing, and
`gsd verify-workspace --workspace .` to validate the installed harness.
The checkout's local agent definitions use `templates/self-install/agents/`
to preserve dogfood-specific instructions separately from the portable agent
templates. Agent routing is owned by `.gsd/config.yaml` under `model_routing`:
the renderer uses the Stage, Ship, and Orchestrator role routes and the
configured tiers for other agents. Rerun `gsd render-self` after a routing
change; `--check` reports stale mirrors without rewriting them.

Keep universal guardrails small. Scope domain instructions with `applyTo` and
make the skills that need them explicitly read them at the relevant step.

## Frontmatter Contract

The Go package `internal/frontmatter` owns the agent and skill key sets, finding
codes, and parser. `gsd verify-workspace` uses it for the
`frontmatter_conformity` targeted check and migration proposals; template tests
use its template mode. See the [Tuning Guide](tuning-guide.md#agent-and-skill-frontmatter-contract)
for the key tables and migration semantics.

## Telemetry Ownership

gsd owns the local epoch time-series telemetry contract, local SQLite/JSONL sinks, reader normalization, aggregation formulas, report helpers, and eval-facing summary inputs. It records immutable `ExecutionEpoch v1.1` snapshots at task-close boundaries and reports over those persisted epochs.

backlogit owns backlog traceability: work item IDs, statuses, dependencies, comments, shipment manifests, task-level planned `size`, and computed-on-read hierarchy or shipment composition. gsd snapshots those facts once at pre-execution via `WorkSizingSnapshot`; it does not become the backlog source of truth.

agent-engram remains the structural/graph ingestion consumer. It may ingest emitted epoch JSONL or roll-ups, but `internal/telemetry/` must not import agent-engram, CozoDB, eval, gates, install/tune, `verify_workspace`, or `schema_contracts`.

## Execution Lifecycle

Stage and Ship prefer the coarse lifecycle commands: `gsd stage verify`,
`gsd ship start`, `gsd ship verify`, and `gsd ship close`. They compose the
existing policy gates and state transitions without having the agent run each
one separately. The [gates reference](gates-reference.md#coarse-lifecycle-commands)
describes their inputs and the legacy commands that remain available.

`internal/review` owns review evidence, governance, and fix planning; it uses
`internal/safefs` (currently reached through the `internal/ops` compatibility
facade) for file, path, and locking primitives and `internal/ops` for
subprocess operations. `internal/workflow`
owns task and pre-PR verification, receipt lineage, and test lanes. Passing
receipts under `.gsd/runtime/receipts/` are local and untracked. Their
`code_tree_oid` is a digest of committed Git entries excluding operational
backlog, closure, memory, and review evidence. A descendant commit with the
same code tree can reuse verification when the other receipt checks still pass.

Ship captures a pre-execution context using `gsd telemetry begin` immediately after task claim and before implementation. The context carries a stable epoch ID, correlation fields, and optional `WorkSizingSnapshot`. At close, Ship records with `gsd telemetry record --context-ref`, preserving the same epoch ID and context digest while adding close-time roll-up metrics.

## Operation Substrate Ownership

The low-level file substrate is separated from operation contracts so that
reusable primitives do not depend on the operation registry or on any domain
package.

| Package | Owns | Does not own |
|---|---|---|
| `internal/safefs` | Workspace path containment (`ResolveContainedPath`, `ErrPathEscape`); bounded JSON reads and quarantine records; OS and shared file locks, rooted/pinned leaf opens, stale-lock recovery, and process-liveness checks used by lock recovery; managed-text atomic writes (Go, PowerShell, Node, and Python adapters) and durable rename/sync helpers; CAS single- and batch-writes with `ReadOnlyGuards`, `PublishOrder`, backoff, and rollback. Platform files (`*_unix.go`, `*_windows.go`, `atomicwrite_times_*.go`) and their tests live here. | Operation contracts, the registry, MCP/CLI projection, subprocess execution. |
| `internal/procexec` | The fixed-argv executor, executable allowlisting, shell-interpreter refusal, working-directory containment, environment and cancellation behavior, bounded output, and platform process-tree supervision for `ExecFixedArgv`, including its Windows job-object helpers. | Operation contracts, verification receipts and vacuous-run policy, the verification runner, sleep inhibition, and storage algorithms. |
| `internal/ops` | Operation contracts and parameter validation (`types.go`), registry and projection (`registry.go`), MCP and git-read transport adapters (`mcp.go`, `gitops_mcp.go`), the process lifecycle log, the capability-health cache, the verification runner and receipts (`verifyrunner*.go`), and sleep inhibition (`sleepinhibit*.go`). | The file, path, lock, atomic-write, and CAS algorithms; the fixed-argv process executor. |

Dependency direction:

```text
remaining ops consumers
(contracts plus compatibility-facade selectors)
                  |
                  v
            internal/ops
             /       \
            v         v
  internal/procexec -> internal/safefs -> internal/backlogroot (leaf)
  (fixed-argv exec)    (containment, locks, atomic write, CAS)

migrated facade-only consumers ----------------> internal/procexec
                                                and/or internal/safefs

migrated facade selectors --------------------> internal/procexec
(some retain internal/ops for non-facade APIs)  and/or internal/safefs
```

`internal/safefs` imports only the standard library, `golang.org/x/sys`, and the
leaf `internal/backlogroot`; `internal/procexec` imports only the standard library,
`golang.org/x/sys`, and `internal/safefs`. Their layering tests enforce these
boundaries.
Domain packages may import `internal/safefs` directly. The existing
`ops.X` call sites keep compiling through `internal/ops/safefs_compat.go`, a
thin facade of type aliases and delegating wrappers. Its sentinel errors are
the same values as in `internal/safefs`, so `errors.Is` and `errors.As` behave
identically through either import path. New code should import `internal/safefs`
directly; the facade is a compatibility surface, not a second implementation.

The facade-only batch-1 consumers `internal/backlogexec`, `internal/bundle`,
`internal/docsonlycheck`, `internal/outputshape`, `internal/preprci`,
`internal/reviewescape`, `internal/shipmentclose`, `internal/testgraph`,
`internal/tokenomics`, `internal/version`, and `internal/workflow` now import
`internal/safefs` and/or `internal/procexec` directly and no longer import
`internal/ops`.

Facade batch 2 migrated every compatibility-facade selector in
`internal/detectors/par`, `internal/detectors/art`, `internal/detectors/doc`,
`internal/eval/benchmark`, `internal/telemetry`, `internal/gitops`,
`internal/session`, and `internal/verifyworkspace` to `internal/safefs` or
`internal/procexec`. Files in these packages that still need operation
contracts, registry access, capability-cache APIs, lifecycle recording, or
verification policy continue to import `internal/ops` for those non-facade
APIs.

Facade batch 3a migrated every compatibility-facade selector in
`internal/deploy`, `internal/gates`, and `internal/cli` to
`internal/safefs` or `internal/procexec`. These packages still legitimately
import `internal/ops` in files that use operation contracts, registry access,
capability probes, lifecycle recording, or verification policy; those imports
do not represent remaining compatibility-facade use.

The fixed-argv subprocess executor now lives in `internal/procexec`; the
verification runner and sleep-inhibition implementation remain in `internal/ops`.
Existing callers keep compiling through the thin `internal/ops/exec_compat.go`
facade, which aliases types and the shared output-limit constant, preserves the
same sentinel values, and delegates `ExecFixedArgv`. Like `safefs_compat.go`, this
facade is a compatibility surface to remove incrementally as callers migrate.

Packages outside `internal/ops` that still use its compatibility facades are:

| Package | Remaining facade owner(s) |
|---|---|
| `internal/checkpoint` | `safefs`, `procexec` |
| `internal/review` | `safefs`, `procexec` |

The compatibility facade files are deleted when this remaining-selector list is
empty.

`internal/safefs` still carries `IsProcessAlive` and `FindDescendantPIDs` for
lock recovery and the question of their final owner remains open.

## Boundaries and Deferrals

`ToolTelemetryEvent v1.0` is a forward-only contract. Live event model/sink/emission and deterministic event-to-epoch composition are deferred to 084-F if needed. 082-F maps real capability-pack evidence before broad adapter implementation, and 085-F builds benchmark suites on the stable telemetry inputs.
