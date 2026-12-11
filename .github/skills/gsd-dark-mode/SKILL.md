---
name: gsd-dark-mode
description: "Codify bounded P-017 Stage & Ship dark-factory execution across shipment sequences or sets with pre-PR multi-persona + rubber-duck review, carry-forward handling, patient Copilot review polling, and GraphQL thread resolution"
argument-hint: "[shipments=[215-S -> 218-S] | [215-S, 178-S, 125-S]] [carry_forward=paths]"
---

# GSD Dark Mode

Execute bounded, autonomous Stage -> Ship dark-factory runs (`P-017`) across
an operator-designated sequence or set of shipments. This skill codifies the
end-to-end dark-factory contract so autonomous runs remain deterministic,
adversarially reviewed before PR creation, patient across multi-round Copilot
reviews, and fail-closed on unsafe or unauthorized actions.

This skill runs through the Orchestrator (`DARK_MODE_ACTIVE`) and never
bypasses Stage/Ship role boundaries (`P-010`), single-active shipment limits
(`P-001`), merge-commit rules (`P-009`), local review readiness (`P-014`),
Copilot completion gates (`P-018`), context compaction (`P-020`), or scope
isolation (`P-021`).

## When to Use

Invoke `/gsd-dark-mode` when the operator requests autonomous dark-factory
execution over bounded backlog scope, such as:

* Running an ordered shipment chain (`[215-S -> 218-S]`, `215-S -> 178-S`) or
  an explicit shipment set (`[215-S, 178-S, 125-S]`) while the operator is AFK
* Continuing autonomously until all scoped work completes or hits an unsafe
  stop condition
* Carrying forward explicit uncommitted backlog/config/reference artifacts
  onto the next feature branch under `P-011`

## Inputs

* `shipments`: (Required) Bounded shipment target(s), supplied either as an
  ordered sequence (`[215-S -> 218-S]`, `215-S -> 178-S`, `215-S → 178-S`) or
  an explicit set (`[215-S, 178-S, 125-S]`), or explicit stash/feature/task IDs
  when Stage intake is required first.
* `carry_forward`: (Optional) Explicit operator-designated paths (for example
  `.backlogit/stash.jsonl`, `.gsd/config.yaml`, legacy
  `.autoharness/config.yaml`, or `references/*` gitlinks) to carry into the
  next feature branch.

## Output

Autonomous execution across the bounded `DARK_MODE_SCOPE` emitting structured
`P-017` visibility events (`DARK_MODE_ACTIVE`, `DARK_MODE_START`,
`LOCAL_REVIEW_READY`, `DARK_MODE_MERGE_AUTHORIZED`, `DARK_MODE_COMPLETE`, or
`DARK_MODE_HALTED`), PRs merged with `--merge`, and durable `docs/closure/`
and `docs/memory/` artifacts.

## Workflow

### Step 0: `shipments` Argument Parsing, Sequence Ordering & Scope-Head Activation Preflight

1. **Parse Sequence or Set**:
   * **Ordered sequence** (`[215-S -> 218-S]`, `215-S -> 178-S`, `215-S → 178-S`):
     preserve the exact ordered cursor and verify that each successor's
     explicit `blocks` DAG edges match or are compatible with the requested
     order.
   * **Explicit set** (`[215-S, 178-S, 125-S]`): resolve a deterministic
     dependency-valid execution order honoring the provided order as the primary
     preference wherever DAG edges permit.
   * Reject unbounded wildcards ("all backlog", "everything", or empty scope)
     and halt without activating dark mode.
