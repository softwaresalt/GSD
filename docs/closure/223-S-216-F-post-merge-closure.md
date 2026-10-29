---
shipment_id: "223-S"
feature_id: "216-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "b82c2710b1435860f2690b18cee969cd591b0f99"
close_path: "cascade"
close_evidence: "docs/closure/evidence/223-S-216-F-close-evidence.json"
conditions:
  - condition: "Disclosure and Stage-owned capture of the engine-version verification gap: the cascade ran on backlogit 1.12.0 and the runner's engine_verdict is a literal VERIFIED with no recorded contemporaneous probe. This condition is satisfied only as disclosure plus capture (stash D1B35CEC / 7B196DD3); engine validation was NOT performed, is NOT claimed, and remains an open Stage/operator follow-up that closure does not assert."
    satisfied: true
    evidence: "docs/closure/223-S-216-F-post-merge-closure.md#close-path-and-verification-gaps"
  - condition: "Disclosure that linked-deliberation disposition is NOT validated: the close evidence deliberation_plan is empty (dry_run, no entries) and the Go planner ignores description text, so DISPOSITION_COMPLETE is not claimed. This condition is satisfied only as disclosure; no disposition was verified or performed, and none is asserted."
    satisfied: true
    evidence: "docs/closure/223-S-216-F-post-merge-closure.md#close-path-and-verification-gaps"
---

# Post-Merge Closure: 223-S / 216-F

Track 8: operation substrate projection, installed-workspace surface resolution, verify-workspace containment, and hold-aware eligibility.

## Summary

- Feature PR #49 merged to `main` as `b82c2710b1435860f2690b18cee969cd591b0f99` (merge commit, two parents); reviewed HEAD `8d7be35ef9fdeb1f942a7a72ef71c3b510a6c866`, last code-affecting HEAD `aef119579e1e0514e919acfe0a895a9abba0d987`.
- Tasks `216.001-T`..`216.005-T` completed and archived. Per-task commits: `d585636` (installed-workspace surface resolution), `f0f93f4` (review record-result and recover-recording ops), `692cbbc` (verify-workspace containment), `ef64409` (hold-aware eligibility), `a80f905` (docs, hold-scan guidance, config 1.3.0, manifest).
- Local review: 0 P0/P1. Copilot review on PR #49 ran four rounds; 23 findings, all fixed, resolved or dispositioned. Round 4 was operator-authorized: `6941e6a` re-resolves directory-vs-archive home precedence during the post-read recheck, and `aef1195` clears the ZIP binding in `SetGSDHome` when rebinding to a directory (a defect in the round-4 approach, fixed as a same-contract completion). The P-018 gate returned PASS (0 unresolved) on `8d7be35` immediately before merge; CI was green.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/223-S-pre-20261029T053900Z.md`; authored immediately before the mutating cascade started at `05:30:47Z`, and the filename timestamp is nominal, not an observation time; contemporaneous evidence is the pre-close record in `docs/closure/evidence/223-S-216-F-close-evidence.json`): classifier `CASCADE`, qualifying features `[216-F]`.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0; the mutating `--detach` run exited 0, postcondition `pass`. `223-S` is archived with `archived_status: shipped`, `216-F` archived. No direct `backlogit shipment ship` call was made by Ship.
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/223-S-post-20261029T054500Z.md`).

## Close path and verification gaps

- **Engine line**: the runner assigns `engine_verdict: VERIFIED` as a literal and the evidence records no contemporaneous probe or pre-invocation re-probe; operator disposition of the 1.12.0 cascade semantics remains outstanding (stash `D1B35CEC`, existing `7B196DD3`).
- **Postcondition scope**: the postcondition verifies archival transitions (feature to archive, tasks `done` to `archived`), not byte invariance of members. Do not reuse the evidence as proof that no member changed.
- **Linked deliberations**: the evidence `deliberation_plan` is empty and the planner does not scan description text, so disposition is unverified; none was archived or evaluated.

## Releasability

Status `READY_WITH_CONDITIONS`. The two conditions are satisfied only as disclosures with Stage-owned follow-up capture; neither is a verification, and `satisfied: true` in the frontmatter must not be read as engine validation or deliberation disposition, which remain unverified and unclaimed. The change adds Go packages and operations (`internal/harnesssurfaces`, `internal/harnessread`, `internal/ops`, `internal/gates`, `internal/verifyworkspace`, `internal/cli`), agent and skill templates with their installed mirrors, and config; `runtime_surfaces.cli: true` applies.

- Invariants to preserve: manifest checksums match installed mirrors (`verify-workspace` exit 0); the harness surface recheck fails closed on any home-selection change; the implemented stash hold checks fail closed on truncated or unreadable stash input. Known remaining limitations (deferred, stash `F7ECBA29`): `loadHoldItems` skips malformed queue-item frontmatter and `EvaluateWorkspaceHolds` returns an empty successful result when backlog-root resolution fails, so a malformed queue item or an unresolved backlog root can hide a hold rather than block eligibility.
- Monitoring plan: CI on `main`; `gsd gate copilot-review` on every subsequent PR. Rollback trigger: a gate false-block, hold-eligibility regression or containment regression traced to this shipment. Rollback procedure: `git revert -m 1 b82c2710b1435860f2690b18cee969cd591b0f99` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: until the next Stage harvest. Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/216-f-track-8-operation-substrate-projection` at merged `main` (`b82c271`) on 2026-10-29 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, no blockers |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, no blocking records |
| vet | `go vet ./...` | exit 0 |
| test suite | `go test ./... -count=1` | every package reported `ok` |
| copilot-review gate | `gsd gate copilot-review 49 --repo softwaresalt/GSD --enforcement required` | PASS (exit 0) |

Verdict: `PASS`; no release blocker. Scratch binaries live under the Git-ignored `.proof-scratch/` and are not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_CLEAN`: the closure artifact, close evidence, reconcile reports, session memory and compacted memory were checked against each other for shipment/feature IDs, merge SHA, close path and gap disclosures; no inconsistencies found.

## Decisions

- Followed the skill's CASCADE routing under dark-mode destructive-command pre-authorization.
- Fixed the `SetGSDHome` ZIP-binding defect in round 4 rather than deferring it: it was a direct defect in the authorized fix (P-021 C1).

## Follow-ups

- Stash `9152666E` (bounded streaming bundle reader), `F7ECBA29` (holds loaders fail closed on unreadable input), `E1A8A538` (review recorder lock ordering), `610CBAA9` (recover-recording liveness coordination), `A602872A` (Stage agent tool grants for review ops). Stash `D1B35CEC` (1.12.0 engine-line validation). Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-223-s-track8-substrate-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-28-223-s-stage-track8-substrate-verification.md`, `docs/archive/memory/2026-10-28-223-s-ship-closure.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
