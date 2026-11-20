---
title: "Option 1 (Wave 1 / Track A) Deliberation: Post-245-S Stabilization (D8F3F295, FFB9DD27, A5D46E9E, 7F8514CC) and Startup-Script In-Repo Temp Containment Completion (A34432A2)"
description: "Stage deliberation for Feature 239-F / Shipment 246-S (wired with blocks dependency on 245-S): reconciling P-021 C5/C6 deferred expansions from 245-S, synchronizing boundedBuffer in internal/ops/exec.go (D8F3F295), hardening Fetch-GitHubReleasePackage SHA256SUMS fail-closed validation and workspace-contained temp staging in scripts/convert-to-gsd.ps1 (FFB9DD27), completing startup-script and template AGENT_TEMP_DIR and GIT_CEILING_DIRECTORIES containment across start.ps1, start.sh, templates/scripts/start.{ps1,sh}.tmpl, templates/scripts/.env.local.tmpl, docs/environment-setup.md, and startup_temp_reroute_test.go so A34432A2 is 100% consumed, aligning plan-harden Strict-Safety ActionRisk/ProposedAction/ActionResult contracts (A5D46E9E), and consolidating post-review P2/P3 hardening across skillrefs.go, reviewlock_windows.go, caswrite.go, verifyrunner.go, and line_endings.go (7F8514CC) with zero file overlap."
topic: "How should gsd stage Wave 1 (Track A: Feature 239-F / Shipment 246-S) uniting the four 245-S P-021 deferred scope expansions (D8F3F295, FFB9DD27, A5D46E9E, 7F8514CC) and the remaining startup-script AGENT_TEMP_DIR containment slice (A34432A2) into width-isolated tasks (<=3 files per task, zero inter-task overlap, zero dirty-foreign-file overlap)?"
depth: "standard"
decision_status: "decided"
promoted_to: "plan"
doc_type: decision
date: "2026-11-20"
source_stash:
  - "D8F3F295"
  - "FFB9DD27"
  - "A34432A2"
  - "A5D46E9E"
  - "7F8514CC"
linked_artifacts:
  - "docs/closure/245-S-238-F-post-merge-closure.md"
  - "docs/closure/2026-11-17-245-S-runtime-verification.md"
  - "docs/decisions/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-deliberation.md"
  - "docs/plans/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan.md"
  - "docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md"
tags:
  - "d8f3f295"
  - "ffb9dd27"
  - "a34432a2"
  - "a5d46e9e"
  - "7f8514cc"
  - "p-021"
  - "p-017"
  - "agent-temp-dir"
  - "workspace-containment"
  - "ops-hardening"
---

# Option 1 (Wave 1 / Track A) Deliberation: Post-`245-S` Stabilization (`D8F3F295`, `FFB9DD27`, `A5D46E9E`, `7F8514CC`) and Startup-Script In-Repo Temp Containment Completion (`A34432A2`)

## 1. Context, `grill-me` Intent Crystallization & P-021 Intake Audit

With Shipment `245-S` (`238-F`) merged in PR #110 (`b8d0de1c858ddffab6d8fd0f8fe52961eb38e992`, `last_code_affecting_head` and reviewed feature head `dcaed6aa4b80b66cfa830bf52c4210afd7937096`), verified in `docs/closure/2026-11-17-245-S-runtime-verification.md` (`verdict: PASS`), closed in `docs/closure/245-S-238-F-post-merge-closure.md` (`closure_status: READY`, `compaction_status: done`, `conditions: []`), and archived as `shipped`, the dark-factory pipeline (`DARK_MODE_ACTIVE`, `P-017`) stages **Wave 1 (`Track A`: `Feature 239-F` / `Shipment 246-S`, wired with an explicit `blocks` dependency on `245-S`)**. Wave 2 (`Track B`) stash items `EF9402A4` and `B2E20BBF` remain untouched and active in `.backlogit/stash.jsonl` for the subsequent staging pass after `246-S` merges.

### 1.1 `grill-me` Dark-Factory Intent Crystallization (`P-017`)

