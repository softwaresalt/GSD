---
title: "Option 2 Implementation Plan: Workflow Efficiency Wave 3A (EF9402A4 R11/R12/R14/R15) and Lock & Containment Closure (F6580E6A, 716A4D73, 3097EAF1, B48A155F)"
description: "Implementation plan for Feature 237-F / Shipment 244-S harvesting Option 2: dead-PID stale-lock recovery and release token verification (F6580E6A), shipmentclose evidence-read containment and pair-ID match hardening (716A4D73), bundle and docsonlycheck symlink/reparse leaf checks (3097EAF1), PAR-01 in-workspace template marker gating and VerifyWorkspaceMap bundle error surfacing (B48A155F), and EF9402A4 Wave 3A (R11/R15 unmanaged archive/checkpoint exclusions, R12 Phase 2 cross-shell PowerShell+Go producer parity and shipmentclose JSON write normalization, and R14 automatic line-ending preflight wiring in RunAllGates and gsd gate check / line-endings --base) into 11 width-isolated tasks (<=3 files per task, zero inter-task file overlap, size: S)."
doc_type: guide
source: docs/plans/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-plan.md
date: "2026-11-16"
plan_id: "option2-workflow-efficiency-wave3a-and-lock-containment"
artifact_version: 2
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "237-F"
shipment_id: "244-S"
stash_entries:
  - "EF9402A4"
  - "F6580E6A"
  - "716A4D73"
  - "3097EAF1"
  - "B48A155F"
compound_refs:
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/2026-10-16-cascade-close-killed-mid-run-leaves-invoking-record-and-stale-lock.md"
  - "docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from Option 2 stash entries and deliberation docs/decisions/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-deliberation.md"
  - "review attempt 1: FAIL (plan revision 1) -> docs/reviews/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-plan-review.md"
  - "revised to revision 2 addressing multi-persona + rubber-duck findings: (1) enforced os.OpenRoot(filepath.Dir(cleanLockPath)) + openContainedLeafReadOnly + InspectRegularSingleLinkFile + os.SameFile + exclusive O_CREATE|O_EXCL .recover guard (never unlinking an existing .recover guard) + atomic rename of stale lock to .stale.<pid>.<token> before removal + defer cleanup of recoverPath + host metadata stamping and cross-host refusal + non-nil error propagation and retry fs.ErrExist -> ErrRecordingActive mapping in U1 and U2; (2) defined MaxEvidenceJSONBytes = 4<<20 (4 MiB) and non-blocking os.OpenRoot / InspectRegularSingleLinkFile single-handle readVerifiedEvidenceRecord in U3 so a swapped FIFO cannot block and supersedePostClose uses the verified handle's raw bytes, RecoverCascadeClose verifies shipment_id/feature_id before cleanupOrphanedRecoveryLock while preserving EvidencePath: nil when !exists, and inspectLockedPairRecoveryAvailable verifies pair IDs; (3) added rejectSymlinkOrNonRegularZipCandidate in ResolveArchiveForVersion (bundle.go:410-476) and ListVersionedArchivesInDir (bundle.go:232-265, checking its error at bundle.go:454) and handle-bound zip.NewReader(f, fdInfo.Size()) in openZipBundle in U4 so bundle.Open(dirWithSymlinkedGsdAssetsZip) and TOCTOU zip swaps fail closed; (4) referenced ReportHasFailures(report) (internal/verifyworkspace/verify.go:1969) in U7; (5) serialized U8 after U1 (depends on 237.001-T), checked multi-segment archive/checkpoint exclusions before filepath.IsAbs(relPath) in isUnmanagedSlashPath, streamed input bytes over stdin ([Console]::OpenStandardInput()) with paths in GSD_MANAGED_WRITE_* via cmd.Env (supporting >32 KiB payloads without Windows env-var size limits), and used Move-Item -LiteralPath $tmpPath -Destination $dstPath -Force after ReparsePoint/Directory attribute checks in PowerShellWriteManagedTextScript in U8; (6) exported DiscoverChangedFilesSinceBase(workspace, baseRef) using NUL-delimited git -c core.quotepath=false diff --name-only -z <baseRef> -- and failing closed on invalid/escaping paths in gsd gate line-endings --base <ref> and used reflect.ValueOf(...).Pointer() in RunAllGates in U10; and (7) documented pre-harvest (341/187) and post-harvest (337/191) stash counts, authoritative 40-char vs pre-merge 38-char last_code_affecting_head notation, and P-021 C6 Requires deliberation: true on 0A2BA2DE, 6E3E768E, and 50F5C620"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-plan-review.md"
review_manifest: docs/reviews/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-plan-review.md
---

