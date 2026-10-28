---
shipment_id: "222-S"
feature_id: "215-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "b26756c3ef1672a3b8f57186effba9ecec35e373"
close_path: "cascade"
close_evidence: "docs/closure/evidence/222-S-215-F-close-evidence.json"
conditions:
  - condition: "Engine-version verification gap disclosed: the cascade ran on backlogit 1.12.0 and the runner's engine_verdict is a literal VERIFIED with no recorded contemporaneous probe_surface/version/commit or matching pre-invocation re-probe. P-015 now lists 1.12 as a verified line by operator instruction, but a later probe cannot establish the pre-mutation check. The disclosure is satisfied here; operator validation of the 1.12.0 cascade semantics remains outstanding (stash 7B196DD3)."
    satisfied: true
    evidence: "docs/closure/222-S-215-F-post-merge-closure.md#close-path-and-verification-gaps"
  - condition: "Linked-deliberation disposition is NOT validated: the close evidence has no pre_close linked_deliberation_disposition snapshot and the Go planner ignores description text (manifest task 215.006-T mentions 046-DL), so DISPOSITION_COMPLETE is not claimed. The capture is satisfied; the disposition itself is not validated or claimed."
    satisfied: true
    evidence: "docs/closure/222-S-215-F-post-merge-closure.md#close-path-and-verification-gaps"
---

# Post-Merge Closure: 222-S / 215-F

PR #35-#44 Copilot review remediations and `gsd gate copilot-review` hardening.

## Summary

- Feature PR #46 merged to `main` as `b26756c3ef1672a3b8f57186effba9ecec35e373` (merge commit, two parents); reviewed HEAD `ff97a24fd686f6305ea066aacf8c4597a25a822d`.
- Tasks `215.001-T`..`215.006-T` completed and archived. Per-task commits: `96aa584` (ops primitives), `7c992a4` (review-authority), `c02742a` (force-audit, branch resolution, archive checkpoint scan), `39d03c1` (copilot-review gate), `455a09e` (templates, mirrors, manifest), `3e7645d` (closure and memory corrections).
- Local review: 0 P0/P1. Copilot review on PR #46 ran three rounds on `b825053`, `dc62ac9`/`93296f8` and `ff97a24`: 5 inline threads and 1 review-body finding (review `5689808519`), all fixed in `c5b3f33`, `dc62ac9`, `93296f8` and `ff97a24`, resolved or dispositioned. The P-018 `gsd gate copilot-review` gate, as hardened by this shipment, returned PASS on `ff97a24` immediately before merge; CI was green.
- PRs #35-#44: all 8 open inline threads (PRs #36, #37, #39, #41, #43) were replied to and resolved; `Copilot-Review-Body-Disposition` comments were posted for reviews `5679433502`, `5683695512`, `5685412601`, `5685544745`, `5686144839`, `5686364388`, `5687267699` and `5687427414`; the hardened gate returned exit 0 on all of PRs #35-#44.
- P-015 now lists `1.11` and `1.12` as verified engine-semantics lines (operator instruction for backlogit 1.12.0); template, installed policy and manifest checksum changed together.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/222-S-pre-20261028T213531Z.md`): classifier `CASCADE`, qualifying features `[215-F]`.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 (runner `engine_verdict` `VERIFIED`, see Close path and verification gaps); the mutating `--detach` run exited 0, postcondition `pass`. `222-S` is archived with `archived_status: shipped`, `215-F` archived. No direct `backlogit shipment ship` call was made by Ship.
- Linked-deliberation disposition: **not validated** (see Close path and verification gaps); `DISPOSITION_COMPLETE` is not claimed.
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/222-S-post-20261028T214000Z.md`).

## Close path and verification gaps

