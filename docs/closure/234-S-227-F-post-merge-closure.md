---
shipment_id: "234-S"
feature_id: "227-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "274c84ed4b9e97e87f1602f918226a7ff23a2d46"
close_path: "safe_close"
close_evidence: "docs/closure/evidence/234-S-227-F-close-evidence.json"
safe_close_report: ".backlogit/reconcile/234-S-safe-close-20261110T191020Z.md"
step8_transition_status: "RECONCILE_FAIL_NO_SAFE_RECORD_TRANSITION_OPERATOR_DISPOSITIONED"
conditions: []
---

# Post-Merge Closure: 234-S / 227-F

Track B: Workspace-Root `.gsd/` Runtime Installation, Versioned Pre-Built Release ZIPs, Windows Atomic Replacement, and Manifest Provenance (`4E313C26`, `9EC66BB0`, `3F8CD2EF`).

## Summary

- Feature PR #81 merged to `main` as `274c84ed4b9e97e87f1602f918226a7ff23a2d46` (two-parent merge commit verified: `745ad3ca61486b672a6cd618cc35d45223126844` and `4f2db5cd5074602973d5fc88cc236dfd974568cd`); reviewed HEAD and PR HEAD `4f2db5cd5074602973d5fc88cc236dfd974568cd` (`last_code_affecting_head`: `4f2db5cd5074602973d5fc88cc236dfd974568cd`).
- All 7 tasks (`227.001-T`..`227.007-T`) completed and archived (`archived_status: done`). Per-task commits: `f434db6f0f32aa596add14b107d2475077c0b1db` (`227.001-T`), `2a410800d6572030c3efb9c2419383ee353fe94d` (`227.004-T`), `4d7d49f5500412debafd06a512562daf77b3a418` (`227.002-T`), `082cc5a3c81bdb8c0a9976415ca842eb01b7300f` (`227.003-T`), `230fcb9fe8f017439d58915e8afe8c1cde107d7e` (`227.006-T`), `5ebef0a3acd51bb6c80ba5b539a0efd61f47c209` (`227.007-T`), and `1f903b1bebb7c07475608f30beaad1eef8234428` (`227.005-T`). Review-fix commits: `85177c4c8df881ee8652edfa2720ce6fafcdc337`, `c8c43cf598c0f0f90d114a975f004b6fc418bb05`, `73a89981e650ce5a154a9c40f731ae61e13f5f25`, `4f2db5cd5074602973d5fc88cc236dfd974568cd`.
- Hosted Copilot review on PR #81 (34 inline thread findings across 4 rounds, 0 review-body findings) were all fixed and resolved. `gsd gate copilot-review 81 --repo softwaresalt/GSD --enforcement auto` returned `PASS` on `4f2db5cd5074602973d5fc88cc236dfd974568cd` (0 unresolved blocking, 0 advisory, 34 resolved). All CI checks (`ci gate`, `detect code changes`, `markdownlint`, `pipeline-topology (ambient)`, `test`) passed.
- **Reconcile & Safe-Close Evidence (`docs/closure/evidence/234-S-227-F-close-evidence.json`, `.backlogit/reconcile/234-S-pre-20261110T190900Z.md`, `.backlogit/reconcile/234-S-safe-close-20261110T191020Z.md`, `.backlogit/reconcile/234-S-post-20261110T191000Z.md`)**:
  - **Sequencing & Pre-Archive Disclosure**: Task members `227.001-T`..`227.007-T` were archived (`archived_status: done`) via `backlogit archive` at `2026-11-10T19:09:44Z`, two seconds before `gsd shipment cascade-close --classify-only` captured `docs/closure/evidence/234-S-227-F-close-evidence.json` at `2026-11-10T19:09:46.403952Z`. Consequently, `docs/closure/evidence/234-S-227-F-close-evidence.json` (preserved unmodified) and `.backlogit/reconcile/234-S-pre-20261110T190900Z.md` record `227.001-T`..`227.007-T` in `archive` (`status: archived`, `archived_status: done`, `pre-archived`) and `227-F` + `234-S` in `queue` (`status: active`, `qualifying-feature`). Step 0(d) agreement-check outcome: `agreed` (`classifier_verdict: CASCADE`, `engine_verdict: UNVERIFIED` on `backlogit 1.13.0`, `selected_close_path: safe_close`, exit `3`).
  - **Safe-Close Execution & Step 8 Operator-Dispositioned Deviation (`.backlogit/reconcile/234-S-safe-close-20261110T191020Z.md`)**: Under `safe_close`, `227.001-T`..`227.007-T` were classified `pre-archived`, and `227-F` was moved to `done` and archived at `2026-11-10T19:10:05Z` (`archived_status: done`, `matched`). At Step 8, workspace-local `backlogit 1.13.0` refuses `backlogit move 234-S --status shipped` with exit code `9` (`RECONCILE_FAIL_NO_SAFE_RECORD_TRANSITION`, tracked in active stash `8C075348` (historical ref `7F9CB5E9`)). Rather than treating a post-archive edit as a native live-`shipped` verification, `.backlogit/reconcile/234-S-safe-close-20261110T191020Z.md` records `recommendation: CLOSED_WITH_OPERATOR_DISPOSITIONED_STEP8_DEVIATION` under the operator's `Option A` dark-factory directive: `234-S` was archived from `status: active` via `backlogit archive 234-S` (`19:10:15Z`, initially stamping `archived_status: active`) and then updated to `archived_status: shipped` with `commit: 274c84ed4b9e97e87f1602f918226a7ff23a2d46` and `backlogit sync`. Every per-item `verify-after-each` check passed with zero out-of-scope mutations.
  - **Observation-Set Snapshot Disclosure (`65683A87`)**: As tracked in deferred stash `65683A87`, `buildPreClose` (`internal/shipmentclose/workflow.go:160`) populates `pre_close.observation_set` with the 8 manifest members (`227-F`, `227.001-T`..`227.007-T`) at `pre_close` capture time (`227-F` has `0` out-of-manifest descendants); out-of-scope backlog files in `.backlogit/queue/` and `.backlogit/archive/` were verified unchanged via `git status --short -- .backlogit/`.
  - **Linked-Deliberation Disposition & Post-Mode**: Linked-Deliberation Disposition returned `DISPOSITION_COMPLETE` (`linked_deliberation_ids == []`, 0 archivals). `shipment-reconcile` `mode: post` returned `PROCEED` (`.backlogit/reconcile/234-S-post-20261110T191000Z.md`, observed at `2026-11-10T19:10:45Z`); `git status -- ".backlogit/archive/"` confirmed zero deletions.

