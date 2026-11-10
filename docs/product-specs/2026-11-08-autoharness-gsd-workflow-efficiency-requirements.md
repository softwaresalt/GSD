---
title: "Autoharness and GSD workflow efficiency and line-ending reliability requirements"
description: "Portable harness-level requirements and measurable acceptance criteria for workflow efficiency, review governance, state ownership, and cross-workspace LF/CRLF reliability."
doc_type: spec
source: "docs/scratch/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md"
date: "2026-11-08"
scope: "standard"
draft_status: "draft"
handoff_status: "deferred"
dark_factory_ready: false
handoff_target: "autoharness/GSD"
source_stash_ids: []
source_research:
  - "docs/evidence/2026-11-08-212-s-workflow-duration-efficacy.md"
schema_version: "1.0"
chunk_strategy: h1-h2-h3
requirement_ids:
  - "R1"
  - "R2"
  - "R3"
  - "R4"
  - "R5"
  - "R6"
  - "R7"
  - "R8"
  - "R9"
  - "R10"
  - "R11"
  - "R12"
  - "R13"
  - "R14"
  - "R15"
  - "R16"
  - "R17"
  - "R18"
  - "R19"
---

## Problem Frame, Desired Outcomes, and Evidence Provenance

### Problem Frame and Desired Outcomes

Multi-agent staging and shipping workflows in the `autoharness` and `GSD` harness ecosystem lose substantial
wall-clock time to avoidable orchestration overhead, unexecutable prose cadence exceptions, bespoke per-task
verification wrappers, dirty-baseline state misattribution, duplicate review churn, and recurring `CRLF`/`LF`
line-ending regressions. We need portable, workspace-agnostic harness requirements (`WHAT` and measurable
acceptance criteria, not `backlogit`-specific product code) that eliminate recurring line-ending failures at
the write and checkout boundaries, enforce pre-claim cadence and state-ownership contracts, bound review and
test overhead without weakening quality gates, and establish truthful phase-level telemetry.

### Self-Contained Evidence Provenance Summary

Because this specification is designed for direct handoff to the external `autoharness/GSD` workspace, all
baseline evidence is summarized self-contained below:

* **Source repository and audit cutoff**: `softwaresalt/backlogit`, audited through `2026-11-08T01:18:13Z` with a post-cutoff continuity observation at `2026-11-08T01:20:35Z` in [2026-11-08-212-s-workflow-duration-efficacy.md](../evidence/2026-11-08-212-s-workflow-duration-efficacy.md) and [212-S-M14-forward-20261108T012035Z.md](../memory/2026-11-08/212-S-M14-forward-20261108T012035Z.md).
* **Historical implementation span vs task windows**: Total wall-clock elapsed time from the first `WORK_STARTED` event (`2026-11-06T00:53:27.093542Z`) to `2026-11-08T01:18:13Z` is `174,285.91s` (`48h 24m 45s`). Nine completed task windows (`WORK_STARTED` to completion) sum to `21,369.15s` (`5h 56m 09s`). These task markers measure wall-clock intervals excluding pre-task harness setup and post-task orchestration; they do not represent active CPU execution or model token consumption and must never be summed with overlapping phase windows.
* **Latest repair tranche (`4h 30m 10s` / `16,210s`)**: Across 11 contiguous non-overlapping phases (`2026-11-07T20:48:03Z` to `2026-11-08T01:18:13Z`), initial `U1h` (`211.014-T`) implementation to first GREEN took `11m 41s` (`701s`, Phase 8), whereas `U1h` review, remediation (`1h 10m 20s` = `4,220s`, Phase 9), and final proof/readiness (`37m 37s` = `2,257s`, Phase 10, recorded in [212-S-U1h-review-readiness.json](../memory/2026-11-08/212-S-U1h-review-readiness.json)) consumed `1h 47m 57s` (`6,477s`, ~`40%` of the tranche). Following the `28m 26s` (`1,706s`) RCA ([2026-11-07-212-s-delivery-blockers-rca.md](../decisions/2026-11-07-212-s-delivery-blockers-rca.md)) and `7m 33s` (`453s`) options selection, upstream orchestration consumed `1h 14m 25s`: Stage planning/review/handoff took `34m 24s` (`2,064s`), Ship intake took `7m 11s` (`431s`), and repair harness/command-guard setup took `32m 50s` (`1,970s`).
* **Measured `212-S` `CRLF` incident vs operator-reported cross-workspace recurrence**: In `212-S`, full-suite Run 5 (`42m 32s` = `2,551.59s`) passed all product tests but failed solely due to `6` tool-owned `CRLF`-encoded JSON files, forcing one extra full-suite rerun in Run 6 (`41m 39s` = `2,499.457864s`). While Runs 5 and 6 combined span `84.19m` (`5,051.05s`), the avoidable cost attributable to missing `LF` preflight in `212-S` is the single extra rerun (`~41m 39s` / `2,499.46s`). Checked native `LF` preflight ran in `20.524s` (`20.52s`, not `2s`), and the native power child check ran in `0.0565s`. Distinct from this single measured `212-S` incident, the operator reports that `CRLF`/`LF` line-ending corruption recurs repeatedly across multiple workspaces and sessions; no unmeasured cross-workspace incident counts are invented here.
* **Unmeasured runs, blocked wait, and verified host hibernation**: Whole-run durations for full-suite Runs 1-3 are unknown (only partial failing-package durations were recorded: CLI `311.753s`, `internal/core` `1,802.354s`, and `internal/core` `1,575.7s`). Run 4 wrapper elapsed time was `61m 26s` wall-clock with lost panic context, followed by `6h 18m 22s` (`22,702.27s`) of blocked operator approval wait. Run 7 (`10h 04m 27s` = `36,266.58s` wall-clock) included `9h 33m 55.6s` (`34,435.56s`) of verified host S4 hibernation alongside `~30m 28s` (`1,828.05s`) of pre-sleep execution, proving it was not 10 hours of active CPU testing.
* **Cadence, state-ownership, and review findings**: Plan prose recorded an operator-approved Option 1 final-only full-suite cadence for `212-S`, but [_ship.agent.md](../../.github/agents/_ship.agent.md) Step 4.6 required an intermediate unfiltered full suite when canonical `open_red` was empty, blocking `U3` (`211.003-T`) admission at `2026-11-08T01:20:35Z` (`9/14` shipment tasks done, original MCP tasks `2/7` done). Earlier scratch cleanup and caller metadata/checkpoint writes also triggered false zero-delta and dirty-tree blocks (including a baseline with `15` tracked modified and `59` untracked preserved artifacts). In a subsequent native protocol proof on `211.015-T` (`U2i`, `bin/_owned9d3d6df3/leaf-gate-result.json`), Ship captured clean `red_baseline_sha = 30908ecb8438c0b3e7fe8bd514fa3680e35d90e5` at `2026-11-08T02:15:59.839021Z` (`preclaim_clean_utc = 2026-11-08T02:18:00.7300371Z`) before claiming `211.015-T`; caller claim execution (`move_item` at `02:18:31.3988657Z` and `WORK_STARTED` confirmation at `02:20:20.658398Z`, `canonical_start_count = 1`) modified tracked `.backlogit/hooks_queue.jsonl` and `.backlogit/queue/211.015-T.md` before leaf dispatch; the read-only `build-feature` Step 0.5 leaf then passed repo-wide compile (`go test -run=^$ -count=1 ./...`, exit `0`, `02:27:06.1455215Z`--`02:28:26.8778480Z`) and confirmed named `U3`-`U7` assertion `RED` (`go test -count=1 -run '^TestU2i_' ./internal/cli`, exit `1`, `02:28:26.8782315Z`--`02:28:30.8978893Z`) while changing neither file (`leaf_repository_delta = false`, pre/post-leaf file hashes identical), yet Step 0.5b failed at `02:28:38.0265007Z` with `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` (`accepted = false`) because the pre-claim baseline union included the caller's own claim writes. Multi-agent review caught `3` real C1 defects (readiness ownership/summary retention, non-vacuous `LF` verification vs `[no tests]`, and reparse-ancestor symlink/junction containment), but invalid helper evidence, a missing Anchor `ACK`, and duplicate file reads across standard personas and the 3-model adversarial pool caused avoidable churn.

### Provenance Citation Integrity Note

Two commit citations in the source evidence phase table
([2026-11-08-212-s-workflow-duration-efficacy.md](../evidence/2026-11-08-212-s-workflow-duration-efficacy.md))
are mismapped: Phase 4 Ship intake at `2026-11-07T22:05:37Z` corresponds to commit `fabf0046` (not
`5f91f25f`), and the Phase 6 `U1g` fix corresponds to commit `5f91f25f` (not `25421faa`, which is the first
`U1h` commit). Downstream planning must rely on UTC timestamps and native proof receipts rather than
unverified prose commit labels, directly motivating `R17`.

## Normative Requirements

