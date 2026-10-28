---
title: "Foundation: agent-safe operation substrate — registry and dual transport"
description: "Creates internal/ops/ in Go with a typed OperationResult model and a single operation registry, and derives TWO transports from that one registry: the gsd op CLI namespace in internal/cli/cli.go following the established gate-command convention, and a zero-dependency hand-rolled JSON-RPC 2.0 over stdio MCP server (gsd mcp) whose handlers call the identical registered functions for operations projected with MCP=true while refusing MCP=false and unknown operations fail-closed. Parity and tool authority are asserted by a registry-enumerating Go test and .mcp.json allowlist drift check (resolving 182-S F1-F7 and stash E171A457 / 046-DL). Rolls out PREPARE inert, VERIFY, then one ACTIVATE commit across five declared surfaces and six commit files."
doc_type: plan
source: docs/plans/2026-09-18-operation-substrate-transport-plan.md
date: 2026-09-18
updated: 2026-10-28
plan_id: operation-substrate-transport
plan_path: docs/plans/2026-09-18-operation-substrate-transport-plan.md
plan_role: active
harvest_status: harvested
harvest_gate_artifact: docs/spikes/2026-09-18-gsd-operation-transport-findings.md
harvest_gate_verdict: "COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27"
reharvest_condition: "Satisfied on 2026-10-28: spike 182-S (176-F) shipped and emitted exactly one COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27 line agreeing with the required-findings ledger (F1-F7 all ANSWERED), and deferred follow-up stash E171A457 was deliberated in 046-DL and folded into revision 6."
withheld_records: .backlogit/archive/
former_feature_id: 178-F
former_shipment_id: 184-S
revision: 7
verdict: PASS
verdict_note: "Revision 1 was a fresh document authored under the strategic redesign. Revision 2 bound decision D11 into the Rollout section as commit members rather than activation surfaces. Revision 3 enumerated the activation arithmetic — FIVE declared activation surfaces (.mcp.json, two agent templates, two installed mirrors) and SIX commit files once .gsd/harness-manifest.yaml is counted, with exactly two manifest entries refreshed. Revision 4 bound checksum verification to the exact git index snapshot (:path blobs and git write-tree). Revision 5 clarified that pre-commit checks (1)-(7) fail closed before commit creation while post-commit step (8) compares git rev-parse HEAD^{tree} as an acceptance and publication gate. Revision 6 bound the shipped 182-S findings (COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27), resolved deferred stash E171A457 via deliberation 046-DL, and re-grounded legacy Python references onto the Go architecture. Revision 7 remediated all Cycle 1 multi-persona plan-review findings (F1-F8) and passed Cycle 2 multi-persona re-review (verdict: PASS; 0 P0, 0 P1, 0 P2)."
review_manifest: docs/reviews/2026-09-18-operation-substrate-transport-plan-review.md
source_decision: docs/decisions/2026-09-18-shared-execution-architecture-and-portfolio-reslicing-decision.md
decision_revision: 7
deliberation_id: 046-DL
deliberation_path: docs/decisions/2026-10-28-operation-substrate-parity-projection-deliberation.md
source_stash_ids:
  - 86498B64
  - 14F4D6F3
  - 71200CBB
  - 76EBDE6D
  - E171A457
merged_stash_ids:
  - 14F4D6F3
  - E171A457
feature_id: 214-F
shipment_id: 221-S
unit_role: precursor-foundation
depends_on_shipments:
  - 182-S
input_contract: docs/spikes/2026-09-18-gsd-operation-transport-findings.md
requires_plan_hardening: true
hardening_rationale: "Introduces a new public command surface (gsd op and gsd mcp) on the globally-installed Go CLI binary, registers the gsd MCP server in .mcp.json with fail-closed per-tool projection authority, and establishes the operation boundary every downstream safety control (185-S, 186-S, 178-S, 180-S) composes from."
tags:
  - foundation
  - operation-substrate
  - cli
  - mcp
  - agent-native-parity
  - precursor
---

# Foundation: agent-safe operation substrate

## Problem frame

Four release units in this portfolio each specify a *consumer* of an operation
surface that does not exist, and none of them builds it.

| Unit | What it assumes | Attempt-08 finding |
|---|---|---|
| `178-S` | an executable argv boundary reached from an agent | `A1` (P0) — the consuming site is a Markdown document |
| `180-S` | a guarded MCP operation | `B3` — no server, no owner, no registration |
| `176-S` (retired; re-harvested after `185-S`+`187-S`) | an MCP parity boundary for the gate | `B6` — the gate is CLI-only |
| `180-S` | a callable the agent invokes instead of raw CLI argv | `C2` — inline argv exposed in prose |

`internal/cli/cli.go` (`Run(argv []string, stdout, stderr io.Writer) int`,
invoked by `cmd/gsd/main.go`) currently dispatches across eighteen top-level
command branches (`home`, `version`, `install`/`deploy`,
`update`/`self-update`, `verify-workspace`, `test-graph`, `gate`, `shipment`,
`telemetry`, `harness`, `routing`, `bundle`, `eval`, `setup-vscode`,
`setup-copilot-cli`, `setup-claude`, `setup-codex`, plus `help`/`--help`/`-h`).
There is **no `op` operation namespace and no `mcp` server subcommand at all**,
and no `internal/ops/` package exists.

This unit builds the missing producer once in Go (`internal/ops/` + `gsd op` +
`gsd mcp`), bound to the shipped findings of spike `182-S`
(`docs/spikes/2026-09-18-gsd-operation-transport-findings.md`,
`COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27`)
and deliberation `046-DL` (`docs/decisions/2026-10-28-operation-substrate-parity-projection-deliberation.md`,
resolving stash `E171A457`), so the downstream foundation (`185-S` / `179-F`)
and consumer units (`186-S`, `178-S`, `180-S`) build on one verified substrate.

## The reframe this foundation encodes

A Markdown agent does not execute an argument vector. A model composes a shell
string from the document's prose. That is why attempt-08 `A1` on `178-S` is
unfixable in the agent surface: `--` cannot terminate an argument vector that
does not exist.

The substrate's contract is therefore not "make the agent escape the value
correctly". It is:

> **The agent never receives the value.** It passes an *identifier* to an
> operation; the operation resolves, validates and applies the sensitive value
> entirely inside Go (`internal/ops/`). A value the agent never holds is a
> value the agent cannot mis-escape.

## Contract (bound to `182-S` F1–F7 and `046-DL` / `E171A457`)

A **safe operation** is a Go handler in `internal/ops/` (`package ops`) that:

1. takes typed parameters (`map[string]any` validated against the operation's
   declared `[]ParamSpec` schema — name, type `string|integer|boolean`,
   required flag, description — rejecting unknown, missing-required, or
   wrong-typed parameters before handler invocation) and returns a typed
   `OperationResult` struct carrying an explicit `Outcome` token (`string`),
   `OK` (`bool`), `Code` (`string`), `Message` (`string`), and structured `Data`
   (`map[string]any`) — never an unstructured prose string for the caller to
   re-parse;
2. is registered exactly once in a concurrency-safe `Registry` under a
   `(Namespace, Name)` pair (`CanonicalName() == "<namespace>_<name>"`), with
   duplicate or malformed registrations rejected fail-closed;
3. declares an explicit boolean projection flag `MCP bool` (defaulting to
   `false` per `182-S` F7), so an operation is exposed over MCP only when
   explicitly flagged `MCP: true`;
4. is reachable through the **CLI transport** (`gsd op`) for every registered
   operation, and through the **MCP transport** (`gsd mcp`) for every
   registered operation projected with `MCP: true`, derived from that single
   registration.

**CLI transport (`gsd op`).** Added to `internal/cli/cli.go` as `runOp`,
following the established `runGate` / `runHarness` / `runRouting` subcommand
convention:

* `gsd op list [--json]` — enumerates every registered operation in deterministic
  sorted order (`CanonicalName`), including `namespace`, `name`, `canonical_name`,
  `description`, `params` (ordered parameter specs), and `mcp` (`bool`).
* `gsd op allowlist [--json]` — returns the deterministic sorted MCP projection
  `allowlist = sorted({ op.CanonicalName() : op.MCP == true })` (F5, F7).
* `gsd op run <namespace> <operation> [--<param> <value> ...] [--json]` (and the
  direct shorthand `gsd op <namespace> <operation> [--<param> <value> ...] [--json]`)
  — validates flags against the operation's `[]ParamSpec`, invokes the registered
  Go handler, writes the structured `OperationResult` (JSON when `--json` is
  passed or deterministic key/outcome summary), and exits `0` when `Result.OK`
  is `true` and non-zero (`1` on operation refusal/failure, `2` on usage/unknown
  operation/parameter validation error).