```yaml
GRILL_ME_INTENT_CRYSTALLIZED:
  mode: dark_factory_assumed
  scope:
    feature_id: "239-F"
    shipment_id: "246-S"
    predecessor_shipment: "245-S"
    wave1_stash_ids: ["FFB9DD27", "D8F3F295", "A34432A2", "A5D46E9E", "7F8514CC"]
    wave2_untouched_stash_ids: ["EF9402A4", "B2E20BBF"]
    foreign_dirty_paths_excluded: [".gsd/carry-forward.yaml", ".mcp.json"]
  grounded_assumptions:
    - "[ASSUMED] All five Wave 1 items (including 100% of remaining A34432A2 startup-script AGENT_TEMP_DIR scope; CHANGELOG.md is generated at tagged release cuts) fit cleanly into 11 width-isolated tasks (239.001-T..239.011-T, <=3 files per task, 25 unique files, 0 inter-task overlaps) so A34432A2 is archived alongside FFB9DD27, D8F3F295, A5D46E9E, and 7F8514CC in Step 5.6."
    - "[ASSUMED] Startup scripts (start.ps1, start.sh, start.ps1.tmpl, start.sh.tmpl) validate the workspace root and resolve physical script_dir at script entry before cd and .env.local loading without requiring git on PATH, preserving non-Git workspace test compatibility (TestWorkspaceStartupLocalSidecars) and out-of-directory invocation."
    - "[ASSUMED] .gsd/harness-manifest.yaml checksum updates for start.ps1, start.sh, and .github/skills/plan-harden/SKILL.md are isolated into the terminal task (239.011-T, depending on 239.002-T, 239.003-T, 239.005-T, 239.007-T, 239.009-T, and 239.010-T) to preserve strict zero inter-task file overlap."
  objective_acceptance_checks:
    - "go test -count=1 ./internal/ops/... ./internal/gates/... ./internal/verifyworkspace/... ./internal/startupscript/... ./internal/detectors/..."
    - ".\\.bin\\gsd.exe harness resolve --workspace . --shipment 246-S --json returns state=HARNESS_READY, exit_code=0"
    - ".\\.bin\\gsd.exe gate line-endings --json reports 0 violations across all staged artifacts"
```

### 1.2 P-021 C5/C6 Deferred-Expansion Triage Audit (Obligations A & B)

Four of the five Wave 1 stash entries (`FFB9DD27`, `D8F3F295`, `A5D46E9E`, `7F8514CC`) carry the literal `DEFERRED SCOPE EXPANSION` precedence marker, forcing this Step 2 deliberation route (`P-021 C6`) prior to planning and harvest:

1. **Obligation (A) — Unconditional Duplicate Scan (`CLEAN DUPLICATE SCAN`)**:
   - Stage scanned all `337` active records in `.backlogit/stash.jsonl` and all `198` archived records in `.backlogit/archive/stash.jsonl` (`535` total records prior to Wave 1 archival).
   - **Outcome**: **CLEAN DUPLICATE SCAN** — zero co-extensive duplicate entries exist for `FFB9DD27`, `D8F3F295`, `A5D46E9E`, or `7F8514CC` (zero duplicate merges or duplicate archivals required).
   - **Transparent partial-overlap note**: Older multi-item composite entry `2B1DF5D6` (`225-S`, `2026-10-30`, outside Wave 1 scope) lists ~17 advisory `225-S` items (`holds.go`, `reader_test.go`, `LoadDAGFromDirectory`, `BuildZip`, `reviewconsumers`, etc.) including two sub-bullets touching `reviewlock_windows.go` `ERROR_ACCESS_DENIED` and `ExecFixedArgv` `WaitDelay` buffer reads. Because `2B1DF5D6` is a distinct multi-surface composite tracker outside the authorized Wave 1 scope with ~15 unrelated open items, it is NOT a duplicate of `D8F3F295` or `7F8514CC` and remains untouched in `.backlogit/stash.jsonl`.
