---
name: review
description: "Structured code review using tiered persona subagents, confidence-gated findings, and a merge/dedup pipeline. Use when reviewing code changes before creating a PR, as a build gate, or for standalone review."
argument-hint: "[mode:autofix|mode:report-only] [branch name or file paths]"
---

# Code Review

Reviews code changes using a packet-derived dynamic reviewer roster. Required
persona subagents must fan out in parallel, return strict verdicts, and be
validated before findings are merged into a unified report.

Follow
`.github/instructions/strict-safety.instructions.md`: for high-risk diffs, call
out the `ProposedAction`, `ActionRisk`, approval, and rollback gaps that should
be visible before merge or deployment.

## Subagent Depth Constraint

This skill spawns reviewer subagents. Those subagents are leaf executors and MUST NOT spawn their own subagents. Maximum depth: review skill → persona subagent (1 hop).

## Mode Detection

Check arguments for `mode:autofix` or `mode:report-only`. Strip the mode token before interpreting remaining arguments.

| Mode | When | Behavior |
|---|---|---|
| **Interactive** (default) | No mode token | Review, present findings, ask for decisions |
| **Autofix** | `mode:autofix` | No user interaction. Apply `safe_auto` fixes only, write artifact, emit residual work |
| **Report-only** | `mode:report-only` | Read-only. Report findings plus a readiness verdict, with no edits or follow-up item creation |

### Autofix mode rules

- Skip all user questions
- Apply only `safe_auto` findings
- Leave `gated_auto`, `manual`, and `advisory` findings unresolved
- Write a review artifact to `docs/closure/`
- Create backlog follow-up items for unresolved actionable findings
- Record a readiness outcome: `READY`, `READY_WITH_FOLLOWUPS`, or `BLOCKED`
- Never commit, push, or create a PR

### Report-only mode rules

- Skip all user questions
- Never edit files
- Return structured findings plus a readiness outcome to caller
- Do not write a review artifact
- Do not create backlog follow-up items
- A report-only review MUST NOT invoke `gsd review record-cycle`, write any
  record-cycle input, or persist a review-cycle receipt
- Safe for the ship agent to invoke during the build loop

### Stage-run analysis posture (report-only)

When Stage invokes this skill in `mode: report-only` for planning or learning input (for example,
an adversarial analysis of a merged or in-flight PR), report-only MAY write a durable review
artifact under `docs/reviews/` and MAY capture P-021 findings to the stash as capture-only entries.
Every other report-only guarantee is retained: no edits to the reviewed files, no PR mutation, no
thread reply or resolve, and no commit or push. The ship agent's report-only invocation keeps the
default posture above (no artifact, no follow-up items).

## Severity Scale

| Level | Meaning | Build gate action |
|---|---|---|
| **P0** | Critical breakage, exploitable vulnerability, data corruption | Block commit |
| **P1** | High-impact defect in normal usage, breaking contract | Block commit |
| **P2** | Moderate issue (edge case, perf, maintainability) | Record as backlog follow-up item |
| **P3** | Low-impact, minor improvement | User's discretion |

## Action Routing

| Class | Default owner | Meaning |
|---|---|---|
| `safe_auto` | Review skill (autofix mode) | Deterministic local fix |
| `gated_auto` | operator approval | Fix exists but changes behavior/contracts |
| `manual` | Backlog follow-up item | Actionable work requiring human judgment |
| `advisory` | Informational | Learnings, rollout notes, residual risk |

Routing rules:

- Choose the more conservative route on disagreement between personas
- Only `safe_auto` findings enter the autofix queue
- `requires_verification: true` means a fix needs tests or re-review

## Readiness Outcome Contract

Every review run must produce one of these outcomes for the reviewed HEAD:

