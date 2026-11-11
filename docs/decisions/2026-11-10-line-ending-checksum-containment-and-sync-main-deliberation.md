---
title: "Deliberation: Line-Ending Checksum Normalization, Verify-Workspace Containment, and Three-Way Carry-Forward Sync"
description: "Stage deliberation (P-021 C5/C6) for stash entries 4FAFFB1E, 56C42010, 4F7B8BA7, 21B5E77E, and 8C075348 (informed by parent spec EF9402A4 R11/R13/R15/R16 and operator YAML decoupling directive) into Feature 230-F / Shipment 237-S"
doc_type: deliberation
date: 2026-11-10
status: decided
agent: stage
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
requires_plan_hardening: "no"
---

# Deliberation: Line-Ending Checksum Normalization, Verify-Workspace Containment, and Three-Way Carry-Forward Sync (`237-S` / `230-F`)

## 1. Problem Frame

Five tightly related stash entries—three carrying `DEFERRED SCOPE EXPANSION` markers (`56C42010`, `21B5E77E`, and `8C075348`) and two companion follow-ups (`4FAFFB1E` and `4F7B8BA7`), grounded in the P0 Line-Ending Reliability requirements (`R11`, `R13`, `R15`, `R16`) of parent specification `EF9402A4` (`docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md`) and the operator's YAML decoupling directive—converge on four concrete Go and repository hardening surfaces:

1. **Manifest & Community Checksum Containment and LF-Normalized Verification (`56C42010`, `4F7B8BA7`, `4FAFFB1E`, `EF9402A4` `R11`/`R13`/`R15`)**:
   - In `internal/verifyworkspace/verify.go`, `VerifyWorkspaceMap` currently guards `.gsd/carry-forward.yaml` via `safeCarryForwardBytes` (rejecting symlinks, reparse points, non-regular files, and oversized payloads), but reads all other `manifest["artifacts"]` entries (and does not scan `manifest["community_templates"]`) via raw `os.Stat` + `os.ReadFile` (`4F7B8BA7`). A symlinked or reparse-point managed artifact path can therefore be followed outside the workspace or read from a non-regular file.
   - In `internal/verifyworkspace/verify.go`, `checkCapabilityPackEnforcement` already computes `actCS` in the canonical LF-normalized domain (`bytes.ReplaceAll(raw, "\r\n", "\n")`), whereas `VerifyWorkspaceMap`'s main `checksumScan` hashes raw working-tree bytes (`sha256Bytes(fileBytes)`). On a Windows checkout under `core.autocrlf=true`, any LF-checksummed text artifact smudged to CRLF in the working tree falsely reports `status: "user-modified"` (`56C42010`).
   - While `.github/** text eol=lf` in `.gitattributes` covers `.github/` paths broadly, `.gitattributes` lacks explicit per-file pins for `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json` (`4FAFFB1E`, `56C42010`).

