# Session memory: 230-S / 223-F delivery and post-merge closure (CAP-A2)

## Outcome

Feature PR #66 merged as `805c30a8391d30fa7e53dee99abb98c2ee7f8441` (merge commit, two parents) after a P-018 PASS on `0ca6f38526091d87cecd2c04271f8277ca79de8c` (0 blocking, 24 resolved findings) and green CI. The run executed under dark mode on the `ship.escalation` route (`claude-sonnet-5.5` / `anthropic` / `high` / `long_context`) after the base route falsely halted on an `exit_code: 0`, `forced: false` `pre_claim` pass.

## Key events

* Startup: zero active checkpoints (`gsd checkpoint scan --json`: 25 valid resolved records, none blocking); hold scan of the full 600 KB stash clean; `pre_claim` PASS (`CARRY_FORWARD_ELIGIBLE`); branch ensured through `gsd op git ensure-branch --shipment 230-S`; carry-forward commit contained only `.backlogit/telemetry.jsonl` (`.gsd/config.yaml` was left to the operator, who later committed it as `3efcf44`; its manifest checksum was refreshed in `4e618cb`).
* Backlogit 1.12 shipment claim moved all manifest members to `active` (`scheduler_baseline_claim` is false in the registry), so per-task claims were no-ops.
* Tasks `223.001-T`..`223.004-T` each ran harness-architect (RED recorded, `harness-ready`) then a build-feature implementer (GREEN) through general-purpose subagents; `223.005-T` was a direct docs/manifest edit. Commits: `bede191`, `2e2745a`, `208661c`, `a9a0329` (plus `da699cc` flaky-test fix), `c9ddc20` and `4e618cb`.
* Local review (Correctness, Concurrency, Security, Maintainability, Constitution, Scope Boundary, Template Integrity, Schema-CLI-Docs Coupling, Evidence Consistency, Learnings) found one P1 (fail-open startup-failure cleanup) fixed in `c577abe`; deferred follow-ups were captured as stash `9111AF8C`, `3BEC34F1`, `A00E303B`, `9CAC4404`.
* Copilot review ran three rounds on PR #66: round 1 (8 threads) and round 2 (8 threads plus a review-body finding) were fixed or deferred; round 3 (7 threads) hit the 3-cycle limit, so all were captured (`1303C1FF`, `F2BB162F`, `83CE20A3`) with replies and no further push.
* Cascade close: `--classify-only` exit 0 (CASCADE, engine 1.12.0 / `718e710` VERIFIED), mutating `--detach --timeout 2500` using the binary built from merged `main` (first production use of the new detached supervisor): exit 9 after about 2 s, finished exit 0 with `postcondition_verdict: pass`, command duration 88.6 s, empty disposition set.

## Learnings

* The new `--detach` supervisor works on Windows end to end (ack within about 2 s, lock handed to the supervisor PID, `exit.json` complete), but `--poll` returned a transient exit 7 at the instant the supervisor finished because it loads the journal before probing liveness; an immediate read-only re-poll returned 0 and the committed evidence showed a completed run (historical observation; any future exit 7 still follows the skill's HALT routing). Captured as stash `7B41454B`.
* Windows file-sharing races (rename or remove while another handle is open) dominate the flaky-test class for the lock handoff; a bounded retry helper fixed both the production path and the tests.
* Copilot findings on process-handling code are open-ended; apply the P-021 C1 test per thread, capture adjacent hardening, and use the 3-cycle limit as the stop point. Replying and resolving threads needs the GraphQL thread id as a plain variable (not an array element) in `gh api graphql -f t=...`.
* The operator may commit to `.gsd/config.yaml` on the shipment branch mid-run; reclassify and refresh the manifest checksum instead of assuming it stays dirty.
