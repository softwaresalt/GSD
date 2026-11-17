---
title: "245-S / 238-F post-merge operational closure"
doc_type: closure
date: "2026-11-17"
shipment_id: "245-S"
feature_id: "238-F"
closure_status: "READY"
compaction_status: "done"
merge_commit_sha: "b8d0de1c858ddffab6d8fd0f8fe52961eb38e992"
last_code_affecting_head: "dcaed6aa4b80b66cfa830bf52c4210afd7937096"
feature_pr: 110
close_path: "cascade"
close_evidence: "docs/closure/evidence/245-S-238-F-close-evidence.json"
conditions: []
---

# 245-S / 238-F Post-Merge Closure

## Summary

- Feature PR #110 (`feat/245-s`) merged at `2026-11-17T15:59:58Z` as
  `b8d0de1c858ddffab6d8fd0f8fe52961eb38e992` (merge commit, two parents
  `eb53a90548788dfead377fc887243c48a507e42d` and
  `dcaed6aa4b80b66cfa830bf52c4210afd7937096` verified, P-009).
- Its last code-affecting and reviewed feature head is
  `dcaed6aa4b80b66cfa830bf52c4210afd7937096` (restoring
  `TestBuildGoGraphSkipsNestedGoModSubdirectories` body in
  `internal/testgraph/testgraph_test.go` for PR #110 Copilot round 3).
- The release delivers twelve width-isolated tasks (`238.001-T`..`238.012-T`,
  `29` unique files, `0` inter-task overlaps) plus the isolated operator-authorized
  carry-forward commit `49ecbb0e4166c906d81195e84913ec5954c9db55`
  (`internal/verifyworkspace/skillrefs.go`, `internal/verifyworkspace/skillrefs_test.go`,
  `scripts/convert-to-gsd.ps1`, `"Carry changes into the next feature branch and commit into that branch."`, `P-011`/`P-017`):
  - `6EE60109` (`238.001-T`): Migrated legacy `DiscoverChangedFiles` callers in
    `internal/testgraph/testgraph.go` (`RunSelective`) and `internal/cli/cli.go`
    (`runGatePreReview`, `runTestGraph` `select`) to
    `DiscoverChangedFilesStrict` / `DiscoverChangedFilesSinceBase` while
    preserving `GIT_CEILING_DIRECTORIES`.
  - `DF95BC45` (`238.002-T`): Removed `stash.jsonl` from `isPartAAllowedPath` so
    `CompletionPhase` reaches `stashAppendProblem`, hardened `sanitizedGitEnv`
    case-insensitively, and enforced workspace-root `os.OpenRoot` containment
    across `readRegularWorktreeFile` and `worktreeEntry`.
  - `B1F86C75` (`238.003-T`–`238.004-T`): Hardened `EvaluateLineEndingPreflight`
    with `SanitizedGitEnv` and `readPreflightCandidateFile`, retried transient
    `ERROR_SHARING_VIOLATION` in `acquireOSLockFile`, and hardened
    `CaptureFilePreState` with `os.OpenRoot` + `InspectRegularSingleLinkFile`.
  - `0A2BA2DE` (`238.005-T`): Hardened `deploy.ResolveReleaseTag`, `RunUpdate`,
    and `downloadFile` URL/loopback/private/zoned-IP/semver/redirect/size
    validation.
  - `6E3E768E`, `50F5C620` (`238.006-T`): Repaired `install-harness/SKILL.md`
    Status Variables table header and Step 4.4 item 8 `gsd-dark-mode` checks,
    updated `install-harness.prompt.md`, and refreshed `.gsd/harness-manifest.yaml`
    checksums.
  - `B99B661D` + pre-push slice of `A34432A2` (`238.007-T`–`238.008-T`):
    Enforced in-repo `AGENT_TEMP_DIR` (`.gsd/runtime/tmp`, pre-creation ancestor
    symlink/reparse checks, glob/newline rejection) and `GIT_CEILING_DIRECTORIES`
    containment across `.githooks/pre-push.{ps1,sh}` and
    `templates/scripts/pre-push-quality-gates.{ps1,sh}.tmpl`, with behavioral
    tests in `internal/startupscript/pre_push_temp_containment_test.go`.
  - `EF9402A4` Wave 3B (`238.009-T`–`238.012-T`): Implemented `R1` UTC
    `PhaseSpan` recorder (`internal/telemetry/phasespan.go`), `R6`+`R19`
    six-category `ClassifyExecutionFault` and external counter/token authority
    (`internal/gates/fault_classifier.go`), and `R4` verification runner core
    (`internal/ops/verifyrunner.go`), Windows non-breakaway Job Object supervision
    (`internal/ops/verifyrunner_windows.go`), and Linux dedicated `Setsid: true`
    subreaper supervision (`internal/ops/verifyrunner_linux.go`) with
    `syncBoundedBuffer`, tree-digest binding, vacuous refusal, and panic stack
    trace fidelity.

These are immutable implementation observations. This closure document does not
claim its own commit identity or current PR readiness; the closure PR body
carries current-HEAD readiness and hosted-review state.

## Closure Execution

The CLI classified `CASCADE`, engine `VERIFIED` (backlogit `1.13.0`, commit
`5d47e8d`, CLI surface), selected `cascade`, and recorded pre-mutation evidence
in `docs/closure/evidence/245-S-238-F-close-evidence.json`. Active Ship
checkpoint `checkpoint-20261117-160345.json` preserved the awaiting-approval
state across the per-closure destructive-approval pause and was resolved via
`backlogit checkpoint resolve` at `2026-11-17T17:38:18.2761391Z`.

The Step 0(d) agreement check is recorded as **`agreed`**: the Pre-Mode report
`.backlogit/reconcile/245-S-pre-20261117T160500Z.md` was authored inside the
lock hold on `.backlogit/queue/245-S.md` (token `58e0da23aa2d7fb2082780fae5e87e3fe2fae0e91d49b254d1072dfc4a68463a`),
compared against `docs/closure/evidence/245-S-238-F-close-evidence.json`, and
its `classifier_verdict` (`CASCADE`) and `qualifying_feature_ids` (`[238-F]`)
equal the Pre-Mode report.

The destructive close (`ProposedAction`: named-shipment cascade archive;
`ActionRisk`: destructive; `ActionResult`: approved, then applied) ran under
explicit per-closure operator confirmation (`Confirmed`) for `245-S` / `238-F`.
After refreshing `--classify-only --replace-pre-close` (`17:33:11.599697Z`),
attached `gsd shipment cascade-close --timeout 2200 --caller-wait 2800` ran
from `2026-11-17T17:33:11.669625Z` to `2026-11-17T17:37:50.983045Z`
(`279.29 s`), and the evidence JSON records `phase: post_close`,
`mutation_state: completed`, `exit_code: 0`, and `postcondition_verdict: pass`.
The file lock was released with its in-memory token before Post-Mode completion;
no force, no pair-lock deletion, no direct `backlogit shipment ship` call, and
no archive restore was used.

All thirteen manifest members (`238-F` and `238.001-T`..`238.012-T`) and the
shipment (`245-S`) are archived. The feature and twelve tasks carry
`archived_status: done`; the shipment carries `archived_status: shipped`. All
task parents remain `238-F`.

Linked-deliberation disposition: **DISPOSITION_COMPLETE**, zero archival calls
(`.backlogit/reconcile/245-S-disposition-20261117T174000Z.md`). Both
`pre_close.linked_deliberation_disposition.entries` and
`post_close.bundle.deliberation_plan.entries` in
`docs/closure/evidence/245-S-238-F-close-evidence.json` are empty
(`applied_count: 0`, `missing_count: 0`, `noop_count: 0`);
`unresolved_references` is empty (`[]`) and zero durable advisories were emitted.
Post-mode returned **PROCEED** (`.backlogit/reconcile/245-S-post-20261117T174000Z.md`);
there are no queue twins or archive deletions.

Mandatory P-020 context compaction (`compact-context target: all`) completed
with status `done`: Stage and Ship session memory files for `245-S` were
archived under `docs/archive/memory/`, replaced with relocation stubs in
`docs/memory/`, and consolidated in
`docs/memory/compacted/2026-11-17-245-s-option1-workflow-efficiency-wave3b-and-stabilization-compacted.md`.

## Review Metrics (Step 6b Compound Checkpoint)

| PR / review / observed head | Source | Class | Severity | Disposition |
|---|---|---|---|---|
| #110 / review `5935570241` / `18eb8b7e` | Thread `4597369891` (`.githooks/pre-push.sh` & `.sh.tmpl` glob expansion on `cache[1]`) | none (shell glob defect) | high | Fixed in `be89d67e`, reply 09:07:04Z (5m44s), resolved |
| #110 / review `5935570241` / `18eb8b7e` | Thread `4597369948` (`internal/ops/verifyrunner_windows.go` explicit `ActiveProcesses==0` quiescence check) | none (concurrency/quiescence defect) | high | Fixed in `be89d67e`, reply 09:07:06Z (5m46s), resolved |
| #110 / review `5935713431` / `be89d67e` | Thread `4597477174` (`.githooks/pre-push.sh` & `.sh.tmpl` newline rejection before `read -r -a`) | none (shell input defect) | high | Fixed in `6a5eaead`, reply 09:15:27Z (3m10s), resolved |
| #110 / review `5935830613` / `6a5eaead` | Body (`PRR_kwDOVWDC_s8AAAABYc2WVQ`, `internal/testgraph/testgraph_test.go:357` misplaced closing brace) | none (test-structure defect) | medium | Fixed in `dcaed6aa`, disposition `IC_kwDOVWDC_s8AAAABnnEsAQ` at 15:53:12Z |

Actionable Copilot round 1 (`5935570241`) was published `2026-11-17T09:01:21Z`;
round 2 (`5935713431`) `2026-11-17T09:12:18Z`; round 3 (`5935830613` /
`PRR_kwDOVWDC_s8AAAABYc2WVQ`) `2026-11-17T09:21:26Z`; and final round 4
(`5941871719` / `PRR_kwDOVWDC_s8AAAABYinEZw` at `dcaed6aa4b80b66cfa830bf52c4210afd7937096`)
`2026-11-17T15:58:27Z` (`0` open issues, `4` resolved, `0` unresolved, `0`
undispositioned body findings).

- **Recurrence rate** (manifestations ÷ distinct findings, per PR):
  `4/4 = 1.00` (zero intra-PR repeats).
- **First-detected phase:** `hosted-review` for all 4 findings (`100%` hosted-review;
  pre-PR multi-persona local review caught and resolved `12` earlier defects
  and captured `4` P-021 C2 follow-ups prior to PR open).
- **Escaped-to-hosted-review count**: `0` documentation/evidence taxonomy findings.
- **Time-to-disposition**: `N/A — not yet disposed` for active `245-S` P-021
  deferred entries `FFB9DD27` (`created_at: 2026-11-17T08:36:47.0430221Z`),
  `D8F3F295` (`created_at: 2026-11-17T08:36:47.3613598Z`), `A5D46E9E`
  (`created_at: 2026-11-17T08:36:47.7066918Z`), and `7F8514CC`
  (`created_at: 2026-11-17T08:36:56.4004944Z`), all retained active in
  `.backlogit/stash.jsonl` for Stage triage. Hosted-review reply latencies:
  `5m44s` / `5m46s` (round 1), `3m10s` (round 2), and `6h31m46s` (round 3 body
  disposition across session resume).
- **Class coverage**: `12/12 (100%)` in
  `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md`.
- **Promotion**: none required (`0/12` taxonomy classes triggered).

## Releasability

**READY** for operational closure, with explicit nonblocking residual risk in
Follow-ups (`FFB9DD27`, `D8F3F295`, `A5D46E9E`, `7F8514CC`). No open
machine-read closure condition exists (`conditions: []`).

### Structured Validator Evidence

| Field | Evidence |
|---|---|
| Surface / adapter / mode | CLI / command / auto, as declared in `.gsd/workspace-profile.yaml` |
| Contract | Required CLI surface, minimum PASS, help smoke required; no manual checkpoints |
| Environment | Repository-root cwd, rebuilt `.bin/gsd.exe` (`1.6.0`), workspace-local/OS TEMP |
| Required probe | `go run ./cmd/gsd --help` and `.\.bin\gsd.exe version --no-update-check`: PASS (`docs/closure/2026-11-17-245-S-runtime-verification.md`) |
| Build and tests | PR #110 passed all 6 CI checks at `dcaed6aa4b80b66cfa830bf52c4210afd7937096` (`ci gate`, `detect code changes`, `markdownlint`, `test`, `pipeline-topology (ambient)`, `copilot-review (P-018)`) plus clean Copilot review (`5941871719`) |
| Closure-time probes | `gsd gate pipeline-topology --phase lifecycle` exit 0; `gsd gate closure-evidence` exit 0; `backlogit sync` Indexed 759 artifacts; `gsd checkpoint scan --json` zero blocking |
| Destructive-action probe | Authorized `gsd shipment cascade-close`: exit 0 (`279.29 s`), `postcondition_verdict: pass` |
| Manual checkpoints | None required |
| Blocked prerequisites | None |
| Runtime verdict | PASS (`docs/closure/2026-11-17-245-S-runtime-verification.md`) |

- **Invariants:** Strict Git changed-file discovery (`DiscoverChangedFilesStrict`),
  docs-only `stash.jsonl` append-only enforcement and `os.OpenRoot` non-blocking
  worktree reads, line-ending preflight `SanitizedGitEnv` and handle-bound
  reads, Windows lock sharing-violation retry and single-link `CaptureFilePreState`,
  release URL/redirect/size hardening, pre-push in-repo `AGENT_TEMP_DIR` and
  `GIT_CEILING_DIRECTORIES` containment, `R1` UTC phase spans, `R6`/`R19`
  six-category classifier and external counter/token authority, and `R4`
  non-vacuous verification runner with Windows Job Object and Linux subreaper
  isolation.
- **Owner / validation window:** repository operator; observe this closure and
  the first subsequent `gsd gate check`, `gsd gate pre-review`,
  `gsd gate line-endings --base main`, and `verify-workspace` run after closure
  PR merge.
- **Monitoring / healthy signals & failure signals:** `verify-workspace` 0 blockers,
  `gsd gate line-endings` 0 violations, `go test ./...` PASS, and clean archive
  postconditions. Any containment error, quiescence failure, or manifest
  checksum drift halts affected operations for operator inspection.
- **Rollback:** operator-approved revert PR using `git revert -m 1` on merge
  commit `b8d0de1c858ddffab6d8fd0f8fe52961eb38e992`.

## Documentation audit

**AUDIT_FINDINGS_RESOLVED** under
`.github/instructions/shipment-documentation-audit.instructions.md`: feature
readiness passed at `18eb8b7ee37525380e5c5cdde473bac81e9f5741` (`AUDIT_CLEAN`)
and `dcaed6aa4b80b66cfa830bf52c4210afd7937096` (out-of-scope follow-ups
`FFB9DD27`, `D8F3F295`, `A5D46E9E`, and `7F8514CC` captured under P-021 C2).
The initial closure candidate tree `93eb6716715906aec8eea0f4e05c30a922ee54f2`
surfaced two corrupted SHA citations, three severity mismatches, and two
advisory completeness gaps, all remediated prior to publication (the closure PR
body carries the final post-fix candidate/HEAD audit verdict).

## Source artifact cleanup

The archived `238-F` declares neither `custom_fields.source_stash_id` nor
`custom_fields.source_deliberation_id`: both outcomes are **none**. As
recorded in `238-F`, Stage already consumed and archived `B99B661D`,
`6EE60109`, `DF95BC45`, `B1F86C75`, `0A2BA2DE`, `6E3E768E`, and `50F5C620`
into `.backlogit/archive/stash.jsonl`, while retaining living trackers
`EF9402A4` (Wave 3B partial) and `A34432A2` (pre-push slice partial) active in
`.backlogit/stash.jsonl`. Ship performed **0 stash archivals and 0
deliberation archivals** at closure.

## Follow-ups

Four deferred entries govern `245-S` out-of-scope review findings in
`.backlogit/stash.jsonl` for Stage triage, alongside retained living trackers
`EF9402A4` and `A34432A2`:

| ID | Current Status | Residual risk / Stage disposition |
|---|---|---|
| `FFB9DD27` | Active in `.backlogit/stash.jsonl` | Harden `Fetch-GitHubReleasePackage` in `scripts/convert-to-gsd.ps1` to fail closed on missing `SHA256SUMS` keys and stage temp artifacts inside workspace containment |
| `D8F3F295` | Active in `.backlogit/stash.jsonl` | Add mutex synchronization to `boundedBuffer` in `internal/ops/exec.go` so `ExecFixedArgv` cannot race on `WaitDelay` expiration |
| `A5D46E9E` | Active in `.backlogit/stash.jsonl` | Align Stage plan-hardening Section 4.3 Strict-Safety `ActionRisk` enum (`low`/`moderate`/`high`/`destructive`) and `ProposedAction`/`ActionResult` fields |
| `7F8514CC` | Active in `.backlogit/stash.jsonl` | Consolidate post-review P2/P3 hardening (`skillrefs.go` `Lstat`/`OpenRoot`, `reviewlock_windows.go` `release()` `sync.Once`/`SameFile`, `caswrite.go` atomic lock write, `line_endings.go` worker cancellation, `ValidateNonVacuousTestRun` consolidation) |
