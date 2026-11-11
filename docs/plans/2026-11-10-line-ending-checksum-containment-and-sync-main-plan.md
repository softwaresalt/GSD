---
title: "Line-Ending Checksum Normalization, Verify-Workspace Symlink Containment, and SyncMain Three-Way Merge Verification"
description: "Implementation plan for Feature 230-F / Shipment 237-S harvesting stash entries 4FAFFB1E, 56C42010, 4F7B8BA7, and 21B5E77E (informed by parent spec EF9402A4 R11, R13, R15, R16)."
doc_type: guide
source: docs/plans/2026-11-10-line-ending-checksum-containment-and-sync-main-plan.md
date: 2026-11-10
plan_id: "line-ending-checksum-containment-and-sync-main"
artifact_version: 1
revision: 1
plan_revision: 1
plan_review_cycles: 1
status: "reviewed"
requires_plan_hardening: "no"
feature_id: "230-F"
shipment_id: "237-S"
stash_entries:
  - "4FAFFB1E"
  - "56C42010"
  - "4F7B8BA7"
  - "21B5E77E"
related_stash_entries:
  - "EF9402A4"
compound_refs:
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
source_history:
  - "created revision 1 from stash entries 4FAFFB1E, 56C42010, 4F7B8BA7, and 21B5E77E (informed by parent spec EF9402A4 R11/R13/R15/R16 and deliberation docs/decisions/2026-11-10-line-ending-checksum-containment-and-sync-main-deliberation.md)"
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md"
review_manifest: docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md
---

# Implementation Plan: Line-Ending Checksum Normalization, Verify-Workspace Symlink Containment, and SyncMain Three-Way Merge Verification

## Problem Frame

This plan implements Feature `230-F` / Shipment `237-S`, harvesting four scoped stash entries (`4FAFFB1E`, `56C42010`, `4F7B8BA7`, and `21B5E77E`) and advancing the P0 Line-Ending Reliability requirements (`R11`, `R13`, `R15`, `R16`) of parent specification `EF9402A4` (`docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md`, which remains active in `.backlogit/stash.jsonl` for subsequent waves):

1. **Symlink/Reparse Containment & LF-Normalized Checksum Verification in `verify-workspace` (`56C42010`, `4F7B8BA7`, `4FAFFB1E`, `EF9402A4` `R11`/`R13`/`R15`)**:
   * `VerifyWorkspaceMap` in `internal/verifyworkspace/verify.go` currently enforces symlink, reparse-point, regular-file, and size checks only on `.gsd/carry-forward.yaml` (`safeCarryForwardBytes`), while reading all other manifest-tracked `artifacts` via `os.Stat` + `os.ReadFile` and omitting `community_templates` checksum verification (`4F7B8BA7`). If a managed artifact path (or an ancestor directory inside the workspace) is replaced by a symlink or Windows junction/reparse point, or is a non-regular file, `os.Stat` and `os.ReadFile` follow the link or read unbounded bytes.
   * `VerifyWorkspaceMap` computes `actChecksum` in `checksum_scan` over raw working-tree bytes (`sha256Bytes(fileBytes)`), whereas `checkCapabilityPackEnforcement` normalizes `\r\n` to `\n`. On a Windows checkout with `core.autocrlf=true`, any LF-checksummed text artifact checked out with CRLF line endings falsely reports `user-modified` drift (`56C42010`).
   * `.gitattributes` pins `.github/**` to `text eol=lf` via a directory glob, but lacks explicit per-path `text eol=lf` pins for `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json` (`4FAFFB1E`, `56C42010`).

