# Compacted memory: 225-S Track 8 post-224-S hardening (218-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-30-stage-225-s-track8-post224s-hardening.md` (Stage memory)
* `docs/archive/memory/2026-10-30-225-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-30)

* Harvested `225-S` / `218-F` from ten `224-S` deferred stash entries (`03D7E481`, `A0FBAC76`, `C084040D`, `AA7B7BB0`, `33C5D598`, `FD7DA424`, `A39F430D`, `AED6CCCD`, `543A568A`, `9C58AB4D`) plus two folded overlaps (`9C62388C`, `4D600C75`; all archived) into tasks `218.001-T`..`218.006-T`; plan `docs/plans/2026-10-30-track8-post224s-hardening-plan.md` (revision 1 at Stage time, revision 2 PASS at ship time) and deliberation `docs/decisions/2026-10-30-track8-post224s-hardening-deliberation.md`.
* Gates: resolver `HARNESS_READY` (`ALL_SURFACES_PRESENT`), SHIP-8 size composition PASS (M:5, S:1), pre_claim topology pass (`dag-root`).

## Ship and closure (UTC 2026-10-30)

* PR #55 merged as `142869559213f22389fa0dbee5b73388b0220064` (merge commit, parents `731bbfa` and `912943b`) after two Copilot rounds (3 threads fixed in `0832495` and `912943b`) and a P-018 PASS on `912943b`; CI green.
* Tasks done: `c74bd12` review lock leaf (hard-link refusal, Windows contention retry, case-folded lock, alias-aware intent), `b4ac659` recorder allow-list and durability, `14c082f` hold-scan and DAG fail-closed, `9ec0cd4` bounded-read/containment/bundle/exec edges, `835f23d` structural tool-grant tests, `727121a` P-002/P-004 clarifications (policy 1.42.0) and manifest checksums.
* Review: intent-marker symlink-unlink P1 fixed in `c81f6a3`; `BuildZip` junction leaf fixed in `2f30e78`.
* Close path `cascade` (classifier `CASCADE`, runner `engine_verdict` literal `VERIFIED` with no contemporaneous probe record, postcondition `pass`); no linked deliberations; installed backlogit 1.12.0 is a P-015 listed verified line.
* Deferred stash captures: `C1177E75`, `50BB65EE` (named blocker routed to Stage), `2B1DF5D6`, `8A8409A3`.

## Lessons

* Derive marker/lock leaf paths from the resolved parent plus basename and `Lstat` the leaf; never `EvalSymlinks` the leaf before an unlink.
* A Windows junction `Lstat`s as `ModeDir|ModeIrregular`; refuse `ModeSymlink|ModeIrregular`.
* A Go RED convention must keep stub panics from aborting the package test binary and must update every roster-evaluation line that hardcodes Python's `ERROR`.
