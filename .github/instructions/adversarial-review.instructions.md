---
description: "Adversarial-review workflow rules for multi-model dispatch, alternate model provider routing, post-remediation re-review, consensus-weighted findings, and remediation queue assembly"
applyTo: '**'
---

# Adversarial Review Instructions

These rules are part of the core harness and apply whenever multi-model review
escalation is in play. They provide multi-model parallel review for higher
review confidence on security-sensitive, compliance-critical, or large-scale
code changes. It also supports a first-class Anchor Reviewer route and alternate model providers
(e.g., Gemini) so reviewer diversity is not limited to the standard tier routing set.

## When to Escalate

Escalate from standard code review to adversarial review when:

* the standard review skill surfaces 3 or more P0/P1 findings
* the workspace is security-sensitive and the diff touches auth, crypto,
  data processing, or PII handling
* the operator explicitly requests multi-model validation

## Multi-Model Dispatch Protocol

The adversarial-review caller prepares the committed candidate with
`gsd review prepare-packet`, consumes its dynamic `required_roster.json`, and
dispatches every selected independent reviewer in one parallel fan-out wave
across different model routes:

* Cycle-1 code/Tier-A review requires at least 3 distinct model routes;
  caller-proven pure Tier-B docs-only review and proof-backed Cycle `2+`
  delta review may use 2
* There is no fixed five-reviewer cap; dispatch every persona in the packet-derived selected roster.
  Model-route reuse is valid, but persona
  truncation, replacement, or partial aggregation is not
* use the packet's lean Core Triad — Correctness, Security, and frontier
  `rubber-duck` inheriting maintainability — plus installed language and
  evidence-triggered personas; do not restore a separate maintenance persona
* prefer cross-model diversity: Tier 1, Tier 2, and Tier 3 reviewers
* each reviewer operates independently and does not see other reviewers'
  findings until consensus assembly
* missing or partial fan-out blocks aggregation; never silently substitute an
  inline pass or drop a selected persona

Each caller-bound reviewer result MUST pass
`gsd review validate-verdict` before aggregation. Persist the validated
shipment cycle with `gsd review record-cycle`. For C1-in-scope P0/P1 findings,
run `gsd review plan-fixes`; that boundary, not reviewer prose, authorizes the
Fix-DAG.

## Anchor Reviewer Support

When `openai` and `gpt-6.2-sol` are configured,
launch an **Anchor Reviewer** as a separately identified reviewer slot before
standard Tier 1/2/3 assignment. Pass `high` to the
anchor reviewer when it is non-empty; an empty value means use the model default.
The anchor route is configuration-driven. Generated artifacts resolve provider,
family, and effort from the workspace's `model_routing.anchor_review`; no
unconfigured fallback route is presented as a hard-coded runtime default.

The adversarial-review agent returns findings and `escape_checks`; the caller owns persistence, receipt writes, and work-item mutation.

If the anchor route is unavailable, record `TOOL_DEGRADED: anchor-review-model`
with a declared fallback and continue only when the remaining reviewer pool still
meets the minimum reviewer count and consensus rules. Never silently drop the
Anchor Reviewer from the report.

## Alternate Model Provider Support

When `none` and `none` are configured,
one reviewer slot (Reviewer-B, the Tier 2 slot by default) is reassigned to
the alternate provider and family. This allows a Gemini model, a different
Anthropic family, or any registered provider to participate in the reviewer
pool without requiring additional reviewer count. When either value resolves to
an empty string or `"none"`, alternate-provider routing is inactive and
Reviewer-B uses the standard Tier 2 model.

**Escalation path**: If the standard tier routing set produces repeated
disagreements (no consensus after 3 invocations on the same change), consider
enabling the alternate provider to break the deadlock with a genuinely
different perspective.

**Provider failure handling**: If the alternate provider is unreachable or
returns an error, fall back to the Tier 2 standard model for that reviewer
slot. Log the fallback. Do not halt the review.

## Post-Remediation Re-Review

After fixes from the validated remediation plan are applied, prepare a new
committed candidate packet and re-dispatch the selected delta roster to verify
no new issues were introduced. This prevents a targeted fix from inadvertently
breaking a related invariant.

Ship executes `fix_dag.json` in the one active worktree with no more than three
file-disjoint edit-only workers per wave. Each worker edits only its complete
node `owned_paths` and MUST NOT run Git or backlog tools, mutate `.gsd/**` or
`.backlogit/**`, stage, commit, or push. For these workers, edit-only means read and edit owned paths only:
no shell, process execution, test, build, lint,
Git, backlog, staging, commit, or push. Before dispatch, Ship records
an attributable pre-wave tracked-and-untracked snapshot bound to worker
identities, node IDs, and complete `owned_paths`: capture tracked status and
content hashes, and enumerate untracked paths with
`git ls-files --others --exclude-standard`, then hash each enumerated
untracked file. On normal or failed completion, Ship must cancel, drain, and join every worker.
Only after all workers are terminal does Ship run `git diff --name-only` plus the untracked-set comparison
against the snapshot and wave-owned union, then perform consolidated
verification, the preserved `Post-Fix Delta Check`, and one commit. The
Post-Fix Delta Check does not consume a re-review cycle.

