---
title: "Implementation Plan: Wave 2 — Workflow Efficiency Completion (EF9402A4) and Deterministic Tiered Review-Gate Precedence (B2E20BBF) (240-F / 247-S)"
description: "Hardened implementation plan for Feature 240-F / Shipment 247-S delivering all remaining EF9402A4 slices (R12 Python/Node.js, R2, R3, R9, R17, R7, R8, R10, R18) and B2E20BBF deterministic two-tier review-gate precedence across 12 width-isolated units (28 unique files, <= 3 files/unit, zero inter-task or foreign-file overlap)."
doc_type: "plan"
plan_id: "wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence"
revision: 1
date: "2026-11-22"
source_decision: "docs/decisions/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-deliberation.md"
source_spec: "docs/product-specs/2026-11-08-autoharness-gsd-workflow-efficiency-requirements.md"
source_stash:
  - "EF9402A4"
  - "B2E20BBF"
feature_id: "240-F"
shipment_id: "247-S"
review_manifest: docs/reviews/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-plan-review.md
source_history:
  - "review attempt 1: PASS (plan revision 1) -\u003e docs/reviews/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-plan-review.md"
---

# Implementation Plan: Wave 2 — Workflow Efficiency Completion (`EF9402A4`) and Deterministic Tiered Review-Gate Precedence (`B2E20BBF`) (`240-F` / `247-S`)

## 1. Problem Frame

Following the merge and operational closure of Wave 1 Track A (`246-S` / `239-F`, PR `#114`, merge commit `982dd209bfe01a38e9d57eb784ca111343bba839`), two high-value workflow efficiency tracks remain to complete the multi-wave `EF9402A4` program and address `B2E20BBF`:

1. **Unbounded Semantic/Prose Review Churn vs. Behavioral (`TDD`/`BDD`) Gate Priority (`B2E20BBF` + `EF9402A4` `R3`)**:
   - Currently, `.github/skills/review/SKILL.md` (`templates/skills/review/SKILL.md.tmpl`) and `.github/policies/workflow-policies.md` (`P-014`) evaluate all reviewer findings in a flat pool without distinguishing **Tier A behavioral/contract gates** (`TDD` RED-to-GREEN assertions, `BDD` behavioral scenarios, security/containment, compile/runtime correctness, and deterministic machine-parsed schema/gate keys such as `ART-01`, `ART-02`, `PAR-01`, `DOC-01`, `closure_status`, `compaction_status`, and `conditions`) from **Tier B semantic-consistency prose checks** (narrative phrasing, wording style, and cross-document prose polish on PR descriptions, `.backlogit/**` prose, and `docs/**` prose).
   - In addition, multi-persona and adversarial review dispatch lacks a deterministic Go governance engine in `internal/ops` to deduplicate redundant file reads while preserving `>= 3` distinct adversarial model routes, validate trailing `EOF ACK` tokens and on-disk `SourceFingerprint` digests within `<= 5s` before synthesis, scope cycle-2+ re-reviews to changed files plus 1-hop neighbors, and record findings yield (`true_positive`, `duplicate`, `invalid_evidence`).
2. **Remaining Portable Workflow Efficiency and Reliability Controls (`EF9402A4` `R12` Python/Node.js, `R2`, `R9`, `R17`, `R7`, `R8`, `R10`, `R18`)**:
   - `internal/ops/atomicwrite.go` implements `R11`/`R12` for `Go` and `PowerShell` (`5.1`/`7+`), but still needs zero-dependency `Python` and `Node.js` atomic write-boundary producer helpers achieving identical `UTF-8` no-BOM `LF` (and `.bat`/`.cmd` `CRLF`) SHA-256 digests (`R12`).
   - `internal/gates` needs pre-approval/pre-claim cadence and `open_red` / green-maker / non-vacuous `RED` receipt compatibility simulation (`R2`), fast-preflight-first gate ordering + `go test -json` `P50`/`P90`/`P99` per-test duration histograms + signed-waiver suite governance (`R9`), compact `<= 20 KB` milestone summary + git/receipt SHA/UTC-timestamp/model-claim/secret provenance validation (`R17`), and `original_deliverables_done` vs `support_or_repair_tasks_done` progress accounting (`R10`).
   - `internal/ops` needs phase-scoped capability metadata and tool-health projection caching (`R7`) and thread-locked temporary idle-sleep inhibition + OS-verified `S3`/`S4` suspension duration accounting (`R8`).
   - `internal/eval/benchmark` needs baseline-vs-candidate `P50`/`P95` rollout benchmarking with `<= 5%` provisional instrumentation overhead verification and strict `0`-gate-bypass enforcement on experiment timeboxes (`R18`), and `internal/cli` must expose these validators via `gsd gate` subcommands without mutating `.mcp.json`.

### 1.1 Foreign Dirty State, Candidate-Overlay Snapshot & `P-004` RED Stub Contract (`P-011`)

The outer worktree currently carries foreign dirty modifications at `.gsd/carry-forward.yaml`, `.mcp.json`, and submodule gitlinks `references/*`. Because existing repository tests (`internal/cli/cli_test.go`, `internal/checkpoint/activation_test.go`, `internal/startupscript/mcp_runtime_test.go`) inspect `.mcp.json` directly from the workspace root, every implementation unit in `240-F` MUST preserve zero path intersection with those foreign paths and isolate canonical whole-suite `go test ./...` runs from live foreign `.mcp.json`:

* No unit may stage, modify, revert, or include `.gsd/carry-forward.yaml`, `.mcp.json`, or `references/*` in its `## File Budget`.
* No unit may register new `MCP: true` operations on `ops.DefaultRegistry()`, preserving `PAR-01` parity between `ops.DefaultRegistry().ProjectionAllowlist()` and committed `.mcp.json`.
* For **every `harness-surface:harness-architect` unit (`U1`–`U10`) as well as terminal `U12`**, `Ship` must run canonical `P-004` T2 RED and Principle II T3 GREEN whole-suite `go build ./...` and `go test ./...` inside a workspace-contained candidate-overlay snapshot at `.gsd/runtime/tmp/verify-snapshot-247-S` (where `.gsd/carry-forward.yaml`, `.mcp.json`, and `references/*` remain at committed `HEAD`), with a pre-created sibling temp directory `.gsd/runtime/tmp/go-tmp-247-S` pinned via `TEMP`, `TMP`, `TMPDIR`, `GOTMPDIR`, `GOCACHE`, `AGENT_TEMP_DIR`, and `GIT_CEILING_DIRECTORIES` (and `--gsd-home .` / `GSD_HOME` set to the snapshot root). Every `U1`–`U10` T2 RED stub must follow the `P-004` Go RED convention (compilable non-panicking production stubs returning `<task-id>:<TestName>` sentinel errors or zero values — never unrecovered `panic("not implemented")` that would abort package test binaries). Scoped `go test -v -count=1 -run Test...` commands are supplemental targeted diagnostics paired with the canonical whole-suite snapshot gate.

---

## 2. Requirements Trace

| Source Requirement / Check | Summary | Owning Unit(s) |
|---|---|---|
| `EF9402A4` `R12` + `AC1` (`D2`, `D6`) | Zero-dependency `Python` and `Node.js` atomic write-boundary producer scripts and Go runners achieving byte-identical SHA-256 parity with `Go` and `PowerShell` across all 17 canonical fixtures plus symlink/reparse/directory refusal | `U1` (`240.001-T`) |
| `EF9402A4` `R2` + `AC2` | Pre-approval/pre-claim cadence, `open_red` / green-maker topological linkage, final full-suite requirement, and non-vacuous compiling `RED` receipt validator | `U2` (`240.002-T`), `U10` (`240.010-T`) |
| `B2E20BBF` + `EF9402A4` `R3` + `AC3`, `AC11`, `AC12` (`D5`, `D9`) | Two-tier review-gate precedence (`Tier A` behavioral/TDD/BDD short-circuiting `Tier B`, `MaxSemanticProsePasses = 1` prose loop cap on `cycle >= 2`), deduplicated coverage matrix preserving `>= 3` adversarial models, `<= 5s` `EOF ACK`/fingerprint preflight, cycle-2+ changed+neighbor scoping, yield logging, `review` skill + `P-014.1` policy parity, and manifest checksum sync | `U3` (`240.003-T`), `U10` (`240.010-T`), `U11` (`240.011-T`), `U12` (`240.012-T`) |
| `EF9402A4` `R9` + `AC4` | Fast-preflight-first scheduler aborting before compile on preflight fault, `P50`/`P90`/`P99` per-test duration histogram exporter, governed parallelism experiment validator, and fail-closed signed-waiver guard on skips/tags/timeout increases | `U4` (`240.004-T`), `U10` (`240.010-T`) |
| `EF9402A4` `R17` + `AC5` | Canonical `<= 20 KB` milestone summary linked to compact on-disk receipts with automated `git` commit SHA, UTC timestamp, monotonic sequence, model-claim, and secret-redaction provenance validation | `U5` (`240.005-T`), `U10` (`240.010-T`) |
| `EF9402A4` `R7` + `AC6` | Phase-scoped capability metadata and tool-health projection cache (`<= 1` probe per phase/surface, `0` false `TOOL_UNAVAILABLE` when loaded tools return empty search hits, single transition log, `0` rebind retries, preserved root/index checks) | `U6` (`240.006-T`) |
| `EF9402A4` `R8` + `AC7` (`D7`) | Same-OS-thread locked temporary idle-sleep inhibition adapter (`SetThreadExecutionState` on Windows, clean `noop_unsupported` on POSIX, `0` leaked handles across return/cancel/error/panic) and OS-verified-only suspension duration calculator | `U7` (`240.007-T`) |
| `EF9402A4` `R10` + `AC8` | Separate `original_deliverables_done` vs `support_or_repair_tasks_done` progress report with blocker age, remaining retry/review budgets, next concrete action, and fail-closed rejection of misleading aggregate completion ratios | `U8` (`240.008-T`), `U10` (`240.010-T`) |
| `EF9402A4` `R18` + `AC9` (`D4`) | Baseline vs candidate `P50`/`P95` reference workload benchmark comparator verifying `<= 5%` provisional instrumentation overhead, C1 defect recall preservation, and `0` automatic quality-gate bypasses on experiment timebox exceedance | `U9` (`240.009-T`) |
| CLI Gate Integration + `AC10` (`D8`) | Deterministic CLI subcommands `gsd gate cadence-check`, `suite-governance`, `provenance-check`, `progress-report`, and `review-governance` wired in `internal/cli/cli.go` | `U10` (`240.010-T`) |

