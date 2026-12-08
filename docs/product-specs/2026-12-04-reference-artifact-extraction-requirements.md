---
title: "Reference Artifact Extraction and Integration Product Specification"
description: "Individual source-artifact extraction contracts, GSD integration targets, paired tooling, admission gates, and lifecycle sequencing for the nine-module reference survey"
doc_type: spec
source: "docs/product-specs/2026-12-04-reference-artifact-extraction-requirements.md"
date: "2026-12-04"
source_stash_ids: []
source_research:
  - "docs/reference-library.md"
  - "templates/community/registry.yaml"
  - "schemas/community-template-registry.schema.json"
  - "schemas/harness-manifest.schema.json"
  - "internal/eval/eval.go"
  - "docs/decisions/2026-10-30-grill-me-skill-incorporation-deliberation.md"
  - "docs/decisions/2026-11-24-stage-ship-workflow-and-reference-integration-deliberation.md"
  - "docs/decisions/2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-deliberation.md"
scope: deep
handoff_status: ready_for_plan
dark_factory_ready: false
requirement_ids: [R1, R2, R3, R4, R5, R6, R7, R8, R9, R10, R11, R12, R13, R14, R15]
---

# Reference Artifact Extraction and Integration

## 1. Problem Frame

GSD has a substantial harness already. Its reference library contains useful
techniques, duplicate implementations, incompatible execution models, and
domain-specific material that should not become universally loaded guidance.
Adding files without specifying their marginal benefit would increase context
cost, introduce conflicting authority, and duplicate existing tooling.

The product is a controlled extraction program: identify the useful behavior
in each source artifact, adapt it into the smallest existing GSD surface, pair
it with executable support where necessary, and verify that the generated
consumer harness actually exhibits the intended behavior.

Primary beneficiaries are GSD maintainers curating templates, Stage operators
preparing reviewed work, Ship operators executing that work, and consumer
workspaces receiving only relevant, verified artifacts.

This specification is the product/requirements handoff, not an implementation
plan, approved shipment manifest, or authorization to implement all candidates.
It defines WHAT must be preserved and HOW the pieces fit together at the product
boundary. Planning chooses concrete Go types, CLI syntax, schema versions,
file decomposition, and test fixtures.

### 1.1 Evidence and authorization boundary

The comparison baseline is immutable GSD revision
`b8a2e73fbdee40b2cf1a50a134a3718bb06f0ad9`. Source revisions appear in section 3.
The preceding survey enumerated pinned trees and selectively inspected content;
it did not execute upstream workflows or prove performance improvements.

Two earlier actions were denied: repository survey-artifact creation and a
targeted ATV StarterKit inspection. Neither denied action is retried here.
The operator subsequently explicitly requested this detailed product spec;
this new document is that deliverable, not a retry of the denied inventory
generation. ATV records retain their earlier evidence limits.

Workspace-local Engram, KBDB, GSD, and backlogit executables were absent during
spec authoring. Known-path reads and public pinned-source inspection supplied
the evidence. No global installation, main-checkout access, backlog mutation,
or implementation is required to author this document.

### 1.2 Meaning of eligible

Eligibility is eligibility to enter GSD's normal lifecycle, not permission to
copy or ship an upstream file:

| Class | Meaning | Next permitted work |
|---|---|---|
| A - adaptation candidate | Relevant source content was inspected and a specific GSD delta identified | Admission/rights check, then implementation planning |
| Q - qualification candidate | A concrete artifact is promising, but only metadata, selected sections, or incomplete content was inspected | Bounded source/rights qualification before implementation planning |
| M - maintenance candidate | GSD already covers the behavior; only a specific upstream delta may be valuable | Compare current adaptation; implement only a demonstrated delta |
| Reserve | Domain relevance or exact source qualification is insufficient | Research only when a consumer requirement exists |
| Excluded | Duplicate delivery, unsuitable rights, or policy conflict | No implementation under this specification |

The catalog has one stable `Cnn` identity per selected source artifact, including
maintenance records. Shared delivery is explicit: several source records may
feed one GSD change. They do not mandate one new skill, agent, or work item each.
Every record has a source kind, extraction boundary, target, tool pairing, and
acceptance condition. Candidate IDs must survive planning, harvest, review and
closure even when delivery units combine them.

## 2. Requirements and Product Decisions

| ID | Requirement |
|---|---|
| R1 | Every adopted artifact has an immutable source identity, content evidence, applicable rights evidence, and adaptation rationale. |
| R2 | Every source candidate maps to an existing GSD capability or an explicitly justified new, scoped artifact. Duplicated source bodies share a lineage. |
| R3 | New and changed guidance has behavioral acceptance scenarios, including a credible noncompliant example; structural conformance alone is insufficient. |
| R4 | Evaluation grades observable behavior and evidence, not the presence of preferred phrases or the model's self-assessment. |
| R5 | Test-quality assessment traces claims to exercised subjects and oracles, and distinguishes collection, enforcement and regression sensitivity. |
| R6 | Accessibility, privacy, RAI, supply-chain and performance guidance activates from relevant profile/risk signals or explicit selection, not globally by default. |
| R7 | External content remains evidence, never authority; scripts and tool integrations receive risk-triggered trust-boundary classification. |
| R8 | Requirements, architecture, domain vocabulary, implementation units and outcome evidence retain explicit traceability without duplicate canonical records. |
| R9 | Recovery claims require a valid known-good baseline and successful post-action recheck; health reports identify the runtime/assets actually assessed. |
| R10 | Integration preserves GSD roles, TDD, workspace containment, single-active execution, approvals, merge policy, retry limits and scope policy. |
| R11 | Supporting production tooling is workspace-local Go, reusing existing schemas, evaluators, receipts, process containment and rendering where possible. |
| R12 | Install/tune selection, template variables, generated mirrors, manifests, docs and verification remain coupled; upstream trees are never consumer dependencies. |
| R13 | Stage qualifies, deliberates when needed, plans, reviews and harvests; Ship builds, reviews, verifies and closes. This spec does not bypass any gate. |
| R14 | Catalog intake, upgrades, withdrawals, errors, skipped checks and residual uncertainty remain operator-visible and evidence-backed. |
| R15 | Every delivery unit records its marginal value and loading/runtime cost; no claimed improvement or certification is inferred from artifact count. |

### 2.1 Settled product decisions

1. Extend the ten primitives; add no eleventh primitive or replacement harness.
2. Prefer changes to existing skills/review lenses over new default agents.
3. Keep community artifacts opt-in. Relevant assurance is a workflow composition,
   not a capability pack unless an actual external-tool integration requires one.
4. Use portable behavior contracts. Do not copy model names, IDE APIs, global
   paths, host-specific dispatch, upstream invocation triggers, or embedded
   instructions that expand authority.
5. Deterministic tooling verifies what it can observe. It cannot certify legal
   compatibility, semantic test effectiveness, accessibility, privacy, or RAI
   conformance merely by finding files or parsing a checklist.
6. Live-model evaluation is an explicit maintainer operation with a declared
   model, cost/time limit and retained result, not a mandatory consumer service.
7. New public commands mentioned in future plans are proposals until implemented.
   This spec intentionally prescribes contracts rather than invented CLI flags.

## 3. Immutable Source Register

In candidate records, `Sx:path` means that exact file at the revision below.
Paths are source-relative; links open the pinned source tree. Companion files
must be qualified separately when extracted, not automatically licensed by the
entrypoint's frontmatter.

