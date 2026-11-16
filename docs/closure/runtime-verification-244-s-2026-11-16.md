# Runtime Verification and Documentation Consistency Audit Evidence — 244-S (237-F)

This record is the shipment evidence record for the Pre-Readiness Documentation
Consistency Audit and the runtime-verification validator evidence of shipment
`244-S` (feature `237-F`, Option 2: Workflow Efficiency Wave 3A `EF9402A4`
`R11`/`R12`/`R14`/`R15` and Lock and Containment Closure `F6580E6A`, `716A4D73`,
`3097EAF1`, `B48A155F`). It is not the post-merge closure artifact.

## Revisions

* `last_code_affecting_head`: `b071a85317d36c16e3f334637600bddefb3c9baa`
* Observed revision for the pre-readiness documentation consistency audit and
  persona review: `b071a85317d36c16e3f334637600bddefb3c9baa` (initial
  5-persona + `rubber-duck` + `Evidence Consistency Reviewer` audit at
  `57956548df2e3ecd3f4c9ab89280faf2a6afe2e4`, pre-PR review fixes in
  `a3fd7e6e5127e29188967e380ecb16f27fae3d77`, P-021 C2 stash intake in
  `1caaee7f5741efbf5d987552858718376b720d24`, PR #107 round-1 Copilot review
  fixes in `8a6fb42db8444f9e4b78e1e2c5705749526c9df3`, PR #107 round-2 Copilot
  review fixes in `3277a18d2d326d28c9a2bc8a886b8eebad2db941`, PR #107 round-3
  Copilot review-body fix in `b071a85317d36c16e3f334637600bddefb3c9baa`, and
  bounded delta re-audit run against the candidate tree updating this evidence
  record and the Ship session memory record)
* Branch: `feat/option-2-workflow-efficiency-wave-3a-ef9402a4-r1`

The commit that adds this file is never named inside this file; the PR body
`## Local Review Readiness` block carries the current reviewed HEAD.

## Pre-Readiness Documentation Consistency Audit

* Verdict: `AUDIT_FINDINGS_RESOLVED`
* Initial branch audit at `57956548df2e3ecd3f4c9ab89280faf2a6afe2e4`
  (23 `.go` source/test files, 0 documentation or backlog files modified vs.
  `main`) recorded `AUDIT_NOT_APPLICABLE` with `0` findings.
* Bounded delta re-audit across `.backlogit/stash.jsonl`
  (`1caaee7f5741efbf5d987552858718376b720d24`), the PR #107 round-1, round-2,
  and round-3 Copilot review fixes (`8a6fb42db8444f9e4b78e1e2c5705749526c9df3`,
  `3277a18d2d326d28c9a2bc8a886b8eebad2db941`, and
  `b071a85317d36c16e3f334637600bddefb3c9baa`), this evidence record, and
  `docs/memory/2026-11-16/ship-244-s-option2-workflow-efficiency-wave3a-and-lock-containment.md`
  identified three terminology/precision items in the initial draft
  (`AUDIT_PASS` -> normative outcome token, 30 test-bearing Go packages vs. 29,
  and qualifying working-tree `scanned_count: 38`), all resolved and re-verified
  against the updated candidate tree before commit.
* Applied per `.github/instructions/shipment-documentation-audit.instructions.md`
  by the `Evidence Consistency Reviewer` against the committed branch tree and
  candidate tree index.

## Local Review

* Mode: `report-only`; outcome `READY_WITH_FOLLOWUPS`; blocking findings
  `P0=0, P1=0`.
* Pattern retrieval: `PATTERN_RETRIEVAL_OK 12 classes`
  (`docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md`).
* Personas run: `Correctness Reviewer`, `Security Reviewer`,
  `Concurrency Reviewer`, `Maintainability Reviewer`,
  `Evidence Consistency Reviewer`, and `rubber-duck` adversarial reviewer.
