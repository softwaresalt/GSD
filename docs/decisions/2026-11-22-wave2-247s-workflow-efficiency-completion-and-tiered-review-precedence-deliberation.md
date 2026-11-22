---
title: "Wave 2 Deliberation: Workflow Efficiency Completion (EF9402A4 R2/R3/R7-R10/R12/R17/R18) and Deterministic Tiered Review-Gate Precedence (B2E20BBF)"
description: "Stage dark-factory deliberation for Feature 240-F / Shipment 247-S completing all remaining EF9402A4 normative requirements (R2, R3, R7, R8, R9, R10, R12 Python/Node.js, R17, R18) alongside B2E20BBF deterministic two-tier review-gate precedence (Tier A behavioral/TDD/BDD gates ahead of Tier B single-pass semantic/prose consistency gates)."
topic: "How should GSD deliver 100% of remaining EF9402A4 requirements (R2, R3, R7, R8, R9, R10, R12 Python/Node.js, R17, R18) together with B2E20BBF deterministic review-gate tiering (Tier A behavioral/TDD/BDD first vs Tier B bounded single-pass semantic/prose) in Feature 240-F / Shipment 247-S within <= 3 files per task and zero inter-task or foreign-file overlap?"
depth: "deep"
decision_status: "decided"
promoted_to: "plan"
doc_type: "decision"
date: "2026-11-22"
source_stash:
  - "EF9402A4"
  - "B2E20BBF"
linked_artifacts:
  - "docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md"
  - "docs/plans/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-plan.md"
  - "docs/reviews/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-plan-review.md"
  - "docs/closure/246-S-239-F-post-merge-closure.md"
  - "docs/decisions/2026-11-16-option1-workflow-efficiency-wave3b-and-post244s-stabilization-deliberation.md"
  - "docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md"
tags:
  - "ef9402a4"
  - "b2e20bbf"
  - "240-f"
  - "247-s"
  - "review-tier-precedence"
  - "cadence-simulation"
  - "suite-governance"
  - "provenance-linter"
  - "sleep-inhibition"
  - "r12-python-node"
  - "p-021"
---

# Wave 2 Deliberation: Workflow Efficiency Completion (`EF9402A4`) and Deterministic Tiered Review-Gate Precedence (`B2E20BBF`)

## 1. Context, Problem Frame, and P-021 Intake Reconciliation

With Wave 1 Track A (`246-S` / `239-F`) merged to `main` via PR `#114` (`merge_commit_sha: 982dd209bfe01a38e9d57eb784ca111343bba839`, final reviewed feature HEAD `c2d2faa531004092dbfdad8768b88abaeec38f6f`) and operationally closed with `closure_status: READY`, `compaction_status: done`, and `conditions: []` in `docs/closure/246-S-239-F-post-merge-closure.md`, the `DARK_MODE_ACTIVE` (`P-017`, Wave 2 / Option 1 Track B) pipeline advances to **Feature `240-F` / Shipment `247-S`** (to be wired at Step 5 assembly with an explicit `blocks` dependency onto `246-S`).

Wave 2 addresses two synergistic high-priority stash intakes:

1. **`B2E20BBF` (`high/feature`) — Prioritizing Behavioral (`TDD`/`BDD`) Gate Verification Above Semantic-Consistency Gates in PR Reviews**:
   - The operator requested explicit deliberation before implementation on how to establish deterministic review-gate ordering and budget boundaries so behavioral/test-evidence gates (`TDD` RED-to-GREEN assertions, `BDD` scenario verification, runtime invariants, security/containment, and machine-enforced contract schemas) strictly precede and outweigh language/prose semantic-consistency checks across PR descriptions, backlog item text, and documentation prose.
   - Without an explicit precedence tiering contract, review/remediation loops repeatedly burn large token budgets across multi-round prose rewording while adding low marginal engineering value.
