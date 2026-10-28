---
title: "PR #35–#44 Copilot Review Remediation and Gate Hardening Plan"
description: "Remediate all unresolved Copilot inline review threads and previously-missed/body findings across PRs #35 through #44, and close the 5 root-cause enforcement holes in gsd gate copilot-review"
doc_type: plan
date: 2026-10-28
plan_id: "pr35-44-copilot-review-remediation"
revision: 4
status: "reviewed"
feature_id: "215-F"
shipment_id: "222-S"
review_manifest: "docs/reviews/2026-10-28-pr35-44-copilot-review-remediation-plan-review.md"
source_history:
  - "created revision 1 from post-merge audit of PRs #35..#44 and internal/gates/copilot_review.go root-cause analysis"
  - "review attempt 1: PASS (plan revision 1) -> docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-01.md"
  - "revised to revision 2 addressing PR #45 Copilot review 5688201548 (threads PRRT_kwDOVWDC_s6xRzZO, PRRT_kwDOVWDC_s6xRzZq, PRRT_kwDOVWDC_s6xRzaX, PRRT_kwDOVWDC_s6xRzbE, PRRT_kwDOVWDC_s6xRzbn)"
  - "review attempt 2: PASS (plan revision 2) -> docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-02.md"
  - "revised to revision 3 addressing PR #45 Copilot round-2 review 5688460288 (threads PRRT_kwDOVWDC_s6xSQ25, PRRT_kwDOVWDC_s6xSQ2P, PRRT_kwDOVWDC_s6xSQ3f, PRRT_kwDOVWDC_s6xSQ33)"
  - "review attempt 3: PASS (plan revision 3) -> docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-03.md"
  - "revised to revision 4 addressing PR #45 Copilot round-3 review 5688687917 (threads PRRT_kwDOVWDC_s6xSsaZ, PRRT_kwDOVWDC_s6xSsa9)"
  - "review attempt 4: PASS (plan revision 4) -> docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-04.md"
---

# Implementation Plan: PR #35–#44 Copilot Review Remediation and Gate Hardening (`222-S` / `215-F`)

## Problem Frame

An end-to-end audit of PRs **#35 through #44** (`221-S`, `185-S`, `186-S`, `178-S`, `180-S` and their corresponding post-merge closure PRs) identified two classes of defects:

1. **Unresolved Copilot inline review threads and unaddressed review-body ("previously missed" / `<details>`) findings across PRs #35–#44**:
   - **PR #35 (`221-S` feature PR)**: Review `5679433502` body finding on `internal/ops/types.go:57` (`ValidateResult` does not verify JSON serializability of `OperationResult.Data`, allowing `math.NaN()`, `+Inf`, channels, or functions to bypass `HANDLER_ERROR` classification).
   - **PR #36 (`221-S` closure PR)**: Inline thread `PRRT_kwDOVWDC_s6xJlki` and review `5683695512` body findings 1–3 (`git revert a0674c3` missing `-m 1` for merge commit; `046-DL` described as `retained_description_mention` when `discoverLinkedDeliberations` never discovered it; stash `AD3ED956` / `D5BEB6E2` remediation notes).
   - **PR #37 (`185-S` feature PR)**: Three unresolved inline threads from round-2 review `5684703000`:
     - `PRRT_kwDOVWDC_s6xKSrE` (`internal/ops/containment.go:114`): Windows drive-less rooted paths (`\Windows\win.ini`, `/Windows/win.ini`) have `!filepath.IsAbs(candidate)` and resolve relative to `realRoot` inside `ResolveContainedPath`, whereas OS open calls resolve them against the current drive root.
     - `PRRT_kwDOVWDC_s6xKSsQ` (`internal/ops/exec.go:76`): Allowlisted extensionless scripts starting with `#!` (shebang) launch an interpreter via kernel shebang handling despite the shell denylist.
     - `PRRT_kwDOVWDC_s6xKStU` (`internal/ops/boundedreader.go:130`): `ReadBoundedJSON` / `ParseBoundedJSON` decoding into `any` silently overwrites duplicate object keys and replaces unpaired UTF-16 surrogate escapes (`\uD800`–`\uDFFF`) with `U+FFFD`, collapsing distinct keys.
   - **PR #39 (`186-S` feature PR)**: Two unresolved inline threads and three review-body findings from round-2 review `5685412601`:
     - `PRRT_kwDOVWDC_s6xMm_K` (`internal/ops/reviewrecord.go:309`): `RecordReviewResult` appends to an existing manifest on disk without verifying that the existing manifest's normalized `plan_id` and `plan_path` match the target plan being recorded.
     - `PRRT_kwDOVWDC_s6xMnAH` (`internal/ops/reviewvalidate.go:85`): `ValidateCanonicalReviewManifest` / `EvaluateHarvestAdmission` does not reject duplicate `attempt` numbers in `attempts` roster entries before selecting a verdict.
     - Review `5685412601` Body Finding 1 (`internal/ops/reviewconsumers.go:64`): `DiscoverReviewVerdictConsumers` (`readBounded`) calls `os.Stat` / `os.ReadFile` on `filepath.Join(root, ...)` without `ResolveContainedPath(root, rel)`, following tracked symlinks that escape the workspace root.
     - Review `5685412601` Body Finding 2 (`internal/ops/reviewrecord.go:163`): `RecordReviewResult` does not call `os.MkdirAll(filepath.Dir(p.artifactAbs), 0o755)` before `AtomicWriteFile(p.artifactAbs, ...)`, failing when `docs/reviews/review-history/` does not yet exist.
     - Review `5685412601` Body Finding 3 (`templates/skills/impl-plan/SKILL.md.tmpl`, `.github/skills/impl-plan/SKILL.md`, `templates/skills/plan-review/SKILL.md.tmpl`, `.github/skills/plan-review/SKILL.md`): `impl-plan` and `plan-review` do not require a numeric integer `revision` in plan YAML frontmatter (`revision: 1` at creation, incremented on substantive edits before re-review).
   - **PR #40 (`186-S` closure PR)**: `docs/closure/186-S-180-F-post-merge-closure.md` must record the 5 findings from PR #39's later review `5685412601` and their remediations in `222-S`, labeling the pre-merge P-018 PASS as historical prior to `5685412601`.
   - **PR #41 (`178-S` feature PR)**: One unresolved inline thread and two review-body findings from round-2 review `5686144839`:
     - `PRRT_kwDOVWDC_s6xN_NL` (`internal/gates/force_audit.go:24`): `AppendForceAudit` joins `.gsd/gates/pipeline-topology-force.jsonl` without `ops.ResolveContainedPath`, following symlinks in `.gsd`, `.gsd/gates`, or the file itself.
     - Review `5686144839` Body Findings 1 & 2 (`internal/cli/cli.go:864` & `internal/gitops/ensure.go:95-96`): `git rev-parse --abbrev-ref HEAD` returns `heads/<branch>` when a tag and branch share a name, and `strings.TrimSpace` strips legal non-ASCII whitespace characters (such as `U+00A0`) from branch names.
   - **PR #42 (`178-S` closure PR)**: `docs/closure/178-S-170-F-post-merge-closure.md` must record the 3 findings from PR #41's later review `5686144839` and their remediations in `222-S`.
   - **PR #43 (`180-S` feature PR)**: One unresolved inline thread and one review-body finding from review `5687267699` (submitted 7 minutes after merge):
     - `PRRT_kwDOVWDC_s6xP74M` (`internal/checkpoint/scan.go:105`): `Scan` only walks `<backlog>/checkpoints` and ignores the sibling `<backlog>/archive/checkpoints` directory created by `backlogit checkpoint cleanup`.
     - Review `5687267699` Body Finding 1 (`templates/agents/_stage.agent.md.tmpl`, `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_stage.agent.md`, `.github/agents/_ship.agent.md`): Startup Recovery Protocol Step 2 inspects every `backlogit checkpoint list` summary for missing required fields without first reconciling against `gsd checkpoint scan --json`'s `legacy` (`CHECKPOINT_LEGACY_HINTLESS_RESOLVED`) exemptions, causing report-only legacy records to halt startup in Step 2.
   - **PR #44 (`180-S` closure PR)**: `docs/closure/180-S-172-F-post-merge-closure.md`, `docs/memory/compacted/2026-10-28-180-s-checkpoint-producer-compacted.md`, and `docs/archive/memory/2026-10-28-180-s-ship-closure.md` must record that PR #43 merged at `17:46:11Z` before review `5687267699` (`17:53:10Z`) completed for `17bb196`, and record the remediations in `222-S`.