2. **`SyncMainWithCarryForward` Three-Way Merge Carry-Forward Verification (`21B5E77E` Item 5)**:
   * Items 1–4 of `21B5E77E` (from PR #75 Round 3 Copilot review on `236-S` / `229-F`) were already landed in `236-S`:
     1. `229.001-T`: `--no-optional-locks` in `FilesystemTopologyReaders.WorktreeStatus` (`internal/gates/worktree.go:189`).
     2. `229.004-T`: Multi-package `[no tests to run]` handling in `ValidateNonVacuousTestRun` (`internal/gates/line_endings.go`).
     3. `229.006-T`: Canonical `gates.ClosureArtifactComplete` predicate in `VerifyCheckpointTerminalCondition` (`internal/checkpoint/finalize.go:349`).
     4. `229.006-T`: `gates.ResolveClosureDir` in `VerifyCheckpointTerminalCondition` (`internal/checkpoint/finalize.go:313`).
   * **Item 5 (`229.007-T`)** in `internal/gitops/sync_main.go:220` remains: after `git checkout <defaultBranch>`, `git pull --ff-only origin <defaultBranch>`, and `git stash apply --index <stashOID>`, `SyncMainWithCarryForward` currently checks `post.WorktreeSHA256 != pre.WorktreeSHA256 || post.IndexSHA256 != pre.IndexSHA256`. When `origin/<defaultBranch>` advances a carry-forward file (e.g., `.backlogit/stash.jsonl` or `.backlogit/archive/stash.jsonl`) with non-conflicting commits while the local worktree also has dirty carry-forward changes, `git stash apply --index` performs a clean three-way merge so the restored file contains both upstream and local deltas, causing `post != pre` to fail closed with a false `CARRY_FORWARD_DIGEST_MISMATCH`.

3. **Cross-Platform `.gitattributes` & `21B5E77E` Gate Regression Suite (`4FAFFB1E`, `21B5E77E`, `EF9402A4` `R16`)**:
   * Regression tests in `internal/gates/line_endings_test.go` and `internal/checkpoint/finalize_test.go` are required to verify that every manifest-listed artifact in `.gsd/harness-manifest.yaml` resolves to `eol: lf` via `git check-attr`, that `ValidateNonVacuousTestRun` permits selective multi-package `go test` runs where at least one package runs tests while another reports `[no tests to run]`, and that `VerifyCheckpointTerminalCondition` directly enforces `gates.ResolveClosureDir` and rejects `READY_WITH_CONDITIONS` closure artifacts with `satisfied: false` conditions.

### Requires Plan Hardening

`Requires plan hardening: no` — This plan touches 7 files across 3 tightly bounded Go/config units without modifying JSON schemas, CLI command flags, or template/mirror pairs.

---

## Requirements Trace

| Req ID | Source Stash / Spec | Target Implementation Action | Implementing Unit |
|---|---|---|---|
| `R-VW-1` | `4F7B8BA7`, `EF9402A4` `R15` | Enforce workspace containment, per-component symlink/reparse rejection (`os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint`), regular-file check, and bounded size reads (`safeInstalledArtifactBytes`) across all `manifest["artifacts"]` and `manifest["community_templates"]` checksum scans in `internal/verifyworkspace/verify.go`, reporting `status: "unreadable"` and `unsafe-installed-artifact` warning/blocker instead of following links outside the workspace. | `230.001-T` (`U1`) |
| `R-VW-2` | `56C42010`, `EF9402A4` `R11`, `R13` | Compute `actChecksum` in `internal/verifyworkspace/verify.go` in the canonical LF-normalized domain (`canonicalInstalledArtifactDigest`, normalizing `\r\n` -> `\n` for non-`.bat`/`.cmd` UTF-8 text without stripping leading UTF-8 BOM) so CRLF Windows checkouts under `core.autocrlf=true` verify cleanly against LF-pinned manifest checksums while BOM injection still flags drift. | `230.001-T` (`U1`) |
| `R-GA-1` | `4FAFFB1E`, `56C42010`, `EF9402A4` `R13` | Audit `.gitattributes` against `.gsd/harness-manifest.yaml` and add explicit `text eol=lf` pins for `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json` so every manifest-tracked and root MCP config artifact is pinned to LF. | `230.001-T` (`U1`), `230.003-T` (`U3`) |
| `R-SM-1` | `21B5E77E` (Item 5) | Capture pre-pull `HEAD:<rel>` base blob alongside pre-stash working-tree and index content in `SyncMainWithCarryForward` (`internal/gitops/sync_main.go`); when `<defaultBranch>` advances `<rel>` non-conflictingly, verify `post.WorktreeSHA256` and `post.IndexSHA256` against the three-way merge result (`git merge-file -p`) before dropping `stashOID`. | `230.002-T` (`U2`) |
| `R-RG-1` | `4FAFFB1E`, `21B5E77E` (Items 1–4), `EF9402A4` `R16` | Add regression tests in `internal/gates/line_endings_test.go` and `internal/checkpoint/finalize_test.go` locking in `.gitattributes` `eol: lf` coverage for all `.gsd/harness-manifest.yaml` artifacts, multi-package `ValidateNonVacuousTestRun` behavior, and direct `VerifyCheckpointTerminalCondition` enforcement of `gates.ResolveClosureDir` and `gates.ClosureArtifactComplete`. | `230.003-T` (`U3`) |

---

## Implementation Units

Every unit below adheres strictly to the **2-Hour Rule** (≤3 files, <5 functions, <4 test scenarios per task) and **Width Isolation**.

### Unit 1 (`230.001-T`): `verify-workspace` Symlink/Reparse Containment & LF-Normalized Manifest Checksum Verification

* **Covers**: `R-VW-1`, `R-VW-2`, `R-GA-1` (`56C42010`, `4F7B8BA7`, `4FAFFB1E`, `EF9402A4` `R11`/`R13`/`R15`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: M`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  * `internal/verifyworkspace/verify.go`
  * `internal/verifyworkspace/verify_test.go`
  * `.gitattributes`
* **Functions Modified / Added (3 functions in `internal/verifyworkspace/verify.go`)**:
  1. `safeInstalledArtifactBytes(workspacePath, relPath string, maxBytes int64) ([]byte, bool, error)`:
     - Validates `relPath` via `resolveContainedRel(workspacePath, relPath)`.
     - Walks each relative path segment under `workspacePath` using `os.Lstat` and `backlogroot.IsSymlinkOrReparsePoint`, returning `(nil, true, os.ErrNotExist)` only when a segment does not exist and no ancestor is a link/reparse point, and returning `(nil, false, err)` when any ancestor or the leaf is a symlink, reparse point/junction, or irregular file (`os.ModeSymlink|os.ModeIrregular`).
     - Opens the leaf, verifies `f.Stat()` is a regular file with `os.SameFile(lstatInfo, openInfo)`, and reads up to `maxBytes+1` bytes via `io.LimitReader` (`carryForwardMaxBytes = 64 KiB` for `.gsd/carry-forward.yaml`; `installedArtifactMaxBytes = 4 MiB` for all other managed artifacts).
     - `safeCarryForwardBytes(workspacePath, path string)` delegates to `safeInstalledArtifactBytes` so existing `carryforward_safe_test.go` callers share one canonical implementation.
  2. `canonicalInstalledArtifactDigest(relPath string, raw []byte) string`:
     - If `bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf})`, hashes `raw` without stripping the BOM so a BOM-corrupted file never matches an LF no-BOM manifest checksum (`R11`).
     - Otherwise normalizes managed text bytes via `ops.NormalizeManagedTextBytes(relPath, raw)` (which converts `\r\n` -> `\n` for valid UTF-8 non-binary, non-`.bat`/`.cmd`, non-`.patch` text files) and returns `sha256Bytes(...)`.
  3. `VerifyWorkspaceMap` (`internal/verifyworkspace/verify.go`):
     - Uses `safeInstalledArtifactBytes` and `canonicalInstalledArtifactDigest` for every entry in `manifest["artifacts"]` and `manifest["community_templates"]` (`installed_path` / `installed_checksum`).
     - When `safeInstalledArtifactBytes` reports an unsafe or unreadable artifact (`!missing && err != nil`), records `{"path": relPath, "status": "unreadable", "reason": ...}` in `checksum_scan`, appends an `unsafe-installed-artifact` warning, and for non-advisory artifacts (`relPath != ".gsd/carry-forward.yaml"`) appends an `unsafe-installed-artifact` blocker and skips reading `wsFile` during startup-script classification and workspace-mode template staging.
* **`.gitattributes` Updates**:
  * Add explicit `text eol=lf` pins for `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json`.
* **TDD Verification Scenarios (`internal/verifyworkspace/verify_test.go`, 3 scenarios)**:
  1. `TestVerifyWorkspace_RejectsSymlinkedArtifactAndCommunityTemplate`: Creates a workspace where a manifest-tracked artifact and a `community_templates` `installed_path` are symlinks pointing to a file outside the workspace root; verifies `VerifyWorkspaceMap` never reads the outside target, records `status: "unreadable"` in `checksum_scan`, and emits `unsafe-installed-artifact` warnings and blockers (`Status == "FAIL"`).
  2. `TestVerifyWorkspace_CRLFWorkingTreeVerifiesAgainstLFManifestChecksums`: Writes manifest-tracked markdown/YAML/JSON artifacts with `\r\n` line endings (simulating a Windows `core.autocrlf=true` checkout) against LF-computed SHA-256 manifest checksums; verifies `VerifyWorkspace` passes with `status: "unchanged"` in `checksum_scan` while a BOM-prefixed file is still flagged as `status: "user-modified"`.
  3. `TestGitattributes_ExplicitPinsForCopilotInstructionsOutputTimestampsAndMCP`: Verifies `.gitattributes` contains explicit `text eol=lf` entries for `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json`.

### Unit 2 (`230.002-T`): `SyncMainWithCarryForward` Three-Way Merge Carry-Forward Verification

* **Covers**: `R-SM-1` (`21B5E77E` Item 5)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: M`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  * `internal/gitops/sync_main.go`
  * `internal/gitops/sync_main_test.go`
