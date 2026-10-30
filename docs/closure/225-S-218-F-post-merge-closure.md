---
shipment_id: "225-S"
feature_id: "218-F"
closure_status: "READY_WITH_CONDITIONS"
compaction_status: "done"
merge_commit_sha: "142869559213f22389fa0dbee5b73388b0220064"
close_path: "cascade"
close_evidence: "docs/closure/evidence/225-S-218-F-close-evidence.json"
conditions:
  - condition: "Disclosure of the engine-verification evidence gap: the cascade-close runner gated the mutating run on engine_verdict VERIFIED (it invokes no cascade otherwise), but the evidence record stores that verdict as a literal and does NOT record the probe_surface, version and commit the P-015 engine-semantics precondition says the skill records; the installed backlogit 1.12.0 is a P-015 listed verified line (1.11, 1.12). A post-hoc probe at closure time on the CLI surface (not contemporaneous with the cascade) observed backlogit 1.12.0, commit 718e710, a released build that is up to date. This condition is satisfied only as disclosure plus that post-hoc observation and the Stage capture that consumed the earlier engine-verification stash entries (D1B35CEC from the 185-S closure and 7B196DD3 from the 220-S closure, both archived by Stage into 219-F / shipment 226-S); a contemporaneous pre-invocation probe record does NOT exist, engine validation is NOT claimed, and operator disposition remains an open follow-up under 226-S."
    satisfied: true
    evidence: "docs/closure/225-S-218-F-post-merge-closure.md#close-path-and-verification-gaps"
  - condition: "Named blocker routed to Stage (Stage-Handback Rule): the 218.006-T P-002/P-004 clarification (a code-route harness-surface:none task receives harness-ready from harness-architect) contradicts the Ship agent text (a non-docs harness-surface:none task skips T2/T3 and carries no route label). Captured as stash 50BB65EE; this shipment neither resolves nor claims to resolve the contradiction, and no machine-readable gate field reads the affected text. Satisfied only as disclosure plus capture."
    satisfied: true
    evidence: "docs/closure/225-S-218-F-post-merge-closure.md#follow-ups"
---

# Post-Merge Closure: 225-S / 218-F

Track 8 post-224-S hardening: review-recorder lock, durability and write-surface allow-list; hold-scan and DAG-readiness fail-closed semantics; bounded-read, containment, bundle and exec edge cases; and tool-grant and policy alignment.

## Summary

