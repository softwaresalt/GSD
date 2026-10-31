# Compacted memory: 230-S cascade-close supervisor and concurrency (223-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-30-stage-230-s-cascade-close-supervisor-and-concurrency.md` (Stage memory; a redirect stub stays at `docs/memory/2026-10-30/2026-10-30-stage-230-s-cascade-close-supervisor-and-concurrency.md` so the Stage checkpoint's `context.memory_path` stays navigable)
* `docs/archive/memory/2026-10-31-230-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-30)

* Harvested `230-S` / `223-F` (CAP-A2, Batch 2 of 3, blocked by `229-S`) from stash `48FCA1E1`, `A06AEEE1`, `45BC65BD`, `C980195A`, `883C5ABE`, `EB8888A2`, `F1AEC34D` (all archived) into tasks `223.001-T`..`223.005-T`; plan `docs/plans/2026-10-30-cascade-close-supervisor-and-concurrency-plan.md` (revision 3, plan-review PASS in three attempts) and deliberation `docs/decisions/2026-10-30-cascade-close-supervisor-and-concurrency-deliberation.md`.
* Gates: resolver `HARNESS_READY` (`ALL_SURFACES_PRESENT`), SHIP-8 size composition PASS (M:5), duplicate scan clean, late identifiers reconciled on seven entries.

## Ship and closure (UTC 2026-10-30 to 2026-10-31)

* Code (test-first, RED recorded per task): `bede191` platform-split POSIX liveness, cross-host quiescence and shared recovery helpers; `2e2745a` anti-fabrication poll, lock-first ordering, torn-lock refusal and `WaitDelay`; `208661c` detached supervisor handshake, lock handoff barrier and pre-spawn trust checks; `a9a0329` INV-12 pre-gate, apply-failure surfacing, shipment digest check and rune-safe stderr; `c9ddc20` / `4e618cb` skill template and mirror alignment and manifest checksums. Review-fix commits: `c577abe`, `097448c`, `82b41ac`, `80ecc49`, `b5de105`, `0bbb291`.
* Review: one P1 (fail-open startup-failure cleanup) fixed in `c577abe`; Copilot raised three rounds on PR #66 (8, 9 and 7 findings), the third at the cycle limit so it was captured only. Deferred follow-ups: stash `9111AF8C`, `3BEC34F1`, `A00E303B`, `9CAC4404`, `1303C1FF`, `F2BB162F`, `83CE20A3`; closure follow-up `7B41454B`.
* PR #66 merged as `805c30a8391d30fa7e53dee99abb98c2ee7f8441` (merge commit) after a P-018 PASS on `0ca6f38` (0 blocking, 24 resolved) and green CI.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED` (1.12.0 / `718e710`), postcondition `pass`; no linked deliberations; the first production run of the new detached supervisor.

## Lessons

* The detached supervisor handshake works on Windows, but `--poll` returned a transient exit 7 at the instant the supervisor finished (it loads the journal before probing liveness; stash `7B41454B`). Historical observation only: an immediate read-only re-poll returned 0 and the committed evidence showed a completed run. Any future exit 7 still follows the skill's HALT routing (operator notification and the read-only `--recover --dry-run` assessment); never run `--recover` on that evidence alone.
* Windows lock rename/remove races need a bounded retry helper in production code, not only in tests.
* Reply to and resolve review threads by GraphQL thread id passed as a plain variable; apply the P-021 C1 test per thread and stop at the 3-cycle limit.
* An operator commit to `.gsd/config.yaml` on the shipment branch changes the clean-tree classification; refresh the harness-manifest checksum in the task that owns manifest sync.
