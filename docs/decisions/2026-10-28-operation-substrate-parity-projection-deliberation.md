---
title: "Deliberation: Reconcile Foundation-1 (184-S) CLI/MCP Parity Contract with 182-S F7 Fail-Closed Registry-Projection Allowlist"
description: "Stage deliberation (P-021 C6) for deferred-scope-expansion stash entry E171A457 — reconciling the Foundation-1 PARITY_HELD/PARITY_BROKEN contract with the 182-S F7 per-tool MCP projection allowlist and re-grounding Foundation-1 onto the Go architecture"
doc_type: deliberation
date: 2026-10-28
status: decided
deliberation_id: "046-DL"
agent: stage
stash_entries:
  - E171A457
  - 86498B64
  - 14F4D6F3
  - 71200CBB
  - 76EBDE6D
linked_artifacts:
  - "docs/plans/2026-09-18-operation-substrate-transport-plan.md"
  - "docs/spikes/2026-09-18-gsd-operation-transport-findings.md"
requires_plan_hardening: "yes"
---

# Deliberation: Reconcile Foundation-1 (`184-S`) CLI/MCP Parity Contract with `182-S` F7 Fail-Closed Registry-Projection Allowlist (`046-DL`)

## Problem Frame

Precursor Foundation-1 (`docs/plans/2026-09-18-operation-substrate-transport-plan.md`, originally
harvested and withheld by archival as `184-S` / `178-F` under decision `D10`) was gated on bounded
spike `182-S` (`176-F`, `docs/spikes/2026-09-18-gsd-operation-transport-findings.md`). Spike `182-S`
has now shipped and emitted its authorizing composed-state token:

```text
COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27
```

During `182-S` execution and review (`PR 25`, review thread `PRRT_kwDOVWDC_s6wkN6E`), Finding F5
and Finding F7 surfaced an open contract tension between the consuming Foundation-1 plan and the
spike's fail-closed tool-authority model, captured as deferred-scope-expansion stash entry
`E171A457` (P-021 C2):

1. **Original Foundation-1 Parity Contract**: The revision-5 plan defined `PARITY_HELD` as "every
   registered operation reachable through both transports with identical parameter names" and
   `PARITY_BROKEN` as "any operation exposed by one transport only, or with divergent parameters".
2. **`182-S` F7 Fail-Closed Registry-Projection Allowlist**: Finding F7 established that MCP tool
   exposure must be a pure, fail-closed projection of the operation registry:
   `allowlist = sorted({ op.name : op registered with MCP = true })`, where `MCP` defaults to
   `false`. An operation with `MCP: false` is CLI-only by design (`gsd op` can list and execute it,
   whereas `gsd mcp` omits it from `tools/list` and refuses `tools/call` with JSON-RPC `-32601`
   `NOT CALLABLE: <name>`, identical to an unknown operation name).
3. **Go Architecture Re-Grounding**: The revision-5 plan was authored before the repository's port
   from Python to Go and still referenced `internal/cli.py`, `pyproject.toml`, `unittest.defaultTestLoader`,
   and ten legacy CLI commands, whereas the repository now ships a Go binary built from `./cmd/gsd`
   and `internal/cli/cli.go` (`go.mod` at `go 1.24.0` with `gopkg.in/yaml.v3` and
   `modernc.org/sqlite`).

## P-021 C5/C6 Traceability, Duplicate Scan, and Late-Identifier Reconciliation

### Source References Carried Forward (P-021 C2/C6)

* **`E171A457`**:
  * Originating tasks: `176.002-T` (F5) and `176.004-T` (F7)
  * Originating feature: `176-F`
  * Originating shipment: `182-S`
  * Originating PR: `#25`
  * Originating review-thread ID: `PRRT_kwDOVWDC_s6wkN6E`
* **Foundation-1 (`184-S` / `178-F` re-harvest)**:
  * Originating stash IDs: `86498B64`, `14F4D6F3`, `71200CBB`, `76EBDE6D`
  * Gate artifact: `docs/spikes/2026-09-18-gsd-operation-transport-findings.md`

### Unconditional Duplicate Scan (Obligation A)

