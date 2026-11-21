---
title: "Empirical Taxonomy of Escaped Plan and Work-Item Copilot Review Findings and Deterministic Fault-Line Graph Architecture"
description: "Empirical analysis of 141 hosted GitHub Copilot review findings across 12 GSD staging PRs, root-cause diagnosis of local Stage review escapes in .backlogit/queue/*.md work items, and a contractual Work-Item & Plan Fault-Line Graph architecture"
doc_type: research
date: "2026-11-20"
status: "complete"
tags:
  - copilot-review
  - work-item-contracts
  - plan-soundness
  - fault-line-dag
  - stage-pipeline
  - deterministic-gates
  - agent-engram
  - pre-review-evidence
---

# Empirical Taxonomy of Escaped Plan and Work-Item Copilot Review Findings and Deterministic Fault-Line Graph Architecture

## 1. Executive Summary and Quantified Escape Cost

Across recent `softwaresalt/GSD` development cycles (`233-S` and `236-S` through `246-S`), hosted GitHub Copilot pull-request review has acted as an unintended primary defect filter for **Stage-authored Markdown work items (`.backlogit/queue/*.md`) and implementation plans (`docs/plans/*.md`, `docs/decisions/*.md`)** rather than as a lightweight final check. While earlier investments in `DOC-01`, `PAR-01`, `ART-01`, `ART-02`, and the 10-category Shipment Documentation Consistency Audit largely eliminated the post-hoc evidence-consistency defects cataloged in `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` (`RC-1` through `RC-12`), a distinct and more expensive failure class now dominates hosted review: **forward-looking specification, state-machine, cross-platform, TOCTOU confinement, caller-integration, and decomposition-deadlock defects embedded inside harvested backlogit work-item Markdown files**.

### 1.1 Headline Empirical Corpus (`PR #75` Through Open `PR #113`)

A full GraphQL audit of the 12 most recent Staging pull requests (`chore/stage-*`) alongside the 11 corresponding Feature pull requests (`feat/*`) for the same shipment cohort reveals an inverted defect distribution: **hosted Copilot raises nearly twice as many inline review threads per PR on Stage's Markdown specification artifacts (`11.25` inline threads/PR) as on Ship's compiled production code (`5.73` inline threads/PR)**.

| Cohort | PR Count | Copilot Review Rounds | Mean Rounds / PR | Inline Threads | Body-Only Findings | Total Findings | `.backlogit/` Work-Item Findings | `docs/plans/` and `docs/decisions/` Findings | Evidence / Other Findings |
|---|---|---|---|---|---|---|---|---|---|
| Staging PRs (`chore/stage-*`, `#75`–`#113`) | 12 | 56 | 4.67 | 135 | 6 | 141 | 109 (77.3%) | 21 (14.9%) | 11 (7.8%) |
| Feature PRs (`feat/*`, `#76`–`#110`) | 11 | 42 | 3.82 | 63 | 17 | 80 | 0 (0.0%) | 0 (0.0%) | 80 (100.0%, 79 code/skill + 1 `RC-5` memory) |

In the Staging PR cohort, **`108` of `141` findings (`76.6%`) targeted `.backlogit/queue/*.md` task/feature specifications directly** (`102` inline threads plus `6` review-body findings on `PR #75` and `PR #87`), **`1` finding (`0.7%`) targeted `.backlogit/archive/stash.jsonl`**, and **`21` findings (`14.9%`) targeted `docs/plans/*.md` or `docs/decisions/*.md`**. In total, **`91.5%` (`129 / 141`) of all hosted Copilot findings on Staging PRs were specification-logic defects** that survived `deliberate`, `impl-plan`, `plan-harden`, `plan-review` (with multi-persona + `rubber-duck` passes), `harvest`, and `ART-02`.

### 1.2 Per-PR Staging Escape Breakdown

| PR | Branch / Shipment | Commits | Copilot Rounds | Inline Threads | Body Findings | `.backlogit/queue/*.md` | Plan / Decision `.md` | Review / Memory / Other | First-to-Last Review Span |
|---|---|---|---|---|---|---|---|---|---|
| `#113` (open) | `chore/stage-246-S` (`239-F`) | 10 | 4 | 23 | 0 | 21 | 0 | 2 | 781.2 min (incl. session boundary) |
| `#109` | `chore/stage-245-s` (`238-F`) | 17 | 17 | 41 | 0 | 39 | 0 | 2 | 401.0 min (6h 41m continuous) |
| `#106` | `chore/stage-244-S` (`237-F`) | 8 | 7 | 13 | 0 | 11 | 0 | 2 | 62.2 min |
| `#103` | `chore/stage-243-S` (`236-F`) | 2 | 1 | 0 | 0 | 0 | 0 | 0 | 0.0 min (clean round 1) |
| `#100` | `chore/stage-242-S` (`235-F`) | 12 | 5 | 12 | 0 | 12 | 0 | 0 | 94.5 min |
| `#97` | `chore/stage-241-S` (`234-F`) | 9 | 2 | 4 | 0 | 3 | 0 | 1 | 59.2 min |
| `#94` | `chore/stage-240-S` (`233-F`) | 4 | 4 | 9 | 0 | 0 | 8 | 1 | 60.7 min |
| `#91` | `chore/stage-239-S` (`232-F`) | 4 | 4 | 9 | 0 | 3 | 4 | 2 | 66.2 min |
| `#87` | `chore/stage-238-S` (`231-F`) | 3 | 3 | 2 | 1 | 2 | 0 | 1 | 13.8 min |
| `#83` | `chore/stage-237-S` (`230-F`) | 4 | 4 | 9 | 0 | 0 | 9 | 0 | 29.6 min |
| `#78` | `chore/stage-233-S` (`226-F`) | 2 | 2 | 1 | 0 | 0 | 0 | 1 | 8.0 min |
| `#75` | `chore/stage-236-S` (`229-F`) | 3 | 3 | 12 | 5 | 17 | 0 | 0 | 31.3 min |

### 1.3 Why Hosted Catch-and-Patch Is Structurally Uneconomical

Catching work-item specification flaws inside hosted GitHub Copilot review rather than locally before push imposes a **100x–300x latency and token multiplier**:

1. **Hosted Queue and CI Polling Overhead (`10–25 min` per round)**: Every hosted round incurs `2–5 min` of Copilot bot queuing/inference, GitHub Actions workflow startup (`markdownlint`, `pipeline-topology`, `copilot-review`), file-backed GraphQL reply authorship (`addPullRequestReviewThreadReply`), GraphQL `resolveReviewThread` calls, and P-018 re-request polling. Across `56` staging rounds, hosted turnaround alone consumed **over `16 hours` of cumulative PR wall-clock span** (`401.0 min` on `PR #109` alone).
2. **Multi-Artifact Synchronization Tax**: Because `.backlogit/queue/*-T.md` items already exist on the PR branch alongside `docs/decisions/*.md`, `docs/plans/*.md`, `docs/reviews/*.md`, and `docs/memory/*.md`, fixing one specification defect in hosted review requires synchronized edits across `3–5` files, `backlogit sync`, literal-pathspec Git commits, and PR readiness SHA updates (`Reviewed HEAD`).
3. **P-021 Scope-Boundary Friction**: Once a staging PR is open, findings that touch an adjacent caller (`verify.go:1711` in `PR #113` thread `4647490190`) or migration classifier (`PlanStartupScriptMigration` in `PR #113` thread `4640478712`) cannot be absorbed cleanly into the plan before decomposition; instead, they trigger `DEFERRED SCOPE EXPANSION` stash captures (`0E1BD25A`, `ED58AA34`, `F4CA2DB7`), leaving known gaps deferred to future stabilization waves (`post-240-S`, `post-244-S`, `post-245-S`).
4. **Patch-Induced Regression Cascades**: Editing dense narrative prose inside `.backlogit/queue/*.md` to satisfy a Round `N` comment routinely introduces a Round `N+1` defect because no local invariant validator re-checks the modified contract. In `PR #113`, `.backlogit/queue/239.002-T.md` alone required **6 separate threads across 4 consecutive rounds** (`4640478346`, `4640478394` in R1; `4646395873` in R2; `4647490125`, `4647490331` in R3; `4648241424`, `4648241579` in R4). In `PR #109`, `.backlogit/queue/238.011-T.md` and `238.012-T.md` churned through **18 consecutive threads across 16 rounds** before converging.