| ID | Priority | Level | Capability Area | Summary |
| --- | --- | --- | --- | --- |
| `R11` | `P0` | `MUST` | Line-Ending Reliability | Canonical managed-text policy (`LF` + `UTF-8` no BOM) with explicit artifact/adapter exceptions |
| `R12` | `P0` | `MUST` | Line-Ending Reliability | Deterministic atomic write-boundary producer contract across all shells, tools, and generators |
| `R13` | `P0` | `MUST` | Line-Ending Reliability | Git checkout/index/worktree byte alignment and on-disk byte hashing without global Git mutation |
| `R14` | `P0` | `MUST` | Line-Ending Reliability | Fast non-mutating newline/encoding preflight before expensive gates (`<= 30s` provisional target) |
| `R15` | `P0` | `MUST` | Line-Ending Reliability | Safe workspace migration preview, containment bounds, rollback backups, and idempotent `install`/`tune` |
| `R16` | `P0` | `MUST` | Line-Ending Reliability | Cross-platform newline regression matrix across OS, shells, `core.autocrlf`, and payload types |
| `R2` | `P0` | `MUST` | Cadence and Gate Contract | Pre-approval/pre-claim plan, cadence, and executor gate simulation with truthful `RED`/`GREEN` proofs |
| `R5` | `P0` | `MUST` | Owned Execution State | Baseline partitioning for caller/owned/preserved files (`15` tracked, `59` untracked regression case) |
| `R6` | `P0` | `MUST` | Verification Launcher | Immutable verification launcher with external counter/token authority and non-consuming prelaunch gates |
| `R1` | `P1` | `MUST` | Workflow Telemetry | Machine-readable UTC phase/command/reviewer spans with explicit `unknown` active time and no double-counting |
| `R3` | `P1` | `MUST` | Review Governance | Deduplicated review coverage matrix preserving `>= 3` models/personas, upfront `ACK`/fingerprint checks |
| `R4` | `P1` | `MUST` | Verification Harness | Reusable workspace-adapted test harness with non-vacuous commands, stable proof schemas, panic visibility |
| `R9` | `P1` | `MUST` | Cost-Aware Testing | Cheap preflight ordering, per-test histograms, governed parallelism experiments, unweakened full CI gates |
| `R17` | `P1` | `MUST` | Evidence and Provenance | Single canonical summary with compact receipts and automated commit/timestamp/scope citation validation |
| `R19` | `P1` | `MUST` | Autonomous Recovery | Deterministic fault classification, bounded remediation, no 4th same-error retry, fail-closed safety |
| `R7` | `P2` | `SHOULD` | Capability and Tool Reuse | Phase-scoped tool metadata/health projections, root/index security retention, no rebind/retry spam |
| `R8` | `P2` | `SHOULD` | Host-Aware Execution | Thread-scoped temporary idle-inhibition adapter, verified suspension accounting, preserved wall budgets |
| `R10` | `P2` | `SHOULD` | Progress Accounting | Separate original deliverables (`2/7`) from added workflow/harness tasks (`9/14` or `9/15` aggregate) |
| `R18` | `P2` | `SHOULD` | Benchmarking and Rollout | Reference workloads, `P50`/`P95` baselines, `<= 5%` provisional instrumentation overhead, experiment targets |

### P0 First-Class System Feature: Recurring Line-Ending and Encoding Reliability (R11-R16)

* **R11 (Canonical Managed-Text Policy -- P0, MUST)**:
  * *Normative requirement*: The harness `MUST` enforce a canonical managed-text policy defaulting to `LF` (`0x0A`) line endings, `UTF-8` encoding without BOM, and a single trailing newline across all
    harness-managed text files, parameterized per workspace artifact class and language adapter. The policy `MUST` honor explicit format exceptions where `CRLF` is required (such as Windows `.bat` and `.cmd`
    scripts) and `MUST` exclude binary files, raw stdout/stderr captures, golden test snapshots, cryptographic digest inputs, and escaped payload strings from text normalization.
  * *Rationale*: Recurring `CRLF` drift across multiple workspaces and the `41m 39s` extra full-suite rerun in `212-S` stem from inconsistent text defaults and unmodeled format exceptions.
  * *Testable acceptance criteria*: A machine-readable policy manifest classifies every workspace path as `managed-lf`, `managed-crlf-exception`, `unmanaged`, or `binary-raw`; policy unit tests verify `0` byte
    mutations on binary/raw/digest fixtures and exact exception handling for `.bat`/`.cmd`.
* **R12 (Deterministic Write-Boundary Producer Contract -- P0, MUST)**:
  * *Normative requirement*: Every harness producer--including `install`, `tune`, template renderers, agent file writers, MCP tools, CLI commands, hooks, memory writers, checkpoints, evidence receipts, metadata
    serializers, and code/doc generators--`MUST` write through a shared, central atomic write-boundary contract that emits canonical `UTF-8` without BOM and `LF` bytes (unless exempted by `R11`) identically
    across `PowerShell 5.1`, `PowerShell 7+`, `Python`, `Go`, and `Node.js`, without introducing broad third-party runtime dependencies.
  * *Rationale*: Preventing `CRLF` injection at the producer write boundary eliminates downstream remediation churn caused by host-default text writers (such as PowerShell `Set-Content` or OS-dependent newline
    serializers).
  * *Testable acceptance criteria*: Producer contract tests invoked under `PowerShell 5.1`, `PowerShell 7+`, `Python`, `Go`, and `Node.js` on Windows and Linux produce identical SHA-256 file digests with `0`
    `0x0D0A` sequences and `0` `0xEFBBBF` BOM headers across all managed JSON, YAML, and Markdown outputs.
* **R13 (Git Checkout, Index, and Worktree Byte Alignment -- P0, MUST)**:
  * *Normative requirement*: Harness install, tune, and preflight workflows `MUST` align producer rules with repository `.gitattributes`, `.editorconfig`, and language formatters, explicitly reporting effective
    `core.autocrlf` and `core.eol` interactions without modifying global or system Git configuration. All harness file hashes and provenance receipts `MUST` be computed from actual on-disk file bytes rather
    than `LF`-normalized in-memory strings.
  * *Rationale*: Fixing file writers alone fails if subsequent `git checkout` or worktree operations reintroduce `CRLF` due to `.gitattributes` gaps or `core.autocrlf=true`, or if string-level hashing masks
    on-disk `CRLF` bytes.
  * *Testable acceptance criteria*: Simulated checkout and worktree refresh tests with `core.autocrlf` set to `true`, `false`, and `input` report effective Git attributes accurately, mutate `0` global Git
    settings, detect on-disk `CRLF` byte hash mismatches immediately, and reintroduce `0` `CRLF` bytes on checkout.