2. **`SyncMainWithCarryForward` Three-Way Merge Carry-Forward Verification (`21B5E77E` Item 5)**:
   - Items 1–4 of `21B5E77E` (PR #75 Round 3 Copilot review on `236-S` / `229-F`) were already landed during `236-S` Ship execution:
     - Item 1 (`229.001-T`): `--no-optional-locks` in `FilesystemTopologyReaders.WorktreeStatus` (`internal/gates/worktree.go`).
     - Item 2 (`229.004-T`): Multi-package `[no tests to run]` handling in `ValidateNonVacuousTestRun` (`internal/gates/line_endings.go`).
     - Item 3 (`229.006-T`): Canonical `gates.ClosureArtifactComplete` check in `VerifyCheckpointTerminalCondition` (`internal/checkpoint/finalize.go`).
     - Item 4 (`229.006-T`): `gates.ResolveClosureDir` in `VerifyCheckpointTerminalCondition` (`internal/checkpoint/finalize.go`).
   - **Item 5 (`229.007-T`)** remains to be implemented in `internal/gitops/sync_main.go:220`: after `git checkout <defaultBranch>`, `git pull --ff-only origin <defaultBranch>`, and `git stash apply --index <stashOID>`, `SyncMainWithCarryForward` requires strict whole-file equality (`post.WorktreeSHA256 == pre.WorktreeSHA256 && post.IndexSHA256 == pre.IndexSHA256`). Whenever `origin/<defaultBranch>` advances a carry-forward file (such as `.backlogit/stash.jsonl` or `.backlogit/archive/stash.jsonl`) with non-conflicting upstream commits while the local worktree also has dirty carry-forward additions, `git stash apply --index` cleanly three-way merges the file, causing `post.WorktreeSHA256` to equal the three-way merge result rather than `pre.WorktreeSHA256` and falsely triggering `CARRY_FORWARD_DIGEST_MISMATCH`.

3. **Cross-Platform `.gitattributes` & `21B5E77E` Gate Regression Suite (`4FAFFB1E`, `21B5E77E`, `EF9402A4` `R16`)**:
   - Dedicated regression tests in `internal/gates/line_endings_test.go` and `internal/checkpoint/finalize_test.go` are needed to lock in: (a) that every artifact in `.gsd/harness-manifest.yaml` resolves to `eol: lf` via `git check-attr`, (b) multi-package `ValidateNonVacuousTestRun` behavior (`21B5E77E` Item 2), and (c) direct `VerifyCheckpointTerminalCondition` enforcement of `gates.ResolveClosureDir` and `gates.ClosureArtifactComplete` against unsatisfied `READY_WITH_CONDITIONS` artifacts (`21B5E77E` Items 3 & 4).

4. **YAML-Configurable Backlogit Engine Version Compatibility (`8C075348` + Operator Decoupling Directive)**:
   - During `237-S` post-merge closure, `gsd shipment cascade-close --classify-only` returned `classifier_verdict: CASCADE` (`qualifying_feature_ids: ["230-F"]`), but `engine_verdict: UNVERIFIED` because `internal/gates/engine_registry.go` hard-codes `VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}` while the workspace's `.\.bin\backlogit.exe` is `1.13.0` (`5d47e8d`), forcing `safe_close`, which `backlogit 1.13.0` refuses at Step 8 (`move 237-S --status shipped` exit 9).
   - Hard-coding accepted backlogit release minor lines inside GSD Go source creates tight coupling between GSD and backlogit releases. Decoupling accepted backlogit minor lines into YAML configuration (`.gsd/config.yaml` and/or `.gsd/backlog-registry.yaml`) so `"1.13"` is YAML-only in `.gsd/config.yaml` while compiled Go defaults remain `"1.11"`/`"1.12"` (`"1.10"` where behavior-specific) allows upgrading backlogit independently without recompiling GSD.

## 2. P-021 C2/C5/C6 Traceability, Unconditional Duplicate Scan, and Late-Identifier Reconciliation

### 2.1 Source References Carried Forward (P-021 C2/C6)

| Stash ID | Marker / Kind / Priority | Originating Task(s) | Originating Feature | Originating Shipment | Originating PR | Originating Review-Thread / Source Ref |
|---|---|---|---|---|---|---|
| `4FAFFB1E` | Follow-up / `task` / `medium` | `212-F` tasks | `212-F` | `219-S` | `#544` | PR #544 Copilot review follow-up on `.gitattributes` LF pinning |
| `56C42010` | `DEFERRED SCOPE EXPANSION` / `task` / `medium` | `204.001-T`, `204.002-T` | `204-F` | `211-S` | `N/A` (pre-PR local review) | `N/A` (pre-PR local review) |
| `4F7B8BA7` | Follow-up / `bug` / `medium` | `193-F` tasks | `193-F` | `199-S` | `N/A` (plan review `AS-F5` -> `R-1`, `HC-3`) | `docs/reviews/2026-09-27-agent-skill-frontmatter-conformity-plan-review.md` (`037-DL`, `EF96B695`; historical pre-`3f61ba6` review citation resolved by explicit provenance record) |
| `21B5E77E` | `DEFERRED SCOPE EXPANSION` / `task` / `medium` | `229.001-T`, `229.004-T`, `229.006-T`, `229.007-T` | `229-F` | `236-S` | `#75` | `PRRT_kwDOVWDC_s61aOpn` (`4517034671`), `PRRT_kwDOVWDC_s61aOqN` (`4517034736`), `PRRT_kwDOVWDC_s61aOqz` (`4517034788`), `PRRT_kwDOVWDC_s61aOre` (`4517034853`), `PRRT_kwDOVWDC_s61aOsH` (`4517034908`) |
| `8C075348` | `DEFERRED SCOPE EXPANSION` / `task` / `medium` | `227.005-T` | `227-F` | `234-S` | `#82` | `PRRT_kwDOVWDC_s613jv7` (historical ref `7F9CB5E9`) |
| `EF9402A4` | Parent Spec (retained active) / `epic` / `high` | `R11`, `R13`, `R15`, `R16` | `N/A` | `backlogit 212-S` | `N/A` | `docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md` (stays active in stash for future waves) |

### 2.2 Unconditional Duplicate Scan (P-021 C5 Obligation A)

Executed an unconditional duplicate scan across `.backlogit/stash.jsonl` for all deferred-scope-expansion and companion entries:

* **`56C42010`**: `CLEAN DUPLICATE SCAN` — no duplicate `DEFERRED SCOPE EXPANSION` entry exists in `.backlogit/stash.jsonl`. Companion follow-up `4FAFFB1E` (from `219-S` / PR #544) touches the same `.gitattributes` LF-pinning surface and is co-harvested with `56C42010` into Unit 1 (`230.001-T`) and Unit 3 (`230.003-T`).
* **`21B5E77E`**: `CLEAN DUPLICATE SCAN` — no duplicate entry exists in `.backlogit/stash.jsonl`.
* **`8C075348`**: `CLEAN DUPLICATE SCAN` — no duplicate entry exists in `.backlogit/stash.jsonl` for decoupling accepted backlogit minor lines (`1.13`) into YAML configuration (`.gsd/config.yaml` / `.gsd/backlog-registry.yaml`) while keeping compiled Go defaults at `1.11`/`1.12` (`1.10` where behavior-specific) in `internal/gates/engine_registry.go`.
* **`EF9402A4`**: Parent requirements epic (`R1`–`R19`); explicitly retained active in `.backlogit/stash.jsonl` for subsequent waves (`R1`–`R4`, `R6`–`R10`, `R17`–`R19`) while linking `230-F` / `237-S` to `R11`, `R13`, `R15`, and `R16`.

### 2.3 Late-Identifier Reconciliation (P-021 C5 Obligation B)

* **`56C42010`**: Inspected `docs/closure/`, `docs/compound/`, `docs/decisions/`, and git commit history for `211-S` / `204-F` (`204.001-T`, `204.002-T`). Outcome: **no late identifier found** (`56C42010` was captured during pre-PR local review on `211-S`, and no late PR or review-thread identifier surfaced in any residual-risk record). Per P-021 C5/C6, `PR: N/A` and `review-thread: N/A` stand as truthful terminal records.
* **`21B5E77E`**: All six source-ref fields (`PR #75`, review threads `PRRT_kwDOVWDC_s61aOpn`..`PRRT_kwDOVWDC_s61aOsH`, tasks `229.001-T`/`229.004-T`/`229.006-T`/`229.007-T`, feature `229-F`, shipment `236-S`) are already populated with concrete identifiers; reconciliation is an idempotent no-op.
* **`8C075348`**: All source-ref fields (`PR #82`, review thread `PRRT_kwDOVWDC_s613jv7`, task `227.005-T`, feature `227-F`, shipment `234-S`, historical ref `7F9CB5E9`) are already populated with concrete identifiers; reconciliation is an idempotent no-op.

## 3. Prior Learnings Consulted (Step 1.8)

1. **`docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` (`confidence: high`)**:
   - Documents the CRLF vs LF manifest checksum hazard on Windows checkouts and establishes the rule that manifest checksums are computed over canonical LF-normalized bytes and backed by `.gitattributes` `text eol=lf` pins.
2. **`docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md` & `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` (`confidence: high`)**:
   - Documents path containment (`ops.ResolveContainedPath`) combined with leaf/component `os.Lstat` symlink/reparse rejection (`backlogroot.IsSymlinkOrReparsePoint`) so neither ancestor junctions nor leaf symlinks are traversed when reading workspace artifacts.

## 4. Options Considered & Chosen Direction

### 4.1 Decision D1 — Contained, Symlink-Rejecting Reader & LF-Normalized Checksum Domain in `verify-workspace` (`56C42010`, `4F7B8BA7`, `4FAFFB1E`)

* **Chosen Direction**:
  1. Introduce `safeInstalledArtifactBytes(workspacePath, relPath string, maxBytes int64) (raw []byte, missing bool, err error)` in `internal/verifyworkspace/verify.go`:
     - Validates lexical & workspace containment via `resolveContainedRel(workspacePath, relPath)`.
     - Walks every path component from `workspacePath` to the leaf using `os.Lstat` and `backlogroot.IsSymlinkOrReparsePoint` (recording each ancestor directory's `os.FileInfo`), rejecting symlinks, Windows reparse points/junctions, and irregular files (`os.ModeSymlink|os.ModeIrregular`), and requiring `lstatInfo.Mode().IsRegular()` on the leaf **before opening** so FIFOs/devices are rejected pre-open without blocking.
     - Distinguishes genuine file absence (`missing == true` when `os.IsNotExist(err)` on a clean non-link path) from unsafe/unreadable targets (symlink, reparse point, directory, FIFO/device, or size exceeding `maxBytes`).
     - Opens the leaf via Go 1.24's descriptor-rooted, no-follow `os.OpenRoot(workspacePath)` (`root.Lstat(rel)` + `root.Open(rel)`), re-verifies `f.Stat()` on the opened file descriptor (`IsRegular()` and `os.SameFile(lstatInfo, statInfo)`), re-verifies every ancestor segment with `os.Lstat` + `os.SameFile` after open to prevent ancestor symlink swaps, and reads with `io.LimitReader(f, maxBytes+1)`.
  2. Apply `safeInstalledArtifactBytes` across the initial `.gsd/{harness-manifest,config,workspace-profile,backlog-registry}.yaml` loads (`verify.go:1596,1618,1632,1645`), all manifest-listed `artifacts` (with `carryForwardMaxBytes` for `.gsd/carry-forward.yaml` and `installedArtifactMaxBytes = 4 * 1024 * 1024` for general artifacts), `community_templates`, AND all downstream passes (`checkCopilotCodeReviewInstruction` at `verify.go:1294`, `checkCapabilityPackEnforcement` at `verify.go:1414`, startup-script/workspace-mode staging reads at `verify.go:1811,1918`, frontmatter conformity reads at `verify.go:1943,1959`, workspace-identity reads at `verify.go:2004`, and `runPortabilityScan` at `verify.go:1166,2017`) in `VerifyWorkspaceMap`. When an installed artifact is unsafe/unreadable, record `status: "unreadable"` in `checksum_scan`, emit an `unsafe-installed-artifact` warning, and (for non-advisory artifacts, i.e., `relPath != ".gsd/carry-forward.yaml"`) emit an `unsafe-installed-artifact` blocker and skip reading the unsafe path in initial config loads, startup-script classification, targeted checks, workspace-mode staging copy, frontmatter conformity scans (`verify.go:1943,1959`), and `runPortabilityScan` (`verify.go:1166,2017`).
  3. Evaluate checksums with backward-compatible raw-first then LF-equivalence matching (`rawChecksum == expChecksum || canonicalInstalledArtifactDigest(relPath, raw) == expChecksum`) across `checksum_scan`, `community_templates`, AND `checkCapabilityPackEnforcement` (`verify.go:1420-1422`): check `sha256Bytes(raw) == expChecksum` first (so unchanged legacy raw-CRLF-checksummed artifacts and `.github/skills/tune-harness/SKILL.md:488-495` raw working-tree producer guidance remain valid in both `checksum_scan` and `checkCapabilityPackEnforcement` without modifying `tune-harness`), and otherwise compare `canonicalInstalledArtifactDigest(relPath, raw)` (which normalizes `\r\n` -> `\n` via `ops.NormalizeManagedTextBytes` for valid UTF-8 non-`.bat`/`.cmd`/non-`.patch` text without stripping any leading `0xEFBBBF` UTF-8 BOM).
  4. Pin `.github/copilot-instructions.md`, `.github/instructions/output-timestamps.instructions.md`, and `.mcp.json` explicitly to `text eol=lf` in `.gitattributes`.

### 4.2 Decision D2 — Three-Way Merge Verification in `SyncMainWithCarryForward` (`21B5E77E` Item 5)

* **Chosen Direction**:
  1. Extend `FileDigestPair` (and `capturePathDigests`) in `internal/gitops/sync_main.go` to also capture pre-stash raw content, explicit existence booleans (`HeadExists`, `WorktreeExists`, `IndexExists`—distinguishing an absent path `Exists == false` from an existing 0-byte empty file `Exists == true`), and the pre-pull `HEAD:<rel>` base blob (`HeadSHA256`, `HeadBytes`, `WorktreeBytes`, `IndexBytes`, `IndexStaged`).
  2. After `git stash apply --index <stashOID>`, take the fast-path equality shortcut (`post.WorktreeExists == pre.WorktreeExists && post.WorktreeSHA256 == pre.WorktreeSHA256 && post.IndexExists == pre.IndexExists && post.IndexSHA256 == pre.IndexSHA256`) **only when `post.HeadExists == pre.HeadExists && post.HeadSHA256 == pre.HeadSHA256`** (`<defaultBranch>` did not modify `<rel>`). When `post.HeadExists != pre.HeadExists || post.HeadSHA256 != pre.HeadSHA256`, never take the `post == pre` shortcut so stale unmerged pre-stash bytes cannot bypass upstream changes.
  3. If `<defaultBranch>` advanced `<rel>` (`post.HeadExists != pre.HeadExists || post.HeadSHA256 != pre.HeadSHA256`), verify explicit deletion/existence and compute the expected three-way merge using `git merge-file -p <current> <base> <other>` over temporary files inside a bounded temp directory:
     - When both sides deleted `<rel>` (or one side deleted and the other left `<rel>` unchanged from `pre.Head`), require `post.WorktreeExists == false` (and `post.IndexExists == false`), rejecting an existing 0-byte empty file (`Exists == true`).
     - Expected working-tree bytes when present: merge `pre.WorktreeBytes` with `postHeadBytes` over `pre.HeadBytes`.
     - Expected index bytes when present: if `pre.IndexStaged`, merge `pre.IndexBytes` with `postHeadBytes` over `pre.HeadBytes`; otherwise (`!pre.IndexStaged`), `expectedIndexExists = post.HeadExists` and `expectedIndexSHA256 = post.HeadSHA256`.
     - If a modify/delete conflict occurs, `git merge-file -p` exits non-zero, or `post` existence/digests do not match the expected values, fail closed with `CodeCarryForwardDigestMismatch` and retain `stashOID` in `refs/stash`.

### 4.3 Decision D3 — YAML-Configurable Backlogit Engine Version Compatibility (`8C075348` + Operator Decoupling Directive)

* **Chosen Direction**:
  1. Introduce `LoadWorkspaceEngineCompatibility(workspaceRoot string) (cascadeMinorLines []string, behaviorMinorLines map[string][]string)` in `internal/gates/engine_registry.go`:
     - Reads `<workspaceRoot>/.gsd/config.yaml` (`backlog.verified_cascade_minor_lines`, `backlog.verified_minor_lines`, `backlog.engine_compatibility.verified_cascade_minor_lines`, `backlog.engine_compatibility.verified_minor_lines`, `backlog.engine_compatibility.behaviors`) and `<workspaceRoot>/.gsd/backlog-registry.yaml` (`engine_compatibility.verified_cascade_minor_lines`, `engine_compatibility.verified_minor_lines`, `engine_compatibility.behaviors`), resolving `workspaceRoot` from the provided path, `GSD_WORKSPACE`, current working directory, or `version.Home()`.
     - Falls back to the compiled Go defaults (`VerifiedCascadeEngineMinorLines = []string{"1.11", "1.12"}` and `BacklogitEngineCompatibilityRegistry` entries `1.10`/`1.11`/`1.12`, with `"1.13"` enabled strictly via `.gsd/config.yaml` and never hard-coded in Go literals) when no YAML override is present or readable.
  2. Update `AssessCascadeEngineSemantics` (and add `AssessCascadeEngineSemanticsForWorkspace`) plus `EvaluateEngineRegistryCompatibility` (and add `EvaluateEngineRegistryCompatibilityForWorkspace`) in `internal/gates/engine_registry.go` to evaluate `minorLine` against the YAML-resolved `cascadeMinorLines` and `behaviorMinorLines` (`shipment_ship_flat_cascade`, `archive_item_single_artifact`, and all `BacklogitEngineCompatibilityRegistry` behaviors) rather than hard-coded Go slices.
  3. Configure `backlog.verified_cascade_minor_lines: ["1.11", "1.12", "1.13"]` and `backlog.verified_minor_lines: ["1.10", "1.11", "1.12", "1.13"]` in `.gsd/config.yaml` so accepted backlogit release versions are editable in YAML without recompiling GSD.
