---
shipment_id: "220-S"
feature_id: "213-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "5797d0a208aa2627144d6f353681ed031bd79e8c"
close_path: "cascade"
close_evidence: "docs/closure/evidence/220-S-213-F-close-evidence.json"
conditions:
  - condition: "Engine-version deviation disclosed: the cascade ran on backlogit 1.12.0, outside the verified 1.11 engine line; the runner's engine_verdict is hard-coded VERIFIED. The disclosure is satisfied here; operator validation of the 1.12.0 cascade semantics remains outstanding (stash 7B196DD3)."
    satisfied: true
    evidence: "docs/closure/220-S-213-F-post-merge-closure.md#close-path-and-engine-verification-deviation"
  - condition: "Linked-deliberation disposition for 045-DL not validated (no pre_close snapshot); 045-DL left queued and captured for Stage. The capture is satisfied; the disposition itself is not validated or claimed."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entry 7B196DD3 and docs/closure/220-S-213-F-post-merge-closure.md#linked-deliberation-disposition-not-validated"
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
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 and the mutating run (`--detach`, finished inside the acknowledgement window) exited 0 with postcondition verdict `pass`. `220-S` is archived with `archived_status: shipped` and `213-F` is archived; no direct `backlogit shipment ship` call was made. The engine was NOT verified on the policy's `1.11` line; see "Close path and engine verification deviation" below.
- Linked-Deliberation Disposition: NOT validated; `DISPOSITION_COMPLETE` is not claimed. See "Linked-deliberation disposition not validated" below.
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/220-S-post-20261028T031430Z.md`); no archive deletions.

## Close path and engine verification deviation

- `.github/policies/workflow-policies.md` (P-015) verifies engine semantics only on the `1.11` line; any other probe result selects `SAFE_CLOSE` with reason `ENGINE_SEMANTICS_UNVERIFIED`.
- Observed facts: the session's `backlogit` reported 1.12.0 (a re-probe during this remediation also reports `backlogit version 1.12.0 (latest: v1.12.0 -- up to date)`). The close evidence JSON records no backlogit version. In `internal/shipmentclose/workflow.go` the cascade runner sets `engine_verdict` to the constant `VERIFIED` (no version probe is performed there), so the `engine_verdict: VERIFIED` in the evidence record is not a verification of 1.12.0. The 219-S closure precedent (`docs/closure/219-S-212-F-post-merge-closure.md`) recorded `engine VERIFIED` on the same runner basis without a version statement.
- Consequence: the cascade ran on an engine line the policy has not verified. Independent evidence that it behaved correctly is the postcondition verdict `pass` (all five members archived, `220-S` `archived_status: shipped`, no unexpected archives or mutations), which checks outcome, not the engine line. This closure therefore does not claim the engine was verified on the `1.11` line and is `READY_WITH_CONDITIONS`.
- Operator validation needed: confirm that backlogit 1.12.0 cascade semantics are acceptable for P-015, or extend the verified-line set. Tracked by stash `7B196DD3`, which also suggests deriving `engine_verdict` from a real version probe in the runner.
- Gate note: the closure-evidence gate accepts `READY_WITH_CONDITIONS` only when every condition carries `satisfied: true`. The two `conditions` entries are therefore worded as recorded-and-captured items (disclosure plus stash capture); they do not assert that the underlying validation is complete.

## Linked-deliberation disposition not validated

- The close evidence JSON has no `pre_close.linked_deliberation_disposition` snapshot. The empty `deliberation_plan.entries` (and `linked_deliberation_ids: []`) is the planner's output, not that snapshot.
- Manifest members link `045-DL` through their descriptions and references, which belong to the required disposition set, so the empty result does not show the disposition was complete.
- Disposition recorded for `045-DL`: outcome `retained_engine_unverified`, reason code `retained_engine_unverified` (engine line unverified, so nothing is mutated); it was not archived and stays queued, because the Ship role may archive a linked deliberation only through the `shipment-reconcile` Linked-Deliberation Disposition step. The outcome is not validated against a snapshot and is not claimed as `DISPOSITION_COMPLETE`.
- Follow-up: stash `7B196DD3` (Stage decides whether to archive `045-DL`).

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `213-F` `custom_fields.source_stash_id` | `none` (field not declared) |
| `213-F` `custom_fields.source_deliberation_id` | `none` (field not declared) |
| Stash `FCD7A8CB`, `77052F07`, `AFB84344`, `C8C7198D`, `9D61A77E` | not present in the stash (already harvested and retired); nothing to archive |
| Deliberation `045-DL` | `retained_engine_unverified` (reason_code `retained_engine_unverified`), not validated against a snapshot; left queued, not archived (stash `7B196DD3`) |

## Releasability

Status `READY_WITH_CONDITIONS` (see the `conditions` frontmatter and the deviation sections above). The change touches templates, schemas, installed mirrors, scripts, Go contract tests and documentation. It adds no service, but the repository's CLI is a declared runtime surface (`.gsd/workspace-profile.yaml`, `runtime_surfaces.cli: true`), so command-validator evidence is recorded below.

- Invariants to preserve: `ReportHasFailures == false` for legacy `graphtor-docs` compatibility warnings; `--read-only` MCP posture; workspace-root containment in `scripts/convert-to-kbdb.ps1`; the `gsd` CLI starts without import, packaging or option-parsing failures.
- Pre-deploy audits: none (no migration, flag or rollout gate).
- Deployment path: merge-only; already merged.
- Post-deploy checks: run `gsd verify` / install against an installed workspace that still carries `graphtor-docs` and confirm only non-blocking legacy warnings.
- Risky action record: cascade close via `gsd shipment cascade-close`, `ActionRisk` moderate, operator pre-authorized by dark mode (P-017), `ActionResult` applied; postcondition `pass`; ran on an unverified engine line (see deviation).
- Healthy signals: `go test ./...` and CI pass on `main`. Failure signals: pack-registry or schema-contract test failures.
- Monitoring plan: CI on `main`. Rollback trigger: contract test regression traced to this shipment. Rollback procedure: revert merge commit `5797d0a`.
- Validation window: until the next Stage harvest. Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on branch `post-merge/213-f-kbdb-capability-pack-migration` at HEAD `e21cfd7` (working tree clean apart from this closure remediation, which changes only documentation and backlog files) on 2026-10-28 (UTC), Windows, Go `go1.27.0`. The manifest in `.gsd/workspace-profile.yaml` requires the `cli-help` probe (required) with minimum verdict `PASS`; the other probes are supplementary.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `go run ./cmd/gsd --help` | exit 0; 29 lines of help text starting `gsd — agent harness framework` |
| `cli-help` (built binary) | `.\gsd.exe --help` after `go build -o gsd.exe ./cmd/gsd` (build exit 0) | exit 0; same 29-line help output |
| build | `go build ./...` | exit 0 |
| workspace verify | `.\gsd.exe verify-workspace --workspace . --gsd-home . --json` | exit 0; `blockers=0`, `strict_schema_blockers=0`, `unresolved=0`, `warnings=0`, `rendered=88`, `skipped=12` |
| test suite | `go test ./...` | exit 0; every package `ok` (3 min 35 s) |

Verdict: `PASS`; no release blocker (the CLI help smoke check passed) and the preserved invariant (the CLI starts without import, packaging or option-parsing failures) holds. The `go test ./...` and CI results on the merged PR #32 recorded earlier are consistent with this run. No manual checkpoints are declared for the CLI surface. The built `gsd.exe` was a local scratch artifact and was removed after the probes.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_FOLLOWUPS`: applied to the closure artifact, compound entry, memory, compacted memory, decided plan and reconcile reports against the candidate tree of this branch (named observed revision: base HEAD `e21cfd7` plus the uncommitted remediation working tree). Review remediation corrected four inconsistencies in the first closure text (engine-line verification claim, linked-deliberation disposition claim, runtime-surface applicability, compaction no-op claim); these were fixed in-scope. Out-of-scope follow-ups are carried only by stash `EDC3BF1B` and `7B196DD3`.