2. **Obligation (B) — Mandatory Late-Identifier Reconciliation (`RECONCILED`)**:
   - All four `245-S` entries (`FFB9DD27`, `D8F3F295`, `A5D46E9E`, `7F8514CC`) were captured pre-PR with `pr=N/A, thread=N/A`.
   - Stage recovered their late identifiers from Ship-owned closure and runtime-verification records `docs/closure/245-S-238-F-post-merge-closure.md` and `docs/closure/2026-11-17-245-S-runtime-verification.md` and updated all four entries in place via `backlogit stash edit`:
     * **Originating PR & commits**: `pr=#110`, merge commit `b8d0de1c858ddffab6d8fd0f8fe52961eb38e992`, `last_code_affecting_head` `dcaed6aa4b80b66cfa830bf52c4210afd7937096`, reviewed feature head `dcaed6aa4b80b66cfa830bf52c4210afd7937096`.
     * **Originating work & thread**: `FFB9DD27` (`task=238.005-T`, `feature=238-F`, `shipment=245-S`, `thread=N/A (captured during pre-PR local review)`); `D8F3F295` (`task=238.011-T`, `feature=238-F`, `shipment=245-S`, `thread=N/A (captured during pre-PR local review)`); `A5D46E9E` (`task=238.006-T`, `feature=238-F`, `shipment=245-S`, `thread=N/A (captured during pre-PR local review)`); `7F8514CC` (`task=238.003-T`, `feature=238-F`, `shipment=245-S`, `thread=N/A (captured during pre-PR local review)`).
     * **Disposition**: `DISCOVERY-STATUS: RECONCILED`, promoted to `239-F` / `246-S`, and archived in Step 5.6 upon shipment assembly.

---

## 2. Grounded Codebase Findings & Design Decisions (`D1`–`D7`)

### `D1` (`D8F3F295`) — Mutex-Synchronized `boundedBuffer` in `internal/ops/exec.go`

* **Problem**: In `internal/ops/exec.go` (lines 134–180), `ExecFixedArgv` configures `cmd.WaitDelay = 5 * time.Second` and attaches unsynchronized `*boundedBuffer` instances to `cmd.Stdout` and `cmd.Stderr`. When `cmd.WaitDelay` expires because a descendant still holds the stdout/stderr pipe open, `cmd.Run()` returns `exec.ErrWaitDelay` while `os/exec`'s background `io.Copy` goroutines can still call `(*boundedBuffer).Write(p)`. Reading `out.buf.Bytes()` and `errb.buf.Bytes()` at line 145 therefore races with concurrent `Write` calls under the Go memory model and returns an aliased slice into `bytes.Buffer`'s internal backing array.
* **Options Evaluated**:
  1. *Option 1A (Chosen)*: Add `mu sync.Mutex` directly to `boundedBuffer` in `internal/ops/exec.go` (retaining existing `overflow *atomic.Bool` without unused fields/methods), adding synchronized `Bytes() []byte` (returning `nil` when empty, else a defensive copy `append([]byte(nil), b.buf.Bytes()...)`), releasing `b.mu` before invoking `b.cancel()` when `overflow` transitions from `false` to `true`, and updating `ExecFixedArgv` line 145 to call `out.Bytes()` and `errb.Bytes()`.
  2. *Option 1B*: Export and share `syncBoundedBuffer` from `verifyrunner.go`. Rejected because keeping `boundedBuffer` self-contained inside `exec.go` avoids cross-file coupling between `239.001-T` (`exec.go`) and `239.006-T` (`verifyrunner.go`), preserving zero file overlap.
* **Chosen Direction**: **Option 1A** (`239.001-T`: `internal/ops/exec.go`, `internal/ops/exec_test.go`).

### `D2` (`FFB9DD27`) — Fail-Closed `SHA256SUMS` Key Presence & Contained `.gsd/runtime/tmp` Staging in `scripts/convert-to-gsd.ps1`

* **Problem**:
  1. In `scripts/convert-to-gsd.ps1` (`Fetch-GitHubReleasePackage`, lines 394–413), `.TrimStart('*', './')` at line 401 throws a `.NET` `System.Char` conversion error on every non-empty `SHA256SUMS`, `[System.IO.Path]::GetFileName` strips directory traversal prefixes, duplicate keys overwrite earlier digests, REST `$relInfo.tag_name` is unvalidated, and `ContainsKey` checks fail open when expected asset keys are omitted!
  2. Lines 449 (`$ghDownloadDir = Join-Path $scriptRepoRoot ".bin\tmp\gh-release-$PID"`) and 663 (`$tmpBuildDir = Join-Path $scriptRepoRoot '.bin\tmp'`) stage temporary release downloads and built zip bundles inside `$scriptRepoRoot/.bin/tmp` rather than inside `$workspaceRoot`, Step 0 runs before Step 1 (which would bypass atomic `git mv .autoharness .gsd` if `.gsd/runtime/tmp` were created first), and cleanup at lines 1313–1318 is not wrapped in `try / finally`.