---

## 2. Empirical Taxonomy of Escaped Work-Item and Plan Defect Patterns (`WP-1`–`WP-6`)

### 2.1 Relationship to Existing `RC-1`–`RC-12` Taxonomy (`2026-09-07`)

The compound learning `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` derived twelve classes (`RC-1` through `RC-12`) from `PR #436` (a post-merge closure PR). Those classes govern **retrospective evidence and cross-document consistency**: stale `Reviewed HEAD` SHAs (`RC-9`), pre/post-mutation chronology falsification (`RC-11`), incomplete cross-surface fact propagation (`RC-10`), frontmatter-vs-prose verdict mismatches (`RC-2`), and stale committed backlog state (`RC-5`).

Inspection of `docs/closure/236-S-*.md` through `245-S-*.md` confirms that `RC-1`–`RC-12` checks worked as intended for evidence coherence — **five of the last seven shipments (`238-S`, `241-S`, `243-S`, `244-S`, `245-S`) recorded `0/12` `RC-*` escapes in hosted review** — yet hosted Copilot continued surfacing dozens of high-severity defects labeled `none (code/skill/spec defect)` because **neither `RC-1`–`RC-12` nor `ART-02` models the forward-looking behavioral, algorithmic, platform, and call-graph soundness of planned work items**.

Classifying all `141` Staging PR findings (`PR #75`–`PR #113`) yields six repeatable Work-Item and Plan defect patterns (`WP-1` through `WP-6`):

| Class | Defect Pattern | Primary Failure Mechanism | Share of `PR #113` (`n=23`) | Share of Cohort (`n=141`) |
|---|---|---|---|---|
| `WP-1` | Incomplete Failure, Crash, and Rollback State Machines | Happy-path mutation prose omits mid-write crash states, double-fault rollback failures, unowned cleanup deletion, or pre-validation workspace mutation | 5 (21.7%) | 22 (15.6%) |
| `WP-2` | Cross-Platform, Toolchain, and Missing-Runtime Blind Spots | Spec assumes single OS (`windows` or `linux`), omits `darwin` system symlinks or Unix `FIFO` non-blocking opens, breaks `go test` without `pwsh`, or cites APIs above `go.mod` | 5 (21.7%) | 31 (22.0%) |
| `WP-3` | Verification-to-Execution Binding and Confinement Gaps (TOCTOU) | Spec verifies digest/path `A` at check time but executes unpinned `B`, hashes post-copy bytes without retained `SHA256SUMS`, or allows ancestor move/symlink swaps before mutation | 8 (34.8%) | 33 (23.4%) |
| `WP-4` | Caller, Real-Entrypoint, and Input-Domain Divergence | Spec hardens a helper bypassed by the real CLI entrypoint, cites nonexistent internal symbols/signatures, or invents regexes/validators incompatible with valid SemVer/Git/HTTP inputs | 3 (13.0%) | 29 (20.6%) |
| `WP-5` | Multi-Artifact Governance, Role-Boundary, and Tense Drift | Spec violates `MaxPlanReviewPasses = 2`, assigns Stage-only plan edits to Ship (`P-010`), omits required review personas/schema keys, or narrates queued checks in past-completed tense | 2 (8.7%) | 14 (9.9%) |
| `WP-6` | Inter-Task Decomposition, File-Budget, and TDD Gate Deadlocks | Task split passes `ART-02` `<= 3` file width but fails sequential per-task compilation, puts CLI tests in the wrong Go package budget, or omits `.tmpl` / schema / `reviewops` twins | 0 (0.0%, `U4` split fixed in R2) | 12 (8.5%) |

### 2.2 `WP-1`: Incomplete Failure, Crash, and Rollback State Machines

Work-item specifications routinely prescribe a forward sequence (`create -> write -> verify -> cleanup`) plus a single nominal error branch, while omitting **interruption between non-atomic steps**, **double-fault rollback failure**, **cleanup of pre-existing unowned paths**, and **mutating workspace state before validating all inputs**.

* **Unconditional `finally` deleting pre-existing directories (`PR #113`, `.backlogit/queue/239.002-T.md`, Thread `4640478346`, R1)**: Specified `finally` cleanup removed `.gsd-migrate-tmp-$PID` unconditionally, even when local `-GsdBinaryPath` / `-BundlePath` overrides caused `Fetch-GitHubReleasePackage` to return without creating the directory — destroying any pre-existing tree at that path.
* **Workspace mutation before local-override staging (`PR #113`, `.backlogit/queue/239.002-T.md`, Thread `4648241579`, R4)**: Local overrides pointing inside `.autoharness` or `.gsd` left `$createdMigrateTmp = $false` and were not copied into invocation-owned staging before Step 1 renamed `.autoharness`, causing Step 3 provisioning to fail *after* the workspace had already been mutated.
* **Timed-out lock release stranding live-PID locks (`PR #113`, `.backlogit/queue/239.005-T.md`, Thread `4640478489`, R1)**: Acquiring `.recover` during `release()` with a 30-second budget meant contention exceeding 30s dropped the caller's `sharedFileLock` handle while leaving its live PID in the lock metadata, causing stale-lock recovery to refuse removal until process exit.
* **Crash between `O_EXCL` creation and JSON payload write (`PR #113`, `.backlogit/queue/239.005-T.md`, Thread `4640478526`, R1)**: Writer death after `O_EXCL` created `lockLeaf` left zero-byte or truncated JSON on disk; recovery rejected partial JSON, wedging the target indefinitely.
* **Double-fault rollback stranding published live-PID lock (`PR #113`, `.backlogit/queue/239.005-T.md`, Thread `4646395907`, R2)**: After switching to `tmpLeaf` + `Linkat` publication, if *both* `tmpLeaf` unlink and rollback `lockLeaf` unlink failed (e.g., transient permission/sharing error), acquisition returned `nil` handle while leaving a valid lock owned by the still-running PID on disk.
* **Killed recoverer stranding `.lock.recover` (`PR #106`, `.backlogit/queue/237.001-T.md`, Thread `4584700192`)**: Crash inside recovery before `defer` ran permanently blocked all subsequent recovery attempts.
* **Crash between capability-token digest persistence and caller receipt (`PR #109`, `.backlogit/queue/238.010-T.md`, Thread `4593227316`)**: Persisting the token digest before returning the raw token left an unrecoverable outstanding token that blocked re-issuance while no caller possessed the secret to consume it.
* **Crash-recovery replay altering historical bytes (`PR #100`, `.backlogit/queue/235.006-T.md`, Thread `4577577730`)**: Switching recovery replay from raw `AtomicWriteFile` to `AtomicWriteManagedText` normalized CRLF bytes on historical v1 intents, invalidating pre-recorded SHA-256 digests.