**MCP transport (`gsd mcp`, bound from `182-S` F1–F4, F6, F7).** A
zero-dependency, hand-rolled JSON-RPC 2.0 over stdio MCP server inside the
existing `gsd` binary (`gsd mcp`, implemented in `internal/ops/mcp.go` and
dispatched via `runMCP` in `internal/cli/cli.go`):

* Adds **0 new Go module dependencies** and preserves the `go 1.24.0` floor and
  single-binary distribution contract (`go.mod` remains unchanged at
  `gopkg.in/yaml.v3` and `modernc.org/sqlite`; `182-S` F1–F3, F6).
* Implements the closed JSON-RPC 2.0 stdio surface demonstrated in `182-S`:
  `initialize`, `notifications/initialized`, `tools/list`, `tools/call`, and
  JSON-RPC error replies (`-32601` method/tool not found, `-32602` invalid
  params, `-32700` parse error, `-32600` invalid request).
* **F7 Fail-Closed Projection & Wildcard Refusal**:
  * `tools/list` returns **only** operations registered with `MCP: true`, in
    sorted order, with `inputSchema` (`type: "object"`, `properties`, `required`)
    generated directly from the operation's `[]ParamSpec`.
  * `tools/call` invokes the **identical registered handler** for an operation
    with `MCP: true` and formats the `OperationResult` as an MCP tool result
    (`content: [{"type": "text", "text": ...}]`, `structuredContent`, `isError: !res.OK`).
  * For a registered operation with `MCP: false` **or** an unknown tool name,
    `tools/call` fails closed with JSON-RPC error code `-32601` and message
    `"NOT CALLABLE: <name>"` (`182-S` F7).
  * If a wildcard `"*"` tool authority override is supplied (via `GSD_MCP_ALLOW`
    or `--allow`), `gsd mcp` refuses to start, prints
    `wildcard tool authority rejected` to stderr, and exits `2` (`182-S` F7).

**Parity & Allowlist Authority (`046-DL` / `E171A457`, F5 + F7).** Reconciles
the `184-S` parity rule with the `182-S` F7 per-tool projection allowlist:

1. **CLI completeness**: Every registered operation (`MCP: true` and `MCP: false`)
   is present in `gsd op list` and callable via `gsd op run` / `gsd op <ns> <name>`.
2. **Projected CLI/MCP parity**: The MCP `tools/list` tool set and each tool's
   `inputSchema.properties` keys + `required` parameter names equal the registry's
   `MCP: true` projection (`gsd op allowlist` and projected `gsd op list` entries)
   via `reflect.DeepEqual`, and invoking any projected operation via `gsd op` and
   via `gsd mcp` `tools/call` returns identical `OperationResult` payloads.
3. **Fail-closed non-projected refusal**: Every registered operation with
   `MCP: false` (and every unregistered operation name) is absent from
   `tools/list` and returns JSON-RPC `-32601` `"NOT CALLABLE: <name>"` on
   `tools/call`.
4. **`.mcp.json` allowlist drift gate**: After ACTIVATE, `.mcp.json` registers
   `mcpServers.gsd` (`type: "stdio"`, `command: "gsd"`, `args: ["mcp"]`,
   `tools: [...]`) whose `tools` array equals `gsd op allowlist` (`[]` at
   Foundation-1 bootstrap before domain operations land, never `["*"]`, and
   never containing a name absent from `gsd op allowlist`).

## Requirements Trace

| Requirement | Source | Implementation Unit(s) |
|---|---|---|
| Typed `OperationResult`, `ParamSpec` (`string`, `integer` with exact integral JSON number normalization, `boolean`), and parameter validation in `internal/ops/` | Decision `D1`, `182-S` F5/F7, `046-DL` | `U1` (`214.001-T`) |
| Concurrency-safe `Registry` (`Register` with reserved-namespace guard, `Get`, `LookupCanonical`, `List`, `ProjectionAllowlist`, `Invoke`) with `MCP` default `false` in `internal/ops/` | Decision `D1`, `182-S` F5/F7, `046-DL` | `U2` (`214.002-T`) |
| `gsd op` CLI dispatch (`list`, `allowlist`, `run`, `<ns> <op>`, `--<kebab>` to `<snake>` flag mapping, `RunWith` injection) in `internal/cli/` without altering existing 18 commands | Decision `D1`, `182-S` F5 | `U3` (`214.003-T`) |
| Zero-dependency hand-rolled JSON-RPC 2.0 stdio MCP server (`gsd mcp`, `ServeMCP`, `MCPUsage`, F7 `-32601 NOT CALLABLE` refusal, startup rejection of `"*"` wildcard and unprojected `--allow`/`GSD_MCP_ALLOW` tokens) preserving `go 1.24.0` and `go.mod` | `182-S` F1–F4, F6, F7 | `U4` (`214.004-T`) |
| Reconciled CLI/MCP projection parity (`PARITY_HELD` / `PARITY_BROKEN`) integration suite + dual-state activation contract test in `internal/verifyworkspace/` | Decision `D1`, `182-S` F5/F7, `E171A457` / `046-DL` | `U5` (`214.005-T`) |
| Atomic 6-file ACTIVATE commit (`.mcp.json`, `_ship` & `_stage` templates + mirrors, `.gsd/harness-manifest.yaml`) + 8-step index-snapshot checksum gate + `.mcp.json` allowlist drift verification | Decision `D2`, `D11`, `182-S` F4/F7 | `U6` (`214.006-T`) |

## Composed-state check

| Field | Value |
|---|---|
| Pass state | `PARITY_HELD` — (1) every registered operation is reachable via `gsd op`, (2) `gsd mcp` `tools/list` and `tools/call` match the `MCP: true` registry projection (`gsd op allowlist`) with identical parameter names/schemas and identical handler outcomes, (3) every `MCP: false` and unknown operation is omitted from `tools/list` and refused on `tools/call` with `-32601` `NOT CALLABLE: <name>` and wildcard `"*"` or unprojected authority overrides are rejected at startup, and (4) at ACTIVATE, `.mcp.json` `mcpServers.gsd.tools` equals `gsd op allowlist` |
| Fail state | `PARITY_BROKEN` — any registered operation unreachable on `gsd op`; any `MCP: true` operation missing from `gsd mcp` or having divergent parameter names or result; any `MCP: false` or unknown operation exposed in `tools/list` or callable via `tools/call`; wildcard `"*"` or unprojected override accepted; or `.mcp.json` `mcpServers.gsd.tools` drifting from `gsd op allowlist` |
| Producer | the operation registry and dual transports in `internal/ops/` and `internal/cli/` (`U1`, `U2`, `U3`, `U4`) |
| Consumer | the CLI/MCP parity and activation contract test suite (`U5`); downstream, every operation-invoking agent surface |
| Activation commit | `U6` (`214.006-T`) |

`PARITY_HELD` is reachable both over test registries populated with projected
(`MCP: true`) and CLI-only (`MCP: false`) operations and over the initial
production `DefaultRegistry()` (where zero domain operations are registered yet,
so `gsd op allowlist` and `.mcp.json` `mcpServers.gsd.tools` are both `[]`),
and it remains checkable as operations are added by `185-S`, `186-S`, `178-S`,
and `180-S`.

## Rollout

**PREPARE (inert).** `U1` (`214.001-T`), `U2` (`214.002-T`), `U3` (`214.003-T`),
`U4` (`214.004-T`), and `U5` (`214.005-T`). Inert means no existing CLI command
changes behaviour, no agent path invokes `gsd op`, no MCP server is registered
in `.mcp.json`, and no agent, skill, policy or registry entry directs anything
to the namespace. Live workspace behaviour for all 18 existing `gsd` commands
is byte-identical before and after every PREPARE task, `go test ./...` passes
at the end of every task commit, and `go.mod` / `go.sum` are untouched.

**VERIFY.** `U5` (`214.005-T`) and the pre-commit phase of `U6` (`214.006-T`):
every `P004:` RED assertion for `U1`–`U4` observed failing at `T2`/`T3` and
observed passing on task completion, `PARITY_HELD` green across both `gsd op`
and `gsd mcp` in `U5`, `go.mod` confirmed unchanged (`go 1.24.0`, zero added
modules), and the dual-state activation contract test in `U5` observed failing
when run in strict post-activation mode (`GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1`)
prior to `U6` and passing after `U6`.

**ACTIVATE.** `U6` (`214.006-T`) — **one task, one commit** across **five
declared activation surfaces**: register the `gsd` server in `.mcp.json`
(`"type": "stdio"`, `"command": "gsd"`, `"args": ["mcp"]`, `"tools": []`), and
state the operation-invocation contract in
`templates/agents/_ship.agent.md.tmpl`,
`templates/agents/_stage.agent.md.tmpl` and **both** installed mirrors
(`.github/agents/_ship.agent.md`, `.github/agents/_stage.agent.md`),
simultaneously.

