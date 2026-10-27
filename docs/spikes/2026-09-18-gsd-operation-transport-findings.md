---
title: "Findings — gsd operation transport: MCP/sidecar feasibility, tool authority and distribution impact"
description: "Findings artifact of the bounded transport spike 182-S / 176-F. Compares a hand-rolled JSON-RPC-over-stdio MCP server against an MCP SDK runtime dependency with measured distribution cost in both the Go terms this repository now ships in and the legacy Python wheel terms the governing plan names; records the byte-exact .mcp.json registration entry, the CLI/MCP parity strategy with recorded output, the per-tool authority allowlist with its projection rule and observed fail-closed default, the distribution-contract statement, the prototype teardown, and the completed required-findings ledger with the composed-state verdict."
doc_type: spike
source: docs/spikes/2026-09-18-gsd-operation-transport-findings.md
date: 2026-10-26
status: complete
timebox: "per-task bounds from the plan (45/90/45/45/20 minutes)"
shipment_id: 182-S
feature_id: 176-F
plan_path: docs/plans/2026-09-18-operation-transport-spike-plan.md
plan_id: operation-transport-spike
plan_revision: 4
source_stash_ids:
  - 71200CBB
  - 76EBDE6D
recommendation: hand-rolled JSON-RPC-over-stdio
rejected_alternative: MCP SDK runtime dependency
---

# Findings — gsd operation transport

Governing plan: `docs/plans/2026-09-18-operation-transport-spike-plan.md`
(revision 4). This document is the **input contract** for
`docs/plans/2026-09-18-operation-substrate-transport-plan.md` (`184-S`).

## Recommendation

**Expose operations over a hand-rolled JSON-RPC 2.0 stdio MCP server inside the
`gsd` binary (`gsd mcp`), projecting the same operation registry that backs the
`gsd op` CLI namespace, with an enumerated per-tool allowlist.** Add no MCP SDK
dependency.

Rationale, in measured terms (F1–F3 below):

* The hand-rolled server adds **0 new Go modules** and **59,904 bytes**
  (plain build) / **39,936 bytes** (`-s -w`) to the binary (prototype-only scratch
  measurements, F2); the SDK adds **13
  modules**, **7,541,760 bytes** / **5,250,048 bytes**, and raises the `go`
  directive from `1.24.0` to `1.25.0`.
* The implemented surface is small and closed: `initialize`, `tools/list`,
  `tools/call` and a method-not-found reply (the prototype's `hand/main.go` serve
  loop is roughly 90 lines; the line count is an estimate from the throwaway source, which is not retained).
* The hand-rolled server's CLI/MCP parity (F5) and its fail-closed authority
  default (F7) were demonstrated in the prototype. The SDK twin was demonstrated for parity only;
  its refusal of an unlisted tool was not separately observed, so the F7 observation is for the hand-rolled server.