2. **`EF9402A4` (`high/epic`) — Remaining Portable Workflow Efficiency and Reliability Requirements (`R2`, `R3`, `R7`, `R8`, `R9`, `R10`, `R12` Python/Node.js, `R17`, `R18`)**:
   - Prior waves `237-S` (Wave 1), `242-S` (Wave 2), `244-S` (Wave 3A), and `245-S` (Wave 3B) delivered `R1`, `R4`, `R5`, `R6`, `R11`, `R12` (`Go` + `PowerShell`), `R13`, `R14`, `R15`, `R16`, and `R19`.
   - Delivering the remaining nine requirement slices (`R12` `Python` + `Node.js` write-boundary adapters, `R2` pre-approval cadence/`open_red` simulator, `R3` review coverage matrix + `<= 5s` `ACK`/fingerprint validator, `R9` preflight ordering + `P50`/`P90`/`P99` test histograms + suite governance, `R17` lean milestone summary + git/receipt provenance linter, `R7` phase-scoped capability metadata reuse, `R8` thread-scoped idle-sleep inhibition + OS-verified suspension accounting, `R10` deliverable-vs-overhead progress accounting, and `R18` `P50`/`P95` reference workload benchmarking) completes **100% of `EF9402A4`** alongside **100% of `B2E20BBF`**, enabling both stash entries to be archived upon `247-S` assembly.

### 1.1 P-021 C5/C6 Intake & Late-Identifier Reconciliation Record

Per Stage Step 1 (`P-021` Clauses C5 and C6), both separately triggered intake obligations were executed before deliberation:

* **Obligation (A) — Unconditional Duplicate Detection (`CLEAN DUPLICATE SCAN`)**:
  - Scanned all `352` active entries in `.backlogit/stash.jsonl` and `203` archived entries in `.backlogit/archive/stash.jsonl`.
  - Outcome: **CLEAN DUPLICATE SCAN** (`0` duplicates found across `EF9402A4`, `B2E20BBF`, and the `246-S` deferred-expansion cohort `A4896BA1`, `D77D4B00`, `9916EA4C`, `82469288`, `657E396F`). Candidate keyword neighbors (`47995091` work-item graph research, archived `DEF97955` RSR simplification epic, and `2BF2ABC0` carry-forward root relaxation) were verified distinct in scope and mechanism.
* **Obligation (B) — Late-Identifier Reconciliation (`246-S` Deferred Entries)**:
  - `A4896BA1` (`pr=#113`, `thread=PRRT_kwDOVWDC_s66Ouhq`, `DISCOVERY-STATUS: RECONCILED`) and `D77D4B00` (`pr=#113`, `thread=PRRT_kwDOVWDC_s66Ouil`, `DISCOVERY-STATUS: RECONCILED`): **idempotent no-op** (already carry concrete PR and review-thread identifiers).
  - `9916EA4C`, `82469288`, and `657E396F`: reconciled in place via `backlogit stash edit` from `docs/closure/246-S-239-F-post-merge-closure.md` and `docs/closure/2026-11-22-246-s-runtime-verification.md` to record `pr=#114`, `merge_commit=982dd209bfe01a38e9d57eb784ca111343bba839`, `reviewed_head=c2d2faa531004092dbfdad8768b88abaeec38f6f`, truthful terminal `review-thread=N/A` (threadless pre-PR local/runtime capture), and `DISCOVERY-STATUS: RECONCILED`. All five entries remain active in `.backlogit/stash.jsonl` for their dedicated future wave.

### 1.2 Synthesis with Adjacent Stash Entries Referenced by `B2E20BBF`

Cross-reading the neighbor entries named in `B2E20BBF` clarifies exact scope boundaries so `240-F` neither duplicates nor conflicts with adjacent work:

* **`C9CD24F3` (`bug/high`, append-only plan review errata loops)**: addressed at the plan-review mechanism layer by RSR-4 (`MaxPlanReviewPasses = 2` + `--in-place` recording in `internal/ops/reviewrecord.go`). `B2E20BBF` solves the orthogonal **PR code/artifact review gate precedence** problem (`Tier A` behavioral/TDD/BDD vs `Tier B` semantic/prose).
* **`8CB5A9B9` (`feature/high`, review-cycle circuit breaker)**: bounds total review-fix iterations across all gates; `B2E20BBF` determines *which gate tier is permitted to consume review-fix iterations at all* (`Tier A` owns remediation cycles; `Tier B` prose is capped at `MaxSemanticProsePasses = 1` once `Tier A` is green and never blocks or loops on `cycle >= 2`).
* **`C327A8DE` (`archived feature/high`, soundness linter `ART-02`) & `D911A3B2` (`epic/critical`, deterministic pre-review evidence)**: deterministic structural detectors (`ART-01`, `ART-02`, `PAR-01`, `DOC-01`) convert structural rules into fast pre-review machine checks (`< 5s`), whereas `B2E20BBF` governs LLM reviewer findings so subjective wording/phrasing critiques on PR bodies, `.backlogit/**`, and `docs/**` cannot masquerade as `P0`/`P1` merge blockers once machine detectors and `Tier A` behavioral tests pass.
* **`9B582824` (`epic/high`, cost-per-unit-of-work reduction) & `6A2D62DD` (`spike/medium`, range-deterministic sizing)**: attack token cost via routing and task sizing; `B2E20BBF` + `R3` attack token cost inside the review phase via deduplicated file-slice coverage, `<= 5s` upfront `ACK`/fingerprint rejection of stale/malformed reviewer outputs, cycle-2+ changed-file/neighbor scoping, and `Tier B` prose loop suppression.

