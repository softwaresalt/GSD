---
title: "Option 1 Deliberation: Workflow Efficiency Wave 3B (EF9402A4 R1/R4/R6/R19), Pre-Push In-Repo Temp Containment (A34432A2, B99B661D), and Post-243-S/244-S Fast-Follow Stabilization (6EE60109, DF95BC45, B1F86C75, 0A2BA2DE, 6E3E768E, 50F5C620)"
description: "Stage deliberation synthesizing Option 1 (Feature 238-F / Shipment 245-S): migrating legacy DiscoverChangedFiles callers to DiscoverChangedFilesStrict (6EE60109), fixing CompletionPhase stashAppendProblem reachability and hardening TakeSnapshot/fingerprintedEntry directory symlink and check-then-open containment (DF95BC45), hardening EvaluateLineEndingPreflight, acquireOSLockFile, and CaptureFilePreState (B1F86C75), hardening deploy.ResolveReleaseTag and deploy.downloadFile URL/semver/redirect/size bounds (0A2BA2DE), repairing install-harness Status Variables table split, Step 4.4 gsd-dark-mode verification, and install-harness.prompt.md wording with manifest checksums (6E3E768E, 50F5C620), routing pre-push hooks and templates through in-repo AGENT_TEMP_DIR and GIT_CEILING_DIRECTORIES containment (A34432A2, B99B661D), and delivering EF9402A4 Wave 3B (R1 UTC phase spans, R6+R19 6-category fault classifier and external counter/token authority, and R4 reusable non-vacuous verification runner with panic/stack-trace fidelity)."
topic: "How should gsd stage Option 1 (Feature 238-F / Shipment 245-S) combining Post-243-S/244-S Fast-Follow Stabilization (6EE60109, DF95BC45, B1F86C75, 0A2BA2DE, 6E3E768E, 50F5C620), Pre-Push In-Repo Temp Containment (A34432A2, B99B661D), and EF9402A4 Wave 3B (R1, R4, R6, R19) with strict width isolation (<=3 files per task, zero inter-task file overlap, and zero overlap with carried-forward files)?"
depth: "standard"
decision_status: "decided"
promoted_to: "plan"
doc_type: decision
date: "2026-11-16"
source_stash:
  - "EF9402A4"
  - "A34432A2"
  - "B99B661D"
  - "6EE60109"
  - "DF95BC45"
  - "B1F86C75"
  - "0A2BA2DE"
  - "6E3E768E"
  - "50F5C620"
linked_artifacts:
  - "docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md"
  - "docs/decisions/2026-11-16-option2-workflow-efficiency-wave3a-and-lock-containment-deliberation.md"
  - "docs/plans/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-plan.md"
  - "docs/reviews/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-plan-review.md"
  - "docs/closure/243-S-236-F-post-merge-closure.md"
  - "docs/closure/244-S-237-F-post-merge-closure.md"
  - "docs/closure/runtime-verification-244-s-2026-11-16.md"
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
tags:
  - "ef9402a4"
  - "a34432a2"
  - "b99b661d"
  - "6ee60109"
  - "df95bc45"
  - "b1f86c75"
  - "0a2ba2de"
  - "6e3e768e"
  - "50f5c620"
  - "phasespan"
  - "fault-classifier"
  - "verifyrunner"
  - "pre-push"
  - "p-021"
---

# Option 1 Deliberation: Workflow Efficiency Wave 3B (`EF9402A4` `R1`/`R4`/`R6`/`R19`), Pre-Push Temp Containment (`A34432A2`, `B99B661D`), and Post-`243-S`/`244-S` Stabilization (`238-F` / `245-S`)

## 1. Context & Problem Frame

With Shipment `244-S` (`237-F`) merged in PR #107 (`ccd9d6597c2322654e93e1dbebe90d361f99e84b`, `last_code_affecting_head` `b071a85317d36c16e3f334637600bddefb3c9baa`, reviewed feature head `f8021ad52f19937bd20200fdc6f9a7acba174c6c`), closed in `docs/closure/244-S-237-F-post-merge-closure.md` (`closure_status: READY`, `compaction_status: done`), and archived as `shipped`, the dark-factory pipeline (`DARK_MODE_ACTIVE`, P-017) advances to **Option 1 (`Feature 238-F` / `Shipment 245-S`, wired with an explicit `blocks` dependency on `244-S`)**.

Option 1 unites two cohesive tracks into a single 11-task release unit (`238.001-T`..`238.011-T`, `<= 3` files per task, zero inter-task file overlap):

