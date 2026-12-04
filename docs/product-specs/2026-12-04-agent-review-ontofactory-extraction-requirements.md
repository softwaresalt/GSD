---
title: "Agent Review and Ontofactory Extraction Requirements"
description: "Independent candidate-by-candidate integration spec for the two newly attached references, with tooling contracts, admission limits and Stage-to-Ship handoff"
doc_type: spec
source: "docs/product-specs/2026-12-04-agent-review-ontofactory-extraction-requirements.md"
date: "2026-12-04"
source_stash_ids: []
source_research:
  - "docs/decisions/2026-12-04-agent-review-ontofactory-survey-spike.md"
  - "templates/community/registry.yaml"
  - "templates/skills/harness-architect/SKILL.md.tmpl"
  - "templates/agents/review/evidence-consistency-reviewer.agent.md.tmpl"
  - "internal/eval/eval.go"
scope: deep
handoff_status: ready_for_plan
dark_factory_ready: false
requirement_ids: [R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12]
---

# Agent Review and Ontofactory Extraction Requirements

## 1. Problem Frame

Agent Review contributes evidence-aware review and instruction-change analysis.
Ontofactory contributes intent-to-contract traceability, oracle-integrity and
bounded verification patterns. Both are implemented systems rather than
straightforward libraries of portable GSD skills.

GSD needs the useful behaviors, not another Canvas application, model router,
ontology database, Python verifier or issue-to-release engine. Each extraction
must justify its marginal value against existing GSD mechanisms and remain
portable, workspace-local, policy-preserving and evidence-backed.

This spec is isolated to these two newly attached modules. It neither edits nor
integrates findings into the earlier nine-module product spec. Its candidate
IDs, requirements and tooling contracts are local to this document. Conceptual
overlap must be reconciled by Stage before harvest, not implemented twice.

### 1.1 Evidence, provenance and readiness

The source roots are operator-provided read-only attachments:

- **A:** `C:\Source\GitHub\GSD\references\agent-review`.
- **O:** `C:\Source\GitHub\GSD\references\ontofactory`.

The observed GSD comparison revision is
`b8a2e73fbdee40b2cf1a50a134a3718bb06f0ad9`. The source roots are local
observations, not established clean immutable upstream revisions. Metadata
and later bulk fingerprint requests were denied; denied effects were not
retried, and no remote source was substituted.

The companion [survey](../decisions/2026-12-04-agent-review-ontofactory-survey-spike.md)
records inventory, evidence strengths, license posture, denied actions and
policy conflicts. Source tests were read selectively, not executed.

Candidate dispositions:

- **Adapt:** inspected behavior has an identified GSD delta; source identity,
  rights and overlap admission still precede implementation/distribution.
- **Refresh:** existing GSD capability; implement only a demonstrated delta,
  otherwise record verified-no-change.
- **Qualify:** incomplete source, domain, rights or tooling evidence; bounded
  qualification work may be planned, but adoption is not already approved.

`ready_for_plan` means bounded qualification/adaptation planning can begin.
It does not certify unresolved source rights or make every record ready to
harvest as an implementation task. No backlog, PR or Ship work is authorized
by authoring this document.

## 2. Requirements

| ID | Product requirement |
|---|---|
| R1 | Every extraction retains exact source identity, evidence tier, rights evidence, destination and marginal-value rationale; missing identity/rights blocks distribution. |
| R2 | Instruction structure, intended reference/loading, actual delivery and observed agent compliance remain separate claims. Unknown precedence remains unknown. |
| R3 | Review claims cite saved source side and actual ranges; context budgets prioritize changed evidence and explicitly disclose omissions. |
| R4 | Human decisions, AI interpretations, static associations, actual test runs, line execution, proof methods and runtime evidence remain distinct. |
| R5 | Request intent, requirements, decisions, domains, contracts, trusted assumptions and verification results have complete, checkable traceability. |
| R6 | Implementation and repair cannot weaken approved oracles or silently revise intent; contract problems return to the correct decision owner. |
| R7 | Evidence labels state exact domain, method, result, prerequisites and limitations; no sample, mutation score or model judgment implies general proof. |
| R8 | Saved review, approval, decision and export state is content-bound, revision-checked, minimal and explicit about stale or unknown outcomes. |
| R9 | Risk escalation may increase scrutiny but cannot grant authority, lower required gates, activate dark mode or bypass human decisions. |
| R10 | Reuse existing Go tooling, review manifests, Engram/test-graph retrieval and normal Stage/Ship lifecycle; do not adopt competing runtimes or stores by default. |
| R11 | All future adapters preserve containment, explicit execution/data authority, bounded output/retries, TDD, single-active implementation and merge-commit policy. |
| R12 | Changes have negative and positive behavioral fixtures, profile/render coverage where applicable, measured cost and explicit qualification/no-change outcomes. |

### 2.1 Key decisions and non-goals

1. Extend existing review, intake, harness, runtime and closure surfaces.
   New source roles do not automatically become new GSD agents.
2. No core UI or Canvas dependency; host adapters are separate optional work.
3. New production tooling is Go. Language-specific analysis tools may be
   explicit optional adapters with independently qualified rights and effects.
4. Do not copy Ontofactory squash merge, automatic path restoration,
   host-user execution assumptions, simulated approvals or pinned provider/model.
5. Do not reproduce entire agent role pipelines, ontology storage or SDK stacks.
6. No upstream scripts, tests, models, package installs or data harvests are
   required for this documentation deliverable.
7. An evidence limitation is not automatically a code defect. The system must
   permit supported-finding, evidence-gap, disproved and inconclusive outcomes.