- Feature PR #55 merged to `main` as `142869559213f22389fa0dbee5b73388b0220064` (merge commit, two parents `731bbfa3d7f4f4764d307baf459042fb32afce46` and `912943b7dad8854fa2ba3eb85a8682d65ec0abb2`); reviewed HEAD `912943b7dad8854fa2ba3eb85a8682d65ec0abb2`, last code-affecting HEAD `912943b7dad8854fa2ba3eb85a8682d65ec0abb2`.
- Tasks `218.001-T`..`218.006-T` completed and archived. Per-task commits: `c74bd12` (review lock leaf: hard-link refusal, Windows `ERROR_ACCESS_DENIED` contention retry mapped to `RECORDING_ACTIVE`, case-folded lock basename, alias-aware pending-intent matching, `stampLockOwner`), `b4ac659` (config-derived recorder allow-list, `mkdirAllDurable`, rollback and recovery hardening), `14c082f` (duplicate queue ids, structured and scalar hold markers, malformed `labels` and `custom_fields`, DAG load error), `9ec0cd4` (bounded-read saturation, `untrustedSuffix`, consumer error aggregation, `BuildZip`, exec classification), `835f23d` (structural tool-grant tests), `727121a` (P-002/P-004 clarifications, policy 1.42.0, plan-review `RECORDING_ACTIVE`, manifest checksums).
- Local review: Correctness, Security and Evidence Consistency personas plus a post-fix delta check; 0 P0 and one P1 pair fixed in `c81f6a3` (a symlinked review-intent marker made recovery unlink the symlink target; also the `mkdirAllDurable` parent re-sync gap and `BuildZip` ancestor refusal), the `BuildZip` junction-leaf gap fixed in `2f30e78`; the Evidence Consistency P1-rated Ship-text contradiction was out of the 218.006-T file budget and captured as stash `50BB65EE` (see Follow-ups). Copilot review on PR #55 ran two rounds: round 1 (2 threads, exact tool-name match in the Stage grant test and Go stub panics aborting the test binary) fixed in `0832495`; round 2 (1 thread, ERROR-only roster evaluation in the harness-architect skill) fixed in `912943b`; all threads replied and resolved. The P-018 gate returned PASS (3 findings, 0 unresolved) on `912943b` immediately before merge; CI was green.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/225-S-pre-20261030T053729Z.md`; the filename timestamp is nominal, not an observation time; contemporaneous evidence is the pre-close record in `docs/closure/evidence/225-S-218-F-close-evidence.json`): classifier `CASCADE`, qualifying features `[218-F]`. Step 0(d) agreement check: `agreed` (the evidence record's top-level `classifier_verdict: CASCADE` and `selected_close_path: cascade`, with the sole feature member `218-F`, match the Pre-Mode report; the evidence has no explicit qualifying-feature-id field, so the feature was read from its member list).
- Close path `cascade`: `gsd shipment cascade-close --classify-only` exited 0; the mutating `--detach` run exited 0, postcondition `pass`. `225-S` is archived with `archived_status: shipped`, `218-F` archived `done`, tasks archived `done`. No direct `backlogit shipment ship` call was made by Ship.
- Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` with an empty set (no manifest member carries a `source_deliberation_id`; the governing deliberation is referenced only as a `docs/decisions/` file). `mode: post` returned `PROCEED` (`.backlogit/reconcile/225-S-post-20261030T053938Z.md`; the filename timestamp is nominal, not an observation time).

## Close path and verification gaps

- **Engine line**: the runner gated the mutating run on `engine_verdict: VERIFIED` but the evidence stores it as a literal and records no `probe_surface`, `version` or `commit` for the contemporaneous probe. Installed backlogit 1.12.0 is a P-015 listed verified engine-semantics line (`1.11`, `1.12`), so no unverified-line advisory applies. A post-hoc probe at closure time on the CLI surface observed backlogit `1.12.0`, commit `718e710`, build date `2026-10-27T23:02:53Z`, released and up to date; it is not contemporaneous with the cascade and does not substitute for the missing pre-invocation record. Operator disposition of the cascade engine semantics remains outstanding under shipment `226-S` / feature `219-F`, which consumed the earlier stash captures `D1B35CEC` (185-S closure) and `7B196DD3` (220-S closure; both archived by Stage).
- **Postcondition scope**: the postcondition verifies archival transitions, not byte invariance of members (the cascade rewrites each member's `commit` field to the merge SHA). Do not reuse the evidence as proof that no member changed.
- **Linked deliberations**: none exist, so no archival was performed or is claimed.
- **Classifier implementation**: there is no installed in-process classifier for this workspace, so the Pre-Mode classification was a manual structural classification and was cross-checked against the evidence record's `pre_classification` (agreed).
- **Plan expectation**: `verify-workspace` baseline is `skipped` = 12 entries (recorded in earlier closures); the result at merged `main` is 0 blockers, 0 strict schema blockers, 0 warnings, 0 unresolved.

## Releasability

Status `READY_WITH_CONDITIONS` (workspace profile: releasability not required; `runtime_surfaces.cli: true` applies). The two conditions are satisfied only as disclosures; neither is a verification, and `satisfied: true` must not be read as engine validation or as resolution of the policy-wording contradiction. The change adds Go behavior in `internal/ops`, `internal/gates`, `internal/cli`, `internal/harnessread` and `internal/bundle`, plus policy, skill, template and mirror text and the harness manifest.

- Invariants to preserve: the review lock leaf is never resolved or followed, stays inside the workspace, and a hard-linked, symlinked or irregular leaf is refused with `PATH_REJECTED`; the review intent marker path is derived from the resolved parent plus basename and a symlinked or non-regular marker is refused (hard-linked markers are NOT rejected, and the marker is read separately after the `Lstat` check, a race deferred as stash `8A8409A3`); recorder plan, manifest and artifact paths stay inside config-derived docs roots with no dot-prefixed component; the hold scan fails closed on duplicate ids and malformed hold shapes; `BuildZip` refuses symlinked, junction and irregular bundled roots and their ancestors; manifest checksums match installed mirrors (`verify-workspace` exit 0).
- Monitoring plan: CI on `main` (Linux job exercises the flock and hard-link paths); `gsd gate copilot-review` on every subsequent PR. Rollback trigger: a `RECORDING_ACTIVE` false refusal on Windows, a hold-scan false block, a recorder false `PATH_REJECTED` on a legitimate docs layout, or a `BuildZip` false refusal on a legitimate checkout. Rollback procedure: `git revert -m 1 142869559213f22389fa0dbee5b73388b0220064` (whole shipment) or `git revert <unit commit>` per unit.
- Validation window: until the next Stage harvest. Owner: Ship/operator.

### Validator evidence (runtime-verification)

Surface adapter `command`, run on `post-merge/218-f-track8-post224s-hardening` at merged `main` (`1428695`) on 2026-10-30 (UTC), Windows.

| Probe | Command | Result |
| --- | --- | --- |
| `cli-help` (required) | `gsd --help` after `go build ./cmd/gsd` | exit 0 |
| workspace verify | `gsd verify-workspace --workspace . --json` | exit 0, blockers 0, strict schema blockers 0, warnings 0, unresolved 0, skipped 12 (baseline) |
| checkpoint scan | `gsd checkpoint scan --json` | exit 0, 17 valid records, no blocking records (run before this session's closure checkpoint `checkpoint-20261030-054449.json` was created and resolved) |
| vet | `go vet ./...` | exit 0 |
| test suite | `go test -count=1 ./...` | every package reported `ok` |
| copilot-review gate | `gsd gate copilot-review 55 --repo softwaresalt/GSD --enforcement auto` | PASS (exit 0) |
| linux lock path | cross-compiled `internal/ops` test binary run under WSL | PASS (flock, hard-link and case-sensitive paths) |

Verdict: `PASS`; no release blocker. Scratch binaries live under the Git-ignored `.proof-scratch/` and are not committed.

## Documentation audit

Feature audit outcome `AUDIT_FINDINGS_RESOLVED` (Evidence Consistency Reviewer at `727121a`; manifest checksums recomputed as SHA-256 of LF-normalized blobs with 0 mismatches across 100 artifacts, template and mirror parity verified after variable substitution). In-scope findings fixed (manifest provenance notes in `c81f6a3`; wording in `0832495` and `912943b`); the P1-rated Ship-text/policy contradiction and the P3 wording and date notes are deferred as stash `50BB65EE` and `2B1DF5D6`.

Closure delta re-audit outcome `AUDIT_FINDINGS_RESOLVED`, run against the uncommitted closure working tree on top of observed revision `142869559213f22389fa0dbee5b73388b0220064` (two P1, two P2, three P3 findings): the P-015 engine-line claim (1.12 is a listed verified line) and the provenance of the engine-verification stash entries (`D1B35CEC`, `7B196DD3`, archived into `219-F` / `226-S`) were corrected here, in the compacted memory and in the archived Ship memory; the manual-classification wording and the reconcile reports' `timestamp_note` were aligned with the `224-S` reports; the checkpoint-scan timing is stated; the compacted memory names plan revision 2 as the Stage-time-to-ship value. The checkpoint `checkpoint-20261030-014104.json` still names the pre-compaction Stage memory path in `context.memory_path`; it is a resolved historical record and is accepted as a dangling historical reference.

## Decisions

- Followed the skill's CASCADE routing under dark-mode destructive-command pre-authorization; the mutating run used `--detach`.
- Fixed the intent-marker symlink P1 and the bundle ancestor and junction findings directly as same-contract-surface completions (P-021 C1), and captured everything else (read-source allow-list, Ship-text contradiction, P2/P3 groups) before disposition.
- Did not edit stash entries or capture notes after the single write; late identifiers belong to Stage's C6 intake.

## Follow-ups

- Stash `C1177E75` (`artifact_body_file` read-source allow-list), `50BB65EE` (named blocker routed to Stage: P-002/P-004 `harness-surface:none` route-label wording versus Ship agent T1-T3 text), `2B1DF5D6` (P2/P3 follow-up group and pre-existing items), `8A8409A3` (delta-review P3s on marker TOCTOU, `mkdirAllDurable` removal race and the `ErrAtomicWriteParentSync` sentinel). Owner: Stage.

## Compaction (P-020)

`compact-context` `target: all` ran non-destructively on the just-closed release unit:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-10-30-225-s-track8-post224s-hardening-compacted.md` |
| Originals archived, not deleted | `docs/archive/memory/2026-10-30-stage-225-s-track8-post224s-hardening.md`, `docs/archive/memory/2026-10-30-225-s-ship-closure.md` |

Report: 2 memory files archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints affected. `compaction_status: done`.