1. **Track 1 — Post-`243-S` & Post-`244-S` Fast-Follow Stabilization (`6EE60109`, `DF95BC45`, `B1F86C75`, `0A2BA2DE`, `6E3E768E`, `50F5C620`)**:
   - **`6EE60109` (`medium/bug`) — Migrate Legacy `DiscoverChangedFiles` Callers to `DiscoverChangedFilesStrict` / `DiscoverChangedFilesSinceBase`**:
     * In `internal/testgraph/testgraph.go` (`RunSelective`, line 1042) and `internal/cli/cli.go` (`runGatePreReview` at line 1179 and `runTestGraph` `case "select":` at line 4014), legacy `gates.DiscoverChangedFiles` calls run `git diff --name-only <baseRef>` without `validateGitRevisionRef`, `!IsOptionLike`, `--` pathspec separator, NUL (`-z`) delimiter, `core.quotepath=false`, or `SanitizedGitEnv()`, and silently return `nil` on Git errors (failing open!). Migrating all three call sites to `gates.DiscoverChangedFilesStrict` / `gates.DiscoverChangedFilesSinceBase` (and setting `cmd.Env = gates.SanitizedGitEnv()` on `RunSelective`'s selective runner `exec.CommandContext`) makes selective test discovery and `gsd gate pre-review --base` fail closed on invalid base refs, Git errors, or unsafe paths.
   - **`DF95BC45` (`medium/bug`) — `docsonlycheck` `CompletionPhase` `stashAppendProblem` Reachability & `TakeSnapshot` / `fingerprintedEntry` Directory Symlink and Check-Then-Open Containment**:
     * In `internal/docsonlycheck/docsonlycheck.go`, `isPartAAllowedPath(rel, backlogRoot)` (line 1365) includes `rel == backlogRoot+"/stash.jsonl"`, and `CompletionPhase` (lines 1589–1594) executes `continue` whenever `isPartAAllowedPath(p, backlogRoot)` is true and `stash.jsonl` is a regular file — rendering `else if p == backlogRoot+"/stash.jsonl"` (`stashAppendProblem(repoRoot, p, byPath)` at line 1648) completely unreachable for regular files! Removing `rel == backlogRoot+"/stash.jsonl"` from `isPartAAllowedPath` restores reachability of `stashAppendProblem` so `CompletionPhase` enforces append-only `DEFERRED SCOPE EXPANSION` JSONL validation on `<backlogRoot>/stash.jsonl`.
     * Furthermore, `worktreeEntry` (line 333) only checks `backlogroot.IsSymlinkOrReparsePoint(fullPath)` on the leaf without checking intermediate parent directories (`linkInPath`), `fingerprintedEntry` (line 447) reads `fullPath` without `linkInPath` or handle-bound `os.SameFile` checks, and `ReadManifestIDs`, `currentCopies`, `taskParent`, and `stashAppendProblem` perform separate `Lstat`/`Stat` and `os.ReadFile` calls (`stashAppendProblem` line 1084 even uses `os.Stat`). Adding a shared handle-bound reader `readRegularWorktreeFile(root, rel string)` that enforces `linkInPath(root, rel)`, `os.Lstat`, handle `f.Stat()`, and pre/post-read `os.SameFile` closes intermediate-directory symlink escapes and check-then-open TOCTOU windows across `TakeSnapshot`, `worktreeEntry`, `fingerprintedEntry`, `ReadManifestIDs`, `currentCopies`, `taskParent`, and `stashAppendProblem`.
   - **`B1F86C75` (`low/task`) — Harden `EvaluateLineEndingPreflight`, `acquireOSLockFile`, and `CaptureFilePreState`**:
     * Part A (`internal/gates/line_endings.go` + `internal/gates/line_endings_test.go`): set `cmd.Env = SanitizedGitEnv()` on all three `git` commands in `EvaluateLineEndingPreflight` (`git ls-files`, `git status`, `git grep`, lines 90–116) and replace `os.ReadFile(full)` in the worker loop with a handle-bound `readWorkspaceFileSameFile` helper verifying `!pathNoLinks(root, p)`, `os.Lstat(full)` regular-file status, `f.Stat()` `os.SameFile(lstatInfo, fStatInfo)`, and post-read `os.Lstat(full)` `os.SameFile(fStatInfo, postInfo)`.
     * Part B (`internal/ops/reviewlock_windows.go` + `internal/ops/caswrite.go` + `internal/ops/caswrite_test.go`): in `acquireOSLockFile` (`internal/ops/reviewlock_windows.go:62`), retry transient `errorSharingViolation` (`syscall.Errno(32)`) within the bounded `lockOpenAttempts` retry loop (`32 * 2ms = 64ms`) before returning `ErrRecordingActive` if the lock remains held across the window; and in `CaptureFilePreState` (`internal/ops/caswrite.go:51`), open the target leaf through `os.OpenRoot(filepath.Dir(path))` + `openContainedLeafReadOnly` (`O_RDONLY` with `O_NONBLOCK` on Unix) + `InspectRegularSingleLinkFile(f)` (rejecting hard-linked `nlink > 1` or reparse-point targets with `ErrPathEscape`) + pre/post `os.SameFile`.
   - **`0A2BA2DE` (`medium/bug`) — `deploy.ResolveReleaseTag` & `deploy.downloadFile` URL, Semver & Redirect/Size Hardening**:
     * In `internal/deploy/deploy.go` (`ResolveReleaseTag` lines 147–214, `downloadFile` lines 1263–1285), validate `baseURL` and download URLs via `validateReleaseEndpointURL` (`net/url.Parse`, requiring `https` or loopback `http://127.0.0.1` / `http://localhost` / `http://[::1]`, rejecting userinfo, query strings, or fragments), call `bundle.NormalizeSemver` before `bundle.IsValidSemver` on remote tag responses, and replace `http.DefaultClient.Do` in `downloadFile` with a bounded client enforcing `CheckRedirect` (refusing HTTPS-to-HTTP downgrades and validating every redirect hop with `validateReleaseEndpointURL`) and an `io.LimitReader` response size cap (`maxDownloadFileBytes`).
   - **`6E3E768E` & `50F5C620` (`low/task`) — `install-harness` Table Split, Step 4.4 `gsd-dark-mode` Verification & Prompt Wording Alignment + Manifest Checksums**:
     * In `.github/skills/install-harness/SKILL.md`, repair the missing Markdown table header under `**Status Variables**` at line 265 and extend Step 4.4 item 8 (`Dark factory verification`, lines 1729–1738) to verify `gsd-dark-mode/SKILL.md` and `gsd-dark-mode.prompt.md` alongside `feature-flow-dark.prompt.md`; in `.github/prompts/install-harness.prompt.md:16`, update `'all 14 remaining template skills'` to `'all remaining core template skills'`; and in `.gsd/harness-manifest.yaml`, refresh the LF SHA-256 checksums for `.github/skills/install-harness/SKILL.md` and `.github/prompts/install-harness.prompt.md`.

2. **Track 2 — Pre-Push Hook In-Repo Temp-Dir Containment (`A34432A2`, `B99B661D`) & `EF9402A4` Wave 3B (`R1`, `R4`, `R6`, `R19`)**:
   - **`A34432A2` & `B99B661D` (`medium/task` & `medium/bug`) — Pre-Push Hook & Template In-Repo `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` Containment**:
     * `start.ps1` already sets `$env:TEMP = Join-Path $workspaceBinDirectory "tmp"`, `$env:TMP = $env:TEMP`, `$env:TMPDIR = $env:TEMP` (lines 58–60). What remains open from `B99B661D` and `A34432A2` (and compound learning `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md`) is that `.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, `templates/scripts/pre-push-quality-gates.ps1.tmpl`, and `templates/scripts/pre-push-quality-gates.sh.tmpl` inherit the caller's `TEMP`/`TMP`/`TMPDIR`, causing `git push` quality-gate test runs to write transient temp dirs outside the worktree (Principle IV violation) or fail tests that assert non-git temp directories unless `GIT_CEILING_DIRECTORIES` includes the in-repo temp directory itself.
     * In all four scripts (`.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, `templates/scripts/pre-push-quality-gates.ps1.tmpl`, `templates/scripts/pre-push-quality-gates.sh.tmpl`), resolve `AGENT_TEMP_DIR` (defaulting to `<repo_root>/.gsd/runtime/tmp` or resetting to `<repo_root>/.gsd/runtime/tmp` if an inherited `AGENT_TEMP_DIR` is outside `<repo_root>` or is a symlink/reparse point), create the directory before any gate runs, export `AGENT_TEMP_DIR`, `TEMP`, `TMP`, and `TMPDIR` to that path, and append `AGENT_TEMP_DIR` to `GIT_CEILING_DIRECTORIES` (using `;` on Windows PowerShell and `:` on POSIX Bash), with full behavioral and contract tests in `internal/startupscript/pre_push_temp_containment_test.go`.
   - **`EF9402A4` Wave 3B (`R1`, `R4`, `R6`, `R19`) — Telemetry Phase Spans, 6-Category Fault Classifier & External Counter/Token Authority, and Reusable Verification Runner**:
     * **`R1` (`internal/telemetry/phasespan.go` + `internal/telemetry/phasespan_test.go`)**: Machine-readable UTC phase and command/reviewer span recorder (`PhaseSpan`, `PhaseName` 10-state enum `intake`, `planning`, `harness`, `implementation`, `tests`, `reviews`, `remediation`, `coordination`, `blocked`, `suspended`; `ValidateContiguousPhaseSpans` confirming non-overlapping contiguous phase totals equal the tranche span with `0s` overlap error; explicit `"unknown"` for unmeasured `active_cpu_ms` and `token_count`; mandatory 40/64-hex `head_sha` and non-empty `command_or_reviewer_id`; atomic LF-normalized persistence).
     * **`R6` + `R19` (`internal/gates/fault_classifier.go` + `internal/gates/fault_classifier_test.go`)**: Deterministic 6-category execution fault classifier (`FaultCategory`: `business_logic_red`, `harness_defect`, `env_prelaunch_fault`, `lock_or_permission_conflict`, `state_ownership_violation`, `policy_or_cadence_block`; `ClassifyExecutionFault`) AND durable external attempt-counter & capability-token authority (`VerificationCounterStore` persisted atomically via `ops.CASWriteWithBackoff` under `.gsd/runtime/verification-counters.json` with `head_sha`, `scope`, `token` SHA-256 digest binding, monotonic `attempt_ordinal`, `full_suite_attempts` that **do not increment** on `env_prelaunch_fault` or preflight `LF` failure, fail-closed token replay / `head_sha` / `scope` mismatch rejection, and deterministic halt before a 4th consecutive identical error).
     * **`R4` (`internal/ops/verifyrunner.go` + `internal/ops/verifyrunner_test.go`)**: Reusable workspace verification runner (`RunVerificationCommand`, `VerificationReceipt` schema `"1.0.0"`) built on `ExecFixedArgv` that rejects vacuous test commands (`[no tests to run]`, `testing: warning: no tests to run`, `[no test files]`, `0 tests executed/run/passed`), captures child-process panics and non-zero exits with `100%` stack-trace fidelity (`panic:` / `goroutine ` detection and stack-preserving bounded log retention), and binds the receipt to the active `tree_digest` and `head_sha`.

### 1.1 Carry-Forward Directive for Pre-Release `docline` Migration Files (`P-011` / `P-017`)

The working tree currently has 3 modified tracked files from the pre-release `docline` migration verification:
- `internal/verifyworkspace/skillrefs.go`
- `internal/verifyworkspace/skillrefs_test.go`
- `scripts/convert-to-gsd.ps1`

Per explicit operator direction (`"Carry changes into the next feature branch and commit into that branch."`):
1. None of the 11 tasks (`238.001-T`..`238.011-T`) touches, reverts, or lists `internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`, or `scripts/convert-to-gsd.ps1` in its `## File Budget`. Thus `.gsd/worktree-baseline.json` `ForeignPaths` has **zero intersection** with any task's `## File Budget` during `pre_claim` and `leaf-diff`.
2. `Ship` is explicitly authorized and instructed to carry `internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`, and `scripts/convert-to-gsd.ps1` into the `245-S` feature branch, commit them as an isolated literal-pathspec commit after leaf task execution completes (`git --literal-pathspecs add -- internal/verifyworkspace/skillrefs.go internal/verifyworkspace/skillrefs_test.go scripts/convert-to-gsd.ps1` && `git --literal-pathspecs commit ... -- internal/verifyworkspace/skillrefs.go internal/verifyworkspace/skillrefs_test.go scripts/convert-to-gsd.ps1`), and re-capture `.gsd/worktree-baseline.json` via `.\.bin\gsd.exe gate pipeline-topology --mode agent --shipment 245-S --phase lifecycle --capture-baseline --json`.

---

## 2. `grill-me` Phase 0 Dark-Factory Crystallized Intent (`GRILL_ME_INTENT_CRYSTALLIZED`)

Under `DARK_MODE_ACTIVE` (`P-017`) with an AFK operator, `grill-me` Phase 0 evaluates whether any un-inferrable architectural, destructive, or security boundary blocks planning, and resolves the `EF9402A4` Wave 3B design questions from repository evidence:

1. **External Counter & Token Authority Storage Seam (`R6` Open Question 2)**:
   - *Grounded resolution*: In `GSD`, runtime gate and lock state lives under `.gsd/runtime/` (gitignored in `.gitignore:29`), and `ops.CASWriteWithBackoff` (`internal/ops/caswrite.go`) provides cross-process lock-serialized (`acquireSharedFileLock` + `TryRecoverStaleSharedFileLock`), handle-verified (`CaptureFilePreState` with `InspectRegularSingleLinkFile`), atomic LF-normalized persistence. Therefore, `.gsd/runtime/verification-counters.json` managed via `ops.CASWriteWithBackoff` is the zero-dependency, crash-safe storage seam for `VerificationCounterStore`.
2. **Provisional Benchmark Targets (`R14`, `R18` Open Question 3)**:
   - *Grounded resolution*: Per `EF9402A4` spec (`docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md:208–221`), `<= 30s` cached LF preflight and `<= 5%` instrumentation overhead are recorded as non-waiving provisional benchmark targets that emit telemetry fields (`ElapsedMS`, `DurationMs`) and never auto-waive quality gates.
3. **Pre-Push Hook `AGENT_TEMP_DIR` Default & Containment (`A34432A2`, `B99B661D`)**:
   - *Grounded resolution*: Default `AGENT_TEMP_DIR` inside `.githooks/pre-push.{ps1,sh}` and `templates/scripts/pre-push-quality-gates.{ps1,sh}.tmpl` to `<repo_root>/.gsd/runtime/tmp` (already gitignored by `.gsd/runtime/` in `.gitignore`), validate that any caller-supplied `AGENT_TEMP_DIR` resolves inside `<repo_root>` without symlinks/reparse points (falling back to `<repo_root>/.gsd/runtime/tmp` if outside `<repo_root>`), create the directory before running any gate, export `TEMP`/`TMP`/`TMPDIR` to `AGENT_TEMP_DIR`, and append `AGENT_TEMP_DIR` to `GIT_CEILING_DIRECTORIES`.

```text
GRILL_ME_INTENT_CRYSTALLIZED
- Scope: Option 1 -> Feature 238-F / Shipment 245-S (blocks on 244-S)
- Consumed & Archived Stash IDs (8): A34432A2, B99B661D, 6EE60109, DF95BC45, B1F86C75, 0A2BA2DE, 6E3E768E, 50F5C620
- Living Epic Tracker (1, retained ACTIVE): EF9402A4 (Wave 3B: R1, R4, R6, R19)
- Carried-Forward Files (3, zero task overlap): internal/verifyworkspace/skillrefs.go, internal/verifyworkspace/skillrefs_test.go, scripts/convert-to-gsd.ps1
- Width & Overlap Constraint: 11 tasks (238.001-T..238.011-T), <= 3 files/task, 26 total files == 26 unique files (0 overlap)
```

---

## 3. P-021 C5/C6 Triage: Unconditional Duplicate Detection (A) & Late-Identifier Reconciliation (B)

Per `_stage.agent.md` Step 1 (`Deferred-Expansion Triage Obligations`, P-021 C5/C6), Stage executed both mandatory obligations across all 9 scoped entries (`EF9402A4`, `A34432A2`, `B99B661D`, `6EE60109`, `DF95BC45`, `B1F86C75`, `0A2BA2DE`, `6E3E768E`, `50F5C620`).

### 3.1 Obligation (A): Unconditional Duplicate Scan Outcome (`CLEAN DUPLICATE SCAN`)

Stage scanned all **340 active entries** in `.backlogit/stash.jsonl` and all **191 archived entries** in `.backlogit/archive/stash.jsonl` at pre-harvest triage (**531 total stash records**; after archiving the 8 fully-consumed entries `A34432A2`, `B99B661D`, `6EE60109`, `DF95BC45`, `B1F86C75`, `0A2BA2DE`, `6E3E768E`, and `50F5C620` in Step 5.6 while keeping `EF9402A4` active, the post-harvest counts are **332 active entries** and **199 archived entries**, still **531 total stash records**). Every entry in scope is a distinct expansion (with `A34432A2` and `B99B661D` paired as two complementary halves of in-repo temp containment and `6E3E768E` and `50F5C620` paired as complementary `install-harness` skill/prompt updates) with **zero unarchived duplicates found (`CLEAN DUPLICATE SCAN`)**:

| Stash ID | Kind / Priority | Nearest Neighbor(s) Examined | Duplicate Scan Outcome & Disposition |
|---|---|---|---|
| `EF9402A4` | `epic` / `high` | `DEF97955` (archived in `236-S`) | **CLEAN DUPLICATE SCAN** — Canonical `R1`–`R19` workflow-efficiency epic. Wave 3B delivers `R1`, `R4`, `R6`, and `R19` in `245-S` (`238.009-T`..`238.011-T`). **Retained ACTIVE** in `.backlogit/stash.jsonl` for remaining `R2`, `R3`, `R7`–`R10`, `R17`, `R18`. |
| `A34432A2` | `task` / `medium` | `B99B661D` (paired in-scope), `7E1BC498` (`195-S`) | **CLEAN DUPLICATE SCAN** — Paired with `B99B661D`; `start.ps1` already sets `.bin/tmp`, and `238.007-T`..`238.008-T` complete the pre-push hook/template `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` reroute and contract tests. Consumed & archived in `245-S`. |
| `B99B661D` | `bug` / `medium` | `A34432A2` (paired in-scope) | **CLEAN DUPLICATE SCAN** — Paired with `A34432A2` in `238.007-T`..`238.008-T`. Consumed & archived in `245-S`. |
| `6EE60109` | `bug` / `medium` | `237.010-T` / `237.011-T` (`244-S`) | **CLEAN DUPLICATE SCAN** — Migrates legacy `DiscoverChangedFiles` callers (`testgraph.RunSelective`, `gsd test-graph select --base`, `runGatePreReview`) to `DiscoverChangedFilesStrict` / `DiscoverChangedFilesSinceBase` in `238.001-T`. Consumed & archived in `245-S`. |
| `DF95BC45` | `bug` / `medium` | `3097EAF1` (archived in `244-S`), `3B787D6C` (`229-S`) | **CLEAN DUPLICATE SCAN** — Fixes `CompletionPhase` `isPartAAllowedPath` reachability of `stashAppendProblem` and hardens `TakeSnapshot` / `worktreeEntry` / `fingerprintedEntry` / backlog reads against directory symlinks and check-then-open TOCTOU in `238.002-T`. Consumed & archived in `245-S`. |
| `B1F86C75` | `task` / `low` | `F6580E6A` (archived in `244-S`), `2B1DF5D6` (`225-S`) | **CLEAN DUPLICATE SCAN** — Hardens `EvaluateLineEndingPreflight` (`SanitizedGitEnv` + `os.SameFile` reads) in `238.003-T` and `acquireOSLockFile` (`ERROR_SHARING_VIOLATION` retry) + `CaptureFilePreState` (`InspectRegularSingleLinkFile`) in `238.004-T`. Consumed & archived in `245-S`. |
| `0A2BA2DE` | `bug` / `medium` | `9B32E5B0` (`219-S`), `00EAD67D` (archived in `243-S`) | **CLEAN DUPLICATE SCAN** — Hardens `deploy.ResolveReleaseTag` and `deploy.downloadFile` URL validation, `NormalizeSemver`, `CheckRedirect` HTTPS downgrade refusal, and `io.LimitReader` cap in `238.005-T`. Consumed & archived in `245-S`. |
| `6E3E768E` | `task` / `low` | `60FD0764` (archived in `243-S`), `50F5C620` (paired in-scope) | **CLEAN DUPLICATE SCAN** — Repairs `Status Variables` table header split at `.github/skills/install-harness/SKILL.md:265` and extends Step 4.4 item 8 dark-factory verification in `238.006-T`. Consumed & archived in `245-S`. |
| `50F5C620` | `task` / `low` | `6E3E768E` (paired in-scope) | **CLEAN DUPLICATE SCAN** — Updates `.github/prompts/install-harness.prompt.md:16` (`'all 14 remaining template skills'` -> `'all remaining core template skills'`) and refreshes `.gsd/harness-manifest.yaml` checksums in `238.006-T`. Consumed & archived in `245-S`. |

### 3.2 Obligation (B): Late-Identifier Reconciliation Outcome

Stage reconciled the three `244-S` follow-up DSE entries (`6EE60109`, `DF95BC45`, `B1F86C75`) in place via `backlogit stash edit` from `docs/closure/244-S-237-F-post-merge-closure.md` and `docs/closure/runtime-verification-244-s-2026-11-16.md` (having previously reconciled `0A2BA2DE`, `6E3E768E`, and `50F5C620` from `docs/closure/243-S-236-F-post-merge-closure.md`):