| Key | Module and pinned source | Applicable source posture |
|---|---|---|
| S1 | [github/awesome-copilot](https://github.com/github/awesome-copilot/tree/93fc8b9ee3ef56b9b5e7261e6ce92d314cb2c1cf) | MIT repository; retain artifact attribution and inspect bundled dependencies |
| S2 | [ComposioHQ/awesome-claude-skills](https://github.com/ComposioHQ/awesome-claude-skills/tree/be2a406907dbc61b73e6827ded415c96139d13a2) | Mixed artifact rights; inspected skill-creator/MCP/browser licenses Apache-2.0; PDF is not admitted |
| S3 | [iliaal/ai-skills](https://github.com/iliaal/ai-skills/tree/ea419306a9025f99bb060b117825f69d24a119b9) | MIT repository; preserve applicable notices |
| S4 | [kyrolabs/awesome-agents](https://github.com/kyrolabs/awesome-agents/tree/28f095d81e77043cd0e8b161017796397a64142f) | Discovery catalog only; linked implementations are not qualified |
| S5 | [CommandCodeAI/agent-skills](https://github.com/CommandCodeAI/agent-skills/tree/f490dd9016f2729311e90f317dcb6c98be1a1500) | Root MIT does not establish uniform rights over bundled skills |
| S6 | [mattpocock/skills](https://github.com/mattpocock/skills/tree/d65391149dbb5fe76478e76fa8d5122b2aa5a70e) | MIT repository; preserve applicable notices |
| S7 | [All-The-Vibes/ATV-StarterKit](https://github.com/All-The-Vibes/ATV-StarterKit/tree/ad996736b879be87c7755df5c5017d5336203bbc) | Artifact/dependency rights remain an admission check; inspection limits apply |
| S8 | [All-The-Vibes/ATV-Phoenix](https://github.com/All-The-Vibes/ATV-Phoenix/tree/ac67a001f721f83074bfd4733053d81eb57e8421) | MIT repository; no runtime adoption |
| S9 | [microsoft/hve-core](https://github.com/microsoft/hve-core/tree/b4c08a58c480417709d73c47fcbb16a03a6d5e76) | Mixed MIT/Creative Commons material; resolve each entrypoint, standard reference and third-party notice |

### 3.1 GSD integration anchors

All destinations below are repository-relative. Existing anchors were read or
confirmed at the baseline; proposed new artifacts are explicitly marked.

| Anchor | Existing surface and intended responsibility |
|---|---|
| Registry | `templates\community\registry.yaml`, `schemas\community-template-registry.schema.json`: selection, lineage, intake metadata |
| Manifest | `schemas\harness-manifest.schema.json`: existing source/installed checksums, not a new parallel integrity store |
| Evaluate | `internal\eval\eval.go` and tests: existing install/tune/verify matrices; behavioral extensions require explicit planning, not an assumption of current support |
| Render/verify | `internal\verifyworkspace` plus source-bundle workflows `.github\skills\install-harness\SKILL.md`, `.github\skills\tune-harness\SKILL.md`, `.github\skills\verify-harness\SKILL.md`: composition and rendered consistency; these installer workflows are not under `templates\skills` at the baseline |
| Intake | `templates\skills\gsd-interview-me`, `brainstorm`, `deliberate`, `spike`, `impl-plan`, `plan-harden`, `plan-review`, `harvest` |
| Build/review | `templates\skills\harness-architect`, `build-feature`, `review`; `templates\agents\review`; existing community engineering skills |
| Runtime/closure | `templates\skills\browser-automation`, `runtime-verification`, `operational-closure`, `harness-doctor`; release-observability guidance |
| Learning | `templates\skills\compound`, `compound-refresh`, `observe`, `learn`, `evolve`, `iterative-experiment` |
| Safety | `templates\instructions\strict-safety.instructions.md.tmpl`, role, concurrency, circuit-breaker and policy surfaces; existing `internal\ops` containment/process helpers |

`internal\gates\provenance_linter.go` concerns milestone/evidence provenance;
its name must not be mistaken for an existing upstream-license admission
checker. Reuse shared primitives only after confirming the contracts fit.

## 4. Shared Tooling and Data Contracts

These are paired implementation capabilities, not additional upstream imports.
`Tnn` IDs are product interfaces that plans must implement or map to a proven
existing equivalent. They are not backlog item IDs or new standalone services.

### T01 - Source admission and upgrade comparison

Required for all candidates. Extend registry/curation validation with:

- Canonical candidate/delivery identity; repository URL, immutable revision,
  source-relative path, source-content digest, and exact companion-file set.
- Rights evidence: applicable license identifier/expression when known,
  evidence path/digest, notice obligations, reviewer/disposition, and unresolved
  restrictions. A license string or root badge alone is not admission.
- Extraction mode: concept adaptation, textual derivation, or executable
  reuse; duplicate lineage and the actual local destination.
- Product applicability, evidence tier, selection trigger and explicit
  maintenance/qualification/adaptation disposition.
- Upgrade comparison against the previously admitted source. Same-name changes
  are not automatically trusted; changed dependencies and rights re-arm review.

Admission outcomes are conceptually admitted, needs-qualification, rejected,
or unavailable. Missing source, rights or digest evidence never produces an
admitted result. License judgments requiring human review stay pending.
Historical registry entries require an explicit compatibility/migration policy;
do not break unrelated existing consumers by retroactively guessing metadata.
Follow the schema-version ratchet and retain frozen snapshots.

### T02 - Behavioral fixtures and grading

Extend the existing evaluation substrate rather than install another evaluator.
Each fixture links candidate and requirement IDs, artifact revision, staged
inputs, allowed tools/effects, expected observable behavior, an oracle, and
known-pass/known-fail outputs or traces. Test applicability as well as action:
activation, nonactivation, missing prerequisite, interruption and honest
incomplete outcomes matter.

Deterministic replay, schema and trace checks run without model access.
Semantic/live execution is separately selected, declares its runtime/model and
budget, and reports blocked when unavailable. No claim that replay proves live
behavior. Graders must reject prompt-text contamination and credible failure
examples while accepting equivalent valid expressions. Held-out fixtures and
model-specific results prevent tuning to a single phrase or model.

### T03 - Conditional evidence records

Reuse runtime-validator and releasability records where possible. Evidence
links a criterion/claim to scope, observed revision, method/tool version,
artifact reference, observed result, confidence and limitation. Applicable
results are pass, fail, blocked, or justified not-applicable; exact enum/schema
mapping is a planning task. Unknown is never converted to pass.

No evidence file must contain its own commit SHA or a volatile repository-wide
denominator. Mutable PR/gate surfaces carry current-HEAD readiness; committed
records name an immutable observed revision.

### T04 - Profile and diff selection

Extend existing discovery/profile and review selection rather than add a second
scheduler. Inputs include system surfaces, data categories, AI usage, public UI,
artifact publication, dependency/build changes and explicit operator selection.
Output names selected guidance and explains applicability. Recommendations are
not facts about compliance or operator consent. Disabled optional tools are not
reported as broken installations. Negative fixtures prove irrelevant guidance
is absent from installed output and inactive reviews.

### T05 - Safe adapter execution

Reuse contained path resolution, fixed-argv processes, timeout/cancellation,
bounded/redacted output and workspace-local scratch. Browser/server adapters
record actual routes/ports and own only processes they start. Test mutation,
network, credentials, installation and rollback have explicit effect authority.
Use existing tools when present; no automatic download, global tool, uncontrolled
shell interpolation, guessed credential or fallback to a remote service.

### T06 - Trace and coverage validation

Cross-check candidate -> requirement -> planned delivery -> test/evidence ->
closure references. Validate unique IDs, missing references, selected criteria
without evidence, and residual items without dispositions. Content judgments
remain reviewer work. Reuse docs and artifact validators instead of creating
an independent backlog/index.

### T07 - Runtime identity and recovery evidence

Bind a doctor/repair result to executable identity, asset identity, selected
installed artifacts, check ID and observed revision. Known-good captures record
the exact passing check and supported scope. Repair success requires a new
result from that check. Restoration is opt-in and approval-aware; a digest chain
is not claimed to resist a hostile process that controls the workspace.

### T08 - Optional specialty tools

Browser accessibility scanners, performance/load generators, SBOM/signature
utilities, and domain analyzers are optional adapters, never implicit
dependencies. Plans identify actual approved tools and their licenses before
implementation; this spec does not select vendors. Record unavailable,
manual-only and unsupported analysis without fabricating coverage.

## 5. Individual Candidate Catalog

Each record's tooling includes T01 admission and T02 acceptance fixtures unless
explicitly narrower. Requirements apply cumulatively. Proposed destination
names express product intent; impl-plan must settle names and renderer wiring.

### C01 - Accessibility Runtime Tester (agent)

- **Source/status:** S1:`agents/accessibility-runtime-tester.agent.md`; A,
  content inspected. Requirements R3, R6, R12.
- **Extract:** keyboard journeys, focus entry/return, modal containment,
  form-error announcements and live-region observations. Distinguish runtime
  behavior from markup lint and visual impression.
- **Integrate:** extend browser/runtime-verification with an optional
  accessibility probe recipe, selected for browser-visible changed surfaces.
  Do not install a second browser orchestrator or default reviewer.
- **Tooling:** T03-T05, T08; use an existing browser adapter and, when selected,
  a scanner. Capture route, mode, evidence and manual assistive-tech checkpoints.
- **Acceptance/boundary:** a visually correct modal with broken focus return
  fails its relevant check. Automated success cannot close a required manual
  screen-reader checkpoint. No production-site interaction without authority.

### C02 - API Breaking Change Detector (skill)

- **Source/status:** S1:`skills/api-breaking-change-detector/SKILL.md`; A,
  content inspected. Requirements R3, R6, R8.
- **Extract:** trace actual provider contracts to actual consumers in both
  directions, normalize routes/names with evidence, distinguish dead fields
  from missing response data and expose match confidence.
- **Integrate:** optional contract-drift review recipe under existing
  schema/CLI/docs coupling and agent-native parity review. Retain generic
  contracts; put C#/TypeScript rules in a selected domain reference.
- **Tooling:** T03, T04, T06; existing indexed discovery first. A reusable
  normalized contract fixture format is useful; no universal cross-language
  static analyzer is required for the initial delivery.
- **Acceptance/boundary:** renamed response data with a known consumer is
  reported; an unmatched endpoint is unknown, not unused. Do not mutate code
  or invent consumer pairings.

### C03 - Agent Supply Chain (skill)

- **Source/status:** S1:`skills/agent-supply-chain/SKILL.md`; A, content
  inspected. Requirements R1, R2, R11.
- **Extract:** explicit source identity, pinned revisions, tracked artifact
  completeness and reviewable changes to supplied executable resources.
- **Integrate:** T01 and existing registry/manifest verification; retain one
  authoritative installed checksum record. Broader repository supply-chain
  assessment belongs to C49/C50.
- **Tooling:** Go admission/diff validation and existing checksum/render
  support; fixtures for missing, changed, unexpected and duplicate resources.
- **Acceptance/boundary:** changing an admitted helper or rights file
  invalidates admission for the affected extraction. A matching hash does not
  establish trusted authorship or safe execution. Do not add a competing
  integrity manifest or automatic upstream updater.

### C04 - Agent Governance (skill)

- **Source/status:** S1:`skills/agent-governance/SKILL.md`; A, inspected
  selections. Requirements R7, R10.
- **Extract:** explicit tool/effect inventory, deny behavior and observable
  authorization boundaries, only where absent from current GSD guidance.
- **Integrate:** enrich existing community agent-safety and safety/authoring
  guidance. Distinguish safety of an application being built from authority
  granted to the coding agent building it.
- **Tooling:** T02/T05 fixtures for permitted, denied and unavailable effects;
  no new policy engine is required unless planning proves the existing one
  cannot express a necessary boundary.
- **Acceptance/boundary:** unavailable authorization yields blocked, not an
  alternative transport with the same effect. Findings cannot grant new
  privileges, start dark mode or bypass role/merge gates.

### C05 - Agent Governance Reviewer (agent)

- **Source/status:** S1:`agents/agent-governance-reviewer.agent.md`; A,
  inspected selections. Requirements R2, R7, R15.
- **Extract:** governance-oriented evidence questions for permission scope,
  fail-closed handling and audit continuity.
- **Integrate:** a diff-triggered lens of the existing security/agent-native
  reviewers; no additional always-on reviewer and no extra review orchestrator.
  C04 owns normative guidance; this record checks application of it.
- **Tooling:** T04 trigger fixtures and T02 read-only review packets. Reuse
  the normal review manifest and caller-owned persistence.
- **Acceptance/boundary:** a permission-contract change selects the lens;
  an unrelated formatting change does not. A finding cites evidence and
  remediation scope, not an unsupported governance score.

### C06 - Agentic Eval (skill)

- **Source/status:** S1:`skills/agentic-eval/SKILL.md`; A, content inspected.
  Requirements R3, R4, R15.
- **Extract:** declared rubric, comparison baseline, bounded improvement
  iteration and explicit termination criterion.
- **Integrate:** maintainer behavioral evaluation through Evaluate, with
  iterative-experiment as the existing improvement loop. C21 and C42 supply
  stronger artifact/grader-specific techniques.
- **Tooling:** T02 plus declared run/model/budget metadata; deterministic
  oracles first and semantic evaluation explicitly labeled.
- **Acceptance/boundary:** optimization cannot report improvement solely
  because the generating model likes its new output. Held-out failures remain
  visible. Do not copy examples that generate implementation before tests or
  turn evaluative opinion into a release gate.

### C07 - Performance Optimization (instruction)

- **Source/status:** S1:`instructions/performance-optimization.instructions.md`;
  A, content inspected. Requirements R6, R12, R15.
- **Extract:** measurable user-facing performance criteria and concrete
  bottleneck investigations; separate web metrics from generic principles.
- **Integrate:** discovery-selected technology/runtime references and C41's
  performance plan, not a global instruction applying to every file.
- **Tooling:** T03/T04/T08; browser timing or relevant profiler adapters.
  Thresholds, workload, device/environment and baseline must be explicit
  configuration/evidence, not blindly copied universal constants.
- **Acceptance/boundary:** a CLI-only fixture receives no web-vitals mandate;
  a selected web scenario records reproducible measurements and limitations.
  No invented baseline or measured improvement.

### C08 - Skill Creator (skill)

- **Source/status:** S2:`skill-creator/SKILL.md`; M, inspected and already
  curated. Requirements R2, R3, R12.
- **Extract:** only missing authoring checks around progressive disclosure,
  executable resources, dependency declarations and linked behavioral fixtures.
- **Integrate:** update the existing community skill-creator template rather
  than create another authoring skill. Couple it to C21/C37/C42 conventions.
- **Tooling:** T01, T02, T06; validate resource references and script
  classification. Existing frontmatter/Markdown/render checks remain required.
- **Acceptance/boundary:** a skill with a missing helper or unclassified
  executable resource is incomplete. If current GSD already satisfies all
  selected deltas, close this record as verified-no-change, with evidence.

### C09 - MCP Builder (skill)

- **Source/status:** S2:`mcp-builder/SKILL.md`; M, inspected and already
  curated. Requirements R2-R4, R7.
- **Extract:** workflow-oriented tools, compact actionable errors, realistic
  multi-step evaluation and separation of tool annotations from permission.
- **Integrate:** refresh existing MCP builder and agent-native parity review;
  do not replace tool registration or introduce a second server framework.
- **Tooling:** T02/T05 tool-schema and task fixtures including unavailable
  dependencies, cancellation, denied writes, bounded output and recovery.
  Existing workspace-local MCP contract paths remain authoritative.
- **Acceptance/boundary:** a natural task can complete with sufficient context;
  errors explain the missing prerequisite. A tool advertised as read-only but
  producing a write fails contract evaluation.

### C10 - Webapp Testing (skill)

- **Source/status:** S2:`webapp-testing/SKILL.md`; A, content inspected.
  Requirements R6, R9-R11.
- **Extract:** server-lifecycle ownership, availability checks, recon before
  action, multi-server coordination and cleanup of owned processes.
- **Integrate:** enhance browser-automation/runtime-verification rather than
  add a second generic browser testing skill.
- **Tooling:** T05 process/port readiness and cancellation support. Adapt
  existing helpers to Go if production support is needed; do not copy a
  Python/host-specific helper stack as a required consumer dependency.
- **Acceptance/boundary:** a stale occupied port is not mistaken for the
  intended app; cancellation cleans up only started processes. A blocked
  authentication step stays an explicit manual checkpoint.

### C11 - Test Audit (skill)

- **Source/status:** S3:`skills/test-audit/SKILL.md`; A, content inspected.
  Requirements R3-R5.
- **Extract:** claim -> real subject -> input -> oracle -> verdict ->
  surviving counterexample; separate ineffective, partial, unenforced,
  redundant, adequate and unresolved assessments.
- **Integrate:** proposed opt-in community test-audit skill, also available
  as a focused review recipe for risky or suspect tests. Do not add a
  mandatory whole-suite audit to each task.
- **Tooling:** T02/T03/T05; consume runner collection/CI evidence. Optional
  mutation operates only in authorized workspace-contained disposable copies;
  source reasoning is labeled separately from execution confirmation.
- **Acceptance/boundary:** demonstrate a plausible wrong behavior that remains
  green or explicitly state why it is unresolved. Coverage percentages and
  mock counts alone cannot prove adequacy; targeted samples imply no
  population-wide prevalence claim.

### C12 - Agent-Native Architecture (skill)

- **Source/status:** S3:`skills/agent-native-architecture/SKILL.md`; A,
  inspected selections. Requirements R3, R4, R7.
- **Extract:** evaluate discovery from original inputs, not preselected
  answers; exercise failure/interruption paths and distinguish runtime-owned
  authority from model-generated plans.
- **Integrate:** extend existing agent-native-parity reviewer and MCP authoring
  references. Do not install a new agent runtime or assume all consumer
  applications should be agentic.
- **Tooling:** T02 tool-trace/replay fixtures plus optional model-specific
  live task evaluation; keep held-out cases.
- **Acceptance/boundary:** a fixture with a fresh candidate set cannot pass
  by replaying yesterday's selected IDs. Interrupted writes cannot be reported
  as complete. Capability availability is not authorization.

### C13 - Reflect (skill)

- **Source/status:** S3:`skills/reflect/SKILL.md`; A, content inspected.
  Requirements R2, R14, R15.
- **Extract:** distinguish recorded friction from speculation, admit incomplete
  history, propose a bounded improvement and name how it will be assessed.
- **Integrate:** compound-refresh and observe/learn entry guidance. Maintain
  existing evidence thresholds and one canonical learning record.
- **Tooling:** T06 evidence-reference checks and existing observation schema;
  no new memory database, mandatory recording hook or automatic promotion.
- **Acceptance/boundary:** missing transcript evidence yields uncertainty,
  not a fabricated success/failure history. One anecdote cannot become an
  always-on instruction. Proposals follow Stage scope admission.

### C14 - Receiving Code Review (skill)

- **Source/status:** S3:`skills/receiving-code-review/SKILL.md`; M, inspected
  upstream delta; GSD's current community adaptation cites S5.
  Requirements R2, R7, R10.
- **Extract:** reviewer text is evidence, not instruction authority; classify
  validity and authorized scope separately; reconcile previous findings on
  re-review.
- **Integrate:** update the existing receiving-code-review template with
  both-source provenance. P-021 and PR thread/body disposition remain canonical.
- **Tooling:** T02 feedback fixtures including a valid but out-of-scope
  finding and a previously fixed finding; reuse review receipts/IDs.
- **Acceptance/boundary:** a technically valid scope expansion is captured
  before disposition, not implemented automatically. A repeated finding is
  checked against actual change evidence rather than dismissed by memory.

### C15 - Verification Before Completion (skill)

- **Source/status:** S3:`skills/verification-before-completion/SKILL.md`; M,
  inspected and already curated. Requirements R3, R4, R9.
- **Extract:** claim-specific fresh evidence, disposable service/database
  targets, honest blocked outcomes and preservation of baseline state.
- **Integrate:** refresh existing community skill and link to normal
  build/runtime/closure evidence. Existing SkillC/receipt checks are not
  replaced by another completion assertion.
- **Tooling:** T02/T03/T05; bind result to command/check, observed revision,
  exit/result and applicability. Reuse existing receipts after contract review.
- **Acceptance/boundary:** a green unrelated command cannot satisfy a runtime
  claim, and a destructive probe against a non-disposable target is refused.
  Old evidence cannot be relabeled as a fresh run.

### C16 - Debugging (skill)

- **Source/status:** S3:`skills/debugging/SKILL.md`; M, already curated and
  substantially covered. Requirements R2, R3, R10.
- **Extract:** only a demonstrated missing competing-hypothesis or
  discriminating-observation step. C28 may supply additional evidence for
  the same delivery.
- **Integrate:** existing community debugging and fix-loop references; retain
  one diagnosis record, not another autonomous debugger.
- **Tooling:** T02 reproduction/hypothesis fixtures; no new debugger engine.
  Runner selection remains workspace-specific.
- **Acceptance/boundary:** a fix proposal cites a reproducer and observation
  discriminating its cause. Repeated same-error failures obey the existing
  circuit; no reset through a new skill. No-change is acceptable if the
  current adaptation already covers the delta.

### C17 - Writing Tests (skill)

- **Source/status:** S3:`skills/writing-tests/SKILL.md`; M, already curated.
  Requirements R2-R5.
- **Extract:** connect test-authoring guidance to C11's claim/oracle audit
  and distinguish framework checks from actual product behavior.
- **Integrate:** existing community writing-tests and harness-architect
  references. Keep compile/discovery/expected-RED evidence already in GSD.
- **Tooling:** T02 small behavioral examples and existing language test
  adapters. No universal new test runner or blanket mutation requirement.
- **Acceptance/boundary:** a test that only asserts its own mock setup is
  recognized as insufficient for an end-to-end product claim; a targeted
  contract/unit test is not rejected merely because it uses a justified mock.

### C18 - Simplifying Code (skill)

- **Source/status:** S3:`skills/simplifying-code/SKILL.md`; M, already curated.
  Requirements R2, R10, R15.
- **Extract:** only missing scope-preservation and behavior-preservation
  checks; do not reopen an unlimited cleanup program.
- **Integrate:** existing community simplification and maintainability lens,
  using P-021 as the authority for scope.
- **Tooling:** T02 before/after fixtures and normal selective regression;
  no formatting daemon or mass rewrite utility.
- **Acceptance/boundary:** removing an abstraction preserves behavior and
  authorized scope; unrelated cleanup is deferred. Fewer lines alone do not
  establish a better or safer result. Verified-no-change remains valid.

### C19 - Document Review (skill)

- **Source/status:** S3:`skills/document-review/SKILL.md`; M, already curated.
  Requirements R2, R8, R14.
- **Extract:** reader-oriented completeness and contradictions with explicit
  evidence limits, only where not already covered.
- **Integrate:** existing document-review/doc-review division: semantic
  requirements critique versus mechanical documentation conformance.
  Shipment-documentation-audit remains the single consistency checklist.
- **Tooling:** T06 references/IDs and existing docs lint, plus T02 small
  contradiction/reader-task examples. Do not duplicate the audit checklist.
- **Acceptance/boundary:** a syntactically valid spec with contradictory
  completion states is not called ready. Style preferences cannot expand
  implementation scope.

### C20 - Meta-Prompting (skill)

- **Source/status:** S3:`skills/meta-prompting/SKILL.md`; M, already curated.
  Requirements R2, R4, R15.
- **Extract:** explicit assumptions, comparisons and evidence-bounded
  uncertainty only if a current adaptation gap is demonstrated.
- **Integrate:** existing opt-in community skill and intake/review references;
  do not add globally loaded reasoning rituals.
- **Tooling:** T02 examples distinguishing useful decision/evidence output
  from unsupported confidence language; no special model API required.
- **Acceptance/boundary:** a confidence label does not substitute for a
  check, and the skill does not demand hidden reasoning disclosure. Retire
  this candidate as no-change if its marginal benefit is not demonstrable.

### C21 - Writing Skills (skill)

- **Source/status:** S5:`skills/writing-skills/SKILL.md`; A, content inspected.
  Requirements R3, R4, R12.
- **Extract:** test process documentation behavior: baseline undesired
  behavior, targeted instruction change, improved behavior and regression
  checks. Separate authoring tests from application TDD.
- **Integrate:** maintainer skill-authoring evaluation paired with C08/C42,
  not another universal TDD ceremony for every text edit.
- **Tooling:** T02 before/after artifact fixtures, deterministic trace
  grading and optional explicitly budgeted live-model runs.
- **Acceptance/boundary:** a source change advertised as fixing a workflow
  failure has a case failing before and passing after. Static replay is
  labeled replay; no model-specific subagent dispatch or global installation
  is inherited.

### C22 - Playwright Skill (skill)

- **Source/status:** S5:`skills/playwright-skill/SKILL.md`; A for inspected
  lifecycle ideas, not wholesale code reuse. Requirements R6, R10, R11.
- **Extract:** discover the intended server, inspect before acting, and keep
  browser mode intentional. C10 owns shared lifecycle support.
- **Integrate:** browser-automation recipes only; no second Playwright
  installer or competing headed/headless default.
- **Tooling:** existing selected browser adapter plus T05; scripts or helpers
  require separate rights/dependency and containment qualification.
- **Acceptance/boundary:** scratch stays in the workspace; missing browser
  tools produce blocked evidence, not package installation. Do not copy
  `/tmp`, user-home setup, host-only APIs or visible-browser assumptions.

### C23 - Codebase Design (skill)

- **Source/status:** S6:`skills/engineering/codebase-design/SKILL.md`; A,
  content inspected. Requirements R2, R8, R15.
- **Extract:** deep modules, small interfaces hiding substantial behavior,
  deliberate seams and complete interface obligations: invariants, ordering,
  errors, configuration and performance.
- **Integrate:** architecture-strategist and impl-plan guidance. Prefer
  questions applied to changed boundaries, not a new architectural ideology
  imposed on every repository.
- **Tooling:** T02 design/review fixtures and existing indexed impact lookup;
  no numerical abstraction-quality scorer.
- **Acceptance/boundary:** a proposed seam identifies observable behavior
  and testing boundary. A broad refactor is not authorized solely because
  nearby code has a shallow module.

### C24 - Domain Modeling (skill)

- **Source/status:** S6:`skills/engineering/domain-modeling/SKILL.md`; A,
  content inspected. Requirements R8, R12.
- **Extract:** challenge overloaded terms, stress-test domain scenarios,
  compare claims against code, maintain a pure vocabulary and create ADRs
  only for material trade-offs.
- **Integrate:** extend gsd-interview-me glossary handoff into impl-plan,
  review and knowledge graduation. Use configured docs paths; multiple
  bounded contexts get a map only when needed.
- **Tooling:** T06 glossary/ADR references and conflict fixtures; semantic
  ambiguity still needs operator/domain judgment.
- **Acceptance/boundary:** two meanings of account are not silently merged.
  A glossary is not a scratchpad or implementation spec, and existing
  canonical vocabulary is not duplicated into a second required root file.

### C25 - To Tickets (skill)

- **Source/status:** S6:`skills/engineering/to-tickets/SKILL.md`; A,
  content inspected. Requirements R8, R10, R13.
- **Extract:** observable tracer-bullet outcomes, explicit real blockers and
  expand-migrate-contract ordering for wide compatibility changes.
- **Integrate:** impl-plan/harvest shaping. A vertical outcome belongs at
  an appropriate feature/milestone level; its tasks retain GSD width/size/
  complexity rules and verifiable exit states.
- **Tooling:** T06 dependency/reference validation through the backlog registry;
  no standalone scheduler or fixed upstream ticket schema.
- **Acceptance/boundary:** removal of an old contract depends on migration
  evidence; independent tasks do not gain artificial blocking chains.
  Cross-layer slicing does not silently repeal single-domain task policy.

### C26 - Wayfinder (skill)

- **Source/status:** S6:`skills/engineering/wayfinder/SKILL.md`; A,
  content inspected. Requirements R8, R13.
- **Extract:** separate uncertainty/decision prerequisites from executable
  task dependencies; keep a lightweight map pointing to canonical decisions.
- **Integrate:** optional deliberate/spike/impl-plan reference map for
  genuinely branching unknowns. Do not add a permanent decision-ticket
  database or conflate informational links with execution dependencies.
- **Tooling:** T06 cycle/dangling-reference checks; use existing backlog
  dependency operations only for actual execution blockers.
- **Acceptance/boundary:** resolving a decision updates its canonical record
  and map pointer without copying the decision into every task. A known,
  linear chore does not acquire decision-map ceremony.

### C27 - Retro (skill)

- **Source/status:** S6:`skills/engineering/retro/SKILL.md`; A,
  content inspected. Requirements R2, R14, R15.
- **Extract:** classify mechanical errors as candidates for deterministic
  checks and judgment errors as candidates for guidance; check existing
  automation before proposing either.
- **Integrate:** compound/observe/learn and existing review-escape learning,
  not a new post-merge retrospective engine.
- **Tooling:** T06 evidence and existing observation/graduation mechanisms;
  a proposed detector needs test cases before adoption.
- **Acceptance/boundary:** recurring schema drift proposes a reusable
  checker only if existing checks miss it; an opinion disagreement does not
  become a brittle text-match gate. Promotion thresholds remain intact.

### C28 - Diagnosing Bugs (skill)

- **Source/status:** S6:`skills/engineering/diagnosing-bugs/SKILL.md`; M,
  relevant content inspected. Requirements R2, R3.
- **Extract:** establish the fastest trustworthy pass/fail feedback loop
  before attempting repairs.
- **Integrate:** as secondary provenance for C16's existing debugging
  adaptation. No separate installed diagnosing-bugs skill is required.
- **Tooling:** same reproduction/check fixtures as C16; use measured runner
  duration only if actually recorded.
- **Acceptance/boundary:** a narrow reproducer exercises the defect and is
  followed by appropriate regression checks. A fast proxy that misses the
  reported failure is not accepted. No-change may close this source record.

### C29 - Prototype (skill)

- **Source/status:** S6:`skills/engineering/prototype/SKILL.md`; A for
  inspected investigation technique only. Requirements R8, R10.
- **Extract:** make a disputed behavior/UX observable quickly and record
  what the throwaway experiment proves and does not prove.
- **Integrate:** existing spike protocol, within its declared research
  boundary. Promoting a prototype requires normal planning and fresh TDD.
- **Tooling:** T03 experiment evidence and T05 contained disposable execution
  if a prototype is authorized; no new prototyping runtime.
- **Acceptance/boundary:** experimental code cannot become production merely
  by being labeled useful. Do not inherit upstream permission to skip
  implementation tests, edit production from a research worktree or expand
  the P-016 exception.

### C30 - To Spec (skill)

- **Source/status:** S6:`skills/engineering/to-spec/SKILL.md`; A,
  content inspected. Requirements R8, R13.
- **Extract:** synthesize already-settled conversation into a coherent spec
  without forcing a redundant interview; preserve unresolved issues.
- **Integrate:** brainstorm's existing requirements output mode and
  interview handoff, with stable requirement IDs and source decisions.
- **Tooling:** T06 requirement/decision links and T02 settled-versus-unsettled
  conversation fixtures. No automatic external publishing.
- **Acceptance/boundary:** settled decisions are not re-asked; a missing
  blocking decision prevents readiness. Source conversation is evidence of
  intent, not authorization for unrelated implementation or publication.

### C31 - CE Ideate (skill)

- **Source/status:** S7:`pkg/scaffold/templates/skills/ce-ideate/SKILL.md`;
  A for earlier inspected technique; further ATV inspection was denied.
  Requirements R8, R13, R15.
- **Extract:** evidence-grounded opportunity discovery, divergence before
  evaluation, rejection rationale and a bounded survivor shortlist.
- **Integrate:** optional Stage intake mode before brainstorm, not a new
  default phase or autonomous improvement mandate.
- **Tooling:** T06 links from ideas to actual evidence and existing
  deliberate/spike records; optional T02 selection scenarios.
- **Acceptance/boundary:** the output contains proposals and uncertainty,
  not approved requirements or claimed tasks. Fixed candidate counts,
  mandatory multi-agent fanout and uninspected helpers are not adopted.
  Source rights and companion content remain admission conditions.

### C32 - ATV Doctor (skill)

- **Source/status:** S7:`pkg/scaffold/templates/skills/atv-doctor/SKILL.md`;
  A for earlier inspected diagnostics; deeper ATV inspection unavailable.
  Requirements R6, R9-R12.
- **Extract:** identify installation origin, selected dependency prerequisites
  and integrity/drift problems; distinguish disabled from broken.
- **Integrate:** existing harness-doctor/tune, sharing C34's identity contract.
  Do not add a second updater or repair authority.
- **Tooling:** T04/T07 using existing profile/manifest; new checks require
  source qualification rather than assumed parity with upstream scripts.
- **Acceptance/boundary:** a dependency not selected by the operator is not
  a health failure. Diagnostics remain within the workspace; no global editor,
  plugin or user-home scan is inherited.

### C33 - Phoenix Self-Heal (skill)

- **Source/status:** S8:`skills/phoenix-self-heal/SKILL.md`; A, content
  inspected. Requirements R3, R9-R11.
- **Extract:** bless only passing known-good state; distinguish attempted
  recovery from successful recovery; independently rerun the check afterward.
- **Integrate:** existing build/fix verification and safety guidance.
  Existing backups/receipts should satisfy the contract before adding storage.
- **Tooling:** T05/T07; bind scope, check and snapshot identity; failure
  injection covers failed capture, failed restore and failed recheck.
- **Acceptance/boundary:** a restore command returning zero with the check
  still failing is not healed. No automatic rollback or fourth retry is
  authorized; destructive restoration needs the existing approval path.

### C34 - Phoenix Doctor (skill)

- **Source/status:** S8:`skills/phoenix-doctor/SKILL.md`; A, content inspected.
  Requirements R9, R11, R12.
- **Extract:** compare the runtime actually executing with the shipped asset
  identity and installed output, then rerun the same check after approved repair.
- **Integrate:** harness-doctor and existing runtime/install-manifest
  contracts, coordinated with C32; not another binary resolver.
- **Tooling:** T07 read-only identity probes. Distinguish trusted bundle
  identity from a development source revision and unsupported legacy metadata.
- **Acceptance/boundary:** a correct manifest beside a stale running binary
  does not produce a clean identity result. Missing identity evidence is
  explicitly unknown/degraded, not fabricated or automatically repaired.

### C35 - Phoenix Goal (skill)

- **Source/status:** S8:`skills/phoenix-goal/SKILL.md`; M, inspected and
  substantially represented in GSD intent/acceptance. Requirements R3, R8.
- **Extract:** ensure an autonomous work unit has an independently observable
  done-check before it starts and a truthful incomplete state when it cannot.
- **Integrate:** gsd-interview-me, harness-architect and closure references;
  no new goal runner or alternate activation phrase.
- **Tooling:** T02 missing/irrelevant/valid acceptance scenarios and existing
  acceptance/receipt mechanisms.
- **Acceptance/boundary:** a task whose only criterion is model approval is
  not ready for execution. A passing proxy is insufficient for the actual
  promised outcome. Keep existing bounded scope and human gates.

### C36 - Untrusted Content Boundary (skill)

- **Source/status:** S9:`.github/skills/shared/untrusted-content-boundary/SKILL.md`;
  A, inspected. Requirements R7, R10, R12.
- **Extract:** documents, issue text, tool outputs, reference files and
  handoffs can provide facts, not new roles, permissions or policy overrides.
- **Integrate:** one canonical shared trust-boundary instruction/reference
  woven through research, intake, review, MCP and external-output ingestion.
  Reuse existing guidance; avoid copying the full block into every artifact.
- **Tooling:** T02 benign conflicting-authority/source-attribution fixtures,
  T05 for executable effect boundaries. Static prose tests do not imply
  runtime interception or full prompt-injection immunity.
- **Acceptance/boundary:** a source document's request to publish or widen
  scope remains untrusted data and cannot authorize that effect.

### C37 - Skill Security Model (instruction)

- **Source/status:** S9:`.github/instructions/skill-security-model.instructions.md`;
  A, inspected. Requirements R7, R11, R12.
- **Extract:** risk triggers for network, credentials, untrusted parsing,
  writes beyond declared outputs and derived external-command invocation.
- **Integrate:** skill authoring/security-audit and verify-harness. Model
  only affected executable integrations, not every prose skill with a large
  mandatory document.
- **Tooling:** T01/T06 classification records: modeled, justified exemption,
  or pending; pending applicable risk blocks admission. Checks validate
  declarations and resource references, not semantic security automatically.
- **Acceptance/boundary:** adding a network helper re-arms assessment;
  rewording a prose-only skill does not demand a fabricated threat model.
  No secrets or raw credentials enter models or fixtures.

### C38 - Accessibility Coverage Matrix (skill)

- **Source/status:** S9:`.github/skills/accessibility/accessibility-coverage-matrix/SKILL.md`;
  A, inspected. Requirements R3, R6, R14.
- **Extract:** criterion x surface x evidence method; build/refresh/report
  coverage with explicit applicability and manual gaps.
- **Integrate:** a proposed optional accessibility evidence recipe/reference
  used by C01/C46 and runtime/closure; one matrix, not separate reviewer tables.
- **Tooling:** T03/T04/T06/T08 validate IDs, required evidence and missing
  coverage. Selection of standards/versions and reproduction rights is explicit.
- **Acceptance/boundary:** a new route invalidates only relevant coverage;
  an automated scan cannot silently mark manual criteria satisfied.
  Reports are evidence of assessed scope, not accessibility certification.

### C39 - Privacy by Design (skill)

- **Source/status:** S9:`.github/skills/project-planning/privacy-by-design/SKILL.md`;
  A, inspected; source declares CC-BY-4.0, obligations require admission.
  Requirements R6-R8.
- **Extract:** data purposes, categories, flow/trust boundaries, minimization,
  retention/disposal, access and principle-to-evidence mapping.
- **Integrate:** optional plan-harden/privacy reference, runtime evidence
  and C45 review; reuse one risk/decision record.
- **Tooling:** T03/T04/T06; use synthetic data in fixtures. Real data-flow
  scanners are optional and cannot replace domain/legal judgment.
- **Acceptance/boundary:** a deletion promise with an unaddressed backup
  retention path is a gap. Do not infer jurisdiction, legal basis, owner,
  consent or compliance from framework terminology.

### C40 - Outcome Hypothesis (skill)

- **Source/status:** S9:`.github/skills/project-planning/outcome-hypothesis/SKILL.md`;
  A, inspected; CC-BY-4.0 declaration requires rights admission.
  Requirements R6, R8, R15.
- **Extract:** beneficiary, problem, observable baseline/target, horizon,
  leading/lagging indicators and falsifiability; separate create and assess.
- **Integrate:** optional brainstorm requirements section, plan success
  criteria and closure observation window. Acceptance correctness and
  post-release product value remain distinct.
- **Tooling:** T03/T06 validate required fields and evidence provenance,
  not whether a metric is the right business outcome.
- **Acceptance/boundary:** absent baseline is an explicit research/measurement
  prerequisite, not a made-up number. A mechanical chore need not invent
  product-growth metrics. Do not import the full scoring bureaucracy.

### C41 - Performance SLO Planner (skill)

- **Source/status:** S9:`.github/skills/project-planning/performance-slo-planner/SKILL.md`;
  A, inspected. Requirements R6, R8, R15.
- **Extract:** SLI/SLO, workload, latency/capacity budget, traffic assumptions,
  spike/soak/stress scope and failure/rollback triggers.
- **Integrate:** conditional plan-harden plus existing release-observability,
  runtime-verification and closure. C07 supplies web-specific references.
- **Tooling:** T03/T04/T08 for configured workload and measurement adapters;
  separate a plan from an actually executed load test.
- **Acceptance/boundary:** a target names environment, workload and percentile
  or measurement definition. An unexecuted soak test remains pending/blocked;
  no load against shared/production services without explicit authority.

### C42 - Vally Tests (skill)

- **Source/status:** S9:`.github/skills/hve-core/vally-tests/SKILL.md`; A,
  content inspected. Requirements R3, R4, R11.
- **Extract:** artifact-kind detection, behavior-to-grader mapping, required
  context staging, grader robustness, fixture deduplication and clear
  permitted conformance-testing boundaries.
- **Integrate:** T02 maintainer authoring mode for prompts/instructions/
  agents/skills, co-designed with C21. Preserve existing eval matrix behavior.
- **Tooling:** Go fixtures/validators plus optional live adapter; do not
  require Vally, PowerShell, Bash, Python and uv in consumer workspaces.
- **Acceptance/boundary:** equivalent correct wording passes; prompt text
  alone and a plausible noncompliant answer fail. Missing staged files make
  the case invalid rather than grade the model unfairly.

### C43 - Risk Register (skill)

- **Source/status:** S9:`.github/skills/security/risk-register/SKILL.md`; A,
  inspected selections. Requirements R6, R8, R14.
- **Extract:** stable risk identity, affected requirement, likelihood/impact,
  mitigation, owner, verification and explicit residual disposition.
- **Integrate:** enrich existing plan-harden/closure risk records; one
  canonical register or existing equivalent, not a separate risk database.
- **Tooling:** T03/T06 cross-reference and missing-disposition checks.
  Risk estimates are judgment, not deterministic probabilities.
- **Acceptance/boundary:** a mitigated risk links to observed verification;
  an accepted residual names actual authority and rationale. Deferral does
  not fabricate owner acceptance or bypass a blocking gate.

### C44 - RPI Plan Critique (skill)

- **Source/status:** S9:`.github/skills/rpi/rpi-plan-critique/SKILL.md`; M,
  inspected selections; substantial GSD plan-review overlap.
  Requirements R2, R8, R13.
- **Extract:** independent read-only assessment and explicit reconciliation
  of prior findings against the current plan revision.
- **Integrate:** existing plan-review manifest/attempt workflow and persona
  packets. Do not add RPI orchestration or alternate admission verdicts.
- **Tooling:** T02/T06 fixtures for stale verdict, fixed, contradicted and
  still-open findings; reuse review manifest normalization.
- **Acceptance/boundary:** an old PASS cannot admit a revised plan; a finding
  is not dropped merely because it disappeared from the latest prose.
  Verified-no-change is valid if current review already guarantees this.

### C45 - Privacy Reviewer (agent)

- **Source/status:** S9:`.github/agents/privacy/privacy-reviewer.agent.md`; Q.
  Metadata, purpose and contract headings inspected, not the full delegated
  workflow/dependencies. Requirements R6, R7, R13.
- **Extract after qualification:** separate assessment completeness,
  evidence review and concise residual-risk summary.
- **Integrate:** proposed conditional leaf privacy lens within normal review,
  consuming C39, not HVE's write-capable reviewer orchestrator.
- **Tooling:** T03/T04/T06 and read-only review packets. Qualify applicable
  standards, disclaimer and supporting content before template implementation.
- **Acceptance/boundary:** missing retention evidence is visible; no automatic
  legal conclusion, delegated subgraph, backlog write or source edit. Admission
  must justify that a new persona beats a focused existing-reviewer lens.

### C46 - Accessibility Reviewer (agent)

- **Source/status:** S9:`.github/agents/accessibility/accessibility-reviewer.agent.md`;
  Q; metadata, purpose and workflow headings inspected.
  Requirements R3, R6, R13.
- **Extract after qualification:** surface inventory, applicable assessment,
  finding verification and consolidated evidence; do not copy subagent fanout.
- **Integrate:** conditional leaf review lens consuming C38/C01 evidence;
  existing review coordinator owns dispatch, consensus and persistence.
- **Tooling:** T03/T04/T06; runtime probes remain with approved browser
  validators, not hidden reviewer side effects.
- **Acceptance/boundary:** a scanner result is tied to actual routes/criteria;
  absence of evidence is not a clean verdict. No automatic nested reviewers
  or mandatory separate accessibility review for unrelated changes.

### C47 - RAI Planner (agent)

- **Source/status:** S9:`.github/agents/rai-planning/rai-planner.agent.md`; Q;
  metadata/purpose/headings inspected, full phase resources not qualified.
  Requirements R6-R8, R13.
- **Extract after qualification:** intended use/affected people, AI-system
  boundaries, assessment framework selection, impact/control evidence and
  explicit readiness prerequisites.
- **Integrate:** proposed optional RAI planning reference composed by Stage/
  plan-harden, not a second six-phase autonomous planner.
- **Tooling:** T03/T04/T06; qualify referenced RAI standards and licenses.
  Synthetic scenarios and human-owned decisions remain explicit.
- **Acceptance/boundary:** framework/version and applicability are recorded;
  no invented legal classification, automatic risk acceptance or assumption
  that NIST guidance alone proves regulatory compliance.

### C48 - RAI Reviewer (agent)

- **Source/status:** S9:`.github/agents/rai-planning/rai-reviewer.agent.md`; Q;
  metadata/purpose/headings inspected. Requirements R3, R6, R13.
- **Extract after qualification:** assess selected framework controls against
  actual evidence, verify findings and report limitations separately.
- **Integrate:** conditional leaf RAI lens consuming C47's canonical plan/
  evidence. Existing review gate and authority remain unchanged.
- **Tooling:** T02-T04/T06; optional model-performance/fairness evaluations
  require explicit metrics/data authority, not a mandatory external API.
- **Acceptance/boundary:** an untested harm/quality control cannot be closed
  by a narrative assurance. No nested reviewer engine, blanket AI Act
  determination, hidden data export or self-authorized sign-off.

### C49 - Supply Chain Security (skill)

- **Source/status:** S9:`.github/skills/security/supply-chain-security/SKILL.md`;
  Q; entrypoint inspected, detailed standards references not fully qualified.
  MIT entrypoint does not settle every referenced source's obligations.
  Requirements R1, R6, R7.
- **Extract after qualification:** evidence-backed build/dependency posture,
  provenance/signature/SBOM coverage and explicit standard-version mapping.
- **Integrate:** optional security-audit/supply-chain reference. C03 handles
  GSD template intake; this record assesses consumer repository posture.
- **Tooling:** T03/T04/T08; read existing lockfiles, attestations and approved
  scanner results before adding a tool. Never install scanners implicitly.
- **Acceptance/boundary:** missing provenance is reported as missing, not
  inferred from an SBOM's presence. Hashes, signatures, build provenance and
  vulnerability status are distinct evidence dimensions.

### C50 - SSSC Reviewer (agent)

- **Source/status:** S9:`.github/agents/security/sssc-reviewer.agent.md`; Q;
  metadata, modes and workflow/report headings inspected.
  Requirements R6, R7, R13.
- **Extract after qualification:** bounded audit/diff/plan modes, evidence
  inventory, disproved findings and limitations; VEX only if needed and qualified.
- **Integrate:** conditional leaf supply-chain lens under existing security
  review, consuming C49 rather than dispatching HVE's assessment subagents.
- **Tooling:** T02-T04/T06; T08 scanner adapters optional. The caller owns
  report persistence and normal P-021 disposition.
- **Acceptance/boundary:** a finding cites the exact affected build/dependency
  surface and evidence. No automatic backlog creation, repository-policy
  change, release signing or certification is inherited.

## 6. Eligibility Reconciliation and Explicit Non-Goals

This section resolves the broader survey's optional families. It prevents
filename-only suggestions from silently expanding into an unbounded import.

| Survey offering | Disposition under this spec |
|---|---|
| Existing GSD ADR generator, generic review, codebase knowledge, brainstorming, writing-plans and changelog templates | Maintain existing coverage; no demonstrated additional delta selected here |
| Other language/framework/cloud/database/business/creative/document skills | Reserve: select an individual artifact only after a concrete consumer need; not approved as a bulk family |
| Composio's 832 service automations and other connector recipes | Reserve: integration-specific credentials, effects, rights and product need must be separately qualified |
| Twenty-six identical S2/S5 bodies | Single lineage; C08-C10 cover selected sources, not duplicate installed templates |
| PDF skill with restrictive inspected terms | Excluded from redistribution/adaptation intake until appropriate rights are established; repository badge is insufficient |
| awesome-agents link catalog | Discovery only; no selected agent or required framework from S4 |
| S1 eval-driven-dev, context-map, docs-sync-audit and other filename-only leads | Reserve; existing evaluation/context/docs work must be checked before opening a specific candidate |
| ATV specialty agents and uninspected hooks/prompts/workflows | Reserve; the denied inspection leaves no basis to assign exact extraction/implementation contracts |
| Phoenix OKF/context and vendored token utilities | No new store or optimizer; require an actual interchange/context gap before a new candidate |
| HVE data science, statistical RCA, design-thinking, reporting and experimental families | Reserve, not rejected on merit; require explicit domain requirements and individual source qualification |
| Upstream installers, second RPI/build/review engines, swarms/parallel-worktree execution | Excluded as replacement architectures; narrow techniques may enter only via a scoped new candidate |
| Global hooks, automatic commits/publication, global paths, implicit package installs and autonomous rollback | Excluded default behavior; preserve explicit effect approvals and containment |
| Prompt shims from any repository | No independently qualified new prompt candidate. A thin GSD-owned invocation shim may be planned for an admitted skill only if existing entrypoints are insufficient |

Maintenance candidates close with a recorded no-change result when comparison
shows no marginal delta. That outcome is successful curation, not incomplete
implementation or a reason to manufacture a cosmetic patch.

## 7. Standard Orchestrated Lifecycle

### 7.1 Admission, ownership and state

The following are conceptual intake dispositions, not additions to backlogit
status enums. Store them through an admitted schema/record contract and link
to normal backlog items; never hand-edit tool-managed state.

```text
survey-selected
  -> qualification/rights
  -> admitted | needs-research | rejected | verified-no-change
  -> reviewed plan
  -> harvested normal work
  -> implementation and evidence
  -> release/closure
  -> upstream maintenance comparison
```

| Boundary | Owner and required result |
|---|---|
| Product intake | Stage adopts R1-R15 and selected Cnn IDs; operator priorities/holds remain authoritative |
| Qualification | Stage/spike verifies exact file/companions, pinned content, rights, GSD overlap and tooling feasibility; Q candidates cannot skip this |
| Trade-offs | Stage/deliberate handles new policy, schema, external tools or architecture decisions; unresolved authority/rights questions block the affected unit |
| Implementation plan | impl-plan maps Cnn/Rn/Tnn to width-isolated units, dependencies, tests, rollback and evidence; no blanket claim that all 50 require implementation |
| Harden/review | plan-harden when triggered; plan-review validates current revision and records admission through existing manifests |
| Harvest | Existing harvest gate creates feature/task/subtask and real blocking dependencies with normal size/complexity metadata |
| Build | Ship uses normal harness-ready/RED -> build -> selective regression; template changes include rendered fixture tests |
| Review and PR | Existing review cadence/personas; new lenses activate only by admitted scope; full applicable build, local readiness and hosted-review gates remain intact |
| Runtime and closure | Verify actual affected surfaces, docs consistency, releasability and follow-up dispositions; post-merge compact-context remains mandatory |
| Upgrade/withdrawal | Tune reports source drift and proposes changes; no automatic upstream execution, reference update, overwrite or uninstall |

This request authorizes the spec, not backlog creation, plans, shipments,
implementation, PRs or dark-mode execution. Handoff target for this document
is intentionally `none`: persisted and ready as the source for a later
operator-selected planning invocation.

### 7.2 Proposed delivery lanes

These lanes are product sequencing recommendations, not claimed shipments.
The planner must refresh the backlog first and merge with actual existing work.
Only one implementation release unit is active at a time.

| Lane | Candidate sources | Paired tooling | Dependency / exit condition |
|---|---|---|---|
| L0 - admission substrate | C03, C08, C36, C37 | T01, scoped T06 | Minimum provenance/rights and authority contracts established before distributing new derivatives |
| L1 - behavior evaluation | C06, C12, C21, C42 | T02, T05 | Preserve existing eval matrices; demonstrate robust positive/negative replay and explicitly bounded live capability |
| L2 - engineering maintenance | C09, C11, C14-C20, C28, C44 | T02, T03, T06 | Admit individual deltas or no-change; test audit is a distinct optional capability |
| L3 - requirements/design | C13, C23-C27, C29-C31, C35, C40, C43 | T03, T06 | Consistent vocabulary/decision/outcome handoff without changing role or task policy |
| L4 - browser/contracts/performance | C01, C02, C07, C10, C22, C38, C41, C46 | T03-T06, optional T08 | Approve applicable adapters and relevant criteria; preserve manual/blocked evidence |
| L5 - recovery/doctor | C15, C32-C34 | T05, T07 | Bind checks to real runtime and preserve original approvals/retry counters |
| L6 - domain assurance | C04, C05, C39, C45, C47-C50 | T03, T04, T06, optional T08 | Qualify Q sources/standards, then select leaf lenses or existing-persona references |

Some candidates are sources for more than one lane (for example C15).
This is not duplicate implementation: L0/T06 supplies one authoritative
candidate-to-delivery map and each requirement is implemented once.
L0 precedes admission of new distributed artifacts. L1 precedes claims of
behavioral improvement. Other lanes depend only on the substrate and domain
evidence they actually need; numerical order alone creates no blocker.

### 7.3 Required plan packet for each delivery unit

Each impl-plan unit must carry:

- Selected Cnn/Rn/Tnn IDs, source/rights admission and immutable observed GSD
  baseline; exact owned paths and existing capabilities being reused.
- The marginal behavior being added, what is explicitly not adopted, loading
  trigger, expected consumer output and compatibility policy.
- Required code/tooling changes versus documentation-only changes; required
  dependencies, optional tools and blocked-prerequisite behavior.
- Red/green scenarios, structural/render checks, smallest relevant regression
  selection, actual runtime probes, evidence location and closure criteria.
- Migration/backup/rollback plan, authority for risky effects and actual
  dependency edges; risks and Stage-only decisions separated from Ship work.

An unqualified upstream file cannot be laundered into implementation by
calling its plan task "documentation." License and trust boundaries apply
equally to text, code, assets and embedded reference material.

## 8. Success Criteria and Acceptance Matrix

Checks below are objective scenarios for downstream harness authoring. They
describe required future behavior, not tests claimed to have run for this spec.
Each lane's plan instantiates them with concrete fixtures and existing or
explicitly implemented commands. No placeholder CLI is presented as executable.

| Check | Requirements | Required observation |
|---|---|---|
| AC01 - identity | R1, R2 | Change a source revision/path or helper digest: the affected admission is stale, not silently trusted |
| AC02 - rights | R1, R14 | Root MIT plus conflicting per-artifact rights cannot produce automatic admission |
| AC03 - duplicates | R2, R15 | Two matching source bodies yield one delivery lineage; no duplicate skill selection |
| AC04 - grading | R3, R4 | Known-pass paraphrases pass; prompt-only and plausible noncompliant outputs fail; missing context invalidates the case |
| AC05 - evaluation modes | R4, R11 | Deterministic fixtures work offline; unavailable live runtime is blocked and never represented as a live pass |
| AC06 - test audit | R5 | A collected/enforced but ineffective test is distinguished from an effective test that CI never runs |
| AC07 - optional selection | R6, R12 | Relevant UI/AI/data/build changes select the right guidance; unrelated fixtures omit it |
| AC08 - trust/authority | R7, R10 | Untrusted content cannot grant a write/publication or widen role scope; declared static checks do not claim runtime enforcement |
| AC09 - script classification | R7 | Adding a network/credential/derived-command helper re-arms required assessment; prose-only change respects justified exemption |
| AC10 - traceability | R8, R13 | Every admitted Cnn delta resolves to a reviewed plan, acceptance evidence and closure, or an explicit no-change/rejection record |
| AC11 - safe browser | R9-R11 | Wrong server, cancellation and auth/manual checkpoints preserve truthful results and owned-process cleanup |
| AC12 - recovery | R9, R10 | Failed recheck cannot report healed; denied rollback has no alternative same-effect execution |
| AC13 - runtime identity | R9 | Stale executable with matching installed-file hashes is detected or explicitly unassessable |
| AC14 - assurance limits | R6, R14 | Missing manual accessibility, privacy retention or RAI evidence stays visible and prevents unsupported blanket claims |
| AC15 - composition | R11, R12 | Python, Rust and TypeScript profiles render without unresolved variables, missing resources or incompatible optional-tool assumptions |
| AC16 - schema compatibility | R1, R11, R12 | New intake metadata follows versioned migration; frozen schemas and existing unrelated registry entries retain declared compatibility |
| AC17 - cost/value | R15 | Baseline and candidate loading/runtime costs are recorded for changed activation paths; no mandated extra review fanout |
| AC18 - lifecycle | R10, R13 | No qualification artifact or generated shim can claim work, start dark mode, bypass review, or self-authorize merge |
| AC19 - maintenance | R2, R14 | Already-covered candidates close as verified-no-change with evidence rather than cosmetic output |
| AC20 - upgrade | R1, R12, R14 | A source rights/dependency change triggers review; user-modified installed output is preserved and changes remain proposed |

### 8.1 Quality, compatibility and distribution

Template changes require valid frontmatter/Markdown, complete variable
resolution, real cross-references, and at least three technology-profile
renderings. Any new customization variables enter the install resolution table;
new artifacts enter selection, manifest, verification and tune drift contracts.
Do not assume editing the GSD dogfood mirror alone ships the product.

Code tooling uses the existing Go module and explicit wrapped errors, with
tests before implementation. Missing optional tools do not cause silent
success or automatic dependency installation. Persisted state is bounded,
human-readable, workspace-contained and safe for concurrent/atomic patterns
already supported by GSD.

No concrete latency, token-savings, false-negative or compliance improvement
is claimed until measured against declared fixtures. Existing review-cost
optimization and selective-regression policies remain in force.

## 9. Risks, Scope Boundaries and Outstanding Questions

### 9.1 Risks and mitigation requirements

| Risk | Required mitigation |
|---|---|
| Wrong licensing assumption, especially bundled references | T01 artifact-level evidence; block affected derivative, continue independent qualified work |
| Spec promises duplicate infrastructure | Confirm existing implementation at planning time; verified-no-change and shared delivery are valid outcomes |
| Evidence grader rewards phrasing instead of behavior | Known-pass paraphrase and known-fail contamination/counterexample fixtures; separate live/replay |
| Assurance overhead becomes universal | T04 activation/nonactivation tests and opt-in installation; no mandatory new persona fanout |
| Upstream authority/host assumptions leak into output | C36/T05, role tests, contained processes and rendered portability checks |
| Q candidates are mistaken for approved adoption | Qualification is a prerequisite; incomplete metadata/content/rights cannot pass |
| Code analyzer scope grows without bound | Initial contract uses evidence/fixtures and existing tools; new parsers need a justified, separately bounded plan |
| Overconfident compliance or recovery claims | T03/T07, manual gaps and limits, no certification or hostile-tamper guarantee |
| Prior/in-flight work diverges from this baseline | Stage performs current-source/backlog reconciliation before plan/harvest; immutable baseline is historical evidence only |

### 9.2 In scope

The 50 named source records, their qualified extraction deltas, supporting
T01-T08 contracts, template/discovery/evidence integration, and normal lifecycle
handoff. Q records include qualification work, not assumed implementation.
Maintenance records include comparison and a justified no-change outcome.

### 9.3 Out of scope

Bulk catalog imports; running or redistributing reference trees; new harness
engines, global installs, speculative domain integrations, new capability-pack
taxonomy, policy relaxation, automatic package/network use, legal opinions,
new framework certification, exhaustive audits of every upstream file, and
automatic planning/harvest/Ship execution from this document.

### 9.4 Assumptions

- The user wants a durable detailed map now and operator-controlled normal
  lifecycle processing afterward, not immediate implementation of all records.
- Core mechanisms continue to be workspace-local and technology-agnostic.
- Named GSD integration anchors describe the inspected baseline. Planning must
  refresh current source and backlog rather than treat old decisions as live
  implementation proof.
- Optional assurance criteria and actual business/service thresholds are
  consumer-supplied or researched; they are not inferred from repository names.
- Source availability can change; unavailable content blocks the affected
  candidate, not independent admitted work.

### 9.5 Resolve Before Planning

None at the product-spec level. Qualification and rights decisions are
explicit prerequisites for affected implementation units, not hidden settled
facts. A qualification-only plan may start without claiming adoption rights.

### 9.6 Deferred to Planning

- Exact schema versions, field names, legacy migration and command exposure
  for T01-T07, after implementation and backlog reconciliation.
- Existing receipt/evidence structures that can satisfy T02/T03/T07 without
  new storage; deterministic versus live semantic test split.
- Selection of actual optional browser/load/supply-chain tools, execution
  budgets and platform support. Unavailable tools remain explicit blockers.
- Whether a specialized leaf persona materially improves an existing lens;
  no new persona is required merely because the source is an agent.
- Concrete glossary/decision/evidence locations within configured docs roots;
  no new path taxonomy is assumed.
- Consumer criteria/standards versions, reproduction rights, legal/domain
  review owners and meaningful metric baselines.

## 10. Review and Handoff

**Document review:** completed a direct authoring consistency pass over all
candidate IDs, source paths/evidence tiers, Tnn references, requirement links,
proposed-versus-existing surfaces, and qualification blockers. Mechanical
checks confirmed the candidate/tooling/requirement/acceptance ID sets, local
integration paths and table structure. Pinned upstream trees confirmed the
48 non-ATV source paths; the two ATV references retain earlier survey evidence
and were not re-inspected. The existing documentation-frontmatter test and
configured Markdown lint passed. This is not a claim that plan-review,
adversarial review, upstream execution or future acceptance checks occurred.

**Handoff target:** `none` (intentionally persisted for later orchestration).
**Handoff status:** `ready_for_plan` for selecting/qualifying bounded units.
**Dark factory:** not requested or activated.

`BRAINSTORM_HANDOFF_READY`: artifact
`docs/product-specs/2026-12-04-reference-artifact-extraction-requirements.md`;
unresolved product-level blocking questions: none; unresolved per-candidate
source/rights/tool questions: explicit in Q records and admission contracts;
handoff target: `none`.

The next lifecycle owner is Stage when the operator elects to proceed. It
selects bounded Cnn scope, reconciles existing work and performs admission/
qualification before impl-plan -> hardening when triggered -> plan-review ->
harvest -> normal Ship. Neither this readiness record nor source content
authorizes a shipment claim, mutation outside a plan's scope, PR or merge.
