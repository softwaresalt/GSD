---
shipment_id: "186-S"
feature_id: "180-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "6249f46551c088069c7a6ffb5e116c79ad120e0d"
close_path: "cascade"
close_evidence: "docs/closure/evidence/186-S-180-F-close-evidence.json"
conditions:
  - condition: "Disclose that the cascade ran on backlogit 1.12.0, outside the verified 1.11 engine line, and that the runner's engine_verdict is hard-coded VERIFIED (so it is not a verification), and track operator validation of the 1.12.0 cascade semantics as a separate follow-up (stash D1B35CEC, opened by the 185-S closure). This condition is satisfied by the disclosure and the follow-up only; operator validation of the engine line is NOT recorded and is not claimed."
    satisfied: true
    evidence: "docs/closure/186-S-180-F-post-merge-closure.md#close-path-and-engine-verification-deviation"
  - condition: "Manifest-fixture reconstruction disclosed: only four live verdict manifests exist in this checkout and they form a fourth shape. Two Family-A fixtures and the Family-B fixture are reconstructed and the Family-C fixture is synthetic. The disclosure is satisfied; it does not claim the historical originals were pinned."
    satisfied: true
    evidence: "docs/reviews/2026-10-28-186-s-review-authority-verification-evidence.md and internal/ops/testdata/manifests/README.md"
  - condition: "The recorder and recovery operations have no CLI or MCP entrypoint, so installed target-workspace agents have no supported way to create the manifest harvest now requires. The capture is satisfied; the exposure itself is outstanding (stash 13E449B2, requires deliberation, Stage-owned)."
    satisfied: true
    evidence: ".backlogit/stash.jsonl entry 13E449B2 and PR #39 review thread PRRT_kwDOVWDC_s6xMFYo"
---

# Post-Merge Closure: 186-S / 180-F

PRECURSOR FOUNDATION-3 - review-authority compatibility and atomic recording, absorbing 179-S.

## Summary

- Feature PR #39 merged to `main` as `6249f46551c088069c7a6ffb5e116c79ad120e0d` (merge commit, two parents); reviewed HEAD `dc1755f754c1583597968a27cdfaca1b3417006f`.
- Tasks `180.001-T`..`180.010-T` completed and archived. `internal/ops` now holds the versioned total review-manifest normalizer, canonical strict validator and `EvaluateHarvestAdmission` (bound to the plan by `PlanBinding`), the atomic review-result recorder with recovery, and the mechanical consumer-inventory rule (exactly four surfaces; `.gsd/staging/` excluded by rule).
- ACTIVATE (`180.010-T`) was one commit of exactly five files (four consumer surfaces plus the two `.gsd/harness-manifest.yaml` checksum refreshes). The index-snapshot gate steps 1-8 passed and `HEAD^{tree}` equalled the tree recorded by `git write-tree`. Behaviour change recorded: the former ADVISORY-with-authorization harvest path is removed (fail-closed).
- Local Correctness review: one P1 (admission skipped canonical validation) and one P2 (normalizer dropped an alternate-key source field) fixed with tests; three P3 recorder hardening items deferred as stash `9C62388C`. Evidence-consistency audit: two documentation findings fixed.
- Copilot review on PR #39: 4 medium findings. Three fixed in `6d099a1`, replied to and resolved; one (recorder exposure through the global tool) deferred under P-021 C2 as stash `13E449B2`, replied to and resolved. P-018 `gsd gate copilot-review --enforcement required` returned PASS on the final HEAD; that PASS is historical and predates the later Copilot review `5685412601`. CI (`ci gate`, `test`, `markdownlint`, `pipeline-topology`) green.
- Later Copilot review `5685412601` on PR #39 raised 5 findings: 2 inline threads (`PRRT_kwDOVWDC_s6xMm_K`, `PRRT_kwDOVWDC_s6xMnAH`) and 3 review-body findings. They are remediated in shipment `222-S` (branch commits, merge-integrated later): operation primitives `96aa584`, review-authority (`reviewrecord`, `reviewvalidate`, `reviewconsumers`) `7c992a4`, force-audit / branch / checkpoint `c02742a`, Copilot gate `39d03c1`, and templates / mirrors / manifest `455a09e`.
- Pre-close reconciliation (`mode: pre`, `expected_status: done`, report `.backlogit/reconcile/186-S-pre-20261028T152500Z.md`): all eleven manifest members declared as expected, zero orphans, shipment record `active` (`record-consistent`); classifier `CASCADE`, qualifying feature set `[180-F]`. Outcome `PROCEED`.
- Step 0(d) agreement check: NOT verified (evidence gap). The close-evidence record has no `pre_close.classifier_verdict` or `pre_close.qualifying_feature_ids`, the inputs Step 0(d) prescribes, so the prescribed comparison cannot be claimed. Informal observation only, not a substitute: the record's top-level `classifier_verdict` (`CASCADE`) and its `feature_id` (`180-F`, the only feature member) are consistent with the pre report. The mutating run also performed its own in-process revalidation, which is distinct from this check.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0; the mutating `--detach --timeout 2010` run exited 0 with postcondition verdict `pass`. `186-S` is archived with `archived_status: shipped` and `180-F` is archived. No direct `backlogit shipment ship` call was made by Ship.
- Post-mode check (report `.backlogit/reconcile/186-S-post-20261028T154000Z.md`): archive files present for the shipment and all eleven members, no deleted archive files. Outcome `PROCEED`.