2. **Scope-Head Activation Preflight**:
   * Identify the scope head — the first in-scope shipment in dependency/sequence
     order that is not yet shipped (`queued` or already
     `active` on resume).
   * If the scope head is already `active` (resuming an in-flight run),
     do **not** run `--phase pre_claim` (which deterministically returns
     `PRECLAIM_ACTIVE_SHIPMENT_PRESENT` when any shipment is active); record
     `head: active (resume)` in `preflight` and let Ship's lifecycle gates
     govern the in-flight shipment.
   * When the scope head is `queued`, run the read-only preflight probe:
     `gsd gate pipeline-topology --mode agent --shipment {head_id} --phase pre_claim --json`
   * If the `queued` scope head is blocked (for example `HOLD`,
     `UNSEQUENCED_SHIPMENT`, or an unfinished external predecessor), halt
     immediately with `DARK_MODE_PREFLIGHT_BLOCKED` and record no activation.
   * Report downstream in-scope shipments as `PENDING` (blocked only on earlier
     in-scope shipments) or `EXTERNAL_BLOCKER` (blocked outside `DARK_MODE_SCOPE`).
3. **Record Activation**:
   * Record `DARK_MODE_ACTIVE`, `DARK_MODE_START`, and `DARK_MODE_SCOPE` (plus
     `merge_approval_pre_authorized` and `admin_fallback_pre_authorized`,
     defaulting `admin_fallback_pre_authorized` to `false` unless explicitly
     granted).

### Step 1: AFK Operator Autonomy, Sound Engineering Judgment & Stop Conditions (`P-017`, `P-021`)

1. **AFK Autonomy Posture**:
   * Operate on the assumption that the operator is AFK and unavailable for
     routine coordination. Continue autonomously across Stage, Ship, review
     remediation, PR polling, and non-destructive closure steps until the entire
     bounded `DARK_MODE_SCOPE` completes or an unsafe stop condition triggers
     `DARK_MODE_HALTED`.
   * Apply sound, well-reasoned engineering judgment when selecting safe
     implementation details, test isolation, and remediation paths within
     approved scope.
2. **`P-021` Scope Non-Bypass**:
   * `DARK_MODE_ACTIVE` never waives `P-021`. `DARK_MODE_SCOPE` bounds which
     shipments execute and never expands an in-flight shipment's task scope.
   * Classify every review or CI finding with the `P-021 C1` same-contract-surface
     test. Out-of-scope findings MUST be captured as `DEFERRED SCOPE EXPANSION`
     entries via `P-021 C2` and never fixed inline; capture does not interrupt
     the dark run.
3. **Hard Stop Conditions (`DARK_MODE_HALTED`) & Destructive Approval Rule**:
   * Halt immediately and emit `DARK_MODE_HALTED` on: missing/degraded
     visibility gates, secrets or security-boundary risk, unresolved in-scope
     `P0`/`P1` findings, failed local review readiness, ambiguous branch
     protection or unknown merge blocks, or any `P-001` / `P-009` / `P-010` /
     `P-016` / `P-018` violation.
   * **Per-Closure Destructive Approval Rule**: `merge_approval_pre_authorized: true`
     never transfers to or satisfies per-closure destructive approval for
     mutating `gsd shipment cascade-close`. If `gsd shipment cascade-close --classify-only`
     selects `cascade` without explicit per-closure destructive authorization
     for that named shipment, persist a guarded `ship` checkpoint, record the
     evidence file, and return a structured `ProposedAction` (`ActionRisk: destructive`,
     `ActionResult: blocked`) instead of running the mutating cascade.

### Review-Fix Remediation Handoff (`MaxReviewFixCycles = 2`)

`MaxReviewFixCycles = 2`: Cycle-2 halt before Fix 3; unresolved in-scope P0/P1; controller-owned P-013.6 grounding/checkpoint/canonical grant: `gsd-interview-me (mode: remediation; handoff: inline)`; P-010 strictly read-only. P-017 `DARK_MODE_HALTED`/no auto-assume. P-021 C4: `FIX_IN_SCOPE`/`DEFER_C2`/`ACCEPT_RESIDUAL`/`GRANT_EXTENSION`; +1/+2 never expands `owned_paths`. `MAXIMUM_RETRY_THRESHOLD = 3`; `build-feature = 5`; `fix-ci = 5`; `Post-Fix Delta Check` non-consuming.