* In-scope findings fixed in `a3fd7e6e5127e29188967e380ecb16f27fae3d77`:
  - `internal/ops/reviewlock_windows.go` and `internal/ops/reviewlock_windows_test.go`:
    added `closeHandleFunc` seam, `uint32` PID upper-bound check, and
    `TestIsProcessAliveWindowsSeams` covering `ERROR_ACCESS_DENIED`,
    `ERROR_INVALID_PARAMETER`, `GetExitCodeProcess` error, and out-of-range
    PIDs.
  - `internal/ops/caswrite.go`, `internal/ops/caswrite_test.go`, and
    `internal/checkpoint/finalize.go`: extracted `inspectContainedRegularLeaf`
    and `VerifyAndRemoveOwnedLockFile` (using `os.OpenRoot`,
    `openContainedLeafReadOnly` with Unix `O_NONBLOCK`, `InspectRegularSingleLinkFile`,
    `hmac.Equal`, `dirRoot.Remove`, and bounded Windows sharing-violation
    retry), fixed `%w` nil-error formatting on oversized lock metadata, kept
    `checkpoint-finalize.lock` leaf out of `EvalSymlinks`, and added `t.Cleanup`
    for `isProcessAliveFunc` test override.
  - `internal/ops/atomicwrite.go` and `internal/ops/atomicwrite_test.go`:
    filtered existing `GSD_MANAGED_WRITE_*` keys case-insensitively from
    `cmd.Env`, switched `$relPath` check to `IsNullOrEmpty`, re-verified
    destination attributes before every `Move-Item` attempt, restricted retry
    to `UnauthorizedAccessException` / `IOException`, and verified parity across
    both `pwsh` and `powershell.exe`.
  - `internal/shipmentclose/workflow.go`: introduced
    `errEvidenceRecordReplacedDuringRead` with bounded retries in
    `PollCascadeClose`, removed `OutcomePostWriteFailed` bypass for
    symlink/oversized/mismatched evidence records (tolerating only a non-symlink
    directory from write-failure fault injection), rejected non-empty
    `feature_id` when `featureID == ""`, checked parent directory symlink/reparse
    status in `readVerifiedEvidenceRecord`, and ran `checkPreClosePayloadBudget`
    on redacted/normalized bytes before `CreateJournal`.
  - `internal/bundle/bundle.go`: enforced `os.Lstat` and
    `IsSymlinkOrReparsePoint` on `Open` root/dir/`templates`/`schemas`/`.gsd`
    and `checkUncommittedIntentInDir`, added `os.OpenRoot` checks in directory
    `OpenFile`, rejected `:`/`//` in `normalizeRel`, and required
    `zf.Mode().IsRegular()` in `Bundle.Exists`.
  - `internal/gates/core.go` and `internal/cli/cli.go`: removed `reflect` seam
    comparison in `RunAllGates` in favor of `hasEnclosingGitRepo(workspace)`,
    guarded `EvaluateLineEndingPreflightFunc == nil`, added
    `LineEndingPreflightReport.HasViolations()`, extracted `parseBaseFlag`, and
    intersected `--base` with `--path` in `runGateLineEndings`.
* Out-of-scope follow-ups captured via P-021 C2 in `.backlogit/stash.jsonl`
  (`1caaee7f5741efbf5d987552858718376b720d24`) plus existing `3BEC34F1`:
  - `6EE60109` (`bug`, `medium`): migrate legacy `DiscoverChangedFiles` callers
    (`gsd test-graph select --base`, `testgraph.RunSelective`,
    `runGatePreReview`) to `DiscoverChangedFilesSinceBase` /
    `DiscoverChangedFilesStrict`.
  - `DF95BC45` (`bug`, `medium`): fix `CompletionPhase` `isPartAAllowedPath`
    bypass of `stashAppendProblem` (`docsonlycheck.go:1589`) and harden
    `TakeSnapshot`/`fingerprintedEntry` parent directory containment.
  - `B1F86C75` (`task`, `low`): add `SanitizedGitEnv()` and handle-bound reads
    in `EvaluateLineEndingPreflight`, retry `ERROR_SHARING_VIOLATION` in
    `acquireOSLockFile`, and migrate `CaptureFilePreState` to `O_NONBLOCK` /
    `InspectRegularSingleLinkFile`.
  - Reused existing entry `3BEC34F1` (`task`, `medium`): pre-existing
    `RecoverCascadeClose` / `TombstonePairLock` lock handling.
