---
title: "Option 1 Implementation Plan: Workflow Efficiency Wave 3B (EF9402A4 R1/R4/R6/R19), Pre-Push In-Repo Temp Containment (A34432A2, B99B661D), and Post-243-S/244-S Stabilization (6EE60109, DF95BC45, B1F86C75, 0A2BA2DE, 6E3E768E, 50F5C620)"
description: "Hardened implementation plan for Feature 238-F / Shipment 245-S harvesting Option 1: migrating legacy DiscoverChangedFiles callers to DiscoverChangedFilesStrict (6EE60109), fixing CompletionPhase stashAppendProblem reachability and hardening TakeSnapshot/fingerprintedEntry directory symlink and check-then-open containment (DF95BC45), hardening EvaluateLineEndingPreflight, acquireOSLockFile, and CaptureFilePreState (B1F86C75), hardening deploy.ResolveReleaseTag and deploy.downloadFile URL/semver/redirect/size bounds (0A2BA2DE), repairing install-harness Status Variables table split, Step 4.4 gsd-dark-mode verification, and install-harness.prompt.md wording with manifest checksums (6E3E768E, 50F5C620), routing pre-push hooks and templates through in-repo AGENT_TEMP_DIR and GIT_CEILING_DIRECTORIES containment (A34432A2, B99B661D), and delivering EF9402A4 Wave 3B (R1 UTC phase spans, R6+R19 6-category fault classifier and external counter/token authority, and R4 reusable non-vacuous verification runner with panic/stack-trace fidelity) into 11 width-isolated tasks (<=3 files per task, zero inter-task file overlap, size: S)."
doc_type: guide
source: docs/plans/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-plan.md
date: "2026-11-16"
plan_id: "option1-workflow-efficiency-wave3b-and-post244s-stabilization"
artifact_version: 2
revision: 2
plan_revision: 2
plan_review_cycles: 2
status: "approved"
requires_plan_hardening: "yes"
plan_hardening_status: "hardened"
feature_id: "238-F"
shipment_id: "245-S"
stash_entries:
  - "EF9402A4"
  - "A34432A2"
  - "B99B661D"
  - "6EE60109"
  - "DF95BC45"
  - "B1F86C75"
  - "0A2BA2DE"
  - "6E3E768E"
  - "50F5C620"
compound_refs:
  - "docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md"
  - "docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md"
  - "docs/compound/2026-10-29-review-lock-canonical-identity-and-lock-leaf-pitfalls.md"
  - "docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md"
source_history:
  - "created revision 1 (with P-006 Plan Hardening) from Option 1 stash entries and deliberation docs/decisions/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-deliberation.md"
  - "review attempt 1: FAIL (plan revision 1) -> docs/reviews/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-plan-review.md"
  - "revised to revision 2 addressing multi-persona + rubber-duck + PR #109 Copilot review findings (rounds 1, 2, and 3): (1) preserved GIT_CEILING_DIRECTORIES on testgraph.RunSelective's child test runner and checked os.Stat(filepath.Join(g.Workspace, '.git')) before DiscoverChangedFilesStrict when explicitFiles is empty in U1; (2) preserved os.ErrNotExist in readRegularWorktreeFile for multi-candidate backlog lookups, traversed candidate paths from a workspace-root handle (wsRoot, err := os.OpenRoot(root), never os.OpenRoot(filepath.Dir(fullPath))) using wsRoot.Lstat(rel) + non-blocking root-handle leaf open (wsRoot.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0) on Unix/POSIX, wsRoot.Open(rel) + InspectRegularSingleLinkFile on Windows) before f.Stat() + os.SameFile with both an ancestor-directory-swap regression (before leaf Lstat) and a post-Lstat FIFO-swap regression test, hardened docsonlycheck sanitizedGitEnv case-insensitively across all GIT_* repo/object/config vars, and updated TestCompletionPhaseAllowsPartAFilesAndIgnoresBaselineState and TestCompletionPhaseAllowsDeletedPartAFiles in U2; (3) walked actual ancestor directory components via ancestorDirsNoLinks(wsRoot, root, relPath) and verified submodule directories via containedSubmoduleDirNoLinks(wsRoot, root, relPath) without ever probing a fabricated '/x' child in readPreflightCandidateFile, skipped missing files and contained initialized submodule/gitlink directories before applying regular-leaf pathNoLinks(root, relPath), and opened regular leaves from the workspace-root handle wsRoot (os.OpenRoot(root)) non-blockingly before f.Stat() + os.SameFile with docs/x/ + docs/guide.md, initialized-submodule, ancestor-directory-swap, and FIFO-swap regression subtests in U3; (4) continued immediately on errorSharingViolation before the errorAccessDenied fs.ErrNotExist check in acquireOSLockFile and traversed relPath from a workspace-root handle (os.OpenRoot(root)) via wsRoot.Lstat(relPath) + openContainedLeafReadOnly(wsRoot, relPath) + InspectRegularSingleLinkFile in CaptureFilePreState with an ancestor-directory-swap regression subtest before leaf stat in U4; (5) separated validateReleaseEndpointURL (rejecting query/fragment on baseURL and initial download URLs) from validateDownloadRedirectURL (permitting signed query parameters on acceptable HTTPS and loopback-HTTP download redirects while retaining scheme, host, userinfo, fragment, downgrade, loopback, and redirect-count protections) with a signed-query redirect regression fixture and validated baseURL in RunUpdate when opts.Version != '' in U5; (6) initialized AGENT_TEMP_DIR=${AGENT_TEMP_DIR:-} first before \\r and backslash normalization under set -u in Bash, normalized $RepoRoot via [IO.Path]::GetFullPath, assigned the validated canonical path $env:AGENT_TEMP_DIR = $fullTemp back in PowerShell, validated all existing ancestor segments of the final selected path (including after fallback to .gsd/runtime/tmp) for symlinks/reparse points BEFORE mkdir -p / New-Item runs across both PowerShell and Bash, enforced platform CEILING_SEP (';' on Windows, ':' on POSIX), and added absent-AGENT_TEMP_DIR env, relative-override, and symlinked-.gsd/.gsd/runtime regressions in U7 and U8; (7) added os.MkdirAll before CASWriteWithBackoff in U9 and U10, aligned IssueVerificationToken's 5-arg signature, enforced raw ticket.Token sha256 recomputation via hmac.Equal, refused overwriting an unconsumed active token, and defined audited operator-authorized interrupted-attempt recovery RecoverInterruptedAttempt / RecoverInterruptedVerificationAttempt (retiring the lost token digest into ConsumedTokenDigests, preserving AttemptOrdinal and FullSuiteAttempts monotonically, and recording InterruptedRecoveryRecord) with a crash/restart regression at the persistence boundary in U10; (8) always recomputed live HeadSHA and TreeDigest immediately before command launch in RunVerificationCommand (rejecting mismatched caller-supplied spec.HeadSHA or spec.TreeDigest fail-closed with ErrVerificationTreeStateMismatch before launch, with stale-HEAD and changed-dirty-file regressions), computed tree_digest over HEAD + git ls-files -s -z + git status -z + on-disk SHA-256 of dirty/untracked regular files using an ops-local sanitizedVerifyGitEnv, added cross-platform child/grandchild process-tree termination (runSupervisedFixedArgv + terminateProcessTree) on timeout/cancellation/overflow with a long-lived grandchild regression test, and enforced ops-local non-vacuous validation in U11; (9) retained A34432A2 active in .backlogit/stash.jsonl as a partially-consumed living tracker for the remaining start.sh and templates/scripts/start.*.tmpl rollout (7 archived, 2 active trackers, 333 active + 198 archived = 531 total); and (10) added Strict-Safety ProposedAction and Constitution Check tables in Section 4"
  - "review attempt 2: PASS (plan revision 2) -\u003e docs/reviews/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-plan-review.md"
review_manifest: docs/reviews/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-plan-review.md
---

# Implementation Plan: Workflow Efficiency Wave 3B (`EF9402A4` `R1`/`R4`/`R6`/`R19`), Pre-Push Temp Containment (`A34432A2`, `B99B661D`), and Post-`243-S`/`244-S` Stabilization (`238-F` / `245-S`)

## 1. Problem Frame & Requirements Trace

This plan implements Feature `238-F` (Shipment `245-S`, wired with a `blocks` dependency on `244-S`), delivering Option 1 deliberated in `docs/decisions/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-deliberation.md`. Across `.backlogit/stash.jsonl` and `.backlogit/archive/stash.jsonl` (`340` active + `191` archived = `531` total records pre-harvest; `333` active + `198` archived = `531` total records post-harvest), the **7 consumed & archived stash entries** in `245-S` are `B99B661D`, `6EE60109`, `DF95BC45`, `B1F86C75`, `0A2BA2DE`, `6E3E768E`, and `50F5C620`, while the **2 partially-consumed living trackers** `EF9402A4` (delivering `R1`, `R4`, `R6`, and `R19` in Wave 3B and retaining `R2`, `R3`, `R7`–`R10`, `R17`, `R18`, and remaining Python/Node.js adapter rollout for subsequent waves) and `A34432A2` (delivering the pre-push hook/template temp-containment slice paired with `B99B661D` in `238.007-T`..`238.008-T` and retaining `start.sh`, `templates/scripts/start.{ps1,sh}.tmpl`, `.env.local.tmpl`, `docs/environment-setup.md`, and `startup_temp_reroute_test.go` for a subsequent startup-script wave) remain **ACTIVE** in `.backlogit/stash.jsonl`.

### 1.1 Operator Carry-Forward Authorization (`P-011` / `P-017`)

The working tree currently carries 3 uncommitted modified files from the pre-release `docline` migration verification:
1. `internal/verifyworkspace/skillrefs.go`
2. `internal/verifyworkspace/skillrefs_test.go`
3. `scripts/convert-to-gsd.ps1`

Per explicit operator instruction (`"Carry changes into the next feature branch and commit into that branch."`):
- **Zero Task-Budget Overlap**: None of `238.001-T`..`238.011-T` touches, reverts, or lists `internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`, or `scripts/convert-to-gsd.ps1` in its `## File Budget`. When `Ship` runs `gsd gate pipeline-topology --mode agent --shipment 245-S --phase pre_claim --json`, `.gsd/worktree-baseline.json` records those 3 paths in `ForeignPaths` with zero overlap against any task's `## File Budget` (`FOREIGN_FILE_OVERLAP` does not fire during `pre_claim` or `leaf-diff`).
- **Authorized Post-Task Carry-Forward Commit on the `245-S` Feature Branch**: After all 11 leaf tasks (`238.001-T`..`238.011-T`) complete their per-task commits on the `245-S` feature branch, `Ship` is authorized and instructed by the operator to stage and commit those 3 carried-forward files as an isolated literal-pathspec commit (`git --literal-pathspecs add -- internal/verifyworkspace/skillrefs.go internal/verifyworkspace/skillrefs_test.go scripts/convert-to-gsd.ps1` followed by `git --literal-pathspecs commit -m "chore(verifyworkspace): carry forward operator-authorized docline skillrefs and convert-to-gsd updates (P-011/P-017)" -- internal/verifyworkspace/skillrefs.go internal/verifyworkspace/skillrefs_test.go scripts/convert-to-gsd.ps1`), explicitly citing the operator's carry-forward directive (`"Carry changes into the next feature branch and commit into that branch."`) in both the commit message and the PR summary, and immediately re-capture `.gsd/worktree-baseline.json` via `.\.bin\gsd.exe gate pipeline-topology --mode agent --shipment 245-S --phase lifecycle --capture-baseline --json` before running pre-PR quality gates and multi-persona code review.