### Step 2: Packet-Backed Parallel Adversarial Review + Per-Task `rubber-duck`

Enforce the two-speed review and test cadence across Stage and Ship (`workflow.pr_mode: "combined"` single-PR default or `"split"` Plan PR -> Ship PR, with semantic-only branch slugs satisfying `BRANCH_CONTAINS_BACKLOG_ID` and **one fresh isolated Ship session per shipment**):

1. **End-of-Stage Adversarial Review (Stage)**:
   * Use deterministic `gsd gate pre-review --base main` (`ART-02`) + `rubber-duck` during iterative drafting; run the **End-of-Stage Adversarial Review** **including `rubber-duck`** **once at the end of Stage planning** over converged deliberations (`docs/decisions/`) and plans (`docs/plans/`) before harvest, followed by post-harvest `gsd gate pre-review --base main` (`ART-02`) + `gsd harness resolve` before Ship handoff.
2. **Per-Task `rubber-duck` + End-of-Ship Adversarial Review (Ship)**:
   * During task execution, run DAG-scoped selective tests (`gsd test-graph run --shipment {shipment_id} --since {prev_sha} --runner "go test ./..."`, which argument-normalizes `--runner` including trailing Go flags, runs the configured Cargo suite on impacted Rust nodes without `.rs` path filters, and falls back to `go test ./...` when global manifests change or selective execution is unsupported) and a fast per-task `rubber-duck` micro-review — never run full test-suite regressions or full multi-model adversarial reviews after every minor task.
   * Start the shipment session lease with `gsd session acquire` (or use checkpoint-attested `gsd session resume` only for recovery), verify it with `gsd session verify --shipment {shipment_id} --session-id {session_id}`, bind task evidence through `gsd workflow task-finish` and `gsd workflow rubber-duck-receipt`, and shape or budget-check all bulky evidence with `gsd shape --format toon`, `gsd format toon`, and `gsd tokenize --format toon`. The skill may record `gsd tokenomics --format toon`, but never supplies `--skip-rubber-duck-check` or `--allow-cascade` itself.
   * Invoke the **End-of-Ship Adversarial Review** over the branch diff against
     `main` through `gsd review prepare-packet`. Consume its
     committed-tree dynamic `required_roster.json` — Core Triad
     (`Correctness Reviewer`, `Security Reviewer`, frontier `rubber-duck` that
     inherits maintainability), extension-derived language reviewer, and
     evidence-triggered conditional personas — then fan out every selected
     reviewer in one mandatory parallel wave. Do not retain a static
     Maintainability persona or a static ten-persona roster. Apply docs-only
     pruning only when the packet proves all paths are eligible non-Tier-A
     prose; never prune Tier-A control-plane/evidence surfaces.
     There is no fixed five-reviewer cap; dispatch every persona in the packet-derived selected roster.
   * Validate every caller-bound reviewer result with
     `gsd review validate-verdict`, record the converged cycle with
     `gsd review record-cycle`, and reject partial fan-out, invalid
     acknowledgements, or spoofed Cycle-1 proof. Cycle `2+` is delta-scoped
     only under the validated two-distinct-model proof.
   * When a validated P0/P1 is C1-in-scope, run
     `gsd review plan-fixes --input-json <validated-findings.json> --max-workers 3`;
     execute each `fix_dag.json`
     wave with at most three disjoint edit-only workers in the single active
     worktree. Workers may edit only their complete `owned_paths` and MUST NOT
     invoke Git or backlog tools, mutate `.gsd/**` or
     `.backlogit/**`, stage, commit, or push. For a Fix-DAG worker,
     edit-only means read and edit owned paths only: no shell, process execution, test,
     build, lint, Git, backlog, staging, commit, or push.
     Before dispatch, Ship captures an attributable pre-wave tracked-and-untracked snapshot
     bound to worker identities, nodes, and
     complete `owned_paths`; it records tracked state and content hashes and
     enumerates untracked paths with
     `git ls-files --others --exclude-standard`, then hashes each enumerated
     untracked file. On normal or failed completion, Ship must cancel, drain, and join every worker
     and collect its
     terminal state. Only after all workers are terminal does Ship compare
     `git diff --name-only` and the current untracked set from
     `git ls-files --others --exclude-standard` against the snapshot and wave
     ownership union, then run consolidated verification and one commit. Never
     run containment or verification while a worker is live. Preserve the
     `Post-Fix Delta Check` after the fix; it is not a review-fix cycle.
   * Resolve all in-scope `P0`/`P1` findings (`P0=0, P1=0`), complete the
     Pre-Readiness Documentation Consistency Audit, and emit
     `LOCAL_REVIEW_READY` before PR creation.
   * **Exactly once for the converged pre-PR `HEAD`**: only after the
     End-of-Ship Adversarial Review converges, run
     `gsd workflow pre-pr --shipment {shipment_id} --session-id {session_id} --linux-ci --format toon`
     when the resolved stack registers an isolated Linux adapter; otherwise
     omit `--linux-ci` and retain the profile's build/lint checks. The command
     owns the available host/isolated test lanes, build, lint,
     verify-workspace, and line-ending checks. Until canonical pre-PR implements
     them, run `gsd gate pre-review` and the workspace Markdown lint command as
     separate required gates. Never add a redundant
     standalone full `go test ./...` immediately before or after it; targeted
     repair checks remain allowed. If a code-changing review fix advances `HEAD`,
     rerun the End-of-Ship Adversarial Review to convergence and then rerun
     canonical pre-PR exactly once for the new converged `HEAD`.