* **R14 (Fast Non-Mutating Newline and Encoding Preflight -- P0, MUST)**:
  * *Normative requirement*: The harness `MUST` execute a non-mutating newline and encoding preflight before expensive builds, full-suite tests, multi-agent reviews, and commits, outputting structured
    path-level classifications (`expected` vs `actual`), `LF`/`CRLF`/mixed-newline/BOM counts, and offending byte offsets while suppressing false positives on uncached, tool-managed, raw, or binary paths.
    Preflight `MUST NOT` silently normalize files and `MUST` fail closed on vacuous (`[no tests]`) execution. Cached validation of `~1,690` managed files in `<= 30s` (measured baseline `20.524s`) `SHOULD` be
    tracked as a provisional benchmark target to confirm during planning rather than a cross-workspace SLA.
  * *Rationale*: Running a `42m 32s` full test suite before checking `6` tool-owned JSON files for `CRLF` wasted `41m 39s` in Run 6, while an earlier vacuous `[no tests]` check masked missing coverage.
  * *Testable acceptance criteria*: Preflight detects seeded `CRLF`, mixed `LF`/`CRLF`, missing EOF newline, and UTF-8 BOM files with `100%` recall and `0` file modifications, rejects `[no tests]` runs as
    non-zero failures, and records elapsed scan duration against the provisional `<= 30s` (`~1,690`-file) benchmark target.
* **R15 (Safe Workspace Adoption, Migration, and Idempotent Tuning -- P0, MUST)**:
  * *Normative requirement*: When adopting or migrating an existing workspace, the harness `MUST` generate an inventory and diff preview, enforce ownership, workspace-root, and reparse-point containment bounds,
    and require explicit operator approval before broad line-ending rewrites. Migration `MUST` preserve original file bytes/metadata in verifiable rollback backups, isolate formatting changes from functional
    code hunks, never rewrite archived items, historical checkpoints, or raw-digest fixtures, and guarantee that repeated `install` and `tune` runs are idempotent with zero byte churn.
  * *Rationale*: Unbounded in-place normalization risks corrupting historical checkpoint digests, crossing symlink/junction boundaries, or polluting functional PR diffs.
  * *Testable acceptance criteria*: Running `install` and `tune` twice consecutively produces `0` modified files on the second run; migration dry-run mutates `0` files, blocks symlink/junction escapes, leaves
    archive/checkpoint/raw-digest paths untouched, and restores exact original SHA-256 digests on rollback.
* **R16 (Cross-Platform Newline Regression Matrix -- P0, MUST)**:
  * *Normative requirement*: The harness repository `MUST` enforce an automated cross-platform newline regression matrix covering Windows and Linux (`SHOULD` include macOS where available), `PowerShell 5.1` and
    `PowerShell 7+`, `core.autocrlf` (`true`, `false`, `input`), explicit `CRLF` format exceptions, text stdout vs raw byte streams, JSON escaped newline literals (`\n` and `\r\n`), template rendering, MCP/CLI
    writes, repeated `install`/`tune` cycles, EOF newline rules, BOM detection, and mixed line endings.
  * *Rationale*: Line-ending regressions recur across workspaces whenever a single shell, Git setting, or JSON serialization path is untested.
  * *Testable acceptance criteria*: Matrix CI suite passes across all configured OS/shell/`autocrlf` combinations, proving `0` format-only diffs after full write/commit/checkout round-trips and `0` mutations to
    unmanaged or raw fixture files.

### P0 Core Execution, Cadence, and State-Custody Controls (R2, R5, R6)

* **R2 (Pre-Approval Cadence and Executor Gate Compatibility -- P0, MUST)**:
  * *Normative requirement*: Stage and Ship `MUST` validate plan, test-cadence, and executor gate compatibility before plan approval and before shipment claim by simulating task admission, wave deferral, and
    closing prerequisites against the canonical `open_red` set and green-maker mappings. Unexecutable prose approvals `MUST` be rejected at plan-review time; task execution `MUST` require a genuine compiling
    assertion `RED` proof and truthful green-maker/closing evidence, with no fake `RED`/`PASS` records and no skipped mandatory final gates.
  * *Rationale*: In `212-S`, Option 1 final-only full-suite cadence was approved in prose, but Ship Step 4.6 required an intermediate full suite when `open_red` was empty, blocking `U3` after `34m 24s` of Stage planning.
  * *Testable acceptance criteria*: Pre-approval validator deterministically rejects plans where deferred full-suite waves lack machine-readable `open_red` / green-maker linkages, and executor gate tests reject
    non-compiling or vacuous `RED` receipts and synthetic `PASS` overrides.