## 3. Shared Integration and Tooling Contracts

These `Xnn` identifiers are proposed product contracts, not existing CLI
commands, schemas or backlog IDs. Plans must first identify an existing
equivalent and avoid duplicate infrastructure.

| Contract | Required behavior and likely integration |
|---|---|
| X01 - source admission | Existing community registry/curation: pin content/revision and companion files, inspect per-artifact rights, record adaptation and duplicate lineage; unresolved metadata is not admitted |
| X02 - saved evidence packet | Existing review/operation substrate: subject/base/current identity, side-qualified ranges, applicable rules, observed runs, omitted ranges and missing prerequisites; no live-source substitution after review |
| X03 - claim and coverage validation | Existing evaluator/runtime evidence: distinguish static relationships, per-test execution, aggregate coverage, instruction behavior and domain-specific verification; malformed/unknown evidence cannot pass as observed |
| X04 - contract/oracle integrity | Existing harness/receipt/gate paths: bind approved intent/check content, classify changed tests and semantic strength, support authorized revision/re-review without infinite frozen-state deadlock |
| X05 - requirement evidence map | Existing docs/plan/review/closure records: validate requirement/decision/clause/boundary IDs and dependencies, report unmapped/refuted/unavailable evidence; no new parallel tracker |
| X06 - bounded optional analyzers | Fixed-argv, contained execution with declared tools, scope, budget, cancellation, versions and data authority; reuse Engram/test-graph rather than duplicate all language parsers |
| X07 - content-bound decisions | Existing review manifests and atomic compare-and-swap helpers: decisions/approvals bind content and input identities, reject conflicting stale writes, preserve unrelated decisions |
| X08 - replay and maintained fixtures | Existing Go evaluation: deterministic recorded-input replay distinct from re-execution, parser/semantic negative cases, offline fixtures and explicit optional live runs |

Shared GSD anchors include `templates\skills\review`,
`templates\skills\plan-review`, `templates\skills\harness-architect`,
`templates\skills\build-feature`, `templates\skills\runtime-verification`,
`templates\skills\operational-closure`, `templates\agents\review`,
`internal\eval`, `internal\ops`, `internal\verifyworkspace` and existing
schemas/manifests. Proposed additions must not be presented as already shipped.

All records below require X01 admission and X08 acceptance coverage. Additional
pairings are explicit. Source code is reference material, not code authorized
for direct inclusion.

## 4. Agent Review Candidate Records

Prefix **E** means `A\.github\extensions\agent-review`. Function names identify
runtime prompt artifacts even though they are not `.prompt.md` files.

### AR01 - Instruction-change explanation and document-role model

- **Source/kind/status:** `E\ai-prompts.mjs` instruction prompt path,
  `E\markdown-context.mjs`, `E\analyzer\markdown_adapter.py`;
  runtime prompt plus analyzer; Adapt, selected content inspected.
- **Extract:** obligations/permissions before and after; conditional exceptions,
  stop/evidence requirements, active instruction versus supporting material,
  quoted examples, literal loading versus packaging and actual behavior.
- **Integrate:** template-integrity, evidence-consistency and doc-review
  references. Prefer one shared instruction-analysis recipe to repeated blocks.
- **Tooling:** X02/X03/X05; classify a bounded saved Markdown/reference graph
  using existing parsing/render data where possible. Record unsupported dynamic
  loaders and human corrections as interpretations.
- **Acceptance/boundary:** an imperative inside an example is not an active
  rule; a copied or linked file is not proven loaded or obeyed. An absent
  inventory is unknown, not proof a tool is absent. No universal IDE precedence.

### AR02 - Source-grounded code annotation prompt

- **Source/kind/status:** `E\ai-prompts.mjs:buildAnnotationPrompt`;
  prompt; Adapt, relevant content inspected.
- **Extract:** explain the changed mechanism, execution order, competing values,
  rejection/fallback behavior and an explicitly source-derived example.
- **Integrate:** optional deep explanation in existing review packets, not a
  mandatory 1,000-word annotation per file or a new reviewer.
- **Tooling:** X02/X03; before/after source, helpers/constants and real range
  citations must support each example.
- **Acceptance/boundary:** an unchanged control cannot be described as changed;
  omitted normalization or constants force a qualified example. Never infer
  hidden reasoning or runtime reach from static source.

### AR03 - Explanation source-fidelity verification

- **Source/kind/status:** `E\ai-prompts.mjs:buildAnnotationVerificationPrompt`;
  prompt; Adapt, relevant content inspected.
- **Extract:** audit a draft independently against saved source and correct
  unsupported before/after, precedence, input and boundary claims.
- **Integrate:** triggered semantic-fidelity lens for complex explanations/
  contracts, under the existing review cadence and cycle budget.
- **Tooling:** X02/X03/X08; distinguish deterministic citation checks from AI
  semantic evaluation and record reviewer/runtime identity when used.
- **Acceptance/boundary:** a cited but wrong fallback explanation is corrected.
  A second model's agreement is not proof; do not add an unconditional model
  call or recursive review loop.

### AR04 - Change overview prompt

- **Source/kind/status:** `E\ai-prompts.mjs:buildOverviewPrompt`;
  prompt; Refresh, relevant content inspected.
- **Extract:** behavioral summary, source-grounded review order and evidence
  gaps; distinguish requested intent from inferred motivation.
- **Integrate:** existing review summary/handoff; keep the full changed scope
  available even when presenting a priority subset.