> Sequential task edges are **not** atomic. An edge from task *A* to task *B*
> permits a commit between them, and therefore a reachable state in which the
> server is registered but the agents do not know the contract, or one mirror
> has drifted from its template. Every surface that must not disagree is in
> this one task.

**Manifest parity is part of that same atomic unit (decision `D11`).** Both
installed mirrors — `.github/agents/_ship.agent.md` and
`.github/agents/_stage.agent.md` — are **manifest-tracked installed
artifacts**: `.gsd/harness-manifest.yaml` carries an `artifacts:`
entry for each, recording a `sha256` of its pre-activation content. The two
templates are **not** tracked — the manifest tracks no template — and
`.mcp.json` is **not** tracked either (and `go.mod` is untouched because the
hand-rolled transport adds zero dependencies), so the ACTIVATE commit refreshes
**exactly two** manifest entries while touching **five declared activation
surfaces**, and therefore contains **exactly six files**: `.mcp.json`,
`templates/agents/_ship.agent.md.tmpl`,
`templates/agents/_stage.agent.md.tmpl`, `.github/agents/_ship.agent.md`,
`.github/agents/_stage.agent.md` and `.gsd/harness-manifest.yaml`. In
the **same commit** and the **same rollback unit**, rewrite each of those two
checksums to the `sha256` of the installed file *as written by this commit*
(over raw LF bytes), then **verify checksum parity** under the index-bound
fail-closed contract below. A commit that states the invocation contract in
either mirror without its manifest refresh leaves the manifest asserting a
digest of a file the same commit has already rewritten — an installed-artifact
parity hole — and is an **immediate revert**, not a fixup commit. The manifest
refreshes are **commit members, not activation surfaces**: they add no
transport, no command, no server registration and no contract clause, the
declared activation-surface count stays **five**, and they change no surface
count stated anywhere in this plan. `git revert` of the single ACTIVATE commit
restores **all six commit members** — the two mirrors, the two templates,
`.mcp.json` **and** both manifest checksums — together. This binds a **future
implementation commit**; it authorizes no staging-time edit to the live
manifest, and none has occurred.

**Fail-closed verification bound to the exact index snapshot, not generic
`verify-workspace`.** Parity is adjudicated by a verification step this unit
owns, run **after all commit members are staged and before the commit is
created**, and bound to the **exact index snapshot the commit will record**.
The generic `verify-workspace` command is **not** that gate: it reports
whole-workspace install state read from the working tree, it does not
adjudicate a named staged digest against a named `artifacts:` entry, and its
exit status is therefore not a checksum assertion. The owned step:

1. **Asserts the staged set is exactly the intended commit members.**
   `git diff --cached --name-only` equals, as a set, the six members
   enumerated above — `.mcp.json`, the two agent templates, the two installed
   mirrors and `.gsd/harness-manifest.yaml`. A **missing** member, an
   **extra** staged path, or a **duplicate** entry each fails.
2. **Rejects any unstaged difference for those members.** `git diff
   --name-only --` restricted to the six members must be empty, and none may
   be untracked. If the working tree differs from the index for any commit
   member, the bytes verified are not the bytes committed, and the step fails
   rather than verifying the wrong content.
3. **Hashes the installed artifacts from the index.** For each of the two
   touched installed mirrors, recompute SHA-256 over the **staged blob read
   as `:<path>`** (`git cat-file -p :.github/agents/_ship.agent.md`,
   `git cat-file -p :.github/agents/_stage.agent.md`) — never a working-tree
   read.
4. **Parses the manifest from the index too**, as
   `:.gsd/harness-manifest.yaml`, so the entries compared against are
   the entries this commit records rather than any the working tree may hold.
5. **Adjudicates the entry set totally.** For each touched installed mirror
   there is **exactly one** `artifacts:` entry whose literal `path` matches;
   its `primitive` and `template` metadata are exactly as required and
   unchanged by this commit; and its `checksum` equals the digest from (3)
   byte-for-byte. A **missing** entry, an **extra** entry — any `artifacts:`
   entry this commit adds or removes — a **duplicate** `path`, a **metadata**
   divergence, or a **checksum** mismatch each fails. This activation installs
   no new artifact — `.mcp.json` and both templates stay untracked — so **no
   new entry is required here**; where a future activation does install one,
   the same step asserts the new entry exists with exact `path`, `template`
   and `primitive` values before comparing its checksum.
6. **Records the index identity and forbids re-staging.** Record the index
   identity with `git write-tree` immediately after (5) passes, then create the
   commit with **no intervening index mutation** — no `git add`, `git rm`,
   `git stash`, checkout or restore. `git commit -a` and path arguments to
   `git commit` are **prohibited**, because both re-stage content after
   verification and would commit bytes the gate never adjudicated.
7. **Fails closed before the commit exists.** Steps (1)-(6) all run *before*
   the commit is created, so any failure among them, any unreadable input, or
   any digest mismatch **exits non-zero and the commit is not created**. This
   is the whole of the pre-commit gate.
8. **Adjudicates acceptance after the commit is created.** The commit is then
   created normally; this step does **not** prevent its creation and claims no
   such power. Immediately afterwards, compare `git rev-parse HEAD^{tree}`
   against the tree recorded in (6). On a match the activation is accepted. On
   a **mismatch** the commit records a tree the gate never adjudicated, so the
   activation is **NOT ACCEPTED and NOT PUBLISHABLE**: it **blocks the push**,
   blocks every downstream state token, verdict, manifest advance and handoff
   that would otherwise depend on this activation, and the local commit **must
   be reverted or corrected, and the whole contract re-run, before any further
   step proceeds**.

## Implementation Units

### Unit U1 (`214.001-T` — PREPARE): Typed `OperationResult`, `ParamSpec`, and strict parameter validation in `internal/ops/`

* **Phase**: PREPARE (inert, test-first RED -> GREEN)
* **Size / Complexity**: `S` / `medium`
* **Harness Surface**: `harness-surface:harness-architect` (touches production Go code in `internal/ops/`)
* **File Budget**: `internal/ops/types.go`, `internal/ops/types_test.go`
* **Changes**:
  * Define `ParamType` (`ParamString = "string"`, `ParamInt = "integer"`, `ParamBool = "boolean"`), `ParamSpec` (`Name`, `Type`, `Required`, `Description`), and `OperationResult` (`Outcome string`, `OK bool`, `Code string`, `Message string`, `Data map[string]any`) in `internal/ops/types.go`.
  * Implement `ValidateResult(res OperationResult) error` (rejecting an empty `Outcome` token) and `ValidateParams(specs []ParamSpec, raw map[string]any) (map[string]any, error)`:
    * Fails closed (`Code: "INVALID_PARAMS"`) on any missing required parameter, any unknown parameter key not declared in `specs`, or any wrong-typed value.
    * Normalizes integral JSON numbers (`int`, `int64`, `json.Number`, or `float64` with zero fractional part within `int` bounds) to `int` for `ParamInt` while rejecting fractional floats (`1.5`), `NaN`/`Inf`, strings, or booleans so CLI and MCP callers deliver identical Go types (`string`, `int`, `bool`) to operation handlers.
  * Author table-driven unit tests in `internal/ops/types_test.go` covering `OperationResult` JSON round-trip, empty `Outcome` rejection, and `ValidateParams` across valid, missing-required, unknown-key, fractional-float, and wrong-type inputs.
* **Verification**: `go test ./internal/ops/...` and `go test ./...` pass with zero regressions.
* **Execution Posture**: Test-first (RED generated/observed first per P-004, then turned GREEN within `U1` so `go test ./...` passes at the commit boundary).

### Unit U2 (`214.002-T` — PREPARE): Concurrency-safe operation `Registry` and `ProjectionAllowlist` in `internal/ops/`

