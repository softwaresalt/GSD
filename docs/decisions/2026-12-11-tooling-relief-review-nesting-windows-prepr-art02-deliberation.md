---
title: "Deliberation - Tooling Relief: Adversarial Review Depth-1 Guard, Windows Pre-PR Pipe/Git-Storm Hardening & Language-Agnostic ART-02 Reform"
description: "Architectural deliberation unifying stash entries F713D138, 33BAE33D, B8666AD6, and 35B6EE3A into one focused priority-1 combined-mode tooling-relief shipment ahead of 256-S"
doc_type: decision
source: "docs/decisions/2026-12-11-tooling-relief-review-nesting-windows-prepr-art02-deliberation.md"
date: "2026-12-11"
created_at: "2026-12-11T18:08:00Z"
status: "accepted"
source_stash_ids:
  - "F713D138"
  - "33BAE33D"
  - "B8666AD6"
  - "35B6EE3A"
workflow_pr_mode: "combined"
queue_position: 1
---

# Deliberation: Tooling Relief — Review Nesting Guard, Windows Pre-PR Pipe/Git-Storm Hardening & ART-02 Reform

## 1. Context & Problem Statement

Recent dark-factory runs on Windows (PR #128 / `255-S`) exposed four high-severity operational bottlenecks that directly impede Ship reliability and Stage decomposition quality before `256-S` executes:

1. **`F713D138` (bug, high) — Adversarial Review recursive self-nesting**: `templates/agents/adversarial-review.agent.md.tmpl` and `.github/agents/subagents/adversarial-review.agent.md` currently declare `subagent_depth: 2` with prose describing `"reviewer skill instances at hop 1, leaf persona subagents at hop 2"` and no explicit prohibition against spawning `Adversarial Review` from inside `Adversarial Review`. This enabled 3-layer recursive nesting and 7-hour stalls. Meanwhile `internal/verifyworkspace/verify.go` only scans top-level `.github/agents/*.agent.md` and does not enforce a depth-1 / anti-self-nesting guard on `.github/agents/subagents/adversarial-review.agent.md`.
2. **`33BAE33D` (bug, high) — Windows `workflow pre-pr` and `ops.ExecFixedArgv` pipe-inheritance hangs**:
   * `runWorkflowPrePR` (`internal/cli/workflow_cmd.go:824`) uses unbounded `context.Background()`, so `cmd.WaitDelay` never fires on a hung pre-PR child process.
   * `ops.ExecFixedArgv` (`internal/ops/exec.go`) uses plain `exec.CommandContext` without a Windows Job Object (`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`) or POSIX process-group (`Setpgid` + negative-PID `SIGKILL`) teardown, allowing leaked grandchildren holding inherited stdout/stderr pipes to deadlock `cmd.Run()`.
   * `workflowPrePRRunner` (`internal/cli/workflow_cmd.go:5761`) runs unbounded `go test ./...` package parallelism on Windows, amplifying handle contention, and several test helpers in `internal/cli`, `internal/deploy`, and `internal/gates` spawn child processes without `t.Cleanup` process-tree teardown.
3. **`B8666AD6` (bug, high) — Windows `workflow pre-pr --linux-ci` git-subprocess storm**: Although PR #128 introduced `workflowGitTreeSnapshot` for `computeCodeRelevantTreeDigest`, multiple pre-PR paths still spawn per-file Git subprocesses on Windows:
   * `validateWorkflowPrePRReusePrerequisites` calls `workflowWorkingTreePathMode` (`git ls-files -s -z -- <rel>` + `git ls-tree -z HEAD -- <rel>`) and `workflowWorkingTreeFrontmatterBlob` -> `workflowGitBlobAt` (`git ls-tree` + `git show`) per dirty/deleted path using `context.Background()`.
   * `workflowTaskOwnedPaths` and `workflowHistoricalShipmentManifestIDs` spawn per-item `git show` calls using `context.Background()`.
   * `internal/preprci/generic_gates.go` (`checkMarkdown` and `checkLineHygiene`) spawns per-file `git show HEAD:<rel>` and `git check-attr -z text eol -- <rel>` subprocesses in loops over all changed files.
4. **`35B6EE3A` (feature, high) — Language-agnostic ART-02 width-cap reform & Stage pre-harvest File Budget completeness**:
   * `internal/detectors/art/art02.go` currently counts every `## File Budget` line equally against `defaultMaxFilesPerTask = 3`, penalizing modular tasks that properly declare colocated test companions (`*_test.go`, `*.test.ts`, `test_*.py`, `*_test.rs`), `.gsd/harness-manifest.yaml` checksum refreshes, and installed `.github/` mirrors.
   * ART-02 does not yet flag budgeted primary source files whose existing colocated test file on disk is missing from the shipment/feature union File Budget.
   * `impl-plan` (`templates/skills/impl-plan/SKILL.md.tmpl` + `.github/skills/impl-plan/SKILL.md`) recommends `impact_analysis` generally, but does not mandate Engram `impact_analysis` on changed symbols plus a literal-surface grep across `templates/` and `.github/` when retiring or renaming CLI flags, gates, or readiness fields.

## 2. Decisions & Rationale

### D1: Single Focused Priority-1 Tooling-Relief Shipment Ahead of `256-S`

* **Decision**: Combine `F713D138`, `33BAE33D`, `B8666AD6`, and `35B6EE3A` into one focused `combined`-mode shipment on semantic branch `feat/tooling-relief-review-nesting-windows-prepr-art02` with `custom_fields.queue_position: 1`, leaving `256-S` untouched and `queued` with no cross-shipment dependency edge.
* **Rationale**: All four items remove acute pipeline failure modes (recursive review stalls, Windows pre-PR timeouts/hangs, and Stage File Budget friction) that would otherwise degrade `256-S` execution. Shipping them first immediately stabilizes `256-S` and all subsequent runs.

### D2: Bootstrap Flat-Leaf Plan Review Only (`F713D138` Guard)

* **Decision**: During Stage planning and review of this bootstrap shipment, dispatch **flat 1-hop leaf reviewer personas directly** (never `Adversarial Review`). Once `U1`, `U2`, and `U13` land:
  * `adversarial-review.agent.md(.tmpl)` enforces `subagent_depth: 1`, forbids recursive `Adversarial Review` spawning, stays within the `wave4_prompt_diet_and_surfaces_contract_test.go` 2,520-token ceiling, and aligns `install-harness/SKILL.md(.tmpl)` (line 1273) from depth 2 to depth 1.
  * `gsd verify-workspace` enforces `adversarial_review_depth_guard` (strict integer `subagent_depth == 1`, section-anchored anti-recursion prohibition in `## Subagent Depth` and `### Phase 2: Mandatory Parallel Dispatch`, fail-closed on non-`os.ErrNotExist` containment/read errors) plus frontmatter scanning of `.github/agents/subagents/*.agent.md`.

### D3: Platform-Hook Architecture for `ops.ExecFixedArgv` (Reusing Proven `internal/ops` Primitives)

* **Decision**: Introduce an internal platform hook `runFixedArgvCommand` and optional `Stdin io.Reader` in `internal/ops/exec.go` (mirroring `platformSupervisedRunner` in `internal/ops/verifyrunner*.go`, with allowlist/shell/shebang/working-dir validation and exit-code/error mapping single-sourced in `exec.go`):
  * On Windows (`internal/ops/exec_windows.go`, `//go:build windows`), mirror `internal/ops/verifyrunner_windows.go` deterministically: create a non-breakaway Job Object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` ONLY (strictly forbidding `DETACHED_PROCESS` and `CREATE_BREAKAWAY_FROM_JOB` per `2026-11-25` learning), start child `CREATE_SUSPENDED`, attach via `OpenProcess` + `AssignProcessToJobObject`, check `runCtx.Err() != nil` before calling `resumeSuspendedProcess`, close `procHandle` immediately after resume, reap via `cmd.Wait()` on every post-`Start` error path before `defer CloseHandle(job)`, cancel via `TerminateJobObject`, and run post-`Wait` `TerminateJobObject` + `JobObjectBasicAccountingInformation` quiescence loop (no uncancellable `WaitForSingleObject(..., INFINITE)` goroutine).
  * On Unix (`internal/ops/exec_unix.go`, `//go:build unix`), set `SysProcAttr{Setpgid: true}`, guard all negative-PID kills strictly with `pid > 1 && pid != os.Getpid() && pid != syscall.Getpgrp()`, map `syscall.ESRCH` inside `cmd.Cancel` to `os.ErrProcessDone`, and invoke post-`Wait` group kill only on non-clean exit, cancellation, overflow, or `exec.ErrWaitDelay` (avoiding PID-reuse TOCTOU; note POSIX process groups are best-effort for same-group descendants and do not claim Linux subreaper guarantees).
  * Keep default `exec.go` fallback so `U3` (Windows) and `U4` (Unix) each fit cleanly within the current `<= 3` ART-02 file budget and compile/pass on both Windows and Linux CI at every commit.

### D4: Bounded `workflow pre-pr` Timeouts, Windows `-p 2` Parallelism & Supervised OID-Only Batched Git Inspection

* **Decision**:
  * Add `--timeout` (default `20m`, strictly positive duration; shared `seen["--timeout"]` across `--timeout <dur>` and `--timeout=<dur>`) to `runWorkflowPrePR` (`internal/cli/workflow_cmd.go`), replacing `context.Background()` with `context.WithTimeout` and propagating `ctx` as the parent of every pre-PR Git helper and `workflowToolVersionFingerprint` (5s child timeout) so timeout cancellation and `cmd.WaitDelay` fire uniformly.
  * Keep `workflowPrePRRunner` returning the UNMODIFIED attested `argv` (preserving `CanonicalRunner` and `OSArchToolFingerprint` receipts). Inject Windows `-p 2` only at the effective execution-flag boundary (Windows host Go lane `HostFlags` before `-args`/package paths, honoring explicit Go flags and `GOFLAGS`, leaving the Linux guest unchanged).
  * Eliminate remaining `O(N)` per-file Git subprocess loops in `internal/cli/workflow_cmd.go` (lazy `HEAD` lookup on clean trees; chunked `git --no-optional-locks --literal-pathspecs ls-files -s -z` and `ls-tree -z`) AND `internal/preprci/generic_gates.go` (`gitLineAttributesBatch` keyed by `fields[i]` FIRST, rejecting leading-`-` `mergeBase`, filtering to markdown/managed-text paths before fetching blobs).
  * Route batched `git --no-optional-locks cat-file --batch` through `ops.ExecFixedArgv` (with `Stdin` added in `U3`) using ONLY verified 40-hex blob OIDs resolved from NUL-delimited `ls-tree -z` (skipping non-blobs like `160000` gitlinks / `120000` symlinks) in bounded chunks so per-blob AND aggregate memory remain bounded, newline path injection is impossible, and every batch inherits Windows Job Object / Unix `Setpgid` teardown, `WorkspaceRoot` containment, `gates.SanitizedGitEnv()`, and bounded stderr.

### D5: Language-Agnostic ART-02 "Passengers vs. Luggage", Verifiable Pairing & Pre-Harvest Completeness

* **Decision**:
  * Partition `## File Budget` entries (after extracting the backticked path token and normalizing/validating against `..`/absolute/UNC segments) into **passengers** (primary objective-driving files counted against `defaultMaxFilesPerTask = 3`) and **luggage** (supporting companions still explicitly required in `## File Budget` for full traceability) ONLY when a verifiable relationship to a passenger in the same task holds:
    1. Exact-stem colocated test companion paired with a primary source passenger in the same task, derived strictly from schema-valid `.gsd/workspace-profile.yaml` fields (`languages.primary`, `languages.secondary`) mapped to the built-in polyglot table (`*_test.go`, `*.test.{ts,tsx,js,jsx,mjs,cjs}`, `*.spec.{ts,tsx,js,jsx,mjs,cjs}`, `__tests__/*`, `test_*.py`, `*_test.py`, `*_test.rs`, `*Tests.cs`, `*Test.{cs,java,kt}`), falling back to universal built-in patterns ONLY on confirmed `os.ErrNotExist` (failing closed on symlink/reparse/`.gsd`-link/oversize/malformed-YAML errors; NO unschematized profile keys!).
    2. An installed `.github/` mirror paired with its corresponding `templates/` passenger in the same task (derived via canonical template->mirror mapping or `.gsd/harness-manifest.yaml` `template`/`path` entries).
    3. `.gsd/harness-manifest.yaml` when the task modifies at least one installed `.github/` mirror.
  * Unmatched test files or unmatched `.github/` files count as passengers (closing both the 0-passenger and 1-passenger + N-unrelated-files loopholes unless `batch-homogeneity:mechanical` with `complexity: trivial|low` is declared).
  * **Pre-harvest colocated-test completeness check**: Extract a reusable `ValidateART02BudgetCompleteness` helper usable both pre-harvest and inside `DetectART02`. Resolve each task's shipment union File Budget across BOTH `.backlogit/queue/` and `.backlogit/archive/` (capturing `status: done` archive-resident sibling tasks per `2026-10-16`/`2026-10-25` learnings; falling back to `parent_id` feature siblings across `queue/` + `archive/` when no open shipment contains the task). Probe exact-stem colocated test existence on disk via segment-by-segment `os.OpenRoot` `Lstat` + `backlogroot.IsSymlinkOrReparsePoint` (regular non-symlink/non-reparse file only — never `os.Stat` on an `EvalSymlinks`-dereferenced path). Apply **enforce-on-new-only** (`created_at >= 2026-12-11T00:00:00Z` or absent `created_at`, or explicit `enforce_companion_completeness: true` metadata) so pre-existing untouched `256-S` (`249.001-T`, created `2026-12-05`) incurs zero false positives on live full-queue `gsd gate pre-review --base main`.
  * **Stage & Harvest Skill Coherence (`U11`, `U12`)**: Update `impl-plan/SKILL.md(.tmpl)` (mandatory Engram `impact_analysis` with empty-result grep corroboration + literal-surface grep across `templates/` & `.github/` + ART-02 passengers/luggage) AND update `harvest/SKILL.md(.tmpl)` Phase 3 shaping rule 1 so Stage's harvest skill stays strictly aligned with ART-02 passengers/luggage and pre-harvest completeness.
  * **No schema version bump required**: `.gsd/workspace-profile.yaml` stays 100% compatible with published schema versions `1.0.0`/`1.1.0`/`1.2.0` without adding unschematized keys.

### D6: Bootstrap ART-02 Compliance for This Shipment's Own Tasks

* **Decision**: Because `35B6EE3A` is being implemented *inside* this shipment, every task in this shipment (`U1`–`U13`) is decomposed to `<= 3` total files in `## File Budget` (including colocated test files and `.gsd/harness-manifest.yaml`), guaranteeing 0 findings under the **existing** `ART-02` gate today.

## 3. Relevant Compound Learnings Carried Forward

* `docs/compound/2026-11-25-windows-detached-cascade-close-console-handle-lineage-timeout.md` — avoid `DETACHED_PROCESS` consoleless Git ancestry timeouts on Windows; keep attached process lineage with Job Object termination.
* `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` — keep fixed-argv execution shell-free, validate working directories and containment fail-closed.
* `docs/compound/2026-10-05-windows-realpath-containment-short-names-and-case-sensitive-dirs.md` — use `ops.ResolveContainedPath` for all workspace-relative disk checks (including ART-02 companion test existence checks).
* `docs/compound/2026-08-15-checksum-drift-fix-correctly-surfaces-preexisting-self-hosted-customization.md` — every task updating an installed `.github/` mirror MUST refresh `.gsd/harness-manifest.yaml` in the same task commit.
* `docs/compound/2026-08-08-schema-mirror-mutated-in-place-without-version-bump.md` — never mutate published JSON schemas in place without a deliberate version bump; keep ART-02 workspace-profile reading backward-compatible with `1.0.0`/`1.1.0`/`1.2.0`.
* `docs/compound/2026-10-25-template-tool-scope-and-gate-omission-authoring.md` — keep template and installed `.github/` mirrors byte-coherent and within token-diet ceilings (`adversarial-review.agent.md <= 2520` tokens).
