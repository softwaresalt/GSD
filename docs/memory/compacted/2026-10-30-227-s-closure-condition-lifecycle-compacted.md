# Compacted memory: 227-S CAP-1 closure-condition lifecycle and template alignment (220-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-30-stage-227-s-closure-condition-lifecycle-and-template-alignment.md` (Stage memory)
* `docs/archive/memory/2026-10-30-227-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-30)

* Harvested `227-S` / `220-F` from fifteen deferred stash entries (`FD5BE5EA`, `E9595107`, `3E1939FD`, `9DC3BFCF`, `F2D11D61`, `072B7DF6`, `5C870EB2`, `FD85BC61`, `72676271`, `184EA051`, `AF0CC40E`, `46A985E5`, `9D8C4949`, `3B43CE5A`, `E5951CCC`; all archived) into tasks `220.001-T`..`220.005-T`; plan `docs/plans/2026-10-30-closure-condition-lifecycle-and-template-alignment-plan.md` (revision 1 at Stage time, revision 4 PASS at ship time after PR #54 Copilot rounds) and deliberation `docs/decisions/2026-10-30-closure-condition-lifecycle-and-template-alignment-deliberation.md`.
* Gates: resolver `HARNESS_READY`, SHIP-8 size composition PASS (M:5).

## Ship and closure (UTC 2026-10-30)

* PR #59 merged as `7340aee39861f6547f0370df78a5371c8fa97525` (merge commit) after three Copilot review rounds (4 inline threads, 1 inline thread, 3 review-body findings; all fixed with commit SHAs and resolved or dispositioned) and a P-018 PASS on `1de4218`; CI green.
* Tasks done: `ebdfa4f` closure-condition validator, linter, scanner and `PREDECESSOR_CLOSURE_INCOMPLETE` pre_claim gate; `cd3143b` operational-closure skill; `cdf493d` shipment-reconcile + policies; `c96dee6` Ship agent; `b12e2b0` Orchestrator + Stage; review fixes `ec7c6ce`, `26d5128`, `98f974e`, `1de4218`.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED` recorded contemporaneously, postcondition `pass`, `mutation_state: completed`; no linked deliberations.
* Deferred stash captures: `C93F194B` (template/mirror step-reference and numbering drift, `OP_ADD_DEPENDENCY_MCP` vocabulary), `0F2780DA` (Go gate hardening, `ClosurePredicateRequirementDoc`, terminal statuses, test breadth).

## Lessons

* Gates that read configuration must resolve relative workspaces and configured docs roots, and fail closed on invalid configuration.
* `blocks` edges onto tasks are satisfied by `done`; shipment predecessors by `shipped`.
* Reuse a recorded `backlog_item_id` when a closure resumes.
* The root `gsd.exe` is locked by MCP servers; verify with a temporary rebuilt binary and delete it.