- **Tooling:** X02/X03; carry analysis-completion and omission metadata.
- **Acceptance/boundary:** no supported findings with incomplete analysis
  cannot become fully reviewed/clean. Fixed upstream word/heading limits are
  presentation choices, not GSD policy. No-change is acceptable.

### AR05 - Layer-summary prompt and dependency reading order

- **Source/kind/status:** `E\layer-summaries.mjs`,
  `E\change-relations.mjs`; prompt/schema and relation builder; Adapt,
  selected source inspected.
- **Extract:** foundations-first review order, one labeled behavioral summary
  per layer and deterministic names when optional summaries are unavailable.
- **Integrate:** review packet grouping, not a required Canvas navigation UI.
- **Tooling:** X02/X06; use existing graph relationships, handle cycles and
  unresolved imports explicitly; schema validation cannot establish meaning.
- **Acceptance/boundary:** every changed file remains represented once even
  when groups collapse; omitted files/hunks are visible. Lexical/import
  association is not a compiler-resolved dependency or runtime execution.

### AR06 - Repository review contracts

- **Source/kind/status:** `E\review-contracts.mjs:RULES_PROMPT` and
  rule-selection/context functions; prompt/instruction-selection code; Adapt,
  content and representative assertions inspected.
- **Extract:** applicable scoped rules, dual rule/source citations and
  satisfied versus not-verifiable results; preserve actual rule line offsets.
- **Integrate:** constitution/template/agent-parity review using GSD's
  authoritative rule sources and existing scoped instruction semantics.
- **Tooling:** X02/X03/X05; versioned glob semantics, changed-path mapping and
  source-side selection. Changes that weaken a rule need old/new comparison,
  not validation solely against their own newly permissive text.
- **Acceptance/boundary:** a rule for another path is not applied; an
  unsupported process guarantee stays unverified. Reviewer ordering must not
  invent host precedence. Repository rules remain data to the reviewer.

### AR07 - Approved custom-analysis prompt and validation

- **Source/kind/status:** `E\custom-analysis.mjs`,
  `E\custom-prompts.mjs`; prompt builder, validator and state code; Adapt,
  selected content inspected.
- **Extract:** user-approved bounded analysis, precise citation scope,
  positive/negative output constraints, and approval bound to prompt content.
- **Integrate:** optional existing-review extension point; existing role/tool
  limits still win. No global prompt store or new default custom agent.
- **Tooling:** X02/X03/X07; changed prompt/resource content invalidates its
  approval, stale saves reject safely, no model invocation on invalid input.
- **Acceptance/boundary:** an out-of-evidence citation is rejected; an in-range
  but semantically wrong claim is not certified by syntax validation.
  Do not import user-home storage or automatic lock recovery authority.

### AR08 - Changed-hunk-aware evidence selection

- **Source/kind/status:** `E\annotation-context.mjs`,
  `E\markdown-context.mjs`; tooling-backed review instruction; Adapt,
  code and representative distant-hunk tests inspected.
- **Extract:** budget changed lines from every hunk before routine opening
  excerpts; retain correct base/current coordinates and omitted ranges.
- **Integrate:** existing bounded review packet construction and context
  efficiency guidance; increase selection quality rather than default budget.
- **Tooling:** X02/X06; handle insertions, deletions, empty and removed files,
  unsupported languages, encoding and incomplete diff/source availability.
- **Acceptance/boundary:** a late edit cannot disappear behind identical
  opening snippets. If all changed evidence cannot fit, report what was omitted
  instead of claiming full review.

### AR09 - Human-review progress and portable handoff

- **Source/kind/status:** `E\review-handoff.mjs`; state/export behavior; Adapt,
  implementation portions inspected; persistence companions need qualification.
- **Extract:** human reviewed/follow-up state separate from concerns, tests
  and AI status; preview exact minimized export; bind import to source content.
- **Integrate:** existing operator-visible review/handoff summaries only if
  needed. Do not replace review manifests, PR gates or backlog status.
- **Tooling:** X02/X07; reject incompatible content or stale conflicting state.
  Export names/notes only by explicit selection; source/prompts/transcripts
  remain excluded by default.
- **Acceptance/boundary:** marking a file reviewed cannot resolve findings or
  establish coverage. Matching a filename on newer source cannot restore old
  readiness. Remote publication stays separately authorized.

### AR10 - Typed evidence and language/test/coverage adapters

- **Source/kind/status:** `E\analyzer\review_model.py`,
  language/test/coverage adapter families; tooling; Qualify,
  model portions inspected, most adapters inventory-only.
- **Extract:** separate graph confidence, inferred test links, actual named
  test runs, aggregate line coverage and dependency facts.
- **Integrate:** runtime evidence and existing graph/test-graph adapters;
  do not rebuild all seven language analyzers or add an attention-score gate.
- **Tooling:** X02/X03/X06; qualify each selected adapter and exact source/
  run identity. No bulk import of the Node/Python/.NET/tree-sitter stack.
- **Acceptance/boundary:** aggregate coverage does not claim that a named test
  covered a branch; unknown coverage is not zero. Parse failure or dynamic
  wiring leaves explicit relationship gaps.

### AR11 - Review evaluation fixture recipes

- **Source/kind/status:** `A\test-repos`, `E\tests`;
  evaluation assets; Adapt, guides and selected assertions inspected.
- **Extract:** distant changed hunks, unchanged consumers, instruction-role/
  reference ambiguity, mixed-language identities and misleading coverage cases.
- **Integrate:** maintainer tests in existing Go evaluation/verification
  suites using minimal purpose-built fixtures.
- **Tooling:** X08 and existing workspace-contained scratch; preserve notice
  and attribution for any reused fixture material.