* **Phase**: PREPARE (inert, test-first RED -> GREEN)
* **Size / Complexity**: `S` / `medium`
* **Harness Surface**: `harness-surface:harness-architect` (touches production Go code in `internal/ops/`)
* **File Budget**: `internal/ops/registry.go`, `internal/ops/registry_test.go`
* **Changes**:
  * Define `OperationFunc func(ctx context.Context, params map[string]any) (OperationResult, error)`, `OperationSpec` (`Namespace`, `Name`, `Description`, `Params []ParamSpec`, `MCP bool` defaulting to `false`, `Handler OperationFunc`), and concurrency-safe `Registry` (plus `NewRegistry()` and `DefaultRegistry()`) in `internal/ops/registry.go`.
  * Implement `CanonicalName() string` (`"<namespace>_<name>"`), `Register(spec OperationSpec) error`:
    * Validates non-empty lowercase alphanumeric/hyphen/underscore `Namespace` and `Name`;
    * Rejects reserved `gsd op` CLI subcommand tokens (`"list"`, `"allowlist"`, `"run"`, `"help"`) as `Namespace` names so `gsd op <namespace> <name>` dispatch is unambiguous;
    * Rejects nil `Handler`, non-canonical `ParamSpec.Name` (each `ParamSpec.Name` must be non-empty lowercase `snake_case` `[a-z][a-z0-9_]*` with no hyphens, and must not use reserved CLI control flag names `"json"` or `"help"`), duplicate `ParamSpec.Name`, duplicate `(Namespace, Name)` registrations, or duplicate `CanonicalName()` collisions (e.g., `(Namespace="a_b", Name="c")` vs `(Namespace="a", Name="b_c")`, which both produce `"a_b_c"`) fail-closed so `LookupCanonical`, `--<kebab-case>` to `<snake_case>` CLI flag normalization, and MCP dispatch remain 1-to-1 and unambiguous.
  * Implement `Get(namespace, name string)`, `LookupCanonical(canonical string)`, `List() []OperationSpec` (deterministic sorted order by `CanonicalName()`), `ProjectionAllowlist() []string` (`sorted({ op.CanonicalName() : op.MCP == true })`), and `Invoke(ctx, namespace, name, params)` / `InvokeCanonical(ctx, canonical, params)` (which run `ValidateParams` before calling `Handler` and enforce non-empty `Outcome`).
  * Author unit tests in `internal/ops/registry_test.go` verifying registration validation, reserved-namespace rejection, canonical `snake_case` and reserved-param (`"json"`, `"help"`, hyphenated `"max-len"`) rejection, duplicate `(Namespace, Name)` and canonical-name collision rejection (`("a_b","c")` vs `("a","b_c")`), default `MCP: false`, deterministic `List()` and `ProjectionAllowlist()` sorting, and `Invoke` parameter validation.
* **Verification**: `go test ./internal/ops/...` and `go test ./...` pass with zero regressions.
* **Execution Posture**: Test-first (RED -> GREEN within `U2`).

### Unit U3 (`214.003-T` — PREPARE): `gsd op` CLI namespace dispatch and `RunWith` injection in `internal/cli/`

* **Phase**: PREPARE (inert, test-first RED -> GREEN)
* **Size / Complexity**: `M` / `medium`
* **Harness Surface**: `harness-surface:harness-architect` (modifies `internal/cli/`)
* **File Budget**: `internal/cli/cli.go`, `internal/cli/op.go`, `internal/cli/op_test.go`
* **Changes**:
  * In `internal/cli/cli.go`:
    * Add `RunWith(argv []string, stdin io.Reader, stdout, stderr io.Writer, reg *ops.Registry) int` as the unified dependency-injected CLI entrypoint (falling back to `os.Stdin` when `stdin == nil` and `ops.DefaultRegistry()` when `reg == nil`), with `Run(argv []string, stdout, stderr io.Writer) int` delegating directly to `RunWith(argv, os.Stdin, stdout, stderr, ops.DefaultRegistry())`.
    * Add `gsd op` to `const Usage`, define `const OpUsage`, and wire `case "op": return runOp(rest, stdout, stderr, reg)`.
  * In `internal/cli/op.go`, implement `runOp`:
    * `gsd op help` / `--help` / `-h` -> prints `OpUsage` and exits `0`.
    * `gsd op list [--json]` -> outputs all registered operations in sorted order (`namespace`, `name`, `canonical_name`, `description`, `params`, `mcp`), exiting `0`.
    * `gsd op allowlist [--json]` -> outputs `reg.ProjectionAllowlist()` (`[]string`), exiting `0`.
    * `gsd op run <namespace> <name> [--<param> <val> ...] [--json]` and shorthand `gsd op <namespace> <name> [--<param> <val> ...] [--json]`:
      * Normalizes CLI flag names by accepting both `--<snake_case>` (e.g. `--max_len`) and `--<kebab-case>` (e.g. `--max-len`, converting `-` to `_`) when matching `ParamSpec.Name`, and supports both `--flag value` and `--flag=value`.
      * Parses typed flag values (`string`, `integer` via `strconv.Atoi`, `boolean` via `strconv.ParseBool`) and rejects unknown flags, missing flag values, duplicate flags, or malformed literals with exit code `2` without invoking the handler.
      * Invokes `reg.Invoke`, writes the `OperationResult` (JSON when `--json` is passed, or `<Outcome>: <Message>`), and exits `0` when `res.OK` is `true` and `1` when `res.OK` is `false`.
  * Author unit tests in `internal/cli/op_test.go` testing `gsd op list`, `gsd op allowlist`, `gsd op run`, shorthand `gsd op <ns> <op>`, `--max-len` kebab-to-snake flag normalization, unknown/malformed flag exit code `2`, and verifying that existing commands (`version`, `home`, `help`) are unchanged.
* **Verification**: `go test ./internal/cli/...` and `go test ./...` pass with zero regressions.
* **Execution Posture**: Test-first (RED -> GREEN within `U3`).

### Unit U4 (`214.004-T` — PREPARE): Hand-rolled JSON-RPC 2.0 stdio MCP server (`gsd mcp`) in `internal/ops/` and `internal/cli/`

* **Phase**: PREPARE (inert, test-first RED -> GREEN)
* **Size / Complexity**: `M` / `medium` (de-risked by shipped spike `182-S` prototype and F1–F7 findings)
* **Harness Surface**: `harness-surface:harness-architect` (modifies `internal/ops/` and `internal/cli/`)
* **File Budget**: `internal/ops/mcp.go`, `internal/ops/mcp_test.go`, `internal/cli/cli.go`
* **Changes**:
  * Implement the zero-dependency hand-rolled JSON-RPC 2.0 over stdio MCP server in `internal/ops/mcp.go` (`ServeMCP(ctx context.Context, reg *Registry, in io.Reader, out, errOut io.Writer, allowOverride string) int`):
    * **Projection authority & fail-closed startup override check (`182-S` F7 + `046-DL`)**:
      * `reg.ProjectionAllowlist()` (`op.MCP == true`) is the authoritative set of MCP-callable tools.
      * If `allowOverride` (from `--allow` or `os.Getenv("GSD_MCP_ALLOW")`) is non-empty, trim each comma-separated token: if any token is `"*"` (wildcard), write `"wildcard tool authority rejected\n"` to `errOut` and return exit code `2` without serving requests; if any token is not present in `reg.ProjectionAllowlist()` (an `MCP: false` or unknown operation, `182-S` F7(2)), write `"unprojected tool authority rejected: <token>\n"` to `errOut` and return exit code `2`.
    * Handles line-delimited JSON-RPC 2.0 frames over `bufio.Scanner` (with bounded 1 MiB max token buffer):
      * `initialize` -> returns JSON-RPC result with `protocolVersion: "2024-11-05"`, `capabilities: {"tools": {}}`, `serverInfo: {"name": "gsd", "version": "1.0.0"}`;
      * `notifications/initialized` (or any notification without `id`) -> no response frame;
      * `tools/list` -> returns sorted tools from `reg.ProjectionAllowlist()` (`op.MCP == true`), with each tool's `name` (`op.CanonicalName()`), `description`, and `inputSchema` (`type: "object"`, `properties` map keyed by `ParamSpec.Name` with `type` and `description`, and sorted `required` slice);
      * `tools/call` -> if `params.name` is not a registered operation with `MCP == true` (including any registered `MCP: false` operation or unknown tool name), returns JSON-RPC error `-32601` with message `"NOT CALLABLE: <name>"`; otherwise validates `params.arguments` via `ValidateParams` (returning JSON-RPC error `-32602` on invalid params), calls the registered handler, and returns the MCP tool result (`content: [{"type": "text", "text": ...}]`, `structuredContent: res`, `isError: !res.OK`);
      * Any other method -> returns JSON-RPC error `-32601` `"Method not found: <method>"`; malformed JSON -> `-32700` `"Parse error"`.
  * In `internal/cli/cli.go`:
    * Add `gsd mcp` to `const Usage`, define `const MCPUsage`, and wire `case "mcp": return runMCP(rest, stdin, stdout, stderr, reg)`.
    * `runMCP` handles `help`/`--help`/`-h` (prints `MCPUsage`, exits `0`), parses optional `--allow <val>` / `--allow=<val>` (exiting `2` on missing value or unknown arguments), and invokes `ops.ServeMCP`.
  * Author unit tests in `internal/ops/mcp_test.go` covering `initialize`, `tools/list`, `tools/call` on `MCP: true` vs `MCP: false` (`-32601 NOT CALLABLE`) vs unknown tool (`-32601 NOT CALLABLE`), invalid params (`-32602`), wildcard `"*"` startup exit code `2`, and unprojected `--allow` token exit code `2`.
