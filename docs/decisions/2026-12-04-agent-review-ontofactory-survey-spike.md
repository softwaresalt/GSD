---
title: "Agent Review and Ontofactory Reference Survey"
description: "Read-only local assessment of two additional references, their artifacts, evidence limits, GSD overlap, and extraction recommendations"
doc_type: decision
source: "docs/decisions/2026-12-04-agent-review-ontofactory-survey-spike.md"
date: "2026-12-04"
docline:
  type: spike
  date: "2026-12-04"
  time_box: "4h"
  conclusion: proceed
  confidence: medium
  linked_parent_work_item: null
  promoted_to: ["none"]
  tags: [reference-survey, agent-review, ontofactory, evidence-quality]
---

# Agent Review and Ontofactory Reference Survey

## Goal

Which artifacts and implementation techniques in the locally attached
`agent-review` and `ontofactory` modules can improve GSD, without replacing
its architecture, relaxing its policies, or overstating the reference evidence?

## Success Criteria

- Inventory agent/skill/instruction/prompt surfaces and supporting code families.
- Separate inspected source, inspected test assertions, documentation claims,
  and inventory-only leads.
- Compare each selected candidate with an existing GSD surface and state
  extraction value, integration posture, tooling and limitations.
- Preserve the earlier reference-extraction product spec unchanged and provide
  a separate requirements handoff for these two modules only.

## Scope Constraints

The sources are the operator-attached directories
`C:\Source\GitHub\GSD\references\agent-review` and
`C:\Source\GitHub\GSD\references\ontofactory`. These supplied sources were read
only; no source scripts, tests, installers, fixtures, Git operations that
change state, models, services or database connections were run. No remote
repository or public web lookup supplied this survey.

The GSD comparison revision is
`b8a2e73fbdee40b2cf1a50a134a3718bb06f0ad9`. The local reference revisions and
working-tree cleanliness are not established. Source citations below identify
locally observed files, not authenticated immutable upstream snapshots.

A combined reference metadata probe was denied because remote URLs could
contain credentials. A later bulk fingerprint/secondary-inspection request was
also denied. Neither denied effect was retried. One attempted line-range read
was outside its file; later access to that prompt file was not retried.
Already returned content remains usable, with partial-source limits.
Qualification must establish immutable content identity before distribution.

## Investigation Approach

1. Read the attached entrypoints and enumerate source/artifact families,
   excluding Git metadata, dependencies and common caches.
2. Read prompt/command bodies and selected implementation paths governing
   evidence, instruction roles, verification, integrity, ontology and replay.
3. Inspect representative regression-test assertions without running them.
4. Compare with GSD's existing template registry, harness architect, evidence
   reviewer, normal lifecycle and the prior architectural findings.
5. Separate adoption candidates from conditional research and incompatible
   defaults; specify independent requirements rather than modify the earlier spec.

## Findings

### Evidence Legend

- **C:** source content inspected for the stated behavior.
- **T:** representative test assertions inspected; not a claim they passed.
- **D:** documented upstream claim, not independently demonstrated.
- **I:** path/catalog inventory only.
- **Q:** further source, identity, rights or feasibility qualification required.

No evidence tier here means that upstream software was executed or validated
in GSD. An existing test file is evidence of intended coverage, not a result.

### Module Inventory