# Implementation Plan: Workflow Efficiency Wave 3A (`EF9402A4` `R11`/`R12`/`R14`/`R15`) and Lock & Containment Closure (`237-F` / `244-S`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `237-F` (Shipment `244-S`, wired with a `blocks` dependency on `243-S`), delivering Option 2 deliberated in `docs/decisions/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-deliberation.md`. Across `.backlogit/stash.jsonl` and `.backlogit/archive/stash.jsonl` (`341` active + `187` archived = `528` total records pre-harvest; `337` active + `191` archived = `528` total records post-harvest), the **4 consumed & archived stash entries** in `244-S` are `F6580E6A`, `716A4D73`, `3097EAF1`, and `B48A155F`, while `EF9402A4` (retaining `R1`–`R10`, `R17`–`R19`, and remaining Python/Node.js adapter rollout after Wave 3A) and the 3 reconciled `243-S` follow-up entries (`0A2BA2DE`, `6E3E768E`, `50F5C620`, reconciled with PR #104 merge commit `05134134fc3fc69980a93feab471e189529f2da9`, authoritative 40-char `last_code_affecting_head` `86325983b33cc7f7d7f788da32a14bb67098c928` [pre-merge 38-char typo `86325983b33cc7f7f788da32a14bb67098c928`], and `Requires deliberation: true (P-021 C6)`) remain **ACTIVE** in `.backlogit/stash.jsonl`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-LOCK-OPS` | `F6580E6A` (`D1`) | Harden Windows `IsProcessAlive` (`internal/ops/reviewlock_windows.go:410–423`) to treat `OpenProcess` `ERROR_ACCESS_DENIED` and `GetExitCodeProcess` failures as alive/unknown (`return true`); add race-free dead-PID (`!isProcessAliveFunc(meta.PID)`) stale-lock recovery (requiring `metadata.OwnerDigest != "" && metadata.PID > 0 && !isProcessAliveFunc(metadata.PID)` and same-host `meta.Host` match, serialized via kernel-held `acquireOSLockFile(recoverPath)` + `os.OpenRoot(filepath.Dir(cleanLockPath))` + `openContainedLeafReadOnly` + `InspectRegularSingleLinkFile` + `os.SameFile` on `lockLeaf` with explicit handle close before atomic tombstone rename + removal and `defer releaseRecover()`) to `acquireSharedFileLock` (`internal/ops/caswrite.go:139`, propagating non-nil errors and mapping retry `fs.ErrExist` to `ErrRecordingActive`); and harden `sharedFileLock.checkOwnership` / `release` (`internal/ops/caswrite.go:183–211`) with `InspectRegularSingleLinkFile` and constant-time `owner_digest` token verification before `os.Remove`. | `U1` (`237.001-T`) |
| `R-LOCK-CKPT` | `F6580E6A` (`D1`) | Add race-free dead-PID (`ops.TryRecoverStaleSharedFileLock` / `ops.IsProcessAlive`) stale-lock recovery on `.gsd/runtime/checkpoint-finalize.lock` in `acquireFinalizeLock` (`internal/checkpoint/finalize.go:529`, stamping `"host"`, propagating non-nil errors, and mapping retry `fs.ErrExist` to `ops.ErrRecordingActive`) and enforce `hmac.Equal` `owner_digest == l.token` + `ops.InspectRegularSingleLinkFile` + `os.SameFile` verification before `os.Remove(l.path)` in `finalizeLockHandle.release()` (`internal/checkpoint/finalize.go:562`). | `U2` (`237.002-T`) |
| `R-EVIDENCE-CLOSE` | `716A4D73` (`D2`) | Route `evPath` reads in `RunClassifyOnly` (`internal/shipmentclose/workflow.go:406`), `RunCascadeClose` (`internal/shipmentclose/workflow.go:733`), `inspectLockedPairRecoveryAvailable` (`workflow.go:608`), `PollCascadeClose`, and `RecoverCascadeClose` (`internal/shipmentclose/workflow.go:1515`) through single-handle `readVerifiedEvidenceRecord` / `loadEvidenceRecordMap` / `ReadAndVerifyPairEvidenceRecord` (enforcing `os.OpenRoot`, non-blocking `O_NONBLOCK` leaf open on Unix, `ops.InspectRegularSingleLinkFile`, `os.Lstat`, `backlogroot.IsSymlinkOrReparsePoint`, `os.SameFile`, and shared `MaxEvidenceJSONBytes = 4<<20` bounds checked before close invocation and in `WriteEvidenceRecord`) and verify `rec["shipment_id"] == shipmentID` and (when `featureID != ""`) `rec["feature_id"] == featureID` before `supersedePostClose` or `cleanupOrphanedRecoveryLock`, preserving recovery/locked state when an existing `evPath` is oversized. | `U3` (`237.003-T`), `U9` (`237.009-T`) |
| `R-LEAF-BUNDLE` | `3097EAF1` (`D3`) | Enforce `os.Lstat` and `backlogroot.IsSymlinkOrReparsePoint` leaf checks in `IsZipPath` (`internal/bundle/bundle.go:579`), `ResolveArchiveForVersion` (`bundle.go:410–476`), `ListVersionedArchivesInDir` (`bundle.go:232–265`, checking its returned error at line 454), `Open` (`internal/bundle/bundle.go:606`), and handle-bound `openZipBundle` (`internal/bundle/bundle.go:642`, opening `f` and constructing `zip.NewReader(f, fdInfo.Size())` after `InspectRegularSingleLinkFile(f)` and pre/post `os.SameFile`) so symlinked, reparse-point, or swapped `.zip` leaves are rejected fail-closed both directly and inside directory/workspace `.gsd` lookups. | `U4` (`237.004-T`) |
| `R-LEAF-DOCSONLY` | `3097EAF1` (`D3`) | Enforce fail-closed `linkInPath` and `os.Lstat` checks on backlog candidate paths in `ReadManifestIDs` (`internal/docsonlycheck/docsonlycheck.go:840`), `currentCopies` (`docsonlycheck.go:960`, replacing `continue` with a fail-closed `&DocsOnlyError`), `taskParent` (`docsonlycheck.go:990`), and `CompletionPhase` (`docsonlycheck.go:1435`). | `U5` (`237.005-T`) |
| `R-PAR01-MARKER` | `B48A155F` (`D4`) | Gate `par01ResolveTemplateRoot` in-workspace `templates/` detection (`internal/detectors/par/par01.go:184–190`) on GSD engine template markers (`templates/harness-config.yaml.tmpl`, `templates/foundation/AGENTS.md.tmpl`, or `templates/backlog/registries/backlogit.registry.yaml`) so consumer workspaces with application `templates/` directories fall through to `gsd_home` / `.gsd` bundle resolution; update `validParWorkspace` in `internal/detectors/par/par01_test.go`. | `U6` (`237.006-T`) |
| `R-VERIFY-BUNDLE` | `B48A155F` (`D4`) | Surface `bundle.Open(homeAbs)` errors in `VerifyWorkspaceMap` (`internal/verifyworkspace/verify.go:2264`) as explicit `invalid-gsd-home-bundle` blockers in `report["blockers"]` (`ReportHasFailures(report)` at `verify.go:1969` returns `true`). | `U7` (`237.007-T`) |
| `R-R11-R12-CROSS` | `EF9402A4` (`R11`, `R12` Phase 2, `R15`, `D5`) | Expand `isUnmanagedSlashPath` (`internal/ops/atomicwrite.go:36–50`, checking multi-segment slash exclusions before `filepath.IsAbs(relPath)`) to classify `.backlogit/archive/`, `.backlog/archive/`, `.backlogit/checkpoints/`, `.backlog/checkpoints/`, `checkpoints/`, `.backlogit/reconcile/`, `.backlog/reconcile/`, `docs/archive/`, and `internal/ops/testdata/checkpoints/` as `ManagedTextUnmanaged`; export `PowerShellWriteManagedTextScript() string` and `WriteManagedTextViaPowerShell(ctx context.Context, pwshBin, dstPath, relPath string, data []byte) error` in `internal/ops/atomicwrite.go` (streaming `data` over `stdin` and passing `GSD_MANAGED_WRITE_DST_PATH` and `GSD_MANAGED_WRITE_REL_PATH` via `cmd.Env` with zero string interpolation and replacing via `Move-Item -LiteralPath $tmpPath -Destination $dstPath -Force`) with cross-shell `Go`/`PowerShell` parity tests (`TestR12CrossShellProducerParity_GoAndPowerShell`, including `> 32 KiB` payloads) in `internal/ops/atomicwrite_test.go`. | `U8` (`237.008-T`) |
| `R-R12-CLOSEJSON` | `EF9402A4` (`R12` Phase 2, `D5`) | Route `SaveJournal`, `writeHandshakeJSON`, and `WriteEvidenceRecord` in `internal/shipmentclose/journal_persist.go` (`246, 666, 910`) through `ops.NormalizeManagedTextBytesForPath` so all close-journal and close-evidence JSON outputs emit `0` `0x0D0A` sequences and `0` `0xEFBBBF` BOM headers while preserving `0` byte mutations on `WriteCappedStream` (`stdout.raw`, `stderr.raw`) and `supersedePostClose` backups. | `U9` (`237.009-T`) |
| `R-R14-AUTOPREFLIGHT` | `EF9402A4` (`R14`, `R9`, `D5`) | Export `EvaluateLineEndingPreflightFunc`, `DiscoverChangedFilesStrict(workspace string, stagedOnly bool, baseRef string) ([]string, error)`, `DiscoverChangedFilesSinceBase(workspace, baseRef string) ([]string, error)` (using NUL-delimited `git -c core.quotepath=false --no-optional-locks diff --name-only -z ...` / `status --porcelain=v1 -z` and failing closed on Git errors or invalid/escaping paths), and `RunLineEndingPreflightGateCheck(workspace string, targetPaths []string) (GateResult, bool)` in `internal/gates/core.go` and wire `RunAllGates` (`internal/gates/core.go:572`) to execute the non-mutating line-ending preflight on `changedFiles` before spawning any `build`/`test`/`lint`/`typecheck` subprocess (aborting early with `line-endings-preflight` failure on any violation); wire `runGateCheck` (`internal/cli/cli.go:997–1022`) to make `--base` optional and call `DiscoverChangedFilesStrict` before the empty-checks return (exiting `2` on discovery errors) and add fail-closed `--base <ref>` support to `gsd gate line-endings` in `internal/cli/cli.go:872` (`runGateLineEndings` and `GateUsage`), with CLI-level tests in `internal/cli/cli_test.go`. | `U10` (`237.010-T`), `U11` (`237.011-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, has **zero file overlap** with any other unit in `237.001-T`..`237.011-T` (`23` total files == `23` unique files), declares `harness-surface:harness-architect` per P-004 (every unit modifies production `.go` code + its colocated `_test.go`), and fits within the 2-hour rule (`size: S` across all `11` tasks `237.001-T`..`237.011-T`, `unsized: 0`, `histogram: {"S": 11}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

### Unit 1 (`237.001-T`): Dead-PID (`IsProcessAlive`) Stale-Lock Recovery & Single-Link `owner_digest` Release Verification in `internal/ops/caswrite.go` and `internal/ops/reviewlock_windows.go` (`F6580E6A`)

* **Covers**: `R-LOCK-OPS` (`F6580E6A`, `D1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/caswrite.go`
  - `internal/ops/caswrite_test.go`
  - `internal/ops/reviewlock_windows.go`
* **Behavioral RED Helper Stub (`internal/ops/caswrite.go`) & RED Roster Test (`internal/ops/caswrite_test.go`)**:
  - Export `TryRecoverStaleSharedFileLock(lockPath string) (bool, error)` in `internal/ops/caswrite.go` (stubbed in RED to return `false, nil`) and add RED roster test `TestCASWriteWithBackoff_RecoversDeadPIDStaleLockAndVerifiesReleaseToken` (marker `237.001-T:TestCASWriteWithBackoff_RecoversDeadPIDStaleLockAndVerifiesReleaseToken`) in `internal/ops/caswrite_test.go`.
  - In GREEN:
    * In `internal/ops/reviewlock_windows.go` (`IsProcessAlive`, lines 410–423): add injectable seams `openProcessFunc` and `getExitCodeProcessFunc` and treat `errors.Is(err, errorAccessDenied)` on `OpenProcess` and any `GetExitCodeProcess` error on a valid process handle as **alive/unknown (`return true`)**, returning `false` (confirmed dead) only when `OpenProcess` fails with `ERROR_INVALID_PARAMETER` (`syscall.Errno(87)`, no such process) or `GetExitCodeProcess` succeeds with `code != stillActiveExitCode`.
    * Stamp `"host": currentHost` (where `currentHost, _ := os.Hostname()`) into lock metadata in `acquireSharedFileLock` (`internal/ops/caswrite.go:157`).
    * `TryRecoverStaleSharedFileLock(lockPath string) (bool, error)`:
      - Cleans `cleanLockPath := filepath.Clean(lockPath)`, validates `parentDir := filepath.Dir(cleanLockPath)` via `os.Lstat(parentDir)` (regular directory, non-symlink/non-irregular), and opens `dirRoot, err := os.OpenRoot(parentDir)` (`defer func() { _ = dirRoot.Close() }()`).
      - Inspects `lockLeaf := filepath.Base(cleanLockPath)` via `preSt, err := dirRoot.Lstat(lockLeaf)`; if `errors.Is(err, fs.ErrNotExist)`, returns `false, nil`; if `!preSt.Mode().IsRegular()` or `preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0`, returns `false, fmt.Errorf("%w: unsafe lock leaf %q", ErrPathEscape, lockPath)`.
      - Acquires companion `recoverPath := filepath.Join(parentDir, lockLeaf + ".recover")` via the package's existing kernel-held lock helper `releaseRecover, gerr := acquireOSLockFile(recoverPath)` (`internal/ops/reviewlock_windows.go:38` / `internal/ops/reviewlock_unix.go:24`):
        * `acquireOSLockFile` enforces `rejectUnsafeLockLeaf` (`ErrPathEscape` on symlinks, reparse points, non-regular files, or `nlink > 1`) and takes an OS kernel lock (`share mode 0` on Windows, `flock(LOCK_EX|LOCK_NB)` on Unix) that the **kernel automatically releases on process exit/crash (`SIGKILL` / `TerminateProcess`)** — so even if a recoverer is killed leaving a `.lock.recover` file on disk, the next recoverer acquires the kernel lock on `.lock.recover` without wedging and without any unguarded check-then-unlink race;
        * If `errors.Is(gerr, ErrRecordingActive)` (another live recoverer currently holds the kernel lock), returns `false, nil`; if `gerr != nil`, returns `false, gerr`;
        * Registers `defer releaseRecover()`, which unlinks `recoverPath` while still holding the kernel lock and verifying `os.SameFile` (preserving `len(entries) == 2` in `TestCASWriteWithBackoff_ExhaustsAfterThreeRetriesFailClosed` at `caswrite_test.go:158`).
      - Inside the kernel-locked `.recover` guard: re-stats `lockLeaf` (`preSt, err := dirRoot.Lstat(lockLeaf)`), opens `f, err := openContainedLeafReadOnly(dirRoot, lockLeaf)`, verifies `InspectRegularSingleLinkFile(f)` and `fdStat, err := f.Stat()` (`os.SameFile(preSt, fdStat)`), reads up to `64 KiB`, **explicitly closes `f` (`_ = f.Close()`) before renaming/removing `cleanLockPath`** (preventing Windows delete-pending `ERROR_ACCESS_DENIED` on immediate re-create), decodes JSON `{OwnerDigest string "owner_digest"; PID int "pid"; Host string "host"}`, and checks:
        1. `meta.OwnerDigest != ""` and `meta.PID > 0`;
        2. `strings.TrimSpace(meta.Host) == "" || (strings.TrimSpace(currentHost) != "" && strings.EqualFold(strings.TrimSpace(meta.Host), strings.TrimSpace(currentHost)))` (refusing cross-host recovery when `meta.Host` names a different host);
        3. `!isProcessAliveFunc(meta.PID)`.
      - Only when all three conditions hold and post-read `postSt, err := dirRoot.Lstat(lockLeaf)` still matches `os.SameFile(fdStat, postSt)`: atomically renames `cleanLockPath` to a unique tombstone `tombPath := fmt.Sprintf("%s.stale.%d", cleanLockPath, os.Getpid())` (`os.Rename(cleanLockPath, tombPath)`) and removes `tombPath` (`_ = os.Remove(tombPath)`), returning `true, nil`. Lock files without a positive `pid` (`{"owner_digest":"script-owned"}` / `{"owner_digest":"other"}`), with a different `host`, or with a live/unknown `pid` (`isProcessAliveFunc(meta.PID) == true`) are never removed (`false, nil`).
    * Wire `acquireSharedFileLock(path string)` (`internal/ops/caswrite.go:139`) so when `os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)` returns `fs.ErrExist`:
      - Calls `recovered, recErr := TryRecoverStaleSharedFileLock(lockPath)`; if `recErr != nil`, returns `nil, recErr` immediately (never masking `ErrPathEscape` as `ErrRecordingActive`);
      - If `!recovered`, returns `nil, ErrRecordingActive`;
      - If `recovered == true`, retries `os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)` once, mapping a second `fs.ErrExist` (concurrent contender won the race) to `ErrRecordingActive`.
    * Harden `sharedFileLock.checkOwnership()` (`internal/ops/caswrite.go:191`) to reject `l == nil || l.info == nil || l.token == ""`, verify `os.Lstat(l.path)` (`IsRegular` and `os.SameFile(l.info, info)`), open `l.path` via `os.OpenRoot(filepath.Dir(l.path))` + `openContainedLeafReadOnly` and verify `InspectRegularSingleLinkFile(f)` (`nlink == 1`, non-reparse) + `os.SameFile(l.info, fdStat)`, verify `hmac.Equal([]byte(metadata.OwnerDigest), []byte(l.token))`, close `f`, and re-verify `os.Lstat(l.path)` `os.SameFile(l.info, after)` before `release()` calls `os.Remove(l.path)`.
  - Unit tests in `internal/ops/caswrite_test.go` verify:
    1. `CASWriteWithBackoff` and `CASBatchWriteWithBackoff` immediately recover a stale `.doc.md.lock` carrying a dead helper subprocess PID (`pid > 0 && !IsProcessAlive(pid)`) — including when a leftover `.doc.md.lock.recover` file from a killed recoverer already exists on disk — and succeed with `0` backoff retries;
    2. `acquireSharedFileLock` and Windows `IsProcessAlive` refuse to recover a lock held by `os.Getpid()`, a live child process, or a PID whose query fails with `ERROR_ACCESS_DENIED` / `GetExitCodeProcess` error (`ErrRecordingActive`), preserve script-owned locks with `pid == 0`, preserve locks with a foreign `host`, and reject symlinked `.lock` or `.lock.recover` leaves with `ErrPathEscape`;
    3. `sharedFileLock.release()` refuses to unlink `l.path` when `owner_digest` in the lock file was mutated or when a hard link (`nlink > 1`) was attached to `l.path`.

### Unit 2 (`237.002-T`): Dead-PID (`ops.IsProcessAlive`) Stale-Lock Recovery & `owner_digest` Release Token Verification in `internal/checkpoint/finalize.go` (`F6580E6A`)

* **Covers**: `R-LOCK-CKPT` (`F6580E6A`, `D1`)
* **Dependencies**: `U1` (`237.001-T`)
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/checkpoint/finalize.go`
  - `internal/checkpoint/finalize_test.go`
* **Behavioral RED Helper Stub (`internal/checkpoint/finalize.go`) & RED Roster Test (`internal/checkpoint/finalize_test.go`)**:
  - Export `VerifyAndReleaseFinalizeLock(workspace string, token string) error` (or wire `acquireFinalizeLock` and `finalizeLockHandle.release`) in `internal/checkpoint/finalize.go` and add RED roster test `TestFinalizeLock_DeadPIDRecoveryAndReleaseOwnerDigestVerification` (marker `237.002-T:TestFinalizeLock_DeadPIDRecoveryAndReleaseOwnerDigestVerification`) in `internal/checkpoint/finalize_test.go`.
  - In GREEN:
    * In `acquireFinalizeLock(workspace string)` (`internal/checkpoint/finalize.go:529`): stamp `"host": currentHost` (from `os.Hostname()`) into lock metadata; when `os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)` returns `fs.ErrExist`, call `recovered, recErr := ops.TryRecoverStaleSharedFileLock(lockPath)` (returning `nil, recErr` if `recErr != nil`, `nil, ops.ErrRecordingActive` if `!recovered`, and retrying `os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)` once if `recovered == true`, mapping retry `fs.ErrExist` to `ops.ErrRecordingActive`).
    * In `finalizeLockHandle.release()` (`internal/checkpoint/finalize.go:562`):
      - Reject `l == nil || l.info == nil || l.token == ""`;
      - Verify `cur, err := os.Lstat(l.path)` is regular, `!backlogroot.IsSymlinkOrReparsePoint(l.path)`, and `os.SameFile(l.info, cur)`;
      - Open `l.path`, verify `ops.InspectRegularSingleLinkFile(f)` and `os.SameFile(l.info, fdStat)`, read up to `64 KiB`, close `f` (`_ = f.Close()`), unmarshal JSON `{OwnerDigest string "owner_digest"}`, and verify `hmac.Equal([]byte(meta.OwnerDigest), []byte(l.token))` (returning `"finalize lock owner digest changed"` on mismatch);
      - Re-verify `after, err := os.Lstat(l.path)` (`os.SameFile(l.info, after)` and `!backlogroot.IsSymlinkOrReparsePoint(l.path)`), and only then call `os.Remove(l.path)`.
  - Unit tests in `internal/checkpoint/finalize_test.go` verify:
    1. `AutoFinalizeCheckpointWithCAS` and `acquireFinalizeLock` recover a stale `.gsd/runtime/checkpoint-finalize.lock` left by a dead helper process (`pid > 0 && !ops.IsProcessAlive(pid)`) without failing with `ops.ErrCASContentionExhausted`;
    2. `acquireFinalizeLock` refuses to recover `.gsd/runtime/checkpoint-finalize.lock` when `pid == os.Getpid()`, a live child process holds it, or `host` is a foreign hostname (`ops.ErrRecordingActive`);
    3. `finalizeLockHandle.release()` fails closed and leaves `.gsd/runtime/checkpoint-finalize.lock` in place when `owner_digest` is tampered with or when `nlink > 1` is linked to the lock leaf.

### Unit 3 (`237.003-T`): `shipmentclose` Evidence-Read Symlink/Reparse & Pair-ID Match Hardening (`716A4D73`)

* **Covers**: `R-EVIDENCE-CLOSE` (`716A4D73`, `D2`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/shipmentclose/workflow.go`
  - `internal/shipmentclose/workflow_test.go`