* **CLEAN DUPLICATE SCAN**: Scanned all active stash entries in `.backlogit/stash.jsonl` for
  `E171A457`, `PRRT_kwDOVWDC_s6wkN6E`, `PARITY_BROKEN`, `176.002-T`, `176.004-T`, `PR 25`, and
  `184-S`. Only `E171A457` describes the parity-vs-projection-allowlist reconciliation. Adjacent
  entry `711CA657` is the non-blocking P3 advisory group (J3/J4/J5) from the `182-S` spike plan
  review, explicitly marked out of scope for current shipments. Zero duplicate stash entries exist;
  no duplicate merge or archive is required.

### Late-Identifier Reconciliation (Obligation B)

* No `N/A` source-reference fields exist on `E171A457`: all source identifiers (`176.002-T`,
  `176.004-T`, `176-F`, `182-S`, `PR 25`, `PRRT_kwDOVWDC_s6wkN6E`) were recorded concretely at
  capture time. Late-identifier reconciliation is therefore a clean no-op ("no late identifier
  needed; all source refs concrete at capture").

## Prior Learnings Consulted (Step 1.8)

* `docs/compound/2026-09-06-composed-workflow-protocol-state-machine-validation.md` (`confidence: high`):
  Requires validating composed state machines so that pass states (`PARITY_HELD`) are reachable by
  legitimate states (including registries that contain both `MCP: true` and `MCP: false` operations,
  or zero projected operations at initial substrate bootstrap).
* `docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md` (`confidence: high`):
  Templates and installed mirrors must move in the same atomic ACTIVATE commit alongside their
  `.gsd/harness-manifest.yaml` checksum refresh (`D11`).
* `docs/decisions/2026-10-25-stage-harvest-surface-declaration-deliberation.md` (`043-DL`,
  `confidence: high`): Every harvested task (`-T`) must declare `harness-surface:harness-architect`
  when touching production Go code under `internal/` or `cmd/`, or `harness-surface:none` when
  touching only tests, templates, installed mirrors, manifests, or `.mcp.json`, and every
  pre-Go-port plan must be re-grounded onto the Go codebase before Ship execution.

## Options Evaluated

### Option A: Projection-Scoped Parity + Fail-Closed Non-Projected Refusal (Chosen)

Reconcile `PARITY_HELD` / `PARITY_BROKEN` directly with the `182-S` F5/F7 registry-projection rule:

1. **Single Registry with Explicit `MCP` Projection Flag**: Each `OperationSpec` registered in
   `internal/ops` carries `Namespace`, `Name`, `Description`, `Params []ParamSpec`, `MCP bool`
   (default `false`), and `Handler OperationFunc`. Canonical tool name is `<namespace>_<name>`.
2. **CLI Completeness (`gsd op`)**: Every registered operation (both `MCP: true` and `MCP: false`)
   is listed by `gsd op list` (with its parameter names and `mcp` flag) and invocable via
   `gsd op run <namespace> <name> [--flags]` (and `gsd op <namespace> <name> [--flags]`).
   `gsd op allowlist` outputs the deterministic sorted projection
   `allowlist = sorted({ op.CanonicalName() : op.MCP == true })`.
3. **MCP Projection Parity (`gsd mcp`)**: `gsd mcp` implements the zero-dependency hand-rolled
   JSON-RPC 2.0 over stdio MCP server (`initialize`, `notifications/initialized`, `tools/list`,
   `tools/call`, and `-32601` method/tool refusal). `tools/list` exposes the exact projected set
   `P = { op : op.MCP == true }` with `inputSchema.properties` keys matching `op.Params` names and
   required flags. Calling any `op ∈ P` via `gsd op` and via `gsd mcp` `tools/call` invokes the
   identical `Handler` and returns an identical `OperationResult`.
4. **Fail-Closed Refusal of Unprojected & Wildcard Authority (F7)**: Any registered operation with
   `MCP == false` (`op ∉ P`) is omitted from `tools/list` and refused by `tools/call` with JSON-RPC
   error `-32601` (`NOT CALLABLE: <name>`), identical to an unknown tool name. Any wildcard `"*"`
   tool authority configuration (`GSD_MCP_ALLOW=*` or `.mcp.json` `"tools": ["*"]`) is rejected
   fail-closed (exit code 2 on startup / drift check failure).
5. **`.mcp.json` Drift Check (F7)**: The parity test and verification contract assert that
   `.mcp.json`'s `mcpServers.gsd.tools` array equals `gsd op allowlist` (`[]` when zero `MCP: true`
   operations are registered in the production registry at Foundation-1 bootstrap, and updated in
   lockstep when downstream units register `MCP: true` operations) and contains no `"*"` entry and
   no entry absent from `gsd op allowlist`.

