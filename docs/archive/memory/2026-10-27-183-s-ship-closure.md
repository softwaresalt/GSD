# Session memory: 183-S Ship closure (conformance isolation spike, 177-F)

Date (UTC): 2026-10-27. Agent: Ship, dark mode (`DARK_MODE_ACTIVE`, scope `182-S`, `183-S`, `167-S`; `merge_approval_pre_authorized: true`, `admin_fallback_pre_authorized: false`), resumed from a `ship`-owned checkpoint after the operator confirmed Option A1.

## Flow

* Recovery: checkpoint `checkpoint-20261027-062818.json` (HALT: `workflow_dispatch` 404 for a workflow absent from the default branch) restored on operator confirmation and resolved after resuming on `feat/183-s-conformance-isolation-spike`.
* Option A1: one creation commit (`7a9298d`) added the probe workflow with a branch-scoped `push` trigger plus `workflow_dispatch`; probe selected from a `[probe:<name>]` head-commit tag passed only through `env:` and an allowlist regex. Four probe runs: i1 40462584417, i7 40462799836, i2/i3 40463144264, i4-i6 40463335333.
* I1 gate `ACHIEVABLE` (commit `38f2120`); findings plus workflow removal in `6946859`; CLEANUP_ block `5086a19`; composed state `ISOLATION_CHARACTERIZED | determined=7 | floor_invoked=0 | absent=0 | cleanup=PROVEN`.
* PR #27 merged as `f38bb63852f6ee3774361e2a73c434fd46d652db`; closure via `gsd shipment cascade-close --detach` (classifier `CASCADE`, engine `VERIFIED`, postcondition `pass`).

## Decisions and learnings

* A heading-free one-line gate file failed markdownlint MD041; exempting it via `.markdownlintignore` flipped CI change detection to the code lane and exposed a pre-existing queue-count test (>= 100 queue files, fails on a clean checkout). Resolution: a one-line `# I1 Gate` heading above the single `I1_GATE:` line. Do not touch non-doc files in docs-only spike PRs.
* Copilot raised three rounds (3, 2, 1 threads), all about overstated isolation claims (`env -i` scope, I5 byte-immutability, I7 per-hop GET evidence, I5/I6 and acquisition run outside the container). Fixed by scoped disclosure; probe expansions captured as deferred `A5D05CAC`, `16E0FDC9`, `E03C7881`, `5B65BA9C`.
* `cascade-close` mutating mode needs `--message` and `--author`; the run takes about 3 minutes under `--detach` in this workspace.
* Reviewer personas without a shell cannot verify run logs; the shipping agent re-checked claims against the logs.

## Outcome

Feature PR #27 merged as `f38bb63852f6ee3774361e2a73c434fd46d652db`. 181-S is not harvested here; Stage owns it (`ISOLATION_CHARACTERIZED` admits every supported task).
