---
title: "Line-Ending Checksum Normalization, Verify-Workspace Symlink Containment, and SyncMain Three-Way Merge Verification"
description: "Implementation plan for Feature 230-F / Shipment 237-S harvesting stash entries 4FAFFB1E, 56C42010, 4F7B8BA7, 21B5E77E, and 8C075348 (informed by parent spec EF9402A4 R11, R13, R15, R16 and operator YAML decoupling directive)."
doc_type: guide
source: docs/plans/2026-11-10-line-ending-checksum-containment-and-sync-main-plan.md
date: 2026-11-10
plan_id: "line-ending-checksum-containment-and-sync-main"
artifact_version: 2
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "reviewed"
requires_plan_hardening: "no"
feature_id: "230-F"
shipment_id: "237-S"
stash_entries:
  - "4FAFFB1E"
  - "56C42010"
  - "4F7B8BA7"
  - "21B5E77E"
  - "8C075348"
related_stash_entries:
  - "EF9402A4"
compound_refs:
  - "docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md"
  - "docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-09-29-backlogit-1-11-flat-cascade-leaves-linked-deliberations.md"
source_history:
  - "created revision 1 from stash entries 4FAFFB1E, 56C42010, 4F7B8BA7, and 21B5E77E (informed by parent spec EF9402A4 R11/R13/R15/R16 and deliberation docs/decisions/2026-11-10-line-ending-checksum-containment-and-sync-main-deliberation.md)"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md"
  - "revision 2: added Unit 4 (230.004-T) from stash entry 8C075348 and operator YAML decoupling directive"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md"
review_manifest: docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md
---

# Implementation Plan: Line-Ending Checksum Normalization, Verify-Workspace Symlink Containment, and SyncMain Three-Way Merge Verification

## Problem Frame

This plan implements Feature `230-F` / Shipment `237-S`, harvesting five scoped stash entries (`4FAFFB1E`, `56C42010`, `4F7B8BA7`, `21B5E77E`, and `8C075348`) and advancing the P0 Line-Ending Reliability requirements (`R11`, `R13`, `R15`, `R16`) of parent specification `EF9402A4` (`docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md`, which remains active in `.backlogit/stash.jsonl` for subsequent waves):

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

4. **YAML-Configurable Backlogit Engine Version Compatibility (`8C075348` + Operator Decoupling Directive)**:
   * During `237-S` post-merge closure, `gsd shipment cascade-close --classify-only` returned `classifier_verdict: CASCADE` (`qualifying_feature_ids: ["230-F"]`), but `engine_verdict: UNVERIFIED` because `internal/gates/engine_registry.go` hard-codes `VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}` while the workspace's `.\.bin\backlogit.exe` is `1.13.0` (`5d47e8d`), forcing `safe_close`, which `backlogit 1.13.0` refuses at Step 8 (`move 237-S --status shipped` exit 9).
   * Decoupling GSD's Go code from backlogit's release version numbers so `.gsd/config.yaml` (and/or `.gsd/backlog-registry.yaml`) controls the accepted backlogit minor lines (`["1.11", "1.12", "1.13"]`)—with `"1.13"` enabled strictly via YAML while compiled Go defaults remain `"1.11"`/`"1.12"` (`1.10` where behavior-specific) when no YAML override is present—enables `237-S` and all future shipments to close cleanly via `CASCADE` without recompiling GSD whenever backlogit upgrades.

### Requires Plan Hardening

`Requires plan hardening: no` — This plan touches 10 files across 4 tightly bounded Go/config units without modifying JSON schemas, CLI command flags, or template/mirror pairs.

---

## Requirements Trace