---

## 2. Crystallized Intent Block (`GRILL_ME_INTENT_CRYSTALLIZED`)

* `event: GRILL_ME_INTENT_CRYSTALLIZED`
* `mode: dark_factory_assumed`
* `date_utc: 2026-11-22T06:58:00Z`

### 2.1 Intent Summary

* **Outcome**: Complete 100% of remaining `EF9402A4` requirements (`R12` Python/Node.js producers, `R2`, `R3`, `R7`, `R8`, `R9`, `R10`, `R17`, `R18`) and 100% of `B2E20BBF` deterministic two-tier review-gate precedence in a single width-isolated covering Feature `240-F` and Shipment `247-S` (`12` tasks `240.001-T`..`240.012-T`, `28` unique files, `<= 3` files per task, `0` inter-task overlaps, `0` foreign dirty file overlaps), leaving both `EF9402A4` and `B2E20BBF` fully satisfied and archived.
* **Boundaries**:
  - *In Scope*: New cohesive Go modules and unit tests in `internal/ops`, `internal/gates`, `internal/eval/benchmark`, `internal/cli`, and `internal/verifyworkspace`; new `gsd gate` subcommands (`cadence-check`, `suite-governance`, `provenance-check`, `progress-report`, `review-governance`); synchronized template + mirror updates in `templates/skills/review/SKILL.md.tmpl` + `.github/skills/review/SKILL.md` and `templates/policies/workflow-policies.md.tmpl` + `.github/policies/workflow-policies.md`; and terminal checksum refresh in `.gsd/harness-manifest.yaml`.
  - *Out of Scope*: Modifying dirty foreign files (`.gsd/carry-forward.yaml`, `.mcp.json`, `references/*`), altering `.mcp.json` tool projections (`MCP: true` registry surface stays unchanged), mutating global Git or permanent OS power settings, or weakening mandatory pre-merge CI / `P-014` / `P-018` / `DOC-01` machine-enforced gates.
* **Constraints**: Go 1.24 stdlib + existing `go.mod` dependencies only (`0` new third-party dependencies); `<= 3` files per task (`ART-02`); `0` inter-task file overlaps; portable compilation across Windows, Linux, and macOS (`GOOS=linux` and `GOOS=darwin` clean); strict specification tense for queued `247-S` readiness/closure descriptions.
* **Context**: Builds directly on `internal/ops/atomicwrite.go` (`R11`/`R12` Go+PowerShell), `internal/gates/line_endings.go` (`R14`), `internal/gates/leaf_diff.go` (`R5`), `internal/telemetry/phasespan.go` (`R1`), `internal/gates/fault_classifier.go` (`R6`+`R19`), and `internal/ops/verifyrunner.go` (`R4`).

### 2.2 Settled Design-Tree Decisions (`D1`–`D9`)