| Requirement ID | Source Stash / Deliberation | Summary | Target Units |
|---|---|---|---|
| `R-STRICT-DIFF` | `6EE60109` (`D1`) | Migrate legacy `gates.DiscoverChangedFiles` callers in `internal/testgraph/testgraph.go` (`RunSelective`, line 1042) and `internal/cli/cli.go` (`runGatePreReview` at line 1179 and `runTestGraph` `case "select":` at line 4014) to `gates.DiscoverChangedFilesStrict` / `gates.DiscoverChangedFilesSinceBase` (verifying `os.Stat(filepath.Join(g.Workspace, ".git"))` when `explicitFiles` is empty and enforcing `validateGitRevisionRef`, `!IsOptionLike`, `--` separator, `-z` NUL output, `core.quotepath=false`, and `SanitizedGitEnv()`), failing closed on invalid `--base` refs or Git errors, and pass a sanitized Git environment that preserves `GIT_CEILING_DIRECTORIES` to `RunSelective`'s child test runner. | `U1` (`238.001-T`) |
| `R-DOCSONLY-STASH-CONTAIN` | `DF95BC45` (`D2`) | Remove `rel == backlogRoot+"/stash.jsonl"` from `isPartAAllowedPath` (`internal/docsonlycheck/docsonlycheck.go:1365`) so `CompletionPhase` (`line 1589`) reaches `stashAppendProblem(repoRoot, p, byPath)` (`line 1648`) for regular `stash.jsonl` modifications; update the two Part A tests in `docsonlycheck_test.go`; emit explicit `SYMLINK` / `NOT_REGULAR_FILE` violations when `.gitignore` or `.gsd/config.yaml` is non-regular or symlinked; harden `sanitizedGitEnv()` case-insensitively across all `GIT_*` repo/object/config vars; and add non-blocking, workspace-root-handle-contained (`wsRoot, err := os.OpenRoot(root)`) `readRegularWorktreeFile` (enforcing `linkInPath(root, rel)` first, preserving `os.ErrNotExist` for missing candidates, traversing `rel` from `wsRoot` via `wsRoot.Lstat(rel)` + non-blocking leaf open (`wsRoot.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix, `wsRoot.Open(rel)` + `InspectRegularSingleLinkFile` on Windows), and verifying handle `f.Stat()` + pre/post `wsRoot.Lstat(rel)` `os.SameFile`) across `worktreeEntry`, `fingerprintedEntry`, `ReadManifestIDs`, `currentCopies`, `taskParent`, and `stashAppendProblem`, with both an ancestor-directory-swap regression (before leaf `Lstat`) and a post-`Lstat` FIFO-swap regression test. | `U2` (`238.002-T`) |
| `R-PREFLIGHT-HANDLE` | `B1F86C75` (`D3` Part A) | Set `cmd.Env = SanitizedGitEnv()` on all three `git` subprocesses (`ls-files`, `status`, `grep`) in `EvaluateLineEndingPreflight` (`internal/gates/line_endings.go:90–116`) and replace `os.ReadFile(full)` in the worker loop with non-blocking, workspace-root-handle-contained (`wsRoot, err := os.OpenRoot(root)`) `readPreflightCandidateFile` (walking actual ancestor directories via `ancestorDirsNoLinks(wsRoot, root, relPath)` without fabricated `"/x"` probes, skipping missing files `os.ErrNotExist` and contained initialized submodule/gitlink directories verified via `containedSubmoduleDirNoLinks(wsRoot, root, relPath)` before applying the regular-leaf `pathNoLinks(root, relPath)` check, opening regular leaves non-blockingly from `wsRoot`, and verifying `wsRoot.Lstat(relPath)`, `f.Stat()` `os.SameFile`, and post-read `wsRoot.Lstat(relPath)` `os.SameFile`), with `docs/x/` + `docs/guide.md`, initialized-submodule, ancestor-directory-swap, and post-`Lstat` FIFO-swap regressions in `internal/gates/line_endings_test.go`. | `U3` (`238.003-T`) |
| `R-LOCK-CAS-PRE` | `B1F86C75` (`D3` Part B) | Retry transient `errorSharingViolation` (`syscall.Errno(32)`) on `CreateFile` in `acquireOSLockFile` (`internal/ops/reviewlock_windows.go:62`, with injectable `createLockFileFunc` seam and immediate `continue` before the `errorAccessDenied` `fs.ErrNotExist` check) within the bounded `lockOpenAttempts` retry loop before returning `ErrRecordingActive`; and harden `CaptureFilePreState` (`internal/ops/caswrite.go:51`) to reject intermediate symlink/reparse ancestors and traverse `relPath` from a workspace-root handle `os.OpenRoot(root)` via `wsRoot.Lstat(relPath)` + `openContainedLeafReadOnly(wsRoot, relPath)` + `InspectRegularSingleLinkFile(f)` + pre/post `os.SameFile`, with an ancestor-directory-swap regression before leaf stat in `internal/ops/caswrite_test.go`. | `U4` (`238.004-T`) |
| `R-DEPLOY-URL-HARDEN` | `0A2BA2DE` (`D4`) | Validate configured `baseURL` (including in `RunUpdate` when `opts.Version != ""`) and initial download URLs via `validateReleaseEndpointURL` (`net/url.Parse`, requiring `https` or loopback `http://127.0.0.1` / `http://localhost` / `http://[::1]`, rejecting userinfo, query, fragment, bare `?#`, and unspecified/link-local IP literals), call `bundle.NormalizeSemver` before `bundle.IsValidSemver` in `ResolveReleaseTag` (`internal/deploy/deploy.go:147–214`), and enforce `validateDownloadRedirectURL` in `downloadFile` `CheckRedirect` (permitting signed query parameters on acceptable `https` download redirect destinations and loopback-to-loopback `http` redirects while refusing `>= 10` hops, userinfo, fragments, non-HTTPS/non-loopback schemes, HTTPS-to-HTTP downgrades across any hop, and non-loopback-to-loopback redirects) + `io.LimitReader` size cap (`maxDownloadFileBytes`) in `downloadFile` (`internal/deploy/deploy.go:1263–1285`), with a signed-query HTTPS redirect regression test in `internal/deploy/deploy_test.go`. | `U5` (`238.005-T`) |
| `R-INSTALL-SKILL-PROMPT` | `6E3E768E`, `50F5C620` (`D5`) | Add the missing 4-column Markdown table header under `**Status Variables**` at `.github/skills/install-harness/SKILL.md:265`, extend Step 4.4 item 8 (`lines 1729–1738`) to verify `gsd-dark-mode/SKILL.md` and `gsd-dark-mode.prompt.md` alongside `feature-flow-dark.prompt.md`, update `.github/prompts/install-harness.prompt.md:16` from `'all 14 remaining template skills'` to `'all remaining core template skills'`, and refresh `.gsd/harness-manifest.yaml` checksums. | `U6` (`238.006-T`) |
| `R-PREPUSH-TEMP` | `B99B661D`, pre-push slice of `A34432A2` (`D6`) | Configure in-repo `AGENT_TEMP_DIR` (`<repo_root>/.gsd/runtime/tmp` default, initializing `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` first before `\r` and backslash normalization under `set -u` in Bash, canonicalized via `[IO.Path]::GetFullPath` with `$env:AGENT_TEMP_DIR = $fullTemp` assignment in PowerShell and `pwd -P` in Bash, rejecting external/delimiter/`.git`/symlink-ancestor/reparse overrides, and validating all existing ancestor segments of the final selected path including after fallback for symlinks/reparse points BEFORE `mkdir -p` / `New-Item` runs), create directory, export `TEMP`/`TMP`/`TMPDIR`, and append `AGENT_TEMP_DIR` to `GIT_CEILING_DIRECTORIES` (using platform `CEILING_SEP` `;` on Windows and `:` on POSIX) across `.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, `templates/scripts/pre-push-quality-gates.ps1.tmpl`, and `templates/scripts/pre-push-quality-gates.sh.tmpl`, with contract and behavioral execution tests (including completely-absent `AGENT_TEMP_DIR` env under `set -u`, relative-override canonicalization, and pre-creation symlinked `.gsd`/`.gsd/runtime` rejection) in `internal/startupscript/pre_push_temp_containment_test.go`. | `U7` (`238.007-T`), `U8` (`238.008-T`) |
| `R-R1-PHASESPAN` | `EF9402A4` (`R1`, `D7`) | Implement machine-readable UTC phase and command/reviewer span recorder (`PhaseSpan`, `PhaseName` 10-state enum, `ValidateContiguousPhaseSpans` confirming non-overlapping contiguous phase totals equal the tranche span with `0s` overlap error, explicit `"unknown"` for unmeasured `active_cpu_ms` / `token_count`, mandatory `head_sha` and `command_or_reviewer_id`, and atomic LF-normalized JSONL persistence with `os.MkdirAll` before `ops.CASWriteWithBackoff`) in `internal/telemetry/phasespan.go` and `internal/telemetry/phasespan_test.go`. | `U9` (`238.009-T`) |
| `R-R6-R19-CLASSIFIER` | `EF9402A4` (`R6`, `R19`, `D8`) | Implement deterministic 6-category execution fault classifier (`FaultCategory`, `ClassifyExecutionFault`) and durable external attempt-counter & capability-token authority (`VerificationCounterStore` persisted via `os.MkdirAll` + `ops.CASWriteWithBackoff` under `.gsd/runtime/verification-counters.json` with `head_sha`, `scope`, raw `ticket.Token` SHA-256 recomputation via `hmac.Equal`, unconsumed active-token overwrite refusal `ErrVerificationTokenOutstanding`, audited operator-authorized interrupted-attempt recovery `RecoverInterruptedAttempt` / `RecoverInterruptedVerificationAttempt` retiring a lost pending token digest into `ConsumedTokenDigests` while preserving monotonic `attempt_ordinal` and `full_suite_attempts`, non-consuming `full_suite_attempts` on `env_prelaunch_fault` or preflight `LF` failure, fail-closed token replay / `head_sha` / `scope` mismatch rejection, and deterministic halt before a 4th consecutive identical error) in `internal/gates/fault_classifier.go` and `internal/gates/fault_classifier_test.go`. | `U10` (`238.010-T`) |
| `R-R4-VERIFYRUNNER` | `EF9402A4` (`R4`, `D9`) | Implement reusable workspace verification runner (`RunVerificationCommand` always recomputing live `HeadSHA` and `TreeDigest` immediately before launch and rejecting mismatched supplied `spec.HeadSHA`/`spec.TreeDigest` fail-closed with `ErrVerificationTreeStateMismatch`, `VerificationReceipt` schema `"1.0.0"`, `ComputeWorkspaceTreeDigest` hashing `HEAD` + `git ls-files -s -z` + `git status --porcelain=v1 -z` + on-disk SHA-256 digests of dirty/untracked regular files via an `ops`-local `sanitizedVerifyGitEnv`, and cross-platform child/grandchild process-tree supervision `runSupervisedFixedArgv` + `terminateProcessTree` on timeout/cancellation/overflow) in `internal/ops/verifyrunner.go` and `internal/ops/verifyrunner_test.go` that rejects vacuous or empty test commands (`[no tests to run]`, etc.), captures child-process panics and non-zero exits with `100%` stack-trace fidelity, enforces bounded log retention, and binds receipts to `tree_digest` and `head_sha`. | `U11` (`238.011-T`) |

---

## 2. Implementation Units

Every unit below is bounded to **at most 3 files** in `## File Budget`, has **zero file overlap** with any other unit in `238.001-T`..`238.011-T` (`26` total files == `26` unique files), has **zero overlap** with the 3 carried-forward files (`internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`, `scripts/convert-to-gsd.ps1`), declares `harness-surface:harness-architect` when touching production `.go` code under `internal/` and `harness-surface:none` when touching only skills/prompts/manifests/hooks/templates/tests per P-004, and fits within the 2-hour rule (`size: S` across all `11` tasks `238.001-T`..`238.011-T`, `unsized: 0`, `histogram: {"S": 11}`, `PASS` under `[SC-B1]` / `[SC-B5]`; `complexity: low` or `medium`).

### Unit 1 (`238.001-T`): Migrate Legacy `DiscoverChangedFiles` Callers in `internal/testgraph/testgraph.go` and `internal/cli/cli.go` to `DiscoverChangedFilesStrict` (`6EE60109`)

* **Covers**: `R-STRICT-DIFF` (`6EE60109`, `D1`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/testgraph/testgraph.go`
  - `internal/testgraph/testgraph_test.go`
  - `internal/cli/cli.go`
* **Behavioral RED Helper / Roster Test (`internal/testgraph/testgraph_test.go`)**:
  - Add RED roster test `TestRunSelectiveAndSelectFailClosedOnInvalidBaseRefAndUseStrictDiscovery` (marker `238.001-T:TestRunSelectiveAndSelectFailClosedOnInvalidBaseRefAndUseStrictDiscovery`) in `internal/testgraph/testgraph_test.go`.
  - In GREEN:
    * In `internal/testgraph/testgraph.go` (`RunSelective`, lines 1037–1070):
      - When `len(touched) == 0`, verify that `g.Workspace` is a Git repository (`if _, err := os.Stat(filepath.Join(g.Workspace, ".git")); err != nil { return nil, fmt.Errorf("workspace %q is not a git repository: %w", g.Workspace, err) }`) before calling `gates.DiscoverChangedFilesStrict`, so non-Git `t.TempDir()` directories located inside an enclosing checkout fail closed.
      - Replace `touched = gates.DiscoverChangedFiles(g.Workspace, false, ref)` with:
        ```go
        var dErr error
        touched, dErr = gates.DiscoverChangedFilesStrict(g.Workspace, false, ref)
        if dErr != nil {
            return nil, fmt.Errorf("discover changed files: %w", dErr)
        }
        ```
      - At line 1068 (`cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)`), build `env := gates.SanitizedGitEnv()` and re-append `GIT_CEILING_DIRECTORIES=<val>` when `os.LookupEnv("GIT_CEILING_DIRECTORIES")` is non-empty (`cmd.Env = env`), so selective test execution scrubs `GIT_DIR` / `GIT_WORK_TREE` / `GIT_INDEX_FILE` while preserving `GIT_CEILING_DIRECTORIES` set by `.githooks/pre-push.{ps1,sh}` (`U7`/`U8`).
    * In `internal/cli/cli.go`:
      - In `runGatePreReview` (lines 1168–1182): call `changed, err := gates.DiscoverChangedFilesSinceBase(".", baseRef)` and on `err != nil` write `writef(stderr, "gate pre-review changed-files discovery: %v\n", err)` and `return 2` (failing closed instead of passing `TargetFiles = nil`).
      - In `runTestGraph` `case "select":` (lines 4008–4016): when `len(touched) == 0`, verify `os.Stat(filepath.Join(g.Workspace, ".git")) == nil` and replace `touched = gates.DiscoverChangedFiles(g.Workspace, false, ref)` with:
        ```go
        var dErr error
        touched, dErr = gates.DiscoverChangedFilesStrict(g.Workspace, false, ref)
        if dErr != nil {
            writef(stderr, "Error discovering changed files: %v\n", dErr)
            return 1
        }
        ```
* **Acceptance Criteria**:
  1. `testgraph.RunSelective` fails closed with a non-nil error when `baseRef` (or `g.BaseRef` when `explicitFiles` is empty) is invalid (`--bad-flag`, `HEAD:path`, whitespace/control chars, or nonexistent revision) or when `g.Workspace` is not a valid Git repository.
  2. `testgraph.RunSelective` discovers NUL-delimited changed files containing spaces or non-ASCII characters via `gates.DiscoverChangedFilesStrict` and passes a sanitized Git environment that preserves `GIT_CEILING_DIRECTORIES` when invoking the selective test runner.
  3. `gsd gate pre-review --base <invalid-ref>` exits `2` with an error on `stderr` rather than falling back to a whole-workspace scan with `TargetFiles = nil`, and `gsd test-graph select --base <invalid-ref>` exits non-zero (`1`) with an error on `stderr`.
  4. Verification: `go test -count=1 ./internal/testgraph/... ./internal/cli/...` passes.

### Unit 2 (`238.002-T`): Fix `CompletionPhase` `stashAppendProblem` Reachability & Harden `TakeSnapshot` / `fingerprintedEntry` Against Directory Symlinks and Check-Then-Open TOCTOU (`DF95BC45`)

* **Covers**: `R-DOCSONLY-STASH-CONTAIN` (`DF95BC45`, `D2`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/docsonlycheck/docsonlycheck.go`
  - `internal/docsonlycheck/docsonlycheck_test.go`
* **Behavioral RED Helper / Roster Test (`internal/docsonlycheck/docsonlycheck_test.go`)**:
  - Add RED roster test `TestCompletionPhaseEnforcesStashAppendOnlyAndSnapshotRejectsSymlinkedAncestors` (marker `238.002-T:TestCompletionPhaseEnforcesStashAppendOnlyAndSnapshotRejectsSymlinkedAncestors`) in `internal/docsonlycheck/docsonlycheck_test.go`.
  - In GREEN (`internal/docsonlycheck/docsonlycheck.go` & `internal/docsonlycheck/docsonlycheck_test.go`):
    * Update `isPartAAllowedPath(rel, backlogRoot string) bool` (line 1365) to `return rel == ".gitignore" || rel == ".gsd/config.yaml"`, removing `|| rel == backlogRoot+"/stash.jsonl"` so that `<backlogRoot>/stash.jsonl` in `CompletionPhase` always reaches `else if p == backlogRoot+"/stash.jsonl"` (line 1647) and runs `stashAppendProblem(repoRoot, p, byPath)`.
    * Update existing Part A tests `TestCompletionPhaseAllowsPartAFilesAndIgnoresBaselineState` (`docsonlycheck_test.go:223–241`) and `TestCompletionPhaseAllowsDeletedPartAFiles` (`docsonlycheck_test.go:433–443`) so `.gitignore` and `.gsd/config.yaml` remain arbitrary-edit/delete Part A files (`ExitCode() == 0`), while `.backlogit/stash.jsonl` is verified both for valid `DEFERRED SCOPE EXPANSION` JSONL append (`ExitCode() == 0`) and for non-DSE overwrite/deletion (`ExitCode() == 1`, `BACKLOG_PATH_NOT_LIFECYCLE`).
    * Harden `sanitizedGitEnv()` (`docsonlycheck.go:137–146`) to match environment variable keys case-insensitively (`strings.ToUpper`) and scrub `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_CEILING_DIRECTORIES`, `GIT_DISCOVERY_ACROSS_FILESYSTEM`, `GIT_PREFIX`, and `GIT_CONFIG*`.
    * In `CompletionPhase` (lines 1589–1596): when `isPartAAllowedPath(p, backlogRoot)` is true (`.gitignore` or `.gsd/config.yaml`), if `linkInPath(repoRoot, p)` or `(inCur && !isPartAEntryRegular(curEntry))` holds, record a `SYMLINK` (when `linkInPath(repoRoot, p)`) or `NOT_REGULAR_FILE` implementation violation and `continue` (rather than falling through to `NOT_OWNED_PATH` / `OUTSIDE_DOCS_ROOT`).
    * Add `var testHookBeforeWorktreeLeafLstat func(relPath string)` and `var testHookAfterWorktreeLstat func(relPath string)`, and implement `readRegularWorktreeFile(root, rel string) ([]byte, os.FileInfo, error)` in `internal/docsonlycheck/docsonlycheck.go`:
      - Validates `normalizeRelPath(rel, "worktree path")` and `if linkInPath(root, rel)` -> returns `&DocsOnlyError{Message: fmt.Sprintf("INVALID_INPUT: backlog path %s is or sits under a symlink or reparse point", rel)}`;
      - Opens a workspace-root handle via `wsRoot, err := os.OpenRoot(root)` (`defer func() { _ = wsRoot.Close() }()`; never `os.OpenRoot(filepath.Dir(fullPath))`, which only confines the leaf to its immediate parent and would allow an ancestor swapped to an external-directory symlink before `Lstat` to pass stat, open, and `os.SameFile` checks);
      - Invokes `if testHookBeforeWorktreeLeafLstat != nil { testHookBeforeWorktreeLeafLstat(rel) }`;
      - Calls `lstatInfo, err := wsRoot.Lstat(rel)`; **if `errors.Is(err, os.ErrNotExist)`, returns `nil, nil, os.ErrNotExist`** so multi-candidate callers (`ReadManifestIDs`, `currentCopies`, `taskParent`) can `continue` to the next candidate (`queue/<id>.md` vs `archive/<id>.md`) and `TakeSnapshot` preserves missing-file handling; otherwise verifies `lstatInfo.Mode().IsRegular()`, `lstatInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0`, and `!backlogroot.IsSymlinkOrReparsePoint(fullPath)`;
      - Invokes `if testHookAfterWorktreeLstat != nil { testHookAfterWorktreeLstat(rel) }`;
      - Opens the leaf by traversing `rel` from the workspace-root handle `wsRoot` using a **non-blocking, root-handle-contained open** (`wsRoot.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix/POSIX and `wsRoot.Open(rel)` + `ops.InspectRegularSingleLinkFile(f)` on Windows; returning `nil, nil, os.ErrNotExist` if `errors.Is(err, os.ErrNotExist)`) so neither an ancestor directory swapped to an external symlink before leaf `Lstat` nor a post-`Lstat` swap to a named pipe (FIFO) can escape the workspace or block indefinitely in `open(2)` before `f.Stat()` or `os.SameFile` can reject it;
      - Stats `fStatInfo, err := f.Stat()` and verifies `fStatInfo.Mode().IsRegular()`, `fStatInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0`, and `os.SameFile(lstatInfo, fStatInfo)`, reads bytes via `io.ReadAll(f)`, and verifies post-read `postInfo, err := wsRoot.Lstat(rel)` matches `os.SameFile(fStatInfo, postInfo)`.
    * Update `worktreeEntry(repoRoot, relPath string)` (called from `TakeSnapshot` at line 727):
      - Before inspecting `fullPath`, if `dir := filepath.ToSlash(filepath.Dir(relPath)); dir != "." && dir != "" && linkInPath(repoRoot, dir)`, return `"other"` (so any dirty/untracked path under an intermediate symlinked or reparse-point directory is classified as `"other"` and rejected by `unfingerprintable`);
      - When `info.Mode().IsRegular()`, open the workspace root with `wsRoot, err := os.OpenRoot(repoRoot)` (`defer func() { _ = wsRoot.Close() }()`; never `os.OpenRoot(filepath.Dir(fullPath))`), verify `wsRoot.Lstat(relPath)` matches `os.SameFile(info, lstatInfo)`, open `f` non-blockingly from `wsRoot` (`wsRoot.OpenFile(relPath, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix; `wsRoot.Open(relPath)` + `ops.InspectRegularSingleLinkFile` on Windows), and verify `fStatInfo, err := f.Stat()` matches `os.SameFile(info, fStatInfo)` and post-read `wsRoot.Lstat(relPath)` matches `os.SameFile(fStatInfo, postInfo)` before hashing `LFSha256(raw)`.
    * Update `fingerprintedEntry(root string, entry Entry)` (line 447), `ReadManifestIDs` (line 840), `currentCopies` (line 960), `taskParent` (line 990), and `stashAppendProblem` (line 1084, replacing `os.Stat` + `os.ReadFile`) to read through `readRegularWorktreeFile(root, ...)`, and add both an ancestor-directory-swap regression subtest (swapping an intermediate ancestor directory to an external-directory symlink before leaf `Lstat`) and a post-`Lstat` FIFO-swap / non-regular replacement regression subtest in `internal/docsonlycheck/docsonlycheck_test.go`.
* **Acceptance Criteria**:
  1. In `CompletionPhase`, appending a valid `DEFERRED SCOPE EXPANSION` JSONL line to a clean `<backlogRoot>/stash.jsonl` passes with `0` violations, whereas overwriting, truncating, modifying existing lines, or appending a non-DSE entry to `<backlogRoot>/stash.jsonl` fails with a `BACKLOG_PATH_NOT_LIFECYCLE` lifecycle violation from `stashAppendProblem`.
  2. `TakeSnapshot` / `fingerprintedEntry` / `BaselinePhase` / `CompletionPhase` fail closed when a backlog `.md` file sits under an intermediate symlinked directory or when a worktree path sits under a symlinked parent directory (`SUBMODULE_DIRTY_AT_BASELINE` / `UNFINGERPRINTABLE_ENTRY` or `INVALID_INPUT`), including when an intermediate ancestor directory is swapped to an external-directory symlink after initial validation but before leaf `Lstat` (verified by an ancestor-swap regression subtest in `internal/docsonlycheck/docsonlycheck_test.go`).
  3. `readRegularWorktreeFile` and `worktreeEntry` traverse `rel` from a workspace-root handle (`os.OpenRoot(root)`) using a non-blocking leaf open before `f.Stat()` + `os.SameFile(lstatInfo, fStatInfo)`, preserve `os.ErrNotExist` for absent candidate paths, and reject a leaf swapped between `Lstat` and `OpenFile` / `Stat` (including a post-`Lstat` swap to a FIFO/named pipe without blocking, verified by a regression subtest in `internal/docsonlycheck/docsonlycheck_test.go`).
  4. Verification: `go test -count=1 ./internal/docsonlycheck/...` passes.

### Unit 3 (`238.003-T`): Harden `EvaluateLineEndingPreflight` with `SanitizedGitEnv()` and Handle-Bound `os.SameFile` Reads (`B1F86C75` Part A)

* **Covers**: `R-PREFLIGHT-HANDLE` (`B1F86C75`, `D3` Part A)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/gates/line_endings.go`
  - `internal/gates/line_endings_test.go`
* **Behavioral RED Helper / Roster Test (`internal/gates/line_endings_test.go`)**:
  - Add RED roster test `TestEvaluateLineEndingPreflight_SanitizedGitEnvAndHandleBoundSameFile` (marker `238.003-T:TestEvaluateLineEndingPreflight_SanitizedGitEnvAndHandleBoundSameFile`) in `internal/gates/line_endings_test.go`.
  - In GREEN (`internal/gates/line_endings.go`):
    * Set `cmd.Env = SanitizedGitEnv()`, `statusCmd.Env = SanitizedGitEnv()`, and `grepCmd.Env = SanitizedGitEnv()` on the three `exec.CommandContext` calls in `EvaluateLineEndingPreflight` (`lines 90–116`).
    * Add `var testHookBeforePreflightLeafLstat func(relPath string)`, `var testHookAfterPreflightLstat func(relPath string)`, `ancestorDirsNoLinks(wsRoot *os.Root, root, relPath string) bool`, `containedSubmoduleDirNoLinks(wsRoot *os.Root, root, relPath string) bool`, and helper `readPreflightCandidateFile(root, relPath string) ([]byte, bool, error)` in `internal/gates/line_endings.go`:
      - Opens the workspace root handle via `wsRoot, err := os.OpenRoot(root)` (`defer func() { _ = wsRoot.Close() }()`; never `os.OpenRoot(filepath.Dir(full))`);
      - First walks the actual ancestor directory components of `relPath` (`parts[:len(parts)-1]`) via `ancestorDirsNoLinks(wsRoot, root, relPath)` (inspecting each ancestor directory via `wsRoot.Lstat(curRel)` and verifying `st.IsDir() && st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !isReparsePoint(st)` without ever probing a fabricated `dir+"/x"` child, so an ordinary `docs/x/` subdirectory alongside `docs/guide.md` is never rejected) before inspecting the leaf;
      - Invokes `if testHookBeforePreflightLeafLstat != nil { testHookBeforePreflightLeafLstat(relPath) }` and runs `st, lerr := wsRoot.Lstat(relPath)`:
      - If `errors.Is(lerr, os.ErrNotExist)`, returns `nil, true, nil` (missing/deleted tracked file skipped cleanly);
      - If `lerr == nil && st.IsDir() && st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !isReparsePoint(st) && containedSubmoduleDirNoLinks(wsRoot, root, relPath)`, returns `nil, true, nil` (initialized submodule / gitlink directory entry from `git ls-files`, verified across all directory segments of `relPath` without probing `relPath+"/x"`, skipped cleanly **before** applying `pathNoLinks(root, relPath)` or the regular-leaf check);
      - Then checks `if !pathNoLinks(root, relPath)` and verifies `lerr == nil && st.Mode().IsRegular() && st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !isReparsePoint(st)` (returning `nil, false, fmt.Errorf("unsafe workspace file %q", relPath)` on failure);
      - Invokes `if testHookAfterPreflightLstat != nil { testHookAfterPreflightLstat(relPath) }`;
      - Opens the leaf by traversing `relPath` from the workspace-root handle `wsRoot` using a **non-blocking, root-handle-contained open** (`wsRoot.OpenFile(relPath, os.O_RDONLY|syscall.O_NONBLOCK, 0)` on Unix/POSIX and `wsRoot.Open(relPath)` + `ops.InspectRegularSingleLinkFile(f)` on Windows; returning `nil, true, nil` if `errors.Is(err, os.ErrNotExist)`) so neither an ancestor directory swapped to an external symlink before leaf `Lstat` nor a post-`Lstat` swap to a named pipe (FIFO) can escape the workspace or block indefinitely in `open(2)`;
      - Stats `fStat, err := f.Stat()` and verifies `fStat.Mode().IsRegular()`, `fStat.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0`, `!isReparsePoint(fStat)`, and `os.SameFile(st, fStat)` (returning `fmt.Errorf("unsafe workspace file %q: file identity changed during open", relPath)` on mismatch);
      - Reads bytes via `io.ReadAll(f)`, then re-stats `postSt, perr := wsRoot.Lstat(relPath)` and verifies `perr == nil && postSt.Mode().IsRegular() && os.SameFile(fStat, postSt)`.
* **Acceptance Criteria**:
  1. `EvaluateLineEndingPreflight` succeeds even when the caller process environment has poisoned `GIT_DIR`, `GIT_WORK_TREE`, or `GIT_INDEX_FILE` variables pointing outside the workspace.
  2. `EvaluateLineEndingPreflight` skips missing/deleted files and initialized submodule/gitlink directories cleanly (`0` errors, verified by an initialized-submodule directory regression subtest in `internal/gates/line_endings_test.go`), and passes cleanly when an ordinary directory `docs/` contains both a sibling `docs/x/` subdirectory and a tracked regular file `docs/guide.md` (verified by a `docs/x/` + `docs/guide.md` regression subtest in `internal/gates/line_endings_test.go`), while failing closed with an `"unsafe workspace file"` error if a candidate file sits under a symlinked parent directory (including when an ancestor directory is swapped to an external-directory symlink before the leaf `Lstat`, verified by an ancestor-swap regression subtest) or is replaced (with a FIFO/named pipe, symlink, or another file) between `Lstat` and the non-blocking root-handle-contained open / `f.Stat()` (verified by a FIFO-swap / non-regular replacement regression subtest in `internal/gates/line_endings_test.go`).
  3. Verification: `go test -count=1 ./internal/gates/...` passes.

### Unit 4 (`238.004-T`): Retry Transient `ERROR_SHARING_VIOLATION` in `acquireOSLockFile` & Harden `CaptureFilePreState` with `InspectRegularSingleLinkFile` (`B1F86C75` Part B)

* **Covers**: `R-LOCK-CAS-PRE` (`B1F86C75`, `D3` Part B)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (3 files)**:
  - `internal/ops/reviewlock_windows.go`
  - `internal/ops/caswrite.go`
  - `internal/ops/caswrite_test.go`
* **Behavioral RED Helper / Roster Test (`internal/ops/caswrite_test.go`)**:
  - Add RED roster test `TestCaptureFilePreStateSingleLinkAndWindowsLockSharingRetry` (marker `238.004-T:TestCaptureFilePreStateSingleLinkAndWindowsLockSharingRetry`) in `internal/ops/caswrite_test.go`.
  - In GREEN:
    * In `internal/ops/reviewlock_windows.go`:
      - Add injectable package variable `var createLockFileFunc = syscall.CreateFile`.
      - In `acquireOSLockFile(lockAbs string)` (lines 55–77): call `createLockFileFunc` instead of `syscall.CreateFile` directly; when `errors.Is(err, errorSharingViolation)` occurs, re-check `rejectUnsafeLockLeaf(lockAbs)` for `ErrPathEscape` and **immediately `continue`** the bounded `for attempt := 0; attempt < lockOpenAttempts; attempt++` retry loop (`32` attempts * `2ms`, before the `errorAccessDenied` `fs.ErrNotExist` check at line 74); if `!opened` after `lockOpenAttempts`, `return nil, ErrRecordingActive`.
    * In `internal/ops/caswrite.go` (`CaptureFilePreState`, lines 51–86):
      - Add `var testHookBeforeCaptureLeafLstat func(relPath string)`; after `_, err := ResolveContainedPath(root, relPath)`, walk every ancestor segment of `relPath` below `root` to reject any intermediate symlink or reparse point with `ErrPathEscape`, open the workspace root handle via `wsRoot, err := os.OpenRoot(root)` (`defer func() { _ = wsRoot.Close() }()`; never `os.OpenRoot(filepath.Dir(path))`), invoke `if testHookBeforeCaptureLeafLstat != nil { testHookBeforeCaptureLeafLstat(relPath) }`, inspect the leaf via `info, err := wsRoot.Lstat(relPath)` (returning `pre, nil` on `errors.Is(err, fs.ErrNotExist)` and rejecting `info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0`, `!info.Mode().IsRegular()`, or `backlogroot.IsSymlinkOrReparsePoint(filepath.Join(root, relPath))` with `ErrPathEscape`), open the leaf by traversing `relPath` from `wsRoot` via `f, err := openContainedLeafReadOnly(wsRoot, relPath)` (`defer func() { _ = f.Close() }()`), call `if err := InspectRegularSingleLinkFile(f); err != nil { return pre, err }` (rejecting hard-linked `nlink > 1` or reparse-point files with `ErrPathEscape`), verify `opened, err := f.Stat()` matches `os.SameFile(info, opened)`, read bytes from `f`, and verify post-read `InspectRegularSingleLinkFile(f)` and `after, err := wsRoot.Lstat(relPath)` (`os.SameFile(info, after)`), with an ancestor-directory-swap regression subtest before the leaf stat in `internal/ops/caswrite_test.go`.
* **Acceptance Criteria**:
  1. `CaptureFilePreState` traverses `relPath` from a workspace-root handle (`os.OpenRoot(root)`) and rejects a hard-linked target file (`nlink > 1`), a symlinked/reparse leaf, an intermediate in-repo directory symlink, an ancestor directory swapped to an external-directory symlink before the leaf stat (verified by an ancestor-swap regression subtest in `internal/ops/caswrite_test.go`), or a replaced leaf with `ErrPathEscape` / `ErrCASConflict` before returning pre-state bytes.
  2. On Windows, `acquireOSLockFile` retries transient `ERROR_SHARING_VIOLATION` (`syscall.Errno(32)`) across early attempts and succeeds when the sharing violation clears within `lockOpenAttempts`, while still returning `ErrRecordingActive` when the lock remains held across all `lockOpenAttempts`.
  3. Verification: `go test -count=1 ./internal/ops/...` passes.

### Unit 5 (`238.005-T`): Harden `deploy.ResolveReleaseTag` and `deploy.downloadFile` URL Validation, `NormalizeSemver` & Redirect/Size Bounds (`0A2BA2DE`)

* **Covers**: `R-DEPLOY-URL-HARDEN` (`0A2BA2DE`, `D4`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/deploy/deploy.go`
  - `internal/deploy/deploy_test.go`
* **Behavioral RED Helper / Roster Test (`internal/deploy/deploy_test.go`)**:
  - Add RED roster test `TestResolveReleaseTagAndDownloadFileURLSemverAndRedirectHardening` (marker `238.005-T:TestResolveReleaseTagAndDownloadFileURLSemverAndRedirectHardening`) in `internal/deploy/deploy_test.go`.
  - In GREEN (`internal/deploy/deploy.go`):
    * Add `var maxDownloadFileBytes int64 = 256 << 20` (256 MiB default, overridable in package tests) and `const maxDownloadRedirects = 10`.
    * Implement `validateReleaseEndpointURL(rawURL string) (*url.URL, error)` for configured `baseURL` and initial release/asset endpoint URLs:
      - Parses `trimmed := strings.TrimSpace(rawURL)` via `u, err := url.Parse(trimmed)`; rejects `err != nil`, `strings.ContainsAny(trimmed, "?#")`, `u.Scheme == ""`, `u.Host == ""`, `u.User != nil`, `u.RawQuery != ""` or `u.ForceQuery`, `u.Fragment != ""`, and unspecified (`0.0.0.0`, `::`) or link-local (`169.254.0.0/16`, `fe80::/10`) IP literals (`ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast()`).
      - Enforces scheme: allows `strings.EqualFold(u.Scheme, "https")`, or `strings.EqualFold(u.Scheme, "http")` ONLY when `isLoopbackHost(u.Hostname())` is true (`"127.0.0.1"`, `"localhost"`, or `"::1"`). Rejects non-loopback `http://` and all other schemes fail-closed.
      - Also call `validateReleaseEndpointURL(baseURL)` in `RunUpdate` (`internal/deploy/deploy.go:1448`) when `opts.Version != ""` before `buildImmutableTagAssetBaseURL`.
    * Implement `validateDownloadRedirectURL(target *url.URL, via []*http.Request) error` for `downloadFile` `CheckRedirect` hops:
      - Rejects `len(via) >= maxDownloadRedirects`, `target == nil`, `target.Scheme == ""`, `target.Host == ""`, `target.User != nil`, `target.Fragment != ""` or `strings.Contains(target.String(), "#")`, and unspecified (`0.0.0.0`, `::`) or link-local (`169.254.0.0/16`, `fe80::/10`) IP literals.
      - **Permits query parameters (`target.RawQuery` / `target.ForceQuery`)** on acceptable redirect destinations (`https` download redirect destinations — such as GitHub's signed CDN `objects.githubusercontent.com` / `release-assets.githubusercontent.com` URLs — and loopback-to-loopback `http` redirects when `via[0].URL.Scheme == "http"` and `isLoopbackHost(via[0].URL.Hostname())`).
      - Enforces scheme, downgrade, and cross-origin loopback protections: requires `strings.EqualFold(target.Scheme, "https")` or (`strings.EqualFold(target.Scheme, "http")` && `isLoopbackHost(target.Hostname())`), rejects any HTTPS-to-HTTP downgrade across `via` (`strings.EqualFold(via[0].URL.Scheme, "https") && !strings.EqualFold(target.Scheme, "https")` or `strings.EqualFold(via[len(via)-1].URL.Scheme, "https") && !strings.EqualFold(target.Scheme, "https")`), and rejects any redirect from a non-loopback origin (`!isLoopbackHost(via[0].URL.Hostname())`) to a loopback target (`isLoopbackHost(target.Hostname())`).
    * In `ResolveReleaseTag(ctx context.Context, baseURL string)`:
      - Validate `b` via `validateReleaseEndpointURL(b)` before the `/releases/download/` fast path and before probing `probeBase`.
      - In the `/releases/download/` fast path: normalize `seg` via `ver := bundle.NormalizeSemver(seg)` before checking `bundle.IsValidSemver(ver)`.
      - When extracting `rawCandidate` from `Location`: reject any `Location` containing `?` or `#`; if `loc` contains `://` or starts with `//`, parse and validate it via `validateReleaseEndpointURL`, refuse HTTPS-to-HTTP downgrades (`strings.EqualFold(req.URL.Scheme, "https") && !strings.EqualFold(locURL.Scheme, "https")`), and refuse cross-origin redirects from a non-loopback origin (`!isLoopbackHost(req.URL.Hostname())`) to a loopback target (`isLoopbackHost(locURL.Hostname())`).
      - Normalize `rawCandidate` via `ver := bundle.NormalizeSemver(rawCandidate)` before checking `bundle.IsValidSemver(ver)` (and reject `rawCandidate == ""` or `!bundle.IsValidSemver(ver)`).
    * In `downloadFile(rawURL, dst string, mode os.FileMode)`:
      - Validate `initialURL, err := validateReleaseEndpointURL(rawURL)` before creating the request.
      - Execute the request with a dedicated `&http.Client` (`Timeout: 60 * time.Second`) whose `CheckRedirect` policy calls `validateDownloadRedirectURL(req.URL, via)`.
      - Read the response body via `io.ReadAll(io.LimitReader(resp.Body, maxDownloadFileBytes+1))` and fail closed with an error before writing `dst` if `int64(len(raw)) > maxDownloadFileBytes`.
* **Acceptance Criteria**:
  1. `ResolveReleaseTag`, `downloadFile` (on its initial `rawURL`), and `RunUpdate` (including when `opts.Version != ""`) reject non-loopback `http://` URLs, `file://`/`ftp://` schemes, unspecified/link-local IP literals (`0.0.0.0`, `169.254.169.254`, `fe80::1`), and URLs containing userinfo (`user:pass@`), query strings (`?foo=bar`), or fragments (`#frag` or bare `#`).
  2. `ResolveReleaseTag` accepts loopback `http://127.0.0.1:...`, `http://localhost:...`, and `http://[::1]:...` as well as `https://...`, normalizes `vX.Y.Z` / `X.Y.Z` via `bundle.NormalizeSemver` before `bundle.IsValidSemver`, and rejects invalid semver tags or `Location` headers with query/fragment, HTTPS-to-HTTP downgrades, or non-loopback-to-loopback redirects.
  3. `downloadFile` permits redirects from a query-free release asset URL to a signed `https` download URL carrying query parameters (e.g. `?X-Amz-Signature=...&token=...`, verified by a regression subtest in `internal/deploy/deploy_test.go`), while refusing userinfo, fragments, non-HTTPS/non-loopback schemes, HTTPS-to-HTTP downgrade redirects (including to loopback HTTP when the initial request was HTTPS), redirects from non-loopback origins to loopback hosts, `>= maxDownloadRedirects` hops, and response bodies exceeding `maxDownloadFileBytes`.
  4. Verification: `go test -count=1 ./internal/deploy/...` passes.

### Unit 6 (`238.006-T`): Repair `install-harness` `Status Variables` Table Split, Extend Step 4.4 `gsd-dark-mode` Verification, Align `install-harness.prompt.md`, and Refresh `.gsd/harness-manifest.yaml` Checksums (`6E3E768E`, `50F5C620`)

* **Covers**: `R-INSTALL-SKILL-PROMPT` (`6E3E768E`, `50F5C620`, `D5`)
* **Dependencies**: None
* **Execution Posture**: `standard` (`harness-surface:none` — Markdown skill/prompt + YAML manifest only)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `.github/skills/install-harness/SKILL.md`
  - `.github/prompts/install-harness.prompt.md`
  - `.gsd/harness-manifest.yaml`
* **Implementation Details**:
  - In `.github/skills/install-harness/SKILL.md`:
    1. Immediately below `**Status Variables** (derived from registry.status_values — these map abstract status names to tool-specific strings):` (around line 265), insert the 4-column table header row and separator row:
       ```markdown
       | Template Variable | Source | Example (backlogit) | Example (backlog-md) |
       |---|---|---|---|
       ```
       so the `Status Variables` table is a well-formed Markdown table.
    2. In Step 4.4 item 8 (`8. **Dark factory verification** (when P-017, gsd-dark-mode, or feature-flow-dark is installed):`, around lines 1729–1738), update the item heading and sub-item `e.` so it explicitly verifies `gsd-dark-mode/SKILL.md` (`.github/skills/gsd-dark-mode/SKILL.md`) and `gsd-dark-mode.prompt.md` (`.github/prompts/gsd-dark-mode.prompt.md`) alongside `feature-flow-dark.prompt.md`.
  - In `.github/prompts/install-harness.prompt.md`:
    1. On line 16, change `and all 14 remaining template skills` to `and all remaining core template skills`.
  - In `.gsd/harness-manifest.yaml`:
    1. Refresh the `checksum` values (computed over LF-normalized UTF-8 without BOM bytes) and append provenance notes for `.github/skills/install-harness/SKILL.md` and `.github/prompts/install-harness.prompt.md`.
* **Acceptance Criteria**:
  1. `.github/skills/install-harness/SKILL.md` has a complete 4-column Markdown table header under `**Status Variables**` and Step 4.4 item 8 verifies `gsd-dark-mode/SKILL.md` and `gsd-dark-mode.prompt.md` alongside `feature-flow-dark.prompt.md`.
  2. `.github/prompts/install-harness.prompt.md` line 16 states `and all remaining core template skills` (matching `.github/skills/install-harness/SKILL.md:622`).
  3. `.gsd/harness-manifest.yaml` checksums for `.github/skills/install-harness/SKILL.md` and `.github/prompts/install-harness.prompt.md` match the on-disk LF-normalized SHA-256 digests (`gsd verify-workspace --workspace .` reports 0 checksum mismatches on both artifacts).
  4. Verification: `go test -count=1 ./internal/verifyworkspace/... ./internal/detectors/doc/...` passes.

### Unit 7 (`238.007-T`): Configure In-Repo `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` Containment in `.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, and `templates/scripts/pre-push-quality-gates.ps1.tmpl` (`B99B661D` & Pre-Push Slice of `A34432A2` Part 1)

* **Covers**: `R-PREPUSH-TEMP` (`B99B661D`, pre-push slice of `A34432A2`, `D6` Part 1)
* **Dependencies**: None
* **Execution Posture**: `standard` (`harness-surface:none` — hook scripts and `.ps1.tmpl` template only)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (3 files)**:
  - `.githooks/pre-push.ps1`
  - `.githooks/pre-push.sh`
  - `templates/scripts/pre-push-quality-gates.ps1.tmpl`
* **Implementation Details**:
  - In `.githooks/pre-push.ps1` and `templates/scripts/pre-push-quality-gates.ps1.tmpl`:
    * Resolve `$RepoRoot = [IO.Path]::GetFullPath((& git rev-parse --show-toplevel).Trim())` and `Set-Location -LiteralPath $RepoRoot`.
    * Resolve `$DefaultAgentTempDir = Join-Path $RepoRoot ".gsd\runtime\tmp"`.
    * Validate candidate `$env:AGENT_TEMP_DIR`: if unset/whitespace, or if it contains `[IO.Path]::PathSeparator` (`;`), or if `$fullTemp = [IO.Path]::GetFullPath($env:AGENT_TEMP_DIR)` does not lie strictly under `$RepoRoot` (`$RepoRoot.TrimEnd('\','/') + [IO.Path]::DirectorySeparatorChar`), or if `$fullTemp` targets `$RepoRoot\.git` (or under `.git\`), or if any existing ancestor or leaf segment of `$fullTemp` below `$RepoRoot` has `[IO.FileAttributes]::ReparsePoint`, fall back to `$fullTemp = $DefaultAgentTempDir`; then **assign the canonical absolute path back (`$env:AGENT_TEMP_DIR = $fullTemp`)** before directory creation and export so valid relative overrides are always canonicalized to an absolute path.
    * **Before calling `New-Item -ItemType Directory`**, walk every existing ancestor/leaf segment of the final selected `$env:AGENT_TEMP_DIR` below `$RepoRoot` (including after fallback to `$DefaultAgentTempDir`, checking `.gsd`, `.gsd\runtime`, and `$env:AGENT_TEMP_DIR`) and fail closed with `exit 1` without creating any directories if any existing segment has `[IO.FileAttributes]::ReparsePoint`.
    * Create the directory (`New-Item -ItemType Directory -Force -Path $env:AGENT_TEMP_DIR -ErrorAction Stop | Out-Null`), set `$env:TEMP = $env:AGENT_TEMP_DIR`, `$env:TMP = $env:AGENT_TEMP_DIR`, `$env:TMPDIR = $env:AGENT_TEMP_DIR`, and append `$env:AGENT_TEMP_DIR` to `$env:GIT_CEILING_DIRECTORIES` using `[IO.Path]::PathSeparator` so any test run during `git push` writes temp files inside `.gsd/runtime/tmp` and stops Git repository discovery at `$env:AGENT_TEMP_DIR`.
  - In `.githooks/pre-push.sh`:
    * Resolve `GIT_TOPLEVEL` via `git rev-parse --show-toplevel`, `cd "$GIT_TOPLEVEL" || exit 1`, and canonicalize `REPO_ROOT` via `pwd -P`.
    * Select the platform `GIT_CEILING_DIRECTORIES` separator: when `GIT_TOPLEVEL` matches `^[A-Za-z]:/` (Git for Windows `bash.exe`), set `CEILING_SEP=";"` and `CEILING_ROOT="$GIT_TOPLEVEL"`, else set `CEILING_SEP=":"` and `CEILING_ROOT="$REPO_ROOT"`.
    * Resolve `DEFAULT_AGENT_TEMP_DIR="$REPO_ROOT/.gsd/runtime/tmp"`.
    * **Initialize `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` first** (so `set -u` / `set -uo pipefail` never aborts with an unbound-variable error when `AGENT_TEMP_DIR` is absent from the caller environment), strip any trailing `\r` (`AGENT_TEMP_DIR="${AGENT_TEMP_DIR%$'\r'}"`), normalize backslashes in `AGENT_TEMP_DIR` (`AGENT_TEMP_DIR="${AGENT_TEMP_DIR//\\//}"`), and if `$AGENT_TEMP_DIR` is a non-empty relative path (does not start with `/` or `[A-Za-z]:/`), anchor it under `$REPO_ROOT` (`"$REPO_ROOT/${AGENT_TEMP_DIR#./}"`). Validate `$AGENT_TEMP_DIR`: if empty, contains `:` or `;` or `..`, targets `*/.git` or `*/.git/*`, does not start with `"$REPO_ROOT/"`, or has any existing symlink (`-L`) ancestor segment below `$REPO_ROOT`, set `AGENT_TEMP_DIR="$DEFAULT_AGENT_TEMP_DIR"`.
    * **Before running `mkdir -p "$AGENT_TEMP_DIR"`**, validate every existing ancestor/leaf prefix segment of the final selected `AGENT_TEMP_DIR` below `$REPO_ROOT` (including after fallback to `DEFAULT_AGENT_TEMP_DIR`, checking `$REPO_ROOT/.gsd`, `$REPO_ROOT/.gsd/runtime`, and `$AGENT_TEMP_DIR`) and fail closed with `exit 1` without creating directories if any existing segment is a symlink (`[ -L "$cur" ]`).
    * Run `mkdir -p "$AGENT_TEMP_DIR" || exit 1`, verify `[ -d "$AGENT_TEMP_DIR" ] && [ ! -L "$AGENT_TEMP_DIR" ] || exit 1`, and verify that its physical canonical path `RESOLVED_AGENT_TEMP_DIR` (resolved via `cd -P -- "$AGENT_TEMP_DIR" && pwd -P`) equals `"$AGENT_TEMP_DIR"` and starts with `"$REPO_ROOT/"`.
    * Export `AGENT_TEMP_DIR`, `TEMP="$AGENT_TEMP_DIR"`, `TMP="$AGENT_TEMP_DIR"`, `TMPDIR="$AGENT_TEMP_DIR"`, and append `"$AGENT_TEMP_DIR"` (plus `"$CEILING_ROOT/${AGENT_TEMP_DIR#"$REPO_ROOT"/}"` on Git for Windows when distinct) to `GIT_CEILING_DIRECTORIES` using `$CEILING_SEP`.
* **Acceptance Criteria**:
  1. `.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, and `templates/scripts/pre-push-quality-gates.ps1.tmpl` initialize `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` before `\r` and backslash normalization in Bash (so `set -u` never aborts when `AGENT_TEMP_DIR` is absent from the environment), canonicalize valid relative in-repo `AGENT_TEMP_DIR` overrides to absolute paths under `<repo_root>`, default or fall back to `<repo_root>/.gsd/runtime/tmp` on unset or invalid overrides, validate all existing ancestor/leaf segments of the final selected path (including after fallback) for symlinks/reparse points **before** `mkdir -p` / `New-Item` runs (failing closed `exit 1` without touching external symlink targets), create the directory, export `AGENT_TEMP_DIR`/`TEMP`/`TMP`/`TMPDIR`, and append the canonical absolute `AGENT_TEMP_DIR` to `GIT_CEILING_DIRECTORIES` using the platform-correct separator (`;` on Windows, `:` on POSIX).
  2. All existing tests in `internal/verifyworkspace/prepush_render_test.go` and `internal/markdownlintscope/scope_test.go` pass.
  3. Verification: `go test -count=1 ./internal/verifyworkspace/... ./internal/markdownlintscope/...` passes.

### Unit 8 (`238.008-T`): Configure In-Repo `AGENT_TEMP_DIR` and `GIT_CEILING_DIRECTORIES` Containment in `templates/scripts/pre-push-quality-gates.sh.tmpl` & Add Contract Tests (`B99B661D` & Pre-Push Slice of `A34432A2` Part 2)

* **Covers**: `R-PREPUSH-TEMP` (`B99B661D`, pre-push slice of `A34432A2`, `D6` Part 2)
* **Dependencies**: `238.007-T`
* **Execution Posture**: `standard` (`harness-surface:none` — `.sh.tmpl` template and `*_test.go` test file only)
* **Sizing**: `size: S`, `complexity: low`, `harness-surface:none`
* **File Budget (2 files)**:
  - `templates/scripts/pre-push-quality-gates.sh.tmpl`
  - `internal/startupscript/pre_push_temp_containment_test.go`
* **Implementation Details**:
  - In `templates/scripts/pre-push-quality-gates.sh.tmpl`:
    * Immediately after resolving `GIT_TOPLEVEL` via `git rev-parse --show-toplevel`, `cd "$GIT_TOPLEVEL" || exit 1`, and canonicalizing `REPO_ROOT` via `pwd -P`, apply the exact same `AGENT_TEMP_DIR` (`$REPO_ROOT/.gsd/runtime/tmp` default, **initializing `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` first before `AGENT_TEMP_DIR="${AGENT_TEMP_DIR%$'\r'}"` and `AGENT_TEMP_DIR="${AGENT_TEMP_DIR//\\//}"` so `set -u` never aborts when `AGENT_TEMP_DIR` is absent from the environment**, relative-override canonicalization under `$REPO_ROOT`, external/delimiter/`.git`/`..`/symlink-ancestor override reset, **pre-`mkdir` ancestor symlink validation of the final selected path including after fallback to `$DEFAULT_AGENT_TEMP_DIR` failing closed `exit 1` before `mkdir -p` runs**), `mkdir -p "$AGENT_TEMP_DIR"`, physical `pwd -P` verification, `export AGENT_TEMP_DIR TEMP TMP TMPDIR`, and `$CEILING_SEP`-separated `export GIT_CEILING_DIRECTORIES` logic as `.githooks/pre-push.sh`.
  - In `internal/startupscript/pre_push_temp_containment_test.go`:
    * Add `TestPrePushHooksAndTemplatesEnforceInRepoTempAndGitCeilingContainment` testing all four scripts (`.githooks/pre-push.ps1`, `.githooks/pre-push.sh`, `templates/scripts/pre-push-quality-gates.ps1.tmpl`, `templates/scripts/pre-push-quality-gates.sh.tmpl`):
      1. Asserts structural parity across all four scripts (`AGENT_TEMP_DIR`, `.gsd/runtime/tmp`, `TEMP`, `TMP`, `TMPDIR`, `GIT_CEILING_DIRECTORIES`, and `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` initialization before normalization in both `.sh` scripts).
      2. Executes rendered `.ps1` and `.sh` hooks inside a temporary Git repository with a probe gate command that creates a child directory inside `$TEMP` and runs `git -C <child_dir> rev-parse --git-dir`, verifying that:
         - When `AGENT_TEMP_DIR` is **completely absent/unset from the process environment** (`cmd.Env` constructed with `AGENT_TEMP_DIR` omitted altogether, not merely `AGENT_TEMP_DIR=""`), both `.ps1` and `.sh` hooks succeed under `set -uo pipefail` without an unbound-variable error, and `TEMP`, `TMP`, `TMPDIR`, and `AGENT_TEMP_DIR` all resolve to `<repo>/.gsd/runtime/tmp`;
         - `<repo>/.gsd/runtime/tmp` exists as a regular directory;
         - `git -C <child_dir> rev-parse --git-dir` exits non-zero (`not a git repository`), proving `GIT_CEILING_DIRECTORIES` isolates temp-dir fixtures from the enclosing repository (including when `GIT_CEILING_DIRECTORIES` already contains a prior entry in the parent environment);
         - A valid relative `AGENT_TEMP_DIR` override (e.g. `.gsd/runtime/custom-tmp`) is canonicalized to its full absolute path `<repo>/.gsd/runtime/custom-tmp` in `AGENT_TEMP_DIR`, `TEMP`, `TMP`, `TMPDIR`, and `GIT_CEILING_DIRECTORIES`;
         - An external `AGENT_TEMP_DIR` pointing outside `<repo>` or through a symlinked directory is overridden back to `<repo>/.gsd/runtime/tmp`;
         - An existing symlinked `.gsd` or `.gsd/runtime` (including after fallback from an invalid `AGENT_TEMP_DIR` override) is rejected (`exit 1`) **before** `mkdir -p` / `New-Item` runs and leaves the external symlink target completely untouched.
* **Acceptance Criteria**:
  1. `templates/scripts/pre-push-quality-gates.sh.tmpl` initializes `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` before `\r` and backslash normalization under `set -u`, and configures `AGENT_TEMP_DIR`, pre-`mkdir` ancestor symlink validation (including after fallback), `TEMP`, `TMP`, `TMPDIR`, and `GIT_CEILING_DIRECTORIES` identically to `.githooks/pre-push.sh`.
  2. `TestPrePushHooksAndTemplatesEnforceInRepoTempAndGitCeilingContainment` in `internal/startupscript/pre_push_temp_containment_test.go` passes for both PowerShell (`pwsh`) and Bash (`bash`), including the completely-absent `AGENT_TEMP_DIR` environment regression (under `set -u`), the relative-override canonicalization regression, and the pre-creation `.gsd`/`.gsd/runtime` symlink-rejection regression.
  3. Verification: `go test -count=1 ./internal/startupscript/... ./internal/verifyworkspace/...` passes.

### Unit 9 (`238.009-T`): Machine-Readable UTC Phase and Command/Reviewer Span Recorder (`EF9402A4` `R1`)

* **Covers**: `R-R1-PHASESPAN` (`EF9402A4` `R1`, `D7`)
* **Dependencies**: None
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/telemetry/phasespan.go`
  - `internal/telemetry/phasespan_test.go`
* **Behavioral RED Helper Stub (`internal/telemetry/phasespan.go`) & RED Roster Test (`internal/telemetry/phasespan_test.go`)**:
  - Export `PhaseSpan`, `PhaseName`, `TranchePhaseValidationReport`, `ValidateContiguousPhaseSpans`, `AppendPhaseSpan`, and `LoadPhaseSpans` in `internal/telemetry/phasespan.go` and add RED roster test `TestPhaseSpanValidationAndContiguousTrancheAccounting` (marker `238.009-T:TestPhaseSpanValidationAndContiguousTrancheAccounting`) in `internal/telemetry/phasespan_test.go`.
  - In GREEN (`internal/telemetry/phasespan.go`):
    * Define `PhaseSpanSchemaVersion = "1.0.0"`, `DefaultPhaseSpansRelPath = ".gsd/telemetry/phase-spans.jsonl"`, and `UnknownMetricValue = "unknown"`.
    * Define `type PhaseName string` with the 10 normative `R1` phases:
      `PhaseIntake = "intake"`, `PhasePlanning = "planning"`, `PhaseHarness = "harness"`, `PhaseImplementation = "implementation"`, `PhaseTests = "tests"`, `PhaseReviews = "reviews"`, `PhaseRemediation = "remediation"`, `PhaseCoordination = "coordination"`, `PhaseBlocked = "blocked"`, `PhaseSuspended = "suspended"`, and `ValidPhaseNames` map.
    * Define `PhaseSpan` with fields `SchemaVersion`, `SpanID`, `TrancheID`, `ShipmentID`, `TaskID`, `Phase` (`PhaseName`), `CommandOrReviewerID` (required non-empty), `HeadSHA` (required 40/64-char hex), `Scope` (required non-empty), `StartedAtUTC` (required UTC `Z` RFC3339/RFC3339Nano), `EndedAtUTC` (required UTC `Z` RFC3339/RFC3339Nano, `>= StartedAtUTC`), `DurationMs` (`int64`, validated against `EndedAtUTC - StartedAtUTC`), `ActiveCPUMs` (`any`: non-negative `int64`/`float64` or `"unknown"`, defaulting to `"unknown"` when nil/empty), `TokenCount` (`any`: non-negative `int`/`int64`/`float64` or `"unknown"`, defaulting to `"unknown"` when nil/empty), `WallClockIsActiveCPU` (`bool`, must be `false` — any attempt to assert wall-clock elapsed time as active CPU without measurement is rejected by `Validate()`), and `OverlapsTaskWindow` (`bool`).
    * Implement `ValidateContiguousPhaseSpans(spans []PhaseSpan, trancheStartUTC, trancheEndUTC string) (TranchePhaseValidationReport, error)`:
      - Validates `trancheStartUTC` and `trancheEndUTC` (`Z` UTC timestamps, `trancheEnd >= trancheStart`);
      - Rejects empty span slices or any span failing `span.Validate()`;
      - Separates `OverlapsTaskWindow == true` task-window markers (`TaskWindowSpanCount`, `TaskWindowExcludedMs`) from contiguous phase spans (`ContiguousSpanCount`, `ContiguousTotalMs`) so overlapping `WORK_STARTED` task windows are never summed into contiguous phase totals (`R1`);
      - Verifies that contiguous phase spans cover `[trancheStart, trancheEnd]` with **zero overlap and zero gap** (`span[0].StartedAt == trancheStart`, `span[i].EndedAt == span[i+1].StartedAt`, `span[last].EndedAt == trancheEnd`, `OverlapMs == 0`, `GapMs == 0`, `ContiguousTotalMs == TrancheDurationMs`), returning a descriptive error on any overlap, gap, or boundary mismatch.
    * Implement `AppendPhaseSpan(ctx context.Context, workspace, relPath string, span PhaseSpan) error` and `LoadPhaseSpans(workspace, relPath string) ([]PhaseSpan, error)` verifying path containment (`ops.ResolveContainedPath`), creating the contained parent directory (`os.MkdirAll(filepath.Dir(resolvedPath), 0o755)`), and persisting via `ops.CASWriteWithBackoff` + reading via `ops.ReadContainedReviewFile` so emitted JSONL records are always LF-normalized UTF-8 without BOM.
* **Acceptance Criteria**:
  1. `PhaseSpan.Validate()` enforces the 10-state `PhaseName` enum, mandatory `CommandOrReviewerID`, mandatory 40/64-hex `HeadSHA`, mandatory `Scope`, strict UTC `Z` timestamps, explicit `"unknown"` for unmeasured `ActiveCPUMs` and `TokenCount`, and rejects `WallClockIsActiveCPU == true`.
  2. `ValidateContiguousPhaseSpans` confirms contiguous non-overlapping phases equal the tranche span (`0ms` overlap, `0ms` gap), excludes `OverlapsTaskWindow: true` task markers from contiguous phase totals, and fails closed on any overlap, gap, or unverified commit/timestamp.
  3. `AppendPhaseSpan` and `LoadPhaseSpans` persist and reload LF-normalized JSONL records under workspace containment (creating `.gsd/telemetry` when absent).
  4. Verification: `go test -count=1 ./internal/telemetry/...` passes.

### Unit 10 (`238.010-T`): Deterministic 6-Category Fault Classifier & Durable External Attempt-Counter / Capability-Token Authority (`EF9402A4` `R6`, `R19`)

* **Covers**: `R-R6-R19-CLASSIFIER` (`EF9402A4` `R6`, `R19`, `D8`)
* **Dependencies**: `238.003-T`, `238.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/gates/fault_classifier.go`
  - `internal/gates/fault_classifier_test.go`
* **Behavioral RED Helper Stub (`internal/gates/fault_classifier.go`) & RED Roster Test (`internal/gates/fault_classifier_test.go`)**:
  - Export `FaultCategory`, `FaultSignal`, `FaultClassification`, `ClassifyExecutionFault`, `VerificationCounterStore`, `VerificationTicket`, `ScopeCounterState`, `InterruptedRecoveryRecord`, `IssueVerificationToken`, `RecordVerificationOutcome`, and `RecoverInterruptedVerificationAttempt` in `internal/gates/fault_classifier.go` and add RED roster test `TestFaultClassifierSixCategoriesAndExternalCounterTokenAuthority` (marker `238.010-T:TestFaultClassifierSixCategoriesAndExternalCounterTokenAuthority`) in `internal/gates/fault_classifier_test.go`.
  - In GREEN (`internal/gates/fault_classifier.go`):
    * Define the 6 canonical `FaultCategory` constants required by `R19`:
      `FaultBusinessLogicRed = "business_logic_red"`, `FaultHarnessDefect = "harness_defect"`, `FaultEnvPrelaunchFault = "env_prelaunch_fault"`, `FaultLockOrPermissionConflict = "lock_or_permission_conflict"`, `FaultStateOwnershipViolation = "state_ownership_violation"`, `FaultPolicyOrCadenceBlock = "policy_or_cadence_block"`.
    * Implement `ClassifyExecutionFault(sig FaultSignal) (FaultClassification, error)` mapping seeded failure fixtures across all 6 categories with `100%` accuracy, setting `ConsumesFullSuiteBudget: true` ONLY for `FaultBusinessLogicRed` (leaving `ConsumesFullSuiteBudget: false` for `FaultEnvPrelaunchFault`, `FaultLockOrPermissionConflict`, `FaultStateOwnershipViolation`, `FaultHarnessDefect`, and `FaultPolicyOrCadenceBlock`), and setting `RequiresOperatorHalt: true` on destructive/scope-expanding/authority violations.
    * Implement `IssueVerificationToken(ctx context.Context, workspace, scope, headSHA string, fullSuiteAllowance int) (VerificationTicket, error)`, `RecordVerificationOutcome(ctx context.Context, workspace string, ticket VerificationTicket, sig *FaultSignal) (ScopeCounterState, error)`, and audited interrupted-attempt recovery `RecoverInterruptedVerificationAttempt(ctx context.Context, workspace, scope, headSHA, operatorReason string) (ScopeCounterState, error)` (plus `(*VerificationCounterStore).RecoverInterruptedAttempt(headSHA, scope, operatorReason string) error`) backed by `.gsd/runtime/verification-counters.json` via `ops.ResolveContainedPath`, `os.MkdirAll(filepath.Dir(counterPath), 0o755)`, and `ops.CASWriteWithBackoff`:
      - Refuses issuance in `IssueVerificationToken` when `ConsecutiveSameFaultCount >= MaxConsecutiveIdenticalFaults` (`ErrConsecutiveFaultCircuitBreaker`), when `FullSuiteAttempts >= effectiveAllowance` (`ErrFullSuiteAllowanceExhausted`), or when an unconsumed active token (`ActiveTokenDigest != ""`) is already outstanding for `scope` (`ErrVerificationTokenOutstanding`);
      - Monotonically increments `AttemptOrdinal` across process/model restarts;
      - Binds each issued capability token (via SHA-256 `TokenDigest`) to `Scope` and `HeadSHA`;
      - In `RecordVerificationOutcome`, requires a non-empty raw `ticket.Token`, recomputes `sum := sha256.Sum256([]byte(ticket.Token))` directly from the raw secret token (verifying `ticket.TokenDigest` if non-empty matches `hex.EncodeToString(sum[:])`), and compares `hex.EncodeToString(sum[:])` via `hmac.Equal` against the persisted `ActiveTokenDigest`, failing closed (`ErrVerificationTokenReplayed`, `ErrVerificationTokenInvalid`, `ErrVerificationHeadMismatch`, `ErrVerificationScopeMismatch`) on token replay, unknown/forged token, `HeadSHA` mismatch, or `Scope` mismatch;
      - Leaves `FullSuiteAttempts` **unchanged** when `RecordVerificationOutcome` records a prelaunch `LF` (`LINE_ENDING_PREFLIGHT_FAILED`) or `FaultEnvPrelaunchFault` failure (`R6`);
      - Increments `ConsecutiveSameFaultCount` on repeated identical `(Category, ReasonCode, ErrorFingerprint)` failures and halts fail-closed with `ErrConsecutiveFaultCircuitBreaker` before a 4th consecutive identical error attempt (`MaxConsecutiveIdenticalFaults = 3`, `R19`);
      - In `RecoverInterruptedAttempt` / `RecoverInterruptedVerificationAttempt`: requires non-empty `strings.TrimSpace(operatorReason)` (`ErrInvalidRecoveryReason`), matching `headSHA` (`ErrVerificationHeadMismatch`) and `scope` (`ErrVerificationScopeMismatch`), and an outstanding unconsumed `ActiveTokenDigest != ""` (`ErrNoOutstandingVerificationToken`); appends the retired token digest to `ConsumedTokenDigests` (so the lost token can never be replayed if later found), clears `ActiveTokenDigest = ""`, **preserves `AttemptOrdinal`, `TotalAttempts`, `FullSuiteAttempts`, `PrelaunchOrEnvFaultCount`, and `ConsecutiveSameFaultCount` monotonically without resetting or decrementing any counter**, and records an `InterruptedRecoveryRecord{AttemptOrdinal, HeadSHA, Scope, RetiredTokenDigest, OperatorReason, RecoveredAtUTC}` in `ScopeCounterState.RecoveryAuditLog`.
* **Acceptance Criteria**:
  1. `ClassifyExecutionFault` classifies seeded failure fixtures into all 6 canonical `R19` categories (`business_logic_red`, `harness_defect`, `env_prelaunch_fault`, `lock_or_permission_conflict`, `state_ownership_violation`, `policy_or_cadence_block`) with `100%` accuracy and blocks destructive/scope-expanding actions (`RequiresOperatorHalt: true`).
  2. `IssueVerificationToken` and `RecordVerificationOutcome` persist monotonic `AttemptOrdinal` and `FullSuiteAttempts` across simulated restarts in `.gsd/runtime/verification-counters.json`, recompute `sha256(ticket.Token)` from the raw secret token, reject replayed/forged/outstanding tokens or mismatched `HeadSHA`/`Scope` fail-closed, do not increment `FullSuiteAttempts` on `FaultEnvPrelaunchFault` or `LINE_ENDING_PREFLIGHT_FAILED`, and halt deterministically with `ErrConsecutiveFaultCircuitBreaker` before a 4th identical error attempt.
  3. If issuance crashes after persisting the pending token digest to `.gsd/runtime/verification-counters.json` before returning the raw secret token, `RecoverInterruptedAttempt` / `RecoverInterruptedVerificationAttempt` requires a non-empty `operatorReason` and matching `headSHA`/`scope`, retires the pending token digest into `ConsumedTokenDigests` (blocking any later replay), preserves `AttemptOrdinal` and `FullSuiteAttempts` monotonically, appends an `InterruptedRecoveryRecord`, and unblocks the next `IssueVerificationToken` call (verified by a crash/restart regression subtest at this persistence boundary in `internal/gates/fault_classifier_test.go`).
  4. Verification: `go test -count=1 ./internal/gates/...` passes.

### Unit 11 (`238.011-T`): Reusable Workspace Verification Runner & Proof Receipt Schema (`EF9402A4` `R4`)

* **Covers**: `R-R4-VERIFYRUNNER` (`EF9402A4` `R4`, `D9`)
* **Dependencies**: `238.004-T`
* **Execution Posture**: `test-first` (TDD Red -> Green)
* **Sizing**: `size: S`, `complexity: medium`, `harness-surface:harness-architect`
* **File Budget (2 files)**:
  - `internal/ops/verifyrunner.go`
  - `internal/ops/verifyrunner_test.go`
* **Behavioral RED Helper Stub (`internal/ops/verifyrunner.go`) & RED Roster Test (`internal/ops/verifyrunner_test.go`)**:
  - Export `VerificationReceiptSchemaVersion = "1.0.0"`, `ErrVerificationTreeStateMismatch`, `VerificationRunSpec`, `VerificationReceipt`, `ComputeWorkspaceTreeDigest`, `ExtractPanicAndStackTrace`, and `RunVerificationCommand` in `internal/ops/verifyrunner.go` and add RED roster test `TestRunVerificationCommandRejectsVacuousCapturesPanicsAndBindsTreeDigest` (marker `238.011-T:TestRunVerificationCommandRejectsVacuousCapturesPanicsAndBindsTreeDigest`) in `internal/ops/verifyrunner_test.go`.
  - In GREEN (`internal/ops/verifyrunner.go`, with zero imports of `internal/gates`):
    * Implement `ComputeWorkspaceTreeDigest(ctx context.Context, workspaceRoot string) (headSHA string, treeDigest string, err error)` using an `ops`-local `sanitizedVerifyGitEnv(resolvedWorkspaceRoot)` (scrubbing `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, `GIT_NAMESPACE`, `GIT_OBJECT_DIRECTORY`, `GIT_ALTERNATE_OBJECT_DIRECTORIES`, `GIT_DISCOVERY_ACROSS_FILESYSTEM`, `GIT_PREFIX`, `GIT_CONFIG*`, and pinning `GIT_CEILING_DIRECTORIES` to `filepath.Dir(resolvedWorkspaceRoot)`) via `ExecFixedArgv` (`git rev-parse --verify HEAD`, `git ls-files -s -z`, and `git status --porcelain=v1 -z --untracked-files=all --no-renames`) plus the on-disk SHA-256 content digests (read via `ReadContainedReviewFile`) of all existing dirty/untracked regular files reported by `git status` to compute a deterministic 64-hex SHA-256 `tree_digest` bound to `head_sha` and working-tree byte state.
    * Implement `ExtractPanicAndStackTrace(stdout, stderr []byte) (panicDetected bool, panicSummary string, stackTrace string)` scanning both streams for `panic:`, `fatal error:`, and `goroutine <n> [` blocks and extracting the full panic headline and goroutine stack frames with `100%` fidelity regardless of outer log truncation.
    * Implement `RunVerificationCommand(ctx context.Context, spec VerificationRunSpec) (VerificationReceipt, error)` in `internal/ops/verifyrunner.go` (`package ops`) using a process-tree-supervised fixed-argv runner (`runSupervisedFixedArgv(ctx, ExecSpec{...})` + `terminateProcessTree(proc *os.Process)`):
      - **Always recomputes live `actualHeadSHA, actualTreeDigest, err := ComputeWorkspaceTreeDigest(ctx, spec.WorkspaceRoot)` immediately before launching the command**; if `spec.HeadSHA != ""` and `!strings.EqualFold(strings.TrimSpace(spec.HeadSHA), actualHeadSHA)`, or if `spec.TreeDigest != ""` and `!strings.EqualFold(strings.TrimSpace(spec.TreeDigest), actualTreeDigest)`, fails closed **before launching the child process** with `ErrVerificationTreeStateMismatch` (`Passed: false`, `FailureReason` naming the stale `HeadSHA` or `TreeDigest`), and binds the receipt's `HeadSHA` and `TreeDigest` to `actualHeadSHA` and `actualTreeDigest`;
      - Enforces all `ExecFixedArgv` allowlist, no-shell (`isShell`), `.bat`/`.cmd` and script-rejection (`rejectScriptExecutable`), `validateWorkingDir`, `WaitDelay: 5 * time.Second`, and `boundedBuffer` checks;
      - Wires `cmd.Cancel = func() error { return terminateProcessTree(cmd.Process) }` AND runs a post-`Wait` `terminateProcessTree(cmd.Process)` sweep whenever `runCtx.Err() != nil` or `overflow.Load()` is true, terminating both the direct child and any spawned descendant/grandchild processes across Windows (`SystemRoot\System32\taskkill.exe /T /F /PID <pid>` + `proc.Kill()`) and POSIX (recursive descendant PID walk via `pgrep -P` / `/proc` / `ps` with `SIGKILL` + `proc.Kill()`);
      - Rejects vacuous test runs (`[no tests to run]`, `testing: warning: no tests to run`, `? ... [no test files]`, `0 tests executed/run/passed`, `ran 0 tests`, or completely empty output with zero positive test-execution markers when `RequireNonVacuous: true`) via an `ops`-local non-vacuous validator with `VacuousRefused: true`, `Passed: false`, `ExitCode: 1`, and `ErrVacuousVerificationRun`;
      - Captures child-process panics and non-zero exits with `PanicDetected: true`, `PanicSummary`, and `StackTrace` (`100%` stack-trace fidelity);
      - Truncates `StdoutLog` and `StderrLog` to `MaxReceiptLogBytes` (`DefaultMaxReceiptLogBytes = 64 * 1024`) while preserving `StackTrace` in full;
      - Binds `HeadSHA`, `TreeDigest`, and `ReceiptSHA256` on every receipt, and when `spec.ReceiptRelPath != ""` writes the JSON receipt atomically inside `spec.WorkspaceRoot` via `AtomicWriteManagedText`.
* **Acceptance Criteria**:
  1. `RunVerificationCommand` rejects vacuous or empty test output (`[no tests to run]`, `testing: warning: no tests to run`, `[no test files]`, `0 tests run`, empty output) fail-closed with `ErrVacuousVerificationRun` and `VacuousRefused: true`, while passing mixed output where at least one test executed and passed.
  2. `RunVerificationCommand` captures seeded child-process panics and non-zero exits with `PanicDetected: true` and `100%` stack-trace fidelity (`goroutine` frames preserved even when stdout exceeds `MaxReceiptLogBytes`).
  3. On context timeout, cancellation, or output-limit overflow, `RunVerificationCommand` terminates both the direct child process and any spawned long-lived grandchild process across Windows and POSIX (verified by a cancellation/timeout regression subtest with a long-lived grandchild in `internal/ops/verifyrunner_test.go`).
  4. `RunVerificationCommand` **always** recomputes live `HeadSHA` and `TreeDigest` immediately before launch and fails closed before command launch with `ErrVerificationTreeStateMismatch` when a caller supplies a stale `spec.HeadSHA` (after a new commit) or a stale `spec.TreeDigest` (after a dirty/untracked file edit), verified by stale-`HeadSHA` and changed-dirty-file regression subtests in `internal/ops/verifyrunner_test.go`.
  5. Every emitted `VerificationReceipt` carries `SchemaVersion: "1.0.0"`, non-empty `HeadSHA`, 64-hex `TreeDigest` (changing whenever any dirty/untracked file's bytes change), and `ReceiptSHA256`, and persists atomically as LF-normalized JSON when `ReceiptRelPath` is provided.
  6. Verification: `go test -count=1 ./internal/ops/...` passes.

---

## 3. Task File Budget & Zero-Overlap Matrix

| Task ID | Owned File 1 | Owned File 2 | Owned File 3 | File Count (`<= 3`) | Overlap With Other Tasks | Overlap With 3 Carried-Forward Files |
|---|---|---|---|---|---|---|
| `238.001-T` | `internal/testgraph/testgraph.go` | `internal/testgraph/testgraph_test.go` | `internal/cli/cli.go` | `3` | `0` | `0` |
| `238.002-T` | `internal/docsonlycheck/docsonlycheck.go` | `internal/docsonlycheck/docsonlycheck_test.go` | — | `2` | `0` | `0` |
| `238.003-T` | `internal/gates/line_endings.go` | `internal/gates/line_endings_test.go` | — | `2` | `0` | `0` |
| `238.004-T` | `internal/ops/reviewlock_windows.go` | `internal/ops/caswrite.go` | `internal/ops/caswrite_test.go` | `3` | `0` | `0` |
| `238.005-T` | `internal/deploy/deploy.go` | `internal/deploy/deploy_test.go` | — | `2` | `0` | `0` |
| `238.006-T` | `.github/skills/install-harness/SKILL.md` | `.github/prompts/install-harness.prompt.md` | `.gsd/harness-manifest.yaml` | `3` | `0` | `0` |
| `238.007-T` | `.githooks/pre-push.ps1` | `.githooks/pre-push.sh` | `templates/scripts/pre-push-quality-gates.ps1.tmpl` | `3` | `0` | `0` |
| `238.008-T` | `templates/scripts/pre-push-quality-gates.sh.tmpl` | `internal/startupscript/pre_push_temp_containment_test.go` | — | `2` | `0` | `0` |
| `238.009-T` | `internal/telemetry/phasespan.go` | `internal/telemetry/phasespan_test.go` | — | `2` | `0` | `0` |
| `238.010-T` | `internal/gates/fault_classifier.go` | `internal/gates/fault_classifier_test.go` | — | `2` | `0` | `0` |
| `238.011-T` | `internal/ops/verifyrunner.go` | `internal/ops/verifyrunner_test.go` | — | `2` | `0` | `0` |
| **Total** | — | — | — | **26 files** | **0 overlaps (26 unique)** | **0 overlaps** |

---

## 4. Plan Hardening (`P-006`) — Blast Radius, Failure Modes, Security & Rollback

### 4.1 Hardening Signal Assessment

- **Requires plan hardening**: `yes` (`plan_hardening_status: hardened`).
- **Signals present**:
  1. Touching security-critical path containment, OS file locking, and Git environment sanitization (`internal/docsonlycheck/docsonlycheck.go`, `internal/gates/line_endings.go`, `internal/ops/reviewlock_windows.go`, `internal/ops/caswrite.go`, `internal/deploy/deploy.go`);
  2. Touching pre-push quality-gate hooks and script templates (`.githooks/pre-push.{ps1,sh}`, `templates/scripts/pre-push-quality-gates.{ps1,sh}.tmpl`);
  3. Introducing Wave 3B core harness observability, external counter/token authority, and verification runner primitives (`internal/telemetry/phasespan.go`, `internal/gates/fault_classifier.go`, `internal/ops/verifyrunner.go`).

### 4.2 Failure-Mode & Edge-Case Hardening Matrix

| Surface / Unit | Failure Mode / Attack Vector | Hardened Mitigation in Plan |
|---|---|---|
| `U1` (`238.001-T`) | Invalid `--base` ref passed to `gsd gate pre-review --base` previously caused `DiscoverChangedFiles` to return `nil` (scanning entire workspace); `SanitizedGitEnv` on `RunSelective` child test runner stripped `GIT_CEILING_DIRECTORIES`. | `runGatePreReview` calls `gates.DiscoverChangedFilesSinceBase(".", baseRef)` and returns exit code `2` on any error; `RunSelective` verifies `.git` when `explicitFiles` is empty and preserves `GIT_CEILING_DIRECTORIES` on the child test-runner subprocess. |
| `U2` (`238.002-T`) | `isPartAAllowedPath` matched `backlogRoot+"/stash.jsonl"` and `continue`d in `CompletionPhase` before reaching `stashAppendProblem`; intermediate directory symlinks in `TakeSnapshot` / `fingerprintedEntry` were not checked by leaf-only `IsSymlinkOrReparsePoint`; `os.OpenRoot(filepath.Dir(fullPath))` would only confine the leaf to its immediate parent if an ancestor directory were swapped to an external symlink before `Lstat`; blocking `os.Open` could hang if a regular leaf was swapped with a FIFO after `Lstat`. | Remove `backlogRoot+"/stash.jsonl"` from `isPartAAllowedPath` so `stashAppendProblem` is always reached; update Part A tests in `docsonlycheck_test.go`; harden `sanitizedGitEnv()` case-insensitively; enforce `readRegularWorktreeFile` (`linkInPath` + `os.OpenRoot(root)` workspace-root handle + `os.ErrNotExist` preservation + `wsRoot.Lstat(rel)` + non-blocking root-handle leaf open + `f.Stat()` `os.SameFile` + post-read `wsRoot.Lstat(rel)` `os.SameFile`, with both an ancestor-directory-swap regression and a FIFO-swap regression subtest). |
| `U3` (`238.003-T`) | Poisoned `GIT_DIR` / `GIT_WORK_TREE` / `GIT_INDEX_FILE` env vars in `EvaluateLineEndingPreflight`, fabricated `dir+"/x"` / `relPath+"/x"` probes on `pathNoLinks` falsely rejecting valid files when an ordinary `x/` subdirectory exists, initialized submodule directory rejected by `pathNoLinks(root, relPath)` before gitlink skip, or ancestor/leaf swap (including to an external symlink or FIFO) between validation and open. | Set `cmd.Env = SanitizedGitEnv()` on all 3 `git` commands in `EvaluateLineEndingPreflight` and read files via `readPreflightCandidateFile` (opening workspace-root handle `wsRoot, err := os.OpenRoot(root)`, walking actual ancestor directories via `ancestorDirsNoLinks(wsRoot, root, relPath)` without fabricated `"/x"` probes, skipping missing files and contained initialized submodule/gitlink directories verified via `containedSubmoduleDirNoLinks(wsRoot, root, relPath)` before applying regular-leaf `pathNoLinks`, and opening regular leaves non-blockingly from `wsRoot` before pre/post `os.SameFile`, with `docs/x/` + `docs/guide.md`, initialized-submodule, ancestor-directory-swap, and FIFO-swap regressions). |
| `U4` (`238.004-T`) | Transient Windows `ERROR_SHARING_VIOLATION` (`errno 32`) when a prior lock holder is closing/removing a review lock leaf; hard-linked target file (`nlink > 1`), intermediate directory symlink, or ancestor directory swapped to an external symlink before leaf stat in `CaptureFilePreState`. | Immediately `continue` on `errorSharingViolation` inside `acquireOSLockFile`'s bounded `lockOpenAttempts` loop (`32 * 2ms`); reject intermediate ancestor symlinks and traverse `relPath` in `CaptureFilePreState` from a workspace-root handle `os.OpenRoot(root)` via `wsRoot.Lstat(relPath)` + `openContainedLeafReadOnly(wsRoot, relPath)` + `InspectRegularSingleLinkFile(f)` + pre/post `os.SameFile` (with an ancestor-directory-swap regression subtest before leaf stat). |
| `U5` (`238.005-T`) | Non-loopback `http://` baseURL, userinfo/query/fragment/`?#` injection on endpoint URLs, link-local/unspecified IP SSRF, unnormalized `vX.Y.Z` tag strings, HTTPS-to-HTTP or non-loopback-to-loopback redirect, signed-query CDN redirect breakage, or unbounded response body in `deploy.go`. | `validateReleaseEndpointURL` enforces `https` or loopback `http` (`127.0.0.1`, `localhost`, `::1`) with no userinfo/query/fragment/`?#` and rejects unspecified/link-local IPs on `baseURL` and initial download URLs (including in `RunUpdate` when `opts.Version != ""`); `bundle.NormalizeSemver` runs before `bundle.IsValidSemver`; `downloadFile` uses `validateDownloadRedirectURL` in `CheckRedirect` (permitting signed query strings on `https` and loopback-to-loopback `http` redirects while refusing userinfo, fragments, non-HTTPS/non-loopback schemes, HTTPS-to-HTTP downgrades, non-loopback-to-loopback redirects, and `>= 10` hops) and `io.LimitReader(resp.Body, maxDownloadFileBytes+1)`. |
| `U7` & `U8` (`238.007-T`, `238.008-T`) | `git push` pre-push hooks write temp files to system `%TEMP%` outside workspace (Principle IV violation), or unset `AGENT_TEMP_DIR` aborts under `set -u` before fallback, or relative `AGENT_TEMP_DIR` override stays relative in `GIT_CEILING_DIRECTORIES`/`TEMP`, or `mkdir -p`/`New-Item` follows an existing `.gsd`/`.gsd/runtime` symlink before validation, or `;` vs `:` separator mismatch on Git for Windows. | All 4 pre-push scripts/templates normalize `$RepoRoot` (`[IO.Path]::GetFullPath` in PowerShell, `pwd -P` in Bash), initialize `AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"` first before `\r` and backslash normalization under `set -u` in Bash, canonicalize valid relative `AGENT_TEMP_DIR` overrides to absolute paths under `<repo_root>` (assigning `$env:AGENT_TEMP_DIR = $fullTemp` back in PowerShell), validate all existing ancestor segments of the final selected path (including after fallback to `<repo_root>/.gsd/runtime/tmp`) for symlinks/reparse points **before** `mkdir -p` / `New-Item` runs, create the directory, export `TEMP`/`TMP`/`TMPDIR`, and append `AGENT_TEMP_DIR` to `GIT_CEILING_DIRECTORIES` using platform `CEILING_SEP` (`;` on Windows, `:` on POSIX). |
| `U9` (`238.009-T`) | Overlapping `WORK_STARTED` task markers summed into phase totals, or wall-clock duration misreported as active CPU/token usage. | `PhaseSpan` defaults unmeasured `ActiveCPUMs` / `TokenCount` to `"unknown"`, forbids `WallClockIsActiveCPU`, `ValidateContiguousPhaseSpans` separates `OverlapsTaskWindow` markers and requires `0ms` overlap and `0ms` gap across contiguous phases, and `AppendPhaseSpan` calls `os.MkdirAll` before `ops.CASWriteWithBackoff`. |
| `U10` (`238.010-T`) | Prelaunch `LF` or environment failure burns full-suite retry budget, or replayed/forged/outstanding token / mismatched `head_sha` / 4th consecutive identical error is permitted, or a crash after persisting `ActiveTokenDigest` before returning the raw token wedges issuance permanently. | `IssueVerificationToken` refuses issuance when circuit-broken, allowance-exhausted, or an active token is already outstanding; `RecordVerificationOutcome` recomputes `sha256(ticket.Token)` from the raw secret token via `hmac.Equal`, leaves `FullSuiteAttempts` unchanged on `FaultEnvPrelaunchFault` / `LINE_ENDING_PREFLIGHT_FAILED`, and halts with `ErrConsecutiveFaultCircuitBreaker` before a 4th consecutive identical error; `RecoverInterruptedAttempt` / `RecoverInterruptedVerificationAttempt` provides an audited, operator-authorized recovery transition that retires the pending token digest into `ConsumedTokenDigests` while preserving `AttemptOrdinal` and `FullSuiteAttempts` monotonically. |
| `U11` (`238.011-T`) | Vacuous `[no tests to run]` passes silently, bounded log truncation strips child-process panic stack traces, timed-out test command leaves grandchild processes running, `tree_digest` ignores edits to already-modified/untracked files, or a reused `VerificationRunSpec` after a commit/edit emits a receipt for a stale tree. | `RunVerificationCommand` always recomputes live `HeadSHA` and `TreeDigest` immediately before launch (failing closed with `ErrVerificationTreeStateMismatch` if supplied `spec.HeadSHA` or `spec.TreeDigest` is stale), runs under `runSupervisedFixedArgv` + `terminateProcessTree` (killing child and grandchild process trees on timeout, cancellation, or output overflow across Windows and POSIX), rejects vacuous or empty test output with `ErrVacuousVerificationRun`, extracts full `panic:` / `goroutine` stack traces via `ExtractPanicAndStackTrace` before truncating `StdoutLog`/`StderrLog`, and `ComputeWorkspaceTreeDigest` hashes `HEAD` + `git ls-files -s -z` + `git status -z` + on-disk SHA-256 digests of dirty/untracked regular files under an `ops`-local `sanitizedVerifyGitEnv`. |

### 4.3 Strict-Safety `ProposedAction` Classification & Constitution Check

| Operation / Phase | `ProposedAction` | `ActionRisk` | Gate / Rollback Posture |
|---|---|---|---|
| Stage deliberation, plan authoring, plan review, backlog harvest (`238-F`, `238.001-T`..`238.011-T`, `245-S`), and stash archive/reconcile | `stage-harvest-and-stash-disposition` | `safe` (Stage-owned planning and backlog lifecycle operations via `backlogit` and `gsd`) | Reversible via Git / backlogit; zero source or config mutation by Stage (`P-010`). |
| Ship per-task implementation (`238.001-T`..`238.011-T`) and operator-authorized carry-forward commit on `feat/245-s-...` | `ship-feature-branch-execution` | `safe` (isolated feature branch commits via literal pathspecs; `P-011` / `P-017`) | Reversible per task via `git revert`; `.gsd/worktree-baseline.json` re-captured after carry-forward commit. |
| Pre-merge PR readiness & post-merge cascade closure (`245-S`) | `pr-merge-and-cascade-close` | `destructive` (cascade close requires explicit per-closure operator confirmation per `shipment-reconcile`) | Guarded by `gsd gate copilot-review`, `gsd gate pre-review`, `gsd verify-workspace`, and `gsd shipment cascade-close`. |

| Constitution Principle | Status | Verification Summary |
|---|---|---|
| Principle I (Go 1.22+ Idioms & Explicit Errors) | **PASS** | Sentinel errors (`ErrVacuousVerificationRun`, `ErrVerificationTokenReplayed`, `ErrConsecutiveFaultCircuitBreaker`, `ErrPathEscape`) wrapped with `%w`. |
| Principle II (TDD Red-Before-Green & P-004) | **PASS** | All 8 Go code units (`U1`–`U5`, `U9`–`U11`) declare `harness-surface:harness-architect` with explicit RED roster markers; non-production units (`U6`–`U8`) declare `harness-surface:none`. |
| Principle IV (Workspace Containment) | **PASS** | Handle-bound `os.SameFile` + `InspectRegularSingleLinkFile` + `linkInPath` (`U2`–`U4`), `validateReleaseEndpointURL` (`U5`), and in-repo `.gsd/runtime/tmp` `AGENT_TEMP_DIR` + `GIT_CEILING_DIRECTORIES` (`U7`–`U8`). |
| Principle VI (Stdlib-First Minimal Footprint) | **PASS** | Zero new external Go module dependencies (`go.mod` unchanged). |
| Principle VIII & X (Context Efficiency & 2-Hour Granularity) | **PASS** | 11 tasks (`size: S`, `<= 3` files/task, `26` unique files, `0` inter-task overlaps). |

---

## 5. Verification & Acceptance Harness

1. **Per-Unit Targeted Verification**:
   - `238.001-T`: `go test -count=1 ./internal/testgraph/... ./internal/cli/...`
   - `238.002-T`: `go test -count=1 ./internal/docsonlycheck/...`
   - `238.003-T`: `go test -count=1 ./internal/gates/...`
   - `238.004-T`: `go test -count=1 ./internal/ops/...`
   - `238.005-T`: `go test -count=1 ./internal/deploy/...`
   - `238.006-T`: `go test -count=1 ./internal/verifyworkspace/... ./internal/detectors/doc/...`
   - `238.007-T` & `238.008-T`: `go test -count=1 ./internal/startupscript/... ./internal/verifyworkspace/... ./internal/markdownlintscope/...`
   - `238.009-T`: `go test -count=1 ./internal/telemetry/...`
   - `238.010-T`: `go test -count=1 ./internal/gates/...`
   - `238.011-T`: `go test -count=1 ./internal/ops/...`
2. **Shipment-Level Pre-PR Gates (executed by `Ship`)**:
   - `go build ./...` and `go vet ./...` (Windows and `GOOS=linux`)
   - `golangci-lint run` (Windows and `GOOS=linux`, 0 issues)
   - `go test -count=1 ./...`
   - `.\.bin\gsd.exe gate line-endings --base main --json` (`0` violations)
   - `.\.bin\gsd.exe gate pre-review --base main --json` (`0` findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01`)
   - `.\.bin\gsd.exe verify-workspace --workspace . --json` (`0` blockers)
   - `markdownlint-cli2` (`0` issues)

## Plan Review

Review pass 2: **PASS** (plan revision 2). See `docs/reviews/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-plan-review.md`.
