---
title: "GSD Evaluation Suite: Gap Closure and Full-Capability Requirements"
description: "Evidence-backed requirements for truthful CLI evaluation, frozen execution, replay, live adapters, comparative benchmarks, and SDLC feedback."
doc_type: spec
source: "docs/product-specs/2026-12-06-gsd-evaluation-suite-requirements.md"
date: "2026-12-06"
created_at: "2026-12-06T17:22:46Z"
scope: deep
handoff_status: blocked_on_questions
dark_factory_ready: false
source_stash_ids: []
stash_refs:
  - "C8F4C6CA"
source_research:
  - "internal/cli/cli.go"
  - "internal/eval/eval.go"
  - "internal/eval/benchmark/benchmark.go"
  - "internal/eval/benchmark/rollout.go"
  - "docs/design-docs/structural-navigation-benchmark-methodology.md"
  - "docs/compound/2026-07-02-headless-eval-runner-deterministic-reviewer.md"
  - "docs/closure/evidence/247-S-240-F-runtime-probes.json"
  - "docs/product-specs/2026-11-24-stage-ship-workflow-and-reference-integration-product-spec.md"
requirement_ids:
  - R1
  - R2
  - R3
  - R4
  - R5
  - R6
  - R7
  - R8
  - R9
  - R10
  - R11
  - R12
  - R13
  - R14
  - R15
  - R16
  - R17
  - R18
  - R19
  - R20
  - R21
  - R22
---

# GSD Evaluation Suite: Gap Closure and Full-Capability Requirements

## Problem Frame

GSD maintainers and workspace operators need to distinguish actual improvements
in correctness, reliability, cost, and latency from simulated scores and
unsupported completion claims. Today the advertised evaluation CLI exceeds its
implemented behavior. Existing scoring and measured rollout APIs are useful
foundations, but do not constitute a complete executable evaluation product.

The desired outcome is an evidence-producing suite spanning harness installation,
tuning, task execution, retrieval, reviewer effectiveness, and Stage/Ship workflow
performance. Deterministic verification remains the authority for correctness;
live-model evaluations are optional experiments, not substitutes for release gates.

This is a requirements draft for review and later follow-up, not an implementation
plan or permission to execute live experiments. Product decisions remain open.

## Evidence Baseline

Observed revision: `07c1a9eb8efe8a352e6977ff7dea598f9ed47d20`.
Research time: `2026-12-06T17:22:46Z`. The workspace had unrelated implementation
and backlog changes; this intake did not alter them. Claims below describe the
inspected evaluation source, not all uncommitted work or a fresh benchmark run.

| Evidence | Source | Established fact |
|---|---|---|
| E1 | `internal/cli/cli.go:3526-3647` | `eval run` ignores base/head/review semantics and returns zero after case failures; `eval review` emits a constant perfect score with empty dimensions. |
| E2 | `internal/eval/eval.go:57-181` | Matrix loading exists; schema version is only checked as a nonempty string, and drift expectations are loaded. |
| E3 | `internal/eval/eval.go:636-728` | Every operation invokes verification; installation/tuning are not executed, drift expectations are not evaluated here, and scratch space defaults to OS temp. |
| E4 | `internal/eval/benchmark/benchmark.go:925-1085` | The executor is injectable, but defaults to simulation; model identity and listed validation commands do not prove invocation. |
| E5 | `internal/eval/benchmark/rollout.go:98-319` | Paired measured workload execution exists, with minimum five iterations, warmups, alternating order, P50/P95, seeded recall, and bypass checks. |
| E6 | `docs/closure/evidence/247-S-240-F-runtime-probes.json` | Historical five-pair workload result: P50 44368 -> 44103 ms, P95 45057 -> 44252 ms, seeded recall 3/3 preserved, recorded bypass count zero. |
| E7 | `docs/design-docs/structural-navigation-benchmark-methodology.md:1-85` | Historical methodology specifies balanced retrieval cases and synthetic replay; Python module references are not the current Go implementation. |
| E8 | `docs/compound/2026-07-02-headless-eval-runner-deterministic-reviewer.md:17-72` | Historical runner/reviewer lessons require injectable execution, hermetic replay, line-cited grading, and one-way telemetry coupling. |
| E9 | `.github/workflows/ci.yml:91-142` | Code-change CI builds GSD and runs vet/tests, rather than a separately published live-model evaluation suite. |