### 2.3 `WP-2`: Cross-Platform, Toolchain, and Missing-Runtime Blind Spots

Authoring agents operate in a single host environment (Windows + PowerShell in this dogfood workspace) and frequently write task specs that are subtly broken, uncompilable, or test-vacuous on `linux`, `darwin`, `set -u` POSIX shells, or hosts lacking optional runtimes.

* **OS-tagged RED test leaving Linux CI vacuous (`PR #113`, `.backlogit/queue/239.004-T.md`, Thread `4640478669`, R1)**: Placing the sole RED test in `reviewlock_windows_test.go` meant Linux `go test` compiled out the test entirely, neither failing on the RED stub nor exercising the new Unix lock implementation.
* **Over-corrected non-skipping test breaking Unix hosts without `pwsh` (`PR #113`, `.backlogit/queue/239.002-T.md`, Thread `4646395873`, R2)**: Requiring `TestConvertToGsdReleaseValidationAndContainedStaging` never to skip broke `go test ./...` on Unix developer machines and Go-only CI jobs lacking PowerShell, instead of pairing an unskipped Go contract test with a `findPowerShellForTest`-gated behavioral subtest.
* **Non-Linux Unix (`darwin`) `os.Link` fallback (`PR #113`, `.backlogit/queue/239.004-T.md`, Thread `4646395803`, R2)**: Using `SYS_LINKAT` only on Linux and falling back to pathname `os.Link` on macOS/BSD reintroduced external hardlink creation under parent directory swaps.
* **macOS `/tmp -> /private/tmp` system symlink aliases (`PR #113`, `.backlogit/queue/239.008-T.md`, Thread `4646395955`, R2)**: Rejecting every symlink component from `/` prevented `start.sh` and `start.ps1` from running inside any macOS temporary or `/var/folders` workspace.
* **Unix `FIFO` blocking `Open` DoS (`PR #113` `239.003-T.md` `4640478446`; `PR #109` `238.003-T.md` `4593227235`; `PR #100` `235.004-T.md` `4577717894` & `235.006-T.md` `4577817911`; `PR #83` `4532549971`)**: Five separate times across four Staging PRs, work items prescribed `Lstat` followed by standard `os.Open` or `curRoot.Open`, which hangs indefinitely on Unix if an attacker/process swaps the regular leaf for a named pipe (`FIFO`) before open (`O_NONBLOCK` required).
* **Go stdlib version mismatch against `go.mod` (`PR #109`, `.backlogit/queue/238.009-T.md`, Thread `4595436688`)**: Work item prescribed `os.Root.MkdirAll` (added in Go `1.25`), whereas `go.mod` and `.github/workflows/ci.yml:97` targeted Go `1.24.0`.
* **POSIX `set -u` unbound env expansion (`PR #109`, `.backlogit/queue/238.007-T.md`, Thread `4593227141`)**: Prescribed `$AGENT_TEMP_DIR` expansion aborted under `set -u` when the optional variable was unset.
* **OS-specific process-supervision & liveness semantics (`PR #109` `238.011-T.md` & `238.012-T.md` `4594326461`, `4593712675`, `4593853249`, `4595029068`; `PR #106` `237.001-T.md` `4584700231`)**: Shared-file `syscall.SYS_PRCTL` breaking Windows builds; `taskkill /T` missing descendants after root exit; `JOB_OBJECT_LIMIT_BREAKAWAY_OK` permitting job escape; Linux `Pdeathsig` firing on spawning OS-thread exit under Go's M:N scheduler; and Windows `OpenProcess` `ERROR_ACCESS_DENIED` misread as dead PID.

### 2.4 `WP-3`: Verification-to-Execution Binding and Confinement Gaps (TOCTOU)

The single highest-volume class across both `PR #113` (`34.8%`) and the 12-PR cohort (`23.4%`) occurs when a work item specifies a security or integrity check whose **verified subject is not cryptographically or handle-identically bound to the executed/mutated subject**:

* **Verifying `$stagedExe` while launching unpinned `& $gsdExe` (`PR #113`, `.backlogit/queue/239.002-T.md`, Thread `4648241424`, R4)**: Round 3 added `Assert-VerifiedStagedReleaseAssets` to verify `$stagedExe`, yet Step 3's launch line still invoked `& $gsdExe update` — allowing post-check replacement of `$gsdExe` to execute arbitrary unverified code while all staged checks passed.
* **Computing a fresh hash of `$stagedZip` instead of comparing against retained `SHA256SUMS` (`PR #113`, `.backlogit/queue/239.002-T.md`, Thread `4647490125`, R3)**: Step 3 hashed `$stagedZip` after copying and passed that newly computed digest to `--sha256`, turning `--sha256` into a tautology that accepted a tampered staged copy.
* **Staging verified binaries inside `.gsd` prior to legacy `Move-Item -Force` merge (`PR #113`, `.backlogit/queue/239.002-T.md`, Thread `4640478394`, R1)**: Allowed a decoy `.autoharness/runtime/tmp/.../gsd.exe` to overwrite the verified executable before invocation.
* **Pathname check-then-create and parent-relocation TOCTOU (`PR #113`, `239.008-T.md` `4640478572`, `4647490281`, `4648241525`; `239.004-T.md` `4647490237`, `4648241492`; `PR #109` `238.002-T.md` `4593414532`, `238.009-T.md` `4595306823`; `PR #100` `235.007-T.md` `4577781898`)**:
  - Checking `[ -L "$dir" ]` only on the final component while ignoring symlinked ancestors (`4640478572`).
  - Validating components and then calling `mkdir -p` / `New-Item -Force` / `os.MkdirAll` by pathname after an ancestor is swapped to an external symlink (`4647490281`, `4595306823`).
  - Pinning a Unix directory fd (`dirFile`) or subshell CWD (`cd -P`), which pins the *inode* rather than workspace containment: if `parentDir` or an upper ancestor is moved outside the workspace and replaced by a symlink back to the moved directory, `Lstat`/`O_NOFOLLOW` and leaf inode checks pass while `Linkat` or `mkdir -- "$seg"` mutates an external directory (`4647490237`, `4648241492`, `4648241525`).
  - Validating the symlink-resolved path against an allowlist (`resolveBodyFile`) and then opening the original lexical path (`4577781898`).

### 2.5 `WP-4`: Caller, Real-Entrypoint, and Input-Domain Divergence

Work items drafted from prose summaries or partial file reads frequently target the wrong function, miss sibling callsites in the real CLI path, cite nonexistent helper signatures, or over-constrain input grammars:

* **Hardening dead/secondary helper while CLI calls private twin (`PR #113`, `.backlogit/queue/239.003-T.md`, Thread `4647490190`, R3)**: `239.003-T` hardened exported `CheckAgentSkillReferences` in `internal/verifyworkspace/skillrefs.go`, whereas `gsd verify-workspace` (`VerifyWorkspaceMap`) actually invokes private `checkAgentSkillReferences` at `internal/verifyworkspace/verify.go:1711` — leaving the CLI path completely unhardened.
* **Over-strict SemVer regex breaking supported prerelease and build-metadata tags (`PR #113`, `.backlogit/queue/239.002-T.md`, Thread `4647490331`, R3)**: Prescribed tag regex rejected `v1.7.0-rc.1` and `v1.7.0+build.1` (and `+` in `SHA256SUMS` asset names), contradicting `bundle.IsValidSemver` and `.github/workflows/release.yml`.
* **Unbumped contract marker hiding template updates from `tune` (`PR #113`, `.backlogit/queue/239.008-T.md`, Thread `4640478712`, R1)**: Preserving legacy `1.1.0` startup script markers caused `PlanStartupScriptMigration` to classify pre-containment scripts as `current` and emit no refresh proposal.
* **Query-free redirect URL check breaking GitHub Release signed asset redirects (`PR #109`, `.backlogit/queue/238.005-T.md`, Thread `4592981730`)**: GitHub release asset endpoints redirect to temporary signed cloud-storage URLs with query parameters; applying the query-free origin validator to redirects broke every release download.
* **Nonexistent internal symbols and mismatched signatures (`PR #109` `238.009-T.md` `4595633462` `ops.IsSymlinkOrReparsePoint(fi)`; `PR #91` `232.002-T.md` `4567790714` `runRoutingResolve`; `PR #100` `235.007-T.md` `4577577763` `readBounded(p string)`)**: Work items named functions or parameter lists that did not exist in the codebase.
* **Incomplete callsite and control-flow analysis in `cli.go` and `verify.go` (`PR #106` `237.010-T.md` `4584700291`, `4584833809`, `4585020446`, `4585205961`; `PR #83` `4532550092`, `4532646462`, `4532720262`)**: Placing new checks after an early return (`cli.go:1012`), behind an unreachable `baseRef == ""` guard (`cli.go:997`), validating a Git revision ref with `ValidateBranchShortName`, or hardening one `VerifyWorkspaceMap` pass while six other readers in `verify.go` reopened unverified files directly.

### 2.6 `WP-5`: Multi-Artifact Governance, Role-Boundary, and Tense Drift

* **Bypassing `MaxPlanReviewPasses = 2` via legacy distinct-artifact flag (`PR #113`, `docs/reviews/...-attempt-05.md`, Thread `4640478626`, R1)**: `ValidatePlanReviewPassBudget` enforced the 2-pass cap only on `--in-place`, allowing `attempt-05` to be recorded via `--artifact-path`.
* **Completion-tense claims in queued staging artifacts (`PR #113` `4640478749`; `PR #109` `4593853278`; `PR #94` `4571556021`, `4571556036`)**: Plan reviews and deliberations stated that runtime probes, regressions, or detector sweeps across 37 closures were "verified" or "complete" while implementation tasks were still `queued`.
* **Role-boundary violation scripted into task body (`PR #97`, `.backlogit/queue/234.004-T.md`, Thread `4576366916`)**: Task instructed `Ship` to edit a `docs/plans/*.md` file, which `_ship.agent.md` (`P-010`) explicitly forbids.
* **Schema/persona contract omissions (`PR #91` `4567273289`, `4567539346`; `PR #94` `4571390399`)**: Using new `.gsd/config.yaml` keys (`unavailable_routes`) without adding them to `additionalProperties: false` JSON schemas, or recording `PASS` on a plan review whose roster omitted mandatory personas.

### 2.7 `WP-6`: Inter-Task Decomposition, File-Budget, and TDD Gate Deadlocks

* **Cross-task symbol and test split breaking per-task compilation and `P-004` RED/GREEN (`PR #109`, `.backlogit/queue/238.011-T.md`, Threads `4594576338` & `4594741222`)**: To stay within the 3-file budget, `238.011-T` (`U11a`) contained only production files calling `runPlatformSupervisedFixedArgv`, while both the Linux implementation of that symbol and *all* unit tests were placed in `238.012-T` (`U11b`) — making `U11a` impossible to compile on Linux or verify under `P-004` before `U11b` ran.
* **Go package-boundary vs acceptance-test budget mismatch (`PR #106`, `.backlogit/queue/237.010-T.md`, Thread `4585096670`)**: Acceptance criteria required `cli.Run` tests, but `## File Budget` permitted only `internal/gates/gates_test.go` (`package gates`), requiring a Round 6 split into `237.011-T`.
* **Omitted paired surfaces (`PR #75`, `229.008-T.md` `4516715350`, `229.005-T.md` `4516715413`; `PR #97` `234.020-T.md` `4576366928`)**: Editing `.github/instructions/*.md` without its `templates/instructions/*.tmpl` source in the file budget (guaranteeing a downstream `PAR-01` / `verify-workspace` failure), omitting `internal/ops/reviewops.go` when adding `--in-place` CLI flags, or requiring zero repo-wide lint errors while omitting offending files from every task's budget.

---

## 3. Root-Cause Diagnosis — Why Local `plan-review` and `rubber-duck` Missed What Hosted Copilot Caught

The escape of `129` specification defects into hosted Copilot review is not an accident of reviewer prompt wording; it is the mechanical consequence of **six structural gaps** in the current Stage workflow:

### 3.1 Cause 1: The Post-Review Harvest Blind Spot (`plan-review` Runs Before `.backlogit/queue/*.md` Exists)

Stage's current pipeline order is:

```text
deliberate -> impl-plan -> plan-harden -> plan-review (2-pass cap) -> harvest -> chore/stage-* PR
```

`plan-review` (including cross-model personas and `rubber-duck`) inspects **only `docs/plans/{slug}-plan.md`**. Only *after* `plan-review` stamps `verdict: PASS` does `harvest` decompose the plan into `8–20` individual `.backlogit/queue/*-T.md` files. To satisfy `harvest`'s self-contained task rule ("keep descriptions self-contained enough for the next executor to act without reopening the plan"), Stage expands high-level plan units into **concrete procedural pseudo-code** inside each `.backlogit/queue/*-T.md` file: exact regexes, variable names (`$gsdExe` vs `$stagedExe`), line-number ranges (`lines 386-405`), OS build tags (`reviewlock_windows_test.go`), and 3-file budget partitions (`U11a` vs `U11b`).

**No local multi-persona adversarial review or semantic contract validator runs on `.backlogit/queue/*.md` after `harvest`**. Hosted Copilot is literally the **first** adversarial reader to inspect the harvested `.backlogit/queue/*.md` artifacts alongside the codebase — explaining why `76.6%` of all staging PR findings land directly on `.backlogit/queue/*.md`.

### 3.2 Cause 2: Narrative Prose Masks Missing Cells in the State-Space Matrix

Inspecting `.backlogit/queue/239.002-T.md` (`4,500+` characters of nested bullet prose) illustrates why LLM reviewers skim past deep bugs in prose work items:

* Prose is **additive and persuasive**: describing what happens when `SHA256SUMS` mismatches reads as thorough security engineering, masking the unstated question of whether the binary launched 25 lines later (`& $gsdExe`) is the staged copy that was verified (`$stagedExe`).
* Prose has **no schema-enforced completeness**: omitting a `darwin` row, a `pwsh-absent` row, or a `both-unlinks-fail` row leaves no visible hole in a paragraph. Both human and LLM reviewers suffer from happy-path completion bias unless forced to verify a closed Cartesian product of `(mutation_step x failure_mode x platform x caller x race_window)`.

### 3.3 Cause 3: Persona Rubrics Are Broadly Qualitative Rather Than Surface-Triggered

In `.github/skills/plan-review/SKILL.md`, reviewer personas receive generic qualitative mandates ("Evaluate proposed type signatures, error handling, package boundaries", "Review cohesion, coupling, module boundaries"). None of the personas is fed a **deterministic checklist of fault-line obligations derived from the touched technical surfaces**. Consequently, `FIFO` non-blocking open bugs escaped in **four separate Staging PRs** (`PR #83`, `PR #100`, `PR #109`, `PR #113`) even after being fixed repeatedly in earlier shipments: `Learnings Researcher` searches `docs/compound/` by keyword, whereas a deterministic surface rule (`touches Lstat/OpenRoot/containment -> require O_NONBLOCK / FIFO swap test`) fires with `100%` recall every time.

