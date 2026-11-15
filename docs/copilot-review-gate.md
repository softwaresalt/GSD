---
title: Copilot-Review Merge Gate Reference
description: The fail-closed gsd gate copilot-review CLI, its verdict enum, enforcement modes, bounded timeout, audited --force override, and the P-018 policy that binds it into the merge path
doc_type: reference
source: docs/copilot-review-gate.md
---

> **Navigation**: [README](../README.md) · [Validation Gates Reference](gates-reference.md) · [Pipeline-Topology Gate Reference](pipeline-topology-gate.md) · [Primitives](primitives.md) · [Tuning Guide](tuning-guide.md)

## Overview

The **copilot-review merge gate** is a deterministic, non-LLM, exit-code-based
pre-merge check that verifies GitHub Copilot code review has actually completed
for the current PR HEAD **and** that every Copilot-authored review thread is
resolved **and** that every threadless finding in a completed Copilot review body
is dispositioned by a trusted PR comment before a pull request may merge (201-F).

Unlike the [validation gates](gates-reference.md) (`gsd gate check`),
which are **fail-open-to-current** and advisory-by-default, this gate is
deliberately **fail-CLOSED**: when Copilot review is enabled for a PR and its
completion or thread resolution is incomplete or unverifiable, the gate
**BLOCKS** (non-zero exit). A GitHub `--admin` merge does **not** bypass a
copilot-review BLOCK — the block is resolved only by review completion plus
thread resolution, or by an explicit, audited operator `--force`.

This gate closes the class of failure where a merge proceeds while Copilot
review is still in flight, was requested but never completed for the latest
push, or left unresolved review threads. See the accepted designs and approved
plans:

* [Copilot-review body-findings gate deliberation](decisions/2026-10-08-copilot-review-body-findings-gate-deliberation.md)
* [Copilot-review body-findings gate plan](plans/2026-10-08-copilot-review-body-findings-gate-plan.md)
* [Copilot-review gate and recorder hardening deliberation](decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md)
* [Copilot-review gate and recorder hardening plan](plans/2026-10-30-copilot-review-gate-and-recorder-hardening-plan.md)

## The `gsd gate copilot-review` CLI Contract

```bash
gsd gate copilot-review <pr> --repo <owner/name> \
    [--enforcement auto|required|disabled] [--max-wait <seconds>] \
    [--json] [--force] [--workspace <path>] [--gh <absolute-path>] \
    [--operator-reason <reason> | --reason <reason>]
```

