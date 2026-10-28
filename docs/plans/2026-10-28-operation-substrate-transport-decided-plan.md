---
title: "Decided plan: Foundation: agent-safe operation substrate — registry and dual transport"
doc_type: decided-plan
status: shipped
created: 2026-10-28
supersedes: docs/archive/plans/2026-09-18-operation-substrate-transport-plan.md
shipment: 221-S
feature: 214-F
tasks: [214.001-T, 214.002-T, 214.003-T, 214.004-T, 214.005-T, 214.006-T]
deliberation_id: "046-DL"
merge_commit: a0674c3f160e14ca9e83825a4202fec57ef6cb80
pr: 35
plan_review_verdict: PASS
---

# Decided plan: operation substrate (`221-S` / `214-F`)

Consolidated from plan revision 7 (hardened, 7-persona review, 2 cycles, verdict `PASS`; 7 Cycle 1 findings F1-F7 plus F8 remediated, none unresolved). The verbose original with its appended review is archived at `docs/archive/plans/2026-09-18-operation-substrate-transport-plan.md`; the standalone review is `docs/reviews/2026-09-18-operation-substrate-transport-plan-review.md`.

## Decision

Build the missing operation producer once in Go: `internal/ops/` (typed `OperationResult`, `ParamSpec`, concurrency-safe `Registry`) with two transports derived from one registry, the `gsd op` CLI namespace and a zero-dependency hand-rolled JSON-RPC 2.0 stdio MCP server (`gsd mcp`). The agent passes an identifier; Go resolves and validates the sensitive value, so the agent never holds it. Bound to spike `182-S` findings F1-F7 (`TRANSPORT_DECIDED`) and deliberation `046-DL` (stash `E171A457`).

* **Projection-scoped parity (`046-DL`)**: all registered operations reachable via `gsd op`; `gsd mcp` exposes exactly the `MCP: true` projection (`gsd op allowlist`) with identical schemas and handlers; `MCP` defaults to `false`; `MCP: false` and unknown tools are refused with `-32601` `NOT CALLABLE: <name>`; `*` wildcard or unprojected `--allow`/`GSD_MCP_ALLOW` tokens fail startup (exit 2). `PARITY_HELD` / `PARITY_BROKEN` is the composed-state check.
* **`.mcp.json` drift gate**: `mcpServers.gsd` (stdio, `gsd mcp`) has `tools` equal to `gsd op allowlist` (`[]` at bootstrap, never `["*"]`).

## Implementation units

Linear chain `U1 -> U2 -> U3 -> U4 -> U5 -> U6`, each compiling and passing `go test ./...` at its commit.

| Unit | Task | Size | Scope |
|---|---|---|---|
| U1 | `214.001-T` | S | `internal/ops/types.go`: `OperationResult`, `ParamSpec`, `ValidateParams` (exact integral JSON numbers, unknown/missing/wrong-type rejected) |
| U2 | `214.002-T` | S | `internal/ops/registry.go`: `Register` (reserved namespaces `list`/`allowlist`/`run`/`help`, canonical-name collision rejection), `Get`, `LookupCanonical`, `List`, `ProjectionAllowlist`, `Invoke` |
| U3 | `214.003-T` | M | `internal/cli/op.go`, `cli.go`: `gsd op list/allowlist/run/<ns> <op>`, kebab-to-snake flags, `RunWith(argv, stdin, stdout, stderr, reg)` |
| U4 | `214.004-T` | M | `internal/ops/mcp.go`, `gsd mcp`: `initialize`, `tools/list`, `tools/call`, JSON-RPC errors, F7 refusal |
| U5 | `214.005-T` | S | Test-only: CLI/MCP parity suite and dual-state activation contract test (`GSD_REQUIRE_OP_SUBSTRATE_ACTIVE=1`) |
| U6 | `214.006-T` | M | ACTIVATE: one commit, five surfaces, six files (`.mcp.json`, two `_ship`/`_stage` templates, two mirrors, `.gsd/harness-manifest.yaml`) |

## Protected invariants

* **INV-OPS-1** `go.mod`/`go.sum` unchanged (`go 1.24.0`, zero new modules).
* **INV-OPS-2** single registry, dual-transport parity.
* **INV-OPS-3** fail-closed tool authority (`MCP` default false, wildcard rejected).
* **INV-OPS-4** atomic 6-file ACTIVATE under the 8-step index-snapshot gate (staged set exact, no unstaged diff, hash `:path` blobs, manifest parsed from the index, `git write-tree` recorded, no re-staging, fail closed pre-commit, post-commit `HEAD^{tree}` must equal the recorded tree or the activation is not publishable). Manifest refreshes are commit members, not activation surfaces (decision `D11`).

## Verification, risk and rollback

* `go test ./...`, `go build -o gsd.exe ./cmd/gsd`, `gsd op list --json`, `gsd op allowlist --json`, `gsd verify-workspace`, and the strict activation contract test.
* Rollback trigger: `.mcp.json` allowlist drift, manifest checksum mismatch, or `PARITY_BROKEN`; rollback is a single `git revert` of the ACTIVATE commit, which restores all six members.
* Risks: empty `tools: []` misread as wildcard (verified explicit-empty by `182-S` F7); `op`/`mcp` token collision (none among the 18 existing commands); Windows CRLF breaking checksums (write LF, hash staged blobs).
* Harvest topology: `221-S` is a `dag-root`; `185-S` is blocked by `221-S`, and `186-S`, `178-S`, `180-S` descriptions were updated.

## Rejected alternatives

* `github.com/modelcontextprotocol/go-sdk` v1.8.0: raises the Go floor to 1.25.0, adds 13 modules and about 7.5 MB; the hand-rolled server adds 0 modules and about 60 KB.
* Unconditional post-activation contract test before ACTIVATE: breaks a single-commit revert of U6, so it is dual-state instead.
* Parallel U4/U5 edges and standalone RED-only tasks: collided on `internal/cli/cli.go` or left `go test ./...` failing at task commits.

## Out of scope

Domain operations (`ensure-branch`, `p004-gate`, `checkpoint create`), the safety primitives owned by `185-S` (`179-F`), and narrowing the `backlogit/*` wildcard (`180-S`).