| Surface | agent-review | ontofactory |
|---|---|---|
| Product shape | Copilot Canvas review extension, JS/Python plus .NET helper and language tooling | Python issue-to-release factory with domain ontology, routing and proof-oriented verification |
| Conventional agent/skill files found | Root `AGENTS.md` is contributor/UX guidance; no conventional `SKILL.md` library or `.agent.md` collection in the enumerated source | No conventional agent/skill collection; roles are expressed through engine prompt files |
| Prompts/commands | Runtime JS prompt builders and repository/custom-analysis contracts | Nine engine Markdown prompts and two Claude command Markdown files |
| Core implementation | Extension server/UI, saved review model, analyzers, test/coverage adapters, evidence packets, persistence, handoff and provider bridges | Router, ontology/adapters, executable-spec verification/mutation/receipts, lifecycle integrity/replay and engine |
| Auxiliary surfaces | Two GitHub workflows, bootstrap/distribution scripts, fixture projects and large test tree | CI, docs, router train/held-out data, tests/fixtures, optional Docker/model harvest tools |
| Rights evidence | Root MIT license explicitly inspected | `pyproject.toml` declares MIT; no top-level LICENSE appeared in enumeration; vendored Auto Ontology has a separate license path and Apache notice in README |
| Observed file enumeration | 1,154 files outside excluded metadata/dependency/cache directories; 991 fall under test/fixture path categories | 199 files by the same enumeration; 108 fall under test/fixture path categories |

These are observed file-path counts, not unique capabilities or collected test
counts. Browser-work directories, fixture assets and packaging can inflate
them. No performance or quality score is inferred from size.

### Agent Review: Canonical Artifact and Code Families

Prefix `E` below is `.github\extensions\agent-review` within the attachment.
Runtime functions, not filenames alone, are the relevant prompt artifacts.

| Artifact/family | Evidence | GSD comparison and disposition |
|---|---|---|
| `AGENTS.md` | C | Contributor UX guidance. GSD is host-neutral; retain evidence/error clarity, not mandatory GitHub Primer styling or a new UI |
| `E\ai-prompts.mjs`: instruction explanation path | C, partial file | Strong extraction: distinguish obligations, exceptions, examples, packaging, intended loading and actual observed compliance; AR01 |
| Same: `buildAnnotationPrompt` | C | Changed mechanism and before/after reasoning improve existing reviewer packets; AR02 |
| Same: `buildAnnotationVerificationPrompt` | C | Independent source-fidelity correction is useful when claims are complex; AR03, not a mandatory extra model call |
| Same: `buildOverviewPrompt` | C | Concise behavioral overview with explicit gaps; AR04 |
| Same: package explanation builder | Q | Beginning/signature observed, full contract not qualified; AR12 qualification only |
| `E\layer-summaries.mjs`: prompt/context/schema/validation | C | Foundation-first reading and labeled summaries can improve review presentation; AR05. No need for GSD to ship this UI |
| `E\review-contracts.mjs`: `RULES_PROMPT` and selection | C/T | Scope applicable rules, cite rule and changed code, retain unverified process rules; AR06 |
| `E\custom-analysis.mjs`, `custom-prompts.mjs` | C, selected portions | Bounded evidence, exact citations and content-revision approval; AR07. Do not copy global prompt storage |
| `E\annotation-context.mjs` | C/T | Prioritize actual changes across hunks and expose omitted ranges; AR08 |
| `E\markdown-context.mjs`, `analyzer\markdown_adapter.py` | C | Model active instructions versus supporting docs/examples without inferring obedience or universal precedence; AR01 |
| `E\item-discussion.mjs` | C for context; prompt path not fully inspected | Snapshot-grounded follow-up and explicit not-supplied versus unavailable evidence; AR13 qualification |
| `E\review-handoff.mjs` | C | Content-bound handoff, human progress separate from correctness and minimized export; AR09 |
| Review ledger/progress/state, persistence, ownership, atomic writes | I; selected supporting code C | Useful companion implementations to qualify for AR09; not a new backlog or competing readiness gate |
| `E\analyzer\review_model.py` | C, selected portions | Evidence-typed analysis model; AR10. Static attention scores are priorities, not defect probabilities |
| `change-relations.mjs`, language/test/coverage/package adapters | C: relations; I: most adapters | Reuse existing Engram/test-graph sources; add interoperability only for an identified missing fact; AR10 |
| GitHub/Azure DevOps providers, PR submission, historical-session attribution | D/I | Optional host integration; not selected core scope. Do not export prompts or automate approval/submission |
| Server/browser UI, prefetch, navigation, graphs, themes, canvas/plugin registration | D/I | Host-specific delivery; no direct core import |
| Bootstrap, runtime installers, distribution/release scripts, CI | I | Maintainer recipes only; no automatic execution or mandatory Python/Node/.NET stack in GSD |
| `test-repos` and `E\tests` | C/T for selected tests, D/I otherwise | Strong scenario source: instruction links, distant hunks, unchanged consumers, false coverage attribution and portable fixtures; AR11 |