* **Chosen Direction (`239.002-T`: `scripts/convert-to-gsd.ps1`, `internal/startupscript/convert_to_gsd_test.go`)**:
  1. Validate `$DownloadDir` at the very top of `Fetch-GitHubReleasePackage` via `Assert-WorkspaceContainedPath`, and validate `$ReleaseRepo` and `$resolvedTag` (`^v?\d+\.\d+\.\d+$`) on both `gh` and `Invoke-RestMethod` paths.
  2. Replace lines 394–413 with a strict per-line regex (`^([0-9a-fA-F]{64})\s+\*?(\./)?([A-Za-z0-9._-]+)$`), failing closed on malformed lines, path separators, `..`, duplicate keys, omitted `$binAssetName`/`$verZipName` keys, or digest mismatches, and removing `$DownloadDir` in `catch`.
  3. Run Step 1 (`.autoharness -> .gsd` rename/merge with `Test-IsReparsePoint` rejection on subdirectories) **before** creating `$workspaceRoot/.gsd/runtime/tmp/gh-release-$PID` so atomic `git mv .autoharness .gsd` is preserved, stage both `$ghDownloadDir` and `$tmpBuildDir` under `$workspaceRoot/.gsd/runtime/tmp`, wrap in `try / finally`, and test via an isolated `t.TempDir()` copy in `convert_to_gsd_test.go`.

### `D3` (`7F8514CC` Item 1) — `os.OpenRoot` + `Lstat` + `InspectRegularSingleLinkFile` Containment in `skillrefs.go`

* **Problem**: In `internal/verifyworkspace/skillrefs.go` (lines 51–176), `findTemplateSkill`, `installedSkillSet`, and `CoreTemplateSkillNames` call symlink-following `os.Stat`, and `CheckAgentSkillReferences` walks `.github/agents` without checking `.github`, `.github/agents`, or Windows directory junctions (`d.IsDir()`) for reparse points.
* **Chosen Direction (`239.003-T`: `internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`)**:
  - Implement `hasContainedRegularSkillFile(workspacePath, slashRel string) bool` using `os.OpenRoot(workspacePath)` with deterministic intermediate `*os.Root` handle closure (`if curRoot != wsRoot { _ = curRoot.Close() }`), `backlogroot.IsSymlinkOrReparsePoint`, and `ops.InspectRegularSingleLinkFile(f)`, and enforce reparse/symlink rejection across `findTemplateSkill`, `CoreTemplateSkillNames`, `installedSkillSet` (skipping benign regular `.keep` files), and `CheckAgentSkillReferences` (`ops.ReadContainedReviewFile`).

### `D4` (`7F8514CC` Item 2) — Cross-Platform Review Lock `release` (`sync.Once`/`os.SameFile`) & ACL `errorAccessDenied` Handling (`reviewlock_windows.go`, `reviewlock_unix.go`) + Crash-Safe Shared Lock Metadata (`caswrite.go`)

* **Problem**:
  1. `acquireOSLockFile` lacks `sync.Once` inside its returned `release` closure in both `reviewlock_windows.go` and `reviewlock_unix.go`, omits `os.SameFile(fdStat, pathStat)` before `os.Remove` on Windows, and misreports persistent directory ACL `errorAccessDenied` as `ErrRecordingActive`.
  2. `acquireSharedFileLock` (`caswrite.go`) creates a `0`-byte file at `lockPath` before writing JSON metadata, while an unguarded crash between `os.Link(stage, lock)` and `Remove(stage)` leaves `nlink == 2` on disk, and POSIX holder unlink during recovery drops open `fd` `st.Nlink` to `0`.
