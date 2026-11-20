---
title: "Option 1 (Wave 1 / Track A) Implementation Plan: Post-245-S Stabilization (D8F3F295, FFB9DD27, A5D46E9E, 7F8514CC) and Startup-Script In-Repo Temp Containment Completion (A34432A2)"
description: "Hardened implementation plan for Feature 239-F / Shipment 246-S (wired with blocks dependency on 245-S) delivering Wave 1 (Track A): synchronizing boundedBuffer in internal/ops/exec.go (D8F3F295), hardening Fetch-GitHubReleasePackage SHA256SUMS fail-closed key/line/duplicate validation and workspace-contained .gsd/runtime/tmp staging in scripts/convert-to-gsd.ps1 (FFB9DD27), enforcing os.OpenRoot + Lstat + InspectRegularSingleLinkFile containment in skillrefs.go (7F8514CC), hardening review lock release sync.Once/os.SameFile across Windows and Unix plus directory ACL errorAccessDenied fail-closed handling and crash-safe single-link CAS lock metadata publication (7F8514CC), consolidating ValidateNonVacuousTestRun into internal/ops and adding worker ctx.Done cancellation to EvaluateLineEndingPreflight (7F8514CC), completing startup-script and template AGENT_TEMP_DIR and GIT_CEILING_DIRECTORIES containment across start.ps1, start.sh, templates/scripts/start.{ps1,sh}.tmpl, templates/scripts/.env.local.tmpl, docs/environment-setup.md, and startup_temp_reroute_test.go so A34432A2 is 100% consumed, aligning plan-harden Strict-Safety ActionRisk/ProposedAction/ActionResult contracts (A5D46E9E), and refreshing .gsd/harness-manifest.yaml checksums across 11 width-isolated tasks (<=3 files per task, 25 unique files, zero inter-task overlap)."
doc_type: guide
source: docs/plans/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan.md
date: "2026-11-20"
plan_id: "option1-wave1-post245s-stabilization-and-startup-temp-containment"
artifact_version: 2
revision: 2
plan_revision: 2
plan_review_cycles: 1
status: "draft"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "239-F"
shipment_id: "246-S"
stash_entries:
  - "D8F3F295"
  - "FFB9DD27"
  - "A34432A2"
  - "A5D46E9E"
  - "7F8514CC"
compound_refs:
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from Wave 1 (Track A) stash entries and deliberation docs/decisions/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-deliberation.md"
  - "review attempt 1: FAIL (plan revision 1) -\u003e docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md"
  - "revised to revision 2 addressing all Pass 1 multi-persona + rubber-duck findings (6 P1, 4 P2, 5 P3): (1) decoupled per-unit and whole-suite verification from live foreign .mcp.json runtime shim via targeted -run filters in U2/U8/U10 and a workspace-contained .gsd/runtime/tmp snapshot verification procedure without mutating live .mcp.json or .gsd/carry-forward.yaml; (2) replaced unrecovered panic(...) RED stubs in U1, U6, and U7 with non-panicking zero/sentinel RED stubs per P-004 Go RED convention and dropped unused Truncated() on boundedBuffer; (3) hardened U2 with an isolated t.TempDir() RED fixture (zero network I/O or live-repo writes), strict SHA256SUMS regex parsing (removing broken .TrimStart('*', './') and GetFileName path collapsing, rejecting duplicate keys), $ReleaseRepo and REST $resolvedTag regex validation, and running Step 1 .autoharness -> .gsd rename (with reparse-point rejection) before creating .gsd/runtime/tmp; (4) closed intermediate *os.Root handles, added ops.InspectRegularSingleLinkFile, skipped benign regular .keep files while rejecting symlink/reparse directories across .github/agents, .github/skills, and templates/skills in U3; (5) added internal/ops/reviewlock_unix.go to U4 (3 files total, 25 unique files across U1..U11) for Unix sync.Once parity and case-sensitive-dir safety in lockLeafPresentInParentDir, and hardened U5 with crash-recoverable dead-PID .stage.* reaping under .recover, no syncDirDurable seam interference, Linux concurrent-unlink st.Nlink==0 tolerance, local sync.Once guard wrapper, sf.Stat() os.SameFile check, and post-link cleanLockPath rollback; (6) moved startup workspace-root symlink/reparse rejection and physical cd -P resolution to script entry before cd/.env.local in U8/U10, added PowerShell GetFullPath try/catch, post-New-Item reparse verification, .env.local non-symlink guards, and Windows 8.3 long-path ceiling resolution; (7) made U11 terminal across U2, U3, U5, U7, U9, and U10, aligned Section 4.3 Row 1 with P-017/P-010/P-009 Chore Staging PR flow, noted P-002 code-route (harness-ready) on U9, and documented CHANGELOG.md release-cut disposition for A34432A2"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md"
review_manifest: docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md
---

# Implementation Plan: Option 1 (Wave 1 / Track A) — Post-`245-S` Stabilization (`D8F3F295`, `FFB9DD27`, `A5D46E9E`, `7F8514CC`) and Startup-Script In-Repo Temp Containment Completion (`A34432A2`) (`239-F` / `246-S`)

## 1. Problem Frame, Requirements Trace & Foreign-File Boundary

This plan specifies Feature `239-F` (Shipment `246-S`, wired with an explicit `blocks` dependency on shipped `245-S`) for `Ship` to implement and execute, delivering Wave 1 (`Track A`) deliberated in `docs/decisions/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-deliberation.md`.