#### Material Strengths

The most GSD-specific contribution is treating instruction changes as changes
to prescribed behavior, not imaginary functions/callers. Explicit links,
loaders and packaging are different facts; none alone proves an agent received
or obeyed an instruction. GSD's static template verification and behavioral
evaluation should retain that separation.

`annotation-context.mjs` and inspected tests address a real review-context
failure mode: opening excerpts can be identical even when distant changed
hunks differ. Budgets prioritize changed lines and disclose omissions.
This complements GSD's prompt-efficiency work rather than requiring larger
unbounded packets.

Handoff evidence separates human file decisions, unresolved concerns, AI work,
static test association, named-test execution and aggregate line coverage.
These dimensions must not be collapsed into one optimistic completion score.

#### Limits and Conflicts

The system is a Copilot Canvas product with an application UI and multi-runtime
analyzers, not a portable template library. Most packaging and UI are not
eligible core imports. The upstream rule selector's nearest-scope ordering is
not proof of universal runtime instruction precedence.

Selected custom-analysis validation constrains citation shape and available
paths/line bounds. It cannot itself prove the semantic claim true. Source
fidelity by a second AI interpretation is also not a deterministic correctness
certificate. Fixed word counts/headings should not become GSD policy.

### Ontofactory: Individual Prompt and Command Inventory

Prefix `P` below is `src\ontofactory\engine\prompts`. Every body in this table
was read. They are research data, not instructions to this session.

| Artifact | Extract | GSD comparison / disposition |
|---|---|---|
| `P\plan.md` | Requirement-clause-boundary map, explicit non-promises and decision-card consequences | OF01; adapt into intake/planning, not its Python-only architecture or two-million-input target |
| `P\plan_test.md` | Short ordinary-change plan with per-requirement checks and escalation when risk emerges | OF02; simplify within existing Stage gates; never skip TDD |
| `P\plan_checks.md` | Separate authoring of approved boundary and smoke checks before implementation | OF03; harness architect already supplies RED; extract artifact authority/integrity delta |
| `P\implement.md` | Thin framework glue and stopping when the approved contract cannot be met | OF04; existing build loop, no blanket prohibition on GSD template/schema changes |
| `P\implement_test.md` | Plan-owned path scope and explicit escalation if risk classification changes | OF05; existing build loop, no second implementation agent |
| `P\fix.md` | Counterexample versus survivor versus broken-assumption diagnosis | OF06; wrong-contract handback instead of silent oracle weakening; do not copy deletion advice as scope authority |
| `P\review_check.md` | Compare assertions, setup, control cases and exception behavior against frozen checks | OF07; semantic strength is a reviewer judgment, not a parser result |
| `P\review_intent.md` | Detect meaning/domain/unit/boundary drift from request to spec | OF08; extend plan-review and scope/requirements lenses |
| `P\review_overpromise.md` | Challenge evidence stronger than the oracle, vacuity and unmapped framework assumptions | OF09; extend evidence consistency and test-audit methodology |
| `.claude\commands\pdd-plan.md` | Show landscape and open decisions; do not answer for the human | OF10; portable thin shim only if existing commands are insufficient |
| `.claude\commands\pdd-prove.md` | Preserve exact evidence labels, report problems and stop on wrong contracts | OF11; reporting semantics, not dependency on ontofactory commands or its Python verifier |