* **Chosen Direction (`239.004-T` with 3 files + `239.005-T` with 2 files)**:
  1. **`239.004-T` (`internal/ops/reviewlock_windows.go`, `internal/ops/reviewlock_unix.go`, `internal/ops/reviewlock_windows_test.go`)**: Wrap `release` in `sync.Once` on both Windows and Unix, verify `os.SameFile(fdStat, pathStat)` before `os.Remove` on Windows, and add case-sensitivity-safe `lockLeafPresentInParentDir(lockAbs)` so persistent directory ACL / absent-leaf `errorAccessDenied` fails closed while read-only and delete-pending leaves continue returning `ErrRecordingActive`.
  2. **`239.005-T` (`internal/ops/caswrite.go`, `internal/ops/caswrite_test.go`, depending on `239.004-T`)**: Serialize `acquireSharedFileLock` and `TryRecoverStaleSharedFileLock` under `sync.Once`-wrapped `.recover`, reap dead-PID `.stage.*` crash artifacts under `.recover` before `InspectRegularSingleLinkFile`, link synced `stageLeaf` to `cleanLockPath` via `os.Link` (with `sf.Stat()` `os.SameFile` check and rollback of `lockLeaf` if stage removal or verification fails, and zero `syncDirDurable` calls so `syncParentDir` test seams stay intact), and tolerate concurrent POSIX holder unlink (`st.Nlink == 0`).

### `D5` (`7F8514CC` Items 3 & 4) — Consolidate `ValidateNonVacuousTestRun` into `internal/ops` & Add Worker `ctx.Done()` Cancellation in `EvaluateLineEndingPreflight`

* **Problem**:
  1. `ValidateNonVacuousTestRun` in `internal/gates/line_endings.go` (lines 364–407) and `validateNonVacuousVerificationOutput` in `internal/ops/verifyrunner.go` (lines 674–724) duplicate the exact same regexes (`zeroTestsPattern` / `verifyZeroTestsRe`, `positiveTestsPattern` / `verifyPositiveTestsRe`), line scanning, and `go test -json` event parsing.
  2. In `internal/gates/line_endings.go` (`EvaluateLineEndingPreflight`, lines 142–264), neither the job-dispatch loop (`for i := range selected { jobs <- i }`) nor the 8 worker goroutines check `ctx.Done()` / `ctx.Err()`, so cancelling the context continues scanning every remaining file in `selected`.
* **Chosen Direction (split into `239.006-T` in `internal/ops` and `239.007-T` in `internal/gates` for strict package & width isolation)**:
  1. **`239.006-T` (`internal/ops/verifyrunner.go`, `internal/ops/verifyrunner_test.go`, depending on `239.001-T`)**:
     - Export `ErrVacuousTestRunRefused = errors.New("VACUOUS_TEST_RUN_REFUSED")` and `ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error` in `internal/ops/verifyrunner.go`, returning `fmt.Errorf("%w: no tests executed", ErrVacuousTestRunRefused)` (`"VACUOUS_TEST_RUN_REFUSED: no tests executed"`) when `exitCode == 0 && vacuous && !executed`.
     - Refactor `validateNonVacuousVerificationOutput` in `internal/ops/verifyrunner.go` to call `ValidateNonVacuousTestRun(stdout, stderr, exitCode)` (wrapping any error with `%w` on `ErrVerificationCommandVacuous`) followed by `RunVerificationCommand`'s empty-output check (`strings.TrimSpace(combined) == ""` when `exitCode == 0`), eliminating all duplicated regex and JSON-event parsing.
  2. **`239.007-T` (`internal/gates/line_endings.go`, `internal/gates/line_endings_test.go`, depending on `239.006-T`)**:
     - Add `EvaluateLineEndingPreflightContext(ctx context.Context, workspace string, paths []string) (LineEndingPreflightReport, error)` (called by `EvaluateLineEndingPreflight` with a `30 * time.Second` timeout context), update the job-dispatch loop to `select { case <-ctx.Done(): ... case jobs <- i: }` and each worker goroutine to check `if ctx.Err() != nil { return }` before reading `readPreflightCandidateFile`, and replace the duplicated body of `gates.ValidateNonVacuousTestRun` (and its duplicate regexes/json import if unused) with a thin delegation `return ops.ValidateNonVacuousTestRun(stdout, stderr, exitCode)` so `internal/gates/core.go` and external callers remain 100% source-compatible with zero touch to `core.go`.

### `D6` (`A34432A2` — 100% Consumption) — Startup-Script & Template `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` Containment