* **R5 (Owned Execution State and Baseline Partitioning -- P0, MUST)**:
  * *Normative requirement*: The harness `MUST` partition workspace state into task-leaf owned paths, caller-owned operational paths (status, hook, memory, and checkpoint writes), and pre-existing preserved
    tracked/untracked artifacts. It `MUST` validate explicit path lists, secret patterns, and custody ownership, forbid blanket staging (`git add -A` or `git add .`) or blanket worktree discards, retain the
    pre-claim commit reference (`red_baseline_sha` / `exempt_baseline_sha`) for commit-history accounting while capturing a separate immediate pre-dispatch working-tree/index state snapshot (per-path content
    hashes and staged/unstaged/untracked state recorded after caller claim/bookkeeping writes complete and immediately before leaf dispatch, or an equivalent implementation-neutral two-point state boundary),
    and evaluate leaf delta gates against the leaf's own execution window (`pre_dispatch_state -> post_leaf_state`) without path-blanket waivers, skipping tracked paths, or silently shifting the commit baseline.
    Any unauthorized leaf write, deletion, staging, or untracked creation -- including a further leaf modification to a path already modified by the caller during claim/bookkeeping -- `MUST` fail closed.
  * *Rationale*: Unpartitioned dirty worktrees and temporal conflation between pre-claim `HEAD` capture and post-claim leaf dispatch caused false zero-delta and dirty-tree blocks during `212-S` (proven on
    `211.015-T` at `30908ecb` in `bin/_owned9d3d6df3/leaf-gate-result.json`, where caller claim mutated `.backlogit/hooks_queue.jsonl` and `.backlogit/queue/211.015-T.md` before a zero-write read-only leaf
    ran and triggered a false `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` halt), while loose staging or path-exclusion waivers would risk missing genuine leaf mutations on caller-touched files.
  * *Testable acceptance criteria*: (1) Regression test seeded with `15` tracked modified and `59` untracked preserved baseline artifacts plus concurrent caller memory/checkpoint writes passes read-only and
    scoped-write leaf tasks with `0` false attributions and `100%` detection of any unauthorized leaf mutation (`+1` modified, deleted, staged, or untracked file); and (2) in the `211.015-T` pre-claim baseline +
    caller-claim counterexample (caller modifies tracked `.backlogit/queue/<task_id>.md` and `.backlogit/hooks_queue.jsonl` after pre-claim `HEAD` capture and before leaf dispatch), a read-only leaf that writes
    `0` bytes passes (`0` false `RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` halts), whereas a leaf that subsequently mutates even `1` byte of `.backlogit/queue/<task_id>.md`, `.backlogit/hooks_queue.jsonl`, or any
    other tracked/staged/untracked path after the immediate pre-dispatch snapshot is `100%` rejected (`RED_DELIVERABLE_DELTA_OUT_OF_SURFACE` or `RED_DELIVERABLE_PRODUCTION_DELTA_REFUSED`).
* **R6 (Immutable Verification Launcher and External Counter Authority -- P0, MUST)**:
  * *Normative requirement*: All verification gates `MUST` run through a stable, immutable launcher governed by externally issued, data-driven `HEAD`, scope, capability-token, ordinal, and attempt-counter
    authority. Prelaunch discovery, environment, or `LF` preflight failures `MUST` preserve failure evidence without decrementing full-suite test allowances; per-run source-tree copying and manual token/receipt
    rituals `MUST` be eliminated; replay or `HEAD`/scope mismatches `MUST` fail closed; and failure counters `MUST` persist across agent handoffs and model restarts.
  * *Rationale*: `212-S` spent `32m 50s` building custom command guards and observer scaffolding, and prelaunch/environment faults must not burn bounded full-suite retry budgets or reset across sessions.
  * *Testable acceptance criteria*: Launcher rejects replayed tokens or mismatched `HEAD` SHAs with a non-zero exit code, preserves monotonically increasing counters across simulated process/model restarts, and
    leaves full-suite retry counters unchanged when prelaunch `LF` or discovery checks fail.

### P1 Observability, Review Governance, Verification Harness, and Recovery (R1, R3, R4, R9, R17, R19)

* **R1 (Machine-Readable UTC Phase and Command Spans -- P1, MUST)**:
  * *Normative requirement*: The harness `MUST` emit machine-readable UTC telemetry spans for `intake`, `planning`, `harness`, `implementation`, `tests`, `reviews`, `remediation`, `coordination`, `blocked`, and
    `suspended` states, recording command/reviewer IDs, Git `HEAD`, scope, and elapsed durations. Unmeasured active CPU or token time `MUST` be recorded explicitly as `unknown`, wall-clock elapsed time `MUST
    NOT` be reported as CPU/model-active time, and overlapping task markers `MUST NOT` be summed into contiguous phase totals.
  * *Rationale*: Accurate bottleneck targeting requires separating active test/review execution from `6h 18m 22s` approval waits, `9h 33m 55.6s` host hibernation, and overlapping `WORK_STARTED` task windows.
  * *Testable acceptance criteria*: Telemetry schema validator confirms contiguous non-overlapping phase totals equal the tranche span (`0s` overlap error), labels missing active CPU/token metrics as `unknown`,
    and records `HEAD` and reviewer/command IDs on `100%` of emitted spans.
