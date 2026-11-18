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

## Frontmatter Contract

The agent and skill frontmatter contract lives in `internal/frontmatter_contract.py`: the key sets per profile (`tier-routed` and `tier-routed` agents, and skills), the finding codes, and a deterministic parser. It is read-only and imports no verify or tune code. `verify_workspace` consumes it for the `frontmatter_conformity` targeted check and its migration proposals, and the template conformity test consumes it in template mode. See the [Tuning Guide](tuning-guide.md#agent-and-skill-frontmatter-contract) for the key tables and migration semantics.

## Telemetry Ownership

gsd owns the local epoch time-series telemetry contract, local SQLite/JSONL sinks, reader normalization, aggregation formulas, report helpers, and eval-facing summary inputs. It records immutable `ExecutionEpoch v1.1` snapshots at task-close boundaries and reports over those persisted epochs.

backlogit owns backlog traceability: work item IDs, statuses, dependencies, comments, shipment manifests, task-level planned `size`, and computed-on-read hierarchy or shipment composition. gsd snapshots those facts once at pre-execution via `WorkSizingSnapshot`; it does not become the backlog source of truth.

agent-engram remains the structural/graph ingestion consumer. It may ingest emitted epoch JSONL or roll-ups, but `internal/telemetry/` must not import agent-engram, CozoDB, eval, gates, install/tune, `verify_workspace`, or `schema_contracts`.

## Execution Lifecycle

Ship captures a pre-execution context using `gsd telemetry begin` immediately after task claim and before implementation. The context carries a stable epoch ID, correlation fields, and optional `WorkSizingSnapshot`. At close, Ship records with `gsd telemetry record --context-ref`, preserving the same epoch ID and context digest while adding close-time roll-up metrics.

## Boundaries and Deferrals

`ToolTelemetryEvent v1.0` is a forward-only contract. Live event model/sink/emission and deterministic event-to-epoch composition are deferred to 084-F if needed. 082-F maps real capability-pack evidence before broad adapter implementation, and 085-F builds benchmark suites on the stable telemetry inputs.