---

## 3. Implementation Units (`U1`–`U12`)

Every unit enforces `<= 3` files, single-domain width isolation, zero inter-task file overlap (`28` unique files across `12` units), and explicit execution posture (`test-first` on `U1`–`U11`; `standard` on `U12` per `P-002`/`P-004`).

### `U1` (`240.001-T`): `R12` Cross-Runtime (`Python` + `Node.js`) Atomic Write-Boundary Producers

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: low`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/ops/atomicwrite_adapters.go` (new)
  - `internal/ops/atomicwrite_adapters_test.go` (new)
* **Implementation Specification**:
  - Export workspace-root-bound `WriteManagedTextInRootViaPython(ctx context.Context, pythonBin, workspaceRoot, relPath string, data []byte) error` and `WriteManagedTextInRootViaNode(ctx context.Context, nodeBin, workspaceRoot, relPath string, data []byte) error` (which bind a single canonical `workspaceRoot` + `relPath` authority via `ops.ResolveContainedPath` and ancestor symlink/reparse verification before delegating), alongside `PythonWriteManagedTextScript() string`, `WriteManagedTextViaPython(ctx context.Context, pythonBin, dstPath, relPath string, data []byte) error`, `NodeWriteManagedTextScript() string`, and `WriteManagedTextViaNode(ctx context.Context, nodeBin, dstPath, relPath string, data []byte) error` in `package ops`.
  - Invoke Python with `exec.CommandContext(ctx, resolvedBin, "-I", "-B", "-c", PythonWriteManagedTextScript())` (isolated `-I` mode omitting CWD `""` from `sys.path[0]` while keeping `os.environ` readable for `GSD_MANAGED_WRITE_*`) and Node.js with `exec.CommandContext(ctx, resolvedBin, "-e", NodeWriteManagedTextScript())`, streaming `data` via binary `Stdin` (`sys.stdin.buffer.read()` in Python; `fs.readFileSync(0)` in Node.js), stripping inherited `GSD_MANAGED_WRITE_DST_PATH`, `GSD_MANAGED_WRITE_REL_PATH`, `NODE_OPTIONS`, `NODE_PATH`, `NODE_EXTRA_CA_CERTS`, `NODE_REDIRECT_WARNINGS`, and `PYTHON*` env vars, and preserving workspace-contained `TEMP`/`TMP`/`TMPDIR`/`GIT_CEILING_DIRECTORIES`.
  - Both embedded scripts must replicate `ClassifyManagedTextForPath` and `NormalizeManagedTextBytesForPath` byte-for-byte (exact unmanaged extensions `.patch`/`.raw`/`.golden`, exact `isUnmanagedSlashPath` segments and prefixes including `.gsd/gsd` / `.gsd/gsd.*` / `.gsd/gsd/`, binary extensions, NUL byte detection, strict UTF-8 decoding via Python `.decode('utf-8', 'strict')` and Node `new TextDecoder('utf-8', { fatal: true, ignoreBOM: true })` so multi-BOM inputs strip only the single leading `0xEFBBBF` byte prefix identically to Go/PowerShell, `\r\n` and lone `\r` normalization, trailing `\n` trim, `.bat`/`.cmd` `\r\n` exception, and empty / BOM-only -> `0` bytes).
  - Both Go wrappers and embedded scripts must verify every existing ancestor component of `dirname(dstPath)` is neither a symlink nor a Windows reparse point before creating `.` + leaf + `.tmp.<random>`; enforce regular-file-only destination checks on existing leaves (`stat.S_ISREG` and `!(st_file_attributes & stat.FILE_ATTRIBUTE_REPARSE_POINT)` in Python; `!st.isSymbolicLink() && !st.isDirectory() && st.isFile()` in Node, refusing FIFOs/sockets/devices/symlinks/junctions); write exclusively (`O_CREAT | O_EXCL` / `'wx'`); `fsync` file descriptor before close; match `atomicwrite.go` writability semantics (allowing POSIX `rename(2)` replacement of `0444` regular files in writable directories while gating Windows transient rename retries `5, 10, 20, 40, 80` ms strictly on existing writable regular non-reparse files); `fsync` parent directory on POSIX (tolerating `EINVAL`/`ENOTSUP`/`EBADF`/`EPERM`/`EISDIR`); and unlink any unrenamed temp file in `finally`.