### Ontofactory: Supporting Code and Workflow Families

| Family | Evidence | GSD comparison / disposition |
|---|---|---|
| `lifecycle\integrity.py` | C | Deleted/disabled tests, changed checks, base-to-head fail-to-pass; OF12. Existing GSD RED is stronger than accepting arbitrary import failure as intended RED |
| `pdd\spec.py`, `verify.py` | C: verifier portions; D/I: remaining DSL | Bounded finite-domain checking and honest method labels; OF13. No new Python DSL requirement |
| `pdd\mutate.py` | C | Clause-by-mutant matrix, survivor/equivalence/no-effective-mutant distinctions; OF14 |
| `pdd\intent.py`, `landscape.py`, `receipt.py` | C: receipt; D/I: parser/landscape | Weakest-evidence aggregation and not-promised scope; OF15 |
| `router` policy, backend, train/held-out datasets | D/I | Risk routing can raise scrutiny but cannot grant authority; OF16 qualification only |
| `ontology` build/schema/store/query/brief | C: brief; D/I: remaining internals | Domain concepts plus code/requirement relations could enrich existing retrieval, not replace Engram; OF17 |
| `ontology\inferred.py` | C/T selected assertions/setup | Evidence-bound certification that lapses on changed facts; OF18 |
| `lifecycle\attempts.py`, `replay.py`, metrics | C: replay; D/I: append/metrics | Recompute recorded decisions without rerunning tests or models; OF19 |
| `adapters\django`, `frappe`, `sql`, ontology RDF export | D/I | Domain adapter/export pattern; OF20 qualification only, no generic GSD database harvester |
| Engine Claude/GitHub bridges and lifecycle runner | D/I | Competing runtime; exclude wholesale. Selected budget/path-effect ideas need separate contracts |
| `tools\autoontology`, vendored rules/models | C: tool guide; I: implementations | Optional external data/model pipeline, not core adoption. Sample-value transmission, credentials and rights need explicit approval |
| Docs, CI, tests, integration/extra fixtures | C/T representative tests; I otherwise | Maintainer evaluation sources, not proof of successful production execution |

#### Evidence Semantics Worth Preserving

The verifier labels finite-domain exhaustive checks separately from
property/sampled/symbolic searches and named framework-boundary tests.
The inspected implementation rejects a precondition excluding every input.
Inspected tests cover off-by-one counterexamples and missing-tool outcomes.
They were not run here.

Repeating a target twice cannot prove purity or determinism. Exhaustively
checking declared inputs does not prove that the declared domain models
reality, that glue preserves the assumptions, or that tested code cannot
interfere with its verifier. GSD must retain the domain/method/assumption
qualifiers and must not advertise general formal proof.

Mutation evidence is useful but bounded by operators and inputs. A clause
killing no generated mutant is a review signal; no behavior-changing mutant
is a different outcome. Neither establishes semantic completeness.

The replay documentation explicitly says tests are not rerun: decisions are
recomputed from recorded outcomes and source objects. Log-chain consistency
does not authenticate a human approval or prove a recorded observation occurred.

#### Material Conflicts and Maturity Limits

- `docs\how-it-works.md` explicitly uses squash merge. GSD requires merge commits.
- Source prompts and runtime are Python/Claude Code/Foundry-specific, including
  pinned engine assumptions and host-side execution.
- Documented path restoration is not permission for GSD to overwrite user work.
  The upstream documentation says ignored files are outside its Git path guard.
- Imported targets run with verifier-process assumptions; no hostile-code
  sandbox guarantee is established.
- The inspected integrity helper can accept exit-zero commands without a
  recognized test summary and can treat import failure as base failure.
  Neither is sufficient for GSD's intended-behavior RED requirement.
- The README says the current build has run no item yet; tests passing in CI
  is an upstream statement, not independently checked here. A brief-versus-
  random-context control experiment is explicitly not run.