### Converged-Head Receipt and Recovery Handling

On any canonical pre-PR, post-review, or hosted-review full-suite entry, reuse a
passing receipt only through the command's `PRE_PR_RECEIPT_REUSED` attestation;
the short-circuit never replaces the fast non-code hygiene checks. A changed
converged `HEAD` must rerun the same adapter-qualified `gsd workflow pre-pr`
command, not a standalone full test command.

When pre-PR reports `ZERO_EDGE_FLAKE_RECOVERED`, preserve the zero-mid-suite
mutation boundary: all host and Linux lanes finish before the `P-021 C2` stash
entry is captured. Then carry forward and commit that generated stash entry
and any cited companion residual-risk document on the feature branch before
readiness. A missing capture or carry-forward commit blocks the run.

### Step 3: Carry-Forward Commit Handling (`P-011`)

1. **Backlog & Config Carry-Forward**:
   * Handle dirty `.backlogit/stash.jsonl`,
     `.gsd/config.yaml` (and legacy `.autoharness/config.yaml` migration aliases),
     and stash-referenced `docs/` files using the `P-011` carry-forward
     commit (`git --literal-pathspecs add -- <paths>` and
     `git --literal-pathspecs commit -F <message_file> -- <paths>`) on the
     shipment branch — never on `main`.
2. **Operator-Designated Foreign Paths / Submodule Gitlinks**:
   * Never list `.gsd/worktree-baseline.json` `ForeignPaths` (such as
     `references/*` submodule gitlinks) in task `## File Budget` lists, so
     per-task `pre_claim` and `leaf-diff` gates do not halt with
     `FOREIGN_FILE_OVERLAP`.
   * When the operator explicitly directs carrying designated gitlinks or
     companion updates into the next feature branch, commit them as an isolated
     post-task literal-pathspec commit after task execution completes and
     re-capture `.gsd/worktree-baseline.json` (`gsd gate pipeline-topology --mode agent --shipment {shipment_id} --phase lifecycle --capture-baseline --json`).

### Step 4: `74AF1E14` Pre-Authorized PR/MR Creation, Hosting-Aware Review Polling & Merge (`P-009`, `P-014`, `P-018`)

