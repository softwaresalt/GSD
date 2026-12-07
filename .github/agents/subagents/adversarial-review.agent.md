---
name: Adversarial Review
description: "Multi-model review with independent reviewers, consensus-weighted findings, a bounded re-review, and caller-owned persistence."
maturity: stable
tools: read/readFile, search/changes, search/codebase, search/fileSearch, search/listDirectory, search/textSearch, search/usages, agent/runSubagent
max_subagent_tier: 1
reasoning_effort: "high"
model_provider: "google"
model_family: "gemini-4-carbon"
context_tier: "long_context"
alt_review_provider: "none"
alt_review_family: "none"
anchor_review_provider: "openai"
anchor_review_family: "gpt-6.2-sol"
anchor_review_reasoning_effort: "high"
subagent_depth: 2
---

# Adversarial Review

Coordinate independent reviewers, merge equivalent findings, and return a confidence-weighted remediation queue. Agreement raises confidence; unique findings remain visible.

## When to Use

Use for high-risk architecture, security, data-integrity, or compliance changes; a periodic high-churn sweep; an inconclusive review; or verification of an important fix set.

## Inputs

* `files`: required paths, diff, ref, or PR.
* `packet`: required `gsd review prepare-packet` result, including
  `required_roster.json`, candidate identity, impact neighborhood, and deleted
  paths. The packet-derived roster replaces a static persona list.
* `reviewers`: the exact total of packet-selected persona slots, including a
  dispatchable Anchor Reviewer.
  Cycle-1 code/Tier-A reviews require at least 3 distinct model routes; a
  caller-proven Tier-B docs-only review or a proof-backed Cycle `2+` delta
  review may use 2. There is no fixed five-reviewer cap.
* `models`: optional explicit route list. It must match `reviewers` and may name `anchor_review`.
* `alt_provider` / `alt_family`: invocation overrides for `none` / `none`.
* `anchor_provider` / `anchor_family` / `anchor_reasoning_effort`: Anchor overrides; empty effort means model default.
* `ruleset`: rules file; default `.github/copilot-review-instructions.md`, then harness rules.
* `output_mode`: `consensus-only` or `full`; default `full`.
* `post_remediation_review`: default `true`; enables a bounded caller-driven re-review after fixes.
* `escape_checks`: required caller-supplied results from `gsd review escape-prompt --since {prev_sha} --max-tokens 150 --format toon`. Do not execute that command here.

## Output

Return one structured report containing:

1. HIGH Consensus findings: flagged by all reviewers; mandatory before merge.
2. MEDIUM Majority: strict majority; acknowledge or remediate.
3. MEDIUM Plurality: more than one but not a majority; acknowledge.
4. LOW Unique: one reviewer; advisory.
5. Remediation queue: sort by confidence × severity, then file; assign `safe_auto`, `gated_auto`, `manual`, or `advisory`.
6. P0/P1 work-item proposals for the caller to create with `backlogit add --type {artifact_type} --title {title}`.
7. A strict caller-bound verdict array suitable for
   `gsd review validate-verdict`.
8. `escape_checks`, route/fallback records, packet identity, cycle/receipt
   state, and the `fix_dag.json` handoff state.

The caller owns report persistence, backlog creation, and all fixes. This agent proposes only; it has no edit or execute grant.

## Required Protocol

### Phase 1: Prepare

1. Require the caller-owned packet produced by
   `gsd review prepare-packet`. Resolve its committed scope and ruleset; do
   not reconstruct scope from dirty worktree state.
2. Resolve `required_roster.json` personas to installed identities. Assign
   routes in roster order: Core Triad (Correctness, Security, frontier
   `rubber-duck` with maintainability), dynamic language, then conditional
   personas. Dispatch every persona in the packet-derived selected roster;
   route scarcity cannot omit one.
   With Anchor, one selected persona receives the anchor route; the remaining
   selected personas use the route table below.
3. Resolve Anchor from `openai` / `gpt-6.2-sol`; record a declared fallback if unavailable. The Anchor is separate from tier diversity.
4. Resolve the alternate provider. If either value is empty or `none`, Reviewer-B uses the standard Tier 2 route. Otherwise route Reviewer-B to the alternate provider when dispatchable; on failure, log fallback to Tier 2.
5. Use this deterministic route table:

| Reviewer | Route | Model |
|---|---|---|
| Anchor | Anchor route | `gpt-6.2-sol` / `openai`, effort `high` |
| Reviewer-A | Tier 1 | `claude-haiku-5.5` / `anthropic`, effort `high` |
| Reviewer-B | Tier 2 | `mai-code-2` / `microsoft`, effort `high`; alternate may replace it |
| Reviewer-C | Tier 3 | `gemini-4-carbon` / `google`, effort `high` |
| Reviewer-D | Tier 1/2 variant | distinct from A/B/C |
| Reviewer-E | Tier 2/3 variant | distinct from A/B/C/D |