* **Verification**: `go test ./internal/ops/... ./internal/cli/...` and `go test ./...` pass; `git diff -- go.mod go.sum` is empty.
* **Execution Posture**: Test-first (RED -> GREEN within `U4`).

### Unit U5 (`214.005-T` — VERIFY PREPARE): CLI/MCP projection parity suite (`PARITY_HELD`) and dual-state activation contract test

* **Phase**: PREPARE / VERIFY (test-only unit)
* **Size / Complexity**: `S` / `medium`
* **Harness Surface**: `harness-surface:none` (100% test-only file budget)
* **File Budget**: `internal/cli/op_mcp_parity_test.go`, `internal/verifyworkspace/operation_substrate_contract_test.go`
* **Changes**:
  * Author `internal/cli/op_mcp_parity_test.go` implementing the full `182-S` F5 + `046-DL` (`E171A457`) parity and authority suite through `cli.RunWith`:
    1. Populates an isolated `ops.NewRegistry()` with both projected (`MCP: true`, `spike/slug` with `title` required string and `max_len` optional integer) and CLI-only (`MCP: false`, `spike/unlisted`) operations;
    2. Runs `gsd op list --json` and `gsd op allowlist --json` through `cli.RunWith`, then starts `gsd mcp` through `cli.RunWith` (`initialize` -> `tools/list` -> `tools/call`);
    3. Asserts via `reflect.DeepEqual` that the MCP tool set and each tool's `inputSchema.properties` keys and `required` slice equal the `MCP: true` projection from `gsd op list` / `gsd op allowlist`, that every registered operation (`spike_slug` and `spike_unlisted`) is callable via `gsd op`, that calling `spike_slug` via `gsd op run spike slug --title "Hello Big World" --max-len 15 --json` and via `gsd mcp` `tools/call` returns identical `OperationResult` payloads (`PARITY_HELD`), and that `spike_unlisted` (`MCP: false`) and `spike_nonexistent` are absent from `tools/list` and refused by `tools/call` with `-32601` `"NOT CALLABLE: <name>"`;
    4. Also verifies `PARITY_HELD` against `ops.DefaultRegistry()` (`gsd op allowlist` == `tools/list` tool names).
  * Author `internal/verifyworkspace/operation_substrate_contract_test.go` (`TestOperationSubstrateActivationContract`):
    * Inspects `.mcp.json`, `templates/agents/_ship.agent.md.tmpl`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `.github/agents/_stage.agent.md`, and `.gsd/harness-manifest.yaml`.
    * **Dual-state atomic guard (preserving single-commit `U6` rollback)**:
      * Determines whether `"gsd"` is present in `.mcp.json` `mcpServers` (or whether `os.Getenv("GSD_REQUIRE_OP_SUBSTRATE_ACTIVE") == "1"`).
      * When inactive (pre-`U6` or after a single-commit `git revert` of `U6`) and `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE != "1"`: asserts that **none** of the four agent files carries a partial/orphaned `### Operation Substrate Invocation Contract` heading (rejecting partial activation) and that `.gsd/harness-manifest.yaml` checksums for `.github/agents/_ship.agent.md` and `.github/agents/_stage.agent.md` match on-disk LF bytes.
      * When active (post-`U6` or when `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE == "1"`): asserts that (a) `.mcp.json` `mcpServers.gsd` has `type == "stdio"`, `command == "gsd"`, `args == ["mcp"]`, and `tools` equal to `ops.DefaultRegistry().ProjectionAllowlist()` (never `"*"`), (b) all four agent files (`_ship` and `_stage` templates and installed mirrors) contain the `### Operation Substrate Invocation Contract` section with identical contract clauses, valid `MD001`/`MD025`/`MD041` heading hierarchy, and zero unresolved `{{VARIABLE}}` placeholders in the installed mirrors (and any `{{...}}` in templates present in `variables_used`), and (c) `.gsd/harness-manifest.yaml` checksums for `.github/agents/_ship.agent.md` and `.github/agents/_stage.agent.md` equal the SHA-256 of their on-disk LF bytes.
* **Verification**:
  * `go test ./internal/cli/... ./internal/verifyworkspace/...` passes in the pre-`U6` state;
  * Running `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1 go test ./internal/verifyworkspace/... -run TestOperationSubstrateActivationContract` is observed failing (RED) before `U6` and passing (GREEN) in `U6`.

### Unit U6 (`214.006-T` — ACTIVATE): Single-commit 6-file activation and 8-step index-snapshot checksum gate

* **Phase**: VERIFY + ACTIVATE
* **Size / Complexity**: `M` / `medium` (de-risked by explicit 6-file inventory, surgical insertion anchors, and 8-step index-snapshot verification contract)
* **Harness Surface**: `harness-surface:none` (touches exclusively the 6 non-code activation files in a single commit)
* **File Budget** (exclusively the 6 ACTIVATE commit members):
  1. `.mcp.json`
  2. `templates/agents/_ship.agent.md.tmpl`
  3. `templates/agents/_stage.agent.md.tmpl`
  4. `.github/agents/_ship.agent.md`
  5. `.github/agents/_stage.agent.md`
  6. `.gsd/harness-manifest.yaml`
* **Changes**:
  * **Pre-activation RED observation**: Run `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1 go test ./internal/verifyworkspace/... -run TestOperationSubstrateActivationContract` and observe it failing (RED) because `.mcp.json` and the four agent surfaces are not yet activated.
  * **Surgical edits across the 5 declared activation surfaces + 1 manifest file (6 commit members)**:
    1. In `.mcp.json`: add `"gsd": { "type": "stdio", "command": "gsd", "args": ["mcp"], "tools": [] }` under `"mcpServers"` using the file's 2-space indentation.
    2. In `templates/agents/_ship.agent.md.tmpl`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_ship.agent.md`, and `.github/agents/_stage.agent.md`: insert the `### Operation Substrate Invocation Contract (P-001 / D1)` subsection at the end of the `## Role Boundary (NON-NEGOTIABLE)` section (immediately before the next `## ` H2 heading in each file). Perform **targeted surgical insertion** on `.github/agents/_ship.agent.md` and `.github/agents/_stage.agent.md` (which are tracked in `.gsd/harness-manifest.yaml` with `primitive: 4`, `template: "global agent definition"` and carry dogfood-specific sections) rather than full-file template rendering, preserving LF (`\n`) line endings and introducing zero unresolved `{{VARIABLE}}` placeholders. The contract clause states that safety-critical operations registered in `internal/ops` are invoked by operation name (`gsd op <namespace> <operation>` on the CLI or the projected `<namespace>_<operation>` tool on `gsd mcp`), passing workspace identifiers rather than agent-interpolated shell strings, with MCP tool exposure governed by the fail-closed `MCP: true` registry projection (`gsd op allowlist` == `.mcp.json` `mcpServers.gsd.tools`).
    3. In `.gsd/harness-manifest.yaml`: update **only** the `checksum` fields of the existing `artifacts:` entries for `.github/agents/_ship.agent.md` and `.github/agents/_stage.agent.md` to the lowercase hex SHA-256 of their updated LF bytes (leaving `path`, `primitive: 4`, `template: "global agent definition"`, and all other manifest entries untouched).
  * **8-Step Index-Snapshot Pre-Commit & Post-Commit Gate**:
    * Stage the 6 files (`git add .mcp.json templates/agents/_ship.agent.md.tmpl templates/agents/_stage.agent.md.tmpl .github/agents/_ship.agent.md .github/agents/_stage.agent.md .gsd/harness-manifest.yaml`).
    * Execute Steps (1)–(7) of the fail-closed index-snapshot gate before `git commit` (verifying `git diff --cached --name-only` equals the exact 6 files, `git diff --name-only` on the 6 files is empty, hashing `:.github/agents/_ship.agent.md` and `:.github/agents/_stage.agent.md` via `git cat-file -p`, parsing `:.gsd/harness-manifest.yaml`, verifying exact checksum and metadata match, and recording `$tree = git write-tree`).
    * Create the single ACTIVATE commit with `git commit -m ...` (no `-a`, no path arguments) and immediately verify Step (8): `git rev-parse HEAD^{tree}` equals `$tree`.
* **Verification**:
  * Build the updated binary (`go build -o gsd.exe ./cmd/gsd`) and run `.\gsd.exe op list --json`, `.\gsd.exe op allowlist --json`, and `.\gsd.exe verify-workspace --workspace . --json` (all exit `0`).
  * Run `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1 go test ./internal/verifyworkspace/... -run TestOperationSubstrateActivationContract` and `go test ./...` (all pass).

## Tasks