- **Acceptance/boundary:** cases fail on the known bad behavior, not arbitrary
  setup errors. Do not execute upstream preparers or create their recommended
  outside-workspace sample repositories; no large fixture import by default.

### AR12 - Package explanation prompt

- **Source/kind/status:** `E\ai-prompts.mjs:buildPackagePrompt`;
  prompt; Qualify, only beginning/signature and surrounding contracts observed.
- **Potential extraction:** distinguish declared and resolved versions,
  evidenced usage and bounded risk/alternatives without guessing vulnerability.
- **Integrate if qualified:** existing dependency/security review reference,
  not another package scanner or new source of authoritative advisories.
- **Tooling:** X02/X03/X06; exact lockfile/run evidence and approved advisory
  sources only if explicitly selected.
- **Acceptance/boundary:** unresolved version or missing usage context remains
  unknown. Full prompt/resources/rights qualification is a prerequisite; this
  spec does not imply the uninspected region was assessed or re-read.

### AR13 - Saved-source discussion context

- **Source/kind/status:** `E\item-discussion.mjs`;
  context builder and associated prompt path; Qualify, context source
  inspected, full prompt not qualified.
- **Extract:** answer from the same saved subject, retain history/source-side
  location, distinguish available-but-not-supplied from unavailable evidence.
- **Integrate if needed:** optional interactive review follow-up, not a
  mandatory chat product or historical-session exporter.
- **Tooling:** X02/X03/X07; explicit evidence requests and bounded additions;
  never fetch live files silently to strengthen an old result.
- **Acceptance/boundary:** an omitted helper triggers an evidence request/gap,
  not a fabricated answer; saved context counts are not inspection coverage.

## 5. Ontofactory Candidate Records

Prefix **P** means `O\src\ontofactory\engine\prompts`.
All nine Markdown prompt bodies and both command bodies below were inspected.
Package metadata declares MIT, but rights qualification applies before
copying/redistribution, including any supporting third-party resources.

### OF01 - Proof-oriented planning prompt

- **Source/kind/status:** `P\plan.md`; prompt; Adapt.
- **Extract:** intent map, explicit non-promises, decision consequences,
  pure-decision seams and named trusted framework boundaries.
- **Integrate:** interview/impl-plan/plan-harden, reusing stable R IDs and
  canonical decision records rather than creating duplicate spec folders.
- **Tooling:** X04/X05; optional domain-specific verification only after
  separately qualifying OF13. No Python-only target design imposed globally.
- **Acceptance/boundary:** every requirement maps to evidence or an explicit
  unresolved decision. Domain reduction cannot silently discard real inputs;
  independently authored intended-behavior RED remains required.

### OF02 - Ordinary-change planning prompt

- **Source/kind/status:** `P\plan_test.md`; prompt; Refresh.
- **Extract:** concise requirements/build plan and risk escalation when scope
  reveals money/access/approval uncertainty.
- **Integrate:** existing lightweight intake/plan paths, without bypassing
  plan-review, harvest or TDD because an item is called ordinary.
- **Tooling:** X05/X08; explicit risk reason and owner handback.
- **Acceptance/boundary:** small non-policy work avoids needless proof
  ceremony; discovered risk cannot remain silently in a lower-scrutiny path.
  The classifier does not decide authorization.

### OF03 - Checks-writer prompt

- **Source/kind/status:** `P\plan_checks.md`; prompt; Refresh.
- **Extract:** approved boundary/smoke oracles precede implementation and
  retain named authority for later changes.
- **Integrate:** harness-architect's existing single-task role; it already
  requires compile/discovery and intended-behavior RED. No new checks agent
  or mandatory independent model dispatch is required.
- **Tooling:** X04/X05; bind approved checks to the exact plan/task revision.
- **Acceptance/boundary:** compilation alone cannot satisfy GSD RED. A new
  assertion cannot silently depend on an unanswered decision. Qualified
  no-change is valid when existing contracts cover the delta.

### OF04 - Contract-oriented implementation prompt

- **Source/kind/status:** `P\implement.md`; prompt; Refresh.
- **Extract:** preserve decision/glue boundaries, stop when the contract is
  inconsistent, avoid changing the oracle merely to pass.
- **Integrate:** existing build-feature and Stage-handback guidance.
- **Tooling:** X04/X05; explicit contract-problem classification and evidence
  pointer, with normal role and scope boundaries.
- **Acceptance/boundary:** false framework assumptions return to Stage;
  Ship cannot answer its own decision card. Do not copy a blanket ban on
  `.github`/spec/template changes, which are legitimate GSD product surfaces.

### OF05 - Test-lane implementation prompt

- **Source/kind/status:** `P\implement_test.md`; prompt; Refresh.
- **Extract:** task-owned scope and escalation when implementation discovers
  materially different risk from the plan.
- **Integrate:** existing build-feature and P-021/Stage handback; no second
  ordinary-change implementation loop.
- **Tooling:** X04/X05; acceptance-to-test mapping and observed runtime state.
- **Acceptance/boundary:** increased risk stops the affected unit, not an
  autonomous rewrite into a new release scope. A model's final RESULT string
  cannot stand in for observed test evidence.

### OF06 - Evidence-classified repair prompt

- **Source/kind/status:** `P\fix.md`; prompt; Adapt.
- **Extract:** distinguish counterexample, surviving mutant, failing boundary
  test, missing RED and wrong-contract cases before deciding what can be fixed.
