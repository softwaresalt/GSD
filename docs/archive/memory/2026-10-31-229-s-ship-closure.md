# Session memory: 229-S / 222-F post-merge closure (CAP-A1)

## Outcome

Feature PR #64 merged as `ad1e99d737e021d0a99b97ae86b17c2f777e5bec` (merge commit, parents `47fc829` and `c6da11a`). Closure ran under dark mode on `post-merge/222-f-dark-factory-autonomy-and-clean-tree` on the `ship.escalation` route (`claude-sonnet-5.5` / `anthropic` / `high` / `long_context`) after three pre-work halts on the base `ship` route.

## Key events

* Startup: zero active checkpoints (`gsd checkpoint scan --json`: 24 valid resolved records, none blocking); `229-S` was already `active` on its shipment branch with `222.001-T`..`222.004-T` done and only `222.005-T` and `222-F` left.
* Operator-authorized P-021 C4 cycle-count extension: one additional review-fix cycle on PR #64 for the last in-scope Copilot thread (`PRRC_kwDOVWDC_s8AAAABCA_jVg`): the baseline-side ignore scan in `internal/docsonlycheck` now passes `--exclude-from` in Git precedence order (`core.excludesFile`, `.git/info/exclude`, then the HEAD `.gitignore` rules last) through `baselineExcludeArgs`. Test `TestNewlyIgnoredPathsHonorsGitIgnoreSourcePrecedence` added; fix commit `7e82f2e`.
* `222.005-T` and `222-F` were completed (feature needed `queued -> active -> done`; a direct `queued -> done` move is refused by the engine). PR #64 HEAD `c6da11a`; P-018 returned PASS (11 resolved, 0 blocking) after one 300 s timeout and a second 540 s wait; CI green; merged with `--merge`, two parents verified.
* Cascade close: `--classify-only` exit 0 (CASCADE, engine 1.12.0 / `718e710` VERIFIED), mutating `--detach --timeout 2500` finished inside the acknowledgement window with exit 0, `postcondition_verdict: pass`, 75 s command duration. Lock released with the in-memory token. The disposition set was empty.
* Foreign edit: `.gsd/config.yaml` carries an operator `ship.escalation` edit (`gpt-6.1-sol` / `openai` / `medium`) that is not part of this shipment; it is never staged or committed by Ship.

## Learnings

* Resolve review-thread reply targets from the GraphQL node, not from a REST comment id: the REST `replies` endpoint returned 404 for the id given in the directive, while the GraphQL `addPullRequestReviewThreadReply` mutation on the thread node worked. Never run a probing mutation with a placeholder body.
* `--exclude-from` ordering is the precedence mechanism for the baseline-side scan: the last matching pattern wins, so the highest-precedence source goes last.
* Run `gh pr merge --delete-branch` leaves the checkout on `main`; confirm with `git branch --show-current` before the post-merge branch.
