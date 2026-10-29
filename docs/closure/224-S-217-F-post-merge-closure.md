---
shipment_id: "224-S"
feature_id: "217-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "f753ad750b673f2fd0cd8a17c98387bd0fa51feb"
close_path: "cascade"
close_evidence: "docs/closure/evidence/224-S-217-F-close-evidence.json"
conditions:
  - condition: "Disclosure and Stage-owned capture of the engine-version verification gap: the cascade ran on the installed backlogit build and the runner's engine_verdict is a literal VERIFIED with no recorded contemporaneous probe. This condition is satisfied only as disclosure plus the existing Stage captures (stash D1B35CEC / 7B196DD3); engine validation was NOT performed, is NOT claimed, and remains an open Stage/operator follow-up that closure does not assert."
    satisfied: true
    evidence: "docs/closure/224-S-217-F-post-merge-closure.md#close-path-and-verification-gaps"
  - condition: "Disclosure that the review-lock hard-link hazard and new-directory durability are known residual risks, deferred as stash 03D7E481 and A0FBAC76 with Copilot threads replied and resolved under P-021 C2; neither is fixed or claimed fixed by this shipment."
    satisfied: true
    evidence: "docs/closure/224-S-217-F-post-merge-closure.md#follow-ups"
---

# Post-Merge Closure: 224-S / 217-F

Track 8 follow-up: bounded bundle streaming, fail-closed hold scanning, per-manifest review-recorder lock and liveness, `internal/ops` primitive hardening, and Stage/Orchestrator agent tool grants.

## Summary

- Feature PR #52 merged to `main` as `f753ad750b673f2fd0cd8a17c98387bd0fa51feb` (merge commit, two parents `11eb9f27b37a1f7197643f8da03c5881505b889a` and `f79ccb7decf74d3c7ab67acd73cff3e3daddf612`); reviewed HEAD `f79ccb7decf74d3c7ab67acd73cff3e3daddf612`, last code-affecting HEAD `f79ccb7decf74d3c7ab67acd73cff3e3daddf612`.
- Tasks `217.001-T`..`217.005-T` completed and archived. Per-task commits: `d1aec5c` (bounded streaming reader API and `readHomeZip` wiring), `aa175e8` (fail-closed queue-item and backlog-root hold scan), `65daf54` (per-manifest OS-released review lock, `RECORDING_ACTIVE`), `2fd4e88` (exec output cap and working-dir validation, atomic-write symlink refusal and `ErrAtomicWriteParentSync`, recorder directory-sync durability, ADS and reserved-name containment), `c4455f9` (Stage review MCP grants, Orchestrator guarded backlogit tool list, harness-manifest checksums).
- Local review: eight personas (Correctness, Security, Concurrency, Constitution, Maintainability, Template Integrity, Evidence Consistency, Learnings Researcher), 0 P0/P1; one review-fix cycle (`180977d`) with documentation, single lock-name rule and test-robustness fixes; nine deferred stash entries captured. Copilot review on PR #52 ran three rounds: round 1 (2 threads, hard-link lock leaf and new-directory durability) out of P-021 C1 scope, replied with stash `03D7E481` / `A0FBAC76` and resolved; round 2 (1 thread, manifest path resolving to the workspace root put the lock leaf outside the workspace) fixed in `f79ccb7` with a regression test; round 3 clean. The P-018 gate returned PASS (3 findings, 0 unresolved) on `f79ccb7` immediately before merge; CI was green.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/224-S-pre-20261029T214830Z.md`; the filename timestamp is nominal, not an observation time; contemporaneous evidence is the pre-close record in `docs/closure/evidence/224-S-217-F-close-evidence.json`): classifier `CASCADE`, qualifying features `[217-F]`. Step 0(d) agreement check: compared informally rather than from `pre_close.*` fields, because the evidence record carries the verdict only at top level (`classifier_verdict: CASCADE`, `selected_close_path: cascade`) with `pre_close.pre_classification.reason_code` `ELIGIBLE_CASCADE_SHIP` and the single feature member `217-F`; the Pre-Mode report records the same verdict `CASCADE` and qualifying features `[217-F]`. Outcome recorded as `agreed` on that comparison; no `pre_close.classifier_verdict` or `qualifying_feature_ids` field exists in the evidence to compare mechanically.
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0; the mutating `--detach` run exited 0 inside the acknowledgement window, postcondition `pass`. `224-S` is archived with `archived_status: shipped`, `217-F` archived `done`, tasks archived `done`. No direct `backlogit shipment ship` call was made by Ship.
- `mode: post` returned `PROCEED` (`.backlogit/reconcile/224-S-post-20261029T220000Z.md`; the filename and report timestamp are nominal, not an observation time, and are later than the closure branch commit time).

## Close path and verification gaps

