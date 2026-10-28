# Compacted memory: 222-S Copilot review remediation (215-F)

Sources (verbose originals moved by `compact-context`, none deleted):

* `docs/archive/memory/2026-10-28-222-s-ship-closure.md` (Ship closure memory)

## Ship and closure (UTC 2026-10-28)

* PR #46 merged as `b26756c3ef1672a3b8f57186effba9ecec35e373` (merge commit, parents `264bde6` and `ff97a24`) after three Copilot review rounds (5 inline threads, 1 body finding, all fixed or dispositioned) and a P-018 `gsd gate copilot-review` PASS on `ff97a24` using the gate hardened in `215.004-T`.
* Tasks `215.001-T` to `215.006-T` done: ops primitives, review-authority, force-audit/branch/archive-checkpoint scan, copilot-review gate hardening, templates/manifest, closure-doc corrections.
* Eight inline threads on PRs #36, #37, #39, #41, #43 resolved; `Copilot-Review-Body-Disposition` comments posted on PRs #35, #36, #39 to #44; the hardened gate returned exit 0 on PRs #35 to #44.
* Close path `cascade` (classifier `CASCADE`, runner `engine_verdict` `VERIFIED` on backlogit 1.12.0 — a literal in the runner, not a recorded probe; postcondition `pass`); linked-deliberation disposition unverified (planner ignores description text; no pre-close snapshot).
* P-015 now lists `1.11` and `1.12` as verified engine-semantics lines (operator instruction; policy, template and manifest checksum changed together).

## Lessons

* Copilot found successively deeper variants of one exec-path ambiguity (`..` in exe, then `..` in `Dir`); fix the whole class (canonicalize both) in one pass.
* A review can raise an issue as both an inline thread and a body finding; each needs its own resolution or `Copilot-Review-Body-Disposition` marker.
* `backlogit move --status done` archives the task immediately; commit backlog state before opening the PR.
* PowerShell array unrolling passes the whole array into `-f t=$x[0]`; cast the element to a string first.
