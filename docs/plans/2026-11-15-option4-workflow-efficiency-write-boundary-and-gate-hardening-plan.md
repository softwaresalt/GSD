---
title: "Wave 2 (Option 4) Implementation Plan: Workflow Efficiency Write-Boundary Producer Contract (EF9402A4 R12/R14/R5) and Gate, Checkpoint & Review-Recorder Hardening"
description: "Implementation plan for Feature 235-F / Shipment 242-S harvesting Wave 2 (Option 4) of EF9402A4 (R12, R14, R5) and gate/checkpoint/review-recorder security hardening (08ED26C7, DDB1E557, D0D3CA90, 3097EAF1 baseRef, 712B7D3C, 587D82C1, 1211C319, 9749EC1C) into 10 width-isolated tasks (<=3 files per task, zero inter-task file overlap, size: S)."
doc_type: guide
source: docs/plans/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan.md
date: "2026-11-15"
plan_id: "option4-workflow-efficiency-write-boundary-and-gate-hardening"
artifact_version: 2
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "approved"
requires_plan_hardening: "yes"
feature_id: "235-F"
shipment_id: "242-S"
stash_entries:
  - "EF9402A4"
  - "08ED26C7"
  - "DDB1E557"
  - "D0D3CA90"
  - "712B7D3C"
  - "587D82C1"
  - "1211C319"
  - "9749EC1C"
compound_refs:
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/2026-10-28-review-authority-admission-pitfalls.md"
  - "docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md"
  - "docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from Wave 2 (Option 4) stash entries and deliberation docs/decisions/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-deliberation.md"
  - "review attempt 1: FAIL (plan revision 1) -> docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md"
  - "revised to revision 2 addressing multi-persona + rubber-duck pass 1 findings: preserved TestReviewGateNonCompletedBodyPermissionLookup and TestGraphQLPaginationPage2* compatibility in U9 VerifySameHeadReviewStateFreshness and page-0 GraphQL re-check; normalized p.artifactBody, p.manifestNew, and p.planNew inside prepareRecording before constructing reviewIntent while keeping restoreManifest byte-exact on AtomicWriteFile in U6; added state_fingerprint to FormatReviewReportJSON in U9; evaluated ManagedTextUnmanaged before UTF-8/NUL checks in U1 and added lone CR detection in U2; and returned fdStat + ErrReadContainedOversized in U4 so ReadReviewManifest preserves QuarantineOversized in U6"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md"
review_manifest: docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md
---