* **Behavioral RED Helper Stub (`internal/shipmentclose/workflow.go`) & RED Roster Test (`internal/shipmentclose/workflow_test.go`)**:
  - Export `const MaxEvidenceJSONBytes = 4 * 1024 * 1024` (`4 MiB`) and `ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID string) (map[string]any, []byte, bool, error)` in `internal/shipmentclose/workflow.go` (stubbed in RED) and add RED roster test `TestCascadeCloseWorkflow_RejectsSymlinkedAndMismatchedPairEvidenceRecords` (marker `237.003-T:TestCascadeCloseWorkflow_RejectsSymlinkedAndMismatchedPairEvidenceRecords`) in `internal/shipmentclose/workflow_test.go`.
  - In GREEN:
    * Implement single-handle `readVerifiedEvidenceRecord(evPath string) (rec map[string]any, raw []byte, exists bool, err error)`:
      - Inspects `evPath` with `linfo, lerr := os.Lstat(evPath)` and `isLink := backlogroot.IsSymlinkOrReparsePoint(evPath)`:
        * If `errors.Is(lerr, os.ErrNotExist)` and `!isLink`: returns `nil, nil, false, nil`.
        * If `isLink || lerr != nil || !linfo.Mode().IsRegular() || linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0`: returns `nil, nil, true, errors.New("existing evidence record is a symlink, reparse point, or non-regular file")`.
      - Opens the parent directory via `dirRoot, err := os.OpenRoot(filepath.Dir(filepath.Clean(evPath)))` (`defer func() { _ = dirRoot.Close() }()`), opens `f` non-blockingly on `dirRoot` (using `ops.InspectRegularSingleLinkFile(f)` and `O_NONBLOCK` on Unix so a swapped FIFO or multiply-linked file is rejected immediately without blocking), verifies `fdStat, err := f.Stat()` (`err == nil && fdStat.Mode().IsRegular() && fdStat.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && os.SameFile(linfo, fdStat) && fdStat.Size() <= MaxEvidenceJSONBytes`), reads `raw, err := io.ReadAll(io.LimitReader(f, MaxEvidenceJSONBytes+1))` from that same `f`, verifies `len(raw) <= MaxEvidenceJSONBytes` and post-read `postSt, perr := os.Lstat(evPath)` (`perr == nil && !backlogroot.IsSymlinkOrReparsePoint(evPath) && os.SameFile(fdStat, postSt)`), and unmarshals `raw` into `rec` (returning `"existing evidence record is malformed JSON"` on unmarshal error).
    * Update `loadEvidenceRecordMap(evPath string)` (`internal/shipmentclose/workflow.go:554`) to delegate to `readVerifiedEvidenceRecord(evPath)` and return `rec` when `err == nil` (else `nil`).
    * Implement `ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID string) (rec map[string]any, raw []byte, exists bool, err error)`:
      - Calls `rec, raw, exists, err := readVerifiedEvidenceRecord(evPath)` (so `raw` and `rec` come from the same verified handle without a second path-based `os.ReadFile`); if `!exists || err != nil`, returns `nil, nil, exists, err`.
      - Verifies `recShipment, ok := rec["shipment_id"].(string); !ok || recShipment != shipmentID` (returning `errors.New("existing evidence record shipment_id does not match requested shipment")` on mismatch) and, when `featureID != ""`, verifies `recFeature, ok := rec["feature_id"].(string); !ok || recFeature != featureID` (returning `errors.New("existing evidence record feature_id does not match requested feature")` on mismatch; if `featureID == ""`, rejects non-string `rec["feature_id"]` when present).
    * Route `RunClassifyOnly` (`internal/shipmentclose/workflow.go:406`), `RunCascadeClose` (`internal/shipmentclose/workflow.go:733`), `inspectLockedPairRecoveryAvailable` (`workflow.go:608`), `PollCascadeClose`, and `RecoverCascadeClose` (`internal/shipmentclose/workflow.go:1515`) through `ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)` (and verify the pre-close serialized evidence payload `len(raw) <= MaxEvidenceJSONBytes` before invoking the close child in `RunCascadeClose`):
      - In `RunClassifyOnly` and `RunCascadeClose`: when `exists && err != nil` (including an existing oversized `evPath > MaxEvidenceJSONBytes`), return `CascadeCloseOutcome{ExitCode: ExitLocked, Message: err.Error(), EvidencePath: strPtr(evPath), Failures: []string{err.Error()}}`; when `exists && err == nil`, pass `raw` from `ReadAndVerifyPairEvidenceRecord` directly to `supersedePostClose`.
      - In `inspectLockedPairRecoveryAvailable` and `PollCascadeClose`: use `rec, _, exists, err := ReadAndVerifyPairEvidenceRecord(evPath, shipmentID, featureID)` so a cross-pair evidence record never advertises `recovery_available: true` while an existing oversized/corrupt `evPath` (`exists && err != nil`) preserves recovery/locked visibility (`EvidencePath: strPtr(evPath)`) rather than being treated as absent.
      - In `RecoverCascadeClose`: when `!exists`, return `ExitRecoveryRefused` (`"no invoking evidence record found to recover"`, preserving `EvidencePath: nil`); when `err != nil`, return `CascadeCloseOutcome{ExitCode: ExitRecoveryRefused, Message: err.Error(), EvidencePath: strPtr(evPath), JournalPath: strPtr(jDir), DryRun: opts.DryRun, Recovered: false, Failures: []string{err.Error()}}` **immediately before** `if rec["phase"] != "invoking"` and **before** `cleanupOrphanedRecoveryLock`.
  - Unit tests in `internal/shipmentclose/workflow_test.go` verify that `RunClassifyOnly`, `RunCascadeClose`, `PollCascadeClose`, and `RecoverCascadeClose` all fail closed on (a) a symlinked `evPath` pointing to a valid evidence JSON file, (b) an existing oversized `evPath` (`> MaxEvidenceJSONBytes`, preserving `EvidencePath` and recovery/lock state without treating it as absent), (c) an existing evidence file with a mismatched `shipment_id`, and (d) an existing evidence file with a mismatched `feature_id` (including refusing `cleanupOrphanedRecoveryLock` when `rec["shipment_id"]` or `rec["feature_id"]` mismatches).