## Close path and engine verification deviation

- P-015 verifies engine semantics only on the `1.11` line. The session's `backlogit` reports `1.12.0`, and the runner sets `engine_verdict` to the constant `VERIFIED`, so that field is not a verification of 1.12.0 (same deviation as the `185-S` closure).
- Independent evidence is the postcondition verdict `pass`. It checks outcome, not the engine line, so closure is `READY_WITH_CONDITIONS`. Operator validation outstanding: stash `D1B35CEC`.

## Fixture disclosure

Of the eight pinned manifest fixtures, four are byte-exact copies of the live `docs/reviews/*-plan-review.md` files, two Family-A (21 keys) and the Family-B (17 keys) fixture are reconstructed because no historical originals exist in this checkout, and the Family-C fixture is synthetic. The four live files form a fourth shape that the normalizer also accepts.

## Linked-deliberation disposition

No linked deliberation is recorded in the `186-S` or `180-F` metadata and the close evidence reports `linked_deliberation_ids: []`. `DISPOSITION_COMPLETE` is therefore not claimed; there was nothing to dispose of. No deliberation was archived.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| Stash `C9CD24F3` | harvested before execution; the shipment carries no `source_stash_id`, so nothing further was archived |
| Deliberation (none linked) | not applicable |

## Releasability

Status `READY_WITH_CONDITIONS`. The change adds Go library code in `internal/ops` and migrates the harvest and plan-review skill surfaces to the manifest gate. No CLI command, MCP operation or registry entry is added, so the shipped `gsd` binary behaviour is unchanged.

- Invariants to preserve: `gsd op allowlist` stays equal to `.mcp.json` `mcpServers.gsd.tools`; the consumer inventory stays at four surfaces; the two skill checksums in `.gsd/harness-manifest.yaml` match the installed files.
- Pre-deploy audits: none. Deployment path: merge-only; already merged.
- Post-deploy checks: `gsd --help` exits 0; `verify-workspace` exits 0; `go test ./...` passes on `main`.
- Rollback: revert the activation commit (it reverts all five members together) or the merge commit `6249f46`.
- Owner: the operator (dark mode). Validation window: until the recorder is exposed through the global tool (stash `13E449B2`).
- Risky action record: cascade close via `gsd shipment cascade-close`, `ActionRisk` moderate, operator pre-authorized by dark mode (P-017), `ActionResult` applied; postcondition `pass`.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on branch `post-merge/180-f-review-authority-compatibility` at merged `main` (`6249f46`) on 2026-10-28 (UTC), Windows. The required probe is `cli-help` (minimum verdict `PASS`).

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | built `gsd` binary `--help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0 |
| test suite | `go test -count=1 ./...` | exit 0; every package `ok` |

Verdict: `PASS`; no release blocker. No manual checkpoints are declared for the CLI surface. The probe binary was built into the Git-ignored `.proof-scratch/` and not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_CLEAN` (post-merge delta audit): applied to the closure artifact, archived session memory, compacted memory and compound learning against the post-merge branch tree. Identifiers, SHAs and stash IDs agree across them and with the ship-time audit recorded in the verification evidence.

## Decisions

- Followed the skill's CASCADE routing with dark-mode destructive-command pre-authorization; the 1.12.0 engine deviation is disclosed, not rewritten as verified.
- Deferred, rather than expanded into, exposing the recorder through the global tool (P-021 C1/C2).
- Executed the compaction by hand following the `185-S` precedent (archive the verbose memory, write one compacted file); the plan `docs/plans/2026-09-18-review-authority-foundation-plan.md` was left untouched because it still carries a live `REMEDIATED-PENDING-REVIEW` disposition.

## Follow-ups

- Stash `13E449B2`: expose `RecordReviewResult` and `RecoverReviewRecording` through `gsd op` / MCP and document the invocation in the plan-review skill (requires deliberation).
- Stash `9C62388C`: recorder multi-fault and format-fidelity hardening (three P3 items).
- Stash `D1B35CEC`: operator validation of the backlogit 1.12.0 cascade engine line.

## Compaction (P-020)

`compact-context` `target: all` was applied non-destructively to the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-186-s-review-authority-foundation-compacted.md` |
| Original archived, not deleted | `docs/archive/memory/2026-10-28-186-s-ship-closure.md` |

Report: 1 memory file archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