* **R3 (Efficient Review Coverage Matrix and Upfront ACK Validation -- P1, MUST)**:
  * *Normative requirement*: Multi-agent review orchestration `MUST` maintain a coverage matrix that deduplicates redundant file reads across standard personas and the adversarial pool while preserving
    requested independent `>= 3` model and persona coverage. Before accepting any reviewer output, the harness `MUST` validate source fingerprints, EOF `ACK` tokens, leaf-depth bounds, and read-scope
    compliance; scope re-review cycles strictly to affected surfaces under bounded cycle budgets; and record per-reviewer findings yield without mandating a single model provider or quietly dropping
    standard/adversarial gates.
  * *Rationale*: `U1h` review and remediation took `1h 47m 57s` (~`40%` of the tranche); while catching `3` real C1 defects, missing Anchor `ACK` formatting and duplicate full-file reads caused avoidable rework.
  * *Testable acceptance criteria*: Review preflight rejects malformed/missing EOF `ACK` or stale source-fingerprint payloads within `<= 5s` before synthesis, preserves `>= 3` distinct model routes on
    adversarial runs, scopes cycle-2 re-reviews to changed files/neighbors, and logs findings yield (`true_positive`, `duplicate`, `invalid_evidence`).
* **R4 (Reusable Workspace Verification Harness and Proof Schemas -- P1, MUST)**:
  * *Normative requirement*: The harness `MUST` provide reusable language- and workspace-adapted test/verification runners with named non-vacuous commands and versioned proof schemas, replacing per-task custom
    wrappers. Runners `MUST` enforce bounded log retention, native exit-code propagation, child-process tree ownership/cleanup, source-tree digest binding, and full panic/stack-trace visibility.
  * *Rationale*: Run 4 (`61m 26s` wrapper time) lost panic context inside a custom wrapper, and per-task proof scaffolding consumed `32m 50s` in Phase 5.
  * *Testable acceptance criteria*: Standard runner captures seeded child-process panics and non-zero exits with `100%` stack-trace fidelity, terminates orphaned child processes on timeout/cancel, and emits
    schema-valid JSON receipts bound to the active tree digest.
* **R9 (Cost-Aware Test Planning, Preflight Ordering, and Suite Governance -- P1, MUST)**:
  * *Normative requirement*: Execution workflows `MUST` run fast environment, `LF`/encoding, state-ownership, and contract preflights before expensive compile, test, or review gates, collect per-test timing
    histograms (targeting long packages such as `24-30m` suites), and support governed, isolated package-parallelism experiments. Full-suite pre-merge and required CI gates `MUST` remain mandatory; partial or
    cached composite `PASS` results `MUST NOT` mask failures; and unapproved test skips, build tags, or timeout increases `MUST` be rejected.
  * *Rationale*: Ordering cheap preflights ahead of `24-42m` test suites prevents wasted runs, while per-test histograms enable safe optimization of `internal/core` (`1,575.7s-1,802.35s`) without weakening gate
    integrity.
  * *Testable acceptance criteria*: Gate scheduler aborts before test compilation when any preflight fails, exports per-test duration histograms (`P50`/`P90`/`P99`) after test runs, and fails closed if any test
    skip, tag filter, or timeout increase lacks an explicit signed operator waiver.
* **R17 (Lean Verifiable Evidence and Citation-Integrity Provenance -- P1, MUST)**:
  * *Normative requirement*: Each workflow milestone `MUST` emit a single canonical summary linked to compact structured receipts rather than repetitive `> 20 KB` prose reports, raw transcripts, or unredacted
    secrets. An automated provenance check `MUST` verify that every cited commit SHA, UTC timestamp, event sequence, and independent-model claim matches the underlying git history and signed receipt scope
    before publication.
  * *Rationale*: Manual prose transcription mismapped commit citations (`fabf0046` vs `5f91f25f` and `5f91f25f` vs `25421faa`) and produced sprawling redundant narrative artifacts.
  * *Testable acceptance criteria*: Provenance linter cross-checks all commit SHAs and UTC timestamps against `git log` and JSON receipts, failing closed on mismapped citations, secret patterns, or unbacked
    reviewer model claims.
* **R19 (Bounded Autonomous Recovery and Deterministic Fault Classification -- P1, MUST)**:
  * *Normative requirement*: The harness `MUST` classify execution failures into `business_logic_red`, `harness_defect`, `env_prelaunch_fault`, `lock_or_permission_conflict`, `state_ownership_violation`, and
    `policy_or_cadence_block`, routing each to a bounded owned remediation or operator escalation while preserving original error artifacts and counters. Ordinary pre-authorized safe commits `MUST NOT` trigger
    repetitive approval prompts, whereas destructive actions, scope expansion, missing authority, high-confidence blockers, or a 4th consecutive same-error attempt `MUST` fail closed without blanket retry
    waivers.
  * *Rationale*: Unclassified failures cause either premature operator stalls on routine steps or unproductive retry loops on structural policy blocks.
  * *Testable acceptance criteria*: Fault classifier maps seeded failure fixtures to the `6` canonical categories with `100%` accuracy, halts deterministically before a 4th identical error attempt, and blocks
    unauthorized destructive/scope-expanding actions (`100%` refusal rate).

### P2 Capability Reuse, Host-Aware Execution, Progress Accounting, and Benchmarking (R7, R8, R10, R18)