| Outcome | Meaning | Ship / PR action |
|---|---|---|
| `READY` | Tier A has no unresolved P0/P1 findings; no Tier B finding remains blocking under the bounded precedence rule; no follow-up is required | PR may be prepared |
| `READY_WITH_FOLLOWUPS` | Tier A P0/P1 is clear and only P2/P3 findings—including capped Tier B P1 findings—require explicit item IDs or residual-risk notes | PR may be prepared only with follow-up handling recorded |
| `BLOCKED` | An unresolved Tier A P0/P1 remains, behavioral gates are not verified, or an uncapped Tier B P1 remains | Do not create or present a PR |

The readiness summary must include:

* reviewed HEAD SHA or equivalent diff identity
* counts for P0, P1, P2, and P3 findings
* follow-up item IDs or residual-risk notes when outcome is `READY_WITH_FOLLOWUPS`
* whether runtime verification follow-up is required

### Two-Tier Gate Precedence (`P-014.1`)

Apply `ReviewTierBehavioral` (**Tier A**) first as the strict fail-closed
default. Tier A covers TDD/BDD RED-to-GREEN evidence, compile/runtime and
behavioral contract correctness, security/containment, `RC-1` / `RC-4` /
`RC-11` evidence-integrity failures, all P0 findings, `gated_auto` findings,
policy/schema/template/CLI contract changes, and these control-plane/data
surfaces:

* `.backlogit/stash.jsonl`
* `.backlogit/archive/stash.jsonl`
* `.backlogit/checkpoints/**`
* `.backlogit/archive/checkpoints/**`
* `.backlogit/reconcile/**`
* `docs/closure/evidence/*.json`
* `.github/**`, `templates/**`, `schemas/**`, `.gsd/**`, `scripts/**`,
  `.githooks/**`, `cmd/**`, `internal/**`
* `ART-01`, `ART-02`, `PAR-01`, `DOC-01`, and gate-read frontmatter keys
  `closure_status`, `compaction_status`, `verdict`, `p0_open`, `p1_open`,
  `schema_version`, `status`, `dependencies`, `items`

An unverified behavioral gate or unresolved Tier A P0/P1 short-circuits every
lower tier (`SuppressTierBLoops: true`). `ReviewTierSemantic` (**Tier B**) is
allowed only for pure, non-P0 prose findings on PR bodies, `README.md`,
`CHANGELOG.md`, `docs/**`, or `.backlogit/**` that passed
all Tier A exclusions. Bind the `MaxSemanticProsePasses = 1` cap to
`SubjectID`: on a later subject-bound pass, pure Tier B P1 findings are
reclassified to effective P2 (`OpenP0Count == 0`, `OpenP1Count == 0`) and
require concrete follow-up item IDs or residual-risk notes for
`READY_WITH_FOLLOWUPS`. Remaining Tier A or Tier B P2/P3 findings also require
the same disclosure; only the P1 reclassification is limited to Tier B.
Missing disclosure fails closed.

### Local Review Readiness and Dark Mode

This readiness outcome is the local review record consumed by Ship and
pr-lifecycle before PR presentation. When `DARK_MODE_ACTIVE` is present under
P-017, this local review record is the authoritative merge-readiness signal:

* unresolved Tier A P0/P1 findings or an uncapped Tier B P1 produce `BLOCKED`
* `READY_WITH_FOLLOWUPS` must include concrete follow-up item IDs or explicit
  residual-risk notes
* hosted Copilot/GitHub review cannot replace this local review record
* advisory shadow-review comments are follow-ups by default unless the operator
  or policy explicitly elevates them to blocking status
* the reviewed HEAD SHA or equivalent diff identity must be current when the PR
  readiness block is written

## Reviewer Personas

Run this review **once at the end of a full Ship cycle** over the complete
shipment diff (`End-of-Ship Adversarial Review`). Individual tasks use a fast
`rubber-duck` micro-review.

The caller derives `required_roster.json` from `gsd review prepare-packet`;
never retain a static ten-persona list. The lean roster is:

### Core Triad (non-docs reviews)