### Unit 4 (`237.004-T`): `bundle.IsZipPath`, `ResolveArchiveForVersion`, `ListVersionedArchivesInDir`, `bundle.Open`, and `openZipBundle` Symlink/Reparse Leaf Refusal (`3097EAF1`)

* **Covers**: `R-LEAF-BUNDLE` (`3097EAF1`, `D3`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/bundle/bundle.go`
  - `internal/bundle/bundle_test.go`
* **Behavioral RED Helper Stub (`internal/bundle/bundle.go`) & RED Roster Test (`internal/bundle/bundle_test.go`)**:
  - Add RED roster test `TestBundleRejectsSymlinkAndReparseZipLeaf` (marker `237.004-T:TestBundleRejectsSymlinkAndReparseZipLeaf`) in `internal/bundle/bundle_test.go`.
  - In GREEN (`internal/bundle/bundle.go`):
    * Add `rejectSymlinkOrNonRegularZipCandidate(p string) error`: inspects `p` via `linfo, err := os.Lstat(p)`; if `errors.Is(err, os.ErrNotExist)` and `!backlogroot.IsSymlinkOrReparsePoint(p)`, returns `nil`; if `backlogroot.IsSymlinkOrReparsePoint(p) || err != nil || linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !linfo.Mode().IsRegular()`, returns `fmt.Errorf("refusing symlink, reparse point, or non-regular zip bundle %s", p)`.
    * In `IsZipPath(p string) bool` (`internal/bundle/bundle.go:579`): replace `os.Stat(p)` with `linfo, err := os.Lstat(p)` and return `err == nil && !backlogroot.IsSymlinkOrReparsePoint(p) && linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && linfo.Mode().IsRegular()`.
    * In `ListVersionedArchivesInDir(dir string)` (`bundle.go:232–265`) and `ResolveArchiveForVersion(dir, targetVersion string)` (`bundle.go:410–476`, checking the returned error from `ListVersionedArchivesInDir(dir)` at line 454 instead of discarding `_`): call `rejectSymlinkOrNonRegularZipCandidate` on every candidate `.zip` path (`activeBundleAbs`, `sideBySide`, `exact`, versioned `gsd-assets-v*.zip` entries in `dir`, `DefaultBundleFilename`, `AltBundleFilename`) before `IsZipPath`, returning a non-nil error whenever a candidate `.zip` entry exists on disk as a symlink, reparse point, or non-regular file (preventing `ResolveArchiveForVersion` from skipping a symlinked `.zip` and letting `bundle.Open(dir)` fall through to directory mode).
    * In `Open(sourcePath string)` (`internal/bundle/bundle.go:599`) and `openZipBundle(zipPath string)` (`internal/bundle/bundle.go:642`): call `rejectSymlinkOrNonRegularZipCandidate(abs)` on `.zip` paths before `os.Stat(abs)`, and inside `openZipBundle(zipPath)` open the descriptor `f, err := os.Open(clean)` after `preInfo, err := os.Lstat(clean)`, verify `fdInfo, err := f.Stat()`, `postInfo, err := os.Lstat(clean)`, `!backlogroot.IsSymlinkOrReparsePoint(clean)`, `os.SameFile(preInfo, fdInfo) && os.SameFile(fdInfo, postInfo)`, and `ops.InspectRegularSingleLinkFile(f) == nil`, and construct the zip reader directly from the verified handle `f` via `zip.NewReader(f, fdInfo.Size())` (closing `f` in `Bundle.Close()`) rather than calling path-based `zip.OpenReader(zipPath)`.
  - Unit tests in `internal/bundle/bundle_test.go` verify that `IsZipPath(linkZip)` returns `false`, `Open(linkZip)` returns a non-nil error, `ResolveArchiveForVersion(dirWithSymlinkedZip, "")` returns a non-nil error, and `Open(dirWithSymlinkedGsdAssetsZip)` returns a non-nil error without opening the symlink target or falling back to directory mode.

### Unit 5 (`237.005-T`): `docsonlycheck` Backlog Read `linkInPath` & `os.Lstat` Fail-Closed Enforcement (`3097EAF1`)

* **Covers**: `R-LEAF-DOCSONLY` (`3097EAF1`, `D3`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/docsonlycheck/docsonlycheck.go`
  - `internal/docsonlycheck/docsonlycheck_test.go`
* **Behavioral RED Helper Stub (`internal/docsonlycheck/docsonlycheck.go`) & RED Roster Test (`internal/docsonlycheck/docsonlycheck_test.go`)**:
  - Add RED roster test `TestDocsOnlyCheckRejectsSymlinkedBacklogItemsFailClosed` (marker `237.005-T:TestDocsOnlyCheckRejectsSymlinkedBacklogItemsFailClosed`) in `internal/docsonlycheck/docsonlycheck_test.go`.
  - In GREEN (`internal/docsonlycheck/docsonlycheck.go`):
    * In `ReadManifestIDs` (`internal/docsonlycheck/docsonlycheck.go:840`): for each `cand` in `itemCandidates(backlog, shipmentID)`, check `if linkInPath(repoRoot, cand)` and return `nil, &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is or sits under a symlink or reparse point", cand)}`; replace `os.Stat(p)` with `os.Lstat(p)`.
    * In `currentCopies` (`internal/docsonlycheck/docsonlycheck.go:960`): when `linkInPath(root, cand)` is `true`, replace `continue` with `return nil, &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is or sits under a symlink or reparse point", cand)}` and replace `os.Stat(p)` with `os.Lstat(p)`.
    * In `taskParent` (`internal/docsonlycheck/docsonlycheck.go:990`): for each `cand` in `itemCandidates(backlog, task)`, check `if linkInPath(root, cand)` and return `"", &DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is or sits under a symlink or reparse point", cand)}`; replace `os.Stat(p)` with `os.Lstat(p)`.
    * In `CompletionPhase` (`featureExists` loop at `internal/docsonlycheck/docsonlycheck.go:1435`): for each `cand` in `itemCandidates(backlogRoot, feature)`, check `if linkInPath(repoRoot, cand)` and return `&DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is or sits under a symlink or reparse point", cand)}`; replace `os.Stat(p)` with `os.Lstat(p)`.
  - Unit tests in `internal/docsonlycheck/docsonlycheck_test.go` verify that `ReadManifestIDs`, `currentCopies`, `taskParent`, and `CompletionPhase` (`ExitCode() == 2`, `INVALID_INPUT`) all fail closed when a shipment, task, or feature `.md` file under `.backlogit/queue/` or `.backlogit/archive/` is a symlink.

### Unit 6 (`237.006-T`): `PAR-01` In-Workspace `templates/` GSD Marker Gate (`B48A155F`)

* **Covers**: `R-PAR01-MARKER` (`B48A155F`, `D4`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/detectors/par/par01.go`
  - `internal/detectors/par/par01_test.go`
* **Behavioral RED Helper Stub (`internal/detectors/par/par01.go`) & RED Roster Test (`internal/detectors/par/par01_test.go`)**:
  - Export `IsGSDEngineTemplatesRoot(tmplDir string) bool` in `internal/detectors/par/par01.go` (stubbed in RED) and add RED roster test `TestPAR01ConsumerWorkspaceWithApplicationTemplatesDirFallsThroughToGSDHome` (marker `237.006-T:TestPAR01ConsumerWorkspaceWithApplicationTemplatesDirFallsThroughToGSDHome`) in `internal/detectors/par/par01_test.go`.
  - In GREEN:
    * Implement `IsGSDEngineTemplatesRoot(tmplDir string) bool` in `internal/detectors/par/par01.go`: checks whether `tmplDir` contains at least one canonical GSD engine template/registry marker (`harness-config.yaml.tmpl`, `foundation/AGENTS.md.tmpl`, or `backlog/registries/backlogit.registry.yaml`) as a regular non-symlink/non-reparse file (`os.Lstat(p)` + `!backlogroot.IsSymlinkOrReparsePoint(p)` + `info.Mode().IsRegular()`).
    * In `par01ResolveTemplateRoot(ctx detectors.DetectorContext)` (`internal/detectors/par/par01.go:184–190`): require `IsGSDEngineTemplatesRoot(tmplDir)` to be `true` before returning `&parTemplateSource{templatesRoot: tmplDir}`; when `false`, fall through to `ctx.DetectorMetadata["gsd_home"]`, `ctx.GSDHome`, `GSD_HOME`, `<ws>/.gsd`, and `version.HomeE()`.
    * Update `validParWorkspace` in `internal/detectors/par/par01_test.go` to also write `templates/harness-config.yaml.tmpl`, and verify in `TestPAR01ConsumerWorkspaceWithApplicationTemplatesDirFallsThroughToGSDHome` that a consumer workspace containing `templates/index.html` and `templates/email.tmpl` (without GSD engine markers) resolves GSD templates from `ctx.GSDHome` / `GSD_HOME` / `.gsd` zip bundle with `0` false `PAR-01` findings (and still flags genuine template/registry drift against the external bundle).

### Unit 7 (`237.007-T`): `VerifyWorkspaceMap` `bundle.Open(homeAbs)` Blocker Surfacing (`B48A155F`)

* **Covers**: `R-VERIFY-BUNDLE` (`B48A155F`, `D4`)
* **Dependencies**: `U4` (`237.004-T`)
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/verifyworkspace/verify.go`
  - `internal/verifyworkspace/verify_test.go`
* **Behavioral RED Helper Stub (`internal/verifyworkspace/verify.go`) & RED Roster Test (`internal/verifyworkspace/verify_test.go`)**:
  - Add RED roster test `TestVerifyWorkspaceMap_SurfacesGSDHomeBundleOpenErrorsAsBlocker` (marker `237.007-T:TestVerifyWorkspaceMap_SurfacesGSDHomeBundleOpenErrorsAsBlocker`) in `internal/verifyworkspace/verify_test.go`.
  - In GREEN (`internal/verifyworkspace/verify.go:2262–2268`):
    * When `b, bErr := bundle.Open(homeAbs)` returns `bErr != nil`, append an explicit blocker to `blockers`:
      ```go
      blockers = append(blockers, map[string]any{
          "kind":    "invalid-gsd-home-bundle",
          "path":    homeAbs,
          "message": fmt.Sprintf("Failed to open GSD home bundle %q: %v", homeAbs, bErr),
      })
      ```
  - Unit tests in `internal/verifyworkspace/verify_test.go` verify that passing (a) a non-existent `gsdHome` path, (b) a corrupt `.zip` `gsdHome` file, or (c) a symlinked `.zip` `gsdHome` file to `VerifyWorkspaceMap` produces an `invalid-gsd-home-bundle` blocker in `report["blockers"]` (`blockerKinds(report)["invalid-gsd-home-bundle"] == true`) and causes `ReportHasFailures(report)` (`internal/verifyworkspace/verify.go:1969`) to return `true`.

### Unit 8 (`237.008-T`): `R11`/`R15` Unmanaged Archive/Checkpoint/Reconcile Exclusions & `R12` Phase 2 Cross-Shell (`PowerShell` + `Go`) Producer Parity (`EF9402A4`)

* **Covers**: `R-R11-R12-CROSS` (`EF9402A4` `R11`, `R12` Phase 2, `R15`, `D5`)
* **Dependencies**: `U1` (`237.001-T`, serializing the two `internal/ops` units)
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/atomicwrite.go`
  - `internal/ops/atomicwrite_test.go`
* **Behavioral RED Helper Stub (`internal/ops/atomicwrite.go`) & RED Roster Test (`internal/ops/atomicwrite_test.go`)**:
  - Export `PowerShellWriteManagedTextScript() string` and `WriteManagedTextViaPowerShell(ctx context.Context, pwshBin, dstPath, relPath string, data []byte) error` in `internal/ops/atomicwrite.go` (stubbed in RED) and add RED roster test `TestR12CrossShellProducerParity_GoAndPowerShell` (marker `237.008-T:TestR12CrossShellProducerParity_GoAndPowerShell`) in `internal/ops/atomicwrite_test.go`.
  - In GREEN:
    * Update `isUnmanagedSlashPath(relPath, lowerSlash string)` (`internal/ops/atomicwrite.go:36–50`):
      - First evaluate multi-segment slash exclusions against `slashPrefixed := "/" + strings.TrimPrefix(lowerSlash, "./")` **before** `if filepath.IsAbs(relPath) || strings.Contains(relPath, ":")` so both workspace-relative and absolute paths under `.backlogit/archive/`, `.backlog/archive/`, `docs/archive/`, `archive/checkpoints/`, `.backlogit/checkpoints/`, `.backlog/checkpoints/`, `.backlogit/reconcile/`, `.backlog/reconcile/`, `internal/ops/testdata/checkpoints/`, and `testdata/checkpoints/` classify as `ManagedTextUnmanaged` per `R11`/`R15`.
      - After the `filepath.IsAbs(relPath) || strings.Contains(relPath, ":")` guard, also include `checkpoints/` alongside `.git/`, `.engram/`, `.kbdb/`, `.bin/`, `vendor/`, `node_modules/`, `dist/`, and `build/` on relative `clean`.
    * Implement `PowerShellWriteManagedTextScript() string` and `WriteManagedTextViaPowerShell(ctx context.Context, pwshBin, dstPath, relPath string, data []byte) error` in `internal/ops/atomicwrite.go`:
      - `WriteManagedTextViaPowerShell` resolves `absDst, err := filepath.Abs(dstPath)`, resolves `pwshBin` via `exec.LookPath` (refusing `exec.ErrDot` relative current-directory resolution), and invokes `exec.CommandContext(ctx, resolvedBin, "-NoProfile", "-NonInteractive", "-Command", PowerShellWriteManagedTextScript())` streaming `data` over `cmd.Stdin = bytes.NewReader(data)` and passing `GSD_MANAGED_WRITE_DST_PATH=absDst` and `GSD_MANAGED_WRITE_REL_PATH=relPath` via `cmd.Env` with **zero string interpolation** (and no Windows environment-variable length limit on large payloads).
      - `PowerShellWriteManagedTextScript()` reads `$env:GSD_MANAGED_WRITE_DST_PATH`, `$env:GSD_MANAGED_WRITE_REL_PATH`, and raw stdin bytes via `$ms = New-Object System.IO.MemoryStream; [Console]::OpenStandardInput().CopyTo($ms); $inBytes = $ms.ToArray()`, checks `[System.IO.File]::GetAttributes($dstPath)` when `$dstPath` exists to refuse `ReparsePoint` or `Directory` targets, classifies `relPath` + bytes into `managed-lf`, `managed-crlf-exception` (`.bat`/`.cmd`), `unmanaged`, or `binary-raw` using the exact same rules as `ClassifyManagedTextForPath`, strips leading UTF-8 BOM (`0xEFBBBF`), normalizes `\r\n` and `\r` to `\n`, strips surplus trailing `\n` bytes, appends a single canonical `\n` (or `\r\n` for `.bat`/`.cmd`) when non-empty, opens a same-directory temp file via `$fs = [System.IO.File]::Open($tmpPath, [System.IO.FileMode]::CreateNew, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)`, writes `$outBytes`, calls **`$fs.Flush($true)`** (flushing OS file buffers to disk via `FlushFileBuffers` / `fsync` before `$fs.Dispose()`, matching `AtomicWriteFunc`'s `f.Sync()` crash durability), and replaces `$dstPath` via `Move-Item -LiteralPath $tmpPath -Destination $dstPath -Force -ErrorAction Stop` with bounded transient-lock retry and `finally` cleanup of `$tmpPath` for full Windows PowerShell 5.1 and PowerShell 7+ compatibility.
  - Unit tests in `internal/ops/atomicwrite_test.go` verify:
    1. Both relative and absolute paths for `.backlogit/archive/243-S.md`, `.backlogit/checkpoints/checkpoint-20261116-080647.json`, `.backlogit/reconcile/243-S-pre.md`, `docs/archive/memory/old.md`, and `internal/ops/testdata/checkpoints/checkpoint-20260821-203531.json` classify as `ManagedTextUnmanaged` with `0` byte mutations;
    2. Across a comprehensive matrix of JSON, YAML, Markdown, `.bat`, `.cmd`, `.raw`, `.patch`, `.golden`, archive/checkpoint paths, binary buffers, `> 32 KiB` (`40 KiB`) payloads, overwrite targets, paths containing spaces and `[v1]` brackets (`sub dir [v1]/test file.json`), and failure paths (reparse-point/directory refusal with zero leaked temp files), `AtomicWriteManagedTextForRelPath` (Go) and `WriteManagedTextViaPowerShell` (PowerShell, with `$fs.Flush($true)`) produce **byte-for-byte identical SHA-256 file digests** with `0` `0x0D0A` sequences and `0` `0xEFBBBF` BOM headers on `managed-lf` outputs.

### Unit 9 (`237.009-T`): `R12` Phase 2 Go Producer Wiring & Phase-Aware `MaxPreCloseEvidenceJSONBytes` / `MaxEvidenceJSONBytes` Write Bounds in `internal/shipmentclose/journal_persist.go` (`EF9402A4`, `716A4D73`)

* **Covers**: `R-R12-CLOSEJSON`, `R-EVIDENCE-CLOSE` (`EF9402A4` `R12` Phase 2, `716A4D73`, `D2`, `D5`)
* **Dependencies**: `U3` (`237.003-T`), `U8` (`237.008-T`)
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/shipmentclose/journal_persist.go`
  - `internal/shipmentclose/supervisor_hardening_test.go`
* **Behavioral RED Helper Stub (`internal/shipmentclose/journal_persist.go`) & RED Roster Test (`internal/shipmentclose/supervisor_hardening_test.go`)**:
  - Export `NormalizeCloseJSONBytes(targetPath string, data []byte) []byte` in `internal/shipmentclose/journal_persist.go` (stubbed in RED) and add RED roster test `TestCloseJournalAndEvidenceProducersEmitCanonicalLFWithoutMutatingRawStreams` (marker `237.009-T:TestCloseJournalAndEvidenceProducersEmitCanonicalLFWithoutMutatingRawStreams`) in `internal/shipmentclose/supervisor_hardening_test.go`.
  - In GREEN:
    * `NormalizeCloseJSONBytes(targetPath string, data []byte) []byte` delegates to `ops.NormalizeManagedTextBytesForPath(targetPath, data)`.
    * In `WriteEvidenceRecord` (`internal/shipmentclose/journal_persist.go:910–927`), enforce phase-aware serialized-byte budgets on the normalized JSON buffer (`MaxPreCloseEvidenceJSONBytes = 2<<20` (`2 MiB`) when `record["phase"] == "pre_close"` or `"invoking"` — reserving `2 MiB` of guaranteed headroom for post-close finalization at `workflow.go:1043–1094` and recovery fields at `workflow.go:1702–1737` — and `MaxEvidenceJSONBytes = 4<<20` (`4 MiB`) overall, returning an error before `AtomicWriteBytes` if exceeded) so an invoking record that passes pre-close never fails finalization or recovery due to size cap overflow.
    * Route `SaveJournal` (`meta.json`, `outcome.json`), `writeHandshakeJSON` (`authorize.json`, `ack.json`, `exit.json`), and `WriteEvidenceRecord` (`docs/closure/evidence/*-close-evidence.json`) through `NormalizeCloseJSONBytes(targetPath, ...)` before `AtomicWriteBytes` so all close-journal and close-evidence JSON artifacts are guaranteed free of `0x0D0A`, lone `0x0D`, and `0xEFBBBF` BOM and end with a single `LF`, while `WriteCappedStream` (`stdout.raw`, `stderr.raw`) and `supersedePostClose` backups continue to write raw bytes (`0` mutations on `.raw` streams and verbatim superseded backups).
  - Unit tests in `internal/shipmentclose/supervisor_hardening_test.go` verify `0` `0x0D0A` / `0xEFBBBF` bytes and single-`LF` termination on `SaveJournal`, `WriteAuthorizeRecord`, `WriteExitRecord`, and `WriteEvidenceRecord` (even when inputs contain BOM, `\r\n`, lone `\r`, or double trailing newlines), phase-aware boundary enforcement (`<= 2 MiB` invoking record succeeding through post-close finalization and recovery vs `> 2 MiB` pre-close/invoking rejected before writing), and `0` byte mutations on `WriteCappedStream` (`stdout.raw`, `stderr.raw`).

### Unit 10 (`237.010-T`): `R14` Automatic Non-Mutating Line-Ending Preflight in `RunAllGates` & `DiscoverChangedFilesStrict` / `DiscoverChangedFilesSinceBase` in `internal/gates/core.go` (`EF9402A4`)

* **Covers**: `R-R14-AUTOPREFLIGHT` (`EF9402A4` `R14`, `R9`, `D5` gates layer)
* **Dependencies**: `U8` (`237.008-T`)
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/gates/core.go`
  - `internal/gates/gates_test.go`
* **Behavioral RED Helper Stub (`internal/gates/core.go`) & RED Roster Test (`internal/gates/gates_test.go`)**:
  - Export `var EvaluateLineEndingPreflightFunc = EvaluateLineEndingPreflight`, `DiscoverChangedFilesStrict(workspace string, stagedOnly bool, baseRef string) ([]string, error)`, `DiscoverChangedFilesSinceBase(workspace, baseRef string) ([]string, error)`, and `RunLineEndingPreflightGateCheck(workspace string, targetPaths []string) (GateResult, bool)` in `internal/gates/core.go` (stubbed in RED) and add RED roster test `TestRunAllGates_AbortsBeforeExpensiveGatesOnLineEndingPreflightFailureAndCLIBaseFlag` (marker `237.010-T:TestRunAllGates_AbortsBeforeExpensiveGatesOnLineEndingPreflightFailureAndCLIBaseFlag`) in `internal/gates/gates_test.go`.
  - In GREEN:
    * `DiscoverChangedFilesSinceBase(workspace, baseRef string) ([]string, error)` and `DiscoverChangedFilesStrict(workspace string, stagedOnly bool, baseRef string) ([]string, error)`:
      - When `baseRef != ""`: validates `baseRef` with a revision-safe validator (rejecting empty, whitespace/control chars, `IsOptionLike(baseRef)`, and `strings.Contains(baseRef, ":")` while preserving revision forms such as `HEAD`, `HEAD~1`, `HEAD^`, `origin/main`, branch names, tags, and commit SHAs via `git rev-parse --verify --quiet <baseRef>^{commit}`) and runs `git -c core.quotepath=false --no-optional-locks diff --name-only -z <baseRef> --`.
      - When `baseRef == "" && stagedOnly`: runs `git -c core.quotepath=false --no-optional-locks diff --cached --name-only -z --`.
      - When `baseRef == "" && !stagedOnly`: runs NUL-delimited `git -c core.quotepath=false --no-optional-locks status --porcelain=v1 -z --untracked-files=all --no-renames` (parsing each `XY path\x00` entry so staged-only, unstaged, and individual untracked files — including filenames with spaces/quotes/Unicode — are all discovered).
      - Validates that every returned path is a clean local workspace-relative path (failing closed with a non-nil error if the Git command fails or any path is invalid/escapes `workspace`), and returns the sorted slice.
    * `RunLineEndingPreflightGateCheck(workspace string, targetPaths []string) (GateResult, bool)`:
      - If `len(targetPaths) == 0`, returns `GateResult{}, false`. Validates that every path in `targetPaths` is a clean, local, workspace-relative path (if any path is empty, absolute, contains `..`, or contains `:`, returns a failing `GateResult{Name: "line-endings-preflight", CheckType: "format", Command: "gsd gate line-endings", Passed: false, Required: true, ExitCode: 1, FailureReason: "LINE_ENDING_PREFLIGHT_FAILED: invalid target path"}` and `true`).
      - Calls `report, err := EvaluateLineEndingPreflightFunc(workspace, validPaths)`.
      - If `err != nil` or `report.CRLFCount > 0 || report.LoneCRCount > 0 || report.MixedNewlineCount > 0 || report.BOMCount > 0 || report.MissingEOFNewlineCount > 0 || len(report.Files) > 0`, constructs a failing `GateResult{Name: "line-endings-preflight", CheckType: "format", Command: "gsd gate line-endings", Passed: false, Skipped: false, Required: true, ExitCode: 1, DurationMs: float64(report.ElapsedMS), Stdout: <report JSON>, FailureReason: "LINE_ENDING_PREFLIGHT_FAILED: ..."}` and returns `res, true`.
      - When the preflight passes cleanly (`0` findings), returns `GateResult{Name: "line-endings-preflight", CheckType: "format", Command: "gsd gate line-endings", Passed: true, Required: true, ExitCode: 0, DurationMs: float64(report.ElapsedMS)}, true`.
    * In `RunAllGates(config GateConfig, workspace string, changedFiles []string, checkTypes []string, stopOnFirstFailure bool)` (`internal/gates/core.go:572`):
      - Before iterating over `config.Checks`, when `len(config.Checks) > 0 && len(changedFiles) > 0` and `(len(checkTypes) == 0 || typeSet["format"] || typeSet["build"] || typeSet["test"] || typeSet["lint"] || typeSet["typecheck"])` and (`_, err := os.Stat(filepath.Join(workspace, ".git")); err == nil` or `EvaluateLineEndingPreflightFunc != nil && reflect.ValueOf(EvaluateLineEndingPreflightFunc).Pointer() != reflect.ValueOf(EvaluateLineEndingPreflight).Pointer()`):
        * Invoke `preRes, ran := RunLineEndingPreflightGateCheck(workspace, changedFiles)`.
        * If `ran && !preRes.Passed`: return `false, []GateResult{preRes}` immediately **without spawning any subprocess in `config.Checks`** (`R14` / `R9`: `"Gate scheduler aborts before test compilation when any preflight fails"`).
  - Unit tests in `internal/gates/gates_test.go` (`package gates`, without importing `internal/cli`) verify:
    1. When `changedFiles` contains a file with `CRLF`, `lone_cr`, `BOM`, or `missing_eof_newline` (including staged-only and untracked files discovered in no-base mode), `RunAllGates` fails immediately with `Name == "line-endings-preflight"` and `FailureReason` containing `LINE_ENDING_PREFLIGHT_FAILED`, and `RunSubprocessGateFunc` is called **`0` times** (aborting before expensive `build`/`test` gates);
    2. When `changedFiles` are clean `LF` files, `RunAllGates` proceeds to run `config.Checks` normally and returns `len(config.Checks)` results;
    3. `DiscoverChangedFilesStrict` and `DiscoverChangedFilesSinceBase` accept revision forms (`HEAD`, `HEAD~1`, `HEAD^`, `origin/main`, branch names, and commit SHAs), preserve quoted/space/Unicode, staged-only, and individual untracked filenames, and return non-nil errors on invalid or unknown `--base` refs (`--upload-pack=evil`, `main:evil`, `nonexistent-ref-deadbeef`).

### Unit 11 (`237.011-T`): `R14` CLI Wiring for `gsd gate check` (Optional `--base`, `DiscoverChangedFilesStrict`) & `gsd gate line-endings --base <ref>` in `internal/cli/cli.go` (`EF9402A4`)

* **Covers**: `R-R14-AUTOPREFLIGHT` (`EF9402A4` `R14`, `R9`, `D5` CLI layer)
* **Dependencies**: `U10` (`237.010-T`)
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/cli/cli.go`
  - `internal/cli/cli_test.go`
* **Behavioral RED Helper Stub (`internal/cli/cli.go`) & RED Roster Test (`internal/cli/cli_test.go`)**:
  - Add RED roster test `TestGateCheckAndLineEndingsCLI_OptionalBaseStrictDiscoveryAndInvalidBase` (marker `237.011-T:TestGateCheckAndLineEndingsCLI_OptionalBaseStrictDiscoveryAndInvalidBase`) in `internal/cli/cli_test.go` (`package cli_test`, where `cli.Run` is tested directly without any `gates -> cli` import cycle).
  - In GREEN (`internal/cli/cli.go`):
    * In `runGateCheck` (`internal/cli/cli.go:945–1022`): make `--base` optional (removing the unconditional `if baseRef == ""` rejection at `cli.go:997–1000` while rejecting an explicit empty `--base ""` / `--base=` or duplicate `--base` with exit `2`), and call `changed, dErr := gates.DiscoverChangedFilesStrict(workspace, false, baseRef)` **before** the `if len(cfg.Checks) == 0` early return (`cli.go:1012–1019`); if `dErr != nil`, write `dErr` to `stderr` and return exit `2` (stopping before the empty-checks return and before `RunAllGates` so an unknown/invalid `--base` never silently exits `0` or skips preflight, and no-base status mode + quoted filenames are preserved in preflight scope).
    * In `runGateLineEndings(args []string, stdout, stderr io.Writer) int` (`internal/cli/cli.go:872`, and `GateUsage` at `internal/cli/cli.go:97`):
      - Add `--base <ref>` and `--base=<ref>` support:
        * Reject missing, empty, or duplicate `--base` flags with exit `2`.
        * When `baseRef != ""` is provided, call `changed, err := gates.DiscoverChangedFilesSinceBase(workspace, baseRef)`; if `err != nil`, write the error to `stderr` and return exit `2` (fail closed); if `len(changed) == 0 && len(paths) == 0`, emit a clean empty `gates.LineEndingPreflightReport{Files: []gates.LineEndingFinding{}}` (in `--json` or text mode) and return `0`; otherwise append `changed` to `paths` and evaluate `gates.EvaluateLineEndingPreflight(workspace, paths)`.
  - Unit tests in `internal/cli/cli_test.go` verify via `cli.Run`:
    1. `gsd gate check` (in both optional no-base status mode — including staged-only, untracked, and quoted/space/Unicode filenames — and `--base <ref>` mode supporting revision forms such as `HEAD`, `HEAD~1`, `HEAD^`, and branch names) and `gsd gate line-endings --base <ref>` exit `0` on clean changes and `1` on offending changed files;
    2. Both commands exit `2` on invalid, empty (`--base ""`), duplicate, or unknown `--base` refs (`--upload-pack=evil`, `main:evil`, `nonexistent-ref-deadbeef`) — including when `len(cfg.Checks) == 0` in `gsd gate check --base`.

---

## 3. P-006 Plan Hardening & Strict-Safety Risk Classification

Because this plan touches `internal/ops` lock/atomic-write primitives, `internal/checkpoint/finalize.go`, `internal/shipmentclose`, `internal/bundle`, `internal/docsonlycheck`, `internal/detectors/par`, `internal/verifyworkspace`, `internal/gates/core.go`, and `internal/cli/cli.go`, `requires_plan_hardening: "yes"` applies under P-006.

### 3.1 Edge-Case & Failure-Mode Hardening Matrix

| Risk / Failure Mode | Affected Units | Hardening Mitigation Built Into Plan |
|---|---|---|
| **H1 — Preserving script-owned locks (`pid == 0`) & preventing concurrent stale-lock recovery races** | `U1` (`237.001-T`), `U2` (`237.002-T`) | Existing `TestCASWriteWithBackoff_ContentionSucceedsWithinThreeRetries` (`caswrite_test.go:79`) and `TestCASWriteWithBackoff_ExhaustsAfterThreeRetriesFailClosed` (`caswrite_test.go:127`) write `{"owner_digest":"script-owned"}` / `{"owner_digest":"other"}` with no `"pid"` field (`pid == 0`), and a newly opened lock file has `0` bytes briefly before metadata write completes. `TryRecoverStaleSharedFileLock` requires `meta.OwnerDigest != "" && meta.PID > 0 && !IsProcessAlive(meta.PID)` inside a companion `.<base>.lock.recover` gate and `os.SameFile` pre/post-read verification, so script-owned locks (`pid == 0`), partially written locks, and live locks are never removed and two contenders never unlink each other's newly created lock. |
| **H2 — Preserving `VerifyWorkspaceMap` compatibility for existing unit tests with empty temp `gsdHome` directories** | `U4` (`237.004-T`), `U7` (`237.007-T`) | In `internal/bundle/bundle.go:614–639`, `bundle.Open(dir)` on a valid existing directory (without a broken `.gsd/runtime-manifest.json` or corrupt `.zip`) returns `(&Bundle{sourcePath: abs, isZip: false}, nil)`. Surfacing `bErr != nil` in `VerifyWorkspaceMap` as `invalid-gsd-home-bundle` catches missing `gsdHome` paths, corrupt/symlinked `.zip` bundles, and broken `.gsd/runtime-manifest.json` archives while keeping all existing temp-dir `VerifyWorkspaceMap` tests passing. |
| **H3 — `RunAllGates` backward compatibility on non-Git temp directories and clean workspaces** | `U10` (`237.010-T`), `U11` (`237.011-T`) | `RunAllGates` runs `RunLineEndingPreflightGateCheck(workspace, changedFiles)` only when `len(config.Checks) > 0 && len(changedFiles) > 0` and `workspace` has a `.git` entry (or `EvaluateLineEndingPreflightFunc` is injected by test), and only prepends `preRes` / aborts early when `!preRes.Passed`, preserving exact `len(results) == len(config.Checks)` on clean workspaces and non-Git temp directories. |
| **H4 — Historical archive/checkpoint/reconcile byte preservation (`R11`/`R15`)** | `U8` (`237.008-T`), `U9` (`237.009-T`) | Expanding `isUnmanagedSlashPath` to cover `.backlogit/archive/`, `.backlog/archive/`, `.backlogit/checkpoints/`, `.backlog/checkpoints/`, `checkpoints/`, `.backlogit/reconcile/`, `.backlog/reconcile/`, `docs/archive/`, and `internal/ops/testdata/checkpoints/` guarantees `0` byte mutations on historical records and `stdout.raw`/`stderr.raw` streams (`R11`/`R15`). |

### 3.2 Strict-Safety `ProposedAction` Classification

| ProposedAction | Targets | Change Kind | ActionRisk | Approval Required | ActionResult | Rollback |
|---|---|---|---|---|---|---|
| Stage & implement `237-F` / `244-S` (`U1`–`U11`) | `internal/ops/*`, `internal/checkpoint/*`, `internal/shipmentclose/*`, `internal/bundle/*`, `internal/docsonlycheck/*`, `internal/detectors/par/*`, `internal/verifyworkspace/*`, `internal/gates/*`, `internal/cli/*` | Non-destructive local Go edits & unit tests | `moderate` | No (covered by `DARK_MODE_ACTIVE` P-017 scope) | `planned` | `git revert -m 1 <merge_sha>` |

---

## 4. Constitution Check

| Principle | Compliance Mapping |
|---|---|
| **I. Safety-First Go** | All production changes in `U1`–`U11` use explicit error returns wrapped with `%w`, zero `panic` in library flows, and pass `golangci-lint run` and `go vet ./...` on both host and `GOOS=windows`. |
| **II. Test-First Development (NON-NEGOTIABLE)** | Every unit (`U1`–`U11`) declares a behavioral RED helper/test seam and a colocated cross-platform `_test.go` RED roster test verified to fail before GREEN implementation. |
| **III. Workspace Isolation & IV. CLI Containment** | `TryRecoverStaleSharedFileLock`, `ReadAndVerifyPairEvidenceRecord`, `bundle.IsZipPath`/`openZipBundle`, `docsonlycheck` `linkInPath` fail-closed checks, `IsGSDEngineTemplatesRoot`, and `VerifyWorkspaceMap` `invalid-gsd-home-bundle` close the remaining lock-liveness, symlink/reparse leaf, and template-root classification gaps. |
| **V. Structured Observability & IX. Git-Friendly Persistence** | `PowerShellWriteManagedTextScript`, `NormalizeCloseJSONBytes`, and `RunLineEndingPreflightGateCheck` enforce `R11`/`R12`/`R14`/`R15` across Go and PowerShell producers and gate execution. |
| **Task Granularity (2-Hour Rule & Width Isolation)** | 11 tasks (`237.001-T`..`237.011-T`), each `2`–`3` files (`<= 3` files in `## File Budget`), zero file overlap across all 11 tasks (`23` files total), `size: S`, `complexity: low|medium`. |

---

## 5. Verification Gates

| Gate ID | Command | Pass Criterion |
|---|---|---|
| `V1` | `go build -o .\.bin\gsd.exe ./cmd/gsd && go test -count=1 ./cmd/... ./internal/...` | Exit `0`, all packages pass |
| `V2` | `go vet ./...` and `GOOS=windows go vet ./...` | Exit `0`, `0` warnings |
| `V3` | `GOTOOLCHAIN=go1.27.0 golangci-lint run` and `GOOS=windows GOTOOLCHAIN=go1.27.0 golangci-lint run` | `0 issues.` on both host and Windows |
| `V4` | `.\.bin\gsd.exe verify-workspace --workspace . --json` | `0` blockers, `0` warnings, `unresolved: []` |
| `V5` | `.\.bin\gsd.exe gate pre-review --base main --json` | Exit `0`, `total_findings: 0` across `ART-01`, `ART-02`, `PAR-01`, `DOC-01` |
| `V6` | `.\.bin\gsd.exe gate line-endings --base main --json` | Exit `0`, `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `missing_eof_newline_count: 0` |
| `V7` | `npx --yes markdownlint-cli2` across all modified `.md` files | `0` issues |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-plan-review.md`.
