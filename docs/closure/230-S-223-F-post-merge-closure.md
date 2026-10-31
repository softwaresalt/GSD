---
shipment_id: "230-S"
feature_id: "223-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "805c30a8391d30fa7e53dee99abb98c2ee7f8441"
close_path: "cascade"
close_evidence: "docs/closure/evidence/230-S-223-F-close-evidence.json"
conditions: []
---

# Post-Merge Closure: 230-S / 223-F

CAP-A2 (Batch 2 of 3): cascade-close POSIX liveness (`Signal(0)`), cross-host `EvaluateQuiescence`, shared recovery and exit-code helpers, anti-fabrication `PollCascadeClose`, lock-first ordering with torn-lock refusal and process-group `WaitDelay`, the production detached supervisor with a bounded two-way lock handoff and the `authorize.json` / `ack.json` / `exit.json` handshake (`never_started`, pre-spawn trust checks, `--message` redaction), the INV-12 corrupt-deliberation pre-gate, apply-failure surfacing, the shipment digest check, rune-safe stderr truncation, and `shipment-reconcile` skill, docs and manifest alignment.

## Summary

- Feature PR #66 merged to `main` as `805c30a8391d30fa7e53dee99abb98c2ee7f8441` (merge commit, two parents verified: `f2af2c7` and `0ca6f38`); reviewed HEAD and PR HEAD `0ca6f38526091d87cecd2c04271f8277ca79de8c`, last Go-code-affecting HEAD `b5de105` (the later `0bbb291` changes skill, template and manifest text only).
- Tasks `223.001-T`..`223.005-T` completed and archived. Per-task commits: `bede191` (platform-split liveness, cross-host quiescence, shared helpers), `2e2745a` (anti-fabrication poll, lock-first ordering, torn-lock refusal, `WaitDelay`), `208661c` (detached supervisor handshake, lock handoff barrier, pre-spawn trust checks), `a9a0329` (INV-12 pre-gate, apply-failure surfacing, digest check, rune-safe stderr) and `c9ddc20` with `4e618cb` (skill template and mirror, manifest checksums). Review-fix commits: `da699cc`, `c577abe`, `097448c`, `82b41ac`, `80ecc49`, `b5de105` and `0bbb291`. Tasks `223.001-T`..`223.004-T` took the harness-ready route (RED recorded before the build); `223.005-T` declares `harness-surface:none`.
- Review: local review ran eleven personas (Correctness, Concurrency twice, Security, Maintainability, Constitution, Scope Boundary, Template Integrity, Schema-CLI-Docs Coupling, Evidence Consistency, Learnings Researcher) and found one P1 (fail-open startup-failure cleanup) fixed in `c577abe`. Copilot reviewed PR #66 in three rounds (8, 9 and 7 findings); rounds 1 and 2 were fixed or captured, and round 3 reached the 3-cycle review-comment limit so all seven findings were captured as a deferred entry with replies and no further push. `gsd gate copilot-review 66 --repo softwaresalt/GSD --enforcement auto` returned PASS on `0ca6f38` (0 blocking, 0 advisory, 24 resolved) and was re-run immediately before merge (PASS). CI (`ci gate`, `detect code changes`, `markdownlint`, `pipeline-topology (ambient)`, `test`) was green.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/230-S-pre-20261031T093100Z.md`; the filename timestamp is nominal, the frontmatter `timestamp` is the observed file creation time `09:30:37Z`). Observed order: the `--classify-only` run wrote its `pre_close` record at `09:29:40Z` (observed at the time; the committed evidence record no longer holds that value because the mutating run re-captured `pre_close` at `captured_at` `09:30:38.6Z` after its own revalidation), the Pre-Mode report was written at `09:30:37Z`, the mutating run was released immediately after (the committed `invocation.started_at` is `09:30:39.78Z`). Classifier `CASCADE`, qualifying features `[223-F]`. Step 0(d) agreement check: `agreed` (`pre_close.classifier_verdict: CASCADE`, `qualifying_feature_ids: [223-F]`, `selected_close_path: cascade` and `engine_verdict: VERIFIED` in the committed record match the Pre-Mode report).
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0 (engine `VERIFIED` on the CLI surface, backlogit 1.12.0 / `718e710`); the mutating `--detach --timeout 2500` run (budget `B = ceil(1.5 * (800 + 45 * 7)) = 1673` s, raised for host-load margin) returned exit 9 about 2 s after start once the supervisor wrote `ack.json`, then finished with exit 0, postcondition `pass`, 88.6 s command duration, `member_mutations_detected: []`. `230-S` is archived with `archived_status: shipped`; `223-F` and tasks `223.001-T`..`223.005-T` are archived (`archived_status: done`). No direct `backlogit shipment ship` call was made by Ship.
- Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` with no archival: the disposition set was empty. `mode: post` returned `PROCEED` (`.backlogit/reconcile/230-S-post-20261031T093500Z.md`; nominal filename timestamp, observed file creation time `09:34:37Z` after the run finished at `09:32:08Z`).

## Close path and verification gaps

- **Engine line (contemporaneous)**: `pre_close.engine_semantics` records the contemporaneous CLI probe (`probe_surface: cli`, version `1.12.0`, commit `718e710`) and `engine_verdict: VERIFIED`; the mutating run re-probed without difference.
- **First production run of the new supervisor**: the mutating close used the binary built from merged `main` (`.proof-scratch/230-s/gsd.exe`), so the detached supervisor, lock handoff barrier and `authorize.json` / `ack.json` / `exit.json` handshake delivered by this shipment ran for real on Windows: `--detach` returned exit 9 in about 2 s, the lock moved to the supervisor PID, the run finished with `exit.json` state `complete`, and the pre_close record carried `authorize_validity_seconds: 120`, `authorize_window_seconds: 180` and `recommended_timeout_budget: 1673`.
- **Transient poll exit 7 (observed gap)**: the first `--poll --wait 90` returned exit 7 (`supervised wrapper process is no longer alive; recovery available`, `phase_written: invoking`) at the instant the supervisor finished (`exit.json`, `outcome.json` and the `post_close` record were written `09:32:08Z`); an immediate re-poll returned exit 0 (`outcome_source: journal_outcome`, `postcondition_verdict: pass`). The run had completed, so nothing was recovered, deleted or re-run, and no `--confirm-owner-dead` or `--confirm-engine-stopped` flag was used. The cause is that `PollCascadeClose` loads the journal before probing wrapper liveness; captured as stash `7B41454B`.
- **Closure-condition governance**: no open (`satisfied: false`) closure condition remains for this shipment (`conditions: []`), so no `closure-condition` tracking task or successor `blocks` edge was needed.
- **Lock handling**: the single-writer lock token was captured once and held in memory only (never written to disk) across Pre-Mode, the classify-only run, the detached mutating run, the disposition step, Post-Mode and release with `-Token` (`RELEASE_EXIT=0`); no other writer was active. The release printed the expected warning that the target file no longer existed because the cascade had archived it.
- **Workspace binary**: the closure's runtime probes ran `go build ./cmd/gsd` in the repository root, which refreshed the Git-ignored root `gsd.exe` to the merged `main` build (a deviation from leaving it untouched; it was not locked and is not tracked). The cascade itself used the separate Git-ignored `.proof-scratch/230-s/gsd.exe`.
- **Operator edit in the worktree**: the operator's `.gsd/config.yaml` routing edit was committed by the operator on the shipment branch as `3efcf44` ("Updated routing."), so it is part of PR #66 and not a foreign closure edit; its LF-normalized checksum was refreshed in `.gsd/harness-manifest.yaml` (`4e618cb`). That commit message is not a conventional commit; it was accepted as residual risk rather than rewritten.
- **Review-thread reply handling**: replies were posted through the REST `replies` endpoint and resolved through the GraphQL `resolveReviewThread` mutation with the thread id passed as a plain variable; one first attempt resolved nothing because the id was an array element, and was re-run.

## Releasability

Status `READY` (workspace profile: releasability not required; `runtime_surfaces.cli: true` applies). The change adds Go cascade-close behavior (platform-split liveness, a detached supervisor with a handshake, lock and subprocess hardening, gate hardening), skill and docs text, a CHANGELOG entry, and tests.

- Invariants to preserve: a supervisor that never starts the engine rolls the evidence back to `pre_close` and reports `never_started` (exit 2) without mutation; `--poll` never fabricates verdict or phase defaults; the pair lock is acquired before evidence is read and torn locks fail closed (exit 7); `--confirm-owner-dead` and `--confirm-engine-stopped` stay operator-only; a corrupt or dual-homed linked deliberation forces `SAFE_CLOSE` before any mutation; templates and mirrors stay in render parity with manifest checksums (`gsd verify-workspace` 0 drift).
- Monitoring plan: CI on `main` (`test`, `markdownlint`, `pipeline-topology`); `gsd verify-workspace` (0 blockers, 0 warnings); `gsd gate copilot-review` on every subsequent PR; watch every `--detach` / `--poll` cascade close for `never_started`, exit 7 on a finished run (stash `7B41454B`), and lock leaks on Windows. Rollback trigger: a cascade close that strands an `invoking` record or a lock without a live supervisor, or a false `never_started` on a healthy host. Rollback procedure: `git revert -m 1 805c30a8391d30fa7e53dee99abb98c2ee7f8441` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: starts at this merge. Completion criterion: the next two cascade closes (the next two shipments Ship closes after this merge, expected `231-S` and the next dark-mode batch) each use `--detach` followed by `--poll` and finish with a final exit 0 (or a correctly routed `never_started` that retries once) without an unexplained exit 7 on a finished run, and `gsd shipment cascade-close --poll` on a Linux host (the POSIX `Signal(0)` path, compile-checked only on this Windows host and covered by CI unit tests) reports a live supervisor as running. Until both are observed, the validation window stays open. Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/223-f-cascade-close-supervisor-and-concurrency` at merged `main` (`805c30a`) on 2026-10-31 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| build | `go build ./...` | exit 0 |
| vet | `go vet ./...` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, blockers 0, warnings 0 |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, 25 valid records, no blocking records (before this session's closure checkpoint was created and resolved) |
| test suite | `go test ./...` | every package `ok` at `82b41ac`; `internal/shipmentclose` and `internal/gates` re-run green at `b5de105`; CI `test` green on `0ca6f38` |
| live cascade close | `gsd shipment cascade-close --classify-only`, then `--detach --timeout 2500` and `--poll` | classify exit 0; detach exit 9 then final exit 0 (one transient poll exit 7, see above) |
| copilot-review gate | `gsd gate copilot-review 66 --repo softwaresalt/GSD --enforcement auto` | PASS (exit 0) |

Verdict: `PASS`; no release blocker. Scratch material lives under the Git-ignored `.proof-scratch/` and is not committed.

## Documentation audit

Feature audit outcome: `AUDIT_FINDINGS_RESOLVED` (three P3 findings from the Evidence Consistency Reviewer: manifest note audit trail fixed in `097448c`, plan wording captured in stash `A00E303B` because the plan is a Stage-owned artifact); template and mirror pairs and manifest checksums consistent (`verify-workspace` 0 drift); the PR body Documentation Consistency Audit records the same outcome. Delta re-audit of the closure artifacts created in this closure: the Evidence Consistency Reviewer found three inconsistencies in the first candidate (the classify-only `pre_close` capture time versus the committed evidence record, the omitted related stash `46FB462C`, and the scope of the "last code-affecting HEAD" wording); they were corrected in the closure artifact and the Pre-Mode report before merge.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `custom_fields.source_stash_id` on 223-F / 230-S | not set; the seven consumed stash entries (`48FCA1E1`, `A06AEEE1`, `45BC65BD`, `C980195A`, `883C5ABE`, `EB8888A2`, `F1AEC34D`) were already archived by Stage harvest, so there is no entry to retire |
| `custom_fields.source_deliberation_id` / `linked_deliberation_disposition` | no `source_deliberation_id` set; disposition set empty (`DISPOSITION_COMPLETE`, zero archivals); the source deliberation document `docs/decisions/2026-10-30-cascade-close-supervisor-and-concurrency-deliberation.md` is a plan reference, not a backlog deliberation record |

Report: `[SHIP] Source artifacts archived: 0 stash, 0 deliberations`.

## Decisions

- **Review-comment cycle limit (P-021 C4)**: PR #66 reached the 3-cycle review-comment limit at Copilot round 3. No operator extension was available, so the seven round-3 findings were captured as deferred entry `83CE20A3`, replied with that ID and resolved without pushing, and the P-018 gate passed on the unchanged HEAD `0ca6f38`. This is a deliberate trade-off: several round-3 items (process-group kill error propagation and reuse window, Windows PATH fallback and tree termination, supervisor scope-drift comparison, `LocateItemFile` error handling) are real hardening gaps now tracked for Stage, not fixed in this shipment, and the skill's `never_started` retry wording is slightly broader than Copilot recommended.
- Followed the skill's CASCADE routing under the dark-mode destructive-command pre-authorization (`gsd shipment cascade-close` for `230-S` named in the activation contract); the mutating run used `--detach` followed by `--poll`.
- Merged PR #66 with `--merge` under the pre-authorized merge approval after P-014 (local readiness at the current HEAD) and P-018 (PASS) with green CI; the admin fallback was not needed or used.
- Plan deviations disclosed rather than edited (the plan is Stage-owned): `RunDetachedSupervisor` lives in `supervisor.go`; attached mode runs `executeSupervisedClose` directly with no authorization handshake; the journal `RunID` is aligned to the lock `RunID`; `PairLock.Release` and `ReclaimAndRelease` refuse foreign-run locks; an ack-then-terminated supervisor returns exit 7 with recovery available; extra files `supervisor.go`, `detach_unix.go`, `detach_windows.go` and their tests (captured in stash `A00E303B`).
- Escalation route: this run executed on `ship.escalation` after the base route falsely halted on an `exit_code: 0`, `forced: false` `pre_claim` pass.

## Follow-ups

- Stash `9111AF8C`, `3BEC34F1`, `A00E303B`, `9CAC4404`, `1303C1FF`, `F2BB162F`, `83CE20A3` (deferred scope expansions captured per P-021 C2 from local review and Copilot rounds 1 to 3) and `7B41454B` (transient poll exit 7 race, a closure follow-up). Related, captured earlier at Stage planning for the same shipment: `46FB462C` (start-versus-cancel arbitration at the supervisor startup-ack timeout boundary, overlapping `3BEC34F1` item 3). Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-31-230-s-cascade-close-supervisor-and-concurrency-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-30-stage-230-s-cascade-close-supervisor-and-concurrency.md`, `docs/archive/memory/2026-10-31-230-s-ship-closure.md` |
| Redirect stub (keeps the Stage checkpoint `context.memory_path` navigable) | `docs/memory/2026-10-30/2026-10-30-stage-230-s-cascade-close-supervisor-and-concurrency.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