Execute PR/MR lifecycle steps according to the workspace's configured hosting
provider (`GitHub Actions` / remote origin); apply GitHub Copilot polling,
GraphQL thread resolution, §1.6.1 disposition markers, and `gh pr merge` only
when hosted on GitHub, and use the configured provider's `pr-lifecycle`
workflow on non-GitHub hosts (such as GitLab) while preserving local readiness
(`P-014`), explicit/pre-authorized merge approval, and merge-commit (`P-009`)
rules:

1. **Open PR/MR with Readiness Evidence**:
   * Push the shipment branch and open the PR/MR targeting `main`
     with complete `## Local Review Readiness` (`Reviewed HEAD` matching the
     branch `HEAD`, `P0=0`, `P1=0`, and successful adapter-qualified pre-PR
     evidence (`--linux-ci` only for a registered isolated-Linux stack)) and
     `## Documentation Consistency Audit` blocks.
   * In `workflow.pr_mode: "combined"`, use `gh pr create --draft` after the
     adapter-qualified `gsd workflow pre-pr` result (`--linux-ci` only for a
     registered isolated-Linux stack),
     wait for Phase 1 CI green on `last_code_affecting_head`, then run
     `gsd shipment close-bundle --shipment {shipment_id} --session-id {session_id} --in-branch
     --anchor-sha {last_code_affecting_head} --format toon` on the same branch. Run
     `gsd compact-context --check --format toon`, retire all distinct manifest-member
     `source_stash_id` values, write/validate
     `docs/closure/{shipment_id}-{feature_id}-closure.md`, complete Delta Re-Audit, push, and
     run `gh pr ready <pr>`. This is one branch, one PR, and one merge. `split` retains the
     post-merge closure branch/PR.
   * When hosted on GitHub, request Copilot review per
     `.github/instructions/github-pr-automation.instructions.md` when applicable;
     on other hosting providers, follow the configured provider's review
     request flow via `pr-lifecycle`.
2. **Patient Multi-Round Hosted Review Polling (`P-018` on GitHub; Provider Lifecycle Otherwise)**:
   * **When hosted on GitHub**:
     * Read `copilot_review.enforcement` (`auto` | `required` | `disabled`,
       default `auto`) and `copilot_review.max_wait_seconds` (default `600`)
       from `.gsd/workspace-profile.yaml` and pass `--enforcement <mode>` and
       `--max-wait <seconds>` to `gsd gate copilot-review <pr> --repo softwaresalt/GSD --enforcement <mode> --max-wait <seconds> --json`.
     * When `copilot_review.enforcement` is `disabled`, require explicit operator
       authorization and pass `--operator-reason "<reason>"` to both the polling
       and final `gsd gate copilot-review` invocations (or halt if no explicit
       operator reason was granted).
     * Paginate **all** Copilot `reviews` (preserving review-body dispositions
       across earlier pushes) and all `reviewThreads` across the PR per
       `.github/instructions/github-pr-automation.instructions.md` §1.9.1; apply
       `HEAD` freshness only to review completion.
     * Never proceed while Copilot review is pending, timed out, or has open
       threads or undispositioned review-body findings.
   * **When hosted on a non-GitHub provider**:
     * Wait for any required provider CI/review checks via the configured
       provider's `pr-lifecycle` adapter instead of invoking GitHub-only
       `gsd gate copilot-review` or `gh api graphql`.
