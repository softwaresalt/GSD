# Compacted memory: 226-S CAP-7 cascade-close engine probe and registry (219-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-30-stage-226-s-cascade-close-engine-probe-and-registry.md` (Stage memory)
* `docs/archive/memory/2026-10-30-226-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-30)

* Harvested `226-S` / `219-F` from fourteen deferred stash entries (`8928EC67`, `62C1E11E`, `AE9B9055`, `D1B35CEC`, `7B196DD3`, `E791FB0A`, `D6CCDE2C`, `D7E68F84`, `69CE3329`, `76120114`, `92CCBA85`, `E99F6EC9`, `808566C7`, `33004C12`; all archived) into tasks `219.001-T`..`219.005-T`; plan `docs/plans/2026-10-30-cascade-close-engine-probe-and-registry-plan.md` (revision 1 at Stage time, revision 2 PASS at ship time, adding `219.003-T` as a prerequisite of `219.002-T`) and deliberation `docs/decisions/2026-10-30-cascade-close-engine-probe-and-registry-deliberation.md`. Stranded deliberations `038-DL`, `035-DL`, `045-DL` retired at Stage Step 5.6.
* Gates: resolver `HARNESS_READY`, SHIP-8 size composition PASS (M:4, S:1).

## Ship and closure (UTC 2026-10-30)

* PR #57 merged as `5ddd22ef6d2328fa488a2047967af358037a6158` (merge commit) after two Copilot reviews with one fix cycle (initial review on `3018894`: 1 thread fixed in `ae9c1c2`; re-review on `ae9c1c2` reported no open issues) and a P-018 PASS on `ae9c1c2`; CI green.
* Tasks done: `629d1ae` engine registry and drift probe, `36a75ee` cascade verification and INV-12 planner, `d473cb7` contemporaneous probe and `pre_close` fields, `60f5a09` authorize/timeout helpers, supersession and recover hardening, `f5a0098` policy/skill/runbook/manifest; review fixes `d2da20d`.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED` recorded contemporaneously (`probe_surface: cli`, backlogit 1.12.0, `718e710`), postcondition `pass`, `mutation_state: completed`; no linked deliberations.
* Deferred stash captures: `48FCA1E1` (non-Windows `IsProcessAlive`), `C980195A` (lock/evidence ordering, WaitDelay), `45BC65BD` (poll fabricated facts), `A06AEEE1` (detach supervisor wiring), `883C5ABE` (INV-12/evidence follow-ups), `3C45433A` (agent stale path, token parity test).

## Lessons

* Rename the locked running `gsd.exe` and rebuild rather than waiting on MCP processes.
* New file-reading helpers must `Lstat`, refuse symlinks/non-regular files, and verify `os.SameFile` after open.
* Fail closed when an index/scan cannot read an item file; a silent skip is a safety-check bypass.
