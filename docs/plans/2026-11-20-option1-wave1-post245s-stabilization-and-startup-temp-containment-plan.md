---
title: "Option 1 (Wave 1 / Track A) Implementation Plan: Post-245-S Stabilization (D8F3F295, FFB9DD27, A5D46E9E, 7F8514CC) and Startup-Script In-Repo Temp Containment Completion (A34432A2)"
description: "Hardened implementation plan for Feature 239-F / Shipment 246-S (wired with blocks dependency on 245-S) delivering Wave 1 (Track A): synchronizing boundedBuffer in internal/ops/exec.go (D8F3F295), hardening Fetch-GitHubReleasePackage SHA256SUMS fail-closed key/line/duplicate validation and workspace-contained .gsd/runtime/tmp staging in scripts/convert-to-gsd.ps1 (FFB9DD27), enforcing os.OpenRoot + Lstat + InspectRegularSingleLinkFile containment in skillrefs.go (7F8514CC), hardening review lock release sync.Once/os.SameFile across Windows and Unix plus directory ACL errorAccessDenied fail-closed handling and crash-safe single-link CAS lock metadata publication (7F8514CC), consolidating ValidateNonVacuousTestRun into internal/ops and adding worker ctx.Done cancellation to EvaluateLineEndingPreflight (7F8514CC), completing startup-script and template AGENT_TEMP_DIR and GIT_CEILING_DIRECTORIES containment across start.ps1, start.sh, templates/scripts/start.{ps1,sh}.tmpl, templates/scripts/.env.local.tmpl, docs/environment-setup.md, and startup_temp_reroute_test.go so A34432A2 is 100% consumed, aligning plan-harden Strict-Safety ActionRisk/ProposedAction/ActionResult contracts (A5D46E9E), and refreshing .gsd/harness-manifest.yaml checksums across 11 width-isolated tasks (<=3 files per task, 25 unique files, zero inter-task overlap)."
doc_type: guide
source: docs/plans/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan.md
date: "2026-11-20"
plan_id: "option1-wave1-post245s-stabilization-and-startup-temp-containment"
artifact_version: 3
revision: 3
plan_revision: 3
plan_review_cycles: 3
status: "approved"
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
  - "revised to revision 3 addressing pre-PR Evidence Consistency Reviewer + rubber-duck + Architecture Strategist findings: (1) updated frontmatter (revision: 3, plan_review_cycles: 3, status: approved), exact HEAD line citations across exec.go (137, 155-177), convert-to-gsd.ps1 (281-420, 386-405 vs preserved 407-419, 438, 671, 1311-1316), reviewlock_unix.go (77-84), reviewlock_windows.go (48-89, 108-116), line_endings.go (141-271, 268, 363-414, 416-462), verifyrunner.go (678-715, 717-773), and start.ps1 (60-63), and explicit gsd gate pre-review --base main --json invocations; (2) specified candidate-overlay + tree-digest + cleared GSD_HOME + go build -o .bin/gsd.exe ./cmd/gsd snapshot verification inside .gsd/runtime/tmp/verify-snapshot-246-S so uncommitted T2 RED / T3 GREEN edits and CLI gates are genuinely tested; (3) added explicit --capture-baseline on pre_claim pipeline-topology gate; (4) specified compilable non-panicking, non-vacuous, non-skipping P-004 production RED stubs across all 7 harness-architect units (239.001-T..239.007-T); (5) enforced validation-before-mutation in convert-to-gsd.ps1 via contained .gsd-migrate-tmp-$PID staging ahead of Step 1 .autoharness -> .gsd so failed downloads/checksums never leave .autoharness half-migrated while preserving atomic git mv and StrictMode-safe Split-Path -Leaf relocation; (6) guarded directory-backed home (home.SourcePath()) in skillrefs.go and captured P-021 C2 stash 266FA048 for general internal/bundle directory-mode OpenRoot traversal; (7) redesigned U4 + U5 around 100% handle-relative Go 1.24 os.Root operations via acquireOSLockFileInRoot(dirRoot, lockLeaf) in reviewlock_{windows,unix}.go and rooted dirRoot.OpenFile/Open/Lstat/Remove in caswrite.go (zero pathname mutations, zero external artifacts on parent swap, nlink==1 at every instant, zero 0-byte/partial lock visibility); and (8) documented internal/startupscript/startupscript.go 1.1.0 classifier boundary and captured P-021 C2 stash 0E1BD25A"
  - "review attempt 3: PASS (plan revision 3) -\u003e docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review-attempt-03.md"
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
- **Wave 2 (`Track B`) & Newly Captured `P-021 C2` Untouched Active Stash Entries**: Wave 2 entries `EF9402A4` and `B2E20BBF`, plus newly captured `P-021 C2` deferred-expansion entries `266FA048` (`internal/bundle/bundle.go` directory-mode `Bundle.Exists`/`Bundle.List` `os.OpenRoot` traversal) and `0E1BD25A` (`internal/startupscript/startupscript.go` `StartupScriptContractVersion` bump & `tune-harness` pre-`AGENT_TEMP_DIR` `1.1.0` `known-legacy` classification), remain untouched and active in `.backlogit/stash.jsonl` for future Stage deliberation/triage (`P-021 C6`).
- **Requires plan hardening**: `yes` (touches `internal/ops`, `internal/gates`, `internal/verifyworkspace`, OS lock/containment surfaces, PowerShell/Bash startup and migration scripts, and `.gsd/harness-manifest.yaml`; hardened in Section 4 per `P-006`).

### 1.1 Dirty Foreign-File Ownership Boundary & Candidate-Overlay Snapshot Verification (`P-011`)

Two pre-existing modified files currently exist in the working tree on `main` (`15dd97dc8deba290925d8e320b7ab4ae9820cf2c`):
1. `.gsd/carry-forward.yaml` (local uncommitted edits failing `carry-forward` `1.0.0` schema; classified under the built-in carry-forward set in `internal/gates/worktree.go`, with `carry_forward_source` evaluated strictly from committed `HEAD:.gsd/carry-forward.yaml`; foreign to `246-S`).
2. `.mcp.json` (local runtime `kbdb` Bun shim edit outside carry-forward; foreign to `246-S`).

**Non-Negotiable Ownership, `--capture-baseline`, & Candidate-Overlay Snapshot Verification Guard**:
- Zero tasks in `239.001-T`..`239.011-T` list, read-for-mutation, stage, commit, or revert `.gsd/carry-forward.yaml`, `.mcp.json`, or `references/*`.
- **Exact `pre_claim` `--capture-baseline` CLI Invocation (`internal/cli/cli.go:1553-1555, 1672-1678`, `internal/gates/worktree.go:669-671, 763-832`)**: Because `ShouldCaptureWorktreeBaseline(captureBaseline)` only writes `.gsd/worktree-baseline.json` when `--capture-baseline` is explicitly passed (accepted in `pre_claim`, `post_claim`, and `lifecycle` phases), `Ship` MUST invoke at `pre_claim`:
  ```powershell
  .\.bin\gsd.exe gate pipeline-topology --workspace . --mode agent --shipment 246-S --phase pre_claim --capture-baseline --json
  ```
  `CaptureWorktreeBaselineForShipment` persists `.gsd/worktree-baseline.json` bound to `"shipment_id": "246-S"` recording `.mcp.json` (and any dirty `references/*` paths) under `ForeignPaths` with zero intersection against `ShipmentOwnedPaths` (`FOREIGN_FILE_OVERLAP` does not fire; subsequent `post_claim` and `lifecycle` checks load `.gsd/worktree-baseline.json` automatically without `--capture-baseline`). Neither Stage nor Ship commits or reverts `.gsd/carry-forward.yaml` or `.mcp.json` in the live worktree.
- **Candidate-Overlay Snapshot Verification (`TestWorkspaceMCPLocalExecutables`, `TestMCPProjection*`, `P-004` Whole-Suite T2/T3, & `gsd gate pre-review`)**: `TestWorkspaceMCPLocalExecutables` (`internal/startupscript/mcp_runtime_test.go:14-60`) and `PAR-01` (`internal/detectors/par/par01.go`) read `.mcp.json` from the repository root and assert `kbdb` invokes `./.bin/kbdb.exe serve --read-only`, which fails against the live worktree's foreign `.mcp.json` Bun shim. At the same time, cloning committed `HEAD` alone would omit uncommitted T2 RED / T3 GREEN working-tree edits, and `.bin/gsd.exe` is gitignored so it does not exist inside a fresh clone! Therefore:
  1. Per-unit targeted `internal/startupscript` checks in `U2`, `U8`, and `U10` use explicit `-run` regexes targeting the unit's tests (plus `TestWorkspaceStartupLocalSidecars` and `TestClassifyStartupScriptAndMigration`); AND
  2. For **every** canonical whole-suite `go test -count=1 ./...` run (`P-004` T2 RED and T3 GREEN whole-suite evidence on `U1`..`U7`, `U11`, and Step 5 pre-PR gates) and CLI gate check, `Ship` executes the **Candidate-Overlay Snapshot Procedure** inside `.gsd/runtime/tmp/verify-snapshot-246-S`:
     a. Clone committed `HEAD` locally without registering a Git worktree: `git clone --local --no-hardlinks . .gsd/runtime/tmp/verify-snapshot-246-S` and align `main` to the outer repository's `main` commit (`git -C .gsd/runtime/tmp/verify-snapshot-246-S branch -f main <outer_main_sha>`).
     b. **Overlay candidate working-tree edits (excluding foreign/runtime state)**: enumerate all modified, untracked, and deleted paths in the outer worktree (`git status --porcelain=v1 -z -uall`), **excluding** `.mcp.json`, `.gsd/carry-forward.yaml`, `.gsd/runtime/`, `.gsd/worktree-baseline.json`, `.gsd/gates/`, and `references/*`; copy every modified/new candidate regular file byte-for-byte into `.gsd/runtime/tmp/verify-snapshot-246-S`, remove any candidate-deleted path, confirm `.mcp.json` and `.gsd/carry-forward.yaml` inside the snapshot match committed `HEAD` (`git -C .gsd/runtime/tmp/verify-snapshot-246-S checkout HEAD -- .mcp.json .gsd/carry-forward.yaml`), and record the snapshot's candidate tree digest (`ComputeWorkspaceTreeDigest` / per-file SHA-256 manifest) in the task/gate evidence!
     c. **Build & run CLI / whole-suite inside the snapshot (never assuming pre-existing gitignored `.bin/gsd.exe`, and clearing `GSD_HOME`)**: clear `GSD_HOME` (or set `GSD_HOME` to the snapshot directory so `version.HomeE()` never resolves to an outer-shell `GSD_HOME`), run `go build -o .bin/gsd.exe ./cmd/gsd` inside `.gsd/runtime/tmp/verify-snapshot-246-S` (or `go run ./cmd/gsd ...` before building `.bin/gsd.exe`), run unfiltered `go test -count=1 ./...` (covering `TestWorkspaceMCPLocalExecutables`, `TestMCPProjection*`, and all uncommitted T2 RED / T3 GREEN candidate changes!), run `.\.bin\gsd.exe gate line-endings --base main --json`, `.\.bin\gsd.exe gate pre-review --base main --json`, and `.\.bin\gsd.exe verify-workspace --workspace . --json` inside the snapshot, and remove `.gsd/runtime/tmp/verify-snapshot-246-S` immediately afterward.