E6 demonstrates a bounded workload result, not full-pipeline speedup, general
model defect-detection recall, or zero instrumentation cost. Its overhead ratio
is clamped to zero when the candidate is faster. No new performance result is
claimed by this spec.

## Gap Inventory

| Gap | What remains | Requirements |
|---|---|---|
| G1: misleading CLI success | Replace constant review grading, wire advertised flags, and propagate meaningful failure verdicts. | R1-R3 |
| G2: incomplete fixture execution | Execute requested install/tune/verify behavior and enforce all declared expectations. | R4-R5 |
| G3: missing frozen-state product | Resolve immutable revisions and asset identities, isolate execution, preserve original state, and support cancellation. | R6-R7 |
| G4: simulation versus actual execution | Explicit modes, durable receipts, replay integrity, actual optional adapter calls, and budget enforcement. | R8-R10 |
| G5: incomplete comparative surface | CLI-accessible suites, raw paired samples, compatible baseline comparisons, calibrated scoring, and uncertainty. | R11-R13 |
| G6: retrieval methodology drift | Restore verified Go coverage of balanced classes/index states and add separately labeled live routing experiments. | R14 |
| G7: economics/provenance gaps | Producer-backed telemetry, missing-data semantics, attempt lineage, isolated storage, and redacted reproducible artifacts. | R15-R17 |
| G8: incomplete SDLC feedback | Phase-aware suites, reviewer-detection experiments, explicit gate policy, published evidence, and review-controlled learning. | R18-R21 |
| G9: distribution/docs mismatch | Accurate help, examples, schema/version migration, workspace-local delivery, and environment-neutral documentation. | R22 |

## Requirements

### Truthful CLI and Deterministic Evaluation

- **R1 (MUST)**: Every advertised argument changes documented behavior or fails
  explicitly as unsupported. Retain `eval` as the canonical command; an `evals`
  alias is optional and must not create a second contract.
- **R2 (MUST)**: `eval review` grades the actual resolved diff using a versioned,
  deterministic ruleset. Findings cite paths/lines and explain penalties.
  Invalid refs, unreadable diffs, and unsupported checks cannot produce a perfect
  score. Keep deterministic grading distinct from model-reviewer evaluation.
- **R3 (MUST)**: Distinguish passed, failed, blocked, errored, and cancelled
  outcomes in machine output. Recommend exit 0 for satisfied evaluation contracts,
  1 for evaluated failures/regressions, 2 for invalid invocation/configuration,
  and 3 for blocked/incomplete execution. Document cancellation separately.
  An expected negative fixture can pass its evaluation contract.
- **R4 (MUST)**: Execute each declared install/tune/verify operation through an
  explicit executor. Preserve source fixtures and backups; opt-in tuning apply
  behavior must not be inferred from the operation label.
- **R5 (MUST)**: Enforce supported schema versions, field types, integer bounds,
  unique IDs, operation-specific expectations, drift categories, required/absent
  artifacts, and minimum checks. Invalid or unconsumed expectations fail closed.

### Frozen Execution, Replay, and Optional Live Adapters

- **R6 (MUST)**: Capture immutable base/head revisions, harness asset version/hash,
  corpus hash, ruleset/scoring versions, route/executor identity, tool versions,
  platform, seed, repetitions, and applicable sampling controls in a run manifest.
  Reject silent dirty-state inclusion. Materialize snapshots inside the workspace
  without creating parallel implementation branches/worktrees under P-016.
- **R7 (MUST)**: Contain fixtures, assets, outputs, subprocess scratch, and cleanup
  within the approved workspace root. Reject traversal and link/reparse escapes,
  avoid user-home runtime fallback, protect the original checkout, and bound
  subprocess time/output. Cancellation preserves partial evidence and stops
  owned children. Treat fixture commands as untrusted and require safe execution
  controls and applicable approval, not merely an in-workspace working directory.