| ID | Question | Decision | Source | Rationale |
|---|---|---|---|---|
| `D1` | Deliver all remaining `EF9402A4` slices + `B2E20BBF` in one Feature `240-F` / Shipment `247-S` or split across waves? | Deliver **all 9 remaining `EF9402A4` slices + `B2E20BBF` in Feature `240-F` / Shipment `247-S`** across `12` width-isolated tasks (`28` unique files, `2–3` files/task, `0` overlaps) and archive both `EF9402A4` and `B2E20BBF` in Step 5.6. | `assumed` | Every remaining slice maps cleanly to an isolated 2-file or 3-file Go or template unit (`size: XS` or `S`, `< 2h` effort), satisfying `ART-02` with zero file contention. |
| `D2` | Resolve `EF9402A4` OQ1: Which extensions beyond `.bat`/`.cmd` require `managed-crlf-exception` in the default policy (`R11`/`R15`)? | **Keep default `managed-crlf-exception` strictly `.bat` and `.cmd`** (`internal/ops/atomicwrite.go` `ClassifyManagedTextForPath`); `.ps1`, `.sln`, and `.vcxproj` remain `managed-lf` unless a target workspace explicitly opts in via `.gitattributes` / unmanaged paths. | `repo-fact` | Verified in `internal/ops/atomicwrite.go:113-115` and `start.ps1` across Windows PowerShell 5.1 and `pwsh` 7+; keeping `.bat`/`.cmd` exact preserves Go/PowerShell/Python/Node SHA-256 parity (`R12`). |
| `D3` | Resolve `EF9402A4` OQ2: What storage seam backs the external counter and capability-token authority (`R6`)? | **Retain `.gsd/runtime/verification-counters.json` persisted via `ops.CASWriteWithBackoff`** (`internal/gates/fault_classifier.go` landed in `245-S`). | `repo-fact` | Already delivered and proven in `245-S` (`238.010-T`) with SHA-256 token digests, monotonic ordinals, and crash-safe CAS locks without requiring an external daemon. |
| `D4` | Resolve `EF9402A4` OQ3: How should provisional benchmark and phase targets (`<= 30s` LF preflight, `<= 5%` overhead, `15m`/`10m`/`20m`/`2m` phase targets) be governed (`R14`/`R18`)? | **Confirm `<= 30s` LF preflight and `<= 5%` instrumentation overhead as non-waiving provisional benchmark targets, and enforce `15m`/`10m`/`20m`/`2m` strictly as telemetry-only experiment targets (`0` auto-bypass waivers)** in `internal/eval/benchmark/rollout.go`. | `assumed` | Directly honors `EF9402A4` Section "Provisional Benchmark and Experiment Targets" while guaranteeing `ErrUnsafeTimeboxGateBypass` if any caller attempts to waive a quality gate on timeout. |
| `D5` | How should `B2E20BBF` prioritize `TDD`/`BDD` behavioral gates over semantic-consistency prose gates without weakening machine-enforced closure/contract invariants? | Establish **Two-Tier Review-Gate Precedence (`P-014.1`)**: **`Tier A` (`tier_a_behavioral`)** is the strict fail-closed default covering TDD RED-to-GREEN test evidence, BDD behavioral scenarios, runtime correctness, security/containment, evidence integrity (`RC-1`/`RC-4`/`RC-11`), all executable harness control-plane surfaces (`.github/**`, `templates/**`, `schemas/**`, `.gsd/**`, `scripts/**`), all `P0` or `gated_auto` findings, and machine-parsed contract/gate fields (`ART-01`, `ART-02`, `PAR-01`, `DOC-01`, `closure_status`, `compaction_status`, `conditions`); **`Tier B` (`tier_b_semantic`)** applies strictly to pure non-`P0` narrative wording, phrasing, and cross-doc prose polish on PR bodies, `.backlogit/**` non-frontmatter prose, and `docs/**` non-frontmatter prose. Rule 1: open/unverified `Tier A` gates short-circuit and suppress `Tier B` review loops (`SuppressTierBLoops: true`). Rule 2: once `Tier A` is `GREEN`, `Tier B` gets at most `MaxSemanticProsePasses = 1` consolidation pass bound to the same canonical `SubjectID` (`semanticPassesCompleted < 1`); once `semanticPassesCompleted >= 1`, remaining pure `Tier B` `P1` findings are reclassified to effective severity `P2` (`0` unresolved `P0`/`P1`) and emit `READY_WITH_FOLLOWUPS` only when concrete follow-up item IDs or explicit residual-risk notes are recorded (failing closed to `BLOCKED` if omitted). | `assumed` | Eliminates circular language-only review/fix loops (`B2E20BBF`) while keeping every machine-verifiable contract, control-plane asset, evidence-integrity check, security invariant, and `P-014` postcondition at full `Tier A` strength. |
| `D6` | How should `R12` Python and Node.js write-boundary helpers be packaged without touching `internal/ops/atomicwrite.go`? | Place workspace-root-bound `WriteManagedTextInRootViaPython` / `WriteManagedTextInRootViaNode` alongside `PythonWriteManagedTextScript`, `WriteManagedTextViaPython` (`python -I -B -c`), `NodeWriteManagedTextScript`, and `WriteManagedTextViaNode` (with `NODE_OPTIONS`/`NODE_PATH` stripped and `{ fatal: true, ignoreBOM: true }`) in `internal/ops/atomicwrite_adapters.go` (+ `atomicwrite_adapters_test.go`), enforcing ancestor and leaf symlink/reparse refusal with zero file overlap on `atomicwrite.go`. | `repo-fact` | Preserves `244-S` `atomicwrite.go` untouched while testing 4-runtime (`Go`, `PowerShell`, `Python`, `Node.js`) byte-identical SHA-256 parity across all 17 canonical fixtures plus ancestor/leaf symlink/reparse/directory refusals. |
| `D7` | How should `R8` thread-scoped idle-sleep inhibition work safely across Windows and POSIX in Go? | Lock the calling goroutine to its OS thread (`runtime.LockOSThread()`), immediately register a single `defer` (before `acquireThreadIdleInhibition()`) that recovers any panic, releases `SetThreadExecutionState(ES_CONTINUOUS)` when `acquired == true`, calls `runtime.UnlockOSThread()` unconditionally, and re-panics any recovered value; acquire `SetThreadExecutionState` (`ES_CONTINUOUS` combined with `ES_SYSTEM_REQUIRED`) via a build-tagged `sleepinhibit_windows.go` hook while portable `sleepinhibit.go` owns the non-Windows `noop_unsupported` default (`0` global power mutations). | `repo-fact` | Windows `SetThreadExecutionState` is strictly per-OS-thread; registering `defer` immediately after `LockOSThread()` (before acquire) guarantees zero OS-thread pin leaks on acquire failure and `AcquireThreadID == ReleaseThreadID` with `0` leaked handles. |
| `D8` | How should CLI surfaces be exposed without colliding with dirty foreign `.mcp.json` (`PAR-01`)? | Expose deterministic CLI subcommands under `gsd gate` (`cadence-check`, `suite-governance`, `provenance-check`, `progress-report`, `review-governance`) in `internal/cli/cli.go` + `internal/cli/efficiency_gates.go`; keep `ops.DefaultRegistry()` `MCP: true` projection unchanged so `.mcp.json` needs zero edits. | `repo-fact` | `.mcp.json` is currently dirty foreign state in the worktree (`P-011` Part B); `PAR-01` enforces `.mcp.json` == `ProjectionAllowlist()`, so CLI `gsd gate` subcommands avoid any foreign-file overlap while providing full deterministic CLI JSON contracts. |
| `D9` | How should `.gsd/harness-manifest.yaml` checksum sync be isolated so zero tasks overlap? | Isolate `.gsd/harness-manifest.yaml` inside the single terminal task `240.012-T` (`U12`, `Execution posture: standard`, alongside `workflow-policies.md.tmpl` + `.github/policies/workflow-policies.md`), depending on all upstream tasks including `240.010-T` and `240.011-T` (`U11` itself depends on `U10` and declares an explicit `wave_deferred` / `open_red` checksum linkage `240.011-T -> 240.012-T`), and run candidate-overlay snapshot verification across tasks inside `.gsd/runtime/tmp/verify-snapshot-247-S` with pre-created sibling `.gsd/runtime/tmp/go-tmp-247-S`. | `repo-fact` | Matches the proven `239.011-T` (`246-S`) pattern: `0` inter-task file overlap, explicit `R2` `open_red` cadence tracking across `U11` -> `U12`, and clean isolated verification away from outer foreign dirty files. |