### 1.2 Requirements Traceability Matrix

| Requirement ID | Source Stash / Decision | Summary | Target Units |
|---|---|---|---|
| `R-EXEC-BUFFER-SYNC` | `D8F3F295` / `D1` | Mutex-synchronize `boundedBuffer` (`Write`, `Bytes`) in `internal/ops/exec.go` so `ExecFixedArgv` cannot race when `cmd.WaitDelay` expires while `io.Copy` is writing. | `U1` (`239.001-T`) |
| `R-CONVERT-CONTAINMENT` | `FFB9DD27` / `D2` | Make `Fetch-GitHubReleasePackage` in `scripts/convert-to-gsd.ps1` (lines 386–405, preserving 407–419) fail closed on missing/malformed/duplicate `SHA256SUMS` asset entries and unvalidated REST tags, validate & stage release downloads in workspace-contained `.gsd-migrate-tmp-$PID` **before** Step 1 mutates `.autoharness -> .gsd` (preventing half-migrated state on failure while preserving atomic `git mv`), relocate/stage post-Step-1 temp artifacts under `$workspaceRoot/.gsd/runtime/tmp`, and clean up in `try/finally`. | `U2` (`239.002-T`) |
| `R-SKILLREFS-OPENROOT` | `7F8514CC` (1) / `D3` | Replace symlink-following `os.Stat` / uncontained reads in `internal/verifyworkspace/skillrefs.go` (including directory-backed `home` via `home.SourcePath()` as well as `workspacePath`) with handle-closed `os.OpenRoot` + segment `Lstat` + `ops.InspectRegularSingleLinkFile` containment checks (`P-021 C2` stash `266FA048` tracks general `internal/bundle/bundle.go` `Exists`/`List` directory-mode traversal). | `U3` (`239.003-T`) |
| `R-WINLOCK-HARDENING` | `7F8514CC` (2a) / `D4` | Harden `acquireOSLockFile` in `internal/ops/reviewlock_windows.go` (lines 48–89, 108–116) and `internal/ops/reviewlock_unix.go` (lines 77–84) (`sync.Once` `release`, Windows `os.SameFile(fdStat, pathStat)`, directory ACL `errorAccessDenied` fail-closed), AND add handle-relative `acquireOSLockFileInRoot(dirRoot *os.Root, lockLeaf string)` on both platforms for rooted lock serialization. | `U4` (`239.004-T`) |
| `R-CASLOCK-ATOMIC` | `7F8514CC` (2b) / `D4` | Harden `acquireSharedFileLock` and `TryRecoverStaleSharedFileLock` in `internal/ops/caswrite.go` around 100% rooted Go `1.24.0` `os.Root` operations (`acquireOSLockFileInRoot(dirRoot, lockLeaf+".recover")` + `dirRoot.OpenFile`/`Open`/`Lstat`/`Remove`, zero pathname mutations, zero external artifacts on parent swap, `nlink == 1` at every instant, zero `0`-byte/partial lock visibility, POSIX `st.Nlink == 0` tolerance, and zero `syncDirDurable` calls). | `U5` (`239.005-T`) |
| `R-NONVACUOUS-OPS` | `7F8514CC` (4a) / `D5` | Export canonical `ValidateNonVacuousTestRun` and `ErrVacuousTestRunRefused` in `internal/ops/verifyrunner.go` and route `validateNonVacuousVerificationOutput` (lines 717–773; `ComputeWorkspaceTreeDigest` at 678–715) through it with `%w: %w` wrapping. | `U6` (`239.006-T`) |
| `R-PREFLIGHT-CTX` | `7F8514CC` (3, 4b) / `D5` | Add `EvaluateLineEndingPreflightContext` + pre-fanout/producer/worker `ctx.Done()` cancellation in `internal/gates/line_endings.go` (lines 141–271, `jobs <- i` at 268; `readPreflightCandidateFile` at 363–414), and delegate `gates.ValidateNonVacuousTestRun` (lines 416–462) to `ops.ValidateNonVacuousTestRun`. | `U7` (`239.007-T`) |
| `R-STARTUP-TEMP` | `A34432A2` / `D6` | Reroute startup templates (`start.ps1.tmpl`, `start.sh.tmpl`, `.env.local.tmpl`), installed startup scripts (`start.ps1` lines 60–63, `start.sh`), `docs/environment-setup.md`, and `startup_temp_reroute_test.go` through script-entry workspace-root validation + workspace-contained `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` (preserving `1.1.0` `ClassifyStartupScript` markers; `P-021 C2` stash `0E1BD25A` tracks `startupscript.go` `1.2.0` legacy classifier bump). | `U8` (`239.008-T`), `U9` (`239.009-T`), `U10` (`239.010-T`) |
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
  - **RED (`harness-architect` T2 — compilable `P-004` non-panicking Go RED stub + deterministic RED roster test)**: Add package-internal method `func (b *boundedBuffer) Bytes() []byte { return nil }` in `internal/ops/exec.go` (never using an unrecovered `panic(...)`, so canonical `go test ./...` never aborts the `internal/ops` test binary, and leaving `ExecFixedArgv` line 137 unchanged in T2 so existing `internal/ops` tests remain GREEN!). Add single RED roster test `TestBoundedBufferConcurrentWriteAndWaitDelaySafety` in `internal/ops/exec_test.go` whose very first assertion writes non-empty bytes to `boundedBuffer` and checks `got := b.Bytes(); if len(got) == 0 { t.Fatalf("239.001-T:TestBoundedBufferConcurrentWriteAndWaitDelaySafety: boundedBuffer.Bytes() returned empty/nil stub slice") }` before running concurrent reader/writer and `ExecFixedArgv` `WaitDelay` assertions — guaranteeing deterministic stub-originated RED failure in T2 (including inside the Section 1.1 candidate-overlay snapshot `go test -count=1 ./...`) before T3 implements `Bytes()` and wires line 137!
  - **GREEN (`internal/ops/exec.go`)**:
    * Update `boundedBuffer` (**lines 155–177**, `type boundedBuffer` + `Write` at **lines 158–177**, matching `syncBoundedBuffer` in `verifyrunner.go` without adding unused fields/methods):
      - Add `mu sync.Mutex` to `boundedBuffer` (relying on existing `overflow *atomic.Bool` for overflow tracking).
      - In `(*boundedBuffer).Write(p []byte) (int, error)`: lock `b.mu`, compute `room := b.limit - int64(b.buf.Len())`, if `int64(len(p)) <= room` write `p` under `b.mu`, unlock, and return; otherwise write `p[:room]` when `room > 0`, compute `shouldCancel := b.overflow != nil && !b.overflow.Swap(true) && b.cancel != nil`, unlock `b.mu` **before** calling `if shouldCancel { b.cancel() }`, and return `len(p), nil`.
      - Implement `(*boundedBuffer).Bytes() []byte`: lock `b.mu`, `defer b.mu.Unlock()`, return `nil` when `b.buf.Len() == 0`, else return a fresh defensive copy `append([]byte(nil), b.buf.Bytes()...)` so a late `io.Copy` `Write` after `cmd.WaitDelay` (line 130) expiration can never mutate `ExecResult.Stdout` or `ExecResult.Stderr`.
    * In `ExecFixedArgv` (**line 137**; note line 145 is `return res, nil`): replace `res := ExecResult{Stdout: out.buf.Bytes(), Stderr: errb.buf.Bytes()}` with `res := ExecResult{Stdout: out.Bytes(), Stderr: errb.Bytes()}`.
  - **Regression Tests (`internal/ops/exec_test.go`)**:
    * `TestBoundedBufferConcurrentWriteAndWaitDelaySafety`:
      1. Spawns concurrent writer goroutines calling `Write` across the `limit` boundary while reader goroutines concurrently call `Bytes()` and `overflow.Load()`, asserting race-free execution under `go test -race`, `len(Bytes()) == int(limit)`, and mutating the returned `Bytes()` slice never corrupts internal buffer contents or subsequent `Bytes()` calls.
      2. Exercises `ExecFixedArgv` with a helper child (`TestMain` mode) that spawns a background pipe-holding grandchild writing trickled bytes past parent exit / cancellation, confirming `ExecFixedArgv` returns cleanly without data races on `Stdout`/`Stderr`.