## Review Metrics (Step 6b Compound Checkpoint)

- **Recurrence rate**: `0.0` (0 recurring classes reaching the 5-signal promotion threshold not already documented in `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md`).
- **First-detected phase**: Hosted Copilot review caught 34 runtime/locking/recovery/containment edge cases across 4 rounds on PR #81 (`85177c4`, `c8c43cf`, `73a8998`, `4f2db5c`).
- **Escaped-to-hosted-review count**: `34` (all resolved on PR #81).
- **Time-to-disposition**: `~40 minutes` (`>= 0`, across 4 bounded rounds during PR #81).
- **Class coverage**: `12` taxonomy classes retrieved (`PATTERN_RETRIEVAL_OK 12 classes`).

## Releasability

Status `READY` (`conditions: []`).

- **Validator evidence (`runtime-verification` Probes 1–4)**:
  1. **Probe 1 (CLI Build & Help)**: `go build -o .\.bin\gsd.exe ./cmd/gsd`, `gsd --help`, `gsd install --help`, `gsd update --help`, `gsd home`: exit `0`.
  2. **Probe 2 (Unit & Live-Subprocess Test Suites)**: `go test -count=1 ./internal/bundle ./internal/version ./internal/deploy ./internal/verifyworkspace`: `ok` (including `TestVersionedBundleResolutionAndCompatibilityPolicy`, `TestRunInstallWorkspaceLocalRuntimeAndGitignore`, `TestRunUpdateImmutableTagAndMandatoryChecksumValidation`, `TestRuntimeActivationLockCommitPointAndCrashRecovery`, `TestRunUpdateLiveRunningExecutableAndContention`, and `TestReleaseWorkflowAndInstallTuneZipProvenanceContract`).
  3. **Probe 3 (Isolated Sandbox `gsd install` -> `gsd update` -> `git check-ignore`)**:
     - Executed `gsd install --workspace <sandbox-ws> --home <rel-1.6.0/gsd-assets-v1.6.0.zip> --register none --json`: exit `0` (`status: "ok"`), provisioned `<sandbox-ws>/.gsd/gsd.exe`, `<sandbox-ws>/.gsd/gsd-assets-v1.6.0.zip` (SHA-256 `9f7d6e9b85b35cb6fb78c8b6ce7ca0470b1fd67f984ef1bc8298e27d62ec8019`), `<sandbox-ws>/.gsd/gsd-assets.zip`, `<sandbox-ws>/.gsd/SHA256SUMS`, `<sandbox-ws>/.gsd/runtime-manifest.json` (`schema_version: "1.0.0"`, `active_version: "1.6.0"`), and `<sandbox-ws>/.gitignore` (`# gsd-runtime-ignore`).
     - Executed `gsd update --workspace <sandbox-ws> --source <rel-1.7.0> --register none --json`: exit `0` (`status: "ok"`, `previous_version: "1.6.0"`, `installed_version: "1.7.0"`), updated `<sandbox-ws>/.gsd/gsd.exe` (SHA-256 `e96fd152158ff814be7a7bc15bd7e34a5315ef8bf95ca1d1d219dc5f826eb4ea`), placed side-by-side `<sandbox-ws>/.gsd/gsd-assets-v1.7.0.zip` (SHA-256 `9f7d6e9b85b35cb6fb78c8b6ce7ca0470b1fd67f984ef1bc8298e27d62ec8019`) alongside retained `gsd-assets-v1.6.0.zip` (`installed_bundles` count `2`), and committed `runtime-manifest.json` (`active_version: "1.7.0"`, `previous_version: "1.6.0"`, `rollback_bundle_path: "gsd-assets-v1.6.0.zip"`).
     - Executed `git -C <sandbox-ws> check-ignore .gsd/gsd.exe .gsd/gsd-assets-v1.6.0.zip .gsd/gsd-assets-v1.7.0.zip .gsd/gsd-assets.zip .gsd/runtime-manifest.json .gsd/SHA256SUMS`: exit `0` (all 6 runtime paths ignored).
  4. **Probe 4 (Workspace & Line-Endings Gates)**: `gsd verify-workspace --workspace . --json` (exit `0`, `0` blockers, `0` changed checksums) and `gsd gate line-endings --json` (exit `0`, `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`).
- **Monitoring & Rollback**:
  - **Runtime Monitoring Checklist**:
    1. `gsd install` workspace-local runtime provisioning: provisions `<workspace>/.gsd/gsd(.exe)`, `gsd-assets-v<ver>.zip`, `gsd-assets.zip`, `SHA256SUMS`, `runtime-manifest.json`, and `# gsd-runtime-ignore` `.gitignore` rules without unpacking `templates/` or `schemas/` into the target workspace.
    2. `gsd update` transactional 5-boundary activation & crash recovery: acquires `.runtime-activate.lock`, resolves `latest` once to an immutable tag `v<ver>`, validates `SHA256SUMS` + executable header + `bundle.ValidateCompleteness` in `<workspace>/.gsd/staging/`, writes `activation-intent.json`, swaps `gsd(.exe)` via `.prev.bak`, commits `runtime-manifest.json`, and recovers interrupted pre-commit/post-commit states deterministically.
    3. `.github/workflows/release.yml`: builds `dist/gsd-assets-v${{ steps.version.outputs.version }}.zip` alongside `dist/gsd-assets.zip` and `dist/SHA256SUMS` under least-privilege permissions.
  - **Rollback Trigger (Failure Criteria)**: Any false failure in `gsd install`, `gsd update`, `gsd home`, or `.github/workflows/release.yml`, or any uncommitted `activation-intent.json` not recovered by `RecoverInterruptedActivation`.
  - **Rollback Procedure (Source Repository vs Installed Workspace Runtime)**:
    1. **Source Repository Rollback** (reverts tracked Go packages, templates, and `.github/workflows/release.yml` in the GSD repo): run `git revert -m 1 274c84ed4b9e97e87f1602f918226a7ff23a2d46` and rebuild `go build -o .\.bin\gsd.exe ./cmd/gsd`.
    2. **Installed Workspace Runtime Rollback & Recovery** (restores gitignored `<workspace>/.gsd/gsd(.exe)`, `gsd-assets-v*.zip`, `SHA256SUMS`, `runtime-manifest.json`, and `activation-intent.json` in an affected target workspace):
       - **Via `gsd update --force` (preferred when `gsd` can execute)**: run `gsd update --workspace <ws> --source <known-good-v<prev>-release-dir> --version <prev> --force --register <target>`. This acquires `.runtime-activate.lock`, runs `RecoverInterruptedActivation` to roll back/forward any uncommitted `activation-intent.json`, and activates the `<prev>` executable + `gsd-assets-v<prev>.zip` + `<ws>/.gsd/SHA256SUMS` + `<ws>/.gsd/runtime-manifest.json`.
       - **Manual filesystem recovery (if `<ws>/.gsd/gsd(.exe)` itself cannot start)**:
         1. Stop any active `gsd` processes in `<ws>`.
         2. Inspect `<ws>/.gsd/activation-intent.json` **before** deleting it:
            - If `prior_bundle_backup_path` (e.g. `<target_bundle_path>.prev.bak` from an interrupted same-version reinstall or downgrade over a retained archive) is present on disk, rename `<ws>/.gsd/<prior_bundle_backup_path>` back over `<ws>/.gsd/<intent.target_bundle_path>`; otherwise, if `created_target_bundle` is `true`, remove the uncommitted `<ws>/.gsd/<intent.target_bundle_path>`.
            - Restore `<ws>/.gsd/gsd(.exe)` by renaming `<ws>/.gsd/<prev_exe_backup_path>` (e.g. `gsd(.exe).prev.bak` or `gsd(.exe).v<prev>.*.bak`) over `<ws>/.gsd/gsd(.exe)`, or copy a known-good `<prev>` binary into `<ws>/.gsd/gsd(.exe)`.
            - Restore `<ws>/.gsd/runtime-manifest.json` from `intent.prior_manifest` (or set `active_version: "<prev>"`, `release_tag: "v<prev>"`, `bundle_path: "gsd-assets-v<prev>.zip"`, and the verified 64-hex `executable_sha256` and `bundle_sha256` of the restored `<prev>` binary and bundle).
         3. Copy the restored `<ws>/.gsd/gsd-assets-v<prev>.zip` over `<ws>/.gsd/gsd-assets.zip`, and rewrite `<ws>/.gsd/SHA256SUMS` with the SHA-256 digests of the restored `<prev>` executable (`gsd-<os>-<arch>(.exe)` and `gsd(.exe)`) and bundle (`gsd-assets-v<prev>.zip` and `gsd-assets.zip`) so offline `--source` validation matches `runtime-manifest.json`.
         4. Remove `<ws>/.gsd/activation-intent.json` and `<ws>/.gsd/staging/`, then verify `<ws>/.gsd/gsd(.exe) version` and `<ws>/.gsd/gsd(.exe) home` exit `0` and resolve the restored `<prev>` runtime before resuming work.
       - **Session restart**: restart any long-lived `gsd mcp` stdio client sessions so in-memory processes reload the restored on-disk binary.
  - **Owner**: Ship/operator.
  - **Validation Window**: Next Stage/Ship cycle on `main`.

## Documentation audit

Audit outcome: `AUDIT_FINDINGS_RESOLVED` (per `.github/instructions/shipment-documentation-audit.instructions.md`). Delta re-audit of closure artifacts (`docs/closure/234-S-227-F-post-merge-closure.md`, `docs/closure/evidence/234-S-227-F-close-evidence.json`, `.backlogit/reconcile/234-S-pre-20261110T190900Z.md`, `.backlogit/reconcile/234-S-safe-close-20261110T191020Z.md`, `.backlogit/reconcile/234-S-post-20261110T191000Z.md`, and compacted memory): all commit SHAs, PR numbers, task/shipment IDs, timestamps, and counts agree; no self-referential commit SHA or volatile file count is cited.

## Source artifact cleanup

| Source artifact | Outcome |
| --- | --- |
| `4E313C26`, `9EC66BB0`, `3F8CD2EF` | Already archived by Stage harvest (`.backlogit/archive/stash.jsonl`); skipped |
| `custom_fields.source_deliberation_id` / `linked_deliberation_disposition` | None set (`linked_deliberation_ids == []`); `DISPOSITION_COMPLETE` (0 archivals) |

Report: `[SHIP] Source artifacts archived: 0 stash (3 already archived at harvest), 0 deliberations`.

## Follow-ups

- Stash `65683A87` (`internal/shipmentclose/workflow.go:160` `buildPreClose` separation of manifest snapshots from protected out-of-closure-scope artifact snapshots in `pre_close.observation_set`).
- Stash `8C075348` (`internal/gates/engine_registry.go` `1.13` minor-line verification in `VerifiedCascadeEngineMinorLines` and non-cascading `move <shipment_id> --status shipped` support for `safe_close` Step 8; historical ref `7F9CB5E9`).

## Compaction (P-020)

`compact-context` `target: all` consolidated the Ship session memory for `234-S` / `227-F`:

| Output | Path |
| --- | --- |
| Compacted memory (new) | `docs/memory/compacted/2026-11-10-234-s-track-b-workspace-runtime-compacted.md` |
| Originals archived | `docs/archive/memory/2026-11-10-234-s-ship-closure.md` |

Report: 1 memory file archived, 0 plans consolidated, 0 closure records compacted, 0 active checkpoints remaining. `compaction_status: done`.
