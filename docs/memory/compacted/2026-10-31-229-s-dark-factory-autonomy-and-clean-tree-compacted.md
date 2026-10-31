# Compacted memory: 229-S dark-factory autonomy and clean-tree (222-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-30-stage-229-s-dark-factory-autonomy-and-clean-tree.md` (Stage memory; a redirect stub stays at `docs/memory/2026-10-30/2026-10-30-stage-229-s-dark-factory-autonomy-and-clean-tree.md` so the Stage checkpoint's `context.memory_path` stays navigable)
* `docs/archive/memory/2026-10-31-229-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-30)

* Harvested `229-S` / `222-F` (CAP-A1, Batch 1 of 3, declared `dag-root`) from stash `3B15D28F`, `1DBB2469`, `635D7BAC`, `A851D81B`, `E148C09C`, `0F2780DA`, `C93F194B` (all archived) into tasks `222.001-T`..`222.005-T`; plan `docs/plans/2026-10-30-dark-factory-autonomy-and-clean-tree-plan.md` (revision 2, plan-review PASS) and deliberation `docs/decisions/2026-10-30-dark-factory-autonomy-and-clean-tree-deliberation.md`.
* Gates: resolver `HARNESS_READY` (`ALL_SURFACES_PRESENT`), `pre_claim` PASS, SHIP-8 size composition PASS (M:5). Duplicate scan clean; late identifiers reconciled on four entries.

## Ship and closure (UTC 2026-10-30 to 2026-10-31)

* Code (test-first): `874f7fd` clean-tree Part A/B, stash-reference narrowing and `pre_claim` cleanliness surfacing; `30f8496` closure predicate doc, terminal statuses and tests; `84dd4ed` `OP_ADD_DEPENDENCY_MCP` derivation. Docs and templates: `f9c9c7c` policies, closure and reconcile skills, topology doc; `2c9d3e4` Orchestrator, Stage, Ship and `install-harness` alignment.
* Review: Copilot raised findings in four rounds on PR #64; fixes `b7d3ba3`, `8bb05c3`, `126f115`, `b1d4b2c`, `f64d0fd`, and the operator-authorized (P-021 C4) fifth-cycle fix `7e82f2e` (baseline ignore sources in Git precedence order). Out-of-scope findings captured as stash `E3B2BD22`, `630040C3`, `3B787D6C`.
* PR #64 merged as `ad1e99d737e021d0a99b97ae86b17c2f777e5bec` (merge commit) after a P-018 PASS on `c6da11a` (0 blocking, 11 resolved) and green CI.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED` (1.12.0 / `718e710`), postcondition `pass`; no linked deliberations.

## Lessons

* Address review threads by GraphQL node id (`addPullRequestReviewThreadReply`); REST comment ids from a directive can 404.
* `--exclude-from` precedence is last-match-wins, so list the highest-precedence ignore source last.
* A feature in `queued` cannot move straight to `done`; step through `active`.
* `.gsd/config.yaml` operator edits stay out of Ship commits: it is a Part A always-allowed path excluded from Part B baseline capture (so `FOREIGN_FILE_OVERLAP` does not protect it); Ship preserves it by staging only named paths.