* **Acceptance Criteria**:
  1. `boundedBuffer` in `internal/ops/exec.go` synchronizes `Write` and `Bytes` with `sync.Mutex`, unlocks before calling `cancel()`, and returns a defensive byte slice copy from `Bytes()`.
  2. `ExecFixedArgv` reads `out.Bytes()` and `errb.Bytes()` rather than unsynchronized `out.buf.Bytes()` / `errb.buf.Bytes()`.
  3. `TestBoundedBufferConcurrentWriteAndWaitDelaySafety` and all existing `internal/ops/exec_test.go` tests pass under `go test -count=1 ./internal/ops/...` and `go test -race -count=1 ./internal/ops -run TestBoundedBuffer`.

### Unit 2 (`239.002-T`): Harden `Fetch-GitHubReleasePackage` `SHA256SUMS` Validation, Validation-Before-Mutation & Workspace-Contained Temp Staging in `scripts/convert-to-gsd.ps1` (`FFB9DD27`)

* **Covers**: `R-CONVERT-CONTAINMENT` (`FFB9DD27`, `D2`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `scripts/convert-to-gsd.ps1`
  - `internal/startupscript/convert_to_gsd_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED (`P-004` compilable production stub + isolated `t.TempDir()` non-skipping harness — zero live network I/O, zero live-repo writes)**:
    * In `scripts/convert-to-gsd.ps1` (1316 lines total): add PowerShell production RED stub `function Read-ValidatedReleaseSha256Sums([string]$SumsFile, [string[]]$RequiredAssets) { return $null }` and dot-source guard `if ($MyInvocation.InvocationName -eq '.') { return }` (placed safely after helper definitions without altering normal script execution so existing `internal/startupscript` tests remain GREEN).
    * Create `internal/startupscript/convert_to_gsd_test.go` with single RED roster test `TestConvertToGSDReleaseChecksumAndTempContainment` (marker `239.002-T:TestConvertToGSDReleaseChecksumAndTempContainment`). The test copies `scripts/convert-to-gsd.ps1` into an isolated `t.TempDir()` layout (`<temp>/engine/scripts/convert-to-gsd.ps1` + `<temp>/target-ws/`), never calling `t.Skip` (checking structural staging/parser invariants directly and, whenever `pwsh` is present on `PATH`, invoking `Read-ValidatedReleaseSha256Sums` + `convert-to-gsd.ps1` in `t.TempDir()` with in-session mocked `Get-Command`, `Invoke-RestMethod`, and `Invoke-WebRequest`), failing deterministically in T2 RED with `t.Fatalf("239.002-T:TestConvertToGSDReleaseChecksumAndTempContainment: ...")` because `Read-ValidatedReleaseSha256Sums` returns `$null` and lines 386–405 / 438 / 671 / 1311–1316 are not yet hardened!
  - **GREEN (`scripts/convert-to-gsd.ps1`)**:
    1. **Input & Tag Validation + Containment at Entry of `Fetch-GitHubReleasePackage([string]$DownloadDir)` (lines 281–420)**:
       - Validate `$DownloadDir` at the **very top** of `Fetch-GitHubReleasePackage` via `Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $DownloadDir` (before early-return or any `gh` / `Invoke-RestMethod` call).
       - Validate `$ReleaseRepo -match '^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$'` and `$ReleaseRepo -notmatch '\.\.'` (throwing fail-closed otherwise).
       - Validate `$resolvedTag -match '^v?\d+\.\d+\.\d+$'` on **both** the `gh` CLI path AND the `Invoke-RestMethod` REST fallback (`if ($relInfo -and $relInfo.tag_name -and ([string]$relInfo.tag_name -match '^v?\d+\.\d+\.\d+$'))`) before constructing `$verZipName` or download URLs.
    2. **Strict Fail-Closed `SHA256SUMS` Parser (`Read-ValidatedReleaseSha256Sums`, replacing ONLY lines 386–405 and PRESERVING lines 407–419!)**:
       - Wrap post-`New-Item` asset download, checksum verification, and `Copy-Item -LiteralPath $dlExe -Destination $localGsdExe -Force` in `try { ... } catch { if (Test-Path -LiteralPath $DownloadDir) { Remove-Item -LiteralPath $DownloadDir -Recurse -Force -ErrorAction SilentlyContinue }; throw }`.
       - Implement `Read-ValidatedReleaseSha256Sums` and replace **lines 386–405** (where `.TrimStart('*', './')` + `[System.IO.Path]::GetFileName` at **line 393** crashes on non-empty `SHA256SUMS` and collapses traversal prefixes, and `ContainsKey` checks at **lines 400–405** fail open on missing keys): parse `SHA256SUMS` line-by-line, skipping blank lines and `#` comments; every other line MUST match `^([0-9a-fA-F]{64})\s+\*?(\./)?([A-Za-z0-9._-]+)$` (rejecting `..`, `/`, `\`, malformed lines, and duplicate asset keys `if ($expectedSums.ContainsKey($name)) { throw "Duplicate asset entry '$name' in SHA256SUMS." }`), require `$expectedSums.ContainsKey($binAssetName)` and `$expectedSums.ContainsKey($verZipName)`, and throw on any missing key or digest mismatch (`$expectedSums[$binAssetName] -ne $actualExeSha` or `$expectedSums[$verZipName] -ne $actualZipSha`). **Preserve lines 407–419 intact** (`$localGsdExe = Join-Path $DownloadDir 'gsd.exe'`, `Copy-Item`, `Write-Ok`, and `return @{ Version = $ver; ... }`).
    3. **Validation-Before-Mutation Ordering + Atomic `git mv` Preservation + Contained Staging & `try/finally` Cleanup (replacing lines 438, 671, and 1311–1316)**:
       - Right after helper function definitions, initialize guarded `$workspaceRoot` and `if ($MyInvocation.InvocationName -eq '.') { return }` so dot-sourced unit tests run cleanly under `Set-StrictMode -Version Latest`.
       - Hoist `$migrationTmpRoot = $null`, `$ghDownloadDir = $null`, and `$tempBuiltZip = $null` immediately before an outer `try { ... } finally { ... }` spanning Step 0 through Step 9 (replacing bare cleanup at **lines 1311–1316**).
       - **Validation-Before-Mutation in Step 0 (BEFORE mutating/renaming `.autoharness` in Step 1 at lines 460–517!)**:
         * Pre-scan `$oldDir` (`.autoharness`, when present) with a non-following directory queue (`Get-ChildItem -LiteralPath $cur -Force` without `-Recurse`, checking `Test-IsReparsePoint` on `$oldDir` and every child entry before enqueuing subdirectories) so NTFS junctions/symlinks inside `.autoharness` fail closed before any download or mutation!
         * Stage `$ghDownloadDir` (replacing **line 438** `$scriptRepoRoot/.bin/tmp/gh-release-$PID`) inside workspace containment **without** pre-creating `.gsd` when `.gsd` does not yet exist: if `Test-Path -LiteralPath $newDir -PathType Container` is already true, set `$ghDownloadDir = [System.IO.Path]::Combine($workspaceRoot, '.gsd', 'runtime', 'tmp', "gh-release-$PID")`; otherwise set `$migrationTmpRoot = Join-Path $workspaceRoot ".gsd-migrate-tmp-$PID"` and `$ghDownloadDir = Join-Path $migrationTmpRoot 'gh-release'`, validating via `Assert-WorkspaceContainedPath -WorkspaceRoot $workspaceRoot -LiteralPath $ghDownloadDir`.
         * Execute `Fetch-GitHubReleasePackage -DownloadDir $ghDownloadDir` and resolve `$gsdExe` / `$gsdVer` **before** Step 1 touches `.autoharness`! If `Fetch-GitHubReleasePackage`, `SHA256SUMS` verification, or fallback `$gsdExe` resolution fails, `finally` removes `$ghDownloadDir` and `$migrationTmpRoot` while `.autoharness` remains **100% untouched** (never half-migrated) and `.gsd` is never created!
       - **Step 1 (`.autoharness -> .gsd`) & Post-Step-1 Relocation into `.gsd/runtime/tmp`**:
         * Once Step 0 succeeds, run Step 1 (preserving atomic `git -C $workspaceRoot mv -- '.autoharness' '.gsd'` when `.gsd` did not pre-exist!).
         * Immediately after Step 1 creates/populates `$newDir` (`.gsd`), if `$migrationTmpRoot` exists on disk, relocate `$ghDownloadDir` into `$relocatedDir = [System.IO.Path]::Combine($newDir, 'runtime', 'tmp', "gh-release-$PID")` (validated via `Assert-WorkspaceContainedPath`), remove `$migrationTmpRoot`, and update `$ghDownloadDir = $relocatedDir`, `$gsdExe = Join-Path $relocatedDir 'gsd.exe'`, and `$resolvedBundle = Join-Path $relocatedDir (Split-Path -Leaf $resolvedBundle)` (safe under `Set-StrictMode -Version Latest`, never referencing function-local `$verZipName` outside `Fetch-GitHubReleasePackage`!) when `Fetch-GitHubReleasePackage` populated them.
         * In Step 3 (replacing **line 671** `$tmpBuildDir = Join-Path $scriptRepoRoot '.bin\tmp'`), stage `$tmpBuildDir = [System.IO.Path]::Combine($workspaceRoot, '.gsd', 'runtime', 'tmp')` after `Assert-WorkspaceContainedPath`. Once Step 3 provisions `$wsGsdExe = Join-Path $newDir 'gsd.exe'`, remove `$ghDownloadDir` and `$tempBuiltZip` before Step 9 (`gsd gate line-endings` / `gsd verify-workspace`) AND keep idempotent removal of `$ghDownloadDir`, `$migrationTmpRoot`, and `$tempBuiltZip` in the outer `finally` block!
* **Acceptance Criteria**:
  1. `Fetch-GitHubReleasePackage` in `scripts/convert-to-gsd.ps1` validates `$DownloadDir` via `Assert-WorkspaceContainedPath` at entry, validates `$ReleaseRepo` and REST/CLI `$resolvedTag` against strict regexes, replaces lines 386–405 (preserving lines 407–419) with strict `SHA256SUMS` regex + duplicate/missing-key/mismatch refusal, and removes `$DownloadDir` on failure.
  2. Release download/checksum validation and `.autoharness` reparse pre-scanning run **before** Step 1 mutates `.autoharness` (so a failed download or bad `SHA256SUMS` leaves `.autoharness` completely untouched and cleans up `.gsd-migrate-tmp-$PID`), atomic `git mv -- '.autoharness' '.gsd'` is preserved on success, zero temp files are ever written under `$scriptRepoRoot/.bin/tmp`, and `try/finally` cleans up all staging artifacts.
  3. `TestConvertToGSDReleaseChecksumAndTempContainment` passes under `go test -count=1 ./internal/startupscript -run TestConvertToGSDReleaseChecksumAndTempContainment` and under candidate-overlay snapshot `go test -count=1 ./...`.

### Unit 3 (`239.003-T`): Enforce `os.OpenRoot` + `Lstat` + `InspectRegularSingleLinkFile` Containment in `internal/verifyworkspace/skillrefs.go` (`7F8514CC` Item 1)

* **Covers**: `R-SKILLREFS-OPENROOT` (`7F8514CC` item 1, `D3`; `P-021 C2` Stash `266FA048` for general `internal/bundle/bundle.go` `Exists`/`List` directory-mode traversal)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/verifyworkspace/skillrefs.go`
  - `internal/verifyworkspace/skillrefs_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED (`P-004` compilable non-panicking, non-skipping production stub + RED roster test)**:
    * Add package-private production stub `func hasContainedRegularSkillFile(rootPath, slashRel string) (bool, error) { return false, fmt.Errorf("239.003-T: unimplemented containment stub") }` in `internal/verifyworkspace/skillrefs.go` (leaving existing callers untouched in T2 so existing `verifyworkspace` tests stay GREEN).
    * Add single RED roster test `TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes` (marker `239.003-T:TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes`) in `internal/verifyworkspace/skillrefs_test.go`: first assert `ok, err := hasContainedRegularSkillFile(ws, ".github/skills/placeholder/SKILL.md")` returns `true, nil` on a valid contained regular skill file (guaranteeing deterministic stub-originated RED failure on every OS without ever calling `t.Skip`!), and then test `CheckAgentSkillReferences(ws, gsdHome)` and `CoreTemplateSkillNames(gsdHome, ws)` across symlink/junction escapes (using `cmd /c mklink /J` directory-junction fallback on Windows when unprivileged `os.Symlink` is unavailable) in: (a) `workspacePath` `templates/skills/ext-skill/SKILL.md.tmpl` and `templates/skills/ext-dir`, (b) **directory-backed `gsdHome`** `templates/skills/ext-dir` and `.github/skills/ext-dir`, and (c) `workspacePath` `.github/skills/link-dir` and `.github/agents/link-dir`, while keeping `.github/skills/.keep` (`TestSkillRefsEmptySkillsDirFailsClosed`) passing.
  - **GREEN (`internal/verifyworkspace/skillrefs.go`, lines 51–238)**:
    * Import `"github.com/softwaresalt/GSD/internal/backlogroot"` and `"github.com/softwaresalt/GSD/internal/ops"`.
    * Implement `hasContainedRegularSkillFile(rootPath, slashRel string) (bool, error)`:
      1. Reject empty paths or `backlogroot.IsSymlinkOrReparsePoint(rootPath)`, open `wsRoot, err := os.OpenRoot(rootPath)` (`defer func() { _ = wsRoot.Close() }()`), and track `curRoot := wsRoot` with `defer func() { if curRoot != nil && curRoot != wsRoot { _ = curRoot.Close() } }()` so **zero `*os.Root` directory handles ever leak on Windows**!
      2. For each ancestor segment `seg` in `parts[:len(parts)-1]`: check `preSt, err := curRoot.Lstat(seg)` (`err == nil && preSt.IsDir() && preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !backlogroot.IsSymlinkOrReparsePoint(fullCur)`), open `nextRoot, oerr := curRoot.OpenRoot(seg)`, verify `dotSt, derr := nextRoot.Stat(".")` and `postSt, perr := curRoot.Lstat(seg)` (`derr == nil && perr == nil && dotSt.IsDir() && postSt.IsDir() && postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && os.SameFile(preSt, dotSt) && os.SameFile(dotSt, postSt)`, closing `nextRoot` on mismatch), close previous intermediate `curRoot` (`if curRoot != wsRoot { _ = curRoot.Close() }`), and advance `curRoot = nextRoot`.
      3. Inspect leaf `parts[len(parts)-1]` via `leafSt, err := curRoot.Lstat(leaf)` (`err == nil && leafSt.Mode().IsRegular() && leafSt.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !backlogroot.IsSymlinkOrReparsePoint(fullLeaf)`), open `f, err := curRoot.Open(leaf)` (`defer func() { _ = f.Close() }()`), verify `ops.InspectRegularSingleLinkFile(f) == nil`, and verify `fdSt, ferr := f.Stat()` and `postLeaf, perr := curRoot.Lstat(leaf)` satisfy `ferr == nil && perr == nil && os.SameFile(leafSt, fdSt) && os.SameFile(fdSt, postLeaf)`.
    * **Enforce containment across BOTH `workspacePath` AND directory-backed `home` (`!home.IsZip()`, via `home.SourcePath()` at `internal/bundle/bundle.go:771`)**:
      - `findTemplateSkill` (lines 69–84): when `home != nil`, if `home.IsZip()` check `home.Exists(rel)` / `home.Exists(engineRel)`, whereas if `!home.IsZip()` check `ok, err := hasContainedRegularSkillFile(home.SourcePath(), rel)` (`err == nil && ok`) and `hasContainedRegularSkillFile(home.SourcePath(), engineRel)` directly in `skillrefs.go`; for `workspacePath` fallback, check `hasContainedRegularSkillFile(workspacePath, rel)` instead of `os.Stat(p)`!
      - `CoreTemplateSkillNames` (lines 89–125): when `b, err := bundle.Open(gsdHome)` succeeds, use `b.List("templates/skills")` only when `b.IsZip()` is true; when `!b.IsZip()`, enumerate `b.SourcePath()`'s `templates/skills` via the same contained `os.OpenRoot` + `hasContainedRegularSkillFile(..., "templates/skills/"+e.Name()+"/SKILL.md.tmpl")` helper used for the `workspacePath` fallback (rejecting reparse/symlink ancestors `templates`, `templates/skills`, and `<skill>`).
      - `installedSkillSet` (lines 51–67) & `CheckAgentSkillReferences` (lines 132–238): validate `workspacePath`, `.github`, `.github/skills`, and `.github/agents` are non-reparse directories, skip plain regular files like `.github/skills/.keep` (`TestSkillRefsEmptySkillsDirFailsClosed`) while recording failures on symlink/reparse/irregular skill or agent directories (`d.IsDir()` + `backlogroot.IsSymlinkOrReparsePoint`) or leaves, and read `.agent.md` files via `ops.ReadContainedReviewFile`.
    * **`P-021 C1` Scope Note**: Hardening `internal/bundle/bundle.go`'s general `(*Bundle).Exists` (`lines 793–807`) and `(*Bundle).List` (`lines 815–853`) for non-`skillrefs` callers is tracked separately in **`P-021 C2` stash entry `266FA048`** so `239.003-T`'s 2-file budget stays strictly contained to `skillrefs.go` and `skillrefs_test.go`.
* **Acceptance Criteria**:
  1. `findTemplateSkill`, `CoreTemplateSkillNames`, `installedSkillSet`, and `CheckAgentSkillReferences` in `internal/verifyworkspace/skillrefs.go` enforce `os.OpenRoot` + `Lstat` + `backlogroot.IsSymlinkOrReparsePoint` + `ops.InspectRegularSingleLinkFile` containment across both `workspacePath` and directory-backed `home` (`!home.IsZip()` via `home.SourcePath()`) with all intermediate `*os.Root` handles deterministically closed.
  2. Symlinked or reparse-point directories/leaves under `templates/skills`, `.github/skills`, or `.github/agents` (in `workspacePath` or directory-backed `gsdHome`) are refused fail-closed, while plain regular files like `.github/skills/.keep` continue to be skipped cleanly.
  3. `TestSkillRefsFindTemplateSkillRejectsSymlinkAndReparseEscapes` and all existing `internal/verifyworkspace/...` tests pass.

### Unit 4 (`239.004-T`): Harden Review Lock `release` (`sync.Once` + `os.SameFile`), Handle-Relative `acquireOSLockFileInRoot` Across Windows & Unix, and Directory ACL `errorAccessDenied` Handling (`7F8514CC` Item 2a)

* **Covers**: `R-WINLOCK-HARDENING` (`7F8514CC` item 2a, `D4`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/reviewlock_unix.go`
  - `internal/ops/reviewlock_windows_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **RED (`P-004` compilable non-panicking production stubs + RED roster test)**:
    * Add production stubs `func lockLeafPresentInParentDir(lockAbs string) (present bool, dirAccessible bool) { return true, true }` and `func acquireOSLockFileInRoot(dirRoot *os.Root, lockLeaf string) (func(), error) { return nil, errors.New("239.004-T: unimplemented rooted lock stub") }` (in both `reviewlock_windows.go` and `reviewlock_unix.go`) plus injectable hook `var testHookAfterLockCloseBeforeRemove func(lockAbs string)` in `internal/ops/reviewlock_windows.go` (leaving `acquireOSLockFile` untouched in T2 so existing `internal/ops` tests stay GREEN).
    * Add single RED roster test `TestAcquireOSLockFileReleaseIdempotenceSameFileAndACLDenial` (marker `239.004-T:TestAcquireOSLockFileReleaseIdempotenceSameFileAndACLDenial`) in `internal/ops/reviewlock_windows_test.go`, asserting:
      1. `lockLeafPresentInParentDir` returns `present == false, dirAccessible == true` for a non-existent leaf in an empty `t.TempDir()`, and `acquireOSLockFileInRoot(dirRoot, ".test.recover")` acquires an exclusive handle-relative OS lock inside `dirRoot` (returning `ErrRecordingActive` on a second concurrent `acquireOSLockFileInRoot` call, refusing a symlinked leaf inside `dirRoot` with `ErrPathEscape`, and unlinking `.test.recover` idempotently on double `release()` — deterministically failing RED on the T2 stubs before running the remaining sub-assertions!);
      2. Calling `acquireOSLockFile` `release()` twice after a second lock holder acquires a brand-new lock file at the same `lockAbs` path does NOT delete the second holder's lock file (`sync.Once` + `os.SameFile` guard) and never calls `GetFileInformationByHandle` on a closed handle;
      3. If `lockAbs` is replaced on disk before `release()` removes it (simulated via `testHookAfterLockCloseBeforeRemove` creating a replacement regular file immediately after `f.Close()` and before `os.Remove`), `release()` detects `!os.SameFile(fdStat, pathStat)` and leaves the replacement file intact;
      4. When `rejectUnsafeLockLeaf(lockAbs)` or `createLockFileFunc` fails persistently with `errorAccessDenied` and the parent directory denies `os.ReadDir` or contains no matching lock leaf, `acquireOSLockFile` fails closed with an error wrapping `errorAccessDenied` (NOT `ErrRecordingActive`), while existing read-only regular leaves (`TestReviewRecording_WindowsAccessDeniedLockLeaf`) and delete-pending leaves (`TestReviewRecording_WindowsDeletePendingLeafIsNeverAGenericFailure`) continue returning `ErrRecordingActive`.
  - **GREEN (`internal/ops/reviewlock_windows.go` & `internal/ops/reviewlock_unix.go`)**:
    * In `internal/ops/reviewlock_unix.go`:
      - Import `"sync"` and wrap `acquireOSLockFile`'s returned `release` closure (**lines 77–84**) in `var releaseOnce sync.Once` (`release := func() { releaseOnce.Do(func() { ... }) }`) so Unix `acquireOSLockFile` is idempotent against double-release inode reuse on `ext4`/`tmpfs`.
      - Implement handle-relative `acquireOSLockFileInRoot(dirRoot *os.Root, lockLeaf string) (func(), error)` using **100% rooted Go `1.24.0` `dirRoot` operations** (zero pathname syscalls): check `dirRoot.Lstat(lockLeaf)` (refusing symlinks, non-regular files, or `multiplyLinked` with `ErrPathEscape`), open `f, err := dirRoot.OpenFile(lockLeaf, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)`, verify `fdStat, err := f.Stat()` (`IsRegular()`, `!multiplyLinked(fdStat)`), acquire `syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)` (`EWOULDBLOCK`/`EAGAIN` -> `ErrRecordingActive`), verify `pathStat, err := dirRoot.Lstat(lockLeaf)` (`os.SameFile(fdStat, pathStat)` && `!multiplyLinked(pathStat)`, retrying up to `lockOpenAttempts` if a prior holder unlinked before our `Flock`), call `stampLockOwner(f, release)`, and return a `sync.Once`-wrapped `release` that checks `cur, lerr := dirRoot.Lstat(lockLeaf); lerr == nil && os.SameFile(fdStat, cur) && !multiplyLinked(cur)` before `_ = dirRoot.Remove(lockLeaf)`, `_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)`, and `_ = f.Close()`.
    * In `internal/ops/reviewlock_windows.go`:
      - Import `"sync"`. Retain package-private test hook `var testHookAfterLockCloseBeforeRemove func(lockAbs string)`.
      - Implement `lockLeafPresentInParentDir(lockAbs string) (present bool, dirAccessible bool)` reading `os.ReadDir(filepath.Dir(lockAbs))`: if `err != nil`, return `false, false`; check exact `e.Name() == base` first (`return true, true`); only treat a case-variant `strings.EqualFold(e.Name(), base)` entry as `present == true` when `_, lerr := os.Lstat(lockAbs)` is NOT `fs.ErrNotExist` (preserving correctness on `FILE_CS_FLAG_CASE_SENSITIVE_DIR` directories!).
      - In `acquireOSLockFile` retry loop (**lines 48–89**):
        * Pre-open `rejectUnsafeLockLeaf(lockAbs)` branch (lines 55–60): if `errors.Is(uerr, ErrPathEscape)` or `!errors.Is(uerr, errorAccessDenied)`, return `nil, uerr`; otherwise check `present, dirOK := lockLeafPresentInParentDir(lockAbs)` — if `!dirOK || !present`, increment `accessDeniedNoLeafStreak` and return `nil, fmt.Errorf("record review: open lock file: %w", uerr)` once `accessDeniedNoLeafStreak > 1`, else set `accessDeniedNoLeafStreak = 0` and `continue`.
        * Post-`createLockFileFunc` `errorAccessDenied` branch (lines 74–88): after `rejectUnsafeLockLeaf` `ErrPathEscape` check, if `_, lerr := os.Lstat(lockAbs); lerr == nil` set `accessDeniedNoLeafStreak = 0`; else check `present, dirOK := lockLeafPresentInParentDir(lockAbs)` — if `!dirOK || !present` increment `accessDeniedNoLeafStreak` and return `nil, fmt.Errorf("record review: open lock file: %w", err)` once `accessDeniedNoLeafStreak > 1`, else set `accessDeniedNoLeafStreak = 0`.
      - In `release` (**lines 108–116**): wrap in `var releaseOnce sync.Once`; inside `releaseOnce.Do`, inspect `syscall.GetFileInformationByHandle(h, &cur)` (`cur.NumberOfLinks == 1`) and `fdStat, fdStatErr := f.Stat()` **before** `_ = f.Close()`, invoke `if testHookAfterLockCloseBeforeRemove != nil { testHookAfterLockCloseBeforeRemove(lockAbs) }`, and call `_ = os.Remove(lockAbs)` ONLY when `unlink && fdStatErr == nil && rejectUnsafeLockLeaf(lockAbs) == nil` AND `pathStat, lerr := os.Lstat(lockAbs); lerr == nil && os.SameFile(fdStat, pathStat)`.
      - Implement handle-relative `acquireOSLockFileInRoot(dirRoot *os.Root, lockLeaf string) (func(), error)` using **100% rooted Go `1.24.0` `dirRoot` operations** (`windows.Openat` with `O_NOFOLLOW_ANY` under the hood — zero pathname syscalls): check `dirRoot.Lstat(lockLeaf)` (refusing symlinks/reparse/non-regular leaves with `ErrPathEscape`), open `f, err := dirRoot.OpenFile(lockLeaf, os.O_CREATE|os.O_RDWR, 0o600)` (retrying transient delete-pending `errorAccessDenied` across `lockOpenAttempts` when `dirRoot.Lstat` shows an existing regular leaf), verify `InspectRegularSingleLinkFile(f) == nil` and `fdStat, err := f.Stat()`, acquire an exclusive non-blocking OS-released byte-range lock via `kernel32.dll` `LockFileEx` (`LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY` at `Offset = 0x7fffffff, Length = 1`; `ERROR_LOCK_VIOLATION` -> `ErrRecordingActive`), verify `pathStat, err := dirRoot.Lstat(lockLeaf)` (`os.SameFile(fdStat, pathStat)`, retrying if a prior holder unlinked via `FILE_SHARE_DELETE` right before `LockFileEx`), call `stampLockOwner(f, release)`, and return a `sync.Once`-wrapped `release` that verifies `InspectRegularSingleLinkFile(f) == nil` and `cur, lerr := dirRoot.Lstat(lockLeaf); lerr == nil && os.SameFile(fdStat, cur)` before `_ = dirRoot.Remove(lockLeaf)`, `UnlockFileEx`, and `_ = f.Close()`.
* **Acceptance Criteria**:
  1. `acquireOSLockFile`'s returned `release` closure is idempotent via `sync.Once` in **both** `internal/ops/reviewlock_windows.go` (lines 108–116) and `internal/ops/reviewlock_unix.go` (lines 77–84), verifies `os.SameFile(fdStat, pathStat)` before `os.Remove` on Windows, and both files expose 100% rooted `acquireOSLockFileInRoot(dirRoot *os.Root, lockLeaf string)` with zero pathname mutations.
  2. Persistent `errorAccessDenied` when the parent directory denies access or contains no matching lock leaf (lines 48–89) fails closed with wrapped `errorAccessDenied` (honoring case-sensitive directories), while read-only existing regular leaves and delete-pending leaves continue returning `ErrRecordingActive`.
  3. `TestAcquireOSLockFileReleaseIdempotenceSameFileAndACLDenial` and all existing `internal/ops/...` tests pass (`go test -count=1 ./internal/ops/...`, `GOOS=linux go build ./internal/ops/...`, and `GOOS=linux go vet ./internal/ops/...`).

### Unit 5 (`239.005-T`): Zero-TOCTOU Rooted Go 1.24 `os.Root` Shared Lock Metadata Publication & Recovery in `internal/ops/caswrite.go` (`7F8514CC` Item 2b)

* **Covers**: `R-CASLOCK-ATOMIC` (`7F8514CC` item 2b, `D4`)
* **Dependencies**: `239.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing & Label**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/caswrite.go`
  - `internal/ops/caswrite_test.go`
* **RED Harness (`harness-architect` T2) & GREEN Implementation (`Ship` T3)**:
  - **Go `1.24.0` Rooted Containment Architecture (`go.mod` / CI `ubuntu-latest`)**: `go.mod` targets `go 1.24.0`, where `os.Root` exposes `Open`, `Create`, `OpenFile`, `OpenRoot`, `Mkdir`, `Stat`, `Lstat`, `Remove`, `Close`, and `Name` (`(*os.Root).Link` and `(*os.Root).Rename` were added in Go 1.25 and MUST NOT be called, AND pathname-based `os.Link`, `os.Rename`, `os.OpenFile`, `os.Remove`, or `acquireOSLockFile(pathname)` MUST NOT be called after `os.OpenRoot(parentDir)` because pathname mutations can resolve outside a swapped parent directory!). Instead, `U5` consumes `U4`'s rooted `acquireOSLockFileInRoot(dirRoot, lockLeaf+".recover")` and performs **100% of lock creation, writing, inspection, recovery, and removal inside `dirRoot` (`*os.Root`)**!
  - **RED (`P-004` compilable non-panicking production stub + RED roster test)**:
    * Add production stub `func verifyPinnedLockParent(parentDir string, dotStat os.FileInfo) error { return errors.New("239.005-T: unimplemented pinned lock parent verifier") }` plus package-private hooks `var testHookAfterLockDirOpenRoot func(parentDir string)` and `var testHookOnSharedLockPublished func(lockPath string)` in `internal/ops/caswrite.go` (leaving existing `acquireSharedFileLock` / `TryRecoverStaleSharedFileLock` callers untouched in T2 so existing `caswrite_test.go` tests stay GREEN).
    * Add single RED roster test `TestAcquireSharedFileLockPublishesCompleteSingleLinkMetadataAtomically` (marker `239.005-T:TestAcquireSharedFileLockPublishesCompleteSingleLinkMetadataAtomically`) in `internal/ops/caswrite_test.go` asserting:
      1. `verifyPinnedLockParent` succeeds on a valid regular directory (`err == nil` — failing deterministically in T2 RED on the production stub!), **zero reader ever observes a `0`-byte or partial JSON lock file** under concurrent `CASWriteWithBackoff` + `TryRecoverStaleSharedFileLock` contention, and **`nlink == 1` (`InspectRegularSingleLinkFile`) holds at 100% of instants** (`nlink` is never `2`);
      2. **Parent-directory swap zero-external-mutation proof**: when `parentDir` is atomically swapped with a symlink/junction pointing to an external directory `outsideDir` inside `testHookAfterLockDirOpenRoot` (right after `os.OpenRoot(parentDir)` opens `dirRoot`), `acquireSharedFileLock` and `TryRecoverStaleSharedFileLock` return `errors.Is(err, ErrPathEscape)` **AND `outsideDir` contains ZERO created/modified/deleted files or lock artifacts (`len(outsideEntries) == 0`)**;
      3. **Mid-write `0`-byte crash orphan & POSIX concurrent-unlink recovery**: when a crashed writer left a `0`-byte `.<base>.lock` file on disk with no active `.recover` holder, `TryRecoverStaleSharedFileLock` / `CASWriteWithBackoff` reaps the `0`-byte crash orphan inside `dirRoot` with `0` retries (while preserving non-empty `pid=0` script locks like `{"owner_digest":"script-owned"}\n`!), and concurrent POSIX holder unlink (`st.Nlink == 0` when `dirRoot.Lstat(lockLeaf)` is `fs.ErrNotExist`) returns `(true, nil)` rather than `ErrPathEscape`;
      4. All existing `caswrite_test.go` tests — including `TestCASBatchRollbackUsesUnmodifiedSnapshot`, `TestCASBatchRestoresEarlierWriteOnCommittedSyncFailure` (`syncParentDir` `calls == 2` seam), `TestCASWriteWithBackoff_RecoversDeadPIDStaleLockAndVerifiesReleaseToken`, and `TestCASWriteWithBackoff_ExhaustsAfterThreeRetriesFailClosed` (`len(entries) == 2`) — remain 100% green.
  - **GREEN (`internal/ops/caswrite.go`, lines 200–430)**:
    * **Never call `syncDirDurable` inside `acquireSharedFileLock` or `TryRecoverStaleSharedFileLock`**, and **never call pathname-based `os.OpenFile`, `os.Link`, `os.Rename`, `os.Remove`, or `acquireOSLockFile(pathname)` after `os.OpenRoot(parentDir)`**!
    * Implement `verifyPinnedLockParent(parentDir string, dotStat os.FileInfo) error`: checks `pInfo, err := os.Lstat(parentDir)` satisfies `err == nil && pInfo.IsDir() && pInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !backlogroot.IsSymlinkOrReparsePoint(parentDir) && os.SameFile(dotStat, pInfo)` (returning `fmt.Errorf("%w: unsafe or swapped lock parent %q", ErrPathEscape, parentDir)` otherwise).
    * Extract `tryRecoverStaleSharedFileLockLocked(dirRoot *os.Root, dotStat os.FileInfo, parentDir, lockLeaf, cleanLockPath string) (bool, error)` called ONLY while holding `acquireOSLockFileInRoot(dirRoot, lockLeaf+".recover")`:
      1. Check `verifyPinnedLockParent(parentDir, dotStat)` first.
      2. Inspect `preSt, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)` (`fs.ErrNotExist` -> `false, nil`) and open `f, err := openContainedLeafReadOnly(dirRoot, lockLeaf)`.
      3. **Concurrent POSIX unlink (`st.Nlink == 0`) tolerance**: when `InspectRegularSingleLinkFile(f)` returns an error, check `_, lerr := dirRoot.Lstat(lockLeaf)` — if `errors.Is(lerr, fs.ErrNotExist)` (a concurrent holder released and unlinked `lockLeaf`), return `(true, nil)` rather than `ErrPathEscape`; otherwise return the `ErrPathEscape` error (rejecting unattributed external hard links `nlink > 1`).
      4. Read up to `maxSharedLockMetadataBytes+1` bytes and close `f`:
         - **Crashed `0`-byte orphan recovery**: because every live `acquireSharedFileLock` writer holds `lockLeaf+".recover"` from before `dirRoot.OpenFile(lockLeaf, O_CREATE|O_EXCL)` until after `Write(metadataBytes)` + `Sync()` + `Close()`, observing `len(data) == 0` **while holding `lockLeaf+".recover"`** proves the creator process died before writing metadata! Verify `postSt, err := inspectContainedRegularLeaf(dirRoot, lockLeaf, cleanLockPath)` (`os.SameFile(fdStat, postSt) && postSt.Size() == 0`) and remove `lockLeaf` via `dirRoot.Remove(lockLeaf)` (retrying across `windowsRenameBackoffs` on `isTransientRenameError`), returning `(true, nil)`.
         - For non-empty `data`: parse `meta` JSON; if invalid JSON, `meta.OwnerDigest == ""`, `meta.PID <= 0` (preserving `pid=0` script-owned test locks!), `!sameOrEmptyHost(meta.Host, currentHost)`, or `isProcessAliveFunc(meta.PID)`, return `(false, nil)`. Otherwise verify `os.SameFile(fdStat, postSt)` via `dirRoot.Lstat(lockLeaf)` and remove stale `lockLeaf` **strictly inside `dirRoot`** via `dirRoot.Remove(lockLeaf)` (retrying across `windowsRenameBackoffs` on `isTransientRenameError`, treating `fs.ErrNotExist` as `false, nil`), returning `(true, nil)`!
    * Harden `TryRecoverStaleSharedFileLock(lockPath string)` & `acquireSharedFileLock(path string)`:
      1. Validate `parentDir` via `pPre, err := os.Lstat(parentDir)` (`IsDir()`, non-symlink/non-reparse), open `dirRoot, err := os.OpenRoot(parentDir)` (`defer dirRoot.Close()`), capture `dotStat, derr := dirRoot.Stat(".")`, check `verifyPinnedLockParent(parentDir, dotStat)`, and invoke `if testHookAfterLockDirOpenRoot != nil { testHookAfterLockDirOpenRoot(parentDir) }`.
      2. Acquire `rawRelease, gerr := acquireOSLockFileInRoot(dirRoot, lockLeaf+".recover")` (`ErrRecordingActive` -> `(false, nil)` in `TryRecoverStaleSharedFileLock`, `ErrRecordingActive` in `acquireSharedFileLock`), wrap in `var guardOnce sync.Once; releaseGuard := func() { guardOnce.Do(rawRelease) }`, and `defer releaseGuard()`.
      3. In `acquireSharedFileLock` under `releaseGuard`:
         - Check `verifyPinnedLockParent(parentDir, dotStat)` first (returning `ErrPathEscape` with **zero** files created in `outsideDir` if `parentDir` was swapped!).
         - Inspect `dirRoot.Lstat(lockLeaf)`: if `lockLeaf` exists (refusing symlinks/non-regular leaves with `ErrPathEscape`), call `recovered, recErr := tryRecoverStaleSharedFileLockLocked(...)` (returning `recErr` on error or `ErrRecordingActive` if `!recovered`).
         - Pre-marshal complete newline-terminated `metadataBytes := append(metadata, '\n')` in memory, create `lf, err := dirRoot.OpenFile(lockLeaf, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)` (`fs.ErrExist` -> `ErrRecordingActive`), write `metadataBytes` in a single `lf.Write(metadataBytes)` call, call `lf.Sync()`, verify `InspectRegularSingleLinkFile(lf) == nil` (`nlink == 1`) and `lfStat, statErr := lf.Stat()`, and `lf.Close()` (if any step or a final `verifyPinnedLockParent(parentDir, dotStat)` fails, roll back via `if cur, e := dirRoot.Lstat(lockLeaf); e == nil && os.SameFile(lfStat, cur) { _ = dirRoot.Remove(lockLeaf) }` inside `dirRoot` while still holding `releaseGuard`, and return the error!).
         - Release `releaseGuard()` explicitly (`guardOnce` prevents double release), invoke `if testHookOnSharedLockPublished != nil { testHookOnSharedLockPublished(cleanLockPath) }`, and return `&sharedFileLock{path: cleanLockPath, info: lfStat, token: owner}, nil`.
* **Acceptance Criteria**:
  1. `caswrite.go` uses **100% rooted Go `1.24.0` `os.Root` operations** (`acquireOSLockFileInRoot` + `dirRoot.OpenFile`/`Open`/`Lstat`/`Stat`/`Remove` — zero Go 1.25+ `dirRoot.Link`/`Rename`, zero pathname-based `os.OpenFile`/`os.Link`/`os.Rename`/`os.Remove` after `os.OpenRoot`, and zero `syncDirDurable` calls), guarantees `nlink == 1` at every instant, and serializes creation + metadata write + sync under `.recover` so no reader ever observes a `0`-byte or partial lock file.
  2. Swapping `parentDir` with a symlink after `os.OpenRoot(parentDir)` fails closed with `ErrPathEscape` and produces **zero external mutations or artifacts** in the symlink target directory; crashed `0`-byte orphans and dead-PID stale locks recover cleanly inside `dirRoot`, concurrent POSIX holder unlink (`st.Nlink == 0`) never returns false `ErrPathEscape`, and external hard links (`nlink > 1`) fail closed with `ErrPathEscape`.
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
  - **RED (`P-004` compilable non-panicking Go RED stub + deterministic RED roster test)**: Export `ErrVacuousTestRunRefused = errors.New("VACUOUS_TEST_RUN_REFUSED")` and non-panicking stub `func ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error { return nil }` in `internal/ops/verifyrunner.go` (`ComputeWorkspaceTreeDigest` is at **lines 678–715**; `verifyZeroTestsRe` / `validateNonVacuousVerificationOutput` is at **lines 717–773**), plus single RED roster test `TestValidateNonVacuousTestRunCanonicalContract` in `internal/ops/verifyrunner_test.go` asserting vacuous `[no tests to run]` output returns an error satisfying `errors.Is(err, ErrVacuousTestRunRefused)` (`t.Fatalf("239.006-T:TestValidateNonVacuousTestRunCanonicalContract: ...")` in T2 RED without aborting the package binary).
  - **GREEN (`internal/ops/verifyrunner.go`, lines 717–773)**:
    * Implement exported `ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error` with GoDoc comment, returning `nil` when `exitCode != 0` and `fmt.Errorf("%w: no tests executed", ErrVacuousTestRunRefused)` (`"VACUOUS_TEST_RUN_REFUSED: no tests executed"`) when `vacuous && !executed`.
    * Simplify `validateNonVacuousVerificationOutput(stdout, stderr []byte, exitCode int) error` (**lines 722–773**) to delegate to `ValidateNonVacuousTestRun` using dual `%w` wrapping (`fmt.Errorf("%w: %w", ErrVerificationCommandVacuous, err)` so both `errors.Is(err, ErrVerificationCommandVacuous)` and `errors.Is(err, ErrVacuousTestRunRefused)` hold!) while retaining `RunVerificationCommand`'s empty-output check (`strings.TrimSpace(combined) == ""`).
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
  - **RED (`P-004` compilable non-panicking Go RED stub + deterministic RED roster test)**: Export `func EvaluateLineEndingPreflightContext(ctx context.Context, workspace string, paths []string) (LineEndingPreflightReport, error) { return LineEndingPreflightReport{}, nil }` in `internal/gates/line_endings.go` (non-panicking; leaving `EvaluateLineEndingPreflight` and `ValidateNonVacuousTestRun` untouched in T2 so existing `internal/gates` tests stay GREEN!), and add single RED roster test `TestEvaluateLineEndingPreflightWorkerContextCancellationAndOpsDelegation` in `internal/gates/line_endings_test.go` asserting (1) pre-cancelled and mid-scan cancelled `ctx` (via `testHookBeforePreflightLeafLstat` in `readPreflightCandidateFile`, **lines 363–414**, cancelling `ctx` on the 2nd candidate out of 100 tracked files) aborts remaining reads promptly without deadlock and returns an error wrapping `context.Canceled`, and (2) `errors.Is(ValidateNonVacuousTestRun([]byte("0 tests executed\n"), nil, 0), ops.ErrVacuousTestRunRefused)` is `true` (`t.Fatalf("239.007-T:TestEvaluateLineEndingPreflightWorkerContextCancellationAndOpsDelegation: ...")` in T2 RED).
  - **GREEN (`internal/gates/line_endings.go`, lines 141–271 & 416–462)**:
    * Implement `EvaluateLineEndingPreflightContext(ctx context.Context, workspace string, paths []string) (LineEndingPreflightReport, error)`: default `if ctx == nil { ctx = context.Background() }`, check `if err := ctx.Err(); err != nil { return LineEndingPreflightReport{}, fmt.Errorf("line ending preflight: %w", err) }` both **at function entry** (before spawning `git`) and **again right before launching the 8 worker goroutines** (line 141, since `git status` and `git grep` ignore non-zero exit errors), check `if ctx.Err() != nil { return }` at the top of each worker's `for i := range jobs` iteration (**lines 147–148**), and guard `jobs <- i` (**line 268**, inside **lines 141–271**) with:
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
    * Replace `ValidateNonVacuousTestRun` and its regexes in `internal/gates/line_endings.go` (**lines 416–462**) with `return ops.ValidateNonVacuousTestRun(stdout, stderr, exitCode)` and remove the now-redundant `zeroTestsPattern`, `positiveTestsPattern`, `"encoding/json"`, and `"regexp"` imports from `internal/gates/line_endings.go`.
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
  2. Only existing registered template placeholders are used, `TestStartupScriptsAnchorEngramWorkspaceAndGSDPath` (`contracts_test.go`) passes, and `1.1.0` `ClassifyStartupScript` markers (`$enabledSidecars = @(` and `enabled_sidecars=(` plus `DefaultCustomTail` in `internal/startupscript/startupscript.go`) are preserved so updated scripts classify as `current` without modifying `internal/startupscript/startupscript.go` (`P-021 C1` boundary: bumping `StartupScriptContractVersion` `1.1.0 -> 1.2.0` in `internal/startupscript/startupscript.go` so `tune-harness` flags pre-`AGENT_TEMP_DIR` `1.1.0` consumer startup scripts as `known-legacy` is outside `A34432A2` and tracked in **`P-021 C2` stash entry `0E1BD25A`**).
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
  1. **`start.ps1` (lines 60–63; lines 57–59 are `$env:BUN_*`)**:
     - Apply Placement A (`$PSScriptRoot` non-`ReparsePoint` check before `Set-Location -LiteralPath $PSScriptRoot` and `.env.local` non-`ReparsePoint` guard) and Placement B (exact `AGENT_TEMP_DIR` + `GetFullPath` `try/catch` + pre- and post-`New-Item` `ReparsePoint` verification + `TEMP`/`TMP`/`TMPDIR` + Windows 8.3 long-path `GIT_CEILING_DIRECTORIES` containment block from `start.ps1.tmpl` in `239.008-T`), replacing hardcoded `$env:TEMP = Join-Path $workspaceBinDirectory "tmp"` (**lines 60–63**) while preserving dogfood `.bin` `PATH`, `BUN_*` (**lines 57–59**), and local `.bin/*.exe` + `tools/mcp/node_modules/...` checks (also verifying `.bin` and `$env:BUN_INSTALL_CACHE_DIR` are not `ReparsePoint`s before `New-Item`).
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
     - Verify `TestManifestArtifactsPinnedToLFInGitattributes`, `gsd verify-workspace --workspace . --json` (`0` blockers), and candidate-overlay snapshot verification inside `.gsd/runtime/tmp/verify-snapshot-246-S` (overlaying all modified/new candidate files excluding foreign `.mcp.json` & `.gsd/carry-forward.yaml`, recording the candidate snapshot tree digest, building `go build -o .bin/gsd.exe ./cmd/gsd`, and running unfiltered `go test -count=1 ./...` including `TestWorkspaceMCPLocalExecutables` and `TestMCPProjection*`, plus `.\.bin\gsd.exe gate line-endings --base main --json` and `.\.bin\gsd.exe gate pre-review --base main --json` inside the snapshot) without modifying live `.gsd/carry-forward.yaml` or `.mcp.json`.
* **Acceptance Criteria**:
  1. `templates/skills/plan-harden/SKILL.md.tmpl` (when rendered with workspace variables) matches `.github/skills/plan-harden/SKILL.md` byte-for-byte, passes `MD001`/`MD025`/`MD041`, and explicitly enforces the closed `ActionRisk` enum (`low`, `moderate`, `high`, `destructive`), all 5 `ProposedAction` fields, and the closed `ActionResult` enum (`planned`, `approved`, `blocked`, `applied`, `rolled-back`, `abandoned`).
  2. `.gsd/harness-manifest.yaml` records exact canonical LF SHA-256 checksums for `start.ps1`, `start.sh`, and `.github/skills/plan-harden/SKILL.md`.
  3. `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers), `go test -count=1 ./internal/verifyworkspace/... ./internal/gates/...`, and candidate-overlay snapshot-verified `go build -o .bin/gsd.exe ./cmd/gsd`, `.\.bin\gsd.exe gate pre-review --base main --json` (`0` findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01`), and `go test -count=1 ./...` all pass.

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
| `U2` (`239.002-T`) | Truncated/empty/duplicate-key `SHA256SUMS` or `.TrimStart('*', './')` runtime crash at line 393; unvalidated REST `tag_name`; mutating `.autoharness` before `Fetch-GitHubReleasePackage` / `SHA256SUMS` verification succeeds (leaving `.autoharness` half-migrated) or pre-creating `.gsd` before Step 1 (bypassing `git mv .autoharness .gsd`); live network/repo writes in RED. | Compilable `Read-ValidatedReleaseSha256Sums` RED stub + isolated `t.TempDir()` non-skipping RED fixture; strict `SHA256SUMS` line regex replacing lines 386–405 (preserving lines 407–419); `$ReleaseRepo` & REST `$resolvedTag` regex validation; Step 0 pre-scans `.autoharness` for reparse points and stages download in workspace-contained `.gsd-migrate-tmp-$PID` **before** Step 1 mutates `.autoharness`, relocating into `.gsd/runtime/tmp` after Step 1; `try/finally` cleanup. |
| `U3` (`239.003-T`) | Symlink or Windows directory junction under `templates/skills`, `.github/skills`, or `.github/agents` (in `workspacePath` OR directory-backed `gsdHome`) fools `os.Stat` / `home.Exists` / `WalkDir`, or unclosed `*os.Root` directory handles block Windows `t.TempDir()` cleanup. | Traverse both `workspacePath` and directory-backed `home` (`!home.IsZip()` via `home.SourcePath()`) from `os.OpenRoot` closing every intermediate `*os.Root` handle, verify `ops.InspectRegularSingleLinkFile`, check `backlogroot.IsSymlinkOrReparsePoint` across all skill/agent dirs, skip benign regular `.keep` files in `installedSkillSet`, and capture `P-021 C2` stash `266FA048` for general `internal/bundle/bundle.go` `Exists`/`List`. |
| `U4` (`239.004-T`) | Double `release()` touches a closed Windows `HANDLE` (`reviewlock_windows.go:108-116`) or unlinks a reused Linux inode (`reviewlock_unix.go:77-84`); directory ACL `errorAccessDenied` (`reviewlock_windows.go:48-89`) misreports `ErrRecordingActive`; pathname-based `.recover` lock resolves outside swapped parent dir. | Wrap `release` in `sync.Once` in both `reviewlock_windows.go` and `reviewlock_unix.go`, check `os.SameFile(fdStat, pathStat)` before `os.Remove`, distinguish parent-dir ACL / absent-leaf `errorAccessDenied` with case-sensitive safety, and expose handle-relative `acquireOSLockFileInRoot(dirRoot, lockLeaf)`. |
| `U5` (`239.005-T`) | `OpenFile(O_CREATE, O_EXCL)` exposes `0`-byte lock metadata; Go 1.24 `os.Root` lacks `Link`/`Rename` (added in Go 1.25); pathname `os.Link`/`acquireOSLockFile` traverses swapped `parentDir` or leaves `nlink == 2`; `syncDirDurable` breaks `syncParentDir` `calls == 2` tests; POSIX holder unlink drops open `fd` `st.Nlink` to `0`. | Use 100% rooted Go 1.24 `os.Root` operations (`acquireOSLockFileInRoot(dirRoot, lockLeaf+".recover")` + `dirRoot.OpenFile`/`Open`/`Lstat`/`Remove`, zero pathname mutations, zero external artifacts on parent swap, `nlink == 1` at every instant, crashed `0`-byte orphan recovery under `.recover`, POSIX `st.Nlink == 0` tolerance, and zero `syncDirDurable` calls). |
| `U6` & `U7` (`239.006-T`, `239.007-T`) | Unrecovered `panic(...)` RED stubs abort `go test ./...` (`P-004`); worker early exit deadlocks `jobs <- i` (`line_endings.go:268`); single `%v` loses `ErrVacuousTestRunRefused` in `errors.Is`. | Use non-panicking Go RED stubs across `U1`..`U7`, check `ctx.Err()` at entry and pre-fanout, guard `jobs <- i` with `select { case <-ctx.Done(): ... }`, and wrap with `%w: %w` in `validateNonVacuousVerificationOutput` (`verifyrunner.go:722-773`). |
| `U8`–`U10` (`239.008-T`..`239.010-T`) | Re-evaluating `dirname "${BASH_SOURCE[0]}"` after `cd "$script_dir"` fails out-of-directory `start.sh` invocations; PowerShell `GetFullPath` throws on `<` or `>`; Windows 8.3 `%TEMP%` (`RUNNER~1`) bypasses `GIT_CEILING_DIRECTORIES`; Go classifier version bump outside `A34432A2`. | Validate workspace root & `cd -P` once at script entry before `.env.local`, wrap `GetFullPath` in `try/catch`, verify non-reparse segments before & after `New-Item`, append Windows long-path ceiling resolution, preserve `1.1.0` `ClassifyStartupScript` markers, and track `startupscript.go` `1.2.0` legacy bump in `P-021 C2` stash `0E1BD25A`. |
| `U11` (`239.011-T`) | `U11` running before `U2`/`U3`/`U5`/`U7`, template/mirror heading mismatch (`##` vs `#`), or plain `HEAD` snapshot clone missing uncommitted candidate edits and gitignored `.bin/gsd.exe`. | Make `U11` depend on `U2`, `U3`, `U5`, `U7`, `U9`, and `U10`, align `# Plan Hardening` heading, refresh all 3 manifest checksums, overlay uncommitted candidate files (excluding foreign `.mcp.json` & `.gsd/carry-forward.yaml`), record candidate tree digest, and run `go build -o .bin/gsd.exe ./cmd/gsd` inside `.gsd/runtime/tmp/verify-snapshot-246-S`. |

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
  - `plan-review` MUST dispatch the 4 required specialist personas (`Architecture Strategist`, `Scope Boundary Auditor`, `Constitution Reviewer`, `Security Lens Reviewer`) PLUS `rubber-duck` (`dispatch_mode: multi-agent`), record the result atomically via `.\.bin\gsd.exe op review record-result` (`docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md`), and emit literal `dispatch_mode:` and `decision:` markers. Any persona tool unavailability must be declared explicitly as `single-agent-declared-degradation` or `same-model-declared-degradation` before harvest (`P-012`).
- **Runtime Verification & Prechecks (for `Ship` at Step 0.5 / T2 / T3 / Step 4 / Step 5)**:
  - Environment prechecks: capture the worktree baseline at `pre_claim` via `.\.bin\gsd.exe gate pipeline-topology --workspace . --mode agent --shipment 246-S --phase pre_claim --capture-baseline --json` so `.gsd/worktree-baseline.json` records foreign `.mcp.json` (and any `references/*` paths) while `.gsd/carry-forward.yaml` and `.mcp.json` remain untouched in the live worktree; set `GOTMPDIR`, `TEMP`, `TMP`, and `GOCACHE` inside workspace containment during `go test`/`go build`/`go vet`; for canonical T2 RED, T3 GREEN, and Step 5 whole-suite + CLI verification, execute the Section 1.1 **Candidate-Overlay Snapshot Procedure** inside `.gsd/runtime/tmp/verify-snapshot-246-S` (overlaying all modified/new candidate files excluding `.mcp.json` and `.gsd/carry-forward.yaml`, recording the candidate snapshot tree digest, and building `go build -o .bin/gsd.exe ./cmd/gsd` inside the snapshot).
  - Required runtime probes: `go run ./cmd/gsd --help`, `.\.bin\gsd.exe version --no-update-check`, `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations), `.\.bin\gsd.exe gate pre-review --base main --json` (`0` findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01` in candidate-overlay snapshot), and `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers).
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
   - `239.011-T`: `.\.bin\gsd.exe verify-workspace --workspace . --json`, `go test -count=1 ./internal/verifyworkspace/... ./internal/gates/...`, plus candidate-overlay snapshot `go build -o .bin/gsd.exe ./cmd/gsd`, `go test -count=1 ./...` (including `TestWorkspaceMCPLocalExecutables` and `TestMCPProjection*`), and `.\.bin\gsd.exe gate pre-review --base main --json` (`0` findings)
2. **Shipment-Level Pre-PR Gates (executed by `Ship`)**:
   - `.\.bin\gsd.exe gate pipeline-topology --workspace . --mode agent --shipment 246-S --phase pre_claim --capture-baseline --json` (at `pre_claim`, followed by `post_claim` and `lifecycle` topology checks)
   - `go build ./...` and `go vet ./...` (Windows and `GOOS=linux`)
   - `golangci-lint run` (Windows and `GOOS=linux`, `0` issues)
   - `go test -count=1 ./...` (verified both in worktree for non-`.mcp.json` packages and in complete unfiltered mode including `TestWorkspaceMCPLocalExecutables` and `TestMCPProjection*` inside `.gsd/runtime/tmp/verify-snapshot-246-S` with candidate working-tree edits overlaid, candidate tree digest recorded, `go build -o .bin/gsd.exe ./cmd/gsd` built inside the snapshot, and `.mcp.json` & `.gsd/carry-forward.yaml` kept at committed `main` HEAD)
   - `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations)
   - `.\.bin\gsd.exe gate pre-review --base main --json` (`0` findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01`)
   - `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers)
   - `scripts/markdownlint-changed.ps1` (`0` issues)

## Plan Review

* `dispatch_mode: multi-agent`
* `decision: PASS`
* Review pass 3: **PASS** (plan revision 3; `P0=0, P1=0` across `Architecture Strategist`, `Scope Boundary Auditor`, `Constitution Reviewer`, `Security Lens Reviewer`, and `rubber-duck`). Plan hardening required: `yes` (`satisfied` in Section 4). See `docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review.md` and `docs/reviews/2026-11-20-option1-wave1-post245s-stabilization-and-startup-temp-containment-plan-review-attempt-03.md`.