**Rejected alternative: an MCP SDK runtime dependency** (`github.com/modelcontextprotocol/go-sdk`
v1.8.0, and its Python counterpart `mcp` 2.3.0). Reason: it forces a Go floor
raise (`go 1.25.0` against this repository's `go 1.24.0`), adds 13 modules to the
module graph (the SDK plus 12 others, including OAuth and JWT modules that, on the
evidence of the module graph, this server would not use), and grows the
binary by roughly 7.5 MB (about 162 percent of the CLI-only prototype, and about
38 percent of the 19,595,776-byte binary built from `./cmd/gsd` today). Its only
advantage, protocol-evolution tracking, is a maintenance trade-off recorded
under F1, not a capability the operation substrate needs today. The SDK twin of
the prototype did pass the same parity test, so the rejection is on cost, not
feasibility.

If a later protocol requirement (for example streamable HTTP or OAuth) makes the
hand-rolled surface insufficient, that is a new decision, not an assumption this
spike grants.

## Baseline and measurement notes

* **Baseline module graph (Go).** At measurement time `go.mod` declares
  `go 1.24.0` with two direct requirements, `gopkg.in/yaml.v3 v3.0.1` and
  `modernc.org/sqlite v1.34.0`. The shipment brief named
  `github.com/santhosh-tekuri/jsonschema/v6` as one of the two direct
  dependencies; the committed `go.mod` does not contain it. The measurement
  below therefore uses the dependency that is actually declared and exercised
  (`gopkg.in/yaml.v3`), and records this discrepancy rather than hiding it.
* **Baseline (Python, legacy terms).** This repository no longer carries a
  `pyproject.toml`. The plan's wheel-size terms are measured against the legacy
  two-dependency set `jsonschema` + `PyYAML` so the literal plan table is
  answered as well as the Go terms.
* **Method (Go).** Three scratch modules shared one throwaway registry module
  (`spike/reg`, depending only on `gopkg.in/yaml.v3`): `cli` (`gsd op` only),
  `hand` (CLI plus hand-rolled MCP), `sdk` (CLI plus `go-sdk` v1.8.0 MCP). All were
  built with `go build` (plain) and `go build -ldflags "-s -w" -trimpath`
  (stripped) with Go 1.27.0 on windows/amd64. The tracked `go.mod` was never
  touched; the scratch modules had their own `go.mod`.
* **Method (Python).** `pip download <deps> --only-binary=:all: --python-version 3.10 --platform win_amd64 --platform any`
  on 2026-10-26, pip 26.2.2, resolving `mcp` 2.3.0. Sizes are the on-disk byte
  sizes of the resolved wheels. The Python figure is platform dependent: it
  includes `pywin32` (6,926,780 bytes), which is Windows-only, and
  platform-specific wheels (`cryptography`, `pydantic-core`, `cffi`).
* The existing repository binary built from `./cmd/gsd` measured 19,595,776
  bytes plain and 13,365,760 bytes stripped, for scale; it is dominated by
  `modernc.org/sqlite`.

## F1 — Transport options inventoried and compared

| Option | Added runtime dependencies | Maintenance surface | Measurement source command |
|---|---|---|---|
| A. Hand-rolled JSON-RPC-over-stdio | None. Go: 0 added modules (`go list -m all` = 4 entries for `cli` and 4 for `hand`, both including the throwaway registry itself). Python: 0 added wheels | Owned protocol code: `initialize`, `tools/list`, `tools/call` and error shaping, about 90 lines; protocol revisions are tracked by hand; no OAuth, HTTP or resource and prompt features | `go list -m all` and `go list -deps ./...` in `hand`; `pip download jsonschema PyYAML --only-binary=:all: --python-version 3.10 --platform win_amd64 --platform any -d base` |
| B. MCP SDK runtime dependency | Go: `github.com/modelcontextprotocol/go-sdk` v1.8.0 plus 12 other modules new to the baseline graph (13 added, `go list -m all` = 17 entries for `sdk`; counts are scratch-graph entries, not modules linked into the shipped binary, and `golang.org/x/sys` would be a version upgrade rather than an addition in this repository's real `go.mod`): `cloud.google.com/go/compute/metadata`, `golang-jwt/jwt/v5`, `google/go-cmp`, `google/jsonschema-go`, `segmentio/asm`, `segmentio/encoding`, `yosida95/uritemplate/v3`, `golang.org/x/oauth2`, `golang.org/x/sync`, `golang.org/x/sys`, `golang.org/x/time`, `golang.org/x/tools`. Python: `mcp` 2.3.0 plus 23 transitive wheels | Protocol evolution tracked upstream; adds an upstream release cadence, a transitive supply-chain surface and a Go floor that follows upstream | `go get github.com/modelcontextprotocol/go-sdk@v1.8.0; go mod tidy; go list -m all` in `sdk`; `pip download jsonschema PyYAML mcp --only-binary=:all: --python-version 3.10 --platform win_amd64 --platform any -d withmcp` |

`github.com/mark3labs/mcp-go` v1.4.0 was also inspected: its `go` directive is
`1.25.5`, a stricter floor than the official SDK. It was not prototyped and is
not a separate option; it is noted for the floor analysis.

## F2 — Distribution cost measured

### Go terms (this repository's current distribution)

Baseline is the CLI-only prototype (`gsd op` namespace, no MCP transport).

| Build | Plain bytes | Δ vs CLI-only | Stripped (`-s -w -trimpath`) bytes | Δ vs CLI-only | `go list -m all` entries | Packages in build (`go list -deps ./...`) |
|---|---|---|---|---|---|---|
| CLI-only baseline | 4,666,880 | 0 | 3,161,600 | 0 | 4 | 84 |
| A. Hand-rolled | 4,726,784 | **+59,904** | 3,201,536 | **+39,936** | 4 | 85 |
| B. Go MCP SDK v1.8.0 | 12,208,640 | **+7,541,760** | 8,411,648 | **+5,250,048** | 17 | 239 |

Resolved dependency tree, option A: `spike/reg`, `gopkg.in/yaml.v3 v3.0.1`,
`gopkg.in/check.v1` (yaml.v3's test-only transitive requirement); identical to
the baseline.

Resolved dependency tree, option B (`go list -m all`):

```text
spike/sdk
cloud.google.com/go/compute/metadata v0.3.0
github.com/golang-jwt/jwt/v5 v5.3.1
github.com/google/go-cmp v0.7.0
github.com/google/jsonschema-go v0.4.3
github.com/modelcontextprotocol/go-sdk v1.8.0
github.com/segmentio/asm v1.1.3
github.com/segmentio/encoding v0.5.4
github.com/yosida95/uritemplate/v3 v3.0.2
golang.org/x/oauth2 v0.35.0
golang.org/x/sync v0.20.0
golang.org/x/sys v0.41.0
golang.org/x/time v0.15.0
golang.org/x/tools v0.42.0
gopkg.in/check.v1 v0.0.0-20161208181325-20d25e280405
gopkg.in/yaml.v3 v3.0.1
spike/reg v0.0.0 => ../reg
```

### Python wheel terms (legacy plan table)

Baseline: `jsonschema` + `PyYAML` and their resolved dependencies,
6 wheels, **597,765 bytes** (`attrs`, `jsonschema`, `jsonschema-specifications`,
`referencing`, `rpds-py`, `pyyaml`).

| Option | Wheels resolved | Total bytes | Wheel-size delta in bytes vs baseline |
|---|---|---|---|
| A. Hand-rolled | 6 | 597,765 | **0** (no third-party wheel added) |
| B. `mcp` 2.3.0 | 30 | 15,666,501 | **+15,068,736** (24 added wheels) |

Option B's 24 added wheels, in bytes: `pywin32` 6,926,780; `cryptography` 3,854,095;
`pydantic_core` 2,179,366; `pydantic` 488,106; `mcp` 368,664; `cffi` 185,082;
`anyio` 132,079; `click` 125,251; `httpx2` 96,901; `uvicorn` 87,427;
`httpcore2` 84,291; `starlette` 78,980; `mcp_types` 69,108; `idna` 69,583;
`opentelemetry_api` 60,256; `pycparser` 51,178; `typing_extensions` 45,571;
`h11` 37,515; `pyjwt` 33,860; `python_multipart` 30,042; `truststore` 19,017;
`sse_starlette` 17,407; `typing_inspection` 14,750; `annotated_types` 13,427.
Excluding Windows-only `pywin32` the delta is 8,141,956 bytes.

## F3 — Floor impact resolved

| Option | Declared floor (Go) | Declared floor (legacy Python) | Does the existing floor survive? |
|---|---|---|---|
| A. Hand-rolled | `go 1.24.0` (unchanged; the `hand` scratch module builds at `go 1.24.0`) | n/a: no dependency, `requires-python >=3.10` unchanged | **Yes.** Both the Go floor `go >= 1.24` and the legacy `>=3.10` floor are unaffected |
| B. SDK | `go 1.25.0` (`go get github.com/modelcontextprotocol/go-sdk@v1.8.0` rewrote `go 1.24.0` to `go 1.25.0`) | `mcp` 2.3.0 declares `Requires-Python: >=3.10` | **Go: No.** The `go >= 1.24` floor does not survive; it rises to 1.25.0. **Legacy Python: yes**, `>=3.10` survives |

## F4 — Registration entry determined

The tracked `.mcp.json` currently registers six servers (`backlogit`, `engram`,
`kbdb`, `context7`, `tavily`, `github`); `gsd` is not among them. (The plan names
`graphtor-docs` as the fifth; the committed file registers `kbdb` in that
position. The count and the wildcard default are as the plan states.) The literal entry, in the
file's existing two-space layout, as `184-S` would commit it, with the prototype's
single projected operation name as the literal allowlist value, is:

```json
    "gsd": {
      "type": "stdio",
      "command": "gsd",
      "args": ["mcp"],
      "tools": ["spike_slug"]
    }
```

In `184-S` the `tools` array is the generated projection of the operation
registry (see F7), not the throwaway name. The entry sets no `env` and passes no
configuration to the server: the server derives its enforced allowlist from the
registry projection compiled into the binary, so the client-side `tools` array
and the server's enforcement are two declarations of the same registry-derived
value that must be kept equal by the drift check (a `184-S` requirement, see
F7). The server's refusal of a `"*"` allowlist was observed only through the
`GSD_MCP_ALLOW` test override the prototype exposes; the committed entry
carries no such override.

## F5 — Parity strategy determined

**Shape.** A test (Go `testing`) that, per transport implementation:

1. reads the registry through the CLI: `gsd op list` (every registered operation
   with its parameter names and its `mcp` projection flag) and `gsd op allowlist`
   (the projection);
2. starts `gsd mcp` over stdio, performs `initialize` and `tools/list`, and
   extracts the tool names and each tool's `inputSchema.properties` keys;
3. asserts the MCP operation set and parameter names equal the registry's
   projected set (`reflect.DeepEqual`), asserts every registered operation is
   reachable through the CLI, and asserts the same function returns the same
   result through `gsd op run` and `tools/call`.

**Recorded output** over the prototype registry (two registered operations,
`spike_slug` projected and `spike_unlisted` not), run against both prototype
servers:

```text
=== RUN   TestParity
=== RUN   TestParity/hand\hand.exe
    CLI registry: [spike_slug spike_unlisted]
    projected allowlist: [spike_slug]
    MCP tools/list: map[spike_slug:[max_len title]]
    CLI result: "slug: hello-big-world"  MCP result: "slug: hello-big-world"
=== RUN   TestParity/sdk\sdk.exe
    CLI registry: [spike_slug spike_unlisted]
    projected allowlist: [spike_slug]
    MCP tools/list: map[spike_slug:[max_len title]]
    CLI result: "slug: hello-big-world"  MCP result: "slug: hello-big-world"
--- PASS: TestParity (3.71s)
PASS
```

Both transports resolved the same operation set and the same parameter names
(`max_len`, `title`) for the one registered function, and returned identical
results.

**Limit of this evidence, and an open contract tension.** The comparison was
made over the MCP-projected set (`spike_slug`); `spike_unlisted` was CLI-only
by design, so full-registry parity was not demonstrated. The consuming plan
(`docs/plans/2026-09-18-operation-substrate-transport-plan.md`, Composed-state
check) defines `PARITY_BROKEN` as any operation exposed by one transport only,
which the projection model in F7 would trip for every unflagged operation.
This spike does not amend that plan. The two contracts must be reconciled by
Stage at `184-S` re-harvest, either by declaring explicit CLI-only operations in the
parity rule or by allowlisting every registered operation and separating the
authorization probe from the parity assertion. The tension is captured as deferred
stash entry `E171A457` (P-021).

## F6 — Distribution contract impact stated

All size and dependency deltas in this section are **prototype-only
measurements** from separate scratch builds (F2) of a toy CLI baseline plus
the throwaway registry, not paired builds against the shipped CLI; the
real module graph already contains `golang.org/x/sys` (as an indirect
requirement), so the SDK's addition there would be an upgrade. The binary
growth the real distribution would see is expected to be the same order of
magnitude (+7.5 MB against 19,595,776 bytes today for the SDK, about 38
percent); `184-S` must re-measure it against the real binary.


**Recommended transport (hand-rolled JSON-RPC-over-stdio) does not change the
distribution contract:** it does not change the Go floor (`go 1.24.0` stays),
does not change the declared dependency set (`gopkg.in/yaml.v3` and
`modernc.org/sqlite` remain the only direct requirements), does not change the
legacy `requires-python >=3.10` floor or the legacy two-dependency wheel set,
does not change the single-binary distribution shape (the MCP server is a
subcommand of the existing binary, so there is no new artifact or sidecar
process to ship), and grows the binary by 59,904 bytes (plain) / 39,936 bytes
(stripped).

**The rejected alternative (MCP SDK) would change the distribution contract**
in each of those terms: it would change the Go floor from `go 1.24.0` to
`go 1.25.0`, change the declared dependency set by 13 modules, change the
legacy wheel set by 24 wheels (+15,068,736 bytes), and change the binary size
by +7,541,760 bytes (plain). It leaves the legacy `requires-python >=3.10` floor
unchanged.

This statement derives from the measured F1–F3 results, not from a fresh
observation (hardening H7).

## F7 — Tool authority determined and bounded

**(1) Literal allowlist value** (as committed in the registration entry above):

```json
"tools": ["spike_slug"]
```

**(2) Projection rule.** The allowlist is a pure function of the operation
registry: `allowlist = sorted({ op.name : op registered with MCP = true })`.
`MCP` defaults to `false`; an operation becomes callable over MCP only by an
explicit, reviewable registration flag. **Observed in the prototype:** the
registry projection (`gsd op allowlist` output `[spike_slug]`) and the server's
registry-flag enforcement (an unflagged registered operation and an unknown
name both return `NOT CALLABLE`). **Design requirements for `184-S`, not
observed in this spike:** a generated drift check comparing `gsd op allowlist`
with the `tools` array in `.mcp.json` that fails on any difference, and
rejection of an allowlist entry with no flagged operation. With those in place a
newly registered operation is **not callable** until it is both flagged and
committed in the allowlist. The server-side enforcement is derived from the same registry flag as the projection,
so it is registry-flag enforcement rather than a fully independent second
layer, and its guarantee is limited to that: it reads no workspace configuration,
so a newer binary can expose an operation flagged `MCP = true` that the workspace's
committed client `tools` array omits, and only the client-side filter (plus
the drift check, if it is run as a CI or start-up gate) then prevents its use. Server-side enforcement of
the workspace allowlist at start-up was **not demonstrated** and is a
design decision for `184-S`; no stronger runtime-refusal claim is made here.

**(3) Observed default for a registered-but-not-allowlisted operation: NOT
CALLABLE (fail closed).** Observed against the running prototype registration
(restarted from the recorded local configuration by `176.004-T`; the registration
had been left restartable by `176.002-T`, and no restart failure occurred):

```text
allowlist declared by client entry: spike_slug
tools/list  -> {"id":2,"jsonrpc":"2.0","result":{"tools":[{"description":"Throwaway operation: slugify a title","inputSchema":{"properties":{"max_len":{"description":"maximum slug length","type":"integer"},"title":{"description":"title to slugify","type":"string"}},"required":["title"],"type":"object"},"name":"spike_slug"}]}}
call allowlisted spike_slug      -> {"id":3,"jsonrpc":"2.0","result":{"content":[{"text":"slug: observe-me","type":"text"}],"isError":false}}
call registered-not-allowlisted spike_unlisted -> {"error":{"code":-32601,"message":"NOT CALLABLE: spike_unlisted"},"id":4,"jsonrpc":"2.0"}
call unknown spike_nonexistent   -> {"error":{"code":-32601,"message":"NOT CALLABLE: spike_nonexistent"},"id":5,"jsonrpc":"2.0"}
```

The registered operation `spike_unlisted` was absent from `tools/list` and its
`tools/call` was refused. This is the required default; no other default was
observed. Scope of the observation: it was made against the server-side
enforcement of the hand-rolled prototype. The client-side `tools` filter that
an MCP host applies was not observed in this spike; `184-S` must not treat the
client-side filter as the only control.

**Wildcard disposition: `"tools": ["*"]` is REJECTED**, on each ground
separately:

* *Not required by a capability no enumerated allowlist can express.* The
  operation set is a finite, registered list and enumeration expresses it
  exactly; no capability was found that enumeration cannot express.
* *Not a bound replacing enumeration.* No checkable predicate was found that
  admits "all operations" while being no weaker than enumeration; a wildcard
  would make every future registration callable by default, which is the
  opposite of the observed fail-closed default.
* *Merely convenient, merely a default, merely consistent.* The prototype did
  not need it; the existing six `.mcp.json` registrations use `"*"` and that
  prevailing default is not a justification, because these operations write
  files and execute subprocesses. Both prototype servers refuse a configured
  `"*"` at start-up (observed: `wildcard tool authority rejected`, exit code 2,
  for both).

## Prototype teardown

* The prototype (scratch modules `reg`, `cli`, `hand`, `sdk`, `parity`, the
  local configuration `local-mcp.json`, the restart record, the observation
  script and its captured output) lived only under a Git-ignored
  `.proof-scratch/182-s-transport-<timestamp>/` directory. It was **torn down
  once, here**, after `176.004-T` recorded F7, by deleting that directory and
  the Git-ignored scratch binaries that were built for scale from `./cmd/gsd`.
* **Nothing was committed** from the prototype, and the tracked `.mcp.json`,
  `go.mod` and `go.sum` were **never edited** (`git status` on those paths is
  clean). The Go module cache and the Python wheel download cache are shared
  tool caches outside the working tree and are not prototype artifacts.
* **No artifact of the prototype survives** in the working tree. No MCP server
  process remained running. `184-S` depends only on this document.

## Consuming unit's rollback

`184-S`'s activation commit must be a **single commit** touching `.mcp.json`,
`go.mod` and agent frontmatter. Reverting that commit removes the server, its
dependency and its authority together. With the recommended hand-rolled
transport the `go.mod` change is expected to be empty; the commit still bundles
the registration and the frontmatter allowlist so a single revert removes all
authority at once.

## Advisory notes carried from stash 711CA657 (P3, non-blocking)

* **J3.** If the composed-state gate below fails, the failure is **not
  recoverable inside this unit**: the verdict is final for `182-S` and the unit
  returns to Stage, which decides any follow-up; `176.005-T` neither retries nor
  re-opens a finding.
* **J4.** The `COMPOSED_STATE` line uses a real ISO-8601 UTC date
  (`checked=2026-10-27`), not the placeholder `2026-09-DD`. The frontmatter
  `date` (2026-10-26) is the local authoring date; the verdict date is the UTC
  date of the validation, so the two differ by the time-zone day boundary.

## Required-findings ledger

| Finding | Value | Evidence location in the artifact |
|---|---|---|
| F1 | ANSWERED | `## F1` comparison table, one row per option with dependencies, maintenance surface and measurement source command |
| F2 | ANSWERED | `## F2` measured byte deltas (Go and Python wheel terms) and the resolved dependency tree for each option |
| F3 | ANSWERED | `## F3` declared floor per option and the survives/does-not-survive statement |
| F4 | ANSWERED | `## F4` literal `.mcp.json` entry |
| F5 | ANSWERED | `## F5` enumerating-test shape and recorded output |
| F6 | ANSWERED | `## F6` explicit "does not change" / "would change" statement naming each term |
| F7 | ANSWERED | `## F7` literal allowlist, projection rule, observed default, wildcard rejection |

COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27