### 3.4 Cause 4: Ungrounded Symbol, Call-Graph, and Toolchain Claims (`ENGRAM_DEGRADED` Without AST Fallback)

Closure records across `238-S`–`245-S` show that `agent-engram` was frequently `ENGRAM_DEGRADED` (daemon IPC pipe unavailable), causing Stage to fall back to manual `grep` and partial file views. Without an automated Go AST / call-graph check over `.backlogit/queue/*-T.md`:

* Stage hardened `CheckAgentSkillReferences` (`skillrefs.go`) without noticing `VerifyWorkspaceMap` called `checkAgentSkillReferences` (`verify.go:1711`).
* Stage referenced nonexistent functions (`runRoutingResolve`, `ops.IsSymlinkOrReparsePoint(fi)`) and Go `1.25` stdlib methods (`os.Root.MkdirAll`) in a Go `1.24.0` module.
* Hosted Copilot, by contrast, cross-references the repository index and full target files against every concrete symbol and line citation in `.backlogit/queue/*.md`.

### 3.5 Cause 5: `ART-02` Validates Envelope Hygiene, Not Execution Semantics

`internal/detectors/art/art02.go` proved that deterministic pre-review detectors eliminate entire finding classes: once `ART-02` enforced backticked `## File Budget` paths (`<= 3` files), `harness-surface:*` labels, `parent_id`/`dependencies`/`references` existence, and Tarjan cycle detection, those exact structural defects (`PR #87` body finding `5866048974`, `PR #91` 3-node cycle `4567273175`) vanished from subsequent PRs. However, `ART-02` stops at the Markdown envelope: it cannot see that `internal/gates/gates_test.go` cannot import `internal/cli`, that `U11a` calls a Linux symbol defined in `U11b`, or that `reviewlock_windows_test.go` leaves Linux `P-004` RED execution vacuous.

### 3.6 Cause 6: Unvalidated Ad-Hoc Prose Patching Across Review Rounds

When a staging finding is remediated (locally or on a PR), Stage edits prose lines inside `.backlogit/queue/*-T.md` directly and re-pushes without re-evaluating a formal invariant graph. Each point fix perturbs adjacent invariants (e.g., removing `t.Skip` to guarantee RED honesty breaks `pwsh`-less Linux; adding `Assert-VerifiedStagedReleaseAssets` leaves `& $gsdExe` unpinned), creating `4–17` round review chains.

---

## 4. Proposed Architecture: Deterministic Work-Item and Plan Fault-Line Graph

To shift defect discovery from `15-minute` hosted Copilot rounds to `< 5-second` local deterministic checks plus a single bounded post-harvest adversarial pass, GSD should introduce a **three-pillar Work-Item & Plan Fault-Line Graph architecture**:

1. **Pillar 1 — Structured Work-Item & Plan Contract Schema (`workitem-contract v1`)** embedded inside `.backlogit/queue/*-T.md` (and unit blocks in `docs/plans/*.md`).
2. **Pillar 2 — Deterministic Fault-Line & Dependency DAG Compiler (`gsd gate workitem-graph`, backed by `PLN-01` and `ART-03` detectors + a Go AST / `agent-engram` analyzer)** that automatically attaches required risk-mitigation and test-proof nodes from touched surfaces and call graphs.
3. **Pillar 3 — Post-Harvest Topological Gate Simulation & Graph-Guided Local Adversarial Audit** wired into `_stage.agent.md` *after* `harvest` and before any `chore/stage-*` branch push (and re-run on every staging delta).

### 4.1 Architectural Options and Trade-Offs (For Stage Deliberation)

| Criterion | Option A: Expanded Prose Checklists in `plan-review` Prompts | Option B: Pure YAML/JSON Replacement of Backlog Markdown | Option C (Recommended): Hybrid Contractual Markdown + Deterministic `workitem-graph` DAG Gate |
|---|---|---|---|
| Mechanism | Add `WP-1`–`WP-6` prose reminders to `plan-review` and `harvest` skill prompts | Replace `.backlogit/queue/*.md` prose bodies with strict machine-only JSON/YAML specs | Embed an `ART-01`-bounded `yaml` contract block inside `.backlogit/queue/*-T.md` + compile/verify Fault-Line DAG via `gsd gate workitem-graph` + run 1 graph-scoped post-harvest adversarial pass |
| Determinism (`029-DL` Law) | Low — relies on stochastic LLM attention over long prose; vulnerable to happy-path skimming | High — schema-validated, but still needs codebase AST/caller checks for `WP-4`/`WP-6` | High — deterministic Go gate verifies schema, AST symbols, callers, `go.mod` ceiling, slice compilation topology, and surface fault obligations |
| Catches Post-Harvest `.backlogit/` Drift | No (`plan-review` still runs pre-harvest; prompt reminders during `harvest` are self-graded) | Yes | Yes — `ART-03` and `gsd gate workitem-graph` execute directly against harvested `.backlogit/queue/*-T.md` files and re-run on every edit |
| Constitution Principle IX & `backlogit` Compatibility | Compatible | Poor — breaks `backlogit` section tooling, human diff legibility, and prose context | Fully compatible — preserves Markdown + YAML frontmatter + `## File Budget` + `## Acceptance Criteria` while making invariants machine-checkable |
| Token & Latency Cost | High token burn (longer prompts across 7 personas), modest recall gain | Medium implementation migration cost across `backlogit` consumers | `< 3s` zero-token local static graph gate + ~40–60% fewer hosted Copilot rounds (saving hours of polling and 100k+ tokens per complex shipment) |
| Primary Risk / Cons | Repeats the exact failure mode of prose-only guardrails | Over-rigid for pure docs/research tasks; high ecosystem churn | Requires curated surface-trigger rules with clean `not_applicable` predicates so low-risk tasks are not burdened with boilerplate |

### 4.2 Pillar 1: Structured Work-Item Contract Schema (`workitem-contract v1`)

Every harvested task item (`.backlogit/queue/*-T.md`) with `harness-surface:harness-architect` (and high-risk script/template tasks) carries a concise, machine-parsed `workitem-contract` YAML block enclosed in dedicated `ART-01` `workitem-contract` `BEGIN` / `END` HTML comment lines (shown below), keeping narrative prose brief and non-duplicative:

````markdown
<!-- BEGIN:workitem-contract -->
```yaml
contract_version: "1.0"
surface_class: "script-and-release-staging" # code / lock-cas / fs-containment / script / template-parity / docs-only
toolchain_bounds:
  go_version_max: "1.24.0"
  shells: ["pwsh-7", "powershell-5.1", "bash-3.2-set-u"]

entrypoints_and_callers:
  modified_symbols:
    - path: "scripts/convert-to-gsd.ps1"
      symbol: "Fetch-GitHubReleasePackage"
  production_entrypoints:
    - caller: "scripts/convert-to-gsd.ps1:<main-step-0..3>"
      disposition: "in_scope"
  unmigrated_sibling_callers: [] # fail-closed if AST/engram finds an unlisted caller in the same subsystem

input_domain_grammar:
  - input: "$ReleaseTag / $resolvedTag"
    accepted_domain: "SemVer 2.0 full (vX.Y.Z, -prerelease, +build) aligned with bundle.IsValidSemver"
    rejected_domain: "path separators, control/whitespace, '..' segments"
  - input: "-GsdBinaryPath / -BundlePath local overrides"
    accepted_domain: "external path OR path inside .autoharness / .gsd (staged before Step 1 mutation)"

trust_and_confinement_bindings:
  - id: "BIND-EXE"
    verified_subject: "$stagedExe (SHA-256 == retained $expectedExeSha256 from SHA256SUMS)"
    consumed_subject: "& $stagedExe update (immutable exclusive invocation dir; never & $gsdExe)"
  - id: "BIND-ZIP"
    verified_subject: "$stagedZip (SHA-256 == retained $expectedZipSha256 from SHA256SUMS)"
    consumed_subject: "--sha256 $expectedZipSha256 passed to gsd update"
  - id: "STAGE-ISOLATION"
    staging_root: ".gsd-migrate-tmp-$PID-$GUID (outside both .autoharness and .gsd)"

state_and_rollback_matrix:
  - step: "pre_step1_input_staging"
    pre_mutation_invariant: "Zero renames/writes to .autoharness or .gsd before $stagedExe and $stagedZip are verified"
    crash_or_partial_state: "Only invocation-owned $migrateTmpDir exists"
    single_fault_cleanup: "Remove $migrateTmpDir iff $createdMigrateTmp == true"
    double_fault_disposition: "Surface cleanup warning; workspace .autoharness/.gsd untouched"

platform_execution_matrix:
  windows:
    behavior: "Full PowerShell behavioral execution + Go contract assertions"
    red_test: "internal/startupscript/convert_to_gsd_test.go:TestConvertToGsdReleaseValidationAndContainedStaging"
  linux:
    behavior: "Unskipped Go contract assertions; behavioral subtest runs when pwsh present, skips cleanly when absent"
    red_test: "internal/startupscript/convert_to_gsd_test.go:TestConvertToGsdReleaseValidationAndContainedStaging"
  darwin:
    behavior: "Same as linux; permits /tmp -> /private/tmp and /var -> /private/var system root aliases"
    red_test: "internal/startupscript/convert_to_gsd_test.go:TestConvertToGsdReleaseValidationAndContainedStaging"

slice_executability:
  provides_symbols: ["Read-ValidatedReleaseSha256Sums", "Assert-VerifiedStagedReleaseAssets"]
  requires_symbols: ["Assert-WorkspaceContainedPath"]
  paired_surfaces: []
```
<!-- END:workitem-contract -->
````

**Why this eliminates prose blind spots**:

* Thread `4648241424` (verifying `$stagedExe` while running `& $gsdExe`) becomes an immediate contradiction in `trust_and_confinement_bindings` (`verified_subject != consumed_subject`).
* Thread `4648241579` (local overrides inside `.autoharness` breaking after Step 1 rename) is caught by `input_domain_grammar` + `pre_step1_input_staging` (`Zero renames/writes to .autoharness or .gsd before inputs are staged`).
* Thread `4640478669` (Windows-only RED test) is caught mechanically because `platform_execution_matrix.linux.red_test` points to a `_windows_test.go` file.

### 4.3 Pillar 2: Deterministic Fault-Line and Dependency DAG (`gsd gate workitem-graph`)

Rather than relying on authors to remember every risk, `gsd gate workitem-graph --shipment <id> --json` (exposing detectors `PLN-01` for plans and `ART-03` for queued work items) **compiles a typed directed acyclic graph `G = (V, E)`** from four deterministic inputs:

1. Queued shipment manifest and `.backlogit/queue/*-T.md` work items (`## File Budget`, `dependencies`, `workitem-contract` YAML block).
2. Repository codebase index: `agent-engram` (`list_symbols`, `map_code`, `impact_analysis`, `query_graph`) when the daemon is bound, with a **mandatory built-in Go `go/ast` + `go/types` + stdlib-version fallback** so `ENGRAM_DEGRADED` never degrades caller or symbol verification.
3. Workspace manifest and schemas: `.gsd/harness-manifest.yaml` (`template <-> installed path` pairs), `.gsd/config.yaml`, `schemas/*.schema.json`, and `go.mod` (`go 1.24.0`).
4. **Deterministic Surface-Trigger Catalog (`internal/detectors/workitemgraph/rules.go`)** — pure functions mapping touched paths, imports, and AST patterns to mandatory `SURFACE_FAULT_NODE` obligations.

#### 4.3.1 Canonical Node and Edge Model

* **Nodes (`V`)**:
  * `TASK_SLICE` (`239.002-T`, ...): owns `file_budget`, `provides_symbols`, `requires_symbols`, and `red_test` targets.
  * `CALLER_OBLIGATION`: auto-generated for every production caller (`cmd/`, `internal/cli/`, `internal/gates/`, `internal/verifyworkspace/`) of a package/concept touched by `TASK_SLICE` that calls a parallel/unhardened sibling function (e.g., `verify.go:1711` `checkAgentSkillReferences` alongside `skillrefs.go` `CheckAgentSkillReferences`).
  * `SURFACE_FAULT`: auto-attached risk node with deterministic verification predicate (table below).
  * `CONTRACT_CLAUSE`: specific field in `workitem-contract` addressing a `SURFACE_FAULT` or `CALLER_OBLIGATION`.
  * `TEST_OBLIGATION`: named test function + file + OS build-tag set proving `RED -> GREEN` coverage for the fault node.
* **Edges (`E`)**:
  * `TASK_DEPENDS_ON` (`T_b -> T_a`): explicit `backlogit` `blocks` dependency.
  * `SYMBOL_REQUIRES` (`T_b -> T_a`): `T_b.requires_symbols` resolved to `T_a.provides_symbols` (fails closed if `T_b` does not depend on `T_a` or if a required symbol has no provider in the repo or prior DAG slice).
  * `TRIGGERS_FAULT` (`TASK_SLICE -> SURFACE_FAULT`): deterministic attachment from touched file budget / imports.
  * `MITIGATED_BY` (`SURFACE_FAULT -> CONTRACT_CLAUSE`) and `PROVEN_BY` (`CONTRACT_CLAUSE -> TEST_OBLIGATION`): required discharge chain (unless closed by an explicit `WAIVED_BY` / `DEFERRED_TO_STASH` edge citing a valid rationale).

#### 4.3.2 Deterministic Surface-Trigger Rules Mapped to Historical Escapes