2. **Root-cause holes in `gsd gate copilot-review` (`internal/gates/copilot_review.go` & `internal/cli/cli.go`)**:
   - **Hole 1 (No `headRefOid` or `reviewRequests` check)**: `EvaluateReviewPayload` only checked `len(copilotReviews) > 0`. Once Round 1 completed on an earlier commit, pushing a fix commit left Round 2 pending in `reviewRequests` while `gsd gate copilot-review` immediately returned `PASS` based on Round 1's resolved threads.
   - **Hole 2 (`--enforcement auto` bypassed engagement)**: `runGateCopilotReview` passed `enforcement == "required"` as `requireCopilotReview`, so default `--enforcement auto` never required review completion even when Copilot was requested or had already reviewed the PR.
   - **Hole 3 (Low-severity keyword downgrade on inline threads)**: `ClassifyFinding` set `isBlocking = BlockingSeverities[severity] && !isResolved`, so any unresolved Copilot inline thread containing words like `minor`, `optional`, or `formatting` was classified `SeverityLow` (`IsBlocking = false`) and allowed to pass unresolved.
   - **Hole 4 (Unparsed HTML `<details>` body findings & unverified disposition)**: `ParseStructuredBodyFindings` only matched markdown `[severity]` bullets, completely missing Copilot's HTML `<details>` blocks under `<summary><strong>N previously missed issue(s)</strong></summary>` and `### Suppressed comments (N)`, and did not verify `Copilot-Review-Body-Disposition: <review databaseId>` in PR issue comments from `OWNER`/`MEMBER`/`COLLABORATOR`.
   - **Hole 5 (`--max-wait` flag discarded)**: `runGateCopilotReview` accepted `--max-wait <seconds>` and threw the value away instead of polling while status is `WAITING_FOR_REVIEW`.

## Requirements Trace

| Requirement | Source | Target Unit |
|---|---|---|
| R1. `ValidateResult` verifies `json.Marshal(res)` succeeds so non-serializable values (`NaN`, `Inf`, channels, funcs) fail closed as `HANDLER_ERROR` | PR #35 Review `5679433502` (`internal/ops/types.go:57`) | Unit 1 (`215.001-T`) |
| R2. `CheckContainedPath` and `ResolveContainedPath` reject drive-less rooted paths starting with `/` or `\` when `!filepath.IsAbs(candidate)` | PR #37 Thread `PRRT_kwDOVWDC_s6xKSrE` (`internal/ops/containment.go:114`) | Unit 1 (`215.001-T`) |
| R3. `ExecFixedArgv` inspects the resolved executable file (when it exists on disk) and rejects files starting with `#!` (`ErrExecShellForbidden`) | PR #37 Thread `PRRT_kwDOVWDC_s6xKSsQ` (`internal/ops/exec.go:76`) | Unit 1 (`215.001-T`) |
| R4. `ParseBoundedJSON` / `ReadBoundedJSON` rejects unpaired UTF-16 surrogate escapes (`\uD800`–`\uDFFF`) and duplicate object keys at every object depth with `QuarantineMalformed` and raw bytes preserved | PR #37 Thread `PRRT_kwDOVWDC_s6xKStU` (`internal/ops/boundedreader.go:130`) | Unit 1 (`215.001-T`) |
| R5. `RecordReviewResult` verifies existing manifest's normalized `plan_id` and `plan_path` match the target plan before appending; update foreign-plan test fixture in `reviewrecord_test.go` | PR #39 Thread `PRRT_kwDOVWDC_s6xMm_K` (`internal/ops/reviewrecord.go:309`) | Unit 2 (`215.002-T`) |
| R6. `ValidateCanonicalReviewManifest` / `EvaluateHarvestAdmission` rejects duplicate `attempt` numbers in `attempts` roster entries | PR #39 Thread `PRRT_kwDOVWDC_s6xMnAH` (`internal/ops/reviewvalidate.go:85`) | Unit 2 (`215.002-T`) |
| R7. `DiscoverReviewVerdictConsumers` resolves candidate paths via `ResolveContainedPath(root, rel)` before `os.Stat` / `os.ReadFile` and propagates containment errors | PR #39 Review `5685412601` Body Finding 1 (`internal/ops/reviewconsumers.go:64`) | Unit 2 (`215.002-T`) |
| R8. `RecordReviewResult` creates parent directory `os.MkdirAll(filepath.Dir(p.artifactAbs), 0o755)` (after containment check) before `AtomicWriteFile` writes the artifact | PR #39 Review `5685412601` Body Finding 2 (`internal/ops/reviewrecord.go:163`) | Unit 2 (`215.002-T`) |
| R9. `AppendForceAudit` resolves `.gsd/gates/pipeline-topology-force.jsonl` via `ops.ResolveContainedPath(workspace, ForceAuditRelPath)`, verifies the lexical leaf `filepath.Join(resolvedDir, filepath.Base(ForceAuditRelPath))` is not a symlink/reparse point (`os.Lstat` / `backlogroot.IsSymlinkOrReparsePoint`, `path == lexicalPath`) before `os.MkdirAll` / `os.OpenFile`, and fails closed on containment or symlink error | PR #41 Thread `PRRT_kwDOVWDC_s6xN_NL` & PR #45 Thread `PRRT_kwDOVWDC_s6xSsaZ` (`internal/gates/force_audit.go:24`) | Unit 3 (`215.003-T`) |
| R10. `currentGitBranch` (`internal/cli/cli.go`) and `EnsureBranch` (`internal/gitops/ensure.go`) use `git branch --show-current` (with `git symbolic-ref -q HEAD` fallback in `cli.go` to return `"HEAD"` only when detached) and strip only trailing `\r\n` (`strings.TrimRight(..., "\r\n")`) | PR #41 Review `5686144839` Body Findings 1 & 2 (`internal/cli/cli.go:864`, `internal/gitops/ensure.go:95-96`) | Unit 3 (`215.003-T`) |
| R11. `checkpoint.Scan` enumerates both `<backlog>/checkpoints` and `<backlog>/archive/checkpoints` (when present; failing closed if `<backlog>/archive` or `<backlog>/archive/checkpoints` is a symlink/reparse point or non-directory), using disjoint store-rooted identifiers (`checkpoints/<rel>` vs `archive/checkpoints/<rel>`) and migrating `corpus_audit_test.go`, `scan_test.go`, and `internal/cli/checkpoint_scan_test.go` | PR #43 Thread `PRRT_kwDOVWDC_s6xP74M` & PR #45 Threads `PRRT_kwDOVWDC_s6xSQ25`, `PRRT_kwDOVWDC_s6xSsa9` (`internal/checkpoint/scan.go:105`) | Unit 3 (`215.003-T`) |
| R12. `gsd gate copilot-review` closes all 5 enforcement holes (`headRefOid` + `reviewRequests` check with GraphQL cursor pagination to exhaustion and REST exhaustive page-loop pagination + fail-closed `VERIFY_FAILED` when REST encounters Copilot inline comments whose thread-resolution state is GraphQL-only, `auto` engagement detection, all unresolved Copilot inline threads blocking, HTML `<details>` + `### Suppressed comments` body parsing with `Copilot-Review-Body-Disposition: <review databaseId>` verification from `OWNER`/`MEMBER`/`COLLABORATOR`, and `--max-wait` polling in `runGateCopilotReview`) | PR #35–#44 root-cause analysis & PR #45 Threads `PRRT_kwDOVWDC_s6xRzZO`, `PRRT_kwDOVWDC_s6xRzZq`, `PRRT_kwDOVWDC_s6xSQ2P`, `PRRT_kwDOVWDC_s6xSQ3f` (`internal/gates/copilot_review.go`, `internal/cli/cli.go`) | Unit 4 (`215.004-T`) |
| R13. `impl-plan` and `plan-review` templates + installed mirrors require integer `revision` in plan YAML frontmatter (`revision: 1` at initial creation, incremented on substantive plan edits before re-review), without adding `ReviewVerdictMarkers` to `impl-plan` | PR #39 Review `5685412601` Body Finding 3 | Unit 5 (`215.005-T`) |
| R14. `_stage` and `_ship` agent templates + installed mirrors reconcile `backlogit checkpoint list` `filename` against `checkpoints/<filename>` and `archive/checkpoints/<filename>` in `gsd checkpoint scan --json`'s `legacy.files` (`CHECKPOINT_LEGACY_HINTLESS_RESOLVED`) bucket before Step 2's missing-field check, exempting all historically permitted omissions (`schema_version`, `resume_hint`, `agent`, `session_id`, `phase`); refresh `.gsd/harness-manifest.yaml` checksums for all 4 installed files | PR #43 Review `5687267699` Body Finding 1 & PR #45 Threads `PRRT_kwDOVWDC_s6xRzaX`, `PRRT_kwDOVWDC_s6xSQ25` | Unit 5 (`215.005-T`) |
| R15. Stage edits stash entries `AD3ED956` and `D5BEB6E2` before Ship handoff (per P-010); Unit 6 updates closure artifacts, reconcile report, and memory files for PRs #36, #40, #42, #44, verifies the Stage-authored stash state, and replies/resolves/dispositions all open PR #35–#44 threads and body findings on GitHub using verified review `databaseId`s | PR #36, #40, #42, #44 findings & PR #45 Threads `PRRT_kwDOVWDC_s6xRzbE`, `PRRT_kwDOVWDC_s6xSQ33` | Stage (stash edits) + Unit 6 (`215.006-T`) |

## Implementation Units