| Flag | Default | Description |
|---|---|---|
| `<pr>` | *required* | Pull request number (positive integer). |
| `--repo <owner/name>` | *required* | GitHub repository slug (validated against `^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`). |
| `--enforcement <mode>` | `auto` | `auto` \| `required` \| `disabled` — see [Enforcement Modes](#enforcement-modes). |
| `--max-wait <seconds>` | `0` | Bounded window to wait for an engaged reviewer to complete for the current HEAD. `0` means a single-shot check. |
| `--json` | off | Emit the gate result as a machine-readable JSON object. |
| `--force` | off | Operator-only audited override of a BLOCK verdict. Requires `--operator-reason`, exits 0, and appends to `.gsd/gates/copilot-review-force.jsonl`. |
| `--workspace`, `-w` | `.` | Workspace root (used to locate `.gsd/gates/copilot-review-force.jsonl`). |
| `--gh <absolute-path>` | `gh` | Absolute path to the `gh` executable (must reside outside `cwd` and `workspace`). Requires `--operator-reason`. |
| `--operator-reason`, `--reason` | *none* | Explicit operator justification (at least 5 non-control characters) required for `--force`, `--enforcement disabled`, and custom `--gh`. |

The gate queries GitHub via `gh api graphql`, paginating forward across all pages
of the PR `headRefOid`, Copilot enablement signals (`reviewRequests` / `reviews`,
including each review's `databaseId` and `body`), review completion **for the
current HEAD**, unresolved Copilot-authored `reviewThreads` (including per-thread
comment pagination), and the PR conversation `comments` (`issueComments`) with
their `author` and `authorAssociation` (read for disposition markers; a missing
connection, a missing or non-array `nodes` field, or a non-boolean
`pageInfo.hasNextPage` fails closed on every evaluation; a comment with an
unattributable author or a non-string body or association is ignored and cannot
clear a finding). All subprocess
invocation is a fixed argv array executed without shell interpolation; the repo slug and
PR number are validated to reject shell metacharacters before any process runs. Stdout from `gh` is decoded as strict UTF-8, never with the locale codec, and malformed stdout BLOCKS (`VERIFY_FAILED`). Stderr is diagnostic only.

### Output

The human-readable output begins with `Copilot-review gate — <VERDICT>: PASS` or `BLOCK`
and the verdict message. It adds these lines when they apply:

* `  unresolved Copilot threads: <count>`, when threads are open.
* `  undispositioned Copilot review-body findings in reviews: <ids>` and the marker hint,
  only for `UNDISPOSITIONED_BODY_FINDINGS`.
* `  --force override recorded: <path>`, after an audited `--force`.
* `  advisory: <message>`, for an advisory (see [Review-Body Findings](#review-body-findings)).

`--json` emits the result object. It includes `verdict`, `enforcement`,
`head_ref_oid`, `state_fingerprint`, `unresolved_thread_ids`,
`undispositioned_body_finding_review_ids`, `advisory`, `rounds`, `forced`,
`blocked`, `exit_code`, and `message`. It adds `force_audit_log` when an audited
`--force`, `--enforcement disabled`, or custom `--gh` override applies.

### Enforcement Modes

| Mode | Behavior |
|---|---|
| `auto` (default) | Detect Copilot engagement from per-PR signals. If Copilot was requested or has any review on the PR, the gate is **fail-closed** until review completes for HEAD and threads resolve. If Copilot never engaged, the gate is **not-applicable** (PASS). This preserves "advisory by default" for repositories where Copilot review is not in play. |
| `required` | Forces fail-closed **even before** Copilot is requested. Use when the workspace mandates Copilot review on every PR. |
| `disabled` | Requires `--operator-reason`; writes an audited override to `.gsd/gates/copilot-review-force.jsonl` and returns `DISABLED` (PASS, exit 0), failing closed (`AUDIT_FAILED`) if the audit write fails. It is not evidence that a review was completed. |

The mode is normally sourced from `copilot_review.enforcement` in the workspace
profile (`.gsd/workspace-profile.yaml`; default `auto`). The
[workspace-profile schema](../schemas/workspace-profile.schema.json)
`copilot_review` object defines both `enforcement` and `max_wait_seconds`, and the
harness agent/instruction wiring reads those values when constructing the gate
command.

### Verdict Enum

| Verdict | Result | Meaning |
|---|---|---|
| `SATISFIED` | PASS (exit 0) | Copilot review completed for the current HEAD, all Copilot threads are resolved, and every Copilot review-body finding is dispositioned (or there are none). |
| `NOT_APPLICABLE` | PASS (exit 0) | Copilot is not in play — `auto` enforcement with no Copilot engagement on the PR. |
| `DISABLED` | PASS (exit 0) | Explicitly operator-authorized `--enforcement disabled` with a valid `--operator-reason` durably audited to `.gsd/gates/copilot-review-force.jsonl`. Not evidence that a review was completed. |
| `WAITING_FOR_REVIEW` | BLOCK (exit 1) | Copilot is engaged or requested, or the chronologically latest / highest `databaseId` Copilot review on the current HEAD is `PENDING` or `DISMISSED`. |
| `UNRESOLVED_THREADS` | BLOCK (exit 1) | Review completed but one or more Copilot-authored threads remain unresolved. |
| `UNDISPOSITIONED_BODY_FINDINGS` | BLOCK (exit 1) | A completed Copilot review (any round) carries threadless body findings, and no trusted PR comment carries `Copilot-Review-Body-Disposition: <review databaseId>`. See [Review-Body Findings](#review-body-findings). |
| `REVIEW_TIMEOUT` | BLOCK (exit 1) | `--max-wait` elapsed while still waiting for an engaged reviewer. Logged distinctly, but **still blocks**. |
| `DETECTION_AMBIGUOUS` | BLOCK (exit 1) | Enablement or HEAD could not be determined (e.g., missing `headRefOid`, malformed response, or API reachable but enablement unknown), or a review-body disposition cannot be confirmed (for example a truncated PR comments page while findings remain undispositioned). |
| `AUDIT_FAILED` | BLOCK (exit 1) | An operator-authorized override (`--force`, `--enforcement disabled`, or custom `--gh`) could not be durably written to `.gsd/gates/copilot-review-force.jsonl` (unwritable path, unterminated record, symlink/reparse traversal, or `nlink > 1` hard link). |
| `VERIFY_FAILED` | BLOCK (exit 1) | The GitHub query or collaborator effective-permission lookup failed (API unreachable, non-zero `gh`, or unverified permission). |

`PASS_VERDICTS = {SATISFIED, NOT_APPLICABLE, DISABLED}`. Every other verdict blocks.

### Exit Codes

| Code | Meaning |
|---|---|
| `0` | PASS — `SATISFIED`, `NOT_APPLICABLE`, `DISABLED`, or an audited `--force` override. |
| `1` | BLOCK — review incomplete, unresolved threads, undispositioned review-body findings, timeout, ambiguous, audit failure, or unverifiable. |
| `2` | Invalid arguments (bad PR number, malformed `--repo`, unknown flag, bad `--enforcement`). |

### Bounded Timeout

`--max-wait <seconds>` gives an engaged reviewer a bounded window to finish for
the current HEAD. A value of `0` (the default) performs a single-shot check and
returns `WAITING_FOR_REVIEW` immediately if the review is not yet complete. When
`--max-wait > 0` and the window elapses without completion, the verdict escalates
to a distinct `REVIEW_TIMEOUT` that is logged and **still blocks** — a timeout is
never treated as a pass. Because each push re-arms Copilot review, the gate is
re-run whenever the branch HEAD advances.

### Audited `--force` and Operator Overrides

`--force`, `--enforcement disabled`, and custom `--gh <absolute-path>` are
**operator-only** controls that require `--operator-reason <reason>` (at least 5
non-control characters). Every such invocation appends a single-line JSONL record
to the gitignored audit log (`gates.CopilotReviewForceAuditRelPath`):

```text
.gsd/gates/copilot-review-force.jsonl
```

The JSONL record captures the UTC timestamp, PR, repo, override kind, operator
reason, and underlying verdict. The writer refuses symlinks, directory/leaf
reparse points, unterminated prior records, unwritable paths, and multiply
hard-linked audit files (`nlink > 1`, verified via `VerifyAuditFileSingleLink`
and `ops.InspectRegularSingleLinkFile`), failing closed with `AUDIT_FAILED`.
When `--force` is supplied on a check that already passed natively, the gate
still records the audit entry (with `override_kind: "force_not_required"` or
`"force_not_required_and_custom_gh"`) and fails closed with `AUDIT_FAILED` if
the audit write fails; `--force` only alters the pass/fail outcome and appends
`[OPERATOR FORCE OVERRIDE RECORDED: <path>]` when the underlying check did not
pass.

### Review-Body Findings

Copilot can report a valid finding **only** in its review body, with no inline
comment and no review thread. The body shows it as a `Previously missed (N)` or
`Suppressed comments (N)` section, or as open findings with no `#discussion_r`
anchor. Before 201-F the gate ignored bodies. PR #506 rounds 2 to 5 each carried
one such finding under a `0 open findings` headline, and the gate returned
`SATISFIED` each time.

**Detector rules** (`detect_body_findings`, pure, standard library `re`):

* `count = max(S, PM) + U`.
* `S` is the largest `Suppressed comments (N)` count and `PM` is the largest
  `Previously missed (N)` count (the maximum over occurrences keeps the detector on
  the fail-closed side).
* `U = max(0, N_open - A)`. Each `N open finding(s)` headline gives `N_open` and its own
  span. `A` is the number of distinct `#discussion_r`   IDs on list-marker lines, or on indented
    lines that lead with the link,     inside that span, so a prose link does not count. `U` is the largest value over all headlines.
* **Span ends:** a span ends at the next headline-shaped header: a `<summary>` headline (with or without `<strong>`), a `### ` line, or a bold count or section headline. A bold location label such as
  `**src/a.py:12**` does not end a span. Nested `<summary><picture>` per-finding blocks do
  not end a span.
* **Fenced code:** a closed fence starting at column 0 is excluded, with a closer of the
  same character at least as long as the opener, indented 0 to 3 spaces (CommonMark rules).
    An indented opener is
  not excluded, so a headline inside it still counts (fail-closed). An unclosed opener
  keeps the rest of the body. CRLF is normalized first.
* **Indentation:** a headline indented by any amount still counts (fail-closed).
* **Not counted:** `resolved since last review`, `What changed in this PR`, the
  overview risk line (for example `Needs a closer look`), and prose that merely
  mentions a headline phrase. Counts are read only at structural positions: inside a
  `<summary>` header, on a `### ` heading line, or on a bold line.

**Review scope:** every completed Copilot review (`COMMENTED`, `APPROVED`, or
`CHANGES_REQUESTED`) in any round, on any HEAD. `DISMISSED` and `PENDING` reviews are
excluded.

**Disposition marker contract:** a PR conversation comment authored by a
`User`-typed (`__typename == "User"`, non-bot) account whose
`authorAssociation` is `OWNER`, `MEMBER`, or `COLLABORATOR` **and** whose
effective repository permission (`repos/{owner}/{repo}/collaborators/{login}/permission`)
is verified as `admin`, `maintain`, or `write`, containing the exact line
`Copilot-Review-Body-Disposition: <review databaseId>` on its own line. Use
one line per review; one comment may carry several lines. A line with trailing
text (for example `... 101 later`) does not count. Comments from the Copilot
bot, non-`User` accounts, outside associations (`NONE`, `CONTRIBUTOR`,
`FIRST_TIME_CONTRIBUTOR`, or missing), or collaborators without `admin`,
`maintain`, or `write` permission are ignored, and if effective permission
cannot be verified the gate fails closed with `VERIFY_FAILED`. Additionally,
`#discussion_r<databaseId>` anchors inside `N open findings` sections are
validated against real Copilot review comment `databaseId` values.

*Trust rationale:* on a public repository any user can post a PR comment, and
`COLLABORATOR` or `MEMBER` associations alone can include read-only accounts.
Enforcing the `231-S` effective-permission contract (`User` type plus verified
`admin`/`maintain`/`write` repository permission, and real Copilot comment
`databaseId` anchor validation) ensures only write-authorized maintainers can
disposition review-body findings.

### CI Verifier Trust Boundary (`712B7D3C`)

PR-context GitHub Actions runs execute PR branch code with job-scoped
`GH_TOKEN` and therefore serve as an **early CI signal** rather than the
authoritative P-014/P-018 merge-readiness verifier. Authoritative P-014/P-018
readiness is enforced on the trusted Ship/operator host outside the PR checkout
using `ResolveSafeGhBinary`, which refuses any `gh` binary located inside `cwd`
or `workspace` (and any relative custom `--gh` path). External CI
deployment-boundary separation remains tracked in active stash entry `712B7D3C`.

### Same-HEAD Freshness & Re-Evaluation (`587D82C1`)

`VerifySameHeadReviewStateFreshness` and `ComputeSameHeadStateFingerprint`
(emitted as `state_fingerprint` in `--json` output) evaluate same-HEAD freshness
across `headRefOid`, `copilotRequested`, Copilot reviews, inline thread
comments, and PR conversation `issueComments` (including disposition markers).
If the chronologically latest (by `submittedAt`, or highest `databaseId`)
Copilot-authored review on `headRefOid` is `PENDING` or `DISMISSED` (or a
Copilot review request is active), the gate blocks with `WAITING_FOR_REVIEW`
independently of whether an earlier review on the same `headRefOid` completed
or had its findings dispositioned. During GraphQL evaluation,
`verifyPostPaginationStateUnchanged` performs a full second paginated fetch across
all pages of `reviewRequests`, `reviews`, `reviewThreads`, and `comments`
(`issueComments`), failing closed unconditionally (`VERIFY_FAILED` / `ERROR`)
if any connection is missing or unparseable and failing closed if `headRefOid`,
`copilotRequested`, or `state_fingerprint` changes mid-scan. When reviews,
threads, or disposition comments change on the same `headRefOid` without a new
push, re-run `gsd gate copilot-review <pr> --repo <owner/name>` to recompute
readiness against the live `state_fingerprint` (external GitHub
webhook/event-driven check-run invalidation remains tracked in active stash
entry `587D82C1`).

**Fail-closed rules:**

* An absent, null, or non-string review body, a body finding without an integer
  `databaseId`, a digit run too large to count, or a missing or malformed
  `comments` connection (`nodes` or `pageInfo.hasNextPage`) fails closed.
* A comment with an unreadable author (for example a deleted account) is ignored. It
  cannot clear a disposition, so it does not make the gate ambiguous.
* All four GraphQL connections (`reviewRequests`, `reviews`, `reviewThreads`, and
  `comments`) are paginated forward to completion (`maxReviewPages`) and re-verified
  by a full second paginated pass (`verifyPostPaginationStateUnchanged`); if pagination
  cannot advance or exceeds `maxReviewPages`, or if any connection or state fingerprint
  drifts between pass 1 and pass 2, the gate fails closed.
* The body-finding check runs only after current-HEAD review completion is verified. A
  `REVIEW_TIMEOUT` or `WAITING_FOR_REVIEW` state is never treated as clean.

**Known limitation:** the detector matches the observed Copilot formats
(`ccr-overview-v2` and the legacy `Suppressed comments` layout). A format drift can
cause a miss. The instruction layer
([`github-pr-automation.instructions.md`](../.github/instructions/github-pr-automation.instructions.md)
§1.6.1) is the backstop, and the `advisory` field reports an unrecognized overview
version.

**`advisory` field (OQ-1):** a list of strings in `--json` output, and `  advisory:`
lines in human output. Advisories never change the verdict. The current advisory is
`unrecognized ccr-overview version v<N>: review-body detection may be incomplete;
read review bodies manually`.

**Rollout (OQ-2):** an open PR that already handled body findings must post a
disposition comment for each affected review before the gate passes. Do not post
markers on historical or merged PRs. The gate does not re-check them.

## P-018: Copilot-Review Completion Merge Gate

**P-018** in the [workflow policy registry](../templates/policies/workflow-policies.md.tmpl)
binds this gate into the harness merge path as a NON-NEGOTIABLE, fail-closed
pre-merge dependency:

* **Precondition** — a PR is about to be presented as merge-ready or merged.
* **Gate point** — `_ship` agent Step 4/5 PR lifecycle, and
  [`github-pr-automation.instructions.md`](../.github/instructions/github-pr-automation.instructions.md)
  §1.9.4 **Check 5**, run before any `gh pr merge` (including `--admin`).
* **Postcondition** — the gate returns a PASS verdict (`SATISFIED`, `NOT_APPLICABLE`,
  or operator-audited `DISABLED`) for the current HEAD (every Copilot-authored thread
  resolved and every threadless Copilot review-body finding dispositioned by a trusted
  marker comment), or an audited operator `--force` is on record.
* **Violation action** — halt, record a P-018 violation through P-005 telemetry, and do not
  merge.   Ship Step 4 (the P-018 gate item) names the `COPILOT_REVIEW_BLOCK`   event. `--admin` and dark-mode admin fallback may **never** bypass a BLOCK verdict.

The gate is wired into the §1.9 pre-merge readiness verification as an additional
fail-closed check (Check 5), and `COPILOT_REVIEW_BLOCK` is a first-class state in
the dark-mode merge/admin fallback state machine that admin fallback cannot
override.

## Runtime Artifacts

`gsd gate copilot-review` writes only its audit log, under the same
gitignored runtime directory used by the validation gates:

* `.gsd/gates/copilot-review-force.jsonl` — append-only `--force`,
  `--enforcement disabled`, and custom `--gh` override audit (`nlink == 1`
  enforced).

Running the gate never dirties the working tree.

## References

* [Copilot-review body-findings gate deliberation](decisions/2026-10-08-copilot-review-body-findings-gate-deliberation.md)
* [Copilot-review body-findings gate plan](plans/2026-10-08-copilot-review-body-findings-gate-plan.md)
* [Copilot-review gate and recorder hardening deliberation](decisions/2026-10-30-copilot-review-gate-and-recorder-hardening-deliberation.md)
* [Copilot-review gate and recorder hardening plan](plans/2026-10-30-copilot-review-gate-and-recorder-hardening-plan.md)
* [Validation Gates Reference](gates-reference.md)
* [Pipeline-Topology Gate Reference](pipeline-topology-gate.md) — the sibling deterministic shipment/worktree topology gate (P-001/P-016)
* [Workflow policy registry template](../templates/policies/workflow-policies.md.tmpl) (P-018)
* [GitHub PR automation instructions](../.github/instructions/github-pr-automation.instructions.md) (§1.1, §1.8, §1.9)
* [`_ship` agent definition](../.github/agents/_ship.agent.md)
* [Workspace-profile JSON Schema](../schemas/workspace-profile.schema.json) (`copilot_review`)