| Rule ID | Deterministic Trigger Condition (File Budget / AST / Imports) | Auto-Attached `SURFACE_FAULT` Nodes | Historical Escapes Prevented |
|---|---|---|---|
| `FG-FS-01` | Budget touches `os.OpenRoot`, `os.Lstat`, `filepath.EvalSymlinks`, `unix.Linkat`, `os.Mkdir*`, or containment helpers | `NONBLOCK_FIFO_OPEN`, `ANCESTOR_MOVE_AND_SYMLINK_REVALIDATION`, `FD_RELATIVE_MUTATION_NO_OS_LINK_FALLBACK`, `DARWIN_PRIVATE_TMP_VAR_ALIAS` | `PR #113` (`4640478446`, `4646395803`, `4646395955`, `4647490237`, `4648241492`); `PR #109` (`4593227235`, `4593414532`, `4595306823`); `PR #100` (`4577717894`, `4577781898`); `PR #83` (`4532549971`) |
| `FG-LOCK-02` | Budget touches `*lock*`, `caswrite*`, `checkpoint/*`, `journal_persist*`, or `fault_classifier*` | `CRASH_BETWEEN_CREATE_AND_SYNC`, `DOUBLE_FAULT_ROLLBACK_LIVE_PID`, `TIMEOUT_RELEASE_OWNERSHIP_SAFETY`, `WINDOWS_ACCESS_DENIED_LIVENESS`, `HISTORICAL_INTENT_RAW_BYTE_REPLAY` | `PR #113` (`4640478489`, `4640478526`, `4646395907`); `PR #109` (`4593227316`); `PR #106` (`4584700192`, `4584700231`, `4584833752`); `PR #100` (`4577577730`) |
| `FG-EXEC-03` | Budget touches `deploy/*`, `convert-to-gsd.ps1`, `SHA256SUMS`, release/update downloaders, or subprocess runners | `VERIFIED_EQ_EXECUTED_SUBJECT`, `RETAINED_EXPECTED_DIGEST_BINDING`, `STAGE_OUTSIDE_MUTATED_DIRS`, `PRE_MUTATION_OVERRIDE_STAGING`, `REDIRECT_SIGNED_QUERY_COMPAT`, `SUBPROCESS_TREE_QUIESCENCE` | `PR #113` (`4640478394`, `4647490125`, `4648241424`, `4648241579`); `PR #109` (`4592981730`, `4592981857`, `4593712675`, `4593853249`, `4595029068`) |
| `FG-SCR-04` | Budget touches `scripts/*.{ps1,sh}`, `.githooks/*`, or `templates/scripts/*.tmpl` | `EXCLUSIVE_NONCE_DIR_CREATION_GUARD`, `STEPWISE_CONFINED_MKDIR`, `POSIX_SET_U_UNBOUND_VAR_GUARD`, `OPTIONAL_PWSH_SKIP_PAIRING`, `STARTUP_MIGRATION_MARKER_VERSION` | `PR #113` (`4640478346`, `4640478572`, `4640478712`, `4646395873`, `4647490281`, `4648241525`); `PR #109` (`4592981786`, `4592981815`, `4593227141`) |
| `FG-CALL-05` | Go AST / `agent-engram` scan of symbols named or modified in task body and `## File Budget` | `SYMBOL_AND_SIGNATURE_EXISTS`, `ALL_CLI_AND_GATE_CALLERS_ACCOUNTED`, `INPUT_GRAMMAR_PARITY_WITH_EXISTING_VALIDATORS`, `STDLIB_API_WITHIN_GOMOD_VERSION` | `PR #113` (`4647490190`, `4647490331`); `PR #109` (`4595436688`, `4595633462`); `PR #106` (`4584700291`, `4584833809`, `4585020446`, `4585205961`); `PR #91` (`4567790714`); `PR #83` (`4532550092`) |
| `FG-SLICE-06` | Applied to every task (`-T`) and topological prefix `U_1 .. U_k` in the shipment | `CROSS_OS_NON_VACUOUS_RED_TEST`, `TEST_PACKAGE_IMPORT_LEGALITY`, `PREFIX_SLICE_SYMBOL_CLOSURE`, `MANIFEST_TEMPLATE_AND_SCHEMA_TWIN_PARITY`, `ROLE_BOUNDARY_AND_SPEC_TENSE_CHECK` | `PR #113` (`4640478626`, `4640478669`, `4640478749`); `PR #109` (`4594576338`, `4594741222`, `4593853278`); `PR #106` (`4585096670`); `PR #97` (`4576366916`, `4576366928`); `PR #91` (`4567539346`); `PR #75` (`4516715350`, `4516715413`) |

### 4.4 Pillar 3: Post-Harvest Topological Traversal and Local Adversarial Work-Item Gate

To close the Post-Review Harvest Blind Spot (§3.1), Stage's pipeline adds **Step 4.5 (Work-Item Graph Gate & Post-Harvest Adversarial Audit)** between `harvest` / `Shipment Assembly` and Orchestrator Step 1.5 (`chore/stage-*` publication):