* **Functions Modified / Added (3 functions in `internal/gitops/sync_main.go`)**:
  1. `capturePathDigests(ctx context.Context, workspace, rel string) FileDigestPair`:
     - Captures `HeadSHA256` and `HeadBytes` (via `git --literal-pathspecs show HEAD:<rel>` when `<rel>` exists in `HEAD`), alongside `WorktreeSHA256`, `WorktreeBytes`, `IndexSHA256`, `IndexBytes`, and `IndexStaged` (`IndexSHA256 != HeadSHA256`).
  2. `threeWayMergeCarryForwardDigest(ctx context.Context, workspace, rel string, currentBytes, baseBytes, otherBytes []byte) (string, bool)`:
     - Writes `currentBytes`, `baseBytes`, and `otherBytes` (LF-normalized via `ops.NormalizeManagedTextBytes(rel, ...)`) to temporary files inside a bounded temp directory and runs `git merge-file -p <current> <base> <other>`.
     - When `git merge-file -p` exits `0` (clean non-conflicting three-way merge), returns `(canonicalBytesDigest(rel, res.Stdout), true)`; otherwise returns `("", false)`.
  3. `verifyPostRestoreDigests(ctx context.Context, workspace, rel string, pre, post FileDigestPair) bool` (called by `SyncMainWithCarryForward`):
     - Fast path: if `post.WorktreeSHA256 == pre.WorktreeSHA256 && post.IndexSHA256 == pre.IndexSHA256`, returns `true`.
     - Three-way merge path: when `pre.HeadSHA256 != ""` and post-pull `HEAD:<rel>` (`post.HeadSHA256`) advanced (`post.HeadSHA256 != pre.HeadSHA256`), computes the expected working-tree digest via `threeWayMergeCarryForwardDigest(ctx, workspace, rel, pre.WorktreeBytes, pre.HeadBytes, post.HeadBytes)` and the expected index digest (either `post.HeadSHA256` when `!pre.IndexStaged`, or `threeWayMergeCarryForwardDigest(ctx, workspace, rel, pre.IndexBytes, pre.HeadBytes, post.HeadBytes)` when `pre.IndexStaged`), returning `true` iff both match `post.WorktreeSHA256` and `post.IndexSHA256`.
