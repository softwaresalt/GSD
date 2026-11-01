---
shipment_id: "231-S"
feature_id: "224-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "d91364be595b279c952b6bc7ad5e60dcd8db27e5"
close_path: "cascade"
close_evidence: "docs/closure/evidence/231-S-224-F-close-evidence.json"
conditions: []
---

# Post-Merge Closure: 231-S / 224-F

CAP-C1 (batch 3 of 3): Copilot-review gate hardening (effective-permission and `User`-typed verification of `Copilot-Review-Body-Disposition` markers, real thread `databaseId` anchors), safe `gh` resolution, mandatory `--operator-reason` and durable JSONL auditing of `--force`, `--enforcement disabled` and `--gh`, review-recorder `artifact_body_file` read-source containment, P-018 and `github-pr-automation` reconciliation, and a `copilot-review` CI job with its operator guide.

## Summary

- Feature PR #71 merged to `main` as `d91364be595b279c952b6bc7ad5e60dcd8db27e5` (merge commit, two parents verified: `aa9dc09` and `793199f`); reviewed HEAD and PR HEAD `793199fc9d2aec6834d5a0b8ba40ecd91868e3ea`. The last code-affecting commit is `793199f`; no later commit changes Go code.
- Tasks `224.001-T`..`224.005-T` completed and archived. Per-task commits: `9553352` (`224.001-T`), `7e970cb` (`224.002-T`), `2a02506` (`224.003-T`), `b62be1b` (`224.004-T`), `1327a6c` and `815dbc4` (`224.005-T`, the latter adding the Ship Step 3 readiness clarification and the `ci-gate` `needs:` test alignment). Review-fix commits: `092f4f6` (local review), `ea757b0` and `793199f` (Copilot rounds 1 and 2). `224.001-T` to `224.004-T` took the harness-ready route; `224.005-T` declares `harness-surface:none`.
- Review: the local adversarial review fixes landed in `092f4f6`. Copilot reviewed PR #71 in three rounds (3, 1 and 1 findings); rounds 1 and 2 were fixed and their threads resolved, and the round 3 review-body finding (hard-linked audit destination) was deferred as stash `08ED26C7` under P-021 C1/C2 and dispositioned with `Copilot-Review-Body-Disposition: 5726631503`. The 3-cycle limit was not exceeded. `gsd gate copilot-review 71 --repo softwaresalt/GSD --enforcement auto` returned PASS on `793199f` (0 blocking, 0 advisory, 5 resolved) and was re-run immediately before merge (PASS). CI (`ci gate`, `detect code changes`, `markdownlint`, `pipeline-topology (ambient)`, `test`, `copilot-review (P-018)`) was green; the `copilot-review (P-018)` job failed while the review was pending and passed on a same-HEAD re-run.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/231-S-pre-20261101T053944Z.md`; the filename timestamp is nominal). Classifier `CASCADE`, qualifying features `[224-F]`. Step 0(d) agreement check: `agreed` (`pre_close.classifier_verdict: CASCADE`, `selected_close_path: cascade` and `engine_verdict: VERIFIED` in the committed record match the Pre-Mode report).
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 (engine `VERIFIED` on the CLI surface); the mutating `--detach --timeout 2500` run (N = 7 closure-scope artifacts, reference budget `B = ceil(1.5 * (800 + 45 * 7)) = 1673` s, raised for host-load margin) returned exit 9, then `--poll --wait 150` returned a final exit 0 (`outcome_source: journal_outcome`), postcondition `pass`, 105.6 s command duration, `member_mutations_detected: []`. `231-S` is archived with `archived_status: shipped`; `224-F` and tasks `224.001-T`..`224.005-T` are archived (`archived_status: done`). No direct `backlogit shipment ship` call was made by Ship.
- Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` with no archival: the disposition set was empty. `mode: post` returned `PROCEED` (`.backlogit/reconcile/231-S-post-20261101T054230Z.md`; nominal filename timestamp).

## Close path and verification gaps

- **Engine line (contemporaneous)**: `pre_close.engine_semantics` records the contemporaneous CLI probe and `engine_verdict: VERIFIED`; the mutating run re-probed without difference.
- **Supervisor run**: the mutating close used the root `gsd.exe` rebuilt from merged `main`. The `--detach` call returned exit 9 and `--poll` returned a final exit 0 directly; no exit 7 occurred.
- **Closure-condition governance**: no open (`satisfied: false`) closure condition remains (`conditions: []`), so no `closure-condition` tracking task or successor `blocks` edge was needed.
- **Lock handling gap (disclosed)**: the single-writer advisory lock `.backlogit/queue/.231-S.md.lock` was acquired with `scripts/acquire_lock.ps1` after the unlocked `--classify-only` probe, but the capability token was captured in a PowerShell process that ended with its tool call and was never retained, so it could not be passed to `release_lock` with `-Token`. `-Force` is operator-only and was deliberately not used. The lock file is Git-ignored (`**/.*.lock`), the cascade archived its target, and it remains as residue like the many other `.<id>.md.lock` files already in `.backlogit/queue/`. The lock still covered the mutating run's revalidation, but the skill's Post-Mode lock release was not performed. An operator can remove the residue with `scripts/release_lock.ps1 .backlogit/queue/231-S.md -Force` if desired.
- **Branch hygiene**: `git checkout main` aborted because an uncommitted stash entry (`08ED26C7`) was in the worktree, so the following `git pull --ff-only` fast-forwarded the feature branch to the merge commit and the closure branch was created from it, which equals `origin/main`; local `main` was then moved to `origin/main` with `git branch -f`. The stash entry was committed on the closure branch as a carry-forward capture.
- **Review-thread reply handling**: replies used the REST `replies` endpoint with BOM-less file-backed bodies; a first batch loop flattened an array element in the thread-resolve call, so the threads were then resolved in a separate GraphQL loop. The round 3 disposition marker was posted as a file-backed PR comment.
- **Workspace binary**: the root `gsd.exe` was rebuilt from the merged tree before closure; previous binaries were moved under `.proof-scratch/`. `.proof-scratch/gsd-locked-old.exe` was not touched.

## Releasability

Status `READY` (workspace profile: releasability not required; `runtime_surfaces.cli: true` applies). The change adds Go gate and CLI behavior (marker verification, `--operator-reason` and audit enforcement for `gsd gate copilot-review`, a hardened audit writer, recorder read-source containment), the `copilot-review` CI job, instruction, policy and agent text, and tests.

- Invariants to preserve: a `Copilot-Review-Body-Disposition` marker counts only from a `User`-typed `OWNER`/`MEMBER`/`COLLABORATOR` with verified `write`/`maintain`/`admin` permission (otherwise `VERIFY_FAILED`); `--force`, `--enforcement disabled` and `--gh` require `--operator-reason` and an audit record in `.gsd/gates/copilot-review-force.jsonl`, and an unwritable, unterminated or unsynced audit fails the run closed (`AUDIT_FAILED`) while a `--force` on a passing gate is still audited; `review_record-result` reads `artifact_body_file` only from `.md`/`.txt` under the docs root or `.gsd/scratch/` and refuses plan, manifest and artifact target paths; `ci-gate` aggregates `changes`, `test`, `markdownlint`, `topology-check` and `copilot-review`; templates and mirrors stay in render parity with manifest checksums (`gsd verify-workspace` 0 drift).
- Monitoring plan: CI on `main` (`test`, `markdownlint`, `pipeline-topology`, `copilot-review`); `gsd verify-workspace` (0 blockers, 0 warnings); `gsd gate copilot-review` on every subsequent PR; watch for a spurious `AUDIT_FAILED` on a legitimately writable workspace and for `VERIFY_FAILED` on a valid marker author. Rollback trigger: a valid override or disposition marker rejected, or the new CI job blocking a legitimate PR. Rollback procedure: `git revert -m 1 d91364be595b279c952b6bc7ad5e60dcd8db27e5` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: starts at this merge and closes after the next PR gated by the merged `copilot-review` job and gate. Owner: Ship/operator. This is monitoring guidance and not an open closure condition.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/224-f-copilot-review-gate-and-recorder-hardening` at merged `main` (`d91364b`) on 2026-11-01 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build -o gsd.exe ./cmd/gsd` | exit 0 |
| build | `go build ./...` | exit 0 |
| vet | `go vet ./...` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, blockers 0, warnings 0 |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, 31 records, no blocking records (before this closure's checkpoint was created and resolved) |
| test suite | `go test ./...` | every package `ok` at `815dbc4` (one Windows temp-file rename flake in `internal/shipmentclose` passed on isolated re-run); `internal/cli`, `internal/gates` and `internal/ops` re-run green after each review-fix round; CI `test` green on `793199f` |
| live cascade close | `gsd shipment cascade-close --classify-only`, then `--detach --timeout 2500` and `--poll` | classify exit 0; detach exit 9 then final exit 0 |
| copilot-review gate | `gsd gate copilot-review 71 --repo softwaresalt/GSD --enforcement auto` | PASS (exit 0) |

Verdict: `PASS`; no release blocker. Scratch material lives under the Git-ignored `.proof-scratch/` and is not committed.

## Documentation audit

Feature audit outcome: `AUDIT_FOLLOWUPS` (template and mirror pairs, policy text, the operator guide and manifest checksums consistent; `verify-workspace` 0 drift; out-of-scope audit findings captured as deferred entries `F9AD98A6`, `1211C319`, `DDB1E557`, `712B7D3C`, `587D82C1`). Delta re-audit of the closure artifacts created in this closure: closure artifact, close-evidence record, Pre- and Post-Mode reports, compacted memory and the redirect stub were read for consistency (merge SHA, parents, commit IDs, stash IDs and round counts agree); no finding.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `custom_fields.source_stash_id` on 224-F / 231-S | not set; the 11 consumed stash entries (`3FC709F9`, `F373C349`, `5383C4C3`, `F15933A0`, `ED0AE060`, `9C89DF42`, `C1177E75`, `2E6761C1`, `F5E3A976`, `1AD61D32`, `BE43E5F1`) were archived by Stage harvest, so there is no entry left to retire |
| `custom_fields.source_deliberation_id` / `linked_deliberation_disposition` | no `source_deliberation_id` set; disposition set empty (`DISPOSITION_COMPLETE`, zero archivals); the deliberation document under `docs/decisions/` is a plan reference, not a backlog deliberation record |

Report: `[SHIP] Source artifacts archived: 0 stash, 0 deliberations`.

## Decisions

- **P-021 C1 classification of the round 3 Copilot finding**: hard-link refusal for the audit destination is a new containment class (the authorized change specified workspace containment with symlink/reparse refusal), also reaches the pre-existing `AppendForceAudit` baseline and needs platform-specific code, so it was captured as `08ED26C7` (`requires deliberation: yes`) and not fixed in this PR. Round 1 and 2 findings were in scope and were fixed.
- **Readiness wording (P-021 C1/C2/C3)**: the Ship Step 3 clarification now states that a captured out-of-scope finding yields `READY_WITH_FOLLOWUPS` only when no independent blocking condition remains (an unresolved in-scope P0/P1 finding or a machine-readable gate contradiction still yields `BLOCKED`), after Copilot round 1 showed the first wording cleared unresolved blockers.
- Followed the skill's CASCADE routing under the dark-mode destructive-command pre-authorization (`gsd shipment cascade-close` for `231-S` named in the activation contract); the mutating run used `--detach` followed by `--poll`.
- Merged PR #71 with `--merge` under the pre-authorized merge approval after P-014 (local readiness at the current HEAD) and P-018 (PASS) with green CI; the admin fallback was not needed or used.

## Follow-ups

- Stash `F9AD98A6`, `1211C319`, `DDB1E557` (cross-platform handle-bound review-recorder reads), `712B7D3C`, `587D82C1` and `08ED26C7` (hard-linked audit destination): deferred scope expansions captured per P-021 C2. Owner: Stage. Optional operator action: remove the ignored lock residue `.backlogit/queue/.231-S.md.lock` (see the lock handling gap above).

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-11-01-231-s-copilot-review-gate-and-recorder-hardening-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-30-stage-231-s-copilot-review-gate-and-recorder-hardening.md`, `docs/archive/memory/2026-11-01-231-s-ship-closure.md` |
| Redirect stub (keeps the Stage checkpoint `context.memory_path` navigable) | `docs/memory/2026-10-30/2026-10-30-stage-231-s-copilot-review-gate-and-recorder-hardening.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