- **Consumed & Archived Stash Entries (`5` entries — all `100%` consumed in `239-F` / `246-S` and archived in Step 5.6)**:
  1. `D8F3F295` (`medium/bug`, reconciled `245-S` / PR #110 P-021 expansion)
  2. `FFB9DD27` (`medium/bug`, reconciled `245-S` / PR #110 P-021 expansion)
  3. `A34432A2` (`medium/task`, `100%` consumed once this startup-script & template slice joins `245-S`'s pre-push slice; note that `CHANGELOG.md` mentioned in `A34432A2`'s original `194-S` header was already excluded by the `2026-11-16` Wave 3B triage tracker because `CHANGELOG.md` entries are generated only at tagged release cuts under `release-observability`)
  4. `A5D46E9E` (`low/chore`, reconciled `245-S` / PR #110 P-021 expansion)
  5. `7F8514CC` (`low/chore`, reconciled `245-S` / PR #110 P-021 5-item consolidation)
- **Wave 2 (`Track B`) Untouched Active Stash Entries**: `EF9402A4` and `B2E20BBF` remain untouched and active in `.backlogit/stash.jsonl` for the subsequent Wave 2 staging pass after `246-S` merges.
- **Requires plan hardening**: `yes` (touches `internal/ops`, `internal/gates`, `internal/verifyworkspace`, OS lock/containment surfaces, PowerShell/Bash startup and migration scripts, and `.gsd/harness-manifest.yaml`; hardened in Section 4 per `P-006`).

### 1.1 Dirty Foreign-File Ownership Boundary & Snapshot Verification (`P-011`)

Two pre-existing modified files currently exist in the working tree on `main` (`15dd97dc8deba290925d8e320b7ab4ae9820cf2c`):
1. `.gsd/carry-forward.yaml` (local uncommitted edits failing `carry-forward` `1.0.0` schema; foreign to `246-S`).
2. `.mcp.json` (local runtime `kbdb` Bun shim edit; foreign to `246-S`).

**Non-Negotiable Ownership & Verification Guard**:
- Zero tasks in `239.001-T`..`239.011-T` list, read-for-mutation, stage, commit, or revert `.gsd/carry-forward.yaml`, `.mcp.json`, or `references/*`.
- When `Ship` runs `gsd gate pipeline-topology --mode agent --shipment 246-S --phase pre_claim --json`, `.gsd/worktree-baseline.json` records `.gsd/carry-forward.yaml` and `.mcp.json` under `ForeignPaths` with zero intersection against `ShipmentOwnedPaths` (`FOREIGN_FILE_OVERLAP` does not fire). Neither Stage nor Ship commits or reverts those two files in the live worktree.
- **Foreign `.mcp.json` Verification Isolation**: `TestWorkspaceMCPLocalExecutables` (`internal/startupscript/mcp_runtime_test.go:14-44`) and `PAR-01` `checkMCPParity` read `.mcp.json` from the repository root and assert `kbdb` invokes `./.bin/kbdb.exe serve --read-only`, which fails against the live worktree's foreign `.mcp.json` Bun shim even though committed `main:.mcp.json` passes. Therefore:
  1. Per-unit targeted `internal/startupscript` checks in `U2`, `U8`, and `U10` use explicit `-run` regexes targeting the unit's tests (plus `TestWorkspaceStartupLocalSidecars` and `TestClassifyStartupScriptAndMigration`); AND
  2. For canonical whole-suite `go test ./...` runs (`P-004` T2/T3 whole-suite evidence and Step 5 pre-PR gates) and `gsd gate pre-review`, `Ship` ALSO verifies the complete unfiltered suite (`go test -count=1 ./...` including `TestWorkspaceMCPLocalExecutables`, plus `gsd gate pre-review --base main`) inside a workspace-contained temporary local clone `.gsd/runtime/tmp/verify-snapshot-246-S` (`git clone --local --no-hardlinks . .gsd/runtime/tmp/verify-snapshot-246-S` with `git branch -f main` aligned to the outer repo's `main` commit — which does NOT register in `.git/worktrees` and automatically checks out committed `main:.mcp.json` and `main:.gsd/carry-forward.yaml` without touching the live foreign files, and is removed immediately afterward).

### 1.2 Requirements Traceability Matrix

| Requirement ID | Source Stash / Decision | Summary | Target Units |
|---|---|---|---|
| `R-EXEC-BUFFER-SYNC` | `D8F3F295` / `D1` | Mutex-synchronize `boundedBuffer` (`Write`, `Bytes`) in `internal/ops/exec.go` so `ExecFixedArgv` cannot race when `cmd.WaitDelay` expires while `io.Copy` is writing. | `U1` (`239.001-T`) |
| `R-CONVERT-CONTAINMENT` | `FFB9DD27` / `D2` | Make `Fetch-GitHubReleasePackage` in `scripts/convert-to-gsd.ps1` fail closed on missing/malformed/duplicate `SHA256SUMS` asset entries and unvalidated REST tags, run Step 1 `.autoharness -> .gsd` rename before staging under `$workspaceRoot/.gsd/runtime/tmp` with `Assert-WorkspaceContainedPath` validation, and clean up in `try/finally`. | `U2` (`239.002-T`) |
| `R-SKILLREFS-OPENROOT` | `7F8514CC` (1) / `D3` | Replace symlink-following `os.Stat` / uncontained reads in `internal/verifyworkspace/skillrefs.go` with handle-closed `os.OpenRoot` + segment `Lstat` + `ops.InspectRegularSingleLinkFile` containment checks. | `U3` (`239.003-T`) |
| `R-WINLOCK-HARDENING` | `7F8514CC` (2a) / `D4` | Harden `acquireOSLockFile` in `internal/ops/reviewlock_windows.go` and `internal/ops/reviewlock_unix.go` so `release` is idempotent via `sync.Once` on both platforms, checks `os.SameFile(fdStat, pathStat)` before `os.Remove` on Windows, and fails closed on persistent directory ACL `errorAccessDenied` while preserving `ErrRecordingActive` on existing read-only or delete-pending lock leaves. | `U4` (`239.004-T`) |
| `R-CASLOCK-ATOMIC` | `7F8514CC` (2b) / `D4` | Harden `acquireSharedFileLock` and `TryRecoverStaleSharedFileLock` in `internal/ops/caswrite.go` with a crash-recoverable single-link publication state machine under `.recover` (dead-PID `.stage.*` reaping, `sf.Stat()` `os.SameFile`, post-link rollback, Linux concurrent-unlink `st.Nlink == 0` handling, and zero `syncDirDurable` calls). | `U5` (`239.005-T`) |
| `R-NONVACUOUS-OPS` | `7F8514CC` (4a) / `D5` | Export canonical `ValidateNonVacuousTestRun` and `ErrVacuousTestRunRefused` in `internal/ops/verifyrunner.go` and route `validateNonVacuousVerificationOutput` through it with `%w: %w` wrapping. | `U6` (`239.006-T`) |
| `R-PREFLIGHT-CTX` | `7F8514CC` (3, 4b) / `D5` | Add `EvaluateLineEndingPreflightContext` + pre-fanout/producer/worker `ctx.Done()` cancellation in `internal/gates/line_endings.go`, and delegate `gates.ValidateNonVacuousTestRun` to `ops.ValidateNonVacuousTestRun`. | `U7` (`239.007-T`) |
| `R-STARTUP-TEMP` | `A34432A2` / `D6` | Reroute startup templates (`start.ps1.tmpl`, `start.sh.tmpl`, `.env.local.tmpl`), installed startup scripts (`start.ps1`, `start.sh`), `docs/environment-setup.md`, and `startup_temp_reroute_test.go` through script-entry workspace-root validation + workspace-contained `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` (including Windows 8.3 long-path ceiling parity without requiring `git` on `PATH`). | `U8` (`239.008-T`), `U9` (`239.009-T`), `U10` (`239.010-T`) |
| `R-PLANHARDEN-SAFETY` | `A5D46E9E` / `D7` | Align `templates/skills/plan-harden/SKILL.md.tmpl` and `.github/skills/plan-harden/SKILL.md` so Section 4.3 Strict-Safety tables require exact `ActionRisk` enum values (`low`, `moderate`, `high`, `destructive`), all 5 `ProposedAction` fields, and valid `ActionResult` states, and refresh `.gsd/harness-manifest.yaml` checksums in terminal task `U11`. | `U11` (`239.011-T`) |

---

## 2. Implementation Units (`239.001-T`..`239.011-T`)

### Unit 1 (`239.001-T`): Synchronize `boundedBuffer` in `internal/ops/exec.go` for `WaitDelay` Concurrency Safety (`D8F3F295`)

* **Covers**: `R-EXEC-BUFFER-SYNC` (`D8F3F295`, `D1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/exec.go`
  - `internal/ops/exec_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED (`P-004` non-panicking Go RED stub)**: Add package-internal method `func (b *boundedBuffer) Bytes() []byte { return nil }` in `internal/ops/exec.go` (never using an unrecovered `panic(...)`, so canonical `go test ./...` never aborts the `internal/ops` test binary!) while leaving `ExecFixedArgv` unchanged in RED, and add `TestBoundedBufferConcurrentWriteAndWaitDelaySafety` in `internal/ops/exec_test.go` asserting `Bytes()` returns a non-empty defensive copy matching bounded writes (`t.Fatalf("239.001-T:TestBoundedBufferConcurrentWriteAndWaitDelaySafety: ...")` on mismatch).
  - **GREEN (`internal/ops/exec.go`)**:
    * Update `boundedBuffer` (lines 163–182, matching `syncBoundedBuffer` in `verifyrunner.go` without adding unused fields/methods):
      - Add `mu sync.Mutex` to `boundedBuffer` (relying on existing `overflow *atomic.Bool` for overflow tracking).
      - In `(*boundedBuffer).Write(p []byte) (int, error)`: lock `b.mu`, compute `room := b.limit - int64(b.buf.Len())`, if `int64(len(p)) <= room` write `p` under `b.mu`, unlock, and return; otherwise write `p[:room]` when `room > 0`, compute `shouldCancel := b.overflow != nil && !b.overflow.Swap(true) && b.cancel != nil`, unlock `b.mu` **before** calling `if shouldCancel { b.cancel() }`, and return `len(p), nil`.
      - Implement `(*boundedBuffer).Bytes() []byte`: lock `b.mu`, `defer b.mu.Unlock()`, return `nil` when `b.buf.Len() == 0`, else return a fresh defensive copy `append([]byte(nil), b.buf.Bytes()...)` so a late `io.Copy` `Write` after `cmd.WaitDelay` expiration can never mutate `ExecResult.Stdout` or `ExecResult.Stderr`.
    * In `ExecFixedArgv` (line 145): replace `ExecResult{Stdout: out.buf.Bytes(), Stderr: errb.buf.Bytes()}` with `ExecResult{Stdout: out.Bytes(), Stderr: errb.Bytes()}`.
  - **Regression Tests (`internal/ops/exec_test.go`)**:
    * `TestBoundedBufferConcurrentWriteAndWaitDelaySafety`:
      1. Spawns concurrent writer goroutines calling `Write` across the `limit` boundary while reader goroutines concurrently call `Bytes()` and `overflow.Load()`, asserting race-free execution under `go test -race`, `len(Bytes()) == int(limit)`, and mutating the returned `Bytes()` slice never corrupts internal buffer contents or subsequent `Bytes()` calls.
      2. Exercises `ExecFixedArgv` with a helper child (`TestMain` mode) that spawns a background pipe-holding grandchild writing trickled bytes past parent exit / cancellation, confirming `ExecFixedArgv` returns cleanly without data races on `Stdout`/`Stderr`.
* **Acceptance Criteria**:
  1. `boundedBuffer` in `internal/ops/exec.go` synchronizes `Write` and `Bytes` with `sync.Mutex`, unlocks before calling `cancel()`, and returns a defensive byte slice copy from `Bytes()`.
  2. `ExecFixedArgv` reads `out.Bytes()` and `errb.Bytes()` rather than unsynchronized `out.buf.Bytes()` / `errb.buf.Bytes()`.
  3. `TestBoundedBufferConcurrentWriteAndWaitDelaySafety` and all existing `internal/ops/exec_test.go` tests pass under `go test -count=1 ./internal/ops/...` and `go test -race -count=1 ./internal/ops -run TestBoundedBuffer`.

### Unit 2 (`239.002-T`): Harden `Fetch-GitHubReleasePackage` `SHA256SUMS` Validation & Workspace-Contained Temp Staging in `scripts/convert-to-gsd.ps1` (`FFB9DD27`)

* **Covers**: `R-CONVERT-CONTAINMENT` (`FFB9DD27`, `D2`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `scripts/convert-to-gsd.ps1`
  - `internal/startupscript/convert_to_gsd_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED (`P-004` isolated temp-copy harness — zero live network I/O, zero live-repo writes)**:
    * Create `internal/startupscript/convert_to_gsd_test.go` with `TestConvertToGSDReleaseChecksumAndTempContainment` (marker `239.002-T:TestConvertToGSDReleaseChecksumAndTempContainment`).
    * To guarantee RED execution against unpatched `scripts/convert-to-gsd.ps1` never makes live network requests, never writes to the live repo's `.bin\tmp`, and never mutates the live workspace: the test copies `scripts/convert-to-gsd.ps1` into an isolated `t.TempDir()` layout (`<temp>/engine/scripts/convert-to-gsd.ps1` and `<temp>/target-ws/`), sets `cmd.Dir = <temp>/target-ws`, and overrides `Get-Command` (returning `$null` for `gh`), `Invoke-RestMethod`, and `Invoke-WebRequest` in the same PowerShell session before invoking/dot-sourcing the copied script! In RED, the test fails cleanly with marker `239.002-T:TestConvertToGSDReleaseChecksumAndTempContainment` because unpatched `scripts/convert-to-gsd.ps1` references `$scriptRepoRoot` `.bin\tmp`, crashes on `.TrimStart('*', './')`, and lacks strict `SHA256SUMS` / REST tag validation.
  - **GREEN (`scripts/convert-to-gsd.ps1`)**:
    1. **Input & Tag Validation + Containment at Entry of `Fetch-GitHubReleasePackage([string]$DownloadDir)`**:
       - Validate `$DownloadDir` at the **very top** of `Fetch-GitHubReleasePackage` via `Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $DownloadDir` (before early-return or any `gh` / `Invoke-RestMethod` call).
       - Validate `$ReleaseRepo -match '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$'` and `$ReleaseRepo -notmatch '\.\.'` (throwing fail-closed otherwise).
       - Validate `$resolvedTag -match '^v?\d+\.\d+\.\d+$'` on **both** the `gh` CLI path AND the `Invoke-RestMethod` REST fallback (`if ($relInfo -and $relInfo.tag_name -and ([string]$relInfo.tag_name -match '^v?\d+\.\d+\.\d+$'))`) before constructing `$verZipName` or download URLs.
    2. **Strict Fail-Closed `SHA256SUMS` Parser (replacing broken `.TrimStart('*', './')` & `GetFileName` lines 394–413)**:
       - Wrap post-`New-Item` asset download and checksum verification in `try { ... } catch { if (Test-Path -LiteralPath $DownloadDir) { Remove-Item -LiteralPath $DownloadDir -Recurse -Force -ErrorAction SilentlyContinue }; throw }`.
       - Parse `SHA256SUMS` line-by-line: skip blank lines and `#` comments; every other line MUST match `^([0-9a-fA-F]{64})\s+\*?(\./)?([A-Za-z0-9._-]+)$` (never calling `.TrimStart('*', './')` and never calling `[System.IO.Path]::GetFileName(...)` which strips `../` or directory prefixes; reject `..`, `/`, `\`, malformed lines, and duplicate asset keys `if ($expectedSums.ContainsKey($name)) { throw "Duplicate asset entry '$name' in SHA256SUMS." }`).
       - Require `$expectedSums.ContainsKey($binAssetName)` and `$expectedSums.ContainsKey($verZipName)` and throw on any missing key or digest mismatch (`$expectedSums[$binAssetName] -ne $actualExeSha` or `$expectedSums[$verZipName] -ne $actualZipSha`).
    3. **Dot-Source Guard, Step 1 Before Fetch Ordering & `.gsd/runtime/tmp` Staging + `try/finally` Cleanup**:
       - Right after helper function definitions, initialize `if (-not (Get-Variable -Name workspaceRoot -Scope Script -ErrorAction SilentlyContinue) -or $PSBoundParameters.ContainsKey('WorkspacePath')) { if (Test-Path -LiteralPath $WorkspacePath -PathType Container) { $workspaceRoot = (Resolve-Path -LiteralPath $WorkspacePath).Path } }` and `if ($MyInvocation.InvocationName -eq '.') { return }` so dot-sourced unit tests run cleanly under `Set-StrictMode -Version Latest`.
       - Execute **Step 1 (`Rename or Merge .autoharness -> .gsd`)** (walking `$oldDir` with an explicit non-following directory queue `Get-ChildItem -LiteralPath $cur -Force` without `-Recurse` and checking `Test-IsReparsePoint` on each entry before enqueuing subdirectories so NTFS junctions inside `.autoharness` are refused fail-closed without descending into their targets on PowerShell 5.1) **before** invoking `Fetch-GitHubReleasePackage`! Because Step 1 does not use `$gsdExe` or `$resolvedBundle`, running Step 1 first preserves the atomic `git mv -- '.autoharness' '.gsd'` rename fast-path when `.gsd` did not yet exist, and ensures `$newDir` (`$workspaceRoot/.gsd`) exists cleanly before `.gsd/runtime/tmp` is created.
       - Hoist `$tempBuiltZip = $null` alongside `$ghDownloadDir` immediately before `try {` (so `finally` never hits `VariableIsUndefined` under `Set-StrictMode -Version Latest`), stage both `$ghDownloadDir` (`[System.IO.Path]::Combine($workspaceRoot, '.gsd', 'runtime', 'tmp', "gh-release-$PID")`) and `$tmpBuildDir` (`[System.IO.Path]::Combine($workspaceRoot, '.gsd', 'runtime', 'tmp')`) inside `$workspaceRoot/.gsd/runtime/tmp` after `Assert-WorkspaceContainedPath` validation, and wrap the body from `Fetch-GitHubReleasePackage` through Step 7 in `try { ... } finally { ... }` so `$ghDownloadDir` and `$tempBuiltZip` are always removed on normal or error exit.
* **Acceptance Criteria**:
  1. `Fetch-GitHubReleasePackage` in `scripts/convert-to-gsd.ps1` validates `$DownloadDir` via `Assert-WorkspaceContainedPath` at entry, validates `$ReleaseRepo` and REST/CLI `$resolvedTag` against strict regexes, parses `SHA256SUMS` without `.TrimStart('*', './')` or `GetFileName` path collapsing, fails closed on malformed lines, duplicate keys, omitted `$binAssetName`/`$verZipName` keys, or digest mismatches, and removes `$DownloadDir` on failure.
  2. Step 1 (`.autoharness -> .gsd` with reparse-point rejection) runs before `.gsd/runtime/tmp` creation so atomic `git mv .autoharness .gsd` is preserved, zero temp files are ever staged under `$scriptRepoRoot/.bin/tmp`, and `try/finally` cleans up `$ghDownloadDir` and `$tempBuiltZip`.
  3. `TestConvertToGSDReleaseChecksumAndTempContainment` passes under `go test -count=1 ./internal/startupscript -run TestConvertToGSDReleaseChecksumAndTempContainment` (and under snapshot whole-suite `go test -count=1 ./...`).

### Unit 3 (`239.003-T`): Enforce `os.OpenRoot` + `Lstat` + `InspectRegularSingleLinkFile` Containment in `internal/verifyworkspace/skillrefs.go` (`7F8514CC` Item 1)

* **Covers**: `R-SKILLREFS-OPENROOT` (`7F8514CC` item 1, `D3`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/verifyworkspace/skillrefs.go`
  - `internal/verifyworkspace/skillrefs_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED**: Add `TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes` (marker `239.003-T:TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes`) in `internal/verifyworkspace/skillrefs_test.go`, testing `CheckAgentSkillReferences(ws, "")` when (a) `templates/skills/ext-skill/SKILL.md.tmpl` is a symlink to an external regular file, (b) `templates/skills/ext-dir` (or `templates/skills`) is a directory symlink/junction to an external directory containing `SKILL.md.tmpl`, and (c) `.github/skills/link-installed/SKILL.md` or `.github/skills/link-dir` is a symlink/junction to an external skill, while keeping `.github/skills/.keep` (`TestSkillRefsEmptySkillsDirFailsClosed`) passing.
  - **GREEN (`internal/verifyworkspace/skillrefs.go`)**:
    * Import `"github.com/softwaresalt/GSD/internal/backlogroot"` and `"github.com/softwaresalt/GSD/internal/ops"`.
    * Implement `hasContainedRegularSkillFile(workspacePath, slashRel string) bool`:
      1. Reject empty paths or `backlogroot.IsSymlinkOrReparsePoint(workspacePath)`, open `wsRoot, err := os.OpenRoot(workspacePath)` (`defer func() { _ = wsRoot.Close() }()`), and track `curRoot := wsRoot` with `defer func() { if curRoot != nil && curRoot != wsRoot { _ = curRoot.Close() } }()` so **zero `*os.Root` directory handles ever leak on Windows**!
      2. For each ancestor segment `seg` in `parts[:len(parts)-1]`: check `preSt, err := curRoot.Lstat(seg)` (`err == nil && preSt.IsDir() && preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !backlogroot.IsSymlinkOrReparsePoint(fullCur)`), open `nextRoot, oerr := curRoot.OpenRoot(seg)`, verify `dotSt, derr := nextRoot.Stat(".")` and `postSt, perr := curRoot.Lstat(seg)` (`derr == nil && perr == nil && dotSt.IsDir() && postSt.IsDir() && postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && os.SameFile(preSt, dotSt) && os.SameFile(dotSt, postSt)`, closing `nextRoot` on mismatch), close previous intermediate `curRoot` (`if curRoot != wsRoot { _ = curRoot.Close() }`), and advance `curRoot = nextRoot`.
      3. Inspect leaf `parts[len(parts)-1]` via `leafSt, err := curRoot.Lstat(leaf)` (`err == nil && leafSt.Mode().IsRegular() && leafSt.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !backlogroot.IsSymlinkOrReparsePoint(fullLeaf)`), open `f, err := curRoot.Open(leaf)` (`defer func() { _ = f.Close() }()`), verify `ops.InspectRegularSingleLinkFile(f) == nil`, and verify `fdSt, ferr := f.Stat()` and `postLeaf, perr := curRoot.Lstat(leaf)` satisfy `ferr == nil && perr == nil && os.SameFile(leafSt, fdSt) && os.SameFile(fdSt, postLeaf)`.
    * Update `findTemplateSkill`, `CoreTemplateSkillNames` (workspace fallback, rejecting reparse/symlink ancestors `templates`, `templates/skills`, and `<skill>`), `installedSkillSet` (validating `.github` and `.github/skills` are non-reparse directories, skipping plain regular files like `.github/skills/.keep` so `TestSkillRefsEmptySkillsDirFailsClosed` stays green while recording failures for symlink/reparse/irregular skill directories or non-regular/symlinked `<dir>/SKILL.md` leaves), and `CheckAgentSkillReferences` (validating `workspacePath`, `.github`, `.github/agents`, and every `d.IsDir()` entry during `WalkDir` with `backlogroot.IsSymlinkOrReparsePoint`, and reading `.agent.md` files via `ops.ReadContainedReviewFile`).
* **Acceptance Criteria**:
  1. `findTemplateSkill`, `CoreTemplateSkillNames`, `installedSkillSet`, and `CheckAgentSkillReferences` in `internal/verifyworkspace/skillrefs.go` enforce `os.OpenRoot` + `Lstat` + `backlogroot.IsSymlinkOrReparsePoint` + `ops.InspectRegularSingleLinkFile` containment with all intermediate `*os.Root` handles deterministically closed.
  2. Symlinked or reparse-point directories/leaves under `templates/skills`, `.github/skills`, or `.github/agents` are refused fail-closed, while plain regular files like `.github/skills/.keep` continue to be skipped cleanly.
  3. `TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes` and all existing `internal/verifyworkspace/...` tests pass.

### Unit 4 (`239.004-T`): Harden Review Lock `release` (`sync.Once` + `os.SameFile`) Across Windows & Unix and Directory ACL `errorAccessDenied` Handling (`7F8514CC` Item 2a)

* **Covers**: `R-WINLOCK-HARDENING` (`7F8514CC` item 2a, `D4`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/reviewlock_unix.go`
  - `internal/ops/reviewlock_windows_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED**: Add `TestAcquireOSLockFileReleaseIdempotenceSameFileAndACLDenial` (marker `239.004-T:TestAcquireOSLockFileReleaseIdempotenceSameFileAndACLDenial`) in `internal/ops/reviewlock_windows_test.go`, asserting:
    1. Calling `release()` twice after a second lock holder acquires a brand-new lock file at the same `lockAbs` path does NOT delete the second holder's lock file (`sync.Once` + `os.SameFile` guard) and never calls `GetFileInformationByHandle` on a closed handle;
    2. If `lockAbs` is replaced on disk before `release()` runs (simulated via injectable `testHookAfterLockCloseBeforeRemove func(lockAbs string)` creating a replacement regular file immediately after `f.Close()` and before `os.Remove`), `release()` detects `!os.SameFile(fdStat, pathStat)` and leaves the replacement file intact;
    3. When `rejectUnsafeLockLeaf(lockAbs)` or `createLockFileFunc` fails persistently with `errorAccessDenied` and the parent directory denies `os.ReadDir` or contains no matching lock leaf, `acquireOSLockFile` fails closed with an error wrapping `errorAccessDenied` (NOT `ErrRecordingActive`), while existing read-only regular leaves (`TestReviewRecording_WindowsAccessDeniedLockLeaf`) and delete-pending leaves (`TestReviewRecording_WindowsDeletePendingLeafIsNeverAGenericFailure`) continue returning `ErrRecordingActive`.
  - **GREEN (`internal/ops/reviewlock_windows.go` & `internal/ops/reviewlock_unix.go`)**:
    * In `internal/ops/reviewlock_unix.go`: import `"sync"` and wrap `acquireOSLockFile`'s returned `release` closure (`lines 74-80`) in `var releaseOnce sync.Once` (`release := func() { releaseOnce.Do(func() { ... }) }`) so Unix `acquireOSLockFile` is identically idempotent against double-release inode reuse on `ext4`/`tmpfs`!
    * In `internal/ops/reviewlock_windows.go`:
      - Import `"sync"`. Add package-private test hook `var testHookAfterLockCloseBeforeRemove func(lockAbs string)`.
      - Add `lockLeafPresentInParentDir(lockAbs string) (present bool, dirAccessible bool)` reading `os.ReadDir(filepath.Dir(lockAbs))`: if `err != nil`, return `false, false`; check exact `e.Name() == base` first (`return true, true`); only treat a case-variant `strings.EqualFold(e.Name(), base)` entry as `present == true` when `_, lerr := os.Lstat(lockAbs)` is NOT `fs.ErrNotExist` (preserving correctness on `FILE_CS_FLAG_CASE_SENSITIVE_DIR` directories!).
      - In `acquireOSLockFile` (lines 48–86):
        * Pre-open `rejectUnsafeLockLeaf(lockAbs)` branch: if `errors.Is(uerr, ErrPathEscape)` or `!errors.Is(uerr, errorAccessDenied)`, return `nil, uerr`; otherwise check `present, dirOK := lockLeafPresentInParentDir(lockAbs)` — if `!dirOK || !present`, increment `accessDeniedNoLeafStreak` and return `nil, fmt.Errorf("record review: open lock file: %w", uerr)` once `accessDeniedNoLeafStreak > 1`, else set `accessDeniedNoLeafStreak = 0` and `continue`.
        * Post-`createLockFileFunc` `errorAccessDenied` branch: after `rejectUnsafeLockLeaf` `ErrPathEscape` check, if `_, lerr := os.Lstat(lockAbs); lerr == nil` set `accessDeniedNoLeafStreak = 0`; else check `present, dirOK := lockLeafPresentInParentDir(lockAbs)` — if `!dirOK || !present` increment `accessDeniedNoLeafStreak` and return `nil, fmt.Errorf("record review: open lock file: %w", err)` once `accessDeniedNoLeafStreak > 1`, else set `accessDeniedNoLeafStreak = 0`.
      - In `release` (lines 102–115): wrap in `var releaseOnce sync.Once`; inside `releaseOnce.Do`, inspect `syscall.GetFileInformationByHandle(h, &cur)` (`cur.NumberOfLinks == 1`) and `fdStat, fdStatErr := f.Stat()` **before** `_ = f.Close()`, invoke `if testHookAfterLockCloseBeforeRemove != nil { testHookAfterLockCloseBeforeRemove(lockAbs) }`, and call `_ = os.Remove(lockAbs)` ONLY when `unlink && fdStatErr == nil && rejectUnsafeLockLeaf(lockAbs) == nil` AND `pathStat, lerr := os.Lstat(lockAbs); lerr == nil && os.SameFile(fdStat, pathStat)`.
* **Acceptance Criteria**:
  1. `acquireOSLockFile`'s returned `release` closure is idempotent via `sync.Once` in **both** `internal/ops/reviewlock_windows.go` and `internal/ops/reviewlock_unix.go`, and verifies `os.SameFile(fdStat, pathStat)` before `os.Remove` on Windows.
  2. Persistent `errorAccessDenied` when the parent directory denies access or contains no matching lock leaf fails closed with wrapped `errorAccessDenied` (honoring case-sensitive directories), while read-only existing regular leaves and delete-pending leaves continue returning `ErrRecordingActive`.
  3. `TestAcquireOSLockFileReleaseIdempotenceSameFileAndACLDenial` and all existing `internal/ops/...` tests pass (`go test -count=1 ./internal/ops/...`, `GOOS=linux go build ./internal/ops/...`, and `GOOS=linux go vet ./internal/ops/...`).

### Unit 5 (`239.005-T`): Crash-Safe Atomic Single-Link Shared Lock Metadata Publication in `internal/ops/caswrite.go` (`7F8514CC` Item 2b)

* **Covers**: `R-CASLOCK-ATOMIC` (`7F8514CC` item 2b, `D4`)
* **Dependencies**: `239.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/caswrite.go`
  - `internal/ops/caswrite_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED**: Add package-private hooks `var testHookOnSharedLockPublished func(lockPath string)` and `var testHookAfterSharedLockLinkBeforeStageRemove func(stagePath, lockPath string)` in `internal/ops/caswrite.go` (non-panicking in production when `nil`) and RED roster test `TestAcquireSharedFileLockPublishesCompleteSingleLinkMetadataAtomically` (marker `239.005-T:TestAcquireSharedFileLockPublishesCompleteSingleLinkMetadataAtomically`) in `internal/ops/caswrite_test.go` asserting:
    1. At publication and under concurrent `CASWriteWithBackoff` + `TryRecoverStaleSharedFileLock` contention, `.<base>.lock` NEVER appears with `0` bytes or partial JSON and always has `nlink == 1` (`InspectRegularSingleLinkFile` passes) before `.recover` is released;
    2. Crash-recovery state transition: when a writer crashes right after `os.Link(stagePath, cleanLockPath)` and before removing `stageLeaf` (leaving dead-PID `cleanLockPath` AND sibling `<lockLeaf>.stage.<deadPID>.<hex>` on disk with `nlink == 2`), `TryRecoverStaleSharedFileLock` / `CASWriteWithBackoff` reaps the dead-PID `.stage.` link under `.recover` (restoring `nlink == 1`), recovers the stale lock, and completes the CAS write cleanly;
    3. All existing `caswrite_test.go` tests — including `TestCASBatchRollbackUsesUnmodifiedSnapshot`, `TestCASBatchRestoresEarlierWriteOnCommittedSyncFailure` (`syncParentDir` `calls == 2` seam), and `TestCASWriteWithBackoff_ExhaustsAfterThreeRetriesFailClosed` (`len(entries) == 2`) — remain 100% green.
  - **GREEN (`internal/ops/caswrite.go`)**:
    * **Never call `syncDirDurable` inside `acquireSharedFileLock`** (preserving exact `syncParentDir` call counts expected by `TestCASBatchRollbackUsesUnmodifiedSnapshot` and `TestCASBatchRestoresEarlierWriteOnCommittedSyncFailure`; `sf.Sync()` flushes staged metadata bytes before `os.Link`).
    * Extract `tryRecoverStaleSharedFileLockLocked(dirRoot *os.Root, parentDir, lockLeaf, cleanLockPath string) (bool, error)` called under `acquireOSLockFile(filepath.Join(parentDir, lockLeaf+".recover"))` (wrapped in a local `sync.Once` helper `releaseOnce` in both `TryRecoverStaleSharedFileLock` and `acquireSharedFileLock`):
      1. **Dead-PID `.stage.*` crash reaper (under `.recover`)**: scan `os.ReadDir(parentDir)` for any regular non-symlink entry matching `lockLeaf + ".stage.<pid>.<hex>"`: parse `<pid>`; if `pid > 0 && !isProcessAliveFunc(pid)`, remove it via `dirRoot.Remove(entryName)` so an interrupted crash between `os.Link` and `Remove(stageLeaf)` drops `cleanLockPath`'s `nlink` from `2` back to `1` before `InspectRegularSingleLinkFile` runs!
      2. **Concurrent Linux unlink (`st.Nlink == 0`) tolerance**: when `InspectRegularSingleLinkFile(f)` fails in `tryRecoverStaleSharedFileLockLocked`, check `_, lerr := dirRoot.Lstat(lockLeaf)`: if `errors.Is(lerr, fs.ErrNotExist)` (a concurrent live holder released and unlinked `lockLeaf` after `openContainedLeafReadOnly` opened `f`, dropping `st.Nlink` to `0` on POSIX), return `(true, nil)` rather than `ErrPathEscape`!
    * Harden `acquireSharedFileLock(path string)`:
      1. Validate `parentDir` via `pInfo, err := os.Lstat(parentDir)` (`IsDir()`, non-symlink/non-reparse) and `dirRoot, err := os.OpenRoot(parentDir)`, verifying `dotStat, derr := dirRoot.Stat(".")` satisfies `os.SameFile(pInfo, dotStat)`.
      2. Pre-marshal complete `metadataBytes := append(metadata, '\n')` in memory.
      3. Acquire `rawRelease, gerr := acquireOSLockFile(filepath.Join(parentDir, lockLeaf+".recover"))` (returning `ErrRecordingActive` if contended), wrap in `var guardOnce sync.Once; releaseGuard := func() { guardOnce.Do(rawRelease) }`, and `defer releaseGuard()`.
      4. Under `releaseGuard`:
         - Call `reapDeadStageLinks(dirRoot, parentDir, lockLeaf)` first; then check `inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)`: if `lockLeaf` exists, run `recovered, recErr := tryRecoverStaleSharedFileLockLocked(...)` (returning `recErr` on error or `ErrRecordingActive` if `!recovered`).
         - Create `stageLeaf := fmt.Sprintf("%s.stage.%d.%s", lockLeaf, os.Getpid(), stageRandHex)` via `dirRoot.OpenFile(stageLeaf, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)`, write `metadataBytes`, `sf.Sync()`, capture `sfStat, statErr := sf.Stat()`, and `sf.Close()` (removing `stageLeaf` and failing closed on any error).
         - Link without overwrite via `os.Link(filepath.Join(parentDir, stageLeaf), cleanLockPath)` (no partial direct-write fallback: if `errors.Is(linkErr, fs.ErrExist)` remove `stageLeaf` and return `ErrRecordingActive`; on any other error remove `stageLeaf` and return wrapped error).
         - Invoke `if testHookAfterSharedLockLinkBeforeStageRemove != nil { testHookAfterSharedLockLinkBeforeStageRemove(...) }`.
         - Remove `stageLeaf` via `dirRoot.Remove(stageLeaf)` retrying across `windowsRenameBackoffs` on `isTransientRenameError`. If `Remove(stageLeaf)` still fails, roll back `cleanLockPath` (`if cur, e := dirRoot.Lstat(lockLeaf); e == nil && os.SameFile(sfStat, cur) { _ = dirRoot.Remove(lockLeaf) }`) while holding `releaseGuard` and return the error so `nlink=2` is never left wedged!
         - Open and verify `lockLeaf` inside `dirRoot`: `InspectRegularSingleLinkFile(lf) == nil` and `os.SameFile(sfStat, lfStat)` (if verification fails, remove `lockLeaf` when `os.SameFile(sfStat, cur)` holds under `releaseGuard` and return error).
         - Call `releaseGuard()` explicitly (`guardOnce` guarantees single execution), invoke `if testHookOnSharedLockPublished != nil { testHookOnSharedLockPublished(cleanLockPath) }`, and return `&sharedFileLock{path: cleanLockPath, info: lfStat, token: owner}, nil`.
* **Acceptance Criteria**:
  1. `acquireSharedFileLock` never creates a `0`-byte or partial lock file, never calls `syncDirDurable` (`syncParentDir` test seam unaffected), guarantees `nlink == 1` and `os.SameFile(sfStat, lfStat)` before releasing `.recover`, and rolls back `lockLeaf` under `.recover` if post-link stage cleanup or verification fails.
  2. Dead-PID `.stage.*` crash artifacts left between `os.Link` and `Remove(stageLeaf)` are deterministically reaped under `.recover` so crashed `nlink == 2` locks recover cleanly, and concurrent POSIX holder unlink (`st.Nlink == 0`) never triggers false `ErrPathEscape`.
  3. `TestAcquireSharedFileLockPublishesCompleteSingleLinkMetadataAtomically` and all existing `internal/ops/...` tests pass (`go test -count=1 ./internal/ops/...`, `GOOS=linux go build ./internal/ops/...`, and `GOOS=linux go vet ./internal/ops/...`).

### Unit 6 (`239.006-T`): Consolidate Canonical `ValidateNonVacuousTestRun` into `internal/ops/verifyrunner.go` (`7F8514CC` Item 4a)

* **Covers**: `R-NONVACUOUS-OPS` (`7F8514CC` item 4a, `D5`)
* **Dependencies**: `239.001-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/verifyrunner.go`
  - `internal/ops/verifyrunner_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED (`P-004` non-panicking Go RED stub)**: Export `ErrVacuousTestRunRefused = errors.New("VACUOUS_TEST_RUN_REFUSED")` and non-panicking stub `func ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error { return nil }` in `internal/ops/verifyrunner.go`, plus RED roster test `TestValidateNonVacuousTestRunCanonicalContract` in `internal/ops/verifyrunner_test.go` asserting vacuous `[no tests to run]` output returns an error satisfying `errors.Is(err, ErrVacuousTestRunRefused)` (`t.Fatalf("239.006-T:TestValidateNonVacuousTestRunCanonicalContract: ...")` in RED without aborting the package binary).
  - **GREEN (`internal/ops/verifyrunner.go`)**:
    * Implement exported `ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error` with GoDoc comment, returning `nil` when `exitCode != 0` and `fmt.Errorf("%w: no tests executed", ErrVacuousTestRunRefused)` (`"VACUOUS_TEST_RUN_REFUSED: no tests executed"`) when `vacuous && !executed`.
    * Simplify `validateNonVacuousVerificationOutput(stdout, stderr []byte, exitCode int) error` to delegate to `ValidateNonVacuousTestRun` using dual `%w` wrapping (`fmt.Errorf("%w: %w", ErrVerificationCommandVacuous, err)` so both `errors.Is(err, ErrVerificationCommandVacuous)` and `errors.Is(err, ErrVacuousTestRunRefused)` hold!) while retaining `RunVerificationCommand`'s empty-output check (`strings.TrimSpace(combined) == ""`).
* **Acceptance Criteria**:
  1. `ops.ValidateNonVacuousTestRun` and `ops.ErrVacuousTestRunRefused` are exported in `internal/ops/verifyrunner.go` as the single canonical implementation, and `validateNonVacuousVerificationOutput` wraps errors with `%w: %w` preserving both sentinel errors.
  2. `TestValidateNonVacuousTestRunCanonicalContract` and all existing `internal/ops/...` tests pass (`go test -count=1 ./internal/ops/...` and `GOOS=linux go vet ./internal/ops/...`).

### Unit 7 (`239.007-T`): Add Worker `ctx.Done()` Cancellation in `EvaluateLineEndingPreflight` & Delegate `gates.ValidateNonVacuousTestRun` to `ops` (`internal/gates/line_endings.go`) (`7F8514CC` Items 3 & 4b)

* **Covers**: `R-PREFLIGHT-CTX` (`7F8514CC` items 3 & 4b, `D5`)
* **Dependencies**: `239.006-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/gates/line_endings.go`
  - `internal/gates/line_endings_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED (`P-004` non-panicking Go RED stub)**: Export `func EvaluateLineEndingPreflightContext(ctx context.Context, workspace string, paths []string) (LineEndingPreflightReport, error) { return LineEndingPreflightReport{}, nil }` in `internal/gates/line_endings.go` (non-panicking!), and add `TestEvaluateLineEndingPreflightWorkerContextCancellationAndOpsDelegation` in `internal/gates/line_endings_test.go` asserting (1) pre-cancelled and mid-scan cancelled `ctx` (via `testHookBeforePreflightLeafLstat` cancelling `ctx` on the 2nd candidate out of 100 tracked files) aborts remaining reads promptly without deadlock and returns an error wrapping `context.Canceled`, and (2) `errors.Is(ValidateNonVacuousTestRun([]byte("0 tests executed\n"), nil, 0), ops.ErrVacuousTestRunRefused)` is `true` (`t.Fatalf("239.007-T:TestEvaluateLineEndingPreflightWorkerContextCancellationAndOpsDelegation: ...")` in RED).
  - **GREEN (`internal/gates/line_endings.go`)**:
    * Implement `EvaluateLineEndingPreflightContext(ctx context.Context, workspace string, paths []string) (LineEndingPreflightReport, error)`: default `if ctx == nil { ctx = context.Background() }`, check `if err := ctx.Err(); err != nil { return LineEndingPreflightReport{}, fmt.Errorf("line ending preflight: %w", err) }` both **at function entry** (before spawning `git`) and **again right before launching the 8 worker goroutines** (since `git status` and `git grep` ignore non-zero exit errors), check `if ctx.Err() != nil { return }` at the top of each worker's `for i := range jobs` iteration, and guard `jobs <- i` with:
        ```go
        sendLoop:
        for i := range selected {
            select {
            case <-ctx.Done():
                break sendLoop
            case jobs <- i:
            }
        }
        close(jobs)
        workers.Wait()
        ```
        Because `select` wakes immediately on `<-ctx.Done()` even if all 8 workers exited early, `close(jobs)` and `workers.Wait()` are guaranteed deadlock-free under every goroutine scheduling order!
    * Replace `ValidateNonVacuousTestRun` in `internal/gates/line_endings.go` (lines 364–407) with `return ops.ValidateNonVacuousTestRun(stdout, stderr, exitCode)` and remove the now-redundant `zeroTestsPattern`, `positiveTestsPattern`, `"encoding/json"`, and `"regexp"` imports from `internal/gates/line_endings.go`.
* **Acceptance Criteria**:
  1. `EvaluateLineEndingPreflightContext` and `EvaluateLineEndingPreflight` in `internal/gates/line_endings.go` check `ctx.Done()` / `ctx.Err()` in both the producer dispatch loop and worker goroutines without deadlocking, halting remaining file reads promptly on cancellation/deadline.
  2. `gates.ValidateNonVacuousTestRun` delegates to `ops.ValidateNonVacuousTestRun` with zero duplicated regexes or JSON-event parsing in `internal/gates/line_endings.go`, and `errors.Is(err, ops.ErrVacuousTestRunRefused)` holds.
  3. `TestEvaluateLineEndingPreflightWorkerContextCancellationAndOpsDelegation` and all existing `internal/gates/...` tests pass.

### Unit 8 (`239.008-T`): Add In-Repo `AGENT_TEMP_DIR` & `GIT_CEILING_DIRECTORIES` Containment to Startup Templates (`start.ps1.tmpl`, `start.sh.tmpl`) (`A34432A2` Part 1)

* **Covers**: `R-STARTUP-TEMP` (`A34432A2` Part 1, `D6`)
* **Dependencies**: None
* **Execution Posture**: Non-docs `harness-surface:none` template authoring
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/scripts/start.ps1.tmpl`
  - `templates/scripts/start.sh.tmpl`
* **Implementation Specification**:
  1. **`templates/scripts/start.ps1.tmpl`** (split cleanly across two exact placements, preserving literal `Set-Location -LiteralPath $PSScriptRoot`, `$env:ENGRAM_WORKSPACE = $PSScriptRoot`, `$enabledSidecars = @({{ENABLED_SIDECARS_PS1}})`, and default custom tail markers required by `contracts_test.go` and `startupscript.go`):
     - **Placement A — At script entry (BEFORE `Set-Location -LiteralPath $PSScriptRoot` and BEFORE reading `.env.local`)**:
       * Reject a symlink or reparse-point workspace root immediately (`$rootItem = Get-Item -LiteralPath $PSScriptRoot -Force; if (($rootItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) { Write-Error "Refusing symlink or reparse-point workspace root: $PSScriptRoot"; exit 1 }`) and set `$RepoRoot = [IO.Path]::GetFullPath($PSScriptRoot)`.
       * Guard the `.env.local` loader so a symlinked/reparse `.env.local` is never followed (`if ((Test-Path -LiteralPath $envLocalPath -PathType Leaf) -and (((Get-Item -LiteralPath $envLocalPath -Force).Attributes -band [IO.FileAttributes]::ReparsePoint) -eq 0))`).
     - **Placement B — Immediately AFTER `.env.local` loading and BEFORE `COPILOT_HOME` / sidecar syncs**:
       * Compute `$DefaultAgentTempDir = [IO.Path]::Combine($RepoRoot, ".gsd", "runtime", "tmp")` and `$repoPrefix = $RepoRoot.TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar`.
       * Validate `$env:AGENT_TEMP_DIR`: reject control chars (`[\x00-\x1F]`), `*`, `?`, `[`, `[IO.Path]::PathSeparator`, and `:` outside an optional Windows drive prefix (`^[A-Za-z]:[/\\]`), and wrap `[IO.Path]::IsPathRooted` + `[IO.Path]::GetFullPath` inside `try { ... } catch { $candidate = $null }` so malformed characters (`|`, `<`, `>`, `"`) never throw uncaught `.NET` `ArgumentException`s on PowerShell 5.1; verify `$candidate.StartsWith($repoPrefix, $pathCmp)`, reject `.git` / `.git/*`, and verify every existing segment under `$RepoRoot` is a non-`ReparsePoint` container, falling back to `$fullTemp = $DefaultAgentTempDir` otherwise. Assign `$env:AGENT_TEMP_DIR = $fullTemp`.
       * **Pre-creation AND post-creation segment verification**: walk every segment of `$env:AGENT_TEMP_DIR` below `$RepoRoot` (including after fallback to `$DefaultAgentTempDir`) **before** `New-Item -ItemType Directory` runs (failing closed `exit 1` without creating directories if any existing segment has `ReparsePoint` or `-not $item.PSIsContainer`), create `$env:AGENT_TEMP_DIR`, and **re-verify** all segments under `$RepoRoot` as non-`ReparsePoint` containers immediately after `New-Item`.
       * Export `$env:TEMP = $env:AGENT_TEMP_DIR`, `$env:TMP = $env:AGENT_TEMP_DIR`, `$env:TMPDIR = $env:AGENT_TEMP_DIR` (preserving lexical relativity to `$PSScriptRoot` for `start_ps1_test.go`), and append `$env:AGENT_TEMP_DIR` to `$env:GIT_CEILING_DIRECTORIES` using `[IO.Path]::PathSeparator` — plus on Windows resolve each segment's canonical long filesystem name in a non-fatal `try/catch` (`[IO.Directory]::GetFileSystemEntries($parent, $seg)[0]` walking from drive root so 8.3 short segments like `RUNNER~1` expand to their `FindFirstFileW` long names without external tools) and append that expanded path to `$env:GIT_CEILING_DIRECTORIES` when distinct so `git` `getcwd()` ceiling matching always hits!
  2. **`templates/scripts/start.sh.tmpl`** (split cleanly across two exact placements — **never** re-evaluating relative `dirname "${BASH_SOURCE[0]}"` after `cd "$script_dir"`!):
     - **Placement A — At script entry (line 20, BEFORE `cd` and BEFORE reading `.env.local`)**:
       * Resolve `raw_script_dir="$(dirname "${BASH_SOURCE[0]}")"`, check logical path `logical_dir="$(cd -- "$raw_script_dir" && pwd -L)" || exit 1`, and fail closed if `[[ -L "${logical_dir%/}" ]]` (catching `./start.sh` invoked inside a symlinked workspace root where `raw_script_dir` is `"."`!).
       * Resolve physical `script_dir="$(cd -P -- "$raw_script_dir" && pwd -P)" || exit 1`, set `REPO_ROOT="$script_dir"`, `cd "$script_dir"`, preserve `"$script_dir/.kbdb/bin"`, `"$script_dir/.gsd"`, and `export ENGRAM_WORKSPACE="$script_dir"`, and guard `.env.local` with `if [[ -f "$env_local" && ! -L "$env_local" ]]; then`.
     - **Placement B — Immediately AFTER `.env.local` loading and BEFORE `COPILOT_HOME` / sidecar syncs**:
       * Detect Git for Windows / MSYS2 ceiling root without requiring `git` on `PATH`: `if win_root="$(cd -P -- "$REPO_ROOT" && pwd -W 2>/dev/null)" && [[ "$win_root" =~ ^[A-Za-z]:/ ]]; then CEILING_SEP=";"; CEILING_ROOT="${win_root%/}"; else CEILING_SEP=":"; CEILING_ROOT="$REPO_ROOT"; fi`.
       * Initialize `DEFAULT_AGENT_TEMP_DIR="$REPO_ROOT/.gsd/runtime/tmp"` and `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` first (safe under `set -u`), strip `\r`, normalize `\` to `/`, validate candidate `AGENT_TEMP_DIR` using `$REPO_ROOT` (rejecting control chars, `:`, `;`, `*`, `?`, `[`, `..` segments, `.git`/`.git/*`, outside-`$REPO_ROOT` paths, and `-L` or non-directory segments), and fall back to `DEFAULT_AGENT_TEMP_DIR` when unset/invalid.
       * Walk all segments of final `AGENT_TEMP_DIR` below `$REPO_ROOT` **before** `mkdir -p "$AGENT_TEMP_DIR"` (failing closed `exit 1` on any `-L` symlink or non-directory without creating directories), run `mkdir -p "$AGENT_TEMP_DIR" || exit 1`, verify `[ -d "$AGENT_TEMP_DIR" ] && [ ! -L "$AGENT_TEMP_DIR" ]` and `pwd -P` equality inside `"$REPO_ROOT/"`, `export AGENT_TEMP_DIR TEMP="$AGENT_TEMP_DIR" TMP="$AGENT_TEMP_DIR" TMPDIR="$AGENT_TEMP_DIR"`, and append `$AGENT_TEMP_DIR` (plus `${CEILING_ROOT}/${AGENT_TEMP_DIR#"$REPO_ROOT"/}` and `cygpath -ml "$AGENT_TEMP_DIR" 2>/dev/null` when `CEILING_ROOT != REPO_ROOT` and distinct, expanding Windows 8.3 short segments for `git.exe` `mingw_getcwd()`) to `GIT_CEILING_DIRECTORIES` and `export GIT_CEILING_DIRECTORIES`.
* **Acceptance Criteria**:
  1. `templates/scripts/start.ps1.tmpl` and `templates/scripts/start.sh.tmpl` reject symlinked/reparse workspace roots and symlinked `.env.local` before `cd`/`.env.local` loading, succeed when invoked from outside the workspace directory (`bash subdir/start.sh`), guard PowerShell `GetFullPath` in `try/catch`, enforce pre- and post-creation symlink/reparse validation, export `AGENT_TEMP_DIR`/`TEMP`/`TMP`/`TMPDIR`, and populate `GIT_CEILING_DIRECTORIES` (including Windows 8.3 long-path parity) without requiring `git` on `PATH`.
  2. Only existing registered template placeholders are used, `TestStartupScriptsAnchorEngramWorkspaceAndGSDPath` (`contracts_test.go`) passes, and `ClassifyStartupScript` markers remain `current`.
  3. `go test -count=1 ./internal/startupscript -run "TestClassifyStartupScriptAndMigration|TestPrePushHooksAndTemplatesEnforceInRepoTempAndGitCeilingContainment"` and `go test -count=1 ./internal/verifyworkspace/...` pass.

### Unit 9 (`239.009-T`): Update `templates/scripts/.env.local.tmpl` & `docs/environment-setup.md` for `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` (`A34432A2` Part 2)

* **Covers**: `R-STARTUP-TEMP` (`A34432A2` Part 2, `D6`)
* **Dependencies**: `239.008-T`
* **Execution Posture**: Mixed template + companion documentation update (`harness-surface:none`; per `P-002`, mixed `templates/` + `docs/` scope disqualifies `harness-verification-gated` and stays on the non-docs `harness-surface:none` path, skipping `T2`/`T3` or receiving `harness-ready` only — NEVER `harness-verification-gated`)
* **Sizing & Label**: `size: XS`, `complexity: trivial`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/scripts/.env.local.tmpl`
  - `docs/environment-setup.md`
* **Implementation Specification**:
  1. **`templates/scripts/.env.local.tmpl`**:
     - Preserve `{{PROJECT_NAME}}`, `workspaceFolder={{WORKSPACE_ROOT}}`, and `{{KBDB_ENV_BLOCK}}` intact.
     - Add a documented optional commented-out override block (`# AGENT_TEMP_DIR=.gsd/runtime/tmp`) explaining that `start.ps1` / `start.sh` and `.githooks/pre-push.{ps1,sh}` default `AGENT_TEMP_DIR` (and `TEMP`, `TMP`, `TMPDIR`, plus `GIT_CEILING_DIRECTORIES`) to `<workspace>/.gsd/runtime/tmp`, canonicalize valid workspace-contained relative or absolute overrides, reset external/unsafe overrides to `.gsd/runtime/tmp`, and fail closed if `.gsd` or any temp ancestor is a symlink or reparse point.
  2. **`docs/environment-setup.md`**:
     - In `## Startup Scripts` and `### Local environment file (.env.local)`, document that `start.ps1` and `start.sh` reroute `AGENT_TEMP_DIR`, `TEMP`, `TMP`, and `TMPDIR` to `<workspace>/.gsd/runtime/tmp` (honoring valid workspace-contained `AGENT_TEMP_DIR` overrides from the environment or `.env.local`, rejecting symlink/reparse ancestors before directory creation, and appending `AGENT_TEMP_DIR` to `GIT_CEILING_DIRECTORIES` per `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md` so temporary test workspaces inside `.gsd/runtime/tmp` do not accidentally discover the enclosing Git repository).
     - Preserve valid Markdown heading hierarchy (`MD001`, `MD025`, `MD041`), UTF-8 without BOM, LF line endings, and zero unescaped `|` inside inline code spans in table rows.
* **Acceptance Criteria**:
  1. `templates/scripts/.env.local.tmpl` documents `# AGENT_TEMP_DIR=.gsd/runtime/tmp` without introducing any new `{{...}}` template variables.
  2. `docs/environment-setup.md` accurately documents workspace-contained `AGENT_TEMP_DIR`, `TEMP`/`TMP`/`TMPDIR`, pre-creation symlink/reparse validation, and `GIT_CEILING_DIRECTORIES` behavior across `start.ps1`, `start.sh`, and `.env.local`, and passes `markdownlint` (`MD001`, `MD025`, `MD041`).

### Unit 10 (`239.010-T`): Reroute `start.ps1` & `start.sh` Through In-Repo `AGENT_TEMP_DIR` & `GIT_CEILING_DIRECTORIES` with Behavioral & Parity Suite (`startup_temp_reroute_test.go`) (`A34432A2` Part 3)

* **Covers**: `R-STARTUP-TEMP` (`A34432A2` Part 3 — completes `100%` of `A34432A2`, `D6`)
* **Dependencies**: `239.008-T`
* **Execution Posture**: Non-docs `harness-surface:none` script mirror alignment + behavioral test suite
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `start.ps1`
  - `start.sh`
  - `internal/startupscript/startup_temp_reroute_test.go`
* **Implementation Specification**:
  1. **`start.ps1`**:
     - Apply Placement A (`$PSScriptRoot` non-`ReparsePoint` check before `Set-Location -LiteralPath $PSScriptRoot` and `.env.local` non-`ReparsePoint` guard) and Placement B (exact `AGENT_TEMP_DIR` + `GetFullPath` `try/catch` + pre- and post-`New-Item` `ReparsePoint` verification + `TEMP`/`TMP`/`TMPDIR` + Windows 8.3 long-path `GIT_CEILING_DIRECTORIES` containment block from `start.ps1.tmpl` in `239.008-T`), replacing hardcoded `$env:TEMP = Join-Path $workspaceBinDirectory "tmp"` while preserving dogfood `.bin` `PATH`, `BUN_*`, and local `.bin/*.exe` + `tools/mcp/node_modules/...` checks (also verifying `.bin` and `$env:BUN_INSTALL_CACHE_DIR` are not `ReparsePoint`s before `New-Item`).
  2. **`start.sh`**:
     - Apply Placement A (`logical_dir` symlink check + `script_dir="$(cd -P -- "$raw_script_dir" && pwd -P)"` + `REPO_ROOT="$script_dir"` at line 20 before `cd "$script_dir"`, plus `.env.local` `&& ! -L` guard) and Placement B (exact `AGENT_TEMP_DIR` + pre-`mkdir` symlink check + physical `pwd -P` check + `TEMP`/`TMP`/`TMPDIR` + `GIT_CEILING_DIRECTORIES` containment block from `start.sh.tmpl` in `239.008-T`) after `.env.local` loading.
  3. **`internal/startupscript/startup_temp_reroute_test.go`**:
     - Implement `TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment` verifying structural parity of the `AGENT_TEMP_DIR`/`GIT_CEILING_DIRECTORIES` containment blocks across `start.ps1`/`templates/scripts/start.ps1.tmpl` and `start.sh`/`templates/scripts/start.sh.tmpl` (accounting for `start.ps1`'s retained dogfood `.bin`/`BUN_*` block) and behavioral execution under `pwsh` and `bash` (including invoking from an outside working directory `cmd.Dir = parentDir`):
       * Absent `AGENT_TEMP_DIR` in process env (under `set -euo pipefail` in Bash and PowerShell) defaults `AGENT_TEMP_DIR`/`TEMP`/`TMP`/`TMPDIR` to `<workspace>/.gsd/runtime/tmp`, appends to `GIT_CEILING_DIRECTORIES` (even when Windows `%TEMP%` uses 8.3 short names), and causes `git -C <TEMP/child> rev-parse --git-dir` inside an initialized Git repo to exit non-zero;
       * `.env.local` `AGENT_TEMP_DIR=.gsd/runtime/from-env-local` is loaded when `AGENT_TEMP_DIR` is unset (and a symlinked `.env.local` is ignored/refused);
       * Relative override `AGENT_TEMP_DIR=.gsd/runtime/custom-tmp` is canonicalized to `<workspace>/.gsd/runtime/custom-tmp`;
       * Unsafe/malformed overrides (outside workspace, `..`, `.git`, `;` / `:`, newline, glob `*`/`?`/`[`, illegal Windows chars `|<>`, or symlinked override subdir) reset safely to `<workspace>/.gsd/runtime/tmp` without crashing;
       * Symlinked workspace root (`./start.sh` or `bash link/start.sh`) or symlinked `<workspace>/.gsd` / `<workspace>/.gsd/runtime` (including after fallback) fails closed (`exit 1`) **before** `New-Item` / `mkdir -p` runs and leaves external targets untouched;
       * Non-Git workspace without `git` on `PATH` succeeds cleanly.
* **Acceptance Criteria**:
  1. `start.ps1` and `start.sh` enforce script-entry workspace-root validation and exact `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` containment parity with `start.ps1.tmpl` and `start.sh.tmpl` (including out-of-directory invocation and Windows 8.3 ceiling parity) while preserving `start.ps1`'s dogfood `.bin` and `BUN_*` checks.
  2. `TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment` and `TestWorkspaceStartupLocalSidecars` pass under `go test -count=1 ./internal/startupscript -run "TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment|TestWorkspaceStartupLocalSidecars|TestClassifyStartupScriptAndMigration"`.

### Unit 11 (`239.011-T`): Align `plan-harden` Strict-Safety `ActionRisk` / `ProposedAction` / `ActionResult` Contract & Refresh `.gsd/harness-manifest.yaml` Checksums (`A5D46E9E` + Terminal Manifest Sync)

* **Covers**: `R-PLANHARDEN-SAFETY` (`A5D46E9E` + manifest sync for `A34432A2`, `D7`)
* **Dependencies**: `239.002-T`, `239.003-T`, `239.005-T`, `239.007-T`, `239.009-T`, `239.010-T` (terminal task across all tracks; every prerequisite's GREEN commit must compile and pass its designated checks before `239.011-T` begins)
* **Execution Posture**: Non-docs `harness-surface:none` skill template/mirror parity + terminal manifest checksum & integration verification
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `templates/skills/plan-harden/SKILL.md.tmpl`
  - `.github/skills/plan-harden/SKILL.md`
  - `.gsd/harness-manifest.yaml`
* **Implementation Specification**:
  1. **`templates/skills/plan-harden/SKILL.md.tmpl` & `.github/skills/plan-harden/SKILL.md`**:
     - Align line 6 of `templates/skills/plan-harden/SKILL.md.tmpl` from `## Plan Hardening` to `# Plan Hardening` so rendered template output matches `.github/skills/plan-harden/SKILL.md` byte-for-byte after resolving `{{DOCS_PLANS}}` -> `docs/plans` and `{{DOCS_COMPOUND}}` -> `docs/compound`.
     - In `### Phase 3: Harden the Plan` and `### Phase 4: Append the Hardening Record` (including an explicit `#### Section 4.3 Strict-Safety Table Contract` subsection in both files), mandate exact compliance with `.github/instructions/strict-safety.instructions.md`:
       * **`ActionRisk` closed enum (4 allowed values only)**: `low`, `moderate`, `high`, `destructive` (explicitly forbid non-schema synonyms such as `safe`, `none`, `info`, or `medium`).
       * **`ProposedAction` required fields (all 5 required)**: `summary`, `targets`, `change_kind`, `rollback`, `approval_required`.
       * **`ActionResult` closed enum (6 allowed values only)**: `planned`, `approved`, `blocked`, `applied`, `rolled-back`, `abandoned` (at Stage plan-hardening time, unexecuted downstream actions record `planned`).
       * **`DOC-01` table safety**: forbid unescaped `|` characters inside inline code spans within Markdown table rows.
  2. **`.gsd/harness-manifest.yaml`**:
     - Recompute and update the canonical LF SHA-256 `checksum` entries for:
       * `start.ps1`
       * `start.sh`
       * `.github/skills/plan-harden/SKILL.md`
     - Verify `TestManifestArtifactsPinnedToLFInGitattributes`, `gsd verify-workspace --workspace . --json` (`0` blockers), and `PAR-01` / full `go test -count=1 ./...` against the Section 1.1 clean-foreign-file snapshot under `.gsd/runtime/tmp/` without modifying live `.gsd/carry-forward.yaml` or `.mcp.json`.
* **Acceptance Criteria**:
  1. `templates/skills/plan-harden/SKILL.md.tmpl` (when rendered with workspace variables) matches `.github/skills/plan-harden/SKILL.md` byte-for-byte, passes `MD001`/`MD025`/`MD041`, and explicitly enforces the closed `ActionRisk` enum (`low`, `moderate`, `high`, `destructive`), all 5 `ProposedAction` fields, and the closed `ActionResult` enum (`planned`, `approved`, `blocked`, `applied`, `rolled-back`, `abandoned`).
  2. `.gsd/harness-manifest.yaml` records exact canonical LF SHA-256 checksums for `start.ps1`, `start.sh`, and `.github/skills/plan-harden/SKILL.md`.
  3. `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers), `go test -count=1 ./internal/verifyworkspace/... ./internal/gates/...`, and snapshot-verified `.\.bin\gsd.exe gate pre-review` (`0` findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01`) + `go test -count=1 ./...` all pass.

---

## 3. Task File Budget & Zero-Overlap Matrix

| Task ID | Owned File 1 | Owned File 2 | Owned File 3 | File Count (`<= 3`) | Task Overlap | Foreign Overlap (`.gsd/carry-forward.yaml`, `.mcp.json`) |
|---|---|---|---|---|---|---|
| `239.001-T` | `internal/ops/exec.go` | `internal/ops/exec_test.go` | — | `2` | `0` | `0` |
| `239.002-T` | `scripts/convert-to-gsd.ps1` | `internal/startupscript/convert_to_gsd_test.go` | — | `2` | `0` | `0` |
| `239.003-T` | `internal/verifyworkspace/skillrefs.go` | `internal/verifyworkspace/skillrefs_test.go` | — | `2` | `0` | `0` |
| `239.004-T` | `internal/ops/reviewlock_windows.go` | `internal/ops/reviewlock_unix.go` | `internal/ops/reviewlock_windows_test.go` | `3` | `0` | `0` |
| `239.005-T` | `internal/ops/caswrite.go` | `internal/ops/caswrite_test.go` | — | `2` | `0` | `0` |
| `239.006-T` | `internal/ops/verifyrunner.go` | `internal/ops/verifyrunner_test.go` | — | `2` | `0` | `0` |
| `239.007-T` | `internal/gates/line_endings.go` | `internal/gates/line_endings_test.go` | — | `2` | `0` | `0` |
| `239.008-T` | `templates/scripts/start.ps1.tmpl` | `templates/scripts/start.sh.tmpl` | — | `2` | `0` | `0` |
| `239.009-T` | `templates/scripts/.env.local.tmpl` | `docs/environment-setup.md` | — | `2` | `0` | `0` |
| `239.010-T` | `start.ps1` | `start.sh` | `internal/startupscript/startup_temp_reroute_test.go` | `3` | `0` | `0` |
| `239.011-T` | `templates/skills/plan-harden/SKILL.md.tmpl` | `.github/skills/plan-harden/SKILL.md` | `.gsd/harness-manifest.yaml` | `3` | `0` | `0` |
| **Total** | — | — | — | **25 files** | **0 overlaps (25 unique)** | **0 overlaps** |

---

## 4. Plan Hardening (`P-006`)

### 4.1 Risk Triggers, Protected Invariants & Consulted Learnings

- **Hardening required**: `yes` (`plan_hardening_status: hardened`).
- **Risk triggers**:
  1. Concurrency and OS-handle lifecycle mutations in `internal/ops/exec.go` (`boundedBuffer`), `internal/ops/reviewlock_windows.go` (`acquireOSLockFile`), `internal/ops/caswrite.go` (`acquireSharedFileLock`), and `internal/gates/line_endings.go` (`EvaluateLineEndingPreflightContext`);
  2. Security/containment boundary hardening in `scripts/convert-to-gsd.ps1` (`Fetch-GitHubReleasePackage` `SHA256SUMS` & `.gsd/runtime/tmp` staging), `internal/verifyworkspace/skillrefs.go` (`os.OpenRoot` + `Lstat`), and startup scripts/templates (`AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES`);
  3. Cross-surface template/installed-mirror/manifest checksum coupling (`start.ps1`, `start.sh`, `.github/skills/plan-harden/SKILL.md`, `.gsd/harness-manifest.yaml`) alongside two dirty foreign working-tree files on `main` (`.gsd/carry-forward.yaml`, `.mcp.json`).
- **Instructions & compound learnings consulted**:
  - `.github/instructions/strict-safety.instructions.md`
  - `.github/instructions/go.instructions.md`
  - `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md`
  - `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md`
  - `docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md`
  - `docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md`

### 4.2 Failure-Mode & Guardrail Hardening Matrix

| Unit | Failure Mode / Attack Vector | Hardened Mitigation |
|---|---|---|
| `U1` (`239.001-T`) | Holding `b.mu` while invoking `b.cancel()` risks lock-order inversion; returning `b.buf.Bytes()` aliases internal slice memory across late `WaitDelay` `Write` calls. | Unlock `b.mu` before calling `b.cancel()`, and return a defensive slice copy from `Bytes()` (`nil` when empty). |
| `U2` (`239.002-T`) | Truncated/empty/duplicate-key `SHA256SUMS` or `.TrimStart('*', './')` runtime crash; unvalidated REST `tag_name`; pre-creating `.gsd` in Step 0 bypassing Step 1 `git mv .autoharness .gsd`; live network/repo writes in RED. | Isolated `t.TempDir()` RED fixture with mocked `gh`/`Invoke-RestMethod`/`Invoke-WebRequest`; strict `SHA256SUMS` line regex + duplicate-key refusal; `$ReleaseRepo` & REST `$resolvedTag` regex validation; Step 1 `.autoharness -> .gsd` (with reparse rejection) executed before `.gsd/runtime/tmp` creation; `try/finally` cleanup. |
| `U3` (`239.003-T`) | Symlink or Windows directory junction under `templates/skills`, `.github/skills`, or `.github/agents` fools `os.Stat` / `WalkDir`, or unclosed `*os.Root` directory handles block Windows `t.TempDir()` cleanup. | Traverse from `os.OpenRoot(workspacePath)` closing every intermediate `*os.Root` handle, verify `ops.InspectRegularSingleLinkFile`, check `backlogroot.IsSymlinkOrReparsePoint` across all skill/agent dirs, and skip benign regular `.keep` files in `installedSkillSet`. |
| `U4` (`239.004-T`) | Double `release()` touches a closed Windows `HANDLE` or unlinks a reused Linux inode (`reviewlock_unix.go`); directory ACL `errorAccessDenied` misreports `ErrRecordingActive` or case-sensitive sibling masks ACL denial. | Wrap `release` in `sync.Once` in both `reviewlock_windows.go` and `reviewlock_unix.go`, check `os.SameFile(fdStat, pathStat)` before `os.Remove`, and distinguish parent-dir ACL / absent-leaf `errorAccessDenied` from delete-pending/existing leaves with case-sensitive safety. |
| `U5` (`239.005-T`) | `OpenFile(O_CREATE, O_EXCL)` exposes `0`-byte lock metadata; crash between `os.Link` and `Remove(stage)` leaves `nlink=2`; `syncDirDurable` breaks `syncParentDir` `calls == 2` tests; POSIX holder unlink drops open `fd` `st.Nlink` to `0`. | Serialize under `.recover` (`sync.Once`-wrapped), reap dead-PID `.stage.*` links under `.recover`, verify `sf.Stat()` `os.SameFile` and roll back `lockLeaf` on post-link failure, tolerate concurrent POSIX unlink (`st.Nlink == 0`), and omit `syncDirDurable` on lock files. |
| `U6` & `U7` (`239.006-T`, `239.007-T`) | Unrecovered `panic(...)` RED stubs abort `go test ./...` (`P-004`); worker early exit deadlocks `jobs <- i`; single `%v` loses `ErrVacuousTestRunRefused` in `errors.Is`. | Use non-panicking Go RED stubs, check `ctx.Err()` at entry and pre-fanout, guard `jobs <- i` with `select { case <-ctx.Done(): ... }`, and wrap with `%w: %w` in `validateNonVacuousVerificationOutput`. |
| `U8`–`U10` (`239.008-T`..`239.010-T`) | Re-evaluating `dirname "${BASH_SOURCE[0]}"` after `cd "$script_dir"` fails out-of-directory `start.sh` invocations; PowerShell `GetFullPath` throws on `<` or `>`; Windows 8.3 `%TEMP%` (`RUNNER~1`) bypasses `GIT_CEILING_DIRECTORIES`. | Validate workspace root & `cd -P` once at script entry before `.env.local`, wrap `GetFullPath` in `try/catch`, verify non-reparse segments before & after `New-Item`, and append Windows long-path ceiling resolution while keeping `$env:TEMP` lexically relative to `$PSScriptRoot`. |
| `U11` (`239.011-T`) | `U11` running before `U2`/`U3`/`U5`/`U7`, template/mirror heading mismatch (`##` vs `#`), or live foreign `.mcp.json` failing `TestWorkspaceMCPLocalExecutables` / `PAR-01`. | Make `U11` depend on `U2`, `U3`, `U5`, `U7`, `U9`, and `U10`, align `# Plan Hardening` heading, refresh all 3 manifest checksums, and verify full suite + `PAR-01` via the Section 1.1 `.gsd/runtime/tmp` snapshot without touching live foreign files. |

### 4.3 Strict-Safety `ProposedAction` Classification

All actions below conform strictly to `.github/instructions/strict-safety.instructions.md` (`ActionRisk` in `low`, `moderate`, `high`, `destructive`; `ActionResult` in `planned`, `approved`, `blocked`, `applied`, `rolled-back`, `abandoned`; complete `ProposedAction` `summary`, `targets`, `change_kind`, `rollback`, and `approval_required` fields):

| ProposedAction (`summary`) | `targets` | `change_kind` | `ActionRisk` | `approval_required` | `ActionResult` | `rollback` |
|---|---|---|---|---|---|---|
| Reconcile `245-S` P-021 stash entries, author deliberation/plan/review artifacts, harvest `239-F` and `239.001-T`..`239.011-T`, assemble `246-S`, archive 5 consumed stash entries, and publish staged artifacts via Orchestrator Step 1.5c (`chore/stage-246-S` PR + `P-014`/`P-018` + `P-009` `--merge` commit, preserving dirty foreign files) | `.backlogit/stash.jsonl`, `.backlogit/archive/stash.jsonl`, `.backlogit/queue/239*`, `.backlogit/queue/246-S.md`, `docs/decisions/*`, `docs/plans/*`, `docs/reviews/*`, `docs/memory/2026-11-20/*` | `local edit` (Stage planning & backlog lifecycle published via `chore/stage-246-S` PR) | `low` | `no` (`DARK_MODE_ACTIVE` `P-017` with `merge_approval_pre_authorized: true`; non-destructive stash archive) | `planned` | `git revert -m 1` PR of the `chore/stage-246-S` merge commit; foreign `.gsd/carry-forward.yaml` and `.mcp.json` untouched |
| Harden `internal/ops`, `internal/gates`, `internal/verifyworkspace`, and `scripts/convert-to-gsd.ps1` concurrency, lock, and workspace-containment primitives (`239.001-T`..`239.007-T`) | `internal/ops/exec*.go`, `internal/ops/reviewlock_*.go`, `internal/ops/caswrite*.go`, `internal/ops/verifyrunner*.go`, `internal/gates/line_endings*.go`, `internal/verifyworkspace/skillrefs*.go`, `scripts/convert-to-gsd.ps1`, `internal/startupscript/convert_to_gsd_test.go` | `local edit` (security & concurrency hardening on isolated `feat/246-s` branch) | `high` | `no` (pre-authorized under `DARK_MODE_ACTIVE` `P-017` within frozen task file budgets; gated by TDD RED/GREEN, local review, CI, and `P-018` Copilot review) | `planned` | Per-task `git revert` on feature branch or `git revert -m 1` of the feature merge commit |
| Reroute startup scripts/templates through workspace-contained `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES`, align `plan-harden` Strict-Safety guidance, and refresh `.gsd/harness-manifest.yaml` checksums (`239.008-T`..`239.011-T`) | `templates/scripts/start.{ps1,sh}.tmpl`, `templates/scripts/.env.local.tmpl`, `start.ps1`, `start.sh`, `docs/environment-setup.md`, `internal/startupscript/startup_temp_reroute_test.go`, `templates/skills/plan-harden/SKILL.md.tmpl`, `.github/skills/plan-harden/SKILL.md`, `.gsd/harness-manifest.yaml` | `config change` (startup environment, template/mirror parity, and manifest checksums) | `moderate` | `no` (pre-authorized under `DARK_MODE_ACTIVE` `P-017`; verified by `gsd verify-workspace` and `PAR-01`) | `planned` | Per-task `git revert` and manifest checksum re-computation via `gsd verify-workspace` |
| Post-merge named-shipment cascade closure of `246-S` / `239-F` (`gsd shipment cascade-close`) | `.backlogit/queue/246-S.md`, `.backlogit/queue/239*`, `.backlogit/archive/*`, `docs/closure/*` | `deletion` / terminal archive move (`cascade-close`) | `destructive` | `yes` (explicit per-closure operator confirmation required by `strict-safety` Rule 2 and `shipment-reconcile`, never pre-authorized by `merge_approval_pre_authorized`) | `planned` | Pre-close snapshot & journal recovery via `gsd shipment cascade-close` / `git revert -m 1` on closure PR |

### 4.4 Review-Gate Capability Risks, Runtime Verification & Operational Closure Detail

- **Review-Gate Capability & Markers (`P-012` / `plan-review`)**:
  - `plan-review` MUST dispatch the 4 required specialist personas (`Architecture Strategist`, `Scope Boundary Auditor`, `Constitution Reviewer`, `Security Lens Reviewer`) PLUS `rubber-duck` (`dispatch_mode: multi-agent`), record the result atomically in-place via `.\.bin\gsd.exe op review record-result --in-place` (`docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md`), and emit literal `dispatch_mode:` and `decision:` markers. Any persona tool unavailability must be declared explicitly as `single-agent-declared-degradation` or `same-model-declared-degradation` before harvest (`P-012`).
- **Runtime Verification & Prechecks (for `Ship` at Step 4/5)**:
  - Environment prechecks: verify `.gsd/carry-forward.yaml` and `.mcp.json` remain untouched in `ForeignPaths`; set `GOTMPDIR`, `TEMP`, `TMP`, and `GOCACHE` inside workspace containment during `go test`/`go build`/`go vet`; run full unfiltered `go test -count=1 ./...` and `gsd gate pre-review` against the Section 1.1 `.gsd/runtime/tmp/verify-snapshot-246-S` snapshot containing committed `main:.mcp.json` and `main:.gsd/carry-forward.yaml` (without mutating the live foreign files).
  - Required runtime probes: `go run ./cmd/gsd --help`, `.\.bin\gsd.exe version --no-update-check`, `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations), `.\.bin\gsd.exe gate pre-review --base main --json` (`0` findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01` in clean-foreign snapshot), and `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers).
- **Operational Closure, Monitoring & Rollback**:
  - **Owner / validation window**: repository operator; observe `246-S` merge, runtime verification report, and the first subsequent `start.ps1`/`start.sh`, `verify-workspace`, and `gsd gate check` runs.
  - **Healthy signals**: `0` data races in `internal/ops`, `0` blockers in `verify-workspace`, `0` CRLF/BOM/missing-EOF violations in `gsd gate line-endings`, and clean in-repo `.gsd/runtime/tmp` directory creation on startup.
  - **Rollback triggers & procedure**: any startup regression in `start.ps1`/`start.sh`, unexpected lock contention failure, or manifest checksum mismatch triggers an operator-approved `git revert -m 1` PR against the `246-S` merge commit.
  - **Unresolved operator decisions blocking execution**: None (`0` open blockers).

### 4.5 Constitution Check

| Principle | Status | Verification Summary |
|---|---|---|
| Principle I (Go 1.22+ Idioms & Explicit Errors) | **PASS** | Exported `ErrVacuousTestRunRefused` wrapped with `%w: %w`; GoDoc comments on exported symbols; zero unrecovered `panic(...)` in production or RED stubs. |
| Principle II (TDD Red-Before-Green & P-004) | **PASS** | Units `U1`–`U7` declare `harness-surface:harness-architect` with non-panicking `P-004` Go RED stubs (and isolated `t.TempDir()` fixture in `U2`); `U8`–`U11` declare `harness-surface:none`. |
| Principle III & IV (Workspace Isolation & Containment) | **PASS** | Handle-closed `os.OpenRoot` + `InspectRegularSingleLinkFile` in `skillrefs.go` (`U3`), strict `SHA256SUMS`/tag validation + `.gsd/runtime/tmp` in `convert-to-gsd.ps1` (`U2`), and script-entry root check + `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` in `start.{ps1,sh}` (`U8`–`U10`). |
| Principle VI (Stdlib-First Minimal Footprint) | **PASS** | Zero external Go module changes (`go.mod` / `go.sum` untouched). |
| Principle VIII, X & XI (2-Hour Rule & Merge-Only) | **PASS** | 11 tasks (`10` `size: S`, `1` `size: XS`), `<= 3` files per task, `25` unique files, `0` inter-task overlaps; `P-009`/`P-017` merge-commit-only publication. |

---

## 5. Verification & Acceptance Harness

1. **Per-Unit Targeted Verification (executed by `Ship`, isolated from live foreign `.mcp.json`)**:
   - `239.001-T`: `go test -count=1 ./internal/ops/...` and `go test -race -count=1 ./internal/ops -run TestBoundedBuffer`
   - `239.002-T`: `go test -count=1 ./internal/startupscript -run TestConvertToGSDReleaseChecksumAndTempContainment`
   - `239.003-T`: `go test -count=1 ./internal/verifyworkspace/...`
   - `239.004-T`: `go test -count=1 ./internal/ops/...`, `GOOS=linux go build ./internal/ops/...`, and `GOOS=linux go vet ./internal/ops/...`
   - `239.005-T`: `go test -count=1 ./internal/ops/...`, `GOOS=linux go build ./internal/ops/...`, and `GOOS=linux go vet ./internal/ops/...`
   - `239.006-T`: `go test -count=1 ./internal/ops/...` and `GOOS=linux go vet ./internal/ops/...`
   - `239.007-T`: `go test -count=1 ./internal/gates/...`
   - `239.008-T`: `go test -count=1 ./internal/startupscript -run "TestClassifyStartupScriptAndMigration|TestPrePushHooksAndTemplatesEnforceInRepoTempAndGitCeilingContainment"` and `go test -count=1 ./internal/verifyworkspace/...`
   - `239.009-T`: `markdownlint --config .markdownlint.json docs/environment-setup.md` and `go test -count=1 ./internal/deploy/...`
   - `239.010-T`: `go test -count=1 ./internal/startupscript -run "TestStartupScriptsAndTemplatesEnforceAgentTempDirAndGitCeilingContainment|TestWorkspaceStartupLocalSidecars|TestClassifyStartupScriptAndMigration"`
   - `239.011-T`: `.\.bin\gsd.exe verify-workspace --workspace . --json`, `go test -count=1 ./internal/verifyworkspace/... ./internal/gates/...`, plus clean-foreign snapshot `go test -count=1 ./...` and `.\.bin\gsd.exe gate pre-review` (`0` findings)
2. **Shipment-Level Pre-PR Gates (executed by `Ship`)**:
   - `go build ./...` and `go vet ./...` (Windows and `GOOS=linux`)
   - `golangci-lint run` (Windows and `GOOS=linux`, `0` issues)
   - `go test -count=1 ./...` (verified both in worktree for non-`.mcp.json` packages and in complete unfiltered mode including `TestWorkspaceMCPLocalExecutables` against `.gsd/runtime/tmp/verify-snapshot-246-S` with committed `main:.mcp.json` & `main:.gsd/carry-forward.yaml`)
   - `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations)
   - `.\.bin\gsd.exe gate pre-review --base main --json` (`0` findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01`)
   - `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers)
   - `scripts/markdownlint-changed.ps1` (`0` issues)

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md`.
