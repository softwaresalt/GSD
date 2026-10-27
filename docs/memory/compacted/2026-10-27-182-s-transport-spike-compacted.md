# Compacted memory: 182-S operation transport spike (176-F)

Source: `docs/archive/memory/2026-10-27-182-s-ship-closure.md` (UTC 2026-10-27).

* Spike `182-S` shipped as PR #25 (merge `52eae3f80fdec2a08a33fc0d722167d85f33a59a`); five tasks done; findings artifact `docs/spikes/2026-09-18-gsd-operation-transport-findings.md`; verdict `COMPOSED_STATE: TRANSPORT_DECIDED | absent=0 | fallback=0 | checked=2026-10-27`.
* Decision: hand-rolled JSON-RPC-over-stdio MCP server with an enumerated, registry-projected allowlist (fail closed, wildcard rejected); MCP SDK rejected on cost (Go floor 1.24 to 1.25, +13 module-graph entries, +7.5 MB scratch binary, +15,068,736 wheel bytes).
* Open item: `E171A457` (184-S `PARITY_BROKEN` rule versus F7 projection allowlist) for Stage at 184-S re-harvest.
* Process lessons: the brief's dependency baseline differed from `go.mod` (recorded, not hidden); use the edit tool on CRLF files; telemetry was disabled in this workspace.
* Closed via cascade; closure record `docs/closure/182-S-176-F-post-merge-closure.md`.
