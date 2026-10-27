# Compacted memory: 167-S SHIP-9 backlog and docs traceability hygiene (159-F)

Source: `167-S` Ship session memory (UTC 2026-10-27). No verbose original was written under `docs/memory/` during the session, so nothing was moved to `docs/archive/memory/`; this record is the consolidated durable memory.

* Shipment `167-S` shipped as PR #29 (merge `c2a26e1afd45b36e21c18329dc2c796b5d7bec37`); tasks `159.001-T`, `159.002-T`, `159.003-T` done; changes confined to `docs/**` and `.backlogit/**`.
* `159.001-T` left the `34D50F2D` archival standing (fail-safe; payload unrecoverable after `208400a`); `159.002-T` added an additive superseding correction of the PR #411 P-020 claim; `159.003-T` kept `.backlogit/checkpoints/` tracked (record-only decision).
* Deferred for Stage: `495204ED` (Go verifier for the per-directory recursive P-020 property), `BAEB8393` (docs/plans Phase 2 consolidation).
* Process lessons: the first mutating `cascade-close` exited 6 (backlogit 10s git-ancestry deadline) under load from duplicate `backlogit mcp` processes; the retry was incident-specific and followed explicit operator approval (Option 1: duplicate processes stopped, failed evidence and journal removed). Exit 6 still requires a halt and operator review per the `shipment-reconcile` skill; it is never an automatic retry procedure. Prefer the `backlogit` CLI over MCP during closure to limit process contention.
* Closed via cascade; closure record `docs/closure/167-S-159-F-post-merge-closure.md`.