| ID | Phase | Task | Size | Cx | Harness Surface |
|---|---|---|---|---|---|
| `214.001-T` (was `178.001-T`) | PREPARE | P1 U1 (PREPARE): typed `OperationResult`, `ParamSpec`, and strict parameter validation in `internal/ops/types.go` + `types_test.go` | S | medium | `harness-surface:harness-architect` |
| `214.002-T` (was `178.002-T`) | PREPARE | P1 U2 (PREPARE): concurrency-safe `Registry` and `ProjectionAllowlist` in `internal/ops/registry.go` + `registry_test.go` | S | medium | `harness-surface:harness-architect` |
| `214.003-T` (was `178.003-T`/`178.004-T`) | PREPARE | P1 U3 (PREPARE): `gsd op` CLI namespace dispatch (`list`, `allowlist`, `run`, `<ns> <op>`) and `cli.RunWith` in `internal/cli/` | M | medium | `harness-surface:harness-architect` |
| `214.004-T` (was `178.005-T`) | PREPARE | P1 U4 (PREPARE): hand-rolled JSON-RPC 2.0 stdio MCP server (`gsd mcp`) in `internal/ops/mcp.go` and `internal/cli/cli.go` per `182-S` findings | M | medium | `harness-surface:harness-architect` |
| `214.005-T` (was `178.003-T`) | VERIFY | P1 U5 (VERIFY): CLI/MCP projection parity suite (`op_mcp_parity_test.go`) and dual-state activation contract test (`operation_substrate_contract_test.go`) | S | medium | `harness-surface:none` |
| `214.006-T` (was `178.006-T`) | ACTIVATE | P1 U6 (ACTIVATE): single 6-file commit registering `.mcp.json`, `_ship`/`_stage` templates and mirrors, and manifest checksums under the 8-step index-snapshot gate | M | medium | `harness-surface:none` |

### Harvest, Sizing, and Downstream Topology Wiring Contract (`221-S` -> `185-S`)

1. **Feature & Task Creation (`ah-stage-sizing-v1` + `043-DL`)**:
   * Covering feature `214-F` is created with **zero** `harness-surface:*` labels (`FEATURE_DECLARES_SURFACE` guard).
   * Each task `214.001-T`..`214.006-T` is created under `--parent 214-F` using `backlogit`'s required 3-call sequence: (1) `backlogit add --type task ... --labels harness-surface:<value>` with no sizing params, (2) `backlogit update <id> --size <S|M> --size-source agent --size-ruleset-version ah-stage-sizing-v1`, and (3) `backlogit update <id> --complexity medium`.
2. **Shipment Assembly & `dag-root` Provenance (`221-S`)**:
   * Shipment `221-S` is created containing `214-F` and `214.001-T`..`214.006-T` and labeled `dag-root` (because its authorizing spike predecessor `182-S` has already shipped and been archived, making `221-S` the live root of the Track 1 foundation chain).
   * Stage preflight runs `gsd harness resolve --workspace . --shipment 221-S --json` (`HARNESS_READY`, exit 0), `gsd gate pipeline-topology --mode agent --shipment 221-S --phase pre_claim --json` (`PASS`, exit 0), and verifies `size_composition.unsized == 0` (`SC-B1`).
3. **Downstream `185-S` Predecessor Retargeting**:
   * During Stage Step 5, wire `185-S` (`179-F`, Precursor Foundation-2) to depend on `221-S` via `backlogit dep add 185-S 221-S --type blocks` (removing the obsolete dependency reference to archived `184-S` if present) and update the description notes on `185-S`, `186-S`, `178-S`, and `180-S` to record that Foundation-1 (`184-S`/`178-F`) has been re-harvested as `221-S` (`214-F`) following `182-S` `TRANSPORT_DECIDED`. Keep all backlog bookkeeping outside `U6`'s 6-file ACTIVATE commit.

## Dependency Graph

```text
U1 (214.001-T: internal/ops types & param validation)
  └──> U2 (214.002-T: internal/ops Registry & ProjectionAllowlist)
         └──> U3 (214.003-T: internal/cli gsd op dispatch & RunWith)
                └──> U4 (214.004-T: internal/ops + internal/cli gsd mcp stdio server)
                       └──> U5 (214.005-T: CLI/MCP parity & dual-state activation contract tests)
                              └──> U6 (214.006-T: single-commit 6-file ACTIVATE & index-snapshot gate)
```

Edges: `214.001-T` → `214.002-T` → `214.003-T` → `214.004-T` → `214.005-T` →
`214.006-T`. Serializing `U3` → `U4` eliminates any shared-file contention on
`internal/cli/cli.go` and ensures `go test ./...` passes cleanly at the end of
every single task commit.

### RED compilation and observation safety (Go `go test`)

Every code-bearing unit (`U1`–`U4`, labeled `harness-surface:harness-architect`)
undergoes Ship's `T2` (`harness-architect`) -> `T3` (`gsd harness verdict`)
expected-RED observation before task execution turns the tests GREEN within the
task commit. In `U5` (`harness-surface:none`), `TestOperationSubstrateActivationContract`
passes in default pre-activation mode (`go test ./...` remains GREEN after `U5`
commits) and fails deterministically when invoked with
`GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1` prior to `U6`, providing an explicit RED
observation immediately before `U6`'s 6-file ACTIVATE commit turns it GREEN.

## Decisions and Rationale

1. **Zero-dependency hand-rolled JSON-RPC 2.0 over stdio (`182-S` F1–F3, F6)**:
   Chosen over `github.com/modelcontextprotocol/go-sdk` v1.8.0 because the SDK
   forces a Go floor raise from `go 1.24.0` to `go 1.25.0`, adds 13 modules to
   `go.mod`, and grows the binary by +7.5 MB, whereas the hand-rolled stdio
   server adds 0 modules, keeps `go.mod` untouched, and adds ~60 KB to the binary.
2. **Projection-scoped CLI/MCP parity + fail-closed `MCP: false` refusal (`046-DL` / `E171A457`)**:
   Reconciles `PARITY_HELD` / `PARITY_BROKEN` with `182-S` Finding F7: every
   registered operation is reachable on `gsd op`, while `gsd mcp` exposes the
   exact `MCP: true` projection (`gsd op allowlist`) with identical parameter
   schemas and handler execution, and refuses `MCP: false` and unknown operations
   with JSON-RPC `-32601` `"NOT CALLABLE: <name>"`.
3. **Dual-state activation contract test in `U5` before the single 6-file ACTIVATE commit in `U6` (`D11` / Revision 4–7)**:
   Step 1 of the pre-commit index-snapshot gate asserts that
   `git diff --cached --name-only` for the `U6` ACTIVATE commit equals
   **exclusively** the 6 activation members (`.mcp.json`, two templates, two
   mirrors, and `.gsd/harness-manifest.yaml`). Placing
   `internal/verifyworkspace/operation_substrate_contract_test.go` in `U5` with a
   dual-state invariant (accepting either the complete pre-activation state or the
   complete post-activation state while rejecting any partial activation, and
   enforcing the post-activation state when `"gsd"` is present in `.mcp.json` or
   `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1` is set) keeps `U6` as a pure 1-task,
   1-commit 6-file activation whose single-commit `git revert` leaves
   `go test ./...` passing.

## Out of scope

* Any domain operation. `ensure-branch`, `p004-gate` and `checkpoint create`
  belong to `178-S`, the re-harvested `176-S` successor, and `180-S`, on top of
  `185-S`'s primitives.
* The safety primitives themselves (atomic write, path containment, fixed-argv
  exec, bounded reader) — `185-S` (`179-F`) owns them.
* Narrowing the `backlogit/*` tool wildcard. That is part of `180-S`'s
  activation, where the guarded operation it protects lands.

## Risks and Caveats

| # | Risk | Mitigation |
|---|---|---|
| R1 | Empty initial MCP tool allowlist at Foundation-1 ACTIVATE (`"tools": []` in `.mcp.json`) could be misread by an MCP host as a wildcard or cause startup errors | `182-S` F7 verified that `"tools": []` is an explicit empty array (zero callable tools) whereas `"*"` is the rejected wildcard; `gsd mcp` starts cleanly with an empty allowlist, returns `"tools": []` on `tools/list`, and refuses any `tools/call` with `-32601` `"NOT CALLABLE: <name>"`. |
| R2 | The `op` or `mcp` top-level command collides with an existing command in `internal/cli/cli.go` | All 18 existing command branches in `internal/cli/cli.go` are enumerated above; neither `op` nor `mcp` is among them. `U3`/`U4` assert existing commands are unchanged. |
| R3 | The activation task (`U6`) is the widest in the unit | It stays inside the 2-hour bound because the declared activation-surface count is fixed at **five** — **six** commit members once `.gsd/harness-manifest.yaml` is counted — and each edit is a bounded registration or contract statement. |
| R4 | Windows CRLF conversion on `.github/agents/_ship.agent.md` or `.github/agents/_stage.agent.md` causes SHA-256 mismatch against `.gsd/harness-manifest.yaml` | Write all template and mirror files with LF line endings and hash the staged index blobs (`git cat-file -p :<path>`) per Step 3 of the index-snapshot gate before committing. |