3. **Push-Before-Reply & Thread Resolution**:
   * For each actionable in-scope review finding: fix, verify locally, commit,
     and **push to the remote branch first** so the fixing commit SHA exists on
     the remote before replying.
   * For out-of-scope findings: capture a `P-021 C2` `DEFERRED SCOPE EXPANSION`
     entry first and cite its returned entry ID in the thread reply.
   * **When hosted on GitHub**:
     * Reply to each addressed inline review thread via GraphQL
       `addPullRequestReviewThreadReply` using file-backed JSON variables.
     * Check the originating author before resolving: automatically resolve only
       addressed **bot-authored** threads (such as Copilot or linters) via
       GraphQL `resolveReviewThread`; never auto-resolve human-authored threads
       (leave human threads open for reviewer/operator disposition per
       `.github/instructions/github-pr-automation.instructions.md`).
     * For threadless review-body findings (`UNDISPOSITIONED_BODY_FINDINGS`),
       post a top-level PR issue comment carrying the exact
       `.github/instructions/github-pr-automation.instructions.md` §1.6.1 marker
       `Copilot-Review-Body-Disposition: <review databaseId>` detailing each
       finding's disposition, then re-request Copilot review if code changed.
   * **When hosted on a non-GitHub provider**:
     * Reply to and resolve review discussions through the configured provider's
       `pr-lifecycle` mechanism after pushing the fixing commit.
4. **Final Pre-Merge Re-Verification & Merge (`P-009`)**:
   * Confirm all required CI checks are green and verify either a scope-matching
     `DARK_MODE_ACTIVE` activation record with `merge_approval_pre_authorized: true`
     or separate explicit operator merge approval; otherwise halt with
     `DARK_MODE_HALTED` and await explicit operator approval.
   * Whenever commits (including carry-forward or review fixes) advance `HEAD`
     after the prior local review, re-run local review and the same
     adapter-qualified `gsd workflow pre-pr` command
     for that changed converged `HEAD`; use targeted checks during repair, never
     a redundant standalone full test run. Update PR/MR body `Reviewed HEAD` to
     match the newly reviewed `HEAD`, retain `PRE_PR_RECEIPT_REUSED` when
     applicable, and carry forward and commit any post-suite
     `ZERO_EDGE_FLAKE_RECOVERED` stash/residual-risk artifacts before
     authorizing merge.
   * In `combined`, an in-scope P-021 C1 code fix must refresh closure evidence with the full
     `--reanchor-in-branch --allow-reanchor --anchor-sha {new_head_sha}
     --delta-proof-passed --review-proof-passed
     --operator-reason "P-021 C1 review fix <thread_or_commit>"` close-bundle syntax before
     final readiness.
   * **When hosted on GitHub**: verify all
     `.github/instructions/github-pr-automation.instructions.md` §1.9 readiness
     checks (Checks 1–5), re-run `gsd gate copilot-review` unconditionally with
     the configured `--enforcement <mode>` resolved from `.gsd/workspace-profile.yaml`
     (plus `--operator-reason "<reason>"` when `disabled`) and require
     `status: "PASS"` (`SATISFIED`, `NOT_APPLICABLE`, or explicitly
     operator-authorized audited `DISABLED` without claiming review completion,
     per `.github/instructions/github-pr-automation.instructions.md` §1.9.4 Check 5),
     emit `DARK_MODE_MERGE_AUTHORIZED`, and merge via `gh pr merge <pr> --merge --delete-branch=false`
     (or authorized `admin_fallback_pre_authorized` handling per
     `.github/agents/_ship.agent.md` Step 4 item 9, using `--merge` two-parent
     merge commits only — never `--squash` or `--rebase`).
   * **When hosted on a non-GitHub provider**: emit `DARK_MODE_MERGE_AUTHORIZED`
     and complete the merge via the configured provider's `pr-lifecycle` adapter
     using a two-parent merge commit (`P-009`, never squash or rebase).
   * In `combined`, immediately after the sole merge succeeds run
     `gsd session release --shipment {shipment_id} --session-id {session_id}
     --merge-sha {merged_sha} --format toon`; no post-merge git commit is allowed. In `split`,
     complete the retained post-merge closure (`docs/closure/`, `docs/memory/`) before
     advancing to the next shipment in `DARK_MODE_SCOPE`.

Generated by gsd | Template: gsd-dark-mode/SKILL.md.tmpl