* **Problem**:
  - `245-S` (`238.007-T`..`238.008-T`) delivered in-repo `AGENT_TEMP_DIR` (`.gsd/runtime/tmp`) and `GIT_CEILING_DIRECTORIES` containment for `.githooks/pre-push.{ps1,sh}` and `templates/scripts/pre-push-quality-gates.{ps1,sh}.tmpl`, leaving the startup-script slice of `A34432A2` deferred:
    * `start.ps1` (lines 58–61) currently hardcodes `$env:TEMP = Join-Path $workspaceBinDirectory "tmp"` without reading `AGENT_TEMP_DIR`, without pre-creation symlink/reparse ancestor checks, and without setting `GIT_CEILING_DIRECTORIES`!
    * `start.sh`, `templates/scripts/start.ps1.tmpl`, and `templates/scripts/start.sh.tmpl` do NOT configure `AGENT_TEMP_DIR`, `TEMP`, `TMP`, `TMPDIR`, or `GIT_CEILING_DIRECTORIES` at all!
    * `templates/scripts/.env.local.tmpl` and `docs/environment-setup.md` do not document `AGENT_TEMP_DIR` / `GIT_CEILING_DIRECTORIES` startup containment, and `internal/startupscript/startup_temp_reroute_test.go` does not yet exist.
* **Critical Non-Git Workspace Compatibility Insight**:
  - Unlike `.githooks/pre-push.{ps1,sh}`, `start.ps1` and `start.sh` (and `start.{ps1,sh}.tmpl`) may be invoked in a freshly scaffolded workspace before `git init` or in an isolated test environment where `git` is not on `PATH` (for example `TestWorkspaceStartupLocalSidecars` in `internal/startupscript/start_ps1_test.go` sets `PATH` to a mock directory without `git.exe`!). Therefore, startup scripts MUST anchor `$RepoRoot` / `REPO_ROOT` directly from the script's own directory (`$PSScriptRoot` in PowerShell; `BASH_SOURCE[0]` + `cd -P` + `pwd -P` in Bash, using builtin `pwd -W 2>/dev/null` on Git for Windows / MSYS2 Bash to detect `[A-Za-z]:/*` for `CEILING_SEP=";"` without invoking `git`)!
  - Furthermore, `AGENT_TEMP_DIR` resolution MUST run **after** `.env.local` is loaded (so `.env.local` `AGENT_TEMP_DIR=...` overrides are honored when `AGENT_TEMP_DIR` is not already set in the process environment) and **before** sidecar syncs (`backlogit`, `engram`, `kbdb`) and `copilot` launch!