* **TDD Verification Scenarios (`internal/gitops/sync_main_test.go`, 2 scenarios)**:
  1. `TestSyncMain_NonConflictingUpstreamAdvanceVerifiesThreeWayMerge`: Advances `origin/main` with a non-conflicting line prepended to `.backlogit/archive/stash.jsonl` while the local branch has an unstaged dirty line appended to `.backlogit/archive/stash.jsonl` (and a staged+unstaged delta on `.backlogit/stash.jsonl`); verifies `SyncMainWithCarryForward` succeeds (`OutcomeMainSynced`), preserves both upstream and local carry-forward lines, and drops the transient stash entry.
  2. `TestSyncMain_TamperedPostRestoreFailsClosedWithDigestMismatch`: Verifies `verifyPostRestoreDigests` returns `false` (and `SyncMainWithCarryForward` refuses with `CodeCarryForwardDigestMismatch` while retaining `refs/stash`) when the post-restore file content matches neither the pre-stash digest nor the three-way merge result.

### Unit 3 (`230.003-T`): Cross-Platform `.gitattributes` & `21B5E77E` Gate Regression Suite

* **Covers**: `R-GA-1`, `R-RG-1` (`4FAFFB1E`, `21B5E77E` Items 1–4, `EF9402A4` `R16`)
* **Dependencies**: `230.001-T`, `230.002-T`
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  * `internal/gates/line_endings_test.go`
  * `internal/checkpoint/finalize_test.go`
