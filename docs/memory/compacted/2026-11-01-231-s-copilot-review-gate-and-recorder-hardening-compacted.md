# Compacted memory: 231-S Copilot-review gate hardening and recorder input containment (224-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-30-stage-231-s-copilot-review-gate-and-recorder-hardening.md` (Stage memory; a redirect stub stays at `docs/memory/2026-10-30/2026-10-30-stage-231-s-copilot-review-gate-and-recorder-hardening.md` so the Stage checkpoint's `context.memory_path` stays navigable)
* `docs/archive/memory/2026-11-01-231-s-ship-closure.md` (Ship closure memory)

## Stage (UTC 2026-10-30)

* Harvested `231-S` / `224-F` (CAP-C1 batch 3 of 3, blocked by `230-S`) from 11 stash entries (`3FC709F9`, `F373C349`, `5383C4C3`, `F15933A0`, `ED0AE060`, `9C89DF42`, `C1177E75`, `2E6761C1`, `F5E3A976`, `1AD61D32`, `BE43E5F1`, all archived) into tasks `224.001-T`..`224.005-T`; plan `docs/plans/2026-10-30-copilot-review-gate-and-recorder-hardening-plan.md` (revision 1, plan-review PASS) and deliberation `docs/decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md`.
* Gates: resolver `HARNESS_READY`, SHIP-8 size composition PASS (M:5), duplicate scan clean with overlapping pairs consolidated.

## Ship and closure (UTC 2026-10-31 to 2026-11-01)

* Code: effective-permission and `User`-typed verification of `Copilot-Review-Body-Disposition` markers with real thread `databaseId` anchors (`9553352`); safe `gh` resolution, preserved GraphQL error cause, `--repo`/`<pr>` validation (`7e970cb`); mandatory `--operator-reason` and durable `.gsd/gates/copilot-review-force.jsonl` auditing for `--force`, `--enforcement disabled` and `--gh` (`2a02506`); review-recorder `artifact_body_file` read-source allow-list (`b62be1b`); P-018 and `github-pr-automation` reconciliation, the SHA-pinned `copilot-review` CI job and operator guide (`1327a6c`).
* Review: local review found in-scope P0/P1 issues fixed in `092f4f6`; Copilot raised three rounds on PR #71. Fixed: Ship readiness wording, `--force` audit on a passing gate, audit directory sync (`ea757b0`), unterminated audit tail (`793199f`). Deferred under P-021 C1/C2: `F9AD98A6`, `1211C319`, `DDB1E557`, `712B7D3C`, `587D82C1`, `08ED26C7`.
* PR #71 merged as `d91364be595b279c952b6bc7ad5e60dcd8db27e5` (merge commit) after a P-018 PASS on `793199f` and green CI.
* Close path `cascade`: classifier `CASCADE`, engine `VERIFIED`, postcondition `pass`; no linked deliberations.

## Lessons

* An out-of-scope finding captured under P-021 C2 does not resolve it; readiness is `READY_WITH_FOLLOWUPS` only when no independent blocking condition remains.
* A durable append-only audit writer needs directory-entry sync, a record-boundary check on the existing tail, and (deferred, `08ED26C7`) a hard-link refusal.
* Keep `ci-gate` `needs:` assertions in tests aligned with the workflow when a new required job is added.