* **R7 (Phase-Scoped Capability Metadata and Tool Health Reuse -- P2, SHOULD)**:
  * *Normative requirement*: Agents `SHOULD` cache and reuse capability-pack declarations, MCP tool schemas, and health status within a phase using compact context projections while retaining mandatory
    workspace-root containment and index-freshness checks. An empty dynamic tool-search response `MUST NOT` be treated as tool unavailability when the declared tool surface is already loaded in the session;
    degraded mode `MUST` be logged once per transition without rebind or retry spam.
  * *Rationale*: Repeatedly probing and re-serializing full tool catalogs across sub-steps inflates prompt context and latency.
  * *Testable acceptance criteria*: Phase traces show at most `1` health/metadata probe per tool surface per phase (plus required index-freshness syncs), `0` false `TOOL_UNAVAILABLE` halts when loaded tools
    return empty search hits, and `0` duplicate rebind retries.
* **R8 (Host-Aware Bounded Execution and Suspension Accounting -- P2, SHOULD)**:
  * *Normative requirement*: The harness `SHOULD` provide an optional platform adapter that acquires and releases temporary idle-sleep inhibition on the same OS thread across all normal, cancellation, and
    panic/error exit paths. Telemetry `MUST` distinguish verified OS suspension/hibernation intervals from unexplained polling gaps, preserve active wall-clock execution budgets without deducting unverified
    poll gaps, never mutate permanent global host power settings, and never claim software inhibition prevents manual sleep or S4 hibernation.
  * *Rationale*: Run 7 spanned `10h 04m 27s` wall-clock because of `9h 33m 55.6s` of host S4 hibernation (`~30m 28s` pre-sleep execution), which would falsely exhaust wall-clock budgets if misclassified as
    active execution.
  * *Testable acceptance criteria*: Platform adapter tests verify same-thread handle release on normal exit, timeout, and forced exception (`0` leaked inhibition handles or global power profile mutations), and
    duration calculators subtract only OS-verified suspend intervals from active runtime budgets.
* **R10 (Deliverable vs Overhead Progress Accounting -- P2, SHOULD)**:
  * *Normative requirement*: Status reports, shipment manifests, and handoff summaries `SHOULD` report original product/feature deliverables separately from added prerequisite, harness, or workflow-repair
    tasks, alongside critical-path blockers, blocker ages, remaining retry/review budgets, and the next concrete action. Aggregate task counts `MUST NOT` be presented as feature completion percentage when
    original deliverables remain incomplete.
  * *Rationale*: Reporting `9/14` (`64.3%`) or `9/15` (`60%`) total shipment tasks done obscured that only `2/7` (`28.6%`) original MCP deliverables were complete while `U3` was blocked.
  * *Testable acceptance criteria*: Progress renderer outputs distinct `original_deliverables_done` (`2/7`) and `support_or_repair_tasks_done` (`7/7`) fields plus blocker age and next action, failing validation
    if aggregate task ratios are labeled as feature completion.
* **R18 (Reference Workload Benchmarking and Rollout Validation -- P2, SHOULD)**:
  * *Normative requirement*: Before and after rolling out harness changes, `autoharness/GSD` `SHOULD` benchmark `P50` and `P95` phase, command, and review overhead across reproducible reference workloads while
    tracking review finding coverage and correctness. Instrumentation and preflight overhead `SHOULD` stay within a provisional target of `<= 5%` of phase runtime (to be confirmed during planning), and
    candidate phase timeboxes `MUST` be treated strictly as experiment targets that trigger progress telemetry rather than unsafe auto-`PASS` waivers.
  * *Rationale*: Efficiency improvements must be proven quantitatively without degrading defect detection (such as the `3` C1 findings caught in `U1h`).
  * *Testable acceptance criteria*: Benchmark report records baseline vs post-change `P50`/`P95` phase durations, verifies instrumentation overhead against the provisional `<= 5%` target, and confirms `0`
    automatic quality-gate bypasses when an experiment timebox is exceeded.

## Success Criteria and Benchmark Targets

### Normative Delivery Success Criteria

* **Zero recurring `CRLF` test or diff regressions**: Across all managed text artifacts (`R11`-`R16`), write-boundary producers and Git checkout workflows introduce `0` unexpected `CRLF` or BOM bytes and trigger `0` extra full-suite reruns due to line endings.
* **Pre-claim cadence and baseline integrity**: `100%` of cadence mismatches (`R2`) and unauthorized leaf mutations against dirty baselines (`R5`, including the `15` tracked / `59` untracked preserved-artifact case) are caught before shipment claim or task completion.
* **Unweakened verification and review efficacy**: Review deduplication and preflight checks (`R3`, `R9`, `R14`) eliminate vacuous `[no tests]` passes and malformed `ACK` rework while preserving `>= 3` independent model coverage and full pre-merge CI gates.

### Provisional Benchmark and Experiment Targets

The quantitative figures below are **provisional benchmark and experiment targets** requiring operator/owner
confirmation during `autoharness/GSD` planning, not established cross-workspace SLAs:

| Metric or Phase | `212-S` Measured Baseline | Provisional Target | Classification |
| --- | --- | --- | --- |
| Cached `LF`/encoding preflight (`~1,690` managed files) | `20.524s` (`U1h` child receipt) | `<= 30s` | Provisional benchmark target (`R14`) |
| Telemetry and preflight instrumentation overhead | Unmeasured as isolated ratio | `<= 5%` of phase runtime | Provisional overhead target (`R18`) |
| Stage scope, plan, review, and handoff (post-RCA) | `34m 24s` (`2,064s`) | `<= 15m` | Experiment target (`R18`), not SLA |
| Repair harness and command-guard setup | `32m 50s` (`1,970s`) | `<= 10m` | Experiment target (`R18`), not SLA |
| Task review, remediation, and readiness (`U1h` Phases 9-10) | `1h 47m 57s` (`6,477s`) | `<= 20m` | Experiment target (`R18`), not SLA |
| Sequential task-to-task handoff transition | `03m 36s` (`216s`) | `<= 2m` | Experiment target (`R18`), not SLA |