| Persona Subagent | Focus |
|---|---|
| **Correctness Reviewer** | Logic errors, edge cases, state, invariants, and behavioral correctness |
| **Security Reviewer** | Exploitable security defects; skipped only after committed-tree Tier-A/Tier-B classification proves the candidate is pure non-control-plane prose |
| **Frontier `rubber-duck`** (`rubber-duck.agent.md`) | Independent Tier 3 second opinion, including the maintainability, coupling, and premature-abstraction review formerly assigned to a separate maintenance persona |

### Dynamic extensions

Add the **Go Reviewer** for every extension present in the
committed diff when that reviewer is installed. Add conditional personas only
when the packet's evidence triggers their domain.

Use a different model from the caller when available to force genuine diversity of critique. Cross-model is preferred but not blocking. For high-risk template, policy, review-surface, or schema/skill diffs, one eligible conditional persona may use the `model_routing.anchor_review` anchor reviewer route when model-specific dispatch is available. If unavailable, record declared degradation and apply the same rubric with the caller's model rather than skipping the persona.

### Conditional (based on changed files)

| Persona Subagent | Select when diff touches | Suggested Model |
|---|---|---|
| **Architecture Strategist** | Module boundaries, new abstractions, dependency changes | Different from caller |
| **Concurrency Reviewer** | Concurrent/async patterns | Different from caller |
| **Scope Boundary Auditor** | Changes spanning multiple domains or exceeding expected scope | Different from caller |
| **Agent-Native Parity Reviewer** | MCP SDKs, tool handlers, agent-exposed actions, or user/agent parity-critical flows | Different from caller |
| **Security Reviewer** | Auth middleware, public endpoints, input handling, permission checks, secret management | Different from caller |
| **Template Integrity Reviewer** | `.tmpl` files, Markdown workflow assets, generated artifact references, or policy/instruction surfaces | Different from caller |
| **Schema-CLI-Docs Coupling Reviewer** | Cross-domain diffs spanning schemas, CLI verification logic, install/tune skills, and operator docs | Different from caller |
| **Evidence Consistency Reviewer** | `docs/closure/**`, `docs/memory/**`, `.backlogit/**`, `docs/reviews/**`, or any file whose frontmatter carries a key read by the workspace's own gates (`closure_status`, `compaction_status`, `conditions[].satisfied`); also required when Step 1.5 retrieves a matching class trigger; the shipment-level audit obligation is unconditional (every shipment, fast-path with a recorded no-documentation-surface outcome, per `.github/instructions/shipment-documentation-audit.instructions.md`) | Different from caller |

**Docs-only override:** a candidate proven by caller-authoritative committed-tree
classification to be pure Tier-B prose uses exactly **Evidence Consistency
Reviewer + frontier `rubber-duck`**. This override cannot be selected from
untrusted packet JSON and never applies to Tier-A control-plane or evidence
paths.

Every selected persona must resolve to an installed
`.github/agents/subagents/*.agent.md` before dispatch. A missing selected
identity is `TOOL_UNAVAILABLE`, not a reason to silently prune the roster.
There is no fixed five-reviewer cap; dispatch every persona in the packet-derived selected roster.
Run them in one wave, with the complete selected count
preserved through validation and aggregation.

## Workflow

### Step 1: Determine Review Scope

1. Identify changed files from git diff, explicit file list, or caller-provided scope
2. Categorize each file by type and domain
3. Identify which instruction files apply (via `applyTo` patterns)

After determining the complete review file scope, the caller runs:

```text
gsd review prepare-packet --base main --head <candidate>
  --review-pass <1-based-pass> --last-reviewed-head <prior-head-when-pass-2-plus>
  --shipment <shipment-id> --subject <subject-id> --workspace . --format toon
gsd review escape-prompt --files <complete-comma-separated-review-file-scope>
  --max-tokens 150 --format toon
```

