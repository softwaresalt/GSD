# Compacted memory: 183-S conformance isolation spike (177-F)

Source: `docs/archive/memory/2026-10-27-183-s-ship-closure.md` (UTC 2026-10-27).

* Spike `183-S` shipped as PR #27 (merge `f38bb63852f6ee3774361e2a73c434fd46d652db`); seven tasks done; findings `docs/spikes/2026-09-18-conformance-isolation-findings.md`; verdict `COMPOSED_STATE: ISOLATION_CHARACTERIZED | determined=7 | floor_invoked=0 | absent=0 | cleanup=PROVEN | checked=2026-10-27`.
* Operator-approved Option A1: temporary branch-scoped `push` trigger because `workflow_dispatch` 404s for a workflow absent from `main`; workflow created once (`7a9298d`), removed with the findings (`6946859`).
* Open items for Stage: deferred `A5D05CAC` (I5 byte-immutability), `16E0FDC9` (I7 per-hop GET re-probe), `E03C7881` (I5/I6 inside sandbox), `5B65BA9C` (acquisition inside the container boundary).
* Process lessons: keep docs-only spike PRs out of the CI code lane (a lint-config change triggered a pre-existing queue-count test failure); a heading-free gate file needs an `# H1` for MD041; `cascade-close` needs `--message` and `--author`.
* Closed via cascade; closure record `docs/closure/183-S-177-F-post-merge-closure.md`.