### 2.3 Domain Glossary

* **`Tier A` Behavioral Gate (`tier_a_behavioral`)**: Any check verifying executable behavior (`TDD` RED-to-GREEN unit/integration assertions, `BDD` behavioral scenarios), security/containment invariants, build/compile health, or deterministic machine-parsed schema/detector contracts (`ART-01`, `ART-02`, `PAR-01`, `DOC-01`, `closure_status`, `compaction_status`). Owns `BLOCKED` gate authority and review-fix cycles.
* **`Tier B` Semantic-Consistency Gate (`tier_b_semantic`)**: Narrative prose, phrasing, terminology preference, or cross-document wording checks over PR descriptions, `.backlogit/**` prose bodies, and `docs/**` prose that do not alter executable behavior or machine-parsed gate fields. Subordinate to `Tier A` and bounded by `MaxSemanticProsePasses = 1`.
* **Upfront `ACK` Preflight (`R3`)**: Fast (`<= 5s`) pre-synthesis validation confirming a reviewer payload carries a valid trailing `ACK:<review_id>:<source_fingerprint>` token matching on-disk file bytes, `leaf_depth <= 1`, and read-scope subset compliance.
* **OS-Verified Suspension Interval (`R8`)**: A host sleep/hibernation interval (`S3`/`S4`) backed by an OS power-event/kernel receipt (`os_verified_suspend: true`), the *only* interval class subtracted from wall-clock elapsed time when charging active execution budgets.