- **Engine line**: the runner assigns `engine_verdict: VERIFIED` as a literal and the evidence records no contemporaneous probe or pre-invocation re-probe; operator disposition of the cascade engine semantics remains outstanding (stash `D1B35CEC`, existing `7B196DD3`).
- **Postcondition scope**: the postcondition verifies archival transitions, not byte invariance of members (the cascade rewrites each member's `commit` field to the merge SHA). Do not reuse the evidence as proof that no member changed.
- **Linked deliberations**: none exist (no manifest member carries `source_deliberation_id`; the evidence `deliberation_plan` is empty), so no disposition was performed or is claimed.
- **Plan expectation not met**: the plan expects `verify-workspace` `skipped: 0`; the workspace baseline is `skipped=12` (also recorded in the `220-S` closure), so that expectation is not attainable here and is disclosed rather than satisfied.

## Releasability

Status `READY_WITH_CONDITIONS` (workspace profile: releasability not required; `runtime_surfaces.cli: true` applies). The two conditions are satisfied only as disclosures; neither is a verification, and `satisfied: true` must not be read as engine validation or as a fix of the deferred hazards. The change adds Go behavior in `internal/bundle`, `internal/harnessread`, `internal/gates`, `internal/cli`, `internal/ops` and updates agent templates, installed mirrors and the harness manifest.

- Invariants to preserve: the review lock leaf is derived from the canonical manifest identity, never dereferenced and always inside the workspace; the hold scan fails closed on any unreadable queue item or unresolved backlog root and `--force` never overrides `STASH_HOLD_SCAN_UNAVAILABLE`; manifest checksums match installed mirrors (`verify-workspace` exit 0).
- Monitoring plan: CI on `main` (Linux job exercises the flock path); `gsd gate copilot-review` on every subsequent PR. Rollback trigger: a hold-scan false block, a `RECORDING_ACTIVE` false refusal, an exec or containment regression traced to this shipment. Rollback procedure: `git revert -m 1 f753ad750b673f2fd0cd8a17c98387bd0fa51feb` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: until the next Stage harvest. Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/217-f-track-8-followup-hardening` at merged `main` (`f753ad7`) on 2026-10-29 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, blockers 0, strict schema blockers 0, warnings 0, unresolved 0, skipped 12 (baseline) |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, 12 valid records, no blocking records |
| vet | `go vet ./...` | exit 0 |
| test suite | `go test -count=1 ./...` | every package reported `ok` |
| copilot-review gate | `gsd gate copilot-review 52 --repo softwaresalt/GSD --enforcement required` | PASS (exit 0) |
| linux lock path | cross-compiled `internal/ops` test binary run under WSL | PASS (flock path) |

Verdict: `PASS`; no release blocker. Scratch binaries live under the Git-ignored `.proof-scratch/` and are not committed.

## Documentation audit (bounded delta re-audit)

Outcome `AUDIT_FINDINGS_RESOLVED` after a delta re-audit of the closure branch candidate revision `c9bc68cf9e27b06fb5f37fd30e74e189692ffd91`: the independent Evidence Consistency review found three P2 and three P3 items (the unsupported Step 0(d) field claim, an incorrect `captured_at` in the pre report note, a nominal post report timestamp, an incomplete deletion statement, the audit wording itself, and an advisory historical checkpoint path), all fixed in the follow-up commit or accepted as historical (the Stage checkpoint `context.memory_path` still names the pre-compaction path, a resolved historical record). Identifiers (shipment, feature, PR, merge SHA, task commit SHAs, stash IDs), close path and gap disclosures were then cross-checked against each other. Pre-readiness findings F-1 and F-2 from the feature audit (task state and short SHA) were fixed in `180977d`; F-3 (a superseded plan history note) and the other documentation follow-ups are deferred as stash `9C58AB4D`. The offset-bearing log timestamps inside the evidence record's stderr excerpt are captured verbatim by the evidence writer (existing stash `2C56E421`).

## Decisions

- Followed the skill's CASCADE routing under dark-mode destructive-command pre-authorization; the mutating run used `--detach` per the supervision-budget rule (B = 1673 s <= 1800 s default timeout).
- Classified the Copilot round-1 threads out of scope (P-021 C1) and captured them before replying; fixed the round-2 lock-path escape directly because it was a defect in the authorized lock derivation (P-021 C1 same-surface completion).

## Follow-ups

- Stash `03D7E481` (review lock hard-link, Windows delete-pending mapping, case-folded identity), `A0FBAC76` (durable sync of newly created recorder directories), `C084040D` (hold-scan duplicate-id and value-shape fail-open, DAG load error), `AA7B7BB0` (review-op write-surface allow-list), `33C5D598` (recorder rollback and recovery error handling; AMBIGUOUS with `9C62388C`), `9C58AB4D` (docs, CHANGELOG, plan-review skill), `FD7DA424` (structural tests for agent tool grants), `A39F430D` (bounded-read and containment edge cases), `AED6CCCD` (maintainability and test robustness), `543A568A` (P-004 Go RED marker convention; AMBIGUOUS with `4D600C75`). Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-29-224-s-track8-followup-hardening-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-29-224-s-stage-track8-substrate-hardening.md`, `docs/archive/memory/2026-10-29-224-s-ship-closure.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