- **R8 (MUST)**: Declare `simulation`, `replay`, or `live` per run and in every
  report. Simulation must not claim observed model calls, command execution,
  tokens, or prices. Replay validates receipt identity/hash and cannot invent
  missing provider or validation evidence.
- **R9 (MUST, adapter choice pending D5)**: Supply an optional host-neutral adapter
  contract for actual task/model invocation and validation receipts. Record the
  resolved provider/model route, effective controls, tool activity, output,
  verification exit codes, and unsupported control limitations. Missing adapters
  produce blocked outcomes; never fall back silently to simulation. GSD must not
  become a mandatory model host.
- **R10 (MUST)**: Live execution requires explicit enablement, approved data and
  credential handling, run/concurrency/token/time/spend limits, bounded retries,
  and cancellation. If pricing is unknown, do not promise a monetary cap; require
  an enforceable token/time envelope or block. Record budget stops as incomplete,
  not successful or omitted cases.

### Suites, Comparison, and Measurement

- **R11 (MUST)**: Expose discoverable list/run/replay/compare/report and benchmark
  capabilities through one CLI namespace and reusable Go APIs. Both generic task
  benchmarks and measured rollout benchmarks need supported commands, without
  scratch Go programs. Output JSON and human-readable scorecards.
- **R12 (MUST)**: Compare compatible runs only: same corpus and matched case/run
  identities, declared changed variables, consistent scoring versions, and
  equivalent resource limits. Surface missing, skipped, failed, and degraded
  cases. Preserve raw paired observations, warmups/order, sample counts, signed
  deltas, and uncertainty; reject unsupported causal conclusions.
- **R13 (MUST)**: Retain per-axis correctness, reliability, resource, and safety
  results even when composite scoring is available. Version/calibrate thresholds
  and weights. Lower cost or latency cannot compensate for correctness loss,
  containment failure, or bypassed gates. Define pass@k/retry units explicitly;
  repeated seeded simulations are not independent live-model trials.
- **R14 (MUST)**: Supply versioned retrieval suites with gold answers, positive/
  neutral/negative cases, and warm/cold/stale/unavailable indexes. Score exact
  match, precision, recall, and hallucinated answers with defined empty-set
  semantics. Separate synthetic replay from actual routed/raw-navigation arms;
  retain degraded runs and prohibit efficiency-win claims on correctness loss.

### Evidence, Economics, and Lifecycle

- **R15 (MUST)**: Reuse existing telemetry/tokenomics producer contracts where
  applicable. Label each metric observed, derived, estimated, not applicable, or
  unavailable. Account for cached input, output/reasoning where supplied, prices
  and currency/version, retries, and single-count session/attempt billing.
  Missing measurement is never an observed zero.
- **R16 (MUST)**: Persist isolated run manifests, per-case/per-attempt receipts,
  raw samples, verdicts, and report hashes. Keep synthetic/experimental epochs out
  of authoritative production aggregates. Record parent attempt lineage and
  resumable cursors without billing successful attempts twice or retrying failed
  mutations blindly. Resume only compatible unfinished units.
- **R17 (MUST)**: Redact credentials and sensitive payloads before persistence,
  export, or provider dispatch; enforce approved data boundaries and retention/
  deletion policy. Optional telemetry sink failure may degrade measurement but
  must be explicit; required evidence failure blocks publication/readiness.
  A report must identify the observed immutable revision, never its own commit.
- **R18 (MUST)**: Provide independently runnable suites for discovery/install/
  tune, Stage requirements/plan/decomposition quality, Ship task execution and
  recovery, deterministic/model reviewer effectiveness, retrieval, and closure.
  Judge plans and backlog graphs using versioned gold cases and mechanical
  invariants, not prose plausibility. Declare unavailable phase adapters.
- **R19 (MUST)**: Reviewer-effectiveness suites use independently labeled seeded
  defects and clean controls, report severity-stratified detection, false
  positives, scope errors, consensus coverage, and fix convergence, and separate
  genuine reviewer detection from recognition of already-supplied finding
  metadata. Do not reuse evaluated model findings as their own gold labels.
