---
title: "Wave 2 (Option 4) Implementation Plan: Workflow Efficiency Write-Boundary Producer Contract (EF9402A4 R12/R14/R5) and Gate, Checkpoint & Review-Recorder Hardening"
description: "Implementation plan for Feature 235-F / Shipment 242-S harvesting Wave 2 (Option 4) of EF9402A4 (Phase 1 Go foundations of R12 and R14, plus R5) and gate/checkpoint/review-recorder security hardening (08ED26C7, DDB1E557, D0D3CA90, 3097EAF1 baseRef, 712B7D3C, 587D82C1, 1211C319, 9749EC1C) into 10 width-isolated tasks (<=3 files per task, zero inter-task file overlap, size: S)."
doc_type: guide
source: docs/plans/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan.md
date: "2026-11-15"
plan_id: "option4-workflow-efficiency-write-boundary-and-gate-hardening"
artifact_version: 4
revision: 4
plan_revision: 4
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
  - "revised to revision 2 addressing multi-persona + rubber-duck pass 1 findings: normalized p.artifactBody, p.manifestNew, and p.planNew inside prepareRecording before constructing reviewIntent while keeping restoreManifest byte-exact on AtomicWriteFile in U6; added state_fingerprint to FormatReviewReportJSON in U9; evaluated ManagedTextUnmanaged before UTF-8/NUL checks in U1 and added lone CR detection in U2; and returned fdStat + ErrReadContainedOversized in U4 so ReadReviewManifest preserves QuarantineOversized in U6"
  - "revised to revision 3 addressing rubber-duck and Evidence Consistency Reviewer findings: (1) retained D0D3CA90 active in .backlogit/stash.jsonl for upstream backlogit atomic compare-and-resolve delegate contract while U8 (235.008-T) delivers GSD-side VerifyCheckpointUnchangedBeforeResolve and 3097EAF1 Case (b) baseRef validation (internal/checkpoint/finalize.go:366-373); (2) anchored U4 ReadContainedReviewFile(workspaceRoot, candidatePath, maxBytes) on per-segment os.OpenRoot(resolvedWorkspaceRoot) + curRoot.Lstat(seg) + curRoot.OpenRoot(seg) + curRoot.Open(leaf) + os.SameFile no-follow traversal with leaf hard-link, out-of-root parent symlink/junction swap, and in-root parent symlink/junction swap tests in internal/ops/containment_test.go; (3) retained 587D82C1 and 712B7D3C active in .backlogit/stash.jsonl for external CI deployment boundary and webhook/event-driven check-run invalidation while archiving the 4 consumed entries 08ED26C7, DDB1E557, 1211C319, and 9749EC1C; (4) specified full multi-page post-pagination re-verification (verifyPostPaginationStateUnchanged) failing closed unconditionally if any of the 4 GraphQL connections is missing/unparseable and comparing ComputeSameHeadStateFingerprint (including PR issueComments carrying Copilot-Review-Body-Disposition markers) across all pages of pass 1 vs pass 2 in U9; (5) specified that the chronologically latest (or highest databaseId) PENDING or DISMISSED Copilot review on headRefOid blocks with WAITING_FOR_REVIEW regardless of earlier completed reviews in U9; (6) scoped R12 and R14 explicitly as Phase 1 Go foundations in 242-S while retaining EF9402A4 active for cross-shell R12 rollout and automatic preflight invocation in R14, and added missing_eof_newline_count / missing_eof_newline_files to LineEndingPreflightReport in U2; and (7) synchronized exact source line citations (internal/ops/reviewrecord.go:1315, internal/gates/copilot_review.go:1626 / 1650-1665, internal/checkpoint/finalize.go:366-373 / 366-393)"
  - "revised to revision 4 addressing PR #100 Round 1 Copilot review findings (PRRT_kwDOVWDC_s63nj7D, PRRT_kwDOVWDC_s63nj7K, PRRT_kwDOVWDC_s63nj7X, PRRT_kwDOVWDC_s63nj7j, PRRT_kwDOVWDC_s63nj7u): (1) stripped surplus trailing newlines via bytes.TrimRight(norm, \"\\n\") before appending the single canonical terminator in NormalizeManagedTextBytesForPath with \"text\\n\\n\" and \"text\\r\\n\\r\\n\" test vectors in U1; (2) required MissingEOFNewlineCount > 0 to fail runGateLineEndings (exit 1) in both --json and text modes, printed missing_eof_newline_count and missing_eof_newline_files in text mode, and added a CLI-level regression check in U2; (3) normalized candidate buffers via NormalizeManagedTextBytesForPath in both default in-place recordInPlaceReviewResult / prepareInPlaceRecording (reviewrecord.go:146) and prepareRecording before computing SHA-256 digests or constructing intents, while keeping both restoreManifest and RecoverReviewRecording (reviewrecord.go:1315) on raw AtomicWriteFile for byte-exact historical v1 intent replay in U6; and (4) coordinated root-aware ReadContainedReviewFile(ws, cfgPath, maxConsumerFileBytes) in resolveReviewDocLayout(ws) (reviewrecord.go:1037) in U6 with readBounded(workspaceRoot, p string) in U7 and added cwd != workspaceRoot (t.Chdir(t.TempDir())) regression tests in U6 and U7"
  - "review attempt 2: PASS (plan revision 4) -> docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md"
review_manifest: docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md
---