### 2.4 Runnable Objective Acceptance Checks (`AC1`–`AC12`)

Canonical `P-004` T2 RED and Principle II T3 GREEN verification for `U1`–`U10` runs whole-suite `go build ./...` and `go test ./...` inside the workspace-contained candidate-overlay snapshot (`.gsd/runtime/tmp/verify-snapshot-247-S` with pre-created sibling `.gsd/runtime/tmp/go-tmp-247-S` pinned via `TEMP`, `TMP`, `TMPDIR`, `GOTMPDIR`, `GOCACHE`, `AGENT_TEMP_DIR`, and `GIT_CEILING_DIRECTORIES`), using compilable non-panicking `<task-id>:<TestName>` RED stubs; the scoped `-run Test...` commands below are supplemental targeted diagnostics paired with that whole-suite gate:

| ID | Requirement | Targeted Diagnostic & Canonical Whole-Suite Gate | `saw_red` Signal (Pre-Implementation) | `green_after_red` Pass Condition |
|---|---|---|---|---|
| `AC1` | `R12` (`Python` + `Node.js`) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestR12CrossRuntimeProducerParity ./internal/ops` | Fails on non-panicking stub error (`240.001-T:TestR12CrossRuntimeProducerParity`) in `WriteManagedTextInRootViaPython` / `WriteManagedTextInRootViaNode` | Exit `0`; identical SHA-256 digests across `Go`, `PowerShell`, `Python`, and `Node.js` on all 17 managed/CRLF/unmanaged/binary fixtures + ancestor/leaf symlink/reparse/dir refusal + `0` temp leaks |
| `AC2` | `R2` (Cadence & `open_red`) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestSimulatePlanCadenceCompatibility ./internal/gates` | Fails on non-panicking stub error (`240.002-T:TestSimulatePlanCadenceCompatibility`) | Exit `0`; enforces directed DAG reachability (`intro ->+ green ->* closing_full_suite`), rejects prose-only cadence waivers, and rejects vacuous/empty/non-compiling/synthetic/preamble-only `RED` receipts |
| `AC3` | `B2E20BBF` + `R3` (Tiering & `ACK`) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestReviewGovernance ./internal/ops` | Fails on non-panicking stub error (`240.003-T:TestReviewGovernance`) | Exit `0`; enforces fail-closed `Tier A` default (control-plane/evidence-integrity/`P0` stay `Tier A`), `Tier A` short-circuit over `Tier B`, `SubjectID`-bound `MaxSemanticProsePasses = 1` cap (`<= P2` severity + required follow-up/residual-risk disclosure), `>= 3` adversarial models, cycle-2+ neighbor scoping, `<= 5s` bound `ACK`/fingerprint check, and yield tally |
| `AC4` | `R9` (Preflight & Histograms) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestSuiteGovernance ./internal/gates` | Fails on non-panicking stub error (`240.004-T:TestSuiteGovernance`) | Exit `0`; aborts before compile on fast-preflight failure, exports LF-parsed `P50`/`P90`/`P99` test histograms, unconditionally blocks disabled full-suite CI and masked composite claims, and requires Ed25519-verified operator waivers on skips/tags/timeout increases (rejecting `TimeoutSeconds <= 0`) |
| `AC5` | `R17` (Provenance Linter) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestValidateMilestoneProvenance ./internal/gates` | Fails on non-panicking stub error (`240.005-T:TestValidateMilestoneProvenance`) | Exit `0`; confines Git via `GIT_CEILING_DIRECTORIES`, compares `.UTC().Truncate(time.Second)` `%cI` timestamps, catches mismapped citations, `> 20 KB` summaries, on-disk receipt hash drift, unbacked model claims, and anchored secrets without echoing raw secret matches |
| `AC6` | `R7` (Capability Cache) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestPhaseCapabilityCache ./internal/ops` | Fails on non-panicking stub error (`240.006-T:TestPhaseCapabilityCache`) | Exit `0`; `<= 1` health probe per `(resolvedRoot, phaseID, surfaceID)`, `0` false `TOOL_UNAVAILABLE` on empty dynamic search when loaded, `1` `TOOL_DEGRADED` log per transition, `0` rebind retries, preserved uncached root/index checks |
| `AC7` | `R8` (Sleep Inhibition & S4) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestSleepInhibitionAndSuspensionAccounting ./internal/ops` | Fails on non-panicking stub error (`240.007-T:TestSleepInhibitionAndSuspensionAccounting`) | Exit `0`; immediate `defer runtime.UnlockOSThread()`, `AcquireThreadID == ReleaseThreadID` across normal/cancel/error/panic exits (`0` leaked handles), POSIX `noop_unsupported` + Linux/Darwin test-binary compilation, subtracts only `os_verified_suspend` intervals (`212-S` Run 7 fixture), `0` deduction for unverified poll gaps |
| `AC8` | `R10` (Progress Accounting) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestProgressAccounting ./internal/gates` | Fails on non-panicking stub error (`240.008-T:TestProgressAccounting`) | Exit `0`; emits distinct `original_deliverables_done` (`2/7`) vs `support_or_repair_tasks_done` (`7/7`) (`NaN`-free on `0` deliverables), blocker age, and next action; rejects aggregate task ratios labeled as feature completion whenever `!FeatureComplete` |
| `AC9` | `R18` (Rollout Benchmark) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestEvaluateRolloutBenchmark ./internal/eval/benchmark` | Fails on non-panicking stub error (`240.009-T:TestEvaluateRolloutBenchmark`) | Exit `0`; computes `NaN`-safe baseline vs candidate `P50`/`P95` (`RolloutBenchmarkSchemaVersion`), checks `<= 5%` provisional instrumentation overhead, verifies defect recall, and rejects any automatic quality-gate bypass (`0` bypasses) on timebox exceedance |
| `AC10` | CLI Integration (`gsd gate`) | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestEfficiencyGatesCLI ./internal/cli` | Fails on non-panicking stub error (`240.010-T:TestEfficiencyGatesCLI`) (`ProjectionAllowlist` guard kept outside RED roster) | Exit `0` on valid inputs and deterministic non-zero fail-closed JSON diagnostics (`DisallowUnknownFields` + `utf8.Valid`) across `cadence-check`, `suite-governance`, `provenance-check`, `progress-report`, and `review-governance` |
| `AC11` | `B2E20BBF` + `R3` Skill Parity | Whole-suite `go test ./...` in snapshot + diagnostic `go test -v -count=1 -run TestReviewTierPrecedenceContract ./internal/verifyworkspace` | Fails before `templates/skills/review/SKILL.md.tmpl` and `.github/skills/review/SKILL.md` define `Tier A` vs `Tier B` precedence and `gsd gate review-governance` wiring | Exit `0`; verifies section-scoped placeholder-substituted parity, `Tier A` fail-closed behavioral short-circuit, `SubjectID`-bound `MaxSemanticProsePasses = 1` prose cap, `<= 5s` `ACK` preflight, and cycle-2+ neighborhood scoping (`wave_deferred` checksum sync `240.011-T -> 240.012-T`) |
| `AC12` | Policy + Manifest Snapshot | Candidate-overlay snapshot `.gsd/runtime/tmp/verify-snapshot-247-S` (`--gsd-home .`, sibling `.gsd/runtime/tmp/go-tmp-247-S`) running `verify-workspace --workspace . --json`, `gate pre-review --base main --json`, `gate line-endings --base main --json`, and `go test -count=1 ./...` | Fails on manifest checksum drift before `240.012-T` updates `workflow-policies.md{.tmpl,}` (`1.48.0`) and `.gsd/harness-manifest.yaml` | Exact `28`-path candidate diff, `0` `verify-workspace` blockers, `0` checksum drift, `0` non-historical `ART-01`/`ART-02`/`PAR-01`/`DOC-01`/line-ending findings, and green `go vet` / `go test` |