- **Engine line**: the runner assigns `engine_verdict: VERIFIED` as a literal (`internal/shipmentclose/workflow.go`) and the evidence records no contemporaneous `probe_surface`, `version`, `commit` or pre-invocation re-probe. Adding `1.12` to P-015's verified lines is an operator policy decision and does not retroactively establish which binary ran or substitute for the pre-mutation probe; a later probe cannot. The explicit operator disposition for the 1.12.0 cascade semantics remains outstanding (stash `7B196DD3`).
- **Postcondition scope**: the evidence summary (line 284 of the close evidence JSON, preserved unmodified) says all seven members "remained unmutated". That is not byte invariance: every recorded hash changed because the feature moved to the archive and the six tasks changed from `done` to `archived`. These are archival transitions accepted by the verifier. Do not reuse the evidence as proof that no member changed.
- **Linked deliberations**: the close evidence has no `pre_close.linked_deliberation_disposition` snapshot, and its empty `linked_deliberation_ids: []` is the Go planner's output; the planner does not scan description text, while manifest task `215.006-T` mentions `046-DL`. Disposition is therefore unverified; `046-DL` was not archived or evaluated (stash `AD3ED956` / `D5BEB6E2`). Any later verification must be labeled retrospective.

## Releasability

Status `READY_WITH_CONDITIONS` (the two conditions above are disclosed and satisfied as disclosures; neither is a verification). The change hardens Go packages (`internal/ops`, `internal/gates`, `internal/gitops`, `internal/checkpoint`, `internal/cli`), skill and agent templates with their installed mirrors, and closure documentation; `runtime_surfaces.cli: true` applies.

- Invariants to preserve: `TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces` stays at four surfaces; manifest checksums match the installed mirrors (`verify-workspace` exit 0); the copilot-review gate fails closed on missing head metadata, pending requests and undispositioned body findings.
- Monitoring plan: CI on `main`; `gsd gate copilot-review` on every subsequent PR. Rollback trigger: a gate false-block or containment regression traced to this shipment. Rollback procedure: `git revert -m 1 b26756c3ef1672a3b8f57186effba9ecec35e373` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: until the next Stage harvest. Owner: Ship/operator.
- Engine line: see Close path and verification gaps; closure is `READY_WITH_CONDITIONS` rather than `READY` because no contemporaneous engine probe was recorded.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/215-f-pr35-44-copilot-review-remediation` at merged `main` (`b26756c`) on 2026-10-28 (UTC), Windows, `go1.27.0`.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, no blockers |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, no blocking records |
| vet | `go vet ./...` | exit 0 |
| test suite | `go test ./... -count=1` | every package `ok` |
| copilot-review gate | `gsd gate copilot-review <pr> --repo softwaresalt/GSD --enforcement required` for PRs #35-#44 and #46 | PASS (exit 0) |

Verdict: `PASS`; no release blocker. Scratch binaries live under the Git-ignored `.proof-scratch/` and are not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_FOLLOWUPS`: the closure artifact, close evidence, reconcile reports, session memory and compacted memory were checked against the merged branch tree after Copilot's review of the closure PR; the evidence-scope, disposition and engine-verification claims were corrected in all of them. Follow-ups are out-of-scope captures (below), not defects in the audited documents.

## Decisions

- Followed the skill's CASCADE routing under dark-mode destructive-command pre-authorization.
- The `--max-wait` and head-recheck behavior in the hardened gate was exercised live on PR #46 itself.
- Out-of-budget regression test added for a minimal `{"status":"resolved"}` legacy checkpoint (`internal/checkpoint/scan_test.go`) to satisfy `215.005-T` acceptance criterion 2.

## Follow-ups

- Stash `7B196DD3` (low, existing): backlogit 1.12.0 engine-line validation and recording a contemporaneous probe in the cascade runner. Stash `AD3ED956` / `D5BEB6E2` (existing): planner discovery of description-text deliberation mentions. Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-28-222-s-copilot-review-remediation-compacted.md` |
| Original archived, not deleted | `docs/archive/memory/2026-10-28-222-s-ship-closure.md` |

Report: 1 memory file archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