### Unit 1 (`215.001-T`): `internal/ops` Core Primitives & Types Remediations (PR #35 + PR #37)

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first` (harness-architect RED tests before implementation)
* **Files Affected**:
  * `internal/ops/types.go`
  * `internal/ops/types_test.go`
  * `internal/ops/containment.go`
  * `internal/ops/containment_test.go`
  * `internal/ops/exec.go`
  * `internal/ops/exec_test.go`
  * `internal/ops/boundedreader.go`
  * `internal/ops/boundedreader_test.go`
* **Changes Required**:
  1. **`internal/ops/types.go` (`ValidateResult`)**: After verifying `strings.TrimSpace(res.Outcome) != ""`, call `if _, err := json.Marshal(res); err != nil { return fmt.Errorf("operation result is not JSON-serializable: %w", err) }`. This ensures `math.NaN()`, `math.Inf(1)`, channels, or funcs in `res.Data` fail `ValidateResult` and route through `HANDLER_ERROR` in both CLI and MCP transports.
  2. **`internal/ops/containment.go` (`ResolveContainedPath` / `CheckContainedPath`)**: Reject drive-less rooted candidate paths starting with `/` or `\` when `!filepath.IsAbs(candidate)` (or in `isWindowsNonLocalOrAmbiguous` / cross-platform check before `walkResolve`: if `strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, `\`)` when `!filepath.IsAbs(candidate)`), returning `fmt.Errorf("%w: %q", ErrPathEscape, candidate)`. On Windows, `\Windows\win.ini` and `/Windows/win.ini` have `filepath.IsAbs == false` and `filepath.VolumeName == ""`, so rejecting them prevents `ResolveContainedPath` from joining them under `realRoot` while `os.Open(candidate)` resolves them at the drive root.
  3. **`internal/ops/exec.go` (`ExecFixedArgv`)**: Resolve the executable path on disk before running (via `exec.LookPath(exe)` or resolving relative to `spec.Dir` when `exe` contains a path separator) and, when the resolved path exists as a regular file on disk, read its first 2 bytes; if they equal `#!` (`0x23, 0x21`), reject with `fmt.Errorf("%w: shebang script %q", ErrExecShellForbidden, exe)` before starting the process. Also check `isShell` and `.bat`/`.cmd` suffix on both `exe` and the `LookPath`-resolved path.
  4. **`internal/ops/boundedreader.go` (`ParseBoundedJSON` / `ReadBoundedJSON`)**: Before accepting the JSON payload in `ParseBoundedJSON`, scan the raw JSON string tokens/structures to:
     - Reject unpaired UTF-16 surrogate escapes (`\uD800`–`\uDFFF` where a high surrogate `\uD800`–`\uDBFF` is not immediately followed by a low surrogate `\uDC00`–`\uDFFF`, or a lone low surrogate `\uDC00`–`\uDFFF` appears) with `QuarantineMalformed` (`"unpaired UTF-16 surrogate escape in JSON string"`), preserving `data` in `QuarantineRecord.Raw`.
     - Walk the token stream with `json.NewDecoder` to detect duplicate object keys at every object depth (after escape unquoting) and reject with `QuarantineMalformed` (`fmt.Sprintf("duplicate object key %q", key)`), preserving `data` in `QuarantineRecord.Raw`.
* **Verification**:
  * Unit tests in `internal/ops/types_test.go`, `containment_test.go`, `exec_test.go`, and `boundedreader_test.go` covering `NaN`/`Inf`/func in `ValidateResult`, `\Windows\win.ini` and `/Windows/win.ini` in `CheckContainedPath` and `ResolveContainedPath`, extensionless `#!` shebang script rejection in `ExecFixedArgv`, and unpaired UTF-16 surrogate escapes + nested duplicate keys in `ReadBoundedJSON` / `ParseBoundedJSON`.

### Unit 2 (`215.002-T`): `internal/ops` Review-Authority Remediations (PR #39)

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/ops/reviewrecord.go`
  * `internal/ops/reviewrecord_test.go`
  * `internal/ops/reviewvalidate.go`
  * `internal/ops/reviewvalidate_test.go`
  * `internal/ops/reviewconsumers.go`
  * `internal/ops/reviewconsumers_test.go`
* **Changes Required**:
  1. **`internal/ops/reviewrecord.go` (`prepareRecording` & `recordReviewResult`)**:
     - Derive effective `targetPlanID := planID` (falling back to `planIDFromPath(planRel)` when frontmatter `plan_id` is empty). When ` !existing.Absent`, verify that `existing.Manifest.PlanID == targetPlanID` and, when `existing.Manifest.PlanPath != ""`, `cleanPlanPath(existing.Manifest.PlanPath) == cleanPlanPath(planRel)`. If either mismatches, fail closed with `fmt.Errorf("%w: existing manifest belongs to plan %q (%q), not %q (%q)", ErrManifestNotRecordable, existing.Manifest.PlanID, existing.Manifest.PlanPath, targetPlanID, planRel)`.
     - In `recordReviewResult`, before `AtomicWriteFile(p.artifactAbs, p.artifactBody, 0o644)` (and after `containedRel` has already verified `p.artifactAbs` is contained inside `realRoot`), call `if err := os.MkdirAll(filepath.Dir(p.artifactAbs), 0o755); err != nil { return rollback(fmt.Errorf("record review: mkdir artifact dir: %w", err)) }` so recording the first attempt succeeds when `docs/reviews/review-history/` does not yet exist.
  2. **`internal/ops/reviewrecord_test.go`**:
     - Update `newRecorderWorkspace` / `TestRecordReviewResult_SecondAttemptAppendsAndPreservesExtras` / `TestRecordReviewResult_FailureInjectionRollsBackEveryStep` so the existing manifest fixture used for valid second-attempt append tests has `plan_id: "demo"` and `plan_path: "docs/plans/demo-plan.md"` matching `recPlanRel`, and add a dedicated negative test asserting that appending to a manifest with a foreign `plan_id` or `plan_path` fails closed with `ErrManifestNotRecordable`.
     - Add a test verifying `RecordReviewResult` succeeds when `docs/reviews/review-history` does not exist prior to the call.
  3. **`internal/ops/reviewvalidate.go` (`validateRosterEntry`)**:
     - Track seen attempt numbers (`seen := map[int]bool{}`) across `m.Attempts`. If `seen[n]` is already true for any non-negative integer `attempt` `n`, fail closed with `bad("roster has duplicate entry for attempt %d", n)` before selecting or validating the `latest_attempt` entry.
  4. **`internal/ops/reviewconsumers.go` (`DiscoverReviewVerdictConsumers`)**:
     - For each candidate `rel`, resolve `abs, err := ResolveContainedPath(root, rel)` before calling `readBounded(abs)` (or inside `readBounded(root, rel)`). If `ResolveContainedPath` returns an error (such as `ErrPathEscape` for a tracked symlink pointing outside `root`), propagate the error (`return nil, fmt.Errorf("discover consumers: %s: %w", rel, err)`) rather than following the symlink.
* **Verification**:
  * Unit tests in `internal/ops/reviewrecord_test.go`, `reviewvalidate_test.go`, and `reviewconsumers_test.go` covering foreign-plan manifest append rejection, missing `docs/reviews/review-history/` auto-creation, duplicate `attempt` number rejection in `ValidateCanonicalReviewManifest` and `EvaluateHarvestAdmission`, and tracked escaping-symlink rejection in `DiscoverReviewVerdictConsumers`.

### Unit 3 (`215.003-T`): Branch Resolution, Force-Audit Containment & Checkpoint Scanner Remediations (PR #41 + PR #43)

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/gates/force_audit.go`
  * `internal/gates/branch_review_test.go`
  * `internal/cli/cli.go`
  * `internal/cli/checkpoint_scan_test.go`
  * `internal/gitops/ensure.go`
  * `internal/gitops/ensure_test.go`
  * `internal/checkpoint/scan.go`
  * `internal/checkpoint/scan_test.go`
  * `internal/checkpoint/corpus_audit_test.go`