- **R20 (MUST, enforcement policy pending D6)**: Run fast hermetic contract/replay
  checks in relevant CI and selective-test surfaces. Keep paid live runs explicit
  and optional. Publish manifest-linked evidence and report regressions through
  an explicit policy; no evaluation result overrides P-001/P-009/P-014/P-016/
  P-018/P-020 or existing review/build/runtime gates.
- **R21 (MUST)**: Feed verified outcomes into closure, compound learning, and
  proposed tuning changes with source receipts and held-out validation.
  Experiments must not automatically mutate production skills, model routing,
  plans, or backlog priorities. Keep optimization/adoption work separately
  authorized and review-controlled.
- **R22 (MUST)**: Ship accurate help, runnable examples, schemas, migration notes,
  and workspace-local assets for Windows/Linux/macOS. Identify historical Python
  documentation as historical or replace it with verified Go examples. Resolve
  core-versus-maintainer distribution without mandatory external runtimes.

## Proposed Command Contract

These are proposed capabilities, not currently runnable commands. Exact naming
is a planning detail; R1 requires implemented help/argument parity.

| Proposed surface | Outcome |
|---|---|
| `gsd eval list --json` | Suite/case catalog, required adapters, supported modes, and schema versions. |
| `gsd eval run --matrix <path> --base <ref> --head <ref> --mode <mode> --output <path> --json` | Frozen operation/task evaluation with receipts and aggregate verdict. |
| `gsd eval review --base <ref> --head <ref> --json` | Actual deterministic diff grading; not a hosted reviewer dispatch. |
| `gsd eval replay --run <path> --output <path> --json` | Receipt-verified offline reevaluation. |
| `gsd eval benchmark --suite <id> --mode <mode> --repeats <n> --output <path> --json` | Task, retrieval, reviewer, phase, or rollout benchmark with mode-specific evidence. |
| `gsd eval compare --baseline <path> --candidate <path> --json` | Compatibility-checked deltas, uncertainty, missing-case inventory, and regression verdict. |
| `gsd eval report --run <path> --format <json-or-markdown>` | Deterministic rendering of saved evidence without reexecution. |

## Success Criteria and Failure-First Acceptance Checks

The following named tests are **proposed, not existing or executed evidence**.
Ship must create them first, prove each named test actually runs, capture a real
assertion failure, then implement and capture a pass. `go test -run` alone can
silently pass with zero matching tests: inspect `-json` output and require a
`run` event plus a terminal result for every named test. Missing tests are not
valid RED evidence. Commands run from the root with Go caches and temporary
directories configured within the workspace.

