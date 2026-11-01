# Compacted memory: 232-S topology pre-claim, hold scan and ENGRAM_DEGRADED alignment (225-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-31-stage-232-s-topology-preclaim-holdscan-and-engram-degraded.md` (Stage memory; a redirect stub stays at `docs/memory/2026-10-31/2026-10-31-stage-232-s-topology-preclaim-holdscan-and-engram-degraded.md` so the Stage checkpoint's `context.memory_path` stays navigable)
* `docs/archive/memory/2026-10-31-232-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-31)

* Harvested `232-S` / `225-F` (blocked by `230-S`, blocks `231-S`) from stash `36FD5842`, `3C339DBD`, `7B41454B` (all archived) into tasks `225.001-T`..`225.003-T`; plan `docs/plans/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-plan.md` (revision 4, plan-review PASS in four attempts) and deliberation `docs/decisions/2026-10-31-topology-preclaim-holdscan-and-engram-degraded-deliberation.md`.
* Gates: resolver `HARNESS_READY` (`ALL_SURFACES_PRESENT`), SHIP-8 size composition PASS (M:3), duplicate scan consolidated `3C339DBD` with `36FD5842` item 1.

## Ship and closure (UTC 2026-10-31 to 2026-11-01)

* Code: `225.001-T` full 8-check array and `predecessor_provenance` in `runGatePipelineTopology` (`dd75040`, `5290db1`, `fedba96` with archive-resident `done` hold propagation and the `CLAIM_NOT_OBSERVED` baseline guard); `225.002-T` `PollCascadeClose` post-liveness re-read of `outcome.json`, `exit.json` and `post_close` evidence (`c82d9f2`, hardened in `c98d51d`, `1afa73a`, `1fb96ae`, `585c151`); `225.003-T` non-truncating hold scan, `ENGRAM_DEGRADED` prune-on-restore and the Ship role-boundary skill-execution clarification (`1f8e3d7`, `fedba96`).
* Review: Copilot raised four rounds on PR #69 (5, 3, 3 and 2 findings); the fourth was an operator-authorized extension of the 3-cycle limit. Deferred: `483EC68F`, `B1573128`, `2CA8B350`, `039C2426`.
* PR #69 merged as `71a8065d28f5994f1ec13e57db4cf9d7edbf3a9e` (merge commit) after a P-018 PASS on `585c151` and green CI.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED` (1.12.0 / `718e710`), postcondition `pass`; no linked deliberations.

## Lessons

* A fallback that consumes the wrapper's terminal records must bind them to the run identity, refuse linked journal directories, require explicit exit codes, and populate classifier, engine and close-path fields from same-run evidence.
* Ambient gate checks must degrade to not-applicable on workspaces without a backlogit queue/archive layout.
* Operator stash intake that lands uncommitted during a run blocks the local checkout after `gh pr merge --delete-branch`; commit it as a carry-forward intake commit and cherry-pick it onto the closure branch.