## Plan Hardening Signals

* **Public API, schema, or contract change**: **Present** — adds two top-level
  CLI subcommands (`gsd op` and `gsd mcp`) to `internal/cli/cli.go` and a new
  `internal/ops` Go package.
* **Security, auth, permission, or compliance-sensitive behavior**: **Present** —
  registers the `gsd` MCP stdio server in `.mcp.json` and enforces the F7
  per-tool authority allowlist (`MCP: false` default, `-32601` `NOT CALLABLE`
  refusal, and startup rejection of `"*"` wildcard tool authority).
* **Migration, backfill, destructive data/config action, or irreversible step**:
  **Absent** — additive package and configuration changes only; no data
  migration or destructive action.
* **External integration, operator checkpoint, or external dependency**:
  **Present** — `.mcp.json` integrates `gsd mcp` with MCP host environments;
  zero external Go module dependencies are added (`go.mod` unchanged).
* **High runtime, rollout, or rollback risk**: **Present** — the ACTIVATE
  commit touches five declared surfaces plus `.gsd/harness-manifest.yaml` (six
  commit members) and must satisfy the 8-step index-snapshot checksum gate.

Requires plan hardening: yes

## Runtime Verification and Closure

* **Changed Runtime Surfaces**:
  * `internal/ops/` (`types.go`, `registry.go`, `mcp.go`) — operation registry,
    typed result model, parameter validator, and JSON-RPC 2.0 stdio MCP server
    (`U1`, `U2`, `U4`).
  * `internal/cli/` (`cli.go`, `op.go`) — `gsd op` (`list`, `allowlist`, `run`,
    `<ns> <op>`) and `gsd mcp` CLI dispatch via `RunWith` (`U3`, `U4`).
  * `.mcp.json`, `templates/agents/_ship.agent.md.tmpl`,
    `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_ship.agent.md`,
    `.github/agents/_stage.agent.md`, `.gsd/harness-manifest.yaml` — activated
    in `U6`.
* **Runtime Verification Commands**:
  * `go test ./internal/ops/... ./internal/cli/... ./internal/verifyworkspace/...`
  * `go test ./...`
  * `go build -o gsd.exe ./cmd/gsd`
  * `.\gsd.exe op list --json` and `.\gsd.exe op allowlist --json`
  * `.\gsd.exe verify-workspace --workspace . --json`
  * `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1 go test ./internal/verifyworkspace/... -run TestOperationSubstrateActivationContract`
  * 8-step index-snapshot verification gate on the `U6` ACTIVATE commit (`git diff --cached --name-only`, `git cat-file -p :<path>` SHA-256 parity with `:.gsd/harness-manifest.yaml`, `git write-tree` == `git rev-parse HEAD^{tree}`).
* **Operational Closure**:
  * Post-merge closure artifact at `docs/closure/` with durable cascade-close or
    safe-close evidence, rollback trigger (any `.mcp.json` allowlist drift,
    manifest checksum mismatch, or `PARITY_BROKEN` failure in CI), single-commit
    `git revert` rollback procedure for the 6-file ACTIVATE commit, owner (`stage`
    for contract / `ship` for execution), and P-020 context compaction.

## Plan Hardening

### 1. Risk Triggers and Protected Invariants

Hardening is required (`Requires plan hardening: yes`) because this unit
introduces the `gsd op` and `gsd mcp` public execution surfaces, registers a
new MCP server in `.mcp.json`, and executes a 6-file atomic ACTIVATE commit
governed by `D11`.

Protected invariants:
* **INV-OPS-1 (Zero Added Dependencies / Go Floor Preserved)**: `go.mod` and
  `go.sum` MUST remain byte-for-byte unchanged (`go 1.24.0`, zero new modules).
* **INV-OPS-2 (Single Registry, Dual Transport Parity)**: Every operation is
  registered once in `internal/ops`. Every registered operation is reachable via
  `gsd op`; `gsd mcp` exposes the exact `MCP: true` projection (`gsd op allowlist`)
  with identical parameter schemas and handler execution.
* **INV-OPS-3 (Fail-Closed Tool Authority, F7)**: `OperationSpec.MCP` defaults
  to `false`. Any `MCP: false` operation and any unknown operation is omitted
  from `tools/list` and refused by `tools/call` with JSON-RPC `-32601`
  `"NOT CALLABLE: <name>"`. Wildcard `"*"` authority (`GSD_MCP_ALLOW=*` or
  `"tools": ["*"]`) is rejected fail-closed (exit code 2).
* **INV-OPS-4 (Atomic 6-File ACTIVATE & Index-Snapshot Gate, D11)**: The
  ACTIVATE commit in `U6` touches **exclusively** the 6 declared commit members
  (`.mcp.json`, two agent templates, two installed agent mirrors, and
  `.gsd/harness-manifest.yaml`), verified before commit via staged-blob hashing
  (`git cat-file -p :<path>`) and after commit via `git write-tree` ==
  `git rev-parse HEAD^{tree}`.

### 2. Reinforced Instructions and Prior Learnings Consulted

* `.github/instructions/strict-safety.instructions.md` — explicit
  `ProposedAction` / `ActionRisk` / `ActionResult` classification below.
* `docs/spikes/2026-09-18-gsd-operation-transport-findings.md` (`182-S` F1–F7) —
  hand-rolled stdio MCP server, projection rule, `NOT CALLABLE` default, wildcard
  rejection.
* `docs/decisions/2026-10-28-operation-substrate-parity-projection-deliberation.md`
  (`046-DL` / `E171A457`) — reconciled `PARITY_HELD` / `PARITY_BROKEN` over the
  `MCP: true` projection plus `MCP: false` fail-closed refusal.
* `docs/compound/2026-09-06-composed-workflow-protocol-state-machine-validation.md`
  — composed state machine reachability for `PARITY_HELD`.
* `docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md`
  — atomic template + mirror + manifest checksum updates in one commit.

### 3. Strict-Safety Action Classifications (`ProposedAction` / `ActionRisk` / `ActionResult`)

