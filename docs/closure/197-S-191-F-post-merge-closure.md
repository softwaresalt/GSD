---
shipment_id: "197-S"
feature_id: "191-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "a9aa1123c2957031e20e77027134511b0cf13990"
close_path: "cascade"
close_evidence: "docs/closure/evidence/197-S-191-F-close-evidence.json"
---

# Post-Merge Closure: 197-S / 191-F

Ship lifecycle Unit D: the `gsd harness verdict` validated-document consumer (`191.001-T`), Ship structural tests (`191.002-T`), Ship activation of the per-task pre-claim step and Restore Contract (`191.003-T`), and the post-activation recovery state-machine fixture (`191.004-T`).

## Summary

- Feature PR #5 merged to `main` as `a9aa1123c2957031e20e77027134511b0cf13990` (merge commit, two parents `bc96341a` and `b530b8aa`, P-009).
- Shipment `197-S` closed via the P-015 `CASCADE` path, invoked only through the mutating `gsd shipment cascade-close`, which runs the engine's `backlogit shipment ship 197-S` as recorded in the evidence (`verification_mode: execute_cascade_ship`); postcondition verdict `pass`. The qualifying feature `191-F` was archived by that cascade (`active` -> `archived`, `archived_status: done`).
- `197-S` is archived with `archived_status: shipped`; `191-F` and `191.001-T` through `191.004-T` are archived with `archived_status: done`.
- Skill reconcile pre-mode report `.backlogit/reconcile/197-S-pre-20261025T204200Z.md` is RETROSPECTIVE: it was written at 20:42:00Z, after the cascade finished (20:41:58Z), so it does not by itself prove the `PROCEED` decision preceded mutation. The pre-mutation evidence is the `--classify-only` record in `docs/closure/evidence/197-S-191-F-close-evidence.json` (phase `pre_close`, classifier `CASCADE`, engine `VERIFIED`), against which the agreement check (`agreed`) was made. Post-mode `PROCEED` (`.backlogit/reconcile/197-S-post-20261025T204600Z.md`).
- Linked-deliberation disposition: none linked.
- No `source_stash_id` was recorded on the shipment or feature; no source stash retirement was needed.

## Activation record (plan Runtime Verification row D)

- Activation commit (D3): `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md` and `.gsd/harness-manifest.yaml` in one commit (feature branch `feat/ship-lifecycle-unit-d`, merged by merge commit). Five Copilot review rounds then changed the same three paths in follow-up review-fix commits, each refreshing the Ship mirror checksum from the raw staged blob (`git cat-file blob :.github/agents/_ship.agent.md`).
- Final Ship mirror checksum (SHA-256 of the LF blob): `ad323a84d079ef058f168a56d0d6487bc8797691ec9be6243a1edc505be8a08e`, equal to the `.gsd/harness-manifest.yaml` entry.
- D3 preflight (4) was satisfied before activation: `gsd harness resolve` over `197-S` returned `HARNESS_READY / 0 / ALL_SURFACES_PRESENT`, accepted by `gsd harness verdict`; `196-S` was shipped.
- Rollback trigger: Ship misroutes or halts a valid task at T1 through T3, or a recovery regression. Rollback is one change with fresh operator approval bound to these exact feature-branch commits (all reachable from merge commit `a9aa1123`): D1 `85eee0c` (verdict consumer, stays), D2 `fd6cf88` (structural tests), D3 activation `e2d912e`, D4 `2e7e857` (recovery fixture), and the review-fix commits `7d6f487`, `7e41967`, `c02e3ee`, `7f2986b`, `b530b8a`. Revert newest-first, limited to path scopes: for each review-fix commit revert only its changes to `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md`, `.gsd/harness-manifest.yaml`, `tests/fixtures/ship_activation/` and `internal/shipmentclose/ship_recovery_state_machine_test.go`, and preserve its D1 fixes (`internal/cli/cli.go`, `internal/harnesssurfaces/verdict*.go`, `CHANGELOG.md`; mixed commits such as `c02e3ee`, `7f2986b`); then revert D4, D3 and D2 test paths. Resolve any modify/delete conflict by hand and rerun the whole suite. Replay checksums from `HEAD:<path>`; land by `chore/` branch PR with a merge commit. D1 stays (inert without the activated text).
- Owner: the operator. Post-activation monitoring (the first three Ship sessions record each T1 outcome) is recorded in Ship's `docs/memory/` session notes and does not hold this shipment open.

## Review and scope notes

- Pre-PR multi-persona adversarial review (Correctness, Security, Maintainability, Architecture, Constitution, Template Integrity, Schema-CLI-Docs) found one P1 (verdict-state routing) and several P2/P3 items; all in-scope items were fixed.
- Copilot review ran five rounds (7, 4, 3, 3 findings, then none); every thread was replied to and resolved, `gsd gate copilot-review` returned `PASS`, and CI was green on the merged HEAD.
- Deferred scope expansions (P-021 C2): `CA0C7331`, `32C6017E`, `8A318465`, `611D6314`, `04617213`, `D919D5D3`.
- D1 tests were written alongside the implementation (no separate RED record); no operator waiver of the D1 RED obligation was obtained, so this is recorded as a residual risk. The plan's Python `test_harness_noclaim_audit.py` inventory has no Go equivalent in this repository, so no noclaim-audit FLOOR was grown or checked.
- IM-14 audits, stated plainly: the shipment merge diff was reviewed at closure (13 non-backlog files: verdict consumer and CLI, embedded schema, two Ship surfaces, manifest, changelog, tests and fixtures; nothing outside the Unit D surfaces). The separate IM-14 non-merge harvest-commit audit and the D3 readiness-record audit were NOT performed as discrete records in this autonomous run; D3's template and mirror lines were instead covered by the pre-PR multi-persona review and five Copilot review rounds. No operator exemption exists for this, so it is residual risk. No IM-14 LEDGER artifact exists in this repository, so there is no LEDGER count to record; the resolver observation ledger is a Unit B concept and is not produced by this diff. The closure PR diff is reviewed in this PR's readiness record.

## Compaction (P-020)

`compact-context` `target: all`: `docs/memory/` held 0 files before the closure session note (below the 40-file / 500 KB threshold); Tier-1 scan-only no-op. `compaction_status: done`.

## Releasability

Agent-text, CLI and test change only; no runtime services touched. Monitoring: first three Ship sessions record T1 outcomes. Rollback: as above. Owner: operator. Follow-ups: the deferred stash entries listed above.