* **Pros**: Preserves F7's fail-closed least-privilege default (`MCP: false` unless explicitly
  opted in) while making `PARITY_HELD` mechanically verified across both the `MCP: true` projection
  and the `MCP: false` refusal boundary.
* **Cons**: Requires updating the `PARITY_HELD` / `PARITY_BROKEN` table in
  `docs/plans/2026-09-18-operation-substrate-transport-plan.md` to state the projection + refusal
  invariants explicitly.

### Option B: Unconditional Full-Registry MCP Exposure + Separate Synthetic Probe

Require every operation registered in `internal/ops` to set `MCP: true` so the MCP server exposes
100% of registered CLI operations, and test F7 refusal only against unregistered/unknown tool names.

* **Pros**: Keeps the literal wording "every registered operation is reachable through both
  transports" without qualifying by `MCP: true`.
* **Cons**: Violates `182-S` Finding F7 ("`MCP` defaults to `false`; an operation becomes callable
  over MCP only by an explicit, reviewable registration flag") and forces every CLI-only operation
  into the agent-callable MCP tool surface.

## Trade-off Comparison

| Criterion | Option A: Projection-Scoped Parity + F7 Refusal | Option B: Unconditional Full-Registry MCP Exposure |
|---|---|---|
| Satisfies `182-S` F5 enumerating parity | Yes (exact equality over `MCP: true` projection + CLI full coverage) | Yes |
| Satisfies `182-S` F7 fail-closed `MCP: false` default | **Yes** (`MCP: false` omitted from `tools/list` and refused with `NOT CALLABLE`) | **No** (forces all registered ops onto MCP) |
| Prevents `.mcp.json` allowlist drift | **Yes** (`gsd op allowlist` == `.mcp.json` `mcpServers.gsd.tools`) | Partial |
| Effort / Complexity | Low (pure contract refinement in plan + parity test) | Low |

## Decision

Adopt **Option A (Projection-Scoped Parity + Fail-Closed Non-Projected Refusal)** and re-ground
`docs/plans/2026-09-18-operation-substrate-transport-plan.md` (revision 6) onto the current Go
architecture (`internal/ops/`, `internal/cli/cli.go`, `cmd/gsd`, `go.mod`, `go test ./...`) binding
`182-S` Findings F1–F7.

## Rejected Alternatives

* **Option B (Unconditional Full-Registry MCP Exposure)**: Rejected because it removes the F7
  registry-projection control (`MCP: false` by default) and exposes CLI-only operations over MCP.
* **MCP SDK Runtime Dependency (`github.com/modelcontextprotocol/go-sdk`)**: Rejected per `182-S`
  Findings F1–F3 and F6 because it raises the Go floor from `go 1.24.0` to `go 1.25.0`, adds 13
  modules, and adds +7.5 MB to the binary.

## Unresolved Questions

None. All F1–F7 findings from `182-S` and the `E171A457` parity reconciliation are resolved and
bound into `docs/plans/2026-09-18-operation-substrate-transport-plan.md` (revision 6).

## Risks and Mitigations

* **Empty initial production allowlist at Foundation-1 ACTIVATE**: Because Foundation-1 is the
  substrate producer and builds no domain operations (domain operations land in `178-S`, `180-S`,
  etc., on top of `185-S`), the production registry at Foundation-1 ACTIVATE has zero `MCP: true`
  operations (`gsd op allowlist` returns `[]`). Mitigation: `.mcp.json` registers `"gsd"` with
  `"tools": []` (never `["*"]`), matching `gsd op allowlist` byte-for-byte, while the parity and
  authority unit tests in `internal/ops/` and `internal/cli/` exercise non-empty test registries
  containing both `MCP: true` (`spike_slug`-style projected) and `MCP: false` (`spike_unlisted`-style
  CLI-only) operations to prove `PARITY_HELD` and `NOT CALLABLE` refusal before and after ACTIVATE.