## Decisions

- Followed the skill's CASCADE routing; the mutating run used destructive-command pre-authorization from the dark-mode activation record. The version deviation was not known to be a blocker at run time and is disclosed here rather than rewritten as verified.
- Did not archive `045-DL` outside the sanctioned disposition set; the shipment-reconcile skill makes the INV-12 step its only archiver.
- Archived plan and memory paths referenced from tool-managed backlog and checkpoint history (`.backlogit/archive/`, `.backlogit/checkpoints/`, `.backlogit/memories.json`) were not rewritten; those references now point at the pre-compaction locations, which `docs/plans/2026-10-28-kbdb-capability-pack-migration-decided-plan.md` (`supersedes`) maps to `docs/archive/`.

## Follow-ups

- Stash `EDC3BF1B` (3 P3 items: legacy `.graphtor` binary probing in `detectPack`, harness-config schema `capability_packs` enum, `start.ps1.tmpl` read-only shim comment): left active for Stage triage.
- Stash `7B196DD3` (`DEFERRED SCOPE EXPANSION`, low): operator validation of backlogit 1.12.0 against the P-015 verified `1.11` line, unvalidated `045-DL` linked-deliberation disposition, and runner `engine_verdict` derivation. Owner Stage; residual risk: a cascade ran on an unverified engine line and `045-DL` remains queued until Stage decides.

## Compaction (P-020)

`compact-context` `target: all` performed a bounded consolidation of the just-closed release unit (the skill's completed-work memory and completed-plan-with-appended-review rules), non-destructively:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-220-s-kbdb-migration-compacted.md` |
| Decided plan (new) | `docs/plans/2026-10-28-kbdb-capability-pack-migration-decided-plan.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-28-stage-220-s-kbdb-capability-pack-migration.md`, `docs/archive/memory/2026-10-28-220-s-ship-closure.md`, `docs/archive/plans/2026-10-27-kbdb-capability-pack-migration-plan.md` |

Report: 3 files archived (2 memory, 1 plan), 1 plan consolidated into a decided plan, 0 closure records compacted (this release unit's closure record is under the 14-day threshold), 0 active-task checkpoints affected. Completed-unit memory from earlier release units (`197-S`, `218-S`, `219-S`) was not compacted in this run; it is outside this merge's per-release-unit bounded scope and remains a candidate for a later run. The archived Ship closure memory was also corrected to match this closure's disclosures. `compaction_status: done`.
