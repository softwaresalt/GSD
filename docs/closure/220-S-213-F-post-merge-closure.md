---
shipment_id: "220-S"
feature_id: "213-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "5797d0a208aa2627144d6f353681ed031bd79e8c"
close_path: "cascade"
close_evidence: "docs/closure/evidence/220-S-213-F-close-evidence.json"
---

# Post-Merge Closure: 220-S / 213-F

Migrate the graphtor-docs capability pack to kbdb and harden MCP read-only posture and workspace conversion (stash `FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E`; deliberation `045-DL`).

## Summary

- Feature PR #32 merged to `main` as `5797d0a208aa2627144d6f353681ed031bd79e8c` (merge commit); reviewed HEAD `9fd964667fe2e0741c62fc6cbe543845fe25e7ae`. CI fixes landed in `de23481` and `76f8d08`.
- Copilot review on PR #32 raised 3 medium findings, all fixed in `9fd9646` and resolved.
- Local review follow-ups (3 P3 items) were captured as deferred stash `EDC3BF1B` (`DEFERRED SCOPE EXPANSION`), left active for Stage triage.
- Topology gate `gsd gate pipeline-topology --mode agent --shipment 220-S --phase lifecycle` passed (exit 0).
- `shipment-reconcile` `mode: pre` (`expected_status: done`) reported `PROCEED` (`.backlogit/reconcile/220-S-pre-20261028T031300Z.md`): classifier `CASCADE`, qualifying feature set `[213-F]`; the four archived tasks were matched as `done` members.
- Step 0(d) agreement check: `agreed`. The `--classify-only` evidence record verdict `CASCADE` (feature member `213-F`) equals the Pre-Mode report verdict and qualifying set, the report having been written before the classify-only run within the same session.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 (engine `VERIFIED`, backlogit 1.12.0); the mutating run (`--detach`, finished inside the acknowledgement window) exited 0 with postcondition verdict `pass`. `220-S` is archived with `archived_status: shipped` and `213-F` is archived; no direct `backlogit shipment ship` call was made.
- Linked-Deliberation Disposition: `DISPOSITION_COMPLETE` with an empty machine result (`linked_deliberation_disposition: []`). `045-DL` is named in the manifest members' descriptions but the engine snapshot excluded it, so it is outside the sanctioned set and was not archived; it stays queued as a `stranded_linked_deliberation` advisory.
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/220-S-post-20261028T031430Z.md`); no archive deletions.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `213-F` `custom_fields.source_stash_id` | `none` (field not declared) |
| `213-F` `custom_fields.source_deliberation_id` | `none` (field not declared) |
| Stash `FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E` | not present in the stash (already harvested and retired); nothing to archive |
| Deliberation `045-DL` | `skipped_not_in_disposition_report` (reason_code absent); left queued as an outstanding advisory for Stage |

## Releasability

Status `READY`. The change touches templates, schemas, installed mirrors, scripts, Go contract tests and documentation; it changes no runtime service surface.

- Invariants to preserve: `ReportHasFailures == false` for legacy `graphtor-docs` compatibility warnings; `--read-only` MCP posture; workspace-root containment in `scripts/convert-to-kbdb.ps1`.
- Validator evidence: runtime-verification is non-applicable (no runtime surfaces); contract coverage is `go test ./...` and CI, which were green on the merged PR.
- Pre-deploy audits: none (no migration, flag or rollout gate).
- Deployment path: merge-only; already merged.
- Post-deploy checks: run `gsd verify` / install against an installed workspace that still carries `graphtor-docs` and confirm only non-blocking legacy warnings.
- Risky action record: cascade close via `gsd shipment cascade-close`, `ActionRisk` moderate, operator pre-authorized by dark mode (P-017), `ActionResult` applied; postcondition `pass`.
- Healthy signals: `go test ./...` and CI pass on `main`. Failure signals: pack-registry or schema-contract test failures.
- Monitoring plan: CI on `main`. Rollback trigger: contract test regression traced to this shipment. Rollback procedure: revert merge commit `5797d0a`.
- Validation window: until the next Stage harvest. Owner: Ship/operator.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_CLEAN`: applied to the new closure artifact, compound entry, memory file and reconcile reports against the candidate tree of this branch (named observed revision: base `5797d0a208aa2627144d6f353681ed031bd79e8c` plus the uncommitted closure working tree). Identity, status, path and quantitative statements were cross-checked against the evidence record and archived backlog records. Out-of-scope follow-ups are carried only by stash `EDC3BF1B`.

## Decisions

- Followed the skill's CASCADE routing; the mutating run used destructive-command pre-authorization from the dark-mode activation record.
- Did not archive `045-DL` outside the sanctioned disposition set (see above); the shipment-reconcile skill makes the INV-12 step its only archiver.

## Follow-ups

- Stash `EDC3BF1B` (3 P3 items: legacy `.graphtor` binary probing in `detectPack`, harness-config schema `capability_packs` enum, `start.ps1.tmpl` read-only shim comment): left active for Stage triage.
- Owner Stage: archive `045-DL` once confirmed fully consumed.

## Compaction (P-020)

`compact-context` `target: all`: `docs/memory/` holds 16 files (about 36 KB), below the 40-file / 500 KB thresholds; the just-written 220-S memory file is already a single concise summary, so no memory, closure or plan candidate was compacted and the run was a Tier-1 scan-only no-op. Plan `docs/plans/2026-10-27-kbdb-capability-pack-migration-plan.md` (about 56 KB with an appended review) is a decided-plan consolidation candidate for a later run. `compaction_status: done`.