* **Verification (`AC1`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `GSD_REQUIRE_R12_RUNTIMES=1 go test -v -count=1 -run TestR12CrossRuntimeProducerParity ./internal/ops` (`240.001-T:TestR12CrossRuntimeProducerParity` non-panicking RED stub): deterministically validates script invariants, empty/missing/failing binary errors (filtering Windows Store `WindowsApps\python*.exe` stubs via `sys.version_info[0] >= 3`), ancestor and leaf symlink/reparse/directory/FIFO refusal with zero temp-file leaks, and byte-for-byte SHA-256 equality across all 4 runtimes (`Go`, `PowerShell` `pwsh`/`powershell`, `Python 3`, and `Node.js`) on all 17 canonical fixtures. When `GSD_REQUIRE_R12_RUNTIMES=1` is set (mandatory in `Ship`'s `U1` Windows probe and `U12`/Linux verification probe, where `pwsh`, `python3`, and `node` are preinstalled on `ubuntu-latest` and Windows), `TestR12CrossRuntimeProducerParity` MUST fail closed (`t.Fatal`) if ANY of the 4 runtimes (`go`, `powershell`, `python3`, `node`) is missing or skipped and MUST log a structured `executed_runtimes` receipt proving all 4 executed.

### `U2` (`240.002-T`): `R2` Pre-Approval Cadence, `open_red` Linkage & Non-Vacuous RED Receipt Simulator

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: medium`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/gates/cadence_compat.go` (new)
  - `internal/gates/cadence_compat_test.go` (new)
* **Implementation Specification**:
  - Define `CadenceCompatSchemaVersion = "1.0.0"`, `CadenceMode` (`CadencePerTaskFull = "per_task_full"`, `CadenceWaveDeferred = "wave_deferred"`, `CadenceFinalOnly = "final_only"`), `OpenRedAssertion`, `TaskCadenceSpec`, `RedReceiptProof`, `CadenceSimulationInput`, `CadenceViolation`, and `CadenceSimulationResult`.
  - Export `SimulatePlanCadenceCompatibility(in CadenceSimulationInput) (CadenceSimulationResult, error)` and `ValidateExecutorRedReceipt(proof RedReceiptProof) error` (consumed at Stage Step 3/5 pre-approval and Ship Step 0.5/4.6 via `gsd gate cadence-check`):
    1. Reject empty task lists, duplicate task IDs, unknown dependencies, or dependency cycles (`CADENCE_DEPENDENCY_CYCLE`).
    2. Reject `ProseExceptionClaimed == true` without structured `OpenRed` declarations, or any task declaring `wave_deferred` / `final_only` when no active `OpenRedAssertion` covers that task (`CADENCE_PROSE_EXCEPTION_UNEXECUTABLE`, modeling the `212-S` Step 4.6 mismatch).
    3. Verify every `OpenRedAssertion` references existing `IntroducedByTaskID` and `GreenMakerTaskID` tasks, `IntroducedByTaskID` is a **strict transitive DAG prerequisite** of `GreenMakerTaskID` (`IntroducedByTaskID ->+ GreenMakerTaskID` via explicit `DependsOn` edges, rejecting concurrent unordered sibling tasks with `CADENCE_GREEN_MAKER_ORDER_INVALID`), every `GreenMakerTaskID` and every `wave_deferred`/`final_only` task has a directed path (`->*`) to a closing task that executes mandatory `per_task_full` full-suite verification (`CADENCE_FINAL_FULL_SUITE_SKIPPED` / `CADENCE_UNRESOLVED_AT_CLOSING_GATE`).
    4. In `ValidateExecutorRedReceipt`, **require non-empty raw execution output (`len(bytes.TrimSpace(proof.RawStdout)) + len(bytes.TrimSpace(proof.RawStderr)) > 0`) on every executor RED receipt** (omitted or blank raw logs fail closed immediately with `RED_RECEIPT_MISSING_RAW_OUTPUT` — metadata booleans alone can never substitute for raw test output), scan raw logs via `ops.ValidateNonVacuousTestRun(proof.RawStdout, proof.RawStderr, 0)` (passing `exitCode = 0` so `ValidateNonVacuousTestRun` inspects non-zero RED logs rather than returning `nil` early), positively correlate every expected assertion/test identifier in `proof.ExpectedRosterAssertionIDs` (`len > 0`) against concrete failure markers (`<task-id>:<TestName>` or `--- FAIL: <TestName>`) present in `RawStdout`/`RawStderr` (`RED_RECEIPT_UNCORRELATED_ROSTER` on omitted, blank, unrelated, or partial roster failure), and reject `!proof.CompilePassed || proof.CompileExitCode != 0` (`RED_RECEIPT_COMPILE_FAILED`), `proof.VacuousOutput` (`RED_RECEIPT_VACUOUS`), `proof.SyntheticPassOverride` (`RED_RECEIPT_SYNTHETIC_OVERRIDE_FORBIDDEN`), `proof.RedExitCode == 0` (`RED_RECEIPT_UNEXPECTED_ZERO_EXIT`), or `proof.PreambleOnlyAttribution || proof.CharacterizationInRoster` (`RED_RECEIPT_PREAMBLE_ATTRIBUTION`, enforcing `195-S` `P-004` roster attribution).
* **Verification (`AC2`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestSimulatePlanCadenceCompatibility ./internal/gates` (`240.002-T:TestSimulatePlanCadenceCompatibility` non-panicking RED stub) covering directed DAG reachability vs concurrent-sibling rejection, multi-sink closing gates, the `212-S` prose-exception counterexample, and all seven `RED` receipt rejection modes (omitted/blank raw output, vacuous non-zero logs, unrelated/uncorrelated assertion output, preamble-only stub hits, compile failure, zero exit, and synthetic override).

### `U3` (`240.003-T`): `B2E20BBF` + `R3` Review-Gate Tiering Engine, Coverage Matrix & `<= 5s` ACK Validator

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: medium`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/ops/reviewgovernance.go` (new)
  - `internal/ops/reviewgovernance_test.go` (new)
* **Implementation Specification**:
  - Define `ReviewGovernanceSchemaVersion = "1.0.0"`, `ReviewGateTier` (`ReviewTierBehavioral = "tier_a_behavioral"`, `ReviewTierSemantic = "tier_b_semantic"`), `MaxSemanticProsePasses = 1`, `MinAdversarialDistinctModels = 3`, and `MaxAckValidationDuration = 5 * time.Second`.
  - Export `ClassifyFindingGateTier(f ReviewFindingInput) ReviewGateTier` with **`ReviewTierBehavioral` (`Tier A`) as the strict fail-closed default**:
    * Classify as `ReviewTierBehavioral` whenever ANY of the following holds: `BehavioralOrTestImpact`, `SecurityOrContainmentImpact`, `EvidenceIntegrityImpact` (`RC-1` fabricated/mismatched commit/PR/test claims, `RC-4` false risky-action disclosures, `RC-11` chronology falsification), `MachineGateContractImpact` (`ART-01`, `ART-02`, `PAR-01`, `DOC-01`, frontmatter `closure_status`/`compaction_status`/`conditions`, schema/CLI/template-placeholder parity), `Severity == "P0"`, `AutofixClass == "gated_auto"`, security/containment/constitution/policy (`P-001`..`P-021`)/template-integrity/schema persona-or-category/dimension tokens, empty/unknown path, production/test/script paths, or any executable harness control-plane surface (`.github/**`, `templates/**`, `schemas/**`, `.gsd/**`, `scripts/**`, `docs/closure/evidence/*.json`).
    * Classify as `ReviewTierSemantic` (`Tier B`) **ONLY** when the target is strictly inside the closed pure-prose allowlist (`PR body`, `docs/**` non-frontmatter narrative prose, `.backlogit/**` non-frontmatter narrative prose), `Severity != "P0"`, `AutofixClass != "gated_auto"`, and zero `Tier A` flags or security/policy/evidence-integrity/template/schema tokens are present.
  - Export `EvaluateTieredReviewPrecedence(in TieredReviewEvaluationInput) (TieredReviewDecision, error)`:
    * Require `in.Cycle >= 1` and non-empty canonical `in.SubjectID` (`ErrInvalidReviewEvaluationInput` otherwise), and validate `in.PriorCompletedAttempts` bound to the exact same `in.SubjectID` (`ErrMismatchedSubjectAttempt` on cross-subject replay, honoring `186-S`).
    * **Short-Circuit Rule**: If `!in.TierABehavioralGatesVerified` or any `ReviewTierBehavioral` finding has severity `P0` or `P1`, return `Outcome: "BLOCKED"`, `BlockingTier: ReviewTierBehavioral`, `SuppressTierBLoops: true` (prior attempts with `SuppressTierBLoops: true` do NOT count as completed `Tier B` semantic passes).
    * **Subject-Bound Single-Pass Semantic Cap (`MaxSemanticProsePasses = 1`)**: Count `semanticPassesCompleted` from validated prior attempts on `in.SubjectID` where `TierABehavioralGatesVerified == true && OpenTierAP0P1 == 0`. While `semanticPassesCompleted < MaxSemanticProsePasses`, an open `Tier B` `P1` blocks (`Outcome: "BLOCKED"`, `BlockingTier: ReviewTierSemantic`), and `P2`/`P3`-only findings emit `READY_WITH_FOLLOWUPS` (requiring follow-up IDs or residual-risk notes). Once `semanticPassesCompleted >= MaxSemanticProsePasses`, pure `ReviewTierSemantic` `P1` findings are deterministically reclassified/capped to effective severity `P2` (`OpenP0Count == 0`, `OpenP1Count == 0`) and emit `Outcome: "READY_WITH_FOLLOWUPS"` **only** when non-empty `FollowUpItemIDs` or `ResidualRiskNotes` are supplied (failing closed to `BLOCKED` with `ErrMissingFollowUpDisclosure` if omitted, preserving `P-014`, `P-017`, and `093-S`).
  - Export `BuildReviewCoverageMatrix(req ReviewCoverageRequest) (ReviewCoveragePlan, error)`:
    * Enforce `distinctModelRoutes >= MinAdversarialDistinctModels` when `req.Adversarial && !req.DeclaredDegradation` (`ErrInsufficientAdversarialModels`), deduplicate redundant full-file reads across standard personas and adversarial slots while guaranteeing `100%` changed-file coverage, and when `req.Cycle >= 2`, restrict assigned files strictly to `req.ChangedSincePriorCycle` union direct 1-hop `req.NeighborFiles` (`ErrCycle2UnscopedFullRead`).
  - Export `ValidateReviewerPayloadPreflight(ctx context.Context, workspaceRoot string, expected ReviewerExpectation, payload ReviewerPayload) error` and `ComputeFindingsYield(outcomes []ClassifiedFindingOutcome) FindingsYieldSummary`:
    * Bind against caller-authoritative `expected.ReviewID`, `expected.SubjectID`, `expected.CandidateHeadOrTreeOID`, non-empty `expected.AssignedRequiredPaths`, and `expected.AllowedScopePaths`; enforce `context.WithTimeout(ctx, MaxAckValidationDuration)` (`<= 5s`) with per-file `ctx.Err()` checks, file-count (`<= 128`) and cumulative-byte (`<= 8 MiB`) caps, `utf8.Valid` verification on text payloads, canonical workspace-relative slash normalization confirming `AssignedRequiredPaths ⊆ ReadPaths ⊆ AllowedScopePaths` (`len(ReadPaths) > 0`), `payload.LeafDepth <= 1`, trailing `ACK:<review_id>:<source_fingerprint>`, and length-prefixed `(canonical_rel_path, byte_len, raw_bytes)` on-disk SHA-256 verification via `ReadContainedReviewFile`; and tally `true_positive`, `duplicate`, and `invalid_evidence`.
* **Verification (`AC3`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestReviewGovernance ./internal/ops` (`240.003-T:TestReviewGovernance` non-panicking RED stub) covering fail-closed `Tier A` classification (`.github/**`, `templates/**`, `EvidenceIntegrityImpact`, `P0`, `DOC-01`), Cycle-1-blocked-by-`Tier-A` -> Cycle-2 first `Tier-B` pass -> Cycle-3 `<= P2` cap + mandatory follow-up disclosure, cross-subject replay rejection, `>= 3` model check, cycle-2+ neighbor scoping, `<= 5s` bound `ACK` + length-prefixed fingerprint checks, and yield tallying.

### `U4` (`240.004-T`): `R9` Fast-Preflight Ordering, Per-Test Histograms (`P50`/`P90`/`P99`) & Suite Governance

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: medium`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/gates/suite_governance.go` (new)
  - `internal/gates/suite_governance_test.go` (new)
* **Implementation Specification**:
  - Define `SuiteGovernanceSchemaVersion = "1.0.0"`. Export `RunOrderedPreflightStages(ctx context.Context, stages []PreflightStageSpec) (OrderedPreflightReport, error)` requiring all four canonical fast preflight stages (`env_check`, `lf_encoding`, `state_ownership`, `contract_check`) to be present and ordered strictly ahead of `compile_or_test` and `review` (`ErrPreflightOrderInvalid` if omitted or out of order), halting immediately with `AbortedBeforeCompile: true` when any fast preflight fails.
  - Export `ParseGoTestJSONTimings(rawJSONL []byte) ([]TestTimingSample, error)` and `ComputeTestDurationHistogram(samples []TestTimingSample) (TestDurationHistogram, error)`: validate `utf8.Valid(rawJSONL)`, split lines strictly on `\n` (`0x0A`, never `U+0085`), ignore package-level `Test == ""` events for per-test percentiles, exclude parent test durations from `TotalMs` / package totals when leaf subtests (`TestParent/...`) are present, convert `Elapsed` via `math.Round(elapsed * 1000)` rejecting negative/`NaN`/`Inf` values, and reject 0-executed-test or 100%-skipped streams as `ErrVacuousTimingStream`.
  - Export `ValidateSuiteGovernancePolicy(nowUTC time.Time, req SuiteGovernanceRequest, trustedPubKey ed25519.PublicKey) error` and `ValidateParallelismExperiment(spec ParallelismExperimentSpec) error`:
    * **Unconditionally non-waivable invariants**: reject `req.TimeoutSeconds <= 0` or `req.BaselineTimeoutSeconds <= 0` (`ErrInvalidSuiteTimeout`, preventing `go test -timeout 0` infinite-timeout bypass), `!req.MandatoryFullSuiteCIEnabled` (`ErrMandatoryFullSuiteDisabled`), and any composite/cached `PASS` claim where a constituent package failed or was omitted (`ErrMaskedCompositeSuiteFailure`) — **no waiver can ever override these**.
    * **Ed25519-authenticated waivers for skips/tags/timeout increases**: reject `-skip` (`ErrUnapprovedTestSkip`), `-tags` (`ErrUnapprovedBuildTagFilter`), or `req.TimeoutSeconds > req.BaselineTimeoutSeconds` (`ErrUnapprovedTimeoutIncrease`) unless: (a) `len(trustedPubKey) == ed25519.PublicKeySize` (sourced from operator-pinned committed `HEAD:.gsd/config.yaml` `overrides.suite_governance_pubkey_hex` in CLI mode — never from `--input` JSON or unpinned agent CLI flags — failing closed when absent as in default/AFK dark mode), (b) `ed25519.Verify` succeeds over length-prefixed canonical `(OperatorID, Scope, ApprovedSkipFlags, ApprovedBuildTags, MaxTimeoutSeconds, IssuedAtUTC, ExpiresAtUTC, Reason)` with non-empty `OperatorID`/`Reason` and `IssuedAtUTC <= nowUTC < ExpiresAtUTC`, AND (c) **the signed fields strictly authorize the actual invocation** (`waiver.Scope == req.Scope`, `req.SkipFlags ⊆ waiver.ApprovedSkipFlags`, `req.BuildTags ⊆ waiver.ApprovedBuildTags`, and `req.TimeoutSeconds <= waiver.MaxTimeoutSeconds`, rejecting valid signatures with mismatched scope, unapproved flags, or exceeded timeout ceiling with `ErrWaiverAuthorizationMismatch`). Emit `waiver_applied` (`bool`) and `trusted_pubkey_sha256` (`string`, empty when unused) in the structured report.
* **Verification (`AC4`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestSuiteGovernance ./internal/gates` (`240.004-T:TestSuiteGovernance` non-panicking RED stub) verifying pre-compile abort, missing-stage rejection, LF-only `go test -json` `P50`/`P90`/`P99` accuracy (excluding `Test == ""` and parent+subtest double-counting, rejecting 100%-skip streams), `-timeout 0` rejection, unwaivable `ErrMandatoryFullSuiteDisabled`/`ErrMaskedCompositeSuiteFailure`, and real `crypto/ed25519` waiver verification including valid-signature-but-mismatched-scope/flags/timeout-ceiling refusal (`ErrWaiverAuthorizationMismatch`), expiry, and missing-pubkey refusal.

### `U5` (`240.005-T`): `R17` Lean Milestone Summary & Automated Git/Receipt Provenance Linter

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: medium`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/gates/provenance_linter.go` (new)
  - `internal/gates/provenance_linter_test.go` (new)
* **Implementation Specification**:
  - Define `ProvenanceReportSchemaVersion = "1.0.0"`, `MaxCanonicalSummaryBytes = 20 * 1024`, `CompactReceipt`, `CitedPhaseEvent`, `ModelClaim`, `MilestoneSummary`, `ProvenanceViolation`, and `ProvenanceReport`.
  - Export `ValidateMilestoneProvenance(ctx context.Context, workspaceRoot string, summary MilestoneSummary, receipts []CompactReceipt) (ProvenanceReport, error)`:
    1. Reject non-UTF-8 inputs (`!utf8.Valid`), summary payloads exceeding `MaxCanonicalSummaryBytes` (`PROVENANCE_SUMMARY_OVERSIZED`), or anchored secret tokens (`\bgh[pousr]_[A-Za-z0-9_]{20,}\b`, `github_pat_[A-Za-z0-9_]{20,}`, `\bsk-[A-Za-z0-9_-]{20,}\b`, `\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`, `-----BEGIN [A-Z ]*PRIVATE KEY-----`, `\bBearer\s+[A-Za-z0-9._\-]{20,}`) across summary or receipt content (`PROVENANCE_SECRET_DETECTED`) — **never echoing raw matched secret substrings** in `ProvenanceViolation` or JSON output (emit only rule ID and artifact/field path).
    2. Resolve `workspaceRoot` via `filepath.EvalSymlinks` + `ops.ResolveContainedPath`, build git env from `gates.SanitizedGitEnv()` while stripping `GIT_CONFIG_*` and appending `GIT_CEILING_DIRECTORIES=<filepath.Dir(resolvedWS)>` plus workspace-contained `TEMP`/`TMP`/`TMPDIR`, verify `git --no-optional-locks rev-parse --show-toplevel` matches `resolvedWS` via `os.SameFile` (preventing parent-repo escape when `SanitizedGitEnv` drops ceiling vars), validate 40/64-hex commit OIDs (`!strings.HasPrefix(oid, "-")`), run `git --no-optional-locks show -s --format=%H|%cI <oid>^{commit}`, parse `%cI` and strict-`Z` UTC `CitedPhaseEvent.TimestampUTC` into `time.Time`, and compare `.UTC().Truncate(time.Second)` (`PROVENANCE_COMMIT_NOT_FOUND` / `PROVENANCE_COMMIT_TIMESTAMP_MISMATCH`, catching `fabf0046`/`5f91f25f` mismappings without false failures on committer timezones or sub-second receipt nanos).
    3. Read linked receipts via `ops.ReadContainedReviewFile` (propagating containment/oversize/permission errors distinctly from `fs.ErrNotExist`), compute actual on-disk byte SHA-256 digests (`R13`), and reject missing receipts, digest mismatches (`PROVENANCE_RECEIPT_HASH_MISMATCH`), or scope mismatches (`PROVENANCE_SCOPE_MISMATCH`).
    4. Verify strictly non-decreasing `EventSeq` and UTC `TimestampUTC` across ordered milestone events (`PROVENANCE_EVENT_SEQUENCE_INVALID`), and verify every model route in `summary.ClaimedDistinctModels` is backed by a verified receipt's `ReviewerModels` (`PROVENANCE_UNBACKED_MODEL_CLAIM`).
* **Verification (`AC5`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestValidateMilestoneProvenance ./internal/gates` (`240.005-T:TestValidateMilestoneProvenance` non-panicking RED stub) using temporary `git init` repos (pinned `GIT_CEILING_DIRECTORIES` + workspace `TEMP`/`TMP`/`TMPDIR`, local repo config only) covering parent-repo escape refusal, sub-second UTC vs non-UTC `%cI` matching, swapped commit citations, `> 20 KB` summaries, on-disk CRLF/byte receipt drift, sequence inversions, unbacked model claims, and redacted secret reporting.

### `U6` (`240.006-T`): `R7` Phase-Scoped Capability Metadata & Tool Health Reuse Cache

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: XS`, `complexity: low`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/ops/capabilitycache.go` (new)
  - `internal/ops/capabilitycache_test.go` (new)
* **Implementation Specification**:
  - Export concurrency-safe `PhaseCapabilityCache` in `package ops` (intended for Stage/Ship Step 0.0–Step 6 capability probing):
    * `ProbeOrReuseSurface(ctx context.Context, workspaceRoot, phaseID, surfaceID string, probeFn func(context.Context) (SurfaceHealthSnapshot, error)) (CompactSurfaceProjection, bool, error)`: validates and canonicalizes `workspaceRoot` containment on **every** call (never cached away), keys cached entries by `(resolvedWorkspaceRoot, phaseID, surfaceID)`, executes `probeFn` at most **once** per `(resolvedWorkspaceRoot, phaseID, surfaceID)` without caching caller-context-cancelled `ctx.Err()` aborts, and returns `reused == true` with a compact `SchemaDigestSHA256` + tool-count projection on subsequent sub-steps within the same phase.
    * `RunMandatoryIndexSync(ctx context.Context, workspaceRoot string, syncFn func(context.Context) error) error`: always validates `workspaceRoot` and executes `syncFn` without caching so mandatory Step 0.1 / Step 6 index-freshness checks are never skipped.
    * `EvaluateDynamicToolSearch(phaseID, surfaceID string, loadedInSession bool, dynamicSearchHits int, hasDeclaredFallback bool) ToolSearchVerdict`: returns `ToolVerdictOKLoaded` (`0` false `TOOL_UNAVAILABLE`) when `loadedInSession == true && dynamicSearchHits == 0`; emits `TOOL_DEGRADED` log token at most **once** per `(phaseID, surfaceID)` state transition (`DegradedLoggedOnce: true`), and blocks duplicate rebind retries within the same phase (`RebindAttemptsBlocked`).
* **Verification (`AC6`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestPhaseCapabilityCache ./internal/ops` (`240.006-T:TestPhaseCapabilityCache` non-panicking RED stub) proving `<= 1` probe per `(resolvedRoot, phaseID, surfaceID)`, multi-root cache isolation, non-caching of cancelled `ctx`, `0` false `TOOL_UNAVAILABLE` on empty dynamic search when loaded, single `TOOL_DEGRADED` transition log, `0` duplicate rebind retries, and uncached root/index checks.

### `U7` (`240.007-T`): `R8` Thread-Scoped Idle-Sleep Inhibition Adapter & OS-Verified Suspension Accounting

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: medium`, Execution posture: `test-first`
* **File Budget (3 files)**:
  - `internal/ops/sleepinhibit.go` (new)
  - `internal/ops/sleepinhibit_windows.go` (new)
  - `internal/ops/sleepinhibit_test.go` (new)
* **Implementation Specification**:
  - `internal/ops/sleepinhibit.go` (100% portable Go stdlib across Windows, Linux, and macOS, owning the default non-Windows `noop_unsupported` hooks with `Acquired: false, Released: false`):
    * Define `InhibitionAdapterMode` (`"disabled"`, `"windows_thread_execution_state"`, `"noop_unsupported"`), `InhibitionRunResult` (`AdapterMode`, `Acquired`, `Released`, `AcquireThreadID`, `ReleaseThreadID`, `ManualOrS4SleepPrevented: false`), `PowerInterval` (`StartUTC`, `EndUTC`, `OSVerifiedSuspend bool`, `Source string`), and `SuspensionAccountingResult` (`WallClockMs`, `VerifiedSuspendedMs`, `UnverifiedGapMs`, `ActiveBudgetChargedMs`, `BudgetExceeded bool`).
    * Export `WithThreadScopedIdleInhibition(ctx context.Context, enabled bool, fn func(context.Context) error) (res InhibitionRunResult, err error)`:
      - When `!enabled`, run `fn(ctx)` with `AdapterMode: "disabled"`.
      - When `enabled`: call `runtime.LockOSThread()` and **immediately** register a single `defer` (before `acquireThreadIdleInhibition()`) that recovers any panic, releases `releaseThreadIdleInhibition()` recording `ReleaseThreadID` iff `acquired == true`, calls `runtime.UnlockOSThread()` unconditionally (guaranteeing zero OS-thread pin leaks even if `acquire` itself fails or panics), and re-panics any recovered panic value. Never invoke `powercfg` or modify global host power profiles, and explicitly set `ManualOrS4SleepPrevented = false`.
    * Export `ComputeSuspensionAdjustedDuration(wallStartUTC, wallEndUTC time.Time, budgetMs int64, intervals []PowerInterval) (SuspensionAccountingResult, error)`:
      - Validate `wallEndUTC >= wallStartUTC` and valid interval bounds; clamp and merge overlapping `OSVerifiedSuspend == true` intervals within `[wallStartUTC, wallEndUTC]`; clamp and merge overlapping `OSVerifiedSuspend == false` intervals separately into `UnverifiedGapMs`; and compute `ActiveBudgetChargedMs = max(0, WallClockMs - VerifiedSuspendedMs)` without deducting any `UnverifiedGapMs`.
  - `internal/ops/sleepinhibit_windows.go` (`//go:build windows`):
    * Override `platformAcquireIdleInhibition` / `platformReleaseIdleInhibition` in `init()` using `kernel32.dll` `SetThreadExecutionState` (`esContinuous = 0x80000000`, `esSystemRequired = 0x00000001`) and `GetCurrentThreadId` (with an injectable test seam restored via `t.Cleanup`).
* **Verification (`AC7`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestSleepInhibitionAndSuspensionAccounting ./internal/ops` (`240.007-T:TestSleepInhibitionAndSuspensionAccounting` non-panicking RED stub) verifying both default `noop_unsupported` behavior and injected/Windows TID-locked `AcquireThreadID == ReleaseThreadID` across normal exit, acquire-error, context cancellation/timeout, error return, and forced `panic("boom")`, plus `212-S` Run 7 S4 hibernation math and `GOOS=linux go test -c ./internal/ops` + `GOOS=darwin GOARCH=arm64 go test -c ./internal/ops` test-binary compilation.

### `U8` (`240.008-T`): `R10` Deliverable vs Support/Repair Overhead Progress Accounting

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: XS`, `complexity: low`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/gates/progress_accounting.go` (new)
  - `internal/gates/progress_accounting_test.go` (new)
* **Implementation Specification**:
  - Define `ProgressReportSchemaVersion = "1.0.0"`, `TaskOriginKind` (`OriginDeliverable = "original_deliverable"`, `OriginSupportOrRepair = "support_or_repair"`), `TrackedProgressItem`, `BlockerRecord`, `RemainingBudgets`, `ProgressReportInput`, and `ProgressReport` (`SchemaVersion`, `OriginalDeliverablesDone` e.g. `"2/7"`, `OriginalDeliverablesCount`, `OriginalDeliverablesCompleted`, `OriginalDeliverablesPct`, `SupportOrRepairTasksDone` e.g. `"7/7"`, `AggregateShipmentTasksDone` e.g. `"9/14"`, `FeatureComplete bool`, `CriticalPathBlockers []BlockerAgeEntry`, `MaxBlockerAgeSeconds int64`, `Budgets RemainingBudgets`, `NextConcreteAction string`).
  - Export `BuildProgressReport(nowUTC time.Time, in ProgressReportInput) (ProgressReport, error)` and `ValidateFeatureCompletionClaim(report ProgressReport, claimedPct *float64, proseSummary string) error`:
    * Validate every item's `Origin` against the closed 2-value `TaskOriginKind` enum, guard `OriginalDeliverablesCount == 0 -> OriginalDeliverablesPct = 0.0` (never producing `math.NaN()`/`+Inf` in JSON), require non-empty `NextConcreteAction` when `!FeatureComplete` or blockers exist (`ErrMissingNextConcreteAction`), validate `OpenedAtUTC <= nowUTC`, compute exact blocker ages in seconds, set `FeatureComplete = (OriginalDeliverablesCount > 0 && OriginalDeliverablesCompleted == OriginalDeliverablesCount && len(CriticalPathBlockers) == 0)`, and fail closed (`ErrMisleadingAggregateCompletion`) whenever `!report.FeatureComplete` and a caller/prose claim asserts feature completion (`100%`) or substitutes the aggregate task ratio/percentage for `OriginalDeliverablesDone`/`OriginalDeliverablesPct`.
* **Verification (`AC8`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestProgressAccounting ./internal/gates` (`240.008-T:TestProgressAccounting` non-panicking RED stub) covering the `212-S` `2/7` vs `7/7` (`9/14` and `9/15` aggregate) fixture, `0`-deliverable `NaN`-safety, blocker-age math, and dynamic aggregate-ratio completion rejection.

### `U9` (`240.009-T`): `R18` Reference Workload `P50`/`P95` Benchmarking & Non-Waiving Timebox Guard

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: low`, Execution posture: `test-first`
* **File Budget (2 files)**:
  - `internal/eval/benchmark/rollout.go` (new)
  - `internal/eval/benchmark/rollout_test.go` (new)
* **Implementation Specification**:
  - Extend `package benchmark` in `internal/eval/benchmark/rollout.go` (leaving `benchmark.go` untouched and defining `RolloutBenchmarkSchemaVersion = "1.0.0"` without colliding with `benchmark.SchemaVersion`):
    * Define `DefaultProvisionalOverheadLimit = 0.05` (`5%`), default non-SLA `PhaseExperimentTargets` (`planning: 15m`, `harness: 10m`, `reviews: 20m`, `coordination: 2m`), `WorkloadPhaseRun`, `RolloutBenchmarkSpec`, and `RolloutBenchmarkReport`.
    * Export `EvaluateRolloutBenchmark(spec RolloutBenchmarkSpec) (RolloutBenchmarkReport, error)`:
      - Reject empty baseline/candidate slices (`ErrEmptyBenchmarkSamples`), `TotalDurationMs <= 0`, negative `InstrumentationMs`/`PreflightMs`, or `InstrumentationMs + PreflightMs > TotalDurationMs` (eliminating `0/0` `math.NaN()`/`+Inf` JSON panics), and default `ProvisionalOverheadLimit <= 0` to `DefaultProvisionalOverheadLimit` (`0.05`).
      - Compute baseline vs candidate `P50Ms`/`P95Ms`, `CandidateOverheadRatio`, `WithinProvisionalOverheadTarget`, and `DefectRecallPreserved = (CandidateC1DefectsCaught >= BaselineC1DefectsCaught)`.
      - **Fail closed (`ErrUnsafeTimeboxGateBypass`)** across both baseline and candidate runs if any sample sets `AutoGateBypassTriggered == true` or `WaivedQualityGateOnTimebox == true`; exceeding a `PhaseExperimentTarget` emits `TIMEBOX_EXPERIMENT_EXCEEDED` telemetry only (`AutoGateBypassCount == 0`).
* **Verification (`AC9`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestEvaluateRolloutBenchmark ./internal/eval/benchmark` (`240.009-T:TestEvaluateRolloutBenchmark` non-panicking RED stub) covering `P50`/`P95` math, `0`-duration/negative input rejection, `<= 5%` vs `> 5%` overhead, `U1h` `3`-defect recall check, timebox telemetry, and `ErrUnsafeTimeboxGateBypass`.

### `U10` (`240.010-T`): CLI `gsd gate` Subcommands for Cadence, Suite Governance, Provenance, Progress & Review Governance

* **Surface / Sizing**: `harness-surface:harness-architect`, `size: S`, `complexity: medium`, Execution posture: `test-first`
* **Depends On**: `U2` (`240.002-T`), `U3` (`240.003-T`), `U4` (`240.004-T`), `U5` (`240.005-T`), `U8` (`240.008-T`)
* **File Budget (3 files)**:
  - `internal/cli/cli.go` (modified)
  - `internal/cli/efficiency_gates.go` (new)
  - `internal/cli/efficiency_gates_test.go` (new)
* **Implementation Specification**:
  - In `internal/cli/cli.go`, add five subcommand cases to `runGate` and update **both** top-level `Usage` and `GateUsage`: `"cadence-check"`, `"suite-governance"`, `"provenance-check"`, `"progress-report"`, and `"review-governance"`.
  - In `internal/cli/efficiency_gates.go`, implement `runGateCadenceCheck` (`mode: "plan-simulation" | "red-receipt"`), `runGateSuiteGovernance` (loading any trusted Ed25519 operator public key strictly from committed `HEAD:.gsd/config.yaml` `overrides.suite_governance_pubkey_hex` via `SanitizedGitEnv` + `GIT_CEILING_DIRECTORIES` `git show HEAD:.gsd/config.yaml` — never from `--input` JSON or ad-hoc CLI flags — and emitting `waiver_applied` + `trusted_pubkey_sha256`), `runGateProvenanceCheck`, `runGateProgressReport`, and `runGateReviewGovernance` (`mode: "tier-precedence" | "coverage-matrix" | "ack-preflight" | "findings-yield"`):
    * Accept `--workspace <dir>` (default `"."`), `--input <rel_or_contained_json_path>` read via `ops.ReadContainedReviewFile(workspace, inputPath, 1<<20)`, and on `review-governance` require a **separate caller-owned `--context-file <rel_or_contained_json_path>`** (`ReviewAuthorityContext` carrying caller-authoritative `SubjectID`, `CandidateHeadOrTreeOID`, `Cycle`, `ExpectedReviewID`, `PriorCompletedAttempts`, `ChangedFiles`, `NeighborFiles`, `AssignedRequiredPaths`, and `AllowedScopePaths` across **all four** `review-governance` modes so untrusted reviewer payloads in `--input` can never self-supply expectations; fingerprints are verified directly against `CandidateHeadOrTreeOID` / workspace files and any `SubjectID`/`CandidateHeadOrTreeOID`/`ReviewID` mismatch between `--context-file` and `--input` fails closed with exit `1`). Validate `utf8.Valid` and decode all JSON inputs via `json.NewDecoder` with `DisallowUnknownFields()` + trailing-token rejection, and accept `--json`.
    * **Bootstrap, Activation Boundary & Canonical Input Handoffs**:
      - *Bootstrap of `247-S`*: Because `U10` does not exist prior to `247-S` execution, `247-S` pre-claim uses existing `gsd harness resolve --shipment 247-S` and `gsd gate pipeline-topology --phase pre_claim`. Once `240.010-T` (`U10`), `240.011-T` (`U11`), and `240.012-T` (`U12`) land on the `247-S` branch and rebuild `.bin/gsd(.exe)`, `247-S`'s own Ship Step 4 local review (`review` skill), pre-PR suite check, and Step 6 closure (`provenance-check`, `progress-report`) invoke the new `gsd gate` subcommands directly; for all subsequent shipments (`248-S+`), pre-approval/pre-claim `cadence-check` is also active at Stage Step 3/5 and Ship Step 0.5/4.6.
      - *Canonical caller input builders*: Stage Step 3/5 constructs `cadence-check --mode plan-simulation` JSON from harvested `.backlogit/queue/<feature_id>*.md` dependencies and declared `open_red` metadata (halting harvest/assembly on exit `!= 0`); Ship Step 0.5/4.6 constructs `cadence-check --mode red-receipt` JSON from captured compiler exit code + raw test stdout/stderr logs + task RED roster (refusing task transition on exit `!= 0`); `review` skill Steps 2, 3.5, and 4 write caller-owned `--context-file` under `.gsd/runtime/tmp/` from `git diff` + candidate revision OID + prior manifest attempts and pass reviewer outputs via `--input` to `review-governance`; Ship Step 4 runs `suite-governance` ahead of full-suite compilation; and Ship Step 6 runs `provenance-check` and `progress-report` over closure/handoff receipts.
    * Return exit code `0` on pass, exit code `1` on policy/gate violation (`BLOCKED`), and exit code `2` on invalid CLI flags, missing `--context-file`, unknown JSON fields, invalid UTF-8, or path-containment errors, emitting canonical LF JSON output.
* **Verification (`AC10`)**:
  - Canonical whole-suite `go test ./...` in snapshot plus targeted diagnostic `go test -v -count=1 -run TestEfficiencyGatesCLI ./internal/cli` (`240.010-T:TestEfficiencyGatesCLI` non-panicking RED stub covering all five new subcommands, `--context-file` vs `--input` mismatch rejection across `review-governance` modes, `HEAD:.gsd/config.yaml` pubkey loading in `suite-governance`, `0`/`1`/`2` exits, and `DisallowUnknownFields()`), keeping the already-green `ops.DefaultRegistry().ProjectionAllowlist()` `PAR-01` invariance assertion in a separate non-roster characterization test (`TestEfficiencyGatesProjectionAllowlistCharacterization`, honoring `195-S`).

### `U11` (`240.011-T`): `B2E20BBF` + `R3` Review Skill Template/Mirror Precedence & Contract Suite

* **Surface / Sizing**: `harness-surface:none`, `size: S`, `complexity: low`, Execution posture: `test-first`
* **Depends On**: `U3` (`240.003-T`), `U10` (`240.010-T`)
* **Cadence Linkage (`R2` `open_red` / `wave_deferred`)**: Modifying `.github/skills/review/SKILL.md` in Wave B creates an explicit, bounded `open_red` manifest-checksum delta (`IntroducedByTaskID: 240.011-T` -> `GreenMakerTaskID: 240.012-T`, closed when `U12` updates `.gsd/harness-manifest.yaml`).
* **File Budget (3 files)**:
  - `templates/skills/review/SKILL.md.tmpl` (modified)
  - `.github/skills/review/SKILL.md` (modified)
  - `internal/verifyworkspace/review_tier_precedence_contract_test.go` (new)
* **Implementation Specification**:
  - Apply parallel hunks to `templates/skills/review/SKILL.md.tmpl` and `.github/skills/review/SKILL.md` (preserving existing lines such as the historical `Python Reviewer` row documented in `.gsd/harness-manifest.yaml` line 267 while maintaining exact placeholder-substituted parity across all modified/added sections for `{{DOCS_CLOSURE}}`, `{{DOCS_ROOT}}`, `{{BACKLOG_DIRECTORY}}`, `{{DOCS_COMPOUND}}`, `{{DOCS_MEMORY}}`, and `{{SECURITY_REVIEW_PATTERNS}}`) and narrow existing unconditional `BLOCKED` / `P0`/`P1` sentences in lockstep (`174-S` Lesson 1):
    1. **Two-Tier Gate Precedence (`B2E20BBF` / `P-014.1`)**: define **`Tier A` Behavioral, Security, Evidence-Integrity & Control-Plane Gates (`tier_a_behavioral`)** (fail-closed default covering `TDD` RED-to-GREEN evidence, `BDD` scenarios, compile/runtime correctness, security/containment, `RC-1`/`RC-4`/`RC-11` evidence integrity, `.github/**` + `templates/**` + `schemas/**` + `.gsd/**` + `scripts/**`, all `P0` or `gated_auto` findings, and `ART-01`/`ART-02`/`PAR-01`/`DOC-01`/frontmatter gates) ahead of **`Tier B` Pure Prose Semantic-Consistency Gates (`tier_b_semantic`)** (non-`P0` narrative wording/phrasing on PR bodies, `{{DOCS_ROOT}}/**` non-frontmatter prose, and `{{BACKLOG_DIRECTORY}}/**` non-frontmatter prose). Mandate `Tier A` short-circuiting (`SuppressTierBLoops: true`) and the `SubjectID`-bound **`MaxSemanticProsePasses = 1`** cap via `gsd gate review-governance --mode tier-precedence` (reclassifying `semanticPassesCompleted >= 1` pure `Tier B` `P1` findings to effective severity `P2` with `0` open `P0`/`P1` and requiring concrete follow-up item IDs or residual-risk notes before `READY_WITH_FOLLOWUPS`).
    2. **Coverage Matrix, `<= 5s` Upfront `ACK` Preflight & Yield Accounting (`EF9402A4` `R3`)**: wire `gsd gate review-governance` into Step 2 (`--mode coverage-matrix`, preserving `>= 3` distinct adversarial models and cycle-2+ changed+1-hop-neighbor scoping), Step 3.5 (`--mode ack-preflight`, `<= 5s` bound `ACK:<review_id>:<source_fingerprint>`, `AssignedRequiredPaths ⊆ ReadPaths ⊆ AllowedScopePaths`, `leaf_depth <= 1`), and Step 4 (`--mode findings-yield`, logging `true_positive`, `duplicate`, `invalid_evidence`).
* **Verification (`AC11`)**:
  - `go test -v -count=1 -run TestReviewTierPrecedenceContract ./internal/verifyworkspace` verifying required `P-014.1`/`R3`/`gsd gate review-governance --context-file` clauses, lockstep narrowing of readiness rules, zero unresolved `{{...}}` in `.github/skills/review/SKILL.md`, and exact full-document placeholder-substituted parity between `templates/skills/review/SKILL.md.tmpl` (rendered with `.gsd/harness-manifest.yaml` `variables_used`) and `.github/skills/review/SKILL.md` modulo an explicit closed 2-occurrence allowlist for the pre-existing `Go Reviewer` vs historical `Python Reviewer` token documented in `.gsd/harness-manifest.yaml` line 267.

### `U12` (`240.012-T`): `B2E20BBF` `P-014.1` Workflow Policy Precedence, `.gsd/harness-manifest.yaml` Checksum Sync & Candidate-Overlay Snapshot Verification

* **Surface / Sizing**: `harness-surface:none`, `size: S`, `complexity: low`, Execution posture: `standard`
* **Depends On**: `U1` (`240.001-T`), `U6` (`240.006-T`), `U7` (`240.007-T`), `U9` (`240.009-T`), `U10` (`240.010-T`), `U11` (`240.011-T`)
* **File Budget (3 files)**:
  - `templates/policies/workflow-policies.md.tmpl` (modified)
  - `.github/policies/workflow-policies.md` (modified)
  - `.gsd/harness-manifest.yaml` (modified)
* **Implementation Specification**:
  - In `templates/policies/workflow-policies.md.tmpl` (using `{{BACKLOG_DIRECTORY}}` and `{{DATE}}` placeholders, never hardcoded `.backlogit` or literal dates in the template) and `.github/policies/workflow-policies.md` (`BACKLOG_DIRECTORY=.backlogit`, new row date `2026-11-22`), narrow `P-014` Statement/Postcondition in lockstep (`174-S` Lesson 1), add subsection **`### P-014.1 — Two-Tier Review-Gate Precedence (Behavioral TDD/BDD Gates Ahead of Single-Pass Semantic Prose Gates)`** (specifying `Tier A` fail-closed behavioral/control-plane/evidence-integrity precedence, `SubjectID`-bound `MaxSemanticProsePasses = 1` with `<= P2` reclassification and mandatory follow-up/residual-risk disclosure, and named Stage/Ship gate invocation points for `gsd gate review-governance`, `cadence-check`, `suite-governance`, `provenance-check`, and `progress-report`), and append **`1.48.0`** to `## Amendment Log` (preserving historical `1.0.0`–`1.47.0` rows untouched).
  - In `.gsd/harness-manifest.yaml`, recompute and update canonical LF-normalized SHA-256 `checksum` entries directly over raw LF bytes (never via PowerShell `>` or `Out-File` redirection, honoring `115-S`) for `.github/skills/review/SKILL.md` and `.github/policies/workflow-policies.md` ONLY (resolving the `240.011-T -> 240.012-T` `open_red` checksum delta while leaving `.gsd/carry-forward.yaml` and `.mcp.json` untouched).
  - Execute **Terminal Candidate-Overlay Snapshot Verification** inside `.gsd/runtime/tmp/verify-snapshot-247-S` with pre-created sibling `.gsd/runtime/tmp/go-tmp-247-S`:
    * Pin `main` inside the clone to the outer repository's exact `main` commit OID, overlay the `28` owned `240-F` candidate paths (excluding `.gsd/carry-forward.yaml`, `.mcp.json`, `.gsd/runtime/`, `.gsd/worktree-baseline.json`, `.gsd/gates/`, and `references/*`), run `git -C .gsd/runtime/tmp/verify-snapshot-247-S --literal-pathspecs add -N -- <new_candidate_paths>` inside the snapshot clone only, and verify `git -C .gsd/runtime/tmp/verify-snapshot-247-S diff --name-only main --` equals the exact `28` owned `240-F` paths.
    * Set `GSD_HOME` to the snapshot root (and pass `--gsd-home .` where supported), set `TEMP`, `TMP`, `TMPDIR`, `GOTMPDIR`, `GOCACHE`, `AGENT_TEMP_DIR`, and `GIT_CEILING_DIRECTORIES` to the pre-created sibling `.gsd/runtime/tmp/go-tmp-247-S`, build `go build -o .bin/gsd.exe ./cmd/gsd`, parse JSON outputs (not exit codes alone!) from `gate line-endings --base main --json` (`0` findings), `gate pre-review --base main --json` (`0` non-historical findings across `ART-01`, `ART-02`, `PAR-01`, `DOC-01`), and `verify-workspace --workspace . --json` (`0` `blockers`, `0` `strict_schema_blockers`, `0` `unresolved`, `0` checksum drift), run `go vet ./...` and `go test -count=1 ./...` (with full cross-platform green execution required on Ubuntu CI `test` & `ci gate`, explicitly accounting for the pre-existing native-Windows `internal/deploy` rename `82469288` / KBDB host limitation documented in `246-S`), and remove `.gsd/runtime/tmp/verify-snapshot-247-S` and `.gsd/runtime/tmp/go-tmp-247-S`.
* **Verification (`AC12`)**:
  - Terminal snapshot JSON assertions report exact `28`-path diff scope, `0` `verify-workspace` blockers, `0` checksum drift, `0` non-historical `pre-review` / `line-endings` findings, and green `go vet` / `go test`.

---

## 4. Dependency Graph

```text
Wave A (Parallel Independent Foundations — 0 shared files):
  U1 (240.001-T: internal/ops/atomicwrite_adapters*)
  U2 (240.002-T: internal/gates/cadence_compat*)
  U3 (240.003-T: internal/ops/reviewgovernance*)
  U4 (240.004-T: internal/gates/suite_governance*)
  U5 (240.005-T: internal/gates/provenance_linter*)
  U6 (240.006-T: internal/ops/capabilitycache*)
  U7 (240.007-T: internal/ops/sleepinhibit*)
  U8 (240.008-T: internal/gates/progress_accounting*)
  U9 (240.009-T: internal/eval/benchmark/rollout*)

Wave B1 (CLI Gate Exposure):
  U10 (240.010-T: internal/cli/cli.go + efficiency_gates*) <-- depends on U2, U3, U4, U5, U8

Wave B2 (Review Skill Integration — wave_deferred checksum sync to U12):
  U11 (240.011-T: review/SKILL.md{.tmpl,} + contract test) <-- depends on U3, U10

Wave C (Terminal Policy Parity, Manifest Sync & Snapshot Verification):
  U12 (240.012-T: workflow-policies.md{.tmpl,} + .gsd/harness-manifest.yaml) <-- depends on U1, U6, U7, U9, U10, U11
```

The DAG has `12` nodes, maximum depth `4` (`Wave A -> U10 -> U11 -> U12`), `0` cycles, and `28` disjoint owned files (`0` inter-task overlaps).

---

## 5. Decisions, Risks, and Caveats

* **Cross-Runtime Optional Binary Discovery & Isolation (`WP-2` & Security Prevention in `U1`)**: `Python` runs with `-I -B -c` and `Node.js` strips `NODE_OPTIONS`/`NODE_PATH` while decoding with `{ fatal: true, ignoreBOM: true }`; Windows Store `WindowsApps\python.exe` stubs are filtered via `sys.version_info[0] >= 3`, and ancestor + leaf symlink/reparse checks prevent temp-file escape.
* **Immediate `defer runtime.UnlockOSThread()` & Panic Safety (`WP-1` Prevention in `U7`)**: Registering `defer` immediately after `runtime.LockOSThread()` (before `acquireThreadIdleInhibition()`) guarantees zero leaked OS-thread pins or execution-state handles across acquire-error, normal, cancel, error, and panic paths.
* **Fail-Closed `Tier A` Default & Lockstep `P-014` Narrowing (`D5` in `U3`/`U11`/`U12`)**: Keeping `.github/**`, `templates/**`, `schemas/**`, `.gsd/**`, `scripts/**`, `EvidenceIntegrityImpact` (`RC-1`/`RC-4`/`RC-11`), `P0`, `gated_auto`, and `ART-01`/`ART-02`/`PAR-01`/`DOC-01`/frontmatter checks in `Tier A` — and requiring `SubjectID`-bound attempt validation plus `<= P2` reclassification and non-empty follow-up disclosure — prevents any security, policy, or evidence-integrity defect from being downgraded as `Tier B` prose.

---

## 6. Plan Hardening Signals

* **public API, schema, or contract change**: **Present** — introduces five CLI `gsd gate` subcommands (`cadence-check`, `suite-governance`, `provenance-check`, `progress-report`, `review-governance`), review skill/policy `P-014.1` tiering contracts, and cross-runtime `R12` producer helpers.
* **security, auth, permission, or compliance-sensitive behavior**: **Present** — `U1` writes files across `Python`/`Node.js` boundaries (symlink/reparse/temp containment), `U5` scans receipts/summaries for secret leaks and executes `git` subprocesses, and `U10` parses untrusted JSON inputs via contained readers.
* **migration, backfill, destructive data/config action, or irreversible step**: **Absent** (`P-015` post-merge cascade close will require normal per-closure operator approval at Ship Step 6, classified below).
* **external integration, operator checkpoint, or external dependency**: **Present** — invokes local `python`/`node`/`git` binaries and Windows `kernel32.dll` `SetThreadExecutionState` thread API.
* **high runtime, rollout, or rollback risk**: **Present** — modifies `.github/skills/review/SKILL.md`, `.github/policies/workflow-policies.md`, `internal/cli/cli.go`, and `.gsd/harness-manifest.yaml` checksums alongside dirty foreign worktree files.

Requires plan hardening: yes

---

## 7. Plan Hardening

### 7.1 Risk Triggers and Protected Invariants

1. **Foreign Dirty Worktree Preservation (`P-011`)**: `.gsd/carry-forward.yaml`, `.mcp.json`, and `references/*` MUST remain untouched across all 12 tasks; `.mcp.json` tool allowlist parity (`PAR-01`) is preserved by keeping `ops.DefaultRegistry()` `MCP: true` projections unchanged.
2. **Root/Reparse Containment & Subprocess Temp Pinning (`Principles III & IV`)**: `U1`, `U3`, `U5`, `U6`, and `U10` MUST read/resolve workspace paths via `ops.ReadContainedReviewFile` / `ops.ResolveContainedPath`; `U5` MUST append `GIT_CEILING_DIRECTORIES=<filepath.Dir(resolvedWS)>` and strip `GIT_CONFIG_*` after `SanitizedGitEnv()` while verifying `git rev-parse --show-toplevel`; and every `go test`, subprocess, snapshot, and `git push` invocation MUST pre-create `.gsd/runtime/tmp/go-tmp-247-S` (sibling to `.gsd/runtime/tmp/verify-snapshot-247-S`) and export `TEMP`, `TMP`, `TMPDIR`, `GOTMPDIR`, `GOCACHE`, `AGENT_TEMP_DIR`, and `GIT_CEILING_DIRECTORIES` pinned to `.gsd/runtime/tmp/go-tmp-247-S`.
3. **OS Thread Affinity & Zero Global Host Mutation (`R8` / `R13`)**: `U7` MUST register `defer` unlocking `runtime.UnlockOSThread()` immediately after `runtime.LockOSThread()` and release `SetThreadExecutionState(ES_CONTINUOUS)` on the exact OS thread when `acquired == true` across acquire-error, normal, timeout, error, and panic paths; `U5`/`U7` MUST mutate `0` global Git configs and `0` permanent host power profiles.
4. **Section-Scoped Rendered Template Parity & Manifest Checksum Integrity (`P-008` / `PAR-01`)**: `U11` and `U12` MUST preserve section-scoped placeholder-substituted parity across `templates/skills/review/SKILL.md.tmpl` <-> `.github/skills/review/SKILL.md` and `templates/policies/workflow-policies.md.tmpl` (`{{BACKLOG_DIRECTORY}}`, `{{DATE}}`) <-> `.github/policies/workflow-policies.md` (`1.48.0` Amendment Log row), narrow unconditional `P-014` / `review` prose in lockstep (`174-S` Lesson 1), track the `240.011-T -> 240.012-T` checksum delta as an explicit `open_red` / `wave_deferred` linkage, and compute `.gsd/harness-manifest.yaml` SHA-256 digests directly over raw LF bytes without shell redirection (`115-S`).

### 7.2 Consulted Institutional Learnings and Instructions

* `.github/instructions/go.instructions.md`, `.github/instructions/strict-safety.instructions.md`, `.github/instructions/concurrency.instructions.md`, and `.github/instructions/coding-discipline.instructions.md`.
* `docs/compound/093-S-review-loop-convergence.md` and `docs/compound/2026-09-17-174-s-cascade-close-and-14-round-review-lessons.md` (keeping executable `.github/**` + `templates/**` procedures and `RC-1`/`RC-4`/`RC-11` evidence integrity in `Tier A`, narrowing unconditional `P-014` statements in lockstep, and requiring tracked follow-up disclosure on `READY_WITH_FOLLOWUPS`).
* `docs/compound/2026-09-12-breaking-the-current-head-drift-review-loop.md` and `docs/compound/2026-08-03-post-merge-closure-branch-before-first-commit.md` (splitting code-affecting commits from evidence-anchor commits and creating `post-merge/240-f-...` before any `.backlogit/` closure mutation).
* `docs/compound/2026-10-06-in-repo-temp-containment-and-git-ceiling-directories.md` (pre-creating sibling `.gsd/runtime/tmp/go-tmp-247-S` and pinning `TEMP`, `TMP`, `TMPDIR`, `GOTMPDIR`, `GOCACHE`, `AGENT_TEMP_DIR`, and `GIT_CEILING_DIRECTORIES`).
* `docs/compound/2026-10-06-red-roster-attribution-preamble-calls.md` (`195-S`: rejecting preamble-only stub attribution in `U2` and separating `U10`'s already-green `ProjectionAllowlist` guard outside the RED roster).
* `docs/compound/2026-10-16-closure-evidence-window-timestamp-precision-and-fail-closed-event-parsing.md`, `docs/compound/2026-10-28-safe-operation-primitive-pitfalls.md`, and `docs/compound/2026-10-28-review-authority-admission-pitfalls.md` (`171-S`/`185-S`/`186-S`: `.UTC().Truncate(time.Second)` `%cI` comparisons, strict `\n` JSONL splitting, `utf8.Valid` + `DisallowUnknownFields()`, ancestor symlink/reparse checks, and `SubjectID`-bound review attempt validation).
* `docs/compound/115-S-109-F-checksum-and-branch-ownership-patterns.md` and `docs/research/2026-11-20-copilot-plan-and-workitem-review-escape-patterns.md` (raw LF manifest SHA-256 computation without shell redirection and `WP-1`..`WP-6` safeguards).

### 7.3 Strict-Safety ProposedAction Table (`Section 4.3 Contract`)

| ID | `ProposedAction` (`summary`, `targets`, `change_kind`, `rollback`, `approval_required`) | `ActionRisk` | `ActionResult` |
|---|---|---|---|
| `PA-1` | `summary`: Add workspace-root-bound Python and Node.js atomic write-boundary producer adapters with ancestor/leaf symlink/reparse refusal and LF/CRLF normalization; `targets`: `internal/ops/atomicwrite_adapters.go`, `internal/ops/atomicwrite_adapters_test.go`; `change_kind`: local edit; `rollback`: `git revert` of the `240.001-T` commit (or `git revert -m 1 <merge_commit_oid>` post-merge per `P-009`); `approval_required`: false | `moderate` | `planned` |
| `PA-2` | `summary`: Add deterministic Go governance, cadence, Ed25519 suite-governance, provenance, capability-cache, sleep-inhibition, progress, and rollout-benchmark packages plus `gsd gate` CLI subcommands; `targets`: `internal/gates/*`, `internal/ops/*`, `internal/eval/benchmark/rollout*`, `internal/cli/cli.go`, `internal/cli/efficiency_gates*`; `change_kind`: local edit; `rollback`: `git revert` of the corresponding task commits (or `git revert -m 1 <merge_commit_oid>` post-merge per `P-009`); `approval_required`: false | `moderate` | `planned` |
| `PA-3` | `summary`: Codify Two-Tier Review-Gate Precedence (`P-014.1`, `Tier A` fail-closed behavioral/TDD/BDD/control-plane/evidence-integrity first vs `Tier B` `SubjectID`-bound `MaxSemanticProsePasses = 1` prose cap) across `review` skill and `workflow-policies` (`1.48.0`) templates/mirrors and sync `.gsd/harness-manifest.yaml` LF SHA-256 checksums; `targets`: `templates/skills/review/SKILL.md.tmpl`, `.github/skills/review/SKILL.md`, `templates/policies/workflow-policies.md.tmpl`, `.github/policies/workflow-policies.md`, `.gsd/harness-manifest.yaml`; `change_kind`: config change; `rollback`: `git revert` of `240.011-T` and `240.012-T` commits (or `git revert -m 1 <merge_commit_oid>` post-merge per `P-009`) restoring prior templates, mirrors, and checksums; `approval_required`: false during branch authoring, gated at PR merge by `P-014` local readiness + `P-018` `copilot-review` + operator merge approval (or `P-017` `merge_approval_pre_authorized: true`) | `high` | `planned` |
| `PA-4` | `summary`: Create `post-merge/240-f-...` branch after feature PR merge and execute named-shipment closure (`gsd shipment cascade-close` or `shipment-reconcile` safe-close per Step 0d classifier) for `247-S` / `240-F`; `targets`: `.backlogit/queue/247-S.md`, `.backlogit/queue/240*`, `.backlogit/archive/*`, `docs/closure/*`; `change_kind`: migration; `rollback`: `P-009` merge revert (`git revert -m 1 <closure_merge_oid>`) of closure commit and restoration from `.backlogit/reconcile/` pre-close snapshot; `approval_required`: true (explicit per-closure live operator confirmation required under Constitutional Principle VII, `P-007` G6, and `P-017` — never pre-authorized by `merge_approval_pre_authorized`) | `destructive` | `planned` |

### 7.4 Runtime Verification and Operational Closure Specification (Target State for Queued `247-S`)

All checks below specify target verification and closure requirements that `Ship` **will** execute after claiming queued Shipment `247-S` (`247-S` is not yet executed):

* **Changed Runtime Surface**: `cli` (`gsd gate cadence-check`, `gsd gate suite-governance`, `gsd gate provenance-check`, `gsd gate progress-report`, `gsd gate review-governance`) plus core `internal/ops`, `internal/gates`, `internal/eval/benchmark`, `review` skill, and `workflow-policies` governance contracts.
* **Target Runtime Prechecks & Candidate-Overlay Snapshot Probes**:
  1. At Ship `pre_claim`, `Ship` must run `gsd gate pipeline-topology --mode agent --shipment 247-S --phase pre_claim --capture-baseline --json` on the shipment branch after carrying forward `.backlogit/` state so dirty foreign `.gsd/carry-forward.yaml`, `.mcp.json`, and `references/*` are recorded as disjoint baseline paths.
  2. Across `U1`–`U10` (and terminal `U12`), `Ship` must pre-create sibling `.gsd/runtime/tmp/go-tmp-247-S`, export `TEMP`, `TMP`, `TMPDIR`, `GOTMPDIR`, `GOCACHE`, `AGENT_TEMP_DIR`, and `GIT_CEILING_DIRECTORIES` pinned to `.gsd/runtime/tmp/go-tmp-247-S`, and execute canonical `P-004` T2 RED / T3 GREEN `go build ./...` and `go test ./...` inside `.gsd/runtime/tmp/verify-snapshot-247-S` (`--gsd-home .` / `GSD_HOME` set to the snapshot root).
  3. In `U7` (`240.007-T`), `Ship` must execute and record native Windows `go test -v -count=1 -run TestSleepInhibitionAndSuspensionAccounting ./internal/ops` alongside cross-platform `GOOS=linux go test -c ./internal/ops` and `GOOS=darwin GOARCH=arm64 go test -c ./internal/ops`.
  4. In `U1` (`240.001-T`), `Ship` must execute and record `GSD_REQUIRE_R12_RUNTIMES=1 go test -v -count=1 -run TestR12CrossRuntimeProducerParity ./internal/ops` on Windows (and in the `U12`/Linux verification probe where `pwsh`, `python3`, and `node` are present), failing closed if any of `Go`, `PowerShell`, `Python 3`, or `Node.js` is skipped and recording the `executed_runtimes` receipt.
  5. In terminal `U12` (`240.012-T`), `Ship` must verify in `.gsd/runtime/tmp/verify-snapshot-247-S` that `git diff --name-only main --` equals the exact `28` owned `240-F` paths, build `.bin/gsd.exe`, verify `./.bin/gsd.exe gate --help` and all five new `gsd gate` subcommands across `0`/`1`/`2` exits, parse JSON results from `gate line-endings --base main --json` (`0` findings), `gate pre-review --base main --json` (`0` non-historical `ART-01`/`ART-02`/`PAR-01`/`DOC-01` findings), and `verify-workspace --workspace . --json` (`0` blockers, `0` checksum drift), run `go vet ./...` and `go test -count=1 ./...` (paired with mandatory green Ubuntu CI `test`, `markdownlint`, `pipeline-topology`, `copilot-review`, and `ci gate` on the feature PR, accounting for the pre-existing native-Windows `82469288` deploy rename / KBDB host limitation), and remove `.gsd/runtime/tmp/verify-snapshot-247-S` and `.gsd/runtime/tmp/go-tmp-247-S`.
* **Operational Closure, Monitoring, and Rollback Specification**:
  - **Closure Branch & Artifact Target**: After feature PR merge and `git pull --ff-only`, `Ship` must create `post-merge/240-f-...` **before** any `.backlogit/` closure mutation (`2026-08-03`), obtain explicit live operator confirmation for `PA-4` (`ActionRisk: destructive`), keep `last_code_affecting_head` anchor commits split from any content commits (`2026-09-12`), and produce `docs/closure/247-S-240-F-post-merge-closure.md` + `docs/closure/evidence/247-S-240-F-close-evidence.json`, validated by `gsd gate closure-evidence --json` and mandatory `P-020` `compact-context`.
  - **Monitoring Signals**: Zero CLI startup/subcommand dispatch errors on `gsd gate`, zero leaked Windows thread execution-state handles or OS-thread pins, zero manifest checksum drift in `verify-workspace`, and bounded single-pass `Tier B` prose review behavior on subsequent PRs.
  - **Rollback Triggers & Procedure**: Any regression in `gsd gate` exit codes, `verify-workspace` checksum/render parity, cross-runtime `R12` byte digests, or `P-014` review readiness gating triggers an immediate `P-009` merge revert (`git revert -m 1 <merge_commit_oid>`) and redeployment of the previous `.bin/gsd.exe` release artifact.
  - **Validation Owner & Window**: `Ship` agent and repository operator across feature PR CI plus the next shipment review cycle on Windows and Linux.

### 7.5 Review-Gate Capability Expectations (`P-012`)

* Plan review (`plan-review`) will dispatch independent reviewer subagents (`Architecture Strategist`, `Scope Boundary Auditor`, `Constitution Reviewer`, `Security Lens Reviewer`, `Correctness Reviewer` / `rubber-duck`, `Evidence Consistency Reviewer`, and `Learnings Researcher`) via the `task` subagent surface (`TOOL_OK: reviewer-subagent-dispatch`), recording literal `dispatch_mode: multi-agent` and `decision: PASS` (or `FAIL` if any `P0`/`P1` arises) in place via `gsd op review record-result --in-place` within `MaxPlanReviewPasses = 2`.

## Plan Review

Review pass 1: **PASS** (plan revision 1). See `docs/reviews/2026-11-22-wave2-247s-workflow-efficiency-completion-and-tiered-review-precedence-plan-review.md`.