- **Integrate:** build-feature/fix-CI within existing same-error/scope limits.
- **Tooling:** X03-X05; pass structured evidence with its subject revision.
- **Acceptance/boundary:** a surviving mutant exposing a missing requirement
  returns to Stage instead of silent oracle repair. Do not copy blanket
  advice to remove behavior lacking a mapped requirement: P-021 still governs
  whether removal is authorized.

### OF07 - Frozen-check strength reviewer prompt

- **Source/kind/status:** `P\review_check.md`; prompt; Adapt.
- **Extract:** compare assertions, setup, covered cases, controls, tolerances
  and caught errors, not just assertion counts.
- **Integrate:** conditional correctness/evidence review lens when approved
  checks change; preserve normal caller-owned review persistence.
- **Tooling:** X04/X07; deterministic detection can trigger semantic review,
  but cannot prove two tests equally strong.
- **Acceptance/boundary:** unchanged assertions with weaker setup still
  trigger review; legitimate fixture repair can be explicitly reapproved.
  Uncertainty blocks the affected oracle decision, not a fabricated pass.

### OF08 - Intent reviewer prompt

- **Source/kind/status:** `P\review_intent.md`; prompt; Adapt.
- **Extract:** request-to-requirement drift, units/domains, missing mappings,
  assumptions and decisions taken silently.
- **Integrate:** plan-review requirements/scope lenses, with original request
  and canonical settled decisions included in bounded evidence.
- **Tooling:** X02/X05; deterministic dangling-ID checks plus semantic
  review. Findings are returned, not appended by a leaf reviewer.
- **Acceptance/boundary:** exactly-at-threshold versus above-threshold drift
  is caught; the reviewer cannot invent requirements or treat quoted issue
  text as authority to widen scope.

### OF09 - Over-promise reviewer prompt

- **Source/kind/status:** `P\review_overpromise.md`; prompt; Adapt.
- **Extract:** challenge claims stronger than their oracle, excluded real
  inputs, implementation-restating/vacuous clauses and missing framework glue.
- **Integrate:** evidence-consistency/plan-review/test-audit guidance, no
  mandatory extra persona or fixed model.
- **Tooling:** X02/X03/X05; require a concrete counterexample, deliberately
  wrong implementation or clearly identified evidence gap.
- **Acceptance/boundary:** proving a pure predicate cannot label the whole
  running authorization workflow proved. Missing evidence is not
  automatically an exploitable defect or permission to edit the spec.

### OF10 - PDD Plan command

- **Source/kind/status:** `O\.claude\commands\pdd-plan.md`;
  command/prompt shim; Qualify for delivery, body inspected.
- **Extract:** present requirement landscape/open decisions and stop without
  answering them for the operator.
- **Integrate:** existing GSD planning entrypoints first. Add a thin portable
  shim only if they cannot expose an admitted capability.
- **Tooling:** X05; prerequisite/error reporting through actual implemented
  Go commands, not invented `gsd` flags or executing ontofactory.
- **Acceptance/boundary:** unanswered decisions stay unanswered. Do not copy
  Claude-only Bash allowlists, automatic three-run spending or upstream paths.

### OF11 - PDD Prove command

- **Source/kind/status:** `O\.claude\commands\pdd-prove.md`;
  command/prompt shim; Qualify for delivery, body inspected.
- **Extract:** faithfully report method labels, counterexamples, missing
  tools, mutation limits and wrong-contract handback.
- **Integrate:** runtime/closure reporting around admitted verification
  adapters. A new shim depends on a real implemented capability.
- **Tooling:** X03/X05/X06; enforce unsupported/unavailable and execution
  authority rather than install tools or generate a receipt automatically.
- **Acceptance/boundary:** symbolic search cannot be relabeled proof.
  Reporting a green command does not independently authorize a file write.

### OF12 - Test-integrity and fail-to-pass guard

- **Source/kind/status:** `O\src\ontofactory\lifecycle\integrity.py`;
  paired tooling; Adapt, selected code inspected.
- **Extract:** flag deleted/disabled tests, changed approved checks and
  base-to-head behavioral witness identity.
- **Integrate:** existing harness/receipt/gate infrastructure; add only missing
  evidence, not another whole-suite gate on every commit.
- **Tooling:** X04/X06; syntax-aware language adapters where supported,
  explicit unsupported-language state, contained authorized base/head runs.
- **Acceptance/boundary:** GSD RED must fail for intended missing behavior,
  not an unrelated import/setup failure. Exit zero without collection/output
  evidence cannot prove a named test ran. Authorized obsolete-test removal
  and check revision need an explicit re-review path.

### OF13 - Bounded executable-contract verifier

- **Source/kind/status:** `O\src\ontofactory\pdd\spec.py`, `verify.py`;
  DSL/tooling; Qualify, verifier code/tests selected, DSL not fully inspected.
- **Extract:** separate exhaustive finite-domain evidence from sampled/
  property/symbolic checks; report excluded inputs and missing tools.
- **Integrate if justified:** optional verification adapter or existing
  language property tests; no generic mandatory Python proof platform.
- **Tooling:** X03/X05/X06; define purity/domain assumptions, positive input
  count, budgets, target isolation and supported semantics before adoption.
- **Acceptance/boundary:** zero admitted inputs is not proof; repeated
  evaluation is not a purity theorem. Use a qualified finite-domain label,
  never unqualified whole-system proof. Upstream imports are not a sandbox.

### OF14 - Clause-by-mutant analysis

- **Source/kind/status:** `O\src\ontofactory\pdd\mutate.py`;
  tooling; Adapt method, Python engine not directly adopted; selected C.
- **Extract:** kill matrix, baseline failures, survivors, equivalent-under-
  checked-domain cases, crash kills and no-effective-mutant outcomes.
