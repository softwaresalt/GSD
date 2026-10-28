# Ship Session Memory: 221-S / 214-F (operation substrate)

Dark-mode (P-017) Ship session, 2026-10-28.

## Outcome

* Shipment `221-S` (feature `214-F`, tasks `214.001-T`..`214.006-T`) executed, reviewed, merged (PR #35, merge commit `a0674c3f160e14ca9e83825a4202fec57ef6cb80`) and closed via the P-015 cascade path.
* Build: `internal/ops` (typed `OperationResult`, `ParamSpec`, concurrency-safe `Registry`, MCP projection default false), `gsd op` CLI, hand-rolled zero-dependency JSON-RPC 2.0 stdio MCP server (`gsd mcp`), CLI/MCP parity and dual-state activation contract tests, and the 6-file ACTIVATE commit `1a93dd9` under the 8-step index-snapshot gate (tree `24f801e` verified).
* Review: local Correctness review produced 0 P0/P1; P2 (handler panic recovery, opaque handler errors) and P3 (null id on invalid request id) fixed in `9cb8031`. Copilot review raised 3 medium findings (exact `json.Number` parsing, typed CLI JSON handler errors, MCP `ping`), all fixed in `2ec4daf` and resolved; P-018 gate PASS.

## Lessons

* The activation checksums must be computed from the staged blob (`git cat-file -p :path`), never the working tree; the manifest edit then needs a second `git add` before the write-tree.
* Convert JSON numbers to integers with exact rational arithmetic; going through `float64` silently rounds.
* A handler failure on one transport must produce the same typed result on the other (parity includes failure paths).
* Copilot review is not auto-requested promptly on this repo; it arrives several minutes after PR creation. Poll rather than re-request.

## Follow-ups (stash, Stage-owned)

* `20AAEB7B` (low): `gsd op`/`gsd mcp` flag-parsing polish.
* `AD3ED956` (low): `046-DL` left queued after closure (description-only mention).
* `7B196DD3` (existing): backlogit 1.12.0 cascade engine-line validation; the same deviation applies to this closure.