| Req ID | Source Stash / Spec | Target Implementation Action | Implementing Unit |
|---|---|---|---|
| `R-VW-1` | `4F7B8BA7`, `EF9402A4` `R15` | Enforce descriptor-rooted workspace containment (`os.OpenRoot(workspacePath)`), per-component symlink/reparse rejection (`os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint`) with pre- and post-open ancestor `os.SameFile` verification, pre-open and post-open `Mode().IsRegular()` checks (rejecting FIFOs/devices before `Open`), and bounded size reads (`safeInstalledArtifactBytes`) across initial `.gsd/{harness-manifest,config,workspace-profile,backlog-registry}.yaml` loads (`verify.go:1596,1618,1632,1645`), all `manifest["artifacts"]`, `manifest["community_templates"]`, and all downstream passes (`checkCopilotCodeReviewInstruction`, `checkCapabilityPackEnforcement`, startup-script/workspace-mode staging, frontmatter conformity scans at `verify.go:1943,1959`, workspace-identity checks at `verify.go:2004`, and `runPortabilityScan` at `verify.go:1166,2017`), reporting `status: "unreadable"` and `unsafe-installed-artifact` warning/blocker instead of following links or blocking on FIFOs. | `230.001-T` (`U1`) |
| `R-VW-2` | `56C42010`, `EF9402A4` `R11`, `R13` | Evaluate manifest, community, and `checkCapabilityPackEnforcement` (`verify.go:1420-1422`) checksum equivalence in `internal/verifyworkspace/verify.go` (`installedArtifactChecksumMatches` / `canonicalInstalledArtifactDigest`) with backward-compatible matching: check raw working-tree SHA-256 (`sha256Bytes(raw) == expChecksum`, preserving compatibility with legacy raw-CRLF checksums and `.github/skills/tune-harness/SKILL.md:488-495` producer guidance without expanding the 3-file budget) before falling back to LF-normalized equivalence (`ops.NormalizeManagedTextBytes` when no UTF-8 BOM prefix is present), so both legacy raw-CRLF checksums and LF-pinned manifest checksums on CRLF Windows checkouts verify as `unchanged` across `checksum_scan` and `checkCapabilityPackEnforcement` while BOM injection still flags drift. | `230.001-T` (`U1`) |
| `R-GA-1` | `4FAFFB1E`, `56C42010`, `EF9402A4` `R13` | Audit `.gitattributes` against `.gsd/harness-manifest.yaml` and add explicit `text eol=lf` pins for `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json` so every manifest-tracked and root MCP config artifact is pinned to LF. | `230.001-T` (`U1`), `230.003-T` (`U3`) |
| `R-SM-1` | `21B5E77E` (Item 5) | Capture pre-pull `HEAD:<rel>` base blob and explicit existence booleans (`HeadExists`, `WorktreeExists`, `IndexExists`) alongside pre-stash working-tree and index content in `SyncMainWithCarryForward` (`internal/gitops/sync_main.go`); take the `post == pre` equality shortcut ONLY when `post.HeadExists == pre.HeadExists && post.HeadSHA256 == pre.HeadSHA256`, distinguish absent paths (`Exists == false`) from existing 0-byte empty files (`Exists == true`), and whenever `<defaultBranch>` advances `<rel>`, require `post` existence and digests to match the three-way merge result (`git merge-file -p` or clean both-sides deletion) before dropping `stashOID`. | `230.002-T` (`U2`) |
| `R-RG-1` | `4FAFFB1E`, `21B5E77E` (Items 1–4), `EF9402A4` `R16` | Add regression tests in `internal/gates/line_endings_test.go` and `internal/checkpoint/finalize_test.go` locking in `.gitattributes` `eol: lf` coverage for all `.gsd/harness-manifest.yaml` artifacts, multi-package `ValidateNonVacuousTestRun` behavior, and direct `VerifyCheckpointTerminalCondition` enforcement of `gates.ResolveClosureDir` and `gates.ClosureArtifactComplete`. | `230.003-T` (`U3`) |
| `R-EC-1` | `8C075348` + operator YAML decoupling directive | Decouple accepted backlogit minor lines from hard-coded Go slices in `internal/gates/engine_registry.go` (`LoadWorkspaceEngineCompatibility`, `AssessCascadeEngineSemanticsForWorkspace`, `EvaluateEngineRegistryCompatibilityForWorkspace`), keep compiled Go defaults at `1.11`/`1.12` (`1.10` where behavior-specific) with zero hard-coding of `"1.13"` in Go source, configure `backlog.verified_cascade_minor_lines: ["1.11", "1.12", "1.13"]` and `backlog.verified_minor_lines: ["1.10", "1.11", "1.12", "1.13"]` in `.gsd/config.yaml`, and add unit tests in `internal/gates/engine_registry_test.go`. | `230.004-T` (`U4`) |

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
     - Walks each relative path segment under `workspacePath` using `os.Lstat` and `backlogroot.IsSymlinkOrReparsePoint` (recording each ancestor directory's `os.FileInfo`), returning `(nil, true, os.ErrNotExist)` only when a segment does not exist and no ancestor is a link/reparse point.
     - Rejects the leaf **before opening** if `backlogroot.IsSymlinkOrReparsePoint(lstatInfo)` is true OR `!lstatInfo.Mode().IsRegular()` (so a FIFO/named pipe, socket, device, or directory is rejected pre-open and can never block indefinitely on `Open`).
     - Opens the leaf via Go 1.24's descriptor-rooted, no-follow `os.OpenRoot(workspacePath)` (`root.Lstat(rel)` + `root.Open(rel)`), verifies `f.Stat()` is a regular file with `os.SameFile(lstatInfo, openInfo)`, and re-verifies every ancestor segment with `os.Lstat` + `!backlogroot.IsSymlinkOrReparsePoint` + `os.SameFile(preAncestorInfo, postAncestorInfo)` after open so an ancestor directory swapped with an outside-pointing symlink between segment checks and leaf open is deterministically rejected before any bytes are returned. Reads up to `maxBytes+1` bytes via `io.LimitReader` (`carryForwardMaxBytes = 64 KiB` for `.gsd/carry-forward.yaml`; `installedArtifactMaxBytes = 4 MiB` for all other managed artifacts).
     - `safeCarryForwardBytes(workspacePath, path string)` delegates to `safeInstalledArtifactBytes` so existing `carryforward_safe_test.go` callers share one canonical implementation.
  2. `canonicalInstalledArtifactDigest(relPath string, raw []byte) string` & backward-compatible matching:
     - If `bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf})`, hashes `raw` without stripping the BOM so a BOM-corrupted file never matches an LF no-BOM manifest checksum (`R11`).
     - Otherwise normalizes managed text bytes via `ops.NormalizeManagedTextBytes(relPath, raw)` (which converts `\r\n` -> `\n` for valid UTF-8 non-binary, non-`.bat`/`.cmd`, non-`.patch` text files) and returns `sha256Bytes(...)`.
     - When comparing an installed artifact against `expChecksum`, check raw working-tree SHA-256 first (`rawChecksum := sha256Bytes(fileBytes); if rawChecksum == expChecksum { actChecksum = rawChecksum; status = "unchanged" }`) before falling back to `lfChecksum := canonicalInstalledArtifactDigest(relPath, fileBytes)` (when `lfChecksum == expChecksum`, record `actChecksum = lfChecksum` and `status = "unchanged"`). This preserves full backward compatibility for unchanged legacy CRLF-checksummed artifacts and keeps existing raw-working-tree producer guidance (`.github/skills/tune-harness/SKILL.md:488-495`) valid without expanding the 3-file unit budget.
  3. `VerifyWorkspaceMap` & downstream check consumers (`internal/verifyworkspace/verify.go`):
     - Routes the initial `.gsd/harness-manifest.yaml`, `.gsd/config.yaml`, `.gsd/workspace-profile.yaml`, and `.gsd/backlog-registry.yaml` YAML loads (`verify.go:1596,1618,1632,1645`) through `safeInstalledArtifactBytes` before parsing YAML, so a pre-scan external symlink or FIFO on any of those files is rejected immediately (emitting an `unsafe-installed-artifact` warning/blocker and skipping the unsafe load) before the artifact loop runs.
     - Uses `safeInstalledArtifactBytes` and the shared backward-compatible raw-first/LF-fallback checksum matcher for every entry in `manifest["artifacts"]`, `manifest["community_templates"]` (`installed_path` / `installed_checksum`), AND `checkCapabilityPackEnforcement` (`verify.go:1420-1422`).
     - Routes downstream targeted-check, frontmatter, workspace-identity, and portability file reads (`checkCopilotCodeReviewInstruction` at `verify.go:1294`, `checkCapabilityPackEnforcement` at `verify.go:1414`, startup-script / workspace-mode staging reads at `verify.go:1811,1918`, frontmatter conformity reads at `verify.go:1943,1959`, workspace-identity reads at `verify.go:2004`, and `runPortabilityScan` at `verify.go:1166,2017`) through `safeInstalledArtifactBytes` (and honors rejected-path exclusions) instead of `os.ReadFile`, so a rejected external symlink or FIFO is never reopened or followed by any downstream pass in `VerifyWorkspaceMap`.
     - When `safeInstalledArtifactBytes` reports an unsafe or unreadable artifact (`!missing && err != nil`), records `{"path": relPath, "status": "unreadable", "reason": ...}` in `checksum_scan`, appends an `unsafe-installed-artifact` warning, and for non-advisory artifacts (`relPath != ".gsd/carry-forward.yaml"`) appends an `unsafe-installed-artifact` blocker and skips reading `wsFile` during startup-script classification, targeted checks, workspace-mode template staging, frontmatter conformity scans (`verify.go:1943,1959`), and `runPortabilityScan` (`verify.go:1166,2017`).
* **`.gitattributes` Updates**:
  * Add explicit `text eol=lf` pins for `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json`.
* **TDD Verification Scenarios (`internal/verifyworkspace/verify_test.go`, 3 scenarios)**:
  1. `TestVerifyWorkspace_RejectsSymlinkedArtifactAndCommunityTemplate`: Verifies end-to-end across all `VerifyWorkspaceMap` passes (including checksum scan, targeted checks, frontmatter conformity scans at `verify.go:1943,1959`, workspace-identity checks, and `runPortabilityScan` at `verify.go:1166,2017`) that (a) a pre-scan symlinked `.gsd/config.yaml` (or `.gsd/workspace-profile.yaml` / `.gsd/backlog-registry.yaml`), (b) a manifest-tracked Markdown artifact (including `.github/instructions/capability-pack-enforcement.instructions.md` consumed by `checkCapabilityPackEnforcement`, frontmatter scans, and `runPortabilityScan`) and a `community_templates` `installed_path` that are symlinks pointing outside the workspace root, (c) a non-regular file mode rejected pre-open before `Open` (preventing FIFO hangs across every pass), and (d) a simulated ancestor directory replacement (`os.SameFile` mismatch / `os.OpenRoot` rejection) never read outside bytes, record `status: "unreadable"` in `checksum_scan`, fail safely without following links in any downstream pass, and emit `unsafe-installed-artifact` warnings and blockers (`Status == "FAIL"`).
  2. `TestVerifyWorkspace_CRLFWorkingTreeVerifiesAgainstLFManifestChecksums`: Writes manifest-tracked markdown/YAML/JSON artifacts (including `.github/instructions/capability-pack-enforcement.instructions.md` with retrieval pack `agent-engram` enabled) with `\r\n` line endings (simulating a Windows `core.autocrlf=true` checkout) against (a) LF-computed SHA-256 manifest checksums AND (b) legacy raw-CRLF-computed SHA-256 manifest checksums; verifies both pass with `status: "unchanged"` in `checksum_scan` and `targeted_checks["capability_pack_enforcement"]["ok"] == true`, while a BOM-prefixed file is still flagged as `status: "user-modified"`.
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
     - Captures `HeadExists`, `HeadSHA256`, and `HeadBytes` (via `git --literal-pathspecs show HEAD:<rel>` when `<rel>` exists in `HEAD`), alongside `WorktreeExists`, `WorktreeSHA256`, `WorktreeBytes`, `IndexExists`, `IndexSHA256`, `IndexBytes`, and `IndexStaged` (`IndexExists != HeadExists || IndexSHA256 != HeadSHA256`), explicitly distinguishing an absent path (`Exists == false`, digest `""`) from an existing 0-byte empty file (`Exists == true`, digest SHA-256(empty)).
  2. `threeWayMergeCarryForwardDigest(ctx context.Context, workspace, rel string, currentExists bool, currentBytes []byte, baseExists bool, baseBytes []byte, otherExists bool, otherBytes []byte) (expectedExists bool, expectedDigest string, ok bool)`:
     - Handles explicit deletion/existence semantics before content merging: if `!otherExists` and (`!currentExists` || (`baseExists && bytes.Equal(currentBytes, baseBytes)`)), or if `!currentExists` and `baseExists && bytes.Equal(otherBytes, baseBytes)`, returns `(false, "", true)` (clean deletion where the restored path must be absent, `Exists == false`, never matched by an existing 0-byte file); if one side deleted and the other side modified content (`!otherExists != !currentExists`), returns `(false, "", false)` (modify/delete conflict).
     - When both `currentExists` and `otherExists` are true, writes `currentBytes`, `baseBytes` (empty when `!baseExists`), and `otherBytes` (LF-normalized via `ops.NormalizeManagedTextBytes(rel, ...)`) to temporary files inside a bounded temp directory and runs `git merge-file -p <current> <base> <other>`. When `git merge-file -p` exits `0`, returns `(true, canonicalBytesDigest(rel, res.Stdout), true)`; otherwise returns `(false, "", false)`.
  3. `verifyPostRestoreDigests(ctx context.Context, workspace, rel string, pre, post FileDigestPair) bool` (called by `SyncMainWithCarryForward`):
     - Fast path (ONLY when `HEAD:<rel>` did not change, i.e., `post.HeadExists == pre.HeadExists && post.HeadSHA256 == pre.HeadSHA256`): returns `post.WorktreeExists == pre.WorktreeExists && post.WorktreeSHA256 == pre.WorktreeSHA256 && post.IndexExists == pre.IndexExists && post.IndexSHA256 == pre.IndexSHA256`. If `post.HeadExists != pre.HeadExists || post.HeadSHA256 != pre.HeadSHA256`, the fast-path shortcut is never taken so stale unmerged pre-stash bytes cannot bypass upstream changes.
     - Three-way merge path: when post-pull `HEAD:<rel>` changed (`post.HeadExists != pre.HeadExists || post.HeadSHA256 != pre.HeadSHA256`), computes the expected working-tree `(expWTExists, expWTDigest, ok)` via `threeWayMergeCarryForwardDigest` and the expected index `(expIdxExists, expIdxDigest, ok)` (either `(post.HeadExists, post.HeadSHA256, true)` when `!pre.IndexStaged`, or `threeWayMergeCarryForwardDigest` over `pre.IndexExists`/`pre.IndexBytes` when `pre.IndexStaged`), returning `true` iff `ok` holds for both and `post.WorktreeExists == expWTExists && post.WorktreeSHA256 == expWTDigest && post.IndexExists == expIdxExists && post.IndexSHA256 == expIdxDigest`.
* **TDD Verification Scenarios (`internal/gitops/sync_main_test.go`, 2 scenarios)**:
  1. `TestSyncMain_NonConflictingUpstreamAdvanceVerifiesThreeWayMerge`: Verifies (a) advancing `origin/main` with a non-conflicting line prepended to `.backlogit/archive/stash.jsonl` while the local branch has an unstaged dirty line appended to `.backlogit/archive/stash.jsonl` (and a staged+unstaged delta on `.backlogit/stash.jsonl`) succeeds (`OutcomeMainSynced`), preserves both upstream and local carry-forward lines, and drops the transient stash entry, and (b) when both local and upstream delete a carry-forward path, `verifyPostRestoreDigests` accepts `Exists == false` and rejects an existing 0-byte empty file (`Exists == true`).
  2. `TestSyncMain_TamperedPostRestoreFailsClosedWithDigestMismatch`: Verifies `verifyPostRestoreDigests` returns `false` (and `SyncMainWithCarryForward` refuses with `CodeCarryForwardDigestMismatch` while retaining `refs/stash`) both (a) when `post.HeadSHA256 != pre.HeadSHA256` but `post` still holds the stale pre-stash `pre` bytes (missing the upstream advance), and (b) when the post-restore file content is tampered to match neither the pre-stash digest nor the three-way merge result.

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

### Unit 4 (`230.004-T`): YAML-Configurable Backlogit Engine Version Compatibility

* **Covers**: `R-EC-1` (`8C075348` + operator YAML decoupling directive)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red → Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  * `internal/gates/engine_registry.go`
  * `internal/gates/engine_registry_test.go`
  * `.gsd/config.yaml`
* **Functions Added / Modified (3 functions in `internal/gates/engine_registry.go`)**:
  1. `LoadWorkspaceEngineCompatibility(workspaceRoot string) (cascadeMinorLines []string, behaviorMinorLines map[string][]string)`:
     - Reads `<workspaceRoot>/.gsd/config.yaml` (`backlog.verified_cascade_minor_lines`, `backlog.verified_minor_lines`, `backlog.engine_compatibility.verified_cascade_minor_lines`, `backlog.engine_compatibility.verified_minor_lines`, `backlog.engine_compatibility.behaviors`) and `<workspaceRoot>/.gsd/backlog-registry.yaml` (`engine_compatibility.verified_cascade_minor_lines`, `engine_compatibility.verified_minor_lines`, `engine_compatibility.behaviors`).
     - Resolves `workspaceRoot` from the provided `workspaceRoot`, `GSD_WORKSPACE`, or (when `flag.Lookup("test.v") == nil`, i.e. outside unconfigured `go test` callers) the current working directory / `version.Home()`.
     - Keeps the compiled Go baseline slices (`VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}` and `BacklogitEngineCompatibilityRegistry` entries `1.10/1.11/1.12`) un-hardcoded for `"1.13"` so `"1.13"` is loaded strictly from `.gsd/config.yaml` (zero hard-coding of `"1.13"` in Go source, preserving unconfigured unit-test fixtures such as `internal/shipmentclose/shipmentclose_test.go:154` within the 3-file budget while real CLI invocations and workspace-scoped calls resolve `"1.13"` from `.gsd/config.yaml`).
  2. `AssessCascadeEngineSemantics(probeSurface, expectedSurface, version, commit string) EngineSemanticsDecision` (and `AssessCascadeEngineSemanticsForWorkspace(workspaceRoot, probeSurface, expectedSurface, version, commit string)`):
     - Evaluates `minorLine` against the YAML-resolved `cascadeMinorLines` and `behaviorMinorLines` (`shipment_ship_flat_cascade`, `archive_item_single_artifact`) rather than hard-coded Go slices, populating `EngineSemanticsDecision.VerifiedMinorLines` with the resolved list.
  3. `EvaluateEngineRegistryCompatibility(version, commit, surface string) EngineRegistryProbeReport` (and `EvaluateEngineRegistryCompatibilityForWorkspace(workspaceRoot, version, commit, surface string)`):
     - Evaluates each behavior in `BacklogitEngineCompatibilityRegistry` against the YAML-resolved `behaviorMinorLines[e.ID]` (or `backlog.verified_minor_lines`), so `gsd verify` and `gsd shipment cascade-close` honor YAML-configured backlogit release versions without recompiling GSD.
* **`.gsd/config.yaml` Update**:
  * Under `backlog:`, add:
    ```yaml
    verified_cascade_minor_lines:
      - "1.11"
      - "1.12"
      - "1.13"
    verified_minor_lines:
      - "1.10"
      - "1.11"
      - "1.12"
      - "1.13"
    ```
* **TDD Verification Scenarios (`internal/gates/engine_registry_test.go`, 2 scenarios)**:
  1. `TestEngineRegistryAssessCascadeEngineSemantics` & `TestEngineRegistryEntries`: Verifies the unconfigured baseline (`1.11.0`, `1.12.0` -> `VERIFIED`; `1.10.1`, `1.13.0` -> `UNVERIFIED` when no workspace YAML is bound), and verifies that against `version.Home()` (the repository's `.gsd/config.yaml`) `1.13.0` (`5d47e8d`) returns `VERIFIED` (`verified_minor_lines: ["1.11", "1.12", "1.13"]`).
  2. `TestEngineRegistry_YAMLConfigDecouplesAcceptedVersions`: Writes a `.gsd/config.yaml` in a temp workspace configuring `backlog.verified_cascade_minor_lines: ["1.11", "1.12", "1.13", "1.14"]` and `backlog.verified_minor_lines: ["1.10", "1.11", "1.12", "1.13", "1.14"]`, and verifies that `AssessCascadeEngineSemanticsForWorkspace` and `EvaluateEngineRegistryCompatibilityForWorkspace` accept `"1.14.0"` as `VERIFIED` purely from the YAML configuration without any Go code change.

---

## Verification & Acceptance

1. `go test -count=1 ./internal/verifyworkspace/... ./internal/gitops/... ./internal/gates/... ./internal/checkpoint/...` passes with zero failures.
2. `.\.bin\gsd.exe gate line-endings --json` exits `0` with `crlf_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`.
3. `.\.bin\gsd.exe verify` passes on the repository (`Status: PASS`, 0 blockers).

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-10-line-ending-checksum-containment-and-sync-main-plan-review.md`.