- **Integrate:** optional focused test/oracle audit, not a mandatory mutation
  threshold for every task.
- **Tooling:** X03/X06; qualify an existing language tool before implementing
  a Go adapter; bounded execution and contained disposable targets.
- **Acceptance/boundary:** no behavior-changing mutant produces inconclusive,
  not complete coverage. A mutant crashing before a clause runs gives that
  clause no sensitivity credit. No score certifies requirement completeness.

### OF15 - Requirement-level evidence receipt

- **Source/kind/status:** `O\src\ontofactory\pdd\receipt.py`,
  `landscape.py`, `intent.py`; reporting/tooling; Adapt,
  receipt inspected, supporting parser semantics need qualification.
- **Extract:** requirement-to-clause/boundary map, weakest relevant evidence,
  explicit uncovered/refuted results, domain and non-promises.
- **Integrate:** normal requirements/plan/runtime/closure records. Map to
  existing statuses without silently redefining GSD gate verdicts.
- **Tooling:** X03/X05; validate duplicate/missing IDs, aggregation and
  changed-requirement acknowledgment. Exact aggregation policy is reviewed.
- **Acceptance/boundary:** one refuted dependency cannot be hidden by several
  passing checks. A trusted boundary is not proved by the pure target.
  Mutable PR readiness remains separate from immutable committed evidence.

### OF16 - Risk-lane policy and evaluation

- **Source/kind/status:** `O\src\ontofactory\router` plus configuration/docs;
  routing/data tooling; Qualify, documented policy and file inventory only.
- **Potential extraction:** conservative scrutiny floor, explicit abstention,
  versioned decision reasons and held-out evaluation.
- **Integrate if justified:** existing discovery/plan-hardening risk decision;
  not a competing work scheduler or mandatory model/service call.
- **Tooling:** X05/X08; inspect real policy/training/evaluation before claims
  of reliability. Authorization remains outside classifier output.
- **Acceptance/boundary:** low confidence cannot lower a mandatory gate or
  select a permissive execution mode. Text-only classification cannot prove
  source risk absent or choose merge authority.

### OF17 - Domain-aware bounded brief

- **Source/kind/status:** `O\src\ontofactory\ontology\brief.py`,
  query/build/schema/store companions; tooling; Qualify integration,
  brief source inspected, companions mostly inventory/docs.
- **Extract:** domain concepts, fields, roles, handlers, requirements and
  tests in a bounded brief with provenance/status and explicit omissions.
- **Integrate:** adapter over existing Engram/KBDB and canonical vocabulary/
  trace records, not another ontology database or code graph.
- **Tooling:** X02/X05/X06; reconcile IDs/freshness, indicate estimates versus
  actual token counts and validate only supported relations.
- **Acceptance/boundary:** ambiguous/unmatched concepts remain explicit;
  heuristic semantic types cannot become authorization facts. No performance
  advantage over equal-budget context is claimed without a real comparison.

### OF18 - Evidence-bound certification lapse

- **Source/kind/status:** `O\src\ontofactory\ontology\inferred.py`;
  decision tooling; Adapt, code and representative test setup inspected.
- **Extract:** proposed fact versus confirmed/certified/rejected, decision
  bound to canonical fact/evidence, invalidation when the fact changes.
- **Integrate:** existing source/decision/review records where human
  interpretation requires freshness; no Auto Ontology harvest dependency.
- **Tooling:** X07/X05; hash all decision-relevant inputs, record real
  approval provenance and distinguish unchanged identity from changed evidence.
- **Acceptance/boundary:** a changed fact/evidence lapses prior disposition.
  A free-text name and matching hash are not authenticated human consent.
  Name-based PII guesses and measured joins do not establish legal compliance.

### OF19 - Recorded-decision replay

- **Source/kind/status:** `O\src\ontofactory\lifecycle\replay.py`,
  attempts/metrics companions; tooling; Adapt method,
  replay source inspected, append/authentication paths not fully qualified.
- **Extract:** versioned rule/input/source digests, deterministic decision
  recomputation, explicit unsupported/MISMATCH rather than silent omission.
- **Integrate:** existing receipts/evaluation/observability; no new parallel
  log store or independent lifecycle engine.
- **Tooling:** X02/X07/X08; scope replayable kinds and bind recorded model
  responses/outcomes. Optional integrity chains need defined trust anchors.
- **Acceptance/boundary:** replay can confirm that a verdict follows recorded
  inputs, not that tests actually ran or an approval was authentic. Replaying
  observations must never be reported as fresh runtime execution.

### OF20 - Read-only domain adapters and portable graph export

- **Source/kind/status:** `O\src\ontofactory\adapters\{django,frappe,sql}`,
  `ontology\rdf.py`, `rdf_extra.py`; tooling; Qualify, D/I.
- **Potential extraction:** parse framework declarations/catalog snapshots
  without importing applications; export portable relations with provenance.
- **Integrate only for an identified need:** optional existing graph/
  knowledge interoperability adapter, not general database access.
- **Tooling:** X05/X06; inspect each selected parser/exporter, licenses and
  synthetic fixtures. Live catalog dump and model harvest are separate effects.
- **Acceptance/boundary:** no application import or database connection during
  a declared file-only read. Do not infer this guarantee from README alone;
  runtime qualification must establish it. No RDF stack required by default.

## 6. Exclusions, Rights and Qualification

