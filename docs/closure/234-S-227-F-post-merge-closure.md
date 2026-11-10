---
shipment_id: "234-S"
feature_id: "227-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "274c84ed4b9e97e87f1602f918226a7ff23a2d46"
close_path: "safe_close"
close_evidence: "docs/closure/evidence/234-S-227-F-close-evidence.json"
conditions: []
---

# Post-Merge Closure: 234-S / 227-F

Track B: Workspace-Root `.gsd/` Runtime Installation, Versioned Pre-Built Release ZIPs, Windows Atomic Replacement, and Manifest Provenance (`4E313C26`, `9EC66BB0`, `3F8CD2EF`).

## Summary

- Feature PR #81 merged to `main` as `274c84ed4b9e97e87f1602f918226a7ff23a2d46` (two-parent merge commit verified: `745ad3ca61486b672a6cd618cc35d45223126844` and `4f2db5cd5074602973d5fc88cc236dfd974568cd`); reviewed HEAD and PR HEAD `4f2db5cd5074602973d5fc88cc236dfd974568cd` (`last_code_affecting_head`: `4f2db5cd5074602973d5fc88cc236dfd974568cd`).
- All 7 tasks (`227.001-T`..`227.007-T`) completed and archived (`archived_status: done`). Per-task commits: `f434db6f0f32aa596add14b107d2475077c0b1db` (`227.001-T`), `2a410800d6572030c3efb9c2419383ee353fe94d` (`227.004-T`), `4d7d49f5500412debafd06a512562daf77b3a418` (`227.002-T`), `082cc5a3c81bdb8c0a9976415ca842eb01b7300f` (`227.003-T`), `230fcb9fe8f017439d58915e8afe8c1cde107d7e` (`227.006-T`), `5ebef0a3acd51bb6c80ba5b539a0efd61f47c209` (`227.007-T`), and `1f903b1bebb7c07475608f30beaad1eef8234428` (`227.005-T`). Review-fix commits: `85177c4c8df881ee8652edfa2720ce6fafcdc337`, `c8c43cf598c0f0f90d114a975f004b6fc418bb05`, `73a89981e650ce5a154a9c40f731ae61e13f5f25`, `4f2db5cd5074602973d5fc88cc236dfd974568cd`.
- Hosted Copilot review on PR #81 (34 inline thread findings across 4 rounds, 0 review-body findings) were all fixed and resolved. `gsd gate copilot-review 81 --repo softwaresalt/GSD --enforcement auto` returned `PASS` on `4f2db5cd5074602973d5fc88cc236dfd974568cd` (0 unresolved blocking, 0 advisory, 34 resolved). All CI checks (`ci gate`, `detect code changes`, `markdownlint`, `pipeline-topology (ambient)`, `test`) passed.
- `shipment-reconcile` `mode: pre` returned `PROCEED` (`.backlogit/reconcile/234-S-pre-20261110T190900Z.md`). Step 0(d) agreement-check outcome: `agreed`. `gsd shipment cascade-close --classify-only` recorded `docs/closure/evidence/234-S-227-F-close-evidence.json` (`classifier_verdict: CASCADE`, `engine_verdict: UNVERIFIED` on workspace-local `backlogit 1.13.0`, `selected_close_path: safe_close`, exit 3). Under `safe_close`, `227-F` and `227.001-T`..`227.007-T` were archived (`archived_status: done`) and `234-S` was archived (`archived_status: shipped`).
- **Evidence Disclosure (`docs/closure/evidence/234-S-227-F-close-evidence.json`)**: As noted in `233-S` (deferred stash `65683A87`), `buildPreClose` (`internal/shipmentclose/workflow.go:160`) populates `pre_close.observation_set` with the 8 manifest members (`227-F`, `227.001-T`..`227.007-T`) at pre-close observation time (`227-F` has `0` out-of-manifest descendants). Those pre-close hashes are preserved unmodified as the historical pre-close snapshot; out-of-scope backlog files in `.backlogit/queue/` and `.backlogit/archive/` were verified unchanged via `git status --short -- .backlogit/`.
- Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` (disposition set empty, 0 archivals). `shipment-reconcile` `mode: post` returned `PROCEED` (`.backlogit/reconcile/234-S-post-20261110T191000Z.md`, observed at `2026-11-10T19:10:45Z`); `git status -- ".backlogit/archive/"` confirmed zero deletions.

## Review Metrics (Step 6b Compound Checkpoint)

- **Recurrence rate**: `0.0` (0 recurring classes reaching the 5-signal promotion threshold not already documented in `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md`).
- **First-detected phase**: Hosted Copilot review caught 34 runtime/locking/recovery/containment edge cases across 4 rounds (OS-level activation lock vs file PID race, `last_op_id` same-version reinstall journal verification, `filepath.Rel` backup/staging containment, `ValidateDirectArchiveForVersion` alias SHA verification, and `version.HomeE()` source-checkout vs runtime error propagation).
- **Escaped-to-hosted-review count**: `34` (all resolved across `85177c4`, `c8c43cf`, `73a8998`, `4f2db5c`).
- **Time-to-disposition**: `~40 minutes` (`>= 0`, across 4 bounded rounds during PR #81).
- **Class coverage**: `12` taxonomy classes retrieved (`PATTERN_RETRIEVAL_OK 12 classes`).

## Releasability

Status `READY` (`conditions: []`).

- **Validator evidence (`runtime-verification`)**:
  - `gsd --help` / `gsd install --help` / `gsd update --help` / `gsd home`: exit `0`
  - `gsd gate line-endings --json`: exit `0` (`crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`)
  - `gsd verify-workspace --workspace . --json`: exit `0` (`0` blockers, `0` changed checksums)
  - `go build ./...` & `go test -count=1 ./internal/bundle ./internal/version ./internal/deploy ./internal/verifyworkspace`: `ok`
- **Monitoring & Rollback**:
  - **Runtime Monitoring Checklist**:
    1. `gsd install` workspace-local runtime provisioning: provisions `<workspace>/.gsd/gsd(.exe)`, `gsd-assets-v<ver>.zip`, `gsd-assets.zip`, `SHA256SUMS`, `runtime-manifest.json`, and `# gsd-runtime-ignore` `.gitignore` rules without unpacking `templates/` or `schemas/` into the target workspace.
    2. `gsd update` transactional 5-boundary activation & crash recovery: acquires `.runtime-activate.lock`, resolves `latest` once to an immutable tag `v<ver>`, validates `SHA256SUMS` + executable header + `bundle.ValidateCompleteness` in `<workspace>/.gsd/staging/`, writes `activation-intent.json`, swaps `gsd(.exe)` via `.prev.bak`, commits `runtime-manifest.json`, and recovers interrupted pre-commit/post-commit states deterministically.
    3. `.github/workflows/release.yml`: builds `dist/gsd-assets-v${{ steps.version.outputs.version }}.zip` alongside `dist/gsd-assets.zip` and `dist/SHA256SUMS` under least-privilege permissions.
  - **Rollback Trigger (Failure Criteria)**: Any false failure in `gsd install`, `gsd update`, `gsd home`, or `.github/workflows/release.yml`, or any uncommitted `activation-intent.json` not recovered by `RecoverInterruptedActivation`.
  - **Rollback Procedure**: `git revert -m 1 274c84ed4b9e97e87f1602f918226a7ff23a2d46`.
  - **Owner**: Ship/operator.
  - **Validation Window**: Next Stage/Ship cycle on `main`.