| ID | ProposedAction | ActionRisk | ActionResult |
|---|---|---|---|
| `PA-1` | **summary**: Add `internal/ops` package (`types.go`, `registry.go`, `mcp.go`), wire `gsd op` and `gsd mcp` subcommands (`RunWith`) into `internal/cli/cli.go` (`U1`–`U4`), and add the CLI/MCP parity and dual-state activation contract tests (`U5`).<br>**targets**: `internal/ops/types.go`, `internal/ops/registry.go`, `internal/ops/mcp.go`, `internal/cli/op.go`, `internal/cli/cli.go`, `internal/cli/op_mcp_parity_test.go`, `internal/verifyworkspace/operation_substrate_contract_test.go`<br>**change_kind**: local code edit / new CLI & stdio MCP surface (inert during PREPARE)<br>**rollback**: `git revert` of the PREPARE task commits; zero workspace config or manifest state affected<br>**approval_required**: false (pre-authorized under `DARK_MODE_ACTIVE` Option A scope; non-destructive additive PREPARE work) | `moderate` | `planned` |
| `PA-2` | **summary**: Register `"gsd"` MCP server in `.mcp.json` (`"tools": []`), surgically insert the Operation Substrate Invocation Contract into `_ship` and `_stage` templates and installed mirrors, and refresh both manifest checksums in a single 6-file ACTIVATE commit (`U6`).<br>**targets**: `.mcp.json`, `templates/agents/_ship.agent.md.tmpl`, `templates/agents/_stage.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `.github/agents/_stage.agent.md`, `.gsd/harness-manifest.yaml`<br>**change_kind**: rollout / contract & config activation<br>**rollback**: Single-commit `git revert` of the `U6` 6-file ACTIVATE commit restores all 6 files (including `.mcp.json` and both `.gsd/harness-manifest.yaml` checksums) atomically and returns the repo to the passing pre-activation state verified by `TestOperationSubstrateActivationContract`<br>**approval_required**: false (pre-authorized under `DARK_MODE_ACTIVE` Option A scope; guarded by the 8-step fail-closed index-snapshot verification gate) | `high` | `planned` |

### 4. Adversarial Failure-Mode Matrix

| # | Question | Answer |
|---|---|---|
| H1 | If an operation is registered with `MCP: true` but exposed by only one transport (or with mismatched parameter names), does anything catch it? | Yes — `TestOpMCPParity` (`U5`) enumerates the registry, compares `gsd op allowlist` and projected `gsd op list` parameter specs against `gsd mcp` `tools/list` via `reflect.DeepEqual`, and invokes each projected operation across both transports. |
| H2 | If an operation is registered with `MCP: false` (CLI-only), does the parity test fail or allow MCP invocation? | Neither — per `046-DL` (`E171A457`) and `182-S` F7, `TestOpMCPParity` (`U5`) asserts that `MCP: false` operations are reachable via `gsd op`, omitted from `gsd mcp` `tools/list`, and refused on `gsd mcp` `tools/call` with `-32601` `"NOT CALLABLE: <name>"`. |
| H3 | Can an agent reach a registered operation before ACTIVATE (`U6`)? | No. PREPARE (`U1`–`U5`) registers nothing in `.mcp.json` and states no contract in any agent surface. |
| H4 | Does the CLI transport change behaviour of the 18 existing `gsd` commands? | No. `U3` and `U5` assert the existing dispatch branches in `internal/cli/cli.go` are unchanged and that `op` and `mcp` are new, previously unused command tokens. |
| H5 | Can a caller pass a shell string through the operation boundary? | Parameters are validated against typed `[]ParamSpec` (`string`, `integer`, `boolean`) before handler entry, and the exec primitive in `185-S` takes an explicit argv slice (`exec.CommandContext`) with no shell. |
| H6 | Does the MCP server add any runtime dependency or raise the Go version floor? | No. Per `182-S` F1–F3 and F6, the hand-rolled JSON-RPC 2.0 stdio server uses only the Go standard library (`encoding/json`, `bufio`, `io`), adds 0 modules, and keeps `go 1.24.0` unchanged. |

### 5. Review-Gate Capability and Degraded-Mode Contract (P-012)

Before harvesting `U1`–`U6` into `backlogit`, this plan must pass `plan-review`
with literal `dispatch_mode:` and `decision: PASS` markers appended in
`## Plan Review` (and recorded in `docs/reviews/2026-09-18-operation-substrate-transport-plan-review.md`).
If any reviewer subagent returns an empty response or model-specific routing is
degraded, `plan-review` must record the P-012 status explicitly and complete the
rubric pass before emitting `decision: PASS`. Zero unresolved operator decisions
block execution.

## Plan Review

dispatch_mode: multi-agent
TOOL_OK: reviewer-subagent-dispatch
TOOL_DEGRADED: scope-boundary-auditor-subagent — empty response; inline rubric pass completed
Review artifact: `docs/reviews/2026-09-18-operation-substrate-transport-plan-review.md`

### Persona Coverage

| Persona | Identity File | Dispatch Mode | Cycle 1 Outcome | Cycle 2 Outcome |
|---|---|---|---|---|
| **Architecture Strategist** | `.github/agents/subagents/architecture-strategist.agent.md` | Subagent (`gpt-6.1-sol` anchor route) | `FAIL` (2 P1, 2 P2) | `PASS` (0 findings) |
| **Agent-Native Parity Reviewer** | `.github/agents/subagents/agent-native-parity-reviewer.agent.md` | Subagent | `PASS` (2 P3) | `PASS` (remediated) |
| **Security Lens Reviewer** | `.github/agents/subagents/security-lens-reviewer.agent.md` | Subagent | `PASS` (1 P3) | `PASS` (remediated) |
| **Constitution Reviewer** | `.github/agents/subagents/constitution-reviewer.agent.md` | Subagent | `FAIL` (2 P1, 2 P2, 1 P3) | `PASS` (0 blocking, 1 P3 fixed) |
| **Schema-CLI-Docs Coupling Reviewer** | `.github/agents/subagents/schema-cli-docs-coupling-reviewer.agent.md` | Subagent | `FAIL` (2 P1, 3 P2, 1 P3) | `PASS` (0 findings) |
| **Template Integrity Reviewer** | `.github/agents/subagents/template-integrity-reviewer.agent.md` | Subagent | `PASS` (1 P3) | `PASS` (remediated) |
| **Scope Boundary Auditor** | `.github/agents/subagents/scope-boundary-auditor.agent.md` | Subagent (empty response) -> Inline rubric pass | `PASS` (0 findings: 2-hour rule, width isolation after `U3->U4` serialization, and clean separation from `185-S` primitives verified) | `PASS` |

### Cycle 1 Findings & Remediation Ledger (Revision 6 -> Revision 7)

| ID | Sev | Raised By | Finding Summary | Remediation in Revision 7 |
|---|---|---|---|---|
| **F1** | **P1** | Constitution, Coupling | Standalone RED tasks (`U1`, `U3`) labeled `harness-surface:none` either could not compile without production stubs in `internal/ops/` (violating mixed-budget precedence) or left `go test ./...` failing at intermediate task commits (`Principle II`). | Restructured `U1`–`U4` as linear, self-contained `harness-surface:harness-architect` TDD slices (each compiling and passing `go test ./...` at its commit boundary) and `U5` (`214.005-T`) as a 100% test-only `harness-surface:none` parity and contract test unit. |
| **F2** | **P1** | Constitution, Coupling, Architecture | `U3`/`U4`/`U5` lacked a single unified dependency-injected CLI entrypoint for both `*ops.Registry` and `stdin io.Reader`, and parallel `U4`/`U5` edges collided on `internal/cli/cli.go`. | Defined `RunWith(argv []string, stdin io.Reader, stdout, stderr io.Writer, reg *ops.Registry) int` in `U3` and serialized the dependency graph linearly (`U1 -> U2 -> U3 -> U4 -> U5 -> U6`). |
| **F3** | **P1** | Architecture, Constitution, Coupling | Committing `operation_substrate_contract_test.go` as an unconditional post-activation assertion before `U6` meant a single-commit `git revert` of `U6`'s 6-file ACTIVATE commit left `go test ./internal/verifyworkspace/...` failing. | Moved `operation_substrate_contract_test.go` into `U5` with a dual-state atomic guard (accepting complete inactive or complete active state while rejecting partial activation, and enforcing active state when `"gsd"` is in `.mcp.json` or `GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1`), keeping `U6` as a pure 1-commit 6-file activation with clean single-commit `git revert`. |
| **F4** | **P1** | Architecture | Renaming Foundation-1 from archived `184-S` to `221-S` requires retargeting `185-S`'s `blocks` dependency from `184-S` to `221-S` at harvest time. | Added the `Harvest, Sizing, and Downstream Topology Wiring Contract (221-S -> 185-S)` section specifying `221-S` `dag-root` labeling, `185-S -> 221-S` `blocks` wiring, and description updates on `185-S`, `186-S`, `178-S`, and `180-S`. |
| **F5** | **P2** | Architecture, Parity, Security | `ServeMCP` `allowOverride` subset filtering could hide `MCP: true` tools or leave unprojected `--allow` entries unspecified at startup. | Made `reg.ProjectionAllowlist()` the authoritative MCP tool set and restricted `--allow` / `GSD_MCP_ALLOW` to fail-closed startup validation (rejecting `"*"` and any token not in `reg.ProjectionAllowlist()` with exit code `2`). |
| **F6** | **P2** | Coupling, Parity, Security | Specify `--<kebab-case>` to `<snake_case>` flag normalization (`--max-len` <-> `max_len`), reserved `gsd op` subcommand namespace rejection (`list`, `allowlist`, `run`, `help`), integral `ParamInt` JSON number validation, and `MCPUsage` / `--help` handling. | Incorporated into `U1` (`ValidateParams` integral `ParamInt`), `U2` (`Register` reserved-namespace guard), `U3` (`runOp` kebab-to-snake normalization and `OpUsage`), and `U4` (`MCPUsage` and `runMCP` flag parsing). |
| **F7** | **P2** | Constitution, Coupling, Template | Specify surgical section insertion anchors for the dogfood agent mirrors (`.github/agents/_ship.agent.md`, `.github/agents/_stage.agent.md`), placeholder/heading checks, `go build -o gsd.exe ./cmd/gsd` before CLI checks, and the `ah-stage-sizing-v1` 3-call harvest note. | Incorporated into `U5`, `U6`, `Tasks`, and `Runtime Verification and Closure`. |

### Gate Decision

Plan hardening was required (`Requires plan hardening: yes`) and satisfied via the `## Plan Hardening` section (`INV-OPS-1`..`INV-OPS-4`, `PA-1`/`PA-2` `ProposedAction`/`ActionRisk` classifications, and adversarial failure-mode matrix `H1`–`H6`). All Cycle 1 P1/P2/P3 findings were remediated in Revision 7 and verified by Cycle 2 re-review.

dispatch_mode: multi-agent
decision: PASS