Bind the packet's committed-tree identity, impact neighborhood, dynamic roster,
deleted paths, and `escape_checks`. Cycle `2+` is admitted only by
caller-authenticated Cycle-1 proof; never derive that proof from reviewer JSON.
If and only if that filtered selection fails with
`no escape checks fit 150-token budget`, retry once without `--files` and carry
the unfiltered checks. Keep every other failure blocking. The review skill
consumes the checks and never executes this command itself.

### Step 1.5: Review-Pattern Retrieval

Runs between Step 1 and Step 2 so its output can influence persona routing. Hosted-review findings
are predictable, so retrieve the known classes before routing instead of rediscovering them one
hosted round at a time.

1. Derive a class query from the changed-file categories identified in Step 1 (for example closure
   or memory evidence, backlog data, review histories, gate-read frontmatter, skill or instruction text).
2. Search `docs/compound/` by `problem_type`, `category`, `root_cause`, and `tags`, prioritising
   `docs/compound/2026-09-07-copilot-review-finding-pattern-taxonomy.md` (the 12 root-cause classes
   RC-1 to RC-12 and the 10-point evidence-consistency checklist).
3. Emit `PATTERN_RETRIEVAL_OK {n} classes` when one or more classes match, or
   `PATTERN_RETRIEVAL_EMPTY` when none match. Empty is non-blocking.
4. When a retrieved class trigger matches the diff, mark the **Evidence Consistency Reviewer** as
   required for Step 2.
5. Degraded mode: when search tooling is unavailable, log
   `TOOL_DEGRADED: pattern-retrieval — falling back to reading the taxonomy file directly` and read
   the taxonomy file. Never silently skip this step.
6. Taxonomy absent: when the taxonomy file is not present in this workspace's compound library, emit
   `PATTERN_RETRIEVAL_EMPTY` noting `taxonomy unavailable`, still route the Evidence Consistency Reviewer under the
   universal per-shipment audit obligation (file-path triggers select full invocation; a shipment that touches no
   documentation surface may fast-path and must record that outcome), and rely on the persona's embedded 10-point checklist.
7. Carry the result (`PATTERN_RETRIEVAL_OK`, `PATTERN_RETRIEVAL_EMPTY`, or the degraded record) into the
   readiness summary so the caller can record it in the PR readiness block.

### Step 2: Route Personas

1. Consume the packet's lean `required_roster.json`; do not construct an
   unrelated static roster. Verify the Core Triad for normal diffs or the
   two-persona docs-only override, then verify each dynamically selected
   **Go Reviewer** language identity and conditional
   persona.
