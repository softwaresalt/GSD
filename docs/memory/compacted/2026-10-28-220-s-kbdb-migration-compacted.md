# Compacted memory: 220-S kbdb capability-pack migration (213-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-28-stage-220-s-kbdb-capability-pack-migration.md` (Stage session memory, was `docs/memory/2026-10-28/`)
* `docs/archive/memory/2026-10-28-220-s-ship-closure.md` (Ship closure memory, was `docs/memory/`)

## Stage (UTC 2026-10-28)

* Dark mode (P-017). Deliberation `045-DL` adopted Option B: canonicalize `kbdb` across the pack registry, schemas, Go packages, templates, installed mirrors, startup scripts and docs, with non-blocking legacy `graphtor-docs` tolerance.
* Consumed stash entries `FCD7A8CB` (pack rename), `77052F07` (`--read-only` MCP shim posture), `AFB84344` (workspace-root containment and reparse-point guard), `C8C7198D` (dual executable-name pairs) and `9D61A77E` (anchored `.gitignore` rewrites) in `scripts/convert-to-kbdb.ps1`; duplicate scan was clean.
* Plan reviewed in 2 cycles (2 P2 and 2 P3 remediated, verdict PASS); consolidated in `docs/plans/2026-10-28-kbdb-capability-pack-migration-decided-plan.md`.
* Harvested `213-F` with tasks `213.001-T` to `213.004-T` and assembled shipment `220-S` (`HARNESS_READY`, no unsized tasks, size histogram M=3 S=1).

## Ship and closure

* PR #32 merged as `5797d0a208aa2627144d6f353681ed031bd79e8c` (reviewed HEAD `9fd964667fe2e0741c62fc6cbe543845fe25e7ae`); Copilot raised 3 medium findings, fixed in `9fd9646`; CI fixes `de23481`, `76f8d08`. Three P3 follow-ups were captured as stash `EDC3BF1B`.
* Closed through `gsd shipment cascade-close` (postcondition `pass`). The runner's `engine_verdict` is a hard-coded `VERIFIED`, not a version probe, and the installed `backlogit` is 1.12.0 versus the verified `1.11` line, so the close is recorded as `READY_WITH_CONDITIONS`; see `docs/closure/220-S-213-F-post-merge-closure.md`.
* The evidence JSON has no `pre_close.linked_deliberation_disposition` snapshot, so the `045-DL` disposition was not validated and `045-DL` stays queued (stash `7B196DD3`).
* `213-F` declared no `source_stash_id`; the five source stash entries were already retired.
* Lessons: `docs/compound/2026-10-28-powershell-linux-containment-ci-counts-legacy-variable-seeding.md`.