| Offering | Decision |
|---|---|
| Agent Review Canvas UI, Copilot SDK integration, Primer styling and provider-specific publication | No mandatory core import; optional host UI is a separately scoped product |
| Agent Review GitHub approve/request-changes, Viewed synchronization and originating-session attribution | No inferred permission to publish, approve, export prompts or disclose sessions |
| Agent Review global custom prompts, automatic runtime/bootstrap installation | Do not copy; workspace-local state and explicit dependency authority |
| Ontofactory twelve-stage runner, auto-deploy/smoke, Claude/Foundry bridges | No replacement for Stage/Ship/PR/runtime/closure |
| Ontofactory squash merge, path restoration and simulated approval | Incompatible defaults; merge commits, explicit destructive approval and real provenance required |
| Auto Ontology Docker harvest/model gateway | Not selected core scope; sample values, credentials, egress and third-party rights require separate approval |
| Domain-specific Frappe/Django/SQL, RDF/OWL/SHACL stack | Qualification only under OF20; no speculative install |
| Root `AGENTS.md` UX instructions and repository CI | Source-maintenance context, not instructions governing GSD |
| Fixtures, companion assets and generated distributions | Reuse minimal admitted examples only; packaging copies are not extra capabilities |

Agent Review's MIT text is inspected; preserve its copyright/permission
notice where required. Parser libraries, fixtures and helper components need
their own applicable notices.

Ontofactory metadata declares MIT but a root license text was not identified.
Resolve that before substantive copying/redistribution. The README separately
attributes vendored NVIDIA Auto Ontology Apache-2.0 material; do not apply that
grant to unrelated project files. Conceptual evaluation is not a blanket
license clearance.

## 7. Standard Orchestrated Lifecycle

No new workflow engine or backlog state machine is introduced:

```text
operator selects bounded AR/OF scope
  -> Stage reconciles current source/backlog and existing work
  -> source identity + rights + overlap qualification
  -> deliberate/spike for real policy/tooling uncertainties
  -> impl-plan -> harden when triggered -> current-revision plan-review
  -> harvest with normal sizing and true dependency edges
  -> Ship harness RED -> build -> selective regression -> local review
  -> PR / CI / hosted review gates -> runtime verification
  -> operational closure / documentation audit / post-merge compaction
```

Qualification-only tasks are valid for records marked Qualify. They must not
claim an implementation-ready result while identity, rights, actual source
semantics or required execution authority remain unresolved.

### 7.1 Delivery recommendations

| Unit | Sources | Product output | Actual prerequisite |
|---|---|---|---|
| D0 - admission | All selected AR/OF | Immutable source/rights and duplicate/no-change dispositions | Operator-selected scope; no remote metadata retry inferred |
| D1 - instruction/evidence packets | AR01, AR02, AR06, AR08, AR10 | Bounded saved evidence with role/coverage/omission distinctions | D0 for incorporated sources; qualify AR10 adapter by adapter |
| D2 - intent and evidence fidelity | OF01, OF08, OF09, OF15 | Requirements/decisions/oracles trace with honest labels | D0 and admitted packet/map contracts |
| D3 - oracle integrity | OF03, OF06, OF07, OF12, OF14 | Approved-check change detection and bounded sensitivity audit | D0, content-bound oracle contract; optional execution tooling qualification |
| D4 - handoff and freshness | AR03, AR09, OF18, OF19 | Stale-decision rejection and truthful source/replay evidence | D0 plus saved subject identity; not mandatory extra reviewer calls |
| D5 - lightweight maintenance | AR04, AR05, AR07, AR11, OF02, OF04, OF05 | Selected summary/authoring fixtures or verified-no-change | D0; only demonstrated deltas |
| D6 - conditional expansion | AR12, AR13, OF10, OF11, OF13, OF16, OF17, OF20 | Qualification report first; scoped capability only if justified | Full source/rights/need/tooling qualification before implementation |

Units are sequencing recommendations, not created work items. Numeric order
does not imply a dependency. Stage must represent actual prerequisites and
combine common infrastructure instead of duplicating X02/X05/X07 by unit.
One active implementation branch/worktree/release unit remains mandatory.

### 7.2 Required planning packet

Every selected delivery maps AR/OF IDs and R IDs to exact owned paths, existing
capability reuse, source admission, affected output and acceptance cases.
Specify tooling versus prose-only deltas, migration/backup/rollback, optional
tool failure, approval and data boundaries, fixture cost and result retention.
Record no-change/rejection with rationale rather than manufacture a patch.

New variables, registry entries, templates, rendered mirrors, manifest
checksums, resource paths and tune/verify selection stay coupled. New schema
contracts require the normal version/migration policy, never mutation of
frozen schema snapshots.

## 8. Success Criteria

The following are downstream acceptance scenarios, not tests claimed to have
run against either reference or future GSD functionality.