* PR #107 Copilot round-1 in-scope findings (`PRRT_kwDOVWDC_s639qcN`,
  `PRRT_kwDOVWDC_s639qdU`, `PRRT_kwDOVWDC_s639qeV` on review `5921461189`)
  fixed in `8a6fb42db8444f9e4b78e1e2c5705749526c9df3`:
  - `internal/shipmentclose/workflow.go` and `workflow_test.go`: added
    `checkCascadeFinalSizeBudget` before `CreateJournal` and child invocation so
    a snapshot-heavy `pre_close` / `invoking` record whose projected `post_close`
    envelope exceeds `MaxEvidenceJSONBytes` (`4 MiB`) fails closed before any
    backlog mutation.
  - `internal/cli/cli.go` and `cli_test.go`: added
    `validateLineEndingFilterPaths` before `DiscoverChangedFilesSinceBase` and
    `filterPathsByPrefixes` in `runGateLineEndings --base` so invalid `--path`
    selectors (`""`, `../docs`, absolute paths) exit `2` even when discovery
    returns zero changed files.
  - `internal/detectors/par/par01.go` and `par01_test.go`: inspected the raw
    `templates/` directory and every marker path component with `os.Lstat` and
    `backlogroot.IsSymlinkOrReparsePoint` before `ResolveContainedPath`,
    preventing a symlinked marker inside a consumer `templates/` directory from
    matching `IsGSDEngineTemplatesRoot`.
* PR #107 Copilot round-2 in-scope finding (`PRRT_kwDOVWDC_s63-O2V` on review
  `5921781680`) fixed in `3277a18d2d326d28c9a2bc8a886b8eebad2db941`:
  - `internal/shipmentclose/workflow.go` and `workflow_test.go`: added
    `rawEvidenceLeafPath` across `RunClassifyOnly`, `RunCascadeClose`,
    `PollCascadeClose`, and `RecoverCascadeClose` to check the uncanonicalized
    `docs/closure/evidence/<S>-<F>-close-evidence.json` path and its parent
    components for symlinks/reparse points before `BuildEvidencePath` resolves
    symlinks, and updated `workflow_test.go` to use a replaceable `pre_close`
    inside-workspace target asserting explicit symlink rejection across all
    four entry points.
* PR #107 Copilot round-3 in-scope review-body finding
  (`PRR_kwDOVWDC_s8AAAABYPtlCw:body:1` on review `5922055435`) fixed in
  `b071a85317d36c16e3f334637600bddefb3c9baa`:
  - `internal/ops/reviewlock_windows.go`, `reviewlock_unix.go`,
    `containment_test.go`, `internal/shipmentclose/workflow.go`, and
    `workflow_test.go`: added `ops.ErrLeafReplaced` (wrapped alongside
    `ops.ErrPathEscape` only on transient regular-file identity changes, never on
    symlinks/FIFO/irregular leaves), mapped it in `readVerifiedEvidenceRecord`
    to `errEvidenceRecordReplacedDuringRead` so `PollCascadeClose` retries
    transient atomic replacements cleanly on both Windows and Unix, and added
    regression tests in `containment_test.go` and `workflow_test.go`.

## Task Commits (`237.001-T`..`237.011-T`) & Post-Task Commits