* **Chosen Direction (`239.008-T`, `239.009-T`, `239.010-T`, plus manifest refresh in `239.011-T`)**:
  - **`239.008-T` (`templates/scripts/start.ps1.tmpl`, `templates/scripts/start.sh.tmpl`)**: Add the complete `AGENT_TEMP_DIR` (`<repo_root>/.gsd/runtime/tmp` default, override canonicalization & unsafe/external/delimiter/`.git`/glob/newline fallback, pre-creation symlink/reparse ancestor check failing closed `exit 1` before `New-Item`/`mkdir -p`, physical path verification, `AGENT_TEMP_DIR`/`TEMP`/`TMP`/`TMPDIR` export, and platform-correct `GIT_CEILING_DIRECTORIES` append) immediately after the `.env.local` loader block in both templates.
  - **`239.009-T` (`templates/scripts/.env.local.tmpl`, `docs/environment-setup.md`)**: Add commented `# AGENT_TEMP_DIR=.gsd/runtime/tmp` override guidance to `templates/scripts/.env.local.tmpl` (preserving existing placeholders unchanged) and document workspace-contained `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` startup and pre-push behavior in `docs/environment-setup.md`.
  - **`239.010-T` (`start.ps1`, `start.sh`, `internal/startupscript/startup_temp_reroute_test.go`)**: Update `start.ps1` (replacing the hardcoded `.bin\tmp` lines 58–61 while preserving `.bin` `PATH`, `BUN_*`, and local binary/MCP runtime checks so `TestWorkspaceStartupLocalSidecars` remains 100% green) and `start.sh` to match `start.ps1.tmpl` / `start.sh.tmpl`'s `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` containment block, and add comprehensive behavioral + contract tests in `internal/startupscript/startup_temp_reroute_test.go` covering `start.ps1`, `start.sh`, `start.ps1.tmpl`, and `start.sh.tmpl` across absent `AGENT_TEMP_DIR` (under `set -euo pipefail`), `.env.local` override loading, relative override canonicalization, unsafe/external/newline/glob/delimiter/`.git` fallback, pre-creation `.gsd`/`.gsd/runtime` symlink/reparse fail-closed rejection (`exit 1` without touching external targets), and child `git rev-parse --git-dir` ceiling isolation.
  - **100% Consumption Confirmation**: With `245-S` (`238.007-T`..`238.008-T`) + `246-S` (`239.008-T`..`239.011-T`), **100% of `A34432A2` is delivered** (`CHANGELOG.md` noted in `A34432A2`'s original `194-S` header was already omitted in the `2026-11-16` Wave 3B triage list because `CHANGELOG.md` entries are generated at tagged release cuts); `A34432A2` is archived in Step 5.6!

### `D7` (`A5D46E9E` + Shared Manifest Isolation) — Strict-Safety `ActionRisk` / `ProposedAction` / `ActionResult` Contract in `plan-harden` & Terminal `.gsd/harness-manifest.yaml` Checksum Sync

* **Problem**: During `245-S`, Section 4.3 of the Stage plan used `ActionRisk: safe` (not in `.github/instructions/strict-safety.instructions.md`'s closed enum `low`, `moderate`, `high`, `destructive`) and omitted explicit `ActionResult` and complete `ProposedAction` (`summary`, `targets`, `change_kind`, `rollback`, `approval_required`) columns because `templates/skills/plan-harden/SKILL.md.tmpl` and `.github/skills/plan-harden/SKILL.md` name `ProposedAction` / `ActionRisk` / `ActionResult` without listing the closed enum values or required fields. In addition, `templates/skills/plan-harden/SKILL.md.tmpl` line 6 currently starts with `## Plan Hardening` instead of `# Plan Hardening`. Meanwhile, both `239.010-T` (`start.ps1`, `start.sh`) and `A5D46E9E` (`.github/skills/plan-harden/SKILL.md`) require updating artifact SHA-256 checksums in `.gsd/harness-manifest.yaml`.
* **Chosen Direction (`239.011-T`: `templates/skills/plan-harden/SKILL.md.tmpl`, `.github/skills/plan-harden/SKILL.md`, `.gsd/harness-manifest.yaml`, depending on `239.002-T`, `239.003-T`, `239.005-T`, `239.007-T`, `239.009-T`, and `239.010-T`)**:
  - Align `templates/skills/plan-harden/SKILL.md.tmpl` (`# Plan Hardening` top-level heading + Phase 3/Phase 4 Strict-Safety contract) and `.github/skills/plan-harden/SKILL.md` so rendered template output matches the installed mirror byte-for-byte, explicitly specifying the closed 4-value `ActionRisk` enum (`low`, `moderate`, `high`, `destructive`), all 5 `ProposedAction` fields (`summary`, `targets`, `change_kind`, `rollback`, `approval_required`), the closed 6-value `ActionResult` enum (`planned`, `approved`, `blocked`, `applied`, `rolled-back`, `abandoned`), and `DOC-01`-safe Markdown table formatting (no unescaped pipes inside inline code spans).
  - Refresh the canonical LF SHA-256 checksums in `.gsd/harness-manifest.yaml` for `start.ps1`, `start.sh`, and `.github/skills/plan-harden/SKILL.md` in this single terminal task (`239.011-T`), guaranteeing **zero inter-task file overlap across all 11 tasks**!

---

## 3. Summary of Chosen Decomposition & Stash Disposition

- **Feature / Shipment**: `239-F` / `246-S` (`blocks` dependency wired onto shipped `245-S`; `245-S` closure `docs/closure/245-S-238-F-post-merge-closure.md` verified `closure_status: READY`, `conditions: []` — zero open predecessor conditions).
- **Tasks**: `239.001-T`..`239.011-T` (`11` tasks, max `3` files per task, `25` unique files, `0` inter-task overlaps, `0` overlaps with dirty foreign files `.gsd/carry-forward.yaml` and `.mcp.json` or `references/*`).
- **Stash Archival in Step 5.6**: Archive all 5 fully-consumed Wave 1 stash entries (`FFB9DD27`, `D8F3F295`, `A34432A2`, `A5D46E9E`, `7F8514CC`); leave Wave 2 Track B entries (`EF9402A4`, `B2E20BBF`) untouched and active in `.backlogit/stash.jsonl`.
