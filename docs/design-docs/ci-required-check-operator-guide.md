# CI Required-Check Operator Guide

**Date:** 2026-07-10

**Status:** Active

**Target Repositories:** gsd (and any workspace that installs the unified CI + local-gating primitive)

## 1. Purpose

The unified CI + local-gating primitive produces two enforcement surfaces:

* a remote GitHub Actions CI workflow whose **aggregation gate** job is the
  single status check intended to be *required* by a branch ruleset, and
* an opt-in cross-platform pre-push quality-gate hook (P-019) that shifts the
  fast-feedback gates left onto the contributor's machine.

The harness **produces the check and the guidance; it never edits branch
rulesets**. Adding, re-adding, or renaming a *required* status check is an
operator configuration action. This guide documents that contract so the
required-check wiring stays a deliberate, auditable operator decision.

## 2. The required-check contract

* The CI workflow's aggregation gate job runs with `if: always()`, `needs` all
  other jobs, and asserts every dependency succeeded or was legitimately
  skipped. It reports **success** even when the expensive test/build job is
  skipped (for example on a docs-only PR filtered out by the fail-closed
  `changes` job). This is why the aggregation gate — not the expensive job — is
  the correct required check: a required check that names a skippable job would
  block docs-only PRs forever.
* The aggregation gate's job `name:` is the value that a branch ruleset must
  require. In the gsd dogfood instance that name is **`ci gate`**.
* If a ruleset already requires a check by a specific name, set the workspace
  profile's `ci.required_check_name` (template variable
  `{{CI_REQUIRED_CHECK_NAME}}`) to that exact name so the produced check
  satisfies the existing requirement with **no ruleset edit**.

## 3. Operator action: re-adding the required check

When a branch ruleset should enforce the aggregation gate, an operator (not the
harness, not an automated agent) performs the configuration change:

1. Confirm the CI workflow is merged to the default branch and has produced at
   least one check run with the expected job name (readback the check name from
   a real PR before requiring it).
2. In the repository's branch ruleset (Settings → Rules → Rulesets), add a
   **Require status checks to pass** rule and select the aggregation gate check
   by its exact job name (e.g. `ci gate`).
3. Save the ruleset. From that point the required check blocks merges until the
   aggregation gate reports success.

Renaming the required check later is the inverse operator action: update both
the workflow job `name:` (or the `ci.required_check_name` profile value) **and**
the ruleset entry so they continue to match. A mismatch silently blocks every
PR, because a ruleset can require a check that no workflow ever produces.

## 4. Why the harness does not automate ruleset edits

Editing a security-relevant branch ruleset to force a merge is explicitly out of
scope for the harness and its agents. The Ship agent must never reconfigure a
ruleset to unblock its own merge. Keeping required-check wiring as an operator
action preserves a clear human decision boundary around merge-gating
configuration.

## 5. Copilot review check (P-018)

The dogfood workflow runs `copilot-review (P-018)` on pull requests and
includes its result in `ci gate`. It is skipped on pushes. Its CI job is
advisory by default; this does **not** waive the independent P-018 pre-merge
gate. Set repository variables deliberately:

| Variable | Meaning |
|---|---|
| `COPILOT_REVIEW_GATE_REQUIRED` | Set to `true` to make job failures fail `ci gate`; unset defaults to advisory. |
| `COPILOT_REVIEW_GATE_ENFORCEMENT` | `auto` (default), `required`, or `disabled`. Disabled requires operator authorization and the reason below. |
| `COPILOT_REVIEW_GATE_OPERATOR_REASON` | Explicit operator authorization passed as `--operator-reason`; required for `disabled`. Do not put secrets in this variable. |
| `COPILOT_REVIEW_GATE_MAX_WAIT_SECONDS` | Non-negative integer; default `0` does not wait. A positive value bounds waiting for review completion. |

`auto` is not applicable only when Copilot has not engaged; `required` waits
even without an engagement signal. A timeout, unresolved thread, undispositioned
finding, or unverifiable permission blocks the P-018 gate. `--admin` cannot
bypass it. For disabled enforcement the CI job uploads
`.gsd/gates/copilot-review-force.jsonl` as the
`copilot-review-disabled-audit-<run-id>-<attempt>` artifact, retained for 90
days. Missing audit data or upload failure fails the job and `ci gate`, even
when the check is otherwise advisory. Operators needing longer retention must
archive the artifact before expiry. The CI job does not invoke `--force`.

Review completion, thread resolution, and disposition comments can change
without a new push. These changes do not automatically invalidate or rearm a
previously successful check; a green check alone is not current P-018 evidence.
Run the independent P-018 pre-merge gate against the current PR immediately
before merging, and halt on a block or unverifiable result. Rerun the PR's
original `ci.yml` check suite with
`gh run rerun <run-id>` to reevaluate and publish a fresh result on that PR
check's SHA. Ensure the PR still has that HEAD; if it changed, use its latest
PR run instead. A positive `--max-wait` polls while waiting for review
completion, not for thread or disposition changes. Alternatively dispatch
`ci.yml` with `pr_number` for an explicit recheck; dispatch checks attach to
the selected dispatch ref, not necessarily the PR HEAD, so they do not
replace a required check on the PR's SHA. Verify token access and treat
unverifiable API results as blocked rather than as evidence of completion.
The PR workflow currently builds the verifier from the PR checkout. Until a
trusted verifier and workflow enforcement are provisioned outside PR control,
do not treat that check alone as a tamper-resistant merge authorization.

## 6. Related policies and artifacts

* **P-019 — Local Pre-Push Quality-Gate Enforcement** (policy registry): the
  local, opt-in counterpart of the remote aggregation gate.
* **P-009 — Merge-commit-only**: governs how the merge itself is performed once
  the required check is satisfied.
* `templates/ci/ci.yml.tmpl` and `templates/ci/README.md`: the language-agnostic
  CI template and its operator-facing required-check contract section.
* `.github/workflows/ci.yml`: the gsd dogfood instance whose aggregation
  gate job is named `ci gate`.