| Unit / Step | Commit | Summary |
|---|---|---|
| `237.001-T` (`U1`) | `494be7d8e68dbc1fd6097bad64b00f9fa5e68964` | Dead-PID stale-lock recovery and release token verification in `internal/ops/` |
| `237.002-T` (`U2`) | `97a8f4208d59c8f321ee711aea19691a47b0e279` | Dead-PID stale-lock recovery and release verification in `internal/checkpoint/finalize.go` |
| `237.003-T` (`U3`) | `3ca3992bf537a1801689c33ddbacafa7739daad3` | Evidence-read symlink/reparse containment and pair-ID verification in `internal/shipmentclose/workflow.go` |
| `237.004-T` (`U4`) | `faf6739ec2ac228b8e6f700a605e0f4cca2510a6` | Symlink/reparse zip leaf refusal in `internal/bundle/bundle.go` |
| `237.005-T` (`U5`) | `7778ec53b017e9291b7796e94687a8f6ab02d3f7` | Fail-closed `linkInPath` and `os.Lstat` backlog reads in `internal/docsonlycheck/docsonlycheck.go` |
| `237.006-T` (`U6`) | `360ad2b8ccd33179a5fde13c36200722901105ef` | GSD engine template marker gate for `PAR-01` in `internal/detectors/par/par01.go` |
| `237.007-T` (`U7`) | `ba09f3de876a8a615cc6036579da56c853108037` | Surface `bundle.Open` errors as `invalid-gsd-home-bundle` blockers in `VerifyWorkspaceMap` |
| `237.008-T` (`U8`) | `40f49fa64e81ae21c1b65da35525be5e8f7115a4` | Unmanaged archive/checkpoint/reconcile exclusions and PowerShell+Go cross-shell producer parity |
| `237.009-T` (`U9`) | `05065092216e903ba3f6c6827f4592b5e9cf201e` | Close-journal/evidence LF normalization and phase-aware byte caps in `internal/shipmentclose/journal_persist.go` |
| `237.010-T` (`U10`) | `c95ef4a3528c4866f6c79f319d23b18f34002f99` | Automatic line-ending preflight in `RunAllGates` and strict NUL-delimited Git discovery in `internal/gates/core.go` |
| `237.011-T` (`U11`) | `57956548df2e3ecd3f4c9ab89280faf2a6afe2e4` | Optional `--base` in `gsd gate check` and `--base <ref>` in `gsd gate line-endings` in `internal/cli/cli.go` |
| Pre-PR review fixes | `a3fd7e6e5127e29188967e380ecb16f27fae3d77` | Remediate multi-persona and `rubber-duck` P0/P1/P2 findings |
| P-021 C2 stash intake | `1caaee7f5741efbf5d987552858718376b720d24` | Commit deferred scope expansions `6EE60109`, `DF95BC45`, and `B1F86C75` |
| PR #107 Copilot R1 fixes | `8a6fb42db8444f9e4b78e1e2c5705749526c9df3` | Address all 3 PR #107 Copilot round-1 threads (`PRRT_kwDOVWDC_s639qcN`, `PRRT_kwDOVWDC_s639qdU`, `PRRT_kwDOVWDC_s639qeV`) |
| PR #107 Copilot R2 fixes | `3277a18d2d326d28c9a2bc8a886b8eebad2db941` | Preserve raw evidence leaf for symlink checks (`PRRT_kwDOVWDC_s63-O2V`) |
| PR #107 Copilot R3 fixes | `b071a85317d36c16e3f334637600bddefb3c9baa` | Export `ops.ErrLeafReplaced` and retry transient evidence replacements in `PollCascadeClose` (`PRR_kwDOVWDC_s8AAAABYPtlCw:body:1`) |

## Runtime Verification (validator evidence)

* Verdict: `PASS` (`surface: cli`, `adapter: command`).
* Observed at `last_code_affecting_head`: `b071a85317d36c16e3f334637600bddefb3c9baa`.

| Probe | Result |
|---|---|
| `go build -o .\.bin\gsd.exe ./cmd/gsd` | exit `0` |
| `go vet ./...` and `GOOS=linux go vet ./...` | exit `0`, `0` issues on Windows and Linux |
| `GOTOOLCHAIN=go1.27.0 golangci-lint run` (Windows and `GOOS=linux`) | exit `0`, `0 issues.` on both Windows and Linux |
| `go test -count=1 ./...` (`TMP`/`TEMP=%LOCALAPPDATA%\Temp`, `-p 1` on `internal/ops`) | PASS (`0` failures across all 30 test-bearing Go packages; 31 listed, `schemas` has no test files) |
| `.\.bin\gsd.exe verify-workspace --workspace . --json` | exit `0`; `blockers: []`, `strict_schema_blockers: []`, `unresolved: []`, `0` warnings |
| `.\.bin\gsd.exe gate pre-review --base main --json` | exit `0`; `ART-01: 0`, `ART-02: 0`, `DOC-01: 0`, `PAR-01: 0` (`total_findings: 0`) |
| `.\.bin\gsd.exe gate line-endings --base main --json` | exit `0`; `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `missing_eof_newline_count: 0` (`scanned_count: 42`, covering the 26 `.go` files at `b071a85317d36c16e3f334637600bddefb3c9baa`, `.backlogit/stash.jsonl`, the 2 Markdown evidence/memory files, and 13 uncommitted working-tree `.backlogit/queue/` tracking edits) |
| `.\.bin\gsd.exe gate line-endings --path docs/closure/runtime-verification-244-s-2026-11-16.md --path docs/memory/2026-11-16/ship-244-s-option2-workflow-efficiency-wave3a-and-lock-containment.md --json` | exit `0`; `crlf_count: 0`, `lone_cr_count: 0`, `mixed_newline_count: 0`, `bom_count: 0`, `missing_eof_newline_count: 0` (`scanned_count: 2`) |
| `npx --yes markdownlint-cli2` over modified `.md` files | exit `0`; `0 issues` |

Manual checkpoints: none required. Blocked prerequisites: none. No unsupported
automation was simulated.