| AC | Runnable target after test harness creation | Required assertion failure before implementation | Pass after implementation | Trace |
|---|---|---|---|---|
| AC1 | `go test -json -count=1 .\internal\cli -run '^TestEvalCLITruthfulVerdicts$'` | Fixed review score, ignored refs/review, or failing cases exiting zero. | Validated diff-dependent results and documented error/blocked exits. | R1-R3 |
| AC2 | `go test -json -count=1 .\internal\eval -run '^TestEvalOperationAndMatrixContracts$'` | Install/tune executor not invoked, drift ignored, or invalid version accepted. | Operation spies, negative fixtures, and schema cases satisfy declared contracts. | R4-R5 |
| AC3 | `go test -json -count=1 .\internal\eval -run '^TestEvalFrozenStateContainment$'` | Wrong revision/assets used, source mutation, or temp/link escape. | Immutable identities and all filesystem/process boundaries enforced. | R6-R7 |
| AC4 | `go test -json -count=1 .\internal\eval -run '^TestEvalReplayEvidenceIntegrity$'` | Tampered/incompatible receipts accepted or simulation reported as live. | Hash-bound replay, explicit modes, and missing evidence refusals. | R8, R16 |
| AC5 | `go test -json -count=1 .\internal\eval -run '^TestEvalLiveAdapterAndBudget$'` | Missing adapter simulates success or budget stop is omitted. | Fake host invokes actual adapter protocol; cancellation/budget refusal recorded. | R9-R10 |
| AC6 | `go test -json -count=1 .\internal\cli -run '^TestEvalSuiteCommandParity$'` | Supported API has no CLI route or a command needs a scratch program. | Catalog/run/replay/benchmark/compare/report outputs validate. | R11, R22 |
| AC7 | `go test -json -count=1 .\internal\eval\benchmark -run '^TestEvalComparisonCompatibilityAndSamples$'` | Mismatched corpus/runs compare or raw pairs disappear. | Compatible paired data, missing-case evidence, and uncertainty retained. | R12 |
| AC8 | `go test -json -count=1 .\internal\eval\benchmark -run '^TestEvalCorrectnessDominatesEfficiency$'` | Cheaper incorrect/bypassing execution is called a win. | Quality/safety loss blocks efficiency-win claims independently of weights. | R13 |
| AC9 | `go test -json -count=1 .\internal\eval\benchmark -run '^TestEvalRetrievalCorpusAndIndexStates$'` | Missing negative cases, incorrect empty-set scoring, or cold misses dropped. | Balanced gold corpus and degraded/index-state results remain explicit. | R14 |
| AC10 | `go test -json -count=1 .\internal\eval -run '^TestEvalEconomicsProvenanceAndLineage$'` | Missing usage rendered zero or retries double-bill a session. | Producer-backed quality labels, lineage, and isolated storage validated. | R15-R16 |
| AC11 | `go test -json -count=1 .\internal\eval -run '^TestEvalRedactionAndEvidenceFailure$'` | Secret reaches artifact/export or required evidence loss claims readiness. | Sanitization and required-versus-optional sink outcomes enforced. | R17 |
| AC12 | `go test -json -count=1 .\internal\eval\benchmark -run '^TestEvalPhaseAndReviewerGoldSuites$'` | Stage/Ship phase missing or supplied finding metadata counted as model detection. | Gold/clean controls and phase-specific invariants independently scored. | R18-R19 |
| AC13 | `go test -json -count=1 .\internal\schemacontracts -run '^TestEvalPipelineAndDistributionContracts$'` | CI needs live credentials or evidence auto-mutates routing/skills. | Hermetic CI, opt-in live runs, policy preservation, and host-neutral delivery. | R20-R22 |

Live acceptance additionally requires approved adapter/model and budget decisions:
run the supported benchmark command against approved non-sensitive fixtures,
verify producer invocation receipts, preserve raw repeated observations, and
replay the saved run offline. Fake-host contract tests prove protocol correctness,
not live model performance. Numerical superiority is not a completion criterion:
an honest measured loss or inconclusive result is valid product evidence.

## Scope Boundaries

In scope: completing native evaluation contracts and their CLI, versioned
corpora, optional adapter boundary, evidence storage/reporting, measured suites,
CI/template/distribution parity, and SDLC feedback.

Out of scope: building a model-serving platform or fleet UI; requiring Python/
Node/Waza/SkillOpt for core execution; silently adopting external tools; changing
existing review/merge policies; parallel implementation worktrees; automatic
skill optimization; paid experiments before approval; and unrelated preexisting
Windows runner reliability work.

Adjacent intake `F2271F07` (Waza) and `AE1BC5ED` (SkillOpt) remains separate.
Their tool adoption and shared-feature consolidation require explicit decisions.
The reference-integration spec records maintainer-only Waza/SkillOpt direction,
while those live stash entries still retain unresolved adoption deliberations.
Resolve that evidence/status mismatch before claiming an adopted adapter.
This spec does not harvest, merge, archive, or supersede either entry.

## Key Decisions and Glossary

| ID | Question | Decision | Source | Rationale |
|---|---|---|---|---|
| D1 | Deliverable now? | Produce/stash a reviewable spec; do not implement. | operator | Current request explicitly asks for a product spec and later follow-up. |
| D2 | Is simulation a live-model result? | No; distinguish modes and producer evidence. | repo-fact | E4 and E7 establish synthetic execution. |
| D3 | What architecture must remain intact? | Native host-neutral GSD, optional integrations, workspace-local state, and existing policy gates. | repo-fact | Existing reference-integration direction and repository constitution. |

