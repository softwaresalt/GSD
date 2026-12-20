---
type: ship-halt
timestamp: 2026-12-20T18:10:00Z
agent: "Ship"
shipment: "259-S"
session_id: "ship-259-s-243212b3"
branch: "feat/zero-edge-retry-diagnostics"
---

# Ship 259-S halted: Stage-owned File Budget format gap

## State

* Shipment 259-S claimed through `gsd ship start` (lease `ship-259-s-243212b3`); nothing pushed, no PR.
* Task 251.009-T implemented test-first and committed locally as `f84cef3` on the feature branch.
  RED observed (retry stderr assertion), then GREEN: focused, group and full `./internal/workflow` pass.
  Per-task rubber-duck: PASS, P0=0, P1=0.
* Selective `test-graph` run passed for `cmd/gsd` and `internal/workflow`. `internal/cli` backlogit fixture tests
  failed only because the local `.bin/backlogit.exe` is not the published v1.13.0 build; they pass with the
  published binaries in `.gsd/runtime/tmp/published-backlogit` via `GSD_TEST_BACKLOGIT*`.

## Blocker (Stage-Handback Rule)

`gsd workflow task-finish` fails with `task has no readable ## File Budget` (exit 2, one counted failure).
Task 251.009-T's `## File Budget` is a Markdown table; `parseWorkflowFileBudget`
(`internal/workflow/workspace.go`) reads only `- \`path\`` bullet lines, as in every shipped task.
Receipts (task-finish, rubber-duck, pre-PR, lineage) all parse that section, so no flag bypasses it.

Ship cannot fix it: planning fields are Stage-owned and `.backlogit/**` must change only via the backlogit CLI,
whose task template exposes no `file-budget` section. A Stage attempt appended a stray empty file-budget marker
comment pair at the end of the queue copy of task 251.009-T (uncommitted); do not commit it.

## Required correction (Stage or operator)

Replace the table with exactly:

```text
## File Budget

- `internal/workflow/test_lanes.go`
- `internal/workflow/workflow_test.go`
```

then remove the stray empty `file-budget` marker block, commit, and resume Ship from `gsd workflow task-finish`.

## Resolution

Recorded after the resolving commits below; chronology: `666941d` (Stage repair), `7cf760d` (claim state
carried forward), `5e30568` (revert), leaf snapshot captured at `5e30568`, `8c79660` (re-applied implementation).

* Stage repaired the budget through `backlogit update --description` and filed follow-up stash `33FF1749`
  (schema-validated `custom_fields.allowed_files`) as a separate work unit; commit `666941d`.
* Ship carried the CLI-produced claim state forward in `7cf760d`.
* `task-finish` requires a readable, unchanged File Budget at the change boundary and a pre-dispatch leaf
  snapshot for code tasks. The implementation commit `f84cef3` predated the readable budget, so Ship re-ran dispatch
  without rewriting history: revert `f84cef3` (`5e30568`), capture the leaf snapshot, then cherry-pick the
  identical implementation (`8c79660`). `8c79660`, not `f84cef3`, is the implementation commit on the branch.
* Task 251.009-T was completed and now lives at `.backlogit/archive/251.009-T.md`; the queue path cited above is
  historical.

## Second halt: backlog EOF newline (pre-PR gate)

Last code-affecting head: `465d5ac` (review-fix; delta review PASS). Review pass 1 (7 personas, packet at
`aa4888b`): no P0/P1; in-scope P2 test-strength findings fixed in `465d5ac`; remaining P2/P3 are review notes only.
Review routing used default subagent models (declared degradation: no model-diversity coverage-matrix gate run).

`gsd ship verify --shipment 259-S` fails pre-PR fast hygiene (`missing_eof_newline`) because this session's Stage
CLI writes dropped the final LF. Stage repaired `251-F` and `259-S` with the published backlogit v1.13.0 CLI
(SHA-256 `62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0`). `.backlogit/memories.json` (Stage entry
`stage:752683E0`) still lacks the final LF and no supported CLI route adds it (both writers use `json.MarshalIndent`
without a trailing LF). Ship and Stage may not hand-edit `.backlogit/**`.

Operator decision needed (not available when asked): A) authorize a one-time whitespace-only LF append recorded in
closure evidence (recommended); B) restore `memories.json` to the `main` version (drops the entry from the working
file); C) fix the backlogit memory writer first. After the decision, run `gsd ship verify --shipment 259-S
--session-id ship-259-s-243212b3 --format toon` and continue with the Draft PR (lease still held).

## Third halt: pre-PR suite vs workspace-pinned temp (2026-12-20)

Operator authorized the one-time `.backlogit/memories.json` LF append (commit `chore(backlog): append trailing newline
to memories.json ...`; whitespace-only; record it in closure evidence). Line-endings, pre-review (ART-01/02, DOC-01,
PAR-01, RC-01) and receipt lineage now pass. Durable review-cycle receipt recorded (`gsd review record-cycle`, 7 pass-1
PASS attestations at `aa4888b`, delta rubber-duck PASS at `465d5ac`, fix commit `465d5ac`); `distinct_model_routes: 3` is
the DECLARED agent routing (Anthropic haiku-5.5, Microsoft mai-code-2, Google gemini-4-carbon), not independently
attested at runtime. Task receipts refreshed at `8755c726c6850bbe3a8ff4890d873adb06b96ec1` (task-finish PASS, rubber-duck
PASS) using leaf snapshot `.gsd/runtime/tmp/leaf-259-S-251.009-T-r2.json`.

`gsd ship verify` still fails the full pre-PR suite on two tests in packages this shipment does not touch, with
`GOTMPDIR` pinned inside the workspace: `internal/gates` TestBindShipmentBranchPropagatesGitFailuresAndAllowsNoRepository
(needs temp dirs outside any git repo; `insideGitCandidate` and `git check-ignore` find this repository) and
`internal/startupscript` containment (passes in isolation; fails under parallel load). Resolution needs an operator
decision on the temp-dir rule: either run `gsd ship verify` once with the default OS temp (record the deviation in
closure evidence) or accept hosted CI as the clean-suite evidence. Resume from `gsd ship verify`.

## Addendum: resolution and final anchor

The operator approved the cascade close and the default-OS-temp `gsd ship verify` run. That run still failed the same
`internal/gates` test: the canonical host runner pins `TEMP`/`TMP`/`TMPDIR`/`GOTMPDIR` to the workspace regardless of
the caller environment, so the OS-temp run did not change the temp location. The close-bundle eligibility rule requires
the anchor (recorded as the fix commit) to change only File Budget paths, so `465d5ac` (a mixed commit: tests plus this
memo) was attested only as a delta review (pass 2), not as a fix commit. A second review-fix cycle, `3363237` (budget-only;
large whitespace-only stderr now reports `<empty>`), is the final last code-affecting head and the close-bundle anchor.
This supersedes the `465d5ac` references above.