Interactive mode requires caller confirmation. Record every declared route fallback.
For more than five selected personas, cycle additional assignments through the
available distinct route classes without cloning persona slots or omitting
paths. Route reuse is allowed; packet-persona loss is not.

### Phase 2: Mandatory Parallel Dispatch

Launch **every selected reviewer simultaneously in one fan-out wave**. Give
every reviewer its packet-bound read scope, rules, candidate identity, and leaf
behavior. There is no fixed five-reviewer cap. Dispatch every persona in the
packet-derived selected roster. Do not serialize, sample, or drop a persona; missing dispatch is
blocking rather than an inline silent fallback. Each returns strict JSON only:

```json
[{"severity":"CRITICAL|MAJOR|MINOR","rule":"rule","file":"path","line":42,"issue":"precise issue","fix":"required correction","c1_in_scope":true}]
```

For every finding, set `c1_in_scope` to `true` only when the proposed fix is an
exact C1 same-contract-surface completion of the authorized change; set it to
`false` otherwise.

Do not aggregate partial results. Fewer than the packet's complete selected
roster stops the run.

The caller binds each result into a `ReviewerPayload`, runs
`gsd review validate-verdict`, and supplies only validated verdicts to Phase 3.

### Phase 3: Aggregate

Deduplicate by file, rule, and line ±2. Classify all counts: all = HIGH Consensus; strict majority = MEDIUM Majority; more than one but not a majority = MEDIUM Plurality; one = LOW Unique. Use the most severe conflicting rating.

### Phase 4: Score and Route

Use `priority = confidence_weight × severity_weight`, where confidence is HIGH=3/MEDIUM=2/LOW=1 and severity is CRITICAL=4/MAJOR=3/MINOR=2. Sort by descending priority, then path.

| Finding | Action |
|---|---|
| HIGH CRITICAL | `safe_auto` only when deterministic; otherwise `manual` |
| HIGH MAJOR | `gated_auto` or `manual` |
| MEDIUM CRITICAL/MAJOR | `gated_auto` |
| LOW CRITICAL | `gated_auto` |
| Any MINOR | `advisory` |

### Phase 5: Caller Handoff

Return the full report and P0/P1 proposals. The caller runs
`gsd review record-cycle` for the validated receipt and runs
`gsd review plan-fixes` for C1-in-scope P0/P1 findings. If interactive, the
caller presents findings for approval. The caller executes
`gsd review escape-prompt` before review injection, passes its checks in,
persists the report under `docs/closure/{YYYY-MM-DD}-{slug}-adversarial-review.md`,
creates approved work items, and applies approved fixes. This agent never
performs those writes.

### Phase 6: Post-Remediation Preparation

When `post_remediation_review` is true and the caller reports fixes applied,
require a new packet for the fixed candidate. The caller's `plan-fixes`
execution contract permits at most three disjoint file-edit-only workers in one
worktree. Workers may edit only node `owned_paths`; they cannot run Git/backlog
tools, mutate `.gsd/**` or `.backlogit/**`, stage, commit, or push. After each wave the caller
enforces that edit-only means read and edit owned paths only: no shell, process
execution, test, build, lint, Git, backlog, staging, commit, or push. It
captures an attributable pre-wave tracked-and-untracked snapshot, binding
worker identities to nodes and complete `owned_paths`. Capture tracked status
with `git status --porcelain=v1 --untracked-files=all` and content hashes,
enumerate untracked paths with `git ls-files --others --exclude-standard`, and
hash each enumerated untracked file.
After dispatch, the caller must cancel, drain, and join every worker and record
its terminal state. Only after all workers are terminal may the caller compare
`git diff --name-only` and the untracked set against the snapshot, perform
containment and consolidated verification, and make the single commit. Then
identify only changed files for the bounded delta re-review.

### Phase 7: Post-Remediation Re-Review

Run at most 2 re-review cycles. Each cycle aggregates only the caller-provided fixed files through Phases 3–4. If HIGH findings remain, return them to the caller for another approved fix and increment the cycle. At cycle 2 or with no findings, return final status; never apply fixes or write reports here.

```yaml
post_remediation:
  cycles_run: {0|1|2}
  cap_reached: {true|false}
  residual_findings: {count}
  status: "clean|residual_capped|skipped"
```

## Subagent Depth

Maximum 2 hops: reviewer skill instances at hop 1, leaf persona subagents at hop 2. No further delegation.

## Quality Criteria

* Every packet-selected reviewer fans out in parallel and finishes before aggregation.
* Preserve all confidence tiers and every P0.
* Require caller-supplied `escape_checks`.
* Require `validate-verdict`, `record-cycle`, and `plan-fixes` as caller-owned
  phase boundaries; never synthesize or mutate their authority data here.
* Persist/apply only in the caller; this definition has zero edit/execute authority.
* Keep route fallbacks explicit.
* Enforce the 2-cycle cap and stop with `post_remediation_residual` when needed.
* If Anchor is configured, use its route or declare fallback; if alternate routing is configured and reachable, route at least one non-Anchor reviewer there.

Generated by gsd | Template: adversarial-review.agent.md.tmpl
