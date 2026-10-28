# 220-S Shipment Documentation Consistency Audit Record

* Shipment: `220-S` (feature `213-F`, tasks `213.001-T`..`213.004-T`)
* `last_code_affecting_head`: `c6222c7` (observed revision audited; this record never names its own commit)
* Instruction applied: `.github/instructions/shipment-documentation-audit.instructions.md`
* Reviewer: Ship applied the instruction directly against the branch tree (`git grep` / `git show` on the audited revision)

## Outcome

`AUDIT_FOLLOWUPS`

All ten categories were applied to the documentation surfaces the shipment touched
(`README.md`, `CHANGELOG.md`, `docs/capability-packs.md`, `docs/installation.md`,
`docs/environment-setup.md`, `docs/getting-started.md`,
`docs/product-specs/gsd-framework-specifications.md`, `kbdb.instructions.md` and its template).
No in-scope inconsistency remains. Remaining `graphtor-docs` mentions in active docs are
intentional legacy-alias and rename notes. Historical directories (`docs/{archive,closure,memory,plans,reviews,compound,spikes,decisions,telemetry}/`,
`.backlogit/archive/`) were deliberately not rewritten.

## Deferred follow-ups

* Stash `EDC3BF1B` (P-021 C2 capture): legacy `.graphtor/bin` probe in `detectPack`, legacy
  value in `harness-config` `capability_packs` enums, and `start.ps1.tmpl` comment drift.