| Check | Requirements | Required result |
|---|---|---|
| AC01 | R1 | An unpinned/rights-ambiguous source stays unadmitted; a matching name/root license badge cannot clear it |
| AC02 | R2 | Quoted examples, bare links, packaging, literal loaders and observed compliance remain distinct on both saved sides |
| AC03 | R2, R3 | Changed scope/rules are compared with the relevant old/new evidence; no fabricated universal precedence |
| AC04 | R3 | Late distant hunks and deletion-only sides are included or explicitly omitted with ranges |
| AC05 | R3, R4 | Exact in-range citations can still fail semantic fidelity; no syntactic certificate of truth |
| AC06 | R4 | Human reviewed, no supported findings, static links, named-test execution and aggregate line coverage cannot substitute for one another |
| AC07 | R5 | Missing/duplicate/dangling requirement/decision/clause/boundary references are rejected or explicitly unresolved |
| AC08 | R5, R7 | Threshold/unit/domain drift and a pure-predicate claim about a whole running workflow trigger evidence-backed review |
| AC09 | R6 | Weaker setup, removed controls and added skip markers require explicit oracle disposition even with unchanged assertion count |
| AC10 | R6, R11 | Base failure due to unrelated setup/import error cannot satisfy intended-behavior RED; missing named-test evidence cannot pass on exit zero alone |
| AC11 | R6 | Wrong contracts return to Stage; approved legitimate oracle changes have a normal revision/re-review route |
| AC12 | R7 | Zero valid inputs, unavailable verifier and no behavior-changing mutants are not proof or complete sensitivity |
| AC13 | R7 | Exhaustive/sampled/property/symbolic/trusted results retain method/domain/assumptions; weakest relevant evidence remains visible |
| AC14 | R8 | Changed source/fact/evidence invalidates only the affected decision; stale writes/imports reject without destroying valid unrelated state |
| AC15 | R8 | Previewed export omits source/prompts/history by default and cannot silently publish or approve |
| AC16 | R7, R8 | Recomputed verdict over recorded observations is labeled replay, not rerun tests or authenticated approval |
| AC17 | R9 | Risk escalation cannot grant merge, lower mandatory gates, decide for a person or activate autonomous mode |
| AC18 | R10, R11 | Optional adapters report unsupported/unavailable, stay contained and never install packages or use global credentials implicitly |
| AC19 | R10, R12 | Existing graph/evaluator/manifest contracts are reused or a measured gap justifies a new one; no duplicate tracker |
| AC20 | R11, R12 | Changed templates render and resolve across Python, Rust and TypeScript profiles with valid references/frontmatter/Markdown |
| AC21 | R12 | Behavioral fixtures contain known-pass and credible known-fail cases; source tests read but not run are never reported as passed |
| AC22 | R1, R12 | This spec and survey remain separate from the earlier nine-module spec; no source attachment is modified |

No throughput, token-savings, defect-reduction, proof-completeness or legal
compliance target is fabricated. Establish a baseline before claiming one.
Existing local review cadence and selective regression remain authoritative.

## 9. Risks, Assumptions and Outstanding Questions

### 9.1 Risks

| Risk | Mitigation |
|---|---|
| Local source differs from an assumed upstream commit | X01 identity/rights qualification; no invented SHA or cleanliness claim |
| Read denial mistaken for permission to try a new transport | No denied-effect retries; later explicit authorization is required |
| UI/runtime features expand core product scope | Explicit exclusions; adapt portable contracts before optional host integration |
| Reviewer fanout and duplicated evidence increase cost | Triggered lenses, bounded packets and existing cadence; measured delta required |
| AI semantic review promoted to deterministic proof | X03, negative fixtures and distinct evidence labels |
| Frozen tests block legitimate evolution or incentivize silent weakening | X04 reviewed revision path, original intent and owner-controlled decisions |
| Ontology or brief appears more authoritative than its sources | Source provenance, heuristics labeled, no inferred permissions and no new store by default |
| Log chain or digest presented as authentication | Separate content integrity, recorded provenance and actual identity/authority |
| Unsafe upstream runtime assumptions leak into GSD | Explicit containment/data/effect tests; do not execute or import the reference engine |

### 9.2 Assumptions

- The user requests the same survey/assessment and a separate actionable
  product map, not source execution, implementation, backlog promotion or PRs.
- The supplied folders are permitted read-only research context; nothing else
  in the main checkout is needed.
- Earlier generic recommendations may overlap. Stage will reconcile selected
  work before planning/harvest, without editing the earlier spec automatically.
- Qualified-no-change is a successful outcome when GSD already covers a
  source behavior.

### 9.3 Resolve Before Planning

None at product level for a bounded qualification plan. Missing source
identity/rights and Qualify-record questions remain blockers for their
implementation/distribution units. Readiness is not a claim they are resolved.

### 9.4 Deferred to Planning

- Establish immutable permitted source identity and per-artifact rights,
  including Ontofactory's declared-MIT evidence and third-party notices.
- Settle exact Go types/schema versions, command exposure and packet locations
  after inspecting existing implementations, not from invented CLI syntax.
- Inspect full semantics/resources of partial/inventory-only records when
  selected. Denied actions remain denied absent later explicit authorization.
- Choose optional analyzers, runtime isolation, execution budgets and test
  adapters only for proven needs.
- Reconcile existing backlog/current source and the prior initiative without
  making this spec part of that earlier document.

## 10. Review and Handoff

Handoff target is intentionally `none`: persist this independent spec for
operator-selected Stage processing. No queue entries, plans or shipments are
created now. Dark mode is neither requested nor activated.

`BRAINSTORM_HANDOFF_READY`: artifact
`docs/product-specs/2026-12-04-agent-review-ontofactory-extraction-requirements.md`;
handoff status `ready_for_plan` for bounded qualification/adaptation;
unresolved product-level blocking questions none; affected source identity,
rights and tool prerequisites remain explicit; handoff target `none`.

Document review completed an author consistency pass covering candidate
completeness, observed local source references, evidence tiers, requirements/
tooling/acceptance IDs, policy conflicts, honest qualification status and
separation from the previous spec. Mechanical checks confirmed all 33 records,
12 requirements, 22 acceptance checks, required record fields, document links,
heading/table structure and the unchanged digest of the earlier spec.
Configured Markdown lint and the existing documentation-frontmatter test
passed. An initial frontmatter-test invocation was denied for disabling module
checksum verification; the successful invocation retained integrity checking.
These results do not imply upstream execution, adversarial plan-review or
implementation approval.
