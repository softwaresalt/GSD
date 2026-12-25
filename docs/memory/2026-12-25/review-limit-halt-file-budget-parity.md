---
type: session-checkpoint
date: "2026-12-25"
created_at: "2026-12-25T02:34:52Z"
branch: "feat/stage-ship-file-budget-parity"
source_stash: "33FF1749"
status: "resolved-accept-residual"
---

# Review-fix limit reached: File Budget admission

Both review-fix cycles are used (`MaxReviewFixCycles = 2`). A delta review of commit `99b2887`
reported four P1 findings. All four reproduce. The pull request was held until the operator
dispositioned them.

## Findings

Each body below was run through `filebudget.Parse` and `filebudget.Admit`.

| # | Input | Observed | Assessment |
|---|---|---|---|
| 1 | `## File Budget`, ``- `a.go` ``, then a heading underlined with `===`, then ``- `tests/b.go` `` | Admit passes; Ship owns both | Unusual layout for these records |
| 2 | A bullet indented four spaces after a blank line, ``- `examples/not-owned.go` ``, then ``- `src/actual.go` `` | Admit passes; Ship owns both | Unusual; a fix must still allow nested bullets |
| 3 | ``- `a.go` `` then the sentence ``Additional files: `b.go`, `c.go` `` | Admit passes; Ship owns only `a.go` | No reliable fix; Ship gets less access, not more |
| 4 | ``- `data/37.7749,-122.4194.json` `` | Parse owns it; Admit rejects it | Fails closed; suggested P3 |

None of these patterns appears in the 280 queued or archived task records that pass admission.
The extra ownership in 1 and 2 comes from Ship's parser, which this change leaves as it was.

## Operator options

* `ACCEPT_RESIDUAL`: record the four cases as residual risk and open the pull request.
* `GRANT_EXTENSION`: one more fix cycle for 1, 2 and 4.
* `DEFER_C2`: capture them as a deferred stash entry, if judged a different contract surface.

## Disposition

The operator chose `ACCEPT_RESIDUAL` on 2026-12-25 (`2026-12-25T08:34:49Z`). No code changed. The four
cases are recorded as residual risk in stash `8BE5BC51` and in the pull request body.## Copilot review on PR 150

Recorded after the PR was opened at `fee0d52`.

* Finding 1, reproduced: a second `## File Budget` inside a fence or comment passed admission while
  Ship owned the bullets under it. Not one of the four accepted cases. The operator chose
  `GRANT_EXTENSION` (+1, this finding only) on 2026-12-25 (`2026-12-25T08:53:09Z`).
* Finding 2, not reproduced: a symlinked `queue` or `archive` directory could be read by the
  `file_budgets` check. The operator chose to decline it under the workspace threat model.

## Copilot review on PR 150, second round

Review of `d52752ed`: five unresolved threads, all checked against the code. The one approved extra
cycle is used, so no code changed. The PR is a draft, awaiting operator disposition.

* Protected-frontmatter and native-disposition fingerprints of an already-stamped record change after
  upgrade (two threads). No tracked or local record carries a stamp.
* A mixed code-span line hides a comment opener (reproduced).
* Admission accepts an indented heading or backslash path that `gates.ShipmentOwnedPaths` ignores, and
  a tab bullet that `art02ItemBudgetPaths` ignores. Both readers predate this branch.
* A closed section rule (unindented one-path bullets, blank lines, one-line comments) was measured: it
  passes 7 of 7 queued and 264 of 273 archived records that pass admission today.

The operator chose the strict rule on 2026-12-25 (`2026-12-25T17:57:01Z`): a second `GRANT_EXTENSION`
(+1) to replace the admission rules with that closed rule, and to decline the two fingerprint
findings. The harvest skill still says to put notes in prose below the list; changing it needs a
regeneration method the operator has not yet approved.

Copilot's review of `c181a7f` raised one thread, that same harvest wording, and no code findings. All
earlier threads are resolved. The pull request went back to draft. The operator approved the
one-sentence fix by hand edit on 2026-12-25 (`2026-12-25T18:49:20Z`): template, installed harvest
skill and one manifest checksum, verified with `render-self --no-bundle --check`.

Copilot's review of `0414a5c` raised two threads, both reproduced; awaiting operator decision. A
fence marker inside an HTML comment lets a budget rendered as code pass admission. ART-02's older
scan reads past a `# Notes` heading and flags its bullets. No admitted record (7 queued, 264
archived) has a code fence or multi-line comment above its budget.

The operator decided on 2026-12-25 (`2026-12-25T19:37:36Z`): fix finding A by rejecting anything
above the budget heading that can hide it, and reject a single-`#` heading after the budget, because
notes are never a top-level section. Only a `##` heading or the end of the task ends the section.

## Other state

* Deferred finding already captured: stash `C19C3E2E` (admission does not run at Ship intake or
  standalone harvest). The stash file is not committed.
* Still open for the pull request: the self-install Stage and harvest template wording is looser than
  the target-workspace template. Changing it needs `render-self` in write mode, which last tripped the
  circuit breaker.
