---
title: "Plan Review Attempt 2: PR #35–#44 Copilot Review Remediation and Gate Hardening Plan"
doc_type: review
date: 2026-10-28
plan_id: "pr35-44-copilot-review-remediation"
plan_path: "docs/plans/2026-10-28-pr35-44-copilot-review-remediation-plan.md"
plan_revision: 2
attempt: 2
dispatch_mode: "single-agent-declared-degradation"
verdict: "PASS"
decision: "PASS"
---

# Plan Review Attempt 2: PR #35–#44 Copilot Review Remediation and Gate Hardening (`222-S` / `215-F`, Revision 2)

dispatch_mode: single-agent-declared-degradation
decision: PASS

* **Declared P-012 Degradation**: `TOOL_DEGRADED: reviewer-subagent-dispatch — declared fallback: single-agent persona pass` (all 7 triggered persona rubrics from the Persona Rubric Adapter applied inline to `revision: 2`).
* **Revision 2 Scope (PR #45 Copilot Review `5688201548` Remediations)**:
  1. **`PRRT_kwDOVWDC_s6xRzZO`**: Unit 4 (`215.004-T`) requires GraphQL cursor pagination to exhaustion (`pageInfo { hasNextPage endCursor }`) across `reviews`, `reviewThreads` (plus thread comments), `reviewRequests`, and PR issue `comments`, failing closed (`ReviewState = "ERROR"`, `Passed = false`) on any pagination/fetch error, with regression tests for findings and disposition markers beyond page 1.
  2. **`PRRT_kwDOVWDC_s6xRzZq`**: Unit 4 (`215.004-T`), Risk 3, and Invariant `P-GATE-1` remove the `headRefOid == ""` exemption on all live check paths; `RunGhReviewCheck`'s REST fallback fetches `repos/{owner}/{repo}/pulls/{pr}` (`head.sha`, `requested_reviewers`) and `repos/{owner}/{repo}/issues/{pr}/comments`, failing closed (`VERIFY_FAILED` / `ERROR`) whenever `headRefOid` or engagement metadata is missing.
  3. **`PRRT_kwDOVWDC_s6xRzaX`**: Unit 5 (`215.005-T`) specifies that Startup Recovery Step 2 exempts scanner-confirmed `legacy.files` (`LEGACY_NO_SCHEMA_VERSION` / `CHECKPOINT_LEGACY_HINTLESS_RESOLVED`) from all historically permitted omissions (`schema_version`, `resume_hint`, `agent`, `session_id`, `phase` — including a minimal terminal record `{"status":"resolved"}`), with a regression test.
  4. **`PRRT_kwDOVWDC_s6xRzbE`**: Stage performed `backlogit stash edit AD3ED956` and `backlogit stash edit D5BEB6E2` directly under Stage's P-010 authority, and removed `.backlogit/stash.jsonl` from Unit 6 (`215.006-T`) Ship's file budget so Ship only verifies the Stage-authored stash state read-only.
  5. **`PRRT_kwDOVWDC_s6xRzbn`**: Updated the `## Plan Review` runtime verification & operational closure line to state that plan-level expectations are specified and execution is pending Ship's implementation and closure of `222-S`.

## Persona Coverage

| Persona | Installed Identity File | Mode | Findings | Verdict |
|---|---|---|---|---|
| **Constitution Reviewer** | `.github/agents/subagents/constitution-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Go Reviewer** | `.github/agents/subagents/correctness-reviewer.agent.md` | Inline persona pass | 1 P3 (`P3-1` carried forward) | PASS |
| **Scope Boundary Auditor** | `.github/agents/subagents/scope-boundary-auditor.agent.md` | Inline persona pass | 0 findings | PASS |
| **Learnings Researcher** | `.github/agents/subagents/learnings-researcher.agent.md` | Inline persona pass | 0 findings | PASS |
| **Architecture Strategist** | `.github/agents/subagents/architecture-strategist.agent.md` | Inline persona pass | 0 findings | PASS |
| **Agent-Native Parity Reviewer** | `.github/agents/subagents/agent-native-parity-reviewer.agent.md` | Inline persona pass | 0 findings | PASS |
| **Security Lens Reviewer** | `.github/agents/subagents/security-lens-reviewer.agent.md` | Inline persona pass | 1 P3 (`P3-2` carried forward) | PASS |

## Gate Decision

* `dispatch_mode: single-agent-declared-degradation`
* `decision: PASS`
* Admitted for `harvest` at `plan_revision: 2`.