### 2.5 Assumptions and Residual Open Questions

* **Assumptions**: None blocking; `D1`, `D4`, and `D5` are `[ASSUMED]` under `DARK_MODE_ACTIVE` (`P-017`) and grounded directly in `EF9402A4`, `B2E20BBF`, and repository invariants.
* **Residual Open Questions**: **None** (`0` blocking, `0` deferred; all three `EF9402A4` "Resolve Before Planning" questions are settled in `D2`–`D4`).

---

## 3. Options Evaluated

### Option A: Split `B2E20BBF` + `R2`/`R3`/`R12` into Wave 2A and Defer `R7`/`R8`/`R9`/`R10`/`R17`/`R18` to Wave 2B

* **Description**: Stage a 6-task shipment now covering `B2E20BBF`, `R2`, `R3`, and `R12` Python/Node.js, leaving `EF9402A4` open in `.backlogit/stash.jsonl` for a fifth wave.
* **Pros**: Smaller task count (`6` tasks).
* **Cons**: Forces another full staging PR + feature PR + post-merge closure PR cycle (`~45–60m` of pure orchestration overhead — the exact pathology `EF9402A4` was authored to eliminate!) for six self-contained `XS`/`S` slices that have zero file overlap with `R2`/`R3`/`R12`.
* **Effort**: Medium across two shipments (higher total orchestration cost).
* **Fit**: Suboptimal.