## Documentation audit

Audit outcome: `AUDIT_CLEAN` (per `.github/instructions/shipment-documentation-audit.instructions.md`). Delta re-audit of closure artifacts (`docs/closure/234-S-227-F-post-merge-closure.md`, `docs/closure/evidence/234-S-227-F-close-evidence.json`, `.backlogit/reconcile/234-S-pre-20261110T190900Z.md`, `.backlogit/reconcile/234-S-post-20261110T191000Z.md`, and compacted memory): all commit SHAs, PR numbers, task/shipment IDs, timestamps, and counts agree; no self-referential commit SHA or volatile file count is cited.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `4E313C26`, `9EC66BB0`, `3F8CD2EF` | Already archived by Stage harvest (`.backlogit/archive/stash.jsonl`); skipped |
| `custom_fields.source_deliberation_id` / `linked_deliberation_disposition` | None set (`linked_deliberation_ids == []`); `DISPOSITION_COMPLETE` (0 archivals) |

Report: `[SHIP] Source artifacts archived: 0 stash (3 already archived at harvest), 0 deliberations`.

## Follow-ups

- Stash `65683A87` (`internal/shipmentclose/workflow.go:160` `buildPreClose` separation of manifest snapshots from protected out-of-closure-scope artifact snapshots in `pre_close.observation_set`).

## Compaction (P-020)

`compact-context` `target: all` consolidated the Ship session memory for `234-S` / `227-F`:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-11-10-234-s-track-b-workspace-runtime-compacted.md` |
| Originals archived | `docs/archive/memory/2026-11-10-234-s-ship-closure.md` |

Report: 1 memory file archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints remaining. `compaction_status: done`.