| Stash ID | Originating Task / Feature / Shipment | Recovered PR & Commit Provenance | Review Thread ID | Reconciliation Status |
|---|---|---|---|---|
| `6EE60109` | `237.010-T, 237.011-T` / `237-F` / `244-S` | `pr=#107` (merge `ccd9d6597c2322654e93e1dbebe90d361f99e84b`, `last_code_affecting_head` `b071a85317d36c16e3f334637600bddefb3c9baa`, reviewed head `f8021ad52f19937bd20200fdc6f9a7acba174c6c`) | `N/A` (no late identifier found — pre-PR local review) | `DISCOVERY-STATUS: RECONCILED` (updated in place via `backlogit stash edit`) |
| `DF95BC45` | `237.005-T` / `237-F` / `244-S` | `pr=#107` (merge `ccd9d6597c2322654e93e1dbebe90d361f99e84b`, `last_code_affecting_head` `b071a85317d36c16e3f334637600bddefb3c9baa`, reviewed head `f8021ad52f19937bd20200fdc6f9a7acba174c6c`) | `N/A` (no late identifier found — pre-PR local review) | `DISCOVERY-STATUS: RECONCILED` (updated in place via `backlogit stash edit`) |
| `B1F86C75` | `237.001-T, 237.010-T` / `237-F` / `244-S` | `pr=#107` (merge `ccd9d6597c2322654e93e1dbebe90d361f99e84b`, `last_code_affecting_head` `b071a85317d36c16e3f334637600bddefb3c9baa`, reviewed head `f8021ad52f19937bd20200fdc6f9a7acba174c6c`) | `N/A` (no late identifier found — pre-PR local review) | `DISCOVERY-STATUS: RECONCILED` (updated in place via `backlogit stash edit`) |
| `0A2BA2DE` | `236.002-T` / `236-F` / `243-S` | `pr=#104` (merge `05134134fc3fc69980a93feab471e189529f2da9`, `last_code_affecting_head` `86325983b33cc7f7d7f788da32a14bb67098c928`, reviewed head `23d629df42d57cc29ab71aca77c8db3fe5d4d15b`) | `N/A` (no late identifier found — pre-PR local review) | `DISCOVERY-STATUS: RECONCILED` |
| `6E3E768E` | `236.007-T` / `236-F` / `243-S` | `pr=#104` (merge `05134134fc3fc69980a93feab471e189529f2da9`, `last_code_affecting_head` `86325983b33cc7f7d7f788da32a14bb67098c928`, reviewed head `23d629df42d57cc29ab71aca77c8db3fe5d4d15b`) | `N/A` (no late identifier found — pre-PR local review) | `DISCOVERY-STATUS: RECONCILED` |
| `50F5C620` | `236.007-T` / `236-F` / `243-S` | `pr=#104` (merge `05134134fc3fc69980a93feab471e189529f2da9`, `last_code_affecting_head` `86325983b33cc7f7d7f788da32a14bb67098c928`, reviewed head `23d629df42d57cc29ab71aca77c8db3fe5d4d15b`) | `N/A` (no late identifier found — pre-PR local review) | `DISCOVERY-STATUS: RECONCILED` |

---

## 4. Architectural Decisions (`D1`–`D9`)

### D1 (`6EE60109` — Unit 1 / `238.001-T`): Migrate Legacy `DiscoverChangedFiles` Callers to `DiscoverChangedFilesStrict` & `DiscoverChangedFilesSinceBase`

- **Decision**:
  1. In `internal/testgraph/testgraph.go` (`RunSelective`, line 1042):
     - Before calling `gates.DiscoverChangedFilesStrict(g.Workspace, false, ref)` when `len(touched) == 0`, verify that `g.Workspace` is a Git repository (`if _, err := os.Stat(filepath.Join(g.Workspace, ".git")); err != nil { return nil, fmt.Errorf("workspace %q is not a git repository: %w", g.Workspace, err) }`) so non-Git `t.TempDir()` directories located inside an enclosing checkout fail closed even when `DiscoverChangedFilesStrict` strips `GIT_CEILING_DIRECTORIES`.
     - Replace `touched = gates.DiscoverChangedFiles(g.Workspace, false, ref)` with `var dErr error; touched, dErr = gates.DiscoverChangedFilesStrict(g.Workspace, false, ref); if dErr != nil { return nil, fmt.Errorf("discover changed files: %w", dErr) }`.
     - On `RunSelective`'s child test-runner `exec.CommandContext` (line 1068): start from `env := gates.SanitizedGitEnv()` (scrubbing `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_DISCOVERY_ACROSS_FILESYSTEM`, `GIT_PREFIX`, and `GIT_CONFIG*`) and **re-append `GIT_CEILING_DIRECTORIES=<val>` from `os.LookupEnv("GIT_CEILING_DIRECTORIES")` when non-empty**, so `RunSelective` never strips the in-repo temp ceiling directory set by `.githooks/pre-push.{ps1,sh}` (`U7`/`U8`)!
  2. In `internal/cli/cli.go`:
     - In `runGatePreReview` (line 1179): replace `changed := gates.DiscoverChangedFiles(".", false, baseRef)` with `changed, err := gates.DiscoverChangedFilesSinceBase(".", baseRef); if err != nil { writef(stderr, "gate pre-review changed-files discovery: %v\n", err); return 2 }` (returning exit code `2` on any invalid `--base` ref, revision lookup failure, or Git error instead of silently running detectors with `TargetFiles = nil`, which in `DetectART02` / `DetectPAR01` / `DetectDOC01` means "scan the entire workspace"!).
     - In `runTestGraph` `case "select":` (line 4014): when `len(touched) == 0`, verify `os.Stat(filepath.Join(g.Workspace, ".git")) == nil` and replace `touched = gates.DiscoverChangedFiles(g.Workspace, false, ref)` with `var dErr error; touched, dErr = gates.DiscoverChangedFilesStrict(g.Workspace, false, ref); if dErr != nil { writef(stderr, "Error discovering changed files: %v\n", dErr); return 1 }`.
- **Rationale**: Previously, passing an invalid or unresolvable `--base` ref to `gsd gate pre-review --base <bad>` caused `DiscoverChangedFiles` to return `nil`, which `art02Scope` (`if len(ctx.TargetFiles) == 0 { return nil }`) interpreted as "all files in scope" rather than failing closed! Migrating to `DiscoverChangedFilesSinceBase` / `DiscoverChangedFilesStrict` while preserving `GIT_CEILING_DIRECTORIES` on `RunSelective`'s child test runner closes that fail-open defect and preserves `U7`/`U8` in-repo temp containment.

### D2 (`DF95BC45` — Unit 2 / `238.002-T`): `CompletionPhase` `stashAppendProblem` Reachability & Handle-Bound Directory-Symlink Containment in `docsonlycheck`

- **Decision**:
  1. In `internal/docsonlycheck/docsonlycheck.go` (`isPartAAllowedPath` at line 1365): change `isPartAAllowedPath(rel, backlogRoot string) bool` to match only `.gitignore` and `.gsd/config.yaml` (`return rel == ".gitignore" || rel == ".gsd/config.yaml"`), removing `|| rel == backlogRoot+"/stash.jsonl"` so that `<backlogRoot>/stash.jsonl` in `CompletionPhase` always reaches `else if p == backlogRoot+"/stash.jsonl"` at line 1647 and is validated by `stashAppendProblem(repoRoot, p, byPath)`.
     - Furthermore, when `.gitignore` or `.gsd/config.yaml` is in `delta` and fails `!linkInPath(repoRoot, p) && (!inCur || isPartAEntryRegular(curEntry))` (i.e. `.gitignore` or `.gsd/config.yaml` was replaced with a symlink, reparse point, or non-regular entry), emit an explicit `SYMLINK` or `NOT_REGULAR_FILE` implementation violation rather than misleadingly reporting `OUTSIDE_DOCS_ROOT` / `NOT_MARKDOWN`.
     - Update existing tests `TestCompletionPhaseAllowsPartAFilesAndIgnoresBaselineState` (`docsonlycheck_test.go:223–241`) and `TestCompletionPhaseAllowsDeletedPartAFiles` (`docsonlycheck_test.go:433–443`) so `.gitignore` and `.gsd/config.yaml` remain arbitrary-edit/delete Part A files (`ExitCode() == 0`), while `.backlogit/stash.jsonl` is verified both for valid `DEFERRED SCOPE EXPANSION` JSONL append (`ExitCode() == 0`) and for non-DSE overwrite/deletion (`ExitCode() == 1`, `BACKLOG_PATH_NOT_LIFECYCLE`).
     - Harden `sanitizedGitEnv()` (`docsonlycheck.go:137–146`) to match environment variable keys case-insensitively (`strings.ToUpper`) and scrub `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_CEILING_DIRECTORIES`, `GIT_DISCOVERY_ACROSS_FILESYSTEM`, `GIT_PREFIX`, and `GIT_CONFIG*`.
  2. Add a handle-bound file reader `readRegularWorktreeFile(root, rel string) ([]byte, os.FileInfo, error)` in `internal/docsonlycheck/docsonlycheck.go`:
     - Validates `if _, err := normalizeRelPath(rel, "worktree path"); err != nil` and `if linkInPath(root, rel)` -> returns `&DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is or sits under a symlink or reparse point", rel)}`;
     - Calls `lstatInfo, err := os.Lstat(fullPath)`; **if `errors.Is(err, os.ErrNotExist)`, returns `nil, nil, os.ErrNotExist`** so multi-candidate callers (`ReadManifestIDs`, `currentCopies`, `taskParent`) can `continue` to the next candidate (`queue/<id>.md` vs `archive/<id>.md`); otherwise verifies `lstatInfo.Mode().IsRegular()` and `lstatInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0`;
     - Opens `f, err := os.Open(fullPath)` (`defer f.Close()`), calls `ops.InspectRegularSingleLinkFile(f)` (or stats `fStatInfo, err := f.Stat()` verifying `fStatInfo.Mode().IsRegular()` and `os.SameFile(lstatInfo, fStatInfo)`), reads bytes via `io.ReadAll(io.LimitReader(f, (16<<20)+1))`, and verifies post-read `postInfo, err := os.Lstat(fullPath)` matches `os.SameFile(fStatInfo, postInfo)`.
  3. Route `worktreeEntry(repoRoot, p)` (checking ancestor directories for symlinks/reparse points via `linkInPath(repoRoot, filepath.ToSlash(filepath.Dir(p)))` when `filepath.Dir(p) != "."` and returning `"other"` so any file under a symlinked directory is flagged as `UNFINGERPRINTABLE_ENTRY` / `SUBMODULE_DIRTY_AT_BASELINE`, and using handle-bound `os.SameFile` when hashing regular files), `fingerprintedEntry(repoRoot, entry)` (enforcing `readRegularWorktreeFile(repoRoot, entry.Path)`), `ReadManifestIDs`, `currentCopies`, `taskParent`, and `stashAppendProblem` (replacing `os.Stat` at line 1084 with `readRegularWorktreeFile`) through this containment contract.

