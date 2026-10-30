# Compacted memory: 228-S grill-me skill incorporation (221-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-30-stage-228-s-grill-me-skill-incorporation.md` (Stage memory)
* `docs/archive/memory/2026-10-30-228-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-30)

* Harvested `228-S` / `221-F` from stash `F59A6535` (archived; `08D71FD5` stays active per `030-DL` D5) into tasks `221.001-T`..`221.004-T`; plan `docs/plans/2026-10-30-grill-me-skill-incorporation-plan.md` (revision 1, plan-review PASS) and deliberation `docs/decisions/2026-10-30-grill-me-skill-incorporation-deliberation.md`. `228-S` blocks on `227-S` (shared `_stage.agent.md` and manifest surfaces).
* Gates: resolver `HARNESS_READY` (`NO_SURFACES_REQUIRED`), SHIP-8 size composition PASS (M:3, S:1).

## Ship and closure (UTC 2026-10-30)

* PR #61 merged as `8ff0bab3658941a519d335790cb2f39d67a2ca11` (merge commit) after a local Template Integrity review (no P0/P1; 2 P2 + 3 P3 fixed in `b71c6a9`), a P-018 PASS on `1adc6a8` (0 findings) and green CI.
* Tasks done: `384a52a` grill-me template, mirror, manifest entry and count assertions (29->30 skills, 88->89 rendered, 100->101 artifacts); `c009f45` brainstorm/deliberate/impl-plan integration; `28ba7ba` Stage agent, AGENTS, install-harness, CHANGELOG; `ae0e6fb` primitives and credits docs.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED`, postcondition `pass`; linked deliberations `030-DL` (no record) and `037-DL` (shared reference) retained, nothing archived.
* Deferred stash capture: `39AE50D7` (Stage-owned gap: `221.004-T` was a docs-route candidate without the route label or a structured verification record).

## Lessons

* A docs-route candidate needs its route label and structured verification record at harvest time, or the docs-only route cannot be used.
* New skill templates add exact counts to `internal/verifyworkspace` tests; bundle template, mirror, manifest entry and counts in one commit.
* The root `gsd.exe` is locked by MCP servers; verify with a temporary binary under `.proof-scratch/`.
