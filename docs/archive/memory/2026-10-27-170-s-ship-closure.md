---
type: session-memory
date: 2026-10-27
shipment: 170-S
feature: 162-F
status: complete
---

# Session Memory - 170-S / 162-F (Hosted-review pattern learning)

## Intake and claim

* Operator authorized carry-forward of four paths (`.backlogit/stash.jsonl`, `.gitignore`, `.mcp.json`,
  `scripts/convert-to-kbdb.ps1`); committed as `0096322` before the claim. `pre_claim` and `post_claim` gates passed.
* T1 resolve returned `HARNESS_READY` / `NO_SURFACES_REQUIRED`; all 13 tasks carry `harness-surface:none`.
* `features.scheduler_baseline_claim` is false, but backlogit 1.11 claim moved all 13 members to `active`.

## Execution

* RED tests first (`2273b1f`): 9 contract tests observed failing; then persona, review skill, pr-lifecycle,
  github-pr-automation, Ship (installed and template), copilot-code-review pointer, manifest checksums.
* Contract tests render `.tmpl` with manifest `variables_used` and compare rendered output with the installed copy.
* `verify_test.go` artifact count 86 -> 87 for the new persona manifest entry.

## Review history

* Local rounds: Adversarial Review agent (single-reviewer, no shell), code-review on the anchor route (gpt-6.1-sol)
  x3, Template Integrity Reviewer, Correctness Reviewer. Fixed 3 P1 + 6 P2 (persona git access, head_sha_parity fixed
  point, Stage-handback vs merge gate, clean-round scoping, delta-check timing, test hardening).
* Copilot PR 21: 20 raw threads across four finding-bearing reviews (8, 6, 4, 2; 17 distinct), all dispositioned; the fifth review on `a4b2df7` raised zero findings.
  Fix commits: `68818d0`, `1ee428e`, `2fe6642`, `a4b2df7`. Deferred (P-021 C2): `67FC2F7C`, `77052F07`,
  `AFB84344`, `C8C7198D`, `9D61A77E`, `D9A877B6`.
* Merged as `3cd9a8109a1f295b539b29ae7e5ad97153680a66` (merge commit, two parents).

## Learnings

* Delegated review agents often lack a shell; anchor-route reviews were obtained through `code-review` with an
  explicit model override.
* Copilot findings clustered in RC-9 (SHA/HEAD contract), RC-10 (template-versus-rendered propagation of path
  variables) and RC-3 (producer/consumer contracts: pagination cursor, `databaseId`, candidate revision).
* `gh pr edit --add-reviewer "@copilot"` requests a Copilot review reliably; posting a thread reply creates a
  review by the poster, so filter reviews by author when polling.

## Closure

* `shipment-reconcile` pre -> `gsd shipment cascade-close` (CASCADE, VERIFIED, exit 0) -> disposition (empty) -> post.