```text
impl-plan -> plan-harden -> plan-review (Pass 1..2 on Plan)
  -> harvest + shipment assembly (.backlogit/queue/*-T.md created)
  -> [NEW] Step 4.5a: `gsd gate workitem-graph --shipment <id> --json` (deterministic topological DAG check, < 3s)
  -> [NEW] Step 4.5b: 1 Bounded Graph-Guided Adversarial Work-Item Pass over `.backlogit/queue/*-T.md` + target source slices
  -> [NEW] Step 4.5c: Re-run `gsd gate workitem-graph` after any remediation edit (0 unresolved fault nodes)
  -> Orchestrator Step 1.5 `chore/stage-*` PR -> Hosted Copilot Review (converges in 1-2 rounds instead of 4-17)
```

#### 4.4.1 Step-by-Step Execution Mechanics

1. **Topological Prefix Simulation (`Step 4.5a`, deterministic Go gate)**:
   * Evaluates tasks `T_1, T_2, ..., T_n` in topological `blocks` order.
   * At each step `k`, verifies:
     1. `requires_symbols(T_k)` is a subset of `existing_repo_symbols U union_{i <= k} provides_symbols(T_i)` across **all** target `GOOS` platforms (`linux`, `windows`, `darwin`) — catching `PR #109` `U11a`/`U11b` missing Linux symbol and missing test deadlocks immediately.
     2. Every `red_test` in `T_k` resides in a Go package permitted by `T_k`'s `## File Budget` that can legally import the target symbols without circular imports (`PR #106` `gates_test.go` vs `cli.Run`), and includes at least one untagged or multi-OS test file so Linux and Windows CI both execute `RED -> GREEN` (`PR #113` `239.004-T`).
     3. Every stdlib symbol cited in `T_k` exists in the Go version pinned by `go.mod` (`go/types` / stdlib API version table, catching `os.Root.MkdirAll` on Go `1.24.0` in `PR #109`).
     4. Every modified `.github/` or `templates/` path in `T_k` (or a declared dependent task in the same shipment) includes its `.gsd/harness-manifest.yaml` counterpart, and any new `.gsd/config.yaml` key has a corresponding `schemas/*.schema.json` task (`PR #75`, `PR #91`).
     5. Every `SURFACE_FAULT` and `CALLER_OBLIGATION` node attached by `FG-FS-01`–`FG-SLICE-06` is linked to a non-empty `CONTRACT_CLAUSE` and `TEST_OBLIGATION` (or an explicit `not_applicable` / `deferred_stash_id` disposition).
     6. Prose in `docs/plans/*.md`, `docs/decisions/*.md`, `docs/reviews/*.md`, and `.backlogit/queue/*.md` contains zero past-tense execution claims ("verified on Windows and POSIX", "zero findings across 37 closures") for artifacts whose covering shipment is still `queued` (`WP-5`), and `RecordReviewResult` enforces `MaxPlanReviewPasses = 2` on **both** `--in-place` and `--artifact-path` (closing `F4CA2DB7`).
2. **Graph-Guided Local Adversarial Work-Item Pass (`Step 4.5b`, 1 bounded pass)**:
   * Dispatches a focused adversarial reviewer (using the configured `anchor_review` / `rubber-duck` cross-model route when available) **over the actual `.backlogit/queue/*-T.md` files**, passing a compact machine-assembled context bundle per task:
     * The task's `workitem-contract` block and `## Acceptance Criteria`,
     * Its attached `SURFACE_FAULT` and `CALLER_OBLIGATION` subgraph, and
     * Exact AST-extracted slices of the target production functions and callers (e.g., `convert-to-gsd.ps1:680-715`, `verify.go:1705-1745`).
   * Because the reviewer checks concrete contract bindings against actual code lines rather than reading 50 pages of narrative prose cold, token consumption drops while recall on subtle TOCTOU/state-machine bugs (`verified_subject != consumed_subject`, double-fault rollback) rises sharply.
3. **Mandatory Delta Re-Verification (`Step 4.5c`)**:
   * Any edit to `.backlogit/queue/*.md` (whether during Step 4.5b or during hosted PR review) re-runs `gsd gate workitem-graph --shipment <id>` before commit/push so point fixes never silently drop an OS test, break a file budget, or unpin a verified binary.

### 4.5 Phased Implementation Rollout

* **Phase 1 — Envelope, Slice-Closure, Toolchain & Tense Linter (`ART-03` + `MaxPlanReviewPasses` parity)**:
  * Enforce `MaxPlanReviewPasses = 2` across all `RecordReviewResult` modes (`--in-place` and `--artifact-path`).
  * Deliver `ART-03` checking: cross-OS build-tag RED non-vacuity (`_windows_test.go` without Unix/untagged twin), Go package-vs-budget import legality, `.gsd/harness-manifest.yaml` template/installed pair completeness across shipment task budgets, `go.mod` stdlib API version compatibility, Stage/Ship `P-010` role-boundary compliance in task prose, and queued-shipment completion-tense bans.
* **Phase 2 — `workitem-contract v1` Schema + `harvest` Structured Emission**:
  * Add `ART-01`-delimited `workitem-contract` block generation to `impl-plan`, `plan-harden`, and `harvest` templates/mirrors (`surface_class`, `entrypoints_and_callers`, `input_domain_grammar`, `trust_and_confinement_bindings`, `state_and_rollback_matrix`, `platform_execution_matrix`, `slice_executability`), exempting `docs-only` tasks via lightweight `surface_class: "docs-only"` stubs.
* **Phase 3 — `gsd gate workitem-graph` DAG Engine (`FG-FS-01`..`FG-SLICE-06` + Go AST / `agent-engram` Caller Index)**:
  * Implement the deterministic Fault-Line DAG compiler, topological prefix simulator, and `go/packages` + `agent-engram` caller-divergence detector (catching `verify.go:1711`-style sibling bypasses offline even under `ENGRAM_DEGRADED`), persisting `.gsd/runtime/workitem-graph/{shipment_id}.json`.
* **Phase 4 — Stage Step 4.5 Post-Harvest Graph-Guided Adversarial Review & `EF9402A4` `R3` Matrix Integration**:
  * Wire `gsd gate workitem-graph` + 1 bounded graph-scoped adversarial pass over `.backlogit/queue/*-T.md` into `_stage.agent.md` and `gsd-dark-mode`, tracking hosted Copilot escape counts per shipment in Step 6b closure metrics with a target of **`<= 1` hosted Copilot round and `0` escaped `WP-1`–`WP-6` findings on `chore/stage-*` PRs**.

---

## 5. Integration Map Across Active GSD Architecture and Stash Epics

| Existing Surface / Active Stash Tracker | Relationship to `WP-1`–`WP-6` and `workitem-graph` Architecture | Concrete Integration Seam |
|---|---|---|
| `D911A3B2` (`031-DL` Epic: Deterministic Pre-Review Evidence System) | Supplies the missing Stage-side semantic soundness detectors (`PLN-01`, `ART-03`) extending `031-DL` unit `S2` (`D-ART`, `C327A8DE`), `S6` (`D-TEST`, `7A3F570B`), and `S7` (`D-STATE`, `926FEA6D`) | Registers `ART-03` and `PLN-01` in `internal/detectors/` using the shipped `S1` (`149-F`) `DetectorEntry` / `DetectorFinding` SDK (`detectors.go`) |
| `89E833E1` (`031-DL` `S8` / `S10`: Shipment-Level Fault-Line Evidence DAGs) | Instantiates `89E833E1`'s versioned fault-line DAG contract (`applicability`, `validator`, `required_evidence`, `dependencies`, `waiver_authority`) at **Stage time** rather than waiting until post-implementation Ship review | Stage persists verified `workitem-graph` node receipts per shipment; Ship's downstream `S8` shipment evidence DAG ingests those receipts and verifies each `TEST_OBLIGATION` actually ran `RED -> GREEN` before `S10` blocking promotion |
| `926FEA6D` (`031-DL` `S7`: Mutation Postcondition & Crash-Boundary Framework) | Directly grounds `WP-1` (`state_and_rollback_matrix`) in `926FEA6D`'s declared transitions, atomicity class, and crash-boundary behavior | `FG-LOCK-02` and `FG-EXEC-03` fault nodes require explicit pre-mutation invariants, single-fault cleanup, and double-fault liveness dispositions matching `926FEA6D` |
| `EF9402A4` `R2` (Pre-Approval / Pre-Claim Gate & Cadence Simulation) | Directly implements `R2`'s requirement to simulate task admission, `open_red` / green-maker mappings, and executor gate compatibility *before* approval and claim | `gsd gate workitem-graph` simulates sequential `U_1..U_n` symbol closure, package-import legality, cross-OS RED non-vacuity, and `P-010` role boundaries prior to staging PR creation and `pre_claim` |
| `EF9402A4` `R3` (Deduplicated Review Coverage Matrix & Upfront `ACK` Validation) | Eliminates redundant cold prose reads across 7 personas while targeting adversarial review directly at `.backlogit/queue/*.md` fault lines | Step 4.5b feeds each reviewer persona its deduplicated Fault-Line Subgraph + AST code slice with SHA-256 source fingerprints and `<= 5s` EOF `ACK` validation |
| `F4078D0A` (Local Ship CI Replication & Selective Regression Graph) | Forms a symmetric two-stage local shield: `workitem-graph` catches spec/plan logic defects locally in Stage (`chore/stage-*`), while `F4078D0A` + `internal/testgraph` catches build/lint/test defects locally in Ship (`feat/*`) | Shares Go package/import graph discovery (`internal/testgraph`) with `FG-CALL-05` and `FG-SLICE-06` offline AST analysis |
| `B2E20BBF` & `C9CD24F3` (Prioritize TDD/BDD Behavioral Gates Over Circular Prose Churn) | Resolves the root cause of expensive language-churn loops by replacing verbose duplicated prose pseudo-code with compact YAML behavioral contracts and executable test obligations | `workitem-contract` binds every requirement directly to `TEST_OBLIGATION` nodes (`saw_red -> green_after_red`) while `RecordReviewResult` in-place 2-pass enforcement prevents append-only review prose loops |
| `2026-09-07` Copilot Taxonomy (`RC-1`–`RC-12`) + `DOC-01` / `PAR-01` / `ART-01` / `ART-02` | Establishes complete two-hemisphere coverage: `RC-1`–`RC-12` + `DOC-01`/`PAR-01` govern **Evidence & Parity Coherence**, while `WP-1`–`WP-6` + `ART-03`/`PLN-01` govern **Forward Specification & Behavioral Soundness** | Step 6b closure review metrics record both `RC-1`–`RC-12` and `WP-1`–`WP-6` escape counts so recurring fault lines auto-promote into deterministic `FG-*` trigger rules |
| `agent-engram` Code-Graph Overlay + Offline Go AST Analyzer | Ensures `WP-4` caller-divergence bugs (`verify.go:1711` vs `skillrefs.go`) are caught both when Engram is online and when `ENGRAM_DEGRADED` occurs | Queries `map_code` / `impact_analysis` first when bound; falls back deterministically to Go `go/packages` AST call-site indexing with zero external daemon dependency |