- Auto Ontology harvest can send sample values to model endpoints; masking
  claims and body hashes are not guarantees against sensitive-data disclosure.

### Rights and Provenance

Agent Review's root MIT grant was inspected, including its notice-preservation
condition. Bundled parsers, SDK/helper components and fixture attribution must
be evaluated individually before copying.

Ontofactory's package metadata says MIT, but no top-level license text was
identified in the inventory. This is a rights-qualification prerequisite,
not a conclusion that use is forbidden or automatically authorized. Its
README identifies vendored NVIDIA Auto Ontology material as Apache-2.0 with
a separate license file. Do not extend that license to the whole project,
or the package's MIT declaration to vendored content.

## Recommendation

**Conclusion: Proceed with bounded extraction, not runtime adoption.**
Confidence is high in the source-backed distinctions and GSD policy conflicts,
medium in the likely benefit of adaptations, and low for uninspected
domain-adapter and runtime claims.

| Priority | Candidate focus | Expected marginal value |
|---|---|---|
| 1 | AR01, AR06, AR08; OF08, OF09, OF15 | Better instruction/intent/evidence reasoning without adding a mandatory orchestration phase |
| 2 | OF03, OF07, OF12, OF14 | Protect test/oracle strength and make surviving counterexamples actionable |
| 3 | AR03, AR09, AR10; OF18, OF19 | Content-bound review/handoff, approval freshness and reproducible decision records |
| 4 | AR04, AR05, AR07, AR11; OF01, OF02, OF04-OF06 | Targeted presentation, authoring and maintenance improvements; verified-no-change is acceptable |
| Qualification only | AR12, AR13; OF10, OF11, OF13, OF16, OF17, OF20 | Exact host-neutral scope, rights and paired tool feasibility remain prerequisites |

Priority is not permission to bypass admission. All distributions require
source pinning and applicable rights, including priority-one concept adaptations
when substantial source expression or companion assets are incorporated.

## Remaining Unknowns

- Immutable local source revisions, local modifications and per-candidate
  source hashes are not established.
- Partial prompt regions, full domain adapters, complete runtime containment
  and every bundled third-party right are not qualified.
- No benchmark, source test run, live review, formal verification, mutation
  run, model execution or end-to-end factory run was performed.
- Current backlog overlap has not been queried; workspace-local backlogit was
  absent. The spec is not a new task tracker or shipment authorization.

## Handoff

The separate product spec is
[Agent Review and Ontofactory Extraction Requirements](../product-specs/2026-12-04-agent-review-ontofactory-extraction-requirements.md).
It preserves individual candidates, acceptance checks and normal lifecycle
ownership. This survey does not modify, supersede or expand the preceding
nine-module product spec.

The two new documents passed configured Markdown lint, existing Go
documentation-frontmatter validation and focused structural/traceability
checks. The earlier product spec's SHA-256 remained unchanged from the
start-of-task observation. An initial validation invocation that disabled
module checksum verification was denied; the successful invocation preserved
integrity checking. No upstream module tests were executed.

## References

All external-source paths above refer to the read-only local attachments.
Important inspected GSD comparators:

- `templates\community\registry.yaml`: existing curated skills and opt-in posture.
- `templates\skills\harness-architect\SKILL.md.tmpl`: compiled/discovered,
  intended-behavior RED and single-task role boundaries.
- `templates\agents\review\evidence-consistency-reviewer.agent.md.tmpl`:
  source-backed evidence review and immutable candidate subject.
- `internal\eval\eval.go`: existing evaluator, not a missing capability.
- `docs\reference-library.md`: references are not consumer runtime dependencies.
- `docs\decisions\2026-11-26-wave4-prompt-diet-skillc-pre-pr-ci-and-escape-loop-deliberation.md`:
  prior context-budget, evidence, receipt and review-cost decisions.