* **Changes Required**:
  1. **`internal/gates/force_audit.go` (`AppendForceAudit`)**:
     - Resolve the audit log destination via `path, err := ops.ResolveContainedPath(workspace, ForceAuditRelPath)` and also resolve its parent directory `dir, err := ops.ResolveContainedPath(workspace, filepath.ToSlash(filepath.Dir(filepath.FromSlash(ForceAuditRelPath))))` before calling `os.MkdirAll(dir, 0o755)`. Because `ops.ResolveContainedPath` returns the symlink-resolved target path, calling `os.Lstat(path)` alone would not detect an audit-file symlink pointing to another regular file inside `workspace`; therefore, construct the lexical leaf `lexicalPath := filepath.Join(dir, filepath.Base(ForceAuditRelPath))`, require `path == lexicalPath`, and inspect `lexicalPath` with `os.Lstat` and `backlogroot.IsSymlinkOrReparsePoint(lexicalPath)` before `os.OpenFile` (if the file already exists and is a symlink/reparse point or non-regular file, reject it fail-closed). If containment or the lexical leaf check fails (e.g., `.gsd`, `.gsd/gates`, or the audit file is a symlink escaping `workspace` or targeting another file inside `workspace`), return an error so the caller (`runGatePipelineTopology`) leaves the gate `BLOCK` in place.
  2. **`internal/cli/cli.go` (`currentGitBranch`) & `internal/gitops/ensure.go` (`EnsureBranch`)**:
     - In `internal/gitops/ensure.go`, replace `runGit(ctx, workspace, "rev-parse", "--abbrev-ref", "HEAD")` and `strings.TrimSpace` with `runGit(ctx, workspace, "branch", "--show-current")` and `strings.TrimRight(string(head.Stdout), "\r\n")`. This returns the exact branch name even when a tag shares the branch name (where `rev-parse --abbrev-ref HEAD` returns `heads/<name>`) and preserves legal non-ASCII branch characters such as `U+00A0`. Also use `strings.TrimRight(string(top.Stdout), "\r\n")` in `workspaceIsRepoTop`.
     - In `internal/cli/cli.go` (`currentGitBranch`), run `git branch --show-current` first and strip only `\r\n` (`strings.TrimRight(string(res.Stdout), "\r\n")`). When it exits 0 with a non-empty name, return that name. When it exits 0 with an empty string, distinguish detached `HEAD` from an unborn/broken repo by running `git symbolic-ref -q HEAD` (must exit non-zero when detached) and `git rev-parse --verify -q HEAD` (must exit 0 when `HEAD` points to a commit; if both hold, return `"HEAD"`, otherwise return `""`).
  3. **`internal/checkpoint/scan.go` (`Scan`), `internal/checkpoint/scan_test.go`, `internal/checkpoint/corpus_audit_test.go`, & `internal/cli/checkpoint_scan_test.go` (PR #43 Thread `PRRT_kwDOVWDC_s6xP74M` & PR #45 Threads `PRRT_kwDOVWDC_s6xSQ25`, `PRRT_kwDOVWDC_s6xSsa9`)**:
     - Enumerate both `<backlog>/checkpoints` and `<backlog>/archive/checkpoints`.
     - Extract a helper `scanStoreDir(dir, prefix string)` that validates `dir` with `os.Lstat(dir)` and `backlogroot.IsSymlinkOrReparsePoint(dir)` (if `errors.Is(serr, fs.ErrNotExist)`, return empty entries and `nil`; if `serr != nil`, symlink/reparse point, or `!st.IsDir()`, fail closed with an error). Also check `<backlog>/archive` with `os.Lstat` + `backlogroot.IsSymlinkOrReparsePoint` when `<backlog>/archive` exists so a symlinked `archive` parent directory fails closed!
     - Use **disjoint store-rooted identifiers** relative to `<backlog>/` across all scan report fields (`Records[].File`, `Valid.Files`, `Legacy.Files`, `Blocking.Files`): prefix `<backlog>/checkpoints` entries with `"checkpoints/" + rel` and `<backlog>/archive/checkpoints` entries with `"archive/checkpoints/" + rel`. Because their first path segments (`"checkpoints"` vs `"archive"`) are disjoint, `<backlog>/checkpoints/archive/checkpoints/old.json` (`"checkpoints/archive/checkpoints/old.json"`) and `<backlog>/archive/checkpoints/old.json` (`"archive/checkpoints/old.json"`) can never collide at any nesting depth.
     - Migrate `internal/checkpoint/corpus_audit_test.go` (joining `filepath.Join(repoRoot, ".backlogit", filepath.FromSlash(f))` instead of `filepath.Join(repoRoot, ".backlogit", "checkpoints", filepath.FromSlash(f))`), `internal/checkpoint/scan_test.go`, and `internal/cli/checkpoint_scan_test.go` (updating `Legacy.Files[0]` expectation from `"b.json"` to `"checkpoints/b.json"`) to the disjoint store-rooted identifiers.
* **Verification**:
  * Unit tests in `internal/gates/branch_review_test.go` (both escaping symlink `.gsd/gates` and contained-target audit-file symlink rejected by `AppendForceAudit`), `internal/gitops/ensure_test.go` (branch/tag name collision and `U+00A0` branch name handling), and `internal/checkpoint/scan_test.go` + `internal/checkpoint/corpus_audit_test.go` + `internal/cli/checkpoint_scan_test.go` (`<backlog>/archive/checkpoints` records classified into valid/legacy/blocking buckets, collision regression test with both `<backlog>/checkpoints/archive/checkpoints/old.json` and `<backlog>/archive/checkpoints/old.json` present, and symlinked `<backlog>/archive/checkpoints` or `<backlog>/archive` failing closed).

### Unit 4 (`215.004-T`): Harden `gsd gate copilot-review` Against Pending Re-Reviews and Undispositioned Body Findings (`internal/gates/copilot_review.go` & `internal/cli/cli.go`)

* **Harness Surface**: `harness-surface:harness-architect`
* **Size / Complexity**: `M` / `medium`
* **Execution Posture**: `test-first`
* **Files Affected**:
  * `internal/gates/copilot_review.go`
  * `internal/gates/gates_test.go`
  * `internal/cli/cli.go`
  * `internal/cli/cli_test.go`
* **Changes Required**:
  1. **GraphQL Query, Cursor Pagination to Exhaustion & Parser (`BuildGraphQLReviewThreadsQuery`, `ParseGraphQLReviewThreadsResponse`, `RunGhGraphQLReviewCheck`)**:
     - Fetch `headRefOid`, `reviewRequests(first: 100) { pageInfo { hasNextPage endCursor } nodes { requestedReviewer { __typename ... on Bot { login } ... on User { login } } } }`, `reviews(first: 100, after: $reviewsCursor) { pageInfo { hasNextPage endCursor } nodes { id databaseId state body submittedAt commit { oid } author { login } } }`, `reviewThreads(first: 100, after: $threadsCursor) { pageInfo { hasNextPage endCursor } nodes { id isResolved isOutdated path line comments(first: 100) { pageInfo { hasNextPage endCursor } nodes { id body path line author { login } } } } }`, and PR issue `comments(first: 100, after: $commentsCursor) { pageInfo { hasNextPage endCursor } nodes { databaseId body authorAssociation author { login } } }`.
     - In `RunGhGraphQLReviewCheck`, paginate `reviews`, `reviewThreads` (including per-thread `comments` when `comments.pageInfo.hasNextPage` is true), `reviewRequests` (if `hasNextPage` is true), and PR issue `comments` to exhaustion using `pageInfo { hasNextPage endCursor }`. If any page fetch fails, returns invalid JSON, or cannot complete pagination (e.g., `hasNextPage: true` with an empty `endCursor`), fail closed immediately (`ReviewState = "ERROR"`, `Passed = false`).
     - Propagate `database_id` (preferring numeric `databaseId` when present for `id` or storing both `id` and `database_id`), `commit_oid` (`commit.oid`), `head_ref_oid`, `copilot_requested` (true if any `reviewRequests` node has a Copilot login matching `isCopilotAuthor`), and `issue_comments` (`database_id`, `author`, `author_association`, `body`).
  2. **Current-HEAD (`headRefOid`), `reviewRequests`, `auto` Engagement, and REST Fallback Exhaustive Pagination & Authoritative Thread-Resolution Requirement (`EvaluateReviewPayload`, `RunGhReviewCheck`)**:
     - Require freshness and engagement metadata on ALL live check paths (both GraphQL and REST fallback): in `RunGhReviewCheck`'s REST fallback, fetch the PR resource (`repos/{owner}/{repo}/pulls/{pr}` for `head.sha` and `requested_reviewers`) and exhaustively page-loop paginate (`?per_page=100&page=N` for `N = 1, 2, ...` until `< 100` items or an empty array is returned) across `repos/{owner}/{repo}/pulls/{pr}/reviews`, `repos/{owner}/{repo}/pulls/{pr}/comments`, and `repos/{owner}/{repo}/issues/{pr}/comments`. Any page fetch failure or JSON parse error on any page MUST fail closed immediately (`ReviewState = "VERIFY_FAILED"` / `"ERROR"`, `Passed = false`).
     - **Authoritative thread-resolution requirement on REST fallback (Thread `PRRT_kwDOVWDC_s6xSQ3f`)**: Because GitHub's REST `pulls/{pr}/comments` endpoint does not expose review-thread `isResolved` state (which is GraphQL-only), if GraphQL fails and the REST fallback observes ANY Copilot-authored inline review comment in `pulls/{pr}/comments`, `RunGhReviewCheck` MUST fail closed (`ReviewState = "VERIFY_FAILED"`, `Passed = false`, summary explaining that GraphQL is required to verify inline review thread resolution) rather than guessing resolution state or falsely blocking/passing resolved threads. The REST fallback may return `Passed = true` only when `headRefOid` and engagement requirements are satisfied, all Copilot review-body findings are dispositioned via `issues/{pr}/comments`, and there are zero Copilot inline review comments requiring GraphQL thread-resolution state.
     - Remove the missing-HEAD (`headRefOid == ""`) exemption: if `headRefOid == ""` (or PR head/engagement metadata is missing or unreadable on any check path), fail closed (`Passed: false`, `ReviewState: "VERIFY_FAILED"` / `"ERROR"`). Update existing `gates_test.go` unit tests to supply `headRefOid` and `commit_oid` (plus dedicated tests asserting fail-closed rejection when `headRefOid` is missing).
     - Track `HeadRefOID`, `CopilotReviewPending` (true when Copilot is in `reviewRequests`), and `CurrentHeadReviewed` (true when `headRefOid != ""` and at least one completed Copilot review with state `COMMENTED`, `CHANGES_REQUESTED`, or `APPROVED` has `commit_oid == headRefOid`).
     - Determine engagement: Copilot is engaged when `requireCopilotReview` is true (`--enforcement required`), OR `copilotPresent` (`len(copilotReviews) > 0`), OR `copilotRequested` (`reviewRequests` contains Copilot).
     - When `enforcement == "auto"` (`!requireCopilotReview`) and Copilot is NOT engaged (`!copilotPresent && !copilotRequested` and `headRefOid != ""`), return `ReviewState: "NOT_APPLICABLE"`, `Passed: true`.
     - When Copilot IS engaged: if `copilotRequested` is true OR `!currentHeadReviewed` OR `!copilotPresent`, fail closed (`Passed: false`, `ReviewState: "WAITING_FOR_REVIEW"`).
  3. **All Unresolved Copilot Inline Threads Block (`ClassifyFinding`)**:
     - For `source == "inline_thread"` (or default inline thread), set `isBlocking = !isResolved` (every unresolved Copilot inline review thread blocks merge under P-018, regardless of inferred severity keyword such as `minor`, `optional`, or `formatting`).
  4. **HTML `<details>` `previously missed` & `### Suppressed comments` Parsing + `Copilot-Review-Body-Disposition` Verification (`ParseStructuredBodyFindings` & `EvaluateReviewPayload`)**:
     - Extend `ParseStructuredBodyFindings(reviewID, author, body string)` to parse:
       1. Existing markdown severity bullets (`structuredBodyFindingRe`).
       2. HTML `<details>` blocks under `<summary><strong>...previously missed issue...</strong></summary>` (extracting each nested `<details><summary>...</summary>...</details>` item as a `review_body` finding).
       3. Markdown/HTML sections under `### Suppressed comments` (extracting each nested `<details>` or bullet item as a `review_body` finding).
     - Every extracted `review_body` finding defaults to `IsBlocking = true`, `IsResolved = false`.
     - In `EvaluateReviewPayload` (with PR `issue_comments`), scan PR issue comments authored by `authorAssociation` in `{"OWNER", "MEMBER", "COLLABORATOR"}` for `Copilot-Review-Body-Disposition: <id>` (case-insensitive token match, supporting comma/space-separated review databaseIds or multiple lines). If a review's `database_id` or `id` is dispositioned by a trusted issue comment, mark that review's `review_body` findings as `IsResolved = true`, `IsBlocking = false`. Otherwise they remain `IsBlocking = true` and fail the gate (`ReviewState: "UNDISPOSITIONED_BODY_FINDINGS"` when only body findings remain unresolved).
  5. **Honor `--max-wait <seconds>` Polling (`runGateCopilotReview` in `internal/cli/cli.go`)**:
     - Parse `--max-wait <seconds>` as an integer `maxWaitSec >= 0` (returning exit code 2 on invalid non-integer or negative values).
     - When `maxWaitSec > 0` and the initial check returns `ReviewState == "WAITING_FOR_REVIEW"` (`!res.Passed`), poll at a bounded interval (injectable sleep/clock seam for fast deterministic unit tests, default `15 * time.Second` capped to remaining deadline) until `res.ReviewState != "WAITING_FOR_REVIEW"` or the deadline expires. If the deadline expires while still `WAITING_FOR_REVIEW`, set `res.ReviewState = "REVIEW_TIMEOUT"`, `res.Passed = false`, and update `res.Summary`.
* **Verification**:
  * Unit tests in `internal/gates/gates_test.go` and `internal/cli/cli_test.go` covering all 5 holes plus GraphQL and REST pagination and REST thread-resolution fail-closed behavior: pending `reviewRequests` blocking, stale review on old commit (`commit.oid != headRefOid`) blocking, missing `headRefOid` failing closed (`VERIFY_FAILED` / `ERROR`) on both GraphQL and REST paths, GraphQL cursor pagination and REST `?per_page=100&page=N` pagination across multiple pages with blockers and `Copilot-Review-Body-Disposition` markers on page 2+ (and fail-closed error when a subsequent page fetch fails), REST fallback failing closed (`VERIFY_FAILED`) when Copilot inline review comments exist without GraphQL thread-resolution state, `auto` mode blocking when Copilot has reviewed or is requested and passing (`NOT_APPLICABLE`) when absent, unresolved low-severity inline thread blocking, HTML `<details>` `previously missed` and `### Suppressed comments` extraction + `Copilot-Review-Body-Disposition: <databaseId>` dispositioning (including untrusted `NONE`/`CONTRIBUTOR` rejection), and `--max-wait` polling timeout/completion.

### Unit 5 (`215.005-T`): Atomic Template, Mirror & Manifest Update for `impl-plan`, `plan-review`, `_stage`, and `_ship` (PR #39 Body Finding 3 + PR #43 Body Finding 1)

* **Harness Surface**: `harness-surface:none`
* **Size / Complexity**: `S` / `low`
* **Execution Posture**: `characterization-first`
* **Files Affected**:
  * `templates/skills/impl-plan/SKILL.md.tmpl`
  * `.github/skills/impl-plan/SKILL.md`
  * `templates/skills/plan-review/SKILL.md.tmpl`
  * `.github/skills/plan-review/SKILL.md`
  * `templates/agents/_stage.agent.md.tmpl`
  * `.github/agents/_stage.agent.md`
  * `templates/agents/_ship.agent.md.tmpl`
  * `.github/agents/_ship.agent.md`
  * `.gsd/harness-manifest.yaml`
* **Changes Required**:
  1. **`templates/skills/impl-plan/SKILL.md.tmpl` & `.github/skills/impl-plan/SKILL.md` (PR #39 Review `5685412601` Body Finding 3)**:
     - In `## Output` and `### Phase 3: Structure the Plan`, require every authored plan file to include YAML frontmatter with `plan_id: "{slug}"` and an integer `revision: 1` at initial creation, incremented on each substantive revision.
     - **CRITICAL INVARIANT**: Do NOT introduce any of the three `ReviewVerdictMarkers` (`"decision: PASS"`, `"## Plan Review"`, `"review_manifest"`) into `templates/skills/impl-plan/SKILL.md.tmpl` or `.github/skills/impl-plan/SKILL.md`, so `TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces` (`internal/ops/reviewconsumers_test.go`) continues to find exactly the 4 review-verdict consumer surfaces!
  2. **`templates/skills/plan-review/SKILL.md.tmpl` & `.github/skills/plan-review/SKILL.md` (PR #39 Review `5685412601` Body Finding 3)**:
     - In `### Step 1: Load and Parse Plan` and `### Step 5: Record the Review`, require verifying that the plan frontmatter carries a positive integer `revision` before recording a review, and require incrementing the plan's frontmatter `revision` integer whenever the plan is edited between review attempts so `RecordReviewResult` and `EvaluateHarvestAdmission` bind each review attempt to the exact integer `revision` reviewed.
  3. **`templates/agents/_stage.agent.md.tmpl`, `.github/agents/_stage.agent.md`, `templates/agents/_ship.agent.md.tmpl`, `.github/agents/_ship.agent.md` (PR #43 Review `5687267699` Body Finding 1 & PR #45 Threads `PRRT_kwDOVWDC_s6xRzaX`, `PRRT_kwDOVWDC_s6xSQ25`)**:
     - In Crash-Resumption / Startup Recovery Protocol Step 2 (`**Fail closed on validation/quarantine anomalies FIRST**`), specify that before checking enumerated `backlogit checkpoint list` summaries for missing required fields, the agent reconciles each summary's `filename` against `checkpoints/<filename>` and `archive/checkpoints/<filename>` in Step 1a's `gsd checkpoint scan --json` output: records matched in the scanner's `legacy.files` bucket (`class == "LEGACY_NO_SCHEMA_VERSION"` / `CHECKPOINT_LEGACY_HINTLESS_RESOLVED`, which are terminal historical records explicitly classified as report-only by `internal/checkpoint/decide.go:163-184`) are exempted from ALL historically permitted omission checks (`schema_version`, `resume_hint`, `agent`, `session_id`, and `phase` — including a minimal terminal record `{"status":"resolved"}`), while any record in `blocking.files`, any record with `needs_quarantine: true` or a quarantine flag, or any record not exempted by `legacy.files` that has a validation or missing-field anomaly still FAILS CLOSED to operator handoff immediately. Include a regression test case covering a minimal `{"status":"resolved"}` legacy record alongside the Step 2 reconciliation contract.
  4. **`.gsd/harness-manifest.yaml`**:
     - Refresh the SHA-256 checksums (computed over LF-normalized staged git index blobs `git cat-file -p :<path>`) for `.github/skills/impl-plan/SKILL.md`, `.github/skills/plan-review/SKILL.md`, `.github/agents/_stage.agent.md`, and `.github/agents/_ship.agent.md` in the same atomic commit.
* **Verification**:
  * `go test ./internal/ops/... ./internal/checkpoint/... ./internal/verifyworkspace/... ./internal/gitops/...` and `gsd verify-workspace --workspace . --json` exit 0 with zero checksum drift and zero unresolved placeholders.

### Unit 6 (`215.006-T`): Closure Artifact, Memory, and Reconcile Corrections for PRs #36, #40, #42, #44 + GitHub Thread/Body Disposition Verification

* **Harness Surface**: `harness-surface:none`
* **Size / Complexity**: `M` / `low`
* **Execution Posture**: `characterization-first`
* **Files Affected**:
  * `docs/closure/221-S-214-F-post-merge-closure.md`
  * `.backlogit/reconcile/221-S-post-20261028T133600Z.md`
  * `docs/closure/186-S-180-F-post-merge-closure.md`
  * `docs/closure/178-S-170-F-post-merge-closure.md`
  * `docs/closure/180-S-172-F-post-merge-closure.md`
  * `docs/memory/compacted/2026-10-28-180-s-checkpoint-producer-compacted.md`
  * `docs/archive/memory/2026-10-28-180-s-ship-closure.md`
* **Changes Required**:
  1. **PR #36 Remediations (`docs/closure/221-S-214-F-post-merge-closure.md`, `.backlogit/reconcile/221-S-post-20261028T133600Z.md`; Stage-completed `.backlogit/stash.jsonl` edits on `AD3ED956` and `D5BEB6E2`)**:
     - Update the whole-feature merge-commit rollback command in `docs/closure/221-S-214-F-post-merge-closure.md` to `git revert -m 1 a0674c3f160e14ca9e83825a4202fec57ef6cb80` (Thread `PRRT_kwDOVWDC_s6xJlki` & `5683695512` body finding 3).
     - Update `docs/closure/221-S-214-F-post-merge-closure.md` and `.backlogit/reconcile/221-S-post-20261028T133600Z.md` to state that `046-DL` was omitted from planner discovery with disposition unverified (`AD3ED956` / `D5BEB6E2`) rather than certifying a `retained_description_mention` evaluation (`5683695512` body finding 2).
     - **Stash ownership (P-010, Thread `PRRT_kwDOVWDC_s6xRzbE`)**: Because `backlogit stash edit` is Stage-owned and forbidden to Ship (`.github/agents/_ship.agent.md:48`), Stage has already updated stash entries `AD3ED956` and `D5BEB6E2` in `.backlogit/stash.jsonl` during staging of `222-S` to state that `046-DL` was omitted from planner discovery with disposition unverified and that `discoverLinkedDeliberations` (`internal/shipmentclose`) must be updated and verified to support `custom_fields.source_deliberation_id` before recommending or relying on it (`5683695512` body finding 1). `.backlogit/stash.jsonl` is NOT in Ship's file budget; Ship verifies that `AD3ED956` and `D5BEB6E2` carry the Stage-authored wording read-only (`backlogit stash get AD3ED956` / `backlogit stash get D5BEB6E2`) without mutating `.backlogit/stash.jsonl`.
  2. **PR #40 Remediations (`docs/closure/186-S-180-F-post-merge-closure.md`)**:
     - Record the 5 findings from PR #39's later review `5685412601` (2 inline threads `PRRT_kwDOVWDC_s6xMm_K`, `PRRT_kwDOVWDC_s6xMnAH` + 3 body findings) and their verified remediations in `222-S`, labeling the pre-merge P-018 PASS as historical prior to `5685412601`.
  3. **PR #42 Remediations (`docs/closure/178-S-170-F-post-merge-closure.md`)**:
     - Record the 3 findings from PR #41's later review `5686144839` (1 inline thread `PRRT_kwDOVWDC_s6xN_NL` + 2 body findings) and their verified remediations in `222-S`, distinguishing the pre-merge P-018 PASS from `5686144839`.
  4. **PR #44 Remediations (`docs/closure/180-S-172-F-post-merge-closure.md`, `docs/memory/compacted/2026-10-28-180-s-checkpoint-producer-compacted.md`, `docs/archive/memory/2026-10-28-180-s-ship-closure.md`)**:
     - Record across all three files that PR #43 merged at `17:46:11Z` before its first completed review of `17bb196` (`5687267699` at `17:53:10Z`), distinguish the pre-merge gate result from verified current-HEAD review coverage, and record the verified remediations in `222-S` for `PRRT_kwDOVWDC_s6xP74M` and the `5687267699` legacy-record reconciliation finding.
  5. **GitHub Thread Resolution & Body-Finding Disposition Verification (PRs #35–#44)**:
     - During Ship execution (once the fix commits land on the `222-S` branch), reply to and resolve all 8 open inline review threads across PRs #36, #37, #39, #41, #43 (`PRRT_kwDOVWDC_s6xJlki`, `PRRT_kwDOVWDC_s6xKSrE`, `PRRT_kwDOVWDC_s6xKSsQ`, `PRRT_kwDOVWDC_s6xKStU`, `PRRT_kwDOVWDC_s6xMm_K`, `PRRT_kwDOVWDC_s6xMnAH`, `PRRT_kwDOVWDC_s6xN_NL`, `PRRT_kwDOVWDC_s6xP74M`) and post `Copilot-Review-Body-Disposition: <review databaseId>` PR comments citing the fixing commit SHAs on PRs #35 (`5679433502`), #36 (`5683695512`), #39 (`5685412601`), #40 (`5685544745`), #41 (`5686144839`), #42 (`5686364388`), #43 (`5687267699`), and #44 (`5687427414`), then verify with the hardened `gsd gate copilot-review` across PRs #35–#44.
* **Verification**:
  * Markdownlint and closure-evidence / documentation consistency checks pass; all open threads on PRs #35–#44 are resolved and body findings carry `Copilot-Review-Body-Disposition` comments.

## Dependency Graph

* `215.001-T` (Unit 1: `internal/ops` primitives & types) — independent root task
* `215.002-T` (Unit 2: `internal/ops` review-authority) — depends on `215.001-T` (shares `internal/ops` package test suite)
* `215.003-T` (Unit 3: branch resolution, force-audit containment, checkpoint scan) — depends on `215.001-T` (uses `ops.ResolveContainedPath` and `ops.ParseBoundedJSON`)
* `215.004-T` (Unit 4: harden `gsd gate copilot-review` in `internal/gates` and `internal/cli`) — depends on `215.003-T` (both modify `internal/cli/cli.go` and `internal/gates/`)
* `215.005-T` (Unit 5: atomic template, mirror & manifest update) — depends on `215.002-T` and `215.003-T` (aligns skill/agent contracts with review-authority and checkpoint-scan behavior)
* `215.006-T` (Unit 6: closure artifact, memory, stash corrections & GitHub thread/body disposition verification) — depends on `215.004-T` and `215.005-T` (records final remediation SHAs and verifies disposition with hardened `gsd gate copilot-review`)

## Decisions and Rationale

1. **Reject drive-less rooted paths cross-platform when `!filepath.IsAbs(candidate)`**: On Windows, `\Windows\win.ini` and `/Windows/win.ini` are not considered absolute by `filepath.IsAbs` because they lack a volume name, yet the Windows API resolves them against the current drive root. Rejecting any candidate starting with `/` or `\` when `!filepath.IsAbs(candidate)` closes the discrepancy between `ResolveContainedPath` and `os.Open(candidate)` without altering valid relative paths.
2. **Inspect first two bytes of resolved executable for `#!`**: Kernel shebang execution (`#!`) allows an extensionless script on an allowlist to invoke `/bin/sh` or another interpreter without a shell name appearing in `argv[0]`. Checking the resolved file on disk (via `exec.LookPath` / `spec.Dir` resolution) for a leading `#!` magic header blocks shebang scripts while permitting compiled Mach-O/ELF/PE binaries.
3. **Single-pass token/string validation in `ParseBoundedJSON`**: `encoding/json` silently coerces unpaired UTF-16 surrogate escapes to `U+FFFD` and overwrites duplicate map keys when decoding into `any`. Scanning raw string literals for unpaired `\uD800`–`\uDFFF` escapes and tracking per-object key sets via `json.NewDecoder.Token()` rejects both classes of ambiguity before accepting the document, returning a `QuarantineRecord` with the original `Raw` bytes preserved.
4. **Reconcile `<backlog>/checkpoints` and `<backlog>/archive/checkpoints` with disjoint store-rooted prefixes (`"checkpoints/"` vs `"archive/checkpoints/"`)**: `backlogit checkpoint cleanup` moves resolved checkpoints to `<backlog>/archive/checkpoints`. Walking both stores and prefixing their report entries with `"checkpoints/" + rel` and `"archive/checkpoints/" + rel` (relative to `<backlog>/`) guarantees disjoint first path segments (`"checkpoints"` vs `"archive"`) so `<backlog>/checkpoints/archive/checkpoints/old.json` and `<backlog>/archive/checkpoints/old.json` can never collide at any nesting depth.
5. **Require `Copilot-Review-Body-Disposition: <review databaseId>` from trusted collaborators**: Because GitHub provides no thread-resolution API for findings inside a review's top-level `body` (`<details>` "previously missed" or "Suppressed comments"), a deterministic marker in a PR issue comment authored by `OWNER`, `MEMBER`, or `COLLABORATOR` gives `gsd gate copilot-review` an auditable, non-spoofable signal that each review body's findings were fixed or dispositioned under P-021.

## Risks and Caveats

* **Risk 1 (`internal/ops/reviewconsumers_test.go` 4-surface invariant)**: Adding any of `"decision: PASS"`, `"## Plan Review"`, or `"review_manifest"` to `templates/skills/impl-plan/SKILL.md.tmpl` or `.github/skills/impl-plan/SKILL.md` would cause `DiscoverReviewVerdictConsumers` to classify `impl-plan` as a 5th/6th review-verdict consumer and fail `TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces`.
  * *Mitigation*: Unit 5 explicitly prohibits adding those three marker strings to `impl-plan/SKILL.md(.tmpl)`; `impl-plan` only specifies `plan_id` and `revision: 1`.
* **Risk 2 (Manifest checksum drift on installed mirrors)**: Modifying `.github/skills/impl-plan/SKILL.md`, `.github/skills/plan-review/SKILL.md`, `.github/agents/_stage.agent.md`, and `.github/agents/_ship.agent.md` without refreshing `.gsd/harness-manifest.yaml` in the same commit fails `TestManifestReportsNoDriftForActivatedSurfaces` and `gsd verify-workspace`.
  * *Mitigation*: Unit 5 refreshes all 4 checksums from LF-normalized staged index blobs (`git cat-file -p :<path>`) in the same atomic commit.
* **Risk 3 (Missing `headRefOid` or engagement metadata on REST fallback or direct `EvaluateReviewPayload` calls)**: If `EvaluateReviewPayload` or `RunGhReviewCheck`'s REST fallback permitted `headRefOid == ""` to bypass current-HEAD review verification, any GraphQL error falling back to REST would re-open the stale-review hole.
  * *Mitigation*: `RunGhReviewCheck`'s REST fallback also fetches `repos/{owner}/{repo}/pulls/{pr}` (`head.sha`, `requested_reviewers`) and `repos/{owner}/{repo}/issues/{pr}/comments` (paginated), and `EvaluateReviewPayload` fails closed (`Passed = false`, `ReviewState = "VERIFY_FAILED"` / `"ERROR"`) whenever `headRefOid == ""` (updating existing `gates_test.go` callers to supply `headRefOid` and `commit_oid`).

## Plan Hardening Signals (REQUIRED)

* **public API, schema, or contract change**: **present** — tightens `ops.ValidateResult`, `ops.ResolveContainedPath`, `ops.ExecFixedArgv`, `ops.ParseBoundedJSON`, `ops.RecordReviewResult`, `ops.ValidateCanonicalReviewManifest`, `checkpoint.Scan`, and `gsd gate copilot-review` CLI/gate semantics.
* **security, auth, permission, or compliance-sensitive behavior**: **present** — fixes path-containment escapes (Windows rooted paths, tracked symlinks in `reviewconsumers.go`, symlinked `.gsd/gates` in `force_audit.go`, symlinked `archive/checkpoints` in `checkpoint/scan.go`), shebang interpreter execution in `exec.go`, and untrusted JSON key collision in `boundedreader.go`.
* **migration, backfill, destructive data/config action, or irreversible step**: **absent** — all changes are additive/hardening fixes to Go packages, templates/mirrors, and closure documentation.
* **external integration, operator checkpoint, or external dependency**: **present** — `gsd gate copilot-review` queries GitHub GraphQL (`headRefOid`, `reviewRequests`, `reviews`, `reviewThreads`, `comments`) and Unit 6 resolves/dispositions historical review threads and body findings on GitHub PRs #35–#44.
* **high runtime, rollout, or rollback risk**: **present** — Unit 5 touches 4 manifest-tracked installed surfaces (`.github/skills/impl-plan/SKILL.md`, `.github/skills/plan-review/SKILL.md`, `.github/agents/_stage.agent.md`, `.github/agents/_ship.agent.md`).

Requires plan hardening: yes

## Runtime Verification and Closure

* **Changed Runtime Surfaces**:
  * `runtime_surfaces.cli: true` (`gsd gate copilot-review`, `gsd gate pipeline-topology`, `gsd op git ensure-branch`, `gsd checkpoint scan`).
* **Runtime Verification Probes**:
  1. `go build -o gsd.exe ./cmd/gsd && .\gsd.exe --help` (exits 0).
  2. `go test -count=1 ./...` (all packages pass).
  3. `.\gsd.exe verify-workspace --workspace . --json` (exits 0, zero drift).
  4. `.\gsd.exe checkpoint scan --json` (exits 0, `blocking.count == 0`).
  5. `.\gsd.exe gate copilot-review <pr> --repo softwaresalt/GSD --enforcement required --json` across PRs #35–#44 after thread resolution and `Copilot-Review-Body-Disposition` comments are posted (verifies `Passed: true` against live GitHub GraphQL payloads).
* **Operational Closure Expectations**:
  * Post-merge closure artifact `docs/closure/222-S-215-F-post-merge-closure.md` with validator evidence, rollback command (`git revert -m 1 <merge_sha>`), and P-020 context compaction.

## Plan Hardening

### 1. Risk Triggers and Protected Invariants

* **Trigger 1 (Security & Containment Primitives — Units 1, 2, 3)**:
  * *Invariant P-CONT-1*: Every workspace-relative file read or write in `internal/ops/reviewconsumers.go` and `internal/gates/force_audit.go` MUST resolve through `ops.ResolveContainedPath` before `os.Stat`, `os.MkdirAll`, `os.ReadFile`, or `os.OpenFile`.
  * *Invariant P-CONT-2*: `ResolveContainedPath` and `CheckContainedPath` MUST agree on Windows drive-less rooted paths (`\...` and `/...`), rejecting them with `ErrPathEscape`.
  * *Invariant P-EXEC-1*: `ExecFixedArgv` MUST NOT execute any file whose first two bytes are `#!` (shebang) even when the executable name is on the operation's allowlist and has no file extension.
  * *Invariant P-JSON-1*: `ParseBoundedJSON` MUST reject unpaired UTF-16 surrogates (`\uD800`–`\uDFFF`) and duplicate object keys at any nesting depth before returning `ReadResult.Value`, preserving the raw bytes in `QuarantineRecord.Raw`.
* **Trigger 2 (Review-Authority & Consumer Inventory — Units 2, 5)**:
  * *Invariant P-REV-1*: `TestDiscoverReviewVerdictConsumers_RepositoryHasExactlyFourSurfaces` MUST continue to return exactly `[.github/skills/harvest/SKILL.md, .github/skills/plan-review/SKILL.md, templates/skills/harvest/SKILL.md.tmpl, templates/skills/plan-review/SKILL.md.tmpl]`. Edits to `impl-plan` in Unit 5 MUST NOT contain `"decision: PASS"`, `"## Plan Review"`, or `"review_manifest"`.
  * *Invariant P-REV-2*: `RecordReviewResult` MUST reject appending to an existing manifest whose normalized `PlanID` or non-empty `PlanPath` differs from the target plan, and MUST create `filepath.Dir(p.artifactAbs)` after containment validation.
  * *Invariant P-REV-3*: `ValidateCanonicalReviewManifest` MUST reject any `attempts` roster containing duplicate non-negative integer `attempt` numbers.
* **Trigger 3 (Hosted Review Gate Enforcement — Unit 4)**:
  * *Invariant P-GATE-1*: Both GraphQL (`RunGhGraphQLReviewCheck`, cursor-paginated to exhaustion) and REST fallback (`RunGhReviewCheck`, fetching `pulls/{pr}` and exhaustively page-loop paginating `pulls/{pr}/reviews`, `pulls/{pr}/comments`, and `issues/{pr}/comments` via `?per_page=100&page=N`) MUST supply `headRefOid` and engagement metadata; missing `headRefOid` or any failed page fetch MUST fail closed (`Passed = false`, `ReviewState = "VERIFY_FAILED"` or `"ERROR"`). When Copilot is engaged (`--enforcement required`, or `--enforcement auto` with Copilot in `reviewRequests` or `reviews`), `gsd gate copilot-review` MUST fail (`Passed = false`, `ReviewState = "WAITING_FOR_REVIEW"`) if Copilot is in `reviewRequests` OR if no completed Copilot review has `commit.oid == headRefOid`.
  * *Invariant P-GATE-2*: Every unresolved Copilot inline review thread (`!IsResolved`) MUST have `IsBlocking = true`. Because REST `pulls/{pr}/comments` lacks GraphQL thread-resolution state (`isResolved`), if GraphQL fails and the REST fallback observes any Copilot inline review comment, `RunGhReviewCheck` MUST fail closed (`Passed = false`, `ReviewState = "VERIFY_FAILED"`) rather than guessing resolution state.
  * *Invariant P-GATE-3*: Every finding in a Copilot review body under `<summary><strong>...previously missed issue...</strong></summary>`, `### Suppressed comments`, or markdown `[severity]` bullets MUST block (`IsBlocking = true`) unless a PR issue comment authored by `OWNER`, `MEMBER`, or `COLLABORATOR` contains `Copilot-Review-Body-Disposition: <review databaseId>`.
* **Trigger 4 (Atomic Template/Mirror/Manifest Activation — Unit 5)**:
  * *Invariant P-ACT-1*: All 4 installed mirrors modified in Unit 5 (`.github/skills/impl-plan/SKILL.md`, `.github/skills/plan-review/SKILL.md`, `.github/agents/_stage.agent.md`, `.github/agents/_ship.agent.md`) MUST have their `.gsd/harness-manifest.yaml` SHA-256 checksums refreshed from LF-normalized staged index blobs in the same commit, verified by `TestManifestReportsNoDriftForActivatedSurfaces` and `TestShipMirrorManifestChecksumParity`.

### 2. Reinforced Instructions and Learnings Consulted

* `docs/compound/2026-10-08-copilot-review-body-findings-without-threads.md` — Copilot `ccr-overview-v2` places findings inside collapsed `<details>` "previously missed" blocks with 0 inline threads; gate must parse review bodies and verify PR-comment disposition.
* `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md` — component-by-component symlink containment, bounded reader UTF-8/key collision hazards, and shell/script execution guards.
* `docs/compound/2026-10-28-review-authority-admission-pitfalls.md` — bind manifests to `plan_id` and `plan_path`, validate the entire roster, and preserve the 4-surface consumer rule.
* `docs/compound/2026-10-28-branch-resolution-gate-fail-closed-pitfalls.md` — fail closed on every input trusted by branch resolution and `--force` audit logging; preserve index-snapshot checksum parity on `_ship.agent.md`.
* `docs/compound/2026-10-28-checkpoint-producer-guard-pitfalls.md` — fail closed on symlinked/unreadable checkpoint stores and keep `checkpoint-producer` markers intact in `_stage` and `_ship`.

### 3. Risky Action Classification (`strict-safety`)

| ProposedAction | Target Surface | ActionRisk | Approval / Pre-Authorization | Rollback / Mitigation |
|---|---|---|---|---|
| `ModifySecurityPrimitives` | `internal/ops/{types,containment,exec,boundedreader}.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert task commit; unit tests pin all existing + new boundary cases |
| `ModifyReviewAuthorityAndGates` | `internal/ops/review*.go`, `internal/gates/{force_audit,copilot_review}.go`, `internal/cli/cli.go`, `internal/gitops/ensure.go`, `internal/checkpoint/scan.go` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Revert task commit; full `go test ./...` verification before commit |
| `UpdateInstalledHarnessMirrorsAndManifest` | `templates/{skills,agents}/*`, `.github/{skills,agents}/*`, `.gsd/harness-manifest.yaml` | `moderate` | Pre-authorized under P-017 Dark Mode (`DARK_MODE_ACTIVE`) | Index-snapshot SHA-256 verification before commit; `git revert` restores templates, mirrors, and manifest atomically |
| `ResolveGitHubThreadsAndPostBodyDispositions` | GitHub PRs #35–#44 review threads and issue comments via `gh api` | `low` | Explicitly requested by operator in task prompt & P-017 Dark Mode | Thread replies and disposition comments cite exact commit SHAs and review `databaseId`s |

### 4. Added Verification, Rollback, Monitoring, and Operator-Checkpoint Detail

* **Pre-commit Index-Snapshot Verification (Unit 5)**: Before committing Unit 5, compute the LF-normalized SHA-256 of each of the 4 staged mirror blobs (`git cat-file -p :.github/skills/impl-plan/SKILL.md`, `git cat-file -p :.github/skills/plan-review/SKILL.md`, `git cat-file -p :.github/agents/_stage.agent.md`, `git cat-file -p :.github/agents/_ship.agent.md`), write those exact digests to `.gsd/harness-manifest.yaml`, stage `.gsd/harness-manifest.yaml`, and run `go test ./internal/checkpoint/... ./internal/gitops/... ./internal/verifyworkspace/... ./internal/ops/...`.
* **Rollback Procedure**: Whole-shipment rollback via `git revert -m 1 <merge_commit_sha>`; per-unit rollback via `git revert <unit_commit_sha>`.
* **Review-Gate Capability Risks**: Plan review must emit literal `dispatch_mode:` and `decision:` markers in both the appended `## Plan Review` section and the canonical Family-A manifest `docs/reviews/2026-10-28-pr35-44-copilot-review-remediation-plan-review.md` with `verdict: PASS`, `latest_attempt: 4`, `plan_revision: 4`, `plan_id: "pr35-44-copilot-review-remediation"`, and `plan_path: "docs/plans/2026-10-28-pr35-44-copilot-review-remediation-plan.md"`.
* **Unresolved Operator Decisions**: None — all 6 units and their exact scope are specified by the operator prompt.

## Plan Review

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* **Declared Degradation (P-012)**: `TOOL_DEGRADED: reviewer-subagent-dispatch — declared fallback: single-agent persona pass`
* **Manifest Authority**: `docs/reviews/2026-10-28-pr35-44-copilot-review-remediation-plan-review.md` (`latest_attempt: 4`, `verdict: PASS`, `plan_revision: 4`)
* **Immutable Attempt Artifacts**:
  * Attempt 1 (`plan_revision: 1`): `docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-01.md`
  * Attempt 2 (`plan_revision: 2`): `docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-02.md`
  * Attempt 3 (`plan_revision: 3`): `docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-03.md`
  * Attempt 4 (`plan_revision: 4`): `docs/reviews/review-history/2026-10-28-pr35-44-copilot-review-remediation-plan-review-attempt-04.md`
* **Plan Hardening Gate (P-006)**: Required (`Requires plan hardening: yes`) and satisfied (`## Plan Hardening` present with protected invariants and `strict-safety` `ProposedAction` / `ActionRisk` table).

### Persona Coverage

| Persona | Installed Identity File | Execution Mode | Attempt 1–3 Findings | Attempt 4 (Revision 4) Status |
|---|---|---|---|---|
| **Constitution Reviewer** | `.github/agents/subagents/constitution-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Go Reviewer** | `.github/agents/subagents/correctness-reviewer.agent.md` | Inline persona pass | 1 P3 (`P3-1`) | PASS (verified `internal/cli/checkpoint_scan_test.go` migration in Unit 3) |
| **Scope Boundary Auditor** | `.github/agents/subagents/scope-boundary-auditor.agent.md` | Inline persona pass | 0 findings | PASS (added `internal/cli/checkpoint_scan_test.go` to Unit 3 file budget) |
| **Learnings Researcher** | `.github/agents/subagents/learnings-researcher.agent.md` | Inline persona pass | 0 findings | PASS |
| **Architecture Strategist** | `.github/agents/subagents/architecture-strategist.agent.md` | Inline persona pass | 0 findings | PASS |
| **Agent-Native Parity Reviewer** | `.github/agents/subagents/agent-native-parity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Security Lens Reviewer** | `.github/agents/subagents/security-lens-reviewer.agent.md` | Inline persona pass | 1 P3 (`P3-2`) | PASS (verified lexical leaf `os.Lstat` / `backlogroot.IsSymlinkOrReparsePoint` check in `AppendForceAudit`) |

### Findings by Severity

* **P0 / P1 / P2**: None remaining in revision 4 (all round-1 findings from review `5688201548`, all round-2 findings from review `5688460288`, and both round-3 findings `PRRT_kwDOVWDC_s6xSsaZ`, `PRRT_kwDOVWDC_s6xSsa9` from review `5688687917` remediated in revision 4).
* **P3 (Advisory)**:
  * **`P3-1` (Go Reviewer — Unit 3 `internal/cli/cli.go`)**: When `git branch --show-current` exits 0 with empty stdout, verify both `git symbolic-ref -q HEAD` (exits non-zero when detached, exits 0 on an unborn branch) and `git rev-parse --verify -q HEAD` (exits 0 when `HEAD` resolves to a commit) before returning `"HEAD"`.
  * **`P3-2` (Security Lens Reviewer — Unit 1 `internal/ops/exec.go`)**: Fail closed when opening/reading an existing regular executable file for the `#!` header check fails.
* **Runtime Verification & Operational Closure**: Plan-level runtime verification probes and operational closure expectations are specified above; execution of runtime verification and post-merge closure is **pending Ship's implementation and closure of `222-S`**.