* **Functions Added (2 test functions)**:
  1. `TestManifestArtifactsPinnedToLFInGitattributes` (`internal/gates/line_endings_test.go`):
     - Reads `.gsd/harness-manifest.yaml` from the repository root, extracts all `artifacts[].path` entries plus `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json`, pipes them to `git check-attr --stdin eol`, and asserts every path resolves to `eol: lf`. Also exercises `ValidateNonVacuousTestRun` on multi-package `go test` runs (including `go test -json` streams) where one package outputs `[no tests to run]` while another executes tests (`21B5E77E` Item 2).
  2. `TestVerifyCheckpointTerminalCondition_CustomClosureDirAndUnsatisfiedConditions` (`internal/checkpoint/finalize_test.go`):
     - Directly invokes `VerifyCheckpointTerminalCondition` with a custom `docs.subdirectories.closure` configured in `.gsd/config.yaml` (`gates.ResolveClosureDir`, `21B5E77E` Item 4): verifies that a `READY_WITH_CONDITIONS` closure artifact on `origin/main` with any `satisfied: false` condition is rejected (`gates.ClosureArtifactComplete`, `21B5E77E` Item 3), and once all conditions have `satisfied: true` and non-empty `evidence`, `VerifyCheckpointTerminalCondition` returns a valid `shipment_closed` `TerminalProof`.

---

## Verification & Acceptance

1. `go test -count=1 ./internal/verifyworkspace/... ./internal/gitops/... ./internal/gates/... ./internal/checkpoint/...` passes with zero failures.
2. `.\.bin\gsd.exe gate line-endings --json` exits `0` with `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`.
3. `.\.bin\gsd.exe verify` passes on the repository (`Status: PASS`, 0 blockers).

## Plan Review

Review pass 1: **PASS** (plan revision 1). See `docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md`.