# Implementation Plan: Workflow Efficiency Write-Boundary Producer Contract (`EF9402A4` `R12`/`R14`/`R5`) and Gate, Checkpoint & Review-Recorder Hardening (`235-F` / `242-S`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `235-F` (Shipment `242-S`, blocked by `241-S`), delivering Wave 2 (Option 4) of `EF9402A4` (**Phase 1 Go foundations** of `R12` and `R14`, plus `R5`) together with the gate, checkpoint, and review-recorder security hardening items deliberated in `docs/decisions/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-deliberation.md`. Across `.backlogit/stash.jsonl` and `.backlogit/archive/stash.jsonl`, the **4 consumed & archived stash entries** in `242-S` are `08ED26C7`, `DDB1E557`, `1211C319`, and `9749EC1C`, while `EF9402A4` (remaining cross-producer/cross-shell `PowerShell`/`Bash`/`Python`/`Node.js` rollout of `R12`, automatic preflight invocation before all expensive gates in `R14`, and `R1`, `R2`–`R4`, `R6`–`R10`, `R17`–`R19`), `D0D3CA90` (upstream `backlogit` atomic compare-and-resolve delegate contract in `internal/events/checkpoint_lifecycle.go` `ResolveCheckpoint`), `712B7D3C` (external CI deployment-boundary separation), and `587D82C1` (external GitHub webhook/event-driven check-run invalidation) — plus the 4 `241-S` follow-ups `716A4D73`, `3097EAF1`, `B48A155F`, and `60FD0764` — remain **ACTIVE** in `.backlogit/stash.jsonl`.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-R12-PRODUCER` | `EF9402A4` (`R12` Phase 1 Go Foundation, `D1`) | Deliver the **Phase 1 Go foundation** of `R12`: provide `ManagedTextClass` (`managed-lf`, `managed-crlf-exception`, `unmanaged`, `binary-raw`), `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass`, `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte` (stripping leading UTF-8 BOM, normalizing `\r\n` and lone `\r` to `\n`, stripping surplus trailing newlines via `bytes.TrimRight(norm, "\n")`, and appending a single canonical terminator), and `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` in `internal/ops/atomicwrite.go` + `internal/ops/atomicwrite_test.go`, preserving `NormalizeManagedTextBytes` / `AtomicWriteNormalizedText` compatibility for partial buffers and wiring `writeWorktreeBaseline` (`internal/gates/worktree.go`) and forward writes in `RecordReviewResult` (`recordInPlaceReviewResult` / `prepareInPlaceRecording` at `internal/ops/reviewrecord.go:146` and `prepareRecording` in `internal/ops/reviewrecord.go`, while keeping **both** `restoreManifest` and `RecoverReviewRecording` at `internal/ops/reviewrecord.go:1315` on raw `AtomicWriteFile` for byte-exact rollback and historical v1 intent replay) (while remaining cross-shell `PowerShell`/`Bash`/`Python`/`Node.js` rollout stays tracked in active `EF9402A4`). | `U1` (`235.001-T`), `U3` (`235.003-T`), `U6` (`235.006-T`) |
| `R-R14-PREFLIGHT` | `EF9402A4` (`R11`, `R14` Phase 1 Go Foundation, `D2`) | Deliver the **Phase 1 Go foundation** of `R14`: extend `internal/gates/line_endings.go` + `internal/gates/line_endings_test.go` + `internal/cli/cli.go` with `ClassifyManagedTextPath(relPath string, sample []byte) ops.ManagedTextClass`, `LineEndingFinding.Class`, `LineEndingPreflightReport.LoneCRCount` (`lone_cr_count`), `LineEndingPreflightReport.LoneCRFiles` (`lone_cr_files`), `LineEndingPreflightReport.MissingEOFNewlineCount` (`missing_eof_newline_count`), `LineEndingPreflightReport.MissingEOFNewlineFiles` (`missing_eof_newline_files`), `LineEndingPreflightReport.ElapsedMS` (`elapsed_ms`), and `LineEndingPreflightReport.ScannedCount` (`scanned_count`), failing `runGateLineEndings` (`internal/cli/cli.go:765`, exit `1`) when `report.CRLFCount > 0 || report.LoneCRCount > 0 || report.MixedNewlineCount > 0 || report.BOMCount > 0 || report.MissingEOFNewlineCount > 0 || len(report.Files) > 0` in both `--json` and text modes, printing `lone_cr_count`, `lone_cr_files`, `missing_eof_newline_count`, and `missing_eof_newline_files` in text mode as well as JSON, and verifying `.bat`/`.cmd` `managed-crlf-exception` handling (BOM and lone CR still rejected, `CRLF` permitted), trailing-newline checks on non-empty `managed-lf` and `managed-crlf-exception` files, `0` byte mutations on `unmanaged`/`binary-raw` fixtures, and `elapsed_ms` reporting on `gsd gate line-endings` (while automatic preflight invocation before all expensive gates stays tracked in active `EF9402A4`). | `U2` (`235.002-T`) |
| `R-R5-PARTITION` | `EF9402A4` (`R5`, `D3`) | Export `PartitionLeafBaselineState(pre *LeafDispatchSnapshot, callerOperationalPaths []string) (preservedTracked, preservedUntracked, callerOperational []string)` in `internal/gates/leaf_diff.go` and prove in `internal/gates/leaf_diff_test.go` that (1) a workspace seeded with `15` tracked modified and `59` untracked preserved baseline artifacts plus caller claim/hook/checkpoint writes passes read-only and scoped-write leaves with `0` false attributions and `100%` detection of `+1` unauthorized modified, deleted, staged, or untracked file, and (2) in the `211.015-T` counterexample any `+1`-byte leaf mutation to a caller-touched path after `CaptureLeafDispatchSnapshot` fails closed (`RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`). | `U3` (`235.003-T`) |
| `R-SINGLELINK-OPS` | `08ED26C7`, `DDB1E557` (`D4`) | Export `InspectRegularSingleLinkFile(f *os.File) error` and `ReadContainedReviewFile(workspaceRoot, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error)` across `internal/ops/reviewlock_windows.go` and `internal/ops/reviewlock_unix.go` (traversing `relPath` segment-by-segment from `curRoot, err := os.OpenRoot(resolvedWorkspaceRoot)` via `curRoot.Lstat(seg)` + `curRoot.OpenRoot(seg)` + `nextRoot.Stat(".")` + `curRoot.Lstat(seg)` + `os.SameFile(preSt, dotStat) && os.SameFile(dotStat, postSt)` for each ancestor directory segment and `curRoot.Lstat(leaf)` + non-blocking leaf open (`curRoot.OpenFile(leaf, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix / `curRoot.Open(leaf)` on Windows) + `InspectRegularSingleLinkFile(f)` + `f.Stat()` + `curRoot.Lstat(leaf)` + `os.SameFile(preLeafSt, fdStat) && os.SameFile(fdStat, postLeafSt)` at the leaf, and reading via `io.ReadAll(io.LimitReader(f, maxBytes+1))`), tested with (a) leaf hard-link (`nlink > 1`), (b) out-of-root parent directory symlink/junction swap, (c) in-root parent directory symlink/junction swap, (d) deterministic ancestor swap-and-restore race (`nextRoot.Stat(".")` mismatch vs `preSt`), and (e) deterministic regular-file-to-FIFO leaf swap and leaf symlink swap-and-restore race test cases in `internal/ops/containment_test.go`. | `U4` (`235.004-T`) |
| `R-AUDIT-HARDLINK` | `08ED26C7` (`D4`) | Export `VerifyAuditFileSingleLink(f *os.File) error` in `internal/gates/force_audit.go` and call it inside `appendAuditJSONL` before reading tail or appending JSONL so multiply hard-linked audit files (`nlink > 1`) fail closed on both `.gsd/gates/copilot-review-force.jsonl` and `.gsd/gates/pipeline-topology-force.jsonl`, with an outside-workspace hard-link regression test in `internal/gates/force_audit_test.go`. | `U5` (`235.005-T`) |
| `R-RECORDER-READS` | `DDB1E557` (`D4`) | Route `ReadReviewManifest` (`internal/ops/reviewvalidate.go`), `prepareRecording`, `RecoverReviewRecording`, and `recordInPlaceReviewResult` (`internal/ops/reviewrecord.go`), `readBounded` (`internal/ops/reviewconsumers.go`), and `ReadAllowedArtifactBodyFile` / `ReviewRecordResultSpec` (`internal/ops/reviewops.go`) through `ReadContainedReviewFile` so hard-link aliases (`nlink > 1`) and ancestor/leaf symlink swaps are rejected (`QuarantineReadError` / `ErrPathEscape` / `PATH_REJECTED`). | `U6` (`235.006-T`), `U7` (`235.007-T`) |
| `R-CKPT-FINALIZE` | `D0D3CA90`, `3097EAF1` (`D5`) | Deliver the GSD-side pre-resolve guard for `D0D3CA90` (while retaining `D0D3CA90` active for the upstream `backlogit` delegate contract): export `VerifyCheckpointUnchangedBeforeResolve(workspace, filename, callerRole, expectedSHA256 string) (CheckpointRecord, error)` in `internal/checkpoint/finalize.go` and call it under `.gsd/runtime/checkpoint-finalize.lock` immediately before `backlogit checkpoint resolve` in `AutoFinalizeCheckpointWithCAS`; validate `baseRef` via `gates.ValidateBranchShortName(baseRef)`, `!gates.IsOptionLike(baseRef)`, and `!strings.Contains(baseRef, ":")` in `VerifyCheckpointTerminalCondition` Case (b) (`internal/checkpoint/finalize.go:366–373` / `366–393`). | `U8` (`235.008-T`) |
| `R-COPILOT-FRESH` | `712B7D3C`, `587D82C1`, `1211C319`, `9749EC1C` (`D6`) | Export `ComputeSameHeadStateFingerprint(head string, copilotRequested bool, reviews, comments []map[string]any, issueComments ...[]map[string]any) string` and `VerifySameHeadReviewStateFreshness(head string, copilotRequested bool, reviews, comments []map[string]any, issueComments ...[]map[string]any) (currentHeadReviewed, pendingOnSameHead bool, stateFingerprint string)` in `internal/gates/copilot_review.go` (blocking with `WAITING_FOR_REVIEW` whenever the chronologically latest or highest `databaseId` Copilot review on `headRefOid` is `PENDING` or `DISMISSED` regardless of earlier completed reviews, and including PR `issueComments` in `stateFingerprint`), perform a **full second paginated fetch across all pages** of `reviewRequests`, `reviews`, `reviewThreads`, and `comments` in post-pagination re-verification (`verifyPostPaginationStateUnchanged`) failing closed unconditionally if any of the 4 connections is missing/unparseable and comparing `ComputeSameHeadStateFingerprint` of pass 1 vs pass 2, and reconcile `docs/copilot-review-gate.md` (`1211C319`, `712B7D3C`, `587D82C1`, `9749EC1C`), while retaining `712B7D3C` and `587D82C1` active in `.backlogit/stash.jsonl`. | `U9` (`235.009-T`), `U10` (`235.010-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, has **zero file overlap** with any other unit in `235.001-T`..`235.010-T`, obeys P-004 surface declarations (**`9` `harness-surface:harness-architect` tasks**: `235.001-T`..`235.009-T` covering every task that modifies production `.go` code; **`1` `harness-surface:none` task**: `235.010-T`, which is a P-002 docs-only route candidate touching only `docs/copilot-review-gate.md` with zero production `.go` files), and fits well within the 2-hour rule (`size: S` across all `10` tasks `235.001-T`..`235.010-T`, `unsized: 0`, `histogram: {"S": 10}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

### Unit 1 (`235.001-T`): Canonical Managed-Text Classification & Write-Boundary Producer Contract (`EF9402A4` `R12` Phase 1 Go Foundation)

* **Covers**: `R-R12-PRODUCER` (`EF9402A4` `R12` Phase 1 Go Foundation, `D1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/atomicwrite.go`
  - `internal/ops/atomicwrite_test.go`
* **Behavioral RED Helper Stub (`internal/ops/atomicwrite.go`) & RED Roster Test (`internal/ops/atomicwrite_test.go`)**:
  - Export `type ManagedTextClass string` with constants `ManagedTextLF = "managed-lf"`, `ManagedTextCRLFException = "managed-crlf-exception"`, `ManagedTextUnmanaged = "unmanaged"`, and `ManagedTextBinaryRaw = "binary-raw"`.
  - Export `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass`, `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte`, and `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` (stubbed in RED to return empty/unmodified values so `TestClassifyAndNormalizeManagedTextBytes_R11R12Contract` / `TestNormalizeManagedTextBytesForPath_R12Contract` and `TestAtomicWriteManagedText_ProducerBoundary` in `internal/ops/atomicwrite_test.go` fail on assertions).
  - In GREEN:
    * `ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass` classifies:
      - `ManagedTextUnmanaged` FIRST: `.patch`, `.raw`, `.golden`, or slash-normalized paths containing `archive/checkpoints/`, so `.raw` and `.golden` fixtures classify as `ManagedTextUnmanaged` before any UTF-8/NUL check.
      - `ManagedTextBinaryRaw`: binary extensions (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.ico`, `.pdf`, `.zip`, `.gz`, `.exe`, `.dll`, `.so`, `.a`, `.o`, `.wasm`, `.woff`, `.woff2`, `.ttf`, `.bin`, `.dat`, `.db`, `.sqlite`, `.sqlite3`) or non-empty `sample` where `!utf8.Valid(sample)` or `bytes.IndexByte(sample, 0) >= 0`.
      - `ManagedTextCRLFException`: `.bat` or `.cmd`.
      - `ManagedTextLF`: all other paths.
    * `NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte`:
      - Returns `data` untouched for `ManagedTextBinaryRaw` and `ManagedTextUnmanaged`.
      - For `ManagedTextCRLFException`: strips leading UTF-8 BOM (`0xEFBBBF`); if the remaining buffer `norm` is empty (`len(norm) == 0`), returns `[]byte{}`; otherwise first normalizes `\r\n` and lone `\r` to `\n`, **strips all trailing `\n` bytes (`bytes.TrimRight(norm, "\n")`)**, converts internal `\n` to `\r\n`, and appends a single canonical `\r\n` terminator (if a non-empty input consists solely of newline bytes such as `"\n\n"` or `"\r\n\r\n"`, `bytes.TrimRight(norm, "\n")` + single terminator normalizes it to a single terminator `"\r\n"`, so `"text\r\n\r\n"` -> `"text\r\n"` and `"text\n\n"` -> `"text\r\n"`).
      - For `ManagedTextLF`: strips leading UTF-8 BOM (`0xEFBBBF`); if the remaining buffer `norm` is empty (`len(norm) == 0`), returns `[]byte{}`; otherwise first normalizes `\r\n` and lone `\r` to `\n`, **strips all trailing `\n` bytes (`bytes.TrimRight(norm, "\n")`)**, and appends a single canonical `\n` terminator (if a non-empty input consists solely of newline bytes such as `"\n\n"` or `"\r\n\r\n"`, `bytes.TrimRight(norm, "\n")` + single terminator normalizes it to a single terminator `"\n"`, so `"text\n\n"` -> `"text\n"` and `"text\r\n\r\n"` -> `"text\n"`).
      - Include `"text\n\n"` and `"text\r\n\r\n"` (and `"\n\n"`) test vectors in `TestClassifyAndNormalizeManagedTextBytes_R11R12Contract` (`TestNormalizeManagedTextBytesForPath_R12Contract`) in `internal/ops/atomicwrite_test.go`.
    * `AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error` normalizes `data` via `NormalizeManagedTextBytesForPath(path, data)` and writes via `atomicWriteFuncChecked`.
    * Keep `NormalizeManagedTextBytes` and `AtomicWriteNormalizedText` unchanged for existing partial-buffer callers in `caswrite_test.go`.
    * **Phase 1 Go Foundation Scope**: `242-S` (`235.001-T`, `235.003-T`, `235.006-T`) delivers the Phase 1 Go foundation of `R12` (`AtomicWriteManagedText` + wiring `writeWorktreeBaseline` and `RecordReviewResult` / `recordInPlaceReviewResult` / `prepareRecording`), while the remaining cross-producer / cross-shell (`PowerShell`, `Bash`, `Python`, `Node.js`) rollout of `R12` remains open and tracked in active `EF9402A4`.

### Unit 2 (`235.002-T`): Fast Non-Mutating Line-Ending Preflight with Path Classification, `missing_eof_newline_count` & `elapsed_ms` (`EF9402A4` `R11`/`R14` Phase 1 Go Foundation)

* **Covers**: `R-R14-PREFLIGHT` (`EF9402A4` `R11`, `R14` Phase 1 Go Foundation, `D2`)
* **Dependencies**: `235.001-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/gates/line_endings.go`
  - `internal/gates/line_endings_test.go`
  - `internal/cli/cli.go`
* **Behavioral RED Helper Stub (`internal/gates/line_endings.go`) & RED Roster Test (`internal/gates/line_endings_test.go`)**:
  - Export `ClassifyManagedTextPath(relPath string, sample []byte) ops.ManagedTextClass` in `internal/gates/line_endings.go` (alongside re-exported constants `ManagedTextLF`, `ManagedTextCRLFException`, `ManagedTextUnmanaged`, `ManagedTextBinaryRaw`), add `Class ops.ManagedTextClass` (`json:"class,omitempty"`) to `LineEndingFinding`, and add `LoneCRCount int` (`json:"lone_cr_count"`), `LoneCRFiles []string` (`json:"lone_cr_files,omitempty"`), `MissingEOFNewlineCount int` (`json:"missing_eof_newline_count"`), `MissingEOFNewlineFiles []string` (`json:"missing_eof_newline_files,omitempty"`), `ElapsedMS int64` (`json:"elapsed_ms"`), and `ScannedCount int` (`json:"scanned_count"`) to `LineEndingPreflightReport`.
  - In RED, `ClassifyManagedTextPath` returns `""` and `LoneCRCount` / `LoneCRFiles` / `MissingEOFNewlineCount` / `MissingEOFNewlineFiles` / `ElapsedMS` / `ScannedCount` / `Class` remain zero, causing `TestClassifyManagedTextPath_R11ClassesAndZeroMutation` and `TestEvaluateLineEndingPreflight_R14ElapsedMSMissingEOFNewlineAndBatCmdException` in `internal/gates/line_endings_test.go` to fail.
  - In GREEN:
    * `ClassifyManagedTextPath` delegates to `ops.ClassifyManagedTextForPath(relPath, sample)`.
    * `EvaluateLineEndingPreflight` records `start := time.Now()`, sets `report.ElapsedMS = time.Since(start).Milliseconds()` and `report.ScannedCount = len(selected)`, sets `r.finding.Class = class`, skips `ManagedTextBinaryRaw` and `ManagedTextUnmanaged` with `0` byte mutations, enforces `Expected = "UTF-8 without BOM; CRLF permitted"` for `ManagedTextCRLFException` (`.bat`/`.cmd` — rejecting UTF-8 BOM and lone `CR` while permitting `CRLF`), detects UTF-8 BOM, `CRLF` (`\r\n`), lone `CR` (`\r` not followed by `\n`, populating `report.LoneCRCount` and `report.LoneCRFiles`), and mixed `LF`/`CRLF` on `ManagedTextLF`, and populates `report.MissingEOFNewlineCount` and `report.MissingEOFNewlineFiles` for any non-empty `ManagedTextLF` or `ManagedTextCRLFException` file that lacks a trailing newline (`data[len(data)-1] != '\n'`).
    * `runGateLineEndings` in `internal/cli/cli.go` (`internal/cli/cli.go:765`):
      - Fails (returns exit code `1`) when `report.CRLFCount > 0 || report.LoneCRCount > 0 || report.MixedNewlineCount > 0 || report.BOMCount > 0 || report.MissingEOFNewlineCount > 0 || len(report.Files) > 0` in **both** `--json` and text output modes.
      - Emits `report` (including `lone_cr_count`, `lone_cr_files`, `missing_eof_newline_count`, `missing_eof_newline_files`, `elapsed_ms`, and `scanned_count`) in `--json` mode.
      - In text output mode, prints `lone_cr_count` and `missing_eof_newline_count` (`CRLF: %d; lone_cr: %d; mixed: %d; BOM: %d; missing_eof_newline_count: %d\n`) and lists each path in `report.LoneCRFiles` and `report.MissingEOFNewlineFiles` alongside the JSON output fields.
    * Add CLI-level regression checks in `U2` (`internal/gates/line_endings_test.go` and/or `internal/cli/cli.go` test coverage) verifying that a managed text file containing `"text"` without a trailing newline and a managed text file containing `"one\rtwo\n"` (lone CR) each cause `gsd gate line-endings` (both `--json` and text mode) to exit `1`.
    * **Phase 1 Go Foundation Scope**: `242-S` (`235.002-T`) delivers the Phase 1 Go foundation of `R14` (`ClassifyManagedTextPath` + `missing_eof_newline_count` + `elapsed_ms` in `gsd gate line-endings`), while automatic preflight invocation before all expensive gates in `R14` remains open and tracked in active `EF9402A4`.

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

### Unit 4 (`235.004-T`): Directory-Handle-Anchored (`os.OpenRoot`) Single-Link File Handle Primitives (`InspectRegularSingleLinkFile` & `ReadContainedReviewFile`) (`08ED26C7`, `DDB1E557`)

* **Covers**: `R-SINGLELINK-OPS` (`08ED26C7`, `DDB1E557`, `D4`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/reviewlock_unix.go`
  - `internal/ops/containment_test.go`
* **Behavioral RED Helper Stub (`internal/ops/reviewlock_windows.go`, `internal/ops/reviewlock_unix.go`) & RED Roster Test (`internal/ops/containment_test.go`)**:
  - Export `InspectRegularSingleLinkFile(f *os.File) error` and `ReadContainedReviewFile(workspaceRoot, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error)` in `internal/ops/reviewlock_windows.go` and `internal/ops/reviewlock_unix.go` (stubbed in RED to return `errors.New("not implemented")` so `TestInspectRegularSingleLinkFileAndReadContainedReviewFile_RejectsHardLinksAndSymlinks` in `internal/ops/containment_test.go` fails).
  - In GREEN:
    * `InspectRegularSingleLinkFile(f *os.File) error` delegates to `inspectRegularSingleLinkFile(f)` (verifying on Windows via `syscall.GetFileInformationByHandle` that `FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) == 0` and `NumberOfLinks == 1`, and on Unix via `f.Stat()` that `fdStat.Mode().IsRegular()` and `!multiplyLinked(fdStat)` / `Nlink == 1`, wrapping `ErrPathEscape` on failure).
    * `ReadContainedReviewFile(workspaceRoot, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error)`:
      1. Resolves the canonical workspace root (`absWS, err := filepath.Abs(workspaceRoot)` + `resolvedWorkspaceRoot, err := filepath.EvalSymlinks(absWS)`) and derives the clean workspace-relative `relPath` for `candidatePath` (accepting either a relative path or an absolute path inside `workspaceRoot` / `resolvedWorkspaceRoot`, and rejecting `..`, `.`, empty, or outside-workspace paths with `ErrPathEscape`).
      2. Because `os.Root.Open(relPath)` follows symlinks that resolve inside the root, traverses `relPath` **segment-by-segment** starting from `curRoot, err := os.OpenRoot(resolvedWorkspaceRoot)` (ensuring every opened `*os.Root` handle is closed before returning, matching `openVerifiedSubRoot` in `internal/ops/lifecycle.go:97–123`; `fs.ErrNotExist` is returned unwrapped when absent, while symlink/reparse/traversal errors wrap `ErrPathEscape`):
         - For each ancestor directory segment `seg`: calls `preSt, err := curRoot.Lstat(seg)` (rejecting `preSt.Mode()&os.ModeSymlink != 0` or `!preSt.IsDir()` with `ErrPathEscape`), opens `nextRoot, err := curRoot.OpenRoot(seg)`, and verifies both `dotStat, err := nextRoot.Stat(".")` and `postSt, err := curRoot.Lstat(seg)` satisfy `dotStat.IsDir() && postSt.IsDir() && postSt.Mode()&os.ModeSymlink == 0 && os.SameFile(preSt, dotStat) && os.SameFile(dotStat, postSt)` before advancing `curRoot = nextRoot`.
         - At the final leaf segment `leaf`: calls `preLeafSt, err := curRoot.Lstat(leaf)` (rejecting `preLeafSt.Mode()&os.ModeSymlink != 0` or `!preLeafSt.Mode().IsRegular()` with `ErrPathEscape`), opens `f` via a platform-specific non-blocking leaf open on `curRoot` (`curRoot.OpenFile(leaf, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix so a FIFO/named-pipe swapped in after `curRoot.Lstat(leaf)` never blocks waiting for a writer while preserving directory-handle containment, and `curRoot.Open(leaf)` on Windows; `defer func() { _ = f.Close() }()`), calls `InspectRegularSingleLinkFile(f)` (verifying `FileAttributes&(fileAttributeReparsePoint|syscall.FILE_ATTRIBUTE_DIRECTORY) == 0` and `NumberOfLinks == 1` on Windows / `Mode().IsRegular()` and `Nlink == 1` on Unix, rejecting hard-link aliases, reparse points, and non-regular files with `ErrPathEscape`), and verifies `fdStat, err := f.Stat()` and `postLeafSt, err := curRoot.Lstat(leaf)` satisfy `postLeafSt.Mode().IsRegular() && postLeafSt.Mode()&os.ModeSymlink == 0 && os.SameFile(preLeafSt, fdStat) && os.SameFile(fdStat, postLeafSt)` (rejecting path-replacement and in-root leaf symlink swap-and-restore races with `ErrPathEscape` because `preLeafSt` is a non-symlink regular file and `fdStat` is `f.Stat()` on the opened descriptor).
      3. Enforces `maxBytes > 0` (defaulting `<= 0` to `maxConsumerFileBytes`), checks `fdStat.Size() > maxBytes` (returning `nil, fdStat, fmt.Errorf("%w: file exceeds %d bytes", ErrReadContainedOversized, maxBytes)` where `ErrReadContainedOversized` is an exported sentinel error in `internal/ops`), reads from the verified handle `f` via `io.ReadAll(io.LimitReader(f, maxBytes+1))`, and returns `nil, fdStat, fmt.Errorf("%w: file exceeds %d bytes", ErrReadContainedOversized, maxBytes)` if `int64(len(data)) > maxBytes`.
      4. Requires `TestInspectRegularSingleLinkFileAndReadContainedReviewFile_RejectsHardLinksAndSymlinks` in `internal/ops/containment_test.go` to test: (a) a leaf hard-link (`nlink > 1`) alias, (b) an out-of-root parent directory symlink/junction swap, (c) an **in-root parent directory symlink/junction swap** (e.g., `docs/reviews` symlinked/junctioned to `docs/other` inside the same workspace root), (d) a **deterministic ancestor swap-and-restore race** (`nextRoot.Stat(".")` mismatch vs `preSt`), and (e) a **deterministic regular-file-to-FIFO leaf swap and leaf symlink swap-and-restore race** between `curRoot.Lstat(leaf)` and the leaf open returning `ErrPathEscape` promptly without blocking, asserting all five return `ErrPathEscape`!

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

### Unit 6 (`235.006-T`): Handle-Bound Single-Link Review Manifest & Recorder Reads + `R12` Phase 1 Producer Wiring (`DDB1E557`, `EF9402A4` `R12`)

* **Covers**: `R-RECORDER-READS`, `R-R12-PRODUCER` (`DDB1E557`, `EF9402A4` `R12` Phase 1 Go Foundation, `D1`, `D4`)
* **Dependencies**: `235.001-T`, `235.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewrecord.go`
  - `internal/ops/reviewvalidate.go`
  - `internal/ops/reviewrecord_test.go`
* **Behavioral RED Helper Stub (`internal/ops/reviewrecord.go`) & RED Roster Test (`internal/ops/reviewrecord_test.go`)**:
  - Export `ReadContainedReviewSurface(workspaceRoot, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error)` in `internal/ops/reviewrecord.go` (stubbed in RED to call `os.Stat` + `os.ReadFile` without `ReadContainedReviewFile`, so `TestRecordReviewResultAndReadReviewManifest_RejectHardLinkedSurfaces` in `internal/ops/reviewrecord_test.go` fails when plan, manifest, or intent files are hard-linked `nlink > 1`).
  - In GREEN:
    * `ReadContainedReviewSurface(workspaceRoot, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error)` delegates to `ReadContainedReviewFile(workspaceRoot, candidatePath, maxBytes)` using the **original un-evaluated** `candidatePath` (before `containedRel` / `ResolveContainedPath` / `EvalSymlinks` is called on the candidate, because `containedRel` at `internal/ops/reviewrecord.go:738` calls `ResolveContainedPath`, which would follow in-workspace symlinks before `ReadContainedReviewFile`'s per-segment `curRoot.Lstat(seg)` runs).
    * In `internal/ops/reviewvalidate.go` (`ReadReviewManifest`): pass the original caller `rel` input (before `ResolveContainedPath` / `EvalSymlinks`) into `ReadContainedReviewSurface(root, rel, maxManifestBytes)`, mapping `errors.Is(err, fs.ErrNotExist)` to `ReviewManifestResult{Absent: true}`, `errors.Is(err, ErrReadContainedOversized)` to `QuarantineOversized` (preserving `ByteLen: st.Size()`), and `ErrPathEscape` (including `nlink > 1` hard links or in-root/out-of-root ancestor/leaf symlink swaps) or other errors to `QuarantineReadError`.
    * In `internal/ops/reviewrecord.go`:
      - Route `prepareRecording` (passing original `r.PlanPath` and `r.ManifestPath` before `containedRel`), `RecoverReviewRecording` (passing original `manifestRel`, `in.Artifact`, and `in.Plan` before `containedRel`, and `intentAbs`), and `recordInPlaceReviewResult` (passing original `r.PlanPath` and `r.ManifestPath` before `containedRel`) through `ReadContainedReviewSurface`, and include an in-root symlink test case in `internal/ops/reviewrecord_test.go`.
      - Update `resolveReviewDocLayout(realRoot string)` at `internal/ops/reviewrecord.go:1037` (which already receives workspace root `realRoot` / `ws string`) to call `ReadContainedReviewFile(realRoot, filepath.Join(".gsd", "config.yaml"), maxConsumerFileBytes)` directly with `realRoot` (`ws`) and the lexical relative path instead of `readBounded(cfgAbs)`, and test `RecordReviewResult` / `resolveReviewDocLayout` in `internal/ops/reviewrecord_test.go` when `os.Getwd()` (`cwd`) is a different directory (`t.Chdir(t.TempDir())`) from the target `ws`.
      - In **both** the default in-place recorder (`recordInPlaceReviewResult` / `prepareInPlaceRecording` at `internal/ops/reviewrecord.go:146`, `258–473`) AND `prepareRecording`: normalize candidate buffers (`planNew` via `NormalizeManagedTextBytesForPath(planRel, planNew)` and `manNew` / `manifestNew` via `NormalizeManagedTextBytesForPath(manifestRel, manifestNew)`, plus `p.artifactBody = NormalizeManagedTextBytesForPath(artifactRel, r.ArtifactBody)` in `prepareRecording`) **before** computing `PlanNewSHA256` / `ManifestNewSHA256` / `ArtifactSHA256`, constructing the v2 or v1 `reviewIntent`, or invoking the compare-and-swap (`CASBatchWriteWithBackoff` / `CASWriteFile`) / `AtomicWriteManagedText` write callbacks, while preserving all existing concurrency / pre-state digest checks (`sameCAS`); wire forward writes in `RecordReviewResult` (`p.artifactAbs`, `p.manifestAbs`, `p.planAbs`) through `AtomicWriteManagedText` (`R12` Phase 1 Go foundation).
      - Keep `restoreManifest(p)` (`internal/ops/reviewrecord.go:520`) AND legacy v1 `RecoverReviewRecording` (`AtomicWriteFile(planAbs, in.PlanNew, perm)` at `internal/ops/reviewrecord.go:1315`) on raw `AtomicWriteFile`, and update v2 `recoverInPlaceRecording` (`internal/ops/reviewrecord.go:1352–1408`) to replay `target` (`in.PlanNew` on roll-forward or `in.PlanOld` on rollback) under the CAS shared plan lock (`acquireSharedFileLock(planAbs)` with `0..MaxRetries` backoff, `CaptureFilePreState(root, planRel)` verifying `pre.Exists && pre.Mode == in.PlanMode && pre.SHA256Hex == expected`, and `atomicWriteFuncChecked(planAbs, casFilePerm(pre.Mode), ...)` whose `beforeRename` verifies both `lock.checkOwnership()` and `sameCAS(pre, cur)` before `lock.release()`) so rollback and interrupted historical v1 or v2 intents carrying non-canonical `PlanNew`/`PlanOld` bytes replay byte-identically (`sha256Hex(in.PlanNew)` / `in.PlanOldSHA256`) across an upgrade while preserving full CAS lock, ownership, and pre-state concurrency checks.
      - In `internal/ops/reviewrecord_test.go`, assert that default in-place `RecordReviewResult` normalizes lone `\r`, `\r\n`, UTF-8 BOM, and surplus trailing newlines on both the manifest and plan outputs, and add interrupted legacy v1 intent recovery and non-canonical v2 intent recovery tests (covering both roll-forward of `in.PlanNew` and rollback of `in.PlanOld`) proving `RecoverReviewRecording` replays `in.PlanNew` and `in.PlanOld` byte-for-byte matching `sha256Hex(in.PlanNew)` and `in.PlanOldSHA256` under the CAS lock.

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
    * Change `readBounded` in `internal/ops/reviewconsumers.go` to `readBounded(workspaceRoot, p string) ([]byte, error)` delegating to `ReadContainedReviewFile(workspaceRoot, p, maxConsumerFileBytes)` using the lexical path `p` (before any `EvalSymlinks` call on `p`), and update all callers in `internal/ops/reviewconsumers.go` (`DiscoverReviewVerdictConsumers(workspace)` and its helpers, which already have `workspace` / `root`) to pass `workspace` and the lexical candidate path to `readBounded(workspace, p)` so all bounded reads in `internal/ops` enforce per-segment `os.OpenRoot(resolvedWorkspaceRoot)` + `curRoot.Lstat(seg)` + `curRoot.OpenRoot(seg)` + `nextRoot.Stat(".")` + non-blocking leaf open (`curRoot.OpenFile(leaf, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix / `curRoot.Open(leaf)` on Windows) directory-handle-confined open, `nlink == 1` single-link verification, pre/post `curRoot.Lstat` + `os.SameFile`, and handle-bound `io.LimitReader` reading relative to `workspaceRoot` rather than `cwd` or the file's parent directory.
    * `ReadAllowedArtifactBodyFile` validates the allowed target via `resolveBodyFile` and reads its content via `ReadContainedReviewFile(root, bodyFile, maxConsumerFileBytes)` using the lexical `bodyFile` path (so an in-workspace symlink at `bodyFile` pointing to an allowed target is caught by `ReadContainedReviewFile`'s per-segment no-follow check rather than hidden by `resolveBodyFile`'s `EvalSymlinks`).
    * In `ReviewRecordResultSpec` (`internal/ops/reviewops.go`): call `ReadAllowedArtifactBodyFile`; if `err != nil`, return `reviewRefusal("PATH_REJECTED", "artifact_body_file is not an allowed workspace-contained file")` when `errors.Is(err, ErrPathEscape)` (which includes `nlink > 1` hard links and in-root or out-of-root ancestor/leaf symlinks/reparse points) and `reviewRefusal("ARTIFACT_BODY_UNREADABLE", "artifact_body_file could not be read")` otherwise.
    * Add a regression test in `internal/ops/reviewops_test.go` calling the root-accepting functions `DiscoverReviewVerdictConsumers(ws)` and `ReadAllowedArtifactBodyFile(ws, ...)` directly when `t.Chdir(t.TempDir())` sets `cwd != ws`.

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
    * `VerifyCheckpointUnchangedBeforeResolve` validates `callerRole` (`"stage"` or `"ship"`), `validateCheckpointBasename(filename)`, and non-empty `expectedSHA256`, resolves `ckptPath` (`filepath.Join(backlogRoot, "checkpoints", filename)`) and verifies containment under `absWS` via `ops.ResolveContainedPath`, reads `rawBytes` via `ops.ReadContainedReviewFile(absWS, ckptPath, 4<<20)` (rejecting ancestor/leaf symlinks, reparse points, and hard links `nlink > 1`), computes `gotSHA := sha256Hex(rawBytes)` and returns `fmt.Errorf("%w: checkpoint %s digest changed (got %s, expected %s)", ops.ErrCASConflict, filename, gotSHA, expectedSHA256)` on mismatch, runs `ClassifyBytes(rawBytes, OriginHarness)` (refusing blocking records), decodes `CheckpointRecord`, and verifies `rec.Status == "active"` and `rec.Agent == callerRole`.
    * Wire `AutoFinalizeCheckpointWithCAS` (`internal/checkpoint/finalize.go`) to call `VerifyCheckpointUnchangedBeforeResolve(absWS, filename, callerRole, proof.ExpectedSHA256)` under the held `.gsd/runtime/checkpoint-finalize.lock` immediately before invoking `backlogit checkpoint resolve <filename>`. (`D0D3CA90` remains **ACTIVE** in `.backlogit/stash.jsonl` for the upstream `backlogit` atomic compare-and-resolve delegate contract in `internal/events/checkpoint_lifecycle.go` `ResolveCheckpoint`, while `235.008-T` delivers the GSD-side pre-resolve guard.)
    * In `VerifyCheckpointTerminalCondition` Case (b) (`internal/checkpoint/finalize.go:366–373` / `366–393`), validate `baseRef` with `if gates.ValidateBranchShortName(baseRef) != nil || gates.IsOptionLike(baseRef) || strings.Contains(baseRef, ":")` before running `git ls-tree` or `git show` (`3097EAF1`).

### Unit 9 (`235.009-T`): `copilot-review` Same-HEAD State Freshness & Full Multi-Page Post-Pagination Re-Verification (`712B7D3C`, `587D82C1`)

* **Covers**: `R-COPILOT-FRESH` (`712B7D3C`, `587D82C1`, `D6`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/gates/copilot_review.go`
  - `internal/gates/copilot_review_test.go`
* **Behavioral RED Helper Stub (`internal/gates/copilot_review.go`) & RED Roster Test (`internal/gates/copilot_review_test.go`)**:
  - Export `ComputeSameHeadStateFingerprint(head string, copilotRequested bool, reviews, comments []map[string]any, issueComments ...[]map[string]any) string` and `VerifySameHeadReviewStateFreshness(head string, copilotRequested bool, reviews, comments []map[string]any, issueComments ...[]map[string]any) (currentHeadReviewed, pendingOnSameHead bool, stateFingerprint string)` and add `StateFingerprint string` (`json:"state_fingerprint,omitempty"`) to `ReviewCheckResult` in `internal/gates/copilot_review.go` (stubbed in RED to return `"", false, false, ""` so `TestVerifySameHeadReviewStateFreshness_LatestNonCompletedBlocksRegardlessOfEarlierCompleted` and `TestVerifySameHeadReviewStateFreshness_FullMultiPagePostPaginationReVerification` in `internal/gates/copilot_review_test.go` fail).
  - In GREEN:
    * `VerifySameHeadReviewStateFreshness`:
      - Inspects Copilot-authored reviews whose `commit_oid` / `commit_id` equals `head` (case-insensitively):
        * Identifies the chronologically latest (by `submitted_at` / `submittedAt`, or highest numeric `database_id` / `databaseId`, or last in slice order when timestamps/IDs tie) Copilot-authored review on `head`.
        * **Latest Non-Completed Review Blocks Regardless of Earlier Completed Reviews**: If the chronologically latest (or highest `databaseId`) Copilot-authored review on `headRefOid` is in `PENDING` or `DISMISSED` state (or `copilotRequested` / `copilot_review_pending` is `true`), `pendingOnSameHead` is `true` and `currentHeadReviewed` is `false`, so the gate blocks with `WAITING_FOR_REVIEW` independently of whether an earlier review on the same `headRefOid` completed or had its findings dispositioned!
      - Computes a canonical SHA-256 hex `stateFingerprint` via `ComputeSameHeadStateFingerprint` over `head`, `copilotRequested`, all Copilot reviews (`id`, `database_id`, `state`, `commit_oid`, `body`), all Copilot inline thread comments (`id`, `database_id`, `thread_id`, `is_resolved`, `body`), and all PR conversation/issue comments (`issueComments`: `id`, `database_id`/`databaseId`, `author_association`/`authorAssociation`, `author`/`user` login & `__typename`, and `body`, which carry `Copilot-Review-Body-Disposition: <review databaseId>` markers).
    * Wire `VerifySameHeadReviewStateFreshness(head, copilotRequested, reviews, comments, issueComments)` into `EvaluateReviewPayload` (setting `result.StateFingerprint = stateFingerprint`, `result.CopilotReviewPending = pendingOnSameHead`, `result.CurrentHeadReviewed = currentHeadReviewed`, and returning `WAITING_FOR_REVIEW` when `engaged && (pendingOnSameHead || !currentHeadReviewed)`), and include `"state_fingerprint": result.StateFingerprint` in the `payload` map of `FormatReviewReportJSON` (`internal/gates/copilot_review.go:1626`, `1650–1665`).
    * **Full Multi-Page Post-Pagination Re-Verification (`verifyPostPaginationStateUnchanged`)**:
      - In `RunGhGraphQLReviewCheckContext`, `verifyPostPaginationStateUnchanged` performs a **full second paginated fetch across all pages** of `reviewRequests`, `reviews`, `reviewThreads` (including per-thread `comments` pagination), and `comments` (`issueComments`), **always failing closed** (`VERIFY_FAILED` / `ERROR`, with no legacy-fake `reviews == nil && reviewThreads == nil` carve-out — `ghFake` in `internal/gates/gates_test.go:1032–1038` already populates all 4 connections on every GraphQL call) if any of the 4 GraphQL connections (`reviewRequests`, `reviews`, `reviewThreads`, `comments`) is missing or unparseable in the second fetch, and compares the canonical `ComputeSameHeadStateFingerprint(head, copilotRequested, reviews, comments, issueComments)` of pass 1 against pass 2 across all pages (not just page 0), failing closed (`DETECTION_AMBIGUOUS` / `WAITING_FOR_REVIEW` retry within the poll window) if `headRefOid`, `copilotRequested`, or any review, thread comment, reviewThread, or PR issue comment (including disposition markers) on any page changed mid-scan! Add a test case in `internal/gates/copilot_review_test.go` where an issue comment containing a `Copilot-Review-Body-Disposition` marker changes between pagination passes 1 and 2!
    * Retain `712B7D3C` (external CI deployment-boundary separation) and `587D82C1` (external GitHub webhook/event-driven check-run invalidation) **ACTIVE** in `.backlogit/stash.jsonl`.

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
  4. Add a **CI Verifier Trust Boundary (`712B7D3C`)** subsection explaining why PR-context GitHub Actions runs (which execute PR branch code with job-scoped `GH_TOKEN`) serve as an early CI signal, whereas P-014/P-018 merge readiness is enforced on the trusted Ship/operator host outside the PR checkout using `ResolveSafeGhBinary` (which refuses any `gh` binary inside `cwd` or `workspace`), while external CI deployment-boundary separation remains tracked in active `712B7D3C`.
  5. Add a **Same-HEAD Freshness & Re-Evaluation (`587D82C1`)** subsection documenting `VerifySameHeadReviewStateFreshness`, `ComputeSameHeadStateFingerprint` (`state_fingerprint`), full multi-page post-pagination re-verification, how a chronologically latest (or highest `databaseId`) `PENDING` or `DISMISSED` Copilot review on `headRefOid` blocks with `WAITING_FOR_REVIEW` regardless of earlier completed reviews, and how to re-evaluate the gate when reviews or review threads change on the same `headRefOid` without a new push (while external GitHub webhook/event-driven check-run invalidation remains tracked in active `587D82C1`).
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
| **H1 — `NormalizeManagedTextBytes` vs `NormalizeManagedTextBytesForPath` trailing-newline contract** | `U1` (`235.001-T`) | Existing `TestCASCooperatingWritersRecomputeAfterLockContention` and `TestCASCheck1RetriesAfterSnapshotBecomesStale` in `internal/ops/caswrite_test.go` append `'1'`/`'2'`/`'!'` without trailing newlines and assert `"base12"` / `"external!"`. Keeping `NormalizeManagedTextBytes` unchanged for `caswrite.go` while introducing `NormalizeManagedTextBytesForPath` and `AtomicWriteManagedText` for full-document managed text producers (`R12` Phase 1 Go foundation) guarantees zero regressions in `caswrite_test.go`. |
| **H2 — Directory-handle-anchored (`os.OpenRoot`) per-segment traversal, non-blocking Unix leaf open & single-link verification (`InspectRegularSingleLinkFile`)** | `U4` (`235.004-T`), `U5` (`235.005-T`), `U6` (`235.006-T`), `U7` (`235.007-T`), `U8` (`235.008-T`) | Because `os.Root.Open(relPath)` follows symlinks that resolve inside the root, `ReadContainedReviewFile(workspaceRoot, candidatePath, maxBytes)` traverses `relPath` segment-by-segment from `curRoot, err := os.OpenRoot(resolvedWorkspaceRoot)` using `curRoot.Lstat(seg)` + `curRoot.OpenRoot(seg)` + `nextRoot.Stat(".")` + `curRoot.Lstat(seg)` + `os.SameFile(preSt, dotStat) && os.SameFile(dotStat, postSt)` on each ancestor directory segment and `curRoot.Lstat(leaf)` + non-blocking leaf open (`curRoot.OpenFile(leaf, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix / `curRoot.Open(leaf)` on Windows) + `InspectRegularSingleLinkFile(f)` + `f.Stat()` + `curRoot.Lstat(leaf)` + `os.SameFile(preLeafSt, fdStat) && os.SameFile(fdStat, postLeafSt)` at the leaf, blocking out-of-root and in-root ancestor/leaf symlinks/junctions, ancestor and leaf swap-and-restore races, regular-to-FIFO leaf swap hangs, and `nlink > 1` hard-link aliases. |
| **H3 — Distinguishing absent files (`fs.ErrNotExist`) from security refusals (`ErrPathEscape`) in `ReadReviewManifest`** | `U4` (`235.004-T`), `U6` (`235.006-T`) | `ReadContainedReviewFile` returns `fs.ErrNotExist` unwrapped when `curRoot.Lstat` / `curRoot.Open` reports the path does not exist, so `ReadReviewManifest` returns `ReviewManifestResult{Absent: true}` for a genuinely absent manifest and `QuarantineReadError` for any ancestor/leaf symlink, reparse point, or `nlink > 1` hard link. |
| **H4 — Chronologically latest `PENDING` / `DISMISSED` Copilot review on `headRefOid` & full multi-page post-pagination re-verification** | `U9` (`235.009-T`) | If an earlier Copilot review on `headRefOid` was `DISMISSED` and a *subsequent* Copilot review on the same `headRefOid` completed (`COMMENTED`, `CHANGES_REQUESTED`, or `APPROVED`), `latestOnHeadCompleted` is `true`. Whenever the chronologically latest (or highest `databaseId`) Copilot-authored review on `headRefOid` is in `PENDING` or `DISMISSED` state, `pendingOnSameHead` is `true` and the gate blocks with `WAITING_FOR_REVIEW` regardless of whether an earlier review on `headRefOid` completed or had its findings dispositioned. Furthermore, `verifyPostPaginationStateUnchanged` performs a full second paginated fetch across all pages, fails closed unconditionally (`VERIFY_FAILED` / `ERROR`) if any of the 4 GraphQL connections (`reviewRequests`, `reviews`, `reviewThreads`, `comments`) is missing or unparseable, and compares `ComputeSameHeadStateFingerprint` (including PR `issueComments` carrying disposition markers) of pass 1 against pass 2. |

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
| **III. Workspace Isolation & IV. CLI Containment** | `InspectRegularSingleLinkFile`, `ReadContainedReviewFile` (`os.OpenRoot`), `VerifyAuditFileSingleLink`, and `VerifyCheckpointUnchangedBeforeResolve` close the remaining hard-link (`nlink > 1`) and ancestor/leaf path-replacement TOCTOU gaps across `internal/ops`, `internal/gates`, and `internal/checkpoint`. |
| **V. Structured Observability** | `EvaluateLineEndingPreflight` emits `lone_cr_count`, `lone_cr_files`, `missing_eof_newline_count`, `missing_eof_newline_files`, `elapsed_ms`, `scanned_count`, and per-file `class`; `EvaluateReviewPayload` emits `state_fingerprint`. |
| **IX. Git-Friendly Persistence** | `NormalizeManagedTextBytesForPath` and `AtomicWriteManagedText` guarantee UTF-8 without BOM and canonical `LF` (or `.bat`/`.cmd` `CRLF` exception) across managed Go text producers (`R12` Phase 1 Go foundation). |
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
| `V6` | `.\.bin\gsd.exe gate line-endings --json` | Exit `0`, `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `missing_eof_newline_count: 0`, `elapsed_ms >= 0` |
| `V7` | `npx --yes markdownlint-cli2` across all modified `.md` files | `0` issues |

## Plan Review

Review pass 2: **PASS** (plan revision 4). See `docs/reviews/2026-11-15-option4-workflow-efficiency-write-boundary-and-gate-hardening-plan-review.md`.