### Option B (Selected): Cohesive Full Completion in Feature `240-F` / Shipment `247-S` (`12` Width-Isolated Tasks, `<= 3` Files/Task, `0` Overlaps)

* **Description**: Deliver all remaining `EF9402A4` slices (`R12` Python/Node.js, `R2`, `R3`, `R9`, `R17`, `R7`, `R8`, `R10`, `R18`) and `B2E20BBF` (`Tier A` behavioral/TDD/BDD precedence over `Tier B` single-pass semantic/prose consistency across Go engine, CLI `gsd gate`, `review` skill template/mirror, `workflow-policies` `P-014.1` template/mirror, and terminal `.gsd/harness-manifest.yaml` sync) in `12` tasks (`240.001-T`..`240.012-T`, `28` unique files, `0` inter-task overlaps), archiving **both** `EF9402A4` and `B2E20BBF`.
* **Pros**:
  - Retires `100%` of both `EF9402A4` and `B2E20BBF` in one clean shipment without extra PR/closure ceremony.
  - Every task owns `2` or `3` files (`<= 3` `ART-02` ceiling) in a single domain (`Go` package OR `template+mirror+test` OR `policy+manifest`), compiles independently on Windows/Linux/macOS, and has `0` file contention with siblings or dirty foreign files.
  - Unifies `B2E20BBF` and `EF9402A4` `R3` into one coherent review-governance engine (`internal/ops/reviewgovernance.go`) rather than bolting policy prose onto unmeasured prompts.
* **Cons**: `12` tasks in one shipment (matching the proven `12`-task cadence of `245-S` and `246-S`, well within the `20`-task session ceiling and `48`-member resolver cap).
* **Effort**: Medium (`8` `S` tasks + `4` `XS`/`S` tasks, each `< 90m` human-equivalent).
* **Fit**: **Best fit — selected.**

### Option C: Prompt-Only `B2E20BBF` Policy Without Deterministic Go Gate Enforcement

* **Description**: Add prose instructions to `review/SKILL.md` asking reviewers to care more about tests than wording, without machine-enforceable tier classification, cycle-2 prose loop suppression, or CLI gate validation.
* **Pros**: Fewer lines of Go code.
* **Cons**: Violates the core lesson of `8CB5A9B9`, `D911A3B2`, and `EF9402A4`: prompt-only cycle caps drift under multi-persona synthesis unless backed by deterministic state classification (`ClassifyFindingGateTier`, `EvaluateTieredReviewPrecedence`, `gsd gate review-governance`).
* **Effort**: Low, but fragile.
* **Fit**: Rejected.

---

## 4. Chosen Direction & Traceability

 Stage selects **Option B**, promoting this deliberation directly to `docs/plans/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-plan.md` for Feature `240-F` / Shipment `247-S` (`blocks` on `246-S`), with both `B2E20BBF` and `EF9402A4` 100% consumed and scheduled for Step 5.6 archival upon shipment assembly.