**Frozen state** means immutable input revisions plus asset/corpus identities,
not a mutable checkout labeled with a Git SHA. **Replay** reevaluates recorded
receipts; it does not rerun providers. **Live** means a producer actually invoked
the declared host/tool. **Gold** means independently curated expected outcomes.
**Seeded finding recognition** means mechanical handling of known finding
metadata, not model defect detection. **Pass@k** must declare whether k counts
independent attempts, retries, or samples. **Inconclusive** is an honest lack of
decision evidence, not a pass or a failure.

## Outstanding Questions: GSD Interview Me

Interview movement: GROUND completed; ELICIT frontier prepared. No operator
answers have been fabricated, and `GSD_INTERVIEW_ME_INTENT_CRYSTALLIZED` has
**not** been emitted. No dark mode is active for this intake.

### Resolve Before Planning

These four independent frontier decisions are prepared for the operator; a
"yes" accepts the recommendation. They remain unresolved in this draft.

| ID | Frontier question | Recommended default and trade-off |
|---|---|---|
| D4 / Q1 | Should the first release complete truthful CLI, frozen/replay execution, and measured rollout before expanding live phase/model suites? | Yes: correctness foundation first, then full suite expansion. Smaller first release; full capability still requires R18-R19 and live validation. |
| D5 / Q2 | Should native GSD own suite/evidence/grading contracts, with live execution delegated through an optional existing agent host? | Yes: adopt the adapter boundary first, not a mandatory model runtime or Waza dependency. Selecting the first supported host still requires a follow-up decision; Waza adoption stays separate. |
| D6 / Q3 | Should hermetic contract failures block CI while statistical/live performance results start advisory? | Yes: deterministic correctness gates block; noisy performance comparisons report evidence until thresholds and promotion policy are approved. |
| D7 / Q4 | Should live runs remain disabled until an operator supplies a bounded budget and approved route/data scope? | Yes: explicit per-run token/time limits and monetary limits where prices are trustworthy. No default unlimited spend or implicit credentials. |

D4 unlocks first-release suite selection. D5 unlocks adapter/host/model choices,
control support and pricing. D6 unlocks quality tolerances, statistical power,
baseline ownership and gate-promotion thresholds. D7 unlocks actual cost/time
ceilings and concurrency. Ask these child decisions only after their parents
are settled. Clarify shared-core consumer distribution versus maintainer-only
live suites as part of the D4/D5 follow-up.

### Deferred to Planning

Exact command aliases and schema filenames; storage implementation reusing
existing telemetry primitives; report rendering layout; retention durations
within approved data policy; corpus expansion cadence; cross-OS CI scheduling;
and test-graph mapping for the affected code/template/schema contracts.
Technical planning cannot convert product blockers into implicit permission.

## Suggested Capability Sequence

This is proposed sequencing, not harvested work or a commitment to shipments.

1. Truthfulness and containment: R1-R7, failing fixtures, real diff grading,
   operation dispatch, immutable snapshots, and honest exits.
2. Reproducible offline product: R8, R11-R17, catalog/CLI/reporting, compatible
   comparisons, retrieval core, raw evidence, economics, and replay.
3. Optional actual execution: R9-R10 and live extensions of R14/R18-R19 after
   adapter, budget, gold-data and distribution decisions.
4. Full SDLC integration: R18-R22, phase/reviewer suites, CI/closure/learning,
   cross-platform delivery, and approved advisory-to-blocking promotion.

Dependencies are capability prerequisites only. A later impl-plan/harvest must
encode real task dependencies; this draft creates no shipment claims or DAG.

## Review and Handoff

Document review: direct consistency pass against E1-E9, operation/evidence
boundaries, adjacent stash constraints, and requirement/acceptance coverage.
Independent plan review is deferred because no implementation plan exists.

Handoff target: stash for operator review and later Stage intake.
Created stash reference: `C8F4C6CA`, kind `feature`, provisional priority `high`.
`handoff_status: blocked_on_questions` remains until D4-D7 and their required
children are settled. Do not emit `BRAINSTORM_HANDOFF_READY`, invoke impl-plan,
or describe this spec as ready for execution. Stashing preserves a draft, not
approval. The caller owns stash linkage outside the interview leaf skill.