2. Conditional evidence follows the packet rules:
   * Select **Security Reviewer** (`security-reviewer.agent.md`) when the diff touches: authentication or authorization code, public endpoint handlers, user input processing, permission or role checks, secret or credential management, or files matching ``cmd/gsd/**`, `internal/cli/**`, `internal/gates/**`, `internal/verifyworkspace/**`, `scripts/**`, `.github/workflows/**``
   * Select **Template Integrity Reviewer** (`template-integrity-reviewer.agent.md`) when the diff touches template files, Markdown harness artifacts, review/policy/instruction assets, or generated-artifact reference tables
   * Select **Schema-CLI-Docs Coupling Reviewer** (`schema-cli-docs-coupling-reviewer.agent.md`) when the diff spans schema files, `src/` verification logic, install/tune skills, or operator-facing documentation in the same change set
   * Select **Evidence Consistency Reviewer** (`evidence-consistency-reviewer.agent.md`) when the diff touches `docs/closure/**`, `docs/memory/**`, `.backlogit/**`, `docs/reviews/**`, or any file whose frontmatter carries a key read by the workspace's own gates (`closure_status`, `compaction_status`, `conditions[].satisfied`), or when Step 1.5 marked it required, or when the shipment's universal documentation consistency audit (`.github/instructions/shipment-documentation-audit.instructions.md`) requires a non-fast-path review. The audit obligation itself applies to every shipment; a shipment that touches no documentation surface may fast-path, but must record that outcome. It reads the branch tree (`git show <rev>:<path>`, `git grep ... <rev>`), never the working tree. The review caller passes the candidate revision `<rev>`: `HEAD` for a committed branch, or, for a pre-commit review (such as the docs-route review that runs before the task commit while `HEAD` is still the baseline), a candidate tree built from a temporary index (`GIT_INDEX_FILE=<scratch path>`, `git read-tree HEAD`, `git add -A -- <owned paths>`, `git write-tree`), which includes the pending changes without touching the real index or advancing `HEAD`, so the persona sees the newly added evidence rather than the old documents
3. When `model_routing.anchor_review` is dispatchable and the diff touches high-risk template, policy, review-surface, or schema/skill contracts, assign the anchor reviewer to one triggered conditional persona (Template Integrity Reviewer by default, otherwise Schema-CLI-Docs Coupling Reviewer). If model-specific dispatch is unavailable, record `TOOL_DEGRADED: model-specific-review-routing — declared fallback: same-model rubric pass` and apply the same rubric.
4. Select **Scope Boundary Auditor** only for Stage plan-review, Cycle-1
   changes spanning more than three packages or five files, or new CLI/config
   schema evidence. It is not selected for a small Cycle-2 bug fix.
5. Select **Constitution Reviewer** only for policy, instruction, governance
   operations, dependency-manifest, destructive-action, or semantic drift
   evidence. Routine source deltas do not trigger it.
6. Before spawning, run
   `gsd gate review-governance --mode coverage-matrix --context-file <review-authority-context.json> --input <coverage-request.json> --workspace . [--base <trusted-workspace-base>] [--trusted-bootstrap] --json`.
   Preserve at least three distinct adversarial model routes when required and
   restrict cycle-2+ reads to changed files plus one-hop neighbors.
   Every review-governance command uses immutable prose-root authority from
   `origin/main`, or from an explicit `--base` that remains anchored to
   `origin/main`. If Git has no `origin/main`, the caller may opt into an
   authenticated workspace-specific base only by passing
   `--base <trusted-workspace-base>` together with `--trusted-bootstrap`.
   For a non-Git snapshot or a first-harness base with no `.gsd/config.yaml`,
   pass `--trusted-bootstrap` without `--base`. The gate then uses fixed conservative Tier-A-safe roots
   and never reads candidate `.gsd/config.yaml`.
   Keep this authority suffix unchanged on the Step 3.5
   and Step 4 invocations. Without `--trusted-bootstrap`, absent immutable
   authority is a refusal, not a
   fallback to candidate configuration.

### Step 3: Spawn Persona Subagents

Spawn every selected persona in one mandatory parallel fan-out wave. There is
no fixed five-reviewer cap; dispatch every persona in the packet-derived selected roster.
Do not
serialize personas, stop after a partial batch, or silently replace a missing
subagent with an inline pass. Each receives:

- The list of changed files with line ranges
- The diff content relevant to their domain
- Instructions to return structured findings
- Codebase search directive (use grep/glob for context)

Persona responses remain a JSON array. Before Step 3.5, the caller—not persona files—binds each array into a `ReviewerPayload` envelope owned by the caller. The caller supplies `ReviewID`, `SubjectID`, `CandidateHeadOrTreeOID`, `ReadPaths`, `Files`, `LeafDepth`; it carries reviewer output and acknowledgement as `Body`/`Text`, `ACK`/`ACKToken`, and `SourceFingerprint`, followed by trailing `ACK:<review_id>:<source_fingerprint>`. `AssignedRequiredPaths`, `DeletedPaths`, and `AllowedScopePaths` remain in the caller-owned `ReviewAuthorityContext`. Deleted paths stay in the coverage matrix and in the strict `AssignedRequiredPaths ⊆ ReadPaths ⊆ AllowedScopePaths` chain. For each authority-owned deleted path, `Files` must carry a tombstone entry `{"path":"<path>","deleted":true}`; the validator rejects that tombstone for any path not listed in `DeletedPaths`.

### Step 3.5: ACK and Source-Fingerprint Preflight

Step 3.5 accepts that caller-bound `ReviewerPayload` envelope, not the raw
persona array. Strictly validate every reviewer with:

```text
gsd review validate-verdict --input-json <reviewer-envelope.json>
  --review-id <id> --subject <id> --candidate-head <40-hex>
  --persona <name> --review-pass <n> --fix-cycles-completed <n>
  --scope-mode <full_branch|delta>
  --assigned-paths <csv> --allowed-paths <csv>
  [--deleted-paths <csv>] --workspace . --format json
```

Before synthesis, also run
`gsd gate review-governance --mode ack-preflight --context-file <review-authority-context.json> --input <reviewer-payload.json> --workspace . [--base <trusted-workspace-base>] [--trusted-bootstrap] --json`.
The caller-owned context—not reviewer input—must bind `ReviewID`, `SubjectID`,
candidate head/tree identity, required paths, and allowed scope. Enforce the
`<= 5s` deadline, `AssignedRequiredPaths ⊆ ReadPaths ⊆ AllowedScopePaths`,
`LeafDepth <= 1`, candidate Git-tree bytes for live paths (or a contained
snapshot only for a non-Git workspace or one byte-verified against the bound
tree), never a dirty-worktree substitution through a disk read, required tombstones for `DeletedPaths`,
failure when a tombstoned path still exists in the bound candidate, and
trailing `ACK:<review_id>:<source_fingerprint>`. Tombstones participate in the
fingerprint through fixed deterministic `{"deleted":true}` evidence rather than
a disk read.

### Step 4: Collect and Merge Findings

As each persona returns:

1. Collect all findings
2. Deduplicate: merge findings that identify the same issue
3. Assign final severity (more conservative on disagreement)
4. Assign final action routing
5. Evaluate deterministic precedence with
   `gsd gate review-governance --mode tier-precedence --context-file <review-authority-context.json> --input <tier-evaluation.json> --workspace . [--base <trusted-workspace-base>] [--trusted-bootstrap] --json`,
   then derive the readiness outcome:
   * `BLOCKED` for unverified behavioral gates, unresolved Tier A P0/P1, or uncapped Tier B P1
   * `READY_WITH_FOLLOWUPS` when Tier A is clear and remaining P2/P3—or capped Tier B P1—findings have explicit follow-up item IDs or residual-risk notes
   * `READY` otherwise
6. Run
   `gsd gate review-governance --mode findings-yield --context-file <review-authority-context.json> --input <classified-outcomes.json> --workspace . [--base <trusted-workspace-base>] [--trusted-bootstrap] --json`
   and retain the `true_positive`, `duplicate`, and `invalid_evidence` totals.
7. Report the readiness outcome, tier, and P0-P3 finding counts in the session output
8. For interactive or autofix mode only, persist the validated cycle with
   `gsd review record-cycle --shipment <shipment-id> --input-json <cycle-receipt.json>
   --workspace . --format json`; never populate Cycle-1 proof from reviewer
   output. A report-only review MUST NOT invoke `gsd review record-cycle` or
   persist a record-cycle receipt.

### Step 5: Apply Actions (mode-dependent)

**Interactive mode:**

1. Present findings grouped by severity (P0 first)
2. For each P0/P1, ask the user to accept, modify, or reject the recommendation
3. Apply approved fixes

**Autofix mode:**

1. Apply all `safe_auto` findings automatically
2. Create backlog follow-up items for unresolved actionable findings
3. Write review artifact to `docs/closure/`
4. Include the readiness outcome, reviewed HEAD, and follow-up item IDs in the artifact

**Report-only mode:**

1. Return structured findings and the readiness outcome to caller
2. No side effects: no edits, no review artifact, no follow-up items (the Stage-run analysis posture above is the only exception)

### Review-fix planning and parallel execution

After validated P0/P1 findings are C1-classified, the caller runs:

```text
gsd review plan-fixes --input-json <validated-finding-set.json>
  --max-workers 3 --workspace . --format json
```

Ship consumes the resulting `fix_dag.json`. For each wave, dispatch at most
three disjoint edit-only workers in the **one active worktree**. A worker may
edit only files named in its node's complete `owned_paths`; it MUST NOT run Git,
invoke backlog tools, or mutate `.backlogit/**` or `.gsd/**`
(including review receipts); it also cannot stage or commit anything. After
each wave's work is terminal, Ship performs consolidated containment and
verification itself before one Ship-owned commit.
For a Fix-DAG worker, edit-only means read and edit owned paths only: no shell,
process execution, test, build, lint, Git, backlog, staging, commit, or push
operation is permitted.

Before dispatch, Ship captures an attributable pre-wave tracked-and-untracked snapshot
for the exact worktree. Bind each worker identity to its node and
`owned_paths`; capture tracked state with `git status --porcelain=v1
--untracked-files=all` plus attributable content hashes, enumerate untracked
paths with `git ls-files --others --exclude-standard`, and hash each enumerated
untracked file. On normal or failed completion, Ship must cancel, drain, and join every worker,
collecting
each terminal result. Containment and verification begin only after all workers are terminal.
Ship then compares `git diff --name-only` and the new
untracked-path set from `git ls-files --others --exclude-standard` against the
pre-wave snapshot and the union of wave `owned_paths`, rejects unexpected
paths, and runs consolidated verification. Never infer worker completion from
the first result or run containment while a worker is still live. Uncertain or
overlapping write sets must be rejected for replanning; the caller never
dispatches overlapping workers. This parallel fix mechanism does not replace
or consume the Post-Fix Delta Check below.

When the diff changes runtime surfaces, include an explicit recommendation for whether follow-up runtime verification is required and which mode (`manual`, `api`, `browser`) is appropriate.

When the diff includes destructive potential, contract changes, migrations,
security-sensitive edits, or other high-blast-radius work, include an explicit
recommendation for whether strict-safety action classification or approval
follow-up is required before merge or deployment.

When this review surfaces 3 or more P0/P1 findings (or the diff touches security-sensitive or
compliance-critical surfaces), recommend escalation to the `adversarial-review` agent
(`.github/agents/subagents/adversarial-review.agent.md`, following
`.github/instructions/adversarial-review.instructions.md`) for multi-model consensus validation
before blocking the build.

### Review-Fix Remediation Handoff (`MaxReviewFixCycles = 2`)

When Cycle 2 leaves unresolved C1-in-scope P0/P1 findings, emit `REMEDIATION_INTERVIEW_REQUIRED` and halt before Fix 3. Use the typed handoff `type: review_fix_remediation`, `threshold_kind: review_fix_cycles`, `threshold_count: 2`, `mode: remediation`, `handoff: inline`. The invoking controller is the Orchestrator when present; a standalone Ship session may perform the same strictly bounded inline handoff directly under the P-010 read-only carve-out.

Before the handoff, the controller compiles the P-013.6 payload and resolves `gsd routing resolve --workspace . --site ship --kind escalation --json`; the resolved `ship.escalation` route grounds `gsd-interview-me (mode: remediation)` and never supplies mutation authority. The skill is strictly read-only: it performs zero file, Git, backlog, checkpoint, receipt, or extension-grant writes. It cannot authorize `brainstorm`, `deliberate`, `plan`, or `spec` handoffs. `ESCALATION_DEGRADED` falls back to an operator halt rather than an ungrounded continuation.

The controller exclusively owns guarded Checkpoint V1 persistence, including dark-mode phase `review-cycle-2-remediation-interview`, and writes to the canonical `.gsd/runtime/receipts/review/{shipment_id}-extension-grant.json` only after an explicit bounded grant. Every finding must crystallize to exactly one P-021 C4 disposition: `FIX_IN_SCOPE`, `DEFER_C2`, `ACCEPT_RESIDUAL`, or `GRANT_EXTENSION`. An extension is `+1` by default and `+2` maximum; it enumerates only `FIX_IN_SCOPE` IDs and never expands `owned_paths` or the active File Budget.

Pure C1-failing out-of-scope residuals take the normal P-021 C2/C3/C5 capture path without a remediation interview. In P-017 dark mode, remediation never auto-assumes an answer or Cycle 3 authority: persist the pre-grounded `Q1..Q4` checkpoint, emit `DARK_MODE_HALTED`, clear `DARK_MODE_ACTIVE`, and wait for operator disposition. The preserved `Post-Fix Delta Check` remains non-consuming and does not advance or exhaust this cycle budget.

### Post-Fix Delta Check

A bounded, mechanical check that runs after each review-fix commit, on the touched files only,
immediately before push. It is referenced from pr-lifecycle Step 4b. Fixes create the most recurrent
hosted-review defects (the fix's own new prose becomes a new evidence surface), so the delta check
verifies exactly four drift-prone classes:

| Check | Class | Rule |
|---|---|---|
| `head_sha_parity` | RC-9 | The PR body's current-HEAD readiness value equals the SHA being pushed: `git rev-parse HEAD` before the push, then the PR `headRefOid` once the push succeeds, exactly as pr-lifecycle Step 5c and §1.9.4 Check 1 require. A committed evidence artifact cannot contain its own SHA, so it records a separate historical `reviewed_subject_sha` (the commit it reviewed, which may be a parent) and says so explicitly; that historical value is never substituted for the PR-body current-HEAD value. |
| `identifier_propagation` | RC-10 | `git grep` each corrected identifier (stash ID, shipment ID, verdict token); every hit agrees. |
| `chronology_verbs` | RC-11 | Every before / prior-to / immediately-before mutation claim resolves to evidence whose commit precedes the mutation, OR the same paragraph contains the word `reconstructed`. This enforces disclosure, not prohibition. |
| `date_ordering` | RC-12 | Every disposition date is on or after the `created_at` of the entity it dispositions. |

Emit a 4-line pass/fail block (one line per check) into the PR Review History.

Binding scope rules:

* The delta check is **NOT a review-fix cycle** and does **not** consume circuit-breaker budget; it only
  verifies the fix just made. See `docs/compound/093-S-review-loop-convergence.md` and
  `docs/compound/2026-08-16-bounded-review-fix-cycle-scope-and-mechanical-consequence-judgment.md`.
* Timing: validate the local candidate SHA (`git rev-parse HEAD`) against the local readiness record before the
  push, and retain the 4-line result in the session output (this is the only check possible before a PR exists).
  After a successful push, verify that the PR body readiness value and the remote `headRefOid` equal that same
  SHA, and record the result in the PR Review History. The check never weakens the §1.9 merge gate.
* A failing check is corrected as part of the same fix (same contract surface, P-021 C1) and re-run once; it
  is never expanded into out-of-scope work.
* Owner: Ship, during its review-fix loop. Stage may run it in the report-only analysis posture. It is never
  a persona subagent.

## Quality Criteria

* Every required path is covered by the packet's dynamic roster
* All selected personas fan out in parallel and produce validated verdicts
* All P0 findings are addressed before the review is marked complete
* P1 findings require explicit acknowledgment (fix or defer with rationale)
* The review report accurately reflects all findings and their resolution status


## Model Routing

This skill operates at **Tier 2 (Standard)** — review coordination and finding assembly.

Generated by gsd | Template: review/SKILL.md.tmpl
