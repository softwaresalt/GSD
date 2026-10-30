---
shipment_id: "226-S"
feature_id: "219-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "5ddd22ef6d2328fa488a2047967af358037a6158"
close_path: "cascade"
close_evidence: "docs/closure/evidence/226-S-219-F-close-evidence.json"
conditions: []
---

# Post-Merge Closure: 226-S / 219-F

CAP-7: cascade-close engine compatibility registry, contemporaneous engine probe, Go-port verification and INV-12 planner hardening, authorize/supersession/recover hardening, and policy/skill/runbook/manifest alignment.

## Summary

- Feature PR #57 merged to `main` as `5ddd22ef6d2328fa488a2047967af358037a6158` (merge commit, two parents); reviewed HEAD `ae9c1c2da4a5c82ca748ff4ce17bfffc93df73a4`, last code-affecting HEAD `ae9c1c2da4a5c82ca748ff4ce17bfffc93df73a4`.
- Tasks `219.001-T`..`219.005-T` completed and archived. Per-task commits: `629d1ae` (`BacklogitEngineCompatibilityRegistry`, `VerifiedCascadeEngineMinorLines` `1.11`/`1.12`, `AssessCascadeEngineSemantics`, `SelectClosePath`, `ProbeBacklogitVersionCLI`, `verify-workspace` `backlogit_engine_compatibility` advisory check), `36a75ee` (transitive descendant inertness allowlist, archive-resident `done` classification, out-of-manifest and deliberation byte-invariance, `ComputeLinkedDeliberationDisposition`), `d473cb7` (contemporaneous CLI probe, pre-invocation re-probe with exit 4, fail-closed exit 3, full `pre_close` evidence fields), `60f5a09` (authorize validity 120 s / window 180 s helpers, `ComputeCascadeTimeoutBudget`, `mutation_state` and `--replace-pre-close` supersession, honest `--recover` facts, recovery lock cleanup, `WriteCappedStream`), `f5a0098` (policy 1.43.0, shipment-reconcile skill, runbook, compatibility matrix, manifest checksums).
- Local review: Correctness and Evidence Consistency personas; one P1 (non-Windows `IsProcessAlive`) was pre-existing on `main` and deferred. In-scope P2/P3 findings and nine documentation accuracy findings were fixed in `d2da20d`. Copilot review on PR #57 completed two reviews with one fix cycle: the initial review on `3018894` raised 1 thread (untrusted journal streams in `--recover`), fixed in `ae9c1c2`, replied and resolved; the re-review on `ae9c1c2` (`2026-10-30T07:10:09Z`) reported no open issues. The P-018 gate returned PASS on `ae9c1c2` immediately before merge; CI was green.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/226-S-pre-20261030T071230Z.md`; the filename timestamp is nominal, not an observation time; contemporaneous evidence is the pre-close record in `docs/closure/evidence/226-S-219-F-close-evidence.json`): classifier `CASCADE`, qualifying features `[219-F]`. Step 0(d) agreement check: `agreed` (the evidence record's `pre_close.classifier_verdict: CASCADE`, `pre_close.qualifying_feature_ids: [219-F]` and `selected_close_path: cascade` match the Pre-Mode report).
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0; the mutating `--detach` run exited 0, postcondition `pass`, `mutation_state: completed`. `226-S` is archived with `archived_status: shipped`; `219-F` and tasks archived. No direct `backlogit shipment ship` call was made by Ship.
- Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` with an empty set (no manifest member links a deliberation). `mode: post` returned `PROCEED` (`.backlogit/reconcile/226-S-post-20261030T071430Z.md`; nominal filename timestamp).

## Close path and verification gaps

- **Engine line (contemporaneous)**: this is the first closure whose evidence record carries the contemporaneous engine probe. `pre_close.engine_semantics` records `probe_surface: cli`, `version: 1.12.0`, `commit: 718e710`, `engine_verdict: VERIFIED`, `minor_line: 1.12`, `verified_minor_lines: [1.11, 1.12]`, and the pre-invocation re-probe matched it exactly. The earlier disclosure condition (literal `VERIFIED` with no probe fields) is retired for this shipment.
- **Postcondition scope**: the postcondition verifies archival transitions and (new) byte-invariance of out-of-manifest descendants and linked deliberations (none existed); manifest members' `commit` fields are rewritten to the merge SHA by the cascade.
- **Unwired behavior (disclosed, not a condition)**: the Go `--detach` path runs the engine in-process; there is no supervisor authorization handshake or `never_started` emission, and `ResolveAuthorizeValiditySeconds`, `DefaultAuthorizeWindowSeconds`, `HostLoadPerArtifactSeconds` and `ComputeCascadeTimeoutBudget` have no production caller. The skill text was qualified accordingly; the wiring is deferred as stash `A06AEEE1`.
- **Plan expectation**: `verify-workspace` at merged `main`: 0 blockers, 0 strict-schema blockers, 0 warnings, 0 unresolved; `backlogit_engine_compatibility` probed 1.12.0 / `718e710` `VERIFIED`.

## Releasability

Status `READY` (workspace profile: releasability not required; `runtime_surfaces.cli: true` applies). The change adds Go behavior in `internal/gates`, `internal/shipmentclose` and `internal/verifyworkspace`, plus policy, skill, template, doc and manifest text.

- Invariants to preserve: an unverified or unprobeable backlogit engine always selects `SAFE_CLOSE` (exit 3) and a re-probe difference exits 4 before any subprocess runs; a symlinked, unreadable or non-regular item file or stream is never silently skipped (fail closed); `--recover` never fabricates `finished_at`/`exit_code` and refuses (exit 10) before tombstoning the lock; `--replace-pre-close` supersedes only a `post_close` with `mutation_state: none` while the shipment is still in `queue/`; manifest checksums match installed mirrors.
- Monitoring plan: CI on `main`; `gsd verify-workspace` advisory `backlogit-engine-version-unverified` after any backlogit upgrade; `gsd gate copilot-review` on every subsequent PR. Rollback trigger: a false `SAFE_CLOSE`/`ENGINE_SEMANTICS_UNVERIFIED` on a verified line, a false `UNSAFE_EXTRA_LIVE_CHILDREN`, or a recover false refusal. Rollback procedure: `git revert -m 1 5ddd22ef6d2328fa488a2047967af358037a6158` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: until the next Stage harvest. Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/219-f-cascade-close-engine-probe-and-registry` at merged `main` (`5ddd22e`) on 2026-10-30 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, blockers 0, strict schema blockers 0, warnings 0, unresolved 0; engine check probed 1.12.0 / `718e710` `VERIFIED` |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, 18 valid records, no blocking records (run before this session's closure checkpoint `checkpoint-20261030-071402.json` was created and resolved) |
| vet | `go vet ./...` | exit 0 |
| test suite | `go test -count=1 ./...` | every package `ok` at the last code-affecting head (CI `test` job green on `ae9c1c2`) |
| copilot-review gate | `gsd gate copilot-review 57 --repo softwaresalt/GSD --enforcement auto` | PASS (exit 0) |

Verdict: `PASS`; no release blocker. Scratch material lives under the Git-ignored `.proof-scratch/` and is not committed.

## Documentation audit

Feature audit outcome `AUDIT_FOLLOWUPS` (Evidence Consistency Reviewer at `f5a0098`; manifest checksums verified, template/mirror parity verified). In-scope findings (F1a, F2, F3, F4, F5, F6, F8, F9, F10) fixed in `d2da20d`; out-of-scope findings deferred as `A06AEEE1` (supervisor/helper wiring) and `3C45433A` (`_ship.agent.md` stale `.py` path, token parity test).

## Decisions

- Followed the skill's CASCADE routing under dark-mode destructive-command pre-authorization; the mutating run used `--detach` (in-process in the current Go implementation).
- Fixed the fail-closed child-index/shared-reference scans, torn-lock recover refusal, stdout truncation downgrade, and the Copilot untrusted-stream finding directly as same-contract-surface completions (P-021 C1); captured everything else before disposition.
- Did not edit stash entries after the single write.

## Follow-ups

- Stash `48FCA1E1` (non-Windows `IsProcessAlive`, high), `C980195A` (lock/evidence ordering, torn-lock classify-only, `WaitDelay`), `45BC65BD` (poll fabricated facts, quiescence cross-host), `A06AEEE1` (detach supervisor handshake, `never_started`, helper wiring), `883C5ABE` (INV-12 corrupt-deliberation pre-block, apply failures, `mutation_state` shipment digest, snippet runes), `3C45433A` (agent-file stale path, token parity test). Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-30-226-s-cascade-close-engine-probe-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-30-stage-226-s-cascade-close-engine-probe-and-registry.md`, `docs/archive/memory/2026-10-30-226-s-ship-closure.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
