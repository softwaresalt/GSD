# Compacted memory: 221-S operation substrate and dual transport (214-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-28-221-s-stage-operation-substrate-reharvest.md` (Stage session memory)
* `docs/archive/memory/2026-10-28-221-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-28)

* Dark mode (P-017), Option A (Track 1 agent-safe operation substrate chain). Re-harvested Precursor Foundation-1 (formerly archived `184-S` / `178-F`) after spike `182-S` shipped (`COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27`) and deferred stash `E171A457` was consumed.
* Deliberation `046-DL` (`docs/decisions/2026-10-28-operation-substrate-parity-projection-deliberation.md`) adopted projection-scoped parity: every registered operation is reachable via `gsd op`; `gsd mcp` exposes only the exact `MCP: true` projection (`gsd op allowlist`) with identical parameter schemas and handlers, refuses `MCP: false` and unknown operations with JSON-RPC `-32601` `NOT CALLABLE: <name>`, and rejects `*` and unprojected authority overrides at startup (exit 2). Duplicate scan was clean; late-identifier reconciliation was a no-op.
* Plan revision 7 was hardened and reviewed by 7 personas over 2 cycles (verdict PASS); consolidated in `docs/plans/2026-10-28-operation-substrate-transport-decided-plan.md`; review record `docs/reviews/2026-09-18-operation-substrate-transport-plan-review.md`.
* Harvested `214-F` with tasks `214.001-T` to `214.006-T` (linear `blocks` chain, `ah-stage-sizing-v1`, histogram M=3 S=3, unsized 0) and shipment `221-S` (`HARNESS_READY`, `pipeline-topology` pre_claim pass). Wired `185-S -> 221-S` (`blocks`) and updated descriptions on `185-S`, `186-S`, `178-S`, `180-S`. Archived stash `E171A457`.

## Ship and closure

* PR #35 merged as `a0674c3f160e14ca9e83825a4202fec57ef6cb80`; closed via the P-015 cascade path.
* Built `internal/ops` (typed `OperationResult`, `ParamSpec`, concurrency-safe `Registry`, MCP projection default false), `gsd op` CLI, a hand-rolled zero-dependency JSON-RPC 2.0 stdio MCP server (`gsd mcp`), CLI/MCP parity and dual-state activation contract tests, and the 6-file ACTIVATE commit `1a93dd9` under the 8-step index-snapshot gate (tree `24f801e` verified).
* Review: local Correctness review 0 P0/P1; P2 (handler panic recovery, opaque handler errors) and P3 (null id on invalid request id) fixed in `9cb8031`. Copilot raised 3 medium findings (exact `json.Number` parsing, typed CLI JSON handler errors, MCP `ping`), fixed in `2ec4daf` and resolved; P-018 gate PASS.
* Lessons: compute activation checksums from the staged blob (`git cat-file -p :path`), re-`git add` the manifest before `git write-tree`; convert JSON numbers with exact rational arithmetic, not `float64`; failure paths must be typed and identical across transports; Copilot review arrives several minutes after PR creation, so poll rather than re-request.
* Follow-up stash (Stage-owned): `20AAEB7B` (`gsd op`/`gsd mcp` flag-parsing polish), `AD3ED956` (`046-DL` left queued after closure), `7B196DD3` (backlogit 1.12.0 cascade engine-line validation, same deviation applies).