# Implementation Plan: Workflow Efficiency Write-Boundary Producer Contract (`EF9402A4` `R12`/`R14`/`R5`) and Gate, Checkpoint & Review-Recorder Hardening (`235-F` / `242-S`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `235-F` (Shipment `242-S`, blocked by `241-S`), delivering Wave 2 (Option 4) of `EF9402A4` (`R12`, `R14`, `R5`) together with the gate, checkpoint, and review-recorder security hardening items deliberated in `docs/decisions/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-deliberation.md`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-R12-PRODUCER` | `EF9402A4` (`R12`, `D1`) | Provide `ManagedTextClass` (`managed-lf`, `managed-crlf-exception`, `unmanaged`, `binary-raw`), `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass`, `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte`, and `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` in `internal/ops/atomicwrite.go` + `internal/ops/atomicwrite_test.go`, preserving `NormalizeManagedTextBytes` / `AtomicWriteNormalizedText` compatibility for partial buffers and wiring `writeWorktreeBaseline` (`internal/gates/worktree.go`) and forward writes in `RecordReviewResult` / `RecoverReviewRecording` (`internal/ops/reviewrecord.go`, with pre-intent normalization in `prepareRecording`) through `AtomicWriteManagedText`. | `U1` (`235.001-T`), `U3` (`235.003-T`), `U6` (`235.006-T`) |
| `R-R14-PREFLIGHT` | `EF9402A4` (`R11`, `R14`, `D2`) | Extend `internal/gates/line_endings.go` + `internal/gates/line_endings_test.go` + `internal/cli/cli.go` with `ClassifyManagedTextPath(relPath string, sample []byte) ops.ManagedTextClass`, `LineEndingFinding.Class`, `LineEndingPreflightReport.ElapsedMS`, and `LineEndingPreflightReport.ScannedCount`, verifying `.bat`/`.cmd` `managed-crlf-exception` handling (BOM still rejected, `CRLF` permitted), `0` byte mutations on `unmanaged`/`binary-raw` fixtures, and `elapsed_ms` reporting on `gsd gate line-endings`. | `U2` (`235.002-T`) |
| `R-R5-PARTITION` | `EF9402A4` (`R5`, `D3`) | Export `PartitionLeafBaselineState(pre *LeafDispatchSnapshot, callerOperationalPaths []string) (preservedTracked, preservedUntracked, callerOperational []string)` in `internal/gates/leaf_diff.go` and prove in `internal/gates/leaf_diff_test.go` that (1) a workspace seeded with `15` tracked modified and `59` untracked preserved baseline artifacts plus caller claim/hook/checkpoint writes passes read-only and scoped-write leaves with `0` false attributions and `100%` detection of `+1` unauthorized modified, deleted, staged, or untracked file, and (2) in the `211.015-T` counterexample any `+1`-byte leaf mutation to a caller-touched path after `CaptureLeafDispatchSnapshot` fails closed (`RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`). | `U3` (`235.003-T`) |
| `R-SINGLELINK-OPS` | `08ED26C7`, `DDB1E557` (`D4`) | Export `InspectRegularSingleLinkFile(f *os.File) error` and `ReadContainedReviewFile(absPath string, maxBytes int64) ([]byte, os.FileInfo, error)` across `internal/ops/reviewlock_windows.go` and `internal/ops/reviewlock_unix.go` (opening with `FILE_FLAG_OPEN_REPARSE_POINT` on Windows and `syscall.O_NOFOLLOW` on Unix, verifying `nlink == 1` and post-open `os.Lstat` + `os.SameFile`, and reading directly from `f` via `io.ReadAll(io.LimitReader(f, maxBytes+1))`), tested in `internal/ops/containment_test.go`. | `U4` (`235.004-T`) |
| `R-AUDIT-HARDLINK` | `08ED26C7` (`D4`) | Export `VerifyAuditFileSingleLink(f *os.File) error` in `internal/gates/force_audit.go` and call it inside `appendAuditJSONL` before reading tail or appending JSONL so multiply hard-linked audit files (`nlink > 1`) fail closed on both `.gsd/gates/copilot-review-force.jsonl` and `.gsd/gates/pipeline-topology-force.jsonl`, with an outside-workspace hard-link regression test in `internal/gates/force_audit_test.go`. | `U5` (`235.005-T`) |
| `R-RECORDER-READS` | `DDB1E557` (`D4`) | Route `ReadReviewManifest` (`internal/ops/reviewvalidate.go`), `prepareRecording`, `RecoverReviewRecording`, and `recordInPlaceReviewResult` (`internal/ops/reviewrecord.go`), `readBounded` (`internal/ops/reviewconsumers.go`), and `ReadAllowedArtifactBodyFile` / `ReviewRecordResultSpec` (`internal/ops/reviewops.go`) through `ReadContainedReviewFile` so hard-link aliases (`nlink > 1`) and symlink swaps are rejected (`QuarantineReadError` / `ErrPathEscape` / `PATH_REJECTED`). | `U6` (`235.006-T`), `U7` (`235.007-T`) |
| `R-CKPT-FINALIZE` | `D0D3CA90`, `3097EAF1` (`D5`) | Export `VerifyCheckpointUnchangedBeforeResolve(workspace, filename, callerRole, expectedSHA256 string) (CheckpointRecord, error)` in `internal/checkpoint/finalize.go` and call it under `.gsd/runtime/checkpoint-finalize.lock` immediately before `backlogit checkpoint resolve` in `AutoFinalizeCheckpointWithCAS`; validate `baseRef` via `gates.ValidateBranchShortName(baseRef)`, `!gates.IsOptionLike(baseRef)`, and `!strings.Contains(baseRef, ":")` in `VerifyCheckpointTerminalCondition` Case (b). | `U8` (`235.008-T`) |
| `R-COPILOT-FRESH` | `712B7D3C`, `587D82C1`, `1211C319`, `9749EC1C` (`D6`) | Export `VerifySameHeadReviewStateFreshness(head string, copilotRequested bool, reviews, comments []map[string]any) (currentHeadReviewed, pendingOnSameHead bool, stateFingerprint string)` in `internal/gates/copilot_review.go` (blocking `PENDING` or trailing `DISMISSED` reviews on `headRefOid` as `WAITING_FOR_REVIEW` and computing a deterministic `state_fingerprint`), extend `RunGhGraphQLReviewCheckContext` post-pagination re-verification to detect mid-pagination review/thread changes, and reconcile `docs/copilot-review-gate.md` (`1211C319`, `712B7D3C`, `587D82C1`, `9749EC1C`). | `U9` (`235.009-T`), `U10` (`235.010-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, has **zero file overlap** with any other unit in `235.001-T`..`235.010-T`, obeys P-004 surface declarations (**`9` `harness-surface:harness-architect` tasks**: `235.001-T`..`235.009-T` covering every task that modifies production `.go` code; **`1` `harness-surface:none` task**: `235.010-T`, which is a P-002 docs-only route candidate touching only `docs/copilot-review-gate.md` with zero production `.go` files), and fits well within the 2-hour rule (`size: S` across all `10` tasks `235.001-T`..`235.010-T`, `unsized: 0`, `histogram: {"S": 10}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

### Unit 1 (`235.001-T`): Canonical Managed-Text Classification & Write-Boundary Producer Contract (`EF9402A4` `R12`)

* **Covers**: `R-R12-PRODUCER` (`EF9402A4` `R12`, `D1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/atomicwrite.go`
  - `internal/ops/atomicwrite_test.go`
* **Behavioral RED Helper Stub (`internal/ops/atomicwrite.go`) & RED Roster Test (`internal/ops/atomicwrite_test.go`)**:
  - Export `type ManagedTextClass string` with constants `ManagedTextLF = "managed-lf"`, `ManagedTextCRLFException = "managed-crlf-exception"`, `ManagedTextUnmanaged = "unmanaged"`, and `ManagedTextBinaryRaw = "binary-raw"`.
  - Export `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass`, `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte`, and `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` (stubbed in RED to return empty/unmodified values so `TestNormalizeManagedTextBytesForPath_R12Contract` and `TestAtomicWriteManagedText_ProducerBoundary` in `internal/ops/atomicwrite_test.go` fail on assertions).
  - In GREEN:
    * `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass` classifies:
      - `ManagedTextUnmanaged` FIRST: `.patch`, `.raw`, `.golden`, or slash-normalized paths containing `archive/checkpoints/`, so `.raw` and `.golden` fixtures classify as `ManagedTextUnmanaged` before any UTF-8/NUL check.
      - `ManagedTextBinaryRaw`: binary extensions (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.ico`, `.pdf`, `.zip`, `.gz`, `.exe`, `.dll`, `.so`, `.a`, `.o`, `.wasm`, `.woff`, `.woff2`, `.ttf`, `.bin`, `.dat`, `.db`, `.sqlite`, `.sqlite3`) or non-empty `sample` where `!utf8.Valid(sample)` or `bytes.IndexByte(sample, 0) >= 0`.
      - `ManagedTextCRLFException`: `.bat` or `.cmd`.
      - `ManagedTextLF`: all other paths.
    * `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte`:
      - Returns `data` untouched for `ManagedTextBinaryRaw` and `ManagedTextUnmanaged`.
      - For `ManagedTextCRLFException`: strips UTF-8 BOM (`0xEFBBBF`), normalizes `\r\n` and `\r` to `\n`, converts `\n` to `\r\n`, and appends `\r\n` if `len(out) > 0 && !bytes.HasSuffix(out, []byte("\r\n"))`.
      - For `ManagedTextLF`: strips UTF-8 BOM (`0xEFBBBF`), normalizes `\r\n` and `\r` to `\n`, and appends `\n` if `len(out) > 0 && out[len(out)-1] != '\n'`.
    * `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` normalizes `data` via `NormalizeManagedTextBytesForPath(path, data)` and writes via `atomicWriteFuncChecked`.
    * Keep `NormalizeManagedTextBytes` and `AtomicWriteNormalizedText` unchanged for existing partial-buffer callers in `caswrite_test.go`.

### Unit 2 (`235.002-T`): Fast Non-Mutating Line-Ending Preflight with Path Classification & `elapsed_ms` (`EF9402A4` `R11`/`R14`)

* **Covers**: `R-R14-PREFLIGHT` (`EF9402A4` `R11`, `R14`, `D2`)
* **Dependencies**: `235.001-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/gates/line_endings.go`
  - `internal/gates/line_endings_test.go`
  - `internal/cli/cli.go`
* **Behavioral RED Helper Stub (`internal/gates/line_endings.go`) & RED Roster Test (`internal/gates/line_endings_test.go`)**:
  - Export `ClassifyManagedTextPath(relPath string, sample []byte) ops.ManagedTextClass` in `internal/gates/line_endings.go` (alongside re-exported constants `ManagedTextLF`, `ManagedTextCRLFException`, `ManagedTextUnmanaged`, `ManagedTextBinaryRaw`), add `Class ops.ManagedTextClass` (`json:"class,omitempty"`) to `LineEndingFinding`, and add `ElapsedMS int64` (`json:"elapsed_ms"`) and `ScannedCount int` (`json:"scanned_count"`) to `LineEndingPreflightReport`.
  - In RED, `ClassifyManagedTextPath` returns `""` and `ElapsedMS` / `ScannedCount` / `Class` remain zero, causing `TestClassifyManagedTextPath_R11ClassesAndZeroMutation` and `TestEvaluateLineEndingPreflight_R14ElapsedMSAndBatCmdException` in `internal/gates/line_endings_test.go` to fail.
  - In GREEN:
    * `ClassifyManagedTextPath` delegates to `ops.ClassifyManagedTextForPath(relPath, sample)`.
    * `EvaluateLineEndingPreflight` records `start := time.Now()`, sets `report.ElapsedMS = time.Since(start).Milliseconds()` and `report.ScannedCount = len(selected)`, sets `r.finding.Class = class`, skips `ManagedTextBinaryRaw` and `ManagedTextUnmanaged` with `0` byte mutations, enforces `Expected = "UTF-8 without BOM; CRLF permitted"` for `ManagedTextCRLFException` (`.bat`/`.cmd` — rejecting UTF-8 BOM while permitting `CRLF`), and detects UTF-8 BOM, `CRLF` (`\r\n`), lone `CR` (`\r` not followed by `\n`), and mixed `LF`/`CRLF` on `ManagedTextLF`.
    * `runGateLineEndings` in `internal/cli/cli.go` emits `report` (including `elapsed_ms` and `scanned_count`) in `--json` mode and preserves `CRLF: %d; mixed: %d; BOM: %d` in text mode.

### Unit 3 (`235.003-T`): Owned Execution State & Baseline Partitioning (`15` Tracked + `59` Untracked & `211.015-T` Counterexample) (`EF9402A4` `R5`)

* **Covers**: `R-R5-PARTITION`, `R-R12-PRODUCER` (`EF9402A4` `R5`, `R12`, `D3`)
* **Dependencies**: `235.001-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/gates/leaf_diff.go`
  - `internal/gates/leaf_diff_test.go`
  - `internal/gates/worktree.go`
* **Behavioral RED Helper Stub (`internal/gates/leaf_diff.go`) & RED Roster Test (`internal/gates/leaf_diff_test.go`)**:
  - Export `PartitionLeafBaselineState(pre *LeafDispatchSnapshot, callerOperationalPaths []string) (preservedTracked, preservedUntracked, callerOperational []string)` in `internal/gates/leaf_diff.go` (stubbed in RED to return `nil, nil, nil` so `TestLeafDiff_R5Preserved15Tracked59UntrackedAnd211015TCounterexample` in `internal/gates/leaf_diff_test.go` fails).
  - In GREEN:
    * `PartitionLeafBaselineState` classifies every dirty/untracked/ignored entry in `pre.Paths` (`StatusCode != ""`) into sorted `callerOperational` (paths under `.backlogit/queue/`, `.backlogit/hooks_queue.jsonl`, `.backlogit/logs/`, `.backlogit/checkpoints/`, `.backlog/queue/`, `.backlog/hooks_queue.jsonl`, `.backlog/logs/`, `.backlog/checkpoints/`, or matching `callerOperationalPaths`), `preservedUntracked` (`StatusCode == "??"` or `StatusCode == "!!"` outside `callerOperational`), and `preservedTracked` (dirty/staged tracked files with `StatusCode != ""` outside `callerOperational` and `preservedUntracked`).
    * Wire `writeWorktreeBaseline` in `internal/gates/worktree.go` to write `.gsd/worktree-baseline.json` via `ops.AtomicWriteManagedText(full, raw, 0o644)` (`R12`).
    * Verify in `TestLeafDiff_R5Preserved15Tracked59UntrackedAnd211015TCounterexample` that:
      1. A workspace seeded with `15` tracked modified and `59` untracked preserved baseline files plus caller claim/hook/checkpoint writes (`.backlogit/queue/211.015-T.md`, `.backlogit/hooks_queue.jsonl`, `.backlogit/checkpoints/cp.json`) yields `15` `preservedTracked`, `59` `preservedUntracked`, and `3` `callerOperational`, passes read-only and scoped-write leaves with `0` false attributions, and detects `100%` of `+1` unauthorized modified, deleted, staged, or untracked files.
      2. In the `211.015-T` counterexample, a leaf that modifies even `1` byte of `.backlogit/queue/211.015-T.md` or `.backlogit/hooks_queue.jsonl` after `CaptureLeafDispatchSnapshot` fails closed with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`.

### Unit 4 (`235.004-T`): Cross-Platform No-Follow Single-Link File Handle Primitives (`InspectRegularSingleLinkFile` & `ReadContainedReviewFile`) (`08ED26C7`, `DDB1E557`)

* **Covers**: `R-SINGLELINK-OPS` (`08ED26C7`, `DDB1E557`, `D4`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/reviewlock_unix.go`
  - `internal/ops/containment_test.go`
* **Behavioral RED Helper Stub (`internal/ops/reviewlock_windows.go`, `internal/ops/reviewlock_unix.go`) & RED Roster Test (`internal/ops/containment_test.go`)**:
  - Export `InspectRegularSingleLinkFile(f *os.File) error` and `ReadContainedReviewFile(absPath string, maxBytes int64) ([]byte, os.FileInfo, error)` in `internal/ops/reviewlock_windows.go` and `internal/ops/reviewlock_unix.go` (stubbed in RED to return `errors.New("not implemented")` so `TestInspectRegularSingleLinkFileAndReadContainedReviewFile_RejectsHardLinksAndSymlinks` in `internal/ops/containment_test.go` fails).
  - In GREEN:
    * `InspectRegularSingleLinkFile(f *os.File) error` delegates to `inspectRegularSingleLinkFile(f)` (verifying on Windows via `syscall.GetFileInformationByHandle` that `FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) == 0` and `NumberOfLinks == 1`, and on Unix via `f.Stat()` that `fdStat.Mode().IsRegular()` and `!multiplyLinked(fdStat)`, wrapping `ErrPathEscape` on failure).
    * `ReadContainedReviewFile(absPath string, maxBytes int64) ([]byte, os.FileInfo, error)`:
      1. Inspects `os.Lstat(absPath)`: returns `fs.ErrNotExist` as-is when absent; rejects symlinks, reparse points, and non-regular files with an error wrapping `ErrPathEscape`.
      2. Opens `absPath` read-only without following leaf symlinks/reparse points: on Windows via `syscall.CreateFile` (`GENERIC_READ`, `FILE_SHARE_READ|FILE_SHARE_WRITE|FILE_SHARE_DELETE`, `OPEN_EXISTING`, `FILE_ATTRIBUTE_NORMAL|fileFlagOpenReparsePoint`); on Unix via `os.OpenFile(absPath, os.O_RDONLY|syscall.O_NOFOLLOW, 0)` (mapping `ELOOP`/`EMLINK` to `ErrPathEscape`).
      3. Verifies `InspectRegularSingleLinkFile(f)` on the open handle (rejecting `nlink > 1` hard links and reparse points with `ErrPathEscape`).
      4. Verifies `fdStat, err := f.Stat()` and `postStat, err := os.Lstat(absPath)` satisfy `postStat.Mode().IsRegular() && postStat.Mode()&os.ModeSymlink == 0 && os.SameFile(fdStat, postStat)` (rejecting path-replacement races with `ErrPathEscape`).
      5. Enforces `maxBytes > 0` (defaulting `<= 0` to `maxConsumerFileBytes`), checks `fdStat.Size() > maxBytes` (returning `nil, fdStat, fmt.Errorf("%w: file exceeds %d bytes", ErrReadContainedOversized, maxBytes)` where `ErrReadContainedOversized` is an exported sentinel error in `internal/ops`), reads from the verified handle `f` via `io.ReadAll(io.LimitReader(f, maxBytes+1))`, and returns `nil, fdStat, fmt.Errorf("%w: file exceeds %d bytes", ErrReadContainedOversized, maxBytes)` if `int64(len(data)) > maxBytes`.

### Unit 5 (`235.005-T`): Gate Force-Audit Writer Hard-Link Leaf Refusal (`nlink > 1`) (`08ED26C7`)

* **Covers**: `R-AUDIT-HARDLINK` (`08ED26C7`, `D4`)
* **Dependencies**: `235.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/gates/force_audit.go`
  - `internal/gates/force_audit_test.go`
* **Behavioral RED Helper Stub (`internal/gates/force_audit.go`) & RED Roster Test (`internal/gates/force_audit_test.go`)**:
  - Export `VerifyAuditFileSingleLink(f *os.File) error` in `internal/gates/force_audit.go` (stubbed in RED to return `nil` without calling `ops.InspectRegularSingleLinkFile`, so `TestAppendForceAudit_RejectsHardLinkedAuditFileOutsideWorkspace` in `internal/gates/force_audit_test.go` fails when a hard link is planted at `.gsd/gates/copilot-review-force.jsonl` and `.gsd/gates/pipeline-topology-force.jsonl`).
  - In GREEN:
    * `VerifyAuditFileSingleLink(f *os.File) error` calls `ops.InspectRegularSingleLinkFile(f)` and wraps any error as `fmt.Errorf("force audit: audit file is multiply linked or not a single-link regular file: %w", err)`.
    * `appendAuditJSONL` calls `VerifyAuditFileSingleLink(f)` immediately after verifying `os.SameFile(info, leafInfo)` and before reading the tail or writing any bytes, closing `f` and returning the error if `nlink > 1`.
    * `TestAppendForceAudit_RejectsHardLinkedAuditFileOutsideWorkspace` in `internal/gates/force_audit_test.go` creates an outside-workspace file `outside/target.jsonl`, plants a hard link (`os.Link`) at `.gsd/gates/copilot-review-force.jsonl` and `.gsd/gates/pipeline-topology-force.jsonl`, asserts both `AppendCopilotReviewForceAudit` and `AppendForceAudit` fail closed, and verifies `outside/target.jsonl` remains byte-for-byte unmodified.

### Unit 6 (`235.006-T`): Handle-Bound Single-Link Review Manifest & Recorder Reads + `R12` Producer Wiring (`DDB1E557`, `EF9402A4` `R12`)

* **Covers**: `R-RECORDER-READS`, `R-R12-PRODUCER` (`DDB1E557`, `EF9402A4` `R12`, `D1`, `D4`)
* **Dependencies**: `235.001-T`, `235.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewrecord.go`
  - `internal/ops/reviewvalidate.go`
  - `internal/ops/reviewrecord_test.go`
* **Behavioral RED Helper Stub (`internal/ops/reviewrecord.go`) & RED Roster Test (`internal/ops/reviewrecord_test.go`)**:
  - Export `ReadContainedReviewSurface(absPath string, maxBytes int64) ([]byte, os.FileInfo, error)` in `internal/ops/reviewrecord.go` (stubbed in RED to call `os.Stat` + `os.ReadFile` without `ReadContainedReviewFile`, so `TestRecordReviewResultAndReadReviewManifest_RejectHardLinkedSurfaces` in `internal/ops/reviewrecord_test.go` fails when plan, manifest, or intent files are hard-linked `nlink > 1`).
  - In GREEN:
    * `ReadContainedReviewSurface(absPath string, maxBytes int64) ([]byte, os.FileInfo, error)` delegates to `ReadContainedReviewFile(absPath, maxBytes)`.
    * In `internal/ops/reviewvalidate.go` (`ReadReviewManifest`): replace `os.Stat(abs)` + `os.ReadFile(abs)` with `ReadContainedReviewSurface(abs, maxManifestBytes)`, mapping `errors.Is(err, fs.ErrNotExist)` to `ReviewManifestResult{Absent: true}`, `errors.Is(err, ErrReadContainedOversized)` to `QuarantineOversized` (preserving `ByteLen: st.Size()`), and `ErrPathEscape` (including `nlink > 1` hard links) or other errors to `QuarantineReadError`.
    * In `internal/ops/reviewrecord.go`:
      - Route `prepareRecording` (reading `p.planAbs` and `p.manifestAbs`), `RecoverReviewRecording` (reading `intentAbs`, `artifactAbs`, and `planAbs`), and `recordInPlaceReviewResult` (verifying existing `planRel` and `manifestRel` are single-link `nlink == 1` via `ReadContainedReviewSurface`) through `ReadContainedReviewSurface`.
      - Normalize `p.artifactBody = NormalizeManagedTextBytesForPath(artifactRel, r.ArtifactBody)`, `p.manifestNew = NormalizeManagedTextBytesForPath(manifestRel, p.manifestNew)`, and `p.planNew = NormalizeManagedTextBytesForPath(planRel, p.planNew)` inside `prepareRecording` BEFORE computing `ArtifactSHA256: sha256Hex(p.artifactBody)` and `PlanNew: p.planNew` in `reviewIntent`; wire forward writes in `RecordReviewResult` (`p.artifactAbs`, `p.manifestAbs`, `p.planAbs`) and `RecoverReviewRecording` (`planAbs` at line 955) through `AtomicWriteManagedText` (`R12`), while keeping `restoreManifest(p)` on `AtomicWriteFile` so rollback restores `p.manifestOld` byte-for-byte.

### Unit 7 (`235.007-T`): Handle-Bound `artifact_body_file` & `readBounded` Single-Link Verification (`DDB1E557`)

* **Covers**: `R-RECORDER-READS` (`DDB1E557`, `D4`)
* **Dependencies**: `235.004-T`, `235.006-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewops.go`
  - `internal/ops/reviewconsumers.go`
  - `internal/ops/reviewops_test.go`
* **Behavioral RED Helper Stub (`internal/ops/reviewops.go`) & RED Roster Test (`internal/ops/reviewops_test.go`)**:
  - Export `ReadAllowedArtifactBodyFile(root, bodyFile, planPath, manifestPath, artifactPath string) ([]byte, error)` in `internal/ops/reviewops.go` (stubbed in RED to call `resolveBodyFile` + `os.ReadFile` without single-link handle verification, so `TestReviewRecordResult_RejectsHardLinkedArtifactBodyFile` in `internal/ops/reviewops_test.go` fails when `artifact_body_file` is a hard link `nlink > 1` to another file).
  - In GREEN:
    * Update `readBounded(p string) ([]byte, error)` in `internal/ops/reviewconsumers.go` to delegate to `ReadContainedReviewFile(p, maxConsumerFileBytes)` so all bounded reads in `internal/ops` enforce no-follow open, `nlink == 1` single-link verification, post-open `os.Lstat` + `os.SameFile`, and handle-bound `io.LimitReader` reading.
    * `ReadAllowedArtifactBodyFile` resolves `abs` via `resolveBodyFile` and reads its content via `readBounded(abs)`.
    * In `ReviewRecordResultSpec` (`internal/ops/reviewops.go`): call `ReadAllowedArtifactBodyFile`; if `err != nil`, return `reviewRefusal("PATH_REJECTED", "artifact_body_file is not an allowed workspace-contained file")` when `errors.Is(err, ErrPathEscape)` (which includes `nlink > 1` hard links and symlink/reparse leaves) and `reviewRefusal("ARTIFACT_BODY_UNREADABLE", "artifact_body_file could not be read")` otherwise.

### Unit 8 (`235.008-T`): Checkpoint Pre-Resolve Handle-Bound Digest Guard & Case (b) `baseRef` Validation (`D0D3CA90`, `3097EAF1`)

* **Covers**: `R-CKPT-FINALIZE` (`D0D3CA90`, `3097EAF1`, `D5`)
* **Dependencies**: `235.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/checkpoint/finalize.go`
  - `internal/checkpoint/finalize_test.go`
* **Behavioral RED Helper Stub (`internal/checkpoint/finalize.go`) & RED Roster Test (`internal/checkpoint/finalize_test.go`)**:
  - Export `VerifyCheckpointUnchangedBeforeResolve(workspace, filename, callerRole, expectedSHA256 string) (CheckpointRecord, error)` in `internal/checkpoint/finalize.go` (stubbed in RED to return `CheckpointRecord{}, errors.New("not implemented")` so `TestVerifyCheckpointUnchangedBeforeResolve_RejectsDigestDriftAndHardLinks` and `TestVerifyCheckpointTerminalCondition_CaseBRejectsInvalidBaseRef` in `internal/checkpoint/finalize_test.go` fail).
  - In GREEN:
    * `VerifyCheckpointUnchangedBeforeResolve` validates `callerRole` (`"stage"` or `"ship"`), `validateCheckpointBasename(filename)`, and non-empty `expectedSHA256`, resolves `ckptPath` (`filepath.Join(backlogRoot, "checkpoints", filename)`) and verifies containment under `absWS` via `ops.ResolveContainedPath`, reads `rawBytes` via `ops.ReadContainedReviewFile(ckptPath, 4<<20)` (rejecting symlinks, reparse points, and hard links `nlink > 1`), computes `gotSHA := sha256Hex(rawBytes)` and returns `fmt.Errorf("%w: checkpoint %s digest changed (got %s, expected %s)", ops.ErrCASConflict, filename, gotSHA, expectedSHA256)` on mismatch, runs `ClassifyBytes(rawBytes, OriginHarness)` (refusing blocking records), decodes `CheckpointRecord`, and verifies `rec.Status == "active"` and `rec.Agent == callerRole`.
    * Wire `AutoFinalizeCheckpointWithCAS` (`internal/checkpoint/finalize.go`) to call `VerifyCheckpointUnchangedBeforeResolve(absWS, filename, callerRole, proof.ExpectedSHA256)` under the held `.gsd/runtime/checkpoint-finalize.lock` immediately before invoking `backlogit checkpoint resolve <filename>`.
    * In `VerifyCheckpointTerminalCondition` Case (b) (`internal/checkpoint/finalize.go:349-355`), validate `baseRef` with `if gates.ValidateBranchShortName(baseRef) != nil || gates.IsOptionLike(baseRef) || strings.Contains(baseRef, ":")` before running `git ls-tree` or `git show` (`3097EAF1`).

### Unit 9 (`235.009-T`): `copilot-review` Same-HEAD State Freshness & Post-Pagination Re-Verification (`712B7D3C`, `587D82C1`)

* **Covers**: `R-COPILOT-FRESH` (`712B7D3C`, `587D82C1`, `D6`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/gates/copilot_review.go`
  - `internal/gates/copilot_review_test.go`
* **Behavioral RED Helper Stub (`internal/gates/copilot_review.go`) & RED Roster Test (`internal/gates/copilot_review_test.go`)**:
  - Export `VerifySameHeadReviewStateFreshness(head string, copilotRequested bool, reviews, comments []map[string]any) (currentHeadReviewed, pendingOnSameHead bool, stateFingerprint string)` and add `StateFingerprint string` (`json:"state_fingerprint,omitempty"`) to `ReviewCheckResult` in `internal/gates/copilot_review.go` (stubbed in RED to return `false, false, ""` so `TestVerifySameHeadReviewStateFreshness_PendingOrDismissedSameHeadBlocks` and `TestVerifySameHeadReviewStateFreshness_FingerprintChangesOnThreadOrBodyTransition` in `internal/gates/copilot_review_test.go` fail).
  - In GREEN:
    * `VerifySameHeadReviewStateFreshness`:
      - Inspects Copilot-authored reviews whose `commit_oid` / `commit_id` equals `head` (case-insensitively):
        * `hasCompletedOnHead`: at least one review on `head` has `reviewCompleted(state)` (`COMMENTED`, `CHANGES_REQUESTED`, `APPROVED`).
        * `hasPendingEmptyOnHead`: at least one review on `head` has `strings.EqualFold(state, "PENDING")` and carries no structured review-body findings (`len(ParseStructuredBodyFindingsWithAnchors(idString(r["id"]), extractAuthorLogin(r), body, nil)) == 0`).
        * `hasDismissedEmptyOnHead`: at least one review on `head` has `strings.EqualFold(state, "DISMISSED")` and carries no structured review-body findings.
        * `latestOnHeadCompleted`: the last Copilot review in `reviews` on `head` either has `reviewCompleted(state)` or (when `hasCompletedOnHead` is already true) carries structured review-body findings governed by disposition check (`TestReviewGateNonCompletedBodyPermissionLookup`).
      - Sets `pendingOnSameHead = copilotRequested || ((hasPendingEmptyOnHead || hasDismissedEmptyOnHead) && !latestOnHeadCompleted)`.
      - Sets `currentHeadReviewed = hasCompletedOnHead && !pendingOnSameHead`.
      - Computes a deterministic SHA-256 hex `stateFingerprint` over `head`, `copilotRequested`, Copilot reviews (`id`, `database_id`, `state`, `commit_oid`, `body`), and Copilot inline thread comments (`id`, `database_id`, `thread_id`, `is_resolved`, `body`).
    * Wire `VerifySameHeadReviewStateFreshness` into `EvaluateReviewPayload` (setting `result.StateFingerprint = stateFingerprint`, `result.CopilotReviewPending = pendingOnSameHead`, `result.CurrentHeadReviewed = currentHeadReviewed`, and returning `WAITING_FOR_REVIEW` when `engaged && (pendingOnSameHead || !currentHeadReviewed)`), and include `"state_fingerprint": result.StateFingerprint` in the `payload` map of `FormatReviewReportJSON` (`internal/gates/copilot_review.go:1557`).
    * In `RunGhGraphQLReviewCheckContext`, capture the initial **page-0** `reviews` and `reviewThreads` nodes when `page == 0` and compare them against the **page-0** `reviews` and `reviewThreads` nodes returned by the post-pagination re-check when `recheckPage == 0` (preserving compatibility with multi-page `ghFake` pagination tests), returning `WAITING_FOR_REVIEW` if a page-0 review or thread state changed mid-query on the same `headRefOid`.

### Unit 10 (`235.010-T`): Reconcile `docs/copilot-review-gate.md` Effective-Permission Disposition, Bypass Audit, Trust Boundary & Links (`1211C319`, `712B7D3C`, `587D82C1`, `9749EC1C`)

* **Covers**: `R-COPILOT-FRESH` (`1211C319`, `712B7D3C`, `587D82C1`, `9749EC1C`, `D6`)
* **Dependencies**: `235.005-T`, `235.009-T`
* **Execution Posture**: `docs-only` (P-002 docs-only route candidate; `labels: [harness-surface:none]`)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (1 file)**:
  - `docs/copilot-review-gate.md`
* **Specification (`docs/copilot-review-gate.md`)**:
  1. Update the `gsd gate copilot-review` CLI synopsis and flags table to include `[--operator-reason <reason>]` (and alias `--reason`), documenting that `--force`, `--enforcement disabled`, and custom `--gh <path>` all require `--operator-reason` (at least 5 non-control characters) and append a durable single-line JSONL record to `.gsd/gates/copilot-review-force.jsonl` (`gates.CopilotReviewForceAuditRelPath`), failing closed (`AUDIT_FAILED`) if the audit file is unwritable, ends with an unterminated record, traverses a symlink/reparse point, or is multiply hard-linked (`nlink > 1`, `08ED26C7`).
  2. Update the Verdict Enum and Enforcement Modes tables to include `DISABLED` (audited operator-authorized disabled mode) and `AUDIT_FAILED`, and replace both occurrences of the outdated `.gsd/gates/copilot-review-force-audit.log` path with `.gsd/gates/copilot-review-force.jsonl`.
  3. Update the **Disposition marker contract** and trust rationale under `Review-Body Findings` to reflect the `231-S` effective-permission contract: the comment author must be a `User`-typed (`__typename == "User"`, non-bot) repository `OWNER`, `MEMBER`, or `COLLABORATOR` whose effective repository permission (`repos/{owner}/{repo}/collaborators/{login}/permission`) is verified as `admin`, `maintain`, or `write` (returning `VERIFY_FAILED` if permission cannot be verified), and `#discussion_r<databaseId>` anchors are validated against real Copilot review comment `databaseId` values.
  4. Add a **CI Verifier Trust Boundary (`712B7D3C`)** subsection explaining why PR-context GitHub Actions runs (which execute PR branch code with job-scoped `GH_TOKEN`) serve as an early CI signal, whereas P-014/P-018 merge readiness is enforced on the trusted Ship/operator host outside the PR checkout using `ResolveSafeGhBinary` (which refuses any `gh` binary inside `cwd` or `workspace`).
  5. Add a **Same-HEAD Freshness & Re-Evaluation (`587D82C1`)** subsection documenting `VerifySameHeadReviewStateFreshness`, `state_fingerprint`, how `PENDING` or trailing `DISMISSED` Copilot reviews on the current `headRefOid` block with `WAITING_FOR_REVIEW`, and how to re-evaluate the gate when reviews or review threads change on the same `headRefOid` without a new push.
  6. Replace the dead links `decisions/2026-07-09-copilot-review-merge-gate-deliberation.md` and `plans/2026-07-09-copilot-review-merge-gate-plan.md` (`9749EC1C`) in the Overview and References sections with links to `decisions/2026-10-08-copilot-review-body-findings-gate-deliberation.md`, `plans/2026-10-08-copilot-review-body-findings-gate-plan.md`, `decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md`, and `plans/2026-10-30-copilot-review-gate-and-recorder-hardening-plan.md`.
* **P-002 Docs-Only Route Verification Record (`235.010-T`)**:

| Check ID | Kind | Command / Check | Pass Criterion |
|---|---|---|---|
| `E1` | Automated | `npx --yes markdownlint-cli2 "docs/copilot-review-gate.md"` and `.\.bin\gsd.exe gate pre-review --base main --json` | `0` markdownlint errors (`MD001`, `MD025`, `MD041` clean) and `0` `DOC-01`/`ART-02` findings |
| `M1` | Manual / Content | Inspect `docs/copilot-review-gate.md` for `--operator-reason`, `.gsd/gates/copilot-review-force.jsonl`, effective-permission (`admin`/`maintain`/`write` + `User` type) disposition rules, CI verifier trust boundary (`712B7D3C`), same-HEAD freshness (`587D82C1`), and resolved links (`9749EC1C`) | All 6 contract elements present and all markdown links resolve on the committed branch tree |

---

## 3. P-006 Plan Hardening & Strict-Safety Risk Classification

Because this plan touches `internal/ops` file-handle containment primitives, `internal/gates` (`line_endings.go`, `leaf_diff.go`, `worktree.go`, `force_audit.go`, `copilot_review.go`), and `internal/checkpoint/finalize.go`, `requires_plan_hardening: "yes"` applies under P-006.

### 3.1 Edge-Case & Failure-Mode Hardening Matrix

| Risk / Failure Mode | Affected Units | Hardening Mitigation Built Into Plan |
|---|---|---|
| **H1 — `NormalizeManagedTextBytes` vs `NormalizeManagedTextBytesForPath` trailing-newline contract** | `U1` (`235.001-T`) | Existing `TestCASCooperatingWritersRecomputeAfterLockContention` and `TestCASCheck1RetriesAfterSnapshotBecomesStale` in `internal/ops/caswrite_test.go` append `'1'`/`'2'`/`'!'` without trailing newlines and assert `"base12"` / `"external!"`. Keeping `NormalizeManagedTextBytes` unchanged for `caswrite.go` while introducing `NormalizeManagedTextBytesForPath` and `AtomicWriteManagedText` for full-document managed text producers (`R12`) guarantees zero regressions in `caswrite_test.go`. |
| **H2 — Cross-platform `os.Link` support and Windows `FILE_SHARE_DELETE` on read-only open** | `U4` (`235.004-T`), `U5` (`235.005-T`), `U6` (`235.006-T`), `U7` (`235.007-T`), `U8` (`235.008-T`) | On Windows, `ReadContainedReviewFile` opens with `syscall.GENERIC_READ` and share mode `syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE` plus `syscall.FILE_ATTRIBUTE_NORMAL|fileFlagOpenReparsePoint` so concurrent atomic renames or readers are not blocked while leaf symlinks/reparse points and `NumberOfLinks > 1` hard links are deterministically refused. |
| **H3 — Distinguishing absent files (`fs.ErrNotExist`) from security refusals (`ErrPathEscape`) in `ReadReviewManifest`** | `U4` (`235.004-T`), `U6` (`235.006-T`) | `ReadContainedReviewFile` returns `fs.ErrNotExist` unwrapped when the initial `os.Lstat` or `CreateFile`/`OpenFile` reports the file does not exist (`ERROR_FILE_NOT_FOUND` / `ERROR_PATH_NOT_FOUND` / `ENOENT`), so `ReadReviewManifest` returns `ReviewManifestResult{Absent: true}` for a genuinely absent manifest and `QuarantineReadError` for any symlink, reparse point, or `nlink > 1` hard link. |
| **H4 — Same-HEAD `DISMISSED`/`PENDING` Copilot review followed by a newer completed review or carrying body findings (`TestReviewGateNonCompletedBodyPermissionLookup`)** | `U9` (`235.009-T`) | If an earlier Copilot review on `headRefOid` was `DISMISSED` and a *subsequent* Copilot review on the same `headRefOid` completed (`COMMENTED`, `CHANGES_REQUESTED`, or `APPROVED`), or if a completed review already exists on `headRefOid` and a non-completed (`PENDING`/`DISMISSED`) review on `headRefOid` carries structured review-body findings governed by disposition verification, `latestOnHeadCompleted` is `true` and `pendingOnSameHead` is `false`. Only when the latest Copilot review on `headRefOid` is `PENDING`/`DISMISSED` without structured body findings (or no completed review exists on `headRefOid`) does `pendingOnSameHead` block as `WAITING_FOR_REVIEW`. |

### 3.2 Strict-Safety `ProposedAction` Classification

| ProposedAction | Targets | Change Kind | ActionRisk | Approval Required | ActionResult | Rollback |
|---|---|---|---|---|---|---|
| Stage & implement `235-F` / `242-S` (`U1`–`U10`) | `internal/ops/*`, `internal/gates/*`, `internal/checkpoint/*`, `internal/cli/cli.go`, `docs/copilot-review-gate.md` | Non-destructive local Go/docs edits & unit tests | `moderate` | No (covered by `DARK_MODE_ACTIVE` P-017 scope) | `planned` | `git revert -m 1 <merge_sha>` |

---

## 4. Constitution Check

| Principle | Compliance Mapping |
|---|---|
| **I. Safety-First Go** | All production changes in `U1`–`U9` use explicit error returns wrapped with `%w` (`ErrPathEscape`, `ErrCASConflict`), zero `panic` in library flows, and pass `golangci-lint run` (`linters.default: standard`) and `go vet ./...` on both host and `GOOS=windows`. |
| **II. Test-First Development (NON-NEGOTIABLE)** | Every production-code unit (`U1`–`U9`) declares an exported behavioral RED helper stub and a colocated cross-platform `_test.go` RED roster test verified to fail before GREEN implementation. |
| **III. Workspace Isolation & IV. CLI Containment** | `InspectRegularSingleLinkFile`, `ReadContainedReviewFile`, `VerifyAuditFileSingleLink`, and `VerifyCheckpointUnchangedBeforeResolve` close the remaining hard-link (`nlink > 1`) and path-replacement TOCTOU gaps across `internal/ops`, `internal/gates`, and `internal/checkpoint`. |
| **V. Structured Observability** | `EvaluateLineEndingPreflight` emits `elapsed_ms`, `scanned_count`, and per-file `class`; `EvaluateReviewPayload` emits `state_fingerprint`. |
| **IX. Git-Friendly Persistence** | `NormalizeManagedTextBytesForPath` and `AtomicWriteManagedText` guarantee UTF-8 without BOM and canonical `LF` (or `.bat`/`.cmd` `CRLF` exception) across all managed text producers (`R12`). |
| **Task Granularity (2-Hour Rule & Width Isolation)** | 10 tasks (`235.001-T`..`235.010-T`), each `<= 3` files in `## File Budget`, zero file overlap across tasks, `size: S`, `complexity: low|medium`, width-isolating Go tasks (`U1`–`U9`) from the P-002 docs-only task (`U10`). |

---

## 5. Verification Gates

| Gate ID | Command | Pass Criterion |
|---|---|---|
| `V1` | `go build -o .\.bin\gsd.exe ./cmd/gsd && go test -count=1 ./cmd/... ./internal/...` | Exit `0`, all packages pass |
| `V2` | `go vet ./...` and `GOOS=windows go vet ./...` | Exit `0`, `0` warnings |
| `V3` | `GOTOOLCHAIN=go1.27.0 golangci-lint run` and `GOOS=windows GOTOOLCHAIN=go1.27.0 golangci-lint run` | `0 issues.` on both host and Windows |
| `V4` | `.\.bin\gsd.exe verify-workspace --workspace . --json` | `0` blockers, `0` warnings, `unresolved: []` |
| `V5` | `.\.bin\gsd.exe gate pre-review --base main --json` | Exit `0`, `total_findings: 0` across `ART-01`, `ART-02`, `PAR-01`, `DOC-01` |
| `V6` | `.\.bin\gsd.exe gate line-endings --json` | Exit `0`, `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `elapsed_ms >= 0` |
| `V7` | `npx --yes markdownlint-cli2` across all modified `.md` files | `0` issues |

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md`.