### D3 (`B1F86C75` — Unit 3 / `238.003-T` & Unit 4 / `238.004-T`): Harden `EvaluateLineEndingPreflight`, `acquireOSLockFile`, and `CaptureFilePreState`

- **Decision**:
  1. **Unit 3 (`238.003-T`, `internal/gates/line_endings.go` + `internal/gates/line_endings_test.go`)**:
     - Set `cmd.Env = SanitizedGitEnv()`, `statusCmd.Env = SanitizedGitEnv()`, and `grepCmd.Env = SanitizedGitEnv()` on all three `git` subprocesses in `EvaluateLineEndingPreflight`.
     - Replace `os.ReadFile(full)` in `EvaluateLineEndingPreflight` with `readPreflightCandidateFile(root, relPath string) (data []byte, skip bool, err error)` (with an injectable `testHookAfterPreflightLstat func(relPath string)` for deterministic race testing) that checks `if !pathNoLinks(root, relPath)` **before** `errors.Is(lerr, os.ErrNotExist)`, verifies `lstatInfo, err := os.Lstat(full)`, opens `f, err := os.Open(full)`, verifies `fStatInfo, err := f.Stat()` is regular and `os.SameFile(lstatInfo, fStatInfo)`, reads bytes, and verifies post-read `os.Lstat(full)` `os.SameFile(fStatInfo, postInfo)`.
  2. **Unit 4 (`238.004-T`, `internal/ops/reviewlock_windows.go` + `internal/ops/caswrite.go` + `internal/ops/caswrite_test.go`)**:
     - In `acquireOSLockFile` (`internal/ops/reviewlock_windows.go:62`): add injectable `createLockFileFunc = syscall.CreateFile`, and when `createLockFileFunc` returns `errorSharingViolation` (`syscall.Errno(32)`), re-check `rejectUnsafeLockLeaf(lockAbs)` for `ErrPathEscape` and **immediately `continue`** the bounded `lockOpenAttempts` (`32` attempts * `2ms` = `64ms`) loop (before line 74's `errorAccessDenied` `fs.ErrNotExist` check); if the handle is still not opened after `lockOpenAttempts`, `if !opened { return nil, ErrRecordingActive }` returns `ErrRecordingActive` as before.
     - In `CaptureFilePreState` (`internal/ops/caswrite.go:51`): after `ResolveContainedPath(root, relPath)`, walk every ancestor segment of `relPath` below `root` to reject intermediate symlinks or reparse points (`ErrPathEscape`) before inspecting `leaf := filepath.Join(root, relPath)` via `os.Lstat(leaf)` (also checking `backlogroot.IsSymlinkOrReparsePoint(leaf)` and `info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0`), open the parent directory with `dirRoot, err := os.OpenRoot(filepath.Dir(path))` (`defer dirRoot.Close()`), open the leaf with `f, err := openContainedLeafReadOnly(dirRoot, filepath.Base(path))` (which uses `O_RDONLY|syscall.O_NONBLOCK` on Unix and `root.Open` on Windows), call `if err := InspectRegularSingleLinkFile(f); err != nil { return pre, err }` (rejecting hard-linked `nlink > 1` or reparse-point files with `ErrPathEscape`), verify `os.SameFile(info, opened)`, read bounded bytes, and verify post-read `os.Lstat(leaf)` `os.SameFile(info, after)` + `InspectRegularSingleLinkFile(f)`.

### D4 (`0A2BA2DE` — Unit 5 / `238.005-T`): Harden `deploy.ResolveReleaseTag` and `deploy.downloadFile` URL, Semver & Redirect/Size Bounds

- **Decision**:
  1. Add `validateReleaseEndpointURL(rawURL string) (*url.URL, error)` in `internal/deploy/deploy.go`:
     - Parses `trimmed := strings.TrimSpace(rawURL)` with `net/url.Parse`; rejects empty URLs, `strings.ContainsAny(trimmed, "?#")`, missing host, `u.User != nil` (userinfo), `u.RawQuery != ""` or `u.ForceQuery` (query parameters), `u.Fragment != ""` (fragments), and unspecified (`0.0.0.0`, `::`) or link-local (`169.254.0.0/16`, `fe80::/10`) IP literals (`ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()`).
     - Enforces scheme policy: allows `"https"` (any non-empty non-link-local/unspecified host), or `"http"` ONLY when `strings.ToLower(u.Hostname())` is `"127.0.0.1"`, `"localhost"`, or `"::1"`. Any non-loopback `"http"` URL or any other scheme (`file`, `ftp`, etc.) is rejected with a descriptive error.
     - Also call `validateReleaseEndpointURL(baseURL)` inside `RunUpdate` (`internal/deploy/deploy.go:1448`) when `opts.Version != ""` so explicit `--version` updates validate `baseURL` before `buildImmutableTagAssetBaseURL`.
  2. In `ResolveReleaseTag(ctx context.Context, baseURL string)`:
     - Validate `b` via `validateReleaseEndpointURL(b)` before the `/releases/download/<seg>` fast path and before probing `/releases/latest`.
     - If `resp.Header.Get("Location")` is non-empty: reject any `Location` containing `?` or `#`; if it parses as an absolute or scheme-relative URL (`locURL.Scheme != ""` or `locURL.Host != ""`), validate it with `validateReleaseEndpointURL`, refuse HTTPS-to-HTTP downgrades (`req.URL.Scheme == "https" && !strings.EqualFold(locURL.Scheme, "https")`), and refuse cross-origin redirects from a non-loopback origin (`!isLoopbackHost(req.URL.Hostname())`) to a loopback target (`isLoopbackHost(locURL.Hostname())`) before extracting the final path segment.
     - Normalize `rawCandidate` via `normalized := bundle.NormalizeSemver(rawCandidate)` BEFORE checking `bundle.IsValidSemver(normalized)` so `vX.Y.Z` and `X.Y.Z` tag responses are normalized consistently before validation.
  3. In `downloadFile(rawURL, dst string, mode os.FileMode)`:
     - Validate `initialURL, err := validateReleaseEndpointURL(rawURL)` before creating the HTTP request.
     - Use a dedicated `&http.Client` with `Timeout: 60 * time.Second` and a `CheckRedirect` policy that:
       * Caps redirects at `maxDownloadRedirects = 10`;
       * Validates `req.URL.String()` via `validateReleaseEndpointURL`;
       * Refuses any HTTPS-to-HTTP downgrade (`via[0].URL.Scheme == "https"` or `via[len(via)-1].URL.Scheme == "https"` redirecting to `req.URL.Scheme != "https"`);
       * Refuses any redirect from a non-loopback origin (`!isLoopbackHost(via[0].URL.Hostname())`) to a loopback target (`isLoopbackHost(req.URL.Hostname())`).
     - Bound the response body with `io.LimitReader(resp.Body, maxDownloadFileBytes+1)` (where `var maxDownloadFileBytes int64 = 256 << 20`, injectable in package tests) and fail closed if `int64(len(raw)) > maxDownloadFileBytes`.

### D5 (`6E3E768E` & `50F5C620` — Unit 6 / `238.006-T`): `install-harness` Table Header Split, Step 4.4 `gsd-dark-mode` Verification, Prompt Alignment & Manifest Checksums

- **Decision**:
  1. In `.github/skills/install-harness/SKILL.md`:
     - Insert the 4-column table header (`| Template Variable | Source | Example (backlogit) | Example (backlog-md) |` + `|---|---|---|---|`) immediately after `**Status Variables** (derived from registry.status_values — these map abstract status names to tool-specific strings):` at line 265 so the Status Variables table is a valid standalone Markdown table.
     - In Step 4.4 item 8 (`8. **Dark factory verification** (when P-017, gsd-dark-mode, or feature-flow-dark is installed):`, lines 1729–1738), extend sub-item `e.` to verify `.github/skills/gsd-dark-mode/SKILL.md`, `.github/prompts/gsd-dark-mode.prompt.md`, and `.github/prompts/feature-flow-dark.prompt.md` (confirming that `gsd-dark-mode/SKILL.md` codifies ordered/set shipment sequences and mandatory pre-PR multi-persona adversarial review including `rubber-duck`, and that both prompt shims route through the dark-factory workflow without bypassing Stage, Ship, backlog/shipment policy, local review readiness, telemetry, or post-merge closure).
  2. In `.github/prompts/install-harness.prompt.md:16`: replace `and all 14 remaining template skills` with `and all remaining core template skills` to match `.github/skills/install-harness/SKILL.md:622`.
  3. In `.gsd/harness-manifest.yaml`: update the `checksum` fields (and append provenance notes) for `.github/skills/install-harness/SKILL.md` and `.github/prompts/install-harness.prompt.md` to match their exact LF-normalized SHA-256 digests.

### D6 (`A34432A2` & `B99B661D` — Unit 7 / `238.007-T` & Unit 8 / `238.008-T`): Pre-Push Hook & Template In-Repo `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` Containment

- **Decision**:
  1. Split the 5 files across **2 tasks of `<= 3` files each** with zero overlap:
     - **Unit 7 (`238.007-T`, 3 files, `harness-surface:none`)**: `.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, `templates/scripts/pre-push-quality-gates.ps1.tmpl`.
     - **Unit 8 (`238.008-T`, 2 files, `harness-surface:none`, depends on `238.007-T`)**: `templates/scripts/pre-push-quality-gates.sh.tmpl`, `internal/startupscript/pre_push_temp_containment_test.go`.
  2. **Containment Contract in PowerShell (`.githooks/pre-push.ps1` and `templates/scripts/pre-push-quality-gates.ps1.tmpl`)**:
     - Immediately after resolving `$RepoRoot = [IO.Path]::GetFullPath((& git rev-parse --show-toplevel).Trim())` and `Set-Location -LiteralPath $RepoRoot`:
       * Resolve `$DefaultAgentTempDir = Join-Path $RepoRoot ".gsd\runtime\tmp"`.
       * If `$env:AGENT_TEMP_DIR` is set and non-empty, reject it if it contains `[IO.Path]::PathSeparator` (`;`), resolve its full path (`[IO.Path]::GetFullPath($env:AGENT_TEMP_DIR)`), and verify it is strictly inside `$RepoRoot` (starts with `$RepoRoot.TrimEnd('\','/') + [IO.Path]::DirectorySeparatorChar`), does not target `$RepoRoot\.git` (or under `.git\`), and neither it nor any existing ancestor below `$RepoRoot` has `ReparsePoint` attributes; otherwise reset `$env:AGENT_TEMP_DIR = $DefaultAgentTempDir` (and fail closed with `exit 1` if `.gsd` / `.gsd\runtime` / `$DefaultAgentTempDir` is a reparse point).
       * Create the directory (`New-Item -ItemType Directory -Force -Path $env:AGENT_TEMP_DIR -ErrorAction Stop | Out-Null`), verify `Test-Path -LiteralPath $env:AGENT_TEMP_DIR -PathType Container`, and export `$env:TEMP = $env:AGENT_TEMP_DIR`, `$env:TMP = $env:AGENT_TEMP_DIR`, `$env:TMPDIR = $env:AGENT_TEMP_DIR`.
       * Append `$env:AGENT_TEMP_DIR` to `$env:GIT_CEILING_DIRECTORIES` using `[IO.Path]::PathSeparator` (if not already present in `$env:GIT_CEILING_DIRECTORIES`), so any test creating a temporary directory under `$env:TEMP` stops Git parent discovery at `$env:AGENT_TEMP_DIR` and never mistakes `$RepoRoot` for a parent repo of the temp fixture!
  3. **Containment Contract in POSIX Bash (`.githooks/pre-push.sh` and `templates/scripts/pre-push-quality-gates.sh.tmpl`)**:
     - Immediately after resolving `GIT_TOPLEVEL` via `git rev-parse --show-toplevel`, `cd "$GIT_TOPLEVEL" || exit 1`, and canonicalizing `REPO_ROOT` via `pwd -P`:
       * Determine the platform `GIT_CEILING_DIRECTORIES` separator: when `GIT_TOPLEVEL` matches `^[A-Za-z]:/` (Git for Windows `bash.exe`), set `CEILING_SEP=";"` and `CEILING_ROOT="$GIT_TOPLEVEL"`, else set `CEILING_SEP=":"` and `CEILING_ROOT="$REPO_ROOT"`.
       * Resolve `DEFAULT_AGENT_TEMP_DIR="$REPO_ROOT/.gsd/runtime/tmp"`.
       * Normalize backslashes in `AGENT_TEMP_DIR` (`AGENT_TEMP_DIR="${AGENT_TEMP_DIR//\\//}"`). If `${AGENT_TEMP_DIR:-}` is unset/empty, contains `:` or `;` or `..`, targets `*/.git` or `*/.git/*`, does not start with `"$REPO_ROOT/"`, or has any existing symlink (`-L`) ancestor segment below `$REPO_ROOT`, set `AGENT_TEMP_DIR="$DEFAULT_AGENT_TEMP_DIR"`.
       * Run `mkdir -p "$AGENT_TEMP_DIR" || exit 1` and verify `[ -d "$AGENT_TEMP_DIR" ] && [ ! -L "$AGENT_TEMP_DIR" ] || exit 1`, and verify that its physical canonical path `RESOLVED_AGENT_TEMP_DIR` (resolved via `cd -P -- "$AGENT_TEMP_DIR" && pwd -P`) equals `"$AGENT_TEMP_DIR"` and starts with `"$REPO_ROOT/"`.
       * Export `AGENT_TEMP_DIR`, `TEMP="$AGENT_TEMP_DIR"`, `TMP="$AGENT_TEMP_DIR"`, `TMPDIR="$AGENT_TEMP_DIR"`.
       * Append `"$AGENT_TEMP_DIR"` (and on Git for Windows `"$CEILING_ROOT/${AGENT_TEMP_DIR#"$REPO_ROOT"/}"` if distinct) to `GIT_CEILING_DIRECTORIES` using `$CEILING_SEP`.

### D7 (`EF9402A4` `R1` — Unit 9 / `238.009-T`): Machine-Readable UTC Phase and Command/Reviewer Spans (`internal/telemetry/phasespan.go`)

- **Decision**:
  1. Create `internal/telemetry/phasespan.go` and `internal/telemetry/phasespan_test.go` implementing `R1`:
     - `PhaseSpanSchemaVersion = "1.0.0"` and `DefaultPhaseSpansRelPath = ".gsd/telemetry/phase-spans.jsonl"`.
     - `type PhaseName string` with the closed 10-value enum required by `R1`:
       `PhaseIntake = "intake"`, `PhasePlanning = "planning"`, `PhaseHarness = "harness"`, `PhaseImplementation = "implementation"`, `PhaseTests = "tests"`, `PhaseReviews = "reviews"`, `PhaseRemediation = "remediation"`, `PhaseCoordination = "coordination"`, `PhaseBlocked = "blocked"`, `PhaseSuspended = "suspended"`.
     - `UnknownMetricValue = "unknown"`: unmeasured active CPU (`ActiveCPUMs`) or model token count (`TokenCount`) is serialized explicitly as `"unknown"` when nil/unmeasured, and validated so wall-clock `DurationMs` is never silently copied into `ActiveCPUMs`.
     - `PhaseSpan` struct carrying `SchemaVersion`, `SpanID`, `TrancheID`, `ShipmentID`, `TaskID`, `Phase` (`PhaseName`), `CommandOrReviewerID` (mandatory non-empty), `HeadSHA` (mandatory 40-char or 64-char lowercase hex Git SHA), `Scope` (mandatory non-empty), `StartedAtUTC` (mandatory RFC3339/RFC3339Nano UTC `Z` timestamp), `EndedAtUTC` (mandatory RFC3339/RFC3339Nano UTC `Z` timestamp, `>= StartedAtUTC`), `DurationMs` (derived/validated against `EndedAtUTC - StartedAtUTC` within `1ms`), `ActiveCPUMs` (`any`: non-negative number or `"unknown"`), `TokenCount` (`any`: non-negative integer or `"unknown"`), and `OverlapsTaskWindow` (`bool`, when true excluded from contiguous phase totals so overlapping `WORK_STARTED` task markers are never double-counted into contiguous phase totals).
     - `ValidateContiguousPhaseSpans(spans []PhaseSpan, trancheStartUTC, trancheEndUTC string) (TranchePhaseValidationReport, error)`:
       * Filters out spans marked `OverlapsTaskWindow: true` (or rejects them if passed as contiguous phase spans when `RejectTaskWindowMarkers: true`), sorts contiguous phase spans by `StartedAtUTC`, verifies every span is valid via `span.Validate()`, checks that adjacent spans have **zero overlap and zero gap** (`span[i].EndedAtUTC == span[i+1].StartedAtUTC`, `0s` overlap error), and confirms that the sum of contiguous phase durations equals the tranche span (`trancheEnd - trancheStart`, `0s` discrepancy).
     - `AppendPhaseSpan(ctx context.Context, workspace, relPath string, span PhaseSpan) error` and `LoadPhaseSpans(workspace, relPath string) ([]PhaseSpan, error)` verifying path containment (`ops.ResolveContainedPath`), creating the contained parent directory (`os.MkdirAll(filepath.Dir(resolvedPath), 0o755)`), and persisting via `ops.CASWriteWithBackoff` + reading via `ops.ReadContainedReviewFile` so phase span logs are always LF-normalized UTF-8 without BOM.

### D8 (`EF9402A4` `R6` + `R19` — Unit 10 / `238.010-T`): Deterministic 6-Category Fault Classifier & Durable External Attempt-Counter / Capability-Token Authority (`internal/gates/fault_classifier.go`)

- **Decision**:
  1. Create `internal/gates/fault_classifier.go` and `internal/gates/fault_classifier_test.go` implementing `R19` and `R6`:
     - **6-Category Fault Classifier (`R19`)**:
       * `type FaultCategory string` with the exact 6 canonical categories from `R19`:
         1. `FaultBusinessLogicRed = "business_logic_red"`
         2. `FaultHarnessDefect = "harness_defect"`
         3. `FaultEnvPrelaunchFault = "env_prelaunch_fault"`
         4. `FaultLockOrPermissionConflict = "lock_or_permission_conflict"`
         5. `FaultStateOwnershipViolation = "state_ownership_violation"`
         6. `FaultPolicyOrCadenceBlock = "policy_or_cadence_block"`
       * `FaultSignal` input struct (`ExitCode int`, `GateName string`, `ErrorCode string`, `Summary string`, `Stdout string`, `Stderr string`, `PreflightFailed bool`, `DestructiveOrScopeExpansion bool`) and `FaultClassification` output struct (`Category FaultCategory`, `ReasonCode string`, `ErrorFingerprint string`, `ConsumesFullSuiteBudget bool`, `RequiresOperatorHalt bool`, `RemediationRoute string`).
       * `ClassifyExecutionFault(sig FaultSignal) (FaultClassification, error)` deterministically classifies signals into the 6 canonical categories:
         - Destructive actions, scope expansion, P-002/P-004/P-010/P-015/P-017/P-021 policy blocks, cadence mismatches, or `VACUOUS_TEST_RUN_REFUSED` -> `FaultPolicyOrCadenceBlock` (`ConsumesFullSuiteBudget: false`, `RequiresOperatorHalt: true` on destructive/scope-expansion/authority blocks);
         - Foreign file overlap (`FOREIGN_FILE_OVERLAP`), `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE`, `RED_DELIVERABLE_PRODUCTION_DELTA_REFUSED`, `NOT_OWNED_PATH`, `SIBLING_MEMBER_CHANGED`, `WORKTREE_DIRTY`, `HEAD_MOVED` -> `FaultStateOwnershipViolation` (`ConsumesFullSuiteBudget: false`);
         - Lock contention (`RECORDING_ACTIVE`, `CAS_CONTENTION_EXHAUSTED`, `ERROR_SHARING_VIOLATION`, `ERROR_ACCESS_DENIED`, `EACCES`, `EPERM`, `ExitLocked`) -> `FaultLockOrPermissionConflict` (`ConsumesFullSuiteBudget: false`);
         - Prelaunch environment, discovery, or line-ending preflight failures (`PreflightFailed == true`, `LINE_ENDING_PREFLIGHT_FAILED`, `git changed-files discovery failed`, binary/tool missing before test execution, TLS/network prelaunch error) -> `FaultEnvPrelaunchFault` (`ConsumesFullSuiteBudget: false`);
         - Internal harness/template/schema/manifest/adapter defects (`RENDER_MISMATCH`, `CHECKSUM_MISMATCH`, `SCHEMA_INVALID`, `HARNESS_DEFECT`, `TEMPLATE_VARIABLE_UNRESOLVED`) -> `FaultHarnessDefect` (`ConsumesFullSuiteBudget: false`);
         - Compiling assertion/test failures in product or test code (`--- FAIL:`, non-zero test exit after prelaunch succeeded) -> `FaultBusinessLogicRed` (`ConsumesFullSuiteBudget: true`).
     - **Durable External Counter & Capability-Token Authority (`R6` + `R19` 4th-identical-error circuit breaker)**:
       * `DefaultVerificationCountersRelPath = ".gsd/runtime/verification-counters.json"`, `VerificationCountersSchemaVersion = "1.0.0"`, `MaxConsecutiveIdenticalFaults = 3` (halts deterministically before a 4th consecutive identical error!).
       * `VerificationCounterStore` and `ScopeCounterState` persisted atomically via `ops.CASWriteWithBackoff` (after `ops.ResolveContainedPath` and `os.MkdirAll(filepath.Dir(counterPath), 0o755)`):
         - `IssueVerificationToken(ctx context.Context, workspace, scope, headSHA string, fullSuiteAllowance int) (VerificationTicket, error)`: validates `scope` (non-empty) and `headSHA` (40/64-char hex), refuses issuance if `ConsecutiveSameFaultCount >= MaxConsecutiveIdenticalFaults` (`ErrConsecutiveFaultCircuitBreaker`), if `FullSuiteAttempts >= effectiveAllowance` (`ErrFullSuiteAllowanceExhausted`), or if an unconsumed active token (`ActiveTokenDigest != ""`) is already outstanding for `scope` (`ErrVerificationTokenOutstanding`), generates a 32-byte CSPRNG capability token, stores only its SHA-256 `token_digest` + `head_sha` + `scope` + monotonic `attempt_ordinal` in `.gsd/runtime/verification-counters.json`, and returns the single-use `VerificationTicket` (`Token`, `TokenDigest`, `Scope`, `HeadSHA`, `AttemptOrdinal`, `FullSuiteAttempts`, `FullSuiteAllowance`).
         - `RecordVerificationOutcome(ctx context.Context, workspace string, ticket VerificationTicket, sig *FaultSignal) (ScopeCounterState, error)`:
           * Requires a non-empty raw `ticket.Token`, recomputes `sum := sha256.Sum256([]byte(ticket.Token))` directly from the raw secret token (verifying `ticket.TokenDigest` if non-empty matches `hex.EncodeToString(sum[:])`), and compares `hex.EncodeToString(sum[:])` via `hmac.Equal` against the persisted `ActiveTokenDigest`, failing closed (`ErrVerificationTokenInvalid`, `ErrVerificationTokenReplayed`, `ErrVerificationHeadMismatch`, `ErrVerificationScopeMismatch`) if the token was already consumed/replayed, was never issued, or its `head_sha` / `scope` does not match the active ticket;
           * Marks the token consumed in `.gsd/runtime/verification-counters.json` so any replay fails closed across process/model restarts;
           * When `sig == nil` (verification passed): increments `TotalAttempts`, increments `FullSuiteAttempts` by `1`, resets `ConsecutiveSameFaultCount = 0` and `LastFaultFingerprint = ""`, and persists state;
           * When `sig != nil` (verification failed): classifies `sig` via `ClassifyExecutionFault(*sig)`:
             1. If `classification.ConsumesFullSuiteBudget` is `false` (including `FaultEnvPrelaunchFault` and `LINE_ENDING_PREFLIGHT_FAILED`), **`FullSuiteAttempts` is NOT incremented** (`PrelaunchOrEnvFaultCount` increments instead, preserving the full-suite retry allowance per `R6`!);
             2. If `classification.ConsumesFullSuiteBudget` is `true` (`FaultBusinessLogicRed`), increments `FullSuiteAttempts` (and halts with `ErrFullSuiteAllowanceExhausted` if `FullSuiteAttempts > FullSuiteAllowance`);
             3. Tracks `LastFaultFingerprint` and `ConsecutiveSameFaultCount`: if the same `(Category, ReasonCode, ErrorFingerprint)` repeats, increments `ConsecutiveSameFaultCount`; before a 4th consecutive identical error (`ConsecutiveSameFaultCount >= MaxConsecutiveIdenticalFaults`), halts fail-closed with `ErrConsecutiveFaultCircuitBreaker` (`R19`!).

### D9 (`EF9402A4` `R4` — Unit 11 / `238.011-T`): Reusable Workspace Verification Runner & Proof Receipt Schema (`internal/ops/verifyrunner.go`)

- **Decision**:
  1. Create `internal/ops/verifyrunner.go` and `internal/ops/verifyrunner_test.go` (depending on `238.004-T` so `internal/ops` task ordering is explicit, and keeping zero imports of `internal/gates` to preserve the `gates -> ops` DAG) implementing `R4`:
     - `VerificationReceiptSchemaVersion = "1.0.0"`, `DefaultMaxReceiptLogBytes = 64 * 1024` (64 KiB bounded log retention per stream in the JSON receipt while preserving 100% of panic/stack-trace frames).
     - `VerificationRunSpec` (`WorkspaceRoot string`, `Dir string`, `CommandID string`, `Allowlist []string`, `Argv []string`, `Env []string`, `HeadSHA string`, `TreeDigest string`, `MaxOutputBytes int64`, `MaxReceiptLogBytes int`, `ReceiptRelPath string`, `RequireNonVacuous bool`) and `VerificationReceipt` (`SchemaVersion string`, `ReceiptID string`, `CommandID string`, `Argv []string`, `WorkingDir string`, `HeadSHA string`, `TreeDigest string`, `StartedAtUTC string`, `EndedAtUTC string`, `DurationMs int64`, `ExitCode int`, `Passed bool`, `VacuousRefused bool`, `PanicDetected bool`, `PanicSummary string`, `StackTrace string`, `StdoutLog string`, `StderrLog string`, `StdoutTruncated bool`, `StderrTruncated bool`, `FailureReason string`, `ReceiptSHA256 string`).
     - `ComputeWorkspaceTreeDigest(ctx context.Context, workspaceRoot string) (headSHA string, treeDigest string, err error)`: uses an `ops`-local `sanitizedVerifyGitEnv(resolvedWorkspaceRoot)` (scrubbing `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_DISCOVERY_ACROSS_FILESYSTEM`, `GIT_PREFIX`, `GIT_CONFIG*`, and pinning `GIT_CEILING_DIRECTORIES` to `filepath.Dir(resolvedWorkspaceRoot)`) via `ExecFixedArgv` to resolve `HEAD` (`git rev-parse --verify HEAD`), staged index blob SHAs (`git ls-files -s -z`), and working-tree status (`git status --porcelain=v1 -z --untracked-files=all --no-renames`), PLUS the on-disk SHA-256 content digest (read via `ReadContainedReviewFile`) of every existing dirty/untracked regular file reported by `git status`, so any edit to an already-modified or untracked file changes `tree_digest` (`R4`/`R13`).
     - `RunVerificationCommand(ctx context.Context, spec VerificationRunSpec) (VerificationReceipt, error)`:
       * Validates `WorkspaceRoot`, `CommandID`, `Argv`, and binds `HeadSHA` + `TreeDigest` (computing them via `ComputeWorkspaceTreeDigest` if not pre-supplied);
       * Executes the command via `ExecFixedArgv(ctx, ExecSpec{...})` (inheriting no-shell enforcement, `WaitDelay: 5 * time.Second`, and bounded output buffers);
       * Scans combined `Stdout` and `Stderr` for child-process panics and stack traces (`panic:`, `fatal error:`, `goroutine <n> [`, stack frame file:line pairs) via `ExtractPanicAndStackTrace(stdout, stderr []byte) (bool, string, string)` — guaranteeing **100% stack-trace fidelity** even when `StdoutLog` / `StderrLog` are truncated to `MaxReceiptLogBytes`!
       * Enforces non-vacuous execution (`RequireNonVacuous: true` by default) via an `ops`-local validator: rejects vacuous test runs (`[no tests to run]`, `testing: warning: no tests to run`, `[no test files]`, `0 tests executed/run/passed`, `ran 0 tests`, or completely empty output with zero positive test-execution markers) with `VacuousRefused: true`, `Passed: false`, `ExitCode: 1` (if exit code was 0), and `ErrVacuousVerificationRun`;
       * Persists the JSON receipt atomically via `AtomicWriteManagedText` when `spec.ReceiptRelPath != ""` (contained inside `spec.WorkspaceRoot`).

---

## 5. Task File Budget & Zero-Overlap Summary

| Task ID | Unit | Title | File Budget (`<= 3` files) | Size / Complexity | Surface Label | Depends On |
|---|---|---|---|---|---|---|
| `238.001-T` | `U1` | Migrate legacy `DiscoverChangedFiles` callers to `DiscoverChangedFilesStrict` (`6EE60109`) | `internal/testgraph/testgraph.go`, `internal/testgraph/testgraph_test.go`, `internal/cli/cli.go` (3) | `S` / `low` | `harness-surface:harness-architect` | — |
| `238.002-T` | `U2` | Fix `CompletionPhase` `stashAppendProblem` reachability and harden `docsonlycheck` directory symlink & check-then-open containment (`DF95BC45`) | `internal/docsonlycheck/docsonlycheck.go`, `internal/docsonlycheck/docsonlycheck_test.go` (2) | `S` / `medium` | `harness-surface:harness-architect` | — |
| `238.003-T` | `U3` | Harden `EvaluateLineEndingPreflight` with `SanitizedGitEnv` and handle-bound `os.SameFile` reads (`B1F86C75` Part A) | `internal/gates/line_endings.go`, `internal/gates/line_endings_test.go` (2) | `S` / `low` | `harness-surface:harness-architect` | — |
| `238.004-T` | `U4` | Retry transient `ERROR_SHARING_VIOLATION` in `acquireOSLockFile` and harden `CaptureFilePreState` with `InspectRegularSingleLinkFile` (`B1F86C75` Part B) | `internal/ops/reviewlock_windows.go`, `internal/ops/caswrite.go`, `internal/ops/caswrite_test.go` (3) | `S` / `medium` | `harness-surface:harness-architect` | — |
| `238.005-T` | `U5` | Harden `deploy.ResolveReleaseTag` and `deploy.downloadFile` URL validation, `NormalizeSemver`, and redirect/size bounds (`0A2BA2DE`) | `internal/deploy/deploy.go`, `internal/deploy/deploy_test.go` (2) | `S` / `medium` | `harness-surface:harness-architect` | — |
| `238.006-T` | `U6` | Repair `install-harness` `Status Variables` table split, extend Step 4.4 `gsd-dark-mode` verification, align `install-harness.prompt.md`, and refresh manifest checksums (`6E3E768E`, `50F5C620`) | `.github/skills/install-harness/SKILL.md`, `.github/prompts/install-harness.prompt.md`, `.gsd/harness-manifest.yaml` (3) | `S` / `low` | `harness-surface:none` | — |
| `238.007-T` | `U7` | Configure in-repo `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` containment in `.githooks/pre-push.{ps1,sh}` and `pre-push-quality-gates.ps1.tmpl` (`A34432A2`, `B99B661D` Part 1) | `.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, `templates/scripts/pre-push-quality-gates.ps1.tmpl` (3) | `S` / `low` | `harness-surface:none` | — |
| `238.008-T` | `U8` | Configure in-repo `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` containment in `pre-push-quality-gates.sh.tmpl` with contract tests (`A34432A2`, `B99B661D` Part 2) | `templates/scripts/pre-push-quality-gates.sh.tmpl`, `internal/startupscript/pre_push_temp_containment_test.go` (2) | `S` / `low` | `harness-surface:none` | `238.007-T` |
| `238.009-T` | `U9` | Implement `R1` machine-readable UTC phase and command/reviewer span recorder (`EF9402A4` `R1`) | `internal/telemetry/phasespan.go`, `internal/telemetry/phasespan_test.go` (2) | `S` / `medium` | `harness-surface:harness-architect` | — |
| `238.010-T` | `U10` | Implement `R6` + `R19` 6-category execution fault classifier and durable external counter/token authority (`EF9402A4` `R6`, `R19`) | `internal/gates/fault_classifier.go`, `internal/gates/fault_classifier_test.go` (2) | `S` / `medium` | `harness-surface:harness-architect` | `238.003-T`, `238.004-T` |
| `238.011-T` | `U11` | Implement `R4` reusable non-vacuous workspace verification runner with panic/stack-trace fidelity and tree-digest receipt binding (`EF9402A4` `R4`) | `internal/ops/verifyrunner.go`, `internal/ops/verifyrunner_test.go` (2) | `S` / `medium` | `harness-surface:harness-architect` | `238.004-T` |

- **Total tasks**: `11` (`238.001-T`..`238.011-T`), all `size: S` (`unsized: 0`, `histogram: {"S": 11}`).
- **Total files across all 11 tasks**: `26` files (`26` unique paths, **0 inter-task file overlaps**).
- **Overlap with carried-forward dirty files (`internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`, `scripts/convert-to-gsd.ps1`)**: **0 files**.