### Review-Fix Remediation Handoff (`MaxReviewFixCycles = 2`)

When Cycle 2 leaves unresolved C1-in-scope P0/P1 findings, emit `REMEDIATION_INTERVIEW_REQUIRED` and halt before Fix 3. Use the typed handoff `type: review_fix_remediation`, `threshold_kind: review_fix_cycles`, `threshold_count: 2`, `mode: remediation`, `handoff: inline`. The invoking controller is the Orchestrator when present; a standalone Ship session may perform the same strictly bounded inline handoff directly under the P-010 read-only carve-out.

Before the handoff, the controller compiles the P-013.6 payload and resolves `gsd routing resolve --workspace . --site ship --kind escalation --json`; the resolved `ship.escalation` route grounds `gsd-interview-me (mode: remediation)` and never supplies mutation authority. The skill is strictly read-only: it performs zero file, Git, backlog, checkpoint, receipt, or extension-grant writes. It cannot authorize `brainstorm`, `deliberate`, `plan`, or `spec` handoffs. `ESCALATION_DEGRADED` falls back to an operator halt rather than an ungrounded continuation.

The controller exclusively owns guarded Checkpoint V1 persistence, including dark-mode phase `review-cycle-2-remediation-interview`, and writes to the canonical `.gsd/runtime/receipts/review/{shipment_id}-extension-grant.json` only after an explicit bounded grant. Every finding must crystallize to exactly one P-021 C4 disposition: `FIX_IN_SCOPE`, `DEFER_C2`, `ACCEPT_RESIDUAL`, or `GRANT_EXTENSION`. An extension is `+1` by default and `+2` maximum; it enumerates only `FIX_IN_SCOPE` IDs and never expands `owned_paths` or the active File Budget.

Pure C1-failing out-of-scope residuals take the normal P-021 C2/C3/C5 capture path without a remediation interview. In P-017 dark mode, remediation never auto-assumes an answer or Cycle 3 authority: persist the pre-grounded `Q1..Q4` checkpoint, emit `DARK_MODE_HALTED`, clear `DARK_MODE_ACTIVE`, and wait for operator disposition. The preserved `Post-Fix Delta Check` remains non-consuming and does not advance or exhaust this cycle budget.

**Recursion rules**:

* Maximum 2 re-review cycles per invocation.
* Re-review scope is limited to files modified by the fix wave only —
  not the full original scope.
* If `MaxReviewFixCycles = 2` is reached with C1-in-scope findings, use the typed remediation handoff above; no third fix is applied automatically. C1-failing residuals are recorded as `post_remediation_residual` and follow P-021 C2/C3/C5.
* The recursion cap is a hard limit. The agent MUST NOT recurse more than
  twice, regardless of the number or severity of residual findings.
* `post_remediation_review: false` disables the re-review phase entirely for
  callers that manage their own fix-verify loop.

**Cap reached with residual findings**: When 2 cycles complete, unresolved C1-in-scope findings enter the controller-owned remediation handoff; only C1-failing residuals are recorded as follow-up backlog items with `post_remediation_residual: true`.

## Consensus Assembly

After all reviewers return findings:

* **HIGH confidence / Consensus section** — finding identified by all reviewers.
  Treat identically to a standard review P0/P1 finding: blocks the gate.
* **MEDIUM confidence / Majority section** — finding identified by a strict
  majority of reviewers (`agreement_count > reviewers / 2`). Requires explicit
  acknowledgment (fix or defer with rationale).
* **MEDIUM confidence / Plurality section** — finding identified by more than one
  reviewer but not by a strict majority, such as 2 of 4 reviewers. Requires
  explicit acknowledgment and uses the same action-class rules as other MEDIUM
  findings.
* **LOW confidence / Unique section** — finding identified by a single reviewer
  only. Preserved as an advisory observation.

## Remediation Queue

Assemble findings into a structured remediation queue ordered by
`confidence × severity`:

* each entry includes: finding summary, affected file/line, report section,
  confidence tier, severity (P0–P3), and action class (safe_auto / gated_auto /
  manual / advisory)
* HIGH-confidence P0/P1 entries are ready for direct backlog creation
* remediation entries carry enough context to be actionable without
  re-reading the full diff

## Integration with Standard Review

Adversarial review does not replace standard review — it supplements it
when escalation criteria are met. The ship agent should:

* run standard review first
* escalate to adversarial review when the threshold is reached
* merge adversarial findings into the standard review report

Generated by gsd | Template: adversarial-review.instructions.md.tmpl