## Scope Boundaries

### In Scope

* Portable harness-level requirements (`R1`-`R19`) for `autoharness` and `GSD` covering producer write boundaries, Git newline alignment, fast preflights, safe workspace migration, cadence/gate simulation, baseline state partitioning, review coverage efficiency, telemetry spans, and bounded recovery.
* Self-contained provenance mapping from the `softwaresalt/backlogit` `212-S` duration and efficacy audit (`2026-11-08T01:18:13Z` cutoff).

### Out of Scope and Non-Goals

* Modifying `backlogit` application source code, tests, templates, `.gitignore`/`.git/info/exclude`, or active `212-S` shipment execution state in this session.
* Prescribing internal `autoharness/GSD` package layouts or implementation architecture (`HOW`), which belongs to downstream `impl-plan` and `deliberate` workflows in the target workspace.
* Mutating global or system Git configurations (`git config --global`), permanent OS power profiles, or weakening mandatory full-suite pre-merge/CI quality gates.
* Automatically generating implementation plans, creating backlog items, claiming shipments, or activating dark-factory execution (`dark_factory_ready: false`).

## Key Decisions and Assumptions

### Key Decisions

* **Line-ending reliability elevated to P0 system feature (`R11`-`R16`)**: Because `CRLF`/`LF` drift is both an operator-reported recurring multi-workspace pain point and the direct cause of a measured `41m 39s` full-suite rerun in `212-S`, producer write boundaries, Git checkout alignment, preflight gating, safe migration, and cross-platform matrix testing are grouped as the highest-priority (`P0`) architectural capability.
* **Strict separation of measured facts, operator reports, and provisional targets**: Single-workspace `212-S` measurements are never extrapolated into invented cross-workspace incident counts, wall-clock task markers are never treated as active CPU/token usage, and candidate phase timeboxes (`15m`/`10m`/`20m`/`2m`) are explicitly bounded as non-waiving experiment targets.
* **Caller-specified scratch destination overrides default product-spec path**: Per explicit operator instruction, this artifact is persisted at `docs/scratch/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md` with `handoff_status: deferred` and `draft_status: draft`.

### Assumptions

* The target `autoharness/GSD` workspace controls the shared template, installer, tuner, hook, and agent instruction surfaces consumed across downstream repositories.
* Downstream repositories may operate on Windows, Linux, or macOS with mixed developer settings (`core.autocrlf` set to `true`, `false`, or `input`) that the harness cannot override globally.
* Existing active workspaces contain historical archives, checkpoints, and dirty baseline files that must remain byte-intact during harness upgrades unless the operator approves an explicit migration preview.

## Outstanding Questions

### Resolve Before Planning

* **Managed-text exception catalog approval (`R11`, `R15`)**: Which exact file extensions and directory globs beyond Windows `.bat`/`.cmd` (for example `.ps1` under Windows PowerShell 5.1 authenticode constraints, `.sln`, or `.vcxproj`) require `managed-crlf-exception` status in the default `autoharness/GSD` policy table?
* **External counter and token authority storage seam (`R6`)**: Should the immutable verification launcher persist monotonic attempt counters and capability tokens in the workspace's local SQLite/state store, a signed append-only ledger, or an MCP daemon surface?
* **Provisional benchmark target sign-off (`R14`, `R18`)**: Does the `autoharness/GSD` owner approve the provisional targets (`<= 30s` cached `LF` preflight for `~1,690` files, `<= 5%` instrumentation overhead, and the `15m`/`10m`/`20m`/`2m` phase experiment targets) for initial rollout gating?

### Deferred to Planning

* **Shared write-boundary adapter packaging (`R12`)**: How to structure the minimal zero-dependency atomic `LF` writer helpers across `PowerShell 5.1/7`, `Python`, `Go`, and `Node.js` scripts within `autoharness` templates.
* **Review coverage matrix graph algorithm (`R3`)**: How to partition file-neighborhood context across standard personas and the `>= 3` adversarial models to minimize duplicate token reads while guaranteeing full diff coverage.
* **Per-test histogram runner adapters (`R9`)**: How to normalize `go test -json`, `pytest`, `cargo test`, and `vitest`/`jest` timing outputs into a single histogram schema for package-parallelism evaluation.

## Handoff Notes

* **Current state**: `draft_status: draft`, `handoff_status: deferred`, `dark_factory_ready: false`. Explicit operator review of this draft is requested before promotion.
* **Next step upon operator approval**: Copy `docs/scratch/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md` into the `autoharness/GSD` workspace, resolve the three items under **Resolve Before Planning**, and pass the approved specification to `impl-plan` (and `deliberate` where architectural trade-offs arise). Do not auto-create backlog tasks or trigger dark-factory execution from this draft.
